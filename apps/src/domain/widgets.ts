import { expressionProblem, isExpressionTextKey } from "./expression";
import { createId, uniqueName } from "./ids";
import type { BlockElement, BlockStyle, ClientActionElement, ModelElement, Parameter, UiComponentElement, UiElement, Widget, WidgetType } from "./model";
import type { Project } from "./project";
import { buildShadcnChildren } from "./shadcn-templates";
import { applyStyleToClasses, styleFromClasses, type TailwindTheme } from "./tailwind-style";
import { effectiveStyle, mergeStyles } from "./ui-styles";

/** How a widget setting is chosen in Properties. */
export type WidgetFieldKind = "expression" | "variable" | "clientAction" | "screen" | "block" | "asset" | "choice" | "listEditor";

export type ListEditorSchema = "options" | "strings" | "accordion" | "tabs" | "chart";

export interface WidgetField {
  key: string;
  label: string;
  kind: WidgetFieldKind;
  /** Schema for `listEditor` fields. */
  listSchema?: ListEditorSchema;
  /** For a choice: what it offers. The first is what the widget does when it is left alone. */
  options?: readonly { id: string; label: string }[];
  placeholder?: string;
  /** Only means something while the look is set with the visual controls, so a widget in code mode hides it. */
  manualOnly?: boolean;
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
  /** The Tailwind classes a new one looks like. */
  classes: string;
  /** What a widget saved without classes looked like before there were any, so that it still does. */
  legacyClasses: (props: Readonly<Record<string, string>>) => string;
  /** The visual controls this widget can render. Logic widgets leave these to their visual children. */
  styleSupports: readonly (keyof BlockStyle)[];
}

const VISIBLE: WidgetField = { key: "visible", label: "Visible", kind: "expression", placeholder: "Always, unless an expression says no" };
/** How the three text styles looked before widgets had classes. */
const TEXT_LOOK: Record<string, string> = {
  body: "text-sm",
  heading: "text-lg font-semibold",
  muted: "text-sm text-muted-foreground",
};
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
    fields: [VISIBLE],
    defaults: { layout: "column" },
    classes: "flex flex-col gap-3",
    legacyClasses: (props) => `min-w-0 flex ${props.layout === "row" ? "flex-row flex-wrap items-start" : "flex-col"}`,
    styleSupports: ["padding", "margin", "gap", "width", "height", "minWidth", "minHeight", "maxWidth", "maxHeight", "overflow", "layout", "columns", "wrap", "alignItems", "justifyContent", "color", "background", "borderColor", "borderWidth", "borderStyle", "borderRadius"],
  },
  folder: {
    type: "folder",
    label: "Folder",
    group: "Structure",
    container: true,
    // Only for keeping the List View tidy: what is inside is drawn as if the folder were not there.
    fields: [],
    defaults: {},
    classes: "",
    legacyClasses: () => "",
    styleSupports: [],
  },
  form: {
    type: "form",
    label: "Form",
    group: "Structure",
    container: true,
    fields: [{ key: "onSubmit", label: "On Submit", kind: "clientAction" }, VISIBLE],
    defaults: {},
    classes: "grid gap-3 rounded-lg border border-gray-200 p-3",
    legacyClasses: () => "grid",
    styleSupports: ["padding", "margin", "gap", "width", "height", "minWidth", "minHeight", "maxWidth", "maxHeight", "overflow", "color", "background", "borderColor", "borderWidth", "borderStyle", "borderRadius"],
  },
  text: {
    type: "text",
    label: "Text",
    group: "Content",
    container: false,
    fields: [
      { key: "text", label: "Text", kind: "expression" },
      { key: "style", label: "Style", kind: "choice", options: TEXT_STYLES, manualOnly: true },
      VISIBLE,
    ],
    defaults: { text: '"Text"', style: "body" },
    classes: "text-base",
    legacyClasses: (props) => TEXT_LOOK[props.style] ?? TEXT_LOOK.body,
    styleSupports: ["padding", "margin", "width", "height", "minWidth", "minHeight", "maxWidth", "maxHeight", "overflow", "color", "fontFamily", "fontSize", "fontWeight", "lineHeight", "letterSpacing", "textAlign"],
  },
  expression: {
    type: "expression",
    label: "Expression",
    group: "Content",
    container: false,
    fields: [
      { key: "value", label: "Value", kind: "expression" },
      { key: "style", label: "Style", kind: "choice", options: TEXT_STYLES, manualOnly: true },
      VISIBLE,
    ],
    defaults: { style: "body" },
    classes: "text-base",
    legacyClasses: (props) => TEXT_LOOK[props.style] ?? TEXT_LOOK.body,
    styleSupports: ["padding", "margin", "width", "height", "minWidth", "minHeight", "maxWidth", "maxHeight", "overflow", "color", "fontFamily", "fontSize", "fontWeight", "lineHeight", "letterSpacing", "textAlign"],
  },
  image: {
    type: "image",
    label: "Image",
    group: "Content",
    container: false,
    fields: [
      { key: "asset", label: "Asset", kind: "asset" },
      { key: "src", label: "Source", kind: "expression", placeholder: '"https://…" or a variable' },
      { key: "alt", label: "Alt text", kind: "expression" },
      VISIBLE,
    ],
    defaults: {},
    classes: "max-w-full rounded-md",
    legacyClasses: () => "max-h-full max-w-full",
    styleSupports: ["padding", "margin", "width", "height", "minWidth", "minHeight", "maxWidth", "maxHeight", "overflow", "borderColor", "borderWidth", "borderStyle", "borderRadius", "objectFit", "aspectRatio"],
  },
  video: {
    type: "video",
    label: "Video",
    group: "Content",
    container: false,
    fields: [
      { key: "asset", label: "Asset", kind: "asset" },
      { key: "src", label: "Source", kind: "expression", placeholder: '"https://…" or a variable' },
      { key: "poster", label: "Poster URL", kind: "expression", placeholder: '"https://…/poster.webp"' },
      { key: "autoPlay", label: "Autoplay", kind: "choice", options: [{ id: "false", label: "No" }, { id: "true", label: "Yes" }] },
      { key: "muted", label: "Muted", kind: "choice", options: [{ id: "true", label: "Yes" }, { id: "false", label: "No" }] },
      { key: "loop", label: "Loop", kind: "choice", options: [{ id: "true", label: "Yes" }, { id: "false", label: "No" }] },
      { key: "controls", label: "Controls", kind: "choice", options: [{ id: "false", label: "No" }, { id: "true", label: "Yes" }] },
      { key: "ariaLabel", label: "Aria label", kind: "expression" },
      VISIBLE,
    ],
    defaults: { autoPlay: "true", muted: "true", loop: "true", controls: "false" },
    classes: "w-full h-full object-cover",
    legacyClasses: () => "w-full h-full object-cover",
    styleSupports: ["padding", "margin", "width", "height", "minWidth", "minHeight", "maxWidth", "maxHeight", "overflow", "borderColor", "borderWidth", "borderStyle", "borderRadius", "objectFit", "aspectRatio"],
  },
  icon: {
    type: "icon",
    label: "Icon",
    group: "Content",
    container: false,
    fields: [
      { key: "name", label: "Icon name", kind: "expression", placeholder: 'e.g. "play", "check", "plus"' },
      VISIBLE,
    ],
    defaults: { name: '"circle"' },
    classes: "size-4 shrink-0",
    legacyClasses: () => "size-4 shrink-0",
    styleSupports: ["padding", "margin", "width", "maxWidth", "maxHeight", "color"],
  },
  svg: {
    type: "svg",
    label: "Svg",
    group: "Content",
    container: false,
    fields: [
      { key: "markup", label: "SVG markup", kind: "expression", placeholder: '<svg viewBox="0 0 24 24">...</svg>' },
      { key: "ariaLabel", label: "Accessible label", kind: "expression", placeholder: '"Brand mark"' },
      VISIBLE,
    ],
    defaults: {
      markup: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" class="size-full"><circle cx="12" cy="12" r="9"/></svg>',
    },
    classes: "inline-flex size-6 shrink-0 text-foreground",
    legacyClasses: () => "inline-flex size-6 shrink-0 text-foreground",
    styleSupports: ["padding", "margin", "width", "height", "minWidth", "minHeight", "maxWidth", "maxHeight", "color"],
  },
  dialog: {
    type: "dialog",
    label: "Dialog",
    group: "Structure",
    container: true,
    fields: [
      { key: "open", label: "Open", kind: "expression", placeholder: "Boolean expression (e.g. ShowModal)" },
      { key: "title", label: "Title", kind: "expression" },
      { key: "domId", label: "Modal ID", kind: "expression", placeholder: 'e.g. "new-item-modal"' },
      { key: "onClose", label: "On Close", kind: "clientAction" },
      VISIBLE,
    ],
    defaults: { open: "False", title: "" },
    classes: "relative w-full max-w-lg rounded-xl border border-border bg-background p-6 text-foreground shadow-xl",
    legacyClasses: () => "relative w-full max-w-lg rounded-xl border border-border bg-background p-6 shadow-xl",
    styleSupports: ["padding", "margin", "gap", "width", "height", "minWidth", "minHeight", "maxWidth", "maxHeight", "overflow", "color", "background", "borderColor", "borderWidth", "borderStyle", "borderRadius"],
  },
  button: {
    type: "button",
    label: "Button",
    group: "Input",
    container: false,
    fields: [
      { key: "label", label: "Label", kind: "expression" },
      { key: "icon", label: "Icon", kind: "expression", placeholder: 'e.g. "layout-dashboard"' },
      { key: "screenId", label: "Screen", kind: "screen" },
      { key: "href", label: "Section / URL", kind: "expression", placeholder: 'e.g. "#pricing" or https://...' },
      { key: "openDialogId", label: "Open Modal ID", kind: "expression", placeholder: 'e.g. "new-item-modal"' },
      { key: "variant", label: "Look", kind: "choice", options: [{ id: "primary", label: "Primary" }, { id: "outline", label: "Outline" }], manualOnly: true },
      { key: "onClick", label: "On Click", kind: "clientAction" },
      { key: "enabled", label: "Enabled", kind: "expression", placeholder: "Always, unless an expression says no" },
      { key: "pressed", label: "Pressed", kind: "expression", placeholder: "Optional active toggle expression (aria-pressed)" },
      VISIBLE,
    ],
    defaults: { label: '"Button"', variant: "primary" },
    classes: "inline-flex items-center justify-center rounded-md bg-primary px-4 py-2 text-sm font-medium text-primary-foreground hover:bg-primary/90",
    legacyClasses: (props) => {
      const variantMap: Record<string, string> = {
        default: "bg-primary text-primary-foreground shadow-xs hover:bg-primary/90",
        primary: "bg-primary text-primary-foreground shadow-xs hover:bg-primary/90",
        destructive: "bg-destructive text-destructive-foreground shadow-xs hover:bg-destructive/90",
        outline: "border border-input bg-background text-foreground shadow-xs hover:bg-accent hover:text-accent-foreground",
        secondary: "bg-secondary text-secondary-foreground shadow-xs hover:bg-secondary/80",
        ghost: "text-foreground hover:bg-accent hover:text-accent-foreground",
        link: "text-primary underline-offset-4 hover:underline",
      };
      const sizeMap: Record<string, string> = {
        default: "h-9 px-4 py-2",
        sm: "h-8 rounded-md gap-1.5 px-3 text-xs",
        lg: "h-10 rounded-md px-6",
        icon: "size-9",
        "icon-sm": "size-8",
        "icon-lg": "size-10",
      };
      const v = variantMap[props.variant ?? "primary"] ?? variantMap.primary;
      const s = sizeMap[props.size ?? "default"] ?? sizeMap.default;
      return `inline-flex shrink-0 cursor-pointer items-center justify-center gap-2 rounded-md text-sm font-medium whitespace-nowrap transition-all outline-none focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50 disabled:pointer-events-none disabled:opacity-50 ${v} ${s}`;
    },
    styleSupports: ["padding", "margin", "width", "height", "minWidth", "minHeight", "maxWidth", "maxHeight", "overflow", "color", "background", "fontFamily", "fontSize", "fontWeight", "lineHeight", "letterSpacing", "textAlign", "borderColor", "borderWidth", "borderStyle", "borderRadius"],
  },
  link: {
    type: "link",
    label: "Link",
    group: "Input",
    container: false,
    fields: [
      { key: "label", label: "Label", kind: "expression" },
      { key: "screenId", label: "Screen", kind: "screen" },
      { key: "href", label: "Section / URL", kind: "expression", placeholder: 'e.g. "#features" or https://...' },
      { key: "openDialogId", label: "Open Modal ID", kind: "expression", placeholder: 'e.g. "forgot-password-modal"' },
      VISIBLE,
    ],
    defaults: { label: '"Link"' },
    classes: "text-sm font-medium hover:opacity-80 transition-opacity",
    legacyClasses: () => "text-sm font-medium",
    styleSupports: ["padding", "margin", "width", "height", "minWidth", "minHeight", "maxWidth", "maxHeight", "overflow", "color", "background", "fontFamily", "fontSize", "fontWeight", "lineHeight", "letterSpacing", "textAlign", "borderColor", "borderWidth", "borderStyle", "borderRadius"],
  },
  input: {
    type: "input",
    label: "Input",
    group: "Input",
    container: false,
    fields: [
      { key: "label", label: "Label", kind: "expression" },
      { key: "variable", label: "Variable", kind: "variable", placeholder: "Where what is typed goes" },
      {
        key: "inputType",
        label: "Type",
        kind: "choice",
        options: [{ id: "text", label: "Text" }, { id: "number", label: "Number" }, { id: "email", label: "Email" }, { id: "password", label: "Password" }],
      },
      { key: "placeholder", label: "Placeholder", kind: "expression" },
      { key: "required", label: "Required", kind: "choice", options: [{ id: "false", label: "No" }, { id: "true", label: "Yes" }] },
      VISIBLE,
    ],
    defaults: { label: '"Label"', inputType: "text", required: "false" },
    classes: "h-9 w-full rounded-md border border-gray-300 bg-white px-3 text-sm text-gray-900 placeholder:text-gray-400",
    legacyClasses: () => "h-8 w-full rounded-md border border-input bg-transparent px-3 text-sm",
    styleSupports: ["padding", "margin", "width", "height", "minWidth", "minHeight", "maxWidth", "maxHeight", "overflow", "color", "background", "fontFamily", "fontSize", "fontWeight", "lineHeight", "letterSpacing", "textAlign", "borderColor", "borderWidth", "borderStyle", "borderRadius"],
  },
  list: {
    type: "list",
    label: "List",
    group: "Logic",
    container: true,
    // What is inside is drawn once for each item, and can read it as Current and its place as Index.
    fields: [{ key: "source", label: "Source", kind: "expression", placeholder: "A list variable" }, { key: "emptyText", label: "When empty", kind: "expression" }, VISIBLE],
    defaults: { emptyText: '"Nothing to show."' },
    classes: "grid gap-2",
    legacyClasses: () => "grid",
    styleSupports: ["margin", "width", "height", "minWidth", "minHeight", "maxWidth", "maxHeight", "overflow"],
  },
  if: {
    type: "if",
    label: "If",
    group: "Logic",
    container: true,
    fields: [{ key: "condition", label: "Condition", kind: "expression" }],
    defaults: {},
    classes: "",
    legacyClasses: () => "",
    styleSupports: ["margin", "width", "height", "minWidth", "minHeight", "maxWidth", "maxHeight", "overflow"],
  },
  blockInstance: {
    type: "blockInstance",
    label: "Block",
    group: "Reuse",
    container: false,
    // The block's inputs ("in:<id>") and what runs for its events ("on:<id>") are added once a block is chosen.
    fields: [{ key: "blockId", label: "Block", kind: "block" }, VISIBLE],
    defaults: {},
    classes: "",
    legacyClasses: () => "",
    styleSupports: ["padding", "margin", "width", "maxWidth", "background", "borderColor", "borderWidth", "borderStyle", "borderRadius"],
  },
};

export const WIDGET_GROUPS: readonly WidgetGroup[] = ["Structure", "Content", "Input", "Logic", "Reuse"];

export const widgetsIn = (group: WidgetGroup): WidgetDef[] => Object.values(WIDGET_DEFS).filter((def) => def.group === group);

/** The widgets a UI Component can be a version of: all of them but a use of a Block, which has its own place in the toolbox. */
export const COMPONENT_BASES: readonly WidgetType[] = WIDGET_GROUPS.flatMap((group) => widgetsIn(group).map((def) => def.type)).filter((type) => type !== "blockInstance");

// ---- The tree

/** Every widget under these, depth first, with where it sits. */
export function walkWidgets(widgets: readonly Widget[], parent: Widget | null = null, depth = 0): { widget: Widget; parent: Widget | null; depth: number }[] {
  if (!Array.isArray(widgets)) return [];
  return widgets.flatMap((widget) => [{ widget, parent, depth }, ...walkWidgets(widget.children ?? [], widget, depth + 1)]);
}

export const findWidget = (widgets: readonly Widget[], id: string): Widget | undefined => walkWidgets(widgets).find((entry) => entry.widget.id === id)?.widget;

/** The widgets from the top down to this one, so what it can read from the lists it is in can be worked out. */
export function widgetPath(widgets: readonly Widget[], id: string): Widget[] {
  if (!Array.isArray(widgets)) return [];
  for (const widget of widgets) {
    if (widget.id === id) return [widget];
    const below = widgetPath(widget.children ?? [], id);
    if (below.length > 0) return [widget, ...below];
  }
  return [];
}

function mapWidgets(widgets: readonly Widget[], change: (widget: Widget) => Widget | null): Widget[] {
  if (!Array.isArray(widgets)) return [];
  return widgets.flatMap((widget) => {
    const next = change({ ...widget, children: mapWidgets(widget.children ?? [], change) });
    return next ? [next] : [];
  });
}

export function createWidget(type: WidgetType, existing: readonly Widget[]): Widget {
  const names = walkWidgets(existing).map((entry) => entry.widget.name);
  const def = WIDGET_DEFS[type];
  // A new widget looks as Tailwind says it does. Only one with nothing to style has no look to set.
  const look: Pick<Widget, "classes"> = def.styleSupports.length > 0 ? { classes: def.classes } : {};
  return { id: createId(), type, name: uniqueName(def.label.replace(/\s+/g, ""), names), props: { ...def.defaults }, children: [], ...look };
}

/**
 * What a widget looks like, in Tailwind classes. One saved before widgets had classes gets them from what it was
 * drawn with: the look of its type, the project's defaults for the type, and its own style, in that order.
 */
export function classesOf(widget: Widget, project: Project, theme: TailwindTheme): string {
  if (widget.classes !== undefined) return widget.classes;
  // A use of a component looks as the component does, until it is given a look of its own.
  if (widget.componentId) return componentOf(widget, project.elements)?.classes ?? WIDGET_DEFS[widget.type].classes;
  const base = WIDGET_DEFS[widget.type].legacyClasses(widget.props);
  const legacy = effectiveStyle(project, widget.type, undefined, widget.style);
  // A layout that was only said as "grid" or a direction is the layout the classes use.
  const layout = legacy.layout ?? (legacy.display?.desktop === "grid" ? { desktop: "grid" } : legacy.flexDirection ? Object.fromEntries(Object.entries(legacy.flexDirection).map(([viewport, direction]) => [viewport, direction === "column" ? "stack" : "row"])) : undefined);
  const rest: BlockStyle = { ...legacy };
  delete rest.display;
  delete rest.flexDirection;
  return applyStyleToClasses(base, mergeStyles(styleFromClasses(base, theme), { ...rest, ...(layout ? { layout } : {}) }), theme);
}

// ---- UI Components

/** The UI Component a widget is a use of, or nothing when it is not one, or when the component is gone. */
export const componentOf = (widget: Widget, elements: readonly ModelElement[]): UiComponentElement | undefined =>
  widget.componentId ? elements.find((element): element is UiComponentElement => element.kind === "uiComponent" && element.id === widget.componentId) : undefined;

/** A widget's settings: what its component starts with, and over that what it set itself. */
export function propsOf(widget: Widget, elements: readonly ModelElement[]): Record<string, string> {
  const component = componentOf(widget, elements);
  return component ? { ...component.props, ...widget.props } : widget.props;
}

/** The settings of a widget that a UI Component can start with: the plain ones, not an expression or an action. */
export const componentFields = (type: WidgetType): WidgetField[] => (WIDGET_DEFS[type] ?? WIDGET_DEFS.container).fields.filter((field) => (isExpressionTextKey(field.key, type) || field.kind === "choice") && !field.manualOnly);

/** A new use of a component, at an exact place. It sets nothing itself, so it is the component until it is changed. */
export function addComponentAt<T extends UiElement>(owner: T, component: UiComponentElement, parentId: string | null, index: number): { owner: T; widget: Widget } {
  const names = walkWidgets(owner.widgets).map((entry) => entry.widget.name);
  const name = uniqueName(component.name, names);
  const children = component.shadcn && WIDGET_DEFS[component.widget].container ? buildShadcnChildren(component.shadcn, [...names, name]) : [];
  const widget: Widget = { id: createId(), type: component.widget, name, props: {}, children, componentId: component.id };
  return { owner: { ...owner, widgets: insertAt(owner.widgets, parentId, widget, index) }, widget };
}

/** Takes away what a use of a component set itself, so it is the component again. */
export function resetToComponent<T extends UiElement>(owner: T, id: string): T {
  return { ...owner, widgets: mapWidgets(owner.widgets, (entry) => (entry.id === id ? { ...entry, props: {}, classes: undefined } : entry)) };
}

/** Every Tailwind class the widgets of a project use, so the preview can have the CSS for them. */
export function codeClasses(project: Project, theme: TailwindTheme): string[] {
  const classes = new Set<string>();
  for (const element of project.elements) {
    if (element.kind === "uiComponent") for (const name of element.classes.split(/\s+/)) if (name) classes.add(name);
    if (element.kind !== "screen" && element.kind !== "block") continue;
    for (const { widget } of walkWidgets(element.widgets)) {
      for (const name of classesOf(widget, project, theme).split(/\s+/)) if (name) classes.add(name);
    }
  }
  return [...classes].sort();
}

/** Tailwind classes used by one Screen or Block (plus any Blocks it embeds transitively and UI Components). */
export function ownerCodeClasses(owner: UiElement, project: Project, theme: TailwindTheme): string[] {
  const classes = new Set<string>();
  const visited = new Set<string>();
  const stack: UiElement[] = [owner];
  while (stack.length > 0) {
    const current = stack.pop()!;
    if (visited.has(current.id)) continue;
    visited.add(current.id);
    for (const { widget } of walkWidgets(current.widgets)) {
      for (const name of classesOf(widget, project, theme).split(/\s+/)) if (name) classes.add(name);
      if (widget.type === "blockInstance" && widget.props.blockId) {
        const block = project.elements.find((e): e is BlockElement => e.kind === "block" && e.id === widget.props.blockId);
        if (block && !visited.has(block.id)) stack.push(block);
      }
    }
  }
  for (const element of project.elements) {
    if (element.kind === "uiComponent") for (const name of element.classes.split(/\s+/)) if (name) classes.add(name);
  }
  return [...classes].sort();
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

/** Copies a widget subtree with fresh ids and names, inserting it after its source. */
export function duplicateWidget<T extends UiElement>(owner: T, id: string): { owner: T; widget?: Widget } {
  const source = findWidget(owner.widgets, id);
  if (!source) return { owner };
  const names = walkWidgets(owner.widgets).map(({ widget }) => widget.name);
  const clone = (widget: Widget): Widget => {
    const name = uniqueName(widget.name, names);
    names.push(name);
    return { ...widget, id: createId(), name, children: (widget.children ?? []).map(clone) };
  };
  const widget = clone(source);
  return { owner: { ...owner, widgets: insertAfter(owner.widgets, id, widget) }, widget };
}

function insertAfter(widgets: readonly Widget[], id: string, widget: Widget): Widget[] {
  return widgets.flatMap((entry) => (entry.id === id ? [entry, widget] : [{ ...entry, children: insertAfter(entry.children, id, widget) }]));
}

export function removeWidget<T extends UiElement>(owner: T, id: string): T {
  return { ...owner, widgets: mapWidgets(owner.widgets, (entry) => (entry.id === id ? null : entry)) };
}

export function patchWidget<T extends UiElement>(
  owner: T,
  id: string,
  patch: { name?: string; props?: Record<string, string>; style?: BlockStyle; classes?: string },
): T {
  return {
    ...owner,
    widgets: mapWidgets(owner.widgets, (entry) =>
      entry.id === id
        ? {
            ...entry,
            name: patch.name ?? entry.name,
            props: patch.props ? { ...entry.props, ...patch.props } : entry.props,
            ...(patch.style ? { style: patch.style } : {}),
            ...(patch.classes !== undefined ? { classes: patch.classes } : {}),
          }
        : entry,
    ),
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

/** Inserts an already-constructed widget subtree at an exact sibling position. */
export function insertWidgetAt<T extends UiElement>(owner: T, widget: Widget, parentId: string | null, index: number): T {
  return { ...owner, widgets: insertAt(owner.widgets, parentId, widget, index) };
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
/** Stable widget binding key plus support for projects saved with the legacy name key. */
export const widgetActionInput = (parameter: Pick<Parameter, "id" | "name">, props: Record<string, string>): { key: string; value: string } => {
  const key = `in:${parameter.id}`;
  return { key, value: props[key] ?? props[`in:${parameter.name}`] ?? "" };
};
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
  { type: "dialog", key: "onClose", label: "On Close" },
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

  for (const { widget: used } of walkWidgets(owner.widgets)) {
    // A use of a component has the component's settings besides its own.
    const resolvedComponent = componentOf(used, elements);
    const shadcnSlug = resolvedComponent?.shadcn;
    const widget: Widget = { ...used, props: propsOf(used, elements) };
    if (used.componentId && !resolvedComponent) report(used, "component", "is a use of a UI Component that is gone.");
    const def = WIDGET_DEFS[widget.type] ?? WIDGET_DEFS.container;
    const validatedKeys = new Set<string>();
    for (const field of def.fields) {
      const value = String(widget.props[field.key] ?? "").trim();
      if (field.kind === "expression" && value) {
        validatedKeys.add(field.key);
        const bareUrl = (widget.type === "image" || widget.type === "video") && (field.key === "src" || field.key === "poster") && /^(https?:\/\/|data:|\/|assets\/)/i.test(value);
        const bareHref = field.key === "href" && /^(#|https?:\/\/|mailto:|tel:|\/)/i.test(value);
        const bareDialogId = (field.key === "openDialogId" || field.key === "closeDialogId") && /^[a-zA-Z0-9_-]+$/.test(value);
        const bad = bareUrl || bareHref || bareDialogId ? null : expressionProblem(value);
        if (bad) report(widget, field.key, `${field.label} does not read right. ${bad}`);
      }
    }
    for (const [key, raw] of Object.entries(widget.props)) {
      if (validatedKeys.has(key) || !isExpressionTextKey(key, widget.type)) continue;
      const value = String(raw ?? "").trim();
      if (!value) continue;
      const bad = expressionProblem(value);
      if (bad) report(widget, key, `${key} does not read right. ${bad}`);
    }
    for (const { type, key, label } of ACTION_FIELDS) {
      const id = widget.props[key];
      if (widget.type === type && id && !runnable.has(id)) report(widget, key, `${label} runs a Client Action that is gone.`);
    }
    if (widget.props.onChange && !runnable.has(widget.props.onChange)) {
      report(widget, "onChange", "On Change runs a Client Action that is gone.");
    }
    const need = (key: string, what: string) => {
      if (!String(widget.props[key] ?? "").trim()) report(widget, key, `needs ${what}.`);
    };
    switch (widget.type) {
      case "button":
        if ((widget.children?.length ?? 0) === 0 && !String(widget.props.icon ?? "").trim()) need("label", "a label");
        break;
      case "link":
        if ((widget.children?.length ?? 0) === 0) need("label", "a label");
        if (!widget.props.href?.trim().startsWith("#") && !widget.props.openDialogId?.trim() && !screens.has(widget.props.screenId ?? "")) report(widget, "screenId", "needs a screen to go to.");
        break;
      case "input":
        if (!shadcnSlug) need("variable", "a variable to put what is typed in");
        break;
      case "list":
        if (!shadcnSlug) need("source", "a list to show");
        break;
      case "if":
        need("condition", "a condition");
        break;
      case "expression":
        need("value", "a value");
        break;
      case "image":
      case "video": {
        const assetId = String(widget.props.asset ?? "").trim();
        const hasAsset = assetId !== "" && elements.some((e) => e.kind === "asset" && e.id === assetId);
        if (assetId !== "" && !hasAsset) {
          report(widget, "asset", "points to an Asset that is gone.");
        } else if (!hasAsset && !String(widget.props.src ?? "").trim() && shadcnSlug !== "avatar") {
          report(widget, "src", "needs an Asset or a source.");
        }
        break;
      }
      case "icon":
        need("name", "an icon name");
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
          const value = String(widget.props[instanceInput(input)] ?? "").trim();
          const bad = value ? expressionProblem(value) : null;
          if (bad) report(widget, instanceInput(input), `${input.name} does not read right. ${bad}`);
        }
        const validInputIds = new Set(block.inputs.map((i) => i.id));
        const validEventIds = new Set(block.events.map((e) => e.id));
        for (const [key, val] of Object.entries(widget.props)) {
          if (String(val ?? "").trim() === "") continue;
          if (key.startsWith("in:")) {
            const id = key.slice(3);
            if (!validInputIds.has(id)) {
              report(widget, key, `binds an obsolete input (${id}) that ${block.name} no longer has.`);
            }
          } else if (key.startsWith("on:")) {
            const id = key.slice(3);
            if (!validEventIds.has(id)) {
              report(widget, key, `handles an obsolete event (${id}) that ${block.name} no longer has.`);
            }
          }
        }
        break;
      }
      default:
        break;
    }
  }
  return problems;
}
