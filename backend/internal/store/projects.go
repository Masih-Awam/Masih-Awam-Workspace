package store

import (
	"context"

	"gorm.io/gorm"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
)

func (r *Repo) ListProjects(ctx context.Context) ([]domain.Project, error) {
	var items []domain.Project
	err := r.q(ctx).Order("updated_at DESC").Find(&items).Error
	return items, err
}

func (r *Repo) ProjectByID(ctx context.Context, id string) (*domain.Project, error) {
	var p domain.Project
	if err := r.q(ctx).Where("id = ?", id).First(&p).Error; err != nil {
		return nil, notFound(err)
	}
	return &p, nil
}

func (r *Repo) CreateProject(ctx context.Context, p *domain.Project) error {
	return r.q(ctx).Transaction(func(tx *gorm.DB) error {
		var count int64
		if err := tx.Model(&domain.Project{}).Where("id = ?", p.ID).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return domain.ErrConflict
		}
		return tx.Create(p).Error
	})
}

func (r *Repo) SaveProject(ctx context.Context, p *domain.Project) error {
	res := r.q(ctx).Model(&domain.Project{}).Where("id = ?", p.ID).Updates(map[string]any{
		"name":           p.Name,
		"kind":           p.Kind,
		"stack_id":       p.StackID,
		"authoring_mode": domain.NormalizeAuthoringMode(p.AuthoringMode),
		"owner_id":       p.OwnerID,
		"data":           p.Data,
		"updated_at":     p.UpdatedAt,
	})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *Repo) DeleteProject(ctx context.Context, id string) error {
	res := r.q(ctx).Where("id = ?", id).Delete(&domain.Project{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// AdoptUnownedProjects explicitly assigns legacy unowned projects to ownerID.
func (r *Repo) AdoptUnownedProjects(ctx context.Context, ownerID string, projectIDs []string) ([]string, []string, error) {
	return AdoptUnownedProjects(ctx, r, ownerID, projectIDs)
}
