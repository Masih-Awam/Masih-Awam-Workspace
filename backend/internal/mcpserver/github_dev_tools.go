package mcpserver

import (
	"context"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/execbroker"
	githubsvc "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/github"
)

type githubSwitchBranchInput struct {
	ProjectID          string `json:"projectId" jsonschema:"Workspace project ID"`
	GrantID            string `json:"grantId" jsonschema:"Scoped switch_branch grant ID"`
	Branch             string `json:"branch" jsonschema:"Existing target branch name"`
	ExpectedRepoID     int64  `json:"expectedRepoId,omitempty" jsonschema:"Optional expected GitHub repository ID"`
	ExpectedLocalRev   int64  `json:"expectedLocalRevision" jsonschema:"Expected local project revision"`
	ExpectedRemoteHead string `json:"expectedRemoteHead" jsonschema:"Expected target branch remote head SHA (empty if empty repo)"`
	ExpectEmptyRemote  bool   `json:"expectEmptyRemote,omitempty" jsonschema:"True only if target branch is empty"`
}

type githubFileDiffInput struct {
	ProjectID          string `json:"projectId" jsonschema:"Workspace project ID"`
	Path               string `json:"path" jsonschema:"Project-relative file path"`
	Scope              string `json:"scope,omitempty" jsonschema:"Diff scope: working or staged (defaults to working)"`
	ExpectedLocalRev   int64  `json:"expectedLocalRevision,omitempty" jsonschema:"Optional expected local revision"`
	ExpectedRemoteHead string `json:"expectedRemoteHead,omitempty" jsonschema:"Optional expected remote head SHA"`
}

type githubStageInput struct {
	ProjectID            string   `json:"projectId" jsonschema:"Workspace project ID"`
	GrantID              string   `json:"grantId" jsonschema:"Scoped stage or unstage grant ID"`
	Paths                []string `json:"paths" jsonschema:"Explicit non-empty list of file paths to stage or unstage (no implicit stage-all)"`
	ExpectedLocalRev     int64    `json:"expectedLocalRevision" jsonschema:"Expected local project revision"`
	ExpectedStagedDigest string   `json:"expectedStagedDigest,omitempty" jsonschema:"Optional expected staged digest for OCC"`
}

type githubLocalCommitInput struct {
	ProjectID        string `json:"projectId" jsonschema:"Workspace project ID"`
	GrantID          string `json:"grantId" jsonschema:"Scoped commit_local grant ID"`
	Message          string `json:"message" jsonschema:"Local commit message"`
	ExpectedDigest   string `json:"expectedStagedDigest,omitempty" jsonschema:"Optional expected staged digest"`
	ExpectedLocalRev int64  `json:"expectedLocalRevision" jsonschema:"Expected local project revision"`
	ConfirmDeletions bool   `json:"confirmDeletions,omitempty" jsonschema:"Explicit confirmation for staged deletions"`
	ConfirmSensitive bool   `json:"confirmSensitive,omitempty" jsonschema:"Explicit confirmation for non-blocking sensitive content warnings"`
}

type githubPushPendingInput struct {
	ProjectID            string `json:"projectId" jsonschema:"Workspace project ID"`
	GrantID              string `json:"grantId" jsonschema:"Scoped push_pending grant ID"`
	ExpectedLocalRev     int64  `json:"expectedLocalRevision" jsonschema:"Expected local project revision"`
	ExpectedRemoteHead   string `json:"expectedRemoteHead" jsonschema:"Expected remote branch head SHA"`
	ExpectEmptyRemote    bool   `json:"expectEmptyRemote,omitempty" jsonschema:"True only when bootstrapping an empty remote branch"`
	ExpectedPendingTipID string `json:"expectedPendingTipId" jsonschema:"Expected tip ID of pending local commit queue"`
	ExpectedPendingCount int    `json:"expectedPendingCount" jsonschema:"Expected number of pending local commits"`
}

type githubHistoryInput struct {
	ProjectID string `json:"projectId" jsonschema:"Workspace project ID"`
	Branch    string `json:"branch,omitempty" jsonschema:"Optional branch name (defaults to bound branch)"`
	Scope     string `json:"scope,omitempty" jsonschema:"History scope: current, all, or local"`
	Page      int    `json:"page,omitempty" jsonschema:"Page number (1-indexed)"`
	PerPage   int    `json:"perPage,omitempty" jsonschema:"Commits per page (max 50)"`
}

type githubCommitDetailInput struct {
	ProjectID string `json:"projectId" jsonschema:"Workspace project ID"`
	SHA       string `json:"sha" jsonschema:"Commit SHA or local commit ID"`
}

func authorizeLocalGitHubOp(ctx context.Context, deps Dependencies, scope AuthScope, projectID, grantID, op string, expectedLocalRev int64) (int64, string, int64, int64, error) {
	if deps.GitHubGrants == nil {
		return 0, "", 0, 0, execbroker.ErrGrantDenied
	}
	st, err := deps.GitHub.ProjectStatus(ctx, scope.UserID, projectID)
	if err != nil {
		return 0, "", 0, 0, err
	}
	if !st.Linked || st.Binding == nil {
		return 0, "", 0, 0, githubsvc.ErrNotFound
	}
	_, gErr := deps.GitHubGrants.AuthorizeAndConsume(execbroker.AuthorizeGitHubGrantRequest{
		GrantID:          grantID,
		ActorID:          scope.UserID,
		CredentialID:     scope.CredentialID,
		ProjectID:        projectID,
		ConnectionUserID: scope.UserID,
		GitHubUserID:     st.Binding.GitHubUserID,
		InstallationID:   st.Binding.InstallationID,
		RepoID:           st.Binding.RepoID,
		Branch:           st.Binding.Branch,
		Operation:        op,
		ExpectedLocalRev: expectedLocalRev,
	})
	return st.Binding.RepoID, st.Binding.Branch, st.Binding.GitHubUserID, st.Binding.InstallationID, gErr
}

func registerGitHubDevTools(s *mcp.Server, deps Dependencies) {
	readOnly := &mcp.ToolAnnotations{ReadOnlyHint: true}

	mcp.AddTool(s, &mcp.Tool{
		Name:        "github_switch_branch",
		Title:       "Switch GitHub Branch & Sync Snapshot (Grant-Required)",
		Description: "Switch to an authorized existing GitHub branch and synchronize its pinned target snapshot. Rejects dirty, staged, or pending local changes.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in githubSwitchBranchInput) (*mcp.CallToolResult, githubsvc.SwitchBranchAndSyncResult, error) {
		scope, err := requireGitHubActor(ctx)
		if err != nil {
			return nil, githubsvc.SwitchBranchAndSyncResult{}, err
		}
		p, err := loadValidProject(ctx, deps.Projects, in.ProjectID)
		if err != nil {
			return nil, githubsvc.SwitchBranchAndSyncResult{}, err
		}
		if err := admitGovernanceMutation(ctx, deps, p.ID, "", p.AuthoringMode, fmt.Sprintf("%d", in.ExpectedLocalRev)); err != nil {
			return nil, githubsvc.SwitchBranchAndSyncResult{}, err
		}
		if deps.GitHubGrants == nil {
			return nil, githubsvc.SwitchBranchAndSyncResult{}, execbroker.ErrGrantDenied
		}
		res, err := deps.GitHub.SwitchBranchAndSync(ctx, scope.UserID, in.ProjectID, githubsvc.SwitchBranchAndSyncRequest{
			TargetBranch:       in.Branch,
			ExpectedRepoID:     in.ExpectedRepoID,
			ExpectedLocalRev:   in.ExpectedLocalRev,
			ExpectedRemoteHead: in.ExpectedRemoteHead,
			ExpectEmptyRemote:  in.ExpectEmptyRemote,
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
					Operation:          "switch_branch",
					ExpectedLocalRev:   target.LocalRev,
					ExpectedRemoteHead: target.RemoteHead,
					ExpectEmptyRemote:  target.IsEmptyRemote,
				})
				return gErr
			},
		})
		if err == nil && res.LocalRevision > 0 && res.LocalRevision != in.ExpectedLocalRev {
			rebindGovernanceRevision(ctx, deps, p.ID, fmt.Sprintf("%d", in.ExpectedLocalRev), fmt.Sprintf("%d", res.LocalRevision))
		}
		return nil, res, err
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "github_file_diff",
		Title:       "Inspect GitHub File Diff",
		Description: "Return bounded per-file working or staged diff for a linked project.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in githubFileDiffInput) (*mcp.CallToolResult, githubsvc.FileDiffDTO, error) {
		scope, err := requireGitHubActor(ctx)
		if err != nil {
			return nil, githubsvc.FileDiffDTO{}, err
		}
		if _, err := loadValidProject(ctx, deps.Projects, in.ProjectID); err != nil {
			return nil, githubsvc.FileDiffDTO{}, err
		}
		diffScope := strings.TrimSpace(in.Scope)
		if diffScope == "" {
			diffScope = "working"
		}
		dto, err := deps.GitHub.ProjectFileDiffScoped(ctx, scope.UserID, in.ProjectID, in.Path, in.ExpectedRemoteHead, in.ExpectedLocalRev, diffScope)
		return nil, dto, err
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "github_stage",
		Title:       "Stage Explicit Files (Grant-Required)",
		Description: "Stage explicit saved file paths and exact revision bytes for local commit. Implicit stage-all is forbidden.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in githubStageInput) (*mcp.CallToolResult, githubsvc.ProjectStatusDTO, error) {
		scope, err := requireGitHubActor(ctx)
		if err != nil {
			return nil, githubsvc.ProjectStatusDTO{}, err
		}
		p, err := loadValidProject(ctx, deps.Projects, in.ProjectID)
		if err != nil {
			return nil, githubsvc.ProjectStatusDTO{}, err
		}
		if len(in.Paths) == 0 {
			return nil, githubsvc.ProjectStatusDTO{}, fmt.Errorf("explicit paths are required (implicit stage-all is forbidden)")
		}
		if err := admitGovernanceMutation(ctx, deps, p.ID, "", p.AuthoringMode, fmt.Sprintf("%d", in.ExpectedLocalRev)); err != nil {
			return nil, githubsvc.ProjectStatusDTO{}, err
		}
		repoID, branch, ghUID, instID, err := authorizeLocalGitHubOp(ctx, deps, scope, in.ProjectID, in.GrantID, "stage", in.ExpectedLocalRev)
		if err != nil {
			return nil, githubsvc.ProjectStatusDTO{}, err
		}
		st, err := deps.GitHub.StagePaths(ctx, scope.UserID, in.ProjectID, githubsvc.StageRequest{
			Paths:                  in.Paths,
			ExpectedLocalRev:       in.ExpectedLocalRev,
			ExpectedRepoID:         repoID,
			ExpectedBranch:         branch,
			ExpectedStagedDigest:   in.ExpectedStagedDigest,
			ExpectedGitHubUserID:   ghUID,
			ExpectedInstallationID: instID,
		})
		return nil, st, err
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "github_unstage",
		Title:       "Unstage Explicit Files (Grant-Required)",
		Description: "Remove explicit file paths from the project staging ledger.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in githubStageInput) (*mcp.CallToolResult, githubsvc.ProjectStatusDTO, error) {
		scope, err := requireGitHubActor(ctx)
		if err != nil {
			return nil, githubsvc.ProjectStatusDTO{}, err
		}
		p, err := loadValidProject(ctx, deps.Projects, in.ProjectID)
		if err != nil {
			return nil, githubsvc.ProjectStatusDTO{}, err
		}
		if len(in.Paths) == 0 {
			return nil, githubsvc.ProjectStatusDTO{}, fmt.Errorf("explicit paths are required")
		}
		if err := admitGovernanceMutation(ctx, deps, p.ID, "", p.AuthoringMode, fmt.Sprintf("%d", in.ExpectedLocalRev)); err != nil {
			return nil, githubsvc.ProjectStatusDTO{}, err
		}
		repoID, branch, ghUID, instID, err := authorizeLocalGitHubOp(ctx, deps, scope, in.ProjectID, in.GrantID, "unstage", in.ExpectedLocalRev)
		if err != nil {
			return nil, githubsvc.ProjectStatusDTO{}, err
		}
		st, err := deps.GitHub.UnstagePaths(ctx, scope.UserID, in.ProjectID, githubsvc.StageRequest{
			Paths:                  in.Paths,
			ExpectedLocalRev:       in.ExpectedLocalRev,
			ExpectedRepoID:         repoID,
			ExpectedBranch:         branch,
			ExpectedStagedDigest:   in.ExpectedStagedDigest,
			ExpectedGitHubUserID:   ghUID,
			ExpectedInstallationID: instID,
		})
		return nil, st, err
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "github_commit",
		Title:       "Create Local Durable Commit (Grant-Required)",
		Description: "Commit only currently staged snapshots to the durable local commit ledger without writing to GitHub.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in githubLocalCommitInput) (*mcp.CallToolResult, githubsvc.LocalCommitSummary, error) {
		scope, err := requireGitHubActor(ctx)
		if err != nil {
			return nil, githubsvc.LocalCommitSummary{}, err
		}
		p, err := loadValidProject(ctx, deps.Projects, in.ProjectID)
		if err != nil {
			return nil, githubsvc.LocalCommitSummary{}, err
		}
		if err := admitGovernanceMutation(ctx, deps, p.ID, "", p.AuthoringMode, fmt.Sprintf("%d", in.ExpectedLocalRev)); err != nil {
			return nil, githubsvc.LocalCommitSummary{}, err
		}
		repoID, branch, ghUID, instID, err := authorizeLocalGitHubOp(ctx, deps, scope, in.ProjectID, in.GrantID, "commit_local", in.ExpectedLocalRev)
		if err != nil {
			return nil, githubsvc.LocalCommitSummary{}, err
		}
		sum, err := deps.GitHub.CommitLocal(ctx, scope.UserID, in.ProjectID, githubsvc.LocalCommitRequest{
			Message:                in.Message,
			ExpectedDigest:         in.ExpectedDigest,
			ExpectedRepoID:         repoID,
			ExpectedBranch:         branch,
			ExpectedGitHubUserID:   ghUID,
			ExpectedInstallationID: instID,
			ConfirmDeletions:       in.ConfirmDeletions,
			ConfirmSensitive:       in.ConfirmSensitive,
		})
		return nil, sum, err
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "github_push",
		Title:       "Push Pending Local Commits (Grant-Required)",
		Description: "Push only pending local commits in FIFO order to the bound GitHub branch using strict remote head guards.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in githubPushPendingInput) (*mcp.CallToolResult, githubsvc.PushPendingResult, error) {
		scope, err := requireGitHubActor(ctx)
		if err != nil {
			return nil, githubsvc.PushPendingResult{}, err
		}
		p, err := loadValidProject(ctx, deps.Projects, in.ProjectID)
		if err != nil {
			return nil, githubsvc.PushPendingResult{}, err
		}
		if err := admitGovernanceMutation(ctx, deps, p.ID, "", p.AuthoringMode, fmt.Sprintf("%d", in.ExpectedLocalRev)); err != nil {
			return nil, githubsvc.PushPendingResult{}, err
		}
		if deps.GitHubGrants == nil {
			return nil, githubsvc.PushPendingResult{}, execbroker.ErrGrantDenied
		}
		st, err := deps.GitHub.ProjectStatus(ctx, scope.UserID, in.ProjectID)
		if err != nil {
			return nil, githubsvc.PushPendingResult{}, err
		}
		if !st.Linked || st.Binding == nil {
			return nil, githubsvc.PushPendingResult{}, githubsvc.ErrNotFound
		}
		res, err := deps.GitHub.PushPendingCommits(ctx, scope.UserID, in.ProjectID, githubsvc.PushPendingRequest{
			ExpectedRemoteHead:     in.ExpectedRemoteHead,
			ExpectEmptyRemote:      in.ExpectEmptyRemote,
			ExpectedRepoID:         st.Binding.RepoID,
			ExpectedBranch:         st.Binding.Branch,
			ExpectedPendingTipID:   in.ExpectedPendingTipID,
			ExpectedPendingCount:   in.ExpectedPendingCount,
			ExpectedGitHubUserID:   st.Binding.GitHubUserID,
			ExpectedInstallationID: st.Binding.InstallationID,
			ActorID:                scope.UserID,
			CredentialID:           scope.CredentialID,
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
					Operation:          "push_pending",
					ExpectedLocalRev:   in.ExpectedLocalRev,
					ExpectedRemoteHead: target.RemoteHead,
					ExpectEmptyRemote:  target.IsEmptyRemote,
				})
				return gErr
			},
		})
		return nil, res, err
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "github_history",
		Title:       "List GitHub & Local Commit History",
		Description: "Return bounded paginated commit history with parent refs and pending local commits.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in githubHistoryInput) (*mcp.CallToolResult, githubsvc.HistoryResponse, error) {
		scope, err := requireGitHubActor(ctx)
		if err != nil {
			return nil, githubsvc.HistoryResponse{}, err
		}
		if _, err := loadValidProject(ctx, deps.Projects, in.ProjectID); err != nil {
			return nil, githubsvc.HistoryResponse{}, err
		}
		perPage := in.PerPage
		if perPage <= 0 || perPage > 50 {
			perPage = 25
		}
		hist, err := deps.GitHub.GetHistory(ctx, scope.UserID, in.ProjectID, in.Branch, in.Scope, in.Page, perPage)
		return nil, hist, err
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "github_commit_detail",
		Title:       "Get GitHub Commit Detail",
		Description: "Inspect metadata, parent SHAs, and changed file list for a single remote or local commit.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in githubCommitDetailInput) (*mcp.CallToolResult, githubsvc.RemoteCommitDetail, error) {
		scope, err := requireGitHubActor(ctx)
		if err != nil {
			return nil, githubsvc.RemoteCommitDetail{}, err
		}
		if _, err := loadValidProject(ctx, deps.Projects, in.ProjectID); err != nil {
			return nil, githubsvc.RemoteCommitDetail{}, err
		}
		det, err := deps.GitHub.GetCommitDetail(ctx, scope.UserID, in.ProjectID, in.SHA)
		return nil, det, err
	})
}
