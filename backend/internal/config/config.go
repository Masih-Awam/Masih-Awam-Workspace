// Package config reads the server settings from the environment.
package config

import (
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/security"
)

// Default bootstrap email when ADMIN_PASSWORD is configured explicitly on a fresh install.
// When ADMIN_PASSWORD is unset, the user configures their email and password interactively in the UI.
const DefaultAdminEmail = "admin@masihawam.com"

// ExtraClient is an additional relying party (another app signing in through this provider).
// An empty Secret makes it a public PKCE client; otherwise the secret must be at least 32 characters.
type ExtraClient struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	Secret         string   `json:"secret"`
	RedirectURIs   []string `json:"redirect_uris"`
	PostLogoutURIs []string `json:"post_logout_uris"`
}

// Built-in public GitHub App identity for zero-config Device Flow (RFC 8628).
// Device Flow is a public client flow and requires no client_secret in binaries or .env.
const (
	DefaultGitHubAppClientID = "Iv23liSuEElWDaSzD78H"
	DefaultGitHubAppSlug     = "masih-awam-workspace-connector"
)

// GitHubConfig holds direct GitHub App OAuth settings, centralized broker settings,
// or built-in public ClientID Device Flow settings.
// ClientSecret is server-side only and must never be exposed to browsers, logs, or exports.
type GitHubConfig struct {
	ClientID     string
	ClientSecret string
	AppSlug      string
	CallbackURL  string
	BrokerURL    string
}

// DirectConfigured reports whether direct GitHub App OAuth credentials are configured.
func (g GitHubConfig) DirectConfigured() bool {
	return strings.TrimSpace(g.ClientID) != "" && strings.TrimSpace(g.ClientSecret) != ""
}

// UseBroker reports whether GitHub OAuth should route through an explicit centralized broker.
func (g GitHubConfig) UseBroker() bool {
	return !g.DirectConfigured() && strings.TrimSpace(g.BrokerURL) != ""
}

// UseDeviceFlow reports whether GitHub integration uses built-in public-client Device Flow.
func (g GitHubConfig) UseDeviceFlow() bool {
	return strings.TrimSpace(g.ClientID) != "" && strings.TrimSpace(g.ClientSecret) == "" && strings.TrimSpace(g.BrokerURL) == ""
}

// Configured reports whether GitHub integration is configured (direct App, broker, or Device Flow).
func (g GitHubConfig) Configured() bool {
	return g.DirectConfigured() || g.UseBroker() || g.UseDeviceFlow()
}

type Config struct {
	BindHost string
	Port     string
	Issuer   string
	DBDriver string
	DBDSN    string
	// ProjectsDir holds per-project workspace folders (<id>/model.yaml + layout.json) outside the SQLite DB.
	ProjectsDir string
	// WebDir is the built Workspace SPA (apps/dist). The backend serves it so everything shares one port.
	WebDir string
	// FrameAncestors optionally overrides the SPA CSP frame-ancestors directive (e.g. for preview iframes).
	FrameAncestors string
	// SandboxURL is where the sandbox answers (the database connectors live there). Empty means there is none.
	// The token is read from SandboxTokenFile, or taken from SandboxToken.
	SandboxURL         string
	SandboxTokenFile   string
	SandboxToken       string
	AdminEmail         string
	AdminPassword      string
	AdminBootstrapFile string
	ExtraClients       []ExtraClient
	GitHub             GitHubConfig
	// TrustedProxies lists proxy IPs/CIDRs whose X-Forwarded-* headers are trusted.
	TrustedProxies []string
	// InstanceAdmins lists user IDs or emails allowed to mutate instance-global resources
	// (connectors, managed toolchains). Defaults to ADMIN_EMAIL when unset.
	InstanceAdmins []string
}

// ResolveEffectivePort resolves the HTTP listen port using the standard precedence:
// explicit flag -> PORT -> DEFAULT_APP_PORT -> "8787".
func ResolveEffectivePort(portFlag string) string {
	if v := strings.TrimSpace(portFlag); v != "" {
		return v
	}
	if v := strings.TrimSpace(os.Getenv("PORT")); v != "" {
		return v
	}
	if v := strings.TrimSpace(os.Getenv("DEFAULT_APP_PORT")); v != "" {
		return v
	}
	return "8787"
}

// ResolveEffectiveBindHost resolves the bind address using the standard precedence:
// explicit flag -> BIND_HOST -> "127.0.0.1".
func ResolveEffectiveBindHost(bindFlag string) string {
	if v := strings.TrimSpace(bindFlag); v != "" {
		return v
	}
	if v := strings.TrimSpace(os.Getenv("BIND_HOST")); v != "" {
		return v
	}
	return "127.0.0.1"
}

// ResolveHealthcheckHost maps a bind address to the concrete host that local
// healthchecks should dial. Wildcard listeners map to loopback; explicit IPs
// and hostnames (including localhost and custom bind IPs) are dialed directly.
func ResolveHealthcheckHost(bindHost string) string {
	host := strings.TrimSpace(bindHost)
	switch host {
	case "", "0.0.0.0":
		return "127.0.0.1"
	case "::":
		return "::1"
	default:
		return host
	}
}

// Load reads and validates the environment.
func Load() (*Config, error) {
	driver := strings.ToLower(get("DB_DRIVER", "sqlite"))
	dsn := get("DB_DSN", "data/masihawam.db")
	c := &Config{
		BindHost:           ResolveEffectiveBindHost(""),
		Port:               ResolveEffectivePort(""),
		Issuer:             strings.TrimRight(get("ISSUER", "http://localhost:8787"), "/"),
		DBDriver:           driver,
		DBDSN:              dsn,
		ProjectsDir:        get("PROJECTS_DIR", defaultProjectsDir(driver, dsn)),
		WebDir:             get("WEB_DIR", "../apps/dist"),
		FrameAncestors:     strings.TrimSpace(os.Getenv("FRAME_ANCESTORS")),
		AdminEmail:         strings.ToLower(strings.TrimSpace(get("ADMIN_EMAIL", DefaultAdminEmail))),
		AdminBootstrapFile: get("ADMIN_BOOTSTRAP_FILE", defaultBootstrapFile(driver, dsn)),
		SandboxURL:         strings.TrimRight(os.Getenv("SANDBOX_URL"), "/"),
		SandboxTokenFile:   os.Getenv("SANDBOX_TOKEN_FILE"),
		SandboxToken:       os.Getenv("SANDBOX_TOKEN"),
		TrustedProxies:     parseCSV(os.Getenv("TRUSTED_PROXIES")),
		InstanceAdmins:     parseCSV(os.Getenv("INSTANCE_ADMINS")),
	}
	var err error
	if c.AdminPassword, err = secret("ADMIN_PASSWORD", ""); err != nil {
		return nil, err
	}
	raw, err := secret("OIDC_CLIENTS", "")
	if err != nil {
		return nil, err
	}
	if raw != "" {
		if err := json.Unmarshal([]byte(raw), &c.ExtraClients); err != nil {
			return nil, fmt.Errorf("OIDC_CLIENTS must be a JSON array: %w", err)
		}
	}
	ghSecret, err := secret("GITHUB_APP_CLIENT_SECRET", "")
	if err != nil {
		return nil, err
	}
	ghClientID := strings.TrimSpace(os.Getenv("GITHUB_APP_CLIENT_ID"))
	ghClientSecret := strings.TrimSpace(ghSecret)
	ghAppSlug := strings.TrimSpace(os.Getenv("GITHUB_APP_SLUG"))
	ghBrokerURL := resolveGitHubBrokerURL(ghClientID, ghClientSecret)
	if ghClientID == "" && ghClientSecret == "" && ghBrokerURL == "" && os.Getenv("GITHUB_APP_DISABLE_DEFAULT") != "1" {
		ghClientID = DefaultGitHubAppClientID
		if ghAppSlug == "" {
			ghAppSlug = DefaultGitHubAppSlug
		}
	}
	c.GitHub = GitHubConfig{
		ClientID:     ghClientID,
		ClientSecret: ghClientSecret,
		AppSlug:      ghAppSlug,
		CallbackURL:  strings.TrimSpace(get("GITHUB_APP_CALLBACK_URL", c.Issuer+"/api/v1/github/callback")),
		BrokerURL:    ghBrokerURL,
	}
	if err := c.validate(); err != nil {
		return nil, err
	}
	if len(c.InstanceAdmins) == 0 && c.AdminEmail != "" {
		c.InstanceAdmins = []string{c.AdminEmail}
	}
	return c, nil
}

// SecureCookies reports whether cookies should carry the Secure attribute.
func (c *Config) SecureCookies() bool { return strings.HasPrefix(c.Issuer, "https://") }

func (c *Config) validate() error {
	if c.BindHost != "localhost" && net.ParseIP(c.BindHost) == nil {
		return fmt.Errorf("BIND_HOST must be an IP address or localhost, got %q", c.BindHost)
	}
	u, err := url.Parse(c.Issuer)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil || (u.Path != "" && u.Path != "/") {
		return fmt.Errorf("ISSUER must be an absolute http(s) URL without userinfo, path, query, or fragment, got %q", c.Issuer)
	}
	if u.Scheme == "http" && !isLoopbackHostname(u.Hostname()) {
		return fmt.Errorf("ISSUER must use https unless it targets loopback, got %q", c.Issuer)
	}
	if c.SandboxURL != "" {
		su, err := url.Parse(c.SandboxURL)
		if err != nil || (su.Scheme != "http" && su.Scheme != "https") || su.Host == "" {
			return fmt.Errorf("SANDBOX_URL must be an absolute http(s) URL, got %q", c.SandboxURL)
		}
		if c.SandboxToken == "" && c.SandboxTokenFile == "" {
			return fmt.Errorf("SANDBOX_URL needs SANDBOX_TOKEN_FILE or SANDBOX_TOKEN")
		}
	}
	if c.AdminEmail == "" || !strings.Contains(c.AdminEmail, "@") {
		return fmt.Errorf("ADMIN_EMAIL must be an email address")
	}
	if c.AdminPassword != "" {
		if err := ValidateAdminPassword(c.AdminPassword); err != nil {
			return err
		}
	}
	for _, cl := range c.ExtraClients {
		if cl.ID == "" || cl.Name == "" || len(cl.RedirectURIs) == 0 {
			return fmt.Errorf("OIDC_CLIENTS entry %q needs id, name and at least one redirect_uri", cl.ID)
		}
		if cl.Secret != "" && len(cl.Secret) < 32 {
			return fmt.Errorf("OIDC_CLIENTS entry %q: secret must be at least 32 characters (or empty for a public client)", cl.ID)
		}
		for _, u := range append(append([]string{}, cl.RedirectURIs...), cl.PostLogoutURIs...) {
			pu, err := url.Parse(u)
			if err != nil || pu.Host == "" || pu.Fragment != "" || (pu.Scheme != "https" && (pu.Scheme != "http" || !isLoopback(pu.Hostname()))) {
				return fmt.Errorf("OIDC_CLIENTS entry %q: %q must be https (http only for localhost) without a fragment", cl.ID, u)
			}
		}
	}
	if strings.ContainsAny(c.FrameAncestors, ";\r\n") {
		return fmt.Errorf("FRAME_ANCESTORS must not contain semicolons or newlines")
	}
	if c.GitHub.BrokerURL != "" {
		bu, err := url.Parse(c.GitHub.BrokerURL)
		if err != nil || bu.Host == "" || bu.User != nil || bu.RawQuery != "" || bu.Fragment != "" || (bu.Scheme != "https" && !(bu.Scheme == "http" && isLoopbackHostname(bu.Hostname()))) {
			return fmt.Errorf("GITHUB_CONNECTOR_BROKER_URL must be an https URL (http only on loopback) without userinfo, query, or fragment, got %q", c.GitHub.BrokerURL)
		}
	}
	if raw := strings.TrimSpace(os.Getenv("SESSION_SECRET")); raw != "" && !validSessionSecret(raw) {
		return fmt.Errorf("SESSION_SECRET must be 32 bytes encoded as 64 hex characters or canonical base64")
	}
	for _, proxy := range c.TrustedProxies {
		if !validProxyAddress(proxy) {
			return fmt.Errorf("TRUSTED_PROXIES entry %q must be an IP address or CIDR", proxy)
		}
	}
	if c.GitHub.DirectConfigured() || c.GitHub.UseBroker() {
		cb, err := url.Parse(c.GitHub.CallbackURL)
		if err != nil || cb.Host == "" || cb.RawQuery != "" || cb.Fragment != "" || (cb.Scheme != "https" && (cb.Scheme != "http" || !isLoopback(cb.Hostname()))) {
			return fmt.Errorf("GITHUB_APP_CALLBACK_URL must be https (http only for localhost) without query or fragment, got %q", c.GitHub.CallbackURL)
		}
	}
	return nil
}

func isLoopback(host string) bool { return isLoopbackHostname(host) }

func isLoopbackHostname(host string) bool {
	h := strings.ToLower(strings.Trim(strings.TrimSpace(host), "[]"))
	if h == "localhost" {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

func parseCSV(raw string) []string {
	var out []string
	for _, item := range strings.Split(raw, ",") {
		if s := strings.TrimSpace(item); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func validSessionSecret(raw string) bool {
	if len(raw) == 64 {
		if b, err := hex.DecodeString(raw); err == nil && len(b) == 32 {
			return true
		}
	}
	if b, err := base64.StdEncoding.DecodeString(raw); err == nil && len(b) == 32 {
		return true
	}
	if b, err := base64.RawURLEncoding.DecodeString(raw); err == nil && len(b) == 32 {
		return true
	}
	return false
}

func validProxyAddress(raw string) bool {
	if strings.Contains(raw, "/") {
		_, _, err := net.ParseCIDR(raw)
		return err == nil
	}
	return net.ParseIP(raw) != nil
}

// secret reads NAME, or the file NAME_FILE points to (a Docker secret). The file wins, and one trailing newline is dropped.
func secret(name, def string) (string, error) {
	if path := os.Getenv(name + "_FILE"); path != "" {
		b, err := os.ReadFile(path)
		if err != nil {
			return "", fmt.Errorf("%s_FILE: %w", name, err)
		}
		return strings.TrimSuffix(strings.TrimSuffix(string(b), "\n"), "\r"), nil
	}
	return get(name, def), nil
}

// ValidateAdminPassword enforces non-empty and maximum length bounds.
func ValidateAdminPassword(password string) error {
	if err := security.ValidateAdminPassword(password); err != nil {
		return fmt.Errorf("ADMIN_PASSWORD invalid: %w", err)
	}
	return nil
}

func defaultBootstrapFile(driver, dsn string) string {
	return filepath.Join(defaultDataDir(driver, dsn), ".admin-bootstrap-password")
}

func defaultDataDir(driver, dsn string) string {
	if driver == "sqlite" && dsn != "" && !strings.HasPrefix(dsn, "file:") && dsn != ":memory:" {
		return filepath.Dir(dsn)
	}
	return defaultProjectsDir(driver, dsn)
}

func defaultProjectsDir(driver, dsn string) string {
	if driver == "sqlite" && dsn != "" && !strings.HasPrefix(dsn, "file:") && dsn != ":memory:" {
		return filepath.Join(filepath.Dir(dsn), "workspace-projects")
	}
	return "data/workspace-projects"
}

func get(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return def
}

func resolveGitHubBrokerURL(clientID, clientSecret string) string {
	if clientID != "" && clientSecret != "" {
		return ""
	}
	return strings.TrimRight(strings.TrimSpace(os.Getenv("GITHUB_CONNECTOR_BROKER_URL")), "/")
}
