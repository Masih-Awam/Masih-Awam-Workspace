package workspace_e2e_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/governance"
	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/mcpserver"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

type mcpTaskTransport struct {
	base   http.RoundTripper
	taskID string
}

func (m *mcpTaskTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if strings.HasPrefix(r.URL.Path, "/mcp") {
		r = r.Clone(r.Context())
		r.Header.Set("X-Mawam-Task-Id", m.taskID)
	}
	return m.base.RoundTrip(r)
}

func admitE2EProjectCreate(t *testing.T, env *parityEnv, pid, mode string) {
	t.Helper()
	fRes := mustCallTool(t, env.httpMCP, "research_fetch", map[string]any{"taskId": "e2e-parity-task", "url": env.docURL})
	mustCallTool(t, env.httpMCP, "research_register_evidence", map[string]any{
		"taskId": "e2e-parity-task", "creationIntent": pid, "authoringMode": mode,
		"retrievalIds": []string{fRes["retrievalId"].(string)}, "versionSection": "React 19",
		"relevance": "E2E parity docs", "decisionSummary": "E2E project creation",
	})
}

func admitE2EProjectRev(t *testing.T, sess *mcp.ClientSession, taskID, docURL, pid, mode, baseRev string) {
	t.Helper()
	fRes := mustCallTool(t, sess, "research_fetch", map[string]any{"taskId": taskID, "url": docURL})
	mustCallTool(t, sess, "research_register_evidence", map[string]any{
		"taskId": taskID, "projectId": pid, "authoringMode": mode, "baseRevision": baseRev,
		"retrievalIds": []string{fRes["retrievalId"].(string)}, "versionSection": "React 19",
		"relevance": "E2E parity docs", "decisionSummary": "E2E parity mutations",
	})
}

func admitCurrentE2EProject(t *testing.T, env *parityEnv, sess *mcp.ClientSession, pid string) {
	t.Helper()
	taskID := "e2e-parity-task"
	if sess == env.stdioMCP {
		taskID = "e2e-stdio-task"
	}
	outline := mustCallTool(t, sess, "project_get_outline", map[string]any{"projectId": pid})
	rev := fmt.Sprintf("%.0f", outline["version"].(float64))
	admitE2EProjectRev(t, sess, taskID, env.docURL, pid, "lowcode", rev)
}

func admitBothE2ETransports(t *testing.T, env *parityEnv, pid string) {
	t.Helper()
	admitCurrentE2EProject(t, env, env.httpMCP, pid)
	admitCurrentE2EProject(t, env, env.stdioMCP, pid)
}

func TestHelperStdioMCPProcess(t *testing.T) {
	if os.Getenv("MAWAM_TEST_STDIO_HELPER") != "1" {
		return
	}
	projectsDir := os.Getenv("MAWAM_TEST_STDIO_PROJECTS_DIR")
	fileProjects, err := store.NewFileProjectStore(projectsDir)
	if err != nil {
		t.Fatal(err)
	}
	userID := os.Getenv("MAWAM_TEST_STDIO_USER_ID")
	ctx := mcpserver.WithAuthScope(context.Background(), mcpserver.AuthScope{
		UserID: userID, CredentialID: "stdio:e2e-stdio-task", IsOwnerSession: true, TaskID: "e2e-stdio-task",
	})
	if err := mcpserver.RunStdio(ctx, mcpserver.Dependencies{
		Projects:          fileProjects,
		Events:            studio.NewEventBus(),
		ProjectsDir:       projectsDir,
		Governance:        governance.NewService(&governance.ResearchFetcher{AllowTestHost: true}),
		EnforceGovernance: true,
		Version:           "e2e-test",
	}); err != nil {
		t.Fatal(err)
	}
}

type publishSandboxStub struct {
	httpapi.Sandbox
	mu          sync.Mutex
	result      toolchain.VerifyResult
	verifyCalls int
	lastStack   string
	lastRoutes  []string
}

func (s *publishSandboxStub) setResult(result toolchain.VerifyResult) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.result = result
}

func (s *publishSandboxStub) snapshot() (int, string, []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.verifyCalls, s.lastStack, append([]string(nil), s.lastRoutes...)
}

func (s *publishSandboxStub) VerifyToolchain(_ context.Context, stack string, _ []toolchain.File, routes []string) (toolchain.VerifyResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.verifyCalls++
	s.lastStack = stack
	s.lastRoutes = append([]string(nil), routes...)
	return s.result, nil
}

func TestMCPVerifyPublishAcrossRealHTTPAndStdioTransportsE2E(t *testing.T) {
	sandbox := &publishSandboxStub{}
	env := startParityEnvWithSandbox(t, sandbox)
	const pid = "publish-frontend"
	admitE2EProjectCreate(t, env, pid, "lowcode")
	mustCallTool(t, env.httpMCP, "project_create", map[string]any{
		"id": pid, "name": "Publish Frontend", "kind": "frontend", "stackId": "react", "frameworkId": "react",
	})
	mustCallTool(t, env.httpMCP, "ui_update_design_tokens", map[string]any{
		"projectId": pid, "stylePreset": "shadcn",
		"colors":     map[string]any{"primary": "#2563eb"},
		"darkColors": map[string]any{"primary": "#60a5fa"},
	})
	mustCallTool(t, env.httpMCP, "data_upsert_entity", map[string]any{
		"projectId": pid, "id": "ent-item", "name": "Item",
		"attributes": []any{
			map[string]any{"id": "attr-id", "name": "id", "dataType": "uuid", "primaryKey": true},
			map[string]any{"id": "attr-name", "name": "name", "dataType": "text"},
		},
	})
	mustCallTool(t, env.httpMCP, "logic_upsert_flow", map[string]any{
		"projectId": pid, "id": "act-publish-init", "kind": "clientAction", "name": "PublishInit",
		"nodes": []any{
			map[string]any{"id": "n-start", "type": "start", "name": "Start"},
			map[string]any{"id": "n-ready", "type": "feedbackMessage", "name": "Ready", "props": map[string]any{"message": `"Ready"`, "severity": "info"}},
			map[string]any{"id": "n-end", "type": "end", "name": "End"},
		},
		"edges": []any{
			map[string]any{"id": "e-start-ready", "from": "n-start", "port": "out", "to": "n-ready"},
			map[string]any{"id": "e-ready-end", "from": "n-ready", "port": "out", "to": "n-end"},
		},
	})
	mustCallTool(t, env.httpMCP, "ui_upsert_screen", map[string]any{
		"projectId": pid, "id": "scr-publish-home", "name": "Home", "route": "/",
		"widgets": []any{map[string]any{"id": "w-publish-title", "type": "text", "name": "Title", "props": map[string]any{"text": `"Inventory"`}}},
	})
	mustCallTool(t, env.httpMCP, "tests_upsert_suite", map[string]any{
		"projectId": pid, "id": "suite-publish-screen", "name": "Home Screen", "layer": "interface", "targetId": "scr-publish-home",
		"cases": []any{map[string]any{
			"id": "case-screen", "name": "shows inventory", "steps": []any{map[string]any{"action": "expectText", "target": "Inventory"}},
		}},
	})
	mustCallTool(t, env.httpMCP, "tests_upsert_suite", map[string]any{
		"projectId": pid, "id": "suite-publish-flow", "name": "Publish Init", "layer": "logic", "targetId": "act-publish-init",
		"cases": []any{map[string]any{
			"id": "case-flow", "name": "reports ready", "assertions": []any{map[string]any{"kind": "feedbackContains", "target": "message", "expected": "Ready"}},
		}},
	})

	admitCurrentE2EProject(t, env, env.stdioMCP, pid)
	stdio := mustCallTool(t, env.stdioMCP, "project_verify_publish", map[string]any{"projectId": pid})
	stdioStatuses := publishStatuses(t, stdio)
	if stdio["verified"] != false || stdio["publishReady"] != false || stdio["verificationStatus"] != "codegen_only" {
		t.Fatalf("stdio must report codegen-only verification: %+v", stdio)
	}
	for _, name := range []string{"build", "lint", "tests", "coverage", "browser"} {
		if stdioStatuses[name] != "unavailable" {
			t.Fatalf("stdio %s status=%q, want unavailable; checks=%+v", name, stdioStatuses[name], stdio["checks"])
		}
	}

	sandbox.setResult(toolchain.VerifyResult{
		OK:      false,
		Message: "Verification failed.",
		Steps: []toolchain.VerifyStep{
			{Name: "Biome Format & Lint", OK: true},
			{Name: "TypeScript Typecheck", OK: true},
			{Name: "Vitest Unit Tests", OK: true},
			{Name: "Vite Production Build", OK: false, Output: "build failed"},
		},
	})
	failed := mustCallTool(t, env.httpMCP, "project_verify_publish", map[string]any{"projectId": pid})
	failedStatuses := publishStatuses(t, failed)
	if failed["verified"] != false || failed["publishReady"] != false || failed["verificationStatus"] != "failed" {
		t.Fatalf("HTTP failed build must not report readiness: %+v", failed)
	}
	if failedStatuses["build"] != "failed" || failedStatuses["browser"] != "unavailable" || failedStatuses["coverage"] != "failed" {
		t.Fatalf("HTTP failed build checks do not show failed build and unavailable browser/coverage: %+v", failed["checks"])
	}

	sandbox.setResult(toolchain.VerifyResult{
		OK:      true,
		Message: "All checks passed.",
		Steps: []toolchain.VerifyStep{
			{Name: "Biome Format & Lint", OK: true},
			{Name: "TypeScript Typecheck", OK: true},
			{Name: "Vitest Unit Tests", OK: true},
			{Name: "Vite Production Build", OK: true},
			{Name: "Playwright Browser Check", OK: true},
		},
		Browser: &toolchain.BrowserCheck{OK: true},
	})
	missingCoverage := mustCallTool(t, env.httpMCP, "project_verify_publish", map[string]any{"projectId": pid})
	missingCoverageStatuses := publishStatuses(t, missingCoverage)
	if missingCoverage["verified"] != false || missingCoverage["publishReady"] != false || missingCoverageStatuses["coverage"] != "failed" {
		t.Fatalf("HTTP publish accepted missing test/coverage evidence: %+v", missingCoverage)
	}

	sandbox.setResult(toolchain.VerifyResult{
		OK:      true,
		Message: "All checks passed.",
		Steps: []toolchain.VerifyStep{
			{ID: "lint", Name: "Biome Format & Lint", OK: true},
			{ID: "typecheck", Name: "TypeScript Typecheck", OK: true},
			{ID: "tests", Name: "Vitest Unit Tests", OK: true},
			{ID: "build", Name: "Vite Production Build", OK: true},
			{ID: "audit", Name: "Dependency Security Audit", OK: true},
			{ID: "browser", Name: "Playwright Browser Check", OK: true},
		},
		Cases: []toolchain.TestCaseOutcome{
			{SuiteID: "suite-publish-screen", CaseID: "case-screen", Status: "passed"},
			{SuiteID: "suite-publish-flow", CaseID: "case-flow", Status: "passed"},
		},
		Coverage: &toolchain.FlowCoverageRun{
			Nodes:          map[string][]string{"act-publish-init": {"n-start", "n-ready", "n-end"}},
			Edges:          map[string][]string{},
			Assertions:     2,
			CaseAssertions: map[string]int{"case-screen": 1, "case-flow": 1},
		},
		Audit:   &toolchain.DependencyAuditReport{OK: true},
		Browser: &toolchain.BrowserCheck{OK: true, Viewports: []string{"1440x900", "390x844"}, Routes: []string{"/"}},
	})
	complete := mustCallTool(t, env.httpMCP, "project_verify_publish", map[string]any{"projectId": pid})
	completeStatuses := publishStatuses(t, complete)
	if complete["verified"] != true || complete["publishReady"] != true || complete["verificationStatus"] != "verified" {
		t.Fatalf("HTTP complete verification should be ready: %+v", complete)
	}
	for _, name := range []string{"validation", "codegen", "build", "lint", "tests", "coverage", "browser"} {
		if completeStatuses[name] != "passed" {
			t.Fatalf("HTTP %s status=%q, want passed; checks=%+v", name, completeStatuses[name], complete["checks"])
		}
	}
	verifyCalls, lastStack, lastRoutes := sandbox.snapshot()
	if verifyCalls != 3 || lastStack != "react" || len(lastRoutes) != 1 || lastRoutes[0] != "/" {
		t.Fatalf("HTTP publish did not invoke the sandbox verifier for the screen route: calls=%d stack=%q routes=%v", verifyCalls, lastStack, lastRoutes)
	}

	admitE2EProjectCreate(t, env, "publish-fullstack", "lowcode")
	mustCallTool(t, env.httpMCP, "project_create", map[string]any{
		"id": "publish-fullstack", "name": "Publish Full-stack", "kind": "fullstack", "stackId": "nextjs", "frameworkId": "nextjs",
	})
	mustCallTool(t, env.httpMCP, "ui_upsert_screen", map[string]any{
		"projectId": "publish-fullstack", "id": "fullstack-home", "name": "Home", "route": "/",
		"widgets": []any{map[string]any{"id": "fullstack-title", "type": "text", "name": "Title", "props": map[string]any{"text": `"Inventory"`}}},
	})
	mustCallTool(t, env.httpMCP, "tests_upsert_suite", map[string]any{
		"projectId": "publish-fullstack", "id": "fullstack-suite", "name": "Full-stack Home", "layer": "interface", "targetId": "fullstack-home",
		"cases": []any{map[string]any{"id": "fullstack-case", "name": "shows inventory", "steps": []any{map[string]any{"action": "expectText", "target": "Inventory"}}}},
	})
	sandbox.setResult(toolchain.VerifyResult{
		OK:      true,
		Message: "Next.js verification passed.",
		Steps: []toolchain.VerifyStep{
			{ID: "lint", Name: "Biome Format & Lint", OK: true},
			{ID: "typecheck", Name: "TypeScript Typecheck", OK: true},
			{ID: "tests", Name: "Vitest Unit Tests", OK: true},
			{ID: "build", Name: "Next.js Production Build", OK: true},
			{ID: "audit", Name: "Dependency Security Audit", OK: true},
			{ID: "browser", Name: "Playwright Browser Check", OK: true},
		},
		Cases:    []toolchain.TestCaseOutcome{{SuiteID: "fullstack-suite", CaseID: "fullstack-case", Status: "passed"}},
		Coverage: &toolchain.FlowCoverageRun{Assertions: 1, CaseAssertions: map[string]int{"fullstack-case": 1}},
		Audit:    &toolchain.DependencyAuditReport{OK: true},
		Browser:  &toolchain.BrowserCheck{OK: true, Viewports: []string{"1440x900", "390x844"}, Routes: []string{"/"}},
	})
	fullstack := mustCallTool(t, env.httpMCP, "project_verify_publish", map[string]any{"projectId": "publish-fullstack"})
	if fullstack["verified"] != true || fullstack["publishReady"] != true {
		t.Fatalf("Next.js full-stack publish should pass when every real check is reported: %+v", fullstack)
	}
	verifyCalls, lastStack, lastRoutes = sandbox.snapshot()
	if verifyCalls != 4 || lastStack != "nextjs" || len(lastRoutes) != 1 || lastRoutes[0] != "/" {
		t.Fatalf("HTTP full-stack publish did not use Next.js verification with the generated root route: calls=%d stack=%q routes=%v", verifyCalls, lastStack, lastRoutes)
	}
}

func TestStudioAndHTTPMCPPublishParityE2E(t *testing.T) {
	sandbox := &publishSandboxStub{}
	env := startParityEnvWithSandbox(t, sandbox)

	// Create an imported database project
	admitE2EProjectCreate(t, env, "parity-db", "lowcode")
	mustCallTool(t, env.httpMCP, "project_create", map[string]any{
		"id": "parity-db", "name": "Parity DB", "kind": "database", "stackId": "postgres", "frameworkId": "postgres",
	})
	mustCallTool(t, env.httpMCP, "data_upsert_entity", map[string]any{
		"projectId": "parity-db", "id": "ent-order", "name": "Order",
		"attributes": []any{
			map[string]any{"id": "a-id", "name": "id", "dataType": "uuid", "primaryKey": true},
			map[string]any{"id": "a-code", "name": "code", "dataType": "text"},
		},
	})

	// Create a backend Node.js project importing parity-db
	const pid = "parity-backend"
	admitE2EProjectCreate(t, env, pid, "lowcode")
	mustCallTool(t, env.httpMCP, "project_create", map[string]any{
		"id": pid, "name": "Parity Backend", "kind": "backend", "stackId": "nodejs", "frameworkId": "express",
	})
	mustCallTool(t, env.httpMCP, "project_manage_imports", map[string]any{
		"projectId": pid, "action": "add_table", "sourceProjectId": "parity-db", "targetId": "ent-order",
	})

	sandbox.setResult(toolchain.VerifyResult{
		OK:      true,
		Message: "Backend verification passed.",
		Steps: []toolchain.VerifyStep{
			{ID: "lint", Name: "Biome Format & Lint", OK: true},
			{ID: "build", Name: "TypeScript Typecheck", OK: true},
			{ID: "tests", Name: "Vitest Unit Tests", OK: true},
			{ID: "audit", Name: "Dependency Security Audit", OK: true},
		},
		Audit: &toolchain.DependencyAuditReport{OK: true},
	})

	mcpOut := mustCallTool(t, env.httpMCP, "project_verify_publish", map[string]any{"projectId": pid})
	httpReq, err := http.NewRequest(http.MethodPost, env.baseURL+"/api/v1/projects/"+pid+"/codegen", bytes.NewBufferString("{}"))
	if err != nil {
		t.Fatalf("new studio codegen request: %v", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Origin", env.baseURL)
	httpResp, err := env.httpClient.Do(httpReq)
	if err != nil {
		t.Fatalf("studio codegen request: %v", err)
	}
	defer func() { _ = httpResp.Body.Close() }()
	var restOut map[string]any
	if err := json.NewDecoder(httpResp.Body).Decode(&restOut); err != nil {
		t.Fatalf("decode studio codegen response: %v", err)
	}
	if httpResp.StatusCode != 200 {
		t.Fatalf("studio codegen status=%d body=%+v", httpResp.StatusCode, restOut)
	}
	if mcpOut["verified"] != true || restOut["verified"] != true {
		t.Fatalf("expected both MCP and REST verified=true: mcp=%+v rest=%+v", mcpOut, restOut)
	}
	if mcpOut["verificationStatus"] != restOut["verificationStatus"] {
		t.Fatalf("status mismatch: mcp=%v rest=%v", mcpOut["verificationStatus"], restOut["verificationStatus"])
	}
	snapMap, _ := restOut["snapshot"].(map[string]any)
	if mcpOut["snapshotDigest"] != snapMap["snapshotDigest"] {
		t.Fatalf("snapshotDigest mismatch: mcp=%v rest=%v", mcpOut["snapshotDigest"], snapMap["snapshotDigest"])
	}
}

func publishStatuses(t *testing.T, out map[string]any) map[string]string {
	t.Helper()
	raw, err := json.Marshal(out["checks"])
	if err != nil {
		t.Fatalf("marshal publish checks: %v", err)
	}
	var checks []struct {
		Name   string `json:"name"`
		Status string `json:"status"`
	}
	if err := json.Unmarshal(raw, &checks); err != nil {
		t.Fatalf("decode publish checks: %v (%s)", err, raw)
	}
	statuses := make(map[string]string, len(checks))
	for _, check := range checks {
		statuses[check.Name] = check.Status
	}
	return statuses
}
