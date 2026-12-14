package httpapi

import (
	"context"
	"encoding/json"
	"log/slog"
	"regexp"
	"strings"

	"github.com/gofiber/fiber/v2"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
)

// TraceEventStore durably retains Workspace-side stage events keyed by account and W3C trace id.
type TraceEventStore interface {
	AppendAssistantTraceEvents(ctx context.Context, accountID, traceID string, events []domain.AssistantTraceEvent) (int, error)
	AssistantTraceEvents(ctx context.Context, accountID, traceID string) ([]domain.AssistantTraceEvent, error)
}

var (
	traceIDPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)
	secretPattern  = regexp.MustCompile(`(?i)(bearer\s+[A-Za-z0-9._~+/=-]{8,}|(?:api[_-]?key|token|secret|password)["']?\s*[:=]\s*["']?[^\s"',;]{4,}|sk-[A-Za-z0-9]{8,})`)
	stageStatuses  = map[string]bool{"ok": true, "warn": true, "error": true}
)

type traceEventBody struct {
	Stage    string `json:"stage"`
	Status   string `json:"status"`
	Code     string `json:"code"`
	Detail   string `json:"detail"`
	Revision string `json:"revision"`
}

// redactDetail bounds a stage detail and removes anything that looks like a credential. Prompts and model output never belong here.
func redactDetail(s string) string {
	return truncateUTF8(secretPattern.ReplaceAllString(strings.TrimSpace(s), "[REDACTED]"), 400)
}

func (s *server) postTraceEvents(c *fiber.Ctx) error {
	user, ok, err := s.requireUser(c)
	if !ok {
		return err
	}
	if s.opt.TraceEvents == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "trace_not_configured", "Trace retention is not configured.")
	}
	var body struct {
		TraceID string           `json:"trace_id"`
		Events  []traceEventBody `json:"events"`
	}
	if err := json.Unmarshal(c.Body(), &body); err != nil || !traceIDPattern.MatchString(body.TraceID) {
		return writeProblem(c, fiber.StatusBadRequest, "bad_request", "trace_id must be a 32-character lowercase hex W3C trace id.")
	}
	if len(body.Events) == 0 || len(body.Events) > domain.MaxTraceEventsPerRequest {
		return writeProblem(c, fiber.StatusUnprocessableEntity, "invalid_events", "events must hold 1 to 50 entries.")
	}
	events := make([]domain.AssistantTraceEvent, 0, len(body.Events))
	for _, e := range body.Events {
		if strings.TrimSpace(e.Stage) == "" || !stageStatuses[e.Status] {
			return writeProblem(c, fiber.StatusUnprocessableEntity, "invalid_events", "each event needs a stage and a status of ok, warn or error.")
		}
		events = append(events, domain.AssistantTraceEvent{
			Stage: truncateUTF8(e.Stage, 48), Status: e.Status, Code: truncateUTF8(e.Code, 64), Detail: redactDetail(e.Detail), Revision: truncateUTF8(e.Revision, 64),
		})
	}
	stored, err := s.opt.TraceEvents.AppendAssistantTraceEvents(c.UserContext(), user.ID, body.TraceID, events)
	if err != nil {
		slog.Error("trace.events_failed", append(traceLogFields(c), "event", "trace.events_failed", "trace_id", body.TraceID, "err", err)...)
		return writeProblem(c, fiber.StatusInternalServerError, "trace_save_failed", "The trace events could not be retained.")
	}
	slog.Info("trace.events_saved", append(traceLogFields(c), "event", "trace.events_saved", "operation_trace_id", body.TraceID, "stored", stored, "received", len(events))...)
	return c.JSON(fiber.Map{"stored": stored, "received": len(events)})
}

func (s *server) getTraceEvents(c *fiber.Ctx) error {
	user, ok, err := s.requireUser(c)
	if !ok {
		return err
	}
	if s.opt.TraceEvents == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "trace_not_configured", "Trace retention is not configured.")
	}
	traceID := strings.ToLower(c.Params("trace"))
	if !traceIDPattern.MatchString(traceID) {
		return writeProblem(c, fiber.StatusBadRequest, "bad_request", "trace must be a 32-character hex W3C trace id.")
	}
	rows, err := s.opt.TraceEvents.AssistantTraceEvents(c.UserContext(), user.ID, traceID)
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		return writeProblem(c, fiber.StatusNotFound, "trace_not_found", "No Workspace stages were retained for this trace.")
	}
	out := make([]fiber.Map, 0, len(rows))
	for _, r := range rows {
		out = append(out, fiber.Map{"seq": r.Seq, "stage": r.Stage, "status": r.Status, "code": r.Code, "detail": r.Detail, "revision": r.Revision, "at": r.CreatedAt})
	}
	return c.JSON(fiber.Map{"trace_id": traceID, "events": out})
}
