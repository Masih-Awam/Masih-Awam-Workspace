import { expressionProblem } from "./expression";
import { createId, uniqueName } from "./ids";
import type { BlockElement, ClientActionElement, ModelElement, Parameter, UiElement, Widget, WidgetType } from "./model";

/** How a widget setting is chosen in Properties. */
export type WidgetFieldKind = "text" | "expression" | "variable" | "clientAction" | "screen" | "block" | "choice";

export interface WidgetField {
  key: string;
  label: string;
  kind: WidgetFieldKind;
  /** For a choice: what it offers. The first is what the widget does when it is left alone. */
  options?: readonly { id: string; label: string }[];
  placeholder?: string;
}

export type WidgetGroup = "Structure" | "Content" | "Input" | "Logic" | "Reuse";

export interface WidgetDef {
  type: WidgetType;
  label: string;
  group: WidgetGroup;
  /** Whether other widgets can be put inside it. */
  container: boolean;
  fields: readonly WidgetField[];
  /** What a new one starts with. */
  defaults: Readonly<Record<string, string>>;
}

const VISIBLE: WidgetField = { key: "visible", label: "Visible", kind: "expression", placeholder: "Always, unless an expression says no" };
const TEXT_STYLES = [
  { id: "body", label: "Body" },
  { id: "heading", label: "Heading" },
  { id: "muted", label: "Muted" },
] as const;

/** Every kind of widget in one place: a new one is one new entry here, and the toolbox, Properties and checks follow. */
export const WIDGET_DEFS: Record<WidgetType, WidgetDef> = {
  container: {
    type: "container",
    label: "Container",
    group: "Structure",
    container: true,
    fields: [
      { key: "layout", label: "Layout", kind: "choice", options: [{ id: "column", label: "Column" }, { id: "row", label: "Row" }] },
      VISIBLE,
    ],
    defaults: { layout: "column" },
  },
  form: {
    type: "form",
    label: "Form",
    group: "Structure",
    container: true,
    fields: [{ key: "onSubmit", label: "On Submit", kind: "clientAction" }, VISIBLE],
    defaults: {},
  },
  text: {
    type: "text",
    label: "Text",
    group: "Content",
    container: false,
    fields: [
      { key: "text", label: "Text", kind: "text" },
      { key: "style", label: "Style", kind: "choice", options: TEXT_STYLES },
      VISIBLE,
    ],
    defaults: { text: "Text", style: "body" },
  },
  expression: {
    type: "expression",
    label: "Expression",
    group: "Content",
    container: false,
    fields: [
      { key: "value", label: "Value", kind: "expression" },
      { key: "style", label: "Style", kind: "choice", options: TEXT_STYLES },
      VISIBLE,
    ],
    defaults: { style: "body" },
  },
  image: {
    type: "image",
    label: "Image",
    group: "Content",
    container: false,
    fields: [
      { key: "src", label: "Source", kind: "expression", placeholder: '"https://…" or a variable' },
      { key: "alt", label: "Alt text", kind: "text" },
      VISIBLE,
    ],
    defaults: {},
  },
  button: {
    type: "button",
    label: "Button",
    group: "Input",
    container: false,
    fields: [
      { key: "label", label: "Label", kind: "text" },
      { key: "variant", label: "Look", kind: "choice", options: [{ id: "primary", label: "Primary" }, { id: "outline", label: "Outline" }] },
      { key: "onClick", label: "On Click", kind: "clientAction" },
      { key: "enabled", label: "Enabled", kind: "expression", placeholder: "Always, unless an expression says no" },
      VISIBLE,
    ],
    defaults: { label: "Button", variant: "primary" },
  },
  link: {
    type: "link",
    label: "Link",
    group: "Input",
    container: false,
    fields: [{ key: "label", label: "Label", kind: "text" }, { key: "screenId", label: "Screen", kind: "screen" }, VISIBLE],
    defaults: { label: "Link" },
  },
  input: {
    type: "input",
    label: "Input",
    group: "Input",
    container: false,
    fields: [
      { key: "label", label: "Label", kind: "text" },
      { key: "variable", label: "Variable", kind: "variable", placeholder: "Where what is typed goes" },
      {
        key: "inputType",
        label: "Type",
        kind: "choice",
        options: [{ id: "text", label: "Text" }, { id: "number", label: "Number" }, { id: "email", label: "Email" }, { id: "password", label: "Password" }],
      },
      { key: "placeholder", label: "Placeholder", kind: "text" },
      { key: "required", label: "Required", kind: "choice", options: [{ id: "false", label: "No" }, { id: "true", label: "Yes" }] },
      VISIBLE,
    ],
    defaults: { label: "Label", inputType: "text", required: "false" },
  },
  list: {
    type: "list",
    label: "List",
    group: "Logic",
    container: true,
    // What is inside is drawn once for each item, and can read it as Current and its place as Index.
    fields: [{ key: "source", label: "Source", kind: "expression", placeholder: "A list variable" }, { key: "emptyText", label: "When empty", kind: "text" }, VISIBLE],
    defaults: { emptyText: "Nothing to show." },
  },
  if: {
    type: "if",
    label: "If",
    group: "Logic",
    container: true,
    fields: [{ key: "condition", label: "Condition", kind: "expression" }],
    defaults: {},
  },
  blockInstance: {
    type: "blockInstance",
    label: "Block",
    group: "Reuse",
    container: false,
    // The block's inputs ("in:<id>") and what runs for its events ("on:<id>") are added once a block is chosen.
    fields: [{ key: "blockId", label: "Block", kind: "block" }, VISIBLE],
    defaults: {},
  },
};

export const WIDGET_GROUPS: readonly WidgetGroup[] = ["Structure", "Content", "Input", "Logic", "Reuse"];

export const widgetsIn = (group: WidgetGroup): WidgetDef[] => Object.values(WIDGET_DEFS).filter((def) => def.group === group);

// ---- The tree

/** Every widget under these, depth first, with where it sits. */
export function walkWidgets(widgets: readonly Widget[], parent: Widget | null = null, depth = 0): { widget: Widget; parent: Widget | null; depth: number }[] {
  return widgets.flatMap((widget) => [{ widget, parent, depth }, ...walkWidgets(widget.children, widget, depth + 1)]);
}

export const findWidget = (widgets: readonly Widget[], id: string): Widget | undefined => walkWidgets(widgets).find((entry) => entry.widget.id === id)?.widget;

/** The widgets from the top down to this one, so what it can read from the lists it is in can be worked out. */
export function widgetPath(widgets: readonly Widget[], id: string): Widget[] {
  for (const widget of widgets) {
    if (widget.id === id) return [widget];
    const below = widgetPath(widget.children, id);
    if (below.length > 0) return [widget, ...below];
  }
  return [];
}

function mapWidgets(widgets: readonly Widget[], change: (widget: Widget) => Widget | null): Widget[] {
  return widgets.flatMap((widget) => {
    const next = change({ ...widget, children: mapWidgets(widget.children, change) });
    return next ? [next] : [];
  });
}

export function createWidget(type: WidgetType, existing: readonly Widget[]): Widget {
  const names = walkWidgets(existing).map((entry) => entry.widget.name);
  return { id: createId(), type, name: uniqueName(WIDGET_DEFS[type].label.replace(/\s+/g, ""), names), props: { ...WIDGET_DEFS[type].defaults }, children: [] };
}

/**
 * Puts a new widget into a screen or block: inside the container given, at the end, or at the top level. One put
 * into something that holds nothing goes after it instead.
 */
export function addWidget<T extends UiElement>(owner: T, type: WidgetType, intoId: string | null = null): { owner: T; widget: Widget } {
  const widget = createWidget(type, owner.widgets);
  const target = intoId ? findWidget(owner.widgets, intoId) : undefined;
  if (!target) return { owner: { ...owner, widgets: [...owner.widgets, widget] }, widget };
  if (WIDGET_DEFS[target.type].container) {
    return { owner: { ...owner, widgets: mapWidgets(owner.widgets, (entry) => (entry.id === target.id ? { ...entry, children: [...entry.children, widget] } : entry)) }, widget };
  }
  return { owner: { ...owner, widgets: insertAfter(owner.widgets, target.id, widget) }, widget };
}

/** Inserts a new widget at an exact sibling position, or at the end of a container when `index` is omitted. */
export function addWidgetAt<T extends UiElement>(owner: T, type: WidgetType, parentId: string | null, index: number): { owner: T; widget: Widget } {
  const widget = createWidget(type, owner.widgets);
  const widgets = insertAt(owner.widgets, parentId, widget, index);
  return { owner: { ...owner, widgets }, widget };
}

function insertAfter(widgets: readonly Widget[], id: string, widget: Widget): Widget[] {
  return widgets.flatMap((entry) => (entry.id === id ? [entry, widget] : [{ ...entry, children: insertAfter(entry.children, id, widget) }]));
}

export function removeWidget<T extends UiElement>(owner: T, id: string): T {
  return { ...owner, widgets: mapWidgets(owner.widgets, (entry) => (entry.id === id ? null : entry)) };
}

export function patchWidget<T extends UiElement>(owner: T, id: string, patch: { name?: string; props?: Record<string, string> }): T {
  return {
    ...owner,
    widgets: mapWidgets(owner.widgets, (entry) => (entry.id === id ? { ...entry, name: patch.name ?? entry.name, props: patch.props ? { ...entry.props, ...patch.props } : entry.props } : entry)),
  };
}

/**
 * Moves a widget among its siblings, or into another container at a place. A widget cannot go inside itself, and
 * nothing goes into a widget that holds nothing.
 */
export function moveWidget<T extends UiElement>(owner: T, id: string, intoId: string | null, index: number): T {
  const moving = findWidget(owner.widgets, id);
  if (!moving) return owner;
  const into = intoId ? findWidget(owner.widgets, intoId) : undefined;
  if (intoId && (!into || !WIDGET_DEFS[into.type].container || findWidget(moving.children, intoId) || intoId === id)) return owner;
  const without = mapWidgets(owner.widgets, (entry) => (entry.id === id ? null : entry));
  return { ...owner, widgets: insertAt(without, intoId, moving, index) };
}

function insertAt(widgets: readonly Widget[], parentId: string | null, widget: Widget, index: number): Widget[] {
  const place = (list: readonly Widget[]) => {
    const at = Math.max(0, Math.min(index, list.length));
    return [...list.slice(0, at), widget, ...list.slice(at)];
  };
  if (!parentId) return place(widgets);
  const parent = findWidget(widgets, parentId);
  if (!parent || !WIDGET_DEFS[parent.type].container) return [...widgets];
  return mapWidgets(widgets, (entry) => (entry.id === parentId ? { ...entry, children: place(entry.children) } : entry));
}

/** Moves a widget one place up or down among its siblings. */
export function nudgeWidget<T extends UiElement>(owner: T, id: string, by: -1 | 1): T {
  const entry = walkWidgets(owner.widgets).find((candidate) => candidate.widget.id === id);
  if (!entry) return owner;
  const siblings = entry.parent ? entry.parent.children : owner.widgets;
  const index = siblings.findIndex((sibling) => sibling.id === id);
  if (index + by < 0 || index + by >= siblings.length) return owner;
  return moveWidget(owner, id, entry.parent?.id ?? null, index + by);
}

// ---- What a block instance needs

/** The inputs of a block an instance can be given a value for, and the events it can be given a handler for. */
export const instanceInput = (parameter: Pick<Parameter, "id">): string => `in:${parameter.id}`;
export const instanceHandler = (eventId: string): string => `on:${eventId}`;

/** The blocks each element puts in its widgets, so one that holds itself, directly or through others, can be refused. */
export function blockUses(elements: readonly ModelElement[]): Map<string, string[]> {
  const uses = new Map<string, string[]>();
  for (const element of elements) {
    if (element.kind !== "screen" && element.kind !== "block") continue;
    uses.set(element.id, walkWidgets(element.widgets).flatMap(({ widget }) => (widget.type === "blockInstance" && widget.props.blockId ? [widget.props.blockId] : [])));
  }
  return uses;
}

/** Whether `from` puts `target` in its widgets, however deep. */
export function blockReaches(uses: ReadonlyMap<string, readonly string[]>, from: string, target: string): boolean {
  const seen = new Set<string>();
  const stack = [from];
  while (stack.length > 0) {
    const id = stack.pop() as string;
    if (id === target) return true;
    if (seen.has(id)) continue;
    seen.add(id);
    stack.push(...(uses.get(id) ?? []));
  }
  return false;
}

// ---- What is wrong with the widgets of a screen or block

const ACTION_FIELDS: readonly { type: WidgetType; key: string; label: string }[] = [
  { type: "button", key: "onClick", label: "On Click" },
  { type: "form", key: "onSubmit", label: "On Submit" },
];

/**
 * The problems in the widgets of one screen or block: what a widget needs and does not have, an expression that does
 * not read right, an action or screen that is gone, and a block that holds itself or leaves a mandatory event unhandled.
 */
export function widgetProblems(owner: UiElement, elements: readonly ModelElement[]): { widgetId: string; key: string; message: string }[] {
  const problems: { widgetId: string; key: string; message: string }[] = [];
  const clientActions = elements.filter((element): element is ClientActionElement => element.kind === "clientAction");
  // What a widget may run: this element's own actions and the shared ones, never another screen's.
  const runnable = new Set(clientActions.filter((action) => !action.ownerId || action.ownerId === owner.id).map((action) => action.id));
  const blocks = elements.filter((element): element is BlockElement => element.kind === "block");
  const screens = new Set(elements.filter((element) => element.kind === "screen").map((element) => element.id));
  const uses = blockUses(elements);
  const report = (widget: Widget, key: string, message: string) => problems.push({ widgetId: widget.id, key, message: `${widget.name} in ${owner.name}: ${message}` });

  for (const { widget } of walkWidgets(owner.widgets)) {
    const def = WIDGET_DEFS[widget.type];
    for (const field of def.fields) {
      const value = (widget.props[field.key] ?? "").trim();
      if (field.kind === "expression" && value) {
        const bad = expressionProblem(value);
        if (bad) report(widget, field.key, `${field.label} does not read right. ${bad}`);
      }
    }
    for (const { type, key, label } of ACTION_FIELDS) {
      const id = widget.props[key];
      if (widget.type === type && id && !runnable.has(id)) report(widget, key, `${label} runs a Client Action that is gone.`);
    }
    const need = (key: string, what: string) => {
      if (!(widget.props[key] ?? "").trim()) report(widget, key, `needs ${what}.`);
    };
    switch (widget.type) {
      case "button":
        need("label", "a label");
        break;
      case "link":
        need("label", "a label");
        if (!screens.has(widget.props.screenId ?? "")) report(widget, "screenId", "needs a screen to go to.");
        break;
      case "input":
        need("variable", "a variable to put what is typed in");
        break;
      case "list":
        need("source", "a list to show");
        break;
      case "if":
        need("condition", "a condition");
        break;
      case "expression":
        need("value", "a value");
        break;
      case "image":
        need("src", "a source");
        break;
      case "blockInstance": {
        const block = blocks.find((entry) => entry.id === widget.props.blockId);
        if (!block) {
          report(widget, "blockId", "needs a block.");
          break;
        }
        if (block.id === owner.id || blockReaches(uses, block.id, owner.id)) {
          report(widget, "cycle", `would put ${owner.name} inside itself through ${block.name}.`);
        }
        for (const event of block.events) {
          const handler = widget.props[instanceHandler(event.id)];
          if (handler && !runnable.has(handler)) report(widget, instanceHandler(event.id), `the handler of ${event.name} is a Client Action that is gone.`);
          if (event.mandatory && !handler) report(widget, instanceHandler(event.id), `needs something to run when ${block.name} triggers ${event.name}.`);
        }
        for (const input of block.inputs) {
          const value = (widget.props[instanceInput(input)] ?? "").trim();
          const bad = value ? expressionProblem(value) : null;
          if (bad) report(widget, instanceInput(input), `${input.name} does not read right. ${bad}`);
        }
        break;
      }
      default:
        break;
    }
  }
  return problems;
}
