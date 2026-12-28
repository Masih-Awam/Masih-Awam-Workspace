package httpapi

import (
	"crypto/subtle"
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"

	githubsvc "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/github"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/oidcclient"
)

const (
	githubTxCookieName = "mawam_gh_tx"
	githubTxTTLSeconds = 600
)

func (s *server) githubStatus(c *fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	user, ok, err := s.requireUser(c)
	if !ok {
		return err
	}
	if s.github == nil {
		return c.JSON(githubsvc.ConnectionStatusDTO{Configured: false, Connected: false, Status: "unconfigured"})
	}
	st, err := s.github.ConnectionStatus(c.UserContext(), user.ID)
	if err != nil {
		return githubProblem(c, err)
	}
	return c.JSON(st)
}

func (s *server) activeSessionHash(c *fiber.Ctx) string {
	if _, ok := s.readSSOSession(c); ok {
		if raw := c.Cookies(ssoSessionCookie); raw != "" {
			return githubsvc.HashSessionToken(raw)
		}
	}
	if raw := c.Cookies(sessionCookie); raw != "" {
		return githubsvc.HashSessionToken(raw)
	}
	return ""
}

func (s *server) currentOIDCBearer(c *fiber.Ctx) string {
	if sess, ok := s.readSSOSession(c); ok {
		return strings.TrimSpace(sess.IDToken)
	}
	return ""
}

func (s *server) githubOAuthStart(c *fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	user, ok, err := s.requireUser(c)
	if !ok {
		return err
	}
	if s.github == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "github_unconfigured", "GitHub App integration is not configured on this server.")
	}
	sessHash := s.activeSessionHash(c)
	if sessHash == "" {
		return writeProblem(c, fiber.StatusUnauthorized, "unauthenticated", "Active browser session required for GitHub OAuth.")
	}
	returnTo := oidcclient.SafeReturnTo(c.Query("return_to"))
	tx, authURL, err := s.github.StartOAuthWithBearer(c.UserContext(), user.ID, s.currentOIDCBearer(c), returnTo)
	if err != nil {
		return githubProblem(c, err)
	}
	tx.SessionHash = sessHash
	tx = s.github.OAuthTxStore().Store(tx)

	rawTx, err := json.Marshal(struct {
		TxID string `json:"txId"`
	}{TxID: tx.TxID})
	if err != nil {
		return err
	}
	sealed, err := s.oidcRP.Seal(rawTx)
	if err != nil {
		return err
	}
	c.Cookie(&fiber.Cookie{
		Name:     githubTxCookieName,
		Value:    sealed,
		Path:     "/api/v1/github",
		MaxAge:   githubTxTTLSeconds,
		HTTPOnly: true,
		Secure:   s.opt.SecureCookies || s.oidcRP.IsHTTPS(),
		SameSite: "Lax",
	})
	return c.Redirect(authURL, fiber.StatusSeeOther)
}

func (s *server) githubOAuthCallback(c *fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	s.clearCookie(c, githubTxCookieName, "/api/v1/github")
	payload, hasPayload := s.readGitHubTransaction(c)
	state := strings.TrimSpace(c.Query("state"))
	if hasPayload && payload.HandoffID != "" && s.github != nil {
		return s.githubDesktopCallback(c, payload, state)
	}
	user, err := s.currentUser(c)
	if err != nil {
		return c.Redirect("/projects?github_error=unauthenticated", fiber.StatusSeeOther)
	}
	if s.github == nil {
		return c.Redirect("/projects?github_error=unconfigured", fiber.StatusSeeOther)
	}
	txID := payload.TxID
	sessHash := s.activeSessionHash(c)
	tx, valid := s.github.OAuthTxStore().Consume(txID, state, user.ID, sessHash)
	if !hasPayload || !valid || subtle.ConstantTimeCompare([]byte(state), []byte(tx.State)) != 1 || time.Now().UTC().After(tx.ExpiresAt) {
		return c.Redirect("/projects?github_error=invalid_state", fiber.StatusSeeOther)
	}
	returnTo := oidcclient.SafeReturnTo(tx.ReturnTo)
	if errCode := strings.TrimSpace(c.Query("error")); errCode != "" {
		return c.Redirect(appendQueryParam(returnTo, "github_error", errCode), fiber.StatusSeeOther)
	}
	code := strings.TrimSpace(c.Query("code"))
	if code == "" {
		return c.Redirect(appendQueryParam(returnTo, "github_error", "missing_code"), fiber.StatusSeeOther)
	}
	if _, err := s.github.CompleteOAuthWithBearer(c.UserContext(), user.ID, s.currentOIDCBearer(c), code, tx.Verifier); err != nil {
		return c.Redirect(appendQueryParam(returnTo, "github_error", "oauth_failed"), fiber.StatusSeeOther)
	}
	return c.Redirect(appendQueryParam(returnTo, "github", "connected"), fiber.StatusSeeOther)
}

type gitHubTxPayload struct {
	TxID      string `json:"txId"`
	HandoffID string `json:"handoffId,omitempty"`
}

func (s *server) readGitHubTransaction(c *fiber.Ctx) (gitHubTxPayload, bool) {
	var payload gitHubTxPayload
	if s.oidcRP == nil {
		return payload, false
	}
	raw := c.Cookies(githubTxCookieName)
	if raw == "" {
		return payload, false
	}
	plain, err := s.oidcRP.Open(raw)
	if err != nil {
		return payload, false
	}
	if err := json.Unmarshal(plain, &payload); err != nil || payload.TxID == "" {
		return payload, false
	}
	return payload, true
}

func (s *server) readGitHubTransactionID(c *fiber.Ctx) (string, bool) {
	payload, ok := s.readGitHubTransaction(c)
	return payload.TxID, ok
}

func appendQueryParam(rawPath, key, val string) string {
	sep := "?"
	if strings.Contains(rawPath, "?") {
		sep = "&"
	}
	return rawPath + sep + url.QueryEscape(key) + "=" + url.QueryEscape(val)
}

func (s *server) githubDisconnect(c *fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	user, ok, err := s.requireUser(c)
	if !ok {
		return err
	}
	if s.github == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "github_unconfigured", "GitHub App integration is not configured.")
	}
	if err := s.github.DisconnectWithBearer(c.UserContext(), user.ID, s.currentOIDCBearer(c)); err != nil {
		return githubProblem(c, err)
	}
	return c.JSON(fiber.Map{"disconnected": true})
}

func (s *server) githubDeviceStart(c *fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	user, ok, err := s.requireUser(c)
	if !ok {
		return err
	}
	if s.github == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "github_unconfigured", "GitHub integration is unavailable.")
	}
	sessHash := s.activeSessionHash(c)
	if sessHash == "" {
		return writeProblem(c, fiber.StatusUnauthorized, "unauthenticated", "Active browser session required for GitHub Device Flow.")
	}
	res, err := s.github.StartDeviceFlowForSession(c.UserContext(), user.ID, sessHash)
	if err != nil {
		return githubProblem(c, err)
	}
	return c.JSON(res)
}

func (s *server) githubDevicePoll(c *fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	user, ok, err := s.requireUser(c)
	if !ok {
		return err
	}
	if s.github == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "github_unconfigured", "GitHub integration is unavailable.")
	}
	sessHash := s.activeSessionHash(c)
	if sessHash == "" {
		return writeProblem(c, fiber.StatusUnauthorized, "unauthenticated", "Active browser session required for GitHub Device Flow.")
	}
	var body struct {
		FlowID string `json:"flowId"`
	}
	if err := json.Unmarshal(c.Body(), &body); err != nil || strings.TrimSpace(body.FlowID) == "" {
		return writeProblem(c, fiber.StatusBadRequest, "bad_request", "flowId is required.")
	}
	res, err := s.github.PollDeviceFlowForSession(c.UserContext(), user.ID, sessHash, body.FlowID)
	if err != nil {
		return githubProblem(c, err)
	}
	return c.JSON(res)
}

func (s *server) githubInstallations(c *fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	user, ok, err := s.requireUser(c)
	if !ok {
		return err
	}
	if s.github == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "github_unconfigured", "GitHub App integration is not configured.")
	}
	page, _ := strconv.Atoi(c.Query("page"))
	perPage, _ := strconv.Atoi(c.Query("perPage"))
	items, total, err := s.github.ListInstallations(c.UserContext(), user.ID, page, perPage)
	if err != nil {
		return githubProblem(c, err)
	}
	return c.JSON(fiber.Map{"installations": items, "totalCount": total})
}

func (s *server) githubRepositories(c *fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	user, ok, err := s.requireUser(c)
	if !ok {
		return err
	}
	if s.github == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "github_unconfigured", "GitHub App integration is not configured.")
	}
	instID, _ := strconv.ParseInt(c.Query("installationId"), 10, 64)
	page, _ := strconv.Atoi(c.Query("page"))
	perPage, _ := strconv.Atoi(c.Query("perPage"))
	q := c.Query("q")
	repos, total, err := s.github.ListRepositories(c.UserContext(), user.ID, instID, q, page, perPage)
	if err != nil {
		return githubProblem(c, err)
	}
	return c.JSON(fiber.Map{"repositories": repos, "totalCount": total})
}

func (s *server) githubRepoBranches(c *fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	user, ok, err := s.requireUser(c)
	if !ok {
		return err
	}
	if s.github == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "github_unconfigured", "GitHub integration is unavailable.")
	}
	owner := strings.TrimSpace(c.Query("owner"))
	repo := strings.TrimSpace(c.Query("repo"))
	if owner == "" || repo == "" {
		return writeProblem(c, fiber.StatusBadRequest, "bad_request", "owner and repo are required.")
	}
	branches, err := s.github.ListRepositoryBranches(c.UserContext(), user.ID, owner, repo)
	if err != nil {
		return githubProblem(c, err)
	}
	return c.JSON(fiber.Map{"branches": branches})
}

func (s *server) githubRepoDetectMode(c *fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	user, ok, err := s.requireUser(c)
	if !ok {
		return err
	}
	if s.github == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "github_unconfigured", "GitHub integration is unavailable.")
	}
	owner := strings.TrimSpace(c.Query("owner"))
	repo := strings.TrimSpace(c.Query("repo"))
	branch := strings.TrimSpace(c.Query("branch"))
	if owner == "" || repo == "" {
		return writeProblem(c, fiber.StatusBadRequest, "bad_request", "owner and repo are required.")
	}
	mode, err := s.github.DetectRepositoryMode(c.UserContext(), user.ID, owner, repo, branch)
	if err != nil {
		return githubProblem(c, err)
	}
	return c.JSON(fiber.Map{"authoringMode": mode})
}

func (s *server) githubCreateRepository(c *fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	user, ok, err := s.requireUser(c)
	if !ok {
		return err
	}
	if s.github == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "github_unconfigured", "GitHub App integration is not configured.")
	}
	var body struct {
		ProjectID string `json:"projectId,omitempty"`
		githubsvc.CreateRepoRequest
	}
	if err := json.Unmarshal(c.Body(), &body); err != nil {
		return writeProblem(c, fiber.StatusBadRequest, "bad_request", "Invalid JSON body.")
	}
	res, err := s.github.CreateRepository(c.UserContext(), user.ID, strings.TrimSpace(body.ProjectID), body.CreateRepoRequest)
	if err != nil {
		return githubProblem(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(res)
}

func (s *server) githubImportRepository(c *fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	user, ok, err := s.requireUser(c)
	if !ok {
		return err
	}
	if s.github == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "github_unconfigured", "GitHub App integration is not configured.")
	}
	var req githubsvc.ImportRepoRequest
	if err := json.Unmarshal(c.Body(), &req); err != nil {
		return writeProblem(c, fiber.StatusBadRequest, "bad_request", "Invalid JSON body.")
	}
	res, err := s.github.ImportRepository(c.UserContext(), user.ID, req)
	if err != nil {
		return githubProblem(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(res)
}
