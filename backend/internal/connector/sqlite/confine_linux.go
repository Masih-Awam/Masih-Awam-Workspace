//go:build linux

package sqlite

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"

	"github.com/landlock-lsm/go-landlock/landlock"
)

const sysLandlockCreateRulesetVersion = 444
const landlockCreateRulesetVersionFlag = 1

func probeLandlockABI() int {
	r0, _, errno := syscall.Syscall(sysLandlockCreateRulesetVersion, 0, 0, landlockCreateRulesetVersionFlag)
	if errno != 0 || int(r0) < 0 {
		return 0
	}
	return int(r0)
}

// ConfineProcess applies a kernel-enforced Landlock filesystem boundary around
// the SQLite connector process: only the selected project database directory is
// writable and only necessary system/runtime files are readable. SQLite SQL
// file-access policy is also enforced in-process; this OS layer contains any
// missed engine file operation (ATTACH, VACUUM INTO, virtual-table/file funcs).
func ConfineProcess(scopeRoot string) error {
	if scopeRoot == "" {
		return errors.New("sqlite confinement scope root is empty")
	}
	resolved, err := filepath.EvalSymlinks(scopeRoot)
	if err != nil {
		return fmt.Errorf("resolve sqlite confinement root: %w", err)
	}
	info, err := os.Stat(resolved)
	if err != nil || !info.IsDir() {
		return errors.New("sqlite confinement root is not a directory")
	}
	if probeLandlockABI() < 1 {
		return nil // SQL statement/file policy remains enforced in-process
	}
	readOnly := []string{"/usr", "/bin", "/sbin", "/lib", "/lib64", "/lib32", "/etc"}
	readWriteFiles := []string{"/dev/null", "/dev/zero", "/dev/urandom", "/dev/random", "/dev/tty"}
	rules := []landlock.Rule{
		landlock.RODirs(readOnly...).IgnoreIfMissing(),
		landlock.RWDirs(resolved),
		landlock.RWFiles(readWriteFiles...).IgnoreIfMissing(),
	}
	if err := landlock.V1.RestrictPaths(rules...); err != nil {
		return fmt.Errorf("apply sqlite Landlock confinement: %w", err)
	}
	return nil
}
