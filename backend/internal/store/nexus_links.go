package store

import (
	"context"
	"errors"

	"gorm.io/gorm"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
)

// NexusLinkByUser returns the user's link to Nexus, or domain.ErrNotFound.
func (r *Repo) NexusLinkByUser(ctx context.Context, userID string) (*domain.NexusLink, error) {
	var l domain.NexusLink
	err := r.q(ctx).First(&l, "user_id = ?", userID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, domain.ErrNotFound
	}
	return &l, err
}

// SaveNexusLink creates or replaces the user's link.
func (r *Repo) SaveNexusLink(ctx context.Context, l *domain.NexusLink) error {
	return r.q(ctx).Save(l).Error
}

// DeleteNexusLink forgets the user's link. Deleting a missing link is not an error.
func (r *Repo) DeleteNexusLink(ctx context.Context, userID string) error {
	return r.q(ctx).Delete(&domain.NexusLink{}, "user_id = ?", userID).Error
}
