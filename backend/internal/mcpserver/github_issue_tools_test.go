package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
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

func TestMCPGitHubIssueLifecycleAndDevBranchTools(t *testing.T) {
	ctx := context.Background()
	var mu sync.Mutex
	branches := map[string]string{"main": "sha-main-1"}
	issues := map[int]map[string]any{}
	var comments []map[string]any
	nextIssue := 10

	ghSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/login/oauth/access_token":
			_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "ghu_1", "refresh_token": "ghr_1", "expires_in": 3600, "token_type": "bearer"})
		case r.Method == http.MethodGet && r.URL.Path == "/user":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": 101, "login": "alice", "name": "Alice"})
		case r.Method == http.MethodGet && r.URL.Path == "/user/installations/1/repositories":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"total_count":  1,
				"repositories": []map[string]any{{"id": 42, "name": "demo", "full_name": "alice/demo", "default_branch": "main", "owner": map[string]any{"login": "alice", "type": "User"}, "permissions": map[string]any{"push": true}}},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/repos/alice/demo":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": 42, "name": "demo", "full_name": "alice/demo", "default_branch": "main", "owner": map[string]any{"login": "alice", "type": "User"}, "permissions": map[string]any{"push": true}})
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/repos/alice/demo/git/ref/heads/"):
			br := strings.TrimPrefix(r.URL.Path, "/repos/alice/demo/git/ref/heads/")
			sha, ok := branches[br]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"ref": "refs/heads/" + br, "object": map[string]any{"sha": sha}})
		case r.Method == http.MethodPost && r.URL.Path == "/repos/alice/demo/git/refs":
			var b struct{ Ref, SHA string }
			_ = json.NewDecoder(r.Body).Decode(&b)
			br := strings.TrimPrefix(b.Ref, "refs/heads/")
			branches[br] = b.SHA
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]any{"ref": b.Ref, "object": map[string]any{"sha": b.SHA}})
		case r.Method == http.MethodPost && r.URL.Path == "/repos/alice/demo/issues":
			var b struct{ Title, Body string }
			_ = json.NewDecoder(r.Body).Decode(&b)
			nextIssue++
			it := map[string]any{"number": nextIssue, "title": b.Title, "body": b.Body, "state": "open", "comments": 0, "html_url": fmt.Sprintf("https://github.com/alice/demo/issues/%d", nextIssue), "user": map[string]any{"login": "alice"}}
			issues[nextIssue] = it
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(it)
		case r.Method == http.MethodGet && r.URL.Path == "/repos/alice/demo/issues/11":
			_ = json.NewEncoder(w).Encode(issues[11])
		case r.Method == http.MethodGet && r.URL.Path == "/repos/alice/demo/issues/11/comments":
			_ = json.NewEncoder(w).Encode(comments)
		case r.Method == http.MethodPost && r.URL.Path == "/repos/alice/demo/issues/11/comments":
			var b struct{ Body string }
			_ = json.NewDecoder(r.Body).Decode(&b)
			cm := map[string]any{"id": 1001, "body": b.Body, "user": map[string]any{"login": "alice"}, "created_at": "2026-12-27T00:00:00Z"}
			comments = append(comments, cm)
			issues[11]["comments"] = len(comments)
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(cm)
		case r.Method == http.MethodPatch && r.URL.Path == "/repos/alice/demo/issues/comments/1001":
			var b struct{ Body string }
			_ = json.NewDecoder(r.Body).Decode(&b)
			_ = json.NewEncoder(w).Encode(map[string]any{"id": 1001, "body": b.Body, "user": map[string]any{"login": "alice"}, "created_at": "2026-12-27T00:00:00Z"})
		case r.Method == http.MethodPatch && r.URL.Path == "/repos/alice/demo/issues/11":
			var b map[string]any
			_ = json.NewDecoder(r.Body).Decode(&b)
			for k, v := range b {
				switch k {
				case "labels":
					if arr, ok := v.([]any); ok {
						out := make([]map[string]any, 0, len(arr))
						for _, item := range arr {
							out = append(out, map[string]any{"name": fmt.Sprint(item)})
						}
						issues[11][k] = out
					}
				case "assignees":
					if arr, ok := v.([]any); ok {
						out := make([]map[string]any, 0, len(arr))
						for _, item := range arr {
							out = append(out, map[string]any{"login": fmt.Sprint(item)})
						}
						issues[11][k] = out
					}
				default:
					issues[11][k] = v
				}
			}
			_ = json.NewEncoder(w).Encode(issues[11])
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ghSrv.Close()

	docSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("Official GitHub REST API issues documentation."))
	}))
	defer docSrv.Close()

	dir := t.TempDir()
	db, err := store.Open("sqlite", filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close(db) })
	_ = store.Migrate(db)
	repo := store.NewRepo(db)
	projStore, _ := store.NewFileProjectStore(dir)
	bus := studio.NewEventBus()
	t.Cleanup(bus.Close)
	srcSvc := sourcefiles.NewService(dir, bus)
	cfg := config.GitHubConfig{ClientID: "Iv1.test", ClientSecret: "sec", AppSlug: "mawam", CallbackURL: "http://localhost/cb"}
	client := githubsvc.NewTestClient(cfg, ghSrv.URL, ghSrv.URL, nil)
	var key [32]byte
	copy(key[:], []byte("0123456789abcdef0123456789abcdef"))
	ghSvc := githubsvc.NewService(cfg, client, repo, projStore, srcSvc, dir, key)
	grants := execbroker.NewGitHubGrantStore(dir)
	gov := governance.NewService(&governance.ResearchFetcher{AllowTestHost: true})

	_ = projStore.CreateProject(ctx, &domain.Project{
		ID: "p-iss", OwnerID: "user-1", Name: "p-iss", Kind: "general", StackID: "go", AuthoringMode: "highcode",
		Data: `{"id":"p-iss","name":"p-iss","kind":"general","stackId":"go","authoringMode":"highcode","version":1,"elements":[]}`,
	})
	_, _ = srcSvc.InitBlank(ctx, "p-iss", "p-iss", "user-1")
	tx, _, _ := ghSvc.StartOAuth("user-1", "/")
	if _, err := ghSvc.CompleteOAuth(ctx, "user-1", "code-1", tx.Verifier); err != nil {
		t.Fatal(err)
	}
	// Use link grant to link p-iss.
	_ = repo.UpsertGitHubBinding(ctx, &domain.GitHubProjectBinding{
		ProjectID: "p-iss", UserID: "user-1", GitHubUserID: 101, InstallationID: 1, RepoID: 42,
		Owner: "alice", RepoName: "demo", FullName: "alice/demo", DefaultBranch: "main", Branch: "main",
	})

	deps := Dependencies{
		Projects: projStore, Events: bus, ProjectsDir: dir, SourceFiles: srcSvc,
		GitHub: ghSvc, GitHubGrants: grants, Governance: gov, EnforceGovernance: true, Version: "test",
	}
	authCtx := WithAuthScope(ctx, AuthScope{UserID: "user-1", CredentialID: "mcp:c1", IsOwnerSession: true, TaskID: "t-iss"})
	clientT, serverT := mcp.NewInMemoryTransports()
	srv := New(deps)
	go func() { _ = srv.Run(authCtx, serverT) }()
	c := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	sess, err := c.Connect(authCtx, clientT, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = sess.Close() }()

	// Register mandatory live research first.
	fRes, _ := sess.CallTool(authCtx, &mcp.CallToolParams{Name: "research_fetch", Arguments: map[string]any{"taskId": "t-iss", "url": docSrv.URL + "/issues"}})
	retID := fRes.StructuredContent.(map[string]any)["retrievalId"].(string)
	_, _ = sess.CallTool(authCtx, &mcp.CallToolParams{Name: "research_register_evidence", Arguments: map[string]any{
		"taskId": "t-iss", "projectId": "p-iss", "authoringMode": "highcode", "baseRevision": "1",
		"retrievalIds": []string{retID}, "versionSection": "REST 2022-11-28", "relevance": "GitHub issues API", "decisionSummary": "Manage issues",
	}})

	issueGrant := func(op string, br, base string, num int) string {
		g, gErr := grants.Issue(execbroker.IssueGitHubGrantRequest{
			ActorID: "user-1", CredentialID: "mcp:c1", ProjectID: "p-iss", ConnectionUserID: "user-1",
			GitHubUserID: 101, InstallationID: 1, RepoID: 42, Branch: br, BaseBranch: base, Operation: op, IssueNumber: num,
		}, "user-1")
		if gErr != nil {
			t.Fatal(gErr)
		}
		return g.ID
	}

	// 1. github_ensure_dev_branch creates dev/alice.
	dbRes, err := sess.CallTool(authCtx, &mcp.CallToolParams{
		Name:      "github_ensure_dev_branch",
		Arguments: map[string]any{"projectId": "p-iss", "grantId": issueGrant("ensure_dev_branch", "dev/alice", "main", 0), "baseBranch": "main"},
	})
	if err != nil || dbRes.IsError || dbRes.StructuredContent.(map[string]any)["branch"] != "dev/alice" {
		var msg string
		if dbRes != nil && len(dbRes.Content) > 0 {
			if tc, ok := dbRes.Content[0].(*mcp.TextContent); ok {
				msg = tc.Text
			}
		}
		t.Fatalf("github_ensure_dev_branch failed: err=%v msg=%s res=%+v", err, msg, dbRes)
	}

	// 2. github_create_issue -> github_update_issue -> github_close_issue -> github_reopen_issue.
	crRes, err := sess.CallTool(authCtx, &mcp.CallToolParams{
		Name:      "github_create_issue",
		Arguments: map[string]any{"projectId": "p-iss", "grantId": issueGrant("issue_create", "dev/alice", "", 0), "title": "MCP Issue"},
	})
	if err != nil || crRes.IsError {
		t.Fatalf("github_create_issue failed: err=%v res=%+v", err, crRes)
	}

	// Cross-issue grant (issue 99 != 11) must be denied.
	badRes, _ := sess.CallTool(authCtx, &mcp.CallToolParams{
		Name:      "github_close_issue",
		Arguments: map[string]any{"projectId": "p-iss", "grantId": issueGrant("issue_close", "dev/alice", "", 99), "number": 11},
	})
	if badRes == nil || !badRes.IsError {
		t.Fatalf("expected cross-issue grant denial, got %+v", badRes)
	}

	clRes, err := sess.CallTool(authCtx, &mcp.CallToolParams{
		Name:      "github_close_issue",
		Arguments: map[string]any{"projectId": "p-iss", "grantId": issueGrant("issue_close", "dev/alice", "", 11), "number": 11, "stateReason": "completed"},
	})
	if err != nil || clRes.IsError || clRes.StructuredContent.(map[string]any)["state"] != "closed" {
		t.Fatalf("github_close_issue failed: err=%v res=%+v", err, clRes)
	}

	roRes, err := sess.CallTool(authCtx, &mcp.CallToolParams{
		Name:      "github_reopen_issue",
		Arguments: map[string]any{"projectId": "p-iss", "grantId": issueGrant("issue_reopen", "dev/alice", "", 11), "number": 11},
	})
	if err != nil || roRes.IsError || roRes.StructuredContent.(map[string]any)["state"] != "open" {
		t.Fatalf("github_reopen_issue failed: err=%v res=%+v", err, roRes)
	}

	// 3. github_update_issue, github_comment_issue, github_edit_issue_comment, and github_get_issue.
	upRes, err := sess.CallTool(authCtx, &mcp.CallToolParams{
		Name: "github_update_issue",
		Arguments: map[string]any{
			"projectId": "p-iss", "grantId": issueGrant("issue_update", "dev/alice", "", 11),
			"number": 11, "title": "MCP Issue Updated", "body": "New body", "labels": []string{"bug"}, "assignees": []string{"alice"},
		},
	})
	if err != nil || upRes.IsError || upRes.StructuredContent.(map[string]any)["title"] != "MCP Issue Updated" {
		t.Fatalf("github_update_issue failed: err=%v res=%+v", err, upRes)
	}

	cmRes, err := sess.CallTool(authCtx, &mcp.CallToolParams{
		Name:      "github_comment_issue",
		Arguments: map[string]any{"projectId": "p-iss", "grantId": issueGrant("issue_comment", "dev/alice", "", 11), "number": 11, "body": "hello"},
	})
	if err != nil || cmRes.IsError {
		t.Fatalf("github_comment_issue failed: err=%v res=%+v", err, cmRes)
	}
	commentID := cmRes.StructuredContent.(map[string]any)["id"]

	edRes, err := sess.CallTool(authCtx, &mcp.CallToolParams{
		Name:      "github_edit_issue_comment",
		Arguments: map[string]any{"projectId": "p-iss", "grantId": issueGrant("issue_comment_edit", "dev/alice", "", 11), "number": 11, "commentId": commentID, "body": "edited"},
	})
	if err != nil || edRes.IsError || edRes.StructuredContent.(map[string]any)["body"] != "edited" {
		t.Fatalf("github_edit_issue_comment failed: err=%v res=%+v", err, edRes)
	}

	getRes, err := sess.CallTool(authCtx, &mcp.CallToolParams{
		Name:      "github_get_issue",
		Arguments: map[string]any{"projectId": "p-iss", "number": 11, "commentsOrder": "latest", "perPage": 10},
	})
	if err != nil || getRes.IsError {
		t.Fatalf("github_get_issue failed: err=%v res=%+v", err, getRes)
	}

	// Missing grantId on issue_update fails closed.
	noGrantRes, _ := sess.CallTool(authCtx, &mcp.CallToolParams{
		Name:      "github_update_issue",
		Arguments: map[string]any{"projectId": "p-iss", "grantId": "", "number": 11, "title": "Nope"},
	})
	if noGrantRes == nil || !noGrantRes.IsError {
		t.Fatalf("expected missing grantId rejection, got %+v", noGrantRes)
	}
}
