package appserver

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/config"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
)

func TestHealthcheckAndURL(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" {
			w.WriteHeader(http.StatusOK)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	_, port, err := net.SplitHostPort(srv.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}

	t.Setenv("PORT", port)
	t.Setenv("BIND_HOST", "0.0.0.0")
	if got := HealthcheckURL("", ""); got != "http://127.0.0.1:"+port+"/healthz" {
		t.Fatalf("HealthcheckURL(0.0.0.0) = %q", got)
	}
	if code := Healthcheck("", ""); code != 0 {
		t.Fatalf("Healthcheck(0.0.0.0) = %d, want 0", code)
	}

	t.Setenv("BIND_HOST", "::")
	if got := HealthcheckURL("", ""); got != "http://[::1]:"+port+"/healthz" {
		t.Fatalf("HealthcheckURL(::) = %q", got)
	}

	t.Setenv("BIND_HOST", "192.168.10.20")
	if got := HealthcheckURL("9999", ""); got != "http://192.168.10.20:9999/healthz" {
		t.Fatalf("HealthcheckURL(custom IP) = %q", got)
	}

	srv.Close()
	t.Setenv("BIND_HOST", "127.0.0.1")
	if code := Healthcheck(port, ""); code != 1 {
		t.Fatalf("Healthcheck closed server = %d, want 1", code)
	}
}

func TestResetAdminPasswordSecurityAndSources(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "reset.db")
	bootFile := filepath.Join(dir, ".bootstrap")

	db, err := store.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Migrate(db); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.SeedAdmin(context.Background(), store.NewRepo(db), config.DefaultAdminEmail, "InitialPass!2026"); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(db); err != nil {
		t.Fatal(err)
	}

	cfg := &config.Config{
		DBDriver:           "sqlite",
		DBDSN:              dbPath,
		AdminEmail:         config.DefaultAdminEmail,
		AdminBootstrapFile: bootFile,
	}

	t.Setenv("ADMIN_PASSWORD", "")
	t.Setenv("ADMIN_PASSWORD_FILE", "")

	// 1. Legacy --password flag rejected immediately with process-listing message
	if _, err := ResetAdminPassword(context.Background(), ResetOptions{
		Config:            cfg,
		LegacyPasswordSet: true,
	}); err == nil || !strings.Contains(err.Error(), "process listings") {
		t.Fatalf("expected process-listing rejection for --password, got: %v", err)
	}

	// 2. Conflicting sources rejected BEFORE opening DB (use invalid DB driver to prove DB is not opened)
	badDBCfg := &config.Config{DBDriver: "invalid-driver-should-not-open", DBDSN: dbPath, AdminEmail: config.DefaultAdminEmail}
	t.Setenv("ADMIN_PASSWORD", "env-pass")
	if _, err := ResetAdminPassword(context.Background(), ResetOptions{
		Config:        badDBCfg,
		PasswordStdin: true,
		Stdin:         strings.NewReader("stdin-pass\n"),
	}); err == nil || !strings.Contains(err.Error(), "conflicting password sources") {
		t.Fatalf("expected conflict error before DB open, got: %v", err)
	}
	t.Setenv("ADMIN_PASSWORD", "")

	// 3. --password-file rejects directory (non-regular file)
	if _, err := ResetAdminPassword(context.Background(), ResetOptions{
		Config:       cfg,
		PasswordFile: dir,
	}); err == nil || !strings.Contains(err.Error(), "regular file") {
		t.Fatalf("expected regular file error, got: %v", err)
	}

	// 4. --password-file rejects group/world-readable permissions on Unix
	if runtime.GOOS != "windows" {
		badPermFile := filepath.Join(dir, "loose.pw")
		if err := os.WriteFile(badPermFile, []byte("StrongPass!2026\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(badPermFile, 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := ResetAdminPassword(context.Background(), ResetOptions{
			Config:       cfg,
			PasswordFile: badPermFile,
		}); err == nil || !strings.Contains(err.Error(), "overly permissive") {
			t.Fatalf("expected permission error for 0644 file, got: %v", err)
		}
	}

	// 5. --password-file with 0600 succeeds and trims CRLF
	goodFile := filepath.Join(dir, "secret.pw")
	if err := os.WriteFile(goodFile, []byte("FileStrongPass!2026\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bootFile, []byte("old-bootstrap"), 0o600); err != nil {
		t.Fatal(err)
	}
	email, err := ResetAdminPassword(context.Background(), ResetOptions{
		Config:       cfg,
		PasswordFile: goodFile,
	})
	if err != nil || email != config.DefaultAdminEmail {
		t.Fatalf("ResetAdminPassword --password-file failed: email=%q err=%v", email, err)
	}
	if _, err := os.Stat(bootFile); !os.IsNotExist(err) {
		t.Fatalf("expected bootstrap file removed, stat err=%v", err)
	}

	// 6. --password-stdin succeeds
	if _, err := ResetAdminPassword(context.Background(), ResetOptions{
		Config:        cfg,
		PasswordStdin: true,
		Stdin:         strings.NewReader("StdinStrongPass!2026\n"),
	}); err != nil {
		t.Fatalf("ResetAdminPassword --password-stdin failed: %v", err)
	}

	// 7. Interactive TTY prompt succeeds and rejects mismatch
	calls := 0
	if _, err := ResetAdminPassword(context.Background(), ResetOptions{
		Config: cfg,
		IsTTY:  func() bool { return true },
		ReadPassword: func(string) (string, error) {
			calls++
			if calls == 1 {
				return "OnePass!2026", nil
			}
			return "DifferentPass!2026", nil
		},
	}); err == nil || !strings.Contains(err.Error(), "do not match") {
		t.Fatalf("expected password mismatch error, got: %v", err)
	}

	if _, err := ResetAdminPassword(context.Background(), ResetOptions{
		Config: cfg,
		IsTTY:  func() bool { return true },
		ReadPassword: func(string) (string, error) {
			return "PromptStrongPass!2026", nil
		},
	}); err != nil {
		t.Fatalf("ResetAdminPassword TTY prompt failed: %v", err)
	}

	// 8. Non-TTY with no source fails cleanly
	if _, err := ResetAdminPassword(context.Background(), ResetOptions{
		Config: cfg,
		IsTTY:  func() bool { return false },
	}); err == nil {
		t.Fatal("expected error when non-TTY and no password source")
	}
}

func TestResetAdminPasswordTTYAndEchoSuppression(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "tty-reset.db")

	db, err := store.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Migrate(db); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.SeedAdmin(context.Background(), store.NewRepo(db), config.DefaultAdminEmail, "InitialPass!2026"); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(db); err != nil {
		t.Fatal(err)
	}

	cfg := &config.Config{
		DBDriver:   "sqlite",
		DBDSN:      dbPath,
		AdminEmail: config.DefaultAdminEmail,
	}
	badDBCfg := &config.Config{
		DBDriver:   "invalid-driver-should-not-open",
		DBDSN:      dbPath,
		AdminEmail: config.DefaultAdminEmail,
	}

	t.Setenv("ADMIN_PASSWORD", "")
	t.Setenv("ADMIN_PASSWORD_FILE", "")

	// 1. Supported hidden terminal input via ReadPasswordFD
	rPipe, wPipe, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = rPipe.Close()
		_ = wPipe.Close()
	}()

	if isTerminalFile(nil) {
		t.Fatal("isTerminalFile(nil) = true, want false")
	}
	if isTerminalFile(rPipe) {
		t.Fatal("isTerminalFile(pipe) = true, want false")
	}

	var stderr bytes.Buffer
	var gotFDs []int
	email, err := ResetAdminPassword(context.Background(), ResetOptions{
		Config: cfg,
		Stdin:  rPipe,
		Stderr: &stderr,
		IsTTY:  func() bool { return true },
		ReadPasswordFD: func(fd int) ([]byte, error) {
			gotFDs = append(gotFDs, fd)
			return []byte("HiddenTTYPass!2026\r\n"), nil
		},
	})
	if err != nil || email != config.DefaultAdminEmail {
		t.Fatalf("hidden TTY reset failed: email=%q err=%v", email, err)
	}
	if len(gotFDs) != 2 || gotFDs[0] != int(rPipe.Fd()) || gotFDs[1] != int(rPipe.Fd()) {
		t.Fatalf("ReadPasswordFD received fds %v, want [%d %d]", gotFDs, int(rPipe.Fd()), int(rPipe.Fd()))
	}
	if !strings.Contains(stderr.String(), "New administrator password: \n") || !strings.Contains(stderr.String(), "Confirm new administrator password: \n") {
		t.Fatalf("expected prompts with newline termination on stderr, got %q", stderr.String())
	}

	// 2. Failure to disable echo (ReadPasswordFD error) aborts BEFORE touching DB and never falls back to plaintext
	stderr.Reset()
	if _, err := wPipe.WriteString("PlaintextMustNotBeRead!2026\n"); err != nil {
		t.Fatal(err)
	}
	_ = wPipe.Close()

	_, err = ResetAdminPassword(context.Background(), ResetOptions{
		Config: badDBCfg,
		Stdin:  rPipe,
		Stderr: &stderr,
		IsTTY:  func() bool { return true },
		ReadPasswordFD: func(int) ([]byte, error) {
			return nil, errors.New("echo suppression failed")
		},
	})
	if err == nil {
		t.Fatal("expected error when echo suppression fails")
	}
	for _, want := range []string{"echo suppression failed", "--password-file", "--password-stdin", "ADMIN_PASSWORD_FILE"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error %q missing %q", err.Error(), want)
		}
	}
	// Terminal state restoration contract: prompt line is still terminated with newline even on failure
	if stderr.String() != "New administrator password: \n" {
		t.Fatalf("expected newline termination after failed ReadPasswordFD, got %q", stderr.String())
	}
	// Verify plaintext in pipe was NOT consumed as a fallback
	remaining, readErr := io.ReadAll(rPipe)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if string(remaining) != "PlaintextMustNotBeRead!2026\n" {
		t.Fatalf("expected pipe plaintext untouched, got %q", string(remaining))
	}

	// 3. Default term.IsTerminal / term.ReadPassword path on non-terminal fd aborts before DB touch without plaintext fallback
	rPipe2, wPipe2, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = rPipe2.Close()
		_ = wPipe2.Close()
	}()
	if _, err := wPipe2.WriteString("PlaintextFallbackBlocked!2026\n"); err != nil {
		t.Fatal(err)
	}
	_ = wPipe2.Close()

	stderr.Reset()
	_, err = ResetAdminPassword(context.Background(), ResetOptions{
		Config: badDBCfg,
		Stdin:  rPipe2,
		Stderr: &stderr,
		IsTTY:  func() bool { return true },
	})
	if err == nil {
		t.Fatal("expected error when default term.ReadPassword runs on non-terminal fd")
	}
	for _, want := range []string{"--password-file", "--password-stdin", "ADMIN_PASSWORD_FILE"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("default terminal check error %q missing %q", err.Error(), want)
		}
	}
	remaining2, readErr := io.ReadAll(rPipe2)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if string(remaining2) != "PlaintextFallbackBlocked!2026\n" {
		t.Fatalf("expected pipe2 plaintext untouched, got %q", string(remaining2))
	}
}

func TestRunLifecycleAndGracefulShutdown(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "app.db")
	projDir := filepath.Join(dir, "projects")
	webDir := filepath.Join(dir, "web")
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
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	_ = ln.Close()

	cfg := &config.Config{
		BindHost:           "127.0.0.1",
		Port:               port,
		Issuer:             "http://127.0.0.1:" + port,
		DBDriver:           "sqlite",
		DBDSN:              dbPath,
		ProjectsDir:        projDir,
		WebDir:             webDir,
		AdminEmail:         config.DefaultAdminEmail,
		AdminBootstrapFile: filepath.Join(dir, ".bootstrap"),
	}

	SetupLogger()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	started := make(chan string, 1)
	errc := make(chan error, 1)
	go func() {
		errc <- Run(ctx, ServeOptions{
			Config:        cfg,
			WebDir:        webDir,
			PurgeInterval: 50 * time.Millisecond,
			OnStart: func(addr string) {
				started <- addr
			},
		})
	}()

	select {
	case err := <-errc:
		t.Fatalf("Run exited early: %v", err)
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for server start")
	}

	if code := Healthcheck(port, "127.0.0.1"); code != 0 {
		t.Fatalf("Healthcheck while running = %d, want 0", code)
	}

	cancel()
	if err := <-errc; err != nil {
		t.Fatalf("Run shutdown returned error: %v", err)
	}
}
