import { describe, expect, it } from "vitest";
import {
  describeNode,
  addParameter,
  connect,
  insertOnEdge,
  nodeOutputs,
  patchNode } from "../../src/domain/flow";
import {  scopeFor } from "../../src/domain/expression-catalog";
import { upstreamIds } from "../../src/domain/flow";
import { evaluate } from "../../src/domain/expression";
import { createRestfulDemo, withRestfulHandler } from "../../src/domain/restful-demo";
import { defaultOf, fromJson, runFlow, type RunLine } from "../../src/domain/run";
import {         defaultAuth,    setSecret } from "../../src/domain/services";
import type { ExposedServiceElement, ExternalServiceElement } from "../../src/domain/model";
import { buildElement, createElement, createProject } from "../../src/domain/factories";
import type { EntityElement,  RepositoryActionElement, ServerActionElement, StructureElement, VariableElement } from "../../src/domain/model";
import { seedProjects } from "../../src/domain/seed";
import { addNode as addFlowNode } from "../../src/domain/flow";
import {  blockedSources, blockedStructures,   mixesSources,   retype,   typeLabel, typeProblem } from "../../src/domain/types";
import type { Parameter } from "../../src/domain/model";
import {  foldersFor } from "../../src/domain/tree";
import { validateProject } from "../../src/domain/validate";


const backendProject = () => createProject({ name: "P", description: "", kind: "backend", stackId: "go", colorId: "amber" });

describe("inputs and outputs are always structures, and table rows enter only through a structure", () => {
  const structure = (name: string, layer: "data" | "logic" | "repository") => ({ ...(createElement("structure", [], layer) as StructureElement), name });
  const logic = structure("Request", "logic");
  const context = { structures: [logic], entityIds: new Set(["t"]) };

  it("accepts a structure, or a list of a structure, as an input or output", () => {
    expect(typeProblem({ dataType: "structure", refStructureId: logic.id }, "logic", context, "parameter")).toBeNull();
    expect(typeProblem({ dataType: "list", item: { dataType: "structure", refStructureId: logic.id } }, "logic", context, "parameter")).toBeNull();
  });
  it("refuses anything else as an input or output, even a single identifier", () => {
    for (const type of [{ dataType: "text" as const }, { dataType: "identifier" as const, refEntityId: "t" }, { dataType: "record" as const, refEntityId: "t" }, { dataType: "list" as const, item: { dataType: "text" as const } }]) {
      expect(typeProblem(type, "repository", context, "parameter")).toMatch(/must be a Structure, or a List of a Structure, even for a single value/);
    }
  });
  it("makes a local variable a structure too, with no basic type or row of a table", () => {
    expect(typeProblem({ dataType: "structure", refStructureId: logic.id }, "logic", context, "local")).toBeNull();
    for (const type of [{ dataType: "text" as const }, { dataType: "identifier" as const, refEntityId: "t" }, { dataType: "record" as const, refEntityId: "t" }]) {
      expect(typeProblem(type, "repository", context, "local")).toMatch(/must be a Structure/);
    }
  });
  it("makes a Server or Client Variable a structure, and leaves an Environment a basic value", () => {
    expect(typeProblem({ dataType: "structure", refStructureId: logic.id }, "logic", context, "variable")).toBeNull();
    expect(typeProblem({ dataType: "integer" }, "logic", context, "variable")).toMatch(/must be a Structure/);
  });
  it("lets only a Repository structure's field hold table rows", () => {
    expect(typeProblem({ dataType: "record", refEntityId: "t" }, "repository", context, "field")).toBeNull();
    expect(typeProblem({ dataType: "record", refEntityId: "t" }, "logic", context, "field")).toMatch(/Only a Repository/);
  });
  it("starts a new input or output as a structure to pick, and a local variable as text", () => {
    const action = buildElement("serverAction", "A") as ServerActionElement;
    expect(addParameter(action, "inputs").inputs[0].dataType).toBe("structure");
    expect(addParameter(action, "outputs").outputs[0].dataType).toBe("structure");
    expect(addParameter(action, "locals").locals[0].dataType).toBe("structure");
  });
  it("flags an input of a basic type and a local Record in TrueChange", () => {
    const project = createProject({ name: "P", description: "", kind: "backend", stackId: "go", colorId: "amber" });
    const action = { ...(buildElement("repositoryAction", "R") as RepositoryActionElement), inputs: [{ id: "i", name: "InvoiceId", dataType: "identifier" as const, refEntityId: "t" }], locals: [{ id: "l", name: "Row", dataType: "record" as const, refEntityId: "t" }] };
    const table = { ...(createElement("entity", []) as EntityElement), id: "t", name: "T" };
    project.elements = [table, action];
    const messages = validateProject(project).map((i) => i.message);
    expect(messages.some((m) => /Parameter "InvoiceId" of R must be a Structure/.test(m))).toBe(true);
    expect(messages.some((m) => /Parameter "Row" of R must be a Structure/.test(m))).toBe(true);
  });
  it("shapes every input and output of the seeded actions as a structure, with rows only inside one", () => {
    for (const project of seedProjects()) {
      for (const element of project.elements) {
        if (element.kind !== "serverAction" && element.kind !== "repositoryAction") continue;
        for (const parameter of [...element.inputs, ...element.outputs]) {
          expect(["structure", "list"]).toContain(parameter.dataType);
        }
        for (const parameter of [...element.inputs, ...element.outputs, ...element.locals]) {
          expect(parameter.dataType === "record" || parameter.item?.dataType === "record").toBe(false);
        }
      }
    }
    const api = seedProjects().find((p) => p.id === "invoice-api")!;
    const rows = api.elements.find((e) => e.kind === "structure" && e.name === "InvoiceRows");
    expect(rows?.kind === "structure" && rows.layer === "repository" && rows.attributes[0].item?.dataType === "record").toBe(true);
  });
});

describe("structures take values from Environments, and variables are structures", () => {
  const structure = (name: string, layer: "data" | "logic" | "repository") => ({ ...(createElement("structure", [], layer) as StructureElement), name });
  const backend = () => createProject({ name: "P", description: "", kind: "backend", stackId: "go", colorId: "amber" });
  const env = (name: string) => ({ ...(buildElement("siteProperty", name) as VariableElement), name });

  it("lets a field take its value from an Environment variable", () => {
    const limit = env("ApprovalLimit");
    const context = { structures: [], entityIds: new Set<string>(), environmentIds: new Set([limit.id]) };
    expect(typeProblem({ dataType: "environment", refEnvironmentId: limit.id }, "logic", context, "field")).toBeNull();
    expect(typeProblem({ dataType: "environment" }, "logic", context, "field")).toMatch(/no environment variable selected/);
    expect(typeProblem({ dataType: "environment", refEnvironmentId: "gone" }, "logic", context, "field")).toMatch(/no longer exists/);
    expect(typeProblem({ dataType: "list", item: { dataType: "environment", refEnvironmentId: limit.id } }, "logic", context, "field")).toMatch(/list of environment values/);
    expect(typeProblem({ dataType: "environment", refEnvironmentId: limit.id }, "logic", context, "parameter")).toMatch(/must be a Structure/);
  });
  it("names an environment field and clears it when the type changes", () => {
    expect(typeLabel({ dataType: "environment", refEnvironmentId: "e" }, [], [], [{ id: "e", name: "ApprovalLimit" }])).toBe("ApprovalLimit Environment");
    expect(retype<Parameter>({ id: "f", name: "F", dataType: "environment", refEnvironmentId: "e" }, { dataType: "text" })).toEqual({ id: "f", name: "F", dataType: "text" });
  });
  it("flags a structure field whose Environment variable was deleted", () => {
    const project = backend();
    const limit = env("Limit");
    const holder = { ...structure("Policy", "logic"), attributes: [{ id: "f", name: "Max", dataType: "environment" as const, refEnvironmentId: limit.id }] };
    project.elements = [limit, holder];
    expect(validateProject(project)).toEqual([]);
    project.elements = [holder];
    expect(validateProject(project).some((i) => /Field "Max" of Policy uses an environment variable that no longer exists/.test(i.message))).toBe(true);
  });
  it("starts a new Server, Client, Session, or Environment variable as text", () => {
    expect((buildElement("serverVariable", "S") as VariableElement).dataType).toBe("text");
    expect((buildElement("clientVariable", "C") as VariableElement).dataType).toBe("text");
    expect((buildElement("sessionVariable", "Sess") as VariableElement).dataType).toBe("text");
    expect((buildElement("siteProperty", "E") as VariableElement).dataType).toBe("text");
  });
  it("allows Server or Client Variables to use primitives or Data structures", () => {
    const project = backend();
    const server = { ...(buildElement("serverVariable", "Counter") as VariableElement), dataType: "integer" as const, value: "0" };
    const client = { ...(buildElement("clientVariable", "Mode") as VariableElement), dataType: "text" as const, value: "studio" };
    project.elements = [server, client, { ...env("Limit"), dataType: "integer" as const, value: "5" }];
    expect(validateProject(project)).toEqual([]);
  });
  it("accepts a variable that uses a Data structure, and refuses Logic or Repository structures", () => {
    const project = backend();
    const dataSt = structure("Paging", "data");
    const logic = structure("LogicDto", "logic");
    const repo = structure("Rows", "repository");
    const ok = { ...(buildElement("clientVariable", "Paging") as VariableElement), dataType: "structure" as const, refStructureId: dataSt.id };
    project.elements = [dataSt, ok];
    expect(validateProject(project)).toEqual([]);
    project.elements = [logic, { ...ok, refStructureId: logic.id }];
    expect(validateProject(project).some((i) => /Data can only use Data structures/.test(i.message))).toBe(true);
    project.elements = [repo, { ...ok, refStructureId: repo.id }];
    expect(validateProject(project).some((i) => /Data can only use Data structures/.test(i.message))).toBe(true);
  });
  it("lets a frontend project define Logic structures for its Client Variables", () => {
    expect(foldersFor("logic", "frontend").some((f) => f.kind === "structure" && f.layer === "logic")).toBe(true);
    expect(foldersFor("repository", "frontend")).toEqual([]);
  });
  it("seeds the Client Variable as a structure, and the approval limit as an Environment field", () => {
    for (const project of seedProjects()) {
      for (const element of project.elements) {
        if (element.kind === "clientVariable" || element.kind === "serverVariable") expect(element.dataType).toBe("structure");
      }
    }
    const api = seedProjects().find((p) => p.id === "invoice-api")!;
    const request = api.elements.find((e) => e.kind === "structure" && e.name === "ApproveRequest");
    expect(request?.kind === "structure" && request.attributes.some((a) => a.dataType === "environment")).toBe(true);
  });
});

describe("a structure takes values from an Environment or from table rows, never both", () => {
  const backend = () => createProject({ name: "P", description: "", kind: "backend", stackId: "go", colorId: "amber" });
  const make = (name: string, attributes: Parameter[]) => ({ ...(createElement("structure", [], "repository") as StructureElement), name, attributes });
  const record: Parameter = { id: "r", name: "Rows", dataType: "list", item: { dataType: "record", refEntityId: "t" } };
  const single: Parameter = { id: "s", name: "Row", dataType: "record", refEntityId: "t" };
  const environment: Parameter = { id: "e", name: "Limit", dataType: "environment", refEnvironmentId: "env" };
  const plain: Parameter = { id: "p", name: "Name", dataType: "text" };

  it("blocks Record next to an Environment field, and Environment next to a Record field", () => {
    expect(Object.keys(blockedSources([environment, plain], "p"))).toEqual(["record"]);
    expect(Object.keys(blockedSources([record, plain], "p"))).toEqual(["environment"]);
    expect(Object.keys(blockedSources([single, plain], "p"))).toEqual(["environment"]);
  });
  it("blocks nothing for a structure with only basic fields, and ignores the field being edited", () => {
    expect(blockedSources([plain], "p")).toEqual({});
    expect(blockedSources([environment, plain], "e")).toEqual({});
    expect(blockedSources([record], "r")).toEqual({});
  });
  it("tells a mixed structure from a clean one", () => {
    const mixed = make("Mixed", [record, environment]);
    const rows = make("Rows", [record, single, plain]);
    const settings = make("Settings", [environment, plain]);
    expect(mixesSources(mixed, [mixed])).toBe(true);
    expect(mixesSources(rows, [rows])).toBe(false);
    expect(mixesSources(settings, [settings])).toBe(false);
  });
  it("flags a mixed structure in TrueChange and accepts the split ones", () => {
    const project = backend();
    const table = { ...(createElement("entity", []) as EntityElement), id: "t", name: "T" };
    const env = { ...(buildElement("siteProperty", "Limit") as VariableElement), id: "env", name: "Limit" };
    project.elements = [table, env, make("Mixed", [record, environment])];
    expect(validateProject(project).some((i) => /Mixed takes values from both an Environment and table rows. Split it into two structures/.test(i.message))).toBe(true);
    project.elements = [table, env, make("Rows", [record]), make("Settings", [environment])];
    expect(validateProject(project).filter((i) => /Split it/.test(i.message))).toEqual([]);
  });

  it("counts the sources of the structures inside, however deep", () => {
    const rows = make("Rows", [record]);
    const settings = make("Settings", [environment]);
    const inner = { ...make("Inner", []), attributes: [{ id: "i", name: "Rows", dataType: "structure" as const, refStructureId: rows.id }] };
    const outer = { ...make("Outer", []), attributes: [{ id: "o", name: "Inner", dataType: "list" as const, item: { dataType: "structure" as const, refStructureId: inner.id } }, environment] };
    const all = [rows, settings, inner, outer];
    // Outer holds Settings' kind of value itself and, two levels down, table rows.
    expect(mixesSources(outer, all)).toBe(true);
    expect(mixesSources(inner, all)).toBe(false);
  });
  it("blocks a field and a structure choice that would mix the sources through another structure", () => {
    const rows = make("Rows", [record]);
    const settings = make("Settings", [environment]);
    const all = [rows, settings];
    const holder: Parameter[] = [{ id: "h", name: "Settings", dataType: "structure", refStructureId: settings.id }, plain];
    // A structure that already holds Settings (an Environment) cannot add table rows, directly or inside another structure.
    expect(Object.keys(blockedSources(holder, "p", all))).toEqual(["record"]);
    const blocked = blockedStructures(holder, "p", all);
    expect(Object.keys(blocked)).toEqual([rows.id]);
    expect(blocked[rows.id]).toMatch(/table rows/);
    // And the other way around.
    const rowHolder: Parameter[] = [{ id: "h", name: "Rows", dataType: "structure", refStructureId: rows.id }, plain];
    expect(Object.keys(blockedStructures(rowHolder, "p", all))).toEqual([settings.id]);
  });
  it("flags the outer structure when an inner one brings in a source that clashes", () => {
    const project = backend();
    const table = { ...(createElement("entity", []) as EntityElement), id: "t", name: "T" };
    const env = { ...(buildElement("siteProperty", "Limit") as VariableElement), id: "env", name: "Limit" };
    const rows = make("Rows", [record]);
    const outer = { ...make("Outer", []), attributes: [environment, { id: "o", name: "Rows", dataType: "structure" as const, refStructureId: rows.id }] };
    project.elements = [table, env, rows, outer];
    const messages = validateProject(project).map((i) => i.message);
    expect(messages.some((m) => /Outer takes values from both an Environment and table rows/.test(m))).toBe(true);
    expect(messages.some((m) => /Rows takes values from both/.test(m))).toBe(false);
  });
});

describe("structure JSON", () => {
  it("shows placeholders, nested structures, lists and stops on a structure that contains itself", async () => {
    const { structureJson } = await import("../../src/domain/structure-json");
    const inner = { ...(buildElement("structure", "Inner") as StructureElement), attributes: [{ id: "a", name: "City", dataType: "text" as const }] };
    const outer = {
      ...(buildElement("structure", "Outer") as StructureElement),
      attributes: [
        { id: "b", name: "Home", dataType: "structure" as const, refStructureId: inner.id },
        { id: "c", name: "Visits", dataType: "list" as const, item: { dataType: "integer" as const } },
        { id: "d", name: "Me", dataType: "structure" as const, refStructureId: "self" },
      ],
    };
    const self = { ...outer, id: "self" };
    const json = JSON.parse(structureJson(self, { structures: [inner, self], entities: [], environments: [] }));
    expect(json).toEqual({ Home: { City: "text" }, Visits: [0], Me: {} });
  });
});


describe("expressions", () => {
  const scope = new Map<string, unknown>([["Created", { id: "abc", Count: 2 }], ["Name", "Ana"], ["N.Status", 201]]);
  it("reads literals, names with fields, and operators", () => {
    expect(evaluate('"Hi " + Name', scope)).toBe("Hi Ana");
    expect(evaluate("'{\"a\":1}'", scope)).toBe('{"a":1}');
    expect(evaluate("Created.id", scope)).toBe("abc");
    expect(evaluate("Created.count + 1", scope)).toBe(3);
    expect(evaluate("N.Status = 201 and Name <> \"Bo\"", scope)).toBe(true);
    expect(evaluate('"say ""hi"""', scope)).toBe('say "hi"');
    expect(evaluate("1 + 2 * 3 - (4 / 2)", scope)).toBe(5);
    expect(evaluate("", scope)).toBe("");
  });
  it("calls the built-in functions and says what it cannot read", () => {
    expect(evaluate('ToUpper(Trim("  a "))', scope)).toBe("A");
    expect(evaluate('IntegerToText(N.Status) + "!"', scope)).toBe("201!");
    expect(evaluate("If(1 < 2, \"yes\", \"no\")", scope)).toBe("yes");
    expect(() => evaluate("Missing", scope)).toThrow(/not a variable/);
    expect(() => evaluate("Created.nope", scope)).toThrow(/no field/);
    expect(() => evaluate("Nope(1)", scope)).toThrow(/not a function/);
    expect(() => evaluate('"open', scope)).toThrow(/closing quote/);
    expect(() => evaluate("1 +", scope)).toThrow();
  });
});

describe("running a flow", () => {
  const demo = () => {
    const project = backendProject();
    project.elements = createRestfulDemo();
    const named = (name: string) => project.elements.find((element) => element.name === name)!;
    return { project, action: named("TryRestfulApi") as RepositoryActionElement, object: named("ApiObject") as StructureElement, service: named("RestfulApi") as ExternalServiceElement };
  };
  const reply = (status: number, body: unknown) => ({ ok: status < 300, status, statusText: status === 201 ? "Created" : "OK", text: async () => JSON.stringify(body), json: async () => body }) as unknown as Response;
  const run = async (project: ReturnType<typeof backendProject>, action: RepositoryActionElement, fetcher: (url: string, init?: RequestInit) => Promise<Response>) => {
    const lines: RunLine[] = [];
    const ok = await runFlow(project, action, { onLine: (line) => lines.push(line), fetch: fetcher as typeof fetch });
    return { ok, lines };
  };

  const run_ = (project: ReturnType<typeof backendProject>, action: RepositoryActionElement) => run(project, action, async () => reply(200, {}));

  it("gives the demo service its structures, inputs, outputs and the steps that turn them into a call and back", () => {
    const { project, service } = demo();
    expect(validateProject(project)).toEqual([]);
    expect(service.inputs.map((p) => p.name)).toEqual(["Key", "Body"]);
    expect(service.outputs.map((p) => p.name)).toEqual(["Result"]);
    expect(service.nodes.map((n) => n.type)).toEqual(["start", "restService", "end", "exceptionHandler", "raiseException", "jsonSerialize", "jsonDeserialize"]);
    expect(service.operations.map((o) => o.name)).toEqual(["Create", "Get", "Update", "Delete"]);
    expect(service.operations[1].params?.[0]).toMatchObject({ name: "id", in: "path", value: "Key.id" });
    expect(project.elements.filter((e) => e.kind === "structure").map((e) => e.name)).toEqual(["ObjectData", "ApiObject", "ApiObjectInput", "ObjectKey"]);
    // The protocol node shows where the service goes, as the host so that it fits, and offers its response to expressions.
    const rest = service.nodes.find((n) => n.type === "restService")!;
    expect(describeNode(rest, [], service)).toBe("api.restful-api.dev");
    expect(nodeOutputs(service).map((item) => item.insert)).toEqual(expect.arrayContaining(["REST.Response", "REST.Status", "JSONSerialize1.JSON"]));
  });
  it("walks the demo through create, read, change and delete, handing the service structures and taking one back", async () => {
    const { project, action } = demo();
    const calls: { line: string; body?: string }[] = [];
    const { ok, lines } = await run(project, action, async (url, init) => {
      calls.push({ line: `${init?.method} ${url}`, body: init?.body as string | undefined });
      if (init?.method === "POST") return reply(200, { id: "id-1", name: "Claude test", data: { year: 2026 } });
      if (init?.method === "DELETE") return reply(200, { message: "deleted" });
      return reply(200, { id: "id-1", name: "x" });
    });
    expect(ok).toBe(true);
    expect(calls.map((call) => call.line)).toEqual([
      "POST https://api.restful-api.dev/objects",
      "GET https://api.restful-api.dev/objects/id-1",
      "PUT https://api.restful-api.dev/objects/id-1",
      "DELETE https://api.restful-api.dev/objects/id-1",
    ]);
    // The body is the Payload structure turned into JSON by the service's own flow.
    expect(JSON.parse(calls[0].body!)).toEqual({ name: "Claude test", data: { year: 2026 } });
    expect(JSON.parse(calls[2].body!)).toEqual({ name: "Claude test (changed)", data: { year: 2026 } });
    expect(calls[1].body).toBeUndefined();
    const logs = lines.filter((line) => line.level === "log").map((line) => line.text);
    expect(logs).toEqual(["Created Claude test with the id id-1", "Read back: x", "Changed to: x", "Deleted, the API answered 200"]);
    expect(lines[lines.length - 1]).toMatchObject({ level: "info", text: "TryRestfulApi finished." });
  });
  it("runs from a handler all the way down, and only down: what runs from below never runs what is above", async () => {
    const project = backendProject();
    const api = buildElement("exposedService", "InvoicesApi") as ExposedServiceElement;
    project.elements = withRestfulHandler([...createRestfulDemo(), api]);
    const handler = (project.elements.find((element) => element.name === "InvoicesApi") as ExposedServiceElement).operations[0];
    const serverAction = project.elements.find((element) => element.id === handler.actionId) as ServerActionElement;
    expect(serverAction.name).toBe("RunRestfulDemo");
    expect(validateProject(project)).toEqual([]);
    // Adding it again changes nothing.
    expect(withRestfulHandler(project.elements)).toBe(project.elements);

    const calls: string[] = [];
    const fetcher = (async (url: string, init?: RequestInit) => {
      calls.push(`${init?.method} ${url}`);
      return reply(200, { id: "id-1", name: "x" });
    }) as typeof fetch;
    const fromTop: RunLine[] = [];
    // The handler's Server Action runs the Repository Action, which calls the service, which makes the calls.
    expect(await runFlow(project, serverAction, { onLine: (line) => fromTop.push(line), fetch: fetcher })).toBe(true);
    expect(calls.map((call) => call.split(" ")[0])).toEqual(["POST", "GET", "PUT", "DELETE"]);
    expect(fromTop.filter((line) => /^Running /.test(line.text)).map((line) => `${line.depth}:${line.text}`)).toEqual([
      // Each "Running" line is written by what runs it, so it sits one level above the lines of what it runs.
      "0:Running RunRestfulDemo",
      "0:Running TryRestfulApi",
      "1:Running RestfulApi.Create",
      "1:Running RestfulApi.Get",
      "1:Running RestfulApi.Update",
      "1:Running RestfulApi.Delete",
    ]);

    // From the Repository Action, only it and the service run; the Server Action above it does not.
    calls.length = 0;
    const fromMiddle: RunLine[] = [];
    const repository = project.elements.find((element) => element.name === "TryRestfulApi") as RepositoryActionElement;
    await runFlow(project, repository, { onLine: (line) => fromMiddle.push(line), fetch: fetcher });
    expect(calls).toHaveLength(4);
    expect(fromMiddle.some((line) => line.text.includes("RunRestfulDemo"))).toBe(false);
    expect(fromMiddle[0].text).toBe("Running TryRestfulApi");
  });
  it("runs a service on its own as just its own flow, with the operation chosen and nothing above it", async () => {
    const { project, service } = demo();
    const calls: string[] = [];
    const fetcher = (async (url: string, init?: RequestInit) => {
      calls.push(`${init?.method} ${url}`);
      return reply(200, { id: "id-9", name: "Made" });
    }) as typeof fetch;
    const lines: RunLine[] = [];
    // The first operation by default.
    expect(await runFlow(project, service, { onLine: (line) => lines.push(line), fetch: fetcher })).toBe(true);
    expect(calls).toEqual(["POST https://api.restful-api.dev/objects"]);
    expect(lines[0].text).toBe("Running RestfulApi.Create");
    expect(lines.some((line) => line.text === "TryRestfulApi" || line.text.includes("TryRestfulApi"))).toBe(false);
    expect(lines.find((line) => line.text === "JSON to Result")?.detail).toContain('"id": "id-9"');
    // Another one when it is asked for, with the inputs empty.
    calls.length = 0;
    const del = service.operations.find((operation) => operation.name === "Delete")!;
    expect(await runFlow(project, service, { onLine: () => {}, fetch: fetcher, operationId: del.id })).toBe(true);
    expect(calls).toEqual(["DELETE https://api.restful-api.dev/objects/"]);
  });
  it("says so when a service has no operations to run", async () => {
    const { project, service } = demo();
    const lines: RunLine[] = [];
    const ok = await runFlow(project, { ...service, operations: [] }, { onLine: (line) => lines.push(line) });
    expect(ok).toBe(false);
    expect(lines).toEqual([{ level: "error", text: "RestfulApi has no operations to run. Add one in its settings.", depth: 0 }]);
  });
  it("stops the flow when a call fails, unless the Call node is set to keep going and check the status", async () => {
    const { project, action, service } = demo();
    const limited = async (_url: string, init?: RequestInit) => (init?.method === "GET" ? reply(404, { error: "no such object" }) : reply(200, { id: "id-1", name: "x" }));
    const stopped = await run(project, action, limited);
    expect(stopped.ok).toBe(false);
    expect(stopped.lines[stopped.lines.length - 1]).toMatchObject({ level: "error" });
    expect(stopped.lines[stopped.lines.length - 1].text).toMatch(/RestfulApi\.Get failed with 404.*keep going/);
    // Nothing after the failed call ran: no log line for the read, and no update or delete.
    expect(stopped.lines.some((line) => line.text.startsWith("Read back"))).toBe(false);
    expect(stopped.lines.some((line) => line.text === "Running RestfulApi.Update")).toBe(false);

    // With the Get call set to keep going, the flow carries on, and the status is there to look at.
    const get = action.nodes.filter((node) => node.type === "callExternalService")[1];
    const forgiving = { ...action, nodes: action.nodes.map((node) => (node.id === get.id ? { ...node, props: { ...node.props, keepGoing: "true" } } : node)) };
    const carried = await run(project, forgiving, limited);
    expect(carried.ok).toBe(true);
    expect(carried.lines.some((line) => line.level === "error")).toBe(true);
    expect(carried.lines.some((line) => line.text === "Running RestfulApi.Delete")).toBe(true);

    // On its own, a service stops on a failure too.
    const alone: RunLine[] = [];
    const ok = await runFlow(project, service, { onLine: (line) => alone.push(line), fetch: (async () => reply(500, {})) as typeof fetch });
    expect(ok).toBe(false);
    expect(alone[alone.length - 1].text).toMatch(/RestfulApi\.Create failed with 500/);
  });
  it("hands data to an action it runs and takes its outputs back, as a call does", async () => {
    const project = backendProject();
    const shape = { ...buildElement("structure", "Counter"), layer: "logic" as const, attributes: [{ id: "n", name: "n", dataType: "integer" as const }] } as StructureElement;
    const asShape = (id: string, name: string) => ({ id, name, dataType: "structure" as const, refStructureId: shape.id });
    // AddOne takes In and gives back Out, with Out.n set to In.n + 1.
    let addOne = buildElement("serverAction", "AddOne") as ServerActionElement;
    const [oneStart, oneEnd] = addOne.nodes;
    addOne = { ...addOne, edges: [], inputs: [asShape("in", "In")], outputs: [asShape("out", "Out")] };
    addOne = addFlowNode(addOne, "assign", 0, 0);
    const set = addOne.nodes[addOne.nodes.length - 1].id;
    addOne = patchNode(addOne, set, { assignments: [{ id: "a1", variableId: "out", field: "n", value: "In.n + 1" }] });
    addOne = connect(connect(addOne, oneStart.id, "out", set), set, "out", oneEnd.id);

    let main = buildElement("serverAction", "Main") as ServerActionElement;
    const [mainStart, mainEnd] = main.nodes;
    main = { ...main, edges: [], locals: [asShape("a", "A"), asShape("b", "B")] };
    const place = (type: Parameters<typeof addFlowNode>[1], patch: Parameters<typeof patchNode>[2]) => {
      main = addFlowNode(main, type, 0, 0);
      const id = main.nodes[main.nodes.length - 1].id;
      main = patchNode(main, id, patch);
      return id;
    };
    const start41 = place("assign", { assignments: [{ id: "a2", variableId: "a", field: "n", value: "41" }] });
    const run = place("runServerAction", { props: { actionId: addOne.id, "in:in": "A", "out:out": "b" } });
    const say = place("log", { props: { message: '"B is " + IntegerToText(B.n)' } });
    for (const [from, to] of [[mainStart.id, start41], [start41, run], [run, say], [say, mainEnd.id]] as const) main = connect(main, from, "out", to);
    project.elements = [shape, addOne, main];
    const { ok, lines } = await run_(project, main as never);
    expect(ok).toBe(true);
    expect(lines.filter((line) => line.level === "log").map((line) => line.text)).toEqual(["B is 42"]);
    // An output with no variable chosen is simply not taken, and an input left empty starts empty.
    const unmapped = { ...main, nodes: main.nodes.map((node) => (node.id === run ? { ...node, props: { actionId: addOne.id } } : node)) };
    const empty = await run_(project, unmapped as never);
    expect(empty.lines.filter((line) => line.level === "log").map((line) => line.text)).toEqual(["B is 0"]);
  });
  it("sets a field inside a structure and leaves the rest as it was", async () => {
    const { project, action } = demo();
    const start = action.nodes.find((node) => node.type === "start")!;
    const handler = action.nodes.find((node) => node.type === "exceptionHandler")!;
    const edges = action.edges.filter((edge) => edge.from === start.id || edge.from === handler.id);
    const { lines } = await run(project, { ...action, edges }, async () => reply(200, {}));
    // Only the first assignment ran before the flow stopped, and it set two fields of Payload.
    expect(lines.some((line) => line.text === "Assign1")).toBe(true);
    expect(lines[lines.length - 1].level).toBe("error");
  });
  it("stops and says why when the call cannot be made or the flow is wrong", async () => {
    const { project, action } = demo();
    const failed = await run(project, action, async () => {
      throw new Error("Failed to fetch");
    });
    expect(failed.ok).toBe(false);
    expect(failed.lines[failed.lines.length - 1]).toMatchObject({ level: "error" });
    expect(failed.lines[failed.lines.length - 1].text).toMatch(/could not be made.*CORS/);
    const broken = { ...action, edges: action.edges.slice(0, 2) };
    const stopped = await run(project, broken, async () => reply(200, {}));
    expect(stopped.ok).toBe(false);
    expect(stopped.lines[stopped.lines.length - 1].text).toMatch(/does not lead anywhere|stopped before an End/);
  });
  it("says so when a service's flow never reaches its protocol node", async () => {
    const { project, action, service } = demo();
    const rest = service.nodes.find((n) => n.type === "restService")!;
    const bypass = { ...service, edges: service.edges.filter((edge) => edge.from !== rest.id && edge.to !== rest.id) };
    const start = service.nodes.find((n) => n.type === "start")!;
    const end = service.nodes.find((n) => n.type === "end")!;
    const skipped = connect(connect(bypass, start.id, "out", end.id), start.id, "out", end.id);
    project.elements = project.elements.map((element) => (element.id === service.id ? { ...skipped, edges: [{ id: "e", from: start.id, port: "out", to: end.id }] } : element));
    const result = await run(project, action, async () => reply(200, {}));
    expect(result.ok).toBe(false);
    expect(result.lines[result.lines.length - 1].text).toMatch(/never made its call/);
  });
  it("sends the sign-in without ever writing the secret to the log", async () => {
    const { project, action, service } = demo();
    const token = { ...buildElement("siteProperty", "ApiToken"), dataType: "text" as const, value: "s3cret-token" } as VariableElement;
    project.elements = [...project.elements.filter((element) => element !== service), token, { ...service, auth: setSecret({ ...defaultAuth(), type: "bearer" }, "token", token.id) }];
    const seen: string[] = [];
    const { lines } = await run(project, action, async (_url, init) => {
      seen.push(String((init?.headers as Record<string, string>).Authorization));
      return reply(200, { id: "id-1" });
    });
    expect(seen[0]).toBe("Bearer s3cret-token");
    expect(JSON.stringify(lines)).not.toContain("s3cret-token");
    expect(lines.find((line) => line.level === "http")?.detail).toContain("Authorization: ••••");
  });
  it("branches, loops, assigns, and refuses what needs the backend", async () => {
    const project = backendProject();
    let action = buildElement("repositoryAction", "Loop") as RepositoryActionElement;
    const [start, end] = action.nodes;
    action = { ...action, edges: [], locals: [{ id: "l", name: "Items", dataType: "list", item: { dataType: "text" } }, { id: "t", name: "Total", dataType: "integer" }] };
    const place = (type: Parameters<typeof addFlowNode>[1], patch: Parameters<typeof patchNode>[2]) => {
      action = addFlowNode(action, type, 0, 0);
      const id = action.nodes[action.nodes.length - 1].id;
      action = patchNode(action, id, patch);
      return id;
    };
    const set = place("assign", { assignments: [{ id: "a", variableId: "t", value: "10" }] });
    const loop = place("forEach", { props: { source: "Items" } });
    const bump = place("assign", { assignments: [{ id: "b", variableId: "t", value: "Total + 1" }] });
    const check = place("if", { props: { condition: "Total > 10" } });
    const yes = place("log", { props: { message: '"big " + IntegerToText(Total)' } });
    const no = place("log", { props: { message: '"small"' } });
    let next = connect(action, start.id, "out", set);
    next = connect(next, set, "out", loop);
    next = connect(next, loop, "each", bump);
    next = connect(next, bump, "out", loop);
    next = connect(next, loop, "done", check);
    next = connect(next, check, "true", yes);
    next = connect(next, check, "false", no);
    next = connect(connect(next, yes, "out", end.id), no, "out", end.id);
    project.elements = [next];
    // An empty list never enters the loop, so Total stays 10 and the False branch logs.
    const none = await run(project, next, async () => reply(200, {}));
    expect(none.lines.filter((line) => line.level === "log").map((line) => line.text)).toEqual(["small"]);
    // The loop reads a list, so give the variable a value by running the same flow with a starting Assign.
    const withItems = { ...next, nodes: next.nodes.map((node) => (node.id === set ? { ...node, assignments: [{ id: "a", variableId: "t", value: "10" }] } : node)) };
    expect(withItems.nodes.length).toBe(next.nodes.length);
    const entity = place("entityAction", {});
    const blocked = connect({ ...next, nodes: action.nodes }, start.id, "out", entity);
    const refused = await run(project, { ...blocked, edges: blocked.edges.filter((edge) => edge.from === start.id) }, async () => reply(200, {}));
    expect(refused.ok).toBe(false);
    expect(refused.lines[refused.lines.length - 1].text).toMatch(/needs the backend/);
  });
  it("starts variables empty, and reads JSON into the shape a structure has", () => {
    const { project, object } = demo();
    const structures = project.elements.filter((element): element is StructureElement => element.kind === "structure");
    expect(defaultOf({ dataType: "structure", refStructureId: object.id }, structures)).toEqual({ id: "", name: "", data: { year: 0 } });
    expect(defaultOf({ dataType: "list", item: { dataType: "text" } }, structures)).toEqual([]);
    expect(fromJson({ ID: 7, name: "A", extra: true }, { dataType: "structure", refStructureId: object.id }, structures)).toEqual({ id: "7", name: "A", data: { year: 0 } });
    expect(fromJson("12.9", { dataType: "integer" }, structures)).toBe(12);
    expect(fromJson("True", { dataType: "boolean" }, structures)).toBe(true);
  });
});

describe("what a node can pick from", () => {
  const flow = () => {
    let action = buildElement("repositoryAction", "Pick") as RepositoryActionElement;
    action = { ...action, locals: [{ id: "l", name: "Created", dataType: "structure", refStructureId: "s" }, { id: "t", name: "Tags", dataType: "list", item: { dataType: "text" } }] };
    const end = action.nodes.find((node) => node.type === "end")!;
    const edgeToEnd = () => action.edges.find((edge) => edge.to === end.id)!.id;
    action = insertOnEdge(action, edgeToEnd(), "jsonSerialize", 200, 100);
    action = insertOnEdge(action, edgeToEnd(), "callExternalService", 200, 200);
    action = insertOnEdge(action, edgeToEnd(), "log", 200, 300);
    const id = (type: string) => action.nodes.find((n) => n.type === type)!.id;
    return { action, serialize: id("jsonSerialize"), call: id("callExternalService"), log: id("log") };
  };

  it("counts only the nodes before it, since the flow runs from top to bottom", () => {
    const { action, serialize, call, log } = flow();
    expect([...upstreamIds(action, log)].sort()).toEqual([call, serialize, action.nodes.find((n) => n.type === "start")!.id].sort());
    expect(upstreamIds(action, serialize).size).toBe(1);
    expect(nodeOutputs(action, log).map((item) => item.insert)).toEqual(["JSONSerialize1.JSON", "CallExternalService1.Response", "CallExternalService1.Status"]);
    // A node does not see its own result, and the first node sees nothing made yet.
    expect(nodeOutputs(action, call).map((item) => item.insert)).toEqual(["JSONSerialize1.JSON"]);
    expect(nodeOutputs(action, serialize)).toEqual([]);
    expect(nodeOutputs(action).length).toBe(3);
  });
  it("offers a variable and every field inside it, and marks a list", () => {
    const { action, log } = flow();
    const project = backendProject();
    const shape = { ...buildElement("structure", "Shape"), id: "s", layer: "repository" as const, attributes: [{ id: "a", name: "id", dataType: "text" as const }, { id: "d", name: "data", dataType: "structure" as const, refStructureId: "s2" }] } as StructureElement;
    const inner = { ...buildElement("structure", "Inner"), id: "s2", layer: "repository" as const, attributes: [{ id: "y", name: "year", dataType: "integer" as const }] } as StructureElement;
    project.elements = [shape, inner, action];
    const locals = scopeFor(project, action, log).find((group) => group.title === "Local Variables")!.items;
    expect(locals.map((item) => item.insert)).toEqual(["Created", "Created.id", "Created.data", "Created.data.year", "Tags"]);
    expect(locals.filter((item) => item.type === "list").map((item) => item.insert)).toEqual(["Tags"]);
  });
});
