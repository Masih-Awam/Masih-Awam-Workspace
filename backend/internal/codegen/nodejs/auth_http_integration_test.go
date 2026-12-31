package nodejs

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/ir"
)

func TestGeneratedHTTPAuthorizationAllFrameworks(t *testing.T) {
	nodeBin, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not available in PATH")
	}

	frameworks := []string{"express", "fastify", "nestjs", "hapi"}
	for _, fw := range frameworks {
		t.Run(fw, func(t *testing.T) {
			proj := ir.IRProject{
				ID:          "p-http-" + fw,
				Name:        "OrdersHTTP",
				Kind:        "backend",
				StackID:     "nodejs",
				FrameworkID: fw,
				Roles:       []string{"Admin"},
				Environments: []ir.IREnvVar{
					{ID: "env-jwt", Name: "JWT_SECRET", DataType: "Text", Visibility: ir.EnvVisibilitySecret},
				},
				ServerActions: []ir.IRFlow{
					{
						ID:   "sa-auth",
						Name: "RequireBearer",
						Nodes: []ir.IRNode{
							{ID: "n1", Type: "start"},
							{ID: "n2", Type: "checkRole", Props: map[string]string{"roleId": "Admin"}},
							{ID: "n3", Type: "raiseException", Props: map[string]string{"status": "403", "message": "Forbidden"}},
							{ID: "n4", Type: "end"},
						},
						Edges: []ir.IREdge{
							{ID: "e1", From: "n1", Port: "out", To: "n2"},
							{ID: "e2", From: "n2", Port: "granted", To: "n4"},
							{ID: "e3", From: "n2", Port: "denied", To: "n3"},
						},
					},
					{
						ID:   "sa-list",
						Name: "ListOrders",
						Nodes: []ir.IRNode{
							{ID: "n1", Type: "start"},
							{ID: "n2", Type: "httpResponse", Props: map[string]string{"status": "200", "body": `{"orders":["ord-1"]}`}},
							{ID: "n3", Type: "end"},
						},
						Edges: []ir.IREdge{
							{ID: "e1", From: "n1", Port: "out", To: "n2"},
							{ID: "e2", From: "n2", Port: "out", To: "n3"},
						},
					},
					{
						ID:   "sa-ping",
						Name: "HealthPing",
						Nodes: []ir.IRNode{
							{ID: "n1", Type: "start"},
							{ID: "n2", Type: "httpResponse", Props: map[string]string{"status": "200", "body": `{"pong":true}`}},
							{ID: "n3", Type: "end"},
						},
						Edges: []ir.IREdge{
							{ID: "e1", From: "n1", Port: "out", To: "n2"},
							{ID: "e2", From: "n2", Port: "out", To: "n3"},
						},
					},
				},
				Handlers: []ir.IRHandler{
					{
						ID:           "h1",
						Name:         "OrdersApi",
						BasePath:     "/api/orders",
						AuthType:     "action",
						AuthActionID: "sa-auth",
						Ops: []ir.IRHandlerOp{
							{ID: "op1", Name: "List", Method: "GET", Path: "/", ActionID: "sa-list"},
							{ID: "op2", Name: "Ping", Method: "GET", Path: "/ping", ActionID: "sa-ping", AllowAnonymous: true},
						},
					},
				},
			}

			files, err := Generate(proj)
			if err != nil {
				t.Fatalf("%s Generate failed: %v", fw, err)
			}

			dir := t.TempDir()
			var handlerRel string
			for _, f := range files {
				full := filepath.Join(dir, f.Path)
				if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(full, []byte(f.Content), 0o644); err != nil {
					t.Fatal(err)
				}
				if f.Path == "src/handlers/index.ts" {
					handlerRel = f.Path
				}
			}
			if handlerRel == "" {
				t.Fatalf("%s: could not locate generated handler file", fw)
			}

			writeShim := func(pkg, body string) {
				p := filepath.Join(dir, "node_modules", pkg, "index.mjs")
				_ = os.MkdirAll(filepath.Dir(p), 0o755)
				_ = os.WriteFile(p, []byte(body), 0o644)
				_ = os.WriteFile(filepath.Join(dir, "node_modules", pkg, "package.json"), []byte(`{"name":"`+pkg+`","type":"module","exports":"./index.mjs"}`), 0o644)
			}
			writeShim("express", `export function Router() {
  const r = { _routes: [], get: (p, h) => r._routes.push({ method: "GET", path: p, h }), post: () => {}, put: () => {}, patch: () => {}, delete: () => {} };
  return r;
}
export default function(){};`)
			writeShim("jose", joseShimSource)
			writeShim("fastify", `export default function(){};`)
			writeShim("@hapi/hapi", `export default {};`)
			writeShim("@nestjs/common", `
export function Controller() { return (t) => t; }
export function Get() { return () => {}; }
export function Post() { return () => {}; }
export function Put() { return () => {}; }
export function Patch() { return () => {}; }
export function Delete() { return () => {}; }
export function Header() { return () => {}; }
export function Body() { return () => {}; }
export function Headers() { return () => {}; }
export function Param() { return () => {}; }
export function Query() { return () => {}; }
export function Module() { return (t) => t; }
`)

			runner := `
import assert from "node:assert/strict";
import { existsSync, readFileSync } from "node:fs";
import { registerHooks } from "node:module";
import { fileURLToPath } from "node:url";

registerHooks({
  resolve(specifier, context, nextResolve) {
    try {
      return nextResolve(specifier, context);
    } catch (err) {
      if (specifier.endsWith(".js") && context.parentURL) {
        const tsSpec = specifier.slice(0, -3) + ".ts";
        const candidate = fileURLToPath(new URL(tsSpec, context.parentURL));
        if (existsSync(candidate)) {
          return nextResolve(tsSpec, context);
        }
      }
      throw err;
    }
  },
  load(url, context, nextLoad) {
    if ("` + fw + `" === "nestjs" && url.endsWith("src/handlers/index.ts")) {
      const raw = readFileSync(fileURLToPath(url), "utf8");
      const routes = [];
      const lines = raw.split("\n");
      let pendingRoute = null;
      const cleaned = [];
      for (const line of lines) {
        const m = line.match(/^\s*@(Get|Post|Put|Patch|Delete)\(([^)]*)\)/);
        if (m) {
          const p = m[2].trim().replace(/^["']|["']$/g, "");
          pendingRoute = { method: m[1].toUpperCase(), path: "/" + p.replace(/^\/+/, "") };
          continue;
        }
        if (/^\s*@(Controller|Header)\b/.test(line)) continue;
        if (/^\s*@Module\b/.test(line)) {
          // Skip multi-line @Module({...}) decorator block.
          while (cleaned.length < lines.length) break;
          continue;
        }
        if (/^\s*controllers:\s*\[AppController\]/.test(line) || /^\s*\}\)\s*$/.test(line)) continue;
        const cleanedLine = line.replace(/@(Body|Headers|Param|Query)\([^)]*\)\s*/g, "");
        if (pendingRoute) {
          const fnMatch = cleanedLine.match(/^\s*(?:async\s+)?([A-Za-z0-9_]+)\s*\(/);
          if (fnMatch) {
            routes.push({ ...pendingRoute, key: fnMatch[1] });
            pendingRoute = null;
          }
        }
        cleaned.push(cleanedLine);
      }
      cleaned.push("\nAppController._routes = " + JSON.stringify(routes) + ";");
      return { format: "module-typescript", source: cleaned.join("\n"), shortCircuit: true };
    }
    return nextLoad(url, context);
  },
});

const mod = await import("./` + handlerRel + `");

process.env.JWT_SECRET = "mawam-test-jwt-signing-secret-at-least-32-bytes";
const { executeCrypto } = await import("./src/infra/index.js");
const adminToken = String((await executeCrypto({ operation: "signJwt", input: { sub: "u-admin", roles: ["Admin"] }, secret: process.env.JWT_SECRET, expiresIn: 300 })).token);
const viewerToken = String((await executeCrypto({ operation: "signJwt", input: { sub: "u-viewer", roles: ["Viewer"] }, secret: process.env.JWT_SECRET, expiresIn: 300 })).token);

const norm = (p) => String(p || "/").replace(/\/+$/, "") || "/";
async function dispatch(routes, method, path, headers = {}) {
  const r = routes.find((x) => x.method === method && norm(x.path) === norm(path));
  assert.ok(r, "missing route " + method + " " + path + " in " + JSON.stringify(routes.map((x) => x.method + " " + x.path)));
  return r.fn(headers);
}

const errStatus = (e) => e?.statusCode ?? e?.status ?? 500;
const routes = [];
if ("` + fw + `" === "express") {
  const router = mod.createApiRouter();
  for (const r of router._routes) {
    routes.push({ method: r.method, path: r.path, fn: async (headers) => {
      let status = 200, body = null;
      const res = { status: (s) => { status = s; return res; }, json: (b) => { body = b; return res; }, send: (b) => { body = b; return res; }, type: () => res, setHeader: () => res };
      try { await r.h({ headers, params: {}, query: {}, body: {} }, res, (e) => { if (e) throw e; }); } catch (e) { status = errStatus(e); body = { error: e.message }; }
      return { status, body };
    }});
  }
} else if ("` + fw + `" === "fastify") {
  const app = {
    get: (p, h) => routes.push({ method: "GET", path: p, fn: async (headers) => {
      let status = 200, body = null;
      const reply = { code: (s) => { status = s; return reply; }, send: (b) => { body = b; return reply; }, type: () => reply, header: () => reply };
      try { const out = await h({ headers, params: {}, query: {}, body: {} }, reply); if (out !== undefined && body === null) body = out; } catch (e) { status = errStatus(e); body = { error: e.message }; }
      return { status, body };
    }}),
    post: () => {}, put: () => {}, patch: () => {}, delete: () => {},
  };
  await mod.registerRoutes(app);
} else if ("` + fw + `" === "hapi") {
  const server = {
    route: (cfg) => routes.push({ method: cfg.method, path: cfg.path, fn: async (headers) => {
      let status = 200, body = null;
      const h = { response: (b) => { body = b; return { code: (s) => { status = s; return { type: () => ({ header: () => body }) }; }, type: () => ({ header: () => body }) }; } };
      try { const out = await cfg.handler({ headers, params: {}, query: {}, payload: {} }, h); if (out !== undefined && body === null) body = out; } catch (e) { status = errStatus(e); body = { error: e.message }; }
      return { status, body };
    }}),
  };
  mod.registerHapiRoutes(server);
} else if ("` + fw + `" === "nestjs") {
  const ctrl = new mod.AppController();
  for (const meta of mod.AppController._routes ?? []) {
    routes.push({ method: meta.method, path: meta.path, fn: async (headers) => {
      try { const out = await ctrl[meta.key]({}, {}, {}, headers.authorization); return { status: 200, body: out }; }
      catch (e) { return { status: errStatus(e), body: { error: e.message } }; }
    }});
  }
}

const denied = await dispatch(routes, "GET", "/api/orders", {});
assert.equal(denied.status, 401, "expected 401 for unauthenticated protected route, got " + JSON.stringify(denied));

const forgedOnly = await dispatch(routes, "GET", "/api/orders", { "x-roles": "Admin" });
assert.equal(forgedOnly.status, 401, "expected forged x-roles without token to be ignored and rejected, got " + JSON.stringify(forgedOnly));

const forgedWithInvalidToken = await dispatch(routes, "GET", "/api/orders", { "x-roles": "Admin", authorization: "Bearer invalid-token" });
assert.equal(forgedWithInvalidToken.status, 401, "expected forged x-roles with invalid token to be rejected, got " + JSON.stringify(forgedWithInvalidToken));

const wrongRole = await dispatch(routes, "GET", "/api/orders", { "x-roles": "Admin", authorization: "Bearer " + viewerToken });
assert.equal(wrongRole.status, 403, "expected 403 for verified wrong role even with forged x-roles, got " + JSON.stringify(wrongRole));

const allowed = await dispatch(routes, "GET", "/api/orders", { "x-roles": "Viewer", authorization: "Bearer " + adminToken });
assert.equal(allowed.status, 200, "expected 200 for verified Admin token regardless of x-roles, got " + JSON.stringify(allowed));

const pub = await dispatch(routes, "GET", "/api/orders/ping", {});
assert.equal(pub.status, 200, "expected 200 for explicit AllowAnonymous route, got " + JSON.stringify(pub));
console.log("HTTP_AUTH_OK");
`
			runnerPath := filepath.Join(dir, "verify-http-auth.mjs")
			if err := os.WriteFile(runnerPath, []byte(runner), 0o644); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command(nodeBin, "--experimental-strip-types", runnerPath)
			cmd.Dir = dir
			out, runErr := cmd.CombinedOutput()
			if runErr != nil || !strings.Contains(string(out), "HTTP_AUTH_OK") {
				t.Fatalf("%s HTTP auth execution failed: err=%v\nout:\n%s", fw, runErr, string(out))
			}

			// Deliberate regression check: strip requireBearer call from generated handler and prove test fails.
			hPath := filepath.Join(dir, handlerRel)
			orig, _ := os.ReadFile(hPath)
			mutated := strings.ReplaceAll(string(orig), "await requireBearer(", "// stripped requireBearer(")
			_ = os.WriteFile(hPath, []byte(mutated), 0o644)
			regCmd := exec.Command(nodeBin, "--experimental-strip-types", runnerPath)
			regCmd.Dir = dir
			if regOut, regErr := regCmd.CombinedOutput(); regErr == nil {
				t.Fatalf("%s expected deliberate auth-bypass regression to fail HTTP test, but it passed:\n%s", fw, string(regOut))
			}
		})
	}
}
