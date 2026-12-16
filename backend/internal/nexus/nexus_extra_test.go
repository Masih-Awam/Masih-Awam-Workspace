package nexus_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/nexus"
)

func TestCallPublicTraceAndErrors(t *testing.T) {
	var seenTrace, seenReqID string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenTrace = r.Header.Get("traceparent")
		seenReqID = r.Header.Get("X-Request-Id")
		switch r.URL.Path {
		case "/api/chat":
			_, _ = w.Write([]byte(`ok`))
		case "/public/logo.svg":
			if r.Header.Get("Authorization") != "" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			_, _ = w.Write([]byte(`<svg/>`))
		default:
			w.WriteHeader(http.StatusInternalServerError)
		}
	}))
	defer srv.Close()

	c := nexus.New(nexus.Config{PublicURL: srv.URL, ClientID: clientID})
	ctx := nexus.WithTraceContext(context.Background(), "00-1234-5678-01", "req-99")
	if th, ok := nexus.TraceFromContext(ctx); !ok || th.Traceparent != "00-1234-5678-01" || th.RequestID != "req-99" {
		t.Fatalf("TraceFromContext failed: %+v %v", th, ok)
	}
	if _, ok := nexus.TraceFromContext(context.Background()); ok {
		t.Fatal("expected false without trace context")
	}

	resp, err := c.Call(ctx, http.MethodPost, "/api/chat", "tok", []byte(`{"q":1}`))
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if seenTrace != "00-1234-5678-01" || seenReqID != "req-99" {
		t.Fatalf("trace headers missing: %q %q", seenTrace, seenReqID)
	}

	pubResp, err := c.Public(ctx, "/public/logo.svg")
	if err != nil || pubResp.StatusCode != http.StatusOK {
		t.Fatalf("Public failed: %+v %v", pubResp, err)
	}
	_ = pubResp.Body.Close()

	// Unavailable server
	dead := httptest.NewServer(http.NotFoundHandler())
	dead.Close()
	dc := nexus.New(nexus.Config{PublicURL: dead.URL, ClientID: clientID})
	if _, err := dc.Call(ctx, http.MethodGet, "/x", "a", nil); !errors.Is(err, nexus.ErrUnavailable) {
		t.Fatal("expected ErrUnavailable on Call")
	}
	if _, err := dc.Public(ctx, "/x"); !errors.Is(err, nexus.ErrUnavailable) {
		t.Fatal("expected ErrUnavailable on Public")
	}
	if err := dc.Revoke(ctx, "r"); !errors.Is(err, nexus.ErrUnavailable) {
		t.Fatal("expected ErrUnavailable on Revoke")
	}
	if _, err := dc.StartDeviceAuth(ctx); !errors.Is(err, nexus.ErrUnavailable) {
		t.Fatal("expected ErrUnavailable on StartDeviceAuth")
	}
	if _, _, err := dc.PollDevice(ctx, "d1"); !errors.Is(err, nexus.ErrUnavailable) {
		t.Fatal("expected ErrUnavailable on PollDevice")
	}
}

func TestExchangeAndDeviceEdgeBranches(t *testing.T) {
	ctx := context.Background()
	c := newFake(t).client()

	// Empty nonce rejected immediately
	if _, _, err := c.Exchange(ctx, "c", "v", ""); !errors.Is(err, nexus.ErrIDToken) {
		t.Fatal("empty nonce must return ErrIDToken")
	}
	// Empty device code returns ErrExpiredToken
	if _, _, err := c.PollDevice(ctx, ""); !errors.Is(err, nexus.ErrExpiredToken) {
		t.Fatal("empty device code must return ErrExpiredToken")
	}

	// Custom server testing key rotation refresh, subject mismatch, missing refresh_token, invalid status codes
	k1, _ := rsa.GenerateKey(rand.Reader, 2048)
	k2, _ := rsa.GenerateKey(rand.Reader, 2048)
	jwksCalls := 0
	var mode string
	var srvURL string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/oidc/jwks":
			jwksCalls++
			if jwksCalls == 1 {
				_ = json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &k1.PublicKey, KeyID: "k1", Algorithm: "RS256", Use: "sig"}}})
				return
			}
			_ = json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &k2.PublicKey, KeyID: "k2", Algorithm: "RS256", Use: "sig"}}})
		case "/oidc/token":
			switch mode {
			case "500":
				w.WriteHeader(http.StatusInternalServerError)
			case "bad_json":
				_, _ = w.Write([]byte("{bad"))
			case "no_refresh":
				_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "at", "expires_in": 0})
			case "bad_id_tok":
				_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "at", "refresh_token": "rt", "id_token": "nope"})
			case "401":
				w.WriteHeader(http.StatusUnauthorized)
			case "bad_oauth":
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
			case "rotated_ok":
				signer, _ := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: k2}, (&jose.SignerOptions{}).WithHeader("kid", "k2"))
				idTok, _ := jwt.Signed(signer).Claims(map[string]any{
					"iss": srvURL + "/oidc", "aud": clientID, "sub": "sub-2", "nonce": "n1",
					"exp": time.Now().Add(time.Minute).Unix(),
				}).Serialize()
				_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "at", "refresh_token": "rt", "id_token": idTok})
			}
		case "/api/v1/me":
			switch mode {
			case "rotated_ok":
				_, _ = w.Write([]byte(`{"id":"other-sub"}`))
			default:
				w.WriteHeader(http.StatusBadGateway)
			}
		case "/oidc/device/auth":
			switch mode {
			case "401":
				w.WriteHeader(http.StatusUnauthorized)
			case "500":
				w.WriteHeader(http.StatusInternalServerError)
			case "bad_json":
				_, _ = w.Write([]byte("{"))
			case "bad_complete":
				_ = json.NewEncoder(w).Encode(map[string]any{
					"device_code":               "d",
					"user_code":                 "U",
					"verification_uri":          srvURL + "/oidc/device",
					"verification_uri_complete": "https://evil.example/phish",
				})
			}
		}
	}))
	defer srv.Close()
	srvURL = srv.URL

	rc := nexus.New(nexus.Config{PublicURL: srvURL, ClientID: clientID, ClientSecret: secret, RedirectURI: "http://ws.test/cb"})

	for _, m := range []string{"500", "bad_json", "no_refresh", "bad_id_tok"} {
		mode = m
		if _, _, err := rc.Exchange(ctx, "c", "v", "n1"); err == nil {
			t.Errorf("Exchange mode %s must fail", m)
		}
	}

	mode = "rotated_ok"
	// First Exchange loads k1 into cache, then sees k2, refreshes JWKS, verifies id_token, hits userinfo mismatch!
	if _, _, err := rc.Exchange(ctx, "c", "v", "n1"); !errors.Is(err, nexus.ErrIDToken) {
		t.Fatalf("expected ErrIDToken on subject mismatch after key rotation, got %v", err)
	}

	for _, m := range []string{"401", "500", "bad_json", "bad_complete"} {
		mode = m
		if _, err := rc.StartDeviceAuth(ctx); err == nil {
			t.Errorf("StartDeviceAuth mode %s must fail", m)
		}
	}
	for _, m := range []string{"401", "500", "bad_json", "bad_oauth", "bad_id_tok", "rotated_ok"} {
		mode = m
		if _, _, err := rc.PollDevice(ctx, "d1"); err == nil {
			t.Errorf("PollDevice mode %s must fail", m)
		}
	}
}

func TestSealerAndKeyFileErrors(t *testing.T) {
	s, _ := nexus.NewSealer(secret)
	for _, bad := range []string{"", "v2.a.b", "v1.!!.b", "v1.AA.!!", "v1.AA.bb"} {
		if _, err := s.Open(bad); !errors.Is(err, nexus.ErrUnsealable) {
			t.Errorf("Open(%q) must return ErrUnsealable, got %v", bad, err)
		}
	}

	shortPath := filepath.Join(t.TempDir(), "short.key")
	_ = os.WriteFile(shortPath, []byte("short"), 0o600)
	if _, err := nexus.LoadOrCreateSealingKey(shortPath); err == nil {
		t.Fatal("short key file must fail")
	}

	dirAsFile := filepath.Join(t.TempDir(), "dirkey")
	_ = os.MkdirAll(dirAsFile, 0o700)
	if _, err := nexus.LoadOrCreateSealingKey(dirAsFile); err == nil {
		t.Fatal("directory as key file must fail")
	}
	_ = io.Discard
	_ = strings.TrimSpace
}
