package httpapi_test

import (
	"crypto/subtle"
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
		w.Header().Add("Set-Cookie", "app_sub=ok; Path=/api/runtime/proj-1/sub")
		w.Header().Add("Set-Cookie", "mawam_session=forged-workspace-cookie; Path=/; HttpOnly")
		w.Header().Set("X-Frame-Options", "ALLOWALL")
		w.Header().Set("Content-Security-Policy", "default-src * 'unsafe-inline'")
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("X-App-Custom", "from-generated-app")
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
	unauth := e.do("GET", "/api/runtime/proj-1/items", nil, nil)
	if unauth.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 when unauthenticated, got %d", unauth.StatusCode)
	}

	// 2. Sign in to Workspace (populates mawam_session in e.jar).
	e.signedIn()
	if e.jar["mawam_session"] == "" {
		t.Fatal("expected mawam_session cookie after login")
	}
	e.jar["mawam_csrf"] = "csrf-secret"
	e.jar["mawam_ai_tx"] = "ai-tx-secret"
	e.jar["app_session"] = "user-42"

	// 3. Call runtime proxy with app Authorization and mixed Workspace + app cookies.
	resp := e.do("GET", "/api/runtime/proj-1/items?q=1", nil, map[string]string{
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

	// Verify response header policy & Set-Cookie isolation.
	if got := resp.Header.Get("X-App-Custom"); got != "from-generated-app" {
		t.Fatalf("expected custom app header preserved, got %q", got)
	}
	if got := resp.Header.Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("expected CORS header from generated app stripped, got %q", got)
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
	if appSession.Path != "/api/runtime/proj-1" {
		t.Fatalf("expected app_session Path clamped to /api/runtime/proj-1, got %q", appSession.Path)
	}
	if appSession.Domain != "" {
		t.Fatalf("expected app_session Domain stripped, got %q", appSession.Domain)
	}
	if !appSession.Secure {
		t.Fatalf("expected app_session Secure=true when SecureCookies is enabled")
	}
	appSub := cookies["app_sub"]
	if appSub == nil || appSub.Path != "/api/runtime/proj-1/sub" {
		t.Fatalf("expected sub-path /api/runtime/proj-1/sub preserved, got %+v", appSub)
	}
}
