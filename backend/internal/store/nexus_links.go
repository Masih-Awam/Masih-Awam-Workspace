package store

import (
	"context"
	"errors"

	"gorm.io/gorm"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
)

// ErrNexusLinkConflict indicates an optimistic concurrency conflict when updating a NexusLink
// whose Version changed concurrently (e.g. via disconnect or OAuth callback).
var ErrNexusLinkConflict = errors.New("nexus link version conflict")

// NexusLinkByUser returns the user's link to Nexus, or domain.ErrNotFound.
func (r *Repo) NexusLinkByUser(ctx context.Context, userID string) (*domain.NexusLink, error) {
	var l domain.NexusLink
	err := r.q(ctx).First(&l, "user_id = ?", userID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, domain.ErrNotFound
	}
	return &l, err
}

// SaveNexusLink creates or replaces the user's link, monotonically advancing Version.
func (r *Repo) SaveNexusLink(ctx context.Context, l *domain.NexusLink) error {
	return r.q(ctx).Transaction(func(tx *gorm.DB) error {
		var existing domain.NexusLink
		err := tx.First(&existing, "user_id = ?", l.UserID).Error
		switch {
		case errors.Is(err, gorm.ErrRecordNotFound):
			l.Version = 1
		case err != nil:
			return err
		default:
			l.Version = existing.Version + 1
		}
		return tx.Save(l).Error
	})
}

// CompareAndSwapNexusLink updates an existing NexusLink only if its stored Version matches expectedVersion.
// Returns ErrNexusLinkConflict when another writer updated or deleted the link concurrently.
func (r *Repo) CompareAndSwapNexusLink(ctx context.Context, expectedVersion int64, l *domain.NexusLink) error {
	nextVersion := expectedVersion + 1
	res := r.q(ctx).Model(&domain.NexusLink{}).
		Where("user_id = ? AND version = ?", l.UserID, expectedVersion).
		Updates(map[string]any{
			"subject":           l.Subject,
			"email":             l.Email,
			"access_sealed":     l.AccessSealed,
			"refresh_sealed":    l.RefreshSealed,
			"access_expires_at": l.AccessExpiresAt,
			"version":           nextVersion,
		})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrNexusLinkConflict
	}
	l.Version = nextVersion
	return nil
}

// DeleteNexusLink forgets the user's link. Deleting a missing link is not an error.
func (r *Repo) DeleteNexusLink(ctx context.Context, userID string) error {
	return r.q(ctx).Delete(&domain.NexusLink{}, "user_id = ?", userID).Error
}
