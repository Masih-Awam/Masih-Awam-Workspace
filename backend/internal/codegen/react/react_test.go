package react

import (
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/ir"
	"os"
	"strings"
	"testing"
)

func TestGenerateReactProject(t *testing.T) {
	raw := `{
		"id": "hr-fe",
		"name": "HR Frontend",
		"kind": "frontend",
		"stackId": "react",
		"frameworkId": "vite",
		"folders": [
			{"id": "f-emp", "name": "Employees", "scope": "interface", "parentId": ""},
			{"id": "f-auth", "name": "Auth", "scope": "interface", "parentId": ""}
		],
		"serviceImports": [{"projectId": "hr-be", "serviceId": "svc-1", "name": "HR Backend"}],
		"elements": [
			{"id": "env-1", "kind": "siteProperty", "name": "HR_BACKEND_URL", "dataType": "text", "visibility": "public", "value": "/api/v1/runtime/hr-be"},
			{"id": "cv-1", "kind": "clientVariable", "name": "SelectedTab", "dataType": "text"},
			{"id": "sv-1", "kind": "sessionVariable", "name": "CurrentUser", "dataType": "text"},
			{"id": "st-1", "kind": "structure", "name": "EmployeeFilter", "attributes": [{"id": "a1", "name": "search", "dataType": "text"}]},
			{"id": "bl-1", "kind": "block", "name": "EmployeeCard", "folderId": "f-emp", "widgets": []},
			{"id": "act-1", "kind": "clientAction", "name": "LoadEmployees", "ownerId": "scr-1", "inputs": [{"id": "i1", "name": "filter", "dataType": "structure", "refStructureId": "st-1"}], "outputs": [{"id": "o1", "name": "total", "dataType": "integer"}], "nodes": [{"id": "n1", "type": "callAction", "name": "CallFetch", "props": {"actionId": "act-emp-helper"}}, {"id": "n2", "type": "callAction", "name": "CallAuth", "props": {"actionId": "act-shared-auth"}}]},
			{"id": "act-emp-helper", "kind": "clientAction", "name": "FetchEmployeeApi"},
			{"id": "act-shared-auth", "kind": "clientAction", "name": "EnsureAuth"},
			{"id": "act-login", "kind": "clientAction", "name": "LoginSubmit", "ownerId": "scr-2", "nodes": [{"id": "n3", "type": "callAction", "name": "CallAuth2", "props": {"actionId": "act-shared-auth"}}]},
			{"id": "scr-1", "kind": "screen", "name": "Dashboard", "folderId": "f-emp", "route": "/dashboard", "access": "anyone", "handlers": {"onReady": "act-1"}, "widgets": [
				{"id": "w1", "type": "text", "name": "Title", "props": {"text": "HR Dashboard"}, "classes": "text-xl font-bold", "children": []},
				{"id": "w2", "type": "button", "name": "RefreshBtn", "props": {"label": "Refresh"}, "classes": "", "children": []}
			]},
			{"id": "scr-2", "kind": "screen", "name": "Login", "folderId": "f-auth", "route": "/login", "access": "anyone", "handlers": {"onReady": "act-login"}, "widgets": []},
			{"id": "ts-1", "kind": "testSuite", "name": "LoadEmployees Suite", "layer": "logic", "targetId": "act-1", "cases": [
				{"id": "tc-1", "name": "loads employees", "inputs": {"query": "all"}}
			]}
		]
	}`

	proj, err := ir.ParseProjectJSON("hr-fe", raw)
	if err != nil {
		t.Fatalf("ir.ParseProjectJSON failed: %v", err)
	}
	if len(proj.Screens) != 2 || len(proj.ClientActions) != 4 || len(proj.ServiceImports) != 1 || len(proj.Blocks) != 1 {
		t.Fatalf("unexpected IR counts: screens=%d actions=%d imports=%d blocks=%d", len(proj.Screens), len(proj.ClientActions), len(proj.ServiceImports), len(proj.Blocks))
	}

	files, err := Generate(proj)
	if err != nil {
		t.Fatalf("GenerateReact failed: %v", err)
	}

	byPath := map[string]string{}
	for _, f := range files {
		byPath[f.Path] = f.Content
	}

	required := []string{
		"package.json",
		"tsconfig.json",
		"biome.json",
		"vite.config.ts",
		"vitest.config.ts",
		"index.html",
		"server.mjs",
		"src/shared/lib/env.ts",
		"src/shared/types/screen.ts",
		"src/shared/types/variables.ts",
		"src/shared/services/api.ts",
		"src/shared/actions/ensure-auth.action.ts",
		"src/shared/index.ts",
		"src/features/employees/types/employee-filter.type.ts",
		"src/features/employees/components/EmployeeCard.tsx",
		"src/features/employees/actions/load-employees.action.ts",
		"src/features/employees/actions/fetch-employee-api.action.ts",
		"src/features/employees/pages/Dashboard.tsx",
		"src/features/employees/index.ts",
		"src/features/auth/actions/login-submit.action.ts",
		"src/features/auth/pages/Login.tsx",
		"src/features/auth/index.ts",
		"src/actions/index.ts",
		"src/pages/index.ts",
		"src/App.tsx",
		"src/main.tsx",
		"tests/frontend.test.ts",
		"src/model.ts",
		"src/shared/runtime/expression.ts",
		"src/shared/runtime/flow.ts",
		"src/shared/runtime/store.ts",
		"src/shared/runtime/render.tsx",
		"src/shared/runtime/app.tsx",
		"src/shared/runtime/headless.ts",
		"src/shared/runtime/types.ts",
	}
	for _, path := range required {
		if _, ok := byPath[path]; !ok {
			t.Fatalf("missing generated file %s", path)
		}
	}

	if !strings.Contains(byPath["src/shared/lib/env.ts"], "HR_BACKEND_URL") {
		t.Fatalf("expected HR_BACKEND_URL in src/shared/lib/env.ts")
	}
	if !strings.Contains(byPath["tests/frontend.test.ts"], "[suite:ts-1]") || !strings.Contains(byPath["tests/frontend.test.ts"], "[case:tc-1]") {
		t.Fatalf("expected suite/case tags in tests/frontend.test.ts")
	}
}

func TestIndexHTMLLoadsOnlyGoogleFontStylesheets(t *testing.T) {
	proj := ir.IRProject{Name: "Racik", FontStylesheets: []string{"https://fonts.googleapis.com/css2?family=Sora&display=swap"}}
	html := emitReactIndexHTML(proj)
	if !strings.Contains(html, `href="https://fonts.googleapis.com/css2?family=Sora&amp;display=swap"`) && !strings.Contains(html, `href="https://fonts.googleapis.com/css2?family=Sora&display=swap"`) {
		t.Fatalf("font stylesheet missing from index.html:\n%s", html)
	}
	if strings.Contains(emitReactIndexHTML(ir.IRProject{Name: "x"}), "fonts.googleapis.com") {
		t.Fatal("a project without fonts must not load any")
	}
}

func TestRuntimeExpressionIsTheOneStudioRuns(t *testing.T) {
	studio, err := os.ReadFile("../../../../apps/src/domain/expression.ts")
	if err != nil {
		t.Skipf("Studio source not available: %v", err)
	}
	shipped, err := os.ReadFile("runtime/expression.ts")
	if err != nil {
		t.Fatal(err)
	}
	if string(studio) != string(shipped) {
		t.Fatal("runtime/expression.ts differs from apps/src/domain/expression.ts: copy the Studio file so expressions mean the same in both")
	}
}

func TestModelCarriesWhatTheRuntimeNeeds(t *testing.T) {
	raw := `{"id":"p1","name":"X","kind":"frontend","stackId":"react","elements":[
		{"id":"st","kind":"structure","name":"Material","attributes":[{"id":"a","name":"nama","dataType":"text"}]},
		{"id":"v1","kind":"clientVariable","name":"Materials","dataType":"list","item":{"dataType":"structure","refStructureId":"st"},"value":"[{\"nama\":\"Gula\"}]"},
		{"id":"b1","kind":"block","name":"Card","events":[{"id":"e1","name":"Picked"}],"widgets":[{"id":"w","type":"text","name":"T","props":{"text":"hi"},"children":[]}]},
		{"id":"s1","kind":"screen","name":"Home","route":"/","widgets":[]}
	]}`
	proj, err := ir.ParseProjectJSON("p1", raw)
	if err != nil {
		t.Fatal(err)
	}
	model := emitReactModelTS(proj)
	for _, want := range []string{`"projectId": "p1"`, `Gula`, `"Picked"`, `"route": "/"`, "export const MODEL: Model"} {
		if !strings.Contains(model, want) {
			t.Fatalf("model.ts lacks %q:\n%s", want, model)
		}
	}
}

func TestAdaptiveSecurityProfile(t *testing.T) {
	standaloneFiles, err := Generate(ir.IRProject{ID: "fe-solo", Name: "Solo FE", Kind: "frontend", StackID: "react"})
	if err != nil {
		t.Fatalf("Generate standalone failed: %v", err)
	}
	soloMap := map[string]string{}
	for _, f := range standaloneFiles {
		soloMap[f.Path] = f.Content
	}
	if !strings.Contains(soloMap["server.mjs"], `const SECURITY_PROFILE = "standalone-mock";`) {
		t.Fatalf("expected standalone-mock profile in server.mjs")
	}
	if !strings.Contains(soloMap["server.mjs"], `"X-Frame-Options", "SAMEORIGIN"`) {
		t.Fatalf("expected SAMEORIGIN in standalone-mock server.mjs")
	}
	if !strings.Contains(soloMap["index.html"], `<script src="theme-init.js"></script>`) {
		t.Fatalf("expected external theme-init.js in index.html")
	}
	if !strings.Contains(soloMap["index.html"], `data-theme="light"`) {
		t.Fatalf("expected default light data-theme in index.html")
	}
	if !strings.Contains(soloMap["public/theme-init.js"], `stored === "dark" ? "dark" : "light"`) {
		t.Fatalf("expected light-default theme-init.js content")
	}
	if !strings.Contains(soloMap["src/index.css"], `@custom-variant dark`) || !strings.Contains(soloMap["src/index.css"], `@theme inline`) {
		t.Fatalf("expected @custom-variant dark and @theme inline in src/index.css")
	}

	strictFiles, err := Generate(ir.IRProject{
		ID:             "fe-be",
		Name:           "Connected FE",
		Kind:           "frontend",
		StackID:        "react",
		ServiceImports: []ir.IRServiceImport{{ProjectID: "be-1", ServiceID: "svc-1", Name: "Backend"}},
	})
	if err != nil {
		t.Fatalf("Generate strict failed: %v", err)
	}
	strictMap := map[string]string{}
	for _, f := range strictFiles {
		strictMap[f.Path] = f.Content
	}
	if !strings.Contains(strictMap["server.mjs"], `const SECURITY_PROFILE = "strict-backend";`) {
		t.Fatalf("expected strict-backend profile in server.mjs")
	}
	if !strings.Contains(strictMap["server.mjs"], `"X-Frame-Options", "DENY"`) {
		t.Fatalf("expected DENY in strict-backend server.mjs")
	}
	if !strings.Contains(strictMap["server.mjs"], `"Cross-Origin-Opener-Policy", "same-origin"`) {
		t.Fatalf("expected COOP in strict-backend server.mjs")
	}
	if !strings.Contains(strictMap["server.mjs"], `"frame-ancestors 'none'"`) {
		t.Fatalf("expected frame-ancestors 'none' in strict-backend server.mjs")
	}
	if !strings.Contains(strictMap["server.mjs"], `"script-src 'self'"`) {
		t.Fatalf("expected script-src 'self' in strict-backend server.mjs")
	}
}

func TestPrototypeCSSEmittedAndLinked(t *testing.T) {
	files, err := Generate(ir.IRProject{
		ID:           "fe-proto",
		Name:         "Proto FE",
		Kind:         "frontend",
		StackID:      "react",
		PrototypeCSS: `:root{--canvas:#F3EDE2}.wrap{max-width:1200px}`,
	})
	if err != nil {
		t.Fatalf("Generate failed: %v", err)
	}
	byPath := map[string]string{}
	for _, f := range files {
		byPath[f.Path] = f.Content
	}
	if !strings.Contains(byPath["public/prototype.css"], "--canvas:#F3EDE2") {
		t.Fatalf("expected public/prototype.css to preserve prototype CSS")
	}
	if !strings.Contains(byPath["index.html"], `<link rel="stylesheet" href="prototype.css" />`) {
		t.Fatalf("expected index.html to link prototype.css")
	}
	if strings.Contains(byPath["index.html"], "bg-white") {
		t.Fatalf("expected index.html body not to override prototype body background")
	}
}

func TestMotionAndEmbedCodegen(t *testing.T) {
	files, err := Generate(ir.IRProject{
		ID:           "fe-motion",
		Name:         "Motion FE",
		Kind:         "frontend",
		StackID:      "react",
		MotionScript: "libs.gsap.from('.hero', { opacity: 0 });",
		Screens: []ir.IRScreen{
			{
				ID: "s1", Name: "Home", Route: "/",
				Widgets: []ir.IRWidget{
					{ID: "w1", Type: "container", Name: "Hero3D", Props: map[string]string{"domId": "hero-3d"}},
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("Generate failed: %v", err)
	}
	byPath := map[string]string{}
	for _, f := range files {
		byPath[f.Path] = f.Content
	}
	if !strings.Contains(byPath["index.html"], "motion-libs.js") || !strings.Contains(byPath["index.html"], "gsap@") {
		t.Fatalf("expected index.html to load Three.js and GSAP scripts:\n%s", byPath["index.html"])
	}
	if !strings.Contains(byPath["server.mjs"], "https://cdn.jsdelivr.net") {
		t.Fatalf("expected server.mjs CSP to allow jsdelivr for motion/embed projects")
	}
	if !strings.Contains(byPath["src/model.ts"], "motionScript") {
		t.Fatalf("expected src/model.ts to serialize motionScript")
	}
}

func TestReactShadcnComponentsAndTokensResolved(t *testing.T) {
	raw := `{
		"id": "fe-shadcn",
		"name": "Shadcn App",
		"kind": "frontend",
		"stackId": "react",
		"elements": [
			{"id": "dt-1", "kind": "designTokens", "name": "Tokens", "colors": {"primary": "#0f766e", "background": "#ffffff"}, "fonts": {"sans": "Inter, sans-serif", "serif": "Georgia", "mono": "monospace"}, "radius": "0.75rem"},
			{"id": "uc-btn", "kind": "uiComponent", "name": "Button", "widget": "button", "shadcn": "button", "props": {"label": "Save", "variant": "default"}, "classes": "inline-flex h-9 items-center rounded-md bg-primary px-4 text-primary-foreground"},
			{"id": "scr-1", "kind": "screen", "name": "Home", "route": "/", "widgets": [
				{"id": "w-btn", "type": "button", "name": "Button1", "componentId": "uc-btn", "props": {}, "children": []}
			]}
		]
	}`
	proj, err := ir.ParseProjectJSON("fe-shadcn", raw)
	if err != nil {
		t.Fatalf("ParseProjectJSON failed: %v", err)
	}
	files, err := Generate(proj)
	if err != nil {
		t.Fatalf("Generate failed: %v", err)
	}
	byPath := map[string]string{}
	for _, f := range files {
		byPath[f.Path] = f.Content
	}
	for _, want := range []string{`"shadcn": "button"`, `bg-primary`, `"label": "Save"`} {
		if !strings.Contains(byPath["src/model.ts"], want) {
			t.Fatalf("expected %q in src/model.ts", want)
		}
	}
	for _, want := range []string{"--primary: #0f766e;", "--radius: 0.75rem;", "--color-primary: var(--primary);", "@theme inline", "*::-webkit-scrollbar"} {
		if !strings.Contains(byPath["src/index.css"], want) {
			t.Fatalf("expected %q in src/index.css", want)
		}
	}
	if !strings.Contains(byPath["src/shared/runtime/app.tsx"], "ScrollArea") {
		t.Fatalf("expected ScrollArea in src/shared/runtime/app.tsx")
	}
	if !strings.Contains(byPath["package.json"], `"radix-ui"`) {
		t.Fatalf("expected radix-ui dependency in package.json")
	}
	for _, path := range []string{
		"src/shared/runtime/shadcn-renderer.tsx",
		"src/shared/runtime/shadcn-form-parts.tsx",
		"src/shared/runtime/shadcn-display-parts.tsx",
	} {
		if _, ok := byPath[path]; !ok {
			t.Fatalf("expected %s to be emitted", path)
		}
	}
	if !strings.Contains(byPath["src/shared/runtime/render.tsx"], "resolveImageSrc") ||
		!strings.Contains(byPath["src/shared/runtime/render.tsx"], `case "folder":`) {
		t.Fatalf("expected resolveImageSrc and folder case in src/shared/runtime/render.tsx")
	}
	if !strings.Contains(byPath["src/shared/runtime/app.tsx"], "ScrollTrigger.defaults") {
		t.Fatalf("expected ScrollTrigger.defaults({ scroller }) in src/shared/runtime/app.tsx")
	}
	if !strings.Contains(byPath["src/shared/runtime/store.ts"], `variable.dataType === "boolean"`) {
		t.Fatalf("expected primitive startingValue handling in src/shared/runtime/store.ts")
	}
}

func TestReactBarrelDeduplicatesSameNameStructureAndBlock(t *testing.T) {
	proj := ir.IRProject{
		ID:      "fe-dup",
		Name:    "Dup Barrel App",
		Kind:    "frontend",
		StackID: "react",
		Folders: []ir.IRFolder{
			{ID: "f-struct", Name: "Shared", Scope: "logic-structures"},
			{ID: "f-block", Name: "Shared", Scope: "blocks"},
		},
		Structures: []ir.IRStructure{
			{ID: "st-1", Name: "PageIntro", FolderID: "f-struct", Attributes: []ir.IRParam{{ID: "p1", Name: "title", DataType: "text"}}},
		},
		Blocks: []ir.IRBlock{
			{ID: "bl-1", Name: "PageIntro", FolderID: "f-block", Widgets: []ir.IRWidget{{ID: "w1", Type: "text", Name: "T", Props: map[string]string{"text": `"Hi"`}}}},
		},
		Screens: []ir.IRScreen{
			{ID: "sc-1", Name: "Home", Route: "/"},
		},
	}
	files, err := Generate(proj)
	if err != nil {
		t.Fatalf("Generate failed: %v", err)
	}
	var barrel string
	for _, f := range files {
		if f.Path == "src/features/shared/index.ts" {
			barrel = f.Content
			break
		}
	}
	if !strings.Contains(barrel, `export type { PageIntro }`) {
		t.Fatalf("expected structure type export in barrel, got:\n%s", barrel)
	}
	if !strings.Contains(barrel, `export { PageIntro as PageIntroBlock }`) {
		t.Fatalf("expected deduplicated block alias export in barrel, got:\n%s", barrel)
	}
}

func TestReactEnvExcludesPrivateAndSecretVariables(t *testing.T) {
	raw := `{
		"id": "fe-sec",
		"name": "Secure Frontend",
		"kind": "frontend",
		"stackId": "react",
		"elements": [
			{"id": "e1", "kind": "siteProperty", "name": "PUBLIC_API_URL", "dataType": "text", "visibility": "public", "value": "https://api.example.com"},
			{"id": "e2", "kind": "siteProperty", "name": "LEGACY_FE_FLAG", "dataType": "text", "value": "enabled"},
			{"id": "e3", "kind": "siteProperty", "name": "INTERNAL_HOST", "dataType": "text", "visibility": "private", "value": "internal.svc.local"},
			{"id": "e4", "kind": "siteProperty", "name": "STRIPE_SECRET", "dataType": "text", "visibility": "secret", "value": "sk_test_synthetic_secret_123"},
			{"id": "e5", "kind": "siteProperty", "name": "API_TOKEN", "dataType": "text", "value": "tok_synthetic_legacy_456"}
		]
	}`
	proj, err := ir.ParseProjectJSON("fe-sec", raw)
	if err != nil {
		t.Fatalf("ParseProjectJSON failed: %v", err)
	}
	files, err := Generate(proj)
	if err != nil {
		t.Fatalf("Generate failed: %v", err)
	}

	var envTS string
	for _, f := range files {
		if strings.Contains(f.Content, "sk_test_synthetic_secret_123") ||
			strings.Contains(f.Content, "tok_synthetic_legacy_456") ||
			strings.Contains(f.Content, "internal.svc.local") {
			t.Fatalf("generated frontend file %s leaked private/secret value:\n%s", f.Path, f.Content)
		}
		if f.Path == "src/shared/lib/env.ts" {
			envTS = f.Content
		}
	}

	for _, want := range []string{"PUBLIC_API_URL", "https://api.example.com"} {
		if !strings.Contains(envTS, want) {
			t.Fatalf("expected public setting %q in src/shared/lib/env.ts, got:\n%s", want, envTS)
		}
	}
	for _, forbidden := range []string{"LEGACY_FE_FLAG", "enabled", "INTERNAL_HOST", "STRIPE_SECRET", "API_TOKEN"} {
		if strings.Contains(envTS, forbidden) {
			t.Fatalf("did not expect non-public variable %q in src/shared/lib/env.ts, got:\n%s", forbidden, envTS)
		}
	}
}

func TestReactCodegenExcludesUnclassifiedAndPrivateCanaries(t *testing.T) {
	raw := `{
		"id": "fe-vis",
		"name": "Frontend Visibility",
		"kind": "frontend",
		"stackId": "react",
		"elements": [
			{"id": "e1", "kind": "siteProperty", "name": "PUBLIC_APP_TITLE", "dataType": "text", "visibility": "public", "value": "MasihAwam"},
			{"id": "e2", "kind": "siteProperty", "name": "LEGACY_BENIGN_NAME", "dataType": "text", "value": "CANARY_UNCLASSIFIED_FE_7721"},
			{"id": "e3", "kind": "siteProperty", "name": "INTERNAL_ENDPOINT", "dataType": "text", "visibility": "private", "value": "CANARY_PRIVATE_FE_8832"},
			{"id": "e4", "kind": "siteProperty", "name": "ADMIN_TOKEN", "dataType": "text", "visibility": "secret", "value": "CANARY_SECRET_FE_9943"}
		]
	}`
	proj, err := ir.ParseProjectJSON("fe-vis", raw)
	if err != nil {
		t.Fatalf("ParseProjectJSON failed: %v", err)
	}
	files, err := Generate(proj)
	if err != nil {
		t.Fatalf("Generate failed: %v", err)
	}
	var envTS string
	for _, f := range files {
		if f.Path == "src/shared/lib/env.ts" {
			envTS = f.Content
			break
		}
	}
	if !strings.Contains(envTS, `"PUBLIC_APP_TITLE": "MasihAwam"`) {
		t.Fatalf("expected explicit public env in src/shared/lib/env.ts, got:\n%s", envTS)
	}
	for _, canary := range []string{"CANARY_UNCLASSIFIED_FE_7721", "CANARY_PRIVATE_FE_8832", "CANARY_SECRET_FE_9943"} {
		if strings.Contains(envTS, canary) {
			t.Fatalf("src/shared/lib/env.ts leaked non-public canary %q:\n%s", canary, envTS)
		}
	}
}

func TestReactVitestOmitsUnusedCountAssertion(t *testing.T) {
	rawSucceededOnly := `{
		"id": "fe-ca-none",
		"name": "FE CountAssertion None",
		"kind": "frontend",
		"stackId": "react",
		"elements": [
			{"id": "scr-1", "kind": "screen", "name": "Home", "route": "/", "widgets": []},
			{"id": "ca-1", "kind": "clientAction", "name": "Ping", "nodes": [{"id": "n1", "type": "start"}, {"id": "n2", "type": "end"}], "edges": [{"from": "n1", "to": "n2"}]},
			{"id": "ts-1", "kind": "testSuite", "name": "Ping Suite", "targetId": "ca-1", "cases": [
				{"id": "tc-1", "name": "succeeds", "assertions": [{"kind": "succeeded", "expected": "true"}]}
			]}
		]
	}`
	proj, err := ir.ParseProjectJSON("fe-ca-none", rawSucceededOnly)
	if err != nil {
		t.Fatalf("ParseProjectJSON failed: %v", err)
	}
	files, err := Generate(proj)
	if err != nil {
		t.Fatalf("Generate failed: %v", err)
	}
	var testTS string
	for _, f := range files {
		if f.Path == "tests/frontend.test.ts" {
			testTS = f.Content
			break
		}
	}
	if strings.Contains(testTS, "const countAssertion") {
		t.Fatalf("expected no unused countAssertion helper when only succeeded=true assertions exist, got:\n%s", testTS)
	}

	rawWithOutput := `{
		"id": "fe-ca-used",
		"name": "FE CountAssertion Used",
		"kind": "frontend",
		"stackId": "react",
		"elements": [
			{"id": "scr-1", "kind": "screen", "name": "Home", "route": "/", "widgets": []},
			{"id": "ca-1", "kind": "clientAction", "name": "Ping", "nodes": [{"id": "n1", "type": "start"}, {"id": "n2", "type": "end"}], "edges": [{"from": "n1", "to": "n2"}]},
			{"id": "ts-1", "kind": "testSuite", "name": "Ping Suite", "targetId": "ca-1", "cases": [
				{"id": "tc-1", "name": "outputs", "assertions": [{"kind": "outputField", "target": "ok", "expected": "true"}]}
			]}
		]
	}`
	proj2, err := ir.ParseProjectJSON("fe-ca-used", rawWithOutput)
	if err != nil {
		t.Fatalf("ParseProjectJSON failed: %v", err)
	}
	files2, err := Generate(proj2)
	if err != nil {
		t.Fatalf("Generate failed: %v", err)
	}
	var testTS2 string
	for _, f := range files2 {
		if f.Path == "tests/frontend.test.ts" {
			testTS2 = f.Content
			break
		}
	}
	if !strings.Contains(testTS2, "const countAssertion") || !strings.Contains(testTS2, "countAssertion();") {
		t.Fatalf("expected countAssertion helper and call for outputField assertion, got:\n%s", testTS2)
	}
}
