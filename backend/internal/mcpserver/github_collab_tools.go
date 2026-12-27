package mcpserver

import (
	"context"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/execbroker"
	githubsvc "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/github"
)

type githubCommitFileDiffInput struct {
	ProjectID string `json:"projectId" jsonschema:"Workspace project ID"`
	SHA       string `json:"sha" jsonschema:"Commit SHA or local commit ID"`
	Path      string `json:"path" jsonschema:"File path inside the commit"`
}

type githubImportRepoInput struct {
	GrantID        string `json:"grantId" jsonschema:"Scoped import_repo grant ID"`
	InstallationID int64  `json:"installationId" jsonschema:"GitHub App installation ID"`
	RepoID         int64  `json:"repoId" jsonschema:"Expected numeric GitHub repository ID"`
	Owner          string `json:"owner" jsonschema:"Repository owner"`
	Repo           string `json:"repo" jsonschema:"Repository name"`
	Branch         string `json:"branch,omitempty" jsonschema:"Target branch"`
	AuthoringMode  string `json:"authoringMode" jsonschema:"Authoring mode: highcode or lowcode"`
	ProjectName    string `json:"projectName,omitempty" jsonschema:"Optional workspace project name"`
	Kind           string `json:"kind,omitempty" jsonschema:"Optional project kind"`
	StackID        string `json:"stackId,omitempty" jsonschema:"Optional stack ID"`
}

type githubDeleteBranchInput struct {
	ProjectID          string `json:"projectId" jsonschema:"Workspace project ID"`
	GrantID            string `json:"grantId" jsonschema:"Scoped delete_branch grant ID"`
	Branch             string `json:"branch" jsonschema:"Remote branch name to delete (must not be current, default, or protected)"`
	ExpectedRemoteHead string `json:"expectedRemoteHead" jsonschema:"Expected head SHA of target branch"`
	Confirm            bool   `json:"confirm" jsonschema:"Must be true to delete the remote branch"`
}

type githubRevertCommitInput struct {
	ProjectID          string `json:"projectId" jsonschema:"Workspace project ID"`
	GrantID            string `json:"grantId" jsonschema:"Scoped revert_commit grant ID"`
	TargetSHA          string `json:"targetSha" jsonschema:"Current-head single-parent commit SHA to forward-revert"`
	ExpectedLocalRev   int64  `json:"expectedLocalRevision" jsonschema:"Expected local project revision"`
	ExpectedRemoteHead string `json:"expectedRemoteHead" jsonschema:"Expected remote branch head SHA"`
	ConfirmDeletions   bool   `json:"confirmDeletions,omitempty" jsonschema:"Explicit confirmation if reverting deletes files"`
	Message            string `json:"message,omitempty" jsonschema:"Optional revert commit message"`
}

type githubListIssuesInput struct {
	ProjectID string `json:"projectId" jsonschema:"Workspace project ID"`
	State     string `json:"state,omitempty" jsonschema:"Filter state: open, closed, or all"`
	Page      int    `json:"page,omitempty" jsonschema:"Page number (1-indexed)"`
	PerPage   int    `json:"perPage,omitempty" jsonschema:"Items per page (max 50)"`
}

type githubGetIssueInput struct {
	ProjectID     string `json:"projectId" jsonschema:"Workspace project ID"`
	Number        int    `json:"number" jsonschema:"Issue number"`
	MaxComments   int    `json:"maxComments,omitempty" jsonschema:"Max comments per page (max 50, alias for perPage)"`
	Page          int    `json:"page,omitempty" jsonschema:"Optional 1-indexed comments page (defaults to latest page when commentsOrder=latest)"`
	PerPage       int    `json:"perPage,omitempty" jsonschema:"Optional comments per page (max 50)"`
	CommentsOrder string `json:"commentsOrder,omitempty" jsonschema:"Comments order: latest (default) or oldest"`
}

type githubCommentIssueInput struct {
	ProjectID string `json:"projectId" jsonschema:"Workspace project ID"`
	GrantID   string `json:"grantId" jsonschema:"Scoped issue_comment grant ID"`
	Number    int    `json:"number" jsonschema:"Issue number"`
	Body      string `json:"body" jsonschema:"Comment markdown body"`
}

type githubGetPRInput struct {
	ProjectID string `json:"projectId" jsonschema:"Workspace project ID"`
	Number    int    `json:"number" jsonschema:"Pull request number"`
}

type githubReviewPRInput struct {
	ProjectID       string `json:"projectId" jsonschema:"Workspace project ID"`
	GrantID         string `json:"grantId" jsonschema:"Scoped pr_review grant ID"`
	Number          int    `json:"number" jsonschema:"Pull request number"`
	Event           string `json:"event" jsonschema:"Review event: COMMENT, APPROVE, or REQUEST_CHANGES"`
	Body            string `json:"body" jsonschema:"Review summary body"`
	ExpectedHeadSHA string `json:"expectedHeadSha,omitempty" jsonschema:"Optional expected PR head SHA for concurrency binding"`
}

type githubCheckStatusInput struct {
	ProjectID string `json:"projectId" jsonschema:"Workspace project ID"`
	Ref       string `json:"ref,omitempty" jsonschema:"Commit SHA or branch ref (defaults to bound branch)"`
	PerPage   int    `json:"perPage,omitempty" jsonschema:"Max check runs to return (max 50)"`
}

func registerGitHubCollabTools(s *mcp.Server, deps Dependencies) {
	readOnly := &mcp.ToolAnnotations{ReadOnlyHint: true}
	destructiveTrue := true
	destructive := &mcp.ToolAnnotations{DestructiveHint: &destructiveTrue}

	mcp.AddTool(s, &mcp.Tool{
		Name:        "github_commit_file_diff",
		Title:       "Inspect Commit File Diff",
		Description: "Return bounded per-file diff for a single remote or local commit.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in githubCommitFileDiffInput) (*mcp.CallToolResult, githubsvc.CommitFileDiffResponse, error) {
		scope, err := requireGitHubActor(ctx)
		if err != nil {
			return nil, githubsvc.CommitFileDiffResponse{}, err
		}
		if _, err := loadValidProject(ctx, deps.Projects, in.ProjectID); err != nil {
			return nil, githubsvc.CommitFileDiffResponse{}, err
		}
		res, err := deps.GitHub.GetCommitFileDiff(ctx, scope.UserID, in.ProjectID, in.SHA, in.Path)
		return nil, res, err
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "github_import_repository",
		Title:       "Import GitHub Repository (Grant-Required)",
		Description: "Import an authorized GitHub repository branch into a new Workspace project under #60 research governance.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in githubImportRepoInput) (*mcp.CallToolResult, githubsvc.ImportRepoResult, error) {
		scope, err := requireGitHubActor(ctx)
		if err != nil {
			return nil, githubsvc.ImportRepoResult{}, err
		}
		intent := in.Owner + "/" + in.Repo
		if err := admitGovernanceMutation(ctx, deps, "", intent, in.AuthoringMode, ""); err != nil {
			return nil, githubsvc.ImportRepoResult{}, err
		}
		if deps.GitHubGrants == nil {
			return nil, githubsvc.ImportRepoResult{}, execbroker.ErrGrantDenied
		}
		branch := in.Branch
		if branch == "" {
			branch = "main"
		}
		var ghUserID int64
		if st, sErr := deps.GitHub.ConnectionStatus(ctx, scope.UserID); sErr == nil && st.User != nil {
			ghUserID = st.User.ID
		}
		if _, gErr := deps.GitHubGrants.AuthorizeAndConsume(execbroker.AuthorizeGitHubGrantRequest{
			GrantID:          in.GrantID,
			ActorID:          scope.UserID,
			CredentialID:     scope.CredentialID,
			ProjectID:        intent,
			ConnectionUserID: scope.UserID,
			GitHubUserID:     ghUserID,
			InstallationID:   in.InstallationID,
			RepoID:           in.RepoID,
			Branch:           branch,
			Operation:        "import_repo",
		}); gErr != nil {
			return nil, githubsvc.ImportRepoResult{}, gErr
		}
		res, err := deps.GitHub.ImportRepository(ctx, scope.UserID, githubsvc.ImportRepoRequest{
			InstallationID: in.InstallationID,
			Owner:          in.Owner,
			Repo:           in.Repo,
			Branch:         in.Branch,
			AuthoringMode:  in.AuthoringMode,
			ProjectName:    in.ProjectName,
			Kind:           in.Kind,
			StackID:        in.StackID,
		})
		if err == nil {
			rebindGovernanceRevision(ctx, deps, res.Project.ID, "", fmt.Sprintf("%d", res.LocalRev))
		}
		return nil, res, err
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "github_refresh",
		Title:       "Read-Only Remote Refresh",
		Description: "Fetch current remote branch head SHA and divergence status without mutating local source.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in projectIDInput) (*mcp.CallToolResult, githubsvc.RefreshResult, error) {
		scope, err := requireGitHubActor(ctx)
		if err != nil {
			return nil, githubsvc.RefreshResult{}, err
		}
		if _, err := loadValidProject(ctx, deps.Projects, in.ProjectID); err != nil {
			return nil, githubsvc.RefreshResult{}, err
		}
		res, err := deps.GitHub.RefreshRemoteReadOnly(ctx, scope.UserID, in.ProjectID)
		return nil, res, err
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "github_delete_branch",
		Title:       "Delete Non-Protected Remote Branch (Grant-Required)",
		Description: "Safely delete an unprotected, non-default, non-current remote branch. Requires confirm=true and scoped delete_branch grant.",
		Annotations: destructive,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in githubDeleteBranchInput) (*mcp.CallToolResult, map[string]any, error) {
		scope, err := requireGitHubActor(ctx)
		if err != nil {
			return nil, nil, err
		}
		if !in.Confirm {
			return nil, nil, fmt.Errorf("confirm=true is required to delete branch %q", in.Branch)
		}
		p, err := loadValidProject(ctx, deps.Projects, in.ProjectID)
		if err != nil {
			return nil, nil, err
		}
		if err := admitGovernanceMutation(ctx, deps, p.ID, "", p.AuthoringMode, currentProjectRevision(ctx, deps, p)); err != nil {
			return nil, nil, err
		}
		if deps.GitHubGrants == nil {
			return nil, nil, execbroker.ErrGrantDenied
		}
		err = deps.GitHub.DeleteBranchSafe(ctx, scope.UserID, in.ProjectID, in.Branch, in.ExpectedRemoteHead, func(target githubsvc.AuthorizedTarget) error {
			_, gErr := deps.GitHubGrants.AuthorizeAndConsume(execbroker.AuthorizeGitHubGrantRequest{
				GrantID:            in.GrantID,
				ActorID:            scope.UserID,
				CredentialID:       scope.CredentialID,
				ProjectID:          in.ProjectID,
				ConnectionUserID:   scope.UserID,
				GitHubUserID:       target.GitHubUserID,
				InstallationID:     target.InstallationID,
				RepoID:             target.RepoID,
				Branch:             target.Branch,
				Operation:          "delete_branch",
				ExpectedRemoteHead: target.RemoteHead,
			})
			return gErr
		})
		if err != nil {
			return nil, nil, err
		}
		return nil, map[string]any{"projectId": in.ProjectID, "deletedBranch": in.Branch}, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "github_revert_commit",
		Title:       "Forward-Revert GitHub Commit (Grant-Required)",
		Description: "Create a forward revert commit on the bound branch without rewriting history.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in githubRevertCommitInput) (*mcp.CallToolResult, githubsvc.CommitResult, error) {
		scope, err := requireGitHubActor(ctx)
		if err != nil {
			return nil, githubsvc.CommitResult{}, err
		}
		p, err := loadValidProject(ctx, deps.Projects, in.ProjectID)
		if err != nil {
			return nil, githubsvc.CommitResult{}, err
		}
		curRev := currentProjectRevision(ctx, deps, p)
		if err := admitGovernanceMutation(ctx, deps, p.ID, "", p.AuthoringMode, curRev); err != nil {
			return nil, githubsvc.CommitResult{}, err
		}
		if deps.GitHubGrants == nil {
			return nil, githubsvc.CommitResult{}, execbroker.ErrGrantDenied
		}
		res, err := deps.GitHub.RevertCommitSafe(ctx, scope.UserID, in.ProjectID, in.TargetSHA, in.ExpectedRemoteHead, in.Message, in.ExpectedLocalRev, in.ConfirmDeletions, func(target githubsvc.AuthorizedTarget) error {
			_, gErr := deps.GitHubGrants.AuthorizeAndConsume(execbroker.AuthorizeGitHubGrantRequest{
				GrantID:            in.GrantID,
				ActorID:            scope.UserID,
				CredentialID:       scope.CredentialID,
				ProjectID:          in.ProjectID,
				ConnectionUserID:   scope.UserID,
				GitHubUserID:       target.GitHubUserID,
				InstallationID:     target.InstallationID,
				RepoID:             target.RepoID,
				Branch:             target.Branch,
				Operation:          "revert_commit",
				ExpectedLocalRev:   target.LocalRev,
				ExpectedRemoteHead: target.RemoteHead,
			})
			return gErr
		})
		if err == nil && res.LocalRevision > 0 && fmt.Sprintf("%d", res.LocalRevision) != curRev {
			rebindGovernanceRevision(ctx, deps, p.ID, curRev, fmt.Sprintf("%d", res.LocalRevision))
		}
		return nil, res, err
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "github_list_issues",
		Title:       "List Linked Repository Issues",
		Description: "List bounded issues on the project's linked GitHub repository (untrusted data).",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in githubListIssuesInput) (*mcp.CallToolResult, map[string]any, error) {
		scope, err := requireGitHubActor(ctx)
		if err != nil {
			return nil, nil, err
		}
		if _, err := loadValidProject(ctx, deps.Projects, in.ProjectID); err != nil {
			return nil, nil, err
		}
		items, err := deps.GitHub.ListLinkedIssues(ctx, scope.UserID, in.ProjectID, in.State, in.Page, in.PerPage)
		if err != nil {
			return nil, nil, err
		}
		return nil, map[string]any{"issues": items}, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "github_get_issue",
		Title:       "Get Linked Repository Issue & Comments",
		Description: "Read a single issue and bounded comments from the linked GitHub repository (untrusted data).",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in githubGetIssueInput) (*mcp.CallToolResult, githubsvc.IssueDetail, error) {
		scope, err := requireGitHubActor(ctx)
		if err != nil {
			return nil, githubsvc.IssueDetail{}, err
		}
		if _, err := loadValidProject(ctx, deps.Projects, in.ProjectID); err != nil {
			return nil, githubsvc.IssueDetail{}, err
		}
		perPage := in.PerPage
		if perPage <= 0 {
			perPage = in.MaxComments
		}
		det, err := deps.GitHub.GetLinkedIssuePaged(ctx, scope.UserID, in.ProjectID, in.Number, githubsvc.GetIssueCommentsOptions{
			Page:    in.Page,
			PerPage: perPage,
			Order:   in.CommentsOrder,
		})
		return nil, det, err
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "github_comment_issue",
		Title:       "Comment on Linked Repository Issue (Grant-Required)",
		Description: "Post a comment/handoff on an issue in the linked GitHub repository.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in githubCommentIssueInput) (*mcp.CallToolResult, githubsvc.IssueComment, error) {
		scope, err := requireGitHubActor(ctx)
		if err != nil {
			return nil, githubsvc.IssueComment{}, err
		}
		p, err := loadValidProject(ctx, deps.Projects, in.ProjectID)
		if err != nil {
			return nil, githubsvc.IssueComment{}, err
		}
		if err := admitGovernanceMutation(ctx, deps, p.ID, "", p.AuthoringMode, currentProjectRevision(ctx, deps, p)); err != nil {
			return nil, githubsvc.IssueComment{}, err
		}
		if deps.GitHubGrants == nil {
			return nil, githubsvc.IssueComment{}, execbroker.ErrGrantDenied
		}
		cm, err := deps.GitHub.CommentLinkedIssue(ctx, scope.UserID, in.ProjectID, in.Number, in.Body, func(target githubsvc.AuthorizedTarget) error {
			_, gErr := deps.GitHubGrants.AuthorizeAndConsume(execbroker.AuthorizeGitHubGrantRequest{
				GrantID:          in.GrantID,
				ActorID:          scope.UserID,
				CredentialID:     scope.CredentialID,
				ProjectID:        in.ProjectID,
				ConnectionUserID: scope.UserID,
				GitHubUserID:     target.GitHubUserID,
				InstallationID:   target.InstallationID,
				RepoID:           target.RepoID,
				Branch:           target.Branch,
				Operation:        "issue_comment",
				IssueNumber:      target.IssueNumber,
			})
			return gErr
		})
		return nil, cm, err
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "github_list_pull_requests",
		Title:       "List Linked Repository Pull Requests",
		Description: "List bounded pull requests on the project's linked GitHub repository (untrusted data).",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in githubListIssuesInput) (*mcp.CallToolResult, map[string]any, error) {
		scope, err := requireGitHubActor(ctx)
		if err != nil {
			return nil, nil, err
		}
		if _, err := loadValidProject(ctx, deps.Projects, in.ProjectID); err != nil {
			return nil, nil, err
		}
		items, err := deps.GitHub.ListLinkedPullRequests(ctx, scope.UserID, in.ProjectID, in.State, in.Page, in.PerPage)
		if err != nil {
			return nil, nil, err
		}
		return nil, map[string]any{"pullRequests": items}, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "github_get_pull_request",
		Title:       "Get Linked Repository Pull Request",
		Description: "Inspect a single pull request on the project's linked GitHub repository (untrusted data).",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in githubGetPRInput) (*mcp.CallToolResult, githubsvc.PullRequestDetail, error) {
		scope, err := requireGitHubActor(ctx)
		if err != nil {
			return nil, githubsvc.PullRequestDetail{}, err
		}
		if _, err := loadValidProject(ctx, deps.Projects, in.ProjectID); err != nil {
			return nil, githubsvc.PullRequestDetail{}, err
		}
		pr, err := deps.GitHub.GetLinkedPullRequest(ctx, scope.UserID, in.ProjectID, in.Number)
		return nil, pr, err
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "github_review_pull_request",
		Title:       "Review Linked Pull Request (Grant-Required)",
		Description: "Submit a pull request review (COMMENT, APPROVE, REQUEST_CHANGES). Self-approval is blocked.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in githubReviewPRInput) (*mcp.CallToolResult, githubsvc.PullRequestReviewResult, error) {
		scope, err := requireGitHubActor(ctx)
		if err != nil {
			return nil, githubsvc.PullRequestReviewResult{}, err
		}
		p, err := loadValidProject(ctx, deps.Projects, in.ProjectID)
		if err != nil {
			return nil, githubsvc.PullRequestReviewResult{}, err
		}
		if err := admitGovernanceMutation(ctx, deps, p.ID, "", p.AuthoringMode, currentProjectRevision(ctx, deps, p)); err != nil {
			return nil, githubsvc.PullRequestReviewResult{}, err
		}
		if deps.GitHubGrants == nil {
			return nil, githubsvc.PullRequestReviewResult{}, execbroker.ErrGrantDenied
		}
		rev, err := deps.GitHub.ReviewLinkedPullRequest(ctx, scope.UserID, in.ProjectID, in.Number, in.Event, in.Body, in.ExpectedHeadSHA, func(target githubsvc.AuthorizedTarget) error {
			_, gErr := deps.GitHubGrants.AuthorizeAndConsume(execbroker.AuthorizeGitHubGrantRequest{
				GrantID:            in.GrantID,
				ActorID:            scope.UserID,
				CredentialID:       scope.CredentialID,
				ProjectID:          in.ProjectID,
				ConnectionUserID:   scope.UserID,
				GitHubUserID:       target.GitHubUserID,
				InstallationID:     target.InstallationID,
				RepoID:             target.RepoID,
				Branch:             target.Branch,
				Operation:          "pr_review",
				ExpectedRemoteHead: target.RemoteHead,
			})
			return gErr
		})
		return nil, rev, err
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "github_check_status",
		Title:       "Get Read-Only Commit Check / CI Status",
		Description: "Inspect read-only GitHub Check Runs for a branch or commit SHA on the linked repository. Never dispatches CI.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in githubCheckStatusInput) (*mcp.CallToolResult, githubsvc.CommitCheckStatus, error) {
		scope, err := requireGitHubActor(ctx)
		if err != nil {
			return nil, githubsvc.CommitCheckStatus{}, err
		}
		if _, err := loadValidProject(ctx, deps.Projects, in.ProjectID); err != nil {
			return nil, githubsvc.CommitCheckStatus{}, err
		}
		st, err := deps.GitHub.GetLinkedCheckStatus(ctx, scope.UserID, in.ProjectID, in.Ref, in.PerPage)
		return nil, st, err
	})

	registerGitHubIssueTools(s, deps)
}
