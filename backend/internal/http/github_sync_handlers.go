package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/execbroker"
	githubsvc "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/github"
)

func (s *server) projectGitHubStatus(c *fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	p, user, ok, err := s.loadAuthorizedProject(c)
	if !ok {
		return err
	}
	if s.github == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "github_unconfigured", "GitHub App integration is not configured.")
	}
	st, err := s.github.ProjectStatus(c.UserContext(), user.ID, p.ID)
	if err != nil {
		return githubProblem(c, err)
	}
	return c.JSON(st)
}

func (s *server) projectGitHubLink(c *fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	p, user, ok, err := s.loadAuthorizedProject(c)
	if !ok {
		return err
	}
	if s.github == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "github_unconfigured", "GitHub App integration is not configured.")
	}
	if admitted, aErr := s.admitAgentRESTMutation(c, user, p.ID, "", p.AuthoringMode, s.currentProjectOrSourceRevision(c, p)); !admitted {
		return aErr
	}
	var req githubsvc.LinkProjectRequest
	if err := json.Unmarshal(c.Body(), &req); err != nil {
		return writeProblem(c, fiber.StatusBadRequest, "bad_request", "Invalid JSON body.")
	}
	binding, err := s.github.LinkProject(c.UserContext(), user.ID, p.ID, req)
	if err != nil {
		return githubProblem(c, err)
	}
	return c.JSON(binding)
}

func (s *server) projectGitHubUnlink(c *fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	p, user, ok, err := s.loadAuthorizedProject(c)
	if !ok {
		return err
	}
	if s.github == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "github_unconfigured", "GitHub App integration is not configured.")
	}
	if err := s.github.UnlinkProject(c.UserContext(), user.ID, p.ID); err != nil {
		return githubProblem(c, err)
	}
	return c.JSON(fiber.Map{"unlinked": true})
}

func (s *server) projectGitHubBranches(c *fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	p, user, ok, err := s.loadAuthorizedProject(c)
	if !ok {
		return err
	}
	if s.github == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "github_unconfigured", "GitHub App integration is not configured.")
	}
	branches, err := s.github.ListBranches(c.UserContext(), user.ID, p.ID)
	if err != nil {
		return githubProblem(c, err)
	}
	return c.JSON(fiber.Map{"branches": branches})
}

func (s *server) projectGitHubCreateBranch(c *fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	p, user, ok, err := s.loadAuthorizedProject(c)
	if !ok {
		return err
	}
	if s.github == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "github_unconfigured", "GitHub App integration is not configured.")
	}
	if admitted, aErr := s.admitAgentRESTMutation(c, user, p.ID, "", p.AuthoringMode, s.currentProjectOrSourceRevision(c, p)); !admitted {
		return aErr
	}
	var body struct {
		Branch         string `json:"branch"`
		FromBranch     string `json:"fromBranch,omitempty"`
		ExpectedRepoID int64  `json:"expectedRepoId,omitempty"`
	}
	if err := json.Unmarshal(c.Body(), &body); err != nil {
		return writeProblem(c, fiber.StatusBadRequest, "bad_request", "Invalid JSON body.")
	}
	br, err := s.github.CreateBranchPinned(c.UserContext(), user.ID, p.ID, body.Branch, body.FromBranch, body.ExpectedRepoID, user.ID, "", nil)
	if err != nil {
		return githubProblem(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(br)
}

func (s *server) projectGitHubSwitchBranch(c *fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	p, user, ok, err := s.loadAuthorizedProject(c)
	if !ok {
		return err
	}
	if s.github == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "github_unconfigured", "GitHub App integration is not configured.")
	}
	if admitted, aErr := s.admitAgentRESTMutation(c, user, p.ID, "", p.AuthoringMode, s.currentProjectOrSourceRevision(c, p)); !admitted {
		return aErr
	}
	var body struct {
		Branch         string `json:"branch"`
		DirtyLocal     bool   `json:"dirtyLocal,omitempty"`
		AllowUnsynced  bool   `json:"allowUnsynced,omitempty"`
		ExpectedRepoID int64  `json:"expectedRepoId,omitempty"`
	}
	if err := json.Unmarshal(c.Body(), &body); err != nil {
		return writeProblem(c, fiber.StatusBadRequest, "bad_request", "Invalid JSON body.")
	}
	binding, err := s.github.SwitchBranchPinned(c.UserContext(), user.ID, p.ID, body.Branch, body.ExpectedRepoID, body.DirtyLocal, body.AllowUnsynced)
	if err != nil {
		return githubProblem(c, err)
	}
	return c.JSON(binding)
}

func (s *server) projectGitHubCommitPush(c *fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	p, user, ok, err := s.loadAuthorizedProject(c)
	if !ok {
		return err
	}
	if s.github == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "github_unconfigured", "GitHub App integration is not configured.")
	}
	if admitted, aErr := s.admitAgentRESTMutation(c, user, p.ID, "", p.AuthoringMode, s.currentProjectOrSourceRevision(c, p)); !admitted {
		return aErr
	}
	var req githubsvc.CommitPushRequest
	if err := json.Unmarshal(c.Body(), &req); err != nil {
		return writeProblem(c, fiber.StatusBadRequest, "bad_request", "Invalid JSON body.")
	}
	req.ActorID = user.ID
	res, err := s.github.CommitAndPush(c.UserContext(), user.ID, p.ID, req)
	if err != nil {
		return githubProblem(c, err)
	}
	if res.LocalRev > 0 && res.LocalRev != req.ExpectedLocalRev {
		s.rebindAgentRESTRevision(c, user, p.ID, strconv.FormatInt(req.ExpectedLocalRev, 10), strconv.FormatInt(res.LocalRev, 10))
	}
	return c.JSON(res)
}

func (s *server) projectGitHubPull(c *fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	p, user, ok, err := s.loadAuthorizedProject(c)
	if !ok {
		return err
	}
	if s.github == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "github_unconfigured", "GitHub App integration is not configured.")
	}
	if admitted, aErr := s.admitAgentRESTMutation(c, user, p.ID, "", p.AuthoringMode, s.currentProjectOrSourceRevision(c, p)); !admitted {
		return aErr
	}
	var req githubsvc.PullRequestParams
	if err := json.Unmarshal(c.Body(), &req); err != nil {
		return writeProblem(c, fiber.StatusBadRequest, "bad_request", "Invalid JSON body.")
	}
	req.ActorID = user.ID
	res, err := s.github.Pull(c.UserContext(), user.ID, p.ID, req)
	if err != nil {
		return githubProblem(c, err)
	}
	if res.LocalRev > 0 && res.LocalRev != req.ExpectedLocalRev {
		s.rebindAgentRESTRevision(c, user, p.ID, strconv.FormatInt(req.ExpectedLocalRev, 10), strconv.FormatInt(res.LocalRev, 10))
	}
	return c.JSON(res)
}

func (s *server) projectGitHubCreatePR(c *fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	p, user, ok, err := s.loadAuthorizedProject(c)
	if !ok {
		return err
	}
	if s.github == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "github_unconfigured", "GitHub App integration is not configured.")
	}
	if admitted, aErr := s.admitAgentRESTMutation(c, user, p.ID, "", p.AuthoringMode, s.currentProjectOrSourceRevision(c, p)); !admitted {
		return aErr
	}
	var req githubsvc.CreatePRRequest
	if err := json.Unmarshal(c.Body(), &req); err != nil {
		return writeProblem(c, fiber.StatusBadRequest, "bad_request", "Invalid JSON body.")
	}
	pr, err := s.github.CreatePullRequest(c.UserContext(), user.ID, p.ID, req, user.ID, "", nil)
	if err != nil {
		return githubProblem(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(pr)
}

func (s *server) listGitHubGrants(c *fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	p, user, ok, err := s.loadAuthorizedProject(c)
	if !ok {
		return err
	}
	creds, _ := s.svc.ListProjectMCPCredentials(c.UserContext(), user.ID, p.ID)
	if s.githubGrants == nil {
		return c.JSON(fiber.Map{"grants": []execbroker.GitHubGrant{}, "credentials": creds})
	}
	return c.JSON(fiber.Map{"grants": s.githubGrants.ListByProject(p.ID), "credentials": creds})
}

func (s *server) issueGitHubGrant(c *fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	p, user, ok, err := s.loadAuthorizedProject(c)
	if !ok {
		return err
	}
	if s.githubGrants == nil || s.github == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "grants_unavailable", "GitHub grant store is not configured.")
	}
	var req execbroker.IssueGitHubGrantRequest
	if err := json.Unmarshal(c.Body(), &req); err != nil {
		return writeProblem(c, fiber.StatusBadRequest, "bad_request", "Invalid JSON body.")
	}
	// Validate recipient MCP credential against active credentials authorized for this user & project.
	creds, credErr := s.svc.ListProjectMCPCredentials(c.UserContext(), user.ID, p.ID)
	if credErr != nil {
		return writeProblem(c, fiber.StatusInternalServerError, "credential_lookup_failed", "Failed to verify MCP credentials.")
	}
	validCred := false
	for _, cr := range creds {
		if cr.CredentialID == req.CredentialID {
			validCred = true
			break
		}
	}
	if !validCred {
		return writeProblem(c, fiber.StatusBadRequest, "invalid_mcp_credential", "A valid active MCP credential for this project is required.")
	}

	st, stErr := s.github.ProjectStatus(c.UserContext(), user.ID, p.ID)
	if stErr != nil {
		return githubProblem(c, stErr)
	}
	if !st.Connection.Connected || st.Connection.User == nil {
		return writeProblem(c, fiber.StatusPreconditionRequired, "github_not_connected", "Connect your GitHub account before issuing a GitHub grant.")
	}
	req.ProjectID = p.ID
	req.ActorID = user.ID
	req.ConnectionUserID = user.ID
	req.GitHubUserID = st.Connection.User.ID
	if st.Binding != nil {
		req.InstallationID = st.Binding.InstallationID
		req.RepoID = st.Binding.RepoID
		if strings.TrimSpace(req.Branch) == "" {
			req.Branch = st.Binding.Branch
		}
		if req.Operation == "create_branch" && strings.TrimSpace(req.BaseBranch) == "" {
			req.BaseBranch = st.Binding.Branch
		}
		if req.Operation == "create_pr" && strings.TrimSpace(req.BaseBranch) == "" {
			req.BaseBranch = st.Binding.DefaultBranch
		}
		if req.Operation == "ensure_dev_branch" {
			if st.Connection.User != nil {
				req.Branch = "dev/" + st.Connection.User.Login
			}
			if strings.TrimSpace(req.BaseBranch) == "" {
				req.BaseBranch = st.Binding.DefaultBranch
			}
		}
		if req.Operation == "commit_push" || req.Operation == "pull" ||
			req.Operation == "switch_branch" || req.Operation == "stage" || req.Operation == "unstage" ||
			req.Operation == "commit_local" || req.Operation == "push_pending" || req.Operation == "revert_commit" {
			if req.ExpectedLocalRev <= 0 {
				req.ExpectedLocalRev = st.LocalRevision
			}
		}
		if req.Operation == "commit_push" || req.Operation == "pull" || req.Operation == "push_pending" || req.Operation == "revert_commit" {
			if st.RemoteHeadSHA != "" && req.ExpectedRemoteHead == "" {
				req.ExpectedRemoteHead = st.RemoteHeadSHA
			} else if st.RemoteHeadSHA == "" && req.ExpectedRemoteHead == "" && (req.Operation == "commit_push" || req.Operation == "push_pending") {
				req.ExpectEmptyRemote = true
			}
		}
	}

	g, err := s.githubGrants.Issue(req, user.ID)
	if err != nil {
		return writeProblem(c, fiber.StatusBadRequest, "github_grant_invalid", err.Error())
	}
	return c.Status(fiber.StatusCreated).JSON(g)
}

func (s *server) revokeGitHubGrant(c *fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	p, user, ok, err := s.loadAuthorizedProject(c)
	if !ok {
		return err
	}
	if s.githubGrants == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "grants_unavailable", "GitHub grant store is not configured.")
	}
	if err := s.githubGrants.Revoke(p.ID, c.Params("grantId"), user.ID, "owner_revoked"); err != nil {
		return writeProblem(c, fiber.StatusNotFound, "not_found", err.Error())
	}
	return c.JSON(fiber.Map{"revoked": true})
}

func (s *server) projectGitHubFileDiff(c *fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	p, user, ok, err := s.loadAuthorizedProject(c)
	if !ok {
		return err
	}
	if s.github == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "github_unconfigured", "GitHub App integration is not configured.")
	}
	targetPath := strings.TrimSpace(c.Query("path"))
	if targetPath == "" {
		return writeProblem(c, fiber.StatusBadRequest, "missing_path", "path query parameter is required.")
	}
	expectedRemoteHead := strings.TrimSpace(c.Query("expectedRemoteHead"))
	expectedLocalRev, _ := strconv.ParseInt(strings.TrimSpace(c.Query("expectedLocalRevision")), 10, 64)
	scope := strings.TrimSpace(c.Query("scope"))
	diff, err := s.github.ProjectFileDiffScoped(c.UserContext(), user.ID, p.ID, targetPath, expectedRemoteHead, expectedLocalRev, scope)
	if err != nil {
		return githubProblem(c, err)
	}
	return c.JSON(diff)
}

func (s *server) projectGitHubReconcileRecovery(c *fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	p, user, ok, err := s.loadAuthorizedProject(c)
	if !ok {
		return err
	}
	if _, _, isAgent := s.resolveGovernanceCaller(c, user); isAgent {
		return writeProblem(c, fiber.StatusForbidden, "human_owner_required", "GitHub sync recovery reconciliation requires a direct human owner session; automated agent credentials or contexts are not permitted.")
	}
	if s.github == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "github_unconfigured", "GitHub App integration is not configured.")
	}
	var req githubsvc.ReconcileSyncRequest
	if err := json.Unmarshal(c.Body(), &req); err != nil {
		return writeProblem(c, fiber.StatusBadRequest, "bad_request", "Invalid JSON body.")
	}
	if !req.Confirm {
		return writeProblem(c, fiber.StatusBadRequest, "github_recovery_confirm_required", "confirm=true is required to reconcile sync recovery state.")
	}
	res, err := s.github.ReconcileSyncJournal(c.UserContext(), user.ID, p.ID, req)
	if err != nil {
		return githubProblem(c, err)
	}
	return c.JSON(res)
}

func githubProblem(c *fiber.Ctx, err error) error {
	var pe *githubsvc.ProviderError
	if errors.As(err, &pe) {
		if pe.RetryAfter > 0 {
			c.Set("Retry-After", strconv.Itoa(pe.RetryAfter))
		}
		status := pe.StatusCode
		if status < 400 {
			status = http.StatusBadRequest
		}
		return writeProblem(c, status, pe.Code, pe.Message)
	}
	switch {
	case errors.Is(err, githubsvc.ErrUnconfigured):
		return writeProblem(c, fiber.StatusServiceUnavailable, "github_unconfigured", err.Error())
	case errors.Is(err, githubsvc.ErrNotConnected):
		return writeProblem(c, fiber.StatusPreconditionRequired, "github_not_connected", err.Error())
	case errors.Is(err, githubsvc.ErrUnauthorized):
		return writeProblem(c, fiber.StatusUnauthorized, "github_unauthorized", err.Error())
	case errors.Is(err, githubsvc.ErrForbidden), errors.Is(err, githubsvc.ErrAccountMismatch), errors.Is(err, githubsvc.ErrRepoIdentityChanged):
		return writeProblem(c, fiber.StatusForbidden, "github_forbidden", err.Error())
	case errors.Is(err, githubsvc.ErrNotFound):
		return writeProblem(c, fiber.StatusNotFound, "github_not_found", err.Error())
	case errors.Is(err, githubsvc.ErrConflict), errors.Is(err, githubsvc.ErrDirtyLocal), errors.Is(err, githubsvc.ErrDiverged), errors.Is(err, githubsvc.ErrBootstrapPartial):
		return writeProblem(c, fiber.StatusConflict, "github_conflict", err.Error())
	case errors.Is(err, githubsvc.ErrPolicyBlocked):
		return writeProblem(c, fiber.StatusPreconditionRequired, "github_policy_blocked", err.Error())
	case errors.Is(err, githubsvc.ErrUnsupportedEntry), errors.Is(err, githubsvc.ErrInvalidBundle):
		return writeProblem(c, fiber.StatusUnprocessableEntity, "github_unprocessable", err.Error())
	case errors.Is(err, githubsvc.ErrRateLimited):
		c.Set("Retry-After", "60")
		return writeProblem(c, fiber.StatusTooManyRequests, "github_rate_limited", err.Error())
	default:
		return writeProblem(c, fiber.StatusBadRequest, "github_error", err.Error())
	}
}
