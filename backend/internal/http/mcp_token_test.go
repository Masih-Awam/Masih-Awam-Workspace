package httpapi_test

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/security"
)

func TestMCPBearerTokenLifecycleAndAuth(t *testing.T) {
	e, _ := newSandboxEnv(t)

	// 1. Unauthenticated token endpoints -> 401.
	if r := e.apiCall("GET", "/api/v1/mcp/token", "", nil); r.StatusCode != 401 {
		t.Fatalf("expected 401 on GET /api/v1/mcp/token, got %d", r.StatusCode)
	}
	if r := e.apiCall("POST", "/api/v1/mcp/token", "{}", nil); r.StatusCode != 401 {
		t.Fatalf("expected 401 on POST /api/v1/mcp/token, got %d", r.StatusCode)
	}
	if r := e.apiCall("POST", "/api/v1/mcp/token/revoke", "{}", nil); r.StatusCode != 401 {
		t.Fatalf("expected 401 on POST /api/v1/mcp/token/revoke, got %d", r.StatusCode)
	}

	// 2. Removed OAuth 2.1 DCR / PRM endpoints -> 404.
	for _, path := range []string{
		"/.well-known/oauth-protected-resource",
		"/.well-known/oauth-protected-resource/mcp",
		"/.well-known/oauth-authorization-server",
	} {
		if r := e.apiCall("GET", path, "", nil); r.StatusCode != 404 {
			t.Fatalf("expected 404 on removed OAuth path %s, got %d", path, r.StatusCode)
		}
	}
	if r := e.apiCall("POST", "/oauth/register", `{"client_name":"x","redirect_uris":["http://127.0.0.1:1/cb"]}`, nil); r.StatusCode != 404 {
		t.Fatalf("expected 404 on removed /oauth/register, got %d", r.StatusCode)
	}

	// 3. Unauthenticated /mcp returns 401 with Bearer realm challenge (no OAuth PRM discovery).
	unauthMCP := e.apiCall("POST", "/mcp", `{"jsonrpc":"2.0","id":1,"method":"initialize"}`, map[string]string{
		"Accept": "application/json, text/event-stream",
	})
	if unauthMCP.StatusCode != 401 {
		t.Fatalf("expected 401 on unauth /mcp, got %d", unauthMCP.StatusCode)
	}
	wwwAuth := unauthMCP.Header.Get("WWW-Authenticate")
	if wwwAuth != `Bearer realm="mawam-mcp"` || strings.Contains(wwwAuth, "oauth-protected-resource") {
		t.Fatalf("unexpected WWW-Authenticate header: %q", wwwAuth)
	}

	// 4. Signed-in user initially has no active MCP token, then mints a 24h Bearer token.
	e.signedIn()
	initial := e.apiCall("GET", "/api/v1/mcp/token", "", nil)
	if initial.StatusCode != 200 || !strings.Contains(readBody(initial), `"active":false`) {
		t.Fatalf("expected active:false initially, got %d: %s", initial.StatusCode, readBody(initial))
	}

	type tokenPayload struct {
		Active     bool      `json:"active"`
		ID         string    `json:"id"`
		Token      string    `json:"token"`
		CreatedAt  time.Time `json:"createdAt"`
		ExpiresAt  time.Time `json:"expiresAt"`
		TTLSeconds int64     `json:"ttlSeconds"`
	}

	mintResp := e.apiCall("POST", "/api/v1/mcp/token", "{}", nil)
	if mintResp.StatusCode != 200 {
		t.Fatalf("expected 200 on POST /api/v1/mcp/token, got %d: %s", mintResp.StatusCode, readBody(mintResp))
	}
	var first tokenPayload
	if err := json.Unmarshal([]byte(readBody(mintResp)), &first); err != nil {
		t.Fatalf("decode token payload: %v", err)
	}
	if !first.Active || !strings.HasPrefix(first.Token, "mawam_mcp_") || first.TTLSeconds != 86400 {
		t.Fatalf("unexpected minted token payload: %+v", first)
	}
	if diff := first.ExpiresAt.Sub(first.CreatedAt); diff != 24*time.Hour {
		t.Fatalf("expected 24h TTL, got %v", diff)
	}

	// 5. Repeated ensure & GET return the exact same active token while unrevoked and unexpired.
	againResp := e.apiCall("POST", "/api/v1/mcp/token", "{}", nil)
	var again tokenPayload
	_ = json.Unmarshal([]byte(readBody(againResp)), &again)
	if again.Token != first.Token || again.ID != first.ID {
		t.Fatalf("expected same active token on repeat POST, got %q vs %q", again.Token, first.Token)
	}
	getResp := e.apiCall("GET", "/api/v1/mcp/token", "", nil)
	var got tokenPayload
	_ = json.Unmarshal([]byte(readBody(getResp)), &got)
	if got.Token != first.Token {
		t.Fatalf("expected same active token on GET, got %q vs %q", got.Token, first.Token)
	}

	// 6. Bearer token authenticates /mcp without any session cookie.
	callMCP := func(token, body string) int {
		req := httptest.NewRequest("POST", "/mcp", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Accept", "application/json, text/event-stream")
		req.Header.Set("Content-Type", "application/json")
		resp, err := e.app.Test(req, -1)
		if err != nil {
			t.Fatalf("app.Test /mcp failed: %v", err)
		}
		defer func() { _ = resp.Body.Close() }()
		return resp.StatusCode
	}

	initBody := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"bearer-test","version":"1.0.0"}}}`
	if code := callMCP(first.Token, initBody); code != 200 {
		t.Fatalf("expected 200 on /mcp initialize with Bearer token, got %d", code)
	}
	listBody := `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"project_list","arguments":{}}}`
	if code := callMCP(first.Token, listBody); code != 200 {
		t.Fatalf("expected 200 on /mcp project_list with Bearer token, got %d", code)
	}

	// 7. Revoking invalidates the token immediately and allows minting a fresh replacement.
	revResp := e.apiCall("POST", "/api/v1/mcp/token/revoke", "{}", nil)
	if revResp.StatusCode != 200 || !strings.Contains(readBody(revResp), `"revoked":true`) {
		t.Fatalf("expected 200 revoked:true, got %d: %s", revResp.StatusCode, readBody(revResp))
	}
	if code := callMCP(first.Token, initBody); code != 401 {
		t.Fatalf("expected 401 on /mcp with revoked token, got %d", code)
	}
	afterRevokeGet := e.apiCall("GET", "/api/v1/mcp/token", "", nil)
	if !strings.Contains(readBody(afterRevokeGet), `"active":false`) {
		t.Fatalf("expected active:false after revoke, got %s", readBody(afterRevokeGet))
	}

	mint2Resp := e.apiCall("POST", "/api/v1/mcp/token", "{}", nil)
	var second tokenPayload
	_ = json.Unmarshal([]byte(readBody(mint2Resp)), &second)
	if !second.Active || second.Token == first.Token {
		t.Fatalf("expected brand-new token after revoke, got %+v", second)
	}
	if code := callMCP(second.Token, initBody); code != 200 {
		t.Fatalf("expected 200 on /mcp with new token, got %d", code)
	}
	if code := callMCP(first.Token, initBody); code != 401 {
		t.Fatalf("expected revoked first token to stay 401, got %d", code)
	}

	// 8. Expired token is rejected on /mcp (401), and POST /api/v1/mcp/token mints a fresh one.
	if err := e.repo.SetMCPTokenExpiresAt(context.Background(), security.HashToken(second.Token), time.Now().UTC().Add(-time.Minute)); err != nil {
		t.Fatalf("expire token in db: %v", err)
	}
	if code := callMCP(second.Token, initBody); code != 401 {
		t.Fatalf("expected 401 on /mcp with expired token, got %d", code)
	}
	mint3Resp := e.apiCall("POST", "/api/v1/mcp/token", "{}", nil)
	var third tokenPayload
	_ = json.Unmarshal([]byte(readBody(mint3Resp)), &third)
	if !third.Active || third.Token == second.Token {
		t.Fatalf("expected fresh token after expiry, got %+v", third)
	}
	if code := callMCP(third.Token, initBody); code != 200 {
		t.Fatalf("expected 200 on /mcp with refreshed token, got %d", code)
	}
}
