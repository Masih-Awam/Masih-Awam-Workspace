import { dataTypeLabel } from "./data-types";
import { createId, uniqueName } from "./ids";
import type { ElementKind, ModelElement, Parameter, StructureElement, StructureLayer, TypeRef } from "./model";

/** Which layer an element belongs to, for the kinds that carry data types. Null for the others. */
export function layerOf(element: ModelElement | { kind: ElementKind }): StructureLayer | null {
  // Logic that runs in the browser uses the same structures as the server logic it hands data to.
  if (element.kind === "serverAction" || element.kind === "workflow" || element.kind === "clientAction" || element.kind === "screen" || element.kind === "block") return "logic";
  if (element.kind === "repositoryAction" || element.kind === "externalService") return "repository";
  if (element.kind === "structure" && "layer" in element) return element.layer;
  return null;
}

export function structuresIn(elements: readonly ModelElement[], layer?: StructureLayer): StructureElement[] {
  return elements.filter((element): element is StructureElement => element.kind === "structure" && (!layer || element.layer === layer));
}

interface Named {
  id: string;
  name: string;
}

/** A type as the user reads it: "Text", "Customer Identifier", "Address", "Invoice Record", "Address List". */
export function typeLabel(type: TypeRef & { item?: TypeRef }, structures: readonly Named[], entities: readonly Named[], environments: readonly Named[] = []): string {
  const nameOf = (list: readonly Named[], id: string | undefined, missing: string) => list.find((entry) => entry.id === id)?.name ?? missing;
  switch (type.dataType) {
    case "structure":
      return nameOf(structures, type.refStructureId, "Structure");
    case "record":
      return `${nameOf(entities, type.refEntityId, "Table")} Record`;
    case "identifier":
      return `${nameOf(entities, type.refEntityId, "Table")} Identifier`;
    case "environment":
      return `${nameOf(environments, type.refEnvironmentId, "Variable")} Environment`;
    case "list":
      return type.item ? `${typeLabel(type.item, structures, entities, environments)} List` : "List";
    default:
      return dataTypeLabel(type.dataType, undefined, []);
  }
}

/** Gives a parameter or field a new type and drops what belonged to the old one. */
export function retype<T extends Parameter>(field: T, type: TypeRef & { item?: TypeRef }): T {
  const next = { ...field } as Record<string, unknown>;
  for (const key of ["refEntityId", "refStructureId", "refEnvironmentId", "item"]) delete next[key];
  return { ...next, ...type } as T;
}

interface TypeContext {
  /** Every structure in the project, to tell a missing one from one in the other layer. */
  structures: readonly StructureElement[];
  entityIds: ReadonlySet<string>;
  /** The Environment variables, for a field that takes its value from one. */
  environmentIds?: ReadonlySet<string>;
}

const LAYER_NAMES: Record<StructureLayer, string> = { data: "Data", logic: "Logic", repository: "Repository" };

/** Unidirectional flow: Data => Logic => Interface (never backwards). Repository stays isolated. */
export function isStructureAllowedIn(structureLayer: StructureLayer, consumerLayer: StructureLayer): boolean {
  if (consumerLayer === "data") return structureLayer === "data";
  if (consumerLayer === "logic") return structureLayer === "data" || structureLayer === "logic";
  return structureLayer === "repository";
}

/**
 * Where a type is used. Everything an action or the project holds (inputs, outputs, local variables, server
 * and client variables) is a structure, so the shapes are defined once and kept in one place. Only a
 * structure's own field can be anything its layer allows, which is how table rows come in.
 */
type TypeRole = "parameter" | "local" | "variable" | "field";

const isStructure = (type: TypeRef & { item?: TypeRef }) => type.dataType === "structure" || (type.dataType === "list" && type.item?.dataType === "structure");

/**
 * What is wrong with a type used in a layer, or null. Logic and Repository each use only their own
 * structures. Table rows (Records) enter only through a structure's field, so the rows are shaped once, in a
 * structure, and an action never takes them straight from a table. An input or output parameter is always a
 * structure, even when it carries a single value, so what goes in and out stays tidy and easy to extend.
 */
export function typeProblem(type: TypeRef & { item?: TypeRef }, layer: StructureLayer, context: TypeContext, role: TypeRole = "field"): string | null {
  if (role !== "field" && !isStructure(type)) {
    return "must be a Structure, or a List of a Structure, even for a single value. Define one under Structures and use it here.";
  }
  switch (type.dataType) {
    case "structure": {
      const found = context.structures.find((structure) => structure.id === type.refStructureId);
      if (!type.refStructureId) return "has no structure selected.";
      if (!found) return "uses a structure that no longer exists.";
      if (isStructureAllowedIn(found.layer, layer)) return null;
      return layer === "data"
        ? `uses ${found.name}, a ${LAYER_NAMES[found.layer]} structure. Data can only use Data structures (flow: Data → Logic → Interface).`
        : `uses ${found.name}, a ${LAYER_NAMES[found.layer]} structure. ${LAYER_NAMES[layer]} cannot use ${LAYER_NAMES[found.layer]} structures.`;
    }
    case "record":
      if (layer !== "repository") return "is a Record, which comes from a table. Only a Repository can work with table rows: use a Structure here.";
      if (!type.refEntityId) return "has no table selected.";
      return context.entityIds.has(type.refEntityId) ? null : "uses a table that no longer exists.";
    case "environment":
      if (!type.refEnvironmentId) return "has no environment variable selected.";
      return context.environmentIds?.has(type.refEnvironmentId) ? null : "uses an environment variable that no longer exists.";
    case "list": {
      if (!type.item) return "is a List with no item type.";
      if (type.item.dataType === "list") return "is a list of lists, which is not supported.";
      if (type.item.dataType === "environment") return "is a list of environment values, which is not supported.";
      return typeProblem(type.item, layer, context);
    }
    default:
      return null;
  }
}

/** Where a structure's values come from, other than being typed in: an Environment variable, or table rows. */
type FieldSource = "environment" | "record";

/** The structure a field holds, on its own or as the items of a list. */
function nestedStructureId(field: Parameter): string | undefined {
  const type = field.dataType === "list" ? field.item : field;
  return type?.dataType === "structure" ? type.refStructureId : undefined;
}

/**
 * What a structure takes values from, counting the structures inside it, however deep. An Environment holds
 * settings kept for a while; a Record is a row in the database. They are different flows, so one shape never
 * carries both, even through another structure.
 */
function sourcesOfStructure(structures: readonly StructureElement[], id: string, seen: Set<string> = new Set()): Set<FieldSource> {
  const found = new Set<FieldSource>();
  if (seen.has(id)) return found;
  seen.add(id);
  for (const field of structures.find((structure) => structure.id === id)?.attributes ?? []) {
    for (const source of sourcesOfField(structures, field, seen)) found.add(source);
  }
  return found;
}

function sourcesOfField(structures: readonly StructureElement[], field: Parameter, seen: Set<string> = new Set()): Set<FieldSource> {
  const type = field.dataType === "list" ? field.item : field;
  if (type?.dataType === "record") return new Set<FieldSource>(["record"]);
  if (type?.dataType === "environment") return new Set<FieldSource>(["environment"]);
  const nested = nestedStructureId(field);
  return nested ? sourcesOfStructure(structures, nested, seen) : new Set<FieldSource>();
}

const REASONS: Record<FieldSource, string> = {
  record: "This structure already takes values from an Environment, directly or through another structure. Use a separate structure for table rows.",
  environment: "This structure already takes table rows, directly or through another structure. Use a separate structure for an Environment.",
};

/** What a field may not take, given the other fields of its structure and what they bring in. */
export function blockedSources(fields: readonly Parameter[], exceptId: string, structures: readonly StructureElement[] = []): Partial<Record<FieldSource, string>> {
  const others = new Set<FieldSource>();
  for (const field of fields.filter((entry) => entry.id !== exceptId)) for (const source of sourcesOfField(structures, field)) others.add(source);
  return {
    ...(others.has("environment") ? { record: REASONS.record } : {}),
    ...(others.has("record") ? { environment: REASONS.environment } : {}),
  };
}

/** The structures a field cannot pick, because what they bring in would mix the sources of this structure. */
export function blockedStructures(fields: readonly Parameter[], exceptId: string, structures: readonly StructureElement[]): Record<string, string> {
  const blocked = blockedSources(fields, exceptId, structures);
  const out: Record<string, string> = {};
  for (const structure of structures) {
    const brings = sourcesOfStructure(structures, structure.id);
    if (brings.has("record") && blocked.record) out[structure.id] = "It takes table rows, and this structure already takes values from an Environment.";
    else if (brings.has("environment") && blocked.environment) out[structure.id] = "It takes values from an Environment, and this structure already takes table rows.";
  }
  return out;
}

/** Whether a structure takes values from both an Environment and table rows, counting the structures inside it. */
export function mixesSources(structure: StructureElement, structures: readonly StructureElement[]): boolean {
  const sources = sourcesOfStructure(structures, structure.id);
  return sources.has("environment") && sources.has("record");
}

/** Whether a structure ends up containing itself, directly or through other structures or lists. */
export function containsItself(structures: readonly StructureElement[], id: string): boolean {
  const refsOf = (structure: StructureElement) =>
    structure.attributes.flatMap((attribute) => {
      const target = attribute.dataType === "list" ? attribute.item : attribute;
      return target?.dataType === "structure" && target.refStructureId ? [target.refStructureId] : [];
    });
  const seen = new Set<string>();
  const stack = refsOf(structures.find((structure) => structure.id === id) ?? ({ attributes: [] } as unknown as StructureElement));
  while (stack.length > 0) {
    const next = stack.pop() as string;
    if (next === id) return true;
    if (seen.has(next)) continue;
    seen.add(next);
    const found = structures.find((structure) => structure.id === next);
    if (found) stack.push(...refsOf(found));
  }
  return false;
}

export function addField(structure: StructureElement): StructureElement {
  const field: Parameter = { id: createId(), name: uniqueName("Field", structure.attributes.map((entry) => entry.name)), dataType: "text" };
  return { ...structure, attributes: [...structure.attributes, field] };
}

export function patchField(structure: StructureElement, id: string, patch: Partial<Pick<Parameter, "name">>): StructureElement {
  return { ...structure, attributes: structure.attributes.map((field) => (field.id === id ? { ...field, ...patch } : field)) };
}

export function retypeField(structure: StructureElement, id: string, type: TypeRef & { item?: TypeRef }): StructureElement {
  return { ...structure, attributes: structure.attributes.map((field) => (field.id === id ? retype(field, type) : field)) };
}

export function removeField(structure: StructureElement, id: string): StructureElement {
  return { ...structure, attributes: structure.attributes.filter((field) => field.id !== id) };
}
