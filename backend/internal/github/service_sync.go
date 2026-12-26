package github

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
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
	ProjectID         string                       `json:"projectId"`
	AuthoringMode     string                       `json:"authoringMode"`
	Connection        ConnectionStatusDTO          `json:"connection"`
	Linked            bool                         `json:"linked"`
	Binding           *domain.GitHubProjectBinding `json:"binding,omitempty"`
	SyncState         string                       `json:"syncState"` // "unlinked" | "disconnected" | "denied" | "empty_remote" | "in_sync" | "outgoing" | "incoming" | "diverged" | "stale"
	LocalRevision     int64                        `json:"localRevision"`
	LocalDigest       string                       `json:"localDigest"`
	RemoteHeadSHA     string                       `json:"remoteHeadSha,omitempty"`
	HasLocalChanges   bool                         `json:"hasLocalChanges"`
	HasRemoteChanges  bool                         `json:"hasRemoteChanges"`
	Diffs             []DiffEntry                  `json:"diffs,omitempty"`
	Warnings          []SnapshotWarning            `json:"warnings,omitempty"`
	Audits            []domain.GitHubOperationAudit `json:"audits,omitempty"`
	PublishPolicyNote string                       `json:"publishPolicyNote"`
	StatusMessage     string                       `json:"statusMessage,omitempty"`
}

// CommitPushRequest commits and pushes the current Workspace revision to the linked GitHub branch.
type CommitPushRequest struct {
	Message            string `json:"message"`
	ExpectedLocalRev   int64  `json:"expectedLocalRevision"`
	ExpectedRemoteHead string `json:"expectedRemoteHead"`
	IncludeGenerated   bool   `json:"includeGenerated,omitempty"`
	ActorID            string `json:"-"`
	CredentialID       string `json:"-"`
}

// CommitPushResult reports the remote commit SHA and updated binding.
type CommitPushResult struct {
	CommitSHA  string                      `json:"commitSha"`
	HTMLURL    string                      `json:"htmlUrl,omitempty"`
	LocalRev   int64                       `json:"localRevision"`
	Binding    domain.GitHubProjectBinding `json:"binding"`
	PushedCount int                        `json:"pushedCount"`
	DeletedCount int                       `json:"deletedCount"`
}

// PullRequestParams configures pulling a pinned remote commit into Workspace.
type PullRequestParams struct {
	ExpectedLocalRev   int64  `json:"expectedLocalRevision"`
	ExpectedRemoteHead string `json:"expectedRemoteHead,omitempty"`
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

	tok, _, err := s.getValidToken(ctx, userID)
	if err != nil {
		out.SyncState = "disconnected"
		out.StatusMessage = err.Error()
		return out, nil
	}

	remoteHead, hErr := s.provider.GetBranchHead(ctx, tok, binding.Owner, binding.RepoName, binding.Branch)
	if hErr != nil {
		if errors.Is(hErr, ErrEmptyRepo) || errors.Is(hErr, ErrNotFound) {
			out.SyncState = "empty_remote"
			out.HasLocalChanges = len(localFiles) > 0
			out.Diffs = computeDiffs(localFiles, map[string][]byte{})
			out.StatusMessage = "Remote branch does not exist yet; Commit & Push will initialize it."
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
	out.Warnings = sortWarnings(append(out.Warnings, remoteSnap.Warnings...))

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
	out.Diffs = computeDiffs(localFiles, remoteFiles)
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

	p, binding, tok, err := s.loadAuthorizedBoundProject(ctx, userID, projectID)
	if err != nil {
		return CommitPushResult{}, err
	}
	localFiles, localRev, localDigest, _, err := s.loadLocalPortableTree(ctx, p, req.IncludeGenerated || binding.IncludeGenerated)
	if err != nil {
		return CommitPushResult{}, err
	}
	if req.ExpectedLocalRev > 0 && req.ExpectedLocalRev != localRev {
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
	if req.ExpectedRemoteHead != "" && req.ExpectedRemoteHead != headSHA {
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

	additions := make([]CommitFileChange, 0)
	for pathKey, content := range localFiles {
		prev, exists := remoteFiles[pathKey]
		if !exists || !bytes.Equal(prev, content) {
			additions = append(additions, CommitFileChange{Path: pathKey, Content: content})
		}
	}
	// Only delete files that were part of Workspace-managed bundle or tracked high-code tree;
	// preserve unrelated remote files (e.g. README.md, .github/workflows/*) unless managed.
	deletions := make([]string, 0)
	if domain.NormalizeAuthoringMode(p.AuthoringMode) == domain.AuthoringModeHighCode {
		for pathKey := range remoteFiles {
			if _, ok := localFiles[pathKey]; !ok {
				if _, reason := ValidateExportPath(pathKey); reason == "" {
					deletions = append(deletions, pathKey)
				}
			}
		}
	}
	if len(additions) == 0 && len(deletions) == 0 {
		return CommitPushResult{}, &ProviderError{Sentinel: ErrInvalidInput, StatusCode: http.StatusConflict, Code: "github_nothing_to_commit", Message: "Local and remote trees are already identical."}
	}

	commitRes, err := s.provider.CommitOnBranch(ctx, tok, binding.Owner, binding.RepoName, binding.Branch, headSHA, req.Message, additions, deletions)
	if err != nil {
		_ = s.recordAudit(ctx, projectID, userID, actorOrUser(req.ActorID, userID), req.CredentialID, "commit_push", binding.RepoID, binding.Branch, localRev, headSHA, "", "failed", err.Error())
		return CommitPushResult{}, err
	}

	now := s.now()
	binding.LastSyncedCommitSHA = commitRes.CommitSHA
	binding.LastSyncedLocalRev = localRev
	binding.LastSyncedDigest = localDigest
	binding.LastSyncedAt = &now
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

	p, binding, tok, err := s.loadAuthorizedBoundProject(ctx, userID, projectID)
	if err != nil {
		return PullResult{}, err
	}
	localFiles, localRev, localDigest, _, err := s.loadLocalPortableTree(ctx, p, false)
	if err != nil {
		return PullResult{}, err
	}
	if req.ExpectedLocalRev > 0 && req.ExpectedLocalRev != localRev {
		return PullResult{}, &ProviderError{Sentinel: ErrConflict, StatusCode: http.StatusConflict, Code: "github_stale_local_revision", Message: "Local project revision changed concurrently."}
	}

	headSHA, err := s.provider.GetBranchHead(ctx, tok, binding.Owner, binding.RepoName, binding.Branch)
	if err != nil {
		return PullResult{}, err
	}
	if req.ExpectedRemoteHead != "" && req.ExpectedRemoteHead != headSHA {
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
	remoteFiles := make(map[string][]byte, len(snap.Files))
	for _, f := range snap.Files {
		remoteFiles[f.Path] = f.Content
	}

	var newRev int64
	if domain.NormalizeAuthoringMode(p.AuthoringMode) == domain.AuthoringModeLowCode {
		parsedProj, assets, pErr := ParseLowCodeBundle(remoteFiles, projectID, p.OwnerID)
		if pErr != nil {
			return PullResult{}, pErr
		}
		if as, ok := s.projects.(atomicProjectStore); ok {
			exp := localRev
			updated, rev, sErr := as.SaveProjectWithRevision(ctx, *parsedProj, &exp)
			if sErr != nil {
				return PullResult{}, sErr
			}
			_ = updated
			newRev = rev
		} else {
			if sErr := s.projects.SaveProject(ctx, parsedProj); sErr != nil {
				return PullResult{}, sErr
			}
			newRev = localRev + 1
		}
		if len(assets) > 0 && s.projectsDir != "" {
			assetsDir := filepath.Join(s.projectsDir, projectID, "assets")
			if err := os.MkdirAll(assetsDir, 0o750); err != nil {
				return PullResult{}, err
			}
			for name, blob := range assets {
				if err := os.WriteFile(filepath.Join(assetsDir, name), blob, 0o600); err != nil {
					return PullResult{}, err
				}
			}
		}
	} else {
		ops := make([]sourcefiles.ChangeOp, 0, len(remoteFiles)+len(localFiles))
		for pathKey, content := range remoteFiles {
			ops = append(ops, sourcefiles.ChangeOp{Op: "upsert", Path: pathKey, Content: string(content)})
		}
		for pathKey := range localFiles {
			if _, ok := remoteFiles[pathKey]; !ok {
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
	}

	prevHead := binding.LastSyncedCommitSHA
	now := s.now()
	binding.LastSyncedCommitSHA = headSHA
	binding.LastSyncedLocalRev = newRev
	binding.LastSyncedDigest = ComputeTreeDigest(remoteFiles)
	binding.LastSyncedAt = &now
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
		Warnings:  sortWarnings(append(snap.Warnings, snap.Unsupported...)),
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

// CreateBranch creates a new branch on GitHub from the current branch head (or specified SHA) and switches the binding to it.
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

// SwitchBranch switches the project binding to another existing branch if no unsaved dirty buffers exist.
func (s *Service) SwitchBranch(ctx context.Context, userID, projectID, branch string, dirtyLocal bool) (domain.GitHubProjectBinding, error) {
	ctx, cancel := s.trackUserContext(ctx, userID)
	defer cancel()
	if dirtyLocal {
		return domain.GitHubProjectBinding{}, ErrDirtyLocal
	}
	if !ValidBranchName(branch) {
		return domain.GitHubProjectBinding{}, ErrInvalidInput
	}
	_, binding, tok, err := s.loadAuthorizedBoundProject(ctx, userID, projectID)
	if err != nil {
		return domain.GitHubProjectBinding{}, err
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

// CreatePullRequest opens a pull request on GitHub from head (defaults to current bound branch) into base (defaults to repo default branch).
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
	tok, _, err := s.getValidToken(ctx, userID)
	if err != nil {
		return nil, nil, "", err
	}
	return p, binding, tok, nil
}

func (s *Service) loadLocalPortableTree(ctx context.Context, p *domain.Project, includeGenerated bool) (map[string][]byte, int64, string, []SnapshotWarning, error) {
	if domain.NormalizeAuthoringMode(p.AuthoringMode) == domain.AuthoringModeHighCode {
		return BuildHighCodeTree(ctx, s.sourceFiles, p.ID)
	}
	doc, err := studio.ParseDocument(p.Data)
	if err != nil {
		return nil, 0, "", nil, err
	}
	rev := studio.VersionOf(doc)
	files, err := BuildLowCodeBundle(p, s.projectsDir, rev, nil)
	if err != nil {
		return nil, 0, "", nil, err
	}
	_ = includeGenerated
	return files, rev, ComputeTreeDigest(files), nil, nil
}

func computeDiffs(localFiles, remoteFiles map[string][]byte) []DiffEntry {
	seen := make(map[string]bool, len(localFiles)+len(remoteFiles))
	var paths []string
	for p := range localFiles {
		seen[p] = true
		paths = append(paths, p)
	}
	for p := range remoteFiles {
		if !seen[p] {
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
		case !lok && rok:
			out = append(out, DiffEntry{Path: p, Status: "deleted", Binary: isBinaryBytes(r)})
		case !bytes.Equal(l, r):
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
