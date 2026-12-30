package httpapi

import (
	"testing"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/oidcclient"
)

func TestLegacyOrAmbiguousSealedSessionsRequireRepairingOnly(t *testing.T) {
	issuer := "http://127.0.0.1:9/oidc"
	rp, err := oidcclient.NewClient(oidcclient.Config{
		Issuer:       issuer,
		PublicOrigin: "https://workspace.example",
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	s := &server{oidcRP: rp, deviceAuth: oidcclient.NewDeviceManager(nil)}
	future := time.Now().UTC().Add(time.Hour)
	valid := &oidcclient.AuthSession{
		User:       oidcclient.AuthUser{Sub: "11111111-1111-4111-8111-111111111111", Email: "member@masihawam.com"},
		Issuer:     issuer,
		Provenance: oidcclient.SessionProvenanceDevice,
		ExpiresAt:  future,
		BrowserID:  "browser-credential-123456789012345678901234567890",
	}
	if !s.validSSOSession(valid) {
		t.Fatal("current device-provenance session rejected")
	}
	legacy := *valid
	legacy.Provenance = ""
	legacy.Issuer = ""
	if s.validSSOSession(&legacy) {
		t.Fatal("legacy/ambiguous session without provenance must require re-pairing")
	}
	custom := *valid
	custom.Issuer = "https://custom-idp.example/oidc"
	if s.validSSOSession(&custom) {
		t.Fatal("custom-issuer session must never be relabeled as official Nexus")
	}
	expired := *valid
	expired.ExpiresAt = time.Now().UTC().Add(-time.Second)
	if s.validSSOSession(&expired) {
		t.Fatal("expired session accepted")
	}
	noSub := *valid
	noSub.User.Sub = ""
	if s.validSSOSession(&noSub) {
		t.Fatal("session without subject accepted")
	}
	noBrowser := *valid
	noBrowser.BrowserID = ""
	if s.validSSOSession(&noBrowser) {
		t.Fatal("session without browser credential binding accepted")
	}
	revoked := *valid
	s.deviceAuth.RevokeBrowserSessions(revoked.BrowserID)
	if s.validSSOSession(&revoked) {
		t.Fatal("session with revoked browser epoch accepted")
	}
	revoked.BrowserEpoch = s.deviceAuth.BrowserEpoch(revoked.BrowserID)
	if !s.validSSOSession(&revoked) {
		t.Fatal("fresh epoch session rejected")
	}
}
