package github

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/uuid"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
)

// SwitchBranchAndSyncRequest configures safe branch switch + pinned snapshot synchronization.
type SwitchBranchAndSyncRequest struct {
	TargetBranch       string
	ExpectedRepoID     int64
	ExpectedLocalRev   int64
	ExpectedRemoteHead string
	ExpectEmptyRemote  bool
	ActorID            string
	CredentialID       string
	Authorize          AuthorizeTargetFunc
}

// SwitchBranchAndSyncResult reports the resulting binding and sync outcome.
type SwitchBranchAndSyncResult struct {
	ProjectID        string `json:"projectId"`
	Branch           string `json:"branch"`
	LocalRevision    int64  `json:"localRevision"`
	RemoteHeadSHA    string `json:"remoteHeadSha,omitempty"`
	EmptyRemote      bool   `json:"emptyRemote,omitempty"`
	Synchronized     bool   `json:"synchronized"`
	ChangedFileCount int    `json:"changedFileCount,omitempty"`
}

// RefreshResult reports read-only remote head and divergence without mutating local source.
type RefreshResult struct {
	ProjectID           string `json:"projectId"`
	Branch              string `json:"branch"`
	LocalRevision       int64  `json:"localRevision"`
	LastSyncedCommitSHA string `json:"lastSyncedCommitSha,omitempty"`
	RemoteHeadSHA       string `json:"remoteHeadSha,omitempty"`
	EmptyRemote         bool   `json:"emptyRemote,omitempty"`
	Behind              bool   `json:"behind"`
}

// SwitchBranchAndSync atomically switches to an existing branch and synchronizes its exact pinned snapshot
// under a single project lock. Any validation, authorization, or fetch failure leaves branch, baseline,
// and local source completely unchanged.
func (s *Service) SwitchBranchAndSync(ctx context.Context, userID, projectID string, req SwitchBranchAndSyncRequest) (SwitchBranchAndSyncResult, error) {
	ctx, cancel := s.trackUserContext(ctx, userID)
	defer cancel()
	unlock := s.lockProject(projectID)
	defer unlock()

	if err := s.ensureNoSyncRecoveryRequired(projectID); err != nil {
		return SwitchBranchAndSyncResult{}, err
	}
	p, binding, tok, ghUID, instID, err := s.loadAuthorizedBoundProject(ctx, userID, projectID)
	if err != nil {
		return SwitchBranchAndSyncResult{}, err
	}
	targetBranch := strings.TrimSpace(req.TargetBranch)
	if targetBranch == "" {
		return SwitchBranchAndSyncResult{}, &ProviderError{Sentinel: ErrInvalidInput, StatusCode: http.StatusBadRequest, Code: "github_invalid_branch", Message: "Target branch is required."}
	}
	if req.ExpectedRepoID > 0 && binding.RepoID != req.ExpectedRepoID {
		return SwitchBranchAndSyncResult{}, &ProviderError{Sentinel: ErrConflict, StatusCode: http.StatusConflict, Code: "github_repo_mismatch", Message: "Linked repository ID does not match expectedRepoId."}
	}
	if err := s.ensureNoStagedOrPending(ctx, userID, projectID, binding, "switching branches"); err != nil {
		return SwitchBranchAndSyncResult{}, err
	}
	localFiles, localRev, localDigest, _, err := s.loadLocalPortableTree(ctx, p, false)
	if err != nil {
		return SwitchBranchAndSyncResult{}, err
	}
	if localRev != req.ExpectedLocalRev {
		return SwitchBranchAndSyncResult{}, &ProviderError{Sentinel: ErrConflict, StatusCode: http.StatusConflict, Code: "github_stale_local_revision", Message: "Local project revision changed concurrently."}
	}
	hasLocalUnsynced := (binding.LastSyncedDigest == "" && len(localFiles) > 0) ||
		(binding.LastSyncedDigest != "" && localDigest != binding.LastSyncedDigest)
	if hasLocalUnsynced {
		return SwitchBranchAndSyncResult{}, &ProviderError{
			Sentinel:   ErrConflict,
			StatusCode: http.StatusConflict,
			Code:       "github_dirty_workspace",
			Message:    "Commit, push, or discard local/staged/pending changes before switching branches.",
		}
	}

	// Verify target branch exists and matches pinned remote head before mutating anything.
	headSHA, hErr := s.provider.GetBranchHead(ctx, tok, binding.Owner, binding.RepoName, targetBranch)
	if errors.Is(hErr, ErrEmptyRepo) {
		if !req.ExpectEmptyRemote {
			return SwitchBranchAndSyncResult{}, &ProviderError{Sentinel: ErrConflict, StatusCode: http.StatusConflict, Code: "github_empty_remote", Message: "Target branch is empty; set expectEmptyRemote=true to switch."}
		}
		if req.Authorize != nil {
			if aErr := req.Authorize(AuthorizedTarget{
				GitHubUserID: ghUID, InstallationID: instID, RepoID: binding.RepoID,
				Branch: targetBranch, LocalRev: localRev, IsEmptyRemote: true,
			}); aErr != nil {
				return SwitchBranchAndSyncResult{}, aErr
			}
		}
		now := s.now()
		binding.Branch = targetBranch
		binding.LastSyncedCommitSHA = ""
		binding.LastSyncedDigest = ""
		binding.LastSyncedLocalRev = localRev
		binding.UpdatedAt = now
		if err := s.repo.UpsertGitHubBinding(ctx, binding); err != nil {
			return SwitchBranchAndSyncResult{}, err
		}
		_ = s.recordAudit(ctx, projectID, userID, actorOrUser(req.ActorID, userID), req.CredentialID, "switch_branch", binding.RepoID, targetBranch, localRev, "", "", "ok", "Switched to empty branch "+targetBranch)
		return SwitchBranchAndSyncResult{
			ProjectID: projectID, Branch: targetBranch, LocalRevision: localRev, EmptyRemote: true, Synchronized: true,
		}, nil
	}
	if hErr != nil {
		return SwitchBranchAndSyncResult{}, hErr
	}
	if strings.TrimSpace(req.ExpectedRemoteHead) == "" || headSHA != req.ExpectedRemoteHead {
		return SwitchBranchAndSyncResult{}, &ProviderError{Sentinel: ErrConflict, StatusCode: http.StatusConflict, Code: "github_remote_head_conflict", Message: "Target branch head SHA does not match expectedRemoteHead."}
	}

	snap, err := s.provider.FetchSnapshot(ctx, tok, binding.Owner, binding.RepoName, headSHA)
	if err != nil {
		return SwitchBranchAndSyncResult{}, err
	}
	if vErr := validateCompleteSnapshot(snap); vErr != nil {
		return SwitchBranchAndSyncResult{}, vErr
	}
	remoteFiles := make(map[string][]byte, len(snap.Files))
	for _, f := range snap.Files {
		remoteFiles[f.Path] = f.Content
	}

	isLowCode := domain.NormalizeAuthoringMode(p.AuthoringMode) == domain.AuthoringModeLowCode
	var parsedProj *domain.Project
	if isLowCode {
		var assets map[string][]byte
		var pErr error
		parsedProj, assets, pErr = ParseLowCodeBundle(remoteFiles, projectID, p.OwnerID)
		if pErr != nil {
			return SwitchBranchAndSyncResult{}, pErr
		}
		if len(assets) > 0 {
			return SwitchBranchAndSyncResult{}, &ProviderError{
				Sentinel: ErrUnsupportedEntry, StatusCode: http.StatusUnprocessableEntity,
				Code: "github_non_atomic_assets_pull", Message: "Switching to asset-bearing Low-Code branches is blocked until atomic asset revisions are supported.",
			}
		}
	}

	// Authorize & consume single-use grant ONLY after all preconditions and remote snapshot validation succeed.
	if req.Authorize != nil {
		if aErr := req.Authorize(AuthorizedTarget{
			GitHubUserID: ghUID, InstallationID: instID, RepoID: binding.RepoID,
			Branch: targetBranch, LocalRev: localRev, RemoteHead: headSHA,
		}); aErr != nil {
			return SwitchBranchAndSyncResult{}, aErr
		}
	}

	origProj := *p
	prevBranch := binding.Branch
	prevHead := binding.LastSyncedCommitSHA
	targetDigest := ComputeTreeDigest(remoteFiles)
	if isLowCode {
		targetDigest = ComputeLowCodeCanonicalDigest(remoteFiles)
	}
	journal := syncOpJournal{
		Op: "switch_branch", Phase: "applying_local",
		RepoID:         binding.RepoID,
		OriginalBranch: prevBranch, TargetBranch: targetBranch,
		OriginalHead: prevHead, TargetHead: headSHA,
		OriginalRev: localRev, OriginalDigest: localDigest, ExpectedTargetDigest: targetDigest,
	}
	if jErr := s.writeSyncJournal(projectID, journal); jErr != nil {
		return SwitchBranchAndSyncResult{}, jErr
	}
	newRev, newDigest, applyErr := s.applyRemoteFilesToLocal(ctx, p, binding, localFiles, remoteFiles, localRev,
		fmt.Sprintf("Switch branch to %s (%s)", targetBranch, headSHA[:min(8, len(headSHA))]), actorOrUser(req.ActorID, userID), isLowCode, parsedProj)
	if applyErr != nil {
		journal.Error = applyErr.Error()
		_ = s.writeSyncJournal(projectID, journal)
		return SwitchBranchAndSyncResult{}, applyErr
	}

	now := s.now()
	binding.Branch = targetBranch
	binding.LastSyncedCommitSHA = headSHA
	binding.LastSyncedLocalRev = newRev
	binding.LastSyncedDigest = newDigest
	binding.LastSyncedAt = &now
	binding.ManagedPaths = filterExportablePaths(sortedMapKeys(remoteFiles))
	binding.Status = "in_sync"
	binding.LastError = ""
	binding.UpdatedAt = now
	var saveErr error
	if s.testBeforeBindingSave != nil {
		saveErr = s.testBeforeBindingSave()
	}
	if saveErr == nil {
		saveErr = s.repo.UpsertGitHubBinding(ctx, binding)
	}
	if saveErr != nil {
		binding.Branch = prevBranch
		rbErr := s.rollbackLocalAfterApplyFailure(ctx, &origProj, localRev, newRev, actorOrUser(req.ActorID, userID), isLowCode)
		if rbErr != nil {
			journal.Phase = "rollback_failed"
			journal.AppliedRev = newRev
			journal.Error = fmt.Sprintf("binding save failed (%v); local rollback failed (%v)", saveErr, rbErr)
			_ = s.writeSyncJournal(projectID, journal)
			return SwitchBranchAndSyncResult{}, &ProviderError{
				Sentinel: ErrConflict, StatusCode: http.StatusInternalServerError, Code: "github_sync_recovery_required",
				Message: journal.Error,
			}
		}
		if cErr := s.clearSyncJournal(projectID); cErr != nil {
			return SwitchBranchAndSyncResult{}, cErr
		}
		return SwitchBranchAndSyncResult{}, saveErr
	}
	if cErr := s.clearSyncJournal(projectID); cErr != nil {
		return SwitchBranchAndSyncResult{}, cErr
	}
	_ = s.recordAudit(ctx, projectID, userID, actorOrUser(req.ActorID, userID), req.CredentialID, "switch_branch", binding.RepoID, targetBranch, newRev, prevHead, headSHA, "ok", "Switched to "+targetBranch)
	return SwitchBranchAndSyncResult{
		ProjectID:     projectID,
		Branch:        targetBranch,
		LocalRevision: newRev,
		RemoteHeadSHA: headSHA,
		Synchronized:  true,
	}, nil
}

func (s *Service) applyRemoteFilesToLocal(
	ctx context.Context,
	p *domain.Project,
	binding *domain.GitHubProjectBinding,
	localFiles, remoteFiles map[string][]byte,
	localRev int64,
	message, actor string,
	isLowCode bool,
	parsedProj *domain.Project,
) (int64, string, error) {
	if isLowCode {
		_, assets, pErr := ParseLowCodeBundle(remoteFiles, p.ID, p.OwnerID)
		if pErr != nil {
			return 0, "", pErr
		}
		rollbackAssets, cleanupAssets, aErr := s.stageAndSwapLowCodeAssets(p.ID, assets)
		if aErr != nil {
			return 0, "", aErr
		}
		if as, ok := s.projects.(atomicProjectStore); ok {
			exp := localRev
			_, rev, err := as.SaveProjectWithRevision(ctx, *parsedProj, &exp)
			if err != nil {
				_ = rollbackAssets()
				return 0, "", err
			}
			cleanupAssets()
			return rev, ComputeLowCodeCanonicalDigest(remoteFiles), nil
		}
		if err := s.projects.SaveProject(ctx, parsedProj); err != nil {
			_ = rollbackAssets()
			return 0, "", err
		}
		cleanupAssets()
		return localRev + 1, ComputeLowCodeCanonicalDigest(remoteFiles), nil
	}
	ops := make([]sourcefiles.ChangeOp, 0, len(remoteFiles)+len(localFiles))
	for pathKey, content := range remoteFiles {
		ops = append(ops, sourcefiles.ChangeOp{Op: "upsert", Path: pathKey, Content: string(content)})
	}
	for pathKey := range localFiles {
		if _, ok := remoteFiles[pathKey]; !ok && isManagedPath(binding.ManagedPaths, pathKey) {
			ops = append(ops, sourcefiles.ChangeOp{Op: "delete", Path: pathKey})
		}
	}
	newRev := localRev
	if len(ops) > 0 {
		meta, err := s.sourceFiles.ApplyChangeset(ctx, p.ID, sourcefiles.ChangesetRequest{
			ExpectedRevision: localRev, Message: message, Author: actor, Source: "github", Ops: ops,
		})
		if err != nil {
			return 0, "", err
		}
		newRev = meta.Revision
	}
	return newRev, ComputeTreeDigest(remoteFiles), nil
}

func (s *Service) rollbackLocalAfterApplyFailure(ctx context.Context, origProj *domain.Project, origRev, newRev int64, actor string, isLowCode bool) error {
	if s.testBeforeRollback != nil {
		if err := s.testBeforeRollback(); err != nil {
			return err
		}
	}
	if isLowCode {
		if as, ok := s.projects.(atomicProjectStore); ok {
			exp := newRev
			_, _, err := as.SaveProjectWithRevision(ctx, *origProj, &exp)
			return err
		}
		return s.projects.SaveProject(ctx, origProj)
	}
	if newRev > origRev && s.sourceFiles != nil {
		_, err := s.sourceFiles.Revert(ctx, origProj.ID, origRev, newRev, actor, "github", "Rollback failed branch switch")
		return err
	}
	return nil
}

func (s *Service) stageAndSwapLowCodeAssets(projectID string, assets map[string][]byte) (rollback func() error, cleanup func(), err error) {
	noop := func() error { return nil }
	noopClean := func() {}
	if len(assets) == 0 && strings.TrimSpace(s.projectsDir) == "" {
		return noop, noopClean, nil
	}
	if strings.TrimSpace(s.projectsDir) == "" {
		return noop, noopClean, &ProviderError{
			Sentinel: ErrUnsupportedEntry, StatusCode: http.StatusInternalServerError,
			Code: "github_projects_dir_unconfigured", Message: "projectsDir must be configured to apply Low-Code assets atomically.",
		}
	}
	projRoot := filepath.Join(s.projectsDir, projectID)
	assetsDir := filepath.Join(projRoot, "assets")
	if len(assets) == 0 {
		// No remote assets; if local assetsDir exists, back it up and remove atomically.
		if _, statErr := os.Stat(assetsDir); os.IsNotExist(statErr) {
			return noop, noopClean, nil
		}
		backupDir := filepath.Join(projRoot, ".assets-backup-"+uuid.NewString()[:8])
		if rErr := os.Rename(assetsDir, backupDir); rErr != nil {
			return noop, noopClean, rErr
		}
		return func() error { return os.Rename(backupDir, assetsDir) }, func() { _ = os.RemoveAll(backupDir) }, nil
	}
	if err := os.MkdirAll(projRoot, 0o750); err != nil {
		return noop, noopClean, err
	}
	stageDir := filepath.Join(projRoot, ".assets-stage-"+uuid.NewString()[:8])
	if err := os.MkdirAll(stageDir, 0o750); err != nil {
		return noop, noopClean, err
	}
	for rawName, blob := range assets {
		clean := filepath.ToSlash(filepath.Clean(strings.TrimSpace(rawName)))
		if clean == "" || clean == "." || strings.HasPrefix(clean, "../") || filepath.IsAbs(clean) {
			_ = os.RemoveAll(stageDir)
			return noop, noopClean, &ProviderError{
				Sentinel: ErrUnsupportedEntry, StatusCode: http.StatusUnprocessableEntity,
				Code: "github_invalid_asset_path", Message: fmt.Sprintf("Invalid Low-Code asset path %q", rawName),
			}
		}
		dest := filepath.Join(stageDir, filepath.FromSlash(clean))
		if err := os.MkdirAll(filepath.Dir(dest), 0o750); err != nil {
			_ = os.RemoveAll(stageDir)
			return noop, noopClean, err
		}
		if err := os.WriteFile(dest, blob, 0o600); err != nil {
			_ = os.RemoveAll(stageDir)
			return noop, noopClean, err
		}
	}
	var backupDir string
	if _, statErr := os.Stat(assetsDir); statErr == nil {
		backupDir = filepath.Join(projRoot, ".assets-backup-"+uuid.NewString()[:8])
		if rErr := os.Rename(assetsDir, backupDir); rErr != nil {
			_ = os.RemoveAll(stageDir)
			return noop, noopClean, rErr
		}
	}
	if rErr := os.Rename(stageDir, assetsDir); rErr != nil {
		_ = os.RemoveAll(stageDir)
		if backupDir != "" {
			_ = os.Rename(backupDir, assetsDir)
		}
		return noop, noopClean, rErr
	}
	rb := func() error {
		_ = os.RemoveAll(assetsDir)
		if backupDir != "" {
			return os.Rename(backupDir, assetsDir)
		}
		return nil
	}
	cl := func() {
		if backupDir != "" {
			_ = os.RemoveAll(backupDir)
		}
	}
	return rb, cl, nil
}

// RefreshRemoteReadOnly checks the remote branch head without mutating local source or binding.
func (s *Service) RefreshRemoteReadOnly(ctx context.Context, userID, projectID string) (RefreshResult, error) {
	p, binding, tok, _, _, err := s.loadAuthorizedBoundProject(ctx, userID, projectID)
	if err != nil {
		return RefreshResult{}, err
	}
	_, localRev, _, _, err := s.loadLocalPortableTree(ctx, p, false)
	if err != nil {
		return RefreshResult{}, err
	}
	headSHA, hErr := s.provider.GetBranchHead(ctx, tok, binding.Owner, binding.RepoName, binding.Branch)
	if errors.Is(hErr, ErrEmptyRepo) {
		return RefreshResult{
			ProjectID: projectID, Branch: binding.Branch, LocalRevision: localRev,
			LastSyncedCommitSHA: binding.LastSyncedCommitSHA, EmptyRemote: true,
		}, nil
	}
	if hErr != nil {
		return RefreshResult{}, hErr
	}
	return RefreshResult{
		ProjectID:           projectID,
		Branch:              binding.Branch,
		LocalRevision:       localRev,
		LastSyncedCommitSHA: binding.LastSyncedCommitSHA,
		RemoteHeadSHA:       headSHA,
		Behind:              binding.LastSyncedCommitSHA != "" && headSHA != binding.LastSyncedCommitSHA,
	}, nil
}

// DeleteBranchSafe deletes a non-current, non-default, unprotected remote branch with explicit confirmation and grant.
func (s *Service) DeleteBranchSafe(ctx context.Context, userID, projectID, branch, expectedRemoteHead string, authorize AuthorizeTargetFunc) error {
	ctx, cancel := s.trackUserContext(ctx, userID)
	defer cancel()
	unlock := s.lockProject(projectID)
	defer unlock()

	if err := s.ensureNoSyncRecoveryRequired(projectID); err != nil {
		return err
	}
	_, binding, tok, ghUID, instID, err := s.loadAuthorizedBoundProject(ctx, userID, projectID)
	if err != nil {
		return err
	}
	collab, ok := s.provider.(CollaborationProvider)
	if !ok {
		return &ProviderError{Sentinel: ErrInvalidInput, StatusCode: http.StatusNotImplemented, Code: "github_collab_unsupported", Message: "Branch deletion is not supported by the active provider."}
	}
	target := strings.TrimSpace(branch)
	if target == "" || target == binding.Branch {
		return &ProviderError{Sentinel: ErrConflict, StatusCode: http.StatusConflict, Code: "github_delete_current_branch", Message: "Cannot delete the currently bound branch."}
	}
	repoInfo, err := s.provider.GetRepo(ctx, tok, binding.Owner, binding.RepoName)
	if err != nil {
		return err
	}
	if target == repoInfo.DefaultBranch {
		return &ProviderError{Sentinel: ErrForbidden, StatusCode: http.StatusForbidden, Code: "github_delete_default_branch", Message: "Cannot delete the repository default branch."}
	}
	branches, err := s.provider.ListBranches(ctx, tok, binding.Owner, binding.RepoName, 1, 100)
	if err != nil {
		return err
	}
	var found *Branch
	for i := range branches {
		if branches[i].Name == target {
			found = &branches[i]
			break
		}
	}
	if found == nil {
		return &ProviderError{Sentinel: ErrNotFound, StatusCode: http.StatusNotFound, Code: "github_branch_not_found", Message: fmt.Sprintf("Branch %q not found.", target)}
	}
	if found.Protected {
		return &ProviderError{Sentinel: ErrForbidden, StatusCode: http.StatusForbidden, Code: "github_delete_protected_branch", Message: fmt.Sprintf("Branch %q is protected and cannot be deleted.", target)}
	}
	if strings.TrimSpace(expectedRemoteHead) == "" || found.CommitSHA != expectedRemoteHead {
		return &ProviderError{Sentinel: ErrConflict, StatusCode: http.StatusConflict, Code: "github_remote_head_conflict", Message: "Target branch head SHA does not match expectedRemoteHead."}
	}
	if err := s.ensureNoStagedOrPending(ctx, userID, projectID, binding, "deleting branch"); err != nil {
		return err
	}
	if authorize != nil {
		if aErr := authorize(AuthorizedTarget{
			GitHubUserID: ghUID, InstallationID: instID, RepoID: binding.RepoID, Branch: target, RemoteHead: found.CommitSHA,
		}); aErr != nil {
			return aErr
		}
	}
	return collab.DeleteBranch(ctx, tok, binding.Owner, binding.RepoName, target, found.CommitSHA)
}

// RevertCommitSafe creates a forward revert commit for a verified current-head single-parent commit,
// enforcing clean workspace, portable path, secret hygiene, and deletion guards, and reconciles local/remote state.
func (s *Service) RevertCommitSafe(ctx context.Context, userID, projectID, targetSHA, expectedRemoteHead, message string, expectedLocalRev int64, confirmDeletions bool, authorize AuthorizeTargetFunc) (CommitResult, error) {
	ctx, cancel := s.trackUserContext(ctx, userID)
	defer cancel()
	unlock := s.lockProject(projectID)
	defer unlock()

	if err := s.ensureNoSyncRecoveryRequired(projectID); err != nil {
		return CommitResult{}, err
	}
	p, binding, tok, ghUID, instID, err := s.loadAuthorizedBoundProject(ctx, userID, projectID)
	if err != nil {
		return CommitResult{}, err
	}
	if err := s.ensureNoStagedOrPending(ctx, userID, projectID, binding, "revert commit"); err != nil {
		return CommitResult{}, err
	}
	localFiles, localRev, localDigest, _, err := s.loadLocalPortableTree(ctx, p, false)
	if err != nil {
		return CommitResult{}, err
	}
	if localRev != expectedLocalRev {
		return CommitResult{}, &ProviderError{Sentinel: ErrConflict, StatusCode: http.StatusConflict, Code: "github_local_revision_conflict", Message: "Local revision changed concurrently."}
	}
	if (binding.LastSyncedDigest == "" && len(localFiles) > 0) || (binding.LastSyncedDigest != "" && localDigest != binding.LastSyncedDigest) {
		return CommitResult{}, &ProviderError{Sentinel: ErrConflict, StatusCode: http.StatusConflict, Code: "github_dirty_workspace", Message: "Commit, push, or discard unsynced local changes before reverting."}
	}
	headSHA, err := s.provider.GetBranchHead(ctx, tok, binding.Owner, binding.RepoName, binding.Branch)
	if err != nil {
		return CommitResult{}, err
	}
	if headSHA != expectedRemoteHead {
		return CommitResult{}, &ProviderError{Sentinel: ErrConflict, StatusCode: http.StatusConflict, Code: "github_remote_head_conflict", Message: "Remote branch head changed concurrently."}
	}
	if strings.TrimSpace(targetSHA) != headSHA {
		return CommitResult{}, &ProviderError{Sentinel: ErrConflict, StatusCode: http.StatusConflict, Code: "github_revert_not_head", Message: "Only the verified current branch head commit can be safely reverted."}
	}
	hp, ok := s.provider.(HistoryProvider)
	if !ok {
		return CommitResult{}, &ProviderError{Sentinel: ErrInvalidInput, StatusCode: http.StatusNotImplemented, Code: "github_history_unsupported", Message: "Commit detail lookup is not supported by the active provider."}
	}
	detail, err := hp.GetCommitDetail(ctx, tok, binding.Owner, binding.RepoName, targetSHA)
	if err != nil {
		return CommitResult{}, err
	}
	if len(detail.Parents) != 1 {
		return CommitResult{}, &ProviderError{Sentinel: ErrConflict, StatusCode: http.StatusConflict, Code: "github_revert_merge_or_root_unsupported", Message: "Only single-parent commits can be safely reverted."}
	}
	headSnap, err := s.provider.FetchSnapshot(ctx, tok, binding.Owner, binding.RepoName, headSHA)
	if err != nil {
		return CommitResult{}, err
	}
	if err := validateCompleteSnapshot(headSnap); err != nil {
		return CommitResult{}, err
	}
	parentSnap, err := s.provider.FetchSnapshot(ctx, tok, binding.Owner, binding.RepoName, detail.Parents[0])
	if err != nil {
		return CommitResult{}, err
	}
	if err := validateCompleteSnapshot(parentSnap); err != nil {
		return CommitResult{}, err
	}
	headMap := make(map[string][]byte, len(headSnap.Files))
	for _, f := range headSnap.Files {
		headMap[f.Path] = f.Content
	}
	parentMap := make(map[string][]byte, len(parentSnap.Files))
	for _, f := range parentSnap.Files {
		parentMap[f.Path] = f.Content
	}
	var additions []CommitFileChange
	additionsMap := make(map[string][]byte)
	var deletions []string
	for pPath, pBytes := range parentMap {
		if clean, reason := ValidateExportPath(pPath); reason != "" || clean == "" {
			return CommitResult{}, &ProviderError{Sentinel: ErrInvalidInput, StatusCode: http.StatusUnprocessableEntity, Code: "github_non_portable_path", Message: fmt.Sprintf("Parent snapshot path %q violates portable path rules: %s", pPath, reason)}
		}
		if curBytes, exists := headMap[pPath]; !exists || string(curBytes) != string(pBytes) {
			additions = append(additions, CommitFileChange{Path: pPath, Content: pBytes})
			additionsMap[pPath] = pBytes
		}
	}
	for hPath := range headMap {
		if _, exists := parentMap[hPath]; !exists {
			deletions = append(deletions, hPath)
		}
	}
	if len(additions) == 0 && len(deletions) == 0 {
		return CommitResult{}, &ProviderError{Sentinel: ErrInvalidInput, StatusCode: http.StatusBadRequest, Code: "github_empty_revert", Message: "Target commit has no revertible file changes."}
	}
	if len(deletions) > 0 && !confirmDeletions {
		return CommitResult{}, &ProviderError{Sentinel: ErrConflict, StatusCode: http.StatusConflict, Code: "github_confirm_deletions_required", Message: "Confirm file deletions (confirmDeletions=true) before reverting."}
	}
	for pPath, content := range additionsMap {
		for _, w := range ScanContentFindings(pPath, content, "revert") {
			if w.Severity == "block" {
				return CommitResult{}, &ProviderError{Sentinel: ErrInvalidInput, StatusCode: http.StatusUnprocessableEntity, Code: "github_blocked_content", Message: w.Reason}
			}
		}
	}

	isLowCode := domain.NormalizeAuthoringMode(p.AuthoringMode) == domain.AuthoringModeLowCode
	var parsedProj *domain.Project
	expectedTargetDigest := ComputeTreeDigest(parentMap)
	if isLowCode {
		var assets map[string][]byte
		var pErr error
		parsedProj, assets, pErr = ParseLowCodeBundle(parentMap, projectID, p.OwnerID)
		if pErr != nil {
			return CommitResult{}, pErr
		}
		if len(assets) > 0 {
			return CommitResult{}, &ProviderError{
				Sentinel: ErrUnsupportedEntry, StatusCode: http.StatusUnprocessableEntity,
				Code: "github_non_atomic_assets_revert", Message: "Reverting to asset-bearing Low-Code snapshots is blocked until atomic asset revisions are supported.",
			}
		}
		expectedTargetDigest = ComputeLowCodeCanonicalDigest(parentMap)
	}
	if authorize != nil {
		if aErr := authorize(AuthorizedTarget{
			GitHubUserID: ghUID, InstallationID: instID, RepoID: binding.RepoID, Branch: binding.Branch, LocalRev: localRev, RemoteHead: headSHA,
		}); aErr != nil {
			return CommitResult{}, aErr
		}
	}
	msg := strings.TrimSpace(message)
	if msg == "" {
		msg = fmt.Sprintf("Revert %q (%s)", detail.Message, targetSHA[:min(7, len(targetSHA))])
	}
	// Persist write-ahead intent journal BEFORE any remote write so ambiguous errors/crashes never replay blindly.
	journal := syncOpJournal{
		Op: "revert_commit", Phase: "remote_pending",
		RepoID:         binding.RepoID,
		OriginalBranch: binding.Branch, TargetBranch: binding.Branch,
		OriginalHead: headSHA, OriginalRev: localRev,
		OriginalDigest: localDigest, ExpectedTargetDigest: expectedTargetDigest,
	}
	if jErr := s.writeSyncJournal(projectID, journal); jErr != nil {
		return CommitResult{}, jErr
	}
	res, err := s.provider.CommitOnBranch(ctx, tok, binding.Owner, binding.RepoName, binding.Branch, headSHA, msg, additions, deletions)
	if err != nil {
		journal.Error = err.Error()
		_ = s.writeSyncJournal(projectID, journal)
		return CommitResult{}, &ProviderError{
			Sentinel: ErrConflict, StatusCode: http.StatusConflict, Code: "github_revert_recovery_required",
			Message: fmt.Sprintf("Remote revert outcome is ambiguous (%v). Inspect GitHub branch history and resolve via POST /api/v1/projects/%s/github/recovery/reconcile.", err, projectID),
		}
	}
	journal.Phase = "remote_committed"
	journal.RemoteNewSHA = res.CommitSHA
	if jErr := s.writeSyncJournal(projectID, journal); jErr != nil {
		return CommitResult{}, &ProviderError{
			Sentinel: ErrConflict, StatusCode: http.StatusConflict, Code: "github_revert_recovery_required",
			Message: fmt.Sprintf("Remote revert commit %s succeeded, but journal update failed (%v). Resolve via POST /api/v1/projects/%s/github/recovery/reconcile.", res.CommitSHA, jErr, projectID),
		}
	}
	var newRev int64
	var newDigest string
	var applyErr error
	if s.testBeforeRevertLocalApply != nil {
		applyErr = s.testBeforeRevertLocalApply()
	}
	if applyErr == nil {
		newRev, newDigest, applyErr = s.applyRemoteFilesToLocal(ctx, p, binding, localFiles, parentMap, localRev, msg, userID, isLowCode, parsedProj)
	}
	if applyErr != nil {
		journal.Error = applyErr.Error()
		_ = s.writeSyncJournal(projectID, journal)
		return CommitResult{}, &ProviderError{
			Sentinel: ErrConflict, StatusCode: http.StatusConflict, Code: "github_revert_recovery_required",
			Message: fmt.Sprintf("Remote revert commit %s succeeded, but local reconciliation failed (%v). Call ReconcilePendingRevert to complete local sync.", res.CommitSHA, applyErr),
		}
	}
	now := s.now()
	binding.LastSyncedCommitSHA = res.CommitSHA
	binding.LastSyncedLocalRev = newRev
	binding.LastSyncedDigest = newDigest
	binding.LastSyncedAt = &now
	binding.ManagedPaths = filterExportablePaths(sortedMapKeys(parentMap))
	binding.Status = "in_sync"
	binding.UpdatedAt = now
	var saveErr error
	if s.testBeforeBindingSave != nil {
		saveErr = s.testBeforeBindingSave()
	}
	if saveErr == nil {
		saveErr = s.repo.UpsertGitHubBinding(ctx, binding)
	}
	if saveErr != nil {
		journal.AppliedRev = newRev
		journal.Error = saveErr.Error()
		_ = s.writeSyncJournal(projectID, journal)
		return CommitResult{}, &ProviderError{
			Sentinel: ErrConflict, StatusCode: http.StatusConflict, Code: "github_revert_recovery_required",
			Message: fmt.Sprintf("Remote revert commit %s succeeded and local source updated to r%d, but binding save failed (%v). Call ReconcilePendingRevert.", res.CommitSHA, newRev, saveErr),
		}
	}
	if cErr := s.clearSyncJournal(projectID); cErr != nil {
		return CommitResult{}, cErr
	}
	res.LocalRevision = newRev
	return res, nil
}

func (s *Service) requireCollab(ctx context.Context, userID, projectID string) (*domainProjectBindingWrap, CollaborationProvider, string, int64, int64, error) {
	_, binding, tok, ghUID, instID, err := s.loadAuthorizedBoundProject(ctx, userID, projectID)
	if err != nil {
		return nil, nil, "", 0, 0, err
	}
	collab, ok := s.provider.(CollaborationProvider)
	if !ok {
		return nil, nil, "", 0, 0, &ProviderError{Sentinel: ErrInvalidInput, StatusCode: http.StatusNotImplemented, Code: "github_collab_unsupported", Message: "GitHub collaboration endpoints are not supported by the active provider."}
	}
	return &domainProjectBindingWrap{repoID: binding.RepoID, owner: binding.Owner, repo: binding.RepoName, branch: binding.Branch}, collab, tok, ghUID, instID, nil
}

type domainProjectBindingWrap struct {
	repoID int64
	owner  string
	repo   string
	branch string
}

func (s *Service) ListLinkedIssues(ctx context.Context, userID, projectID, state string, page, perPage int) ([]IssueSummary, error) {
	b, collab, tok, _, _, err := s.requireCollab(ctx, userID, projectID)
	if err != nil {
		return nil, err
	}
	return collab.ListIssues(ctx, tok, b.owner, b.repo, state, page, perPage)
}

func (s *Service) GetLinkedIssue(ctx context.Context, userID, projectID string, number, maxComments int) (IssueDetail, error) {
	b, collab, tok, _, _, err := s.requireCollab(ctx, userID, projectID)
	if err != nil {
		return IssueDetail{}, err
	}
	return collab.GetIssueWithComments(ctx, tok, b.owner, b.repo, number, maxComments)
}

func (s *Service) CommentLinkedIssue(ctx context.Context, userID, projectID string, number int, body string, authorize AuthorizeTargetFunc) (IssueComment, error) {
	b, collab, tok, ghUID, instID, err := s.requireCollab(ctx, userID, projectID)
	if err != nil {
		return IssueComment{}, err
	}
	if authorize != nil {
		if aErr := authorize(AuthorizedTarget{GitHubUserID: ghUID, InstallationID: instID, RepoID: b.repoID, Branch: b.branch, IssueNumber: number}); aErr != nil {
			return IssueComment{}, aErr
		}
	}
	return collab.CreateIssueComment(ctx, tok, b.owner, b.repo, number, body)
}

func (s *Service) ListLinkedPullRequests(ctx context.Context, userID, projectID, state string, page, perPage int) ([]PullRequestSummary, error) {
	b, collab, tok, _, _, err := s.requireCollab(ctx, userID, projectID)
	if err != nil {
		return nil, err
	}
	return collab.ListPullRequests(ctx, tok, b.owner, b.repo, state, page, perPage)
}

func (s *Service) GetLinkedPullRequest(ctx context.Context, userID, projectID string, number int) (PullRequestDetail, error) {
	b, collab, tok, _, _, err := s.requireCollab(ctx, userID, projectID)
	if err != nil {
		return PullRequestDetail{}, err
	}
	return collab.GetPullRequest(ctx, tok, b.owner, b.repo, number)
}

func (s *Service) ReviewLinkedPullRequest(ctx context.Context, userID, projectID string, number int, event, body, expectedHeadSHA string, authorize AuthorizeTargetFunc) (PullRequestReviewResult, error) {
	b, collab, tok, ghUID, instID, err := s.requireCollab(ctx, userID, projectID)
	if err != nil {
		return PullRequestReviewResult{}, err
	}
	normEvent := strings.ToUpper(strings.TrimSpace(event))
	if normEvent != "COMMENT" && normEvent != "APPROVE" && normEvent != "REQUEST_CHANGES" {
		return PullRequestReviewResult{}, &ProviderError{Sentinel: ErrInvalidInput, StatusCode: http.StatusBadRequest, Code: "github_invalid_review_event", Message: "event must be COMMENT, APPROVE, or REQUEST_CHANGES."}
	}
	pr, prErr := collab.GetPullRequest(ctx, tok, b.owner, b.repo, number)
	if prErr != nil {
		return PullRequestReviewResult{}, prErr
	}
	if exp := strings.TrimSpace(expectedHeadSHA); exp != "" && pr.HeadSHA != exp {
		return PullRequestReviewResult{}, &ProviderError{Sentinel: ErrConflict, StatusCode: http.StatusConflict, Code: "github_pr_head_conflict", Message: "Pull request head SHA changed concurrently."}
	}
	if normEvent == "APPROVE" {
		me, meErr := s.provider.GetAuthenticatedUser(ctx, tok)
		if meErr != nil || strings.TrimSpace(me.Login) == "" || strings.TrimSpace(pr.Author) == "" {
			return PullRequestReviewResult{}, &ProviderError{Sentinel: ErrForbidden, StatusCode: http.StatusForbidden, Code: "github_self_approval_unverifiable", Message: "Cannot verify independent reviewer identity; APPROVE is blocked."}
		}
		if strings.EqualFold(me.Login, pr.Author) {
			return PullRequestReviewResult{}, &ProviderError{Sentinel: ErrForbidden, StatusCode: http.StatusForbidden, Code: "github_self_approval_forbidden", Message: "Self-approval of your own pull request is forbidden."}
		}
	}
	if authorize != nil {
		if aErr := authorize(AuthorizedTarget{GitHubUserID: ghUID, InstallationID: instID, RepoID: b.repoID, Branch: b.branch, RemoteHead: pr.HeadSHA}); aErr != nil {
			return PullRequestReviewResult{}, aErr
		}
	}
	return collab.CreatePullRequestReview(ctx, tok, b.owner, b.repo, number, normEvent, body)
}

func (s *Service) GetLinkedCheckStatus(ctx context.Context, userID, projectID, ref string, perPage int) (CommitCheckStatus, error) {
	b, collab, tok, _, _, err := s.requireCollab(ctx, userID, projectID)
	if err != nil {
		return CommitCheckStatus{}, err
	}
	targetRef := strings.TrimSpace(ref)
	if targetRef == "" {
		targetRef = b.branch
	}
	return collab.ListCommitCheckRuns(ctx, tok, b.owner, b.repo, targetRef, perPage)
}
