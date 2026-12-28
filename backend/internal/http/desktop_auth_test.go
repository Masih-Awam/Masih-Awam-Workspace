package httpapi_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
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

const desktopIssuer = "http://localhost:8787"

type cookieJar map[string]string

func (j cookieJar) apply(req *http.Request) {
	for name, value := range j {
		req.AddCookie(&http.Cookie{Name: name, Value: value})
	}
}

func (j cookieJar) absorb(resp *http.Response) {
	for _, c := range resp.Cookies() {
		if c.Value == "" || c.MaxAge < 0 {
			delete(j, c.Name)
		} else {
			j[c.Name] = c.Value
		}
	}
}

func requestApp(t *testing.T, app *fiber.App, jar cookieJar, method, path, body string, hdr map[string]string) *http.Response {
	t.Helper()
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
		t.Fatal(err)
	}
	if jar != nil {
		jar.absorb(resp)
	}
	return resp
}

func readAll(t *testing.T, resp *http.Response) string {
	t.Helper()
	defer func() { _ = resp.Body.Close() }()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func decodeJSON(t *testing.T, raw string) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		t.Fatalf("decode JSON %q: %v", raw, err)
	}
	return out
}

type fakeNexus struct {
	priv        *rsa.PrivateKey
	url         string
	mu          sync.Mutex
	activeNonce string
	denyNext    bool
}

func newFakeNexus(t *testing.T) *fakeNexus {
	t.Helper()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeNexus{priv: priv}
	const kid = "desktop-k1"
	mux := http.NewServeMux()
	mux.HandleFunc("/oidc/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(oidcclient.DiscoveryDoc{
			Issuer:                f.url + "/oidc",
			AuthorizationEndpoint: f.url + "/oidc/authorize",
			TokenEndpoint:         f.url + "/oidc/token",
			JWKSURI:               f.url + "/oidc/jwks",
			EndSessionEndpoint:    f.url + "/oidc/session/end",
		})
	})
	mux.HandleFunc("/oidc/jwks", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]any{{
			"kty": "RSA", "kid": kid, "use": "sig", "alg": "RS256",
			"n": base64.RawURLEncoding.EncodeToString(priv.N.Bytes()),
			"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(priv.E)).Bytes()),
		}}})
	})
	mux.HandleFunc("/oidc/token", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		nonce := f.activeNonce
		f.mu.Unlock()
		idTok := signSSOJWT(t, priv, kid, map[string]any{
			"iss": f.url + "/oidc", "sub": "desktop-user-7", "aud": "workspace",
			"exp": time.Now().Add(time.Hour).Unix(), "nonce": nonce,
			"name": "Desktop User", "email": "desktop@example.com",
		})
		_ = json.NewEncoder(w).Encode(map[string]string{"access_token": "desktop-at", "id_token": idTok})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	f.url = srv.URL
	return f
}

func (f *fakeNexus) recordAuthorize(t *testing.T, resp *http.Response) (state string) {
	t.Helper()
	loc, err := url.Parse(resp.Header.Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	state = loc.Query().Get("state")
	nonce := loc.Query().Get("nonce")
	if state == "" || nonce == "" || loc.Query().Get("code_challenge_method") != "S256" {
		t.Fatalf("unexpected authorize redirect: %s", loc)
	}
	f.mu.Lock()
	f.activeNonce = nonce
	f.mu.Unlock()
	return state
}

func newDesktopHTTPEnv(t *testing.T, nexus *fakeNexus, extra httpapi.Options) *fiber.App {
	t.Helper()
	ctx := context.Background()
	db, err := store.Open("sqlite", filepath.Join(t.TempDir(), "desktop.db"))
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
	rp, err := oidcclient.NewClient(oidcclient.Config{
		Issuer:       nexus.url + "/oidc",
		ClientID:     "workspace",
		RedirectURI:  desktopIssuer + "/api/v1/auth/callback",
		PublicOrigin: desktopIssuer,
	}, nexusHTTPClient())
	if err != nil {
		t.Fatal(err)
	}
	if extra.LoginLimit == 0 {
		extra.LoginLimit = 1000
	}
	extra.OIDCRP = rp
	svc := oidc.NewService(repo, keys, oidc.DefaultOptions(desktopIssuer))
	return httpapi.New(svc, extra)
}

func nexusHTTPClient() *http.Client { return &http.Client{Timeout: 5 * time.Second} }

func startDesktopLogin(t *testing.T, app *fiber.App, desktopJar cookieJar, returnTo string) (txID, browserURL string) {
	t.Helper()
	resp := requestApp(t, app, desktopJar, http.MethodPost, "/api/v1/auth/desktop/start", `{"returnTo":"`+returnTo+`"}`, map[string]string{"Origin": desktopIssuer})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("desktop start = %d: %s", resp.StatusCode, readAll(t, resp))
	}
	body := decodeJSON(t, readAll(t, resp))
	txID, _ = body["transactionId"].(string)
	browserURL, _ = body["browserUrl"].(string)
	if len(txID) != 64 || !strings.HasPrefix(browserURL, desktopIssuer+"/api/v1/auth/desktop/authorize?tx=") {
		t.Fatalf("unexpected desktop start response: %+v", body)
	}
	return txID, browserURL
}

func browserAuthorizeAndCallback(t *testing.T, app *fiber.App, nexus *fakeNexus, browserJar cookieJar, browserURL, suffix string) *http.Response {
	t.Helper()
	u, err := url.Parse(browserURL)
	if err != nil {
		t.Fatal(err)
	}
	authResp := requestApp(t, app, browserJar, http.MethodGet, u.RequestURI(), "", nil)
	if authResp.StatusCode != http.StatusSeeOther {
		t.Fatalf("desktop authorize = %d: %s", authResp.StatusCode, readAll(t, authResp))
	}
	state := nexus.recordAuthorize(t, authResp)
	if authResp.Header.Get("Location") == "" {
		t.Fatal("missing provider redirect")
	}
	return requestApp(t, app, browserJar, http.MethodGet, "/api/v1/auth/callback?code=code-1&state="+url.QueryEscape(state)+suffix, "", nil)
}

func TestDesktopAuthExternalBrowserHandoffPositiveAndNegative(t *testing.T) {
	nexus := newFakeNexus(t)
	app := newDesktopHTTPEnv(t, nexus, httpapi.Options{})
	desktopJar := cookieJar{}
	browserJar := cookieJar{}

	// Cross-origin and non-JSON starts are refused.
	badOrigin := requestApp(t, app, cookieJar{}, http.MethodPost, "/api/v1/auth/desktop/start", `{}`, map[string]string{"Origin": "https://evil.example"})
	if badOrigin.StatusCode != http.StatusForbidden {
		t.Fatalf("cross-origin desktop start = %d, want 403", badOrigin.StatusCode)
	}
	wrongType := requestApp(t, app, cookieJar{}, http.MethodPost, "/api/v1/auth/desktop/start", `{}`, map[string]string{"Content-Type": "text/plain", "Origin": desktopIssuer})
	if wrongType.StatusCode != http.StatusUnsupportedMediaType {
		t.Fatalf("non-JSON desktop start = %d, want 415", wrongType.StatusCode)
	}

	txID, browserURL := startDesktopLogin(t, app, desktopJar, "/projects/p1?tab=data")
	if desktopJar["mawam_desktop_instance"] == "" {
		t.Fatal("desktop start must issue an HttpOnly desktop instance cookie")
	}
	// Nothing is authenticated before the browser callback.
	statusResp := requestApp(t, app, desktopJar, http.MethodPost, "/api/v1/auth/desktop/status", `{"transactionId":"`+txID+`"}`, map[string]string{"Origin": desktopIssuer})
	statusRaw := readAll(t, statusResp)
	if statusRaw == "" || statusResp.StatusCode != 200 {
		t.Fatalf("pending status = %d %q", statusResp.StatusCode, statusRaw)
	}
	if got := decodeJSON(t, statusRaw)["status"]; got != "pending" {
		t.Fatalf("pending status = %v", got)
	}

	cb := browserAuthorizeAndCallback(t, app, nexus, browserJar, browserURL, "")
	if cb.StatusCode != http.StatusOK || !strings.Contains(readAll(t, cb), "close this browser tab") {
		t.Fatalf("browser callback = %d", cb.StatusCode)
	}
	for _, c := range cb.Cookies() {
		if c.Name == "mawam_sso_session" {
			t.Fatal("browser callback must not issue a Workspace session cookie to the system browser")
		}
	}

	// Wrong desktop instance cannot consume the proof.
	wrongJar := cookieJar{}
	requestApp(t, app, wrongJar, http.MethodPost, "/api/v1/auth/desktop/start", `{}`, map[string]string{"Origin": desktopIssuer})
	wrongStatus := requestApp(t, app, wrongJar, http.MethodPost, "/api/v1/auth/desktop/status", `{"transactionId":"`+txID+`"}`, map[string]string{"Origin": desktopIssuer})
	if wrongStatus.StatusCode != http.StatusForbidden {
		t.Fatalf("wrong-instance status = %d, want 403", wrongStatus.StatusCode)
	}
	// Atomic single consumption delivers a fresh HttpOnly session cookie.
	complete := requestApp(t, app, desktopJar, http.MethodPost, "/api/v1/auth/desktop/status", `{"transactionId":"`+txID+`"}`, map[string]string{"Origin": desktopIssuer})
	completeRaw := readAll(t, complete)
	if complete.StatusCode != http.StatusOK || decodeJSON(t, completeRaw)["status"] != "complete" {
		t.Fatalf("complete status = %d %s", complete.StatusCode, completeRaw)
	}
	if strings.Contains(completeRaw, "id_token") || strings.Contains(completeRaw, "desktop-at") || strings.Contains(completeRaw, "eyJ") {
		t.Fatalf("completion response leaked token material: %s", completeRaw)
	}
	var issued *http.Cookie
	for _, c := range complete.Cookies() {
		if c.Name == "mawam_sso_session" {
			issued = c
		}
	}
	if issued == nil || !issued.HttpOnly || issued.Value == "" {
		t.Fatal("completion must issue a fresh HttpOnly mawam_sso_session cookie")
	}
	me := requestApp(t, app, desktopJar, http.MethodGet, "/api/v1/me", "", nil)
	if me.StatusCode != http.StatusOK || !strings.Contains(readAll(t, me), "desktop@example.com") {
		t.Fatalf("/me after desktop completion = %d", me.StatusCode)
	}
	// Logout clears the issued WebView session and rotates access off.
	logout := requestApp(t, app, desktopJar, http.MethodPost, "/api/v1/logout", `{}`, map[string]string{"Origin": desktopIssuer})
	if logout.StatusCode != http.StatusOK {
		t.Fatalf("desktop logout = %d", logout.StatusCode)
	}
	afterLogout := requestApp(t, app, desktopJar, http.MethodGet, "/api/v1/me", "", nil)
	if afterLogout.StatusCode != http.StatusUnauthorized {
		t.Fatalf("desktop /me after logout = %d, want 401", afterLogout.StatusCode)
	}
	// Replaying the proof fails and cannot issue another session cookie.
	replay := requestApp(t, app, desktopJar, http.MethodPost, "/api/v1/auth/desktop/status", `{"transactionId":"`+txID+`"}`, map[string]string{"Origin": desktopIssuer})
	if replay.StatusCode == http.StatusOK && decodeJSON(t, readBody(replay))["status"] == "complete" {
		t.Fatalf("replayed proof was accepted")
	}
	if replay.StatusCode != http.StatusOK && replay.StatusCode != http.StatusForbidden {
		t.Fatalf("unexpected replay status %d", replay.StatusCode)
	}
	for _, c := range replay.Cookies() {
		if c.Name == "mawam_sso_session" {
			t.Fatal("replayed proof issued a session cookie")
		}
	}

	// Concurrent independent flows stay isolated; cancelling one doesn't affect the other.
	txA, urlA := startDesktopLogin(t, app, desktopJar, "/projects")
	txB, urlB := startDesktopLogin(t, app, desktopJar, "/projects")
	if txA == txB || urlA == urlB {
		t.Fatal("concurrent desktop flows must use distinct high-entropy transactions")
	}
	cancel := requestApp(t, app, desktopJar, http.MethodPost, "/api/v1/auth/desktop/cancel", `{"transactionId":"`+txA+`"}`, map[string]string{"Origin": desktopIssuer})
	if cancel.StatusCode != http.StatusOK {
		t.Fatalf("cancel = %d", cancel.StatusCode)
	}
	cancelledStatus := requestApp(t, app, desktopJar, http.MethodPost, "/api/v1/auth/desktop/status", `{"transactionId":"`+txA+`"}`, map[string]string{"Origin": desktopIssuer})
	if decodeJSON(t, readBody(cancelledStatus))["status"] != "cancelled" {
		t.Fatalf("cancelled flow status unexpected")
	}
	// Cancelled flow cannot start a provider authorization or complete.
	uA, _ := url.Parse(urlA)
	cancelBrowser := requestApp(t, app, cookieJar{}, http.MethodGet, uA.RequestURI(), "", nil)
	if cancelBrowser.StatusCode != http.StatusBadRequest {
		t.Fatalf("cancelled flow authorize = %d, want 400", cancelBrowser.StatusCode)
	}
	// Flow B still completes independently.
	cbB := browserAuthorizeAndCallback(t, app, nexus, cookieJar{}, urlB, "")
	if cbB.StatusCode != http.StatusOK {
		t.Fatalf("flow B callback = %d", cbB.StatusCode)
	}
	statusB := requestApp(t, app, desktopJar, http.MethodPost, "/api/v1/auth/desktop/status", `{"transactionId":"`+txB+`"}`, map[string]string{"Origin": desktopIssuer})
	if decodeJSON(t, readBody(statusB))["status"] != "complete" {
		t.Fatalf("flow B status did not complete")
	}
}

func TestDesktopSessionAloneAfterLogoutRejected(t *testing.T) {
	nexus := newFakeNexus(t)
	app := newDesktopHTTPEnv(t, nexus, httpapi.Options{})
	desktopJar := cookieJar{}
	completeDesktopLogin(t, app, nexus, desktopJar)
	oldSSO := desktopJar["mawam_sso_session"]
	oldDesktop := desktopJar["mawam_desktop_instance"]
	ssoOnly := cookieJar{"mawam_sso_session": oldSSO}
	if me := requestApp(t, app, ssoOnly, http.MethodGet, "/api/v1/me", "", nil); me.StatusCode != http.StatusOK {
		t.Fatalf("active desktop sealed session alone /me = %d", me.StatusCode)
	}
	malformed := cookieJar{"mawam_sso_session": oldSSO, "mawam_desktop_instance": "malformed"}
	if me := requestApp(t, app, malformed, http.MethodGet, "/api/v1/me", "", nil); me.StatusCode != http.StatusUnauthorized {
		t.Fatalf("malformed desktop companion /me = %d, want 401", me.StatusCode)
	}
	logout := requestApp(t, app, desktopJar, http.MethodPost, "/api/v1/logout", `{}`, map[string]string{"Origin": desktopIssuer})
	if logout.StatusCode != http.StatusOK || decodeJSON(t, readAll(t, logout))["desktop"] != true {
		t.Fatalf("desktop logout = %d", logout.StatusCode)
	}
	for name, jar := range map[string]cookieJar{
		"desktop session alone":              {"mawam_sso_session": oldSSO},
		"desktop session + old instance":     {"mawam_sso_session": oldSSO, "mawam_desktop_instance": oldDesktop},
		"desktop session + malformed cookie": {"mawam_sso_session": oldSSO, "mawam_desktop_instance": "malformed"},
	} {
		if me := requestApp(t, app, jar, http.MethodGet, "/api/v1/me", "", nil); me.StatusCode != http.StatusUnauthorized {
			t.Fatalf("%s /me after logout = %d, want 401", name, me.StatusCode)
		}
	}
}

func TestDesktopAuthRejectedCallbackAndProviderDenial(t *testing.T) {
	nexus := newFakeNexus(t)
	app := newDesktopHTTPEnv(t, nexus, httpapi.Options{})
	desktopJar := cookieJar{}

	// Bad state callback.
	txID, browserURL := startDesktopLogin(t, app, desktopJar, "/projects")
	u, _ := url.Parse(browserURL)
	browserJar := cookieJar{}
	authResp := requestApp(t, app, browserJar, http.MethodGet, u.RequestURI(), "", nil)
	_ = nexus.recordAuthorize(t, authResp)
	bad := requestApp(t, app, browserJar, http.MethodGet, "/api/v1/auth/callback?code=x&state=wrong", "", nil)
	if bad.StatusCode != http.StatusOK || !strings.Contains(readAll(t, bad), "Return to the Masih Awam Workspace desktop window") {
		t.Fatalf("bad state callback = %d", bad.StatusCode)
	}
	status := requestApp(t, app, desktopJar, http.MethodPost, "/api/v1/auth/desktop/status", `{"transactionId":"`+txID+`"}`, map[string]string{"Origin": desktopIssuer})
	body := decodeJSON(t, readBody(status))
	if body["status"] != "error" || body["error"] != "invalid_state" {
		t.Fatalf("bad state desktop status = %+v", body)
	}

	// Provider denial with valid state.
	txID2, browserURL2 := startDesktopLogin(t, app, desktopJar, "/projects")
	u2, _ := url.Parse(browserURL2)
	browserJar2 := cookieJar{}
	authResp2 := requestApp(t, app, browserJar2, http.MethodGet, u2.RequestURI(), "", nil)
	state2 := nexus.recordAuthorize(t, authResp2)
	denied := requestApp(t, app, browserJar2, http.MethodGet, "/api/v1/auth/callback?error=access_denied&state="+url.QueryEscape(state2), "", nil)
	if denied.StatusCode != http.StatusOK {
		t.Fatalf("denied callback = %d", denied.StatusCode)
	}
	status2 := requestApp(t, app, desktopJar, http.MethodPost, "/api/v1/auth/desktop/status", `{"transactionId":"`+txID2+`"}`, map[string]string{"Origin": desktopIssuer})
	if body := decodeJSON(t, readBody(status2)); body["status"] != "error" || body["error"] != "access_denied" {
		t.Fatalf("denied desktop status = %+v", body)
	}

	// Missing code callback.
	txID3, browserURL3 := startDesktopLogin(t, app, desktopJar, "/projects")
	u3, _ := url.Parse(browserURL3)
	browserJar3 := cookieJar{}
	authResp3 := requestApp(t, app, browserJar3, http.MethodGet, u3.RequestURI(), "", nil)
	state3 := nexus.recordAuthorize(t, authResp3)
	missing := requestApp(t, app, browserJar3, http.MethodGet, "/api/v1/auth/callback?state="+url.QueryEscape(state3), "", nil)
	if missing.StatusCode != http.StatusOK {
		t.Fatalf("missing code callback = %d", missing.StatusCode)
	}
	status3 := requestApp(t, app, desktopJar, http.MethodPost, "/api/v1/auth/desktop/status", `{"transactionId":"`+txID3+`"}`, map[string]string{"Origin": desktopIssuer})
	if body := decodeJSON(t, readBody(status3)); body["status"] != "error" || body["error"] != "missing_code" {
		t.Fatalf("missing code desktop status = %+v", body)
	}
}

func TestDesktopAuthRequiresLoopbackOrigin(t *testing.T) {
	nexus := newFakeNexus(t)
	db, err := store.Open("sqlite", filepath.Join(t.TempDir(), "remote.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	_ = store.Migrate(db)
	repo := store.NewRepo(db)
	keys, _ := oidc.LoadKeys(context.Background(), repo)
	svc := oidc.NewService(repo, keys, oidc.DefaultOptions(issuer))
	_ = nexus
	app := httpapi.New(svc, httpapi.Options{LoginLimit: 1000})
	resp := requestApp(t, app, cookieJar{}, http.MethodPost, "/api/v1/auth/desktop/start", `{}`, map[string]string{"Origin": issuer})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("non-loopback desktop start = %d, want 400", resp.StatusCode)
	}
}

func TestDesktopGitHubOAuthHandoff(t *testing.T) {
	ghSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/login/oauth/access_token":
			_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "gho_secret", "expires_in": 3600})
		case "/user":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": 4242, "login": "desktop-gh", "name": "Desktop GH"})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ghSrv.Close()

	dir := t.TempDir()
	db, err := store.Open("sqlite", filepath.Join(dir, "gh.db"))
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
	projStore, err := store.NewFileProjectStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	bus := studio.NewEventBus()
	defer bus.Close()
	srcSvc := sourcefiles.NewService(dir, bus)
	ghCfg := config.GitHubConfig{ClientID: "Iv1.desktop", ClientSecret: "desktop-secret", AppSlug: "mawam", CallbackURL: desktopIssuer + "/api/v1/github/callback"}
	provider := githubsvc.NewTestClient(ghCfg, ghSrv.URL, ghSrv.URL, nil)
	ghService := githubsvc.NewService(ghCfg, provider, repo, projStore, srcSvc, dir, keys.GitHubSealKey())
	svc := oidc.NewService(repo, keys, oidc.DefaultOptions(desktopIssuer))
	nexus := newFakeNexus(t)
	rp, err := oidcclient.NewClient(oidcclient.Config{
		Issuer:       nexus.url + "/oidc",
		ClientID:     "workspace",
		RedirectURI:  desktopIssuer + "/api/v1/auth/callback",
		PublicOrigin: desktopIssuer,
	}, nexusHTTPClient())
	if err != nil {
		t.Fatal(err)
	}
	app := httpapi.New(svc, httpapi.Options{LoginLimit: 1000, Projects: projStore, Events: bus, ProjectsDir: dir, GitHub: ghService, OIDCRP: rp})
	desktopJar := cookieJar{}
	completeDesktopLogin(t, app, nexus, desktopJar)

	startResp := requestApp(t, app, desktopJar, http.MethodPost, "/api/v1/github/desktop/start", `{"returnTo":"/projects"}`, map[string]string{"Origin": desktopIssuer})
	if startResp.StatusCode != http.StatusOK {
		t.Fatalf("github desktop start = %d: %s", startResp.StatusCode, readAll(t, startResp))
	}
	startBody := decodeJSON(t, readAll(t, startResp))
	handoffID, _ := startBody["handoffId"].(string)
	browserURL, _ := startBody["browserUrl"].(string)
	if len(handoffID) != 64 || !strings.HasPrefix(browserURL, desktopIssuer+"/api/v1/github/desktop/authorize?handoff=") {
		t.Fatalf("unexpected github desktop start: %+v", startBody)
	}
	if desktopJar["mawam_desktop_instance"] == "" {
		t.Fatal("github desktop start must use the authenticated desktop instance")
	}

	browserJar := cookieJar{}
	u, _ := url.Parse(browserURL)
	authResp := requestApp(t, app, browserJar, http.MethodGet, u.RequestURI(), "", nil)
	if authResp.StatusCode != http.StatusSeeOther || !strings.Contains(authResp.Header.Get("Location"), "state=") {
		t.Fatalf("github desktop authorize = %d %s", authResp.StatusCode, authResp.Header.Get("Location"))
	}
	state := ""
	if loc, err := url.Parse(authResp.Header.Get("Location")); err == nil {
		state = loc.Query().Get("state")
	}
	cb := requestApp(t, app, browserJar, http.MethodGet, "/api/v1/github/callback?code=gh-code&state="+url.QueryEscape(state), "", nil)
	if cb.StatusCode != http.StatusOK || !strings.Contains(readAll(t, cb), "close this browser tab") {
		t.Fatalf("github desktop callback = %d", cb.StatusCode)
	}
	for _, c := range cb.Cookies() {
		if c.Name == "mawam_sso_session" || c.Name == "mawam_session" {
			t.Fatal("github desktop callback must not issue a browser session cookie")
		}
	}

	// A second authenticated desktop instance cannot read the result.
	wrongJar := cookieJar{}
	completeDesktopLogin(t, app, nexus, wrongJar)
	wrong := requestApp(t, app, wrongJar, http.MethodPost, "/api/v1/github/desktop/status", `{"handoffId":"`+handoffID+`"}`, map[string]string{"Origin": desktopIssuer})
	if wrong.StatusCode != http.StatusForbidden {
		t.Fatalf("wrong-instance github status = %d", wrong.StatusCode)
	}

	statusResp := requestApp(t, app, desktopJar, http.MethodPost, "/api/v1/github/desktop/status", `{"handoffId":"`+handoffID+`"}`, map[string]string{"Origin": desktopIssuer})
	if body := decodeJSON(t, readBody(statusResp)); body["status"] != "complete" {
		t.Fatalf("github desktop status = %+v", body)
	}
	replay := requestApp(t, app, desktopJar, http.MethodPost, "/api/v1/github/desktop/status", `{"handoffId":"`+handoffID+`"}`, map[string]string{"Origin": desktopIssuer})
	if body := decodeJSON(t, readBody(replay)); body["status"] == "complete" {
		t.Fatal("github desktop status replay must not complete twice")
	}
	stResp := requestApp(t, app, desktopJar, http.MethodGet, "/api/v1/github/status", "", nil)
	if stRaw := readAll(t, stResp); !strings.Contains(stRaw, `"connected":true`) || strings.Contains(stRaw, "gho_secret") {
		t.Fatalf("github status after desktop flow: %s", stRaw)
	}
}

var _ = sourcefiles.NewService
