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
						Name:       "Returns403WhenUnauthorized",
						Assertions: []ir.IRTestAssertion{{Kind: "httpStatus", Expected: "403"}},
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
  return {
    toBeDefined() { assert.notEqual(val, undefined, msg); },
    toBe(exp) { assert.equal(val, exp, msg); },
    toBeLessThan(n) { assert.ok(val < n, msg || (val + " < " + n)); },
    toBeGreaterThanOrEqual(n) { assert.ok(val >= n, msg || (val + " >= " + n)); },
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
}
