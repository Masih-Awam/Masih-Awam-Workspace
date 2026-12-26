package httpapi

import (
	"encoding/base64"
	"errors"
	"net/url"
	"strings"

	"github.com/gofiber/fiber/v2"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/oidc"
)

func (s *server) discovery(c *fiber.Ctx) error {
	c.Set("Cache-Control", "public, max-age=300")
	return c.JSON(s.svc.Discovery())
}

func (s *server) jwks(c *fiber.Ctx) error {
	c.Set("Cache-Control", "public, max-age=300")
	return c.JSON(s.svc.Keys().JWKS())
}

func (s *server) authorize(c *fiber.Ctx) error {
	ctx := c.UserContext()
	req, aerr := s.svc.ParseAuthorize(ctx, func(k string) string { return c.Query(k) })
	if aerr != nil {
		return s.authorizeFailure(c, aerr)
	}
	sess, err := s.svc.SessionFor(ctx, c.Cookies(sessionCookie))
	if errors.Is(err, domain.ErrNotFound) {
		return c.Redirect("/api/v1/auth/login?return_to="+url.QueryEscape(c.OriginalURL()), fiber.StatusFound)
	}
	if err != nil {
		return err
	}
	code, err := s.svc.IssueCode(ctx, req, sess)
	if err != nil {
		return err
	}
	return c.Redirect(withParams(req.RedirectURI, "code", code, "state", req.State, "iss", s.svc.Issuer()), fiber.StatusFound)
}

// authorizeFailure shows the error to the user when the redirect target is untrusted, otherwise bounces it to the client.
func (s *server) authorizeFailure(c *fiber.Ctx, e *oidc.AuthorizeError) error {
	if !e.Redirect {
		return s.message(c, fiber.StatusBadRequest, "Cannot sign in", e.Description)
	}
	return c.Redirect(withParams(e.RedirectURI,
		"error", e.Code, "error_description", e.Description, "state", e.State, "iss", s.svc.Issuer()), fiber.StatusFound)
}

func (s *server) token(c *fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	c.Set("Pragma", "no-cache")
	req := oidc.TokenRequest{
		GrantType:    c.FormValue("grant_type"),
		Code:         c.FormValue("code"),
		RedirectURI:  c.FormValue("redirect_uri"),
		CodeVerifier: c.FormValue("code_verifier"),
		RefreshToken: c.FormValue("refresh_token"),
		ClientID:     c.FormValue("client_id"),
		ClientSecret: c.FormValue("client_secret"),
	}
	if id, secret, ok := basicCredentials(c.Get("Authorization")); ok {
		if req.ClientID != "" && req.ClientID != id {
			return tokenError(c, &oidc.OAuthError{Code: "invalid_request", Description: "client_id does not match the Authorization header.", Status: 400})
		}
		req.ClientID, req.ClientSecret, req.BasicAuth = id, secret, true
	}
	resp, e := s.svc.Token(c.UserContext(), req)
	if e != nil {
		return tokenError(c, e)
	}
	return c.JSON(resp)
}

func tokenError(c *fiber.Ctx, e *oidc.OAuthError) error {
	if e.Status == fiber.StatusUnauthorized {
		c.Set("WWW-Authenticate", `Basic realm="masih-awam", charset="UTF-8"`)
	}
	return c.Status(e.Status).JSON(e)
}

func (s *server) userinfo(c *fiber.Ctx) error {
	h := c.Get("Authorization")
	const prefix = "Bearer "
	if len(h) <= len(prefix) || !strings.EqualFold(h[:len(prefix)], prefix) {
		c.Set("WWW-Authenticate", "Bearer")
		return c.SendStatus(fiber.StatusUnauthorized)
	}
	claims, err := s.svc.UserInfo(c.UserContext(), strings.TrimSpace(h[len(prefix):]))
	if err != nil {
		c.Set("WWW-Authenticate", `Bearer error="invalid_token"`)
		return c.SendStatus(fiber.StatusUnauthorized)
	}
	return c.JSON(claims)
}

func (s *server) logout(c *fiber.Ctx) error {
	ctx := c.UserContext()
	if s.github != nil {
		if sessHash := s.activeSessionHash(c); sessHash != "" {
			s.github.CancelDeviceFlowsForSession(sessHash)
		}
	}
	if err := s.svc.EndSession(ctx, c.Cookies(sessionCookie)); err != nil {
		return err
	}
	s.clearCookie(c, sessionCookie, "/")
	dest := s.svc.ResolveLogout(ctx, c.Query("id_token_hint"), c.Query("client_id"), c.Query("post_logout_redirect_uri"))
	if dest != "" {
		return c.Redirect(withParams(dest, "state", c.Query("state")), fiber.StatusFound)
	}
	return s.message(c, fiber.StatusOK, "Signed out", "You have been signed out of Masih Awam Workspace.")
}

// withParams adds non-empty key/value pairs to a URL's query string.
func withParams(raw string, kv ...string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	q := u.Query()
	for i := 0; i+1 < len(kv); i += 2 {
		if kv[i+1] != "" {
			q.Set(kv[i], kv[i+1])
		}
	}
	u.RawQuery = q.Encode()
	return u.String()
}

// basicCredentials decodes an HTTP Basic header; RFC 6749 §2.3.1 form-encodes both halves first.
func basicCredentials(h string) (id, secret string, ok bool) {
	const prefix = "Basic "
	if len(h) <= len(prefix) || !strings.EqualFold(h[:len(prefix)], prefix) {
		return "", "", false
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(h[len(prefix):]))
	if err != nil {
		return "", "", false
	}
	u, p, found := strings.Cut(string(raw), ":")
	if !found {
		return "", "", false
	}
	id, err1 := url.QueryUnescape(u)
	secret, err2 := url.QueryUnescape(p)
	if err1 != nil || err2 != nil || id == "" {
		return "", "", false
	}
	return id, secret, true
}
