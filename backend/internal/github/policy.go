package github

import (
	"path"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
)

var secretPrefixes = []string{
	"ghp_",
	"gho_",
	"ghu_",
	"ghs_",
	"github_pat_",
	"AKIA",
	"-----BEGIN PRIVATE KEY-----",
	"-----BEGIN RSA PRIVATE KEY-----",
	"-----BEGIN OPENSSH PRIVATE KEY-----",
}

// ValidBranchName validates a Git branch name without shell metacharacters or traversal.
func ValidBranchName(name string) bool {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" || len(trimmed) > 200 || trimmed != name {
		return false
	}
	if strings.HasPrefix(trimmed, "-") || strings.HasPrefix(trimmed, "/") || strings.HasSuffix(trimmed, "/") || strings.HasSuffix(trimmed, ".lock") {
		return false
	}
	if strings.Contains(trimmed, "..") || strings.Contains(trimmed, "//") || strings.Contains(trimmed, "@{") || strings.ContainsAny(trimmed, " \t\r\n~^:?*[\\") {
		return false
	}
	return true
}

// ValidateImportPath validates a repository-relative path for safe import into Workspace.
// Returns (cleanPath, skipReason). If skipReason is non-empty, the path must not be imported.
func ValidateImportPath(raw string) (string, string) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", "empty path"
	}
	clean, err := sourcefiles.CleanRelativePath(trimmed)
	if err != nil {
		return "", "reserved or unsafe path"
	}
	if isBlockedExtension(clean) {
		return "", "blocked credential, key, or database file"
	}
	return clean, ""
}

// ValidateExportPath validates a path before exporting/pushing to GitHub.
// Blocks internal Workspace files, secrets, databases, and .github/workflows/* by default.
func ValidateExportPath(raw string) (string, string) {
	clean, reason := ValidateImportPath(raw)
	if reason != "" {
		return "", reason
	}
	if strings.HasPrefix(clean, ".github/workflows/") || clean == ".github/workflows" {
		return "", "GitHub Actions workflow files cannot be modified without explicit workflow permission"
	}
	return clean, ""
}

// ScanContentWarnings performs a bounded, best-effort check for high-confidence secret patterns.
// This is a safety net only and does not claim to be a complete secret scanner.
func ScanContentWarnings(relPath string, content []byte) string {
	if len(content) == 0 || isBinaryBytes(content) {
		return ""
	}
	sample := content
	if len(sample) > 256*1024 {
		sample = sample[:256*1024]
	}
	s := string(sample)
	for _, prefix := range secretPrefixes {
		if strings.Contains(s, prefix) {
			return "contains potential secret or private key material (" + prefix + "...)"
		}
	}
	if strings.HasSuffix(strings.ToLower(path.Base(relPath)), ".secret") {
		return "filename suggests secret material"
	}
	return ""
}

func isBlockedExtension(cleanPath string) bool {
	base := strings.ToLower(path.Base(cleanPath))
	if base == ".ds_store" || base == "thumbs.db" {
		return true
	}
	for _, ext := range []string{".db", ".sqlite", ".sqlite3", ".pem", ".key", ".p12", ".pfx"} {
		if strings.HasSuffix(base, ext) {
			return true
		}
	}
	return false
}
