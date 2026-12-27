package sourcefiles

import (
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

var fullGitSHARe = regexp.MustCompile(`^[0-9a-f]{40}$`)

// IsValidFullGitSHA returns true only for a 40-character lowercase hexadecimal Git SHA.
func IsValidFullGitSHA(sha string) bool {
	return fullGitSHARe.MatchString(strings.TrimSpace(sha))
}

var allowedCheckKinds = map[string]bool{
	"format":         true,
	"vet":            true,
	"lint":           true,
	"typecheck":      true,
	"unit_tests":     true,
	"integration":    true,
	"build":          true,
	"security_audit": true,
}

// IsValidCheckKind returns true if kind is a recognized verification check category.
func IsValidCheckKind(kind string) bool {
	return allowedCheckKinds[strings.TrimSpace(kind)]
}

var allowedCoverageMetrics = map[string]bool{
	"statement":       true,
	"line":            true,
	"branch":          true,
	"function":        true,
	"semantic_target": true,
	"semantic_node":   true,
	"semantic_branch": true,
}

// IsValidCoverageMetric returns true if metric is a recognized coverage metric.
func IsValidCoverageMetric(metric string) bool {
	return allowedCoverageMetrics[strings.TrimSpace(metric)]
}

// RequiredCoverageScope specifies the required coverage metrics for a single package, file, or model scope.
type RequiredCoverageScope struct {
	Scope   string   `json:"scope"`
	Metrics []string `json:"metrics"`
}

// NotApplicableCheck documents why a standard check kind is not applicable for this stack.
type NotApplicableCheck struct {
	CheckKind string `json:"checkKind"`
	Reason    string `json:"reason"`
}

// AcceptanceManifest defines the deterministic required checks and coverage scopes for a project revision.
type AcceptanceManifest struct {
	AuthoringMode          string                  `json:"authoringMode"`
	Languages              []string                `json:"languages"`
	RequiredCheckKinds     []string                `json:"requiredCheckKinds"`
	NotApplicableChecks    []NotApplicableCheck    `json:"notApplicableChecks,omitempty"`
	RequiredCoverageScopes []RequiredCoverageScope `json:"requiredCoverageScopes"`
	BlockedReason          string                  `json:"blockedReason,omitempty"`
}

// TrustedGitLinkage represents server-verified GitHub repository linkage and sync state.
type TrustedGitLinkage struct {
	Linked        bool   `json:"linked"`
	Branch        string `json:"branch,omitempty"`
	RemoteHeadSHA string `json:"remoteHeadSha,omitempty"`
	InSync        bool   `json:"inSync"`
	BlockReason   string `json:"blockReason,omitempty"`
}

// BuildAcceptanceManifest derives stack-aware required checks and coverage scopes from canonical files.
func BuildAcceptanceManifest(authoringMode string, files map[string][]byte, semanticTargets int) AcceptanceManifest {
	m := AcceptanceManifest{AuthoringMode: authoringMode}

	goPkgs := map[string]bool{}
	var tsFiles []string
	var jsFiles []string
	hasRust := false
	hasTS := false
	hasJS := false
	hasGo := false

	for rawPath := range files {
		slash := filepath.ToSlash(strings.TrimSpace(rawPath))
		if slash == "" {
			continue
		}
		low := strings.ToLower(slash)
		ext := path.Ext(low)
		switch ext {
		case ".go":
			hasGo = true
			if !strings.HasSuffix(low, "_test.go") {
				pkg := path.Dir(slash)
				if pkg == "" {
					pkg = "."
				}
				goPkgs[pkg] = true
			}
		case ".ts", ".tsx":
			hasTS = true
			if !isJSTestPath(low) {
				tsFiles = append(tsFiles, slash)
			}
		case ".js", ".mjs", ".cjs":
			hasJS = true
			if !isJSTestPath(low) {
				jsFiles = append(jsFiles, slash)
			}
		case ".rs":
			hasRust = true
		}
	}

	reqChecks := map[string]bool{}
	var langs []string

	if hasGo {
		langs = append(langs, "go")
		for _, k := range []string{"format", "vet", "lint", "unit_tests", "build"} {
			reqChecks[k] = true
		}
		pkgs := make([]string, 0, len(goPkgs))
		for p := range goPkgs {
			pkgs = append(pkgs, p)
		}
		sort.Strings(pkgs)
		for _, p := range pkgs {
			m.RequiredCoverageScopes = append(m.RequiredCoverageScopes, RequiredCoverageScope{
				Scope:   p,
				Metrics: []string{"statement"},
			})
		}
	}

	if hasTS || hasJS {
		if hasTS {
			langs = append(langs, "typescript")
			for _, k := range []string{"lint", "typecheck", "unit_tests", "build", "security_audit"} {
				reqChecks[k] = true
			}
		} else {
			langs = append(langs, "javascript")
			for _, k := range []string{"lint", "unit_tests", "build"} {
				reqChecks[k] = true
			}
			m.NotApplicableChecks = append(m.NotApplicableChecks, NotApplicableCheck{
				CheckKind: "typecheck",
				Reason:    "no TypeScript source files",
			})
		}
		allJS := append(tsFiles, jsFiles...)
		sort.Strings(allJS)
		for _, f := range allJS {
			m.RequiredCoverageScopes = append(m.RequiredCoverageScopes, RequiredCoverageScope{
				Scope:   f,
				Metrics: []string{"line", "branch", "function"},
			})
		}
	}

	if hasRust {
		langs = append(langs, "rust")
		for _, k := range []string{"format", "lint", "unit_tests", "build"} {
			reqChecks[k] = true
		}
	}

	if semanticTargets > 0 {
		m.RequiredCoverageScopes = append(m.RequiredCoverageScopes, RequiredCoverageScope{
			Scope:   "model",
			Metrics: []string{"semantic_target"},
		})
	}

	if len(langs) == 0 && semanticTargets == 0 {
		m.BlockedReason = "no verifiable source files or semantic targets discovered in canonical snapshot"
		return m
	}

	m.Languages = langs
	for k := range reqChecks {
		m.RequiredCheckKinds = append(m.RequiredCheckKinds, k)
	}
	sort.Strings(m.RequiredCheckKinds)
	return m
}

func isJSTestPath(low string) bool {
	return strings.HasSuffix(low, ".test.ts") ||
		strings.HasSuffix(low, ".test.tsx") ||
		strings.HasSuffix(low, ".spec.ts") ||
		strings.HasSuffix(low, ".spec.tsx") ||
		strings.HasSuffix(low, ".test.js") ||
		strings.HasSuffix(low, ".test.mjs") ||
		strings.HasSuffix(low, ".test.cjs") ||
		strings.Contains(low, "/test/") ||
		strings.HasPrefix(low, "test/")
}
