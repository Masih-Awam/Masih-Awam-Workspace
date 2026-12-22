import { evaluate, truthy } from "./expression";
import type { Globals } from "./store";
import type { ActionDef, FlowNode, Model, Param } from "./types";

/** The variables of the screen or block an action belongs to. */
export interface Frame {
  get(name: string): unknown;
  set(name: string, value: unknown): void;
}

export interface RunContext {
  model: Model;
  globals: Globals;
  frame?: Frame;
  /** The inputs and locals of the screen or block the action belongs to. */
  ownerParams: readonly Param[];
  navigate(screenId: string, inputs: Record<string, unknown>): void;
  feedback(kind: string, text: string): void;
  trigger(eventId: string, args?: Record<string, unknown>): void;
  onAfterFetch?: () => void;
  fetch?: typeof fetch;
  signal?: AbortSignal;
  instanceId?: string;
}

class ActionCancelledError extends Error {
  constructor() {
    super("Action cancelled.");
  }
}

/** Test-only probe: the generated tests install one to measure which flow nodes and branch edges ran. */
export interface FlowProbe {
  node(actionId: string, nodeId: string): void;
  edge(actionId: string, fromNodeId: string, port: string): void;
}

let probe: FlowProbe | null = null;

export function setFlowProbe(next: FlowProbe | null): void {
  probe = next;
}

const serviceCallSeq = new Map<string, number>();

const MAX_STEPS = 10_000;

function setField(target: Record<string, unknown>, path: string, value: unknown): void {
  const parts = path.split(".").filter(Boolean);
  if (parts.length === 0) throw new Error("A field needs a name.");
  let at: Record<string, unknown> = target;
  for (const part of parts.slice(0, -1)) {
    const key = Object.keys(at).find((entry) => entry.toLowerCase() === part.toLowerCase()) ?? part;
    const inner = at[key];
    if (typeof inner !== "object" || inner === null || Array.isArray(inner)) at[key] = {};
    at = at[key] as Record<string, unknown>;
  }
  const last = parts[parts.length - 1] as string;
  const key = Object.keys(at).find((entry) => entry.toLowerCase() === last.toLowerCase()) ?? last;
  at[key] = value;
}

/** Runs one client action; returns what its outputs ended up as. Errors are told to the person, not thrown into the page. */
export async function runAction(
  action: ActionDef,
  inputs: Record<string, unknown>,
  ctx: RunContext,
  depth = 0,
): Promise<Record<string, unknown>> {
  if (depth > 20) throw new Error(`${action.name} runs itself too deeply.`);
  const own = new Map<string, unknown>();
  const params = [...action.inputs, ...action.outputs, ...action.locals];
  for (const param of action.inputs) {
    own.set(param.name, param.name in inputs ? inputs[param.name] : undefined);
  }
  for (const param of [...action.outputs, ...action.locals]) own.set(param.name, undefined);

  const scope = (): Map<string, unknown> => {
    const out = new Map<string, unknown>(ctx.globals.snapshot());
    for (const param of ctx.ownerParams) out.set(param.name, ctx.frame?.get(param.name));
    for (const [name, value] of own) out.set(name, value);
    return out;
  };

  const write = (variableId: string, field: string | undefined, value: unknown): void => {
    const local = params.find((entry) => entry.id === variableId);
    const owner = ctx.ownerParams.find((entry) => entry.id === variableId);
    const global = ctx.model.variables.find((entry) => entry.id === variableId);
    const target = local ?? owner ?? global;
    if (!target) throw new Error("An assignment has no variable.");
    const current = local ? own.get(target.name) : owner ? ctx.frame?.get(target.name) : ctx.globals.get(target.name);
    let next = value;
    if (field?.trim()) {
      const copy = structuredClone((current ?? {}) as Record<string, unknown>);
      setField(copy, field.trim(), value);
      next = copy;
    }
    if (local) own.set(target.name, next);
    else if (owner) ctx.frame?.set(target.name, next);
    else ctx.globals.set(target.name, next);
  };

  const target = (node: FlowNode, port: string): string | undefined => {
    const edge = action.edges.find((entry) => entry.from === node.id && entry.port === port);
    if (edge) probe?.edge(action.id, node.id, port);
    return edge?.to;
  };
  const byId = new Map(action.nodes.map((node) => [node.id, node]));
  const start = action.nodes.find((node) => node.type === "start");
  let steps = 0;

  const runFrom = async (firstId: string | undefined, stopNodeId?: string): Promise<"end" | "done"> => {
    let currentId = firstId;
    while (currentId) {
      if (stopNodeId && currentId === stopNodeId) return "done";
      if (ctx.signal?.aborted) throw new ActionCancelledError();
      steps += 1;
      if (steps > MAX_STEPS) throw new Error(`${action.name} runs for too long.`);
      const node = byId.get(currentId);
      if (!node) return "done";
      probe?.node(action.id, node.id);
      let next: string | undefined;
      switch (node.type) {
        case "start":
        case "comment":
        case "log":
          next = target(node, "out");
          break;
        case "end":
          return "end";
        case "assign": {
          for (const assignment of node.assignments) {
            write(assignment.variableId, assignment.field, evaluate(assignment.value, scope()));
          }
          next = target(node, "out");
          break;
        }
        case "if":
          next = target(node, truthy(evaluate(node.props.condition ?? "", scope())) ? "true" : "false");
          break;
        case "switch": {
          let cases: { id: string; condition: string }[] = [];
          try {
            cases = JSON.parse(node.props.cases ?? "[]") as { id: string; condition: string }[];
          } catch {
            cases = [];
          }
          const hit = cases.find((entry) => truthy(evaluate(entry.condition, scope())));
          next = target(node, hit ? `case:${hit.id}` : "otherwise");
          break;
        }
        case "forEach": {
          const list = evaluate(node.props.source ?? "", scope());
          if (!Array.isArray(list)) throw new Error(`${node.name}: the list is not a list.`);
          // Inside the loop, bare Current / Index name the innermost loop's item (ForEach1.Current still works);
          // an outer loop's or the action's own Current / Index comes back after it.
          const shadowed = (["Current", "Index"] as const).map((key) => [key, own.has(key), own.get(key)] as const);
          for (let index = 0; index < list.length; index += 1) {
            own.set(node.name, { Current: list[index], Index: index });
            own.set("Current", list[index]);
            own.set("Index", index);
            if ((await runFrom(target(node, "each"), node.id)) === "end") return "end";
          }
          for (const [key, had, value] of shadowed) {
            if (had) own.set(key, value);
            else own.delete(key);
          }
          next = target(node, "done");
          break;
        }
        case "navigate": {
          const screen = ctx.model.screens.find((entry) => entry.id === node.props.screenId);
          if (!screen) throw new Error(`${node.name} has no screen to go to.`);
          const carried: Record<string, unknown> = {};
          for (const input of screen.inputs) {
            const expression = (node.props[`in:${input.id}`] ?? "").trim();
            if (expression) carried[input.name] = evaluate(expression, scope());
          }
          ctx.navigate(screen.id, carried);
          next = target(node, "out");
          if (!next) return "end";
          break;
        }
        case "feedbackMessage": {
          const text = evaluate(node.props.message ?? "", scope());
          ctx.feedback(node.props.messageType || "info", typeof text === "string" ? text : String(text ?? ""));
          next = target(node, "out");
          break;
        }
        case "triggerEvent": {
          if (node.props.eventId) {
            const eventArgs: Record<string, unknown> = {};
            const eventDef = ctx.model.blocks
              .flatMap((b) => b.events)
              .find((ev) => ev.id === node.props.eventId);
            if (eventDef?.params && eventDef.params.length > 0) {
              for (const param of eventDef.params) {
                const expr = (node.props[`arg:${param.id}`] ?? "").trim();
                if (expr) eventArgs[param.name] = evaluate(expr, scope());
              }
            } else {
              for (const [k, expr] of Object.entries(node.props)) {
                if (k.startsWith("arg:") && expr.trim()) {
                  eventArgs[k.slice(4)] = evaluate(expr.trim(), scope());
                }
              }
            }
            ctx.trigger(node.props.eventId, eventArgs);
          }
          next = target(node, "out");
          break;
        }
        case "raiseException": {
          const rawMsg = (node.props.message ?? "").trim();
          let msg = rawMsg || `${node.name} failed.`;
          if (rawMsg) {
            try {
              const evaluated = evaluate(rawMsg, scope());
              if (evaluated !== undefined && evaluated !== null) msg = String(evaluated);
            } catch {
              msg = rawMsg;
            }
          }
          throw new Error(msg);
        }
        case "callServiceOperation": {
          const svcId = node.props.serviceId;
          const svc = ctx.model.services?.find((s) => s.id === svcId || s.projectId === svcId);
          const doFetch = ctx.fetch ?? (typeof globalThis.fetch === "function" ? globalThis.fetch.bind(globalThis) : undefined);
          if (!doFetch) throw new Error(`${node.name}: fetch is not available in this runtime.`);
          const rawPath = (node.props.path || "").trim();
          const method = (node.props.method || "").trim().toUpperCase();
          if (!rawPath || !method) {
            throw new Error(`${node.name}: missing service operation method or route path.`);
          }
          const seqKey = `${ctx.instanceId ?? "default"}:${action.id}:${node.id}`;
          const seq = (serviceCallSeq.get(seqKey) ?? 0) + 1;
          serviceCallSeq.set(seqKey, seq);

          const payload: Record<string, unknown> = {};
          for (const [k, expr] of Object.entries(node.props)) {
            if (k.startsWith("in:") && expr.trim()) {
              const rawKey = k.slice(3);
              const fieldName = node.props[`inName:${rawKey}`] || rawKey;
              payload[fieldName] = evaluate(expr.trim(), scope());
            }
          }
          const basePath = (node.props.basePath || svc?.basePath || "/api").replace(/\/+$/, "");
          let opPath = rawPath.replace(/^\/?/, "/");
          const remaining: Record<string, unknown> = {};
          for (const [k, v] of Object.entries(payload)) {
            const placeholder = `{${k}}`;
            if (opPath.includes(placeholder)) {
              opPath = opPath.split(placeholder).join(encodeURIComponent(String(v ?? "")));
            } else {
              remaining[k] = v;
            }
          }
          let url = opPath.startsWith("/api/") || basePath === "/api" && opPath.startsWith("/api")
            ? opPath
            : `${basePath}${opPath}`;
          const isQueryMethod = method === "GET" || method === "HEAD" || method === "DELETE";
          if (isQueryMethod && Object.keys(remaining).length > 0) {
            const qs = new URLSearchParams();
            for (const [k, v] of Object.entries(remaining)) {
              if (v !== undefined && v !== null) qs.set(k, String(v));
            }
            const qStr = qs.toString();
            if (qStr) url += (url.includes("?") ? "&" : "?") + qStr;
          }
          const init: RequestInit = {
            method,
            headers: { "Content-Type": "application/json" },
            ...(ctx.signal ? { signal: ctx.signal } : {}),
            ...(!isQueryMethod ? { body: JSON.stringify(remaining) } : {}),
          };
          let res: Response;
          try {
            res = await doFetch(url, init);
          } catch (err) {
            if (ctx.signal?.aborted) throw new ActionCancelledError();
            throw err;
          }
          if (ctx.signal?.aborted || serviceCallSeq.get(seqKey) !== seq) {
            throw new ActionCancelledError();
          }
          if (!res.ok) {
            throw new Error(`${node.name}: service request failed with status ${res.status}.`);
          }
          let body: unknown = null;
          try {
            body = await res.json();
          } catch {
            if (ctx.signal?.aborted) throw new ActionCancelledError();
            body = null;
          }
          if (ctx.signal?.aborted || serviceCallSeq.get(seqKey) !== seq) {
            throw new ActionCancelledError();
          }
          const bodyObj = body !== null && typeof body === "object" && !Array.isArray(body) ? (body as Record<string, unknown>) : undefined;
          for (const [k, varId] of Object.entries(node.props)) {
            if (!k.startsWith("out:") || !varId) continue;
            const rawOutKey = k.slice(4);
            const outKey = node.props[`outName:${rawOutKey}`] || rawOutKey;
            if (bodyObj && outKey in bodyObj) {
              write(varId, undefined, bodyObj[outKey]);
            } else if (outKey === "response" || outKey === "body") {
              write(varId, undefined, body);
            } else {
              throw new Error(`${node.name}: service response does not contain expected output "${outKey}".`);
            }
          }
          ctx.onAfterFetch?.();
          next = target(node, "out");
          break;
        }
        case "runServerAction": {
          const payload: Record<string, unknown> = {};
          for (const [k, expr] of Object.entries(node.props)) {
            if (k.startsWith("in:") && expr.trim()) {
              const rawKey = k.slice(3);
              const fieldName = node.props[`inName:${rawKey}`] || rawKey;
              payload[fieldName] = evaluate(expr.trim(), scope());
            }
          }
          own.set(node.name, { ok: true, ...payload });
          next = target(node, "out");
          break;
        }
        case "runClientAction": {
          const callee = ctx.model.actions.find((entry) => entry.id === node.props.actionId);
          if (!callee) throw new Error(`${node.name} has no action to run.`);
          const given: Record<string, unknown> = {};
          for (const input of callee.inputs) {
            const expression = (node.props[`in:${input.id}`] ?? "").trim();
            if (expression) given[input.name] = evaluate(expression, scope());
          }
          const result = await runAction(callee, given, ctx, depth + 1);
          for (const output of callee.outputs) {
            const variableId = node.props[`out:${output.id}`];
            if (variableId) write(variableId, undefined, result[output.name]);
          }
          next = target(node, "out");
          break;
        }
        default:
          throw new Error(`${node.name}: ${node.type} is not available in the browser.`);
      }
      currentId = next;
    }
    return "done";
  };

  try {
    if (start) probe?.node(action.id, start.id);
    await runFrom(start ? target(start, "out") : undefined);
  } catch (err) {
    if (err instanceof ActionCancelledError) {
      if (depth > 0) throw err;
      return {};
    }
    throw err;
  }
  return Object.fromEntries(action.outputs.map((output) => [output.name, own.get(output.name)]));
}
