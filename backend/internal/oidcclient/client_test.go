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
	"testing"
	"time"
)

func TestSafeReturnTo(t *testing.T) {
	cases := map[string]string{
		"":                         "/projects",
		"   ":                      "/projects",
		"https://evil.example/foo": "/projects",
		"//evil.example/foo":       "/projects",
		"/\\evil":                  "/projects",
		"/login":                   "/projects",
		"/login?auth_error=x":      "/projects",
		"/api/v1/auth/login":       "/projects",
		"/api/v1/auth/callback":    "/projects",
		"/projects":                "/projects",
		"/projects/p1?tab=data":    "/projects/p1?tab=data",
	}
	for in, want := range cases {
		if got := SafeReturnTo(in); got != want {
			t.Fatalf("SafeReturnTo(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSealAndOpen(t *testing.T) {
	c, err := NewClient(Config{PublicOrigin: "http://localhost:8787"}, nil)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	sealed, err := c.Seal([]byte("hello-session"))
	if err != nil {
		t.Fatalf("Seal: %v", err)
	}
	plain, err := c.Open(sealed)
	if err != nil || string(plain) != "hello-session" {
		t.Fatalf("Open: %q %v", plain, err)
	}
	if _, err := c.Open("tampered!"); err == nil {
		t.Fatal("expected error for tampered token")
	}
}

func signTestJWT(t *testing.T, priv *rsa.PrivateKey, kid string, claims map[string]any) string {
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

func TestOIDCFlowExchangeAndVerify(t *testing.T) {
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("GenerateKey: %v", err)
	}
	const kid = "nexus-test-key"
	var srvURL string
	var currentNonce string

	mux := http.NewServeMux()
	mux.HandleFunc("/oidc/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(DiscoveryDoc{
			Issuer:                srvURL + "/oidc",
			AuthorizationEndpoint: srvURL + "/oidc/auth",
			TokenEndpoint:         srvURL + "/oidc/token",
			JWKSURI:               srvURL + "/oidc/jwks",
			UserinfoEndpoint:      srvURL + "/oidc/me",
			EndSessionEndpoint:    srvURL + "/oidc/session/end",
		})
	})
	mux.HandleFunc("/oidc/jwks", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(jwksResponse{
			Keys: []jwkKey{{
				Kty: "RSA",
				Kid: kid,
				Use: "sig",
				Alg: "RS256",
				N:   base64.RawURLEncoding.EncodeToString(priv.N.Bytes()),
				E:   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(priv.E)).Bytes()),
			}},
		})
	})
	mux.HandleFunc("/oidc/token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		if r.Form.Get("code") == "bad-nonce" {
			idTok := signTestJWT(t, priv, kid, map[string]any{
				"iss":   srvURL + "/oidc",
				"sub":   "usr-1",
				"aud":   "workspace",
				"exp":   time.Now().Add(time.Hour).Unix(),
				"nonce": "wrong-nonce",
			})
			_ = json.NewEncoder(w).Encode(map[string]string{"id_token": idTok})
			return
		}
		idTok := signTestJWT(t, priv, kid, map[string]any{
			"iss":            srvURL + "/oidc",
			"sub":            "usr-1",
			"aud":            "workspace",
			"exp":            time.Now().Add(time.Hour).Unix(),
			"nonce":          currentNonce,
			"name":           "Nexus User",
			"email":          "nexus@masihawam.com",
			"email_verified": true,
		})
		_ = json.NewEncoder(w).Encode(map[string]string{"access_token": "acc-1", "id_token": idTok})
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()
	srvURL = srv.URL

	client, err := NewClient(Config{
		Issuer:       srvURL + "/oidc",
		ClientID:     "workspace",
		RedirectURI:  "http://localhost:8787/api/v1/auth/callback",
		PublicOrigin: "http://localhost:8787",
	}, srv.Client())
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	tx, authURL, err := client.StartTransaction(context.Background(), "/projects/p1")
	if err != nil {
		t.Fatalf("StartTransaction: %v", err)
	}
	u, _ := url.Parse(authURL)
	if u.Query().Get("code_challenge_method") != "S256" || u.Query().Get("client_id") != "workspace" {
		t.Fatalf("unexpected authURL: %s", authURL)
	}
	currentNonce = tx.Nonce

	sess, err := client.ExchangeAndVerify(context.Background(), "good-code", tx.Verifier, tx.Nonce)
	if err != nil {
		t.Fatalf("ExchangeAndVerify: %v", err)
	}
	if sess.User.Sub != "usr-1" || sess.User.Email != "nexus@masihawam.com" || !sess.User.EmailVerified {
		t.Fatalf("unexpected user: %+v", sess.User)
	}

	if _, err := client.ExchangeAndVerify(context.Background(), "bad-nonce", tx.Verifier, tx.Nonce); err == nil {
		t.Fatal("expected nonce mismatch error")
	}

	// Verify ID token claim & alg rejections
	for name, claims := range map[string]map[string]any{
		"expired": {
			"iss": srvURL + "/oidc", "sub": "u1", "aud": "workspace",
			"exp": time.Now().Add(-time.Minute).Unix(), "nonce": tx.Nonce,
		},
		"wrong_iss": {
			"iss": "https://evil.example", "sub": "u1", "aud": "workspace",
			"exp": time.Now().Add(time.Hour).Unix(), "nonce": tx.Nonce,
		},
		"wrong_aud": {
			"iss": srvURL + "/oidc", "sub": "u1", "aud": "scores",
			"exp": time.Now().Add(time.Hour).Unix(), "nonce": tx.Nonce,
		},
		"future_nbf": {
			"iss": srvURL + "/oidc", "sub": "u1", "aud": "workspace",
			"nbf": time.Now().Add(10 * time.Minute).Unix(),
			"exp": time.Now().Add(time.Hour).Unix(), "nonce": tx.Nonce,
		},
	} {
		tok := signTestJWT(t, priv, kid, claims)
		doc, _ := client.Discover(context.Background())
		if _, err := client.verifyIDToken(context.Background(), doc, tok, tx.Nonce); err == nil {
			t.Fatalf("expected verifyIDToken failure for %s", name)
		}
	}

	// Reject alg=none
	noneHdr := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none","typ":"JWT"}`))
	nonePay := base64.RawURLEncoding.EncodeToString([]byte(`{"iss":"` + srvURL + `/oidc","sub":"u1","aud":"workspace","exp":9999999999}`))
	if doc, _ := client.Discover(context.Background()); true {
		if _, err := client.verifyIDToken(context.Background(), doc, noneHdr+"."+nonePay+".", ""); err == nil {
			t.Fatal("expected alg=none rejection")
		}
	}

	endURL := client.BuildEndSessionURL(context.Background(), sess.IDToken)
	if !strings.Contains(endURL, "post_logout_redirect_uri=") || !strings.Contains(endURL, "id_token_hint=") {
		t.Fatalf("unexpected end session URL: %s", endURL)
	}
}

func TestLoadConfigFromEnvDefaultIssuer(t *testing.T) {
	t.Run("unset env uses official HTTPS issuer and defaults", func(t *testing.T) {
		t.Setenv("OIDC_ISSUER", "")
		t.Setenv("NEXUS_OIDC_ISSUER", "")
		t.Setenv("OIDC_CLIENT_ID", "")
		t.Setenv("NEXUS_OIDC_CLIENT_ID", "")
		t.Setenv("OIDC_CLIENT_SECRET", "")
		t.Setenv("NEXUS_OIDC_CLIENT_SECRET", "")
		t.Setenv("OIDC_REDIRECT_URI", "")
		t.Setenv("NEXUS_OIDC_REDIRECT_URI", "")

		cfg := LoadConfigFromEnv("")
		if cfg.Issuer != "https://masihawam.com/oidc" {
			t.Fatalf("expected default issuer https://masihawam.com/oidc, got %q", cfg.Issuer)
		}
		if cfg.ClientID != "workspace" {
			t.Fatalf("expected default client_id workspace, got %q", cfg.ClientID)
		}
		if cfg.ClientSecret != "" {
			t.Fatalf("expected empty default client_secret, got %q", cfg.ClientSecret)
		}
		if cfg.RedirectURI != "http://localhost:8787/api/v1/auth/callback" {
			t.Fatalf("expected default redirect_uri http://localhost:8787/api/v1/auth/callback, got %q", cfg.RedirectURI)
		}
	})

	t.Run("blank whitespace and slash-only fall back to default", func(t *testing.T) {
		t.Setenv("OIDC_ISSUER", "   ")
		t.Setenv("NEXUS_OIDC_ISSUER", "\t\n")
		if cfg := LoadConfigFromEnv(""); cfg.Issuer != "https://masihawam.com/oidc" {
			t.Fatalf("expected default issuer for blank env, got %q", cfg.Issuer)
		}

		t.Setenv("OIDC_ISSUER", "///")
		if cfg := LoadConfigFromEnv(""); cfg.Issuer != "https://masihawam.com/oidc" {
			t.Fatalf("expected default issuer for slash-only env, got %q", cfg.Issuer)
		}
	})

	t.Run("precedence OIDC_ISSUER over NEXUS_OIDC_ISSUER and normalization", func(t *testing.T) {
		t.Setenv("OIDC_ISSUER", "  ")
		t.Setenv("NEXUS_OIDC_ISSUER", "  https://auth.example.com/oidc/  ")
		if cfg := LoadConfigFromEnv(""); cfg.Issuer != "https://auth.example.com/oidc" {
			t.Fatalf("expected NEXUS_OIDC_ISSUER fallback, got %q", cfg.Issuer)
		}

		t.Setenv("OIDC_ISSUER", " http://localhost:8790/oidc/ ")
		if cfg := LoadConfigFromEnv(""); cfg.Issuer != "http://localhost:8790/oidc" {
			t.Fatalf("expected OIDC_ISSUER precedence, got %q", cfg.Issuer)
		}
	})

	t.Run("custom publicOrigin updates redirectURI without changing default issuer", func(t *testing.T) {
		t.Setenv("OIDC_ISSUER", "")
		t.Setenv("NEXUS_OIDC_ISSUER", "")
		t.Setenv("OIDC_REDIRECT_URI", "")
		t.Setenv("NEXUS_OIDC_REDIRECT_URI", "")

		cfg := LoadConfigFromEnv("https://workspace.example.com/")
		if cfg.Issuer != "https://masihawam.com/oidc" {
			t.Fatalf("expected default issuer https://masihawam.com/oidc, got %q", cfg.Issuer)
		}
		if cfg.RedirectURI != "https://workspace.example.com/api/v1/auth/callback" {
			t.Fatalf("expected redirect_uri https://workspace.example.com/api/v1/auth/callback, got %q", cfg.RedirectURI)
		}
	})
}

func TestDiscoverValidation(t *testing.T) {
	newTestClient := func(t *testing.T, buildDoc func(baseURL string) DiscoveryDoc) (*Client, func()) {
		t.Helper()
		var srv *httptest.Server
		srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_ = json.NewEncoder(w).Encode(buildDoc(srv.URL))
		}))
		client, err := NewClient(Config{
			Issuer:       srv.URL + "/oidc",
			ClientID:     "workspace",
			RedirectURI:  "http://localhost:8787/api/v1/auth/callback",
			PublicOrigin: "http://localhost:8787",
		}, srv.Client())
		if err != nil {
			srv.Close()
			t.Fatalf("NewClient: %v", err)
		}
		return client, srv.Close
	}

	t.Run("exact issuer match succeeds", func(t *testing.T) {
		client, closeSrv := newTestClient(t, func(baseURL string) DiscoveryDoc {
			return DiscoveryDoc{
				Issuer:                baseURL + "/oidc",
				AuthorizationEndpoint: baseURL + "/oidc/auth",
				TokenEndpoint:         baseURL + "/oidc/token",
				JWKSURI:               baseURL + "/oidc/jwks",
			}
		})
		defer closeSrv()

		doc, err := client.Discover(context.Background())
		if err != nil {
			t.Fatalf("expected exact-match discovery to succeed, got %v", err)
		}
		if doc.AuthorizationEndpoint == "" || doc.TokenEndpoint == "" || doc.JWKSURI == "" {
			t.Fatalf("expected populated discovery endpoints, got %+v", doc)
		}
	})

	negativeCases := []struct {
		name     string
		buildDoc func(baseURL string) DiscoveryDoc
	}{
		{
			name: "missing or empty issuer",
			buildDoc: func(baseURL string) DiscoveryDoc {
				return DiscoveryDoc{
					Issuer:                "",
					AuthorizationEndpoint: baseURL + "/oidc/auth",
					TokenEndpoint:         baseURL + "/oidc/token",
					JWKSURI:               baseURL + "/oidc/jwks",
				}
			},
		},
		{
			name: "trailing slash non-identical issuer",
			buildDoc: func(baseURL string) DiscoveryDoc {
				return DiscoveryDoc{
					Issuer:                baseURL + "/oidc/",
					AuthorizationEndpoint: baseURL + "/oidc/auth",
					TokenEndpoint:         baseURL + "/oidc/token",
					JWKSURI:               baseURL + "/oidc/jwks",
				}
			},
		},
		{
			name: "whitespace padded non-identical issuer",
			buildDoc: func(baseURL string) DiscoveryDoc {
				return DiscoveryDoc{
					Issuer:                " " + baseURL + "/oidc",
					AuthorizationEndpoint: baseURL + "/oidc/auth",
					TokenEndpoint:         baseURL + "/oidc/token",
					JWKSURI:               baseURL + "/oidc/jwks",
				}
			},
		},
		{
			name: "case variant non-identical issuer",
			buildDoc: func(baseURL string) DiscoveryDoc {
				return DiscoveryDoc{
					Issuer:                strings.ToUpper(baseURL) + "/oidc",
					AuthorizationEndpoint: baseURL + "/oidc/auth",
					TokenEndpoint:         baseURL + "/oidc/token",
					JWKSURI:               baseURL + "/oidc/jwks",
				}
			},
		},
		{
			name: "different origin issuer",
			buildDoc: func(baseURL string) DiscoveryDoc {
				return DiscoveryDoc{
					Issuer:                "https://evil.example/oidc",
					AuthorizationEndpoint: baseURL + "/oidc/auth",
					TokenEndpoint:         baseURL + "/oidc/token",
					JWKSURI:               baseURL + "/oidc/jwks",
				}
			},
		},
		{
			name: "missing authorization_endpoint",
			buildDoc: func(baseURL string) DiscoveryDoc {
				return DiscoveryDoc{
					Issuer:        baseURL + "/oidc",
					TokenEndpoint: baseURL + "/oidc/token",
					JWKSURI:       baseURL + "/oidc/jwks",
				}
			},
		},
		{
			name: "missing token_endpoint",
			buildDoc: func(baseURL string) DiscoveryDoc {
				return DiscoveryDoc{
					Issuer:                baseURL + "/oidc",
					AuthorizationEndpoint: baseURL + "/oidc/auth",
					JWKSURI:               baseURL + "/oidc/jwks",
				}
			},
		},
		{
			name: "missing jwks_uri",
			buildDoc: func(baseURL string) DiscoveryDoc {
				return DiscoveryDoc{
					Issuer:                baseURL + "/oidc",
					AuthorizationEndpoint: baseURL + "/oidc/auth",
					TokenEndpoint:         baseURL + "/oidc/token",
				}
			},
		},
	}

	for _, tc := range negativeCases {
		t.Run(tc.name, func(t *testing.T) {
			client, closeSrv := newTestClient(t, tc.buildDoc)
			defer closeSrv()

			_, err := client.Discover(context.Background())
			if !errors.Is(err, ErrOIDCUnavailable) {
				t.Fatalf("expected ErrOIDCUnavailable for %s, got %v", tc.name, err)
			}
		})
	}
}
