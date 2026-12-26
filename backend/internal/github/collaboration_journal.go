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
	Op                   string `json:"op"`
	Phase                string `json:"phase"`
	RepoID               int64  `json:"repoId,omitempty"`
	OriginalBranch       string `json:"originalBranch,omitempty"`
	TargetBranch         string `json:"targetBranch,omitempty"`
	OriginalHead         string `json:"originalHead,omitempty"`
	TargetHead           string `json:"targetHead,omitempty"`
	RemoteNewSHA         string `json:"remoteNewSha,omitempty"`
	OriginalRev          int64  `json:"originalRev,omitempty"`
	AppliedRev           int64  `json:"appliedRev,omitempty"`
	OriginalDigest       string `json:"originalDigest,omitempty"`
	ExpectedTargetDigest string `json:"expectedTargetDigest,omitempty"`
	Error                string `json:"error,omitempty"`
}

func (s *Service) syncJournalPath(projectID string) string {
	return filepath.Join(s.projectsDir, ".github-sync-journals", projectID+".json")
}

func syncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer func() { _ = d.Close() }()
	return d.Sync()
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
		return nil, fmt.Errorf("corrupt sync recovery journal: %w", uErr)
	}
	return &j, nil
}

func (s *Service) writeSyncJournal(projectID string, j syncOpJournal) error {
	if s.projectsDir == "" {
		return nil
	}
	p := s.syncJournalPath(projectID)
	dir := filepath.Dir(p)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(j, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".sync-journal-*.tmp")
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
	if err := os.Rename(tmpName, p); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return syncDir(dir)
}

func (s *Service) clearSyncJournal(projectID string) error {
	if s.projectsDir == "" {
		return nil
	}
	p := s.syncJournalPath(projectID)
	err := os.Remove(p)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	return syncDir(filepath.Dir(p))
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
		Message: detail + ". Run ReconcileSyncJournal before mutating.",
	}
}

// ReconcilePendingRevert finishes local Workspace & binding reconciliation for a durably recorded revert journal.
func (s *Service) ReconcilePendingRevert(ctx context.Context, userID, projectID string) (CommitResult, error) {
	return s.ReconcileSyncJournal(ctx, userID, projectID)
}

// ReconcileSyncJournal deterministically reconciles an interrupted switch_branch or revert_commit
// without replaying ambiguous remote writes or overwriting diverged local edits/draft repairs.
func (s *Service) ReconcileSyncJournal(ctx context.Context, userID, projectID string) (CommitResult, error) {
	ctx, cancel := s.trackUserContext(ctx, userID)
	defer cancel()
	unlock := s.lockProject(projectID)
	defer unlock()

	j, err := s.readSyncJournal(projectID)
	if err != nil {
		return CommitResult{}, err
	}
	if j == nil {
		return CommitResult{}, &ProviderError{
			Sentinel: ErrConflict, StatusCode: http.StatusConflict, Code: "github_no_pending_recovery",
			Message: "No pending sync recovery journal exists.",
		}
	}
	p, binding, tok, _, _, err := s.loadAuthorizedBoundProject(ctx, userID, projectID)
	if err != nil {
		return CommitResult{}, err
	}
	if j.RepoID > 0 && binding.RepoID != j.RepoID {
		return CommitResult{}, &ProviderError{
			Sentinel: ErrConflict, StatusCode: http.StatusConflict, Code: "github_sync_recovery_binding_mismatch",
			Message: "Linked repository ID does not match recovery journal.",
		}
	}
	if binding.Branch != j.OriginalBranch && binding.Branch != j.TargetBranch {
		return CommitResult{}, &ProviderError{
			Sentinel: ErrConflict, StatusCode: http.StatusConflict, Code: "github_sync_recovery_binding_mismatch",
			Message: "Linked branch does not match recovery journal.",
		}
	}

	localFiles, localRev, localDigest, _, err := s.loadLocalPortableTree(ctx, p, false)
	if err != nil {
		return CommitResult{}, err
	}
	if j.OriginalDigest != "" && j.ExpectedTargetDigest != "" &&
		localDigest != j.OriginalDigest && localDigest != j.ExpectedTargetDigest {
		return CommitResult{}, &ProviderError{
			Sentinel: ErrConflict, StatusCode: http.StatusConflict, Code: "github_sync_recovery_local_diverged",
			Message: "Local workspace has diverged from both pre-operation and target snapshots; preserve local edits and resolve manually.",
		}
	}

	isLowCode := domain.NormalizeAuthoringMode(p.AuthoringMode) == domain.AuthoringModeLowCode
	switch j.Op {
	case "revert_commit":
		return s.reconcileRevertJournal(ctx, userID, p, binding, tok, j, localFiles, localRev, localDigest, isLowCode)
	case "switch_branch":
		return s.reconcileSwitchJournal(ctx, userID, p, binding, tok, j, localRev, localDigest, isLowCode)
	default:
		return CommitResult{}, &ProviderError{
			Sentinel: ErrConflict, StatusCode: http.StatusConflict, Code: "github_sync_recovery_required",
			Message: fmt.Sprintf("Unsupported sync journal operation %q.", j.Op),
		}
	}
}

func (s *Service) reconcileRevertJournal(
	ctx context.Context,
	userID string,
	p *domain.Project,
	binding *domain.GitHubProjectBinding,
	tok string,
	j *syncOpJournal,
	localFiles map[string][]byte,
	localRev int64,
	localDigest string,
	isLowCode bool,
) (CommitResult, error) {
	remoteSHA := j.RemoteNewSHA
	if j.Phase == "remote_pending" && remoteSHA == "" {
		headSHA, err := s.provider.GetBranchHead(ctx, tok, binding.Owner, binding.RepoName, j.TargetBranch)
		if err != nil {
			return CommitResult{}, err
		}
		if headSHA == j.OriginalHead {
			if localDigest != j.OriginalDigest {
				return CommitResult{}, &ProviderError{
					Sentinel: ErrConflict, StatusCode: http.StatusConflict, Code: "github_sync_recovery_local_diverged",
					Message: "Remote revert did not land, but local workspace changed; resolve manually.",
				}
			}
			if cErr := s.clearSyncJournal(p.ID); cErr != nil {
				return CommitResult{}, cErr
			}
			return CommitResult{LocalRevision: localRev}, nil
		}
		remoteSHA = headSHA
	}
	if remoteSHA == "" {
		return CommitResult{}, &ProviderError{
			Sentinel: ErrConflict, StatusCode: http.StatusConflict, Code: "github_sync_recovery_ambiguous",
			Message: "Remote revert commit SHA is unknown; remain blocked.",
		}
	}

	snap, err := s.provider.FetchSnapshot(ctx, tok, binding.Owner, binding.RepoName, remoteSHA)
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
	var parsedProj *domain.Project
	remoteDigest := ComputeTreeDigest(remoteFiles)
	if isLowCode {
		var assets map[string][]byte
		var pErr error
		parsedProj, assets, pErr = ParseLowCodeBundle(remoteFiles, p.ID, p.OwnerID)
		if pErr != nil {
			return CommitResult{}, pErr
		}
		if len(assets) > 0 {
			return CommitResult{}, &ProviderError{
				Sentinel: ErrUnsupportedEntry, StatusCode: http.StatusUnprocessableEntity,
				Code: "github_non_atomic_assets_revert", Message: "Reconciling asset-bearing Low-Code revert is blocked.",
			}
		}
		remoteDigest = ComputeLowCodeCanonicalDigest(remoteFiles)
	}
	if j.ExpectedTargetDigest != "" && remoteDigest != j.ExpectedTargetDigest {
		return CommitResult{}, &ProviderError{
			Sentinel: ErrConflict, StatusCode: http.StatusConflict, Code: "github_sync_recovery_ambiguous",
			Message: fmt.Sprintf("Remote commit %s digest does not match expected revert snapshot; remain blocked.", remoteSHA),
		}
	}

	newRev := localRev
	if localDigest != remoteDigest {
		var aErr error
		newRev, remoteDigest, aErr = s.applyRemoteFilesToLocal(ctx, p, binding, localFiles, remoteFiles, localRev,
			"Reconcile remote revert "+remoteSHA[:min(8, len(remoteSHA))], userID, isLowCode, parsedProj)
		if aErr != nil {
			return CommitResult{}, aErr
		}
	}
	now := s.now()
	binding.LastSyncedCommitSHA = remoteSHA
	binding.LastSyncedLocalRev = newRev
	binding.LastSyncedDigest = remoteDigest
	binding.LastSyncedAt = &now
	binding.ManagedPaths = filterExportablePaths(sortedMapKeys(remoteFiles))
	binding.Status = "in_sync"
	binding.LastError = ""
	binding.UpdatedAt = now
	if err := s.repo.UpsertGitHubBinding(ctx, binding); err != nil {
		return CommitResult{}, err
	}
	if err := s.clearSyncJournal(p.ID); err != nil {
		return CommitResult{}, err
	}
	return CommitResult{CommitSHA: remoteSHA, LocalRevision: newRev}, nil
}

func (s *Service) reconcileSwitchJournal(
	ctx context.Context,
	_ string,
	p *domain.Project,
	binding *domain.GitHubProjectBinding,
	tok string,
	j *syncOpJournal,
	localRev int64,
	localDigest string,
	isLowCode bool,
) (CommitResult, error) {
	if localDigest == j.OriginalDigest && binding.Branch == j.OriginalBranch {
		if err := s.clearSyncJournal(p.ID); err != nil {
			return CommitResult{}, err
		}
		return CommitResult{CommitSHA: j.OriginalHead, LocalRevision: localRev}, nil
	}
	if j.ExpectedTargetDigest != "" && localDigest == j.ExpectedTargetDigest && j.TargetHead != "" {
		snap, err := s.provider.FetchSnapshot(ctx, tok, binding.Owner, binding.RepoName, j.TargetHead)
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
		targetDigest := ComputeTreeDigest(remoteFiles)
		if isLowCode {
			targetDigest = ComputeLowCodeCanonicalDigest(remoteFiles)
		}
		if targetDigest != j.ExpectedTargetDigest {
			return CommitResult{}, &ProviderError{
				Sentinel: ErrConflict, StatusCode: http.StatusConflict, Code: "github_sync_recovery_ambiguous",
				Message: "Target snapshot digest mismatch during branch switch recovery.",
			}
		}
		now := s.now()
		binding.Branch = j.TargetBranch
		binding.LastSyncedCommitSHA = j.TargetHead
		binding.LastSyncedLocalRev = localRev
		binding.LastSyncedDigest = localDigest
		binding.LastSyncedAt = &now
		binding.ManagedPaths = filterExportablePaths(sortedMapKeys(remoteFiles))
		binding.Status = "in_sync"
		binding.LastError = ""
		binding.UpdatedAt = now
		if err := s.repo.UpsertGitHubBinding(ctx, binding); err != nil {
			return CommitResult{}, err
		}
		if err := s.clearSyncJournal(p.ID); err != nil {
			return CommitResult{}, err
		}
		return CommitResult{CommitSHA: j.TargetHead, LocalRevision: localRev}, nil
	}
	return CommitResult{}, &ProviderError{
		Sentinel: ErrConflict, StatusCode: http.StatusConflict, Code: "github_sync_recovery_local_diverged",
		Message: "Local workspace does not match original or target branch snapshot; resolve manually.",
	}
}
