import { describe, expect, it } from "vitest";
import { buildElement, createProject } from "../../src/domain/factories";
import { addNode, assignableTargets, casePort, canFlip, connect, nodesFor, patchNode, portLabel, portsOf, setCases, type NodePatch } from "../../src/domain/flow";
import { scopeFor } from "../../src/domain/expression-catalog";
import { createId } from "../../src/domain/ids";
import { upgradeProjects } from "../../src/domain/migrate";
import type { ClientActionElement, ExposedServiceElement, FlowElement, NodeType, Parameter, ServerActionElement, StructureElement, VariableElement } from "../../src/domain/model";
import type { Project } from "../../src/domain/project";
import { runFlow, type RunLine } from "../../src/domain/run";
import { layerOf } from "../../src/domain/types";
import { seedProjects } from "../../src/domain/seed";
import { validateProject } from "../../src/domain/validate";

type Step = { type: NodeType; props?: Record<string, string>; assignments?: NodePatch["assignments"] };

/** An action with the steps one after another between Start and End. */
function chain<T extends FlowElement>(base: T, steps: Step[]): T {
  let action: T = { ...base, edges: [] };
  const start = action.nodes.find((node) => node.type === "start")!;
  const end = action.nodes.find((node) => node.type === "end")!;
  let previous = start.id;
  for (const step of steps) {
    action = addNode(action, step.type, 200, 100);
    const id = action.nodes[action.nodes.length - 1].id;
    action = patchNode(action, id, { props: step.props, assignments: step.assignments });
    action = connect(action, previous, "out", id);
    previous = id;
  }
  return connect(action, previous, "out", end.id);
}

const field = (name: string): Parameter => ({ id: createId(), name, dataType: "text" });
const logic = (name: string, attributes: Parameter[]): StructureElement => ({ ...(buildElement("structure", name) as StructureElement), layer: "logic", attributes });
const asStructure = (name: string, target: StructureElement): Parameter => ({ id: createId(), name, dataType: "structure", refStructureId: target.id });
const client = (name: string) => buildElement("clientAction", name) as ClientActionElement;
const clientVariable = (name: string, target: StructureElement) => ({ ...(buildElement("clientVariable", name) as VariableElement), dataType: "structure" as const, refStructureId: target.id });
const projectOf = (kind: Project["kind"], elements: Project["elements"]): Project => ({
  ...createProject({ name: "P", description: "", kind, stackId: kind === "frontend" ? "react" : "go", colorId: "amber" }),
  elements,
});
async function run(project: Project, action: FlowElement, projects: Project[] = [project]) {
  const lines: RunLine[] = [];
  const ok = await runFlow(project, action, { onLine: (line) => lines.push(line), projects });
  return { ok, lines, texts: lines.map((line) => line.text) };
}

describe("a Client Action as a flow", () => {
  it("starts as Start and End with no parameters, and has no automatic exception path", () => {
    const action = client("Go");
    expect(action.nodes.map((node) => node.type).sort()).toEqual(["end", "start"]);
    expect(action.edges).toHaveLength(1);
    expect([action.inputs, action.outputs, action.locals]).toEqual([[], [], []]);
    expect(layerOf(action)).toBe("logic");
  });
  it("upgrades one saved as only a name, once", () => {
    const bare = { id: "c", name: "Old", kind: "clientAction" };
    const project = projectOf("frontend", [bare as never]);
    const [upgraded] = upgradeProjects([project]);
    const action = upgraded.elements.find((element) => element.id === "c") as ClientActionElement;
    expect(action.nodes.map((node) => node.type).sort()).toEqual(["end", "start"]);
    expect(action.inputs).toEqual([]);
    expect(upgradeProjects([upgraded])[0].elements.find((element) => element.id === "c")).toEqual(action);
  });
  it("offers the nodes of the browser, and keeps out the ones that belong on the server", () => {
    const types = nodesFor("clientAction").map((def) => def.type);
    for (const type of ["end", "if", "switch", "forEach", "assign", "log", "comment", "raiseException", "navigate", "feedbackMessage", "runClientAction", "runServerAction", "callServiceOperation"]) {
      expect(types).toContain(type);
    }
    for (const type of ["entityAction", "httpResponse", "httpInformational", "runLater", "checkRole", "runRepositoryAction", "callExternalService", "exceptionHandler", "jsonSerialize"]) {
      expect(types).not.toContain(type);
    }
    // A frontend has no server logic of its own, so it is not offered Run Server Action; a full-stack project is.
    expect(nodesFor("clientAction", "frontend").map((def) => def.type)).not.toContain("runServerAction");
    expect(nodesFor("clientAction", "fullstack").map((def) => def.type)).toContain("runServerAction");
    expect(nodesFor("serverAction", "frontend").map((def) => def.type)).toContain("runServerAction");
    expect(nodesFor("serverAction").map((def) => def.type)).not.toContain("navigate");
    expect(nodesFor("repositoryAction").map((def) => def.type)).not.toContain("runClientAction");
  });
  it("writes to Client Variables where the server writes to Server Variables, and keeps the server's out of the browser", () => {
    const counter = logic("Counter", [field("value")]);
    const clientVar = clientVariable("Count", counter);
    const serverVar = { ...(buildElement("serverVariable", "Total") as VariableElement), dataType: "structure" as const, refStructureId: counter.id };
    const env = { ...(buildElement("siteProperty", "Secret") as VariableElement), dataType: "text" as const, value: "s" };
    const elements = [counter, clientVar, serverVar, env];
    expect(assignableTargets(client("A"), elements).map((target) => target.name)).toEqual(["Count (client variable)"]);
    expect(assignableTargets(buildElement("serverAction", "S") as ServerActionElement, elements).map((target) => target.name)).toEqual(["Total (server variable)"]);
    const project = projectOf("fullstack", elements);
    expect(scopeFor(project, client("A")).map((group) => group.title)).toEqual(["Client Variables"]);
    const server = scopeFor(project, buildElement("serverAction", "S") as ServerActionElement).map((group) => group.title);
    expect(server).toContain("Server Variables");
    expect(server).toContain("Environments");
    expect(server).not.toContain("Client Variables");
  });
});

describe("a Switch", () => {
  it("has an exit for each case and Otherwise, named after the condition, and loses a case's line with the case", () => {
    let action = client("A");
    action = addNode(action, "switch", 200, 100);
    const node = action.nodes[action.nodes.length - 1];
    expect(portsOf(node)).toEqual(["otherwise"]);
    expect(canFlip(node)).toBe(false);
    const cases = [{ id: "a", condition: "X = 1" }, { id: "b", condition: "" }];
    action = setCases(action, node.id, cases);
    const switched = action.nodes.find((entry) => entry.id === node.id)!;
    expect(portsOf(switched)).toEqual([casePort("a"), casePort("b"), "otherwise"]);
    expect(canFlip(switched)).toBe(true);
    expect(portLabel(switched, casePort("a"))).toBe("X = 1");
    expect(portLabel(switched, casePort("b"))).toBe("Case");
    expect(portLabel(switched, "otherwise")).toBe("Otherwise");
    expect(portsOf({ ...switched, flipped: true })).toEqual(["otherwise", casePort("b"), casePort("a")]);
    const end = action.nodes.find((entry) => entry.type === "end")!;
    action = connect(connect(action, node.id, casePort("a"), end.id), node.id, casePort("b"), end.id);
    const pruned = setCases(action, node.id, [cases[0]]);
    expect(pruned.edges.filter((edge) => edge.from === node.id).map((edge) => edge.port)).toEqual([casePort("a")]);
  });
  it("takes the first case that holds, or Otherwise", async () => {
    const counter = logic("Counter", [field("value")]);
    const clientVar = clientVariable("Count", counter);
    const build = (value: string) => {
      let action = client("Pick");
      const set = { type: "assign" as const, assignments: [{ id: createId(), variableId: clientVar.id, field: "value", value: `"${value}"` }] };
      action = chain(action, [set, { type: "switch" }]);
      const node = action.nodes.find((entry) => entry.type === "switch")!;
      const end = action.nodes.find((entry) => entry.type === "end")!;
      action = setCases(action, node.id, [{ id: "one", condition: 'Count.value = "1"' }, { id: "two", condition: 'Count.value = "2"' }]);
      // The chain wired Switch's old exit to End; wire every exit of the Switch to its own message, then End.
      const wired = action.edges.filter((edge) => edge.from !== node.id);
      action = { ...action, edges: wired };
      for (const [port, text] of [[casePort("one"), "first"], [casePort("two"), "second"], ["otherwise", "neither"]] as const) {
        action = addNode(action, "feedbackMessage", 0, 0);
        const message = action.nodes[action.nodes.length - 1];
        action = patchNode(action, message.id, { props: { message: `"${text}"` } });
        action = connect(connect(action, node.id, port, message.id), message.id, "out", end.id);
      }
      return action;
    };
    const check = async (value: string) => {
      const action = build(value);
      const project = projectOf("fullstack", [logic("X", []), counter, clientVar, action]);
      return (await run(project, action)).texts.filter((text) => text.endsWith(" message: first") || text.endsWith(" message: second") || text.endsWith(" message: neither"));
    };
    expect(await check("1")).toEqual(["Info message: first"]);
    expect(await check("2")).toEqual(["Info message: second"]);
    expect(await check("3")).toEqual(["Info message: neither"]);
  });
});

describe("running Client Actions", () => {
  it("keeps a Client Variable from one Client Action to the next, and keeps the Environment out of reach", async () => {
    const counter = logic("Counter", [field("value")]);
    const clientVar = clientVariable("Count", counter);
    const show = chain(client("Show"), [{ type: "feedbackMessage", props: { message: '"Count is " + Count.value', messageType: "success" } }]);
    const main = chain(client("Main"), [
      { type: "assign", assignments: [{ id: createId(), variableId: clientVar.id, field: "value", value: '"5"' }] },
      { type: "runClientAction", props: { actionId: show.id } },
    ]);
    const env = { ...(buildElement("siteProperty", "Secret") as VariableElement), dataType: "text" as const, value: "s" };
    const project = projectOf("fullstack", [counter, clientVar, env, show, main]);
    const result = await run(project, main);
    expect(result.ok).toBe(true);
    expect(result.texts).toContain("Success message: Count is 5");

    const peek = chain(client("Peek"), [{ type: "feedbackMessage", props: { message: "Secret" } }]);
    const peeking = await run({ ...project, elements: [...project.elements, peek] }, peek);
    expect(peeking.ok).toBe(false);
    expect(peeking.lines.some((line) => line.level === "error" && /"Secret" is not a variable/.test(line.text))).toBe(true);
  });
  it("ends at Navigate, and stops with the message of a Raise Exception", async () => {
    const screen = buildElement("screen", "Invoices");
    const go = chain(client("Go"), [{ type: "feedbackMessage", props: { message: '"leaving"' } }, { type: "navigate", props: { screenId: screen.id } }]);
    // Navigate ends the flow, so what the chain wired after it is not reached.
    const navigated = await run(projectOf("frontend", [screen, go]), go);
    expect(navigated.ok).toBe(true);
    expect(navigated.texts).toEqual(expect.arrayContaining(["Info message: leaving", "Navigate to Invoices"]));

    const fail = chain(client("Fail"), [{ type: "raiseException", props: { message: '"Not allowed"' } }]);
    const failed = await run(projectOf("frontend", [fail]), fail);
    expect(failed.ok).toBe(false);
    expect(failed.lines.filter((line) => line.level === "error").map((line) => line.text)).toEqual(["Not allowed"]);
    expect(failed.texts.some((text) => text.startsWith("HTTP"))).toBe(false);
  });
  it("calls an operation of its own project's service by running its Server Action, and hands the answer back", async () => {
    const request = logic("Req", [field("name")]);
    const result = logic("Res", [field("saved")]);
    const input = asStructure("Request", request);
    const output = asStructure("Result", result);
    const save = chain({ ...(buildElement("serverAction", "Save") as ServerActionElement), inputs: [input], outputs: [output] }, [
      { type: "assign", assignments: [{ id: createId(), variableId: output.id, field: "saved", value: '"saved " + Request.name' }] },
    ]);
    const api = { ...(buildElement("exposedService", "Api") as ExposedServiceElement), operations: [{ id: "op", name: "Save", httpMethod: "POST" as const, route: "/save", actionId: save.id }] };
    const sent = asStructure("Sent", request);
    const got = asStructure("Got", result);
    const action = chain({ ...client("Submit"), locals: [sent, got] }, [
      { type: "assign", assignments: [{ id: createId(), variableId: sent.id, field: "name", value: '"report"' }] },
      { type: "callServiceOperation", props: { serviceId: api.id, operationId: "op", [`in:${input.id}`]: "Sent", [`out:${output.id}`]: got.id } },
      { type: "feedbackMessage", props: { message: "Got.saved" } },
    ]);
    const project = projectOf("fullstack", [request, result, save, api, action]);
    const ran = await run(project, action);
    expect(ran.ok).toBe(true);
    expect(ran.texts).toContain("Calling Api.Save (POST /api/save)");
    expect(ran.texts).toContain("Info message: saved report");
    expect(validateProject(project).filter((issue) => issue.severity === "error")).toEqual([]);
  });
  it("only shows a call to a service of another project, since that backend is not here to run", async () => {
    const request = logic("Req", [field("name")]);
    const result = logic("Res", [field("saved")]);
    const save = { ...(buildElement("serverAction", "Save") as ServerActionElement), inputs: [asStructure("Request", request)], outputs: [asStructure("Result", result)] };
    const api = { ...(buildElement("exposedService", "Api") as ExposedServiceElement), operations: [{ id: "op", name: "Save", httpMethod: "POST" as const, route: "/save", actionId: save.id }] };
    const backend = projectOf("backend", [request, result, save, api]);
    const got = asStructure("Got", result);
    const action = chain({ ...client("Submit"), locals: [got] }, [
      { type: "callServiceOperation", props: { serviceId: api.id, operationId: "op", [`out:${save.outputs[0].id}`]: got.id } },
      { type: "feedbackMessage", props: { message: '"saved=[" + Got.saved + "]"' } },
    ]);
    const web = { ...projectOf("frontend", [action]), serviceImports: [{ projectId: backend.id, serviceId: api.id }] };
    const ran = await run(web, action, [web, backend]);
    expect(ran.ok).toBe(true);
    expect(ran.texts.some((text) => text.startsWith("Would call Api.Save (POST /api/save) of ") && text.includes("not connected"))).toBe(true);
    expect(ran.texts).toContain("Info message: saved=[]");
    expect(validateProject(web, [web, backend]).filter((issue) => issue.severity === "error")).toEqual([]);
  });
});

describe("what TrueChange says about Client Actions", () => {
  const errors = (project: Project, projects: Project[] = [project]) => validateProject(project, projects).filter((issue) => issue.severity === "error").map((issue) => issue.message);
  it("sends a frontend through a service instead of a Server Action", () => {
    const action = chain(client("Go"), [{ type: "runServerAction", props: { actionId: "x" } }]);
    expect(errors(projectOf("frontend", [action])).join("\n")).toMatch(/a frontend reaches the backend through a service. Use Call Service Operation instead./);
    expect(errors(projectOf("fullstack", [action])).join("\n")).toMatch(/needs another Server Action to run/);
  });
  it("needs a screen, a message, cases, an operation and another Client Action, and refuses a loop", () => {
    const messages = (steps: Step[], extra: Project["elements"] = []) => errors(projectOf("frontend", [chain(client("Go"), steps), ...extra])).join("\n");
    expect(messages([{ type: "navigate" }])).toMatch(/needs a screen to go to/);
    expect(messages([{ type: "feedbackMessage" }])).toMatch(/needs a message/);
    expect(messages([{ type: "switch" }])).toMatch(/needs at least one case/);
    expect(messages([{ type: "callServiceOperation" }])).toMatch(/needs a service and one of its operations/);
    expect(messages([{ type: "runClientAction" }])).toMatch(/needs another Client Action to run/);
    const a = client("A");
    const b = chain(client("B"), [{ type: "runClientAction", props: { actionId: a.id } }]);
    const looping = chain(a, [{ type: "runClientAction", props: { actionId: b.id } }]);
    expect(errors(projectOf("frontend", [looping, b])).join("\n")).toMatch(/would make A run itself again through B/);
    const self = chain(client("Me"), []);
    const calling = chain(self, [{ type: "runClientAction", props: { actionId: self.id } }]);
    expect(errors(projectOf("frontend", [calling])).join("\n")).toMatch(/needs another Client Action to run/);
  });
  it("is quiet about a Client Action that does its work", () => {
    const screen = buildElement("screen", "Invoices");
    const action = chain(client("Go"), [{ type: "feedbackMessage", props: { message: '"hi"' } }, { type: "navigate", props: { screenId: screen.id } }]);
    expect(errors(projectOf("frontend", [screen, action]))).toEqual([]);
  });
});

describe("the Client Actions of the Invoice examples", () => {
  const byName = (project: Project, name: string) => project.elements.find((element) => element.kind === "clientAction" && element.name === name) as ClientActionElement;
  it("let the portal load and approve invoices through the API's service, and the suite open an invoice", async () => {
    const projects = seedProjects();
    const portal = projects.find((project) => project.id === "invoice-portal")!;
    const suite = projects.find((project) => project.id === "invoice-suite")!;
    expect(portal.serviceImports).toHaveLength(1);
    const load = await run(portal, byName(portal, "LoadInvoices"), projects);
    expect(load.ok).toBe(true);
    expect(load.texts.some((text) => text.startsWith("Would call InvoicesApi.List (GET /api/invoices) of Invoice API"))).toBe(true);
    expect(load.texts).toContain("Success message: The invoices are loaded");
    const approve = await run(portal, byName(portal, "ApproveInvoice"), projects);
    expect(approve.ok).toBe(true);
    expect(approve.texts.some((text) => text.startsWith("Would call InvoicesApi.Approve (POST /api/invoices/approve)"))).toBe(true);
    const open = await run(suite, byName(suite, "OpenInvoice"), projects);
    expect(open.texts).toContain("Navigate to InvoiceDetail");
    expect(byName(suite, "OpenInvoice").nodes.some((node) => node.type === "end")).toBe(false);
  });
  it("are filled into a saved copy that never had them, and an edited one is left alone", () => {
    const bare = seedProjects().map((project) => ({
      ...project,
      serviceImports: undefined,
      elements: project.elements.map((element) => (element.kind === "clientAction" ? { id: element.id, name: element.name, kind: "clientAction" as const } : element)),
    }));
    const upgraded = upgradeProjects(bare as never);
    const portal = upgraded.find((project) => project.id === "invoice-portal")!;
    expect(byName(portal, "LoadInvoices").nodes.some((node) => node.type === "callServiceOperation")).toBe(true);
    expect(portal.serviceImports).toHaveLength(1);
    // Upgrading again changes nothing about them.
    const again = upgradeProjects(upgraded).find((project) => project.id === "invoice-portal")!;
    expect(byName(again, "LoadInvoices")).toEqual(byName(portal, "LoadInvoices"));
    expect(byName(again, "ApproveInvoice")).toEqual(byName(portal, "ApproveInvoice"));
    expect(again.serviceImports).toEqual(portal.serviceImports);
    // The user changed one: the next upgrade keeps their version.
    const edited = upgraded.map((project) => project.id !== "invoice-portal" ? project : { ...project, elements: project.elements.map((element) => element.kind === "clientAction" && element.name === "LoadInvoices" ? { ...element, nodes: [...element.nodes, { id: "mine", type: "comment" as const, name: "Mine", x: 0, y: 0, props: {}, assignments: [] }] } : element) });
    const kept = upgradeProjects(edited).find((project) => project.id === "invoice-portal")!;
    expect(byName(kept, "LoadInvoices").nodes.some((node) => node.id === "mine")).toBe(true);
  });
});
