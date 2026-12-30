package httpapi_test

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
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

	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/oidc"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/oidcclient"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
)

const desktopIssuer = "http://localhost:8787"

var testDeviceSessionSecret = bytes.Repeat([]byte{0x42}, 32)

func openTestBrowserCredentialID(t *testing.T, sealed string) string {
	t.Helper()
	client, err := oidcclient.NewClient(oidcclient.Config{SessionSecret: testDeviceSessionSecret}, nil)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := client.Open(sealed)
	if err != nil {
		t.Fatalf("open browser credential: %v", err)
	}
	var payload struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(plain, &payload); err != nil || payload.ID == "" {
		t.Fatalf("decode browser credential: %v %+v", err, payload)
	}
	return payload.ID
}

func openTestSSOSession(t *testing.T, sealed string) oidcclient.AuthSession {
	t.Helper()
	client, err := oidcclient.NewClient(oidcclient.Config{SessionSecret: testDeviceSessionSecret}, nil)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := client.Open(sealed)
	if err != nil {
		t.Fatalf("open sealed test session: %v", err)
	}
	var sess oidcclient.AuthSession
	if err := json.Unmarshal(plain, &sess); err != nil {
		t.Fatalf("decode test session: %v", err)
	}
	return sess
}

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
	priv *rsa.PrivateKey
	url  string
	kid  string

	mu                 sync.Mutex
	mode               string
	deviceAuthCalls    int
	tokenCalls         int
	revocationCalls    int
	lastStartForm      url.Values
	lastTokenForm      url.Values
	lastRevocationForm url.Values
	includeIDToken     bool
	includeRefresh     bool
	expiresIn          int
	interval           int
	verificationURI    string
	userSub            string
	userEmail          string
	userName           string
	emailVerified      bool
	userinfoSub        string
	lastAccessToken    string
	idTokenIssuer      string
	idTokenAudience    string
	idTokenSub         string
	idTokenExpOffset   time.Duration
	idTokenIatOffset   time.Duration
	tokenStatus        int
	tokenRetryAfter    string
	userinfoStatus     int
	lastIDToken        string
	blockDeviceAuth    chan struct{}
	deviceAuthEntered  chan struct{}
	blockToken         chan struct{}
	tokenEntered       chan struct{}
	blockTokenFirst    bool
}

func signTestJWT(t *testing.T, priv *rsa.PrivateKey, kid string, claims map[string]any) string {
	t.Helper()
	header, _ := json.Marshal(map[string]any{"alg": "RS256", "typ": "JWT", "kid": kid})
	payload, _ := json.Marshal(claims)
	signingInput := base64.RawURLEncoding.EncodeToString(header) + "." + base64.RawURLEncoding.EncodeToString(payload)
	sum := sha256.Sum256([]byte(signingInput))
	sig, err := rsa.SignPKCS1v15(rand.Reader, priv, crypto.SHA256, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	return signingInput + "." + base64.RawURLEncoding.EncodeToString(sig)
}

func newFakeNexus(t *testing.T) *fakeNexus {
	t.Helper()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeNexus{
		priv:            priv,
		kid:             "test-k1",
		mode:            "pending",
		includeIDToken:  true,
		includeRefresh:  true,
		expiresIn:       600,
		interval:        1,
		userSub:         "11111111-1111-4111-8111-111111111111",
		userEmail:       "member@masihawam.com",
		userName:        "Nexus Member",
		emailVerified:   true,
		lastAccessToken: "test-access-token",
		idTokenAudience: "workspace",
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/oidc/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(oidcclient.DiscoveryDoc{
			Issuer:                      f.url + "/oidc",
			DeviceAuthorizationEndpoint: f.url + "/oidc/device/auth",
			TokenEndpoint:               f.url + "/oidc/token",
			RevocationEndpoint:          f.url + "/oidc/revocation",
			JWKSURI:                     f.url + "/oidc/jwks",
			UserinfoEndpoint:            f.url + "/oidc/me",
		})
	})
	mux.HandleFunc("/oidc/jwks", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]any{{
			"kty": "RSA", "kid": f.kid, "use": "sig", "alg": "RS256",
			"n": base64.RawURLEncoding.EncodeToString(priv.N.Bytes()),
			"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(priv.E)).Bytes()),
		}}})
	})
	mux.HandleFunc("/oidc/device/auth", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		_ = r.ParseForm()
		f.mu.Lock()
		f.deviceAuthCalls++
		f.lastStartForm = r.PostForm.Clone()
		uri := f.verificationURI
		if uri == "" {
			uri = f.url + "/oidc/device"
		}
		interval := f.interval
		expiresIn := f.expiresIn
		blockStart := f.blockDeviceAuth
		startEntered := f.deviceAuthEntered
		f.mu.Unlock()
		if blockStart != nil && startEntered != nil {
			select {
			case startEntered <- struct{}{}:
			default:
			}
			select {
			case <-blockStart:
			case <-r.Context().Done():
				return
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"device_code":      "device-code-secret-1",
			"user_code":        "ABCD-EFGH",
			"verification_uri": uri,
			"expires_in":       expiresIn,
			"interval":         interval,
		})
	})
	mux.HandleFunc("/oidc/token", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		_ = r.ParseForm()
		f.mu.Lock()
		f.tokenCalls++
		f.lastTokenForm = r.PostForm.Clone()
		mode := f.mode
		statusOverride := f.tokenStatus
		retryAfter := f.tokenRetryAfter
		includeID := f.includeIDToken
		includeRefresh := f.includeRefresh
		access := f.lastAccessToken
		sub := f.userSub
		email := f.userEmail
		name := f.userName
		verified := f.emailVerified
		idIss := f.idTokenIssuer
		if idIss == "" {
			idIss = f.url + "/oidc"
		}
		idAud := f.idTokenAudience
		idSub := f.idTokenSub
		if idSub == "" {
			idSub = sub
		}
		expOffset := f.idTokenExpOffset
		iatOffset := f.idTokenIatOffset
		private := f.priv
		kid := f.kid
		blockPoll := f.blockToken
		pollEntered := f.tokenEntered
		blockFirst := f.blockTokenFirst
		callNumber := f.tokenCalls
		f.mu.Unlock()
		if blockPoll != nil && pollEntered != nil && (!blockFirst || callNumber == 1) {
			select {
			case pollEntered <- struct{}{}:
			default:
			}
			select {
			case <-blockPoll:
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
		switch mode {
		case "pending":
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"authorization_pending"}`))
			return
		case "slow_down":
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"slow_down"}`))
			return
		case "deny":
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"access_denied"}`))
			return
		case "expired":
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"expired_token"}`))
			return
		case "malformed":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{bad`))
			return
		case "redirect":
			http.Redirect(w, r, "https://evil.example/steal", http.StatusFound)
			return
		case "oversized":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"access_token":"` + strings.Repeat("a", 200000) + `"}`))
			return
		case "approved":
		default:
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		resp := map[string]any{
			"access_token": access,
			"token_type":   "Bearer",
			"expires_in":   600,
			"scope":        "openid email profile",
		}
		if includeRefresh {
			resp["refresh_token"] = "test-refresh-token"
		}
		if includeID {
			expSeconds := time.Now().Add(time.Hour + expOffset).Unix()
			iatSeconds := time.Now().Add(iatOffset).Unix()
			idTok := signTestJWT(t, private, kid, map[string]any{
				"iss": idIss, "sub": idSub, "aud": idAud,
				"exp": expSeconds, "iat": iatSeconds,
				"email": email, "email_verified": verified, "name": name,
			})
			resp["id_token"] = idTok
			f.mu.Lock()
			f.lastIDToken = idTok
			f.mu.Unlock()
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	})
	mux.HandleFunc("/oidc/me", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		statusOverride := f.userinfoStatus
		sub := f.userSub
		if f.userinfoSub != "" {
			sub = f.userinfoSub
		}
		email := f.userEmail
		name := f.userName
		verified := f.emailVerified
		expected := "Bearer " + f.lastAccessToken
		f.mu.Unlock()
		if statusOverride != 0 {
			w.WriteHeader(statusOverride)
			return
		}
		if r.Header.Get("Authorization") != expected {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"sub": sub, "email": email, "name": name, "email_verified": verified,
		})
	})
	mux.HandleFunc("/oidc/revocation", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		f.mu.Lock()
		f.revocationCalls++
		f.lastRevocationForm = r.PostForm.Clone()
		f.mu.Unlock()
		w.WriteHeader(http.StatusOK)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	f.url = srv.URL
	return f
}

func (f *fakeNexus) setMode(mode string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.mode = mode
}

func (f *fakeNexus) setTokenStatus(status int, retryAfter string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.tokenStatus = status
	f.tokenRetryAfter = retryAfter
}

func (f *fakeNexus) setIDToken(include bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.includeIDToken = include
}

func (f *fakeNexus) setUser(sub, email, name string, verified bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.userSub = sub
	f.userEmail = email
	f.userName = name
	f.emailVerified = verified
}

func nexusHTTPClient() *http.Client { return &http.Client{Timeout: 5 * time.Second} }

func newDeviceHTTPEnv(t *testing.T, nexus *fakeNexus, publicOrigin string, extra httpapi.Options) *fiber.App {
	t.Helper()
	return newDeviceHTTPEnvWithSetup(t, nexus, publicOrigin, extra, nil)
}

func newDeviceHTTPEnvWithSetup(t *testing.T, nexus *fakeNexus, publicOrigin string, extra httpapi.Options, setup func(repo *store.Repo, dir string, extra httpapi.Options) httpapi.Options) *fiber.App {
	t.Helper()
	ctx := context.Background()
	dir := t.TempDir()
	db, err := store.Open("sqlite", filepath.Join(dir, "device.db"))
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
	if setup != nil {
		extra = setup(repo, dir, extra)
	}
	keys, err := oidc.LoadKeys(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	rp, err := oidcclient.NewClient(oidcclient.Config{
		Issuer:        nexus.url + "/oidc",
		PublicOrigin:  publicOrigin,
		SessionSecret: testDeviceSessionSecret,
	}, nexusHTTPClient())
	if err != nil {
		t.Fatal(err)
	}
	if extra.LoginLimit == 0 {
		extra.LoginLimit = 1000
	}
	if extra.TokenLimit == 0 {
		extra.TokenLimit = 1000
	}
	extra.OIDCRP = rp
	svc := oidc.NewService(repo, keys, oidc.DefaultOptions(publicOrigin))
	return httpapi.New(svc, extra)
}

func newDesktopHTTPEnv(t *testing.T, nexus *fakeNexus, extra httpapi.Options) *fiber.App {
	t.Helper()
	return newDeviceHTTPEnv(t, nexus, desktopIssuer, extra)
}
