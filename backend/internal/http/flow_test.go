package httpapi_test

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"github.com/gofiber/fiber/v2"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/config"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/oidc"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
)

const (
	configEmail    = config.DefaultAdminEmail
	configPassword = "test-admin-password-0123456789"
	issuer         = "http://idp.test"
	clientID       = "test-spa"
	redirectURI    = "https://app.example/cb"
	logoutURI      = "https://app.example/"
)

type env struct {
	webDir string
	t      *testing.T
	app    *fiber.App
	jar    map[string]string
	repo   *store.Repo
	svc    *oidc.Service
}

func newEnv(t *testing.T, opt httpapi.Options) *env {
	t.Helper()
	return newEnvWithIssuer(t, opt, issuer)
}

func newEnvWithIssuer(t *testing.T, opt httpapi.Options, configuredIssuer string) *env {
	t.Helper()
	ctx := context.Background()
	db, err := store.Open("sqlite", filepath.Join(t.TempDir(), "idp.db"))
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
	if err := store.SeedClient(ctx, repo, clientID, "Test App", "", []string{redirectURI}, []string{logoutURI}); err != nil {
		t.Fatal(err)
	}
	if err := store.SeedClient(ctx, repo, "svc", "Other App", strings.Repeat("s", 40), []string{"https://other.example/cb"}, nil); err != nil {
		t.Fatal(err)
	}
	keys, err := oidc.LoadKeys(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	if opt.LoginLimit == 0 {
		opt.LoginLimit = 1000
	}
	opt.TokenLimit = max(opt.TokenLimit, 1000)
	opt.DBTestLimit = max(opt.DBTestLimit, 1000)
	opt.DataLimit = max(opt.DataLimit, 1000)
	opt.ProjectLimit = max(opt.ProjectLimit, 1000)
	if opt.Projects == nil {
		opt.Projects = repo
	}
	if opt.Migrations == nil {
		opt.Migrations = repo
	}
	if opt.QueryHistory == nil {
		opt.QueryHistory = repo
	}
	svc := oidc.NewService(repo, keys, oidc.DefaultOptions(configuredIssuer))
	app := httpapi.New(svc, opt)
	return &env{t: t, app: app, jar: map[string]string{}, repo: repo, svc: svc}
}

func seedProject(t *testing.T, e *env, id, kind, data string) {
	t.Helper()
	ctx := context.Background()
	owner, err := e.repo.UserByEmail(ctx, configEmail)
	if err != nil {
		t.Fatalf("seedProject admin lookup: %v", err)
	}
	if err := e.repo.CreateProject(ctx, &domain.Project{ID: id, Name: "Cafe " + id, Kind: kind, StackID: "html", OwnerID: owner.ID, Data: data}); err != nil {
		t.Fatal(err)
	}
}

func (e *env) do(method, path string, form url.Values, hdr map[string]string) *http.Response {
	e.t.Helper()
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	req := httptest.NewRequest(method, path, body)
	req.Host = strings.TrimPrefix(issuer, "http://")
	req.RemoteAddr = "192.0.2.10:1234"
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	for k, v := range hdr {
		if strings.EqualFold(k, "Host") {
			req.Host = v
			continue
		}
		req.Header.Set(k, v)
	}
	for k, v := range e.jar {
		req.AddCookie(&http.Cookie{Name: k, Value: v})
	}
	resp, err := e.app.Test(req, -1)
	if err != nil {
		e.t.Fatal(err)
	}
	for _, c := range resp.Cookies() {
		if c.Value == "" || c.MaxAge < 0 {
			delete(e.jar, c.Name)
		} else {
			e.jar[c.Name] = c.Value
		}
	}
	return resp
}

func readBody(r *http.Response) string {
	b, _ := io.ReadAll(r.Body)
	_ = r.Body.Close()
	return string(b)
}

func pkcePair(t *testing.T) (verifier, challenge string) {
	t.Helper()
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	verifier = base64.RawURLEncoding.EncodeToString(b)
	sum := sha256.Sum256([]byte(verifier))
	return verifier, base64.RawURLEncoding.EncodeToString(sum[:])
}

func authorizeQuery(challenge string, override map[string]string) string {
	q := url.Values{
		"client_id":             {clientID},
		"redirect_uri":          {redirectURI},
		"response_type":         {"code"},
		"scope":                 {"openid profile email offline_access"},
		"state":                 {"st4te"},
		"nonce":                 {"n0nce"},
		"code_challenge":        {challenge},
		"code_challenge_method": {"S256"},
	}
	for k, v := range override {
		if v == "" {
			q.Del(k)
		} else {
			q.Set(k, v)
		}
	}
	return "/oidc/authorize?" + q.Encode()
}

func location(t *testing.T, r *http.Response) *url.URL {
	t.Helper()
	u, err := url.Parse(r.Header.Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	return u
}

// getCode runs authorize -> session -> authorize and returns the authorization code.
func (e *env) getCode(challenge string) string {
	e.t.Helper()
	target := authorizeQuery(challenge, nil)
	r := e.do("GET", target, nil, nil)
	if r.StatusCode != 302 || !strings.HasPrefix(r.Header.Get("Location"), "/login?return_to=") {
		e.t.Fatalf("anonymous authorize should redirect to the Workspace pairing login, got %d %s", r.StatusCode, r.Header.Get("Location"))
	}
	e.signedIn()
	r = e.do("GET", target, nil, nil)
	if r.StatusCode != 302 {
		e.t.Fatalf("authorize with a session should redirect with a code, got %d", r.StatusCode)
	}
	loc := location(e.t, r)
	if !strings.HasPrefix(loc.String(), redirectURI+"?") || loc.Query().Get("state") != "st4te" || loc.Query().Get("iss") != issuer {
		e.t.Fatalf("bad authorization response: %s", loc)
	}
	return loc.Query().Get("code")
}

type tokenResp struct {
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
	IDToken      string `json:"id_token"`
	RefreshToken string `json:"refresh_token"`
	Scope        string `json:"scope"`
	Error        string `json:"error"`
}

func (e *env) token(form url.Values, hdr map[string]string) (int, tokenResp) {
	e.t.Helper()
	r := e.do("POST", "/oidc/token", form, hdr)
	var tr tokenResp
	if err := json.Unmarshal([]byte(readBody(r)), &tr); err != nil {
		e.t.Fatal(err)
	}
	return r.StatusCode, tr
}

func codeForm(code, verifier string) url.Values {
	return url.Values{"grant_type": {"authorization_code"}, "client_id": {clientID},
		"code": {code}, "redirect_uri": {redirectURI}, "code_verifier": {verifier}}
}

func TestFullAuthorizationCodeFlow(t *testing.T) {
	e := newEnv(t, httpapi.Options{})
	verifier, challenge := pkcePair(t)
	code := e.getCode(challenge)

	status, tr := e.token(codeForm(code, verifier), nil)
	if status != 200 || tr.TokenType != "Bearer" || tr.AccessToken == "" || tr.IDToken == "" || tr.RefreshToken == "" || tr.ExpiresIn <= 0 {
		t.Fatalf("token exchange failed: %d %+v", status, tr)
	}

	// The ID token verifies against the published JWKS, as a relying party would do it.
	var set jose.JSONWebKeySet
	if err := json.Unmarshal([]byte(readBody(e.do("GET", "/oidc/jwks", nil, nil))), &set); err != nil || len(set.Keys) != 1 {
		t.Fatalf("jwks: %v %+v", err, set)
	}
	parsed, err := jwt.ParseSigned(tr.IDToken, []jose.SignatureAlgorithm{jose.RS256})
	if err != nil {
		t.Fatal(err)
	}
	var std jwt.Claims
	var extra struct {
		Nonce         string `json:"nonce"`
		Email         string `json:"email"`
		EmailVerified bool   `json:"email_verified"`
		Name          string `json:"name"`
		AuthTime      int64  `json:"auth_time"`
	}
	if err := parsed.Claims(set.Keys[0], &std, &extra); err != nil {
		t.Fatalf("id token signature: %v", err)
	}
	if err := std.Validate(jwt.Expected{Issuer: issuer, AnyAudience: jwt.Audience{clientID}}); err != nil {
		t.Fatalf("id token claims: %v", err)
	}
	if extra.Nonce != "n0nce" || extra.Email != config.DefaultAdminEmail || !extra.EmailVerified || extra.Name == "" || extra.AuthTime == 0 {
		t.Fatalf("id token payload: %+v", extra)
	}

	// userinfo accepts the access token, but not the ID token.
	r := e.do("GET", "/oidc/userinfo", nil, map[string]string{"Authorization": "Bearer " + tr.AccessToken})
	var info map[string]any
	if err := json.Unmarshal([]byte(readBody(r)), &info); err != nil || r.StatusCode != 200 || info["sub"] != std.Subject || info["email"] != config.DefaultAdminEmail {
		t.Fatalf("userinfo: %d %v", r.StatusCode, info)
	}
	if r := e.do("GET", "/oidc/userinfo", nil, map[string]string{"Authorization": "Bearer " + tr.IDToken}); r.StatusCode != 401 {
		t.Fatalf("an ID token must not work as an access token, got %d", r.StatusCode)
	}
	if r := e.do("GET", "/oidc/userinfo", nil, nil); r.StatusCode != 401 {
		t.Fatalf("userinfo without a token must be 401, got %d", r.StatusCode)
	}

	// Refresh rotates; replaying the old token kills the whole family.
	refresh := func(tok string) (int, tokenResp) {
		return e.token(url.Values{"grant_type": {"refresh_token"}, "client_id": {clientID}, "refresh_token": {tok}}, nil)
	}
	status, rotated := refresh(tr.RefreshToken)
	if status != 200 || rotated.RefreshToken == "" || rotated.RefreshToken == tr.RefreshToken || rotated.IDToken == "" {
		t.Fatalf("refresh: %d %+v", status, rotated)
	}
	if status, _ := refresh(tr.RefreshToken); status != 400 {
		t.Fatalf("a used refresh token must be rejected, got %d", status)
	}
	if status, tr := refresh(rotated.RefreshToken); status != 400 {
		t.Fatalf("reuse must have revoked the rotated token too, got %d %+v", status, tr)
	}
}

func TestTokenEndpointRejectsBadGrants(t *testing.T) {
	e := newEnv(t, httpapi.Options{})
	verifier, challenge := pkcePair(t)

	// Wrong verifier burns the code.
	code := e.getCode(challenge)
	if status, tr := e.token(codeForm(code, strings.Repeat("a", 43)), nil); status != 400 || tr.Error != "invalid_grant" {
		t.Fatalf("wrong verifier: %d %+v", status, tr)
	}
	if status, _ := e.token(codeForm(code, verifier), nil); status != 400 {
		t.Fatal("a code must not survive a failed attempt")
	}

	// A code cannot be redeemed twice, and the replay revokes what the first redemption issued.
	target := authorizeQuery(challenge, nil)
	code = location(t, e.do("GET", target, nil, nil)).Query().Get("code")
	status, first := e.token(codeForm(code, verifier), nil)
	if status != 200 {
		t.Fatalf("first redemption: %d", status)
	}
	if status, tr := e.token(codeForm(code, verifier), nil); status != 400 || tr.Error != "invalid_grant" {
		t.Fatalf("replay: %d %+v", status, tr)
	}
	refresh := url.Values{"grant_type": {"refresh_token"}, "client_id": {clientID}, "refresh_token": {first.RefreshToken}}
	if status, _ := e.token(refresh, nil); status != 400 {
		t.Fatal("code replay must revoke the refresh token it produced")
	}

	// redirect_uri must match the one used at /authorize.
	code = location(t, e.do("GET", target, nil, nil)).Query().Get("code")
	form := codeForm(code, verifier)
	form.Set("redirect_uri", redirectURI+"/elsewhere")
	if status, tr := e.token(form, nil); status != 400 || tr.Error != "invalid_grant" {
		t.Fatalf("redirect mismatch: %d %+v", status, tr)
	}

	// Unknown client, unsupported grant.
	form = codeForm("x", verifier)
	form.Set("client_id", "nope")
	if status, tr := e.token(form, nil); status != 400 || tr.Error != "invalid_client" {
		t.Fatalf("unknown client: %d %+v", status, tr)
	}
	if status, tr := e.token(url.Values{"grant_type": {"password"}, "client_id": {clientID}}, nil); status != 400 || tr.Error != "unsupported_grant_type" {
		t.Fatalf("password grant: %d %+v", status, tr)
	}
}

func TestConfidentialClientNeedsItsSecret(t *testing.T) {
	e := newEnv(t, httpapi.Options{})
	_, challenge := pkcePair(t)
	// A confidential client with a wrong secret is refused, with a Basic challenge when it used Basic auth.
	basic := func(id, secret string) map[string]string {
		return map[string]string{"Authorization": "Basic " + base64.StdEncoding.EncodeToString([]byte(id+":"+secret))}
	}
	form := url.Values{"grant_type": {"authorization_code"}, "code": {"x"}, "redirect_uri": {"https://other.example/cb"}, "code_verifier": {strings.Repeat("a", 43)}}
	r := e.do("POST", "/oidc/token", form, basic("svc", "wrong"))
	if r.StatusCode != 401 || r.Header.Get("WWW-Authenticate") == "" {
		t.Fatalf("wrong secret: %d %q", r.StatusCode, r.Header.Get("WWW-Authenticate"))
	}
	// The right secret gets past client authentication (and then fails on the bogus code).
	if status, tr := e.token(form, basic("svc", strings.Repeat("s", 40))); status != 400 || tr.Error != "invalid_grant" {
		t.Fatalf("right secret: %d %+v", status, tr)
	}
	// A public client must not present a secret.
	f := codeForm("x", strings.Repeat("a", 43))
	f.Set("client_secret", "whatever")
	if status, tr := e.token(f, nil); status != 400 || tr.Error != "invalid_client" {
		t.Fatalf("secret on public client: %d %+v", status, tr)
	}
	_ = challenge
}

func TestAuthorizeValidation(t *testing.T) {
	e := newEnv(t, httpapi.Options{})
	_, challenge := pkcePair(t)

	// Untrusted redirect target: show an error page, never redirect.
	for name, override := range map[string]map[string]string{
		"unknown redirect_uri": {"redirect_uri": "https://evil.example/cb"},
		"unknown client":       {"client_id": "ghost"},
		"redirect prefix only": {"redirect_uri": redirectURI + "/"},
	} {
		r := e.do("GET", authorizeQuery(challenge, override), nil, nil)
		if r.StatusCode != 400 || r.Header.Get("Location") != "" {
			t.Errorf("%s: want a 400 page, got %d -> %q", name, r.StatusCode, r.Header.Get("Location"))
		}
	}

	// Trusted redirect target: bounce the error to the client.
	for name, override := range map[string]map[string]string{
		"no PKCE":          {"code_challenge": "", "code_challenge_method": ""},
		"plain PKCE":       {"code_challenge_method": "plain"},
		"short challenge":  {"code_challenge": "abc"},
		"no state":         {"state": ""},
		"token response":   {"response_type": "token"},
		"missing openid":   {"scope": "profile email"},
		"only unknown":     {"scope": "admin"},
		"method omitted":   {"code_challenge_method": ""},
		"not-s256 literal": {"code_challenge_method": "s256"},
	} {
		r := e.do("GET", authorizeQuery(challenge, override), nil, nil)
		loc := location(t, r)
		if r.StatusCode != 302 || !strings.HasPrefix(loc.String(), redirectURI+"?") || loc.Query().Get("error") == "" || loc.Query().Get("code") != "" {
			t.Errorf("%s: want an error redirect, got %d -> %s", name, r.StatusCode, loc)
		}
	}
}

func TestLocalLoginEndpointsAreRemoved(t *testing.T) {
	e := newEnv(t, httpapi.Options{})
	if r := e.do("POST", "/oidc/login", url.Values{"email": {config.DefaultAdminEmail}, "password": {configPassword}}, nil); r.StatusCode != 404 {
		t.Fatalf("POST /oidc/login = %d, want 404", r.StatusCode)
	}
	if r := e.apiCall("POST", "/api/v1/login", loginBody(config.DefaultAdminEmail, configPassword), nil); r.StatusCode != 404 {
		t.Fatalf("POST /api/v1/login = %d, want 404", r.StatusCode)
	}
	if _, ok := e.jar["mawam_session"]; ok {
		t.Fatal("removed login route must not start a session")
	}
}

func TestNoRegistrationRoutes(t *testing.T) {
	e := newEnv(t, httpapi.Options{})
	for _, p := range []string{"/register", "/signup", "/api/register", "/oidc/register", "/api/users"} {
		for _, m := range []string{"GET", "POST"} {
			if r := e.do(m, p, nil, nil); r.StatusCode != 404 {
				t.Errorf("%s %s = %d, want 404", m, p, r.StatusCode)
			}
		}
	}
	var doc map[string]any
	_ = json.Unmarshal([]byte(readBody(e.do("GET", "/.well-known/openid-configuration", nil, nil))), &doc)
	if _, ok := doc["registration_endpoint"]; ok {
		t.Fatal("discovery must not advertise dynamic client registration")
	}
}

func TestDiscoveryDocument(t *testing.T) {
	e := newEnv(t, httpapi.Options{})
	r := e.do("GET", "/.well-known/openid-configuration", nil, nil)
	var doc map[string]any
	if err := json.Unmarshal([]byte(readBody(r)), &doc); err != nil || r.StatusCode != 200 {
		t.Fatalf("discovery: %d %v", r.StatusCode, err)
	}
	if doc["issuer"] != issuer || doc["authorization_endpoint"] != issuer+"/oidc/authorize" || doc["jwks_uri"] != issuer+"/oidc/jwks" {
		t.Fatalf("discovery endpoints: %v", doc)
	}
	if m, _ := doc["code_challenge_methods_supported"].([]any); len(m) != 1 || m[0] != "S256" {
		t.Fatalf("only S256 may be advertised: %v", doc["code_challenge_methods_supported"])
	}
}

func TestLogoutEndsSessionAndHonoursRegisteredRedirects(t *testing.T) {
	e := newEnv(t, httpapi.Options{})
	verifier, challenge := pkcePair(t)
	code := e.getCode(challenge)
	_, tr := e.token(codeForm(code, verifier), nil)

	hint := url.Values{"id_token_hint": {tr.IDToken}, "post_logout_redirect_uri": {logoutURI}, "state": {"bye"}}
	r := e.do("GET", "/oidc/logout?"+hint.Encode(), nil, nil)
	if r.StatusCode != 302 || r.Header.Get("Location") != logoutURI+"?state=bye" {
		t.Fatalf("logout redirect: %d %q", r.StatusCode, r.Header.Get("Location"))
	}
	if _, ok := e.jar["mawam_session"]; ok {
		t.Fatal("logout must clear the session cookie")
	}
	// The session is gone server-side: authorize asks for a login again.
	if r := e.do("GET", authorizeQuery(challenge, nil), nil, nil); !strings.HasPrefix(r.Header.Get("Location"), "/login?return_to=") {
		t.Fatalf("after logout authorize must ask for login, got %q", r.Header.Get("Location"))
	}
	// An unregistered post-logout target is ignored.
	r = e.do("GET", "/oidc/logout?"+url.Values{"id_token_hint": {tr.IDToken}, "post_logout_redirect_uri": {"https://evil.example/"}}.Encode(), nil, nil)
	if r.StatusCode != 200 || r.Header.Get("Location") != "" {
		t.Fatalf("unregistered logout target: %d %q", r.StatusCode, r.Header.Get("Location"))
	}
}

func TestSecurityHeaders(t *testing.T) {
	e := newEnv(t, httpapi.Options{SecureCookies: true})
	r := e.do("GET", "/api/v1/auth/status", nil, nil)
	for h, want := range map[string]string{"X-Frame-Options": "DENY", "X-Content-Type-Options": "nosniff", "Cache-Control": "no-store"} {
		if r.Header.Get(h) != want {
			t.Errorf("%s = %q, want %q", h, r.Header.Get(h), want)
		}
	}
	if !strings.Contains(r.Header.Get("Content-Security-Policy"), "frame-ancestors 'none'") || r.Header.Get("Strict-Transport-Security") == "" {
		t.Error("CSP or HSTS missing")
	}
}

func loginBody(email, password string) string {
	b, _ := json.Marshal(map[string]string{"email": email, "password": password})
	return string(b)
}

func TestSessionAuthorizeSkipsRedirect(t *testing.T) {
	e := newEnv(t, httpapi.Options{})
	_, challenge := pkcePair(t)
	e.signedIn()
	a := e.do("GET", authorizeQuery(challenge, nil), nil, nil)
	if a.StatusCode != 302 || !strings.HasPrefix(a.Header.Get("Location"), redirectURI+"?") || location(t, a).Query().Get("code") == "" {
		t.Fatalf("authorize with session: %d %s", a.StatusCode, a.Header.Get("Location"))
	}
}

// apiCall sends JSON like the app's fetch() does and keeps the cookie jar in sync, including cleared cookies.
func (e *env) apiCall(method, path, body string, hdr map[string]string) *http.Response {
	e.t.Helper()
	var r io.Reader
	if body != "" {
		r = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, r)
	req.Host = strings.TrimPrefix(issuer, "http://")
	req.RemoteAddr = "192.0.2.10:1234"
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range hdr {
		if strings.EqualFold(k, "Host") {
			req.Host = v
			continue
		}
		req.Header.Set(k, v)
	}
	for k, v := range e.jar {
		req.AddCookie(&http.Cookie{Name: k, Value: v})
	}
	resp, err := e.app.Test(req, -1)
	if err != nil {
		e.t.Fatal(err)
	}
	for _, c := range resp.Cookies() {
		if c.Value == "" || c.MaxAge < 0 {
			delete(e.jar, c.Name)
		} else {
			e.jar[c.Name] = c.Value
		}
	}
	return resp
}

func TestSessionCookieIsTheOnlyCredentialTheAppGets(t *testing.T) {
	e := newEnv(t, httpapi.Options{SecureCookies: true})

	if r := e.apiCall("GET", "/api/v1/me", "", nil); r.StatusCode != 401 {
		t.Fatalf("/api/v1/me without a session: %d, want 401", r.StatusCode)
	}

	e.signedIn()
	me := e.apiCall("GET", "/api/v1/me", "", nil)
	raw := readBody(me)
	var who map[string]string
	if err := json.Unmarshal([]byte(raw), &who); err != nil || me.StatusCode != 200 || who["email"] != config.DefaultAdminEmail || who["name"] == "" {
		t.Fatalf("/api/v1/me: %d %s", me.StatusCode, raw)
	}
	if strings.Contains(raw, "hash") || strings.Contains(raw, "token") {
		t.Fatalf("/api/v1/me must not expose credentials: %s", raw)
	}
	if me.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("/api/v1/me must never be cached, got %q", me.Header.Get("Cache-Control"))
	}
}

func TestLogoutKillsTheSessionOnTheServer(t *testing.T) {
	e := newEnv(t, httpapi.Options{})
	e.signedIn()
	stolen := e.jar["mawam_session"]
	if stolen == "" {
		t.Fatal("no session")
	}

	r := e.apiCall("POST", "/api/v1/logout", "{}", map[string]string{"Origin": issuer})
	if r.StatusCode != 200 {
		t.Fatalf("logout: %d", r.StatusCode)
	}
	cleared := false
	for _, c := range r.Cookies() {
		if c.Name == "mawam_session" && c.Value == "" && c.HttpOnly {
			cleared = true
		}
	}
	if !cleared {
		t.Fatal("logout must clear the cookie")
	}
	// Replaying the old cookie value must fail: the session is gone server-side, not just in the browser.
	e.jar["mawam_session"] = stolen
	if r := e.apiCall("GET", "/api/v1/me", "", nil); r.StatusCode != 401 {
		t.Fatalf("a replayed cookie after logout: %d, want 401", r.StatusCode)
	}
	// Logging out twice is harmless.
	if r := e.apiCall("POST", "/api/v1/logout", "{}", nil); r.StatusCode != 200 {
		t.Fatalf("second logout: %d", r.StatusCode)
	}
}

func TestStateChangingAPIRequestsRefuseForgeries(t *testing.T) {
	e := newEnv(t, httpapi.Options{})
	e.signedIn()

	cases := map[string]struct {
		hdr  map[string]string
		form bool
		want int
	}{
		"cross-site form":     {form: true, want: 415},
		"foreign Origin":      {hdr: map[string]string{"Origin": "https://evil.example"}, want: 403},
		"Sec-Fetch cross":     {hdr: map[string]string{"Sec-Fetch-Site": "cross-site"}, want: 403},
		"Sec-Fetch same-site": {hdr: map[string]string{"Sec-Fetch-Site": "same-site"}, want: 403},
		"Sec-Fetch same":      {hdr: map[string]string{"Sec-Fetch-Site": "same-origin", "Origin": issuer}, want: 200},
	}
	for name, tc := range cases {
		var r *http.Response
		if tc.form {
			r = e.do("POST", "/api/v1/logout", url.Values{"x": {"y"}}, tc.hdr)
		} else {
			r = e.apiCall("POST", "/api/v1/logout", "{}", tc.hdr)
		}
		if r.StatusCode != tc.want {
			t.Errorf("%s: got %d, want %d", name, r.StatusCode, tc.want)
		}
		if tc.want != 200 && e.jar["mawam_session"] == "" {
			t.Errorf("%s: a refused request must not end the session", name)
		}
		if tc.want == 200 {
			e.signedIn()
		}
	}
}
