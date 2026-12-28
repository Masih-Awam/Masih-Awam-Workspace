package studio

import (
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestEventBusPublishSubscribe(t *testing.T) {
	bus := NewEventBus()
	ch1, unsub1 := bus.Subscribe("proj-1")
	ch2, unsub2 := bus.Subscribe("proj-2")
	defer unsub2()

	bus.Publish(ProjectEvent{Type: "project.updated", ProjectID: "proj-1", Version: 2, Source: "mcp"})

	select {
	case evt := <-ch1:
		if evt.ProjectID != "proj-1" || evt.Version != 2 || evt.Timestamp == "" {
			t.Fatalf("unexpected event: %+v", evt)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for event on proj-1")
	}

	select {
	case evt := <-ch2:
		t.Fatalf("did not expect event on proj-2, got %+v", evt)
	default:
	}

	// Unsubscribe is idempotent and closes ch1.
	unsub1()
	unsub1()
	if _, ok := <-ch1; ok {
		t.Fatal("expected ch1 to be closed after unsubscribe")
	}

	// Nil EventBus Publish/Close are safe no-ops.
	var nilBus *EventBus
	nilBus.Publish(ProjectEvent{Type: "project.updated", ProjectID: "proj-1"})
	nilBus.Close()

	// Close() closes active subscribers cleanly.
	ch3, _ := bus.Subscribe("close-proj")
	bus.Close()
	if _, ok := <-ch3; ok {
		t.Fatal("expected ch3 to be closed after bus.Close()")
	}

	// Concurrent publish/subscribe under -race.
	var wg sync.WaitGroup
	for i := range 10 {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			c, cancel := bus.Subscribe("race-proj")
			bus.Publish(ProjectEvent{Type: "project.updated", ProjectID: "race-proj", Version: int64(n), Source: "http"})
			select {
			case <-c:
			default:
			}
			cancel()
		}(i)
	}
	wg.Wait()
}

func TestEventBusSubscribedProjectsAndLastVersion(t *testing.T) {
	var nilBus *EventBus
	if got := nilBus.SubscribedProjects(); got != nil {
		t.Fatalf("expected nil from nilBus.SubscribedProjects, got %v", got)
	}
	if got := nilBus.LastVersion("p1"); got != 0 {
		t.Fatalf("expected 0 from nilBus.LastVersion, got %d", got)
	}

	bus := NewEventBus()
	if got := bus.SubscribedProjects(); len(got) != 0 {
		t.Fatalf("expected empty SubscribedProjects, got %v", got)
	}

	_, unsub1 := bus.Subscribe("alpha")
	_, unsub2 := bus.Subscribe("alpha")
	_, unsub3 := bus.Subscribe("beta")

	ids := bus.SubscribedProjects()
	if len(ids) != 2 {
		t.Fatalf("expected 2 subscribed projects, got %v", ids)
	}

	bus.Publish(ProjectEvent{Type: "project.updated", ProjectID: "alpha", Version: 3, Source: "http"})
	if bus.LastVersion("alpha") != 3 {
		t.Fatalf("expected LastVersion(alpha)=3, got %d", bus.LastVersion("alpha"))
	}
	bus.Publish(ProjectEvent{Type: "project.updated", ProjectID: "alpha", Version: 2, Source: "http"})
	if bus.LastVersion("alpha") != 3 {
		t.Fatalf("expected LastVersion(alpha) to stay monotonic at 3, got %d", bus.LastVersion("alpha"))
	}
	bus.Publish(ProjectEvent{Type: "project.deleted", ProjectID: "alpha", Source: "http"})
	if bus.LastVersion("alpha") != 0 {
		t.Fatalf("expected LastVersion(alpha)=0 after delete, got %d", bus.LastVersion("alpha"))
	}

	unsub1()
	if len(bus.SubscribedProjects()) != 2 {
		t.Fatalf("alpha should remain subscribed while 1 listener remains")
	}
	unsub2()
	unsub3()
	if len(bus.SubscribedProjects()) != 0 {
		t.Fatalf("expected empty SubscribedProjects after all unsubscribes, got %v", bus.SubscribedProjects())
	}
}

func TestEventBusCursorEpochAndSourceTracking(t *testing.T) {
	bus := NewEventBus()
	defer bus.Close()

	epoch := bus.CurrentEpoch()
	if epoch == "" {
		t.Fatal("expected non-empty epoch")
	}
	parsedEpoch, seq, ok := ParseCursor(bus.CurrentCursor())
	if !ok || parsedEpoch != epoch || seq != 0 {
		t.Fatalf("unexpected initial cursor %q (epoch=%q seq=%d ok=%v)", bus.CurrentCursor(), parsedEpoch, seq, ok)
	}

	ch, unsub := bus.Subscribe("proj-a")
	defer unsub()
	bus.Publish(ProjectEvent{
		Type:       "source.updated",
		ProjectID:  "proj-a",
		Revision:   3,
		TreeDigest: "digest-a",
		Source:     "mcp",
	})
	evt := <-ch
	if evt.Timestamp == "" || evt.Cursor == "" || evt.Epoch != epoch {
		t.Fatalf("publish must assign timestamp/cursor/epoch: %+v", evt)
	}
	evtEpoch, evtSeq, ok := ParseCursor(evt.Cursor)
	if !ok || evtEpoch != epoch || evtSeq != 1 {
		t.Fatalf("unexpected event cursor %q", evt.Cursor)
	}
	if bus.LastRevision("proj-a") != 3 {
		t.Fatalf("LastRevision = %d, want 3", bus.LastRevision("proj-a"))
	}
	if rev, digest := bus.LastSourceHead("proj-a"); rev != 3 || digest != "digest-a" {
		t.Fatalf("LastSourceHead = %d %q", rev, digest)
	}

	bus.Publish(ProjectEvent{Type: "project.updated", ProjectID: "proj-a", Version: 4, Source: "http"})
	<-ch
	bus.Publish(ProjectEvent{Type: "project.deleted", ProjectID: "proj-a", Source: "http"})
	<-ch
	if bus.LastVersion("proj-a") != 0 || bus.LastRevision("proj-a") != 0 {
		t.Fatalf("delete must clear tracked heads: v=%d r=%d", bus.LastVersion("proj-a"), bus.LastRevision("proj-a"))
	}
}

func TestEventBusCatalogIsolationAndNoProjectIDs(t *testing.T) {
	bus := NewEventBus()
	defer bus.Close()

	projectCh, unsubProject := bus.Subscribe("proj-secret")
	defer unsubProject()
	catalogCh, unsubCatalog := bus.SubscribeCatalog()
	defer unsubCatalog()

	projects := bus.SubscribedProjects()
	if len(projects) != 1 || projects[0] != "proj-secret" {
		t.Fatalf("catalog subscriber must be excluded from SubscribedProjects: %v", projects)
	}
	if !bus.HasCatalogSubscribers() {
		t.Fatal("expected catalog subscriber")
	}

	bus.Publish(ProjectEvent{Type: "project.updated", ProjectID: "proj-secret", Version: 2, Source: "http"})
	select {
	case evt := <-catalogCh:
		t.Fatalf("project event leaked to catalog stream: %+v", evt)
	case <-time.After(20 * time.Millisecond):
	}
	<-projectCh

	bus.PublishCatalogWithGeneration("external", 7)
	select {
	case evt := <-catalogCh:
		if evt.Type != "catalog.updated" || evt.ProjectID != "" || evt.Resource != "catalog" || evt.Generation != 7 || evt.Cursor == "" {
			t.Fatalf("unexpected catalog event: %+v", evt)
		}
		raw, _ := json.Marshal(evt)
		if strings.Contains(string(raw), "proj-secret") {
			t.Fatalf("catalog event leaked project ID: %s", raw)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for catalog.updated")
	}
	select {
	case evt := <-projectCh:
		t.Fatalf("catalog event leaked to project stream: %+v", evt)
	case <-time.After(20 * time.Millisecond):
	}
	if bus.LastCatalogGeneration() != 7 {
		t.Fatalf("LastCatalogGeneration = %d, want 7", bus.LastCatalogGeneration())
	}
}

func TestEventBusOverflowClosesSlowSubscriberAndBoundsPaths(t *testing.T) {
	bus := NewEventBus()
	defer bus.Close()
	ch, unsub := bus.Subscribe("slow")
	defer unsub()

	for i := 0; i < 40; i++ {
		bus.Publish(ProjectEvent{Type: "project.updated", ProjectID: "slow", Version: int64(i + 1), Source: "http"})
	}
	if got := bus.SubscribedProjects(); len(got) != 0 {
		t.Fatalf("expected slow subscriber removed after overflow, got %v", got)
	}
	deadline := time.After(time.Second)
	closed := false
	for !closed {
		select {
		case _, ok := <-ch:
			if !ok {
				closed = true
			}
		case <-deadline:
			t.Fatal("expected overflowed subscriber channel to close")
		}
	}

	fast, unsubFast := bus.Subscribe("paths")
	defer unsubFast()
	paths := make([]string, 200)
	for i := range paths {
		paths[i] = strings.Repeat("p", 600)
	}
	bus.Publish(ProjectEvent{Type: "source.updated", ProjectID: "paths", Revision: 1, Source: "http", ChangedPaths: paths})
	evt := <-fast
	if len(evt.ChangedPaths) == 0 || len(evt.ChangedPaths) > 64 {
		t.Fatalf("changedPaths not bounded: len=%d", len(evt.ChangedPaths))
	}
	if len(evt.ChangedPaths[0]) > 512 {
		t.Fatalf("changedPath not bounded: len=%d", len(evt.ChangedPaths[0]))
	}
}

func TestEventBusNilSafeAdditions(t *testing.T) {
	var nilBus *EventBus
	if nilBus.CurrentCursor() != "" || nilBus.CurrentEpoch() != "" || nilBus.LastRevision("p") != 0 || nilBus.HasCatalogSubscribers() {
		t.Fatal("nil bus queries must return zero values")
	}
	ch, cancel := nilBus.Subscribe("p")
	cancel()
	if _, ok := <-ch; ok {
		t.Fatal("nil bus Subscribe must return closed channel")
	}
	catalogCh, catalogCancel := nilBus.SubscribeCatalog()
	catalogCancel()
	if _, ok := <-catalogCh; ok {
		t.Fatal("nil bus SubscribeCatalog must return closed channel")
	}
	nilBus.PublishCatalog("http")
	nilBus.PublishCatalogWithGeneration("http", 1)
}
