package httpapi_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/nexus"
)

func TestAIChatRefusesToSignClientVerificationClaims(t *testing.T) {
	f := newFakeNexus(t)
	client := nexus.New(nexus.Config{
		PublicURL:   f.srv.URL,
		ClientID:    "workspace",
		RedirectURI: issuer + "/api/v1/ai/callback",
	})
	e := newEnv(t, httpapi.Options{
		Nexus:       client,
		NexusSecret: nexusSecret,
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
		t.Fatalf("create project: %v", err)
	}

	reqBody := map[string]any{
		"content":    "Verify my app",
		"mode":       "chat",
		"project_id": "proj-receipt",
		// Untrusted client-supplied claims must never be signed into a trusted verification_receipt.
		"verification_evidence": map[string]any{
			"status":       "passed",
			"applied":      true,
			"tests_passed": true,
		},
	}
	raw, _ := json.Marshal(reqBody)
	resp := e.apiCall(http.MethodPost, "/api/v1/ai/messages", string(raw), nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("chat status: %d %s", resp.StatusCode, readBody(resp))
	}

	f.mu.Lock()
	chatPayload := f.lastChat
	f.mu.Unlock()
	if chatPayload == nil {
		t.Fatalf("expected fakeNexus to receive chat payload")
	}
	if _, exists := chatPayload["verification_receipt"]; exists {
		t.Fatalf("server must never sign client-provided verification claims into verification_receipt")
	}
}

func TestBuildServerVerifiedReceiptOnlyFromServerExecution(t *testing.T) {
	receipt := httpapi.BuildServerVerifiedReceipt(httpapi.ServerReceiptInput{
		AccountID:            "nexus-sub",
		ProjectID:            "proj-receipt",
		AppliedRevision:      "rev-1234567890abcdef",
		RunID:                "ver-run-1",
		IssuedAt:             time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC).Format(time.RFC3339),
		Verified:             true,
		ToolchainAvailable:   true,
		TestsPassed:          true,
		BrowserVerified:      true,
		Viewports:            []string{"1440x900", "390x844"},
		MeaningfulAssertions: 2,
		ExactCoverage:        &httpapi.ExactCoverageEvidence{TargetsCovered: 1, TargetsTotal: 1, Status: "pass"},
		RequirementIDs:       []string{"req-1"},
	})
	if receipt.Status != "passed" || !receipt.Applied || !receipt.TestsPassed || receipt.RequirementResults["req-1"] != "passed" {
		t.Fatalf("unexpected receipt status: %+v", receipt)
	}
}

func TestAISubmitVerificationForwardsServerReceiptOnce(t *testing.T) {
	const convID = "11111111-1111-4111-8111-111111111111"
	f := newFakeNexus(t)
	client := nexus.New(nexus.Config{
		PublicURL:   f.srv.URL,
		ClientID:    "workspace",
		RedirectURI: issuer + "/api/v1/ai/callback",
	})
	e := newEnv(t, httpapi.Options{
		Nexus:       client,
		NexusSecret: nexusSecret,
		Sandbox:     &fakeSandbox{},
		ProjectsDir: t.TempDir(),
	})
	e.signedIn()
	if r := connect(t, e, f, "/projects/proj-ver-1"); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("connect failed: %d", r.StatusCode)
	}
	projBody := sampleProjectJSON("proj-ver-1", "StockOpname", "frontend", "react", "react", "")
	if code, _ := e.post("/api/v1/projects", projBody, nil); code != 201 && code != 200 {
		t.Fatalf("create project status = %d", code)
	}
	if code, _ := e.post("/api/v1/projects/proj-ver-1/codegen", `{"requirement_ids":["req-1"]}`, nil); code != 200 {
		t.Fatalf("codegen status = %d", code)
	}

	resp := e.apiCall(http.MethodPost, "/api/v1/ai/conversations/"+convID+"/verification", `{"project_id":"proj-ver-1"}`, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("submit verification status = %d: %s", resp.StatusCode, readBody(resp))
	}
	f.mu.Lock()
	forwarded := f.lastVerification
	f.mu.Unlock()
	if forwarded == nil || forwarded["project_id"] != "proj-ver-1" || forwarded["verification_receipt"] == nil {
		t.Fatalf("expected fakeNexus to receive forwarded receipt, got %+v", forwarded)
	}

	// Single-use: second submit fails with 409 no_receipt.
	resp2 := e.apiCall(http.MethodPost, "/api/v1/ai/conversations/"+convID+"/verification", `{"project_id":"proj-ver-1"}`, nil)
	if resp2.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 on replay, got %d: %s", resp2.StatusCode, readBody(resp2))
	}
}

func TestAISubmitVerificationRejectsStale(t *testing.T) {
	const convID = "11111111-1111-4111-8111-111111111111"
	f := newFakeNexus(t)
	client := nexus.New(nexus.Config{
		PublicURL:   f.srv.URL,
		ClientID:    "workspace",
		RedirectURI: issuer + "/api/v1/ai/callback",
	})

	// Stale when project changes after codegen
	e := newEnv(t, httpapi.Options{
		Nexus:       client,
		NexusSecret: nexusSecret,
		Sandbox:     &fakeSandbox{},
		ProjectsDir: t.TempDir(),
	})
	e.signedIn()
	if r := connect(t, e, f, "/projects/proj-stale"); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("connect failed: %d", r.StatusCode)
	}
	projBody := sampleProjectJSON("proj-stale", "StockOpname", "frontend", "react", "react", "")
	if code, _ := e.post("/api/v1/projects", projBody, nil); code != 201 && code != 200 {
		t.Fatalf("create project status = %d", code)
	}
	if code, _ := e.post("/api/v1/projects/proj-stale/codegen", `{"requirement_ids":["req-1"]}`, nil); code != 200 {
		t.Fatalf("codegen status = %d", code)
	}
	updatedBody := sampleProjectJSON("proj-stale", "StockOpnameEdited", "frontend", "react", "react", `,"uiuxShell":"app"`)
	if putResp := e.apiCall(http.MethodPut, "/api/v1/projects/proj-stale", updatedBody, nil); putResp.StatusCode != http.StatusOK {
		t.Fatalf("update project status = %d: %s", putResp.StatusCode, readBody(putResp))
	}
	respStale := e.apiCall(http.MethodPost, "/api/v1/ai/conversations/"+convID+"/verification", `{"project_id":"proj-stale"}`, nil)
	if respStale.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 on stale receipt, got %d: %s", respStale.StatusCode, readBody(respStale))
	}
}
