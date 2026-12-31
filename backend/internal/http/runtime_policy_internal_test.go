package httpapi

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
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
