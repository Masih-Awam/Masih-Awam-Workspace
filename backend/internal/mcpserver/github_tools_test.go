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

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/config"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/execbroker"
	githubsvc "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/github"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
)

func TestMCPGitHubToolsScopedGrantsAndExternalClient(t *testing.T) {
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
		case "/user/installations":
			_ = json.NewEncoder(w).Encode(map[string]any{"total_count": 1, "installations": []map[string]any{{"id": 1, "account": map[string]any{"login": "mcp-user", "type": "User"}}}})
		case "/user/installations/1/repositories", "/repos/mcp-user/app-repo":
			repoObj := map[string]any{
				"id": 77, "name": "app-repo", "full_name": "mcp-user/app-repo", "private": true, "default_branch": "main",
				"owner": map[string]string{"login": "mcp-user", "type": "User"}, "permissions": map[string]bool{"push": true},
			}
			if strings.HasPrefix(r.URL.Path, "/user/installations") {
				_ = json.NewEncoder(w).Encode(map[string]any{"total_count": 1, "repositories": []any{repoObj}})
			} else {
				_ = json.NewEncoder(w).Encode(repoObj)
			}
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

	// Test with an actual external HTTP MCP client over TCP (mcp.StreamableClientTransport)
	mcpSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r = r.WithContext(WithAuthScope(r.Context(), AuthScope{UserID: "user-1", CredentialID: "mcp:c1", IsOwnerSession: true}))
		handler.ServeHTTP(w, r)
	}))
	defer mcpSrv.Close()

	extClient := mcp.NewClient(&mcp.Implementation{Name: "external-mcp-client", Version: "1.0"}, nil)
	session, err := extClient.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: mcpSrv.URL}, nil)
	if err != nil {
		t.Fatalf("external MCP client connect failed: %v", err)
	}
	defer func() { _ = session.Close() }()

	// 1. Read tool works over real external MCP Streamable HTTP transport and never leaks token
	res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "github_status", Arguments: map[string]any{"projectId": "mcp-p1"}})
	if err != nil || res.IsError {
		t.Fatalf("github_status failed: %v %+v", err, res)
	}
	if strings.Contains(res.Content[0].(*mcp.TextContent).Text, "ghu_mcp_secret") {
		t.Fatal("raw GitHub token leaked in MCP github_status output")
	}

	// 2. Issue strictly bound grants and exercise link + commit_push via external MCP client
	linkGrant, err := grants.Issue(execbroker.IssueGitHubGrantRequest{
		ActorID: "user-1", CredentialID: "mcp:c1", ProjectID: "mcp-p1", ConnectionUserID: "user-1",
		GitHubUserID: 505, InstallationID: 1, RepoID: 77, Branch: "main", Operation: "link",
	}, "user-1")
	if err != nil {
		t.Fatal(err)
	}
	linkRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "github_link_repository",
		Arguments: map[string]any{
			"projectId": "mcp-p1", "grantId": linkGrant.ID, "installationId": 1, "repoId": 77,
			"owner": "mcp-user", "repo": "app-repo", "branch": "main",
		},
	})
	if err != nil || linkRes.IsError {
		t.Fatalf("github_link_repository failed: %v %+v", err, linkRes)
	}

	pushGrant, err := grants.Issue(execbroker.IssueGitHubGrantRequest{
		ActorID: "user-1", CredentialID: "mcp:c1", ProjectID: "mcp-p1", ConnectionUserID: "user-1",
		GitHubUserID: 505, InstallationID: 1, RepoID: 77, Branch: "main", Operation: "commit_push", ExpectedLocalRev: 1, ExpectEmptyRemote: true,
	}, "user-1")
	if err != nil {
		t.Fatal(err)
	}
	pushRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "github_commit_push",
		Arguments: map[string]any{
			"projectId": "mcp-p1", "grantId": pushGrant.ID, "message": "init",
			"expectedLocalRevision": 1, "expectedRemoteHead": "", "expectEmptyRemote": true,
		},
	})
	if err != nil || pushRes.IsError {
		t.Fatalf("github_commit_push failed: %v %+v", err, pushRes)
	}

	// Replay of consumed pushGrant must be denied inside the operation lock
	if replayRes, rErr := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "github_commit_push",
		Arguments: map[string]any{
			"projectId": "mcp-p1", "grantId": pushGrant.ID, "message": "replay",
			"expectedLocalRevision": 1, "expectedRemoteHead": "commit111",
		},
	}); rErr == nil && (replayRes == nil || !replayRes.IsError) {
		t.Fatal("expected replayed github_commit_push grant to be denied")
	}

	// Repo ID mismatch and Installation ID mismatch on github_link_repository must be denied inside the operation boundary
	_ = projStore.CreateProject(ctx, &domain.Project{
		ID: "mcp-p2", Name: "MCP P2", Kind: "general", StackID: "go", AuthoringMode: "highcode", OwnerID: "user-1",
		Data: `{"id":"mcp-p2","name":"MCP P2","kind":"general","stackId":"go","authoringMode":"highcode","ownerId":"user-1","version":1,"elements":[]}`,
	})
	badLinkGrant, _ := grants.Issue(execbroker.IssueGitHubGrantRequest{
		ActorID: "user-1", CredentialID: "mcp:c1", ProjectID: "mcp-p2", ConnectionUserID: "user-1",
		GitHubUserID: 505, InstallationID: 1, RepoID: 9999, Branch: "main", Operation: "link",
	}, "user-1")
	if badRes, bErr := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "github_link_repository",
		Arguments: map[string]any{
			"projectId": "mcp-p2", "grantId": badLinkGrant.ID, "installationId": 1, "repoId": 77,
			"owner": "mcp-user", "repo": "app-repo", "branch": "main",
		},
	}); bErr == nil && (badRes == nil || !badRes.IsError) {
		t.Fatal("expected repoId mismatch on github_link_repository to be denied")
	}
	badInstGrant, _ := grants.Issue(execbroker.IssueGitHubGrantRequest{
		ActorID: "user-1", CredentialID: "mcp:c1", ProjectID: "mcp-p2", ConnectionUserID: "user-1",
		GitHubUserID: 505, InstallationID: 999, RepoID: 77, Branch: "main", Operation: "link",
	}, "user-1")
	if badRes, bErr := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "github_link_repository",
		Arguments: map[string]any{
			"projectId": "mcp-p2", "grantId": badInstGrant.ID, "installationId": 1, "repoId": 77,
			"owner": "mcp-user", "repo": "app-repo", "branch": "main",
		},
	}); bErr == nil && (badRes == nil || !badRes.IsError) {
		t.Fatal("expected installationId mismatch on github_link_repository to be denied")
	}

	// 3. Restricted project-only token cannot call account-wide github_list_repositories
	callRestricted := func(tool string, args map[string]any) bool {
		body, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": tool, "arguments": args}})
		req := httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		req = req.WithContext(WithAuthScope(req.Context(), AuthScope{UserID: "user-1", CredentialID: "mcp:proj", Restricted: true, AllowedProjects: []string{"mcp-p1"}}))
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		var parsed map[string]any
		if json.Unmarshal(rec.Body.Bytes(), &parsed) != nil {
			return false
		}
		if resMap, ok := parsed["result"].(map[string]any); ok {
			isErr, _ := resMap["isError"].(bool)
			return !isErr
		}
		return false
	}
	if callRestricted("github_list_repositories", map[string]any{"installationId": 1}) {
		t.Fatal("expected restricted project token to be denied github_list_repositories")
	}

	// 4. MCP agents cannot self-assert owner confirmation flags or overwrite_local, and baseBranch is enforced
	for _, flag := range []string{"confirmSensitive", "confirmDeletions", "allowNonEmptyRemote"} {
		g, _ := grants.Issue(execbroker.IssueGitHubGrantRequest{
			ActorID: "user-1", CredentialID: "mcp:c1", ProjectID: "mcp-p1", ConnectionUserID: "user-1",
			GitHubUserID: 505, InstallationID: 1, RepoID: 77, Branch: "main", Operation: "commit_push", ExpectedLocalRev: 1, ExpectedRemoteHead: "commit111",
		}, "user-1")
		args := map[string]any{
			"projectId": "mcp-p1", "grantId": g.ID, "message": "override",
			"expectedLocalRevision": 1, "expectedRemoteHead": "commit111",
			flag: true,
		}
		if res, cErr := session.CallTool(ctx, &mcp.CallToolParams{Name: "github_commit_push", Arguments: args}); cErr == nil && (res == nil || !res.IsError) {
			t.Fatalf("expected MCP github_commit_push with %s=true to be denied", flag)
		}
	}
	pullGrant, _ := grants.Issue(execbroker.IssueGitHubGrantRequest{
		ActorID: "user-1", CredentialID: "mcp:c1", ProjectID: "mcp-p1", ConnectionUserID: "user-1",
		GitHubUserID: 505, InstallationID: 1, RepoID: 77, Branch: "main", Operation: "pull", ExpectedLocalRev: 1, ExpectedRemoteHead: "commit111",
	}, "user-1")
	if pullRes, pErr := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "github_pull",
		Arguments: map[string]any{
			"projectId": "mcp-p1", "grantId": pullGrant.ID,
			"expectedLocalRevision": 1, "expectedRemoteHead": "commit111", "resolution": "overwrite_local",
		},
	}); pErr == nil && (pullRes == nil || !pullRes.IsError) {
		t.Fatal("expected MCP github_pull with overwrite_local to be denied")
	}
	prGrant, _ := grants.Issue(execbroker.IssueGitHubGrantRequest{
		ActorID: "user-1", CredentialID: "mcp:c1", ProjectID: "mcp-p1", ConnectionUserID: "user-1",
		GitHubUserID: 505, InstallationID: 1, RepoID: 77, Branch: "main", BaseBranch: "main", Operation: "create_pr",
	}, "user-1")
	if prRes, prErr := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "github_create_pull_request",
		Arguments: map[string]any{
			"projectId": "mcp-p1", "grantId": prGrant.ID, "title": "Sneaky PR", "head": "main", "base": "production",
		},
	}); prErr == nil && (prRes == nil || !prRes.IsError) {
		t.Fatal("expected MCP github_create_pull_request with mismatched base branch to be denied")
	}
}
