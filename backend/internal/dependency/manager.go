package dependency

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

const (
	maxRetainedOperations = 20
	maxOperationLogBytes  = 64 << 10
	operationRetention    = 7 * 24 * time.Hour
	maxConcurrentOps      = 2
	maxQueuedOperations   = 32
	operationTimeout      = 25 * time.Minute
)

// Validator resolves and validates a client request against the reviewed backend catalog.
// It must never trust a client-provided URL, version, hash or command.
type Validator func(req Request) (normalized Request, targetVersion string, derr *Error)

// Runner executes the real install/update/repair using shared sandbox services.
type Runner func(ctx context.Context, req Request, rep Reporter) (Result, *Error)

// Manager is the single server-owned dependency operation lifecycle.
type Manager struct {
	mu        sync.Mutex
	cond      *sync.Cond
	stateDir  string
	statePath string
	validator Validator
	runner    Runner
	ops       map[string]*Operation
	order     []string
	queue     []string
	active    map[string]bool
	activeN   int
	waiters   map[string][]chan struct{}
	logBytes  map[string]int
	closed    bool
	stateErr  error
	ctx       context.Context
	cancel    context.CancelFunc
	wg        sync.WaitGroup
}

// NewManager loads persisted operations, marks incomplete work interrupted and starts the scheduler.
func NewManager(stateDir string, validator Validator, runner Runner) (*Manager, error) {
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		return nil, fmt.Errorf("create dependency operation directory: %w", err)
	}
	// Verify diagnostics storage is writable before accepting operations.
	probe, err := os.CreateTemp(stateDir, ".state-probe-*")
	if err != nil {
		return nil, fmt.Errorf("dependency operation directory is not writable: %w", err)
	}
	name := probe.Name()
	_ = probe.Close()
	_ = os.Remove(name)

	rootCtx, rootCancel := context.WithCancel(context.Background())
	m := &Manager{
		stateDir:  stateDir,
		statePath: filepath.Join(stateDir, "dependency-operations.json"),
		validator: validator,
		runner:    runner,
		ops:       map[string]*Operation{},
		active:    map[string]bool{},
		waiters:   map[string][]chan struct{}{},
		logBytes:  map[string]int{},
		ctx:       rootCtx,
		cancel:    rootCancel,
	}
	m.cond = sync.NewCond(&m.mu)
	if err := m.load(); err != nil {
		return nil, err
	}
	m.reconcileLocked()
	if err := m.saveLocked(); err != nil {
		slog.Warn("persist reconciled dependency operations failed", "err", err)
	}
	m.wg.Add(1)
	go m.dispatch()
	return m, nil
}

// Close cancels active/queued operations, terminates contained subprocesses through context
// cancellation, drains workers, and durably marks interrupted operations while preserving
// the last healthy dependency revision.
func (m *Manager) Close(ctx context.Context) error {
	if m == nil {
		return nil
	}
	now := time.Now().UTC()
	m.mu.Lock()
	if !m.closed {
		m.closed = true
		if m.cancel != nil {
			m.cancel()
		}
		for _, id := range m.queue {
			op := m.ops[id]
			if op == nil || (op.Status != StatusQueued && op.Status != StatusRunning) {
				continue
			}
			op.Status = StatusInterrupted
			op.Phase = PhaseRollback
			op.UpdatedAt = now
			op.FinishedAt = &now
			op.Retryable = true
			op.Error = &ErrorInfo{
				Code:        CodeInterrupted,
				Phase:       PhaseRollback,
				Message:     "The Workspace shut down before this operation started. The last healthy revision remains active.",
				Remediation: "Review the operation log, then Retry or Repair from Workspace Settings.",
				Retryable:   true,
			}
			m.appendEventLocked(op, "warn", "Queued operation interrupted by Workspace shutdown; last healthy revision preserved.")
			m.finishWaitersLocked(id)
		}
		m.queue = nil
		_ = m.saveLocked()
	}
	m.cond.Broadcast()
	m.mu.Unlock()
	done := make(chan struct{})
	go func() {
		m.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

type persistedOperations struct {
	Operations []Operation `json:"operations"`
}

func (m *Manager) load() error {
	raw, err := os.ReadFile(m.statePath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return New(CodeStateReadFailed, PhaseResolve, "Dependency operation history could not be read.", "Check permissions on the Workspace state directory.", false, err)
	}
	var wrapped persistedOperations
	if err := json.Unmarshal(raw, &wrapped); err != nil {
		// Keep a corrupt history file aside rather than crashing the Workspace or silently overwriting evidence.
		_ = os.Rename(m.statePath, m.statePath+".corrupt-"+time.Now().UTC().Format("20060102T150405Z"))
		return nil
	}
	for i := range wrapped.Operations {
		op := wrapped.Operations[i]
		if op.ID == "" {
			continue
		}
		copyOp := op
		if copyOp.LatestSequence == 0 && len(copyOp.Events) > 0 {
			copyOp.LatestSequence = copyOp.Events[len(copyOp.Events)-1].Sequence
		}
		m.ops[copyOp.ID] = &copyOp
		m.order = append(m.order, copyOp.ID)
		for _, ev := range copyOp.Events {
			m.logBytes[copyOp.ID] += len(ev.Message)
		}
	}
	return nil
}

func (m *Manager) reconcileLocked() {
	now := time.Now().UTC()
	changed := false
	for _, id := range m.order {
		op := m.ops[id]
		if op.Status == StatusQueued || op.Status == StatusRunning {
			op.Status = StatusInterrupted
			op.Phase = PhaseRollback
			op.FinishedAt = &now
			op.UpdatedAt = now
			op.Retryable = true
			op.Error = &ErrorInfo{
				Code:        CodeInterrupted,
				Phase:       PhaseRollback,
				Message:     "The Workspace restarted before this operation finished. The last healthy revision remains active.",
				Remediation: "Review the operation log, then Retry or Repair from Workspace Settings.",
				Retryable:   true,
			}
			m.appendEventLocked(op, "warn", "Operation interrupted by Workspace restart; last healthy revision preserved.")
			changed = true
		}
	}
	if m.pruneLocked(time.Now().UTC()) {
		changed = true
	}
	_ = changed
}

func (m *Manager) pruneLocked(now time.Time) bool {
	// Keep all active/queued operations and at most the last 20 terminal operations within 7 days.
	terminal := make([]string, 0, len(m.order))
	for _, id := range m.order {
		op := m.ops[id]
		if op.Status != StatusRunning && op.Status != StatusQueued {
			terminal = append(terminal, id)
		}
	}
	remove := map[string]bool{}
	for i, id := range terminal {
		op := m.ops[id]
		tooOld := op.FinishedAt != nil && now.Sub(*op.FinishedAt) > operationRetention
		tooMany := len(terminal)-i > maxRetainedOperations
		if tooOld || tooMany {
			remove[id] = true
		}
	}
	if len(remove) == 0 {
		return false
	}
	nextOrder := make([]string, 0, len(m.order))
	for _, id := range m.order {
		if remove[id] {
			delete(m.ops, id)
			delete(m.logBytes, id)
			continue
		}
		nextOrder = append(nextOrder, id)
	}
	m.order = nextOrder
	return true
}

func (m *Manager) saveLocked() error {
	list := make([]Operation, 0, len(m.order))
	for _, id := range m.order {
		if op := m.ops[id]; op != nil {
			list = append(list, *op)
		}
	}
	raw, err := json.MarshalIndent(persistedOperations{Operations: list}, "", "  ")
	if err != nil {
		return err
	}
	tmp := m.statePath + ".tmp-" + randomID(4)
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(raw); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, m.statePath); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	m.stateErr = nil
	return nil
}

func randomID(nBytes int) string {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%x", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}

func targetKey(op *Operation) string { return string(op.Kind) + ":" + op.TargetID }

func (m *Manager) submitLocked(req Request, previous, actor string) (*Operation, bool, *Error) {
	if m.closed {
		return nil, false, New(CodeSandboxUnavailable, PhasePreflight, "Dependency operations are shutting down.", "Restart the Workspace and try again.", true, nil)
	}
	if m.stateErr != nil {
		return nil, false, New(CodeStateWriteFailed, PhasePreflight, "Dependency operation history is not writable.", "Fix permissions on the Workspace state directory and retry.", false, m.stateErr)
	}
	for _, id := range m.order {
		op := m.ops[id]
		if op == nil || (op.Status != StatusRunning && op.Status != StatusQueued) {
			continue
		}
		if targetKey(op) != targetKey(&Operation{Kind: req.Kind, TargetID: req.TargetID}) {
			continue
		}
		if actor != "" && op.ActorID != actor {
			return nil, false, New(CodeOperationConflict, PhasePreflight, "Another signed-in workspace member has an operation active for this item.", "Wait for the active operation to complete before retrying.", true, nil)
		}
		if sameRequest(op, req) {
			copyOp := cloneOperation(op)
			return &copyOp, false, nil
		}
		return nil, false, New(CodeOperationConflict, PhasePreflight, "A different operation is already active for this item.", "Wait for the active operation to complete before requesting different profiles.", true, nil)
	}
	if len(m.queue)+m.activeN >= maxQueuedOperations+maxConcurrentOps {
		return nil, false, New(CodeBusy, PhasePreflight, "Too many dependency operations are queued.", "Wait for current operations to finish and try again.", true, nil)
	}
	now := time.Now().UTC()
	op := &Operation{
		ID:                  "op-" + randomID(12),
		Kind:                req.Kind,
		TargetID:            req.TargetID,
		Action:              req.Action,
		RequestedProfiles:   append([]string(nil), req.Profiles...),
		OS:                  runtime.GOOS,
		Arch:                runtime.GOARCH,
		Status:              StatusQueued,
		Phase:               PhasePreflight,
		CreatedAt:           now,
		UpdatedAt:           now,
		ActorID:             actor,
		PreviousOperationID: previous,
	}
	m.ops[op.ID] = op
	m.order = append(m.order, op.ID)
	m.queue = append(m.queue, op.ID)
	m.appendEventLocked(op, "info", "Operation queued.")
	if err := m.saveLocked(); err != nil {
		delete(m.ops, op.ID)
		m.order = m.order[:len(m.order)-1]
		m.queue = m.queue[:len(m.queue)-1]
		m.stateErr = err
		return nil, false, New(CodeStateWriteFailed, PhasePersist, "Dependency operation could not be persisted.", "Check permissions and free space in the Workspace state directory.", false, err)
	}
	copyOp := cloneOperation(op)
	return &copyOp, true, nil
}

func sameRequest(op *Operation, req Request) bool {
	if op.Action != req.Action || len(op.RequestedProfiles) != len(req.Profiles) {
		return false
	}
	for i := range req.Profiles {
		if op.RequestedProfiles[i] != req.Profiles[i] {
			return false
		}
	}
	return true
}

func cloneOperation(op *Operation) Operation {
	copyOp := *op
	copyOp.RequestedProfiles = append([]string(nil), op.RequestedProfiles...)
	copyOp.ResolvedProfiles = append([]string(nil), op.ResolvedProfiles...)
	copyOp.Events = append([]Event(nil), op.Events...)
	if op.Error != nil {
		e := *op.Error
		copyOp.Error = &e
	}
	return copyOp
}

func actorArgument(actor []string) (string, bool) {
	if len(actor) == 0 {
		return "", false
	}
	value := strings.TrimSpace(actor[0])
	return value, value != ""
}

// Submit validates a request against the reviewed catalog and queues or deduplicates it.
// When an actor is supplied, operations are bound to that actor for isolated reads/retries.
func (m *Manager) Submit(req Request, actorArg ...string) (Operation, bool, *Error) {
	if err := ValidateRequest(req); err != nil {
		return Operation{}, false, err
	}
	actor, _ := actorArgument(actorArg)
	m.mu.Lock()
	defer m.mu.Unlock()
	// Serialize validation under the manager lock: validators only read in-memory catalog metadata.
	if m.validator == nil {
		return Operation{}, false, New(CodeInvalidRequest, PhasePreflight, "Dependency catalog is not configured.", "Restart the Workspace.", false, nil)
	}
	normalized, version, derr := m.validator(req)
	if derr != nil {
		return Operation{}, false, derr
	}
	op, created, derr := m.submitLocked(normalized, "", actor)
	if derr != nil {
		return Operation{}, false, derr
	}
	if !created {
		return *op, false, nil
	}
	op.RequestedVersion = version
	op.ResolvedVersion = version
	m.cond.Signal()
	return *op, true, nil
}

// SubmitAndWait preserves the existing synchronous install endpoints while using the shared operation lifecycle.
func (m *Manager) SubmitAndWait(ctx context.Context, req Request) (Operation, *Error) {
	actor := ActorFromContext(ctx)
	var op Operation
	var created bool
	var derr *Error
	if actor != "" {
		op, created, derr = m.Submit(req, actor)
	} else {
		op, created, derr = m.Submit(req)
	}
	_ = created
	if derr != nil {
		return Operation{}, derr
	}
	done := m.waitChan(op.ID)
	select {
	case <-done:
		var final Operation
		var getErr *Error
		if actor != "" {
			final, getErr = m.Get(op.ID, 0, true, actor)
		} else {
			final, getErr = m.Get(op.ID, 0, true)
		}
		if getErr != nil {
			return Operation{}, getErr
		}
		if final.Status == StatusFailed || final.Status == StatusBlocked || final.Status == StatusInterrupted {
			if final.Error != nil {
				return final, &Error{Code: final.Error.Code, Phase: final.Error.Phase, Message: final.Error.Message, Remediation: final.Error.Remediation, Retryable: final.Error.Retryable, Target: final.TargetID}
			}
			return final, New(CodeFailed, final.Phase, "Dependency operation failed.", "Review the operation log in Workspace Settings.", false, nil)
		}
		return final, nil
	case <-ctx.Done():
		return op, New(CodeSandboxUnavailable, PhasePreflight, "The request ended before the operation finished. It continues in the background.", "Reopen Workspace Settings to inspect progress.", true, ctx.Err())
	}
}

func (m *Manager) waitChan(id string) chan struct{} {
	m.mu.Lock()
	defer m.mu.Unlock()
	ch := make(chan struct{})
	if op := m.ops[id]; op == nil || op.Status == StatusSucceeded || op.Status == StatusFailed || op.Status == StatusBlocked || op.Status == StatusInterrupted {
		close(ch)
		return ch
	}
	m.waiters[id] = append(m.waiters[id], ch)
	return ch
}

func (m *Manager) finishWaitersLocked(id string) {
	for _, ch := range m.waiters[id] {
		close(ch)
	}
	delete(m.waiters, id)
}

func (m *Manager) dispatch() {
	for {
		m.mu.Lock()
		for !m.closed && (m.activeN >= maxConcurrentOps || len(m.queue) == 0) {
			m.cond.Wait()
		}
		if m.closed {
			m.mu.Unlock()
			m.wg.Done()
			return
		}
		id := m.queue[0]
		m.queue = m.queue[1:]
		op := m.ops[id]
		if op == nil {
			m.mu.Unlock()
			continue
		}
		m.activeN++
		m.active[targetKey(op)] = true
		now := time.Now().UTC()
		op.Status = StatusRunning
		op.StartedAt = &now
		op.UpdatedAt = now
		op.Phase = PhasePreflight
		m.appendEventLocked(op, "info", "Operation started.")
		_ = m.saveLocked()
		req := Request{Kind: op.Kind, TargetID: op.TargetID, Action: op.Action, Profiles: append([]string(nil), op.RequestedProfiles...)}
		m.mu.Unlock()

		m.wg.Add(1)
		go func(id string, r Request) {
			defer m.wg.Done()
			m.runOne(id, r)
		}(op.ID, req)
	}
}

func (m *Manager) runOne(id string, req Request) {
	timeout := operationTimeout
	parent := m.ctx
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	rep := &managerReporter{m: m, id: id}
	ctx = WithReporter(ctx, rep)
	result, derr := Result{}, (*Error)(nil)
	if m.runner != nil {
		result, derr = m.runner(ctx, req, rep)
	} else {
		derr = New(CodeSandboxUnavailable, PhasePreflight, "Dependency runner is not configured.", "Restart the Workspace.", false, nil)
	}
	now := time.Now().UTC()
	m.mu.Lock()
	op := m.ops[id]
	if op != nil {
		interruptedByShutdown := m.closed && derr != nil
		if interruptedByShutdown {
			op.Status = StatusInterrupted
			op.Phase = PhaseRollback
			op.Retryable = true
			op.Error = &ErrorInfo{
				Code:        CodeInterrupted,
				Phase:       PhaseRollback,
				Message:     "The Workspace shut down before this operation finished. The last healthy revision remains active.",
				Remediation: "Review the operation log, then Retry or Repair from Workspace Settings.",
				Retryable:   true,
			}
			m.appendEventLocked(op, "warn", "Operation interrupted by Workspace shutdown; last healthy revision preserved.")
		} else if derr == nil {
			op.Status = StatusSucceeded
			op.Phase = PhaseComplete
			op.ResolvedVersion = result.Version
			if op.ResolvedVersion == "" {
				op.ResolvedVersion = op.RequestedVersion
			}
			op.ResolvedProfiles = append([]string(nil), result.Profiles...)
			if len(op.ResolvedProfiles) == 0 && len(op.RequestedProfiles) > 0 {
				op.ResolvedProfiles = append([]string(nil), op.RequestedProfiles...)
			}
			op.Retryable = false
			op.Error = nil
			m.appendEventLocked(op, "info", "Operation completed successfully.")
		} else {
			if derr.Target == "" {
				derr.Target = op.TargetID
			}
			op.Error = &ErrorInfo{Code: derr.Code, Phase: derr.Phase, Message: SanitizeText(derr.Message), Remediation: SanitizeText(derr.Remediation), Retryable: derr.Retryable}
			op.Retryable = derr.Retryable
			if BlockedCode(derr.Code) {
				op.Status = StatusBlocked
			} else {
				op.Status = StatusFailed
			}
			if derr.Phase != "" {
				op.Phase = derr.Phase
			}
			m.appendEventLocked(op, "error", fmt.Sprintf("%s: %s", derr.Code, SanitizeText(derr.Message)))
		}
		op.FinishedAt = &now
		op.UpdatedAt = now
		if err := m.saveLocked(); err != nil {
			op.Status = StatusFailed
			op.Retryable = true
			op.Error = &ErrorInfo{Code: CodeStateWriteFailed, Phase: PhasePersist, Message: "The operation result could not be persisted.", Remediation: "Check permissions and free space in the Workspace state directory, then Repair or Retry.", Retryable: true}
			m.appendEventLocked(op, "error", "State persistence failed: "+err.Error())
		}
		m.activeN--
		delete(m.active, targetKey(op))
		m.finishWaitersLocked(id)
	}
	m.cond.Broadcast()
	m.mu.Unlock()
}

type managerReporter struct {
	m  *Manager
	id string
}

func (r *managerReporter) Phase(phase Phase) {
	if phase == "" {
		return
	}
	r.m.mu.Lock()
	defer r.m.mu.Unlock()
	op := r.m.ops[r.id]
	if op == nil {
		return
	}
	if op.Phase != phase {
		op.Phase = phase
		op.UpdatedAt = time.Now().UTC()
		r.m.appendEventLocked(op, "info", "Stage: "+string(phase))
		_ = r.m.saveLocked()
	}
}

func (r *managerReporter) Event(level, message string) {
	if message == "" {
		return
	}
	if level != "warn" && level != "error" {
		level = "info"
	}
	r.m.mu.Lock()
	defer r.m.mu.Unlock()
	op := r.m.ops[r.id]
	if op == nil {
		return
	}
	if r.m.appendEventLocked(op, level, message) {
		op.UpdatedAt = time.Now().UTC()
		_ = r.m.saveLocked()
	}
}

func (r *managerReporter) Progress(done, total int64) {
	if done < 0 {
		done = 0
	}
	r.m.mu.Lock()
	defer r.m.mu.Unlock()
	op := r.m.ops[r.id]
	if op == nil {
		return
	}
	op.BytesDone = done
	op.BytesTotal = total
	op.UpdatedAt = time.Now().UTC()
}

func (m *Manager) appendEventLocked(op *Operation, level, message string) bool {
	msg := SanitizeText(message)
	if msg == "" {
		return false
	}
	if op.LogsTruncated {
		return false
	}
	if m.logBytes[op.ID]+len(msg) > maxOperationLogBytes {
		op.LogsTruncated = true
		msg = "Further operation log output omitted (64 KiB limit reached)."
		op.LatestSequence++
		op.Events = append(op.Events, Event{Sequence: op.LatestSequence, Timestamp: time.Now().UTC(), Phase: op.Phase, Level: "warn", Message: msg})
		return true
	}
	op.LatestSequence++
	op.Events = append(op.Events, Event{Sequence: op.LatestSequence, Timestamp: time.Now().UTC(), Phase: op.Phase, Level: level, Message: msg})
	m.logBytes[op.ID] += len(msg)
	return true
}

// List returns bounded operation summaries newest first, optionally filtered.
func (m *Manager) List(kind Kind, targetID string, limit int, actorArg ...string) ([]Operation, *Error) {
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	actor, scoped := actorArgument(actorArg)
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Operation, 0, min(limit, len(m.order)))
	for i := len(m.order) - 1; i >= 0 && len(out) < limit; i-- {
		op := m.ops[m.order[i]]
		if op == nil {
			continue
		}
		if kind != "" && op.Kind != kind {
			continue
		}
		if targetID != "" && op.TargetID != targetID {
			continue
		}
		if scoped && op.ActorID != actor {
			continue
		}
		out = append(out, cloneOperation(op).Summary())
	}
	return out, nil
}

// Get returns one operation with events after the requested sequence.
func (m *Manager) Get(id string, after int64, includeEvents bool, actorArg ...string) (Operation, *Error) {
	actor, scoped := actorArgument(actorArg)
	m.mu.Lock()
	defer m.mu.Unlock()
	op := m.ops[id]
	if op == nil || (scoped && op.ActorID != actor) {
		return Operation{}, New(CodeOperationNotFound, PhasePreflight, "Dependency operation not found.", "Refresh Workspace Settings to list recent operations.", false, nil)
	}
	copyOp := cloneOperation(op)
	if !includeEvents {
		copyOp.Events = nil
		return copyOp, nil
	}
	if after > 0 {
		filtered := make([]Event, 0, len(copyOp.Events))
		for _, ev := range copyOp.Events {
			if ev.Sequence > after {
				filtered = append(filtered, ev)
			}
		}
		copyOp.Events = filtered
	}
	return copyOp, nil
}

// Retry creates a new linked operation for the same normalized target/action/profiles when retryable.
func (m *Manager) Retry(id string, actorArg ...string) (Operation, bool, *Error) {
	actor, scoped := actorArgument(actorArg)
	m.mu.Lock()
	defer m.mu.Unlock()
	op := m.ops[id]
	if op == nil || (scoped && op.ActorID != actor) {
		return Operation{}, false, New(CodeOperationNotFound, PhasePreflight, "Dependency operation not found.", "Refresh Workspace Settings to list recent operations.", false, nil)
	}
	if op.Status == StatusQueued || op.Status == StatusRunning {
		return Operation{}, false, New(CodeOperationConflict, PhasePreflight, "That operation is still running.", "Wait for it to finish before retrying.", true, nil)
	}
	if op.Status == StatusSucceeded || !op.Retryable {
		return Operation{}, false, New(CodeNotRetryable, op.Phase, "This operation is not retryable.", "Start a new Install, Update or Repair action from the item row instead.", false, nil)
	}
	req := Request{Kind: op.Kind, TargetID: op.TargetID, Action: op.Action, Profiles: append([]string(nil), op.RequestedProfiles...)}
	if m.validator != nil {
		normalized, version, derr := m.validator(req)
		if derr != nil {
			return Operation{}, false, derr
		}
		req = normalized
		owner := op.ActorID
		if scoped {
			owner = actor
		}
		newOp, created, derr := m.submitLocked(req, id, owner)
		if derr != nil {
			return Operation{}, false, derr
		}
		if created {
			newOp.RequestedVersion = version
			newOp.ResolvedVersion = version
			m.cond.Signal()
		}
		return *newOp, created, nil
	}
	owner := op.ActorID
	if scoped {
		owner = actor
	}
	newOp, created, derr := m.submitLocked(req, id, owner)
	if derr != nil {
		return Operation{}, false, derr
	}
	if created {
		m.cond.Signal()
	}
	return *newOp, created, nil
}
