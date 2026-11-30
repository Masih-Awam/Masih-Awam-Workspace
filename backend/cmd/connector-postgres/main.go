// Command connector-postgres is the PostgreSQL connector the sandbox runs. See internal/connector/protocol.
package main

import (
	"os"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/connector/postgres"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/connector/protocol"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
)

func main() {
	// The version is the driver's own, so an update means the driver really changed.
	info := protocol.Info{Engine: "postgres", Name: "PostgreSQL", Driver: "pgx", Version: protocol.ModuleVersion("github.com/jackc/pgx/v5")}
	os.Exit(protocol.Run(info, postgres.New(projectdb.ConfigFromEnv(os.Getenv)), os.Args[1:], os.Stdin, os.Stdout))
}
