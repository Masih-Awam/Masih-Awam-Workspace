package github

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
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

// resolveInstallationID verifies or resolves the actual GitHub App installation ID for repoID.
func resolveInstallationID(ctx context.Context, p Provider, tok string, repoID, requestedInstID int64) (int64, error) {
	if requestedInstID > 0 {
		repos, _, err := p.ListInstallationRepos(ctx, tok, requestedInstID, 1, MaxReposPerPage)
		if err == nil {
			for _, r := range repos {
				if r.ID == repoID {
					return requestedInstID, nil
				}
			}
		}
	}
	installs, _, err := p.ListInstallations(ctx, tok, 1, 50)
	if err != nil {
		return requestedInstID, nil
	}
	for _, inst := range installs {
		repos, _, rErr := p.ListInstallationRepos(ctx, tok, inst.ID, 1, MaxReposPerPage)
		if rErr != nil {
			continue
		}
		for _, r := range repos {
			if r.ID == repoID {
				return inst.ID, nil
			}
		}
	}
	if requestedInstID > 0 {
		return 0, &ProviderError{
			Sentinel:   ErrForbidden,
			StatusCode: http.StatusForbidden,
			Code:       "github_installation_mismatch",
			Message:    "Repository is not accessible under the specified GitHub App installation.",
		}
	}
	return 0, nil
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
	repos, total, err := s.provider.ListInstallationRepos(ctx, tok, installationID, page, perPage)
	if err != nil {
		return nil, 0, err
	}
	q := strings.ToLower(strings.TrimSpace(query))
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

// CreateRepository creates a personal or organization repository (private by default) and optionally links projectID.
// If creation succeeds but linking fails, it returns the created repository so the caller can recover without duplicate creation.
func (s *Service) CreateRepository(ctx context.Context, userID, projectID string, req CreateRepoRequest) (CreateRepoResult, error) {
	ctx, cancel := s.trackUserContext(ctx, userID)
	defer cancel()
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
