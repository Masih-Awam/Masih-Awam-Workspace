//go:build unix

package sandboxd

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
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

func TestDetectCapabilitiesAndStrictMode(t *testing.T) {
	caps := DetectCapabilities()
	if caps.ActiveDriver == "" {
		t.Fatal("expected non-empty active sandbox driver")
	}
	t.Setenv("WORKLOAD_REQUIRE_OS_SANDBOX", "true")
	t.Setenv("SANDBOX_DRIVER", "basic")
	basicCaps := DetectCapabilities()
	if basicCaps.ActiveDriver != DriverBasic {
		t.Fatalf("expected DriverBasic, got %q", basicCaps.ActiveDriver)
	}
	if basicCaps.StrictReady() {
		t.Fatal("expected StrictReady()=false when driver=basic and WORKLOAD_REQUIRE_OS_SANDBOX=true")
	}
	if !basicCaps.DegradedMode || basicCaps.FilesystemIsolation || basicCaps.NetworkIsolation {
		t.Fatalf("expected basic driver capability flags degraded without FS/net isolation, got %+v", basicCaps)
	}
	if runtime.GOOS == "linux" {
		t.Setenv("SANDBOX_DRIVER", "landlock")
		llCaps := DetectCapabilities()
		if llCaps.ActiveDriver == DriverLandlock {
			if !llCaps.FilesystemIsolation || llCaps.ProcessIsolation {
				t.Fatalf("unexpected landlock capability flags: %+v", llCaps)
			}
			if llCaps.LandlockABI >= 4 && !llCaps.NetworkIsolation {
				t.Fatalf("expected Landlock ABI >=4 to advertise network isolation: %+v", llCaps)
			}
			cmd := exec.Command("true")
			cleanup, err := prepareIsolatedWorkloadWithOptions("net-test", t.TempDir(), cmd, SandboxOptions{IsolateNet: true, Driver: DriverLandlock})
			if llCaps.NetworkIsolation {
				if err != nil {
					t.Fatalf("expected IsolateNet=true to be admitted under Landlock with network isolation, got %v", err)
				}
				if cleanup != nil {
					cleanup()
				}
			} else if err == nil {
				t.Fatal("expected IsolateNet=true to fail closed under Landlock without network isolation")
			}
		}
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
	cmd := exec.Command("sh", "-c", fmt.Sprintf("sleep 0.1; dd if=/dev/zero of=%q bs=1024 count=2048 2>/dev/null", outFile))
	configureWorkloadCmd(cmd, false)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	if err := applyWorkloadRlimits(cmd.Process.Pid, WorkloadLimits{MaxFSizeMB: 1, MaxNoFile: 128}); err != nil {
		_ = cmd.Process.Kill()
		t.Fatalf("applyWorkloadRlimits failed: %v", err)
	}
	if err := cmd.Wait(); err == nil {
		t.Fatalf("expected command exceeding RLIMIT_FSIZE (1MB) to fail")
	}
}

func TestRuntimeManagerStopKillsProcessGroupAndCleansWorkDir(t *testing.T) {
	if !DetectCapabilities().RuntimeEgressIsolation {
		t.Skip("runtime egress isolation is disabled on this platform until native enforcement verification")
	}
	rm := NewRuntimeManager()
	workDir := t.TempDir()
	pidFile := filepath.Join(workDir, "child.pid")

	cmd := exec.Command("sh", "-c", fmt.Sprintf("sleep 30 & echo $! > %q; wait", pidFile))
	cmd.Dir = workDir
	lim := DefaultRuntimeLimits()
	st, err := rm.launchProcess("pg-test", 1, "html", workDir, 0, cmd, lim)
	if err != nil {
		t.Fatalf("launchProcess failed: %v", err)
	}
	_ = st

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

	time.Sleep(50 * time.Millisecond)
	if err := syscall.Kill(childPID, 0); err == nil {
		_ = syscall.Kill(childPID, syscall.SIGKILL)
		t.Fatalf("expected child process %d in process group to be killed by Stop()", childPID)
	}
	if _, err := os.Stat(workDir); !os.IsNotExist(err) {
		t.Fatalf("expected workDir %s to be removed on Stop(), stat err=%v", workDir, err)
	}
}

func TestDaemonAndLocalSandboxRuntimeLifecycle(t *testing.T) {
	if !DetectCapabilities().RuntimeEgressIsolation {
		t.Skip("runtime egress isolation is disabled on this platform until native enforcement verification")
	}
	const sandboxToken = "sandbox-secret-token-1234567890abcde"

	pyPath, pyErr := exec.LookPath("python3")
	if pyErr != nil {
		t.Skip("python3 not available for stub node HTTP server test")
	}

	tcDir := t.TempDir()
	binDir := filepath.Join(tcDir, "toolchains", "nodejs", "runtime", "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(tcDir, "toolchains", "nodejs", "node_modules", ".bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, bin := range []string{"tsc", "biome", "vitest"} {
		if err := os.WriteFile(filepath.Join(tcDir, "toolchains", "nodejs", "node_modules", ".bin", bin), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	stubNode := fmt.Sprintf("#!/bin/sh\nexec %q -c 'import os,http.server,socketserver\nclass H(http.server.BaseHTTPRequestHandler):\n def do_GET(s): s.send_response(200); s.end_headers(); s.wfile.write(b\"hello-from-os-sandbox\")\n def log_message(s,*a): pass\nsocketserver.TCPServer((\"127.0.0.1\", int(os.environ[\"PORT\"])), H).serve_forever()'\n", pyPath)
	if err := os.WriteFile(filepath.Join(binDir, "node"), []byte(stubNode), 0o755); err != nil {
		t.Fatal(err)
	}
	stateJSON, _ := json.Marshal(map[string]toolchainState{"nodejs": {Installed: toolchain.NodeJSVersion, Verified: true, ProbeVersion: toolchain.NodeJSVersion}})
	if err := os.WriteFile(filepath.Join(tcDir, "toolchains.json"), stateJSON, 0o600); err != nil {
		t.Fatal(err)
	}

	tcStore, err := NewToolchainStore(tcDir)
	if err != nil {
		t.Fatal(err)
	}
	d := New(Config{Token: sandboxToken}, nil, nil)
	d.SetToolchains(tcStore)
	local := NewLocalSandbox(d)
	h := d.Handler()

	// Start html runtime through HTTP Daemon API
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
		_, _ = local.StopRuntime(t.Context(), "demo-app")
	}()

	// Proxy through LocalSandbox directly
	resp, err := local.ProxyRuntime(t.Context(), "demo-app", http.MethodGet, "/ping", "", http.Header{
		"Authorization": []string{"Bearer app-jwt"},
		"Cookie":        []string{"mawam_session=secret; app_sid=app-1"},
	}, nil)
	if err != nil {
		t.Fatalf("ProxyRuntime failed: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	var buf bytes.Buffer
	_, _ = buf.ReadFrom(resp.Body)
	if resp.StatusCode != http.StatusOK || buf.String() != "hello-from-os-sandbox" {
		t.Fatalf("unexpected proxy response %d: %q", resp.StatusCode, buf.String())
	}

	stopped, err := local.StopRuntime(t.Context(), "demo-app")
	if err != nil {
		t.Fatalf("StopRuntime failed: %v", err)
	}
	if stopped.Running {
		t.Fatalf("expected running=false after stop, got %+v", stopped)
	}
}

func TestShimEnforcesLimitsBeforeExec(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("pre-exec prlimit test only runs on linux")
	}
	workDir := t.TempDir()
	lim := WorkloadLimits{
		CPUSeconds: 15,
		MaxFSizeMB: 1,
		MaxNoFile:  128,
		MaxProcs:   0,
	}
	cmd := exec.Command("cat", "/proc/self/limits")
	cleanup, err := prepareIsolatedWorkload("limits-test", workDir, cmd, lim, false)
	if err != nil {
		t.Fatalf("prepareIsolatedWorkload failed: %v", err)
	}
	defer cleanup()

	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("child command failed: %v\n%s", err, string(out))
	}
	limitsText := string(out)
	for _, want := range []string{"Max cpu time", "Max file size", "Max open files"} {
		if !strings.Contains(limitsText, want) {
			t.Fatalf("expected %q in /proc/self/limits:\n%s", want, limitsText)
		}
	}
	if !strings.Contains(limitsText, "1048576") {
		t.Fatalf("expected Max file size 1048576 (1MB) before exec:\n%s", limitsText)
	}

	outFile := filepath.Join(workDir, "big.bin")
	ddCmd := exec.Command("dd", "if=/dev/zero", "of="+outFile, "bs=1024", "count=2048")
	ddCleanup, err := prepareIsolatedWorkload("dd-test", workDir, ddCmd, lim, false)
	if err != nil {
		t.Fatalf("prepareIsolatedWorkload(dd) failed: %v", err)
	}
	defer ddCleanup()
	if err := ddCmd.Run(); err == nil {
		t.Fatalf("expected dd exceeding RLIMIT_FSIZE (1MB) to fail")
	}
}

func TestOSSandboxStrictRequiredFailClosed(t *testing.T) {
	t.Setenv("WORKLOAD_REQUIRE_OS_SANDBOX", "true")
	t.Setenv("SANDBOX_DRIVER", "basic")
	cmd := exec.Command("true")
	if _, err := prepareIsolatedWorkload("proj-a", t.TempDir(), cmd, DefaultRuntimeLimits(), false); err == nil {
		t.Fatalf("expected prepareIsolatedWorkload to fail closed when WORKLOAD_REQUIRE_OS_SANDBOX=true with driver=basic")
	}
}

func TestRunToolStepRespectsStrictOSSandbox(t *testing.T) {
	t.Setenv("WORKLOAD_REQUIRE_OS_SANDBOX", "true")
	t.Setenv("SANDBOX_DRIVER", "basic")
	dir := t.TempDir()
	step := runToolStep(t.Context(), dir, dir, "build-step", "echo", "hi")
	if step.OK {
		t.Fatalf("expected runToolStep to fail closed when WORKLOAD_REQUIRE_OS_SANDBOX=true with driver=basic")
	}
	if !strings.Contains(step.Output, "WORKLOAD_REQUIRE_OS_SANDBOX") {
		t.Fatalf("expected WORKLOAD_REQUIRE_OS_SANDBOX error in output, got %q", step.Output)
	}
}

func TestBwrapCanaryEnforcesFilesystemIsolation(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("bwrap canary test only runs on linux")
	}
	caps := detectOSCapabilities(DriverBwrap)
	if caps.ActiveDriver != DriverBwrap {
		t.Skip("bwrap not available in this test environment")
	}
	workDir := t.TempDir()
	outsideDir := t.TempDir()
	outsideFile := filepath.Join(outsideDir, "canary-escape.txt")
	cmd := exec.Command("sh", "-c", fmt.Sprintf("touch %q", outsideFile))
	cleanup, err := prepareIsolatedWorkloadWithOptions("canary", workDir, cmd, SandboxOptions{
		Driver:     DriverBwrap,
		IsolateNet: true,
		Limits:     DefaultBuildLimits(),
	})
	if err != nil {
		t.Fatalf("prepareIsolatedWorkloadWithOptions(bwrap): %v", err)
	}
	defer cleanup()
	if err := cmd.Run(); err == nil {
		t.Fatalf("expected bwrap to block write to %s outside workDir", outsideFile)
	}
	if _, statErr := os.Stat(outsideFile); !os.IsNotExist(statErr) {
		t.Fatalf("canary file %s should not exist outside sandbox", outsideFile)
	}

	// 2. Credential/env isolation canary: host secrets must not leak into bwrap workload
	t.Setenv("SANDBOX_TOKEN", "canary-secret-tok")
	t.Setenv("RUNNER_TOKEN", "canary-runner-tok")
	envCmd := exec.CommandContext(t.Context(), "sh", "-c", `env`)
	envCmd.Env = buildWorkloadEnv([]string{"PATH=/usr/bin:/bin", "HOME=" + workDir}, nil, 256)
	envCleanup, err := prepareIsolatedWorkloadWithOptions("canary-env", workDir, envCmd, SandboxOptions{
		Driver:     DriverBwrap,
		IsolateNet: true,
		Limits:     DefaultBuildLimits(),
	})
	if err != nil {
		t.Fatalf("prepareIsolatedWorkloadWithOptions(bwrap env): %v", err)
	}
	defer envCleanup()
	envOut, err := envCmd.CombinedOutput()
	if err != nil {
		t.Fatalf("bwrap env canary failed: %v\n%s", err, string(envOut))
	}
	if strings.Contains(string(envOut), "canary-secret-tok") || strings.Contains(string(envOut), "canary-runner-tok") {
		t.Fatalf("host secret leaked into bwrap workload env:\n%s", string(envOut))
	}

	// 3. Network isolation canary: IsolateNet=true blocks connecting to host loopback server
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	netCmd := exec.CommandContext(t.Context(), "sh", "-c", fmt.Sprintf("exec 3<>/dev/tcp/%s 2>/dev/null || exit 1", strings.TrimPrefix(srv.URL, "http://")))
	netCleanup, err := prepareIsolatedWorkloadWithOptions("canary-net", workDir, netCmd, SandboxOptions{
		Driver:     DriverBwrap,
		IsolateNet: true,
		Limits:     DefaultBuildLimits(),
	})
	if err != nil {
		t.Fatalf("prepareIsolatedWorkloadWithOptions(bwrap net): %v", err)
	}
	defer netCleanup()
	if err := netCmd.Run(); err == nil {
		t.Fatalf("expected bwrap --unshare-net to block connection to host %s", srv.URL)
	}
}

func TestValidateWorkloadAdmissionPolicyConsistency(t *testing.T) {
	bwrapFull := SandboxCapabilities{
		ActiveDriver:        DriverBwrap,
		BwrapAvailable:      true,
		FilesystemIsolation: true,
		ProcessIsolation:    true,
		NetworkIsolation:    true,
	}
	landlockNoNet := SandboxCapabilities{
		ActiveDriver:        DriverLandlock,
		LandlockABI:         3,
		FilesystemIsolation: true,
		NetworkIsolation:    false,
	}
	basicCaps := SandboxCapabilities{
		ActiveDriver:  DriverBasic,
		DegradedMode:  true,
		BlockedReason: "no kernel sandbox",
	}

	// 1. Default/unset env: strict-by-default blocks basic/degraded and missing network isolation.
	t.Setenv("WORKLOAD_REQUIRE_OS_SANDBOX", "")
	t.Setenv("WORKLOAD_ALLOW_UNSAFE_BASIC", "")
	if err := validateWorkloadAdmission(basicCaps, SandboxOptions{}); err == nil {
		t.Fatal("expected default strict policy to block DriverBasic")
	}
	if err := validateWorkloadAdmission(landlockNoNet, SandboxOptions{IsolateNet: true}); err == nil {
		t.Fatal("expected default strict policy to block IsolateNet when NetworkIsolation=false")
	}
	if err := validateWorkloadAdmission(bwrapFull, SandboxOptions{IsolateNet: true}); err != nil {
		t.Fatalf("expected bwrapFull to pass default strict policy, got: %v", err)
	}

	// 2. Explicit WORKLOAD_REQUIRE_OS_SANDBOX=true matches default strict policy.
	t.Setenv("WORKLOAD_REQUIRE_OS_SANDBOX", "true")
	if err := validateWorkloadAdmission(basicCaps, SandboxOptions{}); err == nil {
		t.Fatal("expected explicit strict policy to block DriverBasic")
	}
	if err := validateWorkloadAdmission(landlockNoNet, SandboxOptions{IsolateNet: true}); err == nil {
		t.Fatal("expected explicit strict policy to block IsolateNet when NetworkIsolation=false")
	}

	// 3. Explicit degraded authorization allows DriverBasic and missing NetworkIsolation.
	t.Setenv("WORKLOAD_ALLOW_UNSAFE_BASIC", "true")
	if err := validateWorkloadAdmission(basicCaps, SandboxOptions{}); err != nil {
		t.Fatalf("expected WORKLOAD_ALLOW_UNSAFE_BASIC=true to allow DriverBasic, got: %v", err)
	}
	if err := validateWorkloadAdmission(landlockNoNet, SandboxOptions{IsolateNet: true}); err != nil {
		t.Fatalf("expected WORKLOAD_ALLOW_UNSAFE_BASIC=true to allow IsolateNet without NetworkIsolation, got: %v", err)
	}

	t.Setenv("WORKLOAD_ALLOW_UNSAFE_BASIC", "")
	t.Setenv("WORKLOAD_REQUIRE_OS_SANDBOX", "false")
	if err := validateWorkloadAdmission(basicCaps, SandboxOptions{}); err != nil {
		t.Fatalf("expected WORKLOAD_REQUIRE_OS_SANDBOX=false to allow DriverBasic, got: %v", err)
	}
	if err := validateWorkloadAdmission(landlockNoNet, SandboxOptions{IsolateNet: true}); err != nil {
		t.Fatalf("expected WORKLOAD_REQUIRE_OS_SANDBOX=false to allow IsolateNet without NetworkIsolation, got: %v", err)
	}
}
