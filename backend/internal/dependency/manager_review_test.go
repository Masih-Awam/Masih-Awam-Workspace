package dependency

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
)

func r74Validator(req Request) (Request, string, *Error) {
	if err := ValidateRequest(req); err != nil {
		return req, "", err
	}
	if req.TargetID == "" || req.TargetID == "unknown" {
		return req, "", New(CodeUnknownTarget, PhasePreflight, "not found", "pick a catalog item", false, nil)
	}
	req.Profiles = append([]string(nil), req.Profiles...)
	return req, "1.0.0", nil
}

func r74WaitForOperation(t *testing.T, m *Manager, id string, want Status, timeout time.Duration) Operation {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		op, derr := m.Get(id, 0, true)
		if derr == nil && op.Status == want {
			return op
		}
		time.Sleep(5 * time.Millisecond)
	}
	op, _ := m.Get(id, 0, true)
	t.Fatalf("operation %s did not reach status %s in %s: %+v", id, want, timeout, op)
	return Operation{}
}

func TestManagerCloseCancelsActiveQueuesAndRestartRecovers(t *testing.T) {
	dir := t.TempDir()
	started := make(chan string, 4)
	cancelled := make(chan string, 4)
	var startedMu sync.Mutex
	startedTargets := map[string]bool{}
	runner := func(ctx context.Context, req Request, rep Reporter) (Result, *Error) {
		startedMu.Lock()
		startedTargets[req.TargetID] = true
		startedMu.Unlock()
		started <- req.TargetID
		rep.Event("info", "working on "+req.TargetID)
		select {
		case <-ctx.Done():
			cancelled <- req.TargetID
			return Result{}, New(CodeInterrupted, PhaseDownload, "canceled by shutdown", "", true, ctx.Err())
		case <-time.After(10 * time.Second):
			return Result{Version: "1.0.0"}, nil
		}
	}
	m, err := NewManager(dir, r74Validator, runner)
	if err != nil {
		t.Fatal(err)
	}
	reqs := []Request{
		{Kind: KindToolchain, TargetID: "alpha", Action: ActionInstall},
		{Kind: KindToolchain, TargetID: "beta", Action: ActionInstall},
		{Kind: KindToolchain, TargetID: "gamma", Action: ActionInstall},
	}
	ids := make([]string, 0, len(reqs))
	for _, req := range reqs {
		op, created, derr := m.Submit(req)
		if derr != nil || !created {
			t.Fatalf("submit %s: created=%v err=%v", req.TargetID, created, derr)
		}
		ids = append(ids, op.ID)
	}
	r74WaitForOperation(t, m, ids[0], StatusRunning, 2*time.Second)
	r74WaitForOperation(t, m, ids[1], StatusRunning, 2*time.Second)
	r74WaitForOperation(t, m, ids[2], StatusQueued, 2*time.Second)

	closeCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := m.Close(closeCtx); err != nil {
		t.Fatalf("Close did not drain active operations: %v", err)
	}
	close(cancelled)
	cancelledTargets := map[string]bool{}
	for target := range cancelled {
		cancelledTargets[target] = true
	}
	if !cancelledTargets["alpha"] || !cancelledTargets["beta"] {
		t.Fatalf("active operations did not observe cancellation: %v", cancelledTargets)
	}
	startedMu.Lock()
	if startedTargets["gamma"] {
		startedMu.Unlock()
		t.Fatal("queued operation gamma must not start after shutdown begins")
	}
	startedMu.Unlock()

	for i, id := range ids {
		op, derr := m.Get(id, 0, true)
		if derr != nil || op.Status != StatusInterrupted || !op.Retryable || op.Error == nil || op.Error.Code != CodeInterrupted {
			t.Fatalf("operation %d (%s) not durably interrupted: %+v err=%v", i, id, op, derr)
		}
	}
	if _, _, derr := m.Submit(Request{Kind: KindToolchain, TargetID: "delta", Action: ActionInstall}); derr == nil || derr.Code != CodeSandboxUnavailable {
		t.Fatalf("Submit after Close must be rejected while shutting down, got %v", derr)
	}

	// Restart: interrupted operations survive with failed/queued/active states, and queued one can be retried.
	m2, err := NewManager(dir, r74Validator, func(_ context.Context, _ Request, _ Reporter) (Result, *Error) {
		return Result{Version: "1.0.0"}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = m2.Close(ctx)
	}()
	for _, id := range ids {
		op, derr := m2.Get(id, 0, true)
		if derr != nil || op.Status != StatusInterrupted || !op.Retryable {
			t.Fatalf("persisted interrupted op %s not recovered: %+v err=%v", id, op, derr)
		}
	}
	retried, created, derr := m2.Retry(ids[2])
	if derr != nil || !created || retried.PreviousOperationID != ids[2] || retried.ID == ids[2] {
		t.Fatalf("retry queued interrupted op: %+v created=%v err=%v", retried, created, derr)
	}
	r74WaitForOperation(t, m2, retried.ID, StatusSucceeded, 2*time.Second)
}

func TestManagerActorScopedHistoryConflictAndRedaction(t *testing.T) {
	dir := t.TempDir()
	release := make(chan struct{})
	const bearer = "super-secret-token-123"
	const password = "hunter2-very-secret"
	runner := func(ctx context.Context, req Request, rep Reporter) (Result, *Error) {
		rep.Event("info", "Authorization: Bearer "+bearer)
		rep.Event("warn", "password="+password)
		<-release
		if req.Action == ActionInstall {
			return Result{}, New(CodeDependencyInstallFailed, PhaseDependencies,
				"install failed with Bearer "+bearer, "check password="+password, true,
				errors.New("upstream saw Authorization: Bearer "+bearer))
		}
		return Result{Version: "1.0.0"}, nil
	}
	m, err := NewManager(dir, r74Validator, runner)
	if err != nil {
		t.Fatal(err)
	}
	req := Request{Kind: KindToolchain, TargetID: "sqlite", Action: ActionInstall}
	opA, created, derr := m.Submit(req, "user-a")
	if derr != nil || !created || opA.ActorID != "user-a" {
		t.Fatalf("submit as A: %+v created=%v err=%v", opA, created, derr)
	}
	// Same-actor duplicate deduplicates; different actor cannot observe/dedupe/conflict-spoof.
	dup, createdDup, derr := m.Submit(req, "user-a")
	if derr != nil || createdDup || dup.ID != opA.ID {
		t.Fatalf("same-actor dedupe: %+v created=%v err=%v", dup, createdDup, derr)
	}
	if _, _, derr := m.Submit(req, "user-b"); derr == nil || derr.Code != CodeOperationConflict {
		t.Fatalf("cross-actor submit must conflict without leaking operation details, got %v", derr)
	}
	if listB, derr := m.List(KindToolchain, "", 20, "user-b"); derr != nil || len(listB) != 0 {
		t.Fatalf("actor B must not see actor A operations: %+v err=%v", listB, derr)
	}
	if listA, derr := m.List(KindToolchain, "", 20, "user-a"); derr != nil || len(listA) != 1 || listA[0].ID != opA.ID || listA[0].ActorID != "user-a" {
		t.Fatalf("actor A list mismatch: %+v err=%v", listA, derr)
	}
	if listInternal, derr := m.List(KindToolchain, "", 20); derr != nil || len(listInternal) != 1 {
		t.Fatalf("internal wildcard list mismatch: %+v err=%v", listInternal, derr)
	}
	if _, derr := m.Get(opA.ID, 0, true, "user-b"); derr == nil || derr.Code != CodeOperationNotFound {
		t.Fatalf("actor B get must be hidden as not found, got %v", derr)
	}
	if _, _, derr := m.Retry(opA.ID, "user-b"); derr == nil || derr.Code != CodeOperationNotFound {
		t.Fatalf("actor B retry must be hidden as not found, got %v", derr)
	}

	close(release)
	r74WaitForOperation(t, m, opA.ID, StatusFailed, 2*time.Second)
	fullA, derr := m.Get(opA.ID, 0, true, "user-a")
	if derr != nil || fullA.Error == nil || fullA.Error.Code != CodeDependencyInstallFailed {
		t.Fatalf("actor A result mismatch: %+v err=%v", fullA, derr)
	}
	raw, err := json.Marshal(fullA)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{bearer, password} {
		if strings.Contains(string(raw), secret) {
			t.Fatalf("serialized actor A operation leaked %q: %s", secret, raw)
		}
		for _, ev := range fullA.Events {
			if strings.Contains(ev.Message, secret) {
				t.Fatalf("event leaked %q: %q", secret, ev.Message)
			}
		}
	}
	if fullA.Error == nil || strings.Contains(fullA.Error.Message, bearer) || strings.Contains(fullA.Error.Remediation, password) {
		t.Fatalf("structured error leaked secret: %+v", fullA.Error)
	}
	if listB, _ := m.List(KindToolchain, "", 20, "user-b"); len(listB) != 0 {
		t.Fatalf("actor B must not see completed actor A operation: %+v", listB)
	}
	if _, derr := m.Get(opA.ID, 0, true, "user-b"); derr == nil || derr.Code != CodeOperationNotFound {
		t.Fatalf("actor B can read completed A operation: %v", derr)
	}
	closeCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := m.Close(closeCtx); err != nil {
		t.Fatal(err)
	}

	// Persisted actor ownership survives restart and stays private.
	reloaded, err := NewManager(dir, r74Validator, runner)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = reloaded.Close(ctx)
	}()
	got, derr := reloaded.Get(opA.ID, 0, true, "user-a")
	if derr != nil || got.ActorID != "user-a" || got.Status != StatusFailed {
		t.Fatalf("reloaded actor op mismatch: %+v err=%v", got, derr)
	}
	if _, derr := reloaded.Get(opA.ID, 0, true, "user-b"); derr == nil || derr.Code != CodeOperationNotFound {
		t.Fatalf("reloaded actor op visible to B: %v", derr)
	}
}
