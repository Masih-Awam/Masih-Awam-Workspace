package main

import (
	"fmt"
	"os"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/connector/mysql"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/connector/postgres"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/connector/protocol"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/connector/sqlite"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
)

var builtinConnectorEngines = []string{"sqlite", "postgres", "mysql", "mariadb"}

func runBuiltinConnector(engine string, args []string) int {
	cfg := projectdb.ConfigFromEnv(os.Getenv)
	switch engine {
	case "sqlite":
		info := protocol.Info{
			Engine:  "sqlite",
			Name:    "SQLite",
			Driver:  "go-sqlite",
			Version: protocol.ModuleVersion("github.com/glebarez/go-sqlite"),
		}
		return protocol.Run(info, sqlite.New(cfg), args, os.Stdin, os.Stdout)
	case "postgres":
		info := protocol.Info{
			Engine:  "postgres",
			Name:    "PostgreSQL",
			Driver:  "pgx",
			Version: protocol.ModuleVersion("github.com/jackc/pgx/v5"),
		}
		return protocol.Run(info, postgres.New(cfg), args, os.Stdin, os.Stdout)
	case "mysql":
		info := protocol.Info{
			Engine:  "mysql",
			Name:    "MySQL",
			Driver:  "go-sql-driver/mysql",
			Version: protocol.ModuleVersion("github.com/go-sql-driver/mysql"),
		}
		return protocol.Run(info, mysql.New(cfg, "mysql"), args, os.Stdin, os.Stdout)
	case "mariadb":
		info := protocol.Info{
			Engine:  "mariadb",
			Name:    "MariaDB",
			Driver:  "go-sql-driver/mysql",
			Version: protocol.ModuleVersion("github.com/go-sql-driver/mysql"),
		}
		return protocol.Run(info, mysql.New(cfg, "mariadb"), args, os.Stdin, os.Stdout)
	default:
		fmt.Fprintf(os.Stderr, "unknown builtin connector engine %q\n", engine)
		return 2
	}
}
