package github

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// RemoteCommitSummary describes a commit returned by GitHub's commit history API.
type RemoteCommitSummary struct {
	SHA         string   `json:"sha"`
	ShortSHA    string   `json:"shortSha"`
	Message     string   `json:"message"`
	AuthorName  string   `json:"authorName"`
	AuthorLogin string   `json:"authorLogin,omitempty"`
	AvatarURL   string   `json:"avatarUrl,omitempty"`
	Timestamp   string   `json:"timestamp"`
	Parents     []string `json:"parents"`
	HTMLURL     string   `json:"htmlUrl,omitempty"`
	Refs        []string `json:"refs,omitempty"`
	Pending     bool     `json:"pending,omitempty"`
	LocalID     string   `json:"localId,omitempty"`
}

// RemoteCommitFile describes a changed file inside a commit detail view (patches fetched lazily per file).
type RemoteCommitFile struct {
	Path      string `json:"path"`
	Status    string `json:"status"` // "added" | "modified" | "removed" | "renamed"
	Additions int    `json:"additions"`
	Deletions int    `json:"deletions"`
	HasPatch  bool   `json:"hasPatch,omitempty"`
	Binary    bool   `json:"binary,omitempty"`
	Patch     string `json:"patch,omitempty"`
}

// RemoteCommitDetail describes a single local or remote commit with its changed file inventory.
type RemoteCommitDetail struct {
	SHA         string             `json:"sha"`
	ShortSHA    string             `json:"shortSha"`
	Message     string             `json:"message"`
	AuthorName  string             `json:"authorName"`
	AuthorLogin string             `json:"authorLogin,omitempty"`
	Timestamp   string             `json:"timestamp"`
	Parents     []string           `json:"parents"`
	HTMLURL     string             `json:"htmlUrl,omitempty"`
	Pending     bool               `json:"pending,omitempty"`
	Files       []RemoteCommitFile `json:"files"`
}

// CommitFileDiffResponse is returned by GET /projects/:project/github/commits/:sha/file-diff.
type CommitFileDiffResponse struct {
	SHA             string `json:"sha"`
	Path            string `json:"path"`
	Status          string `json:"status"`
	Additions       int    `json:"additions"`
	Deletions       int    `json:"deletions"`
	Binary          bool   `json:"binary,omitempty"`
	Truncated       bool   `json:"truncated,omitempty"`
	DiffUnavailable bool   `json:"diffUnavailable,omitempty"`
	Note            string `json:"note,omitempty"`
	Patch           string `json:"patch,omitempty"`
}

// HistoryResponse is returned by GET /projects/:project/github/history.
type HistoryResponse struct {
	Branch            string                `json:"branch"`
	Scope             string                `json:"scope"` // "branch" | "all"
	Commits           []RemoteCommitSummary `json:"commits"`
	Page              int                   `json:"page"`
	PerPage           int                   `json:"perPage"`
	HasMore           bool                  `json:"hasMore"`
	AncestryTruncated bool                  `json:"ancestryTruncated,omitempty"`
	TotalBranches     int                   `json:"totalBranches,omitempty"`
	IncludedBranches  []string              `json:"includedBranches,omitempty"`
	OmittedBranches   []string              `json:"omittedBranches,omitempty"`
	FailedBranches    []string              `json:"failedBranches,omitempty"`
	PinnedRefs        map[string]string     `json:"pinnedRefs,omitempty"`
	RemoteStatus      string                `json:"remoteStatus,omitempty"` // "ok" | "empty" | "unavailable" | "denied"
	RemoteUnavailable bool                  `json:"remoteUnavailable,omitempty"`
	RemoteError       string                `json:"remoteError,omitempty"`
}

// HistoryProvider is optionally implemented by Providers that support commit graph history & detail reads.
type HistoryProvider interface {
	ListCommits(ctx context.Context, accessToken, owner, repo, shaOrBranch string, page, perPage int) ([]RemoteCommitSummary, bool, error)
	GetCommitDetail(ctx context.Context, accessToken, owner, repo, sha string) (RemoteCommitDetail, error)
}

// ListCommits fetches bounded commit history for shaOrBranch via GET /repos/{owner}/{repo}/commits.
func (c *Client) ListCommits(ctx context.Context, accessToken, owner, repo, shaOrBranch string, page, perPage int) ([]RemoteCommitSummary, bool, error) {
	if page <= 0 {
		page = 1
	}
	if perPage <= 0 || perPage > 50 {
		perPage = 25
	}
	q := url.Values{}
	if strings.TrimSpace(shaOrBranch) != "" {
		q.Set("sha", strings.TrimSpace(shaOrBranch))
	}
	q.Set("page", fmt.Sprintf("%d", page))
	q.Set("per_page", fmt.Sprintf("%d", perPage))
	apiPath := fmt.Sprintf("/repos/%s/%s/commits?%s", url.PathEscape(owner), url.PathEscape(repo), q.Encode())

	var raw []struct {
		SHA     string `json:"sha"`
		HTMLURL string `json:"html_url"`
		Commit  struct {
			Message string `json:"message"`
			Author  struct {
				Name string `json:"name"`
				Date string `json:"date"`
			} `json:"author"`
		} `json:"commit"`
		Author *struct {
			Login     string `json:"login"`
			AvatarURL string `json:"avatar_url"`
		} `json:"author"`
		Parents []struct {
			SHA string `json:"sha"`
		} `json:"parents"`
	}
	hdr, _, err := c.doAPIJSON(ctx, http.MethodGet, apiPath, accessToken, nil, &raw)
	if err != nil {
		return nil, false, err
	}
	out := make([]RemoteCommitSummary, 0, len(raw))
	for _, item := range raw {
		parents := make([]string, 0, len(item.Parents))
		for _, p := range item.Parents {
			if p.SHA != "" {
				parents = append(parents, p.SHA)
			}
		}
		shortSHA := item.SHA
		if len(shortSHA) > 7 {
			shortSHA = shortSHA[:7]
		}
		login, avatar := "", ""
		if item.Author != nil {
			login = item.Author.Login
			avatar = item.Author.AvatarURL
		}
		out = append(out, RemoteCommitSummary{
			SHA:         item.SHA,
			ShortSHA:    shortSHA,
			Message:     item.Commit.Message,
			AuthorName:  item.Commit.Author.Name,
			AuthorLogin: login,
			AvatarURL:   avatar,
			Timestamp:   item.Commit.Author.Date,
			Parents:     parents,
			HTMLURL:     item.HTMLURL,
		})
	}
	linkHdr := hdr.Get("Link")
	hasMore := strings.Contains(linkHdr, `rel="next"`) || len(raw) == perPage
	return out, hasMore, nil
}

// GetCommitDetail fetches commit metadata and changed files via GET /repos/{owner}/{repo}/commits/{sha}.
func (c *Client) GetCommitDetail(ctx context.Context, accessToken, owner, repo, sha string) (RemoteCommitDetail, error) {
	if strings.TrimSpace(sha) == "" {
		return RemoteCommitDetail{}, ErrInvalidInput
	}
	apiPath := fmt.Sprintf("/repos/%s/%s/commits/%s", url.PathEscape(owner), url.PathEscape(repo), url.PathEscape(sha))
	var raw struct {
		SHA     string `json:"sha"`
		HTMLURL string `json:"html_url"`
		Commit  struct {
			Message string `json:"message"`
			Author  struct {
				Name string `json:"name"`
				Date string `json:"date"`
			} `json:"author"`
		} `json:"commit"`
		Author *struct {
			Login string `json:"login"`
		} `json:"author"`
		Parents []struct {
			SHA string `json:"sha"`
		} `json:"parents"`
		Files []struct {
			Filename  string `json:"filename"`
			Status    string `json:"status"`
			Additions int    `json:"additions"`
			Deletions int    `json:"deletions"`
			Patch     string `json:"patch"`
		} `json:"files"`
	}
	if _, _, err := c.doAPIJSON(ctx, http.MethodGet, apiPath, accessToken, nil, &raw); err != nil {
		return RemoteCommitDetail{}, err
	}
	parents := make([]string, 0, len(raw.Parents))
	for _, p := range raw.Parents {
		if p.SHA != "" {
			parents = append(parents, p.SHA)
		}
	}
	files := make([]RemoteCommitFile, 0, len(raw.Files))
	for _, f := range raw.Files {
		patch := f.Patch
		if len(patch) > 64*1024 {
			patch = patch[:64*1024] + "\n... (patch truncated)"
		}
		files = append(files, RemoteCommitFile{
			Path:      f.Filename,
			Status:    f.Status,
			Additions: f.Additions,
			Deletions: f.Deletions,
			HasPatch:  f.Patch != "",
			Patch:     patch,
		})
	}
	shortSHA := raw.SHA
	if len(shortSHA) > 7 {
		shortSHA = shortSHA[:7]
	}
	login := ""
	if raw.Author != nil {
		login = raw.Author.Login
	}
	return RemoteCommitDetail{
		SHA:         raw.SHA,
		ShortSHA:    shortSHA,
		Message:     raw.Commit.Message,
		AuthorName:  raw.Commit.Author.Name,
		AuthorLogin: login,
		Timestamp:   raw.Commit.Author.Date,
		Parents:     parents,
		HTMLURL:     raw.HTMLURL,
		Files:       files,
	}, nil
}
