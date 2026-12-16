package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandbox"
)

func newInfraTestApp() *fiber.App {
	app := fiber.New(fiber.Config{
		DisableStartupMessage: true,
		ServerHeader:          "",
		ErrorHandler:          errorHandler,
	})
	app.Use(traceContext())
	app.Use(panicRecover())
	app.Use(securityHeaders(true, ""))

	app.Get("/healthz", func(c *fiber.Ctx) error {
		return c.SendString("ok")
	})
	app.Get("/api/test-500", func(_ *fiber.Ctx) error {
		return errors.New("secret sql password leaked")
	})
	app.Get("/api/test-502", func(_ *fiber.Ctx) error {
		return fiber.NewError(fiber.StatusBadGateway, "raw upstream stack")
	})
	app.Get("/api/test-503", func(c *fiber.Ctx) error {
		return sandboxProblem(c, sandbox.ErrUnavailable)
	})
	app.Get("/api/test-504", func(c *fiber.Ctx) error {
		return sandboxProblem(c, context.DeadlineExceeded)
	})
	app.Get("/api/test-400", func(_ *fiber.Ctx) error {
		return fiber.NewError(fiber.StatusBadRequest, "missing field")
	})
	app.Get("/api/test-panic", func(_ *fiber.Ctx) error {
		panic("secret panic token 0xdeadbeef")
	})
	return app
}

func TestTraceContextGenerationAndPropagation(t *testing.T) {
	app := newInfraTestApp()

	// 1. Absent traceparent -> generates valid W3C traceparent and X-Request-Id
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	resp, err := app.Test(req, -1)
	if err != nil {
		t.Fatalf("app.Test failed: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()

	tp := resp.Header.Get("traceparent")
	if !traceparentPattern.MatchString(tp) {
		t.Fatalf("expected valid W3C traceparent, got %q", tp)
	}
	if resp.Header.Get("X-Request-Id") == "" {
		t.Fatal("expected non-empty X-Request-Id")
	}

	// 2. Incoming traceparent -> preserves traceId, rotates spanId, echoes X-Request-Id
	incomingTraceID := "4bf92f3577b34da6a3ce929d0e0e4736"
	incomingSpanID := "00f067aa0ba902b7"
	req2 := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	req2.Header.Set("traceparent", "00-"+incomingTraceID+"-"+incomingSpanID+"-01")
	req2.Header.Set("X-Request-Id", "req-custom-123")
	resp2, err := app.Test(req2, -1)
	if err != nil {
		t.Fatalf("app.Test failed: %v", err)
	}
	defer func() { _ = resp2.Body.Close() }()

	tp2 := resp2.Header.Get("traceparent")
	m := traceparentPattern.FindStringSubmatch(tp2)
	if m == nil {
		t.Fatalf("expected valid traceparent, got %q", tp2)
	}
	if m[1] != incomingTraceID {
		t.Fatalf("expected preserved traceId %q, got %q", incomingTraceID, m[1])
	}
	if m[2] == incomingSpanID {
		t.Fatalf("expected new spanId different from parent %q", incomingSpanID)
	}
	if resp2.Header.Get("X-Request-Id") != "req-custom-123" {
		t.Fatalf("expected echoed X-Request-Id, got %q", resp2.Header.Get("X-Request-Id"))
	}
}

func TestOWASPSecurityHeaders(t *testing.T) {
	app := newInfraTestApp()
	req := httptest.NewRequest(http.MethodGet, "/api/test-400", nil)
	resp, err := app.Test(req, -1)
	if err != nil {
		t.Fatalf("app.Test failed: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()

	want := map[string]string{
		"X-Content-Type-Options":    "nosniff",
		"X-Frame-Options":           "DENY",
		"Referrer-Policy":           "no-referrer",
		"Permissions-Policy":        "camera=(), microphone=(), geolocation=()",
		"Strict-Transport-Security": "max-age=31536000; includeSubDomains",
		"Cache-Control":             "no-store",
	}
	for k, v := range want {
		if got := resp.Header.Get(k); got != v {
			t.Errorf("header %s = %q, want %q", k, got, v)
		}
	}
}

func TestRFC9457ProblemDetails5xxAnd4xx(t *testing.T) {
	app := newInfraTestApp()

	cases := []struct {
		path       string
		wantStatus int
		wantCode   string
		retryAfter string
		forbidText string
	}{
		{"/api/test-500", 500, "internal_error", "", "secret sql password"},
		{"/api/test-502", 502, "bad_gateway", "", "raw upstream stack"},
		{"/api/test-503", 503, "sandbox_unavailable", "30", ""},
		{"/api/test-504", 504, "sandbox_timeout", "", ""},
		{"/api/test-400", 400, "bad_request", "", ""},
		{"/api/missing-route", 404, "not_found", "", ""},
	}

	for _, tc := range cases {
		t.Run(tc.path, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			resp, err := app.Test(req, -1)
			if err != nil {
				t.Fatalf("app.Test failed: %v", err)
			}
			defer func() { _ = resp.Body.Close() }()

			if resp.StatusCode != tc.wantStatus {
				t.Fatalf("status = %d, want %d", resp.StatusCode, tc.wantStatus)
			}
			ct := resp.Header.Get("Content-Type")
			if !strings.Contains(ct, "application/problem+json") {
				t.Fatalf("Content-Type = %q, want application/problem+json", ct)
			}
			if tc.retryAfter != "" && resp.Header.Get("Retry-After") != tc.retryAfter {
				t.Fatalf("Retry-After = %q, want %q", resp.Header.Get("Retry-After"), tc.retryAfter)
			}

			raw, _ := io.ReadAll(resp.Body)
			if tc.forbidText != "" && strings.Contains(string(raw), tc.forbidText) {
				t.Fatalf("5xx response leaked internal detail %q in %s", tc.forbidText, string(raw))
			}

			var p ProblemDetails
			if err := json.Unmarshal(raw, &p); err != nil {
				t.Fatalf("invalid problem json: %v (%s)", err, string(raw))
			}
			if !strings.HasPrefix(p.Type, "https://masihawam.dev/problems/") {
				t.Errorf("type = %q", p.Type)
			}
			if p.Title == "" || p.Status != tc.wantStatus || p.Detail == "" || p.Instance != tc.path {
				t.Errorf("unexpected problem fields: %+v", p)
			}
			if p.Code != tc.wantCode || p.Error != tc.wantCode {
				t.Errorf("code=%q error=%q, want %q", p.Code, p.Error, tc.wantCode)
			}
			if p.TraceID == "" || p.RequestID == "" {
				t.Errorf("missing traceId or requestId: %+v", p)
			}
			if _, err := time.Parse(time.RFC3339Nano, p.Timestamp); err != nil {
				t.Errorf("timestamp %q is not valid ISO 8601 UTC: %v", p.Timestamp, err)
			}
		})
	}
}

func TestRFC9457ValidationProblem422(t *testing.T) {
	app := fiber.New(fiber.Config{DisableStartupMessage: true})
	app.Use(traceContext())
	app.Post("/validate", func(c *fiber.Ctx) error {
		return writeValidationProblem(c, "validation_error", "One or more fields failed validation.", []ValidationError{
			{Pointer: "/request/email", Detail: "must be a valid email address", Code: "invalid_format"},
		})
	})

	req := httptest.NewRequest(http.MethodPost, "/validate", nil)
	resp, err := app.Test(req, -1)
	if err != nil {
		t.Fatalf("app.Test failed: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.Contains(ct, "application/problem+json") {
		t.Fatalf("Content-Type = %q, want application/problem+json", ct)
	}
	raw, _ := io.ReadAll(resp.Body)
	var p ProblemDetails
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatalf("invalid problem json: %v (%s)", err, string(raw))
	}
	if p.Status != 422 || p.Code != "validation_error" || len(p.Errors) != 1 {
		t.Fatalf("unexpected validation problem: %+v", p)
	}
	if p.Errors[0].Pointer != "/request/email" || p.Errors[0].Code != "invalid_format" {
		t.Fatalf("unexpected validation error item: %+v", p.Errors[0])
	}
}

func TestPanicRecoverySanitizedAndLoggedWithTraceID(t *testing.T) {
	var logBuf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&logBuf, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })

	app := newInfraTestApp()
	traceID := "4bf92f3577b34da6a3ce929d0e0e4736"
	req := httptest.NewRequest(http.MethodGet, "/api/test-panic", nil)
	req.Header.Set("traceparent", "00-"+traceID+"-00f067aa0ba902b7-01")
	req.Header.Set("X-Request-Id", "req-panic-1")

	resp, err := app.Test(req, -1)
	if err != nil {
		t.Fatalf("app.Test failed: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.Contains(ct, "application/problem+json") {
		t.Fatalf("Content-Type = %q, want application/problem+json", ct)
	}
	raw, _ := io.ReadAll(resp.Body)
	body := string(raw)
	if strings.Contains(body, "secret panic token") || strings.Contains(body, "goroutine") {
		t.Fatalf("panic response leaked internals: %s", body)
	}
	var p ProblemDetails
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatalf("invalid problem json: %v (%s)", err, body)
	}
	if p.Code != "internal_error" || p.TraceID != traceID || p.RequestID != "req-panic-1" {
		t.Fatalf("unexpected problem fields: %+v", p)
	}

	logged := logBuf.String()
	for _, want := range []string{traceID, "req-panic-1", "secret panic token 0xdeadbeef", `"stack":`} {
		if !strings.Contains(logged, want) {
			t.Fatalf("expected slog output to contain %q, got: %s", want, logged)
		}
	}
}
