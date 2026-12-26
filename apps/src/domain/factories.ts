import { setTrackTimes } from "./audit";
import { createAttribute } from "./attributes";
import { newServerActionFlow, newServiceFlow, withDefaultExceptionHandler } from "./flow";
import { defaultFrameworkId, frameworksFor } from "./stacks";
import { createId, uniqueName } from "./ids";
import { defaultAuth, defaultTls } from "./services";
import { newBlock, newScreen } from "./ui";
import { ELEMENT_LABELS, type Attribute, type ElementKind, type EntityElement, type ModelElement, type UiComponentElement, type WidgetType } from "./model";
import { buildDesignTokens } from "./design-system";
import { SHADCN_UI_COMPONENTS, buildShadcnUiComponent, shadcnSpecBySlug } from "./shadcn-catalog";
import { COMPONENT_BASES, WIDGET_DEFS } from "./widgets";
import { defaultConnection, redactConnection, type DbConnection, type DbEngineId } from "./database";
import type { AuthoringMode, Project, ProjectKind, RedisConfig, TableImport } from "./project";
import { createDefaultDesign } from "./ui-styles";

export {  uniqueName };

const BUILDERS: Record<ElementKind, (id: string, name: string) => ModelElement> = {
  entity: (id, name) => ({
    id,
    name,
    kind: "entity",
    isStatic: false,
    deleteMode: "hard",
    trackTimes: false,
    attributes: [],
    records: [],
  }),
  structure: (id, name) => ({ id, name, kind: "structure", layer: "logic", attributes: [] }),
  siteProperty: (id, name) => ({ id, name, kind: "siteProperty", dataType: "text", value: "" }),
  serverVariable: (id, name) => ({ id, name, kind: "serverVariable", dataType: "text", value: "" }),
  clientVariable: (id, name) => ({ id, name, kind: "clientVariable", dataType: "text", value: "" }),
  sessionVariable: (id, name) => ({ id, name, kind: "sessionVariable", dataType: "text", value: "" }),
  entityDiagram: (id, name) => ({ id, name, kind: "entityDiagram", positions: {} }),
  sqlQuery: (id, name) => ({ id, name, kind: "sqlQuery", sql: "", readOnly: true }),
  serverAction: (id, name) => ({
    id,
    name,
    kind: "serverAction",
    inputs: [],
    outputs: [],
    locals: [],
    ...newServerActionFlow(),
  }),
  workflow: (id, name) => ({
    id,
    name,
    kind: "workflow",
    inputs: [],
    outputs: [],
    locals: [],
    ...newServerActionFlow(),
  }),
  repositoryAction: (id, name) => withDefaultExceptionHandler({
    id,
    name,
    kind: "repositoryAction",
    inputs: [],
    outputs: [],
    locals: [],
    ...newServerActionFlow(),
  }),
  clientAction: (id, name) => ({
    id,
    name,
    kind: "clientAction",
    inputs: [],
    outputs: [],
    locals: [],
    ...newServerActionFlow(),
  }),
  // The protocol node is dragged in from the toolbox.
  externalService: (id, name) => ({ id, name, kind: "externalService", protocol: "rest", tls: defaultTls(), auth: defaultAuth(), headers: [], cookies: [], address: "https://", operations: [], inputs: [], outputs: [], locals: [], ...newServiceFlow() }),
  exposedService: (id, name) => ({ id, name, kind: "exposedService", protocol: "rest", auth: defaultAuth(), address: "/api", operations: [] }),
  role: (id, name) => ({ id, name, kind: "role" }),
  screen: newScreen,
  block: newBlock,
  uiComponent: (id, name) => buildUiComponent(id, name, "button"),
  designTokens: buildDesignTokens,
  asset: (id, name) => ({ id, name, kind: "asset", assetKind: "image", mimeType: "", fileName: "", url: "" }),
  timer: (id, name) => ({
    id,
    name,
    kind: "timer",
    actionId: "",
    schedule: "daily",
    time: "03:00",
    cron: "",
    timeoutMinutes: 20,
  }),
  testSuite: (id, name) => ({
    id,
    name,
    kind: "testSuite",
    layer: "logic",
    methodology: "whitebox",
    targetId: "",
    cases: [],
  }),
};

/** A component of one kind of widget, starting with that widget's own look and settings. */
export function buildUiComponent(id: string, name: string, widget: WidgetType): UiComponentElement {
  const def = WIDGET_DEFS[widget];
  return { id, name, kind: "uiComponent", widget, props: { ...def.defaults }, classes: def.classes };
}

/** The UI Components a Design System starts with: one for each kind of widget, which is what the toolbox of its projects offers. */
export const defaultUiComponents = (): UiComponentElement[] => COMPONENT_BASES.map((widget) => buildUiComponent(createId(), WIDGET_DEFS[widget].label, widget));

/** All 65 official shadcn/ui components plus non-overlapping Studio primitives so all widget types are available. */
export function defaultShadcnUiComponents(): UiComponentElement[] {
  const shadcn = SHADCN_UI_COMPONENTS.map(buildShadcnUiComponent);
  const seenNames = new Set(shadcn.map((c) => c.name.toLowerCase()));
  const primitives = COMPONENT_BASES
    .filter((widget) => !seenNames.has(WIDGET_DEFS[widget].label.toLowerCase()))
    .map((widget) => buildUiComponent(createId(), WIDGET_DEFS[widget].label, widget));
  return [...shadcn, ...primitives];
}

/** The Design System with the starting UI Components, if it has none yet. Only a Design System has them. */
export function withDefaultUiComponents(project: Project): Project {
  return project.kind === "design" && !project.elements.some((element) => element.kind === "uiComponent") ? { ...project, elements: [...project.elements, ...defaultUiComponents()] } : project;
}

/** Legacy v1 shadcn classes from before interactive Radix/shadcn renderers, so saved projects upgrade cleanly. */
const LEGACY_SHADCN_CLASSES: Readonly<Record<string, string>> = {
  accordion: "divide-y divide-border rounded-md border border-border bg-card text-card-foreground",
  "aspect-ratio": "relative w-full overflow-hidden rounded-md bg-muted",
  carousel: "relative flex w-full gap-4 overflow-x-auto rounded-lg",
  chart: "flex aspect-video flex-col justify-center rounded-lg border border-border bg-card p-4 text-xs text-card-foreground",
  checkbox: "size-4 shrink-0 rounded-sm border border-primary text-primary shadow-xs",
  command: "flex flex-col overflow-hidden rounded-md border border-border bg-popover text-popover-foreground shadow-md",
  "context-menu": "min-w-40 overflow-hidden rounded-md border border-border bg-popover p-1 text-popover-foreground shadow-md",
  drawer: "flex flex-col rounded-t-xl border border-border bg-background p-4 text-foreground shadow-lg",
  "dropdown-menu": "min-w-40 overflow-hidden rounded-md border border-border bg-popover p-1 text-popover-foreground shadow-md",
  empty: "flex flex-col items-center justify-center gap-2 rounded-lg border border-dashed border-border p-8 text-center text-sm text-muted-foreground",
  "hover-card": "w-64 rounded-md border border-border bg-popover p-4 text-popover-foreground shadow-md",
  input: "h-9 w-full rounded-md border border-input bg-background px-3 py-1 text-sm text-foreground shadow-xs placeholder:text-muted-foreground",
  "input-group": "flex w-full items-center overflow-hidden rounded-md border border-input bg-background shadow-xs",
  "input-otp": "h-9 w-28 rounded-md border border-input bg-background px-3 text-center font-mono text-sm tracking-widest text-foreground",
  item: "flex items-center gap-3 rounded-md border border-border bg-card p-3 text-sm text-card-foreground",
  menubar: "flex h-9 items-center gap-1 rounded-md border border-border bg-background p-1 shadow-xs",
  "message-scroller": "flex max-h-96 flex-col gap-3 overflow-y-auto p-2",
  "navigation-menu": "flex items-center gap-1 text-sm font-medium text-foreground",
  popover: "w-72 rounded-md border border-border bg-popover p-4 text-popover-foreground shadow-md",
  resizable: "flex h-full w-full overflow-hidden rounded-lg border border-border",
  "scroll-area": "relative overflow-auto rounded-md border border-border",
  sheet: "flex flex-col gap-4 border-l border-border bg-background p-6 text-foreground shadow-lg",
  sidebar: "flex h-full w-64 flex-col gap-2 border-r border-border bg-card p-3 text-card-foreground",
  skeleton: "h-4 w-full animate-pulse rounded-md bg-muted",
  slider: "w-full accent-primary",
  sonner: "flex items-center gap-3 rounded-lg border border-border bg-background px-4 py-3 text-sm text-foreground shadow-lg",
  spinner: "inline-flex items-center text-sm text-muted-foreground",
  switch: "inline-flex h-5 w-9 shrink-0 items-center rounded-full border border-transparent bg-input shadow-xs",
  table: "w-full divide-y divide-border overflow-hidden rounded-md border border-border bg-card text-sm text-card-foreground",
  tabs: "flex flex-col gap-2",
  textarea: "min-h-20 w-full rounded-md border border-input bg-background px-3 py-2 text-sm text-foreground shadow-xs placeholder:text-muted-foreground",
  toast: "flex items-center justify-between gap-4 rounded-md border border-border bg-background p-4 text-sm text-foreground shadow-lg",
  "toggle-group": "inline-flex items-center gap-1 rounded-md border border-border p-1",
  tooltip: "inline-block rounded-md bg-primary px-3 py-1.5 text-xs text-primary-foreground shadow-sm",
};

function upgradeShadcnComponent(element: UiComponentElement): { element: UiComponentElement; changed: boolean } {
  const spec = shadcnSpecBySlug(element.shadcn);
  if (!spec) return { element, changed: false };
  let changed = false;
  let classes = element.classes;
  if (element.shadcn && LEGACY_SHADCN_CLASSES[element.shadcn] === element.classes && spec.classes !== element.classes) {
    classes = spec.classes;
    changed = true;
  }
  const nextProps = { ...element.props };
  if (spec.defaults) {
    for (const [key, value] of Object.entries(spec.defaults)) {
      if (nextProps[key] === undefined) {
        nextProps[key] = value;
        changed = true;
      }
    }
  }
  if (spec.slug === "button" && nextProps.variant === "primary") {
    nextProps.variant = "default";
    changed = true;
  }
  return changed ? { element: { ...element, classes, props: nextProps }, changed: true } : { element, changed: false };
}

/** Ensures a Frontend or Full-stack project has built-in shadcn Design Tokens and all 68 shadcn/ui components. */
export function withDefaultDesignSystem(project: Project): Project {
  if ((project.kind !== "frontend" && project.kind !== "fullstack") || project.designSystemId) {
    return project;
  }
  let upgradedAny = false;
  const upgradedElements = project.elements.map((element) => {
    if (element.kind !== "uiComponent") return element;
    const res = upgradeShadcnComponent(element);
    if (res.changed) upgradedAny = true;
    return res.element;
  });
  const hasTokens = upgradedElements.some((element) => element.kind === "designTokens");
  const existingSlugs = new Set<string>();
  const existingNames = new Set<string>();
  for (const element of upgradedElements) {
    if (element.kind !== "uiComponent") continue;
    if (element.shadcn) existingSlugs.add(element.shadcn);
    existingNames.add(element.name.toLowerCase());
  }
  const missingComponents = defaultShadcnUiComponents().filter(
    (component) => !(component.shadcn && existingSlugs.has(component.shadcn)) && !existingNames.has(component.name.toLowerCase()),
  );
  if (!upgradedAny && hasTokens && missingComponents.length === 0) return project;
  return {
    ...project,
    elements: [
      ...upgradedElements,
      ...(hasTokens ? [] : [buildElement("designTokens", "Tokens")]),
      ...missingComponents,
    ],
  };
}

export function buildElement(kind: ElementKind, name: string): ModelElement {
  return BUILDERS[kind](createId(), name);
}

/** Variants of an element kind that the tree offers separately, like Add Static Entity. */
/** "static" is a static table; "data", "logic", and "repository" say which layer a new structure belongs to. */
export type ElementVariant = "static" | "data" | "logic" | "repository" | WidgetType;

/** A static table starts with Label and Is_Active, which stay fixed. The row order is the record order. */
export function buildStaticEntity(name: string): EntityElement {
  const entity = { ...(buildElement("entity", name) as EntityElement), isStatic: true };
  const attributes: Attribute[] = [];
  const add = (patch: Partial<Attribute>) =>
    attributes.push({ ...createAttribute(attributes), system: "staticStandard", ...patch });
  add({ name: "Label", dataType: "text", mandatory: true });
  add({ name: "Is_Active", dataType: "boolean", mandatory: true, defaultValue: "True" });
  return { ...entity, attributes };
}

export function createElement(
  kind: ElementKind,
  existing: readonly ModelElement[],
  variant?: ElementVariant,
): ModelElement {
  const isStatic = kind === "entity" && variant === "static";
  if (kind === "uiComponent") {
    const widget = variant && variant in WIDGET_DEFS ? (variant as WidgetType) : "button";
    const names = existing.filter((element) => element.kind === kind).map((element) => element.name);
    return buildUiComponent(createId(), uniqueName(WIDGET_DEFS[widget].label.replace(/\s+/g, ""), names), widget);
  }
  const base = isStatic ? "StaticTable" : ELEMENT_LABELS[kind].replace(/\s+/g, "");
  const names = existing.filter((element) => element.kind === kind).map((element) => element.name);
  const name = uniqueName(base, names);
  if (isStatic) return buildStaticEntity(name);
  const element = buildElement(kind, name);
  if (element.kind === "structure") {
    const layer = variant === "repository" ? "repository" : variant === "data" ? "data" : "logic";
    return { ...element, layer };
  }
  // New tables keep created and updated times by default, as most frameworks do.
  return element.kind === "entity" ? setTrackTimes(element, true).entity : element;
}

export interface NewProjectInput {
  name: string;
  description: string;
  kind: ProjectKind;
  stackId: string;
  frameworkId?: string;
  authoringMode?: AuthoringMode;
  colorId: string;
  logo?: string;
  database?: DbConnection;
  redis?: RedisConfig;
  imports?: TableImport[];
}

function frameworkFor(input: NewProjectInput): string | undefined {
  const known = frameworksFor(input.stackId).some((framework) => framework.id === input.frameworkId);
  return known ? input.frameworkId : defaultFrameworkId(input.stackId);
}

export function createProject(input: NewProjectInput): Project {
  const mode: AuthoringMode = input.authoringMode === "highcode" ? "highcode" : "lowcode";
  if (mode === "highcode") {
    return {
      id: createId(),
      name: input.name.trim(),
      description: input.description.trim(),
      kind: input.kind,
      stackId: input.stackId,
      authoringMode: "highcode",
      colorId: input.colorId,
      logo: input.logo,
      updatedAt: Date.now(),
      elements: [],
    };
  }
  const elements: ModelElement[] = [];
  if (input.kind === "frontend" || input.kind === "fullstack") {
    elements.push(buildElement("screen", "Home"), buildElement("designTokens", "Tokens"), ...defaultShadcnUiComponents());
  }
  // A Design System is its tokens and the UI Components that go with them.
  if (input.kind === "design") elements.push(buildElement("designTokens", "Tokens"), ...defaultUiComponents());
  const usesSharedDbOnly = !input.database && (input.imports?.length ?? 0) > 0;
  if (input.kind !== "frontend" && input.kind !== "design" && !usesSharedDbOnly) elements.push(buildElement("entityDiagram", "MainDiagram"));
  const defaultDb =
    input.kind === "backend" || input.kind === "fullstack" || input.kind === "database"
      ? defaultConnection(input.kind === "database" ? (input.stackId as DbEngineId) : "sqlite")
      : undefined;
  return {
    id: createId(),
    name: input.name.trim(),
    description: input.description.trim(),
    kind: input.kind,
    stackId: input.stackId,
    frameworkId: frameworkFor(input),
    colorId: input.colorId,
    logo: input.logo,
    design: createDefaultDesign(),
    database:
      input.kind === "frontend" || input.kind === "design"
        ? undefined
        : input.database
          ? redactConnection(input.database)
          : usesSharedDbOnly
            ? undefined
            : defaultDb,
    ...( (input.kind === "backend" || input.kind === "fullstack") && input.redis?.enabled
      ? { redis: { enabled: true, host: input.redis.host?.trim() || "redis", port: input.redis.port ?? 6379 } }
      : {}),
    ...( (input.kind === "backend" || input.kind === "fullstack") && input.imports && input.imports.length > 0
      ? { imports: [...input.imports] }
      : {}),
    schemas: input.kind !== "frontend" && input.kind !== "design" && input.database?.engine === "postgres" ? ["public"] : undefined,
    updatedAt: Date.now(),
    elements,
  };
}
