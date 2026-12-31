package httpapi

import (
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
)

func TestSanitizeRuntimeLocationRejectsEscapes(t *testing.T) {
	for _, raw := range []string{"https://evil.example/x", "//evil.example/x", "/\\evil", "javascript:alert(1)", "/ok\r\nX: y", ""} {
		if got := sanitizeRuntimeLocation(raw, "p"); got != "" {
			t.Fatalf("unsafe Location %q accepted as %q", raw, got)
		}
	}
	if got := sanitizeRuntimeLocation("/api/v1/runtime/p/a?x=1", "p"); got != "/api/v1/runtime/p/a?x=1" {
		t.Fatalf("in-scope location mangled: %q", got)
	}
	if got := sanitizeRuntimeLocation("/login", "p"); got != "/api/v1/runtime/p/login" {
		t.Fatalf("relative location not scoped: %q", got)
	}
}

func TestRuntimeResponseHeaderIsolation(t *testing.T) {
	in := http.Header{
		"Location":                    {"/dashboard"},
		"Set-Cookie":                  {"mawam_session=forged; Path=/", "app=1; Path=/; Domain=evil.example; SameSite=None"},
		"Access-Control-Allow-Origin": {"*"},
	}
	out := filterRuntimeResponseHeaders(in, "proj-1", true)
	if got := out.Get("Location"); got != "/api/v1/runtime/proj-1/dashboard" {
		t.Fatalf("Location not scoped: %q", got)
	}
	if got := out["Set-Cookie"]; len(got) != 1 || got[0] != "app=1; Path=/api/v1/runtime/proj-1; Secure; SameSite=None" {
		t.Fatalf("Set-Cookie isolation mismatch: %#v", got)
	}
	if out.Get("Access-Control-Allow-Origin") != "" {
		t.Fatal("CORS header leaked through runtime proxy")
	}
}

func TestCancelOnCloseReaderBoundsOversizedStream(t *testing.T) {
	body := io.NopCloser(strings.NewReader(strings.Repeat("a", 64)))
	stream := &cancelOnCloseReadCloser{rc: body, cancel: func() {}, remaining: 32}
	_, err := io.ReadAll(stream)
	if err == nil || !strings.Contains(err.Error(), "exceeded") {
		t.Fatalf("expected bounded stream overflow error, got %v", err)
	}
	if err := stream.Close(); err != nil && !errors.Is(err, io.EOF) {
		t.Logf("close err: %v", err)
	}
}

func TestStrictOriginParsingRejectsMalformedAndLoopbackAliases(t *testing.T) {
	srv := &server{origin: "https://workspace.example"}
	for _, bad := range []string{
		"https://workspace.example/",
		"https://workspace.example/path",
		"https://workspace.example?x=1",
		"https://workspace.example#frag",
		"https://user@workspace.example",
		"http://workspace.example",
		"https://workspace.example.evil",
		"null",
		"https://workspace.example \r\nX: y",
	} {
		if srv.originAllowed(bad) {
			t.Fatalf("malformed/foreign origin %q must be rejected", bad)
		}
	}
	if !srv.originAllowed("https://workspace.example") {
		t.Fatal("canonical https origin must be allowed")
	}
	local := &server{origin: "http://localhost:8787"}
	for _, ok := range []string{"http://localhost:8787", "http://127.0.0.1:8787", "http://[::1]:8787"} {
		if !local.originAllowed(ok) {
			t.Fatalf("http loopback alias %q should be allowed for local issuer", ok)
		}
	}
	for _, bad := range []string{"http://localhost:9999", "https://localhost:8787", "http://evil.example:8787"} {
		if local.originAllowed(bad) {
			t.Fatalf("alias %q must be rejected", bad)
		}
	}
	if got := srv.canonicalOrigin(nil); got != "https://workspace.example" {
		t.Fatalf("canonical origin = %q", got)
	}
}

func TestClientIPTrustedProxyChainsAndMalformedForwarded(t *testing.T) {
	srv := &server{trustedProxies: parseTrustedProxyNets([]string{"127.0.0.1/32", "198.51.100.4/32"})}
	app := fiber.New()
	app.Get("/ip", func(c *fiber.Ctx) error { return c.SendString(srv.clientIP(c)) })
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { _ = app.Listener(ln); close(done) }()
	defer func() { _ = app.Shutdown(); <-done }()
	client := &http.Client{Timeout: 3 * time.Second}
	get := func(xff string) string {
		req, _ := http.NewRequest(http.MethodGet, "http://"+ln.Addr().String()+"/ip", nil)
		if xff != "" {
			req.Header.Set("X-Forwarded-For", xff)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		return string(body)
	}
	if got := get("203.0.113.7"); got != "203.0.113.7" {
		t.Fatalf("trusted single proxy XFF = %q", got)
	}
	if got := get("203.0.113.7, 198.51.100.4"); got != "203.0.113.7" {
		t.Fatalf("trusted proxy chain XFF = %q", got)
	}
	if got := get("not-an-ip"); got != "127.0.0.1" {
		t.Fatalf("malformed XFF must fall back to direct peer, got %q", got)
	}
	untrusted := &server{trustedProxies: parseTrustedProxyNets([]string{"10.0.0.0/8"})}
	app2 := fiber.New()
	app2.Get("/ip", func(c *fiber.Ctx) error { return c.SendString(untrusted.clientIP(c)) })
	ln2, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done2 := make(chan struct{})
	go func() { _ = app2.Listener(ln2); close(done2) }()
	defer func() { _ = app2.Shutdown(); <-done2 }()
	req, _ := http.NewRequest(http.MethodGet, "http://"+ln2.Addr().String()+"/ip", nil)
	req.Header.Set("X-Forwarded-For", "203.0.113.99")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if string(b) != "127.0.0.1" {
		t.Fatalf("untrusted peer XFF must be ignored, got %q", string(b))
	}
}
