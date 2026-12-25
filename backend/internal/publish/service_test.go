package publish

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

type memProjectStore struct {
	mu       sync.Mutex
	projects map[string]domain.Project
}

func (m *memProjectStore) ProjectByID(_ context.Context, id string) (*domain.Project, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.projects[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := p
	return &cp, nil
}

func (m *memProjectStore) set(p domain.Project) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.projects[p.ID] = p
}

type stubSandbox struct {
	fn func(ctx context.Context, stack string, files []toolchain.File, routes []string) (toolchain.VerifyResult, error)
}

func (s *stubSandbox) VerifyToolchain(ctx context.Context, stack string, files []toolchain.File, routes []string) (toolchain.VerifyResult, error) {
	return s.fn(ctx, stack, files, routes)
}

func validFrontendProjectJSON(id, title string) string {
	return `{
		"id":"` + id + `","name":"App","kind":"frontend","stackId":"react","frameworkId":"react",
		"elements":[
			{"id":"ent-item","kind":"entity","name":"Item","attributes":[{"id":"a-id","name":"id","dataType":"uuid","primaryKey":true}]},
			{"id":"act-init","kind":"clientAction","name":"Init","nodes":[{"id":"n-1","type":"start","name":"Start","x":0,"y":100},{"id":"n-msg","type":"feedbackMessage","name":"Msg","x":260,"y":100,"props":{"message":"\"Ready\"","severity":"info"}},{"id":"n-2","type":"end","name":"End","x":520,"y":100}],"edges":[{"id":"e-1","from":"n-1","port":"out","to":"n-msg"},{"id":"e-2","from":"n-msg","port":"out","to":"n-2"}]},
			{"id":"scr-home","kind":"screen","name":"Home","route":"/","widgets":[{"id":"w-1","type":"text","name":"Title","props":{"text":"\"` + title + `\""}}]},
			{"id":"su-home","kind":"testSuite","name":"Home","layer":"interface","targetId":"scr-home","cases":[{"id":"c-1","name":"renders","steps":[{"action":"expectText","target":"` + title + `"}]}]},
			{"id":"su-act","kind":"testSuite","name":"Init","layer":"logic","targetId":"act-init","cases":[{"id":"c-2","name":"runs","assertions":[{"kind":"feedbackContains","target":"message","expected":"Ready"}]}]}
		]
	}`
}

func TestPublishGateRejectsSecurityVulnAndMissingBrowser(t *testing.T) {
	store := &memProjectStore{projects: map[string]domain.Project{
		"p1": {ID: "p1", Name: "P1", Kind: "frontend", StackID: "react", Data: validFrontendProjectJSON("p1", "Hello")},
	}}

	// 1. Missing browser check on frontend -> unavailable -> blocked
	svcNoBrowser := NewService(Dependencies{
		Projects:    store,
		ProjectsDir: t.TempDir(),
		Sandbox: &stubSandbox{fn: func(_ context.Context, _ string, files []toolchain.File, _ []string) (toolchain.VerifyResult, error) {
			return toolchain.VerifyResult{
				OK:       true,
				Files:    files,
				Steps:    []toolchain.VerifyStep{{Name: "Biome Lint", OK: true}, {Name: "Vite Build", OK: true}, {Name: "Vitest", OK: true}},
				Cases:    []toolchain.TestCaseOutcome{{SuiteID: "su-home", CaseID: "c-1", Status: "passed"}, {SuiteID: "su-act", CaseID: "c-2", Status: "passed"}},
				Coverage: &toolchain.FlowCoverageRun{Nodes: map[string][]string{"act-init": {"n-1", "n-msg", "n-2"}}, Assertions: 2},
				Browser:  nil,
			}, nil
		}},
	})
	art, err := svcNoBrowser.Publish(context.Background(), Request{ProjectID: "p1", AccountID: "u1", Trigger: "studio"})
	if err != nil {
		t.Fatalf("publish err: %v", err)
	}
	if art.Verified || art.PublishReady || art.OK {
		t.Fatalf("expected missing browser to block publish, got %+v", art)
	}

	// 2. Vulnerability in Audit -> security check failed -> blocked
	svcVuln := NewService(Dependencies{
		Projects:    store,
		ProjectsDir: t.TempDir(),
		Sandbox: &stubSandbox{fn: func(_ context.Context, _ string, files []toolchain.File, _ []string) (toolchain.VerifyResult, error) {
			return toolchain.VerifyResult{
				OK:    true,
				Files: files,
				Steps: []toolchain.VerifyStep{
					{Name: "Biome Lint", OK: true},
					{Name: "Vite Build", OK: true},
					{Name: "Vitest", OK: true},
					{Name: "Playwright Browser", OK: true},
				},
				Cases:    []toolchain.TestCaseOutcome{{SuiteID: "su-home", CaseID: "c-1", Status: "passed"}, {SuiteID: "su-act", CaseID: "c-2", Status: "passed"}},
				Coverage: &toolchain.FlowCoverageRun{Nodes: map[string][]string{"act-init": {"n-1", "n-msg", "n-2"}}, Assertions: 2, CaseAssertions: map[string]int{"c-1": 1, "c-2": 1}},
				Browser:  &toolchain.BrowserCheck{OK: true, Viewports: []string{"1440x900", "390x844"}, Routes: []string{"/"}},
				Audit:    &toolchain.DependencyAuditReport{OK: false, Vulnerabilities: []toolchain.DependencyVulnerability{{Package: "lodash", Severity: "high"}}},
			}, nil
		}},
	})
	artVuln, err := svcVuln.Publish(context.Background(), Request{ProjectID: "p1", AccountID: "u1", Trigger: "mcp"})
	if err != nil {
		t.Fatalf("publish vuln err: %v", err)
	}
	if artVuln.Verified || artVuln.PublishReady {
		t.Fatalf("expected vulnerability to block publish, got %+v", artVuln)
	}

	// 3. Audit OK=false with 0 vulns (audit error) -> security check failed -> blocked
	svcAuditErr := NewService(Dependencies{
		Projects:    store,
		ProjectsDir: t.TempDir(),
		Sandbox: &stubSandbox{fn: func(_ context.Context, _ string, files []toolchain.File, _ []string) (toolchain.VerifyResult, error) {
			return toolchain.VerifyResult{
				OK:    true,
				Files: files,
				Steps: []toolchain.VerifyStep{
					{Name: "Biome Lint", OK: true},
					{Name: "Vite Build", OK: true},
					{Name: "Vitest", OK: true},
					{Name: "Playwright Browser", OK: true},
				},
				Cases:    []toolchain.TestCaseOutcome{{SuiteID: "su-home", CaseID: "c-1", Status: "passed"}, {SuiteID: "su-act", CaseID: "c-2", Status: "passed"}},
				Coverage: &toolchain.FlowCoverageRun{Nodes: map[string][]string{"act-init": {"n-1", "n-msg", "n-2"}}, Assertions: 2, CaseAssertions: map[string]int{"c-1": 1, "c-2": 1}},
				Browser:  &toolchain.BrowserCheck{OK: true, Viewports: []string{"1440x900", "390x844"}, Routes: []string{"/"}},
				Audit:    &toolchain.DependencyAuditReport{OK: false},
			}, nil
		}},
	})
	artAuditErr, err := svcAuditErr.Publish(context.Background(), Request{ProjectID: "p1", AccountID: "u1", Trigger: "studio"})
	if err != nil || artAuditErr.Verified || artAuditErr.PublishReady {
		t.Fatalf("expected audit OK=false to block publish, got err=%v art=%+v", err, artAuditErr)
	}

	// 4. Browser OK=false with empty errors -> browser check failed -> blocked
	svcBrowserErr := NewService(Dependencies{
		Projects:    store,
		ProjectsDir: t.TempDir(),
		Sandbox: &stubSandbox{fn: func(_ context.Context, _ string, files []toolchain.File, _ []string) (toolchain.VerifyResult, error) {
			return toolchain.VerifyResult{
				OK:    true,
				Files: files,
				Steps: []toolchain.VerifyStep{
					{Name: "Biome Lint", OK: true},
					{Name: "Vite Build", OK: true},
					{Name: "Vitest", OK: true},
					{Name: "Playwright Browser", OK: true},
				},
				Cases:    []toolchain.TestCaseOutcome{{SuiteID: "su-home", CaseID: "c-1", Status: "passed"}, {SuiteID: "su-act", CaseID: "c-2", Status: "passed"}},
				Coverage: &toolchain.FlowCoverageRun{Nodes: map[string][]string{"act-init": {"n-1", "n-msg", "n-2"}}, Assertions: 2},
				Browser:  &toolchain.BrowserCheck{OK: false},
			}, nil
		}},
	})
	artBrowserErr, err := svcBrowserErr.Publish(context.Background(), Request{ProjectID: "p1", AccountID: "u1", Trigger: "studio"})
	if err != nil || artBrowserErr.Verified || artBrowserErr.PublishReady {
		t.Fatalf("expected browser OK=false to block publish, got err=%v art=%+v", err, artBrowserErr)
	}
}

func TestPublishConcurrentEditMarksStaleAndPreservesLastValid(t *testing.T) {
	projectsDir := t.TempDir()
	store := &memProjectStore{projects: map[string]domain.Project{
		"p-conc": {ID: "p-conc", Name: "Conc", Kind: "frontend", StackID: "react", Data: validFrontendProjectJSON("p-conc", "V1")},
	}}

	passingRes := func(files []toolchain.File) toolchain.VerifyResult {
		return toolchain.VerifyResult{
			OK:    true,
			Files: files,
			Steps: []toolchain.VerifyStep{
				{Name: "Biome Lint", OK: true},
				{Name: "Vite Build", OK: true},
				{Name: "Vitest", OK: true},
				{Name: "Playwright Browser", OK: true},
			},
			Cases:    []toolchain.TestCaseOutcome{{SuiteID: "su-home", CaseID: "c-1", Status: "passed"}, {SuiteID: "su-act", CaseID: "c-2", Status: "passed"}},
			Coverage: &toolchain.FlowCoverageRun{Nodes: map[string][]string{"act-init": {"n-1", "n-msg", "n-2"}}, Assertions: 2, CaseAssertions: map[string]int{"c-1": 1, "c-2": 1}},
			Browser:  &toolchain.BrowserCheck{OK: true, Viewports: []string{"1440x900", "390x844"}, Routes: []string{"/"}},
			Audit:    &toolchain.DependencyAuditReport{OK: true},
		}
	}

	// First publish succeeds and promotes V1.
	svc1 := NewService(Dependencies{
		Projects:    store,
		ProjectsDir: projectsDir,
		Sandbox: &stubSandbox{fn: func(_ context.Context, _ string, files []toolchain.File, _ []string) (toolchain.VerifyResult, error) {
			return passingRes(files), nil
		}},
	})
	v1Art, err := svc1.Publish(context.Background(), Request{ProjectID: "p-conc", AccountID: "u1", Trigger: "studio"})
	if err != nil || !v1Art.Verified || !v1Art.PublishReady || v1Art.Stale {
		t.Fatalf("v1 publish failed: err=%v art=%+v", err, v1Art)
	}

	// Second publish: model mutates to V3 WHILE sandbox verification is running -> must be marked stale & NOT overwrite V1 current.json!
	svc2 := NewService(Dependencies{
		Projects:    store,
		ProjectsDir: projectsDir,
		Sandbox: &stubSandbox{fn: func(_ context.Context, _ string, files []toolchain.File, _ []string) (toolchain.VerifyResult, error) {
			store.set(domain.Project{ID: "p-conc", Name: "Conc", Kind: "frontend", StackID: "react", Data: validFrontendProjectJSON("p-conc", "V3")})
			return passingRes(files), nil
		}},
	})
	v2Art, err := svc2.Publish(context.Background(), Request{ProjectID: "p-conc", AccountID: "u1", Trigger: "mcp"})
	if err != nil {
		t.Fatalf("v2 publish err: %v", err)
	}
	if !v2Art.Stale || v2Art.PublishReady || v2Art.VerificationStatus != "stale" || v2Art.VerificationReceipt.Applied {
		t.Fatalf("expected stale historical artifact when model edited mid-build, got %+v", v2Art)
	}

	// Verify current.json still points to V1 generation!
	rawPtr, err := os.ReadFile(filepath.Join(projectsDir, "p-conc", "published", "current.json"))
	if err != nil {
		t.Fatalf("read current.json: %v", err)
	}
	var ptr CurrentPointer
	if err := json.Unmarshal(rawPtr, &ptr); err != nil {
		t.Fatalf("unmarshal current.json: %v", err)
	}
	if ptr.GenerationID != v1Art.GenerationID {
		t.Fatalf("expected current.json to remain at v1 generation %q, got %q", v1Art.GenerationID, ptr.GenerationID)
	}

	// Failed build must also preserve V1 current.json.
	svcFail := NewService(Dependencies{
		Projects:    store,
		ProjectsDir: projectsDir,
		Sandbox: &stubSandbox{fn: func(_ context.Context, _ string, files []toolchain.File, _ []string) (toolchain.VerifyResult, error) {
			return toolchain.VerifyResult{OK: false, Files: files, Steps: []toolchain.VerifyStep{{Name: "Vite Build", OK: false}}}, nil
		}},
	})
	failArt, err := svcFail.Publish(context.Background(), Request{ProjectID: "p-conc", AccountID: "u1", Trigger: "studio"})
	if err != nil || failArt.Verified || failArt.PublishReady {
		t.Fatalf("expected failed build, got err=%v art=%+v", err, failArt)
	}
	rawPtr2, _ := os.ReadFile(filepath.Join(projectsDir, "p-conc", "published", "current.json"))
	var ptr2 CurrentPointer
	_ = json.Unmarshal(rawPtr2, &ptr2)
	if ptr2.GenerationID != v1Art.GenerationID {
		t.Fatalf("failed build overwrote current.json: got %q, want %q", ptr2.GenerationID, v1Art.GenerationID)
	}

	// Missing expected route in Browser.Routes must block publish.
	svcMissingRoute := NewService(Dependencies{
		Projects:    store,
		ProjectsDir: projectsDir,
		Sandbox: &stubSandbox{fn: func(_ context.Context, _ string, files []toolchain.File, _ []string) (toolchain.VerifyResult, error) {
			res := passingRes(files)
			res.Browser = &toolchain.BrowserCheck{OK: true, Viewports: []string{"1440x900", "390x844"}, Routes: []string{"/other"}}
			return res, nil
		}},
	})
	missingRouteArt, err := svcMissingRoute.Publish(context.Background(), Request{ProjectID: "p-conc", AccountID: "u1", Trigger: "studio"})
	if err != nil || missingRouteArt.Verified || missingRouteArt.PublishReady {
		t.Fatalf("expected missing expected route to block publish, got err=%v art=%+v", err, missingRouteArt)
	}

	// Bound RuntimeEnvSnapshot must reflect verified snapshot even after live project env changes.
	envStore := &memProjectStore{projects: map[string]domain.Project{
		"p-env": {ID: "p-env", Name: "EnvApp", Kind: "backend", StackID: "nodejs", Data: `{"id":"p-env","name":"EnvApp","kind":"backend","stackId":"nodejs","frameworkId":"express","elements":[{"id":"ev-1","kind":"siteProperty","name":"API_MODE","value":"v1-verified","visibility":"private"}]}`},
	}}
	svcEnv := NewService(Dependencies{
		Projects:    envStore,
		ProjectsDir: projectsDir,
		Sandbox: &stubSandbox{fn: func(_ context.Context, _ string, files []toolchain.File, _ []string) (toolchain.VerifyResult, error) {
			return toolchain.VerifyResult{
				OK:    true,
				Files: files,
				Steps: []toolchain.VerifyStep{{ID: "lint", Name: "Lint", OK: true}, {ID: "build", Name: "Build", OK: true}, {ID: "tests", Name: "Tests", OK: true}, {ID: "audit", Name: "Audit", OK: true}},
				Audit: &toolchain.DependencyAuditReport{OK: true},
			}, nil
		}},
	})
	envArt, err := svcEnv.Publish(context.Background(), Request{ProjectID: "p-env", AccountID: "u1", Trigger: "studio"})
	if err != nil || !envArt.Verified {
		t.Fatalf("envArt publish failed: err=%v art=%+v", err, envArt)
	}
	envStore.set(domain.Project{ID: "p-env", Name: "EnvApp", Kind: "backend", StackID: "nodejs", Data: `{"id":"p-env","name":"EnvApp","kind":"backend","stackId":"nodejs","frameworkId":"express","elements":[{"id":"ev-1","kind":"siteProperty","name":"API_MODE","value":"v2-unverified","visibility":"private"}]}`})
	allEnv, _, okEnv := svcEnv.Store().LoadRuntimeEnv("p-env")
	if !okEnv || allEnv["API_MODE"] != "v1-verified" {
		t.Fatalf("expected bound runtime env API_MODE=v1-verified, got ok=%v env=%+v", okEnv, allEnv)
	}

	// LoadLatestForRuntime returns bound artifact + env atomically, and LoadLatest fails closed on revalidation errors.
	rArt, rEnv, hasEnv, rErr := svcEnv.Store().LoadLatestForRuntime(context.Background(), "p-env", func(context.Context) (string, error) {
		return envArt.Snapshot.SnapshotDigest, nil
	})
	if rErr != nil || !hasEnv || !rArt.Verified || rArt.Stale || rEnv.AllEnv["API_MODE"] != "v1-verified" {
		t.Fatalf("expected LoadLatestForRuntime to return verified bound snapshot, got art=%+v env=%+v hasEnv=%v err=%v", rArt, rEnv, hasEnv, rErr)
	}
	staleArt, _, staleErr := svcEnv.Store().LoadLatest(context.Background(), "p-env", func(context.Context) (string, error) {
		return "", os.ErrNotExist
	})
	if staleErr != nil || !staleArt.Stale || staleArt.PublishReady {
		t.Fatalf("expected LoadLatest to fail closed as stale on revalidation error, got art=%+v err=%v", staleArt, staleErr)
	}
}

func TestPublishPromotionWindowAndGateCompleteness(t *testing.T) {
	projectsDir := t.TempDir()
	store := &memProjectStore{projects: map[string]domain.Project{
		"p-win": {ID: "p-win", Name: "WinApp", Kind: "frontend", StackID: "react", Data: validFrontendProjectJSON("p-win", "V1")},
	}}

	fullRes := func(files []toolchain.File) toolchain.VerifyResult {
		return toolchain.VerifyResult{
			OK:    true,
			Files: files,
			Steps: []toolchain.VerifyStep{
				{Name: "Biome Lint", OK: true},
				{Name: "Vite Build", OK: true},
				{Name: "Vitest", OK: true},
				{Name: "Playwright Browser", OK: true},
			},
			Cases:    []toolchain.TestCaseOutcome{{SuiteID: "su-home", CaseID: "c-1", Status: "passed"}, {SuiteID: "su-act", CaseID: "c-2", Status: "passed"}},
			Coverage: &toolchain.FlowCoverageRun{Nodes: map[string][]string{"act-init": {"n-1", "n-msg", "n-2"}}, Assertions: 2, CaseAssertions: map[string]int{"c-1": 1, "c-2": 1}},
			Browser:  &toolchain.BrowserCheck{OK: true, Viewports: []string{"1440x900", "390x844"}, Routes: []string{"/"}},
			Audit:    &toolchain.DependencyAuditReport{OK: true},
		}
	}

	// 1. Desktop-only browser report must block publish.
	svcDeskOnly := NewService(Dependencies{
		Projects:    store,
		ProjectsDir: projectsDir,
		Sandbox: &stubSandbox{fn: func(_ context.Context, _ string, files []toolchain.File, _ []string) (toolchain.VerifyResult, error) {
			res := fullRes(files)
			res.Browser = &toolchain.BrowserCheck{OK: true, Viewports: []string{"1440x900"}, Routes: []string{"/"}}
			return res, nil
		}},
	})
	deskArt, err := svcDeskOnly.Publish(context.Background(), Request{ProjectID: "p-win", AccountID: "u1", Trigger: "studio"})
	if err != nil || deskArt.Verified || deskArt.PublishReady {
		t.Fatalf("expected desktop-only browser check to block publish, got err=%v art=%+v", err, deskArt)
	}

	// 2. Missing structured Audit (even with passing Audit step) must block publish.
	svcNoAudit := NewService(Dependencies{
		Projects:    store,
		ProjectsDir: projectsDir,
		Sandbox: &stubSandbox{fn: func(_ context.Context, _ string, files []toolchain.File, _ []string) (toolchain.VerifyResult, error) {
			res := fullRes(files)
			res.Audit = nil
			res.Steps = append(res.Steps, toolchain.VerifyStep{Name: "Dependency Audit", OK: true})
			return res, nil
		}},
	})
	noAuditArt, err := svcNoAudit.Publish(context.Background(), Request{ProjectID: "p-win", AccountID: "u1", Trigger: "studio"})
	if err != nil || noAuditArt.Verified || noAuditArt.PublishReady {
		t.Fatalf("expected missing structured Audit to block publish, got err=%v art=%+v", err, noAuditArt)
	}

	// 3. First valid publish promotes V1.
	svc := NewService(Dependencies{
		Projects:    store,
		ProjectsDir: projectsDir,
		Sandbox: &stubSandbox{fn: func(_ context.Context, _ string, files []toolchain.File, _ []string) (toolchain.VerifyResult, error) {
			return fullRes(files), nil
		}},
	})
	v1Art, err := svc.Publish(context.Background(), Request{ProjectID: "p-win", AccountID: "u1", Trigger: "studio"})
	if err != nil || !v1Art.Verified || !v1Art.PublishReady {
		t.Fatalf("v1 publish failed: err=%v art=%+v", err, v1Art)
	}

	// 4. Concurrent edit right at promotion boundary (after staging, before current.json) must mark V2 stale and preserve V1.
	t.Cleanup(func() { promoteRevalidateHook = nil })
	promoteRevalidateHook = func() {
		store.set(domain.Project{ID: "p-win", Name: "WinApp", Kind: "frontend", StackID: "react", Data: validFrontendProjectJSON("p-win", "V2-raced")})
	}
	v2Art, err := svc.Publish(context.Background(), Request{ProjectID: "p-win", AccountID: "u1", Trigger: "studio"})
	promoteRevalidateHook = nil
	if err != nil || !v2Art.Stale || v2Art.PublishReady || (v2Art.VerificationReceipt != nil && v2Art.VerificationReceipt.Applied) {
		t.Fatalf("expected stale non-applied artifact on promotion-window race, got err=%v art=%+v", err, v2Art)
	}
	rawPtr, err := os.ReadFile(filepath.Join(projectsDir, "p-win", "published", "current.json"))
	if err != nil {
		t.Fatalf("read current.json: %v", err)
	}
	var ptr CurrentPointer
	_ = json.Unmarshal(rawPtr, &ptr)
	if ptr.GenerationID != v1Art.GenerationID {
		t.Fatalf("expected current.json to remain at v1 %q, got %q", v1Art.GenerationID, ptr.GenerationID)
	}
}

func TestPublishCoordinatesWithFileProjectStoreMutationLock(t *testing.T) {
	projectsDir := t.TempDir()
	fps, err := store.NewFileProjectStore(projectsDir)
	if err != nil {
		t.Fatalf("NewFileProjectStore: %v", err)
	}
	ctx := context.Background()
	if err := fps.CreateProject(ctx, &domain.Project{
		ID:      "p-lock",
		Name:    "LockApp",
		Kind:    "frontend",
		StackID: "react",
		Data:    validFrontendProjectJSON("p-lock", "V1"),
	}); err != nil {
		t.Fatalf("CreateProject: %v", err)
	}

	svc := NewService(Dependencies{
		Projects:    fps,
		ProjectsDir: projectsDir,
		Sandbox: &stubSandbox{fn: func(_ context.Context, _ string, files []toolchain.File, _ []string) (toolchain.VerifyResult, error) {
			return toolchain.VerifyResult{
				OK:    true,
				Files: files,
				Steps: []toolchain.VerifyStep{
					{Name: "Biome Lint", OK: true},
					{Name: "Vite Build", OK: true},
					{Name: "Vitest", OK: true},
					{Name: "Playwright Browser", OK: true},
				},
				Cases:    []toolchain.TestCaseOutcome{{SuiteID: "su-home", CaseID: "c-1", Status: "passed"}, {SuiteID: "su-act", CaseID: "c-2", Status: "passed"}},
				Coverage: &toolchain.FlowCoverageRun{Nodes: map[string][]string{"act-init": {"n-1", "n-msg", "n-2"}}, Assertions: 2, CaseAssertions: map[string]int{"c-1": 1, "c-2": 1}},
				Browser:  &toolchain.BrowserCheck{OK: true, Viewports: []string{"1440x900", "390x844"}, Routes: []string{"/"}},
				Audit:    &toolchain.DependencyAuditReport{OK: true},
			}, nil
		}},
	})

	// Launch a concurrent SaveProjectWithRevision AFTER the digest check and BEFORE current.json is written.
	// Because PersistAndPromote holds FileProjectStore's exclusive mutation lock across both, the save
	// must block until current.json is written, and v1 promotion completes cleanly without interleaving.
	t.Cleanup(func() { promoteAfterCheckHook = nil })
	saveDone := make(chan error, 1)
	saveStarted := make(chan struct{})
	promoteAfterCheckHook = func() {
		close(saveStarted)
		go func() {
			v1 := int64(1)
			_, _, sErr := fps.SaveProjectWithRevision(ctx, domain.Project{
				ID:      "p-lock",
				Name:    "LockApp",
				Kind:    "frontend",
				StackID: "react",
				Data:    validFrontendProjectJSON("p-lock", "V2-concurrent"),
			}, &v1)
			saveDone <- sErr
		}()
	}

	v1Art, err := svc.Publish(ctx, Request{ProjectID: "p-lock", AccountID: "u1", Trigger: "studio"})
	promoteAfterCheckHook = nil
	if err != nil || !v1Art.Verified || !v1Art.PublishReady {
		t.Fatalf("expected v1 publish to succeed atomically under lock, got err=%v art=%+v", err, v1Art)
	}
	<-saveStarted
	if sErr := <-saveDone; sErr != nil {
		t.Fatalf("concurrent save after lock release failed: %v", sErr)
	}

	// Once the concurrent save completes, LoadLatest must report the v1 artifact as stale.
	latest, _, err := svc.Store().LoadLatest(ctx, "p-lock", svc.RevalidateFunc("p-lock"))
	if err != nil || !latest.Stale || latest.PublishReady {
		t.Fatalf("expected v1 artifact to be marked stale after concurrent v2 save, got err=%v art=%+v", err, latest)
	}
}

type memMigrationStore struct {
	mu       sync.Mutex
	journals map[string][]domain.MigrationJournal
}

func (m *memMigrationStore) ListMigrations(_ context.Context, projectID string) ([]domain.MigrationJournal, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]domain.MigrationJournal, len(m.journals[projectID]))
	copy(out, m.journals[projectID])
	return out, nil
}

func (m *memMigrationStore) set(projectID string, list []domain.MigrationJournal) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.journals[projectID] = list
}

func TestPublishCoordinatesMutableDependencySnapshot(t *testing.T) {
	projectsDir := t.TempDir()
	assetsRoot := t.TempDir()
	fps, err := store.NewFileProjectStore(projectsDir)
	if err != nil {
		t.Fatalf("NewFileProjectStore: %v", err)
	}
	ctx := context.Background()

	dbDataV1 := `{"id":"db-dep","name":"InventoryDB","kind":"database","stackId":"sqlite","frameworkId":"sqlite","version":1,"elements":[{"id":"ent-db","kind":"entity","name":"Ledger","attributes":[{"id":"a-db-id","name":"id","dataType":"uuid","primaryKey":true}]}]}`
	dsDataV1 := `{"id":"ds-dep","name":"BrandTokens","kind":"design","stackId":"react","frameworkId":"react","version":1,"elements":[]}`
	assetDir := filepath.Join(assetsRoot, "p-deps")
	if err := os.MkdirAll(assetDir, 0o755); err != nil {
		t.Fatalf("mkdir assetDir: %v", err)
	}
	assetPath := filepath.Join(assetDir, "logo.png")
	if err := os.WriteFile(assetPath, []byte("asset-v1"), 0o644); err != nil {
		t.Fatalf("write asset: %v", err)
	}
	primaryData := `{
		"id":"p-deps","name":"FullApp","kind":"frontend","stackId":"react","frameworkId":"react","version":1,
		"imports":[{"projectId":"db-dep","entityId":"ent-db"}],
		"designSystemId":"ds-dep",
		"elements":[
			{"id":"ent-item","kind":"entity","name":"Item","attributes":[{"id":"a-id","name":"id","dataType":"uuid","primaryKey":true}]},
			{"id":"asset-logo","kind":"asset","name":"Logo","storageKey":"logo.png","mimeType":"image/png"},
			{"id":"act-init","kind":"clientAction","name":"Init","nodes":[{"id":"n-1","type":"start","name":"Start","x":0,"y":100},{"id":"n-msg","type":"feedbackMessage","name":"Msg","x":260,"y":100,"props":{"message":"\"Ready\"","severity":"info"}},{"id":"n-2","type":"end","name":"End","x":520,"y":100}],"edges":[{"id":"e-1","from":"n-1","port":"out","to":"n-msg"},{"id":"e-2","from":"n-msg","port":"out","to":"n-2"}]},
			{"id":"scr-home","kind":"screen","name":"Home","route":"/","widgets":[{"id":"w-1","type":"text","name":"Title","props":{"text":"\"Hello\""}}]},
			{"id":"su-home","kind":"testSuite","name":"Home","layer":"interface","targetId":"scr-home","cases":[{"id":"c-1","name":"renders","steps":[{"action":"expectText","target":"Hello"}]}]},
			{"id":"su-act","kind":"testSuite","name":"Init","layer":"logic","targetId":"act-init","cases":[{"id":"c-2","name":"runs","assertions":[{"kind":"feedbackContains","target":"message","expected":"Ready"}]}]}
		]
	}`

	for _, p := range []*domain.Project{
		{ID: "db-dep", Name: "InventoryDB", Kind: "database", StackID: "sqlite", Data: dbDataV1},
		{ID: "ds-dep", Name: "BrandTokens", Kind: "design", StackID: "react", Data: dsDataV1},
		{ID: "p-deps", Name: "FullApp", Kind: "frontend", StackID: "react", Data: primaryData},
	} {
		if err := fps.CreateProject(ctx, p); err != nil {
			t.Fatalf("CreateProject(%s): %v", p.ID, err)
		}
	}

	migStore := &memMigrationStore{journals: map[string][]domain.MigrationJournal{
		"db-dep": {{ID: "m1", ProjectID: "db-dep", Version: 1, Status: "applied", Summary: "init", Engine: "sqlite", StatementsJSON: `[{"upSql":"CREATE TABLE ledger(id TEXT PRIMARY KEY);"}]`}},
	}}

	svc := NewService(Dependencies{
		Projects:    fps,
		Migrations:  migStore,
		ProjectsDir: projectsDir,
		AssetsDir:   func(projectID string) string { return filepath.Join(assetsRoot, projectID) },
		Sandbox: &stubSandbox{fn: func(_ context.Context, _ string, files []toolchain.File, _ []string) (toolchain.VerifyResult, error) {
			return toolchain.VerifyResult{
				OK:    true,
				Files: files,
				Steps: []toolchain.VerifyStep{
					{Name: "Biome Lint", OK: true},
					{Name: "Vite Build", OK: true},
					{Name: "Vitest", OK: true},
					{Name: "Playwright Browser", OK: true},
				},
				Cases:    []toolchain.TestCaseOutcome{{SuiteID: "su-home", CaseID: "c-1", Status: "passed"}, {SuiteID: "su-act", CaseID: "c-2", Status: "passed"}},
				Coverage: &toolchain.FlowCoverageRun{Nodes: map[string][]string{"act-init": {"n-1", "n-msg", "n-2"}}, Assertions: 2, CaseAssertions: map[string]int{"c-1": 1, "c-2": 1}},
				Browser:  &toolchain.BrowserCheck{OK: true, Viewports: []string{"1440x900", "390x844"}, Routes: []string{"/"}},
				Audit:    &toolchain.DependencyAuditReport{OK: true},
			}, nil
		}},
	})

	// 1. Baseline publish succeeds and promotes v1.
	v1Art, err := svc.Publish(ctx, Request{ProjectID: "p-deps", AccountID: "u1", Trigger: "studio"})
	if err != nil || !v1Art.Verified || !v1Art.PublishReady {
		t.Fatalf("v1 publish failed: err=%v art=%+v", err, v1Art)
	}

	// 2. Imported DB dependency changes before promotion lock (primary project untouched) -> must mark stale and preserve v1.
	t.Cleanup(func() { promoteRevalidateHook = nil })
	dbVer := int64(1)
	promoteRevalidateHook = func() {
		dbDataV2 := `{"id":"db-dep","name":"InventoryDB","kind":"database","stackId":"sqlite","frameworkId":"sqlite","version":1,"elements":[{"id":"ent-db","kind":"entity","name":"LedgerV2","attributes":[{"id":"a-db-id","name":"id","dataType":"uuid","primaryKey":true}]}]}`
		if _, nv, sErr := fps.SaveProjectWithRevision(ctx, domain.Project{ID: "db-dep", Name: "InventoryDB", Kind: "database", StackID: "sqlite", Data: dbDataV2}, &dbVer); sErr != nil {
			t.Fatalf("save db-dep v2: %v", sErr)
		} else {
			dbVer = nv
		}
	}
	staleDBArt, err := svc.Publish(ctx, Request{ProjectID: "p-deps", AccountID: "u1", Trigger: "studio"})
	promoteRevalidateHook = nil
	if err != nil || !staleDBArt.Stale || staleDBArt.PublishReady || (staleDBArt.VerificationReceipt != nil && staleDBArt.VerificationReceipt.Applied) {
		t.Fatalf("expected stale artifact when imported DB changed, got err=%v art=%+v", err, staleDBArt)
	}

	// 3. Migration journal + external asset change before promotion lock -> must also mark stale.
	promoteRevalidateHook = func() {
		if wErr := os.WriteFile(assetPath, []byte("asset-v2"), 0o644); wErr != nil {
			t.Fatalf("write asset-v2: %v", wErr)
		}
		migStore.set("db-dep", []domain.MigrationJournal{
			{ID: "m1", ProjectID: "db-dep", Version: 1, Status: "applied", Summary: "init", Engine: "sqlite", StatementsJSON: `[{"upSql":"CREATE TABLE ledger(id TEXT PRIMARY KEY);"}]`},
			{ID: "m2", ProjectID: "db-dep", Version: 2, Status: "applied", Summary: "add col", Engine: "sqlite", StatementsJSON: `[{"upSql":"ALTER TABLE ledger ADD COLUMN note TEXT;"}]`},
		})
	}
	staleAssetArt, err := svc.Publish(ctx, Request{ProjectID: "p-deps", AccountID: "u1", Trigger: "studio"})
	promoteRevalidateHook = nil
	if err != nil || !staleAssetArt.Stale || staleAssetArt.PublishReady {
		t.Fatalf("expected stale artifact when asset/migration changed, got err=%v art=%+v", err, staleAssetArt)
	}

	// Verify current.json still points to v1.
	rawPtr, err := os.ReadFile(filepath.Join(projectsDir, "p-deps", "published", "current.json"))
	if err != nil {
		t.Fatalf("read current.json: %v", err)
	}
	var ptr CurrentPointer
	_ = json.Unmarshal(rawPtr, &ptr)
	if ptr.GenerationID != v1Art.GenerationID {
		t.Fatalf("expected current.json to stay at v1 %q, got %q", v1Art.GenerationID, ptr.GenerationID)
	}

	// 4. Concurrent dependency mutation AFTER full snapshot revalidation and BEFORE current.json write
	// must block on WithProjectsCommitLock (no deadlock, no interleaving), and afterwards LoadLatest sees stale.
	t.Cleanup(func() { promoteAfterCheckHook = nil })
	depSaveDone := make(chan error, 1)
	depSaveStarted := make(chan struct{})
	promoteAfterCheckHook = func() {
		close(depSaveStarted)
		go func() {
			dbDataV3 := `{"id":"db-dep","name":"InventoryDB","kind":"database","stackId":"sqlite","frameworkId":"sqlite","version":2,"elements":[{"id":"ent-db","kind":"entity","name":"LedgerV3","attributes":[{"id":"a-db-id","name":"id","dataType":"uuid","primaryKey":true}]}]}`
			_, _, sErr := fps.SaveProjectWithRevision(ctx, domain.Project{ID: "db-dep", Name: "InventoryDB", Kind: "database", StackID: "sqlite", Data: dbDataV3}, &dbVer)
			depSaveDone <- sErr
		}()
	}

	v4Art, err := svc.Publish(ctx, Request{ProjectID: "p-deps", AccountID: "u1", Trigger: "studio"})
	promoteAfterCheckHook = nil
	if err != nil || !v4Art.Verified || !v4Art.PublishReady {
		t.Fatalf("expected v4 publish to promote atomically under multi-project lock, got err=%v art=%+v", err, v4Art)
	}
	<-depSaveStarted
	if sErr := <-depSaveDone; sErr != nil {
		t.Fatalf("concurrent db-dep save after lock release failed: %v", sErr)
	}

	latest, _, err := svc.Store().LoadLatest(ctx, "p-deps", svc.RevalidateFunc("p-deps"))
	if err != nil || !latest.Stale || latest.PublishReady {
		t.Fatalf("expected v4 artifact to be marked stale after concurrent db-dep save, got err=%v art=%+v", err, latest)
	}
}

func TestPublishCoordinatesMigrationAndAssetMutationsAfterCheck(t *testing.T) {
	projectsDir := t.TempDir()
	assetsRoot := t.TempDir()
	fps, err := store.NewFileProjectStore(projectsDir)
	if err != nil {
		t.Fatalf("NewFileProjectStore: %v", err)
	}
	ctx := context.Background()

	dbData := `{"id":"db-dep","name":"InventoryDB","kind":"database","stackId":"sqlite","frameworkId":"sqlite","version":1,"elements":[{"id":"ent-db","kind":"entity","name":"Ledger","attributes":[{"id":"a-db-id","name":"id","dataType":"uuid","primaryKey":true}]}]}`
	assetDir := filepath.Join(assetsRoot, "p-coord")
	if err := os.MkdirAll(assetDir, 0o755); err != nil {
		t.Fatalf("mkdir assetDir: %v", err)
	}
	assetPath := filepath.Join(assetDir, "logo.png")
	if err := os.WriteFile(assetPath, []byte("asset-v1"), 0o644); err != nil {
		t.Fatalf("write asset: %v", err)
	}
	primaryData := `{
		"id":"p-coord","name":"CoordApp","kind":"frontend","stackId":"react","frameworkId":"react","version":1,
		"imports":[{"projectId":"db-dep","entityId":"ent-db"}],
		"elements":[
			{"id":"ent-item","kind":"entity","name":"Item","attributes":[{"id":"a-id","name":"id","dataType":"uuid","primaryKey":true}]},
			{"id":"asset-logo","kind":"asset","name":"Logo","storageKey":"logo.png","mimeType":"image/png"},
			{"id":"act-init","kind":"clientAction","name":"Init","nodes":[{"id":"n-1","type":"start","name":"Start","x":0,"y":100},{"id":"n-msg","type":"feedbackMessage","name":"Msg","x":260,"y":100,"props":{"message":"\"Ready\"","severity":"info"}},{"id":"n-2","type":"end","name":"End","x":520,"y":100}],"edges":[{"id":"e-1","from":"n-1","port":"out","to":"n-msg"},{"id":"e-2","from":"n-msg","port":"out","to":"n-2"}]},
			{"id":"scr-home","kind":"screen","name":"Home","route":"/","widgets":[{"id":"w-1","type":"text","name":"Title","props":{"text":"\"Hello\""}}]},
			{"id":"su-home","kind":"testSuite","name":"Home","layer":"interface","targetId":"scr-home","cases":[{"id":"c-1","name":"renders","steps":[{"action":"expectText","target":"Hello"}]}]},
			{"id":"su-act","kind":"testSuite","name":"Init","layer":"logic","targetId":"act-init","cases":[{"id":"c-2","name":"runs","assertions":[{"kind":"feedbackContains","target":"message","expected":"Ready"}]}]}
		]
	}`

	for _, p := range []*domain.Project{
		{ID: "db-dep", Name: "InventoryDB", Kind: "database", StackID: "sqlite", Data: dbData},
		{ID: "p-coord", Name: "CoordApp", Kind: "frontend", StackID: "react", Data: primaryData},
	} {
		if err := fps.CreateProject(ctx, p); err != nil {
			t.Fatalf("CreateProject(%s): %v", p.ID, err)
		}
	}

	migStore := &memMigrationStore{journals: map[string][]domain.MigrationJournal{
		"db-dep": {{ID: "m1", ProjectID: "db-dep", Version: 1, Status: "applied", Summary: "init", Engine: "sqlite", StatementsJSON: `[{"upSql":"CREATE TABLE ledger(id TEXT PRIMARY KEY);"}]`}},
	}}

	svc := NewService(Dependencies{
		Projects:    fps,
		Migrations:  migStore,
		ProjectsDir: projectsDir,
		AssetsDir:   func(projectID string) string { return filepath.Join(assetsRoot, projectID) },
		Sandbox: &stubSandbox{fn: func(_ context.Context, _ string, files []toolchain.File, _ []string) (toolchain.VerifyResult, error) {
			return toolchain.VerifyResult{
				OK:    true,
				Files: files,
				Steps: []toolchain.VerifyStep{
					{Name: "Biome Lint", OK: true},
					{Name: "Vite Build", OK: true},
					{Name: "Vitest", OK: true},
					{Name: "Playwright Browser", OK: true},
				},
				Cases:    []toolchain.TestCaseOutcome{{SuiteID: "su-home", CaseID: "c-1", Status: "passed"}, {SuiteID: "su-act", CaseID: "c-2", Status: "passed"}},
				Coverage: &toolchain.FlowCoverageRun{Nodes: map[string][]string{"act-init": {"n-1", "n-msg", "n-2"}}, Assertions: 2, CaseAssertions: map[string]int{"c-1": 1, "c-2": 1}},
				Browser:  &toolchain.BrowserCheck{OK: true, Viewports: []string{"1440x900", "390x844"}, Routes: []string{"/"}},
				Audit:    &toolchain.DependencyAuditReport{OK: true},
			}, nil
		}},
	})

	// 1. Migration journal mutation launched AFTER full snapshot check and BEFORE current.json write
	// must block on WithProjectsCommitLock until promotion completes, and afterwards LoadLatest sees stale.
	t.Cleanup(func() { promoteAfterCheckHook = nil })
	migDone := make(chan error, 1)
	migStarted := make(chan struct{})
	promoteAfterCheckHook = func() {
		close(migStarted)
		go func() {
			migDone <- fps.WithProjectsCommitLock(ctx, []string{"db-dep"}, func(_ map[string]*domain.Project) error {
				migStore.set("db-dep", []domain.MigrationJournal{
					{ID: "m1", ProjectID: "db-dep", Version: 1, Status: "applied", Summary: "init", Engine: "sqlite", StatementsJSON: `[{"upSql":"CREATE TABLE ledger(id TEXT PRIMARY KEY);"}]`},
					{ID: "m2", ProjectID: "db-dep", Version: 2, Status: "applied", Summary: "add col", Engine: "sqlite", StatementsJSON: `[{"upSql":"ALTER TABLE ledger ADD COLUMN note TEXT;"}]`},
				})
				return nil
			})
		}()
	}

	art1, err := svc.Publish(ctx, Request{ProjectID: "p-coord", AccountID: "u1", Trigger: "studio"})
	promoteAfterCheckHook = nil
	if err != nil || !art1.Verified || !art1.PublishReady {
		t.Fatalf("expected publish 1 to promote atomically under lock, got err=%v art=%+v", err, art1)
	}
	<-migStarted
	if mErr := <-migDone; mErr != nil {
		t.Fatalf("concurrent migration mutation failed: %v", mErr)
	}
	latestAfterMig, _, err := svc.Store().LoadLatest(ctx, "p-coord", svc.RevalidateFunc("p-coord"))
	if err != nil || !latestAfterMig.Stale || latestAfterMig.PublishReady {
		t.Fatalf("expected art1 to be stale after concurrent migration journal write, got err=%v art=%+v", err, latestAfterMig)
	}

	// 2. Asset write/delete mutation launched AFTER full snapshot check and BEFORE current.json write
	// must block on WithProjectsCommitLock until promotion completes, and afterwards LoadLatest sees stale.
	assetDone := make(chan error, 1)
	assetStarted := make(chan struct{})
	promoteAfterCheckHook = func() {
		close(assetStarted)
		go func() {
			assetDone <- fps.WithProjectsCommitLock(ctx, []string{"p-coord"}, func(_ map[string]*domain.Project) error {
				return os.Remove(assetPath)
			})
		}()
	}

	art2, err := svc.Publish(ctx, Request{ProjectID: "p-coord", AccountID: "u1", Trigger: "studio"})
	promoteAfterCheckHook = nil
	if err != nil || !art2.Verified || !art2.PublishReady {
		t.Fatalf("expected publish 2 to promote atomically under lock, got err=%v art=%+v", err, art2)
	}
	<-assetStarted
	if aErr := <-assetDone; aErr != nil {
		t.Fatalf("concurrent asset removal failed: %v", aErr)
	}
	latestAfterAsset, _, err := svc.Store().LoadLatest(ctx, "p-coord", svc.RevalidateFunc("p-coord"))
	if err != nil || !latestAfterAsset.Stale || latestAfterAsset.PublishReady {
		t.Fatalf("expected art2 to be stale after concurrent asset removal, got err=%v art=%+v", err, latestAfterAsset)
	}
}
