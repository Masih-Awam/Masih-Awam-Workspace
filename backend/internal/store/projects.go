package store

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"gorm.io/gorm"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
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
func (r *Repo) AdoptUnownedProjects(ctx context.Context, ownerID string, projectIDs []string, allowAll bool) ([]string, []string, error) {
	return AdoptUnownedProjects(ctx, r, ownerID, projectIDs, allowAll)
}

// AdoptUnownedProject atomically assigns one legacy unowned project row.
func (r *Repo) AdoptUnownedProject(ctx context.Context, projectID, ownerID string) (bool, error) {
	ownerID = strings.TrimSpace(ownerID)
	if ownerID == "" {
		return false, errors.New("owner ID is required")
	}
	if !domain.ValidProjectID(projectID) {
		return false, domain.ErrInvalidProject
	}
	adopted := false
	err := r.q(ctx).Transaction(func(tx *gorm.DB) error {
		var current domain.Project
		if err := tx.Where("id = ?", projectID).First(&current).Error; err != nil {
			return notFound(err)
		}
		if strings.TrimSpace(current.OwnerID) != "" {
			return errAdoptionAlreadyOwned
		}
		doc, err := studio.ParseDocument(current.Data)
		if err != nil {
			return domain.ErrInvalidProject
		}
		doc["ownerId"] = ownerID
		encoded, err := json.Marshal(doc)
		if err != nil {
			return err
		}
		res := tx.Model(&domain.Project{}).Where("id = ? AND (owner_id IS NULL OR owner_id = '')", projectID).Updates(map[string]any{
			"owner_id": ownerID,
			"data":     string(encoded),
		})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return errAdoptionAlreadyOwned
		}
		adopted = true
		return nil
	})
	if errors.Is(err, errAdoptionAlreadyOwned) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return adopted, nil
}
