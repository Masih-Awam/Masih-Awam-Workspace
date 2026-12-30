package sourcefiles

import "fmt"

func nodeStdlibAPIOps(name, tpl string) []ChangeOp {
	spec := openapiSpecJSON(name)
	rootPkg := rootWorkspacePackageJSON(name, []string{"apps/*"}, map[string]string{
		"test":  "npm test --workspace=@mawam/api-fixture",
		"build": "npm run build --workspace=@mawam/api-fixture",
	})
	lock := workspaceLockJSON(slugify(name), []struct{ Dir, Name string }{{Dir: "apps/api", Name: "@mawam/api-fixture"}})
	agents := agentsMarkdown(name, tpl,
		"- Root `package.json` is a private npm workspace; canonical lock is root `package-lock.json`.\n- `apps/api/` member package: `src/app.mjs` routes to `src/features/<feature>/` modules.\n- `server.mjs` at the root is a thin preview composition root.",
		"- `node --test` (from repository root)\n- `npm test --workspace=@mawam/api-fixture`\n- `node server.mjs`",
		"repository root")
	readme := readmeTree(name, tpl,
		"package.json\npackage-lock.json\nserver.mjs\napps/api/package.json\napps/api/src/app.mjs\napps/api/src/server.mjs\napps/api/src/features/health/health.mjs\napps/api/src/features/items/items.mjs\napps/api/src/features/problems/problem.mjs\napps/api/test/api.test.mjs\nopenapi.json",
		"Run `node --test` and `node server.mjs`. Preview honors `MAWAM_PREVIEW_PORT` and `MAWAM_PREVIEW_SOCKET`.")
	problemMJS := `export function writeProblem(res, status, title, detail) {
  res.writeHead(status, { 'Content-Type': 'application/problem+json; charset=utf-8' });
  res.end(JSON.stringify({ type: 'about:blank', title, status, detail }));
}
`
	healthMJS := `export function handleHealth(req, res) {
  res.writeHead(200, { 'Content-Type': 'application/json' });
  res.end(JSON.stringify({ status: 'ok', profile: '` + tpl + `' }));
}
`
	itemsMJS := `export function handleItems(req, res) {
  res.writeHead(200, { 'Content-Type': 'application/json' });
  res.end(JSON.stringify({ items: [{ id: '1', title: 'Item One' }] }));
}
`
	appMJS := `import fs from 'node:fs';
import { handleHealth } from './features/health/health.mjs';
import { handleItems } from './features/items/items.mjs';
import { writeProblem } from './features/problems/problem.mjs';

const spec = fs.readFileSync(new URL('../../../openapi.json', import.meta.url), 'utf8');

export function handleRequest(req, res) {
  const url = new URL(req.url || '/', 'http://localhost');
  if (url.pathname === '/health') return handleHealth(req, res);
  if (url.pathname === '/api/items') return handleItems(req, res);
  if (url.pathname === '/openapi.json') {
    res.writeHead(200, { 'Content-Type': 'application/json' });
    res.end(spec);
    return;
  }
  if (url.pathname === '/api/error-demo') {
    writeProblem(res, 400, 'Bad Request', 'Example RFC 9457 error');
    return;
  }
  res.writeHead(200, { 'Content-Type': 'text/html; charset=utf-8' });
  res.end('<!doctype html><html><body><h1>` + name + `</h1><p>API ready</p></body></html>');
}
`
	serverMJS := `import http from 'node:http';
import fs from 'node:fs';
import { handleRequest } from './app.mjs';

export function startServer() {
  const sock = process.env.MAWAM_PREVIEW_SOCKET;
  const previewPort = Number(process.env.MAWAM_PREVIEW_PORT || 0);
  if (previewPort > 0) {
    http.createServer(handleRequest).listen(previewPort, '127.0.0.1');
  } else if (sock) {
    try { fs.unlinkSync(sock); } catch {}
    http.createServer(handleRequest).listen(sock);
  }
}
`
	apiTest := `import test from 'node:test';
import assert from 'node:assert/strict';
import { handleRequest } from '../src/app.mjs';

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

test('error endpoint returns RFC 9457 problem json', () => {
  let status = 0;
  let contentType = '';
  handleRequest({ url: '/api/error-demo' }, {
    writeHead(s, headers) { status = s; contentType = headers['Content-Type']; },
    end() {},
  });
  assert.equal(status, 400);
  assert.match(contentType, /application\/problem\+json/);
});
`
	return []ChangeOp{
		{Op: "upsert", Path: "AGENTS.md", Content: agents},
		{Op: "upsert", Path: "README.md", Content: readme},
		{Op: "upsert", Path: "package.json", Content: rootPkg},
		{Op: "upsert", Path: "package-lock.json", Content: lock},
		{Op: "upsert", Path: "server.mjs", Content: "import { startServer } from './apps/api/src/server.mjs';\n\nstartServer();\n"},
		{Op: "upsert", Path: "openapi.json", Content: spec},
		{Op: "upsert", Path: "mawam.workspace.json", Content: fmt.Sprintf(`{"schemaVersion":1,"profile":%q,"workloadKind":"api","language":"javascript","openapiPath":"openapi.json","dependenciesInstalled":true,"preview":{"tool":"node","args":["server.mjs"]}}`+"\n", tpl)},
		{Op: "upsert", Path: "apps/api/package.json", Content: `{"name":"@mawam/api-fixture","private":true,"type":"module","version":"0.1.0","scripts":{"start":"node src/server.mjs","test":"node --test"}}` + "\n"},
		{Op: "upsert", Path: "apps/api/src/app.mjs", Content: appMJS},
		{Op: "upsert", Path: "apps/api/src/server.mjs", Content: serverMJS},
		{Op: "upsert", Path: "apps/api/src/features/health/health.mjs", Content: healthMJS},
		{Op: "upsert", Path: "apps/api/src/features/items/items.mjs", Content: itemsMJS},
		{Op: "upsert", Path: "apps/api/src/features/problems/problem.mjs", Content: problemMJS},
		{Op: "upsert", Path: "apps/api/test/api.test.mjs", Content: apiTest},
	}
}

func offlineWebFixtureOps(name, tpl string) []ChangeOp {
	if tpl == "fullstack_offline" {
		return fullstackOfflineOps(name)
	}
	rootPkg := rootWorkspacePackageJSON(name, []string{"apps/*"}, map[string]string{
		"test": "npm test --workspace=@mawam/web-fixture",
	})
	lock := workspaceLockJSON(slugify(name), []struct{ Dir, Name string }{{Dir: "apps/web", Name: "@mawam/web-fixture"}})
	agents := agentsMarkdown(name, tpl,
		"- Root private npm workspace with canonical root `package-lock.json`.\n- `apps/web/` member package: `src/app.mjs` composes `src/features/<feature>/` modules.\n- `server.mjs` at the root is a thin preview composition root.",
		"- `node --test`\n- `node server.mjs`",
		"repository root")
	readme := readmeTree(name, tpl,
		"package.json\npackage-lock.json\nserver.mjs\napps/web/package.json\napps/web/src/app.mjs\napps/web/src/server.mjs\napps/web/src/features/greeting/view.mjs\napps/web/test/app.test.mjs",
		"Run `node --test` and `node server.mjs`. Preview honors `MAWAM_PREVIEW_PORT` and `MAWAM_PREVIEW_SOCKET`.")
	viewMJS := `export function renderHTML(route, title) {
  return '<!doctype html><html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><style>body{font-family:system-ui,sans-serif;margin:2rem;background:#0f172a;color:#f8fafc}button{padding:.5rem 1rem;border-radius:6px;border:0;background:#38bdf8;color:#0f172a;font-weight:600}</style></head><body><main><h1>' + title + '</h1><p data-testid="preview-route">Route: ' + route + '</p><button id="cta">Preview Action</button></main></body></html>';
}
`
	appMJS := `import { renderHTML } from './features/greeting/view.mjs';

const TITLE = '` + name + `';

export function handleRequest(req, res) {
  const u = new URL(req.url || '/', 'http://localhost');
  if (u.pathname === '/health') {
    res.writeHead(200, { 'Content-Type': 'application/json' });
    res.end(JSON.stringify({ status: 'ok', profile: '` + tpl + `' }));
    return;
  }
  res.writeHead(200, { 'Content-Type': 'text/html; charset=utf-8' });
  res.end(renderHTML(u.pathname, TITLE));
}
`
	serverMJS := `import http from 'node:http';
import fs from 'node:fs';
import { handleRequest } from './app.mjs';

export function startServer() {
  const sock = process.env.MAWAM_PREVIEW_SOCKET;
  const previewPort = Number(process.env.MAWAM_PREVIEW_PORT || 0);
  if (previewPort > 0) {
    http.createServer(handleRequest).listen(previewPort, '127.0.0.1');
  } else if (sock) {
    try { fs.unlinkSync(sock); } catch {}
    http.createServer(handleRequest).listen(sock);
  }
}
`
	testJS := `import test from 'node:test';
import assert from 'node:assert/strict';
import { handleRequest } from '../src/app.mjs';

test('health and html routes respond', () => {
  let status = 0;
  let body = '';
  handleRequest({ url: '/health' }, { writeHead(s) { status = s; }, end(b) { body = b; } });
  assert.equal(status, 200);
  assert.equal(JSON.parse(body).status, 'ok');
  handleRequest({ url: '/' }, { writeHead(s) { status = s; }, end(b) { body = b; } });
  assert.equal(status, 200);
  assert.match(body, /<main>/);
});
`
	return []ChangeOp{
		{Op: "upsert", Path: "AGENTS.md", Content: agents},
		{Op: "upsert", Path: "README.md", Content: readme},
		{Op: "upsert", Path: "package.json", Content: rootPkg},
		{Op: "upsert", Path: "package-lock.json", Content: lock},
		{Op: "upsert", Path: "server.mjs", Content: "import { startServer } from './apps/web/src/server.mjs';\n\nstartServer();\n"},
		{Op: "upsert", Path: "mawam.workspace.json", Content: fmt.Sprintf(`{"schemaVersion":1,"profile":%q,"workloadKind":"web","language":"javascript","dependenciesInstalled":true,"preview":{"tool":"node","args":["server.mjs"]}}`+"\n", tpl)},
		{Op: "upsert", Path: "apps/web/package.json", Content: `{"name":"@mawam/web-fixture","private":true,"type":"module","version":"0.1.0","scripts":{"start":"node src/server.mjs","test":"node --test"}}` + "\n"},
		{Op: "upsert", Path: "apps/web/src/app.mjs", Content: appMJS},
		{Op: "upsert", Path: "apps/web/src/server.mjs", Content: serverMJS},
		{Op: "upsert", Path: "apps/web/src/features/greeting/view.mjs", Content: viewMJS},
		{Op: "upsert", Path: "apps/web/test/app.test.mjs", Content: testJS},
	}
}

func fullstackOfflineOps(name string) []ChangeOp {
	rootPkg := rootWorkspacePackageJSON(name, []string{"apps/*"}, map[string]string{
		"test": "node --test",
	})
	lock := workspaceLockJSON(slugify(name), []struct{ Dir, Name string }{
		{Dir: "apps/api", Name: "@mawam/fs-api"},
		{Dir: "apps/web", Name: "@mawam/fs-web"},
	})
	agents := agentsMarkdown(name, "fullstack_offline",
		"- Root private npm workspace with canonical root `package-lock.json`.\n- Independent members: `apps/api/` (JSON/OpenAPI feature routes) and `apps/web/` (HTML feature views).\n- Root `server.mjs` is a thin composition root that mounts both for preview.",
		"- `node --test`\n- `node server.mjs`",
		"repository root")
	readme := readmeTree(name, "fullstack_offline",
		"package.json\npackage-lock.json\nserver.mjs\nopenapi.json\napps/api/src/api.mjs\napps/api/src/features/{health,items,problems}/\napps/api/test/api.test.mjs\napps/web/src/web.mjs\napps/web/src/features/greeting/view.mjs\napps/web/test/web.test.mjs",
		"Run `node --test` and `node server.mjs`.")
	apiMJS := `import { handleHealth } from './features/health/health.mjs';
import { handleItems } from './features/items/items.mjs';
import { writeProblem } from './features/problems/problem.mjs';

export function handleApi(req, res) {
  const u = new URL(req.url || '/', 'http://localhost');
  if (u.pathname === '/health') { handleHealth(req, res); return true; }
  if (u.pathname === '/api/items') { handleItems(req, res); return true; }
  if (u.pathname === '/api/error-demo') {
    writeProblem(res, 400, 'Bad Request', 'Example RFC 9457 error');
    return true;
  }
  return false;
}
`
	webMJS := `import { renderHTML } from './features/greeting/view.mjs';

const TITLE = '` + name + `';

export function handleWeb(req, res) {
  const u = new URL(req.url || '/', 'http://localhost');
  res.writeHead(200, { 'Content-Type': 'text/html; charset=utf-8' });
  res.end(renderHTML(u.pathname, TITLE));
}
`
	rootServer := `import http from 'node:http';
import fs from 'node:fs';
import { handleApi } from './apps/api/src/api.mjs';
import { handleWeb } from './apps/web/src/web.mjs';

export function handleRequest(req, res) {
  const u = new URL(req.url || '/', 'http://localhost');
  if (u.pathname === '/openapi.json') {
    const spec = fs.readFileSync(new URL('./openapi.json', import.meta.url), 'utf8');
    res.writeHead(200, { 'Content-Type': 'application/json' });
    res.end(spec);
    return;
  }
  if (handleApi(req, res)) return;
  handleWeb(req, res);
}

export function startServer() {
  const sock = process.env.MAWAM_PREVIEW_SOCKET;
  const previewPort = Number(process.env.MAWAM_PREVIEW_PORT || 0);
  if (previewPort > 0) {
    http.createServer(handleRequest).listen(previewPort, '127.0.0.1');
  } else if (sock) {
    try { fs.unlinkSync(sock); } catch {}
    http.createServer(handleRequest).listen(sock);
  }
}

if (import.meta.url === ` + "`file://${process.argv[1]}`" + `) {
  startServer();
}
`
	apiTest := `import test from 'node:test';
import assert from 'node:assert/strict';
import { handleApi } from '../src/api.mjs';

test('api component handles items and errors', () => {
  let status = 0;
  let body = '';
  const res = { writeHead(s) { status = s; }, end(b) { body = b; } };
  assert.equal(handleApi({ url: '/api/items' }, res), true);
  assert.equal(status, 200);
  assert.match(body, /Workspace Item/);
  assert.equal(handleApi({ url: '/api/error-demo' }, res), true);
  assert.equal(status, 400);
});
`
	webTest := `import test from 'node:test';
import assert from 'node:assert/strict';
import { handleWeb } from '../src/web.mjs';

test('web component renders html', () => {
  let status = 0;
  let body = '';
  handleWeb({ url: '/' }, { writeHead(s) { status = s; }, end(b) { body = b; } });
  assert.equal(status, 200);
  assert.match(body, /<main>/);
});
`
	return []ChangeOp{
		{Op: "upsert", Path: "AGENTS.md", Content: agents},
		{Op: "upsert", Path: "README.md", Content: readme},
		{Op: "upsert", Path: "package.json", Content: rootPkg},
		{Op: "upsert", Path: "package-lock.json", Content: lock},
		{Op: "upsert", Path: "server.mjs", Content: rootServer},
		{Op: "upsert", Path: "openapi.json", Content: openapiSpecJSON(name)},
		{Op: "upsert", Path: "mawam.workspace.json", Content: `{"schemaVersion":1,"profile":"fullstack_offline","workloadKind":"fullstack","language":"javascript","openapiPath":"openapi.json","dependenciesInstalled":true,"preview":{"tool":"node","args":["server.mjs"]}}` + "\n"},
		{Op: "upsert", Path: "apps/api/package.json", Content: `{"name":"@mawam/fs-api","private":true,"type":"module","version":"0.1.0","scripts":{"test":"node --test"}}` + "\n"},
		{Op: "upsert", Path: "apps/api/src/api.mjs", Content: apiMJS},
		{Op: "upsert", Path: "apps/api/src/features/health/health.mjs", Content: "export function handleHealth(req, res) {\n  res.writeHead(200, { 'Content-Type': 'application/json' });\n  res.end(JSON.stringify({ status: 'ok', profile: 'fullstack_offline' }));\n}\n"},
		{Op: "upsert", Path: "apps/api/src/features/items/items.mjs", Content: "export function handleItems(req, res) {\n  res.writeHead(200, { 'Content-Type': 'application/json' });\n  res.end(JSON.stringify({ items: [{ id: '1', name: 'Workspace Item' }] }));\n}\n"},
		{Op: "upsert", Path: "apps/api/src/features/problems/problem.mjs", Content: "export function writeProblem(res, status, title, detail) {\n  res.writeHead(status, { 'Content-Type': 'application/problem+json; charset=utf-8' });\n  res.end(JSON.stringify({ type: 'about:blank', title, status, detail }));\n}\n"},
		{Op: "upsert", Path: "apps/api/test/api.test.mjs", Content: apiTest},
		{Op: "upsert", Path: "apps/web/package.json", Content: `{"name":"@mawam/fs-web","private":true,"type":"module","version":"0.1.0","scripts":{"test":"node --test"}}` + "\n"},
		{Op: "upsert", Path: "apps/web/src/web.mjs", Content: webMJS},
		{Op: "upsert", Path: "apps/web/src/features/greeting/view.mjs", Content: "export function renderHTML(route, title) {\n  return '<!doctype html><html><head><meta charset=\"utf-8\"><meta name=\"viewport\" content=\"width=device-width,initial-scale=1\"></head><body><main><h1>' + title + '</h1><p data-testid=\"preview-route\">Route: ' + route + '</p><button id=\"cta\">Preview Action</button></main></body></html>';\n}\n"},
		{Op: "upsert", Path: "apps/web/test/web.test.mjs", Content: webTest},
	}
}

func nodeExpressStarterOps(name string) []ChangeOp {
	rootPkg := rootWorkspacePackageJSON(name, []string{"apps/*"}, map[string]string{
		"test": "npm test --workspace=@mawam/express-api",
	})
	agents := agentsMarkdown(name, "node_express",
		"- Root private npm workspace; `apps/api/` is the Express API member.\n- `apps/api/src/app.mjs` composes `src/features/<feature>/*.routes.mjs` routers.\n- `apps/api/src/server.mjs` is the thin entrypoint.",
		"- `npm install` (authorized restore) then `npm test` / `npm start` from `apps/api`\n- `node --test`",
		"repository root")
	readme := readmeTree(name, "node_express",
		"package.json\nopenapi.json\napps/api/package.json\napps/api/src/app.mjs\napps/api/src/server.mjs\napps/api/src/features/health/health.routes.mjs\napps/api/src/features/items/items.routes.mjs\napps/api/src/features/problems/problem.mjs\napps/api/test/app.test.mjs",
		"Restore dependencies in an authorized environment (`npm install` in the workspace, committing the generated root lockfile), then run `npm test` and `npm start`.")
	return []ChangeOp{
		{Op: "upsert", Path: "AGENTS.md", Content: agents},
		{Op: "upsert", Path: "README.md", Content: readme},
		{Op: "upsert", Path: "package.json", Content: rootPkg},
		{Op: "upsert", Path: "openapi.json", Content: openapiSpecJSON(name)},
		{Op: "upsert", Path: "mawam.workspace.json", Content: `{"schemaVersion":1,"profile":"node_express","workloadKind":"api","language":"javascript","openapiPath":"openapi.json","dependenciesInstalled":false}` + "\n"},
		{Op: "upsert", Path: "apps/api/package.json", Content: `{"name":"@mawam/express-api","private":true,"type":"module","version":"0.1.0","main":"src/server.mjs","scripts":{"start":"node src/server.mjs","test":"node --test"},"dependencies":{"express":"^4.21.0"}}` + "\n"},
		{Op: "upsert", Path: "apps/api/src/app.mjs", Content: `import express from 'express';
import { healthRouter } from './features/health/health.routes.mjs';
import { itemsRouter } from './features/items/items.routes.mjs';
import { problemHandler } from './features/problems/problem.mjs';

export function createApp() {
  const app = express();
  app.use('/health', healthRouter);
  app.use('/api/items', itemsRouter);
  app.get('/api/error-demo', (_req, res) => res.status(400).type('application/problem+json').json({ type: 'about:blank', title: 'Bad Request', status: 400, detail: 'Example RFC 9457 error' }));
  app.use(problemHandler);
  return app;
}
`},
		{Op: "upsert", Path: "apps/api/src/server.mjs", Content: `import { createApp } from './app.mjs';

const port = Number(process.env.PORT || 3000);
createApp().listen(port, () => console.log('API listening on ' + port));
`},
		{Op: "upsert", Path: "apps/api/src/features/health/health.routes.mjs", Content: `import { Router } from 'express';

export const healthRouter = Router();
healthRouter.get('/', (_req, res) => res.json({ status: 'ok', framework: 'express' }));
`},
		{Op: "upsert", Path: "apps/api/src/features/items/items.routes.mjs", Content: `import { Router } from 'express';

export const itemsRouter = Router();
itemsRouter.get('/', (_req, res) => res.json({ items: [{ id: '1', name: 'Sample' }] }));
`},
		{Op: "upsert", Path: "apps/api/src/features/problems/problem.mjs", Content: `export function problemHandler(err, _req, res, _next) {
  const status = err.status || 500;
  res.status(status).type('application/problem+json').json({ type: 'about:blank', title: status === 500 ? 'Internal Server Error' : 'Bad Request', status });
}
`},
		{Op: "upsert", Path: "apps/api/test/app.test.mjs", Content: `import test from 'node:test';
import assert from 'node:assert/strict';
import { createApp } from '../src/app.mjs';

test('express app factory returns handler', () => {
  assert.equal(typeof createApp(), 'function');
});
`},
	}
}

func nodeNestJSStarterOps(name string) []ChangeOp {
	rootPkg := rootWorkspacePackageJSON(name, []string{"apps/*"}, map[string]string{
		"build": "npm run build --workspace=@mawam/nest-api",
	})
	agents := agentsMarkdown(name, "node_nestjs",
		"- Root private npm workspace; `apps/api/` is the NestJS member.\n- `apps/api/src/app.module.ts` composes feature modules under `src/features/<feature>/`.\n- `apps/api/src/main.ts` is the thin bootstrap entrypoint.",
		"- `npm install` (authorized restore), `npm run build`, `npm start` from `apps/api`",
		"repository root")
	readme := readmeTree(name, "node_nestjs",
		"package.json\nopenapi.json\napps/api/package.json\napps/api/tsconfig.json\napps/api/src/main.ts\napps/api/src/app.module.ts\napps/api/src/features/health/{health.module.ts,health.controller.ts}\napps/api/src/features/items/{items.module.ts,items.controller.ts}",
		"Restore dependencies in an authorized environment, then run `npm run build` and `npm start` in `apps/api`.")
	return []ChangeOp{
		{Op: "upsert", Path: "AGENTS.md", Content: agents},
		{Op: "upsert", Path: "README.md", Content: readme},
		{Op: "upsert", Path: "package.json", Content: rootPkg},
		{Op: "upsert", Path: "openapi.json", Content: openapiSpecJSON(name)},
		{Op: "upsert", Path: "mawam.workspace.json", Content: `{"schemaVersion":1,"profile":"node_nestjs","workloadKind":"api","language":"typescript","openapiPath":"openapi.json","dependenciesInstalled":false}` + "\n"},
		{Op: "upsert", Path: "apps/api/package.json", Content: `{"name":"@mawam/nest-api","private":true,"version":"0.1.0","scripts":{"build":"tsc","start":"node dist/main.js"},"dependencies":{"@nestjs/common":"^10.4.0","@nestjs/core":"^10.4.0","@nestjs/platform-express":"^10.4.0","reflect-metadata":"^0.2.2","rxjs":"^7.8.1"},"devDependencies":{"typescript":"^5.6.0"}}` + "\n"},
		{Op: "upsert", Path: "apps/api/tsconfig.json", Content: `{"compilerOptions":{"module":"commonjs","target":"ES2022","experimentalDecorators":true,"emitDecoratorMetadata":true,"outDir":"./dist","strict":true}}` + "\n"},
		{Op: "upsert", Path: "apps/api/src/main.ts", Content: `import 'reflect-metadata';
import { NestFactory } from '@nestjs/core';
import { AppModule } from './app.module';

async function bootstrap() {
  const app = await NestFactory.create(AppModule);
  await app.listen(process.env.PORT ?? 3000);
}
void bootstrap();
`},
		{Op: "upsert", Path: "apps/api/src/app.module.ts", Content: `import { Module } from '@nestjs/common';
import { HealthModule } from './features/health/health.module';
import { ItemsModule } from './features/items/items.module';

@Module({ imports: [HealthModule, ItemsModule] })
export class AppModule {}
`},
		{Op: "upsert", Path: "apps/api/src/features/health/health.controller.ts", Content: `import { Controller, Get } from '@nestjs/common';

@Controller('health')
export class HealthController {
  @Get()
  getHealth() { return { status: 'ok', framework: 'nestjs' }; }
}
`},
		{Op: "upsert", Path: "apps/api/src/features/health/health.module.ts", Content: `import { Module } from '@nestjs/common';
import { HealthController } from './health.controller';

@Module({ controllers: [HealthController] })
export class HealthModule {}
`},
		{Op: "upsert", Path: "apps/api/src/features/items/items.controller.ts", Content: `import { Controller, Get, Header, HttpCode } from '@nestjs/common';

@Controller('api/items')
export class ItemsController {
  @Get()
  getItems() { return { items: [{ id: '1', name: 'Sample' }] }; }

  @Get('error-demo')
  @HttpCode(400)
  @Header('Content-Type', 'application/problem+json')
  getErrorDemo() { return { type: 'about:blank', title: 'Bad Request', status: 400 }; }
}
`},
		{Op: "upsert", Path: "apps/api/src/features/items/items.module.ts", Content: `import { Module } from '@nestjs/common';
import { ItemsController } from './items.controller';

@Module({ controllers: [ItemsController] })
export class ItemsModule {}
`},
	}
}

func reactViteStarterOps(name string) []ChangeOp {
	rootPkg := rootWorkspacePackageJSON(name, []string{"apps/*"}, map[string]string{
		"dev":   "npm run dev --workspace=@mawam/web",
		"build": "npm run build --workspace=@mawam/web",
	})
	agents := agentsMarkdown(name, "react_vite",
		"- Root private npm workspace; `apps/web/` is the React + Vite member.\n- `apps/web/src/main.tsx` is the thin entrypoint; `src/app/App.tsx` composes features.\n- Feature components live under `src/features/<feature>/`.",
		"- `npm install` (authorized restore) then `npm run build` / `npm run dev`\n- `npm test`",
		"repository root")
	readme := readmeTree(name, "react_vite",
		"package.json\napps/web/package.json\napps/web/index.html\napps/web/vite.config.ts\napps/web/tsconfig.json\napps/web/src/main.tsx\napps/web/src/app/App.tsx\napps/web/src/features/home/HomePage.tsx\napps/web/src/features/home/components/Hero.tsx",
		"Restore dependencies in an authorized environment, then run `npm run dev` for local development or `npm run build` for a production build.")
	return []ChangeOp{
		{Op: "upsert", Path: "AGENTS.md", Content: agents},
		{Op: "upsert", Path: "README.md", Content: readme},
		{Op: "upsert", Path: "package.json", Content: rootPkg},
		{Op: "upsert", Path: "mawam.workspace.json", Content: `{"schemaVersion":1,"profile":"react_vite","workloadKind":"web","language":"typescript","dependenciesInstalled":false}` + "\n"},
		{Op: "upsert", Path: "apps/web/package.json", Content: `{"name":"@mawam/web","private":true,"type":"module","version":"0.1.0","scripts":{"dev":"vite","build":"vite build","typecheck":"tsc --noEmit"},"dependencies":{"react":"^19.0.0","react-dom":"^19.0.0"},"devDependencies":{"vite":"^6.0.0","@vitejs/plugin-react":"^4.3.0","typescript":"^5.6.0"}}` + "\n"},
		{Op: "upsert", Path: "apps/web/tsconfig.json", Content: `{"compilerOptions":{"target":"ES2022","module":"ESNext","moduleResolution":"Bundler","jsx":"react-jsx","strict":true,"noEmit":true}}` + "\n"},
		{Op: "upsert", Path: "apps/web/vite.config.ts", Content: `import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';
export default defineConfig({ plugins: [react()] });
`},
		{Op: "upsert", Path: "apps/web/index.html", Content: fmt.Sprintf("<!doctype html><html><head><meta charset=\"utf-8\"/><title>%s</title></head><body><div id=\"root\"></div><script type=\"module\" src=\"/src/main.tsx\"></script></body></html>\n", name)},
		{Op: "upsert", Path: "apps/web/src/main.tsx", Content: `import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import { App } from './app/App';
createRoot(document.getElementById('root')!).render(<StrictMode><App /></StrictMode>);
`},
		{Op: "upsert", Path: "apps/web/src/app/App.tsx", Content: `import { HomePage } from '../features/home/HomePage';

export function App() {
  return <HomePage />;
}
`},
		{Op: "upsert", Path: "apps/web/src/features/home/HomePage.tsx", Content: `import { Hero } from './components/Hero';

export function HomePage() {
  return <main><Hero /></main>;
}
`},
		{Op: "upsert", Path: "apps/web/src/features/home/components/Hero.tsx", Content: fmt.Sprintf("export function Hero() {\n  return <section><h1>%s</h1><p>React + Vite Starter</p></section>;\n}\n", name)},
	}
}

func nextjsStarterOps(name string) []ChangeOp {
	rootPkg := rootWorkspacePackageJSON(name, []string{"apps/*"}, map[string]string{
		"dev":   "npm run dev --workspace=@mawam/next-web",
		"build": "npm run build --workspace=@mawam/next-web",
	})
	agents := agentsMarkdown(name, "nextjs",
		"- Root private npm workspace; `apps/web/` is the Next.js App Router member.\n- `apps/web/src/app/` route entries remain thin and compose feature components.\n- Feature implementation lives under `src/features/<feature>/`.",
		"- `npm install` (authorized restore) then `npm run dev` / `npm run build`",
		"repository root")
	readme := readmeTree(name, "nextjs",
		"package.json\napps/web/package.json\napps/web/next.config.mjs\napps/web/tsconfig.json\napps/web/src/app/layout.tsx\napps/web/src/app/page.tsx\napps/web/src/features/home/HomePage.tsx\napps/web/src/features/home/components/Hero.tsx",
		"Restore dependencies in an authorized environment, then run `npm run dev` or `npm run build`.")
	return []ChangeOp{
		{Op: "upsert", Path: "AGENTS.md", Content: agents},
		{Op: "upsert", Path: "README.md", Content: readme},
		{Op: "upsert", Path: "package.json", Content: rootPkg},
		{Op: "upsert", Path: "mawam.workspace.json", Content: `{"schemaVersion":1,"profile":"nextjs","workloadKind":"web","language":"typescript","dependenciesInstalled":false}` + "\n"},
		{Op: "upsert", Path: "apps/web/package.json", Content: `{"name":"@mawam/next-web","private":true,"version":"0.1.0","scripts":{"dev":"next dev","build":"next build","start":"next start"},"dependencies":{"next":"^15.1.0","react":"^19.0.0","react-dom":"^19.0.0"},"devDependencies":{"typescript":"^5.6.0","@types/react":"^19.0.0"}}` + "\n"},
		{Op: "upsert", Path: "apps/web/tsconfig.json", Content: `{"compilerOptions":{"target":"ES2022","lib":["dom","dom.iterable","esnext"],"jsx":"preserve","module":"esnext","moduleResolution":"bundler","strict":true,"noEmit":true,"baseUrl":".","paths":{"@/*":["./src/*"]}}}` + "\n"},
		{Op: "upsert", Path: "apps/web/next.config.mjs", Content: "/** @type {import('next').NextConfig} */\nconst nextConfig = {};\nexport default nextConfig;\n"},
		{Op: "upsert", Path: "apps/web/src/app/layout.tsx", Content: fmt.Sprintf("import type { ReactNode } from 'react';\nexport default function RootLayout({ children }: { children: ReactNode }) {\n  return <html lang=\"en\"><head><title>%s</title></head><body>{children}</body></html>;\n}\n", name)},
		{Op: "upsert", Path: "apps/web/src/app/page.tsx", Content: `import { HomePage } from '@/features/home/HomePage';

export default function Page() {
  return <HomePage />;
}
`},
		{Op: "upsert", Path: "apps/web/src/features/home/HomePage.tsx", Content: `import { Hero } from './components/Hero';

export function HomePage() {
  return <main><Hero /></main>;
}
`},
		{Op: "upsert", Path: "apps/web/src/features/home/components/Hero.tsx", Content: fmt.Sprintf("export function Hero() {\n  return <section><h1>%s</h1><p>Next.js App Router</p></section>;\n}\n", name)},
	}
}
