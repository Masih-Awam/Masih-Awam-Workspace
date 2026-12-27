package github

import (
	"context"
	"fmt"
	"net/http"
	"strings"
)

const (
	maxIssueTitleLen   = 256
	maxIssueBodyLen    = 65536
	maxIssueTagsCount  = 20
	maxCommentBodyLen  = 65536
)

func (s *Service) requireIssueLifecycle(ctx context.Context, userID, projectID string) (*domainProjectBindingWrap, IssueLifecycleProvider, string, int64, int64, error) {
	_, binding, tok, ghUID, instID, err := s.loadAuthorizedBoundProject(ctx, userID, projectID)
	if err != nil {
		return nil, nil, "", 0, 0, err
	}
	ilp, ok := s.provider.(IssueLifecycleProvider)
	if !ok {
		return nil, nil, "", 0, 0, &ProviderError{
			Sentinel:   ErrInvalidInput,
			StatusCode: http.StatusNotImplemented,
			Code:       "github_issue_lifecycle_unsupported",
			Message:    "GitHub issue lifecycle operations are not supported by the active provider.",
		}
	}
	return &domainProjectBindingWrap{repoID: binding.RepoID, owner: binding.Owner, repo: binding.RepoName, branch: binding.Branch}, ilp, tok, ghUID, instID, nil
}

func validateStringSlice(items []string, field string) ([]string, error) {
	if len(items) > maxIssueTagsCount {
		return nil, &ProviderError{
			Sentinel:   ErrInvalidInput,
			StatusCode: http.StatusBadRequest,
			Code:       "github_invalid_issue_payload",
			Message:    fmt.Sprintf("%s cannot exceed %d items.", field, maxIssueTagsCount),
		}
	}
	out := make([]string, 0, len(items))
	for _, it := range items {
		trimmed := strings.TrimSpace(it)
		if trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out, nil
}

// GetLinkedIssuePaged reads an issue and bounded comments with pagination (default latest).
func (s *Service) GetLinkedIssuePaged(ctx context.Context, userID, projectID string, number int, opts GetIssueCommentsOptions) (IssueDetail, error) {
	if number <= 0 {
		return IssueDetail{}, &ProviderError{Sentinel: ErrInvalidInput, StatusCode: http.StatusBadRequest, Code: "github_invalid_issue_number", Message: "Issue number must be positive."}
	}
	if ilp, ok := s.provider.(IssueLifecycleProvider); ok {
		b, _, tok, _, _, err := s.requireIssueLifecycle(ctx, userID, projectID)
		if err != nil {
			return IssueDetail{}, err
		}
		return ilp.GetIssueWithCommentsPaged(ctx, tok, b.owner, b.repo, number, opts)
	}
	perPage := opts.PerPage
	if perPage <= 0 {
		perPage = 25
	}
	return s.GetLinkedIssue(ctx, userID, projectID, number, perPage)
}

// CreateLinkedIssue creates a new issue on the linked GitHub repository with scoped grant authorization.
func (s *Service) CreateLinkedIssue(ctx context.Context, userID, projectID string, req CreateIssueRequest, actorID, credID string, authorize AuthorizeTargetFunc) (IssueDetail, error) {
	b, ilp, tok, ghUID, instID, err := s.requireIssueLifecycle(ctx, userID, projectID)
	if err != nil {
		return IssueDetail{}, err
	}
	title := strings.TrimSpace(req.Title)
	if title == "" || len(title) > maxIssueTitleLen {
		return IssueDetail{}, &ProviderError{
			Sentinel:   ErrInvalidInput,
			StatusCode: http.StatusBadRequest,
			Code:       "github_invalid_issue_payload",
			Message:    fmt.Sprintf("Issue title is required (1..%d chars).", maxIssueTitleLen),
		}
	}
	if len(req.Body) > maxIssueBodyLen {
		return IssueDetail{}, &ProviderError{
			Sentinel:   ErrInvalidInput,
			StatusCode: http.StatusBadRequest,
			Code:       "github_invalid_issue_payload",
			Message:    "Issue body exceeds maximum allowed length.",
		}
	}
	labels, err := validateStringSlice(req.Labels, "labels")
	if err != nil {
		return IssueDetail{}, err
	}
	assignees, err := validateStringSlice(req.Assignees, "assignees")
	if err != nil {
		return IssueDetail{}, err
	}
	if authorize != nil {
		if aErr := authorize(AuthorizedTarget{GitHubUserID: ghUID, InstallationID: instID, RepoID: b.repoID, Branch: b.branch}); aErr != nil {
			return IssueDetail{}, aErr
		}
	}
	issue, err := ilp.CreateIssue(ctx, tok, b.owner, b.repo, CreateIssueRequest{
		Title:     title,
		Body:      req.Body,
		Labels:    labels,
		Assignees: assignees,
	})
	if err != nil {
		_ = s.recordAudit(ctx, projectID, userID, actorOrUser(actorID, userID), credID, "issue_create", b.repoID, b.branch, 0, "", "", "error", err.Error())
		return IssueDetail{}, err
	}
	_ = s.recordAudit(ctx, projectID, userID, actorOrUser(actorID, userID), credID, "issue_create", b.repoID, b.branch, 0, "", fmt.Sprintf("#%d", issue.Number), "ok", fmt.Sprintf("Created issue #%d", issue.Number))
	return issue, nil
}

// UpdateLinkedIssue updates title, body, labels, or assignees on an existing linked repository issue.
func (s *Service) UpdateLinkedIssue(ctx context.Context, userID, projectID string, number int, req UpdateIssueRequest, actorID, credID string, authorize AuthorizeTargetFunc) (IssueDetail, error) {
	if number <= 0 {
		return IssueDetail{}, &ProviderError{Sentinel: ErrInvalidInput, StatusCode: http.StatusBadRequest, Code: "github_invalid_issue_number", Message: "Issue number must be positive."}
	}
	b, ilp, tok, ghUID, instID, err := s.requireIssueLifecycle(ctx, userID, projectID)
	if err != nil {
		return IssueDetail{}, err
	}
	if req.Title != nil {
		trimmed := strings.TrimSpace(*req.Title)
		if trimmed == "" || len(trimmed) > maxIssueTitleLen {
			return IssueDetail{}, &ProviderError{Sentinel: ErrInvalidInput, StatusCode: http.StatusBadRequest, Code: "github_invalid_issue_payload", Message: "Issue title cannot be empty or exceed 256 chars."}
		}
		req.Title = &trimmed
	}
	if req.Body != nil && len(*req.Body) > maxIssueBodyLen {
		return IssueDetail{}, &ProviderError{Sentinel: ErrInvalidInput, StatusCode: http.StatusBadRequest, Code: "github_invalid_issue_payload", Message: "Issue body exceeds maximum allowed length."}
	}
	if req.HasLabels {
		req.Labels, err = validateStringSlice(req.Labels, "labels")
		if err != nil {
			return IssueDetail{}, err
		}
	}
	if req.HasAssignee {
		req.Assignees, err = validateStringSlice(req.Assignees, "assignees")
		if err != nil {
			return IssueDetail{}, err
		}
	}
	if req.Title == nil && req.Body == nil && !req.HasLabels && !req.HasAssignee {
		return IssueDetail{}, &ProviderError{Sentinel: ErrInvalidInput, StatusCode: http.StatusBadRequest, Code: "github_invalid_issue_payload", Message: "At least one of title, body, labels, or assignees must be provided."}
	}
	// Verify target exists and is an issue (not a PR) before consuming grant.
	if _, gErr := ilp.GetIssueWithCommentsPaged(ctx, tok, b.owner, b.repo, number, GetIssueCommentsOptions{Page: 1, PerPage: 1}); gErr != nil {
		return IssueDetail{}, gErr
	}
	if authorize != nil {
		if aErr := authorize(AuthorizedTarget{GitHubUserID: ghUID, InstallationID: instID, RepoID: b.repoID, Branch: b.branch, IssueNumber: number}); aErr != nil {
			return IssueDetail{}, aErr
		}
	}
	req.State = ""
	req.StateReason = ""
	issue, err := ilp.UpdateIssue(ctx, tok, b.owner, b.repo, number, req)
	if err != nil {
		_ = s.recordAudit(ctx, projectID, userID, actorOrUser(actorID, userID), credID, "issue_update", b.repoID, b.branch, 0, "", fmt.Sprintf("#%d", number), "error", err.Error())
		return IssueDetail{}, err
	}
	_ = s.recordAudit(ctx, projectID, userID, actorOrUser(actorID, userID), credID, "issue_update", b.repoID, b.branch, 0, "", fmt.Sprintf("#%d", number), "ok", fmt.Sprintf("Updated issue #%d", number))
	return issue, nil
}

// CloseLinkedIssue closes a linked repository issue with state_reason completed or not_planned.
func (s *Service) CloseLinkedIssue(ctx context.Context, userID, projectID string, number int, stateReason, actorID, credID string, authorize AuthorizeTargetFunc) (IssueDetail, error) {
	if number <= 0 {
		return IssueDetail{}, &ProviderError{Sentinel: ErrInvalidInput, StatusCode: http.StatusBadRequest, Code: "github_invalid_issue_number", Message: "Issue number must be positive."}
	}
	reason := strings.TrimSpace(stateReason)
	if reason == "" {
		reason = "completed"
	}
	if reason != "completed" && reason != "not_planned" {
		return IssueDetail{}, &ProviderError{
			Sentinel:   ErrInvalidInput,
			StatusCode: http.StatusBadRequest,
			Code:       "github_invalid_state_reason",
			Message:    "stateReason must be 'completed' or 'not_planned'.",
		}
	}
	b, ilp, tok, ghUID, instID, err := s.requireIssueLifecycle(ctx, userID, projectID)
	if err != nil {
		return IssueDetail{}, err
	}
	if _, gErr := ilp.GetIssueWithCommentsPaged(ctx, tok, b.owner, b.repo, number, GetIssueCommentsOptions{Page: 1, PerPage: 1}); gErr != nil {
		return IssueDetail{}, gErr
	}
	if authorize != nil {
		if aErr := authorize(AuthorizedTarget{GitHubUserID: ghUID, InstallationID: instID, RepoID: b.repoID, Branch: b.branch, IssueNumber: number}); aErr != nil {
			return IssueDetail{}, aErr
		}
	}
	issue, err := ilp.UpdateIssue(ctx, tok, b.owner, b.repo, number, UpdateIssueRequest{State: "closed", StateReason: reason})
	if err != nil {
		_ = s.recordAudit(ctx, projectID, userID, actorOrUser(actorID, userID), credID, "issue_close", b.repoID, b.branch, 0, "", fmt.Sprintf("#%d", number), "error", err.Error())
		return IssueDetail{}, err
	}
	_ = s.recordAudit(ctx, projectID, userID, actorOrUser(actorID, userID), credID, "issue_close", b.repoID, b.branch, 0, "", fmt.Sprintf("#%d", number), "ok", fmt.Sprintf("Closed issue #%d (%s)", number, reason))
	return issue, nil
}

// ReopenLinkedIssue reopens a closed linked repository issue.
func (s *Service) ReopenLinkedIssue(ctx context.Context, userID, projectID string, number int, actorID, credID string, authorize AuthorizeTargetFunc) (IssueDetail, error) {
	if number <= 0 {
		return IssueDetail{}, &ProviderError{Sentinel: ErrInvalidInput, StatusCode: http.StatusBadRequest, Code: "github_invalid_issue_number", Message: "Issue number must be positive."}
	}
	b, ilp, tok, ghUID, instID, err := s.requireIssueLifecycle(ctx, userID, projectID)
	if err != nil {
		return IssueDetail{}, err
	}
	if _, gErr := ilp.GetIssueWithCommentsPaged(ctx, tok, b.owner, b.repo, number, GetIssueCommentsOptions{Page: 1, PerPage: 1}); gErr != nil {
		return IssueDetail{}, gErr
	}
	if authorize != nil {
		if aErr := authorize(AuthorizedTarget{GitHubUserID: ghUID, InstallationID: instID, RepoID: b.repoID, Branch: b.branch, IssueNumber: number}); aErr != nil {
			return IssueDetail{}, aErr
		}
	}
	issue, err := ilp.UpdateIssue(ctx, tok, b.owner, b.repo, number, UpdateIssueRequest{State: "open", StateReason: "reopened"})
	if err != nil {
		_ = s.recordAudit(ctx, projectID, userID, actorOrUser(actorID, userID), credID, "issue_reopen", b.repoID, b.branch, 0, "", fmt.Sprintf("#%d", number), "error", err.Error())
		return IssueDetail{}, err
	}
	_ = s.recordAudit(ctx, projectID, userID, actorOrUser(actorID, userID), credID, "issue_reopen", b.repoID, b.branch, 0, "", fmt.Sprintf("#%d", number), "ok", fmt.Sprintf("Reopened issue #%d", number))
	return issue, nil
}

// EditLinkedIssueComment edits an existing issue comment authored by the authenticated GitHub user.
func (s *Service) EditLinkedIssueComment(ctx context.Context, userID, projectID string, number int, commentID int64, body, actorID, credID string, authorize AuthorizeTargetFunc) (IssueComment, error) {
	if number <= 0 || commentID <= 0 {
		return IssueComment{}, &ProviderError{Sentinel: ErrInvalidInput, StatusCode: http.StatusBadRequest, Code: "github_invalid_issue_payload", Message: "Positive issue number and commentId are required."}
	}
	trimmed := strings.TrimSpace(body)
	if trimmed == "" || len(body) > maxCommentBodyLen {
		return IssueComment{}, &ProviderError{Sentinel: ErrInvalidInput, StatusCode: http.StatusBadRequest, Code: "github_invalid_issue_payload", Message: "Comment body is required and must be within size limits."}
	}
	b, ilp, tok, ghUID, instID, err := s.requireIssueLifecycle(ctx, userID, projectID)
	if err != nil {
		return IssueComment{}, err
	}
	conn, cErr := s.repo.GetGitHubConnection(ctx, userID)
	if cErr != nil || strings.TrimSpace(conn.GitHubLogin) == "" {
		return IssueComment{}, ErrNotConnected
	}
	det, gErr := ilp.GetIssueWithCommentsPaged(ctx, tok, b.owner, b.repo, number, GetIssueCommentsOptions{Order: "latest", PerPage: 50})
	if gErr != nil {
		return IssueComment{}, gErr
	}
	var targetAuthor string
	found := false
	for _, cm := range det.Comments {
		if cm.ID == commentID {
			found = true
			targetAuthor = cm.Author
			break
		}
	}
	if !found {
		return IssueComment{}, &ProviderError{Sentinel: ErrNotFound, StatusCode: http.StatusNotFound, Code: "github_comment_not_found", Message: fmt.Sprintf("Comment %d was not found in recent comments of issue #%d.", commentID, number)}
	}
	if !strings.EqualFold(targetAuthor, conn.GitHubLogin) {
		return IssueComment{}, &ProviderError{Sentinel: ErrForbidden, StatusCode: http.StatusForbidden, Code: "github_comment_edit_forbidden", Message: "Only comments authored by your connected GitHub account can be edited."}
	}
	if authorize != nil {
		if aErr := authorize(AuthorizedTarget{GitHubUserID: ghUID, InstallationID: instID, RepoID: b.repoID, Branch: b.branch, IssueNumber: number}); aErr != nil {
			return IssueComment{}, aErr
		}
	}
	cm, err := ilp.UpdateIssueComment(ctx, tok, b.owner, b.repo, commentID, body)
	if err != nil {
		_ = s.recordAudit(ctx, projectID, userID, actorOrUser(actorID, userID), credID, "issue_comment_edit", b.repoID, b.branch, 0, "", fmt.Sprintf("#%d:%d", number, commentID), "error", err.Error())
		return IssueComment{}, err
	}
	_ = s.recordAudit(ctx, projectID, userID, actorOrUser(actorID, userID), credID, "issue_comment_edit", b.repoID, b.branch, 0, "", fmt.Sprintf("#%d:%d", number, commentID), "ok", fmt.Sprintf("Edited comment %d on issue #%d", commentID, number))
	return cm, nil
}
