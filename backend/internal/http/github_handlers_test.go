package httpapi_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/config"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	githubsvc "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/github"
	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/oidc"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/security"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
)

func TestGitHubHTTPHandlersUnconfiguredAndConnected(t *testing.T) {
	ctx := context.Background()
	// 1. Unconfigured returns truthful unavailable status
	eUnconf := newUnseededEnv(t, httpapi.Options{})
	hash, _ := security.HashPassword("CorrectHorseBatteryStaple1!")
	u := &domain.User{ID: "u-alice-1", Email: "alice@example.com", Name: "Alice", PasswordHash: hash}
	if err := eUnconf.repo.CreateUser(ctx, u); err != nil {
		t.Fatal(err)
	}
	rawSess, _, err := eUnconf.svc.CreateSession(ctx, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	eUnconf.jar["mawam_session"] = rawSess
	resp := eUnconf.apiCall("GET", "/api/v1/github/status", "", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status: got %d, want 200", resp.StatusCode)
	}
	body := readBody(resp)
	if !strings.Contains(body, `"status":"unconfigured"`) || !strings.Contains(body, `"configured":false`) {
		t.Fatalf("unexpected unconfigured status: %s", body)
	}

	// 2. Configured fake GitHub OAuth + no token leakage in HTTP responses
	ghSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/login/oauth/access_token":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"access_token": "ghu_secret_token_never_leak", "expires_in": 28800,
				"refresh_token": "ghr_secret_refresh", "refresh_token_expires_in": 15811200,
			})
		case "/user":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": 9001, "login": "alice-gh", "name": "Alice GH"})
		case "/applications/Iv1.http/token":
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ghSrv.Close()

	dir := t.TempDir()
	db, err := store.Open("sqlite", filepath.Join(dir, "http-gh.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close(db) })
	_ = store.Migrate(db)
	repo := store.NewRepo(db)
	keys, _ := oidc.LoadKeys(ctx, repo)
	projStore, _ := store.NewFileProjectStore(dir)
	bus := studio.NewEventBus()
	defer bus.Close()
	srcSvc := sourcefiles.NewService(dir, bus)
	ghCfg := config.GitHubConfig{ClientID: "Iv1.http", ClientSecret: "http-secret", AppSlug: "mawam", CallbackURL: "http://localhost:8787/api/v1/github/callback"}
	provider := githubsvc.NewTestClient(ghCfg, ghSrv.URL, ghSrv.URL, nil)
	ghService := githubsvc.NewService(ghCfg, provider, repo, projStore, srcSvc, dir, keys.GitHubSealKey())

	svc := oidc.NewService(repo, keys, oidc.DefaultOptions(issuer))
	app := httpapi.New(svc, httpapi.Options{
		LoginLimit:  1000,
		Projects:    projStore,
		Events:      bus,
		ProjectsDir: dir,
		GitHub:      ghService,
	})
	e := &env{t: t, app: app, jar: map[string]string{}, repo: repo, svc: svc}
	u2 := &domain.User{ID: "u-alice-2", Email: "alice2@example.com", Name: "Alice", PasswordHash: hash}
	if err := repo.CreateUser(ctx, u2); err != nil {
		t.Fatal(err)
	}
	rawSess2, _, err := svc.CreateSession(ctx, u2.ID)
	if err != nil {
		t.Fatal(err)
	}
	e.jar["mawam_session"] = rawSess2

	// Complete OAuth via service and verify /api/v1/github/status never leaks token
	if _, err := ghService.CompleteOAuth(ctx, u2.ID, "code", "verifier"); err != nil {
		t.Fatal(err)
	}
	stResp := e.apiCall("GET", "/api/v1/github/status", "", nil)
	stBody := readBody(stResp)
	if stResp.StatusCode != http.StatusOK || !strings.Contains(stBody, `"login":"alice-gh"`) {
		t.Fatalf("unexpected connected status: %d %s", stResp.StatusCode, stBody)
	}
	if strings.Contains(stBody, "ghu_secret_token_never_leak") || strings.Contains(stBody, "ghr_secret_refresh") {
		t.Fatal("secret GitHub OAuth token leaked in HTTP status response")
	}

	// Verify /api/v1/projects/:id/github returns RFC 9457 / unlinked status without token
	_ = projStore.CreateProject(ctx, &domain.Project{
		ID: "p-http-1", Name: "P1", Kind: "general", StackID: "go", AuthoringMode: "highcode", OwnerID: u2.ID,
		Data: `{"id":"p-http-1","name":"P1","kind":"general","stackId":"go","authoringMode":"highcode","version":1,"elements":[]}`,
	})
	_, _ = srcSvc.InitBlank(ctx, "p-http-1", "P1", "alice")
	pResp := e.apiCall("GET", "/api/v1/projects/p-http-1/github", "", nil)
	if pResp.StatusCode != http.StatusOK || !strings.Contains(readBody(pResp), `"syncState":"unlinked"`) {
		t.Fatalf("unexpected project github status: %d", pResp.StatusCode)
	}

	// Verify OAuthTxStore enforces single-use and session binding
	tx, authURL, err := ghService.StartOAuth(u2.ID, "/projects")
	if err != nil || !strings.Contains(authURL, "code_challenge_method=S256") {
		t.Fatalf("StartOAuth failed: %v", err)
	}
	tx.SessionHash = githubsvc.HashSessionToken(rawSess2)
	tx = ghService.OAuthTxStore().Store(tx)
	// Wrong session is rejected
	if _, ok := ghService.OAuthTxStore().Consume(tx.TxID, tx.State, u2.ID, githubsvc.HashSessionToken("wrong-session")); ok {
		t.Fatal("expected wrong session hash to be rejected")
	}
	// Replay is rejected after first consume
	tx2 := ghService.OAuthTxStore().Store(tx)
	if _, ok := ghService.OAuthTxStore().Consume(tx2.TxID, tx2.State, u2.ID, tx2.SessionHash); !ok {
		t.Fatal("expected valid session-bound consume to succeed")
	}
	if _, ok := ghService.OAuthTxStore().Consume(tx2.TxID, tx2.State, u2.ID, tx2.SessionHash); ok {
		t.Fatal("expected replay consume of single-use OAuth transaction to fail")
	}

	// Disconnect clears connection
	dResp := e.apiCall("POST", "/api/v1/github/disconnect", "{}", nil)
	if dResp.StatusCode != http.StatusOK {
		t.Fatalf("disconnect failed: %d", dResp.StatusCode)
	}
	afterResp := e.apiCall("GET", "/api/v1/github/status", "", nil)
	if !strings.Contains(readBody(afterResp), `"status":"disconnected"`) {
		t.Fatalf("expected disconnected after disconnect, got %s", readBody(afterResp))
	}
}
