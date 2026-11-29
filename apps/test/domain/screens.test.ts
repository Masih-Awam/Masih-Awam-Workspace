import { describe, expect, it } from "vitest";
import { buildElement, createProject } from "../../src/domain/factories";
import { addNode, assignableTargets, connect, nodesFor, owningBlock, patchNode } from "../../src/domain/flow";
import { scopeFor } from "../../src/domain/expression-catalog";
import { createId } from "../../src/domain/ids";
import { upgradeProjects } from "../../src/domain/migrate";
import type { BlockElement, ClientActionElement, FlowElement, NodeType, Parameter, ScreenElement, StructureElement } from "../../src/domain/model";
import type { Project } from "../../src/domain/project";
import { runFlow, runLifecycle, type RunLine } from "../../src/domain/run";
import { seedProjects } from "../../src/domain/seed";
import { actionsOf, handlerChoices, lifecycleFor, newBlockEvent, patchBlockEvent, removeBlockEvent, routeFor, screenRouteProblem, setEventParams, setHandler } from "../../src/domain/ui";
import { validateProject } from "../../src/domain/validate";
import { addWidget, patchWidget } from "../../src/domain/widgets";

type Step = { type: NodeType; props?: Record<string, string>; assignments?: Parameters<typeof patchNode>[2]["assignments"] };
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
const screen = (name: string, change: Partial<ScreenElement> = {}) => ({ ...(buildElement("screen", name) as ScreenElement), ...change });
const block = (name: string, change: Partial<BlockElement> = {}) => ({ ...(buildElement("block", name) as BlockElement), ...change });
const owned = (name: string, ownerId: string) => ({ ...(buildElement("clientAction", name) as ClientActionElement), ownerId });
const frontend = (elements: Project["elements"]): Project => ({ ...createProject({ name: "P", description: "", kind: "frontend", stackId: "react", colorId: "amber" }), elements });
const errors = (project: Project) => validateProject(project, [project]).filter((issue) => issue.severity === "error").map((issue) => issue.message);

describe("screens and blocks", () => {
  it("start with an address, nothing in them, and no way for a screen to be a block", () => {
    const home = buildElement("screen", "Home") as ScreenElement;
    const detail = buildElement("screen", "InvoiceDetail") as ScreenElement;
    expect([home.route, detail.route, routeFor("  Sign In  "), routeFor("")]).toEqual(["/", "/invoice-detail", "/sign-in", "/"]);
    expect(home).toMatchObject({ access: "anyone", inputs: [], outputs: [], locals: [], handlers: {}, widgets: [] });
    expect(buildElement("block", "Header")).toMatchObject({ events: [], widgets: [], handlers: {} });
    expect(lifecycleFor("screen").map((event) => event.id)).not.toContain("onParametersChanged");
    expect(lifecycleFor("block").map((event) => event.id)).toContain("onParametersChanged");
  });
  it("checks an address", () => {
    expect(screenRouteProblem("/invoices/open_1")).toBeNull();
    expect(screenRouteProblem("/")).toBeNull();
    expect(screenRouteProblem("invoices")).toMatch(/starts with "\/"/);
    expect(screenRouteProblem("/a b")).toMatch(/starts with "\/"/);
    expect(screenRouteProblem("/a/")).toMatch(/cannot end with "\/"/);
    expect(screenRouteProblem("/a//b")).toMatch(/cannot have "\/\/"/);
  });
  it("runs a Client Action at a moment of its life: its own first, then the shared ones", () => {
    const page = screen("Page");
    const mine = owned("Mine", page.id);
    const shared = buildElement("clientAction", "Shared") as ClientActionElement;
    const elsewhere = owned("Theirs", "other");
    expect(actionsOf([page, mine, shared, elsewhere], page.id).map((action) => action.name)).toEqual(["Mine"]);
    expect(handlerChoices([page, mine, shared, elsewhere], page).map((choice) => [choice.name, choice.own])).toEqual([["Mine", true], ["Shared", false]]);
    const set = setHandler(page, "onReady", mine.id);
    expect(set.handlers).toEqual({ onReady: mine.id });
    expect(setHandler(set, "onReady", undefined).handlers).toEqual({});
  });
  it("lets a block name its events, make them mandatory, and say what they carry", () => {
    let header = block("Header");
    const event = newBlockEvent(header);
    header = { ...header, events: [event] };
    expect(newBlockEvent(header).name).toBe("Event2");
    header = patchBlockEvent(header, event.id, { name: "SignedOut", mandatory: true });
    header = setEventParams(header, event.id, [field("Reason")]);
    expect(header.events[0]).toMatchObject({ name: "SignedOut", mandatory: true, params: [{ name: "Reason" }] });
    expect(removeBlockEvent(header, event.id).events).toEqual([]);
  });
});

describe("a Screen Action and a Block Action", () => {
  it("see what their owner keeps, and write to it", async () => {
    const info = logic("Info", [field("text")]);
    const kept = asStructure("Kept", info);
    const page = screen("Page", { locals: [kept] });
    const write = chain(owned("Write", page.id), [{ type: "assign", assignments: [{ id: createId(), variableId: kept.id, field: "text", value: '"hello"' }] }]);
    const read = chain(owned("Read", page.id), [{ type: "feedbackMessage", props: { message: "Kept.text" } }]);
    const main = chain(owned("Main", page.id), [{ type: "runClientAction", props: { actionId: write.id } }, { type: "runClientAction", props: { actionId: read.id } }]);
    const project = frontend([info, page, write, read, main]);
    const lines: RunLine[] = [];
    expect(await runFlow(project, main, { onLine: (line) => lines.push(line) })).toBe(true);
    expect(lines.map((line) => line.text)).toContain("Info message: hello");
    expect(assignableTargets(main, project.elements).map((target) => target.name)).toEqual(["Kept (screen variable)"]);
    expect(scopeFor(project, main).map((group) => group.title)).toEqual(["Screen Variables"]);
    expect(errors(project)).toEqual([]);
  });
  it("cannot be run by another screen's action, but a shared one can be", () => {
    const first = screen("First");
    const second = screen("Second", { route: "/second" });
    const mine = chain(owned("Mine", first.id), []);
    const theirs = chain(owned("Theirs", second.id), [{ type: "runClientAction", props: { actionId: mine.id } }]);
    expect(errors(frontend([first, second, mine, theirs])).join("\n")).toMatch(/needs another Client Action to run/);
    const shared = chain(buildElement("clientAction", "Shared") as ClientActionElement, []);
    const fine = chain(owned("Fine", second.id), [{ type: "runClientAction", props: { actionId: shared.id } }]);
    expect(errors(frontend([first, second, shared, fine]))).toEqual([]);
    const gone = chain(owned("Orphan", "nobody"), []);
    expect(errors(frontend([gone])).join("\n")).toMatch(/belongs to a screen or block that is gone/);
  });
  it("trigger an event only when they belong to a block that has it", async () => {
    const header = block("Header");
    const event = { id: createId(), name: "SignedOut", mandatory: false, params: [asStructure("Why", logic("Reason", [field("text")]))] };
    const full: BlockElement = { ...header, events: [event] };
    const trigger = chain(owned("SignOut", full.id), [{ type: "triggerEvent", props: { eventId: event.id } }]);
    expect(owningBlock(trigger, [full, trigger])?.id).toBe(full.id);
    expect(nodesFor("clientAction", "frontend", true).map((def) => def.type)).toContain("triggerEvent");
    expect(nodesFor("clientAction", "frontend", false).map((def) => def.type)).not.toContain("triggerEvent");
    expect(nodesFor("serverAction").map((def) => def.type)).not.toContain("triggerEvent");
    const lines: RunLine[] = [];
    expect(await runFlow(frontend([full, trigger]), trigger, { onLine: (line) => lines.push(line) })).toBe(true);
    expect(lines.map((line) => line.text)).toContain("Header triggered SignedOut");
    const stray = chain(buildElement("clientAction", "Stray") as ClientActionElement, [{ type: "triggerEvent", props: { eventId: event.id } }]);
    expect(errors(frontend([full, stray])).join("\n")).toMatch(/only works in an action of a block/);
    const noEvent = chain(owned("NoEvent", full.id), [{ type: "triggerEvent" }]);
    expect(errors(frontend([full, noEvent])).join("\n")).toMatch(/needs one of the events of Header/);
  });
});

describe("what TrueChange says about screens and blocks", () => {
  it("keeps addresses valid and apart, and handlers on actions that exist", () => {
    const a = screen("A", { route: "/same" });
    const b = screen("B", { route: "/SAME" });
    expect(errors(frontend([a, b])).join("\n")).toMatch(/Screen "B" has the address \/SAME, which A has too/);
    expect(errors(frontend([screen("C", { route: "bad" })])).join("\n")).toMatch(/Screen "C" needs an address that starts with "\/"/);
    expect(errors(frontend([screen("D", { handlers: { onReady: "gone" } })])).join("\n")).toMatch(/Screen "D": On Ready runs a Client Action that is gone/);
    expect(errors(frontend([screen("E", { handlers: { onParametersChanged: "x" } })])).join("\n")).toMatch(/has a handler for onParametersChanged, which a screen does not have/);
    expect(errors(frontend([block("F", { handlers: { onParametersChanged: "x" } })])).join("\n")).toMatch(/On Parameters Changed runs a Client Action that is gone/);
  });
  it("keeps names of parameters and events apart and types valid", () => {
    const twice = screen("Page", { inputs: [field("Same")], locals: [field("Same")] });
    expect(errors(frontend([twice])).length).toBeGreaterThan(0);
    const bare: Parameter = { id: createId(), name: "Raw", dataType: "text" };
    expect(errors(frontend([screen("Typed", { inputs: [bare] })])).join("\n")).toMatch(/Parameter "Raw" of Typed/);
    const dupe = block("Dupe", { events: [{ id: "1", name: "Go", mandatory: false, params: [] }, { id: "2", name: "Go", mandatory: false, params: [] }] });
    expect(errors(frontend([dupe])).length).toBeGreaterThan(0);
  });
  it("reports a widget's problem on the widget, so it can be selected", () => {
    const page = screen("Page");
    const added = addWidget(page, "button");
    const broken = patchWidget(added.owner, added.widget.id, { props: { label: "" } });
    const issue = validateProject(frontend([broken])).find((entry) => entry.message.includes("needs a label"));
    expect(issue).toMatchObject({ elementId: broken.id, nodeId: added.widget.id });
  });
});

describe("opening a screen", () => {
  it("runs what its lifecycle events run, in the order they happen, and keeps what was set", async () => {
    const info = logic("Info", [field("text")]);
    const kept = asStructure("Kept", info);
    const page = screen("Page", { locals: [kept] });
    const say = (name: string, text: string) => chain(owned(name, page.id), [{ type: "feedbackMessage", props: { message: `"${text}" + Kept.text` } }]);
    const set = chain(owned("Set", page.id), [{ type: "assign", assignments: [{ id: createId(), variableId: kept.id, field: "text", value: '"!"' }] }]);
    const [ready, render, destroy] = [say("Ready", "ready"), say("Render", "render"), say("Destroy", "destroy")];
    const opening: ScreenElement = { ...page, handlers: { onDestroy: destroy.id, onRender: render.id, onReady: ready.id, onInitialize: set.id } };
    const lines: RunLine[] = [];
    const ok = await runLifecycle(frontend([info, opening, set, ready, render, destroy]), opening, { onLine: (line) => lines.push(line) });
    expect(ok).toBe(true);
    expect(lines.map((line) => line.text).filter((text) => /^(Opening|Page:|Info message|Page is done)/.test(text))).toEqual([
      "Opening Page",
      "Page: On Initialize",
      "Page: On Ready",
      "Info message: ready!",
      "Page: On Render",
      "Info message: render!",
      "Page: On Destroy",
      "Info message: destroy!",
      "Page is done.",
    ]);
  });
  it("stops at the first handler that fails", async () => {
    const page = screen("Page");
    const fail = chain(owned("Fail", page.id), [{ type: "raiseException", props: { message: '"nope"' } }]);
    const after = chain(owned("After", page.id), [{ type: "feedbackMessage", props: { message: '"never"' } }]);
    const opening: ScreenElement = { ...page, handlers: { onInitialize: fail.id, onReady: after.id } };
    const lines: RunLine[] = [];
    expect(await runLifecycle(frontend([opening, fail, after]), opening, { onLine: (line) => lines.push(line) })).toBe(false);
    expect(lines.some((line) => line.text.includes("never"))).toBe(false);
    expect(lines.some((line) => line.text === "Page is done.")).toBe(false);
  });
});

describe("the Invoice examples' screens", () => {
  const portalOf = (projects: Project[]) => projects.find((project) => project.id === "invoice-portal")!;
  it("have widgets, the Header block with its mandatory event handled, and validate clean", () => {
    const projects = seedProjects();
    const portal = portalOf(projects);
    const byName = <T extends ScreenElement | BlockElement>(kind: T["kind"], name: string) => portal.elements.find((element) => element.kind === kind && element.name === name) as T;
    expect(byName<ScreenElement>("screen", "Login").widgets.length).toBeGreaterThan(0);
    expect(byName<ScreenElement>("screen", "Invoices").widgets.map((widget) => widget.type)).toEqual(["blockInstance", "list"]);
    const header = byName<BlockElement>("block", "Header");
    expect(header.events).toMatchObject([{ name: "SignedOut", mandatory: true }]);
    expect(actionsOf(portal.elements, header.id).map((action) => action.name)).toEqual(["SignOut"]);
    for (const project of projects) expect(validateProject(project, projects)).toEqual([]);
  });
  it("open the Invoices screen: prepare, load through the service, and list", async () => {
    const projects = seedProjects();
    const portal = portalOf(projects);
    const invoices = portal.elements.find((element) => element.kind === "screen" && element.name === "Invoices") as ScreenElement;
    const lines: RunLine[] = [];
    expect(await runLifecycle(portal, invoices, { onLine: (line) => lines.push(line), projects })).toBe(true);
    const texts = lines.map((line) => line.text);
    expect(texts).toEqual(expect.arrayContaining(["Invoices: On Initialize", "Invoices: On Ready"]));
    expect(texts.some((text) => text.startsWith("Would call InvoicesApi.List"))).toBe(true);
  });
  it("are filled into a saved copy that still has them empty, and left alone once edited", () => {
    const bare = seedProjects().map((project) => ({
      ...project,
      elements: project.elements.map((element) => (element.kind === "screen" || element.kind === "block" ? { id: element.id, name: element.name, kind: element.kind } : element)),
    }));
    const upgraded = upgradeProjects(bare as never);
    const portal = portalOf(upgraded);
    const invoices = portal.elements.find((element) => element.kind === "screen" && element.name === "Invoices") as ScreenElement;
    expect(invoices.widgets.length).toBe(2);
    expect(invoices.route).toBe("/invoices");
    const edited = upgraded.map((project) => project.id !== "invoice-portal" ? project : { ...project, elements: project.elements.map((element) => element.id === invoices.id ? addWidget(invoices, "text").owner : element) });
    const kept = portalOf(upgradeProjects(edited)).elements.find((element) => element.id === invoices.id) as ScreenElement;
    expect(kept.widgets.length).toBe(3);
  });
});
