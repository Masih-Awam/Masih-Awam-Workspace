package sourcefiles

import (
	"errors"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// CleanRelativePath validates and normalizes a project-relative source path.
func CleanRelativePath(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", ErrInvalidPath
	}
	if strings.ContainsRune(trimmed, 0) {
		return "", ErrInvalidPath
	}
	for i := 0; i < len(trimmed); i++ {
		if trimmed[i] < 0x20 || trimmed[i] == 0x7f {
			return "", ErrInvalidPath
		}
	}
	norm := strings.ReplaceAll(trimmed, `\`, "/")
	if strings.HasPrefix(norm, "/") {
		return "", ErrInvalidPath
	}
	// Reject Windows drive prefixes like C:foo
	if len(norm) >= 2 && norm[1] == ':' && ((norm[0] >= 'a' && norm[0] <= 'z') || (norm[0] >= 'A' && norm[0] <= 'Z')) {
		return "", ErrInvalidPath
	}
	cleaned := path.Clean(norm)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.HasPrefix(cleaned, "/") {
		return "", ErrInvalidPath
	}
	segments := strings.Split(cleaned, "/")
	for _, seg := range segments {
		if seg == "" || seg == "." || seg == ".." || len(seg) > 255 {
			return "", ErrInvalidPath
		}
		if isReservedSegment(seg) {
			return "", ErrInvalidPath
		}
	}
	return cleaned, nil
}

func isReservedSegment(seg string) bool {
	switch seg {
	case ".git", ".mawam", "node_modules", "target", ".revisions", ".revision.json", ".lock",
		".checkpoints", ".handoff.json", ".reports", "dist", "build", ".cache", "__pycache__":
		return true
	}
	if seg == ".env" || (strings.HasPrefix(seg, ".env.") && seg != ".env.example") {
		return true
	}
	return false
}

// SafeJoin resolves rel under root and verifies that no existing symlink escapes root.
func SafeJoin(root, rel string) (string, error) {
	clean, err := CleanRelativePath(rel)
	if err != nil {
		return "", err
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	if resolvedRoot, err := filepath.EvalSymlinks(absRoot); err == nil {
		absRoot = resolvedRoot
	}
	joined := filepath.Join(absRoot, filepath.FromSlash(clean))
	if joined != absRoot && !strings.HasPrefix(joined, absRoot+string(filepath.Separator)) {
		return "", ErrPathEscape
	}

	// Walk segments from root down to verify no existing component is a symlink escaping root.
	cur := absRoot
	for _, seg := range strings.Split(clean, "/") {
		cur = filepath.Join(cur, seg)
		info, lErr := os.Lstat(cur)
		if lErr != nil {
			if errors.Is(lErr, os.ErrNotExist) {
				continue
			}
			return "", lErr
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return "", ErrPathEscape
		}
	}
	return joined, nil
}
