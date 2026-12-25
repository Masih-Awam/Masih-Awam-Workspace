package httpapi

import (
	"strings"
	"testing"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/ir"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

func sampleCoverageProject() codegen.IRProject {
	return codegen.IRProject{
		Screens: []ir.IRScreen{
			{ID: "sc-home", Name: "Home", Route: "/"},
		},
		ClientActions: []ir.IRFlow{
			{
				ID:   "act-save",
				Name: "SaveStock",
				Nodes: []ir.IRNode{
					{ID: "n-start", Type: "start"},
					{ID: "n-if", Type: "if"},
					{ID: "n-ok", Type: "assign"},
					{ID: "n-err", Type: "feedback"},
				},
				Edges: []ir.IREdge{
					{From: "n-start", To: "n-if", Port: "out"},
					{From: "n-if", To: "n-ok", Port: "true"},
					{From: "n-if", To: "n-err", Port: "false"},
				},
			},
		},
		TestSuites: []ir.IRTestSuite{
			{ID: "suite-home", Layer: "interface", TargetID: "sc-home"},
			{ID: "suite-save", Layer: "logic", TargetID: "act-save"},
		},
	}
}

func TestMeasuredExactCoveragePassAndFail(t *testing.T) {
	proj := sampleCoverageProject()

	passRes := toolchain.VerifyResult{
		Cases: []toolchain.TestCaseOutcome{
			{SuiteID: "suite-home", CaseID: "c1", Status: "passed"},
			{SuiteID: "suite-save", CaseID: "c2", Status: "passed"},
			{SuiteID: "suite-save", CaseID: "c3", Status: "passed"},
		},
		Coverage: &toolchain.FlowCoverageRun{
			Nodes:      map[string][]string{"act-save": {"n-start", "n-if", "n-ok", "n-err"}},
			Edges:      map[string][]string{"act-save": {"n-if:true", "n-if:false"}},
			Assertions: 4,
		},
	}
	ev, assertions := measuredExactCoverage(proj, passRes)
	if ev.Status != "pass" || assertions != 4 {
		t.Fatalf("expected pass with 4 assertions, got %+v assertions=%d", ev, assertions)
	}
	if ev.TargetsCovered != 2 || ev.TargetsTotal != 2 || ev.NodesCovered != 4 || ev.NodesTotal != 4 || ev.BranchesCovered != 2 || ev.BranchesTotal != 2 {
		t.Fatalf("unexpected pass counts: %+v", ev)
	}

	// Missing false branch -> fail
	missingBranch := passRes
	missingBranch.Coverage = &toolchain.FlowCoverageRun{
		Nodes:      map[string][]string{"act-save": {"n-start", "n-if", "n-ok", "n-err"}},
		Edges:      map[string][]string{"act-save": {"n-if:true"}},
		Assertions: 3,
	}
	evFail, _ := measuredExactCoverage(proj, missingBranch)
	if evFail.Status != "fail" || evFail.BranchesCovered != 1 || evFail.BranchesTotal != 2 {
		t.Fatalf("expected fail on missing branch, got %+v", evFail)
	}

	// Failing case in screen suite -> target not covered -> fail
	failingCase := passRes
	failingCase.Cases = []toolchain.TestCaseOutcome{
		{SuiteID: "suite-home", CaseID: "c1", Status: "failed"},
		{SuiteID: "suite-save", CaseID: "c2", Status: "passed"},
	}
	evCaseFail, _ := measuredExactCoverage(proj, failingCase)
	if evCaseFail.Status != "fail" || evCaseFail.TargetsCovered != 1 {
		t.Fatalf("expected fail on failing screen case, got %+v", evCaseFail)
	}

	// Nil coverage -> fail, 0 assertions
	evNil, nilAssertions := measuredExactCoverage(proj, toolchain.VerifyResult{Cases: passRes.Cases})
	if evNil.Status != "fail" || nilAssertions != 0 || evNil.NodesCovered != 0 || evNil.BranchesCovered != 0 {
		t.Fatalf("expected fail with 0 assertions on nil coverage, got %+v assertions=%d", evNil, nilAssertions)
	}
}

func TestBuildCoverageVerifyStep(t *testing.T) {
	proj := sampleCoverageProject()
	// 0% coverage -> OK: false, Warning: true (fail-closed)
	stepLow, pctLow, warnLow := buildCoverageVerifyStep(proj, toolchain.VerifyResult{})
	if stepLow.OK || !stepLow.Warning || pctLow != 0 || warnLow == "" {
		t.Fatalf("expected failing warning step at 0%% coverage, got step=%+v pct=%.1f warn=%q", stepLow, pctLow, warnLow)
	}
	// 100% coverage -> Warning: false
	passRes := toolchain.VerifyResult{
		Cases: []toolchain.TestCaseOutcome{
			{SuiteID: "suite-home", CaseID: "c1", Status: "passed"},
			{SuiteID: "suite-save", CaseID: "c2", Status: "passed"},
		},
		Coverage: &toolchain.FlowCoverageRun{
			Nodes:      map[string][]string{"act-save": {"n-start", "n-if", "n-ok", "n-err"}},
			Edges:      map[string][]string{"act-save": {"n-if:true", "n-if:false"}},
			Assertions: 4,
		},
	}
	projWithCases := proj
	projWithCases.TestSuites[0].Cases = []ir.IRTestCase{{ID: "c1", Name: "Home"}}
	projWithCases.TestSuites[1].Cases = []ir.IRTestCase{{ID: "c2", Name: "Save"}}
	passWithCases := passRes
	passWithCases.Coverage = &toolchain.FlowCoverageRun{
		Nodes:          passRes.Coverage.Nodes,
		Edges:          passRes.Coverage.Edges,
		Assertions:     4,
		CaseAssertions: map[string]int{"c1": 2, "c2": 2},
	}
	stepHigh, pctHigh, warnHigh := buildCoverageVerifyStep(projWithCases, passWithCases)
	if !stepHigh.OK || stepHigh.Warning || pctHigh != 100 || warnHigh != "" {
		t.Fatalf("expected clean step at 100%% coverage, got step=%+v pct=%.1f warn=%q", stepHigh, pctHigh, warnHigh)
	}

	// 100% targets but 50% branches (1/2) -> Warning: true, pct == 50.0 (never 100%!)
	partialBranchRes := toolchain.VerifyResult{
		Cases: passRes.Cases,
		Coverage: &toolchain.FlowCoverageRun{
			Nodes:      map[string][]string{"act-save": {"n-start", "n-if", "n-ok", "n-err"}},
			Edges:      map[string][]string{"act-save": {"n-if:true"}},
			Assertions: 2,
		},
	}
	stepBranch, pctBranch, warnBranch := buildCoverageVerifyStep(proj, partialBranchRes)
	if !stepBranch.Warning || pctBranch != 50.0 || warnBranch == "" {
		t.Fatalf("expected warning at 50%% branch coverage, got step=%+v pct=%.1f warn=%q", stepBranch, pctBranch, warnBranch)
	}

	// 100% targets/nodes/branches but 0 meaningful assertions (tautology succeeded=true only) -> Warning: true!
	tautologyRes := toolchain.VerifyResult{
		Cases: passRes.Cases,
		Coverage: &toolchain.FlowCoverageRun{
			Nodes:      map[string][]string{"act-save": {"n-start", "n-if", "n-ok", "n-err"}},
			Edges:      map[string][]string{"act-save": {"n-if:true", "n-if:false"}},
			Assertions: 0,
		},
	}
	stepTaut, _, warnTaut := buildCoverageVerifyStep(projWithCases, tautologyRes)
	if !stepTaut.Warning || !strings.Contains(warnTaut, "meaningful assertions") {
		t.Fatalf("expected warning on 0 meaningful assertions, got step=%+v warn=%q", stepTaut, warnTaut)
	}
}

func TestBuildServerVerifiedReceiptSanitizesDiagnostics(t *testing.T) {
	huge := strings.Repeat("x", 2500)
	receipt := BuildServerVerifiedReceipt(ServerReceiptInput{
		AccountID:           "acc-1",
		ProjectID:           "proj-1",
		AppliedRevision:     "rev-1",
		RunID:               "run-1",
		IssuedAt:            time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC).Format(time.RFC3339),
		Verified:            false,
		ToolchainAvailable:  true,
		CompilerDiagnostics: []string{"   ", huge},
		BrowserErrors:       []string{"", huge},
		RequirementIDs:      []string{"req-1"},
	})
	if len(receipt.CompilerDiagnostics) != 1 || len(receipt.CompilerDiagnostics[0]) > 1900 {
		t.Fatalf("expected 1 truncated compiler diagnostic, got len=%d", len(receipt.CompilerDiagnostics))
	}
	if len(receipt.BrowserErrors) != 1 || len(receipt.BrowserErrors[0]) > 1900 {
		t.Fatalf("expected 1 truncated browser error, got len=%d", len(receipt.BrowserErrors))
	}
}
