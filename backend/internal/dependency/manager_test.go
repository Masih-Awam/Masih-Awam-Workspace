package dependency

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func testValidator(req Request) (Request, string, *Error) {
	if err := ValidateRequest(req); err != nil {
		return req, "", err
	}
	switch req.TargetID {
	case "sqlite":
		return req, "1.2.3", nil
	case "nodejs":
		req.Profiles = append([]string(nil), req.Profiles...)
		return req, "26.15.1", nil
	default:
		return req, "", New(CodeUnknownTarget, PhasePreflight, "not found", "pick a catalog item", false, nil)
	}
}

func TestManagerLifecyclePersistenceRetryAndInterrupted(t *testing.T) {
	dir := t.TempDir()
	var mu sync.Mutex
	release := make(chan struct{})
	calls := map[string]int{}
	runner := func(ctx context.Context, req Request, rep Reporter) (Result, *Error) {
		mu.Lock()
		calls[req.TargetID]++
		call := calls[req.TargetID]
		mu.Unlock()
		rep.Phase(PhasePreflight)
		rep.Event("info", "starting "+req.TargetID)
		if call == 1 {
			select {
			case <-release:
			case <-ctx.Done():
				return Result{}, New(CodeInterrupted, PhasePreflight, "canceled", "", true, ctx.Err())
			}
			rep.Phase(PhaseHealth)
			rep.Event("info", "Bearer secret-token-value should be redacted")
			return Result{Version: "1.2.3"}, nil
		}
		return Result{}, nil
	}
	m, err := NewManager(dir, testValidator, runner)
	if err != nil {
		t.Fatal(err)
	}
	req := Request{Kind: KindConnector, TargetID: "sqlite", Action: ActionInstall}
	op, created, derr := m.Submit(req)
	if derr != nil || !created || op.ID == "" {
		t.Fatalf("submit: %+v created=%v err=%v", op, created, derr)
	}
	// Same request deduplicates to the active operation; differing action conflicts.
	dup, created2, derr := m.Submit(req)
	if derr != nil || created2 || dup.ID != op.ID {
		t.Fatalf("dedupe: %+v created=%v err=%v", dup, created2, derr)
	}
	if _, _, conflict := m.Submit(Request{Kind: KindConnector, TargetID: "sqlite", Action: ActionRepair}); conflict == nil || conflict.Code != CodeOperationConflict {
		t.Fatalf("expected conflict, got %v", conflict)
	}
	// Wait until running then release.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		cur, _ := m.Get(op.ID, 0, false)
		if cur.Status == StatusRunning {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	close(release)
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		cur, _ := m.Get(op.ID, 0, false)
		if cur.Status == StatusSucceeded {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	final, derr := m.Get(op.ID, 0, true)
	if derr != nil || final.Status != StatusSucceeded || final.ResolvedVersion != "1.2.3" {
		t.Fatalf("final: %+v err=%v", final, derr)
	}
	for _, ev := range final.Events {
		if strings.Contains(ev.Message, "secret-token-value") {
			t.Fatal("operation log leaked bearer credential")
		}
	}
	if _, _, err := m.Retry(op.ID); err == nil || err.Code != CodeNotRetryable {
		t.Fatalf("succeeded op must not be retryable: %v", err)
	}

	// Reload from disk preserves history.
	m2, err := NewManager(dir, testValidator, runner)
	if err != nil {
		t.Fatal(err)
	}
	loaded, derr := m2.Get(op.ID, 0, true)
	if derr != nil || loaded.Status != StatusSucceeded {
		t.Fatalf("reload: %+v err=%v", loaded, derr)
	}

	// A running operation persisted before restart is marked interrupted and retryable.
	now := time.Now().UTC()
	raw := `{"operations":[{"id":"op-interrupted","kind":"connector","targetId":"sqlite","action":"install","os":"linux","arch":"amd64","status":"running","phase":"download","createdAt":"` + now.Format(time.RFC3339) + `","updatedAt":"` + now.Format(time.RFC3339) + `","retryable":false,"latestSequence":0}]}`
	if err := os.WriteFile(filepath.Join(dir, "dependency-operations.json"), []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	m3, err := NewManager(dir, testValidator, func(context.Context, Request, Reporter) (Result, *Error) { return Result{}, nil })
	if err != nil {
		t.Fatal(err)
	}
	interrupted, derr := m3.Get("op-interrupted", 0, true)
	if derr != nil || interrupted.Status != StatusInterrupted || !interrupted.Retryable || interrupted.Error == nil || interrupted.Error.Code != CodeInterrupted {
		t.Fatalf("interrupted recovery: %+v err=%v", interrupted, derr)
	}
	// Retry links the prior operation and runs to success.
	retried, created, derr := m3.Retry("op-interrupted")
	if derr != nil || !created || retried.PreviousOperationID != "op-interrupted" || retried.ID == "op-interrupted" {
		t.Fatalf("retry: %+v created=%v err=%v", retried, created, derr)
	}
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		cur, _ := m3.Get(retried.ID, 0, false)
		if cur.Status == StatusSucceeded {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if cur, _ := m3.Get(retried.ID, 0, false); cur.Status != StatusSucceeded {
		t.Fatalf("retried operation did not succeed: %+v", cur)
	}
}

func TestManagerBlocksUnsupportedAndReportsStructuredFailure(t *testing.T) {
	dir := t.TempDir()
	runner := func(_ context.Context, req Request, rep Reporter) (Result, *Error) {
		rep.Phase(PhaseChecksum)
		if req.TargetID == "nodejs" {
			return Result{}, New(CodeTrustPinMissing, PhaseChecksum, "missing reviewed pin", "update manifest", false, nil)
		}
		return Result{Version: "1.2.3"}, nil
	}
	m, err := NewManager(dir, testValidator, runner)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, derr := m.Submit(Request{Kind: KindConnector, TargetID: "unknown", Action: ActionInstall}); derr == nil || derr.Code != CodeUnknownTarget {
		t.Fatalf("unknown target: %v", derr)
	}
	op, _, derr := m.Submit(Request{Kind: KindToolchain, TargetID: "nodejs", Action: ActionInstall})
	if derr != nil {
		t.Fatal(derr)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		cur, _ := m.Get(op.ID, 0, false)
		if cur.Status == StatusBlocked {
			if cur.Error == nil || cur.Error.Code != CodeTrustPinMissing || cur.Error.Remediation == "" {
				t.Fatalf("missing structured error: %+v", cur)
			}
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("operation did not reach blocked state")
}

func TestManagerBoundsLogsAndIncrementalSequence(t *testing.T) {
	dir := t.TempDir()
	const messageCount = 20
	lines := make([]string, 8)
	for i := range lines {
		lines[i] = strings.Repeat("x", 1000)
	}
	largeMessage := strings.Join(lines, "\n")
	runner := func(_ context.Context, _ Request, rep Reporter) (Result, *Error) {
		rep.Phase(PhaseDownload)
		for i := 0; i < messageCount; i++ {
			rep.Event("info", largeMessage)
		}
		return Result{Version: "1.2.3"}, nil
	}
	m, err := NewManager(dir, testValidator, runner)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	op, derr := m.SubmitAndWait(ctx, Request{Kind: KindConnector, TargetID: "sqlite", Action: ActionInstall})
	if derr != nil {
		t.Fatalf("operation failed or timed out before terminal completion: %v", derr)
	}
	full, getErr := m.Get(op.ID, 0, true)
	if getErr != nil {
		t.Fatalf("get completed operation: %v", getErr)
	}
	if full.Status != StatusSucceeded || full.Phase != PhaseComplete {
		t.Fatalf("operation terminal state = %s/%s, want %s/%s", full.Status, full.Phase, StatusSucceeded, PhaseComplete)
	}
	if !full.LogsTruncated {
		t.Fatal("expected log truncation marker")
	}
	if len(full.Events) == 0 || len(full.Events) >= messageCount {
		t.Fatalf("expected bounded nonempty event list below %d messages, got %d", messageCount, len(full.Events))
	}
	total := 0
	sawTruncationMarker := false
	var previous int64
	for _, ev := range full.Events {
		total += len(ev.Message)
		if ev.Sequence <= previous {
			t.Fatalf("event sequence not strictly increasing: %d after %d", ev.Sequence, previous)
		}
		previous = ev.Sequence
		if strings.Contains(ev.Message, "64 KiB limit reached") {
			sawTruncationMarker = true
		}
	}
	if !sawTruncationMarker {
		t.Fatal("expected explicit log truncation marker event")
	}
	if total > maxOperationLogBytes+256 {
		t.Fatalf("retained log bytes exceeded bound: %d", total)
	}
	mid := full.Events[len(full.Events)/2].Sequence
	incremental, incErr := m.Get(op.ID, mid, true)
	if incErr != nil {
		t.Fatalf("get incremental operation log: %v", incErr)
	}
	if len(incremental.Events) == 0 {
		t.Fatalf("expected events after cursor %d", mid)
	}
	for _, ev := range incremental.Events {
		if ev.Sequence <= mid {
			t.Fatalf("event %d leaked before cursor %d", ev.Sequence, mid)
		}
	}
	if incremental.LatestSequence != full.LatestSequence {
		t.Fatalf("latest sequence = %d, want %d", incremental.LatestSequence, full.LatestSequence)
	}
	reloaded, reloadErr := NewManager(dir, testValidator, nil)
	if reloadErr != nil {
		t.Fatalf("reload persisted manager state: %v", reloadErr)
	}
	t.Cleanup(func() { _ = reloaded.Close(context.Background()) })
	persisted, persistedErr := reloaded.Get(op.ID, 0, true)
	if persistedErr != nil {
		t.Fatalf("get persisted operation: %v", persistedErr)
	}
	if persisted.Status != StatusSucceeded || persisted.Phase != PhaseComplete || !persisted.LogsTruncated || persisted.LatestSequence != full.LatestSequence || len(persisted.Events) != len(full.Events) {
		t.Fatalf("persisted operation did not preserve terminal bounded state: status=%s phase=%s truncated=%v latest=%d/%d events=%d/%d", persisted.Status, persisted.Phase, persisted.LogsTruncated, persisted.LatestSequence, full.LatestSequence, len(persisted.Events), len(full.Events))
	}
}

func TestManagerStateWriteFailurePreventsAcceptance(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state-file")
	if err := os.WriteFile(dir, []byte("not a directory"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := NewManager(dir, testValidator, nil)
	if err == nil {
		t.Fatal("expected state directory error")
	}
	if !strings.Contains(err.Error(), "directory") {
		t.Fatalf("unexpected error: %v", err)
	}
}
