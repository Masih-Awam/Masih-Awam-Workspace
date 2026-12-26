package studio

import (
	"sync"
	"time"
)

// ProjectEvent is emitted whenever a project or its canonical source is created, mutated, or deleted via HTTP or MCP.
type ProjectEvent struct {
	Type         string   `json:"type"` // "project.updated" | "project.deleted" | "source.updated"
	ProjectID    string   `json:"projectId"`
	Version      int64    `json:"version,omitempty"`
	Revision     int64    `json:"revision,omitempty"`
	ChangedPaths []string `json:"changedPaths,omitempty"`
	Source       string   `json:"source"` // "http" | "mcp"
	Timestamp    string   `json:"timestamp"`
}

// EventBus broadcasts ProjectEvents to per-project SSE subscribers in memory.
type EventBus struct {
	mu           sync.RWMutex
	subs         map[string]map[uint64]chan ProjectEvent
	lastVersions map[string]int64
	seq          uint64
}

// NewEventBus creates an empty thread-safe EventBus.
func NewEventBus() *EventBus {
	return &EventBus{
		subs:         make(map[string]map[uint64]chan ProjectEvent),
		lastVersions: make(map[string]int64),
	}
}

// Subscribe registers a buffered listener for projectID and returns an unsubscribe function.
func (b *EventBus) Subscribe(projectID string) (<-chan ProjectEvent, func()) {
	ch := make(chan ProjectEvent, 16)
	b.mu.Lock()
	b.seq++
	id := b.seq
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

// SubscribedProjects returns all project IDs that currently have at least one active subscriber.
func (b *EventBus) SubscribedProjects() []string {
	if b == nil {
		return nil
	}
	b.mu.RLock()
	defer b.mu.RUnlock()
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
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.lastVersions[projectID]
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
}

// Publish sends evt to all active subscribers of evt.ProjectID without blocking slow consumers.
func (b *EventBus) Publish(evt ProjectEvent) {
	if b == nil {
		return
	}
	if evt.Timestamp == "" {
		evt.Timestamp = time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.lastVersions == nil {
		b.lastVersions = make(map[string]int64)
	}
	switch evt.Type {
	case "project.updated":
		if evt.Version > b.lastVersions[evt.ProjectID] {
			b.lastVersions[evt.ProjectID] = evt.Version
		}
	case "project.deleted":
		delete(b.lastVersions, evt.ProjectID)
	}
	for _, ch := range b.subs[evt.ProjectID] {
		select {
		case ch <- evt:
		default:
		}
	}
}
