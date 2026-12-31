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

var errAdoptionAlreadyOwned = errors.New("project already has an owner")

// AdoptableProjectStore is the minimal store surface needed for explicit legacy
// project ownership adoption (implemented by FileProjectStore and Repo).
type AdoptableProjectStore interface {
	ListProjects(ctx context.Context) ([]domain.Project, error)
	ProjectByID(ctx context.Context, id string) (*domain.Project, error)
	SaveProject(ctx context.Context, p *domain.Project) error
}

// atomicAdoptionStore is implemented by stores that can atomically claim one
// unowned project under their project write lock/transaction.
type atomicAdoptionStore interface {
	AdoptUnownedProject(ctx context.Context, projectID, ownerID string) (bool, error)
}

// AdoptUnownedProjects explicitly assigns legacy projects with an empty OwnerID
// to ownerID. Already-owned projects are never reassigned. Callers must pass
// explicit project IDs or confirm bulk adoption via AllowAll. Unknown IDs fail
// before any mutation. Each project is adopted atomically; partial failure never
// reassigns a project that already has an owner.
func AdoptUnownedProjects(ctx context.Context, s AdoptableProjectStore, ownerID string, projectIDs []string, allowAll bool) (adopted []string, skipped []string, err error) {
	if s == nil {
		return nil, nil, errors.New("project store is not configured")
	}
	ownerID = strings.TrimSpace(ownerID)
	if ownerID == "" {
		return nil, nil, errors.New("owner ID is required")
	}
	atomicStore, hasAtomic := s.(atomicAdoptionStore)
	projects, err := s.ListProjects(ctx)
	if err != nil {
		return nil, nil, err
	}
	byID := make(map[string]domain.Project, len(projects))
	for _, p := range projects {
		byID[p.ID] = p
	}
	var ids []string
	seen := map[string]bool{}
	if len(projectIDs) == 0 {
		if !allowAll {
			return nil, nil, errors.New("no project IDs selected; pass --id <id> or explicitly confirm bulk adoption with --all")
		}
		for id := range byID {
			ids = append(ids, id)
		}
		sort.Strings(ids)
	} else {
		for _, raw := range projectIDs {
			id := strings.TrimSpace(raw)
			if id == "" {
				continue
			}
			if seen[id] {
				continue
			}
			seen[id] = true
			if !domain.ValidProjectID(id) {
				return nil, nil, fmt.Errorf("invalid project ID %q", id)
			}
			if _, ok := byID[id]; !ok {
				return nil, nil, fmt.Errorf("unknown project ID %q", id)
			}
			ids = append(ids, id)
		}
		if len(ids) == 0 {
			return nil, nil, errors.New("no project IDs selected")
		}
		sort.Strings(ids)
	}
	for _, id := range ids {
		p := byID[id]
		if strings.TrimSpace(p.OwnerID) != "" {
			skipped = append(skipped, id)
			continue
		}
		var claimed bool
		var claimErr error
		if hasAtomic {
			claimed, claimErr = atomicStore.AdoptUnownedProject(ctx, id, ownerID)
		} else {
			doc, parseErr := parseProjectForAdoption(p, ownerID)
			if parseErr != nil {
				claimErr = parseErr
			} else {
				p.OwnerID = ownerID
				p.Data = doc
				claimErr = s.SaveProject(ctx, &p)
				claimed = claimErr == nil
			}
		}
		if claimErr != nil {
			return adopted, skipped, fmt.Errorf("adopt project %q: %w", id, claimErr)
		}
		if claimed {
			adopted = append(adopted, id)
		} else {
			skipped = append(skipped, id)
		}
	}
	return adopted, skipped, nil
}

func parseProjectForAdoption(p domain.Project, ownerID string) (string, error) {
	doc, err := studio.ParseDocument(p.Data)
	if err != nil {
		return "", err
	}
	doc["ownerId"] = ownerID
	encoded, err := json.Marshal(doc)
	if err != nil {
		return "", err
	}
	return string(encoded), nil
}
