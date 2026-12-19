package react

import (
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/ir"
)

func generateWithTokens(t *testing.T, tokens string) map[string]string {
	t.Helper()
	raw := `{"id":"p","name":"P","kind":"frontend","stackId":"react","elements":[` + tokens + `,
		{"id":"s","kind":"screen","name":"Home","route":"/","widgets":[]}]}`
	proj, err := ir.ParseProjectJSON("p", raw)
	if err != nil {
		t.Fatalf("ParseProjectJSON failed: %v", err)
	}
	files, err := Generate(proj)
	if err != nil {
		t.Fatalf("Generate failed: %v", err)
	}
	out := map[string]string{}
	for _, f := range files {
		out[f.Path] = f.Content
	}
	return out
}

func darkBlock(t *testing.T, css string) string {
	t.Helper()
	start := strings.Index(css, "[data-theme=\"dark\"], .dark {")
	end := strings.Index(css[start:], "}")
	if start < 0 || end < 0 {
		t.Fatalf("no dark block in css")
	}
	return css[start : start+end]
}

const neutralDark = `[data-theme="dark"], .dark {
  --background: #09090b;
  --foreground: #fafafa;
  --card: #09090b;
  --card-foreground: #fafafa;
  --popover: #09090b;
  --popover-foreground: #fafafa;
  --primary: #fafafa;
  --primary-foreground: #18181b;
  --secondary: #27272a;
  --secondary-foreground: #fafafa;
  --muted: #27272a;
  --muted-foreground: #a1a1aa;
  --accent: #27272a;
  --accent-foreground: #fafafa;
  --destructive: #7f1d1d;
  --destructive-foreground: #fafafa;
  --border: #27272a;
  --input: #27272a;
  --ring: #d4d4d8;
`

func TestDarkModeOfAProjectWithoutDarkColorsIsUnchanged(t *testing.T) {
	// No tokens at all, and tokens that leave the neutral primary alone, give the same dark block as always.
	for name, tokens := range map[string]string{
		"no tokens":        `{"id":"x","kind":"uiComponent","name":"X","widget":"button"}`,
		"neutral tokens":   `{"id":"dt","kind":"designTokens","name":"T","colors":{"primary":"#18181b","primary-foreground":"#fafafa","ring":"#18181b","background":"#ffffff"},"fonts":{"sans":"Inter","serif":"Georgia","mono":"monospace"},"radius":"0.5rem"}`,
		"other light only": `{"id":"dt","kind":"designTokens","name":"T","colors":{"background":"#fffaf0","border":"#d6d3d1"},"fonts":{"sans":"Inter","serif":"Georgia","mono":"monospace"},"radius":"0.5rem"}`,
	} {
		css := generateWithTokens(t, tokens)["src/index.css"]
		if got := darkBlock(t, css); got != strings.TrimSuffix(neutralDark, "\n")+"\n" {
			t.Fatalf("%s: dark block changed:\n%s", name, got)
		}
	}
}

func TestDarkModeKeepsACustomBrandPrimary(t *testing.T) {
	css := generateWithTokens(t, `{"id":"dt","kind":"designTokens","name":"T","colors":{"primary":"#0f766e","primary-foreground":"#ffffff","ring":"#0f766e"},"fonts":{"sans":"Inter","serif":"Georgia","mono":"monospace"},"radius":"0.5rem"}`)["src/index.css"]
	dark := darkBlock(t, css)
	for _, want := range []string{"--primary: #0f766e;", "--primary-foreground: #ffffff;", "--ring: #0f766e;", "--background: #09090b;", "--secondary: #27272a;"} {
		if !strings.Contains(dark, want) {
			t.Fatalf("dark block lacks %q:\n%s", want, dark)
		}
	}
	if strings.Contains(dark, "--primary: #fafafa;") {
		t.Fatalf("dark mode turned the brand color back into white:\n%s", dark)
	}
}

func TestDarkColorsOverrideAndBeatThePersistedBrandColor(t *testing.T) {
	css := generateWithTokens(t, `{"id":"dt","kind":"designTokens","name":"T","colors":{"primary":"#0f766e","primary-foreground":"#ffffff"},"darkColors":{"primary":"#5eead4","primary-foreground":"#042f2e","background":"#1c1917","success":"#4ade80"},"fonts":{"sans":"Inter","serif":"Georgia","mono":"monospace"},"radius":"0.5rem"}`)["src/index.css"]
	dark := darkBlock(t, css)
	for _, want := range []string{"--primary: #5eead4;", "--primary-foreground: #042f2e;", "--background: #1c1917;", "--success: #4ade80;", "--foreground: #fafafa;"} {
		if !strings.Contains(dark, want) {
			t.Fatalf("dark block lacks %q:\n%s", want, dark)
		}
	}
	if strings.Contains(dark, "#0f766e") {
		t.Fatalf("the light brand color was kept although dark colors set one:\n%s", dark)
	}
	if strings.Count(dark, "--primary:") != 1 {
		t.Fatalf("primary is emitted more than once:\n%s", dark)
	}
}

func TestBlankDarkColorsAreIgnored(t *testing.T) {
	css := generateWithTokens(t, `{"id":"dt","kind":"designTokens","name":"T","colors":{},"darkColors":{"background":"  ","primary":""},"fonts":{"sans":"Inter","serif":"Georgia","mono":"monospace"},"radius":"0.5rem"}`)["src/index.css"]
	if got := darkBlock(t, css); got != neutralDark {
		t.Fatalf("blank dark colors changed the dark block:\n%s", got)
	}
}

func TestTheAppAlwaysStartsLightAndCarriesBothPalettes(t *testing.T) {
	// A defaultMode left over in an older project is ignored: the app starts light, and dark is the visitor's choice.
	out := generateWithTokens(t, `{"id":"dt","kind":"designTokens","name":"T","colors":{},"defaultMode":"dark","darkColors":{"background":"#1c1917"},"fonts":{"sans":"Inter","serif":"Georgia","mono":"monospace"},"radius":"0.5rem"}`)
	if !strings.Contains(out["index.html"], `<html lang="en" data-theme="light">`) {
		t.Fatalf("index.html does not start light")
	}
	if !strings.Contains(out["public/theme-init.js"], `stored === "dark" ? "dark" : "light"`) {
		t.Fatalf("theme-init.js does not default to light")
	}
	css := out["src/index.css"]
	if !strings.Contains(css, ":root {") || !strings.Contains(darkBlock(t, css), "--background: #1c1917;") {
		t.Fatalf("the light and the dark palettes are not both there")
	}
}

func TestPerScreenColorModeEmittedInModelAndRuntime(t *testing.T) {
	raw := `{
		"id":"p1","name":"P","kind":"frontend","stackId":"react",
		"elements":[
			{"id":"dt","kind":"designTokens","name":"T","colors":{"background":"#ffffff"},"darkColors":{"background":"#08090a"},"fonts":{"sans":"Inter","serif":"Georgia","mono":"monospace"},"radius":"0.5rem"},
			{"id":"s1","kind":"screen","name":"Home","route":"/","access":"anyone","colorMode":"dark","widgets":[]},
			{"id":"s2","kind":"screen","name":"Login","route":"/login","access":"anyone","colorMode":"light","widgets":[]}
		]
	}`
	proj, err := ir.ParseProjectJSON("p1", raw)
	if err != nil {
		t.Fatalf("ParseProjectJSON: %v", err)
	}
	files, err := Generate(proj)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	out := map[string]string{}
	for _, f := range files {
		out[f.Path] = f.Content
	}
	if !strings.Contains(out["src/model.ts"], `"colorMode": "dark"`) || !strings.Contains(out["src/model.ts"], `"colorMode": "light"`) {
		t.Fatalf("expected per-screen colorMode in src/model.ts:\n%s", out["src/model.ts"])
	}
	if !strings.Contains(out["src/shared/runtime/render.tsx"], "screen.colorMode") {
		t.Fatalf("expected ScreenView runtime to handle screen.colorMode")
	}
}
