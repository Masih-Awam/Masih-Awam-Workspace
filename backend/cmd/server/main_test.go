package main

import (
	"context"
	"flag"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/config"
)

func serveOn(t *testing.T, status int) string {
	t.Helper()
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/healthz" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.WriteHeader(status)
	}))
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv.Listener = ln
	srv.Start()
	t.Cleanup(srv.Close)
	return ln.Addr().String()[strings.LastIndex(ln.Addr().String(), ":")+1:]
}

func TestHealthcheckExitCodes(t *testing.T) {
	t.Setenv("PORT", serveOn(t, http.StatusOK))
	if code := healthcheck(); code != 0 {
		t.Fatalf("healthy server: exit %d, want 0", code)
	}
	t.Setenv("BIND_HOST", "localhost")
	if code := healthcheck(); code != 0 {
		t.Fatalf("localhost healthy server: exit %d, want 0", code)
	}
	t.Setenv("BIND_HOST", "")
	t.Setenv("PORT", serveOn(t, http.StatusServiceUnavailable))
	if code := healthcheck(); code != 1 {
		t.Fatalf("unhealthy server: exit %d, want 1", code)
	}
	t.Setenv("PORT", "1")
	if code := healthcheck(); code != 1 {
		t.Fatalf("nothing listening: exit %d, want 1", code)
	}
}

func TestRunWithContextServerAndResetAdmin(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "srv.db")
	projDir := filepath.Join(dir, "projects")
	bootFile := filepath.Join(dir, ".bootstrap")
	webDir := filepath.Join(dir, "dist")
	if err := os.MkdirAll(webDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(webDir, "index.html"), []byte("<html>ok</html>"), 0o644); err != nil {
		t.Fatal(err)
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().String()[strings.LastIndex(ln.Addr().String(), ":")+1:]
	_ = ln.Close()

	t.Setenv("BIND_HOST", "127.0.0.1")
	t.Setenv("PORT", port)
	t.Setenv("ISSUER", "http://127.0.0.1:"+port)
	t.Setenv("DB_DRIVER", "sqlite")
	t.Setenv("DB_DSN", dbPath)
	t.Setenv("PROJECTS_DIR", projDir)
	t.Setenv("ADMIN_BOOTSTRAP_FILE", bootFile)
	t.Setenv("ADMIN_PASSWORD", "")
	t.Setenv("WEB_DIR", webDir)
	t.Setenv("OIDC_CLIENTS", `[{"id":"extra-c","name":"Extra","redirect_uris":["https://app.example/cb"]}]`)

	// Reset admin password without password set fails cleanly
	if err := runWithContext(context.Background(), true); err == nil {
		t.Fatal("resetAdmin without password must fail")
	}

	// Start server, wait for /healthz, then cancel context
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	errc := make(chan error, 1)
	go func() { errc <- runWithContext(ctx, false) }()

	deadline := time.Now().Add(5 * time.Second)
	ok := false
	for time.Now().Before(deadline) {
		select {
		case err := <-errc:
			t.Fatalf("runWithContext exited early: %v", err)
		default:
		}
		resp, err := http.Get("http://127.0.0.1:" + port + "/healthz")
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				ok = true
				break
			}
		}
		time.Sleep(30 * time.Millisecond)
	}
	if !ok {
		t.Fatal("server did not start cleanly")
	}
	if _, err := os.Stat(bootFile); !os.IsNotExist(err) {
		t.Fatalf("expected no bootstrap password file on unconfigured start, got err=%v", err)
	}
	setupReq, err := http.NewRequest(http.MethodPost, "http://127.0.0.1:"+port+"/api/v1/auth/setup",
		strings.NewReader(`{"email":"`+config.DefaultAdminEmail+`","password":"InitialStrongPassword!2026","confirmPassword":"InitialStrongPassword!2026"}`))
	if err != nil {
		t.Fatal(err)
	}
	setupReq.Header.Set("Content-Type", "application/json")
	setupReq.Header.Set("Origin", "http://127.0.0.1:"+port)
	setupResp, err := http.DefaultClient.Do(setupReq)
	if err != nil {
		t.Fatal(err)
	}
	_ = setupResp.Body.Close()
	if setupResp.StatusCode != http.StatusNoContent {
		t.Fatalf("interactive setup status = %d, want 204", setupResp.StatusCode)
	}
	cancel()
	if err := <-errc; err != nil {
		t.Fatalf("runWithContext server returned error: %v", err)
	}

	// Reset admin password now succeeds and deletes bootstrap file
	t.Setenv("ADMIN_PASSWORD_FILE", "")
	t.Setenv("ADMIN_PASSWORD", "NewStrongPassword!2026")
	if err := runWithContext(context.Background(), true); err != nil {
		t.Fatalf("resetAdmin failed: %v", err)
	}
	if _, err := os.Stat(bootFile); !os.IsNotExist(err) {
		t.Fatalf("expected bootstrap file removed after reset-admin-password")
	}

	// Conflicting ADMIN_PASSWORD + ADMIN_PASSWORD_FILE fails before DB open
	pwFile := filepath.Join(dir, "admin.pw")
	if err := os.WriteFile(pwFile, []byte("FileStrongPassword!2026\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ADMIN_PASSWORD_FILE", pwFile)
	if err := runWithContext(context.Background(), true); err == nil || !strings.Contains(err.Error(), "conflicting password sources") {
		t.Fatalf("expected conflict error when both ADMIN_PASSWORD and ADMIN_PASSWORD_FILE are set, got: %v", err)
	}
	t.Setenv("ADMIN_PASSWORD_FILE", "")
}

func TestMainAndErrorBranches(t *testing.T) {
	origExit, origArgs, origFlags := exitFunc, os.Args, flag.CommandLine
	defer func() { exitFunc, os.Args, flag.CommandLine = origExit, origArgs, origFlags }()

	// -healthcheck path in main()
	port := serveOn(t, http.StatusOK)
	t.Setenv("PORT", port)
	t.Setenv("BIND_HOST", "localhost")
	got := -1
	exitFunc = func(code int) { got = code }
	os.Args = []string{"server", "-healthcheck"}
	main()
	if got != 0 {
		t.Fatalf("expected healthcheck exit 0, got %d", got)
	}

	// main() fatal path when config.Load() fails (invalid BIND_HOST)
	t.Setenv("BIND_HOST", "not an ip or localhost")
	flag.CommandLine = flag.NewFlagSet("server", flag.ContinueOnError)
	os.Args = []string{"server"}
	got = -1
	main()
	if got != 1 {
		t.Fatalf("expected fatal exit 1, got %d", got)
	}

	// store.Open error in runWithContext
	t.Setenv("BIND_HOST", "127.0.0.1")
	t.Setenv("DB_DRIVER", "unsupported")
	if err := runWithContext(context.Background(), false); err == nil {
		t.Fatal("expected store.Open error for unsupported DB_DRIVER")
	}
}
