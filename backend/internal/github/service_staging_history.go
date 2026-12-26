package github

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"github.com/google/uuid"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
)

// PushPendingCommits publishes all pending local commits in FIFO order to the bound GitHub branch
// using strict expectedHeadOid checks and atomic per-commit durable advancement.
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
		return PushPendingResult{}, &ProviderError{Sentinel: ErrConflict, StatusCode: http.StatusConflict, Code: "github_branch_changed", Message: "Bound branch changed concurrently. Refresh before pushing."}
	}
	pending, err := s.repo.ListGitHubLocalCommits(ctx, projectID, userID, binding.RepoID, binding.Branch, "pending")
	if err != nil {
		return PushPendingResult{}, err
	}
	if len(pending) == 0 {
		return PushPendingResult{}, &ProviderError{Sentinel: ErrInvalidInput, StatusCode: http.StatusBadRequest, Code: "github_no_pending_commits", Message: "No pending local commits to push."}
	}
	if req.ExpectedPendingCount > 0 && req.ExpectedPendingCount != len(pending) {
		return PushPendingResult{}, &ProviderError{Sentinel: ErrConflict, StatusCode: http.StatusConflict, Code: "github_pending_queue_changed", Message: "Pending local commit queue changed concurrently. Refresh before pushing."}
	}
	if req.ExpectedPendingTipID != "" && pending[len(pending)-1].ID != req.ExpectedPendingTipID {
		return PushPendingResult{}, &ProviderError{Sentinel: ErrConflict, StatusCode: http.StatusConflict, Code: "github_pending_queue_changed", Message: "Pending local commit queue changed concurrently. Refresh before pushing."}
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
		return PushPendingResult{}, &ProviderError{Sentinel: ErrConflict, StatusCode: http.StatusConflict, Code: "github_non_empty_remote_confirm_required", Message: "Remote branch is not empty. Confirm pushing over existing remote branch or pull first."}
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

	// Build exact committed baseline from remote head rather than mutable working tree.
	committedTree := make(map[string][]byte)
	if headSHA != "" {
		snap, sErr := s.provider.FetchSnapshot(ctx, tok, binding.Owner, binding.RepoName, headSHA)
		if sErr != nil {
			return PushPendingResult{}, sErr
		}
		for _, f := range snap.Files {
			committedTree[f.Path] = f.Content
		}
	}
	committedManaged := make(map[string]struct{}, len(binding.ManagedPaths))
	for _, mp := range binding.ManagedPaths {
		committedManaged[mp] = struct{}{}
	}

	mode := domain.NormalizeAuthoringMode(p.AuthoringMode)
	currentHead := headSHA
	var lastHTMLURL string
	resolved := make([]LocalCommitSummary, 0, len(pending))
	for _, lc := range pending {
		var files []StagedCommitFile
		if err := json.Unmarshal([]byte(lc.FilesJSON), &files); err != nil {
			return PushPendingResult{}, fmt.Errorf("corrupt local commit %s: %w", lc.ID, err)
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
				return PushPendingResult{}, fmt.Errorf("corrupt local commit %s file %s: %w", lc.ID, f.Path, decErr)
			}
			for _, finding := range ScanContentFindings(f.Path, raw, "outgoing") {
				if finding.Severity == "block" {
					return PushPendingResult{}, &ProviderError{
						Sentinel: ErrPolicyBlocked, StatusCode: http.StatusUnprocessableEntity, Code: "github_secret_blocked",
						Message: fmt.Sprintf("Blocked push: %s (%s at line %d: %s).", finding.Path, finding.Reason, finding.Line, finding.RedactedSnippet),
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

		for _, add := range additions {
			committedTree[add.Path] = add.Content
			committedManaged[add.Path] = struct{}{}
		}
		for _, del := range deletions {
			delete(committedTree, del)
			delete(committedManaged, del)
		}
		managedList := make([]string, 0, len(committedManaged))
		for mp := range committedManaged {
			if _, reason := ValidateExportPath(mp); reason == "" {
				managedList = append(managedList, mp)
			}
		}
		sort.Strings(managedList)
		managedFiles := make(map[string][]byte, len(managedList))
		for _, mp := range managedList {
			if content, ok := committedTree[mp]; ok {
				managedFiles[mp] = content
			}
		}
		var digest string
		if mode == domain.AuthoringModeLowCode {
			digest = ComputeLowCodeCanonicalDigest(managedFiles)
		} else {
			digest = ComputeTreeDigest(managedFiles)
		}

		now := s.now()
		currentHead = res.CommitSHA
		lastHTMLURL = res.HTMLURL
		binding.LastSyncedCommitSHA = res.CommitSHA
		binding.LastSyncedLocalRev = lc.SourceRev
		binding.LastSyncedDigest = digest
		binding.ManagedPaths = managedList
		binding.LastSyncedAt = &now
		binding.Status = "in_sync"
		binding.UpdatedAt = now

		if err := s.repo.MarkCommitPushedAndAdvanceBindingTx(ctx, lc.ID, res.CommitSHA, res.HTMLURL, now, binding); err != nil {
			return PushPendingResult{}, err
		}

		lc.Status = "pushed"
		lc.RemoteCommitSHA = res.CommitSHA
		lc.RemoteHTMLURL = res.HTMLURL
		resolved = append(resolved, summarizeLocalCommit(lc))
	}

	actorID := req.ActorID
	if actorID == "" {
		actorID = userID
	}
	_ = s.repo.RecordGitHubAudit(ctx, &domain.GitHubOperationAudit{
		ID: uuid.NewString(), ProjectID: projectID, UserID: userID, ActorID: actorID,
		CredentialID: req.CredentialID, Operation: "push_pending", RepoID: binding.RepoID,
		Branch: binding.Branch, RemoteHeadBefore: headSHA, RemoteHeadAfter: currentHead,
		Status: "succeeded", Message: fmt.Sprintf("Pushed %d local commit(s)", len(resolved)), CreatedAt: s.now(),
	})

	return PushPendingResult{
		PushedCount: len(resolved), CommitSHA: currentHead, HTMLURL: lastHTMLURL,
		ResolvedCommits: resolved, Binding: *binding,
	}, nil
}

// GetHistory returns bounded GitHub commit history combined with local pending commits.
func (s *Service) GetHistory(ctx context.Context, userID, projectID, branch, scope string, page, perPage int) (HistoryResponse, error) {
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
	if scope != "all" {
		scope = "branch"
	}
	if page <= 0 {
		page = 1
	}
	if perPage <= 0 || perPage > 50 {
		perPage = 25
	}
	out := HistoryResponse{
		Branch:       targetBranch,
		Scope:        scope,
		Page:         page,
		PerPage:      perPage,
		Commits:      []RemoteCommitSummary{},
		RemoteStatus: "ok",
	}

	var pendingSummaries []RemoteCommitSummary
	if page == 1 && (scope == "all" || targetBranch == binding.Branch) {
		pending, pErr := s.repo.ListGitHubLocalCommits(ctx, projectID, userID, binding.RepoID, binding.Branch, "pending")
		if pErr != nil {
			return HistoryResponse{}, pErr
		}
		for i := len(pending) - 1; i >= 0; i-- {
			lc := pending[i]
			var parents []string
			if lc.ParentLocalID != "" {
				parents = []string{lc.ParentLocalID}
			} else if binding.LastSyncedCommitSHA != "" {
				parents = []string{binding.LastSyncedCommitSHA}
			} else if lc.BaseRemoteSHA != "" {
				parents = []string{lc.BaseRemoteSHA}
			}
			short := lc.ID
			if len(short) > 12 {
				short = short[:12]
			}
			pendingSummaries = append(pendingSummaries, RemoteCommitSummary{
				SHA: lc.ID, ShortSHA: short, Message: lc.Message,
				AuthorName: lc.AuthorName, AuthorLogin: lc.AuthorLogin,
				Timestamp: lc.CreatedAt.UTC().Format("2006-01-02T15:04:05Z"),
				Parents: parents, Refs: []string{"local/pending"}, Pending: true, LocalID: lc.ID,
			})
		}
	}

	hp, ok := s.provider.(HistoryProvider)
	if !ok {
		out.Commits = pendingSummaries
		out.RemoteStatus = "unavailable"
		out.RemoteUnavailable = true
		out.RemoteError = "GitHub history provider is not available."
		return out, nil
	}

	if scope == "branch" {
		remoteCommits, hasMore, rErr := hp.ListCommits(ctx, tok, binding.Owner, binding.RepoName, targetBranch, page, perPage)
		if rErr != nil {
			out.Commits = pendingSummaries
			switch {
			case errors.Is(rErr, ErrEmptyRepo), errors.Is(rErr, ErrNotFound):
				out.RemoteStatus = "empty"
			case errors.Is(rErr, ErrForbidden), errors.Is(rErr, ErrUnauthorized):
				out.RemoteStatus = "denied"
				out.RemoteUnavailable = true
				out.RemoteError = rErr.Error()
			default:
				out.RemoteStatus = "unavailable"
				out.RemoteUnavailable = true
				out.RemoteError = rErr.Error()
			}
			return out, nil
		}
		for i := range remoteCommits {
			if i == 0 && page == 1 {
				if targetBranch == binding.Branch {
					remoteCommits[i].Refs = append(remoteCommits[i].Refs, "HEAD", "origin/"+targetBranch)
				} else {
					remoteCommits[i].Refs = append(remoteCommits[i].Refs, "origin/"+targetBranch)
				}
			}
			if remoteCommits[i].SHA == binding.LastSyncedCommitSHA && targetBranch == binding.Branch {
				remoteCommits[i].Refs = append(remoteCommits[i].Refs, "synced")
			}
		}
		out.Commits = append(pendingSummaries, remoteCommits...)
		out.HasMore = hasMore
		out.AncestryTruncated = hasMore
		return out, nil
	}

	// scope == "all": bounded multi-branch merge & deduplication across up to 8 authorized branches.
	branches, bErr := s.provider.ListBranches(ctx, tok, binding.Owner, binding.RepoName, 1, 20)
	if bErr != nil || len(branches) == 0 {
		return s.GetHistory(ctx, userID, projectID, targetBranch, "branch", page, perPage)
	}
	if len(branches) > 8 {
		branches = branches[:8]
	}
	bySHA := make(map[string]RemoteCommitSummary)
	var order []string
	anyHasMore := false
	for _, br := range branches {
		rc, hm, lErr := hp.ListCommits(ctx, tok, binding.Owner, binding.RepoName, br.Name, page, perPage)
		if lErr != nil {
			continue
		}
		if hm {
			anyHasMore = true
		}
		for idx, c := range rc {
			existing, seen := bySHA[c.SHA]
			if !seen {
				if idx == 0 && page == 1 {
					if br.Name == binding.Branch {
						c.Refs = append(c.Refs, "HEAD", "origin/"+br.Name)
					} else {
						c.Refs = append(c.Refs, "origin/"+br.Name)
					}
				}
				if c.SHA == binding.LastSyncedCommitSHA {
					c.Refs = append(c.Refs, "synced")
				}
				bySHA[c.SHA] = c
				order = append(order, c.SHA)
			} else if idx == 0 && page == 1 {
				if br.Name == binding.Branch {
					existing.Refs = append(existing.Refs, "HEAD", "origin/"+br.Name)
				} else {
					existing.Refs = append(existing.Refs, "origin/"+br.Name)
				}
				bySHA[c.SHA] = existing
			}
		}
	}
	merged := make([]RemoteCommitSummary, 0, len(order))
	for _, sha := range order {
		merged = append(merged, bySHA[sha])
	}
	sort.SliceStable(merged, func(i, j int) bool {
		return merged[i].Timestamp > merged[j].Timestamp
	})
	out.Commits = append(pendingSummaries, merged...)
	out.HasMore = anyHasMore
	out.AncestryTruncated = anyHasMore
	return out, nil
}

// GetCommitDetail returns commit metadata and changed file inventory (without eager full patches).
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
		if lc.RepoID != binding.RepoID || lc.Branch != binding.Branch {
			return RemoteCommitDetail{}, ErrForbidden
		}
		var files []StagedCommitFile
		if uErr := json.Unmarshal([]byte(lc.FilesJSON), &files); uErr != nil {
			return RemoteCommitDetail{}, uErr
		}
		detailFiles := make([]RemoteCommitFile, 0, len(files))
		for _, f := range files {
			status := f.ChangeKind
			if status == "deleted" {
				status = "removed"
			}
			detailFiles = append(detailFiles, RemoteCommitFile{
				Path: f.Path, Status: status, Binary: f.Binary, HasPatch: !f.Binary,
			})
		}
		var parents []string
		if lc.ParentLocalID != "" {
			parents = []string{lc.ParentLocalID}
		} else if lc.BaseRemoteSHA != "" {
			parents = []string{lc.BaseRemoteSHA}
		}
		return RemoteCommitDetail{
			SHA: lc.ID, ShortSHA: lc.ID, Message: lc.Message,
			AuthorName: lc.AuthorName, AuthorLogin: lc.AuthorLogin,
			Timestamp: lc.CreatedAt.UTC().Format("2006-01-02T15:04:05Z"),
			Parents: parents, Pending: lc.Status == "pending", Files: detailFiles,
		}, nil
	}

	hp, ok := s.provider.(HistoryProvider)
	if !ok {
		return RemoteCommitDetail{}, &ProviderError{Sentinel: ErrUnconfigured, StatusCode: http.StatusNotImplemented, Code: "github_history_unsupported", Message: "Commit detail lookup is not available."}
	}
	detail, err := hp.GetCommitDetail(ctx, tok, binding.Owner, binding.RepoName, trimmed)
	if err != nil {
		return RemoteCommitDetail{}, err
	}
	for i := range detail.Files {
		detail.Files[i].HasPatch = detail.Files[i].Patch != ""
		detail.Files[i].Patch = ""
	}
	return detail, nil
}

// GetCommitFileDiff returns a single file's patch/diff on demand for a local_* or remote commit.
func (s *Service) GetCommitFileDiff(ctx context.Context, userID, projectID, sha, filePath string) (CommitFileDiffResponse, error) {
	ctx, cancel := s.trackUserContext(ctx, userID)
	defer cancel()

	_, binding, tok, _, _, err := s.loadAuthorizedBoundProject(ctx, userID, projectID)
	if err != nil {
		return CommitFileDiffResponse{}, err
	}
	trimmedSHA := strings.TrimSpace(sha)
	trimmedPath := strings.TrimSpace(filePath)
	if trimmedSHA == "" || trimmedPath == "" {
		return CommitFileDiffResponse{}, ErrInvalidInput
	}

	if strings.HasPrefix(trimmedSHA, "local_") {
		lc, lErr := s.repo.GetGitHubLocalCommit(ctx, projectID, userID, trimmedSHA)
		if lErr != nil {
			return CommitFileDiffResponse{}, lErr
		}
		if lc.RepoID != binding.RepoID || lc.Branch != binding.Branch {
			return CommitFileDiffResponse{}, ErrForbidden
		}
		var files []StagedCommitFile
		if uErr := json.Unmarshal([]byte(lc.FilesJSON), &files); uErr != nil {
			return CommitFileDiffResponse{}, uErr
		}
		for _, f := range files {
			if f.Path != trimmedPath {
				continue
			}
			status := f.ChangeKind
			if status == "deleted" {
				status = "removed"
			}
			if f.Binary {
				return CommitFileDiffResponse{SHA: trimmedSHA, Path: f.Path, Status: status, Binary: true}, nil
			}
			if f.ChangeKind == "deleted" {
				return CommitFileDiffResponse{SHA: trimmedSHA, Path: f.Path, Status: "removed", Patch: "--- a/" + f.Path + "\n+++ /dev/null\n(file deleted)"}, nil
			}
			raw, dErr := base64.StdEncoding.DecodeString(f.ContentB64)
			if dErr != nil {
				return CommitFileDiffResponse{}, dErr
			}
			lines := strings.Split(string(raw), "\n")
			var b strings.Builder
			b.WriteString(fmt.Sprintf("@@ -0,0 +1,%d @@\n", len(lines)))
			for _, ln := range lines {
				b.WriteString("+" + ln + "\n")
			}
			patch := b.String()
			truncated := false
			if len(patch) > 64*1024 {
				patch = patch[:64*1024]
				truncated = true
			}
			return CommitFileDiffResponse{SHA: trimmedSHA, Path: f.Path, Status: status, Additions: len(lines), Truncated: truncated, Patch: patch}, nil
		}
		return CommitFileDiffResponse{}, ErrNotFound
	}

	hp, ok := s.provider.(HistoryProvider)
	if !ok {
		return CommitFileDiffResponse{}, &ProviderError{Sentinel: ErrUnconfigured, StatusCode: http.StatusNotImplemented, Code: "github_history_unsupported", Message: "Commit file diff lookup is not available."}
	}
	detail, err := hp.GetCommitDetail(ctx, tok, binding.Owner, binding.RepoName, trimmedSHA)
	if err != nil {
		return CommitFileDiffResponse{}, err
	}
	for _, f := range detail.Files {
		if f.Path != trimmedPath {
			continue
		}
		return CommitFileDiffResponse{
			SHA:       trimmedSHA,
			Path:      f.Path,
			Status:    f.Status,
			Additions: f.Additions,
			Deletions: f.Deletions,
			Binary:    f.Binary,
			Truncated: strings.Contains(f.Patch, "(patch truncated)"),
			Patch:     f.Patch,
		}, nil
	}
	return CommitFileDiffResponse{}, ErrNotFound
}
