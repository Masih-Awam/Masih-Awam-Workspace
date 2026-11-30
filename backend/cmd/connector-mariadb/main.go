// Command connector-mariadb is the MariaDB connector the sandbox runs. See internal/connector/protocol.
package main

import (
	"os"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/connector/mysql"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/connector/protocol"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
)

func main() {
	info := protocol.Info{
		Engine:  "mariadb",
		Name:    "MariaDB",
		Driver:  "go-sql-driver/mysql",
		Version: protocol.ModuleVersion("github.com/go-sql-driver/mysql"),
	}
	os.Exit(protocol.Run(info, mysql.New(projectdb.ConfigFromEnv(os.Getenv), "mariadb"), os.Args[1:], os.Stdin, os.Stdout))
}
