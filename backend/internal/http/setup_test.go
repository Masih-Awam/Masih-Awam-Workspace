package httpapi_test

import (
	"context"
	"encoding/json"
	"net/http"
	"path/filepath"
	"testing"

	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/oidc"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
)

func newUnseededEnv(t *testing.T, opt httpapi.Options) *env {
	t.Helper()
	ctx := context.Background()
	db, err := store.Open("sqlite", filepath.Join(t.TempDir(), "fresh.db"))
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
	keys, err := oidc.LoadKeys(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	if opt.LoginLimit == 0 {
		opt.LoginLimit = 1000
	}
	svc := oidc.NewService(repo, keys, oidc.DefaultOptions(issuer))
	app := httpapi.New(svc, opt)
	return &env{t: t, app: app, jar: map[string]string{}, repo: repo, svc: svc}
}

func TestNexusSSOAuthStatusAndRemovedLocalRoutes(t *testing.T) {
	e := newUnseededEnv(t, httpapi.Options{})

	// 1. GET /api/v1/auth/status reports Nexus SSO configuration.
	if statusResp := e.apiCall("GET", "/api/v1/auth/status", "", nil); statusResp.StatusCode != http.StatusOK {
		t.Fatalf("auth status: got %d, want 200", statusResp.StatusCode)
	} else {
		var statusBody struct {
			SSO        bool   `json:"sso"`
			Provider   string `json:"provider"`
			Configured bool   `json:"configured"`
			LoginURL   string `json:"loginUrl"`
		}
		if err := json.Unmarshal([]byte(readBody(statusResp)), &statusBody); err != nil || !statusBody.SSO || statusBody.Provider != "nexus" || !statusBody.Configured {
			t.Fatalf("unexpected auth status body: %+v (err=%v)", statusBody, err)
		}
	}

	// 2. Legacy local setup, email-check, login, and change-password routes are removed.
	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, "/oidc/login"},
		{http.MethodPost, "/oidc/login"},
		{http.MethodPost, "/api/v1/login"},
		{http.MethodPost, "/api/v1/auth/check-email"},
		{http.MethodPost, "/api/v1/auth/setup"},
		{http.MethodPost, "/api/v1/auth/change-password"},
	} {
		if resp := e.apiCall(tc.method, tc.path, `{}`, nil); resp.StatusCode != http.StatusNotFound && resp.StatusCode != http.StatusMethodNotAllowed {
			t.Fatalf("%s %s = %d, want 404/405", tc.method, tc.path, resp.StatusCode)
		}
	}
}
