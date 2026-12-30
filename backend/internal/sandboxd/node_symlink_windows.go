//go:build windows

package sandboxd

import (
	"errors"
	"os"
	"path/filepath"
)

// platformSymlink creates a directory junction for relative directory targets (the Node.js
// active revision link) and delegates file symlinks to os.Symlink when supported.
func platformSymlink(oldname, newname string) error {
	// Resolve relative targets against the link's parent, matching os.Symlink semantics.
	target := oldname
	if !filepath.IsAbs(target) {
		target = filepath.Join(filepath.Dir(newname), target)
	}
	if info, err := os.Stat(target); err == nil && info.IsDir() {
		return createWindowsJunction(target, newname)
	}
	return os.Symlink(oldname, newname)
}

// replacePlatformLink replaces an existing link at newname. Windows MoveFileEx cannot
// overwrite an existing directory reparse point, so the old junction is moved aside,
// the new junction is moved into place, and the old junction is removed (rollback on error).
func replacePlatformLink(oldname, newname string) error {
	if _, err := os.Lstat(newname); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return os.Rename(oldname, newname)
		}
		return err
	}
	backup := newname + ".old-" + randHex(6)
	if err := os.Rename(newname, backup); err != nil {
		return err
	}
	if err := os.Rename(oldname, newname); err != nil {
		_ = os.Rename(backup, newname)
		return err
	}
	// A junction is a reparse-point directory; os.Remove deletes the link, not the target.
	if err := os.Remove(backup); err != nil {
		_ = removeAllForce(backup)
	}
	return nil
}
