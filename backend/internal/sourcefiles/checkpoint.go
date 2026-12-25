package sourcefiles

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
)

const (
	checkpointsDirName = ".checkpoints"
	handoffFileName    = ".handoff.json"
	maxHandoffBytes    = 64 * 1024
	maxHandoffItems    = 50
)

var (
	ErrIdempotencyConflict   = errors.New("checkpoint idempotency key reused with conflicting payload")
	ErrInvalidIdempotencyKey = errors.New("invalid idempotency key")
	ErrDigestMismatch        = errors.New("base file digest mismatch")
	ErrHandoffTooLarge       = errors.New("handoff payload exceeds maximum size")
)

// HandoffTask tracks a concrete work item across agent sessions.
type HandoffTask struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Status string `json:"status"` // "pending" | "in_progress" | "done" | "blocked"
}

// HandoffUpdate supplies persistent cross-agent handoff fields.
type HandoffUpdate struct {
	SessionID  string        `json:"sessionId,omitempty"`
	Goals      []string      `json:"goals,omitempty"`
	Progress   string        `json:"progress,omitempty"`
	Tasks      []HandoffTask `json:"tasks,omitempty"`
	Blockers   []string      `json:"blockers,omitempty"`
	NextSteps  []string      `json:"nextSteps,omitempty"`
	ReportRefs []string      `json:"reportRefs,omitempty"`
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

func writeHandoffLocked(srcRoot, projectID string, rev int64, treeDigest, author string, upd HandoffUpdate) (HandoffState, error) {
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
		UpdatedAt:  time.Now().UTC(),
		Goals:      boundSlice(upd.Goals),
		Progress:   strings.TrimSpace(upd.Progress),
		Tasks:      tasks,
		Blockers:   boundSlice(upd.Blockers),
		NextSteps:  boundSlice(upd.NextSteps),
		ReportRefs: boundSlice(upd.ReportRefs),
	}
	raw, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return HandoffState{}, err
	}
	if len(raw) > maxHandoffBytes {
		return HandoffState{}, ErrHandoffTooLarge
	}
	if err := writeAtomic(filepath.Join(srcRoot, handoffFileName), append(raw, '\n'), 0o600); err != nil {
		return HandoffState{}, err
	}
	return state, nil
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
			if json.Unmarshal(rawCP, &rec) == nil {
				if rec.Ack.ProjectID == projectID &&
					rec.Ack.BaseRevision == req.ExpectedRevision &&
					rec.PayloadDigest == payloadDigest {
					out = rec.Ack
					out.Replayed = true
					replayed = true
					return nil
				}
				return ErrIdempotencyConflict
			}
		}

		marker, exists, mErr := resolveCommittedMarker(srcRoot)
		if mErr != nil {
			return mErr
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

		if len(req.ExpectedBaseDigests) > 0 {
			revTree := filepath.Join(srcRoot, revisionsDirName, revDirName(currentRev), treeDirName)
			for rawPath, wantSHA := range req.ExpectedBaseDigests {
				clean, pErr := CleanRelativePath(rawPath)
				if pErr != nil {
					return pErr
				}
				if currentRev == 0 {
					if wantSHA != "" {
						return ErrDigestMismatch
					}
					continue
				}
				diskPath, jErr := SafeJoin(revTree, clean)
				if jErr != nil {
					return jErr
				}
				rawFile, fErr := os.ReadFile(diskPath)
				if errors.Is(fErr, os.ErrNotExist) {
					if wantSHA != "" {
						return ErrDigestMismatch
					}
					continue
				}
				if fErr != nil {
					return fErr
				}
				if wantSHA == "" || sha256Hex(rawFile) != wantSHA {
					return ErrDigestMismatch
				}
			}
		}

		src := req.Source
		if src == "" {
			src = "mcp"
		}
		meta, cErr := s.commitChangesetLocked(srcRoot, projectID, ChangesetRequest{
			ExpectedRevision: req.ExpectedRevision,
			Message:          req.Message,
			Author:           req.Author,
			Source:           src,
			Ops:              req.Ops,
		}, false)
		if cErr != nil {
			return cErr
		}

		if req.Handoff != nil {
			if _, hErr := writeHandoffLocked(srcRoot, projectID, meta.Revision, meta.TreeDigest, req.Author, *req.Handoff); hErr != nil {
				return hErr
			}
		}

		ack := CheckpointAck{
			ProjectID:         projectID,
			IdempotencyKey:    key,
			BaseRevision:      req.ExpectedRevision,
			CommittedRevision: meta.Revision,
			TreeDigest:        meta.TreeDigest,
			ChangedPaths:      meta.ChangedPaths,
			Replayed:          false,
			CommittedAt:       meta.CommittedAt,
		}
		rec := checkpointRecord{
			PayloadDigest: payloadDigest,
			Ack:           ack,
		}
		recBytes, mErr := json.MarshalIndent(rec, "", "  ")
		if mErr != nil {
			return mErr
		}
		if err := os.MkdirAll(cpDir, 0o750); err != nil {
			return err
		}
		if err := writeAtomic(cpPath, append(recBytes, '\n'), 0o600); err != nil {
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
			Source:       src,
			ChangedPaths: out.ChangedPaths,
		})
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
		state, wErr := writeHandoffLocked(srcRoot, projectID, marker.Revision, marker.TreeDigest, author, upd)
		if wErr != nil {
			return wErr
		}
		out = state
		return nil
	})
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
		if errors.Is(rErr, os.ErrNotExist) {
			return nil
		}
		if rErr != nil {
			return rErr
		}
		if uErr := json.Unmarshal(raw, &out); uErr != nil {
			return uErr
		}
		found = true
		return nil
	})
	return out, found, err
}
