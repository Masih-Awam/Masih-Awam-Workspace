package nodejs_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/ir"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/nodejs"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/publish"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandboxd"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

func TestGeneratedNodeJSExpressAndNestJSRealFlowCoverageShards(t *testing.T) {
	nodeBin, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not available in PATH")
	}

	for _, framework := range []string{"express", "nestjs"} {
		t.Run(framework, func(t *testing.T) {
			proj := ir.IRProject{
				ID:          "p-cov-" + framework,
				Name:        "Cov" + framework,
				Slug:        "cov-" + framework,
				Kind:        "backend",
				StackID:     "nodejs",
				FrameworkID: framework,
				ServerActions: []ir.IRFlow{
					{
						ID:   "sa-check",
						Name: "CheckAmount",
						Inputs: []ir.IRParam{
							{ID: "in-amt", Name: "Amount", DataType: "integer"},
						},
						Outputs: []ir.IRParam{
							{ID: "out-status", Name: "Status", DataType: "text"},
						},
						Nodes: []ir.IRNode{
							{ID: "n-start", Type: "start", Name: "Start"},
							{ID: "n-if", Type: "if", Name: "Positive", Props: map[string]string{"condition": "Amount > 0"}},
							{ID: "n-ok", Type: "assign", Name: "SetOK", Assignments: []ir.IRAssignment{{VariableID: "out-status", Value: `"accepted"`}}},
							{ID: "n-err", Type: "raiseException", Name: "Reject", Props: map[string]string{"message": `"invalid amount"`, "status": "400"}},
							{ID: "n-end", Type: "end", Name: "End"},
						},
						Edges: []ir.IREdge{
							{ID: "e1", From: "n-start", Port: "out", To: "n-if"},
							{ID: "e2", From: "n-if", Port: "true", To: "n-ok"},
							{ID: "e3", From: "n-if", Port: "false", To: "n-err"},
							{ID: "e4", From: "n-ok", Port: "out", To: "n-end"},
						},
					},
				},
				TestSuites: []ir.IRTestSuite{
					{
						ID:       "ts-check",
						Name:     "CheckAmountSuite",
						Layer:    "logic",
						TargetID: "sa-check",
						Cases: []ir.IRTestCase{
							{
								ID:     "tc-true",
								Name:   "accepts positive amount",
								Inputs: map[string]any{"Amount": 10},
								Assertions: []ir.IRTestAssertion{
									{Kind: "outputField", Target: "status", Expected: "accepted"},
								},
							},
							{
								ID:     "tc-false",
								Name:   "rejects non-positive amount",
								Inputs: map[string]any{"Amount": 0},
								Assertions: []ir.IRTestAssertion{
									{Kind: "errorContains", Expected: "invalid amount"},
								},
							},
						},
					},
				},
			}

			files, genErr := nodejs.Generate(proj)
			if genErr != nil {
				t.Fatalf("Generate(%s): %v", framework, genErr)
			}

			dir := t.TempDir()
			var suiteRel string
			for _, f := range files {
				full := filepath.Join(dir, filepath.FromSlash(f.Path))
				if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(full, f.Bytes(), 0o644); err != nil {
					t.Fatal(err)
				}
				if strings.HasPrefix(f.Path, "tests/logic/") && strings.HasSuffix(f.Path, ".test.ts") {
					suiteRel = f.Path
				}
			}
			if suiteRel == "" {
				t.Fatalf("no generated suite test file found for %s", framework)
			}

			vitestDir := filepath.Join(dir, "node_modules", "vitest")
			if err := os.MkdirAll(vitestDir, 0o755); err != nil {
				t.Fatal(err)
			}
			_ = os.WriteFile(filepath.Join(vitestDir, "package.json"), []byte(`{"name":"vitest","type":"module","exports":"./index.mjs"}`), 0o644)
			_ = os.WriteFile(filepath.Join(vitestDir, "index.mjs"), []byte(`import assert from "node:assert/strict";
const tests = [];
export function describe(_n, fn) { fn(); }
export function it(name, fn) { tests.push({ name, fn }); }
export function expect(val, msg) {
  return {
    toBeDefined() { assert.notEqual(val, undefined, msg); },
    toBe(exp) { assert.equal(val, exp, msg); },
    toContain(sub) { assert.ok(String(val).includes(sub), msg); },
    toBeInstanceOf(cls) { assert.ok(val instanceof cls, msg); },
  };
}
export async function __runAll() {
  for (const t of tests) await t.fn();
}`), 0o644)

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
await import("./` + suiteRel + `");
await vitest.__runAll();
`
			if err := os.WriteFile(filepath.Join(dir, "run.mjs"), []byte(runner), 0o644); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command(nodeBin, "--experimental-strip-types", "run.mjs")
			cmd.Dir = dir
			if out, runErr := cmd.CombinedOutput(); runErr != nil {
				t.Fatalf("node execution (%s) failed: %v\n%s", framework, runErr, string(out))
			}

			covRun := sandboxd.ReadCoverageReport(dir)
			if covRun == nil {
				t.Fatalf("expected non-nil FlowCoverageRun from .mawam-coverage shards")
			}
			for _, nid := range []string{"n-start", "n-if", "n-ok", "n-err", "n-end"} {
				if !slices.Contains(covRun.Nodes["sa-check"], nid) {
					t.Fatalf("expected node %q in measured nodes %v", nid, covRun.Nodes["sa-check"])
				}
			}
			for _, eid := range []string{"n-if:true", "n-if:false"} {
				if !slices.Contains(covRun.Edges["sa-check"], eid) {
					t.Fatalf("expected branch edge %q in measured edges %v", eid, covRun.Edges["sa-check"])
				}
			}
			if covRun.CaseAssertions["tc-true"] < 1 || covRun.CaseAssertions["tc-false"] < 1 {
				t.Fatalf("expected per-case assertions for tc-true and tc-false, got %+v", covRun.CaseAssertions)
			}

			ev, pct, warn, step, check := publish.EvaluateCoverage(proj, toolchain.VerifyResult{
				Cases: []toolchain.TestCaseOutcome{
					{SuiteID: "ts-check", CaseID: "tc-true", Status: "passed"},
					{SuiteID: "ts-check", CaseID: "tc-false", Status: "passed"},
				},
				Coverage: covRun,
			})
			rawEv, _ := json.Marshal(ev)
			if ev.Status != "pass" || pct != 100.0 || warn != "" || !step.OK || check.Status != publish.CheckPassed {
				t.Fatalf("expected 100%% EvaluateCoverage pass, got ev=%s pct=%.1f warn=%q step=%+v check=%+v", rawEv, pct, warn, step, check)
			}
		})
	}
}
