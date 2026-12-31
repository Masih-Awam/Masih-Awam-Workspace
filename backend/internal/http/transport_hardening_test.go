package httpapi_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
)

func TestSkillsManifestTrustedProxyOriginAndCachePolicy(t *testing.T) {
	e := newEnv(t, httpapi.Options{TrustedProxies: []string{"0.0.0.0"}})
	resp := e.apiCall("GET", "/api/v1/skills", "", map[string]string{
		"X-Forwarded-Proto": "https",
		"X-Forwarded-Host":  "public.example",
	})
	if resp.StatusCode != 200 {
		t.Fatalf("skills manifest status: %d", resp.StatusCode)
	}
	if cc := resp.Header.Get("Cache-Control"); cc != "private, no-store" {
		t.Fatalf("skills manifest must not be publicly cached, got %q", cc)
	}
	var body struct {
		BundleURL string `json:"bundleUrl"`
	}
	if err := json.Unmarshal([]byte(readBody(resp)), &body); err != nil || body.BundleURL != "http://idp.test/api/v1/skills/bundle.tar.gz" {
		t.Fatalf("public links must use canonical configured issuer origin, got %+v err=%v", body, err)
	}
	untrusted := newEnv(t, httpapi.Options{})
	resp2 := untrusted.apiCall("GET", "/api/v1/skills", "", map[string]string{
		"X-Forwarded-Proto": "https",
		"X-Forwarded-Host":  "evil.example",
	})
	if strings.Contains(readBody(resp2), "evil.example") {
		t.Fatal("untrusted forwarded host was trusted")
	}
}

func TestMCPOriginHostAndForeignOriginPolicy(t *testing.T) {
	e, _ := newSandboxEnv(t)
	e.signedIn()
	initPayload := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"origin-test","version":"1"}}}`
	hdr := map[string]string{"Accept": "application/json, text/event-stream"}
	if r := e.apiCall("POST", "/mcp", initPayload, hdr); r.StatusCode != 200 {
		t.Fatalf("same-origin cookie MCP failed: %d %s", r.StatusCode, readBody(r))
	}
	h1 := map[string]string{"Accept": "application/json, text/event-stream", "Origin": "https://evil.example"}
	if r := e.apiCall("POST", "/mcp", initPayload, h1); r.StatusCode != 403 {
		t.Fatalf("foreign Origin MCP must be 403, got %d", r.StatusCode)
	}
	h2 := map[string]string{"Accept": "application/json, text/event-stream", "Host": "evil.example"}
	if r := e.apiCall("POST", "/mcp", initPayload, h2); r.StatusCode != 403 {
		t.Fatalf("mismatched Host cookie MCP must be 403, got %d", r.StatusCode)
	}
	h3 := map[string]string{"Accept": "application/json, text/event-stream", "Sec-Fetch-Site": "cross-site"}
	if r := e.apiCall("POST", "/mcp", initPayload, h3); r.StatusCode != 403 {
		t.Fatalf("cross-site MCP must be 403, got %d", r.StatusCode)
	}
}

func TestInstanceGlobalInstallsRequireExplicitAdmin(t *testing.T) {
	e, _ := newSandboxEnv(t)
	ctx := context.Background()
	u := &domain.User{ID: "non-admin-user", Email: "user@example.com", Name: "User", PasswordHash: "x"}
	if err := e.repo.CreateUser(ctx, u); err != nil {
		t.Fatal(err)
	}
	raw, _, err := e.svc.CreateSession(ctx, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	e.jar["mawam_session"] = raw
	r := e.apiCall("POST", "/api/v1/connectors/postgres/install", "{}", map[string]string{"Origin": issuer})
	if r.StatusCode != http.StatusForbidden || !strings.Contains(readBody(r), "instance_admin_required") {
		t.Fatalf("non-admin connector install must be 403 instance_admin_required, got %d", r.StatusCode)
	}
	r2 := e.apiCall("POST", "/api/v1/toolchains/nodejs/install", "{}", map[string]string{"Origin": issuer})
	if r2.StatusCode != http.StatusForbidden || !strings.Contains(readBody(r2), "instance_admin_required") {
		t.Fatalf("non-admin toolchain install must be 403 instance_admin_required, got %d", r2.StatusCode)
	}
	r3 := e.apiCall("POST", "/api/v1/dependencies/operations", `{"kind":"connector","targetId":"postgres","action":"repair"}`, map[string]string{"Origin": issuer})
	if r3.StatusCode != http.StatusForbidden || !strings.Contains(readBody(r3), "instance_admin_required") {
		t.Fatalf("non-admin dependency operation start must be 403 instance_admin_required, got %d", r3.StatusCode)
	}
	r4 := e.apiCall("POST", "/api/v1/dependencies/operations/op-existing/retry", "{}", map[string]string{"Origin": issuer})
	if r4.StatusCode != http.StatusForbidden || !strings.Contains(readBody(r4), "instance_admin_required") {
		t.Fatalf("non-admin dependency operation retry must be 403 instance_admin_required, got %d", r4.StatusCode)
	}
}

func TestDBTestProjectScopeAuthorizationAndNoSideEffectOnDenial(t *testing.T) {
	e, fake := newSandboxEnv(t)
	e.signedIn()
	seedProject(t, e, "preflight-owned", "backend", `{"id":"preflight-owned","name":"Preflight","kind":"backend","stackId":"nodejs","frameworkId":"express","elements":[]}`)
	resp := e.apiCall("POST", "/api/v1/db/test", `{"engine":"sqlite","database":"app.db","projectId":"preflight-owned"}`, map[string]string{"Origin": issuer})
	if resp.StatusCode != 200 || len(fake.tests) != 1 || fake.tests[0].ProjectID != "preflight-owned" {
		t.Fatalf("owned project preflight must use authorized project scope: status=%d tests=%+v", resp.StatusCode, fake.tests)
	}
	// No projectId for a new-project SQLite preflight uses isolated probe scope.
	respProbe := e.apiCall("POST", "/api/v1/db/test", `{"engine":"sqlite","database":"app.db"}`, map[string]string{"Origin": issuer})
	if respProbe.StatusCode != 200 || len(fake.tests) != 2 || fake.tests[1].ProjectID != projectdb.ProbeProject {
		t.Fatalf("unscoped new-project preflight must use probe scope: status=%d tests=%+v", respProbe.StatusCode, fake.tests)
	}
	// Other authenticated user cannot preflight an owned project; sandbox is never called.
	ctx := context.Background()
	other := &domain.User{ID: "other-preflight-user", Email: "other@example.com", Name: "Other", PasswordHash: "x"}
	if err := e.repo.CreateUser(ctx, other); err != nil {
		t.Fatal(err)
	}
	raw, _, err := e.svc.CreateSession(ctx, other.ID)
	if err != nil {
		t.Fatal(err)
	}
	e.jar["mawam_session"] = raw
	denied := e.apiCall("POST", "/api/v1/db/test", `{"engine":"sqlite","database":"app.db","projectId":"preflight-owned"}`, map[string]string{"Origin": issuer})
	if denied.StatusCode != http.StatusForbidden || len(fake.tests) != 2 {
		t.Fatalf("non-owner preflight must fail closed without sandbox side effect: status=%d tests=%+v", denied.StatusCode, fake.tests)
	}
	invalid := e.apiCall("POST", "/api/v1/db/test", `{"engine":"sqlite","database":"app.db","projectId":"bad!id"}`, map[string]string{"Origin": issuer})
	if invalid.StatusCode != http.StatusBadRequest || len(fake.tests) != 2 {
		t.Fatalf("invalid project id must fail without sandbox call: status=%d", invalid.StatusCode)
	}
}

func startRealFiber(t *testing.T, e *env) (string, func()) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		_ = e.app.Listener(ln)
		close(done)
	}()
	return "http://" + ln.Addr().String(), func() {
		_ = e.app.Shutdown()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
	}
}

func TestMCPRealTransportBehindTrustedReverseProxyAndCLIBearer(t *testing.T) {
	e := newEnv(t, httpapi.Options{TrustedProxies: []string{"127.0.0.1", "::1"}})
	e.signedIn()
	base, shutdown := startRealFiber(t, e)
	defer shutdown()
	target, _ := url.Parse(base)
	proxy := httputil.NewSingleHostReverseProxy(target)
	origDirector := proxy.Director
	proxy.Director = func(r *http.Request) {
		origDirector(r)
		r.Host = "idp.test"
		r.Header.Set("X-Forwarded-Proto", "http")
		if r.Header.Get("X-Forwarded-Host") == "" {
			r.Header.Set("X-Forwarded-Host", "idp.test")
		}
		r.Header.Set("X-Forwarded-For", "203.0.113.50")
	}
	proxyServer := httptest.NewServer(proxy)
	defer proxyServer.Close()
	cookie := e.jar["mawam_session"]
	initPayload := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"real-transport","version":"1"}}}`
	doDirect := func(host, auth, origin string, useCookie bool) int {
		req, err := http.NewRequest("POST", base+"/mcp", strings.NewReader(initPayload))
		if err != nil {
			t.Fatal(err)
		}
		req.Host = host
		req.Header.Set("Accept", "application/json, text/event-stream")
		req.Header.Set("Content-Type", "application/json")
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		if auth != "" {
			req.Header.Set("Authorization", auth)
		}
		if useCookie {
			req.Header.Set("Cookie", "mawam_session="+cookie)
		}
		resp, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
		if err != nil {
			t.Fatalf("direct request failed: %v", err)
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
		return resp.StatusCode
	}
	proxyRequest := func(headers map[string]string, useCookie bool) int {
		req, _ := http.NewRequest("POST", proxyServer.URL+"/mcp", strings.NewReader(initPayload))
		req.Header.Set("Accept", "application/json, text/event-stream")
		req.Header.Set("Content-Type", "application/json")
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		if useCookie {
			req.Header.Set("Cookie", "mawam_session="+cookie)
		}
		resp, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
		if err != nil {
			t.Fatalf("proxy request failed: %v", err)
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
		return resp.StatusCode
	}
	if code := doDirect("idp.test", "", "", true); code != 200 {
		t.Fatalf("direct cookie configured-host MCP = %d", code)
	}
	if code := proxyRequest(map[string]string{}, true); code != 200 {
		t.Fatalf("trusted reverse proxy cookie MCP = %d", code)
	}
	if code := proxyRequest(map[string]string{"X-Forwarded-Host": "evil.example"}, true); code != 403 {
		t.Fatalf("trusted proxy forwarded foreign host MCP = %d", code)
	}
	if code := doDirect("evil.example", "", "", true); code != 403 {
		t.Fatalf("direct cookie mismatched Host MCP = %d", code)
	}
	// CLI Bearer without browser headers is allowed on a non-browser Host, but foreign Origin is rejected.
	ctx := context.Background()
	admin, err := e.repo.UserByEmail(ctx, configEmail)
	if err != nil {
		t.Fatal(err)
	}
	tok, err := e.svc.CreateScopedMCPToken(ctx, admin.ID, nil)
	if err != nil {
		t.Fatal(err)
	}
	if code := doDirect("cli-host.invalid", "Bearer "+tok.Token, "", false); code != 200 {
		t.Fatalf("CLI Bearer without browser headers MCP = %d", code)
	}
	if code := doDirect("idp.test", "Bearer "+tok.Token, "https://evil.example", false); code != 403 {
		t.Fatalf("CLI Bearer with foreign Origin MCP = %d", code)
	}
	if code := doDirect("idp.test", "Bearer "+tok.Token, "http://idp.test", false); code != 200 {
		t.Fatalf("CLI Bearer with canonical Origin MCP = %d", code)
	}
}

func TestMCPRealTransportLocalLoopbackAliasOrigins(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	localIssuer := fmt.Sprintf("http://localhost:%d", port)
	e := newEnvWithIssuer(t, httpapi.Options{}, localIssuer)
	e.signedIn()
	done := make(chan struct{})
	go func() {
		_ = e.app.Listener(ln)
		close(done)
	}()
	defer func() {
		_ = e.app.Shutdown()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
	}()
	cookie := e.jar["mawam_session"]
	initPayload := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"local-alias","version":"1"}}}`
	base := fmt.Sprintf("http://127.0.0.1:%d", port)
	call := func(host, origin string, useCookie bool) int {
		req, err := http.NewRequest("POST", base+"/mcp", strings.NewReader(initPayload))
		if err != nil {
			t.Fatal(err)
		}
		if host != "" {
			req.Host = host
		}
		req.Header.Set("Accept", "application/json, text/event-stream")
		req.Header.Set("Content-Type", "application/json")
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		if useCookie {
			req.Header.Set("Cookie", "mawam_session="+cookie)
		}
		resp, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
		return resp.StatusCode
	}
	localhostHost := fmt.Sprintf("localhost:%d", port)
	if code := call(localhostHost, "http://localhost:"+fmt.Sprint(port), true); code != 200 {
		t.Fatalf("configured localhost origin MCP = %d", code)
	}
	if code := call(localhostHost, "http://127.0.0.1:"+fmt.Sprint(port), true); code != 200 {
		t.Fatalf("loopback alias origin MCP = %d", code)
	}
	if code := call(localhostHost, "http://127.0.0.1:"+fmt.Sprint(port+1), true); code != 403 {
		t.Fatalf("loopback alias on wrong port MCP = %d", code)
	}
	if code := call("evil.example", "http://localhost:"+fmt.Sprint(port), true); code != 403 {
		t.Fatalf("cookie MCP with mismatched Host = %d", code)
	}
	if code := call(localhostHost, "http://evil.example:"+fmt.Sprint(port), true); code != 403 {
		t.Fatalf("cookie MCP with foreign Origin = %d", code)
	}
}
