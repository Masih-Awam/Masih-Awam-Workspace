import { describe, expect, it } from "vitest";
import { validateCredentials } from "../../src/domain/auth";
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
  newServerActionFlow,
  patchParameter,
  reachableNodeIds,
  removeNode,
} from "../../src/domain/flow";
import { changeEngine, connectionSummary, defaultConnection, redactConnection, validateConnection } from "../../src/domain/database";
import { acceptedExtensions, defaultSsl, redactSsl, slotsToReselect, sslModeDef, validateCertFileMeta, validatePemContent } from "../../src/domain/database-ssl";
import { testConnection } from "../../src/adapters/connection-tester";
import { defaultKind, resetIfInvalid, validateDefaultValue } from "../../src/domain/default-value";
import { setTrackTimes } from "../../src/domain/audit";
import { SOFT_DELETE_COLUMN, setDeleteMode } from "../../src/domain/delete-mode";
import { upgradeProjects } from "../../src/domain/migrate";
import { entityActions } from "../../src/domain/attributes";
import { insertAtCursor } from "../../src/domain/expression-catalog";
import { addMethod, patchMethod, removeMethod } from "../../src/domain/rest";
import { autoLayout, withPosition } from "../../src/domain/diagram";
import { buildElement, createElement, createProject, uniqueName } from "../../src/domain/factories";
import type { EntityElement, ModelElement, ServerActionElement, StructureElement, VariableElement } from "../../src/domain/model";
import { seedProjects } from "../../src/domain/seed";
import { defaultFrameworkId, frameworkLabel, frameworksFor, stackDisplay, stacksFor } from "../../src/domain/stacks";
import { foldersFor, tabOfKind, tabsFor } from "../../src/domain/tree";
import { validateProject } from "../../src/domain/validate";
import {
  canImport,
  entitiesFor,
  diffImports,
  entityChoices,
  importableTables,
  importKey,
  importersOfProject,
  importersOfTable,
  usesOfTable,
} from "../../src/domain/sharing";
import { changedElementIds, changesSince, revertPending, snapshotProject, withoutPending } from "../../src/domain/pending";
import type { ProjectKind } from "../../src/domain/project";

describe("auth", () => {
  it("rejects a malformed email", () => {
    expect(validateCredentials("nope", "secret")).toMatch(/email/i);
  });
  it("rejects an empty password", () => {
    expect(validateCredentials("a@b.co", "")).toMatch(/password/i);
  });
  it("accepts valid input", () => {
    expect(validateCredentials("a@b.co", "x")).toBeNull();
  });
});

describe("stacks and tree", () => {
  it("filters stacks by project kind", () => {
    expect(stacksFor("frontend").map((s) => s.id)).toContain("react");
    expect(stacksFor("frontend").map((s) => s.id)).not.toContain("go");
    expect(stacksFor("backend").map((s) => s.id)).toContain("go");
    expect(stacksFor("fullstack").map((s) => s.id)).toEqual([
      "nextjs", "nuxt", "sveltekit", "remix", "reactrouter", "tanstackstart", "astro", "solidstart", "qwikcity", "fresh",
    ]);
    expect(stacksFor("frontend").map((s) => s.id)).toEqual([
      "react", "preact", "vue", "svelte", "solid", "angular", "qwik", "lit",
    ]);
  });
  it("shows different tabs for frontend and backend", () => {
    expect(tabsFor("frontend")).toEqual(["interface", "logic", "data"]);
    expect(tabsFor("backend")).toEqual(["processes", "logic", "data"]);
    expect(tabsFor("fullstack")).toEqual(["processes", "interface", "logic", "data"]);
  });
  it("only offers server actions on backend", () => {
    const kinds = (k: "frontend" | "backend" | "fullstack") => foldersFor("logic", k).map((f) => f.kind);
    expect(kinds("backend")).toContain("serverAction");
    expect(kinds("frontend")).not.toContain("serverAction");
    expect(kinds("frontend")).toContain("clientAction");
    expect(kinds("fullstack")).toEqual(expect.arrayContaining(["clientAction", "serverAction", "restExposed"]));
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
    expect(fe.elements.map((e) => e.name)).toEqual(["Home"]);
    expect(be.elements.map((e) => e.kind)).toEqual(["entityDiagram"]);
  });
});

describe("validateProject (TrueChange)", () => {
  it("passes for the seed projects", () => {
    for (const project of seedProjects()) expect(validateProject(project)).toEqual([]);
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
    expect(autoLayout([a])[a.id].x).toBe(40);
  });
});

describe("seed", () => {
  it("includes one project of each kind", () => {
    expect(seedProjects().map((p) => p.kind)).toEqual(["frontend", "backend", "fullstack", "database"]);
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
    a = patchParameter(a, "inputs", a.inputs[0].id, { dataType: "identifier", refEntityId: "x" });
    a = patchParameter(a, "inputs", a.inputs[0].id, { dataType: "integer" });
    expect(a.inputs[0].refEntityId).toBeUndefined();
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
  it("flags timers and REST methods without a Server Action", () => {
    const project = backend();
    const timer = buildElement("timer", "T");
    const api = buildElement("restExposed", "Api");
    if (api.kind !== "restExposed") throw new Error("unexpected kind");
    api.methods = [{ id: "m", name: "List", httpMethod: "GET", path: "invoices", actionId: "" }];
    project.elements = [timer, api];
    const messages = validateProject(project).map((i) => i.message);
    expect(messages.some((m) => /Timer "T" needs a Server Action/.test(m))).toBe(true);
    expect(messages.some((m) => /URL path starting with/.test(m))).toBe(true);
    expect(messages.some((m) => /needs a Server Action\./.test(m) && /Method/.test(m))).toBe(true);
  });
});

describe("expression helpers", () => {
  it("inserts at the cursor and replaces a selection", () => {
    expect(insertAtCursor("a + b", 2, 3, "-")).toEqual({ text: "a - b", cursor: 3 });
    expect(insertAtCursor("", 0, 0, "Length()")).toEqual({ text: "Length()", cursor: 8 });
  });
});

describe("REST methods", () => {
  it("adds, edits, and removes methods", () => {
    const api = buildElement("restExposed", "Api");
    if (api.kind !== "restExposed") throw new Error("unexpected kind");
    let next = addMethod(addMethod(api));
    expect(next.methods.map((m) => m.name)).toEqual(["Method1", "Method2"]);
    next = patchMethod(next, next.methods[0].id, { httpMethod: "POST", path: "/x" });
    expect(next.methods[0]).toMatchObject({ httpMethod: "POST", path: "/x" });
    expect(removeMethod(next, next.methods[0].id).methods).toHaveLength(1);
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
    expect(defaultConnection("sqlserver").port).toBe(1433);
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
  it("names the Oracle database field a service name", () => {
    expect(validateConnection({ ...defaultConnection("oracle"), username: "u" }).database).toMatch(/service name/);
  });
  it("summarizes a connection", () => {
    expect(connectionSummary(valid)).toBe("PostgreSQL at localhost:5432/app");
  });
  it("the stand-in tester never claims a real connection", async () => {
    const ok = await testConnection(valid, "pw");
    expect(ok).toMatchObject({ ok: true, simulated: true });
    expect(ok.message).toMatch(/no real connection/);
    expect(await testConnection({ ...valid, host: "" }, "pw")).toMatchObject({ ok: false, simulated: true });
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
  it("accepts SQL Server strict mode without files and offers Oracle a wallet", () => {
    expect(sslModeDef("sqlserver", "strict").extras).toContain("hostNameInCertificate");
    expect(sslModeDef("sqlserver", "strict").extras).not.toContain("trustServerCertificate");
    expect(sslModeDef("oracle", "tcps").slots.map((s) => s.slot)).toEqual(["wallet"]);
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
    expect(frameworksFor("go").map((f) => f.id)).toEqual(["fiber", "gin", "echo", "chi"]);
    expect(frameworksFor("nodejs").map((f) => f.id)).toContain("nestjs");
    expect(frameworksFor("bun").map((f) => f.id)).toEqual(["elysia", "hono", "express"]);
    expect(frameworksFor("php").map((f) => f.id)).toEqual(["laravel", "symfony", "codeigniter"]);
    expect(stacksFor("backend").map((s) => s.id)).toContain("bun");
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
    expect(createProject({ ...base, kind: "backend", stackId: "go", frameworkId: "gin" }).frameworkId).toBe("gin");
    expect(createProject({ ...base, kind: "backend", stackId: "go", frameworkId: "express" }).frameworkId).toBe("fiber");
    expect(createProject({ ...base, kind: "backend", stackId: "go" }).frameworkId).toBe("fiber");
    expect(createProject({ ...base, kind: "frontend", stackId: "react", frameworkId: "gin" }).frameworkId).toBeUndefined();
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
    old.elements.push(buildElement("structure", "LegacyStructure") as StructureElement);
    for (const el of old.elements) {
      if (el.kind === "entity" || el.kind === "structure") {
        for (const a of el.attributes) {
          delete (a as Partial<typeof a>).autoNumber;
          delete (a as Partial<typeof a>).deleteRule;
        }
      }
    }
    const [migrated] = upgradeProjects([old]);
    expect(migrated.elements.some((element) => element.kind === "structure")).toBe(false);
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
    let a = buildElement("serverAction", "Act") as ServerActionElement;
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
  it("works for structures too", () => {
    let structure = buildElement("structure", "S") as StructureElement;
    structure = addAttribute(addAttribute(structure));
    const second = structure.attributes[1].id;
    expect(moveAttribute(structure, second, 0).attributes.map((a) => a.name)).toEqual(["Column2", "Column1"]);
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
  it("gives a Database project only the Data tab with Tables and the diagram", () => {
    expect(tabsFor("database")).toEqual(["data"]);
    expect(foldersFor("data", "database").map((folder) => folder.kind)).toEqual(["entity", "entityDiagram"]);
  });
  it("creates a Database project with a diagram, no screen, and its connection", () => {
    const db = createProject({ ...base, kind: "database", stackId: "postgres", database: defaultConnection("postgres") });
    expect(db.elements.map((e) => e.kind)).toEqual(["entityDiagram"]);
    expect(db.database?.engine).toBe("postgres");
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
    expect(diffImports([a, b], next, [a, b, c])).toEqual({ add: [c], remove: [a] });
    expect(diffImports([a], new Set([importKey(a)]), [a, b])).toEqual({ add: [], remove: [] });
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
