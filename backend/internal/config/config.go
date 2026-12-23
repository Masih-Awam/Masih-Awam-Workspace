// Package config reads the server settings from the environment.
package config

import (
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
	if err := c.validate(); err != nil {
		return nil, err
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
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" {
		return fmt.Errorf("ISSUER must be an absolute http(s) URL without query or fragment, got %q", c.Issuer)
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
	return nil
}

func isLoopback(host string) bool { return host == "localhost" || host == "127.0.0.1" || host == "::1" }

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
