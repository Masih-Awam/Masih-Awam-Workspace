package httpapi

import (
	"context"
	"errors"
	"log/slog"

	"github.com/gofiber/fiber/v2"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandbox"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

// Sandbox is what the app needs from the sandbox service: the database connectors, toolchains, and the work they do.
// The app never connects to a project's database itself.
type Sandbox interface {
	List(ctx context.Context) ([]projectdb.Item, error)
	Install(ctx context.Context, engine string) (projectdb.Item, error)
	Skip(ctx context.Context, engine string) (projectdb.Item, error)
	Test(ctx context.Context, req projectdb.Request) (projectdb.Result, error)
	SaveConnection(ctx context.Context, project string, in projectdb.SaveConnection) (projectdb.ConnectionInfo, error)
	Connection(ctx context.Context, project string) (projectdb.ConnectionInfo, error)
	DeleteConnection(ctx context.Context, project string) error
	Data(ctx context.Context, project string, req projectdb.DataRequest) (projectdb.DataResult, error)
	ListToolchains(ctx context.Context) ([]toolchain.Item, error)
	InstallToolchain(ctx context.Context, stack string) (toolchain.Item, error)
	VerifyToolchain(ctx context.Context, stack string, files []toolchain.File) (toolchain.VerifyResult, error)
	RunToolchainTests(ctx context.Context, stack string, files []toolchain.File, nameRegex string) (toolchain.TestRunResult, error)
}

// requireUser finds the signed-in user. When there is none it has already answered 401 and ok is false, so the
// caller must return err (which is nil then) without touching the user.
func (s *server) requireUser(c *fiber.Ctx) (user *domain.User, ok bool, err error) {
	user, err = s.currentUser(c)
	if errors.Is(err, domain.ErrNotFound) {
		return nil, false, c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "unauthenticated"})
	}
	return user, err == nil, err
}

// sandboxProblem turns a sandbox error into the answer the browser gets.
func sandboxProblem(c *fiber.Ctx, err error) error {
	switch {
	case errors.Is(err, sandbox.ErrNotInstalled):
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{"error": "not_installed"})
	case errors.Is(err, sandbox.ErrToolchainNotInstalled):
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{"error": "toolchain_not_installed"})
	case errors.Is(err, sandbox.ErrUnknownEngine):
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "unknown_engine"})
	case errors.Is(err, sandbox.ErrUnknownToolchain):
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "unknown_toolchain"})
	case errors.Is(err, sandbox.ErrNothingToSkip):
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{"error": "nothing_to_skip"})
	case errors.Is(err, sandbox.ErrBadRequest):
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid_request"})
	case errors.Is(err, sandbox.ErrNoConnection):
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{"error": "no_connection"})
	case errors.Is(err, sandbox.ErrNotConfigured):
		return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{"error": "sandbox_not_configured"})
	}
	slog.Warn("sandbox request failed", "err", err)
	return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{"error": "sandbox_unavailable"})
}

// connectors lists the database connectors with their state: not installed, installed, or an update waiting.
func (s *server) connectors(c *fiber.Ctx) error {
	if _, ok, err := s.requireUser(c); !ok {
		return err
	}
	items, err := s.opt.Sandbox.List(c.UserContext())
	if err != nil {
		return sandboxProblem(c, err)
	}
	return c.JSON(items)
}

// connectorInstall installs a connector, or updates it to the version bundled in the sandbox.
func (s *server) connectorInstall(c *fiber.Ctx) error {
	user, ok, err := s.requireUser(c)
	if !ok {
		return err
	}
	item, err := s.opt.Sandbox.Install(c.UserContext(), c.Params("engine"))
	if err != nil {
		return sandboxProblem(c, err)
	}
	slog.Info("connector installed", "user", user.Email, "engine", item.Engine, "version", item.Installed)
	return c.JSON(item)
}

// connectorSkip declines the waiting update; a newer one will ask again.
func (s *server) connectorSkip(c *fiber.Ctx) error {
	if _, ok, err := s.requireUser(c); !ok {
		return err
	}
	item, err := s.opt.Sandbox.Skip(c.UserContext(), c.Params("engine"))
	if err != nil {
		return sandboxProblem(c, err)
	}
	return c.JSON(item)
}

// dbTest checks a project's database connection through the sandbox. The password travels in the body only.
func (s *server) dbTest(c *fiber.Ctx) error {
	if _, ok, err := s.requireUser(c); !ok {
		return err
	}
	var req projectdb.Request
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid body")
	}
	res, err := s.opt.Sandbox.Test(c.UserContext(), req)
	if err != nil {
		return sandboxProblem(c, err)
	}
	return c.JSON(res)
}

// saveConnection stores a project's database connection in the sandbox, encrypted. The password goes in and is never
// sent back: the answer only says who the connection points at.
func (s *server) saveConnection(c *fiber.Ctx) error {
	if _, ok, err := s.requireUser(c); !ok {
		return err
	}
	var in projectdb.SaveConnection
	if err := c.BodyParser(&in); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid body")
	}
	info, err := s.opt.Sandbox.SaveConnection(c.UserContext(), c.Params("project"), in)
	if err != nil {
		return sandboxProblem(c, err)
	}
	return c.JSON(info)
}

// connection says who a project's saved connection points at, without any secret.
func (s *server) connection(c *fiber.Ctx) error {
	if _, ok, err := s.requireUser(c); !ok {
		return err
	}
	info, err := s.opt.Sandbox.Connection(c.UserContext(), c.Params("project"))
	if err != nil {
		return sandboxProblem(c, err)
	}
	return c.JSON(info)
}

// deleteConnection forgets a project's saved connection, for example when the project is deleted.
func (s *server) deleteConnection(c *fiber.Ctx) error {
	if _, ok, err := s.requireUser(c); !ok {
		return err
	}
	if err := s.opt.Sandbox.DeleteConnection(c.UserContext(), c.Params("project")); err != nil {
		return sandboxProblem(c, err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}

// data runs one operation on a project's real database: describe a table, list or change its rows, or create
// tables. The sandbox uses the saved connection; the request cannot bring credentials, and the SQL is built by the
// connector, never taken from the browser. Creating tables for real is logged (who, which project, how many).
func (s *server) data(c *fiber.Ctx) error {
	user, ok, err := s.requireUser(c)
	if !ok {
		return err
	}
	var req projectdb.DataRequest
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid body")
	}
	if req.Action == projectdb.ActionSync || req.Action == projectdb.ActionRollback {
		return fiber.NewError(fiber.StatusBadRequest, "use publish or rollback endpoint")
	}
	if req.Action == projectdb.ActionQuery {
		return fiber.NewError(fiber.StatusBadRequest, "use query endpoint")
	}
	if len(req.Schema) > 63 || projectdb.HasControl(req.Schema) {
		return fiber.NewError(fiber.StatusBadRequest, "invalid schema")
	}
	// Whatever the browser put here is ignored by the sandbox; clear it so nothing suggests otherwise.
	req.Connection = projectdb.Request{}
	req.RollbackStatements = nil
	res, err := s.opt.Sandbox.Data(c.UserContext(), c.Params("project"), req)
	if err != nil {
		return sandboxProblem(c, err)
	}
	if req.Action == projectdb.ActionApply && !req.DryRun {
		slog.Info("tables applied", "user", user.Email, "project", c.Params("project"), "tables", len(req.Tables), "ok", res.OK, "applied", res.Applied)
	}
	return c.JSON(res)
}
