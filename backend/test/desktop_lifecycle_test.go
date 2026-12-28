package workspace_e2e

import (
	"context"
	"errors"
	"net"
	"net/http"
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
	if stopped, err := launch.StopOwned(paths, "desktop:owner-b", inst.InstanceID); err != nil || stopped {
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
	stopped, err := launch.StopOwned(paths, "desktop:owner-a", inst.InstanceID)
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
	stale := launch.Instance{InstanceID: "stale-instance", Token: strings.Repeat("a", 64), PID: 99999999, Owner: "cli", ProfileID: launch.ProfileID(paths, &config.Config{DBDriver: "sqlite", DBDSN: paths.DBPath}), Version: "dev", Revision: "unknown", Issuer: flags.Issuer, BindHost: "127.0.0.1", Port: port}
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
	defer foreignLn.Close()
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
