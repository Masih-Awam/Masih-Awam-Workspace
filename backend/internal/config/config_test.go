package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDefaults(t *testing.T) {
	for _, k := range []string{"BIND_HOST", "PORT", "DEFAULT_APP_PORT", "ISSUER", "DB_DRIVER", "DB_DSN", "WEB_DIR", "ADMIN_EMAIL", "ADMIN_PASSWORD", "SANDBOX_URL"} {
		t.Setenv(k, "")
	}
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.BindHost != "127.0.0.1" || c.Port != "8787" || c.Issuer != "http://localhost:8787" || c.DBDriver != "sqlite" || c.WebDir != "../apps/dist" {
		t.Fatalf("unexpected defaults: %+v", c)
	}
	if c.AdminEmail != DefaultAdminEmail || c.AdminPassword != "" || c.SecureCookies() {
		t.Fatalf("unexpected admin defaults: %+v", c)
	}
}

func TestIssuerNormalisedAndValidated(t *testing.T) {
	t.Setenv("ISSUER", "https://workspace.example.com/")
	c, err := Load()
	if err != nil || c.Issuer != "https://workspace.example.com" || !c.SecureCookies() {
		t.Fatalf("trailing slash must be dropped and https must mean secure cookies: %+v %v", c, err)
	}
	for _, bad := range []string{"localhost:8787", "ftp://x", "http://x/?q=1"} {
		t.Setenv("ISSUER", bad)
		if _, err := Load(); err == nil {
			t.Errorf("ISSUER %q must be rejected", bad)
		}
	}
}

func TestWeakAdminPasswordRejected(t *testing.T) {
	t.Setenv("ADMIN_PASSWORD", "short")
	if _, err := Load(); err != nil {
		t.Fatalf("short admin password should be allowed: %v", err)
	}
	t.Setenv("ADMIN_PASSWORD", strings.Repeat("a", 1025))
	if _, err := Load(); err == nil {
		t.Fatal("overlong admin password must be rejected")
	}
}

func TestBindHostValidated(t *testing.T) {
	for _, good := range []string{"127.0.0.1", "0.0.0.0", "::1", "localhost"} {
		t.Setenv("BIND_HOST", good)
		if c, err := Load(); err != nil || c.BindHost != good {
			t.Fatalf("BIND_HOST %q must be accepted: %+v %v", good, c, err)
		}
	}
	for _, bad := range []string{"not-an-ip", "http://127.0.0.1", "127.0.0.1:8787"} {
		t.Setenv("BIND_HOST", bad)
		if _, err := Load(); err == nil {
			t.Errorf("BIND_HOST %q must be rejected", bad)
		}
	}
}

func TestExtraClientsValidated(t *testing.T) {
	good := `[{"id":"a","name":"A","redirect_uris":["https://a.example/cb"]}]`
	t.Setenv("OIDC_CLIENTS", good)
	if c, err := Load(); err != nil || len(c.ExtraClients) != 1 {
		t.Fatalf("valid client rejected: %v", err)
	}
	for name, bad := range map[string]string{
		"not json":    `nope`,
		"no redirect": `[{"id":"a","name":"A","redirect_uris":[]}]`,
		"weak secret": `[{"id":"a","name":"A","secret":"short","redirect_uris":["https://a.example/cb"]}]`,
		"plain http":  `[{"id":"a","name":"A","redirect_uris":["http://a.example/cb"]}]`,
		"fragment":    `[{"id":"a","name":"A","redirect_uris":["https://a.example/cb#x"]}]`,
		"no name":     `[{"id":"a","redirect_uris":["https://a.example/cb"]}]`,
	} {
		t.Setenv("OIDC_CLIENTS", bad)
		if _, err := Load(); err == nil {
			t.Errorf("%s: must be rejected", name)
		}
	}
	t.Setenv("OIDC_CLIENTS", `[{"id":"l","name":"L","redirect_uris":["http://localhost:3000/cb"]}]`)
	if _, err := Load(); err != nil {
		t.Fatalf("http on localhost must be allowed: %v", err)
	}
}

func TestSecretsCanComeFromFiles(t *testing.T) {
	dir := t.TempDir()
	pw := filepath.Join(dir, "admin_password")
	if err := os.WriteFile(pw, []byte("file-based-password-1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ADMIN_PASSWORD", "env-password-is-ignored")
	t.Setenv("ADMIN_PASSWORD_FILE", pw)
	c, err := Load()
	if err != nil || c.AdminPassword != "file-based-password-1" {
		t.Fatalf("the file must win and lose its trailing newline: %q %v", c.AdminPassword, err)
	}

	clients := filepath.Join(dir, "clients.json")
	if err := os.WriteFile(clients, []byte(`[{"id":"a","name":"A","redirect_uris":["https://a.example/cb"]}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("OIDC_CLIENTS_FILE", clients)
	if c, err := Load(); err != nil || len(c.ExtraClients) != 1 {
		t.Fatalf("OIDC_CLIENTS_FILE: %v", err)
	}

	t.Setenv("ADMIN_PASSWORD_FILE", filepath.Join(dir, "missing"))
	if _, err := Load(); err == nil {
		t.Fatal("an unreadable secret file must stop the server rather than fall back to the default password")
	}
}

func TestSandboxSettings(t *testing.T) {
	c, err := Load()
	if err != nil || c.SandboxURL != "" {
		t.Fatalf("by default there is no sandbox: %+v %v", c, err)
	}
	t.Setenv("SANDBOX_URL", "http://sandbox:9000/")
	if _, err := Load(); err == nil {
		t.Fatal("a sandbox address without a token must be refused")
	}
	t.Setenv("SANDBOX_TOKEN_FILE", "/run/sandbox/token")
	c, err = Load()
	if err != nil || c.SandboxURL != "http://sandbox:9000" || c.SandboxTokenFile != "/run/sandbox/token" {
		t.Fatalf("the trailing slash must go and the token file be kept: %+v %v", c, err)
	}
	t.Setenv("SANDBOX_URL", "sandbox:9000")
	if _, err := Load(); err == nil {
		t.Fatal("a sandbox address that is not an http(s) URL must be refused")
	}
}

func TestResolveEffectivePortBindAndHealthcheckHost(t *testing.T) {
	t.Setenv("PORT", "")
	t.Setenv("DEFAULT_APP_PORT", "")
	t.Setenv("BIND_HOST", "")

	if got := ResolveEffectivePort(""); got != "8787" {
		t.Fatalf("default ResolveEffectivePort = %q, want 8787", got)
	}
	t.Setenv("DEFAULT_APP_PORT", "9091")
	if got := ResolveEffectivePort(""); got != "9091" {
		t.Fatalf("DEFAULT_APP_PORT ResolveEffectivePort = %q, want 9091", got)
	}
	t.Setenv("PORT", "9092")
	if got := ResolveEffectivePort(""); got != "9092" {
		t.Fatalf("PORT ResolveEffectivePort = %q, want 9092", got)
	}
	if got := ResolveEffectivePort(" 9093 "); got != "9093" {
		t.Fatalf("flag ResolveEffectivePort = %q, want 9093", got)
	}

	if got := ResolveEffectiveBindHost(""); got != "127.0.0.1" {
		t.Fatalf("default ResolveEffectiveBindHost = %q, want 127.0.0.1", got)
	}
	t.Setenv("BIND_HOST", " 0.0.0.0 ")
	if got := ResolveEffectiveBindHost(""); got != "0.0.0.0" {
		t.Fatalf("env ResolveEffectiveBindHost = %q, want 0.0.0.0", got)
	}
	if got := ResolveEffectiveBindHost(" 192.168.1.50 "); got != "192.168.1.50" {
		t.Fatalf("flag ResolveEffectiveBindHost = %q, want 192.168.1.50", got)
	}

	cases := map[string]string{
		"":             "127.0.0.1",
		"  ":           "127.0.0.1",
		"0.0.0.0":      "127.0.0.1",
		"::":           "::1",
		"::1":          "::1",
		"localhost":    "localhost",
		"127.0.0.1":    "127.0.0.1",
		"192.168.1.50": "192.168.1.50",
		"10.0.0.5":     "10.0.0.5",
	}
	for in, want := range cases {
		if got := ResolveHealthcheckHost(in); got != want {
			t.Errorf("ResolveHealthcheckHost(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestProductionConfigValidationHardening(t *testing.T) {
	t.Setenv("ISSUER", "http://localhost:8787")
	t.Setenv("SESSION_SECRET", "")
	t.Setenv("TRUSTED_PROXIES", "")
	t.Setenv("INSTANCE_ADMINS", "")
	t.Setenv("GITHUB_CONNECTOR_BROKER_URL", "")
	if _, err := Load(); err != nil {
		t.Fatalf("baseline local config: %v", err)
	}
	for _, bad := range []string{
		"https://user:pass@workspace.example",
		"https://workspace.example/subpath",
		"http://workspace.example",
	} {
		t.Setenv("ISSUER", bad)
		if _, err := Load(); err == nil {
			t.Fatalf("ISSUER %q must be rejected", bad)
		}
	}
	t.Setenv("ISSUER", "https://workspace.example")
	for _, bad := range []string{"http://broker.example", "https://user@broker.example", "ftp://broker.example"} {
		t.Setenv("GITHUB_CONNECTOR_BROKER_URL", bad)
		if _, err := Load(); err == nil {
			t.Fatalf("broker %q must be rejected", bad)
		}
	}
	t.Setenv("GITHUB_CONNECTOR_BROKER_URL", "http://127.0.0.1:9999")
	if c, err := Load(); err != nil || !c.GitHub.UseBroker() {
		t.Fatalf("loopback broker must be accepted: %+v %v", c, err)
	}
	t.Setenv("GITHUB_CONNECTOR_BROKER_URL", "")
	for _, bad := range []string{"not-a-secret", strings.Repeat("a", 63), "zz" + strings.Repeat("a", 62)} {
		t.Setenv("SESSION_SECRET", bad)
		if _, err := Load(); err == nil {
			t.Fatalf("malformed SESSION_SECRET %q must fail", bad)
		}
	}
	validSecret := strings.Repeat("ab", 32)
	t.Setenv("SESSION_SECRET", validSecret)
	if _, err := Load(); err != nil {
		t.Fatalf("valid SESSION_SECRET rejected: %v", err)
	}
	t.Setenv("SESSION_SECRET", "")
	for _, bad := range []string{"not-an-ip", "10.0.0.0/99", "evil.example"} {
		t.Setenv("TRUSTED_PROXIES", bad)
		if _, err := Load(); err == nil {
			t.Fatalf("trusted proxy %q must be rejected", bad)
		}
	}
	t.Setenv("TRUSTED_PROXIES", "127.0.0.1,10.0.0.0/8")
	t.Setenv("INSTANCE_ADMINS", "admin@example.com")
	c, err := Load()
	if err != nil || len(c.TrustedProxies) != 2 || len(c.InstanceAdmins) != 1 {
		t.Fatalf("valid proxy/admin config rejected: %+v %v", c, err)
	}
}
