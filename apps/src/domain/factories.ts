import { setTrackTimes } from "./audit";
import { createAttribute } from "./attributes";
import { newServerActionFlow, newServiceFlow, withDefaultExceptionHandler } from "./flow";
import { defaultFrameworkId, frameworksFor } from "./stacks";
import { createId, uniqueName } from "./ids";
import { defaultAuth, defaultTls } from "./services";
import { newBlock, newScreen } from "./ui";
import { ELEMENT_LABELS, type Attribute, type ElementKind, type EntityElement, type ModelElement, type UiComponentElement, type WidgetType } from "./model";
import { buildDesignTokens } from "./design-system";
import { SHADCN_UI_COMPONENTS, buildShadcnUiComponent } from "./shadcn-catalog";
import { COMPONENT_BASES, WIDGET_DEFS } from "./widgets";
import { redactConnection, type DbConnection } from "./database";
import type { Project, ProjectKind, RedisConfig, TableImport } from "./project";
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
  serverVariable: (id, name) => ({ id, name, kind: "serverVariable", dataType: "structure", value: "" }),
  clientVariable: (id, name) => ({ id, name, kind: "clientVariable", dataType: "structure", value: "" }),
  sessionVariable: (id, name) => ({ id, name, kind: "sessionVariable", dataType: "structure", value: "" }),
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

/** Ensures a Frontend or Full-stack project has built-in shadcn Design Tokens and all 65 shadcn/ui components. */
export function withDefaultDesignSystem(project: Project): Project {
  if ((project.kind !== "frontend" && project.kind !== "fullstack") || project.designSystemId) {
    return project;
  }
  const hasTokens = project.elements.some((element) => element.kind === "designTokens");
  const existingSlugs = new Set<string>();
  const existingNames = new Set<string>();
  for (const element of project.elements) {
    if (element.kind !== "uiComponent") continue;
    if (element.shadcn) existingSlugs.add(element.shadcn);
    existingNames.add(element.name.toLowerCase());
  }
  const missingComponents = defaultShadcnUiComponents().filter(
    (component) => !(component.shadcn && existingSlugs.has(component.shadcn)) && !existingNames.has(component.name.toLowerCase()),
  );
  if (hasTokens && missingComponents.length === 0) return project;
  return {
    ...project,
    elements: [
      ...project.elements,
      ...(hasTokens ? [] : [buildElement("designTokens", "Tokens")]),
      ...missingComponents,
    ],
  };
}

export function buildElement(kind: ElementKind, name: string): ModelElement {
  return BUILDERS[kind](createId(), name);
}

/** Variants of an element kind that the tree offers separately, like Add Static Entity. */
/** "static" is a static table; "logic" and "repository" say which layer a new structure belongs to. */
export type ElementVariant = "static" | "logic" | "repository" | WidgetType;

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
  if (element.kind === "structure") return { ...element, layer: variant === "repository" ? "repository" : "logic" };
  // New tables keep created and updated times by default, as most frameworks do.
  return element.kind === "entity" ? setTrackTimes(element, true).entity : element;
}

export interface NewProjectInput {
  name: string;
  description: string;
  kind: ProjectKind;
  stackId: string;
  frameworkId?: string;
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
  const elements: ModelElement[] = [];
  if (input.kind === "frontend" || input.kind === "fullstack") {
    elements.push(buildElement("screen", "Home"), buildElement("designTokens", "Tokens"), ...defaultShadcnUiComponents());
  }
  // A Design System is its tokens and the UI Components that go with them.
  if (input.kind === "design") elements.push(buildElement("designTokens", "Tokens"), ...defaultUiComponents());
  const usesSharedDbOnly = !input.database && (input.imports?.length ?? 0) > 0;
  if (input.kind !== "frontend" && input.kind !== "design" && !usesSharedDbOnly) elements.push(buildElement("entityDiagram", "MainDiagram"));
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
    database: input.kind === "frontend" || !input.database ? undefined : redactConnection(input.database),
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
