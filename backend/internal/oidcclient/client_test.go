package oidcclient

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestLoadConfigFromEnvFixedIssuerAndLegacyWarnings(t *testing.T) {
	t.Setenv("OIDC_ISSUER", "https://evil.example/oidc")
	t.Setenv("NEXUS_OIDC_ISSUER", "https://evil2.example/oidc")
	t.Setenv("OIDC_CLIENT_ID", "custom")
	t.Setenv("OIDC_CLIENT_SECRET", "super-secret-value")
	t.Setenv("OIDC_REDIRECT_URI", "https://evil.example/cb")
	t.Setenv("OIDC_AUTH_MODE", "code")
	t.Setenv("OIDC_CLIENTS", "[]")
	cfg := LoadConfigFromEnv("https://workspace.example/")
	if cfg.Issuer != DefaultIssuer {
		t.Fatalf("issuer = %q, want fixed %q", cfg.Issuer, DefaultIssuer)
	}
	if cfg.PublicOrigin != "https://workspace.example" {
		t.Fatalf("public origin = %q", cfg.PublicOrigin)
	}
	warnings := strings.Join(LegacyEnvWarnings(), "\n")
	for _, name := range []string{"OIDC_ISSUER", "NEXUS_OIDC_ISSUER", "OIDC_CLIENT_ID", "OIDC_CLIENT_SECRET", "OIDC_REDIRECT_URI", "OIDC_AUTH_MODE"} {
		if !strings.Contains(warnings, name) {
			t.Fatalf("warning missing %s: %s", name, warnings)
		}
	}
	if strings.Contains(warnings, "super-secret-value") || strings.Contains(warnings, "evil.example") {
		t.Fatalf("legacy warnings leaked values: %s", warnings)
	}
	if strings.Contains(warnings, "OIDC_CLIENTS") {
		t.Fatalf("downstream OIDC_CLIENTS must not be reported retired: %s", warnings)
	}
}

func TestSafeReturnToAndSealOpen(t *testing.T) {
	cases := map[string]string{
		"/projects/p1?tab=data":       "/projects/p1?tab=data",
		"/oidc/authorize?client_id=x": "/oidc/authorize?client_id=x",
		"https://evil.example":        "/projects",
		"//evil.example":              "/projects",
		"/\\evil":                     "/projects",
		"/login":                      "/projects",
		"/login?x=1":                  "/projects",
		"/api/v1/auth/device/start":   "/projects",
		"":                            "/projects",
	}
	for raw, want := range cases {
		if got := SafeReturnTo(raw); got != want {
			t.Errorf("SafeReturnTo(%q) = %q, want %q", raw, got, want)
		}
	}
	client, err := NewClient(Config{Issuer: "https://issuer.example/oidc", PublicOrigin: "https://workspace.example"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	sealed, err := client.Seal([]byte("hello"))
	if err != nil {
		t.Fatal(err)
	}
	plain, err := client.Open(sealed)
	if err != nil || string(plain) != "hello" {
		t.Fatalf("Open = %q err=%v", plain, err)
	}
	if _, err := client.Open(sealed + "tamper"); err == nil {
		t.Fatal("tampered cookie accepted")
	}
}

func TestNewClientRejectsInsecureIssuerAndClientAcceptsLoopback(t *testing.T) {
	if _, err := NewClient(Config{Issuer: "http://provider.example/oidc", PublicOrigin: "https://workspace.example"}, nil); err == nil {
		t.Fatal("non-loopback plain HTTP issuer must be rejected")
	}
	if _, err := NewClient(Config{Issuer: "http://127.0.0.1:9999/oidc", PublicOrigin: "https://workspace.example"}, nil); err != nil {
		t.Fatalf("loopback test issuer rejected: %v", err)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func jsonResp(status int, body string, headers map[string]string) *http.Response {
	h := make(http.Header)
	h.Set("Content-Type", "application/json")
	for k, v := range headers {
		h.Set(k, v)
	}
	return &http.Response{StatusCode: status, Body: ioNopCloser(body), Header: h}
}

type stringCloser struct{ *strings.Reader }

func (stringCloser) Close() error { return nil }

func ioNopCloser(s string) *stringCloser { return &stringCloser{strings.NewReader(s)} }

func TestOfficialIssuerRejectsCrossOriginDiscoveryEndpointsAndRedirects(t *testing.T) {
	var calls atomic.Int32
	hc := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls.Add(1)
		if r.URL.Host != "masihawam.com" || r.URL.Path != "/oidc/.well-known/openid-configuration" {
			t.Fatalf("unexpected request URL %s", r.URL)
		}
		return jsonResp(200, `{
			"issuer":"https://masihawam.com/oidc",
			"device_authorization_endpoint":"https://evil.example/device",
			"token_endpoint":"https://masihawam.com/oidc/token",
			"jwks_uri":"https://masihawam.com/oidc/jwks",
			"userinfo_endpoint":"https://masihawam.com/oidc/me"
		}`, nil), nil
	})}
	client, err := NewClient(Config{PublicOrigin: "https://workspace.example"}, hc)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Discover(context.Background()); err == nil {
		t.Fatal("cross-origin official endpoint must be rejected")
	}

	redirectClient, _ := NewClient(Config{PublicOrigin: "https://workspace.example"}, &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return jsonResp(302, "", map[string]string{"Location": "https://evil.example/steal"}), nil
	})})
	if _, err := redirectClient.Discover(context.Background()); !errors.Is(err, ErrProviderRedirect) {
		t.Fatalf("redirect discovery error = %v, want ErrProviderRedirect", err)
	}
}

type testProvider struct {
	t      *testing.T
	priv   *rsa.PrivateKey
	wrong  *rsa.PrivateKey
	server *httptest.Server
	kid    string

	mu                sync.Mutex
	mode              string
	deviceAuthStatus  int
	deviceFields      map[string]any
	tokenStatus       int
	tokenRetryAfter   string
	tokenBodyOverride string
	discoveryOverride func(url string) map[string]any
	userinfoClaims    map[string]any
	userinfoStatus    int
	includeRefresh    bool
	idTokenOverride   func(base string, priv *rsa.PrivateKey) string
	tokenCalls        int
	deviceCalls       int
	revocationCalls   int
	revocationForms   []url.Values
	lastStartForm     url.Values
	lastTokenForm     url.Values
	blockToken        chan struct{}
	tokenEntered      chan struct{}
	blockDeviceAuth   chan struct{}
	deviceAuthEntered chan struct{}
}

func newTestProvider(t *testing.T) *testProvider {
	t.Helper()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	wrong, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	p := &testProvider{
		t: t, priv: priv, wrong: wrong, kid: "k1", mode: "pending",
		includeRefresh: true,
		userinfoClaims: map[string]any{"sub": "sub-123", "email": "user@example.com", "name": "User", "email_verified": true},
	}
	p.server = httptest.NewServer(http.HandlerFunc(p.handle))
	t.Cleanup(p.server.Close)
	return p
}

func (p *testProvider) issuer() string { return p.server.URL + "/oidc" }

func (p *testProvider) client() *Client {
	p.t.Helper()
	c, err := NewClient(Config{Issuer: p.issuer(), PublicOrigin: "https://workspace.example"}, p.server.Client())
	if err != nil {
		p.t.Fatal(err)
	}
	return c
}

func (p *testProvider) setMode(mode string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.mode = mode
}

func (p *testProvider) signIDToken(priv *rsa.PrivateKey, claims map[string]any) string {
	header, _ := json.Marshal(map[string]any{"alg": "RS256", "kid": p.kid})
	payload, _ := json.Marshal(claims)
	input := base64.RawURLEncoding.EncodeToString(header) + "." + base64.RawURLEncoding.EncodeToString(payload)
	sum := sha256.Sum256([]byte(input))
	sig, err := rsa.SignPKCS1v15(rand.Reader, priv, crypto.SHA256, sum[:])
	if err != nil {
		p.t.Fatal(err)
	}
	return input + "." + base64.RawURLEncoding.EncodeToString(sig)
}

func (p *testProvider) handle(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/oidc/.well-known/openid-configuration":
		p.mu.Lock()
		override := p.discoveryOverride
		p.mu.Unlock()
		doc := map[string]any{
			"issuer":                        p.issuer(),
			"device_authorization_endpoint": p.server.URL + "/oidc/device/auth",
			"token_endpoint":                p.server.URL + "/oidc/token",
			"revocation_endpoint":           p.server.URL + "/oidc/revocation",
			"jwks_uri":                      p.server.URL + "/oidc/jwks",
			"userinfo_endpoint":             p.server.URL + "/oidc/me",
		}
		if override != nil {
			doc = override(doc["issuer"].(string))
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(doc)
	case "/oidc/jwks":
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]any{{
			"kty": "RSA", "kid": p.kid, "use": "sig", "alg": "RS256",
			"n": base64.RawURLEncoding.EncodeToString(p.priv.N.Bytes()),
			"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(p.priv.E)).Bytes()),
		}}})
	case "/oidc/device/auth":
		_ = r.ParseForm()
		p.mu.Lock()
		p.deviceCalls++
		p.lastStartForm = r.PostForm.Clone()
		startBlock := p.blockDeviceAuth
		startEntered := p.deviceAuthEntered
		status := p.deviceAuthStatus
		fields := map[string]any{
			"device_code": "device-secret-1", "user_code": "WXYZ-1234",
			"verification_uri": p.server.URL + "/oidc/device", "expires_in": 600, "interval": 3,
		}
		for k, v := range p.deviceFields {
			fields[k] = v
		}
		p.mu.Unlock()
		if startBlock != nil && startEntered != nil {
			select {
			case startEntered <- struct{}{}:
			default:
			}
			select {
			case <-startBlock:
			case <-r.Context().Done():
				return
			}
		}
		if status == 0 {
			status = http.StatusOK
		}
		if status != http.StatusOK {
			w.WriteHeader(status)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(fields)
	case "/oidc/token":
		_ = r.ParseForm()
		p.mu.Lock()
		p.tokenCalls++
		p.lastTokenForm = r.PostForm.Clone()
		block := p.blockToken
		entered := p.tokenEntered
		mode := p.mode
		statusOverride := p.tokenStatus
		retryAfter := p.tokenRetryAfter
		override := p.tokenBodyOverride
		claims := map[string]any{}
		for k, v := range p.userinfoClaims {
			claims[k] = v
		}
		includeRefresh := p.includeRefresh
		idOverride := p.idTokenOverride
		p.mu.Unlock()
		if block != nil && entered != nil {
			select {
			case entered <- struct{}{}:
			default:
			}
			select {
			case <-block:
			case <-r.Context().Done():
				return
			}
		}
		if statusOverride != 0 {
			if retryAfter != "" {
				w.Header().Set("Retry-After", retryAfter)
			}
			w.WriteHeader(statusOverride)
			return
		}
		if override != "" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(override))
			return
		}
		switch mode {
		case "pending", "slow_down", "deny", "expired", "invalid_grant":
			code := map[string]string{"pending": "authorization_pending", "slow_down": "slow_down", "deny": "access_denied", "expired": "expired_token", "invalid_grant": "invalid_grant"}[mode]
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": code})
		case "malformed":
			_, _ = w.Write([]byte("{bad"))
		case "redirect":
			http.Redirect(w, r, "https://evil.example/steal", http.StatusFound)
		case "oversized":
			_, _ = w.Write([]byte(`{"access_token":"` + strings.Repeat("a", 200000) + `"}`))
		case "approved", "approved_no_id", "bad_sig", "bad_issuer", "bad_aud", "bad_azp", "expired_id", "future_iat", "missing_iat", "missing_exp":
			now := time.Now().UTC()
			idClaims := map[string]any{
				"iss": p.issuer(), "sub": claims["sub"], "aud": ClientID,
				"exp": now.Add(time.Hour).Unix(), "iat": now.Unix(),
				"email": claims["email"], "email_verified": claims["email_verified"], "name": claims["name"],
			}
			switch mode {
			case "bad_issuer":
				idClaims["iss"] = "https://other.example/oidc"
			case "bad_aud":
				idClaims["aud"] = "other-client"
			case "bad_azp":
				idClaims["azp"] = "other-client"
			case "expired_id":
				idClaims["exp"] = now.Add(-time.Minute).Unix()
			case "future_iat":
				idClaims["iat"] = now.Add(10 * time.Minute).Unix()
			case "missing_iat":
				delete(idClaims, "iat")
			case "missing_exp":
				delete(idClaims, "exp")
			}
			resp := map[string]any{"access_token": "access-secret-1", "token_type": "Bearer", "expires_in": 600}
			if includeRefresh {
				resp["refresh_token"] = "refresh-secret-1"
			}
			if mode != "approved_no_id" {
				if idOverride != nil {
					resp["id_token"] = idOverride(p.issuer(), p.priv)
				} else if mode == "bad_sig" {
					resp["id_token"] = p.signIDToken(p.wrong, idClaims)
				} else {
					resp["id_token"] = p.signIDToken(p.priv, idClaims)
				}
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(resp)
		default:
			w.WriteHeader(http.StatusBadRequest)
		}
	case "/oidc/me":
		p.mu.Lock()
		status := p.userinfoStatus
		claims := map[string]any{}
		for k, v := range p.userinfoClaims {
			claims[k] = v
		}
		p.mu.Unlock()
		if status != 0 {
			w.WriteHeader(status)
			return
		}
		if r.Header.Get("Authorization") != "Bearer access-secret-1" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(claims)
	case "/oidc/revocation":
		_ = r.ParseForm()
		p.mu.Lock()
		p.revocationCalls++
		p.revocationForms = append(p.revocationForms, r.PostForm.Clone())
		p.mu.Unlock()
		w.WriteHeader(http.StatusOK)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func TestStartDeviceAuthorizationValidationAndContract(t *testing.T) {
	p := newTestProvider(t)
	client := p.client()
	auth, err := client.StartDeviceAuthorization(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if auth.UserCode != "WXYZ-1234" || auth.Interval != 3 || auth.ExpiresIn != 600 || !strings.HasSuffix(auth.VerificationURI, "/oidc/device") {
		t.Fatalf("unexpected auth: %+v", auth)
	}
	p.mu.Lock()
	form := p.lastStartForm
	p.mu.Unlock()
	if form.Get("client_id") != ClientID || form.Get("scope") != DeviceScope {
		t.Fatalf("start form = %v", form)
	}
	if strings.Contains(form.Get("scope"), "offline_access") || strings.Contains(form.Get("scope"), "account:read") {
		t.Fatalf("scope is not minimal: %q", form.Get("scope"))
	}
	if form.Has("redirect_uri") || form.Has("client_secret") || form.Has("code") {
		t.Fatalf("start form included forbidden fields: %v", form)
	}

	badCases := []struct {
		name   string
		fields map[string]any
		status int
	}{
		{"missing user_code", map[string]any{"user_code": ""}, 0},
		{"missing device_code", map[string]any{"device_code": ""}, 0},
		{"cross origin verification", map[string]any{"verification_uri": "https://evil.example/oidc/device"}, 0},
		{"credentialed verification", map[string]any{"verification_uri": "https://u:p@127.0.0.1/oidc/device"}, 0},
		{"zero expiry", map[string]any{"expires_in": 0}, 0},
		{"oversized expiry", map[string]any{"expires_in": 999999}, 0},
		{"overflow raw expires_in", map[string]any{"expires_in": int(^uint(0) >> 1)}, 0},
		{"overflow raw expires_in maxint", map[string]any{"expires_in": int(^uint(0)>>1) - 1}, 0},
		{"negative interval", map[string]any{"interval": -1}, 0},
		{"huge interval", map[string]any{"interval": int(maxProviderInterval/time.Second) + 1}, 0},
		{"overflow raw interval", map[string]any{"interval": int(^uint(0) >> 1)}, 0},
		{"bad complete uri", map[string]any{"verification_uri_complete": "https://evil.example/device?user_code=x"}, 0},
		{"provider 500", nil, 500},
	}
	for _, tc := range badCases {
		t.Run(tc.name, func(t *testing.T) {
			p2 := newTestProvider(t)
			p2.deviceFields = tc.fields
			p2.deviceAuthStatus = tc.status
			if _, err := p2.client().StartDeviceAuthorization(context.Background()); err == nil {
				t.Fatal("expected error")
			}
		})
	}
}

func TestPollDeviceTokenIdentityVariantsAndDisposal(t *testing.T) {
	successCases := []string{"approved", "approved_no_id"}
	for _, mode := range successCases {
		t.Run(mode, func(t *testing.T) {
			p := newTestProvider(t)
			p.setMode(mode)
			client := p.client()
			res := client.PollDeviceToken(context.Background(), "device-code")
			if res.Status != DevicePollComplete || res.Session == nil {
				t.Fatalf("poll = %+v", res)
			}
			sess := res.Session
			if sess.User.Sub != "sub-123" || sess.User.Email != "user@example.com" || sess.Issuer != p.issuer() ||
				sess.Provenance != SessionProvenanceDevice || !sess.User.EmailVerified {
				t.Fatalf("unexpected session: %+v", sess)
			}
			raw, _ := json.Marshal(sess)
			if strings.Contains(string(raw), "access-secret-1") || strings.Contains(string(raw), "refresh-secret-1") {
				t.Fatalf("session persisted access/refresh token: %s", raw)
			}
			p.mu.Lock()
			form := p.lastTokenForm
			revocations := p.revocationCalls
			revForms := append([]url.Values(nil), p.revocationForms...)
			p.mu.Unlock()
			if form.Get("grant_type") != deviceGrantType || form.Get("client_id") != ClientID || form.Get("device_code") != "device-code" {
				t.Fatalf("token form = %v", form)
			}
			if revocations != 2 {
				t.Fatalf("revocations = %d, want access+refresh", revocations)
			}
			if len(revForms) == 2 && (revForms[0].Get("client_id") != ClientID || revForms[0].Get("token") == "") {
				t.Fatalf("unexpected revocation form: %v", revForms)
			}
		})
	}

	statusCases := map[string]DevicePollStatus{
		"pending":       DevicePollPending,
		"slow_down":     DevicePollSlowDown,
		"deny":          DevicePollDenied,
		"expired":       DevicePollExpired,
		"invalid_grant": DevicePollError,
		"malformed":     DevicePollError,
		"redirect":      DevicePollError,
		"oversized":     DevicePollError,
	}
	for mode, want := range statusCases {
		t.Run(mode, func(t *testing.T) {
			p := newTestProvider(t)
			p.setMode(mode)
			res := p.client().PollDeviceToken(context.Background(), "device-code")
			if res.Status != want || res.Session != nil {
				t.Fatalf("mode %s => %+v, want %s", mode, res, want)
			}
		})
	}
	t.Run("429 retry-after", func(t *testing.T) {
		p := newTestProvider(t)
		p.tokenStatus = http.StatusTooManyRequests
		p.tokenRetryAfter = "17"
		res := p.client().PollDeviceToken(context.Background(), "device-code")
		if res.Status != DevicePollTransient || res.RetryAfter != 17*time.Second || res.ErrorCode != "rate_limited" {
			t.Fatalf("429 => %+v", res)
		}
	})
	t.Run("500 transient", func(t *testing.T) {
		p := newTestProvider(t)
		p.tokenStatus = http.StatusBadGateway
		res := p.client().PollDeviceToken(context.Background(), "device-code")
		if res.Status != DevicePollTransient || res.Session != nil {
			t.Fatalf("500 => %+v", res)
		}
	})

	badIdentityCases := []string{"bad_sig", "bad_issuer", "bad_aud", "bad_azp", "expired_id", "future_iat", "missing_iat", "missing_exp"}
	for _, mode := range badIdentityCases {
		t.Run("identity_"+mode, func(t *testing.T) {
			p := newTestProvider(t)
			p.setMode(mode)
			res := p.client().PollDeviceToken(context.Background(), "device-code")
			if res.Status != DevicePollError || res.Session != nil || res.ErrorCode != "identity_verification_failed" {
				t.Fatalf("identity mode %s => %+v", mode, res)
			}
			p.mu.Lock()
			revocations := p.revocationCalls
			p.mu.Unlock()
			if revocations != 2 {
				t.Fatalf("failed identity revocation count = %d, want 2", revocations)
			}
		})
	}

	claimCases := []map[string]any{
		{"sub": "sub-123", "email": "user@example.com", "email_verified": false},
		{"sub": "sub-123", "email": "", "email_verified": true},
		{"sub": "", "email": "user@example.com", "email_verified": true},
		{"sub": "sub-123", "id": "other-id", "email": "user@example.com", "email_verified": true},
	}
	for i, claims := range claimCases {
		t.Run("bad_userinfo_"+string(rune('a'+i)), func(t *testing.T) {
			p := newTestProvider(t)
			p.setMode("approved_no_id")
			p.userinfoClaims = claims
			res := p.client().PollDeviceToken(context.Background(), "device-code")
			if res.Status != DevicePollError || res.Session != nil {
				t.Fatalf("userinfo claims %v => %+v", claims, res)
			}
		})
	}
	t.Run("userinfo_sub_mismatch", func(t *testing.T) {
		p := newTestProvider(t)
		p.setMode("approved")
		p.userinfoClaims["sub"] = "another-subject"
		p.idTokenOverride = func(iss string, priv *rsa.PrivateKey) string {
			now := time.Now().UTC()
			return p.signIDToken(priv, map[string]any{
				"iss": iss, "sub": "sub-123", "aud": ClientID,
				"exp": now.Add(time.Hour).Unix(), "iat": now.Unix(),
				"email": "user@example.com", "email_verified": true, "name": "User",
			})
		}
		res := p.client().PollDeviceToken(context.Background(), "device-code")
		if res.Status != DevicePollError || res.Session != nil {
			t.Fatalf("sub mismatch => %+v", res)
		}
	})
}

func TestDeviceManagerPacingSlowDownBackoffAndSingleUse(t *testing.T) {
	p2 := newTestProvider(t)
	p2.deviceFields = map[string]any{"interval": 3}
	p2.setMode("pending")
	m := NewDeviceManager(p2.client())
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	m.now = func() time.Time { return now }
	started, err := m.Start(context.Background(), StartOptions{ReturnTo: "/projects/p1"})
	if err != nil {
		t.Fatal(err)
	}
	if started.TransactionID == "" || started.BindingSecret == "" || started.ReturnTo != "/projects/p1" || started.Interval != 3*time.Second {
		t.Fatalf("unexpected start: %+v", started)
	}
	// Not due yet: no upstream poll.
	res := m.Status(context.Background(), started.TransactionID, started.BindingSecret, DeviceBinding{})
	if res.Status != "pending" || res.RetryAfter != 3*time.Second {
		t.Fatalf("early status = %+v", res)
	}
	if p2.tokenCalls != 0 {
		t.Fatalf("early status polled upstream")
	}
	// Wrong binding cannot read, poll or cancel.
	bad := m.Status(context.Background(), started.TransactionID, "wrong-secret", DeviceBinding{})
	if bad.Matched || bad.Status != "error" || bad.ErrorCode != "pairing_binding_invalid" {
		t.Fatalf("wrong binding status = %+v", bad)
	}
	if matched, cancelled := m.Cancel(started.TransactionID, "wrong-secret", DeviceBinding{}); !matched || cancelled {
		t.Fatal("wrong binding cancelled transaction")
	}
	if m.ActiveCount() != 1 {
		t.Fatalf("wrong binding mutated store")
	}
	now = now.Add(3 * time.Second)
	res = m.Status(context.Background(), started.TransactionID, started.BindingSecret, DeviceBinding{})
	if res.Status != "pending" || res.RetryAfter != 3*time.Second || p2.tokenCalls != 1 {
		t.Fatalf("due pending status = %+v calls=%d", res, p2.tokenCalls)
	}
	// slow_down adds 5 seconds for subsequent requests.
	p2.setMode("slow_down")
	now = now.Add(3 * time.Second)
	res = m.Status(context.Background(), started.TransactionID, started.BindingSecret, DeviceBinding{})
	if res.Status != "pending" || res.RetryAfter != 8*time.Second {
		t.Fatalf("slow_down status = %+v", res)
	}
	// Early request after slow_down does not poll.
	now = now.Add(4 * time.Second)
	res = m.Status(context.Background(), started.TransactionID, started.BindingSecret, DeviceBinding{})
	if res.Status != "pending" || p2.tokenCalls != 2 {
		t.Fatalf("slow_down early poll: %+v calls=%d", res, p2.tokenCalls)
	}
	// 429 Retry-After is respected and bounded transient failures terminate.
	p2.setMode("pending")
	p2.mu.Lock()
	p2.tokenStatus = http.StatusTooManyRequests
	p2.tokenRetryAfter = "20"
	p2.mu.Unlock()
	now = now.Add(8 * time.Second)
	res = m.Status(context.Background(), started.TransactionID, started.BindingSecret, DeviceBinding{})
	if res.Status != "pending" || res.RetryAfter != 20*time.Second {
		t.Fatalf("429 status = %+v", res)
	}
	for i := 0; i < 2; i++ {
		now = now.Add(20 * time.Second)
		res = m.Status(context.Background(), started.TransactionID, started.BindingSecret, DeviceBinding{})
	}
	if res.Status != "error" || res.ErrorCode != "provider_unavailable" || m.ActiveCount() != 0 {
		t.Fatalf("bounded transient failure = %+v active=%d", res, m.ActiveCount())
	}

	// Approved completion is atomic and single use.
	p3 := newTestProvider(t)
	p3.setMode("approved")
	m3 := NewDeviceManager(p3.client())
	now = time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	m3.now = func() time.Time { return now }
	started3, err := m3.Start(context.Background(), StartOptions{ReturnTo: "/projects"})
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(3 * time.Second)
	done := m3.Status(context.Background(), started3.TransactionID, started3.BindingSecret, DeviceBinding{})
	if done.Status != "complete" || done.Session != nil || done.ReturnTo != "/projects" || done.Desktop {
		t.Fatalf("complete result = %+v", done)
	}
	// Completion is two-phase: Status marks complete, TakeCompleted consumes once.
	again := m3.Status(context.Background(), started3.TransactionID, started3.BindingSecret, DeviceBinding{})
	if again.Status != "complete" || again.Session != nil || p3.tokenCalls != 1 {
		t.Fatalf("completed status re-polled or returned session early: %+v calls=%d", again, p3.tokenCalls)
	}
	sess, ok := m3.TakeCompleted(started3.TransactionID, started3.BindingSecret, DeviceBinding{})
	if !ok || sess == nil || sess.User.Sub == "" {
		t.Fatalf("TakeCompleted = %+v ok=%v", sess, ok)
	}
	if second, ok := m3.TakeCompleted(started3.TransactionID, started3.BindingSecret, DeviceBinding{}); ok || second != nil {
		t.Fatal("TakeCompleted replay succeeded")
	}
	replay := m3.Status(context.Background(), started3.TransactionID, started3.BindingSecret, DeviceBinding{})
	if replay.Status != "expired" || replay.Session != nil {
		t.Fatalf("replay = %+v", replay)
	}
	if m3.ActiveCount() != 0 || p3.tokenCalls != 1 {
		t.Fatalf("replay polled upstream or left transaction")
	}
}

func TestDeviceManagerCancelInFlightExpiryLimitsAndShutdown(t *testing.T) {
	p := newTestProvider(t)
	p.deviceFields = map[string]any{"interval": 1}
	p.setMode("approved")
	entered := make(chan struct{}, 1)
	release := make(chan struct{})
	p.blockToken = release
	p.tokenEntered = entered
	m := NewDeviceManager(p.client())
	now := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	m.now = func() time.Time { return now }
	started, err := m.Start(context.Background(), StartOptions{ReturnTo: "/projects"})
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Second)
	done := make(chan DevicePairingResult, 1)
	go func() {
		done <- m.Status(context.Background(), started.TransactionID, started.BindingSecret, DeviceBinding{})
	}()
	<-entered
	// Concurrent status while in flight returns pending and does not poll again.
	concurrent := m.Status(context.Background(), started.TransactionID, started.BindingSecret, DeviceBinding{})
	if concurrent.Status != "pending" || p.tokenCalls != 1 {
		t.Fatalf("concurrent status = %+v calls=%d", concurrent, p.tokenCalls)
	}
	// Cancel while upstream poll is in flight; late approval must not issue a session.
	if matched, cancelled := m.Cancel(started.TransactionID, started.BindingSecret, DeviceBinding{}); !matched || !cancelled {
		t.Fatal("cancel failed")
	}
	close(release)
	late := <-done
	if late.Status != "expired" || late.Session != nil {
		t.Fatalf("late complete after cancel = %+v", late)
	}
	if m.ActiveCount() != 0 {
		t.Fatalf("active count after cancel = %d", m.ActiveCount())
	}

	// Expiry discards secrets and returns expired.
	m2 := NewDeviceManager(p.client())
	now = time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)
	m2.now = func() time.Time { return now }
	p.mu.Lock()
	p.blockToken = nil
	p.tokenEntered = nil
	p.deviceFields = map[string]any{"interval": 1, "expires_in": 10}
	p.mu.Unlock()
	s2, err := m2.Start(context.Background(), StartOptions{})
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(11 * time.Second)
	if res := m2.Status(context.Background(), s2.TransactionID, s2.BindingSecret, DeviceBinding{}); res.Status != "expired" || res.Session != nil {
		t.Fatalf("expired status = %+v", res)
	}
	if m2.ActiveCount() != 0 {
		t.Fatalf("expired tx retained")
	}

	// Global concurrency bound.
	m3 := NewDeviceManager(p.client())
	m3.maxActive = 2
	if _, err := m3.Start(context.Background(), StartOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := m3.Start(context.Background(), StartOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := m3.Start(context.Background(), StartOptions{}); !errors.Is(err, ErrDeviceFlowBusy) {
		t.Fatalf("expected busy, got %v", err)
	}
	// Desktop instance cancellation cancels only matching transactions.
	m4 := NewDeviceManager(p.client())
	m4.maxActive = 10
	a, err := m4.Start(context.Background(), StartOptions{Desktop: true, DesktopInstanceID: "inst-a", DesktopGeneration: "gen-a"})
	if err != nil {
		t.Fatal(err)
	}
	b, err := m4.Start(context.Background(), StartOptions{Desktop: true, DesktopInstanceID: "inst-b", DesktopGeneration: "gen-b"})
	if err != nil {
		t.Fatal(err)
	}
	if res := m4.Status(context.Background(), a.TransactionID, a.BindingSecret, DeviceBinding{InstanceID: "inst-b", Generation: "gen-b"}); res.Matched {
		t.Fatalf("cross-instance status not denied: %+v", res)
	}
	m4.CancelInstance("inst-a")
	if res := m4.Status(context.Background(), a.TransactionID, a.BindingSecret, DeviceBinding{InstanceID: "inst-a", Generation: "gen-a"}); res.Status != "expired" {
		t.Fatalf("cancelled instance tx = %+v", res)
	}
	if m4.ActiveCount() != 1 {
		t.Fatalf("instance cancel removed unrelated tx")
	}
	_ = b
	m4.Shutdown()
	if m4.ActiveCount() != 0 {
		t.Fatalf("shutdown retained tx")
	}
}
