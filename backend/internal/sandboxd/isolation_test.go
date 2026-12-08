package sandboxd

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

func TestRunnerDaemonHasNoCredentialOrConnectorRoutes(t *testing.T) {
	const runnerToken = "runner-secret-token-1234567890abcdef"
	const sandboxToken = "sandbox-secret-token-1234567890abcde"

	tcStore, err := NewToolchainStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	rd := NewRunnerDaemon(runnerToken, tcStore, 2)
	h := rd.Handler()

	// 1. Sandbox token must be rejected by runner.
	reqBadToken := httptest.NewRequest(http.MethodGet, "/v1/workloads/runtime/statuses", nil)
	reqBadToken.Header.Set("Authorization", "Bearer "+sandboxToken)
	recBadToken := httptest.NewRecorder()
	h.ServeHTTP(recBadToken, reqBadToken)
	if recBadToken.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 when using sandbox token on runner, got %d", recBadToken.Code)
	}

	// 2. Trusted sandbox routes (connectors, connections, db/test) must not exist on runner.
	for _, tc := range []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/v1/connectors"},
		{http.MethodGet, "/v1/projects/p1/connection"},
		{http.MethodPut, "/v1/projects/p1/connection"},
		{http.MethodPost, "/v1/db/test"},
		{http.MethodPost, "/v1/projects/p1/data"},
	} {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		req.Header.Set("Authorization", "Bearer "+runnerToken)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("expected 404 for %s %s on runner, got %d", tc.method, tc.path, rec.Code)
		}
	}
}

func TestTwoHopProxyBoundaryStripsBothInternalTokensAndWorkspaceCookies(t *testing.T) {
	const sandboxToken = "sandbox-secret-token-1234567890abcde"
	const runnerToken = "runner-secret-token-1234567890abcdef"

	var gotHeaders http.Header
	var gotPath, gotQuery string

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotHeaders = r.Header.Clone()
		gotPath = r.URL.Path
		gotQuery = r.URL.RawQuery
		_, _ = w.Write([]byte("upstream-ok"))
	}))
	defer upstream.Close()

	u, err := url.Parse(upstream.URL)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatal(err)
	}

	rd := NewRunnerDaemon(runnerToken, nil, 2)
	rd.runtime.mu.Lock()
	rd.runtime.procs["p1"] = &managedProcess{
		projectID: "p1",
		stack:     "nodejs",
		port:      port,
		running:   true,
	}
	rd.runtime.mu.Unlock()

	runnerSrv := httptest.NewServer(rd.Handler())
	defer runnerSrv.Close()

	rc, err := NewRunnerClient(runnerSrv.URL, runnerToken)
	if err != nil {
		t.Fatal(err)
	}
	d := New(Config{Token: sandboxToken}, nil, nil)
	d.SetRunner(rc)

	req := httptest.NewRequest(http.MethodGet, "/v1/runtime/p1/proxy/orders?page=2", nil)
	req.Header.Set(SandboxTokenHeader, sandboxToken)
	req.Header.Set(RunnerTokenHeader, "spoofed-runner-token")
	req.Header.Set("Authorization", "Bearer app-jwt-token")
	req.Header.Add("Cookie", "mawam_session=ws-secret; app_sid=app-456; mawam_csrf=csrf-secret")
	req.Header.Set("Connection", "X-Custom-Hop")
	req.Header.Set("X-Custom-Hop", "drop-me")
	req.Header.Set("X-Forwarded-For", "10.0.0.5")
	req.Header.Set("X-Real-Ip", "10.0.0.5")

	rec := httptest.NewRecorder()
	d.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	if gotPath != "/orders" || gotQuery != "page=2" {
		t.Fatalf("unexpected upstream target %q?%q", gotPath, gotQuery)
	}
	if got := gotHeaders.Get(SandboxTokenHeader); got != "" {
		t.Fatalf("sandbox token leaked to upstream: %q", got)
	}
	if got := gotHeaders.Get(RunnerTokenHeader); got != "" {
		t.Fatalf("runner token leaked to upstream: %q", got)
	}
	if got := gotHeaders.Get("Authorization"); got != "Bearer app-jwt-token" {
		t.Fatalf("expected app Authorization preserved, got %q", got)
	}
	if got := gotHeaders.Get("Cookie"); got != "app_sid=app-456" {
		t.Fatalf("expected only app cookies, got %q", got)
	}
	if got := gotHeaders.Get("X-Custom-Hop"); got != "" {
		t.Fatalf("expected hop-by-hop header stripped, got %q", got)
	}
	if got := gotHeaders.Get("X-Forwarded-For"); got != "" {
		t.Fatalf("expected X-Forwarded-For stripped, got %q", got)
	}
	if got := gotHeaders.Get("X-Real-Ip"); got != "" {
		t.Fatalf("expected X-Real-Ip stripped, got %q", got)
	}
}

func TestBuildWorkloadEnvBlocksDangerousKeysAndSetsHeapLimit(t *testing.T) {
	base := []string{"PATH=/usr/bin", "HOME=/tmp/work/.home"}
	userEnv := map[string]string{
		"PATH":               "/evil/bin",
		"HOME":               "/root",
		"TMPDIR":             "/etc",
		"NODE_OPTIONS":       "--require=/evil.js",
		"LD_PRELOAD":         "/evil.so",
		"LD_LIBRARY_PATH":    "/evil/lib",
		"SANDBOX_TOKEN":      "steal",
		"RUNNER_TOKEN":       "steal",
		"PROJECT_DB_HOSTS":   "internal-db",
		"PORT":               "80",
		"HOST":               "0.0.0.0",
		"BASE_PATH":          "/evil",
		"PUBLIC_API_BASE":    "https://api.example.com",
		"APP_FEATURE_FLAG_A": "true",
	}
	out := buildWorkloadEnv(base, userEnv, 256)
	joined := strings.Join(out, "\n")

	if !strings.Contains(joined, "NODE_OPTIONS=--max-old-space-size=256") {
		t.Fatalf("expected NODE_OPTIONS heap limit, got:\n%s", joined)
	}
	if !strings.Contains(joined, "PUBLIC_API_BASE=https://api.example.com") {
		t.Fatalf("expected safe user env preserved, got:\n%s", joined)
	}
	for _, forbidden := range []string{"/evil", "/root", "steal", "internal-db", "PORT=80", "BASE_PATH=/evil"} {
		if strings.Contains(joined, forbidden) {
			t.Fatalf("forbidden env value %q leaked into workload env:\n%s", forbidden, joined)
		}
	}
}

func TestPrepareWorkloadDirsSetsPrivatePermissions(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "work")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	homeDir, tmpDir, err := prepareWorkloadDirs(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{dir, homeDir, tmpDir} {
		info, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		if perm := info.Mode().Perm(); perm != 0o700 {
			t.Fatalf("expected 0700 permissions on %s, got %o", p, perm)
		}
	}
}

func TestApplyWorkloadRlimitsEnforcesFileSizeOnLinux(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("prlimit64 test only runs on linux")
	}
	dir := t.TempDir()
	outFile := filepath.Join(dir, "big.bin")
	// Spawn a sleep-then-write command so applyWorkloadRlimits runs before dd writes >1MB.
	cmd := exec.Command("sh", "-c", fmt.Sprintf("sleep 0.1; dd if=/dev/zero of=%q bs=1024 count=2048 2>/dev/null", outFile))
	configureWorkloadCmd(cmd, false)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	if err := applyWorkloadRlimits(cmd.Process.Pid, WorkloadLimits{MaxFSizeMB: 1, MaxNoFile: 128}); err != nil {
		_ = cmd.Process.Kill()
		t.Fatalf("applyWorkloadRlimits failed: %v", err)
	}
	err := cmd.Wait()
	if err == nil {
		t.Fatalf("expected command exceeding RLIMIT_FSIZE (1MB) to fail")
	}
}

func TestRuntimeManagerStopKillsProcessGroupAndCleansWorkDir(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix process group test")
	}
	rm := NewRuntimeManager()
	workDir := t.TempDir()
	pidFile := filepath.Join(workDir, "child.pid")

	// Parent spawns a background child in the same process group and waits.
	cmd := exec.Command("sh", "-c", fmt.Sprintf("sleep 30 & echo $! > %q; wait", pidFile))
	cmd.Dir = workDir
	lim := DefaultRuntimeLimits()
	lim.MaxProcs = 0 // Avoid RLIMIT_NPROC blocking fork on shared developer UID in unprivileged unit test.
	st, err := rm.launchProcess("pg-test", 1, "html", workDir, 0, cmd, lim)
	if err != nil {
		t.Fatalf("launchProcess failed: %v", err)
	}
	_ = st

	// Wait briefly for child.pid to be written.
	var childPID int
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		raw, err := os.ReadFile(pidFile)
		if err == nil {
			if p, convErr := strconv.Atoi(strings.TrimSpace(string(raw))); convErr == nil && p > 0 {
				childPID = p
				break
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	if childPID == 0 {
		rm.Stop("pg-test")
		t.Fatalf("child pid file was not written")
	}

	rm.Stop("pg-test")

	// Give OS a moment to reap, then verify child process is dead.
	time.Sleep(50 * time.Millisecond)
	if err := syscall.Kill(childPID, 0); err == nil {
		_ = syscall.Kill(childPID, syscall.SIGKILL)
		t.Fatalf("expected child process %d in process group to be killed by Stop()", childPID)
	}
	if _, err := os.Stat(workDir); !os.IsNotExist(err) {
		t.Fatalf("expected workDir %s to be removed on Stop(), stat err=%v", workDir, err)
	}
}

func TestDaemonDelegatesRuntimeLifecycleToRunner(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell stub test")
	}
	const sandboxToken = "sandbox-secret-token-1234567890abcde"
	const runnerToken = "runner-secret-token-1234567890abcdef"

	// Create a minimal installed nodejs toolchain with a stub node binary that serves HTTP on PORT.
	tcDir := t.TempDir()
	binDir := filepath.Join(tcDir, "toolchains", "nodejs", "runtime", "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(tcDir, "toolchains", "nodejs", "node_modules", ".bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tcDir, "toolchains", "nodejs", "node_modules", ".bin", "tsc"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	// Stub node starts a tiny python3/nc/go or python http server? Use python3 if available, else skip.
	pyPath, pyErr := exec.LookPath("python3")
	if pyErr != nil {
		t.Skip("python3 not available for stub node HTTP server test")
	}
	stubNode := fmt.Sprintf("#!/bin/sh\nexec %q -c 'import os,http.server,socketserver\nclass H(http.server.BaseHTTPRequestHandler):\n def do_GET(s): s.send_response(200); s.end_headers(); s.wfile.write(b\"hello-from-isolated-runner\")\n def log_message(s,*a): pass\nsocketserver.TCPServer((\"127.0.0.1\", int(os.environ[\"PORT\"])), H).serve_forever()'\n", pyPath)
	if err := os.WriteFile(filepath.Join(binDir, "node"), []byte(stubNode), 0o755); err != nil {
		t.Fatal(err)
	}
	stateJSON, _ := json.Marshal(map[string]toolchainState{"nodejs": {Installed: toolchain.NodeJSVersion}})
	if err := os.WriteFile(filepath.Join(tcDir, "toolchains.json"), stateJSON, 0o600); err != nil {
		t.Fatal(err)
	}

	runnerTC, err := NewToolchainStore(tcDir)
	if err != nil {
		t.Fatal(err)
	}
	rd := NewRunnerDaemon(runnerToken, runnerTC, 2)
	runnerSrv := httptest.NewServer(rd.Handler())
	defer runnerSrv.Close()

	rc, err := NewRunnerClient(runnerSrv.URL, runnerToken)
	if err != nil {
		t.Fatal(err)
	}
	d := New(Config{Token: sandboxToken}, nil, nil)
	d.SetToolchains(runnerTC)
	d.SetRunner(rc)
	h := d.Handler()

	// Start html runtime via Daemon -> RunnerClient -> RunnerDaemon.
	startBody, _ := json.Marshal(toolchain.RuntimeStartRequest{
		Stack: "html",
		Files: []toolchain.File{{Path: "server.mjs", Content: "// stub"}},
	})
	reqStart := httptest.NewRequest(http.MethodPost, "/v1/runtime/demo-app/start", bytes.NewReader(startBody))
	reqStart.Header.Set("Authorization", "Bearer "+sandboxToken)
	recStart := httptest.NewRecorder()
	h.ServeHTTP(recStart, reqStart)
	if recStart.Code != http.StatusOK {
		t.Fatalf("expected 200 on start, got %d: %s", recStart.Code, recStart.Body.String())
	}
	var st toolchain.RuntimeStatus
	if err := json.Unmarshal(recStart.Body.Bytes(), &st); err != nil {
		t.Fatal(err)
	}
	if !st.Running {
		t.Fatalf("expected running=true, got %+v", st)
	}
	defer func() {
		reqStop := httptest.NewRequest(http.MethodPost, "/v1/runtime/demo-app/stop", nil)
		reqStop.Header.Set("Authorization", "Bearer "+sandboxToken)
		h.ServeHTTP(httptest.NewRecorder(), reqStop)
	}()

	// Proxy request through Daemon -> RunnerClient -> RunnerDaemon -> stub server.
	reqProxy := httptest.NewRequest(http.MethodGet, "/v1/runtime/demo-app/proxy/ping", nil)
	reqProxy.Header.Set(SandboxTokenHeader, sandboxToken)
	recProxy := httptest.NewRecorder()
	h.ServeHTTP(recProxy, reqProxy)
	if recProxy.Code != http.StatusOK || recProxy.Body.String() != "hello-from-isolated-runner" {
		t.Fatalf("unexpected proxy response %d: %q", recProxy.Code, recProxy.Body.String())
	}

	// Stop via Daemon -> RunnerClient -> RunnerDaemon.
	reqStop := httptest.NewRequest(http.MethodPost, "/v1/runtime/demo-app/stop", nil)
	reqStop.Header.Set("Authorization", "Bearer "+sandboxToken)
	recStop := httptest.NewRecorder()
	h.ServeHTTP(recStop, reqStop)
	if recStop.Code != http.StatusOK {
		t.Fatalf("expected 200 on stop, got %d", recStop.Code)
	}
	var stopped toolchain.RuntimeStatus
	_ = json.Unmarshal(recStop.Body.Bytes(), &stopped)
	if stopped.Running {
		t.Fatalf("expected running=false after stop, got %+v", stopped)
	}
}

func TestWrapCmdWithPreExecLimitsEnforcesBeforeExec(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("pre-exec prlimit test only runs on linux")
	}
	lim := WorkloadLimits{
		CPUSeconds: 15,
		MaxFSizeMB: 1,
		MaxNoFile:  128,
		MaxProcs:   32,
	}
	cmd := exec.Command("cat", "/proc/self/limits")
	configureWorkloadCmd(cmd, false)
	if err := wrapCmdWithPreExecLimits(cmd, lim); err != nil {
		t.Fatalf("wrapCmdWithPreExecLimits failed: %v", err)
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("child command failed: %v\n%s", err, string(out))
	}
	limitsText := string(out)
	for _, want := range []string{"Max cpu time", "Max file size", "Max open files", "Max processes"} {
		if !strings.Contains(limitsText, want) {
			t.Fatalf("expected %q in /proc/self/limits:\n%s", want, limitsText)
		}
	}
	if !strings.Contains(limitsText, "1048576") {
		t.Fatalf("expected Max file size 1048576 (1MB) before exec:\n%s", limitsText)
	}

	// Verify writing >1MB fails immediately under pre-exec RLIMIT_FSIZE.
	outFile := filepath.Join(t.TempDir(), "big.bin")
	ddCmd := exec.Command("dd", "if=/dev/zero", "of="+outFile, "bs=1024", "count=2048")
	configureWorkloadCmd(ddCmd, false)
	if err := wrapCmdWithPreExecLimits(ddCmd, lim); err != nil {
		t.Fatalf("wrapCmdWithPreExecLimits(dd) failed: %v", err)
	}
	if err := ddCmd.Run(); err == nil {
		t.Fatalf("expected dd exceeding pre-exec RLIMIT_FSIZE (1MB) to fail")
	}
}

func TestApplyProjectIsolationFailsClosedWhenRootRequired(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("UID isolation test only runs on linux")
	}
	if os.Geteuid() == 0 {
		t.Skip("running as root; non-root fail-closed check skipped")
	}
	t.Setenv("WORKLOAD_REQUIRE_UID_ISOLATION", "true")
	cmd := exec.Command("true")
	if _, err := prepareIsolatedWorkload("proj-a", t.TempDir(), cmd, DefaultRuntimeLimits(), false); err == nil {
		t.Fatalf("expected prepareIsolatedWorkload to fail closed when WORKLOAD_REQUIRE_UID_ISOLATION=true without root")
	}
}

func TestSandboxFailsClosedWithoutRunner(t *testing.T) {
	const sandboxToken = "sandbox-secret-token-1234567890abcde"
	tcStore, err := NewToolchainStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// Mark nodejs installed so routes reach the runner delegation check.
	if err := os.MkdirAll(filepath.Join(tcStore.stackDir("nodejs"), "runtime", "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tcStore.stackDir("nodejs"), "runtime", "bin", "node"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	d := New(Config{Token: sandboxToken}, nil, nil)
	d.SetToolchains(tcStore)
	h := d.Handler()

	for _, tc := range []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodPost, "/v1/runtime/proj-1/start", `{"stack":"html","files":[]}`},
		{http.MethodPost, "/v1/runtime/proj-1/stop", `{}`},
		{http.MethodGet, "/v1/runtime/proj-1/status", ""},
		{http.MethodGet, "/v1/runtime/statuses", ""},
		{http.MethodPost, "/v1/toolchains/nodejs/verify", `{"files":[]}`},
		{http.MethodPost, "/v1/toolchains/nodejs/test", `{"files":[]}`},
	} {
		req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
		req.Header.Set("Authorization", "Bearer "+sandboxToken)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("expected 503 runner_required for %s %s without runner, got %d (%s)", tc.method, tc.path, rec.Code, rec.Body.String())
		}
	}
}

func TestWorkloadUIDPool_CollisionFreeAndExhaustion(t *testing.T) {
	pool := newWorkloadUIDPool(60000, 3)
	u1, r1, err := pool.allocate("proj-a")
	if err != nil {
		t.Fatalf("alloc 1 failed: %v", err)
	}
	u2, r2, err := pool.allocate("proj-b")
	if err != nil {
		t.Fatalf("alloc 2 failed: %v", err)
	}
	u3, r3, err := pool.allocate("proj-c")
	if err != nil {
		t.Fatalf("alloc 3 failed: %v", err)
	}
	if u1 == u2 || u1 == u3 || u2 == u3 {
		t.Fatalf("expected distinct UIDs, got %d, %d, %d", u1, u2, u3)
	}
	if _, _, err := pool.allocate("proj-d"); err == nil {
		t.Fatal("expected pool exhaustion error when all slots are active")
	}

	// Idempotent release returns slot to pool.
	r2()
	r2()
	u4, r4, err := pool.allocate("proj-d")
	if err != nil {
		t.Fatalf("alloc after release failed: %v", err)
	}
	if u4 != u2 {
		t.Fatalf("expected released UID %d to be reused, got %d", u2, u4)
	}
	r1()
	r3()
	r4()
}

func TestRunToolStepUsesUnifiedWorkloadIsolation(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("test verifies non-root fail-closed enforcement")
	}
	t.Setenv("WORKLOAD_REQUIRE_UID_ISOLATION", "true")
	dir := t.TempDir()
	step := runToolStep(t.Context(), dir, dir, "build-step", "echo", "hi")
	if step.OK {
		t.Fatalf("expected runToolStep to fail closed when WORKLOAD_REQUIRE_UID_ISOLATION=true without root")
	}
	if !strings.Contains(step.Output, "WORKLOAD_REQUIRE_UID_ISOLATION") {
		t.Fatalf("expected WORKLOAD_REQUIRE_UID_ISOLATION error in output, got %q", step.Output)
	}
}
