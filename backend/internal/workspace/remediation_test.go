package workspace

import (
	"errors"
	"strings"
	"testing"
)

func TestGoWorkValidationUsesModfileAndValidatesReplaces(t *testing.T) {
	valid := map[string]string{
		"go.work":             "go 1.27\n\nuse (\n\t.\n\t./apps/api\n)\n\nreplace example.com/legacy => ./libs/legacy\n",
		"go.work.sum":         "sum\n",
		"go.mod":              "module example.com/root\n\ngo 1.27\n",
		"apps/api/go.mod":     "module example.com/api\n\ngo 1.27\n\nrequire example.com/legacy v0.0.0\n\nreplace example.com/local => ./sub\n",
		"apps/api/sub/go.mod": "module example.com/local\n\ngo 1.27\n",
		"libs/legacy/go.mod":  "module example.com/legacy\n\ngo 1.27\n",
	}
	proj, err := Discover(memoryFiles(valid), 9, "d9")
	if err != nil {
		t.Fatal(err)
	}
	if proj.GoWorkspace == nil || !proj.GoWorkspace.Valid {
		t.Fatalf("expected valid go.work: %+v", proj.GoWorkspace)
	}
	if len(proj.GoWorkspace.Use) != 2 || proj.GoWorkspace.Use[0] != "." || proj.GoWorkspace.Use[1] != "apps/api" {
		t.Fatalf("unexpected use list: %+v", proj.GoWorkspace.Use)
	}
	if len(proj.GoWorkspace.Replacements) != 1 || proj.GoWorkspace.Replacements[0].NewDir != "libs/legacy" {
		t.Fatalf("unexpected replacements: %+v", proj.GoWorkspace.Replacements)
	}
	if len(proj.GoWorkspace.SHA256) != 64 || len(proj.GoWorkspace.WorkSumSHA256) != 64 {
		t.Fatalf("go.work digests missing: %+v", proj.GoWorkspace)
	}
	// Quoted relative use path parses and resolves cleanly.
	quoted := map[string]string{
		"go.work":       "go 1.27\nuse \"./libs/a\"\nreplace example.com/old => \"./libs/a\"\n",
		"libs/a/go.mod": "module example.com/a\n\ngo 1.27\n",
	}
	projQ, _ := Discover(memoryFiles(quoted), 1, "q")
	if projQ.GoWorkspace == nil || !projQ.GoWorkspace.Valid || len(projQ.GoWorkspace.Use) != 1 || projQ.GoWorkspace.Use[0] != "libs/a" {
		t.Fatalf("quoted local paths should validate: %+v", projQ.GoWorkspace)
	}

	baseValid := func() map[string]string {
		return map[string]string{
			"go.work":         "go 1.27\nuse ./apps/api\n",
			"apps/api/go.mod": "module example.com/api\n\ngo 1.27\n",
			"go.mod":          "module example.com/root\n\ngo 1.27\n",
			"libs/x/go.mod":   "module example.com/x\n\ngo 1.27\n",
			"other/go.mod":    "module example.com/other\n\ngo 1.27\n",
		}
	}
	cases := []struct {
		name   string
		mutate func(map[string]string)
		reason string
	}{
		{"missing_root_go_mod_for_dot", func(f map[string]string) {
			f["go.work"] = "go 1.27\nuse .\n"
			delete(f, "go.mod")
		}, "has no go.mod"},
		{"absolute_use_path", func(f map[string]string) { f["go.work"] = "go 1.27\nuse /abs/mod\n" }, "go.work"},
		{"parent_use_path", func(f map[string]string) { f["go.work"] = "go 1.27\nuse ../outside\n" }, "go.work"},
		{"windows_drive_path", func(f map[string]string) { f["go.work"] = "go 1.27\nuse C:/outside\n" }, "go.work"},
		{"quoted_traversal", func(f map[string]string) { f["go.work"] = "go 1.27\nuse \"../outside\"\n" }, "go.work"},
		{"invalid_syntax", func(f map[string]string) { f["go.work"] = "go 1.27\nuse ( ./apps/api\n" }, "syntax"},
		{"missing_go_directive", func(f map[string]string) { f["go.work"] = "use ./apps/api\n" }, "go directive"},
		{"toolchain_directive", func(f map[string]string) { f["go.work"] = "go 1.27\ntoolchain go1.28.0\nuse ./apps/api\n" }, "toolchain"},
		{"use_missing_go_mod", func(f map[string]string) { f["go.work"] = "go 1.27\nuse ./no-such-module\n" }, "has no go.mod"},
		{"workspace_replace_parent_escape", func(f map[string]string) {
			f["go.work"] = "go 1.27\nuse ./apps/api\nreplace example.com/a => ../escape\n"
		}, "rejected"},
		{"workspace_replace_absolute", func(f map[string]string) {
			f["go.work"] = "go 1.27\nuse ./apps/api\nreplace example.com/a => /tmp/escape\n"
		}, "rejected"},
		{"workspace_replace_missing_module", func(f map[string]string) {
			f["go.work"] = "go 1.27\nuse ./apps/api\nreplace example.com/a => ./libs/missing\n"
		}, "has no go.mod"},
		{"workspace_remote_replace", func(f map[string]string) {
			f["go.work"] = "go 1.27\nuse ./apps/api\nreplace example.com/a => example.com/b v1.2.3\n"
		}, "not supported"},
		{"participating_go_mod_invalid", func(f map[string]string) { f["apps/api/go.mod"] = "module\n" }, "invalid"},
		{"participating_go_mod_parent_replace", func(f map[string]string) {
			f["apps/api/go.mod"] = "module example.com/api\n\ngo 1.27\n\nreplace example.com/a => ../../../outside\n"
		}, "escapes repository"},
		{"participating_go_mod_absolute_replace", func(f map[string]string) {
			f["apps/api/go.mod"] = "module example.com/api\n\ngo 1.27\n\nreplace example.com/a => /abs/mod\n"
		}, "escapes repository"},
		{"participating_go_mod_remote_replace", func(f map[string]string) {
			f["apps/api/go.mod"] = "module example.com/api\n\ngo 1.27\n\nreplace example.com/a => example.com/b v1.0.0\n"
		}, "not supported"},
		{"participating_go_mod_missing_replace_target", func(f map[string]string) {
			f["apps/api/go.mod"] = "module example.com/api\n\ngo 1.27\n\nreplace example.com/a => ./missing\n"
		}, "has no go.mod"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			files := baseValid()
			tc.mutate(files)
			p, _ := Discover(memoryFiles(files), 1, "d")
			if p.GoWorkspace == nil || p.GoWorkspace.Valid {
				t.Fatalf("expected invalid go.work, got %+v", p.GoWorkspace)
			}
			if tc.reason != "" && !strings.Contains(strings.ToLower(p.GoWorkspace.Reason), strings.ToLower(tc.reason)) {
				t.Fatalf("reason %q does not contain %q", p.GoWorkspace.Reason, tc.reason)
			}
		})
	}
}

func TestResolveComponentCoLocatedManifestsAmbiguityAndLanguageFilter(t *testing.T) {
	files := map[string]string{
		"go.mod":       "module example.com/root\n\ngo 1.27\n",
		"main.go":      "package main\n",
		"package.json": `{"name":"root-web","private":true,"type":"module"}`,
		"server.mjs":   "console.log('ok');\n",
		"index.mjs":    "export const x = 1;\n",
		"Cargo.toml":   "[package]\nname = \"root-rust\"\nversion = \"0.1.0\"\nedition = \"2021\"\n",
		"src/main.rs":  "fn main() {}\n",
	}
	proj, err := Discover(memoryFiles(files), 1, "d")
	if err != nil {
		t.Fatal(err)
	}
	if len(proj.Components) != 3 {
		t.Fatalf("expected 3 co-located components, got %+v", proj.Components)
	}
	if _, err := proj.ResolveComponent("root"); !errors.Is(err, ErrAmbiguousComponent) {
		t.Fatalf("root alias with co-located manifests must be ambiguous, got %v", err)
	}
	if _, err := proj.ResolveComponent("."); !errors.Is(err, ErrAmbiguousComponent) {
		t.Fatalf(". alias with co-located manifests must be ambiguous, got %v", err)
	}
	goComp, err := proj.ResolveForLanguage("go", "")
	if err != nil || goComp.Language != "go" {
		t.Fatalf("language filter should select Go component: %+v %v", goComp, err)
	}
	if goComp.ID == "" || goComp.ID == "root" {
		t.Fatalf("co-located root component must use unambiguous exact ID, got %q", goComp.ID)
	}
	if exact, err := proj.ResolveComponent(goComp.ID); err != nil || exact.ID != goComp.ID {
		t.Fatalf("exact ID must resolve unambiguously: %+v %v", exact, err)
	}
	if nodeComp, err := proj.ResolveForLanguage("node", "package.json"); err != nil || nodeComp.Language != "node" {
		t.Fatalf("manifest alias filtered by language should resolve node: %+v %v", nodeComp, err)
	}
	if _, err := proj.ResolveForLanguage("rust", "package.json"); !errors.Is(err, ErrInvalidTarget) {
		t.Fatalf("language mismatch on alias must reject, got %v", err)
	}
	if rustComp, err := proj.ResolveForLanguage("rust", "Cargo.toml"); err != nil || rustComp.Language != "rust" {
		t.Fatalf("manifest alias filtered by language should resolve rust: %+v %v", rustComp, err)
	}
	if _, err := proj.ResolveForPath("src/main.rs", "rust"); err != nil {
		t.Fatalf("path-based LSP resolution should find unique rust component: %v", err)
	}
}

func TestContainsPathContainment(t *testing.T) {
	if !ContainsPath(Component{Root: "apps/api"}, "apps/api/main.go") || !ContainsPath(Component{Root: "apps/api"}, "apps/api") {
		t.Fatal("expected contained paths")
	}
	if ContainsPath(Component{Root: "apps/api"}, "apps/apiserver/main.go") || ContainsPath(Component{Root: "apps/api"}, "../outside") {
		t.Fatal("expected containment failures")
	}
	if !ContainsPath(Component{Root: ""}, "anything/at/root.go") {
		t.Fatal("root component should contain repository paths")
	}
}
