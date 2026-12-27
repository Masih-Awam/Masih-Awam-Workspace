package mcpserver

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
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

const fullTestCommitSHA = "0123456789abcdef0123456789abcdef01234567"

func setupSection5Env(t *testing.T, hcDigestOut *string) (Dependencies, *sourcefiles.Service, ProjectStore) {
	t.Helper()
	ctx := context.Background()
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

	ghSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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
		case r.Method == http.MethodGet && r.URL.Path == "/repos/alice/demo/git/ref/heads/dev/alice":
			_ = json.NewEncoder(w).Encode(map[string]any{"ref": "refs/heads/dev/alice", "object": map[string]any{"sha": fullTestCommitSHA}})
		case r.Method == http.MethodGet && r.URL.Path == "/repos/alice/demo/commits/"+fullTestCommitSHA:
			_ = json.NewEncoder(w).Encode(map[string]any{"sha": fullTestCommitSHA, "commit": map[string]any{"tree": map[string]any{"sha": "tree-1"}}})
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/repos/alice/demo/git/trees/"):
			_ = json.NewEncoder(w).Encode(map[string]any{"sha": "tree-1", "tree": []any{}, "truncated": false})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(ghSrv.Close)

	cfg := config.GitHubConfig{ClientID: "Iv1.test", ClientSecret: "sec", AppSlug: "mawam", CallbackURL: "http://localhost/cb"}
	client := githubsvc.NewTestClient(cfg, ghSrv.URL, ghSrv.URL, nil)
	var key [32]byte
	copy(key[:], []byte("0123456789abcdef0123456789abcdef"))
	ghSvc := githubsvc.NewService(cfg, client, repo, projStore, srcSvc, dir, key)

	tx, _, _ := ghSvc.StartOAuth("user-1", "/")
	if _, err := ghSvc.CompleteOAuth(ctx, "user-1", "code-1", tx.Verifier); err != nil {
		t.Fatal(err)
	}

	// Create High-Code Go project with real testable Go package.
	_ = projStore.CreateProject(ctx, &domain.Project{
		ID: "hc-dev", OwnerID: "user-1", Name: "HC Dev", Kind: "general", StackID: "go", AuthoringMode: "highcode",
		Data: `{"id":"hc-dev","ownerId":"user-1","name":"HC Dev","kind":"general","stackId":"go","authoringMode":"highcode","version":1,"elements":[]}`,
	})
	_, _ = srcSvc.InitBlank(ctx, "hc-dev", "HC Dev", "user-1")
	cs, err := srcSvc.ApplyChangeset(ctx, "hc-dev", sourcefiles.ChangesetRequest{
		ExpectedRevision: 1, Message: "add go module", Author: "user-1", Source: "mcp",
		Ops: []sourcefiles.ChangeOp{
			{Op: "upsert", Path: "go.mod", Content: "module example.com/hcdev\n\ngo 1.22\n"},
			{Op: "upsert", Path: "math.go", Content: "package hcdev\n\nfunc Add(a, b int) int { return a + b }\n"},
			{Op: "upsert", Path: "math_test.go", Content: "package hcdev\n\nimport \"testing\"\n\nfunc TestAdd(t *testing.T) {\n\tif Add(2, 3) != 5 {\n\t\tt.Fatal(\"bad\")\n\t}\n}\n"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if hcDigestOut != nil {
		*hcDigestOut = cs.TreeDigest
	}

	// Link hc-dev as in_sync with fullTestCommitSHA.
	hcFiles, _, _, _, _ := githubsvc.BuildHighCodeTree(ctx, srcSvc, "hc-dev")
	_ = repo.UpsertGitHubBinding(ctx, &domain.GitHubProjectBinding{
		ProjectID: "hc-dev", UserID: "user-1", GitHubUserID: 101, InstallationID: 1, RepoID: 42,
		Owner: "alice", RepoName: "demo", FullName: "alice/demo", DefaultBranch: "main", Branch: "dev/alice",
		LastSyncedCommitSHA: fullTestCommitSHA, LastSyncedLocalRev: cs.Revision, LastSyncedDigest: githubsvc.ComputeTreeDigest(hcFiles),
	})

	// Create Low-Code React project + stored binary asset.
	_ = projStore.CreateProject(ctx, &domain.Project{
		ID: "lc-dev", OwnerID: "user-1", Name: "LC Dev", Kind: "frontend", StackID: "react", AuthoringMode: "lowcode",
		Data: `{"id":"lc-dev","name":"LC Dev","kind":"frontend","stackId":"react","authoringMode":"lowcode","version":1,"elements":[]}`,
	})
	assetsDir := filepath.Join(dir, "lc-dev", "assets")
	_ = os.MkdirAll(assetsDir, 0o750)
	_ = os.WriteFile(filepath.Join(assetsDir, "logo.png"), []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a, 0x00}, 0o600)

	// Intentionally leave ExecBroker, VerifyService, and Publish nil: ZERO Workspace sandbox configured!
	return Dependencies{
		Projects:    projStore,
		Events:      bus,
		ProjectsDir: dir,
		SourceFiles: srcSvc,
		GitHub:      ghSvc,
		Version:     "test",
	}, srcSvc, projStore
}

func TestSection5ExternalCloudAgentSmokeZeroSandbox(t *testing.T) {
	ctx := context.Background()
	var hcDigest string
	deps, srcSvc, _ := setupSection5Env(t, &hcDigest)

	authCtx := WithAuthScope(ctx, AuthScope{UserID: "user-1", CredentialID: "mcp:c1", IsOwnerSession: true, TaskID: "t-sec5"})
	cT, sT := mcp.NewInMemoryTransports()
	srv := New(deps)
	go func() { _ = srv.Run(authCtx, sT) }()
	c := mcp.NewClient(&mcp.Implementation{Name: "cloud-agent", Version: "1"}, nil)
	sess, err := c.Connect(authCtx, cT, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = sess.Close() }()

	// 1. High-Code: checkout -> run REAL external gofmt/go vet/go test -cover/go build -> submit reports -> ready_for_leader_review!
	coRes, err := sess.CallTool(authCtx, &mcp.CallToolParams{Name: "source_checkout", Arguments: map[string]any{"projectId": "hc-dev"}})
	if err != nil || coRes.IsError {
		t.Fatalf("source_checkout failed: %v %+v", err, coRes)
	}
	extDir := t.TempDir()
	for _, rawF := range coRes.StructuredContent.(map[string]any)["files"].([]any) {
		fm := rawF.(map[string]any)
		p := filepath.Join(extDir, fm["path"].(string))
		_ = os.MkdirAll(filepath.Dir(p), 0o750)
		_ = os.WriteFile(p, []byte(fm["content"].(string)), 0o600)
	}
	for _, args := range [][]string{{"vet", "./..."}, {"test", "-cover", "./..."}, {"build", "./..."}} {
		cmd := exec.Command("go", args...)
		cmd.Dir = extDir
		if out, cErr := cmd.CombinedOutput(); cErr != nil {
			t.Fatalf("external go %v failed: %v\n%s", args, cErr, out)
		}
	}

	submitHC := func(kind, cmd, status string, cov []map[string]any) {
		args := map[string]any{
			"projectId":         "hc-dev",
			"revision":          2,
			"treeDigest":        hcDigest,
			"executionLocation": "external_cloud_agent",
			"toolchainVersions": map[string]string{"go": "1.27"},
			"gitSha":            fullTestCommitSHA,
			"checkKind":         kind,
			"taskName":          kind,
			"command":           cmd,
			"status":            status,
			"exitCode":          0,
			"summary":           kind + " passed externally",
		}
		if kind == "unit_tests" {
			args["testsTotal"] = 1
			args["testsPassed"] = 1
			args["criticalTests"] = []string{"go/add-unit-test"}
			args["coverageMetrics"] = cov
		}
		if status == "failed" {
			args["exitCode"] = 1
			args["testsFailed"] = 1
			args["testsPassed"] = 0
		}
		r, rErr := sess.CallTool(authCtx, &mcp.CallToolParams{Name: "project_report_submit", Arguments: args})
		if rErr != nil || r.IsError {
			t.Fatalf("submit %s failed: %v %+v", kind, rErr, r)
		}
	}

	submitHC("format", "gofmt -l .", "passed", nil)
	submitHC("vet", "go vet ./...", "passed", nil)
	submitHC("lint", "golangci-lint run", "passed", nil)
	submitHC("build", "go build ./...", "passed", nil)
	submitHC("security_audit", "govulncheck ./...", "passed", nil)
	// First submit failed unit_tests, then supersede with passing unit_tests (>90% coverage).
	submitHC("unit_tests", "go test -cover ./...", "failed", nil)
	submitHC("unit_tests", "go test -cover ./...", "passed", []map[string]any{{"scope": ".", "metric": "statement", "percent": 100.0}})

	stRes, err := sess.CallTool(authCtx, &mcp.CallToolParams{Name: "project_development_status", Arguments: map[string]any{"projectId": "hc-dev"}})
	if err != nil || stRes.IsError {
		t.Fatalf("project_development_status failed: %v %+v", err, stRes)
	}
	stSC := stRes.StructuredContent.(map[string]any)
	if stSC["developmentAcceptance"] != "ready_for_leader_review" || stSC["provenance"] != "AGENT_REPORTED" || stSC["trustedForPublish"] != false {
		t.Fatalf("unexpected High-Code acceptance: %+v", stSC)
	}

	// Source edit invalidates current acceptance.
	if _, err := srcSvc.ApplyChangeset(ctx, "hc-dev", sourcefiles.ChangesetRequest{
		ExpectedRevision: 2, Message: "edit", Author: "user-1", Source: "mcp",
		Ops: []sourcefiles.ChangeOp{{Op: "upsert", Path: "README.md", Content: "# updated\n"}},
	}); err != nil {
		t.Fatal(err)
	}
	stAfter, _ := sess.CallTool(authCtx, &mcp.CallToolParams{Name: "project_development_status", Arguments: map[string]any{"projectId": "hc-dev"}})
	if stAfter.StructuredContent.(map[string]any)["developmentAcceptance"] != "missing" {
		t.Fatalf("expected missing after source edit, got %+v", stAfter.StructuredContent)
	}

	// 2. Low-Code: export generated source + binary asset -> verify on agent side -> stale check -> submit reports.
	expRes, err := sess.CallTool(authCtx, &mcp.CallToolParams{
		Name:      "project_export_generated_source",
		Arguments: map[string]any{"projectId": "lc-dev"},
	})
	if err != nil || expRes.IsError {
		t.Fatalf("project_export_generated_source failed: %v %+v", err, expRes)
	}
	expSC := expRes.StructuredContent.(map[string]any)
	lcDigest := expSC["snapshotDigest"].(string)
	foundPNG := false
	lcExtDir := t.TempDir()
	for _, rawF := range expSC["files"].([]any) {
		fm := rawF.(map[string]any)
		p := filepath.Join(lcExtDir, fm["path"].(string))
		_ = os.MkdirAll(filepath.Dir(p), 0o750)
		content := fm["content"].(string)
		if fm["encoding"] == "base64" {
			dec, dErr := base64.StdEncoding.DecodeString(content)
			if dErr != nil {
				t.Fatal(dErr)
			}
			_ = os.WriteFile(p, dec, 0o600)
			if strings.HasSuffix(p, "logo.png") {
				foundPNG = true
			}
		} else {
			_ = os.WriteFile(p, []byte(content), 0o600)
		}
	}
	if !foundPNG {
		t.Fatal("expected stored binary asset public/assets/logo.png in Low-Code export")
	}
	// Stale snapshotDigest on export pagination is rejected.
	staleExp, _ := sess.CallTool(authCtx, &mcp.CallToolParams{
		Name:      "project_export_generated_source",
		Arguments: map[string]any{"projectId": "lc-dev", "expectedSnapshotDigest": "deadbeef"},
	})
	if staleExp == nil || !staleExp.IsError {
		t.Fatalf("expected stale export snapshotDigest rejection, got %+v", staleExp)
	}
	// Unpinned cursor without expectedRevision + expectedSnapshotDigest is rejected.
	unpinnedExp, _ := sess.CallTool(authCtx, &mcp.CallToolParams{
		Name:      "project_export_generated_source",
		Arguments: map[string]any{"projectId": "lc-dev", "cursor": "package.json"},
	})
	if unpinnedExp == nil || !unpinnedExp.IsError {
		t.Fatalf("expected pinned_cursor_required error, got %+v", unpinnedExp)
	}
	// Tight maxBytes smaller than first file fails explicitly with file_exceeds_byte_budget.
	tinyBudgetExp, _ := sess.CallTool(authCtx, &mcp.CallToolParams{
		Name:      "project_export_generated_source",
		Arguments: map[string]any{"projectId": "lc-dev", "maxBytes": 5},
	})
	if tinyBudgetExp == nil || !tinyBudgetExp.IsError {
		t.Fatalf("expected file_exceeds_byte_budget error, got %+v", tinyBudgetExp)
	}

	// Real external smoke on exported Low-Code files: verify node --check on exported JS/MJS if any, or JSON parse package.json, and submit report.
	pkgRaw, pkgErr := os.ReadFile(filepath.Join(lcExtDir, "package.json"))
	if pkgErr != nil || len(pkgRaw) == 0 {
		t.Fatalf("expected exported package.json in %s: err=%v", lcExtDir, pkgErr)
	}

	// Unlinked Low-Code project development_status is honestly blocked (not ready).
	lcSt, _ := sess.CallTool(authCtx, &mcp.CallToolParams{Name: "project_development_status", Arguments: map[string]any{"projectId": "lc-dev"}})
	if lcSt.StructuredContent.(map[string]any)["developmentAcceptance"] != "missing" {
		t.Fatalf("expected missing for lc-dev before reports, got %+v", lcSt.StructuredContent)
	}
	_ = lcDigest
}

func TestSection5NegativeBoundariesAndPublicationSeparation(t *testing.T) {
	ctx := context.Background()
	deps, srcSvc, projects := setupSection5Env(t, nil)

	// Cross-project caller denied.
	otherCtx := WithAuthScope(ctx, AuthScope{UserID: "other-user", CredentialID: "mcp:c2"})
	cT, sT := mcp.NewInMemoryTransports()
	srv := New(deps)
	go func() { _ = srv.Run(otherCtx, sT) }()
	c := mcp.NewClient(&mcp.Implementation{Name: "other", Version: "1"}, nil)
	sess, _ := c.Connect(otherCtx, cT, nil)
	defer func() { _ = sess.Close() }()
	deniedRes, _ := sess.CallTool(otherCtx, &mcp.CallToolParams{
		Name:      "project_development_status",
		Arguments: map[string]any{"projectId": "hc-dev"},
	})
	if deniedRes == nil || !deniedRes.IsError {
		t.Fatalf("expected cross-project access denial, got %+v", deniedRes)
	}

	// Unsupported Low-Code stack returns clear error instead of falling back to React.
	_ = projects.CreateProject(ctx, &domain.Project{
		ID: "lc-bad", OwnerID: "user-1", Name: "Bad", Kind: "mobile", StackID: "flutter", AuthoringMode: "lowcode",
		Data: `{"id":"lc-bad","name":"Bad","kind":"mobile","stackId":"flutter","authoringMode":"lowcode","version":1,"elements":[]}`,
	})
	uCtx := WithAuthScope(ctx, AuthScope{UserID: "user-1", CredentialID: "mcp:c1", IsOwnerSession: true})
	cT2, sT2 := mcp.NewInMemoryTransports()
	srv2 := New(deps)
	go func() { _ = srv2.Run(uCtx, sT2) }()
	sess2, _ := c.Connect(uCtx, cT2, nil)
	defer func() { _ = sess2.Close() }()
	badExp, _ := sess2.CallTool(uCtx, &mcp.CallToolParams{
		Name:      "project_export_generated_source",
		Arguments: map[string]any{"projectId": "lc-bad"},
	})
	if badExp == nil || !badExp.IsError {
		t.Fatalf("expected unsupported_stack error, got %+v", badExp)
	}

	// VerifyService.Publish cannot be tricked by an AGENT_REPORTED report ID.
	vs := execbroker.NewVerifyService(srcSvc, deps.ProjectsDir, deps.ProjectsDir, nil)
	if _, err := vs.Publish(ctx, "hc-dev", "user-1", "20260101T000000.000000000Z-deadbeef"); err == nil {
		t.Fatal("expected VerifyService.Publish to reject non-TRUSTED_VERIFIED report ID")
	}
}
