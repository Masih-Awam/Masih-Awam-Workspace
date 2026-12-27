package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandbox"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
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

// AtomicProjectStore is optionally implemented by stores supporting atomic
// cross-process revision checks and locked read-modify-write mutations.
type AtomicProjectStore interface {
	MutateProject(ctx context.Context, id string, expectedVersion *int64, fn func(current domain.Project) (domain.Project, error)) (domain.Project, int64, error)
	SaveProjectWithRevision(ctx context.Context, p domain.Project, expectedVersion *int64) (domain.Project, int64, error)
}

// isProjectDocumentPath matches /api/v1/projects, /api/v1/projects/<id>, and /api/v1/projects/<id>/files/changeset.
func isProjectDocumentPath(p string) bool {
	if p == "/api/v1/projects" {
		return true
	}
	if strings.HasPrefix(p, "/api/v1/projects/") && strings.HasSuffix(p, "/files/changeset") {
		return true
	}
	rest, ok := strings.CutPrefix(p, "/api/v1/projects/")
	return ok && rest != "" && !strings.Contains(rest, "/")
}

func isProjectMediaInputPath(p string) bool {
	rest, ok := strings.CutPrefix(p, "/api/v1/projects/")
	if !ok {
		return false
	}
	parts := strings.Split(rest, "/")
	return len(parts) == 3 && parts[0] != "" && parts[1] == "ide" && parts[2] == "media-inputs"
}

// maxUnreadBody is the largest body that is read just to be refused (see limitBody).
const maxUnreadBody = 1 << 20

func limitBody(limit int) fiber.Handler {
	return func(c *fiber.Ctx) error {
		if isProjectDocumentPath(c.Path()) || isProjectAssetPath(c.Path()) || isProjectMediaInputPath(c.Path()) {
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

	rawMode := strings.TrimSpace(str("authoringMode"))
	if !domain.ValidAuthoringMode(rawMode) {
		return nil, domain.ErrInvalidProject
	}
	mode := domain.NormalizeAuthoringMode(rawMode)

	kind := str("kind")
	stackID := strings.TrimSpace(str("stackId"))
	if stackID == "" || len(stackID) > 64 {
		return nil, domain.ErrInvalidProject
	}

	frameworkID := strings.TrimSpace(str("frameworkId"))
	if mode == domain.AuthoringModeHighCode {
		if !domain.ValidHighCodeKind(kind) {
			return nil, domain.ErrInvalidProject
		}
		if requireAvailable {
			if err := domain.ValidateHighCodeStack(kind, stackID); err != nil {
				return nil, err
			}
		}
	} else {
		if !domain.ValidProjectKind(kind) {
			return nil, domain.ErrInvalidProject
		}
		if requireAvailable {
			if err := domain.ValidateAvailableStack(kind, stackID, frameworkID); err != nil {
				return nil, err
			}
		}
	}

	now := time.Now().UTC()
	doc["name"] = name
	delete(doc, "ownerId")
	if rawMode != "" {
		doc["authoringMode"] = mode
	}
	doc["updatedAt"] = now.UnixMilli()
	if studio.VersionOf(doc) <= 1 {
		if _, ok := doc["version"]; !ok {
			doc["version"] = int64(1)
		}
	}

	encoded, err := json.Marshal(doc)
	if err != nil {
		return nil, domain.ErrInvalidProject
	}

	return &domain.Project{
		ID:            id,
		Name:          name,
		Kind:          kind,
		StackID:       stackID,
		AuthoringMode: mode,
		Data:          string(encoded),
		CreatedAt:     now,
		UpdatedAt:     now,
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

func writeVersionConflict(c *fiber.Ctx, expected *int64, current int64) error {
	ext := map[string]any{
		"currentVersion": current,
	}
	if expected != nil {
		ext["expectedVersion"] = *expected
	}
	return writeProblemWithExtensions(c, fiber.StatusConflict, "version_conflict", "Project was modified concurrently. Refresh and retry.", ext)
}

func projectError(c *fiber.Ctx, err error) error {
	var vc *store.VersionConflictError
	if errors.As(err, &vc) {
		exp := vc.Expected
		return writeVersionConflict(c, &exp, vc.Current)
	}
	switch {
	case errors.Is(err, studio.ErrVersionConflict):
		return writeProblem(c, fiber.StatusConflict, "version_conflict", "Project was modified concurrently. Refresh and retry.")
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

func canAccessProject(user *domain.User, p *domain.Project) bool {
	if p == nil {
		return false
	}
	if p.OwnerID == "" {
		return true
	}
	return user != nil && p.OwnerID == user.ID
}

func (s *server) listProjects(c *fiber.Ctx) error {
	user, ok, err := s.requireUser(c)
	if !ok {
		return err
	}
	if s.opt.Projects == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "projects_not_configured", "Projects are not configured on this server.")
	}
	items, err := s.opt.Projects.ListProjects(c.UserContext())
	if err != nil {
		return err
	}
	out := make([]json.RawMessage, 0, len(items))
	for i := range items {
		if canAccessProject(user, &items[i]) {
			out = append(out, json.RawMessage(items[i].Data))
		}
	}
	return c.JSON(out)
}

func (s *server) getProject(c *fiber.Ctx) error {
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
	if !canAccessProject(user, p) {
		return writeProblem(c, fiber.StatusForbidden, "project_access_denied", "You do not have permission to access this project.")
	}
	if doc, err := studio.ParseDocument(p.Data); err == nil {
		c.Set("ETag", formatProjectETag(studio.VersionOf(doc)))
	}
	return sendRawJSON(c, fiber.StatusOK, p.Data)
}

func (s *server) createProject(c *fiber.Ctx) error {
	if ok, err := s.requireProjects(c); !ok {
		return err
	}
	user, ok, err := s.requireUser(c)
	if !ok {
		return err
	}
	p, err := parseProjectPayload(c.Body(), "", true)
	if err != nil {
		return projectError(c, err)
	}
	if admitted, aErr := s.admitAgentRESTMutation(c, user, "", p.ID, p.AuthoringMode, ""); !admitted {
		if admitted2, _ := s.admitAgentRESTMutation(c, user, "", p.Name, p.AuthoringMode, ""); !admitted2 {
			return aErr
		}
	}
	if doc, dErr := studio.ParseDocument(p.Data); dErr == nil {
		doc["ownerId"] = user.ID
		if encoded, mErr := json.Marshal(doc); mErr == nil {
			p.Data = string(encoded)
			p.OwnerID = user.ID
		}
	}
	if p.AuthoringMode != domain.AuthoringModeHighCode {
		if rejected, err := rejectHardProjectDiagnostics(c, *p); rejected {
			return err
		}
	}
	if err := s.opt.Projects.CreateProject(c.UserContext(), p); err != nil {
		return projectError(c, err)
	}
	s.rebindAgentRESTRevision(c, user, p.ID, "", "1")
	if p.AuthoringMode == domain.AuthoringModeHighCode && s.sourceFiles != nil {
		if _, initErr := s.sourceFiles.InitWithTemplate(c.UserContext(), p.ID, p.Name, p.StackID, user.Email); initErr != nil {
			slog.Warn("failed to initialize high-code source tree", "project", p.ID, "template", p.StackID, "err", initErr)
		}
	}
	s.events.Publish(studio.ProjectEvent{Type: "project.updated", ProjectID: p.ID, Version: 1, Source: "http"})
	c.Set("ETag", formatProjectETag(1))
	return sendRawJSON(c, fiber.StatusCreated, p.Data)
}

func (s *server) saveProject(c *fiber.Ctx) error {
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
	p, err := parseProjectPayload(c.Body(), id, false)
	if err != nil {
		return projectError(c, err)
	}
	ifMatch := strings.TrimSpace(c.Get("If-Match"))
	expectedVer, hasIfMatch, err := parseProjectETag(ifMatch)
	if err != nil {
		return writeProblem(c, fiber.StatusBadRequest, "bad_request", "Invalid If-Match ETag header.")
	}

	var expectedPtr *int64
	if hasIfMatch {
		exp := expectedVer
		expectedPtr = &exp
	}

	if p.AuthoringMode != domain.AuthoringModeHighCode {
		if rejected, err := rejectHardProjectDiagnostics(c, *p); rejected {
			return err
		}
	}

	existing, err := s.opt.Projects.ProjectByID(c.UserContext(), id)
	if err != nil {
		return projectError(c, err)
	}
	if !canAccessProject(user, existing) {
		return writeProblem(c, fiber.StatusForbidden, "project_access_denied", "You do not have permission to access this project.")
	}
	var existingVer int64 = 1
	if existingDoc, dErr := studio.ParseDocument(existing.Data); dErr == nil {
		existingVer = studio.VersionOf(existingDoc)
	}
	if admitted, aErr := s.admitAgentRESTMutation(c, user, existing.ID, "", existing.AuthoringMode, strconv.FormatInt(existingVer, 10)); !admitted {
		return aErr
	}
	if existing.OwnerID != "" {
		p.OwnerID = existing.OwnerID
		if doc, dErr := studio.ParseDocument(p.Data); dErr == nil {
			doc["ownerId"] = existing.OwnerID
			if encoded, mErr := json.Marshal(doc); mErr == nil {
				p.Data = string(encoded)
			}
		}
	}

	var savedData string
	var nextVer int64
	if atomic, ok := s.opt.Projects.(AtomicProjectStore); ok {
		updated, ver, err := atomic.SaveProjectWithRevision(c.UserContext(), *p, expectedPtr)
		if err != nil {
			return projectError(c, err)
		}
		savedData = updated.Data
		nextVer = ver
	} else {
		existing, err := s.opt.Projects.ProjectByID(c.UserContext(), id)
		if err != nil {
			return projectError(c, err)
		}
		existingDoc, err := studio.ParseDocument(existing.Data)
		if err != nil {
			return projectError(c, domain.ErrInvalidProject)
		}
		currentVer := studio.VersionOf(existingDoc)
		if hasIfMatch && expectedVer != currentVer {
			return writeVersionConflict(c, expectedPtr, currentVer)
		}

		doc, err := studio.ParseDocument(p.Data)
		if err != nil {
			return projectError(c, domain.ErrInvalidProject)
		}
		nextVer = currentVer + 1
		doc["version"] = nextVer
		encoded, err := json.Marshal(doc)
		if err != nil {
			return projectError(c, domain.ErrInvalidProject)
		}
		p.Data = string(encoded)

		if err := s.opt.Projects.SaveProject(c.UserContext(), p); err != nil {
			return projectError(c, err)
		}
		savedData = p.Data
	}

	s.events.Publish(studio.ProjectEvent{Type: "project.updated", ProjectID: p.ID, Version: nextVer, Source: "http"})
	s.rebindAgentRESTRevision(c, user, p.ID, strconv.FormatInt(existingVer, 10), strconv.FormatInt(nextVer, 10))
	c.Set("ETag", formatProjectETag(nextVer))
	return sendRawJSON(c, fiber.StatusOK, savedData)
}

func rejectHardProjectDiagnostics(c *fiber.Ctx, p domain.Project) (bool, error) {
	hard, _, _ := studio.PartitionSaveDiagnostics(studio.ValidateProject(p))
	if len(hard) == 0 {
		return false, nil
	}
	errs := make([]ValidationError, 0, len(hard))
	for _, d := range hard {
		errs = append(errs, ValidationError{
			Pointer: d.Pointer,
			Detail:  d.Detail,
			Code:    d.Code,
		})
	}
	return true, writeValidationProblem(c, "validation_error", studio.FormatHardValidationError(hard).Error(), errs)
}

func formatProjectETag(version int64) string {
	return fmt.Sprintf(`"v%d"`, version)
}

func parseProjectETag(raw string) (int64, bool, error) {
	if raw == "" {
		return 0, false, nil
	}
	trimmed := strings.TrimSpace(raw)
	trimmed = strings.TrimPrefix(trimmed, "W/")
	trimmed = strings.Trim(trimmed, `"`)
	trimmed = strings.TrimPrefix(trimmed, "v")
	v, err := strconv.ParseInt(trimmed, 10, 64)
	if err != nil || v <= 0 {
		return 0, false, domain.ErrInvalidProject
	}
	return v, true, nil
}

func (s *server) deleteProject(c *fiber.Ctx) error {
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
	existing, err := s.opt.Projects.ProjectByID(c.UserContext(), id)
	if err != nil {
		return projectError(c, err)
	}
	if !canAccessProject(user, existing) {
		return writeProblem(c, fiber.StatusForbidden, "project_access_denied", "You do not have permission to access this project.")
	}
	var existingDelVer int64 = 1
	if existingDoc, dErr := studio.ParseDocument(existing.Data); dErr == nil {
		existingDelVer = studio.VersionOf(existingDoc)
	}
	if admitted, aErr := s.admitAgentRESTMutation(c, user, existing.ID, "", existing.AuthoringMode, strconv.FormatInt(existingDelVer, 10)); !admitted {
		return aErr
	}
	if err := s.opt.Projects.DeleteProject(c.UserContext(), id); err != nil {
		return projectError(c, err)
	}
	s.events.Publish(studio.ProjectEvent{Type: "project.deleted", ProjectID: id, Source: "http"})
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
