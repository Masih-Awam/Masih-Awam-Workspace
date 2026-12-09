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

func TestCanonicalJSONAndVerificationEvidence(t *testing.T) {
	// Golden vector matching RFC 8785 key ordering and number formatting.
	ev := VerificationEvidence{
		SchemaVersion:   2,
		ProjectID:       "proj-1",
		BaseRevision:    "rev-10",
		AppliedRevision: "rev-11",
		CandidateDigest: "sha256:abc",
		Passed:          true,
		CoveragePercent: 100,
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
		CompilerWarnings:     0,
		IssuedAt:             1700000000,
	}
	canonical, err := CanonicalJSON(ev)
	if err != nil {
		t.Fatalf("CanonicalJSON failed: %v", err)
	}
	expected := `{"applied_revision":"rev-11","base_revision":"rev-10","candidate_digest":"sha256:abc","compiler_warnings":0,"coverage_percent":100,"exact_coverage":{"branches_covered":4,"branches_total":4,"nodes_covered":12,"nodes_total":12,"status":"pass","targets_covered":3,"targets_total":3},"issued_at":1700000000,"meaningful_assertions":6,"passed":true,"project_id":"proj-1","schema_version":2}`
	if string(canonical) != expected {
		t.Fatalf("JCS mismatch:\ngot:  %s\nwant: %s", string(canonical), expected)
	}

	secret := []byte("test-signing-secret")
	sig, err := SignVerificationEvidence(ev, secret)
	if err != nil {
		t.Fatalf("SignVerificationEvidence failed: %v", err)
	}
	ok, err := VerifyVerificationEvidence(ev, sig, secret)
	if err != nil || !ok {
		t.Fatalf("VerifyVerificationEvidence failed: ok=%v err=%v", ok, err)
	}

	// Invalid UTF-8 must be rejected.
	if _, err := CanonicalJSON(map[string]any{"bad": string([]byte{0xff, 0xfe})}); err == nil {
		t.Fatalf("expected invalid UTF-8 to fail")
	}
}
