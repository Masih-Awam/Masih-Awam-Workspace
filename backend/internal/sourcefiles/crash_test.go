package sourcefiles

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestCrashBeforeMarkerExcludesUncommittedRevision(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	svc := NewService(dir, nil)
	if _, err := svc.InitBlank(ctx, "proj-crash", "Crash", "u"); err != nil {
		t.Fatal(err)
	}

	sentinel := errors.New("simulated crash before marker")
	commitFailHook = func(stage string) error {
		if stage == "after_rename_before_marker" {
			return sentinel
		}
		return nil
	}
	defer func() { commitFailHook = nil }()

	_, err := svc.ApplyChangeset(ctx, "proj-crash", ChangesetRequest{
		ExpectedRevision: 1,
		Message:          "uncommitted r2",
		Ops:              []ChangeOp{{Op: "upsert", Path: "README.md", Content: "uncommitted r2"}},
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("expected sentinel crash error, got %v", err)
	}
	commitFailHook = nil

	// Uncommitted r2 directory exists on disk, but marker is still r1.
	// Tree, ReadFile, History, Diff, and Revert must only see r1.
	tree, err := svc.Tree(ctx, "proj-crash")
	if err != nil || tree.Revision != 1 {
		t.Fatalf("expected revision 1 after pre-marker crash, got %+v (err=%v)", tree, err)
	}
	fc, err := svc.ReadFile(ctx, "proj-crash", "README.md", 0)
	if err != nil || fc.Revision != 1 || fc.Content == "uncommitted r2" {
		t.Fatalf("ReadFile leaked uncommitted r2: %+v (err=%v)", fc, err)
	}
	if _, err := svc.ReadFile(ctx, "proj-crash", "README.md", 2); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound for uncommitted r2, got %v", err)
	}
	hist, err := svc.History(ctx, "proj-crash", 10)
	if err != nil || len(hist) != 1 || hist[0].Revision != 1 {
		t.Fatalf("History leaked uncommitted r2: %+v (err=%v)", hist, err)
	}

	// Subsequent commit at expectedRevision=1 cleanly replaces uncommitted r2.
	rev2, err := svc.ApplyChangeset(ctx, "proj-crash", ChangesetRequest{
		ExpectedRevision: 1,
		Message:          "clean r2",
		Ops:              []ChangeOp{{Op: "upsert", Path: "README.md", Content: "clean r2"}},
	})
	if err != nil || rev2.Revision != 2 {
		t.Fatalf("expected clean r2 commit, got %+v (err=%v)", rev2, err)
	}
}

func TestCrashAfterMarkerBeforeMirrorReadsCommittedRevision(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	svc := NewService(dir, nil)
	if _, err := svc.InitBlank(ctx, "proj-mirror", "Mirror", "u"); err != nil {
		t.Fatal(err)
	}

	commitFailHook = func(stage string) error {
		if stage == "after_marker_before_mirror" {
			return errors.New("mirror sync skipped")
		}
		return nil
	}
	defer func() { commitFailHook = nil }()

	rev2, err := svc.ApplyChangeset(ctx, "proj-mirror", ChangesetRequest{
		ExpectedRevision: 1,
		Message:          "committed r2",
		Ops:              []ChangeOp{{Op: "upsert", Path: "README.md", Content: "committed r2"}},
	})
	if err != nil || rev2.Revision != 2 {
		t.Fatalf("expected r2 commit to succeed despite mirror failure, got %+v (err=%v)", rev2, err)
	}
	commitFailHook = nil

	fc, err := svc.ReadFile(ctx, "proj-mirror", "README.md", 0)
	if err != nil || fc.Revision != 2 || fc.Content != "committed r2" {
		t.Fatalf("expected committed r2 content even when mirror tree/ is stale, got %+v (err=%v)", fc, err)
	}
}

func TestDamagedMarkerRecoversOrFailsClosed(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	svc := NewService(dir, nil)
	if _, err := svc.InitBlank(ctx, "proj-rec", "Rec", "u"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ApplyChangeset(ctx, "proj-rec", ChangesetRequest{
		ExpectedRevision: 1,
		Message:          "r2",
		Ops:              []ChangeOp{{Op: "upsert", Path: "main.go", Content: "package main\n"}},
	}); err != nil {
		t.Fatal(err)
	}

	// Corrupt .revision.json -> should recover r2 from verified .revisions/r2/committed.json
	srcRoot := filepath.Join(dir, "proj-rec", sourceDirName)
	if err := os.WriteFile(filepath.Join(srcRoot, revisionFileName), []byte("{corrupt"), 0o600); err != nil {
		t.Fatal(err)
	}
	tree, err := svc.Tree(ctx, "proj-rec")
	if err != nil || tree.Revision != 2 {
		t.Fatalf("expected recovery to r2, got %+v (err=%v)", tree, err)
	}

	// Now tamper with r1 and r2 committed trees so no revision passes digest verification -> fail closed!
	_ = os.WriteFile(filepath.Join(srcRoot, revisionsDirName, "r1", treeDirName, "README.md"), []byte("tampered"), 0o600)
	_ = os.WriteFile(filepath.Join(srcRoot, revisionsDirName, "r2", treeDirName, "main.go"), []byte("tampered"), 0o600)
	if _, err := svc.Tree(ctx, "proj-rec"); !errors.Is(err, ErrCorruptState) {
		t.Fatalf("expected ErrCorruptState fail-closed on tampered tree, got %v", err)
	}
	if _, err := svc.InitBlank(ctx, "proj-rec", "Rec", "u"); !errors.Is(err, ErrCorruptState) {
		t.Fatalf("expected InitBlank to refuse overwriting corrupt state, got %v", err)
	}
}

func TestPreMarkerCrashPlusCorruptMarkerDoesNotPromotePrepared(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	svc := NewService(dir, nil)
	if _, err := svc.InitBlank(ctx, "proj-prep", "Prep", "u"); err != nil {
		t.Fatal(err)
	}

	// Simulate crash after rename of r2 (r2/prepared.json exists, r2/committed.json does NOT)
	sentinel := errors.New("crash before marker")
	commitFailHook = func(stage string) error {
		if stage == "after_rename_before_marker" {
			return sentinel
		}
		return nil
	}
	_, err := svc.ApplyChangeset(ctx, "proj-prep", ChangesetRequest{
		ExpectedRevision: 1,
		Message:          "prepared only r2",
		Ops:              []ChangeOp{{Op: "upsert", Path: "README.md", Content: "prepared-only-r2"}},
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("expected sentinel, got %v", err)
	}
	commitFailHook = nil

	// Now ALSO corrupt .revision.json: with prepared-only r2 above r1, recovery must fail closed
	// with ErrCorruptState and never promote or overwrite potentially committed bytes.
	srcRoot := filepath.Join(dir, "proj-prep", sourceDirName)
	if err := os.WriteFile(filepath.Join(srcRoot, revisionFileName), []byte("{corrupt"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Tree(ctx, "proj-prep"); !errors.Is(err, ErrCorruptState) {
		t.Fatalf("expected ErrCorruptState on uncertain prepared-only r2 with corrupt marker, got %v", err)
	}
	if _, err := svc.ReadFile(ctx, "proj-prep", "README.md", 0); !errors.Is(err, ErrCorruptState) {
		t.Fatalf("expected ReadFile ErrCorruptState, got %v", err)
	}
	if _, err := svc.ApplyChangeset(ctx, "proj-prep", ChangesetRequest{
		ExpectedRevision: 1,
		Message:          "should refuse overwrite",
		Ops:              []ChangeOp{{Op: "upsert", Path: "README.md", Content: "overwrite"}},
	}); !errors.Is(err, ErrCorruptState) {
		t.Fatalf("expected ApplyChangeset ErrCorruptState, got %v", err)
	}
}

func TestAmbiguousPostCommitBeforeReceipt(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	svc := NewService(dir, nil)
	if _, err := svc.InitBlank(ctx, "proj-ambig", "Ambig", "u"); err != nil {
		t.Fatal(err)
	}

	// Simulate ambiguous error AFTER .revision.json advanced to r2, BEFORE r2/committed.json is written.
	ambigErr := errors.New("ambiguous post-commit io error")
	commitFailHook = func(stage string) error {
		if stage == "after_marker_before_commit_receipt" {
			return ambigErr
		}
		return nil
	}
	_, err := svc.ApplyChangeset(ctx, "proj-ambig", ChangesetRequest{
		ExpectedRevision: 1,
		Message:          "r2",
		Ops:              []ChangeOp{{Op: "upsert", Path: "README.md", Content: "committed-r2"}},
	})
	if !errors.Is(err, ambigErr) {
		t.Fatalf("expected ambiguous post-commit error, got %v", err)
	}
	commitFailHook = nil

	// Intact .revision.json + r2/prepared.json makes r2 authoritative and readable.
	tree, err := svc.Tree(ctx, "proj-ambig")
	if err != nil || tree.Revision != 2 {
		t.Fatalf("expected committed r2 to be visible, got %+v (err=%v)", tree, err)
	}
	fc, err := svc.ReadFile(ctx, "proj-ambig", "README.md", 0)
	if err != nil || fc.Content != "committed-r2" {
		t.Fatalf("expected committed-r2, got %+v (err=%v)", fc, err)
	}

	// Next commit at expectedRevision=2 finalizes r2/committed.json and advances cleanly to r3.
	rev3, err := svc.ApplyChangeset(ctx, "proj-ambig", ChangesetRequest{
		ExpectedRevision: 2,
		Message:          "r3",
		Ops:              []ChangeOp{{Op: "upsert", Path: "README.md", Content: "committed-r3"}},
	})
	if err != nil || rev3.Revision != 3 {
		t.Fatalf("expected r3, got %+v (err=%v)", rev3, err)
	}

	// Verify r2 remains in History, readable historically, diffable, and revertible after r3!
	hist, err := svc.History(ctx, "proj-ambig", 10)
	if err != nil || len(hist) != 3 || hist[0].Revision != 3 || hist[1].Revision != 2 || hist[2].Revision != 1 {
		t.Fatalf("expected history [3,2,1] with r2 preserved, got %+v (err=%v)", hist, err)
	}
	fc2, err := svc.ReadFile(ctx, "proj-ambig", "README.md", 2)
	if err != nil || fc2.Revision != 2 || fc2.Content != "committed-r2" {
		t.Fatalf("expected historical read of r2='committed-r2', got %+v (err=%v)", fc2, err)
	}
	diff, err := svc.Diff(ctx, "proj-ambig", 1, 2, "")
	if err != nil || len(diff.Files) != 1 {
		t.Fatalf("expected diff 1->2 for r2, got %+v (err=%v)", diff, err)
	}
	rev4, err := svc.Revert(ctx, "proj-ambig", 2, 3, "u", "http", "revert to r2")
	if err != nil || rev4.Revision != 4 {
		t.Fatalf("expected revert to r2 creating r4, got %+v (err=%v)", rev4, err)
	}
	fc4, err := svc.ReadFile(ctx, "proj-ambig", "README.md", 0)
	if err != nil || fc4.Content != "committed-r2" {
		t.Fatalf("expected reverted content 'committed-r2', got %+v (err=%v)", fc4, err)
	}
}
