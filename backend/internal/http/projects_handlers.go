package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandbox"
)

const (
	defaultBodyLimit = 64 * 1024
	maxProjectBody   = 8 * 1024 * 1024
)

// ProjectStore persists workspace projects on the server.
type ProjectStore interface {
	ListProjects(ctx context.Context) ([]domain.Project, error)
	ProjectByID(ctx context.Context, id string) (*domain.Project, error)
	CreateProject(ctx context.Context, p *domain.Project) error
	SaveProject(ctx context.Context, p *domain.Project) error
	DeleteProject(ctx context.Context, id string) error
}

// isProjectDocumentPath matches /api/v1/projects and /api/v1/projects/<id> (excluding nested routes like /connection or /data).
func isProjectDocumentPath(p string) bool {
	if p == "/api/v1/projects" {
		return true
	}
	rest, ok := strings.CutPrefix(p, "/api/v1/projects/")
	return ok && rest != "" && !strings.Contains(rest, "/")
}

// maxUnreadBody is the largest body that is read just to be refused (see limitBody).
const maxUnreadBody = 1 << 20

func limitBody(limit int) fiber.Handler {
	return func(c *fiber.Ctx) error {
		if isProjectDocumentPath(c.Path()) || isProjectAssetPath(c.Path()) || c.Path() == "/api/v1/ai/messages" || c.Path() == documentsPath {
			return c.Next()
		}
		// A body announced as large is refused before it is read: reading it to measure it would hold all of it in memory,
		// up to the server's body limit, for a request that is refused anyway. A modest one is read and measured as before,
		// which also takes it off the connection.
		if c.Request().Header.ContentLength() > maxUnreadBody {
			return fiber.NewError(fiber.StatusRequestEntityTooLarge, "request too large")
		}
		if len(c.Body()) > limit {
			return fiber.NewError(fiber.StatusRequestEntityTooLarge, "request too large")
		}
		return c.Next()
	}
}

func parseProjectPayload(raw []byte, expectedID string, requireAvailable bool) (*domain.Project, error) {
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil || doc == nil {
		return nil, domain.ErrInvalidProject
	}

	str := func(key string) string {
		v, _ := doc[key].(string)
		return v
	}

	id := str("id")
	if expectedID != "" && id != expectedID {
		return nil, domain.ErrInvalidProject
	}
	if !domain.ValidProjectID(id) {
		return nil, domain.ErrInvalidProject
	}

	name := strings.TrimSpace(str("name"))
	if name == "" || len(name) > 200 {
		return nil, domain.ErrInvalidProject
	}

	kind := str("kind")
	if !domain.ValidProjectKind(kind) {
		return nil, domain.ErrInvalidProject
	}

	stackID := strings.TrimSpace(str("stackId"))
	if stackID == "" || len(stackID) > 64 {
		return nil, domain.ErrInvalidProject
	}

	frameworkID := strings.TrimSpace(str("frameworkId"))
	if requireAvailable {
		if err := domain.ValidateAvailableStack(kind, stackID, frameworkID); err != nil {
			return nil, err
		}
	}

	now := time.Now().UTC()
	doc["name"] = name
	doc["updatedAt"] = now.UnixMilli()

	encoded, err := json.Marshal(doc)
	if err != nil {
		return nil, domain.ErrInvalidProject
	}

	return &domain.Project{
		ID:        id,
		Name:      name,
		Kind:      kind,
		StackID:   stackID,
		Data:      string(encoded),
		CreatedAt: now,
		UpdatedAt: now,
	}, nil
}

func (s *server) requireProjects(c *fiber.Ctx) (bool, error) {
	if _, ok, err := s.requireUser(c); !ok {
		return false, err
	}
	if s.opt.Projects == nil {
		return false, writeProblem(c, fiber.StatusServiceUnavailable, "projects_not_configured", "Projects are not configured on this server.")
	}
	return true, nil
}

func projectError(c *fiber.Ctx, err error) error {
	switch {
	case errors.Is(err, domain.ErrInvalidProject):
		return writeProblem(c, fiber.StatusBadRequest, "bad_request", "Invalid project payload.")
	case errors.Is(err, domain.ErrUnsupportedStack):
		return writeProblem(c, fiber.StatusBadRequest, "unsupported_stack", "Unsupported project stack or framework.")
	case errors.Is(err, domain.ErrConflict):
		return writeProblem(c, fiber.StatusConflict, "already_exists", "A project with this identifier already exists.")
	case errors.Is(err, domain.ErrNotFound):
		return writeProblem(c, fiber.StatusNotFound, "not_found", "Project not found.")
	}
	return err
}

func sendRawJSON(c *fiber.Ctx, status int, raw string) error {
	c.Status(status).Set(fiber.HeaderContentType, fiber.MIMEApplicationJSONCharsetUTF8)
	return c.SendString(raw)
}

func (s *server) listProjects(c *fiber.Ctx) error {
	if ok, err := s.requireProjects(c); !ok {
		return err
	}
	items, err := s.opt.Projects.ListProjects(c.UserContext())
	if err != nil {
		return err
	}
	out := make([]json.RawMessage, 0, len(items))
	for _, item := range items {
		out = append(out, json.RawMessage(item.Data))
	}
	return c.JSON(out)
}

func (s *server) getProject(c *fiber.Ctx) error {
	if ok, err := s.requireProjects(c); !ok {
		return err
	}
	id := c.Params("project")
	if !domain.ValidProjectID(id) {
		return writeProblem(c, fiber.StatusBadRequest, "bad_request", "Invalid project identifier.")
	}
	p, err := s.opt.Projects.ProjectByID(c.UserContext(), id)
	if err != nil {
		return projectError(c, err)
	}
	return sendRawJSON(c, fiber.StatusOK, p.Data)
}

func (s *server) createProject(c *fiber.Ctx) error {
	if ok, err := s.requireProjects(c); !ok {
		return err
	}
	p, err := parseProjectPayload(c.Body(), "", true)
	if err != nil {
		return projectError(c, err)
	}
	if err := s.opt.Projects.CreateProject(c.UserContext(), p); err != nil {
		return projectError(c, err)
	}
	return sendRawJSON(c, fiber.StatusCreated, p.Data)
}

func (s *server) saveProject(c *fiber.Ctx) error {
	if ok, err := s.requireProjects(c); !ok {
		return err
	}
	id := c.Params("project")
	if !domain.ValidProjectID(id) {
		return writeProblem(c, fiber.StatusBadRequest, "bad_request", "Invalid project identifier.")
	}
	p, err := parseProjectPayload(c.Body(), id, false)
	if err != nil {
		return projectError(c, err)
	}
	unlock := s.lockProjectRevision(id)
	err = s.opt.Projects.SaveProject(c.UserContext(), p)
	unlock()
	if err != nil {
		return projectError(c, err)
	}
	return sendRawJSON(c, fiber.StatusOK, p.Data)
}

func (s *server) deleteProject(c *fiber.Ctx) error {
	if ok, err := s.requireProjects(c); !ok {
		return err
	}
	id := c.Params("project")
	if !domain.ValidProjectID(id) {
		return writeProblem(c, fiber.StatusBadRequest, "bad_request", "Invalid project identifier.")
	}
	if err := s.opt.Projects.DeleteProject(c.UserContext(), id); err != nil {
		return projectError(c, err)
	}
	if s.opt.Migrations != nil {
		if err := s.opt.Migrations.DeleteProjectMigrations(c.UserContext(), id); err != nil {
			slog.Warn("failed to delete project migrations", "project", id, "err", err)
		}
	}
	if s.opt.QueryHistory != nil {
		if err := s.opt.QueryHistory.DeleteProjectQueryHistory(c.UserContext(), id); err != nil {
			slog.Warn("failed to delete project query history", "project", id, "err", err)
		}
	}
	if err := s.opt.Sandbox.DeleteConnection(c.UserContext(), id); err != nil &&
		!errors.Is(err, sandbox.ErrNotConfigured) &&
		!errors.Is(err, sandbox.ErrNoConnection) {
		slog.Warn("failed to delete project sandbox connection", "project", id, "err", err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}
