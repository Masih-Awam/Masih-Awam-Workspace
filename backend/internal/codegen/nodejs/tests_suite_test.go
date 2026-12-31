package nodejs

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/ir"
)

func TestGenerateSuiteEmitsConcreteOutcomeAssertions(t *testing.T) {
	proj := ir.IRProject{
		ID:          "p-suite",
		Name:        "SuiteProj",
		Kind:        "backend",
		StackID:     "nodejs",
		FrameworkID: "express",
		RepositoryActions: []ir.IRFlow{
			{ID: "ra-1", Name: "CreateItem"},
		},
		ServerActions: []ir.IRFlow{
			{ID: "sa-auth", Name: "RequireAuth"},
			{ID: "sa-1", Name: "ProcessOrder"},
		},
		Handlers: []ir.IRHandler{
			{
				ID:           "h-1",
				Name:         "OrdersApi",
				BasePath:     "/api/orders",
				AuthType:     "action",
				AuthActionID: "sa-auth",
				Ops:          []ir.IRHandlerOp{{ID: "op-1", Name: "Create", Method: "POST", Path: "/", ActionID: "sa-1"}},
			},
		},
		TestSuites: []ir.IRTestSuite{
			{
				ID:    "ts-1",
				Name:  "OrdersSuite",
				Layer: "logic",
				Cases: []ir.IRTestCase{
					{
						ID:       "tc-repo",
						Name:     "CreatesItemWithExpectedStatus",
						TargetID: "ra-1",
						Assertions: []ir.IRTestAssertion{
							{Kind: "equals", Target: "status", Expected: "created"},
						},
					},
					{
						ID:       "tc-err",
						Name:     "RejectsInvalidOrder",
						TargetID: "sa-1",
						Assertions: []ir.IRTestAssertion{
							{Kind: "errorContains", Expected: "invalid order"},
							{Kind: "httpStatus", Expected: "400"},
						},
					},
					{
						ID:       "tc-handler",
						Name:     "HandlerMethodAndPath",
						TargetID: "h-1",
					},
					{
						ID:       "tc-missing",
						Name:     "MissingTargetFailsClosed",
						TargetID: "non-existent",
					},
				},
			},
		},
	}

	files, err := Generate(proj)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	var out string
	for _, f := range files {
		if strings.HasSuffix(f.Path, ".test.ts") && strings.Contains(f.Content, "OrdersSuite") {
			out = f.Content
			break
		}
	}
	if out == "" {
		t.Fatal("generated test suite file not found")
	}

	for _, forbidden := range []string{
		"expect(db).toBeDefined()",
		`expect(typeof "CreateItem").toBe("string")`,
		".toBeTruthy()",
	} {
		if strings.Contains(out, forbidden) {
			t.Fatalf("generated test suite must not contain superficial assertion %q:\n%s", forbidden, out)
		}
	}

	for _, want := range []string{
		`createApiRouter`,
		`../src/handlers/index.js`,
		`expect(response.status).toBeLessThan(400)`,
		`expect(String((result as unknown as Record<string, unknown>)["status"])).toBe("created")`,
		`expect(String((caught as Error)?.message ?? caught)).toContain("invalid order")`,
		`expect((caught as { status?: number })?.status).toBe(400)`,
		`expect.fail("Unresolved test target for MissingTargetFailsClosed")`,
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected generated test suite to contain concrete assertion %q:\n%s", want, out)
		}
	}
}

func TestGeneratedHandlerSuiteExecutesActualRouteAndDetectsRouteRegression(t *testing.T) {
	nodeBin, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not available in PATH")
	}
	proj := ir.IRProject{
		ID:          "p-route-exec",
		Name:        "RouteExec",
		Kind:        "backend",
		StackID:     "nodejs",
		FrameworkID: "express",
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
				ID:   "sa-ok",
				Name: "GetItem",
				Nodes: []ir.IRNode{
					{ID: "n1", Type: "start"},
					{ID: "n2", Type: "end"},
				},
				Edges: []ir.IREdge{
					{ID: "e1", From: "n1", Port: "out", To: "n2"},
				},
			},
			{
				ID:   "sa-del",
				Name: "DeleteItem",
				Nodes: []ir.IRNode{
					{ID: "n1", Type: "start"},
					{ID: "n2", Type: "httpResponse", Props: map[string]string{"status": "204"}},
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
				ID:           "h-items",
				Name:         "ItemsApi",
				BasePath:     "/api/items",
				AuthType:     "action",
				AuthActionID: "sa-auth",
				Ops: []ir.IRHandlerOp{
					{ID: "op-get", Name: "Get", Method: "GET", Path: "/", ActionID: "sa-ok"},
					{ID: "op-del", Name: "Delete", Method: "DELETE", Path: "/", ActionID: "sa-del", AllowAnonymous: true},
				},
			},
		},
		TestSuites: []ir.IRTestSuite{
			{
				ID:          "ts-http",
				Name:        "ItemsRouteSuite",
				Layer:       "handlers",
				TargetID:    "h-items",
				OperationID: "op-get",
				Cases: []ir.IRTestCase{
					{
						ID:         "tc-get",
						Name:       "Returns200WhenAuthorized",
						RoleID:     "Admin",
						Assertions: []ir.IRTestAssertion{{Kind: "httpStatus", Expected: "200"}},
					},
					{
						ID:         "tc-denied",
						Name:       "Returns401WhenUnauthenticated",
						Assertions: []ir.IRTestAssertion{{Kind: "httpStatus", Expected: "401"}},
					},
				},
			},
			{
				ID:          "ts-http-del",
				Name:        "ItemsDeleteSuite",
				Layer:       "handlers",
				TargetID:    "h-items",
				OperationID: "op-del",
				Cases: []ir.IRTestCase{
					{
						ID:         "tc-del",
						Name:       "Returns204OnDelete",
						Assertions: []ir.IRTestAssertion{{Kind: "httpStatus", Expected: "204"}},
					},
				},
			},
		},
	}

	files, err := Generate(proj)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	dir := t.TempDir()
	var suiteTestRels []string
	for _, f := range files {
		full := filepath.Join(dir, f.Path)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(f.Content), 0o644); err != nil {
			t.Fatal(err)
		}
		if strings.HasSuffix(f.Path, ".test.ts") && (strings.Contains(f.Content, "ItemsRouteSuite") || strings.Contains(f.Content, "ItemsDeleteSuite")) {
			suiteTestRels = append(suiteTestRels, f.Path)
		}
	}
	if len(suiteTestRels) != 2 {
		t.Fatalf("expected 2 generated handler test suite files, got %d", len(suiteTestRels))
	}

	writeShim := func(pkg, body string) {
		p := filepath.Join(dir, "node_modules", pkg, "index.mjs")
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		_ = os.WriteFile(p, []byte(body), 0o644)
		_ = os.WriteFile(filepath.Join(dir, "node_modules", pkg, "package.json"), []byte(`{"name":"`+pkg+`","type":"module","exports":"./index.mjs"}`), 0o644)
	}
	// Callable Express-style Router (NO _routes shim!): res.json() / res.end() must resolve without calling next().
	writeShim("jose", joseShimSource)
	writeShim("express", `export function Router() {
  const routes = [];
  const r = function(req, res, next) {
    const m = routes.find((x) => x.method === req.method && x.path === req.path);
    if (!m) return next();
    Promise.resolve(m.h(req, res, next)).catch(next);
  };
  for (const method of ["GET", "POST", "PUT", "PATCH", "DELETE"]) {
    r[method.toLowerCase()] = (p, h) => routes.push({ method, path: p, h });
  }
  return r;
}
export default function(){};`)
	writeShim("vitest", `import assert from "node:assert/strict";
const tests = [];
export function describe(_name, fn) { fn(); }
export function it(name, fn) { tests.push({ name, fn }); }
export function expect(val, msg) {
  const failMsg = (fallback) => msg === undefined ? fallback : msg;
  return {
    toBeDefined() { assert.notEqual(val, undefined, failMsg("expected defined")); },
    toBe(exp) { assert.equal(val, exp, failMsg("expected " + JSON.stringify(exp))); },
    toBeLessThan(n) { assert.ok(val < n, failMsg(val + " < " + n)); },
    toBeGreaterThanOrEqual(n) { assert.ok(val >= n, failMsg(val + " >= " + n)); },
    toContain(sub) { assert.ok(String(val).includes(sub), msg); },
    toBeInstanceOf(cls) { assert.ok(val instanceof cls, msg); },
  };
}
expect.fail = (m) => assert.fail(m);
export async function __runAll() {
  for (const t of tests) await t.fn();
}`)

	runner := `
import { existsSync } from "node:fs";
import { registerHooks } from "node:module";
import { fileURLToPath } from "node:url";

registerHooks({
  resolve(specifier, context, nextResolve) {
    try { return nextResolve(specifier, context); } catch (err) {
      if (specifier.endsWith(".js") && context.parentURL) {
        const tsSpec = specifier.slice(0, -3) + ".ts";
        if (existsSync(fileURLToPath(new URL(tsSpec, context.parentURL)))) return nextResolve(tsSpec, context);
      }
      throw err;
    }
  },
});
const vitest = await import("vitest");
` + fmt.Sprintf("await import(\"./%s\");\nawait import(\"./%s\");\n", suiteTestRels[0], suiteTestRels[1]) + `await vitest.__runAll();
`
	if err := os.WriteFile(filepath.Join(dir, "run.mjs"), []byte(runner), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(nodeBin, "--experimental-strip-types", "run.mjs")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generated handler test failed on unmodified route: %v\n%s", err, string(out))
	}

	// Mutate generated route status to 500 without touching the underlying serverAction; generated test MUST fail.
	handlersPath := filepath.Join(dir, "src/handlers/index.ts")
	rawHandlers, err := os.ReadFile(handlersPath)
	if err != nil {
		t.Fatal(err)
	}
	mutated := strings.Replace(string(rawHandlers), "res.json(result);", "res.status(500).json({ error: \"route broken\" });", 1)
	if err := os.WriteFile(handlersPath, []byte(mutated), 0o644); err != nil {
		t.Fatal(err)
	}
	cmdMut := exec.Command(nodeBin, "--experimental-strip-types", "run.mjs")
	cmdMut.Dir = dir
	if out, err := cmdMut.CombinedOutput(); err == nil {
		t.Fatalf("expected generated handler test to fail when generated route is mutated, but it passed:\n%s", string(out))
	}

	// Missing-route mutation: rename /api/items -> /api/missing; unmatched route MUST fail (not resolve 200).
	missingRoute := strings.ReplaceAll(string(rawHandlers), "/api/items", "/api/missing")
	if err := os.WriteFile(handlersPath, []byte(missingRoute), 0o644); err != nil {
		t.Fatal(err)
	}
	cmdMiss := exec.Command(nodeBin, "--experimental-strip-types", "run.mjs")
	cmdMiss.Dir = dir
	if out, err := cmdMiss.CombinedOutput(); err == nil {
		t.Fatalf("expected generated handler test to reject unmatched route, but it passed:\n%s", string(out))
	}
}

func TestGeneratedNestJSHandlerSuiteObservesHttpCodeDecoratorAndDetectsRemoval(t *testing.T) {
	nodeBin, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not available in PATH")
	}
	proj := ir.IRProject{
		ID:          "p-nest-204",
		Name:        "Nest204",
		Kind:        "backend",
		StackID:     "nodejs",
		FrameworkID: "nestjs",
		ServerActions: []ir.IRFlow{
			{
				ID:   "sa-get-204",
				Name: "GetEmpty",
				Nodes: []ir.IRNode{
					{ID: "n1", Type: "start"},
					{ID: "n2", Type: "httpResponse", Props: map[string]string{"status": "204"}},
					{ID: "n3", Type: "end"},
				},
				Edges: []ir.IREdge{
					{ID: "e1", From: "n1", Port: "out", To: "n2"},
					{ID: "e2", From: "n2", Port: "out", To: "n3"},
				},
			},
			{
				ID:   "sa-post-200",
				Name: "PostOk",
				Nodes: []ir.IRNode{
					{ID: "p1", Type: "start"},
					{ID: "p2", Type: "httpResponse", Props: map[string]string{"status": "200"}},
					{ID: "p3", Type: "end"},
				},
				Edges: []ir.IREdge{
					{ID: "pe1", From: "p1", Port: "out", To: "p2"},
					{ID: "pe2", From: "p2", Port: "out", To: "p3"},
				},
			},
		},
		Handlers: []ir.IRHandler{
			{
				ID:       "h-items",
				Name:     "ItemsApi",
				BasePath: "/api/items",
				Ops: []ir.IRHandlerOp{
					{ID: "op-get", Name: "GetEmpty", Method: "GET", Path: "/", ActionID: "sa-get-204", AllowAnonymous: true},
					{ID: "op-post", Name: "PostOk", Method: "POST", Path: "/", ActionID: "sa-post-200", AllowAnonymous: true},
				},
			},
		},
		TestSuites: []ir.IRTestSuite{
			{
				ID:          "ts-nest-get-204",
				Name:        "NestGet204Suite",
				Layer:       "handlers",
				TargetID:    "h-items",
				OperationID: "op-get",
				Cases: []ir.IRTestCase{
					{
						ID:         "tc-get-204",
						Name:       "Returns204FromHttpCodeDecorator",
						Assertions: []ir.IRTestAssertion{{Kind: "httpStatus", Expected: "204"}},
					},
				},
			},
			{
				ID:          "ts-nest-post-200",
				Name:        "NestPost200Suite",
				Layer:       "handlers",
				TargetID:    "h-items",
				OperationID: "op-post",
				Cases: []ir.IRTestCase{
					{
						ID:         "tc-post-200",
						Name:       "ReturnsExplicit200OverridingNestDefault201",
						Assertions: []ir.IRTestAssertion{{Kind: "httpStatus", Expected: "200"}},
					},
				},
			},
		},
	}

	files, err := Generate(proj)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	dir := t.TempDir()
	var suiteRels []string
	for _, f := range files {
		full := filepath.Join(dir, f.Path)
		_ = os.MkdirAll(filepath.Dir(full), 0o755)
		_ = os.WriteFile(full, []byte(f.Content), 0o644)
		if strings.HasSuffix(f.Path, ".test.ts") && (strings.Contains(f.Content, "NestGet204Suite") || strings.Contains(f.Content, "NestPost200Suite")) {
			suiteRels = append(suiteRels, f.Path)
		}
	}
	if len(suiteRels) != 2 {
		t.Fatalf("expected 2 NestJS suite files, got %v", suiteRels)
	}
	handlersPath := filepath.Join(dir, "src/handlers/index.ts")
	rawHandlers, err := os.ReadFile(handlersPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(rawHandlers), "@HttpCode(204)") || !strings.Contains(string(rawHandlers), "@HttpCode(200)") {
		t.Fatalf("expected generated NestJS controller to emit @HttpCode(204) and @HttpCode(200):\n%s", string(rawHandlers))
	}

	writeShim := func(pkg, body string) {
		p := filepath.Join(dir, "node_modules", pkg, "index.mjs")
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		_ = os.WriteFile(p, []byte(body), 0o644)
		_ = os.WriteFile(filepath.Join(dir, "node_modules", pkg, "package.json"), []byte(`{"name":"`+pkg+`","type":"module","exports":"./index.mjs"}`), 0o644)
	}
	writeShim("@nestjs/common", `
const meta = new WeakMap();
if (typeof Reflect.defineMetadata !== "function") {
  Reflect.defineMetadata = (key, val, target) => {
    let map = meta.get(target);
    if (!map) { map = new Map(); meta.set(target, map); }
    map.set(key, val);
  };
}
if (typeof Reflect.getMetadata !== "function") {
  Reflect.getMetadata = (key, target) => meta.get(target)?.get(key);
}
export function Controller() {
  return (t) => t;
}
export function Get() { return () => {}; }
export function Post() { return () => {}; }
export function Put() { return () => {}; }
export function Patch() { return () => {}; }
export function Delete() { return () => {}; }
export function HttpCode(code) { return (_target, _key, descriptor) => { Reflect.defineMetadata("__httpCode__", code, descriptor.value); return descriptor; }; }
export function Header() { return () => {}; }
export function Body() { return () => {}; }
export function Headers() { return () => {}; }
export function Param() { return () => {}; }
export function Query() { return () => {}; }
export function Module() { return (t) => t; }
`)
	writeShim("vitest", `import assert from "node:assert/strict";
const tests = [];
export function describe(_name, fn) { fn(); }
export function it(name, fn) { tests.push({ name, fn }); }
export function expect(val, msg) {
  return {
    toBeDefined() { assert.notEqual(val, undefined, msg); },
    toBe(exp) { assert.equal(val, exp, msg); },
    toBeLessThan(n) { assert.ok(val < n, msg); },
    toBeGreaterThanOrEqual(n) { assert.ok(val >= n, msg); },
    toContain(sub) { assert.ok(String(val).includes(sub), msg); },
    toBeInstanceOf(cls) { assert.ok(val instanceof cls, msg); },
  };
}
export async function __runAll() { for (const t of tests) await t.fn(); }
`)
	runner := `
import { existsSync, readFileSync } from "node:fs";
import { registerHooks } from "node:module";
import { fileURLToPath } from "node:url";

registerHooks({
  resolve(specifier, context, nextResolve) {
    try { return nextResolve(specifier, context); } catch (err) {
      if (specifier.endsWith(".js") && context.parentURL) {
        const tsSpec = specifier.slice(0, -3) + ".ts";
        if (existsSync(fileURLToPath(new URL(tsSpec, context.parentURL)))) return nextResolve(tsSpec, context);
      }
      throw err;
    }
  },
  load(url, context, nextLoad) {
    if (url.endsWith("src/handlers/index.ts")) {
      const raw = readFileSync(fileURLToPath(url), "utf8");
      const lines = raw.split("\n");
      const out = [];
      const httpCodeAttach = [];
      let pendingCode = null;
      for (const line of lines) {
        if (line.startsWith("@Module(")) break;
        const hc = line.match(/@HttpCode\((\d+)\)/);
        if (hc) { pendingCode = Number(hc[1]); continue; }
        if (/^\s*@(Controller|Get|Post|Put|Patch|Delete|Header|Module)\(/.test(line)) continue;
        const m = line.match(/async\s+(handle\w+)\(/);
        if (m && pendingCode !== null) {
          httpCodeAttach.push("HttpCode(" + pendingCode + ")(AppController.prototype, " + JSON.stringify(m[1]) + ", Object.getOwnPropertyDescriptor(AppController.prototype, " + JSON.stringify(m[1]) + "));");
          pendingCode = null;
        }
        out.push(line.replace(/@(Param|Query|Body|Headers)\([^)]*\)\s*/g, ""));
      }
      return { format: "module-typescript", shortCircuit: true, source: out.join("\n") + "\n" + httpCodeAttach.join("\n") };
    }
    return nextLoad(url, context);
  },
});
const vitest = await import("vitest");
` + fmt.Sprintf("await import(\"./%s\");\nawait import(\"./%s\");\n", suiteRels[0], suiteRels[1]) + `await vitest.__runAll();
`
	_ = os.WriteFile(filepath.Join(dir, "run.mjs"), []byte(runner), 0o644)
	cmd := exec.Command(nodeBin, "--experimental-strip-types", "run.mjs")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("NestJS 204/200 test failed: %v\n%s", err, string(out))
	}

	// Remove @HttpCode(204) -> observed GET status drops to default 200 and MUST fail.
	_ = os.WriteFile(handlersPath, []byte(strings.ReplaceAll(string(rawHandlers), "@HttpCode(204)", "")), 0o644)
	cmdMut204 := exec.Command(nodeBin, "--experimental-strip-types", "run.mjs")
	cmdMut204.Dir = dir
	if out, err := cmdMut204.CombinedOutput(); err == nil {
		t.Fatalf("expected NestJS GET 204 test to fail when @HttpCode(204) is removed, but it passed:\n%s", string(out))
	}

	// Remove @HttpCode(200) -> observed POST status jumps to Nest default 201 and MUST fail.
	_ = os.WriteFile(handlersPath, []byte(strings.ReplaceAll(string(rawHandlers), "@HttpCode(200)", "")), 0o644)
	cmdMut200 := exec.Command(nodeBin, "--experimental-strip-types", "run.mjs")
	cmdMut200.Dir = dir
	if out, err := cmdMut200.CombinedOutput(); err == nil {
		t.Fatalf("expected NestJS POST 200 test to fail when @HttpCode(200) is removed, but it passed:\n%s", string(out))
	}
}

func TestGeneratedNestJSStandalonePost200ImportsHttpCodeAndExecutes(t *testing.T) {
	nodeBin, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not available in PATH")
	}
	proj := ir.IRProject{
		ID:          "p-nest-post-200",
		Name:        "NestPost200Only",
		Kind:        "backend",
		StackID:     "nodejs",
		FrameworkID: "nestjs",
		ServerActions: []ir.IRFlow{
			{
				ID:   "sa-post-200",
				Name: "PostOk",
				Nodes: []ir.IRNode{
					{ID: "p1", Type: "start"},
					{ID: "p2", Type: "httpResponse", Props: map[string]string{"status": "200"}},
					{ID: "p3", Type: "end"},
				},
				Edges: []ir.IREdge{
					{ID: "pe1", From: "p1", Port: "out", To: "p2"},
					{ID: "pe2", From: "p2", Port: "out", To: "p3"},
				},
			},
		},
		Handlers: []ir.IRHandler{
			{
				ID:       "h-items",
				Name:     "ItemsApi",
				BasePath: "/api/items",
				Ops: []ir.IRHandlerOp{
					{ID: "op-post", Name: "PostOk", Method: "POST", Path: "/", ActionID: "sa-post-200", AllowAnonymous: true},
				},
			},
		},
		TestSuites: []ir.IRTestSuite{
			{
				ID:          "ts-nest-post-200",
				Name:        "NestStandalonePost200Suite",
				Layer:       "handlers",
				TargetID:    "h-items",
				OperationID: "op-post",
				Cases: []ir.IRTestCase{
					{
						ID:         "tc-post-200",
						Name:       "ReturnsExplicit200",
						Assertions: []ir.IRTestAssertion{{Kind: "httpStatus", Expected: "200"}},
					},
				},
			},
		},
	}

	files, err := Generate(proj)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	dir := t.TempDir()
	var suiteRel string
	for _, f := range files {
		full := filepath.Join(dir, f.Path)
		_ = os.MkdirAll(filepath.Dir(full), 0o755)
		_ = os.WriteFile(full, []byte(f.Content), 0o644)
		if strings.HasSuffix(f.Path, ".test.ts") && strings.Contains(f.Content, "NestStandalonePost200Suite") {
			suiteRel = f.Path
		}
	}
	handlersPath := filepath.Join(dir, "src/handlers/index.ts")
	rawHandlers, err := os.ReadFile(handlersPath)
	if err != nil {
		t.Fatal(err)
	}
	src := string(rawHandlers)
	if !strings.Contains(src, "HttpCode") || !strings.Contains(src, `from "@nestjs/common"`) || !strings.Contains(src, "@HttpCode(200)") {
		t.Fatalf("expected standalone POST 200 NestJS controller to import HttpCode and emit @HttpCode(200):\n%s", src)
	}

	writeShim := func(pkg, body string) {
		p := filepath.Join(dir, "node_modules", pkg, "index.mjs")
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		_ = os.WriteFile(p, []byte(body), 0o644)
		_ = os.WriteFile(filepath.Join(dir, "node_modules", pkg, "package.json"), []byte(`{"name":"`+pkg+`","type":"module","exports":"./index.mjs"}`), 0o644)
	}
	writeShim("@nestjs/common", `
const meta = new WeakMap();
if (typeof Reflect.defineMetadata !== "function") {
  Reflect.defineMetadata = (key, val, target) => {
    let map = meta.get(target);
    if (!map) { map = new Map(); meta.set(target, map); }
    map.set(key, val);
  };
}
if (typeof Reflect.getMetadata !== "function") {
  Reflect.getMetadata = (key, target) => meta.get(target)?.get(key);
}
export function Controller() { return (t) => t; }
export function Get() { return () => {}; }
export function Post() { return () => {}; }
export function Put() { return () => {}; }
export function Patch() { return () => {}; }
export function Delete() { return () => {}; }
export function HttpCode(code) { return (_target, _key, descriptor) => { Reflect.defineMetadata("__httpCode__", code, descriptor.value); return descriptor; }; }
export function Header() { return () => {}; }
export function Body() { return () => {}; }
export function Headers() { return () => {}; }
export function Param() { return () => {}; }
export function Query() { return () => {}; }
export function Module() { return (t) => t; }
`)
	writeShim("vitest", `import assert from "node:assert/strict";
const tests = [];
export function describe(_name, fn) { fn(); }
export function it(name, fn) { tests.push({ name, fn }); }
export function expect(val, msg) {
  return {
    toBeDefined() { assert.notEqual(val, undefined, msg); },
    toBe(exp) { assert.equal(val, exp, msg); },
    toBeLessThan(n) { assert.ok(val < n, msg); },
    toBeGreaterThanOrEqual(n) { assert.ok(val >= n, msg); },
    toContain(sub) { assert.ok(String(val).includes(sub), msg); },
    toBeInstanceOf(cls) { assert.ok(val instanceof cls, msg); },
  };
}
export async function __runAll() { for (const t of tests) await t.fn(); }
`)
	runner := `
import { existsSync, readFileSync } from "node:fs";
import { registerHooks } from "node:module";
import { fileURLToPath } from "node:url";

registerHooks({
  resolve(specifier, context, nextResolve) {
    try { return nextResolve(specifier, context); } catch (err) {
      if (specifier.endsWith(".js") && context.parentURL) {
        const tsSpec = specifier.slice(0, -3) + ".ts";
        if (existsSync(fileURLToPath(new URL(tsSpec, context.parentURL)))) return nextResolve(tsSpec, context);
      }
      throw err;
    }
  },
  load(url, context, nextLoad) {
    if (url.endsWith("src/handlers/index.ts")) {
      const raw = readFileSync(fileURLToPath(url), "utf8");
      const lines = raw.split("\n");
      const out = [];
      const httpCodeAttach = [];
      let pendingCode = null;
      for (const line of lines) {
        if (line.startsWith("@Module(")) break;
        const hc = line.match(/@HttpCode\((\d+)\)/);
        if (hc) { pendingCode = Number(hc[1]); continue; }
        if (/^\s*@(Controller|Get|Post|Put|Patch|Delete|Header|Module)\(/.test(line)) continue;
        const m = line.match(/async\s+(handle\w+)\(/);
        if (m && pendingCode !== null) {
          httpCodeAttach.push("HttpCode(" + pendingCode + ")(AppController.prototype, " + JSON.stringify(m[1]) + ", Object.getOwnPropertyDescriptor(AppController.prototype, " + JSON.stringify(m[1]) + "));");
          pendingCode = null;
        }
        out.push(line.replace(/@(Param|Query|Body|Headers)\([^)]*\)\s*/g, ""));
      }
      return { format: "module-typescript", shortCircuit: true, source: out.join("\n") + "\n" + httpCodeAttach.join("\n") };
    }
    return nextLoad(url, context);
  },
});
const vitest = await import("vitest");
await import("./` + suiteRel + `");
await vitest.__runAll();
`
	_ = os.WriteFile(filepath.Join(dir, "run.mjs"), []byte(runner), 0o644)
	cmd := exec.Command(nodeBin, "--experimental-strip-types", "run.mjs")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("NestJS standalone POST 200 test failed: %v\n%s", err, string(out))
	}

	_ = os.WriteFile(handlersPath, []byte(strings.ReplaceAll(src, "@HttpCode(200)", "")), 0o644)
	cmdMut := exec.Command(nodeBin, "--experimental-strip-types", "run.mjs")
	cmdMut.Dir = dir
	if out, err := cmdMut.CombinedOutput(); err == nil {
		t.Fatalf("expected standalone POST 200 test to fail when @HttpCode(200) is removed, but it passed:\n%s", string(out))
	}
}
