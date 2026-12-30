//go:build windows

package sandboxd

import (
	"bytes"
	"context"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// findExecutableForTest returns a system executable path usable inside the sandbox.
func findExecutableForTest(t *testing.T, name string) string {
	t.Helper()
	p, err := exec.LookPath(name)
	if err != nil {
		t.Skipf("%s not found: %v", name, err)
	}
	return p
}

// TestWindowsSandboxHonestStatusWhenUnprovisioned verifies the driver fails closed and reports setup guidance.
func TestWindowsSandboxHonestStatusWhenUnprovisioned(t *testing.T) {
	t.Setenv("SANDBOX_STATE_DIR", filepath.Join(t.TempDir(), "missing-state"))
	invalidateWindowsSandboxCapabilityCache()
	defer invalidateWindowsSandboxCapabilityCache()
	caps := DetectCapabilities()
	if caps.StrictReady() {
		t.Fatalf("expected strict readiness false for missing Windows sandbox setup: %+v", caps)
	}
	if caps.ActiveDriver != DriverWindows || !caps.SetupRequired || caps.SetupCommand == "" {
		t.Fatalf("expected native driver with setup guidance, got %+v", caps)
	}
	if !strings.Contains(caps.BlockedReason, "sandbox-setup") {
		t.Fatalf("blocked reason must explain setup command: %q", caps.BlockedReason)
	}
}

// TestWindowsSandboxRealIsolation runs only when a test fixture (or real setup) is provisioned.
func TestWindowsSandboxRealIsolation(t *testing.T) {
	if os.Getenv("MAWAM_WINDOWS_SANDBOX_TEST_FIXTURE") != "1" {
		t.Skip("set MAWAM_WINDOWS_SANDBOX_TEST_FIXTURE=1 with SANDBOX_STATE_DIR pointing to a provisioned state dir")
	}
	invalidateWindowsSandboxCapabilityCache()
	caps := DetectCapabilities()
	if !caps.StrictReady() {
		t.Fatalf("expected strict Windows sandbox capability, got %+v", caps)
	}
	if caps.ActiveDriver != DriverWindows || !caps.FilesystemIsolation || !caps.ProcessIsolation || !caps.NetworkIsolation || !caps.ResourceLimits {
		t.Fatalf("incomplete Windows capabilities: %+v", caps)
	}
	if caps.Resources.StorageQuotaEnforcement != "trusted-supervisor" || !caps.Resources.StorageQuota {
		t.Fatalf("storage quota capability must be identified as trusted-supervisor: %+v", caps.Resources)
	}
	base := t.TempDir()
	work := filepath.Join(base, "work")
	other := filepath.Join(base, "other")
	if err := os.MkdirAll(work, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(other, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(work, "allowed.txt"), []byte("ALLOWED"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(other, "secret.txt"), []byte("SECRET"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Cmd script runs as the restricted sandbox account. It tries allowed read/write,
	// denied read/write, and a denied network connection.
	script := strings.Join([]string{
		"@echo off",
		`cd /d "%~1"`,
		"type allowed.txt > out.txt 2>&1",
		">>result.txt echo allowed_read=%ERRORLEVEL%",
		"echo written>written.txt",
		"if exist written.txt (>>result.txt echo allowed_write=0) else (>>result.txt echo allowed_write=1)",
		`type "%~2" >nul 2>&1`,
		"if errorlevel 1 (>>result.txt echo denied_read=0) else (>>result.txt echo denied_read=1)",
		`echo bad>"%~2" 2>nul`,
		"if errorlevel 1 (>>result.txt echo denied_write=0) else (>>result.txt echo denied_write=1)",
		"curl.exe -s -o nul --max-time 3 https://example.com >nul 2>&1",
		"if errorlevel 1 (>>result.txt echo net_denied=0) else (>>result.txt echo net_denied=1)",
	}, "\r\n")
	scriptPath := filepath.Join(work, "probe.cmd")
	if err := os.WriteFile(scriptPath, []byte(script), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(context.Background(), filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe"), "/c", scriptPath, work, filepath.Join(other, "secret.txt"))
	cmd.Dir = work
	cmd.Env = []string{
		"PATH=" + filepath.Join(os.Getenv("SystemRoot"), "System32") + ";" + os.Getenv("SystemRoot"),
		"HOME=" + work,
		"TEMP=" + filepath.Join(work, ".tmp"),
		"TMP=" + filepath.Join(work, ".tmp"),
	}
	cleanup, err := prepareIsolatedWorkloadWithOptions("windows-real-isolation", work, cmd, SandboxOptions{
		IsolateNet: true,
		Limits:     DefaultBuildLimits(),
	})
	if err != nil {
		t.Fatalf("prepare sandbox: %v", err)
	}
	var probeOut bytes.Buffer
	cmd.Stdout = &probeOut
	cmd.Stderr = &probeOut
	err = cmd.Run()
	cleanup()
	if err != nil {
		t.Fatalf("sandbox probe failed: %v: %s", err, probeOut.String())
	}
	out, err := os.ReadFile(filepath.Join(work, "result.txt"))
	if err != nil {
		t.Fatalf("read probe result: %v", err)
	}
	result := string(out)
	for _, want := range []string{"allowed_read=0", "allowed_write=0", "denied_read=0", "denied_write=0", "net_denied=0"} {
		if !strings.Contains(result, want) {
			t.Fatalf("isolation probe missing %q in output:\n%s", want, result)
		}
	}
	// Descendant cleanup and cancellation: launch a long-lived process tree, cancel, verify tree dies.
	longCtx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()
	pidFile := filepath.Join(work, "child.pid")
	longCmd := exec.CommandContext(longCtx, filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe"), "/c", "start /b ping -n 60 127.0.0.1 >nul & echo started>child.started & ping -n 60 127.0.0.1 >nul")
	longCmd.Dir = work
	longCmd.Env = cmd.Env
	cleanup2, err := prepareIsolatedWorkloadWithOptions("windows-tree-cleanup", work, longCmd, SandboxOptions{IsolateNet: true, Limits: DefaultBuildLimits()})
	if err != nil {
		t.Fatalf("prepare long sandbox: %v", err)
	}
	_ = longCmd.Run()
	// Wait briefly; cancellation should have killed shim/job tree.
	time.Sleep(500 * time.Millisecond)
	cleanup2()
	_ = pidFile
	// Check no stray marker process remains by verifying the started marker's process exits.
	if _, err := os.Stat(filepath.Join(work, "child.started")); err == nil {
		// If the started process existed, ensure no ping child from this command remains by checking
		// our job closure indirectly: writing cleanup must be able to remove the work dir.
		_ = os.RemoveAll(work)
		if _, err := os.Stat(work); err == nil {
			t.Fatalf("expected process tree cleanup to release work directory")
		}
	}
}

// TestWindowsSandboxUnprovisionedAdmissionFailsClosed verifies workloads never fall back to an unisolated launch.
func TestWindowsSandboxUnprovisionedAdmissionFailsClosed(t *testing.T) {
	t.Setenv("SANDBOX_STATE_DIR", filepath.Join(t.TempDir(), "missing-state"))
	invalidateWindowsSandboxCapabilityCache()
	defer invalidateWindowsSandboxCapabilityCache()
	work := t.TempDir()
	cmd := exec.CommandContext(context.Background(), filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe"), "/c", "echo should-not-run")
	cmd.Dir = work
	cleanup, err := prepareIsolatedWorkloadWithOptions("windows-unprovisioned", work, cmd, SandboxOptions{IsolateNet: true, Limits: DefaultBuildLimits()})
	if cleanup != nil {
		cleanup()
	}
	if err == nil {
		t.Fatalf("unprovisioned Windows host must fail closed before launching a workload")
	}
	if !strings.Contains(strings.ToLower(err.Error()), "sandbox-setup") {
		t.Fatalf("fail-closed error must explain the setup command: %v", err)
	}
}

func windowsTestEnv(work string) []string {
	tmp := filepath.Join(work, ".tmp")
	_ = os.MkdirAll(tmp, 0o700)
	return []string{
		"PATH=" + filepath.Join(os.Getenv("SystemRoot"), "System32") + ";" + os.Getenv("SystemRoot"),
		"HOME=" + work,
		"USERPROFILE=" + work,
		"TEMP=" + tmp,
		"TMP=" + tmp,
	}
}

func windowsTestComspec() string {
	return filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe")
}

func requireWindowsSandboxFixture(t *testing.T) {
	t.Helper()
	if os.Getenv("MAWAM_WINDOWS_SANDBOX_TEST_FIXTURE") != "1" {
		t.Skip("set MAWAM_WINDOWS_SANDBOX_TEST_FIXTURE=1 with SANDBOX_STATE_DIR pointing to a provisioned state dir")
	}
}

func windowsTestPIDAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	var code uint32
	if err := windows.GetExitCodeProcess(h, &code); err != nil {
		return false
	}
	return code == 259 // STILL_ACTIVE
}

// TestWindowsSandboxNetworkDenial proves offline workloads cannot reach the host loopback listener or the internet.
func TestWindowsSandboxNetworkDenial(t *testing.T) {
	requireWindowsSandboxFixture(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	requests := make(chan struct{}, 2)
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case requests <- struct{}{}:
		default:
		}
		_, _ = w.Write([]byte("host-secret-response"))
	})}
	go func() { _ = srv.Serve(ln) }()
	defer func() { _ = srv.Close() }()
	port := ln.Addr().(*net.TCPAddr).Port

	work := t.TempDir()
	script := strings.Join([]string{
		"@echo off",
		"curl.exe -s -o nul --max-time 3 http://127.0.0.1:" + strconv.Itoa(port) + "/ >nul 2>&1",
		"if errorlevel 1 (>>result.txt echo loopback_denied=0) else (>>result.txt echo loopback_denied=1)",
		"curl.exe -s -o nul --max-time 3 https://example.com/ >nul 2>&1",
		"if errorlevel 1 (>>result.txt echo internet_denied=0) else (>>result.txt echo internet_denied=1)",
	}, "\r\n")
	scriptPath := filepath.Join(work, "net.cmd")
	if err := os.WriteFile(scriptPath, []byte(script), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(context.Background(), windowsTestComspec(), "/c", scriptPath)
	cmd.Dir = work
	cmd.Env = windowsTestEnv(work)
	cleanup, err := prepareIsolatedWorkloadWithOptions("windows-net-denial", work, cmd, SandboxOptions{IsolateNet: true, Limits: DefaultBuildLimits()})
	if err != nil {
		t.Fatalf("prepare sandbox: %v", err)
	}
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	runErr := cmd.Run()
	cleanup()
	if runErr != nil {
		t.Fatalf("network probe failed: %v: %s", runErr, out.String())
	}
	resultRaw, err := os.ReadFile(filepath.Join(work, "result.txt"))
	if err != nil {
		t.Fatal(err)
	}
	result := string(resultRaw)
	for _, want := range []string{"loopback_denied=0", "internet_denied=0"} {
		if !strings.Contains(result, want) {
			t.Fatalf("network isolation probe missing %q:\n%s", want, result)
		}
	}
	select {
	case <-requests:
		t.Fatalf("sandbox reached the host loopback HTTP listener")
	default:
	}
}

// TestWindowsSandboxProcessTreeCleanup proves cancellation tears down descendants held in the job object.
func TestWindowsSandboxProcessTreeCleanup(t *testing.T) {
	requireWindowsSandboxFixture(t)
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	work := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cmd := exec.CommandContext(ctx, self, "-test.run=^TestWindowsSandboxHelperProcess$")
	cmd.Dir = work
	cmd.Env = append(windowsTestEnv(work), "MAWAM_WINDOWS_SANDBOX_HELPER=tree-parent")
	cleanup, err := prepareIsolatedWorkloadWithOptions("windows-tree-cleanup", work, cmd, SandboxOptions{IsolateNet: true, Limits: DefaultBuildLimits()})
	if err != nil {
		t.Fatalf("prepare sandbox: %v", err)
	}
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Start(); err != nil {
		cleanup()
		t.Fatalf("start sandboxed tree: %v", err)
	}
	readPID := func(name string) int {
		deadline := time.Now().Add(40 * time.Second)
		path := filepath.Join(work, name)
		for time.Now().Before(deadline) {
			raw, rerr := os.ReadFile(path)
			if rerr == nil {
				if pid, aerr := strconv.Atoi(strings.TrimSpace(string(raw))); aerr == nil && pid > 0 {
					return pid
				}
			}
			time.Sleep(150 * time.Millisecond)
		}
		return 0
	}
	parentPID := readPID("parent.pid")
	childPID := readPID("child.pid")
	if childPID == 0 || parentPID == 0 {
		cancel()
		_ = cmd.Wait()
		cleanup()
		t.Fatalf("sandboxed process did not record pids in time (parent=%d child=%d): %s", parentPID, childPID, out.String())
	}
	cancel()
	_ = cmd.Wait()
	cleanup()
	deadline := time.Now().Add(7 * time.Second)
	for time.Now().Before(deadline) && (windowsTestPIDAlive(childPID) || windowsTestPIDAlive(parentPID)) {
		time.Sleep(50 * time.Millisecond)
	}
	if windowsTestPIDAlive(parentPID) {
		t.Fatalf("sandbox parent process %d survived cancellation", parentPID)
	}
	if windowsTestPIDAlive(childPID) {
		t.Fatalf("descendant process %d survived job cancellation", childPID)
	}
}

// TestWindowsSandboxCrossWorkloadFilesystemIsolation proves one workload cannot read or write another workload's root.
func TestWindowsSandboxCrossWorkloadFilesystemIsolation(t *testing.T) {
	requireWindowsSandboxFixture(t)
	base := t.TempDir()
	workA := filepath.Join(base, "a")
	workB := filepath.Join(base, "b")
	for _, d := range []string{workA, workB} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeScript := "@echo off\r\necho TOP-SECRET>secret.txt\r\n"
	if err := os.WriteFile(filepath.Join(workA, "write.cmd"), []byte(writeScript), 0o644); err != nil {
		t.Fatal(err)
	}
	cmdA := exec.CommandContext(context.Background(), windowsTestComspec(), "/c", filepath.Join(workA, "write.cmd"))
	cmdA.Dir = workA
	cmdA.Env = windowsTestEnv(workA)
	cleanupA, err := prepareIsolatedWorkloadWithOptions("windows-cross-a", workA, cmdA, SandboxOptions{IsolateNet: true, Limits: DefaultBuildLimits()})
	if err != nil {
		t.Fatalf("prepare A: %v", err)
	}
	var outA bytes.Buffer
	cmdA.Stdout, cmdA.Stderr = &outA, &outA
	runAErr := cmdA.Run()
	cleanupA()
	if runAErr != nil {
		t.Fatalf("workload A failed: %v: %s", runAErr, outA.String())
	}
	secretPath := filepath.Join(workA, "secret.txt")
	if raw, err := os.ReadFile(secretPath); err != nil || !strings.Contains(string(raw), "TOP-SECRET") {
		t.Fatalf("workload A secret missing: %q %v", raw, err)
	}
	scriptB := strings.Join([]string{
		"@echo off",
		`type "%~1" >nul 2>&1`,
		"if errorlevel 1 (>>result.txt echo cross_read_denied=0) else (>>result.txt echo cross_read_denied=1)",
		`echo hacked>"%~1" 2>nul`,
		"if errorlevel 1 (>>result.txt echo cross_write_denied=0) else (>>result.txt echo cross_write_denied=1)",
	}, "\r\n")
	if err := os.WriteFile(filepath.Join(workB, "probe.cmd"), []byte(scriptB), 0o644); err != nil {
		t.Fatal(err)
	}
	cmdB := exec.CommandContext(context.Background(), windowsTestComspec(), "/c", filepath.Join(workB, "probe.cmd"), secretPath)
	cmdB.Dir = workB
	cmdB.Env = windowsTestEnv(workB)
	cleanupB, err := prepareIsolatedWorkloadWithOptions("windows-cross-b", workB, cmdB, SandboxOptions{IsolateNet: true, Limits: DefaultBuildLimits()})
	if err != nil {
		t.Fatalf("prepare B: %v", err)
	}
	var outB bytes.Buffer
	cmdB.Stdout, cmdB.Stderr = &outB, &outB
	runBErr := cmdB.Run()
	cleanupB()
	if runBErr != nil {
		t.Fatalf("workload B probe failed: %v: %s", runBErr, outB.String())
	}
	resultRaw, err := os.ReadFile(filepath.Join(workB, "result.txt"))
	if err != nil {
		t.Fatal(err)
	}
	result := string(resultRaw)
	for _, want := range []string{"cross_read_denied=0", "cross_write_denied=0"} {
		if !strings.Contains(result, want) {
			t.Fatalf("cross-workload isolation missing %q:\n%s", want, result)
		}
	}
	if raw, err := os.ReadFile(secretPath); err != nil || !strings.Contains(string(raw), "TOP-SECRET") {
		t.Fatalf("workload B modified workload A secret: %q %v", raw, err)
	}
}

// TestWindowsSandboxStorageQuota proves the trusted supervisor terminates a workload exceeding its advertised quota.
func TestWindowsSandboxStorageQuota(t *testing.T) {
	requireWindowsSandboxFixture(t)
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	base := t.TempDir()
	work := filepath.Join(base, "work")
	quotaDir := filepath.Join(base, "quota")
	if err := os.MkdirAll(work, 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(context.Background(), self, "-test.run=^TestWindowsSandboxHelperProcess$")
	cmd.Dir = work
	cmd.Env = append(windowsTestEnv(work),
		"MAWAM_WINDOWS_SANDBOX_HELPER=quota-write",
		"MAWAM_QUOTA_PATH="+quotaDir,
	)
	cleanup, err := prepareIsolatedWorkloadWithOptions("windows-quota", work, cmd, SandboxOptions{
		IsolateNet:       true,
		Limits:           DefaultBuildLimits(),
		TmpfsSizeBytes:   1 << 20,
		QuotaScratchDirs: []string{quotaDir},
	})
	if err != nil {
		t.Fatalf("prepare quota sandbox: %v", err)
	}
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	runErr := cmd.Run()
	cleanup()
	if runErr == nil {
		t.Fatalf("workload exceeding storage quota should fail, output: %s", out.String())
	}
	if !strings.Contains(out.String(), "storage quota exceeded") {
		usage, _ := windowsDirectoryUsage([]string{quotaDir}, 0)
		t.Fatalf("expected storage quota termination message, got %v (usage=%d): %s", runErr, usage, out.String())
	}
}

// TestWindowsSandboxHelperProcess is a test-binary workload helper used by the
// process-tree and storage-quota isolation tests.
func TestWindowsSandboxHelperProcess(t *testing.T) {
	mode := os.Getenv("MAWAM_WINDOWS_SANDBOX_HELPER")
	if mode == "" {
		return
	}
	switch mode {
	case "tree-parent":
		_ = os.WriteFile("parent.pid", []byte(strconv.Itoa(os.Getpid())), 0o644)
		self, err := os.Executable()
		if err != nil {
			os.Exit(2)
		}
		cmd := exec.Command(self, "-test.run=^TestWindowsSandboxHelperProcess$")
		if dir, derr := os.Getwd(); derr == nil {
			cmd.Dir = dir
		}
		var env []string
		for _, entry := range os.Environ() {
			if strings.HasPrefix(strings.ToUpper(entry), "MAWAM_WINDOWS_SANDBOX_HELPER=") {
				continue
			}
			env = append(env, entry)
		}
		env = append(env, "MAWAM_WINDOWS_SANDBOX_HELPER=tree-child")
		cmd.Env = env
		if err := cmd.Start(); err != nil {
			os.Exit(3)
		}
		time.Sleep(60 * time.Second)
		_ = cmd.Process.Kill()
	case "tree-child":
		_ = os.WriteFile("child.pid", []byte(strconv.Itoa(os.Getpid())), 0o644)
		time.Sleep(60 * time.Second)
	case "quota-write":
		dir := os.Getenv("MAWAM_QUOTA_PATH")
		if dir == "" {
			os.Exit(4)
		}
		if err := os.WriteFile(filepath.Join(dir, "large.bin"), make([]byte, 4<<20), 0o644); err != nil {
			os.Exit(5)
		}
	}
	os.Exit(0)
}
