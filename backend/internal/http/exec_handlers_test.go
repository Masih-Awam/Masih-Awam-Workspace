package httpapi_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/execbroker"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/governance"
	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
)

func TestExecBrokerHTTPAndMCP(t *testing.T) {
	if pinsJSON, pErr := execbroker.BuildHostTrustedPinsJSON("go", "gopls", "node"); pErr == nil {
		t.Setenv("MAWAM_TRUSTED_TOOLCHAINS_JSON", pinsJSON)
	}
	dir := t.TempDir()
	projStore, err := store.NewFileProjectStore(dir)
	if err != nil {
		t.Fatalf("NewFileProjectStore: %v", err)
	}
	docSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("Go toolchain and sandbox execution reference."))
	}))
	defer docSrv.Close()

	e := newEnv(t, httpapi.Options{
		Projects:    projStore,
		ProjectsDir: dir,
		Governance:  governance.NewService(&governance.ResearchFetcher{AllowTestHost: true}),
	})
	e.signedIn()
	sameOrigin := map[string]string{"Origin": issuer}

	// Create High-Code and Low-Code projects
	if r := e.apiCall(http.MethodPost, "/api/v1/projects", `{"id":"hc-exec","name":"HC Exec","kind":"general","stackId":"go","authoringMode":"highcode","colorId":"green","elements":[]}`, sameOrigin); r.StatusCode != http.StatusCreated {
		t.Fatalf("create hc-exec: %d", r.StatusCode)
	}
	if r := e.apiCall(http.MethodPost, "/api/v1/projects", `{"id":"lc-exec","name":"LC Exec","kind":"frontend","stackId":"react","authoringMode":"lowcode","colorId":"blue","elements":[]}`, sameOrigin); r.StatusCode != http.StatusCreated {
		t.Fatalf("create lc-exec: %d", r.StatusCode)
	}

	// Commit Go project files
	csBody := `{
		"expectedRevision": 1,
		"message": "add go package",
		"ops": [
			{"op":"upsert","path":"go.mod","content":"module example.com/httpexec\n\ngo 1.22\n"},
			{"op":"upsert","path":"main.go","content":"package main\n\nimport \"fmt\"\n\nfunc main() {\n\tfmt.Println(\"hello\")\n}\n"},
			{"op":"upsert","path":"main_test.go","content":"package main\n\nimport \"testing\"\n\nfunc TestOK(t *testing.T) {}\n"}
		]
	}`
	if r := e.apiCall(http.MethodPost, "/api/v1/projects/hc-exec/files/changeset", csBody, sameOrigin); r.StatusCode != http.StatusOK {
		t.Fatalf("changeset hc-exec: %d", r.StatusCode)
	}

	// Low-Code project denied on sandbox execution & LSP
	if r := e.apiCall(http.MethodGet, "/api/v1/projects/lc-exec/ide/jobs", "", nil); r.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for Low-Code jobs, got %d", r.StatusCode)
	}
	if r := e.apiCall(http.MethodGet, "/api/v1/projects/lc-exec/ide/lsp/status", "", nil); r.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for Low-Code lsp status, got %d", r.StatusCode)
	}

	// Cross-user isolation: switch session to userB and verify 403 on hc-exec
	ctx := context.Background()
	ownerSess := e.jar["mawam_session"]
	userB := &domain.User{
		ID:           "user-b-exec",
		Email:        "userb-exec@example.com",
		Name:         "User B",
		PasswordHash: "hash",
	}
	if err := e.repo.CreateUser(ctx, userB); err != nil {
		t.Fatalf("create userB: %v", err)
	}
	tokB, _, err := e.svc.CreateSession(ctx, userB.ID)
	if err != nil {
		t.Fatalf("session userB: %v", err)
	}
	e.jar["mawam_session"] = tokB
	if r := e.apiCall(http.MethodGet, "/api/v1/projects/hc-exec/ide/capabilities", "", nil); r.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for cross-user capabilities, got %d", r.StatusCode)
	}
	if r := e.apiCall(http.MethodPost, "/api/v1/projects/hc-exec/ide/jobs", `{"taskId":"go_test","executionMode":"workspace_sandbox"}`, sameOrigin); r.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for cross-user job start, got %d", r.StatusCode)
	}
	e.jar["mawam_session"] = ownerSess

	// Capabilities discovery
	capRes := e.apiCall(http.MethodGet, "/api/v1/projects/hc-exec/ide/capabilities", "", nil)
	if capRes.StatusCode != http.StatusOK {
		t.Fatalf("capabilities: %d", capRes.StatusCode)
	}
	var capPayload struct {
		Capabilities execbroker.CapabilityReport `json:"capabilities"`
	}
	if err := json.Unmarshal([]byte(readBody(capRes)), &capPayload); err != nil {
		t.Fatal(err)
	}
	if capPayload.Capabilities.Policy.DefaultExecutionMode != execbroker.ExecutionModeAgentFirst {
		t.Fatalf("unexpected defaultExecutionMode: %+v", capPayload.Capabilities.Policy)
	}

	// Policy denials: non-opt-in mode -> 400, reserved task -> 403
	if r := e.apiCall(http.MethodPost, "/api/v1/projects/hc-exec/ide/jobs", `{"taskId":"go_test","executionMode":"agent_first"}`, sameOrigin); r.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 when executionMode != workspace_sandbox, got %d", r.StatusCode)
	}
	if r := e.apiCall(http.MethodPost, "/api/v1/projects/hc-exec/ide/jobs", `{"taskId":"go_get","executionMode":"workspace_sandbox"}`, sameOrigin); r.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for reserved go_get, got %d", r.StatusCode)
	}

	// Real Go sandbox job via HTTP if strict sandbox + go supported
	if capPayload.Capabilities.StrictReady && capPayload.Capabilities.Toolchains["go"].Status == execbroker.StatusSupported {
		startRes := e.apiCall(http.MethodPost, "/api/v1/projects/hc-exec/ide/jobs", `{"taskId":"go_test","executionMode":"workspace_sandbox"}`, sameOrigin)
		startBody := readBody(startRes)
		if startRes.StatusCode != http.StatusAccepted {
			t.Fatalf("start job: %d body=%s", startRes.StatusCode, startBody)
		}
		var job execbroker.JobRecord
		_ = json.Unmarshal([]byte(startBody), &job)

		var detail execbroker.JobDetail
		deadline := time.Now().Add(30 * time.Second)
		for time.Now().Before(deadline) {
			gr := e.apiCall(http.MethodGet, "/api/v1/projects/hc-exec/ide/jobs/"+job.ID, "", nil)
			if gr.StatusCode != http.StatusOK {
				t.Fatalf("get job: %d", gr.StatusCode)
			}
			_ = json.Unmarshal([]byte(readBody(gr)), &detail)
			if detail.Done {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		if !detail.Done || detail.Job.Status != "succeeded" || detail.Job.Provenance != execbroker.ProvenanceWorkspaceSandboxDev || detail.Job.TrustedForPublish {
			t.Fatalf("unexpected job outcome: %+v output=%s", detail.Job, detail.Output)
		}
	}

	// Real gopls diagnostics via HTTP if strict sandbox + gopls supported
	if capPayload.Capabilities.StrictReady && capPayload.Capabilities.LSPs["gopls"].Status == execbroker.StatusSupported {
		diagRes := e.apiCall(http.MethodPost, "/api/v1/projects/hc-exec/ide/lsp/diagnostics", `{"language":"go","path":"main.go","content":"package main\nfunc main() { _ = missingSym }\n"}`, sameOrigin)
		diagBody := readBody(diagRes)
		if diagRes.StatusCode != http.StatusOK {
			t.Fatalf("lsp diagnostics: %d body=%s", diagRes.StatusCode, diagBody)
		}
		var dp struct {
			Diagnostics []execbroker.LSPDiagnostic `json:"diagnostics"`
		}
		_ = json.Unmarshal([]byte(diagBody), &dp)
		if len(dp.Diagnostics) == 0 || dp.Diagnostics[0].Severity != "error" || dp.Diagnostics[0].Path != "main.go" {
			t.Fatalf("expected error diagnostic on main.go, got %+v", dp.Diagnostics)
		}

		// Active LSP session protects project cache from eviction (409 Conflict)
		if r := e.apiCall(http.MethodPost, "/api/v1/projects/hc-exec/ide/cache/evict", `{}`, sameOrigin); r.StatusCode != http.StatusConflict {
			t.Fatalf("expected 409 Conflict on cache evict while LSP active, got %d", r.StatusCode)
		}

		// Go-to-definition via HTTP
		defRes := e.apiCall(http.MethodPost, "/api/v1/projects/hc-exec/ide/lsp/definition", `{"language":"go","path":"main.go","content":"package main\nfunc helper() {}\nfunc main() { helper() }\n","line":2,"col":15}`, sameOrigin)
		if defRes.StatusCode != http.StatusOK {
			t.Fatalf("lsp definition: %d body=%s", defRes.StatusCode, readBody(defRes))
		}
	}

	// MCP scoped tools check: mint two distinct MCP credentials under the same owner
	owner, err := e.svc.Authenticate(ctx, configEmail, configPassword)
	if err != nil {
		t.Fatal(err)
	}
	tok, err := e.svc.CreateScopedMCPToken(ctx, owner.ID, []string{"hc-exec"})
	if err != nil {
		t.Fatal(err)
	}
	tokAgentB, err := e.svc.CreateScopedMCPToken(ctx, owner.ID, []string{"hc-exec"})
	if err != nil {
		t.Fatal(err)
	}

	callMCPWith := func(bearer, name string, args map[string]any) (int, string) {
		payload, _ := json.Marshal(map[string]any{
			"jsonrpc": "2.0",
			"id":      1,
			"method":  "tools/call",
			"params":  map[string]any{"name": name, "arguments": args},
		})
		taskHdr := "exec-grant-test-a"
		if bearer == tokAgentB.Token {
			taskHdr = "exec-grant-test-b"
		}
		r := e.apiCall(http.MethodPost, "/mcp", string(payload), map[string]string{
			"Accept":          "application/json, text/event-stream",
			"Authorization":   "Bearer " + bearer,
			"X-Mawam-Task-Id": taskHdr,
		})
		return r.StatusCode, readBody(r)
	}
	callMCP := func(name string, args map[string]any) (int, string) {
		return callMCPWith(tok.Token, name, args)
	}

	// Register live research evidence for both MCP credentials so grant isolation checks aren't blocked by #60 research gate
	for i, bearer := range []string{tok.Token, tokAgentB.Token} {
		taskID := "exec-grant-test-a"
		if i == 1 {
			taskID = "exec-grant-test-b"
		}
		code, fetchBody := callMCPWith(bearer, "research_fetch", map[string]any{
			"taskId": taskID,
			"url":    docSrv.URL + "/go",
		})
		if code != http.StatusOK || strings.Contains(fetchBody, `"isError":true`) {
			t.Fatalf("research_fetch for token %d failed: code=%d body=%s", i, code, fetchBody)
		}
		var rpcResp struct {
			Result struct {
				StructuredContent struct {
					RetrievalID string `json:"retrievalId"`
				} `json:"structuredContent"`
			} `json:"result"`
		}
		if err := json.Unmarshal([]byte(fetchBody), &rpcResp); err != nil || rpcResp.Result.StructuredContent.RetrievalID == "" {
			t.Fatalf("parse research_fetch retrievalId failed: err=%v body=%s", err, fetchBody)
		}
		code, regBody := callMCPWith(bearer, "research_register_evidence", map[string]any{
			"taskId":          taskID,
			"projectId":       "hc-exec",
			"authoringMode":   "highcode",
			"baseRevision":    "2",
			"retrievalIds":    []string{rpcResp.Result.StructuredContent.RetrievalID},
			"versionSection":  "Go 1.27",
			"relevance":       "Sandbox execution test reference",
			"decisionSummary": "Run allowlisted go_test in sandbox",
		})
		if code != http.StatusOK || strings.Contains(regBody, `"isError":true`) {
			t.Fatalf("research_register_evidence for token %d failed: code=%d body=%s", i, code, regBody)
		}
	}

	// GET /ide/grants returns non-secret metadata for both active project-authorized credentials
	initGrantsRes := e.apiCall(http.MethodGet, "/api/v1/projects/hc-exec/ide/grants", "", nil)
	initGrantsBody := readBody(initGrantsRes)
	if initGrantsRes.StatusCode != http.StatusOK || !strings.Contains(initGrantsBody, `"mcp:`+tok.ID+`"`) || !strings.Contains(initGrantsBody, `"mcp:`+tokAgentB.ID+`"`) {
		t.Fatalf("expected both active MCP credentials in GET /ide/grants, got %d body=%s", initGrantsRes.StatusCode, initGrantsBody)
	}
	if strings.Contains(initGrantsBody, tok.Token) || strings.Contains(initGrantsBody, tokAgentB.Token) {
		t.Fatalf("GET /ide/grants leaked raw MCP bearer token")
	}

	// Issuing grant without credentialId or with unknown credentialId is rejected (403)
	if r := e.apiCall(http.MethodPost, "/api/v1/projects/hc-exec/ide/grants", `{"kind":"dev_session","capability":"sandbox.dev","tasks":["go_test"],"ttlSeconds":300}`, sameOrigin); r.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for missing credentialId, got %d body=%s", r.StatusCode, readBody(r))
	}
	if r := e.apiCall(http.MethodPost, "/api/v1/projects/hc-exec/ide/grants", `{"kind":"dev_session","credentialId":"mcp:nonexistent","capability":"sandbox.dev","tasks":["go_test"],"ttlSeconds":300}`, sameOrigin); r.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for unknown mcp credentialId, got %d body=%s", r.StatusCode, readBody(r))
	}

	// Owner-only session grant must NOT authorize MCP agent tokens
	if r := e.apiCall(http.MethodPost, "/api/v1/projects/hc-exec/ide/grants", `{"kind":"dev_session","credentialId":"session:`+owner.ID+`","capability":"sandbox.dev","tasks":["go_test","lsp"],"ttlSeconds":300}`, sameOrigin); r.StatusCode != http.StatusCreated {
		t.Fatalf("issue owner session grant: %d body=%s", r.StatusCode, readBody(r))
	}
	if _, body := callMCP("source_job_start", map[string]any{"projectId": "hc-exec", "taskId": "go_test", "executionMode": "workspace_sandbox"}); !strings.Contains(body, "no active scoped grant") {
		t.Fatalf("expected owner-only grant to deny MCP token A, got body=%s", body)
	}
	if _, body := callMCPWith(tokAgentB.Token, "source_job_start", map[string]any{"projectId": "hc-exec", "taskId": "go_test", "executionMode": "workspace_sandbox"}); !strings.Contains(body, "no active scoped grant") {
		t.Fatalf("expected owner-only grant to deny MCP token B, got body=%s", body)
	}
	if code, body := callMCP("source_capabilities", map[string]any{"projectId": "hc-exec"}); code != http.StatusOK || !strings.Contains(body, "agent_first") {
		t.Fatalf("MCP source_capabilities failed: code=%d body=%s", code, body)
	}
	if code, body := callMCP("source_capabilities", map[string]any{"projectId": "lc-exec"}); code == http.StatusOK && !strings.Contains(body, "isError") {
		t.Fatalf("expected MCP out-of-scope project denial, got code=%d body=%s", code, body)
	}
	// Agent-initiated execution and LSP are denied by default without a grant
	if _, body := callMCP("source_job_start", map[string]any{"projectId": "hc-exec", "taskId": "go_test", "executionMode": "workspace_sandbox"}); !strings.Contains(body, "no active scoped grant") {
		t.Fatalf("expected MCP source_job_start denied without grant, got body=%s", body)
	}
	if _, body := callMCP("source_lsp_diagnostics", map[string]any{"projectId": "hc-exec", "language": "go", "path": "main.go", "content": "package main"}); !strings.Contains(body, "no active scoped grant") && !strings.Contains(body, "trusted operator toolchain pin required") {
		t.Fatalf("expected MCP source_lsp_diagnostics denied without grant, got body=%s", body)
	}

	// Owner issues a single_shot grant bound to tok's CredentialID + exact revision/treeDigest -> 1st call succeeds, 2nd call rejected
	var hcRev struct {
		Revision   int64  `json:"revision"`
		TreeDigest string `json:"treeDigest"`
	}
	if histRes := e.apiCall(http.MethodGet, "/api/v1/projects/hc-exec/files/history", "", nil); histRes.StatusCode == http.StatusOK {
		var h struct {
			Revisions []struct {
				Revision   int64  `json:"revision"`
				TreeDigest string `json:"treeDigest"`
			} `json:"revisions"`
		}
		_ = json.Unmarshal([]byte(readBody(histRes)), &h)
		if len(h.Revisions) > 0 {
			hcRev.Revision = h.Revisions[0].Revision
			hcRev.TreeDigest = h.Revisions[0].TreeDigest
		}
	}
	ssPayload, _ := json.Marshal(map[string]any{
		"kind":         "single_shot",
		"credentialId": "mcp:" + tok.ID,
		"capability":   "sandbox.dev",
		"tasks":        []string{"go_test"},
		"revision":     hcRev.Revision,
		"treeDigest":   hcRev.TreeDigest,
		"ttlSeconds":   120,
	})
	ssRes := e.apiCall(http.MethodPost, "/api/v1/projects/hc-exec/ide/grants", string(ssPayload), sameOrigin)
	ssBody := readBody(ssRes)
	if ssRes.StatusCode != http.StatusCreated {
		t.Fatalf("issue single_shot grant: %d body=%s", ssRes.StatusCode, ssBody)
	}
	var ssGrant execbroker.ExecutionGrant
	if err := json.Unmarshal([]byte(ssBody), &ssGrant); err != nil {
		t.Fatalf("unmarshal single_shot grant: %v body=%s", err, ssBody)
	}
	if capPayload.Capabilities.StrictReady && capPayload.Capabilities.Toolchains["go"].Status == execbroker.StatusSupported {
		code, body := callMCP("source_job_start", map[string]any{"projectId": "hc-exec", "taskId": "go_test", "executionMode": "workspace_sandbox", "grantId": ssGrant.ID})
		if code != http.StatusOK || strings.Contains(body, `"isError":true`) {
			t.Fatalf("expected 1st single_shot MCP source_job_start to succeed, got code=%d body=%s", code, body)
		}
		if _, body2 := callMCP("source_job_start", map[string]any{"projectId": "hc-exec", "taskId": "go_test", "executionMode": "workspace_sandbox", "grantId": ssGrant.ID}); !strings.Contains(body2, "consumed") && !strings.Contains(body2, "no active scoped grant") {
			t.Fatalf("expected 2nd single_shot MCP call to be rejected as consumed, got body=%s", body2)
		}
	}

	// Owner issues a reusable dev_session grant bound explicitly to tok's credentialId
	grantRes := e.apiCall(http.MethodPost, "/api/v1/projects/hc-exec/ide/grants", `{"kind":"dev_session","credentialId":"mcp:`+tok.ID+`","capability":"sandbox.dev","tasks":["go_test","lsp"],"ttlSeconds":300}`, sameOrigin)
	grantBody := readBody(grantRes)
	if grantRes.StatusCode != http.StatusCreated {
		t.Fatalf("issue dev_session grant: %d body=%s", grantRes.StatusCode, grantBody)
	}
	var issuedGrant execbroker.ExecutionGrant
	_ = json.Unmarshal([]byte(grantBody), &issuedGrant)

	// Token B (same owner, different MCP credential) MUST be denied for tokA's dev_session before any job slot is occupied
	if _, bodyB := callMCPWith(tokAgentB.Token, "source_job_start", map[string]any{"projectId": "hc-exec", "taskId": "go_test", "executionMode": "workspace_sandbox"}); !strings.Contains(bodyB, "no active scoped grant") {
		t.Fatalf("expected tokB to be denied for tokA's dev_session, got body=%s", bodyB)
	}

	// Token A is authorized by its bound dev_session
	if capPayload.Capabilities.StrictReady && capPayload.Capabilities.Toolchains["go"].Status == execbroker.StatusSupported {
		code, body := callMCP("source_job_start", map[string]any{"projectId": "hc-exec", "taskId": "go_test", "executionMode": "workspace_sandbox"})
		if code != http.StatusOK || strings.Contains(body, `"isError":true`) {
			t.Fatalf("expected authorized MCP source_job_start for tokA to succeed, got code=%d body=%s", code, body)
		}
	}
	if capPayload.Capabilities.StrictReady && capPayload.Capabilities.LSPs["gopls"].Status == execbroker.StatusSupported {
		code, body := callMCP("source_lsp_diagnostics", map[string]any{"projectId": "hc-exec", "language": "go", "path": "main.go", "content": "package main\nfunc main() { _ = missingSym }\n"})
		if code != http.StatusOK || strings.Contains(body, `"isError":true`) || !strings.Contains(body, "missingSym") {
			t.Fatalf("expected authorized MCP source_lsp_diagnostics for tokA, got code=%d body=%s", code, body)
		}
		if _, bodyB := callMCPWith(tokAgentB.Token, "source_lsp_diagnostics", map[string]any{"projectId": "hc-exec", "language": "go", "path": "main.go", "content": "package main\n"}); !strings.Contains(bodyB, "no active scoped grant") {
			t.Fatalf("expected tokB to be denied on source_lsp_diagnostics, got body=%s", bodyB)
		}
	}

	// Owner revokes dev_session -> subsequent MCP calls denied again and audit trail recorded
	if r := e.apiCall(http.MethodPost, "/api/v1/projects/hc-exec/ide/grants/"+issuedGrant.ID+"/revoke", `{"reason":"done"}`, sameOrigin); r.StatusCode != http.StatusOK {
		t.Fatalf("revoke grant: %d body=%s", r.StatusCode, readBody(r))
	}
	if _, body := callMCP("source_job_start", map[string]any{"projectId": "hc-exec", "taskId": "go_test", "executionMode": "workspace_sandbox"}); !strings.Contains(body, "no active scoped grant") {
		t.Fatalf("expected MCP source_job_start denied after revoke, got body=%s", body)
	}
	listGrantsRes := e.apiCall(http.MethodGet, "/api/v1/projects/hc-exec/ide/grants", "", nil)
	if listGrantsRes.StatusCode != http.StatusOK || !strings.Contains(readBody(listGrantsRes), `"revoked"`) {
		t.Fatalf("expected audit trail with revoked event, got %d body=%s", listGrantsRes.StatusCode, readBody(listGrantsRes))
	}
}
