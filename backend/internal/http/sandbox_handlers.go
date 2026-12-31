package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strings"

	"github.com/gofiber/fiber/v2"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/dependency"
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
	Readiness(ctx context.Context) (toolchain.ReadinessStatus, error)
	InstallToolchain(ctx context.Context, stack string, profiles ...string) (toolchain.Item, error)
	VerifyToolchain(ctx context.Context, stack string, files []toolchain.File, routes []string) (toolchain.VerifyResult, error)
	RunToolchainTests(ctx context.Context, stack string, files []toolchain.File, nameRegex string) (toolchain.TestRunResult, error)
	AuditToolchain(ctx context.Context, stack string, packageJSON string) (toolchain.DependencyAuditReport, error)
	StartRuntime(ctx context.Context, project string, req toolchain.RuntimeStartRequest) (toolchain.RuntimeStatus, error)
	StopRuntime(ctx context.Context, project string) (toolchain.RuntimeStatus, error)
	RuntimeStatus(ctx context.Context, project string) (toolchain.RuntimeStatus, error)
	ListRuntimeStatuses(ctx context.Context) ([]toolchain.RuntimeStatus, error)
	ProxyRuntime(ctx context.Context, project, method, tailPath, rawQuery string, headers http.Header, body []byte) (*http.Response, error)
	RecheckConnectors(ctx context.Context) ([]projectdb.Item, error)
	RecheckToolchains(ctx context.Context) ([]toolchain.Item, error)
	StartDependencyOperation(ctx context.Context, req dependency.Request) (dependency.Operation, error)
	ListDependencyOperations(ctx context.Context, kind dependency.Kind, targetID string, limit int) ([]dependency.Operation, error)
	GetDependencyOperation(ctx context.Context, id string, after int64) (dependency.Operation, error)
	RetryDependencyOperation(ctx context.Context, id string) (dependency.Operation, error)
}

// requireUser finds the signed-in user. When there is none it has already answered 401 and ok is false, so the
// caller must return err (which is nil then) without touching the user.
func (s *server) requireUser(c *fiber.Ctx) (user *domain.User, ok bool, err error) {
	user, err = s.currentUser(c)
	if errors.Is(err, domain.ErrNotFound) {
		return nil, false, writeProblem(c, fiber.StatusUnauthorized, "unauthenticated", "Authentication is required to access this resource.")
	}
	return user, err == nil, err
}

// sandboxProblem turns a sandbox error into an RFC 9457 Problem Details response.
func sandboxProblem(c *fiber.Ctx, err error) error {
	if de := dependency.AsError(err); de != nil {
		return writeDependencyProblem(c, de, "")
	}
	switch {
	case errors.Is(err, sandbox.ErrNotInstalled):
		return writeProblem(c, fiber.StatusConflict, "not_installed", "The requested database connector is not installed.")
	case errors.Is(err, sandbox.ErrToolchainNotInstalled):
		return writeProblem(c, fiber.StatusConflict, "toolchain_not_installed", "The requested toolchain is not installed.")
	case errors.Is(err, sandbox.ErrUnknownEngine):
		return writeProblem(c, fiber.StatusNotFound, "unknown_engine", "The requested database engine is unknown.")
	case errors.Is(err, sandbox.ErrUnknownToolchain):
		return writeProblem(c, fiber.StatusNotFound, "unknown_toolchain", "The requested toolchain is unknown.")
	case errors.Is(err, sandbox.ErrNothingToSkip):
		return writeProblem(c, fiber.StatusConflict, "nothing_to_skip", "There is no pending connector update to skip.")
	case errors.Is(err, sandbox.ErrBadRequest):
		fields := append([]any{"path", c.Path(), "err", err}, traceLogFields(c)...)
		slog.Warn("sandbox rejected request", fields...)
		return writeProblem(c, fiber.StatusBadRequest, "invalid_request", "The sandbox rejected the request parameters.")
	case errors.Is(err, sandbox.ErrNoConnection):
		return writeProblem(c, fiber.StatusConflict, "no_connection", "No database connection is configured for this project.")
	case errors.Is(err, sandbox.ErrNotConfigured):
		return writeProblem(c, fiber.StatusServiceUnavailable, "sandbox_not_configured", "The sandbox service is not configured.")
	case errors.Is(err, sandbox.ErrEgressUnavailable):
		fields := append([]any{"path", c.Path(), "err", err}, traceLogFields(c)...)
		slog.Warn("sandbox egress unavailable", fields...)
		return writeProblem(c, fiber.StatusBadGateway, "sandbox_egress_unavailable", "The sandbox could not reach the allowlisted toolchain registry. Check sandbox HTTPS egress and DNS.")
	case errors.Is(err, sandbox.ErrToolchainChecksum):
		return writeProblem(c, fiber.StatusBadGateway, "toolchain_checksum_mismatch", "Downloaded toolchain archive failed SHA-256 verification. Retry installation.")
	case errors.Is(err, sandbox.ErrToolchainDownload):
		return writeProblem(c, fiber.StatusBadGateway, "toolchain_download_failed", "Failed to download or extract the toolchain package from the registry. Retry installation.")
	case errors.Is(err, context.DeadlineExceeded):
		fields := append([]any{"path", c.Path(), "err", err}, traceLogFields(c)...)
		slog.Warn("sandbox request timed out", fields...)
		return writeProblem(c, fiber.StatusGatewayTimeout, "sandbox_timeout", "The sandbox service timed out while processing the request.")
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		fields := append([]any{"path", c.Path(), "err", err}, traceLogFields(c)...)
		slog.Warn("sandbox network timeout", fields...)
		return writeProblem(c, fiber.StatusGatewayTimeout, "sandbox_timeout", "The sandbox service timed out while processing the request.")
	}
	fields := append([]any{"path", c.Path(), "err", err}, traceLogFields(c)...)
	slog.Warn("sandbox request failed", fields...)
	return writeProblem(c, fiber.StatusServiceUnavailable, "sandbox_unavailable", "The sandbox service is temporarily unavailable.")
}

// connectors lists the database connectors with their state: not installed, installed, or an update waiting.
func (s *server) connectors(c *fiber.Ctx) error {
	if _, ok, err := s.requireUser(c); !ok {
		return err
	}
	var items []projectdb.Item
	var err error
	if c.Query("recheck") == "1" {
		items, err = s.opt.Sandbox.RecheckConnectors(c.UserContext())
	} else {
		items, err = s.opt.Sandbox.List(c.UserContext())
	}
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
	if !s.isInstanceAdmin(user) {
		return writeProblem(c, fiber.StatusForbidden, "instance_admin_required", "Instance administrator permission is required to install connectors.")
	}
	item, err := s.opt.Sandbox.Install(dependency.WithActor(c.UserContext(), user.ID), c.Params("engine"))
	if err != nil {
		return sandboxProblem(c, err)
	}
	slog.Info("connector installed", "userId", user.ID, "engine", item.Engine, "version", item.Installed)
	return c.JSON(item)
}

// connectorSkip declines the waiting update; a newer one will ask again.
func (s *server) connectorSkip(c *fiber.Ctx) error {
	user, ok, err := s.requireUser(c)
	if !ok {
		return err
	}
	if !s.isInstanceAdmin(user) {
		return writeProblem(c, fiber.StatusForbidden, "instance_admin_required", "Instance administrator permission is required to skip connector updates.")
	}
	item, err := s.opt.Sandbox.Skip(c.UserContext(), c.Params("engine"))
	if err != nil {
		return sandboxProblem(c, err)
	}
	return c.JSON(item)
}

// dbTest checks a project's database connection through the sandbox. The password travels in the body only.
// When projectId is supplied, ownership is verified and the preflight resolves the same
// project-scoped target as execution; otherwise SQLite preflight uses an isolated probe scope.
func (s *server) dbTest(c *fiber.Ctx) error {
	user, ok, err := s.requireUser(c)
	if !ok {
		return err
	}
	var req projectdb.Request
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid body")
	}
	projectID := strings.TrimSpace(req.ProjectID)
	if projectID != "" {
		if !domain.ValidProjectID(projectID) {
			return writeProblem(c, fiber.StatusBadRequest, "invalid_project", "Invalid project identifier.")
		}
		if s.opt.Projects == nil {
			return writeProblem(c, fiber.StatusServiceUnavailable, "projects_not_configured", "Projects are not configured on this server.")
		}
		p, pErr := s.opt.Projects.ProjectByID(c.UserContext(), projectID)
		if pErr != nil {
			return projectError(c, pErr)
		}
		if !canAccessProject(user, p) {
			return writeProblem(c, fiber.StatusForbidden, "project_access_denied", "You do not have permission to access this project.")
		}
		req.ProjectID = p.ID
	} else if strings.EqualFold(strings.TrimSpace(req.Engine), "sqlite") {
		req.ProjectID = projectdb.ProbeProject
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
	p, _, ok, err := s.loadAuthorizedProject(c)
	if !ok {
		return err
	}
	var in projectdb.SaveConnection
	if err := c.BodyParser(&in); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid body")
	}
	info, err := s.opt.Sandbox.SaveConnection(c.UserContext(), p.ID, in)
	if err != nil {
		return sandboxProblem(c, err)
	}
	return c.JSON(info)
}

// connection says who a project's saved connection points at, without any secret.
func (s *server) connection(c *fiber.Ctx) error {
	p, _, ok, err := s.loadAuthorizedProject(c)
	if !ok {
		return err
	}
	info, err := s.opt.Sandbox.Connection(c.UserContext(), p.ID)
	if err != nil {
		return sandboxProblem(c, err)
	}
	return c.JSON(info)
}

// deleteConnection forgets a project's saved connection, for example when the project is deleted.
func (s *server) deleteConnection(c *fiber.Ctx) error {
	p, _, ok, err := s.loadAuthorizedProject(c)
	if !ok {
		return err
	}
	if err := s.opt.Sandbox.DeleteConnection(c.UserContext(), p.ID); err != nil {
		return sandboxProblem(c, err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}

// data runs one operation on a project's real database: describe a table, list or change its rows, or create
// tables. The sandbox uses the saved connection; the request cannot bring credentials, and the SQL is built by the
// connector, never taken from the browser. Creating tables for real is logged (who, which project, how many).
func (s *server) data(c *fiber.Ctx) error {
	p, user, ok, err := s.loadAuthorizedProject(c)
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
	res, err := s.opt.Sandbox.Data(c.UserContext(), p.ID, req)
	if err != nil {
		return sandboxProblem(c, err)
	}
	if req.Action == projectdb.ActionApply && !req.DryRun {
		slog.Info("tables applied", "userId", user.ID, "project", p.ID, "tables", len(req.Tables), "ok", res.OK, "applied", res.Applied)
	}
	return c.JSON(res)
}
