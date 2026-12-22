package httpapi

import (
	"errors"
	"net/mail"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/security"
)

const maxPasswordLen = security.MaxPasswordLen

type loginView struct {
	CSRF       string
	Next       string
	Error      string
	ClientName string
}

func (s *server) loginPage(c *fiber.Ctx) error {
	if needsSetup, err := s.svc.NeedsSetup(c.UserContext()); err == nil && needsSetup {
		return c.Redirect("/login", fiber.StatusSeeOther)
	}
	return s.renderLogin(c, fiber.StatusOK, safeNext(c.Query("next")), "")
}

func (s *server) loginSubmit(c *fiber.Ctx) error {
	ctx := c.UserContext()
	next := safeNext(c.FormValue("next"))

	cookie, form := c.Cookies(csrfCookie), c.FormValue("csrf")
	if cookie == "" || !security.EqualHashes(security.HashToken(cookie), security.HashToken(form)) {
		return s.renderLogin(c, fiber.StatusForbidden, next, "Your sign-in form expired. Please try again.")
	}

	password := c.FormValue("password")
	if len(password) > maxPasswordLen {
		return s.renderLogin(c, fiber.StatusUnauthorized, next, "Incorrect email or password.")
	}
	user, err := s.svc.Authenticate(ctx, c.FormValue("email"), password)
	if errors.Is(err, domain.ErrInvalidCredentials) {
		return s.renderLogin(c, fiber.StatusUnauthorized, next, "Incorrect email or password.")
	}
	if err != nil {
		return err
	}

	if err := s.startSession(c, user.ID); err != nil {
		return err
	}
	s.consumeBootstrapFile()
	s.clearCookie(c, csrfCookie, "/oidc/login")
	if next != "" {
		return c.Redirect(next, fiber.StatusSeeOther)
	}
	return s.message(c, fiber.StatusOK, "Signed in", "You are signed in to Masih Awam Workspace.")
}

// consumeBootstrapFile removes the one-time bootstrap password file after a successful sign-in.
func (s *server) consumeBootstrapFile() {
	if s.opt.AdminBootstrapFile != "" {
		_ = os.Remove(s.opt.AdminBootstrapFile)
	}
}

func (s *server) sessionCookieSameSite() string {
	if s.opt.FrameAncestors != "" && s.opt.SecureCookies {
		return "None"
	}
	return "Lax"
}

// startSession signs the user in by setting the session cookie.
func (s *server) startSession(c *fiber.Ctx, userID string) error {
	raw, expires, err := s.svc.CreateSession(c.UserContext(), userID)
	if err != nil {
		return err
	}
	c.Cookie(&fiber.Cookie{
		Name: sessionCookie, Value: raw, Path: "/", Expires: expires,
		HTTPOnly: true, Secure: s.opt.SecureCookies, SameSite: s.sessionCookieSameSite(),
	})
	return nil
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

// apiLogin is the Workspace's own sign-in: it checks the password and sets the HttpOnly session cookie.
// The app never sees a token. Other apps that use this server as SSO go through /oidc/authorize instead.
func (s *server) apiLogin(c *fiber.Ctx) error {
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := c.BodyParser(&body); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid body")
	}
	invalid := func() error {
		return writeProblem(c, fiber.StatusUnauthorized, "invalid_credentials", "Incorrect email or password.")
	}
	if len(body.Password) > maxPasswordLen {
		return invalid()
	}
	user, err := s.svc.Authenticate(c.UserContext(), body.Email, body.Password)
	if errors.Is(err, domain.ErrInvalidCredentials) {
		return invalid()
	}
	if err != nil {
		return err
	}
	if err := s.startSession(c, user.ID); err != nil {
		return err
	}
	s.consumeBootstrapFile()
	return c.SendStatus(fiber.StatusNoContent)
}

func validSetupEmail(raw string) (string, bool) {
	trimmed := strings.ToLower(strings.TrimSpace(raw))
	if trimmed == "" || len(trimmed) > 255 || strings.ContainsAny(trimmed, " \t\r\n<>") {
		return "", false
	}
	addr, err := mail.ParseAddress(trimmed)
	if err != nil || addr.Address != trimmed {
		return "", false
	}
	at := strings.IndexByte(trimmed, '@')
	if at <= 0 || at == len(trimmed)-1 {
		return "", false
	}
	domainPart := trimmed[at+1:]
	if !strings.Contains(domainPart, ".") || strings.HasPrefix(domainPart, ".") || strings.HasSuffix(domainPart, ".") || strings.Contains(domainPart, "..") {
		return "", false
	}
	return trimmed, true
}

// apiAuthStatus reports whether initial administrator setup is still pending (0 users in DB).
func (s *server) apiAuthStatus(c *fiber.Ctx) error {
	needsSetup, err := s.svc.NeedsSetup(c.UserContext())
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"setupRequired": needsSetup})
}

// apiCheckEmail reports whether initial administrator setup is required before asking for a password.
// Once at least one user exists, it always returns setupRequired=false without revealing registered emails.
func (s *server) apiCheckEmail(c *fiber.Ctx) error {
	var body struct {
		Email string `json:"email"`
	}
	if err := c.BodyParser(&body); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid body")
	}
	email, ok := validSetupEmail(body.Email)
	if !ok {
		return writeValidationProblem(c, "validation_error", "Enter a valid email address.", []ValidationError{
			{Pointer: "/email", Detail: "Enter a valid email address.", Code: "invalid_email"},
		})
	}
	needsSetup, err := s.svc.NeedsSetup(c.UserContext())
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"email": email, "setupRequired": needsSetup})
}

// apiSetup completes first-install onboarding by creating the initial administrator account with
// the user's chosen email and confirmed password, then opens an HttpOnly session cookie.
func (s *server) apiSetup(c *fiber.Ctx) error {
	var body struct {
		Email           string `json:"email"`
		Password        string `json:"password"`
		ConfirmPassword string `json:"confirmPassword"`
	}
	if err := c.BodyParser(&body); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid body")
	}
	var errs []ValidationError
	email, ok := validSetupEmail(body.Email)
	if !ok {
		errs = append(errs, ValidationError{Pointer: "/email", Detail: "Enter a valid email address.", Code: "invalid_email"})
	}
	if err := security.ValidateAdminPassword(body.Password); err != nil {
		errs = append(errs, ValidationError{Pointer: "/password", Detail: err.Error(), Code: "invalid_password"})
	}
	if body.ConfirmPassword == "" {
		errs = append(errs, ValidationError{Pointer: "/confirmPassword", Detail: "Confirm your password.", Code: "confirm_password_required"})
	} else if body.Password != body.ConfirmPassword {
		errs = append(errs, ValidationError{Pointer: "/confirmPassword", Detail: "Passwords do not match.", Code: "password_mismatch"})
	}
	if len(errs) > 0 {
		return writeValidationProblem(c, "validation_error", errs[0].Detail, errs)
	}
	user, err := s.svc.SetupAdmin(c.UserContext(), email, body.Password)
	if errors.Is(err, domain.ErrConflict) {
		return writeProblem(c, fiber.StatusConflict, "already_configured", "An administrator account has already been configured.")
	}
	if err != nil {
		return err
	}
	if err := s.startSession(c, user.ID); err != nil {
		return err
	}
	s.consumeBootstrapFile()
	return c.SendStatus(fiber.StatusNoContent)
}

// apiChangePassword verifies the signed-in user's current password, updates the password hash,
// revokes existing sessions, and rotates the current browser session cookie.
func (s *server) apiChangePassword(c *fiber.Ctx) error {
	user, err := s.currentUser(c)
	if errors.Is(err, domain.ErrNotFound) {
		return writeProblem(c, fiber.StatusUnauthorized, "unauthenticated", "Sign in to continue.")
	}
	if err != nil {
		return err
	}
	var body struct {
		CurrentPassword string `json:"currentPassword"`
		NewPassword     string `json:"newPassword"`
		ConfirmPassword string `json:"confirmPassword"`
	}
	if err := c.BodyParser(&body); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid body")
	}
	var errs []ValidationError
	if body.CurrentPassword == "" {
		errs = append(errs, ValidationError{Pointer: "/currentPassword", Detail: "Enter your current password.", Code: "current_password_required"})
	}
	if err := security.ValidateAdminPassword(body.NewPassword); err != nil {
		errs = append(errs, ValidationError{Pointer: "/newPassword", Detail: err.Error(), Code: "invalid_password"})
	} else if body.CurrentPassword != "" && body.NewPassword == body.CurrentPassword {
		errs = append(errs, ValidationError{Pointer: "/newPassword", Detail: "New password must be different from your current password.", Code: "password_unchanged"})
	}
	if body.ConfirmPassword == "" {
		errs = append(errs, ValidationError{Pointer: "/confirmPassword", Detail: "Confirm your new password.", Code: "confirm_password_required"})
	} else if body.NewPassword != body.ConfirmPassword {
		errs = append(errs, ValidationError{Pointer: "/confirmPassword", Detail: "Passwords do not match.", Code: "password_mismatch"})
	}
	if len(errs) > 0 {
		return writeValidationProblem(c, "validation_error", errs[0].Detail, errs)
	}
	if err := s.svc.ChangePassword(c.UserContext(), user.ID, body.CurrentPassword, body.NewPassword); err != nil {
		if errors.Is(err, domain.ErrInvalidCredentials) {
			return writeProblem(c, fiber.StatusUnauthorized, "invalid_credentials", "Current password is incorrect.")
		}
		return err
	}
	if err := s.startSession(c, user.ID); err != nil {
		return err
	}
	return c.SendStatus(fiber.StatusNoContent)
}

// currentUser resolves the session cookie to its user, or domain.ErrNotFound when there is no live session.
func (s *server) currentUser(c *fiber.Ctx) (*domain.User, error) {
	ctx := c.UserContext()
	sess, err := s.svc.SessionFor(ctx, c.Cookies(sessionCookie))
	if err != nil {
		return nil, err
	}
	return s.svc.UserByID(ctx, sess.UserID)
}

// apiMe tells the app who the session cookie belongs to. It is how the app learns it is signed in.
func (s *server) apiMe(c *fiber.Ctx) error {
	user, err := s.currentUser(c)
	if errors.Is(err, domain.ErrNotFound) {
		return writeProblem(c, fiber.StatusUnauthorized, "unauthenticated", "Sign in to continue.")
	}
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"email": user.Email, "name": user.Name})
}

// apiLogout destroys the session on the server, then clears the cookie. It is safe to call twice.
func (s *server) apiLogout(c *fiber.Ctx) error {
	if err := s.svc.EndSession(c.UserContext(), c.Cookies(sessionCookie)); err != nil {
		return err
	}
	s.clearCookie(c, sessionCookie, "/")
	return c.SendStatus(fiber.StatusNoContent)
}

func (s *server) renderLogin(c *fiber.Ctx, status int, next, errMsg string) error {
	token, err := security.RandomToken(24)
	if err != nil {
		return err
	}
	c.Cookie(&fiber.Cookie{
		Name: csrfCookie, Value: token, Path: "/oidc/login", Expires: time.Now().Add(15 * time.Minute),
		HTTPOnly: true, Secure: s.opt.SecureCookies, SameSite: "Lax",
	})
	view := loginView{CSRF: token, Next: next, Error: errMsg}
	if next != "" {
		if u, err := url.Parse(next); err == nil {
			view.ClientName = s.svc.ClientName(c.UserContext(), u.Query().Get("client_id"))
		}
	}
	return s.render(c, status, "login.html", view)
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
	if name == sessionCookie {
		sameSite = s.sessionCookieSameSite()
	}
	c.Cookie(&fiber.Cookie{
		Name: name, Value: "", Path: path, Expires: time.Unix(0, 0),
		HTTPOnly: true, Secure: s.opt.SecureCookies, SameSite: sameSite,
	})
}

// safeNext only lets a login continue to our own /oidc/authorize, so the form cannot become an open redirect.
func safeNext(raw string) string {
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "" || u.Host != "" || u.User != nil || u.Path != "/oidc/authorize" {
		return ""
	}
	return u.RequestURI()
}
