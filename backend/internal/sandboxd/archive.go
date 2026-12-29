package sandboxd

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// extractZipArchive safely extracts a ZIP archive into dstDir, optionally stripping
// leading path components. It rejects absolute paths, traversal, symlinks, special
// files, excessive entry counts, and payloads exceeding maxBytes.
func extractZipArchive(zipPath, dstDir string, stripComponents int, maxBytes int64) error {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return fmt.Errorf("%w: open zip archive: %v", ErrToolchainExtract, err)
	}
	defer func() { _ = zr.Close() }()
	if len(zr.File) > 5000 {
		return fmt.Errorf("%w: archive has too many entries (%d)", ErrToolchainExtractUnsafe, len(zr.File))
	}
	if err := os.MkdirAll(dstDir, 0o755); err != nil {
		return fmt.Errorf("%w: %v", ErrToolchainStateWrite, err)
	}
	cleanRoot := filepath.Clean(dstDir)
	rootPrefix := cleanRoot + string(os.PathSeparator)
	var total int64
	for _, f := range zr.File {
		name := strings.ReplaceAll(f.Name, `\`, "/")
		if strings.HasPrefix(name, "/") || strings.Contains(name, ":") {
			return fmt.Errorf("%w: unsafe archive path %q", ErrToolchainExtractUnsafe, f.Name)
		}
		parts := strings.Split(name, "/")
		for _, p := range parts {
			if p == ".." {
				return fmt.Errorf("%w: unsafe archive path %q", ErrToolchainExtractUnsafe, f.Name)
			}
		}
		if stripComponents > 0 {
			nonEmpty := make([]string, 0, len(parts))
			for _, p := range parts {
				if p != "" {
					nonEmpty = append(nonEmpty, p)
				}
			}
			if len(nonEmpty) <= stripComponents {
				continue
			}
			parts = nonEmpty[stripComponents:]
		}
		rel := filepath.Clean(filepath.FromSlash(strings.Join(parts, "/")))
		if rel == "." || rel == "" {
			continue
		}
		target := filepath.Join(cleanRoot, rel)
		if target != cleanRoot && !strings.HasPrefix(target, rootPrefix) {
			return fmt.Errorf("%w: archive path escapes root %q", ErrToolchainExtractUnsafe, f.Name)
		}
		mode := f.Mode()
		if mode&os.ModeSymlink != 0 || (!mode.IsDir() && !mode.IsRegular()) {
			return fmt.Errorf("%w: unsupported archive entry type %q", ErrToolchainExtractUnsafe, f.Name)
		}
		if f.FileInfo().IsDir() || strings.HasSuffix(f.Name, "/") {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return fmt.Errorf("%w: %v", ErrToolchainStateWrite, err)
			}
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return fmt.Errorf("%w: %v", ErrToolchainExtract, err)
		}
		remaining := maxBytes - total
		if remaining < 0 {
			_ = rc.Close()
			return fmt.Errorf("%w: archive exceeds extracted size bound", ErrToolchainExtractUnsafe)
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			_ = rc.Close()
			return fmt.Errorf("%w: %v", ErrToolchainStateWrite, err)
		}
		perm := mode.Perm()
		if perm == 0 {
			perm = 0o644
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm)
		if err != nil {
			_ = rc.Close()
			return fmt.Errorf("%w: %v", ErrToolchainStateWrite, err)
		}
		n, copyErr := io.Copy(out, io.LimitReader(rc, remaining+1))
		closeErr := out.Close()
		_ = rc.Close()
		if copyErr != nil {
			return fmt.Errorf("%w: %v", ErrToolchainExtract, copyErr)
		}
		if closeErr != nil {
			return fmt.Errorf("%w: %v", ErrToolchainStateWrite, closeErr)
		}
		total += n
		if total > maxBytes {
			return fmt.Errorf("%w: archive exceeds extracted size bound", ErrToolchainExtractUnsafe)
		}
	}
	return nil
}
