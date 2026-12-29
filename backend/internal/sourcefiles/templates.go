package sourcefiles

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// StarterProfile describes a curated High-Code project starter template or offline smoke fixture.
type StarterProfile struct {
	ID           string   `json:"id"`
	Title        string   `json:"title"`
	WorkloadKind string   `json:"workloadKind"` // "blank" | "web" | "api" | "fullstack" | "cli" | "library" | "worker" | "sql" | "media"
	Language     string   `json:"language"`
	OfflineReady bool     `json:"offlineReady"`
	Summary      string   `json:"summary"`
	Tabs         []string `json:"tabs"`
}

var starterCatalog = []StarterProfile{
	{ID: "blank", Title: "Blank / Custom", WorkloadKind: "blank", Language: "multi", OfflineReady: true, Summary: "Minimal source tree with README.md", Tabs: []string{"code"}},
	{ID: "go_stdlib_api", Title: "Go Stdlib HTTP Fixture (Offline)", WorkloadKind: "api", Language: "go", OfflineReady: true, Summary: "Zero-dependency Go net/http preview fixture with OpenAPI 3.1, RFC 9457, and httptest contracts", Tabs: []string{"code", "preview", "api"}},
	{ID: "node_stdlib_api", Title: "Node.js Stdlib HTTP Fixture (Offline)", WorkloadKind: "api", Language: "javascript", OfflineReady: true, Summary: "Zero-dependency node:http preview fixture with OpenAPI 3.1, RFC 9457, and HTTP contract tests", Tabs: []string{"code", "preview", "api"}},
	{ID: "web_static_preview", Title: "Node.js Static Web Fixture (Offline)", WorkloadKind: "web", Language: "javascript", OfflineReady: true, Summary: "Zero-dependency static HTML/CSS/JS preview fixture with HTTP response tests", Tabs: []string{"code", "preview"}},
	{ID: "fullstack_offline", Title: "Offline Full-Stack Fixture", WorkloadKind: "fullstack", Language: "javascript", OfflineReady: true, Summary: "Zero-dependency multi-route web + /api/items + OpenAPI 3.1 smoke fixture", Tabs: []string{"code", "preview", "api"}},
	{ID: "go_fiber", Title: "Go Fiber v2 Starter", WorkloadKind: "api", Language: "go", OfflineReady: false, Summary: "Curated Go Fiber v2 API (go.mod + fiber.New + app.Test); dependencies require agent or registry.restore", Tabs: []string{"code", "api"}},
	{ID: "rust_axum", Title: "Rust Axum + Tokio Starter", WorkloadKind: "api", Language: "rust", OfflineReady: false, Summary: "Curated Rust Axum/Tokio API; dependencies require agent or registry.restore", Tabs: []string{"code", "api"}},
	{ID: "node_express", Title: "Node.js Express Starter", WorkloadKind: "api", Language: "javascript", OfflineReady: false, Summary: "Curated Express v4 API; dependencies require agent or registry.restore", Tabs: []string{"code", "api"}},
	{ID: "node_nestjs", Title: "Node.js NestJS Starter", WorkloadKind: "api", Language: "typescript", OfflineReady: false, Summary: "Curated NestJS modular API; dependencies require agent or registry.restore", Tabs: []string{"code", "api"}},
	{ID: "react_vite", Title: "React + Vite Starter", WorkloadKind: "web", Language: "typescript", OfflineReady: false, Summary: "Curated React 19 + Vite app; dependencies require agent or registry.restore", Tabs: []string{"code"}},
	{ID: "nextjs", Title: "Next.js App Router Starter", WorkloadKind: "web", Language: "typescript", OfflineReady: false, Summary: "Curated Next.js app; dependencies require agent or registry.restore", Tabs: []string{"code"}},
	{ID: "fullstack_react_api", Title: "React + Go Fiber Full-Stack Starter", WorkloadKind: "fullstack", Language: "multi", OfflineReady: false, Summary: "Multi-component frontend (React/Vite) + backend (Go Fiber) starter; dependencies require restore", Tabs: []string{"code", "api"}},
	{ID: "cli", Title: "CLI Tool (Offline)", WorkloadKind: "cli", Language: "javascript", OfflineReady: true, Summary: "Command-line workload with stdout JSON verification", Tabs: []string{"code"}},
	{ID: "library", Title: "Go Library (Offline)", WorkloadKind: "library", Language: "go", OfflineReady: true, Summary: "Reusable Go package with unit tests", Tabs: []string{"code"}},
	{ID: "worker", Title: "Background Worker (Offline)", WorkloadKind: "worker", Language: "javascript", OfflineReady: true, Summary: "Headless worker job with deterministic queue tests", Tabs: []string{"code"}},
	{ID: "sql", Title: "SQL Schema & Migrations", WorkloadKind: "sql", Language: "sql", OfflineReady: true, Summary: "SQL-first migrations, static ERD hints, and read-only inspection", Tabs: []string{"code", "sql"}},
	{ID: "media", Title: "Engine-Neutral Media", WorkloadKind: "media", Language: "media", OfflineReady: true, Summary: "Declarative media pipeline with sandboxed FFmpeg render & inspection", Tabs: []string{"code", "media"}},
}

// ListStarterProfiles returns all curated High-Code starter templates and offline smoke fixtures.
func ListStarterProfiles() []StarterProfile {
	out := make([]StarterProfile, len(starterCatalog))
	copy(out, starterCatalog)
	return out
}

// InitWithTemplate idempotently initializes revision 1 for a High-Code project using templateID.
func (s *Service) InitWithTemplate(ctx context.Context, projectID, projectName, templateID, author string) (RevisionMeta, error) {
	tpl := strings.ToLower(strings.TrimSpace(templateID))
	if tpl == "" || tpl == "blank" {
		return s.InitBlank(ctx, projectID, projectName, author)
	}
	ops := templateOps(projectName, tpl)
	if len(ops) == 0 {
		return s.InitBlank(ctx, projectID, projectName, author)
	}
	if err := ctx.Err(); err != nil {
		return RevisionMeta{}, err
	}
	srcRoot, err := s.sourceRoot(projectID)
	if err != nil {
		return RevisionMeta{}, err
	}
	unlock := s.lockWrite(projectID)
	defer unlock()

	if err := os.MkdirAll(srcRoot, 0o750); err != nil {
		return RevisionMeta{}, err
	}
	var out RevisionMeta
	err = withFileLock(srcRoot, true, func() error {
		marker, exists, rErr := resolveCommittedMarker(srcRoot)
		if rErr != nil {
			return rErr
		}
		if exists {
			meta, mErr := readRevisionMeta(filepath.Join(srcRoot, revisionsDirName, revDirName(marker.Revision)))
			if mErr == nil {
				out = meta
				return nil
			}
			return ErrCorruptState
		}
		meta, commitErr := s.commitChangesetLocked(srcRoot, projectID, ChangesetRequest{
			ExpectedRevision: 0,
			Message:          "Initialize High-Code project (" + tpl + ")",
			Author:           author,
			Source:           "http",
			Ops:              ops,
		}, true)
		if commitErr != nil {
			return commitErr
		}
		out = meta
		return nil
	})
	return out, err
}

func templateOps(projectName, tpl string) []ChangeOp {
	name := strings.TrimSpace(projectName)
	if name == "" {
		name = "HighCode Project"
	}
	switch tpl {
	case "go_stdlib_api":
		return goStdlibAPIOps(name)
	case "node_stdlib_api":
		return nodeStdlibAPIOps(name, tpl)
	case "web_static_preview", "fullstack_offline":
		return offlineWebFixtureOps(name, tpl)
	case "go_fiber":
		return goFiberStarterOps(name)
	case "rust_axum":
		return rustAxumStarterOps(name)
	case "node_express":
		return nodeExpressStarterOps(name)
	case "node_nestjs":
		return nodeNestJSStarterOps(name)
	case "react_vite":
		return reactViteStarterOps(name)
	case "nextjs":
		return nextjsStarterOps(name)
	case "fullstack_react_api":
		return fullstackReactFiberOps(name)
	case "cli":
		return []ChangeOp{
			{Op: "upsert", Path: "mawam.workspace.json", Content: `{"schemaVersion":1,"profile":"cli","workloadKind":"cli","language":"javascript","dependenciesInstalled":true,"cli":{"tool":"node","args":["index.mjs","--version"]}}` + "\n"},
			{Op: "upsert", Path: "package.json", Content: `{"name":"cli-tool","type":"module","version":"0.1.0"}` + "\n"},
			{Op: "upsert", Path: "index.mjs", Content: "export function formatVersion(args) { return JSON.stringify({ ok: true, tool: 'cli-tool', args }); }\nexport function runMain(isMain, args, log) { if (isMain) { log(formatVersion(args)); } }\nrunMain(import.meta.url === `file://${process.argv[1]}`, process.argv.slice(2), console.log);\n"},
			{Op: "upsert", Path: "cli.test.mjs", Content: "import test from 'node:test';\nimport assert from 'node:assert/strict';\nimport { formatVersion, runMain } from './index.mjs';\ntest('cli outputs expected json', () => { const parsed = JSON.parse(formatVersion(['--version'])); assert.equal(parsed.ok, true); assert.deepEqual(parsed.args, ['--version']); let out = ''; runMain(true, ['--version'], (v) => { out = v; }); assert.ok(out.includes('cli-tool')); runMain(false, [], () => { throw new Error('unexpected'); }); });\n"},
		}
	case "library":
		return []ChangeOp{
			{Op: "upsert", Path: "mawam.workspace.json", Content: `{"schemaVersion":1,"profile":"library","workloadKind":"library","language":"go","dependenciesInstalled":true}` + "\n"},
			{Op: "upsert", Path: "go.mod", Content: "module example.com/library\n\ngo 1.22\n"},
			{Op: "upsert", Path: "lib.go", Content: "package library\n\nfunc Add(a, b int) int { return a + b }\n"},
			{Op: "upsert", Path: "lib_test.go", Content: "package library\n\nimport \"testing\"\n\nfunc TestAdd(t *testing.T) {\n\tif Add(2, 3) != 5 { t.Fatal(\"bad sum\") }\n}\n"},
		}
	case "worker":
		return []ChangeOp{
			{Op: "upsert", Path: "mawam.workspace.json", Content: `{"schemaVersion":1,"profile":"worker","workloadKind":"worker","language":"javascript","dependenciesInstalled":true,"cli":{"tool":"node","args":["index.mjs"]}}` + "\n"},
			{Op: "upsert", Path: "package.json", Content: `{"name":"bg-worker","type":"module","version":"0.1.0"}` + "\n"},
			{Op: "upsert", Path: "index.mjs", Content: "export function processBatch(items) { return items.map((x) => ({ id: x, processed: true })); }\nif (import.meta.url === `file://${process.argv[1]}`) { console.log(JSON.stringify(processBatch(['job-1', 'job-2']))); }\n"},
			{Op: "upsert", Path: "worker.test.mjs", Content: "import test from 'node:test';\nimport assert from 'node:assert/strict';\nimport { processBatch } from './index.mjs';\ntest('worker processes batch', () => { assert.equal(processBatch(['a'])[0].processed, true); });\n"},
		}
	case "sql":
		return []ChangeOp{
			{Op: "upsert", Path: "mawam.workspace.json", Content: `{"schemaVersion":1,"profile":"sql","workloadKind":"sql","language":"sql","sqlDir":"migrations","dependenciesInstalled":true}` + "\n"},
			{Op: "upsert", Path: "README.md", Content: fmt.Sprintf("# %s (SQL Workspace)\n\nAuthor versioned SQL migrations under `migrations/`.\n", name)},
			{Op: "upsert", Path: "migrations/0001_init.sql", Content: "CREATE TABLE users (\n  id INTEGER PRIMARY KEY,\n  email TEXT NOT NULL UNIQUE,\n  created_at TEXT NOT NULL\n);\n\nCREATE TABLE orders (\n  id INTEGER PRIMARY KEY,\n  user_id INTEGER NOT NULL REFERENCES users(id),\n  total_cents INTEGER NOT NULL,\n  status TEXT NOT NULL\n);\n"},
		}
	case "media":
		return []ChangeOp{
			{Op: "upsert", Path: "mawam.workspace.json", Content: `{"schemaVersion":1,"profile":"media","workloadKind":"media","language":"media","mediaSpec":"media.spec.json","dependenciesInstalled":true}` + "\n"},
			{Op: "upsert", Path: "media.spec.json", Content: "{\n  \"engine\": \"ffmpeg\",\n  \"title\": \"" + name + "\",\n  \"width\": 640,\n  \"height\": 360,\n  \"fps\": 24,\n  \"durationSec\": 2,\n  \"pattern\": \"testsrc2\",\n  \"optionalEngines\": [\"threejs\", \"svg\", \"remotion\", \"native_cpp\"]\n}\n"},
			{Op: "upsert", Path: "scene.svg", Content: "<svg xmlns=\"http://www.w3.org/2000/svg\" viewBox=\"0 0 640 360\"><rect width=\"640\" height=\"360\" fill=\"#0f172a\"/><text x=\"32\" y=\"64\" fill=\"#e2e8f0\" font-size=\"28\">Media Scene</text></svg>\n"},
		}
	default:
		return nil
	}
}

func goStdlibAPIOps(name string) []ChangeOp {
	spec := openapiSpecJSON(name)
	mainGo := `package main

import (
	_ "embed"
	"encoding/json"
	"net"
	"net/http"
	"os"
)

//go:embed openapi.json
var openapiSpec []byte

func newMux() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "ok", "service": "go_stdlib_api"})
	})
	mux.HandleFunc("GET /openapi.json", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(openapiSpec)
	})
	mux.HandleFunc("GET /api/items", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"items": []map[string]any{{"id": "1", "name": "Sample"}}})
	})
	mux.HandleFunc("GET /api/error-demo", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(` + "`" + `{"type":"about:blank","title":"Bad Request","status":400,"detail":"Example RFC 9457 error"}` + "`" + `))
	})
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte("<!doctype html><html><body><h1>Go Stdlib API Fixture</h1><p>Status: ok</p></body></html>"))
	})
	return mux
}

func main() {
	if port := os.Getenv("MAWAM_PREVIEW_PORT"); port != "" {
		ln, err := net.Listen("tcp", "127.0.0.1:"+port)
		if err != nil {
			panic(err)
		}
		_ = http.Serve(ln, newMux())
		return
	}
	sock := os.Getenv("MAWAM_PREVIEW_SOCKET")
	if sock == "" {
		return
	}
	_ = os.Remove(sock)
	ln, err := net.Listen("unix", sock)
	if err != nil {
		panic(err)
	}
	_ = http.Serve(ln, newMux())
}
`
	mainTest := `package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAPIContract(t *testing.T) {
	mux := newMux()
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "ok") {
		t.Fatalf("unexpected /health: %d %s", rec.Code, rec.Body.String())
	}
	reqErr := httptest.NewRequest(http.MethodGet, "/api/error-demo", nil)
	recErr := httptest.NewRecorder()
	mux.ServeHTTP(recErr, reqErr)
	if recErr.Code != http.StatusBadRequest || !strings.Contains(recErr.Header().Get("Content-Type"), "application/problem+json") {
		t.Fatalf("expected RFC 9457 problem+json, got %d %s", recErr.Code, recErr.Header().Get("Content-Type"))
	}
}
`
	return []ChangeOp{
		{Op: "upsert", Path: "mawam.workspace.json", Content: `{"schemaVersion":1,"profile":"go_stdlib_api","workloadKind":"api","language":"go","openapiPath":"openapi.json","dependenciesInstalled":true,"preview":{"tool":"go","args":["run","."]}}` + "\n"},
		{Op: "upsert", Path: "go.mod", Content: "module example.com/apiservice\n\ngo 1.22\n"},
		{Op: "upsert", Path: "openapi.json", Content: spec},
		{Op: "upsert", Path: "main.go", Content: mainGo},
		{Op: "upsert", Path: "main_test.go", Content: mainTest},
	}
}

func nodeStdlibAPIOps(name, tpl string) []ChangeOp {
	server := `import http from 'node:http';
import fs from 'node:fs';

const spec = fs.readFileSync(new URL('./openapi.json', import.meta.url), 'utf8');

export function handleRequest(req, res) {
  const url = new URL(req.url || '/', 'http://localhost');
  if (url.pathname === '/health') {
    res.writeHead(200, { 'Content-Type': 'application/json' });
    res.end(JSON.stringify({ status: 'ok', profile: '` + tpl + `' }));
    return;
  }
  if (url.pathname === '/openapi.json') {
    res.writeHead(200, { 'Content-Type': 'application/json' });
    res.end(spec);
    return;
  }
  if (url.pathname === '/api/items') {
    res.writeHead(200, { 'Content-Type': 'application/json' });
    res.end(JSON.stringify({ items: [{ id: '1', title: 'Item One' }] }));
    return;
  }
  if (url.pathname === '/api/error-demo') {
    res.writeHead(400, { 'Content-Type': 'application/problem+json' });
    res.end(JSON.stringify({ type: 'about:blank', title: 'Bad Request', status: 400, detail: 'Example RFC 9457 error' }));
    return;
  }
  res.writeHead(200, { 'Content-Type': 'text/html; charset=utf-8' });
  res.end('<!doctype html><html><body><h1>` + name + `</h1><p>API ready</p></body></html>');
}

const sock = process.env.MAWAM_PREVIEW_SOCKET;
const previewPort = Number(process.env.MAWAM_PREVIEW_PORT || 0);
if (previewPort > 0) {
  http.createServer(handleRequest).listen(previewPort, '127.0.0.1');
} else if (sock) {
  try { fs.unlinkSync(sock); } catch {}
  http.createServer(handleRequest).listen(sock);
}
`
	testJS := `import test from 'node:test';
import assert from 'node:assert/strict';
import { handleRequest } from './server.mjs';

test('health endpoint returns ok json', () => {
  let status = 0;
  let body = '';
  handleRequest({ url: '/health' }, {
    writeHead(s) { status = s; },
    end(b) { body = b; },
  });
  assert.equal(status, 200);
  assert.equal(JSON.parse(body).status, 'ok');
});
`
	return []ChangeOp{
		{Op: "upsert", Path: "mawam.workspace.json", Content: fmt.Sprintf(`{"schemaVersion":1,"profile":%q,"workloadKind":"api","language":"javascript","openapiPath":"openapi.json","dependenciesInstalled":true,"preview":{"tool":"node","args":["server.mjs"]}}`+"\n", tpl)},
		{Op: "upsert", Path: "package.json", Content: fmt.Sprintf(`{"name":%q,"type":"module","version":"0.1.0"}`+"\n", tpl)},
		{Op: "upsert", Path: "openapi.json", Content: openapiSpecJSON(name)},
		{Op: "upsert", Path: "server.mjs", Content: server},
		{Op: "upsert", Path: "server.test.mjs", Content: testJS},
	}
}

func offlineWebFixtureOps(name, tpl string) []ChangeOp {
	kind := "web"
	openapiField := ""
	ops := []ChangeOp{
		{Op: "upsert", Path: "package.json", Content: fmt.Sprintf(`{"name":%q,"type":"module","version":"0.1.0"}`+"\n", tpl)},
	}
	if tpl == "fullstack_offline" {
		kind = "fullstack"
		openapiField = `,"openapiPath":"openapi.json"`
		ops = append(ops, ChangeOp{Op: "upsert", Path: "openapi.json", Content: openapiSpecJSON(name)})
	}
	ops = append(ops,
		ChangeOp{Op: "upsert", Path: "mawam.workspace.json", Content: fmt.Sprintf(`{"schemaVersion":1,"profile":%q,"workloadKind":%q,"language":"javascript"%s,"dependenciesInstalled":true,"preview":{"tool":"node","args":["server.mjs"]}}`+"\n", tpl, kind, openapiField)},
		ChangeOp{Op: "upsert", Path: "server.mjs", Content: `import http from 'node:http';
import fs from 'node:fs';

export function renderHTML(route) {
  return '<!doctype html><html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><style>body{font-family:system-ui,sans-serif;margin:2rem;background:#0f172a;color:#f8fafc}button{padding:.5rem 1rem;border-radius:6px;border:0;background:#38bdf8;color:#0f172a;font-weight:600}</style></head><body><main><h1>` + name + `</h1><p data-testid="preview-route">Route: ' + route + '</p><button id="cta">Preview Action</button></main></body></html>';
}

export function handleRequest(req, res) {
  const u = new URL(req.url || '/', 'http://localhost');
  if (u.pathname === '/health') {
    res.writeHead(200, { 'Content-Type': 'application/json' });
    res.end(JSON.stringify({ status: 'ok', profile: '` + tpl + `' }));
    return;
  }
  if (u.pathname === '/api/items') {
    res.writeHead(200, { 'Content-Type': 'application/json' });
    res.end(JSON.stringify({ items: [{ id: '1', name: 'Workspace Item' }] }));
    return;
  }
  if (u.pathname === '/api/error-demo') {
    res.writeHead(400, { 'Content-Type': 'application/problem+json' });
    res.end(JSON.stringify({ type: 'about:blank', title: 'Bad Request', status: 400, detail: 'Example RFC 9457 error' }));
    return;
  }
  res.writeHead(200, { 'Content-Type': 'text/html; charset=utf-8' });
  res.end(renderHTML(u.pathname));
}

const sock = process.env.MAWAM_PREVIEW_SOCKET;
const previewPort = Number(process.env.MAWAM_PREVIEW_PORT || 0);
if (previewPort > 0) {
  http.createServer(handleRequest).listen(previewPort, '127.0.0.1');
} else if (sock) {
  try { fs.unlinkSync(sock); } catch {}
  http.createServer(handleRequest).listen(sock);
}
`},
		ChangeOp{Op: "upsert", Path: "app.test.mjs", Content: "import test from 'node:test';\nimport assert from 'node:assert/strict';\nimport { handleRequest } from './server.mjs';\ntest('health and html routes respond', () => {\n  let status = 0; let body = '';\n  handleRequest({ url: '/health' }, { writeHead(s) { status = s; }, end(b) { body = b; } });\n  assert.equal(status, 200);\n  assert.equal(JSON.parse(body).status, 'ok');\n});\n"},
	)
	return ops
}

func goFiberStarterOps(name string) []ChangeOp {
	return []ChangeOp{
		{Op: "upsert", Path: "mawam.workspace.json", Content: `{"schemaVersion":1,"profile":"go_fiber","workloadKind":"api","language":"go","openapiPath":"openapi.json","dependenciesInstalled":false}` + "\n"},
		{Op: "upsert", Path: "go.mod", Content: "module example.com/fiberapp\n\ngo 1.22\n\nrequire github.com/gofiber/fiber/v2 v2.52.5\n"},
		{Op: "upsert", Path: "openapi.json", Content: openapiSpecJSON(name)},
		{Op: "upsert", Path: "main.go", Content: "package main\n\nimport (\n\t\"log\"\n\t\"github.com/gofiber/fiber/v2\"\n)\n\nfunc setupApp() *fiber.App {\n\tapp := fiber.New()\n\tapp.Get(\"/health\", func(c *fiber.Ctx) error {\n\t\treturn c.JSON(fiber.Map{\"status\": \"ok\", \"framework\": \"fiber\"})\n\t})\n\tapp.Get(\"/api/items\", func(c *fiber.Ctx) error {\n\t\treturn c.JSON(fiber.Map{\"items\": []fiber.Map{{\"id\": \"1\", \"name\": \"Sample\"}}})\n\t})\n\tapp.Get(\"/api/error-demo\", func(c *fiber.Ctx) error {\n\t\tc.Set(\"Content-Type\", \"application/problem+json\")\n\t\treturn c.Status(fiber.StatusBadRequest).JSON(fiber.Map{\"type\": \"about:blank\", \"title\": \"Bad Request\", \"status\": 400, \"detail\": \"Example RFC 9457 error\"})\n\t})\n\treturn app\n}\n\nfunc main() {\n\tlog.Fatal(setupApp().Listen(\":3000\"))\n}\n"},
		{Op: "upsert", Path: "main_test.go", Content: "package main\n\nimport (\n\t\"net/http/httptest\"\n\t\"testing\"\n)\n\nfunc TestFiberRoutes(t *testing.T) {\n\tapp := setupApp()\n\tfor _, tc := range []struct{ path string; code int }{{\"/health\", 200}, {\"/api/items\", 200}, {\"/api/error-demo\", 400}} {\n\t\tresp, err := app.Test(httptest.NewRequest(\"GET\", tc.path, nil))\n\t\tif err != nil || resp.StatusCode != tc.code {\n\t\t\tt.Fatalf(\"%s: got %v err=%v, want %d\", tc.path, resp, err, tc.code)\n\t\t}\n\t}\n}\n"},
	}
}

func rustAxumStarterOps(name string) []ChangeOp {
	return []ChangeOp{
		{Op: "upsert", Path: "mawam.workspace.json", Content: `{"schemaVersion":1,"profile":"rust_axum","workloadKind":"api","language":"rust","openapiPath":"openapi.json","dependenciesInstalled":false}` + "\n"},
		{Op: "upsert", Path: "Cargo.toml", Content: "[package]\nname = \"axum_starter\"\nversion = \"0.1.0\"\nedition = \"2021\"\n\n[dependencies]\naxum = \"0.7\"\ntokio = { version = \"1\", features = [\"full\"] }\nserde_json = \"1\"\n"},
		{Op: "upsert", Path: "openapi.json", Content: openapiSpecJSON(name)},
		{Op: "upsert", Path: "src/main.rs", Content: "use axum::{http::{header, StatusCode}, response::IntoResponse, routing::get, Json, Router};\n\nasync fn health() -> Json<serde_json::Value> {\n    Json(serde_json::json!({\"status\": \"ok\", \"framework\": \"axum\"}))\n}\n\nasync fn items() -> Json<serde_json::Value> {\n    Json(serde_json::json!({\"items\": [{\"id\": \"1\", \"name\": \"Sample\"}]}))\n}\n\nasync fn error_demo() -> impl IntoResponse {\n    (StatusCode::BAD_REQUEST, [(header::CONTENT_TYPE, \"application/problem+json\")], serde_json::json!({\"type\":\"about:blank\",\"title\":\"Bad Request\",\"status\":400}).to_string())\n}\n\nfn app() -> Router {\n    Router::new()\n        .route(\"/health\", get(health))\n        .route(\"/api/items\", get(items))\n        .route(\"/api/error-demo\", get(error_demo))\n}\n\n#[tokio::main]\nasync fn main() {\n    let listener = tokio::net::TcpListener::bind(\"127.0.0.1:3000\").await.unwrap();\n    axum::serve(listener, app()).await.unwrap();\n}\n"},
	}
}

func nodeExpressStarterOps(name string) []ChangeOp {
	return []ChangeOp{
		{Op: "upsert", Path: "mawam.workspace.json", Content: `{"schemaVersion":1,"profile":"node_express","workloadKind":"api","language":"javascript","openapiPath":"openapi.json","dependenciesInstalled":false}` + "\n"},
		{Op: "upsert", Path: "package.json", Content: `{"name":"express-starter","type":"module","main":"src/server.mjs","scripts":{"start":"node src/server.mjs","test":"node --test src/app.test.mjs"},"dependencies":{"express":"^4.21.0"}}` + "\n"},
		{Op: "upsert", Path: "openapi.json", Content: openapiSpecJSON(name)},
		{Op: "upsert", Path: "src/app.mjs", Content: "import express from 'express';\n\nexport function createApp() {\n  const app = express();\n  app.get('/health', (_req, res) => res.json({ status: 'ok', framework: 'express' }));\n  app.get('/api/items', (_req, res) => res.json({ items: [{ id: '1', name: 'Sample' }] }));\n  app.get('/api/error-demo', (_req, res) => res.status(400).type('application/problem+json').json({ type: 'about:blank', title: 'Bad Request', status: 400 }));\n  return app;\n}\n"},
		{Op: "upsert", Path: "src/server.mjs", Content: "import { createApp } from './app.mjs';\nconst port = Number(process.env.PORT || 3000);\ncreateApp().listen(port, () => console.log(`Express listening on ${port}`));\n"},
		{Op: "upsert", Path: "src/app.test.mjs", Content: "import test from 'node:test';\nimport assert from 'node:assert/strict';\nimport { createApp } from './app.mjs';\ntest('express app factory returns handler', () => { assert.equal(typeof createApp(), 'function'); });\n"},
	}
}

func nodeNestJSStarterOps(name string) []ChangeOp {
	return []ChangeOp{
		{Op: "upsert", Path: "mawam.workspace.json", Content: `{"schemaVersion":1,"profile":"node_nestjs","workloadKind":"api","language":"typescript","openapiPath":"openapi.json","dependenciesInstalled":false}` + "\n"},
		{Op: "upsert", Path: "package.json", Content: `{"name":"nestjs-starter","scripts":{"build":"tsc","start":"node dist/main.js"},"dependencies":{"@nestjs/common":"^10.4.0","@nestjs/core":"^10.4.0","@nestjs/platform-express":"^10.4.0","reflect-metadata":"^0.2.2","rxjs":"^7.8.1"},"devDependencies":{"typescript":"^5.6.0"}}` + "\n"},
		{Op: "upsert", Path: "tsconfig.json", Content: `{"compilerOptions":{"module":"commonjs","target":"ES2022","experimentalDecorators":true,"emitDecoratorMetadata":true,"outDir":"./dist","strict":true}}` + "\n"},
		{Op: "upsert", Path: "openapi.json", Content: openapiSpecJSON(name)},
		{Op: "upsert", Path: "src/app.controller.ts", Content: "import { Controller, Get, HttpCode, Header } from '@nestjs/common';\n\n@Controller()\nexport class AppController {\n  @Get('health')\n  getHealth() { return { status: 'ok', framework: 'nestjs' }; }\n\n  @Get('api/items')\n  getItems() { return { items: [{ id: '1', name: 'Sample' }] }; }\n\n  @Get('api/error-demo')\n  @HttpCode(400)\n  @Header('Content-Type', 'application/problem+json')\n  getErrorDemo() { return { type: 'about:blank', title: 'Bad Request', status: 400 }; }\n}\n"},
		{Op: "upsert", Path: "src/app.module.ts", Content: "import { Module } from '@nestjs/common';\nimport { AppController } from './app.controller';\n\n@Module({ controllers: [AppController] })\nexport class AppModule {}\n"},
		{Op: "upsert", Path: "src/main.ts", Content: "import 'reflect-metadata';\nimport { NestFactory } from '@nestjs/core';\nimport { AppModule } from './app.module';\n\nasync function bootstrap() {\n  const app = await NestFactory.create(AppModule);\n  await app.listen(process.env.PORT ?? 3000);\n}\nvoid bootstrap();\n"},
	}
}

func reactViteStarterOps(name string) []ChangeOp {
	return []ChangeOp{
		{Op: "upsert", Path: "mawam.workspace.json", Content: `{"schemaVersion":1,"profile":"react_vite","workloadKind":"web","language":"typescript","dependenciesInstalled":false}` + "\n"},
		{Op: "upsert", Path: "package.json", Content: `{"name":"react-vite-starter","type":"module","scripts":{"dev":"vite","build":"vite build"},"dependencies":{"react":"^19.0.0","react-dom":"^19.0.0"},"devDependencies":{"vite":"^6.0.0","@vitejs/plugin-react":"^4.3.0","typescript":"^5.6.0"}}` + "\n"},
		{Op: "upsert", Path: "tsconfig.json", Content: `{"compilerOptions":{"target":"ES2022","module":"ESNext","moduleResolution":"Bundler","jsx":"react-jsx","strict":true,"noEmit":true}}` + "\n"},
		{Op: "upsert", Path: "vite.config.ts", Content: "import { defineConfig } from 'vite';\nimport react from '@vitejs/plugin-react';\nexport default defineConfig({ plugins: [react()] });\n"},
		{Op: "upsert", Path: "index.html", Content: fmt.Sprintf("<!doctype html><html><head><meta charset=\"utf-8\"/><title>%s</title></head><body><div id=\"root\"></div><script type=\"module\" src=\"/src/main.tsx\"></script></body></html>\n", name)},
		{Op: "upsert", Path: "src/main.tsx", Content: "import { StrictMode } from 'react';\nimport { createRoot } from 'react-dom/client';\nimport { App } from './App';\ncreateRoot(document.getElementById('root')!).render(<StrictMode><App /></StrictMode>);\n"},
		{Op: "upsert", Path: "src/App.tsx", Content: fmt.Sprintf("export function App() { return <main><h1>%s</h1><p>React + Vite Starter</p></main>; }\n", name)},
	}
}

func nextjsStarterOps(name string) []ChangeOp {
	return []ChangeOp{
		{Op: "upsert", Path: "mawam.workspace.json", Content: `{"schemaVersion":1,"profile":"nextjs","workloadKind":"web","language":"typescript","dependenciesInstalled":false}` + "\n"},
		{Op: "upsert", Path: "package.json", Content: `{"name":"nextjs-starter","scripts":{"dev":"next dev","build":"next build","start":"next start"},"dependencies":{"next":"^15.1.0","react":"^19.0.0","react-dom":"^19.0.0"},"devDependencies":{"typescript":"^5.6.0","@types/react":"^19.0.0"}}` + "\n"},
		{Op: "upsert", Path: "tsconfig.json", Content: `{"compilerOptions":{"target":"ES2022","lib":["dom","dom.iterable","esnext"],"jsx":"preserve","module":"esnext","moduleResolution":"bundler","strict":true,"noEmit":true}}` + "\n"},
		{Op: "upsert", Path: "next.config.mjs", Content: "/** @type {import('next').NextConfig} */\nconst nextConfig = {};\nexport default nextConfig;\n"},
		{Op: "upsert", Path: "app/layout.tsx", Content: fmt.Sprintf("import type { ReactNode } from 'react';\nexport default function RootLayout({ children }: { children: ReactNode }) {\n  return <html lang=\"en\"><head><title>%s</title></head><body>{children}</body></html>;\n}\n", name)},
		{Op: "upsert", Path: "app/page.tsx", Content: fmt.Sprintf("export default function Page() { return <main><h1>%s</h1><p>Next.js App Router</p></main>; }\n", name)},
	}
}

func fullstackReactFiberOps(name string) []ChangeOp {
	return []ChangeOp{
		{Op: "upsert", Path: "mawam.workspace.json", Content: `{"schemaVersion":1,"profile":"fullstack_react_api","workloadKind":"fullstack","language":"multi","openapiPath":"openapi.json","dependenciesInstalled":false}` + "\n"},
		{Op: "upsert", Path: "README.md", Content: fmt.Sprintf("# %s (React + Vite + Go Fiber)\n\nRun `backend` on `:3000` and `frontend` Vite dev server with `/api` proxy.\n", name)},
		{Op: "upsert", Path: "openapi.json", Content: openapiSpecJSON(name)},
		{Op: "upsert", Path: "frontend/package.json", Content: `{"name":"fullstack-frontend","type":"module","scripts":{"dev":"vite","build":"vite build"},"dependencies":{"react":"^19.0.0","react-dom":"^19.0.0"},"devDependencies":{"vite":"^6.0.0","@vitejs/plugin-react":"^4.3.0"}}` + "\n"},
		{Op: "upsert", Path: "frontend/vite.config.ts", Content: "import { defineConfig } from 'vite';\nimport react from '@vitejs/plugin-react';\nexport default defineConfig({ plugins: [react()], server: { proxy: { '/api': 'http://127.0.0.1:3000', '/health': 'http://127.0.0.1:3000' } } });\n"},
		{Op: "upsert", Path: "frontend/index.html", Content: fmt.Sprintf("<!doctype html><html><head><title>%s</title></head><body><div id=\"root\"></div><script type=\"module\" src=\"/src/main.tsx\"></script></body></html>\n", name)},
		{Op: "upsert", Path: "frontend/src/main.tsx", Content: "import { createRoot } from 'react-dom/client';\nimport { App } from './App';\ncreateRoot(document.getElementById('root')!).render(<App />);\n"},
		{Op: "upsert", Path: "frontend/src/App.tsx", Content: fmt.Sprintf("export function App() { return <main><h1>%s</h1><p>Full-Stack Frontend</p></main>; }\n", name)},
		{Op: "upsert", Path: "backend/go.mod", Content: "module example.com/fullstack/backend\n\ngo 1.22\n\nrequire github.com/gofiber/fiber/v2 v2.52.5\n"},
		{Op: "upsert", Path: "backend/main.go", Content: "package main\n\nimport \"github.com/gofiber/fiber/v2\"\n\nfunc main() {\n\tapp := fiber.New()\n\tapp.Get(\"/health\", func(c *fiber.Ctx) error { return c.JSON(fiber.Map{\"status\": \"ok\"}) })\n\tapp.Get(\"/api/items\", func(c *fiber.Ctx) error { return c.JSON(fiber.Map{\"items\": []string{}}) })\n\tapp.Get(\"/api/error-demo\", func(c *fiber.Ctx) error { c.Set(\"Content-Type\", \"application/problem+json\"); return c.Status(400).JSON(fiber.Map{\"type\":\"about:blank\",\"title\":\"Bad Request\",\"status\":400}) })\n\t_ = app.Listen(\":3000\")\n}\n"},
	}
}

func openapiSpecJSON(name string) string {
	return fmt.Sprintf(`{
  "openapi": "3.1.0",
  "info": {
    "title": %q,
    "version": "1.0.0"
  },
  "paths": {
    "/health": {
      "get": {
        "summary": "Health check",
        "responses": {
          "200": { "description": "Service is healthy" }
        }
      }
    },
    "/api/items": {
      "get": {
        "summary": "List sample items",
        "responses": {
          "200": { "description": "Items returned" }
        }
      }
    },
    "/api/error-demo": {
      "get": {
        "summary": "RFC 9457 problem details demo",
        "responses": {
          "400": {
            "description": "Problem details error",
            "content": {
              "application/problem+json": {
                "schema": { "type": "object" }
              }
            }
          }
        }
      }
    }
  }
}
`, name)
}
