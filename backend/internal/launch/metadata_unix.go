//go:build unix

package launch

import (
	"fmt"
	"io"
	"os"

	"golang.org/x/sys/unix"
)

func secureInstanceFile(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("instance metadata must not be a symlink")
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("instance metadata path is not a regular file")
	}
	if info.Mode().Perm()&0o077 != 0 {
		return fmt.Errorf("instance metadata permissions are too open (%o)", info.Mode().Perm())
	}
	if uid, ok := fileUID(info); !ok || uid != uint32(os.Getuid()) {
		return fmt.Errorf("instance metadata is owned by another user")
	}
	return nil
}

func readSecureInstanceFile(path string) ([]byte, error) {
	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0)
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(fd), path)
	if f == nil {
		_ = unix.Close(fd)
		return nil, fmt.Errorf("open instance metadata failed")
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("instance metadata path is not a regular file")
	}
	if info.Mode().Perm()&0o077 != 0 {
		return nil, fmt.Errorf("instance metadata permissions are too open (%o)", info.Mode().Perm())
	}
	if uid, ok := fileUID(info); !ok || uid != uint32(os.Getuid()) {
		return nil, fmt.Errorf("instance metadata is owned by another user")
	}
	raw, err := io.ReadAll(io.LimitReader(f, maxInstanceMetadataBytes+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > maxInstanceMetadataBytes {
		return nil, fmt.Errorf("instance metadata is unexpectedly large")
	}
	return raw, nil
}
