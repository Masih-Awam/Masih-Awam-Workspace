package httpapi

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestBuildFrontendCapabilityCatalogV2(t *testing.T) {
	raw := `{
		"elements": [
			{
				"id": "ui-1",
				"kind": "uiComponent",
				"name": "Stock Table",
				"slug": "stock-table",
				"widget": "container",
				"props": [{"name": "rows"}, {"name": "title"}]
			},
			{
				"id": "act-1",
				"kind": "clientAction",
				"name": "CalculateVariance",
				"inputs": [{"name": "Expected", "dataType": "decimal"}],
				"outputs": [{"name": "Variance", "dataType": "decimal"}]
			},
			{
				"id": "blk-1",
				"kind": "block",
				"name": "CountRow",
				"events": [{"name": "OnRecorded", "mandatory": true, "params": [{"name": "Variance", "dataType": "decimal"}]}]
			},
			{
				"id": "svc-1",
				"kind": "externalService",
				"name": "StockApi",
				"protocol": "rest",
				"address": "https://api.example.com",
				"auth": {"mode": "bearer", "secrets": {"token": "super-secret-token"}},
				"operations": [{"id": "op-1", "name": "ListItems", "httpMethod": "GET", "route": "/items"}]
			}
		]
	}`
	cat := BuildFrontendCapabilityCatalog(raw, "proj-1")
	if cat.SchemaVersion != "2.0" {
		t.Fatalf("expected schemaVersion 2.0, got %q", cat.SchemaVersion)
	}
	if len(cat.Components) != 1 || cat.Components[0].Slug != "stock-table" || !cat.Components[0].SupportsChildren {
		t.Fatalf("unexpected components: %+v", cat.Components)
	}
	if len(cat.Actions) != 1 || cat.Actions[0].Name != "CalculateVariance" || len(cat.Actions[0].Outputs) != 1 {
		t.Fatalf("unexpected actions: %+v", cat.Actions)
	}
	if len(cat.Blocks) != 1 || len(cat.Blocks[0].Events) != 1 || len(cat.Blocks[0].Events[0].Params) != 1 {
		t.Fatalf("unexpected blocks: %+v", cat.Blocks)
	}
	if len(cat.SupportedStacks) != 1 || cat.SupportedStacks[0] != "react" {
		t.Fatalf("unexpected supportedStacks: %+v", cat.SupportedStacks)
	}
	if len(cat.Services) != 1 || len(cat.Services[0].Operations) != 1 {
		t.Fatalf("unexpected services: %+v", cat.Services)
	}
	encoded, err := json.Marshal(cat)
	if err != nil {
		t.Fatalf("marshal failed: %v", err)
	}
	if strings.Contains(string(encoded), "super-secret-token") {
		t.Fatalf("catalog leaked service secret")
	}
}

func TestCatalogSurvivesElementWithObjectProps(t *testing.T) {
	data := `{"elements":[
		{"kind":"screen","name":"Home","props":{"title":"x"}},
		{"kind":"uiComponent","name":"Card","widget":"container","props":{"tone":{}}},
		{"kind":"clientVariable","name":"Kpis"},
		{"kind":"clientAction","name":"RecalcKpis"}
	]}`
	cat := BuildFrontendCapabilityCatalog(data, "p")
	if len(cat.ExistingVariables) != 1 || cat.ExistingVariables[0] != "Kpis" {
		t.Fatalf("existing variables lost: %v", cat.ExistingVariables)
	}
	if len(cat.Actions) != 1 {
		t.Fatalf("actions lost: %v", cat.Actions)
	}
	if len(cat.Components) != 1 || len(cat.Components[0].Props) != 1 || cat.Components[0].Props[0] != "tone" {
		t.Fatalf("object props not read: %+v", cat.Components)
	}
}
