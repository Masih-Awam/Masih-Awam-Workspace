package httpapi

import (
	"fmt"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

// branchNodeTypes are the flow nodes whose outgoing edges count as branches (same set as the Studio's coverage).
var branchNodeTypes = map[string]bool{"if": true, "switch": true, "checkRole": true, "forEach": true}

// measuredExactCoverage computes exact target, node and branch coverage of a frontend from what the generated
// tests actually ran in the sandbox, with the Studio's rules: a screen or client action is covered when a suite
// targets it on its layer and every case of that suite passed; a node or branch edge of an action is covered when it
// ran during a case of a suite targeting that action. Totals come from the project, never from the test run.
func measuredExactCoverage(proj codegen.IRProject, res toolchain.VerifyResult) (*ExactCoverageEvidence, int) {
	type tally struct{ total, failed int }
	bySuite := map[string]*tally{}
	for _, c := range res.Cases {
		if c.SuiteID == "" || c.CaseID == "" {
			continue
		}
		t := bySuite[c.SuiteID]
		if t == nil {
			t = &tally{}
			bySuite[c.SuiteID] = t
		}
		t.total++
		if c.Status != "passed" {
			t.failed++
		}
	}
	passingTargets := map[string]bool{}
	for _, suite := range proj.TestSuites {
		if t := bySuite[suite.ID]; t != nil && t.total > 0 && t.failed == 0 {
			passingTargets[suite.Layer+":"+suite.TargetID] = true
		}
	}

	ev := &ExactCoverageEvidence{}
	for _, sc := range proj.Screens {
		ev.TargetsTotal++
		if passingTargets["interface:"+sc.ID] {
			ev.TargetsCovered++
		}
	}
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
	for _, flow := range proj.ClientActions {
		ev.TargetsTotal++
		if passingTargets["logic:"+flow.ID] {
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
	ev.Status = "fail"
	if ev.TargetsTotal > 0 && ev.TargetsCovered == ev.TargetsTotal && ev.NodesCovered == ev.NodesTotal && ev.BranchesCovered == ev.BranchesTotal {
		ev.Status = "pass"
	}
	assertions := 0
	if ran != nil {
		assertions = ran.Assertions
	}
	return ev, assertions
}

// screenRoutes are the routes the headless-browser check opens.
func screenRoutes(proj codegen.IRProject) []string {
	routes := make([]string, 0, len(proj.Screens))
	for _, sc := range proj.Screens {
		if sc.Route != "" {
			routes = append(routes, sc.Route)
		}
	}
	return routes
}

func buildCoverageVerifyStep(proj codegen.IRProject, res toolchain.VerifyResult) (toolchain.VerifyStep, float64, string) {
	ev, _ := measuredExactCoverage(proj, res)
	covPct := 100.0
	if ev.TargetsTotal > 0 {
		covPct = float64(ev.TargetsCovered) * 100.0 / float64(ev.TargetsTotal)
	}
	if covPct <= 90.0 {
		msg := fmt.Sprintf("WARNING: Measured test coverage is %.1f%% (must be >90%%; targets %d/%d, nodes %d/%d, branches %d/%d). Add unit tests via tests_upsert_suite covering screens & actions.",
			covPct, ev.TargetsCovered, ev.TargetsTotal, ev.NodesCovered, ev.NodesTotal, ev.BranchesCovered, ev.BranchesTotal)
		return toolchain.VerifyStep{
			Name:    "Unit Test Coverage (>90%)",
			OK:      true,
			Warning: true,
			Output:  msg,
		}, covPct, msg
	}
	return toolchain.VerifyStep{
		Name:    "Unit Test Coverage (>90%)",
		OK:      true,
		Warning: false,
		Output: fmt.Sprintf("Coverage %.1f%% (targets %d/%d, nodes %d/%d, branches %d/%d) — meets >90%% requirement.",
			covPct, ev.TargetsCovered, ev.TargetsTotal, ev.NodesCovered, ev.NodesTotal, ev.BranchesCovered, ev.BranchesTotal),
	}, covPct, ""
}
