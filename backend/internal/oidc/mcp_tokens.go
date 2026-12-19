package oidc

import (
	"context"
	"errors"
	"net/url"
	"os"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
)

// MCPClientRepo is an optional extension of Repository implemented by store.Repo.
type MCPClientRepo interface {
	CreateClient(ctx context.Context, c *domain.Client) error
}

// OAuthAuthorizationServerMetadata returns RFC 8414 metadata for MCP OAuth 2.1 clients,
// advertising PKCE S256 and loopback Dynamic Client Registration without altering OIDC discovery.
func (s *Service) OAuthAuthorizationServerMetadata() map[string]any {
	doc := s.Discovery()
	doc["registration_endpoint"] = s.opt.Issuer + "/oauth/register"
	doc["token_endpoint_auth_methods_supported"] = []string{"none", "client_secret_basic", "client_secret_post"}
	doc["code_challenge_methods_supported"] = []string{"S256"}
	return doc
}

// RegisterMCPClient registers a public PKCE-only OAuth 2.1 client restricted to loopback
// HTTP callbacks (RFC 8252) or native app custom URI schemes.
func (s *Service) RegisterMCPClient(ctx context.Context, name string, redirectURIs []string) (*domain.Client, error) {
	r, ok := s.repo.(MCPClientRepo)
	if !ok {
		return nil, errors.New("mcp client registration unavailable")
	}
	if len(redirectURIs) == 0 || len(redirectURIs) > 10 {
		return nil, errors.New("redirect_uris must contain 1 to 10 entries")
	}
	cleaned := make([]string, 0, len(redirectURIs))
	for _, raw := range redirectURIs {
		trimmed := strings.TrimSpace(raw)
		if !isAllowedMCPRedirectURI(trimmed) {
			return nil, errors.New("redirect_uris must use http://127.0.0.1, http://localhost, http://[::1], a native app scheme, or an allowlisted HTTPS MCP client callback")
		}
		cleaned = append(cleaned, trimmed)
	}
	label := strings.TrimSpace(name)
	if label == "" {
		label = "MCP Client"
	}
	if len(label) > 120 {
		label = label[:120]
	}
	now := s.opt.Now()
	client := &domain.Client{
		ID:           "mcp_" + uuid.NewString(),
		Name:         label,
		SecretHash:   "",
		RedirectURIs: cleaned,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if err := r.CreateClient(ctx, client); err != nil {
		return nil, err
	}
	return client, nil
}

func isAllowedMCPRedirectURI(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Fragment != "" {
		return false
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme == "http" {
		host := strings.ToLower(u.Hostname())
		return host == "127.0.0.1" || host == "localhost" || host == "::1"
	}
	if scheme == "https" {
		return isAllowedTrustedHTTPSRedirect(u)
	}
	switch scheme {
	case "javascript", "data", "vbscript", "file", "ftp", "ftps", "ws", "wss", "blob", "about", "filesystem", "mailto", "tel":
		return false
	}
	if len(scheme) < 2 || scheme[0] < 'a' || scheme[0] > 'z' {
		return false
	}
	for i := 1; i < len(scheme); i++ {
		c := scheme[i]
		if !((c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '+' || c == '-' || c == '.') {
			return false
		}
	}
	return u.Host != "" || u.Path != ""
}

var trustedHTTPSMCPRedirects = map[string][]string{
	// Google Antigravity (CLI, IDE, Remote Agents)
	"antigravity.google":     {"/oauth-callback", "/oauth/callback"},
	"antigravity.google.com": {"/oauth/callback", "/oauth-callback"},
	"antigravity.com":        {"/oauth/callback", "/oauth-callback"},
	// Anthropic Claude (claude.ai, Claude Desktop, Claude Code)
	"claude.ai":  {"/api/mcp/auth_callback"},
	"claude.com": {"/api/mcp/auth_callback"},
	// OpenAI ChatGPT / Codex
	"chatgpt.com":         {"/connector_platform_oauth_redirect"},
	"platform.openai.com": {"/mcp/oauth/callback"},
	// VS Code & GitHub Copilot
	"vscode.dev":          {"/redirect"},
	"insiders.vscode.dev": {"/redirect"},
	// Cursor
	"cursor.com":     {"/agents/mcp/oauth/callback"},
	"www.cursor.com": {"/agents/mcp/oauth/callback"},
	// Windsurf (Codeium) & Kilo Code
	"windsurf.com":     {"/oauth/callback", "/mcp/oauth/callback"},
	"www.windsurf.com": {"/oauth/callback", "/mcp/oauth/callback"},
	"kilocode.ai":      {"/oauth/callback", "/api/mcp/callback"},
	"app.kilocode.ai":  {"/oauth/callback", "/api/mcp/callback"},
	// Global self-hosted / open agent platforms
	"cloud.dify.ai": {"/oauth/callback", "/console/api/mcp/oauth/callback"},
	"lobechat.com":  {"/oauth/callback", "/api/mcp/callback"},
}

var standardHarnessCallbackPaths = []string{
	"/oauth/callback",
	"/oauth-callback",
	"/api/mcp/auth_callback",
	"/api/mcp/callback",
	"/mcp/oauth/callback",
	"/auth/callback",
	"/callback",
}

var chinaAndGlobalHarnessHosts = []string{
	// ByteDance Trae & Coze
	"trae.ai", "www.trae.ai", "trae.com.cn",
	"coze.com", "www.coze.com", "coze.cn", "www.coze.cn",
	// MiniMax
	"minimaxi.com", "agent.minimaxi.com", "minimax.io", "agent.minimax.io",
	// DeepSeek
	"deepseek.com", "chat.deepseek.com", "platform.deepseek.com",
	// Alibaba Qwen / Tongyi / ModelScope
	"qwen.ai", "chat.qwen.ai", "tongyi.aliyun.com", "modelscope.cn",
	// Moonshot Kimi
	"kimi.moonshot.cn", "kimi.ai", "kimi.com",
	// Zhipu GLM / Z.ai
	"chatglm.cn", "bigmodel.cn", "z.ai",
}

func isAllowedTrustedHTTPSRedirect(u *url.URL) bool {
	if u.User != nil || u.Port() != "" || strings.Contains(u.Path, "..") {
		return false
	}
	host := strings.ToLower(strings.TrimSpace(u.Hostname()))
	if paths, ok := trustedHTTPSMCPRedirects[host]; ok {
		if slices.Contains(paths, u.Path) {
			return true
		}
	}
	if host == "chatgpt.com" && strings.HasPrefix(u.Path, "/connector/oauth/") {
		suffix := strings.TrimPrefix(u.Path, "/connector/oauth/")
		return suffix != "" && !strings.Contains(suffix, "/")
	}
	if slices.Contains(chinaAndGlobalHarnessHosts, host) && slices.Contains(standardHarnessCallbackPaths, u.Path) {
		return true
	}
	if extra := strings.TrimSpace(os.Getenv("MAWAM_MCP_ALLOWED_REDIRECT_HOSTS")); extra != "" && u.Path != "" && u.Path != "/" {
		for _, item := range strings.Split(extra, ",") {
			if strings.ToLower(strings.TrimSpace(item)) == host {
				return true
			}
		}
	}
	return false
}
