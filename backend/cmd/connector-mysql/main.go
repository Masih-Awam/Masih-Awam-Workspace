// Command connector-mysql is the MySQL connector the sandbox runs. See internal/connector/protocol.
package main

import (
	"io"
	"os"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/connector/mysql"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/connector/protocol"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
)

func run(args []string, in io.Reader, out io.Writer) int {
	info := protocol.Info{
		Engine:  "mysql",
		Name:    "MySQL",
		Driver:  "go-sql-driver/mysql",
		Version: protocol.ModuleVersion("github.com/go-sql-driver/mysql"),
	}
	return protocol.Run(info, mysql.New(projectdb.ConfigFromEnv(os.Getenv), "mysql"), args, in, out)
}

var exitFunc = os.Exit

func main() {
	exitFunc(run(os.Args[1:], os.Stdin, os.Stdout))
}
