// Command connector-sqlite is the SQLite connector the sandbox runs. See internal/connector/protocol.
package main

import (
	"io"
	"os"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/connector/protocol"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/connector/sqlite"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
)

func run(args []string, in io.Reader, out io.Writer) int {
	// The version is the driver's own, so an update means the driver really changed.
	info := protocol.Info{Engine: "sqlite", Name: "SQLite", Driver: "go-sqlite", Version: protocol.ModuleVersion("github.com/glebarez/go-sqlite")}
	return protocol.Run(info, sqlite.New(projectdb.ConfigFromEnv(os.Getenv)), args, in, out)
}

var exitFunc = os.Exit

func main() {
	exitFunc(run(os.Args[1:], os.Stdin, os.Stdout))
}
