package mcpserver

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/execbroker"
	githubsvc "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/github"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
)

func currentProjectRevision(ctx context.Context, deps Dependencies, p *domain.Project) string {
	if p == nil {
		return ""
	}
	if domain.NormalizeAuthoringMode(p.AuthoringMode) == domain.AuthoringModeHighCode && deps.SourceFiles != nil {
		if tree, err := deps.SourceFiles.Tree(ctx, p.ID); err == nil {
			return fmt.Sprintf("%d", tree.Revision)
		}
	}
	if doc, err := studio.ParseDocument(p.Data); err == nil {
		return fmt.Sprintf("%d", studio.VersionOf(doc))
	}
	return ""
}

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
		p, err := loadValidProject(ctx, deps.Projects, in.ProjectID)
		if err != nil {
			return nil, domain.GitHubProjectBinding{}, err
		}
		if err := admitGovernanceMutation(ctx, deps, p.ID, "", p.AuthoringMode, currentProjectRevision(ctx, deps, p)); err != nil {
			return nil, domain.GitHubProjectBinding{}, err
		}
		if deps.GitHubGrants == nil {
			return nil, domain.GitHubProjectBinding{}, execbroker.ErrGrantDenied
		}
		binding, err := deps.GitHub.LinkProject(ctx, scope.UserID, in.ProjectID, githubsvc.LinkProjectRequest{
			InstallationID: in.InstallationID,
			ExpectedRepoID: in.RepoID,
			Owner:          in.Owner,
			Repo:           in.Repo,
			Branch:         in.Branch,
			Authorize: func(target githubsvc.AuthorizedTarget) error {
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
					Operation:        "link",
				})
				return gErr
			},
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
		p, err := loadValidProject(ctx, deps.Projects, in.ProjectID)
		if err != nil {
			return nil, githubsvc.Branch{}, err
		}
		if err := admitGovernanceMutation(ctx, deps, p.ID, "", p.AuthoringMode, currentProjectRevision(ctx, deps, p)); err != nil {
			return nil, githubsvc.Branch{}, err
		}
		if deps.GitHubGrants == nil {
			return nil, githubsvc.Branch{}, execbroker.ErrGrantDenied
		}
		br, err := deps.GitHub.CreateBranch(ctx, scope.UserID, in.ProjectID, in.Branch, in.FromBranch, scope.UserID, scope.CredentialID, func(target githubsvc.AuthorizedTarget) error {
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
				BaseBranch:       target.BaseBranch,
				Operation:        "create_branch",
			})
			return gErr
		})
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
		p, err := loadValidProject(ctx, deps.Projects, in.ProjectID)
		if err != nil {
			return nil, githubsvc.CommitPushResult{}, err
		}
		if err := admitGovernanceMutation(ctx, deps, p.ID, "", p.AuthoringMode, fmt.Sprintf("%d", in.ExpectedLocalRev)); err != nil {
			return nil, githubsvc.CommitPushResult{}, err
		}
		if deps.GitHubGrants == nil {
			return nil, githubsvc.CommitPushResult{}, execbroker.ErrGrantDenied
		}
		if in.ConfirmSensitive || in.ConfirmDeletions || in.AllowNonEmptyRemote {
			return nil, githubsvc.CommitPushResult{}, execbroker.ErrGrantDenied
		}
		res, err := deps.GitHub.CommitAndPush(ctx, scope.UserID, in.ProjectID, githubsvc.CommitPushRequest{
			Message:             in.Message,
			ExpectedLocalRev:    in.ExpectedLocalRev,
			ExpectedRemoteHead:  in.ExpectedRemoteHead,
			ExpectEmptyRemote:   in.ExpectEmptyRemote,
			ConfirmDeletions:    in.ConfirmDeletions,
			ConfirmSensitive:    in.ConfirmSensitive,
			AllowNonEmptyRemote: in.AllowNonEmptyRemote,
			ActorID:             scope.UserID,
			CredentialID:        scope.CredentialID,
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
					Operation:          "commit_push",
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
		Name:        "github_pull",
		Title:       "Pull from GitHub (Grant-Required)",
		Description: "Pull a pinned remote commit snapshot into Workspace using a single-use scoped grant.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in githubPullInput) (*mcp.CallToolResult, githubsvc.PullResult, error) {
		scope, err := requireGitHubActor(ctx)
		if err != nil {
			return nil, githubsvc.PullResult{}, err
		}
		p, err := loadValidProject(ctx, deps.Projects, in.ProjectID)
		if err != nil {
			return nil, githubsvc.PullResult{}, err
		}
		if err := admitGovernanceMutation(ctx, deps, p.ID, "", p.AuthoringMode, fmt.Sprintf("%d", in.ExpectedLocalRev)); err != nil {
			return nil, githubsvc.PullResult{}, err
		}
		if deps.GitHubGrants == nil {
			return nil, githubsvc.PullResult{}, execbroker.ErrGrantDenied
		}
		if strings.TrimSpace(in.Resolution) != "" {
			return nil, githubsvc.PullResult{}, execbroker.ErrGrantDenied
		}
		res, err := deps.GitHub.Pull(ctx, scope.UserID, in.ProjectID, githubsvc.PullRequestParams{
			ExpectedLocalRev:   in.ExpectedLocalRev,
			ExpectedRemoteHead: in.ExpectedRemoteHead,
			Resolution:         in.Resolution,
			ActorID:            scope.UserID,
			CredentialID:       scope.CredentialID,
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
					Operation:          "pull",
					ExpectedLocalRev:   target.LocalRev,
					ExpectedRemoteHead: target.RemoteHead,
				})
				return gErr
			},
		})
		if err == nil && res.LocalRev > 0 && res.LocalRev != in.ExpectedLocalRev {
			rebindGovernanceRevision(ctx, deps, p.ID, fmt.Sprintf("%d", in.ExpectedLocalRev), fmt.Sprintf("%d", res.LocalRev))
		}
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
		p, err := loadValidProject(ctx, deps.Projects, in.ProjectID)
		if err != nil {
			return nil, githubsvc.PullRequest{}, err
		}
		if err := admitGovernanceMutation(ctx, deps, p.ID, "", p.AuthoringMode, currentProjectRevision(ctx, deps, p)); err != nil {
			return nil, githubsvc.PullRequest{}, err
		}
		if deps.GitHubGrants == nil {
			return nil, githubsvc.PullRequest{}, execbroker.ErrGrantDenied
		}
		pr, err := deps.GitHub.CreatePullRequest(ctx, scope.UserID, in.ProjectID, githubsvc.CreatePRRequest{
			Title: in.Title,
			Body:  in.Body,
			Head:  in.Head,
			Base:  in.Base,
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
				BaseBranch:       target.BaseBranch,
				Operation:        "create_pr",
			})
			return gErr
		})
		return nil, pr, err
	})

	registerGitHubDevTools(s, deps)
	registerGitHubCollabTools(s, deps)
}
