import test from "node:test";
import assert from "node:assert/strict";
import { existsSync, mkdirSync, mkdtempSync, rmSync, utimesSync, writeFileSync } from "node:fs";
import os from "node:os";
import path from "node:path";
import process from "node:process";
import {
  goBuildInvocation,
  npmInvocation,
  platformBinaryPath,
  resolveNpmCli,
  runSpawnSync,
} from "./lib/commands.mjs";
import {
  isBackendDevInput,
  isBackendProductionInput,
  isBackendTestOnlyInput,
} from "./lib/backend-inputs.mjs";
import {
  isSpaBuildFresh,
  recordSpaBuild,
  spaInputFingerprint,
} from "./lib/spa-freshness.mjs";
import { planForChanges } from "./build-plan.mjs";

test("npm invocation uses node + npm CLI JS and preserves spaced argv paths", () => {
  const dir = mkdtempSync(path.join(os.tmpdir(), "mawam npm cli "));
  const cli = path.join(dir, "npm-cli.js");
  writeFileSync(cli, "// fake npm cli\n");
  const resolved = resolveNpmCli({ npm_execpath: cli }, process.execPath);
  assert.equal(resolved, path.resolve(cli));
  const invocation = npmInvocation(["run", "build:web"], { env: { npm_execpath: cli }, execPath: process.execPath });
  assert.equal(invocation.command, process.execPath);
  assert.deepEqual(invocation.args, [path.resolve(cli), "run", "build:web"]);
  const go = goBuildInvocation({ backendDir: "/repo/backend", output: path.join(dir, "bin", "mawam.exe"), tags: ["mawam_dev"] });
  assert.equal(go.command, "go");
  assert.deepEqual(go.args, ["-C", "/repo/backend", "build", "-tags", "mawam_dev", "-o", path.join(dir, "bin", "mawam.exe"), "./cmd/mawam"]);
  assert.equal(platformBinaryPath("/repo", "mawam", "win32"), path.join("/repo", "bin", "mawam.exe"));
  assert.equal(platformBinaryPath("/repo", "mawam", "linux"), path.join("/repo", "bin", "mawam"));
  assert.throws(() => runSpawnSync("mawam-definitely-missing-command-xyz", [], {}), /failed to start/);
});

test("backend embedded input classifier covers all go:embed inputs and excludes tests/generated outputs", () => {
  for (const pathValue of [
    "internal/codegen/react/runtime/flow.ts",
    "internal/codegen/react/runtime_tests/runtime.test.ts.txt",
    "internal/http/templates/index.html",
    "internal/sandboxd/manifests/ts-lsp/package.json",
    "internal/toolchain/lockfiles/x.package-lock.json",
    "internal/skills/agent_installer.mjs",
    "internal/execbroker/new.go",
    "go.mod",
    "go.sum",
  ]) {
    assert.equal(isBackendDevInput(pathValue), true, pathValue);
  }
  for (const pathValue of [
    "internal/execbroker/new_test.go",
    "internal/foo/testdata/fixture.json",
    "internal/webui/dist/index.html",
    "internal/webui/skills/README.md",
    "cmd/mawam-desktop/assets/appicon.png",
  ]) {
    assert.equal(isBackendDevInput(pathValue), false, pathValue);
  }
  assert.equal(isBackendProductionInput("backend/internal/http/templates/index.html"), true);
  assert.equal(isBackendProductionInput("backend/internal/webui/skills/README.md"), true);
  assert.equal(isBackendProductionInput("backend/internal/webui/dist/index.html"), true);
  assert.equal(isBackendProductionInput("backend/internal/execbroker/foo_test.go"), false);
  assert.equal(isBackendTestOnlyInput("backend/internal/execbroker/foo_test.go"), true);
  assert.equal(isBackendTestOnlyInput("backend/test/e2e_test.go"), true);
  assert.equal(isBackendTestOnlyInput("backend/internal/foo/testdata/x.json"), true);
  const embeddedPlan = planForChanges(["backend/internal/http/templates/index.html"]);
  assert.ok(embeddedPlan.stages.includes("build:backend"));
  assert.ok(embeddedPlan.stages.includes("test:backend"));
  assert.ok(!embeddedPlan.stages.includes("build:web"));
  const testOnlyPlan = planForChanges(["backend/internal/execbroker/foo_test.go"]);
  assert.deepEqual(testOnlyPlan.stages, ["test:backend"]);
});

test("SPA freshness fingerprint detects content edits, preserved mtime, deletions, output corruption and ignores test-only edits", () => {
  const root = mkdtempSync(path.join(os.tmpdir(), "mawam-spa-fresh-"));
  mkdirSync(path.join(root, "node_modules"), { recursive: true });
  mkdirSync(path.join(root, "apps", "src"), { recursive: true });
  mkdirSync(path.join(root, "apps", "dist"), { recursive: true });
  mkdirSync(path.join(root, "apps", "test"), { recursive: true });
  writeFileSync(path.join(root, "package.json"), "{}\n");
  writeFileSync(path.join(root, "apps", "index.html"), "<div id=\"root\"></div>\n");
  writeFileSync(path.join(root, "apps", "src", "main.ts"), "export const v = 1;\n");
  writeFileSync(path.join(root, "apps", "src", "extra.ts"), "export const extra = 1;\n");
  writeFileSync(path.join(root, "apps", "dist", "index.html"), "<html>built</html>\n");
  writeFileSync(path.join(root, "apps", "test", "main.test.ts"), "export {};\n");
  recordSpaBuild(root);
  assert.equal(isSpaBuildFresh(root), true);

  const main = path.join(root, "apps", "src", "main.ts");
  const oldTime = new Date("2020-01-01T00:00:00Z");
  utimesSync(main, oldTime, oldTime);
  const beforeFingerprint = spaInputFingerprint(root);
  writeFileSync(main, "export const v = 2;\n");
  utimesSync(main, oldTime, oldTime);
  assert.notEqual(spaInputFingerprint(root), beforeFingerprint);
  assert.equal(isSpaBuildFresh(root), false);

  writeFileSync(main, "export const v = 1;\n");
  assert.equal(isSpaBuildFresh(root), true);
  writeFileSync(path.join(root, "apps", "test", "main.test.ts"), "export const changed = true;\n");
  assert.equal(isSpaBuildFresh(root), true, "test-only edits must not stale production SPA");

  const extra = path.join(root, "apps", "src", "extra.ts");
  const fingerprintWithExtra = spaInputFingerprint(root);
  writeFileSync(path.join(root, "apps", "dist", "index.html"), "<html>corrupt</html>\n");
  assert.equal(isSpaBuildFresh(root), false, "corrupted output must invalidate freshness");
  writeFileSync(path.join(root, "apps", "dist", "index.html"), "<html>built</html>\n");
  assert.equal(isSpaBuildFresh(root), true);
  assert.notEqual(fingerprintWithExtra, "");
  // Simulate a deletion after a fresh record: remove extra.ts and verify stale until rebuilt.
  recordSpaBuild(root);
  writeFileSync(path.join(root, "apps", "dist", "index.html"), "<html>built</html>\n");
  const extraExists = existsSync(extra);
  assert.equal(extraExists, true);
  // Delete by replacing root with a fresh fixture copy: spawInput fingerprint changes on missing path.
  const rootDeleted = mkdtempSync(path.join(os.tmpdir(), "mawam-spa-delete-"));
  mkdirSync(path.join(rootDeleted, "node_modules"), { recursive: true });
  mkdirSync(path.join(rootDeleted, "apps", "src"), { recursive: true });
  mkdirSync(path.join(rootDeleted, "apps", "dist"), { recursive: true });
  writeFileSync(path.join(rootDeleted, "apps", "index.html"), "<div id=\"root\"></div>\n");
  writeFileSync(path.join(rootDeleted, "apps", "src", "main.ts"), "export const v = 1;\n");
  writeFileSync(path.join(rootDeleted, "apps", "src", "gone.ts"), "export const gone = 1;\n");
  writeFileSync(path.join(rootDeleted, "apps", "dist", "index.html"), "<html>built</html>\n");
  recordSpaBuild(rootDeleted);
  rmSync(path.join(rootDeleted, "apps", "src", "gone.ts"));
  assert.equal(isSpaBuildFresh(rootDeleted), false, "deleted source file must invalidate freshness");
  rmSync(path.join(rootDeleted, "apps", "dist", "index.html"));
  assert.throws(() => recordSpaBuild(rootDeleted), /missing or empty/);
});
