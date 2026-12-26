package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
)

type syncOpJournal struct {
	Op             string `json:"op"`
	Phase          string `json:"phase"`
	OriginalBranch string `json:"originalBranch,omitempty"`
	TargetBranch   string `json:"targetBranch,omitempty"`
	OriginalHead   string `json:"originalHead,omitempty"`
	TargetHead     string `json:"targetHead,omitempty"`
	RemoteNewSHA   string `json:"remoteNewSha,omitempty"`
	OriginalRev    int64  `json:"originalRev,omitempty"`
	AppliedRev     int64  `json:"appliedRev,omitempty"`
	Error          string `json:"error,omitempty"`
}

func (s *Service) syncJournalPath(projectID string) string {
	return filepath.Join(s.projectsDir, projectID, ".github-sync-journal.json")
}

func (s *Service) readSyncJournal(projectID string) (*syncOpJournal, error) {
	if s.projectsDir == "" {
		return nil, nil
	}
	raw, err := os.ReadFile(s.syncJournalPath(projectID))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var j syncOpJournal
	if uErr := json.Unmarshal(raw, &j); uErr != nil {
		return &syncOpJournal{Op: "unknown", Phase: "corrupt", Error: uErr.Error()}, nil
	}
	return &j, nil
}

func (s *Service) writeSyncJournal(projectID string, j syncOpJournal) error {
	if s.projectsDir == "" {
		return nil
	}
	p := s.syncJournalPath(projectID)
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(j, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(p), ".github-sync-journal-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(raw); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return os.Rename(tmpName, p)
}

func (s *Service) clearSyncJournal(projectID string) error {
	if s.projectsDir == "" {
		return nil
	}
	err := os.Remove(s.syncJournalPath(projectID))
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

func (s *Service) ensureNoSyncRecoveryRequired(projectID string) error {
	j, err := s.readSyncJournal(projectID)
	if err != nil {
		return &ProviderError{
			Sentinel: ErrConflict, StatusCode: http.StatusConflict, Code: "github_sync_recovery_required",
			Message: fmt.Sprintf("Failed to inspect sync recovery journal: %v", err),
		}
	}
	if j == nil {
		return nil
	}
	detail := fmt.Sprintf("Unresolved %s operation in phase %q", j.Op, j.Phase)
	if j.RemoteNewSHA != "" {
		detail += fmt.Sprintf(" (remote commit %s)", j.RemoteNewSHA)
	}
	if j.Error != "" {
		detail += ": " + j.Error
	}
	return &ProviderError{
		Sentinel: ErrConflict, StatusCode: http.StatusConflict, Code: "github_sync_recovery_required",
		Message: detail + ". Reconcile or inspect project status before mutating.",
	}
}

// ReconcilePendingRevert finishes local Workspace & binding reconciliation for a durably recorded
// remote revert commit without issuing any duplicate remote commits.
func (s *Service) ReconcilePendingRevert(ctx context.Context, userID, projectID string) (CommitResult, error) {
	ctx, cancel := s.trackUserContext(ctx, userID)
	defer cancel()
	unlock := s.lockProject(projectID)
	defer unlock()

	j, err := s.readSyncJournal(projectID)
	if err != nil {
		return CommitResult{}, err
	}
	if j == nil || j.Op != "revert_commit" || j.RemoteNewSHA == "" {
		return CommitResult{}, &ProviderError{
			Sentinel: ErrConflict, StatusCode: http.StatusConflict, Code: "github_no_pending_revert_recovery",
			Message: "No pending remote-committed revert requires reconciliation.",
		}
	}
	p, binding, tok, _, _, err := s.loadAuthorizedBoundProject(ctx, userID, projectID)
	if err != nil {
		return CommitResult{}, err
	}
	snap, err := s.provider.FetchSnapshot(ctx, tok, binding.Owner, binding.RepoName, j.RemoteNewSHA)
	if err != nil {
		return CommitResult{}, err
	}
	if err := validateCompleteSnapshot(snap); err != nil {
		return CommitResult{}, err
	}
	remoteFiles := make(map[string][]byte, len(snap.Files))
	for _, f := range snap.Files {
		remoteFiles[f.Path] = f.Content
	}
	localFiles, localRev, _, _, err := s.loadLocalPortableTree(ctx, p, false)
	if err != nil {
		return CommitResult{}, err
	}
	isLowCode := domain.NormalizeAuthoringMode(p.AuthoringMode) == domain.AuthoringModeLowCode
	var parsedProj *domain.Project
	if isLowCode {
		var assets map[string][]byte
		var pErr error
		parsedProj, assets, pErr = ParseLowCodeBundle(remoteFiles, projectID, p.OwnerID)
		if pErr != nil {
			return CommitResult{}, pErr
		}
		if len(assets) > 0 {
			return CommitResult{}, &ProviderError{
				Sentinel: ErrUnsupportedEntry, StatusCode: http.StatusUnprocessableEntity,
				Code: "github_non_atomic_assets_revert", Message: "Reconciling asset-bearing Low-Code revert is blocked.",
			}
		}
	}
	newRev := localRev
	newDigest := ComputeTreeDigest(remoteFiles)
	if isLowCode {
		newDigest = ComputeLowCodeCanonicalDigest(remoteFiles)
	}
	if localRev == j.OriginalRev {
		var aErr error
		newRev, newDigest, aErr = s.applyRemoteFilesToLocal(ctx, p, binding, localFiles, remoteFiles, localRev,
			"Reconcile remote revert "+j.RemoteNewSHA[:min(8, len(j.RemoteNewSHA))], userID, isLowCode, parsedProj)
		if aErr != nil {
			return CommitResult{}, aErr
		}
	}
	now := s.now()
	binding.LastSyncedCommitSHA = j.RemoteNewSHA
	binding.LastSyncedLocalRev = newRev
	binding.LastSyncedDigest = newDigest
	binding.LastSyncedAt = &now
	binding.ManagedPaths = filterExportablePaths(sortedMapKeys(remoteFiles))
	binding.Status = "in_sync"
	binding.LastError = ""
	binding.UpdatedAt = now
	if err := s.repo.UpsertGitHubBinding(ctx, binding); err != nil {
		return CommitResult{}, err
	}
	if err := s.clearSyncJournal(projectID); err != nil {
		return CommitResult{}, err
	}
	return CommitResult{CommitSHA: j.RemoteNewSHA, LocalRevision: newRev}, nil
}
