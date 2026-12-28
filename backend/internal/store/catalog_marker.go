package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

const catalogMarkerFileName = ".catalog.json"

// CatalogMarker is a lightweight, durable generation marker for the shared projects catalog.
type CatalogMarker struct {
	Generation int64  `json:"generation"`
	UpdatedAt  string `json:"updatedAt,omitempty"`
}

func catalogMarkerPath(projectsDir string) string {
	return filepath.Join(projectsDir, catalogMarkerFileName)
}

// writeCatalogMarker atomically advances the catalog generation after a successful project write.
// It serializes generation updates across processes with the projects root lock file and never
// scans project directories.
func writeCatalogMarker(projectsDir string) error {
	if projectsDir == "" {
		return nil
	}
	if err := os.MkdirAll(projectsDir, 0o750); err != nil {
		return err
	}
	return withFileLock(projectsDir, true, func() error {
		gen := int64(0)
		if existing, ok, err := ReadCatalogMarker(projectsDir); err == nil && ok {
			gen = existing.Generation
		}
		marker := CatalogMarker{
			Generation: gen + 1,
			UpdatedAt:  time.Now().UTC().Format("2006-01-02T15:04:05.000Z"),
		}
		raw, err := json.Marshal(marker)
		if err != nil {
			return err
		}
		return writeAtomic(catalogMarkerPath(projectsDir), append(raw, '\n'))
	})
}

// ReadCatalogMarker reads the durable catalog marker from projectsDir.
func ReadCatalogMarker(projectsDir string) (CatalogMarker, bool, error) {
	if projectsDir == "" {
		return CatalogMarker{}, false, nil
	}
	raw, err := os.ReadFile(catalogMarkerPath(projectsDir))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return CatalogMarker{}, false, nil
		}
		return CatalogMarker{}, false, err
	}
	var marker CatalogMarker
	if err := json.Unmarshal(raw, &marker); err != nil {
		return CatalogMarker{}, false, fmt.Errorf("parse catalog marker: %w", err)
	}
	if marker.Generation < 0 {
		return CatalogMarker{}, false, fmt.Errorf("invalid catalog marker generation %d", marker.Generation)
	}
	return marker, true, nil
}
