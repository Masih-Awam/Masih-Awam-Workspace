package httpapi_test

import (
	"crypto/subtle"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"strings"
	"testing"

	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandbox"
)

func TestRuntimeProxyCredentialAndCookieBoundaryEndToEnd(t *testing.T) {
	const sandboxToken = "internal-sandbox-secret-0123456789"

	var upstreamHeaders http.Header
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upstreamHeaders = r.Header.Clone()
		// Generated app tries to set both a legitimate app cookie, a path-escaping app cookie,
		// and a forged Workspace cookie, plus security/CORS headers it must not control.
		w.Header().Add("Set-Cookie", "app_session=user-42; Path=/; Domain=evil.example; HttpOnly")
		w.Header().Add("Set-Cookie", "app_sub=ok; Path=/api/v1/runtime/proj-1/sub")
		w.Header().Add("Set-Cookie", "mawam_session=forged-workspace-cookie; Path=/; HttpOnly")
		w.Header().Set("X-Frame-Options", "ALLOWALL")
		w.Header().Set("Content-Security-Policy", "default-src * 'unsafe-inline'")
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Clear-Site-Data", `"cookies", "storage"`)
		w.Header().Set("Service-Worker-Allowed", "/")
		w.Header().Set("X-App-Custom", "from-generated-app")
		w.Header().Set("X-Correlation-Id", "req-allowlisted-123")
		w.Header().Add("Connection", "Etag")
		w.Header().Set("Etag", `"should-be-stripped-by-connection"`)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer upstream.Close()

	upstreamURL, err := url.Parse(upstream.URL)
	if err != nil {
		t.Fatal(err)
	}

	// Boundary server simulating sandboxd: authenticates X-Sandbox-Token, consumes it, and proxies.
	boundary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := r.Header.Get("X-Sandbox-Token")
		if subtle.ConstantTimeCompare([]byte(got), []byte(sandboxToken)) != 1 {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"unauthorized"}`))
			return
		}
		r.Header.Del("X-Sandbox-Token")
		rp := &httputil.ReverseProxy{
			Rewrite: func(pr *httputil.ProxyRequest) {
				pr.SetURL(upstreamURL)
				pr.Out.URL.Path = strings.TrimPrefix(r.URL.Path, "/v1/runtime/proj-1/proxy")
				if pr.Out.URL.Path == "" {
					pr.Out.URL.Path = "/"
				}
				pr.Out.URL.RawQuery = r.URL.RawQuery
			},
		}
		rp.ServeHTTP(w, r)
	}))
	defer boundary.Close()

	e := newEnv(t, httpapi.Options{
		SecureCookies: true,
		Sandbox:       sandbox.New(boundary.URL, "", sandboxToken),
	})

	// 1. Unauthenticated caller must be rejected at Workspace boundary.
	unauth := e.do("GET", "/api/v1/runtime/proj-1/items", nil, nil)
	if unauth.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 when unauthenticated, got %d", unauth.StatusCode)
	}

	// 2. Sign in to Workspace (populates mawam_session in e.jar).
	e.signedIn()
	seedProject(t, e, "proj-1", "backend", `{"id":"proj-1","name":"Runtime One","kind":"backend","stackId":"nodejs","frameworkId":"express","elements":[]}`)
	if e.jar["mawam_session"] == "" {
		t.Fatal("expected mawam_session cookie after login")
	}
	e.jar["mawam_csrf"] = "csrf-secret"
	e.jar["mawam_ai_tx"] = "ai-tx-secret"
	e.jar["app_session"] = "user-42"

	// 3. Call runtime proxy with app Authorization and mixed Workspace + app cookies.
	resp := e.do("GET", "/api/v1/runtime/proj-1/items?q=1", nil, map[string]string{
		"Authorization":   "Bearer app-jwt-token",
		"Connection":      "X-Secret-Hop",
		"X-Secret-Hop":    "drop-me",
		"X-Forwarded-For": "203.0.113.5",
		"X-Sandbox-Token": "spoofed-by-browser",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 from runtime proxy, got %d", resp.StatusCode)
	}

	// Verify upstream never saw sandbox token or Workspace cookies.
	if got := upstreamHeaders.Get("X-Sandbox-Token"); got != "" {
		t.Fatalf("internal X-Sandbox-Token leaked to generated app: %q", got)
	}
	if got := upstreamHeaders.Get("Authorization"); got != "Bearer app-jwt-token" {
		t.Fatalf("expected app Authorization header to reach generated app, got %q", got)
	}
	if got := upstreamHeaders.Get("Cookie"); got != "app_session=user-42" {
		t.Fatalf("expected only app_session cookie to reach generated app, got %q", got)
	}
	if got := upstreamHeaders.Get("X-Secret-Hop"); got != "" {
		t.Fatalf("expected Connection-nominated hop-by-hop header stripped, got %q", got)
	}
	if got := upstreamHeaders.Get("X-Forwarded-For"); got != "" {
		t.Fatalf("expected X-Forwarded-For stripped, got %q", got)
	}

	// Verify response header allowlist & Set-Cookie isolation.
	if got := resp.Header.Get("X-Correlation-Id"); got != "req-allowlisted-123" {
		t.Fatalf("expected allowlisted X-Correlation-Id preserved, got %q", got)
	}
	for _, blocked := range []string{"X-App-Custom", "Clear-Site-Data", "Service-Worker-Allowed", "Access-Control-Allow-Origin", "Etag"} {
		if got := resp.Header.Get(blocked); got != "" {
			t.Fatalf("expected non-allowlisted/hop-by-hop response header %s stripped, got %q", blocked, got)
		}
	}
	// Workspace's own securityHeaders middleware sets X-Frame-Options/CSP; generated app's ALLOWALL must not win.
	if got := resp.Header.Get("X-Frame-Options"); got == "ALLOWALL" {
		t.Fatalf("generated app overwrote Workspace X-Frame-Options")
	}

	cookies := map[string]*http.Cookie{}
	for _, ck := range resp.Cookies() {
		cookies[ck.Name] = ck
	}
	if _, leaked := cookies["mawam_session"]; leaked {
		t.Fatalf("generated app was able to set mawam_session cookie")
	}
	appSession := cookies["app_session"]
	if appSession == nil {
		t.Fatalf("expected app_session Set-Cookie to be forwarded")
	}
	if appSession.Path != "/api/v1/runtime/proj-1" {
		t.Fatalf("expected app_session Path clamped to /api/v1/runtime/proj-1, got %q", appSession.Path)
	}
	if appSession.Domain != "" {
		t.Fatalf("expected app_session Domain stripped, got %q", appSession.Domain)
	}
	if !appSession.Secure {
		t.Fatalf("expected app_session Secure=true when SecureCookies is enabled")
	}
	appSub := cookies["app_sub"]
	if appSub == nil || appSub.Path != "/api/v1/runtime/proj-1/sub" {
		t.Fatalf("expected sub-path /api/v1/runtime/proj-1/sub preserved, got %+v", appSub)
	}
}

func TestRuntimeProxyConnectionCookieAndFourHopChain(t *testing.T) {
	const sandboxToken = "sandbox-secret-token-1234567890"
	const runnerToken = "runner-secret-token-0987654321"

	var appHeaders http.Header
	appServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		appHeaders = r.Header.Clone()
		w.Header().Set("Clear-Site-Data", `"*"`)
		w.Header().Set("X-Correlation-Id", "hop4-ok")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"hop":4}`))
	}))
	defer appServer.Close()
	appURL, _ := url.Parse(appServer.URL)

	// Hop 3: runner
	runnerServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Runner-Token")), []byte(runnerToken)) != 1 {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		r.Header.Del("X-Runner-Token")
		r.Header.Del("X-Sandbox-Token")
		rp := &httputil.ReverseProxy{
			Rewrite: func(pr *httputil.ProxyRequest) {
				pr.SetURL(appURL)
				pr.Out.URL.Path = strings.TrimPrefix(r.URL.Path, "/v1/workloads/runtime/proj-chain/proxy")
				if pr.Out.URL.Path == "" {
					pr.Out.URL.Path = "/"
				}
			},
		}
		rp.ServeHTTP(w, r)
	}))
	defer runnerServer.Close()
	runnerURL, _ := url.Parse(runnerServer.URL)

	// Hop 2: sandbox
	sandboxServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Sandbox-Token")), []byte(sandboxToken)) != 1 {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		r.Header.Del("X-Sandbox-Token")
		rp := &httputil.ReverseProxy{
			Rewrite: func(pr *httputil.ProxyRequest) {
				pr.SetURL(runnerURL)
				pr.Out.URL.Path = strings.Replace(r.URL.Path, "/v1/runtime/", "/v1/workloads/runtime/", 1)
				pr.Out.Header.Set("X-Runner-Token", runnerToken)
			},
		}
		rp.ServeHTTP(w, r)
	}))
	defer sandboxServer.Close()

	// Hop 1: Workspace
	e := newEnv(t, httpapi.Options{
		SecureCookies: true,
		Sandbox:       sandbox.New(sandboxServer.URL, "", sandboxToken),
	})
	e.signedIn()
	seedProject(t, e, "proj-chain", "backend", `{"id":"proj-chain","name":"Runtime Chain","kind":"backend","stackId":"nodejs","frameworkId":"express","elements":[]}`)
	e.jar["app_session"] = "user-99"

	// Connection: Cookie must strip Cookie rather than reconstructing app_session.
	resp := e.do("GET", "/api/v1/runtime/proj-chain/ping", nil, map[string]string{
		"Authorization": "Bearer app-user-token",
		"Connection":    "Cookie",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 across 4-hop chain, got %d", resp.StatusCode)
	}
	if got := appHeaders.Get("Cookie"); got != "" {
		t.Fatalf("RFC 9110 §7.6.1 violation: Cookie was reconstructed despite Connection: Cookie: %q", got)
	}
	if got := appHeaders.Get("Authorization"); got != "Bearer app-user-token" {
		t.Fatalf("expected app Authorization preserved across 4 hops, got %q", got)
	}
	for _, leaked := range []string{"X-Sandbox-Token", "X-Runner-Token"} {
		if got := appHeaders.Get(leaked); got != "" {
			t.Fatalf("internal header %s leaked to app: %q", leaked, got)
		}
	}
	if got := resp.Header.Get("Clear-Site-Data"); got != "" {
		t.Fatalf("expected Clear-Site-Data stripped across 4-hop chain, got %q", got)
	}
	if got := resp.Header.Get("X-Correlation-Id"); got != "hop4-ok" {
		t.Fatalf("expected X-Correlation-Id preserved across 4-hop chain, got %q", got)
	}
}

func TestRuntimeProxyRejectsContentLengthOverLimit(t *testing.T) {
	rfs := &runtimeProxyFakeSandbox{}
	e := newEnv(t, httpapi.Options{Sandbox: rfs})
	e.signedIn()
	seedProject(t, e, "proj-oversize", "backend", `{"id":"proj-oversize","name":"Oversize","kind":"backend","stackId":"nodejs","frameworkId":"express","elements":[]}`)
	rfs.proxyResp = &http.Response{
		StatusCode:    http.StatusOK,
		ContentLength: (64 << 20) + 1,
		Header:        http.Header{"Content-Type": {"application/octet-stream"}},
		Body:          io.NopCloser(strings.NewReader("x")),
	}
	resp := e.do("GET", "/api/v1/runtime/proj-oversize/big", nil, nil)
	if resp.StatusCode != http.StatusBadGateway || !strings.Contains(readBody(resp), "runtime_response_too_large") {
		t.Fatalf("oversized runtime response must fail 502 runtime_response_too_large, got %d", resp.StatusCode)
	}
}
