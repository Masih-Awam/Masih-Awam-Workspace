package react

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/ir"
)

type structuralCase struct {
	Name        string            `json:"name"`
	Tokens      map[string]any    `json:"tokens"`
	StylePreset string            `json:"stylePreset"`
	Variables   map[string]string `json:"variables"`
	CSS         string            `json:"css"`
}

func loadStructuralCases(t *testing.T) []structuralCase {
	t.Helper()
	raw, err := os.ReadFile("../testdata/structural-cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []structuralCase
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	return cases
}

// The same cases are read by the Studio's tests (apps/test/domain/structural-tokens.test.ts), so the variables and rules the
// Studio draws and the ones the generated app ships cannot drift apart.
func TestStructuralTokensMatchTheSharedCases(t *testing.T) {
	for _, c := range loadStructuralCases(t) {
		b, _ := json.Marshal(c.Tokens)
		var tk ir.IRDesignTokens
		if err := json.Unmarshal(b, &tk); err != nil {
			t.Fatalf("%s: %v", c.Name, err)
		}
		vars := map[string]string{}
		for _, kv := range structuralVariables(&tk) {
			vars[kv[0]] = kv[1]
		}
		if !reflect.DeepEqual(vars, c.Variables) {
			t.Errorf("%s: variables\n got  %v\n want %v", c.Name, vars, c.Variables)
		}
		if got := structuralCSS(&tk); got != c.CSS {
			t.Errorf("%s: css\n got  %q\n want %q", c.Name, got, c.CSS)
		}
		if got := stylePresetOf(&tk); got != c.StylePreset {
			t.Errorf("%s: style preset got %q want %q", c.Name, got, c.StylePreset)
		}
	}
}

func tokenJSON(fields string) string {
	return `{"id":"dt","kind":"designTokens","name":"T","colors":{},"fonts":{"sans":"Inter","serif":"Georgia","mono":"monospace"},"radius":"0.5rem"` + fields + `}`
}

func TestStructuralTokensReachTheGeneratedApp(t *testing.T) {
	out := generateWithTokens(t, tokenJSON(`,"stylePreset":"neobrutalism-bold","borderWidth":"3px","shadowCard":"6px 6px 0 0 #000","density":"0.9"`))
	css := out["src/index.css"]
	root := css[strings.Index(css, ":root {"):strings.Index(css, "\n[data-theme=\"dark\"], .dark {")]
	for _, want := range []string{"  --ds-border-width: 3px;", "  --ds-shadow-card: 6px 6px 0 0 #000;", "  --ds-density: 0.9;"} {
		if !strings.Contains(root, want) {
			t.Fatalf(":root lacks %q:\n%s", want, root)
		}
	}
	if strings.Contains(root, "--ds-shadow-control") || strings.Contains(root, "--ds-backdrop-blur") {
		t.Fatalf("a structural token that was not set is written:\n%s", root)
	}
	for _, want := range []string{`[data-slot="card"] {`, "box-shadow: var(--ds-shadow-card);", `[data-slot="table"] :is(th, td) {`} {
		if !strings.Contains(css, want) {
			t.Fatalf("index.css lacks %q", want)
		}
	}
	if strings.Contains(css, "--ds-shadow-control)") {
		t.Fatalf("a rule is written for a token that is not set")
	}
	if !strings.Contains(out["index.html"], `<html lang="en" data-theme="light" data-style="neobrutalism-bold">`) {
		t.Fatalf("index.html lacks data-style:\n%q", out["index.html"])
	}
}

func TestProjectsWithoutStructuralTokensAreUnchanged(t *testing.T) {
	out := generateWithTokens(t, tokenJSON(``))
	css := out["src/index.css"]
	if strings.Contains(css, "--ds-") || strings.Contains(css, "[data-style=") {
		t.Fatalf("index.css changed for a project with no structural tokens")
	}
	if strings.Contains(out["index.html"], "data-style") {
		t.Fatalf("index.html changed for a project with no style")
	}
}

func TestAnUnsafeStyleNameIsNotWritten(t *testing.T) {
	out := generateWithTokens(t, tokenJSON(`,"stylePreset":"x\" onload=\"alert(1)"`))
	if strings.Contains(out["index.html"], "data-style") || strings.Contains(out["index.html"], "onload") {
		t.Fatalf("an unsafe style name reached index.html")
	}
}

func TestOneClickPublishIncludesStylePresetCSSAndGoogleFont(t *testing.T) {
	out := generateWithTokens(
		t,
		`{"id":"dt","kind":"designTokens","name":"T","colors":{},"fonts":{"sans":"\"Public Sans\", sans-serif","serif":"Georgia","mono":"monospace"},"radius":"0.25rem","stylePreset":"fluent","borderWidth":"1px","backdropBlur":"16px","density":"0.9"}`,
	)
	html := out["index.html"]
	if !strings.Contains(html, `data-style="fluent"`) {
		t.Fatalf("1-click publish index.html missing data-style=fluent:\n%s", html)
	}
	if !strings.Contains(html, "fonts.googleapis.com/css2?family=Public+Sans") {
		t.Fatalf("1-click publish index.html missing Public Sans Google Font stylesheet:\n%s", html)
	}
	css := out["src/index.css"]
	for _, want := range []string{
		`[data-style="fluent"]`,
		`backdrop-filter: blur(20px) saturate(1.25);`,
		`:is([data-variant="ghost"], [data-variant="link"])`,
	} {
		if !strings.Contains(css, want) {
			t.Fatalf("1-click publish src/index.css missing %q", want)
		}
	}
	forms := out["src/shared/runtime/shadcn-forms.tsx"]
	display := out["src/shared/runtime/shadcn-display.tsx"]
	for _, want := range []string{`data-slot="button"`, `data-variant={variant}`, `data-slot="input-group"`} {
		if !strings.Contains(forms, want) {
			t.Fatalf("1-click publish runtime shadcn-forms.tsx missing %q", want)
		}
	}
	for _, want := range []string{`data-slot="card"`, `data-slot="popover"`, `data-slot="dialog"`} {
		if !strings.Contains(display, want) {
			t.Fatalf("1-click publish runtime shadcn-display.tsx missing %q", want)
		}
	}
}
