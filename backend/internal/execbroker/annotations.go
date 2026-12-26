package execbroker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

const maxAnnotationsPerProject = 100

var ErrAnnotationNotFound = errors.New("annotation not found")

// PreviewAnnotation represents a development-only Agentation UI/media feedback record tied to a source revision.
type PreviewAnnotation struct {
	ID               string     `json:"id"`
	ProjectID        string     `json:"projectId"`
	Revision         int64      `json:"revision"`
	TreeDigest       string     `json:"treeDigest,omitempty"`
	Route            string     `json:"route"`
	Viewport         string     `json:"viewport"` // "desktop" | "tablet" | "mobile"
	Selector         string     `json:"selector"`
	TagName          string     `json:"tagName,omitempty"`
	ElementText      string     `json:"elementText,omitempty"`
	CaptureSource    string     `json:"captureSource"` // "dom_pick" | "manual"
	TimecodeSec      *float64   `json:"timecodeSec,omitempty"`
	Comment          string     `json:"comment"`
	Status           string     `json:"status"` // "open" | "resolved"
	CreatedBy        string     `json:"createdBy"`
	CreatedAt        time.Time  `json:"createdAt"`
	ResolvedBy       string     `json:"resolvedBy,omitempty"`
	ResolvedRevision int64      `json:"resolvedRevision,omitempty"`
	ResolutionNote   string     `json:"resolutionNote,omitempty"`
	ResolvedAt       *time.Time `json:"resolvedAt,omitempty"`
}

// CreateAnnotationRequest creates a revision-bound Agentation annotation.
type CreateAnnotationRequest struct {
	ProjectID     string   `json:"projectId"`
	Revision      int64    `json:"revision"`
	TreeDigest    string   `json:"treeDigest,omitempty"`
	Route         string   `json:"route"`
	Viewport      string   `json:"viewport"`
	Selector      string   `json:"selector"`
	TagName       string   `json:"tagName,omitempty"`
	ElementText   string   `json:"elementText,omitempty"`
	CaptureSource string   `json:"captureSource,omitempty"`
	TimecodeSec   *float64 `json:"timecodeSec,omitempty"`
	Comment       string   `json:"comment"`
}

// UpdateAnnotationRequest resolves or updates an existing annotation.
type UpdateAnnotationRequest struct {
	Status           string `json:"status"`
	ResolvedRevision int64  `json:"resolvedRevision,omitempty"`
	ResolutionNote   string `json:"resolutionNote,omitempty"`
}

// AnnotationStore persists development-only Agentation annotations on disk per project.
type AnnotationStore struct {
	workRoot string
	mu       sync.Mutex
}

// NewAnnotationStore initializes an AnnotationStore rooted at workRoot.
func NewAnnotationStore(workRoot string) *AnnotationStore {
	return &AnnotationStore{workRoot: workRoot}
}

func (s *AnnotationStore) filePath(projectID string) string {
	return filepath.Join(s.workRoot, "annotations", projectID+".json")
}

func (s *AnnotationStore) loadLocked(projectID string) ([]PreviewAnnotation, error) {
	raw, err := os.ReadFile(s.filePath(projectID))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		return nil, nil
	}
	var items []PreviewAnnotation
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, fmt.Errorf("corrupt annotation store: %w", err)
	}
	return items, nil
}

func (s *AnnotationStore) saveLocked(projectID string, items []PreviewAnnotation) error {
	p := s.filePath(projectID)
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(items, "", "  ")
	if err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

// List returns annotations for projectID, optionally filtered by status ("open" | "resolved").
func (s *AnnotationStore) List(ctx context.Context, projectID, status string) ([]PreviewAnnotation, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	items, err := s.loadLocked(projectID)
	if err != nil {
		return nil, err
	}
	want := strings.ToLower(strings.TrimSpace(status))
	out := make([]PreviewAnnotation, 0, len(items))
	for _, it := range items {
		if want == "" || it.Status == want {
			out = append(out, it)
		}
	}
	slices.SortFunc(out, func(a, b PreviewAnnotation) int {
		return b.CreatedAt.Compare(a.CreatedAt)
	})
	return out, nil
}

// Create stores a new open annotation bound to server-verified Revision and context.
func (s *AnnotationStore) Create(ctx context.Context, actorID string, req CreateAnnotationRequest) (PreviewAnnotation, error) {
	if err := ctx.Err(); err != nil {
		return PreviewAnnotation{}, err
	}
	if req.Revision <= 0 {
		return PreviewAnnotation{}, errors.New("server-verified revision is required")
	}
	comment := strings.TrimSpace(req.Comment)
	if comment == "" {
		return PreviewAnnotation{}, errors.New("annotation comment is required")
	}
	if len(comment) > 2000 {
		comment = comment[:2000]
	}
	route := strings.TrimSpace(req.Route)
	if route == "" {
		route = "/"
	}
	if len(route) > 256 {
		route = route[:256]
	}
	vp := strings.ToLower(strings.TrimSpace(req.Viewport))
	if vp != "desktop" && vp != "tablet" && vp != "mobile" {
		vp = "desktop"
	}
	sel := strings.TrimSpace(req.Selector)
	if sel == "" {
		sel = "body"
	}
	if len(sel) > 256 {
		sel = sel[:256]
	}
	elText := strings.TrimSpace(req.ElementText)
	if len(elText) > 256 {
		elText = elText[:256]
	}
	capSrc := strings.ToLower(strings.TrimSpace(req.CaptureSource))
	if capSrc != "dom_pick" {
		capSrc = "manual"
	}
	item := PreviewAnnotation{
		ID:            "ann-" + uuid.NewString()[:10],
		ProjectID:     req.ProjectID,
		Revision:      req.Revision,
		TreeDigest:    strings.TrimSpace(req.TreeDigest),
		Route:         route,
		Viewport:      vp,
		Selector:      sel,
		TagName:       strings.TrimSpace(req.TagName),
		ElementText:   elText,
		CaptureSource: capSrc,
		TimecodeSec:   req.TimecodeSec,
		Comment:       comment,
		Status:        "open",
		CreatedBy:     actorID,
		CreatedAt:     time.Now().UTC(),
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	items, err := s.loadLocked(req.ProjectID)
	if err != nil {
		return PreviewAnnotation{}, err
	}
	items = append(items, item)
	if len(items) > maxAnnotationsPerProject {
		items = items[len(items)-maxAnnotationsPerProject:]
	}
	if err := s.saveLocked(req.ProjectID, items); err != nil {
		return PreviewAnnotation{}, err
	}
	return item, nil
}

// Update transitions an annotation's status; resolving requires non-empty resolutionNote and resolvedRevision >= item.Revision.
func (s *AnnotationStore) Update(ctx context.Context, projectID, annotationID, actorID string, req UpdateAnnotationRequest) (PreviewAnnotation, error) {
	if err := ctx.Err(); err != nil {
		return PreviewAnnotation{}, err
	}
	status := strings.ToLower(strings.TrimSpace(req.Status))
	if status != "open" && status != "resolved" {
		return PreviewAnnotation{}, errors.New("status must be open or resolved")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	items, err := s.loadLocked(projectID)
	if err != nil {
		return PreviewAnnotation{}, err
	}
	now := time.Now().UTC()
	for i := range items {
		if items[i].ID == annotationID {
			if status == "resolved" {
				note := strings.TrimSpace(req.ResolutionNote)
				if note == "" {
					return PreviewAnnotation{}, errors.New("resolutionNote is required when resolving an annotation")
				}
				if req.ResolvedRevision < items[i].Revision || req.ResolvedRevision <= 0 {
					return PreviewAnnotation{}, fmt.Errorf("resolvedRevision (%d) must be >= annotation revision (%d)", req.ResolvedRevision, items[i].Revision)
				}
				items[i].ResolvedBy = actorID
				items[i].ResolvedRevision = req.ResolvedRevision
				items[i].ResolutionNote = note
				items[i].ResolvedAt = &now
			} else {
				items[i].ResolvedBy = ""
				items[i].ResolvedRevision = 0
				items[i].ResolutionNote = ""
				items[i].ResolvedAt = nil
			}
			items[i].Status = status
			if err := s.saveLocked(projectID, items); err != nil {
				return PreviewAnnotation{}, err
			}
			return items[i], nil
		}
	}
	return PreviewAnnotation{}, ErrAnnotationNotFound
}
