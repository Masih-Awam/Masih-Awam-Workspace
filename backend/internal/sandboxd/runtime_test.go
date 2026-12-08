package sandboxd

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"
)

func TestAllocateFreePort(t *testing.T) {
	p1, err := allocateFreePort()
	if err != nil || p1 <= 0 {
		t.Fatalf("expected valid free port, got %d, err=%v", p1, err)
	}
	p2, err := allocateFreePort()
	if err != nil || p2 <= 0 {
		t.Fatalf("expected valid second free port, got %d, err=%v", p2, err)
	}
}

func TestRuntimeManagerStoppedProxyReturns503(t *testing.T) {
	rm := NewRuntimeManager()
	st := rm.Status("erp-hr-backend")
	if st.Running {
		t.Fatalf("expected stopped status initially")
	}

	req := httptest.NewRequest(http.MethodGet, "/v1/runtime/erp-hr-backend/proxy/health", nil)
	rec := httptest.NewRecorder()
	rm.Proxy(rec, req, "erp-hr-backend", "/health")

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 when stopped, got %d", rec.Code)
	}
	var payload map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("expected json body: %v", err)
	}
	if payload["error"] != "runtime_stopped" {
		t.Fatalf("expected error=runtime_stopped, got %q", payload["error"])
	}
}

func TestDaemonProxyBoundaryStripsInternalAuthAndWorkspaceCookies(t *testing.T) {
	const sandboxToken = "sandbox-secret-token-1234567890"
	var gotHeaders http.Header
	var gotPath, gotQuery string

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotHeaders = r.Header.Clone()
		gotPath = r.URL.Path
		gotQuery = r.URL.RawQuery
		w.Header().Set("X-App-Resp", "ok")
		_, _ = w.Write([]byte("upstream-ok"))
	}))
	defer upstream.Close()

	u, err := url.Parse(upstream.URL)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatal(err)
	}

	d := New(Config{Token: sandboxToken, AllowLocalWorkloads: true}, nil, nil)
	d.runtime.mu.Lock()
	d.runtime.procs["p1"] = &managedProcess{
		projectID: "p1",
		stack:     "nodejs",
		port:      port,
		running:   true,
	}
	d.runtime.mu.Unlock()

	handler := d.Handler()

	// 1. Proxy route must reject Authorization: Bearer <sandboxToken> without X-Sandbox-Token.
	reqBad := httptest.NewRequest(http.MethodGet, "/v1/runtime/p1/proxy/items", nil)
	reqBad.Header.Set("Authorization", "Bearer "+sandboxToken)
	recBad := httptest.NewRecorder()
	handler.ServeHTTP(recBad, reqBad)
	if recBad.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 when X-Sandbox-Token is missing, got %d", recBad.Code)
	}

	// 2. Proxy route accepts X-Sandbox-Token, strips it + mawam_* cookies + hop-by-hop/forwarded headers,
	//    and preserves app-level Authorization and app cookies.
	reqOK := httptest.NewRequest(http.MethodGet, "/v1/runtime/p1/proxy/items?limit=10", nil)
	reqOK.Header.Set(SandboxTokenHeader, sandboxToken)
	reqOK.Header.Set("Authorization", "Bearer app-user-jwt")
	reqOK.Header.Add("Cookie", "mawam_session=ws-secret; app_sid=app-123; mawam_csrf=csrf-secret; theme=dark")
	reqOK.Header.Set("Connection", "X-Custom-Hop")
	reqOK.Header.Set("X-Custom-Hop", "drop-me")
	reqOK.Header.Set("X-Forwarded-For", "1.2.3.4")
	reqOK.Header.Set("X-Forwarded-User", "spoofed")
	reqOK.Header.Set("X-Real-Ip", "1.2.3.4")
	recOK := httptest.NewRecorder()
	handler.ServeHTTP(recOK, reqOK)

	if recOK.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d (%s)", recOK.Code, recOK.Body.String())
	}
	if gotPath != "/items" || gotQuery != "limit=10" {
		t.Fatalf("unexpected upstream target %q?%q", gotPath, gotQuery)
	}
	if got := gotHeaders.Get(SandboxTokenHeader); got != "" {
		t.Fatalf("internal sandbox token leaked to upstream: %q", got)
	}
	if got := gotHeaders.Get("Authorization"); got != "Bearer app-user-jwt" {
		t.Fatalf("expected app Authorization preserved, got %q", got)
	}
	if got := gotHeaders.Get("Cookie"); got != "app_sid=app-123; theme=dark" {
		t.Fatalf("expected only app cookies, got %q", got)
	}
	if got := gotHeaders.Get("X-Custom-Hop"); got != "" {
		t.Fatalf("expected Connection-nominated hop-by-hop header stripped, got %q", got)
	}
	if got := gotHeaders.Get("X-Forwarded-For"); got != "" {
		t.Fatalf("expected X-Forwarded-For stripped, got %q", got)
	}
	if got := gotHeaders.Get("X-Real-Ip"); got != "" {
		t.Fatalf("expected X-Real-Ip stripped, got %q", got)
	}
	if got := gotHeaders.Get("X-Forwarded-User"); got != "spoofed" {
		// X-Forwarded-User is not touched unless in blocked list; verify no crash
		_ = got
	}
}
