package httpapi

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/oidcclient"
)

func TestStreamSealedSessionRequiresPositiveRecordAndBrowserBinding(t *testing.T) {
	rp, err := oidcclient.NewClient(oidcclient.Config{
		Issuer:        "http://127.0.0.1:9/oidc",
		PublicOrigin:  "https://workspace.example",
		SessionSecret: []byte("0123456789abcdef0123456789abcdef"),
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	manager := oidcclient.NewDeviceManager(nil)
	s := &server{oidcRP: rp, deviceAuth: manager}
	browserID := strings.Repeat("b", 32)
	sessionID := strings.Repeat("s", 32)
	expiry := time.Now().UTC().Add(time.Hour)
	sess := oidcclient.AuthSession{
		User:       oidcclient.AuthUser{Sub: "stream-user", Email: "stream@example.com", Name: "Stream"},
		Issuer:     rp.Config().Issuer,
		Provenance: oidcclient.SessionProvenanceDevice,
		ExpiresAt:  expiry,
		BrowserID:  browserID,
		SessionID:  sessionID,
	}
	if !manager.RegisterBrowserSession(browserID, sessionID, expiry) {
		t.Fatal("register stream live session")
	}
	sealedSession, err := rp.Seal(mustJSONForTest(t, &sess))
	if err != nil {
		t.Fatal(err)
	}
	sealedBrowser, err := rp.Seal(mustJSONForTest(t, &deviceBrowserPayload{ID: browserID}))
	if err != nil {
		t.Fatal(err)
	}
	opened, ok := s.openStreamSSOSession(sealedSession, sealedBrowser)
	if !ok || opened.User.Sub != "stream-user" || opened.SessionID != sessionID {
		t.Fatalf("valid SSE sealed session rejected: %+v ok=%v", opened, ok)
	}
	if _, ok := s.openStreamSSOSession(sealedSession, ""); ok {
		t.Fatal("SSE session accepted without browser credential")
	}
	otherBrowser, _ := rp.Seal(mustJSONForTest(t, &deviceBrowserPayload{ID: strings.Repeat("x", 32)}))
	if _, ok := s.openStreamSSOSession(sealedSession, otherBrowser); ok {
		t.Fatal("SSE session accepted with mismatched browser credential")
	}
	manager.RevokeBrowserSessions(browserID)
	if _, ok := s.openStreamSSOSession(sealedSession, sealedBrowser); ok {
		t.Fatal("revoked SSE session accepted")
	}
	fresh := sess
	fresh.SessionID = strings.Repeat("t", 32)
	if !manager.RegisterBrowserSession(browserID, fresh.SessionID, expiry) {
		t.Fatal("register fresh stream session")
	}
	freshSealed, _ := rp.Seal(mustJSONForTest(t, &fresh))
	if _, ok := s.openStreamSSOSession(freshSealed, sealedBrowser); !ok {
		t.Fatal("fresh SSE session rejected")
	}
	if _, ok := s.openStreamSSOSession(sealedSession, sealedBrowser); ok {
		t.Fatal("old revoked SSE session became valid")
	}
}

func mustJSONForTest(t *testing.T, value any) []byte {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
