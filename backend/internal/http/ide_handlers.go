package httpapi

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/publish"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
)

const maxChangesetBody = 4 * 1024 * 1024

func (s *server) loadAuthorizedProject(c *fiber.Ctx) (*domain.Project, *domain.User, bool, error) {
	user, ok, err := s.requireUser(c)
	if !ok {
		return nil, nil, false, err
	}
	if s.opt.Projects == nil {
		return nil, nil, false, writeProblem(c, fiber.StatusServiceUnavailable, "projects_not_configured", "Projects are not configured on this server.")
	}
	id := c.Params("project")
	if !domain.ValidProjectID(id) {
		return nil, nil, false, writeProblem(c, fiber.StatusBadRequest, "bad_request", "Invalid project identifier.")
	}
	p, err := s.opt.Projects.ProjectByID(c.UserContext(), id)
	if err != nil {
		return nil, nil, false, projectError(c, err)
	}
	if p.OwnerID != "" && p.OwnerID != user.ID {
		return nil, nil, false, writeProblem(c, fiber.StatusForbidden, "project_access_denied", "You do not have permission to access this project.")
	}
	return p, user, true, nil
}

func (s *server) listIDESnapshots(c *fiber.Ctx) error {
	p, _, ok, err := s.loadAuthorizedProject(c)
	if !ok {
		return err
	}
	svc := s.publishService()
	items, err := svc.Store().ListSnapshots(c.UserContext(), p.ID, svc.RevalidateFunc(p.ID))
	if err != nil {
		return err
	}
	if items == nil {
		items = []publish.SnapshotSummary{}
	}
	return c.JSON(fiber.Map{"projectId": p.ID, "snapshots": items})
}

func (s *server) generateIDEDraftSnapshot(c *fiber.Ctx) error {
	p, _, ok, err := s.loadAuthorizedProject(c)
	if !ok {
		return err
	}
	if domain.NormalizeAuthoringMode(p.AuthoringMode) == domain.AuthoringModeHighCode {
		return writeProblem(c, fiber.StatusForbidden, "highcode_no_codegen", "Draft Low-Code generation is not applicable to High-Code projects.")
	}
	summary, err := s.publishService().GenerateDraftSnapshot(c.UserContext(), p.ID)
	if err != nil {
		return writeProblem(c, fiber.StatusUnprocessableEntity, "draft_generation_failed", err.Error())
	}
	return c.Status(fiber.StatusCreated).JSON(summary)
}

func (s *server) getIDESnapshotTree(c *fiber.Ctx) error {
	p, _, ok, err := s.loadAuthorizedProject(c)
	if !ok {
		return err
	}
	genID := c.Params("generation")
	files, err := s.publishService().Store().ReadSnapshotTree(c.UserContext(), p.ID, genID)
	if err != nil {
		if errors.Is(err, publish.ErrSnapshotNotFound) {
			return writeProblem(c, fiber.StatusNotFound, "not_found", "Snapshot generation not found.")
		}
		return err
	}
	if files == nil {
		files = []publish.SnapshotFileEntry{}
	}
	return c.JSON(fiber.Map{"projectId": p.ID, "generationId": genID, "files": files})
}

func (s *server) getIDESnapshotFile(c *fiber.Ctx) error {
	p, _, ok, err := s.loadAuthorizedProject(c)
	if !ok {
		return err
	}
	genID := c.Params("generation")
	relPath := c.Query("path")
	fc, err := s.publishService().Store().ReadSnapshotFile(c.UserContext(), p.ID, genID, relPath)
	if err != nil {
		switch {
		case errors.Is(err, publish.ErrInvalidGenPath):
			return writeProblem(c, fiber.StatusBadRequest, "invalid_path", "Invalid or forbidden file path.")
		case errors.Is(err, publish.ErrSnapshotNotFound), errors.Is(err, publish.ErrSnapshotFile):
			return writeProblem(c, fiber.StatusNotFound, "not_found", "Snapshot file not found.")
		default:
			return err
		}
	}
	return c.JSON(fc)
}

func (s *server) searchIDESnapshot(c *fiber.Ctx) error {
	p, _, ok, err := s.loadAuthorizedProject(c)
	if !ok {
		return err
	}
	genID := c.Params("generation")
	query := c.Query("q")
	limit, _ := strconv.Atoi(c.Query("limit"))
	matches, err := s.publishService().Store().SearchSnapshotFiles(c.UserContext(), p.ID, genID, query, limit)
	if err != nil {
		if errors.Is(err, publish.ErrSnapshotNotFound) {
			return writeProblem(c, fiber.StatusNotFound, "not_found", "Snapshot generation not found.")
		}
		return err
	}
	if matches == nil {
		matches = []publish.SnapshotSearchMatch{}
	}
	return c.JSON(fiber.Map{"projectId": p.ID, "generationId": genID, "matches": matches})
}

func (s *server) requireSourceFiles(c *fiber.Ctx) (*domain.Project, *domain.User, bool, error) {
	p, user, ok, err := s.loadAuthorizedProject(c)
	if !ok {
		return nil, user, false, err
	}
	if s.sourceFiles == nil {
		return nil, user, false, writeProblem(c, fiber.StatusServiceUnavailable, "source_not_configured", "Canonical source storage is not configured on this server.")
	}
	return p, user, true, nil
}

func sourceFilesError(c *fiber.Ctx, err error) error {
	var rc *sourcefiles.RevisionConflictError
	if errors.As(err, &rc) {
		return writeProblemWithExtensions(c, fiber.StatusConflict, "revision_conflict", "Source tree was modified concurrently. Review changes and retry.", map[string]any{
			"expectedRevision":  rc.Expected,
			"currentRevision":   rc.Current,
			"currentTreeDigest": rc.CurrentTreeDigest,
		})
	}
	switch {
	case errors.Is(err, sourcefiles.ErrInvalidPath), errors.Is(err, sourcefiles.ErrPathEscape):
		return writeProblem(c, fiber.StatusBadRequest, "invalid_path", "Invalid or forbidden source file path.")
	case errors.Is(err, sourcefiles.ErrEmptyChangeset), errors.Is(err, sourcefiles.ErrInvalidOp):
		return writeProblem(c, fiber.StatusBadRequest, "invalid_changeset", err.Error())
	case errors.Is(err, sourcefiles.ErrNotFound):
		return writeProblem(c, fiber.StatusNotFound, "not_found", "Source file or revision not found.")
	case errors.Is(err, sourcefiles.ErrFileTooLarge), errors.Is(err, sourcefiles.ErrStorageLimit):
		return writeProblem(c, fiber.StatusRequestEntityTooLarge, "storage_limit_exceeded", err.Error())
	default:
		return err
	}
}

func (s *server) getSourceTree(c *fiber.Ctx) error {
	p, _, ok, err := s.requireSourceFiles(c)
	if !ok {
		return err
	}
	if domain.NormalizeAuthoringMode(p.AuthoringMode) != domain.AuthoringModeHighCode {
		return writeProblem(c, fiber.StatusForbidden, "lowcode_read_only", "Canonical source tree is only available for High-Code projects.")
	}
	tree, err := s.sourceFiles.Tree(c.UserContext(), p.ID)
	if err != nil {
		return sourceFilesError(c, err)
	}
	return c.JSON(tree)
}

func (s *server) getSourceFile(c *fiber.Ctx) error {
	p, _, ok, err := s.requireSourceFiles(c)
	if !ok {
		return err
	}
	if domain.NormalizeAuthoringMode(p.AuthoringMode) != domain.AuthoringModeHighCode {
		return writeProblem(c, fiber.StatusForbidden, "lowcode_read_only", "Canonical source files are only available for High-Code projects.")
	}
	relPath := c.Query("path")
	rev, _ := strconv.ParseInt(c.Query("revision"), 10, 64)
	fc, err := s.sourceFiles.ReadFile(c.UserContext(), p.ID, relPath, rev)
	if err != nil {
		return sourceFilesError(c, err)
	}
	return c.JSON(fc)
}

func (s *server) searchSourceFiles(c *fiber.Ctx) error {
	p, _, ok, err := s.requireSourceFiles(c)
	if !ok {
		return err
	}
	if domain.NormalizeAuthoringMode(p.AuthoringMode) != domain.AuthoringModeHighCode {
		return writeProblem(c, fiber.StatusForbidden, "lowcode_read_only", "Canonical source search is only available for High-Code projects.")
	}
	query := c.Query("q")
	limit, _ := strconv.Atoi(c.Query("limit"))
	matches, err := s.sourceFiles.Search(c.UserContext(), p.ID, query, limit)
	if err != nil {
		return sourceFilesError(c, err)
	}
	if matches == nil {
		matches = []sourcefiles.SearchMatch{}
	}
	return c.JSON(fiber.Map{"projectId": p.ID, "matches": matches})
}

func (s *server) applySourceChangeset(c *fiber.Ctx) error {
	p, user, ok, err := s.requireSourceFiles(c)
	if !ok {
		return err
	}
	if domain.NormalizeAuthoringMode(p.AuthoringMode) != domain.AuthoringModeHighCode {
		return writeProblem(c, fiber.StatusForbidden, "lowcode_read_only", "Low-Code generated source is read-only. Source edits are denied.")
	}
	if len(c.Body()) > maxChangesetBody {
		return writeProblem(c, fiber.StatusRequestEntityTooLarge, "storage_limit_exceeded", "Changeset body exceeds maximum size.")
	}
	var req sourcefiles.ChangesetRequest
	if err := json.Unmarshal(c.Body(), &req); err != nil {
		return writeProblem(c, fiber.StatusBadRequest, "bad_request", "Invalid changeset JSON payload.")
	}
	curRev := strconv.FormatInt(req.ExpectedRevision, 10)
	if tree, tErr := s.sourceFiles.Tree(c.UserContext(), p.ID); tErr == nil {
		curRev = strconv.FormatInt(tree.Revision, 10)
	}
	if admitted, aErr := s.admitAgentRESTMutation(c, user, p.ID, "", p.AuthoringMode, curRev); !admitted {
		return aErr
	}
	req.Author = user.Email
	req.Source = "http"
	meta, err := s.sourceFiles.ApplyChangeset(c.UserContext(), p.ID, req)
	if err != nil {
		return sourceFilesError(c, err)
	}
	s.rebindAgentRESTRevision(c, user, p.ID, curRev, strconv.FormatInt(meta.Revision, 10))
	return c.JSON(meta)
}

func (s *server) getSourceHistory(c *fiber.Ctx) error {
	p, _, ok, err := s.requireSourceFiles(c)
	if !ok {
		return err
	}
	if domain.NormalizeAuthoringMode(p.AuthoringMode) != domain.AuthoringModeHighCode {
		return writeProblem(c, fiber.StatusForbidden, "lowcode_read_only", "Source revision history is only available for High-Code projects.")
	}
	limit, _ := strconv.Atoi(c.Query("limit"))
	revs, err := s.sourceFiles.History(c.UserContext(), p.ID, limit)
	if err != nil {
		return sourceFilesError(c, err)
	}
	if revs == nil {
		revs = []sourcefiles.RevisionMeta{}
	}
	return c.JSON(fiber.Map{"projectId": p.ID, "revisions": revs})
}

func (s *server) getSourceDiff(c *fiber.Ctx) error {
	p, _, ok, err := s.requireSourceFiles(c)
	if !ok {
		return err
	}
	if domain.NormalizeAuthoringMode(p.AuthoringMode) != domain.AuthoringModeHighCode {
		return writeProblem(c, fiber.StatusForbidden, "lowcode_read_only", "Source diff is only available for High-Code projects.")
	}
	fromRev, _ := strconv.ParseInt(c.Query("from"), 10, 64)
	toRev, _ := strconv.ParseInt(c.Query("to"), 10, 64)
	filterPath := strings.TrimSpace(c.Query("path"))
	diff, err := s.sourceFiles.Diff(c.UserContext(), p.ID, fromRev, toRev, filterPath)
	if err != nil {
		return sourceFilesError(c, err)
	}
	return c.JSON(diff)
}

type revertSourceRequest struct {
	TargetRevision   int64  `json:"targetRevision"`
	ExpectedRevision int64  `json:"expectedRevision"`
	Message          string `json:"message,omitempty"`
}

func (s *server) revertSourceRevision(c *fiber.Ctx) error {
	p, user, ok, err := s.requireSourceFiles(c)
	if !ok {
		return err
	}
	if domain.NormalizeAuthoringMode(p.AuthoringMode) != domain.AuthoringModeHighCode {
		return writeProblem(c, fiber.StatusForbidden, "lowcode_read_only", "Low-Code generated source is read-only. Revert is denied.")
	}
	var req revertSourceRequest
	if err := json.Unmarshal(c.Body(), &req); err != nil {
		return writeProblem(c, fiber.StatusBadRequest, "bad_request", "Invalid revert request payload.")
	}
	curRev := strconv.FormatInt(req.ExpectedRevision, 10)
	if tree, tErr := s.sourceFiles.Tree(c.UserContext(), p.ID); tErr == nil {
		curRev = strconv.FormatInt(tree.Revision, 10)
	}
	if admitted, aErr := s.admitAgentRESTMutation(c, user, p.ID, "", p.AuthoringMode, curRev); !admitted {
		return aErr
	}
	meta, err := s.sourceFiles.Revert(c.UserContext(), p.ID, req.TargetRevision, req.ExpectedRevision, user.Email, "http", req.Message)
	if err != nil {
		return sourceFilesError(c, err)
	}
	s.rebindAgentRESTRevision(c, user, p.ID, curRev, strconv.FormatInt(meta.Revision, 10))
	return c.JSON(meta)
}
