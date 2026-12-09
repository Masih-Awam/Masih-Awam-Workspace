package sandboxd

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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

func mustTestRunner(t *testing.T, url string) *RunnerClient {
	t.Helper()
	rc, err := NewRunnerClient(url, "rtok")
	if err != nil {
		t.Fatalf("NewRunnerClient: %v", err)
	}
	return rc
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
	t.Run("unhealthy runner fails readiness", func(t *testing.T) {
		runnerSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusServiceUnavailable)
		}))
		defer runnerSrv.Close()

		d := New(Config{Token: "tok"}, mustTestStore(t), mustTestConns(t))
		d.SetRunner(mustTestRunner(t, runnerSrv.URL))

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
		if got.Ready || got.RunnerReady || got.ExecutionReady {
			t.Fatalf("expected not ready with unhealthy runner, got %+v", got)
		}
	})

	t.Run("healthy runner with no installed toolchain is ready but not executionReady", func(t *testing.T) {
		runnerSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte("ok"))
		}))
		defer runnerSrv.Close()

		ts := mustTestToolchains(t, t.TempDir())
		ts.lookupFunc = func(context.Context, string) (string, error) { return toolchain.NodeJSVersion, nil }
		d := New(Config{Token: "tok"}, mustTestStore(t), mustTestConns(t))
		d.SetRunner(mustTestRunner(t, runnerSrv.URL))
		d.SetToolchains(ts)

		req := httptest.NewRequest(http.MethodGet, "/v1/readiness", nil)
		req.Header.Set("Authorization", "Bearer tok")
		rec := httptest.NewRecorder()
		d.Handler().ServeHTTP(rec, req)

		var got toolchain.ReadinessStatus
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if !got.Ready || !got.RunnerReady || got.ExecutionReady {
			t.Fatalf("expected ready=true, executionReady=false, got %+v", got)
		}
	})

	t.Run("corrupt toolchain state marks ready=false and surfaces error", func(t *testing.T) {
		runnerSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte("ok"))
		}))
		defer runnerSrv.Close()

		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "toolchains.json"), []byte("{not-json"), 0o600); err != nil {
			t.Fatalf("write corrupt manifest: %v", err)
		}
		ts := mustTestToolchains(t, dir)
		d := New(Config{Token: "tok"}, mustTestStore(t), mustTestConns(t))
		d.SetRunner(mustTestRunner(t, runnerSrv.URL))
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

	t.Run("healthy runner with installed toolchain is executionReady", func(t *testing.T) {
		runnerSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte("ok"))
		}))
		defer runnerSrv.Close()

		dir := t.TempDir()
		manifest := `{"nodejs":{"installed":"26.14.0"}}`
		if err := os.WriteFile(filepath.Join(dir, "toolchains.json"), []byte(manifest), 0o600); err != nil {
			t.Fatalf("write manifest: %v", err)
		}
		for _, rel := range []string{
			filepath.Join("toolchains", "nodejs", "runtime", "bin", "node"),
			filepath.Join("toolchains", "nodejs", "node_modules", ".bin", "tsc"),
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
		d.SetRunner(mustTestRunner(t, runnerSrv.URL))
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
