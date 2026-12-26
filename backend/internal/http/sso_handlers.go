package httpapi

import (
	"crypto/subtle"
	"encoding/json"
	"net/url"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"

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
		return c.Redirect("/login?auth_error=invalid_state", fiber.StatusSeeOther)
	}

	// RFC 9700 Mix-Up Defense: verify iss query param if the provider included it.
	if iss := strings.TrimSpace(c.Query("iss")); iss != "" && strings.TrimRight(iss, "/") != s.oidcRP.Config().Issuer {
		return c.Redirect("/login?auth_error=issuer_mismatch", fiber.StatusSeeOther)
	}

	if errCode := strings.TrimSpace(c.Query("error")); errCode != "" {
		return c.Redirect("/login?auth_error="+url.QueryEscape(errCode), fiber.StatusSeeOther)
	}

	code := strings.TrimSpace(c.Query("code"))
	if code == "" {
		return c.Redirect("/login?auth_error=missing_code", fiber.StatusSeeOther)
	}

	sess, err := s.oidcRP.ExchangeAndVerify(c.UserContext(), code, tx.Verifier, tx.Nonce)
	if err != nil {
		return c.Redirect("/login?auth_error=callback_failed", fiber.StatusSeeOther)
	}

	rawSess, err := json.Marshal(sess)
	if err != nil {
		return c.Redirect("/login?auth_error=callback_failed", fiber.StatusSeeOther)
	}
	sealed, err := s.oidcRP.Seal(rawSess)
	if err != nil {
		return c.Redirect("/login?auth_error=callback_failed", fiber.StatusSeeOther)
	}

	c.Cookie(&fiber.Cookie{
		Name:     ssoSessionCookie,
		Value:    sealed,
		Path:     "/",
		MaxAge:   ssoSessionMaxAge,
		HTTPOnly: true,
		Secure:   s.opt.SecureCookies || s.oidcRP.IsHTTPS(),
		SameSite: s.sessionCookieSameSite(),
	})
	return c.Redirect(oidcclient.SafeReturnTo(tx.ReturnTo), fiber.StatusSeeOther)
}

func (s *server) apiLogout(c *fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	c.Set("Pragma", "no-cache")
	if s.github != nil {
		if sessHash := s.activeSessionHash(c); sessHash != "" {
			s.github.CancelDeviceFlowsForSession(sessHash)
		}
	}
	var idTokenHint string
	if sess, ok := s.readSSOSession(c); ok {
		idTokenHint = sess.IDToken
	}
	s.clearCookie(c, ssoSessionCookie, "/")
	if raw := c.Cookies(sessionCookie); raw != "" {
		_ = s.svc.EndSession(c.UserContext(), raw)
		s.clearCookie(c, sessionCookie, "/")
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
