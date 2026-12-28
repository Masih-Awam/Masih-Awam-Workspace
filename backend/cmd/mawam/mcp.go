package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/buildinfo"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/config"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/governance"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/mcpserver"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdeps"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
)

type mcpFlags struct {
	projectsDir string
	taskID      string
}

func parseMCPFlags(args []string) (mcpFlags, error) {
	var f mcpFlags
	fsFlags := flag.NewFlagSet("mcp", flag.ContinueOnError)
	fsFlags.StringVar(&f.projectsDir, "projects-dir", "", "Workspace projects directory override")
	fsFlags.StringVar(&f.taskID, "task-id", "", "Explicit governance task ID for stdio MCP mutations")
	if err := fsFlags.Parse(args); err != nil {
		return f, err
	}
	if strings.TrimSpace(f.taskID) == "" {
		f.taskID = strings.TrimSpace(os.Getenv("MAWAM_TASK_ID"))
	}
	return f, nil
}

func resolveMCPProjectsDir(explicit string) string {
	if trimmed := strings.TrimSpace(explicit); trimmed != "" {
		return trimmed
	}
	if envDir := strings.TrimSpace(os.Getenv("PROJECTS_DIR")); envDir != "" {
		return envDir
	}
	return config.ResolveXDGPaths().ProjectsDir
}

func runMCP(args []string) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return runMCPWithContext(ctx, args)
}

func buildMCPContext(ctx context.Context, taskID string) context.Context {
	if trimmed := strings.TrimSpace(taskID); trimmed != "" {
		// Preserve local OS-user trust boundary: attach only the explicit TaskID
		// without fabricating a synthetic UserID or granting owner-session privileges.
		return mcpserver.WithAuthScope(ctx, mcpserver.AuthScope{
			TaskID: trimmed,
		})
	}
	return ctx
}

func runMCPWithContext(ctx context.Context, args []string) error {
	return runMCPWithOptions(ctx, args, nil, nil)
}

func runMCPWithOptions(ctx context.Context, args []string, gov *governance.Service, transport mcp.Transport) error {
	f, err := parseMCPFlags(args)
	if err != nil {
		return err
	}

	// stdio MCP reserves stdout exclusively for JSON-RPC frames; logs must go to stderr.
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stderr, nil)))

	projectsDir := resolveMCPProjectsDir(f.projectsDir)
	fileProjects, err := store.NewFileProjectStore(projectsDir)
	if err != nil {
		return err
	}

	ctx = buildMCPContext(ctx, f.taskID)
	if gov == nil {
		gov = governance.NewService(nil)
	}
	events := studio.NewEventBus()
	srcSvc := sourcefiles.NewService(projectsDir, events)
	deps := mcpserver.Dependencies{
		Projects:          fileProjects,
		Events:            events,
		ProjectsDir:       projectsDir,
		SourceFiles:       srcSvc,
		ProjectDeps:       projectdeps.NewService(srcSvc, projectsDir),
		Governance:        gov,
		EnforceGovernance: true,
		Version:           buildinfo.Revision,
	}
	if transport != nil {
		return mcpserver.New(deps).Run(ctx, transport)
	}
	return mcpserver.RunStdio(ctx, deps)
}
