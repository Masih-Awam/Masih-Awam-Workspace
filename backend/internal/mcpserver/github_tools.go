package mcpserver

import (
	"context"
	"errors"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/execbroker"
	githubsvc "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/github"
)

type githubListReposInput struct {
	InstallationID int64  `json:"installationId" jsonschema:"GitHub App installation ID"`
	Query          string `json:"query,omitempty" jsonschema:"Optional repository name filter"`
}

type githubLinkInput struct {
	ProjectID      string `json:"projectId" jsonschema:"Workspace project ID"`
	GrantID        string `json:"grantId" jsonschema:"Scoped github.write grant ID"`
	InstallationID int64  `json:"installationId" jsonschema:"GitHub App installation ID"`
	RepoID         int64  `json:"repoId" jsonschema:"Stable numeric GitHub repository ID"`
	Owner          string `json:"owner" jsonschema:"Repository owner"`
	Repo           string `json:"repo" jsonschema:"Repository name"`
	Branch         string `json:"branch,omitempty" jsonschema:"Target branch"`
}

type githubCreateBranchInput struct {
	ProjectID  string `json:"projectId" jsonschema:"Workspace project ID"`
	GrantID    string `json:"grantId" jsonschema:"Scoped github.write grant ID"`
	Branch     string `json:"branch" jsonschema:"New branch name"`
	FromBranch string `json:"fromBranch,omitempty" jsonschema:"Optional base branch"`
}

type githubCommitPushInput struct {
	ProjectID           string `json:"projectId" jsonschema:"Workspace project ID"`
	GrantID             string `json:"grantId" jsonschema:"Scoped github.write grant ID"`
	Message             string `json:"message" jsonschema:"Commit message"`
	ExpectedLocalRev    int64  `json:"expectedLocalRevision" jsonschema:"Expected local project revision"`
	ExpectedRemoteHead  string `json:"expectedRemoteHead" jsonschema:"Expected remote branch head SHA"`
	ExpectEmptyRemote   bool   `json:"expectEmptyRemote,omitempty" jsonschema:"True only when bootstrapping an empty remote branch"`
	ConfirmDeletions    bool   `json:"confirmDeletions,omitempty" jsonschema:"Explicit confirmation for tracked file deletions"`
	ConfirmSensitive    bool   `json:"confirmSensitive,omitempty" jsonschema:"Explicit confirmation for sensitive-content warnings"`
	AllowNonEmptyRemote bool   `json:"allowNonEmptyRemote,omitempty" jsonschema:"Explicit confirmation for initial push to non-empty remote"`
}

type githubPullInput struct {
	ProjectID          string `json:"projectId" jsonschema:"Workspace project ID"`
	GrantID            string `json:"grantId" jsonschema:"Scoped github.write grant ID"`
	ExpectedLocalRev   int64  `json:"expectedLocalRevision" jsonschema:"Expected local project revision"`
	ExpectedRemoteHead string `json:"expectedRemoteHead" jsonschema:"Expected remote branch head SHA"`
	Resolution         string `json:"resolution,omitempty" jsonschema:"Optional conflict resolution"`
}

type githubCreatePRInput struct {
	ProjectID string `json:"projectId" jsonschema:"Workspace project ID"`
	GrantID   string `json:"grantId" jsonschema:"Scoped github.write grant ID"`
	Title     string `json:"title" jsonschema:"Pull request title"`
	Body      string `json:"body,omitempty" jsonschema:"Pull request body"`
	Head      string `json:"head,omitempty" jsonschema:"Head branch"`
	Base      string `json:"base,omitempty" jsonschema:"Base branch"`
}

func requireGitHubActor(ctx context.Context) (AuthScope, error) {
	scope, ok := AuthScopeFromContext(ctx)
	if !ok || scope.UserID == "" {
		return AuthScope{}, errors.New("unauthenticated: MCP caller identity is required for GitHub operations")
	}
	return scope, nil
}

func resolvedGitHubUserID(st githubsvc.ProjectStatusDTO) (int64, error) {
	if !st.Connection.Connected || st.Connection.User == nil || st.Connection.User.ID <= 0 {
		return 0, githubsvc.ErrNotConnected
	}
	return st.Connection.User.ID, nil
}

func registerGitHubTools(s *mcp.Server, deps Dependencies) {
	if deps.GitHub == nil {
		return
	}
	readOnly := &mcp.ToolAnnotations{ReadOnlyHint: true}

	mcp.AddTool(s, &mcp.Tool{
		Name:        "github_status",
		Title:       "GitHub Source Control Status",
		Description: "Inspect project-scoped GitHub connection, repository binding, sync state, and file diffs.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in projectIDInput) (*mcp.CallToolResult, githubsvc.ProjectStatusDTO, error) {
		scope, err := requireGitHubActor(ctx)
		if err != nil {
			return nil, githubsvc.ProjectStatusDTO{}, err
		}
		if _, err := loadValidProject(ctx, deps.Projects, in.ProjectID); err != nil {
			return nil, githubsvc.ProjectStatusDTO{}, err
		}
		st, err := deps.GitHub.ProjectStatus(ctx, scope.UserID, in.ProjectID)
		return nil, st, err
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "github_list_repositories",
		Title:       "List Authorized GitHub Repositories",
		Description: "List GitHub repositories accessible to the connected Workspace owner session under an installation.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in githubListReposInput) (*mcp.CallToolResult, map[string]any, error) {
		scope, err := requireGitHubActor(ctx)
		if err != nil {
			return nil, nil, err
		}
		if !scope.IsOwnerSession || scope.Restricted {
			return nil, nil, ErrProjectAccessDenied
		}
		repos, total, err := deps.GitHub.ListRepositories(ctx, scope.UserID, in.InstallationID, in.Query, 1, 50)
		if err != nil {
			return nil, nil, err
		}
		return nil, map[string]any{"repositories": repos, "totalCount": total}, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "github_list_branches",
		Title:       "List Linked GitHub Branches",
		Description: "List branches on the project's linked GitHub repository.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in projectIDInput) (*mcp.CallToolResult, map[string]any, error) {
		scope, err := requireGitHubActor(ctx)
		if err != nil {
			return nil, nil, err
		}
		if _, err := loadValidProject(ctx, deps.Projects, in.ProjectID); err != nil {
			return nil, nil, err
		}
		branches, err := deps.GitHub.ListBranches(ctx, scope.UserID, in.ProjectID)
		if err != nil {
			return nil, nil, err
		}
		return nil, map[string]any{"branches": branches}, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "github_link_repository",
		Title:       "Link GitHub Repository (Grant-Required)",
		Description: "Bind an existing Workspace project to an authorized GitHub repository using a single-use scoped grant.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in githubLinkInput) (*mcp.CallToolResult, domain.GitHubProjectBinding, error) {
		scope, err := requireGitHubActor(ctx)
		if err != nil {
			return nil, domain.GitHubProjectBinding{}, err
		}
		if _, err := loadValidProject(ctx, deps.Projects, in.ProjectID); err != nil {
			return nil, domain.GitHubProjectBinding{}, err
		}
		if deps.GitHubGrants == nil {
			return nil, domain.GitHubProjectBinding{}, execbroker.ErrGrantDenied
		}
		st, err := deps.GitHub.ProjectStatus(ctx, scope.UserID, in.ProjectID)
		if err != nil {
			return nil, domain.GitHubProjectBinding{}, err
		}
		ghUID, err := resolvedGitHubUserID(st)
		if err != nil {
			return nil, domain.GitHubProjectBinding{}, err
		}
		branch := in.Branch
		if branch == "" {
			branch = "main"
		}
		if _, err := deps.GitHubGrants.AuthorizeAndConsume(execbroker.AuthorizeGitHubGrantRequest{
			GrantID:          in.GrantID,
			ActorID:          scope.UserID,
			CredentialID:     scope.CredentialID,
			ProjectID:        in.ProjectID,
			ConnectionUserID: scope.UserID,
			GitHubUserID:     ghUID,
			RepoID:           in.RepoID,
			Branch:           branch,
			Operation:        "link",
		}); err != nil {
			return nil, domain.GitHubProjectBinding{}, err
		}
		binding, err := deps.GitHub.LinkProject(ctx, scope.UserID, in.ProjectID, githubsvc.LinkProjectRequest{
			InstallationID: in.InstallationID,
			Owner:          in.Owner,
			Repo:           in.Repo,
			Branch:         in.Branch,
		})
		return nil, binding, err
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "github_create_branch",
		Title:       "Create GitHub Branch (Grant-Required)",
		Description: "Create a branch on the project's linked GitHub repository using a scoped github.write grant.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in githubCreateBranchInput) (*mcp.CallToolResult, githubsvc.Branch, error) {
		scope, err := requireGitHubActor(ctx)
		if err != nil {
			return nil, githubsvc.Branch{}, err
		}
		if _, err := loadValidProject(ctx, deps.Projects, in.ProjectID); err != nil {
			return nil, githubsvc.Branch{}, err
		}
		if deps.GitHubGrants == nil {
			return nil, githubsvc.Branch{}, execbroker.ErrGrantDenied
		}
		st, err := deps.GitHub.ProjectStatus(ctx, scope.UserID, in.ProjectID)
		if err != nil {
			return nil, githubsvc.Branch{}, err
		}
		ghUID, err := resolvedGitHubUserID(st)
		if err != nil {
			return nil, githubsvc.Branch{}, err
		}
		if st.Binding == nil {
			return nil, githubsvc.Branch{}, githubsvc.ErrNotFound
		}
		if _, err := deps.GitHubGrants.AuthorizeAndConsume(execbroker.AuthorizeGitHubGrantRequest{
			GrantID:          in.GrantID,
			ActorID:          scope.UserID,
			CredentialID:     scope.CredentialID,
			ProjectID:        in.ProjectID,
			ConnectionUserID: scope.UserID,
			GitHubUserID:     ghUID,
			RepoID:           st.Binding.RepoID,
			Branch:           in.Branch,
			Operation:        "create_branch",
		}); err != nil {
			return nil, githubsvc.Branch{}, err
		}
		br, err := deps.GitHub.CreateBranch(ctx, scope.UserID, in.ProjectID, in.Branch, in.FromBranch, scope.UserID, scope.CredentialID)
		return nil, br, err
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "github_commit_push",
		Title:       "Commit & Push to GitHub (Grant-Required)",
		Description: "Commit and push the current Workspace revision to GitHub using a single-use scoped grant.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in githubCommitPushInput) (*mcp.CallToolResult, githubsvc.CommitPushResult, error) {
		scope, err := requireGitHubActor(ctx)
		if err != nil {
			return nil, githubsvc.CommitPushResult{}, err
		}
		if _, err := loadValidProject(ctx, deps.Projects, in.ProjectID); err != nil {
			return nil, githubsvc.CommitPushResult{}, err
		}
		if deps.GitHubGrants == nil {
			return nil, githubsvc.CommitPushResult{}, execbroker.ErrGrantDenied
		}
		st, err := deps.GitHub.ProjectStatus(ctx, scope.UserID, in.ProjectID)
		if err != nil {
			return nil, githubsvc.CommitPushResult{}, err
		}
		ghUID, err := resolvedGitHubUserID(st)
		if err != nil {
			return nil, githubsvc.CommitPushResult{}, err
		}
		if st.Binding == nil {
			return nil, githubsvc.CommitPushResult{}, githubsvc.ErrNotFound
		}
		if _, err := deps.GitHubGrants.AuthorizeAndConsume(execbroker.AuthorizeGitHubGrantRequest{
			GrantID:            in.GrantID,
			ActorID:            scope.UserID,
			CredentialID:       scope.CredentialID,
			ProjectID:          in.ProjectID,
			ConnectionUserID:   scope.UserID,
			GitHubUserID:       ghUID,
			RepoID:             st.Binding.RepoID,
			Branch:             st.Binding.Branch,
			Operation:          "commit_push",
			ExpectedLocalRev:   in.ExpectedLocalRev,
			ExpectedRemoteHead: in.ExpectedRemoteHead,
			ExpectEmptyRemote:  in.ExpectEmptyRemote,
		}); err != nil {
			return nil, githubsvc.CommitPushResult{}, err
		}
		res, err := deps.GitHub.CommitAndPush(ctx, scope.UserID, in.ProjectID, githubsvc.CommitPushRequest{
			Message:             in.Message,
			ExpectedLocalRev:    in.ExpectedLocalRev,
			ExpectedRemoteHead:  in.ExpectedRemoteHead,
			ExpectEmptyRemote:   in.ExpectEmptyRemote,
			ExpectedRepoID:      st.Binding.RepoID,
			ConfirmDeletions:    in.ConfirmDeletions,
			ConfirmSensitive:    in.ConfirmSensitive,
			AllowNonEmptyRemote: in.AllowNonEmptyRemote,
			ActorID:             scope.UserID,
			CredentialID:        scope.CredentialID,
		})
		return nil, res, err
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "github_pull",
		Title:       "Pull from GitHub (Grant-Required)",
		Description: "Pull a pinned remote commit snapshot into Workspace using a single-use scoped grant.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in githubPullInput) (*mcp.CallToolResult, githubsvc.PullResult, error) {
		scope, err := requireGitHubActor(ctx)
		if err != nil {
			return nil, githubsvc.PullResult{}, err
		}
		if _, err := loadValidProject(ctx, deps.Projects, in.ProjectID); err != nil {
			return nil, githubsvc.PullResult{}, err
		}
		if deps.GitHubGrants == nil {
			return nil, githubsvc.PullResult{}, execbroker.ErrGrantDenied
		}
		st, err := deps.GitHub.ProjectStatus(ctx, scope.UserID, in.ProjectID)
		if err != nil {
			return nil, githubsvc.PullResult{}, err
		}
		ghUID, err := resolvedGitHubUserID(st)
		if err != nil {
			return nil, githubsvc.PullResult{}, err
		}
		if st.Binding == nil {
			return nil, githubsvc.PullResult{}, githubsvc.ErrNotFound
		}
		if _, err := deps.GitHubGrants.AuthorizeAndConsume(execbroker.AuthorizeGitHubGrantRequest{
			GrantID:            in.GrantID,
			ActorID:            scope.UserID,
			CredentialID:       scope.CredentialID,
			ProjectID:          in.ProjectID,
			ConnectionUserID:   scope.UserID,
			GitHubUserID:       ghUID,
			RepoID:             st.Binding.RepoID,
			Branch:             st.Binding.Branch,
			Operation:          "pull",
			ExpectedLocalRev:   in.ExpectedLocalRev,
			ExpectedRemoteHead: in.ExpectedRemoteHead,
		}); err != nil {
			return nil, githubsvc.PullResult{}, err
		}
		res, err := deps.GitHub.Pull(ctx, scope.UserID, in.ProjectID, githubsvc.PullRequestParams{
			ExpectedLocalRev:   in.ExpectedLocalRev,
			ExpectedRemoteHead: in.ExpectedRemoteHead,
			ExpectedRepoID:     st.Binding.RepoID,
			Resolution:         in.Resolution,
			ActorID:            scope.UserID,
			CredentialID:       scope.CredentialID,
		})
		return nil, res, err
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "github_create_pull_request",
		Title:       "Create GitHub Pull Request (Grant-Required)",
		Description: "Open a pull request on the project's linked GitHub repository using a single-use scoped grant.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in githubCreatePRInput) (*mcp.CallToolResult, githubsvc.PullRequest, error) {
		scope, err := requireGitHubActor(ctx)
		if err != nil {
			return nil, githubsvc.PullRequest{}, err
		}
		if _, err := loadValidProject(ctx, deps.Projects, in.ProjectID); err != nil {
			return nil, githubsvc.PullRequest{}, err
		}
		if deps.GitHubGrants == nil {
			return nil, githubsvc.PullRequest{}, execbroker.ErrGrantDenied
		}
		st, err := deps.GitHub.ProjectStatus(ctx, scope.UserID, in.ProjectID)
		if err != nil {
			return nil, githubsvc.PullRequest{}, err
		}
		ghUID, err := resolvedGitHubUserID(st)
		if err != nil {
			return nil, githubsvc.PullRequest{}, err
		}
		if st.Binding == nil {
			return nil, githubsvc.PullRequest{}, githubsvc.ErrNotFound
		}
		head := in.Head
		if head == "" {
			head = st.Binding.Branch
		}
		if _, err := deps.GitHubGrants.AuthorizeAndConsume(execbroker.AuthorizeGitHubGrantRequest{
			GrantID:          in.GrantID,
			ActorID:          scope.UserID,
			CredentialID:     scope.CredentialID,
			ProjectID:        in.ProjectID,
			ConnectionUserID: scope.UserID,
			GitHubUserID:     ghUID,
			RepoID:           st.Binding.RepoID,
			Branch:           head,
			Operation:        "create_pr",
		}); err != nil {
			return nil, githubsvc.PullRequest{}, err
		}
		pr, err := deps.GitHub.CreatePullRequest(ctx, scope.UserID, in.ProjectID, githubsvc.CreatePRRequest{
			Title: in.Title,
			Body:  in.Body,
			Head:  head,
			Base:  in.Base,
		}, scope.UserID, scope.CredentialID)
		return nil, pr, err
	})
}
