package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/config"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/execbroker"
	githubsvc "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/github"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
)

func TestMCPGitHubToolsScopedGrantsAndNegatives(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	db, err := store.Open("sqlite", filepath.Join(dir, "mcp-gh.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close(db) })
	_ = store.Migrate(db)
	repo := store.NewRepo(db)
	projStore, _ := store.NewFileProjectStore(dir)
	bus := studio.NewEventBus()
	defer bus.Close()
	srcSvc := sourcefiles.NewService(dir, bus)
	grants := execbroker.NewGitHubGrantStore(filepath.Join(dir, ".execbroker"))

	ghSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/login/oauth/access_token":
			_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "ghu_mcp_secret", "expires_in": 28800, "refresh_token": "ghr_mcp"})
		case "/user":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": 505, "login": "mcp-user", "name": "MCP User"})
		case "/repos/mcp-user/app-repo":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id": 77, "name": "app-repo", "full_name": "mcp-user/app-repo", "private": true, "default_branch": "main",
				"owner": map[string]string{"login": "mcp-user", "type": "User"}, "permissions": map[string]bool{"push": true},
			})
		case "/repos/mcp-user/app-repo/git/ref/heads/main":
			w.WriteHeader(http.StatusConflict)
			_ = json.NewEncoder(w).Encode(map[string]string{"message": "Git Repository is empty."})
		case "/repos/mcp-user/app-repo/contents/README.md":
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]any{"commit": map[string]string{"sha": "commit111", "html_url": "https://github.com/mcp-user/app-repo/commit/commit111"}})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ghSrv.Close()

	cfg := config.GitHubConfig{ClientID: "Iv1.mcp", ClientSecret: "mcp-secret", CallbackURL: "http://localhost:8787/api/v1/github/callback"}
	provider := githubsvc.NewTestClient(cfg, ghSrv.URL, ghSrv.URL, nil)
	var key [32]byte
	copy(key[:], []byte("0123456789abcdef0123456789abcdef"))
	ghSvc := githubsvc.NewService(cfg, provider, repo, projStore, srcSvc, dir, key)
	if _, err := ghSvc.CompleteOAuth(ctx, "user-1", "code", "ver"); err != nil {
		t.Fatal(err)
	}

	_ = projStore.CreateProject(ctx, &domain.Project{
		ID: "mcp-p1", Name: "MCP P1", Kind: "general", StackID: "go", AuthoringMode: "highcode", OwnerID: "user-1",
		Data: `{"id":"mcp-p1","name":"MCP P1","kind":"general","stackId":"go","authoringMode":"highcode","ownerId":"user-1","version":1,"elements":[]}`,
	})
	_, _ = srcSvc.InitBlank(ctx, "mcp-p1", "MCP P1", "mcp-user")

	handler := NewStreamableHTTPHandler(Dependencies{
		Projects:     projStore,
		Events:       bus,
		ProjectsDir:  dir,
		SourceFiles:  srcSvc,
		GitHub:       ghSvc,
		GitHubGrants: grants,
		Version:      "test",
	})

	callAs := func(userID, credID, tool string, args map[string]any) (bool, string) {
		body, _ := json.Marshal(map[string]any{
			"jsonrpc": "2.0",
			"id":      1,
			"method":  "tools/call",
			"params":  map[string]any{"name": tool, "arguments": args},
		})
		req := httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		req = req.WithContext(WithAuthScope(req.Context(), AuthScope{UserID: userID, CredentialID: credID, IsOwnerSession: true}))
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		raw := rec.Body.String()
		var parsed map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &parsed); err != nil {
			return false, raw
		}
		if _, hasErr := parsed["error"]; hasErr {
			return false, raw
		}
		if res, ok := parsed["result"].(map[string]any); ok {
			if isErr, _ := res["isError"].(bool); isErr {
				return false, raw
			}
		}
		return rec.Code == http.StatusOK, raw
	}

	// 1. Read tool works and does not leak raw GitHub token
	ok, out := callAs("user-1", "mcp:c1", "github_status", map[string]any{"projectId": "mcp-p1"})
	if !ok {
		t.Fatalf("github_status failed: %s", out)
	}
	if strings.Contains(out, "ghu_mcp_secret") {
		t.Fatal("raw GitHub token leaked in MCP github_status output")
	}

	// 2. Write without grant is denied; cross-account read is denied
	if ok, _ := callAs("user-2", "mcp:c2", "github_status", map[string]any{"projectId": "mcp-p1"}); ok {
		t.Fatal("expected cross-account github_status to be denied")
	}
	if ok, _ := callAs("user-1", "mcp:c1", "github_link_repository", map[string]any{
		"projectId": "mcp-p1", "grantId": "missing", "owner": "mcp-user", "repo": "app-repo", "branch": "main",
	}); ok {
		t.Fatal("expected github_link_repository without valid grant to fail")
	}

	// 3. Issue scoped grant and link + commit_push succeed
	linkGrant, err := grants.Issue(execbroker.IssueGitHubGrantRequest{
		ActorID: "user-1", CredentialID: "mcp:c1", ProjectID: "mcp-p1", ConnectionUserID: "user-1", Branch: "main", Operation: "link",
	}, "user-1")
	if err != nil {
		t.Fatal(err)
	}
	if ok, out := callAs("user-1", "mcp:c1", "github_link_repository", map[string]any{
		"projectId": "mcp-p1", "grantId": linkGrant.ID, "installationId": 1, "owner": "mcp-user", "repo": "app-repo", "branch": "main",
	}); !ok {
		t.Fatalf("github_link_repository with valid grant failed: %s", out)
	}

	pushGrant, _ := grants.Issue(execbroker.IssueGitHubGrantRequest{
		ActorID: "user-1", CredentialID: "mcp:c1", ProjectID: "mcp-p1", ConnectionUserID: "user-1",
		RepoID: 77, Branch: "main", Operation: "commit_push", ExpectedLocalRev: 1,
	}, "user-1")
	if ok, out := callAs("user-1", "mcp:c1", "github_commit_push", map[string]any{
		"projectId": "mcp-p1", "grantId": pushGrant.ID, "message": "init", "expectedLocalRevision": 1, "expectedRemoteHead": "",
	}); !ok {
		t.Fatalf("github_commit_push with valid grant failed: %s", out)
	}
}
