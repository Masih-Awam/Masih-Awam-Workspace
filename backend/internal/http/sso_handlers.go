package httpapi

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"

	githubsvc "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/github"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/oidcclient"
)

const (
	ssoSessionCookie = "mawam_sso_session"
	ssoSessionMaxAge = 8 * 3600
)

type devicePairingAvailability struct {
	Available     bool
	HTTPSRequired bool
	Message       string
}

func (s *server) pairingAvailability() devicePairingAvailability {
	if s.oidcRP == nil || s.deviceAuth == nil {
		return devicePairingAvailability{Message: "Sign-in is temporarily unavailable."}
	}
	origin := strings.TrimSpace(s.svc.Issuer())
	if origin == "" {
		return devicePairingAvailability{Message: "Workspace public origin is not configured."}
	}
	scheme := ""
	if strings.HasPrefix(strings.ToLower(origin), "https://") {
		scheme = "https"
	} else if strings.HasPrefix(strings.ToLower(origin), "http://") {
		scheme = "http"
	} else {
		return devicePairingAvailability{Message: "Workspace public origin must be an http(s) URL."}
	}
	if scheme == "http" && !isLoopbackPublicOrigin(origin) {
		return devicePairingAvailability{
			HTTPSRequired: true,
			Message:       "Sign-in requires HTTPS. Configure the Workspace public issuer with an https:// origin (for example https://workspace.example.com) and restart; plain HTTP is allowed only for localhost.",
		}
	}
	return devicePairingAvailability{Available: true}
}

func (s *server) apiAuthStatus(c *fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	c.Set("Pragma", "no-cache")
	cfg := s.oidcRP.Config()
	avail := s.pairingAvailability()
	if s.deviceAuth != nil {
		_, _, _ = s.ensureDeviceBrowserID(c)
	}
	body := fiber.Map{
		"sso":           true,
		"provider":      "nexus",
		"issuer":        cfg.Issuer,
		"configured":    s.oidcRP != nil,
		"authMethod":    "device_authorization",
		"available":     avail.Available,
		"httpsRequired": avail.HTTPSRequired,
		"device": fiber.Map{
			"startUrl":  "/api/v1/auth/device/start",
			"statusUrl": "/api/v1/auth/device/status",
			"cancelUrl": "/api/v1/auth/device/cancel",
			"available": avail.Available,
		},
	}
	if avail.Message != "" {
		body["message"] = avail.Message
	}
	return c.JSON(body)
}

func (s *server) sealSSOSessionCookie(sess *oidcclient.AuthSession) (sealed, sessionHash string, err error) {
	rawSess, err := json.Marshal(sess)
	if err != nil {
		return "", "", err
	}
	sealed, err = s.oidcRP.Seal(rawSess)
	if err != nil {
		return "", "", err
	}
	return sealed, githubsvc.HashSessionToken(sealed), nil
}

func (s *server) setSSOSessionCookieValue(c *fiber.Ctx, sealed string) {
	c.Cookie(&fiber.Cookie{
		Name:     ssoSessionCookie,
		Value:    sealed,
		Path:     "/",
		MaxAge:   ssoSessionMaxAge,
		HTTPOnly: true,
		Secure:   s.opt.SecureCookies || s.oidcRP.IsHTTPS(),
		SameSite: s.sessionCookieSameSite(),
	})
}

func (s *server) setSSOSessionCookie(c *fiber.Ctx, sess *oidcclient.AuthSession) (string, error) {
	sealed, sessionHash, err := s.sealSSOSessionCookie(sess)
	if err != nil {
		return "", err
	}
	s.setSSOSessionCookieValue(c, sealed)
	return sessionHash, nil
}

func (s *server) apiLogout(c *fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	c.Set("Pragma", "no-cache")
	// Hold only the short finalization/cancellation lock, never provider I/O.
	s.deviceSessionMu.Lock()
	defer s.deviceSessionMu.Unlock()

	browserID, _ := s.readDeviceBrowserID(c)
	rawSession, hasRawSession := s.openRawSSOSession(c)
	if browserID == "" && hasRawSession {
		browserID = rawSession.BrowserID
	}
	desktopCreds, hasDesktopInstance := s.desktopInstance(c)
	sess, hasSSOSession := s.readSSOSession(c)
	desktopSession := hasSSOSession && sess.Desktop != nil
	desktopRequest := hasDesktopInstance || c.Cookies(desktopInstanceCookie) != "" || desktopSession
	sessHash := s.activeSessionHash(c)
	if s.github != nil && sessHash != "" {
		s.github.CancelDeviceFlowsForSession(sessHash)
	}
	// Cancel by stable browser session and remove every positive live-session
	// record for that credential. A delayed completion cookie therefore cannot
	// authenticate after logout; missing/revoked records fail closed.
	if browserID != "" {
		s.deviceAuth.CancelBrowser(browserID)
		s.deviceAuth.RevokeBrowserSessions(browserID)
		delete(s.desktopProvisional, browserID)
	}
	instanceID := ""
	if hasDesktopInstance {
		instanceID = desktopCreds.InstanceID
	} else if desktopSession {
		instanceID = sess.Desktop.InstanceID
	}
	if instanceID != "" {
		s.deviceAuth.CancelInstance(instanceID)
	}
	s.desktopAuthTxMu.Lock()
	if instanceID != "" {
		s.desktopGitHub.cancelInstance(instanceID)
		s.desktopSessions.revoke(instanceID)
	}
	s.desktopAuthTxMu.Unlock()
	if desktopRequest {
		s.clearDesktopInstanceCookie(c)
	}
	// Keep the stable browser credential value: live-session revocation is
	// positive and server-side, so stale cookie responses cannot restore auth.
	s.clearCookie(c, ssoSessionCookie, "/")
	if raw := c.Cookies(sessionCookie); raw != "" {
		_ = s.svc.EndSession(c.UserContext(), raw)
		s.clearCookie(c, sessionCookie, "/")
	}
	if desktopRequest {
		// Local desktop logout never redirects to or depends on provider
		// end-session configuration.
		return c.JSON(fiber.Map{"ok": true, "desktop": true})
	}
	return c.JSON(fiber.Map{"ok": true})
}

func (s *server) ssoSessionHash(c *fiber.Ctx) string {
	raw := c.Cookies(ssoSessionCookie)
	if raw == "" {
		return ""
	}
	return githubsvc.HashSessionToken(raw)
}

// validSSOSession rejects legacy/ambiguous sealed sessions that lack explicit
// official-device provenance or were issued for a different issuer. Local
// users/projects are untouched; those users simply re-pair once.
func (s *server) validSSOSession(sess *oidcclient.AuthSession) bool {
	if sess == nil || s.oidcRP == nil || s.deviceAuth == nil || sess.User.Sub == "" {
		return false
	}
	if sess.Provenance != oidcclient.SessionProvenanceDevice {
		return false
	}
	if sess.Issuer != s.oidcRP.Config().Issuer {
		return false
	}
	if sess.BrowserID == "" || sess.SessionID == "" || !s.deviceAuth.ValidateBrowserSession(sess.BrowserID, sess.SessionID) {
		return false
	}
	return time.Now().UTC().Before(sess.ExpiresAt)
}

func (s *server) openRawSSOSession(c *fiber.Ctx) (oidcclient.AuthSession, bool) {
	if s.oidcRP == nil {
		return oidcclient.AuthSession{}, false
	}
	raw := c.Cookies(ssoSessionCookie)
	if raw == "" {
		return oidcclient.AuthSession{}, false
	}
	plain, err := s.oidcRP.Open(raw)
	if err != nil {
		return oidcclient.AuthSession{}, false
	}
	var sess oidcclient.AuthSession
	if err := json.Unmarshal(plain, &sess); err != nil {
		return oidcclient.AuthSession{}, false
	}
	return sess, true
}

func (s *server) readSSOSession(c *fiber.Ctx) (oidcclient.AuthSession, bool) {
	sess, ok := s.openRawSSOSession(c)
	if !ok {
		return oidcclient.AuthSession{}, false
	}
	if !s.validSSOSession(&sess) {
		return oidcclient.AuthSession{}, false
	}
	browserID, ok := s.readDeviceBrowserID(c)
	if !ok || browserID != sess.BrowserID {
		return oidcclient.AuthSession{}, false
	}
	return sess, true
}
