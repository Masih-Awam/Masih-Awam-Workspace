package store

import (
	"context"
	"errors"

	"gorm.io/gorm"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
)

// ErrNexusLinkConflict indicates an optimistic concurrency conflict when updating a NexusLink
// whose Version or durable Generation changed concurrently (e.g. via disconnect or OAuth callback).
var ErrNexusLinkConflict = errors.New("nexus link version conflict")

func advanceGenerationTx(tx *gorm.DB, userID string) (int64, error) {
	var gen domain.NexusLinkGeneration
	err := tx.First(&gen, "user_id = ?", userID).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		var existing domain.NexusLink
		base := int64(0)
		if tx.First(&existing, "user_id = ?", userID).Error == nil && existing.Version > base {
			base = existing.Version
		}
		gen = domain.NexusLinkGeneration{UserID: userID, Generation: base + 1}
		if err := tx.Create(&gen).Error; err != nil {
			return 0, err
		}
		return gen.Generation, nil
	case err != nil:
		return 0, err
	default:
		next := gen.Generation + 1
		if err := tx.Model(&domain.NexusLinkGeneration{}).
			Where("user_id = ?", userID).
			Update("generation", next).Error; err != nil {
			return 0, err
		}
		return next, nil
	}
}

// AdvanceNexusLinkGeneration monotonically advances and returns the user's durable link generation.
func (r *Repo) AdvanceNexusLinkGeneration(ctx context.Context, userID string) (int64, error) {
	var next int64
	err := r.q(ctx).Transaction(func(tx *gorm.DB) error {
		var err error
		next, err = advanceGenerationTx(tx, userID)
		return err
	})
	return next, err
}

// NexusLinkByUser returns the user's link to Nexus, or domain.ErrNotFound.
func (r *Repo) NexusLinkByUser(ctx context.Context, userID string) (*domain.NexusLink, error) {
	var l domain.NexusLink
	err := r.q(ctx).First(&l, "user_id = ?", userID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, domain.ErrNotFound
	}
	return &l, err
}

// SaveNexusLink creates or replaces the user's link, monotonically advancing Version across deletions.
func (r *Repo) SaveNexusLink(ctx context.Context, l *domain.NexusLink) error {
	return r.q(ctx).Transaction(func(tx *gorm.DB) error {
		nextGen, err := advanceGenerationTx(tx, l.UserID)
		if err != nil {
			return err
		}
		var existing domain.NexusLink
		if err := tx.First(&existing, "user_id = ?", l.UserID).Error; err == nil && existing.Version >= nextGen {
			nextGen = existing.Version + 1
			if err := tx.Model(&domain.NexusLinkGeneration{}).
				Where("user_id = ?", l.UserID).
				Update("generation", nextGen).Error; err != nil {
				return err
			}
		}
		l.Version = nextGen
		return tx.Save(l).Error
	})
}

// SaveNexusLinkIfGeneration persists l only if the durable generation for l.UserID still equals expectedGen.
// Returns ErrNexusLinkConflict if a disconnect or newer connect happened while the OAuth exchange was in flight.
func (r *Repo) SaveNexusLinkIfGeneration(ctx context.Context, expectedGen int64, l *domain.NexusLink) error {
	return r.q(ctx).Transaction(func(tx *gorm.DB) error {
		var gen domain.NexusLinkGeneration
		err := tx.First(&gen, "user_id = ?", l.UserID).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrNexusLinkConflict
		}
		if err != nil {
			return err
		}
		if gen.Generation != expectedGen {
			return ErrNexusLinkConflict
		}
		nextGen := expectedGen + 1
		res := tx.Model(&domain.NexusLinkGeneration{}).
			Where("user_id = ? AND generation = ?", l.UserID, expectedGen).
			Update("generation", nextGen)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrNexusLinkConflict
		}
		l.Version = nextGen
		return tx.Save(l).Error
	})
}

// CompareAndSwapNexusLink updates an existing NexusLink only if its stored Version matches expectedVersion.
// Returns ErrNexusLinkConflict when another writer updated or deleted the link concurrently.
func (r *Repo) CompareAndSwapNexusLink(ctx context.Context, expectedVersion int64, l *domain.NexusLink) error {
	return r.q(ctx).Transaction(func(tx *gorm.DB) error {
		nextVersion := expectedVersion + 1
		res := tx.Model(&domain.NexusLink{}).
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
		if err := tx.Model(&domain.NexusLinkGeneration{}).
			Where("user_id = ? AND generation < ?", l.UserID, nextVersion).
			Update("generation", nextVersion).Error; err != nil {
			return err
		}
		l.Version = nextVersion
		return nil
	})
}

// DeleteNexusLink forgets the user's link and advances the durable generation so stale callbacks fail CAS.
// Deleting a missing link is not an error.
func (r *Repo) DeleteNexusLink(ctx context.Context, userID string) error {
	return r.q(ctx).Transaction(func(tx *gorm.DB) error {
		if _, err := advanceGenerationTx(tx, userID); err != nil {
			return err
		}
		return tx.Delete(&domain.NexusLink{}, "user_id = ?", userID).Error
	})
}
