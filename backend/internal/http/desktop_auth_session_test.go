package httpapi_test

import (
	"context"
	"database/sql"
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

type githubTokenBlock struct {
	started     chan struct{}
	release     chan struct{}
	startedOnce sync.Once
	releaseOnce sync.Once
}

type desktopGitHubAtomicEnv struct {
	app        *fiber.App
	tokenCalls *atomic.Int32
	repo       *store.Repo
	sqlDB      *sql.DB
	ghService  *githubsvc.Service

	mu           sync.Mutex
	blocks       map[string]*githubTokenBlock
	profileBlock map[string]*githubTokenBlock
}

func (e *desktopGitHubAtomicEnv) blockToken(code string) (started <-chan struct{}, release func()) {
	block := &githubTokenBlock{started: make(chan struct{}), release: make(chan struct{})}
	e.mu.Lock()
	e.blocks[code] = block
	e.mu.Unlock()
	return block.started, func() {
		block.releaseOnce.Do(func() { close(block.release) })
	}
}

func (e *desktopGitHubAtomicEnv) blockProfile(code string) (started <-chan struct{}, release func()) {
	block := &githubTokenBlock{started: make(chan struct{}), release: make(chan struct{})}
	e.mu.Lock()
	e.profileBlock[code] = block
	e.mu.Unlock()
	return block.started, func() {
		block.releaseOnce.Do(func() { close(block.release) })
	}
}

func newDesktopGitHubAtomicEnv(t *testing.T, nexus *fakeNexus) *desktopGitHubAtomicEnv {
	t.Helper()
	env := &desktopGitHubAtomicEnv{
		tokenCalls:   &atomic.Int32{},
		blocks:       make(map[string]*githubTokenBlock),
		profileBlock: make(map[string]*githubTokenBlock),
	}
	ghSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/login/oauth/access_token":
			env.tokenCalls.Add(1)
			code := r.FormValue("code")
			env.mu.Lock()
			block := env.blocks[code]
			env.mu.Unlock()
			if block != nil {
				block.startedOnce.Do(func() { close(block.started) })
				<-block.release
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "gho_" + code, "expires_in": 3600})
		case "/user":
			code := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer gho_")
			env.mu.Lock()
			block := env.profileBlock[code]
			env.mu.Unlock()
			if block != nil {
				block.startedOnce.Do(func() { close(block.started) })
				<-block.release
			}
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
	if err := store.Migrate(db); err != nil {
		t.Fatal(err)
	}
	repo := store.NewRepo(db)
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	env.repo = repo
	env.sqlDB = sqlDB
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
	env.app = httpapi.New(svc, httpapi.Options{
		LoginLimit:  1000,
		OIDCRP:      rp,
		Projects:    projStore,
		Events:      bus,
		ProjectsDir: dir,
		GitHub:      ghService,
	})
	env.ghService = ghService
	return env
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

func runDesktopGitHubCallback(t *testing.T, app *fiber.App, browserJar cookieJar, code, state string) (int, string) {
	t.Helper()
	resp, body, err := desktopRequestNoFatal(
		app,
		browserJar,
		http.MethodGet,
		"/api/v1/github/callback?code="+url.QueryEscape(code)+"&state="+url.QueryEscape(state),
		"",
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	if resp == nil {
		t.Fatal("github callback returned no response")
	}
	return resp.StatusCode, body
}

func completeDesktopGitHubFlow(t *testing.T, env *desktopGitHubAtomicEnv, desktopJar cookieJar, code string) {
	t.Helper()
	handoffID, state, browserJar := startDesktopGitHubHandoff(t, env.app, desktopJar)
	status, body := runDesktopGitHubCallback(t, env.app, browserJar, code, state)
	if status != http.StatusOK || !strings.Contains(body, "GitHub connected") {
		t.Fatalf("github callback = %d %s", status, body)
	}
	poll := requestApp(t, env.app, desktopJar, http.MethodPost, "/api/v1/github/desktop/status", `{"handoffId":"`+handoffID+`"}`, map[string]string{"Origin": desktopIssuer})
	if poll.StatusCode != http.StatusOK || decodeJSON(t, readBody(poll))["status"] != "complete" {
		t.Fatalf("github desktop status did not complete")
	}
}

func TestDesktopGitHubCancelAndNewSessionGeneration(t *testing.T) {
	nexus := newFakeNexus(t)
	env := newDesktopGitHubAtomicEnv(t, nexus)
	app, tokenCalls := env.app, env.tokenCalls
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

func startBlockedGitHubCallback(t *testing.T, app *fiber.App, browserJar cookieJar, code, state string, started <-chan struct{}, release func()) <-chan string {
	t.Helper()
	result := make(chan string, 1)
	go func() {
		_, body, err := desktopRequestNoFatal(
			app,
			browserJar,
			http.MethodGet,
			"/api/v1/github/callback?code="+url.QueryEscape(code)+"&state="+url.QueryEscape(state),
			"",
			nil,
		)
		if err != nil {
			result <- "error:" + err.Error()
			return
		}
		result <- body
	}()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		release()
		t.Fatal("GitHub token exchange did not start")
	}
	return result
}

func TestDesktopGitHubCancellationDuringExchangeLeavesNoConnection(t *testing.T) {
	for _, mode := range []string{"cancel", "logout"} {
		t.Run(mode, func(t *testing.T) {
			nexus := newFakeNexus(t)
			env := newDesktopGitHubAtomicEnv(t, nexus)
			app, tokenCalls := env.app, env.tokenCalls
			desktopJar := cookieJar{}
			completeDesktopLogin(t, app, nexus, desktopJar)
			handoffID, state, browserJar := startDesktopGitHubHandoff(t, app, desktopJar)
			started, release := env.blockToken("gh-code")
			cbDone := startBlockedGitHubCallback(t, app, browserJar, "gh-code", state, started, release)

			if mode == "cancel" {
				cancel := requestApp(t, app, desktopJar, http.MethodPost, "/api/v1/github/desktop/cancel", `{"handoffId":"`+handoffID+`"}`, map[string]string{"Origin": desktopIssuer})
				if cancel.StatusCode != http.StatusOK || decodeJSON(t, readBody(cancel))["status"] != "cancelled" {
					release()
					t.Fatal("concurrent cancel was not accepted")
				}
			} else {
				logout := requestApp(t, app, desktopJar, http.MethodPost, "/api/v1/logout", `{}`, map[string]string{"Origin": desktopIssuer})
				if logout.StatusCode != http.StatusOK || decodeJSON(t, readBody(logout))["desktop"] != true {
					release()
					t.Fatal("concurrent desktop logout failed")
				}
			}
			release()
			body := <-cbDone
			if strings.Contains(body, "GitHub connected") {
				t.Fatalf("cancelled/logged-out callback reported success: %s", body)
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

func TestDesktopGitHubExistingConnectionPreservedOnCancelledReconnect(t *testing.T) {
	nexus := newFakeNexus(t)
	env := newDesktopGitHubAtomicEnv(t, nexus)
	app := env.app
	desktopJar := cookieJar{}
	completeDesktopLogin(t, app, nexus, desktopJar)
	completeDesktopGitHubFlow(t, env, desktopJar, "gh-seed")
	existing, err := env.repo.GetGitHubConnection(context.Background(), "desktop-user-7")
	if err != nil {
		t.Fatalf("seed GitHub connection: %v", err)
	}

	handoffID, state, browserJar := startDesktopGitHubHandoff(t, app, desktopJar)
	started, release := env.blockToken("gh-reconnect")
	cbDone := startBlockedGitHubCallback(t, app, browserJar, "gh-reconnect", state, started, release)
	cancel := requestApp(t, app, desktopJar, http.MethodPost, "/api/v1/github/desktop/cancel", `{"handoffId":"`+handoffID+`"}`, map[string]string{"Origin": desktopIssuer})
	if cancel.StatusCode != http.StatusOK {
		release()
		t.Fatalf("cancel reconnect = %d", cancel.StatusCode)
	}
	release()
	if body := <-cbDone; strings.Contains(body, "GitHub connected") {
		t.Fatalf("cancelled reconnect reported success: %s", body)
	}
	status := requestApp(t, app, desktopJar, http.MethodGet, "/api/v1/github/status", "", nil)
	if status.StatusCode != http.StatusOK || !strings.Contains(readAll(t, status), `"connected":true`) {
		t.Fatal("cancelled reconnect disconnected the pre-existing GitHub connection")
	}
	current, err := env.repo.GetGitHubConnection(context.Background(), "desktop-user-7")
	if err != nil {
		t.Fatalf("read preserved connection: %v", err)
	}
	if current.EncryptedAccessToken != existing.EncryptedAccessToken ||
		current.EncryptedRefreshToken != existing.EncryptedRefreshToken ||
		current.UpdatedAt != existing.UpdatedAt ||
		current.GitHubUserID != existing.GitHubUserID {
		t.Fatalf("cancelled reconnect modified the existing connection")
	}
}

func TestDesktopGitHubCompetingFlowsKeepSuccessfulConnection(t *testing.T) {
	nexus := newFakeNexus(t)
	env := newDesktopGitHubAtomicEnv(t, nexus)
	app := env.app
	desktopJar := cookieJar{}
	completeDesktopLogin(t, app, nexus, desktopJar)

	handoffA, stateA, browserA := startDesktopGitHubHandoff(t, app, desktopJar)
	handoffB, stateB, browserB := startDesktopGitHubHandoff(t, app, desktopJar)
	startedA, releaseA := env.blockToken("gh-flow-a")
	cbA := startBlockedGitHubCallback(t, app, browserA, "gh-flow-a", stateA, startedA, releaseA)

	statusB, bodyB := runDesktopGitHubCallback(t, app, browserB, "gh-flow-b", stateB)
	if statusB != http.StatusOK || !strings.Contains(bodyB, "GitHub connected") {
		releaseA()
		t.Fatalf("competing successful flow B = %d %s", statusB, bodyB)
	}
	pollB := requestApp(t, app, desktopJar, http.MethodPost, "/api/v1/github/desktop/status", `{"handoffId":"`+handoffB+`"}`, map[string]string{"Origin": desktopIssuer})
	if pollB.StatusCode != http.StatusOK || decodeJSON(t, readBody(pollB))["status"] != "complete" {
		releaseA()
		t.Fatal("competing flow B did not complete")
	}
	connB, err := env.repo.GetGitHubConnection(context.Background(), "desktop-user-7")
	if err != nil {
		releaseA()
		t.Fatalf("read flow B connection: %v", err)
	}

	cancelA := requestApp(t, app, desktopJar, http.MethodPost, "/api/v1/github/desktop/cancel", `{"handoffId":"`+handoffA+`"}`, map[string]string{"Origin": desktopIssuer})
	if cancelA.StatusCode != http.StatusOK {
		releaseA()
		t.Fatalf("cancel flow A = %d", cancelA.StatusCode)
	}
	releaseA()
	if bodyA := <-cbA; strings.Contains(bodyA, "GitHub connected") {
		t.Fatalf("cancelled flow A reported success: %s", bodyA)
	}
	current, err := env.repo.GetGitHubConnection(context.Background(), "desktop-user-7")
	if err != nil {
		t.Fatalf("read competition result connection: %v", err)
	}
	if current.EncryptedAccessToken != connB.EncryptedAccessToken ||
		current.EncryptedRefreshToken != connB.EncryptedRefreshToken ||
		current.UpdatedAt != connB.UpdatedAt ||
		current.GitHubUserID != connB.GitHubUserID {
		t.Fatalf("cancelled competing flow A overwrote or removed successful flow B")
	}
}

func TestDesktopGitHubCancellationAtPersistenceBoundaryPreservesConnection(t *testing.T) {
	nexus := newFakeNexus(t)
	env := newDesktopGitHubAtomicEnv(t, nexus)
	app := env.app
	desktopJar := cookieJar{}
	completeDesktopLogin(t, app, nexus, desktopJar)
	completeDesktopGitHubFlow(t, env, desktopJar, "gh-existing")
	existing, err := env.repo.GetGitHubConnection(context.Background(), "desktop-user-7")
	if err != nil {
		t.Fatalf("seed existing GitHub connection: %v", err)
	}

	handoffID, state, browserJar := startDesktopGitHubHandoff(t, app, desktopJar)
	// Block in GetAuthenticatedUser: token exchange has completed and the
	// callback is immediately before its serialized persistence gate.
	started, release := env.blockProfile("gh-boundary")
	cbDone := startBlockedGitHubCallback(t, app, browserJar, "gh-boundary", state, started, release)
	cancel := requestApp(t, app, desktopJar, http.MethodPost, "/api/v1/github/desktop/cancel", `{"handoffId":"`+handoffID+`"}`, map[string]string{"Origin": desktopIssuer})
	if cancel.StatusCode != http.StatusOK || decodeJSON(t, readBody(cancel))["status"] != "cancelled" {
		release()
		t.Fatalf("cancel at persistence boundary = %d", cancel.StatusCode)
	}
	release()
	if body := <-cbDone; strings.Contains(body, "GitHub connected") {
		t.Fatalf("cancelled pre-persistence callback reported success: %s", body)
	}
	current, err := env.repo.GetGitHubConnection(context.Background(), "desktop-user-7")
	if err != nil {
		t.Fatalf("read preserved existing connection: %v", err)
	}
	if current.EncryptedAccessToken != existing.EncryptedAccessToken ||
		current.EncryptedRefreshToken != existing.EncryptedRefreshToken ||
		current.UpdatedAt != existing.UpdatedAt ||
		current.GitHubUserID != existing.GitHubUserID {
		t.Fatalf("cancellation at persistence boundary modified the existing connection")
	}
	if tokenCalls := env.tokenCalls.Load(); tokenCalls != 2 {
		t.Fatalf("token exchange calls = %d, want seeded flow + boundary attempt", tokenCalls)
	}
}

func TestDesktopGitHubPersistenceFailureLeavesNoConnection(t *testing.T) {
	nexus := newFakeNexus(t)
	env := newDesktopGitHubAtomicEnv(t, nexus)
	app := env.app
	desktopJar := cookieJar{}
	completeDesktopLogin(t, app, nexus, desktopJar)

	handoffID, state, browserJar := startDesktopGitHubHandoff(t, app, desktopJar)
	started, release := env.blockToken("gh-fail")
	cbDone := startBlockedGitHubCallback(t, app, browserJar, "gh-fail", state, started, release)
	if _, err := env.sqlDB.Exec(`CREATE TRIGGER fail_gh_insert BEFORE INSERT ON git_hub_connections BEGIN SELECT RAISE(ABORT, 'forced persistence failure'); END;`); err != nil {
		release()
		t.Fatalf("install persistence failure trigger: %v", err)
	}
	release()
	body := <-cbDone
	if strings.Contains(body, "GitHub connected") {
		t.Fatalf("failed persistence callback reported success: %s", body)
	}
	poll := requestApp(t, app, desktopJar, http.MethodPost, "/api/v1/github/desktop/status", `{"handoffId":"`+handoffID+`"}`, map[string]string{"Origin": desktopIssuer})
	pollBody := decodeJSON(t, readBody(poll))
	if pollBody["status"] != "error" || pollBody["error"] != "oauth_failed" {
		t.Fatalf("failed persistence handoff status = %+v", pollBody)
	}
	status := requestApp(t, app, desktopJar, http.MethodGet, "/api/v1/github/status", "", nil)
	if status.StatusCode != http.StatusOK || strings.Contains(readAll(t, status), `"connected":true`) {
		t.Fatalf("persistence failure left a GitHub connection (status %d)", status.StatusCode)
	}
}
