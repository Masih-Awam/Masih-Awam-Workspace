package sourcefiles

import (
	"context"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
)

func TestSourceHeadAndSourceEventsWithDigest(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	bus := studio.NewEventBus()
	defer bus.Close()
	svc := NewService(dir, bus)

	head, err := svc.Head(ctx, "proj-head")
	if err != nil || head.Exists || head.Revision != 0 || head.TreeDigest != "" || head.ProjectID != "proj-head" {
		t.Fatalf("unexpected missing head: %+v err=%v", head, err)
	}
	if _, err := svc.Head(ctx, "../bad"); err == nil {
		t.Fatal("expected invalid project id error")
	}

	if _, err := svc.InitBlank(ctx, "proj-head", "Head App", "alice@example.com"); err != nil {
		t.Fatalf("InitBlank: %v", err)
	}
	head, err = svc.Head(ctx, "proj-head")
	if err != nil || !head.Exists || head.Revision != 1 || head.TreeDigest == "" {
		t.Fatalf("unexpected head after init: %+v err=%v", head, err)
	}

	ch, unsub := bus.Subscribe("proj-head")
	defer unsub()

	rev2, err := svc.ApplyChangeset(ctx, "proj-head", ChangesetRequest{
		ExpectedRevision: 1,
		Message:          "add file",
		Author:           "alice@example.com",
		Source:           "http",
		Ops:              []ChangeOp{{Op: "upsert", Path: "main.go", Content: "package main\n"}},
	})
	if err != nil {
		t.Fatalf("ApplyChangeset: %v", err)
	}
	evt := <-ch
	if evt.Type != "source.updated" || evt.Revision != rev2.Revision || evt.TreeDigest != rev2.TreeDigest {
		t.Fatalf("source.updated missing revision/treeDigest: %+v vs meta %+v", evt, rev2)
	}
	head, err = svc.Head(ctx, "proj-head")
	if err != nil || !head.Exists || head.Revision != rev2.Revision || head.TreeDigest != rev2.TreeDigest {
		t.Fatalf("Head mismatch after changeset: %+v err=%v (want %+v)", head, err, rev2)
	}

	ack, err := svc.ApplyCheckpoint(ctx, "proj-head", CheckpointRequest{
		IdempotencyKey:   "head-cp-1",
		ExpectedRevision: rev2.Revision,
		Message:          "checkpoint",
		Author:           "agent",
		Source:           "mcp",
		Ops:              []ChangeOp{{Op: "upsert", Path: "lib.go", Content: "package main\n"}},
	})
	if err != nil {
		t.Fatalf("ApplyCheckpoint: %v", err)
	}
	evt = <-ch
	if evt.Type != "source.updated" || evt.Revision != ack.CommittedRevision || evt.TreeDigest != ack.TreeDigest {
		t.Fatalf("checkpoint source.updated mismatch: %+v vs %+v", evt, ack)
	}

	rev4, err := svc.Revert(ctx, "proj-head", 1, ack.CommittedRevision, "alice@example.com", "http", "")
	if err != nil {
		t.Fatalf("Revert: %v", err)
	}
	evt = <-ch
	if evt.Type != "source.updated" || evt.Revision != rev4.Revision || evt.TreeDigest != rev4.TreeDigest {
		t.Fatalf("revert source.updated missing digest: %+v", evt)
	}

	// Resource events are emitted only after durable success.
	if _, err := svc.UpdateHandoff(ctx, "proj-head", "alice@example.com", HandoffUpdate{
		ExpectedRevision:   rev4.Revision,
		ExpectedTreeDigest: "wrong-digest",
	}); err == nil {
		t.Fatal("expected stale handoff rejection")
	}
	select {
	case evt := <-ch:
		t.Fatalf("failed handoff update must not publish an event: %+v", evt)
	default:
	}
	state, err := svc.UpdateHandoff(ctx, "proj-head", "alice@example.com", HandoffUpdate{
		ExpectedRevision:   rev4.Revision,
		ExpectedTreeDigest: rev4.TreeDigest,
		Progress:           "ready",
	})
	if err != nil {
		t.Fatalf("UpdateHandoff: %v", err)
	}
	evt = <-ch
	if evt.Type != "resource.updated" || evt.Resource != "handoff" || evt.Revision != state.Revision || evt.TreeDigest != state.TreeDigest {
		t.Fatalf("unexpected handoff resource event: %+v", evt)
	}

	if _, err := svc.SubmitReport(ctx, "proj-head", "agent", AgentReportInput{
		Revision: rev4.Revision - 1,
		TaskName: "stale",
		Status:   "skipped",
		Summary:  "stale",
	}); err == nil {
		t.Fatal("expected stale report rejection")
	}
	select {
	case evt := <-ch:
		t.Fatalf("failed report submission must not publish an event: %+v", evt)
	default:
	}
	rep, err := svc.SubmitReport(ctx, "proj-head", "agent", AgentReportInput{
		Revision:   rev4.Revision,
		TreeDigest: rev4.TreeDigest,
		TaskName:   "unit",
		Status:     "skipped",
		Summary:    "skipped",
	})
	if err != nil {
		t.Fatalf("SubmitReport: %v", err)
	}
	evt = <-ch
	if evt.Type != "resource.updated" || evt.Resource != "reports" || evt.Revision != rep.Revision || evt.TreeDigest != rep.TreeDigest {
		t.Fatalf("unexpected report resource event: %+v", evt)
	}
}
