package studio

import "testing"

func TestValidateTestSuitesQualityGuards(t *testing.T) {
	doc := map[string]any{
		"elements": []any{
			map[string]any{
				"id":   "act-1",
				"kind": "clientAction",
				"name": "NextLevel",
				"nodes": []any{
					map[string]any{"id": "n1", "type": "start"},
					map[string]any{"id": "n2", "type": "if"},
					map[string]any{"id": "n3", "type": "if"},
				},
			},
			map[string]any{
				"id":       "ts-weak",
				"kind":     "testSuite",
				"name":     "WeakSuite",
				"layer":    "logic",
				"targetId": "act-1",
				"cases": []any{
					map[string]any{
						"id":   "c1",
						"name": "OnlySucceeded",
						"assertions": []any{
							map[string]any{"id": "a1", "kind": "succeeded", "operator": "eq", "expected": "true"},
						},
					},
				},
			},
			map[string]any{
				"id":   "sc-1",
				"kind": "screen",
				"name": "Home",
			},
			map[string]any{
				"id":       "ts-ui-empty",
				"kind":     "testSuite",
				"name":     "HomeSuite",
				"layer":    "interface",
				"targetId": "sc-1",
				"cases": []any{
					map[string]any{
						"id":         "c1",
						"name":       "EmptyUI",
						"steps":      []any{},
						"assertions": []any{},
					},
				},
			},
		},
	}

	var diags []Diagnostic
	validateTestSuites(sliceOfMaps(doc["elements"]), &diags)

	codes := map[string]int{}
	for _, d := range diags {
		codes[d.Code]++
	}
	if codes["test_no_meaningful_assertion"] != 2 {
		t.Fatalf("expected 2 test_no_meaningful_assertion diagnostics, got %+v", diags)
	}
	if codes["test_insufficient_branch_cases"] != 1 {
		t.Fatalf("expected 1 test_insufficient_branch_cases diagnostic, got %+v", diags)
	}

	// Now verify a proper AAA suite produces 0 diagnostics.
	goodDoc := map[string]any{
		"elements": []any{
			map[string]any{
				"id":   "act-1",
				"kind": "clientAction",
				"name": "NextLevel",
				"nodes": []any{
					map[string]any{"id": "n1", "type": "start"},
					map[string]any{"id": "n2", "type": "if"},
				},
			},
			map[string]any{
				"id":       "ts-good",
				"kind":     "testSuite",
				"name":     "GoodSuite",
				"layer":    "logic",
				"targetId": "act-1",
				"cases": []any{
					map[string]any{
						"id":           "c1",
						"name":         "Level1To2",
						"initialState": map[string]any{"StudioState.currentLevel": 1},
						"assertions": []any{
							map[string]any{"id": "a1", "kind": "variableField", "target": "StudioState.currentLevel", "operator": "eq", "expected": "2"},
						},
					},
					map[string]any{
						"id":           "c2",
						"name":         "Level6Boundary",
						"initialState": map[string]any{"StudioState.currentLevel": 6},
						"assertions": []any{
							map[string]any{"id": "a2", "kind": "variableField", "target": "StudioState.currentLevel", "operator": "eq", "expected": "6"},
						},
					},
				},
			},
		},
	}
	var goodDiags []Diagnostic
	validateTestSuites(sliceOfMaps(goodDoc["elements"]), &goodDiags)
	if len(goodDiags) != 0 {
		t.Fatalf("expected 0 diagnostics for valid AAA suite, got %+v", goodDiags)
	}
}

func TestResolveFlowAssignmentsTargetAndFailFast(t *testing.T) {
	doc := map[string]any{
		"elements": []any{
			map[string]any{"id": "var-ks", "kind": "clientVariable", "name": "KoesiaState"},
		},
	}
	in := UpsertFlowInput{
		Kind: "clientAction",
		Name: "ToggleLang",
		Nodes: []FlowNodeInput{
			{ID: "n1", Type: "start", Name: "Start"},
			{
				ID:   "n2",
				Type: "assign",
				Name: "SetEN",
				Assignments: []map[string]any{
					{"target": "KoesiaState.language", "value": `"EN"`},
				},
			},
			{ID: "n3", Type: "end", Name: "End"},
		},
		Edges: []FlowEdgeInput{
			{From: "n1", To: "n2", Port: "out"},
			{From: "n2", To: "n3", Port: "out"},
		},
	}
	flow, err := UpsertFlow(doc, in)
	if err != nil {
		t.Fatalf("expected auto-resolve of target to succeed, got %v", err)
	}
	nodes := sliceOfMaps(flow["nodes"])
	assigns := sliceOfMaps(nodes[1]["assignments"])
	if strField(assigns[0], "variableId") != "var-ks" || strField(assigns[0], "field") != "language" {
		t.Fatalf("unexpected resolved assignment: %+v", assigns[0])
	}

	// Unknown target must fail fast.
	badIn := in
	badIn.Nodes = []FlowNodeInput{
		{ID: "n1", Type: "start", Name: "Start"},
		{
			ID:   "n2",
			Type: "assign",
			Name: "Bad",
			Assignments: []map[string]any{
				{"target": "MissingVar.x", "value": `"1"`},
			},
		},
	}
	if _, err := UpsertFlow(doc, badIn); err == nil {
		t.Fatal("expected error for unknown assign target")
	}
}
