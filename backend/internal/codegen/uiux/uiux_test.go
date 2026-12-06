package uiux

import (
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/ir"
	"strings"
	"testing"
)

func TestGenerateUIUXProject(t *testing.T) {
	raw := `{
		"id": "hr-uiux",
		"name": "HR UI/UX",
		"kind": "uiux",
		"stackId": "html",
		"folders": [
			{"id": "f-auth", "name": "Auth", "scope": "interface", "parentId": ""}
		],
		"elements": [
			{"id": "scr-1", "kind": "screen", "name": "Login", "folderId": "f-auth", "route": "/login", "access": "anyone", "widgets": [
				{"id": "w1", "type": "text", "name": "Heading", "props": {"text": "Sign In"}, "classes": "text-xl font-bold", "children": []},
				{"id": "w2", "type": "link", "name": "GoDash", "props": {"label": "Dashboard", "to": "/dashboard"}, "classes": "", "children": []}
			]},
			{"id": "scr-2", "kind": "screen", "name": "Dashboard", "route": "/dashboard", "access": "anyone", "widgets": []}
		]
	}`

	ir, err := ir.ParseProjectJSON("hr-uiux", raw)
	if err != nil {
		t.Fatalf("ir.ParseProjectJSON failed: %v", err)
	}
	files, err := Generate(ir)
	if err != nil {
		t.Fatalf("GenerateUIUX failed: %v", err)
	}

	byPath := map[string]string{}
	for _, f := range files {
		byPath[f.Path] = f.Content
	}

	for _, req := range []string{
		"screens/auth/login.html",
		"screens/dashboard.html",
		"index.html",
		"manifest.json",
		"server.mjs",
		"README.md",
	} {
		if _, ok := byPath[req]; !ok {
			t.Fatalf("missing generated UI/UX file %s", req)
		}
	}

	if !strings.Contains(byPath["screens/auth/login.html"], `href="../dashboard.html"`) {
		t.Fatalf("expected relative link to ../dashboard.html in login.html, got:\n%s", byPath["screens/auth/login.html"])
	}
	if !strings.Contains(byPath["manifest.json"], `"screens/auth/login.html"`) {
		t.Fatalf("expected login.html in manifest.json")
	}
}

func TestGenerateUIUXRawHTMLVerbatim(t *testing.T) {
	rawHTML := `<!doctype html><html><head><style>@keyframes spin{to{transform:rotate(360deg)}}</style></head><body><h1 data-custom="1">Custom</h1><script>console.log("ok")</script></body></html>`
	raw := `{
		"id": "raw-uiux",
		"name": "Raw UI/UX",
		"kind": "uiux",
		"stackId": "html",
		"folders": [{"id": "f-core", "name": "Core", "scope": "interface", "parentId": ""}],
		"elements": [
			{"id": "scr-raw", "kind": "screen", "name": "Landing", "folderId": "f-core", "route": "/landing", "access": "anyone", "html": ` + `"` + strings.ReplaceAll(rawHTML, `"`, `\"`) + `"` + `, "widgets": []}
		]
	}`
	ir, err := ir.ParseProjectJSON("raw-uiux", raw)
	if err != nil {
		t.Fatalf("ir.ParseProjectJSON failed: %v", err)
	}
	files, err := Generate(ir)
	if err != nil {
		t.Fatalf("GenerateUIUX failed: %v", err)
	}
	for _, f := range files {
		if f.Path == "screens/core/landing.html" {
			if f.Content != rawHTML+"\n" {
				t.Fatalf("expected verbatim raw HTML, got:\n%s", f.Content)
			}
			return
		}
	}
	t.Fatalf("missing screens/core/landing.html")
}

func TestGenerateUIUXComposesSharedAppShell(t *testing.T) {
	shell := `<!doctype html><html><head><title>App</title></head><body><aside><a href="/dash">Dash</a></aside><main><!-- @slot:content --></main></body></html>`
	raw := `{
		"id": "erp-uiux",
		"name": "ERP",
		"kind": "uiux",
		"stackId": "html",
		"uiuxShell": ` + `"` + strings.ReplaceAll(shell, `"`, `\"`) + `"` + `,
		"elements": [
			{"id": "scr-1", "kind": "screen", "name": "Dashboard", "route": "/dash", "shell": "app", "html": "<section>KPI</section>", "widgets": []}
		]
	}`
	projIR, err := ir.ParseProjectJSON("erp-uiux", raw)
	if err != nil {
		t.Fatalf("ir.ParseProjectJSON failed: %v", err)
	}
	files, err := Generate(projIR)
	if err != nil {
		t.Fatalf("Generate failed: %v", err)
	}
	for _, f := range files {
		if f.Path == "screens/dashboard.html" {
			if !strings.Contains(f.Content, "<section>KPI</section>") || !strings.Contains(f.Content, `window.__MAWAM_ROUTE__="/dash"`) || !strings.Contains(f.Content, "<title>Dashboard</title>") {
				t.Fatalf("expected composed shell HTML, got:\n%s", f.Content)
			}
			return
		}
	}
	t.Fatalf("missing screens/dashboard.html")
}
