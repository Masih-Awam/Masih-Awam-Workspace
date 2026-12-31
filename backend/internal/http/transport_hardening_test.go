package httpapi_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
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
	if err := json.Unmarshal([]byte(readBody(resp)), &body); err != nil || body.BundleURL != "https://public.example/api/v1/skills/bundle.tar.gz" {
		t.Fatalf("trusted proxy origin not used: %+v err=%v", body, err)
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
}
