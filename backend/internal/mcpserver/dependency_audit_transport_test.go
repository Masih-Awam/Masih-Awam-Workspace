package mcpserver

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdeps"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
)

func TestMCPStdioAuditStartFailsClosedWhileStatusReadsPersistedAudit(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	projStore, err := store.NewFileProjectStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	proj, err := studio.CreateProjectDocument(studio.CreateProjectInput{
		ID: "hc-stdio-audit", Name: "HC Stdio Audit", Kind: "general", StackID: "blank", AuthoringMode: "highcode",
	})
	if err != nil {
		t.Fatal(err)
	}
	proj.OwnerID = "user-1"
	if err := projStore.CreateProject(ctx, proj); err != nil {
		t.Fatal(err)
	}
	srcSvc := sourcefiles.NewService(dir, nil)
	if _, err := srcSvc.InitBlank(ctx, proj.ID, proj.Name, "user-1@example.com"); err != nil {
		t.Fatal(err)
	}
	if _, err := srcSvc.ApplyChangeset(ctx, proj.ID, sourcefiles.ChangesetRequest{
		ExpectedRevision: 1, Message: "add package", Author: "user-1@example.com", Source: "http",
		Ops: []sourcefiles.ChangeOp{
			{Op: "upsert", Path: "package.json", Content: `{"name":"demo","dependencies":{"pkg-a":"^1.0.0"}}`},
			{Op: "upsert", Path: "package-lock.json", Content: `{"lockfileVersion":3,"packages":{"node_modules/pkg-a":{"version":"1.2.0","resolved":"https://registry.npmjs.org/pkg-a/-/pkg-a-1.2.0.tgz"}}}`},
		},
	}); err != nil {
		t.Fatal(err)
	}

	var queries atomic.Int32
	osvServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/querybatch" {
			http.NotFound(w, r)
			return
		}
		queries.Add(1)
		var body struct {
			Queries []json.RawMessage `json:"queries"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		results := make([]map[string]any, len(body.Queries))
		for i := range results {
			results[i] = map[string]any{}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"results": results})
	}))
	defer osvServer.Close()
	client := projectdeps.NewOSVClientWithBaseURL(osvServer.URL)

	// Seed a real persisted completed audit through the authenticated service path.
	mainSvc := projectdeps.NewService(srcSvc, dir, projectdeps.WithOSVClient(client))
	preview, err := mainSvc.PreviewAuditConsent(ctx, proj.ID, "highcode", 2, "", 1)
	if err != nil {
		t.Fatal(err)
	}
	consent, err := mainSvc.CreateAuditConsent(ctx, "user-1", proj.ID, "highcode", projectdeps.AuditConsentRequest{
		Revision: preview.Revision, Scope: preview.Scope, EligibleCount: preview.Eligible, ScopeDigest: preview.ScopeDigest,
	})
	if err != nil {
		t.Fatal(err)
	}
	started, err := mainSvc.StartAudit(ctx, "user-1", proj.ID, "highcode", projectdeps.AuditRequest{
		ConsentID: consent.ID, Revision: 2, Confirm: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	completed := false
	for time.Now().Before(deadline) {
		rec, getErr := mainSvc.GetAudit(proj.ID, started.ID)
		if getErr == nil && rec.Status != "scanning" {
			completed = rec.Status == "completed"
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !completed {
		t.Fatalf("seeded audit did not complete: %+v", started)
	}

	// Separate stdio service instance has no shared in-memory consent store; it must load persisted audits from disk.
	stdioSvc := projectdeps.NewService(srcSvc, dir, projectdeps.WithOSVClient(client))
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if rec, getErr := stdioSvc.GetAudit(proj.ID, started.ID); getErr == nil && rec.Status == "completed" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	stdioCtx, cancel := context.WithCancel(WithAuthScope(context.Background(), AuthScope{TaskID: "stdio-task"}))
	defer cancel()
	srvT, cliT := mcp.NewInMemoryTransports()
	srv := New(Dependencies{
		Projects: projStore, Events: studio.NewEventBus(), ProjectsDir: dir,
		SourceFiles: srcSvc, ProjectDeps: stdioSvc, Version: "test",
	})
	go func() { _ = srv.Run(stdioCtx, srvT) }()
	session, err := mcp.NewClient(&mcp.Implementation{Name: "stdio-boundary", Version: "1.0"}, nil).Connect(stdioCtx, cliT, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = session.Close() }()

	// Read-only status is available on local stdio for the persisted audit.
	statusRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "source_dependency_audit",
		Arguments: map[string]any{"projectId": proj.ID, "action": "status", "auditId": started.ID},
	})
	if err != nil || statusRes.IsError {
		t.Fatalf("stdio status should read persisted audit: err=%v res=%s", err, toolResultText(statusRes))
	}
	if text := toolResultText(statusRes); !strings.Contains(text, "completed") {
		t.Fatalf("stdio status did not return completed audit: %s", text)
	}

	// Local stdio has no authenticated user identity or shared consent store, so start must fail closed explicitly.
	for _, args := range []map[string]any{
		{"projectId": proj.ID, "action": "start", "revision": 2, "confirm": true},
		{"projectId": proj.ID, "action": "start", "consentId": consent.ID, "revision": 2, "confirm": true},
	} {
		res, callErr := session.CallTool(ctx, &mcp.CallToolParams{Name: "source_dependency_audit", Arguments: args})
		if callErr != nil && (res == nil || !res.IsError) {
			t.Fatalf("expected tool error result, got callErr=%v res=%+v", callErr, res)
		}
		if res != nil && !res.IsError {
			t.Fatalf("stdio start must fail closed, got success: %s", toolResultText(res))
		}
		if res != nil && !strings.Contains(toolResultText(res), "Local stdio MCP") {
			t.Fatalf("stdio denial must explain transport limitation, got: %s", toolResultText(res))
		}
	}
	if got := queries.Load(); got != 1 {
		t.Fatalf("stdio denied starts must not call OSV beyond seeded audit, got %d queries", got)
	}
}
