import { setTrackTimes } from "./audit";
import { createAttribute } from "./attributes";
import { newServerActionFlow, newServiceFlow, withDefaultExceptionHandler } from "./flow";
import { defaultFrameworkId, frameworksFor } from "./stacks";
import { createId, uniqueName } from "./ids";
import { defaultAuth, defaultTls } from "./services";
import { newBlock, newScreen } from "./ui";
import { ELEMENT_LABELS, type Attribute, type ElementKind, type EntityElement, type ModelElement } from "./model";
import { redactConnection, type DbConnection } from "./database";
import type { Project, ProjectKind } from "./project";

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
  entityDiagram: (id, name) => ({ id, name, kind: "entityDiagram", positions: {} }),
  serverAction: (id, name) => ({
    id,
    name,
    kind: "serverAction",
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
};

export function buildElement(kind: ElementKind, name: string): ModelElement {
  return BUILDERS[kind](createId(), name);
}

/** Variants of an element kind that the tree offers separately, like Add Static Entity. */
/** "static" is a static table; "logic" and "repository" say which layer a new structure belongs to. */
export type ElementVariant = "static" | "logic" | "repository";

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
}

function frameworkFor(input: NewProjectInput): string | undefined {
  const known = frameworksFor(input.stackId).some((framework) => framework.id === input.frameworkId);
  return known ? input.frameworkId : defaultFrameworkId(input.stackId);
}

export function createProject(input: NewProjectInput): Project {
  const elements: ModelElement[] = [];
  if (input.kind === "frontend" || input.kind === "fullstack") elements.push(buildElement("screen", "Home"));
  if (input.kind !== "frontend") elements.push(buildElement("entityDiagram", "MainDiagram"));
  return {
    id: createId(),
    name: input.name.trim(),
    description: input.description.trim(),
    kind: input.kind,
    stackId: input.stackId,
    frameworkId: frameworkFor(input),
    colorId: input.colorId,
    logo: input.logo,
    database: input.kind === "frontend" || !input.database ? undefined : redactConnection(input.database),
    updatedAt: Date.now(),
    elements,
  };
}
