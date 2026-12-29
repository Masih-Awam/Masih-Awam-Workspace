//go:build !windows

package sandboxd

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

func platformExeName(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

func goBinaryFileName() string    { return platformExeName("go") }
func goplsBinaryFileName() string { return platformExeName("gopls") }

func trustedGoExecutablePermissions(path string, info os.FileInfo) error {
	if info.Mode().Perm()&0o111 == 0 {
		return fmt.Errorf("%w: Go compiler is not an executable regular file: %s", ErrMissingPrerequisite, path)
	}
	if info.Mode().Perm()&0o022 != 0 {
		return fmt.Errorf("%w: Go compiler executable must not be group/world writable: %s", ErrMissingPrerequisite, path)
	}
	return nil
}

func trustedGoRootPermissions(path string, info os.FileInfo) error {
	if info.Mode().Perm()&0o022 != 0 {
		return fmt.Errorf("%w: verified Go compiler GOROOT must not be group/world writable: %s", ErrMissingPrerequisite, path)
	}
	return nil
}

func platformPathsEqual(a, b string) bool {
	return filepath.Clean(a) == filepath.Clean(b)
}
