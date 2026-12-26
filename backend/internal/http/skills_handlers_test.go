package httpapi_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"net/http/httptest"
	"strings"
	"testing"

	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
)

func TestSkillsEndpointsAndMCPBearerAuth(t *testing.T) {
	e := newEnv(t, httpapi.Options{})

	// 1. Public skills manifest lists all 24 canonical embedded skills with digest & policyVersion.
	listResp := e.apiCall("GET", "/api/v1/skills", "", nil)
	if listResp.StatusCode != 200 {
		t.Fatalf("GET /api/v1/skills got %d: %s", listResp.StatusCode, readBody(listResp))
	}
	var manifest struct {
		ManifestVersion string `json:"manifestVersion"`
		PolicyVersion   string `json:"policyVersion"`
		BundleURL       string `json:"bundleUrl"`
		BundleDigest    string `json:"bundleDigest"`
		SkillCount      int    `json:"skillCount"`
		Skills          []struct {
			Name        string `json:"name"`
			Description string `json:"description"`
		} `json:"skills"`
	}
	if err := json.Unmarshal([]byte(readBody(listResp)), &manifest); err != nil {
		t.Fatalf("decode manifest: %v", err)
	}
	if !strings.HasSuffix(manifest.BundleURL, "/api/v1/skills/bundle.tar.gz") || len(manifest.Skills) < 24 || manifest.SkillCount != len(manifest.Skills) || len(manifest.BundleDigest) != 64 || manifest.PolicyVersion == "" {
		t.Fatalf("unexpected manifest: %+v", manifest)
	}

	govResp := e.apiCall("GET", "/api/v1/governance/policy", "", nil)
	if govResp.StatusCode != 200 || !strings.Contains(readBody(govResp), manifest.PolicyVersion) {
		t.Fatalf("GET /api/v1/governance/policy failed: %d", govResp.StatusCode)
	}

	// 2. Public skills tar.gz bundle extracts cleanly and matches X-Bundle-SHA256.
	bundleResp := e.apiCall("GET", "/api/v1/skills/bundle.tar.gz", "", nil)
	if bundleResp.StatusCode != 200 || bundleResp.Header.Get("X-Bundle-SHA256") != manifest.BundleDigest {
		t.Fatalf("GET /api/v1/skills/bundle.tar.gz got %d sha=%s want=%s", bundleResp.StatusCode, bundleResp.Header.Get("X-Bundle-SHA256"), manifest.BundleDigest)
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

	// 4. MCP Bearer Authentication & removed OAuth 2.1 PRM/DCR discovery.
	unauthMCP := httptest.NewRequest("POST", "/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize"}`))
	unauthMCPResp, err := e.app.Test(unauthMCP, -1)
	if err != nil {
		t.Fatalf("unauth /mcp failed: %v", err)
	}
	_ = unauthMCPResp.Body.Close()
	if unauthMCPResp.StatusCode != 401 || unauthMCPResp.Header.Get("WWW-Authenticate") != `Bearer realm="mawam-mcp"` {
		t.Fatalf("expected 401 with Bearer realm challenge, got %d %q", unauthMCPResp.StatusCode, unauthMCPResp.Header.Get("WWW-Authenticate"))
	}

	// Mint 24h MCP Bearer token and call POST /mcp with reverse-proxied Host header.
	e.signedIn()
	tokResp := e.apiCall("POST", "/api/v1/mcp/token", "{}", nil)
	if tokResp.StatusCode != 200 {
		t.Fatalf("expected 200 from POST /api/v1/mcp/token, got %d: %s", tokResp.StatusCode, readBody(tokResp))
	}
	var tokOut struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal([]byte(readBody(tokResp)), &tokOut); err != nil || !strings.HasPrefix(tokOut.Token, "mawam_mcp_") {
		t.Fatalf("unexpected token response: %+v err=%v", tokOut, err)
	}

	initBody := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"agent-client","version":"1.0.0"}}}`
	mcpReq := httptest.NewRequest("POST", "/mcp", strings.NewReader(initBody))
	mcpReq.Host = "arch.swordfish-terrapin.ts.net"
	mcpReq.Header.Set("Authorization", "Bearer "+tokOut.Token)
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

	// 5. Security hardening: spoofed X-Forwarded-* headers and directory/backslash traversal.
	spoofReq := httptest.NewRequest("GET", "/api/v1/skills", nil)
	spoofReq.Header.Set("X-Forwarded-Proto", "javascript")
	spoofReq.Header.Set("X-Forwarded-Host", "evil.example/steal@victim")
	spoofResp, err := e.app.Test(spoofReq, -1)
	if err != nil {
		t.Fatalf("spoofed skills request failed: %v", err)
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

	delMCP := httptest.NewRequest("DELETE", "/mcp", nil)
	delMCPResp, err := e.app.Test(delMCP, -1)
	if err != nil {
		t.Fatalf("DELETE /mcp failed: %v", err)
	}
	_ = delMCPResp.Body.Close()
	if delMCPResp.StatusCode != 401 || delMCPResp.Header.Get("WWW-Authenticate") != `Bearer realm="mawam-mcp"` {
		t.Fatalf("expected 401 on unauthenticated DELETE /mcp, got %d", delMCPResp.StatusCode)
	}
}
