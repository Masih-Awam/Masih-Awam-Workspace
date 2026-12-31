package httpapi

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/dependency"
)

func legacyDependencyCode(code string) string {
	switch code {
	case dependency.CodeChecksumMismatch:
		return "toolchain_checksum_mismatch"
	case dependency.CodeDownloadFailed:
		return "toolchain_download_failed"
	case dependency.CodeEgressDenied:
		return "sandbox_egress_unavailable"
	case dependency.CodeNotInstalled:
		return "not_installed"
	case dependency.CodeUnknownTarget:
		return "unknown_engine"
	case dependency.CodeInvalidRequest:
		return "invalid_request"
	}
	return code
}

// writeDependencyProblem emits RFC 9457 Problem Details with typed stable dependency fields.
func writeDependencyProblem(c *fiber.Ctx, de *dependency.Error, operationID string) error {
	if de == nil {
		de = dependency.New(dependency.CodeFailed, dependency.PhasePreflight, "Dependency operation failed.", "Review Workspace Settings and retry.", true, nil)
	}
	status := dependency.HTTPStatusForCode(de.Code)
	if status < 400 || status > 599 {
		status = fiber.StatusBadGateway
	}
	if status == fiber.StatusServiceUnavailable && c.GetRespHeader("Retry-After") == "" {
		c.Set("Retry-After", "30")
	}
	if status == fiber.StatusTooManyRequests && c.GetRespHeader("Retry-After") == "" {
		c.Set("Retry-After", "60")
	}
	traceID, _ := c.Locals(localTraceID).(string)
	reqID, _ := c.Locals(localRequestID).(string)
	title := http.StatusText(status)
	if title == "" {
		title = "Dependency Error"
	}
	detail := strings.TrimSpace(de.Message)
	if detail == "" {
		detail = title
	}
	payload := map[string]any{
		"type":        "https://masihawam.dev/problems/" + strings.ReplaceAll(strings.ReplaceAll(de.Code, "_", "-"), " ", "-"),
		"title":       title,
		"status":      status,
		"detail":      detail,
		"instance":    c.Path(),
		"code":        de.Code,
		"error":       legacyDependencyCode(de.Code),
		"retryable":   de.Retryable,
		"timestamp":   time.Now().UTC().Format(time.RFC3339Nano),
		"remediation": de.Remediation,
	}
	if de.Phase != "" {
		payload["phase"] = string(de.Phase)
	}
	if de.Target != "" {
		payload["targetId"] = de.Target
	}
	if operationID != "" {
		payload["operationId"] = operationID
	}
	if traceID != "" {
		payload["traceId"] = traceID
	}
	if reqID != "" {
		payload["requestId"] = reqID
	}
	c.Set(fiber.HeaderContentType, problemContentType)
	body, err := json.Marshal(payload)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).SendString(`{"type":"https://masihawam.dev/problems/internal-error","title":"Internal Server Error","status":500,"detail":"Failed to serialize error response.","code":"internal_error","error":"internal_error"}`)
	}
	return c.Status(status).Send(body)
}

func (s *server) startDependencyOperation(c *fiber.Ctx) error {
	user, ok, err := s.requireUser(c)
	if !ok {
		return err
	}
	if !s.isInstanceAdmin(user) {
		return writeProblem(c, fiber.StatusForbidden, "instance_admin_required", "Instance administrator permission is required to start connector or toolchain operations.")
	}
	limit := uint64(64 << 10)
	if uint64(len(c.Body())) > limit {
		return writeProblem(c, fiber.StatusRequestEntityTooLarge, "request_too_large", "Dependency operation request body is too large.")
	}
	var req dependency.Request
	if err := json.Unmarshal(c.Body(), &req); err != nil {
		return writeDependencyProblem(c, dependency.New(dependency.CodeInvalidRequest, dependency.PhasePreflight, "Invalid dependency operation request body.", "Send kind, targetId, action and optional profiles.", false, err), "")
	}
	op, err := s.opt.Sandbox.StartDependencyOperation(dependency.WithActor(c.UserContext(), user.ID), req)
	if err != nil {
		return sandboxProblem(c, err)
	}
	c.Set("Location", "/api/v1/dependencies/operations/"+op.ID)
	return c.Status(fiber.StatusAccepted).JSON(op)
}

func (s *server) listDependencyOperations(c *fiber.Ctx) error {
	user, ok, err := s.requireUser(c)
	if !ok {
		return err
	}
	kind := dependency.Kind(strings.TrimSpace(c.Query("kind")))
	targetID := strings.TrimSpace(c.Query("targetId"))
	limit := 20
	if raw := strings.TrimSpace(c.Query("limit")); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 && parsed <= 50 {
			limit = parsed
		}
	}
	items, err := s.opt.Sandbox.ListDependencyOperations(dependency.WithActor(c.UserContext(), user.ID), kind, targetID, limit)
	if err != nil {
		return sandboxProblem(c, err)
	}
	return c.JSON(items)
}

func (s *server) getDependencyOperation(c *fiber.Ctx) error {
	user, ok, err := s.requireUser(c)
	if !ok {
		return err
	}
	var after int64
	if raw := strings.TrimSpace(c.Query("after")); raw != "" {
		parsed, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || parsed < 0 {
			return writeDependencyProblem(c, dependency.New(dependency.CodeInvalidRequest, dependency.PhasePreflight, "Invalid operation event sequence cursor.", "Use a non-negative integer for after.", false, err), "")
		}
		after = parsed
	}
	op, err := s.opt.Sandbox.GetDependencyOperation(dependency.WithActor(c.UserContext(), user.ID), c.Params("id"), after)
	if err != nil {
		return sandboxProblem(c, err)
	}
	return c.JSON(op)
}

func (s *server) retryDependencyOperation(c *fiber.Ctx) error {
	user, ok, err := s.requireUser(c)
	if !ok {
		return err
	}
	if !s.isInstanceAdmin(user) {
		return writeProblem(c, fiber.StatusForbidden, "instance_admin_required", "Instance administrator permission is required to retry connector or toolchain operations.")
	}
	op, err := s.opt.Sandbox.RetryDependencyOperation(dependency.WithActor(c.UserContext(), user.ID), c.Params("id"))
	if err != nil {
		return sandboxProblem(c, err)
	}
	c.Set("Location", "/api/v1/dependencies/operations/"+op.ID)
	return c.Status(fiber.StatusAccepted).JSON(op)
}
