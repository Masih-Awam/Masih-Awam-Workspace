package httpapi

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/launch"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/oidcclient"
)

const (
	desktopInstanceCookie = "mawam_desktop_instance"
	deviceBindingCookie   = "mawam_device_binding"
	deviceBrowserCookie   = "mawam_device_browser"
	deviceBrowserMaxAge   = 3600
	desktopCompletionTTL  = 2 * time.Minute
	desktopMaxTx          = 128
)

type deviceBindingPayload struct {
	TransactionID string `json:"txId"`
	Secret        string `json:"secret"`
}

type deviceBrowserPayload struct {
	ID string `json:"id"`
}

func isLoopbackPublicOrigin(raw string) bool {
	return launch.IsLoopbackURL(strings.TrimRight(strings.TrimSpace(raw), "/"))
}

func (s *server) secureCookie() bool {
	return s.opt.SecureCookies || (s.oidcRP != nil && s.oidcRP.IsHTTPS())
}

func (s *server) setDeviceBindingCookie(c *fiber.Ctx, txID, secret string, expiresAt time.Time) error {
	raw, err := json.Marshal(deviceBindingPayload{TransactionID: txID, Secret: secret})
	if err != nil {
		return err
	}
	sealed, err := s.oidcRP.Seal(raw)
	if err != nil {
		return err
	}
	maxAge := int(math.Ceil(time.Until(expiresAt).Seconds()))
	if maxAge < 1 {
		maxAge = 1
	}
	if maxAge > oidcclient.DeviceMaxTransactionTTLSeconds {
		maxAge = oidcclient.DeviceMaxTransactionTTLSeconds
	}
	c.Cookie(&fiber.Cookie{
		Name:     deviceBindingCookie,
		Value:    sealed,
		Path:     "/api/v1",
		MaxAge:   maxAge,
		HTTPOnly: true,
		Secure:   s.secureCookie(),
		SameSite: "Lax",
	})
	return nil
}

func (s *server) clearDeviceBindingCookie(c *fiber.Ctx) {
	c.Cookie(&fiber.Cookie{
		Name:     deviceBindingCookie,
		Value:    "",
		Path:     "/api/v1",
		Expires:  time.Unix(0, 0),
		MaxAge:   -1,
		HTTPOnly: true,
		Secure:   s.secureCookie(),
		SameSite: "Lax",
	})
}

func (s *server) readDeviceBinding(c *fiber.Ctx) (deviceBindingPayload, bool) {
	var payload deviceBindingPayload
	if s.oidcRP == nil {
		return payload, false
	}
	raw := c.Cookies(deviceBindingCookie)
	if raw == "" {
		return payload, false
	}
	plain, err := s.oidcRP.Open(raw)
	if err != nil {
		return payload, false
	}
	if err := json.Unmarshal(plain, &payload); err != nil {
		return payload, false
	}
	if len(payload.TransactionID) != 64 || len(payload.Secret) < 32 || len(payload.Secret) > 256 {
		return payload, false
	}
	return payload, true
}

func (s *server) setDeviceBrowserCookie(c *fiber.Ctx, browserID string) error {
	raw, err := json.Marshal(deviceBrowserPayload{ID: browserID})
	if err != nil {
		return err
	}
	sealed, err := s.oidcRP.Seal(raw)
	if err != nil {
		return err
	}
	c.Cookie(&fiber.Cookie{
		Name:     deviceBrowserCookie,
		Value:    sealed,
		Path:     "/api/v1",
		MaxAge:   deviceBrowserMaxAge,
		HTTPOnly: true,
		Secure:   s.secureCookie(),
		SameSite: "Lax",
	})
	return nil
}

func (s *server) clearDeviceBrowserCookie(c *fiber.Ctx) {
	c.Cookie(&fiber.Cookie{
		Name:     deviceBrowserCookie,
		Value:    "",
		Path:     "/api/v1",
		Expires:  time.Unix(0, 0),
		MaxAge:   -1,
		HTTPOnly: true,
		Secure:   s.secureCookie(),
		SameSite: "Lax",
	})
}

func (s *server) readDeviceBrowserID(c *fiber.Ctx) (string, bool) {
	if s.oidcRP == nil {
		return "", false
	}
	raw := c.Cookies(deviceBrowserCookie)
	if raw == "" {
		return "", false
	}
	plain, err := s.oidcRP.Open(raw)
	if err != nil {
		return "", false
	}
	var payload deviceBrowserPayload
	if err := json.Unmarshal(plain, &payload); err != nil {
		return "", false
	}
	if len(payload.ID) < 32 || len(payload.ID) > 128 {
		return "", false
	}
	return payload.ID, true
}

func (s *server) ensureDeviceBrowserID(c *fiber.Ctx) (string, bool, error) {
	if id, ok := s.readDeviceBrowserID(c); ok {
		return id, false, nil
	}
	id, err := launch.RandomHex(24)
	if err != nil {
		return "", false, err
	}
	if err := s.setDeviceBrowserCookie(c, id); err != nil {
		return "", false, err
	}
	return id, true, nil
}

// clearDeviceBindingIfIdle avoids stale responses erasing a newer binding from
// another start in the same browser. The caller holds deviceSessionMu.
func (s *server) clearDeviceBindingIfIdle(c *fiber.Ctx, browserID string) {
	if browserID == "" {
		return
	}
	if s.deviceAuth.IsBrowserIdle(browserID) {
		s.clearDeviceBindingCookie(c)
	}
}

func (s *server) desktopBindingForRequest(c *fiber.Ctx) oidcclient.DeviceBinding {
	creds, ok := s.desktopInstance(c)
	if !ok {
		return oidcclient.DeviceBinding{}
	}
	return oidcclient.DeviceBinding{InstanceID: creds.InstanceID, Generation: creds.Generation}
}

func (s *server) retainBrokerIDToken() bool {
	return s.github != nil && s.github.Config().UseBroker()
}

func (s *server) deviceStart(c *fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	c.Set("Pragma", "no-cache")
	avail := s.pairingAvailability()
	if !avail.Available {
		code := "oidc_unavailable"
		status := fiber.StatusServiceUnavailable
		if avail.HTTPSRequired {
			code = "https_required"
		}
		return writeProblem(c, status, code, avail.Message)
	}
	if len(c.Body()) > 4096 {
		return writeProblem(c, fiber.StatusBadRequest, "invalid_request", "Invalid sign-in request body.")
	}
	var body struct {
		ReturnTo string `json:"returnTo"`
		Desktop  bool   `json:"desktop"`
	}
	if len(c.Body()) > 0 {
		if err := json.Unmarshal(c.Body(), &body); err != nil {
			return writeProblem(c, fiber.StatusBadRequest, "invalid_request", "Invalid sign-in request body.")
		}
	}

	browserID, browserCookieNew, err := s.ensureDeviceBrowserID(c)
	if err != nil {
		return writeProblem(c, fiber.StatusInternalServerError, "oidc_unavailable", "Could not start sign-in.")
	}

	desktopRequested := body.Desktop
	creds, hasDesktopCookie := s.desktopInstance(c)
	if !desktopRequested && hasDesktopCookie {
		desktopRequested = true
	}
	if desktopRequested {
		// Short critical section only: create/refresh the desktop instance cookies
		// before network I/O; no global lock is held across provider calls.
		s.deviceSessionMu.Lock()
		creds, err = s.ensureDesktopInstance(c)
		s.deviceSessionMu.Unlock()
		if err != nil {
			return writeProblem(c, fiber.StatusInternalServerError, "oidc_unavailable", "Could not start sign-in.")
		}
	}

	started, err := s.deviceAuth.Start(c.UserContext(), oidcclient.StartOptions{
		BrowserID:         browserID,
		ReturnTo:          body.ReturnTo,
		Desktop:           desktopRequested,
		DesktopInstanceID: creds.InstanceID,
		DesktopGeneration: creds.Generation,
	})
	if err != nil {
		switch {
		case errors.Is(err, oidcclient.ErrDeviceStartInProgress):
			c.Set("Retry-After", "2")
			return writeProblem(c, fiber.StatusTooManyRequests, "device_start_in_progress", "A sign-in request is already starting for this browser. Wait a moment and try again.")
		case errors.Is(err, oidcclient.ErrDeviceFlowBusy):
			c.Set("Retry-After", "10")
			return writeProblem(c, fiber.StatusTooManyRequests, "device_limit", "Too many pending sign-in requests. Wait a moment and try again.")
		case errors.Is(err, oidcclient.ErrDeviceStartCanceled):
			return writeProblem(c, fiber.StatusConflict, "pairing_canceled", "Sign-in start was canceled. Start sign-in again.")
		case errors.Is(err, oidcclient.ErrDeviceManagerClosed):
			return writeProblem(c, fiber.StatusServiceUnavailable, "oidc_unavailable", "Sign-in is temporarily unavailable.")
		default:
			return writeProblem(c, fiber.StatusServiceUnavailable, "oidc_unavailable", "Could not start Nexus sign-in. Check outbound HTTPS access to https://masihawam.com and try again.")
		}
	}

	s.deviceSessionMu.Lock()
	if !s.deviceAuth.IsActive(started.TransactionID, started.BindingSecret) {
		s.deviceSessionMu.Unlock()
		return writeProblem(c, fiber.StatusConflict, "pairing_canceled", "Sign-in start was canceled. Start sign-in again.")
	}
	if err := s.setDeviceBindingCookie(c, started.TransactionID, started.BindingSecret, started.ExpiresAt); err != nil {
		s.deviceAuth.CancelBinding(started.TransactionID, started.BindingSecret)
		s.deviceSessionMu.Unlock()
		return writeProblem(c, fiber.StatusInternalServerError, "oidc_unavailable", "Could not start sign-in.")
	}
	if browserCookieNew || c.Cookies(deviceBrowserCookie) == "" {
		if err := s.setDeviceBrowserCookie(c, browserID); err != nil {
			s.deviceAuth.CancelBinding(started.TransactionID, started.BindingSecret)
			s.clearDeviceBindingCookie(c)
			s.deviceSessionMu.Unlock()
			return writeProblem(c, fiber.StatusInternalServerError, "oidc_unavailable", "Could not start sign-in.")
		}
	}
	s.deviceSessionMu.Unlock()

	expiresIn := int(math.Ceil(time.Until(started.ExpiresAt).Seconds()))
	if expiresIn < 1 {
		expiresIn = 1
	}
	interval := int(math.Ceil(started.Interval.Seconds()))
	if interval < 1 {
		interval = 1
	}
	resp := fiber.Map{
		"transactionId":   started.TransactionID,
		"userCode":        started.UserCode,
		"verificationUri": started.VerificationURI,
		"expiresAt":       started.ExpiresAt.UTC().Format(time.RFC3339),
		"expiresIn":       expiresIn,
		"interval":        interval,
		"returnTo":        started.ReturnTo,
		"desktop":         started.Desktop,
	}
	if started.VerificationURIComplete != "" {
		resp["verificationUriComplete"] = started.VerificationURIComplete
	}
	return c.JSON(resp)
}

type deviceStatusRequest struct {
	TransactionID string `json:"transactionId"`
}

func (s *server) readDeviceStatusRequest(c *fiber.Ctx) (deviceBindingPayload, bool, error) {
	var body deviceStatusRequest
	if len(c.Body()) > 4096 {
		return deviceBindingPayload{}, false, writeProblem(c, fiber.StatusBadRequest, "invalid_request", "Invalid sign-in status request.")
	}
	if err := json.Unmarshal(c.Body(), &body); err != nil || len(body.TransactionID) != 64 {
		return deviceBindingPayload{}, false, writeProblem(c, fiber.StatusBadRequest, "invalid_request", "A sign-in transaction is required.")
	}
	binding, ok := s.readDeviceBinding(c)
	if !ok || subtle.ConstantTimeCompare([]byte(body.TransactionID), []byte(binding.TransactionID)) != 1 {
		return deviceBindingPayload{}, false, writeProblem(c, fiber.StatusForbidden, "pairing_binding_invalid", "This sign-in request does not belong to this browser. Return to Workspace and start sign-in again.")
	}
	return binding, true, nil
}

func retryAfterSeconds(d time.Duration) int {
	seconds := int(math.Ceil(d.Seconds()))
	if seconds < 2 {
		return 2
	}
	return seconds
}

func (s *server) deviceStatus(c *fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	c.Set("Pragma", "no-cache")
	avail := s.pairingAvailability()
	if !avail.Available {
		code := "oidc_unavailable"
		status := fiber.StatusServiceUnavailable
		if avail.HTTPSRequired {
			code = "https_required"
		}
		return writeProblem(c, status, code, avail.Message)
	}
	binding, ok, err := s.readDeviceStatusRequest(c)
	if !ok {
		if err != nil {
			return err
		}
		return nil
	}
	browserID, _ := s.readDeviceBrowserID(c)
	desktopBinding := s.desktopBindingForRequest(c)

	// No global lock across provider network I/O. Manager per-transaction
	// serialization enforces polling intervals and cancellation contexts.
	result := s.deviceAuth.Status(c.UserContext(), binding.TransactionID, binding.Secret, desktopBinding)
	if !result.Matched {
		return writeProblem(c, fiber.StatusForbidden, "pairing_binding_invalid", "This sign-in request does not belong to this browser.")
	}

	switch result.Status {
	case "pending":
		return c.JSON(fiber.Map{"status": "pending", "retryAfter": retryAfterSeconds(result.RetryAfter)})
	case "complete":
		s.deviceSessionMu.Lock()
		defer s.deviceSessionMu.Unlock()
		session, consumed := s.deviceAuth.TakeCompleted(binding.TransactionID, binding.Secret, s.desktopBindingForRequest(c))
		if !consumed || session == nil {
			s.clearDeviceBindingIfIdle(c, browserID)
			return c.JSON(fiber.Map{"status": "expired"})
		}
		if !s.retainBrokerIDToken() {
			session.IDToken = ""
		}
		if result.Desktop {
			return s.finishDesktopDeviceSignInLocked(c, session, result.ReturnTo, browserID)
		}
		if _, err := s.setSSOSessionCookie(c, session); err != nil {
			s.clearDeviceBindingIfIdle(c, browserID)
			return writeProblem(c, fiber.StatusInternalServerError, "session_failed", "Could not finish sign-in.")
		}
		s.clearDeviceBindingIfIdle(c, browserID)
		return c.JSON(fiber.Map{"status": "complete", "returnTo": result.ReturnTo})
	case "denied":
		s.deviceSessionMu.Lock()
		s.clearDeviceBindingIfIdle(c, browserID)
		s.deviceSessionMu.Unlock()
		return c.JSON(fiber.Map{"status": "denied", "error": "access_denied"})
	case "expired":
		s.deviceSessionMu.Lock()
		s.clearDeviceBindingIfIdle(c, browserID)
		s.deviceSessionMu.Unlock()
		return c.JSON(fiber.Map{"status": "expired"})
	default:
		code := result.ErrorCode
		if code == "" || code == "pairing_binding_invalid" {
			return writeProblem(c, fiber.StatusForbidden, "pairing_binding_invalid", "This sign-in request does not belong to this browser.")
		}
		s.deviceSessionMu.Lock()
		s.clearDeviceBindingIfIdle(c, browserID)
		s.deviceSessionMu.Unlock()
		return c.JSON(fiber.Map{"status": "error", "error": sanitizeAuthCode(code)})
	}
}

// finishDesktopDeviceSignInLocked runs the short atomic desktop generation
// activation/session finalization. The caller holds deviceSessionMu.
func (s *server) finishDesktopDeviceSignInLocked(c *fiber.Ctx, session *oidcclient.AuthSession, returnTo, browserID string) error {
	creds, ok := s.desktopInstance(c)
	if !ok {
		return writeProblem(c, fiber.StatusForbidden, "desktop_instance_invalid", "This request does not belong to the initiating desktop instance.")
	}
	if !s.desktopSessions.canActivate(creds.InstanceID, creds.Generation) {
		return writeProblem(c, fiber.StatusForbidden, "desktop_session_invalid", "This desktop session generation is expired or was signed out.")
	}
	if s.testDesktopAfterConsumed != nil {
		s.testDesktopAfterConsumed()
	}
	nextGeneration, err := launch.RandomHex(24)
	if err != nil {
		return writeProblem(c, fiber.StatusInternalServerError, "session_failed", "Could not finish desktop sign-in.")
	}
	boundSession := *session
	boundSession.Desktop = &oidcclient.DesktopSessionBinding{
		InstanceID: creds.InstanceID,
		Generation: nextGeneration,
	}
	sealed, sessHash, err := s.sealSSOSessionCookie(&boundSession)
	if err != nil {
		return writeProblem(c, fiber.StatusInternalServerError, "session_failed", "Could not finish desktop sign-in.")
	}
	generation, activated, err := s.desktopSessions.activateGeneration(creds.InstanceID, creds.Generation, nextGeneration, sessHash, boundSession.User.Sub, boundSession.ExpiresAt)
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
	s.clearDeviceBindingIfIdle(c, browserID)
	return c.JSON(fiber.Map{"status": "complete", "returnTo": returnTo})
}

// deviceComplete is an alias for the same atomic completion path.
func (s *server) deviceComplete(c *fiber.Ctx) error {
	return s.deviceStatus(c)
}

func (s *server) deviceCancel(c *fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	c.Set("Pragma", "no-cache")
	if s.oidcRP == nil || s.deviceAuth == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "oidc_unavailable", "Sign-in is temporarily unavailable.")
	}
	binding, ok, err := s.readDeviceStatusRequest(c)
	if !ok {
		if err != nil {
			return err
		}
		return nil
	}
	browserID, _ := s.readDeviceBrowserID(c)
	s.deviceSessionMu.Lock()
	defer s.deviceSessionMu.Unlock()
	desktopBinding := s.desktopBindingForRequest(c)
	matched, cancelled := s.deviceAuth.Cancel(binding.TransactionID, binding.Secret, desktopBinding)
	if matched && !cancelled {
		return writeProblem(c, fiber.StatusForbidden, "pairing_binding_invalid", "This sign-in request does not belong to this browser.")
	}
	s.clearDeviceBindingIfIdle(c, browserID)
	return c.JSON(fiber.Map{"status": "cancelled"})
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

func (s *server) legacyLoginRetired(c *fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	return c.Redirect("/login?auth_error=retired_flow", fiber.StatusSeeOther)
}

func (s *server) legacyCallbackRetired(c *fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	return c.Redirect("/login?auth_error=retired_flow", fiber.StatusSeeOther)
}

func (s *server) legacyDesktopRetired(c *fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	return c.Redirect("/login?auth_error=retired_flow", fiber.StatusSeeOther)
}
