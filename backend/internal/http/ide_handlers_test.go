package httpapi_test

import (
	"encoding/json"
	"net/http"
	"testing"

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
