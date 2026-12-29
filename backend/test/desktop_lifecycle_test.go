package workspace_e2e

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/buildinfo"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/config"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/launch"
)

func freePort(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	_ = ln.Close()
	return port
}

func buildMawamBinary(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "mawam")
	cmd := exec.Command("go", "build", "-trimpath", "-o", bin, "./cmd/mawam")
	cmd.Dir = filepath.Join("..")
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build mawam: %v\n%s", err, out)
	}
	return bin
}

func clearLaunchEnv(t *testing.T) {
	t.Helper()
	for _, key := range []string{"MAWAM_HOME", "PORT", "BIND_HOST", "ISSUER", "DB_DRIVER", "DB_DSN", "PROJECTS_DIR", "ADMIN_BOOTSTRAP_FILE", "ADMIN_EMAIL", "ADMIN_PASSWORD", "WEB_DIR", "SANDBOX_STATE_DIR", "PROJECT_DB_DIR", "MAWAM_DAEMON_OWNER"} {
		prev, had := os.LookupEnv(key)
		_ = os.Unsetenv(key)
		key := key
		t.Cleanup(func() {
			if had {
				_ = os.Setenv(key, prev)
			} else {
				_ = os.Unsetenv(key)
			}
		})
	}
}

func TestSharedRuntimeLifecycleOwnershipConflictsAndIncompatibleRevisions(t *testing.T) {
	clearLaunchEnv(t)
	bin := buildMawamBinary(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	home := t.TempDir()
	t.Setenv("MAWAM_HOME", home)
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "LifecycleTestPass!2026")
	port := freePort(t)
	flags := launch.ServeFlags{Port: port, Issuer: "http://localhost:" + port}

	first, err := launch.Start(ctx, launch.StartOptions{
		Executable: bin,
		Flags:      flags,
		ServeArgs:  []string{"--port", port, "--issuer", "http://localhost:" + port},
		Owner:      "desktop:owner-a",
	})
	if err != nil {
		t.Fatalf("initial start: %v", err)
	}
	if !first.StartedByUs || first.AlreadyRunning || first.Instance.PID <= 0 {
		t.Fatalf("unexpected first start result: %+v", first)
	}
	paths := config.ResolveXDGPaths()
	inst, err := launch.ReadInstance(paths.InstanceFile)
	if err != nil {
		t.Fatalf("read instance: %v", err)
	}
	if inst.Owner != "desktop:owner-a" || inst.Port != port || inst.ProfileID == "" {
		t.Fatalf("unexpected metadata: %+v", inst)
	}
	if err := launch.VerifyRuntime(inst, true); err != nil {
		t.Fatalf("verify runtime: %v", err)
	}

	// The identity endpoint refuses unauthenticated/foreign callers.
	unauth, err := http.Get("http://127.0.0.1:" + port + launch.IdentityPath)
	if err != nil {
		t.Fatal(err)
	}
	_ = unauth.Body.Close()
	if unauth.StatusCode != http.StatusNotFound {
		t.Fatalf("identity without token = %d, want 404", unauth.StatusCode)
	}

	// A second launcher attaches to the verified runtime instead of spawning a duplicate.
	second, err := launch.Start(ctx, launch.StartOptions{
		Executable:      bin,
		Flags:           flags,
		ServeArgs:       []string{"--port", port, "--issuer", "http://localhost:" + port},
		Owner:           "desktop:owner-b",
		RequireVerified: true,
	})
	if err != nil {
		t.Fatalf("second start: %v", err)
	}
	if !second.AlreadyRunning || second.Instance.PID != first.Instance.PID || second.Instance.InstanceID != first.Instance.InstanceID {
		t.Fatalf("second launcher did not attach to the same runtime: %+v", second)
	}

	// Wrong-owner cleanup must not stop a daemon owned by another launcher.
	if stopped, err := launch.StopOwned(paths, "desktop:owner-b", inst.InstanceID, false); err != nil || stopped {
		t.Fatalf("wrong owner stop = %v, %v", stopped, err)
	}
	if !launch.ProcessAlive(inst.PID) {
		t.Fatal("wrong-owner cleanup stopped the runtime")
	}

	// Incompatible compiled revision is rejected with actionable guidance and does not kill the daemon.
	prevRevision := buildinfo.Revision
	buildinfo.Revision = "incompatible-revision"
	_, err = launch.Start(ctx, launch.StartOptions{
		Executable:      bin,
		Flags:           flags,
		ServeArgs:       []string{"--port", port, "--issuer", "http://localhost:" + port},
		Owner:           "desktop:owner-c",
		RequireVerified: true,
	})
	buildinfo.Revision = prevRevision
	if err == nil || !strings.Contains(err.Error(), "incompatible") || !strings.Contains(err.Error(), "mawam stop") {
		t.Fatalf("expected incompatible revision error, got %v", err)
	}
	if !launch.ProcessAlive(inst.PID) {
		t.Fatal("incompatible attach attempt killed the running daemon")
	}

	// Owner can stop its own runtime; metadata and health disappear.
	stopped, err := launch.StopOwned(paths, "desktop:owner-a", inst.InstanceID, false)
	if err != nil || !stopped {
		t.Fatalf("StopOwned = %v, %v", stopped, err)
	}
	if launch.ProcessAlive(inst.PID) {
		t.Fatal("owned daemon still alive after StopOwned")
	}
	if _, err := os.Stat(paths.InstanceFile); !os.IsNotExist(err) {
		t.Fatalf("instance metadata remains after stop: %v", err)
	}

	// Stale metadata from a dead process is cleaned and does not block a fresh start.
	stale := launch.Instance{InstanceID: "stale-instance", Token: strings.Repeat("a", 64), PID: 99999999, ProcessID: "linux:dead-process", Owner: "cli", ProfileID: launch.ProfileID(paths, &config.Config{DBDriver: "sqlite", DBDSN: paths.DBPath}), Version: "dev", Revision: "unknown", Issuer: flags.Issuer, BindHost: "127.0.0.1", Port: port, StartedAt: time.Now().UTC()}
	if err := launch.WriteInstance(paths.InstanceFile, stale); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(paths.PIDFile, []byte("99999999\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	restarted, err := launch.Start(ctx, launch.StartOptions{
		Executable: bin,
		Flags:      flags,
		ServeArgs:  []string{"--port", port, "--issuer", "http://localhost:" + port},
		Owner:      "cli",
	})
	if err != nil {
		t.Fatalf("restart after stale metadata: %v", err)
	}
	if restarted.AlreadyRunning || restarted.Instance.InstanceID == stale.InstanceID {
		t.Fatalf("stale metadata was reused: %+v", restarted)
	}
	if stopRes, err := launch.Stop(paths); err != nil || !stopRes.Stopped {
		t.Fatalf("stop restarted runtime: %+v %v", stopRes, err)
	}

	// A foreign listener on the port is never killed and is reported clearly.
	foreignLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = foreignLn.Close() }()
	_, foreignPort, _ := net.SplitHostPort(foreignLn.Addr().String())
	go func() {
		for {
			conn, acceptErr := foreignLn.Accept()
			if acceptErr != nil {
				return
			}
			_ = conn.Close()
		}
	}()
	t.Setenv("MAWAM_HOME", t.TempDir())
	t.Setenv("PORT", "")
	_, err = launch.Start(ctx, launch.StartOptions{
		Executable:      bin,
		Flags:           launch.ServeFlags{Port: foreignPort, Issuer: "http://localhost:" + foreignPort},
		ServeArgs:       []string{"--port", foreignPort, "--issuer", "http://localhost:" + foreignPort},
		Owner:           "desktop:owner-foreign",
		RequireVerified: true,
	})
	if err == nil || !strings.Contains(err.Error(), "already in use by a process that Workspace did not start") {
		t.Fatalf("expected foreign port conflict error, got %v", err)
	}
	if errors.Is(err, context.Canceled) {
		t.Fatal("unexpected context cancellation")
	}
	conn, dialErr := net.DialTimeout("tcp", foreignLn.Addr().String(), time.Second)
	if dialErr != nil {
		t.Fatalf("foreign listener was disturbed: %v", dialErr)
	}
	_ = conn.Close()
}

func TestInstanceMetadataProfileMismatchDoesNotAttach(t *testing.T) {
	clearLaunchEnv(t)
	home := t.TempDir()
	t.Setenv("MAWAM_HOME", home)
	paths, err := launch.ApplyConfigDefaults(launch.ServeFlags{})
	if err != nil {
		t.Fatal(err)
	}
	inst, err := launch.NewInstance("some-other-profile", "cli", "http://localhost:8787", "127.0.0.1", "8787")
	if err != nil {
		t.Fatal(err)
	}
	if err := launch.WriteInstance(paths.InstanceFile, inst); err != nil {
		t.Fatal(err)
	}
	if _, err := launch.VerifyExisting(paths, "different-profile", true); err == nil || !strings.Contains(err.Error(), "different Workspace profile") {
		t.Fatalf("expected profile mismatch rejection, got %v", err)
	}
}

func TestRuntimeIdentityRejectsFakeListenerAndPIDReuse(t *testing.T) {
	clearLaunchEnv(t)
	bin := buildMawamBinary(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	home := t.TempDir()
	t.Setenv("MAWAM_HOME", home)
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "LifecycleTestPass!2026")
	paths := config.ResolveXDGPaths()
	port := freePort(t)
	flags := launch.ServeFlags{Port: port, Issuer: "http://localhost:" + port}
	if _, err := launch.ApplyConfigDefaults(flags); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	profileID := launch.ProfileID(paths, cfg)
	procID, err := launch.ProcessIdentity(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}

	// A live PID with a spoofed/fake listener must not be signalled by Stop.
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("not the runtime identity proof"))
	}))
	fakeURL, _ := url.Parse(fake.URL)
	inst, err := launch.NewInstance(profileID, "desktop:test", flags.Issuer, "127.0.0.1", fakeURL.Port())
	if err != nil {
		t.Fatal(err)
	}
	inst.PID = os.Getpid()
	inst.ProcessID = procID
	if err := launch.WriteInstance(paths.InstanceFile, inst); err != nil {
		t.Fatal(err)
	}
	if err := launch.WritePID(paths.PIDFile, os.Getpid()); err != nil {
		t.Fatal(err)
	}
	if _, err := launch.Stop(paths); err == nil || !strings.Contains(err.Error(), "refusing to stop unverified") {
		t.Fatalf("Stop against fake listener = %v, want refusal", err)
	}
	if !launch.ProcessAlive(os.Getpid()) {
		t.Fatal("Stop signalled the current process")
	}
	if _, err := os.Stat(paths.InstanceFile); err != nil {
		t.Fatal("refused Stop removed instance metadata")
	}

	// Same PID but different process identity (PID reuse) is stale metadata, not a signal target.
	inst.ProcessID = "different-process-identity"
	if err := launch.WriteInstance(paths.InstanceFile, inst); err != nil {
		t.Fatal(err)
	}
	if res, err := launch.Stop(paths); err != nil || res.Stopped {
		t.Fatalf("stale PID reuse Stop = %+v, %v", res, err)
	}
	if !launch.ProcessAlive(os.Getpid()) {
		t.Fatal("stale PID reuse Stop signalled the current process")
	}
	if _, err := os.Stat(paths.InstanceFile); !os.IsNotExist(err) {
		t.Fatal("stale metadata was not cleaned up")
	}
	if _, err := os.Stat(paths.PIDFile); !os.IsNotExist(err) {
		t.Fatal("stale PID file was not cleaned up")
	}
	fake.Close()

	// Start also treats the live-but-reused PID metadata as stale and starts cleanly.
	inst.ProcessID = "different-process-identity"
	if err := launch.WriteInstance(paths.InstanceFile, inst); err != nil {
		t.Fatal(err)
	}
	if err := launch.WritePID(paths.PIDFile, os.Getpid()); err != nil {
		t.Fatal(err)
	}
	started, err := launch.Start(ctx, launch.StartOptions{
		Executable:      bin,
		Flags:           flags,
		ServeArgs:       []string{"--port", port, "--issuer", flags.Issuer},
		Owner:           "cli",
		RequireVerified: true,
	})
	if err != nil {
		t.Fatalf("Start after PID-reuse stale metadata: %v", err)
	}
	if !started.StartedByUs || started.Instance.PID == os.Getpid() || started.Instance.InstanceID == inst.InstanceID {
		t.Fatalf("stale PID-reuse metadata was not replaced: %+v", started)
	}
	res, err := launch.Stop(paths)
	if err != nil || !res.Stopped || res.Forced {
		t.Fatalf("graceful Stop after restart = %+v, %v", res, err)
	}
}

func TestConcurrentStartSerializesAndForegroundServeCannotRace(t *testing.T) {
	clearLaunchEnv(t)
	bin := buildMawamBinary(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	home := t.TempDir()
	t.Setenv("MAWAM_HOME", home)
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "LifecycleTestPass!2026")
	port := freePort(t)
	flags := launch.ServeFlags{Port: port, Issuer: "http://localhost:" + port}

	type startOutcome struct {
		res launch.StartResult
		err error
	}
	results := make(chan startOutcome, 2)
	for _, owner := range []string{"desktop:concurrent-a", "desktop:concurrent-b"} {
		owner := owner
		go func() {
			res, err := launch.Start(ctx, launch.StartOptions{
				Executable:      bin,
				Flags:           flags,
				ServeArgs:       []string{"--port", port, "--issuer", flags.Issuer},
				Owner:           owner,
				RequireVerified: true,
				RequireLoopback: true,
			})
			results <- startOutcome{res: res, err: err}
		}()
	}
	first := <-results
	second := <-results
	if first.err != nil || second.err != nil {
		t.Fatalf("concurrent starts failed: %v / %v", first.err, second.err)
	}
	if first.res.Instance.InstanceID != second.res.Instance.InstanceID || first.res.Instance.PID != second.res.Instance.PID {
		t.Fatalf("concurrent starts created different runtimes: %+v / %+v", first.res, second.res)
	}
	startedCount := 0
	for _, outcome := range []startOutcome{first, second} {
		if outcome.res.StartedByUs {
			startedCount++
		}
	}
	if startedCount != 1 {
		t.Fatalf("concurrent starts: StartedByUs count = %d, want 1", startedCount)
	}
	if res, err := launch.Stop(config.ResolveXDGPaths()); err != nil || !res.Stopped || res.Forced {
		t.Fatalf("stop concurrent runtime = %+v, %v", res, err)
	}

	// A foreground `mawam serve` and a second foreground serve on another port
	// contend for the same profile; only one may claim ownership.
	clearLaunchEnv(t)
	fgHome := t.TempDir()
	t.Setenv("MAWAM_HOME", fgHome)
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "LifecycleTestPass!2026")
	fgPort := freePort(t)
	fgFlags := launch.ServeFlags{Port: fgPort, Issuer: "http://localhost:" + fgPort}
	if _, err := launch.ApplyConfigDefaults(fgFlags); err != nil {
		t.Fatal(err)
	}
	fgPaths := config.ResolveXDGPaths()
	fgCtx, stopFG := context.WithCancel(context.Background())
	defer stopFG()
	firstCmd := exec.CommandContext(fgCtx, bin, "serve", "--port", fgPort, "--issuer", fgFlags.Issuer)
	firstOut := &strings.Builder{}
	firstCmd.Stdout = firstOut
	firstCmd.Stderr = firstOut
	firstCmd.Env = os.Environ()
	if err := firstCmd.Start(); err != nil {
		t.Fatal(err)
	}
	firstDone := make(chan error, 1)
	go func() { firstDone <- firstCmd.Wait() }()
	deadline := time.Now().Add(15 * time.Second)
	for {
		if _, err := os.Stat(fgPaths.InstanceFile); err == nil {
			if _, err := launch.VerifyExisting(fgPaths, launch.ProfileID(fgPaths, mustLoadConfig(t)), false); err == nil {
				break
			}
		}
		if time.Now().After(deadline) {
			_ = firstCmd.Process.Kill()
			t.Fatalf("foreground serve did not become verified: %s", firstOut.String())
		}
		time.Sleep(100 * time.Millisecond)
	}
	secondPort := freePort(t)
	secondCtx, cancelSecond := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancelSecond()
	secondCmd := exec.CommandContext(secondCtx, bin, "serve", "--port", secondPort, "--issuer", "http://localhost:"+secondPort)
	secondCmd.Env = os.Environ()
	secondOut, secondErr := secondCmd.CombinedOutput()
	if secondErr == nil || !strings.Contains(string(secondOut), "already running") {
		_ = firstCmd.Process.Kill()
		t.Fatalf("duplicate foreground serve = %v, output=%s", secondErr, string(secondOut))
	}
	select {
	case err := <-firstDone:
		t.Fatalf("first foreground serve exited during duplicate attempt: %v\n%s", err, firstOut.String())
	default:
	}
	if res, err := launch.Stop(fgPaths); err != nil || !res.Stopped || res.Forced {
		_ = firstCmd.Process.Kill()
		t.Fatalf("stop foreground serve = %+v, %v", res, err)
	}
	select {
	case err := <-firstDone:
		if err != nil {
			t.Fatalf("foreground serve graceful shutdown error: %v\n%s", err, firstOut.String())
		}
	case <-time.After(10 * time.Second):
		_ = firstCmd.Process.Kill()
		t.Fatal("foreground serve did not exit after authenticated shutdown")
	}
}

func mustLoadConfig(t *testing.T) *config.Config {
	t.Helper()
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}
