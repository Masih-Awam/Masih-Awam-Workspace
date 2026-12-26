package httpapi_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/config"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/execbroker"
	githubsvc "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/github"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/governance"
	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/mcpserver"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/oidc"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
)

func TestGitHubAmendmentIOwnerGrantsHTTPAndStdioParity(t *testing.T) {
	ctx := context.Background()
	ghSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/login/oauth/access_token":
			_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "ghu_http_secret", "expires_in": 28800, "refresh_token": "ghr_http"})
		case r.URL.Path == "/user":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": 505, "login": "owner-gh", "name": "Owner GH"})
		case r.URL.Path == "/user/installations":
			_ = json.NewEncoder(w).Encode(map[string]any{"total_count": 1, "installations": []map[string]any{{"id": 1, "account": map[string]any{"login": "owner-gh", "type": "User"}}}})
		case r.URL.Path == "/user/installations/1/repositories" || r.URL.Path == "/repos/owner-gh/demo":
			repoObj := map[string]any{"id": 88, "name": "demo", "full_name": "owner-gh/demo", "private": true, "default_branch": "main", "owner": map[string]string{"login": "owner-gh", "type": "User"}, "permissions": map[string]bool{"push": true}}
			if strings.HasPrefix(r.URL.Path, "/user/installations") {
				_ = json.NewEncoder(w).Encode(map[string]any{"total_count": 1, "repositories": []any{repoObj}})
			} else {
				_ = json.NewEncoder(w).Encode(repoObj)
			}
		case r.URL.Path == "/repos/owner-gh/demo/git/ref/heads/main":
			_ = json.NewEncoder(w).Encode(map[string]any{"object": map[string]string{"sha": "head-main-1"}})
		case r.URL.Path == "/repos/owner-gh/demo/git/trees/head-main-1":
			_ = json.NewEncoder(w).Encode(map[string]any{"sha": "t1", "tree": []map[string]any{{"path": "README.md", "mode": "100644", "type": "blob", "sha": "b1", "size": 6}}})
		case r.URL.Path == "/repos/owner-gh/demo/git/blobs/b1":
			_ = json.NewEncoder(w).Encode(map[string]string{"encoding": "base64", "content": base64.StdEncoding.EncodeToString([]byte("# Hi\n"))})
		case r.URL.Path == "/repos/owner-gh/demo/issues/5/comments" && r.Method == http.MethodPost:
			_ = json.NewEncoder(w).Encode(map[string]any{"id": 12, "body": "owner grant comment", "user": map[string]string{"login": "owner-gh"}})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ghSrv.Close()

	docSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("GitHub REST API 2022-11-28 docs."))
	}))
	defer docSrv.Close()

	dir := t.TempDir()
	db, err := store.Open("sqlite", filepath.Join(dir, "http-amend.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close(db) })
	_ = store.Migrate(db)
	repo := store.NewRepo(db)
	keys, err := oidc.LoadKeys(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	projStore, _ := store.NewFileProjectStore(dir)
	bus := studio.NewEventBus()
	defer bus.Close()
	srcSvc := sourcefiles.NewService(dir, bus)
	govSvc := governance.NewService(&governance.ResearchFetcher{AllowTestHost: true})
	cfg := config.GitHubConfig{ClientID: "Iv1.h", ClientSecret: "h-sec", CallbackURL: "http://localhost/cb"}
	ghSvc := githubsvc.NewService(cfg, githubsvc.NewTestClient(cfg, ghSrv.URL, ghSrv.URL, nil), repo, projStore, srcSvc, dir, keys.GitHubSealKey())

	svc := oidc.NewService(repo, keys, oidc.DefaultOptions(issuer))
	app := httpapi.New(svc, httpapi.Options{
		LoginLimit:  1000,
		Projects:    projStore,
		Events:      bus,
		ProjectsDir: dir,
		Governance:  govSvc,
		GitHub:      ghSvc,
	})
	e := &env{t: t, app: app, jar: map[string]string{}, repo: repo, svc: svc}
	u := &domain.User{ID: "u-owner-1", Email: "owner@example.com", Name: "Owner"}
	if err := repo.CreateUser(ctx, u); err != nil {
		t.Fatal(err)
	}
	rawSess, _, err := svc.CreateSession(ctx, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	e.jar["mawam_session"] = rawSess
	if _, err := ghSvc.CompleteOAuth(ctx, u.ID, "code", "ver"); err != nil {
		t.Fatal(err)
	}

	// Import project & create a local change so staging has a diff.
	imp, err := ghSvc.ImportRepository(ctx, u.ID, githubsvc.ImportRepoRequest{
		InstallationID: 1, Owner: "owner-gh", Repo: "demo", Branch: "main", AuthoringMode: "highcode", ProjectName: "Demo",
	})
	if err != nil {
		t.Fatal(err)
	}
	pid := imp.Project.ID
	if _, err := srcSvc.ApplyChangeset(ctx, pid, sourcefiles.ChangesetRequest{
		ExpectedRevision: 1, Message: "local edit", Author: u.ID, Source: "human",
		Ops: []sourcefiles.ChangeOp{{Op: "upsert", Path: "README.md", Content: "# Local Edit\n"}},
	}); err != nil {
		t.Fatal(err)
	}

	// Mint owner MCP Bearer token via POST /api/v1/mcp/token.
	tokResp := e.apiCall(http.MethodPost, "/api/v1/mcp/token", "{}", nil)
	var tokOut struct {
		ID    string `json:"id"`
		Token string `json:"token"`
	}
	_ = json.Unmarshal([]byte(readBody(tokResp)), &tokOut)
	credID := "mcp:" + tokOut.ID

	// Register research under Bearer token + X-Mawam-Task-Id.
	bearerHdr := map[string]string{
		"Origin":          issuer,
		"Authorization":   "Bearer " + tokOut.Token,
		"X-Mawam-Task-Id": "task-http-1",
		"Accept":          "application/json, text/event-stream",
	}
	fPayload, _ := json.Marshal(map[string]any{"taskId": "task-http-1", "url": docSrv.URL + "/docs"})
	fResp := e.apiCall(http.MethodPost, "/api/v1/governance/research/fetch", string(fPayload), bearerHdr)
	var fOut struct {
		RetrievalID string `json:"retrievalId"`
	}
	_ = json.Unmarshal([]byte(readBody(fResp)), &fOut)
	ePayload, _ := json.Marshal(map[string]any{
		"taskId": "task-http-1", "projectId": pid, "authoringMode": "highcode", "baseRevision": "2",
		"retrievalIds": []string{fOut.RetrievalID}, "versionSection": "2022-11-28", "relevance": "GitHub REST", "decisionSummary": "Parity test",
	})
	if r := e.apiCall(http.MethodPost, "/api/v1/governance/research/evidence", string(ePayload), bearerHdr); r.StatusCode != http.StatusCreated {
		t.Fatalf("register evidence failed: %d %s", r.StatusCode, readBody(r))
	}

	// Issue issue_comment grant via OWNER-FACING REST endpoint!
	issueGrant := func(op string) string {
		gBody, _ := json.Marshal(map[string]any{"credentialId": credID, "operation": op})
		r := e.apiCall(http.MethodPost, "/api/v1/projects/"+pid+"/github/grants", string(gBody), map[string]string{"Origin": issuer})
		if r.StatusCode != http.StatusCreated {
			t.Fatalf("owner issueGitHubGrant(%s) failed: %d %s", op, r.StatusCode, readBody(r))
		}
		var out struct {
			ID string `json:"id"`
		}
		_ = json.Unmarshal([]byte(readBody(r)), &out)
		return out.ID
	}
	cmGrantID := issueGrant("issue_comment")

	callHTTPMCP := func(tool string, args map[string]any, hdrs map[string]string) bool {
		payload, _ := json.Marshal(map[string]any{
			"jsonrpc": "2.0", "id": 1, "method": "tools/call",
			"params": map[string]any{"name": tool, "arguments": args},
		})
		r := e.apiCall(http.MethodPost, "/mcp", string(payload), hdrs)
		var out map[string]any
		_ = json.Unmarshal([]byte(readBody(r)), &out)
		resMap, _ := out["result"].(map[string]any)
		isErr, _ := resMap["isError"].(bool)
		return r.StatusCode == http.StatusOK && resMap != nil && !isErr
	}

	// Negative: HTTP /mcp without X-Mawam-Task-Id MUST be blocked!
	if callHTTPMCP("github_comment_issue", map[string]any{
		"projectId": pid, "grantId": cmGrantID, "number": 5, "body": "owner grant comment",
	}, map[string]string{"Origin": issuer, "Authorization": "Bearer " + tokOut.Token, "Accept": "application/json, text/event-stream"}) {
		t.Fatal("expected HTTP /mcp github_comment_issue without X-Mawam-Task-Id to be blocked")
	}

	// Positive: HTTP /mcp with Bearer token + X-Mawam-Task-Id succeeds with owner-issued grant!
	if !callHTTPMCP("github_comment_issue", map[string]any{
		"projectId": pid, "grantId": cmGrantID, "number": 5, "body": "owner grant comment",
	}, bearerHdr) {
		t.Fatal("expected HTTP /mcp github_comment_issue with owner-issued grant to succeed")
	}

	// Revoked grant via owner REST endpoint MUST fail over stdio!
	revokedGrantID := issueGrant("stage")
	if r := e.apiCall(http.MethodPost, "/api/v1/projects/"+pid+"/github/grants/"+revokedGrantID+"/revoke", "{}", map[string]string{"Origin": issuer}); r.StatusCode != http.StatusOK {
		t.Fatalf("revoke grant failed: %d %s", r.StatusCode, readBody(r))
	}
	freshStageGrantID := issueGrant("stage")
	grants := execbroker.NewGitHubGrantStore(filepath.Join(dir, ".execbroker"))

	// Stdio parity session using the same authenticated user & credential & task scope.
	sCtx, sCancel := context.WithCancel(mcpserver.WithAuthScope(ctx, mcpserver.AuthScope{
		UserID: u.ID, CredentialID: credID, IsOwnerSession: true, TaskID: "task-http-1",
	}))
	defer sCancel()
	srvT, cliT := mcp.NewInMemoryTransports()
	stdioSrv := mcpserver.New(mcpserver.Dependencies{
		Projects: projStore, Events: bus, ProjectsDir: dir, SourceFiles: srcSvc,
		GitHub: ghSvc, GitHubGrants: grants, Governance: govSvc, EnforceGovernance: true, Version: "test",
	})
	go func() { _ = stdioSrv.Run(sCtx, srvT) }()
	stdioSess, err := mcp.NewClient(&mcp.Implementation{Name: "stdio-parity", Version: "1.0"}, nil).Connect(sCtx, cliT, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = stdioSess.Close() }()

	if res, _ := stdioSess.CallTool(ctx, &mcp.CallToolParams{
		Name: "github_stage", Arguments: map[string]any{"projectId": pid, "grantId": revokedGrantID, "paths": []string{"README.md"}, "expectedLocalRevision": 2},
	}); res == nil || !res.IsError {
		t.Fatal("expected revoked owner grant to fail over stdio")
	}
	if res, err := stdioSess.CallTool(ctx, &mcp.CallToolParams{
		Name: "github_stage", Arguments: map[string]any{"projectId": pid, "grantId": freshStageGrantID, "paths": []string{"README.md"}, "expectedLocalRevision": 2},
	}); err != nil || res.IsError {
		t.Fatalf("expected stdio github_stage with owner-issued grant to succeed, err=%v res=%+v", err, res)
	}
}

func TestGitHubRecoveryEndpointEndToEnd(t *testing.T) {
	ctx := context.Background()
	failGraphQL := false
	ghSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/login/oauth/access_token":
			_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "ghu_rec", "expires_in": 28800, "refresh_token": "ghr_rec"})
		case r.URL.Path == "/user":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": 505, "login": "owner-gh", "name": "Owner GH"})
		case r.URL.Path == "/user/installations":
			_ = json.NewEncoder(w).Encode(map[string]any{"total_count": 1, "installations": []map[string]any{{"id": 1, "account": map[string]any{"login": "owner-gh", "type": "User"}}}})
		case r.URL.Path == "/user/installations/1/repositories" || r.URL.Path == "/repos/owner-gh/demo":
			repoObj := map[string]any{"id": 88, "name": "demo", "full_name": "owner-gh/demo", "private": true, "default_branch": "main", "owner": map[string]string{"login": "owner-gh", "type": "User"}, "permissions": map[string]bool{"push": true}}
			if strings.HasPrefix(r.URL.Path, "/user/installations") {
				_ = json.NewEncoder(w).Encode(map[string]any{"total_count": 1, "repositories": []any{repoObj}})
			} else {
				_ = json.NewEncoder(w).Encode(repoObj)
			}
		case r.URL.Path == "/repos/owner-gh/demo/git/ref/heads/main":
			_ = json.NewEncoder(w).Encode(map[string]any{"object": map[string]string{"sha": "head-2"}})
		case r.URL.Path == "/repos/owner-gh/demo/git/trees/head-1":
			_ = json.NewEncoder(w).Encode(map[string]any{"sha": "t1", "tree": []map[string]any{{"path": "README.md", "mode": "100644", "type": "blob", "sha": "b1", "size": 5}}})
		case r.URL.Path == "/repos/owner-gh/demo/git/trees/head-2":
			_ = json.NewEncoder(w).Encode(map[string]any{"sha": "t2", "tree": []map[string]any{{"path": "README.md", "mode": "100644", "type": "blob", "sha": "b2", "size": 5}}})
		case r.URL.Path == "/repos/owner-gh/demo/git/blobs/b1":
			_ = json.NewEncoder(w).Encode(map[string]string{"encoding": "base64", "content": base64.StdEncoding.EncodeToString([]byte("# V1\n"))})
		case r.URL.Path == "/repos/owner-gh/demo/git/blobs/b2":
			_ = json.NewEncoder(w).Encode(map[string]string{"encoding": "base64", "content": base64.StdEncoding.EncodeToString([]byte("# V2\n"))})
		case r.URL.Path == "/repos/owner-gh/demo/commits/head-2":
			_ = json.NewEncoder(w).Encode(map[string]any{"sha": "head-2", "commit": map[string]any{"message": "v2"}, "parents": []map[string]string{{"sha": "head-1"}}})
		case r.URL.Path == "/graphql":
			if failGraphQL {
				w.WriteHeader(http.StatusBadGateway)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"createCommitOnBranch": map[string]any{"commit": map[string]any{"oid": "head-3"}}}})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ghSrv.Close()

	dir := t.TempDir()
	db, _ := store.Open("sqlite", filepath.Join(dir, "rec-http.db"))
	t.Cleanup(func() { _ = store.Close(db) })
	_ = store.Migrate(db)
	repo := store.NewRepo(db)
	keys, _ := oidc.LoadKeys(ctx, repo)
	projStore, _ := store.NewFileProjectStore(dir)
	bus := studio.NewEventBus()
	defer bus.Close()
	srcSvc := sourcefiles.NewService(dir, bus)
	cfg := config.GitHubConfig{ClientID: "Iv1.r", ClientSecret: "r-sec", CallbackURL: "http://localhost/cb"}
	ghSvc := githubsvc.NewService(cfg, githubsvc.NewTestClient(cfg, ghSrv.URL, ghSrv.URL, nil), repo, projStore, srcSvc, dir, keys.GitHubSealKey())
	svc := oidc.NewService(repo, keys, oidc.DefaultOptions(issuer))
	app := httpapi.New(svc, httpapi.Options{
		LoginLimit: 1000, Projects: projStore, Events: bus, ProjectsDir: dir, GitHub: ghSvc,
	})

	owner := &domain.User{ID: "u-rec-owner", Email: "recowner@example.com", Name: "Owner"}
	other := &domain.User{ID: "u-rec-other", Email: "recother@example.com", Name: "Other"}
	_ = repo.CreateUser(ctx, owner)
	_ = repo.CreateUser(ctx, other)
	ownerSess, _, _ := svc.CreateSession(ctx, owner.ID)
	otherSess, _, _ := svc.CreateSession(ctx, other.ID)
	eOwner := &env{t: t, app: app, jar: map[string]string{"mawam_session": ownerSess}, repo: repo, svc: svc}
	eOther := &env{t: t, app: app, jar: map[string]string{"mawam_session": otherSess}, repo: repo, svc: svc}

	if _, err := ghSvc.CompleteOAuth(ctx, owner.ID, "code", "ver"); err != nil {
		t.Fatal(err)
	}
	imp, err := ghSvc.ImportRepository(ctx, owner.ID, githubsvc.ImportRepoRequest{
		InstallationID: 1, Owner: "owner-gh", Repo: "demo", Branch: "main", AuthoringMode: "highcode", ProjectName: "RecDemo",
	})
	if err != nil {
		t.Fatal(err)
	}
	pid := imp.Project.ID

	// Trigger uncertain remote_pending journal via ambiguous GraphQL failure.
	failGraphQL = true
	if _, err := ghSvc.RevertCommitSafe(ctx, owner.ID, pid, "head-2", "head-2", "rev", 1, false, nil); err == nil {
		t.Fatal("expected ambiguous revert error")
	}
	failGraphQL = false

	// 1. Cross-user denial MUST reject recovery endpoint!
	if r := eOther.apiCall(http.MethodPost, "/api/v1/projects/"+pid+"/github/recovery/reconcile", `{"confirm":true,"confirmResolution":"confirm_remote_not_applied","expectedRemoteHead":"head-2"}`, map[string]string{"Origin": issuer}); r.StatusCode != http.StatusForbidden && r.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 403/404 for cross-user recovery attempt, got %d: %s", r.StatusCode, readBody(r))
	}

	// 1b. Automated agent credentials/contexts MUST be rejected (403 human_owner_required) even with confirm=true!
	tokResp := eOwner.apiCall(http.MethodPost, "/api/v1/mcp/token", "{}", nil)
	var tokOut struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal([]byte(readBody(tokResp)), &tokOut)
	recBody := `{"confirm":true,"confirmResolution":"confirm_remote_not_applied","expectedRemoteHead":"head-2"}`
	if r := eOwner.apiCall(http.MethodPost, "/api/v1/projects/"+pid+"/github/recovery/reconcile", recBody, map[string]string{
		"Origin":        issuer,
		"Authorization": "Bearer " + tokOut.Token,
	}); r.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for MCP Bearer token on recovery endpoint, got %d: %s", r.StatusCode, readBody(r))
	}
	if r := eOwner.apiCall(http.MethodPost, "/api/v1/projects/"+pid+"/github/recovery/reconcile", recBody, map[string]string{
		"Origin":          issuer,
		"X-Mawam-Agent":   "true",
		"X-Mawam-Task-Id": "t-agent",
	}); r.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for agent headers on recovery endpoint, got %d: %s", r.StatusCode, readBody(r))
	}

	// 2. Missing confirm=true MUST fail (400).
	if r := eOwner.apiCall(http.MethodPost, "/api/v1/projects/"+pid+"/github/recovery/reconcile", `{}`, map[string]string{"Origin": issuer}); r.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 when confirm=true omitted, got %d: %s", r.StatusCode, readBody(r))
	}

	// 3. Uncertain remote_pending without confirmResolution MUST stay blocked (409).
	if r := eOwner.apiCall(http.MethodPost, "/api/v1/projects/"+pid+"/github/recovery/reconcile", `{"confirm":true}`, map[string]string{"Origin": issuer}); r.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 for uncertain remote_pending without confirmResolution, got %d: %s", r.StatusCode, readBody(r))
	}

	// 4. Divergent local edit stays blocked (409) and preserves the edit!
	if _, err := srcSvc.ApplyChangeset(ctx, pid, sourcefiles.ChangesetRequest{
		ExpectedRevision: 1, Message: "local draft", Author: owner.ID, Source: "human",
		Ops: []sourcefiles.ChangeOp{{Op: "upsert", Path: "README.md", Content: "# Draft\n"}},
	}); err != nil {
		t.Fatal(err)
	}
	if r := eOwner.apiCall(http.MethodPost, "/api/v1/projects/"+pid+"/github/recovery/reconcile", `{"confirm":true,"confirmResolution":"confirm_remote_not_applied","expectedRemoteHead":"head-2"}`, map[string]string{"Origin": issuer}); r.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 preserving divergent local draft, got %d: %s", r.StatusCode, readBody(r))
	}
	if fc, err := srcSvc.ReadFile(ctx, pid, "README.md", 0); err != nil || fc.Content != "# Draft\n" {
		t.Fatalf("local draft was lost: %+v err=%v", fc, err)
	}

	// Restore local revision to original V2, then confirm remote_not_applied -> 200 & journal cleared!
	if _, err := srcSvc.Revert(ctx, pid, 1, 2, owner.ID, "human", "restore"); err != nil {
		t.Fatal(err)
	}
	if r := eOwner.apiCall(http.MethodPost, "/api/v1/projects/"+pid+"/github/recovery/reconcile", `{"confirm":true,"confirmResolution":"confirm_remote_not_applied","expectedRemoteHead":"head-2"}`, map[string]string{"Origin": issuer}); r.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on owner-confirmed recovery, got %d: %s", r.StatusCode, readBody(r))
	}
	if _, err := os.Stat(filepath.Join(dir, ".github-sync-journals", pid+".json")); !os.IsNotExist(err) {
		t.Fatalf("expected journal file removed after recovery, stat err=%v", err)
	}
	stRes := eOwner.apiCall(http.MethodGet, "/api/v1/projects/"+pid+"/github", "", nil)
	if stRes.StatusCode != http.StatusOK || strings.Contains(readBody(stRes), "recovery_required") {
		t.Fatalf("expected clean status after recovery, got %d: %s", stRes.StatusCode, readBody(stRes))
	}
}
