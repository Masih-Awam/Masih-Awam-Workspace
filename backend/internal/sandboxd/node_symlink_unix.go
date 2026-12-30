//go:build !windows

package sandboxd

import "os"

func platformSymlink(oldname, newname string) error { return os.Symlink(oldname, newname) }

// replacePlatformLink atomically replaces an existing symlink at newname.
func replacePlatformLink(oldname, newname string) error { return os.Rename(oldname, newname) }

func createWindowsJunction(_, _ string) error {
	return os.ErrInvalid
}
