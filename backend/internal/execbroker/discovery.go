package execbroker

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/workspace"
)

var discoveryCache sync.Map // "revision|treeDigest" -> workspace.Project (bounded)

// DiscoverWorkspaceAtRevision returns a cached, static, revision-bound discovery contract
// for a checked-out worktree. Cache keys include the immutable tree digest, so any
// committed source change naturally misses and is re-discovered.
func DiscoverWorkspaceAtRevision(workDir string, revision int64, digest string) (workspace.Project, error) {
	key := fmt.Sprintf("%d|%s", revision, strings.TrimSpace(digest))
	if v, ok := discoveryCache.Load(key); ok {
		return v.(workspace.Project), nil
	}
	proj, err := workspace.DiscoverFromDir(workDir, revision, digest)
	if err != nil {
		return workspace.Project{}, err
	}
	count := 0
	discoveryCache.Range(func(k, _ any) bool {
		count++
		if count > 64 {
			discoveryCache.Delete(k)
		}
		return true
	})
	discoveryCache.Store(key, proj)
	return proj, nil
}

// ClearWorkspaceDiscoveryCacheForTest drops cached discovery entries.
func ClearWorkspaceDiscoveryCacheForTest() {
	discoveryCache.Range(func(k, _ any) bool {
		discoveryCache.Delete(k)
		return true
	})
}

// validateGoWorkspacePolicy fails closed for invalid or unsupported go.work files
// across jobs, LSP sessions, and other sandbox entry points.
func validateGoWorkspacePolicy(proj workspace.Project) error {
	if proj.GoWorkspace != nil && !proj.GoWorkspace.Valid {
		return fmt.Errorf("%w: go.work is not permitted: %s", ErrPolicyDenied, proj.GoWorkspace.Reason)
	}
	return nil
}

// componentWorkDir returns the filesystem directory for a discovered component inside workDir.
func componentWorkDir(workDir string, c workspace.Component) (string, error) {
	if workDir == "" {
		return "", fmt.Errorf("empty work directory")
	}
	base, err := filepath.Abs(workDir)
	if err != nil {
		return "", err
	}
	realBase, err := filepath.EvalSymlinks(base)
	if err != nil {
		realBase = base
	}
	root := strings.TrimSpace(c.TaskWorkDir)
	if root == "" {
		return realBase, nil
	}
	clean, err := workspace.NormalizeRelPath(root)
	if err != nil || clean == "" {
		return "", fmt.Errorf("%w: unsafe component root %q", workspace.ErrInvalidTarget, root)
	}
	candidate := filepath.Join(realBase, filepath.FromSlash(clean))
	info, statErr := os.Lstat(candidate)
	if statErr != nil || !info.IsDir() {
		return "", fmt.Errorf("component directory %q is missing from checkout", clean)
	}
	real, err := filepath.EvalSymlinks(candidate)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(realBase, real)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("%w: component root escapes repository", workspace.ErrInvalidTarget)
	}
	return real, nil
}

func componentBelongsToCheckout(workDir string, repoRel string) bool {
	base, err := filepath.Abs(workDir)
	if err != nil {
		return false
	}
	candidate := filepath.Join(base, filepath.FromSlash(repoRel))
	info, err := os.Lstat(candidate)
	if err != nil {
		return false
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return false
	}
	real, err := filepath.EvalSymlinks(candidate)
	if err != nil {
		return false
	}
	realBase, err := filepath.EvalSymlinks(base)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(realBase, real)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator))
}

// resolveTaskComponent resolves the component for a task profile deterministically.
func resolveTaskComponent(proj workspace.Project, profile TaskProfile, requested string) (workspace.Component, error) {
	return proj.ResolveForLanguage(profile.Language, requested)
}

// resolveMakefileTarget resolves the Makefile location for a make task:
// root Makefile by default; if the root has none, a single component Makefile is
// auto-selected, otherwise an explicit component is required.
func resolveMakefileTarget(workDir string, proj workspace.Project, requested string) (string, []MakefileTarget, string, error) {
	tryDir := func(comp *workspace.Component) (string, []MakefileTarget, string, error) {
		dir, err := componentWorkDir(workDir, workspace.Component{TaskWorkDir: compTaskWorkDir(comp)})
		if err != nil {
			return "", nil, "", err
		}
		_, targets, err := readMakefileTargetsFromDir(dir)
		if err != nil {
			return "", nil, "", err
		}
		id := ""
		if comp != nil {
			id = comp.ID
		}
		return dir, targets, id, nil
	}
	if requested != "" {
		comp, err := proj.ResolveComponent(requested)
		if err != nil {
			return "", nil, "", err
		}
		return tryDir(&comp)
	}
	if strings.TrimSpace(requested) == "" {
		if _, targets, err := readMakefileTargetsFromDir(workDir); err == nil {
			rootID := ""
			count := 0
			for _, c := range proj.Components {
				if c.TaskWorkDir == "" {
					rootID = c.ID
					count++
				}
			}
			if count == 1 {
				return workDir, targets, rootID, nil
			}
			return workDir, targets, "", nil
		}
	}
	var withMake []workspace.Component
	for _, c := range proj.Components {
		dir := filepath.Join(workDir, filepath.FromSlash(c.TaskWorkDir))
		if _, _, err := readMakefileTargetsFromDir(dir); err == nil {
			withMake = append(withMake, c)
		}
	}
	switch len(withMake) {
	case 0:
		return "", nil, "", ErrMissingLockfile
	case 1:
		c := withMake[0]
		return tryDir(&c)
	default:
		return "", nil, "", fmt.Errorf("%w: multiple component Makefiles; select one of %s", workspace.ErrAmbiguousComponent, strings.Join(proj.ComponentIDs(), ", "))
	}
}

func compTaskWorkDir(comp *workspace.Component) string {
	if comp == nil {
		return ""
	}
	return comp.TaskWorkDir
}

func requiredFileExists(workDir string, proj workspace.Project, comp workspace.Component, req string) bool {
	clean, err := workspace.NormalizeRelPath(req)
	if err != nil || clean == "" {
		return false
	}
	projRel, ok := proj.RequiredFile(comp, clean)
	if !ok {
		return false
	}
	if !componentBelongsToCheckout(workDir, projRel) {
		return false
	}
	info, err := os.Lstat(filepath.Join(workDir, filepath.FromSlash(projRel)))
	return err == nil && info.Mode().IsRegular()
}

func relativeTaskWorkDir(workDir, taskDir string) string {
	if workDir == "" || taskDir == "" {
		return ""
	}
	rel, err := filepath.Rel(workDir, taskDir)
	if err != nil || rel == "." {
		return ""
	}
	return filepath.ToSlash(rel)
}

// workspaceEnv builds repository-aware environment overrides for a component task.
func workspaceEnv(proj workspace.Project, comp workspace.Component, workDir, taskDir string) []string {
	_ = taskDir
	gov := []string{"GOTOOLCHAIN=local"}
	useWork := false
	if proj.GoWorkspace != nil && proj.GoWorkspace.Valid && proj.GoWorkspace.Path != "" {
		if comp.ID == "" || comp.WorkspaceKind == "go.work" {
			useWork = true
		}
	}
	if useWork {
		gov = append(gov, "GOWORK="+filepath.Join(workDir, "go.work"))
	} else {
		gov = append(gov, "GOWORK=off")
	}
	return gov
}

// appendToolEnv returns base with overrides merged by environment key (later wins).
func appendToolEnv(base []string, overrides []string) []string {
	out := append([]string(nil), base...)
	for _, entry := range overrides {
		key := entry
		if idx := strings.IndexByte(entry, '='); idx > 0 {
			key = entry[:idx]
		}
		replaced := false
		for i := range out {
			if strings.HasPrefix(out[i], key+"=") {
				out[i] = entry
				replaced = true
				break
			}
		}
		if !replaced {
			out = append(out, entry)
		}
	}
	return out
}

// resolveLSPComponent selects the nested workspace component for an LSP request.
func resolveLSPComponent(proj workspace.Project, language, relPath, requested string) (workspace.Component, error) {
	lang := strings.ToLower(strings.TrimSpace(language))
	if lang == "golang" {
		lang = "go"
	}
	if requested != "" {
		comp, err := proj.ResolveForLanguage(language, requested)
		if err != nil {
			return workspace.Component{}, err
		}
		if strings.TrimSpace(relPath) != "" && !workspace.ContainsPath(comp, relPath) {
			return workspace.Component{}, fmt.Errorf("%w: file %q is outside selected component %q; clear component selection or select the component containing the file", workspace.ErrInvalidTarget, relPath, comp.ID)
		}
		return comp, nil
	}
	if len(proj.Components) == 0 {
		// Legacy flat/blank repositories without recognized manifests keep root behavior.
		return workspace.Component{ID: "root", TaskWorkDir: "", Language: lang}, nil
	}
	if strings.TrimSpace(relPath) != "" {
		return proj.ResolveForPath(relPath, language)
	}
	return proj.ResolveForLanguage(language, "")
}
