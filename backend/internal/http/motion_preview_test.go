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
		"script-src 'unsafe-inline' 'unsafe-eval' 'wasm-unsafe-eval' https://cdn.jsdelivr.net",
		// Draco WASM decoder + blob/data model assets only.
		"connect-src blob: data: https://cdn.jsdelivr.net",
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
	for _, want := range []string{"event.source !== parent", "GLTFLoader", "DRACOLoader", "OrbitControls", "Flip", "SplitText", "prefers-reduced-motion", "gsap.context", "new Function(\"root\", \"libs\", script)", "three@0.187.0", "gsap@3.15.1"} {
		if !strings.Contains(body, want) {
			t.Errorf("the frame is missing %q", want)
		}
	}
}
