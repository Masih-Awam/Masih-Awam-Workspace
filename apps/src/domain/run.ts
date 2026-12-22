import { asText, evaluate, truthy, type Scope } from "./expression";
import { type SpanKind } from "./profiler";
import { cookieProblems, readCookies, setCookieHeader } from "./cookies";
import { formatSeconds, laterProblems, laterWaitSeconds, nextAttempt, readLater } from "./later";
import { approvalProblems, formatWorkflowDuration, readApproval, readWait, waitProblems, workflowUnitSeconds } from "./workflows";
import { casePort, isServiceNode, portLabel, readCases } from "./flow";
import { errorType, isLogSeverity, readLogAttributes, type FlowSpan, type SpanOutcome, type TelemetryAttributes } from "./flow-telemetry";
import type { ExternalServiceElement, FlowElement, FlowNode, Parameter, ServerLogicElement, ServiceOperation, VariableElement } from "./model";
import type { Project } from "./project";
import { routeParams, routeValueProblem } from "./route-path";
import { protocolOf } from "./services";
import { RunError, UpstreamError } from "./transports";
import { structuresFor } from "./service-imports";
import { HTTP_STATUSES, forbidsBody, needsLocation, readValidationErrors, supportsValidationErrors, validValidationErrors } from "./http-status";
import {
  actionAttributes, defaultOf, failedResponse, failureType, fromJson, MAX_DEPTH, MAX_SCHEDULED_RUNS, MAX_STEPS, startingValue,
  redactOutputValue, redactSensitive, repositoryFailure, RepositoryFailure, setField, SimulatedResponse, toInputMap,
  type RunLevel, type RunOptions,
} from "./run-types";
import { executeCallServiceOperation, executeServiceCall } from "./run-service";
import { executeAggregateNode, executeCryptoNode, executeEntityActionNode, executeSqlNode } from "./run-data-nodes";

export * from "./run-types";

export async function runFlow(project: Project, action: FlowElement, options: RunOptions): Promise<boolean> {
  const projects = options.projects ?? [project];
  const structures = structuresFor(project, projects);
  const assignedRoles = new Set(options.roleIds);
  const emit = (level: RunLevel, text: string, depth: number, detail?: string) => options.onLine({ level, text, depth, ...(detail ? { detail } : {}) });
  const doFetch = options.fetch ?? ((...args: Parameters<typeof fetch>) => globalThis.fetch(...args));
  let steps = 0;
  let informationalSent = false;
  const executedNodes: string[] = [];
  const executedNodeIds: string[] = [];
  const executedEdgeIds: string[] = [];
  /** Runs queued by Run Later or Start Workflow, and how long into the run the simulated clock is. Nothing waits: the clock jumps. */
  interface ScheduledRun { action: ServerLogicElement; inputs: ReadonlyMap<string, unknown>; attempt: number; max: number; at: number; isWorkflow?: boolean }
  const scheduled: ScheduledRun[] = [];
  let clock = 0;
  let workflowRunSeq = 0;
  /** What Client Variables hold. They last for the whole run, from one Client Action to the next, as they do in the browser. */
  const clientState = options.state ?? new Map<string, unknown>();

  const secretOf = (service: ExternalServiceElement, slot: keyof ExternalServiceElement["auth"]["secrets"]): string => {
    const found = project.elements.find((element) => element.id === service.auth.secrets[slot]) as VariableElement | undefined;
    if (!found) throw new RunError(`${service.name} has no Environment variable for its ${slot}.`);
    return found.value;
  };

  /**
   * One call to an operation of a service we call, with its sign-in. What the operation's route, body and parameters
   * mean depends on the protocol, and how the call travels does too, so the rest is left to the protocol's transport.
   */
  const call = (service: ExternalServiceElement, operation: ServiceOperation, scope: Scope, depth: number, span?: FlowSpan) =>
    executeServiceCall({ project, options, doFetch, emit, secretOf }, service, operation, scope, depth, span);

  /** What a flow was asked to do by what runs it: the values its inputs were given and, for a service, which operation to call. */
  interface Binding {
    operationId?: string;
    inputs: ReadonlyMap<string, unknown>;
    /** For an upstream 4xx: whether the caller handles the status in its own flow. */
    keepGoing?: boolean;
    /** Which scheduled run this is. Absent for a run that was not started by Run Later. */
    attempt?: number;
  }

  interface ActionResult {
    scope: Map<string, unknown>;
    last?: { status: number; body: string };
  }

  const runAction = async (
    current: FlowElement,
    depth: number,
    binding?: Binding,
    parent?: FlowSpan,
    parentProfileId: string | null = options.parentSpanId ?? null,
  ): Promise<ActionResult> => {
    const span = parent?.child("flow.action", actionAttributes(current, binding?.operationId));
    const actionProfileId = options.profiler?.startSpan({
      parentId: parentProfileId,
      name: current.name,
      kind: current.kind as SpanKind,
      actionName: current.name,
      depth,
    }) ?? null;
    let outcome: SpanOutcome | undefined;
    let actionFailed = false;
    try {
      return await executeAction(current, depth, binding, span, actionProfileId);
    } catch (error) {
      if (!(error instanceof SimulatedResponse && !error.failed)) actionFailed = true;
      if (!options.signal?.aborted && !(error instanceof SimulatedResponse)) {
        const cause = error instanceof RepositoryFailure ? error.original : error;
        outcome = { errorType: failureType(cause) };
      }
      throw error;
    } finally {
      if (actionProfileId) options.profiler?.endSpan(actionProfileId, { status: actionFailed ? "error" : "ok" });
      span?.end(outcome);
    }
  };

  /** Runs one action in its own scope. Returns once it reaches an End, with what it ended with. */
  const executeAction = async (
    current: FlowElement,
    depth: number,
    binding?: Binding,
    span?: FlowSpan,
    actionProfileId: string | null = null,
  ): Promise<ActionResult> => {
    if (depth > MAX_DEPTH) throw new RunError("Actions run each other too deeply.");
    let last: { status: number; body: string } | undefined;
    const scope = new Map<string, unknown>();
    let caughtError: unknown;
    let pendingUpstreamFailure: UpstreamError | undefined;
    let handlingException = false;
    for (const element of project.elements) {
      // Environments and Server Variables stay on the server for backend/fullstack; frontend projects have their own FE Environments.
      if (element.kind === "siteProperty" && (current.kind !== "clientAction" || project.kind === "frontend")) {
        scope.set(element.name, (element as VariableElement).value);
      }
      if (element.kind === "serverVariable" && current.kind !== "clientAction") scope.set(element.name, defaultOf(element as VariableElement, structures));
      if ((element.kind === "clientVariable" || element.kind === "sessionVariable") && current.kind === "clientAction") {
        scope.set(element.name, clientState.has(element.id) ? clientState.get(element.id) : startingValue(element as VariableElement, structures));
      }
    }
    const params: Parameter[] = [...current.inputs, ...current.outputs, ...current.locals];
    for (const parameter of params) scope.set(parameter.name, defaultOf(parameter, structures));
    // A Screen Action or Block Action also has what its screen or block keeps. That lasts for the run, like a Client Variable.
    const owner = current.kind === "clientAction" && current.ownerId ? project.elements.find((element) => element.id === current.ownerId) : undefined;
    const ownerParams: Parameter[] = owner?.kind === "screen" || owner?.kind === "block" ? [...owner.inputs, ...owner.locals] : [];
    for (const parameter of ownerParams) scope.set(parameter.name, clientState.has(parameter.id) ? clientState.get(parameter.id) : defaultOf(parameter, structures));
    // The count of a run that Run Later started, so a poll can see how many times it has tried. 0 for any other run.
    if (current.kind === "serverAction") scope.set("Attempt", binding?.attempt ?? 0);
    for (const [name, value] of binding?.inputs ?? []) scope.set(name, value);
    /** The values a node hands to what it runs: what its Inputs say, by the name of the input. */
    const inputsFor = (node: FlowNode, callee: FlowElement): Map<string, unknown> => {
      const given = new Map<string, unknown>();
      for (const input of callee.inputs) {
        const expression = node.props[`in:${input.id}`] ?? "";
        if (expression.trim() !== "") given.set(input.name, withContext(node, () => evaluate(expression, scope)));
      }
      return given;
    };
    /** What a node takes back from what it ran: each output goes to the variable its Outputs name. */
    const takeOutputs = (node: FlowNode, callee: FlowElement, from: ReadonlyMap<string, unknown>) => {
      const ownerParamIds = new Set(ownerParams.map((entry) => entry.id));
      const candidates = [...params, ...ownerParams];
      for (const output of callee.outputs) {
        const variable = candidates.find((entry) => entry.id === node.props[`out:${output.id}`]);
        if (!variable) continue;
        const val = from.get(output.name);
        scope.set(variable.name, val);
        if (ownerParamIds.has(variable.id)) clientState.set(variable.id, val);
      }
    };
    const byId = new Map(current.nodes.map((node) => [node.id, node]));
    const target = (node: FlowNode, port: string) => {
      const edge = current.edges.find((entry) => entry.from === node.id && entry.port === port);
      if (edge && depth === 0 && !executedEdgeIds.includes(edge.id)) executedEdgeIds.push(edge.id);
      return edge?.to;
    };
    const evalText = (node: FlowNode, key: string) => asText(evaluate(node.props[key] ?? "", scope));
    const withContext = <T,>(node: FlowNode, run: () => T): T => {
      try {
        return run();
      } catch (error) {
        if (error instanceof RunError) throw error;
        throw new RunError(`${node.name}: ${error instanceof Error ? error.message : String(error)}`);
      }
    };

    /** Follows the flow from a node. "back" means it came round to `stopAt` (the loop it is inside). */
    const runFrom = async (
      startId: string | undefined,
      stopAt?: string,
      loopParentId: string | null = actionProfileId,
    ): Promise<"end" | "back" | "open"> => {
      let at = startId;
      while (at) {
        if (at === stopAt) return "back";
        const node = byId.get(at);
        if (!node) return "open";
        if (node.type !== "exceptionHandler" && !(handlingException && node.type === "raiseException") && ++steps > MAX_STEPS) throw new RunError("The flow ran more than 2000 steps, so it was stopped. Is there a loop that never ends?");
        if (options.signal?.aborted) throw new RunError("Stopped.");
        if (depth === 0) {
          if (!executedNodes.includes(node.name)) executedNodes.push(node.name);
          if (!executedNodeIds.includes(node.id)) executedNodeIds.push(node.id);
        }
        emit("step", `${node.name}`, depth);
        let next: string | undefined;
        const nodeKind: SpanKind =
          node.type === "entityAction" || node.type === "aggregate" || node.type === "sql"
            ? "db"
            : node.type === "crypto"
              ? "crypto"
              : node.type === "callExternalService"
                ? "http"
                : node.type === "forEach"
                  ? "loop"
                  : "node";
        const nodeSignature =
          node.type === "entityAction"
            ? `entity:${node.props.entityId || "?"}:${node.props.action || "?"}`
            : node.type === "aggregate"
              ? `aggregate:${node.props.entityId || "?"}`
              : node.type === "sql"
                ? `sql:${current.id}:${node.id}`
                : undefined;
        const nodeProfileId = options.profiler?.startSpan({
          parentId: loopParentId,
          name: node.name,
          kind: nodeKind,
          actionName: current.name,
          nodeType: node.type,
          depth: depth + 1,
          ...(nodeSignature ? { signature: nodeSignature } : {}),
        }) ?? null;
        let nodeFailed = false;
        let nodeDbMs: number | undefined;
        let nodeDetail: string | undefined;
        let nodeIterations: number | undefined;

        try {
        switch (node.type) {
          case "start":
          case "comment":
            next = target(node, "out");
            break;
          case "exceptionHandler": {
            handlingException = true;
            emit("info", `Handling exception in ${current.name}`, depth);
            next = target(node, "out");
            const linked = next && byId.get(next)?.type === "raiseException";
            caughtError ??= pendingUpstreamFailure ?? new RunError(linked
              ? `${current.name} reached its Exception Handler without an upstream error.`
              : `${node.name} must lead to Raise Exception.`);
            if (linked) break;
            throw repositoryFailure(caughtError);
          }
          case "end":
            return "end";
          case "if": {
            const holds = withContext(node, () => truthy(evaluate(node.props.condition ?? "", scope)));
            emit("info", `${node.name} is ${holds ? "True" : "False"}`, depth);
            next = target(node, holds ? "true" : "false");
            break;
          }
          case "checkRole": {
            const role = project.elements.find((element) => element.kind === "role" && element.id === node.props.roleId);
            if (!role) throw new RunError(`${node.name}: pick the role to check.`);
            const granted = assignedRoles.has(role.id);
            emit("info", `${node.name}: the caller ${granted ? "has" : "does not have"} the ${role.name} role`, depth);
            next = target(node, granted ? "granted" : "denied");
            break;
          }
          case "crypto": {
            await executeCryptoNode({ project, projects, options, scope, depth, emit, withContext, evalText }, node);
            next = target(node, "out");
            break;
          }
          case "forEach": {
            const list = withContext(node, () => evaluate(node.props.source ?? "", scope));
            if (!Array.isArray(list)) throw new RunError(`${node.name}: the record list is not a list.`);
            nodeIterations = list.length;
            nodeDetail = `${list.length} item(s)`;
            // Inside the loop, bare Current / Index name the innermost loop's item (ForEach1.Current still works);
            // an outer loop's or the action's own Current / Index comes back after it.
            const shadowed = (["Current", "Index"] as const).map((key) => [key, scope.has(key), scope.get(key)] as const);
            for (let index = 0; index < list.length; index += 1) {
              scope.set(node.name, { Current: list[index], Index: index });
              scope.set("Current", list[index]);
              scope.set("Index", index);
              const result = await runFrom(target(node, "each"), node.id, nodeProfileId ?? loopParentId);
              if (result === "end") return "end";
            }
            for (const [key, had, value] of shadowed) {
              if (had) scope.set(key, value);
              else scope.delete(key);
            }
            next = target(node, "done");
            break;
          }
          case "assign":
            for (const assignment of node.assignments) {
              const variable = params.find((entry) => entry.id === assignment.variableId) ?? ownerParams.find((entry) => entry.id === assignment.variableId) ?? project.elements.find((entry) => entry.id === assignment.variableId);
              if (!variable) throw new RunError(`${node.name}: an assignment has no variable.`);
              const value = withContext(node, () => evaluate(assignment.value, scope));
              const field = assignment.field?.trim();
              if (!field) {
                scope.set(variable.name, value);
              } else {
                // Only the part named is set, inside a copy, so what the variable held before is not shared.
                const copy = structuredClone(scope.get(variable.name) ?? {}) as Record<string, unknown>;
                withContext(node, () => setField(copy, field, value));
                scope.set(variable.name, copy);
              }
              // A Client Variable keeps what it was given for the Client Actions that run after this one.
              if ((variable as { kind?: string }).kind === "clientVariable" || (variable as { kind?: string }).kind === "sessionVariable" || ownerParams.some((entry) => entry.id === variable.id)) clientState.set(variable.id, scope.get(variable.name));
            }
            next = target(node, "out");
            break;
          case "log": {
            const body = withContext(node, () => evalText(node, "message"));
            const severity = isLogSeverity(node.props.severity) ? node.props.severity : "INFO";
            const logValues = new Map<string, TelemetryAttributes[string]>();
            for (const entry of readLogAttributes(node.props.attributes) ?? []) {
              const key = entry.key.trim();
              if (!key || !entry.expression.trim()) continue;
              try {
                const value = evaluate(entry.expression, scope);
                if (typeof value === "string" || typeof value === "boolean" || (typeof value === "number" && Number.isFinite(value))) {
                  logValues.set(key, value);
                }
              } catch {
                // A log attribute that cannot be evaluated should not stop the flow.
              }
            }
            const attributes = Object.fromEntries(logValues);
            const detail = logValues.size ? JSON.stringify(attributes, null, 2) : undefined;
            options.onLine({ level: "log", text: body, depth, severity, ...(detail ? { detail } : {}) });
            span?.log({
              body, severity,
              attributes: { ...attributes, ...actionAttributes(current, binding?.operationId), "mawam.flow.node.name": node.name },
            });
            next = target(node, "out");
            break;
          }
          case "jsonSerialize": {
            const variable = params.find((entry) => entry.id === node.props.data);
            if (!variable) throw new RunError(`${node.name} has no variable to turn into JSON.`);
            scope.set(`${node.name}.JSON`, JSON.stringify(scope.get(variable.name)));
            emit("info", `${variable.name} to JSON`, depth, JSON.stringify(redactSensitive(scope.get(variable.name)), null, 2));
            next = target(node, "out");
            break;
          }
          case "jsonDeserialize": {
            const variable = params.find((entry) => entry.id === node.props.target);
            if (!variable) throw new RunError(`${node.name} has no variable to put the data in.`);
            const source = withContext(node, () => evalText(node, "json"));
            let parsed: unknown;
            try {
              parsed = JSON.parse(source);
            } catch {
              throw new RunError(`${node.name}: the text is not valid JSON.`);
            }
            scope.set(variable.name, fromJson(parsed, variable, structures));
            emit("info", `JSON to ${variable.name}`, depth, JSON.stringify(redactSensitive(scope.get(variable.name)), null, 2));
            next = target(node, "out");
            break;
          }
          case "callExternalService": {
            const service = project.elements.find((entry) => entry.id === node.props.serviceId);
            if (service?.kind !== "externalService") throw new RunError(`${node.name} has no service to call.`);
            const operation = service.operations.find((entry) => entry.id === node.props.operationId);
            if (!operation) throw new RunError(`${node.name} has no operation to call.`);
            const inputs = inputsFor(node, service);
            emit("info", `Running ${service.name}.${operation.name}`, depth);
            const done = await runAction(service, depth + 1, { operationId: operation.id, inputs, keepGoing: node.props.keepGoing === "true" }, span);
            if (!done.last) throw new RunError(`${service.name} never made its call. Its flow needs the ${protocolOf(service.protocol).label} node between Start and End.`);
            pendingUpstreamFailure = failedResponse(done.last.status, `${service.name}.${operation.name}`);
            takeOutputs(node, service, done.scope);
            scope.set(`${node.name}.Response`, done.last.body);
            scope.set(`${node.name}.Status`, done.last.status);
            next = target(node, "out");
            break;
          }
          case "switch": {
            let port = "otherwise";
            for (const entry of readCases(node.props)) {
              if (withContext(node, () => truthy(evaluate(entry.condition, scope)))) {
                port = casePort(entry.id);
                break;
              }
            }
            emit("info", `${node.name}: ${port === "otherwise" ? "Otherwise" : portLabel(node, port)}`, depth);
            next = target(node, port);
            break;
          }
          case "triggerEvent": {
            const block = owner?.kind === "block" ? owner : undefined;
            const event = block?.events.find((entry) => entry.id === node.props.eventId);
            if (!block || !event) throw new RunError(`${node.name} has no event to trigger.`);
            const carried = (event.params ?? []).flatMap((param) => {
              const expression = node.props[`arg:${param.id}`] ?? "";
              return expression.trim() ? [[param.name, withContext(node, () => evaluate(expression, scope))] as const] : [];
            });
            const carriedObj = Object.fromEntries(carried);
            emit("info", `${block.name} triggered ${event.name}`, depth, carried.length > 0 ? JSON.stringify(carriedObj, null, 2) : undefined);
            options.onTriggerEvent?.(event.id, carriedObj);
            next = target(node, "out");
            break;
          }
          case "navigate": {
            const screen = project.elements.find((entry) => entry.kind === "screen" && entry.id === node.props.screenId);
            if (!screen) throw new RunError(`${node.name} has no screen to go to.`);
            const navInputs: Record<string, unknown> = {};
            if (screen.kind === "screen") {
              for (const input of screen.inputs) {
                const expr = String(node.props[`in:${input.id}`] ?? "").trim();
                if (expr) navInputs[input.name] = withContext(node, () => evaluate(expr, scope));
              }
            }
            if (screen.kind === "screen") {
              for (const param of routeParams(screen.route)) {
                const value = navInputs[param.name];
                if (value === undefined || value === null || String(value) === "") throw new RunError(`${node.name} goes to ${screen.name} (${screen.route}) without a value for ":${param.name}".`);
                const input = screen.inputs.find((entry) => entry.name === param.name);
                const bad = input ? routeValueProblem(input.dataType, String(value)) : null;
                if (bad) throw new RunError(`${node.name}: the value of ":${param.name}" for ${screen.name} ${bad}.`);
              }
            }
            emit("info", `Navigate to ${screen.name}`, depth);
            options.onNavigate?.(screen.id, navInputs);
            next = target(node, "out");
            if (!next) return "end";
            break;
          }
          case "feedbackMessage": {
            const kind = node.props.messageType || "info";
            const text = withContext(node, () => evalText(node, "message"));
            emit(kind === "error" ? "error" : "info", `${kind[0].toUpperCase()}${kind.slice(1)} message: ${text}`, depth);
            options.onFeedback?.(kind, text);
            next = target(node, "out");
            break;
          }
          case "callServiceOperation": {
            await executeCallServiceOperation(
              { project, projects, options, depth, span, emit, inputsFor, takeOutputs, runAction },
              node,
            );
            next = target(node, "out");
            break;
          }
          case "runServerAction":
          case "runClientAction":
          case "runRepositoryAction": {
            const callee = project.elements.find((entry) => entry.id === node.props.actionId);
            if (callee?.kind !== "serverAction" && callee?.kind !== "repositoryAction" && callee?.kind !== "clientAction") throw new RunError(`${node.name} has no action to run.`);
            const callInputs = inputsFor(node, callee);
            const stubbed = options.onCallAction ? await withContext(node, () => options.onCallAction!(callee, callInputs)) : { handled: false as const };
            if (stubbed.handled) {
              emit("info", `Stubbed ${callee.name}`, depth);
              const stubScope = new Map<string, unknown>();
              for (const output of callee.outputs) {
                const raw = Object.prototype.hasOwnProperty.call(stubbed.outputs, output.name)
                  ? stubbed.outputs[output.name]
                  : defaultOf(output, structures);
                stubScope.set(output.name, fromJson(raw, output, structures));
              }
              takeOutputs(node, callee, stubScope);
            } else {
              emit("info", `Running ${callee.name}`, depth);
              const done = await runAction(callee, depth + 1, { inputs: callInputs }, span, nodeProfileId ?? loopParentId);
              takeOutputs(node, callee, done.scope);
            }
            next = target(node, "out");
            break;
          }
          case "runLater": {
            const callee = project.elements.find((entry) => entry.id === node.props.actionId);
            if (callee?.kind !== "serverAction") throw new RunError(`${node.name} has no Server Action to run later.`);
            const problems = laterProblems(node.props);
            if (problems.length > 0) throw new RunError(`${node.name}: ${problems[0]}`);
            const settings = readLater(node.props);
            const attempt = nextAttempt(binding?.attempt ?? 0, callee.id === current.id);
            if (attempt > settings.attempts) {
              emit("info", `${node.name} is out of attempts: ${callee.name} was tried ${settings.attempts} times`, depth);
              next = target(node, "exhausted");
              break;
            }
            const wait = laterWaitSeconds(settings, attempt);
            scheduled.push({ action: callee, inputs: inputsFor(node, callee), attempt, max: settings.attempts, at: clock + wait });
            emit("info", `Scheduled ${callee.name} in ${formatSeconds(wait)} (attempt ${attempt} of ${settings.attempts})`, depth);
            next = target(node, "scheduled");
            break;
          }
          case "wait": {
            const problems = waitProblems(node.props);
            if (problems.length > 0) throw new RunError(`${node.name}: ${problems[0]}`);
            const settings = readWait(node.props);
            if (settings.mode === "duration") {
              const secs = settings.wait * workflowUnitSeconds(settings.waitUnit);
              clock += secs;
              emit("info", `Waited ${formatWorkflowDuration(secs)} (skipped in test run)`, depth);
              next = target(node, "out");
            } else {
              const outcome = settings.testOutcome === "timeout" ? "timeout" : "received";
              scope.set(`${node.name}.Outcome`, outcome);
              if (outcome === "timeout") {
                clock += settings.timeout * workflowUnitSeconds(settings.timeoutUnit);
              }
              emit("info", `Waiting for event "${settings.eventName}" -> ${outcome} (test run)`, depth);
              next = target(node, outcome);
            }
            break;
          }
          case "humanApproval": {
            const role = project.elements.find((entry) => entry.kind === "role" && entry.id === node.props.roleId);
            if (!role) throw new RunError(`${node.name}: choose an approver role before running.`);
            const problems = approvalProblems(node.props);
            if (problems.length > 0) throw new RunError(`${node.name}: ${problems[0]}`);
            const settings = readApproval(node.props);
            const summary = node.props.summary?.trim() ? withContext(node, () => evalText(node, "summary")) : "";
            const outcome = settings.useTimeout && settings.testOutcome === "timeout"
              ? "timeout"
              : settings.testOutcome === "rejected"
                ? "rejected"
                : "approved";
            scope.set(`${node.name}.Outcome`, outcome);
            if (outcome === "timeout") {
              clock += settings.timeout * workflowUnitSeconds(settings.timeoutUnit);
            }
            emit("info", `Approval (${role.name})${summary ? `: ${summary}` : ""} -> ${outcome} (test run)`, depth);
            next = target(node, outcome);
            break;
          }
          case "startWorkflow": {
            const callee = project.elements.find((entry) => entry.kind === "workflow" && entry.id === node.props.workflowId);
            if (callee?.kind !== "workflow") throw new RunError(`${node.name} has no Workflow to start.`);
            const runId = `wf-${++workflowRunSeq}`;
            scope.set(`${node.name}.RunId`, runId);
            scheduled.push({ action: callee, inputs: inputsFor(node, callee), attempt: 1, max: 1, at: clock, isWorkflow: true });
            emit("info", `Started workflow ${callee.name} (${runId})`, depth);
            next = target(node, "out");
            break;
          }
          case "httpInformational": {
            const status = Number(node.props.status);
            if (status < 100 || status >= 200 || !HTTP_STATUSES[status]) throw new RunError(`${node.name}: select an informational status.`);
            informationalSent = true;
            emit("response", `HTTP ${status} ${HTTP_STATUSES[status]} (informational)`, depth);
            next = target(node, "out");
            break;
          }
          case "httpResponse": {
            const status = Number(node.props.status);
            if (status < 200 || status >= 400 || !HTTP_STATUSES[status]) throw new RunError(`${node.name}: select a response status.`);
            const location = node.props.location?.trim() ? withContext(node, () => evalText(node, "location")) : "";
            if (needsLocation(status) && !location.trim()) throw new RunError(`${node.name}: a redirect needs a Location.`);
            const body = !forbidsBody(status) && node.props.body?.trim() ? withContext(node, () => evalText(node, "body")) : undefined;
            const cookies = readCookies(node.props.cookies) ?? [];
            if (cookieProblems(cookies).length > 0) throw new RunError(`${node.name}: ${cookieProblems(cookies)[0]}`);
            const setCookies = cookies.map((cookie) => setCookieHeader(cookie, withContext(node, () => asText(evaluate(cookie.value, scope)))));
            throw new SimulatedResponse(status, body, { ...(location ? { Location: location } : {}), ...(setCookies.length > 0 ? { "Set-Cookie": setCookies } : {}) });
          }
          case "raiseException": {
            if (current.kind === "clientAction") {
              // There is no response to send from the browser: the flow stops with the message.
              throw new RunError(node.props.message?.trim() ? withContext(node, () => evalText(node, "message")) : `${node.name}: an exception was raised.`);
            }
            if (current.kind !== "serverAction") {
              // Reached from a node that sends a failure here, with no Exception Handler on the way. It fails the same.
              if (!handlingException) {
                handlingException = true;
                emit("info", `Handling exception in ${current.name}`, depth);
                caughtError ??= pendingUpstreamFailure ?? new RunError(`${node.name}: the flow raised an exception.`);
              }
              throw repositoryFailure(caughtError);
            }
            const status = Number(node.props.status || 400);
            if (status < 400 || status >= 500 || !HTTP_STATUSES[status]) throw new RunError(`${node.name}: invalid exception status.`);
            const message = node.props.message?.trim() ? withContext(node, () => evalText(node, "message")) : "";
            const extra = node.props.detail?.trim() ? withContext(node, () => evalText(node, "detail")) : "";
            const detail = [message, extra].filter(Boolean).join("\n");
            const errors = supportsValidationErrors(status) ? readValidationErrors(node.props.validationErrors) : [];
            if (!errors || !validValidationErrors(errors)) throw new RunError(`${node.name}: each field error needs a valid JSON Pointer and message.`);
            const headers: Record<string, string> = { "Content-Type": "application/problem+json" };
            if (status === 401) {
              const challenge = node.props.challenge ?? "Bearer";
              if (!challenge.trim()) throw new RunError(`${node.name}: 401 needs an authentication challenge.`);
              headers["WWW-Authenticate"] = challenge;
            }
            throw new SimulatedResponse(status, { type: "about:blank", title: HTTP_STATUSES[status], status, ...(detail ? { detail } : {}), ...(errors.length ? { errors } : {}) }, headers, true);
          }
          case "entityAction": {
            const outcome = await executeEntityActionNode({ project, projects, options, scope, depth, emit, withContext, evalText }, node);
            nodeDbMs = outcome.nodeDbMs;
            nodeDetail = outcome.nodeDetail;
            next = target(node, "out");
            break;
          }
          case "aggregate": {
            const outcome = await executeAggregateNode({ project, projects, options, scope, depth, emit, withContext, evalText }, node);
            nodeDbMs = outcome.nodeDbMs;
            nodeDetail = outcome.nodeDetail;
            next = target(node, "out");
            break;
          }
          case "sql": {
            const outcome = await executeSqlNode({ project, projects, options, scope, depth, emit, withContext, evalText }, node);
            nodeDbMs = outcome.nodeDbMs;
            nodeDetail = outcome.nodeDetail;
            next = target(node, "out");
            break;
          }
          default:
            if (isServiceNode(node)) {
              // The protocol node is where a service makes its call. Run on its own, a service has no caller to say which one.
              if (current.kind === "externalService" && binding) {
                const operation = current.operations.find((entry) => entry.id === binding.operationId);
                if (!operation) throw new RunError(`${current.name} has no such operation.`);
                last = await withContext(node, () => call(current, operation, scope, depth, span));
                scope.set(`${node.name}.Response`, last.body);
                scope.set(`${node.name}.Status`, last.status);
                pendingUpstreamFailure = failedResponse(last.status, `${current.name}.${operation.name}`);
                if (pendingUpstreamFailure && last.status >= 500) throw pendingUpstreamFailure;
                if (pendingUpstreamFailure && !binding.keepGoing) {
                  throw new UpstreamError(`${pendingUpstreamFailure.message} Set the Call node to keep going on 4xx to handle it yourself.`, last.status, true);
                }
              } else {
                emit("info", `${node.name} makes no call here: run it from an action that calls ${current.name}.`, depth);
              }
              next = target(node, "out");
            } else {
              throw new RunError(`${node.name} cannot run here.`);
            }
        }
        } catch (err) {
          if (!(err instanceof SimulatedResponse && !err.failed)) nodeFailed = true;
          throw err;
        } finally {
          if (nodeProfileId) {
            options.profiler?.endSpan(nodeProfileId, {
              status: nodeFailed ? "error" : "ok",
              ...(nodeDbMs !== undefined ? { dbMs: nodeDbMs } : {}),
              ...(nodeDetail !== undefined ? { detail: nodeDetail } : {}),
              ...(nodeIterations !== undefined ? { iterations: nodeIterations } : {}),
            });
          }
        }
        at = next;
        if (!at && node.type !== "forEach") return "open";
      }
      return "open";
    };

    const start = current.nodes.find((node) => node.type === "start");
    try {
      const result = await runFrom(start?.id);
      if (result === "open") throw new RunError(`${current.name} stopped before an End: a node does not lead anywhere.`);
    } catch (error) {
      if (current.kind === "serverAction" || current.kind === "clientAction" || current.kind === "workflow" || handlingException || options.signal?.aborted) throw error;
      const handler = current.nodes.find((node) => node.type === "exceptionHandler");
      if (handler) {
        caughtError = error;
        await runFrom(handler.id);
      }
      throw repositoryFailure(error);
    }
    if (current.outputs.length > 0) {
      emit("info", `${current.name} output`, depth, current.outputs.map((output) => `${output.name} = ${JSON.stringify(redactOutputValue(output.name, scope.get(output.name)), null, 2)}`).join("\n"));
    }
    return { scope, last };
  };

  /** Runs what Run Later queued, soonest first, as if the waits had passed. A run that fails is logged and the rest go on. */
  const runScheduled = async (root?: FlowSpan) => {
    if (scheduled.length === 0) return;
    emit("info", "Scheduled runs, with the waits skipped:", 0);
    for (let count = 0; scheduled.length > 0; count += 1) {
      if (count >= MAX_SCHEDULED_RUNS) {
        emit("error", `Stopped after ${MAX_SCHEDULED_RUNS} scheduled runs. Does something schedule itself without end?`, 0);
        return;
      }
      scheduled.sort((a, b) => a.at - b.at);
      const next = scheduled.shift() as ScheduledRun;
      clock = next.at;
      emit(
        "info",
        next.isWorkflow
          ? `Running workflow ${next.action.name}`
          : `After ${formatSeconds(clock)}: running ${next.action.name} (attempt ${next.attempt} of ${next.max})`,
        0,
      );
      try {
        await runAction(next.action, 0, { inputs: next.inputs, attempt: next.attempt }, root);
      } catch (error) {
        if (options.signal?.aborted) return;
        if (error instanceof SimulatedResponse) continue;
        const cause = error instanceof RepositoryFailure ? error.original : error;
        emit("error", cause instanceof Error ? cause.message : String(cause), 0);
      }
    }
  };

  // A service run directly uses the chosen operation and has no caller unless test inputs were supplied.
  const operation = action.kind === "externalService"
    ? action.operations.find((entry) => entry.id === options.operationId) ?? action.operations[0]
    : undefined;
  const initialInputs = new Map<string, unknown>();
  const rawInputs = toInputMap(options.inputs);
  if (rawInputs && action.inputs.length > 0) {
    for (const param of action.inputs) {
      if (rawInputs.has(param.name)) {
        initialInputs.set(param.name, fromJson(rawInputs.get(param.name), param, structures));
      }
    }
  }
  if (rawInputs && action.kind === "clientAction") {
    for (const element of project.elements) {
      if ((element.kind === "clientVariable" || element.kind === "sessionVariable") && rawInputs.has(element.name)) {
        const coerced = fromJson(rawInputs.get(element.name), element as VariableElement, structures);
        clientState.set(element.id, coerced);
        initialInputs.set(element.name, coerced);
      }
    }
  }
  const binding: Binding | undefined =
    operation || initialInputs.size > 0
      ? { ...(operation ? { operationId: operation.id } : {}), inputs: initialInputs }
      : undefined;
  const attributes = actionAttributes(action, operation?.id);
  const root = options.telemetry?.start("flow.run", attributes);
  let outcome: SpanOutcome | undefined;
  const recordFailure = (error: unknown, status?: number) => {
    const classification = failureType(error);
    const responseError = error instanceof UpstreamError && error.isResponse;
    const statusAttributes = status === undefined ? undefined : { "mawam.flow.response.status_code": status };
    outcome = { attributes: statusAttributes, errorType: classification };
    root?.log({
      body: responseError ? "The upstream service returned an error response." : "Flow execution failed.",
      severity: "ERROR",
      eventName: responseError ? "mawam.flow.upstream_error" : "mawam.flow.exception",
      attributes: {
        ...attributes, ...statusAttributes, "error.type": classification,
        ...(responseError ? { "mawam.upstream.response.status_code": error.status } : { "exception.type": errorType(error) }),
      },
    });
  };

  try {
    if (action.kind === "externalService" && !operation) {
      const error = new RunError(`${action.name} has no operations to run. Add one in its settings.`);
      emit("error", error.message, 0);
      recordFailure(error);
      return false;
    }
    emit("info", `Running ${action.name}${operation ? `.${operation.name}` : ""}`, 0);
    const { scope: topScope } = await runAction(action, 0, binding, root);
    const capturedOutputs = Object.fromEntries(action.outputs.map((output) => [output.name, topScope.get(output.name)]));
    if (informationalSent) emit("response", "HTTP 200 OK", 0, JSON.stringify({ headers: {} }, null, 2));
    emit("info", `${action.name} finished.`, 0);
    await runScheduled(root);
    options.onResult?.({
      ok: true,
      outputs: capturedOutputs,
      ...(informationalSent ? { response: { status: 200, body: undefined, headers: {} } } : {}),
      executedNodes,
      executedNodeIds,
      executedEdgeIds,
    });
    return true;
  } catch (error) {
    if (error instanceof SimulatedResponse) {
      outcome = { attributes: { "mawam.flow.response.status_code": error.status } };
      emit("response", `HTTP ${error.status} ${HTTP_STATUSES[error.status]}`, 0, JSON.stringify({ headers: error.headers, ...(error.body !== undefined ? { body: error.body } : {}) }, null, 2));
      if (!error.failed) await runScheduled(root);
      options.onResult?.({
        ok: !error.failed,
        outputs: {},
        response: { status: error.status, body: error.body, headers: error.headers },
        executedNodes,
        executedNodeIds,
        executedEdgeIds,
      });
      return !error.failed;
    }
    let original = error;
    let responseStatus: number | undefined;
    if (!options.signal?.aborted && (error instanceof RepositoryFailure || (action.kind !== "serverAction" && action.kind !== "clientAction" && action.kind !== "workflow"))) {
      const { status, original: cause } = repositoryFailure(error);
      original = cause;
      responseStatus = status;
      const title = HTTP_STATUSES[status] ?? "Server Error";
      emit("response", `HTTP ${status} ${title}`, 0, JSON.stringify({ headers: { "Content-Type": "application/problem+json" }, body: { type: "about:blank", title, status } }, null, 2));
    }
    if (!options.signal?.aborted) recordFailure(original, responseStatus);
    const errMsg = original instanceof Error ? original.message : String(original);
    emit("error", errMsg, 0);
    options.onResult?.({
      ok: false,
      outputs: {},
      ...(responseStatus !== undefined
        ? { response: { status: responseStatus, body: { type: "about:blank", title: HTTP_STATUSES[responseStatus] ?? "Server Error", status: responseStatus }, headers: { "Content-Type": "application/problem+json" } } }
        : {}),
      errorMessage: errMsg,
      executedNodes,
      executedNodeIds,
      executedEdgeIds,
    });
    return false;
  } finally {
    root?.end(outcome);
  }
}

export { runLifecycle } from "./run-lifecycle";
