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

const (
	desktopInstanceCookie = "mawam_desktop_instance"
	desktopTxTTL          = 5 * time.Minute
	desktopCompletionTTL  = 2 * time.Minute
	desktopMaxTx          = 128
)

type desktopAuthTxn struct {
	ID                 string
	InstanceID         string
	InstanceGeneration string
	ReturnTo           string
	ExpiresAt          time.Time
	Status             string // pending, completed, failed, cancelled
	Session            *oidcclient.AuthSession
	ErrorCode          string
}

type desktopAuthManager struct {
	mu  sync.Mutex
	txs map[string]*desktopAuthTxn
	now func() time.Time
}

func newDesktopAuthManager() *desktopAuthManager {
	return &desktopAuthManager{txs: make(map[string]*desktopAuthTxn), now: func() time.Time { return time.Now().UTC() }}
}

func (m *desktopAuthManager) cleanupLocked(now time.Time) {
	for id, tx := range m.txs {
		if !now.Before(tx.ExpiresAt) {
			delete(m.txs, id)
		}
	}
	for len(m.txs) >= desktopMaxTx {
		var oldestID string
		var oldest time.Time
		for id, tx := range m.txs {
			if oldestID == "" || tx.ExpiresAt.Before(oldest) {
				oldestID, oldest = id, tx.ExpiresAt
			}
		}
		if oldestID == "" {
			break
		}
		delete(m.txs, oldestID)
	}
}

func (m *desktopAuthManager) create(instanceID, generation, returnTo string) (string, error) {
	id, err := launch.RandomHex(32)
	if err != nil {
		return "", err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.now()
	m.cleanupLocked(now)
	m.txs[id] = &desktopAuthTxn{
		ID:                 id,
		InstanceID:         instanceID,
		InstanceGeneration: generation,
		ReturnTo:           oidcclient.SafeReturnTo(returnTo),
		ExpiresAt:          now.Add(desktopTxTTL),
		Status:             "pending",
	}
	return id, nil
}

func (m *desktopAuthManager) pendingForBrowser(id string) (desktopAuthTxn, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.now()
	m.cleanupLocked(now)
	tx, ok := m.txs[id]
	if !ok || tx.Status != "pending" || !now.Before(tx.ExpiresAt) {
		return desktopAuthTxn{}, false
	}
	return *tx, true
}

func (m *desktopAuthManager) complete(id string, sess *oidcclient.AuthSession) bool {
	if sess == nil {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.now()
	tx, ok := m.txs[id]
	if !ok || tx.Status != "pending" || !now.Before(tx.ExpiresAt) {
		return false
	}
	copySess := *sess
	tx.Session = &copySess
	tx.Status = "completed"
	tx.ExpiresAt = now.Add(desktopCompletionTTL)
	return true
}

func (m *desktopAuthManager) fail(id, code string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	tx, ok := m.txs[id]
	if !ok || tx.Status != "pending" {
		return
	}
	tx.Status = "failed"
	tx.ErrorCode = sanitizeAuthCode(code)
	tx.Session = nil
	tx.ExpiresAt = m.now().Add(desktopCompletionTTL)
}

func (m *desktopAuthManager) cancel(id, instanceID, generation string) (found bool, allowed bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.now()
	tx, ok := m.txs[id]
	if !ok || !now.Before(tx.ExpiresAt) {
		return false, false
	}
	if tx.InstanceID != instanceID || tx.InstanceGeneration != generation {
		return true, false
	}
	tx.Status = "cancelled"
	tx.Session = nil
	tx.ErrorCode = ""
	tx.ExpiresAt = now.Add(desktopCompletionTTL)
	return true, true
}

// cancelInstance invalidates every pending/completed proof for a desktop
// instance on logout or session rotation so callbacks cannot reauthenticate it.
func (m *desktopAuthManager) cancelInstance(instanceID, exceptID string) {
	if instanceID == "" {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.now()
	for id, tx := range m.txs {
		if id == exceptID || tx.InstanceID != instanceID {
			continue
		}
		if !now.Before(tx.ExpiresAt) {
			delete(m.txs, id)
			continue
		}
		tx.Status = "cancelled"
		tx.Session = nil
		tx.ErrorCode = ""
		tx.ExpiresAt = now.Add(desktopCompletionTTL)
	}
}

// consume atomically checks the initiating desktop instance and returns the
// completed session exactly once. It never returns another instance's state.
func (m *desktopAuthManager) consume(id, instanceID, generation string) (status, code string, session *oidcclient.AuthSession, matched bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.now()
	m.cleanupLocked(now)
	tx, ok := m.txs[id]
	if !ok {
		return "expired", "", nil, true
	}
	if tx.InstanceID != instanceID || tx.InstanceGeneration != generation {
		return "", "", nil, false
	}
	if !now.Before(tx.ExpiresAt) {
		delete(m.txs, id)
		return "expired", "", nil, true
	}
	switch tx.Status {
	case "pending":
		return "pending", "", nil, true
	case "completed":
		sess := tx.Session
		tx.Session = nil
		delete(m.txs, id)
		return "complete", "", sess, true
	case "failed":
		code := tx.ErrorCode
		delete(m.txs, id)
		return "error", code, nil, true
	case "cancelled":
		delete(m.txs, id)
		return "cancelled", "", nil, true
	default:
		delete(m.txs, id)
		return "expired", "", nil, true
	}
}

func sanitizeAuthCode(code string) string {
	code = strings.TrimSpace(code)
	if code == "" {
		return "callback_failed"
	}
	out := make([]byte, 0, len(code))
	for i := 0; i < len(code) && len(out) < 64; i++ {
		ch := code[i]
		if (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') || ch == '_' || ch == '-' {
			out = append(out, ch)
		}
	}
	if len(out) == 0 {
		return "callback_failed"
	}
	return string(out)
}

func (s *server) desktopAuthStart(c *fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	if s.origin == "" || !launch.IsLoopbackURL(s.origin) {
		return writeProblem(c, fiber.StatusBadRequest, "desktop_loopback_required", "Desktop sign-in requires a loopback Workspace origin.")
	}
	var body struct {
		ReturnTo string `json:"returnTo"`
	}
	if len(c.Body()) > 0 {
		if err := json.Unmarshal(c.Body(), &body); err != nil {
			return writeProblem(c, fiber.StatusBadRequest, "invalid_request", "Invalid sign-in request body.")
		}
	}
	s.desktopAuthTxMu.Lock()
	defer s.desktopAuthTxMu.Unlock()
	creds, err := s.ensureDesktopInstance(c)
	if err != nil {
		return writeProblem(c, fiber.StatusInternalServerError, "desktop_auth_unavailable", "Could not start desktop sign-in.")
	}
	txID, err := s.desktopAuth.create(creds.InstanceID, creds.Generation, body.ReturnTo)
	if err != nil {
		return writeProblem(c, fiber.StatusInternalServerError, "desktop_auth_unavailable", "Could not start desktop sign-in.")
	}
	browserURL := s.origin + "/api/v1/auth/desktop/authorize?tx=" + url.QueryEscape(txID)
	return c.JSON(fiber.Map{"transactionId": txID, "browserUrl": browserURL, "expiresIn": int(desktopTxTTL.Seconds())})
}

func (s *server) desktopAuthAuthorize(c *fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	tx, ok := s.desktopAuth.pendingForBrowser(strings.TrimSpace(c.Query("tx")))
	if !ok {
		return s.message(c, fiber.StatusBadRequest, "Sign-in expired", "This sign-in request has expired. Return to the Masih Awam Workspace desktop window and try again.")
	}
	oidcTx, authURL, err := s.oidcRP.StartDesktopTransaction(c.UserContext(), tx.ReturnTo, tx.ID)
	if err != nil {
		s.desktopAuth.fail(tx.ID, "oidc_unavailable")
		return c.Redirect("/login?auth_error=oidc_unavailable", fiber.StatusSeeOther)
	}
	rawTx, err := json.Marshal(oidcTx)
	if err != nil {
		s.desktopAuth.fail(tx.ID, "oidc_unavailable")
		return c.Redirect("/login?auth_error=oidc_unavailable", fiber.StatusSeeOther)
	}
	sealed, err := s.oidcRP.Seal(rawTx)
	if err != nil {
		s.desktopAuth.fail(tx.ID, "oidc_unavailable")
		return c.Redirect("/login?auth_error=oidc_unavailable", fiber.StatusSeeOther)
	}
	c.Cookie(&fiber.Cookie{
		Name:     oidcTxCookieName,
		Value:    sealed,
		Path:     "/api/v1/auth",
		MaxAge:   oidcTxTTLSeconds,
		HTTPOnly: true,
		Secure:   s.opt.SecureCookies || s.oidcRP.IsHTTPS(),
		SameSite: "Lax",
	})
	return c.Redirect(authURL, fiber.StatusSeeOther)
}

func (s *server) desktopAuthStatus(c *fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	var body struct {
		TransactionID string `json:"transactionId"`
	}
	if err := json.Unmarshal(c.Body(), &body); err != nil || len(body.TransactionID) != 64 {
		return writeProblem(c, fiber.StatusBadRequest, "invalid_request", "A desktop sign-in transaction is required.")
	}
	s.desktopAuthTxMu.Lock()
	defer s.desktopAuthTxMu.Unlock()
	creds, ok := s.desktopInstance(c)
	if !ok {
		return writeProblem(c, fiber.StatusForbidden, "desktop_instance_invalid", "This request does not belong to the initiating desktop instance.")
	}
	if !s.desktopSessions.canActivate(creds.InstanceID, creds.Generation) {
		return writeProblem(c, fiber.StatusForbidden, "desktop_session_invalid", "This desktop session generation is expired or was signed out.")
	}
	status, code, sess, matched := s.desktopAuth.consume(body.TransactionID, creds.InstanceID, creds.Generation)
	if !matched {
		return writeProblem(c, fiber.StatusForbidden, "desktop_instance_mismatch", "This sign-in transaction belongs to another desktop instance.")
	}
	if status == "complete" && sess != nil {
		if s.testDesktopAfterConsumed != nil {
			s.testDesktopAfterConsumed()
		}
		nextGeneration, err := launch.RandomHex(24)
		if err != nil {
			return writeProblem(c, fiber.StatusInternalServerError, "session_failed", "Could not finish desktop sign-in.")
		}
		boundSession := *sess
		boundSession.Desktop = &oidcclient.DesktopSessionBinding{
			InstanceID: creds.InstanceID,
			Generation: nextGeneration,
		}
		sealed, sessHash, err := s.sealSSOSessionCookie(&boundSession)
		if err != nil {
			return writeProblem(c, fiber.StatusInternalServerError, "session_failed", "Could not finish desktop sign-in.")
		}
		generation, activated, err := s.desktopSessions.activateGeneration(creds.InstanceID, creds.Generation, nextGeneration, sessHash, sess.User.Sub, sess.ExpiresAt)
		if err != nil {
			return writeProblem(c, fiber.StatusInternalServerError, "session_failed", "Could not finish desktop sign-in.")
		}
		if !activated {
			return writeProblem(c, fiber.StatusForbidden, "desktop_session_invalid", "This desktop session generation is expired or was signed out.")
		}
		if err := s.setDesktopInstanceCookie(c, desktopInstanceCreds{InstanceID: creds.InstanceID, Generation: generation}); err != nil {
			s.desktopSessions.revoke(creds.InstanceID)
			return writeProblem(c, fiber.StatusInternalServerError, "session_failed", "Could not finish desktop sign-in.")
		}
		s.setSSOSessionCookieValue(c, sealed)
		s.desktopAuth.cancelInstance(creds.InstanceID, "")
		return c.JSON(fiber.Map{"status": "complete"})
	}
	if status == "error" {
		return c.JSON(fiber.Map{"status": "error", "error": code})
	}
	return c.JSON(fiber.Map{"status": status})
}

func (s *server) desktopAuthCancel(c *fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	var body struct {
		TransactionID string `json:"transactionId"`
	}
	if err := json.Unmarshal(c.Body(), &body); err != nil || len(body.TransactionID) != 64 {
		return writeProblem(c, fiber.StatusBadRequest, "invalid_request", "A desktop sign-in transaction is required.")
	}
	s.desktopAuthTxMu.Lock()
	defer s.desktopAuthTxMu.Unlock()
	creds, ok := s.desktopInstance(c)
	if !ok {
		return writeProblem(c, fiber.StatusForbidden, "desktop_instance_invalid", "This request does not belong to the initiating desktop instance.")
	}
	found, allowed := s.desktopAuth.cancel(body.TransactionID, creds.InstanceID, creds.Generation)
	if found && !allowed {
		return writeProblem(c, fiber.StatusForbidden, "desktop_instance_mismatch", "This sign-in transaction belongs to another desktop instance.")
	}
	return c.JSON(fiber.Map{"status": "cancelled"})
}
