package execbroker

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
)

// MakefileTarget describes a discoverable target in a project's Makefile.
type MakefileTarget struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Category    string `json:"category,omitempty"`
	Phony       bool   `json:"phony"`
}

var (
	makeTargetNameRe = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_./-]{0,63}$`)
	makeTargetLineRe = regexp.MustCompile(`^([a-zA-Z0-9][a-zA-Z0-9_./-]{0,63})\s*:(.*)$`)
	makefileNames    = []string{"Makefile", "makefile", "GNUmakefile"}
)

// ValidMakeTarget validates that a Make target name cannot smuggle flags, pattern rules, or shell syntax.
func ValidMakeTarget(name string) bool {
	if !makeTargetNameRe.MatchString(name) {
		return false
	}
	if strings.HasPrefix(name, "_") || strings.HasPrefix(name, ".") || strings.Contains(name, "..") || strings.Contains(name, "%") {
		return false
	}
	return true
}

// ParseMakefileTargets statically extracts user-facing targets, .PHONY flags, ##@ categories,
// and ## descriptions without spawning any shell or evaluating recipes.
func ParseMakefileTargets(content string) []MakefileTarget {
	lines := strings.Split(content, "\n")
	phony := make(map[string]bool)
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if rest, ok := strings.CutPrefix(line, ".PHONY:"); ok {
			if idx := strings.Index(rest, "#"); idx >= 0 {
				rest = rest[:idx]
			}
			for _, tok := range strings.Fields(rest) {
				if ValidMakeTarget(tok) {
					phony[tok] = true
				}
			}
		}
	}

	var targets []MakefileTarget
	seen := make(map[string]bool)
	category := ""
	for _, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		if strings.HasPrefix(trimmed, "##@") {
			category = strings.TrimSpace(strings.TrimPrefix(trimmed, "##@"))
			continue
		}
		if raw == "" || strings.HasPrefix(raw, "\t") || strings.HasPrefix(trimmed, "#") {
			continue
		}
		m := makeTargetLineRe.FindStringSubmatch(raw)
		if len(m) != 3 {
			continue
		}
		name, rhs := m[1], m[2]
		// Skip variable assignments (:=, ::=, ?=, +=) and double-colon pattern rules.
		if strings.HasPrefix(rhs, "=") || strings.HasPrefix(rhs, ":=") {
			continue
		}
		if !ValidMakeTarget(name) || seen[name] {
			continue
		}
		seen[name] = true
		desc := ""
		if idx := strings.Index(rhs, "##"); idx >= 0 {
			desc = strings.TrimSpace(rhs[idx+2:])
		}
		targets = append(targets, MakefileTarget{
			Name:        name,
			Description: desc,
			Category:    category,
			Phony:       phony[name],
		})
	}
	return targets
}

// DiscoverProjectMakefile reads the project's canonical Makefile (if present) and returns its parsed targets.
func DiscoverProjectMakefile(ctx context.Context, src *sourcefiles.Service, projectID string) (string, []MakefileTarget, error) {
	if src == nil {
		return "", nil, nil
	}
	for _, name := range makefileNames {
		fc, err := src.ReadFile(ctx, projectID, name, 0)
		if err != nil {
			continue
		}
		return name, ParseMakefileTargets(fc.Content), nil
	}
	return "", nil, nil
}

func readMakefileTargetsFromDir(workDir string) (string, []MakefileTarget, error) {
	for _, name := range makefileNames {
		b, err := os.ReadFile(filepath.Join(workDir, name))
		if err == nil {
			return name, ParseMakefileTargets(string(b)), nil
		}
	}
	return "", nil, fmt.Errorf("%w: Makefile not found in project root", ErrMissingLockfile)
}

func hasMakefileTarget(targets []MakefileTarget, name string) bool {
	for _, t := range targets {
		if t.Name == name {
			return true
		}
	}
	return false
}

func managedNodeModulesDir() string {
	for _, cand := range managedToolchainCandidates("tsc") {
		if strings.Contains(cand, string(os.PathSeparator)+"nodejs"+string(os.PathSeparator)+"node_modules"+string(os.PathSeparator)) {
			nm := filepath.Dir(filepath.Dir(cand))
			if info, err := os.Stat(nm); err == nil && info.IsDir() {
				return nm
			}
		}
	}
	return ""
}

func managedNodeRevisionPresent(nm string) bool {
	if nm == "" {
		return false
	}
	revFile := filepath.Join(filepath.Dir(nm), ".revision.json")
	info, err := os.Stat(revFile)
	return err == nil && !info.IsDir()
}

func hasVerifiedNodeCompatibility(workDir string) bool {
	pkgRaw, err := os.ReadFile(filepath.Join(workDir, "package.json"))
	if err != nil {
		return false
	}
	var pkg struct {
		Dependencies         map[string]string `json:"dependencies"`
		DevDependencies      map[string]string `json:"devDependencies"`
		OptionalDependencies map[string]string `json:"optionalDependencies"`
	}
	if json.Unmarshal(pkgRaw, &pkg) != nil {
		return false
	}
	extDeps := len(pkg.Dependencies) + len(pkg.DevDependencies) + len(pkg.OptionalDependencies)
	if extDeps == 0 {
		return true
	}
	hasLock := false
	for _, lf := range []string{"package-lock.json", "pnpm-lock.yaml", "yarn.lock"} {
		if _, sErr := os.Stat(filepath.Join(workDir, lf)); sErr == nil {
			hasLock = true
			break
		}
	}
	if !hasLock {
		return false
	}
	nm := managedNodeModulesDir()
	return managedNodeRevisionPresent(nm)
}

func linkManagedNodeModules(workDir string) string {
	nm := managedNodeModulesDir()
	if nm == "" || !hasVerifiedNodeCompatibility(workDir) {
		return ""
	}
	target := filepath.Join(workDir, "node_modules")
	if _, err := os.Lstat(target); err == nil {
		return nm
	}
	_ = os.Symlink(nm, target)
	return nm
}

func enforceMakefileWorkdirPolicy(workDir string) error {
	if err := enforceRustPolicy(workDir); err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(workDir, "tsconfig.json")); err == nil {
		if err := enforceLSPWorkspacePolicy("typescript", workDir); err != nil {
			return err
		}
	}
	if _, err := os.Stat(filepath.Join(workDir, "package.json")); err == nil {
		if err := enforceNodePolicy(TaskProfile{ID: "npm_ci", Language: "node"}, workDir); err != nil {
			return err
		}
	}
	return nil
}

func resolveMakeEnvironment(caps CapabilityReport, makeProbe ToolProbe) (makeBin string, readOnlyPaths []string, pathEnv string, err error) {
	if makeProbe.BinaryPath == "" {
		return "", nil, "", fmt.Errorf("%w: make binary not admitted", ErrToolchainUntrusted)
	}
	if _, vErr := validateApprovedRoot(makeProbe.BinaryPath); vErr != nil {
		return "", nil, "", fmt.Errorf("%w: make binary outside approved root", ErrPolicyDenied)
	}
	pathDirs := []string{}
	seenDir := map[string]bool{}
	roSet := map[string]bool{}

	addDir := func(dir string) {
		if dir == "" {
			return
		}
		if valid, vErr := validateApprovedRoot(dir); vErr == nil {
			if _, sErr := os.Stat(valid); sErr == nil {
				roSet[valid] = true
			}
		}
		if !seenDir[dir] {
			seenDir[dir] = true
			pathDirs = append(pathDirs, dir)
		}
	}

	for _, r := range makeProbe.ReadOnlyPaths {
		if valid, vErr := validateApprovedRoot(r); vErr == nil {
			roSet[valid] = true
		}
	}
	addDir(filepath.Dir(makeProbe.BinaryPath))

	for _, tool := range []string{"go", "node", "npm", "rustc", "cargo", "tsc"} {
		probe, pErr := VerifyTrustedAdmission(caps, tool, false)
		if pErr != nil {
			continue
		}
		addDir(filepath.Dir(probe.BinaryPath))
		for _, r := range probe.ReadOnlyPaths {
			if valid, vErr := validateApprovedRoot(r); vErr == nil {
				roSet[valid] = true
			}
		}
	}
	if nm := managedNodeModulesDir(); nm != "" && managedNodeRevisionPresent(nm) {
		if valid, vErr := validateApprovedRoot(nm); vErr == nil {
			roSet[valid] = true
		}
		addDir(filepath.Join(nm, ".bin"))
	}
	// POSIX /bin/sh runtime paths for Make recipe execution (validated by validateApprovedRoot).
	for _, sysDir := range []string{"/usr/bin", "/bin"} {
		addDir(sysDir)
	}

	roPaths := make([]string, 0, len(roSet))
	for p := range roSet {
		roPaths = append(roPaths, p)
	}
	sort.Strings(roPaths)
	return makeProbe.BinaryPath, roPaths, strings.Join(pathDirs, ":"), nil
}
