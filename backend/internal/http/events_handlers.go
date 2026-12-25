package httpapi

import (
	"bufio"
	"encoding/json"
	"fmt"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/valyala/fasthttp"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
)

func (s *server) projectEvents(c *fiber.Ctx) error {
	user, ok, err := s.requireUser(c)
	if !ok {
		return err
	}
	if s.opt.Projects == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "projects_not_configured", "Projects are not configured on this server.")
	}
	id := c.Params("project")
	if !domain.ValidProjectID(id) {
		return writeProblem(c, fiber.StatusBadRequest, "bad_request", "Invalid project identifier.")
	}
	p, err := s.opt.Projects.ProjectByID(c.UserContext(), id)
	if err != nil {
		return projectError(c, err)
	}
	if p.OwnerID != "" && p.OwnerID != user.ID {
		return writeProblem(c, fiber.StatusForbidden, "project_access_denied", "You do not have permission to access this project.")
	}

	var version int64 = 1
	if doc, err := studio.ParseDocument(p.Data); err == nil {
		version = studio.VersionOf(doc)
	}

	ch, unsub := s.events.Subscribe(id)

	c.Set(fiber.HeaderContentType, "text/event-stream; charset=utf-8")
	c.Set(fiber.HeaderCacheControl, "no-cache, no-transform")
	c.Set("X-Accel-Buffering", "no")

	c.Context().SetBodyStreamWriter(fasthttp.StreamWriter(func(w *bufio.Writer) {
		defer unsub()

		hello, _ := json.Marshal(studio.ProjectEvent{
			Type:      "connected",
			ProjectID: id,
			Version:   version,
			Source:    "http",
			Timestamp: time.Now().UTC().Format("2006-01-02T15:04:05.000Z"),
		})
		if _, err := fmt.Fprintf(w, "event: connected\ndata: %s\n\n", hello); err != nil {
			return
		}
		if err := w.Flush(); err != nil {
			return
		}

		ticker := time.NewTicker(25 * time.Second)
		defer ticker.Stop()

		for {
			select {
			case evt, ok := <-ch:
				if !ok {
					return
				}
				payload, err := json.Marshal(evt)
				if err != nil {
					continue
				}
				if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", evt.Type, payload); err != nil {
					return
				}
				if err := w.Flush(); err != nil {
					return
				}
			case <-ticker.C:
				if _, err := w.WriteString(": keepalive\n\n"); err != nil {
					return
				}
				if err := w.Flush(); err != nil {
					return
				}
			}
		}
	}))
	return nil
}
