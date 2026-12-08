package store

import (
	"context"
	"time"

	"gorm.io/gorm"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
)

func (r *Repo) ListMigrations(ctx context.Context, projectID string) ([]domain.MigrationJournal, error) {
	var items []domain.MigrationJournal
	err := r.q(ctx).Where("project_id = ?", projectID).Order("version DESC").Find(&items).Error
	return items, err
}

func (r *Repo) MigrationByID(ctx context.Context, projectID, id string) (*domain.MigrationJournal, error) {
	var m domain.MigrationJournal
	if err := r.q(ctx).Where("project_id = ? AND id = ?", projectID, id).First(&m).Error; err != nil {
		return nil, notFound(err)
	}
	return &m, nil
}

func (r *Repo) LatestAppliedMigration(ctx context.Context, projectID string) (*domain.MigrationJournal, error) {
	var m domain.MigrationJournal
	if err := r.q(ctx).
		Where("project_id = ? AND status = ?", projectID, domain.MigrationApplied).
		Order("version DESC").
		First(&m).Error; err != nil {
		return nil, notFound(err)
	}
	return &m, nil
}

func (r *Repo) NextMigrationVersion(ctx context.Context, projectID string) (int, error) {
	var m domain.MigrationJournal
	err := r.q(ctx).Where("project_id = ?", projectID).Order("version DESC").First(&m).Error
	if err != nil {
		if notFound(err) == domain.ErrNotFound {
			return 1, nil
		}
		return 0, err
	}
	return m.Version + 1, nil
}

func (r *Repo) CreateMigration(ctx context.Context, m *domain.MigrationJournal) error {
	return r.q(ctx).Create(m).Error
}

// CreatePendingMigration atomically allocates the next per-project version and persists a
// pending migration record before external DDL runs.
func (r *Repo) CreatePendingMigration(ctx context.Context, m *domain.MigrationJournal) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var latest domain.MigrationJournal
		err := tx.Where("project_id = ?", m.ProjectID).Order("version DESC").First(&latest).Error
		if err != nil {
			if notFound(err) != domain.ErrNotFound {
				return err
			}
			m.Version = 1
		} else {
			m.Version = latest.Version + 1
		}
		m.Status = domain.MigrationPending
		return tx.Create(m).Error
	})
}

// LatestPendingMigration returns the newest pending migration record for reconciliation.
func (r *Repo) LatestPendingMigration(ctx context.Context, projectID string) (*domain.MigrationJournal, error) {
	var m domain.MigrationJournal
	if err := r.q(ctx).
		Where("project_id = ? AND status = ?", projectID, domain.MigrationPending).
		Order("version DESC").
		First(&m).Error; err != nil {
		return nil, notFound(err)
	}
	return &m, nil
}

// FinalizeMigration transitions a pending migration record to applied or failed.
func (r *Repo) FinalizeMigration(ctx context.Context, projectID, id, status, summary, stmtsJSON, errMsg string) error {
	updates := map[string]any{
		"status":        status,
		"summary":       summary,
		"error_message": errMsg,
	}
	if stmtsJSON != "" {
		updates["statements_json"] = stmtsJSON
	}
	res := r.q(ctx).Model(&domain.MigrationJournal{}).
		Where("project_id = ? AND id = ? AND status = ?", projectID, id, domain.MigrationPending).
		Updates(updates)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *Repo) MarkMigrationRolledBack(ctx context.Context, projectID, id, by string, at time.Time) error {
	res := r.q(ctx).Model(&domain.MigrationJournal{}).
		Where("project_id = ? AND id = ? AND status = ?", projectID, id, domain.MigrationApplied).
		Updates(map[string]any{
			"status":         domain.MigrationRolledBack,
			"rolled_back_by": by,
			"rolled_back_at": at,
		})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *Repo) DeleteProjectMigrations(ctx context.Context, projectID string) error {
	return r.q(ctx).Where("project_id = ?", projectID).Delete(&domain.MigrationJournal{}).Error
}
