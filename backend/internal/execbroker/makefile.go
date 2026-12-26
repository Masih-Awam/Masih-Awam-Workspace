package execbroker

import (
	"context"
	"fmt"
	"os"
	"os/exec"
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

func linkManagedNodeModules(workDir string) string {
	nm := managedNodeModulesDir()
	if nm == "" {
		return ""
	}
	target := filepath.Join(workDir, "node_modules")
	if _, err := os.Lstat(target); err == nil {
		return nm
	}
	_ = os.Symlink(nm, target)
	return nm
}

func resolveMakeEnvironment() (makeBin string, readOnlyPaths []string, pathEnv string, err error) {
	makeBin, err = exec.LookPath("make")
	if err != nil {
		return "", nil, "", fmt.Errorf("%w: make binary not found on host", ErrToolchainUnavailable)
	}
	if _, vErr := validateApprovedRoot(makeBin); vErr != nil {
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

	tools := []string{"make", "sh", "go", "node", "npm", "rustc", "cargo"}
	for _, tool := range tools {
		if p, lErr := exec.LookPath(tool); lErr == nil {
			if _, vErr := validateApprovedRoot(p); vErr != nil {
				continue
			}
			addDir(filepath.Dir(p))
			if resolved, rErr := filepath.EvalSymlinks(p); rErr == nil {
				if _, vErr := validateApprovedRoot(resolved); vErr == nil {
					dir := filepath.Dir(resolved)
					addDir(dir)
					if filepath.Base(dir) == "bin" {
						if parentValid, pErr := validateApprovedRoot(filepath.Dir(dir)); pErr == nil {
							roSet[parentValid] = true
						}
					}
				}
			}
		}
	}
	for _, name := range []string{"tsc", "gopls", "rust-analyzer"} {
		for _, cand := range managedToolchainCandidates(name) {
			if info, sErr := os.Stat(cand); sErr == nil && !info.IsDir() {
				addDir(filepath.Dir(cand))
			}
		}
	}
	if nm := managedNodeModulesDir(); nm != "" {
		if valid, vErr := validateApprovedRoot(nm); vErr == nil {
			roSet[valid] = true
		}
		addDir(filepath.Join(nm, ".bin"))
	}
	for _, sysDir := range []string{"/usr/local/bin", "/usr/bin", "/bin"} {
		addDir(sysDir)
	}

	roPaths := make([]string, 0, len(roSet))
	for p := range roSet {
		roPaths = append(roPaths, p)
	}
	sort.Strings(roPaths)
	return makeBin, roPaths, strings.Join(pathDirs, ":"), nil
}
