import { lockedLast } from "./attributes";
import { redactConnection } from "./database";
import { defaultAuth, defaultTls } from "./services";
import { buildStaticEntity, withDefaultDesignSystem } from "./factories";
import { newServerActionFlow, newServiceFlow, withDefaultExceptionHandler } from "./flow";
import { withInvoiceFrontend } from "./screens-demo";
import { syncBackendServiceEnvs } from "./service-env";
import { legacyCron } from "./timers";
import { newBlock, newScreen, routeFor } from "./ui";
import { alignInvoiceRepositoryFlow, withInvoiceFinanceApproval } from "./invoice-workflows";
import { PROTOCOLS_DEMO_ACTION, createProtocolsDemo } from "./protocols-demo";
import { RESTFUL_DEMO_NAMES, createRestfulDemo, withRestfulHandler } from "./restful-demo";
import { isVariableKind, type Attribute, type EntityElement, type ModelElement, type ServerActionElement, type StaticRecord, type VariableElement } from "./model";
import type { Project } from "./project";
import { createDefaultDesign } from "./ui-styles";
import { SHARED_POSTGRES } from "./seed";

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

interface LegacyException {
  kind: "exception";
  id: string;
  name: string;
  status?: number;
  message?: string;
  detail?: string;
  challenge?: string;
}

type SavedProject = Omit<Project, "elements"> & { elements: (ModelElement | LegacyException)[] };

function inlineNamedExceptions(action: ServerActionElement, definitions: ReadonlyMap<string, LegacyException>): ServerActionElement {
  const nodes = action.nodes.map((node) => {
    if (node.type !== "raiseException" || !Object.hasOwn(node.props, "exceptionId")) return node;
    const { exceptionId, ...props } = node.props;
    const definition = definitions.get(exceptionId);
    if (definition) {
      props.status ||= String(definition.status || 400);
      // Flow text literals escape double quotes by doubling them.
      for (const field of ["message", "detail"] as const) {
        const value = definition[field];
        if (value && !props[field]?.trim()) props[field] = `"${value.replaceAll('"', '""')}"`;
      }
      if (definition.challenge !== undefined) props.challenge ??= definition.challenge;
    }
    return { ...node, props };
  });
  return { ...action, nodes };
}

/** Fills settings added later into projects saved by an older version. */
export function upgradeProjects(projects: readonly SavedProject[], alignInvoiceFlows = false): Project[] {
  const upgradedProjects = projects.map((project) => {
    const definitions = new Map(project.elements.flatMap((element) =>
      element.kind === "exception" ? [[element.id, element] as const] : []));
    const diagrams = project.elements.filter((element) => element.kind === "entityDiagram");
    const diagram = diagrams.find((element) => element.name === "MainDiagram") ?? diagrams[0];
    // A frontend project cannot reach tables, so any that an older save kept are dropped with it.
    const elements = project.elements.filter(
      (element): element is ModelElement =>
        element.kind !== "exception" &&
        // The old REST-only elements are gone: services now cover several protocols, so they start over.
        String(element.kind) !== "restExposed" &&
        String(element.kind) !== "restConsumed" &&
        // A structure saved before structures had a layer was a leftover table-like shape: drop it.
        !(element.kind === "structure" && !("layer" in element)) &&
        element.kind !== "entityDiagram" &&
        !(element.kind === "entity" && project.kind === "frontend") &&
        // Roles are defined on the server side, so a frontend keeps none of its own.
        !(element.kind === "role" && project.kind === "frontend"),
    );
    if (project.kind !== "frontend" && project.kind !== "design" && project.kind !== "uiux") {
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
      design: project.design ?? createDefaultDesign(),
      ...(project.database ? { database: redactConnection(project.database) } : {}),
      ...(project.folders ? { folders: project.folders.filter((folder) => folder.scope !== "exceptions") } : {}),
      elements: elements.map((element): ModelElement => {
        if (element.kind === "serverAction") return inlineNamedExceptions(element, definitions);
        // A screen or block saved when it was only a name gets what it has now: an address, parameters, handlers and widgets.
        if (element.kind === "screen") return { ...newScreen(element.id, element.name), ...element, route: element.route ?? routeFor(element.name), access: element.access ?? "anyone", inputs: element.inputs ?? [], outputs: [], locals: element.locals ?? [], handlers: element.handlers ?? {}, widgets: element.widgets ?? [] };
        if (element.kind === "block") return { ...newBlock(element.id, element.name), ...element, inputs: element.inputs ?? [], outputs: [], locals: element.locals ?? [], handlers: element.handlers ?? {}, widgets: element.widgets ?? [], events: element.events ?? [] };
        // A client action saved when it was only a name becomes a flow, with Start and End and no parameters.
        if (element.kind === "clientAction") {
          const flow = element.nodes?.length ? { nodes: element.nodes, edges: element.edges ?? [] } : newServerActionFlow();
          return { ...element, inputs: element.inputs ?? [], outputs: element.outputs ?? [], locals: element.locals ?? [], ...flow };
        }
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
          return { ...element, tls: element.tls ?? defaultTls(), auth: element.auth ?? defaultAuth(), headers: element.headers ?? [], cookies: element.cookies ?? [], inputs: element.inputs ?? [], outputs: element.outputs ?? [], locals: element.locals ?? [], ...flow };
        }
        // A timer saved before repeating intervals existed gets the default, which it does not use.
        // A timer saved with a schedule that was taken out becomes the cron expression that does the same.
        if (element.kind === "timer") {
          const { every, unit, skipIfRunning, ...timer } = element as typeof element & { every?: number; unit?: string; skipIfRunning?: boolean };
          const cron = legacyCron({ schedule: element.schedule, time: element.time, every, unit });
          void skipIfRunning;
          return cron ? { ...timer, schedule: "cron", cron } : timer;
        }
        if (element.kind === "exposedService") {
          // TLS belongs to the reverse proxy in front of the app, so a service we offer no longer keeps any.
          const { tls, ...rest } = element as typeof element & { tls?: unknown };
          void tls;
          return { ...rest, auth: element.auth ?? defaultAuth() };
        }
        return element;
      }),
    };
    upgraded.elements = upgraded.elements.map((element) => {
      if (element.kind !== "repositoryAction" && element.kind !== "externalService") return element;
      const flow = withDefaultExceptionHandler(element);
      return alignInvoiceFlows && project.id === "invoice-api" ? alignInvoiceRepositoryFlow(flow) : flow;
    });
    if (project.id === "invoice-api") upgraded.elements = withInvoiceFinanceApproval(upgraded.elements);
    return withDefaultDesignSystem(upgraded);
  });
  // The Invoice examples' Client Actions, in the copies that have not had them edited yet. They look across projects, so they come last.
  const withInvoices = withInvoiceFrontend(upgradedProjects);
  return withInvoices.map((proj) => syncBackendServiceEnvs(proj, withInvoices));
}

/**
 * Saved projects from before the shared PostgreSQL existed point the Shared Data project at localhost with no user.
 * That untouched default becomes the shared-postgres connection; a connection the user changed is left alone.
 */
export function pointSharedDataAtSharedPostgres(projects: readonly Project[]): Project[] {
  return projects.map((project) => {
    const db = project.database;
    const untouched = db && db.engine === "postgres" && db.host === "localhost" && db.database === "shared" && db.username === "";
    return project.id === "shared-data" && untouched ? { ...project, database: SHARED_POSTGRES } : project;
  });
}
