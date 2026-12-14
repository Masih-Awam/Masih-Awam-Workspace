import { buildElement } from "./factories";
import { addNode, connect, patchNode, setCases, casePort, type NodePatch, type SwitchCase } from "./flow";
import { autoLayoutFlow } from "./flow-layout";
import { createId } from "./ids";
import type { Project } from "./project";
import { operationTarget, servicesFor } from "./service-imports";
import type {
  BlockElement,
  ClientActionElement,
  ExternalServiceElement,
  ModelElement,
  NodeType,
  Parameter,
  ScreenElement,
  VariableElement,
} from "./model";
import {
  identifier,
  nameKey,
  preserveParamIds,
  uniq,
  type ActionSpec,
  type FieldSpec,
  type StepSpec,
} from "./frontend-model-types";
import type { Names } from "./frontend-model-types";

export interface CompileActionsContext {
  project: Project;
  projects?: readonly Project[];
  specActions: readonly ActionSpec[] | undefined;
  specScreens: readonly { name: string; actions?: ActionSpec[] }[] | undefined;
  specBlocks: readonly { name: string; actions?: ActionSpec[] }[] | undefined;
  pool: readonly ModelElement[];
  screens: Names<ScreenElement>;
  blocks: Names<BlockElement>;
  actions: Names<ClientActionElement>;
  variables: Names<VariableElement>;
  blockEvents: ReadonlyMap<string, { id: string; name: string; mandatory: boolean; params: Parameter[] }[]>;
  heldInputs: ReadonlyMap<string, Parameter[]>;
  heldLocals: ReadonlyMap<string, Parameter[]>;
  params: (fields: FieldSpec[] | undefined, where: string) => Parameter[];
  resolveFolder: (scope: string, rawPath: string | undefined) => string | undefined;
  screenByRoute: (route: string) => ScreenElement | undefined;
  problems: string[];
}

export interface CompiledActionsResult {
  built: Map<string, { spec: ActionSpec; element: ClientActionElement }>;
  actionKey: (name: string, owner?: string) => string;
  builtAction: (name: string, owner?: string) => ClientActionElement | undefined;
}

const KNOWN_STEP_KEYS = new Set([
  "assign",
  "if",
  "switch",
  "forEach",
  "navigate",
  "feedback",
  "run",
  "trigger",
  "callService",
  "raiseException",
  "log",
]);

function isComparisonExpression(expr: string): boolean {
  return /(==|!=|<=|>=|<|>|&&|\|\|)/.test(expr);
}

/**
 * Compiles all shared, screen-owned, and block-owned client actions from the declarative model,
 * preserving existing element and parameter IDs and wiring typed inputs, outputs, events, and service calls.
 */
export function compileAllActions(ctx: CompileActionsContext): CompiledActionsResult {
  const {
    project,
    projects,
    specActions,
    specScreens,
    specBlocks,
    pool,
    screens,
    blocks,
    actions,
    variables,
    blockEvents,
    heldInputs,
    heldLocals,
    params,
    resolveFolder,
    screenByRoute,
    problems,
  } = ctx;

  const owners = (name: string | undefined): ScreenElement | BlockElement | undefined =>
    name ? (screens.get(name) ?? blocks.get(name)) : undefined;

  const allActions = [
    ...(specActions ?? []),
    ...(specScreens ?? []).flatMap((s) => (s.actions ?? []).map((a) => ({ ...a, owner: s.name }))),
    ...(specBlocks ?? []).flatMap((b) => (b.actions ?? []).map((a) => ({ ...a, owner: b.name }))),
  ];
  const built = new Map<string, { spec: ActionSpec; element: ClientActionElement }>();
  const actionKey = (name: string, owner?: string) => `${nameKey(owner ?? "")}::${nameKey(name)}`;

  // Pass 1: register all action signatures (inputs, outputs, locals) and preserve prior IDs before compiling any flow body.
  for (const a of uniq(allActions, (x) => actionKey(x.name, x.owner))) {
    const owner = owners(a.owner);
    if (a.owner && !owner) problems.push(`action ${a.name}: owner "${a.owner}" is not a screen or block you defined.`);
    const before = pool.find(
      (e): e is ClientActionElement =>
        e.kind === "clientAction" && nameKey(e.name) === nameKey(a.name) && (e.ownerId ?? "") === (owner?.id ?? ""),
    );
    const folderId = !owner ? (resolveFolder("client-actions", a.folder) ?? before?.folderId) : before?.folderId;
    const where = `action ${a.name}`;
    const inputs = preserveParamIds(params(a.inputs, where), before?.inputs);
    const outputs = preserveParamIds(params(a.outputs, where), before?.outputs);
    const locals = preserveParamIds(params(a.locals, where), before?.locals);
    const base = {
      ...(buildElement("clientAction", identifier(a.name)) as ClientActionElement),
      ...(before ? { id: before.id } : {}),
      ...(folderId ? { folderId } : {}),
      inputs,
      outputs,
      locals,
    };
    built.set(actionKey(a.name, owner ? a.owner : undefined), {
      spec: a,
      element: owner ? { ...base, ownerId: owner.id } : base,
    });
  }

  const findAction = (name: string, ownerName?: string): ClientActionElement | undefined => {
    const own = owners(ownerName);
    return (
      built.get(actionKey(name, ownerName))?.element ??
      built.get(actionKey(name))?.element ??
      (own
        ? pool.find(
            (e): e is ClientActionElement =>
              e.kind === "clientAction" && nameKey(e.name) === nameKey(name) && e.ownerId === own.id,
          )
        : undefined) ??
      actions.get(name)
    );
  };

  const linkedServices = servicesFor(project, projects ?? []);
  const services = pool.filter((e): e is ExternalServiceElement => e.kind === "externalService");
  const findService = (name: string) => services.find((s) => nameKey(s.name) === nameKey(name));

  const variableByName = (
    name: string,
    locals: Parameter[],
    inputs: Parameter[],
    outputs: Parameter[],
  ): Parameter | VariableElement | undefined =>
    [...locals, ...outputs, ...inputs].find((p) => p.name.toLowerCase() === name.toLowerCase()) ?? variables.get(name);

  // Pass 2: compile flow bodies against complete Pass 1 signatures (supports caller-before-callee).
  for (const { spec: a, element: base } of built.values()) {
    const where = `action ${a.name}`;
    const own = owners(a.owner);
    const { inputs, outputs, locals } = base;
    const ownerParams = own ? [...(heldInputs.get(own.id) ?? []), ...(heldLocals.get(own.id) ?? [])] : [];
    const assignableCandidates = [...locals, ...outputs, ...ownerParams, ...inputs];

    const resolveOutputTarget = (targetName: string, at: string): Parameter | VariableElement | undefined => {
      const target = assignableCandidates.find((p) => nameKey(p.name) === nameKey(targetName)) ?? variables.get(targetName);
      if (!target) problems.push(`${at}: output target "${targetName}" is not a local, output, input, or variable.`);
      return target;
    };

    const compileLeaf = (step: StepSpec, index: number): { type: NodeType; patch: NodePatch; terminal?: boolean }[] => {
      const at = `${where} step ${index + 1}`;
      const stepObj = step as unknown as Record<string, unknown>;
      const unknownKeys = Object.keys(stepObj).filter(
        (k) => !KNOWN_STEP_KEYS.has(k) && k !== "then" && k !== "else" && k !== "kind" && k !== "cases" && k !== "default" && k !== "steps",
      );
      if (unknownKeys.length > 0) {
        problems.push(`${at}: unsupported step key(s) "${unknownKeys.join(", ")}".`);
      }

      if ("assign" in step) {
        const assignments = step.assign.flatMap((as) => {
          const value =
            as.value === undefined || as.value === null
              ? ""
              : typeof as.value === "string"
                ? as.value
                : JSON.stringify(as.value);
          if (value.trim() === "") {
            problems.push(`${at}: assign "${as.to}" has no value; write the expression it is set to (for a text, in double quotes).`);
            return [];
          }
          const [head, ...rest] = String(as.to ?? "").split(".");
          const target = variableByName(head ?? "", [...locals, ...ownerParams], inputs, outputs);
          // The validator lets an Assign write outputs, locals, the owner's locals and variables, never an input.
          const readOnly = (own ? [...inputs, ...(heldInputs.get(own.id) ?? [])] : inputs).find((p) => p.name.toLowerCase() === (head ?? "").toLowerCase());
          if (target && readOnly && target.id === readOnly.id && !variables.get(head ?? "")) {
            problems.push(`${at}: assign target "${as.to}" is an input, and an input is read-only; assign to an output, a local, or a variable (return the changed value through an output).`);
            return [];
          }
          if (!target) {
            problems.push(`${at}: assign target "${as.to}" is not a variable, local, output, or input.`);
            return [];
          }
          return [{ id: createId(), variableId: target.id, ...(rest.length ? { field: rest.join(".") } : {}), value }];
        });
        return assignments.length ? [{ type: "assign" as const, patch: { assignments } }] : [];
      }

      if ("navigate" in step) {
        const nav = typeof step.navigate === "string" ? { screen: step.navigate } : step.navigate;
        const target = screenByRoute(nav.screen);
        if (!target) {
          problems.push(`${at}: navigate "${nav.screen}" is not the route of a screen.`);
          return [];
        }
        const props: Record<string, string> = { screenId: target.id };
        for (const [inName, expr] of Object.entries(nav.inputs ?? {})) {
          const param = target.inputs.find((p) => nameKey(p.name) === nameKey(inName));
          if (!param) {
            problems.push(`${at}: navigate to "${target.name}" has no input "${inName}".`);
            continue;
          }
          props[`in:${param.id}`] = expr;
        }
        return [{ type: "navigate" as const, patch: { props } }];
      }

      if ("feedback" in step) {
        return [{ type: "feedbackMessage" as const, patch: { props: { message: step.feedback, messageType: step.kind ?? "success" } } }];
      }

      if ("run" in step) {
        const runSpec = typeof step.run === "string" ? { action: step.run } : step.run;
        const target = findAction(runSpec.action, a.owner);
        if (!target) {
          problems.push(`${at}: run "${runSpec.action}" is not an action you defined or accessible in this scope.`);
          return [];
        }
        const props: Record<string, string> = { actionId: target.id };
        for (const [inName, expr] of Object.entries(runSpec.inputs ?? {})) {
          const inputParam = target.inputs.find((p) => nameKey(p.name) === nameKey(inName));
          if (!inputParam) {
            problems.push(`${at}: run "${target.name}" has no input "${inName}".`);
            continue;
          }
          props[`in:${inputParam.id}`] = expr;
        }
        for (const [outName, targetVarName] of Object.entries(runSpec.outputs ?? {})) {
          const outParam = target.outputs.find((p) => nameKey(p.name) === nameKey(outName));
          if (!outParam) {
            problems.push(`${at}: run "${target.name}" has no output "${outName}".`);
            continue;
          }
          const dest = resolveOutputTarget(targetVarName, at);
          if (dest) props[`out:${outParam.id}`] = dest.id;
        }
        return [{ type: "runClientAction" as const, patch: { props } }];
      }

      if ("trigger" in step) {
        const trigSpec = typeof step.trigger === "string" ? { event: step.trigger } : step.trigger;
        const event =
          own && "events" in own
            ? blockEvents.get(own.id)?.find((e) => e.name.toLowerCase() === trigSpec.event.toLowerCase())
            : undefined;
        if (!event) {
          problems.push(`${at}: trigger "${trigSpec.event}" is not an event of the block ${a.owner ?? "(none)"}.`);
          return [];
        }
        const props: Record<string, string> = { eventId: event.id };
        for (const [argName, expr] of Object.entries(trigSpec.args ?? {})) {
          const param = event.params.find((p) => nameKey(p.name) === nameKey(argName));
          if (!param) {
            problems.push(`${at}: trigger "${event.name}" has no event parameter "${argName}".`);
            continue;
          }
          props[`arg:${param.id}`] = expr;
        }
        return [{ type: "triggerEvent" as const, patch: { props } }];
      }

      if ("callService" in step) {
        const linked = linkedServices.find((s) => nameKey(s.service.name) === nameKey(step.callService.service));
        const localSvc = linked ? undefined : findService(step.callService.service);
        if (!linked && !localSvc) {
          problems.push(`${at}: callService "${step.callService.service}" is not a connected service in this project.`);
          return [];
        }
        const svcName = linked ? linked.service.name : localSvc!.name;
        const svcId = linked ? linked.service.id : localSvc!.id;
        const op = linked
          ? linked.service.operations.find((o) => nameKey(o.name) === nameKey(step.callService.operation))
          : localSvc!.operations.find((o) => nameKey(o.name) === nameKey(step.callService.operation));
        if (!op) {
          problems.push(`${at}: service "${svcName}" has no operation "${step.callService.operation}".`);
          return [];
        }
        const opTarget = linked ? operationTarget(project, projects ?? [], linked.service.id, op.id) : null;
        const reqInputs = opTarget?.action?.inputs ?? localSvc?.inputs ?? [];
        const resOutputs = opTarget?.action?.outputs ?? localSvc?.outputs ?? [];
        const props: Record<string, string> = {
          serviceId: svcId,
          operationId: op.id,
          serviceName: svcName,
          operationName: op.name,
          method: op.httpMethod || "POST",
          path: op.route || "",
          ...(linked?.service.address ? { basePath: linked.service.address } : {}),
        };
        for (const [inName, expr] of Object.entries(step.callService.inputs ?? {})) {
          if (reqInputs.length > 0) {
            const param = reqInputs.find((p) => nameKey(p.name) === nameKey(inName));
            if (!param) {
              problems.push(`${at}: service "${svcName}.${op.name}" has no input "${inName}".`);
              continue;
            }
            props[`in:${param.id}`] = expr;
            props[`inName:${param.id}`] = param.name;
          } else {
            props[`in:${inName}`] = expr;
          }
        }
        for (const [outName, targetVarName] of Object.entries(step.callService.outputs ?? {})) {
          const dest = resolveOutputTarget(targetVarName, at);
          if (!dest) continue;
          if (resOutputs.length > 0) {
            const outParam = resOutputs.find((p) => nameKey(p.name) === nameKey(outName));
            if (!outParam) {
              problems.push(`${at}: service "${svcName}.${op.name}" has no output "${outName}".`);
              continue;
            }
            props[`out:${outParam.id}`] = dest.id;
            props[`outName:${outParam.id}`] = outParam.name;
          } else {
            props[`out:${outName}`] = dest.id;
          }
        }
        return [{ type: "callServiceOperation" as const, patch: { props } }];
      }

      if ("raiseException" in step) {
        const message =
          typeof step.raiseException === "string" ? step.raiseException : step.raiseException.message;
        return [{ type: "raiseException" as const, patch: { props: { message } }, terminal: true }];
      }

      if ("log" in step) {
        const logSpec = typeof step.log === "string" ? { message: step.log } : step.log;
        return [
          {
            type: "log" as const,
            patch: { props: { message: logSpec.message, severity: logSpec.severity ?? "info" } },
          },
        ];
      }

      return [];
    };

    let actionFlow: ClientActionElement = { ...base, inputs, outputs, locals, edges: [] };
    const startNode = actionFlow.nodes.find((n) => n.type === "start")!;
    const endNode = actionFlow.nodes.find((n) => n.type === "end");
    let stepDepth = 0;

    type Tail = { id: string; port: string };
    const connectTails = (tails: Tail[], targetId: string) => {
      for (const tail of tails) actionFlow = connect(actionFlow, tail.id, tail.port, targetId);
    };

    const appendSteps = (stepList: readonly StepSpec[], incoming: Tail[], xOffset: number): Tail[] => {
      let tails = incoming;
      stepList.forEach((step, index) => {
        if ("if" in step) {
          if (!String(step.if ?? "").trim()) {
            problems.push(`${where} step ${index + 1}: if step has no condition.`);
            return;
          }
          const y = 130 + stepDepth++ * 110;
          actionFlow = addNode(actionFlow, "if", xOffset, y);
          const ifId = actionFlow.nodes[actionFlow.nodes.length - 1]!.id;
          actionFlow = patchNode(actionFlow, ifId, { props: { condition: step.if } });
          connectTails(tails, ifId);
          const thenTails = appendSteps(step.then ?? [], [{ id: ifId, port: "true" }], xOffset - 160);
          const elseTails = step.else?.length
            ? appendSteps(step.else, [{ id: ifId, port: "false" }], xOffset + 160)
            : [{ id: ifId, port: "false" }];
          tails = [...thenTails, ...elseTails];
          return;
        }
        if ("switch" in step) {
          const y = 130 + stepDepth++ * 110;
          actionFlow = addNode(actionFlow, "switch", xOffset, y);
          const switchId = actionFlow.nodes[actionFlow.nodes.length - 1]!.id;
          const baseExpr = String(step.switch ?? "").trim();
          const switchCases: SwitchCase[] = (step.cases ?? []).map((c) => {
            const cond = baseExpr && !isComparisonExpression(c.value) ? `${baseExpr} == ${c.value}` : c.value;
            return { id: createId(), condition: cond };
          });
          actionFlow = setCases(actionFlow, switchId, switchCases);
          connectTails(tails, switchId);
          const outTails: Tail[] = [];
          (step.cases ?? []).forEach((c, idx) => {
            const sc = switchCases[idx]!;
            outTails.push(...appendSteps(c.steps ?? [], [{ id: switchId, port: casePort(sc.id) }], xOffset - 120 + idx * 120));
          });
          const defaultTails = step.default?.length
            ? appendSteps(step.default, [{ id: switchId, port: "otherwise" }], xOffset + 160)
            : [{ id: switchId, port: "otherwise" }];
          tails = [...outTails, ...defaultTails];
          return;
        }
        if ("forEach" in step) {
          if (!String(step.forEach ?? "").trim()) {
            problems.push(`${where} step ${index + 1}: forEach step has no source list.`);
            return;
          }
          const y = 130 + stepDepth++ * 110;
          actionFlow = addNode(actionFlow, "forEach", xOffset, y);
          const forEachId = actionFlow.nodes[actionFlow.nodes.length - 1]!.id;
          actionFlow = patchNode(actionFlow, forEachId, { props: { source: step.forEach } });
          connectTails(tails, forEachId);
          const bodyTails = appendSteps(step.steps ?? [], [{ id: forEachId, port: "each" }], xOffset - 160);
          connectTails(bodyTails, forEachId);
          tails = [{ id: forEachId, port: "done" }];
          return;
        }
        for (const leaf of compileLeaf(step, index)) {
          const y = 130 + stepDepth++ * 110;
          actionFlow = addNode(actionFlow, leaf.type, xOffset, y);
          const id = actionFlow.nodes[actionFlow.nodes.length - 1]!.id;
          actionFlow = patchNode(actionFlow, id, leaf.patch);
          connectTails(tails, id);
          tails = leaf.terminal ? [] : [{ id, port: "out" }];
        }
      });
      return tails;
    };

    const finalTails = appendSteps(a.steps, [{ id: startNode.id, port: "out" }], 200);
    if (endNode) {
      connectTails(finalTails, endNode.id);
      actionFlow = {
        ...actionFlow,
        nodes: actionFlow.nodes.map((n) => (n.id === endNode.id ? { ...n, y: 130 + stepDepth * 110 } : n)),
      };
    }
    actionFlow = autoLayoutFlow(actionFlow);
    built.set(actionKey(a.name, own ? a.owner : undefined), { spec: a, element: actionFlow });
  }

  return {
    built,
    actionKey,
    builtAction: (name: string, owner?: string) => built.get(actionKey(name, owner))?.element,
  };
}
