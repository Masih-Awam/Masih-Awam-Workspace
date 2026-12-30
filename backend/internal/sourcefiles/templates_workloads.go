package sourcefiles

import "fmt"

func cliStarterOps(name string) []ChangeOp {
	rootPkg := rootWorkspacePackageJSON(name, []string{"packages/*"}, map[string]string{
		"test": "npm test --workspace=@mawam/cli",
	})
	lock := workspaceLockJSON(slugify(name), []struct{ Dir, Name string }{{Dir: "packages/cli", Name: "@mawam/cli"}})
	agents := agentsMarkdown(name, "cli",
		"- Root private npm workspace with canonical root `package-lock.json`.\n- `packages/cli/` is the CLI package: `bin/cli.mjs` is a thin executable entrypoint.\n- Command features live under `packages/cli/src/features/<feature>/`.",
		"- `node --test`\n- `node packages/cli/bin/cli.mjs --version`",
		"repository root")
	readme := readmeTree(name, "cli",
		"package.json\npackage-lock.json\npackages/cli/package.json\npackages/cli/bin/cli.mjs\npackages/cli/src/cli.mjs\npackages/cli/src/features/version/format-version.mjs\npackages/cli/test/cli.test.mjs",
		"Run `node --test` and `node packages/cli/bin/cli.mjs --version`.")
	return []ChangeOp{
		{Op: "upsert", Path: "AGENTS.md", Content: agents},
		{Op: "upsert", Path: "README.md", Content: readme},
		{Op: "upsert", Path: "package.json", Content: rootPkg},
		{Op: "upsert", Path: "package-lock.json", Content: lock},
		{Op: "upsert", Path: "mawam.workspace.json", Content: `{"schemaVersion":1,"profile":"cli","workloadKind":"cli","language":"javascript","dependenciesInstalled":true,"cli":{"tool":"node","args":["packages/cli/bin/cli.mjs","--version"]}}` + "\n"},
		{Op: "upsert", Path: "packages/cli/package.json", Content: `{"name":"@mawam/cli","private":true,"type":"module","version":"0.1.0","bin":{"cli-tool":"./bin/cli.mjs"},"scripts":{"test":"node --test"}}` + "\n"},
		{Op: "upsert", Path: "packages/cli/src/features/version/format-version.mjs", Content: `export function formatVersion(args) {
  return JSON.stringify({ ok: true, tool: 'cli-tool', args });
}
`},
		{Op: "upsert", Path: "packages/cli/src/cli.mjs", Content: `import { formatVersion } from './features/version/format-version.mjs';

export { formatVersion };

export function runMain(isMain, args, log) {
  if (isMain) {
    log(formatVersion(args));
  }
}

export function runCli(args, log = console.log) {
  log(formatVersion(args));
  return formatVersion(args);
}
`},
		{Op: "upsert", Path: "packages/cli/bin/cli.mjs", Content: `#!/usr/bin/env node
import { runMain } from '../src/cli.mjs';

runMain(true, process.argv.slice(2), console.log);
`},
		{Op: "upsert", Path: "packages/cli/test/cli.test.mjs", Content: `import test from 'node:test';
import assert from 'node:assert/strict';
import { formatVersion, runCli } from '../src/cli.mjs';
import { runMain } from '../src/cli.mjs';

test('cli outputs expected json', () => {
  const parsed = JSON.parse(formatVersion(['--version']));
  assert.equal(parsed.ok, true);
  assert.deepEqual(parsed.args, ['--version']);
  let out = '';
  runMain(true, ['--version'], (v) => { out = v; });
  assert.ok(out.includes('cli-tool'));
  runMain(false, [], () => { throw new Error('unexpected'); });
});

test('runCli returns formatted output', () => {
  let captured = '';
  const result = runCli(['--json'], (value) => { captured = value; });
  assert.equal(captured, result);
  assert.equal(JSON.parse(result).ok, true);
});
`},
	}
}

func workerStarterOps(name string) []ChangeOp {
	rootPkg := rootWorkspacePackageJSON(name, []string{"apps/*"}, map[string]string{
		"test": "npm test --workspace=@mawam/worker",
	})
	lock := workspaceLockJSON(slugify(name), []struct{ Dir, Name string }{{Dir: "apps/worker", Name: "@mawam/worker"}})
	agents := agentsMarkdown(name, "worker",
		"- Root private npm workspace with canonical root `package-lock.json`.\n- `apps/worker/` is the headless worker member: `src/index.mjs` is the thin entrypoint.\n- Job features live under `src/features/<feature>/`.",
		"- `node --test`\n- `node apps/worker/src/index.mjs`",
		"repository root")
	readme := readmeTree(name, "worker",
		"package.json\npackage-lock.json\napps/worker/package.json\napps/worker/src/index.mjs\napps/worker/src/features/batch/process-batch.mjs\napps/worker/test/worker.test.mjs",
		"Run `node --test` and `node apps/worker/src/index.mjs`.")
	return []ChangeOp{
		{Op: "upsert", Path: "AGENTS.md", Content: agents},
		{Op: "upsert", Path: "README.md", Content: readme},
		{Op: "upsert", Path: "package.json", Content: rootPkg},
		{Op: "upsert", Path: "package-lock.json", Content: lock},
		{Op: "upsert", Path: "mawam.workspace.json", Content: `{"schemaVersion":1,"profile":"worker","workloadKind":"worker","language":"javascript","dependenciesInstalled":true,"cli":{"tool":"node","args":["apps/worker/src/index.mjs"]}}` + "\n"},
		{Op: "upsert", Path: "apps/worker/package.json", Content: `{"name":"@mawam/worker","private":true,"type":"module","version":"0.1.0","scripts":{"start":"node src/index.mjs","test":"node --test"}}` + "\n"},
		{Op: "upsert", Path: "apps/worker/src/features/batch/process-batch.mjs", Content: `export function processBatch(items) {
  return items.map((x) => ({ id: x, processed: true }));
}
`},
		{Op: "upsert", Path: "apps/worker/src/index.mjs", Content: "import { processBatch } from './features/batch/process-batch.mjs';\n\nif (import.meta.url === `file://${process.argv[1]}`) {\n  console.log(JSON.stringify(processBatch(['job-1', 'job-2'])));\n}\n"},
		{Op: "upsert", Path: "apps/worker/test/worker.test.mjs", Content: `import test from 'node:test';
import assert from 'node:assert/strict';
import { processBatch } from '../src/features/batch/process-batch.mjs';

test('worker processes batch', () => {
  const result = processBatch(['a', 'b']);
  assert.equal(result.length, 2);
  assert.equal(result[0].processed, true);
});
`},
	}
}

func sqlStarterOps(name string) []ChangeOp {
	agents := agentsMarkdown(name, "sql",
		"- Feature-scoped migration directories under `databases/features/<feature>/migrations/`.\n- Migrations are append-only SQL files; static inspection derives ERD hints without executing SQL.",
		"- Static inspection only in Workspace.\n- Apply migrations with an authorized SQL engine/connector outside raw sandbox execution.",
		"repository root")
	readme := readmeTree(name, "sql",
		"databases/README.md\ndatabases/features/identity/migrations/0001_users.sql\ndatabases/features/orders/migrations/0001_orders.sql",
		"Inspect migrations read-only from the SQL tab. Raw SQL execution remains blocked pending owner authorization.")
	return []ChangeOp{
		{Op: "upsert", Path: "AGENTS.md", Content: agents},
		{Op: "upsert", Path: "README.md", Content: readme},
		{Op: "upsert", Path: "mawam.workspace.json", Content: `{"schemaVersion":1,"profile":"sql","workloadKind":"sql","language":"sql","sqlDir":"databases/features","dependenciesInstalled":true}` + "\n"},
		{Op: "upsert", Path: "databases/README.md", Content: "# Databases\n\nEach feature owns its migration directory under `features/<feature>/migrations/`. Files are ordered by numeric prefix and are append-only.\n"},
		{Op: "upsert", Path: "databases/features/identity/migrations/0001_users.sql", Content: "CREATE TABLE users (\n  id INTEGER PRIMARY KEY,\n  email TEXT NOT NULL UNIQUE,\n  created_at TEXT NOT NULL\n);\n"},
		{Op: "upsert", Path: "databases/features/orders/migrations/0001_orders.sql", Content: "CREATE TABLE orders (\n  id INTEGER PRIMARY KEY,\n  user_id INTEGER NOT NULL REFERENCES users(id),\n  total_cents INTEGER NOT NULL,\n  status TEXT NOT NULL\n);\n"},
	}
}

func mediaStarterOps(name string) []ChangeOp {
	agents := agentsMarkdown(name, "media",
		"- Root `media.spec.json` declares the render specification consumed by the sandboxed FFmpeg pipeline.\n- Scenes and assets are organized by feature under `media/features/<feature>/`.",
		"- Render/inspect through the Workspace Media tab or sandboxed FFmpeg (explicit opt-in).\n- Keep the spec engine-neutral and do not substitute engines silently.",
		"repository root")
	readme := readmeTree(name, "media",
		"media.spec.json\nmedia/features/scenes/title/scene.svg\nmedia/features/overlays/badge/overlay.svg",
		"Open the Media tab to render the declarative spec; optional scene assets are organized by feature directory.")
	spec := "{\n  \"engine\": \"ffmpeg\",\n  \"title\": \"" + name + "\",\n  \"width\": 640,\n  \"height\": 360,\n  \"fps\": 24,\n  \"durationSec\": 2,\n  \"pattern\": \"testsrc2\",\n  \"optionalEngines\": [\"threejs\", \"svg\", \"remotion\", \"native_cpp\"]\n}\n"
	return []ChangeOp{
		{Op: "upsert", Path: "AGENTS.md", Content: agents},
		{Op: "upsert", Path: "README.md", Content: readme},
		{Op: "upsert", Path: "mawam.workspace.json", Content: `{"schemaVersion":1,"profile":"media","workloadKind":"media","language":"media","mediaSpec":"media.spec.json","dependenciesInstalled":true}` + "\n"},
		{Op: "upsert", Path: "media.spec.json", Content: spec},
		{Op: "upsert", Path: "media/features/scenes/title/scene.svg", Content: "<svg xmlns=\"http://www.w3.org/2000/svg\" viewBox=\"0 0 640 360\"><rect width=\"640\" height=\"360\" fill=\"#0f172a\"/><text x=\"32\" y=\"64\" fill=\"#e2e8f0\" font-size=\"28\">Media Scene</text></svg>\n"},
		{Op: "upsert", Path: "media/features/overlays/badge/overlay.svg", Content: "<svg xmlns=\"http://www.w3.org/2000/svg\" viewBox=\"0 0 160 40\"><rect width=\"160\" height=\"40\" rx=\"8\" fill=\"#1e293b\"/><text x=\"16\" y=\"26\" fill=\"#38bdf8\" font-size=\"16\">Workspace</text></svg>\n"},
		{Op: "upsert", Path: "media/README.md", Content: fmt.Sprintf("# Media\n\nScene and asset features for %s live under `features/<feature>/`. The render contract stays at repository-root `media.spec.json`.\n", name)},
	}
}
