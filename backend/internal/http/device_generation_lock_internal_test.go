package httpapi

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"

	githubsvc "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/github"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/oidcclient"
)

func TestDesktopGenerationRotationSharesGitHubPersistenceLock(t *testing.T) {
	rp, err := oidcclient.NewClient(oidcclient.Config{
		Issuer:        "http://127.0.0.1:9/oidc",
		PublicOrigin:  "http://localhost:8787",
		SessionSecret: []byte("0123456789abcdef0123456789abcdef"),
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	registry := newDesktopSessionRegistry()
	s := &server{oidcRP: rp, desktopSessions: registry}
	instanceID := strings.Repeat("i", 32)
	oldGen := strings.Repeat("g", 32)
	oldSessionHash := "old-session-hash"
	oldUser := "user-1"
	activated, ok, err := registry.activateGeneration(instanceID, "bootstrap", oldGen, oldSessionHash, oldUser, time.Now().UTC().Add(time.Hour))
	if err != nil || !ok || activated != oldGen {
		t.Fatalf("activate old generation = %q ok=%v err=%v", activated, ok, err)
	}

	credsRaw, _ := json.Marshal(desktopInstanceCreds{InstanceID: instanceID, Generation: oldGen})
	sealedDesktop, err := rp.Seal(credsRaw)
	if err != nil {
		t.Fatal(err)
	}
	app := fiber.New()
	app.Post("/finish", func(c *fiber.Ctx) error {
		sess := &oidcclient.AuthSession{
			User:       oidcclient.AuthUser{Sub: oldUser, Email: "user@example.com", Name: "User"},
			Issuer:     rp.Config().Issuer,
			Provenance: oidcclient.SessionProvenanceDevice,
			ExpiresAt:  time.Now().UTC().Add(time.Hour),
		}
		return s.finishDesktopDeviceSignInLocked(c, sess, "/projects", desktopInstanceCreds{InstanceID: instanceID, Generation: oldGen}, "browser-test")
	})

	// Simulate an old-generation GitHub callback inside its final
	// desktopAuthTxMu critical section: it has validated the old generation and
	// will persist credentials before releasing the shared lock.
	s.desktopAuthTxMu.Lock()
	if !registry.isActive(instanceID, oldGen, oldSessionHash, oldUser) {
		s.desktopAuthTxMu.Unlock()
		t.Fatal("old generation should be active at GitHub persistence entry")
	}

	done := make(chan *http.Response, 1)
	go func() {
		req := httptest.NewRequest(http.MethodPost, "/finish", nil)
		req.AddCookie(&http.Cookie{Name: desktopInstanceCookie, Value: sealedDesktop})
		resp, err := app.Test(req, -1)
		if err != nil {
			t.Errorf("finish request: %v", err)
			done <- nil
			return
		}
		done <- resp
	}()

	// The new pairing activation must wait for the GitHub persistence critical
	// section; generation cannot rotate mid-check/persist.
	select {
	case resp := <-done:
		s.desktopAuthTxMu.Unlock()
		t.Fatalf("desktop rotation completed while GitHub persistence lock was held: resp=%v", resp)
	case <-time.After(150 * time.Millisecond):
	}
	if !registry.isActive(instanceID, oldGen, oldSessionHash, oldUser) {
		s.desktopAuthTxMu.Unlock()
		t.Fatal("generation rotated while GitHub persistence lock was held")
	}
	// Persistence completes while old generation is still valid, then releases.
	s.desktopAuthTxMu.Unlock()

	var resp *http.Response
	select {
	case resp = <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("desktop rotation did not proceed after GitHub persistence lock released")
	}
	if resp == nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("finish status = %v", resp)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if !strings.Contains(string(body), `"complete"`) {
		t.Fatalf("finish body = %s", body)
	}

	// Old generation is now denied for a late callback; rotated generation is active.
	if registry.isActive(instanceID, oldGen, oldSessionHash, oldUser) || registry.canActivate(instanceID, oldGen) {
		t.Fatal("old generation remained active after desktop rotation")
	}
	var newCreds desktopInstanceCreds
	var newSealed string
	for _, cookie := range resp.Cookies() {
		if cookie.Name == desktopInstanceCookie {
			newSealed = cookie.Value
		}
	}
	if newSealed == "" {
		t.Fatal("missing rotated desktop instance cookie")
	}
	plain, err := rp.Open(newSealed)
	if err != nil || json.Unmarshal(plain, &newCreds) != nil || newCreds.InstanceID != instanceID || newCreds.Generation == oldGen {
		t.Fatalf("rotated desktop creds invalid: %+v err=%v", newCreds, err)
	}
	var rawSession string
	for _, cookie := range resp.Cookies() {
		if cookie.Name == ssoSessionCookie {
			rawSession = cookie.Value
		}
	}
	if rawSession == "" {
		t.Fatal("missing sealed session cookie")
	}
	if !registry.isActive(instanceID, newCreds.Generation, githubsvc.HashSessionToken(rawSession), oldUser) {
		t.Fatal("new desktop generation/session binding not active")
	}
	if registry.canActivate(instanceID, oldGen) {
		t.Fatal("stale generation can still activate")
	}
}
