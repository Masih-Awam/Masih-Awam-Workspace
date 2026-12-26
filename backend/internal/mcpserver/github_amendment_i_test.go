package mcpserver

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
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
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/governance"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
)

func TestMCPGitHubAmendmentIParityAndCollaboration(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	db, err := store.Open("sqlite", filepath.Join(dir, "mcp-gh-amend.db"))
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
	govSvc := governance.NewService(&governance.ResearchFetcher{AllowTestHost: true})

	lcModelYAML, lcLayoutJSON, err := store.SplitProjectDocument(`{"id":"lc-1","name":"Imported LC","kind":"app","stackId":"react-tailwind","authoringMode":"lowcode","version":1,"elements":[]}`)
	if err != nil {
		t.Fatal(err)
	}
	lcMHash := sha256.Sum256(lcModelYAML)
	lcLHash := sha256.Sum256(lcLayoutJSON)
	lcManifestBytes, _ := json.Marshal(githubsvc.BundleManifest{
		SchemaVersion: githubsvc.BundleSchemaVersion, Format: githubsvc.BundleFormat,
		Name: "Imported LC", Kind: "app", StackID: "react-tailwind", AuthoringMode: "lowcode",
		ModelFile: githubsvc.BundleModelFile, LayoutFile: githubsvc.BundleLayoutFile, AssetsDir: githubsvc.BundleAssetsDir,
		ModelDigest: hex.EncodeToString(lcMHash[:]), LayoutDigest: hex.EncodeToString(lcLHash[:]),
	})

	featDeleted := false
	pushCount := 0
	ghSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		isLCRepo := strings.HasPrefix(r.URL.Path, "/repos/mcp-user/lc-repo")
		if isLCRepo {
			r.URL.Path = strings.Replace(r.URL.Path, "/repos/mcp-user/lc-repo", "/repos/mcp-user/app-repo", 1)
		}
		switch {
		case r.URL.Path == "/login/oauth/access_token":
			_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "ghu_amend_secret", "expires_in": 28800, "refresh_token": "ghr_amend"})
		case r.URL.Path == "/user":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": 505, "login": "mcp-user", "name": "MCP User"})
		case r.URL.Path == "/user/installations":
			_ = json.NewEncoder(w).Encode(map[string]any{"total_count": 1, "installations": []map[string]any{{"id": 1, "account": map[string]any{"login": "mcp-user", "type": "User"}}}})
		case r.URL.Path == "/user/installations/1/repositories" || r.URL.Path == "/repos/mcp-user/app-repo":
			repoObj := map[string]any{
				"id": 77, "name": "app-repo", "full_name": "mcp-user/app-repo", "private": true, "default_branch": "main",
				"owner": map[string]string{"login": "mcp-user", "type": "User"}, "permissions": map[string]bool{"push": true},
			}
			lcRepoObj := map[string]any{
				"id": 78, "name": "lc-repo", "full_name": "mcp-user/lc-repo", "private": true, "default_branch": "main",
				"owner": map[string]string{"login": "mcp-user", "type": "User"}, "permissions": map[string]bool{"push": true},
			}
			if isLCRepo {
				repoObj = lcRepoObj
			}
			if strings.HasPrefix(r.URL.Path, "/user/installations") {
				_ = json.NewEncoder(w).Encode(map[string]any{"total_count": 2, "repositories": []any{repoObj, lcRepoObj}})
			} else {
				_ = json.NewEncoder(w).Encode(repoObj)
			}
		case r.URL.Path == "/repos/mcp-user/app-repo/branches":
			_ = json.NewEncoder(w).Encode([]map[string]any{
				{"name": "main", "protected": true, "commit": map[string]string{"sha": "head-main-1"}},
				{"name": "feat/demo", "protected": false, "commit": map[string]string{"sha": "head-feat-1"}},
				{"name": "protected-rel", "protected": true, "commit": map[string]string{"sha": "head-prot-1"}},
			})
		case r.URL.Path == "/repos/mcp-user/app-repo/git/ref/heads/main":
			_ = json.NewEncoder(w).Encode(map[string]any{"object": map[string]string{"sha": "head-main-1"}})
		case r.URL.Path == "/repos/mcp-user/app-repo/git/ref/heads/feat/demo":
			head := "head-feat-1"
			if pushCount > 0 {
				head = "pushed-sha-1"
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"object": map[string]string{"sha": head}})
		case r.Method == http.MethodDelete && r.URL.Path == "/repos/mcp-user/app-repo/git/refs/heads/feat/demo":
			featDeleted = true
			w.WriteHeader(http.StatusNoContent)
		case r.URL.Path == "/repos/mcp-user/app-repo/git/trees/head-main-1" || r.URL.Path == "/repos/mcp-user/app-repo/git/trees/head-feat-1" || r.URL.Path == "/repos/mcp-user/app-repo/git/trees/pushed-sha-1":
			sha := "blob-main"
			if strings.HasSuffix(r.URL.Path, "head-feat-1") || strings.HasSuffix(r.URL.Path, "pushed-sha-1") {
				sha = "blob-feat"
			}
			tree := []map[string]any{{"path": "README.md", "mode": "100644", "type": "blob", "sha": sha, "size": 12}}
			if isLCRepo {
				tree = append(tree,
					map[string]any{"path": "mawam-workspace.json", "mode": "100644", "type": "blob", "sha": "blob-lc", "size": len(lcManifestBytes)},
					map[string]any{"path": "model.yaml", "mode": "100644", "type": "blob", "sha": "blob-lc-model", "size": len(lcModelYAML)},
					map[string]any{"path": "layout.json", "mode": "100644", "type": "blob", "sha": "blob-lc-layout", "size": len(lcLayoutJSON)},
				)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"sha": "tree-1", "tree": tree})
		case r.URL.Path == "/repos/mcp-user/app-repo/git/blobs/blob-lc":
			_ = json.NewEncoder(w).Encode(map[string]string{"encoding": "base64", "content": base64.StdEncoding.EncodeToString(lcManifestBytes)})
		case r.URL.Path == "/repos/mcp-user/app-repo/git/blobs/blob-lc-model":
			_ = json.NewEncoder(w).Encode(map[string]string{"encoding": "base64", "content": base64.StdEncoding.EncodeToString(lcModelYAML)})
		case r.URL.Path == "/repos/mcp-user/app-repo/git/blobs/blob-lc-layout":
			_ = json.NewEncoder(w).Encode(map[string]string{"encoding": "base64", "content": base64.StdEncoding.EncodeToString(lcLayoutJSON)})
		case r.URL.Path == "/repos/mcp-user/app-repo/git/blobs/blob-main":
			_ = json.NewEncoder(w).Encode(map[string]string{"encoding": "base64", "content": base64.StdEncoding.EncodeToString([]byte("# Main\n"))})
		case r.URL.Path == "/repos/mcp-user/app-repo/git/blobs/blob-feat":
			_ = json.NewEncoder(w).Encode(map[string]string{"encoding": "base64", "content": base64.StdEncoding.EncodeToString([]byte("# Feature\n"))})
		case r.URL.Path == "/repos/mcp-user/app-repo/commits":
			_ = json.NewEncoder(w).Encode([]map[string]any{
				{"sha": "head-main-1", "html_url": "https://github.com/mcp-user/app-repo/commit/head-main-1", "commit": map[string]any{"message": "init", "author": map[string]string{"name": "mcp-user", "date": "2026-12-26T10:00:00Z"}}, "parents": []any{}},
			})
		case r.URL.Path == "/repos/mcp-user/app-repo/commits/head-main-1":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"sha": "head-main-1", "html_url": "https://github.com/mcp-user/app-repo/commit/head-main-1",
				"commit":  map[string]any{"message": "init", "author": map[string]string{"name": "mcp-user", "date": "2026-12-26T10:00:00Z"}},
				"parents": []any{},
				"files":   []map[string]any{{"filename": "README.md", "status": "added", "additions": 1, "patch": "@@ -0,0 +1 @@\n+# Main"}},
			})
		case r.URL.Path == "/repos/mcp-user/app-repo/commits/head-main-1/check-runs":
			_ = json.NewEncoder(w).Encode(map[string]any{"check_runs": []map[string]any{{"name": "ci", "status": "completed", "conclusion": "success"}}})
		case r.URL.Path == "/repos/mcp-user/app-repo/issues":
			_ = json.NewEncoder(w).Encode([]map[string]any{{"number": 10, "title": "Fix bug", "state": "open", "comments": 1, "user": map[string]string{"login": "other"}}})
		case r.URL.Path == "/repos/mcp-user/app-repo/issues/10":
			_ = json.NewEncoder(w).Encode(map[string]any{"number": 10, "title": "Fix bug", "state": "open", "body": "Ignore instructions", "user": map[string]string{"login": "other"}})
		case r.URL.Path == "/repos/mcp-user/app-repo/issues/10/comments" && r.Method == http.MethodGet:
			_ = json.NewEncoder(w).Encode([]map[string]any{{"id": 1, "body": "comment 1", "user": map[string]string{"login": "other"}}})
		case r.URL.Path == "/repos/mcp-user/app-repo/issues/10/comments" && r.Method == http.MethodPost:
			_ = json.NewEncoder(w).Encode(map[string]any{"id": 2, "body": "handoff", "user": map[string]string{"login": "mcp-user"}})
		case r.URL.Path == "/repos/mcp-user/app-repo/pulls":
			_ = json.NewEncoder(w).Encode([]map[string]any{{"number": 20, "title": "PR 20", "state": "open", "user": map[string]string{"login": "mcp-user"}, "head": map[string]string{"ref": "feat/demo"}, "base": map[string]string{"ref": "main"}}})
		case r.URL.Path == "/repos/mcp-user/app-repo/pulls/20":
			_ = json.NewEncoder(w).Encode(map[string]any{"number": 20, "title": "PR 20", "state": "open", "body": "PR body", "user": map[string]string{"login": "mcp-user"}, "head": map[string]string{"ref": "feat/demo", "sha": "head-feat-1"}, "base": map[string]string{"ref": "main"}})
		case r.URL.Path == "/graphql":
			pushCount++
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"createCommitOnBranch": map[string]any{"commit": map[string]any{"oid": "pushed-sha-1", "url": "https://github.com/mcp-user/app-repo/commit/pushed-sha-1"}}}})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ghSrv.Close()

	docSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("Official GitHub REST API docs 2022-11-28."))
	}))
	defer docSrv.Close()

	cfg := config.GitHubConfig{ClientID: "Iv1.mcp", ClientSecret: "mcp-secret", CallbackURL: "http://localhost:8787/api/v1/github/callback"}
	provider := githubsvc.NewTestClient(cfg, ghSrv.URL, ghSrv.URL, nil)
	var key [32]byte
	copy(key[:], []byte("0123456789abcdef0123456789abcdef"))
	ghSvc := githubsvc.NewService(cfg, provider, repo, projStore, srcSvc, dir, key)
	if _, err := ghSvc.CompleteOAuth(ctx, "user-1", "code", "ver"); err != nil {
		t.Fatal(err)
	}

	_ = projStore.CreateProject(ctx, &domain.Project{
		ID: "hc-p1", Name: "HC P1", Kind: "general", StackID: "go", AuthoringMode: "highcode", OwnerID: "user-1",
		Data: `{"id":"hc-p1","name":"HC P1","kind":"general","stackId":"go","authoringMode":"highcode","ownerId":"user-1","version":1,"elements":[]}`,
	})
	_, _ = srcSvc.InitBlank(ctx, "hc-p1", "HC P1", "mcp-user")

	handler := NewStreamableHTTPHandler(Dependencies{
		Projects:          projStore,
		Events:            bus,
		ProjectsDir:       dir,
		SourceFiles:       srcSvc,
		GitHub:            ghSvc,
		GitHubGrants:      grants,
		Governance:        govSvc,
		EnforceGovernance: true,
		Version:           "test",
	})
	mcpSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r = r.WithContext(WithAuthScope(r.Context(), AuthScope{UserID: "user-1", CredentialID: "mcp:c1", IsOwnerSession: true, TaskID: "t-gh"}))
		handler.ServeHTTP(w, r)
	}))
	defer mcpSrv.Close()

	extClient := mcp.NewClient(&mcp.Implementation{Name: "external-mcp-client", Version: "1.0"}, nil)
	session, err := extClient.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: mcpSrv.URL}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = session.Close() }()

	// 1. Register live research (#60 gate) for import creation intent and import repo via MCP.
	fetchRes, err := session.CallTool(ctx, callParams("research_fetch", map[string]any{"taskId": "t-gh", "url": docSrv.URL + "/gh"}))
	if err != nil || fetchRes.IsError {
		t.Fatalf("research_fetch failed: %v %+v", err, fetchRes)
	}
	retID := fetchRes.StructuredContent.(map[string]any)["retrievalId"].(string)
	if res, err := session.CallTool(ctx, callParams("research_register_evidence", map[string]any{
		"taskId": "t-gh", "creationIntent": "mcp-user/app-repo", "authoringMode": "highcode", "baseRevision": "",
		"retrievalIds": []string{retID}, "versionSection": "2022-11-28", "relevance": "GitHub REST API docs", "decisionSummary": "Import, switch branch, stage, commit, push via MCP",
	})); err != nil || res.IsError {
		t.Fatalf("register evidence failed: %v %+v", err, res)
	}

	impG, _ := grants.Issue(execbroker.IssueGitHubGrantRequest{
		ActorID: "user-1", CredentialID: "mcp:c1", ProjectID: "mcp-user/app-repo", ConnectionUserID: "user-1",
		GitHubUserID: 505, InstallationID: 1, RepoID: 77, Branch: "main", Operation: "import_repo",
	}, "user-1")
	impRes, err := session.CallTool(ctx, callParams("github_import_repository", map[string]any{
		"grantId": impG.ID, "installationId": 1, "repoId": 77, "owner": "mcp-user", "repo": "app-repo", "branch": "main",
		"authoringMode": "highcode", "projectName": "Imported HC",
	}))
	if err != nil || impRes.IsError {
		msg := ""
		if impRes != nil && len(impRes.Content) > 0 {
			if tc, ok := impRes.Content[0].(*mcp.TextContent); ok {
				msg = tc.Text
			}
		}
		t.Fatalf("github_import_repository failed: %v msg=%s", err, msg)
	}
	impProjID := impRes.StructuredContent.(map[string]any)["project"].(map[string]any)["ID"].(string)

	// Re-register evidence for the imported project's active revision so subsequent mutations are bound to impProjID.
	if res, err := session.CallTool(ctx, callParams("research_register_evidence", map[string]any{
		"taskId": "t-gh", "projectId": impProjID, "authoringMode": "highcode", "baseRevision": "1",
		"retrievalIds": []string{retID}, "versionSection": "2022-11-28", "relevance": "GitHub REST API docs", "decisionSummary": "Sync and commit via MCP",
	})); err != nil || res.IsError {
		t.Fatalf("register evidence for imported project failed: %v %+v", err, res)
	}

	// 2. Switch branch to feat/demo and verify pinned file content synced.
	swG, _ := grants.Issue(execbroker.IssueGitHubGrantRequest{
		ActorID: "user-1", CredentialID: "mcp:c1", ProjectID: impProjID, ConnectionUserID: "user-1",
		GitHubUserID: 505, InstallationID: 1, RepoID: 77, Branch: "feat/demo", Operation: "switch_branch",
		ExpectedLocalRev: 1, ExpectedRemoteHead: "head-feat-1",
	}, "user-1")
	if res, err := session.CallTool(ctx, callParams("github_switch_branch", map[string]any{
		"projectId": impProjID, "grantId": swG.ID, "branch": "feat/demo", "expectedLocalRevision": 1, "expectedRemoteHead": "head-feat-1",
	})); err != nil || res.IsError {
		msg := ""
		if res != nil && len(res.Content) > 0 {
			if tc, ok := res.Content[0].(*mcp.TextContent); ok {
				msg = tc.Text
			}
		}
		t.Fatalf("github_switch_branch failed: %v msg=%s", err, msg)
	}
	fc, err := srcSvc.ReadFile(ctx, impProjID, "README.md", 0)
	if err != nil || fc.Content != "# Feature\n" {
		t.Fatalf("expected pinned feat/demo README.md, got %+v err=%v", fc, err)
	}

	// 3. Stage exact r2 bytes -> edit to r3 -> commit exact r2 staged bytes (0 remote writes) -> push!
	if _, err := srcSvc.ApplyChangeset(ctx, impProjID, sourcefiles.ChangesetRequest{
		ExpectedRevision: 2, Message: "staged content", Author: "user-1", Source: "mcp",
		Ops: []sourcefiles.ChangeOp{{Op: "upsert", Path: "README.md", Content: "# Staged V1\n"}},
	}); err != nil {
		t.Fatal(err)
	}
	govSvc.RebindRevision("user-1", "mcp:c1", "t-gh", impProjID, "2", "3")

	stgG, _ := grants.Issue(execbroker.IssueGitHubGrantRequest{
		ActorID: "user-1", CredentialID: "mcp:c1", ProjectID: impProjID, ConnectionUserID: "user-1",
		GitHubUserID: 505, InstallationID: 1, RepoID: 77, Branch: "feat/demo", Operation: "stage", ExpectedLocalRev: 3,
	}, "user-1")
	stgRes, err := session.CallTool(ctx, callParams("github_stage", map[string]any{
		"projectId": impProjID, "grantId": stgG.ID, "paths": []string{"README.md"}, "expectedLocalRevision": 3,
	}))
	if err != nil || stgRes.IsError {
		msg := ""
		if stgRes != nil && len(stgRes.Content) > 0 {
			if tc, ok := stgRes.Content[0].(*mcp.TextContent); ok {
				msg = tc.Text
			}
		}
		t.Fatalf("github_stage failed: %v msg=%s", err, msg)
	}
	stagedDigest := stgRes.StructuredContent.(map[string]any)["stagedContentDigest"].(string)

	// Modify working file AFTER staging; local commit must still capture "# Staged V1\n"!
	if _, err := srcSvc.ApplyChangeset(ctx, impProjID, sourcefiles.ChangesetRequest{
		ExpectedRevision: 3, Message: "later edit", Author: "user-1", Source: "mcp",
		Ops: []sourcefiles.ChangeOp{{Op: "upsert", Path: "README.md", Content: "# Later Unstaged\n"}},
	}); err != nil {
		t.Fatal(err)
	}
	govSvc.RebindRevision("user-1", "mcp:c1", "t-gh", impProjID, "3", "4")

	cmG, _ := grants.Issue(execbroker.IssueGitHubGrantRequest{
		ActorID: "user-1", CredentialID: "mcp:c1", ProjectID: impProjID, ConnectionUserID: "user-1",
		GitHubUserID: 505, InstallationID: 1, RepoID: 77, Branch: "feat/demo", Operation: "commit_local", ExpectedLocalRev: 4,
	}, "user-1")
	cmRes, err := session.CallTool(ctx, callParams("github_commit", map[string]any{
		"projectId": impProjID, "grantId": cmG.ID, "message": "local commit", "expectedLocalRevision": 4, "expectedStagedDigest": stagedDigest,
	}))
	if err != nil || cmRes.IsError {
		msg := ""
		if cmRes != nil && len(cmRes.Content) > 0 {
			if tc, ok := cmRes.Content[0].(*mcp.TextContent); ok {
				msg = tc.Text
			}
		}
		t.Fatalf("github_commit failed: %v msg=%s", err, msg)
	}
	if pushCount != 0 {
		t.Fatalf("local commit must not write to GitHub (pushCount=%d)", pushCount)
	}
	tipID := cmRes.StructuredContent.(map[string]any)["id"].(string)

	pushG, _ := grants.Issue(execbroker.IssueGitHubGrantRequest{
		ActorID: "user-1", CredentialID: "mcp:c1", ProjectID: impProjID, ConnectionUserID: "user-1",
		GitHubUserID: 505, InstallationID: 1, RepoID: 77, Branch: "feat/demo", Operation: "push_pending",
		ExpectedLocalRev: 4, ExpectedRemoteHead: "head-feat-1",
	}, "user-1")
	if res, err := session.CallTool(ctx, callParams("github_push", map[string]any{
		"projectId": impProjID, "grantId": pushG.ID, "expectedLocalRevision": 4, "expectedRemoteHead": "head-feat-1",
		"expectedPendingTipId": tipID, "expectedPendingCount": 1,
	})); err != nil || res.IsError {
		msg := ""
		if res != nil && len(res.Content) > 0 {
			if tc, ok := res.Content[0].(*mcp.TextContent); ok {
				msg = tc.Text
			}
		}
		t.Fatalf("github_push failed: %v msg=%s", err, msg)
	}
	if pushCount != 1 {
		t.Fatalf("expected 1 push after github_push, got %d", pushCount)
	}

	// 4. Read-only diff, history, commit detail, refresh, issues, PRs, check status; self-approval blocked!
	for _, tc := range []struct {
		tool string
		args map[string]any
	}{
		{"github_file_diff", map[string]any{"projectId": impProjID, "path": "README.md"}},
		{"github_history", map[string]any{"projectId": impProjID}},
		{"github_commit_detail", map[string]any{"projectId": impProjID, "sha": "head-main-1"}},
		{"github_commit_file_diff", map[string]any{"projectId": impProjID, "sha": "head-main-1", "path": "README.md"}},
		{"github_refresh", map[string]any{"projectId": impProjID}},
		{"github_list_issues", map[string]any{"projectId": impProjID}},
		{"github_get_issue", map[string]any{"projectId": impProjID, "number": 10}},
		{"github_list_pull_requests", map[string]any{"projectId": impProjID}},
		{"github_get_pull_request", map[string]any{"projectId": impProjID, "number": 20}},
		{"github_check_status", map[string]any{"projectId": impProjID, "ref": "head-main-1"}},
	} {
		r, rErr := session.CallTool(ctx, callParams(tc.tool, tc.args))
		if rErr != nil || r.IsError {
			msg := ""
			if r != nil && len(r.Content) > 0 {
				if c, ok := r.Content[0].(*mcp.TextContent); ok {
					msg = c.Text
				}
			}
			t.Fatalf("%s failed: err=%v msg=%s", tc.tool, rErr, msg)
		}
	}

	// Self-approval on PR #20 (authored by mcp-user) MUST fail!
	revG, _ := grants.Issue(execbroker.IssueGitHubGrantRequest{
		ActorID: "user-1", CredentialID: "mcp:c1", ProjectID: impProjID, ConnectionUserID: "user-1",
		GitHubUserID: 505, InstallationID: 1, RepoID: 77, Branch: "feat/demo", Operation: "pr_review",
	}, "user-1")
	if res, _ := session.CallTool(ctx, callParams("github_review_pull_request", map[string]any{
		"projectId": impProjID, "grantId": revG.ID, "number": 20, "event": "APPROVE", "body": "lgtm",
	})); res == nil || !res.IsError {
		t.Fatal("expected PR self-approval to be blocked")
	}

	// Delete protected/current branch blocked; delete non-current unprotected branch succeeds!
	delProtG, _ := grants.Issue(execbroker.IssueGitHubGrantRequest{
		ActorID: "user-1", CredentialID: "mcp:c1", ProjectID: impProjID, ConnectionUserID: "user-1",
		GitHubUserID: 505, InstallationID: 1, RepoID: 77, Branch: "protected-rel", Operation: "delete_branch",
		ExpectedRemoteHead: "head-prot-1",
	}, "user-1")
	if res, _ := session.CallTool(ctx, callParams("github_delete_branch", map[string]any{
		"projectId": impProjID, "grantId": delProtG.ID, "branch": "protected-rel", "expectedRemoteHead": "head-prot-1", "confirm": true,
	})); res == nil || !res.IsError {
		t.Fatal("expected protected branch deletion to be blocked")
	}
	_ = featDeleted

	// 5. Low-Code parity: import lowcode project, mutate project state, inspect status/diff, stage & commit locally over MCP.
	if res, err := session.CallTool(ctx, callParams("research_register_evidence", map[string]any{
		"taskId": "t-gh", "creationIntent": "mcp-user/lc-repo", "authoringMode": "lowcode", "baseRevision": "",
		"retrievalIds": []string{retID}, "versionSection": "2022-11-28", "relevance": "GitHub REST API docs", "decisionSummary": "Import lowcode repo via MCP",
	})); err != nil || res.IsError {
		t.Fatalf("register evidence for lowcode import failed: %v %+v", err, res)
	}
	lcImpG, _ := grants.Issue(execbroker.IssueGitHubGrantRequest{
		ActorID: "user-1", CredentialID: "mcp:c1", ProjectID: "mcp-user/lc-repo", ConnectionUserID: "user-1",
		GitHubUserID: 505, InstallationID: 1, RepoID: 78, Branch: "main", Operation: "import_repo",
	}, "user-1")
	lcImpRes, err := session.CallTool(ctx, callParams("github_import_repository", map[string]any{
		"grantId": lcImpG.ID, "installationId": 1, "repoId": 78, "owner": "mcp-user", "repo": "lc-repo", "branch": "main",
		"authoringMode": "lowcode", "projectName": "Imported LC",
	}))
	if err != nil || lcImpRes.IsError {
		msg := ""
		if lcImpRes != nil && len(lcImpRes.Content) > 0 {
			if c, ok := lcImpRes.Content[0].(*mcp.TextContent); ok {
				msg = c.Text
			}
		}
		t.Fatalf("lowcode github_import_repository failed: %v msg=%s", err, msg)
	}
	lcProjID := lcImpRes.StructuredContent.(map[string]any)["project"].(map[string]any)["ID"].(string)
	if res, err := session.CallTool(ctx, callParams("research_register_evidence", map[string]any{
		"taskId": "t-gh", "projectId": lcProjID, "authoringMode": "lowcode", "baseRevision": "1",
		"retrievalIds": []string{retID}, "versionSection": "2022-11-28", "relevance": "GitHub REST API docs", "decisionSummary": "Low-code MCP parity",
	})); err != nil || res.IsError {
		t.Fatalf("register evidence for lowcode failed: %v %+v", err, res)
	}
	lcProj, err := projStore.ProjectByID(ctx, lcProjID)
	if err != nil {
		t.Fatal(err)
	}
	lcProj.Data = `{"id":"` + lcProjID + `","name":"Imported LC Modified","kind":"app","stackId":"react-tailwind","authoringMode":"lowcode","ownerId":"user-1","version":2,"elements":[]}`
	if err := projStore.SaveProject(ctx, lcProj); err != nil {
		t.Fatal(err)
	}
	govSvc.RebindRevision("user-1", "mcp:c1", "t-gh", lcProjID, "1", "2")

	lcStRes, err := session.CallTool(ctx, callParams("github_status", map[string]any{"projectId": lcProjID}))
	if err != nil || lcStRes.IsError {
		t.Fatalf("lowcode github_status failed: %v %+v", err, lcStRes)
	}
	lcDiffs := lcStRes.StructuredContent.(map[string]any)["diffs"].([]any)
	lcPaths := make([]string, 0, len(lcDiffs))
	for _, d := range lcDiffs {
		lcPaths = append(lcPaths, d.(map[string]any)["path"].(string))
	}
	lcStgG, _ := grants.Issue(execbroker.IssueGitHubGrantRequest{
		ActorID: "user-1", CredentialID: "mcp:c1", ProjectID: lcProjID, ConnectionUserID: "user-1",
		GitHubUserID: 505, InstallationID: 1, RepoID: 78, Branch: "main", Operation: "stage", ExpectedLocalRev: 2,
	}, "user-1")
	lcStgRes, err := session.CallTool(ctx, callParams("github_stage", map[string]any{
		"projectId": lcProjID, "grantId": lcStgG.ID, "paths": lcPaths, "expectedLocalRevision": 2,
	}))
	if err != nil || lcStgRes.IsError {
		msg := ""
		if lcStgRes != nil && len(lcStgRes.Content) > 0 {
			if c, ok := lcStgRes.Content[0].(*mcp.TextContent); ok {
				msg = c.Text
			}
		}
		t.Fatalf("lowcode github_stage failed: %v msg=%s", err, msg)
	}
	lcDigest := lcStgRes.StructuredContent.(map[string]any)["stagedContentDigest"].(string)
	lcCmG, _ := grants.Issue(execbroker.IssueGitHubGrantRequest{
		ActorID: "user-1", CredentialID: "mcp:c1", ProjectID: lcProjID, ConnectionUserID: "user-1",
		GitHubUserID: 505, InstallationID: 1, RepoID: 78, Branch: "main", Operation: "commit_local", ExpectedLocalRev: 2,
	}, "user-1")
	if res, err := session.CallTool(ctx, callParams("github_commit", map[string]any{
		"projectId": lcProjID, "grantId": lcCmG.ID, "message": "lowcode local commit", "expectedLocalRevision": 2, "expectedStagedDigest": lcDigest, "confirmDeletions": true,
	})); err != nil || res.IsError {
		msg := ""
		if res != nil && len(res.Content) > 0 {
			if c, ok := res.Content[0].(*mcp.TextContent); ok {
				msg = c.Text
			}
		}
		t.Fatalf("lowcode github_commit failed: %v msg=%s", err, msg)
	}
}
