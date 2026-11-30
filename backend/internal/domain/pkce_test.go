package domain

import (
	"strings"
	"testing"
)

// RFC 7636 appendix B.
const (
	rfcVerifier  = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
	rfcChallenge = "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM"
)

func TestVerifyS256(t *testing.T) {
	if !VerifyS256(rfcVerifier, rfcChallenge) {
		t.Fatal("RFC 7636 test vector must verify")
	}
	for name, v := range map[string]string{
		"wrong verifier": strings.Repeat("a", 43),
		"too short":      "short",
		"too long":       strings.Repeat("a", 129),
		"bad characters": strings.Repeat("a", 42) + "!",
		"empty":          "",
	} {
		if VerifyS256(v, rfcChallenge) {
			t.Errorf("%s: verified but must not", name)
		}
	}
}

func TestValidChallenge(t *testing.T) {
	if !ValidChallenge(rfcChallenge) {
		t.Fatal("RFC challenge must be valid")
	}
	for name, c := range map[string]string{
		"empty":     "",
		"too short": "abc",
		"padded":    rfcChallenge + "=",
		"plain":     strings.Repeat("a", 44),
		"tilde":     strings.Repeat("~", 43),
	} {
		if ValidChallenge(c) {
			t.Errorf("%s: accepted but must not be", name)
		}
	}
}

func TestClientHelpers(t *testing.T) {
	c := &Client{RedirectURIs: []string{"https://a/cb"}, PostLogoutURIs: []string{"https://a/out"}}
	if !c.IsPublic() || !c.HasRedirectURI("https://a/cb") || c.HasRedirectURI("https://a/cb/") || !c.HasPostLogoutURI("https://a/out") {
		t.Fatal("client helpers misbehave (redirect matching must be exact)")
	}
	c.SecretHash = "x"
	if c.IsPublic() {
		t.Fatal("client with a secret is confidential")
	}
}
