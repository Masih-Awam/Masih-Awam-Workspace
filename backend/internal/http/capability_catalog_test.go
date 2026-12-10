package httpapi

import (
	"encoding/json"
	"math"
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

func TestCanonicalJSONAppendixBAndSignedReceipt(t *testing.T) {
	// RFC 8785 Appendix B number formatting vectors (ECMAScript Number.toString()).
	numCase := map[string]any{
		"a": 333333333.33333329,
		"b": 1e30,
		"c": 4.50,
		"d": 2e-3,
		"e": 1e-7,
		"f": math.Copysign(0, -1),
	}
	numCanonical, err := CanonicalJSON(numCase)
	if err != nil {
		t.Fatalf("CanonicalJSON numbers failed: %v", err)
	}
	wantNums := `{"a":333333333.3333333,"b":1e+30,"c":4.5,"d":0.002,"e":1e-7,"f":0}`
	if string(numCanonical) != wantNums {
		t.Fatalf("Appendix B mismatch:\ngot:  %s\nwant: %s", string(numCanonical), wantNums)
	}

	// Full schema-valid v2 VerificationReceipt aligned with Nexus VerificationReceiptSchema.
	receipt := VerificationReceipt{
		SchemaVersion:       2,
		AccountID:           "acc-1",
		ProjectID:           "proj-1",
		ContractRevision:    1,
		ContractDigest:      strings.Repeat("a", 64),
		BaseRevision:        "rev-10",
		AppliedRevision:     "rev-11",
		CandidateDigest:     strings.Repeat("b", 64),
		GenerationRunID:     "gen-1",
		RunID:               "run-1",
		IssuedAt:            "2026-12-09T07:00:00.000Z",
		Status:              "passed",
		Applied:             true,
		RequirementResults:  map[string]string{"req-1": "passed"},
		CompilerDiagnostics: []string{},
		CompilerWarnings:    0,
		TestsPassed:         true,
		CoveragePercent:     100,
		ExactCoverage: &ExactCoverageEvidence{
			TargetsCovered:  3,
			TargetsTotal:    3,
			NodesCovered:    12,
			NodesTotal:      12,
			BranchesCovered: 4,
			BranchesTotal:   4,
			Status:          "pass",
		},
		MeaningfulAssertions: 6,
		BrowserVerified:      true,
		BrowserErrors:        []string{},
		Viewports:            []string{"1280x800", "320x640"},
		ToolchainAvailable:   true,
	}

	secret := []byte("test-signing-secret")
	signed, err := SignVerificationReceipt(receipt, secret)
	if err != nil {
		t.Fatalf("SignVerificationReceipt failed: %v", err)
	}
	if len(signed.Signature) != 64 {
		t.Fatalf("expected 64-char hex signature, got %q", signed.Signature)
	}
	ok, err := VerifyVerificationReceipt(signed, secret)
	if err != nil || !ok {
		t.Fatalf("VerifyVerificationReceipt failed: ok=%v err=%v", ok, err)
	}

	// Invalid UTF-8 must be rejected.
	if _, err := CanonicalJSON(map[string]any{"bad": string([]byte{0xff, 0xfe})}); err == nil {
		t.Fatalf("expected invalid UTF-8 to fail")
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
