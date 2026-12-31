package store

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
)

const (
	modelFileName    = "model.yaml"
	layoutFileName   = "layout.json"
	revisionFileName = ".revision.json"
	revisionsDirName = ".revisions"
	maxRetainedRevs  = 5
)

// ErrVersionConflict is returned when an optimistic concurrency revision check fails.
// It aliases studio.ErrVersionConflict so callers can match either sentinel via errors.Is.
var ErrVersionConflict = studio.ErrVersionConflict

// VersionConflictError reports the expected and current revisions when a conditional write fails.
type VersionConflictError struct {
	ProjectID string
	Expected  int64
	Current   int64
}

func (e *VersionConflictError) Error() string {
	return fmt.Sprintf("project %q version conflict: expected %d, current %d", e.ProjectID, e.Expected, e.Current)
}

func (e *VersionConflictError) Unwrap() error {
	return ErrVersionConflict
}

type revisionMarker struct {
	Type         string `json:"type"`
	ProjectID    string `json:"projectId"`
	Version      int64  `json:"version"`
	RevisionDir  string `json:"revisionDir,omitempty"`
	ModelDigest  string `json:"modelDigest,omitempty"`
	LayoutDigest string `json:"layoutDigest,omitempty"`
	Timestamp    string `json:"timestamp"`
}

// ProjectLayout stores pure UI canvas coordinates and diagram routing metadata separately from semantic model.yaml.
type ProjectLayout struct {
	Version  int                                  `json:"version"`
	Flows    map[string]map[string]FlowNodeLayout `json:"flows,omitempty"`
	Diagrams map[string]DiagramLayout             `json:"diagrams,omitempty"`
}

// FlowNodeLayout stores a single flow node's visual canvas position and port flip flag.
type FlowNodeLayout struct {
	X       float64 `json:"x"`
	Y       float64 `json:"y"`
	Flipped bool    `json:"flipped,omitempty"`
}

// DiagramLayout stores an entity diagram's visual positions and orthogonal relationship route offsets.
type DiagramLayout struct {
	Positions          any `json:"positions,omitempty"`
	SchemaPositions    any `json:"schemaPositions,omitempty"`
	RelationshipRoutes any `json:"relationshipRoutes,omitempty"`
}

// FileProjectStore persists each workspace project in its own directory:
// <dir>/<project-id>/model.yaml (semantic IR without canvas coordinates) and
// <dir>/<project-id>/layout.json (canvas coordinates and diagram routing).
type FileProjectStore struct {
	mu     sync.RWMutex
	dir    string
	projMu sync.Mutex
	locks  map[string]*sync.RWMutex
}

// NewFileProjectStore creates a disk-backed ProjectStore under dir.
func NewFileProjectStore(dir string) (*FileProjectStore, error) {
	trimmed := strings.TrimSpace(dir)
	if trimmed == "" {
		return nil, fmt.Errorf("projects directory is required")
	}
	if err := os.MkdirAll(trimmed, 0o750); err != nil {
		return nil, fmt.Errorf("create projects directory %q: %w", trimmed, err)
	}
	return &FileProjectStore{
		dir:   trimmed,
		locks: make(map[string]*sync.RWMutex),
	}, nil
}

func (s *FileProjectStore) projectMutex(id string) *sync.RWMutex {
	s.projMu.Lock()
	defer s.projMu.Unlock()
	if s.locks == nil {
		s.locks = make(map[string]*sync.RWMutex)
	}
	mu := s.locks[id]
	if mu == nil {
		mu = &sync.RWMutex{}
		s.locks[id] = mu
	}
	return mu
}

func (s *FileProjectStore) lockProjectRead(id string) func() {
	mu := s.projectMutex(id)
	mu.RLock()
	return mu.RUnlock
}

func (s *FileProjectStore) lockProjectWrite(id string) func() {
	mu := s.projectMutex(id)
	mu.Lock()
	return mu.Unlock
}

// ListProjects returns all projects on disk ordered by UpdatedAt descending.
func (s *FileProjectStore) ListProjects(ctx context.Context) ([]domain.Project, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()

	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return nil, err
	}
	projects := make([]domain.Project, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		id := entry.Name()
		if !domain.ValidProjectID(id) {
			continue
		}
		p, err := s.readProjectLocked(id)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				continue
			}
			return nil, err
		}
		projects = append(projects, *p)
	}
	sort.Slice(projects, func(i, j int) bool {
		if !projects[i].UpdatedAt.Equal(projects[j].UpdatedAt) {
			return projects[i].UpdatedAt.After(projects[j].UpdatedAt)
		}
		return projects[i].ID < projects[j].ID
	})
	return projects, nil
}

// ProjectByID loads a single project by id from disk under a shared per-project lock.
func (s *FileProjectStore) ProjectByID(ctx context.Context, id string) (*domain.Project, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !domain.ValidProjectID(id) {
		return nil, domain.ErrInvalidProject
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.readProjectLocked(id)
}

// CreateProject writes a new project directory on disk, returning ErrConflict if it already exists.
func (s *FileProjectStore) CreateProject(ctx context.Context, p *domain.Project) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if p == nil || !domain.ValidProjectID(p.ID) {
		return domain.ErrInvalidProject
	}
	doc, err := studio.ParseDocument(p.Data)
	if err != nil {
		return domain.ErrInvalidProject
	}
	if strings.TrimSpace(p.OwnerID) != "" {
		if existing, _ := doc["ownerId"].(string); strings.TrimSpace(existing) == "" {
			doc["ownerId"] = strings.TrimSpace(p.OwnerID)
		}
	}
	initialVer := studio.VersionOf(doc)
	doc["version"] = initialVer
	encoded, err := json.Marshal(doc)
	if err != nil {
		return domain.ErrInvalidProject
	}
	modelYAML, layoutJSON, err := splitProjectDocument(string(encoded))
	if err != nil {
		return err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	unlock := s.lockProjectWrite(p.ID)
	defer unlock()

	projDir := filepath.Join(s.dir, p.ID)
	if err := os.MkdirAll(projDir, 0o750); err != nil {
		return err
	}
	err = withFileLock(projDir, true, func() error {
		modelPath := filepath.Join(projDir, modelFileName)
		if _, err := os.Stat(modelPath); err == nil {
			return domain.ErrConflict
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return commitRevision(projDir, p.ID, initialVer, modelYAML, layoutJSON)
	})
	if err != nil {
		return err
	}
	return writeCatalogMarker(s.dir)
}

// SaveProject overwrites an existing project's model.yaml and layout.json atomically,
// bumping its revision under the per-project exclusive lock.
func (s *FileProjectStore) SaveProject(ctx context.Context, p *domain.Project) error {
	if p == nil {
		return domain.ErrInvalidProject
	}
	updated, _, err := s.SaveProjectWithRevision(ctx, *p, nil)
	if err != nil {
		return err
	}
	p.Data = updated.Data
	return nil
}

// SaveProjectWithRevision atomically validates expectedVersion (when non-nil), increments
// the document version, and writes layout.json, model.yaml, and .revision.json under an
// exclusive per-project lock (in-process RWMutex + cross-process advisory flock).
func (s *FileProjectStore) SaveProjectWithRevision(ctx context.Context, p domain.Project, expectedVersion *int64) (domain.Project, int64, error) {
	if err := ctx.Err(); err != nil {
		return domain.Project{}, 0, err
	}
	if !domain.ValidProjectID(p.ID) {
		return domain.Project{}, 0, domain.ErrInvalidProject
	}
	if _, err := studio.ParseDocument(p.Data); err != nil {
		return domain.Project{}, 0, domain.ErrInvalidProject
	}
	return s.MutateProject(ctx, p.ID, expectedVersion, func(domain.Project) (domain.Project, error) {
		return p, nil
	})
}

// WithProjectsCommitLock executes fn while holding exclusive per-project mutation locks
// (in-process RWMutex + cross-process advisory flock) in sorted ID order across all given
// project IDs, preventing deadlocks and ensuring full snapshot validation + promotion cannot
// interleave with SaveProjectWithRevision or MutateProject on primary or dependency projects.
func (s *FileProjectStore) WithProjectsCommitLock(ctx context.Context, ids []string, fn func(locked map[string]*domain.Project) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	seen := make(map[string]bool, len(ids))
	unique := make([]string, 0, len(ids))
	for _, id := range ids {
		if id == "" || seen[id] {
			continue
		}
		if !domain.ValidProjectID(id) {
			return domain.ErrInvalidProject
		}
		seen[id] = true
		unique = append(unique, id)
	}
	sort.Strings(unique)

	s.mu.RLock()
	defer s.mu.RUnlock()

	unlocks := make([]func(), 0, len(unique))
	for _, id := range unique {
		unlocks = append(unlocks, s.lockProjectWrite(id))
	}
	defer func() {
		for i := len(unlocks) - 1; i >= 0; i-- {
			unlocks[i]()
		}
	}()

	locked := make(map[string]*domain.Project, len(unique))
	var acquireFileLocks func(idx int) error
	acquireFileLocks = func(idx int) error {
		if idx >= len(unique) {
			return fn(locked)
		}
		id := unique[idx]
		projDir := filepath.Join(s.dir, id)
		if _, statErr := os.Stat(projDir); errors.Is(statErr, os.ErrNotExist) {
			locked[id] = nil
			return acquireFileLocks(idx + 1)
		}
		return withFileLock(projDir, false, func() error {
			p, err := s.readProjectUnlocked(id)
			if err != nil {
				if errors.Is(err, os.ErrNotExist) || errors.Is(err, domain.ErrNotFound) {
					locked[id] = nil
					return acquireFileLocks(idx + 1)
				}
				return err
			}
			locked[id] = p
			return acquireFileLocks(idx + 1)
		})
	}
	return acquireFileLocks(0)
}

// MutateProject reads the latest project document under an exclusive per-project lock
// (in-process RWMutex + cross-process advisory flock), verifies expectedVersion when non-nil,
// runs fn, increments the version, and commits layout.json, model.yaml, and .revision.json.
func (s *FileProjectStore) MutateProject(
	ctx context.Context,
	id string,
	expectedVersion *int64,
	fn func(current domain.Project) (domain.Project, error),
) (domain.Project, int64, error) {
	if err := ctx.Err(); err != nil {
		return domain.Project{}, 0, err
	}
	if !domain.ValidProjectID(id) {
		return domain.Project{}, 0, domain.ErrInvalidProject
	}
	if fn == nil {
		return domain.Project{}, 0, domain.ErrInvalidProject
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	unlock := s.lockProjectWrite(id)
	defer unlock()

	var result domain.Project
	var nextVer int64
	projDir := filepath.Join(s.dir, id)
	err := withFileLock(projDir, true, func() error {
		current, err := s.readProjectUnlocked(id)
		if err != nil {
			return err
		}
		currentDoc, err := studio.ParseDocument(current.Data)
		if err != nil {
			return domain.ErrInvalidProject
		}
		currentVer := studio.VersionOf(currentDoc)
		if expectedVersion != nil && *expectedVersion != currentVer {
			return &VersionConflictError{
				ProjectID: id,
				Expected:  *expectedVersion,
				Current:   currentVer,
			}
		}

		next, err := fn(*current)
		if err != nil {
			return err
		}
		if next.ID == "" {
			next.ID = id
		} else if next.ID != id {
			return domain.ErrInvalidProject
		}

		nextDoc, err := studio.ParseDocument(next.Data)
		if err != nil {
			return domain.ErrInvalidProject
		}
		if strings.TrimSpace(next.OwnerID) != "" {
			if existing, _ := nextDoc["ownerId"].(string); strings.TrimSpace(existing) == "" {
				nextDoc["ownerId"] = strings.TrimSpace(next.OwnerID)
			}
		}
		nextVer = currentVer + 1
		nextDoc["version"] = nextVer
		encoded, err := json.Marshal(nextDoc)
		if err != nil {
			return domain.ErrInvalidProject
		}
		next.Data = string(encoded)
		if ms, ok := asFloat64(nextDoc["updatedAt"]); ok && ms > 0 {
			next.UpdatedAt = time.UnixMilli(int64(ms)).UTC()
		}

		modelYAML, layoutJSON, err := splitProjectDocument(next.Data)
		if err != nil {
			return err
		}
		if err := commitRevision(projDir, id, nextVer, modelYAML, layoutJSON); err != nil {
			return err
		}
		result = next
		return nil
	})
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return domain.Project{}, 0, domain.ErrNotFound
		}
		return domain.Project{}, 0, err
	}
	if err := writeCatalogMarker(s.dir); err != nil {
		return domain.Project{}, 0, err
	}
	return result, nextVer, nil
}

// AdoptUnownedProjects explicitly assigns legacy unowned projects to ownerID.
func (s *FileProjectStore) AdoptUnownedProjects(ctx context.Context, ownerID string, projectIDs []string, allowAll bool) ([]string, []string, error) {
	return AdoptUnownedProjects(ctx, s, ownerID, projectIDs, allowAll)
}

// DeleteProject removes a project directory from disk under an exclusive per-project lock.
func (s *FileProjectStore) DeleteProject(ctx context.Context, id string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !domain.ValidProjectID(id) {
		return domain.ErrInvalidProject
	}
	s.mu.RLock()
	defer s.mu.RUnlock()

	unlock := s.lockProjectWrite(id)
	defer unlock()

	projDir := filepath.Join(s.dir, id)
	err := withFileLock(projDir, true, func() error {
		modelPath := filepath.Join(projDir, modelFileName)
		if _, err := os.Stat(modelPath); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return domain.ErrNotFound
			}
			return err
		}
		return os.RemoveAll(projDir)
	})
	if errors.Is(err, os.ErrNotExist) {
		return domain.ErrNotFound
	}
	if err != nil {
		return err
	}
	return writeCatalogMarker(s.dir)
}

func (s *FileProjectStore) readProjectLocked(id string) (*domain.Project, error) {
	unlock := s.lockProjectRead(id)
	defer unlock()

	var p *domain.Project
	projDir := filepath.Join(s.dir, id)
	err := withFileLock(projDir, false, func() error {
		var readErr error
		p, readErr = s.readProjectUnlocked(id)
		return readErr
	})
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	return p, nil
}

func (s *FileProjectStore) readProjectUnlocked(id string) (*domain.Project, error) {
	projDir := filepath.Join(s.dir, id)
	if marker, err := readRevisionMarker(projDir); err == nil && isSafeRevisionDir(marker.RevisionDir) {
		revDir := filepath.Join(projDir, revisionsDirName, marker.RevisionDir)
		modelBytes, mErr := os.ReadFile(filepath.Join(revDir, modelFileName))
		layoutBytes, lErr := os.ReadFile(filepath.Join(revDir, layoutFileName))
		if mErr == nil && lErr == nil &&
			(marker.ModelDigest == "" || sha256HexBytes(modelBytes) == marker.ModelDigest) &&
			(marker.LayoutDigest == "" || sha256HexBytes(layoutBytes) == marker.LayoutDigest) {
			return mergeProjectDocument(modelBytes, layoutBytes)
		}
		// Active revision pointer was damaged: scan .revisions/v* descending for the latest valid coherent revision.
		if recovered, rErr := recoverLatestCoherentRevision(projDir); rErr == nil {
			return recovered, nil
		}
		return nil, domain.ErrInvalidProject
	}
	// If .revision.json exists (even if corrupted/unparseable), never fall through to torn compatibility files.
	if _, revFileErr := os.Stat(filepath.Join(projDir, revisionFileName)); revFileErr == nil {
		if recovered, rErr := recoverLatestCoherentRevision(projDir); rErr == nil {
			return recovered, nil
		}
		return nil, domain.ErrInvalidProject
	}
	modelBytes, err := os.ReadFile(filepath.Join(projDir, modelFileName))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	layoutBytes, err := os.ReadFile(filepath.Join(projDir, layoutFileName))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	return mergeProjectDocument(modelBytes, layoutBytes)
}

func normalizeJSONNumbers(v any) any {
	switch val := v.(type) {
	case json.Number:
		if i, err := val.Int64(); err == nil {
			return i
		}
		if f, err := val.Float64(); err == nil {
			return f
		}
		return val.String()
	case map[string]any:
		for k, item := range val {
			val[k] = normalizeJSONNumbers(item)
		}
		return val
	case []any:
		for i, item := range val {
			val[i] = normalizeJSONNumbers(item)
		}
		return val
	default:
		return v
	}
}

func asFloat64(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case int64:
		return float64(n), true
	case int:
		return float64(n), true
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	default:
		return 0, false
	}
}

// SplitProjectDocument splits a full Studio JSON document into semantic model.yaml and layout.json.
func SplitProjectDocument(rawJSON string) ([]byte, []byte, error) {
	return splitProjectDocument(rawJSON)
}

func splitProjectDocument(rawJSON string) ([]byte, []byte, error) {
	dec := json.NewDecoder(strings.NewReader(rawJSON))
	dec.UseNumber()
	var doc map[string]any
	if err := dec.Decode(&doc); err != nil || doc == nil {
		return nil, nil, domain.ErrInvalidProject
	}
	doc = normalizeJSONNumbers(doc).(map[string]any)

	layout := ProjectLayout{Version: 1}
	if elements, ok := doc["elements"].([]any); ok {
		for _, item := range elements {
			el, ok := item.(map[string]any)
			if !ok {
				continue
			}
			elID, _ := el["id"].(string)
			if elID == "" {
				continue
			}
			if nodes, hasNodes := el["nodes"].([]any); hasNodes {
				nodeMap := make(map[string]FlowNodeLayout)
				for _, nItem := range nodes {
					node, ok := nItem.(map[string]any)
					if !ok {
						continue
					}
					nodeID, _ := node["id"].(string)
					x, hasX := asFloat64(node["x"])
					y, hasY := asFloat64(node["y"])
					flipped, _ := node["flipped"].(bool)
					if nodeID != "" && (hasX || hasY || flipped) {
						nodeMap[nodeID] = FlowNodeLayout{X: x, Y: y, Flipped: flipped}
					}
					delete(node, "x")
					delete(node, "y")
					delete(node, "flipped")
				}
				if len(nodeMap) > 0 {
					if layout.Flows == nil {
						layout.Flows = make(map[string]map[string]FlowNodeLayout)
					}
					layout.Flows[elID] = nodeMap
				}
			}
			if kind, _ := el["kind"].(string); kind == "entityDiagram" {
				pos := el["positions"]
				schemaPos := el["schemaPositions"]
				relRoutes := el["relationshipRoutes"]
				if pos != nil || schemaPos != nil || relRoutes != nil {
					if layout.Diagrams == nil {
						layout.Diagrams = make(map[string]DiagramLayout)
					}
					layout.Diagrams[elID] = DiagramLayout{
						Positions:          pos,
						SchemaPositions:    schemaPos,
						RelationshipRoutes: relRoutes,
					}
				}
				delete(el, "positions")
				delete(el, "schemaPositions")
				delete(el, "relationshipRoutes")
			}
		}
	}

	var yamlBuf bytes.Buffer
	enc := yaml.NewEncoder(&yamlBuf)
	enc.SetIndent(2)
	if err := enc.Encode(doc); err != nil {
		return nil, nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, nil, err
	}

	layoutJSON, err := json.MarshalIndent(layout, "", "  ")
	if err != nil {
		return nil, nil, err
	}
	layoutJSON = append(layoutJSON, '\n')
	return yamlBuf.Bytes(), layoutJSON, nil
}

// MergeProjectDocument reconstructs a domain.Project from semantic model.yaml and layout.json.
func MergeProjectDocument(modelYAML, layoutJSON []byte) (*domain.Project, error) {
	return mergeProjectDocument(modelYAML, layoutJSON)
}

func mergeProjectDocument(modelYAML, layoutJSON []byte) (*domain.Project, error) {
	var doc map[string]any
	if err := yaml.Unmarshal(modelYAML, &doc); err != nil || doc == nil {
		return nil, domain.ErrInvalidProject
	}

	var layout ProjectLayout
	if len(bytes.TrimSpace(layoutJSON)) > 0 {
		if err := json.Unmarshal(layoutJSON, &layout); err != nil {
			return nil, err
		}
	}

	if elements, ok := doc["elements"].([]any); ok {
		for _, item := range elements {
			el, ok := item.(map[string]any)
			if !ok {
				continue
			}
			elID, _ := el["id"].(string)
			if nodes, hasNodes := el["nodes"].([]any); hasNodes {
				nodeMap := layout.Flows[elID]
				for _, nItem := range nodes {
					node, ok := nItem.(map[string]any)
					if !ok {
						continue
					}
					nodeID, _ := node["id"].(string)
					if pos, found := nodeMap[nodeID]; found {
						node["x"] = pos.X
						node["y"] = pos.Y
						if pos.Flipped {
							node["flipped"] = true
						}
					} else {
						if _, hasX := node["x"]; !hasX {
							node["x"] = 0
						}
						if _, hasY := node["y"]; !hasY {
							node["y"] = 0
						}
					}
				}
			}
			if kind, _ := el["kind"].(string); kind == "entityDiagram" {
				if diag, found := layout.Diagrams[elID]; found {
					if diag.Positions != nil {
						el["positions"] = diag.Positions
					} else {
						el["positions"] = map[string]any{}
					}
					if diag.SchemaPositions != nil {
						el["schemaPositions"] = diag.SchemaPositions
					}
					if diag.RelationshipRoutes != nil {
						el["relationshipRoutes"] = diag.RelationshipRoutes
					}
				} else if _, hasPos := el["positions"]; !hasPos {
					el["positions"] = map[string]any{}
				}
			}
		}
	}

	encoded, err := json.Marshal(doc)
	if err != nil {
		return nil, err
	}

	str := func(k string) string {
		v, _ := doc[k].(string)
		return v
	}
	updatedAt := time.Now().UTC()
	if ms, ok := asFloat64(doc["updatedAt"]); ok && ms > 0 {
		updatedAt = time.UnixMilli(int64(ms)).UTC()
	}
	return &domain.Project{
		ID:            str("id"),
		Name:          str("name"),
		Kind:          str("kind"),
		StackID:       str("stackId"),
		AuthoringMode: domain.NormalizeAuthoringMode(str("authoringMode")),
		OwnerID:       str("ownerId"),
		Data:          string(encoded),
		UpdatedAt:     updatedAt,
	}, nil
}

// MigrateProjectsToFiles moves any projects still stored in the database projects table into fileStore
// and removes the migrated rows from the database so SQLite no longer holds large model blobs.
func MigrateProjectsToFiles(
	ctx context.Context,
	dbProjects interface {
		ListProjects(context.Context) ([]domain.Project, error)
		DeleteProject(context.Context, string) error
	},
	fileStore *FileProjectStore,
) (int, error) {
	items, err := dbProjects.ListProjects(ctx)
	if err != nil {
		return 0, err
	}
	migrated := 0
	for i := range items {
		p := items[i]
		if err := fileStore.CreateProject(ctx, &p); err != nil {
			if !errors.Is(err, domain.ErrConflict) {
				return migrated, err
			}
		} else {
			migrated++
		}
		if err := dbProjects.DeleteProject(ctx, p.ID); err != nil && !errors.Is(err, domain.ErrNotFound) {
			return migrated, err
		}
	}
	return migrated, nil
}
