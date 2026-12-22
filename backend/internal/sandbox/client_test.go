package sandbox_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandbox"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandboxd"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

const token = "0123456789abcdef0123456789abcdef"

// A real sandbox daemon with a shell-script connector, so the client is tested against the actual API.
func realSandbox(t *testing.T, version string) (*httptest.Server, string) {
	t.Helper()
	bundle, state := t.TempDir(), t.TempDir()
	dir := filepath.Join(bundle, "postgres")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	script := fmt.Sprintf("#!/bin/sh\nif [ \"$1\" = \"--info\" ]; then echo '{\"engine\":\"postgres\",\"name\":\"PostgreSQL\",\"driver\":\"pgx\",\"version\":\"%s\"}'; exit 0; fi\ncat >/dev/null\necho '{\"test\":{\"ok\":true,\"message\":\"Connected.\",\"schemas\":[\"public\"]},\"data\":{\"ok\":true,\"message\":\"Done.\"}}'\n", version)
	if err := os.WriteFile(filepath.Join(dir, "connector"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	bundled, err := sandboxd.Scan(context.Background(), bundle)
	if err != nil {
		t.Fatal(err)
	}
	store, err := sandboxd.NewStore(state, bundled)
	if err != nil {
		t.Fatal(err)
	}
	conns, err := sandboxd.NewConnections(state)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(sandboxd.New(sandboxd.Config{Token: token}, store, conns).Handler())
	t.Cleanup(srv.Close)
	return srv, bundle
}

func TestClientAgainstARealSandbox(t *testing.T) {
	srv, _ := realSandbox(t, "1.0.0")
	c := sandbox.New(srv.URL+"/", "", token)
	ctx := context.Background()

	items, err := c.List(ctx)
	if err != nil || len(items) != 1 || items[0].Installed != "" {
		t.Fatalf("%+v %v", items, err)
	}
	if _, err := c.Test(ctx, projectdb.Request{Engine: "postgres"}); !errors.Is(err, sandbox.ErrNotInstalled) {
		t.Fatalf("before install: %v", err)
	}
	if item, err := c.Install(ctx, "postgres"); err != nil || item.Installed != "1.0.0" {
		t.Fatalf("%+v %v", item, err)
	}
	res, err := c.Test(ctx, projectdb.Request{Engine: "postgres"})
	if err != nil || !res.OK || len(res.Schemas) != 1 {
		t.Fatalf("%+v %v", res, err)
	}
	// A project's connection is saved once and then used by every data call.
	if _, err := c.Data(ctx, "p1", projectdb.DataRequest{Action: projectdb.ActionTable}); !errors.Is(err, sandbox.ErrNoConnection) {
		t.Fatalf("before a connection is saved: %v", err)
	}
	saved, err := c.SaveConnection(ctx, "p1", projectdb.SaveConnection{Request: projectdb.Request{Engine: "postgres", Host: "db", Port: 5432, Database: "d", Username: "u", Password: "secret"}, Schema: "public"})
	if err != nil || !saved.HasPassword || saved.Schema != "public" {
		t.Fatalf("%+v %v", saved, err)
	}
	info, err := c.Connection(ctx, "p1")
	if err != nil || info.Host != "db" || !info.HasPassword {
		t.Fatalf("%+v %v", info, err)
	}
	if res, err := c.Data(ctx, "p1", projectdb.DataRequest{Action: projectdb.ActionTable}); err != nil || !res.OK {
		t.Fatalf("%+v %v", res, err)
	}
	if err := c.DeleteConnection(ctx, "p1"); err != nil {
		t.Fatalf("%v", err)
	}
	if _, err := c.Connection(ctx, "p1"); !errors.Is(err, sandbox.ErrNoConnection) {
		t.Fatalf("after delete: %v", err)
	}
	if _, err := c.Install(ctx, "mysql"); !errors.Is(err, sandbox.ErrUnknownEngine) {
		t.Fatalf("unknown engine: %v", err)
	}
	if _, err := c.Skip(ctx, "postgres"); !errors.Is(err, sandbox.ErrNothingToSkip) {
		t.Fatalf("nothing to skip: %v", err)
	}
}

func TestClientErrors(t *testing.T) {
	srv, _ := realSandbox(t, "1.0.0")
	ctx := context.Background()

	if _, err := sandbox.New("", "", "").List(ctx); !errors.Is(err, sandbox.ErrNotConfigured) {
		t.Errorf("no address: %v", err)
	}
	if _, err := sandbox.New(srv.URL, "", "").List(ctx); !errors.Is(err, sandbox.ErrNotConfigured) {
		t.Errorf("no token: %v", err)
	}
	if _, err := sandbox.New(srv.URL, "", "wrong-token-wrong-token-wrong-token").List(ctx); !errors.Is(err, sandbox.ErrFailed) {
		t.Errorf("a refused token must not look like success: %v", err)
	}
	dead := httptest.NewServer(http.NotFoundHandler())
	dead.Close()
	if _, err := sandbox.New(dead.URL, "", token).List(ctx); !errors.Is(err, sandbox.ErrUnavailable) {
		t.Errorf("a sandbox that is down: %v", err)
	}
	if _, err := sandbox.New(srv.URL, filepath.Join(t.TempDir(), "missing"), "").List(ctx); !errors.Is(err, sandbox.ErrUnavailable) {
		t.Errorf("a token file that does not exist yet: %v", err)
	}
}

func TestTokenFileIsReadOnEveryCall(t *testing.T) {
	srv, _ := realSandbox(t, "1.0.0")
	file := filepath.Join(t.TempDir(), "token")
	c := sandbox.New(srv.URL, file, "")
	if _, err := c.List(context.Background()); !errors.Is(err, sandbox.ErrUnavailable) {
		t.Fatalf("before the sandbox wrote the token: %v", err)
	}
	// The sandbox creates the file after the app started: the next call must pick it up, newline and all.
	if err := os.WriteFile(file, []byte(token+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := c.List(context.Background()); err != nil {
		t.Fatalf("after: %v", err)
	}
}

func TestProxyRuntimeSeparatesInternalTokenAndFiltersHeaders(t *testing.T) {
	var gotHeaders http.Header
	var gotPath, gotQuery string
	redirectCalls := 0

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/redirected" {
			redirectCalls++
			w.WriteHeader(http.StatusOK)
			return
		}
		gotHeaders = r.Header.Clone()
		gotPath = r.URL.Path
		gotQuery = r.URL.RawQuery
		if r.URL.Query().Get("redir") == "1" {
			http.Redirect(w, r, "/redirected", http.StatusFound)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	c := sandbox.New(srv.URL, "", token)
	inHeaders := http.Header{
		"Authorization":   {"Bearer app-token"},
		"Cookie":          {"mawam_session=ws-secret; app_cookie=val1; mawam_ai_tx=tx-secret"},
		"Connection":      {"X-Hop-Secret"},
		"X-Hop-Secret":    {"should-drop"},
		"X-Forwarded-For": {"10.0.0.1"},
		"X-App-Header":    {"hello"},
	}

	resp, err := c.ProxyRuntime(context.Background(), "proj-1", http.MethodGet, "/api/orders", "page=2", inHeaders, nil)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()

	if gotPath != "/v1/runtime/proj-1/proxy/api/orders" || gotQuery != "page=2" {
		t.Fatalf("unexpected target %q?%q", gotPath, gotQuery)
	}
	if got := gotHeaders.Get("X-Sandbox-Token"); got != token {
		t.Fatalf("expected X-Sandbox-Token=%q, got %q", token, got)
	}
	if got := gotHeaders.Get("Authorization"); got != "Bearer app-token" {
		t.Fatalf("expected app Authorization preserved, got %q", got)
	}
	if got := gotHeaders.Get("Cookie"); got != "app_cookie=val1" {
		t.Fatalf("expected mawam_* cookies stripped, got %q", got)
	}
	if got := gotHeaders.Get("X-Hop-Secret"); got != "" {
		t.Fatalf("expected Connection-nominated header stripped, got %q", got)
	}
	if got := gotHeaders.Get("X-Forwarded-For"); got != "" {
		t.Fatalf("expected X-Forwarded-For stripped, got %q", got)
	}
	if got := gotHeaders.Get("X-App-Header"); got != "hello" {
		t.Fatalf("expected X-App-Header preserved, got %q", got)
	}

	// Redirects must not be followed by ProxyRuntime (prevents leaking X-Sandbox-Token).
	respRedir, err := c.ProxyRuntime(context.Background(), "proj-1", http.MethodGet, "/login", "redir=1", http.Header{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	_ = respRedir.Body.Close()
	if respRedir.StatusCode != http.StatusFound {
		t.Fatalf("expected 302 returned verbatim, got %d", respRedir.StatusCode)
	}
	if redirectCalls != 0 {
		t.Fatalf("expected ProxyRuntime not to follow redirects, got %d calls", redirectCalls)
	}
}

func TestClientSurfacesBadRequestDetailAndPreconditionFailed(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/runtime/proj-bad/start":
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"runtime failed readiness check on port 9100"}`))
		case "/v1/runtime/proj-missing/start":
			w.WriteHeader(http.StatusPreconditionFailed)
			_, _ = w.Write([]byte(`{"error":"toolchain_not_installed","stack":"nodejs"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := sandbox.New(srv.URL, "", token)
	_, err := c.StartRuntime(context.Background(), "proj-bad", toolchain.RuntimeStartRequest{})
	if !errors.Is(err, sandbox.ErrBadRequest) {
		t.Fatalf("expected ErrBadRequest, got %v", err)
	}
	if !strings.Contains(err.Error(), "runtime failed readiness check on port 9100") {
		t.Fatalf("expected upstream detail in error, got %q", err.Error())
	}

	_, err = c.StartRuntime(context.Background(), "proj-missing", toolchain.RuntimeStartRequest{})
	if !errors.Is(err, sandbox.ErrToolchainNotInstalled) {
		t.Fatalf("expected ErrToolchainNotInstalled on 412, got %v", err)
	}
}
