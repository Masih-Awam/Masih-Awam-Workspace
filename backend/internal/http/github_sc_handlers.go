package httpapi

import (
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"

	githubsvc "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/github"
)

func (s *server) projectGitHubStage(c *fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	user, ok, err := s.requireUser(c)
	if !ok {
		return err
	}
	if s.github == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "github_unconfigured", "GitHub integration is unavailable.")
	}
	var req githubsvc.StageRequest
	if err := c.BodyParser(&req); err != nil {
		return writeProblem(c, fiber.StatusBadRequest, "bad_request", "Invalid JSON body.")
	}
	status, err := s.github.StagePaths(c.UserContext(), user.ID, c.Params("project"), req)
	if err != nil {
		return githubProblem(c, err)
	}
	return c.JSON(status)
}

func (s *server) projectGitHubUnstage(c *fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	user, ok, err := s.requireUser(c)
	if !ok {
		return err
	}
	if s.github == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "github_unconfigured", "GitHub integration is unavailable.")
	}
	var req githubsvc.StageRequest
	if err := c.BodyParser(&req); err != nil {
		return writeProblem(c, fiber.StatusBadRequest, "bad_request", "Invalid JSON body.")
	}
	status, err := s.github.UnstagePaths(c.UserContext(), user.ID, c.Params("project"), req)
	if err != nil {
		return githubProblem(c, err)
	}
	return c.JSON(status)
}

func (s *server) projectGitHubCommitLocal(c *fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	user, ok, err := s.requireUser(c)
	if !ok {
		return err
	}
	if s.github == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "github_unconfigured", "GitHub integration is unavailable.")
	}
	var req githubsvc.LocalCommitRequest
	if err := c.BodyParser(&req); err != nil {
		return writeProblem(c, fiber.StatusBadRequest, "bad_request", "Invalid JSON body.")
	}
	commit, err := s.github.CommitLocal(c.UserContext(), user.ID, c.Params("project"), req)
	if err != nil {
		return githubProblem(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(commit)
}

func (s *server) projectGitHubPush(c *fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	user, ok, err := s.requireUser(c)
	if !ok {
		return err
	}
	if s.github == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "github_unconfigured", "GitHub integration is unavailable.")
	}
	var req githubsvc.PushPendingRequest
	if err := c.BodyParser(&req); err != nil {
		return writeProblem(c, fiber.StatusBadRequest, "bad_request", "Invalid JSON body.")
	}
	req.ActorID = user.ID
	res, err := s.github.PushPendingCommits(c.UserContext(), user.ID, c.Params("project"), req)
	if err != nil {
		return githubProblem(c, err)
	}
	return c.JSON(res)
}

func (s *server) projectGitHubHistory(c *fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	user, ok, err := s.requireUser(c)
	if !ok {
		return err
	}
	if s.github == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "github_unconfigured", "GitHub integration is unavailable.")
	}
	branch := strings.TrimSpace(c.Query("branch"))
	scope := strings.TrimSpace(c.Query("scope", "branch"))
	page, _ := strconv.Atoi(c.Query("page", "1"))
	perPage, _ := strconv.Atoi(c.Query("per_page", "25"))
	var pinnedRefs map[string]string
	if rawRefs := strings.TrimSpace(c.Query("refs")); rawRefs != "" {
		pinnedRefs = make(map[string]string)
		for _, pair := range strings.Split(rawRefs, ",") {
			if b, sha, ok := strings.Cut(pair, ":"); ok && strings.TrimSpace(b) != "" && strings.TrimSpace(sha) != "" {
				pinnedRefs[strings.TrimSpace(b)] = strings.TrimSpace(sha)
			}
		}
	}
	res, err := s.github.GetHistory(c.UserContext(), user.ID, c.Params("project"), branch, scope, page, perPage, pinnedRefs)
	if err != nil {
		return githubProblem(c, err)
	}
	return c.JSON(res)
}

func (s *server) projectGitHubCommitDetail(c *fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	user, ok, err := s.requireUser(c)
	if !ok {
		return err
	}
	if s.github == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "github_unconfigured", "GitHub integration is unavailable.")
	}
	sha := strings.TrimSpace(c.Params("sha"))
	res, err := s.github.GetCommitDetail(c.UserContext(), user.ID, c.Params("project"), sha)
	if err != nil {
		return githubProblem(c, err)
	}
	return c.JSON(res)
}

func (s *server) projectGitHubCommitFileDiff(c *fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	user, ok, err := s.requireUser(c)
	if !ok {
		return err
	}
	if s.github == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "github_unconfigured", "GitHub integration is unavailable.")
	}
	sha := strings.TrimSpace(c.Params("sha"))
	filePath := strings.TrimSpace(c.Query("path"))
	res, err := s.github.GetCommitFileDiff(c.UserContext(), user.ID, c.Params("project"), sha, filePath)
	if err != nil {
		return githubProblem(c, err)
	}
	return c.JSON(res)
}
