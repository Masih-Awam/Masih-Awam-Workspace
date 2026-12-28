package studio

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	eventSubscriberBuffer = 32
	maxEventChangedPaths  = 64
	maxEventChangedPath   = 512
)

var eventEpochFallback atomic.Uint64

// ProjectEvent is emitted whenever a project or its canonical source is created, mutated, or deleted via HTTP or MCP.
type ProjectEvent struct {
	Type         string            `json:"type"` // "project.updated" | "project.deleted" | "source.updated" | "resource.updated" | "catalog.updated" | "connected" | "resync_required" | "heads"
	ProjectID    string            `json:"projectId"`
	Version      int64             `json:"version,omitempty"`
	Revision     int64             `json:"revision,omitempty"`
	ChangedPaths []string          `json:"changedPaths,omitempty"`
	Source       string            `json:"source"` // "http" | "mcp" | "external"
	Timestamp    string            `json:"timestamp"`
	Cursor       string            `json:"cursor,omitempty"`
	Epoch        string            `json:"epoch,omitempty"`
	Resource     string            `json:"resource,omitempty"`
	Fingerprint  string            `json:"fingerprint,omitempty"`
	Resources    map[string]string `json:"resources,omitempty"`
	TreeDigest   string            `json:"treeDigest,omitempty"`
	Generation   int64             `json:"generation,omitempty"`
	Reset        bool              `json:"reset,omitempty"`
	Reason       string            `json:"reason,omitempty"`
}

type sourceHeadState struct {
	revision   int64
	treeDigest string
}

// EventBus broadcasts ProjectEvents to per-project SSE subscribers in memory.
type EventBus struct {
	mu             sync.Mutex
	epoch          string
	eventSeq       uint64
	subSeq         uint64
	subs           map[string]map[uint64]chan ProjectEvent
	catalogSubs    map[uint64]chan ProjectEvent
	lastVersions   map[string]int64
	lastSources    map[string]sourceHeadState
	lastResources  map[string]map[string]string
	lastCatalogGen int64
}

// NewEventBus creates an empty thread-safe EventBus.
func NewEventBus() *EventBus {
	return &EventBus{
		epoch:         newEventEpoch(),
		subs:          make(map[string]map[uint64]chan ProjectEvent),
		catalogSubs:   make(map[uint64]chan ProjectEvent),
		lastVersions:  make(map[string]int64),
		lastSources:   make(map[string]sourceHeadState),
		lastResources: make(map[string]map[string]string),
	}
}

func newEventEpoch() string {
	var raw [8]byte
	if _, err := rand.Read(raw[:]); err == nil {
		return hex.EncodeToString(raw[:])
	}
	return fmt.Sprintf("%x-%x", time.Now().UnixNano(), eventEpochFallback.Add(1))
}

func (b *EventBus) ensureEpochLocked() {
	if b.epoch == "" {
		b.epoch = newEventEpoch()
	}
}

// ParseCursor parses an "epoch:seq" event cursor.
func ParseCursor(cursor string) (epoch string, seq uint64, ok bool) {
	epoch, rawSeq, found := strings.Cut(strings.TrimSpace(cursor), ":")
	if !found || epoch == "" || rawSeq == "" {
		return "", 0, false
	}
	parsed, err := strconv.ParseUint(rawSeq, 10, 64)
	if err != nil {
		return "", 0, false
	}
	return epoch, parsed, true
}

func boundChangedPaths(paths []string) []string {
	if len(paths) == 0 {
		return paths
	}
	limit := len(paths)
	if limit > maxEventChangedPaths {
		limit = maxEventChangedPaths
	}
	out := make([]string, limit)
	for i := 0; i < limit; i++ {
		p := paths[i]
		if len(p) > maxEventChangedPath {
			p = p[:maxEventChangedPath]
		}
		out[i] = p
	}
	return out
}

// Subscribe registers a buffered listener for projectID and returns an unsubscribe function.
func (b *EventBus) Subscribe(projectID string) (<-chan ProjectEvent, func()) {
	if b == nil {
		ch := make(chan ProjectEvent)
		close(ch)
		return ch, func() {}
	}
	ch := make(chan ProjectEvent, eventSubscriberBuffer)
	b.mu.Lock()
	b.ensureEpochLocked()
	b.subSeq++
	id := b.subSeq
	if b.subs == nil {
		b.subs = make(map[string]map[uint64]chan ProjectEvent)
	}
	if b.subs[projectID] == nil {
		b.subs[projectID] = make(map[uint64]chan ProjectEvent)
	}
	b.subs[projectID][id] = ch
	b.mu.Unlock()

	var once sync.Once
	cancel := func() {
		once.Do(func() {
			b.mu.Lock()
			if m, ok := b.subs[projectID]; ok {
				if c, exists := m[id]; exists {
					delete(m, id)
					close(c)
				}
				if len(m) == 0 {
					delete(b.subs, projectID)
				}
			}
			b.mu.Unlock()
		})
	}
	return ch, cancel
}

// SubscribeCatalog registers a listener for user-catalog change events.
// Catalog subscribers are tracked separately and are excluded from SubscribedProjects.
func (b *EventBus) SubscribeCatalog() (<-chan ProjectEvent, func()) {
	if b == nil {
		ch := make(chan ProjectEvent)
		close(ch)
		return ch, func() {}
	}
	ch := make(chan ProjectEvent, eventSubscriberBuffer)
	b.mu.Lock()
	b.ensureEpochLocked()
	b.subSeq++
	id := b.subSeq
	if b.catalogSubs == nil {
		b.catalogSubs = make(map[uint64]chan ProjectEvent)
	}
	b.catalogSubs[id] = ch
	b.mu.Unlock()

	var once sync.Once
	cancel := func() {
		once.Do(func() {
			b.mu.Lock()
			if c, exists := b.catalogSubs[id]; exists {
				delete(b.catalogSubs, id)
				close(c)
			}
			b.mu.Unlock()
		})
	}
	return ch, cancel
}

// HasCatalogSubscribers reports whether any catalog stream is currently subscribed.
func (b *EventBus) HasCatalogSubscribers() bool {
	if b == nil {
		return false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.catalogSubs) > 0
}

// SubscribedProjects returns all project IDs that currently have at least one active subscriber.
func (b *EventBus) SubscribedProjects() []string {
	if b == nil {
		return nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	ids := make([]string, 0, len(b.subs))
	for projectID, m := range b.subs {
		if len(m) > 0 {
			ids = append(ids, projectID)
		}
	}
	return ids
}

// LastVersion returns the highest version published for projectID on this bus, or 0 if none.
func (b *EventBus) LastVersion(projectID string) int64 {
	if b == nil {
		return 0
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.lastVersions[projectID]
}

// LastRevision returns the latest source revision published for projectID on this bus, or 0 if none.
func (b *EventBus) LastRevision(projectID string) int64 {
	if b == nil {
		return 0
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.lastSources[projectID].revision
}

// LastSourceHead returns the latest source revision and tree digest published for projectID.
func (b *EventBus) LastSourceHead(projectID string) (int64, string) {
	if b == nil {
		return 0, ""
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	st := b.lastSources[projectID]
	return st.revision, st.treeDigest
}

// LastResourceFingerprint returns the latest fingerprint published for a project resource.
func (b *EventBus) LastResourceFingerprint(projectID, resource string) string {
	if b == nil {
		return ""
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.lastResources[projectID][resource]
}

// LastResources returns a copy of the latest resource fingerprints published for projectID.
func (b *EventBus) LastResources(projectID string) map[string]string {
	if b == nil {
		return nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	stored := b.lastResources[projectID]
	if stored == nil {
		return nil
	}
	out := make(map[string]string, len(stored))
	for resource, fingerprint := range stored {
		out[resource] = fingerprint
	}
	return out
}

// LastCatalogGeneration returns the latest catalog generation published on this bus.
func (b *EventBus) LastCatalogGeneration() int64 {
	if b == nil {
		return 0
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.lastCatalogGen
}

// CurrentEpoch returns this bus's epoch identifier, stable for the bus lifetime.
func (b *EventBus) CurrentEpoch() string {
	if b == nil {
		return ""
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.ensureEpochLocked()
	return b.epoch
}

// CurrentCursor returns the current global event cursor for this bus.
func (b *EventBus) CurrentCursor() string {
	if b == nil {
		return ""
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.ensureEpochLocked()
	return fmt.Sprintf("%s:%d", b.epoch, b.eventSeq)
}

func (b *EventBus) nextCursorLocked() string {
	b.ensureEpochLocked()
	b.eventSeq++
	return fmt.Sprintf("%s:%d", b.epoch, b.eventSeq)
}

// Close closes all active subscriber channels, unblocking any waiting SSE streams.
func (b *EventBus) Close() {
	if b == nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	for projectID, m := range b.subs {
		for id, ch := range m {
			close(ch)
			delete(m, id)
		}
		delete(b.subs, projectID)
	}
	for id, ch := range b.catalogSubs {
		close(ch)
		delete(b.catalogSubs, id)
	}
}

func (b *EventBus) publishLocked(evt ProjectEvent, catalog bool) {
	evt.Cursor = b.nextCursorLocked()
	evt.Epoch = b.epoch
	if evt.Timestamp == "" {
		evt.Timestamp = time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
	}
	evt.ChangedPaths = boundChangedPaths(evt.ChangedPaths)

	if catalog {
		if evt.Generation > b.lastCatalogGen {
			b.lastCatalogGen = evt.Generation
		}
		for id, ch := range b.catalogSubs {
			select {
			case ch <- evt:
			default:
				delete(b.catalogSubs, id)
				close(ch)
			}
		}
		return
	}

	if evt.ProjectID != "" {
		if b.lastVersions == nil {
			b.lastVersions = make(map[string]int64)
		}
		if b.lastSources == nil {
			b.lastSources = make(map[string]sourceHeadState)
		}
		if b.lastResources == nil {
			b.lastResources = make(map[string]map[string]string)
		}
		switch evt.Type {
		case "project.updated":
			if evt.Version > b.lastVersions[evt.ProjectID] {
				b.lastVersions[evt.ProjectID] = evt.Version
			}
		case "project.deleted":
			delete(b.lastVersions, evt.ProjectID)
			delete(b.lastSources, evt.ProjectID)
			delete(b.lastResources, evt.ProjectID)
		case "resource.updated":
			if evt.Resource != "" {
				stored := b.lastResources[evt.ProjectID]
				if stored == nil {
					stored = make(map[string]string)
					b.lastResources[evt.ProjectID] = stored
				}
				stored[evt.Resource] = evt.Fingerprint
			}
		case "source.updated":
			st := b.lastSources[evt.ProjectID]
			if evt.Revision > st.revision || (evt.Revision == st.revision && evt.TreeDigest != "") {
				st.revision = evt.Revision
				if evt.TreeDigest != "" {
					st.treeDigest = evt.TreeDigest
				}
				b.lastSources[evt.ProjectID] = st
			}
		}
	}
	for id, ch := range b.subs[evt.ProjectID] {
		select {
		case ch <- evt:
		default:
			delete(b.subs[evt.ProjectID], id)
			close(ch)
		}
	}
	if len(b.subs[evt.ProjectID]) == 0 {
		delete(b.subs, evt.ProjectID)
	}
}

// Publish sends evt to all active subscribers of evt.ProjectID without blocking slow consumers.
func (b *EventBus) Publish(evt ProjectEvent) {
	if b == nil {
		return
	}
	if evt.Type == "catalog.updated" {
		evt.ProjectID = ""
		b.mu.Lock()
		defer b.mu.Unlock()
		b.publishLocked(evt, true)
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.publishLocked(evt, false)
}

// PublishCatalog broadcasts a catalog.updated event with no project identifiers.
func (b *EventBus) PublishCatalog(source string) {
	b.PublishCatalogWithGeneration(source, 0)
}

// PublishCatalogWithGeneration broadcasts a catalog.updated event carrying a catalog generation.
func (b *EventBus) PublishCatalogWithGeneration(source string, generation int64) {
	if b == nil {
		return
	}
	if source == "" {
		source = "http"
	}
	evt := ProjectEvent{
		Type:       "catalog.updated",
		Resource:   "catalog",
		Source:     source,
		Timestamp:  time.Now().UTC().Format("2006-01-02T15:04:05.000Z"),
		Generation: generation,
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.publishLocked(evt, true)
}
