import { asText, evaluate,  type Scope } from "./expression";
import {   type CryptoExecutor } from "./crypto";
import {   type TraceRecorder } from "./profiler";
import { entitySchema } from "./database";
import { errorType,     type FlowTelemetry, type LogSeverity,  type TelemetryAttributes } from "./flow-telemetry";
import type {  EntityElement,  FlowElement,        StructureElement, TypeRef } from "./model";
import type { Project } from "./project";
import { importedTables } from "./sharing";
import {       RunError,  UpstreamError } from "./transports";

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
  onTriggerEvent?: (eventId: string, args?: Record<string, unknown>) => void;
}

export class SimulatedResponse extends Error {
  constructor(public status: number, public body: unknown, public headers: Record<string, string | string[]> = {}, public failed = false) { super(`HTTP ${status}`); }
}
export class RepositoryFailure extends Error {
  constructor(readonly original: unknown, readonly status: number) { super(`HTTP ${status}`); }
}

export function repositoryFailure(error: unknown): RepositoryFailure {
  if (error instanceof RepositoryFailure) return error;
  if (!(error instanceof UpstreamError)) return new RepositoryFailure(error, 500);
  const status = error.status >= 500 && error.status <= 599 ? error.status : 502;
  return new RepositoryFailure(error, status);
}

export function failedResponse(status: number, operation: string): UpstreamError | undefined {
  if (status >= 400) return new UpstreamError(`${operation} failed with ${status}.`, status, true);
}
export function actionAttributes(action: FlowElement, operationId?: string): TelemetryAttributes {
  const operation = action.kind === "externalService" ? action.operations.find((entry) => entry.id === operationId) : undefined;
  return {
    "mawam.flow.name": action.name,
    "mawam.flow.kind": action.kind,
    ...(action.kind === "externalService" ? { "mawam.service.protocol": action.protocol } : {}),
    ...(operation ? { "mawam.service.operation": operation.name } : {}),
  };
}

export function failureType(error: unknown): string {
  if (!(error instanceof UpstreamError)) return errorType(error);
  if (error.isResponse) return String(error.status);
  if (error.status === 504) return "timeout";
  return errorType(error);
}

export const ENTITY_ACTION_SET = new Set<string>([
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

export function redactSensitive(value: unknown, depth = 0): unknown {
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

export function redactOutputValue(name: string, value: unknown): unknown {
  if (SENSITIVE_KEY_RE.test(name) && value !== "" && value !== null && value !== undefined && typeof value !== "object") {
    return "[REDACTED]";
  }
  return redactSensitive(value);
}

export function isPlainObject(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

export function resolveEntityTarget(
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

export function evalFilterId(raw: string | undefined, scope: Scope): string {
  const trimmed = (raw ?? "").trim();
  if (!trimmed) return "";
  const expr = trimmed.replace(/^Id\s*=\s*/i, "").trim();
  if (!expr) return "";
  return asText(evaluate(expr, scope)).trim();
}

export function evalValues(raw: string | undefined, scope: Scope, nodeName: string): Record<string, unknown> {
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

export function describeEntityOutcome(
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

export const MAX_STEPS = 2000;
export const MAX_DEPTH = 8;
/** A scheduled run that schedules another has to stop somewhere, or a Debugger run would never end. */
export const MAX_SCHEDULED_RUNS = 200;

export type Typed = TypeRef & { item?: TypeRef };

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
  if (text) {
    if (variable.dataType === "structure" || variable.dataType === "list") {
      try {
        return fromJson(JSON.parse(text), variable, structures);
      } catch {
        // A value that is not JSON is reported by the checks; here it is as good as none.
      }
    } else if (variable.dataType === "integer" || variable.dataType === "longInteger") {
      const n = Number(text);
      if (!Number.isNaN(n)) return Math.trunc(n);
    } else if (variable.dataType === "decimal" || variable.dataType === "currency") {
      const n = Number(text);
      if (!Number.isNaN(n)) return n;
    } else if (variable.dataType === "boolean") {
      return text.toLowerCase() === "true";
    } else if (variable.dataType !== "record") {
      return text;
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
export function setField(target: Record<string, unknown>, path: string, value: unknown): void {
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

export function toInputMap(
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
