import { HTTP_STATUSES, forbidsBody, needsLocation, readValidationErrors, supportsValidationErrors, validValidationErrors } from "./http-status";
import { asText, evaluate, truthy, type Scope } from "./expression";
import { entityActions } from "./attributes";
import { isCryptoOperation, isPasswordAlgorithm, type CryptoExecutor, type CryptoOperation, type CryptoRequest } from "./crypto";
import { classifyDuration, type SpanKind, type TraceRecorder } from "./profiler";
import { compileAggregateSql, compileRawSql, readSqlParams } from "./query";
import { entitySchema } from "./database";
import { cookieProblems, readCookies, setCookieHeader } from "./cookies";
import { formatSeconds, laterProblems, laterWaitSeconds, nextAttempt, readLater } from "./later";
import { approvalProblems, formatWorkflowDuration, readApproval, readWait, waitProblems, workflowUnitSeconds } from "./workflows";
import { casePort, isServiceNode, portLabel, readCases } from "./flow";
import { errorType, isLogSeverity, readLogAttributes, traceHttp, type FlowSpan, type FlowTelemetry, type LogSeverity, type SpanOutcome, type TelemetryAttributes } from "./flow-telemetry";
import type { ClientActionElement, EntityElement, ExternalServiceElement, FlowElement, FlowNode, LifecycleEvent, Parameter, ServerLogicElement, UiElement, ServiceOperation, ServiceProtocol, StructureElement, TypeRef, VariableElement } from "./model";
import type { Project } from "./project";
import { importedTables } from "./sharing";
import { backendUrlEnvName, runtimeProxyUrl } from "./service-env";
import { amqpSimulated, fetchUpstream, httpExchange, mcpExchange, mqttExchange, readUpstreamBody, RunError, streamExchange, UpstreamError, websocketExchange, type Outgoing, type Wire } from "./transports";
import { authLabel, protocolOf, sendsBody } from "./services";
import { operationTarget, structuresFor } from "./service-imports";
import { LIFECYCLE_EVENTS } from "./ui";

export type EntityActionKind =
  | "List"
  | "Get"
  | "GetForUpdate"
  | "Create"
  | "CreateOrUpdate"
  | "Update"
  | "Delete"
  | "Restore"
  | "DeletePermanently";

export interface EntityActionRequest {
  targetProjectId: string;
  targetProjectName: string;
  schema: string;
  table: string;
  entity: EntityElement;
  action: EntityActionKind;
  id?: string;
  search?: string;
  values?: Record<string, unknown>;
  signal?: AbortSignal;
}

export type EntityActionResult =
  | {
      ok: true;
      rows?: Record<string, unknown>[];
      count?: number;
      record?: Record<string, unknown> | null;
      found?: boolean;
      id?: string;
      durationMs?: number;
    }
  | { ok: false; message: string };

export type EntityActionExecutor = (request: EntityActionRequest) => Promise<EntityActionResult>;

export interface QueryExecutionRequest {
  targetProjectId: string;
  targetProjectName: string;
  engine: string;
  schema?: string;
  sql: string;
  params: (string | null)[];
  readOnly: boolean;
  maxRows?: number;
  signal?: AbortSignal;
}

export type QueryExecutionResult =
  | {
      ok: true;
      rows: Record<string, unknown>[];
      count: number;
      rowsAffected: number;
      truncated: boolean;
      durationMs: number;
    }
  | { ok: false; message: string };

export type QueryExecutor = (request: QueryExecutionRequest) => Promise<QueryExecutionResult>;

/** What a run writes: a step through a node, a Log Message, an HTTP call, how it ended, or what went wrong. */
export type RunLevel = "step" | "log" | "http" | "info" | "error" | "response";

export interface RunLine {
  level: RunLevel;
  text: string;
  depth: number;
  severity?: LogSeverity;
  /** More to read under the line, such as a request or response body. */
  detail?: string;
  /** Execution duration in milliseconds for timed steps (DB queries, summary). */
  durationMs?: number;
  /** Slow query indicator when durationMs exceeds industry thresholds (>=250ms warn, >=1000ms critical). */
  slow?: "warn" | "critical";
}

export interface RunCapture {
  ok: boolean;
  outputs: Record<string, unknown>;
  response?: { status: number; body: unknown; headers: Record<string, string | string[]> };
  errorMessage?: string;
  executedNodes: string[];
  executedNodeIds: string[];
  executedEdgeIds: string[];
}

export interface RunOptions {
  onLine: (line: RunLine) => void;
  /** For a service run on its own: the operation to call. The first one when left out. */
  operationId?: string;
  /** How calls are made. The browser's fetch unless a test gives its own. */
  fetch?: typeof fetch;
  /** The WebSocket for WebSocket and MQTT calls. The browser's unless a test gives its own. */
  webSocket?: typeof WebSocket;
  signal?: AbortSignal;
  telemetry?: FlowTelemetry;
  /** Roles of the caller supplied by the Debugger session. Empty by default. */
  roleIds?: readonly string[];
  /** Every project, so a Client Action can find the services it imports. Only the project itself when left out. */
  projects?: readonly Project[];
  /** What Client Variables, and a screen's or block's variables, hold, kept by whoever runs several actions one after another. */
  state?: Map<string, unknown>;
  /** Executes a Table Action against a real or mocked database. */
  runEntityAction?: EntityActionExecutor;
  /** Executes a parameterized Aggregate or raw SQL query against a real or mocked database. */
  runQuery?: QueryExecutor;
  /** Executes a Crypto node operation (password hashing, token generation, JWT signing/verifying). */
  runCrypto?: CryptoExecutor;
  /** Optional execution profiler collecting waterfall spans and bottleneck findings. */
  profiler?: TraceRecorder;
  /** Parent span ID when invoked under an outer Handler or Auth middleware span. */
  parentSpanId?: string | null;
  /** Optional caller-supplied input values keyed by input parameter name, used for test cases. */
  inputs?: ReadonlyMap<string, unknown> | Record<string, unknown>;
  /** Optional stub hook for white-box unit tests to mock calls to other actions. */
  onCallAction?: (
    callee: FlowElement,
    inputs: ReadonlyMap<string, unknown>,
  ) => Promise<{ handled: true; outputs: Record<string, unknown> } | { handled: false }>;
  /** Optional structured capture callback invoked when runFlow finishes. */
  onResult?: (capture: RunCapture) => void;
  /** When true (interactive prototype mode), imported backend service calls execute live against the target backend project. */
  liveBackend?: boolean;
  /** Invoked when a flow reaches a Navigate node. */
  onNavigate?: (screenId: string, inputs: Record<string, unknown>) => void;
  /** Invoked when a flow reaches a Feedback Message node. */
  onFeedback?: (kind: string, text: string) => void;
  /** Invoked when a Block Action triggers a block event so the parent screen can run its handler. */
  onTriggerEvent?: (eventId: string) => void;
}

class SimulatedResponse extends Error {
  constructor(public status: number, public body: unknown, public headers: Record<string, string | string[]> = {}, public failed = false) { super(`HTTP ${status}`); }
}
class RepositoryFailure extends Error {
  constructor(readonly original: unknown, readonly status: number) { super(`HTTP ${status}`); }
}

function repositoryFailure(error: unknown): RepositoryFailure {
  if (error instanceof RepositoryFailure) return error;
  if (!(error instanceof UpstreamError)) return new RepositoryFailure(error, 500);
  const status = error.status >= 500 && error.status <= 599 ? error.status : 502;
  return new RepositoryFailure(error, status);
}

function failedResponse(status: number, operation: string): UpstreamError | undefined {
  if (status >= 400) return new UpstreamError(`${operation} failed with ${status}.`, status, true);
}
function actionAttributes(action: FlowElement, operationId?: string): TelemetryAttributes {
  const operation = action.kind === "externalService" ? action.operations.find((entry) => entry.id === operationId) : undefined;
  return {
    "mawam.flow.name": action.name,
    "mawam.flow.kind": action.kind,
    ...(action.kind === "externalService" ? { "mawam.service.protocol": action.protocol } : {}),
    ...(operation ? { "mawam.service.operation": operation.name } : {}),
  };
}

function failureType(error: unknown): string {
  if (!(error instanceof UpstreamError)) return errorType(error);
  if (error.isResponse) return String(error.status);
  if (error.status === 504) return "timeout";
  return errorType(error);
}

const ENTITY_ACTION_SET = new Set<string>([
  "List",
  "Get",
  "GetForUpdate",
  "Create",
  "CreateOrUpdate",
  "Update",
  "Delete",
  "Restore",
  "DeletePermanently",
]);

const SENSITIVE_KEY_RE = /password|passwd|secret|token|hash|authorization|cookie|credential|apikey|api_key|privatekey|private_key|ssn|nik|npwp|salary/i;

function redactSensitive(value: unknown, depth = 0): unknown {
  if (depth > 6 || value === null || value === undefined || typeof value !== "object") return value;
  if (Array.isArray(value)) return value.map((item) => redactSensitive(item, depth + 1));
  const out: Record<string, unknown> = {};
  for (const [key, val] of Object.entries(value as Record<string, unknown>)) {
    if (SENSITIVE_KEY_RE.test(key) && val !== "" && val !== null && val !== undefined) {
      out[key] = "[REDACTED]";
    } else {
      out[key] = redactSensitive(val, depth + 1);
    }
  }
  return out;
}

function redactOutputValue(name: string, value: unknown): unknown {
  if (SENSITIVE_KEY_RE.test(name) && value !== "" && value !== null && value !== undefined && typeof value !== "object") {
    return "[REDACTED]";
  }
  return redactSensitive(value);
}

function isPlainObject(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function resolveEntityTarget(
  project: Project,
  projects: readonly Project[],
  entityId: string,
): { entity: EntityElement; targetProject: Project; schema: string } | null {
  const own = project.elements.find((element): element is EntityElement => element.kind === "entity" && element.id === entityId);
  if (own) {
    return { entity: own, targetProject: project, schema: entitySchema(own, project) };
  }
  const imported = importedTables(project, projects).find((entry) => entry.entity.id === entityId);
  if (imported) {
    return { entity: imported.entity, targetProject: imported.source, schema: entitySchema(imported.entity, imported.source) };
  }
  return null;
}

function evalFilterId(raw: string | undefined, scope: Scope): string {
  const trimmed = (raw ?? "").trim();
  if (!trimmed) return "";
  const expr = trimmed.replace(/^Id\s*=\s*/i, "").trim();
  if (!expr) return "";
  return asText(evaluate(expr, scope)).trim();
}

function evalValues(raw: string | undefined, scope: Scope, nodeName: string): Record<string, unknown> {
  const trimmed = (raw ?? "").trim();
  if (!trimmed) return {};
  if (trimmed.startsWith("{")) {
    let parsed: unknown;
    try {
      parsed = JSON.parse(trimmed);
    } catch {
      throw new RunError(`${nodeName}: Values to set is not valid JSON.`);
    }
    if (!isPlainObject(parsed)) throw new RunError(`${nodeName}: Values to set must be an object.`);
    return parsed;
  }
  const evaluated = evaluate(trimmed, scope);
  if (!isPlainObject(evaluated)) throw new RunError(`${nodeName}: Values to set must evaluate to a record object.`);
  return evaluated;
}

function describeEntityOutcome(
  qualifiedTable: string,
  action: EntityActionKind,
  request: EntityActionRequest,
  res: Extract<EntityActionResult, { ok: true }>,
): string {
  const prefix = `${qualifiedTable}.${action}`;
  switch (action) {
    case "List":
      return `${prefix} -> ${res.count ?? (res.rows?.length ?? 0)} row(s)`;
    case "Get":
    case "GetForUpdate":
      return res.found ? `${prefix} -> found (Id=${request.id})` : `${prefix} -> not found (Id=${request.id})`;
    case "Create":
    case "CreateOrUpdate":
      return `${prefix} -> Id=${res.id ?? ""}`;
    case "Update":
      return `${prefix} -> updated Id=${res.id ?? request.id ?? ""}`;
    case "Delete":
      return request.entity.deleteMode === "soft"
        ? `${prefix} -> soft-deleted Id=${res.id ?? request.id ?? ""}`
        : `${prefix} -> deleted Id=${res.id ?? request.id ?? ""}`;
    case "Restore":
      return `${prefix} -> restored Id=${res.id ?? request.id ?? ""}`;
    case "DeletePermanently":
      return `${prefix} -> permanently deleted Id=${res.id ?? request.id ?? ""}`;
  }
}

const MAX_STEPS = 2000;
const MAX_DEPTH = 8;
/** A scheduled run that schedules another has to stop somewhere, or a Debugger run would never end. */
const MAX_SCHEDULED_RUNS = 200;

type Typed = TypeRef & { item?: TypeRef };

/** What a variable holds before anything is assigned: empty text, zero, False, an empty list, a structure of those. */
export function defaultOf(type: Typed, structures: readonly StructureElement[], depth = 0): unknown {
  switch (type.dataType) {
    case "integer":
    case "longInteger":
    case "decimal":
    case "currency":
      return 0;
    case "boolean":
      return false;
    case "list":
      return [];
    case "record":
      return {};
    case "structure": {
      const structure = structures.find((entry) => entry.id === type.refStructureId);
      if (!structure || depth > 6) return {};
      return Object.fromEntries(structure.attributes.map((field) => [field.name, defaultOf(field, structures, depth + 1)]));
    }
    default:
      return "";
  }
}

/**
 * What a variable holds before anything is assigned or stored: its starting value when it has one (a structure or a
 * list may carry mock data as JSON until a backend is connected), otherwise the empty value of its type.
 */
export function startingValue(variable: Typed & { value?: string }, structures: readonly StructureElement[]): unknown {
  const text = (variable.value ?? "").trim();
  if (text && (variable.dataType === "structure" || variable.dataType === "list")) {
    try {
      return fromJson(JSON.parse(text), variable, structures);
    } catch {
      // A value that is not JSON is reported by the checks; here it is as good as none.
    }
  }
  return defaultOf(variable, structures);
}

/** Reads JSON into the shape a structure has: fields it names are filled, the rest start empty, extra keys are left out. */
export function fromJson(value: unknown, type: Typed, structures: readonly StructureElement[], depth = 0): unknown {
  switch (type.dataType) {
    case "integer":
    case "longInteger":
    case "decimal":
    case "currency": {
      const n = typeof value === "number" ? value : typeof value === "string" && value.trim() !== "" ? Number(value) : 0;
      if (Number.isNaN(n)) return 0;
      return type.dataType === "integer" || type.dataType === "longInteger" ? Math.trunc(n) : n;
    }
    case "boolean":
      return value === true || (typeof value === "string" && value.toLowerCase() === "true");
    case "list":
      return Array.isArray(value) ? value.map((entry) => fromJson(entry, type.item ?? { dataType: "text" }, structures, depth + 1)) : [];
    case "structure": {
      const structure = structures.find((entry) => entry.id === type.refStructureId);
      if (!structure || depth > 6) return value ?? {};
      const source = typeof value === "object" && value !== null && !Array.isArray(value) ? (value as Record<string, unknown>) : {};
      return Object.fromEntries(
        structure.attributes.map((field) => {
          const key = Object.keys(source).find((entry) => entry === field.name) ?? Object.keys(source).find((entry) => entry.toLowerCase() === field.name.toLowerCase());
          return [field.name, key === undefined ? defaultOf(field, structures, depth + 1) : fromJson(source[key], field, structures, depth + 1)];
        }),
      );
    }
    case "record":
      return typeof value === "object" && value !== null ? value : {};
    default:
      return value === undefined || value === null ? "" : typeof value === "object" ? JSON.stringify(value) : String(value);
  }
}

/** Sets data.year inside an object, making the objects on the way when they are not there. */
function setField(target: Record<string, unknown>, path: string, value: unknown): void {
  const parts = path.split(".").filter(Boolean);
  if (parts.length === 0) throw new RunError("A field needs a name.");
  let at: Record<string, unknown> = target;
  for (const part of parts.slice(0, -1)) {
    const key = Object.keys(at).find((entry) => entry === part) ?? Object.keys(at).find((entry) => entry.toLowerCase() === part.toLowerCase()) ?? part;
    const inner = at[key];
    if (typeof inner !== "object" || inner === null || Array.isArray(inner)) at[key] = {};
    at = at[key] as Record<string, unknown>;
  }
  const last = parts[parts.length - 1];
  const key = Object.keys(at).find((entry) => entry === last) ?? Object.keys(at).find((entry) => entry.toLowerCase() === last.toLowerCase()) ?? last;
  at[key] = value;
}

function toInputMap(
  inputs: ReadonlyMap<string, unknown> | Record<string, unknown> | undefined,
): ReadonlyMap<string, unknown> | undefined {
  if (!inputs) return undefined;
  if (inputs instanceof Map) return inputs as ReadonlyMap<string, unknown>;
  if (
    typeof (inputs as ReadonlyMap<string, unknown>).forEach === "function" &&
    typeof (inputs as ReadonlyMap<string, unknown>).has === "function"
  ) {
    return inputs as ReadonlyMap<string, unknown>;
  }
  return new Map(Object.entries(inputs as Record<string, unknown>));
}

/**
 * Runs a flow from Start to End, the way the published backend would, and says what happens on the way.
 * REST and HTTP Stream calls are made for real from the browser; nothing here reaches a database. Resolves
 * true when the flow reaches an End.
 */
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
  const call = async (service: ExternalServiceElement, operation: ServiceOperation, scope: Scope, depth: number, span?: FlowSpan): Promise<{ status: number; body: string }> => {
    const def = protocolOf(service.protocol);
    if (service.tls.mode === "mtls") throw new RunError("Mutual TLS needs the backend: a browser cannot present a client certificate from here.");
    // Every service uses TLS, and a run does not wait for the checks, so what it sends is never sent in the clear.
    const secure = { rest: "https://", httpStream: "https://", mcp: "https://", websocket: "wss://" } as Partial<Record<ServiceProtocol, string>>;
    const scheme = secure[service.protocol];
    if (scheme && !service.address.toLowerCase().startsWith(scheme)) {
      throw new RunError(`${service.name} must start with ${scheme}. ${def.label} is only called over a secure connection.`);
    }
    const wire: Wire = {
      emit: (level, text, detail) => emit(level, text, depth, detail),
      fetch: span ? traceHttp(doFetch, span, options.signal) : doFetch,
      webSocket: options.webSocket ?? (typeof WebSocket === "undefined" ? undefined : WebSocket),
      signal: options.signal,
    };

    let route = operation.route;
    const query = new URLSearchParams();
    const headers: Record<string, string> = { Accept: "application/json" };
    const hidden: string[] = [];
    const cookies: string[] = [];
    const environmentValue = (id: string, what: string): string => {
      const found = project.elements.find((element) => element.id === id) as VariableElement | undefined;
      if (!found) throw new RunError(`${service.name} has no Environment variable for ${what}.`);
      return found.value;
    };
    // What goes with every call, then what this operation adds. A value read from an Environment variable stays out of the log.
    for (const entry of service.headers) {
      headers[entry.name.trim()] = entry.fromEnvironment ? environmentValue(entry.value, `the ${entry.name} header`) : entry.value;
      if (entry.fromEnvironment) hidden.push(entry.name.trim());
    }
    for (const entry of service.cookies) cookies.push(`${entry.name.trim()}=${encodeURIComponent(entry.fromEnvironment ? environmentValue(entry.value, `the ${entry.name} cookie`) : entry.value)}`);
    for (const param of operation.params ?? []) {
      const expression = param.value ?? "";
      if (expression.trim() === "") continue;
      const value = asText(evaluate(expression, scope));
      if (param.in === "path") route = route.split(`{${param.name}}`).join(encodeURIComponent(value));
      else if (param.in === "query") query.set(param.name, value);
      else if (param.in === "cookie") cookies.push(`${param.name}=${encodeURIComponent(value)}`);
      else headers[param.name] = value;
    }

    const auth = service.auth;
    let credentials: { username: string; password: string } | undefined;
    if (auth.type === "basic") {
      const username = secretOf(service, "username");
      const password = secretOf(service, "password");
      credentials = { username, password };
      headers.Authorization = `Basic ${btoa(`${username}:${password}`)}`;
      hidden.push("Authorization");
    } else if (auth.type === "bearer") {
      headers.Authorization = `Bearer ${secretOf(service, "token")}`;
      hidden.push("Authorization");
    } else if (auth.type === "apiKey") {
      if (auth.keyIn === "query") query.set(auth.keyName, secretOf(service, "key"));
      else headers[auth.keyName] = secretOf(service, "key");
      hidden.push(auth.keyName);
    } else if (auth.type === "cookie") {
      cookies.push(`${auth.keyName}=${encodeURIComponent(secretOf(service, "cookie"))}`);
    } else if (auth.type === "oauth2") {
      if (!/^https:\/\//i.test(auth.tokenUrl.trim())) throw new RunError("The token URL must start with https://, since the client secret goes to it.");
      const form = new URLSearchParams({ grant_type: "client_credentials", client_id: secretOf(service, "clientId"), client_secret: secretOf(service, "clientSecret") });
      if (auth.scope.trim()) form.set("scope", auth.scope.trim());
      emit("http", `POST ${auth.tokenUrl} (get a token)`, depth);
      const tokenResponse = await fetchUpstream(wire, auth.tokenUrl, { method: "POST", headers: { "Content-Type": "application/x-www-form-urlencoded" }, body: form });
      if (!tokenResponse.ok) throw new UpstreamError(`The token URL returned HTTP ${tokenResponse.status}.`, tokenResponse.status, true);
      const text = await readUpstreamBody(wire, tokenResponse);
      let token: { access_token?: unknown } | null = null;
      try {
        token = JSON.parse(text);
      } catch {
        // An unreadable token response is a bad response from the upstream.
      }
      if (typeof token?.access_token !== "string" || !token.access_token) {
        throw new UpstreamError(`The token URL answered ${tokenResponse.status} and gave no access token.`, 502);
      }
      headers.Authorization = `Bearer ${token.access_token}`;
      hidden.push("Authorization");
    }

    // A browser keeps the Cookie header to itself, so a call with cookies can only be tried against the backend.
    if (cookies.length > 0) throw new RunError("A browser cannot send cookies: it sets the Cookie header itself. This call needs the backend, which is not connected yet.");

    const body = sendsBody(service.protocol, operation) && (operation.body ?? "").trim() !== "" ? asText(evaluate(operation.body ?? "", scope)) : undefined;
    const withQuery = (address: string) => {
      const url = new URL(address);
      for (const [key, value] of query) url.searchParams.set(key, value);
      const shown = new URL(url);
      if (auth.type === "apiKey" && auth.keyIn === "query") shown.searchParams.set(auth.keyName, "••••");
      return { url: url.toString(), shown: shown.toString() };
    };
    const outgoing = (method: string, address: string, extra: Record<string, string> = {}): Outgoing => {
      const where = withQuery(address);
      return { method, ...where, headers: { ...headers, ...extra, ...(body ? { "Content-Type": "application/json" } : {}) }, ...(body ? { body } : {}), hidden };
    };
    // A browser cannot put headers on a WebSocket, so only what travels in the address (a key in the query) can sign in.
    const needsHeaders = () => {
      if (service.headers.length > 0) throw new RunError(`A browser cannot send headers over a WebSocket. Remove the ${service.headers[0].name} header to try it here.`);
      if (auth.type !== "none" && !(auth.type === "apiKey" && auth.keyIn === "query")) {
        throw new RunError(`A browser cannot send ${authLabel(auth.type, service.protocol)} over a WebSocket, because it cannot set headers there. Use an API key sent in the query instead.`);
      }
    };
    const httpAddress = (path: string) => service.address.replace(/\/+$/, "") + path;

    switch (service.protocol) {
      case "rest":
        return httpExchange(wire, outgoing(def.usesHttpMethod ? operation.httpMethod : "POST", httpAddress(route)));
      case "httpStream":
        return streamExchange(wire, outgoing(def.usesHttpMethod ? operation.httpMethod : "GET", httpAddress(route)));
      case "mcp":
        return mcpExchange(wire, outgoing("POST", httpAddress("")), operation.name);
      case "grpc": {
        // A browser cannot speak gRPC itself, but it can speak Connect, which carries the same calls as JSON over HTTP.
        if (route.trim() === "") throw new RunError(`${operation.name} needs the method to call, such as connectrpc.eliza.v1.ElizaService/Say.`);
        const call = outgoing("POST", `https://${service.address}/${route.replace(/^\/+/, "")}`, { "Connect-Protocol-Version": "1", "Content-Type": "application/json" });
        return httpExchange(wire, { ...call, body: call.body ?? "{}" });
      }
      case "websocket": {
        needsHeaders();
        const where = withQuery(service.address);
        // With no body, the message is its type, such as "ping".
        return websocketExchange(wire, where.url, where.shown, body ?? route);
      }
      case "mqtt": {
        if (auth.type !== "none" && auth.type !== "basic") needsHeaders();
        if (!/^wss:\/\//.test(service.address)) throw new RunError("A browser reaches an MQTT broker over a WebSocket. Use an address like wss://broker.emqx.io:8084/mqtt.");
        const where = withQuery(service.address);
        return mqttExchange(wire, where.url, where.shown, route, body ?? "", credentials);
      }
      case "amqp":
        return amqpSimulated(wire, service.address, route, body ?? "");
    }
  };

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
        scope.set(element.name, clientState.has(element.id) ? clientState.get(element.id) : defaultOf(element as VariableElement, structures));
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
            if (!options.runCrypto) {
              throw new RunError(`${node.name}: Crypto operations require the backend runner.`);
            }
            const op = node.props.operation?.trim() ?? "";
            if (!isCryptoOperation(op)) {
              throw new RunError(`${node.name}: choose a Crypto operation before running.`);
            }
            const kind = op as CryptoOperation;
            const request: CryptoRequest = { operation: kind, signal: options.signal };

            const resolveSecret = () => {
              const envId = node.props.secretEnvId?.trim() ?? "";
              const found = project.elements.find((element) => element.kind === "siteProperty" && element.id === envId) as VariableElement | undefined;
              if (!found || !found.value) {
                throw new RunError(`${node.name}: configure a non-empty Environment variable for the JWT secret.`);
              }
              return found.value;
            };

            if (kind === "HashPassword") {
              const alg = node.props.algorithm?.trim() || "argon2id";
              if (!isPasswordAlgorithm(alg)) throw new RunError(`${node.name}: unsupported password algorithm "${alg}".`);
              const rawInput = withContext(node, () => evalText(node, "input"));
              if (!rawInput) throw new RunError(`${node.name}: password input cannot be empty.`);
              request.algorithm = alg;
              request.input = rawInput;
            } else if (kind === "VerifyPassword") {
              const rawInput = withContext(node, () => evalText(node, "input"));
              const storedHash = withContext(node, () => evalText(node, "hash"));
              request.input = rawInput;
              request.hash = storedHash;
            } else if (kind === "GenerateToken") {
              request.bytes = 32;
            } else if (kind === "HashToken") {
              const rawInput = withContext(node, () => evalText(node, "input"));
              if (!rawInput) throw new RunError(`${node.name}: token input cannot be empty.`);
              request.input = rawInput;
            } else if (kind === "SignJWT") {
              request.payload = withContext(node, () => evalValues(node.props.input, scope, node.name));
              request.secret = resolveSecret();
              if (node.props.expiresIn?.trim()) {
                const exp = Number(node.props.expiresIn.trim());
                if (!Number.isFinite(exp) || exp <= 0) throw new RunError(`${node.name}: Expires in (s) must be a positive number.`);
                request.expiresIn = Math.trunc(exp);
              }
            } else if (kind === "VerifyJWT") {
              request.input = withContext(node, () => evalText(node, "input"));
              request.secret = resolveSecret();
            }

            const res = await options.runCrypto(request);
            if (options.signal?.aborted) throw new RunError("Stopped by user.");
            if (!res.ok) throw new RunError(`${node.name}: ${res.message}`);

            switch (kind) {
              case "HashPassword":
                scope.set(`${node.name}.Hash`, res.hash ?? "");
                emit("info", `${node.name}: HashPassword (${request.algorithm}) -> [redacted input]`, depth);
                break;
              case "VerifyPassword":
                scope.set(`${node.name}.Valid`, Boolean(res.valid));
                emit("info", `${node.name}: VerifyPassword -> ${Boolean(res.valid)}`, depth);
                break;
              case "GenerateToken":
                scope.set(`${node.name}.Token`, res.token ?? "");
                emit("info", `${node.name}: GenerateToken -> [32-byte token]`, depth);
                break;
              case "HashToken":
                scope.set(`${node.name}.Hash`, res.hash ?? "");
                emit("info", `${node.name}: HashToken (SHA-256) -> [redacted hash]`, depth);
                break;
              case "SignJWT":
                scope.set(`${node.name}.Token`, res.token ?? "");
                emit("info", `${node.name}: SignJWT (HS256) -> [signed JWT]`, depth);
                break;
              case "VerifyJWT":
                scope.set(`${node.name}.Valid`, Boolean(res.valid));
                scope.set(`${node.name}.Payload`, res.payload ?? null);
                emit("info", `${node.name}: VerifyJWT (HS256) -> valid=${Boolean(res.valid)}`, depth);
                break;
            }
            next = target(node, "out");
            break;
          }
          case "forEach": {
            const list = withContext(node, () => evaluate(node.props.source ?? "", scope));
            if (!Array.isArray(list)) throw new RunError(`${node.name}: the record list is not a list.`);
            nodeIterations = list.length;
            nodeDetail = `${list.length} item(s)`;
            for (let index = 0; index < list.length; index += 1) {
              scope.set(node.name, { Current: list[index], Index: index });
              const result = await runFrom(target(node, "each"), node.id, nodeProfileId ?? loopParentId);
              if (result === "end") return "end";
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
            const carried = event.params.flatMap((param) => {
              const expression = node.props[`arg:${param.id}`] ?? "";
              return expression.trim() ? [[param.name, withContext(node, () => evaluate(expression, scope))] as const] : [];
            });
            emit("info", `${block.name} triggered ${event.name}`, depth, carried.length > 0 ? JSON.stringify(Object.fromEntries(carried), null, 2) : undefined);
            options.onTriggerEvent?.(event.id);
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
            const found = operationTarget(project, projects, node.props.serviceId, node.props.operationId);
            if (!found) throw new RunError(`${node.name} has no operation to call.`);
            const verb = protocolOf(found.service.protocol).usesHttpMethod ? `${found.operation.httpMethod} ` : "";
            const where = `${verb}${found.service.address}${found.operation.route}`;
            if (found.own && found.action) {
              emit("info", `Calling ${found.service.name}.${found.operation.name} (${where})`, depth);
              const done = await runAction(found.action, depth + 1, { inputs: inputsFor(node, found.action) }, span);
              takeOutputs(node, found.action, done.scope);
            } else if (options.liveBackend && !found.own) {
              const envVarName = backendUrlEnvName(found.source);
              const envVarEl = project.elements.find(
                (entry): entry is VariableElement => entry.kind === "siteProperty" && entry.name === envVarName,
              );
              const baseUrl = (envVarEl?.value?.trim() || runtimeProxyUrl(found.source.id)).replace(/\/+$/, "");
              const method = (protocolOf(found.service.protocol).usesHttpMethod ? found.operation.httpMethod : "POST").toUpperCase();
              const inputMap = found.action ? inputsFor(node, found.action) : new Map<string, unknown>();
              const firstInput = inputMap.size > 0 ? inputMap.values().next().value : undefined;
              const inputObj = isPlainObject(firstInput) ? firstInput : undefined;
              let resolvedRoute = found.operation.route.replace(/\{([^}]+)\}/g, (_m, key: string) => {
                if (inputObj) {
                  for (const [k, v] of Object.entries(inputObj)) {
                    if (k.toLowerCase() === key.toLowerCase() && v !== undefined && v !== null) {
                      return encodeURIComponent(String(v));
                    }
                  }
                }
                return encodeURIComponent(key);
              });
              if (!resolvedRoute.startsWith("/")) resolvedRoute = "/" + resolvedRoute;
              const serviceAddr = found.service.address.startsWith("/") ? found.service.address.replace(/\/+$/, "") : "/" + found.service.address.replace(/\/+$/, "");
              const targetUrl = `${baseUrl}${serviceAddr}${resolvedRoute}`;
              emit("http", `${method} ${targetUrl}`, depth);

              const fetchFn = options.fetch ?? fetch;
              const hasBody = method !== "GET" && method !== "HEAD" && firstInput !== undefined;
              const res = await fetchFn(targetUrl, {
                method,
                credentials: "include",
                headers: hasBody ? { "Content-Type": "application/json" } : undefined,
                body: hasBody ? JSON.stringify(firstInput) : undefined,
                signal: options.signal,
              });
              const rawText = await res.text();
              let parsedBody: unknown = undefined;
              if (rawText.trim()) {
                try {
                  parsedBody = JSON.parse(rawText);
                } catch {
                  parsedBody = rawText;
                }
              }
              if (!res.ok) {
                const errObj = isPlainObject(parsedBody) ? parsedBody : undefined;
                if (res.status === 503 && errObj?.error === "runtime_stopped") {
                  throw new RunError(`Server "${found.source.name}" sedang mati. Nyalakan server di 1-Click Publish -> Start Server.`);
                }
                const errMsg =
                  (typeof errObj?.detail === "string" && errObj.detail) ||
                  (typeof errObj?.message === "string" && errObj.message) ||
                  (typeof errObj?.title === "string" && errObj.title) ||
                  `HTTP ${res.status}`;
                throw new RunError(errMsg);
              }
              if (found.action) {
                const outScope = new Map<string, unknown>();
                for (const output of found.action.outputs) {
                  outScope.set(output.name, parsedBody);
                }
                takeOutputs(node, found.action, outScope);
              }
            } else {
              // The service belongs to another project, and nothing here runs it. The call is shown and the outputs keep their defaults.
              emit("info", `Would call ${found.service.name}.${found.operation.name} (${where}) of ${found.source.name}. That backend is not connected here, so the outputs keep their defaults.`, depth);
            }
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
            if (!options.runEntityAction) {
              throw new RunError(`${node.name}: a Table Action needs the backend and its database, which are not connected yet.`);
            }
            const entityId = node.props.entityId?.trim() ?? "";
            const chosen = node.props.action?.trim() ?? "";
            if (!entityId) throw new RunError(`${node.name}: choose a Table before running.`);
            if (!chosen || !ENTITY_ACTION_SET.has(chosen)) {
              throw new RunError(`${node.name}: choose a valid Table Action before running.`);
            }
            const targetInfo = resolveEntityTarget(project, projects, entityId);
            if (!targetInfo) throw new RunError(`${node.name}: the selected table no longer exists.`);
            const { entity, targetProject, schema } = targetInfo;
            if (!targetProject.database) {
              throw new RunError(`${node.name}: ${targetProject.name} has no database connection configured.`);
            }
            if (!entityActions(entity).includes(chosen)) {
              throw new RunError(`${node.name}: ${entity.name} does not support ${chosen}.`);
            }
            const kind = chosen as EntityActionKind;
            const request: EntityActionRequest = {
              targetProjectId: targetProject.id,
              targetProjectName: targetProject.name,
              schema,
              table: entity.name,
              entity,
              action: kind,
              signal: options.signal,
            };
            if (kind === "List") {
              const search = node.props.filter?.trim() ? withContext(node, () => evalText(node, "filter")).trim() : "";
              if (search) request.search = search;
            } else if (kind === "Get" || kind === "GetForUpdate" || kind === "Update" || kind === "Delete" || kind === "Restore" || kind === "DeletePermanently") {
              const id = withContext(node, () => evalFilterId(node.props.filter, scope));
              if (!id) throw new RunError(`${node.name}: ${kind} requires a record Id in Record filter.`);
              request.id = id;
            }
            if (kind === "Create" || kind === "CreateOrUpdate" || kind === "Update") {
              request.values = withContext(node, () => evalValues(node.props.values, scope, node.name));
              if (kind === "CreateOrUpdate") {
                const filterId = withContext(node, () => evalFilterId(node.props.filter, scope));
                const valueId = request.values.Id !== undefined && request.values.Id !== null ? String(request.values.Id).trim() : "";
                const candidate = filterId || (valueId && valueId !== "0" ? valueId : "");
                if (candidate) request.id = candidate;
              }
            }
            const res = await options.runEntityAction(request);
            if (options.signal?.aborted) throw new RunError("Stopped by user.");
            if (!res.ok) throw new RunError(`${node.name}: ${res.message}`);
            switch (kind) {
              case "List": {
                const rows = res.rows ?? [];
                const count = res.count ?? rows.length;
                scope.set(`${node.name}.List`, rows);
                scope.set(`${node.name}.Count`, count);
                break;
              }
              case "Get":
              case "GetForUpdate":
                scope.set(`${node.name}.Record`, res.record ?? null);
                scope.set(`${node.name}.Found`, Boolean(res.found));
                break;
              case "Create":
              case "CreateOrUpdate":
                scope.set(`${node.name}.Id`, res.id ?? "");
                scope.set(`${node.name}.Record`, res.record ?? null);
                break;
              case "Update":
              case "Delete":
              case "Restore":
              case "DeletePermanently":
                scope.set(`${node.name}.Id`, res.id ?? request.id ?? "");
                break;
            }
            const qualifiedTable = schema ? `${schema}.${entity.name}` : entity.name;
            nodeDbMs = res.durationMs;
            nodeDetail = `${qualifiedTable}.${kind}`;
            const eSev = res.durationMs !== undefined ? classifyDuration(res.durationMs) : "fast";
            const eSlow = eSev === "warn" || eSev === "critical" ? eSev : undefined;
            options.onLine({
              level: "info",
              text: describeEntityOutcome(qualifiedTable, kind, request, res),
              depth,
              ...(res.durationMs !== undefined ? { durationMs: res.durationMs } : {}),
              ...(eSlow ? { slow: eSlow } : {}),
            });
            next = target(node, "out");
            break;
          }
          case "aggregate": {
            if (!options.runQuery) {
              throw new RunError(`${node.name}: an Aggregate needs the backend and its database, which are not connected yet.`);
            }
            const entityId = node.props.entityId?.trim() ?? "";
            if (!entityId) throw new RunError(`${node.name}: choose a Primary Table before running.`);
            const targetInfo = resolveEntityTarget(project, projects, entityId);
            if (!targetInfo) throw new RunError(`${node.name}: the selected table no longer exists.`);
            const { entity, targetProject, schema } = targetInfo;
            if (!targetProject.database) {
              throw new RunError(`${node.name}: ${targetProject.name} has no database connection configured.`);
            }
            const entityMap = new Map<string, { entity: EntityElement; schema: string }>();
            for (const e of project.elements) {
              if (e.kind === "entity") entityMap.set(e.id, { entity: e, schema: entitySchema(e, project) });
            }
            for (const imp of importedTables(project, projects)) {
              if (!entityMap.has(imp.entity.id)) {
                entityMap.set(imp.entity.id, { entity: imp.entity, schema: entitySchema(imp.entity, imp.source) });
              }
            }
            const compiled = withContext(node, () =>
              compileAggregateSql({
                entity,
                primarySchema: schema,
                entityMap,
                props: node.props,
                engine: targetProject.database!.engine,
                evaluateExpr: (expr) => evaluate(expr, scope),
              }),
            );
            if (compiled.error) throw new RunError(`${node.name}: ${compiled.error}`);
            const res = await options.runQuery({
              targetProjectId: targetProject.id,
              targetProjectName: targetProject.name,
              engine: targetProject.database.engine,
              schema: schema || undefined,
              sql: compiled.sql,
              params: compiled.params,
              readOnly: true,
              maxRows: node.props.maxRecords?.trim() ? Number(node.props.maxRecords.trim()) : undefined,
              signal: options.signal,
            });
            if (!res.ok) throw new RunError(`${node.name}: ${res.message}`);
            const rows = res.rows;
            const currentRow = rows[0] ?? {};
            scope.set(`${node.name}.List`, rows);
            scope.set(`${node.name}.Current`, currentRow);
            scope.set(`${node.name}.Count`, res.count);
            scope.set(`${node.name}.Empty`, rows.length === 0);
            nodeDbMs = res.durationMs;
            nodeDetail = `${entity.name} (${rows.length} row(s))`;
            const aggSev = classifyDuration(res.durationMs);
            const aggSlow = aggSev === "warn" || aggSev === "critical" ? aggSev : undefined;
            options.onLine({
              level: "info",
              text: `${entity.name} Aggregate -> ${rows.length} row(s) in ${res.durationMs}ms`,
              depth,
              durationMs: res.durationMs,
              ...(aggSlow ? { slow: aggSlow } : {}),
            });
            next = target(node, "out");
            break;
          }
          case "sql": {
            if (!options.runQuery) {
              throw new RunError(`${node.name}: a SQL node needs the backend and its database, which are not connected yet.`);
            }
            const sqlTemplate = node.props.sql?.trim() ?? "";
            if (!sqlTemplate) throw new RunError(`${node.name}: enter a SQL query before running.`);
            const entityId = node.props.entityId?.trim() ?? "";
            let targetProject = project;
            let schema = "";
            if (entityId) {
              const targetInfo = resolveEntityTarget(project, projects, entityId);
              if (!targetInfo) throw new RunError(`${node.name}: the selected table no longer exists.`);
              targetProject = targetInfo.targetProject;
              schema = targetInfo.schema;
            } else if (!targetProject.database) {
              const firstImported = importedTables(project, projects).find((imp) => Boolean(imp.source.database));
              if (firstImported) {
                targetProject = firstImported.source;
                schema = entitySchema(firstImported.entity, firstImported.source);
              }
            }
            if (!targetProject.database) {
              throw new RunError(`${node.name}: ${targetProject.name} has no database connection configured.`);
            }
            const declared = readSqlParams(node.props);
            const compiled = withContext(node, () =>
              compileRawSql(sqlTemplate, declared, targetProject.database!.engine, (expr) => evaluate(expr, scope)),
            );
            if (compiled.missingParams.length > 0) {
              throw new RunError(`${node.name}: missing parameter binding(s) for @${compiled.missingParams.join(", @")}.`);
            }
            const readOnly = node.props.readOnly !== "false";
            const res = await options.runQuery({
              targetProjectId: targetProject.id,
              targetProjectName: targetProject.name,
              engine: targetProject.database.engine,
              schema: schema || undefined,
              sql: compiled.sql,
              params: compiled.params,
              readOnly,
              maxRows: node.props.maxRows?.trim() ? Number(node.props.maxRows.trim()) : undefined,
              signal: options.signal,
            });
            if (!res.ok) throw new RunError(`${node.name}: ${res.message}`);
            const rows = res.rows;
            scope.set(`${node.name}.List`, rows);
            scope.set(`${node.name}.Current`, rows[0] ?? {});
            scope.set(`${node.name}.Count`, res.count);
            scope.set(`${node.name}.Empty`, rows.length === 0);
            scope.set(`${node.name}.RowsAffected`, res.rowsAffected);
            nodeDbMs = res.durationMs;
            nodeDetail = `${rows.length} row(s), ${res.rowsAffected} affected`;
            const sqlSev = classifyDuration(res.durationMs);
            const sqlSlow = sqlSev === "warn" || sqlSev === "critical" ? sqlSev : undefined;
            options.onLine({
              level: "info",
              text: `SQL -> ${rows.length} row(s), ${res.rowsAffected} affected in ${res.durationMs}ms`,
              depth,
              durationMs: res.durationMs,
              ...(sqlSlow ? { slow: sqlSlow } : {}),
            });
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

/** The order a screen or block goes through its lifecycle in when it opens, and leaves. */
const LIFECYCLE_ORDER: readonly LifecycleEvent[] = ["onInitialize", "onAfterFetch", "onReady", "onRender", "onDestroy"];

/**
 * Runs what a screen or block's lifecycle events run, in the order they happen, as if it opened and then closed.
 * What the handlers set stays set for the ones after, as it does in the browser. Stops at the first that fails.
 */
export async function runLifecycle(project: Project, owner: UiElement, options: RunOptions): Promise<boolean> {
  const state = options.state ?? new Map<string, unknown>();
  const rawInputs = toInputMap(options.inputs);
  if (rawInputs && owner.inputs.length > 0) {
    const structures = structuresFor(project, options.projects ?? [project]);
    for (const param of owner.inputs) {
      if (rawInputs.has(param.name)) {
        state.set(param.id, fromJson(rawInputs.get(param.name), param, structures));
      }
    }
  }
  const label = (event: LifecycleEvent) => LIFECYCLE_EVENTS.find((entry) => entry.id === event)?.label ?? event;
  options.onLine({ level: "info", text: `Opening ${owner.name}`, depth: 0 });
  for (const event of LIFECYCLE_ORDER) {
    const action = project.elements.find((element): element is ClientActionElement => element.kind === "clientAction" && element.id === owner.handlers[event]);
    if (!action) continue;
    options.onLine({ level: "info", text: `${owner.name}: ${label(event)}`, depth: 0 });
    if (!(await runFlow(project, action, { ...options, state }))) return false;
  }
  options.onLine({ level: "info", text: `${owner.name} is done.`, depth: 0 });
  return true;
}
