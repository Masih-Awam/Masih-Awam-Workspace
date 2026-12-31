package nextjs

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/ir"
)

const nextJoseShim = `import { createHmac, timingSafeEqual } from "node:crypto";
const b64u = (value) => Buffer.from(typeof value === "string" ? value : JSON.stringify(value)).toString("base64url");
const decode = (part) => JSON.parse(Buffer.from(part, "base64url").toString("utf8"));
const digestAlgorithm = (alg) => ({ HS256: "sha256", HS384: "sha384", HS512: "sha512" })[alg] ?? null;
export class SignJWT {
  constructor(payload) { this.payload = { ...payload }; this.header = { alg: "HS256", typ: "JWT" }; }
  setProtectedHeader(header) { this.header = { ...this.header, ...header }; return this; }
  setIssuedAt(value) { this.payload.iat = value; return this; }
  setExpirationTime(value) { this.payload.exp = value; return this; }
  setIssuer(value) { this.payload.iss = value; return this; }
  setAudience(value) { this.payload.aud = value; return this; }
  setSubject(value) { this.payload.sub = value; return this; }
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
  for (const claim of options.requiredClaims ?? []) {
    if (!Object.prototype.hasOwnProperty.call(payload, claim)) throw new Error("missing claim " + claim);
  }
  if (typeof payload.exp !== "number" || payload.exp <= now) throw new Error("expired");
  if (typeof payload.iat !== "number") throw new Error("iat required");
  if (options.issuer && payload.iss !== options.issuer) throw new Error("issuer mismatch");
  if (options.audience) {
    const expectedAud = Array.isArray(options.audience) ? options.audience : [options.audience];
    const actualAud = Array.isArray(payload.aud) ? payload.aud : [payload.aud];
    if (!expectedAud.some((a) => actualAud.includes(a))) throw new Error("audience mismatch");
  }
  return { payload, protectedHeader: header };
}
`

func TestGeneratedNextJSProtectedRouteRuntimeAuthorization(t *testing.T) {
	nodeBin, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not available in PATH")
	}
	proj := ir.IRProject{
		ID: "next-auth", Name: "Next Auth", Kind: "fullstack", StackID: "nextjs",
		Roles:        []string{"Admin"},
		Environments: []ir.IREnvVar{{ID: "env-jwt", Name: "JWT_SECRET", Visibility: ir.EnvVisibilitySecret}},
		ServerActions: []ir.IRFlow{{
			ID: "sa-auth", Name: "RequireAdmin",
			Nodes: []ir.IRNode{{ID: "n1", Type: "start"}, {ID: "n2", Type: "checkRole", Props: map[string]string{"roleId": "Admin"}}, {ID: "n3", Type: "end"}},
			Edges: []ir.IREdge{{ID: "e1", From: "n1", Port: "out", To: "n2"}, {ID: "e2", From: "n2", Port: "granted", To: "n3"}},
		}},
		Handlers: []ir.IRHandler{{
			ID: "svc", Name: "OrdersApi", AuthType: "action", AuthActionID: "sa-auth",
			Ops: []ir.IRHandlerOp{
				{ID: "op-get", Name: "List", Method: "GET", Path: "/list"},
				{ID: "op-pub", Name: "Ping", Method: "GET", Path: "/ping", AllowAnonymous: true},
			},
		}},
	}
	files, err := Generate(proj)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for _, f := range files {
		full := filepath.Join(dir, f.Path)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(f.Content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeModule := func(pkg, body string) {
		base := filepath.Join(dir, "node_modules", pkg)
		if err := os.MkdirAll(base, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(base, "index.mjs"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(base, "package.json"), []byte(`{"name":"`+pkg+`","type":"module","exports":"./index.mjs"}`), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeModule("jose", nextJoseShim)
	writeModule("next", `export class NextResponse extends Response {
  static json(body, init = {}) {
    const headers = new Headers(init.headers ?? {});
    if (!headers.has("content-type")) headers.set("content-type", "application/json");
    return new NextResponse(JSON.stringify(body), { ...init, headers });
  }
}
`)
	if err := os.WriteFile(filepath.Join(dir, "node_modules", "next", "package.json"), []byte(`{"name":"next","type":"module","exports":{".":"./index.mjs","./server":"./index.mjs"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte(`{"name":"next-generated-runtime-test","private":true,"type":"module"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	runner := `import assert from "node:assert/strict";
import { existsSync } from "node:fs";
import { registerHooks } from "node:module";
import path from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";

const root = process.cwd();
registerHooks({
  resolve(specifier, context, nextResolve) {
    if (specifier.startsWith("@/")) {
      const rel = specifier.slice(2);
      const tsRel = rel.endsWith(".js") ? rel.slice(0, -3) + ".ts" : rel;
      const candidate = path.join(root, "src", tsRel);
      if (existsSync(candidate)) return { url: pathToFileURL(candidate).href, shortCircuit: true };
    }
    try {
      return nextResolve(specifier, context);
    } catch (err) {
      if (specifier.endsWith(".js") && context.parentURL) {
        const tsSpec = specifier.slice(0, -3) + ".ts";
        if (existsSync(fileURLToPath(new URL(tsSpec, context.parentURL)))) return nextResolve(tsSpec, context);
      }
      throw err;
    }
  },
});

const { executeCrypto } = await import("./src/infra/index.ts");
const protectedRoute = await import("./src/app/api/orders-api/list/route.ts");
const publicRoute = await import("./src/app/api/orders-api/ping/route.ts");
const secret = "mawam-next-generated-jwt-secret-at-least-32-bytes";
process.env.JWT_SECRET = secret;
const sign = async (payload, signingSecret = secret) => String((await executeCrypto({
  operation: "signJwt", input: payload, secret: signingSecret, expiresIn: 300,
})).token);
const admin = await sign({ sub: "u-admin", roles: ["Admin"] });
const viewer = await sign({ sub: "u-viewer", roles: ["Viewer"] });
const forged = await sign({ sub: "u-admin", roles: ["Admin"] }, "attacker-controlled-signing-secret-at-least-32-bytes");
const call = async (route, headers = {}) => {
  const response = await route.GET(new Request("http://localhost/api/orders-api/list", { headers }));
  const body = await response.json();
  return { status: response.status, contentType: response.headers.get("content-type") ?? "", body };
};

let r = await call(protectedRoute, { authorization: "Bearer " + admin });
assert.equal(r.status, 200);
assert.equal(r.body.ok, true);
assert.equal(r.body.operation, "List");
assert.match(r.contentType, /application\/json/);

r = await call(protectedRoute);
assert.equal(r.status, 401);
assert.match(r.contentType, /application\/problem\+json/);
assert.equal(r.body.status, 401);

r = await call(protectedRoute, { authorization: "Bearer not-a-jwt" });
assert.equal(r.status, 401);

r = await call(protectedRoute, { authorization: "Bearer " + forged });
assert.equal(r.status, 401);

r = await call(protectedRoute, { "x-roles": "Admin" });
assert.equal(r.status, 401);

r = await call(protectedRoute, { authorization: "Bearer " + viewer });
assert.equal(r.status, 403);
assert.match(r.contentType, /application\/problem\+json/);
assert.equal(r.body.status, 403);

delete process.env.JWT_SECRET;
r = await call(protectedRoute, { authorization: "Bearer " + admin });
assert.equal(r.status, 401, "unconfigured JWT secret must fail closed");
process.env.JWT_SECRET = secret;

const pub = await publicRoute.GET(new Request("http://localhost/api/orders-api/ping"));
assert.equal(pub.status, 200);
assert.equal((await pub.json()).ok, true);
`
	if err := os.WriteFile(filepath.Join(dir, "runtime-check.mjs"), []byte(runner), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(nodeBin, "--experimental-strip-types", "runtime-check.mjs")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generated Next.js route runtime integration failed: %v\noutput:\n%s", err, out)
	}
	if strings.Contains(runner, "x-roles") == false {
		t.Fatal("runtime test must exercise x-roles spoofing")
	}
}
