package httpapi_test

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
)

// Padded past fasthttp's 200-byte floor, below which it never compresses and the read-only bug cannot show.
var indexHTML = `<!doctype html><title>Workspace</title><div id="root"></div><!--` + strings.Repeat(" padding", 80) + `-->`

// newSPAEnv serves a fake `apps/dist` next to the API.
func newSPAEnv(t *testing.T) *env {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "assets"), 0o750); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"index.html":       indexHTML,
		"favicon.svg":      "<svg>" + strings.Repeat("<g/>", 100) + "</svg>",
		"assets/app-1.js":  "console.log(1);" + strings.Repeat("//x\n", 100),
		"assets/app-1.css": "body{}" + strings.Repeat("/*x*/", 100),
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	e := newEnv(t, httpapi.Options{WebDir: dir})
	e.webDir = dir
	return e
}

func TestSPAServesIndexAndClientRoutes(t *testing.T) {
	e := newSPAEnv(t)
	for _, p := range []string{"/", "/login", "/auth/callback", "/projects", "/projects/abc-123"} {
		r := e.do("GET", p, nil, nil)
		if r.StatusCode != 200 || readBody(r) != indexHTML {
			t.Errorf("GET %s: want index.html, got %d", p, r.StatusCode)
		}
		if r.Header.Get("Cache-Control") != "no-cache" {
			t.Errorf("GET %s: index.html must be revalidated, got Cache-Control %q", p, r.Header.Get("Cache-Control"))
		}
	}
}

func TestSPAServesAssetsWithLongCaching(t *testing.T) {
	e := newSPAEnv(t)
	r := e.do("GET", "/assets/app-1.js", nil, nil)
	if r.StatusCode != 200 || !strings.HasPrefix(readBody(r), "console.log(1);") {
		t.Fatalf("asset: %d", r.StatusCode)
	}
	if cc := r.Header.Get("Cache-Control"); !strings.Contains(cc, "immutable") {
		t.Errorf("hashed assets should be immutable, got %q", cc)
	}
	if r := e.do("GET", "/favicon.svg", nil, nil); r.StatusCode != 200 || strings.Contains(r.Header.Get("Cache-Control"), "immutable") {
		t.Errorf("favicon: %d %q", r.StatusCode, r.Header.Get("Cache-Control"))
	}
}

func TestSPAFallbackNeverMasksMissingFilesOrAPIPaths(t *testing.T) {
	e := newSPAEnv(t)
	for _, p := range []string{"/assets/gone.js", "/nope.css", "/api/anything", "/api", "/oidc/unknown", "/.well-known/other"} {
		r := e.do("GET", p, nil, nil)
		if r.StatusCode != 404 || strings.Contains(readBody(r), "<div id=\"root\">") {
			t.Errorf("GET %s: want a plain 404, got %d", p, r.StatusCode)
		}
	}
	// Only GET and HEAD fall back, so a POST to a client route is not silently accepted.
	for _, p := range []string{"/projects", "/register", "/login"} {
		if r := e.do("POST", p, nil, nil); r.StatusCode != 404 {
			t.Errorf("POST %s = %d, want 404", p, r.StatusCode)
		}
	}
}

func TestAPIRoutesWinOverTheSPA(t *testing.T) {
	e := newSPAEnv(t)
	r := e.do("GET", "/oidc/jwks", nil, nil)
	if r.StatusCode != 200 || !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		t.Fatalf("jwks: %d %q", r.StatusCode, r.Header.Get("Content-Type"))
	}
	if r := e.do("GET", "/oidc/login", nil, nil); !strings.Contains(readBody(r), `action="/oidc/login"`) {
		t.Fatal("the hosted login page must come from the backend, not the SPA")
	}
	if r := e.do("GET", "/healthz", nil, nil); readBody(r) != "ok" {
		t.Fatal("healthz must not be the SPA")
	}
}

func TestSPAAndIdPGetTheirOwnPolicies(t *testing.T) {
	e := newSPAEnv(t)
	spa := e.do("GET", "/projects", nil, nil)
	csp := spa.Header.Get("Content-Security-Policy")
	if !strings.Contains(csp, "script-src 'self'") || strings.Contains(csp, "unsafe-eval") || !strings.Contains(csp, "frame-ancestors 'none'") {
		t.Errorf("SPA CSP: %q", csp)
	}
	idp := e.do("GET", "/oidc/login", nil, nil)
	if !strings.Contains(idp.Header.Get("Content-Security-Policy"), "default-src 'none'") || idp.Header.Get("Cache-Control") != "no-store" {
		t.Errorf("IdP pages must be strict and uncached: %q %q", idp.Header.Get("Content-Security-Policy"), idp.Header.Get("Cache-Control"))
	}
}

func TestRuntimeIsolatedCSP(t *testing.T) {
	e := newSPAEnv(t)
	rt := e.do("GET", "/api/v1/runtime/test-proj", nil, nil)
	rtCSP := rt.Header.Get("Content-Security-Policy")
	for _, want := range []string{
		"sandbox allow-scripts",
		"form-action 'none'",
		"connect-src 'none'",
		"base-uri 'none'",
	} {
		if !strings.Contains(rtCSP, want) {
			t.Errorf("generic runtime route CSP missing %q in %q", want, rtCSP)
		}
	}
	for _, forbidden := range []string{"allow-same-origin", "allow-forms"} {
		if strings.Contains(rtCSP, forbidden) {
			t.Errorf("generic runtime route CSP must omit %q, got %q", forbidden, rtCSP)
		}
	}
}

func TestRuntimeRouteCaseVariantsAndJSONAPIPolicy(t *testing.T) {
	e := newSPAEnv(t)

	for _, rtPath := range []string{
		"/API/V1/RUNTIME/test-proj",
		"/Api/V1/Runtime/test-proj/index.html",
	} {
		r := e.do("GET", rtPath, nil, nil)
		csp := r.Header.Get("Content-Security-Policy")
		if !strings.Contains(csp, "sandbox allow-scripts") || !strings.Contains(csp, "form-action 'none'") {
			t.Errorf("%s missing sandbox CSP, got %q", rtPath, csp)
		}
		if xfo := r.Header.Get("X-Frame-Options"); xfo != "SAMEORIGIN" {
			t.Errorf("%s X-Frame-Options = %q, want SAMEORIGIN", rtPath, xfo)
		}
	}

	// JSON API endpoints (including /api/v1/runtimes) must keep DENY + API CSP.
	for _, apiPath := range []string{"/api/v1/runtimes", "/API/RUNTIME/STATUSES", "/api/v1/me"} {
		r := e.do("GET", apiPath, nil, nil)
		if xfo := r.Header.Get("X-Frame-Options"); xfo != "DENY" {
			t.Errorf("%s X-Frame-Options = %q, want DENY", apiPath, xfo)
		}
		if csp := r.Header.Get("Content-Security-Policy"); strings.Contains(csp, "sandbox") {
			t.Errorf("%s JSON API route must not get sandbox CSP, got %q", apiPath, csp)
		}
	}
}

func TestMissingWebDirServesAPIOnly(t *testing.T) {
	e := newEnv(t, httpapi.Options{WebDir: filepath.Join(t.TempDir(), "not-built")})
	if r := e.do("GET", "/projects", nil, nil); r.StatusCode != http.StatusNotFound {
		t.Fatalf("without a build the SPA routes are 404, got %d", r.StatusCode)
	}
	if r := e.do("GET", "/oidc/jwks", nil, nil); r.StatusCode != 200 {
		t.Fatalf("the API must still work, got %d", r.StatusCode)
	}
}

// The container's filesystem is read-only. Serving files with Compress on makes fasthttp write compressed copies next
// to them, which fails there (so every browser, which sends Accept-Encoding, got a 404 while curl got a 200).
// A unit test cannot mount a read-only filesystem, so it checks the cause: serving must never write beside the files.
func TestServingTheSPANeverWritesBesideTheFiles(t *testing.T) {
	e := newSPAEnv(t)
	listing := func() []string {
		var names []string
		_ = filepath.WalkDir(e.webDir, func(path string, _ os.DirEntry, err error) error {
			if err == nil {
				names = append(names, path)
			}
			return nil
		})
		return names
	}
	before := listing()
	hdr := map[string]string{"Accept-Encoding": "gzip, deflate, br, zstd"}
	for _, p := range []string{"/", "/login", "/projects/abc", "/assets/app-1.js", "/assets/app-1.css", "/favicon.svg"} {
		r := e.do("GET", p, nil, hdr)
		if r.StatusCode != 200 {
			t.Errorf("GET %s as a browser: %d, want 200", p, r.StatusCode)
		}
		if enc := r.Header.Get("Content-Encoding"); enc != "" {
			t.Errorf("GET %s: unexpected Content-Encoding %q (compression is left to the reverse proxy)", p, enc)
		}
	}
	if after := listing(); len(after) != len(before) {
		t.Errorf("serving created files beside the app: before %v, after %v", before, after)
	}
}

func TestEmbeddedWebFSServesSPAAndAssets(t *testing.T) {
	memFS := fstest.MapFS{
		"index.html":      &fstest.MapFile{Data: []byte(indexHTML)},
		"assets/app-1.js": &fstest.MapFile{Data: []byte("console.log(1);")},
		"favicon.svg":     &fstest.MapFile{Data: []byte("<svg/>")},
	}
	e := newEnv(t, httpapi.Options{WebFS: memFS})
	if r := e.do("GET", "/projects/abc", nil, nil); r.StatusCode != 200 || readBody(r) != indexHTML || r.Header.Get("Cache-Control") != "no-cache" {
		t.Fatalf("embedded SPA fallback failed: %d cc=%q", r.StatusCode, r.Header.Get("Cache-Control"))
	}
	if r := e.do("GET", "/assets/app-1.js", nil, nil); r.StatusCode != 200 || !strings.Contains(r.Header.Get("Cache-Control"), "immutable") {
		t.Fatalf("embedded asset failed: %d cc=%q", r.StatusCode, r.Header.Get("Cache-Control"))
	}
	if r := e.do("GET", "/assets/missing.js", nil, nil); r.StatusCode != 404 {
		t.Fatalf("missing embedded asset should 404, got %d", r.StatusCode)
	}
	if r := e.do("GET", "/api/nonexistent", nil, nil); r.StatusCode != 404 {
		t.Fatalf("missing API path should 404, got %d", r.StatusCode)
	}
}

func TestSPAConfigurableFrameAncestors(t *testing.T) {
	memFS := fstest.MapFS{
		"index.html": &fstest.MapFile{Data: []byte(indexHTML)},
	}
	e := newEnv(t, httpapi.Options{
		WebFS:          memFS,
		SecureCookies:  true,
		FrameAncestors: "'self' https://aistudio.google.com",
	})
	spa := e.do("GET", "/projects", nil, nil)
	if xfo := spa.Header.Get("X-Frame-Options"); xfo != "" {
		t.Fatalf("SPA with FrameAncestors must omit X-Frame-Options, got %q", xfo)
	}
	if csp := spa.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "frame-ancestors 'self' https://aistudio.google.com") {
		t.Fatalf("SPA CSP missing configured frame-ancestors: %q", csp)
	}
	api := e.do("GET", "/api/v1/me", nil, nil)
	if xfo := api.Header.Get("X-Frame-Options"); xfo != "DENY" {
		t.Fatalf("API route must still send X-Frame-Options DENY, got %q", xfo)
	}
}
