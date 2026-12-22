package oidc

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/security"
)

// Authenticate checks an email and password. Every failure looks the same and takes the same time.
func (s *Service) Authenticate(ctx context.Context, email, password string) (*domain.User, error) {
	user, err := s.repo.UserByEmail(ctx, strings.ToLower(strings.TrimSpace(email)))
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			security.BurnPasswordCheck(password)
			return nil, domain.ErrInvalidCredentials
		}
		return nil, err
	}
	if !security.VerifyPassword(user.PasswordHash, password) {
		return nil, domain.ErrInvalidCredentials
	}
	return user, nil
}

// CreateSession starts a login session and returns the raw cookie value and its expiry.
func (s *Service) CreateSession(ctx context.Context, userID string) (string, time.Time, error) {
	raw, err := security.RandomToken(32)
	if err != nil {
		return "", time.Time{}, err
	}
	now := s.opt.Now()
	sess := &domain.Session{IDHash: security.HashToken(raw), UserID: userID, CreatedAt: now, ExpiresAt: now.Add(s.opt.SessionTTL)}
	if err := s.repo.CreateSession(ctx, sess); err != nil {
		return "", time.Time{}, err
	}
	return raw, sess.ExpiresAt, nil
}

// SessionFor resolves a cookie value to a live session, or domain.ErrNotFound.
func (s *Service) SessionFor(ctx context.Context, raw string) (*domain.Session, error) {
	if raw == "" {
		return nil, domain.ErrNotFound
	}
	sess, err := s.repo.SessionByHash(ctx, security.HashToken(raw))
	if err != nil {
		return nil, err
	}
	if s.opt.Now().After(sess.ExpiresAt) {
		_ = s.repo.DeleteSession(ctx, sess.IDHash)
		return nil, domain.ErrNotFound
	}
	return sess, nil
}

// EndSession destroys the session behind a cookie value. Unknown values are ignored.
func (s *Service) EndSession(ctx context.Context, raw string) error {
	if raw == "" {
		return nil
	}
	return s.repo.DeleteSession(ctx, security.HashToken(raw))
}

// ClientName is the display name shown on the login page, or "" for an unknown client.
func (s *Service) ClientName(ctx context.Context, clientID string) string {
	if clientID == "" {
		return ""
	}
	c, err := s.repo.ClientByID(ctx, clientID)
	if err != nil {
		return ""
	}
	return c.Name
}

// UserByID loads the user a session belongs to.
func (s *Service) UserByID(ctx context.Context, id string) (*domain.User, error) {
	return s.repo.UserByID(ctx, id)
}

// NeedsSetup reports whether initial administrator setup is still required (zero users exist).
func (s *Service) NeedsSetup(ctx context.Context) (bool, error) {
	n, err := s.repo.CountUsers(ctx)
	if err != nil {
		return false, err
	}
	return n == 0, nil
}

// SetupAdmin creates the initial administrator account when zero users exist yet.
// Returns domain.ErrConflict if an account has already been configured.
func (s *Service) SetupAdmin(ctx context.Context, email, password string) (*domain.User, error) {
	if err := security.ValidateAdminPassword(password); err != nil {
		return nil, err
	}
	hash, err := security.HashPassword(password)
	if err != nil {
		return nil, err
	}
	u := &domain.User{
		ID:           security.NewID(),
		Email:        strings.ToLower(strings.TrimSpace(email)),
		Name:         "Administrator",
		PasswordHash: hash,
	}
	if err := s.repo.CreateInitialUser(ctx, u); err != nil {
		return nil, err
	}
	return u, nil
}

// ChangePassword verifies currentPassword, validates & hashes newPassword, updates the stored
// password hash, and revokes all existing sessions for userID.
func (s *Service) ChangePassword(ctx context.Context, userID, currentPassword, newPassword string) error {
	user, err := s.repo.UserByID(ctx, userID)
	if err != nil {
		return err
	}
	if !security.VerifyPassword(user.PasswordHash, currentPassword) {
		return domain.ErrInvalidCredentials
	}
	if err := security.ValidateAdminPassword(newPassword); err != nil {
		return err
	}
	hash, err := security.HashPassword(newPassword)
	if err != nil {
		return err
	}
	if err := s.repo.UpdateUserPasswordHash(ctx, user.Email, hash); err != nil {
		return err
	}
	return s.repo.DeleteUserSessions(ctx, user.ID)
}
