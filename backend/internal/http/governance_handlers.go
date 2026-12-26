package httpapi

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/governance"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
)

func (s *server) postGovernanceResearchFetch(c *fiber.Ctx) error {
	user, ok, err := s.requireUser(c)
	if !ok {
		return err
	}
	if s.governance == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "governance_unavailable", "Governance research service is not configured.")
	}
	var body struct {
		TaskID string `json:"taskId"`
		URL    string `json:"url"`
	}
	if err := json.Unmarshal(c.Body(), &body); err != nil {
		return writeProblem(c, fiber.StatusBadRequest, "bad_request", "Invalid JSON body.")
	}
	actorID, credID, _ := s.resolveGovernanceCaller(c, user)
	res, err := s.governance.Fetch(c.UserContext(), actorID, credID, body.TaskID, body.URL)
	if err != nil {
		if errors.Is(err, governance.ErrResearchSSRFBlocked) {
			return writeProblem(c, fiber.StatusUnprocessableEntity, "research_ssrf_blocked", err.Error())
		}
		return writeProblem(c, fiber.StatusBadRequest, "research_fetch_failed", err.Error())
	}
	return c.JSON(res)
}

func (s *server) postGovernanceResearchEvidence(c *fiber.Ctx) error {
	user, ok, err := s.requireUser(c)
	if !ok {
		return err
	}
	if s.governance == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "governance_unavailable", "Governance research service is not configured.")
	}
	var body struct {
		TaskID           string   `json:"taskId"`
		ProjectID        string   `json:"projectId,omitempty"`
		CreationIntent   string   `json:"creationIntent,omitempty"`
		AuthoringMode    string   `json:"authoringMode"`
		ScopeFingerprint string   `json:"scopeFingerprint,omitempty"`
		BaseRevision     string   `json:"baseRevision,omitempty"`
		RetrievalIDs     []string `json:"retrievalIds"`
		VersionSection   string   `json:"versionSection"`
		Relevance        string   `json:"relevance"`
		DecisionSummary  string   `json:"decisionSummary"`
	}
	if err := json.Unmarshal(c.Body(), &body); err != nil {
		return writeProblem(c, fiber.StatusBadRequest, "bad_request", "Invalid JSON body.")
	}
	if pid := strings.TrimSpace(body.ProjectID); pid != "" && s.opt.Projects != nil {
		if !domain.ValidProjectID(pid) {
			return writeProblem(c, fiber.StatusBadRequest, "bad_request", "Invalid project identifier.")
		}
		p, pErr := s.opt.Projects.ProjectByID(c.UserContext(), pid)
		if pErr != nil {
			return projectError(c, pErr)
		}
		if !canAccessProject(user, p) {
			return writeProblem(c, fiber.StatusForbidden, "project_access_denied", "You do not have permission to access this project.")
		}
	}
	scopeFP := strings.TrimSpace(body.ScopeFingerprint)
	if scopeFP == "" {
		target := strings.TrimSpace(body.ProjectID)
		if target == "" {
			target = strings.TrimSpace(body.CreationIntent)
		}
		scopeFP = domain.NormalizeAuthoringMode(body.AuthoringMode) + ":" + target
	}
	actorID, credID, _ := s.resolveGovernanceCaller(c, user)
	ev, err := s.governance.RegisterEvidence(c.UserContext(), governance.RegisterEvidenceInput{
		TaskID:           body.TaskID,
		ActorID:          actorID,
		CredentialID:     credID,
		ProjectID:        body.ProjectID,
		CreationIntent:   body.CreationIntent,
		AuthoringMode:    body.AuthoringMode,
		ScopeFingerprint: scopeFP,
		BaseRevision:     body.BaseRevision,
		RetrievalIDs:     body.RetrievalIDs,
		VersionSection:   body.VersionSection,
		Relevance:        body.Relevance,
		DecisionSummary:  body.DecisionSummary,
	})
	if err != nil {
		return writeProblem(c, fiber.StatusUnprocessableEntity, "research_invalid", err.Error())
	}
	return c.Status(fiber.StatusCreated).JSON(ev)
}

// resolveGovernanceCaller classifies the caller from server-verified auth state.
// Trust boundary: browser cookie sessions without agent headers/bearer tokens are treated
// as human Studio draft-repair callers and bypass research admission; automated agents
// MUST authenticate with MCP Bearer tokens (`mawam_mcp_...`) or explicit agent headers.
func (s *server) resolveGovernanceCaller(c *fiber.Ctx, user *domain.User) (actorID, credID string, isAgent bool) {
	if auth := c.Get("Authorization"); auth != "" {
		const prefix = "Bearer "
		if len(auth) > len(prefix) && strings.EqualFold(auth[:len(prefix)], prefix) && s.svc != nil {
			if tok, err := s.svc.AuthenticateMCPToken(c.UserContext(), strings.TrimSpace(auth[len(prefix):])); err == nil {
				return tok.UserID, "mcp:" + tok.ID, true
			}
		}
		return user.ID, sessionCredentialID(c, user.ID), true
	}
	hasAgentHeaders := strings.EqualFold(strings.TrimSpace(c.Get("X-Mawam-Agent")), "true") ||
		strings.TrimSpace(c.Get("X-Mawam-Task-Id")) != "" ||
		strings.TrimSpace(c.Get("X-Mawam-Evidence-Id")) != ""
	return user.ID, sessionCredentialID(c, user.ID), hasAgentHeaders
}

func (s *server) admitAgentRESTMutation(c *fiber.Ctx, user *domain.User, projectID, creationIntent, mode, currentRev string) (bool, error) {
	actorID, credID, isAgent := s.resolveGovernanceCaller(c, user)
	if !isAgent {
		return true, nil
	}
	if s.governance == nil {
		return false, writeProblem(c, fiber.StatusServiceUnavailable, "governance_unavailable", "Governance research admission is not configured.")
	}
	normMode := domain.NormalizeAuthoringMode(mode)
	scopeFP := strings.TrimSpace(c.Get("X-Mawam-Scope-Fingerprint"))
	if scopeFP == "" {
		target := strings.TrimSpace(projectID)
		if target == "" {
			target = strings.TrimSpace(creationIntent)
		}
		scopeFP = normMode + ":" + target
	}
	_, err := s.governance.AdmitMutation(c.UserContext(), governance.AdmissionRequest{
		TaskID:              strings.TrimSpace(c.Get("X-Mawam-Task-Id")),
		EvidenceID:          strings.TrimSpace(c.Get("X-Mawam-Evidence-Id")),
		RequireExplicitTask: true,
		ActorID:             actorID,
		CredentialID:        credID,
		ProjectID:           projectID,
		CreationIntent:      creationIntent,
		AuthoringMode:       normMode,
		ScopeFingerprint:    scopeFP,
		CurrentRevision:     currentRev,
	})
	if err != nil {
		code := "research_required"
		switch {
		case errors.Is(err, governance.ErrResearchExpired):
			code = "research_expired"
		case errors.Is(err, governance.ErrResearchRevisionMismatch):
			code = "research_revision_mismatch"
		case errors.Is(err, governance.ErrResearchScopeMismatch):
			code = "research_scope_mismatch"
		}
		return false, writeProblem(c, fiber.StatusPreconditionRequired, code, err.Error())
	}
	return true, nil
}

func (s *server) rebindAgentRESTRevision(c *fiber.Ctx, user *domain.User, projectID, oldRev, newRev string) {
	if s.governance == nil {
		return
	}
	actorID, credID, isAgent := s.resolveGovernanceCaller(c, user)
	if !isAgent {
		return
	}
	s.governance.RebindRevision(actorID, credID, strings.TrimSpace(c.Get("X-Mawam-Task-Id")), projectID, oldRev, newRev)
}

func sessionCredentialID(c *fiber.Ctx, userID string) string {
	cookie := strings.TrimSpace(c.Cookies(sessionCookie))
	if cookie == "" {
		return "session:" + userID
	}
	sum := sha256.Sum256([]byte(cookie))
	return "session:" + userID + ":" + hex.EncodeToString(sum[:6])
}

func (s *server) currentProjectOrSourceRevision(c *fiber.Ctx, p *domain.Project) string {
	if p == nil {
		return ""
	}
	if domain.NormalizeAuthoringMode(p.AuthoringMode) == domain.AuthoringModeHighCode && s.sourceFiles != nil {
		if tree, err := s.sourceFiles.Tree(c.UserContext(), p.ID); err == nil {
			return strconv.FormatInt(tree.Revision, 10)
		}
	}
	if doc, err := studio.ParseDocument(p.Data); err == nil {
		return strconv.FormatInt(studio.VersionOf(doc), 10)
	}
	return "1"
}
