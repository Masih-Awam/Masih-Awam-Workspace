package sandboxd

import (
	"archive/tar"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// extractTarSafely extracts a tar stream into dstDir while rejecting path traversal,
// symlinks/hardlinks escaping dstDir, special device nodes, and payloads exceeding maxBytes (MA-17).
func extractTarSafely(r io.Reader, dstDir string, stripComponents int, maxBytes int64) error {
	cleanRoot := filepath.Clean(dstDir)
	if err := os.MkdirAll(cleanRoot, 0o755); err != nil {
		return err
	}
	if info, statErr := os.Lstat(cleanRoot); statErr == nil && info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("%w: extraction root is a symlink %q", ErrToolchainExtractUnsafe, cleanRoot)
	}
	rootPrefix := cleanRoot + string(os.PathSeparator)
	tr := tar.NewReader(r)
	var totalBytes int64

	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("%w: read tar header: %w", ErrToolchainExtractUnsafe, err)
		}

		name := filepath.ToSlash(hdr.Name)
		if strings.HasPrefix(name, "/") {
			return fmt.Errorf("%w: absolute path in archive: %q", ErrToolchainExtractUnsafe, hdr.Name)
		}
		parts := strings.Split(name, "/")
		for _, p := range parts {
			if p == ".." {
				return fmt.Errorf("%w: path traversal in archive: %q", ErrToolchainExtractUnsafe, hdr.Name)
			}
		}
		if stripComponents > 0 {
			if len(parts) <= stripComponents {
				continue
			}
			parts = parts[stripComponents:]
		}
		relPath := filepath.Clean(filepath.Join(parts...))
		if relPath == "." || relPath == "" {
			continue
		}
		if relPath == ".." || strings.HasPrefix(relPath, ".."+string(os.PathSeparator)) || filepath.IsAbs(relPath) {
			return fmt.Errorf("%w: path escapes root: %q", ErrToolchainExtractUnsafe, hdr.Name)
		}

		targetPath := filepath.Join(cleanRoot, relPath)
		if targetPath != cleanRoot && !strings.HasPrefix(targetPath, rootPrefix) {
			return fmt.Errorf("%w: target outside root: %q", ErrToolchainExtractUnsafe, hdr.Name)
		}

		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := ensureNoSymlinkPath(cleanRoot, targetPath); err != nil {
				return err
			}
			if err := os.MkdirAll(targetPath, 0o755); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := ensureNoSymlinkPath(cleanRoot, filepath.Dir(targetPath)); err != nil {
				return err
			}
			if err := ensureNoSymlinkPath(cleanRoot, targetPath); err != nil {
				return err
			}
			if err := rejectExistingNonRegular(targetPath); err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
				return err
			}
			remaining := maxBytes - totalBytes
			if remaining < 0 {
				return fmt.Errorf("%w: extracted size exceeded %d bytes", ErrToolchainExtractUnsafe, maxBytes)
			}
			mode := os.FileMode(hdr.Mode).Perm()
			if mode == 0 {
				mode = 0o644
			}
			outFile, err := os.OpenFile(targetPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
			if err != nil {
				return err
			}
			written, copyErr := io.Copy(outFile, io.LimitReader(tr, remaining+1))
			closeErr := outFile.Close()
			if copyErr != nil {
				return copyErr
			}
			if closeErr != nil {
				return closeErr
			}
			totalBytes += written
			if totalBytes > maxBytes {
				return fmt.Errorf("%w: extracted size exceeded %d bytes", ErrToolchainExtractUnsafe, maxBytes)
			}
		case tar.TypeSymlink:
			linkTarget := hdr.Linkname
			if filepath.IsAbs(linkTarget) || strings.Contains(linkTarget, "\\") {
				return fmt.Errorf("%w: unsafe symlink %q -> %q", ErrToolchainExtractUnsafe, hdr.Name, linkTarget)
			}
			resolved := filepath.Clean(filepath.Join(filepath.Dir(targetPath), linkTarget))
			if resolved != cleanRoot && !strings.HasPrefix(resolved, rootPrefix) {
				return fmt.Errorf("%w: symlink escapes root %q -> %q", ErrToolchainExtractUnsafe, hdr.Name, linkTarget)
			}
			if err := ensureNoSymlinkPath(cleanRoot, filepath.Dir(targetPath)); err != nil {
				return err
			}
			if err := ensureNoSymlinkPath(cleanRoot, targetPath); err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
				return err
			}
			if info, lerr := os.Lstat(targetPath); lerr == nil {
				if info.IsDir() {
					return fmt.Errorf("%w: symlink target conflicts with directory %q", ErrToolchainExtractUnsafe, hdr.Name)
				}
				if err := os.Remove(targetPath); err != nil {
					return err
				}
			}
			if err := os.Symlink(linkTarget, targetPath); err != nil {
				return err
			}
		case tar.TypeLink:
			linkName := filepath.ToSlash(hdr.Linkname)
			if strings.HasPrefix(linkName, "/") {
				return fmt.Errorf("%w: absolute hardlink %q -> %q", ErrToolchainExtractUnsafe, hdr.Name, hdr.Linkname)
			}
			linkParts := strings.Split(linkName, "/")
			for _, p := range linkParts {
				if p == ".." {
					return fmt.Errorf("%w: hardlink traversal %q -> %q", ErrToolchainExtractUnsafe, hdr.Name, hdr.Linkname)
				}
			}
			if stripComponents > 0 && len(linkParts) > stripComponents {
				linkParts = linkParts[stripComponents:]
			}
			resolved := filepath.Clean(filepath.Join(cleanRoot, filepath.Join(linkParts...)))
			if resolved != cleanRoot && !strings.HasPrefix(resolved, rootPrefix) {
				return fmt.Errorf("%w: hardlink escapes root %q -> %q", ErrToolchainExtractUnsafe, hdr.Name, hdr.Linkname)
			}
			if err := ensureNoSymlinkPath(cleanRoot, filepath.Dir(resolved)); err != nil {
				return err
			}
			linkInfo, linkErr := os.Lstat(resolved)
			if linkErr != nil {
				return fmt.Errorf("%w: hardlink source %q: %v", ErrToolchainExtractUnsafe, hdr.Linkname, linkErr)
			}
			if linkInfo.Mode()&os.ModeSymlink != 0 || !linkInfo.Mode().IsRegular() {
				return fmt.Errorf("%w: hardlink source must be a regular file %q", ErrToolchainExtractUnsafe, hdr.Linkname)
			}
			if err := ensureNoSymlinkPath(cleanRoot, filepath.Dir(targetPath)); err != nil {
				return err
			}
			if err := ensureNoSymlinkPath(cleanRoot, targetPath); err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
				return err
			}
			if err := rejectExistingNonRegular(targetPath); err != nil {
				return err
			}
			if err := os.Remove(targetPath); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
			if err := os.Link(resolved, targetPath); err != nil {
				return err
			}
		case tar.TypeXHeader, tar.TypeXGlobalHeader, tar.TypeGNULongName, tar.TypeGNULongLink:
			continue
		default:
			return fmt.Errorf("%w: unsupported tar entry type %q for %q", ErrToolchainExtractUnsafe, hdr.Typeflag, hdr.Name)
		}
	}
}
