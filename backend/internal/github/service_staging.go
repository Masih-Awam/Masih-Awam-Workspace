package github

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"github.com/google/uuid"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
)

// StagedCommitFile is the immutable snapshot entry stored inside GitHubLocalCommit.FilesJSON.
type StagedCommitFile struct {
	Path          string `json:"path"`
	ChangeKind    string `json:"changeKind"` // "added" | "modified" | "deleted"
	ContentB64    string `json:"contentB64,omitempty"`
	ContentSHA256 string `json:"contentSha256,omitempty"`
	SizeBytes     int64  `json:"sizeBytes"`
	Binary        bool   `json:"binary,omitempty"`
}

// LocalCommitSummary is the non-secret summary returned in ProjectStatusDTO.
type LocalCommitSummary struct {
	ID              string `json:"id"`
	Seq             int64  `json:"seq"`
	ParentLocalID   string `json:"parentLocalId,omitempty"`
	BaseRemoteSHA   string `json:"baseRemoteSha,omitempty"`
	Message         string `json:"message"`
	AuthorName      string `json:"authorName"`
	AuthorLogin     string `json:"authorLogin"`
	FileCount       int    `json:"fileCount"`
	ContentDigest   string `json:"contentDigest"`
	Status          string `json:"status"`
	RemoteCommitSHA string `json:"remoteCommitSha,omitempty"`
	RemoteHTMLURL   string `json:"remoteHtmlUrl,omitempty"`
	LastError       string `json:"lastError,omitempty"`
	CreatedAt       string `json:"createdAt"`
}

// StageRequest stages specific paths or all unstaged changes into durable storage.
type StageRequest struct {
	Paths    []string `json:"paths,omitempty"`
	StageAll bool     `json:"stageAll,omitempty"`
}

// LocalCommitRequest creates a durable local commit from staged entries without writing to GitHub.
type LocalCommitRequest struct {
	Message          string `json:"message"`
	ExpectedDigest   string `json:"expectedStagedDigest,omitempty"`
	ConfirmDeletions bool   `json:"confirmDeletions,omitempty"`
	ConfirmSensitive bool   `json:"confirmSensitive,omitempty"`
}

// PushPendingRequest pushes all pending local commits in FIFO order to the bound GitHub branch.
type PushPendingRequest struct {
	ExpectedRemoteHead  string              `json:"expectedRemoteHead"`
	ExpectEmptyRemote   bool                `json:"expectEmptyRemote,omitempty"`
	ExpectedRepoID      int64               `json:"expectedRepoId,omitempty"`
	ExpectedBranch      string              `json:"expectedBranch,omitempty"`
	AllowNonEmptyRemote bool                `json:"allowNonEmptyRemote,omitempty"`
	ActorID             string              `json:"-"`
	CredentialID        string              `json:"-"`
	Authorize           AuthorizeTargetFunc `json:"-"`
}

// PushPendingResult reports the pushed commit count and resolved remote head SHA.
type PushPendingResult struct {
	PushedCount     int                         `json:"pushedCount"`
	CommitSHA       string                      `json:"commitSha"`
	HTMLURL         string                      `json:"htmlUrl,omitempty"`
	ResolvedCommits []LocalCommitSummary        `json:"resolvedCommits,omitempty"`
	Binding         domain.GitHubProjectBinding `json:"binding"`
}

func summarizeLocalCommit(c domain.GitHubLocalCommit) LocalCommitSummary {
	return LocalCommitSummary{
		ID:              c.ID,
		Seq:             c.Seq,
		ParentLocalID:   c.ParentLocalID,
		BaseRemoteSHA:   c.BaseRemoteSHA,
		Message:         c.Message,
		AuthorName:      c.AuthorName,
		AuthorLogin:     c.AuthorLogin,
		FileCount:       c.FileCount,
		ContentDigest:   c.ContentDigest,
		Status:          c.Status,
		RemoteCommitSHA: c.RemoteCommitSHA,
		RemoteHTMLURL:   c.RemoteHTMLURL,
		LastError:       c.LastError,
		CreatedAt:       c.CreatedAt.UTC().Format("2006-01-02T15:04:05Z"),
	}
}

func computeStagedDigest(entries []domain.GitHubStagedEntry) string {
	h := sha256.New()
	sorted := append([]domain.GitHubStagedEntry(nil), entries...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Path < sorted[j].Path })
	for _, e := range sorted {
		h.Write([]byte(e.Path))
		h.Write([]byte{0})
		h.Write([]byte(e.ChangeKind))
		h.Write([]byte{0})
		h.Write([]byte(e.ContentSHA256))
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))
}

func applyPendingAndStagedToBaseline(
	baseline map[string][]byte,
	pending []domain.GitHubLocalCommit,
	staged []domain.GitHubStagedEntry,
) (headTree map[string][]byte, stagedTree map[string][]byte) {
	headTree = make(map[string][]byte, len(baseline))
	for k, v := range baseline {
		headTree[k] = v
	}
	for _, lc := range pending {
		var files []StagedCommitFile
		if err := json.Unmarshal([]byte(lc.FilesJSON), &files); err != nil {
			continue
		}
		for _, f := range files {
			if f.ChangeKind == "deleted" {
				delete(headTree, f.Path)
				continue
			}
			raw, err := base64.StdEncoding.DecodeString(f.ContentB64)
			if err != nil {
				continue
			}
			headTree[f.Path] = raw
		}
	}
	stagedTree = make(map[string][]byte, len(headTree))
	for k, v := range headTree {
		stagedTree[k] = v
	}
	for _, st := range staged {
		if st.ChangeKind == "deleted" {
			delete(stagedTree, st.Path)
			continue
		}
		raw, err := base64.StdEncoding.DecodeString(st.ContentB64)
		if err != nil {
			continue
		}
		stagedTree[st.Path] = raw
	}
	return headTree, stagedTree
}

// StagePaths persists exact file bytes or deletions into durable GitHubStagedEntry rows.
func (s *Service) StagePaths(ctx context.Context, userID, projectID string, req StageRequest) (ProjectStatusDTO, error) {
	ctx, cancel := s.trackUserContext(ctx, userID)
	defer cancel()
	unlock := s.lockProject(projectID)
	defer unlock()

	p, binding, tok, _, _, err := s.loadAuthorizedBoundProject(ctx, userID, projectID)
	if err != nil {
		return ProjectStatusDTO{}, err
	}
	localFiles, localRev, _, _, err := s.loadLocalPortableTree(ctx, p, binding.IncludeGenerated)
	if err != nil {
		return ProjectStatusDTO{}, err
	}

	remoteFiles := make(map[string][]byte)
	headSHA, hErr := s.provider.GetBranchHead(ctx, tok, binding.Owner, binding.RepoName, binding.Branch)
	if hErr != nil && !errors.Is(hErr, ErrEmptyRepo) {
		return ProjectStatusDTO{}, hErr
	}
	if headSHA != "" {
		snap, sErr := s.provider.FetchSnapshot(ctx, tok, binding.Owner, binding.RepoName, headSHA)
		if sErr != nil {
			return ProjectStatusDTO{}, sErr
		}
		for _, f := range snap.Files {
			remoteFiles[f.Path] = f.Content
		}
	}

	pending, err := s.repo.ListGitHubLocalCommits(ctx, projectID, userID, binding.RepoID, binding.Branch, "pending")
	if err != nil {
		return ProjectStatusDTO{}, err
	}
	existingStaged, err := s.repo.ListGitHubStagedEntries(ctx, projectID, userID, binding.RepoID, binding.Branch)
	if err != nil {
		return ProjectStatusDTO{}, err
	}
	_, stagedTree := applyPendingAndStagedToBaseline(remoteFiles, pending, existingStaged)
	unstaged := computeDiffs(localFiles, stagedTree, binding.ManagedPaths)

	var targets []DiffEntry
	if req.StageAll {
		targets = unstaged
	} else {
		if len(req.Paths) == 0 {
			return ProjectStatusDTO{}, &ProviderError{
				Sentinel:   ErrInvalidInput,
				StatusCode: http.StatusBadRequest,
				Code:       "github_empty_path_selection",
				Message:    "Select at least one path to stage.",
			}
		}
		selected := make(map[string]struct{}, len(req.Paths))
		for _, rawPath := range req.Paths {
			clean, reason := ValidateExportPath(rawPath)
			if clean == "" || reason != "" {
				return ProjectStatusDTO{}, &ProviderError{
					Sentinel:   ErrInvalidInput,
					StatusCode: http.StatusBadRequest,
					Code:       "github_invalid_selected_path",
					Message:    fmt.Sprintf("Path %q is invalid or blocked by export policy.", rawPath),
				}
			}
			selected[clean] = struct{}{}
		}
		if domain.NormalizeAuthoringMode(p.AuthoringMode) == domain.AuthoringModeLowCode {
			for _, u := range unstaged {
				if _, ok := selected[u.Path]; !ok {
					return ProjectStatusDTO{}, &ProviderError{
						Sentinel:   ErrPolicyBlocked,
						StatusCode: http.StatusUnprocessableEntity,
						Code:       "github_partial_lowcode_bundle_denied",
						Message:    "Low-Code bundles (mawam-workspace.json, model.yaml, layout.json, assets) must be staged together.",
					}
				}
			}
		}
		for _, u := range unstaged {
			if _, ok := selected[u.Path]; ok {
				targets = append(targets, u)
			}
		}
	}

	now := s.now()
	for _, t := range targets {
		if _, reason := ValidateExportPath(t.Path); reason != "" {
			return ProjectStatusDTO{}, &ProviderError{
				Sentinel:   ErrPolicyBlocked,
				StatusCode: http.StatusUnprocessableEntity,
				Code:       "github_policy_blocked",
				Message:    fmt.Sprintf("%s: %s", t.Path, reason),
			}
		}
		entry := &domain.GitHubStagedEntry{
			ID:         uuid.NewString(),
			ProjectID:  projectID,
			UserID:     userID,
			RepoID:     binding.RepoID,
			Branch:     binding.Branch,
			Path:       t.Path,
			ChangeKind: t.Status,
			SourceRev:  localRev,
			StagedAt:   now,
			UpdatedAt:  now,
		}
		if t.Status != "deleted" {
			raw, ok := localFiles[t.Path]
			if !ok {
				continue
			}
			sum := sha256.Sum256(raw)
			entry.ContentB64 = base64.StdEncoding.EncodeToString(raw)
			entry.ContentSHA256 = hex.EncodeToString(sum[:])
			entry.SizeBytes = int64(len(raw))
			entry.Binary = isBinaryBytes(raw)
		}
		if err := s.repo.UpsertGitHubStagedEntry(ctx, entry); err != nil {
			return ProjectStatusDTO{}, err
		}
	}
	return s.ProjectStatus(ctx, userID, projectID)
}

// UnstagePaths removes staged entries for specific paths or all staged entries.
func (s *Service) UnstagePaths(ctx context.Context, userID, projectID string, req StageRequest) (ProjectStatusDTO, error) {
	ctx, cancel := s.trackUserContext(ctx, userID)
	defer cancel()
	unlock := s.lockProject(projectID)
	defer unlock()

	p, binding, _, _, _, err := s.loadAuthorizedBoundProject(ctx, userID, projectID)
	if err != nil {
		return ProjectStatusDTO{}, err
	}
	if req.StageAll {
		if err := s.repo.ClearGitHubStagedEntries(ctx, projectID, userID, binding.RepoID, binding.Branch); err != nil {
			return ProjectStatusDTO{}, err
		}
		return s.ProjectStatus(ctx, userID, projectID)
	}
	if len(req.Paths) == 0 {
		return ProjectStatusDTO{}, &ProviderError{
			Sentinel:   ErrInvalidInput,
			StatusCode: http.StatusBadRequest,
			Code:       "github_empty_path_selection",
			Message:    "Select at least one path to unstage.",
		}
	}
	if domain.NormalizeAuthoringMode(p.AuthoringMode) == domain.AuthoringModeLowCode {
		if err := s.repo.ClearGitHubStagedEntries(ctx, projectID, userID, binding.RepoID, binding.Branch); err != nil {
			return ProjectStatusDTO{}, err
		}
		return s.ProjectStatus(ctx, userID, projectID)
	}
	for _, rawPath := range req.Paths {
		if err := s.repo.DeleteGitHubStagedEntry(ctx, projectID, userID, binding.RepoID, binding.Branch, rawPath); err != nil {
			return ProjectStatusDTO{}, err
		}
	}
	return s.ProjectStatus(ctx, userID, projectID)
}

// CommitLocal creates an immutable local commit from durable staged entries without writing to GitHub.
func (s *Service) CommitLocal(ctx context.Context, userID, projectID string, req LocalCommitRequest) (LocalCommitSummary, error) {
	ctx, cancel := s.trackUserContext(ctx, userID)
	defer cancel()
	unlock := s.lockProject(projectID)
	defer unlock()

	msg := strings.TrimSpace(req.Message)
	if msg == "" {
		return LocalCommitSummary{}, &ProviderError{
			Sentinel:   ErrInvalidInput,
			StatusCode: http.StatusBadRequest,
			Code:       "github_missing_commit_message",
			Message:    "A commit message is required.",
		}
	}
	p, binding, _, _, _, err := s.loadAuthorizedBoundProject(ctx, userID, projectID)
	if err != nil {
		return LocalCommitSummary{}, err
	}
	staged, err := s.repo.ListGitHubStagedEntries(ctx, projectID, userID, binding.RepoID, binding.Branch)
	if err != nil {
		return LocalCommitSummary{}, err
	}
	if len(staged) == 0 {
		return LocalCommitSummary{}, &ProviderError{
			Sentinel:   ErrInvalidInput,
			StatusCode: http.StatusBadRequest,
			Code:       "github_nothing_staged",
			Message:    "Stage at least one file before committing.",
		}
	}
	digest := computeStagedDigest(staged)
	if req.ExpectedDigest != "" && req.ExpectedDigest != digest {
		return LocalCommitSummary{}, &ProviderError{
			Sentinel:   ErrConflict,
			StatusCode: http.StatusConflict,
			Code:       "github_staged_digest_mismatch",
			Message:    "Staged changes updated concurrently. Refresh and review before committing.",
		}
	}

	files := make([]StagedCommitFile, 0, len(staged))
	var hasDeletion, hasWarn bool
	var maxRev int64
	for _, st := range staged {
		if st.SourceRev > maxRev {
			maxRev = st.SourceRev
		}
		if _, reason := ValidateExportPath(st.Path); reason != "" {
			return LocalCommitSummary{}, &ProviderError{
				Sentinel:   ErrPolicyBlocked,
				StatusCode: http.StatusUnprocessableEntity,
				Code:       "github_policy_blocked",
				Message:    fmt.Sprintf("%s: %s", st.Path, reason),
			}
		}
		if st.ChangeKind == "deleted" {
			hasDeletion = true
			files = append(files, StagedCommitFile{Path: st.Path, ChangeKind: "deleted"})
			continue
		}
		raw, decErr := base64.StdEncoding.DecodeString(st.ContentB64)
		if decErr != nil {
			return LocalCommitSummary{}, decErr
		}
		findings := ScanContentFindings(st.Path, raw, "outgoing")
		for _, f := range findings {
			if f.Severity == "block" {
				return LocalCommitSummary{}, &ProviderError{
					Sentinel:   ErrPolicyBlocked,
					StatusCode: http.StatusUnprocessableEntity,
					Code:       "github_secret_blocked",
					Message:    fmt.Sprintf("Blocked commit: %s (%s at line %d: %s).", f.Path, f.Reason, f.Line, f.RedactedSnippet),
				}
			}
			if f.Severity == "warn" {
				hasWarn = true
			}
		}
		files = append(files, StagedCommitFile{
			Path:          st.Path,
			ChangeKind:    st.ChangeKind,
			ContentB64:    st.ContentB64,
			ContentSHA256: st.ContentSHA256,
			SizeBytes:     st.SizeBytes,
			Binary:        st.Binary,
		})
	}
	if hasDeletion && !req.ConfirmDeletions {
		return LocalCommitSummary{}, &ProviderError{
			Sentinel:   ErrInvalidInput,
			StatusCode: http.StatusUnprocessableEntity,
			Code:       "github_confirm_deletions_required",
			Message:    "Confirm staged file deletions before committing.",
		}
	}
	if hasWarn && !req.ConfirmSensitive {
		return LocalCommitSummary{}, &ProviderError{
			Sentinel:   ErrInvalidInput,
			StatusCode: http.StatusUnprocessableEntity,
			Code:       "github_confirm_sensitive_required",
			Message:    "Review and acknowledge outgoing portability warnings before committing.",
		}
	}

	rawFilesJSON, err := json.Marshal(files)
	if err != nil {
		return LocalCommitSummary{}, err
	}
	seq, err := s.repo.NextGitHubLocalCommitSeq(ctx, projectID, userID, binding.RepoID, binding.Branch)
	if err != nil {
		return LocalCommitSummary{}, err
	}
	pending, err := s.repo.ListGitHubLocalCommits(ctx, projectID, userID, binding.RepoID, binding.Branch, "pending")
	if err != nil {
		return LocalCommitSummary{}, err
	}
	parentLocalID := ""
	if len(pending) > 0 {
		parentLocalID = pending[len(pending)-1].ID
	}
	conn, _ := s.repo.GetGitHubConnection(ctx, userID)
	authorName, authorLogin := p.OwnerID, ""
	if conn != nil {
		authorLogin = conn.GitHubLogin
		if conn.GitHubName != "" {
			authorName = conn.GitHubName
		} else if conn.GitHubLogin != "" {
			authorName = conn.GitHubLogin
		}
	}
	now := s.now()
	commit := &domain.GitHubLocalCommit{
		ID:            "local_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:16],
		ProjectID:     projectID,
		UserID:        userID,
		RepoID:        binding.RepoID,
		Branch:        binding.Branch,
		Seq:           seq,
		ParentLocalID: parentLocalID,
		BaseRemoteSHA: binding.LastSyncedCommitSHA,
		Message:       msg,
		AuthorName:    authorName,
		AuthorLogin:   authorLogin,
		FilesJSON:     string(rawFilesJSON),
		FileCount:     len(files),
		ContentDigest: digest,
		SourceRev:     maxRev,
		Status:        "pending",
		CreatedAt:     now,
	}
	if err := s.repo.CreateGitHubLocalCommit(ctx, commit); err != nil {
		return LocalCommitSummary{}, err
	}
	if err := s.repo.ClearGitHubStagedEntries(ctx, projectID, userID, binding.RepoID, binding.Branch); err != nil {
		return LocalCommitSummary{}, err
	}
	_ = bytes.TrimSpace(nil)
	return summarizeLocalCommit(*commit), nil
}

func (s *Service) populateStatusStagingAndWarnings(
	ctx context.Context,
	userID, projectID string,
	binding *domain.GitHubProjectBinding,
	localFiles, remoteFiles map[string][]byte,
	diffs []DiffEntry,
	out *ProjectStatusDTO,
) (stagedCount, pendingCount int) {
	stagedEntries, _ := s.repo.ListGitHubStagedEntries(ctx, projectID, userID, binding.RepoID, binding.Branch)
	pendingCommits, _ := s.repo.ListGitHubLocalCommits(ctx, projectID, userID, binding.RepoID, binding.Branch, "pending")
	if len(pendingCommits) > 0 {
		out.PendingCommits = make([]LocalCommitSummary, 0, len(pendingCommits))
		for _, lc := range pendingCommits {
			out.PendingCommits = append(out.PendingCommits, summarizeLocalCommit(lc))
		}
	}
	if len(stagedEntries) > 0 {
		out.StagedContentDigest = computeStagedDigest(stagedEntries)
	}
	if len(stagedEntries) > 0 || len(pendingCommits) > 0 {
		headTree, stagedTree := applyPendingAndStagedToBaseline(remoteFiles, pendingCommits, stagedEntries)
		out.StagedDiffs = computeDiffs(stagedTree, headTree, binding.ManagedPaths)
		out.UnstagedDiffs = computeDiffs(localFiles, stagedTree, binding.ManagedPaths)
	} else {
		out.UnstagedDiffs = diffs
	}

	changedSet := make(map[string]struct{}, len(diffs)+len(stagedEntries))
	for _, d := range diffs {
		changedSet[d.Path] = struct{}{}
	}
	for _, st := range stagedEntries {
		changedSet[st.Path] = struct{}{}
	}
	for _, w := range out.Warnings {
		if _, ok := changedSet[w.Path]; ok {
			w.Scope = "outgoing"
			out.OutgoingWarnings = append(out.OutgoingWarnings, w)
		} else {
			w.Scope = "unchanged"
			out.UnchangedWarnings = append(out.UnchangedWarnings, w)
		}
	}
	return len(stagedEntries), len(pendingCommits)
}
