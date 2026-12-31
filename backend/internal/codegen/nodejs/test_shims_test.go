package nodejs

// joseShimSource is a minimal Node-crypto-backed shim of the jose APIs used by
// generated executeCrypto tests. It exists only for Go integration tests that run
// generated TypeScript without installing npm dependencies.
const joseShimSource = `import { createHmac, timingSafeEqual } from "node:crypto";

const b64u = (value) => Buffer.from(typeof value === "string" ? value : JSON.stringify(value)).toString("base64url");
const decode = (part) => JSON.parse(Buffer.from(part, "base64url").toString("utf8"));
const digestAlgorithm = (alg) => ({ HS256: "sha256", HS384: "sha384", HS512: "sha512" })[alg] ?? null;

export class SignJWT {
  constructor(payload) {
    this.payload = { ...payload };
    this.header = { alg: "HS256", typ: "JWT" };
  }
  setProtectedHeader(header) {
    this.header = { ...this.header, ...header };
    return this;
  }
  setIssuedAt(value) {
    this.payload.iat = value;
    return this;
  }
  setExpirationTime(value) {
    this.payload.exp = value;
    return this;
  }
  setIssuer(value) {
    this.payload.iss = value;
    return this;
  }
  setAudience(value) {
    this.payload.aud = value;
    return this;
  }
  setSubject(value) {
    this.payload.sub = value;
    return this;
  }
  async sign(key) {
    const digest = digestAlgorithm(this.header.alg);
    if (!digest) throw new Error("unsupported alg");
    const input = b64u(this.header) + "." + b64u(this.payload);
    const sig = createHmac(digest, Buffer.from(key)).update(input).digest("base64url");
    return input + "." + sig;
  }
}

export async function jwtVerify(token, key, options = {}) {
  const parts = String(token).split(".");
  if (parts.length !== 3) throw new Error("malformed token");
  const header = decode(parts[0]);
  const payload = decode(parts[1]);
  if (!Array.isArray(options.algorithms) || !options.algorithms.includes(header.alg)) throw new Error("alg not allowed");
  const digest = digestAlgorithm(header.alg);
  if (!digest) throw new Error("unsupported alg");
  if (options.typ && header.typ !== options.typ) throw new Error("typ mismatch");
  const expected = createHmac(digest, Buffer.from(key)).update(parts[0] + "." + parts[1]).digest();
  const actual = Buffer.from(parts[2], "base64url");
  if (expected.length !== actual.length || !timingSafeEqual(expected, actual)) throw new Error("bad signature");
  const now = Math.floor(Date.now() / 1000);
  const tolerance = typeof options.clockTolerance === "number" ? options.clockTolerance : 0;
  for (const claim of options.requiredClaims ?? []) {
    if (!Object.prototype.hasOwnProperty.call(payload, claim)) throw new Error("missing claim " + claim);
  }
  if (typeof payload.exp !== "number" || payload.exp <= now - tolerance) throw new Error("expired");
  if (typeof payload.iat !== "number") throw new Error("iat required");
  if (typeof payload.nbf === "number" && payload.nbf > now + tolerance) throw new Error("not yet valid");
  if (options.issuer && payload.iss !== options.issuer) throw new Error("issuer mismatch");
  if (options.subject && payload.sub !== options.subject) throw new Error("subject mismatch");
  if (options.audience) {
    const expectedAud = Array.isArray(options.audience) ? options.audience : [options.audience];
    const actualAud = Array.isArray(payload.aud) ? payload.aud : [payload.aud];
    if (!expectedAud.some((a) => actualAud.includes(a))) throw new Error("audience mismatch");
  }
  return { payload, protectedHeader: header };
}
`
