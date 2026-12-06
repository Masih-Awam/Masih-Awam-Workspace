import { buildElement } from "./factories";
import { addNode, connect, patchNode, type NodePatch } from "./flow";
import { autoLayoutFlow } from "./flow-layout";
import { MAX_FOLDER_DEPTH, type ProjectFolder } from "./folders";
import { createId } from "./ids";
import type {
  AssetElement,
  BlockElement,
  ClientActionElement,
  LifecycleEvent,
  ModelElement,
  NodeType,
  Parameter,
  ScreenElement,
  StructureElement,
  VariableElement,
  Widget,
  WidgetType,
} from "./model";
import type { Project } from "./project";
import { WIDGET_DEFS } from "./widgets";

/**
 * The model an assistant writes for a Frontend project, in names instead of ids: structures, client variables (kept in
 * the browser until there is a backend), reusable blocks, client actions, and screens that use them. `compileFrontendModel`
 * turns it into the project's own elements, so what the assistant writes is checked by the same rules as what a person builds.
 */
export interface ModelSpec {
  structures?: { name: string; folder?: string; fields: { name: string; type: string }[] }[];
  variables?: { name: string; type: string; value?: unknown }[];
  blocks?: BlockSpec[];
  actions?: ActionSpec[];
  screens?: ScreenSpec[];
}

interface FieldSpec {
  name: string;
  type: string;
}

export interface ActionSpec {
  name: string;
  /** The screen or block this action belongs to, by name. Empty for a shared one. */
  owner?: string;
  folder?: string;
  inputs?: FieldSpec[];
  locals?: FieldSpec[];
  steps: StepSpec[];
}

export type StepSpec =
  | { assign: { to: string; value: string }[] }
  | { if: string; then: StepSpec[]; else?: StepSpec[] }
  | { navigate: string }
  | { feedback: string; kind?: "success" | "error" | "info" | "warning" }
  | { run: string }
  | { trigger: string };

export interface WidgetSpec {
  type: WidgetType | "block";
  name?: string;
  classes?: string;
  props?: Record<string, string>;
  children?: WidgetSpec[];
  /** The client action a button runs, by name. */
  onClick?: string;
  /** For a form: the action that runs on submit, by name. */
  onSubmit?: string;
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
  events?: { name: string }[];
  widgets: WidgetSpec[];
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
}

const BASIC = new Set(["text", "integer", "longInteger", "decimal", "currency", "boolean", "date", "time", "dateTime", "email", "phoneNumber"]);
const WIDGETS = new Set<string>(["container", "form", "text", "expression", "button", "link", "input", "image", "icon", "dialog", "list", "if", "block"]);

/** A name as the model may write it: `metric-card`, `MetricCard` and `Metric Card` are the same name. */
const nameKey = (name: string | undefined): string => String(name ?? "").toLowerCase().replace(/[^a-z0-9]+/g, "");

class Names<T extends { id: string; name: string }> {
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

const identifier = (name: string | undefined): string => String(name ?? "").replace(/[^A-Za-z0-9_]+/g, "") || "Item";
const uniq = <T,>(items: readonly T[], key: (item: T) => string): T[] => [...new Map(items.map((i) => [key(i).toLowerCase(), i])).values()];

/** Builds the elements a model describes and puts them into a project's elements, replacing the ones of the same name. */
const LISTS = new Set(["structures", "variables", "blocks", "actions", "screens", "widgets", "patches", "children", "steps", "then", "else", "assign", "fields", "inputs", "locals", "events"]);
const TYPED = new Set(["fields", "inputs", "locals"]);

/** A model written with a map where a list belongs (`"fields": {"name": "text"}`) or a list left out reads as the list it means. */
export function normalizeModel(value: unknown, key = ""): unknown {
  // Mock rows and expressions are the author's own data: a field there called "events" is not a list of events.
  if (key === "value" || key === "props" || key === "in" || key === "on") return value;
  if (Array.isArray(value)) return value.map((v) => normalizeModel(v));
  if (value && typeof value === "object") {
    const object = value as Record<string, unknown>;
    if (LISTS.has(key)) {
      const entries = Object.entries(object);
      return entries.map(([name, v]) => (TYPED.has(key) && typeof v === "string" ? { name, type: v } : normalizeModel(v && typeof v === "object" ? { name, ...(v as object) } : v)));
    }
    return Object.fromEntries(Object.entries(object).map(([k, v]) => [k, normalizeModel(v, k)]));
  }
  return LISTS.has(key) ? [] : value;
}

function hoistTopLevelPatches(rawInput: ModelSpec): ModelSpec {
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

export function compileFrontendModel(rawInput: ModelSpec, project: Project, extras: CompileExtras = {}): CompileResult {
  const input = normalizeModel(hoistTopLevelPatches(rawInput)) as ModelSpec;
  const problems: string[] = [];
  // Batches add to each other: what a later one names again replaces the earlier, so nothing is defined twice.
  const lastByName = <T extends { name: string }>(items: readonly T[] | undefined, scope = (item: T) => item.name): T[] => [
    ...new Map((items ?? []).map((item) => [nameKey(scope(item)), item])).values(),
  ];
  const spec: ModelSpec = {
    structures: lastByName(input.structures),
    variables: lastByName(input.variables),
    blocks: lastByName(input.blocks),
    actions: lastByName(input.actions, (a) => `${a.owner ?? ""}::${a.name}`),
    screens: lastByName(input.screens),
  };
  // Repeated batches may have left a name defined twice in the project: the later one is the one kept.
  const keyOf = (e: ModelElement) => `${e.kind}:${nameKey(e.name)}:${(e as { ownerId?: string }).ownerId ?? ""}`;
  const unique = new Map<string, ModelElement>();
  for (const e of project.elements) {
    if (["structure", "clientVariable", "block", "screen", "clientAction"].includes(e.kind)) unique.set(keyOf(e), e);
  }
  const pool = project.elements.filter((e) => !["structure", "clientVariable", "block", "screen", "clientAction"].includes(e.kind) || unique.get(keyOf(e)) === e);
  const structures = new Names<StructureElement>(pool.filter((e): e is StructureElement => e.kind === "structure"));
  const variables = new Names<VariableElement>(pool.filter((e): e is VariableElement => e.kind === "clientVariable"));
  const screens = new Names<ScreenElement>(pool.filter((e): e is ScreenElement => e.kind === "screen"));
  const blocks = new Names<BlockElement>(pool.filter((e): e is BlockElement => e.kind === "block"));
  const actions = new Names<ClientActionElement>(pool.filter((e): e is ClientActionElement => e.kind === "clientAction" && !e.ownerId));

  const folders: ProjectFolder[] = [...(project.folders ?? [])];
  const resolveFolder = (scope: string, rawPath: string | undefined): string | undefined => {
    const segments = String(rawPath ?? "")
      .split("/")
      .map((seg) => seg.trim())
      .filter(Boolean)
      .slice(0, MAX_FOLDER_DEPTH);
    if (segments.length === 0) return undefined;
    let parentId: string | undefined;
    for (const seg of segments) {
      let folder = folders.find(
        (f) => f.scope === scope && (f.parentId ?? undefined) === parentId && f.name.toLowerCase() === seg.toLowerCase(),
      );
      if (!folder) {
        folder = { id: createId(), name: seg, scope, ...(parentId ? { parentId } : {}) };
        folders.push(folder);
      }
      parentId = folder.id;
    }
    return parentId;
  };
  const made: ModelElement[] = [];
  const keep = <T extends ModelElement>(existing: T | undefined, build: () => T): T => {
    const element = existing ?? build();
    if (!made.includes(element)) made.push(element);
    return element;
  };

  const typeOf = (type: string, where: string): Pick<Parameter, "dataType" | "item" | "refStructureId"> | null => {
    const t = type.trim();
    const list = /^list:(.+)$/i.exec(t);
    if (list) {
      const item = typeOf(list[1]!, where);
      return item ? { dataType: "list", item } : null;
    }
    if (BASIC.has(t)) return { dataType: t as Parameter["dataType"] };
    const found = structures.get(t);
    if (found) return { dataType: "structure", refStructureId: found.id };
    problems.push(`${where}: type "${type}" is not a basic type or a structure you defined.`);
    return null;
  };
  const param = (field: FieldSpec, where: string): Parameter | null => {
    const type = typeOf(field.type, where);
    return type ? { id: createId(), name: identifier(field.name), ...type } : null;
  };
  const params = (fields: FieldSpec[] | undefined, where: string): Parameter[] =>
    uniq(fields ?? [], (f) => identifier(f.name)).flatMap((f) => {
      const p = param(f, `${where}.${f.name}`);
      return p ? [p] : [];
    });

  // Structures first, since everything else is typed with them. A structure may use one defined before it.
  for (const s of spec.structures ?? []) {
    const before = structures.get(s.name);
    const folderId = resolveFolder("logic-structures", s.folder) ?? before?.folderId;
    const element = structures.put({
      ...(buildElement("structure", identifier(s.name)) as StructureElement),
      ...(before ? { id: before.id } : {}),
      ...(folderId ? { folderId } : {}),
    });
    const attrs: Parameter[] = [];
    for (const f of s.fields) {
      const a = param(f, `structure ${s.name}.${f.name}`);
      if (a) attrs.push(a);
    }
    keep(undefined, () => Object.assign(element, { attributes: attrs }));
  }

  for (const v of spec.variables ?? []) {
    const type = typeOf(v.type, `variable ${v.name}`);
    if (!type) continue;
    const before = variables.get(v.name);
    const element = variables.put({
      ...(buildElement("clientVariable", identifier(v.name)) as VariableElement),
      ...(before ? { id: before.id, folderId: before.folderId } : {}),
      ...type,
      value: v.value === undefined ? "" : JSON.stringify(v.value),
    });
    keep(undefined, () => element);
  }

  // Elements that can own actions and be pointed at are created before anything refers to them.
  const patchOnlyScreens = new Set<string>();
  for (const s of spec.screens ?? []) {
    if (s.from && !extras.prototypeWidgets?.has(s.from.toLowerCase())) problems.push(`screen ${s.name}: the prototype has no screen at "${s.from}".`);
    const existing = screens.get(s.name);
    const folderId = resolveFolder("screens", s.folder) ?? existing?.folderId;
    const screen = existing ?? (buildElement("screen", identifier(s.name)) as ScreenElement);
    const route = s.route ? (s.route.startsWith("/") ? s.route : `/${s.route}`) : (existing?.route ?? "/");
    if (!s.from && (!s.widgets || s.widgets.length === 0) && Boolean(existing?.widgets.length)) {
      patchOnlyScreens.add(screen.id);
    }
    screens.put(Object.assign(screen, { route, ...(folderId ? { folderId } : {}) }));
  }
  for (const b of spec.blocks ?? []) {
    const existing = blocks.get(b.name);
    const folderId = resolveFolder("blocks", b.folder) ?? existing?.folderId;
    const block = existing ?? (buildElement("block", identifier(b.name)) as BlockElement);
    blocks.put(Object.assign(block, folderId ? { folderId } : {}));
  }
  // Blocks' inputs and events are known before any action triggers one or any screen uses one.
  const blockInputs = new Map<string, Parameter[]>();
  const blockEvents = new Map<string, { id: string; name: string; mandatory: boolean; params: Parameter[] }[]>();
  for (const b of spec.blocks ?? []) {
    const block = blocks.get(b.name)!;
    blockInputs.set(block.id, params(b.inputs, `block ${b.name}`));
    blockEvents.set(block.id, uniq(b.events ?? [], (e) => identifier(e.name)).map((e) => ({ id: createId(), name: identifier(e.name), mandatory: false, params: [] })));
  }
  // What a screen or block holds is known before the actions that assign to it are built.
  const heldInputs = new Map<string, Parameter[]>();
  const heldLocals = new Map<string, Parameter[]>();
  for (const b of spec.blocks ?? []) {
    const id = blocks.get(b.name)!.id;
    heldInputs.set(id, blockInputs.get(id) ?? []);
    heldLocals.set(id, params(b.locals, `block ${b.name}`));
  }
  for (const sc of spec.screens ?? []) {
    const screen = screens.get(sc.name)!;
    const patchOnly = patchOnlyScreens.has(screen.id);
    heldInputs.set(screen.id, patchOnly && sc.inputs === undefined ? screen.inputs : params(sc.inputs, `screen ${sc.name}`));
    heldLocals.set(screen.id, patchOnly && sc.locals === undefined ? screen.locals : params(sc.locals, `screen ${sc.name}`));
  }

  const owners = (name: string | undefined): ScreenElement | BlockElement | undefined => (name ? (screens.get(name) ?? blocks.get(name)) : undefined);
  const screenByRoute = (route: string): ScreenElement | undefined => {
    const wanted = (route.startsWith("/") ? route : `/${route}`).toLowerCase();
    return (spec.screens ?? []).map((s) => screens.get(s.name)!).find((s) => s.route.toLowerCase() === wanted) ?? pool.find((e): e is ScreenElement => e.kind === "screen" && e.route.toLowerCase() === wanted);
  };

  // Every action's id is known before any step refers to another action or any widget runs one.
  const allActions = [
    ...(spec.actions ?? []),
    ...(spec.screens ?? []).flatMap((s) => (s.actions ?? []).map((a) => ({ ...a, owner: s.name }))),
    ...(spec.blocks ?? []).flatMap((b) => (b.actions ?? []).map((a) => ({ ...a, owner: b.name }))),
  ];
  const built = new Map<string, { spec: ActionSpec; element: ClientActionElement }>();
  const actionKey = (name: string, owner?: string) => `${nameKey(owner ?? "")}::${nameKey(name)}`;
  for (const a of uniq(allActions, (x) => actionKey(x.name, x.owner))) {
    const owner = owners(a.owner);
    if (a.owner && !owner) problems.push(`action ${a.name}: owner "${a.owner}" is not a screen or block you defined.`);
    // An action that already exists keeps its id, so the widgets and screens that run it still find it.
    const before = pool.find((e): e is ClientActionElement => e.kind === "clientAction" && nameKey(e.name) === nameKey(a.name) && (e.ownerId ?? "") === (owner?.id ?? ""));
    const folderId = !owner ? (resolveFolder("client-actions", a.folder) ?? before?.folderId) : before?.folderId;
    const base = {
      ...(buildElement("clientAction", identifier(a.name)) as ClientActionElement),
      ...(before ? { id: before.id } : {}),
      ...(folderId ? { folderId } : {}),
    };
    built.set(actionKey(a.name, owner ? a.owner : undefined), { spec: a, element: owner ? { ...base, ownerId: owner.id } : base });
  }
  const findAction = (name: string, ownerName?: string): ClientActionElement | undefined =>
    built.get(actionKey(name, ownerName))?.element ?? built.get(actionKey(name))?.element ?? actions.get(name);

  const variableByName = (name: string, locals: Parameter[], inputs: Parameter[]): Parameter | VariableElement | undefined =>
    [...locals, ...inputs].find((p) => p.name.toLowerCase() === name.toLowerCase()) ?? variables.get(name);

  for (const { spec: a, element: base } of built.values()) {
    const where = `action ${a.name}`;
    const own = owners(a.owner);
    const inputs = params(a.inputs, where);
    const locals = params(a.locals, where);
    const ownerParams = own ? [...(heldInputs.get(own.id) ?? []), ...(heldLocals.get(own.id) ?? [])] : [];
    const compileLeaf = (step: StepSpec, index: number): { type: NodeType; patch: NodePatch }[] => {
      const at = `${where} step ${index + 1}`;
      if ("assign" in step) {
        const assignments = step.assign.flatMap((as) => {
          const value = as.value === undefined || as.value === null ? "" : typeof as.value === "string" ? as.value : JSON.stringify(as.value);
          if (value.trim() === "") {
            problems.push(`${at}: assign "${as.to}" has no value; write the expression it is set to (for a text, in double quotes).`);
            return [];
          }
          const [head, ...rest] = String(as.to ?? "").split(".");
          const target = variableByName(head ?? "", [...locals, ...ownerParams], inputs);
          if (!target) {
            problems.push(`${at}: assign target "${as.to}" is not a variable, local or input.`);
            return [];
          }
          return [{ id: createId(), variableId: target.id, ...(rest.length ? { field: rest.join(".") } : {}), value }];
        });
        return assignments.length ? [{ type: "assign" as const, patch: { assignments } }] : [];
      }
      if ("navigate" in step) {
        const target = screenByRoute(step.navigate);
        if (!target) {
          problems.push(`${at}: navigate "${step.navigate}" is not the route of a screen.`);
          return [];
        }
        return [{ type: "navigate" as const, patch: { props: { screenId: target.id } } }];
      }
      if ("feedback" in step) return [{ type: "feedbackMessage" as const, patch: { props: { message: step.feedback, messageType: step.kind ?? "success" } } }];
      if ("run" in step) {
        const target = findAction(step.run, a.owner);
        if (!target) {
          problems.push(`${at}: run "${step.run}" is not an action you defined.`);
          return [];
        }
        return [{ type: "runClientAction" as const, patch: { props: { actionId: target.id } } }];
      }
      if ("trigger" in step) {
        const event = own && "events" in own ? blockEvents.get(own.id)?.find((e) => e.name.toLowerCase() === step.trigger.toLowerCase()) : undefined;
        if (!event) {
          problems.push(`${at}: trigger "${step.trigger}" is not an event of the block ${a.owner ?? "(none)"}.`);
          return [];
        }
        return [{ type: "triggerEvent" as const, patch: { props: { eventId: event.id } } }];
      }
      return [];
    };

    let actionFlow: ClientActionElement = { ...base, inputs, locals, edges: [] };
    const startNode = actionFlow.nodes.find((n) => n.type === "start")!;
    const endNode = actionFlow.nodes.find((n) => n.type === "end");
    let stepDepth = 0;

    type Tail = { id: string; port: string };
    const connectTails = (tails: Tail[], targetId: string) => {
      for (const tail of tails) actionFlow = connect(actionFlow, tail.id, tail.port, targetId);
    };

    const appendSteps = (stepList: readonly StepSpec[], incoming: Tail[], xOffset: number): Tail[] => {
      let tails = incoming;
      stepList.forEach((step, index) => {
        if ("if" in step) {
          if (!String(step.if ?? "").trim()) {
            problems.push(`${where} step ${index + 1}: if step has no condition.`);
            return;
          }
          const y = 130 + stepDepth++ * 110;
          actionFlow = addNode(actionFlow, "if", xOffset, y);
          const ifId = actionFlow.nodes[actionFlow.nodes.length - 1]!.id;
          actionFlow = patchNode(actionFlow, ifId, { props: { condition: step.if } });
          connectTails(tails, ifId);
          const thenTails = appendSteps(step.then ?? [], [{ id: ifId, port: "true" }], xOffset - 160);
          const elseTails = step.else?.length ? appendSteps(step.else, [{ id: ifId, port: "false" }], xOffset + 160) : [{ id: ifId, port: "false" }];
          tails = [...thenTails, ...elseTails];
          return;
        }
        for (const leaf of compileLeaf(step, index)) {
          const y = 130 + stepDepth++ * 110;
          actionFlow = addNode(actionFlow, leaf.type, xOffset, y);
          const id = actionFlow.nodes[actionFlow.nodes.length - 1]!.id;
          actionFlow = patchNode(actionFlow, id, leaf.patch);
          connectTails(tails, id);
          tails = [{ id, port: "out" }];
        }
      });
      return tails;
    };

    const finalTails = appendSteps(a.steps, [{ id: startNode.id, port: "out" }], 200);
    if (endNode) {
      connectTails(finalTails, endNode.id);
      actionFlow = { ...actionFlow, nodes: actionFlow.nodes.map((n) => (n.id === endNode.id ? { ...n, y: 130 + stepDepth * 110 } : n)) };
    }
    actionFlow = autoLayoutFlow(actionFlow);
    built.set(actionKey(a.name, own ? a.owner : undefined), { spec: a, element: actionFlow });
  }
  const builtAction = (name: string, owner?: string) => built.get(actionKey(name, owner))?.element;

  const widgetOf = (w: WidgetSpec, ownerName: string, scope: { actions: (n: string) => ClientActionElement | undefined }): Widget[] => {
    if (!WIDGETS.has(w.type)) {
      problems.push(`${ownerName}: widget type "${w.type}" is not one of ${[...WIDGETS].join(", ")}.`);
      return [];
    }
    const anchor = [w.to, w.props?.to, w.props?.route, w.props?.href].find((v) => typeof v === "string" && v.trim().startsWith("#"));
    const type: WidgetType = w.type === "block" ? "blockInstance" : w.type === "link" && anchor ? "button" : w.type;
    const def = WIDGET_DEFS[type];
    const props: Record<string, string> = { ...def.defaults, ...(w.props ?? {}) };
    // The action a widget runs is written by name, at the top or inside props; either way it becomes the action's id.
    for (const [key, given, verb] of [["onClick", w.onClick ?? props.onClick, "runs"], ["onSubmit", w.onSubmit ?? props.onSubmit, "submits to"]] as const) {
      delete props[key];
      if (!given) continue;
      const action = scope.actions(given);
      if (action) props[key] = action.id;
      else problems.push(`${ownerName}: ${w.name ?? type} ${verb} "${given}", which is not an action it can run (a block runs its own or shared actions).`);
    }
    // A link's target is written as `to`, or inside props as `to`, `route` or `href`.
    const goesTo = w.to ?? props.to ?? props.route ?? props.href;
    if (type === "link" && goesTo && !String(goesTo).startsWith("#")) {
      const target = screenByRoute(goesTo);
      if (target) props.screenId = target.id;
      else problems.push(`${ownerName}: link "${w.name ?? ""}" goes to "${goesTo}", which is not the route of a screen.`);
    }
    delete props.to;
    delete props.route;
    delete props.href;
    delete props.block;
    delete props.blockName;
    if (w.type === "block") {
      const blockName = w.block ?? props.block ?? props.blockName ?? props.name ?? w.name;
      const block = blocks.get(blockName);
      if (!block) problems.push(`${ownerName}: block "${blockName}" is not a block you defined.`);
      else {
        props.blockId = block.id;
        for (const [inputName, expr] of Object.entries(w.in ?? {})) {
          const input = (blockInputs.get(block.id) ?? block.inputs).find((p) => p.name.toLowerCase() === inputName.toLowerCase());
          if (input) props[`in:${input.id}`] = expr;
          else problems.push(`${ownerName}: block ${w.block} has no input "${inputName}".`);
        }
        for (const [eventName, actionName] of Object.entries(w.on ?? {})) {
          const event = (blockEvents.get(block.id) ?? block.events).find((e) => e.name.toLowerCase() === eventName.toLowerCase());
          const action = scope.actions(actionName);
          if (event && action) props[`on:${event.id}`] = action.id;
          else problems.push(`${ownerName}: block ${w.block} event "${eventName}" cannot run "${actionName}".`);
        }
      }
    }
    // A widget's properties are all text: a number or an object written by the model is read as the text it stands for.
    for (const [key, value] of Object.entries(props)) {
      if (typeof value !== "string") props[key] = value === null || value === undefined ? "" : typeof value === "object" ? JSON.stringify(value) : String(value);
    }
    const children = HOLDS.has(type) ? (w.children ?? []).flatMap((c) => widgetOf(c, ownerName, scope)) : [];
    return [{ id: createId(), type, name: identifier(w.name ?? def.label), props, children, ...(w.classes !== undefined ? { classes: w.classes } : {}) }];
  };
  const HOLDS = new Set<WidgetType>(["container", "form", "list", "if", "dialog"]);

  const wordsOf = (w: Widget): string => String(w.props.label ?? w.props.text ?? "").trim() || w.children.map(wordsOf).join(" ").replace(/\s+/g, " ").trim();
  // A button of a translated prototype screen runs the Client Action its words were bound to.
  const bound = (widgets: readonly Widget[], binds: { text: string; action: string }[], screenName: string): Widget[] => {
    const known = [...built.values()].map((b) => b.element).concat(actions.all());
    // The exact name, else the one action whose name holds the written one (or the other way round).
    const resolve = (name: string): ClientActionElement | undefined => {
      const exact = scopeFor(screenName).actions(name);
      if (exact) return exact;
      const key = nameKey(name);
      const near = key ? known.filter((a) => nameKey(a.name).includes(key) || key.includes(nameKey(a.name))) : [];
      return new Set(near.map((a) => a.id)).size === 1 ? near[0] : undefined;
    };
    const wanted = binds.map((b) => ({ text: String(b.text ?? "").trim().toLowerCase(), action: resolve(String(b.action ?? "")), name: b.action, used: false }));
    const walk = (ws: readonly Widget[]): Widget[] =>
      ws.map((w) => {
        let next: Widget = w;
        if (w.type === "button") {
          const words = wordsOf(w).toLowerCase();
          const hit =
            wanted.find((b) => b.action && b.text !== "" && words === b.text) ??
            [...wanted]
              .filter((b) => b.action && b.text !== "" && words.includes(b.text))
              .sort((a, b) => b.text.length - a.text.length)[0];
          if (hit?.action) {
            hit.used = true;
            next = { ...w, props: { ...w.props, onClick: hit.action.id } };
          }
        }
        return w.children.length > 0 ? { ...next, children: walk(w.children) } : next;
      });
    const result = walk(widgets);
    const labels: string[] = [];
    const collect = (ws: readonly Widget[]) =>
      ws.forEach((w) => {
        if (w.type === "button") {
          const words = wordsOf(w);
          if (words && !labels.includes(words)) labels.push(words);
        }
        collect(w.children);
      });
    collect(result);
    for (const b of wanted) {
      if (!b.action) problems.push(`screen ${screenName}: bind "${b.text}" runs "${b.name}", which is not an action it can run. Actions that exist: ${[...new Set(known.map((a) => a.name))].join(", ") || "none"}.`);
      else if (!b.used) problems.push(`screen ${screenName}: no button says "${b.text}" to run "${b.name}". The buttons on this screen say: ${labels.join(" | ") || "nothing"}.`);
    }
    return result;
  };
  const bindValues = (widgets: readonly Widget[], values: { text: string; expr: string }[]): Widget[] => {
    if (values.length === 0) return [...widgets];
    const used = new Set<number>();
    const walk = (ws: readonly Widget[]): Widget[] =>
      ws.map((w) => {
        if (w.type === "text") {
          const t = (w.props.text ?? "").trim();
          const idx = values.findIndex((v, i) => !used.has(i) && v.text.trim() === t && v.expr.trim() !== "");
          if (idx >= 0) {
            used.add(idx);
            return { ...w, type: "expression", props: { value: values[idx]!.expr } };
          }
        }
        return w.children.length > 0 ? { ...w, children: walk(w.children) } : w;
      });
    return walk(widgets);
  };
  const containsText = (w: Widget, needle: string): boolean => {
    const low = needle.trim().toLowerCase();
    if (!low) return false;
    if ((w.props.text ?? "").toLowerCase().includes(low) || (w.props.label ?? "").toLowerCase().includes(low)) return true;
    return w.children.some((c) => containsText(c, low));
  };
  const replaceFields = (w: Widget, fields: { text: string; expr: string }[]): Widget => {
    if (w.type === "text") {
      const t = (w.props.text ?? "").trim();
      const hit = fields.find((f) => f.text.trim() === t && f.expr.trim() !== "");
      if (hit) return { ...w, type: "expression", props: { value: hit.expr } };
    }
    return w.children.length > 0 ? { ...w, children: w.children.map((c) => replaceFields(c, fields)) } : w;
  };
  const bindLists = (widgets: readonly Widget[], lists: { itemText: string; source: string; fields: { text: string; expr: string }[] }[]): Widget[] => {
    if (lists.length === 0) return [...widgets];
    const matchedLists = new Set<number>();
    const walk = (ws: readonly Widget[]): Widget[] =>
      ws.map((w) => {
        if (w.children.length === 0) return w;
        // Recurse bottom-up so the innermost container holding the sample row becomes the List, not an outer page wrapper.
        const nextChildren = walk(w.children);
        const listIdx = lists.findIndex(
          (l, idx) => !matchedLists.has(idx) && l.source.trim() !== "" && nextChildren.some((c) => containsText(c, l.itemText)),
        );
        if (listIdx >= 0) {
          const hit = lists[listIdx]!;
          matchedLists.add(listIdx);
          const sample = nextChildren.find((c) => containsText(c, hit.itemText))!;
          const templated = replaceFields(sample, hit.fields);
          return { ...w, type: "list", props: { source: hit.source, emptyText: "Nothing to show." }, children: [templated] };
        }
        return { ...w, children: nextChildren };
      });
    return walk(widgets);
  };
  const bindDialogs = (widgets: readonly Widget[], dialogs: { title?: string; open: string; onClose?: string }[], screenName: string): Widget[] => {
    if (dialogs.length === 0) return [...widgets];
    let cursor = 0;
    const walk = (ws: readonly Widget[]): Widget[] =>
      ws.map((w) => {
        let next = w;
        if (w.type === "dialog" && cursor < dialogs.length) {
          const spec = dialogs[cursor++]!;
          const onCloseId = spec.onClose ? scopeFor(screenName).actions(spec.onClose)?.id : undefined;
          next = {
            ...w,
            props: {
              ...w.props,
              open: spec.open,
              ...(spec.title ? { title: spec.title } : {}),
              ...(onCloseId ? { onClose: onCloseId } : {}),
            },
          };
        }
        return next.children.length > 0 ? { ...next, children: walk(next.children) } : next;
      });
    return walk(widgets);
  };
  const scopeFor = (ownerName: string) => ({ actions: (n: string) => builtAction(n, ownerName) ?? builtAction(n) ?? actions.get(n) });
  const handlersOf = (h: Partial<Record<LifecycleEvent, string>> | undefined, ownerName: string): Partial<Record<LifecycleEvent, string>> => {
    const out: Partial<Record<LifecycleEvent, string>> = {};
    for (const [event, name] of Object.entries(h ?? {})) {
      const action = scopeFor(ownerName).actions(name);
      if (action) out[event as LifecycleEvent] = action.id;
      else problems.push(`${ownerName}: ${event} runs "${name}", which is not an action.`);
    }
    return out;
  };

  for (const b of spec.blocks ?? []) {
    const block = blocks.get(b.name)!;
    keep(undefined, () =>
      Object.assign(block, {
        inputs: blockInputs.get(block.id) ?? [],
        locals: heldLocals.get(block.id) ?? [],
        events: blockEvents.get(block.id) ?? [],
        handlers: handlersOf(b.handlers, b.name),
        widgets: b.widgets.flatMap((w) => widgetOf(w, `block ${b.name}`, scopeFor(b.name))),
      }),
    );
  }
  const applyClasses = (current: string | undefined, patch: WidgetPatchSpec): string | undefined => {
    const base = patch.classes !== undefined ? patch.classes : (current ?? "");
    const removeSet = new Set((patch.removeClasses ?? "").split(/\s+/).filter(Boolean));
    const tokens = base.split(/\s+/).filter((t) => t && !removeSet.has(t));
    for (const cls of (patch.addClasses ?? "").split(/\s+/).filter(Boolean)) {
      if (!tokens.includes(cls)) tokens.push(cls);
    }
    return tokens.length > 0 ? tokens.join(" ") : patch.classes !== undefined ? "" : current;
  };
  const applyWidgetPatches = (
    widgets: readonly Widget[],
    patches: readonly WidgetPatchSpec[],
    screenName: string,
    scope: ReturnType<typeof scopeFor>,
  ): Widget[] => {
    if (patches.length === 0) return [...widgets];
    const byId = new Map(patches.map((p) => [p.widgetId, p]));
    const matched = new Set<string>();
    const walk = (ws: readonly Widget[]): Widget[] =>
      ws.flatMap((w) => {
        const patch = byId.get(w.id);
        if (patch) {
          matched.add(patch.widgetId);
          if (patch.replaceWith) {
            const compiled = widgetOf(patch.replaceWith, `screen ${screenName}`, scope);
            if (compiled.length === 1) return [{ ...compiled[0]!, id: w.id }];
            return compiled;
          }
          const nextClasses = applyClasses(w.classes, patch);
          const next: Widget = {
            ...w,
            ...(nextClasses !== undefined ? { classes: nextClasses } : {}),
            ...(patch.props ? { props: { ...w.props, ...patch.props } } : {}),
            children: w.children.length > 0 ? walk(w.children) : w.children,
          };
          return [next];
        }
        return [w.children.length > 0 ? { ...w, children: walk(w.children) } : w];
      });
    const result = walk(widgets);
    for (const p of patches) {
      if (!matched.has(p.widgetId)) {
        problems.push(`screen ${screenName}: widget "${p.widgetId}" not found for patch.`);
      }
    }
    return result;
  };
  for (const s of spec.screens ?? []) {
    const screen = screens.get(s.name)!;
    const patchOnly = patchOnlyScreens.has(screen.id);
    const baseWidgets = s.from
      ? (extras.prototypeWidgets?.get(s.from.toLowerCase()) ?? [])
      : patchOnly
        ? screen.widgets
        : [];
    const hasBindings = Boolean(s.from) || Boolean(s.bind?.length || s.values?.length || s.lists?.length || s.dialogs?.length);
    const boundBase = hasBindings
      ? bindDialogs(
          bindValues(
            bindLists(
              bound(baseWidgets, s.bind ?? [], s.name),
              s.lists ?? [],
            ),
            s.values ?? [],
          ),
          s.dialogs ?? [],
          s.name,
        )
      : [...baseWidgets];
    const combined = [
      ...boundBase,
      ...(s.widgets ?? []).flatMap((w) => widgetOf(w, `screen ${s.name}`, scopeFor(s.name))),
    ];
    const finalWidgets = s.patches?.length
      ? applyWidgetPatches(combined, s.patches, s.name, scopeFor(s.name))
      : combined;
    keep(undefined, () =>
      Object.assign(screen, {
        inputs: heldInputs.get(screen.id) ?? [],
        locals: heldLocals.get(screen.id) ?? [],
        handlers: patchOnly && s.handlers === undefined ? screen.handlers : handlersOf(s.handlers, s.name),
        html: undefined,
        widgets: finalWidgets,
      }),
    );
  }
  for (const { element } of built.values()) keep(undefined, () => element);

  // What was translated or drawn is joined to the model: a link goes to the screen of its address, and a typed-in
  // field gets a text variable of its own on its screen (every variable here is a structure, even one text).
  const extraStructures: ModelElement[] = [];
  let textBox = structures.get("TextBox");
  const allScreens = [...new Map([...pool.filter((e): e is ScreenElement => e.kind === "screen"), ...made.filter((e): e is ScreenElement => e.kind === "screen")].map((e) => [e.id, e])).values()];
  const routeIds = new Map(allScreens.map((sc) => [sc.route.toLowerCase(), sc.id]));
  const joined = (owner: ScreenElement | BlockElement): void => {
    let locals = owner.locals;
    const walk = (ws: Widget[]): Widget[] =>
      ws.map((w) => {
        let next: Widget = w;
        if (w.type === "link") {
          const target = routeIds.get((w.props.to ?? "").toLowerCase());
          next = target
            ? { ...w, props: { ...w.props, screenId: target } }
            : // An address that is not a screen (an outside page, a place in the page) is a plain button.
              { ...w, type: "button", props: { label: w.props.label ?? "", variant: "outline" } };
        } else if (w.type === "input" && !w.props.variable) {
          if (!textBox) {
            textBox = { ...(buildElement("structure", "TextBox") as StructureElement), attributes: [{ id: createId(), name: "value", dataType: "text" }] };
            extraStructures.push(textBox);
            structures.put(textBox);
          }
          const field: Parameter = { id: createId(), name: identifier(`${w.name}${locals.length + 1}`), dataType: "structure", refStructureId: textBox.id };
          locals = [...locals, field];
          next = { ...w, props: { ...w.props, variable: `${field.name}.value` } };
        }
        return next.children.length > 0 ? { ...next, children: walk(next.children) } : next;
      });
    owner.widgets = walk(owner.widgets);
    owner.locals = locals;
  };
  for (const sc of made.filter((e): e is ScreenElement => e.kind === "screen")) joined(sc);
  for (const b of made.filter((e): e is BlockElement => e.kind === "block")) joined(b);
  made.push(...extraStructures);
  if (extras.prototypeAssets && extras.prototypeAssets.length > 0) {
    const existingAssets = pool.filter((e): e is AssetElement => e.kind === "asset");
    for (const asset of extras.prototypeAssets) {
      const dup = existingAssets.find((e) => e.id === asset.id || (asset.storageKey && e.storageKey === asset.storageKey) || (asset.url && e.url === asset.url));
      if (!dup) made.push(asset);
    }
  }

  // The compiled elements replace the project's elements of the same kind and name; everything else stays.
  const replaced = new Set(made.map((e) => `${e.kind}:${nameKey(e.name)}:${"ownerId" in e ? (e.ownerId ?? "") : ""}`));
  const modelRoutes = new Set(
    (spec.screens ?? []).map((sc) => {
      const r = sc.route ? (sc.route.startsWith("/") ? sc.route : `/${sc.route}`) : (screens.get(sc.name)?.route ?? "/");
      return r.toLowerCase();
    }),
  );
  const untouchedDefault = (e: ModelElement): boolean =>
    e.kind === "screen" && e.widgets.length === 0 && !e.html && modelRoutes.has(e.route.toLowerCase()) && !made.includes(e);
  const rest = pool.filter((e) => !untouchedDefault(e) && !replaced.has(`${e.kind}:${nameKey(e.name)}:${"ownerId" in e ? ((e as ClientActionElement).ownerId ?? "") : ""}`));
  // Client Action names are one list for the whole project. One written for a screen or block that shares a name with another is
  // told apart by its owner's name; widgets and steps refer to it by id, so nothing that runs it changes.
  const taken = new Set(rest.filter((e) => e.kind === "clientAction").map((e) => e.name.toLowerCase()));
  const ownerNames = new Map(made.filter((e) => e.kind === "screen" || e.kind === "block").map((e) => [e.id, e.name]));
  const named = [...made.filter((e) => e.kind === "clientAction" && !e.ownerId), ...made.filter((e) => e.kind === "clientAction" && e.ownerId)];
  for (const e of named) {
    if (e.kind !== "clientAction") continue;
    let name = e.name;
    if (taken.has(name.toLowerCase()) && e.ownerId) name = identifier(`${ownerNames.get(e.ownerId) ?? "Owner"}${e.name}`);
    for (let n = 2; taken.has(name.toLowerCase()); n += 1) name = `${e.name}${n}`;
    taken.add(name.toLowerCase());
    e.name = name;
  }
  // An action left over from an earlier build under a told-apart name (`TerimaPO3`), that nothing runs any more, goes with the build that made it.
  const everything = [...rest, ...made];
  const live = everything.map((e) => (e.kind === "clientAction" ? "" : JSON.stringify(e))).join("\n") + everything.map((e) => (e.kind === "clientAction" ? JSON.stringify(e.nodes ?? []) : "")).join("\n");
  const names = new Set(everything.filter((e) => e.kind === "clientAction").map((e) => e.name.toLowerCase()));
  const stale = new Set(
    rest
      .filter((e) => e.kind === "clientAction" && /\d+$/.test(e.name) && names.has(e.name.replace(/\d+$/, "").toLowerCase()) && !live.includes(e.id))
      .map((e) => e.id),
  );
  return { elements: everything.filter((e) => !stale.has(e.id)), folders, problems };
}
