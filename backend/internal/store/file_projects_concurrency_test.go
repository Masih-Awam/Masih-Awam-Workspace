package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
)

func mutateProjectNameAndNodeX(current domain.Project, name string, x float64) (domain.Project, error) {
	doc, err := studio.ParseDocument(current.Data)
	if err != nil {
		return domain.Project{}, err
	}
	doc["name"] = name
	doc["updatedAt"] = time.Now().UTC().UnixMilli()
	if els, ok := doc["elements"].([]any); ok && len(els) > 1 {
		if srv, ok := els[1].(map[string]any); ok {
			if nodes, ok := srv["nodes"].([]any); ok && len(nodes) > 0 {
				if n0, ok := nodes[0].(map[string]any); ok {
					n0["x"] = x
				}
			}
		}
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		return domain.Project{}, err
	}
	current.Name = name
	current.Data = string(raw)
	return current, nil
}

func TestFileProjectStoreConcurrentGoroutinesRace(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	fs, err := NewFileProjectStore(dir)
	if err != nil {
		t.Fatalf("NewFileProjectStore: %v", err)
	}

	now := time.Now().UTC().Truncate(time.Millisecond)
	p := &domain.Project{
		ID:        "race-proj",
		Name:      "Initial",
		Kind:      "backend",
		StackID:   "express",
		Data:      sampleProjectData("race-proj", "Initial", now.UnixMilli()),
		UpdatedAt: now,
	}
	if err := fs.CreateProject(ctx, p); err != nil {
		t.Fatalf("CreateProject: %v", err)
	}

	const workers = 12
	start := make(chan struct{})
	type outcome struct {
		name string
		ver  int64
		x    float64
		err  error
	}
	results := make([]outcome, workers)
	var wg sync.WaitGroup
	for i := range workers {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-start
			expected := int64(1)
			name := fmt.Sprintf("Winner-%d", idx)
			x := float64(500 + idx*10)
			_, ver, err := fs.MutateProject(ctx, "race-proj", &expected, func(cur domain.Project) (domain.Project, error) {
				return mutateProjectNameAndNodeX(cur, name, x)
			})
			results[idx] = outcome{name: name, ver: ver, x: x, err: err}
		}(i)
	}
	close(start)
	wg.Wait()

	var winners []outcome
	conflicts := 0
	for _, r := range results {
		if r.err == nil {
			winners = append(winners, r)
			continue
		}
		if !errors.Is(r.err, ErrVersionConflict) || !errors.Is(r.err, studio.ErrVersionConflict) {
			t.Fatalf("unexpected error: %v", r.err)
		}
		var vc *VersionConflictError
		if !errors.As(r.err, &vc) || vc.Expected != 1 || vc.Current != 2 {
			t.Fatalf("unexpected VersionConflictError: %v", r.err)
		}
		conflicts++
	}
	if len(winners) != 1 || conflicts != workers-1 {
		t.Fatalf("expected 1 winner and %d conflicts, got %d winners and %d conflicts", workers-1, len(winners), conflicts)
	}
	if winners[0].ver != 2 {
		t.Fatalf("expected winner version 2, got %d", winners[0].ver)
	}

	// Reload and confirm model.yaml + layout.json match the single winner.
	reloaded, err := fs.ProjectByID(ctx, "race-proj")
	if err != nil {
		t.Fatalf("ProjectByID: %v", err)
	}
	if reloaded.Name != winners[0].name {
		t.Fatalf("reloaded name %q != winner %q", reloaded.Name, winners[0].name)
	}
	doc, err := studio.ParseDocument(reloaded.Data)
	if err != nil {
		t.Fatalf("ParseDocument: %v", err)
	}
	if studio.VersionOf(doc) != 2 {
		t.Fatalf("expected reloaded version 2, got %d", studio.VersionOf(doc))
	}
	els := doc["elements"].([]any)
	n0 := els[1].(map[string]any)["nodes"].([]any)[0].(map[string]any)
	if n0["x"] != winners[0].x {
		t.Fatalf("expected layout node x=%v to match winner, got %v", winners[0].x, n0["x"])
	}
}

func TestCrossProcessRevisionRaceHelper(t *testing.T) {
	dir := os.Getenv("MAWAM_RACE_DIR")
	label := os.Getenv("MAWAM_RACE_LABEL")
	barrier := os.Getenv("MAWAM_RACE_BARRIER")
	if dir == "" || label == "" || barrier == "" {
		return
	}
	fs, err := NewFileProjectStore(dir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "store init error: %v\n", err)
		os.Exit(2)
	}
	// Wait until the parent removes/creates the barrier file so both processes race simultaneously.
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(barrier); err == nil {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	expected := int64(1)
	x := float64(700)
	if label == "proc-b" {
		x = 900
	}
	_, ver, err := fs.MutateProject(context.Background(), "xproc-proj", &expected, func(cur domain.Project) (domain.Project, error) {
		return mutateProjectNameAndNodeX(cur, label, x)
	})
	if err == nil {
		fmt.Printf("RESULT=WIN VER=%d LABEL=%s X=%v\n", ver, label, x)
		return
	}
	if errors.Is(err, ErrVersionConflict) {
		var vc *VersionConflictError
		if errors.As(err, &vc) && vc.Expected == 1 && vc.Current == 2 {
			fmt.Printf("RESULT=CONFLICT EXPECTED=%d CURRENT=%d\n", vc.Expected, vc.Current)
			return
		}
	}
	fmt.Fprintf(os.Stderr, "unexpected err: %v\n", err)
	os.Exit(3)
}

func TestCrossProcessRevisionRace(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	fs, err := NewFileProjectStore(dir)
	if err != nil {
		t.Fatalf("NewFileProjectStore: %v", err)
	}
	now := time.Now().UTC().Truncate(time.Millisecond)
	p := &domain.Project{
		ID:        "xproc-proj",
		Name:      "Initial",
		Kind:      "backend",
		StackID:   "express",
		Data:      sampleProjectData("xproc-proj", "Initial", now.UnixMilli()),
		UpdatedAt: now,
	}
	if err := fs.CreateProject(ctx, p); err != nil {
		t.Fatalf("CreateProject: %v", err)
	}

	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}
	barrier := filepath.Join(t.TempDir(), "go")

	runChild := func(label string) (*exec.Cmd, *strings.Builder) {
		var out strings.Builder
		cmd := exec.Command(exe, "-test.run=^TestCrossProcessRevisionRaceHelper$")
		cmd.Env = append(os.Environ(),
			"MAWAM_RACE_DIR="+dir,
			"MAWAM_RACE_LABEL="+label,
			"MAWAM_RACE_BARRIER="+barrier,
		)
		cmd.Stdout = &out
		cmd.Stderr = &out
		if err := cmd.Start(); err != nil {
			t.Fatalf("start %s: %v", label, err)
		}
		return cmd, &out
	}

	cmdA, outA := runChild("proc-a")
	cmdB, outB := runChild("proc-b")
	time.Sleep(50 * time.Millisecond)
	if err := os.WriteFile(barrier, []byte("go"), 0o600); err != nil {
		t.Fatalf("write barrier: %v", err)
	}

	errA := cmdA.Wait()
	errB := cmdB.Wait()
	if errA != nil || errB != nil {
		t.Fatalf("child failed: errA=%v outA=%s | errB=%v outB=%s", errA, outA.String(), errB, outB.String())
	}

	wins := 0
	conflicts := 0
	winnerLabel := ""
	winnerX := 0.0
	for _, entry := range []struct {
		label string
		x     float64
		out   string
	}{
		{"proc-a", 700, outA.String()},
		{"proc-b", 900, outB.String()},
	} {
		if strings.Contains(entry.out, "RESULT=WIN VER=2") {
			wins++
			winnerLabel = entry.label
			winnerX = entry.x
		} else if strings.Contains(entry.out, "RESULT=CONFLICT EXPECTED=1 CURRENT=2") {
			conflicts++
		} else {
			t.Fatalf("unexpected child output for %s: %s", entry.label, entry.out)
		}
	}
	if wins != 1 || conflicts != 1 {
		t.Fatalf("expected 1 win and 1 conflict, got wins=%d conflicts=%d (A=%q, B=%q)", wins, conflicts, outA.String(), outB.String())
	}

	reloaded, err := fs.ProjectByID(ctx, "xproc-proj")
	if err != nil {
		t.Fatalf("ProjectByID: %v", err)
	}
	if reloaded.Name != winnerLabel {
		t.Fatalf("reloaded name %q != winner %q", reloaded.Name, winnerLabel)
	}
	doc, err := studio.ParseDocument(reloaded.Data)
	if err != nil {
		t.Fatalf("ParseDocument: %v", err)
	}
	if studio.VersionOf(doc) != 2 {
		t.Fatalf("expected version 2, got %d", studio.VersionOf(doc))
	}
	n0 := doc["elements"].([]any)[1].(map[string]any)["nodes"].([]any)[0].(map[string]any)
	if n0["x"] != winnerX {
		t.Fatalf("expected layout x=%v to match winner, got %v", winnerX, n0["x"])
	}
}

func TestProjectWatcherExternalUpdateAndDelete(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	dir := t.TempDir()
	fs, err := NewFileProjectStore(dir)
	if err != nil {
		t.Fatalf("NewFileProjectStore: %v", err)
	}
	now := time.Now().UTC().Truncate(time.Millisecond)
	p := &domain.Project{
		ID:        "watch-proj",
		Name:      "Watch App",
		Kind:      "backend",
		StackID:   "express",
		Data:      sampleProjectData("watch-proj", "Watch App", now.UnixMilli()),
		UpdatedAt: now,
	}
	if err := fs.CreateProject(ctx, p); err != nil {
		t.Fatalf("CreateProject: %v", err)
	}

	bus := studio.NewEventBus()
	bus.Publish(studio.ProjectEvent{Type: "project.updated", ProjectID: "watch-proj", Version: 1, Source: "http"})
	ch, unsub := bus.Subscribe("watch-proj")
	defer unsub()

	watcher := NewProjectWatcher(dir, bus, 20*time.Millisecond)
	otherFS, err := NewFileProjectStore(dir)
	if err != nil {
		t.Fatalf("second NewFileProjectStore: %v", err)
	}

	// An external save between subscription and the first poll must be surfaced.
	p2 := *p
	p2.Name = "External Before First Poll"
	if _, ver2, err := otherFS.SaveProjectWithRevision(ctx, p2, nil); err != nil || ver2 != 2 {
		t.Fatalf("external save v2: ver=%d err=%v", ver2, err)
	}
	watcher.PollOnce()
	select {
	case evt := <-ch:
		if evt.Type != "project.updated" || evt.Source != "external" || evt.Version != 2 {
			t.Fatalf("unexpected first-poll catch-up event: %+v", evt)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for first-poll catch-up event")
	}

	// Simulate an in-process write already published on bus (v3): watcher must NOT double-emit.
	p3 := p2
	p3.Name = "In-Process v3"
	_, ver3, err := fs.SaveProjectWithRevision(ctx, p3, nil)
	if err != nil || ver3 != 3 {
		t.Fatalf("SaveProjectWithRevision v3: ver=%d err=%v", ver3, err)
	}
	bus.Publish(studio.ProjectEvent{Type: "project.updated", ProjectID: "watch-proj", Version: 3, Source: "http"})
	select {
	case evt := <-ch:
		if evt.Source != "http" || evt.Version != 3 {
			t.Fatalf("unexpected in-process event: %+v", evt)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for in-process event")
	}
	watcher.PollOnce()
	select {
	case evt := <-ch:
		t.Fatalf("watcher double-emitted in-process write: %+v", evt)
	default:
	}

	// Start watcher loop and simulate an external write (v4) via a second store instance.
	done := make(chan struct{})
	go func() {
		defer close(done)
		watcher.Start(ctx)
	}()

	p4 := p3
	p4.Name = "External v4"
	if _, ver4, err := otherFS.SaveProjectWithRevision(ctx, p4, nil); err != nil || ver4 != 4 {
		t.Fatalf("external save v4: ver=%d err=%v", ver4, err)
	}
	select {
	case evt := <-ch:
		if evt.Type != "project.updated" || evt.Version != 4 || evt.ProjectID != "watch-proj" {
			t.Fatalf("unexpected external update event: %+v", evt)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for external project.updated event")
	}

	// Delete .revision.json and bump model.yaml directly to verify model.yaml fallback -> v5.
	projDir := filepath.Join(dir, "watch-proj")
	_ = os.Remove(filepath.Join(projDir, revisionFileName))
	modelPath := filepath.Join(projDir, modelFileName)
	rawModel, err := os.ReadFile(modelPath)
	if err != nil {
		t.Fatalf("read model.yaml: %v", err)
	}
	bumped := strings.Replace(string(rawModel), "version: 4", "version: 5", 1)
	if err := writeAtomic(modelPath, []byte(bumped)); err != nil {
		t.Fatalf("write bumped model.yaml: %v", err)
	}
	select {
	case evt := <-ch:
		if evt.Type != "project.updated" || evt.Version != 5 {
			t.Fatalf("expected fallback project.updated v5, got %+v", evt)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for fallback project.updated v5 event")
	}

	// External delete -> project.deleted.
	if err := otherFS.DeleteProject(ctx, "watch-proj"); err != nil {
		t.Fatalf("external DeleteProject: %v", err)
	}
	select {
	case evt := <-ch:
		if evt.Type != "project.deleted" || evt.ProjectID != "watch-proj" {
			t.Fatalf("unexpected external delete event: %+v", evt)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for external project.deleted event")
	}

	cancel()
	<-done
}
