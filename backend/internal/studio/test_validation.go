package studio

import (
	"encoding/json"
	"fmt"
)

var branchFlowNodeTypes = map[string]bool{
	"if":        true,
	"switch":    true,
	"forEach":   true,
	"checkRole": true,
}

func isMeaningfulTestAssertion(a map[string]any) bool {
	kind := strField(a, "kind")
	if kind == "" {
		return false
	}
	if kind == "succeeded" {
		return strField(a, "expected") == "false"
	}
	return true
}

func hasExpectStep(steps []map[string]any) bool {
	for _, st := range steps {
		act := strField(st, "action")
		if act == "expectText" || act == "expectVisible" || act == "expectUrl" {
			return true
		}
	}
	return false
}

func countTargetBranches(target map[string]any) int {
	count := 0
	for _, n := range sliceOfMaps(target["nodes"]) {
		nt := strField(n, "type")
		if nt == "" {
			nt = strField(n, "kind")
		}
		if branchFlowNodeTypes[nt] {
			count++
		}
	}
	return count
}

func validateTestSuites(elements []map[string]any, diags *[]Diagnostic) {
	byID := make(map[string]map[string]any, len(elements))
	for _, el := range elements {
		if id := strField(el, "id"); id != "" {
			byID[id] = el
		}
	}

	for i, el := range elements {
		if strField(el, "kind") != "testSuite" {
			continue
		}
		ptr := fmt.Sprintf("/elements/%d", i)
		suiteName := strField(el, "name")
		layer := strField(el, "layer")
		targetID := strField(el, "targetId")
		target := byID[targetID]
		cases := sliceOfMaps(el["cases"])

		for ci, tc := range cases {
			caseName := strField(tc, "name")
			casePtr := fmt.Sprintf("%s/cases/%d", ptr, ci)
			asserts := sliceOfMaps(tc["assertions"])
			steps := sliceOfMaps(tc["steps"])

			hasMeaningful := false
			for _, a := range asserts {
				if isMeaningfulTestAssertion(a) {
					hasMeaningful = true
					break
				}
			}
			if layer == "interface" && hasExpectStep(steps) {
				hasMeaningful = true
			}

			if !hasMeaningful {
				hint := "Add at least one meaningful assertion (variableField, outputField, feedbackContains, errorContains, or succeeded=false) and Arrange inputs/initialState."
				if layer == "interface" {
					hint = "Add at least one Playwright expectation step (expectText, expectVisible, or expectUrl) or meaningful assertion."
				}
				*diags = append(*diags, Diagnostic{
					Severity: "warning",
					Pointer:  casePtr,
					Code:     "test_no_meaningful_assertion",
					Detail:   fmt.Sprintf("Test case %q in suite %q has no meaningful assertion (assertion-free or succeeded=true-only).", caseName, suiteName),
					Hint:     hint,
				})
			}
		}

		if target != nil {
			branches := countTargetBranches(target)
			if branches > 0 && len(cases) < branches+1 {
				*diags = append(*diags, Diagnostic{
					Severity: "warning",
					Pointer:  ptr + "/cases",
					Code:     "test_insufficient_branch_cases",
					Detail:   fmt.Sprintf("Suite %q targets %q (%d branch nodes) with only %d test case(s); at least %d cases are needed to cover all branches.", suiteName, strField(target, "name"), branches, len(cases), branches+1),
					Hint:     "Add AAA test cases with distinct inputs or initialState covering every branch and boundary condition.",
				})
			}

			hasInputs := len(sliceOfMaps(target["inputs"])) > 0 || len(sliceOfMaps(target["parameters"])) > 0
			if (branches > 0 || hasInputs) && len(cases) >= 2 {
				sigs := make(map[string]bool, len(cases))
				for _, tc := range cases {
					sigRaw, _ := json.Marshal(map[string]any{
						"inputs":       tc["inputs"],
						"initialState": tc["initialState"],
					})
					sigs[string(sigRaw)] = true
				}
				if len(sigs) <= 1 {
					*diags = append(*diags, Diagnostic{
						Severity: "warning",
						Pointer:  ptr + "/cases",
						Code:     "test_duplicate_or_missing_variation",
						Detail:   fmt.Sprintf("Suite %q has %d cases with identical inputs and initialState; varied scenarios are required for branch/edge coverage.", suiteName, len(cases)),
						Hint:     "Vary inputs or initialState across cases (happy path, branch paths, boundary/edge, negative cases).",
					})
				}
			}
		}
	}
}
