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
	desktopCompletionTTL  = 2 * time.Minute
	desktopMaxTx          = 128
)

type deviceBindingPayload struct {
	TransactionID string `json:"txId"`
	Secret        string `json:"secret"`
}

func isLoopbackPublicOrigin(raw string) bool {
	return launch.IsLoopbackURL(strings.TrimRight(strings.TrimSpace(raw), "/"))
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
		Secure:   s.opt.SecureCookies || s.oidcRP.IsHTTPS(),
		SameSite: "Lax",
	})
	return nil
}

func (s *server) clearDeviceBindingCookie(c *fiber.Ctx) {
	secure := s.opt.SecureCookies
	if s.oidcRP != nil && s.oidcRP.IsHTTPS() {
		secure = true
	}
	c.Cookie(&fiber.Cookie{
		Name:     deviceBindingCookie,
		Value:    "",
		Path:     "/api/v1",
		Expires:  time.Unix(0, 0),
		MaxAge:   -1,
		HTTPOnly: true,
		Secure:   secure,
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

func (s *server) desktopBindingForRequest(c *fiber.Ctx) oidcclient.DeviceBinding {
	creds, ok := s.desktopInstance(c)
	if !ok {
		return oidcclient.DeviceBinding{}
	}
	return oidcclient.DeviceBinding{InstanceID: creds.InstanceID, Generation: creds.Generation}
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
	s.desktopAuthTxMu.Lock()
	defer s.desktopAuthTxMu.Unlock()
	desktopRequested := body.Desktop
	creds, hasDesktopCookie := s.desktopInstance(c)
	if !desktopRequested && hasDesktopCookie {
		desktopRequested = true
	}
	if desktopRequested {
		var err error
		creds, err = s.ensureDesktopInstance(c)
		if err != nil {
			return writeProblem(c, fiber.StatusInternalServerError, "oidc_unavailable", "Could not start sign-in.")
		}
	}
	started, err := s.deviceAuth.Start(c.UserContext(), oidcclient.StartOptions{
		ReturnTo:          body.ReturnTo,
		Desktop:           desktopRequested,
		DesktopInstanceID: creds.InstanceID,
		DesktopGeneration: creds.Generation,
	})
	if err != nil {
		if errors.Is(err, oidcclient.ErrDeviceFlowBusy) {
			c.Set("Retry-After", "10")
			return writeProblem(c, fiber.StatusTooManyRequests, "device_limit", "Too many pending sign-in requests. Wait a moment and try again.")
		}
		return writeProblem(c, fiber.StatusServiceUnavailable, "oidc_unavailable", "Could not start Nexus sign-in. Check outbound HTTPS access to https://masihawam.com and try again.")
	}
	if err := s.setDeviceBindingCookie(c, started.TransactionID, started.BindingSecret, started.ExpiresAt); err != nil {
		s.deviceAuth.CancelBinding(started.TransactionID, started.BindingSecret)
		return writeProblem(c, fiber.StatusInternalServerError, "oidc_unavailable", "Could not start sign-in.")
	}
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
	if seconds < 1 {
		return 1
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
	s.desktopAuthTxMu.Lock()
	defer s.desktopAuthTxMu.Unlock()
	desktopBinding := s.desktopBindingForRequest(c)
	result := s.deviceAuth.Status(c.UserContext(), binding.TransactionID, binding.Secret, desktopBinding)
	if !result.Matched {
		return writeProblem(c, fiber.StatusForbidden, "pairing_binding_invalid", "This sign-in request does not belong to this browser.")
	}
	switch result.Status {
	case "pending":
		return c.JSON(fiber.Map{"status": "pending", "retryAfter": retryAfterSeconds(result.RetryAfter)})
	case "complete":
		if result.Session == nil {
			s.clearDeviceBindingCookie(c)
			return c.JSON(fiber.Map{"status": "error", "error": "identity_verification_failed"})
		}
		if result.Desktop {
			return s.finishDesktopDeviceSignIn(c, result)
		}
		if _, err := s.setSSOSessionCookie(c, result.Session); err != nil {
			s.clearDeviceBindingCookie(c)
			return writeProblem(c, fiber.StatusInternalServerError, "session_failed", "Could not finish sign-in.")
		}
		s.clearDeviceBindingCookie(c)
		return c.JSON(fiber.Map{"status": "complete", "returnTo": result.ReturnTo})
	case "denied":
		s.clearDeviceBindingCookie(c)
		return c.JSON(fiber.Map{"status": "denied", "error": "access_denied"})
	case "expired":
		s.clearDeviceBindingCookie(c)
		return c.JSON(fiber.Map{"status": "expired"})
	default:
		s.clearDeviceBindingCookie(c)
		code := result.ErrorCode
		if code == "" || code == "pairing_binding_invalid" {
			return writeProblem(c, fiber.StatusForbidden, "pairing_binding_invalid", "This sign-in request does not belong to this browser.")
		}
		return c.JSON(fiber.Map{"status": "error", "error": sanitizeAuthCode(code)})
	}
}

func (s *server) finishDesktopDeviceSignIn(c *fiber.Ctx, result oidcclient.DevicePairingResult) error {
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
	boundSession := *result.Session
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
	s.clearDeviceBindingCookie(c)
	return c.JSON(fiber.Map{"status": "complete", "returnTo": result.ReturnTo})
}

// deviceComplete is an alias for the same atomic completion path. Only the
// browser holding both the transaction binding cookie and (for desktop) the
// instance cookie can consume an approved pairing.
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
	s.desktopAuthTxMu.Lock()
	defer s.desktopAuthTxMu.Unlock()
	desktopBinding := s.desktopBindingForRequest(c)
	matched, cancelled := s.deviceAuth.Cancel(binding.TransactionID, binding.Secret, desktopBinding)
	if matched && !cancelled {
		return writeProblem(c, fiber.StatusForbidden, "pairing_binding_invalid", "This sign-in request does not belong to this browser.")
	}
	s.clearDeviceBindingCookie(c)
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
