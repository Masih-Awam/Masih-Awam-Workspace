package store

import (
	"context"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
)

// GetGitHubConnection returns the GitHub connection for userID.
func (r *Repo) GetGitHubConnection(ctx context.Context, userID string) (*domain.GitHubConnection, error) {
	var conn domain.GitHubConnection
	if err := r.q(ctx).Where("user_id = ?", userID).First(&conn).Error; err != nil {
		return nil, notFound(err)
	}
	return &conn, nil
}

// UpsertGitHubConnection creates or updates a user's GitHub OAuth connection.
func (r *Repo) UpsertGitHubConnection(ctx context.Context, conn *domain.GitHubConnection) error {
	return r.q(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "user_id"}},
		UpdateAll: true,
	}).Create(conn).Error
}

// RotateGitHubTokens atomically updates the encrypted tokens only if the stored refresh token
// still matches prevEncryptedRefresh (preventing lost-update races across concurrent refreshes).
func (r *Repo) RotateGitHubTokens(ctx context.Context, userID, prevEncryptedRefresh, newEncAccess, newEncRefresh string, accessExp, refreshExp *time.Time, now time.Time) (bool, error) {
	updates := map[string]any{
		"encrypted_access_token":  newEncAccess,
		"encrypted_refresh_token": newEncRefresh,
		"access_token_expires_at": accessExp,
		"status":                  "connected",
		"updated_at":              now,
	}
	if refreshExp != nil {
		updates["refresh_token_expires_at"] = refreshExp
	}
	res := r.q(ctx).Model(&domain.GitHubConnection{}).
		Where("user_id = ? AND encrypted_refresh_token = ?", userID, prevEncryptedRefresh).
		Updates(updates)
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected > 0, nil
}

// UpdateGitHubConnectionStatus updates the connection status (e.g. "expired" or "revoked").
func (r *Repo) UpdateGitHubConnectionStatus(ctx context.Context, userID, status string, now time.Time) error {
	return r.q(ctx).Model(&domain.GitHubConnection{}).
		Where("user_id = ?", userID).
		Updates(map[string]any{"status": status, "updated_at": now}).Error
}

// DeleteGitHubConnection removes the user's GitHub OAuth connection.
func (r *Repo) DeleteGitHubConnection(ctx context.Context, userID string) error {
	return r.q(ctx).Where("user_id = ?", userID).Delete(&domain.GitHubConnection{}).Error
}

// GetGitHubBinding returns the GitHub binding for projectID.
func (r *Repo) GetGitHubBinding(ctx context.Context, projectID string) (*domain.GitHubProjectBinding, error) {
	var b domain.GitHubProjectBinding
	if err := r.q(ctx).Where("project_id = ?", projectID).First(&b).Error; err != nil {
		return nil, notFound(err)
	}
	return &b, nil
}

// UpsertGitHubBinding creates or updates a project's GitHub binding.
func (r *Repo) UpsertGitHubBinding(ctx context.Context, b *domain.GitHubProjectBinding) error {
	return r.q(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "project_id"}},
		UpdateAll: true,
	}).Create(b).Error
}

// DeleteGitHubBinding removes the GitHub binding for projectID.
func (r *Repo) DeleteGitHubBinding(ctx context.Context, projectID string) error {
	return r.q(ctx).Where("project_id = ?", projectID).Delete(&domain.GitHubProjectBinding{}).Error
}

// ListGitHubBindingsByUser lists all project bindings owned by userID.
func (r *Repo) ListGitHubBindingsByUser(ctx context.Context, userID string) ([]domain.GitHubProjectBinding, error) {
	var out []domain.GitHubProjectBinding
	if err := r.q(ctx).Where("user_id = ?", userID).Order("updated_at DESC").Find(&out).Error; err != nil {
		return nil, err
	}
	return out, nil
}

// RecordGitHubAudit appends an audited GitHub operation record.
func (r *Repo) RecordGitHubAudit(ctx context.Context, entry *domain.GitHubOperationAudit) error {
	return r.q(ctx).Create(entry).Error
}

// ListGitHubAudits lists recent GitHub operation audits for a project.
func (r *Repo) ListGitHubAudits(ctx context.Context, projectID string, limit int) ([]domain.GitHubOperationAudit, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	var out []domain.GitHubOperationAudit
	if err := r.q(ctx).Where("project_id = ?", projectID).Order("created_at DESC").Limit(limit).Find(&out).Error; err != nil {
		return nil, err
	}
	return out, nil
}

// Ensure gorm import is used if needed for future transactions.
var _ = gorm.ErrRecordNotFound
