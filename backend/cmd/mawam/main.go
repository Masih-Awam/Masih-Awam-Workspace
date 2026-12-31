// Command mawam is the unified Masih Awam Workspace CLI, web/API server, and OS-sandbox runner.
package main

import (
	"fmt"
	"os"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/buildinfo"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandboxd"
)

var exitFunc = os.Exit

func main() {
	if len(os.Args) >= 3 && os.Args[1] == "_connector" {
		exitFunc(runBuiltinConnector(os.Args[2], os.Args[3:]))
		return
	}
	if len(os.Args) >= 2 && os.Args[1] == "-healthcheck" {
		exitFunc(healthcheckCmd(os.Args[2:]))
		return
	}
	if len(os.Args) < 2 {
		printHelp()
		return
	}

	cmd := os.Args[1]
	args := os.Args[2:]

	var err error
	switch cmd {
	case "serve":
		err = runServe(args)
	case "mcp":
		err = runMCP(args)
	case "start":
		err = runStart(args)
	case "desktop":
		err = runDesktop(args)
	case "stop":
		err = runStop(args)
	case "restart":
		err = runRestart(args)
	case "status":
		err = runStatus(args)
	case "logs":
		err = runLogs(args)
	case "doctor":
		err = runDoctor(args)
	case "sandbox-setup":
		err = sandboxd.RunWindowsSandboxSetupCLI(args)
	case "reset-admin-password":
		err = runResetAdminPassword(args)
	case "adopt-unowned-projects":
		err = runAdoptUnownedProjects(args)
	case "adopt-legacy-sqlite":
		err = runAdoptLegacySQLite(args)
	case "healthcheck":
		exitFunc(healthcheckCmd(args))
		return
	case "version", "-v", "--version":
		fmt.Printf("mawam %s\n", buildinfo.Identity())
		return
	case "help", "-h", "--help":
		printHelp()
		return
	default:
		fmt.Fprintf(os.Stderr, "Unknown command %q\n\n", cmd)
		printHelp()
		exitFunc(2)
		return
	}

	if err != nil {
		fmt.Fprintf(os.Stderr, "mawam %s: %v\n", cmd, err)
		exitFunc(1)
	}
}

func printHelp() {
	fmt.Print(`Masih Awam Workspace CLI (` + buildinfo.Identity() + `)

Usage:
  mawam <command> [options]

Commands:
  serve                   Run the Workspace web UI, API, OIDC, and sandbox in the foreground
  mcp                     Run the standalone stdio MCP server for local AI agents
  desktop                 Launch or focus the installed native desktop window (never a browser)
  start                   Start Workspace as a background daemon
  stop                    Stop the background daemon
  restart                 Restart the background daemon
  status                  Show daemon status and local URL
  logs                    Show or follow daemon logs (-f, --tail N)
  doctor                  Check OS sandbox drivers, directories, runtime, and health (--json)
  sandbox-setup           Provision or repair the native Windows sandbox (same-account administrator UAC approval)
  reset-admin-password    Reset admin password (TTY prompt, --password-file, --password-stdin, or ADMIN_PASSWORD_FILE)
  adopt-unowned-projects  Assign legacy ownerless projects (--owner-email|--owner-id; --id...|--all)
  adopt-legacy-sqlite     Offline adoption of an absent/ambiguous legacy SQLite database (--project, --database)
  healthcheck             Exit 0 if the local server responds to /healthz
  version                 Print version/revision

Options (serve / start / desktop):
  --port <port>           HTTP listen port (default: 8787, or $PORT)
  --bind <host>           Bind address (default: 127.0.0.1, or $BIND_HOST)
  --issuer <url>          Public OIDC issuer URL (default: http://localhost:<port>)
  --web-dir <path>        Override built SPA directory instead of embedded assets
  --open                  Open Workspace in your default browser once ready
`)
}
