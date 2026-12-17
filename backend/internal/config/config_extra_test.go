package config

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateAdditionalBranches(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "invalid-email")
	if _, err := Load(); err == nil {
		t.Fatal("invalid ADMIN_EMAIL must fail")
	}
	t.Setenv("ADMIN_EMAIL", "")

	t.Setenv("FRAME_ANCESTORS", "https://a.example; https://b.example")
	if _, err := Load(); err == nil {
		t.Fatal("FRAME_ANCESTORS with semicolon must fail")
	}
	t.Setenv("FRAME_ANCESTORS", "")

	t.Setenv("NEXUS_URL", "not-a-url")
	if _, err := Load(); err == nil {
		t.Fatal("invalid NEXUS_URL must fail")
	}
	t.Setenv("NEXUS_URL", "https://nexus.example.com")
	t.Setenv("NEXUS_INTERNAL_URL", "http://nexus.internal:9000")
	t.Setenv("NEXUS_CLIENT_SECRET_FILE", filepath.Join(t.TempDir(), "missing"))
	if _, err := Load(); err == nil {
		t.Fatal("unreadable NEXUS_CLIENT_SECRET_FILE must fail")
	}
	t.Setenv("NEXUS_CLIENT_SECRET_FILE", "")
	t.Setenv("NEXUS_TOKEN_KEY_FILE", filepath.Join(t.TempDir(), "missing"))
	if _, err := Load(); err == nil {
		t.Fatal("unreadable NEXUS_TOKEN_KEY_FILE must fail")
	}
	t.Setenv("NEXUS_TOKEN_KEY_FILE", "")

	t.Setenv("NEXUS_URL", "")
	t.Setenv("NEXUS_INTERNAL_URL", "")

	t.Setenv("DB_DRIVER", "postgres")
	t.Setenv("DB_DSN", "postgres://user:pass@localhost/db")
	c, err := Load()
	if err != nil || c.ProjectsDir != "data/workspace-projects" {
		t.Fatalf("unexpected non-sqlite defaults: %+v %v", c, err)
	}

	t.Setenv("DB_DRIVER", "sqlite")
	t.Setenv("DB_DSN", ":memory:")
	c, err = Load()
	if err != nil || c.ProjectsDir != "data/workspace-projects" {
		t.Fatalf("unexpected :memory: sqlite defaults: %+v %v", c, err)
	}
}

func TestResolveXDGPaths(t *testing.T) {
	t.Setenv("MAWAM_HOME", "")
	p := ResolveXDGPaths()
	if !strings.HasSuffix(p.DBPath, filepath.Join("mawam", "masihawam.db")) {
		t.Fatalf("unexpected XDG DBPath: %s", p.DBPath)
	}

	home := filepath.Join(t.TempDir(), "custom-home")
	t.Setenv("MAWAM_HOME", home)
	p = ResolveXDGPaths()
	if p.DataDir != filepath.Join(home, "data") ||
		p.StateDir != filepath.Join(home, "state") ||
		p.ConfigDir != filepath.Join(home, "config") ||
		p.PIDFile != filepath.Join(home, "state", "mawam.pid") {
		t.Fatalf("unexpected MAWAM_HOME paths: %+v", p)
	}

	t.Setenv("OIDC_CLIENTS", "{bad-json")
	if _, err := Load(); err == nil {
		t.Fatal("invalid OIDC_CLIENTS JSON must fail")
	}

	t.Setenv("OIDC_CLIENTS", "")
	t.Setenv("OIDC_CLIENTS_FILE", filepath.Join(t.TempDir(), "missing-clients.json"))
	if _, err := Load(); err == nil {
		t.Fatal("missing OIDC_CLIENTS_FILE must fail")
	}
}
