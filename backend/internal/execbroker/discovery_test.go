package execbroker

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/workspace"
)

func TestComponentResolutionRequiredFilesAndMakefileWorkdir(t *testing.T) {
	workDir := t.TempDir()
	files := map[string]string{
		"package.json":          `{"name":"root","private":true,"workspaces":["apps/*"]}`,
		"package-lock.json":     `{"lockfileVersion":3}`,
		"apps/web/package.json": `{"name":"web","main":"src/main.tsx"}`,
		"apps/web/src/main.tsx": `x`,
		"apps/api/package.json": `{"name":"api"}`,
		"apps/api/server.mjs":   `x`,
		"Makefile":              "test:\n\t@true\n",
		"apps/api/Makefile":     "api-test:\n\t@true\n",
	}
	for rel, content := range files {
		p := filepath.Join(workDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	proj, err := workspace.DiscoverFromDir(workDir, 1, "d1")
	if err != nil {
		t.Fatal(err)
	}
	profile, _ := LookupTaskProfile("node_test")
	if _, err := resolveTaskComponent(proj, profile, ""); !errors.Is(err, workspace.ErrAmbiguousComponent) {
		t.Fatalf("expected ambiguity across two node components, got %v", err)
	}
	comp, err := resolveTaskComponent(proj, profile, "apps/api")
	if err != nil || comp.ID != "apps/api" {
		t.Fatalf("explicit component resolution failed: %+v %v", comp, err)
	}
	if !requiredFileExists(workDir, proj, comp, "package.json") || !requiredFileExists(workDir, proj, comp, "package-lock.json") {
		t.Fatalf("root workspace lockfile should satisfy member required files")
	}
	if requiredFileExists(workDir, proj, comp, "index.mjs") {
		t.Fatalf("missing required file reported present")
	}
	dir, err := componentWorkDir(workDir, comp)
	if err != nil || !strings.HasSuffix(filepath.ToSlash(dir), "apps/api") {
		t.Fatalf("unexpected component workdir: %s %v", dir, err)
	}
	// Root Makefile is selected by default; explicit component selects component Makefile.
	md, targets, compID, err := resolveMakefileTarget(workDir, proj, "")
	if err != nil || compID != "" || len(targets) == 0 || targets[0].Name != "test" {
		t.Fatalf("root Makefile resolution failed: dir=%s targets=%+v comp=%s err=%v", md, targets, compID, err)
	}
	md, targets, compID, err = resolveMakefileTarget(workDir, proj, "apps/api")
	if err != nil || compID != "apps/api" || targets[0].Name != "api-test" {
		t.Fatalf("component Makefile resolution failed: dir=%s targets=%+v comp=%s err=%v", md, targets, compID, err)
	}
	// Symlink component root is rejected.
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(workDir, "escape")); err == nil {
		if _, err := componentWorkDir(workDir, workspace.Component{TaskWorkDir: "escape"}); err == nil {
			t.Fatalf("symlink component root must be rejected")
		}
	}
}

func TestLSPComponentResolutionNestedAndAmbiguity(t *testing.T) {
	proj := workspace.Project{Components: []workspace.Component{
		{ID: "apps/api", Root: "apps/api", TaskWorkDir: "apps/api", Language: "go"},
		{ID: "apps/worker", Root: "apps/worker", TaskWorkDir: "apps/worker", Language: "go"},
	}}
	comp, err := resolveLSPComponent(proj, "go", "apps/api/internal/features/items/items.go", "")
	if err != nil || comp.ID != "apps/api" {
		t.Fatalf("nested LSP path should resolve component: %+v %v", comp, err)
	}
	if _, err := resolveLSPComponent(proj, "go", "apps/unknown/main.go", ""); !errors.Is(err, workspace.ErrNoComponent) {
		t.Fatalf("expected no-component error for path outside components, got %v", err)
	}
	if _, err := resolveLSPComponent(proj, "go", "", ""); !errors.Is(err, workspace.ErrAmbiguousComponent) {
		t.Fatalf("expected ambiguity without path/component, got %v", err)
	}
	// Empty/legacy project keeps root behavior.
	legacy, err := resolveLSPComponent(workspace.Project{}, "go", "main.go", "")
	if err != nil || legacy.ID != "root" || legacy.TaskWorkDir != "" {
		t.Fatalf("legacy fallback failed: %+v %v", legacy, err)
	}
}

func TestGoWorkspaceEnvironmentPolicy(t *testing.T) {
	validProj := workspace.Project{GoWorkspace: &workspace.GoWorkspaceInfo{Path: "go.work", Valid: true, Use: []string{"apps/api"}}}
	member := workspace.Component{ID: "apps/api", TaskWorkDir: "apps/api", Language: "go", WorkspaceKind: "go.work"}
	env := workspaceEnv(validProj, member, "/work", "/work/apps/api")
	joined := strings.Join(env, "\n")
	if !strings.Contains(joined, "GOWORK=/work/go.work") || !strings.Contains(joined, "GOTOOLCHAIN=local") {
		t.Fatalf("valid workspace member should enable validated go.work: %v", env)
	}
	standalone := workspace.Component{ID: "apps/other", TaskWorkDir: "apps/other", Language: "go"}
	env = workspaceEnv(validProj, standalone, "/work", "/work/apps/other")
	if !strings.Contains(strings.Join(env, "\n"), "GOWORK=off") {
		t.Fatalf("non-member Go component must use reviewed GOWORK=off: %v", env)
	}
	invalidProj := workspace.Project{GoWorkspace: &workspace.GoWorkspaceInfo{Path: "go.work", Valid: false, Reason: "use path ../outside escapes repository"}}
	env = workspaceEnv(invalidProj, member, "/work", "/work/apps/api")
	if !strings.Contains(strings.Join(env, "\n"), "GOWORK=off") {
		t.Fatalf("invalid go.work must never be enabled: %v", env)
	}
	plain := workspace.Project{}
	env = workspaceEnv(plain, workspace.Component{ID: "root", Language: "go"}, "/work", "/work")
	if !strings.Contains(strings.Join(env, "\n"), "GOWORK=off") {
		t.Fatalf("plain Go project must use GOWORK=off: %v", env)
	}
}
