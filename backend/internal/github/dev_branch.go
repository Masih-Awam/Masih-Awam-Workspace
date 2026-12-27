package github

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
)

var githubLoginRe = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,37}[A-Za-z0-9])?$`)

// CanonicalDevBranch returns the canonical per-user development branch `dev/<username>`
// validated from a trusted GitHub account login (never a display name or `dev:<username>`).
func CanonicalDevBranch(githubLogin string) (string, error) {
	login := strings.TrimSpace(githubLogin)
	if login == "" || login != githubLogin || strings.Contains(login, ":") || !githubLoginRe.MatchString(login) {
		return "", &ProviderError{
			Sentinel:   ErrInvalidInput,
			StatusCode: http.StatusBadRequest,
			Code:       "github_invalid_login",
			Message:    "Authenticated GitHub login is missing or invalid for canonical dev/<username> branch.",
		}
	}
	branch := "dev/" + login
	if !ValidBranchName(branch) {
		return "", &ProviderError{
			Sentinel:   ErrInvalidInput,
			StatusCode: http.StatusBadRequest,
			Code:       "github_invalid_branch",
			Message:    fmt.Sprintf("Invalid canonical dev branch %q.", branch),
		}
	}
	return branch, nil
}

// EnsureDevBranchRequest configures idempotent creation/reuse of the user's `dev/<username>` branch.
type EnsureDevBranchRequest struct {
	BaseBranch       string              `json:"baseBranch,omitempty"`
	ExpectedLocalRev int64               `json:"expectedLocalRevision,omitempty"`
	ActorID          string              `json:"-"`
	CredentialID     string              `json:"-"`
	Authorize        AuthorizeTargetFunc `json:"-"`
}

// EnsureDevBranchResult describes the resolved, authorized per-user development branch state.
type EnsureDevBranchResult struct {
	ProjectID           string `json:"projectId"`
	GitHubLogin         string `json:"githubLogin"`
	Branch              string `json:"branch"`
	BaseBranch          string `json:"baseBranch,omitempty"`
	Created             bool   `json:"created"`
	Reused              bool   `json:"reused"`
	Bound               bool   `json:"bound"`
	EmptyRemote         bool   `json:"emptyRemote,omitempty"`
	RemoteHeadSHA       string `json:"remoteHeadSha,omitempty"`
	LocalRevision       int64  `json:"localRevision"`
	Behind              bool   `json:"behind,omitempty"`
	Diverged            bool   `json:"diverged,omitempty"`
	AuthoringMode       string `json:"authoringMode"`
	AssetSyncLimitation string `json:"assetSyncLimitation,omitempty"`
}

// EnsureUserDevBranch resolves the authenticated user's GitHub login from the trusted connection,
// creates `dev/<username>` from the authorized base branch if missing (or reuses it if present),
// and binds/syncs the project safely without force-pushing or clobbering dirty local changes.
func (s *Service) EnsureUserDevBranch(ctx context.Context, userID, projectID string, req EnsureDevBranchRequest) (EnsureDevBranchResult, error) {
	ctx, cancel := s.trackUserContext(ctx, userID)
	defer cancel()
	unlock := s.lockProject(projectID)
	defer unlock()

	if err := s.ensureNoSyncRecoveryRequired(projectID); err != nil {
		return EnsureDevBranchResult{}, err
	}
	p, binding, tok, ghUID, instID, err := s.loadAuthorizedBoundProject(ctx, userID, projectID)
	if err != nil {
		return EnsureDevBranchResult{}, err
	}
	conn, err := s.repo.GetGitHubConnection(ctx, userID)
	if err != nil {
		return EnsureDevBranchResult{}, ErrNotConnected
	}
	targetBranch, err := CanonicalDevBranch(conn.GitHubLogin)
	if err != nil {
		return EnsureDevBranchResult{}, err
	}

	mode := domain.NormalizeAuthoringMode(p.AuthoringMode)
	assetNote := ""
	if mode == domain.AuthoringModeLowCode {
		assetNote = "Low-Code model+asset bundle push to dev/<username> is supported; pulling or switching to asset-bearing Low-Code snapshots remains explicitly blocked (github_non_atomic_assets_pull)."
	}

	localFiles, localRev, localDigest, _, err := s.loadLocalPortableTree(ctx, p, false)
	if err != nil {
		return EnsureDevBranchResult{}, err
	}
	if req.ExpectedLocalRev > 0 && localRev != req.ExpectedLocalRev {
		return EnsureDevBranchResult{}, &ProviderError{
			Sentinel: ErrConflict, StatusCode: http.StatusConflict,
			Code: "github_local_revision_conflict", Message: "Local project revision changed concurrently.",
		}
	}
	hasDirtyLocal := (binding.LastSyncedDigest == "" && len(localFiles) > 0) ||
		(binding.LastSyncedDigest != "" && localDigest != binding.LastSyncedDigest)

	baseBranch := strings.TrimSpace(req.BaseBranch)
	if baseBranch == "" {
		baseBranch = strings.TrimSpace(binding.DefaultBranch)
	}
	if baseBranch == "" {
		repoInfo, rErr := s.provider.GetRepo(ctx, tok, binding.Owner, binding.RepoName)
		if rErr == nil && strings.TrimSpace(repoInfo.DefaultBranch) != "" {
			baseBranch = strings.TrimSpace(repoInfo.DefaultBranch)
		}
	}
	if baseBranch == "" {
		baseBranch = "main"
	}

	headSHA, hErr := s.provider.GetBranchHead(ctx, tok, binding.Owner, binding.RepoName, targetBranch)
	if errors.Is(hErr, ErrEmptyRepo) {
		if req.Authorize != nil {
			if aErr := req.Authorize(AuthorizedTarget{
				GitHubUserID: ghUID, InstallationID: instID, RepoID: binding.RepoID,
				Branch: targetBranch, BaseBranch: baseBranch, LocalRev: localRev, IsEmptyRemote: true,
			}); aErr != nil {
				return EnsureDevBranchResult{}, aErr
			}
		}
		now := s.now()
		binding.Branch = targetBranch
		binding.LastSyncedCommitSHA = ""
		binding.LastSyncedDigest = ""
		binding.LastSyncedLocalRev = localRev
		binding.UpdatedAt = now
		if err := s.repo.UpsertGitHubBinding(ctx, binding); err != nil {
			return EnsureDevBranchResult{}, err
		}
		_ = s.recordAudit(ctx, projectID, userID, actorOrUser(req.ActorID, userID), req.CredentialID, "ensure_dev_branch", binding.RepoID, targetBranch, localRev, "", "", "ok", "Bound empty repository to "+targetBranch)
		return EnsureDevBranchResult{
			ProjectID: projectID, GitHubLogin: conn.GitHubLogin, Branch: targetBranch, BaseBranch: baseBranch,
			Bound: true, EmptyRemote: true, LocalRevision: localRev, AuthoringMode: mode, AssetSyncLimitation: assetNote,
		}, nil
	}

	if hErr == nil {
		// Target dev/<username> branch already exists on remote: reuse it safely.
		if binding.Branch == targetBranch {
			behind := binding.LastSyncedCommitSHA != "" && headSHA != binding.LastSyncedCommitSHA
			diverged := behind && hasDirtyLocal
			return EnsureDevBranchResult{
				ProjectID: projectID, GitHubLogin: conn.GitHubLogin, Branch: targetBranch, BaseBranch: baseBranch,
				Reused: true, Bound: true, RemoteHeadSHA: headSHA, LocalRevision: localRev,
				Behind: behind, Diverged: diverged, AuthoringMode: mode, AssetSyncLimitation: assetNote,
			}, nil
		}
		if err := s.ensureNoStagedOrPending(ctx, userID, projectID, binding, "switching to dev branch"); err != nil {
			return EnsureDevBranchResult{}, err
		}
		if hasDirtyLocal {
			return EnsureDevBranchResult{}, &ProviderError{
				Sentinel: ErrConflict, StatusCode: http.StatusConflict,
				Code: "github_dirty_workspace", Message: fmt.Sprintf("Commit, push, or discard dirty local changes on %q before switching to existing branch %q.", binding.Branch, targetBranch),
			}
		}
		if req.Authorize != nil {
			if aErr := req.Authorize(AuthorizedTarget{
				GitHubUserID: ghUID, InstallationID: instID, RepoID: binding.RepoID,
				Branch: targetBranch, BaseBranch: baseBranch, LocalRev: localRev, RemoteHead: headSHA,
			}); aErr != nil {
				return EnsureDevBranchResult{}, aErr
			}
		}
		now := s.now()
		binding.Branch = targetBranch
		binding.LastSyncedCommitSHA = ""
		binding.LastSyncedLocalRev = 0
		binding.LastSyncedDigest = ""
		binding.ManagedPaths = nil
		binding.Status = "linked"
		binding.UpdatedAt = now
		if err := s.repo.UpsertGitHubBinding(ctx, binding); err != nil {
			return EnsureDevBranchResult{}, err
		}
		_ = s.recordAudit(ctx, projectID, userID, actorOrUser(req.ActorID, userID), req.CredentialID, "ensure_dev_branch", binding.RepoID, targetBranch, localRev, "", headSHA, "ok", "Reused existing dev branch "+targetBranch)
		return EnsureDevBranchResult{
			ProjectID: projectID, GitHubLogin: conn.GitHubLogin, Branch: targetBranch, BaseBranch: baseBranch,
			Reused: true, Bound: true, RemoteHeadSHA: headSHA, LocalRevision: localRev, Behind: true,
			AuthoringMode: mode, AssetSyncLimitation: assetNote,
		}, nil
	}
	if !errors.Is(hErr, ErrNotFound) {
		return EnsureDevBranchResult{}, hErr
	}

	// Branch dev/<username> does not exist yet. Check for `refs/heads/dev` namespace collision first.
	if _, devErr := s.provider.GetBranchHead(ctx, tok, binding.Owner, binding.RepoName, "dev"); devErr == nil {
		return EnsureDevBranchResult{}, &ProviderError{
			Sentinel: ErrConflict, StatusCode: http.StatusConflict,
			Code:    "github_dev_branch_namespace_conflict",
			Message: fmt.Sprintf("Cannot create %q because remote branch \"dev\" already occupies the refs/heads/dev Git ref namespace.", targetBranch),
		}
	}

	if err := s.ensureNoStagedOrPending(ctx, userID, projectID, binding, "creating dev branch"); err != nil {
		return EnsureDevBranchResult{}, err
	}
	baseSHA, err := s.provider.GetBranchHead(ctx, tok, binding.Owner, binding.RepoName, baseBranch)
	if err != nil {
		return EnsureDevBranchResult{}, err
	}
	if binding.LastSyncedCommitSHA != "" && binding.Branch == baseBranch && baseSHA != binding.LastSyncedCommitSHA {
		return EnsureDevBranchResult{}, &ProviderError{
			Sentinel: ErrDiverged, StatusCode: http.StatusConflict,
			Code:    "github_diverged",
			Message: fmt.Sprintf("Remote base branch %q moved from %s to %s; reconcile divergence before creating %q.", baseBranch, binding.LastSyncedCommitSHA[:min(8, len(binding.LastSyncedCommitSHA))], baseSHA[:min(8, len(baseSHA))], targetBranch),
		}
	}
	if req.Authorize != nil {
		if aErr := req.Authorize(AuthorizedTarget{
			GitHubUserID: ghUID, InstallationID: instID, RepoID: binding.RepoID,
			Branch: targetBranch, BaseBranch: baseBranch, LocalRev: localRev, RemoteHead: baseSHA,
		}); aErr != nil {
			return EnsureDevBranchResult{}, aErr
		}
	}

	br, err := s.provider.CreateBranch(ctx, tok, binding.Owner, binding.RepoName, targetBranch, baseSHA)
	if err != nil {
		return EnsureDevBranchResult{}, err
	}
	now := s.now()
	if baseBranch != binding.Branch || baseSHA != binding.LastSyncedCommitSHA {
		binding.LastSyncedCommitSHA = baseSHA
	}
	binding.Branch = br.Name
	binding.UpdatedAt = now
	if err := s.repo.UpsertGitHubBinding(ctx, binding); err != nil {
		return EnsureDevBranchResult{}, err
	}
	_ = s.recordAudit(ctx, projectID, userID, actorOrUser(req.ActorID, userID), req.CredentialID, "ensure_dev_branch", binding.RepoID, br.Name, localRev, baseSHA, br.CommitSHA, "ok", "Created per-user dev branch "+br.Name+" from "+baseBranch)

	return EnsureDevBranchResult{
		ProjectID: projectID, GitHubLogin: conn.GitHubLogin, Branch: br.Name, BaseBranch: baseBranch,
		Created: true, Bound: true, RemoteHeadSHA: br.CommitSHA, LocalRevision: localRev,
		AuthoringMode: mode, AssetSyncLimitation: assetNote,
	}, nil
}
