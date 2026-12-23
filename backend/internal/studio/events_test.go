package studio

import (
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
