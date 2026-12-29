package sandboxd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandbox"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

func setupFakeToolchainBin(t *testing.T, stateDir string, withFrontend bool) string {
	t.Helper()
	stackDir := filepath.Join(stateDir, "toolchains", "nodejs")
	nodeBinDir := filepath.Join(stackDir, "runtime", "bin")
	binDir := filepath.Join(stackDir, "node_modules", ".bin")
	if err := os.MkdirAll(nodeBinDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// Create fake executables that quickly succeed or emit canned reports.
	writeExec := func(dir, name, script string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeExec(nodeBinDir, "node", "#!/bin/sh\nexit 0\n")
	writeExec(nodeBinDir, "npm", "#!/bin/sh\nexit 0\n")
	writeExec(binDir, "biome", "#!/bin/sh\nexit 0\n")
	writeExec(binDir, "tsc", "#!/bin/sh\nexit 0\n")
	writeExec(binDir, "vite", "#!/bin/sh\nmkdir -p dist\necho '<html></html>' > dist/index.html\nexit 0\n")
	writeExec(binDir, "vitest", `#!/bin/sh
OUT=""
for a in "$@"; do
  case "$a" in
    --outputFile.json=*) OUT="${a#--outputFile.json=}" ;;
    --outputFile=*) OUT="${a#--outputFile=}" ;;
  esac
done
if [ -n "$OUT" ]; then
  cat >"$OUT" <<'JSON'
{"numTotalTests":1,"numPassedTests":1,"numFailedTests":0,"success":true,"testResults":[{"assertionResults":[{"ancestorTitles":["[suite:s1] Auth"],"fullName":"Auth [case:c1] works","status":"passed","title":"[case:c1] works","duration":4.5}]}]}
JSON
fi
cat >".mawam-coverage.json" <<'COV'
{"totalFlows":1,"coveredFlows":1}
COV
exit 0
`)
	if withFrontend {
		for _, pkg := range toolchain.NodeFrontendPackages {
			p := filepath.Join(stackDir, "node_modules", filepath.FromSlash(pkg))
			if err := os.MkdirAll(p, 0o755); err != nil {
				t.Fatal(err)
			}
		}
	}
	return stackDir
}

func markToolchainInstalled(t *testing.T, ts *ToolchainStore, stack, ver string) {
	t.Helper()
	m, err := ts.load()
	if err != nil {
		t.Fatal(err)
	}
	m[stack] = toolchainState{Installed: ver, Verified: true, ProbeVersion: ver, PlatformOS: runtime.GOOS, PlatformArch: runtime.GOARCH, HealthCheckedAt: "2026-12-28T00:00:00Z"}
	if err := ts.save(m); err != nil {
		t.Fatal(err)
	}
}

func TestMapLocalError(t *testing.T) {
	cases := []struct {
		in   error
		want error
	}{
		{nil, nil},
		{ErrUnknownEngine, sandbox.ErrUnknownEngine},
		{ErrNotInstalled, sandbox.ErrNotInstalled},
		{ErrNothingToSkip, sandbox.ErrNothingToSkip},
		{ErrUnknownToolchain, sandbox.ErrUnknownToolchain},
		{ErrToolchainNotInstalled, sandbox.ErrToolchainNotInstalled},
		{ErrToolchainEgress, sandbox.ErrEgressUnavailable},
		{ErrToolchainChecksum, sandbox.ErrToolchainChecksum},
		{ErrToolchainDownload, sandbox.ErrToolchainDownload},
		{ErrNoConnection, sandbox.ErrNoConnection},
		{ErrBadProject, sandbox.ErrBadRequest},
		{context.DeadlineExceeded, context.DeadlineExceeded},
	}
	for _, tc := range cases {
		got := mapLocalError(tc.in)
		if !errors.Is(got, tc.want) {
			t.Errorf("mapLocalError(%v) = %v, want %v", tc.in, got, tc.want)
		}
	}
	other := errors.New("boom")
	if !errors.Is(mapLocalError(other), other) {
		t.Fatalf("expected passthrough of arbitrary error")
	}
}

func TestLocalSandboxNilGuards(t *testing.T) {
	ctx := context.Background()
	var nilLS *LocalSandbox
	emptyLS := NewLocalSandbox(nil)
	noConnsLS := NewLocalSandbox(&Daemon{})

	for _, ls := range []*LocalSandbox{nilLS, emptyLS, noConnsLS} {
		if _, err := ls.List(ctx); !errors.Is(err, sandbox.ErrNotConfigured) {
			t.Errorf("List: got %v", err)
		}
		if _, err := ls.Install(ctx, "sqlite"); !errors.Is(err, sandbox.ErrNotConfigured) {
			t.Errorf("Install: got %v", err)
		}
		if _, err := ls.Skip(ctx, "sqlite"); !errors.Is(err, sandbox.ErrNotConfigured) {
			t.Errorf("Skip: got %v", err)
		}
		if _, err := ls.Test(ctx, projectdb.Request{Engine: "sqlite"}); !errors.Is(err, sandbox.ErrNotConfigured) {
			t.Errorf("Test: got %v", err)
		}
		if _, err := ls.SaveConnection(ctx, "p1", projectdb.SaveConnection{}); !errors.Is(err, sandbox.ErrNotConfigured) {
			t.Errorf("SaveConnection: got %v", err)
		}
		if _, err := ls.Connection(ctx, "p1"); !errors.Is(err, sandbox.ErrNotConfigured) {
			t.Errorf("Connection: got %v", err)
		}
		if err := ls.DeleteConnection(ctx, "p1"); !errors.Is(err, sandbox.ErrNotConfigured) {
			t.Errorf("DeleteConnection: got %v", err)
		}
		if _, err := ls.Data(ctx, "p1", projectdb.DataRequest{}); !errors.Is(err, sandbox.ErrNotConfigured) {
			t.Errorf("Data: got %v", err)
		}
		if items, err := ls.ListToolchains(ctx); err != nil || len(items) != 0 {
			t.Errorf("ListToolchains: got %v, %v", items, err)
		}
		if _, err := ls.InstallToolchain(ctx, "nodejs"); !errors.Is(err, sandbox.ErrUnknownToolchain) {
			t.Errorf("InstallToolchain: got %v", err)
		}
		if _, err := ls.VerifyToolchain(ctx, "nodejs", nil, nil); !errors.Is(err, sandbox.ErrUnknownToolchain) {
			t.Errorf("VerifyToolchain: got %v", err)
		}
		if _, err := ls.RunToolchainTests(ctx, "nodejs", nil, ""); !errors.Is(err, sandbox.ErrUnknownToolchain) {
			t.Errorf("RunToolchainTests: got %v", err)
		}
		if _, err := ls.StartRuntime(ctx, "p1", toolchain.RuntimeStartRequest{}); !errors.Is(err, sandbox.ErrNotConfigured) {
			t.Errorf("StartRuntime: got %v", err)
		}
		if _, err := ls.StopRuntime(ctx, "p1"); !errors.Is(err, sandbox.ErrNotConfigured) {
			t.Errorf("StopRuntime: got %v", err)
		}
		if _, err := ls.RuntimeStatus(ctx, "p1"); !errors.Is(err, sandbox.ErrNotConfigured) {
			t.Errorf("RuntimeStatus: got %v", err)
		}
		if sts, err := ls.ListRuntimeStatuses(ctx); err != nil || len(sts) != 0 {
			t.Errorf("ListRuntimeStatuses: got %v, %v", sts, err)
		}
		if _, err := ls.ProxyRuntime(ctx, "p1", "GET", "/", "", nil, nil); !errors.Is(err, sandbox.ErrNotConfigured) {
			t.Errorf("ProxyRuntime: got %v", err)
		}
	}
	if _, err := nilLS.Readiness(ctx); !errors.Is(err, sandbox.ErrNotConfigured) {
		t.Errorf("Readiness nil: got %v", err)
	}
}

func TestLocalSandboxEndToEndOperations(t *testing.T) {
	ctx := context.Background()
	bundle := t.TempDir()
	state := t.TempDir()
	writeConnector(t, bundle, "sqlite", "1.0.0", "", `{"test":{"ok":true,"message":"OK"},"data":{"ok":true,"message":"DataOK"}}`)
	writeProbeConnector(t, bundle, "postgres", "1.0.0", "", `{"test":{"ok":true,"message":"probe"}}`, `{}`)
	writeProbeConnector(t, bundle, "mysql", "1.0.0", "exit 1", `{"test":{"ok":true,"message":"probe"}}`, `{}`)

	bundled, err := Scan(ctx, bundle)
	if err != nil {
		t.Fatal(err)
	}
	store, err := NewStore(state, bundled)
	if err != nil {
		t.Fatal(err)
	}
	conns, err := NewConnections(state)
	if err != nil {
		t.Fatal(err)
	}
	ts, err := NewToolchainStore(state)
	if err != nil {
		t.Fatal(err)
	}
	ts.installFunc = func(_ context.Context, stack string) error {
		if stack == "nodejs" {
			setupFakeToolchainBin(t, state, true)
		}
		return nil
	}
	ts.lookupFunc = func(_ context.Context, stack string) (string, error) {
		if stack == "nodejs" {
			return nodeJSVersion, nil
		}
		return "4.0.0", nil
	}

	d := New(Config{Token: token, TestTimeout: 5 * time.Second, ApplyTimeout: 5 * time.Second}, store, conns)
	d.SetToolchains(ts)
	ls := NewLocalSandbox(d)

	// Connectors: List, Install, Skip, Test
	items, err := ls.List(ctx)
	if err != nil || len(items) != 3 {
		t.Fatalf("List: %v, %v", items, err)
	}
	if _, err := ls.Skip(ctx, "sqlite"); !errors.Is(err, sandbox.ErrNothingToSkip) {
		t.Fatalf("expected ErrNothingToSkip, got %v", err)
	}
	if _, err := ls.Test(ctx, projectdb.Request{Engine: "sqlite"}); !errors.Is(err, sandbox.ErrNotInstalled) {
		t.Fatalf("expected ErrNotInstalled, got %v", err)
	}
	if _, err := ls.Install(ctx, "sqlite"); err != nil {
		t.Fatalf("Install sqlite: %v", err)
	}
	if _, err := ls.Install(ctx, "postgres"); err != nil {
		t.Fatalf("Install postgres: %v", err)
	}
	if _, err := ls.Install(ctx, "mysql"); err != nil {
		t.Fatalf("Install mysql: %v", err)
	}

	projectdb.ComingSoon["fakedb"] = "FakeDB"
	t.Cleanup(func() { delete(projectdb.ComingSoon, "fakedb") })
	if res, err := ls.Test(ctx, projectdb.Request{Engine: "fakedb"}); err != nil || !strings.Contains(res.Message, "coming soon") {
		t.Fatalf("coming soon: %+v, %v", res, err)
	}
	if res, err := ls.Test(ctx, projectdb.Request{Engine: "unknown"}); err != nil || !strings.Contains(res.Message, "Unknown") {
		t.Fatalf("unknown test: %+v, %v", res, err)
	}
	if _, err := ls.Test(ctx, projectdb.Request{Engine: "mysql"}); !errors.Is(err, sandbox.ErrFailed) {
		t.Fatalf("expected ErrFailed when connector exits 1, got %v", err)
	}
	if res, err := ls.Test(ctx, projectdb.Request{Engine: "postgres"}); err != nil || !strings.Contains(res.Message, "did not answer") {
		t.Fatalf("nil Test response: %+v, %v", res, err)
	}
	if res, err := ls.Test(ctx, projectdb.Request{Engine: "sqlite"}); err != nil || !res.OK {
		t.Fatalf("sqlite Test: %+v, %v", res, err)
	}

	// Connections + Data
	if _, err := ls.SaveConnection(ctx, "p1", projectdb.SaveConnection{Request: projectdb.Request{Engine: "mongo"}}); !errors.Is(err, sandbox.ErrUnknownEngine) {
		t.Fatalf("SaveConnection unknown: %v", err)
	}
	if _, err := ls.Data(ctx, "p1", projectdb.DataRequest{}); !errors.Is(err, sandbox.ErrNoConnection) {
		t.Fatalf("Data without conn: %v", err)
	}
	if _, err := ls.SaveConnection(ctx, "p1", projectdb.SaveConnection{Request: projectdb.Request{Engine: "postgres"}}); err != nil {
		t.Fatalf("SaveConnection postgres: %v", err)
	}
	if res, err := ls.Data(ctx, "p1", projectdb.DataRequest{Action: projectdb.ActionApply}); err != nil || !strings.Contains(res.Message, "did not answer") {
		t.Fatalf("Data postgres nil answer: %+v, %v", res, err)
	}
	if _, err := ls.SaveConnection(ctx, "p1", projectdb.SaveConnection{Request: projectdb.Request{Engine: "mysql"}}); err != nil {
		t.Fatalf("SaveConnection mysql: %v", err)
	}
	if _, err := ls.Data(ctx, "p1", projectdb.DataRequest{}); !errors.Is(err, sandbox.ErrFailed) {
		t.Fatalf("Data mysql ErrFailed: %v", err)
	}
	if _, err := ls.SaveConnection(ctx, "p1", projectdb.SaveConnection{Request: projectdb.Request{Engine: "sqlite"}}); err != nil {
		t.Fatalf("SaveConnection sqlite: %v", err)
	}
	if info, err := ls.Connection(ctx, "p1"); err != nil || info.Engine != "sqlite" {
		t.Fatalf("Connection: %+v, %v", info, err)
	}
	if res, err := ls.Data(ctx, "p1", projectdb.DataRequest{Action: projectdb.ActionSchemas}); err != nil || !res.OK {
		t.Fatalf("Data sqlite: %+v, %v", res, err)
	}
	if err := ls.DeleteConnection(ctx, "p1"); err != nil {
		t.Fatalf("DeleteConnection: %v", err)
	}

	// Toolchains, Readiness, Verify, RunTests
	tcItems, err := ls.ListToolchains(ctx)
	if err != nil || len(tcItems) == 0 {
		t.Fatalf("ListToolchains: %+v, %v", tcItems, err)
	}
	if _, err := ls.InstallToolchain(ctx, "nodejs"); err != nil {
		t.Fatalf("InstallToolchain: %v", err)
	}
	stRead, err := ls.Readiness(ctx)
	if err != nil || !stRead.Live || !stRead.Authenticated {
		t.Fatalf("Readiness: %+v, %v", stRead, err)
	}

	if _, err := ls.VerifyToolchain(ctx, "python", nil, nil); !errors.Is(err, sandbox.ErrUnknownToolchain) {
		t.Fatalf("VerifyToolchain unknown stack: %v", err)
	}
	if _, err := ls.RunToolchainTests(ctx, "python", nil, ""); !errors.Is(err, sandbox.ErrUnknownToolchain) {
		t.Fatalf("RunToolchainTests unknown stack: %v", err)
	}
	if _, err := ls.VerifyToolchain(ctx, "nodejs", nil, nil); !errors.Is(err, sandbox.ErrBadRequest) {
		t.Fatalf("VerifyToolchain empty files: %v", err)
	}
	if _, err := ls.RunToolchainTests(ctx, "nodejs", nil, ""); !errors.Is(err, sandbox.ErrBadRequest) {
		t.Fatalf("RunToolchainTests empty files: %v", err)
	}

	sampleFiles := []toolchain.File{{Path: "index.ts", Content: "export const a = 1;\n"}}
	vres, err := ls.VerifyToolchain(ctx, "react", sampleFiles, nil)
	if err != nil || !vres.OK {
		t.Fatalf("VerifyToolchain react: %+v, %v", vres, err)
	}
	tres, err := ls.RunToolchainTests(ctx, "react", sampleFiles, "Auth")
	if err != nil || !tres.OK || tres.Passed != 1 {
		t.Fatalf("RunToolchainTests react: %+v, %v", tres, err)
	}

	// Slot context cancellation
	for i := 0; i < cap(d.slots); i++ {
		d.slots <- struct{}{}
	}
	cCtx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := ls.VerifyToolchain(cCtx, "nodejs", sampleFiles, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("VerifyToolchain ctx cancel: %v", err)
	}
	if _, err := ls.RunToolchainTests(cCtx, "nodejs", sampleFiles, ""); !errors.Is(err, context.Canceled) {
		t.Fatalf("RunToolchainTests ctx cancel: %v", err)
	}
	for i := 0; i < cap(d.slots); i++ {
		<-d.slots
	}

	// Runtime methods + ProxyRuntime against test backend
	if _, err := ls.StartRuntime(ctx, "../bad", toolchain.RuntimeStartRequest{}); !errors.Is(err, sandbox.ErrBadRequest) {
		t.Fatalf("StartRuntime invalid project: %v", err)
	}
	if _, err := ls.StartRuntime(ctx, "p1", toolchain.RuntimeStartRequest{}); !errors.Is(err, sandbox.ErrBadRequest) {
		t.Fatalf("StartRuntime empty files: %v", err)
	}
	if _, err := ls.StopRuntime(ctx, "../bad"); !errors.Is(err, sandbox.ErrBadRequest) {
		t.Fatalf("StopRuntime invalid project: %v", err)
	}
	if _, err := ls.RuntimeStatus(ctx, "../bad"); !errors.Is(err, sandbox.ErrBadRequest) {
		t.Fatalf("RuntimeStatus invalid project: %v", err)
	}
	if _, err := ls.ProxyRuntime(ctx, "../bad", "GET", "/", "", nil, nil); !errors.Is(err, sandbox.ErrBadRequest) {
		t.Fatalf("ProxyRuntime invalid project: %v", err)
	}

	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
		_, _ = fmt.Fprintf(w, "%s %s", r.Method, r.URL.RequestURI())
	}))
	defer up.Close()
	u, _ := url.Parse(up.URL)
	port, _ := strconv.Atoi(u.Port())

	d.runtime.mu.Lock()
	d.runtime.procs["p1"] = &managedProcess{projectID: "p1", stack: "nodejs", port: port, running: true}
	d.runtime.mu.Unlock()

	if st, err := ls.RuntimeStatus(ctx, "p1"); err != nil || !st.Running {
		t.Fatalf("RuntimeStatus: %+v, %v", st, err)
	}
	if sts, err := ls.ListRuntimeStatuses(ctx); err != nil || len(sts) != 1 {
		t.Fatalf("ListRuntimeStatuses: %+v, %v", sts, err)
	}
	resp, err := ls.ProxyRuntime(ctx, "p1", "POST", "items", "q=1", http.Header{"X-Test": {"yes"}}, []byte("hi"))
	if err != nil || resp.StatusCode != http.StatusCreated {
		t.Fatalf("ProxyRuntime: %+v, %v", resp, err)
	}
	_ = resp.Body.Close()

	if st, err := ls.StopRuntime(ctx, "p1"); err != nil || st.Running {
		t.Fatalf("StopRuntime: %+v, %v", st, err)
	}
}

func TestLocalSandboxPreservesSanitizedSQLiteFailureMessage(t *testing.T) {
	ctx := context.Background()
	bundle := t.TempDir()
	state := t.TempDir()
	const safeMessage = "The database did not start a transaction (SQLite error code 5: the database is busy)."
	writeConnector(t, bundle, "sqlite", "1.0.0", "", `{"data":{"ok":false,"message":"`+safeMessage+`","statements":[]}}`)

	bundled, err := Scan(ctx, bundle)
	if err != nil {
		t.Fatal(err)
	}
	store, err := NewStore(state, bundled)
	if err != nil {
		t.Fatal(err)
	}
	conns, err := NewConnections(state)
	if err != nil {
		t.Fatal(err)
	}
	d := New(Config{Token: token, TestTimeout: time.Second, ApplyTimeout: time.Second}, store, conns)
	local := NewLocalSandbox(d)
	if _, err := local.Install(ctx, "sqlite"); err != nil {
		t.Fatal(err)
	}
	if _, err := local.SaveConnection(ctx, "project", projectdb.SaveConnection{Request: projectdb.Request{Engine: "sqlite", Database: "app.db"}}); err != nil {
		t.Fatal(err)
	}
	result, err := local.Data(ctx, "project", projectdb.DataRequest{Action: projectdb.ActionSync})
	if err != nil || result.Message != safeMessage {
		t.Fatalf("safe SQLite error did not cross the sandbox protocol: result=%+v err=%v", result, err)
	}
}

func TestDaemonToolchainAndRuntimeEndpoints(t *testing.T) {
	state := t.TempDir()
	bundle := t.TempDir()
	writeConnector(t, bundle, "postgres", "1.0.0", "", `{"data":{"ok":true}}`)
	bundled, err := Scan(context.Background(), bundle)
	if err != nil {
		t.Fatal(err)
	}
	store, err := NewStore(state, bundled)
	if err != nil {
		t.Fatal(err)
	}
	conns, err := NewConnections(state)
	if err != nil {
		t.Fatal(err)
	}
	ts, err := NewToolchainStore(state)
	if err != nil {
		t.Fatal(err)
	}

	d := New(Config{Token: token}, store, conns)
	d.SetToolchains(nil)
	h := d.Handler()

	doReq := func(method, path string, body any) *httptest.ResponseRecorder {
		t.Helper()
		var buf bytes.Buffer
		if body != nil {
			_ = json.NewEncoder(&buf).Encode(body)
		}
		req := httptest.NewRequest(method, path, &buf)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	// nil toolchains branches
	if rec := doReq("GET", "/v1/toolchains", nil); rec.Code != http.StatusOK {
		t.Fatalf("GET toolchains nil: %d", rec.Code)
	}
	if rec := doReq("POST", "/v1/toolchains/nodejs/install", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("install toolchains nil: %d", rec.Code)
	}
	if rec := doReq("POST", "/v1/toolchains/nodejs/verify", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("verify toolchains nil: %d", rec.Code)
	}
	if rec := doReq("POST", "/v1/toolchains/nodejs/test", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("test toolchains nil: %d", rec.Code)
	}
	if rec := doReq("POST", "/v1/runtime/p1/start", nil); rec.Code != http.StatusNotImplemented {
		t.Fatalf("start runtime nil toolchains: %d", rec.Code)
	}

	// Attach toolchains and test error mappings
	d.SetToolchains(ts)
	ts.lookupFunc = func(_ context.Context, _ string) (string, error) { return nodeJSVersion, nil }

	for _, tc := range []struct {
		err  error
		want int
	}{
		{ErrUnknownToolchain, http.StatusNotFound},
		{ErrToolchainEgress, http.StatusBadGateway},
		{ErrToolchainChecksum, http.StatusBadGateway},
		{ErrToolchainDownload, http.StatusBadGateway},
		{errors.New("disk full"), http.StatusBadGateway},
	} {
		ts.installFunc = func(_ context.Context, _ string) error { return tc.err }
		if rec := doReq("POST", "/v1/toolchains/nodejs/install", nil); rec.Code != tc.want {
			t.Errorf("install err %v: got %d, want %d", tc.err, rec.Code, tc.want)
		}
	}

	if rec := doReq("POST", "/v1/toolchains/nodejs/verify", nil); rec.Code != http.StatusConflict {
		t.Fatalf("verify not installed: %d", rec.Code)
	}
	if rec := doReq("POST", "/v1/toolchains/nodejs/test", nil); rec.Code != http.StatusConflict {
		t.Fatalf("test not installed: %d", rec.Code)
	}

	// Install fake toolchain
	ts.installFunc = func(_ context.Context, _ string) error {
		setupFakeToolchainBin(t, state, true)
		return nil
	}
	if rec := doReq("POST", "/v1/toolchains/nodejs/install", nil); rec.Code != http.StatusOK {
		t.Fatalf("install nodejs: %d %s", rec.Code, rec.Body.String())
	}
	if rec := doReq("GET", "/v1/toolchains", nil); rec.Code != http.StatusOK {
		t.Fatalf("list toolchains: %d", rec.Code)
	}
	if rec := doReq("GET", "/v1/readiness", nil); rec.Code != http.StatusOK {
		t.Fatalf("readiness: %d", rec.Code)
	}

	// Verify / test bad payloads and unknown stacks
	if rec := doReq("POST", "/v1/toolchains/python/verify", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("verify unknown stack: %d", rec.Code)
	}
	if rec := doReq("POST", "/v1/toolchains/python/test", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("test unknown stack: %d", rec.Code)
	}
	reqBad := httptest.NewRequest("POST", "/v1/toolchains/nodejs/verify", strings.NewReader("{bad"))
	reqBad.Header.Set("Authorization", "Bearer "+token)
	recBad := httptest.NewRecorder()
	h.ServeHTTP(recBad, reqBad)
	if recBad.Code != http.StatusBadRequest {
		t.Fatalf("verify invalid json: %d", recBad.Code)
	}

	if rec := doReq("POST", "/v1/toolchains/nodejs/verify", toolchain.VerifyRequest{}); rec.Code != http.StatusBadRequest {
		t.Fatalf("verify empty files: %d", rec.Code)
	}
	if rec := doReq("POST", "/v1/toolchains/nodejs/test", toolchain.TestRunRequest{}); rec.Code != http.StatusBadRequest {
		t.Fatalf("test empty files: %d", rec.Code)
	}

	// Success verify and test via HTTP
	if rec := doReq("POST", "/v1/toolchains/react/verify", toolchain.VerifyRequest{
		Files: []toolchain.File{{Path: "App.tsx", Content: "export const App = () => null;\n"}},
	}); rec.Code != http.StatusOK {
		t.Fatalf("verify react ok: %d %s", rec.Code, rec.Body.String())
	}
	if rec := doReq("POST", "/v1/toolchains/nodejs/test", toolchain.TestRunRequest{
		Files: []toolchain.File{{Path: "app.test.ts", Content: "// test\n"}},
	}); rec.Code != http.StatusOK {
		t.Fatalf("test nodejs ok: %d %s", rec.Code, rec.Body.String())
	}

	// Verify /v1/toolchains/video/verify & test (isInstalledOnDisk checks video files)
	if rec := doReq("POST", "/v1/toolchains/video/verify", nil); rec.Code != http.StatusConflict {
		t.Fatalf("verify video not installed: %d", rec.Code)
	}

	// Runtime HTTP handlers
	if rec := doReq("POST", "/v1/runtime/bad!proj/start", nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("start bad project: %d", rec.Code)
	}
	if rec := doReq("POST", "/v1/runtime/p1/start", toolchain.RuntimeStartRequest{}); rec.Code != http.StatusBadRequest {
		t.Fatalf("start empty files: %d", rec.Code)
	}
	if rec := doReq("POST", "/v1/runtime/p1/start", toolchain.RuntimeStartRequest{Stack: "go"}); rec.Code != http.StatusPreconditionFailed {
		t.Fatalf("start unknown stack: %d", rec.Code)
	}
	if rec := doReq("POST", "/v1/runtime/bad!proj/stop", nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("stop bad project: %d", rec.Code)
	}
	if rec := doReq("POST", "/v1/runtime/p1/stop", nil); rec.Code != http.StatusOK {
		t.Fatalf("stop ok: %d", rec.Code)
	}
	if rec := doReq("GET", "/v1/runtime/bad!proj/status", nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("status bad project: %d", rec.Code)
	}
	if rec := doReq("GET", "/v1/runtime/p1/status", nil); rec.Code != http.StatusOK {
		t.Fatalf("status ok: %d", rec.Code)
	}
	if rec := doReq("GET", "/v1/runtime/statuses", nil); rec.Code != http.StatusOK {
		t.Fatalf("statuses ok: %d", rec.Code)
	}

	// Proxy route validation
	reqProxyBad := httptest.NewRequest("GET", "/v1/runtime/bad!proj/proxy/", nil)
	reqProxyBad.Header.Set(SandboxTokenHeader, token)
	recProxyBad := httptest.NewRecorder()
	h.ServeHTTP(recProxyBad, reqProxyBad)
	if recProxyBad.Code != http.StatusBadRequest {
		t.Fatalf("proxy bad project: %d", recProxyBad.Code)
	}

	// limitedWriter overflow & Daemon data endpoint
	var buf bytes.Buffer
	lw := &limitedWriter{w: &buf, left: 3}
	if _, err := lw.Write([]byte("abcd")); err == nil {
		t.Fatal("expected limitedWriter overflow error")
	}
	if rec := doReq("PUT", "/v1/projects/bad!id/connection", projectdb.SaveConnection{
		Request: projectdb.Request{Engine: "postgres"},
	}); rec.Code != http.StatusBadRequest {
		t.Fatalf("save bad proj: %d", rec.Code)
	}
	if rec := doReq("POST", "/v1/projects/missing/data", projectdb.DataRequest{}); rec.Code != http.StatusConflict {
		t.Fatalf("data missing conn: %d", rec.Code)
	}
	if rec := doReq("PUT", "/v1/projects/p1/connection", projectdb.SaveConnection{
		Request: projectdb.Request{Engine: "postgres"},
	}); rec.Code != http.StatusOK {
		t.Fatalf("save conn: %d", rec.Code)
	}
	if rec := doReq("POST", "/v1/projects/p1/data", projectdb.DataRequest{}); rec.Code != http.StatusConflict {
		t.Fatalf("data connector not installed: %d", rec.Code)
	}
}
