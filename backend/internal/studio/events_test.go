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
