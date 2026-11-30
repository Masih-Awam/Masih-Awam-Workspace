package store

import (
	"context"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
)

const maxQueryHistoryPerProject = 200

func (r *Repo) ListQueryHistory(ctx context.Context, projectID string, limit int) ([]domain.QueryHistory, error) {
	if limit <= 0 || limit > maxQueryHistoryPerProject {
		limit = 50
	}
	var items []domain.QueryHistory
	err := r.q(ctx).
		Where("project_id = ?", projectID).
		Order("created_at DESC").
		Limit(limit).
		Find(&items).Error
	return items, err
}

func (r *Repo) CreateQueryHistory(ctx context.Context, entry *domain.QueryHistory) error {
	if err := r.q(ctx).Create(entry).Error; err != nil {
		return err
	}
	// Prune entries older than the newest maxQueryHistoryPerProject per project.
	var staleIDs []string
	err := r.q(ctx).
		Model(&domain.QueryHistory{}).
		Where("project_id = ?", entry.ProjectID).
		Order("created_at DESC").
		Offset(maxQueryHistoryPerProject).
		Pluck("id", &staleIDs).Error
	if err == nil && len(staleIDs) > 0 {
		_ = r.q(ctx).Where("id IN ?", staleIDs).Delete(&domain.QueryHistory{}).Error
	}
	return nil
}

func (r *Repo) DeleteProjectQueryHistory(ctx context.Context, projectID string) error {
	return r.q(ctx).Where("project_id = ?", projectID).Delete(&domain.QueryHistory{}).Error
}
