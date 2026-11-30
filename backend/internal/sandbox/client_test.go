package sandbox

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandboxd"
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
	c := New(srv.URL+"/", "", token)
	ctx := context.Background()

	items, err := c.List(ctx)
	if err != nil || len(items) != 1 || items[0].Installed != "" {
		t.Fatalf("%+v %v", items, err)
	}
	if _, err := c.Test(ctx, projectdb.Request{Engine: "postgres"}); !errors.Is(err, ErrNotInstalled) {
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
	if _, err := c.Data(ctx, "p1", projectdb.DataRequest{Action: projectdb.ActionTable}); !errors.Is(err, ErrNoConnection) {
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
	if _, err := c.Connection(ctx, "p1"); !errors.Is(err, ErrNoConnection) {
		t.Fatalf("after delete: %v", err)
	}
	if _, err := c.Install(ctx, "mysql"); !errors.Is(err, ErrUnknownEngine) {
		t.Fatalf("unknown engine: %v", err)
	}
	if _, err := c.Skip(ctx, "postgres"); !errors.Is(err, ErrNothingToSkip) {
		t.Fatalf("nothing to skip: %v", err)
	}
}

func TestClientErrors(t *testing.T) {
	srv, _ := realSandbox(t, "1.0.0")
	ctx := context.Background()

	if _, err := New("", "", "").List(ctx); !errors.Is(err, ErrNotConfigured) {
		t.Errorf("no address: %v", err)
	}
	if _, err := New(srv.URL, "", "").List(ctx); !errors.Is(err, ErrNotConfigured) {
		t.Errorf("no token: %v", err)
	}
	if _, err := New(srv.URL, "", "wrong-token-wrong-token-wrong-token").List(ctx); !errors.Is(err, ErrFailed) {
		t.Errorf("a refused token must not look like success: %v", err)
	}
	dead := httptest.NewServer(http.NotFoundHandler())
	dead.Close()
	if _, err := New(dead.URL, "", token).List(ctx); !errors.Is(err, ErrUnavailable) {
		t.Errorf("a sandbox that is down: %v", err)
	}
	if _, err := New(srv.URL, filepath.Join(t.TempDir(), "missing"), "").List(ctx); !errors.Is(err, ErrUnavailable) {
		t.Errorf("a token file that does not exist yet: %v", err)
	}
}

func TestTokenFileIsReadOnEveryCall(t *testing.T) {
	srv, _ := realSandbox(t, "1.0.0")
	file := filepath.Join(t.TempDir(), "token")
	c := New(srv.URL, file, "")
	if _, err := c.List(context.Background()); !errors.Is(err, ErrUnavailable) {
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
