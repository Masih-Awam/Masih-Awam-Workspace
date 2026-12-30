import test from "node:test";
import assert from "node:assert/strict";
import { existsSync, mkdirSync, mkdtempSync, readFileSync, statSync, symlinkSync, utimesSync, writeFileSync } from "node:fs";
import os from "node:os";
import path from "node:path";
import { syncWebui } from "./sync-webui.mjs";

function makeFixture() {
  const root = mkdtempSync(path.join(os.tmpdir(), "mawam-sync-"));
  mkdirSync(path.join(root, "apps/dist/assets"), { recursive: true });
  mkdirSync(path.join(root, "skills/demo"), { recursive: true });
  mkdirSync(path.join(root, "backend/internal/webui"), { recursive: true });
  writeFileSync(path.join(root, "apps/dist/index.html"), "<html>v1</html>");
  writeFileSync(path.join(root, "apps/dist/assets/app.js"), "console.log(1)");
  writeFileSync(path.join(root, "skills/demo/SKILL.md"), "# Skill v1\n");
  return root;
}

test("no-op sync performs zero writes and preserves mtimes", () => {
  const root = makeFixture();
  const first = syncWebui({ rootDir: root, quiet: true });
  assert.equal(first.updated, 3);
  const distFile = path.join(root, "backend/internal/webui/dist/assets/app.js");
  const skillFile = path.join(root, "backend/internal/webui/skills/demo/SKILL.md");
  const oldTime = new Date("2020-01-02T03:04:05Z");
  utimesSync(distFile, oldTime, oldTime);
  const beforeDist = statSync(distFile).mtimeMs;
  const beforeSkill = statSync(skillFile).mtimeMs;
  const second = syncWebui({ rootDir: root, quiet: true });
  assert.equal(second.updated, 0);
  assert.equal(second.removed, 0);
  assert.equal(second.changed, 0);
  assert.equal(second.manifestChanged, false);
  assert.equal(statSync(distFile).mtimeMs, beforeDist);
  assert.equal(statSync(skillFile).mtimeMs, beforeSkill);
});

test("changed/deleted files sync safely and preserve unrelated files", () => {
  const root = makeFixture();
  syncWebui({ rootDir: root, quiet: true });
  const dest = path.join(root, "backend/internal/webui/dist");
  writeFileSync(path.join(dest, ".keep"), "");
  const untouched = path.join(dest, "assets/app.js");
  const untouchedTime = new Date("2021-05-06T07:08:09Z");
  utimesSync(untouched, untouchedTime, untouchedTime);
  writeFileSync(path.join(root, "apps/dist/index.html"), "<html>v2</html>");
  writeFileSync(path.join(root, "apps/dist/assets/new.js"), "new()");
  const result = syncWebui({ rootDir: root, quiet: true });
  assert.equal(result.updated, 2);
  assert.equal(readFileSync(path.join(dest, "index.html"), "utf8"), "<html>v2</html>");
  assert.equal(existsSync(path.join(dest, "assets/new.js")), true);
  assert.equal(existsSync(path.join(dest, ".keep")), true);
  assert.equal(statSync(untouched).mtimeMs, untouchedTime.getTime());
});

test("corrupt manifest and stale temp files recover by content comparison", () => {
  const root = makeFixture();
  syncWebui({ rootDir: root, quiet: true });
  const manifest = path.join(root, "backend/internal/webui/.sync-manifest.json");
  writeFileSync(manifest, "{corrupt");
  const stale = path.join(root, "backend/internal/webui/dist/.mawam-sync-stale.tmp");
  writeFileSync(stale, "partial");
  const result = syncWebui({ rootDir: root, quiet: true });
  assert.equal(existsSync(stale), false);
  assert.equal(result.manifestChanged, true);
  assert.equal(result.updated, 3);
  assert.equal(JSON.parse(readFileSync(manifest, "utf8")).version, 1);
});

test("skills-only sync does not touch SPA destination", () => {
  const root = makeFixture();
  syncWebui({ rootDir: root, quiet: true });
  const distIndex = path.join(root, "backend/internal/webui/dist/index.html");
  const oldTime = new Date("2022-02-02T02:02:02Z");
  utimesSync(distIndex, oldTime, oldTime);
  writeFileSync(path.join(root, "apps/dist/index.html"), "<html>spa-updated</html>");
  writeFileSync(path.join(root, "skills/demo/SKILL.md"), "# Skill v2\n");
  const skillsOnly = syncWebui({ rootDir: root, spa: false, skills: true, quiet: true });
  assert.equal(skillsOnly.updated, 1);
  assert.equal(readFileSync(distIndex, "utf8"), "<html>v1</html>");
  assert.equal(statSync(distIndex).mtimeMs, oldTime.getTime());
  assert.equal(readFileSync(path.join(root, "backend/internal/webui/skills/demo/SKILL.md"), "utf8"), "# Skill v2\n");
});

test("missing SPA output fails closed without deleting existing destination", () => {
  const root = makeFixture();
  syncWebui({ rootDir: root, quiet: true });
  const destIndex = path.join(root, "backend/internal/webui/dist/index.html");
  writeFileSync(path.join(root, "apps/dist/index.html"), "");
  assert.throws(() => syncWebui({ rootDir: root, quiet: true }), /missing required file index.html/);
  assert.equal(readFileSync(destIndex, "utf8"), "<html>v1</html>");
});

test("symlinked destination is rejected without following it", () => {
  const root = makeFixture();
  const outside = mkdtempSync(path.join(os.tmpdir(), "mawam-outside-"));
  mkdirSync(path.join(root, "backend/internal/webui"), { recursive: true });
  try {
    symlinkSync(outside, path.join(root, "backend/internal/webui/dist"));
  } catch {
    return;
  }
  assert.throws(() => syncWebui({ rootDir: root, quiet: true }), /not a real directory/);
  assert.equal(existsSync(path.join(outside, "index.html")), false);
});
