package workspace

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func memoryFiles(files map[string]string) FileSource {
	paths := make([]string, 0, len(files))
	for p := range files {
		paths = append(paths, p)
	}
	return FileSource{Paths: paths, Read: func(rel string) ([]byte, bool) {
		v, ok := files[rel]
		return []byte(v), ok
	}}
}

func TestDiscoverNPMWorkspaceAndAmbiguity(t *testing.T) {
	files := map[string]string{
		"package.json":                   `{"name":"root","private":true,"workspaces":["apps/*","packages/*"]}`,
		"package-lock.json":              `{"lockfileVersion":3}`,
		"apps/web/package.json":          `{"name":"web","dependencies":{"react":"19"},"main":"src/main.tsx"}`,
		"apps/web/src/main.tsx":          `console.log("hi")`,
		"apps/web/tsconfig.json":         `{}`,
		"apps/api/package.json":          `{"name":"api","dependencies":{"express":"5"}}`,
		"apps/api/server.mjs":            `console.log("api")`,
		"packages/shared/package.json":   `{"name":"@acme/shared"}`,
		"packages/shared/index.ts":       `export const x = 1;`,
		"node_modules/evil/package.json": `{"name":"evil"}`,
		"vendor/nested/package.json":     `{"name":"vendored"}`,
	}
	proj, err := Discover(memoryFiles(files), 7, "digest-7")
	if err != nil {
		t.Fatal(err)
	}
	if proj.WorkspaceKind != "npm_workspaces" || proj.Revision != 7 || proj.TreeDigest != "digest-7" {
		t.Fatalf("unexpected project envelope: %+v", proj)
	}
	if len(proj.Components) != 3 {
		t.Fatalf("expected 3 npm workspace components, got %+v", proj.Components)
	}
	byID := map[string]Component{}
	for _, c := range proj.Components {
		byID[c.ID] = c
	}
	web, ok := byID["apps/web"]
	if !ok || web.Language != "typescript" || web.Lockfile != "package-lock.json" || web.LockRoot != "" || web.WorkspaceRoot != "" || web.Entrypoint != "apps/web/src/main.tsx" {
		t.Fatalf("unexpected web component: %+v", byID)
	}
	api, ok := byID["apps/api"]
	if !ok || api.Language != "node" || api.Lockfile != "package-lock.json" || api.Manifest != "apps/api/package.json" || api.TaskWorkDir != "apps/api" {
		t.Fatalf("unexpected api component: %+v", api)
	}
	// Single eligible language auto-selects; multiple eligible requires explicit selection.
	if _, err := proj.ResolveForLanguage("node", ""); !errors.Is(err, ErrAmbiguousComponent) {
		t.Fatalf("expected ambiguity for node language, got %v", err)
	}
	if got, err := proj.ResolveForLanguage("typescript", ""); err != nil || got.ID != "apps/web" {
		t.Fatalf("expected unique typescript component, got %+v err=%v", got, err)
	}
	if got, err := proj.ResolveForLanguage("node", "apps/api"); err != nil || got.ID != "apps/api" {
		t.Fatalf("explicit component failed: %+v err=%v", got, err)
	}
	if _, err := proj.ResolveForLanguage("go", "apps/api"); !errors.Is(err, ErrInvalidTarget) {
		t.Fatalf("expected language mismatch rejection, got %v", err)
	}
	if got, err := proj.ResolveForPath("apps/web/src/App.tsx", "typescript"); err != nil || got.ID != "apps/web" {
		t.Fatalf("path resolution failed: %+v err=%v", got, err)
	}
	missing := proj.MissingRequiredFiles(api, []string{"package.json", "package-lock.json"}, func(rel string) bool {
		_, ok := files[rel]
		return ok
	})
	if len(missing) != 0 {
		t.Fatalf("expected lockfile resolved at workspace root, missing=%v", missing)
	}
}

func TestDiscoverCargoWorkspaceMixedAndLegacy(t *testing.T) {
	files := map[string]string{
		"Cargo.toml":                "[workspace]\nmembers = [\"crates/*\", \"apps/server\"]\n",
		"Cargo.lock":                "version = 2\n",
		"crates/core/Cargo.toml":    "[package]\nname = \"core\"\nversion = \"0.1.0\"\n",
		"crates/core/src/lib.rs":    "pub fn x() {}\n",
		"apps/server/Cargo.toml":    "[package]\nname = \"server\"\nversion = \"0.1.0\"\n",
		"apps/server/src/main.rs":   "fn main() {}\n",
		"scripts/package.json":      `{"name":"scripts"}`,
		"target/debug/package.json": `{"name":"ignored"}`,
	}
	proj, err := Discover(memoryFiles(files), 1, "d1")
	if err != nil {
		t.Fatal(err)
	}
	if proj.WorkspaceKind != "mixed" {
		t.Fatalf("expected mixed workspace kind, got %s", proj.WorkspaceKind)
	}
	var rust int
	for _, c := range proj.Components {
		if c.Language == "rust" {
			rust++
			if c.Lockfile != "Cargo.lock" || c.LockRoot != "" || c.WorkspaceKind != "cargo" {
				t.Fatalf("cargo member missing workspace lock: %+v", c)
			}
		}
	}
	if rust != 2 {
		t.Fatalf("expected 2 rust crates, got %d (%+v)", rust, proj.Components)
	}
	// Legacy flat repositories preserve root auto-selection.
	flat, err := Discover(memoryFiles(map[string]string{
		"go.mod":  "module example.com/flat\n\ngo 1.22\n",
		"main.go": "package main\nfunc main() {}\n",
		"go.sum":  "",
	}), 2, "d2")
	if err != nil {
		t.Fatal(err)
	}
	if len(flat.Components) != 1 || flat.Components[0].ID != "root" || flat.Components[0].Language != "go" || flat.Components[0].Entrypoint != "main.go" {
		t.Fatalf("unexpected flat discovery: %+v", flat.Components)
	}
	got, err := flat.ResolveForLanguage("go", "")
	if err != nil || got.ID != "root" {
		t.Fatalf("flat auto-selection failed: %+v %v", got, err)
	}
}

func TestDiscoverGoWorkPolicyAndMaliciousPaths(t *testing.T) {
	files := map[string]string{
		"go.work":                  "go 1.27\n\nuse (\n\t./apps/api\n\t./libs/shared\n)\n",
		"apps/api/go.mod":          "module example.com/api\n\ngo 1.27\n",
		"apps/api/cmd/api/main.go": "package main\nfunc main() {}\n",
		"libs/shared/go.mod":       "module example.com/shared\n\ngo 1.27\n",
		"libs/shared/shared.go":    "package shared\n",
	}
	proj, err := Discover(memoryFiles(files), 3, "d3")
	if err != nil {
		t.Fatal(err)
	}
	if proj.GoWorkspace == nil || !proj.GoWorkspace.Valid || len(proj.GoWorkspace.Use) != 2 {
		t.Fatalf("expected valid go.work info: %+v", proj.GoWorkspace)
	}
	if proj.WorkspaceKind != "go_work" {
		t.Fatalf("expected go_work workspace kind, got %s", proj.WorkspaceKind)
	}
	for _, c := range proj.Components {
		if c.WorkspaceKind != "go.work" || c.WorkspaceRoot != "" {
			t.Fatalf("go module missing workspace membership: %+v", c)
		}
	}
	if _, err := proj.ResolveForLanguage("go", ""); !errors.Is(err, ErrAmbiguousComponent) {
		t.Fatalf("expected ambiguity across two go modules, got %v", err)
	}
	bad := map[string]string{
		"go.work":         "go 1.27\n\nuse (\n\t../outside\n\tC:/abs/mod\n)\n",
		"apps/api/go.mod": "module example.com/api\n",
	}
	projBad, err := Discover(memoryFiles(bad), 4, "d4")
	if err != nil {
		t.Fatal(err)
	}
	if projBad.GoWorkspace == nil || projBad.GoWorkspace.Valid {
		t.Fatalf("expected go.work with escaping use paths to fail closed: %+v", projBad.GoWorkspace)
	}
	// Malicious file paths are ignored, never trusted.
	projMal, err := Discover(FileSource{Paths: []string{"../evil/go.mod", "/abs/go.mod", `C:\win\go.mod`, "a/../../b/go.mod"}}, 1, "d")
	if err != nil {
		t.Fatal(err)
	}
	if len(projMal.Components) != 0 {
		t.Fatalf("malicious paths became components: %+v", projMal.Components)
	}
}

func TestDiscoverFromDirRejectsSymlinkEscape(t *testing.T) {
	dir := t.TempDir()
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "package.json"), []byte(`{"name":"outside"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "linked")); err != nil {
		t.Skipf("symlink unsupported: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte(`{"name":"inside"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	proj, err := DiscoverFromDir(dir, 1, "d")
	if err != nil {
		t.Fatal(err)
	}
	if len(proj.Components) != 1 || proj.Components[0].Name != "inside" {
		t.Fatalf("symlink escape was followed or root missing: %+v", proj.Components)
	}
}

func TestInstructionResolutionRootToTargetAndDigests(t *testing.T) {
	rootAgents := "root rules\n"
	rootOverride := "root override\n"
	nestedAgents := "apps rules\n"
	deepOverride := "apps override\n"
	files := map[string]string{
		"AGENTS.md":                            rootAgents,
		"AGENTS.override.md":                   rootOverride,
		"apps/AGENTS.md":                       nestedAgents,
		"apps/web/AGENTS.override.md":          deepOverride,
		"apps/web/skills/local-skill/SKILL.md": "---\nname: local-skill\ndescription: Repo local skill\n---\nbody\n",
		"apps/api/AGENTS.md":                   "api rules\n",
	}
	fs := memoryFiles(files)
	inst, err := DiscoverInstructions(fs.Paths, fs.Read, "apps/web/src/main.tsx", 5, "d5")
	if err != nil {
		t.Fatal(err)
	}
	if len(inst.ScopeChain) != 3 || inst.ScopeChain[0] != "apps" || inst.ScopeChain[1] != "apps/web" || inst.ScopeChain[2] != "apps/web/src" {
		t.Fatalf("unexpected scope chain: %+v", inst.ScopeChain)
	}
	want := []string{"AGENTS.md", "AGENTS.override.md", "apps/AGENTS.md", "apps/web/AGENTS.override.md"}
	if len(inst.Agents) != len(want) {
		t.Fatalf("agent instruction count=%d want %d: %+v", len(inst.Agents), len(want), inst.Agents)
	}
	for i, p := range want {
		if inst.Agents[i].Path != p {
			t.Fatalf("agent[%d]=%s want %s (order=%v)", i, inst.Agents[i].Path, p, inst.Agents)
		}
	}
	if inst.Agents[0].Scope != "" || inst.Agents[2].Scope != "apps" || inst.Agents[0].SHA256 == "" {
		t.Fatalf("scope/digest missing: %+v", inst.Agents)
	}
	if len(inst.RepoSkills) != 1 || inst.RepoSkills[0].Name != "local-skill" || inst.RepoSkills[0].Description != "Repo local skill" {
		t.Fatalf("repo skill discovery failed: %+v", inst.RepoSkills)
	}
	// Different target resolves independently and does not see sibling instructions.
	instAPI, err := DiscoverInstructions(fs.Paths, fs.Read, "apps/api/main.go", 5, "d5")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range instAPI.Agents {
		if strings.HasPrefix(f.Path, "apps/web") {
			t.Fatalf("api target inherited web instructions: %+v", instAPI.Agents)
		}
	}
	if instAPI.DefaultsApply {
		t.Fatalf("api inherits root instructions; defaultsApply must be false")
	}
	// No repo instructions -> defaults apply without mutating source.
	noInst, err := DiscoverInstructions([]string{"main.go"}, nil, "", 1, "d")
	if err != nil || !noInst.DefaultsApply || len(noInst.Agents) != 0 {
		t.Fatalf("expected defaults for repo without instructions: %+v err=%v", noInst, err)
	}
	if !strings.Contains(inst.Boundary, "cannot be weakened") || len(inst.AuthorityOrder) != 5 {
		t.Fatalf("authority boundary missing: %+v", inst)
	}
	if _, err := DiscoverInstructions(fs.Paths, fs.Read, "../escape", 5, "d5"); !errors.Is(err, ErrInvalidTarget) {
		t.Fatalf("expected escaping target rejection, got %v", err)
	}
}

func TestInstructionCaseVariantConflictReported(t *testing.T) {
	files := map[string]string{
		"AGENTS.md": "a",
		"agents.md": "b",
	}
	fs := memoryFiles(files)
	inst, err := DiscoverInstructions(fs.Paths, fs.Read, "", 1, "d")
	if err != nil {
		t.Fatal(err)
	}
	if len(inst.Conflicts) == 0 {
		t.Fatalf("expected case-variant conflict report: %+v", inst)
	}
}
