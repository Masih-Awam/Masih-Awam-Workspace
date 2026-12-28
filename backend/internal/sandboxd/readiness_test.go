package sandboxd

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

func mustTestStore(t *testing.T) *Store {
	t.Helper()
	st, err := NewStore(t.TempDir(), nil)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	return st
}

func mustTestConns(t *testing.T) *Connections {
	t.Helper()
	c, err := NewConnections(t.TempDir())
	if err != nil {
		t.Fatalf("NewConnections: %v", err)
	}
	return c
}

func mustTestToolchains(t *testing.T, dir string) *ToolchainStore {
	t.Helper()
	ts, err := NewToolchainStore(dir)
	if err != nil {
		t.Fatalf("NewToolchainStore: %v", err)
	}
	return ts
}

func TestDaemonReadinessTruthfulStates(t *testing.T) {
	t.Run("strict OS sandbox requirement fails readiness when basic driver forced", func(t *testing.T) {
		t.Setenv("WORKLOAD_REQUIRE_OS_SANDBOX", "true")
		t.Setenv("SANDBOX_DRIVER", "basic")

		d := New(Config{Token: "tok"}, mustTestStore(t), mustTestConns(t))
		req := httptest.NewRequest(http.MethodGet, "/v1/readiness", nil)
		req.Header.Set("Authorization", "Bearer tok")
		rec := httptest.NewRecorder()
		d.Handler().ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		var got toolchain.ReadinessStatus
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if got.Ready || got.RunnerReady || got.ExecutionReady || got.SandboxDriver != "basic" {
			t.Fatalf("expected not ready with strict basic driver, got %+v", got)
		}
	})

	t.Run("no installed toolchain is ready but not executionReady", func(t *testing.T) {
		ts := mustTestToolchains(t, t.TempDir())
		ts.lookupFunc = func(context.Context, string) (string, error) { return toolchain.NodeJSVersion, nil }
		ts.installFunc = func(context.Context, string) error { return nil }
		d := New(Config{Token: "tok"}, mustTestStore(t), mustTestConns(t))
		d.SetToolchains(ts)

		req := httptest.NewRequest(http.MethodGet, "/v1/readiness", nil)
		req.Header.Set("Authorization", "Bearer tok")
		rec := httptest.NewRecorder()
		d.Handler().ServeHTTP(rec, req)

		var got toolchain.ReadinessStatus
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if !got.Ready || !got.RunnerReady || got.ExecutionReady || got.SandboxDriver == "" {
			t.Fatalf("expected ready=true, executionReady=false, got %+v", got)
		}
	})

	t.Run("corrupt toolchain state marks ready=false and surfaces error", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "toolchains.json"), []byte("{not-json"), 0o600); err != nil {
			t.Fatalf("write corrupt manifest: %v", err)
		}
		ts := mustTestToolchains(t, dir)
		d := New(Config{Token: "tok"}, mustTestStore(t), mustTestConns(t))
		d.SetToolchains(ts)

		req := httptest.NewRequest(http.MethodGet, "/v1/readiness", nil)
		req.Header.Set("Authorization", "Bearer tok")
		rec := httptest.NewRecorder()
		d.Handler().ServeHTTP(rec, req)

		var got toolchain.ReadinessStatus
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if got.Ready || got.ExecutionReady || got.ToolchainsError == "" {
			t.Fatalf("expected ready=false with toolchainsError, got %+v", got)
		}
	})

	t.Run("installed toolchain is executionReady", func(t *testing.T) {
		dir := t.TempDir()
		manifest := `{"nodejs":{"installed":"` + toolchain.NodeJSVersion + `","verified":true,"probeVersion":"` + toolchain.NodeJSVersion + `","healthCheckedAt":"2026-12-28T00:00:00Z","platformOs":"` + runtime.GOOS + `","platformArch":"` + runtime.GOARCH + `"}}`
		if err := os.WriteFile(filepath.Join(dir, "toolchains.json"), []byte(manifest), 0o600); err != nil {
			t.Fatalf("write manifest: %v", err)
		}
		for _, rel := range []string{
			filepath.Join("toolchains", "nodejs", "runtime", "bin", "node"),
			filepath.Join("toolchains", "nodejs", "node_modules", ".bin", "tsc"),
			filepath.Join("toolchains", "nodejs", "node_modules", ".bin", "biome"),
			filepath.Join("toolchains", "nodejs", "node_modules", ".bin", "vitest"),
		} {
			p := filepath.Join(dir, rel)
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatalf("mkdir %s: %v", p, err)
			}
			if err := os.WriteFile(p, []byte("stub"), 0o755); err != nil {
				t.Fatalf("write %s: %v", p, err)
			}
		}
		ts := mustTestToolchains(t, dir)
		ts.lookupFunc = func(context.Context, string) (string, error) { return toolchain.NodeJSVersion, nil }
		d := New(Config{Token: "tok"}, mustTestStore(t), mustTestConns(t))
		d.SetToolchains(ts)

		req := httptest.NewRequest(http.MethodGet, "/v1/readiness", nil)
		req.Header.Set("Authorization", "Bearer tok")
		rec := httptest.NewRecorder()
		d.Handler().ServeHTTP(rec, req)

		var got toolchain.ReadinessStatus
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if !got.Ready || !got.ExecutionReady || got.ToolchainsError != "" {
			t.Fatalf("expected ready=true, executionReady=true, got %+v", got)
		}
	})
}
