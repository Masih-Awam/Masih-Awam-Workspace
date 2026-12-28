package store

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/syncstate"
)

const defaultWatcherInterval = 250 * time.Millisecond

// SourceHeadReader reads the authoritative committed source head for a project.
type SourceHeadReader func(ctx context.Context, projectID string) (revision int64, treeDigest string, exists bool, err error)

type watchedSourceState struct {
	revision   int64
	treeDigest string
	exists     bool
}

// ProjectWatcher polls per-project revision markers on disk for projects with active
// EventBus subscribers and publishes external updates or deletions onto the EventBus.
type ProjectWatcher struct {
	dir            string
	bus            *studio.EventBus
	interval       time.Duration
	sourceHead     SourceHeadReader
	mu             sync.Mutex
	lastSeen       map[string]int64
	lastSource     map[string]watchedSourceState
	lastResources  map[string]map[string]string
	catalogInit    bool
	lastCatalogGen int64
}

// NewProjectWatcher creates a cross-process revision watcher rooted at projectsDir.
// If interval <= 0, it defaults to 250ms.
func NewProjectWatcher(projectsDir string, bus *studio.EventBus, interval time.Duration) *ProjectWatcher {
	if interval <= 0 {
		interval = defaultWatcherInterval
	}
	w := &ProjectWatcher{
		dir:           projectsDir,
		bus:           bus,
		interval:      interval,
		lastSeen:      make(map[string]int64),
		lastSource:    make(map[string]watchedSourceState),
		lastResources: make(map[string]map[string]string),
		catalogInit:   true,
	}
	if marker, ok, err := ReadCatalogMarker(projectsDir); err == nil && ok {
		w.lastCatalogGen = marker.Generation
	}
	return w
}

// SetSourceHeadReader wires an authoritative canonical-source head reader into the watcher.
func (w *ProjectWatcher) SetSourceHeadReader(reader SourceHeadReader) {
	if w == nil {
		return
	}
	w.mu.Lock()
	w.sourceHead = reader
	w.mu.Unlock()
}

// Start runs the polling loop until ctx is canceled.
func (w *ProjectWatcher) Start(ctx context.Context) {
	if w == nil || w.bus == nil || w.dir == "" {
		return
	}
	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			w.PollOnce()
		}
	}
}

// PollOnce checks all currently subscribed projects for external revision bumps or deletions.
func (w *ProjectWatcher) PollOnce() {
	if w == nil || w.bus == nil || w.dir == "" {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()

	subscribed := w.bus.SubscribedProjects()
	active := make(map[string]struct{}, len(subscribed))
	for _, id := range subscribed {
		if !domain.ValidProjectID(id) {
			continue
		}
		active[id] = struct{}{}
		w.checkProject(id)
	}
	for id := range w.lastSeen {
		if _, ok := active[id]; !ok {
			delete(w.lastSeen, id)
		}
	}
	for id := range w.lastSource {
		if _, ok := active[id]; !ok {
			delete(w.lastSource, id)
		}
	}
	for id := range w.lastResources {
		if _, ok := active[id]; !ok {
			delete(w.lastResources, id)
		}
	}
	if w.bus.HasCatalogSubscribers() {
		w.checkCatalog()
	}
}

func (w *ProjectWatcher) checkProject(id string) {
	ver, exists, err := w.readProjectRevision(id)
	if err != nil {
		return
	}

	prev, seen := w.lastSeen[id]
	if !seen {
		if !exists {
			w.lastSeen[id] = -1
		} else {
			busVer := w.bus.LastVersion(id)
			observed := ver
			if busVer > observed {
				observed = busVer
			}
			w.lastSeen[id] = observed
			if busVer < ver {
				w.bus.Publish(studio.ProjectEvent{
					Type:      "project.updated",
					ProjectID: id,
					Version:   ver,
					Source:    "external",
				})
			}
		}
	} else if !exists {
		if prev > 0 {
			w.lastSeen[id] = -1
			delete(w.lastSource, id)
			delete(w.lastResources, id)
			w.bus.Publish(studio.ProjectEvent{
				Type:      "project.deleted",
				ProjectID: id,
				Source:    "external",
			})
		} else {
			delete(w.lastSource, id)
			delete(w.lastResources, id)
		}
	} else if ver > prev {
		w.lastSeen[id] = ver
		if w.bus.LastVersion(id) < ver {
			w.bus.Publish(studio.ProjectEvent{
				Type:      "project.updated",
				ProjectID: id,
				Version:   ver,
				Source:    "external",
			})
		}
	}

	if exists {
		w.checkSource(id)
		w.checkResources(id)
	}
}

func (w *ProjectWatcher) checkResources(id string) {
	current := syncstate.Snapshot(w.dir, id)
	prev, seen := w.lastResources[id]
	if !seen {
		w.lastResources[id] = current
		for _, resource := range syncstate.Resources {
			fingerprint := current[resource]
			if fingerprint != w.bus.LastResourceFingerprint(id, resource) {
				w.publishResource(id, resource, fingerprint)
			}
		}
		return
	}
	for _, resource := range syncstate.Resources {
		fingerprint := current[resource]
		if fingerprint == prev[resource] {
			continue
		}
		if fingerprint == w.bus.LastResourceFingerprint(id, resource) {
			continue
		}
		w.publishResource(id, resource, fingerprint)
	}
	w.lastResources[id] = current
}

func (w *ProjectWatcher) publishResource(id, resource, fingerprint string) {
	w.bus.Publish(studio.ProjectEvent{
		Type:        "resource.updated",
		ProjectID:   id,
		Resource:    resource,
		Fingerprint: fingerprint,
		Source:      "external",
	})
}

func (w *ProjectWatcher) checkSource(id string) {
	reader := w.sourceHead
	if reader == nil {
		return
	}
	rev, digest, srcExists, err := reader(context.Background(), id)
	if err != nil {
		return
	}
	prev, seen := w.lastSource[id]
	if !srcExists {
		if seen && prev.exists {
			prev.exists = false
			prev.revision = rev
			prev.treeDigest = digest
			w.lastSource[id] = prev
		}
		return
	}
	if rev <= 0 {
		return
	}
	if seen && prev.exists && prev.revision == rev && prev.treeDigest == digest {
		return
	}
	w.lastSource[id] = watchedSourceState{revision: rev, treeDigest: digest, exists: true}
	busRev, busDigest := w.bus.LastSourceHead(id)
	if busRev > rev {
		return
	}
	if busRev == rev && busDigest == digest {
		return
	}
	if busRev == rev && busDigest == "" && digest == "" {
		return
	}
	w.bus.Publish(studio.ProjectEvent{
		Type:       "source.updated",
		ProjectID:  id,
		Revision:   rev,
		TreeDigest: digest,
		Source:     "external",
	})
}

func (w *ProjectWatcher) checkCatalog() {
	marker, ok, err := ReadCatalogMarker(w.dir)
	if err != nil {
		return
	}
	if !w.catalogInit {
		w.catalogInit = true
		if ok {
			w.lastCatalogGen = marker.Generation
		}
		return
	}
	if !ok {
		w.lastCatalogGen = 0
		return
	}
	if marker.Generation == w.lastCatalogGen {
		return
	}
	w.lastCatalogGen = marker.Generation
	if w.bus.LastCatalogGeneration() == marker.Generation {
		return
	}
	w.bus.PublishCatalogWithGeneration("external", marker.Generation)
}

func (w *ProjectWatcher) readProjectRevision(id string) (int64, bool, error) {
	projDir := filepath.Join(w.dir, id)
	if info, err := os.Stat(projDir); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return 0, false, nil
		}
		return 0, false, err
	} else if !info.IsDir() {
		return 0, false, nil
	}

	// Fast path: read the small atomic .revision.json marker written on every commit.
	markerPath := filepath.Join(projDir, revisionFileName)
	if data, err := os.ReadFile(markerPath); err == nil {
		var marker revisionMarker
		if json.Unmarshal(data, &marker) == nil && marker.Version > 0 {
			return marker.Version, true, nil
		}
	}

	// Fallback: parse version directly from model.yaml.
	modelPath := filepath.Join(projDir, modelFileName)
	modelBytes, err := os.ReadFile(modelPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return 0, false, nil
		}
		return 0, false, err
	}
	var doc map[string]any
	if err := yaml.Unmarshal(modelBytes, &doc); err != nil || doc == nil {
		return 0, true, err
	}
	return studio.VersionOf(doc), true, nil
}
