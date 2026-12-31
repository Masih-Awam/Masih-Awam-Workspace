package httpapi_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/dependency"
	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandbox"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

// fakeSandbox stands in for the sandbox service: the app only ever talks to it through this interface.
type fakeSandbox struct {
	mu                sync.Mutex
	err               error
	items             []projectdb.Item
	tests             []projectdb.Request
	saved             []projectdb.SaveConnection
	forgot            []string
	datas             []projectdb.DataRequest
	projects          []string
	result            projectdb.Result
	dataRes           projectdb.DataResult
	info              projectdb.ConnectionInfo
	installs          []string
	skips             []string
	depStarts         []dependency.Request
	depRetries        []string
	toolchainInstalls []string
}

func (f *fakeSandbox) List(context.Context) ([]projectdb.Item, error) { return f.items, f.err }
func (f *fakeSandbox) RecheckConnectors(ctx context.Context) ([]projectdb.Item, error) {
	return f.List(ctx)
}
func (f *fakeSandbox) RecheckToolchains(ctx context.Context) ([]toolchain.Item, error) {
	return f.ListToolchains(ctx)
}
func (f *fakeSandbox) StartDependencyOperation(_ context.Context, req dependency.Request) (dependency.Operation, error) {
	f.mu.Lock()
	f.depStarts = append(f.depStarts, req)
	f.mu.Unlock()
	op := dependency.Operation{ID: "op-fake", Kind: req.Kind, TargetID: req.TargetID, Action: req.Action, RequestedProfiles: req.Profiles, Status: dependency.StatusQueued, Phase: dependency.PhasePreflight, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}
	return op, f.err
}
func (f *fakeSandbox) ListDependencyOperations(_ context.Context, _ dependency.Kind, _ string, _ int) ([]dependency.Operation, error) {
	if f.err != nil {
		return nil, f.err
	}
	return []dependency.Operation{}, nil
}
func (f *fakeSandbox) GetDependencyOperation(_ context.Context, id string, _ int64) (dependency.Operation, error) {
	if f.err != nil {
		return dependency.Operation{}, f.err
	}
	return dependency.Operation{ID: id, Status: dependency.StatusSucceeded, Phase: dependency.PhaseComplete}, nil
}
func (f *fakeSandbox) RetryDependencyOperation(ctx context.Context, id string) (dependency.Operation, error) {
	f.mu.Lock()
	f.depRetries = append(f.depRetries, id)
	f.mu.Unlock()
	op, err := f.StartDependencyOperation(ctx, dependency.Request{Kind: dependency.KindConnector, TargetID: "postgres", Action: dependency.ActionRepair})
	op.PreviousOperationID = id
	return op, err
}
func (f *fakeSandbox) Install(_ context.Context, engine string) (projectdb.Item, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.installs = append(f.installs, engine)
	return projectdb.Item{Engine: engine, Installed: "1.0.0", Bundled: "1.0.0"}, f.err
}
func (f *fakeSandbox) Skip(_ context.Context, engine string) (projectdb.Item, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.skips = append(f.skips, engine)
	return projectdb.Item{Engine: engine, Update: true, Skipped: true}, f.err
}
func (f *fakeSandbox) Test(_ context.Context, req projectdb.Request) (projectdb.Result, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.tests = append(f.tests, req)
	return f.result, f.err
}
func (f *fakeSandbox) SaveConnection(_ context.Context, project string, in projectdb.SaveConnection) (projectdb.ConnectionInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.saved = append(f.saved, in)
	f.projects = append(f.projects, project)
	return f.info, f.err
}
func (f *fakeSandbox) Connection(_ context.Context, project string) (projectdb.ConnectionInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.projects = append(f.projects, project)
	return f.info, f.err
}
func (f *fakeSandbox) DeleteConnection(_ context.Context, project string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.forgot = append(f.forgot, project)
	return f.err
}
func (f *fakeSandbox) Data(_ context.Context, project string, req projectdb.DataRequest) (projectdb.DataResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.datas = append(f.datas, req)
	f.projects = append(f.projects, project)
	return f.dataRes, f.err
}
func (f *fakeSandbox) ListToolchains(context.Context) ([]toolchain.Item, error) {
	return []toolchain.Item{{Stack: "nodejs", Name: "Node.js 26", Bundled: "26.14.0", Tools: []string{"node", "biome", "tsc", "vitest"}}}, f.err
}
func (f *fakeSandbox) Readiness(context.Context) (toolchain.ReadinessStatus, error) {
	return toolchain.ReadinessStatus{Live: true, Authenticated: true, RunnerConfigured: true, RunnerReady: f.err == nil, Ready: f.err == nil}, f.err
}
func (f *fakeSandbox) InstallToolchain(_ context.Context, stack string, profiles ...string) (toolchain.Item, error) {
	f.mu.Lock()
	f.toolchainInstalls = append(f.toolchainInstalls, stack)
	f.mu.Unlock()
	return toolchain.Item{Stack: stack, Name: "Node.js 26", Bundled: "26.14.0", Installed: "26.14.0", Profiles: profiles, Tools: []string{"node", "biome", "tsc", "vitest"}}, f.err
}
func (f *fakeSandbox) VerifyToolchain(_ context.Context, _ string, files []toolchain.File, routes []string) (toolchain.VerifyResult, error) {
	var browser *toolchain.BrowserCheck
	steps := []toolchain.VerifyStep{
		{ID: "lint", Name: "Biome Format & Lint", OK: true},
		{ID: "typecheck", Name: "TypeScript Typecheck", OK: true},
		{ID: "tests", Name: "Vitest Unit Tests", OK: true},
		{ID: "build", Name: "Production Build", OK: true},
		{ID: "audit", Name: "Dependency Security Audit", OK: true},
	}
	if len(routes) > 0 {
		browser = &toolchain.BrowserCheck{OK: true, Viewports: []string{"1440x900", "390x844"}, Routes: routes}
		steps = append(steps, toolchain.VerifyStep{ID: "browser", Name: "Playwright Browser Check", OK: true})
	}
	return toolchain.VerifyResult{
		OK:      true,
		Files:   files,
		Steps:   steps,
		Browser: browser,
		Audit:   &toolchain.DependencyAuditReport{OK: true},
		Cases: []toolchain.TestCaseOutcome{
			{SuiteID: "su-home", CaseID: "c-1", Status: "passed"},
			{SuiteID: "su-act", CaseID: "c-2", Status: "passed"},
		},
		Coverage: &toolchain.FlowCoverageRun{
			Nodes:          map[string][]string{"act-init": {"n-1", "n-msg", "n-2"}},
			Assertions:     2,
			CaseAssertions: map[string]int{"c-1": 1, "c-2": 1},
		},
	}, f.err
}
func (f *fakeSandbox) RunToolchainTests(_ context.Context, _ string, _ []toolchain.File, _ string) (toolchain.TestRunResult, error) {
	return toolchain.TestRunResult{OK: true, Cases: []toolchain.TestCaseOutcome{}}, f.err
}
func (f *fakeSandbox) AuditToolchain(_ context.Context, _ string, _ string) (toolchain.DependencyAuditReport, error) {
	return toolchain.DependencyAuditReport{OK: true}, f.err
}
func (f *fakeSandbox) StartRuntime(_ context.Context, project string, _ toolchain.RuntimeStartRequest) (toolchain.RuntimeStatus, error) {
	return toolchain.RuntimeStatus{ProjectID: project, Stack: "nodejs", Running: true, Port: 41234}, f.err
}
func (f *fakeSandbox) StopRuntime(_ context.Context, project string) (toolchain.RuntimeStatus, error) {
	return toolchain.RuntimeStatus{ProjectID: project, Stack: "nodejs", Running: false}, f.err
}
func (f *fakeSandbox) RuntimeStatus(_ context.Context, project string) (toolchain.RuntimeStatus, error) {
	return toolchain.RuntimeStatus{ProjectID: project, Stack: "nodejs", Running: false}, f.err
}
func (f *fakeSandbox) ListRuntimeStatuses(_ context.Context) ([]toolchain.RuntimeStatus, error) {
	return []toolchain.RuntimeStatus{}, f.err
}
func (f *fakeSandbox) ProxyRuntime(_ context.Context, _, _, _, _ string, _ http.Header, _ []byte) (*http.Response, error) {
	return nil, f.err
}

func newSandboxEnv(t *testing.T) (*env, *fakeSandbox) {
	t.Helper()
	fake := &fakeSandbox{
		items:   []projectdb.Item{{Engine: "postgres", Name: "PostgreSQL", Bundled: "1.0.0"}},
		result:  projectdb.Result{OK: true, Message: "Connected to PostgreSQL 17.", Schemas: []string{"public"}},
		dataRes: projectdb.DataResult{OK: true, Exists: true, Writable: true, Total: 1},
		info:    projectdb.ConnectionInfo{Engine: "postgres", Host: "shared-postgres", Database: "shared", HasPassword: true},
	}
	return newEnv(t, httpapi.Options{Sandbox: fake}), fake
}

func (e *env) signedIn() {
	e.t.Helper()
	ctx := context.Background()
	user, err := e.svc.Authenticate(ctx, configEmail, configPassword)
	if err != nil {
		e.t.Fatalf("signedIn authenticate: %v", err)
	}
	raw, _, err := e.svc.CreateSession(ctx, user.ID)
	if err != nil {
		e.t.Fatalf("signedIn create session: %v", err)
	}
	e.jar["mawam_session"] = raw
}

func (e *env) post(path, body string, hdr map[string]string) (int, map[string]any) {
	e.t.Helper()
	if hdr == nil {
		hdr = map[string]string{"Origin": issuer}
	}
	r := e.apiCall("POST", path, body, hdr)
	var res map[string]any
	_ = json.Unmarshal([]byte(readBody(r)), &res)
	return r.StatusCode, res
}

const testBody = `{"engine":"postgres","host":"shared-postgres","port":5432,"database":"shared","username":"postgres","password":"secret-pw","ssl":{"mode":"disable"}}`
const dataBody = `{"action":"list","table":"Country","limit":50,"connection":{"engine":"postgres","host":"169.254.169.254","password":"attacker"},"schema":"attacker"}`
const saveBody = `{"engine":"postgres","host":"shared-postgres","port":5432,"database":"shared","username":"postgres","password":"secret-pw","ssl":{"mode":"disable"},"schema":"public"}`

func TestEverySandboxRouteNeedsASession(t *testing.T) {
	e, fake := newSandboxEnv(t)
	for _, call := range [][2]string{
		{"GET", "/api/v1/connectors"}, {"POST", "/api/v1/connectors/postgres/install"}, {"POST", "/api/v1/connectors/postgres/skip"},
		{"POST", "/api/v1/db/test"}, {"POST", "/api/v1/projects/p1/data"},
		{"PUT", "/api/v1/projects/p1/connection"}, {"GET", "/api/v1/projects/p1/connection"}, {"DELETE", "/api/v1/projects/p1/connection"},
	} {
		body := ""
		if call[0] != "GET" {
			body = "{}"
		}
		if r := e.apiCall(call[0], call[1], body, map[string]string{"Origin": issuer}); r.StatusCode != 401 {
			t.Errorf("%s %s without a session: %d, want 401", call[0], call[1], r.StatusCode)
		}
	}
	if len(fake.tests)+len(fake.datas)+len(fake.saved)+len(fake.forgot)+len(fake.installs)+len(fake.skips) != 0 {
		t.Fatal("nothing may reach the sandbox without a session")
	}
}

func TestSandboxPostsRefuseForgeries(t *testing.T) {
	e, fake := newSandboxEnv(t)
	e.signedIn()
	for _, path := range []string{"/api/v1/connectors/postgres/install", "/api/v1/connectors/postgres/skip", "/api/v1/db/test", "/api/v1/projects/p1/data"} {
		if r := e.apiCall("POST", path, "{}", map[string]string{"Origin": "https://evil.example"}); r.StatusCode != 403 {
			t.Errorf("%s foreign Origin: %d, want 403", path, r.StatusCode)
		}
		if r := e.apiCall("POST", path, "{}", map[string]string{"Sec-Fetch-Site": "cross-site"}); r.StatusCode != 403 {
			t.Errorf("%s cross-site: %d, want 403", path, r.StatusCode)
		}
		if r := e.do("POST", path, nil, map[string]string{"Origin": issuer}); r.StatusCode != 415 {
			t.Errorf("%s not JSON: %d, want 415", path, r.StatusCode)
		}
	}
	if len(fake.tests)+len(fake.datas)+len(fake.saved)+len(fake.forgot)+len(fake.installs)+len(fake.skips) != 0 {
		t.Fatal("a forged request must never reach the sandbox")
	}
}

func TestConnectorsListInstallAndSkip(t *testing.T) {
	e, fake := newSandboxEnv(t)
	e.signedIn()
	r := e.apiCall("GET", "/api/v1/connectors", "", nil)
	var items []projectdb.Item
	if err := json.Unmarshal([]byte(readBody(r)), &items); err != nil || r.StatusCode != 200 || len(items) != 1 || items[0].Engine != "postgres" {
		t.Fatalf("%d %v", r.StatusCode, err)
	}
	if r.Header.Get("Cache-Control") != "no-store" {
		t.Errorf("the state of a connector must not be cached: %q", r.Header.Get("Cache-Control"))
	}
	if status, body := e.post("/api/v1/connectors/postgres/install", "{}", nil); status != 200 || body["installed"] != "1.0.0" {
		t.Fatalf("install: %d %v", status, body)
	}
	if status, body := e.post("/api/v1/connectors/postgres/skip", "{}", nil); status != 200 || body["skipped"] != true {
		t.Fatalf("skip: %d %v", status, body)
	}
	if strings.Join(fake.installs, ",") != "postgres" || strings.Join(fake.skips, ",") != "postgres" {
		t.Fatalf("installs %v skips %v", fake.installs, fake.skips)
	}
}

func TestSandboxFailuresBecomeClearAnswers(t *testing.T) {
	e, fake := newSandboxEnv(t)
	e.signedIn()
	seedProject(t, e, "p1", "backend", `{"id":"p1","name":"P1","kind":"backend","stackId":"nodejs","frameworkId":"express","elements":[]}`)
	cases := map[error]struct {
		status int
		code   string
	}{
		sandbox.ErrNotInstalled:      {409, "not_installed"},
		sandbox.ErrNoConnection:      {409, "no_connection"},
		sandbox.ErrBadRequest:        {400, "invalid_request"},
		sandbox.ErrUnknownEngine:     {404, "unknown_engine"},
		sandbox.ErrNothingToSkip:     {409, "nothing_to_skip"},
		sandbox.ErrNotConfigured:     {503, "sandbox_not_configured"},
		sandbox.ErrUnavailable:       {503, "sandbox_unavailable"},
		sandbox.ErrFailed:            {503, "sandbox_unavailable"},
		sandbox.ErrEgressUnavailable: {502, "sandbox_egress_unavailable"},
		sandbox.ErrToolchainChecksum: {502, "toolchain_checksum_mismatch"},
		sandbox.ErrToolchainDownload: {502, "toolchain_download_failed"},
	}
	for err, want := range cases {
		fake.err = err
		for _, path := range []string{"/api/v1/connectors/postgres/install", "/api/v1/db/test", "/api/v1/projects/p1/data"} {
			body := "{}"
			if path == "/api/v1/db/test" {
				body = testBody
			}
			status, res := e.post(path, body, nil)
			if status != want.status || res["error"] != want.code {
				t.Errorf("%v on %s: %d %v, want %d %s", err, path, status, res, want.status, want.code)
			}
		}
		if r := e.apiCall("GET", "/api/v1/connectors", "", nil); r.StatusCode != want.status {
			t.Errorf("%v on list: %d, want %d", err, r.StatusCode, want.status)
		}
	}
}

func TestDBTestGoesThroughTheSandbox(t *testing.T) {
	e, fake := newSandboxEnv(t)
	e.signedIn()
	status, res := e.post("/api/v1/db/test", testBody, nil)
	if status != 200 || res["ok"] != true || res["message"] != "Connected to PostgreSQL 17." {
		t.Fatalf("%d %v", status, res)
	}
	if len(fake.tests) != 1 || fake.tests[0].Host != "shared-postgres" || fake.tests[0].Password != "secret-pw" {
		t.Fatalf("the sandbox must receive the whole request, password included: %+v", fake.tests)
	}
	if status, _ := e.post("/api/v1/db/test", "{bad", nil); status != 400 {
		t.Errorf("bad body: %d, want 400", status)
	}
}

func TestSavingAConnectionNeverEchoesTheSecret(t *testing.T) {
	e, fake := newSandboxEnv(t)
	e.signedIn()
	seedProject(t, e, "shared-data", "database", `{"id":"shared-data","name":"Shared Data","kind":"database","stackId":"postgres","elements":[]}`)
	r := e.apiCall("PUT", "/api/v1/projects/shared-data/connection", saveBody, map[string]string{"Origin": issuer})
	raw := readBody(r)
	if r.StatusCode != 200 || strings.Contains(raw, "secret-pw") || !strings.Contains(raw, `"hasPassword":true`) {
		t.Fatalf("%d %s", r.StatusCode, raw)
	}
	if len(fake.saved) != 1 || fake.saved[0].Password != "secret-pw" || fake.saved[0].Schema != "public" || fake.projects[0] != "shared-data" {
		t.Fatalf("the sandbox gets the secret, for that project: %+v %v", fake.saved, fake.projects)
	}
	g := e.apiCall("GET", "/api/v1/projects/shared-data/connection", "", nil)
	if graw := readBody(g); g.StatusCode != 200 || strings.Contains(graw, "secret") || g.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("reading back: %d %s %q", g.StatusCode, graw, g.Header.Get("Cache-Control"))
	}
	if r := e.apiCall("DELETE", "/api/v1/projects/shared-data/connection", "{}", map[string]string{"Origin": issuer}); r.StatusCode != 204 || len(fake.forgot) != 1 {
		t.Fatalf("delete: %d %v", r.StatusCode, fake.forgot)
	}
	if status, _ := e.post("/api/v1/projects/shared-data/connection", "{}", nil); status != 404 && status != 405 {
		t.Errorf("only PUT, GET and DELETE exist: %d", status)
	}
}

func TestDataGoesThroughTheSandboxWithoutBrowserCredentials(t *testing.T) {
	e, fake := newSandboxEnv(t)
	e.signedIn()
	seedProject(t, e, "shared-data", "database", `{"id":"shared-data","name":"Shared Data","kind":"database","stackId":"postgres","elements":[]}`)
	status, res := e.post("/api/v1/projects/shared-data/data", dataBody, nil)
	if status != 200 || res["ok"] != true || res["total"] != float64(1) {
		t.Fatalf("%d %v", status, res)
	}
	if len(fake.datas) != 1 || fake.datas[0].Action != "list" || fake.datas[0].Table != "Country" || fake.projects[0] != "shared-data" {
		t.Fatalf("%+v %v", fake.datas, fake.projects)
	}
	if got := fake.datas[0]; got.Connection != (projectdb.Request{}) || len(got.RollbackStatements) != 0 {
		t.Fatalf("whatever credentials or rollback statements the browser sent must not be passed on: %+v", got)
	}
	if status, _ := e.post("/api/v1/projects/shared-data/data", "{bad", nil); status != 400 {
		t.Errorf("bad body: %d, want 400", status)
	}
}

func TestWithoutASandboxTheAppSaysSo(t *testing.T) {
	e := newEnv(t, httpapi.Options{})
	e.signedIn()
	if r := e.apiCall("GET", "/api/v1/connectors", "", nil); r.StatusCode != 503 || !strings.Contains(readBody(r), "sandbox_not_configured") {
		t.Fatalf("list without a sandbox: %d", r.StatusCode)
	}
}

func TestSandboxBadRequestReturnsRFC9457Problem(t *testing.T) {
	e, fake := newSandboxEnv(t)
	e.signedIn()
	seedProject(t, e, "shared-data", "database", `{"id":"shared-data","name":"Shared Data","kind":"database","stackId":"postgres","elements":[]}`)
	fake.err = fmt.Errorf("%w: runtime failed readiness check", sandbox.ErrBadRequest)
	r := e.apiCall("POST", "/api/v1/projects/shared-data/runtime/stop", "{}", map[string]string{"Origin": issuer})
	raw := readBody(r)
	if r.StatusCode != 400 {
		t.Fatalf("expected 400, got %d: %s", r.StatusCode, raw)
	}
	if ct := r.Header.Get("Content-Type"); !strings.Contains(ct, "application/problem+json") {
		t.Fatalf("expected application/problem+json, got %q", ct)
	}
	if !strings.Contains(raw, `"code":"invalid_request"`) {
		t.Fatalf("expected invalid_request code in RFC 9457 problem, got %s", raw)
	}
}

func TestInstallToolchainForwardsProfiles_MA18(t *testing.T) {
	e, _ := newSandboxEnv(t)
	e.signedIn()

	status, res := e.post("/api/v1/toolchains/nodejs/install", `{"profiles":["frontend","fullstack"]}`, nil)
	if status != 200 {
		t.Fatalf("expected 200, got %d: %v", status, res)
	}
	profiles, ok := res["profiles"].([]any)
	if !ok || len(profiles) != 2 || profiles[0] != "frontend" || profiles[1] != "fullstack" {
		t.Fatalf("expected echoed profiles [frontend fullstack], got %v", res["profiles"])
	}

	// Empty body with application/json header still works for backward compatibility.
	r := e.apiCall("POST", "/api/v1/toolchains/nodejs/install", "", map[string]string{
		"Origin":       issuer,
		"Content-Type": "application/json",
	})
	if r.StatusCode != 200 {
		t.Fatalf("expected 200 with empty body, got %d: %s", r.StatusCode, readBody(r))
	}

	// Invalid JSON body returns 400.
	status, _ = e.post("/api/v1/toolchains/nodejs/install", "{invalid", nil)
	if status != 400 {
		t.Fatalf("expected 400 with invalid body, got %d", status)
	}
}
