package mcpserver

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
)

func callVerifyPublish(t *testing.T, session *mcp.ClientSession, projectID string) verifyPublishOutput {
	t.Helper()
	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "project_verify_publish",
		Arguments: map[string]any{"projectId": projectID},
	})
	if err != nil {
		t.Fatalf("CallTool(project_verify_publish): %v", err)
	}
	if res.IsError {
		t.Fatalf("unexpected tool error: %+v", res.Content)
	}
	raw, err := json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatalf("marshal structured content: %v", err)
	}
	var out verifyPublishOutput
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("unmarshal verifyPublishOutput: %v", err)
	}
	return out
}

func checkStatusMap(checks []PublishCheckResult) map[string]string {
	m := make(map[string]string, len(checks))
	for _, c := range checks {
		m[c.Name] = c.Status
	}
	return m
}

func minimalValidProject(id, kind, stackID string) domain.Project {
	var data string
	switch kind {
	case "backend":
		data = `{"version":1,"elements":[{"id":"ent-user","kind":"entity","name":"User","attributes":[{"id":"a1","name":"id","type":"uuid","primaryKey":true}]}],"stackId":"nodejs","frameworkId":"express","dbEngine":"sqlite"}`
	case "fullstack":
		data = `{"version":1,"elements":[{"id":"sc-home","kind":"screen","name":"Home","route":"/","widgets":[{"id":"w1","type":"text","props":{"text":"Hello"}}]}],"stackId":"nextjs","frameworkId":"nextjs","dbEngine":"sqlite"}`
	default:
		data = `{"version":1,"elements":[{"id":"dt-1","kind":"designTokens","name":"Theme","stylePreset":"default","colors":{"primary":"#111111"},"darkColors":{"primary":"#fafafa"}},{"id":"ent-item","kind":"entity","name":"Item","attributes":[{"id":"a1","name":"id","type":"uuid","primaryKey":true},{"id":"a2","name":"name","type":"text"}]},{"id":"act-init","kind":"clientAction","name":"Init","nodes":[{"id":"n-start","type":"start","x":100,"y":100},{"id":"n-msg","type":"feedbackMessage","x":250,"y":100,"props":{"message":"\"Ready\"","severity":"info"}},{"id":"n-end","type":"end","x":400,"y":100}],"edges":[{"id":"e-1","from":"n-start","port":"out","to":"n-msg"},{"id":"e-2","from":"n-msg","port":"out","to":"n-end"}]},{"id":"sc-home","kind":"screen","name":"Home","route":"/","widgets":[{"id":"w1","type":"text","props":{"text":"\"Hello\""}}]}],"stackId":"react","frameworkId":"react","dbEngine":""}`
	}
	return domain.Project{
		ID:      id,
		Name:    "Test " + kind,
		Kind:    kind,
		StackID: stackID,
		Data:    data,
	}
}

func TestPublishVerifyStdioCodegenOnly(t *testing.T) {
	cases := []struct {
		name        string
		proj        domain.Project
		expectStack string
	}{
		{"backend", minimalValidProject("p-be", "backend", "nodejs"), "nodejs"},
		{"frontend", minimalValidProject("p-fe", "frontend", "react"), "react"},
		{"fullstack", minimalValidProject("p-fs", "fullstack", "nextjs"), "nextjs"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store := newMemStore()
			if err := store.CreateProject(context.Background(), &tc.proj); err != nil {
				t.Fatalf("create project: %v", err)
			}
			session := connectTestSession(t, Dependencies{
				Projects: store,
				Events:   studio.NewEventBus(),
			})

			out := callVerifyPublish(t, session, tc.proj.ID)
			if out.Verified {
				t.Fatalf("expected verified=false in stdio codegen_only mode")
			}
			if out.PublishReady {
				t.Fatalf("expected publishReady=false in stdio codegen_only mode")
			}
			if out.VerificationStatus != "codegen_only" {
				t.Fatalf("expected verificationStatus=codegen_only, got %q (diags=%+v)", out.VerificationStatus, out.Diagnostics)
			}
			if out.GeneratedFilesCount == 0 {
				t.Fatalf("expected generatedFilesCount > 0 for %s", tc.expectStack)
			}
			if out.NextRequiredStep == "" {
				t.Fatalf("expected nextRequiredStep explaining sandbox verification requirement")
			}

			statuses := checkStatusMap(out.Checks)
			if statuses["validation"] != "passed" {
				t.Fatalf("expected validation=passed, got %q", statuses["validation"])
			}
			if statuses["codegen"] != "passed" {
				t.Fatalf("expected codegen=passed, got %q", statuses["codegen"])
			}
			for _, name := range []string{"build", "lint", "tests", "coverage", "browser"} {
				if statuses[name] != "unavailable" {
					t.Fatalf("expected %s=unavailable in stdio mode, got %q", name, statuses[name])
				}
			}
		})
	}
}

func TestPublishVerifyHTTPFailedBuild(t *testing.T) {
	store := newMemStore()
	proj := minimalValidProject("p-http-fail", "frontend", "react")
	if err := store.CreateProject(context.Background(), &proj); err != nil {
		t.Fatalf("create project: %v", err)
	}
	session := connectTestSession(t, Dependencies{
		Projects: store,
		Events:   studio.NewEventBus(),
		Publish: func(_ context.Context, _ string) (PublishResult, error) {
			return PublishResult{
				OK:                  false,
				Verified:            false,
				VerificationStatus:  "failed",
				GeneratedFilesCount: 12,
				Steps: []PublishStep{
					{Name: "Generate IR & Code", OK: true, Output: "react / react"},
					{Name: "TypeScript Build", OK: false, Output: "TS2322: type mismatch"},
					{Name: "Biome Lint", OK: true},
					{Name: "Vitest Unit Tests", OK: true},
					{Name: "Unit Test Coverage (>90%)", OK: true},
					{Name: "Browser Render", OK: true},
				},
				Message: "Build failed.",
			}, nil
		},
	})

	out := callVerifyPublish(t, session, proj.ID)
	if out.Verified || out.PublishReady {
		t.Fatalf("expected verified=false and publishReady=false on failed build, got verified=%v publishReady=%v", out.Verified, out.PublishReady)
	}
	if out.VerificationStatus != "failed" {
		t.Fatalf("expected verificationStatus=failed, got %q", out.VerificationStatus)
	}
	statuses := checkStatusMap(out.Checks)
	if statuses["build"] != "failed" {
		t.Fatalf("expected build=failed, got %q", statuses["build"])
	}
	if statuses["validation"] != "passed" || statuses["codegen"] != "passed" {
		t.Fatalf("expected validation/codegen passed, got %+v", statuses)
	}
}

func TestPublishVerifyHTTPCompleteVerifiedSuccess(t *testing.T) {
	store := newMemStore()
	proj := minimalValidProject("p-http-ok", "frontend", "react")
	if err := store.CreateProject(context.Background(), &proj); err != nil {
		t.Fatalf("create project: %v", err)
	}
	session := connectTestSession(t, Dependencies{
		Projects: store,
		Events:   studio.NewEventBus(),
		Publish: func(_ context.Context, _ string) (PublishResult, error) {
			return PublishResult{
				OK:                  true,
				Verified:            true,
				VerificationStatus:  "verified",
				GeneratedFilesCount: 18,
				CoveragePercent:     96.5,
				Steps: []PublishStep{
					{Name: "Generate IR & Code", OK: true, Output: "react / react"},
					{Name: "Vite Build & tsc", OK: true},
					{Name: "Biome Lint", OK: true},
					{Name: "Vitest Unit Tests", OK: true},
					{Name: "Unit Test Coverage (>90%)", OK: true},
					{Name: "Playwright Browser Render", OK: true},
				},
				Message: "All verification checks passed.",
			}, nil
		},
	})

	out := callVerifyPublish(t, session, proj.ID)
	if !out.Verified || !out.PublishReady {
		t.Fatalf("expected verified=true and publishReady=true, got verified=%v publishReady=%v status=%q checks=%+v", out.Verified, out.PublishReady, out.VerificationStatus, out.Checks)
	}
	if out.VerificationStatus != "verified" {
		t.Fatalf("expected verificationStatus=verified, got %q", out.VerificationStatus)
	}
	statuses := checkStatusMap(out.Checks)
	for _, name := range []string{"validation", "codegen", "build", "lint", "tests", "coverage", "browser"} {
		if statuses[name] != "passed" {
			t.Fatalf("expected %s=passed, got %q", name, statuses[name])
		}
	}
}

func TestPublishVerifyBlocksIncompleteExternalServiceFlowWarning(t *testing.T) {
	proj := minimalValidProject("p-incomplete-service", "frontend", "react")
	doc, err := studio.ParseDocument(proj.Data)
	if err != nil {
		t.Fatalf("parse project: %v", err)
	}
	if _, err := studio.UpsertFlow(doc, studio.UpsertFlowInput{
		ID: "service-empty-flow", Kind: "externalService", Name: "Inventory API",
	}); err != nil {
		t.Fatalf("create incomplete external service flow: %v", err)
	}
	data, err := json.Marshal(doc)
	if err != nil {
		t.Fatalf("marshal project: %v", err)
	}
	proj.Data = string(data)
	store := newMemStore()
	if err := store.CreateProject(context.Background(), &proj); err != nil {
		t.Fatalf("create project: %v", err)
	}
	publishCalled := false
	session := connectTestSession(t, Dependencies{
		Projects: store,
		Events:   studio.NewEventBus(),
		Publish: func(_ context.Context, _ string) (PublishResult, error) {
			publishCalled = true
			return PublishResult{OK: true, Verified: true, VerificationStatus: "verified"}, nil
		},
	})

	out := callVerifyPublish(t, session, proj.ID)
	if out.PublishReady || out.Verified || out.VerificationStatus != "blocked_by_validation" {
		t.Fatalf("incomplete external service was reported ready: ready=%v verified=%v status=%q", out.PublishReady, out.Verified, out.VerificationStatus)
	}
	if publishCalled {
		t.Fatal("sandbox publish ran despite incomplete external-service flow warning")
	}
	if out.ValidationWarnings == 0 || !diagnosticHasCode(out.Diagnostics, "incomplete_external_service_flow") {
		t.Fatalf("publish result omitted the incomplete-flow warning: warnings=%d diagnostics=%+v", out.ValidationWarnings, out.Diagnostics)
	}
	statuses := checkStatusMap(out.Checks)
	if statuses["validation"] != "failed" || statuses["codegen"] != "skipped" {
		t.Fatalf("expected validation failure and skipped codegen, got %+v", statuses)
	}
}

func TestPublishVerifyHTTPMissingRequiredCheckCannotBeReady(t *testing.T) {
	store := newMemStore()
	proj := minimalValidProject("p-http-missing", "frontend", "react")
	if err := store.CreateProject(context.Background(), &proj); err != nil {
		t.Fatalf("create project: %v", err)
	}
	session := connectTestSession(t, Dependencies{
		Projects: store,
		Events:   studio.NewEventBus(),
		Publish: func(_ context.Context, _ string) (PublishResult, error) {
			return PublishResult{
				OK:                  true,
				Verified:            true,
				VerificationStatus:  "verified",
				GeneratedFilesCount: 10,
				Steps: []PublishStep{
					{Name: "Generate IR & Code", OK: true},
					{Name: "Vite Build", OK: true},
					{Name: "Biome Lint", OK: true},
				},
			}, nil
		},
	})

	out := callVerifyPublish(t, session, proj.ID)
	if out.Verified || out.PublishReady {
		t.Fatalf("expected verified=false and publishReady=false when required checks are unavailable, got verified=%v publishReady=%v", out.Verified, out.PublishReady)
	}
	statuses := checkStatusMap(out.Checks)
	if statuses["tests"] != "unavailable" || statuses["coverage"] != "unavailable" || statuses["browser"] != "unavailable" {
		t.Fatalf("expected missing required checks to be unavailable, got %+v", statuses)
	}
}

func TestPublishVerifyHTTPTypecheckCannotStandInForFrontendBuild(t *testing.T) {
	store := newMemStore()
	proj := minimalValidProject("p-http-typecheck-only", "frontend", "react")
	if err := store.CreateProject(context.Background(), &proj); err != nil {
		t.Fatalf("create project: %v", err)
	}
	session := connectTestSession(t, Dependencies{
		Projects: store,
		Events:   studio.NewEventBus(),
		Publish: func(_ context.Context, _ string) (PublishResult, error) {
			return PublishResult{
				OK:                  true,
				Verified:            true,
				VerificationStatus:  "verified",
				GeneratedFilesCount: 10,
				CoverageWarning:     "Coverage was not reported.",
				Steps: []PublishStep{
					{Name: "Generate IR & Code", OK: true},
					{Name: "Biome Format & Lint", OK: true},
					{Name: "TypeScript Typecheck", OK: true},
					{Name: "Vitest Unit Tests", OK: true},
				},
			}, nil
		},
	})

	out := callVerifyPublish(t, session, proj.ID)
	if out.Verified || out.PublishReady {
		t.Fatalf("typecheck-only frontend verification must not be publish-ready: %+v", out)
	}
	statuses := checkStatusMap(out.Checks)
	if statuses["build"] != "unavailable" {
		t.Fatalf("TypeScript Typecheck must not count as a frontend production build, got %q (%+v)", statuses["build"], out.Checks)
	}
	if statuses["coverage"] != "failed" || statuses["browser"] != "unavailable" {
		t.Fatalf("missing coverage/browser checks were not reported fail-closed: %+v", out.Checks)
	}
}

func TestPublishVerifyBlockedByValidation(t *testing.T) {
	store := newMemStore()
	// Screen referencing a missing asset triggers blocked_by_validation in both HTTP and stdio paths.
	proj := domain.Project{
		ID:      "p-invalid",
		Name:    "Invalid Draft",
		Kind:    "frontend",
		StackID: "react",
		Data:    `{"version":1,"elements":[{"id":"sc-1","kind":"screen","name":"Home","route":"/","widgets":[{"id":"w1","type":"image","props":{"asset":"missing-asset-id"}}]}]}`,
	}
	if err := store.CreateProject(context.Background(), &proj); err != nil {
		t.Fatalf("create project: %v", err)
	}
	for _, mode := range []string{"stdio", "http"} {
		t.Run(mode, func(t *testing.T) {
			deps := Dependencies{Projects: store, Events: studio.NewEventBus()}
			if mode == "http" {
				deps.Publish = func(_ context.Context, _ string) (PublishResult, error) {
					t.Fatal("Publish must not be called when validation fails")
					return PublishResult{}, nil
				}
			}
			session := connectTestSession(t, deps)
			out := callVerifyPublish(t, session, proj.ID)
			if out.Verified || out.PublishReady {
				t.Fatalf("expected verified=false and publishReady=false")
			}
			if out.VerificationStatus != "blocked_by_validation" {
				t.Fatalf("expected verificationStatus=blocked_by_validation, got %q", out.VerificationStatus)
			}
			statuses := checkStatusMap(out.Checks)
			if statuses["validation"] != "failed" {
				t.Fatalf("expected validation=failed, got %q", statuses["validation"])
			}
			if statuses["codegen"] != "skipped" {
				t.Fatalf("expected codegen=skipped, got %q", statuses["codegen"])
			}
		})
	}
}

func TestPublishVerifyHTTPToolchainNotInstalledAndUnverified(t *testing.T) {
	for _, status := range []string{"toolchain_not_installed", "unverified"} {
		t.Run(status, func(t *testing.T) {
			store := newMemStore()
			proj := minimalValidProject("p-"+status, "frontend", "react")
			if err := store.CreateProject(context.Background(), &proj); err != nil {
				t.Fatalf("create project: %v", err)
			}
			session := connectTestSession(t, Dependencies{
				Projects: store,
				Events:   studio.NewEventBus(),
				Publish: func(_ context.Context, _ string) (PublishResult, error) {
					return PublishResult{
						OK:                  false,
						Verified:            false,
						VerificationStatus:  status,
						GeneratedFilesCount: 8,
						Steps:               []PublishStep{{Name: "Generate IR & Code", OK: true}},
						Message:             "Sandbox status: " + status,
					}, nil
				},
			})

			out := callVerifyPublish(t, session, proj.ID)
			if out.Verified || out.PublishReady {
				t.Fatalf("expected verified=false and publishReady=false for %s", status)
			}
			if out.VerificationStatus != status {
				t.Fatalf("expected verificationStatus=%s, got %q", status, out.VerificationStatus)
			}
			statuses := checkStatusMap(out.Checks)
			for _, name := range []string{"build", "lint", "tests", "coverage", "browser"} {
				if statuses[name] != "unavailable" {
					t.Fatalf("expected %s=unavailable for %s, got %q", name, status, statuses[name])
				}
			}
		})
	}
}
