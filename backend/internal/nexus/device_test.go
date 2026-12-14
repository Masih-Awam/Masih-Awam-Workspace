package nexus_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/nexus"
)

func TestConnectMode(t *testing.T) {
	cases := []struct {
		name string
		cfg  nexus.Config
		want string
	}{
		{"loopback localhost", nexus.Config{PublicURL: "https://nexus.test", ClientID: "workspace", RedirectURI: "http://localhost:8787/api/v1/ai/callback"}, nexus.ConnectModeRedirect},
		{"loopback 127.0.0.1", nexus.Config{PublicURL: "https://nexus.test", ClientID: "workspace", RedirectURI: "http://127.0.0.1:8787/api/v1/ai/callback"}, nexus.ConnectModeRedirect},
		{"loopback ipv6", nexus.Config{PublicURL: "https://nexus.test", ClientID: "workspace", RedirectURI: "http://[::1]:8787/api/v1/ai/callback"}, nexus.ConnectModeRedirect},
		{"tailscale public client", nexus.Config{PublicURL: "https://nexus.test", ClientID: "workspace", RedirectURI: "http://100.99.88.53:8787/api/v1/ai/callback"}, nexus.ConnectModeDevice},
		{"custom https domain public client", nexus.Config{PublicURL: "https://nexus.test", ClientID: "workspace", RedirectURI: "https://ws.example.com/api/v1/ai/callback"}, nexus.ConnectModeDevice},
		{"confidential client", nexus.Config{PublicURL: "https://nexus.test", ClientID: "workspace", ClientSecret: strings.Repeat("s", 32), RedirectURI: "http://100.99.88.53:8787/api/v1/ai/callback"}, nexus.ConnectModeRedirect},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := nexus.New(tc.cfg)
			if got := c.ConnectMode(); got != tc.want {
				t.Fatalf("ConnectMode() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestStartAndPollDeviceFlow(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	jwk := jose.JSONWebKey{Key: &key.PublicKey, KeyID: "k1", Algorithm: string(jose.RS256), Use: "sig"}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: key}, (&jose.SignerOptions{}).WithHeader("kid", "k1"))
	if err != nil {
		t.Fatal(err)
	}

	var pollState string
	var srvURL string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/oidc/device/auth":
			_ = r.ParseForm()
			if r.FormValue("client_id") != "workspace" {
				http.Error(w, "bad client", http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"device_code":               "dev-code-123",
				"user_code":                 "ABCD-EFGH",
				"verification_uri":          srvURL + "/oidc/device",
				"verification_uri_complete": srvURL + "/oidc/device?user_code=ABCD-EFGH",
				"expires_in":                600,
				"interval":                  5,
			})
		case "/oidc/token":
			_ = r.ParseForm()
			if r.FormValue("grant_type") != nexus.DeviceCodeGrant {
				http.Error(w, "bad grant", http.StatusBadRequest)
				return
			}
			switch pollState {
			case "pending":
				w.WriteHeader(http.StatusBadRequest)
				_ = json.NewEncoder(w).Encode(map[string]string{"error": "authorization_pending"})
			case "slow_down":
				w.WriteHeader(http.StatusBadRequest)
				_ = json.NewEncoder(w).Encode(map[string]string{"error": "slow_down"})
			case "denied":
				w.WriteHeader(http.StatusBadRequest)
				_ = json.NewEncoder(w).Encode(map[string]string{"error": "access_denied"})
			case "expired":
				w.WriteHeader(http.StatusBadRequest)
				_ = json.NewEncoder(w).Encode(map[string]string{"error": "expired_token"})
			case "no_refresh":
				_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "at-1", "expires_in": 600})
			case "ok":
				idTok, _ := jwt.Signed(signer).Claims(jwt.Claims{
					Issuer:   srvURL + "/oidc",
					Subject:  "user-42",
					Audience: jwt.Audience{"workspace"},
					Expiry:   jwt.NewNumericDate(time.Now().Add(10 * time.Minute)),
					IssuedAt: jwt.NewNumericDate(time.Now()),
				}).Serialize()
				_ = json.NewEncoder(w).Encode(map[string]any{
					"access_token":  "at-ok",
					"refresh_token": "rt-ok",
					"id_token":      idTok,
					"expires_in":    600,
				})
			}
		case "/oidc/jwks":
			_ = json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{jwk}})
		case "/api/v1/me":
			if r.Header.Get("Authorization") != "Bearer at-ok" {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"sub": "user-42", "email": "u@masihawam.com"})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	srvURL = srv.URL

	client := nexus.New(nexus.Config{PublicURL: srvURL, ClientID: "workspace", RedirectURI: "http://100.99.88.53:8787/api/v1/ai/callback"})
	ctx := context.Background()

	auth, err := client.StartDeviceAuth(ctx)
	if err != nil {
		t.Fatalf("StartDeviceAuth: %v", err)
	}
	if auth.UserCode != "ABCD-EFGH" || auth.DeviceCode != "dev-code-123" || auth.Interval != 5 {
		t.Fatalf("unexpected DeviceAuth: %+v", auth)
	}

	for _, tc := range []struct {
		state string
		want  error
	}{
		{"pending", nexus.ErrAuthPending},
		{"slow_down", nexus.ErrSlowDown},
		{"denied", nexus.ErrAccessDenied},
		{"expired", nexus.ErrExpiredToken},
		{"no_refresh", nexus.ErrUnavailable},
	} {
		pollState = tc.state
		_, _, err := client.PollDevice(ctx, auth.DeviceCode)
		if !errors.Is(err, tc.want) {
			t.Fatalf("state %s: err = %v, want %v", tc.state, err, tc.want)
		}
	}

	pollState = "ok"
	tok, who, err := client.PollDevice(ctx, auth.DeviceCode)
	if err != nil {
		t.Fatalf("PollDevice ok: %v", err)
	}
	if tok.Access != "at-ok" || tok.Refresh != "rt-ok" || who.Subject != "user-42" || who.Email != "u@masihawam.com" {
		t.Fatalf("unexpected result: tok=%+v who=%+v", tok, who)
	}
}

func TestStartDeviceAuthRejectsForeignVerificationURI(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"device_code":      "d1",
			"user_code":        "ABCD-EFGH",
			"verification_uri": "https://evil.example/phish",
		})
	}))
	defer srv.Close()

	client := nexus.New(nexus.Config{PublicURL: srv.URL, ClientID: "workspace", RedirectURI: "http://100.99.88.53:8787/api/v1/ai/callback"})
	if _, err := client.StartDeviceAuth(context.Background()); !errors.Is(err, nexus.ErrUnavailable) {
		t.Fatalf("expected ErrUnavailable for foreign verification_uri, got %v", err)
	}
}
