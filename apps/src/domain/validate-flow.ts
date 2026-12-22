import { HTTP_STATUSES, needsLocation, readValidationErrors, supportsValidationErrors, validValidationErrors } from "./http-status";
import { entityActions } from "./attributes";
import { isCryptoOperation, isPasswordAlgorithm } from "./crypto";
import { compileRawSql, isValidIdent, readAggregateFilters, readAggregateJoins, readAggregateMetrics, readAggregateSorts, readSqlParams, sqlSecurityWarnings } from "./query";
import { isLogSeverity, readLogAttributes, validLogAttributes } from "./flow-telemetry";
import { NODE_DEFS,  callsReach,  portsOf, reachableNodeIds, readCases } from "./flow";
import { findFlowLayoutIssues } from "./flow-layout";
import { layerOf,  typeProblem } from "./types";
import { operationTarget } from "./service-imports";
import { cookieProblems, readCookies } from "./cookies";
import { laterProblems } from "./later";
import { routeParams } from "./route-path";
import { approvalProblems, waitProblems } from "./workflows";
import {
    type FlowElement, type FlowKind, type NodeType,
  isFlowElement } from "./model";
import {  error, identifierIssue, nameIssues, warning,  type Issue, type Rule } from "./validate";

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

export const flowRule: Rule = (element, context) => {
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
    if (node.type === "navigate" && context.screenIds.has(node.props.screenId ?? "")) {
      const target = context.elements.find((element) => element.kind === "screen" && element.id === node.props.screenId);
      if (target?.kind === "screen") {
        for (const param of routeParams(target.route)) {
          const input = target.inputs.find((entry) => entry.name === param.name);
          if (input && !(node.props[`in:${input.id}`] ?? "").trim()) {
            issues.push(nodeError(action, node.id, `route-param:${param.name}`, `${where} goes to ${target.name} (${target.route}) and needs a value for ":${param.name}".`));
          }
        }
      }
    }
    if (node.type === "feedbackMessage" && !node.props.message?.trim()) {
      issues.push(nodeError(action, node.id, "message", `${where} needs a message.`));
    }
    if (node.type === "switch") {
      const cases = readCases(node.props ?? {});
      if (cases.length === 0) issues.push(nodeError(action, node.id, "cases", `${where} needs at least one case.`));
      else if (cases.some((entry) => !String(entry?.condition ?? "").trim())) issues.push(nodeError(action, node.id, "case-condition", `${where} needs a condition for each case.`));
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
      for (const j of readAggregateJoins(node.props ?? {})) {
        if (!j.entityId || !context.entityIds.has(j.entityId)) {
          issues.push(nodeError(action, node.id, `agg-join:${j.id}`, `${where}: join needs a valid table.`));
        }
        if (!String(j?.onLeft ?? "").trim() || !String(j?.onRight ?? "").trim()) {
          issues.push(nodeError(action, node.id, `agg-join-on:${j.id}`, `${where}: join needs both left and right ON columns.`));
        }
      }
      for (const f of readAggregateFilters(node.props ?? {})) {
        if (!String(f?.column ?? "").trim()) {
          issues.push(nodeError(action, node.id, `agg-filter-col:${f.id}`, `${where}: filter needs a column name.`));
        }
        if (f.op !== "IS NULL" && f.op !== "IS NOT NULL" && !String(f?.valueExpr ?? "").trim()) {
          issues.push(nodeError(action, node.id, `agg-filter-val:${f.id}`, `${where}: filter on "${f.column || "?"}" needs a value expression.`));
        }
      }
      for (const m of readAggregateMetrics(node.props ?? {})) {
        if (!String(m?.column ?? "").trim() || !String(m?.alias ?? "").trim()) {
          issues.push(nodeError(action, node.id, `agg-metric:${m.id}`, `${where}: aggregation needs a column and output alias.`));
        }
      }
      for (const s of readAggregateSorts(node.props ?? {})) {
        if (!String(s?.column ?? "").trim()) {
          issues.push(nodeError(action, node.id, `agg-sort:${s.id}`, `${where}: sort needs a column name.`));
        }
      }
    }
    if (node.type === "sql") {
      const sqlText = String(node.props?.sql ?? "").trim();
      if (!sqlText) {
        issues.push(nodeError(action, node.id, "sql-empty", `${where} needs a SQL query.`));
      } else {
        const declared = readSqlParams(node.props ?? {});
        const compiled = compileRawSql(sqlText, declared, "postgres");
        if (compiled.missingParams.length > 0) {
          issues.push(nodeError(action, node.id, "sql-params", `${where} references @${compiled.missingParams.join(", @")} without parameter bindings.`));
        }
        for (const p of declared) {
          if (String(p?.name ?? "").trim() && !String(p?.valueExpr ?? "").trim()) {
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
      const assignments = Array.isArray(node.assignments) ? node.assignments : [];
      const incomplete =
        assignments.length === 0 ||
        assignments.some((a) => !parameterIds.has(a.variableId) || !String(a?.value ?? "").trim());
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

