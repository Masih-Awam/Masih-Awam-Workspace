package github

import (
	"bytes"
	"path"
	"regexp"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
)

type secretPatternRule struct {
	name     string
	category string
	severity string
	re       *regexp.Regexp
}

var secretPatternRules = []secretPatternRule{
	{
		name:     "AWS Access Key ID",
		category: "secret",
		severity: "block",
		re:       regexp.MustCompile(`\b(?:AKIA|ASIA|AIDA|AROA)[0-9A-Z]{16}\b`),
	},
	{
		name:     "GitHub Personal Access Token",
		category: "secret",
		severity: "block",
		re:       regexp.MustCompile(`\b(?:ghp|gho|ghu|ghs|ghr)_[A-Za-z0-9]{36}\b`),
	},
	{
		name:     "GitHub Fine-Grained PAT",
		category: "secret",
		severity: "block",
		re:       regexp.MustCompile(`\bgithub_pat_[A-Za-z0-9]{22}_[A-Za-z0-9]{59}\b`),
	},
	{
		name:     "Private Key PEM Block",
		category: "secret",
		severity: "block",
		re:       regexp.MustCompile(`-----BEGIN (?:RSA |EC |DSA |OPENSSH |PGP )?PRIVATE KEY-----`),
	},
	{
		name:     "Stripe Live Secret Key",
		category: "secret",
		severity: "block",
		re:       regexp.MustCompile(`\bsk_live_[0-9a-zA-Z]{24,}\b`),
	},
	{
		name:     "Slack Token",
		category: "secret",
		severity: "block",
		re:       regexp.MustCompile(`\bxox[baprs]-[0-9A-Za-z-]{10,}\b`),
	},
	{
		name:     "Google API Key",
		category: "secret",
		severity: "block",
		re:       regexp.MustCompile(`\bAIza[0-9A-Za-z\-_]{35}\b`),
	},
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

// redactMatch returns a redacted representation of a matched credential without exposing secret characters.
func redactMatch(match string) string {
	if strings.HasPrefix(match, "-----BEGIN") {
		return "-----BEGIN [REDACTED PRIVATE KEY]-----"
	}
	if len(match) <= 8 {
		return "****"
	}
	return match[:4] + strings.Repeat("*", len(match)-8) + match[len(match)-4:]
}

// ScanContentFindings performs bounded, provider-specific pattern validation on content
// and returns structured, redacted findings (never exposing raw secret values).
// Note: scans up to 256 KiB per text file; this is a safety net, not a complete secret scanner.
func ScanContentFindings(relPath string, content []byte, scope string) []SnapshotWarning {
	if len(content) == 0 || isBinaryBytes(content) {
		return nil
	}
	sample := content
	if len(sample) > 256*1024 {
		sample = sample[:256*1024]
	}
	var findings []SnapshotWarning
	seenRules := make(map[string]struct{})
	lines := bytes.Split(sample, []byte("\n"))
	for idx, rawLine := range lines {
		lineStr := string(rawLine)
		for _, rule := range secretPatternRules {
			if _, ok := seenRules[rule.name]; ok {
				continue
			}
			if loc := rule.re.FindStringIndex(lineStr); loc != nil {
				seenRules[rule.name] = struct{}{}
				findings = append(findings, SnapshotWarning{
					Path:            relPath,
					Reason:          "detected high-confidence " + rule.name,
					Category:        rule.category,
					Severity:        rule.severity,
					Line:            idx + 1,
					RedactedSnippet: redactMatch(lineStr[loc[0]:loc[1]]),
					Scope:           scope,
				})
			}
		}
	}
	if strings.HasSuffix(strings.ToLower(path.Base(relPath)), ".secret") {
		findings = append(findings, SnapshotWarning{
			Path:     relPath,
			Reason:   "filename ends with .secret",
			Category: "portability",
			Severity: "warn",
			Scope:    scope,
		})
	}
	return findings
}

// ScanContentWarnings returns the primary warning summary for backward compatibility.
func ScanContentWarnings(relPath string, content []byte) string {
	findings := ScanContentFindings(relPath, content, "outgoing")
	if len(findings) == 0 {
		return ""
	}
	return findings[0].Reason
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
