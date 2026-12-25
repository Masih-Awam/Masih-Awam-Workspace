package sourcefiles

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckoutPaginationVendorAndExclusions(t *testing.T) {
	ctx := context.Background()
	svc := NewService(t.TempDir(), nil)
	if _, err := svc.InitBlank(ctx, "proj-co", "CO", "u"); err != nil {
		t.Fatal(err)
	}

	// Add manifest, lockfile, explicit vendor/, and normal source
	_, err := svc.ApplyChangeset(ctx, "proj-co", ChangesetRequest{
		ExpectedRevision: 1,
		Message:          "add files",
		Ops: []ChangeOp{
			{Op: "upsert", Path: "go.mod", Content: "module example.com/app\n"},
			{Op: "upsert", Path: "go.sum", Content: "example.com/dep v1.0.0 h1:abc\n"},
			{Op: "upsert", Path: "vendor/dep/lib.go", Content: "package dep\n"},
			{Op: "upsert", Path: "main.go", Content: "package main\n"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Paginate with maxFiles=2
	page1, err := svc.Checkout(ctx, "proj-co", CheckoutRequest{MaxFiles: 2})
	if err != nil {
		t.Fatal(err)
	}
	if !page1.HasMore || page1.ReturnedFiles != 2 || page1.TotalFiles != 5 || page1.Revision != 2 {
		t.Fatalf("unexpected page1: %+v", page1)
	}
	page2, err := svc.Checkout(ctx, "proj-co", CheckoutRequest{Cursor: page1.NextCursor, MaxFiles: 2})
	if err != nil {
		t.Fatal(err)
	}
	if !page2.HasMore || page2.ReturnedFiles != 2 {
		t.Fatalf("unexpected page2: %+v", page2)
	}
	page3, err := svc.Checkout(ctx, "proj-co", CheckoutRequest{Cursor: page2.NextCursor, MaxFiles: 2})
	if err != nil {
		t.Fatal(err)
	}
	if page3.HasMore || page3.ReturnedFiles != 1 || page3.Files[0].Path != "vendor/dep/lib.go" {
		t.Fatalf("unexpected page3: %+v", page3)
	}
}

func TestCheckpointIdempotencyDigestsHandoffAndReports(t *testing.T) {
	ctx := context.Background()
	svc := NewService(t.TempDir(), nil)
	if _, err := svc.InitBlank(ctx, "proj-cp", "CP", "agent-a"); err != nil {
		t.Fatal(err)
	}

	readme, err := svc.ReadFile(ctx, "proj-cp", "README.md", 0)
	if err != nil {
		t.Fatal(err)
	}

	// Mismatched base digest rejected
	_, err = svc.ApplyCheckpoint(ctx, "proj-cp", CheckpointRequest{
		IdempotencyKey:      "cp-bad-digest",
		ExpectedRevision:    1,
		ExpectedBaseDigests: map[string]string{"README.md": "deadbeef"},
		Message:             "bad digest",
		Ops:                 []ChangeOp{{Op: "upsert", Path: "README.md", Content: "x"}},
	})
	if !errors.Is(err, ErrDigestMismatch) {
		t.Fatalf("expected ErrDigestMismatch, got %v", err)
	}

	// Valid checkpoint with handoff
	req := CheckpointRequest{
		IdempotencyKey:      "cp-1",
		ExpectedRevision:    1,
		ExpectedBaseDigests: map[string]string{"README.md": readme.SHA256},
		Message:             "Add main.go",
		Author:              "agent-a",
		Source:              "mcp",
		Ops:                 []ChangeOp{{Op: "upsert", Path: "main.go", Content: "package main\n"}},
		Handoff: &HandoffUpdate{
			SessionID: "sess-a",
			Goals:     []string{"Build CLI"},
			Progress:  "Added main.go",
			NextSteps: []string{"Add tests"},
		},
	}
	ack1, err := svc.ApplyCheckpoint(ctx, "proj-cp", req)
	if err != nil || ack1.CommittedRevision != 2 || ack1.Replayed {
		t.Fatalf("ApplyCheckpoint: ack=%+v err=%v", ack1, err)
	}

	// Idempotent replay with same key & payload returns Replayed=true at rev 2
	ackReplay, err := svc.ApplyCheckpoint(ctx, "proj-cp", req)
	if err != nil || !ackReplay.Replayed || ackReplay.CommittedRevision != 2 {
		t.Fatalf("expected idempotent replay, got ack=%+v err=%v", ackReplay, err)
	}

	// Conflicting reuse of same key with different payload rejected
	conflictReq := req
	conflictReq.Ops = []ChangeOp{{Op: "upsert", Path: "main.go", Content: "different"}}
	if _, err := svc.ApplyCheckpoint(ctx, "proj-cp", conflictReq); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("expected ErrIdempotencyConflict, got %v", err)
	}

	// Verify handoff persisted
	hs, ok, err := svc.GetHandoff(ctx, "proj-cp")
	if err != nil || !ok || hs.Revision != 2 || hs.Progress != "Added main.go" {
		t.Fatalf("unexpected handoff: %+v ok=%v err=%v", hs, ok, err)
	}

	// Stale report (revision 1) rejected
	if _, err := svc.SubmitReport(ctx, "proj-cp", "agent-a", AgentReportInput{
		Revision: 1,
		TaskName: "test",
		Status:   "passed",
		Summary:  "stale",
	}); !errors.Is(err, ErrStaleReport) {
		t.Fatalf("expected ErrStaleReport, got %v", err)
	}

	// Current report (revision 2) stamped AGENT_REPORTED, TrustedForPublish=false, artifact Quarantined=true
	rep, err := svc.SubmitReport(ctx, "proj-cp", "agent-a", AgentReportInput{
		Revision:   2,
		TreeDigest: ack1.TreeDigest,
		SessionID:  "sess-a",
		TaskName:   "go-test",
		Command:    "go test ./...",
		Status:     "passed",
		Summary:    "1 passed",
		Artifacts:  []QuarantinedArtifactRef{{Path: "out.bin", SizeBytes: 42}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Provenance != ProvenanceAgentReported || rep.TrustedForPublish || !rep.Artifacts[0].Quarantined {
		t.Fatalf("unexpected report provenance/quarantine: %+v", rep)
	}
}

func TestCheckpointInterruptedBeforeSidecarsAndReplayAfterNewerCommit(t *testing.T) {
	ctx := context.Background()
	rootDir := t.TempDir()
	svc := NewService(rootDir, nil)
	if _, err := svc.InitBlank(ctx, "proj-crash", "Crash", "agent-a"); err != nil {
		t.Fatal(err)
	}

	req1 := CheckpointRequest{
		IdempotencyKey:   "cp-crash-1",
		ExpectedRevision: 1,
		Message:          "add app.go",
		Author:           "agent-a",
		Ops:              []ChangeOp{{Op: "upsert", Path: "app.go", Content: "package app\n"}},
		Handoff: &HandoffUpdate{
			SessionID: "sess-1",
			Progress:  "r2 progress",
		},
	}

	// 1. Interrupt r2 right after .revision.json advances but before .checkpoints/ and .handoff.json sidecars are written.
	checkpointFailHook = func(stage string) error {
		if stage == "after_commit_before_sidecars" {
			return errors.New("simulated crash before sidecars")
		}
		return nil
	}
	t.Cleanup(func() { checkpointFailHook = nil })

	if _, err := svc.ApplyCheckpoint(ctx, "proj-crash", req1); err == nil {
		t.Fatal("expected simulated crash error")
	}
	checkpointFailHook = nil

	// Verify .checkpoints/ is absent, yet GetHandoff recovers r2 handoff from .revisions/r2/handoff.json.
	srcRoot, _ := svc.sourceRoot("proj-crash")
	cpFiles, _ := os.ReadDir(filepath.Join(srcRoot, checkpointsDirName))
	if len(cpFiles) != 0 {
		t.Fatalf("expected no sidecar checkpoints yet, got %d", len(cpFiles))
	}
	hs, ok, err := svc.GetHandoff(ctx, "proj-crash")
	if err != nil || !ok || hs.Revision != 2 || hs.Progress != "r2 progress" {
		t.Fatalf("expected GetHandoff to recover r2 handoff, got hs=%+v ok=%v err=%v", hs, ok, err)
	}

	// 2. Recreate service (no in-memory state).
	svc = NewService(rootDir, nil)

	// 3. Advance to r3 via ordinary ApplyChangeset WITHOUT retrying r2 and WITHOUT a replacement handoff.
	meta3, err := svc.ApplyChangeset(ctx, "proj-crash", ChangesetRequest{
		ExpectedRevision: 2,
		Message:          "ordinary r3 commit",
		Author:           "agent-b",
		Ops:              []ChangeOp{{Op: "upsert", Path: "other.go", Content: "package app\n"}},
	})
	if err != nil || meta3.Revision != 3 {
		t.Fatalf("expected ordinary r3 commit, got meta=%+v err=%v", meta3, err)
	}

	// 4. Resume/GetHandoff must retain r2 handoff (stale relative to r3 head).
	hsAfterR3, ok, err := svc.GetHandoff(ctx, "proj-crash")
	if err != nil || !ok || hsAfterR3.Revision != 2 || hsAfterR3.Progress != "r2 progress" {
		t.Fatalf("expected r2 handoff retained at r3, got hs=%+v ok=%v err=%v", hsAfterR3, ok, err)
	}

	// 5. Retry identical r2 checkpoint: must return r2 ack without another commit; tree stays at r3.
	ackReplay, err := svc.ApplyCheckpoint(ctx, "proj-crash", req1)
	if err != nil || !ackReplay.Replayed || ackReplay.CommittedRevision != 2 {
		t.Fatalf("expected replay at rev 2, got ack=%+v err=%v", ackReplay, err)
	}
	treeAfterReplay, err := svc.Tree(ctx, "proj-crash")
	if err != nil || treeAfterReplay.Revision != 3 {
		t.Fatalf("expected tree revision to remain 3, got %+v err=%v", treeAfterReplay, err)
	}

	// 6. Advance MaxRetainedRevisions + 2 revisions via ordinary ApplyChangeset so .revisions/r2 is pruned.
	curRev := treeAfterReplay.Revision
	for i := 0; i < MaxRetainedRevisions+2; i++ {
		nextMeta, cErr := svc.ApplyChangeset(ctx, "proj-crash", ChangesetRequest{
			ExpectedRevision: curRev,
			Message:          fmt.Sprintf("advance %d", i),
			Ops:              []ChangeOp{{Op: "upsert", Path: "counter.txt", Content: fmt.Sprintf("%d", i)}},
		})
		if cErr != nil {
			t.Fatalf("advance %d failed: %v", i, cErr)
		}
		curRev = nextMeta.Revision
	}
	if _, statErr := os.Stat(filepath.Join(srcRoot, revisionsDirName, revDirName(2))); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("expected .revisions/r2 to be pruned after retention, statErr=%v", statErr)
	}

	// GetHandoff and identical retry must STILL work after .revisions/r2 was pruned.
	hsPostPrune, ok, err := svc.GetHandoff(ctx, "proj-crash")
	if err != nil || !ok || hsPostPrune.Revision != 2 || hsPostPrune.Progress != "r2 progress" {
		t.Fatalf("expected r2 handoff preserved after pruning, got hs=%+v ok=%v err=%v", hsPostPrune, ok, err)
	}
	ackPostPrune, err := svc.ApplyCheckpoint(ctx, "proj-crash", req1)
	if err != nil || !ackPostPrune.Replayed || ackPostPrune.CommittedRevision != 2 {
		t.Fatalf("expected replay of r2 after pruning, got ack=%+v err=%v", ackPostPrune, err)
	}

	// 7. Persist a newer handoff at current revision, replay req1, and verify newer handoff is preserved.
	treeNow, err := svc.Tree(ctx, "proj-crash")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdateHandoff(ctx, "proj-crash", "agent-b", HandoffUpdate{
		ExpectedRevision:   treeNow.Revision,
		ExpectedTreeDigest: treeNow.TreeDigest,
		SessionID:          "sess-b",
		Progress:           "newer handoff progress",
	}); err != nil {
		t.Fatalf("UpdateHandoff failed: %v", err)
	}
	if _, err := svc.ApplyCheckpoint(ctx, "proj-crash", req1); err != nil {
		t.Fatalf("replay req1 after newer handoff failed: %v", err)
	}
	hsNewer, ok, err := svc.GetHandoff(ctx, "proj-crash")
	if err != nil || !ok || hsNewer.Revision != treeNow.Revision || hsNewer.Progress != "newer handoff progress" {
		t.Fatalf("expected newer handoff preserved, got hs=%+v ok=%v err=%v", hsNewer, ok, err)
	}

	// 8. Prepared/uncommitted r<N+1> dir with handoff.json must never be promoted by GetHandoff,
	//    and corrupt .checkpoints/<hash>.json must fail closed with ErrCorruptState.
	uncommittedRevDir := filepath.Join(srcRoot, revisionsDirName, revDirName(treeNow.Revision+1))
	if err := os.MkdirAll(uncommittedRevDir, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(uncommittedRevDir, revHandoffFileName), []byte(`{"projectId":"proj-crash","revision":999,"progress":"uncommitted"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	hsNoPromo, ok, err := svc.GetHandoff(ctx, "proj-crash")
	if err != nil || !ok || hsNoPromo.Revision != treeNow.Revision || hsNoPromo.Progress != "newer handoff progress" {
		t.Fatalf("expected uncommitted handoff not to be promoted, got hs=%+v ok=%v err=%v", hsNoPromo, ok, err)
	}

	cpPath := filepath.Join(srcRoot, checkpointsDirName, sha256Hex([]byte(req1.IdempotencyKey))+".json")
	if err := os.WriteFile(cpPath, []byte("{corrupt-json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ApplyCheckpoint(ctx, "proj-crash", req1); !errors.Is(err, ErrCorruptState) {
		t.Fatalf("expected ErrCorruptState for corrupt checkpoint sidecar, got %v", err)
	}
}

func TestCheckpointPrevalidationOversizedHandoffAndRequiredBaseDigests(t *testing.T) {
	ctx := context.Background()
	svc := NewService(t.TempDir(), nil)
	if _, err := svc.InitBlank(ctx, "proj-val", "Val", "agent-a"); err != nil {
		t.Fatal(err)
	}

	// Oversized handoff must fail BEFORE any source mutation.
	_, err := svc.ApplyCheckpoint(ctx, "proj-val", CheckpointRequest{
		IdempotencyKey:   "cp-oversize-handoff",
		ExpectedRevision: 1,
		Message:          "should not commit",
		Ops:              []ChangeOp{{Op: "upsert", Path: "new.go", Content: "package main\n"}},
		Handoff: &HandoffUpdate{
			Progress: strings.Repeat("x", maxHandoffBytes+100),
		},
	})
	if !errors.Is(err, ErrHandoffTooLarge) {
		t.Fatalf("expected ErrHandoffTooLarge, got %v", err)
	}
	tree, err := svc.Tree(ctx, "proj-val")
	if err != nil || tree.Revision != 1 {
		t.Fatalf("expected revision to remain 1 after oversized handoff, got rev=%d err=%v", tree.Revision, err)
	}

	// Existing file modification/deletion/rename requires ExpectedBaseDigests.
	if _, err := svc.ApplyCheckpoint(ctx, "proj-val", CheckpointRequest{
		IdempotencyKey:   "cp-missing-digest-upsert",
		ExpectedRevision: 1,
		Message:          "modify existing without digest",
		Ops:              []ChangeOp{{Op: "upsert", Path: "README.md", Content: "changed"}},
	}); !errors.Is(err, ErrDigestMismatch) {
		t.Fatalf("expected ErrDigestMismatch on existing upsert without digest, got %v", err)
	}
	if _, err := svc.ApplyCheckpoint(ctx, "proj-val", CheckpointRequest{
		IdempotencyKey:   "cp-missing-digest-delete",
		ExpectedRevision: 1,
		Message:          "delete existing without digest",
		Ops:              []ChangeOp{{Op: "delete", Path: "README.md"}},
	}); !errors.Is(err, ErrDigestMismatch) {
		t.Fatalf("expected ErrDigestMismatch on delete without digest, got %v", err)
	}
	if _, err := svc.ApplyCheckpoint(ctx, "proj-val", CheckpointRequest{
		IdempotencyKey:   "cp-missing-digest-rename",
		ExpectedRevision: 1,
		Message:          "rename existing without digest",
		Ops:              []ChangeOp{{Op: "rename", OldPath: "README.md", Path: "README2.md"}},
	}); !errors.Is(err, ErrDigestMismatch) {
		t.Fatalf("expected ErrDigestMismatch on rename without digest, got %v", err)
	}
	if _, err := svc.ApplyCheckpoint(ctx, "proj-val", CheckpointRequest{
		IdempotencyKey:      "cp-nonempty-digest-new",
		ExpectedRevision:    1,
		ExpectedBaseDigests: map[string]string{"brandnew.txt": "deadbeef"},
		Message:             "non-empty digest for non-existent path",
		Ops:                 []ChangeOp{{Op: "upsert", Path: "brandnew.txt", Content: "hi"}},
	}); !errors.Is(err, ErrDigestMismatch) {
		t.Fatalf("expected ErrDigestMismatch for non-empty digest on missing path, got %v", err)
	}
}

func TestCheckoutCursorPinnedAcrossConcurrentCommitAndErrors(t *testing.T) {
	ctx := context.Background()
	svc := NewService(t.TempDir(), nil)
	if _, err := svc.InitBlank(ctx, "proj-cur", "Cur", "u"); err != nil {
		t.Fatal(err)
	}
	_, err := svc.ApplyChangeset(ctx, "proj-cur", ChangesetRequest{
		ExpectedRevision: 1,
		Message:          "add files",
		Ops: []ChangeOp{
			{Op: "upsert", Path: "b.txt", Content: "bbbb"},
			{Op: "upsert", Path: "c.txt", Content: "cccc"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	page1, err := svc.Checkout(ctx, "proj-cur", CheckoutRequest{MaxFiles: 2})
	if err != nil || !page1.HasMore || page1.Revision != 2 {
		t.Fatalf("unexpected page1: %+v err=%v", page1, err)
	}

	// Concurrent commit r3 while paginating r2.
	_, err = svc.ApplyChangeset(ctx, "proj-cur", ChangesetRequest{
		ExpectedRevision: 2,
		Message:          "concurrent r3",
		Ops: []ChangeOp{
			{Op: "upsert", Path: "a.txt", Content: "new-r3"},
			{Op: "upsert", Path: "z.txt", Content: "new-r3-z"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Continuation with page1.NextCursor must stay pinned to r2 and its exact treeDigest.
	page2, err := svc.Checkout(ctx, "proj-cur", CheckoutRequest{Cursor: page1.NextCursor, MaxFiles: 2})
	if err != nil {
		t.Fatalf("page2 failed: %v", err)
	}
	if page2.Revision != 2 || page2.TreeDigest != page1.TreeDigest || page2.HasMore || page2.ReturnedFiles != 1 || page2.Files[0].Path != "c.txt" {
		t.Fatalf("expected pinned r2 page2 with c.txt, got %+v", page2)
	}

	// Invalid cursor & mismatched revision rejected.
	if _, err := svc.Checkout(ctx, "proj-cur", CheckoutRequest{Cursor: "not-valid-base64!"}); !errors.Is(err, ErrInvalidCursor) {
		t.Fatalf("expected ErrInvalidCursor, got %v", err)
	}
	if _, err := svc.Checkout(ctx, "proj-cur", CheckoutRequest{Revision: 3, Cursor: page1.NextCursor}); !errors.Is(err, ErrInvalidCursor) {
		t.Fatalf("expected ErrInvalidCursor on mismatched revision, got %v", err)
	}

	// First file exceeding MaxBytes returns ErrCheckoutBudgetExceeded.
	if _, err := svc.Checkout(ctx, "proj-cur", CheckoutRequest{MaxBytes: 1}); !errors.Is(err, ErrCheckoutBudgetExceeded) {
		t.Fatalf("expected ErrCheckoutBudgetExceeded, got %v", err)
	}
}

func TestHandoffUpdateStaleAndReportValidation(t *testing.T) {
	ctx := context.Background()
	svc := NewService(t.TempDir(), nil)
	meta, err := svc.InitBlank(ctx, "proj-hr", "HR", "agent-a")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := svc.UpdateHandoff(ctx, "proj-hr", "agent-a", HandoffUpdate{
		ExpectedRevision:   99,
		ExpectedTreeDigest: meta.TreeDigest,
		Progress:           "stale rev",
	}); !errors.Is(err, ErrStaleHandoff) {
		t.Fatalf("expected ErrStaleHandoff for wrong revision, got %v", err)
	}
	if _, err := svc.UpdateHandoff(ctx, "proj-hr", "agent-a", HandoffUpdate{
		ExpectedRevision:   meta.Revision,
		ExpectedTreeDigest: "wrong-digest",
		Progress:           "stale digest",
	}); !errors.Is(err, ErrStaleHandoff) {
		t.Fatalf("expected ErrStaleHandoff for wrong digest, got %v", err)
	}
	if _, err := svc.UpdateHandoff(ctx, "proj-hr", "agent-a", HandoffUpdate{
		ExpectedRevision:   meta.Revision,
		ExpectedTreeDigest: meta.TreeDigest,
		Progress:           "aligned",
	}); err != nil {
		t.Fatalf("expected UpdateHandoff to succeed with exact revision/digest: %v", err)
	}

	// Report validation: missing/mismatched TreeDigest, passed+nonzero ExitCode, oversized metadata.
	if _, err := svc.SubmitReport(ctx, "proj-hr", "agent-a", AgentReportInput{
		Revision: meta.Revision,
		TaskName: "test",
		Status:   "passed",
		Summary:  "missing digest",
	}); !errors.Is(err, ErrStaleReport) {
		t.Fatalf("expected ErrStaleReport for missing treeDigest, got %v", err)
	}
	if _, err := svc.SubmitReport(ctx, "proj-hr", "agent-a", AgentReportInput{
		Revision:   meta.Revision,
		TreeDigest: "wrong",
		TaskName:   "test",
		Status:     "passed",
		Summary:    "wrong digest",
	}); !errors.Is(err, ErrStaleReport) {
		t.Fatalf("expected ErrStaleReport for wrong treeDigest, got %v", err)
	}
	if _, err := svc.SubmitReport(ctx, "proj-hr", "agent-a", AgentReportInput{
		Revision:   meta.Revision,
		TreeDigest: meta.TreeDigest,
		TaskName:   "test",
		Status:     "passed",
		ExitCode:   1,
		Summary:    "inconsistent",
	}); !errors.Is(err, ErrInvalidReport) {
		t.Fatalf("expected ErrInvalidReport for passed with exitCode=1, got %v", err)
	}
	if _, err := svc.SubmitReport(ctx, "proj-hr", "agent-a", AgentReportInput{
		Revision:   meta.Revision,
		TreeDigest: meta.TreeDigest,
		TaskName:   strings.Repeat("t", 129),
		Status:     "passed",
		Summary:    "too long taskName",
	}); !errors.Is(err, ErrInvalidReport) {
		t.Fatalf("expected ErrInvalidReport for oversized taskName, got %v", err)
	}
}
