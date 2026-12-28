package main

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/config"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
)

func TestMawamHelpersAndLifecycleCommands(t *testing.T) {
	home := t.TempDir()
	t.Setenv("MAWAM_HOME", home)
	for _, k := range []string{"PORT", "DEFAULT_APP_PORT", "BIND_HOST", "ISSUER", "WEB_DIR", "DB_DRIVER", "DB_DSN", "PROJECTS_DIR", "ADMIN_BOOTSTRAP_FILE", "SANDBOX_URL", "SANDBOX_BUNDLE_DIR", "SANDBOX_STATE_DIR", "SANDBOX_TOOLCHAINS_DIR", "PROJECT_DB_DIR", "WORKLOAD_REQUIRE_OS_SANDBOX"} {
		t.Setenv(k, "")
	}

	printHelp()

	if got := stripOpenFlag([]string{"--port", "8080", "--open", "-open", "--bind", "127.0.0.1"}); strings.Join(got, ",") != "--port,8080,--bind,127.0.0.1" {
		t.Fatalf("stripOpenFlag = %v", got)
	}
	if got := effectivePort(""); got != "8787" {
		t.Fatalf("default effectivePort = %q", got)
	}
	t.Setenv("DEFAULT_APP_PORT", "9091")
	if got := effectivePort(""); got != "9091" {
		t.Fatalf("DEFAULT_APP_PORT effectivePort = %q", got)
	}
	t.Setenv("DEFAULT_APP_PORT", "")
	t.Setenv("ISSUER", "https://studio.example.com/")
	if got := localURL("8787"); got != "https://studio.example.com" {
		t.Fatalf("localURL with ISSUER = %q", got)
	}
	t.Setenv("ISSUER", "")
	if got := envOr("UNSET_ENV_KEY_XYZ", "fallback"); got != "fallback" {
		t.Fatalf("envOr fallback = %q", got)
	}
	t.Setenv("UNSET_ENV_KEY_XYZ", " val ")
	if got := envOr("UNSET_ENV_KEY_XYZ", "fallback"); got != "val" {
		t.Fatalf("envOr trimmed = %q", got)
	}

	// Builtin connectors including unknown
	for _, eng := range builtinConnectorEngines {
		if code := runBuiltinConnector(eng, []string{"--info"}); code != 0 {
			t.Fatalf("runBuiltinConnector(%q, --info) = %d", eng, code)
		}
	}
	if code := runBuiltinConnector("oracle", nil); code != 2 {
		t.Fatalf("unknown builtin connector = %d, want 2", code)
	}

	// Doctor text & json
	if err := runDoctor(nil); err != nil {
		t.Fatalf("runDoctor text: %v", err)
	}
	if err := runDoctor([]string{"--json"}); err != nil {
		t.Fatalf("runDoctor --json: %v", err)
	}
	if err := runDoctor([]string{"--unknown-flag"}); err == nil {
		t.Fatal("expected runDoctor flag error")
	}

	// Stop when not running, status when stopped, logs missing
	if err := runStop(nil); err != nil {
		t.Fatalf("runStop stopped: %v", err)
	}
	if err := runStatus(nil); err != nil {
		t.Fatalf("runStatus stopped: %v", err)
	}
	if err := runLogs(nil); err != nil {
		t.Fatalf("runLogs missing: %v", err)
	}
	if err := runLogs([]string{"--unknown"}); err == nil {
		t.Fatal("expected runLogs flag error")
	}

	// Status when healthy foreground server is listening
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" {
			w.WriteHeader(http.StatusOK)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	u, _ := url.Parse(srv.URL)
	t.Setenv("PORT", u.Port())
	if err := runStatus(nil); err != nil {
		t.Fatalf("runStatus unmanaged healthy: %v", err)
	}
	srv.Close()
	t.Setenv("PORT", "")

	// Logs with existing log file
	paths := config.ResolveXDGPaths()
	if err := os.MkdirAll(filepath.Dir(paths.LogFile), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(paths.LogFile, []byte("a\nb\nc\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := runLogs([]string{"--tail", "2"}); err != nil {
		t.Fatalf("runLogs with file: %v", err)
	}

	// Reset admin password error & success
	t.Setenv("ADMIN_PASSWORD", "")
	t.Setenv("ADMIN_PASSWORD_FILE", "")
	if err := runResetAdminPassword(nil); err == nil {
		t.Fatal("reset-admin-password without password must fail")
	}
	if err := runResetAdminPassword([]string{"--password", "UpdatedStrongPass!2026"}); err == nil || !strings.Contains(err.Error(), "process listings") {
		t.Fatalf("reset-admin-password with retired --password must fail with process-listing error, got: %v", err)
	}
	if _, err := applyCLIConfigDefaults(serveFlags{}); err != nil {
		t.Fatal(err)
	}
	db, err := store.Open("sqlite", paths.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Migrate(db); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.SeedAdmin(context.Background(), store.NewRepo(db), config.DefaultAdminEmail, "InitialStrongPass!2026"); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(db); err != nil {
		t.Fatal(err)
	}
	pwFile := filepath.Join(home, "new-admin.pw")
	if err := os.WriteFile(pwFile, []byte("UpdatedStrongPass!2026\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Conflicting sources rejected before DB open
	t.Setenv("ADMIN_PASSWORD", "env-conflict")
	if err := runResetAdminPassword([]string{"--password-file", pwFile}); err == nil || !strings.Contains(err.Error(), "conflicting password sources") {
		t.Fatalf("expected conflict error, got: %v", err)
	}
	t.Setenv("ADMIN_PASSWORD", "")
	if err := runResetAdminPassword([]string{"--password-file", pwFile}); err != nil {
		t.Fatalf("runResetAdminPassword --password-file failed: %v", err)
	}
}

func TestRunServeWithContextAndBundle(t *testing.T) {
	tmp := t.TempDir()
	home := filepath.Join(tmp, "home")
	bundleDir := filepath.Join(tmp, "bundle")
	sqliteConn := filepath.Join(bundleDir, "sqlite", "connector")
	if err := os.MkdirAll(filepath.Dir(sqliteConn), 0o755); err != nil {
		t.Fatal(err)
	}
	buildCmd := exec.Command("go", "build", "-o", sqliteConn, "../connector-sqlite")
	if out, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("build sqlite connector: %v\n%s", err, out)
	}

	webDir := filepath.Join(tmp, "web")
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

	t.Setenv("MAWAM_HOME", home)
	t.Setenv("SANDBOX_BUNDLE_DIR", bundleDir)
	t.Setenv("ADMIN_PASSWORD", "")
	t.Setenv("DB_DRIVER", "")
	t.Setenv("DB_DSN", "")
	t.Setenv("ISSUER", "")
	t.Setenv("WEB_DIR", "")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	errc := make(chan error, 1)
	go func() {
		errc <- runServeWithContext(ctx, []string{
			"--port", port,
			"--bind", "127.0.0.1",
			"--issuer", "http://127.0.0.1:" + port,
			"--web-dir", webDir,
		})
	}()

	deadline := time.Now().Add(5 * time.Second)
	ok := false
	for time.Now().Before(deadline) {
		select {
		case err := <-errc:
			t.Fatalf("runServeWithContext exited early: %v", err)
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
	cancel()
	if !ok {
		t.Fatal("runServeWithContext did not become healthy")
	}
	if err := <-errc; err != nil {
		t.Fatalf("runServeWithContext error: %v", err)
	}
}

func TestMawamLifecycleBranches(t *testing.T) {
	home := t.TempDir()
	t.Setenv("MAWAM_HOME", home)
	paths := config.ResolveXDGPaths()
	if err := os.MkdirAll(filepath.Dir(paths.PIDFile), 0o700); err != nil {
		t.Fatal(err)
	}

	// effectivePort precedence: flag > PORT > DEFAULT_APP_PORT > 8787
	t.Setenv("PORT", "9001")
	t.Setenv("DEFAULT_APP_PORT", "9002")
	if got := effectivePort("9000"); got != "9000" {
		t.Fatalf("effectivePort flag = %q", got)
	}
	if got := effectivePort(""); got != "9001" {
		t.Fatalf("effectivePort PORT = %q", got)
	}
	t.Setenv("PORT", "")
	if got := effectivePort(""); got != "9002" {
		t.Fatalf("effectivePort DEFAULT_APP_PORT = %q", got)
	}

	// pidAlive & readRunningPID
	if !pidAlive(os.Getpid()) {
		t.Fatal("expected current pid to be alive")
	}
	if pidAlive(99999999) {
		t.Fatal("expected bogus pid not to be alive")
	}
	_ = os.WriteFile(paths.PIDFile, []byte("not-a-pid\n"), 0o600)
	if _, ok := readRunningPID(paths.PIDFile); ok {
		t.Fatal("expected invalid pid file to return false")
	}
	_ = os.WriteFile(paths.PIDFile, []byte(strconv.Itoa(os.Getpid())+"\n"), 0o600)
	if pid, ok := readRunningPID(paths.PIDFile); !ok || pid != os.Getpid() {
		t.Fatalf("expected current pid, got %d %v", pid, ok)
	}

	// waitForHealthy & runStatus (healthy + alive, healthy + unmanaged)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	t.Setenv("PORT", u.Port())
	if !waitForHealthy(u.Port(), 500*time.Millisecond) {
		t.Fatal("expected waitForHealthy true")
	}
	if err := runStatus(nil); err != nil {
		t.Fatalf("runStatus alive+healthy: %v", err)
	}
	// A legacy PID-only file is not trusted as an already-running runtime.
	if err := runStart([]string{"--port", u.Port()}); err == nil || !strings.Contains(err.Error(), "no verifiable Workspace runtime metadata") {
		t.Fatalf("runStart legacy unverified pid error = %v", err)
	}
	_ = os.Remove(paths.PIDFile)
	if err := runStatus(nil); err != nil {
		t.Fatalf("runStatus unmanaged+healthy: %v", err)
	}

	// runStop refuses an unverified legacy PID rather than signalling it.
	cmd := exec.Command("sleep", "30")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(paths.PIDFile, []byte(strconv.Itoa(cmd.Process.Pid)+"\n"), 0o600)
	waited := make(chan struct{})
	go func() { _ = cmd.Wait(); close(waited) }()
	if err := runStop(nil); err == nil || !strings.Contains(err.Error(), "unverified Workspace pid") {
		t.Fatalf("runStop legacy pid error = %v", err)
	}
	select {
	case <-waited:
		t.Fatal("unverified legacy process was signalled")
	default:
	}
	_ = cmd.Process.Kill()
	<-waited
	_ = os.Remove(paths.PIDFile)
}

func TestMawamMainDispatch(t *testing.T) {
	origExit, origArgs := exitFunc, os.Args
	defer func() { exitFunc, os.Args = origExit, origArgs }()
	t.Setenv("MAWAM_HOME", t.TempDir())

	var gotCode int
	exitFunc = func(code int) { gotCode = code }

	for _, args := range [][]string{
		{"mawam"},
		{"mawam", "version"},
		{"mawam", "help"},
		{"mawam", "status"},
		{"mawam", "stop"},
		{"mawam", "logs"},
		{"mawam", "doctor", "--json"},
	} {
		gotCode = 0
		os.Args = args
		main()
		if gotCode != 0 {
			t.Fatalf("args %v exited %d, want 0", args, gotCode)
		}
	}

	// _connector unknown -> exit 2
	gotCode = 0
	os.Args = []string{"mawam", "_connector", "unknown"}
	main()
	if gotCode != 2 {
		t.Fatalf("_connector unknown exited %d, want 2", gotCode)
	}

	// unknown command -> exit 2
	gotCode = 0
	os.Args = []string{"mawam", "bogus-cmd"}
	main()
	if gotCode != 2 {
		t.Fatalf("bogus-cmd exited %d, want 2", gotCode)
	}

	// -healthcheck and healthcheck against closed port -> exit 1
	t.Setenv("PORT", "1")
	for _, flag := range []string{"-healthcheck", "healthcheck"} {
		gotCode = 0
		os.Args = []string{"mawam", flag}
		main()
		if gotCode != 1 {
			t.Fatalf("%s exited %d, want 1", flag, gotCode)
		}
	}

	// reset-admin-password without password -> err != nil -> exit 1
	t.Setenv("ADMIN_PASSWORD", "")
	gotCode = 0
	os.Args = []string{"mawam", "reset-admin-password"}
	main()
	if gotCode != 1 {
		t.Fatalf("reset-admin-password without password exited %d, want 1", gotCode)
	}
}
