package httpapi

import (
	"encoding/json"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/execbroker"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
)

func (s *server) getIDETimeline(c *fiber.Ctx) error {
	p, _, ok, err := s.loadAuthorizedHighCodeProject(c)
	if !ok {
		return err
	}
	if s.sourceFiles == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "source_not_configured", "Canonical source storage is not configured.")
	}
	tree, err := s.sourceFiles.Tree(c.UserContext(), p.ID)
	if err != nil {
		return sourceFilesError(c, err)
	}
	tlPath := execbroker.ResolveTimelinePath(c.UserContext(), s.sourceFiles, p.ID)

	var timeline *execbroker.MediaTimeline
	if fc, rErr := s.sourceFiles.ReadFile(c.UserContext(), p.ID, tlPath, 0); rErr == nil {
		var parsed execbroker.MediaTimeline
		if json.Unmarshal([]byte(fc.Content), &parsed) == nil {
			timeline = &parsed
		}
	}
	return c.JSON(fiber.Map{
		"projectId":    p.ID,
		"revision":     tree.Revision,
		"treeDigest":   tree.TreeDigest,
		"timelinePath": tlPath,
		"timeline":     timeline,
	})
}

func (s *server) putIDETimeline(c *fiber.Ctx) error {
	p, user, ok, err := s.loadAuthorizedHighCodeProject(c)
	if !ok {
		return err
	}
	if s.sourceFiles == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "source_not_configured", "Canonical source storage is not configured.")
	}
	var body struct {
		ExpectedRevision int64                    `json:"expectedRevision"`
		Message          string                   `json:"message,omitempty"`
		Timeline         execbroker.MediaTimeline `json:"timeline"`
	}
	if err := json.Unmarshal(c.Body(), &body); err != nil {
		return writeProblem(c, fiber.StatusBadRequest, "bad_request", "Invalid timeline payload.")
	}
	if err := execbroker.ValidateMediaTimeline(body.Timeline); err != nil {
		return previewBrokerError(c, err)
	}
	tree, err := s.sourceFiles.Tree(c.UserContext(), p.ID)
	if err != nil {
		return sourceFilesError(c, err)
	}
	curRev := strconv.FormatInt(tree.Revision, 10)
	if admitted, aErr := s.admitAgentRESTMutation(c, user, p.ID, "", p.AuthoringMode, curRev); !admitted {
		return aErr
	}
	if body.Timeline.SchemaVersion == 0 {
		body.Timeline.SchemaVersion = 1
	}
	tlPath := execbroker.ResolveTimelinePath(c.UserContext(), s.sourceFiles, p.ID)
	raw, err := json.MarshalIndent(body.Timeline, "", "  ")
	if err != nil {
		return err
	}
	msg := strings.TrimSpace(body.Message)
	if msg == "" {
		msg = "Update " + tlPath
	}
	meta, err := s.sourceFiles.ApplyChangeset(c.UserContext(), p.ID, sourcefiles.ChangesetRequest{
		ExpectedRevision: body.ExpectedRevision,
		Message:          msg,
		Author:           user.Email,
		Source:           "http",
		Ops:              []sourcefiles.ChangeOp{{Op: "upsert", Path: tlPath, Content: string(raw) + "\n"}},
	})
	if err != nil {
		return sourceFilesError(c, err)
	}
	s.rebindAgentRESTRevision(c, user, p.ID, curRev, strconv.FormatInt(meta.Revision, 10))
	return c.JSON(fiber.Map{
		"projectId":    p.ID,
		"revision":     meta.Revision,
		"timelinePath": tlPath,
		"timeline":     body.Timeline,
	})
}
