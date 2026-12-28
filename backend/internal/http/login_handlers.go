package httpapi

import (
	"errors"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/security"
)

const maxPasswordLen = security.MaxPasswordLen

func (s *server) sessionCookieSameSite() string {
	if s.opt.FrameAncestors != "" && s.opt.SecureCookies {
		return "None"
	}
	return "Lax"
}

// sameOriginJSON guards every state-changing /api request that relies on the session cookie.
// A cross-site <form> can only send form encodings, and CORS is not enabled so a cross-site script cannot send
// JSON either; browsers also tag cross-site requests with Origin and Sec-Fetch-Site, which are refused here.
func (s *server) sameOriginJSON(c *fiber.Ctx) error {
	if origin := c.Get("Origin"); origin != "" && !s.originAllowed(origin) {
		return fiber.NewError(fiber.StatusForbidden, "cross-origin request refused")
	}
	if site := c.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" && site != "none" {
		return fiber.NewError(fiber.StatusForbidden, "cross-site request refused")
	}
	if !strings.HasPrefix(strings.ToLower(c.Get("Content-Type")), "application/json") {
		return fiber.NewError(fiber.StatusUnsupportedMediaType, "json required")
	}
	return c.Next()
}

// currentUser resolves the sealed Nexus SSO session cookie (or an internal OIDC provider session cookie)
// to its user, or domain.ErrNotFound when there is no live session.
func (s *server) currentUser(c *fiber.Ctx) (*domain.User, error) {
	if sess, ok := s.readSSOSession(c); ok {
		user := &domain.User{
			ID:    sess.User.Sub,
			Email: sess.User.Email,
			Name:  sess.User.Name,
		}
		if err := s.validateDesktopSessionUser(c, user.ID); err != nil {
			return nil, err
		}
		return user, nil
	}
	ctx := c.UserContext()
	sess, err := s.svc.SessionFor(ctx, c.Cookies(sessionCookie))
	if err != nil {
		return nil, err
	}
	user, err := s.svc.UserByID(ctx, sess.UserID)
	if err != nil {
		return nil, err
	}
	if err := s.validateDesktopSessionUser(c, user.ID); err != nil {
		return nil, err
	}
	return user, nil
}

// validateDesktopSessionUser ties desktop-cookie authenticated requests to the
// authoritative live generation. Web requests without a desktop cookie keep
// their existing semantics unchanged.
func (s *server) validateDesktopSessionUser(c *fiber.Ctx, userID string) error {
	creds, ok := s.desktopInstance(c)
	if !ok {
		return nil
	}
	sessHash := s.activeSessionHash(c)
	if !s.desktopSessions.isActive(creds.InstanceID, creds.Generation, sessHash, userID) {
		return domain.ErrNotFound
	}
	return nil
}

// apiMe tells the app who the session cookie belongs to. It is how the app learns it is signed in.
func (s *server) apiMe(c *fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	user, err := s.currentUser(c)
	if errors.Is(err, domain.ErrNotFound) {
		return writeProblem(c, fiber.StatusUnauthorized, "unauthenticated", "Sign in to continue.")
	}
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{
		"sub":   user.ID,
		"email": user.Email,
		"name":  user.Name,
	})
}

func (s *server) message(c *fiber.Ctx, status int, title, body string) error {
	return s.render(c, status, "message.html", fiber.Map{"Title": title, "Body": body})
}

func (s *server) render(c *fiber.Ctx, status int, name string, data any) error {
	c.Status(status).Type("html", "utf-8")
	return s.tpl.ExecuteTemplate(c, name, data)
}

func (s *server) clearCookie(c *fiber.Ctx, name, path string) {
	sameSite := "Lax"
	if name == sessionCookie || name == ssoSessionCookie {
		sameSite = s.sessionCookieSameSite()
	}
	c.Cookie(&fiber.Cookie{
		Name: name, Value: "", Path: path, Expires: time.Unix(0, 0),
		HTTPOnly: true, Secure: s.opt.SecureCookies, SameSite: sameSite,
	})
}
