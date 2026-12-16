// Command mawam is the unified Masih Awam Workspace CLI, web/API server, and OS-sandbox runner.
package main

import (
	"fmt"
	"os"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/buildinfo"
)

func main() {
	if len(os.Args) >= 3 && os.Args[1] == "_connector" {
		os.Exit(runBuiltinConnector(os.Args[2], os.Args[3:]))
	}
	if len(os.Args) >= 2 && os.Args[1] == "-healthcheck" {
		os.Exit(healthcheckCmd(os.Args[2:]))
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
	case "start":
		err = runStart(args)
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
	case "reset-admin-password":
		err = runResetAdminPassword(args)
	case "healthcheck":
		os.Exit(healthcheckCmd(args))
	case "version", "-v", "--version":
		fmt.Printf("mawam %s\n", buildinfo.Revision)
		return
	case "help", "-h", "--help":
		printHelp()
		return
	default:
		fmt.Fprintf(os.Stderr, "Unknown command %q\n\n", cmd)
		printHelp()
		os.Exit(2)
	}

	if err != nil {
		fmt.Fprintf(os.Stderr, "mawam %s: %v\n", cmd, err)
		os.Exit(1)
	}
}

func printHelp() {
	fmt.Print(`Masih Awam Workspace CLI (` + buildinfo.Revision + `)

Usage:
  mawam <command> [options]

Commands:
  serve                   Run the Workspace web UI, API, OIDC, and sandbox in the foreground
  start                   Start Workspace as a background daemon
  stop                    Stop the background daemon
  restart                 Restart the background daemon
  status                  Show daemon status and local URL
  logs                    Show or follow daemon logs (-f, --tail N)
  doctor                  Check OS sandbox drivers, directories, runtime, and health (--json)
  reset-admin-password    Reset the administrator password from ADMIN_PASSWORD[_FILE] or --password
  healthcheck             Exit 0 if the local server responds to /healthz
  version                 Print version/revision

Options (serve / start):
  --port <port>           HTTP listen port (default: 8787, or $PORT)
  --bind <host>           Bind address (default: 127.0.0.1, or $BIND_HOST)
  --issuer <url>          Public OIDC issuer URL (default: http://localhost:<port>)
  --web-dir <path>        Override built SPA directory instead of embedded assets
  --nexus-url <url>       Masih Awam Nexus URL (optional)
  --open                  Open Workspace in your default browser once ready
`)
}
