package httpapi

import (
	"crypto/subtle"
	"encoding/json"
	"net/url"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"

	githubsvc "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/github"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/oidcclient"
)

const (
	oidcTxCookieName = "mawam_oidc_tx"
	ssoSessionCookie = "mawam_sso_session"
	oidcTxTTLSeconds = 600
	ssoSessionMaxAge = 8 * 3600
)

func (s *server) apiAuthStatus(c *fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	c.Set("Pragma", "no-cache")
	cfg := s.oidcRP.Config()
	return c.JSON(fiber.Map{
		"sso":        true,
		"provider":   "nexus",
		"issuer":     cfg.Issuer,
		"configured": true,
		"loginUrl":   "/api/v1/auth/login",
	})
}

func (s *server) ssoLogin(c *fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	c.Set("Pragma", "no-cache")
	returnTo := oidcclient.SafeReturnTo(c.Query("return_to"))
	tx, authURL, err := s.oidcRP.StartTransaction(c.UserContext(), returnTo)
	if err != nil {
		return c.Redirect("/login?auth_error=oidc_unavailable", fiber.StatusSeeOther)
	}
	rawTx, err := json.Marshal(tx)
	if err != nil {
		return c.Redirect("/login?auth_error=oidc_unavailable", fiber.StatusSeeOther)
	}
	sealed, err := s.oidcRP.Seal(rawTx)
	if err != nil {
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

func (s *server) ssoCallback(c *fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	c.Set("Pragma", "no-cache")
	s.clearCookie(c, oidcTxCookieName, "/api/v1/auth")

	tx, ok := s.readOIDCTransaction(c)
	state := strings.TrimSpace(c.Query("state"))
	if !ok || state == "" || subtle.ConstantTimeCompare([]byte(state), []byte(tx.State)) != 1 || time.Now().UTC().After(tx.ExpiresAt) {
		return s.ssoAuthFailure(c, tx.DesktopTxID, "invalid_state")
	}

	// RFC 9700 Mix-Up Defense: verify iss query param if the provider included it.
	if iss := strings.TrimSpace(c.Query("iss")); iss != "" && strings.TrimRight(iss, "/") != s.oidcRP.Config().Issuer {
		return s.ssoAuthFailure(c, tx.DesktopTxID, "issuer_mismatch")
	}

	if errCode := strings.TrimSpace(c.Query("error")); errCode != "" {
		return s.ssoAuthFailure(c, tx.DesktopTxID, sanitizeAuthCode(errCode))
	}

	code := strings.TrimSpace(c.Query("code"))
	if code == "" {
		return s.ssoAuthFailure(c, tx.DesktopTxID, "missing_code")
	}

	sess, err := s.oidcRP.ExchangeAndVerify(c.UserContext(), code, tx.Verifier, tx.Nonce)
	if err != nil {
		return s.ssoAuthFailure(c, tx.DesktopTxID, "callback_failed")
	}

	if tx.DesktopTxID != "" {
		if !s.desktopAuth.complete(tx.DesktopTxID, sess) {
			return s.message(c, fiber.StatusBadRequest, "Sign-in could not be completed", "This sign-in request is no longer valid. Return to the Masih Awam Workspace desktop window and try again.")
		}
		return s.message(c, fiber.StatusOK, "Signed in", "You can close this browser tab and return to the Masih Awam Workspace desktop window.")
	}

	if _, err := s.setSSOSessionCookie(c, sess); err != nil {
		return s.ssoAuthFailure(c, "", "callback_failed")
	}
	return c.Redirect(oidcclient.SafeReturnTo(tx.ReturnTo), fiber.StatusSeeOther)
}

func (s *server) ssoAuthFailure(c *fiber.Ctx, desktopTxID, code string) error {
	if desktopTxID != "" {
		s.desktopAuth.fail(desktopTxID, code)
		return s.message(c, fiber.StatusOK, "Sign-in not completed", "Return to the Masih Awam Workspace desktop window and try again.")
	}
	return c.Redirect("/login?auth_error="+url.QueryEscape(code), fiber.StatusSeeOther)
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
	s.desktopAuthTxMu.Lock()
	defer s.desktopAuthTxMu.Unlock()
	desktopCreds, hasDesktopInstance := s.desktopInstance(c)
	sess, hasSSOSession := s.readSSOSession(c)
	desktopSession := hasSSOSession && sess.Desktop != nil
	desktopRequest := hasDesktopInstance || c.Cookies(desktopInstanceCookie) != "" || desktopSession
	sessHash := s.activeSessionHash(c)
	if s.github != nil && sessHash != "" {
		s.github.CancelDeviceFlowsForSession(sessHash)
	}
	instanceID := ""
	if hasDesktopInstance {
		instanceID = desktopCreds.InstanceID
	} else if desktopSession {
		instanceID = sess.Desktop.InstanceID
	}
	if instanceID != "" {
		s.desktopAuth.cancelInstance(instanceID, "")
		s.desktopGitHub.cancelInstance(instanceID)
		s.desktopSessions.revoke(instanceID)
	}
	var idTokenHint string
	if hasSSOSession {
		idTokenHint = sess.IDToken
	}
	if desktopRequest {
		s.clearDesktopInstanceCookie(c)
	}
	s.clearCookie(c, ssoSessionCookie, "/")
	if raw := c.Cookies(sessionCookie); raw != "" {
		_ = s.svc.EndSession(c.UserContext(), raw)
		s.clearCookie(c, sessionCookie, "/")
	}
	if desktopRequest {
		// The desktop WebView ends its local session without redirecting to the
		// provider and never receives an id_token_hint-bearing logout URL.
		return c.JSON(fiber.Map{"desktop": true})
	}
	endSessionURL := s.oidcRP.BuildEndSessionURL(c.UserContext(), idTokenHint)
	return c.JSON(fiber.Map{
		"end_session_url": endSessionURL,
	})
}

func (s *server) readOIDCTransaction(c *fiber.Ctx) (oidcclient.Transaction, bool) {
	raw := c.Cookies(oidcTxCookieName)
	if raw == "" {
		return oidcclient.Transaction{}, false
	}
	plain, err := s.oidcRP.Open(raw)
	if err != nil {
		return oidcclient.Transaction{}, false
	}
	var tx oidcclient.Transaction
	if err := json.Unmarshal(plain, &tx); err != nil {
		return oidcclient.Transaction{}, false
	}
	return tx, true
}

func (s *server) ssoSessionHash(c *fiber.Ctx) string {
	raw := c.Cookies(ssoSessionCookie)
	if raw == "" {
		return ""
	}
	return githubsvc.HashSessionToken(raw)
}

func (s *server) readSSOSession(c *fiber.Ctx) (oidcclient.AuthSession, bool) {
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
	if time.Now().UTC().After(sess.ExpiresAt) || sess.User.Sub == "" {
		return oidcclient.AuthSession{}, false
	}
	return sess, true
}
