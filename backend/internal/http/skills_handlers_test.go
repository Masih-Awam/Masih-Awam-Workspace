package httpapi_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
)

func TestSkillsEndpointsAndMCPOAuthDiscovery(t *testing.T) {
	e := newEnv(t, httpapi.Options{})

	// 1. Public skills manifest lists all 17 embedded skills.
	listResp := e.apiCall("GET", "/api/v1/skills", "", nil)
	if listResp.StatusCode != 200 {
		t.Fatalf("GET /api/v1/skills got %d: %s", listResp.StatusCode, readBody(listResp))
	}
	var manifest struct {
		BundleURL string `json:"bundleUrl"`
		Skills    []struct {
			Name        string `json:"name"`
			Description string `json:"description"`
		} `json:"skills"`
	}
	if err := json.Unmarshal([]byte(readBody(listResp)), &manifest); err != nil {
		t.Fatalf("decode manifest: %v", err)
	}
	if !strings.HasSuffix(manifest.BundleURL, "/api/v1/skills/bundle.tar.gz") || len(manifest.Skills) < 17 {
		t.Fatalf("unexpected manifest: bundle=%q count=%d", manifest.BundleURL, len(manifest.Skills))
	}

	// 2. Public skills tar.gz bundle extracts cleanly.
	bundleResp := e.apiCall("GET", "/api/v1/skills/bundle.tar.gz", "", nil)
	if bundleResp.StatusCode != 200 {
		t.Fatalf("GET /api/v1/skills/bundle.tar.gz got %d", bundleResp.StatusCode)
	}
	rawBundle, err := io.ReadAll(bundleResp.Body)
	_ = bundleResp.Body.Close()
	if err != nil {
		t.Fatalf("read bundle: %v", err)
	}
	gz, err := gzip.NewReader(bytes.NewReader(rawBundle))
	if err != nil {
		t.Fatalf("gzip reader: %v", err)
	}
	tr := tar.NewReader(gz)
	seen := map[string]bool{}
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("tar next: %v", err)
		}
		seen[hdr.Name] = true
	}
	if !seen["masih-awam-workspace/SKILL.md"] || !seen["anti-ai-slop/SKILL.md"] || !seen["competitive-research-teardown/SKILL.md"] {
		t.Fatalf("bundle missing expected skills: %+v", seen)
	}

	// 3. Individual skill file & path traversal guard.
	fileResp := e.apiCall("GET", "/api/v1/skills/masih-awam-workspace/SKILL.md", "", nil)
	if fileResp.StatusCode != 200 || !strings.Contains(readBody(fileResp), "masih-awam-workspace") {
		t.Fatalf("GET skill file failed: %d", fileResp.StatusCode)
	}
	badResp := e.apiCall("GET", "/api/v1/skills/..%2F..%2Fetc/passwd", "", nil)
	if badResp.StatusCode != 400 && badResp.StatusCode != 404 {
		t.Fatalf("expected 400/404 for traversal, got %d", badResp.StatusCode)
	}

	// 4. MCP OAuth 2.1 Discovery (RFC 9728 + RFC 8414) & Loopback Dynamic Client Registration (RFC 7591).
	unauthMCP := httptest.NewRequest("POST", "/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize"}`))
	unauthMCPResp, err := e.app.Test(unauthMCP, -1)
	if err != nil {
		t.Fatalf("unauth /mcp failed: %v", err)
	}
	_ = unauthMCPResp.Body.Close()
	if unauthMCPResp.StatusCode != 401 || !strings.Contains(unauthMCPResp.Header.Get("WWW-Authenticate"), "oauth-protected-resource") {
		t.Fatalf("expected 401 with resource_metadata challenge, got %d %q", unauthMCPResp.StatusCode, unauthMCPResp.Header.Get("WWW-Authenticate"))
	}

	prmResp := e.apiCall("GET", "/.well-known/oauth-protected-resource", "", nil)
	if prmResp.StatusCode != 200 || !strings.Contains(readBody(prmResp), "authorization_servers") {
		t.Fatalf("GET /.well-known/oauth-protected-resource failed: %d", prmResp.StatusCode)
	}
	asmResp := e.apiCall("GET", "/.well-known/oauth-authorization-server", "", nil)
	if asmResp.StatusCode != 200 || !strings.Contains(readBody(asmResp), "/oauth/register") {
		t.Fatalf("GET /.well-known/oauth-authorization-server failed: %d", asmResp.StatusCode)
	}

	// Rejects remote non-loopback redirect_uri.
	badReg := e.apiCall("POST", "/oauth/register", `{"client_name":"Evil","redirect_uris":["https://evil.example/cb"]}`, nil)
	if badReg.StatusCode != 400 {
		t.Fatalf("expected 400 for remote redirect_uri, got %d", badReg.StatusCode)
	}

	// Accepts loopback redirect_uri.
	goodReg := e.apiCall("POST", "/oauth/register", `{"client_name":"Local MCP","redirect_uris":["http://127.0.0.1:43210/callback"]}`, nil)
	if goodReg.StatusCode != 201 {
		t.Fatalf("expected 201 for loopback DCR, got %d: %s", goodReg.StatusCode, readBody(goodReg))
	}
	var regOut struct {
		ClientID string `json:"client_id"`
	}
	if err := json.Unmarshal([]byte(readBody(goodReg)), &regOut); err != nil || !strings.HasPrefix(regOut.ClientID, "mcp_") {
		t.Fatalf("unexpected DCR response: %+v err=%v", regOut, err)
	}

	// Complete full OAuth 2.1 PKCE S256 flow -> POST /mcp with reverse-proxied Host header.
	e.signedIn()
	verifier := "test-pkce-verifier-with-sufficient-entropy-0123456789"
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])

	authQ := url.Values{
		"response_type":         {"code"},
		"client_id":             {regOut.ClientID},
		"redirect_uri":          {"http://127.0.0.1:43210/callback"},
		"code_challenge":        {challenge},
		"code_challenge_method": {"S256"},
		"state":                 {"st-123"},
		"scope":                 {"openid profile email offline_access"},
	}
	authResp := e.do("GET", "/oidc/authorize?"+authQ.Encode(), nil, nil)
	if authResp.StatusCode != 302 {
		t.Fatalf("expected 302 from /oidc/authorize, got %d: %s", authResp.StatusCode, readBody(authResp))
	}
	loc, err := url.Parse(authResp.Header.Get("Location"))
	if err != nil || loc.Query().Get("code") == "" {
		t.Fatalf("expected code in redirect location %q: %v", authResp.Header.Get("Location"), err)
	}

	tokForm := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {loc.Query().Get("code")},
		"redirect_uri":  {"http://127.0.0.1:43210/callback"},
		"client_id":     {regOut.ClientID},
		"code_verifier": {verifier},
	}
	tokResp := e.do("POST", "/oidc/token", tokForm, nil)
	if tokResp.StatusCode != 200 {
		t.Fatalf("expected 200 from /oidc/token, got %d: %s", tokResp.StatusCode, readBody(tokResp))
	}
	var tokOut struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.Unmarshal([]byte(readBody(tokResp)), &tokOut); err != nil || tokOut.AccessToken == "" {
		t.Fatalf("unexpected token response: %+v err=%v", tokOut, err)
	}

	initBody := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"claude-code","version":"1.0.0"}}}`
	mcpReq := httptest.NewRequest("POST", "/mcp", strings.NewReader(initBody))
	mcpReq.Host = "arch.swordfish-terrapin.ts.net"
	mcpReq.Header.Set("Authorization", "Bearer "+tokOut.AccessToken)
	mcpReq.Header.Set("Accept", "application/json, text/event-stream")
	mcpReq.Header.Set("Content-Type", "application/json")
	mcpResp, err := e.app.Test(mcpReq, -1)
	if err != nil {
		t.Fatalf("app.Test /mcp failed: %v", err)
	}
	mcpBody := readBody(mcpResp)
	if mcpResp.StatusCode != 200 || !strings.Contains(mcpBody, "masih-awam-workspace") {
		t.Fatalf("expected 200 JSON-RPC initialize response on /mcp, got %d: %s", mcpResp.StatusCode, mcpBody)
	}

	// 5. Security hardening: spoofed X-Forwarded-* headers, directory/backslash traversal, and dangerous DCR schemes.
	spoofReq := httptest.NewRequest("GET", "/.well-known/oauth-protected-resource", nil)
	spoofReq.Header.Set("X-Forwarded-Proto", "javascript")
	spoofReq.Header.Set("X-Forwarded-Host", "evil.example/steal@victim")
	spoofResp, err := e.app.Test(spoofReq, -1)
	if err != nil {
		t.Fatalf("spoofed PRM request failed: %v", err)
	}
	spoofBody := readBody(spoofResp)
	if strings.Contains(spoofBody, "javascript://") || strings.Contains(spoofBody, "evil.example") {
		t.Fatalf("requestOrigin accepted spoofed forwarded headers: %s", spoofBody)
	}

	dirResp := e.apiCall("GET", "/api/v1/skills/masih-awam-workspace", "", nil)
	if dirResp.StatusCode != 404 {
		t.Fatalf("expected 404 for skill directory, got %d", dirResp.StatusCode)
	}
	backslashResp := e.apiCall("GET", "/api/v1/skills/masih-awam-workspace%5CSKILL.md", "", nil)
	if backslashResp.StatusCode != 400 && backslashResp.StatusCode != 404 {
		t.Fatalf("expected 400/404 for backslash skill path, got %d", backslashResp.StatusCode)
	}

	for _, badURI := range []string{"javascript:alert(1)", "ftp://files.example/cb", "data:text/html,hi", "ws://127.0.0.1/cb"} {
		resp := e.apiCall("POST", "/oauth/register", `{"client_name":"Bad","redirect_uris":["`+badURI+`"]}`, nil)
		if resp.StatusCode != 400 {
			t.Fatalf("expected 400 for redirect_uri %q, got %d", badURI, resp.StatusCode)
		}
	}

	delMCP := httptest.NewRequest("DELETE", "/mcp", nil)
	delMCPResp, err := e.app.Test(delMCP, -1)
	if err != nil {
		t.Fatalf("DELETE /mcp failed: %v", err)
	}
	_ = delMCPResp.Body.Close()
	if delMCPResp.StatusCode != 401 || !strings.Contains(delMCPResp.Header.Get("WWW-Authenticate"), "oauth-protected-resource") {
		t.Fatalf("expected 401 on unauthenticated DELETE /mcp, got %d", delMCPResp.StatusCode)
	}
}

func TestOAuthRegisterAllowlistedHarnessRedirects(t *testing.T) {
	e := newEnv(t, httpapi.Options{})
	e.signedIn()

	allowed := []string{
		"https://antigravity.google/oauth-callback",
		"https://antigravity.google.com/oauth/callback",
		"https://claude.ai/api/mcp/auth_callback",
		"https://chatgpt.com/connector_platform_oauth_redirect",
		"https://chatgpt.com/connector/oauth/cb-123",
		"https://vscode.dev/redirect",
		"https://www.cursor.com/agents/mcp/oauth/callback",
		"https://agent.minimax.io/oauth/callback",
		"https://chat.deepseek.com/oauth/callback",
		"https://chat.qwen.ai/oauth/callback",
		"https://trae.ai/oauth/callback",
		"https://kimi.moonshot.cn/callback",
		"https://cloud.dify.ai/console/api/mcp/oauth/callback",
	}
	for _, uri := range allowed {
		resp := e.apiCall("POST", "/oauth/register", `{"client_name":"Harness","redirect_uris":["`+uri+`"]}`, nil)
		if resp.StatusCode != 201 {
			t.Fatalf("expected 201 for allowlisted redirect_uri %q, got %d: %s", uri, resp.StatusCode, readBody(resp))
		}
	}

	t.Setenv("MAWAM_MCP_ALLOWED_REDIRECT_HOSTS", "selfhosted-dify.example.com")
	customResp := e.apiCall("POST", "/oauth/register", `{"client_name":"SelfHosted","redirect_uris":["https://selfhosted-dify.example.com/oauth/callback"]}`, nil)
	if customResp.StatusCode != 201 {
		t.Fatalf("expected 201 for env-configured host, got %d: %s", customResp.StatusCode, readBody(customResp))
	}

	rejected := []string{
		"https://evil.example/cb",
		"https://antigravity.google.evil.com/oauth-callback",
		"https://antigravity.google/evil",
		"https://user:pass@antigravity.google/oauth-callback",
		"https://antigravity.google:8443/oauth-callback",
		"https://chatgpt.com/connector/oauth/nested/path",
	}
	for _, uri := range rejected {
		resp := e.apiCall("POST", "/oauth/register", `{"client_name":"Spoof","redirect_uris":["`+uri+`"]}`, nil)
		if resp.StatusCode != 400 {
			t.Fatalf("expected 400 for spoofed redirect_uri %q, got %d", uri, resp.StatusCode)
		}
	}
}
