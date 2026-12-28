package publish

import (
	"fmt"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/ir"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

// branchNodeTypes are the flow nodes whose outgoing edges count as branches (matching Studio coverage).
var branchNodeTypes = map[string]bool{"if": true, "switch": true, "checkRole": true, "forEach": true}

// MeasuredExactCoverage computes exact target, node, and branch coverage across frontend, backend,
// and full-stack layers from actual sandbox test execution results.
func MeasuredExactCoverage(proj ir.IRProject, res toolchain.VerifyResult) (*ExactCoverageEvidence, int) {
	type tally struct {
		passed int
		failed int
		byCase map[string]string
	}
	bySuite := map[string]*tally{}
	for _, c := range res.Cases {
		if c.SuiteID == "" || c.CaseID == "" {
			continue
		}
		t := bySuite[c.SuiteID]
		if t == nil {
			t = &tally{byCase: map[string]string{}}
			bySuite[c.SuiteID] = t
		}
		t.byCase[c.CaseID] = c.Status
		if c.Status == "passed" {
			t.passed++
		} else {
			t.failed++
		}
	}

	passingTargets := map[string]bool{}
	for _, suite := range proj.TestSuites {
		t := bySuite[suite.ID]
		if t == nil || t.passed == 0 || t.failed > 0 {
			continue
		}
		allDeclaredPassed := true
		for _, dc := range suite.Cases {
			if dc.ID == "" {
				continue
			}
			if t.byCase[dc.ID] != "passed" {
				allDeclaredPassed = false
				break
			}
		}
		if !allDeclaredPassed {
			continue
		}
		key := suite.Layer + ":" + suite.TargetID
		if suite.OperationID != "" {
			key += ":" + suite.OperationID
		}
		passingTargets[key] = true
	}

	ev := &ExactCoverageEvidence{}
	ran := res.Coverage
	contains := func(m map[string][]string, actionID, key string) bool {
		if ran == nil {
			return false
		}
		for _, k := range m[actionID] {
			if k == key {
				return true
			}
		}
		return false
	}

	countFlow := func(layer string, flow ir.IRFlow) {
		ev.TargetsTotal++
		if passingTargets[layer+":"+flow.ID] {
			ev.TargetsCovered++
		}
		branchNodes := map[string]bool{}
		for _, n := range flow.Nodes {
			ev.NodesTotal++
			if ran != nil && contains(ran.Nodes, flow.ID, n.ID) {
				ev.NodesCovered++
			}
			if branchNodeTypes[n.Type] {
				branchNodes[n.ID] = true
			}
		}
		for _, e := range flow.Edges {
			if !branchNodes[e.From] {
				continue
			}
			ev.BranchesTotal++
			if ran != nil && contains(ran.Edges, flow.ID, e.From+":"+e.Port) {
				ev.BranchesCovered++
			}
		}
	}

	if proj.Kind != "backend" {
		for _, sc := range proj.Screens {
			ev.TargetsTotal++
			if passingTargets["interface:"+sc.ID] {
				ev.TargetsCovered++
			}
		}
		for _, flow := range proj.ClientActions {
			countFlow("logic", flow)
		}
	}

	if proj.Kind != "frontend" {
		for _, h := range proj.Handlers {
			if len(h.Ops) == 0 {
				ev.TargetsTotal++
				if passingTargets["handlers:"+h.ID] {
					ev.TargetsCovered++
				}
				continue
			}
			for _, op := range h.Ops {
				ev.TargetsTotal++
				if passingTargets["handlers:"+h.ID+":"+op.ID] {
					ev.TargetsCovered++
				}
			}
		}
		for _, tm := range proj.Timers {
			ev.TargetsTotal++
			if passingTargets["handlers:"+tm.ID] {
				ev.TargetsCovered++
			}
		}
		for _, flow := range proj.ServerActions {
			countFlow("logic", flow)
		}
		for _, flow := range proj.Workflows {
			countFlow("logic", flow)
		}
		for _, flow := range proj.RepositoryActions {
			countFlow("repository", flow)
		}
	}

	switch {
	case ev.TargetsTotal == 0:
		ev.Status = "not_applicable"
	case ev.TargetsCovered == ev.TargetsTotal && ev.NodesCovered == ev.NodesTotal && ev.BranchesCovered == ev.BranchesTotal:
		ev.Status = "pass"
	default:
		ev.Status = "fail"
	}

	assertions := 0
	if ran != nil {
		assertions = ran.Assertions
	}
	return ev, assertions
}

// EvaluateCoverage computes coverage evidence, percentage, verify step, and authoritative CheckResult.
// Models with 0 executable targets return CheckNotApplicable; models with targets require passing critical
// tests and >=1 meaningful assertion per declared/executed case. Numerical coverage is diagnostic only.
func EvaluateCoverage(proj ir.IRProject, res toolchain.VerifyResult) (*ExactCoverageEvidence, float64, string, toolchain.VerifyStep, CheckResult) {
	ev, assertions := MeasuredExactCoverage(proj, res)
	if ev.TargetsTotal == 0 {
		msg := "No executable targets in model; coverage gate not applicable."
		return ev, 0, "", toolchain.VerifyStep{
			Name:   "Critical Unit Tests & Meaningful Assertions",
			OK:     true,
			Output: msg,
		}, CheckResult{
			ID:       "coverage",
			Name:     "coverage",
			Status:   CheckNotApplicable,
			Required: false,
			Detail:   msg,
		}
	}

	targetPct := float64(ev.TargetsCovered) * 100.0 / float64(ev.TargetsTotal)
	nodePct := 100.0
	if ev.NodesTotal > 0 {
		nodePct = float64(ev.NodesCovered) * 100.0 / float64(ev.NodesTotal)
	}
	branchPct := 100.0
	if ev.BranchesTotal > 0 {
		branchPct = float64(ev.BranchesCovered) * 100.0 / float64(ev.BranchesTotal)
	}

	covPct := targetPct
	if nodePct < covPct {
		covPct = nodePct
	}
	if ev.BranchesTotal > 0 && branchPct < covPct {
		covPct = branchPct
	}

	totalCases := 0
	for _, suite := range proj.TestSuites {
		totalCases += len(suite.Cases)
	}
	passedCases, failedCases := 0, 0
	for _, c := range res.Cases {
		switch c.Status {
		case "passed":
			passedCases++
		case "failed":
			failedCases++
		}
	}
	weakAssertions := false
	if totalCases > 0 {
		if res.Coverage == nil || len(res.Coverage.CaseAssertions) == 0 {
			weakAssertions = true
		} else {
			for _, suite := range proj.TestSuites {
				for _, dc := range suite.Cases {
					if dc.ID == "" {
						continue
					}
					if res.Coverage.CaseAssertions[dc.ID] < 1 {
						weakAssertions = true
						break
					}
				}
				if weakAssertions {
					break
				}
			}
		}
	}

	if totalCases == 0 || failedCases > 0 || passedCases == 0 || weakAssertions {
		reason := fmt.Sprintf("critical unit tests with meaningful assertions are required (passed %d, failed %d, targets %d/%d, nodes %d/%d, branches %d/%d, meaningful assertions %d/%d cases)",
			passedCases, failedCases, ev.TargetsCovered, ev.TargetsTotal, ev.NodesCovered, ev.NodesTotal, ev.BranchesCovered, ev.BranchesTotal, assertions, totalCases)
		if weakAssertions && totalCases > 0 && failedCases == 0 && passedCases > 0 {
			reason = fmt.Sprintf("assertion-free or succeeded-only tests detected: meaningful assertions %d < %d test cases (targets %d/%d, nodes %d/%d, branches %d/%d)",
				assertions, totalCases, ev.TargetsCovered, ev.TargetsTotal, ev.NodesCovered, ev.NodesTotal, ev.BranchesCovered, ev.BranchesTotal)
		}
		msg := fmt.Sprintf("Diagnostic coverage is %.1f%% — %s. Add AAA unit tests with meaningful assertions via tests_upsert_suite.",
			covPct, reason)
		return ev, covPct, msg, toolchain.VerifyStep{
			Name:    "Critical Unit Tests & Meaningful Assertions",
			OK:      false,
			Warning: true,
			Output:  msg,
		}, CheckResult{
			ID:       "coverage",
			Name:     "coverage",
			Status:   CheckFailed,
			Required: true,
			Detail:   msg,
		}
	}

	okMsg := fmt.Sprintf("Critical unit tests passed with meaningful assertions (%d/%d cases; optional diagnostic coverage %.1f%%).",
		assertions, totalCases, covPct)
	return ev, covPct, "", toolchain.VerifyStep{
		Name:    "Critical Unit Tests & Meaningful Assertions",
		OK:      true,
		Warning: false,
		Output:  okMsg,
	}, CheckResult{
		ID:       "coverage",
		Name:     "coverage",
		Status:   CheckPassed,
		Required: true,
		Detail:   okMsg,
	}
}
