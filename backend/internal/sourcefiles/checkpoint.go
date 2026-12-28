package sourcefiles

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/syncstate"
)

const (
	checkpointsDirName = ".checkpoints"
	handoffFileName    = ".handoff.json"
	checkpointFileName = "checkpoint.json"
	revHandoffFileName = "handoff.json"
	maxHandoffBytes    = 64 * 1024
	maxHandoffItems    = 50
)

var (
	ErrIdempotencyConflict   = errors.New("checkpoint idempotency key reused with conflicting payload")
	ErrInvalidIdempotencyKey = errors.New("invalid idempotency key")
	ErrDigestMismatch        = errors.New("base file digest mismatch")
	ErrHandoffTooLarge       = errors.New("handoff payload exceeds maximum size")
	ErrStaleHandoff          = errors.New("stale handoff revision or tree digest")

	checkpointFailHook func(stage string) error
)

// HandoffTask tracks a concrete work item across agent sessions.
type HandoffTask struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Status string `json:"status"` // "pending" | "in_progress" | "done" | "blocked"
}

// HandoffUpdate supplies persistent cross-agent handoff fields.
type HandoffUpdate struct {
	ExpectedRevision   int64         `json:"expectedRevision,omitempty"`
	ExpectedTreeDigest string        `json:"expectedTreeDigest,omitempty"`
	SessionID          string        `json:"sessionId,omitempty"`
	Goals              []string      `json:"goals,omitempty"`
	Progress           string        `json:"progress,omitempty"`
	Tasks              []HandoffTask `json:"tasks,omitempty"`
	Blockers           []string      `json:"blockers,omitempty"`
	NextSteps          []string      `json:"nextSteps,omitempty"`
	ReportRefs         []string      `json:"reportRefs,omitempty"`
}

// HandoffState is the persisted revision-linked project handoff record.
type HandoffState struct {
	ProjectID  string        `json:"projectId"`
	Revision   int64         `json:"revision"`
	TreeDigest string        `json:"treeDigest"`
	SessionID  string        `json:"sessionId,omitempty"`
	UpdatedBy  string        `json:"updatedBy,omitempty"`
	UpdatedAt  time.Time     `json:"updatedAt"`
	Goals      []string      `json:"goals,omitempty"`
	Progress   string        `json:"progress,omitempty"`
	Tasks      []HandoffTask `json:"tasks,omitempty"`
	Blockers   []string      `json:"blockers,omitempty"`
	NextSteps  []string      `json:"nextSteps,omitempty"`
	ReportRefs []string      `json:"reportRefs,omitempty"`
}

// CheckpointRequest applies an atomic digest-checked changeset with idempotency and optional handoff update.
type CheckpointRequest struct {
	IdempotencyKey      string            `json:"idempotencyKey"`
	ExpectedRevision    int64             `json:"expectedRevision"`
	ExpectedBaseDigests map[string]string `json:"expectedBaseDigests,omitempty"`
	Message             string            `json:"message"`
	Author              string            `json:"author,omitempty"`
	Source              string            `json:"source,omitempty"`
	Ops                 []ChangeOp        `json:"ops"`
	Handoff             *HandoffUpdate    `json:"handoff,omitempty"`
}

// CheckpointAck acknowledges an atomic checkpoint or an idempotent replay.
type CheckpointAck struct {
	ProjectID         string    `json:"projectId"`
	IdempotencyKey    string    `json:"idempotencyKey"`
	BaseRevision      int64     `json:"baseRevision"`
	CommittedRevision int64     `json:"committedRevision"`
	TreeDigest        string    `json:"treeDigest"`
	ChangedPaths      []string  `json:"changedPaths,omitempty"`
	Replayed          bool      `json:"replayed"`
	CommittedAt       time.Time `json:"committedAt"`
}

type checkpointRecord struct {
	PayloadDigest string        `json:"payloadDigest"`
	Ack           CheckpointAck `json:"ack"`
}

func validateIdempotencyKey(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || len(trimmed) > 128 {
		return "", ErrInvalidIdempotencyKey
	}
	for i := 0; i < len(trimmed); i++ {
		if trimmed[i] < 0x20 || trimmed[i] == 0x7f {
			return "", ErrInvalidIdempotencyKey
		}
	}
	return trimmed, nil
}

func computeCheckpointPayloadDigest(projectID string, req CheckpointRequest) (string, error) {
	canonical := struct {
		ProjectID           string            `json:"projectId"`
		ExpectedRevision    int64             `json:"expectedRevision"`
		ExpectedBaseDigests map[string]string `json:"expectedBaseDigests,omitempty"`
		Ops                 []ChangeOp        `json:"ops"`
		Handoff             *HandoffUpdate    `json:"handoff,omitempty"`
	}{
		ProjectID:           projectID,
		ExpectedRevision:    req.ExpectedRevision,
		ExpectedBaseDigests: req.ExpectedBaseDigests,
		Ops:                 req.Ops,
		Handoff:             req.Handoff,
	}
	raw, err := json.Marshal(canonical)
	if err != nil {
		return "", err
	}
	return sha256Hex(raw), nil
}

func boundSlice(items []string) []string {
	if len(items) > maxHandoffItems {
		return items[:maxHandoffItems]
	}
	return items
}

func buildHandoffBytes(projectID string, rev int64, treeDigest, author string, updatedAt time.Time, upd HandoffUpdate) (HandoffState, []byte, error) {
	tasks := upd.Tasks
	if len(tasks) > maxHandoffItems {
		tasks = tasks[:maxHandoffItems]
	}
	state := HandoffState{
		ProjectID:  projectID,
		Revision:   rev,
		TreeDigest: treeDigest,
		SessionID:  strings.TrimSpace(upd.SessionID),
		UpdatedBy:  author,
		UpdatedAt:  updatedAt,
		Goals:      boundSlice(upd.Goals),
		Progress:   strings.TrimSpace(upd.Progress),
		Tasks:      tasks,
		Blockers:   boundSlice(upd.Blockers),
		NextSteps:  boundSlice(upd.NextSteps),
		ReportRefs: boundSlice(upd.ReportRefs),
	}
	raw, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return HandoffState{}, nil, err
	}
	if len(raw) > maxHandoffBytes {
		return HandoffState{}, nil, ErrHandoffTooLarge
	}
	return state, append(raw, '\n'), nil
}

func writeHandoffLocked(srcRoot, projectID string, rev int64, treeDigest, author string, upd HandoffUpdate) (HandoffState, error) {
	state, raw, err := buildHandoffBytes(projectID, rev, treeDigest, author, time.Now().UTC(), upd)
	if err != nil {
		return HandoffState{}, err
	}
	if err := writeAtomic(filepath.Join(srcRoot, handoffFileName), raw, 0o600); err != nil {
		return HandoffState{}, err
	}
	return state, nil
}

func reconcileRevSidecarsLocked(srcRoot, projectID string, rev int64, expectedDigest string) error {
	curRevDir := filepath.Join(srcRoot, revisionsDirName, revDirName(rev))

	cpFile := filepath.Join(curRevDir, checkpointFileName)
	if rawCP, err := os.ReadFile(cpFile); err == nil {
		var rec checkpointRecord
		if json.Unmarshal(rawCP, &rec) != nil ||
			rec.Ack.ProjectID != projectID ||
			rec.Ack.CommittedRevision != rev ||
			rec.Ack.TreeDigest != expectedDigest ||
			rec.Ack.IdempotencyKey == "" ||
			rec.PayloadDigest == "" {
			return ErrCorruptState
		}
		cpDir := filepath.Join(srcRoot, checkpointsDirName)
		cpPath := filepath.Join(cpDir, sha256Hex([]byte(rec.Ack.IdempotencyKey))+".json")
		if _, statErr := os.Stat(cpPath); errors.Is(statErr, os.ErrNotExist) {
			if mkErr := os.MkdirAll(cpDir, 0o750); mkErr != nil {
				return mkErr
			}
			if wErr := writeAtomic(cpPath, rawCP, 0o600); wErr != nil {
				return wErr
			}
		} else if statErr != nil {
			return statErr
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}

	hoFile := filepath.Join(curRevDir, revHandoffFileName)
	if rawHO, err := os.ReadFile(hoFile); err == nil {
		var revState HandoffState
		if json.Unmarshal(rawHO, &revState) != nil ||
			revState.ProjectID != projectID ||
			revState.Revision != rev ||
			revState.TreeDigest != expectedDigest {
			return ErrCorruptState
		}
		handoffPath := filepath.Join(srcRoot, handoffFileName)
		shouldWrite := true
		if rawCur, rErr := os.ReadFile(handoffPath); rErr == nil {
			var curHS HandoffState
			if json.Unmarshal(rawCur, &curHS) != nil {
				return ErrCorruptState
			}
			if curHS.Revision >= revState.Revision {
				shouldWrite = false
			}
		} else if !errors.Is(rErr, os.ErrNotExist) {
			return rErr
		}
		if shouldWrite {
			if wErr := writeAtomic(handoffPath, rawHO, 0o600); wErr != nil {
				return wErr
			}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func pruneOldRevisionsWithReconcile(srcRoot, projectID, revsDir string, keep int) {
	if keep <= 0 {
		return
	}
	entries, err := os.ReadDir(revsDir)
	if err != nil {
		return
	}
	var revs []int64
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		if v, ok := parseRevDirName(entry.Name()); ok {
			revs = append(revs, v)
		}
	}
	if len(revs) <= keep {
		return
	}
	sort.Slice(revs, func(i, j int) bool { return revs[i] < revs[j] })
	toDelete := len(revs) - keep
	for i := 0; i < toDelete; i++ {
		v := revs[i]
		if cm, ok := verifyProvablyCommitted(srcRoot, v); ok {
			if err := reconcileRevSidecarsLocked(srcRoot, projectID, v, cm.TreeDigest); err != nil {
				// Preserve this revision directory if its recovery sidecars could not be reconciled.
				continue
			}
		}
		_ = os.RemoveAll(filepath.Join(revsDir, revDirName(v)))
	}
}

func findCommittedCheckpointLocked(srcRoot, projectID, key, payloadDigest string, expectedRev int64, marker revisionMarker, hasMarker bool) (CheckpointAck, *HandoffState, bool, error) {
	revsDir := filepath.Join(srcRoot, revisionsDirName)
	dirEntries, err := os.ReadDir(revsDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return CheckpointAck{}, nil, false, nil
		}
		return CheckpointAck{}, nil, false, err
	}
	for _, de := range dirEntries {
		if !de.IsDir() {
			continue
		}
		dirRev, ok := parseRevDirName(de.Name())
		if !ok {
			continue
		}
		// Ensure this revision dir is actually committed before reading its metadata.
		var expectedRevDigest string
		if hasMarker && dirRev == marker.Revision {
			cm, ok := verifyPreparedOrCommitted(srcRoot, dirRev, marker.TreeDigest)
			if !ok {
				continue
			}
			expectedRevDigest = cm.TreeDigest
		} else {
			cm, ok := verifyProvablyCommitted(srcRoot, dirRev)
			if !ok {
				continue
			}
			expectedRevDigest = cm.TreeDigest
		}

		revDir := filepath.Join(revsDir, de.Name())
		rawCP, rErr := os.ReadFile(filepath.Join(revDir, checkpointFileName))
		if errors.Is(rErr, os.ErrNotExist) {
			continue
		}
		if rErr != nil {
			return CheckpointAck{}, nil, false, rErr
		}
		var rec checkpointRecord
		if json.Unmarshal(rawCP, &rec) != nil || rec.Ack.CommittedRevision != dirRev || rec.Ack.TreeDigest != expectedRevDigest {
			return CheckpointAck{}, nil, false, ErrCorruptState
		}
		if rec.Ack.IdempotencyKey != key {
			continue
		}
		if rec.Ack.ProjectID != projectID || rec.Ack.BaseRevision != expectedRev || rec.PayloadDigest != payloadDigest {
			return CheckpointAck{}, nil, false, ErrIdempotencyConflict
		}
		var handoffPtr *HandoffState
		if rawHO, hErr := os.ReadFile(filepath.Join(revDir, revHandoffFileName)); hErr == nil {
			var hs HandoffState
			if json.Unmarshal(rawHO, &hs) != nil || hs.ProjectID != projectID || hs.Revision != dirRev || hs.TreeDigest != expectedRevDigest {
				return CheckpointAck{}, nil, false, ErrCorruptState
			}
			handoffPtr = &hs
		} else if !errors.Is(hErr, os.ErrNotExist) {
			return CheckpointAck{}, nil, false, hErr
		}
		return rec.Ack, handoffPtr, true, nil
	}
	return CheckpointAck{}, nil, false, nil
}

func validateBaseDigestsLocked(revTree string, currentRev int64, ops []ChangeOp, rawExpected map[string]string) error {
	expected := make(map[string]string, len(rawExpected))
	for rawPath, wantSHA := range rawExpected {
		clean, err := CleanRelativePath(rawPath)
		if err != nil {
			return err
		}
		expected[clean] = wantSHA
	}

	readRevFile := func(clean string) (string, bool, error) {
		if currentRev == 0 {
			return "", false, nil
		}
		diskPath, err := SafeJoin(revTree, clean)
		if err != nil {
			return "", false, err
		}
		raw, err := os.ReadFile(diskPath)
		if errors.Is(err, os.ErrNotExist) {
			return "", false, nil
		}
		if err != nil {
			return "", false, err
		}
		return sha256Hex(raw), true, nil
	}

	checkExistingRequired := func(clean string) error {
		actualSHA, exists, err := readRevFile(clean)
		if err != nil {
			return err
		}
		wantSHA, hasExpected := expected[clean]
		if !exists {
			if hasExpected && wantSHA != "" {
				return ErrDigestMismatch
			}
			return nil
		}
		if !hasExpected || wantSHA == "" || actualSHA != wantSHA {
			return ErrDigestMismatch
		}
		return nil
	}

	for _, op := range ops {
		clean, err := CleanRelativePath(op.Path)
		if err != nil {
			return err
		}
		switch op.Op {
		case "upsert":
			if err := checkExistingRequired(clean); err != nil {
				return err
			}
		case "delete":
			if err := checkExistingRequired(clean); err != nil {
				return err
			}
		case "rename":
			oldClean, err := CleanRelativePath(op.OldPath)
			if err != nil {
				return err
			}
			if err := checkExistingRequired(oldClean); err != nil {
				return err
			}
			if err := checkExistingRequired(clean); err != nil {
				return err
			}
		}
	}

	for clean, wantSHA := range expected {
		actualSHA, exists, err := readRevFile(clean)
		if err != nil {
			return err
		}
		if !exists {
			if wantSHA != "" {
				return ErrDigestMismatch
			}
			continue
		}
		if wantSHA == "" || actualSHA != wantSHA {
			return ErrDigestMismatch
		}
	}
	return nil
}

// ApplyCheckpoint commits ops atomically with base digest validation, idempotent replay, and optional handoff persistence.
func (s *Service) ApplyCheckpoint(ctx context.Context, projectID string, req CheckpointRequest) (CheckpointAck, error) {
	if err := ctx.Err(); err != nil {
		return CheckpointAck{}, err
	}
	key, err := validateIdempotencyKey(req.IdempotencyKey)
	if err != nil {
		return CheckpointAck{}, err
	}
	if len(req.Ops) == 0 {
		return CheckpointAck{}, ErrEmptyChangeset
	}
	if len(req.Ops) > MaxOpsPerChangeset {
		return CheckpointAck{}, ErrStorageLimit
	}
	if req.Handoff != nil {
		if _, _, hErr := buildHandoffBytes(projectID, req.ExpectedRevision+1, strings.Repeat("0", 64), req.Author, time.Now().UTC(), *req.Handoff); hErr != nil {
			return CheckpointAck{}, hErr
		}
	}
	srcRoot, err := s.sourceRoot(projectID)
	if err != nil {
		return CheckpointAck{}, err
	}
	payloadDigest, err := computeCheckpointPayloadDigest(projectID, req)
	if err != nil {
		return CheckpointAck{}, err
	}

	unlock := s.lockWrite(projectID)
	defer unlock()

	if err := os.MkdirAll(srcRoot, 0o750); err != nil {
		return CheckpointAck{}, err
	}

	var out CheckpointAck
	var replayed bool
	err = withFileLock(srcRoot, true, func() error {
		cpDir := filepath.Join(srcRoot, checkpointsDirName)
		cpPath := filepath.Join(cpDir, sha256Hex([]byte(key))+".json")
		if rawCP, rErr := os.ReadFile(cpPath); rErr == nil {
			var rec checkpointRecord
			if json.Unmarshal(rawCP, &rec) != nil {
				return ErrCorruptState
			}
			if rec.Ack.ProjectID == projectID &&
				rec.Ack.BaseRevision == req.ExpectedRevision &&
				rec.PayloadDigest == payloadDigest {
				out = rec.Ack
				out.Replayed = true
				replayed = true
				return nil
			}
			return ErrIdempotencyConflict
		} else if !errors.Is(rErr, os.ErrNotExist) {
			return rErr
		}

		marker, exists, mErr := resolveCommittedMarker(srcRoot)
		if mErr != nil {
			return mErr
		}

		// Recover from an interrupted post-commit checkpoint before sidecar files were written.
		if recAck, revHandoff, foundRev, fErr := findCommittedCheckpointLocked(srcRoot, projectID, key, payloadDigest, req.ExpectedRevision, marker, exists); fErr != nil {
			return fErr
		} else if foundRev {
			recBytes, mErr := json.MarshalIndent(checkpointRecord{
				PayloadDigest: payloadDigest,
				Ack:           recAck,
			}, "", "  ")
			if mErr == nil && os.MkdirAll(cpDir, 0o750) == nil {
				_ = writeAtomic(cpPath, append(recBytes, '\n'), 0o600)
			}
			if revHandoff != nil {
				handoffPath := filepath.Join(srcRoot, handoffFileName)
				shouldHealHandoff := true
				if rawCur, curErr := os.ReadFile(handoffPath); curErr == nil {
					var curHS HandoffState
					if json.Unmarshal(rawCur, &curHS) != nil {
						return ErrCorruptState
					}
					if curHS.Revision >= revHandoff.Revision {
						shouldHealHandoff = false
					}
				} else if !errors.Is(curErr, os.ErrNotExist) {
					return curErr
				}
				if shouldHealHandoff {
					if rawHO, mErr := json.MarshalIndent(revHandoff, "", "  "); mErr == nil {
						_ = writeAtomic(handoffPath, append(rawHO, '\n'), 0o600)
					}
				}
			}
			out = recAck
			out.Replayed = true
			replayed = true
			return nil
		}

		var currentRev int64
		var currentDigest string
		if exists {
			currentRev = marker.Revision
			currentDigest = marker.TreeDigest
		}
		if req.ExpectedRevision != currentRev {
			return &RevisionConflictError{
				ProjectID:         projectID,
				Expected:          req.ExpectedRevision,
				Current:           currentRev,
				CurrentTreeDigest: currentDigest,
			}
		}

		revTree := filepath.Join(srcRoot, revisionsDirName, revDirName(currentRev), treeDirName)
		if err := validateBaseDigestsLocked(revTree, currentRev, req.Ops, req.ExpectedBaseDigests); err != nil {
			return err
		}

		src := req.Source
		if src == "" {
			src = "mcp"
		}
		var ack CheckpointAck
		var recBytes []byte
		var handoffBytes []byte
		_, cErr := s.commitChangesetWithExtraLocked(srcRoot, projectID, ChangesetRequest{
			ExpectedRevision: req.ExpectedRevision,
			Message:          req.Message,
			Author:           req.Author,
			Source:           src,
			Ops:              req.Ops,
		}, false, func(nextRev int64, treeDigest string, committedAt time.Time, changedPaths []string) (map[string][]byte, error) {
			ack = CheckpointAck{
				ProjectID:         projectID,
				IdempotencyKey:    key,
				BaseRevision:      req.ExpectedRevision,
				CommittedRevision: nextRev,
				TreeDigest:        treeDigest,
				ChangedPaths:      changedPaths,
				Replayed:          false,
				CommittedAt:       committedAt,
			}
			var mErr error
			recBytes, mErr = json.MarshalIndent(checkpointRecord{
				PayloadDigest: payloadDigest,
				Ack:           ack,
			}, "", "  ")
			if mErr != nil {
				return nil, mErr
			}
			recBytes = append(recBytes, '\n')
			extra := map[string][]byte{
				checkpointFileName: recBytes,
			}
			if req.Handoff != nil {
				_, hb, hErr := buildHandoffBytes(projectID, nextRev, treeDigest, req.Author, committedAt, *req.Handoff)
				if hErr != nil {
					return nil, hErr
				}
				handoffBytes = hb
				extra[revHandoffFileName] = hb
			}
			return extra, nil
		})
		if cErr != nil {
			return cErr
		}

		if checkpointFailHook != nil {
			if err := checkpointFailHook("after_commit_before_sidecars"); err != nil {
				return err
			}
		}

		if len(handoffBytes) > 0 {
			if err := writeAtomic(filepath.Join(srcRoot, handoffFileName), handoffBytes, 0o600); err != nil {
				return err
			}
		}
		if err := os.MkdirAll(cpDir, 0o750); err != nil {
			return err
		}
		if err := writeAtomic(cpPath, recBytes, 0o600); err != nil {
			return err
		}
		out = ack
		return nil
	})
	if err == nil && !replayed && s.events != nil {
		src := req.Source
		if src == "" {
			src = "mcp"
		}
		s.events.Publish(studio.ProjectEvent{
			Type:         "source.updated",
			ProjectID:    projectID,
			Revision:     out.CommittedRevision,
			TreeDigest:   out.TreeDigest,
			Source:       src,
			ChangedPaths: out.ChangedPaths,
		})
		if req.Handoff != nil {
			s.events.Publish(studio.ProjectEvent{
				Type:        "resource.updated",
				ProjectID:   projectID,
				Revision:    out.CommittedRevision,
				TreeDigest:  out.TreeDigest,
				Resource:    syncstate.ResourceHandoff,
				Fingerprint: syncstate.Fingerprint(s.projectsDir, projectID, syncstate.ResourceHandoff),
				Source:      src,
			})
		}
	}
	return out, err
}

// UpdateHandoff persists project handoff metadata bound to the current committed revision.
func (s *Service) UpdateHandoff(ctx context.Context, projectID, author string, upd HandoffUpdate) (HandoffState, error) {
	if err := ctx.Err(); err != nil {
		return HandoffState{}, err
	}
	srcRoot, err := s.sourceRoot(projectID)
	if err != nil {
		return HandoffState{}, err
	}
	unlock := s.lockWrite(projectID)
	defer unlock()

	if err := os.MkdirAll(srcRoot, 0o750); err != nil {
		return HandoffState{}, err
	}
	var out HandoffState
	err = withFileLock(srcRoot, true, func() error {
		marker, exists, rErr := resolveCommittedMarker(srcRoot)
		if rErr != nil {
			return rErr
		}
		if !exists {
			return ErrNotFound
		}
		wantDigest := strings.TrimSpace(upd.ExpectedTreeDigest)
		if upd.ExpectedRevision != marker.Revision || wantDigest == "" || wantDigest != marker.TreeDigest {
			return ErrStaleHandoff
		}
		state, wErr := writeHandoffLocked(srcRoot, projectID, marker.Revision, marker.TreeDigest, author, upd)
		if wErr != nil {
			return wErr
		}
		out = state
		return nil
	})
	if err == nil && s.events != nil {
		s.events.Publish(studio.ProjectEvent{
			Type:        "resource.updated",
			ProjectID:   projectID,
			Revision:    out.Revision,
			TreeDigest:  out.TreeDigest,
			Resource:    syncstate.ResourceHandoff,
			Fingerprint: syncstate.Fingerprint(s.projectsDir, projectID, syncstate.ResourceHandoff),
			Source:      "mcp",
		})
	}
	return out, err
}

// GetHandoff reads the persisted handoff state for a project if present.
func (s *Service) GetHandoff(ctx context.Context, projectID string) (HandoffState, bool, error) {
	if err := ctx.Err(); err != nil {
		return HandoffState{}, false, err
	}
	srcRoot, err := s.sourceRoot(projectID)
	if err != nil {
		return HandoffState{}, false, err
	}
	unlock := s.lockRead(projectID)
	defer unlock()

	if _, statErr := os.Stat(srcRoot); errors.Is(statErr, os.ErrNotExist) {
		return HandoffState{}, false, nil
	}
	var out HandoffState
	var found bool
	err = withFileLock(srcRoot, false, func() error {
		raw, rErr := os.ReadFile(filepath.Join(srcRoot, handoffFileName))
		if rErr == nil {
			if json.Unmarshal(raw, &out) != nil {
				return ErrCorruptState
			}
			found = true
		} else if !errors.Is(rErr, os.ErrNotExist) {
			return rErr
		}

		marker, exists, mErr := resolveCommittedMarker(srcRoot)
		if mErr != nil {
			return mErr
		}
		if exists {
			revsDir := filepath.Join(srcRoot, revisionsDirName)
			entries, dirErr := os.ReadDir(revsDir)
			if dirErr != nil && !errors.Is(dirErr, os.ErrNotExist) {
				return dirErr
			}
			var revs []int64
			for _, de := range entries {
				if !de.IsDir() {
					continue
				}
				if r, ok := parseRevDirName(de.Name()); ok && r <= marker.Revision {
					revs = append(revs, r)
				}
			}
			sort.Slice(revs, func(i, j int) bool { return revs[i] > revs[j] })
			for _, rev := range revs {
				if found && out.Revision >= rev {
					break
				}
				var expectedRevDigest string
				if rev == marker.Revision {
					cm, ok := verifyPreparedOrCommitted(srcRoot, rev, marker.TreeDigest)
					if !ok {
						continue
					}
					expectedRevDigest = cm.TreeDigest
				} else {
					cm, ok := verifyProvablyCommitted(srcRoot, rev)
					if !ok {
						continue
					}
					expectedRevDigest = cm.TreeDigest
				}
				revHandoffPath := filepath.Join(revsDir, revDirName(rev), revHandoffFileName)
				revRaw, revErr := os.ReadFile(revHandoffPath)
				if errors.Is(revErr, os.ErrNotExist) {
					continue
				}
				if revErr != nil {
					return revErr
				}
				var revState HandoffState
				if json.Unmarshal(revRaw, &revState) != nil ||
					revState.ProjectID != projectID ||
					revState.Revision != rev ||
					revState.TreeDigest != expectedRevDigest {
					return ErrCorruptState
				}
				out = revState
				found = true
				break
			}
		}
		return nil
	})
	return out, found, err
}
