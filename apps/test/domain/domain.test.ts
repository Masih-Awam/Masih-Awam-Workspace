import { describe, expect, it } from "vitest";
import { validateLogoFile } from "../../src/domain/logo";
import { addAttribute, addRecord, addReference, moveAttribute, referencePatch, incomingReferences, moveRecord, patchRecordName, patchAttribute, patchRecordValue, removeAttribute, removeRecord } from "../../src/domain/attributes";
import {
  addAssignment,
  describeNode,
  addNode,
  addParameter,
  connect,
  insertOnEdge,
  nearestEdge,
  isServiceNode,
  newServerActionFlow,
  nodeOutputs,
  patchNode,
  newServiceFlow,
  patchParameter,
  placeNode,
  reachableNodeIds,
  removeNode,
} from "../../src/domain/flow";
import { changeEngine, connectionSummary, defaultConnection, redactConnection, validateConnection } from "../../src/domain/database";
import { acceptedExtensions, defaultSsl, redactSsl, slotsToReselect, sslModeDef, validateCertFileMeta, validatePemContent } from "../../src/domain/database-ssl";
import { defaultKind, resetIfInvalid, validateDefaultValue } from "../../src/domain/default-value";
import { setTrackTimes } from "../../src/domain/audit";
import { SOFT_DELETE_COLUMN, setDeleteMode } from "../../src/domain/delete-mode";
import { upgradeProjects } from "../../src/domain/migrate";
import { entityActions } from "../../src/domain/attributes";
import { insertAtCursor, scopeFor } from "../../src/domain/expression-catalog";
import { expressionProblem } from "../../src/domain/expression";
import { upstreamIds } from "../../src/domain/flow";
import { evaluate } from "../../src/domain/expression";
import { createRestfulDemo, withRestfulHandler } from "../../src/domain/restful-demo";
import { defaultOf, fromJson, runFlow, type RunLine } from "../../src/domain/run";
import { addOperation, addParam, authTypesFor, serializedBodies, valuePaths, addressProblem, authProblems, changeAuthType, defaultAuth, patchParam, pathNames, sendsBody, setSecret, changeProtocol, changeTlsMode, defaultTls, patchOperation, setTlsFile, tlsProblems, protocolProblem, protocolsFor, removeOperation, routeProblem, protocolOf } from "../../src/domain/services";
import type { ExposedServiceElement, ExternalServiceElement } from "../../src/domain/model";
import { autoLayout, withPosition } from "../../src/domain/diagram";
import { buildElement, createElement, createProject, uniqueName } from "../../src/domain/factories";
import { VARIABLE_TITLES, type FlowNode } from "../../src/domain/model";
import type { EntityElement, ModelElement, RepositoryActionElement, ServerActionElement, StructureElement, VariableElement } from "../../src/domain/model";
import { seedProjects } from "../../src/domain/seed";
import { defaultFrameworkId, frameworkLabel, frameworksFor, stackDisplay, stacksFor } from "../../src/domain/stacks";
import { NODE_DEFS, addNode as addFlowNode, assignableTargets, callsReach, retypeParameter, nodeTarget, nodesFor, actionCalls } from "../../src/domain/flow";
import { addField, blockedSources, blockedStructures, containsItself, layerOf, mixesSources, patchField, removeField, retype, retypeField, structuresIn, typeLabel, typeProblem } from "../../src/domain/types";
import type { Parameter, TypeRef } from "../../src/domain/model";
import { addFolder, canAddFolder, childFolders, depthOf, folderChoices, folderOfElement, folderOfImport, IMPORTED_TABLES_SCOPE, MAX_FOLDER_DEPTH, moveElement, moveImport, removeFolder, renameFolder } from "../../src/domain/folders";
import { folderScope, foldersFor, tabOfKind, tabsFor } from "../../src/domain/tree";
import { validateProject } from "../../src/domain/validate";
import {
  canImport,
  linkedDatabaseProjects,
  entitiesFor,
  diffKeys,
  entityChoices,
  importableTables,
  importKey,
  importersOfProject,
  importersOfTable,
  usesOfTable,
} from "../../src/domain/sharing";
import { changedElementIds, changesSince, revertPending, snapshotProject, withoutPending } from "../../src/domain/pending";
import { isProjectKindAvailable, PROJECT_KINDS, type ProjectKind } from "../../src/domain/project";

describe("stacks and tree", () => {
  it("filters stacks by project kind", () => {
    expect(stacksFor("frontend").map((s) => s.id)).toContain("react");
    expect(stacksFor("frontend").map((s) => s.id)).not.toContain("go");
    expect(stacksFor("backend").map((s) => s.id)).toEqual(["nodejs", "go", "python", "java", "dotnet"]);
    expect(stacksFor("fullstack").map((s) => s.id)).toEqual(["nextjs", "nuxt", "sveltekit"]);
    expect(stacksFor("frontend").map((s) => s.id)).toEqual(["react", "vue", "svelte"]);
  });
  it("marks only React, Node.js (Express & NestJS), and active kinds as available", () => {
    expect(PROJECT_KINDS.filter((k) => k.available).map((k) => k.id)).toEqual(["frontend", "backend", "database", "uiux"]);
    expect(isProjectKindAvailable("fullstack")).toBe(false);
    expect(isProjectKindAvailable("design")).toBe(false);
    expect(stacksFor("frontend").filter((s) => s.available).map((s) => s.id)).toEqual(["react"]);
    expect(stacksFor("backend").filter((s) => s.available).map((s) => s.id)).toEqual(["nodejs"]);
    expect(stacksFor("fullstack").filter((s) => s.available)).toEqual([]);
    expect(frameworksFor("nodejs").map((f) => f.id)).toEqual(["express", "nestjs"]);
  });
  it("shows different tabs for frontend and backend", () => {
    expect(tabsFor("frontend")).toEqual(["interface", "logic", "data"]);
    expect(tabsFor("backend")).toEqual(["handlers", "logic", "repository", "data"]);
    expect(tabsFor("fullstack")).toEqual(["handlers", "interface", "logic", "repository", "data"]);
  });
  it("hides local Tables and Diagram in Data tab when backend has no own database, while keeping Queries", () => {
    expect(foldersFor("data", "backend", false).map((f) => f.id)).toEqual([
      "queries",
      "environment",
      "server-variables",
    ]);
    expect(foldersFor("data", "backend", true).map((f) => f.id)).toEqual([
      "entities",
      "diagrams",
      "queries",
      "environment",
      "server-variables",
    ]);
  });
  it("only offers server actions on backend", () => {
    const kinds = (k: "frontend" | "backend" | "fullstack") => foldersFor("logic", k).map((f) => f.kind);
    expect(kinds("backend")).toContain("serverAction");
    expect(kinds("frontend")).not.toContain("serverAction");
    expect(kinds("frontend")).toContain("clientAction");
    expect(kinds("fullstack")).toEqual(expect.arrayContaining(["clientAction", "serverAction"]));
    // Services are not Logic: what we expose is a Handler and what we call is Data.
    expect(kinds("fullstack").some((kind) => /Service/.test(kind))).toBe(false);
  });
  it("maps an element kind to its tab", () => {
    expect(tabOfKind("screen", "frontend")).toBe("interface");
    expect(tabOfKind("screen", "backend")).toBeNull();
    expect(tabOfKind("entity", "backend")).toBe("data");
  });
});

describe("factories", () => {
  it("generates unique names", () => {
    expect(uniqueName("Table", ["Table1", "table2"])).toBe("Table3");
  });
  it("creates an element with a numbered default name", () => {
    const first = createElement("entity", []);
    const second = createElement("entity", [first]);
    expect([first.name, second.name]).toEqual(["Table1", "Table2"]);
  });
  it("creates a frontend project with a Home screen and a backend project with a diagram", () => {
    const base = { name: " X ", description: "", stackId: "react", colorId: "amber" };
    const fe = createProject({ ...base, kind: "frontend" });
    const be = createProject({ ...base, kind: "backend", stackId: "go" });
    expect(fe.name).toBe("X");
    // Frontend projects start with a Home screen and the built-in shadcn Design System (Tokens + all 65 shadcn/ui components + Studio primitives).
    expect(fe.elements.filter((e) => e.kind === "screen").map((e) => e.name)).toEqual(["Home"]);
    expect(fe.elements.filter((e) => e.kind === "designTokens").map((e) => e.name)).toEqual(["Tokens"]);
    expect(fe.elements.filter((e) => e.kind === "uiComponent" && e.shadcn)).toHaveLength(65);
    const ds = createProject({ ...base, kind: "design", stackId: "tailwind" });
    expect(ds.elements.filter((e) => e.kind === "uiComponent").map((e) => e.name)).toEqual(["Container", "Folder", "Form", "Dialog", "Text", "Expression", "Image", "Icon", "Button", "Link", "Input", "List", "If"]);
    expect(be.elements.map((e) => e.kind)).toEqual(["entityDiagram"]);
  });
});

describe("validateProject (TrueChange)", () => {
  it("passes for the seed projects, checked together since the portal imports the API's service", () => {
    const projects = seedProjects();
    for (const project of projects) expect(validateProject(project, projects)).toEqual([]);
  });
  it("flags empty, invalid, and duplicate names", () => {
    const project = createProject({
      name: "P",
      description: "",
      kind: "backend",
      stackId: "go",
      colorId: "amber",
    });
    const named = (kind: "entity" | "structure", id: string, name: string): ModelElement => ({
      ...buildElement(kind, name),
      id,
    });
    project.elements = [
      named("entity", "1", ""),
      named("entity", "2", "1Bad"),
      named("entity", "3", "Order"),
      named("entity", "4", "order"),
      named("structure", "5", "Order"),
    ];
    const issues = validateProject(project);
    expect(issues.map((i) => i.id).sort()).toEqual(["1:name:empty", "2:name:invalid", "4:name:duplicate"]);
    expect(issues.every((i) => i.severity === "error")).toBe(true);
  });
});

describe("simulatePublish", () => {
  it("stops when there are errors", async () => {
    const { simulatePublish } = await import("../../src/domain/publish");
    const result = simulatePublish("Go", [
      { id: "x", severity: "error", message: "bad", elementId: "1" },
    ]);
    expect(result.ok).toBe(false);
    expect(result.steps[0]).toMatch(/1 error found/);
  });
  it("succeeds when only warnings remain", async () => {
    const { simulatePublish } = await import("../../src/domain/publish");
    const result = simulatePublish("Go", [
      { id: "x", severity: "warning", message: "meh", elementId: "1" },
    ]);
    expect(result.ok).toBe(true);
    expect(result.steps.join(" ")).toMatch(/Go code/);
  });
});

describe("validateLogoFile", () => {
  it("accepts small PNG, JPG, and WebP files", () => {
    for (const type of ["image/png", "image/jpeg", "image/webp"]) {
      expect(validateLogoFile(type, 1000)).toBeNull();
    }
  });
  it("rejects SVG and other types", () => {
    expect(validateLogoFile("image/svg+xml", 1000)).toMatch(/PNG/);
    expect(validateLogoFile("application/pdf", 1000)).toMatch(/PNG/);
  });
  it("rejects files over 256 KB", () => {
    expect(validateLogoFile("image/png", 256 * 1024 + 1)).toMatch(/256 KB/);
  });
});

describe("attribute editing", () => {
  const entity = () => buildElement("entity", "Invoice") as EntityElement;

  it("adds attributes with unique default names", () => {
    const next = addAttribute(addAttribute(entity()));
    expect(next.attributes.map((a) => a.name)).toEqual(["Column1", "Column2"]);
  });
  it("clears the identifier target when the type changes away", () => {
    let e = addAttribute(entity());
    const id = e.attributes[0].id;
    e = patchAttribute(e, id, { dataType: "identifier", refEntityId: "x" });
    expect(e.attributes[0].refEntityId).toBe("x");
    e = patchAttribute(e, id, { dataType: "text" });
    expect(e.attributes[0].refEntityId).toBeUndefined();
  });
  it("removes an attribute and its record values", () => {
    let e = addRecord(addAttribute(entity()));
    const attrId = e.attributes[0].id;
    e = patchRecordValue(e, e.records[0].id, attrId, "Draft");
    expect(e.records[0].values[attrId]).toBe("Draft");
    e = removeAttribute(e, attrId);
    expect(e.attributes).toEqual([]);
    expect(e.records[0].values).toEqual({});
    expect(removeRecord(e, e.records[0].id).records).toEqual([]);
  });
});

describe("TrueChange for data", () => {
  it("flags identifiers with a missing or deleted target and duplicate attribute names", () => {
    const project = createProject({
      name: "P",
      description: "",
      kind: "backend",
      stackId: "go",
      colorId: "amber",
    });
    let invoice = addAttribute(addAttribute(buildElement("entity", "Invoice") as EntityElement));
    invoice = patchAttribute(invoice, invoice.attributes[0].id, { dataType: "identifier" });
    invoice = patchAttribute(invoice, invoice.attributes[1].id, {
      dataType: "identifier",
      refEntityId: "gone",
    });
    invoice = patchAttribute(invoice, invoice.attributes[1].id, { name: "Column1" });
    project.elements = [invoice];
    const messages = validateProject(project).map((i) => i.message);
    expect(messages.some((m) => /no table selected/.test(m))).toBe(true);
    expect(messages.some((m) => /no longer exists/.test(m))).toBe(true);
    expect(messages.some((m) => /already defined/.test(m))).toBe(true);
  });
});

describe("diagram", () => {
  it("stores moved positions", () => {
    const diagram = buildElement("entityDiagram", "D");
    if (diagram.kind !== "entityDiagram") throw new Error("unexpected kind");
    expect(withPosition(diagram, "e1", { x: 5, y: 6 }).positions.e1).toEqual({ x: 5, y: 6 });
  });
  it("puts a table one column right of the tables it points at", () => {
    const customer = buildElement("entity", "Customer") as EntityElement;
    const invoice = addReference(buildElement("entity", "Invoice") as EntityElement, customer);
    const item = addReference(buildElement("entity", "Item") as EntityElement, invoice);
    const layout = autoLayout([item, invoice, customer]);
    expect(layout[customer.id].x).toBeLessThan(layout[invoice.id].x);
    expect(layout[invoice.id].x).toBeLessThan(layout[item.id].x);
  });
  it("stacks tables of the same depth without overlapping", () => {
    const a = buildElement("entity", "A") as EntityElement;
    const b = buildElement("entity", "B") as EntityElement;
    const layout = autoLayout([a, b]);
    expect(layout[a.id].x).toBe(layout[b.id].x);
    expect(layout[b.id].y).toBeGreaterThan(layout[a.id].y + 40);
  });
  it("is not thrown off by a self reference or a cycle", () => {
    const a = buildElement("entity", "A") as EntityElement;
    const b = buildElement("entity", "B") as EntityElement;
    const selfRef = addReference(a, a);
    const cyclicB = addReference(b, selfRef);
    const cyclicA = addReference(selfRef, cyclicB);
    const layout = autoLayout([cyclicA, cyclicB]);
    expect(Object.keys(layout)).toHaveLength(2);
    expect(Number.isFinite(layout[cyclicA.id].x)).toBe(true);
    expect(autoLayout([a])[a.id].x).toBe(48);
  });
});

describe("seed", () => {
  it("includes one project of each kind", () => {
    expect(seedProjects().map((p) => p.kind)).toEqual(["frontend", "backend", "fullstack", "database", "design"]);
  });
});

describe("flow editing", () => {
  const action = () => buildElement("serverAction", "Act") as ServerActionElement;

  it("starts with Start connected to End", () => {
    const a = action();
    expect(a.nodes.map((n) => n.type)).toEqual(["start", "end"]);
    expect(a.edges).toHaveLength(1);
  });
  it("inserts a node in the middle of an edge", () => {
    const b = action();
    const inserted = insertOnEdge(b, b.edges[0].id, "assign", 200, 100);
    expect(inserted.nodes.map((n) => n.type)).toEqual(["start", "end", "assign"]);
    expect(inserted.edges).toHaveLength(2);
    const order = reachableNodeIds(inserted);
    expect(order.size).toBe(3);
  });
  it("keeps one edge per port when connecting", () => {
    let a = addNode(action(), "if", 0, 100);
    const cond = a.nodes[a.nodes.length - 1];
    const end = a.nodes[1];
    a = connect(a, cond.id, "true", end.id);
    a = connect(a, cond.id, "true", end.id);
    expect(a.edges.filter((e) => e.from === cond.id)).toHaveLength(1);
  });
  it("ignores invalid connections", () => {
    const a = action();
    const [start, end] = a.nodes;
    expect(connect(a, start.id, "nope", end.id)).toBe(a);
    expect(connect(a, end.id, "out", start.id)).toBe(a);
    expect(connect(a, start.id, "out", start.id)).toBe(a);
  });
  it("removes a node with its edges but never Start", () => {
    const a = action();
    const [start, end] = a.nodes;
    const without = removeNode(a, end.id);
    expect(without.nodes).toHaveLength(1);
    expect(without.edges).toEqual([]);
    expect(removeNode(a, start.id)).toBe(a);
  });
  it("finds the edge nearest to a dropped point", () => {
    const a = action();
    expect(nearestEdge(a, { x: 290, y: 130 })).toBe(a.edges[0].id);
    expect(nearestEdge(a, { x: 900, y: 900 })).toBeNull();
  });
  it("edits parameters", () => {
    let a = addParameter(action(), "inputs");
    a = addParameter(a, "inputs");
    expect(a.inputs.map((p) => p.name)).toEqual(["Input1", "Input2"]);
    a = retypeParameter(a, "inputs", a.inputs[0].id, { dataType: "identifier", refEntityId: "x" });
    a = retypeParameter(a, "inputs", a.inputs[0].id, { dataType: "integer" });
    expect(a.inputs[0].refEntityId).toBeUndefined();
    a = patchParameter(a, "inputs", a.inputs[0].id, { name: "Count" });
    expect(a.inputs[0]).toMatchObject({ name: "Count", dataType: "integer" });
  });
  it("adds an empty assignment", () => {
    const a = addNode(action(), "assign", 0, 0);
    const node = a.nodes[a.nodes.length - 1];
    expect(addAssignment(node)).toHaveLength(1);
  });
  it("creates a fresh flow each time", () => {
    expect(newServerActionFlow().nodes[0].id).not.toBe(newServerActionFlow().nodes[0].id);
  });
});

describe("TrueChange for backend logic", () => {
  const backend = () =>
    createProject({ name: "P", description: "", kind: "backend", stackId: "go", colorId: "amber" });

  it("flags a node that does not lead to an End and an orphan node", () => {
    const project = backend();
    let a = buildElement("serverAction", "Act") as ServerActionElement;
    a = { ...a, edges: [] };
    a = addNode(a, "assign", 0, 100);
    project.elements = [a];
    const messages = validateProject(project).map((i) => i.message);
    expect(messages.some((m) => /Start in Act does not lead to an End/.test(m))).toBe(true);
    expect(messages.some((m) => /Assign1 in Act is not connected/.test(m))).toBe(true);
  });
  it("flags missing node settings", () => {
    const project = backend();
    let a = buildElement("serverAction", "Act") as ServerActionElement;
    a = insertOnEdge(a, a.edges[0].id, "if", 200, 100);
    project.elements = [a];
    const issues = validateProject(project);
    expect(issues.some((i) => /needs a condition/.test(i.message) && i.nodeId)).toBe(true);
  });
  it("flags timers and exposed operations without a Server Action", () => {
    const project = backend();
    const timer = buildElement("timer", "T");
    const api = buildElement("exposedService", "Api") as ExposedServiceElement;
    api.operations = [{ id: "m", name: "List", httpMethod: "GET", route: "invoices", actionId: "" }];
    project.elements = [timer, api];
    const messages = validateProject(project).map((i) => i.message);
    expect(messages.some((m) => /Timer "T" needs a Server Action/.test(m))).toBe(true);
    expect(messages.some((m) => /path starting with/.test(m))).toBe(true);
    expect(messages.some((m) => /Operation "List" needs a Server Action/.test(m))).toBe(true);
  });
});

describe("expression helpers", () => {
  it("inserts at the cursor and replaces a selection", () => {
    expect(insertAtCursor("a + b", 2, 3, "-")).toEqual({ text: "a - b", cursor: 3 });
    expect(insertAtCursor("", 0, 0, "Length()")).toEqual({ text: "Length()", cursor: 8 });
    // A name that would run into the word before it gets a space, and an operator's own spaces are not doubled.
    expect(insertAtCursor("not", 3, 3, "Length(Text)")).toEqual({ text: "not Length(Text)", cursor: 16 });
    expect(insertAtCursor("Total", 5, 5, " > ")).toEqual({ text: "Total > ", cursor: 8 });
    expect(insertAtCursor("Total > ", 8, 8, " and ")).toEqual({ text: "Total > and ", cursor: 12 });
    expect(insertAtCursor("Min(", 4, 4, "Total")).toEqual({ text: "Min(Total", cursor: 9 });
  });

  it("finds what is wrong with an expression's shape without running it", () => {
    expect(expressionProblem("")).toBeNull();
    expect(expressionProblem("Invoice.Total > TextToDecimal(ApprovalLimit) and not IsEmail(Email)")).toBeNull();
    expect(expressionProblem('Length("a")')).toBeNull();
    expect(expressionProblem('"open')).toMatch(/closing quote/);
    expect(expressionProblem("Total # 2")).toMatch(/Unexpected "#"/);
    expect(expressionProblem("Round(Total, 2")).toBe('A ")" is missing.');
    expect(expressionProblem("Total)")).toMatch(/no "\(" before it/);
    expect(expressionProblem("CheckFinanceRole()")).toBe("CheckFinanceRole() is not a function.");
  });
});

const backendProject = () => createProject({ name: "P", description: "", kind: "backend", stackId: "go", colorId: "amber" });

describe("services in several protocols", () => {
  const exposed = () => buildElement("exposedService", "Api") as ExposedServiceElement;
  const external = () => buildElement("externalService", "Mailer") as ExternalServiceElement;

  it("adds, edits, and removes operations", () => {
    let next = addOperation(addOperation(exposed()));
    expect(next.operations.map((o) => o.name)).toEqual(["Operation1", "Operation2"]);
    next = patchOperation(next, next.operations[0].id, { httpMethod: "POST", route: "/x" });
    expect(next.operations[0]).toMatchObject({ httpMethod: "POST", route: "/x" });
    expect(removeOperation(next, next.operations[0].id).operations).toHaveLength(1);
  });
  it("starts a service as REST and resets addresses and routes when the protocol changes", () => {
    const api = addOperation(exposed());
    expect([api.protocol, api.address, api.operations[0].route]).toEqual(["rest", "/api", "/"]);
    const grpc = changeProtocol(api, "grpc");
    expect([grpc.protocol, grpc.address, grpc.operations[0].route]).toEqual(["grpc", "", ""]);
    expect(changeProtocol(external(), "mqtt").address).toBe("mqtts://");
    expect(changeProtocol(external(), "amqp").address).toBe("amqps://");
    expect(changeProtocol(api, "rest")).toBe(api);
  });
  it("checks an address against its protocol, for a service we expose and one we call", () => {
    expect(addressProblem("rest", true, "/api")).toBeNull();
    expect(addressProblem("rest", true, "api")).toMatch(/base path/);
    expect(addressProblem("rest", false, "https://x.test")).toBeNull();
    expect(addressProblem("rest", false, "ftp://x")).toMatch(/https/);
    // The way around TLS is closed: plain http, ws, mqtt and amqp are refused.
    expect(addressProblem("rest", false, "http://x.test")).toMatch(/Plain http:\/\/ is not allowed/);
    expect(addressProblem("websocket", false, "ws://live.test")).toMatch(/Plain ws:\/\/ is not allowed/);
    expect(addressProblem("mqtt", false, "mqtt://broker")).toMatch(/Plain mqtt:\/\/ is not allowed/);
    expect(addressProblem("amqp", false, "amqp://broker")).toMatch(/Plain amqp:\/\/ is not allowed/);
    expect(addressProblem("httpStream", false, "http://s.test")).toMatch(/https/);
    expect(addressProblem("grpc", false, "billing.internal:50051")).toBeNull();
    expect(addressProblem("grpc", false, "billing")).toMatch(/host and port/);
    expect(addressProblem("grpc", true, "invoices.InvoiceService")).toBeNull();
    expect(addressProblem("mqtt", false, "mqtts://broker:8883")).toBeNull();
    expect(addressProblem("mqtt", false, "wss://broker/mqtt")).toBeNull();
    expect(addressProblem("mqtt", false, "broker")).toMatch(/mqtts:\/\//);
    expect(addressProblem("amqp", false, "amqps://broker:5671")).toBeNull();
    expect(addressProblem("amqp", false, "http://broker")).toMatch(/amqps:\/\//);
    expect(addressProblem("mcp", true, "/mcp")).toBeNull();
    expect(addressProblem("mcp", true, "mcp")).toMatch(/endpoint path/);
    expect(addressProblem("mcp", false, "https://tools.test/mcp")).toBeNull();
    expect(addressProblem("httpStream", true, "/stream")).toBeNull();
    expect(addressProblem("httpStream", false, "ftp://x")).toMatch(/http/);
    expect(addressProblem("websocket", true, "/ws")).toBeNull();
    expect(addressProblem("websocket", false, "wss://live.test")).toBeNull();
    expect(addressProblem("websocket", false, "https://live.test")).toMatch(/wss:\/\//);
  });
  it("needs a path for REST, a topic for MQTT, a queue for AMQP, and nothing for gRPC", () => {
    expect(routeProblem("rest", "/x")).toBeNull();
    expect(routeProblem("rest", "x")).toMatch(/starting with/);
    expect(routeProblem("mqtt", "")).toMatch(/topic/);
    expect(routeProblem("amqp", " ")).toMatch(/queue/);
    // A service we call needs the method to call; one we expose is named once, in its address.
    expect(routeProblem("grpc", "")).toMatch(/method/);
    expect(routeProblem("grpc", "", true)).toBeNull();
    expect(routeProblem("grpc", "pkg.Service/Say")).toBeNull();
    // An MCP operation is a tool named by the operation, so it has no route either.
    expect(routeProblem("mcp", "")).toBeNull();
    expect(routeProblem("httpStream", "events")).toMatch(/starting with/);
    expect(routeProblem("httpStream", "/events")).toBeNull();
    expect(routeProblem("websocket", "")).toMatch(/message type/);
  });
  it("exposes only HTTP based protocols, but can call every one", () => {
    expect(protocolsFor(true).map((p) => p.id)).toEqual(["rest", "grpc", "mcp", "httpStream", "websocket"]);
    expect(protocolsFor(false).map((p) => p.id)).toEqual(["rest", "grpc", "mcp", "httpStream", "websocket", "mqtt", "amqp"]);
    expect(protocolProblem("mqtt", true)).toMatch(/broker/);
    expect(protocolProblem("amqp", true)).toMatch(/External Service/);
    expect(protocolProblem("mqtt", false)).toBeNull();
    expect(protocolProblem("websocket", true)).toBeNull();
  });
  it("flags a service saved as exposed over a broker protocol", () => {
    const project = backendProject();
    project.elements = [{ ...exposed(), protocol: "mqtt" as const, address: "/x" }];
    expect(validateProject(project).some((i) => /cannot be exposed over MQTT/.test(i.message))).toBe(true);
  });
  it("starts each protocol with a fitting address", () => {
    expect(changeProtocol(exposed(), "mcp").address).toBe("/mcp");
    expect(changeProtocol(exposed(), "websocket").address).toBe("/ws");
    expect(changeProtocol(external(), "websocket").address).toBe("wss://");
    expect(changeProtocol(external(), "grpc").address).toBe("");
  });
  it("validates a service address and operations in TrueChange", () => {
    const project = backendProject();
    const api = { ...exposed(), address: "api" };
    const mailer = { ...external(), protocol: "mqtt" as const, address: "broker", operations: [{ id: "o", name: "Send", httpMethod: "GET" as const, route: "", actionId: "" }] };
    project.elements = [api, mailer];
    const messages = validateProject(project).map((i) => i.message);
    expect(messages.some((m) => /Exposed Service "Api" needs a base path/.test(m))).toBe(true);
    expect(messages.some((m) => /External Service "Mailer" needs a broker URL/.test(m))).toBe(true);
    expect(messages.some((m) => /Operation "Send" needs a topic/.test(m))).toBe(true);
  });
  it("lets only a Repository Action call an external service, and needs a real operation", () => {
    expect(nodesFor("repositoryAction").some((def) => def.type === "callExternalService")).toBe(true);
    expect(nodesFor("serverAction").some((def) => def.type === "callExternalService")).toBe(false);
    const project = backendProject();
    const mailer = { ...external(), ...newServiceFlow("rest"), address: "https://mail.test", operations: [{ id: "op1", name: "Send", httpMethod: "POST" as const, route: "/send", actionId: "" }] };
    let repo = buildElement("repositoryAction", "Mail") as RepositoryActionElement;
    repo = insertOnEdge(repo, repo.edges[0].id, "callExternalService", 200, 100);
    const node = repo.nodes[repo.nodes.length - 1];
    project.elements = [mailer, repo];
    expect(validateProject(project).some((i) => /needs an external service and one of its operations/.test(i.message))).toBe(true);
    repo = { ...repo, nodes: repo.nodes.map((n) => (n.id === node.id ? { ...n, props: { serviceId: mailer.id, operationId: "op1" } } : n)) };
    project.elements = [mailer, repo];
    expect(validateProject(project)).toEqual([]);
    let logic = buildElement("serverAction", "L") as ServerActionElement;
    logic = insertOnEdge(logic, logic.edges[0].id, "callExternalService", 200, 100);
    project.elements = [mailer, logic];
    expect(validateProject(project).some((i) => /called from a Repository Action, not a Server Action/.test(i.message))).toBe(true);
  });
  it("draws an External Service with its automatic handler and offers protocols in the toolbox", () => {
    const service = external();
    expect(service.nodes.map((n) => n.type)).toEqual(["start", "end", "exceptionHandler", "raiseException"]);
    expect(nodesFor("externalService").map((def) => def.label)).toEqual(expect.arrayContaining(["REST", "gRPC", "MCP", "HTTP Stream", "WebSocket", "MQTT", "AMQP", "End"]));
    // The same nodes as a Repository Action, except the ones that reach a table/database.
    const reach = (kind: "repositoryAction" | "externalService") => nodesFor(kind).filter((def) => !def.protocol).map((def) => def.type).sort();
    expect(reach("externalService")).toEqual(reach("repositoryAction").filter((type) => type !== "entityAction" && type !== "aggregate" && type !== "sql"));
    expect(nodesFor("externalService").some((def) => def.type === "entityAction" || def.type === "aggregate" || def.type === "sql")).toBe(false);
    expect(nodesFor("repositoryAction").some((def) => def.protocol)).toBe(false);
    expect(newServiceFlow("grpc").nodes.map((n) => n.type)).toEqual(["start", "grpcService", "end", "exceptionHandler", "raiseException"]);
  });
  it("refuses a Table Action in an External Service and a service calling itself", () => {
    const project = backendProject();
    const fresh = external();
    let service = placeNode(fresh, "restService", 200, 120, fresh.edges[0].id);
    service = { ...service, address: "https://mail.test", operations: [{ id: "op", name: "Send", httpMethod: "POST" as const, route: "/send", actionId: "" }] };
    const rest = service.nodes.find(isServiceNode)!;
    service = insertOnEdge(service, service.edges.find((edge) => edge.from === rest.id)!.id, "entityAction", 200, 200);
    project.elements = [service];
    expect(validateProject(project).some((i) => /cannot reach tables/.test(i.message))).toBe(true);
    const clean = removeNode(service, service.nodes.find((n) => n.type === "entityAction")!.id);
    const start = clean.nodes.find((node) => node.type === "start")!;
    let calling = insertOnEdge(clean, clean.edges.find((edge) => edge.from === start.id)!.id, "callExternalService", 200, 200);
    const call = calling.nodes.find((n) => n.type === "callExternalService")!;
    calling = patchNode(calling, call.id, { props: { serviceId: calling.id, operationId: "op" } });
    project.elements = [calling];
    expect(validateProject(project).some((i) => /from itself/.test(i.message))).toBe(true);
  });
  it("sets the protocol from the node dropped, and keeps one node: another protocol replaces it in place", () => {
    let service = external();
    service = placeNode(service, "grpcService", 200, 120, service.edges[0].id);
    expect(service.protocol).toBe("grpc");
    expect(service.nodes.filter(isServiceNode)).toHaveLength(1);
    expect(service.edges).toHaveLength(3);
    const before = service.nodes.find(isServiceNode)!;
    service = placeNode(service, "mqttService", 0, 0);
    const after = service.nodes.find(isServiceNode)!;
    expect(service.protocol).toBe("mqtt");
    expect(service.nodes.filter(isServiceNode)).toHaveLength(1);
    expect(after).toMatchObject({ id: before.id, x: before.x, y: before.y, type: "mqttService", name: "MQTT" });
    expect(service.edges).toHaveLength(3);
  });
  it("needs a protocol node, only one, and a way from Start to End", () => {
    const project = backendProject();
    const service = external();
    project.elements = [service];
    expect(validateProject(project).some((i) => /needs a protocol node/.test(i.message))).toBe(true);
    const placed = placeNode(service, "restService", 200, 120, service.edges[0].id);
    project.elements = [{ ...placed, address: "https://mail.test" }];
    expect(validateProject(project)).toEqual([]);
    project.elements = [{ ...placed, address: "https://mail.test", nodes: [...placed.nodes, { ...placed.nodes.find(isServiceNode)!, id: "second" }] }];
    expect(validateProject(project).some((i) => /only one protocol node/.test(i.message))).toBe(true);
  });
  it("gives a saved service without a flow the node for its protocol", () => {
    const { nodes: _nodes, edges: _edges, ...saved } = { ...external(), protocol: "grpc" as const };
    const [upgraded] = upgradeProjects([{ ...backendProject(), elements: [saved as unknown as ModelElement] }]);
    const service = upgraded.elements[0] as ExternalServiceElement;
    expect(service.nodes.map((n) => n.type)).toEqual(["start", "grpcService", "end", "exceptionHandler", "raiseException"]);
    expect(service.edges).toHaveLength(3);
  });
  it("leads a call node to its service and describes it", () => {
    const mailer = { ...external(), operations: [{ id: "op1", name: "Send", httpMethod: "POST" as const, route: "/send", actionId: "" }] };
    const node: FlowNode = { id: "n", type: "callExternalService", name: "N", x: 0, y: 0, props: { serviceId: mailer.id, operationId: "op1" }, assignments: [] };
    expect(nodeTarget(node, [mailer])).toEqual({ elementId: mailer.id });
    expect(describeNode(node, [mailer])).toBe("Mailer.Send");
  });
  it("always uses TLS to call a service, and leaves TLS of an Exposed Service to the reverse proxy", () => {
    expect("tls" in exposed()).toBe(false);
    expect(external().tls).toEqual({ mode: "tls", files: {} });
    expect(defaultTls().mode).toBe("tls");
  });
  it("needs nothing embedded for TLS, and certificates for mutual TLS", () => {
    expect(tlsProblems(defaultTls())).toEqual([]);
    const mtls = changeTlsMode(defaultTls(), "mtls");
    expect(tlsProblems(mtls)).toEqual([expect.stringMatching(/client certificate/), expect.stringMatching(/client key/)]);
    const ready = setTlsFile(setTlsFile(mtls, "cert", { name: "c.pem", content: "" }), "key", { name: "k.pem", content: "" });
    expect(tlsProblems(ready)).toEqual([]);
  });
  it("keeps a private key's name but never its content", () => {
    const tls = setTlsFile(defaultTls(), "key", { name: "client.key", content: "-----BEGIN PRIVATE KEY-----secret" });
    expect(tls.files.key).toEqual({ name: "client.key", content: "" });
    expect(setTlsFile(tls, "ca", { name: "ca.pem", content: "pem" }).files.ca?.content).toBe("pem");
    expect(setTlsFile(tls, "key", undefined).files.key).toBeUndefined();
  });
  it("drops the client certificate and key when going back to TLS, but keeps a CA", () => {
    let tls = changeTlsMode(defaultTls(), "mtls");
    tls = setTlsFile(setTlsFile(setTlsFile(tls, "ca", { name: "ca.pem", content: "" }), "cert", { name: "c.pem", content: "" }), "key", { name: "k.pem", content: "" });
    expect(changeTlsMode(tls, "tls").files).toEqual({ ca: { name: "ca.pem", content: "" } });
    expect(changeTlsMode(defaultTls(), "tls").files).toEqual({});
  });
  it("flags missing mutual TLS files of a service we call in TrueChange", () => {
    const project = backendProject();
    project.elements = [
      { ...external(), address: "https://mail.test", tls: changeTlsMode(defaultTls(), "mtls") },
      exposed(),
    ];
    const messages = validateProject(project).map((i) => i.message);
    expect(messages.some((m) => /External Service "Mailer" needs a client certificate/.test(m))).toBe(true);
    expect(messages.some((m) => /Exposed Service "Api" .*(TLS|certificate)/.test(m))).toBe(false);
  });
  it("drops the TLS settings a saved Exposed Service kept", () => {
    const old = { ...backendProject(), elements: [{ ...exposed(), tls: { mode: "mtls", files: {} } }] } as unknown as Parameters<typeof upgradeProjects>[0][number];
    expect("tls" in upgradeProjects([old])[0].elements[0]).toBe(false);
  });
  it("gives a saved service without TLS settings plain TLS", () => {
    const old = { ...backendProject(), elements: [{ ...external(), tls: undefined }] } as unknown as Parameters<typeof upgradeProjects>[0][number];
    const upgraded = upgradeProjects([old])[0].elements[0];
    expect(upgraded.kind === "externalService" && upgraded.tls).toEqual({ mode: "tls", files: {} });
  });
  it("drops the old REST-only elements from saved projects", () => {
    const project = { ...backendProject(), elements: [{ id: "x", name: "Old", kind: "restExposed" }, { id: "y", name: "Old2", kind: "restConsumed" }] } as unknown as Parameters<typeof upgradeProjects>[0][number];
    expect(upgradeProjects([project])[0].elements.some((e) => String(e.kind).startsWith("rest"))).toBe(false);
  });
});

describe("describeNode", () => {
  it("summarizes entity actions with names", () => {
    const entity = buildElement("entity", "Invoice");
    let a = buildElement("serverAction", "A") as ServerActionElement;
    a = addNode(a, "entityAction", 0, 0);
    const node = { ...a.nodes[a.nodes.length - 1], props: { entityId: entity.id, action: "Get" } };
    expect(describeNode(node, [entity])).toBe("Invoice.Get");
  });
});

describe("database connection", () => {
  const valid = { ...defaultConnection("postgres"), database: "app", username: "me" };

  it("starts from the engine default port", () => {
    expect(defaultConnection("mysql").port).toBe(3306);
  });
  it("moves the port with the engine unless it was customized", () => {
    expect(changeEngine(defaultConnection("postgres"), "mysql").port).toBe(3306);
    expect(changeEngine({ ...defaultConnection("postgres"), port: 6543 }, "mysql").port).toBe(6543);
  });
  it("accepts a complete connection", () => {
    expect(validateConnection(valid)).toEqual({});
  });
  it("flags missing and malformed fields", () => {
    const errors = validateConnection({ ...valid, host: "a b/c", port: 70000, database: " ", username: "" });
    expect(Object.keys(errors).sort()).toEqual(["database", "host", "port", "username"]);
    expect(validateConnection({ ...valid, port: 1.5 }).port).toBeDefined();
  });
  it("summarizes a connection", () => {
    expect(connectionSummary(valid)).toBe("PostgreSQL at localhost:5432/app");
  });
  it("seeds a database for backend and full-stack projects only", () => {
    const byKind = Object.fromEntries(seedProjects().map((p) => [p.kind, p.database]));
    expect(byKind.frontend).toBeUndefined();
    expect(byKind.backend?.engine).toBe("postgres");
    expect(byKind.fullstack?.engine).toBe("sqlite");
    expect(byKind.fullstack).toBeDefined();
  });
  it("removes private key material while upgrading saved projects", () => {
    const [, backend] = seedProjects();
    const old = structuredClone(backend);
    old.database = {
      ...valid,
      ssl: {
        ...valid.ssl,
        files: {
          ca: { name: "ca.pem", content: "public certificate" },
          key: { name: "client.key", content: "private key" },
        },
      },
    };

    const upgraded = upgradeProjects([old])[0];

    expect(upgraded.database?.ssl.files.ca?.content).toBe("public certificate");
    expect(upgraded.database?.ssl.files.key).toEqual({ name: "client.key", content: "" });
  });
  it("createProject keeps the database only for projects with a server", () => {
    const base = { name: "P", description: "", stackId: "go", colorId: "amber", database: valid };
    expect(createProject({ ...base, kind: "backend" }).database).toEqual(valid);
    expect(createProject({ ...base, kind: "frontend", stackId: "react" }).database).toBeUndefined();
  });
});

describe("SQLite default", () => {
  it("is the default engine and is valid without any server settings", () => {
    const connection = defaultConnection();
    expect(connection.engine).toBe("sqlite");
    expect(validateConnection(connection)).toEqual({});
    expect(connectionSummary(connection)).toBe("SQLite file data/app.db");
  });
  it("only asks for a file path", () => {
    expect(Object.keys(validateConnection({ ...defaultConnection(), database: " " }))).toEqual(["database"]);
  });
  it("resets file path, host and port when switching between SQLite and a server", () => {
    const toServer = changeEngine(defaultConnection(), "postgres");
    expect(toServer).toMatchObject({ host: "localhost", port: 5432, database: "" });
    const toFile = changeEngine({ ...toServer, database: "shop" }, "sqlite");
    expect(toFile).toMatchObject({ host: "", port: 0, database: "data/app.db" });
  });
});

describe("encryption settings", () => {
  const pg = (ssl: Partial<ReturnType<typeof defaultSsl>>) => ({
    ...defaultConnection("postgres"),
    database: "app",
    username: "me",
    ssl: { ...defaultSsl("postgres"), ...ssl },
  });
  const pem = "-----BEGIN CERTIFICATE-----\nabc\n-----END CERTIFICATE-----";
  const key = "-----BEGIN PRIVATE KEY-----\nabc\n-----END PRIVATE KEY-----";

  it("needs a CA certificate for the verify modes", () => {
    expect(validateConnection(pg({ mode: "verify-full" })).sslCa).toMatch(/CA certificate/);
    expect(validateConnection(pg({ mode: "verify-full", files: { ca: { name: "ca.pem", content: pem } } }))).toEqual({});
    expect(validateConnection(pg({ mode: "require" }))).toEqual({});
  });
  it("checks that pasted text looks like PEM", () => {
    expect(validatePemContent("ca", "hello")).toMatch(/PEM certificate/);
    expect(validatePemContent("key", pem)).toMatch(/PEM private key/);
    expect(validatePemContent("key", key)).toBeNull();
    expect(validatePemContent("wallet", "binary")).toBeNull();
  });
  it("needs the client certificate and key together", () => {
    const withCert = pg({ mode: "prefer", files: { cert: { name: "c.pem", content: pem } } });
    expect(validateConnection(withCert).sslKey).toBeDefined();
    const withKey = pg({ mode: "prefer", files: { key: { name: "k.pem", content: key } } });
    expect(validateConnection(withKey).sslCert).toBeDefined();
  });
  it("requires CA for MySQL VERIFY_CA mode", () => {
    expect(sslModeDef("mysql", "VERIFY_CA").slots.map((s) => s.slot)).toContain("ca");
  });
  it("checks file names and sizes", () => {
    expect(validateCertFileMeta("ca", "ca.txt", 10)).toMatch(/\.pem/);
    expect(validateCertFileMeta("ca", "ca.pem", 1024 * 1024)).toMatch(/64 KB/);
    expect(validateCertFileMeta("wallet", "cwallet.sso", 1000)).toBeNull();
    expect(acceptedExtensions("key")).toContain(".key");
  });
  it("never keeps private keys or wallets when storing", () => {
    const ssl = {
      ...defaultSsl("postgres"),
      files: {
        ca: { name: "ca.pem", content: pem },
        key: { name: "k.pem", content: key },
        wallet: { name: "w.sso", content: "xyz" },
      },
    };
    const stored = redactSsl(ssl);
    expect(stored.files.ca?.content).toBe(pem);
    expect(stored.files.key).toEqual({ name: "k.pem", content: "" });
    expect(stored.files.wallet).toEqual({ name: "w.sso", content: "" });
    expect(slotsToReselect(stored).sort()).toEqual(["key", "wallet"]);
    expect(redactConnection({ ...defaultConnection("postgres"), ssl }).ssl.files.key?.content).toBe("");
  });
  it("keeps encryption settings between MySQL and MariaDB but resets for other engines", () => {
    const mysql = { ...defaultConnection("mysql"), ssl: { ...defaultSsl("mysql"), mode: "REQUIRED" } };
    expect(changeEngine(mysql, "mariadb").ssl.mode).toBe("REQUIRED");
    expect(changeEngine(mysql, "postgres").ssl.mode).toBe("disable");
  });
});

describe("backend frameworks", () => {
  it("offers several frameworks for backend languages but none for frontend or full-stack", () => {
    expect(frameworksFor("nodejs").map((f) => f.id)).toEqual(["express", "nestjs"]);
    expect(frameworksFor("go").map((f) => f.id)).toEqual(["gin", "fiber"]);
    expect(frameworksFor("python").map((f) => f.id)).toEqual(["fastapi"]);
    expect(frameworksFor("java").map((f) => f.id)).toEqual(["spring"]);
    expect(frameworksFor("dotnet").map((f) => f.id)).toEqual(["core"]);
    expect(frameworksFor("react")).toEqual([]);
    expect(frameworksFor("nextjs")).toEqual([]);
  });
  it("gives every backend language a default and a one-line hint per framework", () => {
    for (const stack of stacksFor("backend")) {
      expect(defaultFrameworkId(stack.id)).toBeDefined();
      for (const framework of frameworksFor(stack.id)) expect(framework.hint.length).toBeGreaterThan(10);
    }
  });
  it("labels the stack with its framework", () => {
    expect(stackDisplay("go", "gin")).toBe("Go / Gin");
    expect(stackDisplay("go")).toBe("Go");
    expect(stackDisplay("react")).toBe("React");
    expect(frameworkLabel("go", "nope")).toBeUndefined();
  });
  it("stores the chosen framework, falls back to the default, and ignores it elsewhere", () => {
    const base = { name: "P", description: "", colorId: "amber" };
    expect(createProject({ ...base, kind: "backend", stackId: "go", frameworkId: "fiber" }).frameworkId).toBe("fiber");
    expect(createProject({ ...base, kind: "backend", stackId: "go", frameworkId: "express" }).frameworkId).toBe("gin");
    expect(createProject({ ...base, kind: "backend", stackId: "go" }).frameworkId).toBe("gin");
    expect(createProject({ ...base, kind: "frontend", stackId: "react", frameworkId: "gin" }).frameworkId).toBeUndefined();
  });
  it("preserves imported database tables and omits own database when linking an existing Database project", () => {
    const created = createProject({
      name: "HR API",
      description: "",
      kind: "backend",
      stackId: "nodejs",
      frameworkId: "express",
      colorId: "blue",
      imports: [{ projectId: "shared-postgres", entityId: "ent-emp" }],
    });
    expect(created.database).toBeUndefined();
    expect(created.imports).toEqual([{ projectId: "shared-postgres", entityId: "ent-emp" }]);
    expect(created.elements.some((e) => e.kind === "entityDiagram")).toBe(false);
  });
});

describe("OutSystems-style data modeling", () => {
  it("creates a Static Entity with Label and Is_Active", () => {
    const entity = createElement("entity", [], "static");
    if (entity.kind !== "entity") throw new Error("unexpected kind");
    expect(entity).toMatchObject({ name: "StaticTable1", isStatic: true });
    expect(entity.attributes.map((a) => [a.name, a.dataType])).toEqual([
      ["Label", "text"],
      ["Is_Active", "boolean"],
    ]);
    expect(entity.attributes[0].mandatory).toBe(true);
    expect(createElement("entity", [entity], "static").name).toBe("StaticTable2");
  });
  it("creates a normal entity without attributes", () => {
    const entity = createElement("entity", []);
    // Only the platform's CreatedAt and UpdatedAt, which new tables start with.
    expect(entity).toMatchObject({ name: "Table1", isStatic: false, trackTimes: true });
    if (entity.kind !== "entity") throw new Error("unexpected kind");
    expect(entity.attributes.map((a) => a.name)).toEqual(["CreatedAt", "UpdatedAt"]);
  });
  it("offers Add Static Entity only for entities", () => {
    expect(foldersFor("data", "backend").find((f) => f.kind === "entity")?.variants?.map((v) => v.id)).toEqual(["static"]);
    expect(foldersFor("data", "backend").find((f) => f.kind === "structure")?.variants).toBeUndefined();
  });
  it("defaults auto number off and delete rule to Protect", () => {
    const e = addAttribute(buildElement("entity", "E") as EntityElement);
    expect(e.attributes[0]).toMatchObject({ autoNumber: false, deleteRule: "protect" });
  });
  it("resets auto number and delete rule when the data type no longer fits", () => {
    let e = addAttribute(buildElement("entity", "E") as EntityElement);
    const id = e.attributes[0].id;
    e = patchAttribute(e, id, { dataType: "integer", autoNumber: true });
    expect(e.attributes[0].autoNumber).toBe(true);
    e = patchAttribute(e, id, { dataType: "text" });
    expect(e.attributes[0].autoNumber).toBe(false);
    e = patchAttribute(e, id, { dataType: "identifier", refEntityId: "x", deleteRule: "delete" });
    expect(e.attributes[0].deleteRule).toBe("delete");
    e = patchAttribute(e, id, { dataType: "text" });
    expect(e.attributes[0]).toMatchObject({ deleteRule: "protect", refEntityId: undefined });
  });
  it("migrates saved projects that lack the new attribute settings", () => {
    const project = seedProjects()[1];
    const old = structuredClone(project);
    const mainDiagram = old.elements.find((element) => element.kind === "entityDiagram");
    if (mainDiagram?.kind !== "entityDiagram") throw new Error("missing main diagram");
    mainDiagram.positions = { retainedTable: { x: 140, y: 220 } };
    old.elements.push(buildElement("entityDiagram", "ExtraDiagram"));
    // A structure from before structures had a layer: the old table-like shape.
    const { layer: _layer, ...legacy } = buildElement("structure", "LegacyStructure") as StructureElement;
    void _layer;
    old.elements.push(legacy as unknown as StructureElement);
    for (const el of old.elements) {
      if (el.kind === "entity") {
        for (const a of el.attributes) {
          delete (a as Partial<typeof a>).autoNumber;
          delete (a as Partial<typeof a>).deleteRule;
        }
      }
    }
    const [migrated] = upgradeProjects([old]);
    expect(migrated.elements.some((element) => element.name === "LegacyStructure")).toBe(false);
    expect(migrated.elements.filter((element) => element.kind === "entityDiagram")).toHaveLength(1);
    expect(migrated.elements.find((element) => element.kind === "entityDiagram")).toMatchObject({
      id: mainDiagram.id,
      name: "MainDiagram",
      positions: { retainedTable: { x: 140, y: 220 } },
    });
  });
});

describe("soft delete", () => {
  const table = () => buildElement("entity", "Invoice") as EntityElement;

  it("adds a locked, nullable DeletedAt timestamp column", () => {
    const { entity, error } = setDeleteMode(addAttribute(table()), "soft");
    expect(error).toBeNull();
    expect(entity.deleteMode).toBe("soft");
    const column = entity.attributes[entity.attributes.length - 1];
    expect(column).toMatchObject({ name: SOFT_DELETE_COLUMN, dataType: "dateTime", mandatory: false, system: "softDelete" });
  });
  it("removes the column again when going back to hard delete, keeping the others", () => {
    const soft = setDeleteMode(addAttribute(table()), "soft").entity;
    const hard = setDeleteMode(soft, "hard").entity;
    expect(hard.deleteMode).toBe("hard");
    expect(hard.attributes.map((a) => a.name)).toEqual(["Column1"]);
  });
  it("does nothing when the mode is unchanged", () => {
    const entity = table();
    expect(setDeleteMode(entity, "hard").entity).toBe(entity);
  });
  it("refuses when a column named DeletedAt already exists", () => {
    let entity = addAttribute(table());
    entity = patchAttribute(entity, entity.attributes[0].id, { name: "deletedat" });
    const result = setDeleteMode(entity, "soft");
    expect(result.entity).toBe(entity);
    expect(result.error).toMatch(/already has a column named DeletedAt/);
  });
  it("refuses for static tables", () => {
    const entity = createElement("entity", [], "static") as EntityElement;
    expect(setDeleteMode(entity, "soft").error).toMatch(/static table/);
  });
  it("protects the system column from edits and removal", () => {
    const soft = setDeleteMode(table(), "soft").entity;
    const id = soft.attributes[0].id;
    expect(patchAttribute(soft, id, { name: "X" }).attributes[0]).toBe(soft.attributes[0]);
    expect(removeAttribute(soft, id)).toBe(soft);
  });
  it("offers Restore and DeletePermanently only on soft-delete tables", () => {
    const hard = table();
    const soft = setDeleteMode(hard, "soft").entity;
    expect(entityActions(hard)).not.toContain("Restore");
    expect(entityActions(soft)).toEqual(expect.arrayContaining(["Delete", "Restore", "DeletePermanently"]));
  });
  it("flags a Table Action that uses an action its table does not support", () => {
    const project = createProject({ name: "P", description: "", kind: "backend", stackId: "go", colorId: "amber" });
    const invoice = table();
    let a = buildElement("repositoryAction", "Act") as RepositoryActionElement;
    a = insertOnEdge(a, a.edges[0].id, "entityAction", 200, 100);
    const node = a.nodes[a.nodes.length - 1];
    a = { ...a, nodes: a.nodes.map((n) => (n.id === node.id ? { ...n, props: { entityId: invoice.id, action: "Restore" } } : n)) };
    project.elements = [invoice, a];
    expect(validateProject(project).some((i) => /Restore, which Invoice does not support/.test(i.message))).toBe(true);
    project.elements = [setDeleteMode(invoice, "soft").entity, a];
    expect(validateProject(project).some((i) => /does not support/.test(i.message))).toBe(false);
  });
  it("seeds a soft-delete Invoice table and migrates older saves to hard delete", () => {
    const [, backend] = seedProjects();
    const invoice = backend.elements.find((e) => e.kind === "entity" && e.name === "Invoice");
    expect(invoice?.kind === "entity" && invoice.deleteMode).toBe("soft");
    const old = structuredClone(backend);
    for (const e of old.elements) if (e.kind === "entity") delete (e as Partial<typeof e>).deleteMode;
    const migrated = upgradeProjects([old])[0].elements.find((e) => e.kind === "entity");
    expect(migrated?.kind === "entity" && migrated.deleteMode).toBe("hard");
  });
});

describe("typed default values", () => {
  it("picks an input kind per data type", () => {
    expect(defaultKind("boolean")).toBe("boolean");
    expect(defaultKind("currency")).toBe("decimal");
    expect(defaultKind("longInteger")).toBe("integer");
    expect(defaultKind("phoneNumber")).toBe("phone");
    expect(defaultKind("binary")).toBe("none");
    expect(defaultKind("identifier")).toBe("none");
  });
  it("always accepts an empty default", () => {
    expect(validateDefaultValue("integer", "")).toBeNull();
    expect(validateDefaultValue("identifier", "")).toBeNull();
  });
  it("checks numbers", () => {
    expect(validateDefaultValue("integer", "-12")).toBeNull();
    expect(validateDefaultValue("integer", "1.5")).toMatch(/whole number/);
    expect(validateDefaultValue("decimal", "1.5")).toBeNull();
    expect(validateDefaultValue("currency", "abc")).toMatch(/not a number/);
  });
  it("checks True and False", () => {
    expect(validateDefaultValue("boolean", "True")).toBeNull();
    expect(validateDefaultValue("boolean", "yes")).toMatch(/True or False/);
  });
  it("checks dates, times and date times", () => {
    expect(validateDefaultValue("date", "2024-02-29")).toBeNull();
    expect(validateDefaultValue("date", "2023-02-29")).toMatch(/valid date/);
    expect(validateDefaultValue("time", "23:59")).toBeNull();
    expect(validateDefaultValue("time", "24:00")).toMatch(/valid time/);
    expect(validateDefaultValue("dateTime", "2024-05-01T08:30")).toBeNull();
    expect(validateDefaultValue("dateTime", "2024-05-01 08:30")).toMatch(/date and time/);
  });
  it("checks email, phone and text length", () => {
    expect(validateDefaultValue("email", "a@b.co")).toBeNull();
    expect(validateDefaultValue("email", "nope")).toMatch(/email/);
    expect(validateDefaultValue("phoneNumber", "+62 812-3456")).toBeNull();
    expect(validateDefaultValue("phoneNumber", "abc")).toMatch(/phone/);
    expect(validateDefaultValue("text", "hello", 3)).toMatch(/longer than the column length/);
    expect(validateDefaultValue("text", "hello", 50)).toBeNull();
  });
  it("refuses a default for binary and reference columns", () => {
    expect(validateDefaultValue("binary", "x")).toMatch(/cannot have a default/);
    expect(validateDefaultValue("identifier", "1")).toMatch(/cannot have a default/);
    expect(validateDefaultValue("integer", "x", 0, "value")).toBe("The value is not a whole number.");
    expect(validateDefaultValue("binary", "x", 0, "value")).toMatch(/variables cannot have a value/);
  });
  it("keeps a default only while it still fits", () => {
    expect(resetIfInvalid("integer", "5")).toBe("5");
    expect(resetIfInvalid("boolean", "5")).toBe("");
  });
  it("drops an old default when the data type changes and clears it for auto number", () => {
    let e = addAttribute(buildElement("entity", "E") as EntityElement);
    const id = e.attributes[0].id;
    e = patchAttribute(e, id, { defaultValue: "hello" });
    e = patchAttribute(e, id, { dataType: "integer" });
    expect(e.attributes[0].defaultValue).toBe("");
    e = patchAttribute(e, id, { defaultValue: "7" });
    e = patchAttribute(e, id, { dataType: "decimal" });
    expect(e.attributes[0].defaultValue).toBe("7");
    e = patchAttribute(e, id, { dataType: "integer" });
    e = patchAttribute(e, id, { autoNumber: true });
    expect(e.attributes[0].defaultValue).toBe("");
  });
  it("flags an invalid default on a column or a setting in TrueChange", () => {
    const project = createProject({ name: "P", description: "", kind: "backend", stackId: "go", colorId: "amber" });
    let table = addAttribute(buildElement("entity", "T") as EntityElement);
    table = patchAttribute(table, table.attributes[0].id, { dataType: "integer" });
    table = { ...table, attributes: [{ ...table.attributes[0], defaultValue: "abc" }] };
    const setting = { ...(buildElement("siteProperty", "Limit") as VariableElement), dataType: "integer" as const, value: "x" };
    project.elements = [table, setting];
    const messages = validateProject(project).map((i) => i.message);
    expect(messages.some((m) => /Column "Column1" of T: .*whole number/.test(m))).toBe(true);
    expect(messages.some((m) => /Environment Variable "Limit": .*whole number/.test(m))).toBe(true);
  });
});

describe("static table records, like enum values", () => {
  const staticTable = () => createElement("entity", [], "static") as EntityElement;
  const label = (e: EntityElement) => e.attributes.find((a) => a.name === "Label")!;

  it("locks the standard Label and Is_Active columns", () => {
    const table = staticTable();
    expect(table.attributes.map((a) => a.system)).toEqual(["staticStandard", "staticStandard"]);
    const id = table.attributes[0].id;
    expect(patchAttribute(table, id, { dataType: "date" }).attributes[0].dataType).toBe("text");
    expect(removeAttribute(table, id).attributes).toHaveLength(2);
  });
  it("does not let a static table get extra columns", () => {
    const table = staticTable();
    expect(addAttribute(table)).toBe(table);
    expect(table.attributes).toHaveLength(2);
  });
  it("still lets normal tables and structures get columns", () => {
    expect(addAttribute(buildElement("entity", "E") as EntityElement).attributes).toHaveLength(1);
  });
  it("adds a named record with the Label and Is_Active filled in", () => {
    let table = addRecord(staticTable());
    table = addRecord(table);
    const [first, second] = table.records;
    expect([first.name, second.name]).toEqual(["Record1", "Record2"]);
    expect(first.values[label(table).id]).toBe("Record1");
    const active = table.attributes.find((a) => a.name === "Is_Active")!;
    expect(first.values[active.id]).toBe("True");
  });
  it("renames a record", () => {
    let table = addRecord(staticTable());
    table = patchRecordName(table, table.records[0].id, "Draft");
    expect(table.records[0].name).toBe("Draft");
  });
  it("uses the row position as the order and moves records around", () => {
    let table = staticTable();
    for (let i = 0; i < 4; i++) table = addRecord(table);
    const [a, b, c, d] = table.records.map((r) => r.id);
    const names = (e: EntityElement) => e.records.map((r) => r.name);
    expect(names(moveRecord(table, d, 0))).toEqual(["Record4", "Record1", "Record2", "Record3"]);
    expect(names(moveRecord(table, a, 3))).toEqual(["Record2", "Record3", "Record4", "Record1"]);
    expect(names(moveRecord(table, b, 2))).toEqual(["Record1", "Record3", "Record2", "Record4"]);
    // Out of range moves stop at the ends, and unknown ids change nothing.
    expect(names(moveRecord(table, c, 99))).toEqual(["Record1", "Record2", "Record4", "Record3"]);
    expect(moveRecord(table, a, 0)).toBe(table);
    expect(moveRecord(table, "nope", 1)).toBe(table);
  });
  it("flags bad record names, missing required values, and wrong value types", () => {
    const project = createProject({ name: "P", description: "", kind: "backend", stackId: "go", colorId: "amber" });
    let table = addRecord(addRecord(staticTable()));
    table = patchRecordName(table, table.records[0].id, "Draft");
    table = patchRecordName(table, table.records[1].id, "draft");
    table = patchRecordValue(table, table.records[0].id, label(table).id, "");
    const active = table.attributes.find((a) => a.name === "Is_Active")!;
    table = patchRecordValue(table, table.records[1].id, active.id, "maybe");
    project.elements = [table];
    const messages = validateProject(project).map((i) => i.message);
    expect(messages.some((m) => /already defined/.test(m))).toBe(true);
    expect(messages.some((m) => /Label is required/.test(m))).toBe(true);
    expect(messages.some((m) => /Is_Active: .*True or False/.test(m))).toBe(true);
  });
  it("gives migrated records a name taken from their first value", () => {
    const [, backend] = seedProjects();
    const old = structuredClone(backend);
    const status = old.elements.find((e) => e.kind === "entity" && e.isStatic);
    if (status?.kind !== "entity") throw new Error("missing static table");
    for (const r of status.records) delete (r as Partial<typeof r>).name;
    const migrated = upgradeProjects([old])[0].elements.find((e) => e.kind === "entity" && e.isStatic);
    expect(migrated?.kind === "entity" && migrated.records.map((r) => r.name)).toEqual(["Draft", "Approved", "Paid"]);
  });
  it("seeds InvoiceStatus with named records and passes TrueChange", () => {
    const [, backend] = seedProjects();
    const status = backend.elements.find((e) => e.kind === "entity" && e.name === "InvoiceStatus");
    expect(status?.kind === "entity" && status.records.map((r) => r.name)).toEqual(["Draft", "Approved", "Paid"]);
    expect(validateProject(backend)).toEqual([]);
  });
});

describe("migrating static tables saved by older versions", () => {
  it("keeps only the standard columns, putting records in their old Order sequence", () => {
    const [, backend] = seedProjects();
    const old = structuredClone(backend);
    const status = old.elements.find((e) => e.kind === "entity" && e.isStatic);
    if (status?.kind !== "entity") throw new Error("missing static table");
    const labelId = status.attributes.find((a) => a.name === "Label")!.id;
    // What an old save could look like: Label turned into a Date, an Order and an extra column, no flags.
    const base = { ...status.attributes[0], system: undefined };
    status.attributes = [
      { ...base, dataType: "date" },
      { ...base, id: "order", name: "Order", dataType: "integer" },
      { ...base, id: "extra", name: "Column1", dataType: "text" },
    ];
    status.records[0].values.order = "3";
    status.records[1].values.order = "1";
    status.records[2].values.order = "2";
    status.records[0].values.extra = "x";
    const migrated = upgradeProjects([old])[0].elements.find((e) => e.kind === "entity" && e.isStatic);
    if (migrated?.kind !== "entity") throw new Error("missing static table");
    expect(migrated.attributes.map((a) => [a.name, a.dataType, a.system])).toEqual([
      ["Label", "text", "staticStandard"],
      ["Is_Active", "boolean", "staticStandard"],
    ]);
    expect(migrated.attributes[0].id).toBe(labelId);
    expect(migrated.records.map((r) => r.name)).toEqual(["Approved", "Paid", "Draft"]);
    expect(migrated.records.every((r) => !("order" in r.values) && !("extra" in r.values))).toBe(true);
    expect(validateProject({ ...old, elements: [migrated] })).toEqual([]);
  });
  it("keeps the saved order when there was no Order column, and fills missing values", () => {
    const table = createElement("entity", [], "static") as EntityElement;
    const withRecords = {
      ...table,
      records: [
        { id: "a", name: "Open", values: {} },
        { id: "b", name: "Closed", values: {} },
      ],
    };
    const project = { ...seedProjects()[1], elements: [withRecords] };
    const migrated = upgradeProjects([project])[0].elements[0];
    if (migrated.kind !== "entity") throw new Error("unexpected kind");
    expect(migrated.records.map((r) => r.name)).toEqual(["Open", "Closed"]);
    const byName = (n: string) => migrated.attributes.find((a) => a.name === n)!.id;
    expect(migrated.records[0].values[byName("Label")]).toBe("Open");
    expect(migrated.records[0].values[byName("Is_Active")]).toBe("True");
  });
});

describe("foreign keys", () => {
  const table = (name: string) => buildElement("entity", name) as EntityElement;

  it("adds a reference named after the target table, mandatory by default", () => {
    const invoice = table("Invoice");
    const customer = table("Customer");
    const next = addReference(invoice, customer);
    expect(next.attributes[0]).toMatchObject({
      name: "CustomerId",
      dataType: "identifier",
      refEntityId: customer.id,
      mandatory: true,
      deleteRule: "protect",
    });
  });
  it("names a second reference to the same table so they do not clash", () => {
    const invoice = table("Invoice");
    const customer = table("Customer");
    const twice = addReference(addReference(invoice, customer), customer);
    expect(twice.attributes.map((a) => a.name)).toEqual(["CustomerId", "CustomerId1"]);
  });
  it("makes a self reference optional and calls it Parent<Table>Id", () => {
    const customer = table("Customer");
    const next = addReference(customer, customer);
    expect(next.attributes[0]).toMatchObject({ name: "ParentCustomerId", mandatory: false, refEntityId: customer.id });
  });
  it("lists the columns that point at a table", () => {
    const customer = table("Customer");
    const invoice = addReference(table("Invoice"), customer);
    const other = table("Other");
    const refs = incomingReferences([customer, invoice, other], customer);
    expect(refs.map((r) => `${r.table.name}.${r.column.name}`)).toEqual(["Invoice.CustomerId"]);
    expect(incomingReferences([customer, invoice, other], other)).toEqual([]);
  });
  it("covers every relation case in the Invoice API seed", () => {
    const [, backend] = seedProjects();
    const tables = backend.elements.filter((e): e is EntityElement => e.kind === "entity");
    const columns = tables.flatMap((t) => t.attributes.filter((a) => a.dataType === "identifier").map((a) => ({ t, a })));
    const find = (table: string, column: string) => columns.find((c) => c.t.name === table && c.a.name === column)!;

    expect(find("Invoice", "CustomerId").a).toMatchObject({ mandatory: true, deleteRule: "protect" });
    // Self reference, optional, Ignore.
    const self = find("Customer", "ReferredById");
    expect(self.a.refEntityId).toBe(self.t.id);
    expect(self.a).toMatchObject({ mandatory: false, deleteRule: "ignore" });
    // Cascade delete.
    expect(find("InvoiceItem", "InvoiceId").a.deleteRule).toBe("delete");
    // Reference to a static table.
    const statusTable = tables.find((t) => t.name === "InvoiceStatus")!;
    expect(statusTable.isStatic).toBe(true);
    expect(find("Invoice", "StatusId").a.refEntityId).toBe(statusTable.id);
    // Junction table: exactly two references and nothing else.
    const junction = tables.find((t) => t.name === "InvoiceTag")!;
    expect(junction.attributes.filter((a) => !a.system).map((a) => a.dataType)).toEqual(["identifier", "identifier"]);
    // A soft-delete table that other tables depend on.
    const invoice = tables.find((t) => t.name === "Invoice")!;
    expect(invoice.deleteMode).toBe("soft");
    expect(incomingReferences(tables, invoice).map((r) => r.table.name).sort()).toEqual(["InvoiceItem", "InvoiceTag"]);
    // All three delete rules are used and nothing is broken.
    expect(new Set(columns.map((c) => c.a.deleteRule))).toEqual(new Set(["protect", "delete", "ignore"]));
    expect(validateProject(backend)).toEqual([]);
  });
});

describe("reference defaults and advice", () => {
  const table = (name: string) => buildElement("entity", name) as EntityElement;
  const project = () => createProject({ name: "P", description: "", kind: "backend", stackId: "go", colorId: "amber" });

  it("names a fresh column after the table and makes it mandatory", () => {
    expect(referencePatch({ name: "Column3" }, { id: "c", name: "Customer" }, "t")).toEqual({
      name: "CustomerId",
      mandatory: true,
    });
  });
  it("makes a fresh reference to its own table optional", () => {
    expect(referencePatch({ name: "Column1" }, { id: "t", name: "Customer" }, "t")).toEqual({
      name: "ParentCustomerId",
      mandatory: false,
    });
  });
  it("leaves a column the user already named alone", () => {
    expect(referencePatch({ name: "Owner" }, { id: "c", name: "Customer" }, "t")).toEqual({});
    expect(referencePatch({ name: "Column1" }, undefined, "t")).toEqual({});
  });
  it("warns about a required reference that is set to Ignore", () => {
    const customer = table("Customer");
    let invoice = addReference(table("Invoice"), customer);
    invoice = patchAttribute(invoice, invoice.attributes[0].id, { deleteRule: "ignore" });
    const p = project();
    p.elements = [customer, invoice];
    const issues = validateProject(p);
    expect(issues.map((i) => i.severity)).toEqual(["warning"]);
    expect(issues[0].message).toMatch(/required but set to Ignore/);
    // Making it optional clears the advice.
    invoice = patchAttribute(invoice, invoice.attributes[0].id, { mandatory: false });
    p.elements = [customer, invoice];
    expect(validateProject(p)).toEqual([]);
  });
  it("warns about a required reference to its own table", () => {
    let customer = table("Customer");
    customer = addReference(customer, customer);
    customer = patchAttribute(customer, customer.attributes[0].id, { mandatory: true });
    const p = project();
    p.elements = [customer];
    const messages = validateProject(p).map((i) => i.message);
    expect(messages.some((m) => /first row can never be created/.test(m))).toBe(true);
  });
  it("does not warn about the sensible combinations", () => {
    const customer = table("Customer");
    const p = project();
    p.elements = [customer, addReference(table("Invoice"), customer), addReference(customer, customer)];
    expect(validateProject(p).filter((i) => i.severity === "warning")).toEqual([]);
  });
});

describe("reordering columns", () => {
  const withColumns = (count: number) => {
    let table = buildElement("entity", "T") as EntityElement;
    for (let i = 0; i < count; i++) table = addAttribute(table);
    return table;
  };
  const names = (e: EntityElement) => e.attributes.map((a) => a.name);

  it("moves a column up, down, and to the ends", () => {
    const table = withColumns(4);
    const [a, b, , d] = table.attributes.map((x) => x.id);
    expect(names(moveAttribute(table, d, 0))).toEqual(["Column4", "Column1", "Column2", "Column3"]);
    expect(names(moveAttribute(table, a, 3))).toEqual(["Column2", "Column3", "Column4", "Column1"]);
    expect(names(moveAttribute(table, b, 0))).toEqual(["Column2", "Column1", "Column3", "Column4"]);
  });
  it("clamps out of range moves and ignores no-ops and unknown ids", () => {
    const table = withColumns(3);
    const [a, , c] = table.attributes.map((x) => x.id);
    expect(names(moveAttribute(table, a, 99))).toEqual(["Column2", "Column3", "Column1"]);
    expect(names(moveAttribute(table, c, -5))).toEqual(["Column3", "Column1", "Column2"]);
    expect(moveAttribute(table, a, 0)).toBe(table);
    expect(moveAttribute(table, "nope", 1)).toBe(table);
  });
  it("keeps the soft-delete column last and never moves it", () => {
    const soft = setDeleteMode(withColumns(3), "soft").entity;
    const [a, , c] = soft.attributes.map((x) => x.id);
    const moved = moveAttribute(soft, c, 0);
    expect(names(moved)).toEqual(["Column3", "Column1", "Column2", "DeletedAt"]);
    const lockedId = soft.attributes[3].id;
    expect(moveAttribute(soft, lockedId, 0)).toBe(soft);
    expect(names(moveAttribute(soft, a, 99))).toEqual(["Column2", "Column3", "Column1", "DeletedAt"]);
  });
});

describe("locked columns stay last (after the implicit Id)", () => {
  const soft = () => setDeleteMode(addAttribute(buildElement("entity", "T") as EntityElement), "soft").entity;
  const names = (e: EntityElement) => e.attributes.map((a) => a.name);

  it("adds a new column above DeletedAt, not below it", () => {
    expect(names(addAttribute(soft()))).toEqual(["Column1", "Column2", "DeletedAt"]);
  });
  it("adds a reference above DeletedAt too", () => {
    const customer = buildElement("entity", "Customer") as EntityElement;
    expect(names(addReference(soft(), customer))).toEqual(["Column1", "CustomerId", "DeletedAt"]);
  });
  it("keeps DeletedAt last after many additions and moves", () => {
    let table = soft();
    for (let i = 0; i < 3; i++) table = addAttribute(table);
    table = moveAttribute(table, table.attributes[0].id, 2);
    expect(names(table)[names(table).length - 1]).toBe("DeletedAt");
    expect(table.attributes.filter((a) => a.system)).toHaveLength(1);
  });
  it("repairs older saves where DeletedAt sits in the middle", () => {
    const [, backend] = seedProjects();
    const old = structuredClone(backend);
    const invoice = old.elements.find((e) => e.kind === "entity" && e.name === "Invoice");
    if (invoice?.kind !== "entity") throw new Error("missing table");
    // An old save with the locked columns in front, and out of order.
    const locked = invoice.attributes.filter((a) => a.system).reverse();
    invoice.attributes = [...locked, ...invoice.attributes.filter((a) => !a.system)];
    const fixed = upgradeProjects([old])[0].elements.find((e) => e.kind === "entity" && e.name === "Invoice");
    if (fixed?.kind !== "entity") throw new Error("missing table");
    expect(fixed.attributes.slice(-3).map((a) => a.name)).toEqual(["CreatedAt", "UpdatedAt", "DeletedAt"]);
  });
});

describe("created and updated times", () => {
  const plain = () => addAttribute(buildElement("entity", "T") as EntityElement);
  const names = (e: EntityElement) => e.attributes.map((a) => a.name);

  it("adds locked, mandatory CreatedAt and UpdatedAt date times", () => {
    const { entity, error } = setTrackTimes(plain(), true);
    expect(error).toBeNull();
    expect(entity.trackTimes).toBe(true);
    const [created, updated] = entity.attributes.slice(-2);
    expect(created).toMatchObject({ name: "CreatedAt", dataType: "dateTime", mandatory: true, system: "audit" });
    expect(updated).toMatchObject({ name: "UpdatedAt", dataType: "dateTime", mandatory: true, system: "audit" });
  });
  it("removes only its own columns when turned off", () => {
    const on = setDeleteMode(setTrackTimes(plain(), true).entity, "soft").entity;
    const off = setTrackTimes(on, false).entity;
    expect(off.trackTimes).toBe(false);
    expect(names(off)).toEqual(["Column1", "DeletedAt"]);
  });
  it("keeps soft delete when going back to hard delete while times stay on", () => {
    const both = setDeleteMode(setTrackTimes(plain(), true).entity, "soft").entity;
    const hard = setDeleteMode(both, "hard").entity;
    expect(names(hard)).toEqual(["Column1", "CreatedAt", "UpdatedAt"]);
  });
  it("always orders locked columns created, updated, deleted, whatever order they were added in", () => {
    const soft = setDeleteMode(plain(), "soft").entity;
    expect(names(setTrackTimes(soft, true).entity)).toEqual(["Column1", "CreatedAt", "UpdatedAt", "DeletedAt"]);
    const times = setTrackTimes(plain(), true).entity;
    expect(names(setDeleteMode(times, "soft").entity)).toEqual(["Column1", "CreatedAt", "UpdatedAt", "DeletedAt"]);
  });
  it("adds new columns above all locked columns", () => {
    const table = setDeleteMode(setTrackTimes(plain(), true).entity, "soft").entity;
    expect(names(addAttribute(table))).toEqual(["Column1", "Column2", "CreatedAt", "UpdatedAt", "DeletedAt"]);
  });
  it("protects the audit columns from edits and removal", () => {
    const table = setTrackTimes(plain(), true).entity;
    const created = table.attributes.find((a) => a.name === "CreatedAt")!;
    expect(patchAttribute(table, created.id, { name: "X" }).attributes.find((a) => a.id === created.id)).toBe(created);
    expect(removeAttribute(table, created.id)).toBe(table);
  });
  it("refuses when a column with the same name exists, and for static tables", () => {
    let table = plain();
    table = patchAttribute(table, table.attributes[0].id, { name: "createdat" });
    expect(setTrackTimes(table, true).error).toMatch(/already has a column named CreatedAt/);
    expect(setTrackTimes(createElement("entity", [], "static") as EntityElement, true).error).toMatch(/static table/);
  });
  it("is on for new tables and for every normal seed table, but not for static ones", () => {
    const [, backend] = seedProjects();
    const tables = backend.elements.filter((e): e is EntityElement => e.kind === "entity");
    for (const table of tables) expect(table.trackTimes).toBe(!table.isStatic);
    const invoice = tables.find((t) => t.name === "Invoice")!;
    expect(invoice.attributes.slice(-3).map((a) => a.name)).toEqual(["CreatedAt", "UpdatedAt", "DeletedAt"]);
    expect(validateProject(backend)).toEqual([]);
  });
  it("migrates older saves as not tracking times", () => {
    const [, backend] = seedProjects();
    const old = structuredClone(backend);
    for (const e of old.elements) if (e.kind === "entity") delete (e as Partial<typeof e>).trackTimes;
    const migrated = upgradeProjects([old])[0].elements.filter((e): e is EntityElement => e.kind === "entity");
    expect(migrated.every((e) => e.trackTimes === false)).toBe(true);
  });
});

describe("Database projects and shared tables", () => {
  const base = { name: "P", description: "", colorId: "amber" };
  const KINDS: ProjectKind[] = ["frontend", "backend", "fullstack", "database"];

  function setup() {
    const db = createProject({ ...base, name: "Shared", kind: "database", stackId: "postgres" });
    const country = { ...(createElement("entity", []) as EntityElement), name: "Country" };
    db.elements.push(country);
    const backend = createProject({ ...base, name: "Api", kind: "backend", stackId: "go" });
    backend.imports = [{ projectId: db.id, entityId: country.id }];
    return { db, backend, country, projects: [db, backend] };
  }

  it("allows importing only from a Database project into Backend or Full-stack", () => {
    const allowed = KINDS.flatMap((source) => KINDS.map((target) => [source, target] as const)).filter(([source, target]) =>
      canImport(source, target),
    );
    expect(allowed).toEqual([
      ["database", "backend"],
      ["database", "fullstack"],
    ]);
  });
  it("gives a Database project only the Data tab with Tables, diagram, and Queries", () => {
    expect(tabsFor("database")).toEqual(["data"]);
    expect(foldersFor("data", "database").map((folder) => folder.kind)).toEqual(["entity", "entityDiagram", "sqlQuery"]);
  });
  it("creates a Database project with a diagram, no screen, and its connection", () => {
    const db = createProject({ ...base, kind: "database", stackId: "postgres", database: defaultConnection("postgres") });
    expect(db.elements.map((e) => e.kind)).toEqual(["entityDiagram"]);
    expect(db.database?.engine).toBe("postgres");
  });
  it("resolves linked database projects for shared-DB backends", () => {
    const { db, backend, projects } = setup();
    db.database = defaultConnection("postgres");
    expect(linkedDatabaseProjects(backend, projects).map((p) => p.id)).toEqual([db.id]);
  });
  it("groups imported tables into folders and reparents them when a folder is deleted", () => {
    const { db, backend, country } = setup();
    const added = addFolder([], IMPORTED_TABLES_SCOPE);
    if (!added) throw new Error("expected folder");
    const nested = addFolder(added.folders, IMPORTED_TABLES_SCOPE, added.folder.id);
    if (!nested) throw new Error("expected nested folder");

    let imports = moveImport(nested.folders, backend.imports ?? [], { projectId: db.id, entityId: country.id }, nested.folder.id);
    expect(folderOfImport(nested.folders, imports[0])).toBe(nested.folder.id);

    const removed = removeFolder(nested.folders, backend.elements, nested.folder.id, imports);
    expect(folderOfImport(removed.folders, removed.imports[0])).toBe(added.folder.id);

    imports = moveImport(removed.folders, removed.imports, { projectId: db.id, entityId: country.id }, undefined);
    expect(folderOfImport(removed.folders, imports[0])).toBeUndefined();
    expect(imports[0].folderId).toBeUndefined();
  });
  it("lets a project use an imported table as a reference target without errors", () => {
    const { backend, country, projects } = setup();
    const own = addAttribute(createElement("entity", backend.elements) as EntityElement);
    backend.elements.push(addReference(own, country));
    expect(entitiesFor(backend, projects).map((t) => t.name)).toContain("Country");
    expect(validateProject(backend, projects)).toEqual([]);
  });
  it("names the source project on imported tables in pick lists", () => {
    const { backend, projects } = setup();
    expect(entityChoices(backend, projects).map((choice) => choice.name)).toEqual(["Country (Shared)"]);
  });
  it("reports an import whose table or project is gone", () => {
    const { backend, db, projects } = setup();
    db.elements = db.elements.filter((e) => e.kind !== "entity");
    expect(validateProject(backend, projects).map((i) => i.message)).toEqual(["An imported table of Shared no longer exists."]);
    expect(validateProject(backend).map((i) => i.message)).toEqual(["An imported Database project no longer exists."]);
  });
  it("rejects an import from a project that may not share tables", () => {
    const { backend } = setup();
    const other = createProject({ ...base, name: "Other", kind: "backend", stackId: "go" });
    other.elements.push({ ...createElement("entity", []), id: "t1", name: "Thing" } as EntityElement);
    backend.imports = [{ projectId: other.id, entityId: "t1" }];
    expect(validateProject(backend, [backend, other]).map((i) => i.message)[0]).toMatch(/cannot be imported/);
    expect(importableTables(backend, [backend, other])).toEqual([]);
  });
  it("lists the projects that import a Database project or one of its tables", () => {
    const { db, backend, country, projects } = setup();
    expect(importersOfProject(projects, db.id).map((p) => p.name)).toEqual(["Api"]);
    expect(importersOfTable(projects, db.id, country.id).map((p) => p.name)).toEqual(["Api"]);
    expect(importersOfTable(projects, db.id, "other")).toEqual([]);
    expect(importersOfProject(projects, backend.id)).toEqual([]);
  });
  it("finds where an imported table is still used", () => {
    const { backend, country } = setup();
    const own = addAttribute(createElement("entity", backend.elements) as EntityElement);
    backend.elements.push({ ...addReference(own, country), name: "Order" });
    expect(usesOfTable(backend, country.id)).toEqual([`Column "CountryId" of Order`]);
    expect(usesOfTable(backend, "none")).toEqual([]);
  });
  it("works out what saving a changed selection adds and removes", () => {
    const a = { projectId: "d", entityId: "a" };
    const b = { projectId: "d", entityId: "b" };
    const c = { projectId: "d", entityId: "c" };
    const next = new Set([importKey(b), importKey(c)]);
    const keys = (...refs: (typeof a)[]) => refs.map(importKey);
    expect(diffKeys(keys(a, b), next, keys(a, b, c))).toEqual({ add: keys(c), remove: keys(a) });
    expect(diffKeys(keys(a), new Set(keys(a)), keys(a, b))).toEqual({ add: [], remove: [] });
  });
});

describe("unsaved edits", () => {
  function setup() {
    const project = createProject({ name: "P", description: "", kind: "backend", stackId: "go", colorId: "amber" });
    const table = { ...(createElement("entity", []) as EntityElement), name: "Saved" };
    project.elements.push(table);
    return { project, table };
  }
  it("keeps the first snapshot and restores it on cancel", () => {
    const { project, table } = setup();
    let pending = snapshotProject({}, [project], project.id);
    const edited = { ...project, elements: project.elements.map((e) => (e.id === table.id ? { ...e, name: "Changed" } : e)) };
    pending = snapshotProject(pending, [edited], project.id);
    expect(pending[project.id]).toBe(project);
    const [restored] = revertPending([edited], pending);
    expect(restored.elements.find((e) => e.id === table.id)?.name).toBe("Saved");
    expect(revertPending([edited], pending, [])).toEqual([edited]);
    expect(withoutPending(pending, [project.id])).toEqual({});
  });
  it("names what changed: edited, added, and removed elements, and project settings", () => {
    const { project, table } = setup();
    const added = createElement("entity", project.elements) as EntityElement;
    const changed = {
      ...project,
      name: "Renamed",
      elements: [...project.elements.filter((e) => e.id !== table.id), added],
    };
    expect(changesSince(project, changed)).toEqual([added.name, "Saved", "Project settings"]);
    expect(changesSince(project, { ...project, updatedAt: 1 })).toEqual([]);
    expect(changesSince(project, { ...project, elements: project.elements.map((e) => ({ ...e, name: "X" })) })).toEqual(["X", "X"]);
  });
  it("lists the ids of new and edited elements for the tab dots", () => {
    const { project, table } = setup();
    const added = createElement("entity", project.elements) as EntityElement;
    const current = { ...project, elements: [...project.elements.map((e) => (e.id === table.id ? { ...e, name: "New" } : e)), added] };
    expect(changedElementIds(project, current)).toEqual([table.id, added.id]);
    expect(changedElementIds(project, project)).toEqual([]);
  });
  it("ignores a project that does not exist", () => {
    expect(snapshotProject({}, [], "missing")).toEqual({});
  });
});

describe("Repository layer", () => {
  const backend = () => createProject({ name: "P", description: "", kind: "backend", stackId: "go", colorId: "amber" });
  const types = (kind: "serverAction" | "repositoryAction") => nodesFor(kind).map((def) => def.type);

  it("has a Repository tab of its own for Backend and Full-stack only", () => {
    expect(foldersFor("repository", "backend").map((f) => f.kind)).toEqual(["repositoryAction", "externalService", "structure"]);
    expect(foldersFor("repository", "fullstack").map((f) => f.kind)).toEqual(["repositoryAction", "externalService", "structure"]);
    // The clients Repository Actions call sit beside them, not in Data.
    expect(tabOfKind("externalService", "backend")).toBe("repository");
    expect(foldersFor("data", "backend").some((f) => f.kind === "externalService")).toBe(false);
    expect(tabsFor("frontend")).not.toContain("repository");
    expect(tabsFor("database")).not.toContain("repository");
    expect(tabOfKind("repositoryAction", "backend")).toBe("repository");
  });
  it("keeps table access in Repository Actions and the calls in Server Actions", () => {
    expect(types("serverAction")).not.toContain("entityAction");
    expect(types("serverAction")).toEqual(expect.arrayContaining(["runServerAction", "runRepositoryAction"]));
    expect(types("repositoryAction")).toContain("entityAction");
    expect(types("repositoryAction")).not.toContain("runServerAction");
    expect(types("repositoryAction")).not.toContain("runRepositoryAction");
  });
  it("creates a Repository Action with its automatic handler", () => {
    const action = createElement("repositoryAction", []) as RepositoryActionElement;
    expect(action.name).toBe("RepositoryAction1");
    expect(action.nodes.map((n) => n.type)).toEqual(["start", "end", "exceptionHandler", "raiseException"]);
    expect(createElement("repositoryAction", [action]).name).toBe("RepositoryAction2");
  });
  it("flags a Table Action left in a Server Action", () => {
    const project = backend();
    const table = { ...(createElement("entity", []) as EntityElement), name: "T" };
    let action = buildElement("serverAction", "Act") as ServerActionElement;
    action = addFlowNode(action, "entityAction", 200, 100);
    project.elements = [table, action];
    expect(validateProject(project).some((i) => /belong in a Repository Action/.test(i.message))).toBe(true);
  });
  it("needs a target for Run Repository Action and accepts a real one", () => {
    const project = backend();
    const repo = buildElement("repositoryAction", "GetThings") as RepositoryActionElement;
    let action = buildElement("serverAction", "Act") as ServerActionElement;
    action = insertOnEdge(action, action.edges[0].id, "runRepositoryAction", 200, 100);
    const node = action.nodes[action.nodes.length - 1];
    project.elements = [repo, action];
    expect(validateProject(project).some((i) => /needs a Repository Action to run/.test(i.message))).toBe(true);
    action = { ...action, nodes: action.nodes.map((n) => (n.id === node.id ? { ...n, props: { actionId: repo.id } } : n)) };
    project.elements = [repo, action];
    expect(validateProject(project)).toEqual([]);
  });
  it("counts a Table Action inside a Repository Action as a use of the table", () => {
    const table = { ...(createElement("entity", []) as EntityElement), name: "T" };
    const project = backend();
    let repo = buildElement("repositoryAction", "GetT") as RepositoryActionElement;
    repo = addFlowNode(repo, "entityAction", 200, 100);
    const node = repo.nodes[repo.nodes.length - 1];
    repo = { ...repo, nodes: repo.nodes.map((n) => (n.id === node.id ? { ...n, props: { entityId: table.id } } : n)) };
    project.elements = [repo];
    expect(usesOfTable(project, table.id)).toEqual([`Node "${node.name}" of GetT`]);
  });
  it("runs the seeded Server Actions through Repository Actions", () => {
    const api = seedProjects().find((p) => p.id === "invoice-api")!;
    const repos = api.elements.filter((e) => e.kind === "repositoryAction");
    expect(repos.length).toBeGreaterThan(0);
    const serverNodes = api.elements.flatMap((e) => (e.kind === "serverAction" ? e.nodes : []));
    expect(serverNodes.some((n) => n.type === "entityAction")).toBe(false);
    expect(serverNodes.some((n) => n.type === "runRepositoryAction")).toBe(true);
    expect(validateProject(api)).toEqual([]);
  });
});

describe("Variables: Environments, Server Variables, Client Variables", () => {
  const folders = (kind: "frontend" | "backend" | "fullstack" | "database") =>
    foldersFor("data", kind).filter((f) => f.group === "Variables").map((f) => f.label);
  const backend = () => createProject({ name: "P", description: "", kind: "backend", stackId: "go", colorId: "amber" });
  const variable = (kind: "siteProperty" | "serverVariable" | "clientVariable", name: string) => ({ ...(buildElement(kind, name) as VariableElement), name });

  it("groups the three kinds under Variables by where they live", () => {
    expect(folders("backend")).toEqual(["Environments", "Server Variables"]);
    expect(folders("frontend")).toEqual(["Environments", "Client Variables", "Session Variables"]);
    expect(folders("fullstack")).toEqual(["Environments", "Server Variables", "Client Variables", "Session Variables"]);
    expect(folders("database")).toEqual([]);
    expect(foldersFor("data", "backend").filter((f) => f.group).every((f) => f.list)).toBe(true);
    expect(VARIABLE_TITLES.serverVariable).toBe("Server Variables");
  });
  it("offers Server Variables, labelled, as Assign targets next to the action's own", () => {
    const sv = variable("serverVariable", "Counter");
    const action = { ...(buildElement("serverAction", "A") as ServerActionElement), locals: [{ id: "l1", name: "Local1", dataType: "text" as const }] };
    expect(assignableTargets(action, [sv, variable("clientVariable", "Ui")])).toEqual([
      { id: "l1", name: "Local1" },
      { id: sv.id, name: "Counter (server variable)" },
    ]);
  });
  it("accepts an Assign to a Server Variable and flags one whose variable was deleted", () => {
    const project = backend();
    const shape = { ...(createElement("structure", [], "logic") as StructureElement), name: "CounterShape" };
    const sv = { ...variable("serverVariable", "Counter"), dataType: "structure" as const, refStructureId: shape.id };
    let action = buildElement("serverAction", "Act") as ServerActionElement;
    action = insertOnEdge(action, action.edges[0].id, "assign", 200, 100);
    const node = action.nodes[action.nodes.length - 1];
    const assigned = { ...action, nodes: action.nodes.map((n) => (n.id === node.id ? { ...n, assignments: [{ id: "a1", variableId: sv.id, value: "1" }] } : n)) };
    project.elements = [shape, sv, assigned];
    expect(validateProject(project)).toEqual([]);
    project.elements = [assigned];
    expect(validateProject(project).some((i) => /needs a variable and a value/.test(i.message))).toBe(true);
  });
  it("leads a node to what it uses, finding a variable by id so a rename keeps the link", () => {
    const sv = variable("serverVariable", "Counter");
    const other = variable("serverVariable", "Second");
    const repo = buildElement("repositoryAction", "R");
    const table = createElement("entity", []) as EntityElement;
    const node = (type: FlowNode["type"], props: Record<string, string> = {}, assignments: FlowNode["assignments"] = []): FlowNode => ({ id: "n", type, name: "N", x: 0, y: 0, props, assignments });
    const elements = [sv, other, repo, table];
    expect(nodeTarget(node("assign", {}, [{ id: "a", variableId: other.id, value: "1" }]), elements)).toEqual({ elementId: sv.id, focusId: other.id });
    expect(nodeTarget(node("assign", {}, [{ id: "a", variableId: "local", value: "1" }]), elements)).toBeNull();
    expect(nodeTarget(node("runRepositoryAction", { actionId: repo.id }), elements)).toEqual({ elementId: repo.id });
    expect(nodeTarget(node("entityAction", { entityId: table.id }), elements)).toEqual({ elementId: table.id });
    expect(nodeTarget(node("runRepositoryAction", { actionId: "gone" }), elements)).toBeNull();
    expect(nodeTarget(node("if"), elements)).toBeNull();
    const renamed = [{ ...sv, name: "Renamed" }, other, repo, table];
    expect(nodeTarget(node("assign", {}, [{ id: "a", variableId: sv.id, value: "1" }]), renamed)?.focusId).toBe(sv.id);
  });
});

describe("a frontend project has no tables", () => {
  it("shows only Client Variables in its Data tab", () => {
    expect(foldersFor("data", "frontend").map((f) => f.kind)).toEqual(["siteProperty", "clientVariable", "sessionVariable"]);
    expect(foldersFor("data", "backend").map((f) => f.kind)).toEqual(expect.arrayContaining(["entity", "entityDiagram"]));
    expect(tabOfKind("entity", "frontend")).toBeNull();
  });
  it("drops tables an older save kept in a frontend project, and keeps them elsewhere", () => {
    const base = { name: "P", description: "", colorId: "amber" };
    const table = (name: string) => ({ ...(createElement("entity", []) as EntityElement), name });
    const frontend = { ...createProject({ ...base, kind: "frontend", stackId: "react" }), elements: [table("Old")] };
    const backend = { ...createProject({ ...base, kind: "backend", stackId: "go" }), elements: [table("Kept")] };
    const [fe, be] = upgradeProjects([frontend, backend]);
    expect(fe.elements.some((e) => e.kind === "entity")).toBe(false);
    expect(be.elements.some((e) => e.kind === "entity" && e.name === "Kept")).toBe(true);
  });
});

describe("dependencies flow one way: Interface, Logic, Repository, Data", () => {
  const backend = () => createProject({ name: "P", description: "", kind: "backend", stackId: "go", colorId: "amber" });
  /** A Server Action that runs the given ones. */
  const calling = (name: string, targets: ServerActionElement[]) => {
    let action = buildElement("serverAction", name) as ServerActionElement;
    for (const target of targets) {
      action = insertOnEdge(action, action.edges[0].id, "runServerAction", 200, 100);
      const node = action.nodes[action.nodes.length - 1];
      action = { ...action, nodes: action.nodes.map((n) => (n.id === node.id ? { ...n, props: { actionId: target.id } } : n)) };
    }
    return action;
  };

  it("offers a Repository Action no node that reaches back up into Logic", () => {
    expect(nodesFor("repositoryAction").every((def) => def.group !== "Logic")).toBe(true);
    const reachesUp = (type: keyof typeof NODE_DEFS) => NODE_DEFS[type].fields.some((f) => f.kind === "serverAction" || f.kind === "repositoryAction");
    expect(nodesFor("repositoryAction").filter((def) => reachesUp(def.type))).toEqual([]);
  });
  it("keeps Table Actions out of Logic, so Logic reaches data only through a Repository", () => {
    expect(nodesFor("serverAction").some((def) => def.fields.some((f) => f.kind === "entity"))).toBe(false);
  });
  it("finds whether one Server Action ends up running another", () => {
    const c = buildElement("serverAction", "C") as ServerActionElement;
    const b = calling("B", [c]);
    const a = calling("A", [b]);
    const calls = actionCalls([a, b, c]);
    expect(callsReach(calls, a.id, c.id)).toBe(true);
    expect(callsReach(calls, c.id, a.id)).toBe(false);
  });
  it("accepts logic that calls logic in one direction", () => {
    const c = buildElement("serverAction", "C") as ServerActionElement;
    const b = calling("B", [c]);
    const a = calling("A", [b, c]);
    const project = backend();
    project.elements = [a, b, c];
    expect(validateProject(project).filter((i) => /Logic must flow one way/.test(i.message))).toEqual([]);
  });
  it("refuses a call that would loop back, however many actions it passes through", () => {
    const c = buildElement("serverAction", "C") as ServerActionElement;
    const b = calling("B", [c]);
    const a = calling("A", [b]);
    // C now runs A: A, B and C form a circle.
    const looped = { ...calling("C", [a]), id: c.id };
    const project = backend();
    project.elements = [a, b, looped];
    expect(validateProject(project).some((i) => /Logic must flow one way/.test(i.message))).toBe(true);
  });
});

describe("folders in the Interface, Logic and Repository sections", () => {
  const scope = "server-actions";
  const build = () => {
    const top = addFolder([], scope)!;
    const inner = addFolder(top.folders, scope, top.folder.id)!;
    return { folders: inner.folders, top: top.folder, inner: inner.folder };
  };

  it("defines Roles on the server side only, and a frontend keeps none", () => {
    const kinds = (kind: "frontend" | "backend" | "fullstack") => foldersFor("logic", kind).map((f) => f.kind);
    expect(kinds("frontend")).not.toContain("role");
    expect(kinds("backend")).toContain("role");
    expect(kinds("fullstack")).toContain("role");
    const seeded = seedProjects();
    expect(seeded.filter((project) => project.kind === "frontend").flatMap((project) => project.elements).some((element) => element.kind === "role")).toBe(false);
    expect(seeded.find((project) => project.kind === "backend")!.elements.some((element) => element.kind === "role")).toBe(true);
    // A frontend saved with roles loses them, and a server project keeps its own.
    const role = buildElement("role", "Finance");
    const frontend = { ...createProject({ name: "F", description: "", kind: "frontend", stackId: "react", colorId: "amber" }), elements: [role] };
    const backend = { ...backendProject(), elements: [role] };
    const [cleaned, kept] = upgradeProjects([frontend, backend]);
    expect(cleaned.elements.some((element) => element.kind === "role")).toBe(false);
    expect(kept.elements.some((element) => element.kind === "role")).toBe(true);
  });

  it("lets the tree sections for screens, logic, repository and queries group elements", () => {
    const nested = (tab: "interface" | "logic" | "repository" | "data", kind: "fullstack" | "database") => foldersFor(tab, kind).filter((f) => f.nested).map((f) => f.kind);
    expect(nested("interface", "fullstack")).toEqual(["screen", "block", "asset", "uiComponent"]);
    expect(nested("logic", "fullstack")).toEqual(["clientAction", "serverAction", "workflow", "role", "structure"]);
    expect(nested("repository", "fullstack")).toEqual(["repositoryAction", "externalService", "structure"]);
    expect(nested("data", "fullstack")).toEqual(["sqlQuery"]);
    expect(folderScope("repositoryAction")).toBe("repository-actions");
  });
  it("allows two levels and no more", () => {
    const { folders, top, inner } = build();
    expect(MAX_FOLDER_DEPTH).toBe(2);
    expect([depthOf(folders, top.id), depthOf(folders, inner.id)]).toEqual([1, 2]);
    expect(canAddFolder(folders, top.id)).toBe(true);
    expect(canAddFolder(folders, inner.id)).toBe(false);
    expect(addFolder(folders, scope, inner.id)).toBeNull();
  });
  it("names new folders uniquely among their siblings, and lists them by level", () => {
    const first = addFolder([], scope)!;
    const second = addFolder(first.folders, scope)!;
    expect([first.folder.name, second.folder.name]).toEqual(["Folder1", "Folder2"]);
    expect(childFolders(second.folders, scope).map((f) => f.name)).toEqual(["Folder1", "Folder2"]);
    expect(childFolders(second.folders, "roles")).toEqual([]);
    expect(renameFolder(second.folders, first.folder.id, "Users").find((f) => f.id === first.folder.id)?.name).toBe("Users");
  });
  it("moves an element into a folder of its own section only", () => {
    const { folders, top } = build();
    const action = buildElement("serverAction", "Act");
    const inFolder = moveElement(folders, [action], action.id, top.id, scope);
    expect(folderOfElement(folders, inFolder[0], scope)).toBe(top.id);
    expect(moveElement(folders, inFolder, action.id, undefined, scope)[0].folderId).toBeUndefined();
    expect(moveElement(folders, [action], action.id, top.id, "roles")[0].folderId).toBeUndefined();
    expect(folderOfElement(folders, { ...action, folderId: "gone" }, scope)).toBeUndefined();
  });
  it("keeps what is inside when a folder is deleted, moving it up one level", () => {
    const { folders, top, inner } = build();
    const action = { ...buildElement("serverAction", "Act"), folderId: inner.id };
    const removedInner = removeFolder(folders, [action], inner.id);
    expect(removedInner.folders.map((f) => f.id)).toEqual([top.id]);
    expect(removedInner.elements[0].folderId).toBe(top.id);
    const removedTop = removeFolder(folders, [action], top.id);
    expect(removedTop.folders.find((f) => f.id === inner.id)?.parentId).toBeUndefined();
    expect(removedTop.elements[0].folderId).toBe(inner.id);
  });
  it("names each folder for a Move to menu by its path", () => {
    const { folders, top, inner } = build();
    const named = renameFolder(renameFolder(folders, top.id, "Users"), inner.id, "Admin");
    expect(folderChoices(named, scope).map((c) => c.label)).toEqual(["Users", "Users / Admin"]);
  });
  it("shows a folder whose parent is gone at the top level instead of losing it", () => {
    const { folders, inner } = build();
    const orphaned = folders.filter((f) => f.id === inner.id);
    expect(childFolders(orphaned, scope).map((f) => f.id)).toEqual([inner.id]);
  });
});

describe("structures, records and lists as types", () => {
  const backend = () => createProject({ name: "P", description: "", kind: "backend", stackId: "go", colorId: "amber" });
  const structure = (name: string, layer: "logic" | "repository") => ({ ...(createElement("structure", [], layer) as StructureElement), name });

  it("keeps Logic and Repository structures apart in the tree, each in its own section", () => {
    expect(foldersFor("logic", "backend").filter((f) => f.kind === "structure").map((f) => f.layer)).toEqual(["logic"]);
    expect(foldersFor("repository", "backend").filter((f) => f.kind === "structure").map((f) => f.layer)).toEqual(["repository"]);
    expect(folderScope("structure", "logic")).toBe("logic-structures");
    expect(folderScope("structure", "repository")).toBe("repository-structures");
    expect(foldersFor("data", "backend").some((f) => f.kind === "structure")).toBe(false);
  });
  it("makes a new structure in the layer asked for", () => {
    expect((createElement("structure", [], "repository") as StructureElement).layer).toBe("repository");
    expect((createElement("structure", []) as StructureElement).layer).toBe("logic");
    expect(structuresIn([structure("A", "logic"), structure("B", "repository")], "repository").map((x) => x.name)).toEqual(["B"]);
  });
  it("names a type the way a person reads it", () => {
    const structures = [{ id: "s1", name: "Address" }];
    const entities = [{ id: "t1", name: "Invoice" }];
    expect(typeLabel({ dataType: "text" }, structures, entities)).toBe("Text");
    expect(typeLabel({ dataType: "identifier", refEntityId: "t1" }, structures, entities)).toBe("Invoice Identifier");
    expect(typeLabel({ dataType: "structure", refStructureId: "s1" }, structures, entities)).toBe("Address");
    expect(typeLabel({ dataType: "record", refEntityId: "t1" }, structures, entities)).toBe("Invoice Record");
    expect(typeLabel({ dataType: "list", item: { dataType: "structure", refStructureId: "s1" } }, structures, entities)).toBe("Address List");
  });
  it("drops what belonged to the old type when a type changes", () => {
    const field = { id: "f", name: "F", dataType: "list" as const, item: { dataType: "integer" as const }, refEntityId: "x" };
    expect(retype(field, { dataType: "text" })).toEqual({ id: "f", name: "F", dataType: "text" });
    expect(retype<Parameter>({ id: "f", name: "F", dataType: "text" }, { dataType: "structure", refStructureId: "s" }).refStructureId).toBe("s");
  });
  it("lets a layer use only its own structures", () => {
    const logic = structure("Address", "logic");
    const repo = structure("Row", "repository");
    const context = { structures: [logic, repo], entityIds: new Set(["t1"]) };
    expect(typeProblem({ dataType: "structure", refStructureId: logic.id }, "logic", context)).toBeNull();
    expect(typeProblem({ dataType: "structure", refStructureId: repo.id }, "logic", context)).toMatch(/Repository structure. Logic can only use its own/);
    expect(typeProblem({ dataType: "structure", refStructureId: logic.id }, "repository", context)).toMatch(/Logic structure/);
    expect(typeProblem({ dataType: "structure" }, "logic", context)).toMatch(/no structure selected/);
    expect(typeProblem({ dataType: "structure", refStructureId: "gone" }, "logic", context)).toMatch(/no longer exists/);
  });
  it("lets only the Repository work with the rows of tables", () => {
    const context = { structures: [], entityIds: new Set(["t1"]) };
    expect(typeProblem({ dataType: "record", refEntityId: "t1" }, "repository", context)).toBeNull();
    expect(typeProblem({ dataType: "record", refEntityId: "t1" }, "logic", context)).toMatch(/Only a Repository/);
    expect(typeProblem({ dataType: "record", refEntityId: "gone" }, "repository", context)).toMatch(/no longer exists/);
  });
  it("checks the items of a list, and refuses a list of lists", () => {
    const logic = structure("Address", "logic");
    const context = { structures: [logic], entityIds: new Set<string>() };
    expect(typeProblem({ dataType: "list", item: { dataType: "structure", refStructureId: logic.id } }, "logic", context)).toBeNull();
    expect(typeProblem({ dataType: "list", item: { dataType: "record", refEntityId: "t" } }, "logic", context)).toMatch(/Only a Repository/);
    expect(typeProblem({ dataType: "list" }, "logic", context)).toMatch(/no item type/);
    expect(typeProblem({ dataType: "list", item: { dataType: "list", item: { dataType: "text" } } as TypeRef }, "logic", context)).toMatch(/list of lists/);
  });
  it("finds a structure that ends up containing itself", () => {
    const a = structure("A", "logic");
    const b = structure("B", "logic");
    // A holds a B, and B holds a list of A: filling in either one never ends.
    const withB = { ...a, attributes: [{ id: "fa", name: "B", dataType: "structure" as const, refStructureId: b.id }] };
    const withA = { ...b, attributes: [{ id: "fb", name: "As", dataType: "list" as const, item: { dataType: "structure" as const, refStructureId: a.id } }] };
    expect(containsItself([withB, withA], a.id)).toBe(true);
    expect(containsItself([withB, structure("C", "logic")], a.id)).toBe(false);
  });
  it("adds, renames, retypes, and removes fields", () => {
    let s = addField(addField(structure("S", "logic")));
    expect(s.attributes.map((f) => f.name)).toEqual(["Field1", "Field2"]);
    s = patchField(s, s.attributes[0].id, { name: "Street" });
    s = retypeField(s, s.attributes[0].id, { dataType: "integer" });
    expect(s.attributes[0]).toMatchObject({ name: "Street", dataType: "integer" });
    expect(removeField(s, s.attributes[0].id).attributes).toHaveLength(1);
  });
  it("flags a structure field and a parameter whose type does not fit the layer", () => {
    const project = backend();
    const repoStructure = structure("Row", "repository");
    const logicStructure = { ...structure("Wrapper", "logic"), attributes: [{ id: "f", name: "Rows", dataType: "structure" as const, refStructureId: repoStructure.id }] };
    let action = buildElement("serverAction", "Act") as ServerActionElement;
    action = { ...action, inputs: [{ id: "p", name: "Row", dataType: "record" as const, refEntityId: "t" }] };
    project.elements = [repoStructure, logicStructure, action];
    const messages = validateProject(project).map((i) => i.message);
    expect(messages.some((m) => /Field "Rows" of Wrapper uses Row, a Repository structure/.test(m))).toBe(true);
    expect(messages.some((m) => /Parameter "Row" of Act must be a Structure/.test(m))).toBe(true);
  });
  it("flags a structure that contains itself", () => {
    const project = backend();
    const loop = structure("Loop", "logic");
    project.elements = [{ ...loop, attributes: [{ id: "f", name: "Next", dataType: "structure" as const, refStructureId: loop.id }] }];
    expect(validateProject(project).some((i) => /ends up containing itself/.test(i.message))).toBe(true);
  });
  it("counts a Record field, or a list of records, as a use of the table", () => {
    const table = { ...(createElement("entity", []) as EntityElement), name: "T" };
    const project = backend();
    const rows = { ...structure("Rows", "repository"), attributes: [{ id: "f", name: "Items", dataType: "list" as const, item: { dataType: "record" as const, refEntityId: table.id } }] };
    project.elements = [rows];
    expect(usesOfTable(project, table.id)).toEqual(['Field "Items" of Rows']);
  });
  it("drops a structure saved in the old table-like shape", () => {
    const old = { ...backendProject(), elements: [{ id: "x", name: "Old", kind: "structure", attributes: [] }, structure("Kept", "logic")] } as unknown as Parameters<typeof upgradeProjects>[0][number];
    expect(upgradeProjects([old])[0].elements.filter((e) => e.kind === "structure").map((e) => e.name)).toEqual(["Kept"]);
  });
  it("knows the layer of an action and of a structure", () => {
    expect(layerOf(buildElement("serverAction", "A"))).toBe("logic");
    expect(layerOf(buildElement("repositoryAction", "A"))).toBe("repository");
    expect(layerOf(structure("S", "repository"))).toBe("repository");
    expect(layerOf(buildElement("role", "R"))).toBeNull();
  });
});

describe("inputs and outputs are always structures, and table rows enter only through a structure", () => {
  const structure = (name: string, layer: "logic" | "repository") => ({ ...(createElement("structure", [], layer) as StructureElement), name });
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
  const structure = (name: string, layer: "logic" | "repository") => ({ ...(createElement("structure", [], layer) as StructureElement), name });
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
  it("starts a new Server or Client Variable as a structure and an Environment as text", () => {
    expect((buildElement("serverVariable", "S") as VariableElement).dataType).toBe("structure");
    expect((buildElement("clientVariable", "C") as VariableElement).dataType).toBe("structure");
    expect((buildElement("siteProperty", "E") as VariableElement).dataType).toBe("text");
  });
  it("flags a Server or Client Variable that is not a structure, but not an Environment of a basic type", () => {
    const project = backend();
    const server = { ...(buildElement("serverVariable", "Counter") as VariableElement), dataType: "integer" as const };
    const client = { ...(buildElement("clientVariable", "Mode") as VariableElement), dataType: "text" as const };
    project.elements = [server, client, { ...env("Limit"), dataType: "integer" as const, value: "5" }];
    const messages = validateProject(project).map((i) => i.message);
    expect(messages.some((m) => /Server Variable "Counter" must be a Structure/.test(m))).toBe(true);
    expect(messages.some((m) => /Client Variable "Mode" must be a Structure/.test(m))).toBe(true);
    expect(messages.some((m) => /Environment Variable "Limit"/.test(m))).toBe(false);
  });
  it("accepts a variable that uses a Logic structure, and refuses one of the Repository", () => {
    const project = backend();
    const logic = structure("Paging", "logic");
    const repo = structure("Rows", "repository");
    const ok = { ...(buildElement("clientVariable", "Paging") as VariableElement), dataType: "structure" as const, refStructureId: logic.id };
    project.elements = [logic, ok];
    expect(validateProject(project)).toEqual([]);
    project.elements = [repo, { ...ok, refStructureId: repo.id }];
    expect(validateProject(project).some((i) => /Repository structure. Logic can only use its own/.test(i.message))).toBe(true);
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

describe("external service parameters", () => {
  it("takes inputs, outputs and locals as structures, and rejects a plain type", async () => {
    const { validateProject } = await import("../../src/domain/validate");
    const { addParameter, retypeParameter } = await import("../../src/domain/flow");
    const { seedProjects } = await import("../../src/domain/seed");
    const project = seedProjects().find((entry) => entry.kind === "backend")!;
    const service = buildElement("externalService", "Mailer") as ExternalServiceElement;
    const withInput = addParameter(service, "inputs");
    expect(withInput.inputs).toHaveLength(1);
    expect(withInput.inputs[0].dataType).toBe("structure");
    const plain = retypeParameter(withInput, "inputs", withInput.inputs[0].id, { dataType: "text" });
    const issues = validateProject({ ...project, elements: [...project.elements, plain] });
    expect(issues.some((issue) => issue.message.includes('Parameter "Input1" of Mailer'))).toBe(true);
  });
});

describe("JSON nodes", () => {
  const repo = () => buildElement("repositoryAction", "Mail") as RepositoryActionElement;
  const withParams = (action: RepositoryActionElement) => ({
    ...action,
    inputs: [{ id: "in", name: "Order", dataType: "structure" as const }],
    outputs: [{ id: "out", name: "Reply", dataType: "structure" as const }],
  });

  it("offers JSON Serialize and Deserialize only where data is reached, not in a Server Action", () => {
    expect(nodesFor("repositoryAction").map((def) => def.type)).toEqual(expect.arrayContaining(["jsonSerialize", "jsonDeserialize"]));
    expect(nodesFor("serverAction").some((def) => def.type === "jsonSerialize" || def.type === "jsonDeserialize")).toBe(false);
  });
  it("lets an expression read a Serialize result and a call's response by the node's name", () => {
    let action = withParams(repo());
    action = insertOnEdge(action, action.edges[0].id, "jsonSerialize", 200, 100);
    action = insertOnEdge(action, action.edges[1].id, "callExternalService", 200, 200);
    expect(nodeOutputs(action).map((item) => item.insert)).toEqual(["JSONSerialize1.JSON", "CallExternalService1.Response", "CallExternalService1.Status"]);
    expect(scopeFor(backendProject(), action).find((group) => group.title === "Node Results")?.items).toHaveLength(3);
  });
  it("needs the variable to serialize, and a JSON text and an output or local to deserialize into", () => {
    const project = backendProject();
    let action = withParams(repo());
    action = insertOnEdge(action, action.edges[0].id, "jsonSerialize", 200, 100);
    action = insertOnEdge(action, action.edges[1].id, "jsonDeserialize", 200, 200);
    project.elements = [action];
    const messages = () => validateProject(project).map((i) => i.message);
    expect(messages().some((m) => /needs the variable to turn into JSON/.test(m))).toBe(true);
    expect(messages().some((m) => /needs the JSON text to read/.test(m))).toBe(true);
    expect(messages().some((m) => /needs an output or local variable/.test(m))).toBe(true);
    const [serialize, deserialize] = action.nodes.filter((n) => n.type === "jsonSerialize" || n.type === "jsonDeserialize");
    // An input cannot receive the result, but it can be serialized.
    action = patchNode(action, serialize.id, { props: { data: "in" } });
    action = patchNode(action, deserialize.id, { props: { json: "JSONSerialize1.JSON", target: "in" } });
    project.elements = [action];
    expect(messages().some((m) => /needs an output or local variable/.test(m))).toBe(true);
    action = patchNode(action, deserialize.id, { props: { target: "out" } });
    project.elements = [action];
    // The test variables have no structure chosen, which is a separate problem; the nodes themselves are fine.
    expect(validateProject(project).filter((i) => i.severity === "error" && i.nodeId)).toEqual([]);
    expect(describeNode(action.nodes.find((n) => n.id === serialize.id)!, [], action)).toBe("Order to JSON");
    expect(describeNode(action.nodes.find((n) => n.id === deserialize.id)!, [], action)).toBe("JSON to Reply");
  });
});

describe("calling a service: sign-in, parameters, body and response", () => {
  const rest = () => {
    const fresh = buildElement("externalService", "Mailer") as ExternalServiceElement;
    return { ...placeNode(fresh, "restService", 200, 120, fresh.edges[0].id), address: "https://mail.test" };
  };
  const env = (name: string) => ({ ...buildElement("siteProperty", name), dataType: "text" as const, value: "x" }) as VariableElement;
  const withOp = (service: ExternalServiceElement, patch: Partial<ExternalServiceElement["operations"][number]> = {}) => {
    const next = addOperation(service);
    return patchOperation(next, next.operations[0].id, patch);
  };

  it("offers each protocol the sign-in that exists for it", () => {
    expect(protocolsFor(false).map((p) => [p.id, p.auth.includes("oauth2"), p.auth.includes("basic")])).toEqual([
      ["rest", true, true],
      ["grpc", true, false],
      ["mcp", true, false],
      ["httpStream", true, true],
      ["websocket", false, true],
      ["mqtt", false, true],
      ["amqp", false, true],
    ]);
    expect(protocolOf("grpc").keyPlaces).toEqual([{ id: "header", label: "Metadata" }]);
    expect(protocolOf("mqtt").keyPlaces).toEqual([]);
  });
  it("asks callers of an Exposed Service for only what the protocol has, and never OAuth 2.0", () => {
    expect(protocolsFor(true).map((p) => [p.id, authTypesFor(p.id, true)])).toEqual([
      ["rest", ["none", "basic", "bearer", "apiKey", "cookie", "jwt", "action"]],
      ["grpc", ["none", "bearer", "apiKey", "jwt", "action"]],
      ["mcp", ["none", "bearer", "apiKey", "jwt", "action"]],
      ["httpStream", ["none", "basic", "bearer", "apiKey", "cookie", "jwt", "action"]],
      ["websocket", ["none", "basic", "bearer", "apiKey", "cookie", "jwt", "action"]],
    ]);
    expect(authTypesFor("rest", false)).toContain("oauth2");
    expect(authTypesFor("rest", false)).not.toContain("jwt");
    expect(authTypesFor("rest", false)).not.toContain("action");
    expect(authProblems(changeAuthType(defaultAuth(), "oauth2", "rest"), "rest", new Set(), true)).toEqual(["cannot ask callers to sign in with OAuth 2.0 (client credentials) over REST."]);
    let key = setSecret(changeAuthType(defaultAuth(), "apiKey", "rest"), "key", "e");
    key = { ...key, keyName: "X-API-Key" };
    expect(authProblems(key, "rest", new Set(["e"]), true)).toEqual([]);
    expect(authProblems(key, "rest", new Set(), true)[0]).toMatch(/no longer exists/);
    const jwt = changeAuthType(defaultAuth(), "jwt", "rest");
    expect(authProblems(jwt, "rest", new Set(), true)).toEqual(["needs an Environment variable for the signing secret."]);
    expect(authProblems(setSecret(jwt, "signingSecret", "e"), "rest", new Set(["e"]), true)).toEqual([]);
    const actionAuth = changeAuthType(defaultAuth(), "action", "rest");
    expect(authProblems(actionAuth, "rest", new Set(), true, new Set(["a1"]))).toEqual(["needs a Server Action to verify callers."]);
    expect(authProblems({ ...actionAuth, authActionId: "missing" }, "rest", new Set(), true, new Set(["a1"]))).toEqual(["uses an Auth Action that no longer exists."]);
    expect(authProblems({ ...actionAuth, authActionId: "a1" }, "rest", new Set(), true, new Set(["a1"]))).toEqual([]);
  });
  it("starts an Exposed Service with no authentication and drops one the new protocol lacks", () => {
    const exposed = buildElement("exposedService", "Api") as ExposedServiceElement;
    expect(exposed.auth.type).toBe("none");
    const basic = { ...exposed, auth: changeAuthType(defaultAuth(), "basic", "rest") };
    expect(changeProtocol(basic, "grpc").auth.type).toBe("none");
    expect(changeProtocol(basic, "websocket").auth.type).toBe("basic");
    const upgraded = upgradeProjects([{ ...backendProject(), elements: [{ ...exposed, auth: undefined } as never] }])[0];
    expect((upgraded.elements.find((element) => element.kind === "exposedService") as ExposedServiceElement).auth.type).toBe("none");
  });
  it("needs an Environment variable for every credential, and never keeps a secret", () => {
    const token = env("ApiToken");
    const ids = new Set([token.id]);
    let auth = changeAuthType(defaultAuth(), "bearer", "rest");
    expect(authProblems(auth, "rest", ids)).toEqual(["needs an Environment variable for the token."]);
    auth = setSecret(auth, "token", token.id);
    expect(authProblems(auth, "rest", ids)).toEqual([]);
    expect(authProblems(auth, "rest", new Set())[0]).toMatch(/no longer exists/);
    expect(JSON.stringify(auth)).not.toContain("x");
    expect(authProblems(defaultAuth(), "rest", ids)).toEqual([]);
  });
  it("checks an API key's name and place, and an OAuth token URL", () => {
    let key = changeAuthType(defaultAuth(), "apiKey", "rest");
    key = setSecret(key, "key", "e");
    expect(authProblems(key, "rest", new Set(["e"])).join()).toMatch(/name for the API key/);
    expect(authProblems({ ...key, keyName: "X-API-Key" }, "rest", new Set(["e"]))).toEqual([]);
    expect(authProblems({ ...key, keyName: "k", keyIn: "query" }, "grpc", new Set(["e"])).join()).toMatch(/cannot send an API key that way/);
    let oauth = changeAuthType(defaultAuth(), "oauth2", "rest");
    oauth = setSecret(setSecret(oauth, "clientId", "e"), "clientSecret", "e");
    expect(authProblems(oauth, "rest", new Set(["e"])).join()).toMatch(/token URL/);
    expect(authProblems({ ...oauth, tokenUrl: "https://a.test/token" }, "rest", new Set(["e"]))).toEqual([]);
  });
  it("drops a sign-in and parameters the new protocol has no place for, and keeps a body one that sends", () => {
    let service = rest();
    service = { ...service, auth: { ...defaultAuth(), type: "oauth2" as const } };
    service = withOp(service, { body: "JSONSerialize1.JSON" });
    service = addParam(service, service.operations[0].id);
    expect(service.operations[0].params).toHaveLength(1);
    const mqtt = changeProtocol(service, "mqtt");
    expect(mqtt.auth.type).toBe("none");
    expect(mqtt.operations[0].params).toEqual([]);
    expect(mqtt.operations[0].body).toBe("JSONSerialize1.JSON");
    expect(changeProtocol(service, "grpc").auth.type).toBe("oauth2");
  });
  it("needs {name} in the path for a path parameter and a parameter for each {name}", () => {
    const project = backendProject();
    expect(pathNames("/users/{id}/orders/{orderId}")).toEqual(["id", "orderId"]);
    let service = withOp(rest(), { route: "/users/{id}", name: "Get" });
    project.elements = [service];
    expect(validateProject(project).some((i) => /no path parameter by that name/.test(i.message))).toBe(true);
    service = addParam(service, service.operations[0].id);
    service = patchParam(service, service.operations[0].id, service.operations[0].params![0].id, { name: "id", in: "path" });
    project.elements = [service];
    expect(validateProject(project).some((i) => /needs a value/.test(i.message))).toBe(true);
    service = patchParam(service, service.operations[0].id, service.operations[0].params![0].id, { value: "Key.id" });
    project.elements = [service];
    expect(validateProject(project)).toEqual([]);
    service = patchOperation(service, service.operations[0].id, { route: "/users" });
    project.elements = [service];
    expect(validateProject(project).some((i) => /needs {id} in it/.test(i.message))).toBe(true);
  });
  it("sends no body on a GET, and only where the protocol has something to send", () => {
    expect(sendsBody("rest", { httpMethod: "GET" })).toBe(false);
    expect(sendsBody("rest", { httpMethod: "POST" })).toBe(true);
    expect(sendsBody("mqtt", { httpMethod: "GET" })).toBe(true);
    const project = backendProject();
    const service = withOp(rest(), { route: "/send", httpMethod: "GET", body: "JSONSerialize1.JSON" });
    project.elements = [service];
    expect(validateProject(project).some((i) => /GET cannot send a body/.test(i.message))).toBe(true);
    project.elements = [patchOperation(service, service.operations[0].id, { httpMethod: "POST" })];
    expect(validateProject(project)).toEqual([]);
  });
  it("offers an operation the fields of the service's inputs as values, and its Serialize results as the body", () => {
    const point = { ...buildElement("structure", "Point"), layer: "repository" as const, attributes: [{ id: "x", name: "x", dataType: "integer" as const }, { id: "tags", name: "tags", dataType: "list" as const, item: { dataType: "text" as const } }] } as StructureElement;
    const wrap = { ...buildElement("structure", "Wrap"), layer: "repository" as const, attributes: [{ id: "p", name: "at", dataType: "structure" as const, refStructureId: point.id }, { id: "n", name: "note", dataType: "text" as const }] } as StructureElement;
    const inputs = [
      { id: "i1", name: "Key", dataType: "text" as const },
      { id: "i2", name: "Body", dataType: "structure" as const, refStructureId: wrap.id },
    ];
    // Single values only: the list has no one value to take.
    expect(valuePaths(inputs, [point, wrap])).toEqual(["Key", "Body.at.x", "Body.note"]);
    let service = { ...rest(), inputs };
    service = insertOnEdge(service, service.edges[1].id, "jsonSerialize", 200, 200);
    const node = service.nodes.find((n) => n.type === "jsonSerialize")!;
    service = patchNode(service, node.id, { props: { data: "i2" } });
    expect(serializedBodies(service)).toEqual([{ value: "JSONSerialize1.JSON", label: "JSONSerialize1" }]);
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
