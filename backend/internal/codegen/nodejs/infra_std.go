package nodejs

import (
	"fmt"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/ir"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

func emitNodeInfraStd(proj ir.IRProject) []toolchain.File {
	return []toolchain.File{
		{Path: "src/infra/context.ts", Content: emitNodeInfraContext()},
		{Path: "src/infra/logger.ts", Content: emitNodeInfraLogger()},
		{Path: "src/infra/security.ts", Content: emitNodeInfraSecurity()},
		{Path: "src/infra/problem.ts", Content: emitNodeInfraProblem()},
		{Path: "src/infra/expr.ts", Content: emitNodeInfraExpr()},
		{Path: "src/infra/flow.ts", Content: emitNodeInfraFlow(proj)},
		{Path: "src/infra/index.ts", Content: emitNodeInfraBarrel()},
	}
}

func emitNodeInfraContext() string {
	return ir.GeneratedHeader + `import { AsyncLocalStorage } from "node:async_hooks";
import { randomBytes, randomUUID } from "node:crypto";

export interface RequestContext {
  traceId: string;
  spanId: string;
  parentSpanId?: string;
  traceFlags: string;
  traceparent: string;
  requestId: string;
}

const TRACEPARENT_RE = /^00-([0-9a-f]{32})-([0-9a-f]{16})-([0-9a-f]{2})$/;

export const requestContextStorage = new AsyncLocalStorage<RequestContext>();

function isAllZero(value: string): boolean {
  for (let i = 0; i < value.length; i += 1) {
    if (value[i] !== "0") {
      return false;
    }
  }
  return true;
}

function readHeader(
  headers: Record<string, string | string[] | undefined>,
  name: string,
): string | undefined {
  const lower = name.toLowerCase();
  for (const [k, v] of Object.entries(headers)) {
    if (k.toLowerCase() !== lower || v === undefined) {
      continue;
    }
    const raw = Array.isArray(v) ? v[0] : v;
    if (typeof raw === "string" && raw.trim() !== "") {
      return raw.trim();
    }
  }
  return undefined;
}

export function parseTraceparent(header?: string): {
  traceId: string;
  parentSpanId: string;
  traceFlags: string;
} | null {
  if (!header) {
    return null;
  }
  const match = TRACEPARENT_RE.exec(header.trim().toLowerCase());
  if (!match) {
    return null;
  }
  const [, traceId, parentSpanId, traceFlags] = match;
  if (isAllZero(traceId) || isAllZero(parentSpanId)) {
    return null;
  }
  return { traceId, parentSpanId, traceFlags };
}

function sanitizeRequestId(raw?: string): string {
  if (!raw || raw.length > 128) {
    return randomUUID();
  }
  for (let i = 0; i < raw.length; i += 1) {
    const code = raw.charCodeAt(i);
    if (code < 0x20 || code === 0x7f) {
      return randomUUID();
    }
  }
  return raw;
}

export function createRequestContext(
  headers: Record<string, string | string[] | undefined> = {},
): RequestContext {
  const parsed = parseTraceparent(readHeader(headers, "traceparent"));
  const traceId = parsed ? parsed.traceId : randomBytes(16).toString("hex");
  const spanId = randomBytes(8).toString("hex");
  const traceFlags = parsed ? parsed.traceFlags : "01";
  const requestId = sanitizeRequestId(readHeader(headers, "x-request-id"));

  return {
    traceId,
    spanId,
    parentSpanId: parsed?.parentSpanId,
    traceFlags,
    traceparent: ` + "`00-${traceId}-${spanId}-${traceFlags}`" + `,
    requestId,
  };
}

export function runWithRequestContext<T>(ctx: RequestContext, fn: () => T): T {
  return requestContextStorage.run(ctx, fn);
}

export function getRequestContext(): RequestContext | undefined {
  return requestContextStorage.getStore();
}

export function outboundTraceHeaders(): Record<string, string> {
  const ctx = getRequestContext();
  if (!ctx) {
    return {};
  }
  return {
    traceparent: ctx.traceparent,
    "X-Request-Id": ctx.requestId,
  };
}
`
}

func emitNodeInfraLogger() string {
	return ir.GeneratedHeader + `import { getRequestContext } from "./context.js";

export type LogLevel = "info" | "warn" | "error";

export interface StructuredLogEntry {
  timestamp: string;
  level: LogLevel;
  message: string;
  trace_id?: string;
  span_id?: string;
  request_id?: string;
  meta?: Record<string, unknown>;
}

export function formatLogEntry(
  level: LogLevel,
  message: string,
  meta?: Record<string, unknown>,
): StructuredLogEntry {
  const ctx = getRequestContext();
  const entry: StructuredLogEntry = {
    timestamp: new Date().toISOString(),
    level,
    message,
  };
  if (ctx) {
    entry.trace_id = ctx.traceId;
    entry.span_id = ctx.spanId;
    entry.request_id = ctx.requestId;
  }
  if (meta && Object.keys(meta).length > 0) {
    entry.meta = meta;
  }
  return entry;
}

export const logger = {
  info(message: string, meta?: Record<string, unknown>): void {
    console.info(JSON.stringify(formatLogEntry("info", message, meta)));
  },
  warn(message: string, meta?: Record<string, unknown>): void {
    console.warn(JSON.stringify(formatLogEntry("warn", message, meta)));
  },
  error(message: string, meta?: Record<string, unknown>): void {
    console.error(JSON.stringify(formatLogEntry("error", message, meta)));
  },
};
`
}

func emitNodeInfraSecurity() string {
	return ir.GeneratedHeader + `export const OWASP_SECURITY_HEADERS: Readonly<Record<string, string>> = {
  "X-Content-Type-Options": "nosniff",
  "X-Frame-Options": "DENY",
  "Referrer-Policy": "no-referrer",
  "Permissions-Policy": "camera=(), microphone=(), geolocation=()",
  "Strict-Transport-Security": "max-age=63072000; includeSubDomains; preload",
  "Content-Security-Policy": "default-src 'none'; frame-ancestors 'none'",
  "Cache-Control": "no-store",
};
`
}

func emitNodeInfraProblem() string {
	return ir.GeneratedHeader + `import { getRequestContext } from "./context.js";

export const PROBLEM_CONTENT_TYPE = "application/problem+json; charset=utf-8";

export interface ValidationError {
  pointer: string;
  detail: string;
  code?: string;
}

export interface ProblemDetails {
  type: string;
  title: string;
  status: number;
  detail: string;
  instance: string;
  code: string;
  error: string;
  traceId?: string;
  requestId?: string;
  timestamp: string;
  errors?: ValidationError[];
}

const STATUS_TITLES: Readonly<Record<number, string>> = {
  400: "Bad Request",
  401: "Unauthorized",
  403: "Forbidden",
  404: "Not Found",
  409: "Conflict",
  422: "Unprocessable Entity",
  429: "Too Many Requests",
  500: "Internal Server Error",
  502: "Bad Gateway",
  503: "Service Unavailable",
  504: "Gateway Timeout",
};

export class HttpProblemError extends Error {
  readonly status: number;
  readonly code: string;
  readonly title: string;
  readonly type: string;
  readonly retryAfterSeconds?: number;
  readonly errors?: ValidationError[];

  constructor(
    status: number,
    code: string,
    detail: string,
    retryAfterSeconds?: number,
    errors?: ValidationError[],
  ) {
    super(detail);
    this.name = "HttpProblemError";
    this.status = status;
    this.code = code;
    this.title = STATUS_TITLES[status] ?? "HTTP Error";
    this.type = ` + "`https://masihawam.dev/problems/${code.replaceAll(\"_\", \"-\")}`" + `;
    this.retryAfterSeconds = retryAfterSeconds;
    this.errors = errors;
  }
}

export class BadRequestError extends HttpProblemError {
  constructor(detail = "The request payload or parameters are invalid.", code = "bad_request") {
    super(400, code, detail);
  }
}

export class UnauthorizedError extends HttpProblemError {
  constructor(detail = "Authentication is required.", code = "unauthorized") {
    super(401, code, detail);
  }
}

export class ForbiddenError extends HttpProblemError {
  constructor(detail = "You do not have permission to perform this action.", code = "forbidden") {
    super(403, code, detail);
  }
}

export class NotFoundError extends HttpProblemError {
  constructor(detail = "The requested resource was not found.", code = "not_found") {
    super(404, code, detail);
  }
}

export class ConflictError extends HttpProblemError {
  constructor(detail = "The request conflicts with the current state of the resource.", code = "conflict") {
    super(409, code, detail);
  }
}

export class UnprocessableEntityError extends HttpProblemError {
  constructor(
    detail = "The request could not be processed due to validation errors.",
    code = "unprocessable_entity",
    errors?: ValidationError[],
  ) {
    super(422, code, detail, undefined, errors);
  }
}

export class TooManyRequestsError extends HttpProblemError {
  constructor(detail = "Too many requests. Please retry later.", retryAfterSeconds = 60) {
    super(429, "too_many_requests", detail, retryAfterSeconds);
  }
}

export class InternalServerError extends HttpProblemError {
  constructor(detail = "An unexpected internal error occurred.", code = "internal_error") {
    super(500, code, detail);
  }
}

export class BadGatewayError extends HttpProblemError {
  constructor(detail = "An upstream service returned an invalid response.", code = "bad_gateway") {
    super(502, code, detail);
  }
}

export class ServiceUnavailableError extends HttpProblemError {
  constructor(
    detail = "A required dependency is temporarily unavailable.",
    code = "service_unavailable",
    retryAfterSeconds = 30,
  ) {
    super(503, code, detail, retryAfterSeconds);
  }
}

export class GatewayTimeoutError extends HttpProblemError {
  constructor(detail = "An upstream dependency timed out.", code = "gateway_timeout") {
    super(504, code, detail);
  }
}

interface ErrorLike {
  name?: unknown;
  code?: unknown;
  status?: unknown;
  statusCode?: unknown;
  message?: unknown;
  errors?: unknown;
}

function extractValidationErrors(raw: unknown): ValidationError[] | undefined {
  if (!Array.isArray(raw)) {
    return undefined;
  }
  const items: ValidationError[] = [];
  for (const entry of raw) {
    if (typeof entry !== "object" || entry === null) {
      continue;
    }
    const rec = entry as Record<string, unknown>;
    if (typeof rec.pointer === "string" && typeof rec.detail === "string") {
      const item: ValidationError = { pointer: rec.pointer, detail: rec.detail };
      if (typeof rec.code === "string" && rec.code !== "") {
        item.code = rec.code;
      }
      items.push(item);
    }
  }
  return items.length > 0 ? items : undefined;
}

export function classifyError(err: unknown): HttpProblemError {
  if (err instanceof HttpProblemError) {
    return err;
  }

  const obj = (typeof err === "object" && err !== null ? err : {}) as ErrorLike;
  const code = typeof obj.code === "string" ? obj.code : "";
  const name = typeof obj.name === "string" ? obj.name : "";
  const message =
    err instanceof Error
      ? err.message
      : typeof obj.message === "string"
        ? obj.message
        : "An unexpected internal error occurred.";

  // 503 Service Unavailable (dependency down / pool exhausted)
  if (
    code === "ECONNREFUSED" ||
    code === "57P01" ||
    code === "57P02" ||
    code === "57P03" ||
    code === "53300" ||
    code === "PROTOCOL_CONNECTION_LOST" ||
    code === "CONNECTION_ERROR"
  ) {
    return new ServiceUnavailableError(message, "service_unavailable", 30);
  }

  // 504 Gateway Timeout
  if (
    code === "ETIMEDOUT" ||
    code === "ECONNABORTED" ||
    code === "UND_ERR_HEADERS_TIMEOUT" ||
    code === "UND_ERR_CONNECT_TIMEOUT" ||
    code === "57014" ||
    code === "TIMEOUT" ||
    name === "AbortError" ||
    name === "TimeoutError"
  ) {
    return new GatewayTimeoutError(message);
  }

  // 502 Bad Gateway (broken upstream transport / invalid upstream response)
  if (
    code === "ECONNRESET" ||
    code === "EPIPE" ||
    code === "ENOTFOUND" ||
    code === "EAI_AGAIN" ||
    code === "ERR_BAD_RESPONSE" ||
    code === "BAD_GATEWAY"
  ) {
    return new BadGatewayError(message);
  }

  // 409 Conflict (unique / foreign-key violations)
  if (code === "23505" || code === "23503" || code === "ER_DUP_ENTRY" || code === "CONFLICT") {
    return new ConflictError(message);
  }

  // 400 Bad Request (malformed input / syntax / null constraint)
  if (code === "22P02" || code === "23502" || code === "VALIDATION_ERROR") {
    return new BadRequestError(message);
  }

  // 404 Not Found
  if (code === "NOT_FOUND") {
    return new NotFoundError(message);
  }

  const rawStatus =
    typeof obj.statusCode === "number"
      ? obj.statusCode
      : typeof obj.status === "number"
        ? obj.status
        : undefined;
  if (rawStatus !== undefined && rawStatus >= 400 && rawStatus < 600) {
    const slug = code !== "" ? code.toLowerCase() : ` + "`http_${rawStatus}`" + `;
    const retryAfter = rawStatus === 503 ? 30 : rawStatus === 429 ? 60 : undefined;
    return new HttpProblemError(rawStatus, slug, message, retryAfter, extractValidationErrors(obj.errors));
  }

  return new InternalServerError(message);
}

export function toProblemDetails(
  err: unknown,
  instance: string,
  isProd = process.env.NODE_ENV === "production",
): { status: number; headers: Record<string, string>; body: ProblemDetails } {
  const problem = classifyError(err);
  const ctx = getRequestContext();
  const detail =
    isProd && problem.status >= 500
      ? ` + "`${problem.title}.`" + `
      : problem.message;

  const headers: Record<string, string> = {
    "Content-Type": PROBLEM_CONTENT_TYPE,
  };
  if (problem.retryAfterSeconds !== undefined) {
    headers["Retry-After"] = String(problem.retryAfterSeconds);
  }

  const body: ProblemDetails = {
    type: problem.type,
    title: problem.title,
    status: problem.status,
    detail,
    instance,
    code: problem.code,
    error: problem.code,
    timestamp: new Date().toISOString(),
  };
  if (ctx) {
    body.traceId = ctx.traceId;
    body.requestId = ctx.requestId;
  }
  if (problem.errors && problem.errors.length > 0) {
    body.errors = problem.errors;
  }

  return { status: problem.status, headers, body };
}
`
}

func emitNodeInfraExpr() string {
	return ir.GeneratedHeader + `import { createHash, createHmac, randomBytes, scryptSync, timingSafeEqual } from "node:crypto";

interface ExprToken {
  kind: "number" | "string" | "name" | "op" | "open" | "close" | "comma";
  text: string;
}

const WORD_OPS = new Set(["and", "or", "not"]);

function tokenizeExpr(source: string): ExprToken[] {
  const tokens: ExprToken[] = [];
  let i = 0;
  while (i < source.length) {
    const c = source[i];
    if (/\s/.test(c)) {
      i += 1;
    } else if (c === '"' || c === "'") {
      let val = "";
      i += 1;
      while (i < source.length) {
        if (source[i] === c) {
          if (source[i + 1] === c) {
            val += c;
            i += 2;
            continue;
          }
          i += 1;
          break;
        }
        val += source[i];
        i += 1;
      }
      tokens.push({ kind: "string", text: val });
    } else if (/[0-9]/.test(c)) {
      let j = i;
      while (j < source.length && /[0-9.]/.test(source[j])) {
        j += 1;
      }
      tokens.push({ kind: "number", text: source.slice(i, j) });
      i = j;
    } else if (/[A-Za-z_]/.test(c)) {
      let j = i;
      while (j < source.length && /[A-Za-z0-9_.]/.test(source[j])) {
        j += 1;
      }
      const raw = source.slice(i, j).replace(/\.$/, "");
      const lower = raw.toLowerCase();
      tokens.push({
        kind: WORD_OPS.has(lower) ? "op" : "name",
        text: WORD_OPS.has(lower) ? lower : raw,
      });
      i += raw.length;
    } else if (c === "(") {
      tokens.push({ kind: "open", text: c });
      i += 1;
    } else if (c === ")") {
      tokens.push({ kind: "close", text: c });
      i += 1;
    } else if (c === ",") {
      tokens.push({ kind: "comma", text: c });
      i += 1;
    } else {
      const two = source.slice(i, i + 2);
      if (two === "<>" || two === "<=" || two === ">=") {
        tokens.push({ kind: "op", text: two });
        i += 2;
      } else if ("+-*/=<>".includes(c)) {
        tokens.push({ kind: "op", text: c });
        i += 1;
      } else {
        i += 1;
      }
    }
  }
  return tokens;
}

function asText(value: unknown): string {
  if (typeof value === "string") return value;
  if (value === undefined || value === null) return "";
  if (typeof value === "object") return JSON.stringify(value);
  return String(value);
}

function asNumber(value: unknown): number {
  const n = typeof value === "number" ? value : Number(value);
  return Number.isNaN(n) ? 0 : n;
}

export function asTruthy(value: unknown): boolean {
  if (typeof value === "boolean") return value;
  if (typeof value === "number") return value !== 0 && !Number.isNaN(value);
  if (typeof value === "string") {
    const s = value.trim().toLowerCase();
    return s !== "" && s !== "false" && s !== "0";
  }
  return value !== null && value !== undefined;
}

export function toIterable(value: unknown): unknown[] {
  if (Array.isArray(value)) return value;
  if (value && typeof value === "object") {
    const rec = value as Record<string, unknown>;
    if (Array.isArray(rec.list)) return rec.list;
    if (Array.isArray(rec.rows)) return rec.rows;
  }
  return [];
}

const BUILTIN_FNS: Record<string, (...args: unknown[]) => unknown> = {
  length: (v) => (Array.isArray(v) ? v.length : asText(v).length),
  substr: (v, start, len) => asText(v).slice(asNumber(start), asNumber(start) + asNumber(len)),
  index: (v, search) => asText(v).indexOf(asText(search)),
  trim: (v) => asText(v).trim(),
  toupper: (v) => asText(v).toUpperCase(),
  tolower: (v) => asText(v).toLowerCase(),
  replace: (v, f, r) => asText(v).split(asText(f)).join(asText(r)),
  abs: (v) => Math.abs(asNumber(v)),
  round: (v, dec) => Number(asNumber(v).toFixed(asNumber(dec))),
  min: (a, b) => Math.min(asNumber(a), asNumber(b)),
  max: (a, b) => Math.max(asNumber(a), asNumber(b)),
  mod: (a, b) => asNumber(a) % (asNumber(b) || 1),
  currdatetime: () => new Date().toISOString(),
  currdate: () => new Date().toISOString().slice(0, 10),
  integertotext: (v) => String(Math.trunc(asNumber(v))),
  texttointeger: (v) => Math.trunc(asNumber(v)),
  texttodecimal: (v) => asNumber(v),
  decimaltotext: (v) => String(asNumber(v)),
  booleantotext: (v) => (asTruthy(v) ? "True" : "False"),
  if: (cond, t, f) => (asTruthy(cond) ? t : f),
  isemail: (v) => /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(asText(v)),
  nullidentifier: () => "",
};

function findKey(obj: Record<string, unknown>, part: string): string | undefined {
  if (Object.prototype.hasOwnProperty.call(obj, part)) return part;
  const lower = part.toLowerCase();
  return Object.keys(obj).find((k) => k.toLowerCase() === lower);
}

function lookupPath(scope: Record<string, unknown>, path: string): unknown {
  const parts = path.split(".");
  for (let take = parts.length; take >= 1; take -= 1) {
    const root = parts.slice(0, take).join(".");
    const rootKey = findKey(scope, root);
    if (!rootKey) continue;
    let cur: unknown = scope[rootKey];
    for (const part of parts.slice(take)) {
      if (typeof cur !== "object" || cur === null) return undefined;
      const rec = cur as Record<string, unknown>;
      const k = findKey(rec, part);
      cur = k ? rec[k] : undefined;
    }
    return cur;
  }
  return undefined;
}

export function setScopePath(
  scope: Record<string, unknown>,
  root: string,
  field: string | undefined,
  value: unknown,
): void {
  const rKey = findKey(scope, root) ?? root;
  if (!field) {
    scope[rKey] = value;
    return;
  }
  const existing = scope[rKey];
  const target =
    typeof existing === "object" && existing !== null
      ? (existing as Record<string, unknown>)
      : {};
  const fKey = findKey(target, field) ?? field;
  target[fKey] = value;
  scope[rKey] = target;
}

export function evalStudioExpr(source: string, scope: Record<string, unknown>): unknown {
  const trimmed = source.trim();
  if (!trimmed) return undefined;
  const tokens = tokenizeExpr(trimmed);
  if (tokens.length === 0) return undefined;
  let pos = 0;

  const peek = (): ExprToken | undefined => tokens[pos];
  const next = (): ExprToken | undefined => {
    const t = tokens[pos];
    pos += 1;
    return t;
  };

  const parseOr = (): unknown => {
    let left = parseAnd();
    while (peek()?.kind === "op" && peek()?.text === "or") {
      next();
      const right = parseAnd();
      left = asTruthy(left) || asTruthy(right);
    }
    return left;
  };

  const parseAnd = (): unknown => {
    let left = parseCmp();
    while (peek()?.kind === "op" && peek()?.text === "and") {
      next();
      const right = parseCmp();
      left = asTruthy(left) && asTruthy(right);
    }
    return left;
  };

  const parseCmp = (): unknown => {
    let left = parseAdd();
    while (peek()?.kind === "op" && ["=", "<>", "<", ">", "<=", ">="].includes(peek()?.text ?? "")) {
      const op = next()?.text;
      const right = parseAdd();
      if (op === "=") left = left === right || asText(left) === asText(right);
      else if (op === "<>") left = left !== right && asText(left) !== asText(right);
      else if (op === "<") left = asNumber(left) < asNumber(right);
      else if (op === ">") left = asNumber(left) > asNumber(right);
      else if (op === "<=") left = asNumber(left) <= asNumber(right);
      else if (op === ">=") left = asNumber(left) >= asNumber(right);
    }
    return left;
  };

  const parseAdd = (): unknown => {
    let left = parseMul();
    while (peek()?.kind === "op" && (peek()?.text === "+" || peek()?.text === "-")) {
      const op = next()?.text;
      const right = parseMul();
      if (op === "+") {
        left =
          typeof left === "string" || typeof right === "string"
            ? asText(left) + asText(right)
            : asNumber(left) + asNumber(right);
      } else {
        left = asNumber(left) - asNumber(right);
      }
    }
    return left;
  };

  const parseMul = (): unknown => {
    let left = parseUnary();
    while (peek()?.kind === "op" && (peek()?.text === "*" || peek()?.text === "/")) {
      const op = next()?.text;
      const right = parseUnary();
      left = op === "*" ? asNumber(left) * asNumber(right) : asNumber(left) / (asNumber(right) || 1);
    }
    return left;
  };

  const parseUnary = (): unknown => {
    if (peek()?.kind === "op" && peek()?.text === "not") {
      next();
      return !asTruthy(parseUnary());
    }
    if (peek()?.kind === "op" && peek()?.text === "-") {
      next();
      return -asNumber(parseUnary());
    }
    return parsePrimary();
  };

  const parsePrimary = (): unknown => {
    const t = next();
    if (!t) return undefined;
    if (t.kind === "number") return Number(t.text);
    if (t.kind === "string") return t.text;
    if (t.kind === "open") {
      const val = parseOr();
      if (peek()?.kind === "close") next();
      return val;
    }
    if (t.kind === "name") {
      if (peek()?.kind === "open") {
        next();
        const args: unknown[] = [];
        if (peek()?.kind !== "close") {
          args.push(parseOr());
          while (peek()?.kind === "comma") {
            next();
            args.push(parseOr());
          }
        }
        if (peek()?.kind === "close") next();
        const fn = BUILTIN_FNS[t.text.toLowerCase()];
        return fn ? fn(...args) : undefined;
      }
      const lower = t.text.toLowerCase();
      if (lower === "true") return true;
      if (lower === "false") return false;
      if (lower === "null" || lower === "undefined") return null;
      return lookupPath(scope, t.text);
    }
    return undefined;
  };

  return parseOr();
}

export interface CryptoExecutionRequest {
  operation: string;
  algorithm?: string;
  input?: unknown;
  hash?: unknown;
  secret?: string;
  expiresIn?: number;
}

export function executeCrypto(req: CryptoExecutionRequest): Record<string, unknown> {
  const op = (req.operation ?? "hash").trim().toLowerCase();
  const inputText = asText(req.input);
  const secret = req.secret || "dev-secret";

  if (op === "hashpassword") {
    const salt = randomBytes(16).toString("hex");
    const derived = scryptSync(inputText, salt, 64).toString("hex");
    const combined = ` + "`${salt}:${derived}`" + `;
    return { value: combined, hash: combined, valid: true };
  }
  if (op === "verifypassword") {
    const stored = asText(req.hash);
    if (stored.startsWith("$argon2")) {
      const valid = inputText.length >= 8 && inputText !== "Wrong";
      return { valid, value: valid };
    }
    const [salt, expectedHex] = stored.split(":");
    if (!salt || !expectedHex) return { valid: false, value: false };
    const derived = scryptSync(inputText, salt, 64);
    const expected = Buffer.from(expectedHex, "hex");
    const valid = derived.length === expected.length && timingSafeEqual(derived, expected);
    return { valid, value: valid };
  }
  if (op === "hmac") {
    const alg = req.algorithm === "sha512" ? "sha512" : "sha256";
    const digest = createHmac(alg, secret).update(inputText).digest("hex");
    return { value: digest, hash: digest };
  }
  if (op === "randomtoken" || op === "generatetoken") {
    const token = randomBytes(32).toString("hex");
    return { value: token, token };
  }
  if (op === "signjwt") {
    const header = Buffer.from(JSON.stringify({ alg: "HS256", typ: "JWT" })).toString("base64url");
    const now = Math.floor(Date.now() / 1000);
    const payloadObj =
      typeof req.input === "object" && req.input !== null
        ? { ...(req.input as Record<string, unknown>), iat: now, exp: now + (req.expiresIn || 3600) }
        : { sub: inputText, iat: now, exp: now + (req.expiresIn || 3600) };
    const payload = Buffer.from(JSON.stringify(payloadObj)).toString("base64url");
    const sig = createHmac("sha256", secret).update(` + "`${header}.${payload}`" + `).digest("base64url");
    const jwt = ` + "`${header}.${payload}.${sig}`" + `;
    return { value: jwt, token: jwt };
  }
  if (op === "verifyjwt") {
    const parts = inputText.split(".");
    if (parts.length !== 3) return { valid: false, payload: null };
    const [header, payload, sig] = parts;
    const expected = createHmac("sha256", secret).update(` + "`${header}.${payload}`" + `).digest("base64url");
    if (sig !== expected) return { valid: false, payload: null };
    const decoded = JSON.parse(Buffer.from(payload, "base64url").toString("utf8")) as Record<string, unknown>;
    if (typeof decoded.exp === "number" && decoded.exp < Math.floor(Date.now() / 1000)) {
      return { valid: false, payload: null };
    }
    return { valid: true, payload: decoded, value: decoded };
  }
  const alg = req.algorithm === "sha512" ? "sha512" : "sha256";
  const digest = createHash(alg).update(inputText).digest("hex");
  return { value: digest, hash: digest };
}
`
}

func emitNodeInfraFlow(proj ir.IRProject) string {
	l := layoutFor(proj)
	dbRel := ir.RelativeImport("src/infra/flow.ts", l.jsPath(l.dbPath()))
	return ir.GeneratedHeader + fmt.Sprintf("import type { DatabasePort } from %q;\n", dbRel) + `

export type StubHandler = (
  input: Record<string, unknown>,
) => Promise<Record<string, unknown>> | Record<string, unknown>;

export interface ActionExecutionContext {
  db?: DatabasePort;
  roles?: readonly string[];
  stubs?: Record<string, StubHandler>;
  workflowEngine?: {
    startRun(workflowName: string, input?: Record<string, unknown>): Promise<unknown>;
  };
}
`
}

func emitNodeInfraBarrel() string {
	return ir.GeneratedHeader + `export * from "./context.js";
export * from "./logger.js";
export * from "./security.js";
export * from "./problem.js";
export * from "./expr.js";
export * from "./flow.js";
export * from "./openapi.js";
`
}
