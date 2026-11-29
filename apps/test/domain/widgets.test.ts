import { describe, expect, it } from "vitest";
import { buildElement } from "../../src/domain/factories";
import { scopeForWidget } from "../../src/domain/expression-catalog";
import { createId } from "../../src/domain/ids";
import type { BlockElement, ClientActionElement, Parameter, ScreenElement, StructureElement, UiElement, VariableElement } from "../../src/domain/model";
import type { Project } from "../../src/domain/project";
import { isShown, listItemType, listRows, previewScope, showValue, withItem } from "../../src/domain/preview";
import { createProject } from "../../src/domain/factories";
import { WIDGET_DEFS, addWidget, addWidgetAt, blockReaches, blockUses, createWidget, findWidget, instanceHandler, instanceInput, moveWidget, nudgeWidget, patchWidget, removeWidget, walkWidgets, widgetPath, widgetProblems } from "../../src/domain/widgets";

const screen = (name = "Home") => buildElement("screen", name) as ScreenElement;
const block = (name = "Header") => buildElement("block", name) as BlockElement;
const names = (owner: UiElement) => walkWidgets(owner.widgets).map(({ widget, depth }) => `${"-".repeat(depth)}${widget.name}`);

describe("the tree of widgets", () => {
  it("adds into a container, after a widget that holds nothing, or at the top", () => {
    let owner = screen();
    const a = addWidget(owner, "container");
    owner = a.owner;
    const b = addWidget(owner, "text", a.widget.id);
    owner = b.owner;
    // A Text holds nothing, so the next one goes after it, inside the same container.
    const c = addWidget(owner, "button", b.widget.id);
    owner = c.owner;
    const d = addWidget(owner, "form");
    owner = d.owner;
    expect(names(owner)).toEqual(["Container1", "-Text1", "-Button1", "Form1"]);
    expect(WIDGET_DEFS.text.container).toBe(false);
    // Names are unique across the whole tree, however deep.
    expect(names(addWidget(owner, "text", a.widget.id).owner)).toContain("-Text2");
  });
  it("inserts at a chosen position at the root or inside a container", () => {
    const first = addWidget(screen(), "text");
    const second = addWidget(first.owner, "button");
    const last = addWidgetAt(second.owner, "image", null, 1);
    expect(last.owner.widgets.map((widget) => widget.type)).toEqual(["text", "image", "button"]);

    const container = addWidget(last.owner, "container");
    const nestedFirst = addWidget(container.owner, "text", container.widget.id);
    const nestedLast = addWidgetAt(nestedFirst.owner, "button", container.widget.id, 0);
    expect(findWidget(nestedLast.owner.widgets, container.widget.id)?.children.map((widget) => widget.type)).toEqual(["button", "text"]);
  });
  it("finds, patches and removes a widget at any depth", () => {
    let owner = screen();
    const box = addWidget(owner, "container");
    owner = addWidget(box.owner, "text", box.widget.id).owner;
    const text = walkWidgets(owner.widgets)[1].widget;
    expect(findWidget(owner.widgets, text.id)?.name).toBe("Text1");
    expect(widgetPath(owner.widgets, text.id).map((entry) => entry.name)).toEqual(["Container1", "Text1"]);
    owner = patchWidget(owner, text.id, { name: "Greeting", props: { text: "Hello" } });
    expect(findWidget(owner.widgets, text.id)).toMatchObject({ name: "Greeting", props: { text: "Hello", style: "body" } });
    expect(names(removeWidget(owner, text.id))).toEqual(["Container1"]);
    expect(names(removeWidget(owner, box.widget.id))).toEqual([]);
  });
  it("moves a widget among its siblings and into another container, never into itself, into what is inside it, or into what holds nothing", () => {
    const first = addWidget(screen(), "container");
    const second = addWidget(first.owner, "container", first.widget.id);
    const text = addWidget(second.owner, "text");
    const button = addWidget(text.owner, "button");
    const owner = button.owner;
    expect(names(owner)).toEqual(["Container1", "-Container2", "Text1", "Button1"]);
    expect(names(nudgeWidget(owner, first.widget.id, 1))).toEqual(["Text1", "Container1", "-Container2", "Button1"]);
    expect(names(nudgeWidget(owner, first.widget.id, -1))).toEqual(names(owner));
    expect(names(nudgeWidget(owner, button.widget.id, 1))).toEqual(names(owner));
    expect(names(moveWidget(owner, text.widget.id, first.widget.id, 0))).toEqual(["Container1", "-Text1", "-Container2", "Button1"]);
    expect(names(moveWidget(owner, button.widget.id, null, 0))).toEqual(["Button1", "Container1", "-Container2", "Text1"]);
    expect(moveWidget(owner, first.widget.id, first.widget.id, 0)).toBe(owner);
    expect(moveWidget(owner, first.widget.id, second.widget.id, 0)).toBe(owner);
    expect(moveWidget(owner, button.widget.id, text.widget.id, 0)).toBe(owner);
  });
  it("uses the post-removal sibling position when moving within the same parent", () => {
    const first = addWidget(screen(), "text");
    const second = addWidget(first.owner, "button");
    const third = addWidget(second.owner, "image");
    expect(third.owner.widgets.map((widget) => widget.type)).toEqual(["text", "button", "image"]);
    expect(moveWidget(third.owner, first.widget.id, null, 2).widgets.map((widget) => widget.type)).toEqual(["button", "image", "text"]);
    expect(moveWidget(third.owner, third.widget.id, null, 0).widgets.map((widget) => widget.type)).toEqual(["image", "text", "button"]);
  });
});

describe("blocks that hold blocks", () => {
  it("finds a block that holds itself, directly or through others", () => {
    const a = block("A");
    const b = block("B");
    const withB = addWidget(a, "blockInstance");
    const inA = patchWidget(withB.owner, withB.widget.id, { props: { blockId: b.id } });
    const inB = patchWidget(addWidget(b, "blockInstance").owner, walkWidgets(addWidget(b, "blockInstance").owner.widgets)[0].widget.id, { props: { blockId: a.id } });
    const uses = blockUses([inA, inB]);
    expect(uses.get(a.id)).toEqual([b.id]);
    expect(blockReaches(uses, a.id, b.id)).toBe(true);
    expect(blockReaches(uses, a.id, a.id)).toBe(true);
    expect(blockReaches(blockUses([inA, b]), b.id, a.id)).toBe(false);
  });
});

describe("what is wrong with the widgets", () => {
  const messages = (owner: UiElement, elements: Project["elements"] = []) => widgetProblems(owner, [owner, ...elements]).map((problem) => problem.message);
  const withWidget = (type: Parameters<typeof createWidget>[0], props: Record<string, string> = {}) => {
    const owner = screen("Page");
    const added = addWidget(owner, type);
    return patchWidget(added.owner, added.widget.id, { props });
  };
  it("asks for what a widget needs", () => {
    expect(messages(withWidget("button", { label: "" }))).toEqual(["Button1 in Page: needs a label."]);
    expect(messages(withWidget("link", { label: "Go" }))).toEqual(["Link1 in Page: needs a screen to go to."]);
    expect(messages(withWidget("input", {}))).toEqual(["Input1 in Page: needs a variable to put what is typed in."]);
    expect(messages(withWidget("list", { source: "" }))).toEqual(["List1 in Page: needs a list to show."]);
    expect(messages(withWidget("if", {}))).toEqual(["If1 in Page: needs a condition."]);
    expect(messages(withWidget("expression", {}))).toEqual(["Expression1 in Page: needs a value."]);
    expect(messages(withWidget("image", {}))).toEqual(["Image1 in Page: needs a source."]);
    expect(messages(withWidget("blockInstance", {}))).toEqual(["Block1 in Page: needs a block."]);
    expect(messages(withWidget("text", {}))).toEqual([]);
  });
  it("checks every expression, and the action and screen a widget points to", () => {
    expect(messages(withWidget("expression", { value: "Round(" }))[0]).toMatch(/Value does not read right/);
    expect(messages(withWidget("container", { visible: '"open' }))[0]).toMatch(/Visible does not read right/);
    expect(messages(withWidget("button", { label: "Go", onClick: "gone" }))).toEqual(["Button1 in Page: On Click runs a Client Action that is gone."]);
    const shared = buildElement("clientAction", "Shared") as ClientActionElement;
    expect(messages(withWidget("button", { label: "Go", onClick: shared.id }), [shared])).toEqual([]);
    const other = screen("Other");
    const mine = { ...(buildElement("clientAction", "Mine") as ClientActionElement), ownerId: other.id };
    expect(messages(withWidget("button", { label: "Go", onClick: mine.id }), [mine, other])).toEqual(["Button1 in Page: On Click runs a Client Action that is gone."]);
    expect(messages(withWidget("link", { label: "Go", screenId: other.id }), [other])).toEqual([]);
  });
  it("wants a block, not itself, with its mandatory events handled", () => {
    const header = block("Header");
    const event = { id: createId(), name: "SignedOut", mandatory: true, params: [] };
    const heading: Parameter = { id: createId(), name: "Heading", dataType: "structure" };
    const full: BlockElement = { ...header, events: [event], inputs: [heading] };
    const page = screen("Page");
    const placed = addWidget(page, "blockInstance");
    const use = (props: Record<string, string>) => patchWidget(placed.owner, placed.widget.id, { props });
    expect(messages(use({ blockId: full.id }), [full])).toEqual(["Block1 in Page: needs something to run when Header triggers SignedOut."]);
    const action = buildElement("clientAction", "Out") as ClientActionElement;
    expect(messages(use({ blockId: full.id, [instanceHandler(event.id)]: action.id }), [full, action])).toEqual([]);
    expect(messages(use({ blockId: full.id, [instanceHandler(event.id)]: "gone" }), [full])).toEqual(["Block1 in Page: the handler of SignedOut is a Client Action that is gone."]);
    expect(messages(use({ blockId: full.id, [instanceHandler(event.id)]: action.id, [instanceInput(heading)]: "Round(" }), [full, action])[0]).toMatch(/Heading does not read right/);
    const selfUse = addWidget(full, "blockInstance");
    const loop = patchWidget(selfUse.owner, selfUse.widget.id, { props: { blockId: full.id, [instanceHandler(event.id)]: action.id } });
    expect(widgetProblems(loop, [loop, action]).map((problem) => problem.message)).toEqual(["Block1 in Header: would put Header inside itself through Header."]);
  });
});

describe("the preview", () => {
  const counter: StructureElement = { ...(buildElement("structure", "Counter") as StructureElement), layer: "logic", attributes: [{ id: createId(), name: "value", dataType: "text" }] };
  const item: StructureElement = { ...(buildElement("structure", "Item") as StructureElement), layer: "logic", attributes: [{ id: createId(), name: "title", dataType: "text" }] };
  const variable: VariableElement = { ...(buildElement("clientVariable", "Session") as VariableElement), dataType: "structure", refStructureId: counter.id };
  const owner: ScreenElement = {
    ...screen("Page"),
    inputs: [{ id: createId(), name: "Mode", dataType: "structure", refStructureId: counter.id }],
    locals: [{ id: createId(), name: "Items", dataType: "list", item: { dataType: "structure", refStructureId: item.id } }],
  };
  const project: Project = { ...createProject({ name: "P", description: "", kind: "frontend", stackId: "react", colorId: "amber" }), elements: [counter, item, variable, owner] };

  it("starts with the default of everything a widget can read", () => {
    const scope = previewScope(project, owner);
    expect([...scope.keys()]).toEqual(["Mode", "Items", "Session"]);
    expect(scope.get("Mode")).toEqual({ value: "" });
    expect(scope.get("Items")).toEqual([]);
  });
  it("shows a value, and what was wrong with it instead of breaking", () => {
    const scope = previewScope(project, owner);
    expect(showValue('"Mode: " + Mode.value', scope)).toEqual({ text: "Mode: ", failed: false });
    expect(showValue("", scope)).toEqual({ text: "", failed: false });
    expect(showValue("Missing", scope)).toMatchObject({ failed: true });
    expect(showValue("Round(", scope).failed).toBe(true);
  });
  it("hides a widget only when its expression says no", () => {
    const scope = previewScope(project, owner);
    expect(isShown(undefined, scope)).toBe(true);
    expect(isShown("", scope)).toBe(true);
    expect(isShown("1 = 2", scope)).toBe(false);
    expect(isShown("Mode.value = \"\"", scope)).toBe(true);
    expect(isShown("Missing", scope)).toBe(true);
  });
  it("draws a list from its items, or one made-up row from the type when it is empty", () => {
    const scope = previewScope(project, owner);
    expect(listItemType(project, owner, "Items")).toEqual({ dataType: "structure", refStructureId: item.id });
    expect(listItemType(project, owner, "Mode")).toBeUndefined();
    expect(listRows(project, owner, "Items", scope)).toEqual({ rows: [{ title: "" }], sample: true });
    expect(listRows(project, owner, "Mode", scope)).toEqual({ rows: [], sample: false });
    const filled = new Map(scope).set("Items", [{ title: "a" }, { title: "b" }]);
    expect(listRows(project, owner, "Items", filled)).toEqual({ rows: [{ title: "a" }, { title: "b" }], sample: false });
    const inside = withItem(scope, { title: "a" }, 3);
    expect(showValue("Current.title + IntegerToText(Index)", inside).text).toBe("a3");
  });
  it("offers a widget the item of the list it is in, with the fields of its type", () => {
    const list = addWidget(owner, "list");
    const inside = addWidget(patchWidget(list.owner, list.widget.id, { props: { source: "Items" } }), "text", list.widget.id);
    const text = walkWidgets(inside.owner.widgets)[1].widget;
    const groups = scopeForWidget(project, inside.owner, text.id);
    expect(groups.map((group) => group.title)).toEqual(["Screen Inputs", "Screen Variables", "Client Variables", "List Item"]);
    expect(groups.find((group) => group.title === "List Item")?.items.map((entry) => entry.insert)).toEqual(["Current", "Current.title", "Index"]);
    // Outside the list there is no item to read.
    expect(scopeForWidget(project, inside.owner, list.widget.id).map((group) => group.title)).not.toContain("List Item");
    const bare = scopeForWidget(project, { ...owner, widgets: [] }, "none").map((group) => group.title);
    expect(bare).toEqual(["Screen Inputs", "Screen Variables", "Client Variables"]);
  });
});
