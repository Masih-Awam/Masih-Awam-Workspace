package mcpserver

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/governance"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/skills"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
)

func TestSkillsRouteMetadataOnlyAndReferences(t *testing.T) {
	cat, _, err := skills.LoadDefaultCatalog()
	if err != nil {
		t.Fatalf("LoadDefaultCatalog: %v", err)
	}

	landing, err := skills.Route(cat, skills.RouteInput{
		Task:          "Recreate https://linear.app/ Home 1:1 with GSAP and SVG",
		AuthoringMode: skills.ModeLowCode,
	})
	if err != nil {
		t.Fatalf("Route landing: %v", err)
	}
	for _, want := range []string{"svg-design-mastery", "art-direction-image-prompting", "gsap-motion", "accessibility-responsive-audit", "design-system-tokens", "visual-qa-self-review"} {
		if !slices.Contains(landing.RoutedSkills, want) {
			t.Fatalf("landing route missing %q: %v", want, landing.RoutedSkills)
		}
	}

	goCLI, err := skills.Route(cat, skills.RouteInput{
		Task:          "Build a Go CLI tool",
		AuthoringMode: skills.ModeHighCode,
	})
	if err != nil {
		t.Fatalf("Route highcode Go CLI: %v", err)
	}
	for _, want := range []string{"highcode-core", "highcode-checkout-handoff", "highcode-languages"} {
		if !slices.Contains(goCLI.RoutedSkills, want) {
			t.Fatalf("highcode Go CLI missing %q: %v", want, goCLI.RoutedSkills)
		}
	}
	if slices.Contains(goCLI.RoutedSkills, "anti-ai-slop") || slices.Contains(goCLI.RoutedSkills, "design-system-tokens") {
		t.Fatalf("highcode Go CLI should not force Low-Code visual core skills: %v", goCLI.RoutedSkills)
	}
}

func callParams(name string, args map[string]any) *mcp.CallToolParams {
	return &mcp.CallToolParams{Name: name, Arguments: args}
}

func TestGovernanceResearchEnforcementOverMCP(t *testing.T) {
	docSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("Official Go 1.27 specification: use clean packages and unit tests."))
	}))
	defer docSrv.Close()

	govSvc := governance.NewService(&governance.ResearchFetcher{AllowTestHost: true})
	memProjects := newMemStore()
	deps := Dependencies{
		Projects:          memProjects,
		Events:            studio.NewEventBus(),
		ProjectsDir:       t.TempDir(),
		Governance:        govSvc,
		EnforceGovernance: true,
		Version:           "test",
	}
	// Session without TaskID in AuthScope (simulates stdio without explicit task scope).
	noTaskSession := connectTestSession(t, deps)
	// Session with explicit TaskID in AuthScope (simulates authenticated HTTP/stdio with explicit task scope).
	sCtx, sCancel := context.WithCancel(WithAuthScope(context.Background(), AuthScope{
		UserID: "stdio-1", CredentialID: "stdio:1", IsOwnerSession: true, TaskID: "task-gov-1",
	}))
	t.Cleanup(sCancel)
	srvT, cliT := mcp.NewInMemoryTransports()
	go func() { _ = New(deps).Run(sCtx, srvT) }()
	session, err := mcp.NewClient(&mcp.Implementation{Name: "scoped-client", Version: "0.1.0"}, nil).Connect(sCtx, cliT, nil)
	if err != nil {
		t.Fatalf("scoped client connect: %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })
	ctx := context.Background()

	// 1. Read-only governance_policy, skills_list, and skills_get work without prior research.
	polRes, err := session.CallTool(ctx, callParams("governance_policy", map[string]any{}))
	if err != nil || polRes.IsError {
		t.Fatalf("governance_policy failed: err=%v res=%+v", err, polRes)
	}
	listRes, err := session.CallTool(ctx, callParams("skills_list", map[string]any{"authoringMode": "all"}))
	if err != nil || listRes.IsError {
		t.Fatalf("skills_list failed: err=%v res=%+v", err, listRes)
	}
	getRefRes, err := session.CallTool(ctx, callParams("skills_get", map[string]any{
		"name":      "masih-awam-workspace",
		"reference": "references/project-workflow.md",
	}))
	if err != nil || getRefRes.IsError {
		t.Fatalf("skills_get reference failed: err=%v res=%+v", err, getRefRes)
	}

	// 2. Mutation without research MUST fail closed.
	blockedCreate, err := session.CallTool(ctx, callParams("project_create", map[string]any{
		"id":      "gov-demo",
		"name":    "Gov Demo",
		"kind":    "frontend",
		"stackId": "react",
	}))
	if err == nil && (blockedCreate == nil || !blockedCreate.IsError) {
		t.Fatal("expected project_create without live research to be blocked")
	}

	// 3. Fetch live research -> register evidence -> project_create + mutation succeed!
	fetchRes, err := session.CallTool(ctx, callParams("research_fetch", map[string]any{
		"taskId": "task-gov-1",
		"url":    docSrv.URL + "/go-spec",
	}))
	if err != nil || fetchRes.IsError {
		t.Fatalf("research_fetch failed: err=%v res=%+v", err, fetchRes)
	}
	fetchMap := fetchRes.StructuredContent.(map[string]any)
	retID := fetchMap["retrievalId"].(string)
	if !strings.HasPrefix(retID, "ret-") {
		t.Fatalf("unexpected retrievalId: %q", retID)
	}

	regRes, err := session.CallTool(ctx, callParams("research_register_evidence", map[string]any{
		"taskId":          "task-gov-1",
		"creationIntent":  "gov-demo",
		"authoringMode":   "lowcode",
		"retrievalIds":    []string{retID},
		"versionSection":  "React 19",
		"relevance":       "Target stack docs",
		"decisionSummary": "Initialize React frontend project",
	}))
	if err != nil || regRes.IsError {
		t.Fatalf("research_register_evidence failed: err=%v res=%+v", err, regRes)
	}

	// Negative: stdio/MCP session WITHOUT explicit TaskID MUST still be blocked even after task-gov-1 registered evidence.
	if noTaskRes, nErr := noTaskSession.CallTool(ctx, callParams("project_create", map[string]any{
		"id":      "gov-demo",
		"name":    "Gov Demo",
		"kind":    "frontend",
		"stackId": "react",
	})); nErr == nil && (noTaskRes == nil || !noTaskRes.IsError) {
		t.Fatal("expected project_create without explicit TaskID in AuthScope to be blocked")
	}

	// Negative: scope mismatch (wrong creationIntent/mode) MUST be blocked.
	if badScopeRes, sErr := session.CallTool(ctx, callParams("project_create", map[string]any{
		"id":            "other-demo",
		"name":          "Other Demo",
		"kind":          "frontend",
		"stackId":       "react",
		"authoringMode": "highcode",
	})); sErr == nil && (badScopeRes == nil || !badScopeRes.IsError) {
		t.Fatal("expected project_create with mismatched scope to be blocked")
	}

	createRes, err := session.CallTool(ctx, callParams("project_create", map[string]any{
		"id":      "gov-demo",
		"name":    "Gov Demo",
		"kind":    "frontend",
		"stackId": "react",
	}))
	if err != nil || createRes.IsError {
		t.Fatalf("project_create after research failed: err=%v res=%+v", err, createRes)
	}
}
