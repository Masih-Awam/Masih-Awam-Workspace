package httpapi_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
)

func TestIDEAndHighCodeHTTPRoutes(t *testing.T) {
	dir := t.TempDir()
	projStore, err := store.NewFileProjectStore(dir)
	if err != nil {
		t.Fatalf("NewFileProjectStore: %v", err)
	}
	e := newEnv(t, httpapi.Options{
		Projects:    projStore,
		ProjectsDir: dir,
	})
	e.signedIn()
	sameOrigin := map[string]string{"Origin": issuer}

	// 1. Create a Low-Code project and verify source write is denied (403)
	lcBody := `{"id":"lc-ide-1","name":"LC IDE","kind":"frontend","stackId":"react","colorId":"blue","elements":[{"id":"s1","kind":"screen","name":"Home","route":"/","widgets":[]}]}`
	if r := e.apiCall(http.MethodPost, "/api/v1/projects", lcBody, sameOrigin); r.StatusCode != http.StatusCreated {
		t.Fatalf("create lc project: status %d", r.StatusCode)
	}

	if r := e.apiCall(http.MethodPost, "/api/v1/projects/lc-ide-1/files/changeset", `{"expectedRevision":1,"message":"x","ops":[{"op":"upsert","path":"a.txt","content":"1"}]}`, sameOrigin); r.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for Low-Code changeset, got %d", r.StatusCode)
	}

	// 2. Generate Low-Code draft snapshot and inspect read-only
	draftRes := e.apiCall(http.MethodPost, "/api/v1/projects/lc-ide-1/ide/snapshots/draft", `{}`, sameOrigin)
	if draftRes.StatusCode != http.StatusCreated {
		t.Fatalf("generate draft snapshot: status %d", draftRes.StatusCode)
	}
	var draft struct {
		GenerationID string `json:"generationId"`
		Kind         string `json:"kind"`
		Verified     bool   `json:"verified"`
	}
	if err := json.NewDecoder(draftRes.Body).Decode(&draft); err != nil {
		t.Fatalf("decode draft: %v", err)
	}
	if draft.Kind != "draft" || draft.Verified || draft.GenerationID == "" {
		t.Fatalf("unexpected draft summary: %+v", draft)
	}

	if r := e.apiCall(http.MethodGet, "/api/v1/projects/lc-ide-1/ide/snapshots/"+draft.GenerationID+"/file?path=package.json", "", nil); r.StatusCode != http.StatusOK {
		t.Fatalf("read snapshot file: status %d", r.StatusCode)
	}
	if r := e.apiCall(http.MethodGet, "/api/v1/projects/lc-ide-1/ide/snapshots/"+draft.GenerationID+"/file?path=../artifact.json", "", nil); r.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 on snapshot traversal, got %d", r.StatusCode)
	}

	// 3. Create a High-Code blank project
	hcBody := `{"id":"hc-ide-1","name":"HC IDE","kind":"general","stackId":"blank","authoringMode":"highcode","colorId":"green","elements":[]}`
	if r := e.apiCall(http.MethodPost, "/api/v1/projects", hcBody, sameOrigin); r.StatusCode != http.StatusCreated {
		t.Fatalf("create hc project: status %d", r.StatusCode)
	}

	// Draft Low-Code generation denied on High-Code project
	if r := e.apiCall(http.MethodPost, "/api/v1/projects/hc-ide-1/ide/snapshots/draft", `{}`, sameOrigin); r.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for High-Code draft snapshot, got %d", r.StatusCode)
	}

	// Read tree (rev 1)
	treeRes := e.apiCall(http.MethodGet, "/api/v1/projects/hc-ide-1/files/tree", "", nil)
	if treeRes.StatusCode != http.StatusOK {
		t.Fatalf("get tree: status %d", treeRes.StatusCode)
	}

	// Apply changeset at rev 1 -> rev 2
	csBody := `{"expectedRevision":1,"message":"Add main.go","ops":[{"op":"upsert","path":"main.go","content":"package main\nfunc main() {}\n"}]}`
	csRes := e.apiCall(http.MethodPost, "/api/v1/projects/hc-ide-1/files/changeset", csBody, sameOrigin)
	if csRes.StatusCode != http.StatusOK {
		t.Fatalf("apply changeset: status %d", csRes.StatusCode)
	}

	// Stale OCC revision 1 -> 409 Conflict with currentRevision=2
	staleRes := e.apiCall(http.MethodPost, "/api/v1/projects/hc-ide-1/files/changeset", csBody, sameOrigin)
	if staleRes.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 on stale revision, got %d", staleRes.StatusCode)
	}

	// Path traversal denied -> 400
	if r := e.apiCall(http.MethodGet, "/api/v1/projects/hc-ide-1/files/content?path=../model.yaml", "", nil); r.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 on source path traversal, got %d", r.StatusCode)
	}

	// Search, history, diff, revert
	if r := e.apiCall(http.MethodGet, "/api/v1/projects/hc-ide-1/files/search?q=func", "", nil); r.StatusCode != http.StatusOK {
		t.Fatalf("search: status %d", r.StatusCode)
	}
	if r := e.apiCall(http.MethodGet, "/api/v1/projects/hc-ide-1/files/history", "", nil); r.StatusCode != http.StatusOK {
		t.Fatalf("history: status %d", r.StatusCode)
	}
	if r := e.apiCall(http.MethodGet, "/api/v1/projects/hc-ide-1/files/diff?from=1&to=2", "", nil); r.StatusCode != http.StatusOK {
		t.Fatalf("diff: status %d", r.StatusCode)
	}
	if r := e.apiCall(http.MethodPost, "/api/v1/projects/hc-ide-1/files/revert", `{"targetRevision":1,"expectedRevision":2}`, sameOrigin); r.StatusCode != http.StatusOK {
		t.Fatalf("revert: status %d", r.StatusCode)
	}
}

func TestIDEScopeAuthorization(t *testing.T) {
	dir := t.TempDir()
	projStore, err := store.NewFileProjectStore(dir)
	if err != nil {
		t.Fatalf("NewFileProjectStore: %v", err)
	}
	e := newEnv(t, httpapi.Options{
		Projects:    projStore,
		ProjectsDir: dir,
	})
	e.signedIn()
	sameOrigin := map[string]string{"Origin": issuer}

	// Owner A creates two High-Code projects: hc-a and hc-b
	for _, id := range []string{"hc-a", "hc-b"} {
		body := `{"id":"` + id + `","name":"` + id + `","kind":"general","stackId":"blank","authoringMode":"highcode","colorId":"green","elements":[]}`
		if r := e.apiCall(http.MethodPost, "/api/v1/projects", body, sameOrigin); r.StatusCode != http.StatusCreated {
			t.Fatalf("create %s: status %d", id, r.StatusCode)
		}
	}

	// Seed User B and sign in as User B
	ctx := context.Background()
	userB := &domain.User{
		ID:           "user-b",
		Email:        "userb@example.com",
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

	// User B is denied 403 across HTTP project lifecycle, IDE, source, and SSE routes for User A's project hc-a
	for _, tc := range []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodGet, "/api/v1/projects/hc-a", ""},
		{http.MethodPut, "/api/v1/projects/hc-a", `{"id":"hc-a","name":"Hijack","kind":"general","stackId":"blank","authoringMode":"highcode","colorId":"green","elements":[]}`},
		{http.MethodDelete, "/api/v1/projects/hc-a", `{}`},
		{http.MethodGet, "/api/v1/projects/hc-a/files/tree", ""},
		{http.MethodGet, "/api/v1/projects/hc-a/files/content?path=README.md", ""},
		{http.MethodGet, "/api/v1/projects/hc-a/files/search?q=High", ""},
		{http.MethodGet, "/api/v1/projects/hc-a/files/history", ""},
		{http.MethodGet, "/api/v1/projects/hc-a/files/diff?from=0&to=1", ""},
		{http.MethodPost, "/api/v1/projects/hc-a/files/changeset", `{"expectedRevision":1,"message":"x","ops":[{"op":"upsert","path":"a.txt","content":"1"}]}`},
		{http.MethodPost, "/api/v1/projects/hc-a/files/revert", `{"targetRevision":1,"expectedRevision":1}`},
		{http.MethodGet, "/api/v1/projects/hc-a/ide/snapshots", ""},
		{http.MethodGet, "/api/v1/projects/hc-a/events", ""},
	} {
		r := e.apiCall(tc.method, tc.path, tc.body, sameOrigin)
		if r.StatusCode != http.StatusForbidden {
			t.Fatalf("User B %s %s: got %d, want 403", tc.method, tc.path, r.StatusCode)
		}
	}

	// User B's project listing omits User A's owned projects
	listRes := e.apiCall(http.MethodGet, "/api/v1/projects", "", nil)
	if listRes.StatusCode != http.StatusOK {
		t.Fatalf("User B listProjects: %d", listRes.StatusCode)
	}
	if listBody := readBody(listRes); listBody != "[]" {
		t.Fatalf("expected empty project list for User B, got %s", listBody)
	}

	// User A PUT with spoofed ownerId preserves server-controlled ownerId == userA.ID
	e.signedIn()
	userA, err := e.svc.Authenticate(ctx, configEmail, configPassword)
	if err != nil {
		t.Fatalf("auth userA: %v", err)
	}
	spoofBody := `{"id":"hc-a","name":"hc-a updated","kind":"general","stackId":"blank","authoringMode":"highcode","ownerId":"user-b","colorId":"green","elements":[]}`
	if r := e.apiCall(http.MethodPut, "/api/v1/projects/hc-a", spoofBody, sameOrigin); r.StatusCode != http.StatusOK {
		t.Fatalf("User A save with spoofed ownerId: %d", r.StatusCode)
	}
	savedA, err := projStore.ProjectByID(ctx, "hc-a")
	if err != nil || savedA.OwnerID != userA.ID {
		t.Fatalf("expected OwnerID=%q preserved, got %q (err=%v)", userA.ID, savedA.OwnerID, err)
	}

	// Owner A mints a restricted MCP token scoped ONLY to ["hc-a"]
	scopedTok, err := e.svc.CreateScopedMCPToken(ctx, userA.ID, []string{"hc-a"})
	if err != nil {
		t.Fatalf("CreateScopedMCPToken: %v", err)
	}

	callMCP := func(token, tool string, args map[string]any) (int, string) {
		payload, _ := json.Marshal(map[string]any{
			"jsonrpc": "2.0",
			"id":      1,
			"method":  "tools/call",
			"params":  map[string]any{"name": tool, "arguments": args},
		})
		r := e.apiCall(http.MethodPost, "/mcp", string(payload), map[string]string{
			"Accept":        "application/json, text/event-stream",
			"Authorization": "Bearer " + token,
		})
		return r.StatusCode, readBody(r)
	}

	// Scoped token succeeds on hc-a and is denied on hc-b (both source_* and project_* tools)
	if code, body := callMCP(scopedTok.Token, "source_list", map[string]any{"projectId": "hc-a"}); code != http.StatusOK || json.Valid([]byte(body)) && containsError(body) {
		t.Fatalf("scoped token on hc-a failed: code=%d body=%s", code, body)
	}
	for _, tc := range []struct {
		tool string
		args map[string]any
	}{
		{"source_list", map[string]any{"projectId": "hc-b"}},
		{"project_get_outline", map[string]any{"projectId": "hc-b"}},
		{"project_update_settings", map[string]any{"projectId": "hc-b", "name": "Hijacked"}},
		{"project_delete", map[string]any{"projectId": "hc-b", "confirm": true}},
		{"project_create", map[string]any{"id": "hc-c", "name": "hc-c", "kind": "general", "stackId": "blank", "authoringMode": "highcode"}},
	} {
		if _, body := callMCP(scopedTok.Token, tc.tool, tc.args); !containsError(body) {
			t.Fatalf("expected scoped token denial on %s, got body=%s", tc.tool, body)
		}
	}

	// User B's owner-wide MCP token is denied on User A's hc-a
	tokBMCP, err := e.svc.EnsureActiveMCPToken(ctx, userB.ID)
	if err != nil {
		t.Fatalf("EnsureActiveMCPToken userB: %v", err)
	}
	if _, body := callMCP(tokBMCP.Token, "source_read", map[string]any{"projectId": "hc-a", "path": "README.md"}); !containsError(body) {
		t.Fatalf("expected User B MCP token denial on User A project, got body=%s", body)
	}
	_ = domain.ValidProjectID
}

func containsError(body string) bool {
	var parsed map[string]any
	if err := json.Unmarshal([]byte(body), &parsed); err != nil {
		return false
	}
	if _, hasErr := parsed["error"]; hasErr {
		return true
	}
	if res, ok := parsed["result"].(map[string]any); ok {
		if isErr, _ := res["isError"].(bool); isErr {
			return true
		}
	}
	return false
}
