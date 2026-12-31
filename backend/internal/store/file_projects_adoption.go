package store

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
)

// AdoptUnownedProject atomically assigns one legacy unowned project under its
// project lock. Already-owned projects are never reassigned.
func (s *FileProjectStore) AdoptUnownedProject(ctx context.Context, projectID, ownerID string) (bool, error) {
	ownerID = strings.TrimSpace(ownerID)
	if ownerID == "" {
		return false, errors.New("owner ID is required")
	}
	if !domain.ValidProjectID(projectID) {
		return false, domain.ErrInvalidProject
	}
	adopted := false
	_, _, err := s.MutateProject(ctx, projectID, nil, func(current domain.Project) (domain.Project, error) {
		if strings.TrimSpace(current.OwnerID) != "" {
			return current, errAdoptionAlreadyOwned
		}
		doc, err := studio.ParseDocument(current.Data)
		if err != nil {
			return current, domain.ErrInvalidProject
		}
		doc["ownerId"] = ownerID
		encoded, err := json.Marshal(doc)
		if err != nil {
			return current, err
		}
		current.OwnerID = ownerID
		current.Data = string(encoded)
		adopted = true
		return current, nil
	})
	if errors.Is(err, errAdoptionAlreadyOwned) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return adopted, nil
}
