package httpapi

import (
	"strings"

	"github.com/gofiber/fiber/v2"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/syncstate"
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
	if !canAccessProject(user, p) {
		return writeProblem(c, fiber.StatusForbidden, "project_access_denied", "You do not have permission to access this project.")
	}

	creds := captureStreamCredentials(c)
	lastEventID := strings.TrimSpace(c.Get("Last-Event-ID"))
	helloEpoch := s.events.CurrentEpoch()
	helloCursor := s.events.CurrentCursor()
	helloSeq := cursorSequence(helloCursor)
	reset, resyncReason := evaluateLastEventID(lastEventID, helloEpoch, helloSeq)

	// Subscribe before reading the authoritative snapshot so a commit during snapshot
	// capture is either reflected in the head or queued as a live event.
	ch, unsub := s.events.Subscribe(id)

	p, err = s.opt.Projects.ProjectByID(c.UserContext(), id)
	if err != nil {
		unsub()
		return projectError(c, err)
	}
	if !canAccessProject(user, p) {
		unsub()
		return writeProblem(c, fiber.StatusForbidden, "project_access_denied", "You do not have permission to access this project.")
	}
	head := projectHeadSnapshot{
		version:   1,
		resources: syncstate.Snapshot(s.opt.ProjectsDir, id),
	}
	if doc, dErr := studio.ParseDocument(p.Data); dErr == nil {
		head.version = studio.VersionOf(doc)
	}
	if s.sourceFiles != nil {
		sh, hErr := s.sourceFiles.Head(c.UserContext(), id)
		if hErr != nil {
			unsub()
			return sourceFilesError(c, hErr)
		}
		head.revision = sh.Revision
		head.treeDigest = sh.TreeDigest
	}

	setSSEHeaders(c)
	c.Context().SetBodyStreamWriter(s.projectEventsStream(id, creds, ch, unsub, head, helloCursor, helloEpoch, reset, resyncReason))
	return nil
}
