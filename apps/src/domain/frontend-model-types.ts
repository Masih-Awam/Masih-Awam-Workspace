import type { ProjectFolder } from "./folders";
import type { Project } from "./project";
import type {
  AssetElement,
  LifecycleEvent,
  ModelElement,
  Parameter,
  Widget,
  WidgetType } from "./model";

/**
 * The model an assistant writes for a Frontend project, in names instead of ids: structures, client variables (kept in
 * the browser until there is a backend), reusable blocks, client actions, and screens that use them. `compileFrontendModel`
 * turns it into the project's own elements, so what the assistant writes is checked by the same rules as what a person builds.
 */
export interface DesignTokensSpec {
  colors?: Record<string, string>;
  fonts?: Partial<{ sans: string; serif: string; mono: string }>;
  radius?: string;
  contentWidth?: string;
  wideWidth?: string;
}

export interface TestAssertionSpec {
  kind: "succeeded" | "outputField" | "bodyField" | "errorContains" | "nodeExecuted" | "nodeNotExecuted" | "maxDurationMs";
  target?: string;
  operator?: "eq" | "neq" | "contains" | "gt" | "gte" | "lt" | "lte" | "exists";
  expected?: string;
}

export interface TestCaseSpec {
  name: string;
  inputs?: Record<string, unknown>;
  stubs?: Record<string, { outputs?: Record<string, unknown>; error?: string }>;
  steps?: {
    action?: "goto" | "click" | "fill" | "expectVisible" | "expectText" | "expectUrl";
    kind?: "goto" | "click" | "fill" | "expectVisible" | "expectText" | "expectUrl";
    target?: string;
    value?: string;
  }[];
  assertions?: TestAssertionSpec[];
}

export interface TestSuiteSpec {
  name: string;
  layer?: "interface" | "logic";
  target: string;
  /** Optional screen or block owner name when targeting a scoped clientAction. */
  owner?: string;
  cases: TestCaseSpec[];
}

export interface ModelRemoveSpec {
  structures?: string[];
  variables?: string[];
  blocks?: string[];
  actions?: string[];
  screens?: string[];
  testSuites?: string[];
}

export interface ModelSpec {
  schemaVersion?: number;
  tokens?: DesignTokensSpec;
  fontStylesheets?: string[];
  css?: string;
  script?: string;
  remove?: ModelRemoveSpec;
  structures?: { name: string; folder?: string; fields: { name: string; type: string }[] }[];
  variables?: { name: string; type: string; kind?: "client" | "session"; value?: unknown }[];
  blocks?: BlockSpec[];
  actions?: ActionSpec[];
  screens?: ScreenSpec[];
  testSuites?: TestSuiteSpec[];
}

export interface FieldSpec {
  name: string;
  type: string;
}

export interface ActionSpec {
  name: string;
  /** The screen or block this action belongs to, by name. Empty for a shared one. */
  owner?: string;
  scope?: "shared" | "screen" | "block";
  folder?: string;
  inputs?: FieldSpec[];
  outputs?: FieldSpec[];
  locals?: FieldSpec[];
  steps: StepSpec[];
}

export type StepSpec =
  | { assign: { to: string; value: string }[] }
  | { if: string; then: StepSpec[]; else?: StepSpec[] }
  | { switch: string; cases: { value: string; steps: StepSpec[] }[]; default?: StepSpec[] }
  | { forEach: string; steps: StepSpec[] }
  | { navigate: string | { screen: string; inputs?: Record<string, string> } }
  | { feedback: string; kind?: "success" | "error" | "info" | "warning" }
  | { run: string | { action: string; inputs?: Record<string, string>; outputs?: Record<string, string> } }
  | { trigger: string | { event: string; args?: Record<string, string> } }
  | { callService: { service: string; operation: string; inputs?: Record<string, string>; outputs?: Record<string, string> } }
  | { raiseException: string | { message: string } }
  | { log: string | { message: string; severity?: "info" | "warn" | "error" } };

export interface WidgetSpec {
  type?: WidgetType | "block";
  /** Slug or name of an existing Toolbox `uiComponent` (e.g. `"button"`, `"card"`, `"table"`). */
  component?: string;
  /** ID of an existing Toolbox layout pattern from `LAYOUT_PATTERNS` (e.g. `"stat-cards"`, `"page-header"`). */
  pattern?: string;
  name?: string;
  classes?: string;
  /** Space-separated Tailwind classes merged onto the Toolbox component/pattern base classes. */
  addClasses?: string;
  /** Space-separated Tailwind classes removed from the Toolbox component/pattern base classes. */
  removeClasses?: string;
  props?: Record<string, string>;
  children?: WidgetSpec[];
  /** The client action a button runs, by name. */
  onClick?: string;
  /** For an input/select/checkbox: the action that runs on value change, by name. */
  onChange?: string;
  /** For a form: the action that runs on submit, by name. */
  onSubmit?: string;
  /** For a dialog: the action that runs on close, by name. */
  onClose?: string;
  /** For a link: the route of the screen it goes to. */
  to?: string;
  /** For a use of a block: its name, what it is given by input name, and what runs for each of its events by event name. */
  block?: string;
  in?: Record<string, string>;
  on?: Record<string, string>;
}

export interface BlockSpec {
  name: string;
  folder?: string;
  inputs?: FieldSpec[];
  locals?: FieldSpec[];
  events?: { name: string; mandatory?: boolean; params?: FieldSpec[] }[];
  widgets?: WidgetSpec[];
  /** Targeted edits or replacements on existing block widgets by `widgetId`. */
  patches?: WidgetPatchSpec[];
  handlers?: Partial<Record<LifecycleEvent, string>>;
  actions?: ActionSpec[];
}

export interface WidgetPatchSpec {
  /** Target widget id (`data-widget-id` from UI Forensic Annotations). */
  widgetId: string;
  /** Replace the widget's full class string. */
  classes?: string;
  /** Space-separated classes to add (deduplicated). */
  addClasses?: string;
  /** Space-separated classes to remove. */
  removeClasses?: string;
  /** Partial props to merge into the widget's existing props. */
  props?: Record<string, string>;
  /** Replace this entire widget node with a newly compiled widget (e.g. a reusable `block` or updated container). */
  replaceWith?: WidgetSpec;
}

export interface ScreenSpec {
  name: string;
  route?: string;
  folder?: string;
  /** The route of the linked UI/UX screen this one is: Workspace translates that prototype screen as it is, so it is not written out. */
  from?: string;
  /** Which Client Action each button of that prototype screen runs, by the button's words: [{"text":"Buat PO","action":"BuatPO"}]. */
  bind?: { text: string; action: string }[];
  /** Static text numbers/labels on the prototype screen to replace with reactive expressions: [{"text":"24","expr":"Length(Items)"}]. */
  values?: { text: string; expr: string }[];
  /** Sample rows on the prototype screen to convert into reactive List widgets. */
  lists?: { itemText: string; source: string; fields: { text: string; expr: string }[] }[];
  /** Dialogs on the prototype screen to bind to open expressions and close actions. */
  dialogs?: { title?: string; open: string; onClose?: string }[];
  inputs?: FieldSpec[];
  locals?: FieldSpec[];
  handlers?: Partial<Record<LifecycleEvent, string>>;
  widgets?: WidgetSpec[];
  /** Targeted edits or replacements on existing widgets by `widgetId` (`data-widget-id`). */
  patches?: WidgetPatchSpec[];
  actions?: ActionSpec[];
}

/** What compiling needs from outside the model: the widgets of the prototype screens a model points at, by their route. */
export interface CompileExtras {
  prototypeWidgets?: ReadonlyMap<string, readonly Widget[]>;
  prototypeAssets?: readonly AssetElement[];
  projects?: readonly Project[];
}

export const BASIC = new Set(["text", "integer", "longInteger", "decimal", "currency", "boolean", "date", "time", "dateTime", "email", "phoneNumber"]);
export const WIDGETS = new Set<string>(["container", "form", "text", "expression", "button", "link", "input", "image", "icon", "dialog", "list", "if", "block"]);

/** A name as the model may write it: `metric-card`, `MetricCard` and `Metric Card` are the same name. */
export const nameKey = (name: string | undefined): string => String(name ?? "").toLowerCase().replace(/[^a-z0-9]+/g, "");

export class Names<T extends { id: string; name: string }> {
  private readonly byName = new Map<string, T>();
  constructor(items: readonly T[] = []) {
    items.forEach((item) => this.byName.set(nameKey(item.name), item));
  }
  get(name: string | undefined): T | undefined {
    return name ? this.byName.get(nameKey(name)) : undefined;
  }
  put(item: T): T {
    this.byName.set(nameKey(item.name), item);
    return item;
  }
  all(): T[] {
    return [...this.byName.values()];
  }
}

export interface CompileResult {
  elements: ModelElement[];
  folders: ProjectFolder[];
  /** What could not be built, in plain words, for the assistant to correct. */
  problems: string[];
}

export const identifier = (name: string | undefined): string => String(name ?? "").replace(/[^A-Za-z0-9_]+/g, "") || "Item";
export const uniq = <T,>(items: readonly T[], key: (item: T) => string): T[] => [...new Map(items.map((i) => [key(i).toLowerCase(), i])).values()];

/** Builds the elements a model describes and puts them into a project's elements, replacing the ones of the same name. */
const LISTS = new Set(["structures", "variables", "blocks", "actions", "screens", "widgets", "patches", "children", "steps", "then", "else", "default", "assign", "fields", "inputs", "outputs", "locals", "params", "events"]);
const TYPED = new Set(["fields", "inputs", "outputs", "locals", "params"]);
const STEP_MAP_PARENTS = new Set(["run", "callService", "navigate", "trigger", "cases", "stubs"]);

/** A model written with a map where a list belongs (`"fields": {"name": "text"}`) or a list left out reads as the list it means. */
export function normalizeModel(value: unknown, key = "", parentKey = ""): unknown {
  // Mock rows, expressions, step argument maps, and test case inputs are key-value data, not model lists.
  if (key === "value" || key === "props" || key === "in" || key === "on" || key === "args" || ((key === "inputs" || key === "outputs") && STEP_MAP_PARENTS.has(parentKey))) return value;
  if (Array.isArray(value)) {
    return value.map((v) => {
      if (typeof v === "string") {
        if (key === "events") return { name: v };
        if (TYPED.has(key) && v.includes(":")) {
          const idx = v.indexOf(":");
          return { name: v.slice(0, idx).trim(), type: v.slice(idx + 1).trim() };
        }
      }
      return normalizeModel(v, "", key);
    });
  }
  if (value && typeof value === "object") {
    const object = value as Record<string, unknown>;
    if (LISTS.has(key)) {
      const entries = Object.entries(object);
      return entries.map(([name, v]) => (TYPED.has(key) && typeof v === "string" ? { name, type: v } : normalizeModel(v && typeof v === "object" ? { name, ...(v as object) } : v, "", key)));
    }
    return Object.fromEntries(Object.entries(object).map(([k, v]) => [k, normalizeModel(v, k, key || parentKey)]));
  }
  return LISTS.has(key) ? [] : value;
}

export function hoistTopLevelPatches(rawInput: ModelSpec): ModelSpec {
  const rawRecord = rawInput as unknown as Record<string, unknown>;
  const topPatches = rawRecord?.patches;
  if (!topPatches || typeof topPatches !== "object") return rawInput;

  const rest = { ...rawRecord };
  delete rest.patches;
  const screens: ScreenSpec[] = Array.isArray(rawInput.screens)
    ? rawInput.screens.map((s) => ({ ...s, ...(s.patches ? { patches: [...s.patches] } : {}) }))
    : [];

  const attach = (screenName: string | undefined, list: WidgetPatchSpec[]) => {
    if (!screenName || list.length === 0) return;
    const target = screens.find((s) => nameKey(s.name) === nameKey(screenName));
    if (target) target.patches = [...(target.patches ?? []), ...list];
    else screens.push({ name: screenName, patches: list });
  };

  if (Array.isArray(topPatches)) {
    const flat: WidgetPatchSpec[] = [];
    for (const item of topPatches) {
      if (!item || typeof item !== "object") continue;
      const obj = item as Record<string, unknown>;
      if (Array.isArray(obj.patches)) {
        attach(typeof obj.name === "string" ? obj.name : typeof obj.screen === "string" ? obj.screen : undefined, obj.patches as WidgetPatchSpec[]);
      } else if (typeof obj.widgetId === "string") {
        flat.push(item as WidgetPatchSpec);
      }
    }
    if (flat.length > 0 && screens.length === 1) attach(screens[0]!.name, flat);
  } else {
    const obj = topPatches as Record<string, unknown>;
    if (Array.isArray(obj.patches)) {
      const targetName =
        typeof obj.name === "string"
          ? obj.name
          : typeof obj.screen === "string"
            ? obj.screen
            : screens.length === 1
              ? screens[0]!.name
              : undefined;
      attach(targetName, obj.patches as WidgetPatchSpec[]);
    }
  }

  return { ...(rest as ModelSpec), screens };
}

/** Filters out elements explicitly listed in `remove` by kind and case-insensitive name. */
export function filterRemovedElements(elements: readonly ModelElement[], remove?: ModelRemoveSpec): ModelElement[] {
  if (!remove) return [...elements];
  const byKind: Record<string, Set<string>> = {
    structure: new Set((remove.structures ?? []).map(nameKey).filter(Boolean)),
    clientVariable: new Set((remove.variables ?? []).map(nameKey).filter(Boolean)),
    sessionVariable: new Set((remove.variables ?? []).map(nameKey).filter(Boolean)),
    block: new Set((remove.blocks ?? []).map(nameKey).filter(Boolean)),
    clientAction: new Set((remove.actions ?? []).map(nameKey).filter(Boolean)),
    screen: new Set((remove.screens ?? []).map(nameKey).filter(Boolean)),
    testSuite: new Set((remove.testSuites ?? []).map(nameKey).filter(Boolean)),
  };
  return elements.filter((el) => !byKind[el.kind]?.has(nameKey(el.name)));
}

/** Reuses existing parameter IDs by case-insensitive name so screen `blockInstance` bindings stay intact across block updates. */
export function preserveParamIds(next: Parameter[], prev: readonly Parameter[] | undefined): Parameter[] {
  if (!prev || prev.length === 0) return next;
  const prevByName = new Map(prev.map((p) => [nameKey(p.name), p]));
  return next.map((p) => {
    const existing = prevByName.get(nameKey(p.name));
    return existing ? { ...p, id: existing.id } : p;
  });
}

/** Reuses existing block event IDs by case-insensitive name so screen `on:<id>` handlers stay intact across block updates. */
export function preserveEventIds<T extends { id: string; name: string }>(next: T[], prev: readonly T[] | undefined): T[] {
  if (!prev || prev.length === 0) return next;
  const prevByName = new Map(prev.map((e) => [nameKey(e.name), e]));
  return next.map((e) => {
    const existing = prevByName.get(nameKey(e.name));
    return existing ? { ...e, id: existing.id } : e;
  });
}

/** Normalizes a variable starting value to JSON text without double-encoding pre-serialized JSON objects/arrays. */
export function serializeVariableValue(value: unknown): string {
  if (value === undefined) return "";
  if (typeof value === "string") {
    const trimmed = value.trim();
    if (trimmed.startsWith("{") || trimmed.startsWith("[")) {
      try {
        JSON.parse(trimmed);
        return trimmed;
      } catch {
        // Not valid JSON; fall through to JSON.stringify
      }
    }
  }
  return JSON.stringify(value);
}

