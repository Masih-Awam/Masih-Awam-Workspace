import { describe, expect, it } from "vitest";
import { buildElement, createProject } from "../../src/domain/factories";
import { createId } from "../../src/domain/ids";
import type { ExposedServiceElement, Parameter, ServerActionElement, StructureElement } from "../../src/domain/model";
import type { Project } from "../../src/domain/project";
import { canImportService, importableServices, importedServices, importedStructures, operationTarget, serviceImportProblems, servicesFor, structuresFor, usesOfService } from "../../src/domain/service-imports";
import { structuresIn } from "../../src/domain/types";

const make = (kind: Project["kind"], name: string, elements: Project["elements"] = []): Project => ({
  ...createProject({ name, description: "", kind, stackId: kind === "frontend" ? "react" : "go", colorId: "amber" }),
  elements,
});
const field = (name: string, extra: Partial<Parameter> = {}): Parameter => ({ id: createId(), name, dataType: "text", ...extra });
const structure = (name: string, attributes: Parameter[]): StructureElement => ({ ...(buildElement("structure", name) as StructureElement), layer: "logic", attributes });
const asStructure = (name: string, target: StructureElement): Parameter => ({ id: createId(), name, dataType: "structure", refStructureId: target.id });

/** A backend that exposes Save: it takes a Request (with a nested Address) and gives back a Result. */
function backend() {
  const address = structure("Address", [field("city")]);
  const request = structure("SaveRequest", [field("name"), field("home", { dataType: "structure", refStructureId: address.id })]);
  const result = structure("SaveResult", [field("saved")]);
  const unused = structure("NotUsed", [field("x")]);
  const action = { ...(buildElement("serverAction", "Save") as ServerActionElement), inputs: [asStructure("Request", request)], outputs: [asStructure("Result", result)] };
  const api = { ...(buildElement("exposedService", "Api") as ExposedServiceElement), operations: [{ id: "op", name: "Save", httpMethod: "POST" as const, route: "/save", actionId: action.id }] };
  const project = make("backend", "Billing", [address, request, result, unused, action, api]);
  return { project, api, action, address, request, result, unused };
}

describe("importing services", () => {
  it("lets a frontend or full-stack project use a backend or full-stack project's services, and nothing else", () => {
    expect(canImportService("backend", "frontend")).toBe(true);
    expect(canImportService("fullstack", "frontend")).toBe(true);
    expect(canImportService("backend", "fullstack")).toBe(true);
    expect(canImportService("frontend", "frontend")).toBe(false);
    expect(canImportService("database", "frontend")).toBe(false);
    expect(canImportService("backend", "backend")).toBe(false);
    expect(canImportService("backend", "database")).toBe(false);
  });
  it("lists what a project could import, never from itself, and what it did import while it still leads somewhere", () => {
    const { project: source, api } = backend();
    const web = make("frontend", "Web");
    const suite = make("fullstack", "Suite", [{ ...api, id: "suite-api" }]);
    const projects = [source, web, suite];
    expect(importableServices(web, projects).map((entry) => `${entry.source.name}.${entry.service.name}`)).toEqual(["Billing.Api", "Suite.Api"]);
    expect(importableServices(suite, projects).map((entry) => entry.source.name)).toEqual(["Billing"]);
    expect(importedServices(web, projects)).toEqual([]);
    const imports = { ...web, serviceImports: [{ projectId: source.id, serviceId: api.id }, { projectId: source.id, serviceId: "gone" }, { projectId: web.id, serviceId: api.id }] };
    expect(importedServices(imports, projects).map((entry) => entry.service.id)).toEqual([api.id]);
    expect(serviceImportProblems(imports, projects)).toEqual(["An imported service of Billing no longer exists.", "A project does not import its own services."]);
    expect(serviceImportProblems({ ...web, serviceImports: [{ projectId: "nobody", serviceId: "x" }] }, projects)).toEqual(["An imported service's project no longer exists."]);
    expect(serviceImportProblems({ ...web, serviceImports: [{ projectId: web.id, serviceId: "x" }] }, [web])).toEqual(["A project does not import its own services."]);
  });
  it("offers a full-stack project its own services too, and a frontend only the imported ones", () => {
    const { project: source, api } = backend();
    const suite = { ...make("fullstack", "Suite", [{ ...(buildElement("exposedService", "Own") as ExposedServiceElement), id: "own" }]), serviceImports: [{ projectId: source.id, serviceId: api.id }] };
    expect(servicesFor(suite, [source, suite]).map((entry) => [entry.service.name, entry.own])).toEqual([["Own", true], ["Api", false]]);
    const web = { ...make("frontend", "Web", [{ ...(buildElement("exposedService", "Stray") as ExposedServiceElement), id: "stray" }]), serviceImports: [{ projectId: source.id, serviceId: api.id }] };
    expect(servicesFor(web, [source, web]).map((entry) => entry.service.name)).toEqual(["Api"]);
  });
  it("finds an operation with the Server Action it runs", () => {
    const { project: source, api, action } = backend();
    const web = { ...make("frontend", "Web"), serviceImports: [{ projectId: source.id, serviceId: api.id }] };
    const found = operationTarget(web, [source, web], api.id, "op")!;
    expect(found.operation.name).toBe("Save");
    expect(found.action?.id).toBe(action.id);
    expect(found.own).toBe(false);
    expect(operationTarget(web, [source, web], api.id, "nope")).toBeNull();
    expect(operationTarget(web, [source, web], "nope", "op")).toBeNull();
    expect(operationTarget(make("frontend", "Lonely"), [source], api.id, "op")).toBeNull();
  });
  it("brings the structures an operation uses, and those they use in turn, and no others", () => {
    const { project: source, api, address, request, result, unused } = backend();
    const web = { ...make("frontend", "Web", [structure("Own", [field("a")])]), serviceImports: [{ projectId: source.id, serviceId: api.id }] };
    const imported = importedStructures(web, [source, web]).map((entry) => entry.name).sort();
    expect(imported).toEqual(["Address", "SaveRequest", "SaveResult"]);
    expect(imported).not.toContain(unused.name);
    const all = structuresFor(web, [source, web]);
    expect(all.map((entry) => entry.name)).toEqual(["Own", ...importedStructures(web, [source, web]).map((entry) => entry.name)]);
    // They keep their ids, so a variable typed with one still points at it.
    expect(all.find((entry) => entry.name === "SaveRequest")?.id).toBe(request.id);
    expect(all.some((entry) => entry.id === address.id) && all.some((entry) => entry.id === result.id)).toBe(true);
    expect(structuresFor(web, [web])).toEqual(structuresIn(web.elements));
  });
  it("says where a service is called", () => {
    const { api } = backend();
    let web = make("frontend", "Web");
    let client = buildElement("clientAction", "Go");
    if (client.kind !== "clientAction") throw new Error("expected a client action");
    client = { ...client, nodes: [...client.nodes, { id: "n", type: "callServiceOperation", name: "CallSave", x: 0, y: 0, props: { serviceId: api.id, operationId: "op" }, assignments: [] }] };
    web = { ...web, elements: [client] };
    expect(usesOfService(web, api.id)).toEqual(['Node "CallSave" of Go']);
    expect(usesOfService(web, "other")).toEqual([]);
  });
});
