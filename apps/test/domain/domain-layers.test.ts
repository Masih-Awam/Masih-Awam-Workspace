import { describe, expect, it } from "vitest";
import { addAttribute,  addReference } from "../../src/domain/attributes";
import {
  insertOnEdge } from "../../src/domain/flow";
import {   defaultConnection } from "../../src/domain/database";
import { upgradeProjects } from "../../src/domain/migrate";
import { buildElement, createElement, createProject } from "../../src/domain/factories";
import { VARIABLE_TITLES, type FlowNode } from "../../src/domain/model";
import type { EntityElement,  RepositoryActionElement, ServerActionElement, StructureElement, VariableElement } from "../../src/domain/model";
import { seedProjects } from "../../src/domain/seed";
import { NODE_DEFS, addNode as addFlowNode, assignableTargets, callsReach, nodeTarget, nodesFor, actionCalls } from "../../src/domain/flow";
import { addField,   containsItself, layerOf,  patchField, removeField, retype, retypeField, structuresIn, typeLabel, typeProblem } from "../../src/domain/types";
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
  usesOfTable } from "../../src/domain/sharing";
import { changedElementIds, changesSince, revertPending, snapshotProject, withoutPending } from "../../src/domain/pending";
import {   type ProjectKind } from "../../src/domain/project";


const backendProject = () => createProject({ name: "P", description: "", kind: "backend", stackId: "go", colorId: "amber" });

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

  it("has a Repository tab for Backend and folds server layers into Logic for Full-stack", () => {
    expect(foldersFor("repository", "backend").map((f) => f.kind)).toEqual(["repositoryAction", "externalService", "structure"]);
    expect(tabsFor("fullstack")).toEqual(["interface", "logic", "data"]);
    expect(foldersFor("logic", "fullstack").map((f) => f.kind)).toEqual(
      expect.arrayContaining(["clientAction", "serverAction", "repositoryAction", "exposedService", "externalService", "timer", "workflow", "role", "structure"]),
    );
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
    const shape = { ...(createElement("structure", [], "data") as StructureElement), name: "CounterShape" };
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
  it("shows Data Structures and Variables in its Data tab", () => {
    expect(foldersFor("data", "frontend").map((f) => f.kind)).toEqual(["structure", "siteProperty", "clientVariable", "sessionVariable"]);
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
    expect(nested("logic", "fullstack")).toEqual([
      "clientAction",
      "exposedService",
      "serverAction",
      "workflow",
      "repositoryAction",
      "externalService",
      "role",
      "structure",
      "structure",
    ]);
    expect(nested("data", "fullstack")).toEqual(["sqlQuery", "structure"]);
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

  it("keeps Data, Logic and Repository structures apart in the tree, each in its own section", () => {
    expect(foldersFor("logic", "backend").filter((f) => f.kind === "structure").map((f) => f.layer)).toEqual(["logic"]);
    expect(foldersFor("repository", "backend").filter((f) => f.kind === "structure").map((f) => f.layer)).toEqual(["repository"]);
    expect(folderScope("structure", "data")).toBe("data-structures");
    expect(folderScope("structure", "logic")).toBe("logic-structures");
    expect(foldersFor("data", "backend").filter((f) => f.kind === "structure").map((f) => f.layer)).toEqual(["data"]);
    expect(folderScope("structure", "repository")).toBe("repository-structures");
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
  it("lets a layer use only its own or lower-layer structures", () => {
    const logic = structure("Address", "logic");
    const repo = structure("Row", "repository");
    const context = { structures: [logic, repo], entityIds: new Set(["t1"]) };
    expect(typeProblem({ dataType: "structure", refStructureId: logic.id }, "logic", context)).toBeNull();
    expect(typeProblem({ dataType: "structure", refStructureId: repo.id }, "logic", context)).toMatch(/Repository structure. Logic cannot use Repository/);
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

