package httpapi_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdeps"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
)

func callMCPDependencyTool(t *testing.T, e *env, token, tool string, args map[string]any) (map[string]any, bool, string) {
	t.Helper()
	payload, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "tools/call",
		"params":  map[string]any{"name": tool, "arguments": args},
	})
	if err != nil {
		t.Fatal(err)
	}
	resp := e.apiCall(http.MethodPost, "/mcp", string(payload), map[string]string{
		"Accept":        "application/json, text/event-stream",
		"Authorization": "Bearer " + token,
	})
	raw := readBody(resp)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST /mcp %s returned %d: %s", tool, resp.StatusCode, raw)
	}
	var envelope struct {
		Result *struct {
			IsError           bool           `json:"isError"`
			StructuredContent map[string]any `json:"structuredContent"`
			Content           []struct {
				Text string `json:"text"`
			} `json:"content"`
		} `json:"result"`
		Error any `json:"error"`
	}
	if err := json.Unmarshal([]byte(raw), &envelope); err != nil {
		t.Fatalf("decode MCP response for %s: %v (%s)", tool, err, raw)
	}
	if envelope.Result == nil {
		t.Fatalf("MCP response for %s has no result: %s", tool, raw)
	}
	var parts []string
	for _, item := range envelope.Result.Content {
		parts = append(parts, item.Text)
	}
	return envelope.Result.StructuredContent, envelope.Result.IsError, strings.Join(parts, "\n")
}

func TestMCPHTTPApprovedConsentAuditExecutionAndDenials(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	projStore, err := store.NewFileProjectStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	var queryCount atomic.Int32
	osvServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/querybatch" {
			http.NotFound(w, r)
			return
		}
		queryCount.Add(1)
		var body struct {
			Queries []json.RawMessage `json:"queries"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		results := make([]map[string]any, len(body.Queries))
		for i := range results {
			results[i] = map[string]any{}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"results": results})
	}))
	defer osvServer.Close()

	srcSvc := sourcefiles.NewService(dir, nil)
	depsSvc := projectdeps.NewService(srcSvc, dir,
		projectdeps.WithOSVClient(projectdeps.NewOSVClientWithBaseURL(osvServer.URL)))
	e := newEnv(t, httpapi.Options{Projects: projStore, ProjectsDir: dir, ProjectDeps: depsSvc})
	e.signedIn()
	headers := map[string]string{"Origin": issuer, "Content-Type": "application/json"}

	projectID := "hc-deps-mcp"
	createBody := `{"id":"` + projectID + `","name":"HC Deps MCP","kind":"general","stackId":"blank","authoringMode":"highcode","colorId":"green","elements":[]}`
	if r := e.apiCall(http.MethodPost, "/api/v1/projects", createBody, headers); r.StatusCode != http.StatusCreated {
		t.Fatalf("create project: %d %s", r.StatusCode, readBody(r))
	}
	ops := `{"expectedRevision":1,"message":"add public package","ops":[
		{"op":"upsert","path":"package.json","content":"{\"name\":\"demo\",\"dependencies\":{\"pkg-a\":\"^1.0.0\"}}"},
		{"op":"upsert","path":"package-lock.json","content":"{\"lockfileVersion\":3,\"packages\":{\"node_modules/pkg-a\":{\"version\":\"1.2.0\",\"resolved\":\"https://registry.npmjs.org/pkg-a/-/pkg-a-1.2.0.tgz\"}}}"}
	]}`
	if r := e.apiCall(http.MethodPost, "/api/v1/projects/"+projectID+"/files/changeset", ops, headers); r.StatusCode != http.StatusOK {
		t.Fatalf("apply changeset: %d %s", r.StatusCode, readBody(r))
	}

	previewRes := e.apiCall(http.MethodGet, "/api/v1/projects/"+projectID+"/dependencies/audit-preview?revision=2", "", nil)
	if previewRes.StatusCode != http.StatusOK {
		t.Fatalf("preview failed: %d %s", previewRes.StatusCode, readBody(previewRes))
	}
	var preview struct {
		Revision    int64  `json:"revision"`
		Scope       string `json:"scope"`
		ScopeDigest string `json:"scopeDigest"`
		Eligible    int    `json:"eligible"`
	}
	if err := json.Unmarshal([]byte(readBody(previewRes)), &preview); err != nil {
		t.Fatal(err)
	}
	if preview.Revision != 2 || preview.Scope != "all_eligible" || preview.Eligible != 1 || preview.ScopeDigest == "" {
		t.Fatalf("unexpected preview: %+v", preview)
	}

	owner, err := e.svc.Authenticate(ctx, configEmail, configPassword)
	if err != nil {
		t.Fatal(err)
	}
	ownerTok, err := e.svc.CreateScopedMCPToken(ctx, owner.ID, []string{projectID})
	if err != nil {
		t.Fatal(err)
	}

	// Unapproved MCP start: confirm=true alone must fail closed before any OSV request.
	_, isErr, text := callMCPDependencyTool(t, e, ownerTok.Token, "source_dependency_audit", map[string]any{
		"projectId": projectID, "action": "start", "revision": 2, "confirm": true,
	})
	if !isErr || !strings.Contains(text, "consent_required") {
		t.Fatalf("expected consent_required for unapproved MCP start, got isErr=%v text=%q", isErr, text)
	}
	if got := queryCount.Load(); got != 0 {
		t.Fatalf("unapproved MCP start must not call OSV, got %d queries", got)
	}

	// The authenticated user approves the exact previewed scope through the REST dialog endpoint.
	consentBody := fmt.Sprintf(`{"revision":%d,"scope":%q,"eligibleCount":%d,"scopeDigest":%q}`,
		preview.Revision, preview.Scope, preview.Eligible, preview.ScopeDigest)
	consentRes := e.apiCall(http.MethodPost, "/api/v1/projects/"+projectID+"/dependencies/audit-consents", consentBody, headers)
	if consentRes.StatusCode != http.StatusCreated {
		t.Fatalf("create consent: %d %s", consentRes.StatusCode, readBody(consentRes))
	}
	var consent struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal([]byte(readBody(consentRes)), &consent); err != nil || consent.ID == "" {
		t.Fatalf("decode consent: %v %+v", err, consent)
	}

	// Authorized scoped HTTP MCP caller starts the approved scan using that exact consent record.
	startResult, isErr, text := callMCPDependencyTool(t, e, ownerTok.Token, "source_dependency_audit", map[string]any{
		"projectId": projectID, "action": "start", "consentId": consent.ID, "revision": 2, "confirm": true,
	})
	if isErr {
		t.Fatalf("approved MCP start failed: %s", text)
	}
	auditID, _ := startResult["id"].(string)
	if auditID == "" {
		t.Fatalf("approved MCP start returned no audit id: %+v", startResult)
	}

	// Poll via the read-only MCP status action until the real scan reaches a terminal state.
	var final map[string]any
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		statusResult, statusErr, statusText := callMCPDependencyTool(t, e, ownerTok.Token, "source_dependency_audit", map[string]any{
			"projectId": projectID, "action": "status", "auditId": auditID,
		})
		if statusErr {
			t.Fatalf("MCP status failed: %s", statusText)
		}
		if statusResult["status"] != "scanning" {
			final = statusResult
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if final == nil {
		t.Fatal("MCP status never reached terminal state")
	}
	if final["status"] != "completed" || final["auditComplete"] != true {
		t.Fatalf("expected completed MCP audit, got %+v", final)
	}
	if got := queryCount.Load(); got != 1 {
		t.Fatalf("expected exactly one OSV query for the approved scan, got %d", got)
	}

	// Read-only status calls must not trigger additional network requests.
	if _, isErr, text = callMCPDependencyTool(t, e, ownerTok.Token, "source_dependency_audit", map[string]any{
		"projectId": projectID, "action": "status", "auditId": auditID,
	}); isErr {
		t.Fatalf("repeat MCP status failed: %s", text)
	}
	if got := queryCount.Load(); got != 1 {
		t.Fatalf("status polling must remain read-only, got %d queries", got)
	}

	// Another authenticated actor scoped to the same project still cannot read or start on the owner's project/consent.
	other := &domain.User{ID: "user-mcp-other", Email: "other-mcp@example.com", Name: "Other", PasswordHash: "hash"}
	if err := e.repo.CreateUser(ctx, other); err != nil {
		t.Fatal(err)
	}
	otherTok, err := e.svc.CreateScopedMCPToken(ctx, other.ID, []string{projectID})
	if err != nil {
		t.Fatal(err)
	}
	for _, args := range []map[string]any{
		{"projectId": projectID, "action": "status", "auditId": auditID},
		{"projectId": projectID, "action": "start", "consentId": consent.ID, "revision": 2, "confirm": true},
	} {
		_, isErr, text = callMCPDependencyTool(t, e, otherTok.Token, "source_dependency_audit", args)
		if !isErr || !strings.Contains(text, "project_access_denied") {
			t.Fatalf("other actor call must be denied with project_access_denied, got isErr=%v text=%q", isErr, text)
		}
	}
	if got := queryCount.Load(); got != 1 {
		t.Fatalf("denied other-actor calls must not call OSV, got %d queries", got)
	}
}
