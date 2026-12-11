package httpapi_test

import (
	"strings"
	"testing"

	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
)

func TestMotionPreviewFrameIsSandboxedAndHoldsNothing(t *testing.T) {
	e := newEnv(t, httpapi.Options{})
	e.signedIn()
	resp := e.apiCall("GET", "/api/v1/preview/motion", "", nil)
	body := readBody(resp)
	if resp.StatusCode != 200 || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/html") {
		t.Fatalf("got %d %q", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	csp := resp.Header.Get("Content-Security-Policy")
	for _, want := range []string{
		// An opaque origin: no cookies, no storage, no reach into the Studio.
		"sandbox allow-scripts",
		"default-src 'none'",
		"script-src 'unsafe-inline' 'unsafe-eval' https://cdn.jsdelivr.net",
		// It can fetch nothing from the network.
		"connect-src blob: data:",
		"frame-ancestors 'self'",
	} {
		if !strings.Contains(csp, want) {
			t.Errorf("CSP is missing %q: %s", want, csp)
		}
	}
	if strings.Contains(csp, "allow-same-origin") {
		t.Errorf("the frame must stay in an opaque origin: %s", csp)
	}
	if resp.Header.Get("X-Frame-Options") != "SAMEORIGIN" {
		t.Errorf("the Studio must be able to frame it, got %q", resp.Header.Get("X-Frame-Options"))
	}
	// The same contract as the published app, and only the parent can drive it.
	for _, want := range []string{"event.source !== parent", "GLTFLoader", "OrbitControls", "prefers-reduced-motion", "gsap.context", "new Function(\"root\", \"libs\", script)", "three@0.149.0", "gsap@3.12.7"} {
		if !strings.Contains(body, want) {
			t.Errorf("the frame is missing %q", want)
		}
	}
}
