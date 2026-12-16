package sandboxd

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestScanBuiltinAndProxyHeadersAndConnectionsExtra(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()

	// ScanBuiltin: missing exePath
	if _, err := ScanBuiltin(ctx, filepath.Join(tmp, "missing-bin"), []string{"sqlite"}); err == nil {
		t.Fatal("expected ScanBuiltin error on missing executable")
	}

	// ScanBuiltin: fake multicall script returning valid info for sqlite and mismatched info for bad
	script := filepath.Join(tmp, "fake-mawam.sh")
	body := `#!/bin/sh
if [ "$1" = "_connector" ] && [ "$2" = "sqlite" ]; then
  echo '{"engine":"sqlite","name":"SQLite","driver":"go-sqlite","version":"1.0.0"}'
  exit 0
fi
if [ "$1" = "_connector" ] && [ "$2" = "mismatch" ]; then
  echo '{"engine":"other","name":"Other","driver":"d","version":"1.0"}'
  exit 0
fi
exit 1
`
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	found, err := ScanBuiltin(ctx, script, []string{"sqlite"})
	if err != nil || len(found) != 1 || found["sqlite"].Info.Engine != "sqlite" {
		t.Fatalf("ScanBuiltin valid failed: %+v err=%v", found, err)
	}
	if _, err := ScanBuiltin(ctx, script, []string{"mismatch"}); err == nil {
		t.Fatal("expected ScanBuiltin error on mismatched engine")
	}
	if _, err := ScanBuiltin(ctx, script, []string{"unknown"}); err == nil {
		t.Fatal("expected ScanBuiltin error on failing command")
	}

	// stripHopByHopHeaders with Connection-nominated custom header
	h := http.Header{
		"Connection":   {"X-Hop-Secret, Keep-Alive"},
		"X-Hop-Secret": {"secret"},
		"Keep-Alive":   {"timeout=5"},
		"X-Keep-Me":    {"ok"},
	}
	stripHopByHopHeaders(h)
	if h.Get("X-Hop-Secret") != "" || h.Get("Keep-Alive") != "" || h.Get("Connection") != "" || h.Get("X-Keep-Me") != "ok" {
		t.Fatalf("unexpected headers after stripHopByHopHeaders: %+v", h)
	}

	// NewConnections error when stateDir is a regular file
	blocker := filepath.Join(tmp, "blocker")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := NewConnections(blocker); err == nil {
		t.Fatal("expected NewConnections error when stateDir is a file")
	}

	// Daemon deleteConnection & decode invalid JSON
	conns, err := NewConnections(filepath.Join(tmp, "state"))
	if err != nil {
		t.Fatal(err)
	}
	store, err := NewStore(filepath.Join(tmp, "state"), map[string]Bundled{})
	if err != nil {
		t.Fatal(err)
	}
	d := New(Config{Token: strings.Repeat("t", 32)}, store, conns)
	handler := d.Handler()

	reqBad := httptest.NewRequest(http.MethodPost, "/v1/db/test", strings.NewReader("{bad-json"))
	reqBad.Header.Set("Authorization", "Bearer "+strings.Repeat("t", 32))
	recBad := httptest.NewRecorder()
	handler.ServeHTTP(recBad, reqBad)
	if recBad.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on bad JSON decode, got %d", recBad.Code)
	}

	reqDel := httptest.NewRequest(http.MethodDelete, "/v1/projects/proj-1/connection", nil)
	reqDel.Header.Set("Authorization", "Bearer "+strings.Repeat("t", 32))
	recDel := httptest.NewRecorder()
	handler.ServeHTTP(recDel, reqDel)
	if recDel.Code != http.StatusNoContent && recDel.Code != http.StatusOK {
		t.Fatalf("expected 200/204 on deleteConnection, got %d", recDel.Code)
	}
}
