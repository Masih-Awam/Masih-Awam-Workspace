// Command connector-postgres is the PostgreSQL connector the sandbox runs. See internal/connector/protocol.
package main

import (
	"io"
	"os"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/connector/postgres"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/connector/protocol"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
)

func run(args []string, in io.Reader, out io.Writer) int {
	// The version is the driver's own, so an update means the driver really changed.
	info := protocol.Info{Engine: "postgres", Name: "PostgreSQL", Driver: "pgx", Version: protocol.ModuleVersion("github.com/jackc/pgx/v5")}
	return protocol.Run(info, postgres.New(projectdb.ConfigFromEnv(os.Getenv)), args, in, out)
}

var exitFunc = os.Exit

func main() {
	exitFunc(run(os.Args[1:], os.Stdin, os.Stdout))
}
