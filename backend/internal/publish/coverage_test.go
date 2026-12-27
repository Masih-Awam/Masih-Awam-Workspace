package publish

import (
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/ir"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

func TestEvaluateCoverageEmptyModelNotApplicable(t *testing.T) {
	proj := ir.IRProject{Kind: "backend", StackID: "nodejs"}
	ev, pct, warn, step, check := EvaluateCoverage(proj, toolchain.VerifyResult{})
	if ev.Status != "not_applicable" || ev.TargetsTotal != 0 || pct != 0 || warn != "" {
		t.Fatalf("unexpected empty model coverage: ev=%+v pct=%.1f warn=%q", ev, pct, warn)
	}
	if !step.OK || check.Status != CheckNotApplicable || check.Required {
		t.Fatalf("expected not_applicable non-required check, got step=%+v check=%+v", step, check)
	}
}

func TestEvaluateCoverageBackendAndFullstackTargets(t *testing.T) {
	backendProj := ir.IRProject{
		Kind: "backend",
		Handlers: []ir.IRHandler{
			{ID: "h-orders", Ops: []ir.IRHandlerOp{{ID: "op-create"}, {ID: "op-list"}}},
		},
		ServerActions: []ir.IRFlow{
			{
				ID: "sa-create",
				Nodes: []ir.IRNode{
					{ID: "n1", Type: "start"},
					{ID: "n2", Type: "if"},
					{ID: "n3", Type: "assign"},
					{ID: "n4", Type: "raiseException"},
				},
				Edges: []ir.IREdge{
					{From: "n1", To: "n2", Port: "out"},
					{From: "n2", To: "n3", Port: "true"},
					{From: "n2", To: "n4", Port: "false"},
				},
			},
		},
		TestSuites: []ir.IRTestSuite{
			{ID: "s-op1", Layer: "handlers", TargetID: "h-orders", OperationID: "op-create", Cases: []ir.IRTestCase{{ID: "c1"}}},
			{ID: "s-op2", Layer: "handlers", TargetID: "h-orders", OperationID: "op-list", Cases: []ir.IRTestCase{{ID: "c2"}}},
			{ID: "s-sa", Layer: "logic", TargetID: "sa-create", Cases: []ir.IRTestCase{{ID: "c3"}}},
		},
	}

	// Missing one branch edge -> must fail even though all 3 targets passed.
	partial := toolchain.VerifyResult{
		Cases: []toolchain.TestCaseOutcome{
			{SuiteID: "s-op1", CaseID: "c1", Status: "passed"},
			{SuiteID: "s-op2", CaseID: "c2", Status: "passed"},
			{SuiteID: "s-sa", CaseID: "c3", Status: "passed"},
		},
		Coverage: &toolchain.FlowCoverageRun{
			Nodes:      map[string][]string{"sa-create": {"n1", "n2", "n3", "n4"}},
			Edges:      map[string][]string{"sa-create": {"n2:true"}},
			Assertions: 3,
		},
	}
	ev, pct, warn, step, check := EvaluateCoverage(backendProj, partial)
	if ev.Status != "fail" || pct != 50.0 || warn == "" || step.OK || check.Status != CheckFailed {
		t.Fatalf("expected 50%% branch failure, got ev=%+v pct=%.1f step=%+v check=%+v", ev, pct, step, check)
	}

	// Complete branches & per-case assertions -> pass.
	full := partial
	full.Coverage = &toolchain.FlowCoverageRun{
		Nodes:          map[string][]string{"sa-create": {"n1", "n2", "n3", "n4"}},
		Edges:          map[string][]string{"sa-create": {"n2:true", "n2:false"}},
		Assertions:     3,
		CaseAssertions: map[string]int{"c1": 1, "c2": 1, "c3": 1},
	}
	ev, pct, warn, step, check = EvaluateCoverage(backendProj, full)
	if ev.Status != "pass" || pct != 100.0 || warn != "" || !step.OK || check.Status != CheckPassed {
		t.Fatalf("expected 100%% pass, got ev=%+v pct=%.1f warn=%q step=%+v check=%+v", ev, pct, warn, step, check)
	}

	// Aggregate-only Assertions without CaseAssertions must be rejected.
	aggOnly := full
	aggOnly.Coverage = &toolchain.FlowCoverageRun{
		Nodes:      full.Coverage.Nodes,
		Edges:      full.Coverage.Edges,
		Assertions: 3,
	}
	_, _, _, stepAgg, checkAgg := EvaluateCoverage(backendProj, aggOnly)
	if stepAgg.OK || checkAgg.Status != CheckFailed {
		t.Fatalf("expected aggregate-only assertions without CaseAssertions to fail, got step=%+v check=%+v", stepAgg, checkAgg)
	}

	// Sibling operation must NOT be credited when only op-create has a passing suite.
	untestedSiblingProj := backendProj
	untestedSiblingProj.TestSuites = []ir.IRTestSuite{
		{ID: "s-op1", Layer: "handlers", TargetID: "h-orders", OperationID: "op-create", Cases: []ir.IRTestCase{{ID: "c1"}}},
		{ID: "s-sa", Layer: "logic", TargetID: "sa-create", Cases: []ir.IRTestCase{{ID: "c3"}}},
	}
	evSib, pctSib, _, stepSib, checkSib := EvaluateCoverage(untestedSiblingProj, full)
	if evSib.TargetsCovered != 2 || evSib.TargetsTotal != 3 || pctSib >= 90 || !stepSib.OK || checkSib.Status != CheckPassed {
		t.Fatalf("sibling operation was falsely credited or blocked on diagnostic pct: ev=%+v pct=%.1f step=%+v", evSib, pctSib, stepSib)
	}

	// Weak per-case assertion (c2 has 0 assertions despite total >= 3) -> fail.
	weakPerCase := full
	weakPerCase.Coverage = &toolchain.FlowCoverageRun{
		Nodes:          full.Coverage.Nodes,
		Edges:          full.Coverage.Edges,
		Assertions:     4,
		CaseAssertions: map[string]int{"c1": 2, "c2": 0, "c3": 2},
	}
	_, _, _, stepWeak, checkWeak := EvaluateCoverage(backendProj, weakPerCase)
	if stepWeak.OK || checkWeak.Status != CheckFailed {
		t.Fatalf("expected weak per-case assertion failure, got step=%+v check=%+v", stepWeak, checkWeak)
	}
}

func TestEvaluateCoverageThresholdBoundary90Percent(t *testing.T) {
	// 10 screens, 9 suites with meaningful assertions = 90.0% -> MUST PASS under Section 7 (no mandatory coverage threshold).
	screens := make([]ir.IRScreen, 10)
	suites := make([]ir.IRTestSuite, 9)
	cases := make([]toolchain.TestCaseOutcome, 9)
	for i := 0; i < 10; i++ {
		id := string(rune('a' + i))
		screens[i] = ir.IRScreen{ID: "sc-" + id, Name: "S" + id}
		if i < 9 {
			suites[i] = ir.IRTestSuite{ID: "su-" + id, Layer: "interface", TargetID: "sc-" + id, Cases: []ir.IRTestCase{{ID: "c-" + id}}}
			cases[i] = toolchain.TestCaseOutcome{SuiteID: "su-" + id, CaseID: "c-" + id, Status: "passed"}
		}
	}
	proj := ir.IRProject{Kind: "frontend", Screens: screens, TestSuites: suites}
	res := toolchain.VerifyResult{
		Cases:    cases,
		Coverage: &toolchain.FlowCoverageRun{Assertions: 9, CaseAssertions: map[string]int{"c-a": 1, "c-b": 1, "c-c": 1, "c-d": 1, "c-e": 1, "c-f": 1, "c-g": 1, "c-h": 1, "c-i": 1}},
	}
	_, pct, _, step, check := EvaluateCoverage(proj, res)
	if pct != 90.0 || !step.OK || check.Status != CheckPassed {
		t.Fatalf("expected 90.0%% with meaningful assertions to pass under Section 7, got pct=%.1f step=%+v check=%+v", pct, step, check)
	}

	// Zero-test suite on executable targets must still FAIL.
	zeroProj := ir.IRProject{Kind: "frontend", Screens: screens[:1]}
	_, _, _, stepZero, checkZero := EvaluateCoverage(zeroProj, toolchain.VerifyResult{})
	if stepZero.OK || checkZero.Status != CheckFailed {
		t.Fatalf("expected zero-test suite on executable target to fail, got step=%+v check=%+v", stepZero, checkZero)
	}

	// Failed executed case must FAIL even with CaseAssertions present.
	resFail := toolchain.VerifyResult{
		Cases:    append(append([]toolchain.TestCaseOutcome(nil), cases[:8]...), toolchain.TestCaseOutcome{SuiteID: "su-i", CaseID: "c-i", Status: "failed"}),
		Coverage: res.Coverage,
	}
	_, _, _, stepFail, checkFail := EvaluateCoverage(proj, resFail)
	if stepFail.OK || checkFail.Status != CheckFailed {
		t.Fatalf("expected failed executed case to fail EvaluateCoverage, got step=%+v check=%+v", stepFail, checkFail)
	}
}
