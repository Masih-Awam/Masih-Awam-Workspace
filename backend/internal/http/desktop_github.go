package httpapi

import (
	"encoding/json"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/launch"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/oidcclient"
)

type desktopGitHubHandoff struct {
	ID          string
	InstanceID  string
	TxID        string
	UserID      string
	SessionHash string
	Bearer      string
	ReturnTo    string
	AuthURL     string
	ExpiresAt   time.Time
	Status      string // pending, completed, failed, cancelled
	ErrorCode   string
}

type desktopGitHubManager struct {
	mu    sync.Mutex
	items map[string]*desktopGitHubHandoff
	now   func() time.Time
}

func newDesktopGitHubManager() *desktopGitHubManager {
	return &desktopGitHubManager{items: make(map[string]*desktopGitHubHandoff), now: func() time.Time { return time.Now().UTC() }}
}

func (m *desktopGitHubManager) cleanupLocked(now time.Time) {
	for id, item := range m.items {
		if !now.Before(item.ExpiresAt) {
			delete(m.items, id)
		}
	}
	for len(m.items) >= desktopMaxTx {
		var oldestID string
		var oldest time.Time
		for id, item := range m.items {
			if oldestID == "" || item.ExpiresAt.Before(oldest) {
				oldestID, oldest = id, item.ExpiresAt
			}
		}
		if oldestID == "" {
			break
		}
		delete(m.items, oldestID)
	}
}

func (m *desktopGitHubManager) create(item desktopGitHubHandoff) (desktopGitHubHandoff, error) {
	id, err := launch.RandomHex(32)
	if err != nil {
		return desktopGitHubHandoff{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.now()
	m.cleanupLocked(now)
	item.ID = id
	item.Status = "pending"
	item.ExpiresAt = now.Add(10 * time.Minute)
	copyItem := item
	m.items[id] = &copyItem
	return copyItem, nil
}

func (m *desktopGitHubManager) pendingForBrowser(id string) (desktopGitHubHandoff, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.now()
	m.cleanupLocked(now)
	item, ok := m.items[id]
	if !ok || item.Status != "pending" || !now.Before(item.ExpiresAt) {
		return desktopGitHubHandoff{}, false
	}
	return *item, true
}

func (m *desktopGitHubManager) complete(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	item, ok := m.items[id]
	if !ok || item.Status != "pending" || !m.now().Before(item.ExpiresAt) {
		return false
	}
	item.Status = "completed"
	item.Bearer = ""
	item.ExpiresAt = m.now().Add(desktopCompletionTTL)
	return true
}

func (m *desktopGitHubManager) fail(id, code string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	item, ok := m.items[id]
	if !ok || item.Status != "pending" {
		return
	}
	item.Status = "failed"
	item.ErrorCode = sanitizeAuthCode(code)
	item.Bearer = ""
	item.ExpiresAt = m.now().Add(desktopCompletionTTL)
}

func (m *desktopGitHubManager) cancel(id, instanceID, userID string) (found, allowed bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.now()
	item, ok := m.items[id]
	if !ok || !now.Before(item.ExpiresAt) {
		return false, false
	}
	if item.InstanceID != instanceID || item.UserID != userID {
		return true, false
	}
	item.Status = "cancelled"
	item.Bearer = ""
	item.ExpiresAt = now.Add(desktopCompletionTTL)
	return true, true
}

func (m *desktopGitHubManager) consume(id, instanceID, userID string) (status, code string, matched bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.now()
	m.cleanupLocked(now)
	item, ok := m.items[id]
	if !ok {
		return "expired", "", true
	}
	if item.InstanceID != instanceID || item.UserID != userID {
		return "", "", false
	}
	if !now.Before(item.ExpiresAt) {
		delete(m.items, id)
		return "expired", "", true
	}
	switch item.Status {
	case "pending":
		return "pending", "", true
	case "completed":
		delete(m.items, id)
		return "complete", "", true
	case "failed":
		code := item.ErrorCode
		delete(m.items, id)
		return "error", code, true
	case "cancelled":
		delete(m.items, id)
		return "cancelled", "", true
	default:
		delete(m.items, id)
		return "expired", "", true
	}
}

func (s *server) ensureDesktopInstance(c *fiber.Ctx) (string, error) {
	if id := s.desktopInstanceID(c); id != "" {
		return id, nil
	}
	id, err := launch.RandomHex(24)
	if err != nil {
		return "", err
	}
	if err := s.setDesktopInstanceCookie(c, id); err != nil {
		return "", err
	}
	return id, nil
}

func (s *server) githubDesktopStart(c *fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	user, ok, err := s.requireUser(c)
	if !ok {
		return err
	}
	if s.github == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "github_unconfigured", "GitHub App integration is not configured on this server.")
	}
	if s.origin == "" || !launch.IsLoopbackURL(s.origin) {
		return writeProblem(c, fiber.StatusBadRequest, "desktop_loopback_required", "Desktop GitHub authorization requires a loopback Workspace origin.")
	}
	sessHash := s.activeSessionHash(c)
	if sessHash == "" {
		return writeProblem(c, fiber.StatusUnauthorized, "unauthenticated", "Active session required for GitHub OAuth.")
	}
	instanceID, err := s.ensureDesktopInstance(c)
	if err != nil {
		return writeProblem(c, fiber.StatusInternalServerError, "desktop_auth_unavailable", "Could not start GitHub authorization.")
	}
	var body struct {
		ReturnTo string `json:"returnTo"`
	}
	if len(c.Body()) > 0 {
		if err := json.Unmarshal(c.Body(), &body); err != nil {
			return writeProblem(c, fiber.StatusBadRequest, "invalid_request", "Invalid GitHub authorization request.")
		}
	}
	bearer := s.currentOIDCBearer(c)
	tx, authURL, err := s.github.StartOAuthWithBearer(c.UserContext(), user.ID, bearer, oidcclient.SafeReturnTo(body.ReturnTo))
	if err != nil {
		return githubProblem(c, err)
	}
	tx.SessionHash = sessHash
	tx = s.github.OAuthTxStore().Store(tx)
	item, err := s.desktopGitHub.create(desktopGitHubHandoff{
		InstanceID:  instanceID,
		TxID:        tx.TxID,
		UserID:      user.ID,
		SessionHash: sessHash,
		Bearer:      bearer,
		ReturnTo:    tx.ReturnTo,
		AuthURL:     authURL,
	})
	if err != nil {
		return writeProblem(c, fiber.StatusInternalServerError, "desktop_auth_unavailable", "Could not start GitHub authorization.")
	}
	browserURL := s.origin + "/api/v1/github/desktop/authorize?handoff=" + url.QueryEscape(item.ID)
	return c.JSON(fiber.Map{"handoffId": item.ID, "browserUrl": browserURL})
}

func (s *server) githubDesktopAuthorize(c *fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	item, ok := s.desktopGitHub.pendingForBrowser(strings.TrimSpace(c.Query("handoff")))
	if !ok || item.AuthURL == "" {
		return s.message(c, fiber.StatusBadRequest, "GitHub authorization expired", "Return to the Masih Awam Workspace desktop window and try again.")
	}
	rawTx, err := json.Marshal(struct {
		TxID      string `json:"txId"`
		HandoffID string `json:"handoffId"`
	}{TxID: item.TxID, HandoffID: item.ID})
	if err != nil {
		return s.message(c, fiber.StatusInternalServerError, "GitHub authorization unavailable", "Return to the Masih Awam Workspace desktop window and try again.")
	}
	sealed, err := s.oidcRP.Seal(rawTx)
	if err != nil {
		return s.message(c, fiber.StatusInternalServerError, "GitHub authorization unavailable", "Return to the Masih Awam Workspace desktop window and try again.")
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
	return c.Redirect(item.AuthURL, fiber.StatusSeeOther)
}

func (s *server) githubDesktopStatus(c *fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	user, ok, err := s.requireUser(c)
	if !ok {
		return err
	}
	var body struct {
		HandoffID string `json:"handoffId"`
	}
	if err := json.Unmarshal(c.Body(), &body); err != nil || len(body.HandoffID) != 64 {
		return writeProblem(c, fiber.StatusBadRequest, "invalid_request", "A GitHub authorization handoff is required.")
	}
	instanceID := s.desktopInstanceID(c)
	if instanceID == "" {
		return writeProblem(c, fiber.StatusForbidden, "desktop_instance_invalid", "This request does not belong to the initiating desktop instance.")
	}
	status, code, matched := s.desktopGitHub.consume(body.HandoffID, instanceID, user.ID)
	if !matched {
		return writeProblem(c, fiber.StatusForbidden, "desktop_instance_mismatch", "This GitHub authorization belongs to another desktop instance.")
	}
	if status == "error" {
		return c.JSON(fiber.Map{"status": "error", "error": code})
	}
	return c.JSON(fiber.Map{"status": status})
}

func (s *server) githubDesktopCancel(c *fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	user, ok, err := s.requireUser(c)
	if !ok {
		return err
	}
	var body struct {
		HandoffID string `json:"handoffId"`
	}
	if err := json.Unmarshal(c.Body(), &body); err != nil || len(body.HandoffID) != 64 {
		return writeProblem(c, fiber.StatusBadRequest, "invalid_request", "A GitHub authorization handoff is required.")
	}
	instanceID := s.desktopInstanceID(c)
	if instanceID == "" {
		return writeProblem(c, fiber.StatusForbidden, "desktop_instance_invalid", "This request does not belong to the initiating desktop instance.")
	}
	found, allowed := s.desktopGitHub.cancel(body.HandoffID, instanceID, user.ID)
	if found && !allowed {
		return writeProblem(c, fiber.StatusForbidden, "desktop_instance_mismatch", "This GitHub authorization belongs to another desktop instance.")
	}
	return c.JSON(fiber.Map{"status": "cancelled"})
}

func (s *server) githubDesktopCallback(c *fiber.Ctx, payload gitHubTxPayload, state string) error {
	c.Set("Cache-Control", "no-store")
	item, ok := s.desktopGitHub.pendingForBrowser(payload.HandoffID)
	if !ok || item.TxID != payload.TxID {
		return s.message(c, fiber.StatusBadRequest, "GitHub authorization expired", "Return to the Masih Awam Workspace desktop window and try again.")
	}
	fail := func(code string) error {
		s.desktopGitHub.fail(item.ID, code)
		return s.message(c, fiber.StatusOK, "GitHub authorization not completed", "Return to the Masih Awam Workspace desktop window and try again.")
	}
	tx, valid := s.github.OAuthTxStore().Consume(payload.TxID, state, item.UserID, item.SessionHash)
	if !valid || tx.State != state || time.Now().UTC().After(tx.ExpiresAt) {
		return fail("invalid_state")
	}
	if errCode := strings.TrimSpace(c.Query("error")); errCode != "" {
		return fail(sanitizeAuthCode(errCode))
	}
	code := strings.TrimSpace(c.Query("code"))
	if code == "" {
		return fail("missing_code")
	}
	if _, err := s.github.CompleteOAuthWithBearer(c.UserContext(), item.UserID, item.Bearer, code, tx.Verifier); err != nil {
		return fail("oauth_failed")
	}
	s.desktopGitHub.complete(item.ID)
	return s.message(c, fiber.StatusOK, "GitHub connected", "You can close this browser tab and return to the Masih Awam Workspace desktop window.")
}
