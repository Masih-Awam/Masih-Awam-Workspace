package github

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
)

func sortedMapKeys(files map[string][]byte) []string {
	keys := make([]string, 0, len(files))
	for k := range files {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func isManagedPath(managed []string, p string) bool {
	return slices.Contains(managed, p)
}

func treesEqualForManaged(localFiles, remoteFiles map[string][]byte, managed []string) bool {
	if len(localFiles) == 0 {
		return false
	}
	for k, lv := range localFiles {
		rv, ok := remoteFiles[k]
		if !ok || !bytes.Equal(lv, rv) {
			return false
		}
	}
	for _, m := range managed {
		if _, lok := localFiles[m]; !lok {
			if _, rok := remoteFiles[m]; rok {
				return false
			}
		}
	}
	return true
}

func filterExportablePaths(paths []string) []string {
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		if _, reason := ValidateExportPath(p); reason == "" {
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out
}

func validateCompleteSnapshot(snap Snapshot) error {
	if len(snap.Unsupported) > 0 {
		return &ProviderError{
			Sentinel:   ErrUnsupportedEntry,
			StatusCode: http.StatusUnprocessableEntity,
			Code:       "github_incomplete_snapshot",
			Message:    fmt.Sprintf("Repository snapshot contains %d unsupported entries (e.g. %s) and cannot be imported or pulled losslessly.", len(snap.Unsupported), snap.Unsupported[0].Path),
		}
	}
	if len(snap.Warnings) > 0 {
		return &ProviderError{
			Sentinel:   ErrUnsupportedEntry,
			StatusCode: http.StatusUnprocessableEntity,
			Code:       "github_excluded_snapshot_entries",
			Message:    fmt.Sprintf("Repository snapshot contains %d excluded/unsafe entries (e.g. %s) and cannot be imported or pulled losslessly.", len(snap.Warnings), snap.Warnings[0].Path),
		}
	}
	for _, f := range snap.Files {
		if f.Executable {
			return &ProviderError{
				Sentinel:   ErrUnsupportedEntry,
				StatusCode: http.StatusUnprocessableEntity,
				Code:       "github_executable_mode_unsupported",
				Message:    fmt.Sprintf("Repository file %q has executable mode (100755), which is not preserved by Workspace source storage.", f.Path),
			}
		}
	}
	return nil
}

// resolveInstallationID verifies or resolves the actual GitHub App installation ID for repoID.
// Fails closed if installations cannot be listed, paginated bounds are exceeded, or repoID is not found.
func resolveInstallationID(ctx context.Context, p Provider, tok string, repoID, requestedInstID int64) (int64, error) {
	if repoID <= 0 {
		return 0, ErrForbidden
	}
	if requestedInstID > 0 {
		for page := 1; page <= 10; page++ {
			repos, total, err := p.ListInstallationRepos(ctx, tok, requestedInstID, page, MaxReposPerPage)
			if err != nil {
				return 0, err
			}
			for _, r := range repos {
				if r.ID == repoID {
					return requestedInstID, nil
				}
			}
			if len(repos) < MaxReposPerPage || page*MaxReposPerPage >= total {
				break
			}
		}
		return 0, &ProviderError{
			Sentinel:   ErrForbidden,
			StatusCode: http.StatusForbidden,
			Code:       "github_installation_mismatch",
			Message:    "Repository is not accessible under the specified GitHub App installation.",
		}
	}

	for instPage := 1; instPage <= 5; instPage++ {
		installs, instTotal, err := p.ListInstallations(ctx, tok, instPage, MaxReposPerPage)
		if err != nil {
			return 0, err
		}
		for _, inst := range installs {
			for repoPage := 1; repoPage <= 10; repoPage++ {
				repos, repoTotal, rErr := p.ListInstallationRepos(ctx, tok, inst.ID, repoPage, MaxReposPerPage)
				if rErr != nil {
					return 0, rErr
				}
				for _, r := range repos {
					if r.ID == repoID {
						return inst.ID, nil
					}
				}
				if len(repos) < MaxReposPerPage || repoPage*MaxReposPerPage >= repoTotal {
					break
				}
			}
		}
		if len(installs) < MaxReposPerPage || instPage*MaxReposPerPage >= instTotal {
			break
		}
	}
	return 0, &ProviderError{
		Sentinel:   ErrForbidden,
		StatusCode: http.StatusForbidden,
		Code:       "github_installation_not_authorized",
		Message:    "Repository is not accessible under any authorized GitHub App installation.",
	}
}

// stageLowCodeAssets writes assets into a staging directory so they can be committed atomically
// after SaveProjectWithRevision succeeds, or rolled back without leaving dangling files.
func stageLowCodeAssets(projectsDir, projectID string, assets map[string][]byte) (commit func() error, cleanup func(), err error) {
	if len(assets) == 0 || strings.TrimSpace(projectsDir) == "" {
		return func() error { return nil }, func() {}, nil
	}
	projDir := filepath.Join(projectsDir, projectID)
	if err := os.MkdirAll(projDir, 0o750); err != nil {
		return nil, nil, err
	}
	stageDir, err := os.MkdirTemp(projDir, ".tmp-assets-*")
	if err != nil {
		return nil, nil, err
	}
	cleanup = func() { _ = os.RemoveAll(stageDir) }
	for name, blob := range assets {
		if wErr := os.WriteFile(filepath.Join(stageDir, name), blob, 0o600); wErr != nil {
			cleanup()
			return nil, nil, wErr
		}
	}
	commit = func() error {
		targetDir := filepath.Join(projDir, "assets")
		if err := os.MkdirAll(targetDir, 0o750); err != nil {
			return err
		}
		for name, blob := range assets {
			if err := os.WriteFile(filepath.Join(targetDir, name), blob, 0o600); err != nil {
				return err
			}
		}
		cleanup()
		return nil
	}
	return commit, cleanup, nil
}

// ListInstallations lists GitHub App installations accessible to userID.
func (s *Service) ListInstallations(ctx context.Context, userID string, page, perPage int) ([]Installation, int, error) {
	ctx, cancel := s.trackUserContext(ctx, userID)
	defer cancel()
	tok, _, err := s.getValidToken(ctx, userID)
	if err != nil {
		return nil, 0, err
	}
	return s.provider.ListInstallations(ctx, tok, page, perPage)
}

// ListRepositories lists accessible repositories for installationID, optionally filtered by query.
func (s *Service) ListRepositories(ctx context.Context, userID string, installationID int64, query string, page, perPage int) ([]Repository, int, error) {
	ctx, cancel := s.trackUserContext(ctx, userID)
	defer cancel()
	tok, _, err := s.getValidToken(ctx, userID)
	if err != nil {
		return nil, 0, err
	}
	q := strings.ToLower(strings.TrimSpace(query))
	var repos []Repository
	var total int
	if page <= 0 || q != "" {
		// Fetch across pages (up to 1,000 repos) so searching/selecting works across large accounts.
		for p := 1; p <= 10; p++ {
			batch, batchTotal, err := s.provider.ListInstallationRepos(ctx, tok, installationID, p, MaxReposPerPage)
			if err != nil {
				return nil, 0, err
			}
			total = batchTotal
			repos = append(repos, batch...)
			if len(batch) < MaxReposPerPage || (total > 0 && len(repos) >= total) {
				break
			}
		}
		if total == 0 {
			total = len(repos)
		}
	} else {
		var err error
		repos, total, err = s.provider.ListInstallationRepos(ctx, tok, installationID, page, perPage)
		if err != nil {
			return nil, 0, err
		}
	}
	if q == "" {
		return repos, total, nil
	}
	filtered := make([]Repository, 0, len(repos))
	for _, r := range repos {
		if strings.Contains(strings.ToLower(r.FullName), q) || strings.Contains(strings.ToLower(r.Description), q) {
			filtered = append(filtered, r)
		}
	}
	return filtered, len(filtered), nil
}

// ListRepositoryBranches lists branches for an accessible repository by owner and name.
func (s *Service) ListRepositoryBranches(ctx context.Context, userID, owner, repo string) ([]Branch, error) {
	ctx, cancel := s.trackUserContext(ctx, userID)
	defer cancel()
	tok, _, err := s.getValidToken(ctx, userID)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(owner) == "" || strings.TrimSpace(repo) == "" {
		return nil, ErrInvalidInput
	}
	return s.provider.ListBranches(ctx, tok, strings.TrimSpace(owner), strings.TrimSpace(repo), 1, MaxReposPerPage)
}

type fileExistenceProvider interface {
	HasFile(ctx context.Context, accessToken, owner, repo, branch, filePath string) (bool, error)
}

// DetectRepositoryMode detects whether owner/repo at branch is a Low-Code bundle ("lowcode")
// or a regular source repository ("highcode").
func (s *Service) DetectRepositoryMode(ctx context.Context, userID, owner, repo, branch string) (string, error) {
	ctx, cancel := s.trackUserContext(ctx, userID)
	defer cancel()
	tok, _, err := s.getValidToken(ctx, userID)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(owner) == "" || strings.TrimSpace(repo) == "" {
		return "", ErrInvalidInput
	}
	if fp, ok := s.provider.(fileExistenceProvider); ok {
		hasManifest, err := fp.HasFile(ctx, tok, strings.TrimSpace(owner), strings.TrimSpace(repo), strings.TrimSpace(branch), "mawam-workspace.json")
		if err != nil {
			return "", err
		}
		if hasManifest {
			return "lowcode", nil
		}
		return "highcode", nil
	}
	return "highcode", nil
}

func (s *Service) ensureProjectUnlinkedForBinding(ctx context.Context, userID, projectID string) error {
	p, err := s.projects.ProjectByID(ctx, projectID)
	if err != nil {
		return err
	}
	if p.OwnerID != "" && p.OwnerID != userID {
		return ErrForbidden
	}
	existing, bErr := s.repo.GetGitHubBinding(ctx, projectID)
	if bErr == nil && existing != nil {
		return &ProviderError{
			Sentinel:   ErrConflict,
			StatusCode: http.StatusConflict,
			Code:       "github_project_already_linked",
			Message:    "Project is already linked to a GitHub repository. Unlink it first.",
		}
	}
	if bErr != nil && !errors.Is(bErr, domain.ErrNotFound) {
		return bErr
	}
	stagedCount, pendingCount, uErr := s.repo.HasUnresolvedGitHubScStateForProject(ctx, projectID)
	if uErr != nil {
		return uErr
	}
	if stagedCount > 0 || pendingCount > 0 {
		return &ProviderError{
			Sentinel:   ErrDirtyLocal,
			StatusCode: http.StatusConflict,
			Code:       "github_unresolved_source_control_state",
			Message:    "Unstage, commit, or push/resolve pending Source Control changes before linking or rebinding this repository.",
		}
	}
	return nil
}

func (s *Service) linkResolvedRepo(ctx context.Context, userID, projectID string, repo Repository, branch, linkIntent string, includeGenerated bool) (domain.GitHubProjectBinding, error) {
	if !ValidBranchName(branch) {
		return domain.GitHubProjectBinding{}, ErrInvalidInput
	}
	intent := strings.TrimSpace(linkIntent)
	if intent == "" {
		intent = "sync"
	}
	if intent != "sync" && intent != "export" && intent != "import" {
		return domain.GitHubProjectBinding{}, ErrInvalidInput
	}
	if err := s.ensureProjectUnlinkedForBinding(ctx, userID, projectID); err != nil {
		return domain.GitHubProjectBinding{}, err
	}
	conn, err := s.repo.GetGitHubConnection(ctx, userID)
	if err != nil {
		return domain.GitHubProjectBinding{}, ErrNotConnected
	}
	now := s.now()
	binding := domain.GitHubProjectBinding{
		ProjectID:        projectID,
		UserID:           userID,
		GitHubUserID:     conn.GitHubUserID,
		InstallationID:   repo.Installation,
		RepoID:           repo.ID,
		Owner:            repo.Owner,
		RepoName:         repo.Name,
		FullName:         repo.FullName,
		Private:          repo.Private,
		DefaultBranch:    repo.DefaultBranch,
		Branch:           branch,
		LinkIntent:       intent,
		IncludeGenerated: includeGenerated,
		Status:           "linked",
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	if err := s.repo.UpsertGitHubBinding(ctx, &binding); err != nil {
		return domain.GitHubProjectBinding{}, err
	}
	_ = s.recordAudit(ctx, projectID, userID, userID, "", "link", repo.ID, branch, 0, "", "", "ok", "Linked repository "+repo.FullName)
	return binding, nil
}

// CreateRepository creates a personal or organization repository (private by default) and optionally links projectID.
// If creation succeeds but linking fails, it returns the created repository so the caller can recover without duplicate creation.
func (s *Service) CreateRepository(ctx context.Context, userID, projectID string, req CreateRepoRequest) (CreateRepoResult, error) {
	ctx, cancel := s.trackUserContext(ctx, userID)
	defer cancel()
	if projectID != "" {
		unlock := s.lockProject(projectID)
		defer unlock()
		if err := s.ensureProjectUnlinkedForBinding(ctx, userID, projectID); err != nil {
			return CreateRepoResult{}, err
		}
	}

	tok, conn, err := s.getValidToken(ctx, userID)
	if err != nil {
		return CreateRepoResult{}, err
	}
	if strings.TrimSpace(req.Name) == "" {
		return CreateRepoResult{}, &ProviderError{Sentinel: ErrInvalidInput, StatusCode: http.StatusBadRequest, Code: "github_invalid_repo_name", Message: "Repository name is required."}
	}

	var repo Repository
	ownerType := strings.ToLower(strings.TrimSpace(req.OwnerType))
	if ownerType == "org" || (req.Owner != "" && !strings.EqualFold(req.Owner, conn.GitHubLogin)) {
		if strings.TrimSpace(req.Owner) == "" {
			return CreateRepoResult{}, &ProviderError{Sentinel: ErrInvalidInput, StatusCode: http.StatusBadRequest, Code: "github_invalid_org", Message: "Organization login is required."}
		}
		repo, err = s.provider.CreateOrgRepo(ctx, tok, req.Owner, req)
	} else {
		repo, err = s.provider.CreateUserRepo(ctx, tok, req)
	}
	if err != nil {
		return CreateRepoResult{}, err
	}

	res := CreateRepoResult{Repository: repo}
	if projectID != "" {
		branch := strings.TrimSpace(req.Branch)
		if branch == "" {
			branch = repo.DefaultBranch
		}
		resolvedInstID, instErr := resolveInstallationID(ctx, s.provider, tok, repo.ID, req.InstallationID)
		if instErr != nil {
			res.Warning = fmt.Sprintf("Repository %s was created on GitHub, but linking failed: %s", repo.FullName, instErr.Error())
			return res, nil
		}
		repo.Installation = resolvedInstID
		binding, linkErr := s.linkResolvedRepo(ctx, userID, projectID, repo, branch, "export", false)
		if linkErr != nil {
			res.Warning = fmt.Sprintf("Repository %s was created on GitHub, but linking failed: %s", repo.FullName, linkErr.Error())
		} else {
			res.Linked = true
			res.Binding = &binding
		}
	}
	return res, nil
}

// ListBranches lists branches of the bound GitHub repository.
func (s *Service) ListBranches(ctx context.Context, userID, projectID string) ([]Branch, error) {
	ctx, cancel := s.trackUserContext(ctx, userID)
	defer cancel()
	_, binding, tok, _, _, err := s.loadAuthorizedBoundProject(ctx, userID, projectID)
	if err != nil {
		return nil, err
	}
	return s.provider.ListBranches(ctx, tok, binding.Owner, binding.RepoName, 1, 100)
}

// CreateBranch creates a new branch on GitHub from the current branch head and switches the binding to it.
func (s *Service) CreateBranch(ctx context.Context, userID, projectID, newBranch, fromBranch, actorID, credID string, authorize AuthorizeTargetFunc) (Branch, error) {
	return s.CreateBranchPinned(ctx, userID, projectID, newBranch, fromBranch, 0, actorID, credID, authorize)
}

// CreateBranchPinned creates a new branch on GitHub after verifying expectedRepoID if provided.
func (s *Service) CreateBranchPinned(ctx context.Context, userID, projectID, newBranch, fromBranch string, expectedRepoID int64, actorID, credID string, authorize AuthorizeTargetFunc) (Branch, error) {
	ctx, cancel := s.trackUserContext(ctx, userID)
	defer cancel()
	unlock := s.lockProject(projectID)
	defer unlock()

	_, binding, tok, ghUID, instID, err := s.loadAuthorizedBoundProject(ctx, userID, projectID)
	if err != nil {
		return Branch{}, err
	}
	if err := s.ensureNoStagedOrPending(ctx, userID, projectID, binding, "creating a branch"); err != nil {
		return Branch{}, err
	}
	if expectedRepoID > 0 && expectedRepoID != binding.RepoID {
		return Branch{}, ErrRepoIdentityChanged
	}
	baseBranch := strings.TrimSpace(fromBranch)
	if baseBranch == "" {
		baseBranch = binding.Branch
	}
	fromSHA, err := s.provider.GetBranchHead(ctx, tok, binding.Owner, binding.RepoName, baseBranch)
	if err != nil {
		return Branch{}, err
	}
	if authorize != nil {
		if authErr := authorize(AuthorizedTarget{
			GitHubUserID:   ghUID,
			InstallationID: instID,
			RepoID:         binding.RepoID,
			Branch:         newBranch,
			BaseBranch:     baseBranch,
			RemoteHead:     fromSHA,
		}); authErr != nil {
			return Branch{}, authErr
		}
	}
	br, err := s.provider.CreateBranch(ctx, tok, binding.Owner, binding.RepoName, newBranch, fromSHA)
	if err != nil {
		return Branch{}, err
	}
	now := s.now()
	if baseBranch != binding.Branch || fromSHA != binding.LastSyncedCommitSHA {
		binding.LastSyncedCommitSHA = ""
		binding.LastSyncedLocalRev = 0
		binding.LastSyncedDigest = ""
		binding.ManagedPaths = nil
		binding.Status = "linked"
	}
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
	return s.SwitchBranchPinned(ctx, userID, projectID, branch, 0, dirtyLocal, allowUnsynced)
}

// SwitchBranchPinned switches the bound branch after verifying expectedRepoID if provided.
func (s *Service) SwitchBranchPinned(ctx context.Context, userID, projectID, branch string, expectedRepoID int64, dirtyLocal, allowUnsynced bool) (domain.GitHubProjectBinding, error) {
	ctx, cancel := s.trackUserContext(ctx, userID)
	defer cancel()
	unlock := s.lockProject(projectID)
	defer unlock()

	if dirtyLocal {
		return domain.GitHubProjectBinding{}, ErrDirtyLocal
	}
	if !ValidBranchName(branch) {
		return domain.GitHubProjectBinding{}, ErrInvalidInput
	}
	p, binding, tok, _, _, err := s.loadAuthorizedBoundProject(ctx, userID, projectID)
	if err != nil {
		return domain.GitHubProjectBinding{}, err
	}
	if err := s.ensureNoStagedOrPending(ctx, userID, projectID, binding, "switching branches"); err != nil {
		return domain.GitHubProjectBinding{}, err
	}
	if expectedRepoID > 0 && expectedRepoID != binding.RepoID {
		return domain.GitHubProjectBinding{}, ErrRepoIdentityChanged
	}
	localFiles, _, localDigest, _, err := s.loadLocalPortableTree(ctx, p, false)
	if err != nil {
		return domain.GitHubProjectBinding{}, err
	}
	hasLocalUnsynced := (binding.LastSyncedDigest == "" && len(localFiles) > 0) ||
		(binding.LastSyncedDigest != "" && localDigest != binding.LastSyncedDigest)
	if !allowUnsynced && hasLocalUnsynced {
		return domain.GitHubProjectBinding{}, &ProviderError{
			Sentinel:   ErrDirtyLocal,
			StatusCode: http.StatusConflict,
			Code:       "github_unsynced_local",
			Message:    "Local project has unsynced changes relative to the last synced baseline. Commit & push or confirm branch switch.",
		}
	}
	if err := s.ensureNoStagedOrPending(ctx, userID, projectID, binding, "switching branches"); err != nil {
		return domain.GitHubProjectBinding{}, err
	}
	if _, err := s.provider.GetBranchHead(ctx, tok, binding.Owner, binding.RepoName, branch); err != nil {
		return domain.GitHubProjectBinding{}, err
	}
	if branch != binding.Branch {
		binding.LastSyncedCommitSHA = ""
		binding.LastSyncedLocalRev = 0
		binding.LastSyncedDigest = ""
		binding.ManagedPaths = nil
		binding.Status = "linked"
	}
	binding.Branch = branch
	binding.UpdatedAt = s.now()
	if err := s.repo.UpsertGitHubBinding(ctx, binding); err != nil {
		return domain.GitHubProjectBinding{}, err
	}
	return *binding, nil
}

// CreatePullRequest opens a pull request on GitHub from head into base.
func (s *Service) CreatePullRequest(ctx context.Context, userID, projectID string, req CreatePRRequest, actorID, credID string, authorize AuthorizeTargetFunc) (PullRequest, error) {
	ctx, cancel := s.trackUserContext(ctx, userID)
	defer cancel()
	unlock := s.lockProject(projectID)
	defer unlock()

	_, binding, tok, ghUID, instID, err := s.loadAuthorizedBoundProject(ctx, userID, projectID)
	if err != nil {
		return PullRequest{}, err
	}
	if req.ExpectedRepoID > 0 && req.ExpectedRepoID != binding.RepoID {
		return PullRequest{}, ErrRepoIdentityChanged
	}
	if strings.TrimSpace(req.Head) == "" {
		req.Head = binding.Branch
	}
	if strings.TrimSpace(req.Base) == "" {
		req.Base = binding.DefaultBranch
	}
	if authorize != nil {
		if authErr := authorize(AuthorizedTarget{
			GitHubUserID:   ghUID,
			InstallationID: instID,
			RepoID:         binding.RepoID,
			Branch:         req.Head,
			BaseBranch:     req.Base,
		}); authErr != nil {
			return PullRequest{}, authErr
		}
	}
	pr, err := s.provider.CreatePullRequest(ctx, tok, binding.Owner, binding.RepoName, req)
	if err != nil {
		return PullRequest{}, err
	}
	_ = s.recordAudit(ctx, projectID, userID, actorOrUser(actorID, userID), credID, "create_pr", binding.RepoID, req.Head, 0, "", "", "ok", fmt.Sprintf("Opened PR #%d", pr.Number))
	return pr, nil
}

// FileDiffDTO describes local vs remote content for a single file in a linked GitHub project.
type FileDiffDTO struct {
	Path          string `json:"path"`
	Status        string `json:"status"` // "added" | "modified" | "deleted" | "unchanged"
	Binary        bool   `json:"binary,omitempty"`
	LocalContent  string `json:"localContent"`
	RemoteContent string `json:"remoteContent"`
	RemoteHeadSHA string `json:"remoteHeadSha,omitempty"`
	LocalRevision int64  `json:"localRevision"`
	Branch        string `json:"branch,omitempty"`
	RepoID        int64  `json:"repoId,omitempty"`
	OriginalLabel string `json:"originalLabel,omitempty"`
	ModifiedLabel string `json:"modifiedLabel,omitempty"`
}

func isBinaryContent(b []byte) bool {
	return len(b) > 0 && (bytes.IndexByte(b, 0) >= 0 || !utf8.Valid(b))
}

func gitBlobSHA1(content []byte) string {
	h := sha1.New()
	_, _ = h.Write([]byte("blob "))
	_, _ = h.Write([]byte(strconv.Itoa(len(content))))
	_, _ = h.Write([]byte{0})
	_, _ = h.Write(content)
	return hex.EncodeToString(h.Sum(nil))
}

func computeDiffsFromTreeSHAs(localFiles map[string][]byte, remoteEntries map[string]TreeEntryMeta, managedPaths []string) []DiffEntry {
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
		r, rok := remoteEntries[p]
		switch {
		case lok && !rok:
			out = append(out, DiffEntry{Path: p, Status: "added", Binary: isBinaryBytes(l), Warning: ScanContentWarnings(p, l)})
		case !lok && rok && isManagedPath(managedPaths, p):
			out = append(out, DiffEntry{Path: p, Status: "deleted"})
		case lok && rok && gitBlobSHA1(l) != r.SHA:
			out = append(out, DiffEntry{Path: p, Status: "modified", Binary: isBinaryBytes(l), Warning: ScanContentWarnings(p, l)})
		}
	}
	return out
}

// ProjectFileDiff returns the local vs remote content for a single exportable file path.
func (s *Service) ProjectFileDiff(ctx context.Context, userID, projectID, targetPath string) (FileDiffDTO, error) {
	return s.ProjectFileDiffPinned(ctx, userID, projectID, targetPath, "", 0)
}

// ProjectFileDiffPinned returns the local vs remote content for a single exportable file path,
// rejecting stale local revisions or remote branch heads when expected values are provided.
func (s *Service) ProjectFileDiffPinned(ctx context.Context, userID, projectID, targetPath, expectedRemoteHead string, expectedLocalRev int64) (FileDiffDTO, error) {
	ctx, cancel := s.trackUserContext(ctx, userID)
	defer cancel()

	cleanPath, reason := ValidateExportPath(targetPath)
	if cleanPath == "" || reason != "" {
		return FileDiffDTO{}, &ProviderError{
			Sentinel:   ErrInvalidInput,
			StatusCode: http.StatusBadRequest,
			Code:       "invalid_path",
			Message:    "Invalid or non-exportable file path.",
		}
	}

	p, binding, tok, _, _, err := s.loadAuthorizedBoundProject(ctx, userID, projectID)
	if err != nil {
		return FileDiffDTO{}, err
	}
	localFiles, localRev, _, _, err := s.loadLocalPortableTree(ctx, p, false)
	if err != nil {
		return FileDiffDTO{}, err
	}
	if expectedLocalRev > 0 && expectedLocalRev != localRev {
		return FileDiffDTO{}, &ProviderError{
			Sentinel:   ErrConflict,
			StatusCode: http.StatusConflict,
			Code:       "github_stale_diff_state",
			Message:    "Local project revision changed since status was loaded. Refresh Source Control and try again.",
		}
	}

	headSHA, hErr := s.provider.GetBranchHead(ctx, tok, binding.Owner, binding.RepoName, binding.Branch)
	isEmpty := errors.Is(hErr, ErrEmptyRepo)
	if hErr != nil && !isEmpty {
		return FileDiffDTO{}, hErr
	}
	if isEmpty {
		headSHA = ""
	}
	if strings.TrimSpace(expectedRemoteHead) != "" && expectedRemoteHead != headSHA {
		return FileDiffDTO{}, &ProviderError{
			Sentinel:   ErrConflict,
			StatusCode: http.StatusConflict,
			Code:       "github_stale_diff_state",
			Message:    "Remote branch head changed since status was loaded. Refresh Source Control and try again.",
		}
	}

	var remoteBytes []byte
	var hasRemote bool
	if headSHA != "" {
		if tp, ok := s.provider.(TreeMetadataProvider); ok {
			treeSnap, tErr := tp.FetchTreeEntries(ctx, tok, binding.Owner, binding.RepoName, headSHA)
			if tErr != nil {
				return FileDiffDTO{}, tErr
			}
			if meta, exists := treeSnap.Entries[cleanPath]; exists {
				blob, bErr := tp.FetchBlob(ctx, tok, binding.Owner, binding.RepoName, meta.SHA)
				if bErr != nil {
					return FileDiffDTO{}, bErr
				}
				remoteBytes = blob
				hasRemote = true
			}
		} else {
			snap, sErr := s.provider.FetchSnapshot(ctx, tok, binding.Owner, binding.RepoName, headSHA)
			if sErr != nil {
				return FileDiffDTO{}, sErr
			}
			for _, f := range snap.Files {
				if f.Path == cleanPath {
					remoteBytes = f.Content
					hasRemote = true
					break
				}
			}
		}
	}

	localBytes, hasLocal := localFiles[cleanPath]
	status := "unchanged"
	switch {
	case hasLocal && !hasRemote:
		status = "added"
	case !hasLocal && hasRemote:
		status = "deleted"
	case hasLocal && hasRemote && !bytes.Equal(localBytes, remoteBytes):
		status = "modified"
	}

	binary := isBinaryContent(localBytes) || isBinaryContent(remoteBytes)
	out := FileDiffDTO{
		Path:          cleanPath,
		Status:        status,
		Binary:        binary,
		RemoteHeadSHA: headSHA,
		LocalRevision: localRev,
		Branch:        binding.Branch,
		RepoID:        binding.RepoID,
	}
	if !binary {
		out.LocalContent = string(localBytes)
		out.RemoteContent = string(remoteBytes)
	}
	return out, nil
}
