package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/governance"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/mcpserver"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
)

func TestParseAndResolveMCPFlags(t *testing.T) {
	t.Setenv("MAWAM_TASK_ID", "env-task-1")

	f, err := parseMCPFlags([]string{"--projects-dir", "/tmp/my-projects"})
	if err != nil {
		t.Fatalf("parseMCPFlags failed: %v", err)
	}
	if f.projectsDir != "/tmp/my-projects" {
		t.Fatalf("unexpected projectsDir: %q", f.projectsDir)
	}
	if f.taskID != "env-task-1" {
		t.Fatalf("expected MAWAM_TASK_ID fallback, got %q", f.taskID)
	}

	f, err = parseMCPFlags([]string{"--task-id", "flag-task-2"})
	if err != nil {
		t.Fatalf("parseMCPFlags with --task-id failed: %v", err)
	}
	if f.taskID != "flag-task-2" {
		t.Fatalf("expected --task-id to override MAWAM_TASK_ID, got %q", f.taskID)
	}

	if _, err := parseMCPFlags([]string{"--unknown-flag"}); err == nil {
		t.Fatal("expected error for unknown flag")
	}

	if got := resolveMCPProjectsDir("/custom/dir"); got != "/custom/dir" {
		t.Fatalf("expected /custom/dir, got %q", got)
	}
	t.Setenv("PROJECTS_DIR", "/env/projects")
	if got := resolveMCPProjectsDir(""); got != "/env/projects" {
		t.Fatalf("expected /env/projects, got %q", got)
	}
}

func TestBuildMCPContext(t *testing.T) {
	if _, ok := mcpserver.AuthScopeFromContext(buildMCPContext(context.Background(), "   ")); ok {
		t.Fatal("expected no AuthScope when taskID is empty")
	}

	scope, ok := mcpserver.AuthScopeFromContext(buildMCPContext(context.Background(), " task-gov-1 "))
	if !ok {
		t.Fatal("expected AuthScope when taskID is set")
	}
	if scope.TaskID != "task-gov-1" || scope.UserID != "" || scope.CredentialID != "" || scope.IsOwnerSession || scope.Restricted {
		t.Fatalf("unexpected AuthScope: %+v", scope)
	}
}

func TestRunMCPWithContextCancelled(t *testing.T) {
	dir := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	// Cancelled context exits cleanly (either nil or context.Canceled depending on stdio read race).
	if err := runMCPWithContext(ctx, []string{"--projects-dir", dir}); err != nil && err != context.Canceled {
		t.Fatalf("unexpected error from runMCPWithContext: %v", err)
	}
}

func connectTestMCPCLI(t *testing.T, args []string, gov *governance.Service) *mcp.ClientSession {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	srvTransport, cliTransport := mcp.NewInMemoryTransports()
	errCh := make(chan error, 1)
	go func() {
		errCh <- runMCPWithOptions(ctx, args, gov, srvTransport)
	}()

	client := mcp.NewClient(&mcp.Implementation{Name: "cli-regression-client", Version: "1.0.0"}, nil)
	sess, err := client.Connect(ctx, cliTransport, nil)
	if err != nil {
		cancel()
		t.Fatalf("connect in-memory CLI MCP: %v", err)
	}
	t.Cleanup(func() {
		_ = sess.Close()
		cancel()
		if runErr := <-errCh; runErr != nil && !errors.Is(runErr, context.Canceled) {
			t.Fatalf("runMCPWithOptions exited with error: %v", runErr)
		}
	})
	return sess
}

func callCLITool(t *testing.T, sess *mcp.ClientSession, name string, args map[string]any) (map[string]any, string, bool) {
	t.Helper()
	res, err := sess.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		return nil, err.Error(), true
	}
	var text strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			text.WriteString(tc.Text)
		}
	}
	if res.IsError {
		return nil, text.String(), true
	}
	raw, err := json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatalf("marshal StructuredContent for %s: %v", name, err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("unmarshal StructuredContent for %s: %v", name, err)
	}
	return out, text.String(), false
}

func TestRunMCPCLIIdentityAndGovernance(t *testing.T) {
	dir := t.TempDir()
	docSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("Official Workspace CLI documentation."))
	}))
	t.Cleanup(docSrv.Close)

	ps, err := store.NewFileProjectStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	ownedProj, err := studio.CreateProjectDocument(studio.CreateProjectInput{
		ID: "owned-app", Name: "Owned App", Kind: "frontend", StackID: "react", FrameworkID: "react",
	})
	if err != nil {
		t.Fatal(err)
	}
	doc, err := studio.ParseDocument(ownedProj.Data)
	if err != nil {
		t.Fatal(err)
	}
	doc["ownerId"] = "owner-user-1"
	encoded, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	ownedProj.Data = string(encoded)
	ownedProj.OwnerID = "owner-user-1"
	if err := ps.CreateProject(context.Background(), ownedProj); err != nil {
		t.Fatal(err)
	}

	testGov := governance.NewService(&governance.ResearchFetcher{AllowTestHost: true})

	// 1. Existing owned project access & mutation via --task-id must succeed and preserve OwnerID.
	t.Setenv("MAWAM_TASK_ID", "")
	sess1 := connectTestMCPCLI(t, []string{"--projects-dir", dir, "--task-id", "cli-task-1"}, testGov)
	if _, msg, isErr := callCLITool(t, sess1, "project_get_outline", map[string]any{"projectId": "owned-app"}); isErr {
		t.Fatalf("project_get_outline on owned project failed: %s", msg)
	}
	fetch1, msg, isErr := callCLITool(t, sess1, "research_fetch", map[string]any{"taskId": "cli-task-1", "url": docSrv.URL + "/docs"})
	if isErr {
		t.Fatalf("research_fetch failed: %s", msg)
	}
	if _, msg, isErr := callCLITool(t, sess1, "research_register_evidence", map[string]any{
		"taskId": "cli-task-1", "projectId": "owned-app", "authoringMode": "lowcode", "baseRevision": "1",
		"retrievalIds": []string{fetch1["retrievalId"].(string)}, "versionSection": "React 19",
		"relevance": "CLI regression test", "decisionSummary": "Update tokens on owned project",
	}); isErr {
		t.Fatalf("research_register_evidence failed: %s", msg)
	}
	if _, msg, isErr := callCLITool(t, sess1, "ui_update_design_tokens", map[string]any{
		"projectId": "owned-app", "stylePreset": "shadcn",
		"colors": map[string]any{"primary": "#2563eb"}, "darkColors": map[string]any{"primary": "#60a5fa"},
	}); isErr {
		t.Fatalf("ui_update_design_tokens on owned project failed: %s", msg)
	}
	reloadedOwned, err := ps.ProjectByID(context.Background(), "owned-app")
	if err != nil {
		t.Fatal(err)
	}
	if reloadedOwned.OwnerID != "owner-user-1" {
		t.Fatalf("expected persisted OwnerID to remain owner-user-1, got %q", reloadedOwned.OwnerID)
	}

	// 2. Project creation via MAWAM_TASK_ID must leave OwnerID empty (not "stdio") and preserve authorization checks.
	t.Setenv("MAWAM_TASK_ID", "cli-env-task")
	sess2 := connectTestMCPCLI(t, []string{"--projects-dir", dir}, testGov)
	fetch2, msg, isErr := callCLITool(t, sess2, "research_fetch", map[string]any{"taskId": "cli-env-task", "url": docSrv.URL + "/create"})
	if isErr {
		t.Fatalf("research_fetch failed: %s", msg)
	}
	if _, msg, isErr := callCLITool(t, sess2, "research_register_evidence", map[string]any{
		"taskId": "cli-env-task", "creationIntent": "created-app", "authoringMode": "lowcode",
		"retrievalIds": []string{fetch2["retrievalId"].(string)}, "versionSection": "React 19",
		"relevance": "CLI creation test", "decisionSummary": "Create unowned local project",
	}); isErr {
		t.Fatalf("research_register_evidence failed: %s", msg)
	}
	if _, msg, isErr := callCLITool(t, sess2, "project_create", map[string]any{
		"id": "created-app", "name": "Created App", "kind": "frontend", "stackId": "react", "frameworkId": "react",
	}); isErr {
		t.Fatalf("project_create failed: %s", msg)
	}
	createdProj, err := ps.ProjectByID(context.Background(), "created-app")
	if err != nil {
		t.Fatal(err)
	}
	if createdProj.OwnerID != "" {
		t.Fatalf("expected stdio-created project OwnerID to be empty, got %q", createdProj.OwnerID)
	}
	if err := mcpserver.AuthorizeProject(mcpserver.WithAuthScope(context.Background(), mcpserver.AuthScope{UserID: "owner-user-1"}), createdProj); !errors.Is(err, mcpserver.ErrProjectAccessDenied) {
		t.Fatalf("expected unowned legacy project to fail closed for user-scoped MCP access, got: %v", err)
	}
	// The explicit local stdio trust lane (no remote user/credential) remains local-only.
	if err := mcpserver.AuthorizeProject(mcpserver.WithAuthScope(context.Background(), mcpserver.AuthScope{TaskID: "cli-env-task"}), createdProj); err != nil {
		t.Fatalf("expected local stdio trust lane to access local project, got: %v", err)
	}
	if err := mcpserver.AuthorizeProject(mcpserver.WithAuthScope(context.Background(), mcpserver.AuthScope{UserID: "other-user"}), reloadedOwned); !errors.Is(err, mcpserver.ErrProjectAccessDenied) {
		t.Fatalf("expected ErrProjectAccessDenied for non-owner on owned project, got: %v", err)
	}

	// 3. Missing task ID must block mutations and production default governance must enforce SSRF protection.
	t.Setenv("MAWAM_TASK_ID", "")
	sess3 := connectTestMCPCLI(t, []string{"--projects-dir", dir}, nil)
	if _, msg, isErr := callCLITool(t, sess3, "project_create", map[string]any{
		"id": "blocked-app", "name": "Blocked App", "kind": "frontend", "stackId": "react", "frameworkId": "react",
	}); !isErr || !strings.Contains(msg, "research_blocked") {
		t.Fatalf("expected research_blocked without task ID, got isErr=%v msg=%q", isErr, msg)
	}
	if _, msg, isErr := callCLITool(t, sess3, "research_fetch", map[string]any{
		"taskId": "ssrf-check", "url": docSrv.URL + "/ssrf",
	}); !isErr {
		t.Fatalf("expected SSRF protection to block loopback research_fetch, got success: %q", msg)
	}
}

func TestRunMCPStdioDependencyAuditStartFailsClosed(t *testing.T) {
	dir := t.TempDir()
	projStore, err := store.NewFileProjectStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	proj, err := studio.CreateProjectDocument(studio.CreateProjectInput{
		ID: "hc-stdio-cli", Name: "HC Stdio CLI", Kind: "general", StackID: "blank", AuthoringMode: "highcode",
	})
	if err != nil {
		t.Fatal(err)
	}
	proj.OwnerID = "owner-user-1"
	if err := projStore.CreateProject(ctx, proj); err != nil {
		t.Fatal(err)
	}
	src := sourcefiles.NewService(dir, nil)
	if _, err := src.InitBlank(ctx, proj.ID, proj.Name, "owner@example.com"); err != nil {
		t.Fatal(err)
	}
	if _, err := src.ApplyChangeset(ctx, proj.ID, sourcefiles.ChangesetRequest{
		ExpectedRevision: 1, Message: "add package", Author: "owner@example.com", Source: "http",
		Ops: []sourcefiles.ChangeOp{
			{Op: "upsert", Path: "package.json", Content: `{"name":"demo","dependencies":{"pkg-a":"^1.0.0"}}`},
			{Op: "upsert", Path: "package-lock.json", Content: `{"lockfileVersion":3,"packages":{"node_modules/pkg-a":{"version":"1.2.0","resolved":"https://registry.npmjs.org/pkg-a/-/pkg-a-1.2.0.tgz"}}}`},
		},
	}); err != nil {
		t.Fatal(err)
	}
	sess := connectTestMCPCLI(t, []string{"--projects-dir", dir, "--task-id", "cli-task-audit"}, nil)
	_, msg, isErr := callCLITool(t, sess, "source_dependency_audit", map[string]any{
		"projectId": proj.ID, "action": "start", "consentId": "consent_fake", "revision": 2, "confirm": true,
	})
	if !isErr || !strings.Contains(msg, "Local stdio MCP") {
		t.Fatalf("expected stdio start to fail closed with explicit transport limitation, got isErr=%v msg=%q", isErr, msg)
	}
}
