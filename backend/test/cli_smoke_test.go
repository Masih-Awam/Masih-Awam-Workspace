package workspace_e2e_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/config"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
)

func seedAdminForCLI(t *testing.T, dbPath string) {
	t.Helper()
	db, err := store.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	}()
	if err := store.Migrate(db); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.SeedAdmin(context.Background(), store.NewRepo(db), config.DefaultAdminEmail, "InitialPassw0rd!"); err != nil {
		t.Fatal(err)
	}
}

func buildMawamBinary(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "mawam-e2e")
	cmd := exec.Command("go", "build", "-o", bin, "../cmd/mawam")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build ../cmd/mawam: %v\n%s", err, out)
	}
	return bin
}

func TestMawamBinaryCLICommandsEndToEnd(t *testing.T) {
	bin := buildMawamBinary(t)
	home := t.TempDir()
	env := append(os.Environ(), "MAWAM_HOME="+home)

	// version
	out, err := exec.Command(bin, "version").CombinedOutput()
	if err != nil || !strings.HasPrefix(string(out), "mawam ") {
		t.Fatalf("version failed: err=%v out=%q", err, out)
	}

	// help & no-args
	out, err = exec.Command(bin, "--help").CombinedOutput()
	if err != nil || !strings.Contains(string(out), "Masih Awam Workspace CLI") {
		t.Fatalf("help failed: err=%v out=%q", err, out)
	}
	out, err = exec.Command(bin).CombinedOutput()
	if err != nil || !strings.Contains(string(out), "Usage:") {
		t.Fatalf("no-args help failed: err=%v out=%q", err, out)
	}

	// unknown command -> exit code 2
	cmd := exec.Command(bin, "does-not-exist")
	out, err = cmd.CombinedOutput()
	if err == nil || cmd.ProcessState.ExitCode() != 2 {
		t.Fatalf("unknown cmd: err=%v exit=%d out=%q", err, cmd.ProcessState.ExitCode(), out)
	}

	// doctor --json
	cmd = exec.Command(bin, "doctor", "--json")
	cmd.Env = env
	out, err = cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("doctor --json failed: %v\n%s", err, out)
	}
	var report struct {
		OS    string          `json:"os"`
		Paths config.XDGPaths `json:"paths"`
	}
	if err := json.Unmarshal(out, &report); err != nil || report.OS == "" || report.Paths.DBPath == "" {
		t.Fatalf("invalid doctor JSON: %v %s", err, out)
	}

	// reset-admin-password rejects retired plaintext --password flag
	cmd = exec.Command(bin, "reset-admin-password", "--password", "NewStrongPassw0rd!")
	cmd.Env = env
	if out, err := cmd.CombinedOutput(); err == nil || !strings.Contains(string(out), "retired") {
		t.Fatalf("expected retired --password error, got err=%v out=%q", err, out)
	}

	// reset-admin-password fails cleanly when no admin user exists yet
	cmd = exec.Command(bin, "reset-admin-password", "--password-stdin")
	cmd.Env = env
	cmd.Stdin = strings.NewReader("NewStrongPassw0rd!\n")
	if out, err := cmd.CombinedOutput(); err == nil || !strings.Contains(string(out), "not found") {
		t.Fatalf("expected not found before admin seed, got err=%v out=%q", err, out)
	}

	// Seed admin via mawam DB store and reset password
	seedAdminForCLI(t, report.Paths.DBPath)
	cmd = exec.Command(bin, "reset-admin-password", "--password-stdin")
	cmd.Env = env
	cmd.Stdin = strings.NewReader("NewStrongPassw0rd!\n")
	out, err = cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "Administrator password updated") {
		t.Fatalf("reset-admin-password failed: %v\n%s", err, out)
	}

	// healthcheck against ephemeral server
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("ok"))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	cmd = exec.Command(bin, "healthcheck", "--port", u.Port())
	cmd.Env = append(env, "BIND_HOST=127.0.0.1")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("healthcheck healthy failed: %v\n%s", err, out)
	}
	srv.Close()
	cmd = exec.Command(bin, "healthcheck", "--port", u.Port())
	cmd.Env = append(env, "BIND_HOST=127.0.0.1")
	if err := cmd.Run(); err == nil {
		t.Fatal("healthcheck on closed server unexpectedly succeeded")
	}
}
