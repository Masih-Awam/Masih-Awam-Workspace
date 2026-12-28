package store

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/syncstate"
)

func TestCatalogMarkerGenerationAndWatcherEvents(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	store, err := NewFileProjectStore(dir)
	if err != nil {
		t.Fatalf("NewFileProjectStore: %v", err)
	}
	now := time.Now().UTC().Truncate(time.Millisecond)
	p1 := &domain.Project{ID: "cat-one", Name: "One", Kind: "frontend", StackID: "react", Data: sampleProjectData("cat-one", "One", now.UnixMilli()), UpdatedAt: now}
	if err := store.CreateProject(ctx, p1); err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	marker, ok, err := ReadCatalogMarker(dir)
	if err != nil || !ok || marker.Generation != 1 {
		t.Fatalf("marker after create = %+v ok=%v err=%v", marker, ok, err)
	}
	saved, ver, err := store.SaveProjectWithRevision(ctx, *p1, nil)
	if err != nil || ver != 2 {
		t.Fatalf("SaveProjectWithRevision: ver=%d err=%v", ver, err)
	}
	marker, _, _ = ReadCatalogMarker(dir)
	if marker.Generation != 2 {
		t.Fatalf("marker after mutate = %d, want 2", marker.Generation)
	}
	stale := int64(1)
	if _, _, err := store.SaveProjectWithRevision(ctx, saved, &stale); err == nil {
		t.Fatal("expected stale version conflict")
	}
	marker, _, _ = ReadCatalogMarker(dir)
	if marker.Generation != 2 {
		t.Fatalf("failed mutate advanced marker to %d", marker.Generation)
	}

	bus := studio.NewEventBus()
	defer bus.Close()
	watcher := NewProjectWatcher(dir, bus, time.Hour)
	other, err := NewFileProjectStore(dir)
	if err != nil {
		t.Fatalf("second store: %v", err)
	}

	// Without catalog subscribers the watcher does not publish catalog events.
	p2 := &domain.Project{ID: "cat-two", Name: "Two", Kind: "frontend", StackID: "react", Data: sampleProjectData("cat-two", "Two", now.UnixMilli()), UpdatedAt: now}
	if err := other.CreateProject(ctx, p2); err != nil {
		t.Fatalf("external CreateProject: %v", err)
	}
	watcher.PollOnce()
	if bus.LastCatalogGeneration() != 0 {
		t.Fatalf("watcher published catalog event without subscribers: gen=%d", bus.LastCatalogGeneration())
	}

	// Subscribe catalog; the first poll catches up the external change missed while
	// there were no catalog subscribers.
	catalogCh, unsubCatalog := bus.SubscribeCatalog()
	defer unsubCatalog()
	if got := bus.SubscribedProjects(); len(got) != 0 {
		t.Fatalf("catalog subscriber must not appear in SubscribedProjects: %v", got)
	}
	watcher.PollOnce()
	var caughtUp studio.ProjectEvent
	select {
	case caughtUp = <-catalogCh:
		if caughtUp.Type != "catalog.updated" || caughtUp.Source != "external" || caughtUp.Resource != "catalog" || caughtUp.ProjectID != "" || caughtUp.Generation != 3 {
			t.Fatalf("unexpected catalog catch-up event: %+v", caughtUp)
		}
		raw, _ := json.Marshal(caughtUp)
		for _, id := range []string{"cat-one", "cat-two"} {
			if strings.Contains(string(raw), id) {
				t.Fatalf("catalog event leaked project id %q: %s", id, raw)
			}
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for external catalog catch-up")
	}
	p3 := &domain.Project{ID: "cat-three", Name: "Three", Kind: "frontend", StackID: "react", Data: sampleProjectData("cat-three", "Three", now.UnixMilli()), UpdatedAt: now}
	if err := other.CreateProject(ctx, p3); err != nil {
		t.Fatalf("external CreateProject p3: %v", err)
	}
	watcher.PollOnce()
	select {
	case evt := <-catalogCh:
		if evt.Type != "catalog.updated" || evt.Source != "external" || evt.Resource != "catalog" || evt.ProjectID != "" {
			t.Fatalf("unexpected catalog event: %+v", evt)
		}
		if evt.Generation != 4 {
			t.Fatalf("catalog event generation = %d, want 4: %+v", evt.Generation, evt)
		}
		raw, _ := json.Marshal(evt)
		for _, id := range []string{"cat-one", "cat-two", "cat-three"} {
			if strings.Contains(string(raw), id) {
				t.Fatalf("catalog event leaked project id %q: %s", id, raw)
			}
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for external catalog.updated")
	}
	// Duplicate poll with unchanged marker emits nothing.
	watcher.PollOnce()
	select {
	case evt := <-catalogCh:
		t.Fatalf("unchanged catalog marker re-emitted: %+v", evt)
	default:
	}

	// Delete advances marker and publishes external catalog.updated.
	if err := other.DeleteProject(ctx, "cat-three"); err != nil {
		t.Fatalf("external DeleteProject: %v", err)
	}
	marker, _, _ = ReadCatalogMarker(dir)
	if marker.Generation != 5 {
		t.Fatalf("marker after delete = %d, want 5", marker.Generation)
	}
	watcher.PollOnce()
	select {
	case evt := <-catalogCh:
		if evt.Type != "catalog.updated" || evt.Source != "external" || evt.Generation != 5 {
			t.Fatalf("unexpected delete catalog event: %+v", evt)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for catalog.updated after delete")
	}
	if err := other.DeleteProject(ctx, "missing-project"); err == nil {
		t.Fatal("expected delete missing error")
	}
	marker, _, _ = ReadCatalogMarker(dir)
	if marker.Generation != 5 {
		t.Fatalf("failed delete advanced marker to %d", marker.Generation)
	}
}

func TestProjectWatcherSourceHeadModelCommitsAndDeletion(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	projects, err := NewFileProjectStore(dir)
	if err != nil {
		t.Fatalf("NewFileProjectStore: %v", err)
	}
	now := time.Now().UTC().Truncate(time.Millisecond)
	p := &domain.Project{ID: "watch-sync", Name: "Sync", Kind: "backend", StackID: "express", Data: sampleProjectData("watch-sync", "Sync", now.UnixMilli()), UpdatedAt: now}
	if err := projects.CreateProject(ctx, p); err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	externalSrc := sourcefiles.NewService(dir, nil)
	if _, err := externalSrc.InitBlank(ctx, p.ID, p.Name, "alice"); err != nil {
		t.Fatalf("InitBlank: %v", err)
	}

	bus := studio.NewEventBus()
	defer bus.Close()
	ch, unsub := bus.Subscribe(p.ID)
	defer unsub()
	watcher := NewProjectWatcher(dir, bus, time.Hour)
	watcher.SetSourceHeadReader(func(ctx context.Context, projectID string) (int64, string, bool, error) {
		head, err := externalSrc.Head(ctx, projectID)
		if err != nil {
			return 0, "", false, err
		}
		return head.Revision, head.TreeDigest, head.Exists, nil
	})

	// First poll publishes catch-up for both model and source heads.
	watcher.PollOnce()
	modelCatchUp := <-ch
	sourceCatchUp := <-ch
	initialHead, err := externalSrc.Head(ctx, p.ID)
	if err != nil {
		t.Fatalf("Head: %v", err)
	}
	if modelCatchUp.Type != "project.updated" || modelCatchUp.Version != 1 || modelCatchUp.Source != "external" {
		t.Fatalf("unexpected model catch-up: %+v", modelCatchUp)
	}
	if sourceCatchUp.Type != "source.updated" || sourceCatchUp.Revision != initialHead.Revision || sourceCatchUp.TreeDigest != initialHead.TreeDigest || sourceCatchUp.Source != "external" {
		t.Fatalf("unexpected source catch-up: %+v vs %+v", sourceCatchUp, initialHead)
	}

	// External source commit with no bus event must be detected on the next poll without another mutation.
	rev2, err := externalSrc.ApplyChangeset(ctx, p.ID, sourcefiles.ChangesetRequest{
		ExpectedRevision: 1,
		Message:          "external source commit",
		Author:           "bob",
		Source:           "mcp",
		Ops:              []sourcefiles.ChangeOp{{Op: "upsert", Path: "main.go", Content: "package main\n"}},
	})
	if err != nil {
		t.Fatalf("external ApplyChangeset: %v", err)
	}
	watcher.PollOnce()
	select {
	case evt := <-ch:
		if evt.Type != "source.updated" || evt.Source != "external" || evt.Revision != rev2.Revision || evt.TreeDigest != rev2.TreeDigest {
			t.Fatalf("unexpected external source event: %+v", evt)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for external source.updated")
	}
	select {
	case evt := <-ch:
		t.Fatalf("unexpected extra event after source commit: %+v", evt)
	default:
	}

	// External model commit via a separate store instance is detected on the next poll.
	other, err := NewFileProjectStore(dir)
	if err != nil {
		t.Fatalf("second store: %v", err)
	}
	cur, err := other.ProjectByID(ctx, p.ID)
	if err != nil {
		t.Fatalf("ProjectByID: %v", err)
	}
	cur.Name = "External Model Commit"
	if _, ver, err := other.SaveProjectWithRevision(ctx, *cur, nil); err != nil || ver != 2 {
		t.Fatalf("external SaveProjectWithRevision: ver=%d err=%v", ver, err)
	}
	watcher.PollOnce()
	select {
	case evt := <-ch:
		if evt.Type != "project.updated" || evt.Source != "external" || evt.Version != 2 {
			t.Fatalf("unexpected external model event: %+v", evt)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for external project.updated")
	}
	select {
	case evt := <-ch:
		t.Fatalf("unexpected extra event after model commit: %+v", evt)
	default:
	}

	// Local source commit already published on the bus must not be duplicated by the watcher.
	localSrc := sourcefiles.NewService(dir, bus)
	rev3, err := localSrc.ApplyChangeset(ctx, p.ID, sourcefiles.ChangesetRequest{
		ExpectedRevision: rev2.Revision,
		Message:          "local source commit",
		Author:           "alice",
		Source:           "http",
		Ops:              []sourcefiles.ChangeOp{{Op: "upsert", Path: "local.go", Content: "package main\n"}},
	})
	if err != nil {
		t.Fatalf("local ApplyChangeset: %v", err)
	}
	localEvt := <-ch
	if localEvt.Type != "source.updated" || localEvt.Source != "http" || localEvt.Revision != rev3.Revision || localEvt.TreeDigest != rev3.TreeDigest {
		t.Fatalf("unexpected local source event: %+v", localEvt)
	}
	watcher.PollOnce()
	select {
	case evt := <-ch:
		t.Fatalf("watcher duplicated local source commit: %+v", evt)
	default:
	}

	// External source commit after local sync is detected immediately on one poll.
	rev4, err := externalSrc.ApplyChangeset(ctx, p.ID, sourcefiles.ChangesetRequest{
		ExpectedRevision: rev3.Revision,
		Message:          "external source commit 2",
		Author:           "bob",
		Source:           "mcp",
		Ops:              []sourcefiles.ChangeOp{{Op: "upsert", Path: "later.go", Content: "package main\n"}},
	})
	if err != nil {
		t.Fatalf("external ApplyChangeset 2: %v", err)
	}
	watcher.PollOnce()
	select {
	case evt := <-ch:
		if evt.Type != "source.updated" || evt.Source != "external" || evt.Revision != rev4.Revision || evt.TreeDigest != rev4.TreeDigest {
			t.Fatalf("unexpected final external source event: %+v", evt)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for final external source.updated")
	}

	// External deletion publishes project.deleted and clears tracked bus heads.
	if err := other.DeleteProject(ctx, p.ID); err != nil {
		t.Fatalf("external DeleteProject: %v", err)
	}
	watcher.PollOnce()
	select {
	case evt := <-ch:
		if evt.Type != "project.deleted" || evt.Source != "external" || evt.ProjectID != p.ID {
			t.Fatalf("unexpected external delete event: %+v", evt)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for external project.deleted")
	}
	if bus.LastVersion(p.ID) != 0 || bus.LastRevision(p.ID) != 0 {
		t.Fatalf("project delete must clear bus heads: v=%d r=%d", bus.LastVersion(p.ID), bus.LastRevision(p.ID))
	}
}

func writeWatcherResource(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func drainResourceEvents(ch <-chan studio.ProjectEvent) map[string]studio.ProjectEvent {
	out := map[string]studio.ProjectEvent{}
	for {
		select {
		case evt := <-ch:
			if evt.Type == "resource.updated" {
				out[evt.Resource] = evt
			}
		default:
			return out
		}
	}
}

func TestProjectWatcherIndependentResourcesAcrossProcesses(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	projects, err := NewFileProjectStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Millisecond)
	p := &domain.Project{ID: "watch-resources", Name: "Resources", Kind: "general", StackID: "blank", AuthoringMode: domain.AuthoringModeHighCode, Data: sampleProjectData("watch-resources", "Resources", now.UnixMilli()), UpdatedAt: now}
	if err := projects.CreateProject(ctx, p); err != nil {
		t.Fatal(err)
	}
	projectDir := filepath.Join(dir, p.ID)
	writeWatcherResource(t, filepath.Join(projectDir, "dependency-data", "evidence", "ev-1.json"), `{"summary":{"id":"ev-1"}}`)
	writeWatcherResource(t, filepath.Join(projectDir, "source", ".reports", "rep-1.json"), `{"id":"rep-1"}`)
	writeWatcherResource(t, filepath.Join(projectDir, "source", ".handoff.json"), `{"progress":"first"}`)
	writeWatcherResource(t, filepath.Join(dir, ".execbroker", "artifacts", p.ID, "registry.json"), `{"schemaVersion":1,"artifacts":[]}`)

	bus := studio.NewEventBus()
	defer bus.Close()
	ch, unsub := bus.Subscribe(p.ID)
	defer unsub()
	watcher := NewProjectWatcher(dir, bus, time.Hour)

	// First poll publishes durable catch-up resource generations without a source/model bump.
	watcher.PollOnce()
	initial := drainResourceEvents(ch)
	if len(initial) != 4 {
		t.Fatalf("expected 4 resource catch-up events, got %+v", initial)
	}
	snapshot := syncstate.Snapshot(dir, p.ID)
	for _, resource := range syncstate.Resources {
		evt, ok := initial[resource]
		if !ok || evt.Source != "external" || evt.ProjectID != p.ID || evt.Fingerprint == "" || evt.Fingerprint != snapshot[resource] {
			t.Fatalf("unexpected catch-up event for %s: %+v (want fingerprint %q)", resource, evt, snapshot[resource])
		}
	}
	watcher.PollOnce()
	if dup := drainResourceEvents(ch); len(dup) != 0 {
		t.Fatalf("unchanged resource poll re-emitted events: %+v", dup)
	}

	// External process mutations at unchanged model/source revisions update every resource fingerprint.
	writeWatcherResource(t, filepath.Join(projectDir, "dependency-data", "audits", "aud-1.json"), `{"id":"aud-1"}`)
	writeWatcherResource(t, filepath.Join(projectDir, ".reports", "low-1.json"), `{"id":"low-1"}`)
	writeWatcherResource(t, filepath.Join(projectDir, "source", ".handoff.json"), `{"progress":"second-longer"}`)
	writeWatcherResource(t, filepath.Join(dir, ".execbroker", "artifacts", p.ID, "registry.json"), `{"schemaVersion":1,"artifacts":[{"id":"a1"}]}`)
	watcher.PollOnce()
	changed := drainResourceEvents(ch)
	if len(changed) != 4 {
		t.Fatalf("expected 4 changed resource events, got %+v", changed)
	}
	nextSnapshot := syncstate.Snapshot(dir, p.ID)
	for _, resource := range syncstate.Resources {
		evt, ok := changed[resource]
		if !ok || evt.Fingerprint != nextSnapshot[resource] || evt.Fingerprint == initial[resource].Fingerprint {
			t.Fatalf("unexpected changed event for %s: %+v", resource, evt)
		}
	}

	// Local producer event with the new durable fingerprint suppresses duplicate watcher publication.
	writeWatcherResource(t, filepath.Join(projectDir, "source", ".reports", "rep-2.json"), `{"id":"rep-2"}`)
	localFingerprint := syncstate.Fingerprint(dir, p.ID, syncstate.ResourceReports)
	bus.Publish(studio.ProjectEvent{
		Type: "resource.updated", ProjectID: p.ID, Resource: syncstate.ResourceReports,
		Fingerprint: localFingerprint, Source: "http",
	})
	select {
	case evt := <-ch:
		if evt.Type != "resource.updated" || evt.Resource != syncstate.ResourceReports || evt.Fingerprint != localFingerprint || evt.Source != "http" {
			t.Fatalf("unexpected local event: %+v", evt)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for local resource event")
	}
	watcher.PollOnce()
	if dup := drainResourceEvents(ch); len(dup) != 0 {
		t.Fatalf("watcher duplicated local resource event: %+v", dup)
	}
	if bus.LastResourceFingerprint(p.ID, syncstate.ResourceReports) != localFingerprint {
		t.Fatalf("bus did not retain local resource fingerprint")
	}
}
