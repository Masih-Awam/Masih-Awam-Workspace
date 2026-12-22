package main

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestEnvAndTokenHelpers(t *testing.T) {
	t.Setenv("SANDBOX_TEST_VAR", "")
	if got := env("SANDBOX_TEST_VAR", "fallback"); got != "fallback" {
		t.Fatalf("got %q, want fallback", got)
	}
	t.Setenv("SANDBOX_TEST_VAR", "custom")
	if got := env("SANDBOX_TEST_VAR", "fallback"); got != "custom" {
		t.Fatalf("got %q, want custom", got)
	}

	if _, err := checkToken("short"); err == nil {
		t.Fatal("short token must fail")
	}
	validTok := strings.Repeat("a", 32)
	if got, err := checkToken(validTok); err != nil || got != validTok {
		t.Fatalf("valid token failed: got=%q err=%v", got, err)
	}

	// Direct env branch
	t.Setenv("TEST_SANDBOX_TOK", validTok)
	if got, err := loadOrGenerateToken("TEST_SANDBOX_TOK", "TEST_SANDBOX_FILE", false); err != nil || got != validTok {
		t.Fatalf("direct env token: got=%q err=%v", got, err)
	}
	t.Setenv("TEST_SANDBOX_TOK", "")

	// File missing with allowGenerate=false
	missing := filepath.Join(t.TempDir(), "missing-tok")
	t.Setenv("TEST_SANDBOX_FILE", missing)
	if _, err := loadOrGenerateToken("TEST_SANDBOX_TOK", "TEST_SANDBOX_FILE", false); err == nil {
		t.Fatal("missing file without generate must fail")
	}

	// File missing with allowGenerate=true creates mode-0600 file and re-reads identically
	genPath := filepath.Join(t.TempDir(), "nested", "sandbox-token")
	t.Setenv("TEST_SANDBOX_FILE", genPath)
	gen1, err := loadOrGenerateToken("TEST_SANDBOX_TOK", "TEST_SANDBOX_FILE", true)
	if err != nil || len(gen1) != 64 {
		t.Fatalf("generate token: got=%q err=%v", gen1, err)
	}
	gen2, err := loadOrGenerateToken("TEST_SANDBOX_TOK", "TEST_SANDBOX_FILE", true)
	if err != nil || gen2 != gen1 {
		t.Fatalf("reread token mismatch: %q vs %q (%v)", gen2, gen1, err)
	}

	// Default path via MAWAM_HOME when fileEnv is empty
	home := t.TempDir()
	t.Setenv("MAWAM_HOME", home)
	t.Setenv("TEST_SANDBOX_FILE", "")
	if gen3, err := loadOrGenerateToken("TEST_SANDBOX_TOK", "TEST_SANDBOX_FILE", true); err != nil || len(gen3) != 64 {
		t.Fatalf("default token path failed: len=%d err=%v", len(gen3), err)
	}
}

func TestHealthcheck(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" {
			w.WriteHeader(http.StatusOK)
			return
		}
		w.WriteHeader(http.StatusInternalServerError)
	}))
	u, _ := url.Parse(srv.URL)
	t.Setenv("SANDBOX_ADDR", "127.0.0.1:"+u.Port())
	if code := healthcheck(); code != 0 {
		t.Fatalf("healthy healthcheck = %d, want 0", code)
	}
	srv.Close()
	if code := healthcheck(); code != 1 {
		t.Fatalf("closed server healthcheck = %d, want 1", code)
	}

	badSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer badSrv.Close()
	u2, _ := url.Parse(badSrv.URL)
	t.Setenv("SANDBOX_ADDR", "127.0.0.1:"+u2.Port())
	if code := healthcheck(); code != 1 {
		t.Fatalf("503 healthcheck = %d, want 1", code)
	}
}

func TestRunStartsAndShutsDownOnCancel(t *testing.T) {
	tmp := t.TempDir()
	bundleDir := filepath.Join(tmp, "connectors")
	if err := os.MkdirAll(bundleDir, 0o755); err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()

	t.Setenv("MAWAM_HOME", tmp)
	t.Setenv("SANDBOX_STATE_DIR", filepath.Join(tmp, "state"))
	t.Setenv("SANDBOX_TOOLCHAINS_DIR", filepath.Join(tmp, "toolchains"))
	t.Setenv("SANDBOX_BUNDLE_DIR", bundleDir)
	t.Setenv("SANDBOX_TOKEN", strings.Repeat("x", 40))
	t.Setenv("SANDBOX_ADDR", addr)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	errc := make(chan error, 1)
	go func() { errc <- run(ctx) }()

	deadline := time.Now().Add(5 * time.Second)
	ok := false
	for time.Now().Before(deadline) {
		resp, err := http.Get("http://" + addr + "/healthz")
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				ok = true
				break
			}
		}
		time.Sleep(30 * time.Millisecond)
	}
	cancel()
	if !ok {
		t.Fatal("sandbox server did not become healthy")
	}
	if err := <-errc; err != nil {
		t.Fatalf("run returned error: %v", err)
	}
}

func TestMainAndRunErrors(t *testing.T) {
	origExit, origArgs := exitFunc, os.Args
	defer func() { exitFunc, os.Args = origExit, origArgs }()

	// -healthcheck flag path in main()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	t.Setenv("SANDBOX_ADDR", "127.0.0.1:"+u.Port())

	got := -1
	exitFunc = func(code int) { got = code }
	os.Args = []string{"sandbox", "-healthcheck"}
	main()
	if got != 0 {
		t.Fatalf("expected healthcheck exit 0, got %d", got)
	}

	// main() fatal path when run() fails (short token)
	tmp := t.TempDir()
	t.Setenv("MAWAM_HOME", tmp)
	t.Setenv("SANDBOX_STATE_DIR", filepath.Join(tmp, "state"))
	t.Setenv("SANDBOX_TOOLCHAINS_DIR", filepath.Join(tmp, "toolchains"))
	t.Setenv("SANDBOX_TOKEN", "short")
	got = -1
	os.Args = []string{"sandbox"}
	main()
	if got != 1 {
		t.Fatalf("expected fatal exit 1, got %d", got)
	}

	// run() error branches: bad toolchains dir, bad bundle dir, bad listen addr
	t.Setenv("SANDBOX_TOKEN", strings.Repeat("x", 40))
	blocker := filepath.Join(tmp, "blocker")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SANDBOX_TOOLCHAINS_DIR", blocker)
	if err := run(context.Background()); err == nil {
		t.Fatal("expected NewToolchainStore error")
	}
	t.Setenv("SANDBOX_TOOLCHAINS_DIR", filepath.Join(tmp, "toolchains2"))
	t.Setenv("SANDBOX_STATE_DIR", blocker)
	if err := run(context.Background()); err == nil {
		t.Fatal("expected NewStore error when SANDBOX_STATE_DIR is a file")
	}
	t.Setenv("SANDBOX_STATE_DIR", filepath.Join(tmp, "state2"))
	t.Setenv("SANDBOX_BUNDLE_DIR", filepath.Join(tmp, "missing-bundle"))
	t.Setenv("SANDBOX_ADDR", "127.0.0.1:999999")
	if err := run(context.Background()); err == nil {
		t.Fatal("expected net.Listen error")
	}

	// loadOrGenerateToken mkdir error (parent is file) and write error (read-only dir)
	t.Setenv("TEST_SANDBOX_TOK", "")
	t.Setenv("TEST_SANDBOX_FILE", filepath.Join(blocker, "token"))
	if _, err := loadOrGenerateToken("TEST_SANDBOX_TOK", "TEST_SANDBOX_FILE", true); err == nil {
		t.Fatal("expected mkdir error in loadOrGenerateToken")
	}
	roDir := filepath.Join(tmp, "ro")
	if err := os.MkdirAll(roDir, 0o555); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chmod(roDir, 0o755) }()
	t.Setenv("TEST_SANDBOX_FILE", filepath.Join(roDir, "token"))
	if _, err := loadOrGenerateToken("TEST_SANDBOX_TOK", "TEST_SANDBOX_FILE", true); err == nil {
		t.Fatal("expected write error in loadOrGenerateToken")
	}
}
