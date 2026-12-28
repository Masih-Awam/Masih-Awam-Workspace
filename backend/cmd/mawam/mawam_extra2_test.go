package main

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/appserver"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/config"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
)

func TestResolveWebSourceAndBuildSandboxBranches(t *testing.T) {
	if dir, fs := resolveWebSource("/tmp/custom-web"); dir != "/tmp/custom-web" || fs != nil {
		t.Fatalf("explicit web dir: got %q %v", dir, fs)
	}
	dir, _ := resolveWebSource("")
	_ = dir

	tmp := t.TempDir()
	paths := config.ResolveXDGPaths()

	// Remote SANDBOX_URL branch
	sb, err := buildSandbox(context.Background(), &config.Config{SandboxURL: "http://127.0.0.1:9999", SandboxToken: "tok"}, paths)
	if err != nil || sb == nil {
		t.Fatalf("remote sandbox: %v", err)
	}

	// SANDBOX_BUNDLE_DIR valid & blocker errors
	bundleDir := filepath.Join(tmp, "bundle")
	_ = os.MkdirAll(bundleDir, 0o755)
	blocker := filepath.Join(tmp, "blocker")
	_ = os.WriteFile(blocker, []byte("x"), 0o600)

	t.Setenv("SANDBOX_BUNDLE_DIR", bundleDir)
	t.Setenv("SANDBOX_STATE_DIR", blocker)
	if _, err := buildSandbox(context.Background(), &config.Config{}, paths); err == nil {
		t.Fatal("expected NewStore error when SANDBOX_STATE_DIR is a file")
	}

	t.Setenv("SANDBOX_STATE_DIR", filepath.Join(tmp, "state"))
	t.Setenv("SANDBOX_TOOLCHAINS_DIR", blocker)
	if _, err := buildSandbox(context.Background(), &config.Config{}, paths); err == nil {
		t.Fatal("expected NewToolchainStore error when SANDBOX_TOOLCHAINS_DIR is a file")
	}

	t.Setenv("SANDBOX_TOOLCHAINS_DIR", filepath.Join(tmp, "tc"))
	if sb2, err := buildSandbox(context.Background(), &config.Config{}, paths); err != nil || sb2 == nil {
		t.Fatalf("local bundle sandbox: %v", err)
	}
}

func TestBootstrapAdminPendingSetupAndExplicitSeed(t *testing.T) {
	tmp := t.TempDir()
	db, err := store.Open("sqlite", filepath.Join(tmp, "ws.db"))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Migrate(db); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if sdb, e := db.DB(); e == nil {
			_ = sdb.Close()
		}
	}()
	repo := store.NewRepo(db)

	bootFile := filepath.Join(tmp, "boot.txt")
	cfg := &config.Config{
		AdminEmail:         "admin@example.com",
		AdminBootstrapFile: bootFile,
	}
	if err := appserver.BootstrapAdmin(context.Background(), repo, cfg); err != nil {
		t.Fatalf("BootstrapAdmin without password: %v", err)
	}
	if _, err := os.Stat(bootFile); !os.IsNotExist(err) {
		t.Fatalf("expected no bootstrap file when AdminPassword is empty, got err=%v", err)
	}
	if n, err := repo.CountUsers(context.Background()); err != nil || n != 0 {
		t.Fatalf("expected 0 users when AdminPassword is empty, got n=%d err=%v", n, err)
	}

	// Explicit password seeds the admin account and second call is a no-op.
	cfg.AdminPassword = "ExplicitAdminPass!2026"
	if err := appserver.BootstrapAdmin(context.Background(), repo, cfg); err != nil {
		t.Fatalf("BootstrapAdmin explicit seed: %v", err)
	}
	if err := appserver.BootstrapAdmin(context.Background(), repo, cfg); err != nil {
		t.Fatalf("BootstrapAdmin idempotent: %v", err)
	}
	if n, err := repo.CountUsers(context.Background()); err != nil || n != 1 {
		t.Fatalf("expected 1 user after explicit seed, got n=%d err=%v", n, err)
	}
}

func TestLifecycleStartRestartLogsAndServeErrors(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("MAWAM_HOME", tmp)
	t.Setenv("XDG_STATE_HOME", filepath.Join(tmp, "state"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(tmp, "data"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(tmp, "config"))
	paths := config.ResolveXDGPaths()

	// A legacy PID-only file is never trusted or signalled, even when its PID is alive.
	_ = os.MkdirAll(filepath.Dir(paths.PIDFile), 0o755)
	_ = os.WriteFile(paths.PIDFile, []byte(strconv.Itoa(os.Getpid())+"\n"), 0o600)
	if err := runStart([]string{"--port", "3999"}); err == nil || !strings.Contains(err.Error(), "no verifiable Workspace runtime metadata") {
		t.Fatalf("runStart legacy unverified pid error = %v", err)
	}
	if err := runStop(nil); err == nil || !strings.Contains(err.Error(), "unverified Workspace pid") {
		t.Fatalf("runStop legacy unverified pid error = %v", err)
	}
	_ = os.Remove(paths.PIDFile)

	// runStart bad flag
	if err := runStart([]string{"--unknown-flag"}); err == nil {
		t.Fatal("expected runStart flag error")
	}

	// runRestart bad flag (runs stop then fails parseServeFlags)
	if err := runRestart([]string{"--unknown-flag"}); err == nil {
		t.Fatal("expected runRestart flag error")
	}

	// runLogs: bad flag, missing file, existing file
	if err := runLogs([]string{"--unknown-flag"}); err == nil {
		t.Fatal("expected runLogs flag error")
	}
	if err := runLogs(nil); err != nil {
		t.Fatalf("runLogs missing file: %v", err)
	}
	_ = os.MkdirAll(filepath.Dir(paths.LogFile), 0o755)
	_ = os.WriteFile(paths.LogFile, []byte("line1\nline2\nline3\n"), 0o600)
	if err := runLogs([]string{"--tail", "2"}); err != nil {
		t.Fatalf("runLogs tail: %v", err)
	}

	// healthcheckCmd healthy and unhealthy
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	_, port, _ := net.SplitHostPort(srv.Listener.Addr().String())
	if code := healthcheckCmd([]string{"--port", port}); code != 0 {
		t.Fatalf("healthcheckCmd healthy = %d, want 0", code)
	}
	srv.Close()
	if code := healthcheckCmd([]string{"--port", port}); code != 1 {
		t.Fatalf("healthcheckCmd closed = %d, want 1", code)
	}
	if code := healthcheckCmd([]string{"--unknown"}); code != 1 {
		t.Fatalf("healthcheckCmd bad flag = %d, want 1", code)
	}
}
