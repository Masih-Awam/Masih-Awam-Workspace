package github

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/google/uuid"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
)

var githubLoginRe = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,37}[A-Za-z0-9])?$`)

// CanonicalDevBranch returns the canonical per-user development branch `dev/<username>`
// validated from a trusted GitHub account login (never a display name or `dev:<username>`).
func CanonicalDevBranch(githubLogin string) (string, error) {
	login := strings.TrimSpace(githubLogin)
	if login == "" || login != githubLogin || strings.Contains(login, ":") || !githubLoginRe.MatchString(login) {
		return "", &ProviderError{
			Sentinel:   ErrInvalidInput,
			StatusCode: http.StatusBadRequest,
			Code:       "github_invalid_login",
			Message:    "Authenticated GitHub login is missing or invalid for canonical dev/<username> branch.",
		}
	}
	branch := "dev/" + login
	if !ValidBranchName(branch) {
		return "", &ProviderError{
			Sentinel:   ErrInvalidInput,
			StatusCode: http.StatusBadRequest,
			Code:       "github_invalid_branch",
			Message:    fmt.Sprintf("Invalid canonical dev branch %q.", branch),
		}
	}
	return branch, nil
}

// EnsureDevBranchRequest configures idempotent creation/reuse of the user's `dev/<username>` branch.
type EnsureDevBranchRequest struct {
	BaseBranch       string              `json:"baseBranch,omitempty"`
	ExpectedLocalRev int64               `json:"expectedLocalRevision,omitempty"`
	ActorID          string              `json:"-"`
	CredentialID     string              `json:"-"`
	Authorize        AuthorizeTargetFunc `json:"-"`
}

// EnsureDevBranchResult describes the resolved, authorized per-user development branch state.
type EnsureDevBranchResult struct {
	ProjectID           string `json:"projectId"`
	GitHubLogin         string `json:"githubLogin"`
	Branch              string `json:"branch"`
	BaseBranch          string `json:"baseBranch,omitempty"`
	Created             bool   `json:"created"`
	Reused              bool   `json:"reused"`
	Bound               bool   `json:"bound"`
	Synced              bool   `json:"synced"`
	EmptyRemote         bool   `json:"emptyRemote,omitempty"`
	RemoteHeadSHA       string `json:"remoteHeadSha,omitempty"`
	LocalRevision       int64  `json:"localRevision"`
	Behind              bool   `json:"behind,omitempty"`
	Diverged            bool   `json:"diverged,omitempty"`
	AuthoringMode       string `json:"authoringMode"`
	AssetSyncLimitation string `json:"assetSyncLimitation,omitempty"`
}

func (s *Service) applyValidatedSnapshotAndSaveBinding(
	ctx context.Context,
	p *domain.Project,
	binding *domain.GitHubProjectBinding,
	localFiles, remoteFiles map[string][]byte,
	localRev int64,
	localDigest string,
	targetBranch, headSHA, op, message, actor, userID, credID string,
	isLowCode bool,
	parsedProj *domain.Project,
) (int64, error) {
	origProj := *p
	prevBranch := binding.Branch
	prevHead := binding.LastSyncedCommitSHA
	targetDigest := ComputeTreeDigest(remoteFiles)
	if isLowCode {
		targetDigest = ComputeLowCodeCanonicalDigest(remoteFiles)
	}
	journal := syncOpJournal{
		Op: op, Phase: "applying_local",
		RepoID:         binding.RepoID,
		OriginalBranch: prevBranch, TargetBranch: targetBranch,
		OriginalHead: prevHead, TargetHead: headSHA,
		OriginalRev: localRev, OriginalDigest: localDigest, ExpectedTargetDigest: targetDigest,
	}
	if jErr := s.writeSyncJournal(p.ID, journal); jErr != nil {
		return 0, jErr
	}
	newRev, newDigest, applyErr := s.applyRemoteFilesToLocal(ctx, p, binding, localFiles, remoteFiles, localRev,
		message, actor, isLowCode, parsedProj)
	if applyErr != nil {
		journal.Error = applyErr.Error()
		_ = s.writeSyncJournal(p.ID, journal)
		return 0, applyErr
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
		rbErr := s.rollbackLocalAfterApplyFailure(ctx, &origProj, localRev, newRev, actor, isLowCode)
		if rbErr != nil {
			journal.Phase = "rollback_failed"
			journal.AppliedRev = newRev
			journal.Error = fmt.Sprintf("binding save failed (%v); local rollback failed (%v)", saveErr, rbErr)
			_ = s.writeSyncJournal(p.ID, journal)
			return 0, &ProviderError{
				Sentinel: ErrConflict, StatusCode: http.StatusInternalServerError, Code: "github_sync_recovery_required",
				Message: journal.Error,
			}
		}
		if cErr := s.clearSyncJournal(p.ID); cErr != nil {
			return 0, cErr
		}
		return 0, saveErr
	}
	if cErr := s.clearSyncJournal(p.ID); cErr != nil {
		return 0, cErr
	}
	_ = s.recordAudit(ctx, p.ID, userID, actor, credID, op, binding.RepoID, targetBranch, newRev, prevHead, headSHA, "ok", message)
	return newRev, nil
}

func (s *Service) fetchAndValidateTargetSnapshot(ctx context.Context, tok string, binding *domain.GitHubProjectBinding, projectID, ownerID, headSHA string, isLowCode bool) (map[string][]byte, *domain.Project, error) {
	snap, err := s.provider.FetchSnapshot(ctx, tok, binding.Owner, binding.RepoName, headSHA)
	if err != nil {
		return nil, nil, err
	}
	if vErr := validateCompleteSnapshot(snap); vErr != nil {
		return nil, nil, vErr
	}
	remoteFiles := make(map[string][]byte, len(snap.Files))
	for _, f := range snap.Files {
		remoteFiles[f.Path] = f.Content
	}
	var parsedProj *domain.Project
	if isLowCode {
		var pErr error
		parsedProj, _, pErr = ParseLowCodeBundle(remoteFiles, projectID, ownerID)
		if pErr != nil {
			return nil, nil, pErr
		}
	}
	return remoteFiles, parsedProj, nil
}

// EnsureUserDevBranch resolves the authenticated user's GitHub login from the trusted connection,
// creates `dev/<username>` from the authorized base branch if missing (or reuses it if present),
// and atomically binds/syncs the project without force-pushing or clobbering dirty local changes.
func (s *Service) EnsureUserDevBranch(ctx context.Context, userID, projectID string, req EnsureDevBranchRequest) (EnsureDevBranchResult, error) {
	ctx, cancel := s.trackUserContext(ctx, userID)
	defer cancel()
	unlock := s.lockProject(projectID)
	defer unlock()

	if err := s.ensureNoSyncRecoveryRequired(projectID); err != nil {
		return EnsureDevBranchResult{}, err
	}
	p, binding, tok, ghUID, instID, err := s.loadAuthorizedBoundProject(ctx, userID, projectID)
	if err != nil {
		return EnsureDevBranchResult{}, err
	}
	conn, err := s.repo.GetGitHubConnection(ctx, userID)
	if err != nil {
		return EnsureDevBranchResult{}, ErrNotConnected
	}
	targetBranch, err := CanonicalDevBranch(conn.GitHubLogin)
	if err != nil {
		return EnsureDevBranchResult{}, err
	}

	mode := domain.NormalizeAuthoringMode(p.AuthoringMode)
	isLowCode := mode == domain.AuthoringModeLowCode
	assetNote := ""
	if isLowCode {
		assetNote = "Low-Code model+asset bundle push and atomic asset/model resume on dev/<username> are supported."
	}

	localFiles, localRev, localDigest, _, err := s.loadLocalPortableTree(ctx, p, false)
	if err != nil {
		return EnsureDevBranchResult{}, err
	}
	if req.ExpectedLocalRev > 0 && localRev != req.ExpectedLocalRev {
		return EnsureDevBranchResult{}, &ProviderError{
			Sentinel: ErrConflict, StatusCode: http.StatusConflict,
			Code: "github_local_revision_conflict", Message: "Local project revision changed concurrently.",
		}
	}
	hasDirtyLocal := (binding.LastSyncedDigest == "" && len(localFiles) > 0) ||
		(binding.LastSyncedDigest != "" && localDigest != binding.LastSyncedDigest)

	baseBranch := strings.TrimSpace(req.BaseBranch)
	if baseBranch == "" {
		baseBranch = strings.TrimSpace(binding.DefaultBranch)
	}
	if baseBranch == "" {
		if repoInfo, rErr := s.provider.GetRepo(ctx, tok, binding.Owner, binding.RepoName); rErr == nil && strings.TrimSpace(repoInfo.DefaultBranch) != "" {
			baseBranch = strings.TrimSpace(repoInfo.DefaultBranch)
		}
	}
	if baseBranch == "" {
		baseBranch = "main"
	}

	headSHA, hErr := s.provider.GetBranchHead(ctx, tok, binding.Owner, binding.RepoName, targetBranch)
	if errors.Is(hErr, ErrEmptyRepo) {
		if err := s.ensureNoStagedOrPending(ctx, userID, projectID, binding, "binding empty dev branch"); err != nil {
			return EnsureDevBranchResult{}, err
		}
		if req.Authorize != nil {
			if aErr := req.Authorize(AuthorizedTarget{
				GitHubUserID: ghUID, InstallationID: instID, RepoID: binding.RepoID,
				Branch: targetBranch, BaseBranch: baseBranch, LocalRev: localRev, IsEmptyRemote: true,
			}); aErr != nil {
				return EnsureDevBranchResult{}, aErr
			}
		}
		now := s.now()
		binding.Branch = targetBranch
		binding.LastSyncedCommitSHA = ""
		binding.LastSyncedDigest = ""
		binding.LastSyncedLocalRev = localRev
		binding.UpdatedAt = now
		if err := s.repo.UpsertGitHubBinding(ctx, binding); err != nil {
			return EnsureDevBranchResult{}, err
		}
		_ = s.recordAudit(ctx, projectID, userID, actorOrUser(req.ActorID, userID), req.CredentialID, "ensure_dev_branch", binding.RepoID, targetBranch, localRev, "", "", "ok", "Bound empty repository to "+targetBranch)
		return EnsureDevBranchResult{
			ProjectID: projectID, GitHubLogin: conn.GitHubLogin, Branch: targetBranch, BaseBranch: baseBranch,
			Bound: true, Synced: !hasDirtyLocal, EmptyRemote: true, LocalRevision: localRev, AuthoringMode: mode, AssetSyncLimitation: assetNote,
		}, nil
	}

	if hErr == nil {
		if binding.Branch == targetBranch {
			behind := binding.LastSyncedCommitSHA != "" && headSHA != binding.LastSyncedCommitSHA
			if behind && hasDirtyLocal {
				return EnsureDevBranchResult{}, &ProviderError{
					Sentinel: ErrDiverged, StatusCode: http.StatusConflict,
					Code:    "github_diverged",
					Message: fmt.Sprintf("Branch %q has both local unsynced changes and remote commits (%s); reconcile divergence safely before continuing.", targetBranch, headSHA[:min(8, len(headSHA))]),
				}
			}
			return EnsureDevBranchResult{
				ProjectID: projectID, GitHubLogin: conn.GitHubLogin, Branch: targetBranch, BaseBranch: baseBranch,
				Reused: true, Bound: true, Synced: !behind && !hasDirtyLocal, RemoteHeadSHA: headSHA, LocalRevision: localRev,
				Behind: behind, AuthoringMode: mode, AssetSyncLimitation: assetNote,
			}, nil
		}
		if err := s.ensureNoStagedOrPending(ctx, userID, projectID, binding, "switching to dev branch"); err != nil {
			return EnsureDevBranchResult{}, err
		}
		if hasDirtyLocal {
			return EnsureDevBranchResult{}, &ProviderError{
				Sentinel: ErrConflict, StatusCode: http.StatusConflict,
				Code: "github_dirty_workspace", Message: fmt.Sprintf("Commit, push, or discard dirty local changes on %q before switching to existing branch %q.", binding.Branch, targetBranch),
			}
		}
		remoteFiles, parsedProj, sErr := s.fetchAndValidateTargetSnapshot(ctx, tok, binding, projectID, p.OwnerID, headSHA, isLowCode)
		if sErr != nil {
			return EnsureDevBranchResult{}, sErr
		}
		if req.Authorize != nil {
			if aErr := req.Authorize(AuthorizedTarget{
				GitHubUserID: ghUID, InstallationID: instID, RepoID: binding.RepoID,
				Branch: targetBranch, BaseBranch: baseBranch, LocalRev: localRev, RemoteHead: headSHA,
			}); aErr != nil {
				return EnsureDevBranchResult{}, aErr
			}
		}
		newRev, aErr := s.applyValidatedSnapshotAndSaveBinding(
			ctx, p, binding, localFiles, remoteFiles, localRev, localDigest,
			targetBranch, headSHA, "ensure_dev_branch",
			fmt.Sprintf("Switch and sync existing dev branch %s (%s)", targetBranch, headSHA[:min(8, len(headSHA))]),
			actorOrUser(req.ActorID, userID), userID, req.CredentialID, isLowCode, parsedProj,
		)
		if aErr != nil {
			return EnsureDevBranchResult{}, aErr
		}
		return EnsureDevBranchResult{
			ProjectID: projectID, GitHubLogin: conn.GitHubLogin, Branch: targetBranch, BaseBranch: baseBranch,
			Reused: true, Bound: true, Synced: true, RemoteHeadSHA: headSHA, LocalRevision: newRev,
			AuthoringMode: mode, AssetSyncLimitation: assetNote,
		}, nil
	}
	if !errors.Is(hErr, ErrNotFound) {
		return EnsureDevBranchResult{}, hErr
	}

	if _, devErr := s.provider.GetBranchHead(ctx, tok, binding.Owner, binding.RepoName, "dev"); devErr == nil {
		return EnsureDevBranchResult{}, &ProviderError{
			Sentinel: ErrConflict, StatusCode: http.StatusConflict,
			Code:    "github_dev_branch_namespace_conflict",
			Message: fmt.Sprintf("Cannot create %q because remote branch \"dev\" already occupies the refs/heads/dev Git ref namespace. Rename or migrate remote \"dev\" outside Workspace before using per-user dev/<username> branches.", targetBranch),
		}
	}

	if err := s.ensureNoStagedOrPending(ctx, userID, projectID, binding, "creating dev branch"); err != nil {
		return EnsureDevBranchResult{}, err
	}
	baseSHA, err := s.provider.GetBranchHead(ctx, tok, binding.Owner, binding.RepoName, baseBranch)
	if err != nil {
		return EnsureDevBranchResult{}, err
	}
	if binding.LastSyncedCommitSHA != "" && binding.Branch == baseBranch && baseSHA != binding.LastSyncedCommitSHA {
		return EnsureDevBranchResult{}, &ProviderError{
			Sentinel: ErrDiverged, StatusCode: http.StatusConflict,
			Code:    "github_diverged",
			Message: fmt.Sprintf("Remote base branch %q moved from %s to %s; reconcile divergence before creating %q.", baseBranch, binding.LastSyncedCommitSHA[:min(8, len(binding.LastSyncedCommitSHA))], baseSHA[:min(8, len(baseSHA))], targetBranch),
		}
	}

	needsBaseSync := baseBranch != binding.Branch || (binding.LastSyncedCommitSHA != "" && baseSHA != binding.LastSyncedCommitSHA)
	var baseFiles map[string][]byte
	var parsedBaseProj *domain.Project
	if needsBaseSync {
		if hasDirtyLocal {
			return EnsureDevBranchResult{}, &ProviderError{
				Sentinel: ErrConflict, StatusCode: http.StatusConflict,
				Code: "github_dirty_workspace", Message: fmt.Sprintf("Commit, push, or discard dirty local changes before creating %q from different base %q.", targetBranch, baseBranch),
			}
		}
		baseFiles, parsedBaseProj, err = s.fetchAndValidateTargetSnapshot(ctx, tok, binding, projectID, p.OwnerID, baseSHA, isLowCode)
		if err != nil {
			return EnsureDevBranchResult{}, err
		}
	}

	if req.Authorize != nil {
		if aErr := req.Authorize(AuthorizedTarget{
			GitHubUserID: ghUID, InstallationID: instID, RepoID: binding.RepoID,
			Branch: targetBranch, BaseBranch: baseBranch, LocalRev: localRev, RemoteHead: baseSHA,
		}); aErr != nil {
			return EnsureDevBranchResult{}, aErr
		}
	}

	br, err := s.provider.CreateBranch(ctx, tok, binding.Owner, binding.RepoName, targetBranch, baseSHA)
	if err != nil {
		return EnsureDevBranchResult{}, err
	}
	if needsBaseSync {
		newRev, aErr := s.applyValidatedSnapshotAndSaveBinding(
			ctx, p, binding, localFiles, baseFiles, localRev, localDigest,
			br.Name, br.CommitSHA, "ensure_dev_branch",
			fmt.Sprintf("Create and sync %s from %s (%s)", br.Name, baseBranch, br.CommitSHA[:min(8, len(br.CommitSHA))]),
			actorOrUser(req.ActorID, userID), userID, req.CredentialID, isLowCode, parsedBaseProj,
		)
		if aErr != nil {
			return EnsureDevBranchResult{}, aErr
		}
		return EnsureDevBranchResult{
			ProjectID: projectID, GitHubLogin: conn.GitHubLogin, Branch: br.Name, BaseBranch: baseBranch,
			Created: true, Bound: true, Synced: true, RemoteHeadSHA: br.CommitSHA, LocalRevision: newRev,
			AuthoringMode: mode, AssetSyncLimitation: assetNote,
		}, nil
	}

	binding.Branch = br.Name
	binding.LastSyncedCommitSHA = baseSHA
	binding.UpdatedAt = s.now()
	var saveErr error
	if s.testBeforeBindingSave != nil {
		saveErr = s.testBeforeBindingSave()
	}
	if saveErr == nil {
		saveErr = s.repo.UpsertGitHubBinding(ctx, binding)
	}
	if saveErr != nil {
		return EnsureDevBranchResult{}, fmt.Errorf("remote branch %q created at %s, but binding save failed: %w", br.Name, br.CommitSHA, saveErr)
	}
	_ = s.recordAudit(ctx, projectID, userID, actorOrUser(req.ActorID, userID), req.CredentialID, "ensure_dev_branch", binding.RepoID, br.Name, localRev, baseSHA, br.CommitSHA, "ok", "Created per-user dev branch "+br.Name+" from "+baseBranch)

	return EnsureDevBranchResult{
		ProjectID: projectID, GitHubLogin: conn.GitHubLogin, Branch: br.Name, BaseBranch: baseBranch,
		Created: true, Bound: true, Synced: !hasDirtyLocal, RemoteHeadSHA: br.CommitSHA, LocalRevision: localRev,
		AuthoringMode: mode, AssetSyncLimitation: assetNote,
	}, nil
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
