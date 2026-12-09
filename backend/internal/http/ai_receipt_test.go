package httpapi_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/nexus"
)

func TestAIChatSignsAuthoritativeVerificationReceipt(t *testing.T) {
	const receiptSecret = "shared-receipt-signing-secret-0123456789"
	f := newFakeNexus(t)
	client := nexus.New(nexus.Config{
		PublicURL:    f.srv.URL,
		ClientID:     "workspace",
		ClientSecret: nexusSecret,
		RedirectURI:  issuer + "/api/ai/callback",
	})
	e := newEnv(t, httpapi.Options{
		Nexus:                     client,
		NexusSecret:               nexusSecret,
		VerificationReceiptSecret: receiptSecret,
	})
	e.signedIn()
	if r := connect(t, e, f, "/projects/proj-receipt"); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("connect failed: %d", r.StatusCode)
	}

	proj := domain.Project{
		ID:      "proj-receipt",
		Name:    "StockOpname",
		Kind:    "frontend",
		StackID: "react",
		Data:    `{"elements":[{"id":"sc-1","kind":"screen","name":"Home","route":"/","widgets":[]}]}`,
	}
	if err := e.repo.CreateProject(context.Background(), &proj); err != nil {
		t.Fatalf("save project: %v", err)
	}

	reqBody := map[string]any{
		"content":    "Verify my app",
		"mode":       "chat",
		"project_id": "proj-receipt",
		"verification_evidence": map[string]any{
			"contract_revision":     1,
			"contract_digest":       "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
			"base_revision":         "rev-0000000000000000",
			"candidate_digest":      "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
			"generation_run_id":     "gen-run-1",
			"verification_run_id":   "ver-run-1",
			"status":                "passed",
			"applied":               true,
			"requirement_results":   map[string]string{"req-1": "passed"},
			"compiler_diagnostics":  []string{},
			"compiler_warnings":     0,
			"tests_passed":          true,
			"coverage_percent":      100,
			"exact_coverage":        map[string]any{"targets_covered": 1, "targets_total": 1, "nodes_covered": 2, "nodes_total": 2, "branches_covered": 1, "branches_total": 1, "status": "pass"},
			"meaningful_assertions": 2,
			"browser_verified":      true,
			"browser_errors":        []string{},
			"viewports":             []string{"1440x900", "390x844"},
			"toolchain_available":   true,
		},
	}
	raw, _ := json.Marshal(reqBody)
	resp := e.apiCall(http.MethodPost, "/api/ai/messages", string(raw), nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("chat status: %d %s", resp.StatusCode, readBody(resp))
	}

	f.mu.Lock()
	chatPayload := f.lastChat
	f.mu.Unlock()
	if chatPayload == nil {
		t.Fatalf("expected fakeNexus to receive chat payload")
	}

	snapMap, ok := chatPayload["snapshot"].(map[string]any)
	if !ok {
		t.Fatalf("expected snapshot in chat payload")
	}
	receiptRaw, err := json.Marshal(chatPayload["verification_receipt"])
	if err != nil {
		t.Fatalf("marshal receipt: %v", err)
	}
	var receipt httpapi.VerificationReceipt
	if err := json.Unmarshal(receiptRaw, &receipt); err != nil {
		t.Fatalf("unmarshal receipt: %v", err)
	}

	if receipt.SchemaVersion != 2 {
		t.Fatalf("expected schema_version 2, got %d", receipt.SchemaVersion)
	}
	if receipt.ProjectID != "proj-receipt" {
		t.Fatalf("expected project_id proj-receipt, got %q", receipt.ProjectID)
	}
	if receipt.AccountID != "nexus-sub" {
		t.Fatalf("expected account_id from linked user nexus-sub, got %q", receipt.AccountID)
	}
	if receipt.AppliedRevision != snapMap["revision"] {
		t.Fatalf("expected applied_revision %v to match server snapshot revision %v", receipt.AppliedRevision, snapMap["revision"])
	}
	if receipt.Signature == "" {
		t.Fatalf("expected non-empty HMAC signature")
	}
	okSig, err := httpapi.VerifyVerificationReceipt(receipt, []byte(receiptSecret))
	if err != nil || !okSig {
		t.Fatalf("expected valid HMAC signature, ok=%v err=%v", okSig, err)
	}
}
