package studio

import "testing"

func TestValidateTrueChangeParityRules(t *testing.T) {
	doc := map[string]any{
		"elements": []any{
			map[string]any{
				"id":   "ent-1",
				"kind": "entity",
				"name": "Collection",
				"attributes": []any{
					map[string]any{"id": "a1", "name": "count", "dataType": "integer", "defaultValue": "abc"},
					map[string]any{"id": "a2", "name": "featured", "dataType": "boolean", "defaultValue": "true"},
				},
			},
			map[string]any{
				"id":   "act-param",
				"kind": "clientAction",
				"name": "FilterCollections",
				"inputs": []any{
					map[string]any{"id": "p1", "name": "category", "dataType": "text"},
				},
			},
			map[string]any{
				"id":   "sc-1",
				"kind": "screen",
				"name": "Home",
				"widgets": []any{
					map[string]any{
						"id":    "w1",
						"type":  "input",
						"name":  "EmailInput",
						"props": map[string]any{"placeholder": "studio@koesia.it"},
					},
					map[string]any{
						"id":    "w2",
						"type":  "image",
						"name":  "HeroImg",
						"props": map[string]any{"alt": "Atelier Koèsia"},
					},
					map[string]any{
						"id":    "w3",
						"type":  "button",
						"name":  "FilterBtn",
						"props": map[string]any{"label": `"Sedute"`, "onClick": "act-param"},
					},
					map[string]any{
						"id":    "w4",
						"type":  "link",
						"name":  "NavCollezioni",
						"props": map[string]any{"label": `"COLLEZIONI"`, "href": "#collezioni"},
					},
				},
			},
		},
	}

	var diags []Diagnostic
	validateTrueChangeParity(sliceOfMaps(doc["elements"]), &diags)

	codes := map[string]int{}
	for _, d := range diags {
		codes[d.Code]++
	}
	if codes["invalid_default_value"] != 2 {
		t.Fatalf("expected 2 invalid_default_value, got %+v", diags)
	}
	if codes["invalid_parameter_type"] != 1 {
		t.Fatalf("expected 1 invalid_parameter_type, got %+v", diags)
	}
	if codes["invalid_widget_expression"] != 2 {
		t.Fatalf("expected 2 invalid_widget_expression, got %+v", diags)
	}
	if codes["onclick_parameterized_action"] != 1 {
		t.Fatalf("expected 1 onclick_parameterized_action, got %+v", diags)
	}
	if codes["anchor_missing_dom_id"] != 1 {
		t.Fatalf("expected 1 anchor_missing_dom_id, got %+v", diags)
	}
	if codes["screen_missing_parameters"] != 1 {
		t.Fatalf("expected 1 screen_missing_parameters, got %+v", diags)
	}
	if codes["screen_missing_owned_actions"] != 1 {
		t.Fatalf("expected 1 screen_missing_owned_actions, got %+v", diags)
	}
	if codes["widget_calls_shared_action_directly"] != 1 {
		t.Fatalf("expected 1 widget_calls_shared_action_directly, got %+v", diags)
	}
}

func TestValidateOutSystemsScopingRules(t *testing.T) {
	doc := map[string]any{
		"elements": []any{
			map[string]any{"id": "cv-bad", "kind": "clientVariable", "name": "CatalogModalOpen", "dataType": "boolean"},
			map[string]any{"id": "cv-ok", "kind": "clientVariable", "name": "PreferredLanguage", "dataType": "text"},
			map[string]any{
				"id":   "ca-shared-stateful",
				"kind": "clientAction",
				"name": "MutateGlobal",
				"nodes": []any{
					map[string]any{
						"id":   "n1",
						"type": "assign",
						"assignments": []any{
							map[string]any{"variableId": "cv-ok", "value": `"en"`},
						},
					},
				},
			},
			map[string]any{
				"id":      "ca-owned-ok",
				"kind":    "clientAction",
				"name":    "OnSelectCollection",
				"ownerId": "sc-good",
				"nodes": []any{
					map[string]any{
						"id":   "n2",
						"type": "assign",
						"assignments": []any{
							map[string]any{"variableId": "loc-1", "value": `"k-up"`},
						},
					},
				},
			},
			map[string]any{
				"id":      "ca-owned-no-params",
				"kind":    "clientAction",
				"name":    "OnNoParamOwned",
				"ownerId": "sc-no-params",
			},
			map[string]any{
				"id":   "sc-good",
				"kind": "screen",
				"name": "GoodScreen",
				"locals": []any{
					map[string]any{"id": "loc-1", "name": "SelectedSlug", "dataType": "structure", "refStructureId": "st-1"},
				},
				"widgets": []any{
					map[string]any{
						"id":    "wg-1",
						"type":  "button",
						"name":  "SelectBtn",
						"props": map[string]any{"label": `"Select"`, "onClick": "ca-owned-ok"},
					},
				},
			},
			map[string]any{
				"id":   "sc-no-params",
				"kind": "screen",
				"name": "NoParamsScreen",
				"widgets": []any{
					map[string]any{
						"id":    "wnp-1",
						"type":  "button",
						"name":  "ClickBtn",
						"props": map[string]any{"label": `"Click"`, "onClick": "ca-owned-no-params"},
					},
				},
			},
			map[string]any{
				"id":   "blk-bad",
				"kind": "block",
				"name": "BadBlock",
				"widgets": []any{
					map[string]any{
						"id":    "wb-1",
						"type":  "button",
						"name":  "DirectSharedBtn",
						"props": map[string]any{"label": `"Run"`, "onClick": "ca-shared-stateful"},
					},
				},
			},
		},
	}

	var diags []Diagnostic
	validateTrueChangeParity(sliceOfMaps(doc["elements"]), &diags)

	codes := map[string]int{}
	for _, d := range diags {
		codes[d.Code]++
	}
	if codes["transient_state_in_client_variable"] != 1 {
		t.Fatalf("expected 1 transient_state_in_client_variable, got %+v", diags)
	}
	if codes["screen_missing_parameters"] != 2 {
		t.Fatalf("expected 2 screen_missing_parameters (NoParamsScreen + BadBlock), got %+v", diags)
	}
	if codes["screen_missing_owned_actions"] != 1 {
		t.Fatalf("expected 1 screen_missing_owned_actions (BadBlock), got %+v", diags)
	}
	if codes["widget_calls_shared_action_directly"] != 1 {
		t.Fatalf("expected 1 widget_calls_shared_action_directly (BadBlock), got %+v", diags)
	}
	if codes["action_no_parameters"] != 1 {
		t.Fatalf("expected 1 action_no_parameters (MutateGlobal), got %+v", diags)
	}
}
