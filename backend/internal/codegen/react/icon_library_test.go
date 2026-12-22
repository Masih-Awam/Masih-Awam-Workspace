package react

import (
	"os"
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/ir"
)

func TestRuntimeIconLibrariesParityWithStudio(t *testing.T) {
	studioBytes, err := os.ReadFile("../../../../apps/src/domain/icon-libraries.ts")
	if err != nil {
		t.Fatalf("read studio icon-libraries.ts: %v", err)
	}
	runtimeBytes, err := os.ReadFile("runtime/icon-libraries.ts")
	if err != nil {
		t.Fatalf("read runtime icon-libraries.ts: %v", err)
	}
	if string(studioBytes) != string(runtimeBytes) {
		t.Fatal("runtime/icon-libraries.ts differs from apps/src/domain/icon-libraries.ts: copy the Studio file so icon resolution matches in both")
	}
}

func TestReactCodegenIncludesDesignSystemIcons(t *testing.T) {
	proj := ir.IRProject{
		ID:   "proj-icons",
		Name: "IconsApp",
		DesignTokens: &ir.IRDesignTokens{
			Colors:       map[string]string{"primary": "#2563eb"},
			Fonts:        map[string]string{"sans": "Inter, sans-serif"},
			Radius:       "0.5rem",
			ContentWidth: "720px",
			WideWidth:    "1200px",
			IconLibrary:  "phosphor",
			IconWeight:   "duotone",
		},
		Screens: []ir.IRScreen{
			{
				ID:    "scr-home",
				Name:  "Home",
				Route: "/",
				Widgets: []ir.IRWidget{
					{ID: "w-1", Type: "icon", Name: "SettingsIcon", Props: map[string]string{"name": "settings"}},
				},
			},
		},
	}

	files, err := Generate(proj)
	if err != nil {
		t.Fatalf("Generate failed: %v", err)
	}
	byPath := make(map[string]string, len(files))
	for _, f := range files {
		byPath[f.Path] = f.Content
	}

	pkg := byPath["package.json"]
	if !strings.Contains(pkg, `"@iconify/react"`) {
		t.Fatalf("expected @iconify/react in package.json, got:\n%s", pkg)
	}

	modelTS := byPath["src/model.ts"]
	if !strings.Contains(modelTS, `"iconLibrary": "phosphor"`) && !strings.Contains(modelTS, `"iconLibrary":"phosphor"`) {
		t.Fatalf("expected iconLibrary in src/model.ts, got:\n%s", modelTS)
	}
	if !strings.Contains(modelTS, `"iconWeight": "duotone"`) && !strings.Contains(modelTS, `"iconWeight":"duotone"`) {
		t.Fatalf("expected iconWeight in src/model.ts, got:\n%s", modelTS)
	}

	if _, ok := byPath["src/shared/runtime/icon-renderer.tsx"]; !ok {
		t.Fatal("expected src/shared/runtime/icon-renderer.tsx to be emitted")
	}
	if _, ok := byPath["src/shared/runtime/icon-libraries.ts"]; !ok {
		t.Fatal("expected src/shared/runtime/icon-libraries.ts to be emitted")
	}
}
