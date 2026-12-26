package github

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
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

// SwitchBranchAndSync safely switches to an existing branch and synchronizes its exact pinned snapshot.
// Refuses dirty working trees, staged changes, pending local commits, and concurrent head/revision changes.
func (s *Service) SwitchBranchAndSync(ctx context.Context, userID, projectID string, req SwitchBranchAndSyncRequest) (SwitchBranchAndSyncResult, error) {
	status, err := s.ProjectStatus(ctx, userID, projectID)
	if err != nil {
		return SwitchBranchAndSyncResult{}, err
	}
	if status.HasLocalChanges || len(status.StagedDiffs) > 0 || len(status.PendingCommits) > 0 {
		return SwitchBranchAndSyncResult{}, &ProviderError{
			Sentinel:   ErrConflict,
			StatusCode: http.StatusConflict,
			Code:       "github_dirty_workspace",
			Message:    "Commit, push, or discard local/staged/pending changes before switching branches.",
		}
	}

	binding, err := s.SwitchBranchPinned(ctx, userID, projectID, req.TargetBranch, req.ExpectedRepoID, false, false)
	if err != nil {
		return SwitchBranchAndSyncResult{}, err
	}

	tok, _, err := s.getValidToken(ctx, userID)
	if err != nil {
		return SwitchBranchAndSyncResult{}, err
	}
	_, hErr := s.provider.GetBranchHead(ctx, tok, binding.Owner, binding.RepoName, binding.Branch)
	if errors.Is(hErr, ErrEmptyRepo) {
		if req.Authorize != nil {
			if aErr := req.Authorize(AuthorizedTarget{
				GitHubUserID: binding.GitHubUserID, InstallationID: binding.InstallationID,
				RepoID: binding.RepoID, Branch: binding.Branch, LocalRev: status.LocalRevision, IsEmptyRemote: true,
			}); aErr != nil {
				return SwitchBranchAndSyncResult{}, aErr
			}
		}
		return SwitchBranchAndSyncResult{
			ProjectID: projectID, Branch: binding.Branch, LocalRevision: status.LocalRevision, EmptyRemote: true, Synchronized: true,
		}, nil
	}
	if hErr != nil {
		return SwitchBranchAndSyncResult{}, hErr
	}

	pullRes, err := s.Pull(ctx, userID, projectID, PullRequestParams{
		ExpectedLocalRev:   req.ExpectedLocalRev,
		ExpectedRemoteHead: req.ExpectedRemoteHead,
		Resolution:         "overwrite_local",
		ActorID:            req.ActorID,
		CredentialID:       req.CredentialID,
		Authorize:          req.Authorize,
	})
	if err != nil {
		return SwitchBranchAndSyncResult{}, err
	}
	return SwitchBranchAndSyncResult{
		ProjectID:     projectID,
		Branch:        binding.Branch,
		LocalRevision: pullRes.LocalRev,
		RemoteHeadSHA: pullRes.CommitSHA,
		Synchronized:  true,
	}, nil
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
	if authorize != nil {
		if aErr := authorize(AuthorizedTarget{
			GitHubUserID: ghUID, InstallationID: instID, RepoID: binding.RepoID, Branch: target, RemoteHead: found.CommitSHA,
		}); aErr != nil {
			return aErr
		}
	}
	return collab.DeleteBranch(ctx, tok, binding.Owner, binding.RepoName, target)
}

// RevertCommitSafe creates a forward revert commit on the bound branch (never rewrites history).
func (s *Service) RevertCommitSafe(ctx context.Context, userID, projectID, targetSHA, expectedRemoteHead, message string, expectedLocalRev int64, authorize AuthorizeTargetFunc) (CommitResult, error) {
	ctx, cancel := s.trackUserContext(ctx, userID)
	defer cancel()
	unlock := s.lockProject(projectID)
	defer unlock()

	p, binding, tok, ghUID, instID, err := s.loadAuthorizedBoundProject(ctx, userID, projectID)
	if err != nil {
		return CommitResult{}, err
	}
	if err := s.ensureNoStagedOrPending(ctx, userID, projectID, binding, "revert commit"); err != nil {
		return CommitResult{}, err
	}
	_, localRev, _, _, err := s.loadLocalPortableTree(ctx, p, false)
	if err != nil {
		return CommitResult{}, err
	}
	if localRev != expectedLocalRev {
		return CommitResult{}, &ProviderError{Sentinel: ErrConflict, StatusCode: http.StatusConflict, Code: "github_local_revision_conflict", Message: "Local revision changed concurrently."}
	}
	headSHA, err := s.provider.GetBranchHead(ctx, tok, binding.Owner, binding.RepoName, binding.Branch)
	if err != nil {
		return CommitResult{}, err
	}
	if headSHA != expectedRemoteHead {
		return CommitResult{}, &ProviderError{Sentinel: ErrConflict, StatusCode: http.StatusConflict, Code: "github_remote_head_conflict", Message: "Remote branch head changed concurrently."}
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
	parentSnap, err := s.provider.FetchSnapshot(ctx, tok, binding.Owner, binding.RepoName, detail.Parents[0])
	if err != nil {
		return CommitResult{}, err
	}
	parentMap := make(map[string][]byte, len(parentSnap.Files))
	for _, f := range parentSnap.Files {
		parentMap[f.Path] = f.Content
	}
	var additions []CommitFileChange
	var deletions []string
	for _, cf := range detail.Files {
		if prev, exists := parentMap[cf.Path]; exists {
			additions = append(additions, CommitFileChange{Path: cf.Path, Content: prev})
		} else {
			deletions = append(deletions, cf.Path)
		}
	}
	if len(additions) == 0 && len(deletions) == 0 {
		return CommitResult{}, &ProviderError{Sentinel: ErrInvalidInput, StatusCode: http.StatusBadRequest, Code: "github_empty_revert", Message: "Target commit has no revertible file changes."}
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
	return s.provider.CommitOnBranch(ctx, tok, binding.Owner, binding.RepoName, binding.Branch, headSHA, msg, additions, deletions)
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
		if aErr := authorize(AuthorizedTarget{GitHubUserID: ghUID, InstallationID: instID, RepoID: b.repoID, Branch: b.branch}); aErr != nil {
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

func (s *Service) ReviewLinkedPullRequest(ctx context.Context, userID, projectID string, number int, event, body string, authorize AuthorizeTargetFunc) (PullRequestReviewResult, error) {
	b, collab, tok, ghUID, instID, err := s.requireCollab(ctx, userID, projectID)
	if err != nil {
		return PullRequestReviewResult{}, err
	}
	normEvent := strings.ToUpper(strings.TrimSpace(event))
	if normEvent != "COMMENT" && normEvent != "APPROVE" && normEvent != "REQUEST_CHANGES" {
		return PullRequestReviewResult{}, &ProviderError{Sentinel: ErrInvalidInput, StatusCode: http.StatusBadRequest, Code: "github_invalid_review_event", Message: "event must be COMMENT, APPROVE, or REQUEST_CHANGES."}
	}
	if normEvent == "APPROVE" {
		pr, prErr := collab.GetPullRequest(ctx, tok, b.owner, b.repo, number)
		if prErr != nil {
			return PullRequestReviewResult{}, prErr
		}
		me, meErr := s.provider.GetAuthenticatedUser(ctx, tok)
		if meErr == nil && strings.EqualFold(me.Login, pr.Author) {
			return PullRequestReviewResult{}, &ProviderError{Sentinel: ErrForbidden, StatusCode: http.StatusForbidden, Code: "github_self_approval_forbidden", Message: "Self-approval of your own pull request is forbidden."}
		}
	}
	if authorize != nil {
		if aErr := authorize(AuthorizedTarget{GitHubUserID: ghUID, InstallationID: instID, RepoID: b.repoID, Branch: b.branch}); aErr != nil {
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
