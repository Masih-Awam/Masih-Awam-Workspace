package governance

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// MaxPhysicalLines is the hard repository-wide limit per applicable source/test file (AGENTS.md §3.5).
const MaxPhysicalLines = 800

// LineViolation records a single file exceeding MaxPhysicalLines.
type LineViolation struct {
	Path  string `json:"path"`
	Lines int    `json:"lines"`
	Limit int    `json:"limit"`
}

// CountPhysicalLines counts physical lines in raw, including blank lines and comments.
// Empty input returns 0. Both LF and CRLF are handled, and a missing trailing newline
// still counts the final non-empty line.
func CountPhysicalLines(raw []byte) int {
	if len(raw) == 0 {
		return 0
	}
	count := 0
	for _, b := range raw {
		if b == '\n' {
			count++
		}
	}
	if raw[len(raw)-1] != '\n' {
		count++
	}
	return count
}

var excludedDirNames = map[string]bool{
	".git":         true,
	"node_modules": true,
	"dist":         true,
	"target":       true,
	".venv":        true,
	".mawam":       true,
	".execbroker":  true,
	"coverage":     true,
	".vite":        true,
	".next":        true,
}

var excludedExactFiles = map[string]bool{
	"package-lock.json": true,
	"pnpm-lock.yaml":    true,
	"yarn.lock":         true,
	"cargo.lock":        true,
	"go.sum":            true,
	"bun.lockb":         true,
	"bun.lock":          true,
}

var applicableExtensions = map[string]bool{
	".go":     true,
	".ts":     true,
	".tsx":    true,
	".js":     true,
	".jsx":    true,
	".mjs":    true,
	".cjs":    true,
	".rs":     true,
	".py":     true,
	".rb":     true,
	".java":   true,
	".kt":     true,
	".cs":     true,
	".php":    true,
	".vue":    true,
	".svelte": true,
	".css":    true,
	".scss":   true,
	".html":   true,
	".sql":    true,
	".sh":     true,
	".bash":   true,
	".zsh":    true,
	".ps1":    true,
	".yaml":   true,
	".yml":    true,
	".toml":   true,
}

var applicableConfigFiles = map[string]bool{
	"makefile":             true,
	"dockerfile":           true,
	"tsconfig.json":        true,
	"biome.json":           true,
	"mawam.workspace.json": true,
	"package.json":         true,
}

// IsApplicableSourcePath reports whether relPath is subject to the 800-line hard limit.
// Generated source files and source-like configuration are explicitly included; lockfiles,
// binary assets, and vendor/build output directories are excluded.
func IsApplicableSourcePath(relPath string) bool {
	slash := filepath.ToSlash(strings.TrimSpace(relPath))
	if slash == "" {
		return false
	}
	parts := strings.Split(slash, "/")
	for _, seg := range parts[:len(parts)-1] {
		if excludedDirNames[strings.ToLower(seg)] {
			return false
		}
	}
	base := strings.ToLower(parts[len(parts)-1])
	if excludedExactFiles[base] {
		return false
	}
	if applicableConfigFiles[base] {
		return true
	}
	ext := strings.ToLower(filepath.Ext(base))
	return applicableExtensions[ext]
}

// CheckFilesLineLimits checks a map of relative path -> file bytes against MaxPhysicalLines.
func CheckFilesLineLimits(files map[string][]byte) []LineViolation {
	paths := make([]string, 0, len(files))
	for p := range files {
		paths = append(paths, p)
	}
	sort.Strings(paths)

	var violations []LineViolation
	for _, p := range paths {
		if !IsApplicableSourcePath(p) {
			continue
		}
		lines := CountPhysicalLines(files[p])
		if lines > MaxPhysicalLines {
			violations = append(violations, LineViolation{
				Path:  filepath.ToSlash(p),
				Lines: lines,
				Limit: MaxPhysicalLines,
			})
		}
	}
	return violations
}

// CheckDirLineLimits walks rootDir and returns all applicable files exceeding MaxPhysicalLines.
func CheckDirLineLimits(rootDir string) ([]LineViolation, error) {
	var violations []LineViolation
	err := filepath.WalkDir(rootDir, func(p string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			if p != rootDir && excludedDirNames[strings.ToLower(d.Name())] {
				return filepath.SkipDir
			}
			return nil
		}
		rel, rErr := filepath.Rel(rootDir, p)
		if rErr != nil {
			return rErr
		}
		slash := filepath.ToSlash(rel)
		if !IsApplicableSourcePath(slash) {
			return nil
		}
		raw, rErr := os.ReadFile(p)
		if rErr != nil {
			return rErr
		}
		lines := CountPhysicalLines(raw)
		if lines > MaxPhysicalLines {
			violations = append(violations, LineViolation{
				Path:  slash,
				Lines: lines,
				Limit: MaxPhysicalLines,
			})
		}
		return nil
	})
	sort.Slice(violations, func(i, j int) bool {
		return violations[i].Path < violations[j].Path
	})
	return violations, err
}

// FormatLineViolations formats violations into a concise, actionable diagnostic message.
func FormatLineViolations(violations []LineViolation) string {
	if len(violations) == 0 {
		return ""
	}
	parts := make([]string, 0, len(violations))
	for _, v := range violations {
		parts = append(parts, fmt.Sprintf("%s (%d > %d lines)", v.Path, v.Lines, v.Limit))
	}
	return fmt.Sprintf("%d file(s) exceed the %d-line limit: %s", len(violations), MaxPhysicalLines, strings.Join(parts, "; "))
}
