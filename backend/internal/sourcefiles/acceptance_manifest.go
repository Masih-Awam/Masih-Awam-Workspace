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

// StackCheckRequirement records the required checkKinds for a specific discovered language stack.
type StackCheckRequirement struct {
	Stack      string   `json:"stack"`
	CheckKinds []string `json:"checkKinds"`
}

// AcceptanceManifest defines the deterministic required checks and coverage scopes for a project revision.
type AcceptanceManifest struct {
	AuthoringMode          string                  `json:"authoringMode"`
	Languages              []string                `json:"languages"`
	RequiredCheckKinds     []string                `json:"requiredCheckKinds"`
	RequiredStackChecks    []StackCheckRequirement `json:"requiredStackChecks,omitempty"`
	NotApplicableChecks    []NotApplicableCheck    `json:"notApplicableChecks,omitempty"`
	RequiredCoverageScopes []RequiredCoverageScope `json:"requiredCoverageScopes"`
	ExclusionPolicy        string                  `json:"exclusionPolicy"`
	BlockedReason          string                  `json:"blockedReason,omitempty"`
}

// TrustedGitLinkage represents server-verified GitHub repository linkage and sync state.
type TrustedGitLinkage struct {
	Linked        bool   `json:"linked"`
	Branch        string `json:"branch,omitempty"`
	RemoteHeadSHA string `json:"remoteHeadSha,omitempty"`
	LocalRevision int64  `json:"localRevision,omitempty"`
	InSync        bool   `json:"inSync"`
	BlockReason   string `json:"blockReason,omitempty"`
}

const defaultExclusionPolicy = "excludes tests (*_test.go, *.test.*, *.spec.*, test_*.py, *_test.py, tests/**, test/**, __tests__/**), declarations (*.d.ts), and build/lint configs (vite/vitest/eslint/postcss/tailwind/next.config.*)"

// BuildAcceptanceManifest derives stack-aware required checks and coverage scopes from canonical files.
func BuildAcceptanceManifest(authoringMode string, files map[string][]byte, semanticTargets int) AcceptanceManifest {
	m := AcceptanceManifest{
		AuthoringMode:   authoringMode,
		ExclusionPolicy: defaultExclusionPolicy,
	}

	goPkgs := map[string]bool{}
	var tsFiles []string
	var jsFiles []string
	var rsFiles []string
	var pyFiles []string
	hasRust := false
	hasPython := false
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
			if !isExcludedJSOrTSPath(low) {
				tsFiles = append(tsFiles, slash)
			}
		case ".js", ".mjs", ".cjs":
			hasJS = true
			if !isExcludedJSOrTSPath(low) {
				jsFiles = append(jsFiles, slash)
			}
		case ".rs":
			hasRust = true
			if !isExcludedTestDir(low) && !strings.HasSuffix(low, "_test.rs") {
				rsFiles = append(rsFiles, slash)
			}
		case ".py":
			hasPython = true
			base := path.Base(low)
			if !isExcludedTestDir(low) && !strings.HasPrefix(base, "test_") && !strings.HasSuffix(base, "_test.py") {
				pyFiles = append(pyFiles, slash)
			}
		}
	}

	reqChecks := map[string]bool{}
	var langs []string
	addStackChecks := func(stack string, kinds []string) {
		langs = append(langs, stack)
		sorted := append([]string(nil), kinds...)
		sort.Strings(sorted)
		m.RequiredStackChecks = append(m.RequiredStackChecks, StackCheckRequirement{Stack: stack, CheckKinds: sorted})
		for _, k := range kinds {
			reqChecks[k] = true
		}
	}

	if hasGo {
		addStackChecks("go", []string{"format", "vet", "lint", "unit_tests", "build", "security_audit"})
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

	if hasTS {
		addStackChecks("typescript", []string{"format", "lint", "typecheck", "unit_tests", "build", "security_audit"})
		sort.Strings(tsFiles)
		for _, f := range tsFiles {
			m.RequiredCoverageScopes = append(m.RequiredCoverageScopes, RequiredCoverageScope{
				Scope:   f,
				Metrics: []string{"line", "branch", "function"},
			})
		}
	}
	if hasJS {
		addStackChecks("javascript", []string{"format", "lint", "unit_tests", "build", "security_audit"})
		if !hasTS {
			m.NotApplicableChecks = append(m.NotApplicableChecks, NotApplicableCheck{
				CheckKind: "typecheck",
				Reason:    "no TypeScript source files",
			})
		}
		sort.Strings(jsFiles)
		for _, f := range jsFiles {
			m.RequiredCoverageScopes = append(m.RequiredCoverageScopes, RequiredCoverageScope{
				Scope:   f,
				Metrics: []string{"line", "branch", "function"},
			})
		}
	}

	if hasRust {
		addStackChecks("rust", []string{"format", "lint", "unit_tests", "build", "security_audit"})
		sort.Strings(rsFiles)
		for _, f := range rsFiles {
			m.RequiredCoverageScopes = append(m.RequiredCoverageScopes, RequiredCoverageScope{
				Scope:   f,
				Metrics: []string{"line", "function"},
			})
		}
	}

	if hasPython {
		addStackChecks("python", []string{"format", "lint", "unit_tests", "security_audit"})
		if !hasGo && !hasTS && !hasJS && !hasRust {
			m.NotApplicableChecks = append(m.NotApplicableChecks, NotApplicableCheck{
				CheckKind: "build",
				Reason:    "interpreted Python project without compiled build artifact",
			})
		}
		sort.Strings(pyFiles)
		for _, f := range pyFiles {
			m.RequiredCoverageScopes = append(m.RequiredCoverageScopes, RequiredCoverageScope{
				Scope:   f,
				Metrics: []string{"line", "branch"},
			})
		}
	}

	if semanticTargets > 0 {
		m.RequiredCoverageScopes = append(m.RequiredCoverageScopes, RequiredCoverageScope{
			Scope:   "model",
			Metrics: []string{"semantic_target", "semantic_node", "semantic_branch"},
		})
	}

	if len(langs) == 0 && semanticTargets == 0 {
		m.BlockedReason = "no verifiable source files or semantic targets discovered in canonical snapshot"
		return m
	}
	if len(m.RequiredCoverageScopes) == 0 {
		m.BlockedReason = "no non-test source or model coverage scopes discovered in canonical snapshot"
		return m
	}

	m.Languages = langs
	for k := range reqChecks {
		m.RequiredCheckKinds = append(m.RequiredCheckKinds, k)
	}
	sort.Strings(m.RequiredCheckKinds)
	return m
}

func isExcludedTestDir(low string) bool {
	return strings.Contains(low, "/test/") ||
		strings.HasPrefix(low, "test/") ||
		strings.Contains(low, "/tests/") ||
		strings.HasPrefix(low, "tests/") ||
		strings.Contains(low, "/__tests__/") ||
		strings.HasPrefix(low, "__tests__/")
}

func isExcludedJSOrTSPath(low string) bool {
	if isExcludedTestDir(low) || strings.HasSuffix(low, ".d.ts") {
		return true
	}
	if strings.HasSuffix(low, ".test.ts") ||
		strings.HasSuffix(low, ".test.tsx") ||
		strings.HasSuffix(low, ".spec.ts") ||
		strings.HasSuffix(low, ".spec.tsx") ||
		strings.HasSuffix(low, ".test.js") ||
		strings.HasSuffix(low, ".test.mjs") ||
		strings.HasSuffix(low, ".test.cjs") ||
		strings.HasSuffix(low, ".spec.js") ||
		strings.HasSuffix(low, ".spec.mjs") ||
		strings.HasSuffix(low, ".spec.cjs") {
		return true
	}
	base := path.Base(low)
	for _, prefix := range []string{"vite.config.", "vitest.config.", "eslint.config.", "postcss.config.", "tailwind.config.", "next.config."} {
		if strings.HasPrefix(base, prefix) {
			return true
		}
	}
	return false
}
