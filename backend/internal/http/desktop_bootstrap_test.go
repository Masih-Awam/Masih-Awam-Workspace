package httpapi_test

import (
	"net/http"
	"strings"
	"testing"

	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
)

func TestDesktopBootstrapPageIsInert(t *testing.T) {
	e := newUnseededEnv(t, httpapi.Options{})
	resp := requestApp(t, e.app, nil, http.MethodGet, "/api/v1/desktop/bootstrap", "", nil)
	body := readAll(t, resp)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("bootstrap status = %d", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Fatalf("bootstrap content type = %q", ct)
	}
	if csp := resp.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "default-src 'none'") {
		t.Fatalf("bootstrap CSP = %q", csp)
	}
	if !strings.Contains(body, `data-mawam-bootstrap="inert"`) {
		t.Fatalf("bootstrap page marker missing: %s", body)
	}
	for _, banned := range []string{"<script", "<link", "<img", "<iframe", "src=", "http://", "https://", "__mawamDesktop", "window._wails", "<form", "<meta http-equiv"} {
		if strings.Contains(strings.ToLower(body), banned) {
			t.Fatalf("bootstrap page contains active/remote content %q: %s", banned, body)
		}
	}
	if resp.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("bootstrap cache control = %q", resp.Header.Get("Cache-Control"))
	}
}
