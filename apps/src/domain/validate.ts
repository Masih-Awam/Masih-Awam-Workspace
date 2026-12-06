import { HTTP_STATUSES, needsLocation, readValidationErrors, supportsValidationErrors, validValidationErrors } from "./http-status";
import { entityActions } from "./attributes";
import { isCryptoOperation, isPasswordAlgorithm } from "./crypto";
import { compileRawSql, isValidIdent, readAggregateFilters, readAggregateJoins, readAggregateMetrics, readAggregateSorts, readSqlParams, sqlSecurityWarnings } from "./query";
import { isLogSeverity, readLogAttributes, validLogAttributes } from "./flow-telemetry";
import { validateDefaultValue } from "./default-value";
import { NODE_DEFS, actionCalls, callsReach, isServiceNode, portsOf, reachableNodeIds, readCases } from "./flow";
import { findFlowLayoutIssues } from "./flow-layout";
import { containsItself, layerOf, mixesSources, typeProblem } from "./types";
import { addressProblem, authProblems, pathNames, protocolOf, protocolProblem, routeProblem, sendsBody, serviceValueProblems, tlsProblems } from "./services";
import { cookieProblems, readCookies } from "./cookies";
import { laterProblems } from "./later";
import { approvalProblems, waitProblems } from "./workflows";
import { lifecycleFor, screenRouteProblem } from "./ui";
import { withDesignSystem } from "./design-system";
import { widgetProblems } from "./widgets";
import { scheduleProblem } from "./timers";
import {
  ELEMENT_LABELS,
  type Attribute,
  type EntityElement,
  type ModelElement,
  type FlowElement,
  type StructureElement,
  type ExternalServiceElement,
  type FlowKind,
  type ServiceOperation,
  type NodeType,
  isFlowElement,
  isVariableKind,
  type VariableElement,
} from "./model";
import type { Project } from "./project";
import { DEFAULT_CANVAS_GRID_SIZE } from "./canvas-grid";
import { entitySchema, supportsSchemas } from "./database";
import { analyzeDatabaseCycles } from "./db-cycles";
import { OVERVIEW_SCOPE } from "./diagram";
import { findDiagramOcclusions } from "./diagram-routing";
import { entitiesFor, importProblems } from "./sharing";
import { operationTarget, serviceImportProblems, structuresFor } from "./service-imports";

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

interface Context {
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

type Rule = (element: ModelElement, context: Context) => Issue[];

function error(elementId: string, key: string, message: string): Issue {
  return { id: `${elementId}:${key}`, severity: "error", message, elementId };
}

function warning(elementId: string, key: string, message: string): Issue {
  return { id: `${elementId}:${key}`, severity: "warning", message, elementId };
}

function nameIssues(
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

function defaultIssue(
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

function identifierIssue(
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
  // A Server or Client Variable is a structure; an Environment is a basic value, so it has no structure to check.
  const problem = element.kind === "siteProperty" ? null : typeProblem(variable, "logic", context, "variable");
  return [
    ...identifierIssue(element, "target", label, variable, context),
    ...(problem ? [error(element.id, "type", `${label} ${problem}`)] : []),
    ...valueIssue(variable, label),
  ];
};

/** Why a node is refused in a kind of action, so the message tells where it belongs. */
const LAYER_MESSAGES: Partial<Record<NodeType, Partial<Record<FlowKind, string>>>> = {
  entityAction: {
    serverAction: "Table Actions belong in a Repository Action, not a Server Action. Run a Repository Action instead.",
    workflow: "Table Actions belong in a Repository Action, not a Workflow. Run a Server Action instead.",
    externalService: "An External Service cannot reach tables. Table Actions belong in a Repository Action.",
  },
  runServerAction: { repositoryAction: "A Repository Action cannot run a Server Action." },
  callExternalService: {
    serverAction: "External services are called from a Repository Action, not a Server Action. Run a Repository Action instead.",
    workflow: "External services are called from a Repository Action, not a Workflow. Run a Server Action instead.",
  },
  runRepositoryAction: {
    repositoryAction: "A Repository Action cannot run another Repository Action.",
    workflow: "Workflows cannot call Repository Actions directly. Run a Server Action instead.",
  },
  wait: {
    serverAction: "Wait belongs in a Workflow, not a Server Action.",
    repositoryAction: "Wait belongs in a Workflow, not a Repository Action.",
    clientAction: "Wait belongs in a Workflow, not a Client Action.",
    externalService: "Wait belongs in a Workflow, not an External Service.",
  },
  humanApproval: {
    serverAction: "Approval belongs in a Workflow, not a Server Action.",
    repositoryAction: "Approval belongs in a Workflow, not a Repository Action.",
    clientAction: "Approval belongs in a Workflow, not a Client Action.",
    externalService: "Approval belongs in a Workflow, not an External Service.",
  },
  runLater: {
    repositoryAction: "Scheduling follow-up work is business logic. Run Later belongs in a Server Action.",
    externalService: "Scheduling follow-up work is business logic. Run Later belongs in a Server Action.",
  },
  checkRole: {
    repositoryAction: "Who may do something is business logic. Check the role in a Server Action.",
    externalService: "Who may do something is business logic. Check the role in a Server Action.",
  },
};

function nodeError(action: FlowElement, nodeId: string, key: string, message: string): Issue {
  return { ...error(action.id, `${nodeId}:${key}`, message), nodeId };
}

const flowRule: Rule = (element, context) => {
  if (!isFlowElement(element)) return [];
  const action = element;
  const issues: Issue[] = [];
  const seen = new Set<string>();
  for (const group of ["inputs", "outputs", "locals"] as const) {
    for (const parameter of action[group]) {
      issues.push(...nameIssues(action, `Parameter of ${action.name}`, parameter.id, parameter.name, seen));
      const label = `Parameter "${parameter.name}" of ${action.name}`;
      issues.push(...identifierIssue(action, parameter.id, label, parameter, context));
      const problem = typeProblem(parameter, layerOf(action) ?? "logic", context, group === "locals" ? "local" : "parameter");
      if (problem) issues.push(error(action.id, `${parameter.id}:type`, `${label} ${problem}`));
    }
  }

  if (action.kind !== "serverAction" && action.kind !== "clientAction" && action.kind !== "workflow") {
    const handlers = action.nodes.filter((node) => node.type === "exceptionHandler");
    const raises = action.nodes.filter((node) => node.type === "raiseException");
    if (handlers.length !== 1 || raises.length !== 1) {
      issues.push(error(action.id, "repository-exception-handler", `${action.name} needs exactly one Exception Handler and one Raise Exception.`));
    } else {
      const [handler] = handlers;
      const [raise] = raises;
      const outgoing = action.edges.filter((edge) => edge.from === handler.id);
      if (outgoing.length !== 1 || outgoing[0].to !== raise.id || outgoing[0].port !== "out" || action.edges.some((edge) => edge.from === raise.id)) {
        issues.push(nodeError(action, handler.id, "exception-path", `${handler.name} in ${action.name} must connect directly to Raise Exception.`));
      }
      // It is where a failure starts, so nothing comes before it. Other nodes may go to Raise Exception instead.
      if (action.edges.some((edge) => edge.to === handler.id)) {
        issues.push(nodeError(action, handler.id, "exception-entry", `${handler.name} in ${action.name} starts on its own, so nothing can lead into it. Lead to Raise Exception instead.`));
      }
    }
  }

  const reachable = reachableNodeIds(action);
  // An Assign node may write to the action's own variables or to a Server Variable defined once for all.
  const owner = action.kind === "clientAction" && action.ownerId ? context.elements.find((element) => element.id === action.ownerId) : undefined;
  if (action.kind === "clientAction" && action.ownerId && owner?.kind !== "screen" && owner?.kind !== "block") {
    issues.push(error(action.id, "owner", `${action.name} belongs to a screen or block that is gone.`));
  }
  const ownerLocals = owner?.kind === "screen" || owner?.kind === "block" ? owner.locals : [];
  // In the browser an Assign writes to the Client Variables and to what its screen or block keeps; on the server, to the Server Variables.
  const parameterIds = new Set([
    ...[...action.outputs, ...action.locals].map((parameter) => parameter.id),
    ...(action.kind === "clientAction" ? [...context.clientVariableIds, ...ownerLocals.map((parameter) => parameter.id)] : context.serverVariableIds),
  ]);
  for (const node of action.nodes) {
    const def = NODE_DEFS[node.type];
    const where = `${node.name} in ${action.name}`;
    // Checked before reachability: a node in the wrong kind of action is wrong wherever it sits.
    if (!def.layers.includes(action.kind)) {
      issues.push(nodeError(action, node.id, "layer", LAYER_MESSAGES[node.type]?.[action.kind] ?? `${where} is not allowed here.`));
    }
    if (node.type === "comment") continue;
    if (!reachable.has(node.id)) {
      issues.push({
        id: `${action.id}:${node.id}:orphan`,
        severity: "warning",
        message: `${node.name} in ${action.name} is not connected to the flow.`,
        elementId: action.id,
        nodeId: node.id,
      });
      continue;
    }
    if (node.type === "exceptionHandler") continue;
    for (const port of portsOf(node)) {
      if (!action.edges.some((edge) => edge.from === node.id && edge.port === port)) {
        issues.push(
          nodeError(action, node.id, `open:${port}`, `${node.name} in ${action.name} does not lead to an End.`),
        );
        break;
      }
    }
    if (node.type === "if" && !node.props.condition?.trim()) {
      issues.push(nodeError(action, node.id, "condition", `${where} needs a condition.`));
    }
    if (node.type === "forEach" && !node.props.source?.trim()) {
      issues.push(nodeError(action, node.id, "source", `${where} needs a record list.`));
    }
    if (node.type === "runServerAction" && action.kind === "clientAction" && context.project.kind === "frontend") {
      issues.push(nodeError(action, node.id, "frontend-server", `${where} cannot run a Server Action: a frontend reaches the backend through a service. Use Call Service Operation instead.`));
    } else if (node.type === "runServerAction") {
      const target = node.props.actionId;
      if (!target || !context.actionIds.has(target) || target === action.id) {
        issues.push(nodeError(action, node.id, "action", `${where} needs another Server Action to run.`));
      } else if (callsReach(context.calls, target, action.id)) {
        // Logic flows one way. A call that comes back to where it started is a cycle.
        const callee = context.elements.find((element) => element.id === target)?.name ?? "it";
        issues.push(nodeError(action, node.id, "cycle", `${where} would make ${action.name} run itself again through ${callee}. Logic must flow one way.`));
      }
    }
    if (node.type === "runClientAction") {
      const target = node.props.actionId ?? "";
      // Another screen's own action is out of reach: only a shared one, or one of this action's own screen or block.
      const reachable = context.clientActions.has(target) && (!context.clientActions.get(target) || context.clientActions.get(target) === (action.kind === "clientAction" ? action.ownerId : undefined));
      if (!reachable || target === action.id) {
        issues.push(nodeError(action, node.id, "client-action", `${where} needs another Client Action to run.`));
      } else if (callsReach(context.calls, target, action.id)) {
        const callee = context.elements.find((element) => element.id === target)?.name ?? "it";
        issues.push(nodeError(action, node.id, "cycle", `${where} would make ${action.name} run itself again through ${callee}. Logic must flow one way.`));
      }
    }
    if (node.type === "triggerEvent") {
      const block = owner?.kind === "block" ? owner : undefined;
      if (!block) issues.push(nodeError(action, node.id, "trigger-owner", `${where} only works in an action of a block.`));
      else if (!block.events.some((event) => event.id === node.props.eventId)) issues.push(nodeError(action, node.id, "trigger-event", `${where} needs one of the events of ${block.name}.`));
    }
    if (node.type === "navigate" && !context.screenIds.has(node.props.screenId ?? "")) {
      issues.push(nodeError(action, node.id, "screen", `${where} needs a screen to go to.`));
    }
    if (node.type === "feedbackMessage" && !node.props.message?.trim()) {
      issues.push(nodeError(action, node.id, "message", `${where} needs a message.`));
    }
    if (node.type === "switch") {
      const cases = readCases(node.props);
      if (cases.length === 0) issues.push(nodeError(action, node.id, "cases", `${where} needs at least one case.`));
      else if (cases.some((entry) => !entry.condition.trim())) issues.push(nodeError(action, node.id, "case-condition", `${where} needs a condition for each case.`));
    }
    if (node.type === "callServiceOperation" && !operationTarget(context.project, context.projects, node.props.serviceId, node.props.operationId)) {
      issues.push(nodeError(action, node.id, "service-operation", `${where} needs a service and one of its operations.`));
    }
    if (node.type === "runLater") {
      if (!context.actionIds.has(node.props.actionId ?? "")) issues.push(nodeError(action, node.id, "later-action", `${where} needs a Server Action to run later.`));
      for (const problem of laterProblems(node.props)) issues.push(nodeError(action, node.id, `later:${problem}`, `${where}: ${problem}`));
    }
    if (node.type === "wait") {
      for (const problem of waitProblems(node.props)) issues.push(nodeError(action, node.id, `wait:${problem}`, `${where}: ${problem}`));
    }
    if (node.type === "humanApproval") {
      if (!context.elements.some((element) => element.kind === "role" && element.id === node.props.roleId)) {
        issues.push(nodeError(action, node.id, "approval-role", `${where} needs an approver role.`));
      }
      for (const problem of approvalProblems(node.props)) issues.push(nodeError(action, node.id, `approval:${problem}`, `${where}: ${problem}`));
    }
    if (node.type === "startWorkflow") {
      const target = node.props.workflowId;
      if (!target || !context.workflowIds.has(target) || target === action.id) {
        issues.push(nodeError(action, node.id, "workflow", `${where} needs a Workflow to start.`));
      } else if (callsReach(context.calls, target, action.id)) {
        const callee = context.elements.find((element) => element.id === target)?.name ?? "it";
        issues.push(nodeError(action, node.id, "cycle", `${where} would make ${action.name} start itself again through ${callee}.`));
      }
    }
    if (node.type === "checkRole" && !context.elements.some((element) => element.kind === "role" && element.id === node.props.roleId)) {
      issues.push(nodeError(action, node.id, "role", `${where} needs a role to check.`));
    }
    if (node.type === "crypto") {
      const op = node.props.operation ?? "";
      if (!isCryptoOperation(op)) {
        issues.push(nodeError(action, node.id, "crypto-op", `${where} needs a crypto operation.`));
      } else {
        if (op === "HashPassword" && node.props.algorithm && !isPasswordAlgorithm(node.props.algorithm)) {
          issues.push(nodeError(action, node.id, "crypto-alg", `${where} has an unsupported password hashing algorithm.`));
        }
        if (op !== "GenerateToken" && !node.props.input?.trim()) {
          issues.push(nodeError(action, node.id, "crypto-input", `${where} needs an input value.`));
        }
        if (op === "VerifyPassword" && !node.props.hash?.trim()) {
          issues.push(nodeError(action, node.id, "crypto-hash", `${where} needs the stored password hash to verify against.`));
        }
        if (op === "SignJWT" || op === "VerifyJWT") {
          const envId = node.props.secretEnvId ?? "";
          if (!envId || !context.environmentIds.has(envId)) {
            issues.push(nodeError(action, node.id, "crypto-secret", `${where} needs an Environment variable for the JWT signing secret.`));
          } else {
            const secretVar = context.elements.find((el) => el.kind === "siteProperty" && el.id === envId);
            if (secretVar && "value" in secretVar && typeof secretVar.value === "string" && secretVar.value.length > 0 && secretVar.value.length < 32) {
              issues.push(warning(action.id, `owasp-jwt-secret:${node.id}`, `[OWASP A02] ${where}: JWT signing secret "${secretVar.name}" is shorter than 32 characters (256 bits).`));
            }
          }
        }
        if (op === "SignJWT" && node.props.expiresIn?.trim()) {
          if (!/^\d+$/.test(node.props.expiresIn.trim()) || Number(node.props.expiresIn.trim()) <= 0) {
            issues.push(nodeError(action, node.id, "crypto-exp", `${where} needs Expires in (s) to be a positive whole number.`));
          }
        }
      }
    }
    if (node.type === "runRepositoryAction") {
      const target = node.props.actionId;
      if (!target || !context.repositoryIds.has(target)) {
        issues.push(nodeError(action, node.id, "repository", `${where} needs a Repository Action to run.`));
      }
    }
    if (node.type === "callExternalService") {
      const service = context.elements.find((element) => element.id === node.props.serviceId);
      const found = service?.kind === "externalService" && service.operations.some((operation) => operation.id === node.props.operationId);
      if (!found) issues.push(nodeError(action, node.id, "service", `${where} needs an external service and one of its operations.`));
      else if (service.id === action.id) issues.push(nodeError(action, node.id, "self", `${where} would call ${action.name} from itself.`));
    }
    if (node.type === "entityAction") {
      if (!node.props.entityId || !context.entityIds.has(node.props.entityId)) {
        issues.push(nodeError(action, node.id, "entity", `${where} needs a table.`));
      }
      const table = context.entities.find((entity) => entity.id === node.props.entityId);
      const chosen = node.props.action ?? "";
      if (chosen === "") {
        issues.push(nodeError(action, node.id, "entityAction", `${where} needs an action.`));
      } else if (table && !entityActions(table).includes(chosen)) {
        issues.push(
          nodeError(action, node.id, "entityAction", `${where} uses ${chosen}, which ${table.name} does not support.`),
        );
      }
    }
    if (node.type === "aggregate") {
      if (!node.props.entityId || !context.entityIds.has(node.props.entityId)) {
        issues.push(nodeError(action, node.id, "agg-entity", `${where} needs a primary table.`));
      }
      if (node.props.alias?.trim() && !isValidIdent(node.props.alias)) {
        issues.push(nodeError(action, node.id, "agg-alias", `${where} needs a valid SQL alias (letters, numbers, underscores).`));
      }
      for (const j of readAggregateJoins(node.props)) {
        if (!j.entityId || !context.entityIds.has(j.entityId)) {
          issues.push(nodeError(action, node.id, `agg-join:${j.id}`, `${where}: join needs a valid table.`));
        }
        if (!j.onLeft.trim() || !j.onRight.trim()) {
          issues.push(nodeError(action, node.id, `agg-join-on:${j.id}`, `${where}: join needs both left and right ON columns.`));
        }
      }
      for (const f of readAggregateFilters(node.props)) {
        if (!f.column.trim()) {
          issues.push(nodeError(action, node.id, `agg-filter-col:${f.id}`, `${where}: filter needs a column name.`));
        }
        if (f.op !== "IS NULL" && f.op !== "IS NOT NULL" && !f.valueExpr.trim()) {
          issues.push(nodeError(action, node.id, `agg-filter-val:${f.id}`, `${where}: filter on "${f.column || "?"}" needs a value expression.`));
        }
      }
      for (const m of readAggregateMetrics(node.props)) {
        if (!m.column.trim() || !m.alias.trim()) {
          issues.push(nodeError(action, node.id, `agg-metric:${m.id}`, `${where}: aggregation needs a column and output alias.`));
        }
      }
      for (const s of readAggregateSorts(node.props)) {
        if (!s.column.trim()) {
          issues.push(nodeError(action, node.id, `agg-sort:${s.id}`, `${where}: sort needs a column name.`));
        }
      }
    }
    if (node.type === "sql") {
      const sqlText = node.props.sql?.trim() ?? "";
      if (!sqlText) {
        issues.push(nodeError(action, node.id, "sql-empty", `${where} needs a SQL query.`));
      } else {
        const declared = readSqlParams(node.props);
        const compiled = compileRawSql(sqlText, declared, "postgres");
        if (compiled.missingParams.length > 0) {
          issues.push(nodeError(action, node.id, "sql-params", `${where} references @${compiled.missingParams.join(", @")} without parameter bindings.`));
        }
        for (const p of declared) {
          if (p.name.trim() && !p.valueExpr.trim()) {
            issues.push(nodeError(action, node.id, `sql-param-val:${p.id}`, `${where}: parameter "@${p.name}" needs a value expression.`));
          }
        }
        for (const secMsg of sqlSecurityWarnings(sqlText, node.props.readOnly !== "false")) {
          issues.push(warning(action.id, `owasp-sql:${node.id}:${secMsg}`, `${where}: ${secMsg}`));
        }
      }
    }
    if (node.type === "forEach" && (action.kind === "repositoryAction" || action.kind === "serverAction")) {
      const eachEdges = action.edges.filter((edge) => edge.from === node.id && edge.port === "each");
      const visited = new Set<string>();
      const queue = eachEdges.map((edge) => edge.to);
      while (queue.length > 0) {
        const curId = queue.shift()!;
        if (curId === node.id || visited.has(curId)) continue;
        visited.add(curId);
        const curNode = action.nodes.find((entry) => entry.id === curId);
        if (!curNode) continue;
        if (
          curNode.type === "entityAction" ||
          curNode.type === "aggregate" ||
          curNode.type === "sql" ||
          curNode.type === "runRepositoryAction"
        ) {
          issues.push(
            warning(
              action.id,
              `nplus1:${node.id}:${curNode.id}`,
              `${action.name}: Possible N+1 query — "${curNode.name}" runs inside loop "${node.name}". Use an Aggregate with JOIN or a SQL node with IN / batching instead.`,
            ),
          );
        }
        for (const edge of action.edges) {
          if (edge.from === curId && !visited.has(edge.to) && edge.to !== node.id) {
            queue.push(edge.to);
          }
        }
      }
    }
    if (node.type === "jsonSerialize") {
      const readable = [...action.inputs, ...action.outputs, ...action.locals];
      if (!readable.some((parameter) => parameter.id === node.props.data)) {
        issues.push(nodeError(action, node.id, "data", `${where} needs the variable to turn into JSON.`));
      }
    }
    if (node.type === "jsonDeserialize") {
      if (!node.props.json?.trim()) issues.push(nodeError(action, node.id, "json", `${where} needs the JSON text to read.`));
      // An input is only read, so the result goes into an output or a local variable.
      if (![...action.outputs, ...action.locals].some((parameter) => parameter.id === node.props.target)) {
        issues.push(nodeError(action, node.id, "target", `${where} needs an output or local variable to put the data in.`));
      }
    }
    if (node.type === "log") {
      if (node.props.severity && !isLogSeverity(node.props.severity)) {
        issues.push(nodeError(action, node.id, "log-severity", `${where} needs a valid log severity.`));
      }
      const attributes = readLogAttributes(node.props.attributes);
      if (!attributes || !validLogAttributes(attributes)) {
        issues.push(nodeError(action, node.id, "log-attributes", `${where} needs a unique name and a value for each log attribute.`));
      }
    }
    if (node.type === "httpResponse" || node.type === "httpInformational") {
      const status = Number(node.props.status);
      const valid = !!HTTP_STATUSES[status] && (node.type === "httpResponse" ? status >= 200 && status < 400 : status >= 100 && status < 200);
      if (!valid) issues.push(nodeError(action, node.id, "status", `${where} needs a valid HTTP status.`));
      if (node.type === "httpResponse" && needsLocation(status) && !node.props.location?.trim()) issues.push(nodeError(action, node.id, "location", `${where} needs a Location for this redirect.`));
      if (node.type === "httpResponse") {
        const cookies = readCookies(node.props.cookies);
        if (!cookies) issues.push(nodeError(action, node.id, "cookies", `${where} has cookies that cannot be read.`));
        else {
          for (const problem of cookieProblems(cookies)) issues.push(nodeError(action, node.id, `cookie:${problem}`, `${where}: ${problem}`));
          for (const cookie of cookies) {
            if (/session|token|auth|jwt|sid/i.test(cookie.name) && (!cookie.httpOnly || !cookie.secure)) {
              issues.push(warning(action.id, `owasp-cookie:${node.id}:${cookie.name}`, `[OWASP A02] ${where}: auth cookie "${cookie.name}" should enable both HttpOnly and Secure.`));
            }
          }
        }
      }
    }
    if (node.type === "raiseException" && action.kind === "serverAction") {
      const status = Number(node.props.status || 400);
      if (status < 400 || status >= 500 || !HTTP_STATUSES[status]) issues.push(nodeError(action, node.id, "status", `${where} needs a valid 4xx exception status.`));
      if (supportsValidationErrors(status)) {
        const errors = readValidationErrors(node.props.validationErrors);
        if (!errors || !validValidationErrors(errors)) issues.push(nodeError(action, node.id, "validationErrors", `${where} needs a valid JSON Pointer and message for each field error.`));
      }
      if (status === 401 && !(node.props.challenge ?? "Bearer").trim()) issues.push(nodeError(action, node.id, "challenge", `${where} needs a WWW-Authenticate challenge.`));
    }
    if (node.type === "assign") {
      const incomplete =
        node.assignments.length === 0 ||
        node.assignments.some((a) => !parameterIds.has(a.variableId) || !a.value.trim());
      if (incomplete) {
        issues.push(nodeError(action, node.id, "assign", `${where} needs a variable and a value for each assignment.`));
      }
    }
  }
  for (const layoutIssue of findFlowLayoutIssues(action)) {
    issues.push({
      ...warning(action.id, layoutIssue.key, layoutIssue.message),
      nodeId: layoutIssue.nodeId,
    });
  }
  return issues;
};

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
      const problem = typeProblem(parameter, "logic", context, group === "locals" ? "local" : "parameter");
      if (problem) issues.push(error(element.id, `${parameter.id}:type`, `Parameter "${parameter.name}" of ${element.name} ${problem}`));
    }
  }
  if (element.kind === "screen") {
    const problem = screenRouteProblem(element.route);
    if (problem) issues.push(error(element.id, "route", `${label} ${problem}`));
    const other = context.elements.find((entry) => entry.kind === "screen" && entry.id !== element.id && entry.route.toLowerCase() === element.route.toLowerCase());
    if (!problem && other) issues.push(error(element.id, "route-used", `${label} has the address ${element.route}, which ${other.name} has too.`));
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
  for (const problem of widgetProblems(element, context.elements, context.project.kind)) {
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
