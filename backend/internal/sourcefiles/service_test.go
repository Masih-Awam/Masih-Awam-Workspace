package sourcefiles

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
)

func TestInitBlankTreeReadSearchAndChangeset(t *testing.T) {
	ctx := context.Background()
	bus := studio.NewEventBus()
	defer bus.Close()

	ch, unsub := bus.Subscribe("proj-hc-1")
	defer unsub()

	svc := NewService(t.TempDir(), bus)
	rev1, err := svc.InitBlank(ctx, "proj-hc-1", "My App", "alice@example.com")
	if err != nil {
		t.Fatalf("InitBlank: %v", err)
	}
	if rev1.Revision != 1 {
		t.Fatalf("revision = %d, want 1", rev1.Revision)
	}

	// Idempotent second call returns existing rev 1
	rev1Again, err := svc.InitBlank(ctx, "proj-hc-1", "My App", "alice@example.com")
	if err != nil || rev1Again.Revision != 1 {
		t.Fatalf("InitBlank idempotent: %v, rev=%d", err, rev1Again.Revision)
	}

	tree, err := svc.Tree(ctx, "proj-hc-1")
	if err != nil || tree.Revision != 1 || len(tree.Files) != 1 || tree.Files[0].Path != "README.md" {
		t.Fatalf("unexpected tree: %+v, err=%v", tree, err)
	}

	// Apply atomic changeset (upsert + rename + delete)
	rev2, err := svc.ApplyChangeset(ctx, "proj-hc-1", ChangesetRequest{
		ExpectedRevision: 1,
		Message:          "Add main.go",
		Author:           "alice@example.com",
		Source:           "http",
		Ops: []ChangeOp{
			{Op: "upsert", Path: "src/main.go", Content: "package main\nfunc main() {}\n"},
			{Op: "upsert", Path: "notes.txt", Content: "hello world\n"},
		},
	})
	if err != nil || rev2.Revision != 2 {
		t.Fatalf("ApplyChangeset rev2: %+v, err=%v", rev2, err)
	}

	// Verify SSE event emitted
	select {
	case evt := <-ch:
		if evt.Type != "source.updated" || evt.Revision != 2 {
			t.Fatalf("unexpected event: %+v", evt)
		}
	default:
		t.Fatal("expected source.updated event on bus")
	}

	// Search bounded
	matches, err := svc.Search(ctx, "proj-hc-1", "func main", 10)
	if err != nil || len(matches) != 1 || matches[0].Path != "src/main.go" || matches[0].Line != 2 {
		t.Fatalf("unexpected search matches: %+v, err=%v", matches, err)
	}

	// Diff between rev 1 and rev 2
	diff, err := svc.Diff(ctx, "proj-hc-1", 1, 2, "")
	if err != nil || len(diff.Files) != 2 {
		t.Fatalf("unexpected diff: %+v, err=%v", diff, err)
	}

	// Rename + Delete in rev 3
	rev3, err := svc.ApplyChangeset(ctx, "proj-hc-1", ChangesetRequest{
		ExpectedRevision: 2,
		Message:          "Rename and delete",
		Source:           "mcp",
		Ops: []ChangeOp{
			{Op: "rename", OldPath: "notes.txt", Path: "docs/notes.txt"},
			{Op: "delete", Path: "README.md"},
		},
	})
	if err != nil || rev3.Revision != 3 {
		t.Fatalf("ApplyChangeset rev3: %+v, err=%v", rev3, err)
	}

	// Revert back to rev 1
	rev4, err := svc.Revert(ctx, "proj-hc-1", 1, 3, "alice@example.com", "http", "")
	if err != nil || rev4.Revision != 4 {
		t.Fatalf("Revert: %+v, err=%v", rev4, err)
	}
	treeAfterRevert, err := svc.Tree(ctx, "proj-hc-1")
	if err != nil || len(treeAfterRevert.Files) != 1 || treeAfterRevert.Files[0].Path != "README.md" {
		t.Fatalf("unexpected tree after revert: %+v, err=%v", treeAfterRevert, err)
	}
}

func TestOCCConflictAndConcurrentWrites(t *testing.T) {
	ctx := context.Background()
	svc := NewService(t.TempDir(), nil)
	if _, err := svc.InitBlank(ctx, "proj-occ", "OCC", "u"); err != nil {
		t.Fatal(err)
	}

	// Stale revision rejected
	_, err := svc.ApplyChangeset(ctx, "proj-occ", ChangesetRequest{
		ExpectedRevision: 99,
		Message:          "stale",
		Ops:              []ChangeOp{{Op: "upsert", Path: "a.txt", Content: "x"}},
	})
	var rc *RevisionConflictError
	if !errors.As(err, &rc) || rc.Current != 1 || rc.Expected != 99 {
		t.Fatalf("expected RevisionConflictError, got %v", err)
	}

	// Concurrent writers at revision 1: exactly one succeeds, others get RevisionConflictError
	var wg sync.WaitGroup
	wins := 0
	conflicts := 0
	var mu sync.Mutex
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			_, cErr := svc.ApplyChangeset(ctx, "proj-occ", ChangesetRequest{
				ExpectedRevision: 1,
				Message:          "concurrent",
				Ops:              []ChangeOp{{Op: "upsert", Path: "race.txt", Content: strings.Repeat("a", idx+1)}},
			})
			mu.Lock()
			defer mu.Unlock()
			if cErr == nil {
				wins++
			} else if errors.Is(cErr, ErrRevisionConflict) {
				conflicts++
			} else {
				t.Errorf("unexpected error: %v", cErr)
			}
		}(i)
	}
	wg.Wait()
	if wins != 1 || conflicts != 5 {
		t.Fatalf("expected 1 win and 5 conflicts, got wins=%d conflicts=%d", wins, conflicts)
	}
}

func TestPathSecurityBinaryAndStorageLimits(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	svc := NewService(dir, nil)
	if _, err := svc.InitBlank(ctx, "proj-sec", "Sec", "u"); err != nil {
		t.Fatal(err)
	}

	badPaths := []string{
		"",
		"../secret.txt",
		"/etc/passwd",
		`a\..\..\b`,
		".git/config",
		".env",
		"node_modules/pkg/index.js",
		"C:foo.txt",
		"bad\x00path.txt",
	}
	for _, p := range badPaths {
		_, err := svc.ApplyChangeset(ctx, "proj-sec", ChangesetRequest{
			ExpectedRevision: 1,
			Message:          "bad path",
			Ops:              []ChangeOp{{Op: "upsert", Path: p, Content: "x"}},
		})
		if !errors.Is(err, ErrInvalidPath) && !errors.Is(err, ErrPathEscape) {
			t.Fatalf("path %q: expected ErrInvalidPath/ErrPathEscape, got %v", p, err)
		}
	}

	// Symlink escape inside tree/
	treeDir := filepath.Join(dir, "proj-sec", sourceDirName, treeDirName)
	outside := filepath.Join(dir, "outside.txt")
	_ = os.WriteFile(outside, []byte("secret"), 0o600)
	if err := os.Symlink(outside, filepath.Join(treeDir, "link.txt")); err == nil {
		_, err = svc.ReadFile(ctx, "proj-sec", "link.txt", 0)
		if !errors.Is(err, ErrPathEscape) && !errors.Is(err, ErrNotFound) {
			t.Fatalf("expected symlink read denial, got %v", err)
		}
		_ = os.Remove(filepath.Join(treeDir, "link.txt"))
	}

	// File size limit (> 1 MiB)
	oversize := strings.Repeat("x", int(MaxFileBytes)+1)
	_, err := svc.ApplyChangeset(ctx, "proj-sec", ChangesetRequest{
		ExpectedRevision: 1,
		Message:          "too big",
		Ops:              []ChangeOp{{Op: "upsert", Path: "big.txt", Content: oversize}},
	})
	if !errors.Is(err, ErrFileTooLarge) {
		t.Fatalf("expected ErrFileTooLarge, got %v", err)
	}

	// Binary file detection
	if _, err := svc.ApplyChangeset(ctx, "proj-sec", ChangesetRequest{
		ExpectedRevision: 1,
		Message:          "binary",
		Ops:              []ChangeOp{{Op: "upsert", Path: "img.bin", Content: "PNG\x00\x01\x02"}},
	}); err != nil {
		t.Fatalf("upsert binary: %v", err)
	}
	fc, err := svc.ReadFile(ctx, "proj-sec", "img.bin", 0)
	if err != nil || !fc.Binary || fc.Content != "" {
		t.Fatalf("expected binary metadata without text content, got %+v, err=%v", fc, err)
	}
}
