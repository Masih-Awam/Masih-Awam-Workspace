package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	fiberrecover "github.com/gofiber/fiber/v2/middleware/recover"
)

const (
	localTraceID    = "trace_id"
	localSpanID     = "span_id"
	localRequestID  = "request_id"
	localPanicStack = "panic_stack"

	problemContentType = "application/problem+json; charset=utf-8"
)

var traceparentPattern = regexp.MustCompile(`^00-([0-9a-f]{32})-([0-9a-f]{16})-([0-9a-f]{2})$`)

// ValidationError represents a single field-level validation failure per RFC 9457 §3.2 & RFC 6901 JSON Pointer.
type ValidationError struct {
	Pointer string `json:"pointer"`
	Detail  string `json:"detail"`
	Code    string `json:"code,omitempty"`
}

// ProblemDetails implements RFC 9457 (Problem Details for HTTP APIs) with W3C Trace Context and ISO 8601 UTC metadata.
type ProblemDetails struct {
	Type      string            `json:"type"`
	Title     string            `json:"title"`
	Status    int               `json:"status"`
	Detail    string            `json:"detail"`
	Instance  string            `json:"instance"`
	Code      string            `json:"code"`
	Error     string            `json:"error"`
	TraceID   string            `json:"traceId,omitempty"`
	RequestID string            `json:"requestId,omitempty"`
	Timestamp string            `json:"timestamp"`
	Errors    []ValidationError `json:"errors,omitempty"`
}

func randomHex(nBytes int) string {
	buf := make([]byte, nBytes)
	if _, err := rand.Read(buf); err != nil {
		return strings.Repeat("1", nBytes*2)
	}
	return hex.EncodeToString(buf)
}

func newUUIDv4() string {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "00000000-0000-4000-8000-000000000001"
	}
	buf[6] = (buf[6] & 0x0f) | 0x40
	buf[8] = (buf[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", buf[0:4], buf[4:6], buf[6:8], buf[8:10], buf[10:16])
}

func isAllZero(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] != '0' {
			return false
		}
	}
	return true
}

func sanitizeRequestID(raw string) string {
	v := strings.TrimSpace(raw)
	if v == "" || len(v) > 128 {
		return newUUIDv4()
	}
	for i := 0; i < len(v); i++ {
		if v[i] < 0x20 || v[i] == 0x7f {
			return newUUIDv4()
		}
	}
	return v
}

// traceContext extracts or initializes W3C Trace Context (`traceparent`) and `X-Request-Id` on every HTTP request.
func traceContext() fiber.Handler {
	return func(c *fiber.Ctx) error {
		var traceID, flags string
		if m := traceparentPattern.FindStringSubmatch(strings.ToLower(strings.TrimSpace(c.Get("traceparent")))); m != nil {
			if !isAllZero(m[1]) && !isAllZero(m[2]) {
				traceID = m[1]
				flags = m[3]
			}
		}
		if traceID == "" {
			traceID = randomHex(16)
			flags = "01"
		}
		spanID := randomHex(8)
		reqID := sanitizeRequestID(c.Get("X-Request-Id"))
		tp := fmt.Sprintf("00-%s-%s-%s", traceID, spanID, flags)

		c.Locals(localTraceID, traceID)
		c.Locals(localSpanID, spanID)
		c.Locals(localRequestID, reqID)

		c.Set("traceparent", tp)
		c.Set("X-Request-Id", reqID)
		return c.Next()
	}
}

// panicRecover catches unexpected handler panics, records the stack trace for structured logging,
// and delegates to Fiber's centralized ErrorHandler so clients receive a sanitized RFC 9457 500.
func panicRecover() fiber.Handler {
	return fiberrecover.New(fiberrecover.Config{
		EnableStackTrace: true,
		StackTraceHandler: func(c *fiber.Ctx, _ any) {
			buf := make([]byte, 4096)
			n := runtime.Stack(buf, false)
			c.Locals(localPanicStack, string(buf[:n]))
		},
	})
}

func traceLogFields(c *fiber.Ctx) []any {
	traceID, _ := c.Locals(localTraceID).(string)
	spanID, _ := c.Locals(localSpanID).(string)
	reqID, _ := c.Locals(localRequestID).(string)
	return []any{
		"trace_id", traceID,
		"span_id", spanID,
		"request_id", reqID,
		"timestamp", time.Now().UTC().Format(time.RFC3339Nano),
	}
}

func problemTypeAndTitle(status int, code string) (string, string) {
	title := http.StatusText(status)
	if title == "" {
		title = "HTTP Error"
	}
	slug := strings.ReplaceAll(strings.TrimSpace(code), "_", "-")
	if slug == "" {
		slug = fmt.Sprintf("http-%d", status)
	}
	return "https://masihawam.dev/problems/" + slug, title
}

// writeProblem writes an RFC 9457 `application/problem+json` response with W3C Trace Context and ISO 8601 UTC timestamp.
func writeProblem(c *fiber.Ctx, status int, code, detail string) error {
	return writeProblemWithErrors(c, status, code, detail, nil)
}

// writeProblemWithExtensions writes an RFC 9457 `application/problem+json` response with optional §3.2 extension members.
func writeProblemWithExtensions(c *fiber.Ctx, status int, code, detail string, extra map[string]any) error {
	if status < 400 || status > 599 {
		status = fiber.StatusInternalServerError
	}
	if status == fiber.StatusServiceUnavailable && c.GetRespHeader("Retry-After") == "" {
		c.Set("Retry-After", "30")
	}
	if status == fiber.StatusTooManyRequests && c.GetRespHeader("Retry-After") == "" {
		c.Set("Retry-After", "60")
	}
	traceID, _ := c.Locals(localTraceID).(string)
	reqID, _ := c.Locals(localRequestID).(string)
	pType, title := problemTypeAndTitle(status, code)
	if strings.TrimSpace(detail) == "" {
		detail = title
	}
	payload := make(map[string]any, len(extra)+10)
	for k, v := range extra {
		payload[k] = v
	}
	payload["type"] = pType
	payload["title"] = title
	payload["status"] = status
	payload["detail"] = detail
	payload["instance"] = c.OriginalURL()
	payload["code"] = code
	payload["error"] = code
	payload["timestamp"] = time.Now().UTC().Format(time.RFC3339Nano)
	if traceID != "" {
		payload["traceId"] = traceID
	}
	if reqID != "" {
		payload["requestId"] = reqID
	}
	body, err := json.Marshal(payload)
	if err != nil {
		c.Set(fiber.HeaderContentType, problemContentType)
		return c.Status(fiber.StatusInternalServerError).SendString(`{"type":"https://masihawam.dev/problems/internal-error","title":"Internal Server Error","status":500,"detail":"Failed to serialize error response.","code":"internal_error","error":"internal_error"}`)
	}
	c.Set(fiber.HeaderContentType, problemContentType)
	return c.Status(status).Send(body)
}

// writeValidationProblem writes an HTTP 422 Unprocessable Entity RFC 9457 response with field-level `errors` (§3.2).
func writeValidationProblem(c *fiber.Ctx, code, detail string, errs []ValidationError) error {
	if strings.TrimSpace(code) == "" {
		code = "validation_error"
	}
	return writeProblemWithErrors(c, fiber.StatusUnprocessableEntity, code, detail, errs)
}

func writeProblemWithErrors(c *fiber.Ctx, status int, code, detail string, errs []ValidationError) error {
	if status < 400 || status > 599 {
		status = fiber.StatusInternalServerError
	}
	if status == fiber.StatusServiceUnavailable && c.GetRespHeader("Retry-After") == "" {
		c.Set("Retry-After", "30")
	}
	if status == fiber.StatusTooManyRequests && c.GetRespHeader("Retry-After") == "" {
		c.Set("Retry-After", "60")
	}

	traceID, _ := c.Locals(localTraceID).(string)
	reqID, _ := c.Locals(localRequestID).(string)
	pType, title := problemTypeAndTitle(status, code)
	if strings.TrimSpace(detail) == "" {
		detail = title
	}

	problem := ProblemDetails{
		Type:      pType,
		Title:     title,
		Status:    status,
		Detail:    detail,
		Instance:  c.OriginalURL(),
		Code:      code,
		Error:     code,
		TraceID:   traceID,
		RequestID: reqID,
		Timestamp: time.Now().UTC().Format(time.RFC3339Nano),
		Errors:    errs,
	}
	body, err := json.Marshal(problem)
	if err != nil {
		c.Set(fiber.HeaderContentType, problemContentType)
		return c.Status(fiber.StatusInternalServerError).SendString(`{"type":"https://masihawam.dev/problems/internal-error","title":"Internal Server Error","status":500,"detail":"Failed to serialize error response.","code":"internal_error","error":"internal_error"}`)
	}
	c.Set(fiber.HeaderContentType, problemContentType)
	return c.Status(status).Send(body)
}

func codeForStatus(status int) string {
	switch status {
	case fiber.StatusBadRequest:
		return "bad_request"
	case fiber.StatusUnauthorized:
		return "unauthenticated"
	case fiber.StatusForbidden:
		return "forbidden"
	case fiber.StatusNotFound:
		return "not_found"
	case fiber.StatusMethodNotAllowed:
		return "method_not_allowed"
	case fiber.StatusConflict:
		return "conflict"
	case fiber.StatusRequestEntityTooLarge:
		return "request_too_large"
	case fiber.StatusUnsupportedMediaType:
		return "unsupported_media_type"
	case fiber.StatusUnprocessableEntity:
		return "unprocessable_entity"
	case fiber.StatusTooManyRequests:
		return "too_many_requests"
	case fiber.StatusBadGateway:
		return "bad_gateway"
	case fiber.StatusServiceUnavailable:
		return "service_unavailable"
	case fiber.StatusGatewayTimeout:
		return "gateway_timeout"
	default:
		if status >= 500 {
			return "internal_error"
		}
		return "bad_request"
	}
}

func classifyError(err error) (status int, code, detail string) {
	if errors.Is(err, context.DeadlineExceeded) {
		return fiber.StatusGatewayTimeout, "gateway_timeout", "The upstream service timed out while processing the request."
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return fiber.StatusGatewayTimeout, "gateway_timeout", "The upstream service timed out while processing the request."
	}
	var fe *fiber.Error
	if errors.As(err, &fe) {
		c := codeForStatus(fe.Code)
		if fe.Code >= 500 {
			return fe.Code, c, http.StatusText(fe.Code)
		}
		msg := strings.TrimSpace(fe.Message)
		if msg == "" {
			msg = http.StatusText(fe.Code)
		}
		return fe.Code, c, msg
	}
	return fiber.StatusInternalServerError, "internal_error", "An unexpected internal error occurred."
}
