package mcpserver

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/execbroker"
	githubsvc "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/github"
)

type githubEnsureDevBranchInput struct {
	ProjectID        string `json:"projectId" jsonschema:"Workspace project ID"`
	GrantID          string `json:"grantId" jsonschema:"Scoped ensure_dev_branch grant ID"`
	BaseBranch       string `json:"baseBranch,omitempty" jsonschema:"Optional authorized base branch (defaults to repository default branch)"`
	ExpectedLocalRev int64  `json:"expectedLocalRevision,omitempty" jsonschema:"Optional expected local project revision for OCC"`
}

type githubCreateIssueInput struct {
	ProjectID string   `json:"projectId" jsonschema:"Workspace project ID"`
	GrantID   string   `json:"grantId" jsonschema:"Scoped issue_create grant ID"`
	Title     string   `json:"title" jsonschema:"Issue title (1..256 chars)"`
	Body      string   `json:"body,omitempty" jsonschema:"Optional issue markdown body"`
	Labels    []string `json:"labels,omitempty" jsonschema:"Optional issue labels"`
	Assignees []string `json:"assignees,omitempty" jsonschema:"Optional GitHub assignee logins"`
}

type githubUpdateIssueInput struct {
	ProjectID string   `json:"projectId" jsonschema:"Workspace project ID"`
	GrantID   string   `json:"grantId" jsonschema:"Scoped issue_update grant ID"`
	Number    int      `json:"number" jsonschema:"Target issue number"`
	Title     *string  `json:"title,omitempty" jsonschema:"Updated issue title"`
	Body      *string  `json:"body,omitempty" jsonschema:"Updated issue markdown body"`
	Labels    []string `json:"labels,omitempty" jsonschema:"Optional replacement labels (only applied when set)"`
	Assignees []string `json:"assignees,omitempty" jsonschema:"Optional replacement assignees (only applied when set)"`
}

type githubCloseIssueInput struct {
	ProjectID   string `json:"projectId" jsonschema:"Workspace project ID"`
	GrantID     string `json:"grantId" jsonschema:"Scoped issue_close grant ID"`
	Number      int    `json:"number" jsonschema:"Target issue number"`
	StateReason string `json:"stateReason,omitempty" jsonschema:"Close reason: completed (default) or not_planned"`
}

type githubReopenIssueInput struct {
	ProjectID string `json:"projectId" jsonschema:"Workspace project ID"`
	GrantID   string `json:"grantId" jsonschema:"Scoped issue_reopen grant ID"`
	Number    int    `json:"number" jsonschema:"Target issue number"`
}

type githubEditIssueCommentInput struct {
	ProjectID string `json:"projectId" jsonschema:"Workspace project ID"`
	GrantID   string `json:"grantId" jsonschema:"Scoped issue_comment_edit grant ID"`
	Number    int    `json:"number" jsonschema:"Target issue number"`
	CommentID int64  `json:"commentId" jsonschema:"Target comment ID authored by connected GitHub account"`
	Body      string `json:"body" jsonschema:"Updated comment markdown body"`
}

func registerGitHubIssueTools(s *mcp.Server, deps Dependencies) {
	mcp.AddTool(s, &mcp.Tool{
		Name:        "github_ensure_dev_branch",
		Title:       "Ensure Per-User Dev Branch (Grant-Required)",
		Description: "Resolve authenticated linked GitHub login and create dev/<username> from authorized base if missing, or reuse it safely without force-pushing.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in githubEnsureDevBranchInput) (*mcp.CallToolResult, githubsvc.EnsureDevBranchResult, error) {
		scope, err := requireGitHubActor(ctx)
		if err != nil {
			return nil, githubsvc.EnsureDevBranchResult{}, err
		}
		p, err := loadValidProject(ctx, deps.Projects, in.ProjectID)
		if err != nil {
			return nil, githubsvc.EnsureDevBranchResult{}, err
		}
		if err := admitGovernanceMutation(ctx, deps, p.ID, "", p.AuthoringMode, currentProjectRevision(ctx, deps, p)); err != nil {
			return nil, githubsvc.EnsureDevBranchResult{}, err
		}
		if deps.GitHubGrants == nil {
			return nil, githubsvc.EnsureDevBranchResult{}, execbroker.ErrGrantDenied
		}
		res, err := deps.GitHub.EnsureUserDevBranch(ctx, scope.UserID, in.ProjectID, githubsvc.EnsureDevBranchRequest{
			BaseBranch:       in.BaseBranch,
			ExpectedLocalRev: in.ExpectedLocalRev,
			ActorID:          scope.UserID,
			CredentialID:     scope.CredentialID,
			Authorize: func(target githubsvc.AuthorizedTarget) error {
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
					BaseBranch:         target.BaseBranch,
					Operation:          "ensure_dev_branch",
					ExpectedLocalRev:   target.LocalRev,
					ExpectedRemoteHead: target.RemoteHead,
					ExpectEmptyRemote:  target.IsEmptyRemote,
				})
				return gErr
			},
		})
		return nil, res, err
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "github_create_issue",
		Title:       "Create Linked Repository Issue (Grant-Required)",
		Description: "Create a new issue on the project's linked GitHub repository using a single-use scoped issue_create grant.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in githubCreateIssueInput) (*mcp.CallToolResult, githubsvc.IssueDetail, error) {
		scope, err := requireGitHubActor(ctx)
		if err != nil {
			return nil, githubsvc.IssueDetail{}, err
		}
		p, err := loadValidProject(ctx, deps.Projects, in.ProjectID)
		if err != nil {
			return nil, githubsvc.IssueDetail{}, err
		}
		if err := admitGovernanceMutation(ctx, deps, p.ID, "", p.AuthoringMode, currentProjectRevision(ctx, deps, p)); err != nil {
			return nil, githubsvc.IssueDetail{}, err
		}
		if deps.GitHubGrants == nil {
			return nil, githubsvc.IssueDetail{}, execbroker.ErrGrantDenied
		}
		det, err := deps.GitHub.CreateLinkedIssue(ctx, scope.UserID, in.ProjectID, githubsvc.CreateIssueRequest{
			Title:     in.Title,
			Body:      in.Body,
			Labels:    in.Labels,
			Assignees: in.Assignees,
		}, scope.UserID, scope.CredentialID, func(target githubsvc.AuthorizedTarget) error {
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
				Operation:        "issue_create",
			})
			return gErr
		})
		return nil, det, err
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "github_update_issue",
		Title:       "Update Linked Repository Issue (Grant-Required)",
		Description: "Update title, body, labels, or assignees on an existing issue in the linked GitHub repository.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in githubUpdateIssueInput) (*mcp.CallToolResult, githubsvc.IssueDetail, error) {
		scope, err := requireGitHubActor(ctx)
		if err != nil {
			return nil, githubsvc.IssueDetail{}, err
		}
		p, err := loadValidProject(ctx, deps.Projects, in.ProjectID)
		if err != nil {
			return nil, githubsvc.IssueDetail{}, err
		}
		if err := admitGovernanceMutation(ctx, deps, p.ID, "", p.AuthoringMode, currentProjectRevision(ctx, deps, p)); err != nil {
			return nil, githubsvc.IssueDetail{}, err
		}
		if deps.GitHubGrants == nil {
			return nil, githubsvc.IssueDetail{}, execbroker.ErrGrantDenied
		}
		det, err := deps.GitHub.UpdateLinkedIssue(ctx, scope.UserID, in.ProjectID, in.Number, githubsvc.UpdateIssueRequest{
			Title:       in.Title,
			Body:        in.Body,
			Labels:      in.Labels,
			HasLabels:   in.Labels != nil,
			Assignees:   in.Assignees,
			HasAssignee: in.Assignees != nil,
		}, scope.UserID, scope.CredentialID, func(target githubsvc.AuthorizedTarget) error {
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
				Operation:        "issue_update",
				IssueNumber:      target.IssueNumber,
			})
			return gErr
		})
		return nil, det, err
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "github_close_issue",
		Title:       "Close Linked Repository Issue (Grant-Required)",
		Description: "Close an issue on the linked GitHub repository with stateReason completed or not_planned.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in githubCloseIssueInput) (*mcp.CallToolResult, githubsvc.IssueDetail, error) {
		scope, err := requireGitHubActor(ctx)
		if err != nil {
			return nil, githubsvc.IssueDetail{}, err
		}
		p, err := loadValidProject(ctx, deps.Projects, in.ProjectID)
		if err != nil {
			return nil, githubsvc.IssueDetail{}, err
		}
		if err := admitGovernanceMutation(ctx, deps, p.ID, "", p.AuthoringMode, currentProjectRevision(ctx, deps, p)); err != nil {
			return nil, githubsvc.IssueDetail{}, err
		}
		if deps.GitHubGrants == nil {
			return nil, githubsvc.IssueDetail{}, execbroker.ErrGrantDenied
		}
		det, err := deps.GitHub.CloseLinkedIssue(ctx, scope.UserID, in.ProjectID, in.Number, in.StateReason, scope.UserID, scope.CredentialID, func(target githubsvc.AuthorizedTarget) error {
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
				Operation:        "issue_close",
				IssueNumber:      target.IssueNumber,
			})
			return gErr
		})
		return nil, det, err
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "github_reopen_issue",
		Title:       "Reopen Linked Repository Issue (Grant-Required)",
		Description: "Reopen a closed issue on the linked GitHub repository using a single-use scoped issue_reopen grant.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in githubReopenIssueInput) (*mcp.CallToolResult, githubsvc.IssueDetail, error) {
		scope, err := requireGitHubActor(ctx)
		if err != nil {
			return nil, githubsvc.IssueDetail{}, err
		}
		p, err := loadValidProject(ctx, deps.Projects, in.ProjectID)
		if err != nil {
			return nil, githubsvc.IssueDetail{}, err
		}
		if err := admitGovernanceMutation(ctx, deps, p.ID, "", p.AuthoringMode, currentProjectRevision(ctx, deps, p)); err != nil {
			return nil, githubsvc.IssueDetail{}, err
		}
		if deps.GitHubGrants == nil {
			return nil, githubsvc.IssueDetail{}, execbroker.ErrGrantDenied
		}
		det, err := deps.GitHub.ReopenLinkedIssue(ctx, scope.UserID, in.ProjectID, in.Number, scope.UserID, scope.CredentialID, func(target githubsvc.AuthorizedTarget) error {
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
				Operation:        "issue_reopen",
				IssueNumber:      target.IssueNumber,
			})
			return gErr
		})
		return nil, det, err
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "github_edit_issue_comment",
		Title:       "Edit Own Issue Comment (Grant-Required)",
		Description: "Edit an existing comment authored by your connected GitHub account on a linked repository issue.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in githubEditIssueCommentInput) (*mcp.CallToolResult, githubsvc.IssueComment, error) {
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
		cm, err := deps.GitHub.EditLinkedIssueComment(ctx, scope.UserID, in.ProjectID, in.Number, in.CommentID, in.Body, scope.UserID, scope.CredentialID, func(target githubsvc.AuthorizedTarget) error {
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
				Operation:        "issue_comment_edit",
				IssueNumber:      target.IssueNumber,
			})
			return gErr
		})
		return nil, cm, err
	})
}
