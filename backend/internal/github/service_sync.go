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
	Diffs             []DiffEntry                   `json:"diffs,omitempty"`
	Warnings          []SnapshotWarning             `json:"warnings,omitempty"`
	Audits            []domain.GitHubOperationAudit `json:"audits,omitempty"`
	PublishPolicyNote string                        `json:"publishPolicyNote"`
	StatusMessage     string                        `json:"statusMessage,omitempty"`
}

// CommitPushRequest commits and pushes the current Workspace revision to the linked GitHub branch.
type CommitPushRequest struct {
	Message             string `json:"message"`
	ExpectedLocalRev    int64  `json:"expectedLocalRevision"`
	ExpectedRemoteHead  string `json:"expectedRemoteHead"`
	ExpectEmptyRemote   bool   `json:"expectEmptyRemote,omitempty"`
	ExpectedRepoID      int64  `json:"expectedRepoId,omitempty"`
	ConfirmDeletions    bool   `json:"confirmDeletions,omitempty"`
	ConfirmSensitive    bool   `json:"confirmSensitive,omitempty"`
	AllowNonEmptyRemote bool   `json:"allowNonEmptyRemote,omitempty"`
	IncludeGenerated    bool   `json:"includeGenerated,omitempty"`
	ActorID             string `json:"-"`
	CredentialID        string `json:"-"`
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
	ExpectedLocalRev   int64  `json:"expectedLocalRevision"`
	ExpectedRemoteHead string `json:"expectedRemoteHead"`
	ExpectedRepoID     int64  `json:"expectedRepoId,omitempty"`
	DirtyLocal         bool   `json:"dirtyLocal,omitempty"`
	Resolution         string `json:"resolution,omitempty"` // "" | "overwrite_local"
	ActorID            string `json:"-"`
	CredentialID       string `json:"-"`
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
	audits, _ := s.repo.ListGitHubAudits(ctx, projectID, 20)

	localFiles, localRev, localDigest, warnings, err := s.loadLocalPortableTree(ctx, p, false)
	if err != nil {
		return ProjectStatusDTO{}, err
	}

	out := ProjectStatusDTO{
		ProjectID:         projectID,
		AuthoringMode:     mode,
		Connection:        connStatus,
		LocalRevision:     localRev,
		LocalDigest:       localDigest,
		Warnings:          sortWarnings(warnings),
		Audits:            audits,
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
		out.StatusMessage = "Connected GitHub account does not match the account that bound this project. Reconnect or re-link explicitly."
		return out, nil
	}

	tok, _, err := s.getValidToken(ctx, userID)
	if err != nil {
		out.SyncState = "disconnected"
		out.StatusMessage = err.Error()
		return out, nil
	}

	remoteHead, hErr := s.provider.GetBranchHead(ctx, tok, binding.Owner, binding.RepoName, binding.Branch)
	if hErr != nil {
		if errors.Is(hErr, ErrEmptyRepo) {
			out.SyncState = "empty_remote"
			out.HasLocalChanges = len(localFiles) > 0
			out.Diffs = computeDiffs(localFiles, map[string][]byte{}, binding.ManagedPaths)
			out.StatusMessage = "Remote repository is empty; Commit & Push will initialize it."
			return out, nil
		}
		if errors.Is(hErr, ErrNotFound) {
			out.SyncState = "empty_remote"
			out.HasLocalChanges = len(localFiles) > 0
			out.Diffs = computeDiffs(localFiles, map[string][]byte{}, binding.ManagedPaths)
			out.StatusMessage = fmt.Sprintf("Branch %q does not exist on remote yet.", binding.Branch)
			return out, nil
		}
		if errors.Is(hErr, ErrForbidden) || errors.Is(hErr, ErrUnauthorized) {
			out.SyncState = "denied"
			out.StatusMessage = hErr.Error()
			return out, nil
		}
		return ProjectStatusDTO{}, hErr
	}
	out.RemoteHeadSHA = remoteHead

	remoteSnap, sErr := s.provider.FetchSnapshot(ctx, tok, binding.Owner, binding.RepoName, remoteHead)
	if sErr != nil {
		out.StatusMessage = sErr.Error()
		return out, nil
	}
	remoteFiles := make(map[string][]byte, len(remoteSnap.Files))
	for _, f := range remoteSnap.Files {
		remoteFiles[f.Path] = f.Content
	}
	out.Warnings = sortWarnings(append(out.Warnings, append(remoteSnap.Warnings, remoteSnap.Unsupported...)...))

	hasLocal := binding.LastSyncedLocalRev == 0 || localDigest != binding.LastSyncedDigest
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
	out.Diffs = computeDiffs(localFiles, remoteFiles, binding.ManagedPaths)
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

	p, binding, tok, err := s.loadAuthorizedBoundProject(ctx, userID, projectID)
	if err != nil {
		return CommitPushResult{}, err
	}
	if req.ExpectedRepoID > 0 && req.ExpectedRepoID != binding.RepoID {
		return CommitPushResult{}, ErrRepoIdentityChanged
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
	isEmpty := errors.Is(hErr, ErrEmptyRepo) || errors.Is(hErr, ErrNotFound)
	if hErr != nil && !isEmpty {
		return CommitPushResult{}, hErr
	}
	if isEmpty {
		headSHA = ""
	}
	if req.ExpectEmptyRemote && headSHA != "" {
		return CommitPushResult{}, &ProviderError{Sentinel: ErrConflict, StatusCode: http.StatusConflict, Code: "github_remote_not_empty", Message: "Remote branch already has commits. Refresh before pushing."}
	}
	if !req.ExpectEmptyRemote && req.ExpectedRemoteHead != headSHA {
		return CommitPushResult{}, &ProviderError{
			Sentinel:   ErrConflict,
			StatusCode: http.StatusConflict,
			Code:       "github_remote_head_conflict",
			Message:    "Remote branch head changed concurrently. Pull or refresh before pushing.",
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

	// Retry reconciliation: if remote already has our exact managed tree, reconcile binding without duplicate commit.
	if headSHA != "" && binding.LastSyncedCommitSHA != headSHA && treesEqualForManaged(localFiles, remoteFiles, binding.ManagedPaths) {
		now := s.now()
		binding.LastSyncedCommitSHA = headSHA
		binding.LastSyncedLocalRev = localRev
		binding.LastSyncedDigest = localDigest
		binding.LastSyncedAt = &now
		binding.ManagedPaths = sortedMapKeys(localFiles)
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

	additions := make([]CommitFileChange, 0)
	for pathKey, content := range localFiles {
		prev, exists := remoteFiles[pathKey]
		if !exists || !bytes.Equal(prev, content) {
			additions = append(additions, CommitFileChange{Path: pathKey, Content: content})
		}
	}
	// Only delete paths previously managed by Workspace; preserve all unrelated remote files.
	deletions := make([]string, 0)
	for _, managedPath := range binding.ManagedPaths {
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
	if len(localWarnings) > 0 && !req.ConfirmSensitive {
		return CommitPushResult{}, &ProviderError{
			Sentinel:   ErrPolicyBlocked,
			StatusCode: http.StatusPreconditionRequired,
			Code:       "github_confirm_sensitive",
			Message:    fmt.Sprintf("Review and confirm %d sensitive content warning(s) before committing and pushing.", len(localWarnings)),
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
			binding.ManagedPaths = []string{pbe.BootstrappedPath}
			binding.Status = "partial_bootstrap"
			binding.LastError = pbe.Error()
			binding.UpdatedAt = now
			_ = s.repo.UpsertGitHubBinding(ctx, binding)
		}
		_ = s.recordAudit(ctx, projectID, userID, actorOrUser(req.ActorID, userID), req.CredentialID, "commit_push", binding.RepoID, binding.Branch, localRev, headSHA, "", "failed", err.Error())
		return CommitPushResult{}, err
	}

	now := s.now()
	binding.LastSyncedCommitSHA = commitRes.CommitSHA
	binding.LastSyncedLocalRev = localRev
	binding.LastSyncedDigest = localDigest
	binding.LastSyncedAt = &now
	binding.ManagedPaths = sortedMapKeys(localFiles)
	binding.Status = "in_sync"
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

	p, binding, tok, err := s.loadAuthorizedBoundProject(ctx, userID, projectID)
	if err != nil {
		return PullResult{}, err
	}
	if req.ExpectedRepoID > 0 && req.ExpectedRepoID != binding.RepoID {
		return PullResult{}, ErrRepoIdentityChanged
	}
	localFiles, localRev, localDigest, _, err := s.loadLocalPortableTree(ctx, p, false)
	if err != nil {
		return PullResult{}, err
	}
	if req.ExpectedLocalRev != localRev {
		return PullResult{}, &ProviderError{Sentinel: ErrConflict, StatusCode: http.StatusConflict, Code: "github_stale_local_revision", Message: "Local project revision changed concurrently."}
	}

	headSHA, err := s.provider.GetBranchHead(ctx, tok, binding.Owner, binding.RepoName, binding.Branch)
	if err != nil {
		return PullResult{}, err
	}
	if req.ExpectedRemoteHead != headSHA {
		return PullResult{}, &ProviderError{Sentinel: ErrConflict, StatusCode: http.StatusConflict, Code: "github_remote_head_conflict", Message: "Remote branch head changed concurrently."}
	}

	hasLocalUnsynced := binding.LastSyncedDigest != "" && localDigest != binding.LastSyncedDigest
	if hasLocalUnsynced && req.Resolution != "overwrite_local" {
		return PullResult{}, &ProviderError{
			Sentinel:   ErrDiverged,
			StatusCode: http.StatusConflict,
			Code:       "github_diverged",
			Message:    "Local changes conflict with remote updates. Create a new branch or explicitly confirm overwriting local changes.",
		}
	}

	snap, err := s.provider.FetchSnapshot(ctx, tok, binding.Owner, binding.RepoName, headSHA)
	if err != nil {
		return PullResult{}, err
	}
	if len(snap.Unsupported) > 0 {
		return PullResult{}, &ProviderError{
			Sentinel:   ErrUnsupportedEntry,
			StatusCode: http.StatusUnprocessableEntity,
			Code:       "github_incomplete_snapshot",
			Message:    fmt.Sprintf("Remote snapshot contains %d unsupported entries and cannot be pulled losslessly.", len(snap.Unsupported)),
		}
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
		commitAssets, cleanupAssets, stErr := stageLowCodeAssets(s.projectsDir, projectID, assets)
		if stErr != nil {
			return PullResult{}, stErr
		}
		defer cleanupAssets()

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
		if cErr := commitAssets(); cErr != nil {
			return PullResult{}, cErr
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
	binding.ManagedPaths = sortedMapKeys(remoteFiles)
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

// ListBranches lists branches of the bound GitHub repository.
func (s *Service) ListBranches(ctx context.Context, userID, projectID string) ([]Branch, error) {
	ctx, cancel := s.trackUserContext(ctx, userID)
	defer cancel()
	_, binding, tok, err := s.loadAuthorizedBoundProject(ctx, userID, projectID)
	if err != nil {
		return nil, err
	}
	return s.provider.ListBranches(ctx, tok, binding.Owner, binding.RepoName, 1, 100)
}

// CreateBranch creates a new branch on GitHub from the current branch head and switches the binding to it.
func (s *Service) CreateBranch(ctx context.Context, userID, projectID, newBranch, fromBranch, actorID, credID string) (Branch, error) {
	ctx, cancel := s.trackUserContext(ctx, userID)
	defer cancel()
	_, binding, tok, err := s.loadAuthorizedBoundProject(ctx, userID, projectID)
	if err != nil {
		return Branch{}, err
	}
	baseBranch := strings.TrimSpace(fromBranch)
	if baseBranch == "" {
		baseBranch = binding.Branch
	}
	fromSHA, err := s.provider.GetBranchHead(ctx, tok, binding.Owner, binding.RepoName, baseBranch)
	if err != nil {
		return Branch{}, err
	}
	br, err := s.provider.CreateBranch(ctx, tok, binding.Owner, binding.RepoName, newBranch, fromSHA)
	if err != nil {
		return Branch{}, err
	}
	now := s.now()
	binding.Branch = br.Name
	binding.UpdatedAt = now
	if err := s.repo.UpsertGitHubBinding(ctx, binding); err != nil {
		return Branch{}, err
	}
	_ = s.recordAudit(ctx, projectID, userID, actorOrUser(actorID, userID), credID, "create_branch", binding.RepoID, br.Name, 0, fromSHA, br.CommitSHA, "ok", "Created branch "+br.Name)
	return br, nil
}

// SwitchBranch switches the project binding to another existing branch if no dirty or unsynced changes exist.
func (s *Service) SwitchBranch(ctx context.Context, userID, projectID, branch string, dirtyLocal, allowUnsynced bool) (domain.GitHubProjectBinding, error) {
	ctx, cancel := s.trackUserContext(ctx, userID)
	defer cancel()
	if dirtyLocal {
		return domain.GitHubProjectBinding{}, ErrDirtyLocal
	}
	if !ValidBranchName(branch) {
		return domain.GitHubProjectBinding{}, ErrInvalidInput
	}
	p, binding, tok, err := s.loadAuthorizedBoundProject(ctx, userID, projectID)
	if err != nil {
		return domain.GitHubProjectBinding{}, err
	}
	_, _, localDigest, _, err := s.loadLocalPortableTree(ctx, p, false)
	if err != nil {
		return domain.GitHubProjectBinding{}, err
	}
	if !allowUnsynced && binding.LastSyncedDigest != "" && localDigest != binding.LastSyncedDigest {
		return domain.GitHubProjectBinding{}, &ProviderError{
			Sentinel:   ErrDirtyLocal,
			StatusCode: http.StatusConflict,
			Code:       "github_unsynced_local",
			Message:    "Local project has unsynced changes relative to the last synced baseline. Commit & push or confirm branch switch.",
		}
	}
	if _, err := s.provider.GetBranchHead(ctx, tok, binding.Owner, binding.RepoName, branch); err != nil {
		return domain.GitHubProjectBinding{}, err
	}
	binding.Branch = branch
	binding.UpdatedAt = s.now()
	if err := s.repo.UpsertGitHubBinding(ctx, binding); err != nil {
		return domain.GitHubProjectBinding{}, err
	}
	return *binding, nil
}

// CreatePullRequest opens a pull request on GitHub from head into base.
func (s *Service) CreatePullRequest(ctx context.Context, userID, projectID string, req CreatePRRequest, actorID, credID string) (PullRequest, error) {
	ctx, cancel := s.trackUserContext(ctx, userID)
	defer cancel()
	_, binding, tok, err := s.loadAuthorizedBoundProject(ctx, userID, projectID)
	if err != nil {
		return PullRequest{}, err
	}
	if strings.TrimSpace(req.Head) == "" {
		req.Head = binding.Branch
	}
	if strings.TrimSpace(req.Base) == "" {
		req.Base = binding.DefaultBranch
	}
	pr, err := s.provider.CreatePullRequest(ctx, tok, binding.Owner, binding.RepoName, req)
	if err != nil {
		return PullRequest{}, err
	}
	_ = s.recordAudit(ctx, projectID, userID, actorOrUser(actorID, userID), credID, "create_pr", binding.RepoID, req.Head, 0, "", "", "ok", fmt.Sprintf("Opened PR #%d", pr.Number))
	return pr, nil
}

func (s *Service) loadAuthorizedBoundProject(ctx context.Context, userID, projectID string) (*domain.Project, *domain.GitHubProjectBinding, string, error) {
	p, err := s.projects.ProjectByID(ctx, projectID)
	if err != nil {
		return nil, nil, "", err
	}
	if p.OwnerID != "" && p.OwnerID != userID {
		return nil, nil, "", ErrForbidden
	}
	binding, err := s.repo.GetGitHubBinding(ctx, projectID)
	if errors.Is(err, domain.ErrNotFound) {
		return nil, nil, "", ErrNotFound
	}
	if err != nil {
		return nil, nil, "", err
	}
	tok, conn, err := s.getValidToken(ctx, userID)
	if err != nil {
		return nil, nil, "", err
	}
	if binding.GitHubUserID != 0 && conn.GitHubUserID != binding.GitHubUserID {
		return nil, nil, "", ErrAccountMismatch
	}
	repo, err := s.provider.GetRepo(ctx, tok, binding.Owner, binding.RepoName)
	if err != nil {
		return nil, nil, "", err
	}
	if binding.RepoID != 0 && repo.ID != binding.RepoID {
		return nil, nil, "", ErrRepoIdentityChanged
	}
	if repo.FullName != "" && repo.FullName != binding.FullName {
		binding.Owner = repo.Owner
		binding.RepoName = repo.Name
		binding.FullName = repo.FullName
	}
	return p, binding, tok, nil
}

func (s *Service) loadLocalPortableTree(ctx context.Context, p *domain.Project, includeGenerated bool) (map[string][]byte, int64, string, []SnapshotWarning, error) {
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
	var genFiles map[string][]byte
	var genProv *GeneratedSourceProvenance
	if includeGenerated {
		genFiles, genProv, err = LoadGeneratedSnapshot(ctx, s.projectsDir, p.ID, s.projects)
		if err != nil {
			return nil, 0, "", nil, err
		}
	}
	files, err := BuildLowCodeBundle(p, s.projectsDir, rev, genFiles, genProv)
	if err != nil {
		return nil, 0, "", nil, err
	}
	var warnings []SnapshotWarning
	for pathKey, content := range files {
		if w := ScanContentWarnings(pathKey, content); w != "" {
			warnings = append(warnings, SnapshotWarning{Path: pathKey, Reason: w})
		}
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
