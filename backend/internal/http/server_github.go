package httpapi

import "github.com/gofiber/fiber/v2"

func registerGitHubRoutes(v1 fiber.Router, s *server, projectLimit fiber.Handler) {
	v1.Get("/github/status", s.githubStatus)
	v1.Get("/github/oauth/start", s.githubOAuthStart)
	v1.Get("/github/callback", s.githubOAuthCallback)
	v1.Post("/github/device/start", s.sameOriginJSON, s.githubDeviceStart)
	v1.Post("/github/device/poll", s.sameOriginJSON, s.githubDevicePoll)
	v1.Post("/github/disconnect", s.sameOriginJSON, s.githubDisconnect)
	v1.Get("/github/installations", s.githubInstallations)
	v1.Get("/github/repositories", s.githubRepositories)
	v1.Get("/github/repositories/branches", s.githubRepoBranches)
	v1.Get("/github/repositories/detect-mode", s.githubRepoDetectMode)
	v1.Post("/github/repositories", s.sameOriginJSON, projectLimit, s.githubCreateRepository)
	v1.Post("/github/import", s.sameOriginJSON, projectLimit, s.githubImportRepository)

	v1.Get("/projects/:project/github", s.projectGitHubStatus)
	v1.Get("/projects/:project/github/file-diff", s.projectGitHubFileDiff)
	v1.Post("/projects/:project/github/stage", s.sameOriginJSON, projectLimit, s.projectGitHubStage)
	v1.Post("/projects/:project/github/unstage", s.sameOriginJSON, projectLimit, s.projectGitHubUnstage)
	v1.Post("/projects/:project/github/commit", s.sameOriginJSON, projectLimit, s.projectGitHubCommitLocal)
	v1.Post("/projects/:project/github/push", s.sameOriginJSON, projectLimit, s.projectGitHubPush)
	v1.Get("/projects/:project/github/history", s.projectGitHubHistory)
	v1.Get("/projects/:project/github/commits/:sha", s.projectGitHubCommitDetail)
	v1.Get("/projects/:project/github/commits/:sha/file-diff", s.projectGitHubCommitFileDiff)
	v1.Post("/projects/:project/github/link", s.sameOriginJSON, projectLimit, s.projectGitHubLink)
	v1.Post("/projects/:project/github/unlink", s.sameOriginJSON, projectLimit, s.projectGitHubUnlink)
	v1.Get("/projects/:project/github/branches", s.projectGitHubBranches)
	v1.Post("/projects/:project/github/branches", s.sameOriginJSON, projectLimit, s.projectGitHubCreateBranch)
	v1.Post("/projects/:project/github/branch", s.sameOriginJSON, projectLimit, s.projectGitHubSwitchBranch)
	v1.Post("/projects/:project/github/commit-push", s.sameOriginJSON, projectLimit, s.projectGitHubCommitPush)
	v1.Post("/projects/:project/github/pull", s.sameOriginJSON, projectLimit, s.projectGitHubPull)
	v1.Post("/projects/:project/github/pull-requests", s.sameOriginJSON, projectLimit, s.projectGitHubCreatePR)
	v1.Get("/projects/:project/github/grants", s.listGitHubGrants)
	v1.Post("/projects/:project/github/grants", s.sameOriginJSON, projectLimit, s.issueGitHubGrant)
	v1.Post("/projects/:project/github/grants/:grantId/revoke", s.sameOriginJSON, projectLimit, s.revokeGitHubGrant)
}
