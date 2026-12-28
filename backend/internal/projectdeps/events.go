package projectdeps

import (
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/syncstate"
)

// SetEventBus attaches the shared project event bus used to notify sync consumers that
// dependency evidence or audit state changed. A nil bus disables publishing safely.
func (s *Service) SetEventBus(events *studio.EventBus) {
	if s == nil {
		return
	}
	s.eventsMu.Lock()
	s.events = events
	s.eventsMu.Unlock()
}

// publishDependenciesUpdated emits a read-only invalidation hint after durable dependency state
// changes. It never triggers OSV requests or blocks writers; nil buses are ignored.
func (s *Service) publishDependenciesUpdated(projectID, source string) {
	if s == nil || strings.TrimSpace(projectID) == "" {
		return
	}
	s.eventsMu.RLock()
	bus := s.events
	s.eventsMu.RUnlock()
	if bus == nil {
		return
	}
	if strings.TrimSpace(source) == "" {
		source = "http"
	}
	bus.Publish(studio.ProjectEvent{
		Type:        "resource.updated",
		ProjectID:   projectID,
		Resource:    syncstate.ResourceDependencies,
		Fingerprint: syncstate.Fingerprint(s.dataDir, projectID, syncstate.ResourceDependencies),
		Source:      source,
		Timestamp:   nowRFC3339(s.Now()),
	})
}
