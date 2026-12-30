package sourcefiles

import "fmt"

func fullstackReactFiberOps(name string) []ChangeOp {
	rootPkg := rootWorkspacePackageJSON(name, []string{"apps/web"}, map[string]string{
		"dev":   "npm run dev --workspace=@mawam/fullstack-web",
		"build": "npm run build --workspace=@mawam/fullstack-web",
	})
	agents := agentsMarkdown(name, "fullstack_react_api",
		"- Mixed-language repository: `apps/web/` (React + Vite, npm workspace member) and `apps/api/` (Go Fiber module).\n- Web feature code lives under `apps/web/src/features/<feature>/`; API features under `apps/api/internal/features/<feature>/`.\n- Root `openapi.json` is the shared HTTP contract; `Makefile` orchestrates component checks.",
		"- `make test` / `make build`\n- Web: `npm install` (authorized restore) then `npm run build` in `apps/web`\n- API: `cd apps/api && go test ./...` (after authorized module restore)",
		"repository root")
	readme := readmeTree(name, "fullstack_react_api",
		"package.json\nopenapi.json\nMakefile\napps/web/package.json\napps/web/src/main.tsx\napps/web/src/features/items/ItemsPage.tsx\napps/api/go.mod\napps/api/cmd/api/main.go\napps/api/internal/features/items/items.go",
		"Web and API are independent components. Restore dependencies with an authorized grant, then run `make build` and `make test` from the root.")
	makefile := `# Portable orchestration for the independent web and API components.
.PHONY: test test-web test-api build build-web build-api

test: test-web test-api

test-web:
	npm --prefix apps/web test

test-api:
	cd apps/api && go test ./...

build: build-web build-api

build-web:
	npm --prefix apps/web run build

build-api:
	cd apps/api && go build ./...
`
	return []ChangeOp{
		{Op: "upsert", Path: "AGENTS.md", Content: agents},
		{Op: "upsert", Path: "README.md", Content: readme},
		{Op: "upsert", Path: "Makefile", Content: makefile},
		{Op: "upsert", Path: "package.json", Content: rootPkg},
		{Op: "upsert", Path: "openapi.json", Content: openapiSpecJSON(name)},
		{Op: "upsert", Path: "mawam.workspace.json", Content: `{"schemaVersion":1,"profile":"fullstack_react_api","workloadKind":"fullstack","language":"multi","openapiPath":"openapi.json","dependenciesInstalled":false}` + "\n"},
		{Op: "upsert", Path: "apps/web/package.json", Content: `{"name":"@mawam/fullstack-web","private":true,"type":"module","version":"0.1.0","scripts":{"dev":"vite","build":"vite build","test":"node --test"},"dependencies":{"react":"^19.0.0","react-dom":"^19.0.0"},"devDependencies":{"vite":"^6.0.0","@vitejs/plugin-react":"^4.3.0"}}` + "\n"},
		{Op: "upsert", Path: "apps/web/tsconfig.json", Content: `{"compilerOptions":{"target":"ES2022","module":"ESNext","moduleResolution":"Bundler","jsx":"react-jsx","strict":true,"noEmit":true,"allowJs":true}}` + "\n"},
		{Op: "upsert", Path: "apps/web/vite.config.ts", Content: `import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';
export default defineConfig({ plugins: [react()], server: { proxy: { '/api': 'http://127.0.0.1:3000', '/health': 'http://127.0.0.1:3000' } } });
`},
		{Op: "upsert", Path: "apps/web/index.html", Content: fmt.Sprintf("<!doctype html><html><head><meta charset=\"utf-8\"/><title>%s</title></head><body><div id=\"root\"></div><script type=\"module\" src=\"/src/main.tsx\"></script></body></html>\n", name)},
		{Op: "upsert", Path: "apps/web/src/main.tsx", Content: `import { createRoot } from 'react-dom/client';
import { App } from './app/App';
createRoot(document.getElementById('root')!).render(<App />);
`},
		{Op: "upsert", Path: "apps/web/src/app/App.tsx", Content: `import { ItemsPage } from '../features/items/ItemsPage';

export function App() {
  return <ItemsPage />;
}
`},
		{Op: "upsert", Path: "apps/web/src/features/items/items-model.js", Content: `/**
 * Summarize item statuses for the Items feature UI.
 * @param {{ id: string, status: string }[]} items
 * @returns {{ total: number, open: number }}
 */
export function summarizeItems(items) {
  const total = items.length;
  const open = items.filter((item) => item.status === "open").length;
  return { total, open };
}
`},
		{Op: "upsert", Path: "apps/web/src/features/items/ItemsPage.tsx", Content: fmt.Sprintf("import { summarizeItems } from './items-model.js';\n\nconst sampleItems = [{ id: '1', status: 'open' }];\n\nexport function ItemsPage() {\n  const summary = summarizeItems(sampleItems);\n  return <main><h1>%s</h1><p>Full-Stack Frontend</p><p>{summary.open} open of {summary.total} items</p></main>;\n}\n", name)},
		{Op: "upsert", Path: "apps/web/test/items-model.test.mjs", Content: `import test from 'node:test';
import assert from 'node:assert/strict';
import { summarizeItems } from '../src/features/items/items-model.js';

test('summarizeItems counts total and open items', () => {
  assert.deepEqual(summarizeItems([]), { total: 0, open: 0 });
  assert.deepEqual(
    summarizeItems([
      { id: '1', status: 'open' },
      { id: '2', status: 'closed' },
      { id: '3', status: 'open' },
    ]),
    { total: 3, open: 2 },
  );
});
`},
		{Op: "upsert", Path: "apps/api/go.mod", Content: "module example.com/fullstack/api\n\ngo 1.22\n\nrequire github.com/gofiber/fiber/v2 v2.52.5\n"},
		{Op: "upsert", Path: "apps/api/cmd/api/main.go", Content: `package main

import (
	"log"

	"example.com/fullstack/api/internal/app"
)

func main() {
	log.Fatal(app.New().Listen(":3000"))
}
`},
		{Op: "upsert", Path: "apps/api/internal/app/app.go", Content: `package app

import "github.com/gofiber/fiber/v2"

import "example.com/fullstack/api/internal/features/items"

// New composes the Fiber app from feature modules.
func New() *fiber.App {
	app := fiber.New()
	items.Register(app)
	return app
}

// NewForTest exposes the composed app without starting a listener.
func NewForTest() *fiber.App { return New() }
`},
		{Op: "upsert", Path: "apps/api/internal/features/items/items.go", Content: `package items

import "github.com/gofiber/fiber/v2"

// Register mounts health, items, and RFC 9457 error demo routes.
func Register(app *fiber.App) {
	app.Get("/health", func(c *fiber.Ctx) error { return c.JSON(fiber.Map{"status": "ok"}) })
	app.Get("/api/items", func(c *fiber.Ctx) error { return c.JSON(fiber.Map{"items": []string{}}) })
	app.Get("/api/error-demo", func(c *fiber.Ctx) error {
		c.Set("Content-Type", "application/problem+json")
		return c.Status(400).JSON(fiber.Map{"type": "about:blank", "title": "Bad Request", "status": 400})
	})
}
`},
		{Op: "upsert", Path: "apps/api/internal/features/items/items_test.go", Content: `package items

import (
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
)

func TestRoutes(t *testing.T) {
	app := fiber.New()
	Register(app)
	resp, err := app.Test(httptest.NewRequest("GET", "/health", nil))
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("health: %v %v", resp, err)
	}
}
`},
	}
}
