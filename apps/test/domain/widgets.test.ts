import { describe, expect, it } from "vitest";
import { buildElement } from "../../src/domain/factories";
import { scopeForWidget } from "../../src/domain/expression-catalog";
import { createId } from "../../src/domain/ids";
import type { BlockElement, ClientActionElement, Parameter, ScreenElement, StructureElement, UiComponentElement, UiElement, VariableElement } from "../../src/domain/model";
import type { Project } from "../../src/domain/project";
import { tailwindTheme as theme } from "../../src/lib/tailwind-theme";
import { isShown, listItemType, listRows, previewScope, showValue, withItem } from "../../src/domain/preview";
import { createElement, createProject, withDefaultUiComponents } from "../../src/domain/factories";
import { foldersFor } from "../../src/domain/tree";
import { COMPONENT_BASES, WIDGET_DEFS, addComponentAt, addWidget, classesOf, codeClasses, componentFields, componentOf, propsOf, resetToComponent, addWidgetAt, blockReaches, blockUses, createWidget, findWidget, instanceHandler, instanceInput, moveWidget, duplicateWidget, nudgeWidget, patchWidget, removeWidget, walkWidgets, widgetPath, widgetProblems } from "../../src/domain/widgets";
import { applyContainerLayout, gapClassForPx, readContainerLayout } from "../../src/domain/container-layout";
import { SHADCN_CATEGORIES, SHADCN_UI_COMPONENTS } from "../../src/domain/shadcn-catalog";
import { LAYOUT_PATTERNS, addPatternAt } from "../../src/domain/shadcn-patterns";
import { shadcnFieldsFor } from "../../src/domain/shadcn-props";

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
  it("handles widgets loaded from REST/MCP without a children array", () => {
    const owner = {
      ...screen("Remote"),
      widgets: [
        {
          id: "w-root",
          type: "container" as const,
          name: "Root",
          props: {},
          children: [
            { id: "w-leaf", type: "button" as const, name: "Save", props: { label: '"Save"' } } as unknown as ScreenElement["widgets"][number],
          ],
        },
      ],
    };
    expect(walkWidgets(owner.widgets).map((entry) => entry.widget.id)).toEqual(["w-root", "w-leaf"]);
    expect(widgetPath(owner.widgets, "w-leaf").map((entry) => entry.id)).toEqual(["w-root", "w-leaf"]);
    const patched = patchWidget(owner, "w-leaf", { props: { label: '"Updated"' } });
    expect(findWidget(patched.widgets, "w-leaf")?.props.label).toBe('"Updated"');
    expect(widgetProblems(owner, [owner])).toEqual([]);
  });
});

describe("how a widget looks", () => {
  const project = (): Project => createProject({ name: "Demo", description: "", kind: "frontend", stackId: "react", colorId: "blue" });

  it("starts with the Tailwind classes of its type, kept in the widget so the code and the controls can both change them", () => {
    const added = addWidget(screen(), "button");
    expect(added.widget.classes).toBe(WIDGET_DEFS.button.classes);
    expect(classesOf(added.widget, project(), theme)).toBe(WIDGET_DEFS.button.classes);
    // A folder has nothing to style, so it has no look to keep.
    expect(addWidget(screen(), "folder").widget.classes).toBeUndefined();
  });

  it("keeps the classes it is given, in any order", () => {
    const { owner, widget } = addWidget(screen(), "text");
    const patched = patchWidget(owner, widget.id, { classes: "text-2xl font-bold" });
    expect(classesOf(findWidget(patched.widgets, widget.id)!, project(), theme)).toBe("text-2xl font-bold");
  });

  it("gives a widget saved without classes the look it was drawn with: its type, the project's defaults, then its own style", () => {
    const base = { id: "w", name: "Old", props: { style: "heading" }, children: [] };
    expect(classesOf({ ...base, type: "text" }, project(), theme)).toBe("text-lg font-semibold");
    // Its own style is added to that: a color here, a padding there.
    const styled = classesOf({ ...base, type: "text", style: { color: { desktop: "#ff0000" }, padding: { desktop: { top: "8px", right: "8px", bottom: "8px", left: "8px" } } } }, project(), theme);
    expect(styled.split(" ").sort()).toEqual(["font-semibold", "p-2", "text-[#ff0000]", "text-lg"].sort());
    // A button used to be the studio's own, in its colors and variant/size.
    expect(classesOf({ ...base, type: "button", props: { variant: "outline" } }, project(), theme)).toContain("border");
    expect(classesOf({ ...base, type: "button", props: { variant: "secondary", size: "lg" } }, project(), theme)).toContain("bg-secondary");
    expect(classesOf({ ...base, type: "button", props: { variant: "secondary", size: "lg" } }, project(), theme)).toContain("px-6");
    expect(classesOf({ ...base, type: "button", props: { variant: "ghost" } }, project(), theme)).toContain("hover:bg-accent");
    // The project says how a container is laid out and spaced unless it says otherwise.
    const container = classesOf({ ...base, type: "container", props: {} }, project(), theme);
    expect(container).toContain("flex-col");
    expect(container).toContain("gap-3");
    expect(container).toContain("p-1");
  });

  it("lists each class once across every screen and block, those of widgets saved without classes too", () => {
    let one = screen("One");
    one = addWidget(one, "text").owner;
    one = addWidget(one, "text").owner;
    const two = addWidget(block("Two"), "container").owner;
    const old = { id: "old", type: "link" as const, name: "Old", props: {}, children: [] };
    const withOld = { ...two, widgets: [...two.widgets, old] };
    const listed = codeClasses({ ...project(), elements: [one, withOld] }, theme);
    expect(listed).toEqual([...new Set(listed)].sort());
    expect(listed).toContain("text-base");
    expect(listed).toContain("flex");
    expect(listed).toContain("font-medium");
    expect(listed).not.toContain("bg-blue-600");
  });
});

describe("UI Components", () => {
  const project = (): Project => createProject({ name: "Demo", description: "", kind: "frontend", stackId: "react", colorId: "blue" });
  const made = (variant: "button" | "text" | "container" = "button"): UiComponentElement => {
    const component = createElement("uiComponent", [], variant) as UiComponentElement;
    return { ...component, name: "Primary", props: { ...component.props, label: "Save" }, classes: "bg-red-500 px-6" };
  };
  const used = () => {
    const component = made();
    const { owner, widget } = addComponentAt(screen("Page"), component, null, 0);
    return { component, owner, widget, elements: [owner, component] };
  };

  it("is made from a kind of widget, starting with that widget's own look and settings", () => {
    const text = createElement("uiComponent", [], "text") as UiComponentElement;
    expect(text.widget).toBe("text");
    expect(text.classes).toBe(WIDGET_DEFS.text.classes);
    expect(text.props).toEqual(WIDGET_DEFS.text.defaults);
    expect(text.name).toBe("Text1");
    const second = createElement("uiComponent", [text], "text");
    expect(second.name).toBe("Text2");
    // Only the widgets that have a look of their own can be one.
    expect(foldersFor("interface", "design").find((folder) => folder.kind === "uiComponent")?.variants?.map((variant) => variant.id)).toEqual(["container", "folder", "form", "dialog", "text", "expression", "image", "video", "icon", "svg", "button", "link", "input", "list", "if"]);
    // Frontend and full-stack projects include built-in UI Components; backend does not.
    for (const kind of ["frontend", "fullstack"] as const) expect(foldersFor("interface", kind).some((folder) => folder.kind === "uiComponent")).toBe(true);
    expect(foldersFor("interface", "backend").some((folder) => folder.kind === "uiComponent")).toBe(false);
  });

  it("starts as one for each kind of widget in UI projects, and nowhere else", () => {
    const design = createProject({ name: "Brand", description: "", kind: "design", stackId: "tailwind", colorId: "blue" });
    expect(design.elements.filter((element) => element.kind === "uiComponent").map((element) => (element as UiComponentElement).widget)).toEqual(COMPONENT_BASES);
    expect(COMPONENT_BASES).not.toContain("blockInstance");
    // Frontend and full-stack projects start with built-in UI Components; backend has none.
    for (const kind of ["frontend", "fullstack"] as const) {
      const uiProject = withDefaultUiComponents(createProject({ name: "App", description: "", kind, stackId: "react", colorId: "blue" }));
      const widgets = new Set(uiProject.elements.filter((element) => element.kind === "uiComponent").map((element) => (element as UiComponentElement).widget));
      for (const base of COMPONENT_BASES) expect(widgets.has(base)).toBe(true);
      expect(uiProject.elements.filter((element) => element.kind === "uiComponent" && element.shadcn)).toHaveLength(68);
    }
    const backend = withDefaultUiComponents(createProject({ name: "Api", description: "", kind: "backend", stackId: "go", colorId: "blue" }));
    expect(backend.elements.some((element) => element.kind === "uiComponent")).toBe(false);
    // A Design System that has components, even only one, is left as it is.
    const some = { ...design, elements: [...design.elements.filter((element) => element.kind !== "uiComponent"), made()] };
    expect(withDefaultUiComponents(some)).toBe(some);
    const none = { ...design, elements: design.elements.filter((element) => element.kind !== "uiComponent") };
    expect(withDefaultUiComponents(none).elements.filter((element) => element.kind === "uiComponent")).toHaveLength(COMPONENT_BASES.length);
  });

  it("is put on a screen as a use that sets nothing itself", () => {
    const { component, owner, widget } = used();
    expect(widget).toMatchObject({ type: "button", componentId: component.id, props: {}, children: [] });
    expect(widget.classes).toBeUndefined();
    expect(widget.name).toBe("Primary1");
    expect(componentOf(widget, [owner, component])).toBe(component);
    expect(componentOf(widget, [owner])).toBeUndefined();
    expect(componentFields("button").map((field) => field.key)).toEqual(["label", "icon"]);
    expect(componentFields("text").map((field) => field.key)).toEqual(["text"]);
  });

  it("looks and reads as the component does, and follows it when it changes", () => {
    const { component, widget, elements } = used();
    const base = { ...project(), elements };
    expect(classesOf(widget, base, theme)).toBe("bg-red-500 px-6");
    expect(propsOf(widget, elements).label).toBe("Save");
    const changed = { ...component, classes: "bg-green-500", props: { ...component.props, label: "Send" } };
    const later = { ...base, elements: [elements[0], changed] };
    expect(classesOf(widget, later, theme)).toBe("bg-green-500");
    expect(propsOf(widget, later.elements).label).toBe("Send");
  });

  it("keeps what a use sets itself over the component, and goes back when reset", () => {
    const { component, owner, widget, elements } = used();
    const base = { ...project(), elements };
    const own = patchWidget(owner, widget.id, { props: { label: "Cancel" }, classes: "bg-gray-200" });
    const ownWidget = findWidget(own.widgets, widget.id)!;
    expect(classesOf(ownWidget, base, theme)).toBe("bg-gray-200");
    expect(propsOf(ownWidget, elements).label).toBe("Cancel");
    const reset = findWidget(resetToComponent(own, widget.id).widgets, widget.id)!;
    expect(classesOf(reset, base, theme)).toBe(component.classes);
    expect(propsOf(reset, elements).label).toBe("Save");
  });

  it("does not ask a use for what its component already has, and says when the component is gone", () => {
    const { owner, component } = used();
    expect(widgetProblems(owner, [owner, component])).toEqual([]);
    const gone = widgetProblems(owner, [owner]).map((problem) => problem.message);
    expect(gone).toContain("Primary1 in Page: is a use of a UI Component that is gone.");
    // A button with no label of its own and no component to give it one still needs it.
    expect(gone).toContain("Primary1 in Page: needs a label.");
  });

  it("is a use that can be moved, copied and given its own children like any widget", () => {
    const { component } = used();
    const holder = addComponentAt(screen("Page"), made("container"), null, 0);
    const child = addWidget(holder.owner, "text", holder.widget.id);
    expect(findWidget(child.owner.widgets, holder.widget.id)!.children).toHaveLength(1);
    expect(duplicateWidget(child.owner, holder.widget.id).widget?.componentId).toBe(holder.widget.componentId);
    expect(component.widget).toBe("button");
  });

  it("counts the classes of every component for the preview", () => {
    const { owner, component } = used();
    const classes = codeClasses({ ...project(), elements: [owner, { ...component, classes: "ring-2 rounded-xl" }] }, theme);
    expect(classes).toContain("ring-2");
    expect(classes).toContain("rounded-xl");
  });

  it("populates styled default children when dropping a compound shadcn container component", () => {
    const app = project();
    const card = app.elements.find((e): e is UiComponentElement => e.kind === "uiComponent" && e.shadcn === "card")!;
    const { owner, widget } = addComponentAt(screen("Page"), card, null, 0);
    expect(widget.children.length).toBeGreaterThanOrEqual(3);
    const allNames = walkWidgets(owner.widgets).map((w) => w.widget.name);
    expect(new Set(allNames).size).toBe(allNames.length);
  });

  it("inserts all OutSystems-style layout patterns with unique IDs/names and provides shadcn list/event fields", () => {
    let owner = screen("Page");
    for (const pattern of LAYOUT_PATTERNS) {
      const res = addPatternAt(owner, pattern.id, null, owner.widgets.length);
      owner = res.owner;
      expect(res.widget).toBeDefined();
      if (res.widget!.props.shellRole === "hero") {
        expect(res.widget!.props.heroStyle).toBeTruthy();
      } else if (res.widget!.props.shellRole === "user-menu") {
        expect(res.widget!.props.profileStyle).toBeTruthy();
      } else {
        expect(res.widget!.children.length).toBeGreaterThan(0);
      }
    }
    const allNames = walkWidgets(owner.widgets).map((w) => w.widget.name);
    expect(new Set(allNames).size).toBe(allNames.length);
    expect(shadcnFieldsFor("select").some((f) => f.kind === "listEditor" && f.listSchema === "options")).toBe(true);
    expect(shadcnFieldsFor("chart").some((f) => f.key === "chartType")).toBe(true);
    expect(shadcnFieldsFor("sheet").some((f) => f.key === "side")).toBe(true);
  });
});

describe("folders in the List View", () => {
  it("hold widgets, can be moved into and out of, and have nothing of their own to set or style", () => {
    let owner = screen();
    const folder = addWidget(owner, "folder");
    owner = folder.owner;
    const text = addWidget(owner, "text");
    owner = text.owner;
    expect(WIDGET_DEFS.folder.container).toBe(true);
    expect(WIDGET_DEFS.folder.fields).toEqual([]);
    expect(WIDGET_DEFS.folder.styleSupports).toEqual([]);
    owner = moveWidget(owner, text.widget.id, folder.widget.id, 0);
    expect(names(owner)).toEqual(["Folder1", "-Text1"]);
    owner = moveWidget(owner, text.widget.id, null, 0);
    expect(names(owner)).toEqual(["Text1", "Folder1"]);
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
    expect(messages(withWidget("image", {}))).toEqual(["Image1 in Page: needs an Asset or a source."]);
    expect(messages(withWidget("blockInstance", {}))).toEqual(["Block1 in Page: needs a block."]);
    expect(messages(withWidget("text", {}))).toEqual([]);
    expect(messages(withWidget("folder", {}))).toEqual([]);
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
    expect(messages(use({ blockId: full.id, [instanceHandler(event.id)]: action.id, "in:dead-input-id": "Current" }), [full, action])).toEqual([
      "Block1 in Page: binds an obsolete input (dead-input-id) that Header no longer has.",
    ]);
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

describe("container layout and shadcn toolbox metadata", () => {
  it("switches container direction, gap, and align cleanly", () => {
    const start = "flex w-full flex-row flex-wrap gap-4";
    expect(readContainerLayout(start)).toEqual({ direction: "horizontal", gapPx: 16, align: "stretch" });
    const vert = applyContainerLayout(start, { direction: "vertical", gapPx: 24, align: "center" });
    expect(vert.layoutProp).toBe("column");
    expect(vert.classes).toContain("flex-col");
    expect(vert.classes).toContain("gap-6");
    expect(vert.classes).not.toContain("flex-row");
    expect(readContainerLayout(vert.classes, { layout: vert.layoutProp! })).toEqual({ direction: "vertical", gapPx: 24, align: "center" });
    const horiz = applyContainerLayout(vert.classes, { direction: "horizontal", gapPx: 18 });
    expect(horiz.layoutProp).toBe("row");
    expect(horiz.classes).toContain("flex-row");
    expect(horiz.classes).toContain("gap-[18px]");
    expect(readContainerLayout(horiz.classes, { layout: horiz.layoutProp! })).toEqual({ direction: "horizontal", gapPx: 18, align: "center" });
    expect(gapClassForPx(0)).toBe("gap-0");
    expect(gapClassForPx(16)).toBe("gap-4");
    expect(gapClassForPx(20)).toBe("gap-5");
  });

  it("exposes orientation for all 10 orientable shadcn components", () => {
    const orientable = [
      "separator",
      "carousel",
      "tabs",
      "radio-group",
      "toggle-group",
      "button-group",
      "resizable",
      "slider",
      "field",
      "navigation-menu",
    ];
    for (const slug of orientable) {
      expect(shadcnFieldsFor(slug).some((f) => f.key === "orientation")).toBe(true);
    }
  });

  it("maps all 68 shadcn catalog components to declared SHADCN_CATEGORIES", () => {
    const allowed = new Set<string>(SHADCN_CATEGORIES);
    expect(SHADCN_UI_COMPONENTS.length).toBe(68);
    for (const spec of SHADCN_UI_COMPONENTS) {
      expect(allowed.has(spec.category)).toBe(true);
    }
  });

  it("builds Dashboard Page (and app-shell alias) with logo, user logout menu, toggles, leaf button navs, and zero TrueChange errors", () => {
    const page = screen("Home");
    const { owner, widget } = addPatternAt(page, "dashboard-page", null, 0);
    expect(widget?.classes).toContain("min-h-screen");
    expect(widgetProblems(owner, [owner])).toEqual([]);
    const all = walkWidgets(owner.widgets).map((w) => w.widget);
    const brand = all.find((w) => w.name.startsWith("AppBrand"));
    expect(brand?.props.shellRole).toBe("brand");
    expect(brand?.props.title).toBe('"Masih Awam"');
    expect(brand?.props.subtitle).toBe('"Workspace"');
    const userMenu = all.find((w) => w.name.startsWith("UserProfile"));
    expect(userMenu?.props.shellRole).toBe("user-menu");
    expect(userMenu?.props.name).toBe('"Alex Doe"');
    expect(all.find((w) => w.name.startsWith("SidebarToggleBtn"))?.props.sidebarToggle).toBe("true");
    expect(all.find((w) => w.name.startsWith("ThemeToggleBtn"))?.props.themeToggle).toBe("true");
    for (const navName of ["NavOverview", "NavCustomers", "NavSettings"]) {
      const nav = all.find((w) => w.name.startsWith(navName));
      expect(nav?.type).toBe("button");
      expect(nav?.children).toEqual([]);
      expect(nav?.props.icon).toBeTruthy();
    }
    expect(all.find((w) => w.name.startsWith("NavOverview"))?.props.screenId).toBe(page.id);
    expect(addPatternAt(page, "app-shell", null, 0).widget?.name).toContain("DashboardPage");
  });
});
