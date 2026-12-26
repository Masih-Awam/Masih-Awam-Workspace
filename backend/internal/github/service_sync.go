package github

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
)

// DiffEntry describes a single file difference between local Workspace state and remote GitHub state.
type DiffEntry struct {
	Path    string `json:"path"`
	Status  string `json:"status"` // "added" | "modified" | "deleted"
	Binary  bool   `json:"binary,omitempty"`
	Warning string `json:"warning,omitempty"`
}

// ProjectStatusDTO describes the complete source-control status for a Workspace project.
type ProjectStatusDTO struct {
	ProjectID         string                        `json:"projectId"`
	AuthoringMode     string                        `json:"authoringMode"`
	Connection        ConnectionStatusDTO           `json:"connection"`
	Linked            bool                          `json:"linked"`
	Binding           *domain.GitHubProjectBinding  `json:"binding,omitempty"`
	SyncState         string                        `json:"syncState"` // "unlinked" | "disconnected" | "denied" | "empty_remote" | "in_sync" | "outgoing" | "incoming" | "diverged" | "stale"
	LocalRevision     int64                         `json:"localRevision"`
	LocalDigest       string                        `json:"localDigest"`
	RemoteHeadSHA     string                        `json:"remoteHeadSha,omitempty"`
	HasLocalChanges   bool                          `json:"hasLocalChanges"`
	HasRemoteChanges  bool                          `json:"hasRemoteChanges"`
	Diffs               []DiffEntry                   `json:"diffs,omitempty"`
	StagedDiffs         []DiffEntry                   `json:"stagedDiffs,omitempty"`
	UnstagedDiffs       []DiffEntry                   `json:"unstagedDiffs,omitempty"`
	PendingCommits      []LocalCommitSummary          `json:"pendingCommits,omitempty"`
	StagedContentDigest string                        `json:"stagedContentDigest,omitempty"`
	OutgoingWarnings    []SnapshotWarning             `json:"outgoingWarnings,omitempty"`
	UnchangedWarnings   []SnapshotWarning             `json:"unchangedWarnings,omitempty"`
	Warnings            []SnapshotWarning             `json:"warnings,omitempty"`
	Audits              []domain.GitHubOperationAudit `json:"audits,omitempty"`
	PublishPolicyNote string                        `json:"publishPolicyNote"`
	StatusMessage     string                        `json:"statusMessage,omitempty"`
}

// CommitPushRequest commits and pushes the current Workspace revision to the linked GitHub branch.
type CommitPushRequest struct {
	Message             string              `json:"message"`
	ExpectedLocalRev    int64               `json:"expectedLocalRevision"`
	ExpectedRemoteHead  string              `json:"expectedRemoteHead"`
	ExpectEmptyRemote   bool                `json:"expectEmptyRemote,omitempty"`
	ExpectedRepoID      int64               `json:"expectedRepoId,omitempty"`
	ExpectedBranch      string              `json:"expectedBranch,omitempty"`
	ConfirmDeletions    bool                `json:"confirmDeletions,omitempty"`
	ConfirmSensitive    bool                `json:"confirmSensitive,omitempty"`
	AllowNonEmptyRemote bool                `json:"allowNonEmptyRemote,omitempty"`
	IncludeGenerated    bool                `json:"includeGenerated,omitempty"`
	Paths               []string            `json:"paths,omitempty"`
	ActorID             string              `json:"-"`
	CredentialID        string              `json:"-"`
	Authorize           AuthorizeTargetFunc `json:"-"`
}

// CommitPushResult reports the remote commit SHA and updated binding.
type CommitPushResult struct {
	CommitSHA    string                      `json:"commitSha"`
	HTMLURL      string                      `json:"htmlUrl,omitempty"`
	LocalRev     int64                       `json:"localRevision"`
	Binding      domain.GitHubProjectBinding `json:"binding"`
	PushedCount  int                         `json:"pushedCount"`
	DeletedCount int                         `json:"deletedCount"`
	Reconciled   bool                        `json:"reconciled,omitempty"`
}

// PullRequestParams configures pulling a pinned remote commit into Workspace.
type PullRequestParams struct {
	ExpectedLocalRev   int64               `json:"expectedLocalRevision"`
	ExpectedRemoteHead string              `json:"expectedRemoteHead"`
	ExpectedRepoID     int64               `json:"expectedRepoId,omitempty"`
	ExpectedBranch     string              `json:"expectedBranch,omitempty"`
	DirtyLocal         bool                `json:"dirtyLocal,omitempty"`
	Resolution         string              `json:"resolution,omitempty"` // "" | "overwrite_local"
	ActorID            string              `json:"-"`
	CredentialID       string              `json:"-"`
	Authorize          AuthorizeTargetFunc `json:"-"`
}

// PullResult reports the updated local revision and remote commit SHA.
type PullResult struct {
	CommitSHA string                      `json:"commitSha"`
	LocalRev  int64                       `json:"localRevision"`
	Binding   domain.GitHubProjectBinding `json:"binding"`
	Warnings  []SnapshotWarning           `json:"warnings,omitempty"`
}

// ProjectStatus computes the live synchronization status and file diff for projectID.
func (s *Service) ProjectStatus(ctx context.Context, userID, projectID string) (ProjectStatusDTO, error) {
	ctx, cancel := s.trackUserContext(ctx, userID)
	defer cancel()

	p, err := s.projects.ProjectByID(ctx, projectID)
	if err != nil {
		return ProjectStatusDTO{}, err
	}
	if p.OwnerID != "" && p.OwnerID != userID {
		return ProjectStatusDTO{}, ErrForbidden
	}

	connStatus, err := s.ConnectionStatus(ctx, userID)
	if err != nil {
		return ProjectStatusDTO{}, err
	}
	mode := domain.NormalizeAuthoringMode(p.AuthoringMode)
	out := ProjectStatusDTO{
		ProjectID:         projectID,
		AuthoringMode:     mode,
		Connection:        connStatus,
		PublishPolicyNote: "GitHub push/PR is development source control and does not replace Publish Verified.",
	}

	binding, bErr := s.repo.GetGitHubBinding(ctx, projectID)
	if errors.Is(bErr, domain.ErrNotFound) {
		out.SyncState = "unlinked"
		return out, nil
	}
	if bErr != nil {
		return ProjectStatusDTO{}, bErr
	}
	out.Linked = true
	out.Binding = binding

	if !connStatus.Connected {
		out.SyncState = "disconnected"
		out.StatusMessage = "Connect your GitHub account in Workspace Settings to sync."
		return out, nil
	}
	if connStatus.User != nil && binding.GitHubUserID != 0 && connStatus.User.ID != binding.GitHubUserID {
		out.SyncState = "denied"
		out.StatusMessage = "Connected GitHub account does not match the account that bound this project."
		return out, nil
	}

	tok, _, err := s.getValidToken(ctx, userID)
	if err != nil {
		out.SyncState = "disconnected"
		out.StatusMessage = err.Error()
		return out, nil
	}

	// Verify stable repository ID and installation authorization fail-closed before loading local trees/audits.
	repoMeta, rErr := s.provider.GetRepo(ctx, tok, binding.Owner, binding.RepoName)
	if rErr != nil {
		out.SyncState = "denied"
		out.StatusMessage = rErr.Error()
		return out, nil
	}
	if binding.RepoID != 0 && repoMeta.ID != binding.RepoID {
		out.SyncState = "denied"
		out.StatusMessage = ErrRepoIdentityChanged.Error()
		return out, nil
	}
	if _, instErr := resolveInstallationID(ctx, s.provider, tok, repoMeta.ID, binding.InstallationID); instErr != nil {
		out.SyncState = "denied"
		out.StatusMessage = instErr.Error()
		return out, nil
	}

	remoteHead, hErr := s.provider.GetBranchHead(ctx, tok, binding.Owner, binding.RepoName, binding.Branch)
	if hErr != nil && !errors.Is(hErr, ErrEmptyRepo) {
		if errors.Is(hErr, ErrNotFound) {
			out.SyncState = "denied"
			out.StatusMessage = fmt.Sprintf("Branch %q was not found on remote.", binding.Branch)
			return out, nil
		}
		if errors.Is(hErr, ErrForbidden) || errors.Is(hErr, ErrUnauthorized) {
			out.SyncState = "denied"
			out.StatusMessage = hErr.Error()
			return out, nil
		}
		return ProjectStatusDTO{}, hErr
	}

	localFiles, localRev, localDigest, warnings, err := s.loadLocalPortableTree(ctx, p, false)
	if err != nil {
		return ProjectStatusDTO{}, err
	}
	audits, _ := s.repo.ListGitHubAudits(ctx, projectID, 20)
	out.LocalRevision = localRev
	out.LocalDigest = localDigest
	out.Warnings = sortWarnings(warnings)
	out.Audits = audits

	if errors.Is(hErr, ErrEmptyRepo) {
		out.SyncState = "empty_remote"
		diffs := computeDiffs(localFiles, map[string][]byte{}, binding.ManagedPaths)
		out.Diffs = diffs
		stagedCnt, pendingCnt := s.populateStatusStagingAndWarnings(ctx, userID, projectID, binding, localFiles, map[string][]byte{}, diffs, &out)
		out.HasLocalChanges = len(localFiles) > 0 || stagedCnt > 0 || pendingCnt > 0
		out.StatusMessage = "Remote repository is empty; Commit & Push will initialize it."
		return out, nil
	}
	out.RemoteHeadSHA = remoteHead

	remoteFiles := make(map[string][]byte)
	var diffs []DiffEntry
	if tp, ok := s.provider.(TreeMetadataProvider); ok {
		treeSnap, tErr := tp.FetchTreeEntries(ctx, tok, binding.Owner, binding.RepoName, remoteHead)
		if tErr != nil {
			out.StatusMessage = tErr.Error()
			return out, nil
		}
		out.Warnings = sortWarnings(append(out.Warnings, append(treeSnap.Warnings, treeSnap.Unsupported...)...))
		diffs = computeDiffsFromTreeSHAs(localFiles, treeSnap.Entries, binding.ManagedPaths)
		// Hydrate remoteFiles lazily when staged or pending commits exist so staged/unstaged diffs stay exact.
		if stagedEntries, sErr := s.repo.ListGitHubStagedEntries(ctx, projectID, userID, binding.RepoID, binding.Branch); sErr == nil && len(stagedEntries) > 0 {
			if remoteSnap, rsErr := s.provider.FetchSnapshot(ctx, tok, binding.Owner, binding.RepoName, remoteHead); rsErr == nil {
				for _, f := range remoteSnap.Files {
					remoteFiles[f.Path] = f.Content
				}
			}
		} else if pendingList, pErr := s.repo.ListGitHubLocalCommits(ctx, projectID, userID, binding.RepoID, binding.Branch, "pending"); pErr == nil && len(pendingList) > 0 {
			if remoteSnap, rsErr := s.provider.FetchSnapshot(ctx, tok, binding.Owner, binding.RepoName, remoteHead); rsErr == nil {
				for _, f := range remoteSnap.Files {
					remoteFiles[f.Path] = f.Content
				}
			}
		}
	} else {
		remoteSnap, sErr := s.provider.FetchSnapshot(ctx, tok, binding.Owner, binding.RepoName, remoteHead)
		if sErr != nil {
			out.StatusMessage = sErr.Error()
			return out, nil
		}
		for _, f := range remoteSnap.Files {
			remoteFiles[f.Path] = f.Content
		}
		out.Warnings = sortWarnings(append(out.Warnings, append(remoteSnap.Warnings, remoteSnap.Unsupported...)...))
		diffs = computeDiffs(localFiles, remoteFiles, binding.ManagedPaths)
	}

	stagedCnt, pendingCnt := s.populateStatusStagingAndWarnings(ctx, userID, projectID, binding, localFiles, remoteFiles, diffs, &out)

	hasLocal := binding.LastSyncedLocalRev == 0 || localDigest != binding.LastSyncedDigest || pendingCnt > 0 || stagedCnt > 0
	hasRemote := binding.LastSyncedCommitSHA == "" || remoteHead != binding.LastSyncedCommitSHA
	out.HasLocalChanges = hasLocal
	out.HasRemoteChanges = hasRemote

	switch {
	case !hasLocal && !hasRemote:
		out.SyncState = "in_sync"
	case hasLocal && hasRemote:
		out.SyncState = "diverged"
	case hasLocal:
		out.SyncState = "outgoing"
	default:
		out.SyncState = "incoming"
	}
	out.Diffs = diffs
	return out, nil
}

// CommitAndPush commits the current committed Workspace revision to the bound GitHub branch using expectedHeadOid.
func (s *Service) CommitAndPush(ctx context.Context, userID, projectID string, req CommitPushRequest) (CommitPushResult, error) {
	ctx, cancel := s.trackUserContext(ctx, userID)
	defer cancel()
	unlock := s.lockProject(projectID)
	defer unlock()

	if strings.TrimSpace(req.Message) == "" {
		return CommitPushResult{}, &ProviderError{Sentinel: ErrInvalidInput, StatusCode: http.StatusBadRequest, Code: "github_missing_commit_message", Message: "A commit message is required."}
	}
	if req.ExpectedLocalRev <= 0 {
		return CommitPushResult{}, &ProviderError{Sentinel: ErrInvalidInput, StatusCode: http.StatusBadRequest, Code: "github_missing_expected_revision", Message: "expectedLocalRevision is required for safe commit & push."}
	}
	if strings.TrimSpace(req.ExpectedRemoteHead) == "" && !req.ExpectEmptyRemote {
		return CommitPushResult{}, &ProviderError{Sentinel: ErrInvalidInput, StatusCode: http.StatusBadRequest, Code: "github_missing_expected_head", Message: "expectedRemoteHead (or expectEmptyRemote) is required for safe commit & push."}
	}

	p, binding, tok, ghUID, instID, err := s.loadAuthorizedBoundProject(ctx, userID, projectID)
	if err != nil {
		return CommitPushResult{}, err
	}
	if req.Authorize == nil && req.ExpectedRepoID <= 0 {
		return CommitPushResult{}, &ProviderError{Sentinel: ErrInvalidInput, StatusCode: http.StatusBadRequest, Code: "github_missing_expected_repo", Message: "expectedRepoId is required for safe commit & push."}
	}
	if req.ExpectedRepoID > 0 && req.ExpectedRepoID != binding.RepoID {
		return CommitPushResult{}, ErrRepoIdentityChanged
	}
	if strings.TrimSpace(req.ExpectedBranch) != "" && req.ExpectedBranch != binding.Branch {
		return CommitPushResult{}, &ProviderError{Sentinel: ErrConflict, StatusCode: http.StatusConflict, Code: "github_branch_changed", Message: "Bound branch changed concurrently. Refresh before pushing."}
	}

	localFiles, localRev, localDigest, localWarnings, err := s.loadLocalPortableTree(ctx, p, req.IncludeGenerated || binding.IncludeGenerated)
	if err != nil {
		return CommitPushResult{}, err
	}
	if req.ExpectedLocalRev != localRev {
		return CommitPushResult{}, &ProviderError{
			Sentinel:   ErrConflict,
			StatusCode: http.StatusConflict,
			Code:       "github_stale_local_revision",
			Message:    fmt.Sprintf("Local project revision changed (expected %d, current %d). Refresh before pushing.", req.ExpectedLocalRev, localRev),
		}
	}

	headSHA, hErr := s.provider.GetBranchHead(ctx, tok, binding.Owner, binding.RepoName, binding.Branch)
	isEmpty := errors.Is(hErr, ErrEmptyRepo)
	if hErr != nil && !isEmpty {
		return CommitPushResult{}, hErr
	}
	if isEmpty {
		headSHA = ""
	}
	if req.ExpectEmptyRemote && !isEmpty {
		return CommitPushResult{}, &ProviderError{Sentinel: ErrConflict, StatusCode: http.StatusConflict, Code: "github_remote_not_empty", Message: "Remote repository is not empty. Refresh before pushing."}
	}
	if !req.ExpectEmptyRemote && req.ExpectedRemoteHead != headSHA {
		return CommitPushResult{}, &ProviderError{
			Sentinel:   ErrConflict,
			StatusCode: http.StatusConflict,
			Code:       "github_remote_head_conflict",
			Message:    "Remote branch head changed concurrently. Pull or refresh before pushing.",
		}
	}

	if req.Authorize != nil {
		if authErr := req.Authorize(AuthorizedTarget{
			GitHubUserID:   ghUID,
			InstallationID: instID,
			RepoID:         binding.RepoID,
			Branch:         binding.Branch,
			LocalRev:       localRev,
			RemoteHead:     headSHA,
			IsEmptyRemote:  isEmpty,
		}); authErr != nil {
			return CommitPushResult{}, authErr
		}
	}

	remoteFiles := make(map[string][]byte)
	if headSHA != "" {
		snap, sErr := s.provider.FetchSnapshot(ctx, tok, binding.Owner, binding.RepoName, headSHA)
		if sErr != nil {
			return CommitPushResult{}, sErr
		}
		for _, f := range snap.Files {
			remoteFiles[f.Path] = f.Content
		}
	}

	// Retry reconciliation: if remote already has our exact managed tree (full commit only), reconcile binding without duplicate commit.
	if req.Paths == nil && headSHA != "" && binding.LastSyncedCommitSHA != headSHA && treesEqualForManaged(localFiles, remoteFiles, binding.ManagedPaths) {
		now := s.now()
		binding.LastSyncedCommitSHA = headSHA
		binding.LastSyncedLocalRev = localRev
		binding.LastSyncedDigest = localDigest
		binding.LastSyncedAt = &now
		binding.ManagedPaths = filterExportablePaths(sortedMapKeys(localFiles))
		binding.Status = "in_sync"
		binding.LastError = ""
		binding.UpdatedAt = now
		if err := s.repo.UpsertGitHubBinding(ctx, binding); err != nil {
			return CommitPushResult{}, err
		}
		return CommitPushResult{CommitSHA: headSHA, LocalRev: localRev, Binding: *binding, Reconciled: true}, nil
	}

	if binding.LastSyncedCommitSHA == "" && headSHA != "" && !req.AllowNonEmptyRemote {
		return CommitPushResult{}, &ProviderError{
			Sentinel:   ErrConflict,
			StatusCode: http.StatusConflict,
			Code:       "github_nonempty_remote_confirm",
			Message:    "Remote branch already contains commits. Confirm exporting over non-empty remote or pull first.",
		}
	}
	if binding.LastSyncedCommitSHA != "" && headSHA != binding.LastSyncedCommitSHA {
		return CommitPushResult{}, &ProviderError{
			Sentinel:   ErrDiverged,
			StatusCode: http.StatusConflict,
			Code:       "github_diverged",
			Message:    "Remote branch has new commits since your last sync. Pull before pushing.",
		}
	}

	selectedPaths, isSubset, selErr := resolveSelectedPaths(req.Paths, localFiles, remoteFiles, binding.ManagedPaths)
	if selErr != nil {
		return CommitPushResult{}, selErr
	}
	mode := domain.NormalizeAuthoringMode(p.AuthoringMode)
	if bundleErr := ensureLowCodeBundleComplete(mode, isSubset, selectedPaths, localFiles, remoteFiles, binding.ManagedPaths); bundleErr != nil {
		return CommitPushResult{}, bundleErr
	}

	additions := make([]CommitFileChange, 0)
	additionPaths := make(map[string]struct{})
	for pathKey, content := range localFiles {
		if isSubset {
			if _, ok := selectedPaths[pathKey]; !ok {
				continue
			}
		}
		prev, exists := remoteFiles[pathKey]
		if !exists || !bytes.Equal(prev, content) {
			additions = append(additions, CommitFileChange{Path: pathKey, Content: content})
			additionPaths[pathKey] = struct{}{}
		}
	}
	// Only delete export-allowed paths previously managed by Workspace; never delete unrelated or workflow files.
	deletions := make([]string, 0)
	for _, managedPath := range binding.ManagedPaths {
		if isSubset {
			if _, ok := selectedPaths[managedPath]; !ok {
				continue
			}
		}
		if _, reason := ValidateExportPath(managedPath); reason != "" {
			continue
		}
		if _, existsLocally := localFiles[managedPath]; !existsLocally {
			if _, existsRemotely := remoteFiles[managedPath]; existsRemotely {
				deletions = append(deletions, managedPath)
			}
		}
	}
	if len(deletions) > 0 && !req.ConfirmDeletions {
		return CommitPushResult{}, &ProviderError{
			Sentinel:   ErrPolicyBlocked,
			StatusCode: http.StatusPreconditionRequired,
			Code:       "github_confirm_deletions",
			Message:    fmt.Sprintf("Confirm deletion of %d tracked file(s) before committing and pushing.", len(deletions)),
		}
	}
	relevantWarnings := localWarnings
	if isSubset {
		relevantWarnings = make([]SnapshotWarning, 0, len(localWarnings))
		for _, w := range localWarnings {
			if _, ok := additionPaths[w.Path]; ok {
				relevantWarnings = append(relevantWarnings, w)
			}
		}
	}
	if len(relevantWarnings) > 0 && !req.ConfirmSensitive {
		return CommitPushResult{}, &ProviderError{
			Sentinel:   ErrPolicyBlocked,
			StatusCode: http.StatusPreconditionRequired,
			Code:       "github_confirm_sensitive",
			Message:    fmt.Sprintf("Review and confirm %d sensitive content warning(s) before committing and pushing.", len(relevantWarnings)),
		}
	}
	if len(additions) == 0 && len(deletions) == 0 {
		return CommitPushResult{}, &ProviderError{Sentinel: ErrInvalidInput, StatusCode: http.StatusConflict, Code: "github_nothing_to_commit", Message: "Local and remote trees are already identical."}
	}

	commitRes, err := s.provider.CommitOnBranch(ctx, tok, binding.Owner, binding.RepoName, binding.Branch, headSHA, req.Message, additions, deletions)
	if err != nil {
		var pbe *PartialBootstrapError
		if errors.As(err, &pbe) {
			now := s.now()
			binding.LastSyncedCommitSHA = pbe.CommitSHA
			binding.ManagedPaths = filterExportablePaths([]string{pbe.BootstrappedPath})
			binding.Status = "partial_bootstrap"
			binding.LastError = pbe.Error()
			binding.UpdatedAt = now
			_ = s.repo.UpsertGitHubBinding(ctx, binding)
		}
		_ = s.recordAudit(ctx, projectID, userID, actorOrUser(req.ActorID, userID), req.CredentialID, "commit_push", binding.RepoID, binding.Branch, localRev, headSHA, "", "failed", err.Error())
		return CommitPushResult{}, err
	}

	committedManaged := buildCommittedManagedTree(localFiles, remoteFiles, binding.ManagedPaths, additions, deletions)
	committedDigest := ComputeTreeDigest(committedManaged)
	if mode == domain.AuthoringModeLowCode {
		committedDigest = ComputeLowCodeCanonicalDigest(committedManaged)
	}

	now := s.now()
	binding.LastSyncedCommitSHA = commitRes.CommitSHA
	binding.LastSyncedLocalRev = localRev
	binding.LastSyncedDigest = committedDigest
	binding.LastSyncedAt = &now
	binding.ManagedPaths = filterExportablePaths(sortedMapKeys(committedManaged))
	if committedDigest == localDigest {
		binding.Status = "in_sync"
	} else {
		binding.Status = "outgoing"
	}
	binding.LastError = ""
	binding.UpdatedAt = now
	if err := s.repo.UpsertGitHubBinding(ctx, binding); err != nil {
		return CommitPushResult{}, err
	}
	_ = s.recordAudit(ctx, projectID, userID, actorOrUser(req.ActorID, userID), req.CredentialID, "commit_push", binding.RepoID, binding.Branch, localRev, headSHA, commitRes.CommitSHA, "ok", req.Message)

	return CommitPushResult{
		CommitSHA:    commitRes.CommitSHA,
		HTMLURL:      commitRes.HTMLURL,
		LocalRev:     localRev,
		Binding:      *binding,
		PushedCount:  len(additions),
		DeletedCount: len(deletions),
	}, nil
}

// Pull fetches a pinned remote commit snapshot and applies it atomically to Workspace.
func (s *Service) Pull(ctx context.Context, userID, projectID string, req PullRequestParams) (PullResult, error) {
	ctx, cancel := s.trackUserContext(ctx, userID)
	defer cancel()
	unlock := s.lockProject(projectID)
	defer unlock()

	if req.DirtyLocal {
		return PullResult{}, &ProviderError{Sentinel: ErrDirtyLocal, StatusCode: http.StatusConflict, Code: "github_dirty_local", Message: "Save or discard unsaved editor buffers before pulling from GitHub."}
	}
	if req.ExpectedLocalRev <= 0 || strings.TrimSpace(req.ExpectedRemoteHead) == "" {
		return PullResult{}, &ProviderError{Sentinel: ErrInvalidInput, StatusCode: http.StatusBadRequest, Code: "github_missing_expected_state", Message: "expectedLocalRevision and expectedRemoteHead are required for safe pull."}
	}

	p, binding, tok, ghUID, instID, err := s.loadAuthorizedBoundProject(ctx, userID, projectID)
	if err != nil {
		return PullResult{}, err
	}
	if req.Authorize == nil && req.ExpectedRepoID <= 0 {
		return PullResult{}, &ProviderError{Sentinel: ErrInvalidInput, StatusCode: http.StatusBadRequest, Code: "github_missing_expected_repo", Message: "expectedRepoId is required for safe pull."}
	}
	if req.ExpectedRepoID > 0 && req.ExpectedRepoID != binding.RepoID {
		return PullResult{}, ErrRepoIdentityChanged
	}
	if strings.TrimSpace(req.ExpectedBranch) != "" && req.ExpectedBranch != binding.Branch {
		return PullResult{}, &ProviderError{Sentinel: ErrConflict, StatusCode: http.StatusConflict, Code: "github_branch_changed", Message: "Bound branch changed concurrently. Refresh before pulling."}
	}
	localFiles, localRev, localDigest, _, err := s.loadLocalPortableTree(ctx, p, false)
	if err != nil {
		return PullResult{}, err
	}
	if req.ExpectedLocalRev != localRev {
		return PullResult{}, &ProviderError{Sentinel: ErrConflict, StatusCode: http.StatusConflict, Code: "github_stale_local_revision", Message: "Local project revision changed concurrently."}
	}

	if staged, sErr := s.repo.ListGitHubStagedEntries(ctx, projectID, userID, binding.RepoID, binding.Branch); sErr == nil && len(staged) > 0 {
		return PullResult{}, &ProviderError{
			Sentinel:   ErrDirtyLocal,
			StatusCode: http.StatusConflict,
			Code:       "github_staged_changes_exist",
			Message:    "Unstage or commit staged changes before pulling.",
		}
	}
	if pending, pErr := s.repo.ListGitHubLocalCommits(ctx, projectID, userID, binding.RepoID, binding.Branch, "pending"); pErr == nil && len(pending) > 0 {
		return PullResult{}, &ProviderError{
			Sentinel:   ErrDirtyLocal,
			StatusCode: http.StatusConflict,
			Code:       "github_pending_commits_exist",
			Message:    "Push or resolve pending local commits before pulling.",
		}
	}

	headSHA, err := s.provider.GetBranchHead(ctx, tok, binding.Owner, binding.RepoName, binding.Branch)
	if err != nil {
		return PullResult{}, err
	}
	if req.ExpectedRemoteHead != headSHA {
		return PullResult{}, &ProviderError{Sentinel: ErrConflict, StatusCode: http.StatusConflict, Code: "github_remote_head_conflict", Message: "Remote branch head changed concurrently."}
	}

	// Newly linked non-empty local content (LastSyncedDigest == "") is unsynced and must not be silently overwritten.
	hasLocalUnsynced := (binding.LastSyncedDigest == "" && len(localFiles) > 0) ||
		(binding.LastSyncedDigest != "" && localDigest != binding.LastSyncedDigest)
	if hasLocalUnsynced && req.Resolution != "overwrite_local" {
		return PullResult{}, &ProviderError{
			Sentinel:   ErrDiverged,
			StatusCode: http.StatusConflict,
			Code:       "github_diverged",
			Message:    "Local changes conflict with remote updates. Create a new branch or explicitly confirm overwriting local changes.",
		}
	}

	if req.Authorize != nil {
		if authErr := req.Authorize(AuthorizedTarget{
			GitHubUserID:   ghUID,
			InstallationID: instID,
			RepoID:         binding.RepoID,
			Branch:         binding.Branch,
			LocalRev:       localRev,
			RemoteHead:     headSHA,
		}); authErr != nil {
			return PullResult{}, authErr
		}
	}

	snap, err := s.provider.FetchSnapshot(ctx, tok, binding.Owner, binding.RepoName, headSHA)
	if err != nil {
		return PullResult{}, err
	}
	if vErr := validateCompleteSnapshot(snap); vErr != nil {
		return PullResult{}, vErr
	}
	remoteFiles := make(map[string][]byte, len(snap.Files))
	for _, f := range snap.Files {
		remoteFiles[f.Path] = f.Content
	}

	var newRev int64
	var newDigest string
	if domain.NormalizeAuthoringMode(p.AuthoringMode) == domain.AuthoringModeLowCode {
		parsedProj, assets, pErr := ParseLowCodeBundle(remoteFiles, projectID, p.OwnerID)
		if pErr != nil {
			return PullResult{}, pErr
		}
		if len(assets) > 0 {
			return PullResult{}, &ProviderError{
				Sentinel:   ErrUnsupportedEntry,
				StatusCode: http.StatusUnprocessableEntity,
				Code:       "github_non_atomic_assets_pull",
				Message:    "Pulling asset-bearing Low-Code bundles into an existing project is blocked until atomic asset revisions are supported. Import as a new project instead.",
			}
		}
		if as, ok := s.projects.(atomicProjectStore); ok {
			exp := localRev
			_, rev, sErr := as.SaveProjectWithRevision(ctx, *parsedProj, &exp)
			if sErr != nil {
				return PullResult{}, sErr
			}
			newRev = rev
		} else {
			if sErr := s.projects.SaveProject(ctx, parsedProj); sErr != nil {
				return PullResult{}, sErr
			}
			newRev = localRev + 1
		}
		newDigest = ComputeLowCodeCanonicalDigest(remoteFiles)
	} else {
		ops := make([]sourcefiles.ChangeOp, 0, len(remoteFiles)+len(localFiles))
		for pathKey, content := range remoteFiles {
			ops = append(ops, sourcefiles.ChangeOp{Op: "upsert", Path: pathKey, Content: string(content)})
		}
		for pathKey := range localFiles {
			if _, ok := remoteFiles[pathKey]; !ok && isManagedPath(binding.ManagedPaths, pathKey) {
				ops = append(ops, sourcefiles.ChangeOp{Op: "delete", Path: pathKey})
			}
		}
		if len(ops) > 0 {
			meta, csErr := s.sourceFiles.ApplyChangeset(ctx, projectID, sourcefiles.ChangesetRequest{
				ExpectedRevision: localRev,
				Message:          fmt.Sprintf("Pull from GitHub %s (%s)", binding.FullName, headSHA[:min(8, len(headSHA))]),
				Author:           actorOrUser(req.ActorID, userID),
				Source:           "github",
				Ops:              ops,
			})
			if csErr != nil {
				return PullResult{}, csErr
			}
			newRev = meta.Revision
		} else {
			newRev = localRev
		}
		newDigest = ComputeTreeDigest(remoteFiles)
	}

	prevHead := binding.LastSyncedCommitSHA
	now := s.now()
	binding.LastSyncedCommitSHA = headSHA
	binding.LastSyncedLocalRev = newRev
	binding.LastSyncedDigest = newDigest
	binding.LastSyncedAt = &now
	binding.ManagedPaths = filterExportablePaths(sortedMapKeys(remoteFiles))
	binding.Status = "in_sync"
	binding.LastError = ""
	binding.UpdatedAt = now
	if err := s.repo.UpsertGitHubBinding(ctx, binding); err != nil {
		return PullResult{}, err
	}
	_ = s.recordAudit(ctx, projectID, userID, actorOrUser(req.ActorID, userID), req.CredentialID, "pull", binding.RepoID, binding.Branch, newRev, prevHead, headSHA, "ok", "Pulled "+headSHA)

	return PullResult{
		CommitSHA: headSHA,
		LocalRev:  newRev,
		Binding:   *binding,
		Warnings:  sortWarnings(snap.Warnings),
	}, nil
}

func (s *Service) loadAuthorizedBoundProject(ctx context.Context, userID, projectID string) (*domain.Project, *domain.GitHubProjectBinding, string, int64, int64, error) {
	p, err := s.projects.ProjectByID(ctx, projectID)
	if err != nil {
		return nil, nil, "", 0, 0, err
	}
	if p.OwnerID != "" && p.OwnerID != userID {
		return nil, nil, "", 0, 0, ErrForbidden
	}
	binding, err := s.repo.GetGitHubBinding(ctx, projectID)
	if errors.Is(err, domain.ErrNotFound) {
		return nil, nil, "", 0, 0, ErrNotFound
	}
	if err != nil {
		return nil, nil, "", 0, 0, err
	}
	tok, conn, err := s.getValidToken(ctx, userID)
	if err != nil {
		return nil, nil, "", 0, 0, err
	}
	if binding.GitHubUserID != 0 && conn.GitHubUserID != binding.GitHubUserID {
		return nil, nil, "", 0, 0, ErrAccountMismatch
	}
	repo, err := s.provider.GetRepo(ctx, tok, binding.Owner, binding.RepoName)
	if err != nil {
		return nil, nil, "", 0, 0, err
	}
	if binding.RepoID != 0 && repo.ID != binding.RepoID {
		return nil, nil, "", 0, 0, ErrRepoIdentityChanged
	}
	instID, err := resolveInstallationID(ctx, s.provider, tok, repo.ID, binding.InstallationID)
	if err != nil {
		return nil, nil, "", 0, 0, err
	}
	if repo.FullName != "" && repo.FullName != binding.FullName {
		binding.Owner = repo.Owner
		binding.RepoName = repo.Name
		binding.FullName = repo.FullName
	}
	return p, binding, tok, conn.GitHubUserID, instID, nil
}

func (s *Service) loadLocalPortableTree(ctx context.Context, p *domain.Project, includeGenerated bool) (map[string][]byte, int64, string, []SnapshotWarning, error) {
	if includeGenerated {
		return nil, 0, "", nil, &ProviderError{
			Sentinel:   ErrUnsupportedEntry,
			StatusCode: http.StatusUnprocessableEntity,
			Code:       "github_generated_payload_disabled",
			Message:    "Derived generated codegen payloads are disabled for GitHub bundles until exact revision-pinned provenance is supported.",
		}
	}
	if domain.NormalizeAuthoringMode(p.AuthoringMode) == domain.AuthoringModeHighCode {
		files, rev, _, warnings, err := BuildHighCodeTree(ctx, s.sourceFiles, p.ID)
		if err != nil {
			return nil, 0, "", nil, err
		}
		return files, rev, ComputeTreeDigest(files), warnings, nil
	}
	doc, err := studio.ParseDocument(p.Data)
	if err != nil {
		return nil, 0, "", nil, err
	}
	rev := studio.VersionOf(doc)
	files, err := BuildLowCodeBundle(p, s.projectsDir, rev, nil, nil)
	if err != nil {
		return nil, 0, "", nil, err
	}
	var warnings []SnapshotWarning
	for pathKey, content := range files {
		warnings = append(warnings, ScanContentFindings(pathKey, content, "")...)
	}
	return files, rev, ComputeLowCodeCanonicalDigest(files), warnings, nil
}

func computeDiffs(localFiles, remoteFiles map[string][]byte, managedPaths []string) []DiffEntry {
	seen := make(map[string]bool, len(localFiles)+len(managedPaths))
	var paths []string
	for p := range localFiles {
		seen[p] = true
		paths = append(paths, p)
	}
	for _, p := range managedPaths {
		if !seen[p] {
			seen[p] = true
			paths = append(paths, p)
		}
	}
	sort.Strings(paths)
	out := make([]DiffEntry, 0, len(paths))
	for _, p := range paths {
		l, lok := localFiles[p]
		r, rok := remoteFiles[p]
		switch {
		case lok && !rok:
			out = append(out, DiffEntry{Path: p, Status: "added", Binary: isBinaryBytes(l), Warning: ScanContentWarnings(p, l)})
		case !lok && rok && isManagedPath(managedPaths, p):
			out = append(out, DiffEntry{Path: p, Status: "deleted", Binary: isBinaryBytes(r)})
		case lok && rok && !bytes.Equal(l, r):
			out = append(out, DiffEntry{Path: p, Status: "modified", Binary: isBinaryBytes(l) || isBinaryBytes(r), Warning: ScanContentWarnings(p, l)})
		}
	}
	return out
}

func actorOrUser(actorID, userID string) string {
	if strings.TrimSpace(actorID) != "" {
		return actorID
	}
	return userID
}
