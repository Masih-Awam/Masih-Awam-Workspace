package store

import (
	"context"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
)

func (r *Repo) CreateClient(ctx context.Context, c *domain.Client) error {
	return r.db.WithContext(ctx).Create(c).Error
}
