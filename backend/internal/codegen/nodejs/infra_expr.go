package nodejs

import "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/ir"

func emitNodeInfraExpr() string {
	return ir.GeneratedHeader + `import { argon2Sync, createHash, createHmac, randomBytes, scryptSync, timingSafeEqual } from "node:crypto";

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

const ARGON2ID_VERSION = 19;
const ARGON2ID_MAX_MEMORY_KIB = 1 << 20;
const ARGON2ID_MAX_PASSES = 64;
const ARGON2ID_MAX_PARALLELISM = 255;
const ARGON2ID_DEFAULT_MEMORY_KIB = 65536;
const ARGON2ID_DEFAULT_PASSES = 3;
const ARGON2ID_DEFAULT_PARALLELISM = 2;
const ARGON2ID_DEFAULT_TAG_LEN = 32;
const ARGON2ID_DEFAULT_SALT_LEN = 16;

function decodeUnpaddedBase64(encoded: string): Buffer | null {
  if (!encoded || encoded.length % 4 === 1 || !/^[A-Za-z0-9+/]+$/.test(encoded)) {
    return null;
  }
  const buf = Buffer.from(encoded, "base64");
  if (buf.toString("base64").replace(/=+$/, "") !== encoded) {
    return null;
  }
  return buf;
}

function hashPasswordArgon2id(password: string): string {
  const salt = randomBytes(ARGON2ID_DEFAULT_SALT_LEN);
  const derived = argon2Sync("argon2id", {
    message: password,
    nonce: salt,
    memory: ARGON2ID_DEFAULT_MEMORY_KIB,
    passes: ARGON2ID_DEFAULT_PASSES,
    parallelism: ARGON2ID_DEFAULT_PARALLELISM,
    tagLength: ARGON2ID_DEFAULT_TAG_LEN,
  });
  const saltB64 = salt.toString("base64").replace(/=+$/, "");
  const hashB64 = derived.toString("base64").replace(/=+$/, "");
  return ` + "`$argon2id$v=${ARGON2ID_VERSION}$m=${ARGON2ID_DEFAULT_MEMORY_KIB},t=${ARGON2ID_DEFAULT_PASSES},p=${ARGON2ID_DEFAULT_PARALLELISM}$${saltB64}$${hashB64}`" + `;
}

function verifyArgon2idPassword(stored: string, password: string): boolean {
  const parts = stored.split("$");
  if (parts.length !== 6 || parts[0] !== "" || parts[1] !== "argon2id") {
    return false;
  }
  if (parts[2] !== ` + "`v=${ARGON2ID_VERSION}`" + `) {
    return false;
  }
  const paramMatch = /^m=(\d+),t=(\d+),p=(\d+)$/.exec(parts[3]);
  if (!paramMatch) {
    return false;
  }
  const memory = Number.parseInt(paramMatch[1], 10);
  const passes = Number.parseInt(paramMatch[2], 10);
  const parallelism = Number.parseInt(paramMatch[3], 10);
  if (
    !Number.isSafeInteger(memory) ||
    !Number.isSafeInteger(passes) ||
    !Number.isSafeInteger(parallelism) ||
    parallelism < 1 ||
    parallelism > ARGON2ID_MAX_PARALLELISM ||
    passes < 1 ||
    passes > ARGON2ID_MAX_PASSES ||
    memory < 8 * parallelism ||
    memory > ARGON2ID_MAX_MEMORY_KIB
  ) {
    return false;
  }
  const salt = decodeUnpaddedBase64(parts[4]);
  const expected = decodeUnpaddedBase64(parts[5]);
  if (!salt || salt.length < 8 || !expected || expected.length < 4) {
    return false;
  }
  try {
    const derived = argon2Sync("argon2id", {
      message: password,
      nonce: salt,
      memory,
      passes,
      parallelism,
      tagLength: expected.length,
    });
    return derived.length === expected.length && timingSafeEqual(derived, expected);
  } catch {
    return false;
  }
}

function verifyScryptPassword(stored: string, password: string): boolean {
  const parts = stored.split(":");
  if (parts.length !== 2) {
    return false;
  }
  const [salt, expectedHex] = parts;
  if (!salt || !/^[0-9a-fA-F]{128}$/.test(expectedHex)) {
    return false;
  }
  try {
    const derived = scryptSync(password, salt, 64);
    const expected = Buffer.from(expectedHex, "hex");
    return derived.length === expected.length && timingSafeEqual(derived, expected);
  } catch {
    return false;
  }
}

export function executeCrypto(req: CryptoExecutionRequest): Record<string, unknown> {
  const op = (req.operation ?? "hash").trim().toLowerCase();
  const inputText = asText(req.input);
  const secret = req.secret || "dev-secret";

  if (op === "hashpassword") {
    if ((req.algorithm ?? "").trim().toLowerCase() === "argon2id") {
      const combined = hashPasswordArgon2id(inputText);
      return { value: combined, hash: combined, valid: true };
    }
    const salt = randomBytes(16).toString("hex");
    const derived = scryptSync(inputText, salt, 64).toString("hex");
    const combined = ` + "`${salt}:${derived}`" + `;
    return { value: combined, hash: combined, valid: true };
  }
  if (op === "verifypassword") {
    const stored = asText(req.hash);
    if (stored.startsWith("$argon2")) {
      const valid = verifyArgon2idPassword(stored, inputText);
      return { valid, value: valid };
    }
    if (stored.startsWith("$")) {
      return { valid: false, value: false };
    }
    const valid = verifyScryptPassword(stored, inputText);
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
