package sqlite

import (
	"fmt"
	"io"
	"os"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/connector/protocol"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
)

// RunConnector is the single shipped entrypoint for SQLite connector execution.
// Both the standalone connector-sqlite binary and the multicall built-in
// `mawam _connector sqlite` path call it, guaranteeing the same kernel
// confinement (where supported) and the always-on engine SQLite authorizer.
func RunConnector(info protocol.Info, cfg projectdb.Config, args []string, in io.Reader, out io.Writer) int {
	if cfg.ScopeRoot != "" {
		if err := ConfineProcess(cfg.ScopeRoot); err != nil {
			_, _ = fmt.Fprintln(os.Stderr, "sqlite connector filesystem confinement failed")
			return 1
		}
	}
	return protocol.Run(info, New(cfg), args, in, out)
}
