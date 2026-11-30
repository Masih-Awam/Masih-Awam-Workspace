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
)

const (
	modelFileName  = "model.yaml"
	layoutFileName = "layout.json"
)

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
	mu  sync.RWMutex
	dir string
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
	return &FileProjectStore{dir: trimmed}, nil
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

// ProjectByID loads a single project by id from disk.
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
	modelYAML, layoutJSON, err := splitProjectDocument(p.Data)
	if err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	projDir := filepath.Join(s.dir, p.ID)
	modelPath := filepath.Join(projDir, modelFileName)
	if _, err := os.Stat(modelPath); err == nil {
		return domain.ErrConflict
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}

	if err := os.MkdirAll(projDir, 0o750); err != nil {
		return err
	}
	if err := writeAtomic(filepath.Join(projDir, layoutFileName), layoutJSON); err != nil {
		return err
	}
	return writeAtomic(modelPath, modelYAML)
}

// SaveProject overwrites an existing project's model.yaml and layout.json atomically.
func (s *FileProjectStore) SaveProject(ctx context.Context, p *domain.Project) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if p == nil || !domain.ValidProjectID(p.ID) {
		return domain.ErrInvalidProject
	}
	modelYAML, layoutJSON, err := splitProjectDocument(p.Data)
	if err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	projDir := filepath.Join(s.dir, p.ID)
	modelPath := filepath.Join(projDir, modelFileName)
	if _, err := os.Stat(modelPath); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return domain.ErrNotFound
		}
		return err
	}
	if err := writeAtomic(filepath.Join(projDir, layoutFileName), layoutJSON); err != nil {
		return err
	}
	return writeAtomic(modelPath, modelYAML)
}

// DeleteProject removes a project directory from disk.
func (s *FileProjectStore) DeleteProject(ctx context.Context, id string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !domain.ValidProjectID(id) {
		return domain.ErrInvalidProject
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	projDir := filepath.Join(s.dir, id)
	modelPath := filepath.Join(projDir, modelFileName)
	if _, err := os.Stat(modelPath); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return domain.ErrNotFound
		}
		return err
	}
	return os.RemoveAll(projDir)
}

func (s *FileProjectStore) readProjectLocked(id string) (*domain.Project, error) {
	projDir := filepath.Join(s.dir, id)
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

func writeAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Chmod(0o640); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return os.Rename(tmpName, path)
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
		ID:        str("id"),
		Name:      str("name"),
		Kind:      str("kind"),
		StackID:   str("stackId"),
		Data:      string(encoded),
		UpdatedAt: updatedAt,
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
