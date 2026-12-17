package httpapi_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/config"
	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/nexus"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/oidc"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
)

func newUnconfiguredAIEnv(t *testing.T, cfgPath string) *env {
	t.Helper()
	ctx := context.Background()
	db, err := store.Open("sqlite", filepath.Join(t.TempDir(), "ai-config.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	if err := store.Migrate(db); err != nil {
		t.Fatal(err)
	}
	repo := store.NewRepo(db)
	if _, _, err := store.SeedAdmin(ctx, repo, config.DefaultAdminEmail, configPassword); err != nil {
		t.Fatal(err)
	}
	keys, err := oidc.LoadKeys(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	svc := oidc.NewService(repo, keys, oidc.DefaultOptions(issuer))
	app := httpapi.New(svc, httpapi.Options{
		LoginLimit:       1000,
		NexusConfigFile:  cfgPath,
		NexusClientID:    "workspace",
		NexusRedirectURI: issuer + "/api/v1/ai/callback",
		NexusLinks:       repo,
		NexusSecret:      nexusSecret,
	})
	return &env{t: t, app: app, jar: map[string]string{}, repo: repo}
}

func TestAIConfigureNexusSSOAtRuntime(t *testing.T) {
	cfgPath := filepath.Join(t.TempDir(), "nexus.json")
	e := newUnconfiguredAIEnv(t, cfgPath)
	e.signedIn()

	// 1. Starts unconfigured before Nexus URL is set.
	initial := status(t, e)
	if initial["configured"] != false || initial["connected"] != false {
		t.Fatalf("initial status = %v, want unconfigured", initial)
	}

	// 2. Rejects GitHub source repository URL with RFC 9457 422 validation error.
	badResp := e.apiCall("PUT", "/api/v1/ai/config", `{"nexusUrl":"https://github.com/farismnrr/Masih-Awam-Nexus"}`, nil)
	if badResp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("PUT github url status = %d, want 422", badResp.StatusCode)
	}
	badBody, _ := io.ReadAll(badResp.Body)
	if !strings.Contains(string(badBody), "not a repository link") {
		t.Fatalf("expected repository link validation message, got %s", badBody)
	}

	// 3. Valid running Nexus URL configures assistant live, persists config file, and exposes SSO mode.
	f := newFakeNexus(t)
	goodResp := e.apiCall("PUT", "/api/v1/ai/config", `{"nexusUrl":"`+f.srv.URL+`/","clientId":"workspace"}`, nil)
	if goodResp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(goodResp.Body)
		t.Fatalf("PUT valid nexus url: %d (%s)", goodResp.StatusCode, b)
	}
	var updated map[string]any
	if err := json.NewDecoder(goodResp.Body).Decode(&updated); err != nil {
		t.Fatal(err)
	}
	if updated["configured"] != true || updated["connected"] != false || updated["nexus_url"] != f.srv.URL || updated["client_id"] != "workspace" {
		t.Fatalf("unexpected updated status: %v", updated)
	}

	// 4. Subsequent GET /api/v1/ai/status and SSO redirect (/api/v1/ai/connect) work immediately.
	after := status(t, e)
	if after["configured"] != true || after["nexus_url"] != f.srv.URL {
		t.Fatalf("status after configure = %v", after)
	}
	connResp := e.do("GET", "/api/v1/ai/connect?return_to=/projects", nil, nil)
	if connResp.StatusCode != http.StatusSeeOther {
		t.Fatalf("connect status = %d, want 303", connResp.StatusCode)
	}
	if loc := connResp.Header.Get("Location"); !strings.HasPrefix(loc, f.srv.URL+"/oidc/auth?") {
		t.Fatalf("connect Location = %q, want prefix %s/oidc/auth?", loc, f.srv.URL)
	}

	// 5. Persisted file reloads cleanly across restarts.
	saved, err := nexus.LoadSavedConfig(cfgPath)
	if err != nil {
		t.Fatalf("LoadSavedConfig: %v", err)
	}
	if saved.URL != f.srv.URL || saved.ClientID != "workspace" {
		t.Fatalf("saved config = %+v, want url=%s clientId=workspace", saved, f.srv.URL)
	}
}
