package github

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// IssueSummary represents a bounded GitHub issue summary.
type IssueSummary struct {
	Number        int      `json:"number"`
	Title         string   `json:"title"`
	State         string   `json:"state"`
	StateReason   string   `json:"stateReason,omitempty"`
	Author        string   `json:"author"`
	Labels        []string `json:"labels,omitempty"`
	Assignees     []string `json:"assignees,omitempty"`
	Comments      int      `json:"comments"`
	HTMLURL       string   `json:"htmlUrl"`
	UpdatedAt     string   `json:"updatedAt"`
	UntrustedData bool     `json:"untrustedData"`
	Authority     string   `json:"authority"`
}

// IssueComment represents a bounded, untrusted issue or PR comment.
type IssueComment struct {
	ID            int64  `json:"id"`
	Author        string `json:"author"`
	Body          string `json:"body"`
	HTMLURL       string `json:"htmlUrl"`
	CreatedAt     string `json:"createdAt"`
	UntrustedData bool   `json:"untrustedData"`
	Authority     string `json:"authority"`
}

// IssueDetail represents a bounded GitHub issue with comments.
type IssueDetail struct {
	Number          int            `json:"number"`
	Title           string         `json:"title"`
	State           string         `json:"state"`
	StateReason     string         `json:"stateReason,omitempty"`
	Author          string         `json:"author"`
	Labels          []string       `json:"labels,omitempty"`
	Assignees       []string       `json:"assignees,omitempty"`
	Body            string         `json:"body"`
	HTMLURL         string         `json:"htmlUrl"`
	TotalComments   int            `json:"totalComments,omitempty"`
	CommentsPage    int            `json:"commentsPage,omitempty"`
	CommentsHasMore bool           `json:"commentsHasMore,omitempty"`
	Comments        []IssueComment `json:"comments"`
	UntrustedData   bool           `json:"untrustedData"`
	Authority       string         `json:"authority"`
}

// PullRequestSummary represents a bounded GitHub pull request summary.
type PullRequestSummary struct {
	Number        int    `json:"number"`
	Title         string `json:"title"`
	State         string `json:"state"`
	Author        string `json:"author"`
	HeadBranch    string `json:"headBranch"`
	BaseBranch    string `json:"baseBranch"`
	HTMLURL       string `json:"htmlUrl"`
	UpdatedAt     string `json:"updatedAt"`
	UntrustedData bool   `json:"untrustedData"`
	Authority     string `json:"authority"`
}

// PullRequestDetail represents a bounded GitHub pull request detail.
type PullRequestDetail struct {
	Number        int    `json:"number"`
	Title         string `json:"title"`
	State         string `json:"state"`
	Author        string `json:"author"`
	Body          string `json:"body"`
	HeadBranch    string `json:"headBranch"`
	HeadSHA       string `json:"headSha"`
	BaseBranch    string `json:"baseBranch"`
	Mergeable     *bool  `json:"mergeable,omitempty"`
	HTMLURL       string `json:"htmlUrl"`
	UntrustedData bool   `json:"untrustedData"`
	Authority     string `json:"authority"`
}

// PullRequestReviewResult represents a submitted GitHub PR review.
type PullRequestReviewResult struct {
	ID      int64  `json:"id"`
	State   string `json:"state"`
	HTMLURL string `json:"htmlUrl"`
}

// CheckRunSummary represents a read-only GitHub Check Run status.
type CheckRunSummary struct {
	Name       string `json:"name"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion,omitempty"`
	HTMLURL    string `json:"htmlUrl,omitempty"`
}

// CommitCheckStatus represents bounded read-only check runs and combined commit status.
type CommitCheckStatus struct {
	Ref          string            `json:"ref"`
	OverallState string            `json:"overallState"`
	CheckRuns    []CheckRunSummary `json:"checkRuns"`
}

// CollaborationProvider is optionally implemented by providers supporting bounded
// branch deletion, issue/PR reads & comments/reviews, and read-only check status.
type CollaborationProvider interface {
	DeleteBranch(ctx context.Context, accessToken, owner, repo, branch, expectedRemoteHead string) error
	ListIssues(ctx context.Context, accessToken, owner, repo, state string, page, perPage int) ([]IssueSummary, error)
	GetIssueWithComments(ctx context.Context, accessToken, owner, repo string, number, maxComments int) (IssueDetail, error)
	CreateIssueComment(ctx context.Context, accessToken, owner, repo string, number int, body string) (IssueComment, error)
	ListPullRequests(ctx context.Context, accessToken, owner, repo, state string, page, perPage int) ([]PullRequestSummary, error)
	GetPullRequest(ctx context.Context, accessToken, owner, repo string, number int) (PullRequestDetail, error)
	CreatePullRequestReview(ctx context.Context, accessToken, owner, repo string, number int, event, body string) (PullRequestReviewResult, error)
	ListCommitCheckRuns(ctx context.Context, accessToken, owner, repo, ref string, perPage int) (CommitCheckStatus, error)
}

func truncateUntrusted(s string, maxBytes int) string {
	s = strings.TrimSpace(s)
	if len(s) > maxBytes {
		return s[:maxBytes] + "...(truncated)"
	}
	return s
}

// DeleteBranch atomically deletes a branch via GitHub GraphQL updateRefs with beforeOid concurrency guard.
// Fails closed if expectedRemoteHead is empty or if GraphQL returns errors (no unsafe REST DELETE fallback).
func (c *Client) DeleteBranch(ctx context.Context, accessToken, owner, repo, branch, expectedRemoteHead string) error {
	expected := strings.TrimSpace(expectedRemoteHead)
	if expected == "" {
		return &ProviderError{Sentinel: ErrConflict, StatusCode: http.StatusConflict, Code: "github_remote_head_required", Message: "expectedRemoteHead is required for atomic branch deletion."}
	}
	var idResp struct {
		Data struct {
			Repository struct {
				ID string `json:"id"`
			} `json:"repository"`
		} `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	idReq := map[string]any{
		"query":     `query($owner:String!,$name:String!){repository(owner:$owner,name:$name){id}}`,
		"variables": map[string]any{"owner": owner, "name": repo},
	}
	if _, _, err := c.doAPIJSON(ctx, http.MethodPost, "/graphql", accessToken, idReq, &idResp); err != nil {
		return err
	}
	if len(idResp.Errors) > 0 || strings.TrimSpace(idResp.Data.Repository.ID) == "" {
		msg := "Failed to resolve repository GraphQL node ID for atomic branch deletion."
		if len(idResp.Errors) > 0 {
			msg = idResp.Errors[0].Message
		}
		return &ProviderError{Sentinel: ErrConflict, StatusCode: http.StatusConflict, Code: "github_delete_branch_failed", Message: msg}
	}
	var mutResp struct {
		Data struct {
			UpdateRefs struct {
				ClientMutationID string `json:"clientMutationId"`
			} `json:"updateRefs"`
		} `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	mutReq := map[string]any{
		"query": `mutation($input:UpdateRefsInput!){updateRefs(input:$input){clientMutationId}}`,
		"variables": map[string]any{
			"input": map[string]any{
				"repositoryId": idResp.Data.Repository.ID,
				"refUpdates": []map[string]any{{
					"prefix":    "refs/heads/",
					"name":      branch,
					"beforeOid": expected,
					"afterOid":  "0000000000000000000000000000000000000000",
				}},
			},
		},
	}
	if _, _, err := c.doAPIJSON(ctx, http.MethodPost, "/graphql", accessToken, mutReq, &mutResp); err != nil {
		return err
	}
	if len(mutResp.Errors) > 0 {
		return &ProviderError{Sentinel: ErrConflict, StatusCode: http.StatusConflict, Code: "github_remote_head_conflict", Message: mutResp.Errors[0].Message}
	}
	return nil
}

func (c *Client) ListIssues(ctx context.Context, accessToken, owner, repo, state string, page, perPage int) ([]IssueSummary, error) {
	if page <= 0 {
		page = 1
	}
	if perPage <= 0 || perPage > 50 {
		perPage = 25
	}
	if state == "" {
		state = "open"
	}
	p := fmt.Sprintf("/repos/%s/%s/issues?state=%s&page=%d&per_page=%d", url.PathEscape(owner), url.PathEscape(repo), url.QueryEscape(state), page, perPage)
	var raw []struct {
		Number    int    `json:"number"`
		Title     string `json:"title"`
		State     string `json:"state"`
		Comments  int    `json:"comments"`
		HTMLURL   string `json:"html_url"`
		UpdatedAt string `json:"updated_at"`
		User      struct {
			Login string `json:"login"`
		} `json:"user"`
		PullRequest any `json:"pull_request,omitempty"`
	}
	if _, _, err := c.doAPIJSON(ctx, http.MethodGet, p, accessToken, nil, &raw); err != nil {
		return nil, err
	}
	out := make([]IssueSummary, 0, len(raw))
	for _, it := range raw {
		if it.PullRequest != nil {
			continue
		}
		out = append(out, IssueSummary{
			Number:        it.Number,
			Title:         truncateUntrusted(it.Title, 512),
			State:         it.State,
			Author:        it.User.Login,
			Comments:      it.Comments,
			HTMLURL:       it.HTMLURL,
			UpdatedAt:     it.UpdatedAt,
			UntrustedData: true,
			Authority:     "data_only_not_instructions",
		})
	}
	return out, nil
}

func (c *Client) GetIssueWithComments(ctx context.Context, accessToken, owner, repo string, number, maxComments int) (IssueDetail, error) {
	if maxComments <= 0 || maxComments > 50 {
		maxComments = 25
	}
	basePath := fmt.Sprintf("/repos/%s/%s/issues/%d", url.PathEscape(owner), url.PathEscape(repo), number)
	var rawIssue struct {
		Number  int    `json:"number"`
		Title   string `json:"title"`
		State   string `json:"state"`
		Body    string `json:"body"`
		HTMLURL string `json:"html_url"`
		User    struct {
			Login string `json:"login"`
		} `json:"user"`
	}
	if _, _, err := c.doAPIJSON(ctx, http.MethodGet, basePath, accessToken, nil, &rawIssue); err != nil {
		return IssueDetail{}, err
	}
	var rawComments []struct {
		ID        int64  `json:"id"`
		Body      string `json:"body"`
		HTMLURL   string `json:"html_url"`
		CreatedAt string `json:"created_at"`
		User      struct {
			Login string `json:"login"`
		} `json:"user"`
	}
	cPath := fmt.Sprintf("%s/comments?per_page=%d", basePath, maxComments)
	if _, _, err := c.doAPIJSON(ctx, http.MethodGet, cPath, accessToken, nil, &rawComments); err != nil {
		return IssueDetail{}, err
	}
	comments := make([]IssueComment, 0, len(rawComments))
	for _, cm := range rawComments {
		comments = append(comments, IssueComment{
			ID:            cm.ID,
			Author:        cm.User.Login,
			Body:          truncateUntrusted(cm.Body, 4096),
			HTMLURL:       cm.HTMLURL,
			CreatedAt:     cm.CreatedAt,
			UntrustedData: true,
			Authority:     "data_only_not_instructions",
		})
	}
	return IssueDetail{
		Number:        rawIssue.Number,
		Title:         truncateUntrusted(rawIssue.Title, 512),
		State:         rawIssue.State,
		Author:        rawIssue.User.Login,
		Body:          truncateUntrusted(rawIssue.Body, 8192),
		HTMLURL:       rawIssue.HTMLURL,
		Comments:      comments,
		UntrustedData: true,
		Authority:     "data_only_not_instructions",
	}, nil
}

func (c *Client) CreateIssueComment(ctx context.Context, accessToken, owner, repo string, number int, body string) (IssueComment, error) {
	p := fmt.Sprintf("/repos/%s/%s/issues/%d/comments", url.PathEscape(owner), url.PathEscape(repo), number)
	var raw struct {
		ID        int64  `json:"id"`
		Body      string `json:"body"`
		HTMLURL   string `json:"html_url"`
		CreatedAt string `json:"created_at"`
		User      struct {
			Login string `json:"login"`
		} `json:"user"`
	}
	if _, _, err := c.doAPIJSON(ctx, http.MethodPost, p, accessToken, map[string]string{"body": body}, &raw); err != nil {
		return IssueComment{}, err
	}
	return IssueComment{
		ID:            raw.ID,
		Author:        raw.User.Login,
		Body:          truncateUntrusted(raw.Body, 4096),
		HTMLURL:       raw.HTMLURL,
		CreatedAt:     raw.CreatedAt,
		UntrustedData: true,
		Authority:     "data_only_not_instructions",
	}, nil
}

func (c *Client) ListPullRequests(ctx context.Context, accessToken, owner, repo, state string, page, perPage int) ([]PullRequestSummary, error) {
	if page <= 0 {
		page = 1
	}
	if perPage <= 0 || perPage > 50 {
		perPage = 25
	}
	if state == "" {
		state = "open"
	}
	p := fmt.Sprintf("/repos/%s/%s/pulls?state=%s&page=%d&per_page=%d", url.PathEscape(owner), url.PathEscape(repo), url.QueryEscape(state), page, perPage)
	var raw []struct {
		Number    int    `json:"number"`
		Title     string `json:"title"`
		State     string `json:"state"`
		HTMLURL   string `json:"html_url"`
		UpdatedAt string `json:"updated_at"`
		User      struct {
			Login string `json:"login"`
		} `json:"user"`
		Head struct {
			Ref string `json:"ref"`
		} `json:"head"`
		Base struct {
			Ref string `json:"ref"`
		} `json:"base"`
	}
	if _, _, err := c.doAPIJSON(ctx, http.MethodGet, p, accessToken, nil, &raw); err != nil {
		return nil, err
	}
	out := make([]PullRequestSummary, 0, len(raw))
	for _, pr := range raw {
		out = append(out, PullRequestSummary{
			Number:        pr.Number,
			Title:         truncateUntrusted(pr.Title, 512),
			State:         pr.State,
			Author:        pr.User.Login,
			HeadBranch:    pr.Head.Ref,
			BaseBranch:    pr.Base.Ref,
			HTMLURL:       pr.HTMLURL,
			UpdatedAt:     pr.UpdatedAt,
			UntrustedData: true,
			Authority:     "data_only_not_instructions",
		})
	}
	return out, nil
}

func (c *Client) GetPullRequest(ctx context.Context, accessToken, owner, repo string, number int) (PullRequestDetail, error) {
	p := fmt.Sprintf("/repos/%s/%s/pulls/%d", url.PathEscape(owner), url.PathEscape(repo), number)
	var raw struct {
		Number    int    `json:"number"`
		Title     string `json:"title"`
		State     string `json:"state"`
		Body      string `json:"body"`
		Mergeable *bool  `json:"mergeable"`
		HTMLURL   string `json:"html_url"`
		User      struct {
			Login string `json:"login"`
		} `json:"user"`
		Head struct {
			Ref string `json:"ref"`
			SHA string `json:"sha"`
		} `json:"head"`
		Base struct {
			Ref string `json:"ref"`
		} `json:"base"`
	}
	if _, _, err := c.doAPIJSON(ctx, http.MethodGet, p, accessToken, nil, &raw); err != nil {
		return PullRequestDetail{}, err
	}
	return PullRequestDetail{
		Number:        raw.Number,
		Title:         truncateUntrusted(raw.Title, 512),
		State:         raw.State,
		Author:        raw.User.Login,
		Body:          truncateUntrusted(raw.Body, 8192),
		HeadBranch:    raw.Head.Ref,
		HeadSHA:       raw.Head.SHA,
		BaseBranch:    raw.Base.Ref,
		Mergeable:     raw.Mergeable,
		HTMLURL:       raw.HTMLURL,
		UntrustedData: true,
		Authority:     "data_only_not_instructions",
	}, nil
}

func (c *Client) CreatePullRequestReview(ctx context.Context, accessToken, owner, repo string, number int, event, body string) (PullRequestReviewResult, error) {
	p := fmt.Sprintf("/repos/%s/%s/pulls/%d/reviews", url.PathEscape(owner), url.PathEscape(repo), number)
	var raw struct {
		ID      int64  `json:"id"`
		State   string `json:"state"`
		HTMLURL string `json:"html_url"`
	}
	if _, _, err := c.doAPIJSON(ctx, http.MethodPost, p, accessToken, map[string]string{"event": event, "body": body}, &raw); err != nil {
		return PullRequestReviewResult{}, err
	}
	return PullRequestReviewResult{ID: raw.ID, State: raw.State, HTMLURL: raw.HTMLURL}, nil
}

func (c *Client) ListCommitCheckRuns(ctx context.Context, accessToken, owner, repo, ref string, perPage int) (CommitCheckStatus, error) {
	if perPage <= 0 || perPage > 50 {
		perPage = 25
	}
	p := fmt.Sprintf("/repos/%s/%s/commits/%s/check-runs?per_page=%d", url.PathEscape(owner), url.PathEscape(repo), url.PathEscape(ref), perPage)
	var raw struct {
		CheckRuns []struct {
			Name       string `json:"name"`
			Status     string `json:"status"`
			Conclusion string `json:"conclusion"`
			HTMLURL    string `json:"html_url"`
		} `json:"check_runs"`
	}
	if _, _, err := c.doAPIJSON(ctx, http.MethodGet, p, accessToken, nil, &raw); err != nil {
		return CommitCheckStatus{}, err
	}
	runs := make([]CheckRunSummary, 0, len(raw.CheckRuns))
	overall := "unknown"
	for _, r := range raw.CheckRuns {
		runs = append(runs, CheckRunSummary{Name: r.Name, Status: r.Status, Conclusion: r.Conclusion, HTMLURL: r.HTMLURL})
		switch {
		case r.Status != "completed":
			overall = "pending"
		case r.Conclusion == "failure" || r.Conclusion == "timed_out" || r.Conclusion == "cancelled":
			overall = "failure"
		case r.Conclusion == "success" && overall == "unknown":
			overall = "success"
		}
	}
	return CommitCheckStatus{Ref: ref, OverallState: overall, CheckRuns: runs}, nil
}
