import { flowRule } from "./validate-flow";
import { validateDefaultValue } from "./default-value";
import {  actionCalls,  isServiceNode } from "./flow";
import { containsItself,  mixesSources, typeProblem } from "./types";
import { addressProblem, authProblems, pathNames, protocolOf, protocolProblem, routeProblem, sendsBody, serviceValueProblems, tlsProblems } from "./services";
import { routeParamProblems, routeParams, routesCollide } from "./route-path";
import { lifecycleFor, screenRouteProblem } from "./ui";
import { withDesignSystem } from "./design-system";
import { widgetProblems } from "./widgets";
import { scheduleProblem } from "./timers";
import {
  ELEMENT_LABELS,
  type Attribute,
  type EntityElement,
  type ModelElement,
  type StructureElement,
  type ExternalServiceElement,
  type ServiceOperation,
  isVariableKind,
  type ScreenElement,
  type VariableElement } from "./model";
import type { Project } from "./project";
import { DEFAULT_CANVAS_GRID_SIZE } from "./canvas-grid";
import { entitySchema, supportsSchemas } from "./database";
import { analyzeDatabaseCycles } from "./db-cycles";
import { OVERVIEW_SCOPE } from "./diagram";
import { findDiagramOcclusions } from "./diagram-routing";
import { entitiesFor, importProblems } from "./sharing";
import {  serviceImportProblems, structuresFor } from "./service-imports";

type IssueSeverity = "error" | "warning";

export interface Issue {
  id: string;
  severity: IssueSeverity;
  message: string;
  elementId: string;
  /** Set when the issue belongs to a node inside a Server Action. */
  nodeId?: string;
  /** Set when clicking a diagram issue should open a specific schema scope or Overview. */
  diagramScope?: string;
}

const IDENTIFIER = /^[A-Za-z][A-Za-z0-9_]*$/;

export interface Context {
  elements: readonly ModelElement[];
  /** Own tables and imported ones. */
  entities: readonly EntityElement[];
  entityIds: ReadonlySet<string>;
  actionIds: ReadonlySet<string>;
  workflowIds: ReadonlySet<string>;
  repositoryIds: ReadonlySet<string>;
  serverVariableIds: ReadonlySet<string>;
  structures: readonly StructureElement[];
  environmentIds: ReadonlySet<string>;
  project: Project;
  projects: readonly Project[];
  /** Each Client Action and the screen or block that owns it, if one does. */
  clientActions: ReadonlyMap<string, string | undefined>;
  clientVariableIds: ReadonlySet<string>;
  screenIds: ReadonlySet<string>;
  /** Which Server Actions each one runs, to refuse a call that would loop back. */
  calls: ReadonlyMap<string, readonly string[]>;
}

export type Rule = (element: ModelElement, context: Context) => Issue[];

export function error(elementId: string, key: string, message: string): Issue {
  return { id: `${elementId}:${key}`, severity: "error", message, elementId };
}

export function warning(elementId: string, key: string, message: string): Issue {
  return { id: `${elementId}:${key}`, severity: "warning", message, elementId };
}

export function nameIssues(
  owner: ModelElement,
  noun: string,
  id: string,
  name: string,
  seen: Set<string>,
): Issue[] {
  const trimmed = name.trim();
  if (trimmed === "") return [error(owner.id, `${id}:empty`, `${noun} name cannot be empty.`)];
  const issues: Issue[] = [];
  if (!IDENTIFIER.test(trimmed)) {
    issues.push(
      error(
        owner.id,
        `${id}:invalid`,
        `${noun} "${trimmed}" must start with a letter and contain only letters, digits, and underscores.`,
      ),
    );
  }
  const key = trimmed.toLowerCase();
  if (seen.has(key)) {
    issues.push(error(owner.id, `${id}:duplicate`, `${noun} "${trimmed}" is already defined.`));
  }
  seen.add(key);
  return issues;
}

export function defaultIssue(
  owner: ModelElement,
  id: string,
  label: string,
  attribute: Pick<Attribute, "dataType" | "defaultValue"> & { length?: number },
): Issue[] {
  const problem = validateDefaultValue(attribute.dataType, attribute.defaultValue, attribute.length);
  return problem ? [error(owner.id, `${id}:default`, `${label}: ${problem}`)] : [];
}

function valueIssue(element: VariableElement, label: string): Issue[] {
  // A structure or a list may start with mock data, written as JSON, until a backend is connected.
  if (element.dataType === "structure" || element.dataType === "list") {
    const text = element.value.trim();
    if (!text) return [];
    try {
      const parsed: unknown = JSON.parse(text);
      const fits = element.dataType === "list" ? Array.isArray(parsed) : parsed !== null && typeof parsed === "object" && !Array.isArray(parsed);
      return fits ? [] : [error(element.id, "value", `${label}: the starting value must be a JSON ${element.dataType === "list" ? "list" : "object"}.`)];
    } catch {
      return [error(element.id, "value", `${label}: the starting value is not valid JSON.`)];
    }
  }
  const problem = validateDefaultValue(element.dataType, element.value, 0, "value");
  return problem ? [error(element.id, "value", `${label}: ${problem}`)] : [];
}

export function identifierIssue(
  owner: ModelElement,
  id: string,
  label: string,
  attribute: Pick<Attribute, "dataType" | "refEntityId">,
  context: Context,
): Issue[] {
  if (attribute.dataType !== "identifier") return [];
  if (!attribute.refEntityId) {
    return [error(owner.id, `${id}:target`, `${label} is an Identifier but has no table selected.`)];
  }
  if (!context.entityIds.has(attribute.refEntityId)) {
    return [error(owner.id, `${id}:target`, `${label} refers to a table that no longer exists.`)];
  }
  return [];
}

/** Advice, not errors, about references that are legal but usually a mistake. */
function referenceAdvice(table: ModelElement, column: Attribute): Issue[] {
  if (column.dataType !== "identifier" || !column.refEntityId) return [];
  const where = `Column "${column.name}" of ${table.name}`;
  const issues: Issue[] = [];
  if (column.mandatory && column.deleteRule === "ignore") {
    issues.push(
      warning(
        table.id,
        `${column.id}:ignore`,
        `${where} is required but set to Ignore on delete, so it can end up pointing at a row that is gone.`,
      ),
    );
  }
  return issues;
}

const attributeRule: Rule = (element, context) => {
  if (element.kind !== "entity") return [];
  const seen = new Set<string>();
  return element.attributes.flatMap((attribute) => [
    ...nameIssues(element, `Column of ${element.name}`, attribute.id, attribute.name, seen),
    ...identifierIssue(
      element,
      attribute.id,
      `Column "${attribute.name}" of ${element.name}`,
      attribute,
      context,
    ),
    ...defaultIssue(element, attribute.id, `Column "${attribute.name}" of ${element.name}`, attribute),
    ...referenceAdvice(element, attribute),
  ]);
};

const structureRule: Rule = (element, context) => {
  if (element.kind !== "structure") return [];
  const issues: Issue[] = [];
  const raw = element as unknown as { value?: unknown; records?: unknown[]; sampleRecords?: unknown[] };
  if (
    (typeof raw.value === "string" && raw.value.trim() !== "") ||
    (Array.isArray(raw.records) && raw.records.length > 0) ||
    (Array.isArray(raw.sampleRecords) && raw.sampleRecords.length > 0)
  ) {
    issues.push(error(element.id, "data", `${element.name} must define schema only (no data values). Store data in a Variable or Table instead.`));
  }
  const seen = new Set<string>();
  for (const field of element.attributes) {
    issues.push(...nameIssues(element, `Field of ${element.name}`, field.id, field.name, seen));
    issues.push(...identifierIssue(element, field.id, `Field "${field.name}" of ${element.name}`, field, context));
    const problem = typeProblem(field, element.layer, context);
    if (problem) issues.push(error(element.id, `${field.id}:type`, `Field "${field.name}" of ${element.name} ${problem}`));
  }
  if (mixesSources(element, context.structures)) {
    issues.push(error(element.id, "mixed", `${element.name} takes values from both an Environment and table rows. Split it into two structures.`));
  }
  if (containsItself(context.structures, element.id)) {
    issues.push(error(element.id, "cycle", `${element.name} ends up containing itself, so it can never be filled in. Remove the loop.`));
  }
  return issues;
};

const recordRule: Rule = (element) => {
  if (element.kind !== "entity" || !element.isStatic) return [];
  const names = new Set<string>();
  const issues: Issue[] = [];
  for (const record of element.records) {
    issues.push(...nameIssues(element, `Record of ${element.name}`, record.id, record.name, names));
    const where = `Record "${record.name}" of ${element.name}`;
    for (const column of element.attributes) {
      const value = record.values[column.id] ?? "";
      if (column.mandatory && value.trim() === "") {
        issues.push(error(element.id, `${record.id}:${column.id}:required`, `${where}: ${column.name} is required.`));
        continue;
      }
      const problem = validateDefaultValue(column.dataType, value, column.length);
      if (problem) {
        issues.push(error(element.id, `${record.id}:${column.id}:value`, `${where}: ${column.name}: ${problem}`));
      }
    }
  }
  return issues;
};

const variableRule: Rule = (element, context) => {
  if (!isVariableKind(element.kind)) return [];
  const label = `${ELEMENT_LABELS[element.kind]} "${element.name}"`;
  const variable = element as VariableElement;
  const raw = element as unknown as { attributes?: unknown[] };
  const inlineSchemaIssue =
    Array.isArray(raw.attributes) && raw.attributes.length > 0
      ? [error(element.id, "inline-schema", `${label} cannot define inline structure fields. Define fields in a Data Structure under Structures instead.`)]
      : [];
  // Server, Client, and Session Variables support primitives (like Environments) or Data structures/lists.
  const problem = element.kind === "siteProperty" ? null : typeProblem(variable, "data", context, "field");
  return [
    ...inlineSchemaIssue,
    ...identifierIssue(element, "target", label, variable, context),
    ...(problem ? [error(element.id, "type", `${label} ${problem}`)] : []),
    ...valueIssue(variable, label),
  ];
};

/** Why a node is refused in a kind of action, so the message tells where it belongs. */

const timerRule: Rule = (element, context) => {
  if (element.kind !== "timer") return [];
  const issues: Issue[] = [];
  if (!context.actionIds.has(element.actionId) && !context.workflowIds.has(element.actionId)) {
    issues.push(error(element.id, "action", `Timer "${element.name}" needs a Server Action or Workflow to run.`));
  }
  const schedule = scheduleProblem(element);
  if (schedule) issues.push(error(element.id, "schedule", `Timer "${element.name}": ${schedule}`));
  if (!(element.timeoutMinutes > 0)) {
    issues.push(error(element.id, "timeout", `Timer "${element.name}" needs a timeout above zero.`));
  }
  return issues;
};

/** What is wrong with the parameters and the body of an operation of a service we call. */
function externalOperationIssues(service: ExternalServiceElement, operation: ServiceOperation): Issue[] {
  const issues: Issue[] = [];
  const label = `Operation "${operation.name}" of ${service.name}`;
  const def = protocolOf(service.protocol);
  const seen = new Set<string>();
  const params = operation.params ?? [];
  for (const param of params) {
    const name = param.name.trim();
    const where = `${label}: parameter "${param.name}"`;
    if (!/^[A-Za-z_][A-Za-z0-9_.-]*$/.test(name)) {
      issues.push(error(service.id, `${param.id}:name`, `${where} needs a name made of letters, digits, "_", "-" or ".", starting with a letter.`));
    } else if (seen.has(`${param.in}:${name}`)) {
      issues.push(error(service.id, `${param.id}:dup`, `${where} is already used in the ${param.in}.`));
    }
    seen.add(`${param.in}:${name}`);
    if ((param.required || param.in === "path") && !param.value?.trim()) {
      issues.push(error(service.id, `${param.id}:value`, `${where} needs a value: an expression such as Key.id, from the service's inputs.`));
    }
    if (param.in === "path" && !pathNames(operation.route).includes(name)) {
      issues.push(error(service.id, `${param.id}:path`, `${where} is a path parameter, so the path needs {${name}} in it.`));
    }
  }
  if (def.usesParams) {
    for (const name of pathNames(operation.route)) {
      if (!params.some((param) => param.in === "path" && param.name.trim() === name)) {
        issues.push(error(service.id, `${operation.id}:path:${name}`, `${label}: the path has {${name}} but no path parameter by that name.`));
      }
    }
  }
  if (operation.body?.trim() && !sendsBody(service.protocol, operation)) {
    issues.push(error(service.id, `${operation.id}:body`, `${label}: ${def.usesHttpMethod ? `a ${operation.httpMethod} cannot send a body` : "nothing is sent over this protocol"}.`));
  }
  return issues;
}

const serviceRule: Rule = (element, context) => {
  if (element.kind !== "exposedService" && element.kind !== "externalService") return [];
  const exposed = element.kind === "exposedService";
  const label = `${ELEMENT_LABELS[element.kind]} "${element.name}"`;
  const issues: Issue[] = [];
  const unsupported = protocolProblem(element.protocol, exposed);
  if (unsupported) issues.push(error(element.id, "protocol", `${label} ${unsupported}`));
  const problem = addressProblem(element.protocol, exposed, element.address);
  if (problem) issues.push(error(element.id, "address", `${label} ${problem}`));
  if (!exposed) for (const tlsIssue of tlsProblems(element.tls)) issues.push(error(element.id, `tls:${tlsIssue}`, `${label} ${tlsIssue}`));
  const names = new Set<string>();
  const routes = new Set<string>();
  for (const authIssue of authProblems(element.auth, element.protocol, context.environmentIds, exposed, context.actionIds)) {
    issues.push(error(element.id, `auth:${authIssue}`, `${label} ${authIssue}`));
  }
  if (exposed && element.auth.type === "jwt") {
    const secretId = element.auth.secrets.signingSecret;
    const secretVar = secretId ? context.elements.find((el) => el.kind === "siteProperty" && el.id === secretId) : undefined;
    if (secretVar && "value" in secretVar && typeof secretVar.value === "string" && secretVar.value.length > 0 && secretVar.value.length < 32) {
      issues.push(warning(element.id, "owasp-jwt-secret", `[OWASP A02] ${label}: JWT signing secret "${secretVar.name}" is shorter than 32 characters (256 bits).`));
    }
  }
  if (exposed && element.auth.type === "none") {
    const hasSecurityContext = context.elements.some(
      (el) =>
        (el.kind === "exposedService" && el.id !== element.id && el.auth.type !== "none") ||
        (el.kind === "serverAction" && el.nodes.some((n) => n.type === "crypto")),
    );
    if (hasSecurityContext) {
      issues.push(warning(element.id, "owasp-unprotected-service", `[OWASP A01] ${label} has Authentication set to None while this project uses authentication. Enable Authentication (Secure by Default) unless it is intentionally public.`));
    }
  }
  if (!exposed) {
    // An External Service is drawn as a flow, and its settings live in the one node that stands for its protocol.
    for (const problem of serviceValueProblems(element, context.environmentIds)) issues.push(error(element.id, `values:${problem}`, `${label}: ${problem}`));
    const holders = element.nodes.filter(isServiceNode);
    if (holders.length === 0) {
      issues.push(error(element.id, "node", `${label} needs a protocol node. Drag REST, gRPC or another protocol from the Toolbox into the flow.`));
    } else if (holders.length > 1) {
      issues.push(error(element.id, "node-many", `${label} can have only one protocol node.`));
    }
  }
  for (const operation of element.operations) {
    issues.push(...nameIssues(element, `Operation of ${element.name}`, operation.id, operation.name, names));
    const routeIssue = routeProblem(element.protocol, operation.route, exposed);
    if (routeIssue) issues.push(error(element.id, `${operation.id}:route`, `Operation "${operation.name}" ${routeIssue}`));
    if (!exposed) issues.push(...externalOperationIssues(element, operation));
    if (exposed) {
      // An exposed operation runs a Server Action or Workflow, whose inputs and outputs are its request and response.
      if (!context.actionIds.has(operation.actionId) && !context.workflowIds.has(operation.actionId)) {
        issues.push(error(element.id, `${operation.id}:action`, `Operation "${operation.name}" needs a Server Action or Workflow.`));
      } else if (element.auth.type === "action" && !operation.allowAnonymous && operation.actionId === element.auth.authActionId) {
        issues.push(error(element.id, `${operation.id}:auth-loop`, `Operation "${operation.name}" cannot use the service's Auth Action as its own protected handler.`));
      }
      const key = protocolOf(element.protocol).usesHttpMethod ? `${operation.httpMethod} ${operation.route}` : operation.route || operation.name;
      if (routes.has(key)) issues.push(error(element.id, `${operation.id}:route-used`, `${key} is already used in ${element.name}.`));
      routes.add(key);
    }
  }
  return issues;
};

/** Screens and blocks: their parameters, their address, what their lifecycle events run, their events, and their widgets. */
const uiRule: Rule = (element, context) => {
  if (element.kind !== "screen" && element.kind !== "block") return [];
  const label = `${ELEMENT_LABELS[element.kind]} "${element.name}"`;
  const issues: Issue[] = [];
  const seen = new Set<string>();
  for (const group of ["inputs", "locals"] as const) {
    for (const parameter of element[group]) {
      issues.push(...nameIssues(element, `Parameter of ${element.name}`, parameter.id, parameter.name, seen));
      // An input named by a path parameter of the address carries a basic value, so it is not held to the Structure rule.
      const inAddress = element.kind === "screen" && group === "inputs" && routeParams(element.route).some((entry) => entry.name === parameter.name);
      const problem = typeProblem(parameter, "logic", context, inAddress ? "field" : group === "locals" ? "local" : "parameter");
      if (problem) issues.push(error(element.id, `${parameter.id}:type`, `Parameter "${parameter.name}" of ${element.name} ${problem}`));
    }
  }
  if (element.kind === "screen") {
    const problem = screenRouteProblem(element.route);
    if (problem) issues.push(error(element.id, "route", `${label} ${problem}`));
    if (!problem) {
      for (const text of routeParamProblems(element.route, element.inputs)) issues.push(error(element.id, "route-param", `${label} ${text}`));
      const other = context.elements.find((entry): entry is ScreenElement => entry.kind === "screen" && entry.id !== element.id && !screenRouteProblem(entry.route) && routesCollide(entry.route, element.route));
      if (other) issues.push(error(element.id, "route-used", other.route.toLowerCase() === element.route.toLowerCase() ? `${label} has the address ${element.route}, which ${other.name} has too.` : `${label} has the address ${element.route}, which ${other.name} (${other.route}) matches too.`));
    }
  }
  const runnable = new Set([...context.clientActions].filter(([, owner]) => !owner || owner === element.id).map(([id]) => id));
  for (const [event, actionId] of Object.entries(element.handlers)) {
    const known = lifecycleFor(element.kind).find((entry) => entry.id === event);
    if (!known) issues.push(error(element.id, `handler:${event}`, `${label} has a handler for ${event}, which ${element.kind === "screen" ? "a screen" : "a block"} does not have.`));
    else if (!runnable.has(actionId)) issues.push(error(element.id, `handler:${event}`, `${label}: ${known.label} runs a Client Action that is gone.`));
  }
  if (element.kind === "block") {
    const names = new Set<string>();
    for (const event of element.events) {
      issues.push(...nameIssues(element, `Event of ${element.name}`, event.id, event.name, names));
      const params = new Set<string>();
      for (const parameter of event.params) {
        issues.push(...nameIssues(element, `Parameter of ${event.name}`, parameter.id, parameter.name, params));
        const problem = typeProblem(parameter, "logic", context, "parameter");
        if (problem) issues.push(error(element.id, `${parameter.id}:type`, `Parameter "${parameter.name}" of ${event.name} ${problem}`));
      }
    }
  }
  for (const problem of widgetProblems(element, context.elements)) {
    issues.push({ ...error(element.id, `widget:${problem.widgetId}:${problem.key}`, problem.message), nodeId: problem.widgetId });
  }
  return issues;
};

const BLACKBOX_FORBIDDEN_ASSERTIONS = new Set(["nodeExecuted", "nodeNotExecuted", "outputField"]);

const testSuiteRule: Rule = (element, context) => {
  if (element.kind !== "testSuite") return [];
  const issues: Issue[] = [];
  if (!element.name.trim()) {
    issues.push(error(element.id, "name", "Test suite needs a name."));
  }
  const target = context.elements.find((entry) => entry.id === element.targetId);
  if (!target) {
    issues.push(warning(element.id, "missing-target", `${element.name}: target element no longer exists.`));
    return issues;
  }
  if (target.kind === "exposedService" && element.operationId && !target.operations.some((op) => op.id === element.operationId)) {
    issues.push(warning(element.id, "missing-operation", `${element.name}: target operation no longer exists.`));
  }
  if (element.methodology === "blackbox") {
    const hasStubs = element.cases.some((c) => (c.stubs?.length ?? 0) > 0 || Boolean(c.dbStub));
    const hasWhiteboxAssertions = element.cases.some((c) => c.assertions.some((a) => BLACKBOX_FORBIDDEN_ASSERTIONS.has(a.kind)));
    if (hasStubs || hasWhiteboxAssertions) {
      issues.push(
        warning(
          element.id,
          "blackbox-violation",
          `${element.name}: black-box Handler tests should not stub internal calls or inspect internal nodes/outputs.`,
        ),
      );
    }
  }
  return issues;
};

const assetRule: Rule = (element) => {
  if (element.kind !== "asset") return [];
  const hasFile = Boolean(element.storageKey?.trim() || element.dataUrl?.trim());
  const url = (element.url ?? "").trim();
  if (!hasFile && !url) {
    return [error(element.id, "source", `Asset "${element.name}" needs an uploaded file or a URL.`)];
  }
  if (!hasFile && url && !/^https?:\/\//i.test(url)) {
    return [error(element.id, "url", `Asset "${element.name}" URL must start with https:// or http://.`)];
  }
  return [];
};

const RULES: readonly Rule[] = [
  attributeRule,
  structureRule,
  recordRule,
  variableRule,
  flowRule,
  uiRule,
  assetRule,
  timerRule,
  serviceRule,
  testSuiteRule,
];

/** `projects` is every project, so imported tables can be found. A project on its own has no imports to resolve. */
export function validateProject(
  project: Project,
  projects: readonly Project[] = [project],
  measuredSizes?: Readonly<Record<string, { width: number; height: number }>>,
  gridSize: number = DEFAULT_CANVAS_GRID_SIZE,
): Issue[] {
  const ids = (kind: ModelElement["kind"]) =>
    project.elements.filter((element) => element.kind === kind).map((element) => element.id);
  const entities = entitiesFor(project, projects);
  const context: Context = {
    // The components of the project's Design System are as good as its own: a screen may use them.
    elements: withDesignSystem(project, projects).elements,
    entities,
    entityIds: new Set(entities.map((entity) => entity.id)),
    actionIds: new Set(ids("serverAction")),
    workflowIds: new Set(ids("workflow")),
    repositoryIds: new Set(ids("repositoryAction")),
    serverVariableIds: new Set(ids("serverVariable")),
    structures: structuresFor(project, projects),
    environmentIds: new Set(ids("siteProperty")),
    project,
    projects,
    clientActions: new Map(project.elements.flatMap((element) => (element.kind === "clientAction" ? [[element.id, element.ownerId] as const] : []))),
    clientVariableIds: new Set([...ids("clientVariable"), ...ids("sessionVariable")]),
    screenIds: new Set(ids("screen")),
    calls: actionCalls(project.elements),
  };
  const seen = new Map<string, Set<string>>();
  const issues: Issue[] = [...importProblems(project, projects), ...serviceImportProblems(project, projects)].map((message, index) =>
    error(project.id, `import:${index}`, message),
  );

  for (const element of project.elements) {
    const scopeKey =
      element.kind === "entity" && supportsSchemas(project)
        ? `entity:${entitySchema(element, project).toLowerCase()}`
        : element.kind;
    const names = seen.get(scopeKey) ?? new Set<string>();
    seen.set(scopeKey, names);
    if (element.kind !== "testSuite") {
      issues.push(...nameIssues(element, ELEMENT_LABELS[element.kind], "name", element.name, names));
    }
    for (const rule of RULES) issues.push(...rule(element, context));
  }

  const cycles = analyzeDatabaseCycles(project);
  const entityById = new Map(
    project.elements
      .filter((element): element is EntityElement => element.kind === "entity")
      .map((element) => [element.id, element]),
  );
  const diagramId = project.elements.find((element) => element.kind === "entityDiagram")?.id;

  for (const cycle of cycles.mandatoryTableCycles) {
    if (cycle.entityIds.length === 1) {
      const table = entityById.get(cycle.entityIds[0]);
      const col = table?.attributes.find((attr) => attr.id === cycle.attributeIds[0]);
      issues.push(
        error(
          cycle.entityIds[0],
          `${cycle.attributeIds[0]}:self`,
          `Column "${col?.name ?? "Id"}" of ${table?.name ?? cycle.labels[0]} points to its own table and is required, so the first row can never be created. Make it optional.`,
        ),
      );
    } else {
      const chain = [...cycle.labels, cycle.labels[0]].join(" → ");
      issues.push(
        error(
          cycle.entityIds[0],
          `cycle:mandatory:${cycle.entityIds.join(">")}`,
          `Circular required reference: ${chain}. Rows cannot be inserted while every link in the loop is required; make at least one column optional or redesign the relationship.`,
        ),
      );
    }
  }

  for (const cycle of cycles.optionalTableCycles) {
    const chain = [...cycle.labels, cycle.labels[0]].join(" → ");
    issues.push(
      warning(
        cycle.entityIds[0],
        `cycle:optional:${cycle.entityIds.join(">")}`,
        `Circular table reference: ${chain}. Consider removing the loop to simplify inserts, deletes, and backups.`,
      ),
    );
  }

  for (const cycle of cycles.schemaCycles) {
    const chain = [...cycle.schemas, cycle.schemas[0]].join(" → ");
    const targetId =
      diagramId ??
      project.elements.find((element) => element.kind === "entity" && entitySchema(element, project) === cycle.schemas[0])?.id ??
      project.id;
    issues.push({
      ...warning(
        targetId,
        `schema-cycle:${cycle.schemas.join(">")}`,
        `Circular schema dependency: ${chain}. Schema dependencies should flow one way; consider moving a table or decoupling the schemas.`,
      ),
      ...(diagramId ? { diagramScope: OVERVIEW_SCOPE } : {}),
    });
  }

  for (const { diagramId: targetDiagramId, scope, occluded } of findDiagramOcclusions(project, measuredSizes, gridSize)) {
    for (const entry of occluded) {
      issues.push({
        ...warning(
          targetDiagramId,
          `diagram-overlap:${scope ?? "main"}:${entry.edgeId}`,
          scope
            ? `Diagram "${scope}": ${entry.label} line passes behind ${entry.blockedBy.join(", ")}. Drag the line or use Auto-layout.`
            : `Diagram: ${entry.label} line passes behind ${entry.blockedBy.join(", ")}. Drag the line or use Auto-layout.`,
        ),
        ...(scope ? { diagramScope: scope } : {}),
      });
    }
  }

  const firstWorkflow = project.elements.find((element) => element.kind === "workflow");
  if (firstWorkflow && !project.redis?.enabled) {
    issues.push({
      id: "project:redis-required",
      severity: "error",
      message: "Workflows require Redis for durable queues and SLA timers. Enable Redis in Project Settings.",
      elementId: firstWorkflow.id,
    });
  }

  return issues;
}
