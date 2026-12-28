package httpapi_test

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/oidcclient"
)

func signSSOJWT(t *testing.T, priv *rsa.PrivateKey, kid string, claims map[string]any) string {
	t.Helper()
	hdr, _ := json.Marshal(map[string]string{"alg": "RS256", "typ": "JWT", "kid": kid})
	pay, _ := json.Marshal(claims)
	input := base64.RawURLEncoding.EncodeToString(hdr) + "." + base64.RawURLEncoding.EncodeToString(pay)
	sum := sha256.Sum256([]byte(input))
	sig, err := rsa.SignPKCS1v15(rand.Reader, priv, crypto.SHA256, sum[:])
	if err != nil {
		t.Fatalf("SignPKCS1v15: %v", err)
	}
	return input + "." + base64.RawURLEncoding.EncodeToString(sig)
}

func TestNexusSSOBFFFlow(t *testing.T) {
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("GenerateKey: %v", err)
	}
	const kid = "nexus-k1"
	var idpURL, activeNonce string

	mux := http.NewServeMux()
	mux.HandleFunc("/oidc/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(oidcclient.DiscoveryDoc{
			Issuer:                idpURL + "/oidc",
			AuthorizationEndpoint: idpURL + "/oidc/authorize",
			TokenEndpoint:         idpURL + "/oidc/token",
			JWKSURI:               idpURL + "/oidc/jwks",
			EndSessionEndpoint:    idpURL + "/oidc/session/end",
		})
	})
	mux.HandleFunc("/oidc/jwks", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"keys": []map[string]any{{
				"kty": "RSA", "kid": kid, "use": "sig", "alg": "RS256",
				"n": base64.RawURLEncoding.EncodeToString(priv.N.Bytes()),
				"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(priv.E)).Bytes()),
			}},
		})
	})
	mux.HandleFunc("/oidc/token", func(w http.ResponseWriter, r *http.Request) {
		idTok := signSSOJWT(t, priv, kid, map[string]any{
			"iss":   idpURL + "/oidc",
			"sub":   "nexus-user-42",
			"aud":   "workspace",
			"exp":   time.Now().Add(time.Hour).Unix(),
			"nonce": activeNonce,
			"name":  "Faris",
			"email": "faris@masihawam.com",
		})
		_ = json.NewEncoder(w).Encode(map[string]string{"access_token": "at-1", "id_token": idTok})
	})
	idp := httptest.NewServer(mux)
	defer idp.Close()
	idpURL = idp.URL

	rp, err := oidcclient.NewClient(oidcclient.Config{
		Issuer:       idpURL + "/oidc",
		ClientID:     "workspace",
		RedirectURI:  "http://localhost:8787/api/v1/auth/callback",
		PublicOrigin: "http://localhost:8787",
	}, idp.Client())
	if err != nil {
		t.Fatalf("oidcclient.NewClient: %v", err)
	}
	app := newEnv(t, httpapi.Options{OIDCRP: rp}).app

	// 1. Local password login is removed.
	delReq := httptest.NewRequest(http.MethodPost, "/api/v1/login", strings.NewReader(`{"email":"a@b.com","password":"x"}`))
	delReq.Host = "localhost"
	delReq.Header.Set("Origin", "http://localhost")
	delReq.Header.Set("Content-Type", "application/json")
	delResp, err := app.Test(delReq, -1)
	if err != nil {
		t.Fatalf("POST /api/v1/login: %v", err)
	}
	if delResp.StatusCode != http.StatusNotFound && delResp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("expected /api/v1/login to be removed (404/405), got %d", delResp.StatusCode)
	}

	// 2. Status reports Nexus SSO.
	stReq := httptest.NewRequest(http.MethodGet, "/api/v1/auth/status", nil)
	stReq.Host = "localhost"
	stResp, _ := app.Test(stReq, -1)
	if stResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/v1/auth/status = %d", stResp.StatusCode)
	}
	var stBody map[string]any
	_ = json.NewDecoder(stResp.Body).Decode(&stBody)
	if stBody["sso"] != true || stBody["provider"] != "nexus" {
		t.Fatalf("unexpected auth status: %+v", stBody)
	}

	// 3. Start login -> redirects to Nexus with PKCE S256 & sets sealed tx cookie.
	loginReq := httptest.NewRequest(http.MethodGet, "/api/v1/auth/login?return_to=/projects", nil)
	loginReq.Host = "localhost"
	loginResp, err := app.Test(loginReq, -1)
	if err != nil {
		t.Fatalf("GET /api/v1/auth/login: %v", err)
	}
	if loginResp.StatusCode != http.StatusSeeOther {
		t.Fatalf("expected 303, got %d", loginResp.StatusCode)
	}
	loc, _ := url.Parse(loginResp.Header.Get("Location"))
	if loc.Query().Get("code_challenge_method") != "S256" {
		t.Fatalf("missing PKCE S256 in redirect: %s", loc)
	}
	state := loc.Query().Get("state")
	activeNonce = loc.Query().Get("nonce")

	var txCookie *http.Cookie
	for _, c := range loginResp.Cookies() {
		if c.Name == "mawam_oidc_tx" {
			txCookie = c
		}
	}
	if txCookie == nil {
		t.Fatal("missing mawam_oidc_tx cookie")
	}

	// 4. RFC 9700 mix-up defense rejects mismatched iss.
	badIss := httptest.NewRequest(http.MethodGet, "/api/v1/auth/callback?code=c1&state="+url.QueryEscape(state)+"&iss=https://evil.example", nil)
	badIss.Host = "localhost"
	badIss.AddCookie(txCookie)
	badIssResp, _ := app.Test(badIss, -1)
	if !strings.Contains(badIssResp.Header.Get("Location"), "auth_error=issuer_mismatch") {
		t.Fatalf("expected issuer_mismatch redirect, got %q", badIssResp.Header.Get("Location"))
	}

	// 5. Valid callback sets sealed mawam_sso_session cookie and redirects to /projects.
	cbReq := httptest.NewRequest(http.MethodGet, "/api/v1/auth/callback?code=c1&state="+url.QueryEscape(state), nil)
	cbReq.Host = "localhost"
	cbReq.AddCookie(txCookie)
	cbResp, _ := app.Test(cbReq, -1)
	if cbResp.StatusCode != http.StatusSeeOther || cbResp.Header.Get("Location") != "/projects" {
		t.Fatalf("unexpected callback response: %d %q", cbResp.StatusCode, cbResp.Header.Get("Location"))
	}
	var sessCookie *http.Cookie
	for _, c := range cbResp.Cookies() {
		if c.Name == "mawam_sso_session" {
			sessCookie = c
		}
	}
	if sessCookie == nil || !sessCookie.HttpOnly {
		t.Fatal("missing HttpOnly mawam_sso_session cookie")
	}

	// 6. /api/v1/me returns Nexus user.
	meReq := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	meReq.Host = "localhost"
	meReq.AddCookie(sessCookie)
	meResp, _ := app.Test(meReq, -1)
	if meResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/v1/me = %d", meResp.StatusCode)
	}
	var me map[string]any
	_ = json.NewDecoder(meResp.Body).Decode(&me)
	if me["sub"] != "nexus-user-42" || me["email"] != "faris@masihawam.com" {
		t.Fatalf("unexpected /me: %+v", me)
	}

	// 7. POST /api/v1/logout clears cookie and returns RP-Initiated Logout URL.
	outReq := httptest.NewRequest(http.MethodPost, "/api/v1/logout", strings.NewReader("{}"))
	outReq.Host = "localhost"
	outReq.Header.Set("Origin", "http://localhost")
	outReq.Header.Set("Content-Type", "application/json")
	outReq.AddCookie(sessCookie)
	outResp, _ := app.Test(outReq, -1)
	if outResp.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/v1/logout = %d", outResp.StatusCode)
	}
	if outResp.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("logout missing Cache-Control: no-store")
	}
	var outBody map[string]string
	_ = json.NewDecoder(outResp.Body).Decode(&outBody)
	if !strings.Contains(outBody["end_session_url"], "/oidc/session/end") || !strings.Contains(outBody["end_session_url"], "id_token_hint=") {
		t.Fatalf("unexpected end_session_url: %+v", outBody)
	}

	// 8. Missing code on callback redirects to auth_error=missing_code (never loops to ReturnTo).
	missCode := httptest.NewRequest(http.MethodGet, "/api/v1/auth/callback?state="+url.QueryEscape(state), nil)
	missCode.Host = "localhost"
	missCode.AddCookie(txCookie)
	missResp, _ := app.Test(missCode, -1)
	if !strings.Contains(missResp.Header.Get("Location"), "auth_error=missing_code") {
		t.Fatalf("expected missing_code redirect, got %q", missResp.Header.Get("Location"))
	}
	var clearedTx bool
	for _, c := range missResp.Cookies() {
		if c.Name == "mawam_oidc_tx" && c.Value == "" {
			clearedTx = true
		}
	}
	if !clearedTx {
		t.Fatal("callback must clear mawam_oidc_tx cookie")
	}

	// 9. Provider error=access_denied propagates cleanly.
	denied := httptest.NewRequest(http.MethodGet, "/api/v1/auth/callback?error=access_denied&state="+url.QueryEscape(state), nil)
	denied.Host = "localhost"
	denied.AddCookie(txCookie)
	deniedResp, _ := app.Test(denied, -1)
	if !strings.Contains(deniedResp.Header.Get("Location"), "auth_error=access_denied") {
		t.Fatalf("expected access_denied redirect, got %q", deniedResp.Header.Get("Location"))
	}

	// 10. Deep-link return_to survives login & open-redirect is sanitized to /projects.
	deepReq := httptest.NewRequest(http.MethodGet, "/api/v1/auth/login?return_to="+url.QueryEscape("/projects/p1?tab=data"), nil)
	deepReq.Host = "localhost"
	deepResp, _ := app.Test(deepReq, -1)
	deepLoc, _ := url.Parse(deepResp.Header.Get("Location"))
	deepState := deepLoc.Query().Get("state")
	activeNonce = deepLoc.Query().Get("nonce")
	var deepTx *http.Cookie
	for _, c := range deepResp.Cookies() {
		if c.Name == "mawam_oidc_tx" {
			deepTx = c
		}
	}
	deepCb := httptest.NewRequest(http.MethodGet, "/api/v1/auth/callback?code=c2&state="+url.QueryEscape(deepState), nil)
	deepCb.Host = "localhost"
	deepCb.AddCookie(deepTx)
	deepCbResp, _ := app.Test(deepCb, -1)
	if deepCbResp.Header.Get("Location") != "/projects/p1?tab=data" {
		t.Fatalf("expected deep-link redirect /projects/p1?tab=data, got %q", deepCbResp.Header.Get("Location"))
	}
}

func TestDefaultNexusOIDCConfigAndLocalProviderSeparation(t *testing.T) {
	t.Setenv("OIDC_ISSUER", "")
	t.Setenv("NEXUS_OIDC_ISSUER", "")
	t.Setenv("OIDC_CLIENT_ID", "")
	t.Setenv("NEXUS_OIDC_CLIENT_ID", "")
	t.Setenv("OIDC_REDIRECT_URI", "")
	t.Setenv("NEXUS_OIDC_REDIRECT_URI", "")

	app := newEnv(t, httpapi.Options{}).app

	stReq := httptest.NewRequest(http.MethodGet, "/api/v1/auth/status", nil)
	stReq.Host = "localhost"
	stResp, err := app.Test(stReq, -1)
	if err != nil {
		t.Fatalf("GET /api/v1/auth/status: %v", err)
	}
	if stResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/v1/auth/status = %d", stResp.StatusCode)
	}
	var stBody map[string]any
	if err := json.NewDecoder(stResp.Body).Decode(&stBody); err != nil {
		t.Fatalf("decode auth status: %v", err)
	}
	if stBody["sso"] != true || stBody["provider"] != "nexus" || stBody["issuer"] != "https://masihawam.com/oidc" || stBody["loginUrl"] != "/api/v1/auth/login" {
		t.Fatalf("unexpected default auth status: %+v", stBody)
	}

	discReq := httptest.NewRequest(http.MethodGet, "/.well-known/openid-configuration", nil)
	discReq.Host = "localhost"
	discResp, err := app.Test(discReq, -1)
	if err != nil {
		t.Fatalf("GET /.well-known/openid-configuration: %v", err)
	}
	if discResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /.well-known/openid-configuration = %d", discResp.StatusCode)
	}
	var discBody map[string]any
	if err := json.NewDecoder(discResp.Body).Decode(&discBody); err != nil {
		t.Fatalf("decode local discovery: %v", err)
	}
	if discBody["issuer"] != "http://idp.test" {
		t.Fatalf("expected local Workspace provider issuer http://idp.test, got %+v", discBody["issuer"])
	}

	t.Setenv("OIDC_ISSUER", "http://localhost:8790/oidc/")
	overrideApp := newEnv(t, httpapi.Options{}).app
	ovReq := httptest.NewRequest(http.MethodGet, "/api/v1/auth/status", nil)
	ovReq.Host = "localhost"
	ovResp, err := overrideApp.Test(ovReq, -1)
	if err != nil {
		t.Fatalf("GET /api/v1/auth/status (override): %v", err)
	}
	var ovBody map[string]any
	if err := json.NewDecoder(ovResp.Body).Decode(&ovBody); err != nil {
		t.Fatalf("decode override auth status: %v", err)
	}
	if ovBody["issuer"] != "http://localhost:8790/oidc" {
		t.Fatalf("expected override issuer http://localhost:8790/oidc, got %+v", ovBody["issuer"])
	}
}
