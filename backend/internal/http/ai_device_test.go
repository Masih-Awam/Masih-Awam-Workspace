package httpapi_test

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/config"
	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/nexus"
)

func decodeMap(t *testing.T, r *http.Response) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal([]byte(readBody(r)), &out); err != nil {
		t.Fatalf("decode json: %v", err)
	}
	return out
}

func TestAIDeviceConnectFlow(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: key}, (&jose.SignerOptions{}).WithHeader("kid", "k1"))
	if err != nil {
		t.Fatal(err)
	}

	var pollMode string
	var srvURL string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/oidc/device/auth":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"device_code":               "secret-device-code",
				"user_code":                 "WXYZ-1234",
				"verification_uri":          srvURL + "/oidc/device",
				"verification_uri_complete": srvURL + "/oidc/device?user_code=WXYZ-1234",
				"expires_in":                600,
				"interval":                  5,
			})
		case "/oidc/token":
			switch pollMode {
			case "pending":
				w.WriteHeader(http.StatusBadRequest)
				_ = json.NewEncoder(w).Encode(map[string]string{"error": "authorization_pending"})
			case "slow_down":
				w.WriteHeader(http.StatusBadRequest)
				_ = json.NewEncoder(w).Encode(map[string]string{"error": "slow_down"})
			case "denied":
				w.WriteHeader(http.StatusBadRequest)
				_ = json.NewEncoder(w).Encode(map[string]string{"error": "access_denied"})
			case "ok":
				idTok, _ := jwt.Signed(signer).Claims(jwt.Claims{
					Issuer:   srvURL + "/oidc",
					Subject:  "sub-dev-1",
					Audience: jwt.Audience{"workspace"},
					Expiry:   jwt.NewNumericDate(time.Now().Add(10 * time.Minute)),
					IssuedAt: jwt.NewNumericDate(time.Now()),
				}).Serialize()
				_ = json.NewEncoder(w).Encode(map[string]any{
					"access_token":  "at-dev-1",
					"refresh_token": "rt-dev-1",
					"id_token":      idTok,
					"expires_in":    600,
				})
			}
		case "/oidc/jwks":
			_ = json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &key.PublicKey, KeyID: "k1", Algorithm: "RS256", Use: "sig"}}})
		case "/api/v1/me":
			_ = json.NewEncoder(w).Encode(map[string]string{"sub": "sub-dev-1", "email": "device@masihawam.com"})
		case "/oidc/token/revocation":
			w.WriteHeader(http.StatusOK)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	srvURL = srv.URL

	client := nexus.New(nexus.Config{
		PublicURL:   srvURL,
		ClientID:    "workspace",
		RedirectURI: "http://100.99.88.53:8787/api/v1/ai/callback",
	})
	e := newEnv(t, httpapi.Options{Nexus: client, NexusSecret: nexusSecret})
	login := e.apiLogin(loginBody(config.DefaultAdminEmail, configPassword), nil)
	if login.StatusCode != http.StatusNoContent {
		t.Fatalf("login = %d %s", login.StatusCode, readBody(login))
	}

	// Status reports connect_mode: "device" for non-loopback public client.
	st := e.apiCall("GET", "/api/v1/ai/status", "", nil)
	if st.StatusCode != 200 {
		t.Fatalf("status = %d", st.StatusCode)
	}
	stBody := decodeMap(t, st)
	if stBody["connect_mode"] != "device" || stBody["connected"] != false {
		t.Fatalf("unexpected status: %v", stBody)
	}

	// Start device flow: returns user_code & verification_uri, never exposes device_code.
	start := e.apiCall("POST", "/api/v1/ai/connect/device", "{}", nil)
	if start.StatusCode != 200 {
		t.Fatalf("start = %d %s", start.StatusCode, readBody(start))
	}
	rawStart := readBody(start)
	if strings.Contains(rawStart, "secret-device-code") {
		t.Fatalf("device_code leaked to browser: %s", rawStart)
	}
	if !strings.Contains(rawStart, "WXYZ-1234") {
		t.Fatalf("expected user_code in response: %s", rawStart)
	}

	// Pending poll.
	pollMode = "pending"
	b1 := decodeMap(t, e.apiCall("POST", "/api/v1/ai/connect/device/poll", "{}", nil))
	if b1["status"] != "pending" || b1["interval"] != float64(5) {
		t.Fatalf("pending poll = %v", b1)
	}

	// Slow down bumps interval by 5s.
	pollMode = "slow_down"
	b2 := decodeMap(t, e.apiCall("POST", "/api/v1/ai/connect/device/poll", "{}", nil))
	if b2["status"] != "pending" || b2["interval"] != float64(10) {
		t.Fatalf("slow_down poll = %v", b2)
	}

	// Complete.
	pollMode = "ok"
	b3 := decodeMap(t, e.apiCall("POST", "/api/v1/ai/connect/device/poll", "{}", nil))
	if b3["status"] != "connected" || b3["email"] != "device@masihawam.com" {
		t.Fatalf("connected poll = %v", b3)
	}

	// Status is now connected.
	st2Body := decodeMap(t, e.apiCall("GET", "/api/v1/ai/status", "", nil))
	if st2Body["connected"] != true || st2Body["email"] != "device@masihawam.com" {
		t.Fatalf("unexpected connected status: %v", st2Body)
	}

	// Denied clears cookie cleanly.
	_ = e.apiCall("POST", "/api/v1/ai/connect/device", "{}", nil)
	pollMode = "denied"
	b4 := decodeMap(t, e.apiCall("POST", "/api/v1/ai/connect/device/poll", "{}", nil))
	if b4["status"] != "denied" {
		t.Fatalf("denied poll = %v", b4)
	}
	// Polling again after cookie cleared reports expired.
	b5 := decodeMap(t, e.apiCall("POST", "/api/v1/ai/connect/device/poll", "{}", nil))
	if b5["status"] != "expired" {
		t.Fatalf("post-denied poll = %v", b5)
	}
}
