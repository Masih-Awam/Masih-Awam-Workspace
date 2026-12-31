package httpapi

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/execbroker"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/workspace"
)

func (s *server) loadAuthorizedHighCodeProject(c *fiber.Ctx) (*domain.Project, *domain.User, bool, error) {
	p, user, ok, err := s.loadAuthorizedProject(c)
	if !ok {
		return nil, nil, false, err
	}
	if domain.NormalizeAuthoringMode(p.AuthoringMode) != domain.AuthoringModeHighCode {
		return nil, nil, false, writeProblem(c, fiber.StatusForbidden, "highcode_required", "Sandbox execution and LSP are only available for High-Code projects.")
	}
	return p, user, true, nil
}

func execBrokerError(c *fiber.Ctx, err error) error {
	switch {
	case errors.Is(err, execbroker.ErrPolicyDenied):
		return writeProblem(c, fiber.StatusForbidden, "policy_denied", err.Error())
	case errors.Is(err, execbroker.ErrExecutionModeOptIn):
		return writeProblem(c, fiber.StatusBadRequest, "execution_mode_opt_in_required", err.Error())
	case errors.Is(err, execbroker.ErrUnknownTask):
		return writeProblem(c, fiber.StatusBadRequest, "unknown_task", err.Error())
	case errors.Is(err, execbroker.ErrMissingLockfile):
		return writeProblem(c, fiber.StatusUnprocessableEntity, "missing_lockfile", err.Error())
	case errors.Is(err, execbroker.ErrSandboxBlocked):
		return writeProblem(c, fiber.StatusServiceUnavailable, "sandbox_blocked", err.Error())
	case errors.Is(err, execbroker.ErrToolchainUnavailable):
		return writeProblem(c, fiber.StatusServiceUnavailable, "toolchain_unavailable", err.Error())
	case errors.Is(err, execbroker.ErrToolchainUntrusted):
		return writeProblem(c, fiber.StatusServiceUnavailable, "toolchain_untrusted", err.Error())
	case errors.Is(err, execbroker.ErrCorruptGrantStore):
		return writeProblem(c, fiber.StatusInternalServerError, "corrupt_grant_store", err.Error())
	case errors.Is(err, execbroker.ErrLSPUnavailable):
		return writeProblem(c, fiber.StatusServiceUnavailable, "lsp_unavailable", err.Error())
	case errors.Is(err, execbroker.ErrConcurrencyLimit):
		return writeProblem(c, fiber.StatusTooManyRequests, "concurrency_limit", err.Error())
	case errors.Is(err, execbroker.ErrCacheInUse):
		return writeProblem(c, fiber.StatusConflict, "cache_in_use", err.Error())
	case errors.Is(err, execbroker.ErrStorageQuotaExceeded):
		return writeProblem(c, fiber.StatusRequestEntityTooLarge, "storage_quota_exceeded", err.Error())
	case errors.Is(err, execbroker.ErrDiagnosticsTimeout):
		return writeProblem(c, fiber.StatusGatewayTimeout, "lsp_timeout", err.Error())
	case errors.Is(err, execbroker.ErrGrantDenied):
		return writeProblem(c, fiber.StatusNotFound, "grant_not_found", err.Error())
	case errors.Is(err, execbroker.ErrJobNotFound):
		return writeProblem(c, fiber.StatusNotFound, "job_not_found", err.Error())
	case errors.Is(err, workspace.ErrAmbiguousComponent):
		return writeProblem(c, fiber.StatusUnprocessableEntity, "component_selection_required", err.Error())
	case errors.Is(err, workspace.ErrUnknownComponent):
		return writeProblem(c, fiber.StatusBadRequest, "unknown_component", err.Error())
	case errors.Is(err, workspace.ErrNoComponent):
		return writeProblem(c, fiber.StatusUnprocessableEntity, "no_eligible_component", err.Error())
	case errors.Is(err, workspace.ErrInvalidTarget):
		return writeProblem(c, fiber.StatusBadRequest, "invalid_component", err.Error())
	case errors.Is(err, sourcefiles.ErrInvalidPath), errors.Is(err, sourcefiles.ErrPathEscape):
		return writeProblem(c, fiber.StatusBadRequest, "invalid_path", err.Error())
	case errors.Is(err, sourcefiles.ErrNotFound):
		return writeProblem(c, fiber.StatusNotFound, "not_found", err.Error())
	default:
		return writeProblem(c, fiber.StatusInternalServerError, "execution_error", "An internal execution error occurred.")
	}
}

func (s *server) getIDECapabilities(c *fiber.Ctx) error {
	p, _, ok, err := s.loadAuthorizedProject(c)
	if !ok {
		return err
	}
	report := execbroker.DiscoverCapabilitiesStatus()
	return c.JSON(fiber.Map{
		"projectId":     p.ID,
		"authoringMode": domain.NormalizeAuthoringMode(p.AuthoringMode),
		"capabilities":  report,
	})
}

func (s *server) getIDEWorkspace(c *fiber.Ctx) error {
	p, _, ok, err := s.loadAuthorizedHighCodeProject(c)
	if !ok {
		return err
	}
	if s.sourceFiles == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "source_unavailable", "Canonical source is not configured.")
	}
	revision := int64(0)
	if raw := strings.TrimSpace(c.Query("revision")); raw != "" {
		parsed, pErr := strconv.ParseInt(raw, 10, 64)
		if pErr != nil || parsed < 0 {
			return writeProblem(c, fiber.StatusBadRequest, "invalid_revision", "Revision must be a positive integer.")
		}
		revision = parsed
	}
	snap, err := s.sourceFiles.DiscoverWorkspace(c.UserContext(), p.ID, sourcefiles.WorkspaceDiscoverRequest{
		Revision:  revision,
		Target:    c.Query("target"),
		Component: c.Query("component"),
	})
	if err != nil {
		switch {
		case errors.Is(err, sourcefiles.ErrNotFound):
			return writeProblem(c, fiber.StatusNotFound, "workspace_not_found", "The requested revision does not exist.")
		case errors.Is(err, sourcefiles.ErrRevisionConflict):
			return writeProblem(c, fiber.StatusConflict, "revision_conflict", err.Error())
		default:
			return writeProblem(c, fiber.StatusBadRequest, "workspace_discovery_failed", err.Error())
		}
	}
	return c.JSON(snap)
}

func (s *server) getIDEMakefile(c *fiber.Ctx) error {
	p, _, ok, err := s.loadAuthorizedHighCodeProject(c)
	if !ok {
		return err
	}
	revision := int64(0)
	if raw := strings.TrimSpace(c.Query("revision")); raw != "" {
		parsed, pErr := strconv.ParseInt(raw, 10, 64)
		if pErr != nil || parsed < 0 {
			return writeProblem(c, fiber.StatusBadRequest, "invalid_revision", "Revision must be a positive integer.")
		}
		revision = parsed
	}
	result, err := execbroker.DiscoverProjectMakefileForComponent(c.UserContext(), s.sourceFiles, p.ID, c.Query("component"), revision)
	if err != nil {
		return execBrokerError(c, err)
	}
	if result.Targets == nil {
		result.Targets = []execbroker.MakefileTarget{}
	}
	return c.JSON(result)
}

func (s *server) listIDEJobs(c *fiber.Ctx) error {
	p, _, ok, err := s.loadAuthorizedHighCodeProject(c)
	if !ok {
		return err
	}
	if s.execBroker == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "broker_unavailable", "Execution broker is not configured.")
	}
	limit, _ := strconv.Atoi(c.Query("limit"))
	jobs := s.execBroker.ListJobs(p.ID, limit)
	return c.JSON(fiber.Map{"projectId": p.ID, "jobs": jobs})
}

func (s *server) startIDEJob(c *fiber.Ctx) error {
	p, user, ok, err := s.loadAuthorizedHighCodeProject(c)
	if !ok {
		return err
	}
	if s.execBroker == nil || s.sourceFiles == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "broker_unavailable", "Execution broker or canonical source is not configured.")
	}
	var req execbroker.StartJobRequest
	if err := json.Unmarshal(c.Body(), &req); err != nil {
		return writeProblem(c, fiber.StatusBadRequest, "bad_request", "Invalid job request payload.")
	}
	actorID, credID, isAgent := s.resolveGovernanceCaller(c, user)
	if isAgent {
		tree, tErr := s.sourceFiles.Tree(c.UserContext(), p.ID)
		if tErr != nil {
			return sourceFilesError(c, tErr)
		}
		if admitted, aErr := s.admitAgentRESTMutation(c, user, p.ID, "", p.AuthoringMode, strconv.FormatInt(tree.Revision, 10)); !admitted {
			return aErr
		}
		req.CredentialID = credID
		req.IsOwnerSession = false
		req.ExpectedRevision = tree.Revision
	} else {
		actorID = user.ID
		req.CredentialID = "session:" + user.ID
		req.IsOwnerSession = true
	}
	rec, err := s.execBroker.StartJob(c.UserContext(), p.ID, actorID, req)
	if err != nil {
		return execBrokerError(c, err)
	}
	return c.Status(fiber.StatusAccepted).JSON(rec)
}

func (s *server) getIDEJob(c *fiber.Ctx) error {
	p, _, ok, err := s.loadAuthorizedHighCodeProject(c)
	if !ok {
		return err
	}
	if s.execBroker == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "broker_unavailable", "Execution broker is not configured.")
	}
	offset, _ := strconv.Atoi(c.Query("offset"))
	detail, err := s.execBroker.GetJob(p.ID, c.Params("jobId"), offset)
	if err != nil {
		return execBrokerError(c, err)
	}
	return c.JSON(detail)
}

func (s *server) streamIDEJob(c *fiber.Ctx) error {
	p, _, ok, err := s.loadAuthorizedHighCodeProject(c)
	if !ok {
		return err
	}
	if s.execBroker == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "broker_unavailable", "Execution broker is not configured.")
	}
	jobID := c.Params("jobId")
	offset, _ := strconv.Atoi(c.Query("offset"))
	projectID := p.ID
	creds := captureStreamCredentials(c)
	ch, unsub, err := s.execBroker.SubscribeJobOutput(projectID, jobID)
	if err != nil {
		return execBrokerError(c, err)
	}

	c.Set("Content-Type", "text/event-stream")
	c.Set("Cache-Control", "no-cache")
	c.Set("Connection", "keep-alive")
	c.Set("X-Accel-Buffering", "no")

	c.Context().SetBodyStreamWriter(func(w *bufio.Writer) {
		defer unsub()
		curOffset := offset
		sendChunk := func() bool {
			detail, dErr := s.execBroker.GetJob(p.ID, jobID, curOffset)
			if dErr != nil {
				return false
			}
			curOffset = detail.NextOffset
			payload, _ := json.Marshal(detail)
			_, _ = fmt.Fprintf(w, "event: job\ndata: %s\n\n", payload)
			_ = w.Flush()
			return !detail.Done
		}
		if !sendChunk() {
			return
		}
		keepalive := time.NewTicker(15 * time.Second)
		defer keepalive.Stop()
		revalidate := time.NewTicker(s.eventRevalidateInterval())
		defer revalidate.Stop()
		for {
			select {
			case <-ch:
				if !sendChunk() {
					return
				}
			case <-keepalive.C:
				if _, err := w.WriteString(": keepalive\n\n"); err != nil || w.Flush() != nil {
					return
				}
			case <-revalidate.C:
				ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
				currentUser, uErr := s.resolveStreamUser(ctx, creds)
				var current *domain.Project
				var pErr error
				if uErr == nil {
					current, pErr = s.opt.Projects.ProjectByID(ctx, projectID)
				}
				cancel()
				if uErr != nil || pErr != nil || !canAccessProject(currentUser, current) {
					return
				}
			}
		}
	})
	return nil
}

func (s *server) cancelIDEJob(c *fiber.Ctx) error {
	p, user, ok, err := s.loadAuthorizedHighCodeProject(c)
	if !ok {
		return err
	}
	if s.execBroker == nil || s.sourceFiles == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "broker_unavailable", "Execution broker or canonical source is not configured.")
	}
	actorID, credID, isAgent := s.resolveGovernanceCaller(c, user)
	isOwner := !isAgent
	if isAgent {
		tree, tErr := s.sourceFiles.Tree(c.UserContext(), p.ID)
		if tErr != nil {
			return sourceFilesError(c, tErr)
		}
		if admitted, aErr := s.admitAgentRESTMutation(c, user, p.ID, "", p.AuthoringMode, strconv.FormatInt(tree.Revision, 10)); !admitted {
			return aErr
		}
	} else {
		actorID = user.ID
		credID = "session:" + user.ID
	}
	rec, err := s.execBroker.CancelJob(p.ID, c.Params("jobId"), actorID, credID, isOwner)
	if err != nil {
		return execBrokerError(c, err)
	}
	return c.JSON(rec)
}

func (s *server) evictIDECache(c *fiber.Ctx) error {
	p, _, ok, err := s.loadAuthorizedHighCodeProject(c)
	if !ok {
		return err
	}
	if s.execBroker == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "broker_unavailable", "Execution broker is not configured.")
	}
	if err := s.execBroker.EvictProjectCache(p.ID); err != nil {
		return execBrokerError(c, err)
	}
	return c.JSON(fiber.Map{"projectId": p.ID, "evicted": true})
}

func (s *server) getIDELSPStatus(c *fiber.Ctx) error {
	p, _, ok, err := s.loadAuthorizedHighCodeProject(c)
	if !ok {
		return err
	}
	if s.lspManager == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "lsp_unavailable", "LSP manager is not configured.")
	}
	return c.JSON(fiber.Map{"projectId": p.ID, "servers": s.lspManager.Status(p.ID)})
}

type lspRequest struct {
	Language  string `json:"language"`
	Path      string `json:"path"`
	Content   string `json:"content"`
	Line      int    `json:"line,omitempty"`
	Col       int    `json:"col,omitempty"`
	Component string `json:"component,omitempty"`
}

func (s *server) postIDELSPDiagnostics(c *fiber.Ctx) error {
	p, user, ok, err := s.loadAuthorizedHighCodeProject(c)
	if !ok {
		return err
	}
	if s.lspManager == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "lsp_unavailable", "LSP manager is not configured.")
	}
	var req lspRequest
	if err := json.Unmarshal(c.Body(), &req); err != nil {
		return writeProblem(c, fiber.StatusBadRequest, "bad_request", "Invalid LSP diagnostics request.")
	}
	diags, err := s.lspManager.DiagnosticsForComponent(c.UserContext(), user.ID, "session:"+user.ID, p.ID, strings.TrimSpace(req.Language), req.Path, req.Content, strings.TrimSpace(req.Component), true)
	if err != nil {
		return execBrokerError(c, err)
	}
	return c.JSON(fiber.Map{"projectId": p.ID, "path": req.Path, "diagnostics": diags})
}

func (s *server) postIDELSPHover(c *fiber.Ctx) error {
	p, user, ok, err := s.loadAuthorizedHighCodeProject(c)
	if !ok {
		return err
	}
	if s.lspManager == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "lsp_unavailable", "LSP manager is not configured.")
	}
	var req lspRequest
	if err := json.Unmarshal(c.Body(), &req); err != nil {
		return writeProblem(c, fiber.StatusBadRequest, "bad_request", "Invalid LSP hover request.")
	}
	res, err := s.lspManager.HoverForComponent(c.UserContext(), user.ID, "session:"+user.ID, p.ID, strings.TrimSpace(req.Language), req.Path, req.Content, req.Line, req.Col, strings.TrimSpace(req.Component), true)
	if err != nil {
		return execBrokerError(c, err)
	}
	return c.JSON(res)
}

func (s *server) postIDELSPCompletion(c *fiber.Ctx) error {
	p, user, ok, err := s.loadAuthorizedHighCodeProject(c)
	if !ok {
		return err
	}
	if s.lspManager == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "lsp_unavailable", "LSP manager is not configured.")
	}
	var req lspRequest
	if err := json.Unmarshal(c.Body(), &req); err != nil {
		return writeProblem(c, fiber.StatusBadRequest, "bad_request", "Invalid LSP completion request.")
	}
	items, err := s.lspManager.CompletionForComponent(c.UserContext(), user.ID, "session:"+user.ID, p.ID, strings.TrimSpace(req.Language), req.Path, req.Content, req.Line, req.Col, strings.TrimSpace(req.Component), true)
	if err != nil {
		return execBrokerError(c, err)
	}
	return c.JSON(fiber.Map{"items": items})
}

func (s *server) postIDELSPDefinition(c *fiber.Ctx) error {
	p, user, ok, err := s.loadAuthorizedHighCodeProject(c)
	if !ok {
		return err
	}
	if s.lspManager == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "lsp_unavailable", "LSP manager is not configured.")
	}
	var req lspRequest
	if err := json.Unmarshal(c.Body(), &req); err != nil {
		return writeProblem(c, fiber.StatusBadRequest, "bad_request", "Invalid LSP definition request.")
	}
	locs, err := s.lspManager.DefinitionForComponent(c.UserContext(), user.ID, "session:"+user.ID, p.ID, strings.TrimSpace(req.Language), req.Path, req.Content, req.Line, req.Col, strings.TrimSpace(req.Component), true)
	if err != nil {
		return execBrokerError(c, err)
	}
	return c.JSON(fiber.Map{"locations": locs})
}

func (s *server) listIDEGrants(c *fiber.Ctx) error {
	p, user, ok, err := s.loadAuthorizedHighCodeProject(c)
	if !ok {
		return err
	}
	if s.grants == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "grants_unavailable", "Grant store is not configured.")
	}
	limit, _ := strconv.Atoi(c.Query("limit"))
	creds, err := s.svc.ListProjectMCPCredentials(c.UserContext(), user.ID, p.ID)
	if err != nil {
		return writeProblem(c, fiber.StatusInternalServerError, "credentials_lookup_failed", "Failed to list active agent credentials.")
	}
	return c.JSON(fiber.Map{
		"projectId":   p.ID,
		"grants":      s.grants.List(p.ID),
		"audit":       s.grants.ListAudit(p.ID, limit),
		"credentials": creds,
	})
}

func (s *server) issueIDEGrant(c *fiber.Ctx) error {
	p, user, ok, err := s.loadAuthorizedHighCodeProject(c)
	if !ok {
		return err
	}
	if s.grants == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "grants_unavailable", "Grant store is not configured.")
	}
	var req execbroker.IssueGrantRequest
	if err := json.Unmarshal(c.Body(), &req); err != nil {
		return writeProblem(c, fiber.StatusBadRequest, "bad_request", "Invalid execution grant payload.")
	}
	req.ProjectID = p.ID
	if strings.TrimSpace(req.ActorID) == "" {
		req.ActorID = user.ID
	}
	credID := strings.TrimSpace(req.CredentialID)
	if credID == "" {
		return writeProblem(c, fiber.StatusForbidden, "policy_denied", "Execution grant requires an explicit target credentialId.")
	}
	if strings.HasPrefix(credID, "mcp:") {
		creds, cErr := s.svc.ListProjectMCPCredentials(c.UserContext(), user.ID, p.ID)
		if cErr != nil {
			return writeProblem(c, fiber.StatusInternalServerError, "credentials_lookup_failed", "Failed to validate target agent credential.")
		}
		found := false
		for _, cr := range creds {
			if cr.CredentialID == credID {
				found = true
				break
			}
		}
		if !found {
			return writeProblem(c, fiber.StatusForbidden, "policy_denied", "Target agent credential is not active or not authorized for this project.")
		}
	} else if credID != "session:"+user.ID {
		return writeProblem(c, fiber.StatusForbidden, "policy_denied", "Execution grant credentialId must reference an active project MCP credential or owner session.")
	}
	req.CredentialID = credID
	if comp := strings.TrimSpace(req.Component); comp != "" {
		if s.sourceFiles == nil {
			return writeProblem(c, fiber.StatusServiceUnavailable, "source_unavailable", "Canonical source is not configured.")
		}
		snap, dErr := s.sourceFiles.DiscoverWorkspace(c.UserContext(), p.ID, sourcefiles.WorkspaceDiscoverRequest{Component: comp})
		if dErr != nil {
			return execBrokerError(c, dErr)
		}
		if snap.Selected == nil {
			return writeProblem(c, fiber.StatusBadRequest, "unknown_component", "The requested component is not part of the committed project revision.")
		}
		req.Component = snap.Selected.ID
	}
	grant, err := s.grants.Issue(c.UserContext(), user.ID, req)
	if err != nil {
		return execBrokerError(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(grant)
}

func (s *server) revokeIDEGrant(c *fiber.Ctx) error {
	p, user, ok, err := s.loadAuthorizedHighCodeProject(c)
	if !ok {
		return err
	}
	if s.grants == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "grants_unavailable", "Grant store is not configured.")
	}
	var body struct {
		Reason string `json:"reason,omitempty"`
	}
	if len(c.Body()) > 0 {
		_ = json.Unmarshal(c.Body(), &body)
	}
	grant, err := s.grants.Revoke(c.UserContext(), user.ID, p.ID, c.Params("grantId"), body.Reason)
	if err != nil {
		return execBrokerError(c, err)
	}
	return c.JSON(grant)
}
