package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/valyala/fasthttp"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/nexus"
)

func TestWithLocalTraceAndAssistantHelpers(t *testing.T) {
	app := fiber.New()
	c := app.AcquireCtx(&fasthttp.RequestCtx{})
	defer app.ReleaseCtx(c)

	// Non-JSON or null body returned verbatim
	if got := string(withLocalTrace(c, []byte("not-json"))); got != "not-json" {
		t.Fatalf("expected verbatim non-JSON, got %q", got)
	}
	if got := string(withLocalTrace(c, []byte("null"))); got != "null" {
		t.Fatalf("expected verbatim null, got %q", got)
	}

	// Unchanged when locals are absent
	orig := `{"code":"bad_request","traceId":"","requestId":""}`
	if got := string(withLocalTrace(c, []byte(orig))); got != orig {
		t.Fatalf("expected unchanged body, got %q", got)
	}

	// Injects traceId & requestId from locals when missing
	c.Locals(localTraceID, "trace-abc")
	c.Locals(localRequestID, "req-123")
	out := withLocalTrace(c, []byte(`{"code":"bad_request"}`))
	var decoded map[string]any
	if err := json.Unmarshal(out, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded["traceId"] != "trace-abc" || decoded["requestId"] != "req-123" {
		t.Fatalf("unexpected injected trace fields: %+v", decoded)
	}

	// Does not overwrite existing traceId / requestId
	unchanged := `{"traceId":"keep-t","requestId":"keep-r"}`
	if got := string(withLocalTrace(c, []byte(unchanged))); got != unchanged {
		t.Fatalf("expected existing trace fields preserved, got %q", got)
	}

	// safeReturnPath edge cases
	for _, tc := range []struct {
		in, want string
	}{
		{"", "/projects"},
		{"https://evil.com", "/projects"},
		{"//evil.com", "/projects"},
		{"/\\evil.com", "/projects"},
		{"/studio/p1?tab=data", "/studio/p1?tab=data"},
	} {
		if got := safeReturnPath(tc.in); got != tc.want {
			t.Fatalf("safeReturnPath(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}

	// assistantProblem mappings
	for _, tc := range []struct {
		err  error
		code int
	}{
		{errNoAssistant, http.StatusServiceUnavailable},
		{errNotConnected, http.StatusConflict},
		{nexus.ErrUnavailable, http.StatusBadGateway},
		{nexus.ErrUnauthorized, http.StatusBadGateway},
		{errors.New("other"), http.StatusInternalServerError},
	} {
		app2 := fiber.New()
		app2.Get("/p", func(ctx *fiber.Ctx) error {
			return assistantProblem(ctx, tc.err)
		})
		resp, err := app2.Test(httptest.NewRequest(http.MethodGet, "/p", nil))
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != tc.code {
			t.Fatalf("assistantProblem(%v) status = %d, want %d", tc.err, resp.StatusCode, tc.code)
		}
	}
}
