package execbroker

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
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

// MakefileEntry describes one discovered Makefile and its parsed targets.
type MakefileEntry struct {
	Component string           `json:"component,omitempty"`
	File      string           `json:"file"`
	Dir       string           `json:"dir,omitempty"`
	Targets   []MakefileTarget `json:"targets"`
}

// ProjectMakefileTargets is the revision- and component-aware Makefile discovery result.
type ProjectMakefileTargets struct {
	ProjectID         string           `json:"projectId"`
	Revision          int64            `json:"revision"`
	TreeDigest        string           `json:"treeDigest"`
	Component         string           `json:"component,omitempty"`
	File              string           `json:"file,omitempty"`
	Dir               string           `json:"dir,omitempty"`
	Targets           []MakefileTarget `json:"targets"`
	Available         []MakefileEntry  `json:"available,omitempty"`
	SelectionRequired bool             `json:"selectionRequired,omitempty"`
	Reason            string           `json:"reason,omitempty"`
}

// DiscoverProjectMakefileForComponent resolves root orchestration or a selected component Makefile
// against an immutable revision. Multiple nested-only Makefiles require explicit component selection.
func DiscoverProjectMakefileForComponent(ctx context.Context, src *sourcefiles.Service, projectID, component string, revision int64) (ProjectMakefileTargets, error) {
	if src == nil {
		return ProjectMakefileTargets{ProjectID: projectID, Targets: []MakefileTarget{}}, nil
	}
	snap, err := src.DiscoverWorkspace(ctx, projectID, sourcefiles.WorkspaceDiscoverRequest{Revision: revision})
	if err != nil {
		return ProjectMakefileTargets{}, err
	}
	tree, err := src.TreeAtRevision(ctx, projectID, snap.Revision)
	if err != nil {
		return ProjectMakefileTargets{}, err
	}
	out := ProjectMakefileTargets{
		ProjectID:  projectID,
		Revision:   snap.Revision,
		TreeDigest: snap.TreeDigest,
		Targets:    []MakefileTarget{},
	}
	fileSet := map[string]bool{}
	for _, f := range tree.Files {
		fileSet[f.Path] = true
	}
	var entries []MakefileEntry
	seenFiles := map[string]bool{}
	// Root Makefile first.
	for _, name := range makefileNames {
		if fileSet[name] && !seenFiles[name] {
			seenFiles[name] = true
			fc, rErr := src.ReadFile(ctx, projectID, name, snap.Revision)
			if rErr == nil {
				entries = append(entries, MakefileEntry{File: name, Targets: ParseMakefileTargets(fc.Content)})
			}
			break
		}
	}
	// Component-directory Makefiles.
	for _, comp := range snap.Project.Components {
		if comp.TaskWorkDir == "" {
			continue
		}
		for _, name := range makefileNames {
			rel := comp.TaskWorkDir + "/" + name
			if !fileSet[rel] || seenFiles[rel] {
				continue
			}
			seenFiles[rel] = true
			fc, rErr := src.ReadFile(ctx, projectID, rel, snap.Revision)
			if rErr == nil {
				entries = append(entries, MakefileEntry{Component: comp.ID, File: rel, Dir: comp.TaskWorkDir, Targets: ParseMakefileTargets(fc.Content)})
			}
			break
		}
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].File < entries[j].File })
	out.Available = entries
	findEntry := func(componentID, dir string) *MakefileEntry {
		for i := range entries {
			e := &entries[i]
			if componentID != "" {
				if e.Component != componentID {
					continue
				}
			}
			if dir != "" && e.Dir != dir {
				continue
			}
			if componentID == "" && e.Dir != "" {
				continue
			}
			return e
		}
		return nil
	}
	selected := func(e *MakefileEntry) ProjectMakefileTargets {
		if e == nil {
			return out
		}
		out.Component = e.Component
		out.File = e.File
		out.Dir = e.Dir
		out.Targets = e.Targets
		return out
	}
	if strings.TrimSpace(component) != "" {
		comp, rErr := snap.Project.ResolveComponent(component)
		if rErr != nil {
			return ProjectMakefileTargets{}, rErr
		}
		out.Component = comp.ID
		if e := findEntry(comp.ID, comp.TaskWorkDir); e != nil {
			return selected(e), nil
		}
		out.Reason = fmt.Sprintf("No Makefile found for component %s (%s).", comp.ID, comp.TaskWorkDir)
		return out, nil
	}
	// Root Makefile is root orchestration first.
	for i := range entries {
		if entries[i].Dir == "" {
			// For a single root-language component, bind the root Makefile to that component ID.
			rootID := ""
			count := 0
			for _, comp := range snap.Project.Components {
				if comp.TaskWorkDir == "" {
					rootID = comp.ID
					count++
				}
			}
			if count == 1 {
				entries[i].Component = rootID
				out.Component = rootID
			}
			e := &entries[i]
			out.Available = entries
			out.File = e.File
			out.Dir = ""
			out.Targets = e.Targets
			return out, nil
		}
	}
	var componentEntries []*MakefileEntry
	for i := range entries {
		if entries[i].Component != "" {
			componentEntries = append(componentEntries, &entries[i])
		}
	}
	switch len(componentEntries) {
	case 0:
		out.Reason = "No Makefile found in project root or project components."
		return out, nil
	case 1:
		return selected(componentEntries[0]), nil
	default:
		out.SelectionRequired = true
		out.Reason = "Multiple component Makefiles found; select a component to list its targets."
		return out, nil
	}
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

func isSharedNodeModulesExposure(p string) bool {
	slash := filepath.ToSlash(filepath.Clean(p))
	if strings.HasSuffix(slash, "/node_modules") || strings.Contains(slash, "/node_modules/") {
		return true
	}
	// Reject parent directories of toolchains/nodejs/node_modules (e.g. .../toolchains/nodejs or .../toolchains),
	// while allowing .../toolchains/nodejs/runtime(/bin).
	if strings.HasSuffix(slash, "/toolchains") || strings.HasSuffix(slash, "/toolchains/nodejs") || strings.Contains(slash, "/nodejs-revisions") {
		return true
	}
	return false
}

func verifyManagedNodeCompatibility(workDir, _ string) error {
	pkgRaw, err := os.ReadFile(filepath.Join(workDir, "package.json"))
	if err != nil {
		return fmt.Errorf("missing package.json: %w", err)
	}
	var pkg struct {
		Dependencies         map[string]string `json:"dependencies"`
		DevDependencies      map[string]string `json:"devDependencies"`
		OptionalDependencies map[string]string `json:"optionalDependencies"`
	}
	if err := json.Unmarshal(pkgRaw, &pkg); err != nil {
		return fmt.Errorf("invalid package.json: %w", err)
	}
	declared := make(map[string]string)
	for k, v := range pkg.Dependencies {
		declared[k] = v
	}
	for k, v := range pkg.DevDependencies {
		declared[k] = v
	}
	for k, v := range pkg.OptionalDependencies {
		declared[k] = v
	}
	if len(declared) == 0 {
		return nil
	}
	return fmt.Errorf("shared managed node_modules execution blocked for external dependencies (%d declared): complete transitive lock-graph and installed file integrity proof is not provisioned", len(declared))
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
		if dir == "" || isSharedNodeModulesExposure(dir) {
			return
		}
		if valid, vErr := validateApprovedRoot(dir); vErr == nil && !isSharedNodeModulesExposure(valid) {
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
		if valid, vErr := validateApprovedRoot(r); vErr == nil && !isSharedNodeModulesExposure(valid) {
			roSet[valid] = true
		}
	}
	addDir(filepath.Dir(makeProbe.BinaryPath))

	for _, tool := range []string{"go", "node", "npm", "rustc", "cargo", "ffmpeg", "ffprobe", "python3"} {
		probe, pErr := VerifyTrustedAdmission(caps, tool, false)
		if pErr != nil {
			continue
		}
		addDir(filepath.Dir(probe.BinaryPath))
		for _, r := range probe.ReadOnlyPaths {
			if valid, vErr := validateApprovedRoot(r); vErr == nil && !isSharedNodeModulesExposure(valid) {
				roSet[valid] = true
			}
		}
	}
	// Convenience PATH lookup roots inside the OS sandbox (not an executable allowlist;
	// Makefile recipes are explicitly authorized sandbox workloads bounded by OS isolation and writable tmpfs quota).
	sysDirs := []string{"/usr/bin", "/bin"}
	if runtime.GOOS == "windows" {
		sysRoot := strings.TrimSpace(os.Getenv("SystemRoot"))
		if sysRoot == "" {
			sysRoot = `C:\Windows`
		}
		sysDirs = []string{filepath.Join(sysRoot, "System32"), sysRoot}
	}
	for _, sysDir := range sysDirs {
		addDir(sysDir)
	}

	roPaths := make([]string, 0, len(roSet))
	for p := range roSet {
		roPaths = append(roPaths, p)
	}
	sort.Strings(roPaths)
	return makeProbe.BinaryPath, roPaths, strings.Join(pathDirs, string(os.PathListSeparator)), nil
}
