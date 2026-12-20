import { describe, expect, it } from "vitest";
import { validateLogoFile } from "../../src/domain/logo";
import { addAttribute, addRecord, addReference,      patchAttribute, patchRecordValue, removeAttribute, removeRecord } from "../../src/domain/attributes";
import {
  addAssignment,
  describeNode,
  addNode,
  addParameter,
  connect,
  insertOnEdge,
  nearestEdge,
  newServerActionFlow,
  patchParameter,
  reachableNodeIds,
  removeNode } from "../../src/domain/flow";
import { changeEngine, connectionSummary, defaultConnection, redactConnection, validateConnection } from "../../src/domain/database";
import { acceptedExtensions, defaultSsl, redactSsl, slotsToReselect, sslModeDef, validateCertFileMeta, validatePemContent } from "../../src/domain/database-ssl";
import { upgradeProjects } from "../../src/domain/migrate";
import { insertAtCursor } from "../../src/domain/expression-catalog";
import { expressionProblem } from "../../src/domain/expression";
import type { ExposedServiceElement } from "../../src/domain/model";
import { autoLayout, withPosition } from "../../src/domain/diagram";
import { buildElement, createElement, createProject, uniqueName } from "../../src/domain/factories";
import type { EntityElement, ModelElement,  ServerActionElement } from "../../src/domain/model";
import { seedProjects } from "../../src/domain/seed";
import { defaultFrameworkId, frameworkLabel, frameworksFor, stackDisplay, stacksFor } from "../../src/domain/stacks";
import {     retypeParameter } from "../../src/domain/flow";
import {  foldersFor, tabOfKind, tabsFor } from "../../src/domain/tree";
import { validateProject } from "../../src/domain/validate";
import { isProjectKindAvailable, PROJECT_KINDS } from "../../src/domain/project";

describe("stacks and tree", () => {
  it("filters stacks by project kind", () => {
    expect(stacksFor("frontend").map((s) => s.id)).toContain("react");
    expect(stacksFor("frontend").map((s) => s.id)).not.toContain("go");
    expect(stacksFor("backend").map((s) => s.id)).toEqual(["nodejs", "go", "python", "java", "dotnet"]);
    expect(stacksFor("fullstack").map((s) => s.id)).toEqual(["nextjs", "nuxt", "sveltekit"]);
    expect(stacksFor("frontend").map((s) => s.id)).toEqual(["react", "vue", "svelte"]);
  });
  it("marks only React, Node.js (Express & NestJS), and active kinds as available", () => {
    expect(PROJECT_KINDS.filter((k) => k.available).map((k) => k.id)).toEqual(["frontend", "backend", "database"]);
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
      "data-structures",
      "environment",
      "server-variables",
    ]);
    expect(foldersFor("data", "backend", true).map((f) => f.id)).toEqual([
      "entities",
      "diagrams",
      "queries",
      "data-structures",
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
    // Frontend projects start with a Home screen and the built-in shadcn Design System (Tokens + all 68 shadcn/ui components + Studio primitives).
    expect(fe.elements.filter((e) => e.kind === "screen").map((e) => e.name)).toEqual(["Home"]);
    expect(fe.elements.filter((e) => e.kind === "designTokens").map((e) => e.name)).toEqual(["Tokens"]);
    expect(fe.elements.filter((e) => e.kind === "uiComponent" && e.shadcn)).toHaveLength(68);
    const ds = createProject({ ...base, kind: "design", stackId: "tailwind" });
    expect(ds.elements.filter((e) => e.kind === "uiComponent").map((e) => e.name)).toEqual(["Container", "Folder", "Form", "Dialog", "Text", "Expression", "Image", "Video", "Icon", "Svg", "Button", "Link", "Input", "List", "If"]);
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

