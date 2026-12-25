package store

import (
	"context"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
)

func (r *Repo) CreateClient(ctx context.Context, c *domain.Client) error {
	return r.db.WithContext(ctx).Create(c).Error
}

func (r *Repo) ActiveMCPTokenByUser(ctx context.Context, userID string, now time.Time) (*domain.MCPToken, error) {
	var tok domain.MCPToken
	err := r.q(ctx).
		Where("user_id = ? AND revoked_at IS NULL AND expires_at > ?", userID, now).
		Order("created_at DESC").
		First(&tok).Error
	if err != nil {
		return nil, notFound(err)
	}
	return &tok, nil
}

func (r *Repo) ListActiveMCPTokensByUser(ctx context.Context, userID string, now time.Time) ([]domain.MCPToken, error) {
	var toks []domain.MCPToken
	err := r.q(ctx).
		Where("user_id = ? AND revoked_at IS NULL AND expires_at > ?", userID, now).
		Order("created_at DESC").
		Find(&toks).Error
	if err != nil {
		return nil, err
	}
	return toks, nil
}

func (r *Repo) CreateMCPToken(ctx context.Context, tok *domain.MCPToken) error {
	return r.q(ctx).Create(tok).Error
}

func (r *Repo) MCPTokenByHash(ctx context.Context, hash string) (*domain.MCPToken, error) {
	var tok domain.MCPToken
	if err := r.q(ctx).Where("token_hash = ?", hash).First(&tok).Error; err != nil {
		return nil, notFound(err)
	}
	return &tok, nil
}

func (r *Repo) RevokeUserMCPTokens(ctx context.Context, userID string, now time.Time) (int64, error) {
	res := r.q(ctx).Model(&domain.MCPToken{}).
		Where("user_id = ? AND revoked_at IS NULL", userID).
		Update("revoked_at", now)
	return res.RowsAffected, res.Error
}

func (r *Repo) TouchMCPTokenLastUsed(ctx context.Context, id string, now time.Time) error {
	return r.q(ctx).Model(&domain.MCPToken{}).
		Where("id = ?", id).
		Update("last_used_at", now).Error
}

func (r *Repo) SetMCPTokenExpiresAt(ctx context.Context, hash string, expiresAt time.Time) error {
	return r.q(ctx).Model(&domain.MCPToken{}).
		Where("token_hash = ?", hash).
		Update("expires_at", expiresAt).Error
}
