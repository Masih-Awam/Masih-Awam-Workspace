package nexus_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"errors"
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

func TestSealerMorePaths(t *testing.T) {
	if _, err := nexus.NewSealer("too-short"); err == nil {
		t.Fatal("expected NewSealer to reject <32 char secret")
	}

	// LoadOrCreateSealingKey: create new key in nested subdir, then read back identical key
	dir := t.TempDir()
	keyPath := filepath.Join(dir, "nested", "sealing.key")
	k1, err := nexus.LoadOrCreateSealingKey(keyPath)
	if err != nil || len(k1) < 32 {
		t.Fatalf("LoadOrCreateSealingKey create failed: %q err=%v", k1, err)
	}
	k2, err := nexus.LoadOrCreateSealingKey(keyPath)
	if err != nil || k2 != k1 {
		t.Fatalf("LoadOrCreateSealingKey reload mismatch: %q vs %q err=%v", k2, k1, err)
	}

	// Blocked parent file causes MkdirAll error
	blocker := filepath.Join(dir, "file-as-dir")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := nexus.LoadOrCreateSealingKey(filepath.Join(blocker, "child.key")); err == nil {
		t.Fatal("expected MkdirAll failure when parent path is a file")
	}
}

func TestClientPublicClientRefreshErrorsAndVerifyEdgeCases(t *testing.T) {
	ctx := context.Background()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}

	var mode string
	var srvURL string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/oidc/jwks":
			if mode == "bad_jwks" {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			_ = json.NewEncoder(w).Encode(jose.JSONWebKeySet{
				Keys: []jose.JSONWebKey{{Key: &priv.PublicKey, KeyID: "k1", Algorithm: "RS256", Use: "sig"}},
			})
		case "/oidc/token":
			switch mode {
			case "refresh_keep_old":
				_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "at-new", "expires_in": 120})
			case "refresh_fail":
				w.WriteHeader(http.StatusUnauthorized)
			case "unknown_kid":
				signer, _ := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: priv}, (&jose.SignerOptions{}).WithHeader("kid", "missing-kid"))
				tok, _ := jwt.Signed(signer).Claims(map[string]any{
					"iss": srvURL + "/oidc", "aud": clientID, "sub": "u1", "nonce": "n1",
					"exp": time.Now().Add(time.Minute).Unix(),
				}).Serialize()
				_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "at", "refresh_token": "rt", "id_token": tok})
			case "expired_tok":
				signer, _ := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: priv}, (&jose.SignerOptions{}).WithHeader("kid", "k1"))
				tok, _ := jwt.Signed(signer).Claims(map[string]any{
					"iss": srvURL + "/oidc", "aud": clientID, "sub": "u1", "nonce": "n1",
					"exp": time.Now().Add(-time.Hour).Unix(),
				}).Serialize()
				_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "at", "refresh_token": "rt", "id_token": tok})
			case "good_tok_bad_me":
				signer, _ := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: priv}, (&jose.SignerOptions{}).WithHeader("kid", "k1"))
				tok, _ := jwt.Signed(signer).Claims(map[string]any{
					"iss": srvURL + "/oidc", "aud": clientID, "sub": "u1", "nonce": "n1",
					"exp": time.Now().Add(time.Minute).Unix(),
				}).Serialize()
				_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "at", "refresh_token": "rt", "id_token": tok})
			}
		case "/api/v1/me":
			switch mode {
			case "good_tok_bad_me":
				_, _ = w.Write([]byte(`{bad-json`))
			default:
				_, _ = w.Write([]byte(`{"email":"no-sub@example.test"}`))
			}
		case "/oidc/token/revocation":
			if err := r.ParseForm(); err != nil || r.Form.Get("client_id") == "" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			w.WriteHeader(http.StatusOK)
		case "/oidc/device/auth":
			// Invalid verification URI (empty or wrong host)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"device_code":      "d1",
				"user_code":        "U1",
				"verification_uri": "",
			})
		}
	}))
	defer srv.Close()
	srvURL = srv.URL

	// Public client (no secret) exercises ClientSecret == "" branches in Refresh, Revoke, StartDeviceAuth, ConnectMode
	pub := nexus.New(nexus.Config{PublicURL: srvURL, ClientID: clientID, RedirectURI: "https://ws.example/cb"})
	if pub.ConnectMode() != nexus.ConnectModeDevice {
		t.Fatalf("expected device mode for https non-loopback public client, got %s", pub.ConnectMode())
	}
	if modeLoop := nexus.New(nexus.Config{PublicURL: srvURL, ClientID: clientID, RedirectURI: "http://127.0.0.1:3000/cb"}).ConnectMode(); modeLoop != nexus.ConnectModeRedirect {
		t.Fatalf("expected redirect mode for loopback public client, got %s", modeLoop)
	}
	if modeBad := nexus.New(nexus.Config{PublicURL: srvURL, ClientID: clientID, RedirectURI: "://bad"}).ConnectMode(); modeBad != nexus.ConnectModeDevice {
		t.Fatalf("expected device mode for bad URI, got %s", modeBad)
	}

	mode = "refresh_keep_old"
	toks, err := pub.Refresh(ctx, "orig-rt")
	if err != nil || toks.Access != "at-new" || toks.Refresh != "orig-rt" {
		t.Fatalf("Refresh keep-old failed: %+v err=%v", toks, err)
	}
	mode = "refresh_fail"
	if _, err := pub.Refresh(ctx, "orig-rt"); !errors.Is(err, nexus.ErrUnauthorized) {
		t.Fatalf("expected ErrUnauthorized on refresh failure, got %v", err)
	}
	if err := pub.Revoke(ctx, "orig-rt"); err != nil {
		t.Fatalf("public client Revoke failed: %v", err)
	}
	if _, err := pub.StartDeviceAuth(ctx); err == nil {
		t.Fatal("expected StartDeviceAuth failure on empty verification_uri")
	}

	// JWKS error & ID token validation edge cases
	mode = "bad_jwks"
	if _, _, err := pub.Exchange(ctx, "c", "v", "n1"); !errors.Is(err, nexus.ErrUnavailable) {
		t.Fatalf("expected ErrUnavailable on bad JWKS, got %v", err)
	}
	mode = "unknown_kid"
	if _, _, err := pub.Exchange(ctx, "c", "v", "n1"); !errors.Is(err, nexus.ErrIDToken) {
		t.Fatalf("expected ErrIDToken on unknown kid, got %v", err)
	}
	mode = "expired_tok"
	if _, _, err := pub.Exchange(ctx, "c", "v", "n1"); !errors.Is(err, nexus.ErrIDToken) {
		t.Fatalf("expected ErrIDToken on expired token, got %v", err)
	}
	mode = "good_tok_bad_me"
	if _, _, err := pub.Exchange(ctx, "c", "v", "n1"); !errors.Is(err, nexus.ErrUnavailable) {
		t.Fatalf("expected ErrUnavailable on malformed userinfo JSON, got %v", err)
	}

	// Invalid control byte in InternalURL exercises NewRequestWithContext error paths
	badURLClient := nexus.New(nexus.Config{PublicURL: "http://example.com", InternalURL: "http://\x7f", ClientID: clientID})
	if _, err := badURLClient.Call(ctx, http.MethodGet, "/x", "a", nil); err == nil {
		t.Fatal("expected request build error for Call")
	}
	if _, err := badURLClient.Public(ctx, "/x"); err == nil {
		t.Fatal("expected request build error for Public")
	}
	if err := badURLClient.Revoke(ctx, "r"); err == nil {
		t.Fatal("expected request build error for Revoke")
	}
	if _, err := badURLClient.StartDeviceAuth(ctx); err == nil {
		t.Fatal("expected request build error for StartDeviceAuth")
	}
	if _, _, err := badURLClient.PollDevice(ctx, "d1"); err == nil {
		t.Fatal("expected request build error for PollDevice")
	}
	if _, err := badURLClient.Refresh(ctx, "r"); err == nil {
		t.Fatal("expected request build error for Refresh")
	}

	// LoadOrCreateSealingKey edge cases: short key, directory path (non-ENOENT read error), file parent (mkdir error)
	tmp := t.TempDir()
	shortPath := filepath.Join(tmp, "short.key")
	if err := os.WriteFile(shortPath, []byte("too-short"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := nexus.LoadOrCreateSealingKey(shortPath); err == nil {
		t.Fatal("expected error for short sealing key")
	}
	dirPath := filepath.Join(tmp, "dir.key")
	if err := os.MkdirAll(dirPath, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := nexus.LoadOrCreateSealingKey(dirPath); err == nil {
		t.Fatal("expected error when sealing key path is a directory")
	}
	if _, err := nexus.LoadOrCreateSealingKey(filepath.Join(shortPath, "nested.key")); err == nil {
		t.Fatal("expected mkdir error when parent is a file")
	}
	_ = strings.Contains
}
