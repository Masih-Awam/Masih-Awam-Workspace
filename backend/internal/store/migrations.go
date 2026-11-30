package store

import (
	"context"
	"time"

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
