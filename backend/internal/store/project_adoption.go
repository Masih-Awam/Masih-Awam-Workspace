package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
)

// AdoptableProjectStore is the minimal store surface needed for explicit legacy
// project ownership adoption (implemented by FileProjectStore and Repo).
type AdoptableProjectStore interface {
	ListProjects(ctx context.Context) ([]domain.Project, error)
	ProjectByID(ctx context.Context, id string) (*domain.Project, error)
	SaveProject(ctx context.Context, p *domain.Project) error
}

// AdoptUnownedProjects explicitly assigns legacy projects with an empty OwnerID to ownerID.
// Already-owned projects are never reassigned. The operation is idempotent and non-destructive:
// existing model data is preserved; only ownerId/owner_id is filled in for unowned projects.
func AdoptUnownedProjects(ctx context.Context, s AdoptableProjectStore, ownerID string, projectIDs []string) (adopted []string, skipped []string, err error) {
	if s == nil {
		return nil, nil, errors.New("project store is not configured")
	}
	ownerID = strings.TrimSpace(ownerID)
	if ownerID == "" {
		return nil, nil, errors.New("owner ID is required")
	}
	projects, err := s.ListProjects(ctx)
	if err != nil {
		return nil, nil, err
	}
	filter := map[string]bool{}
	for _, id := range projectIDs {
		if id = strings.TrimSpace(id); id != "" {
			filter[id] = true
		}
	}
	sort.Slice(projects, func(i, j int) bool { return projects[i].ID < projects[j].ID })
	for i := range projects {
		p := projects[i]
		if len(filter) > 0 && !filter[p.ID] {
			continue
		}
		if strings.TrimSpace(p.OwnerID) != "" {
			skipped = append(skipped, p.ID)
			continue
		}
		doc, parseErr := studio.ParseDocument(p.Data)
		if parseErr != nil {
			return adopted, skipped, fmt.Errorf("project %q has invalid data: %w", p.ID, parseErr)
		}
		doc["ownerId"] = ownerID
		encoded, mErr := json.Marshal(doc)
		if mErr != nil {
			return adopted, skipped, fmt.Errorf("project %q owner update failed: %w", p.ID, mErr)
		}
		p.OwnerID = ownerID
		p.Data = string(encoded)
		if saveErr := s.SaveProject(ctx, &p); saveErr != nil {
			return adopted, skipped, fmt.Errorf("adopt project %q: %w", p.ID, saveErr)
		}
		adopted = append(adopted, p.ID)
	}
	return adopted, skipped, nil
}
