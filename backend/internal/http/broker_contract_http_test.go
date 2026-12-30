package httpapi_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/config"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	githubsvc "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/github"
	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
)

func TestDevicePairingPreservesProjectOwnershipForSameNexusSubject(t *testing.T) {
	provider := newFakeNexus(t)
	provider.setMode("approved")
	sub := provider.userSub
	app := newDeviceHTTPEnvWithSetup(t, provider, desktopIssuer, httpapi.Options{}, func(repo *store.Repo, dir string, extra httpapi.Options) httpapi.Options {
		projDir := filepath.Join(dir, "projects")
		ps, err := store.NewFileProjectStore(projDir)
		if err != nil {
			t.Fatal(err)
		}
		ctx := context.Background()
		now := time.Now().UTC()
		owned := `{"id":"continuity-owned","name":"Continuity Owned","description":"same subject","kind":"frontend","stackId":"react","colorId":"amber","updatedAt":1000,"ownerId":"` + sub + `","elements":[]}`
		if err := ps.CreateProject(ctx, &domain.Project{ID: "continuity-owned", Name: "Continuity Owned", Kind: "frontend", StackID: "react", Data: owned, OwnerID: sub, UpdatedAt: now}); err != nil {
			t.Fatal(err)
		}
		other := `{"id":"continuity-other","name":"Continuity Other","description":"other subject","kind":"frontend","stackId":"react","colorId":"amber","updatedAt":1000,"ownerId":"someone-else","elements":[]}`
		if err := ps.CreateProject(ctx, &domain.Project{ID: "continuity-other", Name: "Continuity Other", Kind: "frontend", StackID: "react", Data: other, OwnerID: "someone-else", UpdatedAt: now}); err != nil {
			t.Fatal(err)
		}
		extra.Projects = ps
		extra.ProjectsDir = projDir
		return extra
	})
	jar := cookieJar{}
	start := startPairing(t, app, jar, desktopIssuer, `{"returnTo":"/projects"}`)
	time.Sleep(1150 * time.Millisecond)
	resp := requestApp(t, app, jar, http.MethodPost, "/api/v1/auth/device/status", `{"transactionId":"`+start["transactionId"].(string)+`"}`, map[string]string{"Origin": desktopIssuer})
	if raw := readAll(t, resp); resp.StatusCode != http.StatusOK || !strings.Contains(raw, `"complete"`) {
		t.Fatalf("pairing complete = %d %s", resp.StatusCode, raw)
	}
	list := requestApp(t, app, jar, http.MethodGet, "/api/v1/projects", "", nil)
	listRaw := readAll(t, list)
	if list.StatusCode != http.StatusOK || !strings.Contains(listRaw, "continuity-owned") || !strings.Contains(listRaw, sub) {
		t.Fatalf("same subject lost prior project ownership: %d %s", list.StatusCode, listRaw)
	}
	if strings.Contains(listRaw, "continuity-other") {
		t.Fatalf("other subject's project leaked: %s", listRaw)
	}
}

func TestDevicePairingGitHubBrokerRetainsOnlyVerifiedIDTokenBearer(t *testing.T) {
	provider := newFakeNexus(t)
	provider.setMode("approved")

	var mu sync.Mutex
	var authHeaders []string
	var startState string
	broker := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/connectors/github/metadata":
			_ = json.NewEncoder(w).Encode(githubsvc.BrokerMetadata{Enabled: true, AppSlug: "probe-app", InstallURL: "https://github.com/apps/probe-app/installations/new"})
		case "/api/connectors/github/oauth/start":
			mu.Lock()
			authHeaders = append(authHeaders, r.Header.Get("Authorization"))
			mu.Unlock()
			var req githubsvc.BrokerStartRequest
			_ = json.NewDecoder(r.Body).Decode(&req)
			mu.Lock()
			startState = req.State
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(githubsvc.BrokerStartResponse{
				AuthorizeURL: "https://github.com/login/oauth/authorize?client_id=probe&state=" + url.QueryEscape(req.State),
			})
		case "/api/connectors/github/oauth/redeem":
			mu.Lock()
			authHeaders = append(authHeaders, r.Header.Get("Authorization"))
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{
				"accessToken": "ghu_probe_access", "refreshToken": "ghr_probe_refresh", "expiresIn": 3600, "refreshTokenExpiresIn": 3600,
			})
		case "/api/connectors/github/oauth/revoke":
			mu.Lock()
			authHeaders = append(authHeaders, r.Header.Get("Authorization"))
			mu.Unlock()
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer broker.Close()
	githubAPI := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/user" {
			_ = json.NewEncoder(w).Encode(map[string]any{"id": 4242, "login": "probe-gh", "name": "Probe GH"})
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer githubAPI.Close()

	var ghSvc *githubsvc.Service
	app := newDeviceHTTPEnvWithSetup(t, provider, desktopIssuer, httpapi.Options{}, func(repo *store.Repo, dir string, extra httpapi.Options) httpapi.Options {
		cfg := config.GitHubConfig{
			BrokerURL:   broker.URL,
			CallbackURL: desktopIssuer + "/api/v1/github/callback",
			AppSlug:     "probe-app",
		}
		projDir := filepath.Join(dir, "projects")
		ps, err := store.NewFileProjectStore(projDir)
		if err != nil {
			t.Fatal(err)
		}
		bus := studio.NewEventBus()
		t.Cleanup(bus.Close)
		sf := sourcefiles.NewService(projDir, bus)
		ghProvider := githubsvc.NewTestClient(cfg, githubAPI.URL, githubAPI.URL, nil)
		var sealKey [32]byte
		for i := range sealKey {
			sealKey[i] = byte(i + 11)
		}
		ghSvc = githubsvc.NewService(cfg, ghProvider, repo, ps, sf, projDir, sealKey)
		ghSvc.SetBrokerClient(githubsvc.NewBrokerClient(broker.URL, "github.com", nil))
		extra.GitHub = ghSvc
		extra.Projects = ps
		extra.ProjectsDir = projDir
		return extra
	})
	if !ghSvc.Config().UseBroker() {
		t.Fatal("fixture must exercise broker mode")
	}

	jar := cookieJar{}
	start := startPairing(t, app, jar, desktopIssuer, `{"returnTo":"/projects"}`)
	time.Sleep(1150 * time.Millisecond)
	pairResp := requestApp(t, app, jar, http.MethodPost, "/api/v1/auth/device/status", `{"transactionId":"`+start["transactionId"].(string)+`"}`, map[string]string{"Origin": desktopIssuer})
	if raw := readAll(t, pairResp); pairResp.StatusCode != http.StatusOK || !strings.Contains(raw, `"complete"`) {
		t.Fatalf("pairing complete = %d %s", pairResp.StatusCode, raw)
	}
	provider.mu.Lock()
	idToken := provider.lastIDToken
	provider.mu.Unlock()
	if idToken == "" {
		t.Fatal("provider did not issue verified ID token for broker fixture")
	}
	if len(jar["mawam_sso_session"]) >= 4096 {
		t.Fatalf("sealed broker session cookie exceeds 4096 bytes: %d", len(jar["mawam_sso_session"]))
	}
	brokerSession := openTestSSOSession(t, jar["mawam_sso_session"])
	if brokerSession.IDToken != idToken {
		t.Fatal("broker-mode session did not retain exactly the verified provider ID token")
	}

	startResp := requestApp(t, app, jar, http.MethodGet, "/api/v1/github/oauth/start", "", nil)
	loc := startResp.Header.Get("Location")
	if startResp.StatusCode != http.StatusSeeOther || !strings.HasPrefix(loc, "https://github.com/login/oauth/authorize?") {
		t.Fatalf("github oauth start = %d location=%q body=%s", startResp.StatusCode, loc, readAll(t, startResp))
	}
	mu.Lock()
	state := startState
	mu.Unlock()
	if state == "" {
		t.Fatal("broker start did not receive state")
	}
	cbResp := requestApp(t, app, jar, http.MethodGet, "/api/v1/github/callback?code=probe-code&state="+url.QueryEscape(state), "", nil)
	if cbResp.StatusCode != http.StatusSeeOther || !strings.Contains(cbResp.Header.Get("Location"), "github=connected") {
		t.Fatalf("github callback = %d location=%q body=%s", cbResp.StatusCode, cbResp.Header.Get("Location"), readAll(t, cbResp))
	}
	discResp := requestApp(t, app, jar, http.MethodPost, "/api/v1/github/disconnect", `{}`, map[string]string{"Origin": desktopIssuer})
	if discResp.StatusCode != http.StatusOK {
		t.Fatalf("github disconnect = %d body=%s", discResp.StatusCode, readAll(t, discResp))
	}
	mu.Lock()
	headers := append([]string(nil), authHeaders...)
	mu.Unlock()
	if len(headers) != 3 {
		t.Fatalf("broker auth calls = %d, want start/redeem/revoke: %v", len(headers), headers)
	}
	for i, h := range headers {
		if h != "Bearer "+idToken {
			t.Fatalf("broker call %d Authorization did not carry the newly paired verified ID token", i)
		}
	}
}
