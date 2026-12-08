package store

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/security"
)

// SeedAdmin creates the bootstrap account when no user exists yet. It never touches an existing install,
// so changing ADMIN_PASSWORD later does not silently overwrite anything. When password is empty on a fresh
// install, it generates a unique CSPRNG password and returns it alongside created=true.
func SeedAdmin(ctx context.Context, r *Repo, email, password string) (created bool, generatedPassword string, err error) {
	n, err := r.CountUsers(ctx)
	if err != nil {
		return false, "", err
	}
	if n > 0 {
		return false, "", nil
	}
	if password == "" {
		generatedPassword, err = security.RandomToken(24)
		if err != nil {
			return false, "", fmt.Errorf("generate admin password: %w", err)
		}
		password = generatedPassword
	}
	hash, err := security.HashPassword(password)
	if err != nil {
		return false, "", err
	}
	u := &domain.User{ID: security.NewID(), Email: email, Name: "Administrator", PasswordHash: hash}
	if err := r.CreateUser(ctx, u); err != nil {
		return false, "", fmt.Errorf("seed admin: %w", err)
	}
	return true, generatedPassword, nil
}

// WriteBootstrapPasswordFile persists the one-time generated admin password to a mode-0600 file
// instead of writing plaintext credentials to application logs.
// Ref: OWASP Logging Cheat Sheet — Data to Exclude; OWASP Authentication Cheat Sheet.
func WriteBootstrapPasswordFile(path, password string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("create bootstrap dir: %w", err)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return fmt.Errorf("open bootstrap file: %w", err)
	}
	if err := f.Chmod(0o600); err != nil {
		_ = f.Close()
		return fmt.Errorf("chmod bootstrap file: %w", err)
	}
	if _, err := f.WriteString(password + "\n"); err != nil {
		_ = f.Close()
		return fmt.Errorf("write bootstrap file: %w", err)
	}
	return f.Close()
}

// ResetAdminPassword updates an existing administrator account's password hash (used by
// the -reset-admin-password upgrade path for existing installs migrating off retired defaults).
func ResetAdminPassword(ctx context.Context, r *Repo, email, newPassword string) error {
	hash, err := security.HashPassword(newPassword)
	if err != nil {
		return err
	}
	return r.UpdateUserPasswordHash(ctx, email, hash)
}

// SeedClient registers or updates one extra relying party. An empty secret makes it a public client.
func SeedClient(ctx context.Context, r *Repo, id, name, secret string, redirectURIs, postLogoutURIs []string) error {
	c := &domain.Client{ID: id, Name: name, RedirectURIs: redirectURIs, PostLogoutURIs: postLogoutURIs}
	if secret != "" {
		c.SecretHash = security.HashToken(secret)
	}
	if err := r.UpsertClient(ctx, c); err != nil {
		return fmt.Errorf("seed client %s: %w", id, err)
	}
	return nil
}
