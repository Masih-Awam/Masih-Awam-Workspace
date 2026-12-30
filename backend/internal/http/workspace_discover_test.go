package httpapi_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
)

func TestIDEWorkspaceDiscoveryHTTP(t *testing.T) {
	dir := t.TempDir()
	projStore, err := store.NewFileProjectStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	e := newEnv(t, httpapi.Options{Projects: projStore, ProjectsDir: dir})
	e.signedIn()
	sameOrigin := map[string]string{"Origin": issuer}
	for _, p := range []struct{ id, mode, stack, kind string }{
		{"ws-hc", "highcode", "node_stdlib_api", "general"},
		{"ws-lc", "lowcode", "react", "frontend"},
	} {
		body, _ := json.Marshal(map[string]any{
			"id": p.id, "name": p.id, "kind": p.kind, "stackId": p.stack,
			"authoringMode": p.mode, "colorId": "blue", "elements": []any{},
		})
		if r := e.apiCall(http.MethodPost, "/api/v1/projects", string(body), sameOrigin); r.StatusCode != http.StatusCreated {
			t.Fatalf("create %s: %d %s", p.id, r.StatusCode, readBody(r))
		}
	}
	res := e.apiCall(http.MethodGet, "/api/v1/projects/ws-hc/ide/workspace", "", nil)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("GET /ide/workspace: %d %s", res.StatusCode, readBody(res))
	}
	var snap struct {
		ProjectID  string `json:"projectId"`
		Revision   int64  `json:"revision"`
		TreeDigest string `json:"treeDigest"`
		Project    struct {
			WorkspaceKind string `json:"workspaceKind"`
			Components    []struct {
				ID       string `json:"id"`
				Language string `json:"language"`
				Lockfile string `json:"lockfile"`
			} `json:"components"`
		} `json:"project"`
		Instructions struct {
			Agents []struct {
				Path   string `json:"path"`
				SHA256 string `json:"sha256"`
			} `json:"agents"`
			AuthorityOrder []string `json:"authorityOrder"`
		} `json:"instructions"`
	}
	if err := json.Unmarshal([]byte(readBody(res)), &snap); err != nil {
		t.Fatal(err)
	}
	if snap.ProjectID != "ws-hc" || snap.Revision < 1 || snap.TreeDigest == "" || snap.Project.WorkspaceKind != "npm_workspaces" || len(snap.Project.Components) != 1 || snap.Project.Components[0].ID != "apps/api" || snap.Project.Components[0].Lockfile != "package-lock.json" {
		t.Fatalf("unexpected workspace snapshot: %+v", snap)
	}
	if len(snap.Instructions.Agents) != 1 || snap.Instructions.Agents[0].Path != "AGENTS.md" || len(snap.Instructions.AuthorityOrder) == 0 {
		t.Fatalf("unexpected instruction discovery: %+v", snap.Instructions)
	}
	res2 := e.apiCall(http.MethodGet, "/api/v1/projects/ws-hc/ide/workspace?target=apps/api/src/features/health/health.mjs&component=apps/api", "", nil)
	if res2.StatusCode != http.StatusOK || !strings.Contains(readBody(res2), `"selected"`) {
		t.Fatalf("component/target discovery failed: %d %s", res2.StatusCode, readBody(res2))
	}
	if resBad := e.apiCall(http.MethodGet, "/api/v1/projects/ws-hc/ide/workspace?component=missing", "", nil); resBad.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for unknown component, got %d %s", resBad.StatusCode, readBody(resBad))
	}
	if resLC := e.apiCall(http.MethodGet, "/api/v1/projects/ws-lc/ide/workspace", "", nil); resLC.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for Low-Code workspace discovery, got %d", resLC.StatusCode)
	}
}
