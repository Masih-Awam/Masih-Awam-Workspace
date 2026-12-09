package nexus_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/nexus"
)

const (
	clientID = "workspace"
	secret   = "0123456789abcdef0123456789abcdef-secret"
)

type fakeNexus struct {
	srv    *httptest.Server
	key    *rsa.PrivateKey
	claims map[string]any
}

func newFake(t *testing.T) *fakeNexus {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeNexus{key: key}
	mux := http.NewServeMux()
	mux.HandleFunc("/oidc/jwks", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &key.PublicKey, KeyID: "k1", Algorithm: "RS256", Use: "sig"}}})
	})
	mux.HandleFunc("/oidc/token", func(w http.ResponseWriter, r *http.Request) {
		id, pw, ok := r.BasicAuth()
		if !ok || id != clientID || pw != url.QueryEscape(secret) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_ = r.ParseForm()
		if r.Form.Get("grant_type") == "refresh_token" {
			if r.Form.Get("refresh_token") != "r1" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "a2", "refresh_token": "r2", "expires_in": 600})
			return
		}
		signer, _ := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: jose.JSONWebKey{Key: key, KeyID: "k1"}}, nil)
		idToken, _ := jwt.Signed(signer).Claims(f.claims).Serialize()
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "a1", "refresh_token": "r1", "id_token": idToken, "expires_in": 600})
	})
	mux.HandleFunc("/api/me", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer a1" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"sub": "sub-1", "id": "sub-1", "email": "dev@masihawam.com"})
	})
	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)
	f.claims = map[string]any{
		"iss": f.srv.URL + "/oidc", "aud": clientID, "sub": "sub-1", "nonce": "n1",
		"exp": time.Now().Add(time.Minute).Unix(), "iat": time.Now().Unix(),
	}
	return f
}

func (f *fakeNexus) client() *nexus.Client {
	return nexus.New(nexus.Config{PublicURL: f.srv.URL, ClientID: clientID, ClientSecret: secret, RedirectURI: "http://ws.test/api/ai/callback"})
}

func TestAuthorizeURLAsksForAConsentedRefreshToken(t *testing.T) {
	u, err := url.Parse(newFake(t).client().AuthorizeURL("st", "no", "ch"))
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	if u.Path != "/oidc/auth" || q.Get("scope") != nexus.Scopes || q.Get("prompt") != "consent" ||
		q.Get("code_challenge_method") != "S256" || q.Get("client_id") != clientID ||
		!strings.Contains(nexus.Scopes, "ai:chat") || !strings.Contains(nexus.Scopes, "account:read") ||
		q.Get("resource") == "" || !strings.HasSuffix(q.Get("resource"), "/api") {
		t.Fatalf("authorize URL: %s", u)
	}
}

func TestExchangeVerifiesTheIDTokenAndReadsWhoItIs(t *testing.T) {
	f := newFake(t)
	tokens, who, err := f.client().Exchange(context.Background(), "code", "verifier", "n1")
	if err != nil {
		t.Fatal(err)
	}
	if tokens.Access != "a1" || tokens.Refresh != "r1" || who.Subject != "sub-1" || who.Email != "dev@masihawam.com" {
		t.Fatalf("got %+v %+v", tokens, who)
	}
	if time.Until(tokens.Expiry) < 9*time.Minute {
		t.Fatalf("expiry not taken from expires_in: %v", tokens.Expiry)
	}
}

func TestExchangeRejectsAForgedOrForeignIDToken(t *testing.T) {
	f := newFake(t)
	for name, change := range map[string]func(){
		"wrong nonce":    func() { f.claims["nonce"] = "other" },
		"wrong issuer":   func() { f.claims["iss"] = "https://evil.example/oidc" },
		"wrong audience": func() { f.claims["aud"] = "someone-else" },
		"expired":        func() { f.claims["exp"] = time.Now().Add(-time.Hour).Unix() },
	} {
		f = newFake(t)
		change()
		if _, _, err := f.client().Exchange(context.Background(), "code", "v", "n1"); !errors.Is(err, nexus.ErrIDToken) {
			t.Errorf("%s: err = %v, want ErrIDToken", name, err)
		}
	}
}

func TestRefreshRotatesAndRefusalIsUnauthorized(t *testing.T) {
	c := newFake(t).client()
	tokens, err := c.Refresh(context.Background(), "r1")
	if err != nil || tokens.Access != "a2" || tokens.Refresh != "r2" {
		t.Fatalf("refresh: %+v %v", tokens, err)
	}
	if _, err := c.Refresh(context.Background(), "stolen"); !errors.Is(err, nexus.ErrUnauthorized) {
		t.Fatalf("reused refresh token: %v, want ErrUnauthorized", err)
	}
}

func TestWrongClientSecretIsUnauthorized(t *testing.T) {
	f := newFake(t)
	c := nexus.New(nexus.Config{PublicURL: f.srv.URL, ClientID: clientID, ClientSecret: strings.Repeat("x", 40)})
	if _, err := c.Refresh(context.Background(), "r1"); !errors.Is(err, nexus.ErrUnauthorized) {
		t.Fatalf("err = %v", err)
	}
}

func TestSealerRoundTripsAndRefusesTampering(t *testing.T) {
	s, err := nexus.NewSealer(secret)
	if err != nil {
		t.Fatal(err)
	}
	sealed, err := s.Seal("refresh-token")
	if err != nil || strings.Contains(sealed, "refresh-token") || !strings.HasPrefix(sealed, "v1.") {
		t.Fatalf("sealed %q %v", sealed, err)
	}
	if out, err := s.Open(sealed); err != nil || out != "refresh-token" {
		t.Fatalf("open: %q %v", out, err)
	}
	other, _ := nexus.NewSealer(strings.Repeat("y", 40))
	if _, err := other.Open(sealed); !errors.Is(err, nexus.ErrUnsealable) {
		t.Fatal("another key opened it")
	}
	if _, err := s.Open(sealed[:len(sealed)-2] + "AA"); !errors.Is(err, nexus.ErrUnsealable) {
		t.Fatal("tampered value opened")
	}
}
