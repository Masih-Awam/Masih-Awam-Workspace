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

// PushPendingCommits pushes all pending local commits in FIFO order to the bound GitHub branch
// using strict expectedHeadOid checks, pre-write operation identity, and atomic durable advancement.
func (s *Service) PushPendingCommits(ctx context.Context, userID, projectID string, req PushPendingRequest) (PushPendingResult, error) {
	ctx, cancel := s.trackUserContext(ctx, userID)
	defer cancel()
	unlock := s.lockProject(projectID)
	defer unlock()

	if err := s.ensureNoSyncRecoveryRequired(projectID); err != nil {
		return PushPendingResult{}, err
	}
	p, binding, tok, ghUID, instID, err := s.loadAuthorizedBoundProject(ctx, userID, projectID)
	if err != nil {
		return PushPendingResult{}, err
	}
	if err := validateTargetIdentity(binding, ghUID, instID, req.ExpectedRepoID, req.ExpectedBranch, req.ExpectedGitHubUserID, req.ExpectedInstallationID); err != nil {
		return PushPendingResult{}, err
	}
	pending, err := s.repo.ListUnresolvedGitHubLocalCommits(ctx, projectID, userID, binding.RepoID, binding.Branch)
	if err != nil {
		return PushPendingResult{}, err
	}
	if len(pending) == 0 {
		return PushPendingResult{}, &ProviderError{Sentinel: ErrInvalidInput, StatusCode: http.StatusBadRequest, Code: "github_no_pending_commits", Message: "No pending local commits to push."}
	}
	if req.ExpectedPendingCount <= 0 || strings.TrimSpace(req.ExpectedPendingTipID) == "" {
		return PushPendingResult{}, &ProviderError{Sentinel: ErrInvalidInput, StatusCode: http.StatusBadRequest, Code: "github_missing_pending_guard", Message: "Expected pending commit count and tip ID are required."}
	}
	if req.ExpectedPendingCount != len(pending) || pending[len(pending)-1].ID != req.ExpectedPendingTipID {
		return PushPendingResult{}, &ProviderError{Sentinel: ErrConflict, StatusCode: http.StatusConflict, Code: "github_pending_queue_changed", Message: "Pending local commit queue changed concurrently. Refresh before pushing."}
	}
	if !req.ExpectEmptyRemote && strings.TrimSpace(req.ExpectedRemoteHead) == "" {
		return PushPendingResult{}, &ProviderError{Sentinel: ErrInvalidInput, StatusCode: http.StatusBadRequest, Code: "github_missing_remote_head_guard", Message: "Expected remote head SHA is required when remote is non-empty."}
	}

	if _, vErr := validatePendingLedgerChain(pending, func(id string) (*domain.GitHubLocalCommit, error) {
		return s.repo.GetGitHubLocalCommit(ctx, projectID, userID, id)
	}); vErr != nil {
		return PushPendingResult{}, vErr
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

	inRecovery := pending[0].Status == "pushing" || pending[0].Status == "recovery_required"
	if !inRecovery && binding.LastSyncedCommitSHA != "" && headSHA != binding.LastSyncedCommitSHA {
		return PushPendingResult{}, &ProviderError{Sentinel: ErrConflict, StatusCode: http.StatusConflict, Code: "github_remote_head_conflict", Message: "Remote branch has new commits not yet pulled locally."}
	}
	if !inRecovery {
		expectedBaseSHA := pending[0].BaseRemoteSHA
		if pending[0].ParentLocalID != "" {
			prev, pErr := s.repo.GetGitHubLocalCommit(ctx, projectID, userID, pending[0].ParentLocalID)
			if pErr != nil || prev.Status != "pushed" || prev.RemoteCommitSHA == "" {
				return PushPendingResult{}, &ProviderError{
					Sentinel: ErrConflict, StatusCode: http.StatusConflict, Code: "github_corrupt_ledger_chain",
					Message: fmt.Sprintf("Pending commit %s references unpushed parent %q.", pending[0].ID, pending[0].ParentLocalID),
				}
			}
			expectedBaseSHA = prev.RemoteCommitSHA
		}
		if expectedBaseSHA != "" && expectedBaseSHA != headSHA {
			return PushPendingResult{}, &ProviderError{Sentinel: ErrConflict, StatusCode: http.StatusConflict, Code: "github_remote_head_conflict", Message: "Remote branch head changed since local commit was created. Pull or refresh before pushing."}
		}
	}
	if !isEmpty && binding.LastSyncedCommitSHA == "" && !inRecovery {
		return PushPendingResult{}, &ProviderError{Sentinel: ErrConflict, StatusCode: http.StatusConflict, Code: "github_remote_not_empty", Message: "Remote branch is not empty and was not synced before local commits. Pull first before pushing."}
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

	// Build exact committed baseline from remote head (or PushBaseRemoteSHA during recovery).
	baselineSHA := headSHA
	if inRecovery && pending[0].PushBaseRemoteSHA != "" {
		baselineSHA = pending[0].PushBaseRemoteSHA
	} else if inRecovery && pending[0].PushBaseRemoteSHA == "" {
		baselineSHA = ""
	}
	committedTree := make(map[string][]byte)
	if baselineSHA != "" {
		snap, sErr := s.provider.FetchSnapshot(ctx, tok, binding.Owner, binding.RepoName, baselineSHA)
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

	for idx, lc := range pending {
		var files []StagedCommitFile
		if err := json.Unmarshal([]byte(lc.FilesJSON), &files); err != nil {
			return PushPendingResult{}, fmt.Errorf("corrupt local commit %s: %w", lc.ID, err)
		}

		// Handle interrupted push recovery on the head of the queue.
		if idx == 0 && (lc.Status == "pushing" || lc.Status == "recovery_required") {
			reconciledHTMLURL, recErr := s.reconcileInterruptedPush(ctx, tok, binding, lc, headSHA, files, committedTree)
			if recErr != nil {
				return PushPendingResult{}, recErr
			}
			for _, f := range files {
				if f.ChangeKind == "deleted" {
					delete(committedTree, f.Path)
					delete(committedManaged, f.Path)
				} else {
					raw, _ := base64.StdEncoding.DecodeString(f.ContentB64)
					committedTree[f.Path] = raw
					committedManaged[f.Path] = struct{}{}
				}
			}
			now := s.now()
			s.advanceBindingFromTree(binding, mode, committedTree, committedManaged, headSHA, lc.SourceRev, now)
			if txErr := s.repo.MarkCommitPushedAndAdvanceBindingTx(ctx, lc.ID, headSHA, reconciledHTMLURL, now, binding); txErr != nil {
				_ = s.repo.MarkGitHubLocalCommitRecoveryRequired(ctx, lc.ID, headSHA, txErr.Error())
				return PushPendingResult{}, &ProviderError{
					Sentinel: ErrConflict, StatusCode: http.StatusConflict, Code: "github_push_recovery_required",
					Message: "Push succeeded remotely but local ledger update failed. Retry push to reconcile.",
				}
			}
			currentHead = headSHA
			lastHTMLURL = reconciledHTMLURL
			lc.Status = "pushed"
			lc.RemoteCommitSHA = headSHA
			lc.RemoteHTMLURL = reconciledHTMLURL
			resolved = append(resolved, summarizeLocalCommit(lc))
			continue
		}

		additions := make([]CommitFileChange, 0, len(files))
		deletions := make([]string, 0)
		for _, f := range files {
			if f.ChangeKind == "deleted" {
				deletions = append(deletions, f.Path)
				continue
			}
			raw, decErr := base64.StdEncoding.DecodeString(f.ContentB64)
			if decErr != nil {
				return PushPendingResult{}, fmt.Errorf("corrupt local commit %s file %s: %w", lc.ID, f.Path, decErr)
			}
			additions = append(additions, CommitFileChange{Path: f.Path, Content: raw})
		}

		pushOpID := uuid.NewString()
		if pErr := s.repo.MarkGitHubLocalCommitPushing(ctx, lc.ID, pushOpID, currentHead); pErr != nil {
			return PushPendingResult{}, pErr
		}

		res, cErr := s.provider.CommitOnBranch(ctx, tok, binding.Owner, binding.RepoName, binding.Branch, currentHead, lc.Message, additions, deletions)
		if cErr != nil {
			if isDeterministicPreWriteError(cErr) {
				_ = s.repo.MarkGitHubLocalCommitPendingWithError(ctx, lc.ID, cErr.Error())
				return PushPendingResult{}, cErr
			}
			_ = s.repo.MarkGitHubLocalCommitRecoveryRequired(ctx, lc.ID, "", cErr.Error())
			return PushPendingResult{}, &ProviderError{
				Sentinel: ErrConflict, StatusCode: http.StatusConflict, Code: "github_push_recovery_required",
				Message: fmt.Sprintf("Push status is ambiguous after remote write error (%v). Local snapshots are preserved; refresh and retry push to reconcile.", cErr),
			}
		}

		for _, add := range additions {
			committedTree[add.Path] = add.Content
			committedManaged[add.Path] = struct{}{}
		}
		for _, del := range deletions {
			delete(committedTree, del)
			delete(committedManaged, del)
		}
		now := s.now()
		s.advanceBindingFromTree(binding, mode, committedTree, committedManaged, res.CommitSHA, lc.SourceRev, now)

		if err := s.repo.MarkCommitPushedAndAdvanceBindingTx(ctx, lc.ID, res.CommitSHA, res.HTMLURL, now, binding); err != nil {
			_ = s.repo.MarkGitHubLocalCommitRecoveryRequired(ctx, lc.ID, res.CommitSHA, err.Error())
			return PushPendingResult{}, &ProviderError{
				Sentinel: ErrConflict, StatusCode: http.StatusConflict, Code: "github_push_recovery_required",
				Message: fmt.Sprintf("Remote commit %s succeeded, but local persistence failed. Local snapshots are preserved; retry push to reconcile.", res.CommitSHA),
			}
		}
		currentHead = res.CommitSHA
		lastHTMLURL = res.HTMLURL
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
func (s *Service) GetHistory(ctx context.Context, userID, projectID, branch, scope string, page, perPage int, pinnedRefs ...map[string]string) (HistoryResponse, error) {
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
	var refPins map[string]string
	if len(pinnedRefs) > 0 && pinnedRefs[0] != nil {
		refPins = pinnedRefs[0]
	}
	out := HistoryResponse{
		Branch:       targetBranch,
		Scope:        scope,
		Page:         page,
		PerPage:      perPage,
		Commits:      []RemoteCommitSummary{},
		RemoteStatus: "ok",
	}

	resolveLocalParents := func(lc domain.GitHubLocalCommit) []string {
		if lc.ParentLocalID != "" {
			if prev, gErr := s.repo.GetGitHubLocalCommit(ctx, projectID, userID, lc.ParentLocalID); gErr == nil && prev.Status == "pushed" && prev.RemoteCommitSHA != "" {
				return []string{prev.RemoteCommitSHA}
			}
			return []string{lc.ParentLocalID}
		}
		if binding.LastSyncedCommitSHA != "" {
			return []string{binding.LastSyncedCommitSHA}
		}
		if lc.BaseRemoteSHA != "" {
			return []string{lc.BaseRemoteSHA}
		}
		return nil
	}

	var pendingSummaries []RemoteCommitSummary
	if page == 1 && (scope == "all" || targetBranch == binding.Branch) {
		pending, pErr := s.repo.ListUnresolvedGitHubLocalCommits(ctx, projectID, userID, binding.RepoID, binding.Branch)
		if pErr != nil {
			return HistoryResponse{}, pErr
		}
		for i := len(pending) - 1; i >= 0; i-- {
			lc := pending[i]
			short := lc.ID
			if len(short) > 12 {
				short = short[:12]
			}
			refs := []string{"local/" + lc.Status}
			if lc.Status == "pending" {
				refs = []string{"local/pending"}
			}
			pendingSummaries = append(pendingSummaries, RemoteCommitSummary{
				SHA: lc.ID, ShortSHA: short, Message: lc.Message,
				AuthorName: lc.AuthorName, AuthorLogin: lc.AuthorLogin,
				Timestamp: lc.CreatedAt.UTC().Format("2006-01-02T15:04:05Z"),
				Parents:   resolveLocalParents(lc), Refs: refs, Pending: true, LocalID: lc.ID,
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
		shaRef := targetBranch
		if pin := strings.TrimSpace(refPins[targetBranch]); pin != "" {
			shaRef = pin
		}
		remoteCommits, hasMore, rErr := hp.ListCommits(ctx, tok, binding.Owner, binding.RepoName, shaRef, page, perPage)
		if rErr != nil {
			out.Commits = pendingSummaries
			switch {
			case errors.Is(rErr, ErrEmptyRepo):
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
		if page == 1 && len(remoteCommits) > 0 {
			out.PinnedRefs = map[string]string{targetBranch: remoteCommits[0].SHA}
		}
		out.Commits = append(pendingSummaries, topoSortCommits(remoteCommits)...)
		out.HasMore = hasMore
		out.AncestryTruncated = hasMore
		return out, nil
	}

	// scope == "all": bounded multi-branch merge & topological sort across up to 8 authorized branches.
	branches, bErr := s.provider.ListBranches(ctx, tok, binding.Owner, binding.RepoName, 1, 20)
	if bErr != nil {
		if errors.Is(bErr, ErrEmptyRepo) {
			out.Commits = pendingSummaries
			out.RemoteStatus = "empty"
			return out, nil
		}
		out.Commits = pendingSummaries
		out.RemoteStatus = "unavailable"
		out.RemoteUnavailable = true
		out.RemoteError = bErr.Error()
		return out, nil
	}
	if len(branches) == 0 {
		out.Commits = pendingSummaries
		out.RemoteStatus = "empty"
		return out, nil
	}
	sort.SliceStable(branches, func(i, j int) bool {
		if branches[i].Name == binding.Branch {
			return true
		}
		if branches[j].Name == binding.Branch {
			return false
		}
		return branches[i].Name < branches[j].Name
	})
	out.TotalBranches = len(branches)
	if len(branches) > 8 {
		for _, ob := range branches[8:] {
			out.OmittedBranches = append(out.OmittedBranches, ob.Name)
		}
		branches = branches[:8]
	}

	bySHA := make(map[string]RemoteCommitSummary)
	var order []string
	anyHasMore := false
	nextPins := make(map[string]string, len(branches))
	for _, br := range branches {
		shaRef := br.Name
		if pin := strings.TrimSpace(refPins[br.Name]); pin != "" {
			shaRef = pin
		} else if br.CommitSHA != "" {
			shaRef = br.CommitSHA
		}
		rc, hm, lErr := hp.ListCommits(ctx, tok, binding.Owner, binding.RepoName, shaRef, page, perPage)
		if lErr != nil {
			out.FailedBranches = append(out.FailedBranches, br.Name)
			continue
		}
		out.IncludedBranches = append(out.IncludedBranches, br.Name)
		if shaRef != br.Name {
			nextPins[br.Name] = shaRef
		} else if len(rc) > 0 {
			nextPins[br.Name] = rc[0].SHA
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
	if len(out.IncludedBranches) == 0 && len(out.FailedBranches) > 0 {
		out.Commits = pendingSummaries
		out.RemoteStatus = "unavailable"
		out.RemoteUnavailable = true
		out.RemoteError = fmt.Sprintf("Failed to load history for branch(es): %s", strings.Join(out.FailedBranches, ", "))
		return out, nil
	}
	merged := make([]RemoteCommitSummary, 0, len(order))
	for _, sha := range order {
		merged = append(merged, bySHA[sha])
	}
	out.PinnedRefs = nextPins
	out.Commits = append(pendingSummaries, topoSortCommits(merged)...)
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
			if prev, gErr := s.repo.GetGitHubLocalCommit(ctx, projectID, userID, lc.ParentLocalID); gErr == nil && prev.Status == "pushed" && prev.RemoteCommitSHA != "" {
				parents = []string{prev.RemoteCommitSHA}
			} else {
				parents = []string{lc.ParentLocalID}
			}
		} else if lc.BaseRemoteSHA != "" {
			parents = []string{lc.BaseRemoteSHA}
		}
		return RemoteCommitDetail{
			SHA: lc.ID, ShortSHA: lc.ID, Message: lc.Message,
			AuthorName: lc.AuthorName, AuthorLogin: lc.AuthorLogin,
			Timestamp: lc.CreatedAt.UTC().Format("2006-01-02T15:04:05Z"),
			Parents:   parents, Pending: lc.Status != "pushed", Files: detailFiles,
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
			oldBytes, parentFound, parentUnavailable := s.resolveLocalCommitParentFile(ctx, tok, binding, userID, projectID, lc, f.Path)
			if parentUnavailable {
				return CommitFileDiffResponse{
					SHA:             trimmedSHA,
					Path:            f.Path,
					Status:          status,
					DiffUnavailable: true,
					Note:            "Parent revision content unavailable for exact diff.",
				}, nil
			}
			var newBytes []byte
			if f.ChangeKind != "deleted" {
				raw, dErr := base64.StdEncoding.DecodeString(f.ContentB64)
				if dErr != nil {
					return CommitFileDiffResponse{}, dErr
				}
				newBytes = raw
			}
			if !parentFound && f.ChangeKind == "modified" {
				return CommitFileDiffResponse{
					SHA:             trimmedSHA,
					Path:            f.Path,
					Status:          status,
					DiffUnavailable: true,
					Note:            "Parent revision content unavailable for exact diff.",
				}, nil
			}
			patch, additions, deletions, truncated := buildUnifiedDiff(f.Path, oldBytes, newBytes)
			return CommitFileDiffResponse{
				SHA:       trimmedSHA,
				Path:      f.Path,
				Status:    status,
				Additions: additions,
				Deletions: deletions,
				Truncated: truncated,
				Patch:     patch,
			}, nil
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
			Note:      "Loaded from GitHub commit detail payload (GitHub REST API returns commit-wide file patches).",
			Patch:     f.Patch,
		}, nil
	}
	return CommitFileDiffResponse{}, ErrNotFound
}

func (s *Service) resolveLocalCommitParentFile(
	ctx context.Context,
	tok string,
	binding *domain.GitHubProjectBinding,
	userID, projectID string,
	lc *domain.GitHubLocalCommit,
	targetPath string,
) (oldBytes []byte, found bool, unavailable bool) {
	// Walk backward through local parent chain first.
	curParentID := lc.ParentLocalID
	baseRemoteSHA := lc.BaseRemoteSHA
	for steps := 0; curParentID != "" && steps < MaxPendingCommits; steps++ {
		prev, err := s.repo.GetGitHubLocalCommit(ctx, projectID, userID, curParentID)
		if err != nil {
			return nil, false, true
		}
		var prevFiles []StagedCommitFile
		if uErr := json.Unmarshal([]byte(prev.FilesJSON), &prevFiles); uErr != nil {
			return nil, false, true
		}
		for _, pf := range prevFiles {
			if pf.Path != targetPath {
				continue
			}
			if pf.ChangeKind == "deleted" {
				return nil, false, false
			}
			raw, dErr := base64.StdEncoding.DecodeString(pf.ContentB64)
			if dErr != nil {
				return nil, false, true
			}
			return raw, true, false
		}
		if prev.Status == "pushed" && prev.RemoteCommitSHA != "" {
			baseRemoteSHA = prev.RemoteCommitSHA
			break
		}
		curParentID = prev.ParentLocalID
		if prev.BaseRemoteSHA != "" {
			baseRemoteSHA = prev.BaseRemoteSHA
		}
	}
	if baseRemoteSHA == "" {
		return nil, false, false
	}
	if tp, ok := s.provider.(TreeMetadataProvider); ok {
		treeSnap, tErr := tp.FetchTreeEntries(ctx, tok, binding.Owner, binding.RepoName, baseRemoteSHA)
		if tErr != nil {
			return nil, false, true
		}
		meta, exists := treeSnap.Entries[targetPath]
		if !exists {
			return nil, false, false
		}
		blob, bErr := tp.FetchBlob(ctx, tok, binding.Owner, binding.RepoName, meta.SHA)
		if bErr != nil {
			return nil, false, true
		}
		return blob, true, false
	}
	snap, sErr := s.provider.FetchSnapshot(ctx, tok, binding.Owner, binding.RepoName, baseRemoteSHA)
	if sErr != nil {
		return nil, false, true
	}
	for _, rf := range snap.Files {
		if rf.Path == targetPath {
			return rf.Content, true, false
		}
	}
	return nil, false, false
}
