package github

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

type apiRepo struct {
	ID            int64  `json:"id"`
	NodeID        string `json:"node_id"`
	Name          string `json:"name"`
	FullName      string `json:"full_name"`
	Description   string `json:"description"`
	Private       bool   `json:"private"`
	Archived      bool   `json:"archived"`
	DefaultBranch string `json:"default_branch"`
	HTMLURL       string `json:"html_url"`
	Owner         struct {
		Login string `json:"login"`
		Type  string `json:"type"`
	} `json:"owner"`
	Permissions struct {
		Admin bool `json:"admin"`
		Push  bool `json:"push"`
		Pull  bool `json:"pull"`
	} `json:"permissions"`
}

func (r apiRepo) toDTO(installationID int64) Repository {
	defBranch := r.DefaultBranch
	if defBranch == "" {
		defBranch = "main"
	}
	return Repository{
		ID:            r.ID,
		NodeID:        r.NodeID,
		Owner:         r.Owner.Login,
		OwnerType:     r.Owner.Type,
		Name:          r.Name,
		FullName:      r.FullName,
		Description:   r.Description,
		Private:       r.Private,
		Archived:      r.Archived,
		DefaultBranch: defBranch,
		HTMLURL:       r.HTMLURL,
		Installation:  installationID,
		CanPush:       r.Permissions.Push || r.Permissions.Admin,
		CanAdmin:      r.Permissions.Admin,
	}
}

// ListInstallations lists GitHub App installations accessible to the user's OAuth token.
func (c *Client) ListInstallations(ctx context.Context, accessToken string, page, perPage int) ([]Installation, int, error) {
	page, perPage = clampPagination(page, perPage)
	var raw struct {
		TotalCount    int `json:"total_count"`
		Installations []struct {
			ID                  int64  `json:"id"`
			HTMLURL             string `json:"html_url"`
			RepositorySelection string `json:"repository_selection"`
			Account             struct {
				Login     string `json:"login"`
				Type      string `json:"type"`
				AvatarURL string `json:"avatar_url"`
			} `json:"account"`
		} `json:"installations"`
	}
	path := fmt.Sprintf("/user/installations?page=%d&per_page=%d", page, perPage)
	if _, _, err := c.doAPIJSON(ctx, http.MethodGet, path, accessToken, nil, &raw); err != nil {
		return nil, 0, err
	}
	out := make([]Installation, 0, len(raw.Installations))
	for _, inst := range raw.Installations {
		out = append(out, Installation{
			ID:          inst.ID,
			AccountType: inst.Account.Type,
			Account:     inst.Account.Login,
			AvatarURL:   inst.Account.AvatarURL,
			HTMLURL:     inst.HTMLURL,
			RepoSelect:  inst.RepositorySelection,
		})
	}
	return out, raw.TotalCount, nil
}

// ListInstallationRepos lists repositories accessible to the user under installationID.
func (c *Client) ListInstallationRepos(ctx context.Context, accessToken string, installationID int64, page, perPage int) ([]Repository, int, error) {
	if installationID <= 0 {
		return nil, 0, ErrInvalidInput
	}
	page, perPage = clampPagination(page, perPage)
	var raw struct {
		TotalCount   int       `json:"total_count"`
		Repositories []apiRepo `json:"repositories"`
	}
	path := fmt.Sprintf("/user/installations/%d/repositories?page=%d&per_page=%d", installationID, page, perPage)
	if _, _, err := c.doAPIJSON(ctx, http.MethodGet, path, accessToken, nil, &raw); err != nil {
		return nil, 0, err
	}
	out := make([]Repository, 0, len(raw.Repositories))
	for _, r := range raw.Repositories {
		out = append(out, r.toDTO(installationID))
	}
	return out, raw.TotalCount, nil
}

// GetRepo fetches metadata for owner/repo using the user's OAuth token.
func (c *Client) GetRepo(ctx context.Context, accessToken, owner, repo string) (Repository, error) {
	var raw apiRepo
	path := fmt.Sprintf("/repos/%s/%s", url.PathEscape(owner), url.PathEscape(repo))
	if _, _, err := c.doAPIJSON(ctx, http.MethodGet, path, accessToken, nil, &raw); err != nil {
		return Repository{}, err
	}
	return raw.toDTO(0), nil
}

// CreateUserRepo creates a repository under the authenticated user's personal account.
func (c *Client) CreateUserRepo(ctx context.Context, accessToken string, req CreateRepoRequest) (Repository, error) {
	private := true
	if req.Private != nil {
		private = *req.Private
	}
	payload := map[string]any{
		"name":        strings.TrimSpace(req.Name),
		"description": strings.TrimSpace(req.Description),
		"private":     private,
		"auto_init":   false,
	}
	var raw apiRepo
	if _, _, err := c.doAPIJSON(ctx, http.MethodPost, "/user/repos", accessToken, payload, &raw); err != nil {
		return Repository{}, err
	}
	return raw.toDTO(0), nil
}

// CreateOrgRepo creates a repository under an organization where the user and app have permission.
func (c *Client) CreateOrgRepo(ctx context.Context, accessToken, org string, req CreateRepoRequest) (Repository, error) {
	private := true
	if req.Private != nil {
		private = *req.Private
	}
	payload := map[string]any{
		"name":        strings.TrimSpace(req.Name),
		"description": strings.TrimSpace(req.Description),
		"private":     private,
		"auto_init":   false,
	}
	var raw apiRepo
	path := fmt.Sprintf("/orgs/%s/repos", url.PathEscape(org))
	if _, _, err := c.doAPIJSON(ctx, http.MethodPost, path, accessToken, payload, &raw); err != nil {
		return Repository{}, err
	}
	return raw.toDTO(0), nil
}

// ListBranches lists branches for owner/repo.
func (c *Client) ListBranches(ctx context.Context, accessToken, owner, repo string, page, perPage int) ([]Branch, error) {
	page, perPage = clampPagination(page, perPage)
	var raw []struct {
		Name      string `json:"name"`
		Protected bool   `json:"protected"`
		Commit    struct {
			SHA string `json:"sha"`
		} `json:"commit"`
	}
	path := fmt.Sprintf("/repos/%s/%s/branches?page=%d&per_page=%d", url.PathEscape(owner), url.PathEscape(repo), page, perPage)
	if _, _, err := c.doAPIJSON(ctx, http.MethodGet, path, accessToken, nil, &raw); err != nil {
		return nil, err
	}
	out := make([]Branch, 0, len(raw))
	for _, b := range raw {
		out = append(out, Branch{
			Name:      b.Name,
			CommitSHA: b.Commit.SHA,
			Protected: b.Protected,
		})
	}
	return out, nil
}

// GetBranchHead resolves the current commit SHA of branch (returns ErrEmptyRepo or ErrNotFound when absent).
func (c *Client) GetBranchHead(ctx context.Context, accessToken, owner, repo, branch string) (string, error) {
	var raw struct {
		Ref    string `json:"ref"`
		Object struct {
			SHA string `json:"sha"`
		} `json:"object"`
	}
	path := fmt.Sprintf("/repos/%s/%s/git/ref/heads/%s", url.PathEscape(owner), url.PathEscape(repo), escapeRef(branch))
	if _, _, err := c.doAPIJSON(ctx, http.MethodGet, path, accessToken, nil, &raw); err != nil {
		return "", err
	}
	return raw.Object.SHA, nil
}

// CreateBranch creates a new branch pointing at fromSHA.
func (c *Client) CreateBranch(ctx context.Context, accessToken, owner, repo, newBranch, fromSHA string) (Branch, error) {
	if !ValidBranchName(newBranch) || strings.TrimSpace(fromSHA) == "" {
		return Branch{}, ErrInvalidInput
	}
	payload := map[string]string{
		"ref": "refs/heads/" + newBranch,
		"sha": fromSHA,
	}
	var raw struct {
		Ref    string `json:"ref"`
		Object struct {
			SHA string `json:"sha"`
		} `json:"object"`
	}
	path := fmt.Sprintf("/repos/%s/%s/git/refs", url.PathEscape(owner), url.PathEscape(repo))
	if _, _, err := c.doAPIJSON(ctx, http.MethodPost, path, accessToken, payload, &raw); err != nil {
		return Branch{}, err
	}
	return Branch{Name: newBranch, CommitSHA: raw.Object.SHA}, nil
}

// CreatePullRequest opens a pull request on owner/repo.
func (c *Client) CreatePullRequest(ctx context.Context, accessToken, owner, repo string, req CreatePRRequest) (PullRequest, error) {
	if strings.TrimSpace(req.Title) == "" || !ValidBranchName(req.Head) || !ValidBranchName(req.Base) {
		return PullRequest{}, ErrInvalidInput
	}
	payload := map[string]string{
		"title": strings.TrimSpace(req.Title),
		"body":  strings.TrimSpace(req.Body),
		"head":  req.Head,
		"base":  req.Base,
	}
	var raw struct {
		Number  int    `json:"number"`
		Title   string `json:"title"`
		HTMLURL string `json:"html_url"`
		State   string `json:"state"`
	}
	path := fmt.Sprintf("/repos/%s/%s/pulls", url.PathEscape(owner), url.PathEscape(repo))
	if _, _, err := c.doAPIJSON(ctx, http.MethodPost, path, accessToken, payload, &raw); err != nil {
		return PullRequest{}, err
	}
	return PullRequest{
		Number:  raw.Number,
		Title:   raw.Title,
		HTMLURL: raw.HTMLURL,
		State:   raw.State,
		Head:    req.Head,
		Base:    req.Base,
	}, nil
}

// HasFile checks whether path exists on owner/repo at branch without fetching the full tree.
func (c *Client) HasFile(ctx context.Context, accessToken, owner, repo, branch, filePath string) (bool, error) {
	path := fmt.Sprintf("/repos/%s/%s/contents/%s", url.PathEscape(owner), url.PathEscape(repo), escapeRef(filePath))
	if strings.TrimSpace(branch) != "" {
		path += "?ref=" + url.QueryEscape(strings.TrimSpace(branch))
	}
	var out any
	_, status, err := c.doAPIJSON(ctx, http.MethodGet, path, accessToken, nil, &out)
	if err != nil {
		if status == http.StatusNotFound || errors.Is(err, ErrNotFound) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

func clampPagination(page, perPage int) (int, int) {
	if page <= 0 {
		page = 1
	}
	if perPage <= 0 || perPage > MaxReposPerPage {
		perPage = 50
	}
	return page, perPage
}

func escapeRef(branch string) string {
	parts := strings.Split(branch, "/")
	for i := range parts {
		parts[i] = url.PathEscape(parts[i])
	}
	return strings.Join(parts, "/")
}
