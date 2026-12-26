package github

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
)

// PushPendingCommits publishes all pending local commits in FIFO order to the bound GitHub branch
// using strict expectedHeadOid checks and advancing durable state after each individual commit.
func (s *Service) PushPendingCommits(ctx context.Context, userID, projectID string, req PushPendingRequest) (PushPendingResult, error) {
	ctx, cancel := s.trackUserContext(ctx, userID)
	defer cancel()
	unlock := s.lockProject(projectID)
	defer unlock()

	p, binding, tok, ghUID, instID, err := s.loadAuthorizedBoundProject(ctx, userID, projectID)
	if err != nil {
		return PushPendingResult{}, err
	}
	if req.ExpectedRepoID > 0 && req.ExpectedRepoID != binding.RepoID {
		return PushPendingResult{}, ErrRepoIdentityChanged
	}
	if strings.TrimSpace(req.ExpectedBranch) != "" && req.ExpectedBranch != binding.Branch {
		return PushPendingResult{}, &ProviderError{
			Sentinel:   ErrConflict,
			StatusCode: http.StatusConflict,
			Code:       "github_branch_changed",
			Message:    "Bound branch changed concurrently. Refresh before pushing.",
		}
	}
	pending, err := s.repo.ListGitHubLocalCommits(ctx, projectID, userID, binding.RepoID, binding.Branch, "pending")
	if err != nil {
		return PushPendingResult{}, err
	}
	if len(pending) == 0 {
		return PushPendingResult{}, &ProviderError{
			Sentinel:   ErrInvalidInput,
			StatusCode: http.StatusBadRequest,
			Code:       "github_no_pending_commits",
			Message:    "No pending local commits to push.",
		}
	}

	headSHA, hErr := s.provider.GetBranchHead(ctx, tok, binding.Owner, binding.RepoName, binding.Branch)
	isEmpty := errors.Is(hErr, ErrEmptyRepo)
	if hErr != nil && !isEmpty {
		return PushPendingResult{}, hErr
	}
	if isEmpty {
		headSHA = ""
	}
	if req.ExpectEmptyRemote && !isEmpty {
		return PushPendingResult{}, &ProviderError{Sentinel: ErrConflict, StatusCode: http.StatusConflict, Code: "github_remote_not_empty", Message: "Remote repository is not empty. Refresh before pushing."}
	}
	if !req.ExpectEmptyRemote && req.ExpectedRemoteHead != headSHA {
		return PushPendingResult{}, &ProviderError{Sentinel: ErrConflict, StatusCode: http.StatusConflict, Code: "github_remote_head_conflict", Message: "Remote branch head changed concurrently. Pull or refresh before pushing."}
	}
	if binding.LastSyncedCommitSHA != "" && headSHA != binding.LastSyncedCommitSHA {
		return PushPendingResult{}, &ProviderError{Sentinel: ErrConflict, StatusCode: http.StatusConflict, Code: "github_remote_head_conflict", Message: "Remote branch has new commits not yet pulled locally."}
	}
	if !isEmpty && binding.LastSyncedCommitSHA == "" && !req.AllowNonEmptyRemote {
		return PushPendingResult{}, &ProviderError{
			Sentinel:   ErrConflict,
			StatusCode: http.StatusConflict,
			Code:       "github_non_empty_remote_confirm_required",
			Message:    "Remote branch is not empty. Confirm pushing over existing remote branch or pull first.",
		}
	}

	if req.Authorize != nil {
		if authErr := req.Authorize(AuthorizedTarget{
			GitHubUserID:   ghUID,
			InstallationID: instID,
			RepoID:         binding.RepoID,
			Branch:         binding.Branch,
			RemoteHead:     headSHA,
			IsEmptyRemote:  isEmpty,
		}); authErr != nil {
			return PushPendingResult{}, authErr
		}
	}

	currentHead := headSHA
	var lastHTMLURL string
	resolved := make([]LocalCommitSummary, 0, len(pending))
	for _, lc := range pending {
		var files []StagedCommitFile
		if err := json.Unmarshal([]byte(lc.FilesJSON), &files); err != nil {
			return PushPendingResult{}, err
		}
		additions := make([]CommitFileChange, 0, len(files))
		deletions := make([]string, 0)
		for _, f := range files {
			if _, reason := ValidateExportPath(f.Path); reason != "" {
				return PushPendingResult{}, &ProviderError{Sentinel: ErrPolicyBlocked, StatusCode: http.StatusUnprocessableEntity, Code: "github_policy_blocked", Message: fmt.Sprintf("%s: %s", f.Path, reason)}
			}
			if f.ChangeKind == "deleted" {
				deletions = append(deletions, f.Path)
				continue
			}
			raw, decErr := base64.StdEncoding.DecodeString(f.ContentB64)
			if decErr != nil {
				return PushPendingResult{}, decErr
			}
			for _, finding := range ScanContentFindings(f.Path, raw, "outgoing") {
				if finding.Severity == "block" {
					return PushPendingResult{}, &ProviderError{
						Sentinel:   ErrPolicyBlocked,
						StatusCode: http.StatusUnprocessableEntity,
						Code:       "github_secret_blocked",
						Message:    fmt.Sprintf("Blocked push: %s (%s at line %d: %s).", finding.Path, finding.Reason, finding.Line, finding.RedactedSnippet),
					}
				}
			}
			additions = append(additions, CommitFileChange{Path: f.Path, Content: raw})
		}

		res, cErr := s.provider.CommitOnBranch(ctx, tok, binding.Owner, binding.RepoName, binding.Branch, currentHead, lc.Message, additions, deletions)
		if cErr != nil {
			_ = s.repo.MarkGitHubLocalCommitFailed(ctx, lc.ID, cErr.Error())
			return PushPendingResult{}, cErr
		}
		now := s.now()
		if err := s.repo.MarkGitHubLocalCommitPushed(ctx, lc.ID, res.CommitSHA, res.HTMLURL, now); err != nil {
			return PushPendingResult{}, err
		}
		currentHead = res.CommitSHA
		lastHTMLURL = res.HTMLURL
		binding.LastSyncedCommitSHA = res.CommitSHA
		binding.LastSyncedAt = &now
		binding.Status = "in_sync"
		binding.UpdatedAt = now
		_ = s.repo.UpsertGitHubBinding(ctx, binding)

		lc.Status = "pushed"
		lc.RemoteCommitSHA = res.CommitSHA
		lc.RemoteHTMLURL = res.HTMLURL
		resolved = append(resolved, summarizeLocalCommit(lc))
	}

	// Update synced local baseline digest if working tree matches remote now.
	if localFiles, localRev, localDigest, _, lErr := s.loadLocalPortableTree(ctx, p, binding.IncludeGenerated); lErr == nil {
		binding.LastSyncedLocalRev = localRev
		binding.LastSyncedDigest = localDigest
		binding.ManagedPaths = filterExportablePaths(sortedMapKeys(localFiles))
		_ = s.repo.UpsertGitHubBinding(ctx, binding)
	}

	actorID := req.ActorID
	if actorID == "" {
		actorID = userID
	}
	_ = s.repo.RecordGitHubAudit(ctx, &domain.GitHubOperationAudit{
		ID:               uuid.NewString(),
		ProjectID:        projectID,
		UserID:           userID,
		ActorID:          actorID,
		CredentialID:     req.CredentialID,
		Operation:        "push_pending",
		RepoID:           binding.RepoID,
		Branch:           binding.Branch,
		RemoteHeadBefore: headSHA,
		RemoteHeadAfter:  currentHead,
		Status:           "succeeded",
		Message:          fmt.Sprintf("Pushed %d local commit(s)", len(resolved)),
		CreatedAt:        s.now(),
	})

	return PushPendingResult{
		PushedCount:     len(resolved),
		CommitSHA:       currentHead,
		HTMLURL:         lastHTMLURL,
		ResolvedCommits: resolved,
		Binding:         *binding,
	}, nil
}

// GetHistory returns bounded GitHub commit history combined with local pending commits for branch.
func (s *Service) GetHistory(ctx context.Context, userID, projectID, branch string, page, perPage int) (HistoryResponse, error) {
	ctx, cancel := s.trackUserContext(ctx, userID)
	defer cancel()

	_, binding, tok, _, _, err := s.loadAuthorizedBoundProject(ctx, userID, projectID)
	if err != nil {
		return HistoryResponse{}, err
	}
	targetBranch := strings.TrimSpace(branch)
	if targetBranch == "" {
		targetBranch = binding.Branch
	}
	if !ValidBranchName(targetBranch) {
		return HistoryResponse{}, ErrInvalidInput
	}
	if page <= 0 {
		page = 1
	}
	if perPage <= 0 || perPage > 50 {
		perPage = 25
	}
	out := HistoryResponse{
		Branch:  targetBranch,
		Page:    page,
		PerPage: perPage,
	}

	var commits []RemoteCommitSummary
	if page == 1 && targetBranch == binding.Branch {
		pending, pErr := s.repo.ListGitHubLocalCommits(ctx, projectID, userID, binding.RepoID, binding.Branch, "pending")
		if pErr == nil && len(pending) > 0 {
			for i := len(pending) - 1; i >= 0; i-- {
				lc := pending[i]
				var parents []string
				if lc.ParentLocalID != "" {
					parents = []string{lc.ParentLocalID}
				} else if lc.BaseRemoteSHA != "" {
					parents = []string{lc.BaseRemoteSHA}
				}
				short := lc.ID
				if len(short) > 12 {
					short = short[:12]
				}
				commits = append(commits, RemoteCommitSummary{
					SHA:         lc.ID,
					ShortSHA:    short,
					Message:     lc.Message,
					AuthorName:  lc.AuthorName,
					AuthorLogin: lc.AuthorLogin,
					Timestamp:   lc.CreatedAt.UTC().Format("2006-01-02T15:04:05Z"),
					Parents:     parents,
					Refs:        []string{"local/pending"},
					Pending:     true,
					LocalID:     lc.ID,
				})
			}
		}
	}

	hp, ok := s.provider.(HistoryProvider)
	if !ok {
		out.Commits = commits
		out.RemoteUnavailable = true
		out.RemoteError = "GitHub history provider is not available."
		return out, nil
	}
	remoteCommits, hasMore, rErr := hp.ListCommits(ctx, tok, binding.Owner, binding.RepoName, targetBranch, page, perPage)
	if rErr != nil {
		if errors.Is(rErr, ErrEmptyRepo) || errors.Is(rErr, ErrNotFound) {
			out.Commits = commits
			return out, nil
		}
		out.Commits = commits
		out.RemoteUnavailable = true
		out.RemoteError = rErr.Error()
		return out, nil
	}
	for i := range remoteCommits {
		if i == 0 && page == 1 {
			remoteCommits[i].Refs = append(remoteCommits[i].Refs, "origin/"+targetBranch)
		}
		if remoteCommits[i].SHA == binding.LastSyncedCommitSHA && targetBranch == binding.Branch {
			remoteCommits[i].Refs = append(remoteCommits[i].Refs, "synced")
		}
	}
	commits = append(commits, remoteCommits...)
	out.Commits = commits
	out.HasMore = hasMore
	out.AncestryTruncated = hasMore
	return out, nil
}

// GetCommitDetail returns commit metadata and file patches for either a local_* pending commit or remote SHA.
func (s *Service) GetCommitDetail(ctx context.Context, userID, projectID, sha string) (RemoteCommitDetail, error) {
	ctx, cancel := s.trackUserContext(ctx, userID)
	defer cancel()

	_, binding, tok, _, _, err := s.loadAuthorizedBoundProject(ctx, userID, projectID)
	if err != nil {
		return RemoteCommitDetail{}, err
	}
	trimmed := strings.TrimSpace(sha)
	if trimmed == "" {
		return RemoteCommitDetail{}, ErrInvalidInput
	}
	if strings.HasPrefix(trimmed, "local_") {
		lc, lErr := s.repo.GetGitHubLocalCommit(ctx, projectID, userID, trimmed)
		if lErr != nil {
			return RemoteCommitDetail{}, lErr
		}
		var files []StagedCommitFile
		_ = json.Unmarshal([]byte(lc.FilesJSON), &files)
		detailFiles := make([]RemoteCommitFile, 0, len(files))
		for _, f := range files {
			status := f.ChangeKind
			if status == "deleted" {
				status = "removed"
			}
			detailFiles = append(detailFiles, RemoteCommitFile{
				Path:   f.Path,
				Status: status,
			})
		}
		var parents []string
		if lc.ParentLocalID != "" {
			parents = []string{lc.ParentLocalID}
		} else if lc.BaseRemoteSHA != "" {
			parents = []string{lc.BaseRemoteSHA}
		}
		return RemoteCommitDetail{
			SHA:         lc.ID,
			ShortSHA:    lc.ID,
			Message:     lc.Message,
			AuthorName:  lc.AuthorName,
			AuthorLogin: lc.AuthorLogin,
			Timestamp:   lc.CreatedAt.UTC().Format("2006-01-02T15:04:05Z"),
			Parents:     parents,
			Pending:     lc.Status == "pending",
			Files:       detailFiles,
		}, nil
	}

	hp, ok := s.provider.(HistoryProvider)
	if !ok {
		return RemoteCommitDetail{}, &ProviderError{Sentinel: ErrUnconfigured, StatusCode: http.StatusNotImplemented, Code: "github_history_unsupported", Message: "Commit detail lookup is not available."}
	}
	return hp.GetCommitDetail(ctx, tok, binding.Owner, binding.RepoName, trimmed)
}
