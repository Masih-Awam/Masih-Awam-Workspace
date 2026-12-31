package github

import (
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

const MaxPendingCommits = 50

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
	ID                     string `json:"id"`
	Seq                    int64  `json:"seq"`
	ParentLocalID          string `json:"parentLocalId,omitempty"`
	BaseRemoteSHA          string `json:"baseRemoteSha,omitempty"`
	Message                string `json:"message"`
	AuthorName             string `json:"authorName"`
	AuthorLogin            string `json:"authorLogin"`
	FileCount              int    `json:"fileCount"`
	ContentDigest          string `json:"contentDigest"`
	Status                 string `json:"status"`
	PushOpID               string `json:"pushOpId,omitempty"`
	PushCandidateRemoteSHA string `json:"pushCandidateRemoteSha,omitempty"`
	RemoteCommitSHA        string `json:"remoteCommitSha,omitempty"`
	RemoteHTMLURL          string `json:"remoteHtmlUrl,omitempty"`
	LastError              string `json:"lastError,omitempty"`
	CreatedAt              string `json:"createdAt"`
}

// StageRequest stages specific paths or all unstaged changes into durable storage.
type StageRequest struct {
	Paths                  []string `json:"paths,omitempty"`
	StageAll               bool     `json:"stageAll,omitempty"`
	ExpectedLocalRev       int64    `json:"expectedLocalRevision,omitempty"`
	ExpectedRepoID         int64    `json:"expectedRepoId,omitempty"`
	ExpectedBranch         string   `json:"expectedBranch,omitempty"`
	ExpectedStagedDigest   string   `json:"expectedStagedDigest,omitempty"`
	ExpectedGitHubUserID   int64    `json:"expectedGitHubUserId,omitempty"`
	ExpectedInstallationID int64    `json:"expectedInstallationId,omitempty"`
}

// LocalCommitRequest creates a durable local commit from staged entries without writing to GitHub.
type LocalCommitRequest struct {
	Message                string `json:"message"`
	ExpectedDigest         string `json:"expectedStagedDigest,omitempty"`
	ExpectedRepoID         int64  `json:"expectedRepoId,omitempty"`
	ExpectedBranch         string `json:"expectedBranch,omitempty"`
	ExpectedGitHubUserID   int64  `json:"expectedGitHubUserId,omitempty"`
	ExpectedInstallationID int64  `json:"expectedInstallationId,omitempty"`
	ConfirmDeletions       bool   `json:"confirmDeletions,omitempty"`
	ConfirmSensitive       bool   `json:"confirmSensitive,omitempty"`
}

// PushPendingRequest pushes all pending local commits in FIFO order to the bound GitHub branch.
type PushPendingRequest struct {
	ExpectedRemoteHead     string              `json:"expectedRemoteHead"`
	ExpectEmptyRemote      bool                `json:"expectEmptyRemote,omitempty"`
	ExpectedRepoID         int64               `json:"expectedRepoId,omitempty"`
	ExpectedBranch         string              `json:"expectedBranch,omitempty"`
	ExpectedPendingTipID   string              `json:"expectedPendingTipId,omitempty"`
	ExpectedPendingCount   int                 `json:"expectedPendingCount,omitempty"`
	ExpectedGitHubUserID   int64               `json:"expectedGitHubUserId,omitempty"`
	ExpectedInstallationID int64               `json:"expectedInstallationId,omitempty"`
	AllowNonEmptyRemote    bool                `json:"allowNonEmptyRemote,omitempty"`
	ActorID                string              `json:"-"`
	CredentialID           string              `json:"-"`
	Authorize              AuthorizeTargetFunc `json:"-"`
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
		ID:                     c.ID,
		Seq:                    c.Seq,
		ParentLocalID:          c.ParentLocalID,
		BaseRemoteSHA:          c.BaseRemoteSHA,
		Message:                c.Message,
		AuthorName:             c.AuthorName,
		AuthorLogin:            c.AuthorLogin,
		FileCount:              c.FileCount,
		ContentDigest:          c.ContentDigest,
		Status:                 c.Status,
		PushOpID:               c.PushOpID,
		PushCandidateRemoteSHA: c.PushCandidateRemoteSHA,
		RemoteCommitSHA:        c.RemoteCommitSHA,
		RemoteHTMLURL:          c.RemoteHTMLURL,
		LastError:              c.LastError,
		CreatedAt:              c.CreatedAt.UTC().Format("2006-01-02T15:04:05Z"),
	}
}

func validateTargetIdentity(
	binding *domain.GitHubProjectBinding,
	ghUID, instID int64,
	expectedRepoID int64,
	expectedBranch string,
	expectedGHUID, expectedInstID int64,
) error {
	if expectedRepoID <= 0 || strings.TrimSpace(expectedBranch) == "" {
		return &ProviderError{
			Sentinel:   ErrInvalidInput,
			StatusCode: http.StatusBadRequest,
			Code:       "github_missing_target_guard",
			Message:    "Expected repository ID and branch are required.",
		}
	}
	if expectedRepoID != binding.RepoID {
		return ErrRepoIdentityChanged
	}
	if expectedBranch != binding.Branch {
		return &ProviderError{
			Sentinel:   ErrConflict,
			StatusCode: http.StatusConflict,
			Code:       "github_branch_changed",
			Message:    "Bound branch changed concurrently. Refresh and try again.",
		}
	}
	if binding.GitHubUserID > 0 {
		if expectedGHUID <= 0 {
			return &ProviderError{
				Sentinel:   ErrInvalidInput,
				StatusCode: http.StatusBadRequest,
				Code:       "github_missing_target_guard",
				Message:    "Expected GitHub account identity is required.",
			}
		}
		if expectedGHUID != binding.GitHubUserID || (ghUID != 0 && ghUID != binding.GitHubUserID) {
			return ErrAccountMismatch
		}
	} else if expectedGHUID > 0 && ghUID != 0 && expectedGHUID != ghUID {
		return ErrAccountMismatch
	}
	if binding.InstallationID > 0 {
		if expectedInstID <= 0 {
			return &ProviderError{
				Sentinel:   ErrInvalidInput,
				StatusCode: http.StatusBadRequest,
				Code:       "github_missing_target_guard",
				Message:    "Expected GitHub installation identity is required.",
			}
		}
		if expectedInstID != binding.InstallationID || (instID > 0 && instID != binding.InstallationID) {
			return ErrRepoIdentityChanged
		}
	}
	return nil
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

func (s *Service) loadLocalBoundProject(ctx context.Context, userID, projectID string) (*domain.Project, *domain.GitHubProjectBinding, *domain.GitHubConnection, error) {
	p, err := s.projects.ProjectByID(ctx, projectID)
	if err != nil {
		return nil, nil, nil, err
	}
	if !domain.CanAccessProject(p.OwnerID, userID) {
		return nil, nil, nil, ErrForbidden
	}
	binding, err := s.repo.GetGitHubBinding(ctx, projectID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, nil, nil, &ProviderError{Sentinel: ErrNotFound, StatusCode: http.StatusNotFound, Code: "github_not_linked", Message: "Project is not linked to a GitHub repository."}
		}
		return nil, nil, nil, err
	}
	conn, err := s.repo.GetGitHubConnection(ctx, userID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, nil, nil, ErrNotConnected
		}
		return nil, nil, nil, err
	}
	if binding.GitHubUserID != 0 && conn.GitHubUserID != binding.GitHubUserID {
		return nil, nil, nil, ErrAccountMismatch
	}
	return p, binding, conn, nil
}

func (s *Service) ensureNoStagedOrPending(ctx context.Context, userID, projectID string, binding *domain.GitHubProjectBinding, opLabel string) error {
	staged, err := s.repo.ListGitHubStagedEntries(ctx, projectID, userID, binding.RepoID, binding.Branch)
	if err != nil {
		return err
	}
	if len(staged) > 0 {
		return &ProviderError{
			Sentinel:   ErrDirtyLocal,
			StatusCode: http.StatusConflict,
			Code:       "github_staged_changes_exist",
			Message:    fmt.Sprintf("Unstage or commit staged changes before %s.", opLabel),
		}
	}
	pending, err := s.repo.ListUnresolvedGitHubLocalCommits(ctx, projectID, userID, binding.RepoID, binding.Branch)
	if err != nil {
		return err
	}
	if len(pending) > 0 {
		return &ProviderError{
			Sentinel:   ErrDirtyLocal,
			StatusCode: http.StatusConflict,
			Code:       "github_pending_commits_exist",
			Message:    fmt.Sprintf("Push or resolve pending local commits before %s.", opLabel),
		}
	}
	return nil
}

// applyPendingAndStagedSHAs overlays pending local commits and staged entries on top of metadata-only
// remote TreeEntryMeta SHA maps, failing closed on any corrupt ledger payload.
func applyPendingAndStagedSHAs(
	baseEntries map[string]TreeEntryMeta,
	pending []domain.GitHubLocalCommit,
	staged []domain.GitHubStagedEntry,
	managedPaths []string,
) (headSHAs map[string]TreeEntryMeta, stagedSHAs map[string]TreeEntryMeta, trackedPaths []string, err error) {
	headSHAs = make(map[string]TreeEntryMeta, len(baseEntries))
	trackedSet := make(map[string]struct{}, len(managedPaths)+len(pending)+len(staged))
	for _, p := range managedPaths {
		trackedSet[p] = struct{}{}
	}
	for k, v := range baseEntries {
		headSHAs[k] = v
	}
	for _, lc := range pending {
		var files []StagedCommitFile
		if uErr := json.Unmarshal([]byte(lc.FilesJSON), &files); uErr != nil {
			return nil, nil, nil, fmt.Errorf("corrupt local commit %s: %w", lc.ID, uErr)
		}
		for _, f := range files {
			trackedSet[f.Path] = struct{}{}
			if f.ChangeKind == "deleted" {
				delete(headSHAs, f.Path)
				continue
			}
			raw, dErr := base64.StdEncoding.DecodeString(f.ContentB64)
			if dErr != nil {
				return nil, nil, nil, fmt.Errorf("corrupt local commit %s file %s: %w", lc.ID, f.Path, dErr)
			}
			headSHAs[f.Path] = TreeEntryMeta{
				Path: f.Path,
				SHA:  gitBlobSHA1(raw),
				Size: int64(len(raw)),
			}
		}
	}
	stagedSHAs = make(map[string]TreeEntryMeta, len(headSHAs))
	for k, v := range headSHAs {
		stagedSHAs[k] = v
	}
	for _, st := range staged {
		trackedSet[st.Path] = struct{}{}
		if st.ChangeKind == "deleted" {
			delete(stagedSHAs, st.Path)
			continue
		}
		raw, dErr := base64.StdEncoding.DecodeString(st.ContentB64)
		if dErr != nil {
			return nil, nil, nil, fmt.Errorf("corrupt staged entry %s: %w", st.Path, dErr)
		}
		stagedSHAs[st.Path] = TreeEntryMeta{
			Path: st.Path,
			SHA:  gitBlobSHA1(raw),
			Size: int64(len(raw)),
		}
	}
	trackedPaths = make([]string, 0, len(trackedSet))
	for p := range trackedSet {
		trackedPaths = append(trackedPaths, p)
	}
	sort.Strings(trackedPaths)
	return headSHAs, stagedSHAs, trackedPaths, nil
}

func diffFromStagedEntries(staged []domain.GitHubStagedEntry) ([]DiffEntry, error) {
	out := make([]DiffEntry, 0, len(staged))
	for _, st := range staged {
		var warn string
		if st.ChangeKind != "deleted" {
			raw, err := base64.StdEncoding.DecodeString(st.ContentB64)
			if err != nil {
				return nil, fmt.Errorf("corrupt staged entry %s: %w", st.Path, err)
			}
			warn = ScanContentWarnings(st.Path, raw)
		}
		status := st.ChangeKind
		if status == "" {
			status = "modified"
		}
		out = append(out, DiffEntry{
			Path:    st.Path,
			Status:  status,
			Binary:  st.Binary,
			Warning: warn,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, nil
}

// StagePaths persists exact file bytes or deletions into durable GitHubStagedEntry rows atomically.
func (s *Service) StagePaths(ctx context.Context, userID, projectID string, req StageRequest) (ProjectStatusDTO, error) {
	ctx, cancel := s.trackUserContext(ctx, userID)
	defer cancel()
	unlock := s.lockProject(projectID)
	defer unlock()

	if err := s.ensureNoSyncRecoveryRequired(projectID); err != nil {
		return ProjectStatusDTO{}, err
	}
	p, binding, tok, ghUID, instID, err := s.loadAuthorizedBoundProject(ctx, userID, projectID)
	if err != nil {
		return ProjectStatusDTO{}, err
	}
	if err := validateTargetIdentity(binding, ghUID, instID, req.ExpectedRepoID, req.ExpectedBranch, req.ExpectedGitHubUserID, req.ExpectedInstallationID); err != nil {
		return ProjectStatusDTO{}, err
	}
	localFiles, localRev, _, _, err := s.loadLocalPortableTree(ctx, p, binding.IncludeGenerated)
	if err != nil {
		return ProjectStatusDTO{}, err
	}
	if req.ExpectedLocalRev <= 0 {
		return ProjectStatusDTO{}, &ProviderError{Sentinel: ErrInvalidInput, StatusCode: http.StatusBadRequest, Code: "github_missing_local_revision_guard", Message: "Expected local revision is required."}
	}
	if req.ExpectedLocalRev != localRev {
		return ProjectStatusDTO{}, &ProviderError{Sentinel: ErrConflict, StatusCode: http.StatusConflict, Code: "github_stale_local_revision", Message: "Local project revision changed concurrently. Refresh before staging."}
	}

	pinnedBase := binding.LastSyncedCommitSHA
	if pinnedBase == "" {
		headSHA, hErr := s.provider.GetBranchHead(ctx, tok, binding.Owner, binding.RepoName, binding.Branch)
		if hErr != nil && !errors.Is(hErr, ErrEmptyRepo) {
			return ProjectStatusDTO{}, hErr
		}
		if hErr == nil && headSHA != "" {
			return ProjectStatusDTO{}, &ProviderError{
				Sentinel:   ErrConflict,
				StatusCode: http.StatusConflict,
				Code:       "github_initial_sync_required",
				Message:    "Remote branch is not empty and has not been synced yet. Pull the remote branch before staging local changes.",
			}
		}
	}
	baseEntries := make(map[string]TreeEntryMeta)
	if pinnedBase != "" {
		if tp, ok := s.provider.(TreeMetadataProvider); ok {
			treeSnap, tErr := tp.FetchTreeEntries(ctx, tok, binding.Owner, binding.RepoName, pinnedBase)
			if tErr != nil {
				return ProjectStatusDTO{}, tErr
			}
			baseEntries = treeSnap.Entries
		} else {
			snap, sErr := s.provider.FetchSnapshot(ctx, tok, binding.Owner, binding.RepoName, pinnedBase)
			if sErr != nil {
				return ProjectStatusDTO{}, sErr
			}
			for _, f := range snap.Files {
				baseEntries[f.Path] = TreeEntryMeta{Path: f.Path, SHA: gitBlobSHA1(f.Content), Size: f.Size}
			}
		}
	}

	pending, err := s.repo.ListUnresolvedGitHubLocalCommits(ctx, projectID, userID, binding.RepoID, binding.Branch)
	if err != nil {
		return ProjectStatusDTO{}, err
	}
	existingStaged, err := s.repo.ListGitHubStagedEntries(ctx, projectID, userID, binding.RepoID, binding.Branch)
	if err != nil {
		return ProjectStatusDTO{}, err
	}
	_, stagedSHAs, trackedPaths, err := applyPendingAndStagedSHAs(baseEntries, pending, existingStaged, binding.ManagedPaths)
	if err != nil {
		return ProjectStatusDTO{}, err
	}
	unstaged := computeDiffsFromTreeSHAs(localFiles, stagedSHAs, trackedPaths)

	var targets []DiffEntry
	if req.StageAll {
		targets = unstaged
	} else {
		if len(req.Paths) == 0 {
			return ProjectStatusDTO{}, &ProviderError{Sentinel: ErrInvalidInput, StatusCode: http.StatusBadRequest, Code: "github_empty_path_selection", Message: "Select at least one path to stage."}
		}
		selected := make(map[string]struct{}, len(req.Paths))
		for _, rawPath := range req.Paths {
			clean, reason := ValidateExportPath(rawPath)
			if clean == "" || reason != "" {
				return ProjectStatusDTO{}, &ProviderError{Sentinel: ErrInvalidInput, StatusCode: http.StatusBadRequest, Code: "github_invalid_selected_path", Message: fmt.Sprintf("Path %q is invalid or blocked by export policy.", rawPath)}
			}
			selected[clean] = struct{}{}
		}
		if domain.NormalizeAuthoringMode(p.AuthoringMode) == domain.AuthoringModeLowCode {
			for _, u := range unstaged {
				if _, ok := selected[u.Path]; !ok {
					return ProjectStatusDTO{}, &ProviderError{Sentinel: ErrPolicyBlocked, StatusCode: http.StatusUnprocessableEntity, Code: "github_partial_lowcode_bundle_denied", Message: "Low-Code bundles (mawam-workspace.json, model.yaml, layout.json, assets) must be staged together."}
				}
			}
		}
		for _, u := range unstaged {
			if _, ok := selected[u.Path]; ok {
				targets = append(targets, u)
			}
		}
	}

	var totalStagedBytes int64
	for _, ex := range existingStaged {
		totalStagedBytes += ex.SizeBytes
	}
	now := s.now()
	entriesToUpsert := make([]*domain.GitHubStagedEntry, 0, len(targets))
	for _, t := range targets {
		if _, reason := ValidateExportPath(t.Path); reason != "" {
			return ProjectStatusDTO{}, &ProviderError{Sentinel: ErrPolicyBlocked, StatusCode: http.StatusUnprocessableEntity, Code: "github_policy_blocked", Message: fmt.Sprintf("%s: %s", t.Path, reason)}
		}
		entry := &domain.GitHubStagedEntry{
			ID: uuid.NewString(), ProjectID: projectID, UserID: userID,
			RepoID: binding.RepoID, Branch: binding.Branch, Path: t.Path,
			ChangeKind: t.Status, SourceRev: localRev, StagedAt: now, UpdatedAt: now,
		}
		if t.Status != "deleted" {
			raw, ok := localFiles[t.Path]
			if !ok {
				continue
			}
			if int64(len(raw)) > MaxFileBytes || totalStagedBytes+int64(len(raw)) > MaxTotalBytes {
				return ProjectStatusDTO{}, &ProviderError{Sentinel: ErrTruncatedTree, StatusCode: http.StatusUnprocessableEntity, Code: "github_staged_quota_exceeded", Message: "Staged snapshot exceeds bounded workspace size limits."}
			}
			totalStagedBytes += int64(len(raw))
			sum := sha256.Sum256(raw)
			entry.ContentB64 = base64.StdEncoding.EncodeToString(raw)
			entry.ContentSHA256 = hex.EncodeToString(sum[:])
			entry.SizeBytes = int64(len(raw))
			entry.Binary = isBinaryBytes(raw)
		}
		entriesToUpsert = append(entriesToUpsert, entry)
	}
	if len(existingStaged)+len(entriesToUpsert) > MaxFiles {
		return ProjectStatusDTO{}, &ProviderError{Sentinel: ErrTruncatedTree, StatusCode: http.StatusUnprocessableEntity, Code: "github_staged_file_limit", Message: "Staged entries exceed bounded file limit."}
	}
	if err := s.repo.StageEntriesTx(ctx, entriesToUpsert); err != nil {
		return ProjectStatusDTO{}, err
	}
	return s.ProjectStatus(ctx, userID, projectID)
}

// UnstagePaths removes staged entries for specific paths or all staged entries.
func (s *Service) UnstagePaths(ctx context.Context, userID, projectID string, req StageRequest) (ProjectStatusDTO, error) {
	ctx, cancel := s.trackUserContext(ctx, userID)
	defer cancel()
	unlock := s.lockProject(projectID)
	defer unlock()

	if err := s.ensureNoSyncRecoveryRequired(projectID); err != nil {
		return ProjectStatusDTO{}, err
	}
	p, binding, _, err := s.loadLocalBoundProject(ctx, userID, projectID)
	if err != nil {
		return ProjectStatusDTO{}, err
	}
	if err := validateTargetIdentity(binding, binding.GitHubUserID, binding.InstallationID, req.ExpectedRepoID, req.ExpectedBranch, req.ExpectedGitHubUserID, req.ExpectedInstallationID); err != nil {
		return ProjectStatusDTO{}, err
	}
	if req.ExpectedLocalRev > 0 {
		_, localRev, _, _, rErr := s.loadLocalPortableTree(ctx, p, binding.IncludeGenerated)
		if rErr != nil {
			return ProjectStatusDTO{}, rErr
		}
		if req.ExpectedLocalRev != localRev {
			return ProjectStatusDTO{}, &ProviderError{Sentinel: ErrConflict, StatusCode: http.StatusConflict, Code: "github_stale_local_revision", Message: "Local project revision changed concurrently. Refresh before unstaging."}
		}
	}
	existingStaged, sErr := s.repo.ListGitHubStagedEntries(ctx, projectID, userID, binding.RepoID, binding.Branch)
	if sErr != nil {
		return ProjectStatusDTO{}, sErr
	}
	if len(existingStaged) > 0 {
		if strings.TrimSpace(req.ExpectedStagedDigest) == "" {
			return ProjectStatusDTO{}, &ProviderError{Sentinel: ErrInvalidInput, StatusCode: http.StatusBadRequest, Code: "github_missing_staged_digest_guard", Message: "Expected staged digest is required when unstaging."}
		}
		if req.ExpectedStagedDigest != computeStagedDigest(existingStaged) {
			return ProjectStatusDTO{}, &ProviderError{Sentinel: ErrConflict, StatusCode: http.StatusConflict, Code: "github_staged_digest_mismatch", Message: "Staged changes updated concurrently. Refresh and review before unstaging."}
		}
	}
	if req.StageAll || domain.NormalizeAuthoringMode(p.AuthoringMode) == domain.AuthoringModeLowCode {
		if err := s.repo.ClearGitHubStagedEntries(ctx, projectID, userID, binding.RepoID, binding.Branch); err != nil {
			return ProjectStatusDTO{}, err
		}
		return s.ProjectStatus(ctx, userID, projectID)
	}
	if len(req.Paths) == 0 {
		return ProjectStatusDTO{}, &ProviderError{Sentinel: ErrInvalidInput, StatusCode: http.StatusBadRequest, Code: "github_empty_path_selection", Message: "Select at least one path to unstage."}
	}
	for _, rawPath := range req.Paths {
		if err := s.repo.DeleteGitHubStagedEntry(ctx, projectID, userID, binding.RepoID, binding.Branch, rawPath); err != nil {
			return ProjectStatusDTO{}, err
		}
	}
	return s.ProjectStatus(ctx, userID, projectID)
}

// CommitLocal creates an immutable local commit from durable staged entries with ZERO GitHub network calls.
func (s *Service) CommitLocal(ctx context.Context, userID, projectID string, req LocalCommitRequest) (LocalCommitSummary, error) {
	unlock := s.lockProject(projectID)
	defer unlock()

	if err := s.ensureNoSyncRecoveryRequired(projectID); err != nil {
		return LocalCommitSummary{}, err
	}
	msg := strings.TrimSpace(req.Message)
	if msg == "" {
		return LocalCommitSummary{}, &ProviderError{Sentinel: ErrInvalidInput, StatusCode: http.StatusBadRequest, Code: "github_missing_commit_message", Message: "A commit message is required."}
	}
	p, binding, conn, err := s.loadLocalBoundProject(ctx, userID, projectID)
	if err != nil {
		return LocalCommitSummary{}, err
	}
	if err := validateTargetIdentity(binding, conn.GitHubUserID, binding.InstallationID, req.ExpectedRepoID, req.ExpectedBranch, req.ExpectedGitHubUserID, req.ExpectedInstallationID); err != nil {
		return LocalCommitSummary{}, err
	}
	pending, err := s.repo.ListUnresolvedGitHubLocalCommits(ctx, projectID, userID, binding.RepoID, binding.Branch)
	if err != nil {
		return LocalCommitSummary{}, err
	}
	if len(pending) >= MaxPendingCommits {
		return LocalCommitSummary{}, &ProviderError{Sentinel: ErrTruncatedTree, StatusCode: http.StatusUnprocessableEntity, Code: "github_pending_queue_full", Message: fmt.Sprintf("Pending local commit limit (%d) reached. Push existing commits first.", MaxPendingCommits)}
	}
	staged, err := s.repo.ListGitHubStagedEntries(ctx, projectID, userID, binding.RepoID, binding.Branch)
	if err != nil {
		return LocalCommitSummary{}, err
	}
	if len(staged) == 0 {
		return LocalCommitSummary{}, &ProviderError{Sentinel: ErrInvalidInput, StatusCode: http.StatusBadRequest, Code: "github_nothing_staged", Message: "Stage at least one file before committing."}
	}
	digest := computeStagedDigest(staged)
	if strings.TrimSpace(req.ExpectedDigest) == "" {
		return LocalCommitSummary{}, &ProviderError{Sentinel: ErrInvalidInput, StatusCode: http.StatusBadRequest, Code: "github_missing_staged_digest_guard", Message: "Expected staged digest is required."}
	}
	if req.ExpectedDigest != digest {
		return LocalCommitSummary{}, &ProviderError{Sentinel: ErrConflict, StatusCode: http.StatusConflict, Code: "github_staged_digest_mismatch", Message: "Staged changes updated concurrently. Refresh and review before committing."}
	}

	files := make([]StagedCommitFile, 0, len(staged))
	var hasDeletion, hasWarn bool
	var maxRev int64
	for _, st := range staged {
		if st.SourceRev > maxRev {
			maxRev = st.SourceRev
		}
		if _, reason := ValidateExportPath(st.Path); reason != "" {
			return LocalCommitSummary{}, &ProviderError{Sentinel: ErrPolicyBlocked, StatusCode: http.StatusUnprocessableEntity, Code: "github_policy_blocked", Message: fmt.Sprintf("%s: %s", st.Path, reason)}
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
		for _, f := range ScanContentFindings(st.Path, raw, "outgoing") {
			if f.Severity == "block" {
				return LocalCommitSummary{}, &ProviderError{Sentinel: ErrPolicyBlocked, StatusCode: http.StatusUnprocessableEntity, Code: "github_secret_blocked", Message: fmt.Sprintf("Blocked commit: %s (%s at line %d: %s).", f.Path, f.Reason, f.Line, f.RedactedSnippet)}
			}
			if f.Severity == "warn" {
				hasWarn = true
			}
		}
		files = append(files, StagedCommitFile{
			Path: st.Path, ChangeKind: st.ChangeKind, ContentB64: st.ContentB64,
			ContentSHA256: st.ContentSHA256, SizeBytes: st.SizeBytes, Binary: st.Binary,
		})
	}
	if hasDeletion && !req.ConfirmDeletions {
		return LocalCommitSummary{}, &ProviderError{Sentinel: ErrInvalidInput, StatusCode: http.StatusUnprocessableEntity, Code: "github_confirm_deletions_required", Message: "Confirm staged file deletions before committing."}
	}
	if hasWarn && !req.ConfirmSensitive {
		return LocalCommitSummary{}, &ProviderError{Sentinel: ErrInvalidInput, StatusCode: http.StatusUnprocessableEntity, Code: "github_confirm_sensitive_required", Message: "Review and acknowledge outgoing portability warnings before committing."}
	}

	rawFilesJSON, err := json.Marshal(files)
	if err != nil {
		return LocalCommitSummary{}, err
	}
	seq, err := s.repo.NextGitHubLocalCommitSeq(ctx, projectID, userID, binding.RepoID, binding.Branch)
	if err != nil {
		return LocalCommitSummary{}, err
	}
	parentLocalID := ""
	if len(pending) > 0 {
		parentLocalID = pending[len(pending)-1].ID
	}
	authorName, authorLogin := p.OwnerID, conn.GitHubLogin
	if conn.GitHubName != "" {
		authorName = conn.GitHubName
	} else if conn.GitHubLogin != "" {
		authorName = conn.GitHubLogin
	}
	commit := &domain.GitHubLocalCommit{
		ID:        "local_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:16],
		ProjectID: projectID, UserID: userID, RepoID: binding.RepoID, Branch: binding.Branch,
		Seq: seq, ParentLocalID: parentLocalID, BaseRemoteSHA: binding.LastSyncedCommitSHA,
		Message: msg, AuthorName: authorName, AuthorLogin: authorLogin,
		FilesJSON: string(rawFilesJSON), FileCount: len(files),
		ContentDigest: digest, SourceRev: maxRev, Status: "pending", CreatedAt: s.now(),
	}
	if err := s.repo.CommitLocalTx(ctx, commit); err != nil {
		return LocalCommitSummary{}, err
	}
	return summarizeLocalCommit(*commit), nil
}

func (s *Service) populateStatusStagingAndWarnings(
	ctx context.Context,
	userID, projectID string,
	binding *domain.GitHubProjectBinding,
	localFiles map[string][]byte,
	remoteEntries map[string]TreeEntryMeta,
	rawRemoteDiffs []DiffEntry,
	out *ProjectStatusDTO,
) (stagedCount, pendingCount int, err error) {
	stagedEntries, err := s.repo.ListGitHubStagedEntries(ctx, projectID, userID, binding.RepoID, binding.Branch)
	if err != nil {
		return 0, 0, err
	}
	pendingCommits, err := s.repo.ListUnresolvedGitHubLocalCommits(ctx, projectID, userID, binding.RepoID, binding.Branch)
	if err != nil {
		return 0, 0, err
	}
	out.PendingCommits = make([]LocalCommitSummary, 0, len(pendingCommits))
	for _, lc := range pendingCommits {
		out.PendingCommits = append(out.PendingCommits, summarizeLocalCommit(lc))
	}
	if len(stagedEntries) > 0 {
		out.StagedContentDigest = computeStagedDigest(stagedEntries)
	}

	if len(stagedEntries) > 0 || len(pendingCommits) > 0 {
		stagedList, sErr := diffFromStagedEntries(stagedEntries)
		if sErr != nil {
			return 0, 0, sErr
		}
		_, stagedSHAs, trackedPaths, aErr := applyPendingAndStagedSHAs(remoteEntries, pendingCommits, stagedEntries, binding.ManagedPaths)
		if aErr != nil {
			return 0, 0, aErr
		}
		out.StagedDiffs = stagedList
		out.UnstagedDiffs = computeDiffsFromTreeSHAs(localFiles, stagedSHAs, trackedPaths)
	} else {
		out.StagedDiffs = []DiffEntry{}
		out.UnstagedDiffs = rawRemoteDiffs
		if out.UnstagedDiffs == nil {
			out.UnstagedDiffs = []DiffEntry{}
		}
	}

	// Scan exact staged payload for OutgoingWarnings when staged entries exist; otherwise scan changed working files.
	out.OutgoingWarnings = []SnapshotWarning{}
	out.UnchangedWarnings = []SnapshotWarning{}
	if len(stagedEntries) > 0 {
		stagedPathsSet := make(map[string]struct{}, len(stagedEntries))
		for _, st := range stagedEntries {
			stagedPathsSet[st.Path] = struct{}{}
			if st.ChangeKind == "deleted" {
				continue
			}
			raw, dErr := base64.StdEncoding.DecodeString(st.ContentB64)
			if dErr != nil {
				return 0, 0, dErr
			}
			out.OutgoingWarnings = append(out.OutgoingWarnings, ScanContentFindings(st.Path, raw, "outgoing")...)
		}
		for _, w := range out.Warnings {
			if _, ok := stagedPathsSet[w.Path]; !ok {
				w.Scope = "unchanged"
				out.UnchangedWarnings = append(out.UnchangedWarnings, w)
			}
		}
	} else {
		changedSet := make(map[string]struct{}, len(rawRemoteDiffs))
		for _, d := range rawRemoteDiffs {
			changedSet[d.Path] = struct{}{}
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
	}
	return len(stagedEntries), len(pendingCommits), nil
}
