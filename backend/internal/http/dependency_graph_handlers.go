package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdeps"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandbox"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/syncstate"
)

type projectDepsResponse struct {
	projectdeps.Graph
	List           []projectdeps.NodeSummary `json:"list"`
	ListTotal      int                       `json:"listTotal"`
	ListHasMore    bool                      `json:"listHasMore"`
	ListNextCursor string                    `json:"listNextCursor,omitempty"`
	Consent        *projectdeps.AuditConsent `json:"consentPreview,omitempty"`
}

func projectDepsServiceError(c *fiber.Ctx, err error) error {
	var pdErr *projectdeps.Error
	if errors.As(err, &pdErr) {
		status := pdErr.Status
		if status == 0 {
			status = fiber.StatusBadRequest
		}
		if status == fiber.StatusTooManyRequests {
			c.Set("Retry-After", "5")
		}
		return writeProblemWithExtensions(c, status, pdErr.Code, pdErr.Detail, map[string]any{"retryable": pdErr.Retryable})
	}
	var conflict *sourcefiles.RevisionConflictError
	if errors.As(err, &conflict) {
		return sourceFilesError(c, err)
	}
	switch {
	case errors.Is(err, sourcefiles.ErrNotFound):
		return writeProblem(c, fiber.StatusNotFound, "not_found", "Source file or revision not found.")
	case errors.Is(err, context.DeadlineExceeded):
		return writeProblem(c, fiber.StatusGatewayTimeout, "timeout", "The dependency operation exceeded its deadline.")
	case errors.Is(err, context.Canceled):
		return writeProblem(c, fiber.StatusRequestTimeout, "cancelled", "The dependency operation was cancelled.")
	case errors.Is(err, sourcefiles.ErrInvalidPath), errors.Is(err, sourcefiles.ErrPathEscape):
		return writeProblem(c, fiber.StatusBadRequest, "invalid_path", "Invalid or forbidden source file path.")
	default:
		return writeProblem(c, fiber.StatusInternalServerError, "dependency_service_error", "Could not read project dependency data.")
	}
}

func parseRevisionQuery(c *fiber.Ctx) int64 {
	rev, _ := strconv.ParseInt(strings.TrimSpace(c.Query("revision")), 10, 64)
	if rev < 0 {
		rev = 0
	}
	return rev
}

func (s *server) requireHighCodeProjectDeps(c *fiber.Ctx) (*domain.Project, *domain.User, *projectdeps.Service, bool, error) {
	p, user, ok, err := s.requireSourceFiles(c)
	if !ok {
		return nil, nil, nil, false, err
	}
	if s.projectDeps == nil {
		return nil, nil, nil, false, writeProblem(c, fiber.StatusServiceUnavailable, "source_not_configured", "Dependency service is not configured on this server.")
	}
	if domain.NormalizeAuthoringMode(p.AuthoringMode) != domain.AuthoringModeHighCode {
		return nil, nil, nil, false, writeProblem(c, fiber.StatusForbidden, "lowcode_read_only", "Normalized dependency graph endpoints are only available for High-Code projects.")
	}
	return p, user, s.projectDeps, true, nil
}

func (s *server) getProjectDependencies(c *fiber.Ctx) error {
	projectID := c.Params("project")
	p, _, ok, err := s.loadAuthorizedProject(c)
	if !ok {
		return err
	}
	if domain.NormalizeAuthoringMode(p.AuthoringMode) == domain.AuthoringModeHighCode {
		return s.serveHighCodeDependencies(c, p)
	}
	rep, err := s.auditProjectDependencies(c.UserContext(), projectID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return writeProblem(c, fiber.StatusNotFound, "Not Found", err.Error())
		}
		if errors.Is(err, sandbox.ErrNotConfigured) {
			return writeProblem(c, fiber.StatusServiceUnavailable, "Sandbox Unavailable", err.Error())
		}
		if errors.Is(err, sandbox.ErrToolchainNotInstalled) {
			return writeProblem(c, fiber.StatusPreconditionFailed, "Toolchain Not Installed", err.Error())
		}
		return writeProblem(c, fiber.StatusInternalServerError, "Dependency Audit Failed", err.Error())
	}
	return c.JSON(rep)
}

func (s *server) serveHighCodeDependencies(c *fiber.Ctx, p *domain.Project) error {
	svc := s.projectDeps
	if svc == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "source_not_configured", "Dependency service is not configured on this server.")
	}
	revision := parseRevisionQuery(c)
	rootID := strings.TrimSpace(c.Query("rootId"))
	g, err := svc.Build(c.UserContext(), p.ID, p.AuthoringMode, revision)
	if err != nil {
		return projectDepsServiceError(c, err)
	}
	svc.AttachAuditForRoot(&g, rootID)
	filter := strings.TrimSpace(c.Query("filter"))
	query := strings.TrimSpace(c.Query("q"))
	cursor, _ := strconv.Atoi(c.Query("cursor"))
	if cursor < 0 {
		cursor = 0
	}
	consent := projectdeps.ConsentPreview(g, rootID)
	list, total, hasMore := projectdeps.ListNodes(g, rootID, query, filter, cursor)
	page := projectdeps.GraphPage(g, rootID, "", 0, 1)
	resp := projectDepsResponse{
		Graph: page, List: list, ListTotal: total, ListHasMore: hasMore,
		Consent: &consent,
	}
	if hasMore {
		resp.ListNextCursor = strconv.Itoa(cursor + len(list))
	}
	return c.JSON(resp)
}

func (s *server) getProjectDependenciesGraph(c *fiber.Ctx) error {
	p, _, svc, ok, err := s.requireHighCodeProjectDeps(c)
	if !ok {
		return err
	}
	revision := parseRevisionQuery(c)
	rootID := strings.TrimSpace(c.Query("rootId"))
	g, err := svc.Build(c.UserContext(), p.ID, p.AuthoringMode, revision)
	if err != nil {
		return projectDepsServiceError(c, err)
	}
	nodeID := strings.TrimSpace(c.Query("nodeId"))
	depth, _ := strconv.Atoi(c.Query("depth"))
	page, _ := strconv.Atoi(c.Query("cursor"))
	if page < 1 {
		page = 1
	}
	if rootID != "" && !hasRootID(g, rootID) {
		return writeProblem(c, fiber.StatusBadRequest, "invalid_root", "Unknown dependency root identifier.")
	}
	svc.AttachAuditForRoot(&g, rootID)
	consent := projectdeps.ConsentPreview(g, rootID)
	paged := projectdeps.GraphPage(g, rootID, nodeID, depth, page)
	resp := projectDepsResponse{Graph: paged, List: []projectdeps.NodeSummary{}, Consent: &consent}
	return c.JSON(resp)
}

func hasRootID(g projectdeps.Graph, rootID string) bool {
	for _, r := range g.Roots {
		if r.RootID == rootID {
			return true
		}
	}
	return false
}

func (s *server) explainProjectDependency(c *fiber.Ctx) error {
	p, _, svc, ok, err := s.requireHighCodeProjectDeps(c)
	if !ok {
		return err
	}
	nodeID := strings.TrimSpace(c.Query("nodeId"))
	if nodeID == "" {
		return writeProblem(c, fiber.StatusBadRequest, "invalid_request", "nodeId is required.")
	}
	revision := parseRevisionQuery(c)
	explain, err := svc.Explain(c.UserContext(), p.ID, p.AuthoringMode, revision, nodeID)
	if err != nil {
		return projectDepsServiceError(c, err)
	}
	return c.JSON(explain)
}

func (s *server) diffProjectDependencies(c *fiber.Ctx) error {
	p, _, svc, ok, err := s.requireHighCodeProjectDeps(c)
	if !ok {
		return err
	}
	fromRev, _ := strconv.ParseInt(strings.TrimSpace(c.Query("from")), 10, 64)
	toRev, _ := strconv.ParseInt(strings.TrimSpace(c.Query("to")), 10, 64)
	if fromRev <= 0 || toRev <= 0 {
		return writeProblem(c, fiber.StatusBadRequest, "invalid_request", "from and to revision query parameters are required.")
	}
	rootID := strings.TrimSpace(c.Query("rootId"))
	diff, err := svc.Diff(c.UserContext(), p.ID, p.AuthoringMode, fromRev, toRev, rootID)
	if err != nil {
		return projectDepsServiceError(c, err)
	}
	return c.JSON(diff)
}

func (s *server) getProjectDependencyAuditPreview(c *fiber.Ctx) error {
	p, _, svc, ok, err := s.requireHighCodeProjectDeps(c)
	if !ok {
		return err
	}
	revision := parseRevisionQuery(c)
	rootID := strings.TrimSpace(c.Query("rootId"))
	page := 1
	if raw := strings.TrimSpace(c.Query("cursor")); raw != "" {
		parsed, convErr := strconv.Atoi(raw)
		if convErr != nil || parsed < 1 {
			return writeProblem(c, fiber.StatusBadRequest, "invalid_cursor", "Preview cursor must be a positive page number.")
		}
		page = parsed
	}
	preview, err := svc.PreviewAuditConsent(c.UserContext(), p.ID, p.AuthoringMode, revision, rootID, page)
	if err != nil {
		return projectDepsServiceError(c, err)
	}
	return c.JSON(preview)
}

func (s *server) createProjectDependencyAuditConsent(c *fiber.Ctx) error {
	p, user, svc, ok, err := s.requireHighCodeProjectDeps(c)
	if !ok {
		return err
	}
	if len(c.Body()) > 1<<20 {
		return writeProblem(c, fiber.StatusRequestEntityTooLarge, "payload_too_large", "Consent request exceeds the size limit.")
	}
	var req projectdeps.AuditConsentRequest
	if err := json.Unmarshal(c.Body(), &req); err != nil {
		return writeProblem(c, fiber.StatusBadRequest, "bad_request", "Invalid consent request JSON.")
	}
	rec, err := svc.CreateAuditConsent(c.UserContext(), user.ID, p.ID, p.AuthoringMode, req)
	if err != nil {
		return projectDepsServiceError(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(rec)
}

func (s *server) startProjectDependencyAudit(c *fiber.Ctx) error {
	p, user, svc, ok, err := s.requireHighCodeProjectDeps(c)
	if !ok {
		return err
	}
	if len(c.Body()) > 1<<20 {
		return writeProblem(c, fiber.StatusRequestEntityTooLarge, "payload_too_large", "Audit request exceeds the size limit.")
	}
	var req projectdeps.AuditRequest
	if err := json.Unmarshal(c.Body(), &req); err != nil {
		return writeProblem(c, fiber.StatusBadRequest, "bad_request", "Invalid audit request JSON.")
	}
	rec, err := svc.StartAudit(c.UserContext(), user.ID, p.ID, p.AuthoringMode, req)
	if err != nil {
		return projectDepsServiceError(c, err)
	}
	c.Set("Location", "/api/v1/projects/"+p.ID+"/dependencies/audits/"+rec.ID)
	if rec.Status == "scanning" {
		return c.Status(fiber.StatusAccepted).JSON(rec)
	}
	return c.JSON(rec)
}

func (s *server) getProjectDependencyAudit(c *fiber.Ctx) error {
	p, _, svc, ok, err := s.requireHighCodeProjectDeps(c)
	if !ok {
		return err
	}
	rec, err := svc.GetAudit(p.ID, c.Params("id"))
	if err != nil {
		return projectDepsServiceError(c, err)
	}
	return c.JSON(rec)
}

func (s *server) submitProjectDependencyEvidence(c *fiber.Ctx) error {
	p, _, svc, ok, err := s.requireHighCodeProjectDeps(c)
	if !ok {
		return err
	}
	if len(c.Body()) > projectdeps.MaxEvidenceBytes+64*1024 {
		return writeProblem(c, fiber.StatusRequestEntityTooLarge, "invalid_evidence", "Evidence request exceeds the 4 MiB limit.")
	}
	var sub projectdeps.EvidenceSubmission
	if err := json.Unmarshal(c.Body(), &sub); err != nil {
		return writeProblem(c, fiber.StatusBadRequest, "invalid_evidence", "Invalid evidence JSON envelope.")
	}
	summary, err := svc.StoreEvidence(c.UserContext(), p.ID, sub)
	if err != nil {
		return projectDepsServiceError(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(summary)
}

func (s *server) updateProjectDependencyOverrides(c *fiber.Ctx) error {
	p, _, ok, err := s.loadAuthorizedProject(c)
	if !ok {
		return err
	}
	if domain.NormalizeAuthoringMode(p.AuthoringMode) == domain.AuthoringModeHighCode {
		return writeProblemWithExtensions(c, fiber.StatusForbidden, "highcode_use_changeset",
			"High-Code dependency changes must be made to canonical manifests and lockfiles through an OCC source changeset, not settings overrides.",
			map[string]any{"remediation": "Use source_apply_changeset or the IDE to edit manifest and lockfile together."})
	}
	projectID := p.ID
	var body struct {
		Overrides map[string]string `json:"overrides"`
	}
	if err := json.Unmarshal(c.Body(), &body); err != nil {
		return writeProblem(c, fiber.StatusBadRequest, "Invalid JSON", err.Error())
	}
	if body.Overrides == nil {
		body.Overrides = map[string]string{}
	}
	var nextVer int64
	if atomic, ok := s.opt.Projects.(AtomicProjectStore); ok {
		_, ver, err := atomic.MutateProject(c.UserContext(), projectID, nil, func(current domain.Project) (domain.Project, error) {
			if domain.NormalizeAuthoringMode(current.AuthoringMode) == domain.AuthoringModeHighCode {
				return domain.Project{}, &projectdeps.Error{Code: "highcode_use_changeset", Detail: "High-Code projects do not accept settings dependency overrides.", Status: 403}
			}
			doc, err := studio.ParseDocument(current.Data)
			if err != nil {
				return domain.Project{}, err
			}
			if err := studio.UpdateProjectSettings(doc, studio.UpdateSettingsInput{DependencyOverrides: body.Overrides}); err != nil {
				return domain.Project{}, err
			}
			raw, err := json.Marshal(doc)
			if err != nil {
				return domain.Project{}, err
			}
			current.Data = string(raw)
			return current, nil
		})
		if err != nil {
			var pdErr *projectdeps.Error
			if errors.As(err, &pdErr) {
				return writeProblem(c, fiber.StatusForbidden, pdErr.Code, pdErr.Detail)
			}
			if errors.Is(err, domain.ErrNotFound) {
				return writeProblem(c, fiber.StatusNotFound, "Not Found", err.Error())
			}
			if errors.Is(err, studio.ErrInvalidDocument) || errors.Is(err, domain.ErrInvalidProject) {
				return writeProblem(c, fiber.StatusBadRequest, "Invalid Overrides", err.Error())
			}
			return projectError(c, err)
		}
		nextVer = ver
	} else {
		doc, err := studio.ParseDocument(p.Data)
		if err != nil {
			return writeProblem(c, fiber.StatusBadRequest, "Invalid Document", err.Error())
		}
		if err := studio.UpdateProjectSettings(doc, studio.UpdateSettingsInput{DependencyOverrides: body.Overrides}); err != nil {
			return writeProblem(c, fiber.StatusBadRequest, "Invalid Overrides", err.Error())
		}
		raw, err := json.Marshal(doc)
		if err != nil {
			return writeProblem(c, fiber.StatusInternalServerError, "Marshal Failed", err.Error())
		}
		p.Data = string(raw)
		if err := s.opt.Projects.SaveProject(c.UserContext(), p); err != nil {
			return writeProblem(c, fiber.StatusInternalServerError, "Save Failed", err.Error())
		}
	}
	if nextVer > 0 && s.events != nil {
		s.events.Publish(studio.ProjectEvent{Type: "project.updated", ProjectID: projectID, Version: nextVer, Source: "http"})
		s.events.Publish(studio.ProjectEvent{
			Type:        "resource.updated",
			ProjectID:   projectID,
			Resource:    syncstate.ResourceDependencies,
			Fingerprint: syncstate.Fingerprint(s.opt.ProjectsDir, projectID, syncstate.ResourceDependencies),
			Source:      "http",
		})
	}
	rep, err := s.auditProjectDependencies(c.UserContext(), projectID)
	if err != nil {
		if errors.Is(err, sandbox.ErrNotConfigured) {
			return writeProblem(c, fiber.StatusServiceUnavailable, "dependency_audit_unavailable", err.Error())
		}
		return writeProblem(c, fiber.StatusInternalServerError, "dependency_audit_failed", err.Error())
	}
	return c.JSON(rep)
}
