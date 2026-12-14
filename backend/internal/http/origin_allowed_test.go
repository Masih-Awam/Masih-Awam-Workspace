package httpapi

import "testing"

func TestOriginAllowedAcceptsLoopbackOnlyForPlainHTTPIssuer(t *testing.T) {
	dev := &server{origin: "http://100.99.88.53:8787"}
	for origin, want := range map[string]bool{
		"http://100.99.88.53:8787":           true,
		"http://localhost:8787":              true,
		"http://127.0.0.1:8787":              true,
		"http://[::1]:8787":                  true,
		"http://localhost:9999":              false,
		"https://localhost:8787":             false,
		"http://evil.example:8787":           false,
		"http://localhost.evil.example:8787": false,
	} {
		if got := dev.originAllowed(origin); got != want {
			t.Errorf("http issuer, origin %q: got %v want %v", origin, got, want)
		}
	}
	prod := &server{origin: "https://studio.example"}
	for _, origin := range []string{"http://localhost:443", "https://localhost", "http://127.0.0.1:8787"} {
		if prod.originAllowed(origin) {
			t.Errorf("https issuer must not allow loopback origin %q", origin)
		}
	}
	if !prod.originAllowed("https://studio.example") {
		t.Error("the issuer's own origin must be allowed")
	}
}
