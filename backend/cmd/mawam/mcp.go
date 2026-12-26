package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/buildinfo"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/config"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/governance"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/mcpserver"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
)

type mcpFlags struct {
	projectsDir string
}

func parseMCPFlags(args []string) (mcpFlags, error) {
	var f mcpFlags
	fsFlags := flag.NewFlagSet("mcp", flag.ContinueOnError)
	fsFlags.StringVar(&f.projectsDir, "projects-dir", "", "Workspace projects directory override")
	if err := fsFlags.Parse(args); err != nil {
		return f, err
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

func runMCPWithContext(ctx context.Context, args []string) error {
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

	return mcpserver.RunStdio(ctx, mcpserver.Dependencies{
		Projects:          fileProjects,
		Events:            studio.NewEventBus(),
		ProjectsDir:       projectsDir,
		Governance:        governance.NewService(nil),
		EnforceGovernance: true,
		Version:           buildinfo.Revision,
	})
}
