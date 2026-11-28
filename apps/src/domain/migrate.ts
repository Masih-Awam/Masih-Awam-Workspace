import { lockedLast } from "./attributes";
import { redactConnection } from "./database";
import { defaultAuth, defaultTls } from "./services";
import { buildStaticEntity } from "./factories";
import { newServiceFlow } from "./flow";
import { PROTOCOLS_DEMO_ACTION, createProtocolsDemo } from "./protocols-demo";
import { RESTFUL_DEMO_NAMES, createRestfulDemo, withRestfulHandler } from "./restful-demo";
import { isVariableKind, type Attribute, type EntityElement, type ModelElement, type StaticRecord, type VariableElement } from "./model";
import type { Project } from "./project";

type OldAttribute = Omit<Attribute, "autoNumber" | "deleteRule" | "system"> &
  Partial<Pick<Attribute, "autoNumber" | "deleteRule">> & { system?: unknown };

function withDefaults(attribute: OldAttribute): Attribute {
  const { system, ...rest } = attribute;
  return {
    ...rest,
    autoNumber: attribute.autoNumber ?? false,
    deleteRule: attribute.deleteRule ?? "protect",
    unique: attribute.unique ?? false,
    // Older saves used true for the soft-delete column, the only locked column then.
    ...(system === true ? { system: "softDelete" as const } : typeof system === "string" ? { system: system as Attribute["system"] } : {}),
  };
}

function toIdentifier(text: string, fallback: string): string {
  const cleaned = text.replace(/[^A-Za-z0-9_]+/g, "_").replace(/^_+|_+$/g, "");
  return /^[A-Za-z]/.test(cleaned) ? cleaned : fallback;
}

/** Older saves kept a variable's value under the name defaultValue. */
type OldVariable = Omit<VariableElement, "value"> & { value?: string; defaultValue?: string };

function withValue(variable: VariableElement): VariableElement {
  const { defaultValue, ...rest } = variable as OldVariable;
  return { ...rest, value: (variable as OldVariable).value ?? defaultValue ?? "" };
}

type OldRecord = Omit<StaticRecord, "name"> & { name?: string };

/** Older saves had records without a name: take it from the first value, or number them. */
function withRecordNames(entity: EntityElement): StaticRecord[] {
  const labelId = entity.attributes[0]?.id;
  return (entity.records as OldRecord[]).map((record, index) => ({
    ...record,
    name: record.name ?? toIdentifier(labelId ? (record.values[labelId] ?? "") : "", `Record${index + 1}`),
  }));
}

/**
 * A static table only has Label and Is_Active, and they stay fixed. Older saves let people change
 * them or add more (including an Order column), so rebuild the columns from the standard ones and keep
 * each record's values. Records that had Order values are put in that order first.
 */
function normalizeStatic(entity: EntityElement): EntityElement {
  const attributes = buildStaticEntity(entity.name).attributes.map((standard) => {
    const old = entity.attributes.find((a) => a.name.toLowerCase() === standard.name.toLowerCase());
    return old ? { ...standard, id: old.id } : standard;
  });
  const kept = new Set(attributes.map((attribute) => attribute.id));
  const oldOrder = entity.attributes.find((a) => a.name.toLowerCase() === "order");
  const orderOf = (record: StaticRecord) => Number(oldOrder ? record.values[oldOrder.id] : NaN);
  const sortable = oldOrder !== undefined && entity.records.every((record) => Number.isFinite(orderOf(record)));
  const ordered = sortable ? [...entity.records].sort((a, b) => orderOf(a) - orderOf(b)) : entity.records;
  const records = ordered.map((record) => {
    const values = Object.fromEntries(Object.entries(record.values).filter(([id]) => kept.has(id)));
    for (const attribute of attributes) {
      if (values[attribute.id] !== undefined) continue;
      if (attribute.name === "Label") values[attribute.id] = record.name;
      if (attribute.name === "Is_Active") values[attribute.id] = "True";
    }
    return { ...record, values };
  });
  return { ...entity, attributes, records };
}

/** Fills settings added later into projects saved by an older version. */
export function upgradeProjects(projects: readonly Project[]): Project[] {
  return projects.map((project) => {
    const diagrams = project.elements.filter((element) => element.kind === "entityDiagram");
    const diagram = diagrams.find((element) => element.name === "MainDiagram") ?? diagrams[0];
    // A frontend project cannot reach tables, so any that an older save kept are dropped with it.
    const elements: ModelElement[] = project.elements.filter(
      (element) =>
        // The old REST-only elements are gone: services now cover several protocols, so they start over.
        String(element.kind) !== "restExposed" &&
        String(element.kind) !== "restConsumed" &&
        // A structure saved before structures had a layer was a leftover table-like shape: drop it.
        !(element.kind === "structure" && !("layer" in element)) &&
        element.kind !== "entityDiagram" &&
        !(element.kind === "entity" && project.kind === "frontend"),
    );
    if (project.kind !== "frontend") {
      elements.push(
        diagram ?? {
          id: `diagram-${project.id}`,
          name: "MainDiagram",
          kind: "entityDiagram",
          positions: {},
        },
      );
    }

    // The Invoice example has a service to try with Run. A copy saved before it existed gets it, and one saved
    // with the first version (a service with no inputs of its own) gets the finished one in its place.
    if (project.id === "invoice-api") {
      const stale = elements.find((element) => element.kind === "externalService" && element.name === "RestfulApi" && element.inputs.length === 0);
      if (stale || !elements.some((element) => element.name === "RestfulApi")) {
        for (let at = elements.length - 1; at >= 0; at -= 1) {
          if ((RESTFUL_DEMO_NAMES as readonly string[]).includes(elements[at].name)) elements.splice(at, 1);
        }
        elements.push(...createRestfulDemo());
      }
      // A place to try each of the other protocols, added once.
      if (!elements.some((element) => element.name === PROTOCOLS_DEMO_ACTION)) elements.push(...createProtocolsDemo());
      // And the way in from the API, to try Run from the top.
      const handled = withRestfulHandler(elements);
      elements.splice(0, elements.length, ...handled);
    }

    const upgraded: Project = {
      ...project,
      ...(project.database ? { database: redactConnection(project.database) } : {}),
      elements: elements.map((element): ModelElement => {
        if (element.kind === "entity") {
          const upgraded: EntityElement = {
            ...element,
            deleteMode: element.deleteMode ?? "hard",
            trackTimes: element.trackTimes ?? false,
            // Columns added after DeletedAt used to land below it; keep locked columns last.
            attributes: lockedLast(element.attributes.map(withDefaults)),
            records: withRecordNames(element),
          };
          return upgraded.isStatic ? normalizeStatic(upgraded) : upgraded;
        }
        if (isVariableKind(element.kind)) return withValue(element as VariableElement);
        // Services saved before TLS settings existed start with plain TLS, which needs no certificate.
        if (element.kind === "externalService") {
          const flow = element.nodes?.length ? { nodes: element.nodes, edges: element.edges ?? [] } : newServiceFlow(element.protocol);
          return { ...element, tls: element.tls ?? defaultTls(), auth: element.auth ?? defaultAuth(), inputs: element.inputs ?? [], outputs: element.outputs ?? [], locals: element.locals ?? [], ...flow };
        }
        if (element.kind === "exposedService") return { ...element, tls: element.tls ?? defaultTls() };
        return element;
      }),
    };
    return upgraded;
  });
}
