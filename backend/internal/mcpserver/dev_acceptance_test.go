package mcpserver

import (
	"context"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/execbroker"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
)

func TestSection5AgentOwnedComputeBothModesZeroSandbox(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	projects := newMemStore()
	bus := studio.NewEventBus()
	t.Cleanup(bus.Close)
	srcSvc := sourcefiles.NewService(dir, bus)

	// Intentionally leave ExecBroker, VerifyService, and Publish nil: zero Workspace sandbox configured!
	deps := Dependencies{
		Projects:    projects,
		Events:      bus,
		ProjectsDir: dir,
		SourceFiles: srcSvc,
		Version:     "test",
	}

	_ = projects.CreateProject(ctx, &domain.Project{
		ID: "hc-dev", OwnerID: "user-1", Name: "HC Dev", Kind: "general", StackID: "go", AuthoringMode: "highcode",
		Data: `{"id":"hc-dev","name":"HC Dev","kind":"general","stackId":"go","authoringMode":"highcode","version":1,"elements":[]}`,
	})
	_, _ = srcSvc.InitBlank(ctx, "hc-dev", "HC Dev", "user-1")

	_ = projects.CreateProject(ctx, &domain.Project{
		ID: "lc-dev", OwnerID: "user-1", Name: "LC Dev", Kind: "frontend", StackID: "react", AuthoringMode: "lowcode",
		Data: `{"id":"lc-dev","name":"LC Dev","kind":"frontend","stackId":"react","authoringMode":"lowcode","version":1,"elements":[]}`,
	})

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

	// 1. High-Code: source_checkout -> agent-owned tests/lint -> project_report_submit -> project_development_status.
	coRes, err := sess.CallTool(authCtx, &mcp.CallToolParams{Name: "source_checkout", Arguments: map[string]any{"projectId": "hc-dev"}})
	if err != nil || coRes.IsError {
		t.Fatalf("source_checkout failed: %v %+v", err, coRes)
	}
	hcDigest := coRes.StructuredContent.(map[string]any)["treeDigest"].(string)

	repRes, err := sess.CallTool(authCtx, &mcp.CallToolParams{
		Name: "project_report_submit",
		Arguments: map[string]any{
			"projectId":         "hc-dev",
			"revision":          1,
			"treeDigest":        hcDigest,
			"executionLocation": "external_cloud_agent",
			"toolchainVersions": map[string]string{"go": "1.27"},
			"gitSha":            "abc123def",
			"checkKind":         "full_gate",
			"taskName":          "go-test-lint",
			"command":           "go test -race -cover ./...",
			"status":            "passed",
			"exitCode":          0,
			"testsTotal":        12,
			"testsPassed":       12,
			"coverageMetrics":   []map[string]any{{"scope": "pkg/core", "metric": "statement", "percent": 95.5}},
			"summary":           "All unit tests passed with >90% coverage and 0 warnings.",
		},
	})
	if err != nil || repRes.IsError {
		t.Fatalf("project_report_submit (High-Code) failed: %v %+v", err, repRes)
	}
	repSC := repRes.StructuredContent.(map[string]any)
	if repSC["provenance"] != "AGENT_REPORTED" || repSC["trustedForPublish"] != false {
		t.Fatalf("unexpected provenance/trust flags: %+v", repSC)
	}

	stRes, err := sess.CallTool(authCtx, &mcp.CallToolParams{
		Name:      "project_development_status",
		Arguments: map[string]any{"projectId": "hc-dev", "expectedGitSha": "abc123def"},
	})
	if err != nil || stRes.IsError {
		t.Fatalf("project_development_status (High-Code) failed: %v %+v", err, stRes)
	}
	stSC := stRes.StructuredContent.(map[string]any)
	if stSC["developmentAcceptance"] != "ready_for_leader_review" || stSC["provenance"] != "AGENT_REPORTED" || stSC["trustedForPublish"] != false {
		t.Fatalf("unexpected High-Code development status: %+v", stSC)
	}

	// Source change invalidates current acceptance while preserving historical report.
	if _, err := srcSvc.ApplyChangeset(ctx, "hc-dev", sourcefiles.ChangesetRequest{
		ExpectedRevision: 1, Message: "edit", Author: "user-1", Source: "mcp",
		Ops: []sourcefiles.ChangeOp{{Op: "upsert", Path: "main.go", Content: "package main\n"}},
	}); err != nil {
		t.Fatal(err)
	}
	stAfter, err := sess.CallTool(authCtx, &mcp.CallToolParams{
		Name:      "project_development_status",
		Arguments: map[string]any{"projectId": "hc-dev"},
	})
	if err != nil || stAfter.IsError {
		t.Fatal(err)
	}
	stAfterSC := stAfter.StructuredContent.(map[string]any)
	if stAfterSC["developmentAcceptance"] != "missing" {
		t.Fatalf("expected missing acceptance after source edit, got %+v", stAfterSC)
	}

	// 2. Low-Code: project_export_generated_source -> agent-owned checks -> project_report_submit -> project_development_status.
	expRes, err := sess.CallTool(authCtx, &mcp.CallToolParams{
		Name:      "project_export_generated_source",
		Arguments: map[string]any{"projectId": "lc-dev"},
	})
	if err != nil || expRes.IsError {
		t.Fatalf("project_export_generated_source failed: %v %+v", err, expRes)
	}
	expSC := expRes.StructuredContent.(map[string]any)
	lcDigest := expSC["snapshotDigest"].(string)
	if lcDigest == "" {
		t.Fatalf("missing snapshotDigest on Low-Code export: %+v", expSC)
	}

	lcRep, err := sess.CallTool(authCtx, &mcp.CallToolParams{
		Name: "project_report_submit",
		Arguments: map[string]any{
			"projectId":         "lc-dev",
			"revision":          1,
			"treeDigest":        lcDigest,
			"executionLocation": "external_cloud_agent",
			"taskName":          "vite-vitest-eslint",
			"command":           "npm run lint && npm test -- --coverage",
			"status":            "passed",
			"exitCode":          0,
			"testsTotal":        8,
			"testsPassed":       8,
			"coverageMetrics":   []map[string]any{{"scope": "src/App.tsx", "metric": "line", "percent": 94.0}},
			"summary":           "Generated Low-Code app passed lint, typecheck, and Vitest >90%.",
		},
	})
	if err != nil || lcRep.IsError {
		t.Fatalf("project_report_submit (Low-Code) failed: %v %+v", err, lcRep)
	}
	lcSt, err := sess.CallTool(authCtx, &mcp.CallToolParams{
		Name:      "project_development_status",
		Arguments: map[string]any{"projectId": "lc-dev"},
	})
	if err != nil || lcSt.IsError {
		t.Fatal(err)
	}
	if lcSt.StructuredContent.(map[string]any)["developmentAcceptance"] != "ready_for_leader_review" {
		t.Fatalf("expected Low-Code ready_for_leader_review, got %+v", lcSt.StructuredContent)
	}
}

func TestSection5NegativeBoundariesAndPublicationSeparation(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	projects := newMemStore()
	bus := studio.NewEventBus()
	t.Cleanup(bus.Close)
	srcSvc := sourcefiles.NewService(dir, bus)

	_ = projects.CreateProject(ctx, &domain.Project{
		ID: "hc-neg", OwnerID: "user-1", Name: "HC Neg", Kind: "general", StackID: "go", AuthoringMode: "highcode",
		Data: `{"id":"hc-neg","name":"HC Neg","kind":"general","stackId":"go","authoringMode":"highcode","version":1,"elements":[]}`,
	})
	tree, err := srcSvc.InitBlank(ctx, "hc-neg", "HC Neg", "user-1")
	if err != nil {
		t.Fatal(err)
	}

	// Exact 90.00% coverage must FAIL development acceptance.
	if _, err := srcSvc.SubmitReport(ctx, "hc-neg", "user-1", sourcefiles.AgentReportInput{
		Revision: tree.Revision, TreeDigest: tree.TreeDigest, TaskName: "cov-90",
		Status: "passed", ExitCode: 0, Summary: "exact 90",
		CoverageMetrics: []sourcefiles.ReportCoverageMetric{{Scope: "pkg/a", Metric: "statement", Percent: 90.0}},
	}); err != nil {
		t.Fatal(err)
	}
	reports, _ := srcSvc.ListReports(ctx, "hc-neg", 0, 10)
	st90 := sourcefiles.EvaluateDevelopmentAcceptance("hc-neg", "highcode", reports, tree.Revision, tree.TreeDigest, "")
	if st90.DevelopmentAcceptance != "failed" {
		t.Fatalf("expected exact 90.00%% coverage to fail, got %+v", st90)
	}

	// WarningsCount > 0 with status="passed" is rejected.
	if _, err := srcSvc.SubmitReport(ctx, "hc-neg", "user-1", sourcefiles.AgentReportInput{
		Revision: tree.Revision, TreeDigest: tree.TreeDigest, TaskName: "warn-pass",
		Status: "passed", ExitCode: 0, WarningsCount: 1, Summary: "has warnings",
	}); err == nil {
		t.Fatal("expected passed report with warningsCount=1 to be rejected")
	}

	// Stale revision/digest is rejected.
	if _, err := srcSvc.SubmitReport(ctx, "hc-neg", "user-1", sourcefiles.AgentReportInput{
		Revision: 99, TreeDigest: tree.TreeDigest, TaskName: "stale",
		Status: "passed", ExitCode: 0, Summary: "stale rev",
	}); err == nil {
		t.Fatal("expected stale revision report to be rejected")
	}

	// Cross-project caller is denied by MCP.
	deps := Dependencies{Projects: projects, Events: bus, ProjectsDir: dir, SourceFiles: srcSvc, Version: "test"}
	otherCtx := WithAuthScope(ctx, AuthScope{UserID: "other-user", CredentialID: "mcp:c2"})
	cT, sT := mcp.NewInMemoryTransports()
	srv := New(deps)
	go func() { _ = srv.Run(otherCtx, sT) }()
	c := mcp.NewClient(&mcp.Implementation{Name: "other", Version: "1"}, nil)
	sess, _ := c.Connect(otherCtx, cT, nil)
	defer func() { _ = sess.Close() }()
	deniedRes, _ := sess.CallTool(otherCtx, &mcp.CallToolParams{
		Name:      "project_development_status",
		Arguments: map[string]any{"projectId": "hc-neg"},
	})
	if deniedRes == nil || !deniedRes.IsError {
		t.Fatalf("expected cross-project access denial, got %+v", deniedRes)
	}

	// VerifyService.Publish cannot be tricked by an AGENT_REPORTED report ID.
	vs := execbroker.NewVerifyService(srcSvc, dir, dir, nil)
	if _, err := vs.Publish(ctx, "hc-neg", "user-1", reports[0].ID); err == nil {
		t.Fatal("expected VerifyService.Publish to reject AGENT_REPORTED report ID")
	}
}
