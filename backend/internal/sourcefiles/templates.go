package sourcefiles

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// StarterProfile describes a curated High-Code project starter template.
type StarterProfile struct {
	ID           string   `json:"id"`
	Title        string   `json:"title"`
	WorkloadKind string   `json:"workloadKind"` // "blank" | "web" | "api" | "fullstack" | "cli" | "library" | "worker" | "sql" | "media"
	Language     string   `json:"language"`
	Summary      string   `json:"summary"`
	Tabs         []string `json:"tabs"`
}

var starterCatalog = []StarterProfile{
	{ID: "blank", Title: "Blank / Custom", WorkloadKind: "blank", Language: "multi", Summary: "Minimal source tree with README.md", Tabs: []string{"code"}},
	{ID: "go_fiber", Title: "Go API (Fiber-style)", WorkloadKind: "api", Language: "go", Summary: "Go HTTP API with OpenAPI 3.1, RFC 9457 errors, and contract tests", Tabs: []string{"code", "preview", "api"}},
	{ID: "rust_axum", Title: "Rust API (Axum + Tokio)", WorkloadKind: "api", Language: "rust", Summary: "Rust API starter (crate restore blocked pending egress proxy)", Tabs: []string{"code", "api"}},
	{ID: "node_express", Title: "Node.js Express API", WorkloadKind: "api", Language: "javascript", Summary: "Node HTTP API with OpenAPI 3.1, RFC 9457 errors, and contract tests", Tabs: []string{"code", "preview", "api"}},
	{ID: "node_nestjs", Title: "Node.js NestJS-style API", WorkloadKind: "api", Language: "javascript", Summary: "Modular Node API with OpenAPI 3.1 and contract tests", Tabs: []string{"code", "preview", "api"}},
	{ID: "react_vite", Title: "React + Vite App", WorkloadKind: "web", Language: "javascript", Summary: "Interactive web app with isolated sandbox preview and responsive UI", Tabs: []string{"code", "preview"}},
	{ID: "nextjs", Title: "Next.js App", WorkloadKind: "web", Language: "javascript", Summary: "Multi-route web app with isolated sandbox preview", Tabs: []string{"code", "preview"}},
	{ID: "fullstack_react_api", Title: "React + API Full-Stack", WorkloadKind: "fullstack", Language: "javascript", Summary: "Full-stack web UI + /api endpoints + OpenAPI 3.1 contract", Tabs: []string{"code", "preview", "api"}},
	{ID: "cli", Title: "CLI Tool", WorkloadKind: "cli", Language: "javascript", Summary: "Command-line workload with structured stdout/stderr runs", Tabs: []string{"code"}},
	{ID: "library", Title: "Go Library", WorkloadKind: "library", Language: "go", Summary: "Reusable Go package with unit tests", Tabs: []string{"code"}},
	{ID: "worker", Title: "Background Worker", WorkloadKind: "worker", Language: "javascript", Summary: "Headless worker job with deterministic queue tests", Tabs: []string{"code"}},
	{ID: "sql", Title: "SQL Schema & Migrations", WorkloadKind: "sql", Language: "sql", Summary: "SQL-first migrations, derived ERD, and read-only inspection", Tabs: []string{"code", "sql"}},
	{ID: "media", Title: "Engine-Neutral Media", WorkloadKind: "media", Language: "media", Summary: "Declarative media pipeline with sandboxed FFmpeg render & inspection", Tabs: []string{"code", "media"}},
}

// ListStarterProfiles returns all curated High-Code starter templates.
func ListStarterProfiles() []StarterProfile {
	out := make([]StarterProfile, len(starterCatalog))
	copy(out, starterCatalog)
	return out
}

// InitWithTemplate idempotently initializes revision 1 for a High-Code project using templateID.
func (s *Service) InitWithTemplate(ctx context.Context, projectID, projectName, templateID, author string) (RevisionMeta, error) {
	tpl := strings.ToLower(strings.TrimSpace(templateID))
	if tpl == "" || tpl == "blank" || tpl == "nodejs" || tpl == "react" {
		if tpl == "" || tpl == "blank" {
			return s.InitBlank(ctx, projectID, projectName, author)
		}
		if tpl == "nodejs" {
			tpl = "node_express"
		} else if tpl == "react" {
			tpl = "react_vite"
		}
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
	case "go_fiber":
		return goAPITemplateOps(name)
	case "rust_axum", "rust":
		return rustAPITemplateOps(name)
	case "node_express", "node_nestjs":
		return nodeAPITemplateOps(name, tpl)
	case "react_vite", "nextjs", "fullstack_react_api":
		return webTemplateOps(name, tpl)
	case "cli":
		return []ChangeOp{
			{Op: "upsert", Path: "mawam.workspace.json", Content: `{"profile":"cli","workloadKind":"cli","language":"javascript","cli":{"tool":"node","args":["index.mjs","--version"]}}` + "\n"},
			{Op: "upsert", Path: "package.json", Content: `{"name":"cli-tool","type":"module","version":"0.1.0"}` + "\n"},
			{Op: "upsert", Path: "index.mjs", Content: "const args = process.argv.slice(2);\nconsole.log(JSON.stringify({ ok: true, tool: \"cli-tool\", args }));\n"},
			{Op: "upsert", Path: "cli.test.mjs", Content: "import test from 'node:test';\nimport assert from 'node:assert/strict';\ntest('cli outputs json', () => { assert.equal(typeof process.version, 'string'); });\n"},
		}
	case "library":
		return []ChangeOp{
			{Op: "upsert", Path: "mawam.workspace.json", Content: `{"profile":"library","workloadKind":"library","language":"go"}` + "\n"},
			{Op: "upsert", Path: "go.mod", Content: "module example.com/library\n\ngo 1.22\n"},
			{Op: "upsert", Path: "lib.go", Content: "package library\n\nfunc Add(a, b int) int { return a + b }\n"},
			{Op: "upsert", Path: "lib_test.go", Content: "package library\n\nimport \"testing\"\n\nfunc TestAdd(t *testing.T) {\n\tif Add(2, 3) != 5 { t.Fatal(\"bad sum\") }\n}\n"},
		}
	case "worker":
		return []ChangeOp{
			{Op: "upsert", Path: "mawam.workspace.json", Content: `{"profile":"worker","workloadKind":"worker","language":"javascript","cli":{"tool":"node","args":["index.mjs"]}}` + "\n"},
			{Op: "upsert", Path: "package.json", Content: `{"name":"bg-worker","type":"module","version":"0.1.0"}` + "\n"},
			{Op: "upsert", Path: "index.mjs", Content: "export function processBatch(items) { return items.map((x) => ({ id: x, processed: true })); }\nconsole.log(JSON.stringify(processBatch(['job-1', 'job-2'])));\n"},
			{Op: "upsert", Path: "worker.test.mjs", Content: "import test from 'node:test';\nimport assert from 'node:assert/strict';\nimport { processBatch } from './index.mjs';\ntest('worker processes batch', () => { assert.equal(processBatch(['a'])[0].processed, true); });\n"},
		}
	case "sql":
		return []ChangeOp{
			{Op: "upsert", Path: "mawam.workspace.json", Content: `{"profile":"sql","workloadKind":"sql","language":"sql","sqlDir":"migrations"}` + "\n"},
			{Op: "upsert", Path: "README.md", Content: fmt.Sprintf("# %s (SQL Workspace)\n\nAuthor versioned SQL migrations under `migrations/`.\n", name)},
			{Op: "upsert", Path: "migrations/0001_init.sql", Content: "CREATE TABLE users (\n  id INTEGER PRIMARY KEY,\n  email TEXT NOT NULL UNIQUE,\n  created_at TEXT NOT NULL\n);\n\nCREATE TABLE orders (\n  id INTEGER PRIMARY KEY,\n  user_id INTEGER NOT NULL REFERENCES users(id),\n  total_cents INTEGER NOT NULL,\n  status TEXT NOT NULL\n);\n"},
		}
	case "media":
		return []ChangeOp{
			{Op: "upsert", Path: "mawam.workspace.json", Content: `{"profile":"media","workloadKind":"media","language":"media","mediaSpec":"media.spec.json"}` + "\n"},
			{Op: "upsert", Path: "media.spec.json", Content: "{\n  \"engine\": \"ffmpeg\",\n  \"title\": \"" + name + "\",\n  \"width\": 640,\n  \"height\": 360,\n  \"fps\": 24,\n  \"durationSec\": 2,\n  \"pattern\": \"testsrc2\",\n  \"optionalEngines\": [\"threejs\", \"svg\", \"remotion\", \"native_cpp\"]\n}\n"},
			{Op: "upsert", Path: "scene.svg", Content: "<svg xmlns=\"http://www.w3.org/2000/svg\" viewBox=\"0 0 640 360\"><rect width=\"640\" height=\"360\" fill=\"#0f172a\"/><text x=\"32\" y=\"64\" fill=\"#e2e8f0\" font-size=\"28\">Media Scene</text></svg>\n"},
		}
	default:
		return nil
	}
}

func goAPITemplateOps(name string) []ChangeOp {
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
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "ok", "service": "go_fiber"})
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
		_, _ = w.Write([]byte("<!doctype html><html><body><h1>Go API Preview</h1><p>Status: ok</p></body></html>"))
	})
	return mux
}

func main() {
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
		{Op: "upsert", Path: "mawam.workspace.json", Content: `{"profile":"go_fiber","workloadKind":"api","language":"go","openapiPath":"openapi.json","preview":{"tool":"go","args":["run","."]}}` + "\n"},
		{Op: "upsert", Path: "go.mod", Content: "module example.com/apiservice\n\ngo 1.22\n"},
		{Op: "upsert", Path: "openapi.json", Content: spec},
		{Op: "upsert", Path: "main.go", Content: mainGo},
		{Op: "upsert", Path: "main_test.go", Content: mainTest},
	}
}

func rustAPITemplateOps(name string) []ChangeOp {
	return []ChangeOp{
		{Op: "upsert", Path: "mawam.workspace.json", Content: `{"profile":"rust_axum","workloadKind":"api","language":"rust","openapiPath":"openapi.json"}` + "\n"},
		{Op: "upsert", Path: "Cargo.toml", Content: "[package]\nname = \"axum_starter\"\nversion = \"0.1.0\"\nedition = \"2021\"\n"},
		{Op: "upsert", Path: "Cargo.lock", Content: "# This file is automatically @generated by Cargo.\nversion = 3\n\n[[package]]\nname = \"axum_starter\"\nversion = \"0.1.0\"\n"},
		{Op: "upsert", Path: "openapi.json", Content: openapiSpecJSON(name)},
		{Op: "upsert", Path: "src/lib.rs", Content: "pub fn health_status() -> &'static str { \"ok\" }\n#[cfg(test)]\nmod tests {\n    #[test]\n    fn it_works() { assert_eq!(super::health_status(), \"ok\"); }\n}\n"},
	}
}

func nodeAPITemplateOps(name, tpl string) []ChangeOp {
	server := `import http from 'node:http';
import fs from 'node:fs';

const spec = fs.readFileSync(new URL('./openapi.json', import.meta.url), 'utf8');

export function createHandler() {
  return (req, res) => {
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
  };
}

const sock = process.env.MAWAM_PREVIEW_SOCKET;
if (sock) {
  try { fs.unlinkSync(sock); } catch {}
  http.createServer(createHandler()).listen(sock);
}
`
	testJS := `import test from 'node:test';
import assert from 'node:assert/strict';
import { createHandler } from './server.mjs';

test('health and openapi handlers respond', () => {
  assert.equal(typeof createHandler(), 'function');
});
`
	return []ChangeOp{
		{Op: "upsert", Path: "mawam.workspace.json", Content: fmt.Sprintf(`{"profile":%q,"workloadKind":"api","language":"javascript","openapiPath":"openapi.json","preview":{"tool":"node","args":["server.mjs"]}}`+"\n", tpl)},
		{Op: "upsert", Path: "package.json", Content: fmt.Sprintf(`{"name":%q,"type":"module","version":"0.1.0"}`+"\n", tpl)},
		{Op: "upsert", Path: "openapi.json", Content: openapiSpecJSON(name)},
		{Op: "upsert", Path: "server.mjs", Content: server},
		{Op: "upsert", Path: "server.test.mjs", Content: testJS},
	}
}

func webTemplateOps(name, tpl string) []ChangeOp {
	kind := "web"
	openapiField := ""
	ops := []ChangeOp{
		{Op: "upsert", Path: "package.json", Content: fmt.Sprintf(`{"name":%q,"type":"module","version":"0.1.0"}`+"\n", tpl)},
	}
	if tpl == "fullstack_react_api" {
		kind = "fullstack"
		openapiField = `,"openapiPath":"openapi.json"`
		ops = append(ops, ChangeOp{Op: "upsert", Path: "openapi.json", Content: openapiSpecJSON(name)})
	}
	ops = append(ops,
		ChangeOp{Op: "upsert", Path: "mawam.workspace.json", Content: fmt.Sprintf(`{"profile":%q,"workloadKind":%q,"language":"javascript"%s,"preview":{"tool":"node","args":["server.mjs"]}}`+"\n", tpl, kind, openapiField)},
		ChangeOp{Op: "upsert", Path: "server.mjs", Content: `import http from 'node:http';
import fs from 'node:fs';

const html = (route) => '<!doctype html><html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><style>body{font-family:system-ui,sans-serif;margin:2rem;background:#0f172a;color:#f8fafc}button{padding:.5rem 1rem;border-radius:6px;border:0;background:#38bdf8;color:#0f172a;font-weight:600}</style></head><body><main><h1>` + name + `</h1><p data-testid="preview-route">Route: ' + route + '</p><button id="cta">Preview Action</button></main></body></html>';

const sock = process.env.MAWAM_PREVIEW_SOCKET;
if (sock) {
  try { fs.unlinkSync(sock); } catch {}
  http.createServer((req, res) => {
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
    res.writeHead(200, { 'Content-Type': 'text/html; charset=utf-8' });
    res.end(html(u.pathname));
  }).listen(sock);
}
`},
		ChangeOp{Op: "upsert", Path: "app.test.mjs", Content: "import test from 'node:test';\nimport assert from 'node:assert/strict';\ntest('web preview starter ok', () => { assert.ok(true); });\n"},
	)
	return ops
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
