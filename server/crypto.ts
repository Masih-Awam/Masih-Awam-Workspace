import { createHash, createHmac, randomBytes, scryptSync, timingSafeEqual } from "node:crypto";

export interface CryptoReqBody {
  operation?: string;
  algorithm?: string;
  input?: string;
  hash?: string;
  bytes?: number;
  payload?: Record<string, unknown>;
  secret?: string;
  expiresIn?: number;
}

function base64UrlEncode(data: Buffer | string): string {
  return Buffer.from(data).toString("base64url");
}

function base64UrlDecode(text: string): Buffer {
  return Buffer.from(text, "base64url");
}

export function executeCryptoOp(body: CryptoReqBody): { status: number; body: Record<string, unknown> } {
  const op = body.operation;
  switch (op) {
    case "hashPassword": {
      if (!body.input) {
        return { status: 400, body: { ok: false, message: "Password input is required." } };
      }
      const salt = randomBytes(16).toString("hex");
      const derived = scryptSync(body.input, salt, 32).toString("hex");
      const prefix = body.algorithm === "bcrypt" ? "$scrypt-bcrypt$" : "$scrypt$";
      return { status: 200, body: { ok: true, hash: `${prefix}${salt}$${derived}` } };
    }
    case "verifyPassword": {
      const hash = body.hash ?? "";
      const input = body.input ?? "";
      const parts = hash.split("$").filter(Boolean);
      if (parts.length !== 3) {
        return { status: 200, body: { ok: true, valid: false } };
      }
      const [, salt, expectedHex] = parts;
      const actual = scryptSync(input, salt, 32);
      const expected = Buffer.from(expectedHex, "hex");
      const valid = actual.length === expected.length && timingSafeEqual(actual, expected);
      return { status: 200, body: { ok: true, valid } };
    }
    case "generateToken": {
      const n = Math.min(64, Math.max(16, Number(body.bytes) || 32));
      return { status: 200, body: { ok: true, token: randomBytes(n).toString("base64url") } };
    }
    case "hashToken": {
      if (!body.input) {
        return { status: 400, body: { ok: false, message: "Token input is required." } };
      }
      const hash = createHash("sha256").update(body.input).digest("hex");
      return { status: 200, body: { ok: true, hash } };
    }
    case "signJwt": {
      if (!body.secret) {
        return { status: 400, body: { ok: false, message: "JWT secret is required." } };
      }
      const now = Math.floor(Date.now() / 1000);
      const claims: Record<string, unknown> = { ...(body.payload ?? {}), iat: now };
      if (typeof body.expiresIn === "number" && body.expiresIn > 0) {
        claims.exp = now + Math.floor(body.expiresIn);
      }
      const header = base64UrlEncode(JSON.stringify({ alg: "HS256", typ: "JWT" }));
      const payload = base64UrlEncode(JSON.stringify(claims));
      const sig = createHmac("sha256", body.secret).update(`${header}.${payload}`).digest("base64url");
      return { status: 200, body: { ok: true, token: `${header}.${payload}.${sig}` } };
    }
    case "verifyJwt": {
      if (!body.secret) {
        return { status: 400, body: { ok: false, message: "JWT secret is required." } };
      }
      const parts = (body.input ?? "").split(".");
      if (parts.length !== 3) {
        return { status: 200, body: { ok: true, valid: false, payload: null } };
      }
      const [header, payload, sig] = parts;
      const expectedSig = createHmac("sha256", body.secret).update(`${header}.${payload}`).digest("base64url");
      const a = Buffer.from(sig);
      const b = Buffer.from(expectedSig);
      if (a.length !== b.length || !timingSafeEqual(a, b)) {
        return { status: 200, body: { ok: true, valid: false, payload: null } };
      }
      try {
        const claims = JSON.parse(base64UrlDecode(payload).toString("utf8")) as Record<string, unknown>;
        if (typeof claims.exp === "number" && claims.exp < Math.floor(Date.now() / 1000)) {
          return { status: 200, body: { ok: true, valid: false, payload: null } };
        }
        return { status: 200, body: { ok: true, valid: true, payload: claims } };
      } catch {
        return { status: 200, body: { ok: true, valid: false, payload: null } };
      }
    }
    default:
      return { status: 400, body: { ok: false, message: "Unknown crypto operation." } };
  }
}
