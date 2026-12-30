package sourcefiles

import (
	"context"
	"encoding/json"
	"go/format"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/workspace"
)

type templateFiles struct {
	tree  TreeResponse
	files map[string]string
}

func initTemplateForTest(t *testing.T, tpl string) templateFiles {
	t.Helper()
	ctx := context.Background()
	svc := NewService(t.TempDir(), nil)
	pid := "tpl-" + tpl
	if _, err := svc.InitWithTemplate(ctx, pid, "Demo "+tpl, tpl, "u"); err != nil {
		t.Fatalf("InitWithTemplate %s: %v", tpl, err)
	}
	tree, err := svc.Tree(ctx, pid)
	if err != nil {
		t.Fatalf("Tree %s: %v", tpl, err)
	}
	files := map[string]string{}
	for _, e := range tree.Files {
		fc, rErr := svc.ReadFile(ctx, pid, e.Path, tree.Revision)
		if rErr != nil {
			t.Fatalf("ReadFile %s: %v", e.Path, rErr)
		}
		files[e.Path] = fc.Content
	}
	return templateFiles{tree: tree, files: files}
}

func (tf templateFiles) has(p string) bool {
	_, ok := tf.files[p]
	return ok
}

func (tf templateFiles) hasPrefix(prefix string) bool {
	for p := range tf.files {
		if strings.HasPrefix(p, prefix) {
			return true
		}
	}
	return false
}

func (tf templateFiles) discover(t *testing.T) workspace.Project {
	t.Helper()
	paths := make([]string, 0, len(tf.files))
	for p := range tf.files {
		paths = append(paths, p)
	}
	proj, err := workspace.Discover(workspace.FileSource{Paths: paths, Read: func(rel string) ([]byte, bool) {
		v, ok := tf.files[rel]
		return []byte(v), ok
	}}, tf.tree.Revision, tf.tree.TreeDigest)
	if err != nil {
		t.Fatalf("workspace discovery: %v", err)
	}
	return proj
}

func TestAllStarterProfilesGenerateModularMonorepoContract(t *testing.T) {
	profiles := ListStarterProfiles()
	if len(profiles) != 17 {
		t.Fatalf("expected 17 curated starter profiles, got %d", len(profiles))
	}
	ids := map[string]bool{}
	for _, p := range profiles {
		ids[p.ID] = true
	}
	for _, required := range []string{
		"blank", "go_stdlib_api", "node_stdlib_api", "web_static_preview", "fullstack_offline",
		"go_fiber", "rust_axum", "node_express", "node_nestjs", "react_vite", "nextjs",
		"fullstack_react_api", "cli", "library", "worker", "sql", "media",
	} {
		if !ids[required] {
			t.Fatalf("starter catalog missing profile %s", required)
		}
	}
	for _, profile := range profiles {
		profile := profile
		t.Run(profile.ID, func(t *testing.T) {
			tf := initTemplateForTest(t, profile.ID)
			if profile.ID != "blank" {
				if !tf.has("AGENTS.md") || !tf.has("README.md") {
					t.Fatalf("generated profile missing AGENTS.md or README.md")
				}
				if !strings.Contains(tf.files["AGENTS.md"], "## Commands") || !strings.Contains(tf.files["AGENTS.md"], "## Boundaries") {
					t.Fatalf("AGENTS.md missing required sections:\n%s", tf.files["AGENTS.md"])
				}
				if !strings.Contains(tf.files["README.md"], "## Layout") {
					t.Fatalf("README.md missing Layout section")
				}
			}
			if profile.ID != "blank" {
				if !tf.has("mawam.workspace.json") {
					t.Fatalf("missing root mawam.workspace.json")
				}
				var manifest map[string]any
				if err := json.Unmarshal([]byte(tf.files["mawam.workspace.json"]), &manifest); err != nil {
					t.Fatalf("invalid mawam.workspace.json: %v", err)
				}
				if manifest["profile"] != profile.ID {
					t.Fatalf("manifest profile=%v want %s", manifest["profile"], profile.ID)
				}
			}
			// Every generated Go file must be gofmt-clean.
			for p, content := range tf.files {
				if strings.HasSuffix(p, ".go") {
					formatted, err := format.Source([]byte(content))
					if err != nil {
						t.Fatalf("generated Go file %s does not parse: %v\n%s", p, err, content)
					}
					if string(formatted) != content {
						t.Fatalf("generated Go file %s is not gofmt-clean", p)
					}
				}
			}
			// No legacy single-file root entrypoints for generated code.
			for _, legacy := range []string{"main.go", "main.rs", "src/main.rs", "index.mjs"} {
				if tf.has(legacy) {
					t.Fatalf("legacy flat layout file present: %s", legacy)
				}
			}
			if tf.hasPrefix("internal/features/") || tf.hasPrefix("apps/") || tf.hasPrefix("packages/") || tf.hasPrefix("features/") || tf.hasPrefix("databases/features/") || tf.hasPrefix("media/features/") {
				return
			}
			if profile.ID == "go_stdlib_api" || profile.ID == "go_fiber" || profile.ID == "node_stdlib_api" || profile.ID == "web_static_preview" || profile.ID == "fullstack_offline" || profile.ID == "rust_axum" || profile.ID == "node_express" || profile.ID == "node_nestjs" || profile.ID == "react_vite" || profile.ID == "nextjs" || profile.ID == "fullstack_react_api" || profile.ID == "cli" || profile.ID == "library" || profile.ID == "worker" || profile.ID == "sql" || profile.ID == "media" {
				t.Fatalf("profile %s lacks modular feature structure", profile.ID)
			}
		})
	}
}

func TestGeneratedProfileLayoutMatrix(t *testing.T) {
	type expectation struct {
		componentID string
		language    string
		manifest    string
		lockfile    string
		entrypoint  string
		featurePath string
	}
	cases := map[string]expectation{
		"go_stdlib_api":       {componentID: "root", language: "go", manifest: "go.mod", entrypoint: "cmd/api/main.go", featurePath: "internal/features/health/handler.go"},
		"node_stdlib_api":     {componentID: "apps/api", language: "node", manifest: "apps/api/package.json", lockfile: "package-lock.json", entrypoint: "apps/api/src/server.mjs", featurePath: "apps/api/src/features/health/health.mjs"},
		"web_static_preview":  {componentID: "apps/web", language: "node", manifest: "apps/web/package.json", lockfile: "package-lock.json", entrypoint: "apps/web/src/server.mjs", featurePath: "apps/web/src/features/greeting/view.mjs"},
		"fullstack_offline":   {componentID: "apps/api", language: "node", manifest: "apps/api/package.json", lockfile: "package-lock.json", entrypoint: "apps/api/src/api.mjs", featurePath: "apps/api/src/features/health/health.mjs"},
		"go_fiber":            {componentID: "root", language: "go", manifest: "go.mod", entrypoint: "cmd/api/main.go", featurePath: "internal/features/health/health.go"},
		"rust_axum":           {componentID: "apps/api", language: "rust", manifest: "apps/api/Cargo.toml", entrypoint: "apps/api/src/main.rs", featurePath: "apps/api/src/features/health.rs"},
		"node_express":        {componentID: "apps/api", language: "node", manifest: "apps/api/package.json", entrypoint: "apps/api/src/server.mjs", featurePath: "apps/api/src/features/health/health.routes.mjs"},
		"node_nestjs":         {componentID: "apps/api", language: "typescript", manifest: "apps/api/package.json", entrypoint: "apps/api/src/main.ts", featurePath: "apps/api/src/features/health/health.module.ts"},
		"react_vite":          {componentID: "apps/web", language: "typescript", manifest: "apps/web/package.json", entrypoint: "apps/web/src/main.tsx", featurePath: "apps/web/src/features/home/HomePage.tsx"},
		"nextjs":              {componentID: "apps/web", language: "typescript", manifest: "apps/web/package.json", entrypoint: "apps/web/src/app/page.tsx", featurePath: "apps/web/src/features/home/HomePage.tsx"},
		"fullstack_react_api": {componentID: "apps/api", language: "go", manifest: "apps/api/go.mod", entrypoint: "apps/api/cmd/api/main.go", featurePath: "apps/api/internal/features/items/items.go"},
		"cli":                 {componentID: "packages/cli", language: "node", manifest: "packages/cli/package.json", lockfile: "package-lock.json", entrypoint: "packages/cli/bin/cli.mjs", featurePath: "packages/cli/src/features/version/format-version.mjs"},
		"library":             {componentID: "root", language: "go", manifest: "go.mod", featurePath: "features/arithmetic/arithmetic.go"},
		"worker":              {componentID: "apps/worker", language: "node", manifest: "apps/worker/package.json", lockfile: "package-lock.json", entrypoint: "apps/worker/src/index.mjs", featurePath: "apps/worker/src/features/batch/process-batch.mjs"},
	}
	for tpl, want := range cases {
		t.Run(tpl, func(t *testing.T) {
			tf := initTemplateForTest(t, tpl)
			if !tf.has(want.featurePath) {
				t.Fatalf("missing feature path %s", want.featurePath)
			}
			if want.lockfile != "" && !tf.has(want.lockfile) {
				t.Fatalf("missing root lockfile %s", want.lockfile)
			}
			if strings.HasPrefix(tpl, "node_") || tpl == "react_vite" || tpl == "nextjs" || tpl == "cli" || tpl == "worker" || tpl == "fullstack_react_api" || tpl == "fullstack_offline" {
				for p, content := range tf.files {
					if path.Base(p) != "package.json" {
						continue
					}
					var pkg struct {
						Private         bool              `json:"private"`
						Workspaces      []string          `json:"workspaces"`
						Dependencies    map[string]string `json:"dependencies"`
						DevDependencies map[string]string `json:"devDependencies"`
					}
					if err := json.Unmarshal([]byte(content), &pkg); err != nil {
						t.Fatalf("invalid %s: %v", p, err)
					}
					if p == "package.json" {
						if !pkg.Private || len(pkg.Workspaces) == 0 {
							t.Fatalf("root package.json must be a private npm workspace: %s", content)
						}
					}
				}
			}
			proj := tf.discover(t)
			var comp *workspace.Component
			for i := range proj.Components {
				if proj.Components[i].ID == want.componentID {
					comp = &proj.Components[i]
					break
				}
			}
			if comp == nil {
				t.Fatalf("expected component %s, got %+v (warnings=%v)", want.componentID, proj.Components, proj.Warnings)
			}
			if comp.Language != want.language || comp.Manifest != want.manifest {
				t.Fatalf("component mismatch: got lang=%s manifest=%s want lang=%s manifest=%s", comp.Language, comp.Manifest, want.language, want.manifest)
			}
			if want.lockfile != "" && comp.Lockfile != want.lockfile {
				t.Fatalf("component lockfile=%q want %q", comp.Lockfile, want.lockfile)
			}
			if want.entrypoint != "" && comp.Entrypoint != want.entrypoint {
				t.Fatalf("component entrypoint=%q want %q", comp.Entrypoint, want.entrypoint)
			}
			if tpl == "fullstack_react_api" {
				if len(proj.Components) != 2 || proj.WorkspaceKind != "mixed" {
					t.Fatalf("expected mixed web+api components, got %+v kind=%s", proj.Components, proj.WorkspaceKind)
				}
			}
			if tpl == "rust_axum" && proj.WorkspaceKind != "cargo_workspace" {
				t.Fatalf("expected cargo_workspace, got %s", proj.WorkspaceKind)
			}
			if tpl == "node_stdlib_api" || tpl == "web_static_preview" || tpl == "fullstack_offline" {
				if proj.WorkspaceKind != "npm_workspaces" {
					t.Fatalf("expected npm_workspaces, got %s", proj.WorkspaceKind)
				}
			}
		})
	}
}

func TestFullstackReactAPITemplateWebTestIsRunnableOffline(t *testing.T) {
	tf := initTemplateForTest(t, "fullstack_react_api")
	for _, want := range []string{"apps/web/test/items-model.test.mjs", "apps/web/src/features/items/items-model.js"} {
		if !tf.has(want) {
			t.Fatalf("fullstack_react_api missing %s", want)
		}
	}
	var pkg struct {
		Scripts map[string]string `json:"scripts"`
	}
	if err := json.Unmarshal([]byte(tf.files["apps/web/package.json"]), &pkg); err != nil {
		t.Fatalf("invalid apps/web/package.json: %v", err)
	}
	if pkg.Scripts["test"] != "node --test" {
		t.Fatalf("apps/web test script must be node --test, got %+v", pkg.Scripts)
	}
	var tsconfig struct {
		CompilerOptions map[string]any `json:"compilerOptions"`
	}
	if err := json.Unmarshal([]byte(tf.files["apps/web/tsconfig.json"]), &tsconfig); err != nil {
		t.Fatalf("invalid apps/web/tsconfig.json: %v", err)
	}
	if allow, _ := tsconfig.CompilerOptions["allowJs"].(bool); !allow {
		t.Fatalf("apps/web tsconfig must allowJs for tested JS modules, got %+v", tsconfig)
	}
	makefile := tf.files["Makefile"]
	if !strings.Contains(makefile, "test-web:") || !strings.Contains(makefile, "npm --prefix apps/web test") {
		t.Fatalf("root Makefile test-web must invoke actual web tests, got:\n%s", makefile)
	}
}

func TestFullstackGeneratedWebTestRunsOffline(t *testing.T) {
	tf := initTemplateForTest(t, "fullstack_react_api")
	root := t.TempDir()
	for rel, content := range tf.files {
		target := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	nodeBin, nodeErr := exec.LookPath("node")
	if nodeErr != nil {
		t.Skip("node unavailable for generated frontend test smoke")
	}
	cmd := exec.Command(nodeBin, "--test", "test/items-model.test.mjs")
	cmd.Dir = filepath.Join(root, "apps", "web")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generated web node test failed: %v\n%s", err, out)
	}
	makeBin, makeErr := exec.LookPath("make")
	_, npmErr := exec.LookPath("npm")
	if makeErr != nil || npmErr != nil {
		t.Skip("make/npm unavailable for generated Makefile test-web smoke")
	}
	mk := exec.Command(makeBin, "-C", root, "test-web")
	if out, err := mk.CombinedOutput(); err != nil {
		t.Fatalf("generated make test-web failed: %v\n%s", err, out)
	}
}

func TestOfflineStartersRemainOfflineReady(t *testing.T) {
	for _, profile := range ListStarterProfiles() {
		if !profile.OfflineReady || profile.ID == "blank" {
			continue
		}
		tf := initTemplateForTest(t, profile.ID)
		for p, content := range tf.files {
			if path.Base(p) == "package.json" {
				var pkg struct {
					Dependencies         map[string]string `json:"dependencies"`
					DevDependencies      map[string]string `json:"devDependencies"`
					OptionalDependencies map[string]string `json:"optionalDependencies"`
				}
				if err := json.Unmarshal([]byte(content), &pkg); err != nil {
					t.Fatalf("%s: invalid %s: %v", profile.ID, p, err)
				}
				if len(pkg.Dependencies)+len(pkg.DevDependencies)+len(pkg.OptionalDependencies) != 0 {
					t.Fatalf("%s: offline fixture %s declares external dependencies", profile.ID, p)
				}
			}
			if path.Base(p) == "go.mod" && strings.Contains(content, "require") {
				t.Fatalf("%s: offline fixture go.mod requires external modules:\n%s", profile.ID, content)
			}
		}
	}
}

func TestSQLAndMediaFeatureStructures(t *testing.T) {
	sqlTF := initTemplateForTest(t, "sql")
	if !sqlTF.has("databases/features/identity/migrations/0001_users.sql") || !sqlTF.has("databases/features/orders/migrations/0001_orders.sql") {
		t.Fatalf("sql profile missing feature migrations: %v", sqlTF.files)
	}
	mediaTF := initTemplateForTest(t, "media")
	if !mediaTF.has("media.spec.json") || !mediaTF.has("media/features/scenes/title/scene.svg") {
		t.Fatalf("media profile missing modular media structure")
	}
}
