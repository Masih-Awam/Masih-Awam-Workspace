package sourcefiles

import (
	"context"
	"errors"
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
