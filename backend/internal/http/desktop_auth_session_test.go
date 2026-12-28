package httpapi_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/config"
	githubsvc "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/github"
	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/oidc"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/oidcclient"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
)

func newDesktopGitHubAuthEnv(t *testing.T, nexus *fakeNexus) (*fiber.App, *atomic.Int32) {
	t.Helper()
	app, tokenCalls, _, _ := newDesktopGitHubAuthEnvWithTokenGate(t, nexus)
	return app, tokenCalls
}

func newDesktopGitHubAuthEnvWithTokenGate(t *testing.T, nexus *fakeNexus) (*fiber.App, *atomic.Int32, chan struct{}, chan struct{}) {
	t.Helper()
	var tokenCalls atomic.Int32
	tokenStarted := make(chan struct{})
	tokenRelease := make(chan struct{})
	var gate sync.Once
	ghSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/login/oauth/access_token":
			tokenCalls.Add(1)
			gate.Do(func() { close(tokenStarted) })
			<-tokenRelease
			_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "gho_secret", "expires_in": 3600})
		case "/user":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": 4242, "login": "desktop-gh", "name": "Desktop GH"})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(ghSrv.Close)

	dir := t.TempDir()
	db, err := store.Open("sqlite", filepath.Join(dir, "gh-auth.db"))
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
	keys, err := oidc.LoadKeys(context.Background(), repo)
	if err != nil {
		t.Fatal(err)
	}
	rp, err := oidcclient.NewClient(oidcclient.Config{
		Issuer:       nexus.url + "/oidc",
		ClientID:     "workspace",
		RedirectURI:  desktopIssuer + "/api/v1/auth/callback",
		PublicOrigin: desktopIssuer,
	}, nexusHTTPClient())
	if err != nil {
		t.Fatal(err)
	}
	projStore, err := store.NewFileProjectStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	bus := studio.NewEventBus()
	t.Cleanup(bus.Close)
	srcSvc := sourcefiles.NewService(dir, bus)
	ghCfg := config.GitHubConfig{ClientID: "Iv1.desktop", ClientSecret: "desktop-secret", AppSlug: "mawam", CallbackURL: desktopIssuer + "/api/v1/github/callback"}
	provider := githubsvc.NewTestClient(ghCfg, ghSrv.URL, ghSrv.URL, nil)
	ghService := githubsvc.NewService(ghCfg, provider, repo, projStore, srcSvc, dir, keys.GitHubSealKey())
	svc := oidc.NewService(repo, keys, oidc.DefaultOptions(desktopIssuer))
	app := httpapi.New(svc, httpapi.Options{
		LoginLimit:  1000,
		OIDCRP:      rp,
		Projects:    projStore,
		Events:      bus,
		ProjectsDir: dir,
		GitHub:      ghService,
	})
	return app, &tokenCalls, tokenStarted, tokenRelease
}

func completeDesktopLogin(t *testing.T, app *fiber.App, nexus *fakeNexus, desktopJar cookieJar) {
	t.Helper()
	txID, browserURL := startDesktopLogin(t, app, desktopJar, "/projects")
	cb := browserAuthorizeAndCallback(t, app, nexus, cookieJar{}, browserURL, "")
	if cb.StatusCode != http.StatusOK {
		t.Fatalf("desktop browser callback = %d", cb.StatusCode)
	}
	status := requestApp(t, app, desktopJar, http.MethodPost, "/api/v1/auth/desktop/status", `{"transactionId":"`+txID+`"}`, map[string]string{"Origin": desktopIssuer})
	if status.StatusCode != http.StatusOK || decodeJSON(t, readBody(status))["status"] != "complete" {
		t.Fatalf("desktop login completion failed")
	}
}

func startDesktopGitHubHandoff(t *testing.T, app *fiber.App, desktopJar cookieJar) (handoffID, state string, browserJar cookieJar) {
	t.Helper()
	start := requestApp(t, app, desktopJar, http.MethodPost, "/api/v1/github/desktop/start", `{"returnTo":"/projects"}`, map[string]string{"Origin": desktopIssuer})
	if start.StatusCode != http.StatusOK {
		t.Fatalf("github desktop start = %d: %s", start.StatusCode, readAll(t, start))
	}
	body := decodeJSON(t, readAll(t, start))
	handoffID, _ = body["handoffId"].(string)
	browserURL, _ := body["browserUrl"].(string)
	u, err := url.Parse(browserURL)
	if err != nil || len(handoffID) != 64 {
		t.Fatalf("unexpected github desktop start: %+v", body)
	}
	browserJar = cookieJar{}
	authResp := requestApp(t, app, browserJar, http.MethodGet, u.RequestURI(), "", nil)
	if authResp.StatusCode != http.StatusSeeOther {
		t.Fatalf("github desktop authorize = %d", authResp.StatusCode)
	}
	loc, err := url.Parse(authResp.Header.Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	state = loc.Query().Get("state")
	if state == "" || loc.Query().Get("code_challenge_method") != "S256" {
		t.Fatalf("unexpected github authorize redirect: %s", loc)
	}
	return handoffID, state, browserJar
}

func TestDesktopLogoutBeforeCallbackCancelsAndHidesLogoutURL(t *testing.T) {
	nexus := newFakeNexus(t)
	app := newDesktopHTTPEnv(t, nexus, httpapi.Options{})

	// Logout while an external-browser transaction is pending cancels it.
	desktopJar := cookieJar{}
	txID, browserURL := startDesktopLogin(t, app, desktopJar, "/projects")
	browserJar := cookieJar{}
	u, _ := url.Parse(browserURL)
	authResp := requestApp(t, app, browserJar, http.MethodGet, u.RequestURI(), "", nil)
	state := nexus.recordAuthorize(t, authResp)
	logoutPending := requestApp(t, app, desktopJar, http.MethodPost, "/api/v1/logout", `{}`, map[string]string{"Origin": desktopIssuer})
	pendingBody := readAll(t, logoutPending)
	if logoutPending.StatusCode != http.StatusOK || strings.Contains(pendingBody, "end_session_url") || strings.Contains(pendingBody, "id_token") {
		t.Fatalf("desktop logout response exposed provider logout material: %d %s", logoutPending.StatusCode, pendingBody)
	}
	callback := requestApp(t, app, browserJar, http.MethodGet, "/api/v1/auth/callback?code=code-1&state="+url.QueryEscape(state), "", nil)
	cbBody := readAll(t, callback)
	if callback.StatusCode != http.StatusBadRequest || strings.Contains(cbBody, "Signed in") {
		t.Fatalf("callback after logout completed sign-in: %d %s", callback.StatusCode, cbBody)
	}
	for _, c := range callback.Cookies() {
		if c.Name == "mawam_sso_session" && c.Value != "" {
			t.Fatal("callback after logout issued a desktop session cookie")
		}
	}
	afterLogout := requestApp(t, app, desktopJar, http.MethodPost, "/api/v1/auth/desktop/status", `{"transactionId":"`+txID+`"}`, map[string]string{"Origin": desktopIssuer})
	if afterLogout.StatusCode == http.StatusOK && decodeJSON(t, readBody(afterLogout))["status"] == "complete" {
		t.Fatal("transaction pending at logout reauthenticated the desktop")
	}
	if me := requestApp(t, app, desktopJar, http.MethodGet, "/api/v1/me", "", nil); me.StatusCode != http.StatusUnauthorized {
		t.Fatalf("desktop /me after logout = %d, want 401", me.StatusCode)
	}

	// Logout of an authenticated desktop session clears cookies and never
	// returns an id_token_hint-bearing end_session_url to desktop JavaScript.
	desktopJar2 := cookieJar{}
	completeDesktopLogin(t, app, nexus, desktopJar2)
	if me := requestApp(t, app, desktopJar2, http.MethodGet, "/api/v1/me", "", nil); me.StatusCode != http.StatusOK {
		t.Fatalf("desktop /me before logout = %d", me.StatusCode)
	}
	logout := requestApp(t, app, desktopJar2, http.MethodPost, "/api/v1/logout", `{}`, map[string]string{"Origin": desktopIssuer})
	body := decodeJSON(t, readAll(t, logout))
	if logout.StatusCode != http.StatusOK || body["desktop"] != true {
		t.Fatalf("desktop logout = %d %+v", logout.StatusCode, body)
	}
	if _, ok := body["end_session_url"]; ok {
		t.Fatalf("desktop logout exposed end_session_url: %+v", body)
	}
	if me := requestApp(t, app, desktopJar2, http.MethodGet, "/api/v1/me", "", nil); me.StatusCode != http.StatusUnauthorized {
		t.Fatalf("desktop /me after logout = %d, want 401", me.StatusCode)
	}
}

func TestDesktopGitHubCancelAndNewSessionGeneration(t *testing.T) {
	nexus := newFakeNexus(t)
	app, tokenCalls := newDesktopGitHubAuthEnv(t, nexus)
	desktopJar := cookieJar{}
	completeDesktopLogin(t, app, nexus, desktopJar)

	// Cancellation wins before the browser callback: no token exchange or connection.
	handoffID, state, browserJar := startDesktopGitHubHandoff(t, app, desktopJar)
	cancel := requestApp(t, app, desktopJar, http.MethodPost, "/api/v1/github/desktop/cancel", `{"handoffId":"`+handoffID+`"}`, map[string]string{"Origin": desktopIssuer})
	if cancel.StatusCode != http.StatusOK || decodeJSON(t, readBody(cancel))["status"] != "cancelled" {
		t.Fatalf("github cancel failed")
	}
	callback := requestApp(t, app, browserJar, http.MethodGet, "/api/v1/github/callback?code=gh-code&state="+url.QueryEscape(state), "", nil)
	if callback.StatusCode != http.StatusBadRequest || !strings.Contains(readAll(t, callback), "expired") {
		t.Fatalf("cancelled github handoff callback = %d", callback.StatusCode)
	}
	if tokenCalls.Load() != 0 {
		t.Fatalf("cancelled handoff reached GitHub token exchange %d times", tokenCalls.Load())
	}
	status := requestApp(t, app, desktopJar, http.MethodGet, "/api/v1/github/status", "", nil)
	if strings.Contains(readAll(t, status), `"connected":true`) {
		t.Fatal("cancelled handoff created a GitHub connection")
	}

	// A same-user new desktop login rotates generation/session hash and invalidates
	// an already-authorized handoff before its callback can persist a connection.
	handoff2, state2, browserJar2 := startDesktopGitHubHandoff(t, app, desktopJar)
	completeDesktopLogin(t, app, nexus, desktopJar)
	oldStatus := requestApp(t, app, desktopJar, http.MethodPost, "/api/v1/github/desktop/status", `{"handoffId":"`+handoff2+`"}`, map[string]string{"Origin": desktopIssuer})
	if oldStatus.StatusCode != http.StatusForbidden {
		t.Fatalf("old handoff status after new session = %d, want 403", oldStatus.StatusCode)
	}
	oldCallback := requestApp(t, app, browserJar2, http.MethodGet, "/api/v1/github/callback?code=gh-code-2&state="+url.QueryEscape(state2), "", nil)
	if oldCallback.StatusCode != http.StatusOK || !strings.Contains(readAll(t, oldCallback), "not completed") {
		t.Fatalf("old handoff callback after new session = %d", oldCallback.StatusCode)
	}
	if tokenCalls.Load() != 0 {
		t.Fatalf("stale-session handoff reached GitHub token exchange %d times", tokenCalls.Load())
	}
	status2 := requestApp(t, app, desktopJar, http.MethodGet, "/api/v1/github/status", "", nil)
	if strings.Contains(readAll(t, status2), `"connected":true`) {
		t.Fatal("stale-session handoff created a GitHub connection")
	}
}

func desktopRequestNoFatal(app *fiber.App, jar cookieJar, method, path, body string, hdr map[string]string) (*http.Response, string, error) {
	var r io.Reader
	if body != "" {
		r = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, r)
	req.Host = "localhost"
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	if jar != nil {
		jar.apply(req)
	}
	resp, err := app.Test(req, -1)
	if err != nil {
		return nil, "", err
	}
	raw, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	return resp, string(raw), err
}

func TestDesktopGitHubCancellationDuringExchangeLeavesNoConnection(t *testing.T) {
	for _, mode := range []string{"cancel", "logout"} {
		t.Run(mode, func(t *testing.T) {
			nexus := newFakeNexus(t)
			app, tokenCalls, tokenStarted, tokenRelease := newDesktopGitHubAuthEnvWithTokenGate(t, nexus)
			desktopJar := cookieJar{}
			completeDesktopLogin(t, app, nexus, desktopJar)
			handoffID, state, browserJar := startDesktopGitHubHandoff(t, app, desktopJar)

			type cbResult struct {
				status int
				body   string
				err    error
			}
			cbDone := make(chan cbResult, 1)
			go func() {
				resp, body, err := desktopRequestNoFatal(
					app,
					browserJar,
					http.MethodGet,
					"/api/v1/github/callback?code=gh-code&state="+url.QueryEscape(state),
					"",
					nil,
				)
				if resp == nil {
					cbDone <- cbResult{err: err}
					return
				}
				cbDone <- cbResult{status: resp.StatusCode, body: body, err: err}
			}()
			select {
			case <-tokenStarted:
			case <-time.After(5 * time.Second):
				close(tokenRelease)
				t.Fatal("GitHub token exchange did not start")
			}

			if mode == "cancel" {
				cancel := requestApp(t, app, desktopJar, http.MethodPost, "/api/v1/github/desktop/cancel", `{"handoffId":"`+handoffID+`"}`, map[string]string{"Origin": desktopIssuer})
				if cancel.StatusCode != http.StatusOK || decodeJSON(t, readBody(cancel))["status"] != "cancelled" {
					close(tokenRelease)
					t.Fatal("concurrent cancel was not accepted")
				}
			} else {
				logout := requestApp(t, app, desktopJar, http.MethodPost, "/api/v1/logout", `{}`, map[string]string{"Origin": desktopIssuer})
				if logout.StatusCode != http.StatusOK || decodeJSON(t, readBody(logout))["desktop"] != true {
					close(tokenRelease)
					t.Fatal("concurrent desktop logout failed")
				}
			}
			close(tokenRelease)
			result := <-cbDone
			if result.err != nil {
				t.Fatal(result.err)
			}
			if result.status == http.StatusOK && strings.Contains(result.body, "GitHub connected") {
				t.Fatalf("cancelled/logged-out callback reported success: %s", result.body)
			}
			if tokenCalls.Load() != 1 {
				t.Fatalf("token exchange calls = %d, want 1", tokenCalls.Load())
			}
			if mode == "logout" {
				completeDesktopLogin(t, app, nexus, desktopJar)
			}
			status := requestApp(t, app, desktopJar, http.MethodGet, "/api/v1/github/status", "", nil)
			if status.StatusCode != http.StatusOK || strings.Contains(readAll(t, status), `"connected":true`) {
				t.Fatalf("cancelled/logged-out handoff left GitHub connection (status %d)", status.StatusCode)
			}
		})
	}
}
