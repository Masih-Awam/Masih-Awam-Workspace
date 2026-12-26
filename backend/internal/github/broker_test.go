package github_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/config"
	githubsvc "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/github"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
)

func newBrokerTestEnv(t *testing.T, brokerURL string, ghHandler http.HandlerFunc) (*githubsvc.Service, *httptest.Server) {
	t.Helper()
	dir := t.TempDir()
	db, err := store.Open("sqlite", filepath.Join(dir, "broker.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close(db) })
	if err := store.Migrate(db); err != nil {
		t.Fatal(err)
	}
	repo := store.NewRepo(db)
	projStore, err := store.NewFileProjectStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	bus := studio.NewEventBus()
	t.Cleanup(bus.Close)
	srcSvc := sourcefiles.NewService(dir, bus)
	ghSrv := httptest.NewServer(ghHandler)
	t.Cleanup(ghSrv.Close)

	cfg := config.GitHubConfig{
		CallbackURL: "http://localhost:8787/api/v1/github/callback",
		BrokerURL:   brokerURL,
	}
	provider := githubsvc.NewTestClient(cfg, ghSrv.URL, ghSrv.URL, nil)
	var sealKey [32]byte
	for i := range sealKey {
		sealKey[i] = byte(i + 7)
	}
	svc := githubsvc.NewService(cfg, provider, repo, projStore, srcSvc, dir, sealKey)
	return svc, ghSrv
}

func TestBrokerOAuthFlowRefreshDisconnectAndCrossUserRejection(t *testing.T) {
	ctx := context.Background()
	var revoked atomic.Int32
	var refreshCount atomic.Int32
	var ghSrvURL string

	brokerSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/connectors/github/metadata":
			_ = json.NewEncoder(w).Encode(githubsvc.BrokerMetadata{
				Enabled:    true,
				AppSlug:    "masih-awam-official",
				InstallURL: "https://github.com/apps/masih-awam-official/installations/new",
			})
		case "/api/connectors/github/oauth/start":
			if r.Header.Get("Authorization") != "Bearer oidc-alice" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(githubsvc.BrokerStartResponse{
				AuthorizeURL: ghSrvURL + "/login/oauth/authorize?client_id=official&state=s1",
			})
		case "/api/connectors/github/oauth/redeem":
			if r.Header.Get("Authorization") != "Bearer oidc-alice" {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"accessToken":           "ghu_broker_token_1",
				"refreshToken":          "ghr_broker_refresh_1",
				"expiresIn":             60, // forces refresh on next token use (within 2m window)
				"refreshTokenExpiresIn": 3600,
			})
		case "/api/connectors/github/oauth/refresh":
			n := refreshCount.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"accessToken":           "ghu_broker_token_2",
				"refreshToken":          "ghr_broker_refresh_2",
				"expiresIn":             28800,
				"refreshTokenExpiresIn": 3600,
				"count":                 n,
			})
		case "/api/connectors/github/oauth/revoke":
			revoked.Add(1)
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer brokerSrv.Close()

	svc, ghSrv := newBrokerTestEnv(t, brokerSrv.URL, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/user":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": 501, "login": "alice-gh", "name": "Alice"})
		case "/user/installations":
			if r.Header.Get("Authorization") != "Bearer ghu_broker_token_2" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"installations": []any{}})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})
	ghSrvURL = ghSrv.URL
	svc.SetBrokerClient(githubsvc.NewBrokerClient(brokerSrv.URL, "127.0.0.1", nil))

	st, err := svc.ConnectionStatus(ctx, "user-alice")
	if err != nil || !st.Configured || st.Connected || st.Status != "disconnected" || st.AppSlug != "masih-awam-official" {
		t.Fatalf("unexpected initial broker status: %+v err=%v", st, err)
	}

	tx, authURL, err := svc.StartOAuthWithBearer(ctx, "user-alice", "oidc-alice", "/projects")
	if err != nil || !strings.Contains(authURL, "/login/oauth/authorize") || tx.Verifier == "" {
		t.Fatalf("StartOAuthWithBearer failed: authURL=%q err=%v", authURL, err)
	}

	// Cross-user hijack attempt with Bob's bearer token must fail closed.
	if _, err := svc.CompleteOAuthWithBearer(ctx, "user-bob", "oidc-bob", "code-1", tx.Verifier); !errors.Is(err, githubsvc.ErrForbidden) {
		t.Fatalf("expected ErrForbidden on cross-user redeem, got %v", err)
	}

	// Legitimate redemption by Alice connects and seals tokens.
	st, err = svc.CompleteOAuthWithBearer(ctx, "user-alice", "oidc-alice", "code-1", tx.Verifier)
	if err != nil || !st.Connected || st.User == nil || st.User.Login != "alice-gh" {
		t.Fatalf("CompleteOAuthWithBearer failed: %+v err=%v", st, err)
	}

	// Expiring access token triggers broker refresh before calling api.github.com.
	if _, _, err := svc.ListInstallations(ctx, "user-alice", 1, 50); err != nil {
		t.Fatalf("ListInstallations after broker refresh failed: %v", err)
	}
	if refreshCount.Load() != 1 {
		t.Fatalf("expected 1 broker refresh call, got %d", refreshCount.Load())
	}

	// Disconnect revokes via broker and clears local connection.
	if err := svc.DisconnectWithBearer(ctx, "user-alice", "oidc-alice"); err != nil {
		t.Fatalf("DisconnectWithBearer failed: %v", err)
	}
	if revoked.Load() != 1 {
		t.Fatalf("expected broker revoke call, got %d", revoked.Load())
	}
	st, err = svc.ConnectionStatus(ctx, "user-alice")
	if err != nil || st.Connected || st.Status != "disconnected" {
		t.Fatalf("expected disconnected after DisconnectWithBearer, got %+v err=%v", st, err)
	}
}

func TestBrokerUnavailableAndOpenRedirectDefense(t *testing.T) {
	ctx := context.Background()

	// 1. Unreachable broker -> truthful unavailable status (never pretends ready)
	svcDown, _ := newBrokerTestEnv(t, "http://127.0.0.1:1", func(w http.ResponseWriter, r *http.Request) {})
	st, err := svcDown.ConnectionStatus(ctx, "user-alice")
	if err != nil {
		t.Fatalf("expected nil error on unavailable broker status check, got %v", err)
	}
	if st.Configured || st.Connected || st.Status != "unavailable" {
		t.Fatalf("expected unavailable status, got %+v", st)
	}

	// 2. Malicious broker returning non-GitHub authorizeUrl -> rejected
	badBroker := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/connectors/github/metadata":
			_ = json.NewEncoder(w).Encode(githubsvc.BrokerMetadata{Enabled: false})
		case "/api/connectors/github/oauth/start":
			_ = json.NewEncoder(w).Encode(githubsvc.BrokerStartResponse{
				AuthorizeURL: "https://evil.example/login/oauth/authorize",
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer badBroker.Close()

	svcBad, _ := newBrokerTestEnv(t, badBroker.URL, func(w http.ResponseWriter, r *http.Request) {})
	st, err = svcBad.ConnectionStatus(ctx, "user-alice")
	if err != nil || st.Configured || st.Status != "unavailable" {
		t.Fatalf("expected unavailable when enabled=false, got %+v err=%v", st, err)
	}
	if _, _, err := svcBad.StartOAuthWithBearer(ctx, "user-alice", "oidc-alice", "/projects"); err == nil {
		t.Fatal("expected StartOAuthWithBearer to reject non-github authorizeUrl")
	}
	_ = time.Second
}
