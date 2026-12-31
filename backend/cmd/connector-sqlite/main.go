// Command connector-sqlite is the SQLite connector the sandbox runs. See internal/connector/protocol.
package main

import (
	"io"
	"os"

	// Retain the upstream driver module in build info for ModuleVersion reporting.
	// All connector SQL execution uses the authorized fork in internal/connector/sqlite.
	_ "github.com/glebarez/go-sqlite"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/connector/protocol"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/connector/sqlite"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
)

func run(args []string, in io.Reader, out io.Writer) int {
	// The version is the driver's own, so an update means the driver really changed.
	info := protocol.Info{Engine: "sqlite", Name: "SQLite", Driver: "go-sqlite", Version: protocol.ModuleVersion("github.com/glebarez/go-sqlite")}
	return sqlite.RunConnector(info, projectdb.ConfigFromEnv(os.Getenv), args, in, out)
}

var exitFunc = os.Exit

func main() {
	exitFunc(run(os.Args[1:], os.Stdin, os.Stdout))
}
