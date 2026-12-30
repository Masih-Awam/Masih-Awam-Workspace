import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import path from "node:path";
import test from "node:test";

const repoRoot = path.resolve(import.meta.dirname, "..", "..");
const workflowDir = path.join(repoRoot, ".github", "workflows");

test("exactly one workflow entry point exists and only workflow_dispatch triggers it", () => {
  const workflowFiles = readdirSync(workflowDir).filter((name) => /\.ya?ml$/.test(name));
  assert.deepEqual(workflowFiles, ["ci.yml"]);
  const text = readFileSync(path.join(workflowDir, "ci.yml"), "utf8");
  assert.match(text, /^name: CI & Release$/m);
  assert.match(text, /^on:\n  workflow_dispatch:\n\nconcurrency:/m);
  const onSection = /^on:\n([\s\S]*?)^[A-Za-z]/m.exec(text)?.[1] ?? "";
  assert.equal(onSection.trim(), "workflow_dispatch:");
  assert.equal(/\b(push|pull_request|schedule|release|repository_dispatch|tags)\s*:/.test(onSection), false);
  assert.equal(/arm64/i.test(text), false);
  assert.equal(/db-integration\.yml/.test(text), false);
});

test("workflow preserves validation jobs, explicit release gating, and least-privilege permissions", () => {
  const text = readFileSync(path.join(workflowDir, "ci.yml"), "utf8");
  assert.match(text, /^permissions:\n  contents: read$/m);
  assert.match(text, /^  test-frontend:\n    name: Frontend Fast Check$/m);
  assert.match(text, /^  test-backend:\n    name: Backend Fast Check$/m);
  for (const job of [
    "resolve-version",
    "test-frontend",
    "test-backend",
    "release-gates",
    "connector-sqlite",
    "connector-postgres",
    "connector-mysql",
    "connector-mariadb",
    "e2e-connectivity",
    "build-release",
    "publish-release",
  ]) {
    assert.match(text, new RegExp(`^  ${job}:$`, "m"), `missing job ${job}`);
  }
  assert.equal(/\breport-status\b/.test(text), false, "manual workflow must not report required commit statuses");
  assert.equal((text.match(/^      statuses: write$/gm) ?? []).length, 0, "workflow must not request statuses: write");
  const publishIndex = text.indexOf("\n  publish-release:\n");
  const publishJob = text.slice(publishIndex);
  assert.match(publishJob, /^    if: github\.ref == 'refs\/heads\/main'$/m);
  assert.match(publishJob, /^    permissions:\n      contents: write$/m);
  assert.match(publishJob, /^      group: mawam-release-publish$/m);
  assert.match(publishJob, /^      cancel-in-progress: false$/m);
  assert.match(publishJob, /scripts\/release\/publish\.mjs/);
  for (const requiredNeed of [
    "resolve-version",
    "build-release",
    "test-frontend",
    "test-backend",
    "release-gates",
    "connector-sqlite",
    "connector-postgres",
    "connector-mysql",
    "connector-mariadb",
    "e2e-connectivity",
  ]) {
    assert.match(publishJob, new RegExp(`^      - ${requiredNeed}$`, "m"));
  }
  assert.match(text, /node --test cli\/test\/\*\.test\.mjs/);
  assert.equal(/contents: write/.test(text.slice(0, publishIndex)), false, "only publish job may request write permission");
});

test("workflow resolves reruns by run marker and uses attempt-safe exact artifacts", () => {
  const text = readFileSync(path.join(workflowDir, "ci.yml"), "utf8");
  assert.match(text, /gh api --paginate --slurp "repos\/\$GITHUB_REPOSITORY\/releases\?per_page=100"/);
  assert.match(text, /--run-id "\$GITHUB_RUN_ID"/);
  assert.match(text, /--releases-file "\$RUNNER_TEMP\/release-list\.json"/);

  const uploadBlocks = text.split("uses: actions/upload-artifact@v7").slice(1);
  assert.equal(uploadBlocks.length, 3, "expected SPA, Windows screenshot evidence, and native release artifact uploads");
  for (const block of uploadBlocks) {
    assert.match(block.slice(0, 400), /overwrite: true/, "every artifact upload must overwrite on retry");
  }
  assert.match(uploadBlocks[0].slice(0, 400), /name: frontend-app-dist/);
  assert.match(text, /name: windows-desktop-smoke-screenshot\n          path: windows-desktop-smoke\.png\n          if-no-files-found: error\n          overwrite: true/);
  assert.equal((text.match(/^          overwrite: true$/gm) ?? []).length, 3);
  for (const name of ["release-linux", "release-windows", "release-darwin"]) {
    assert.match(text, new RegExp(`^          name: ${name}$`, "m"));
  }
  for (const step of [
    "node scripts/desktop/package.mjs",
    "node scripts/release/desktop-smoke.mjs",
    "node scripts/desktop/native-smoke.mjs",
    "github.com/wailsapp/wails/v3/cmd/wails3@v3.2.0",
    "libwebkit2gtk-4.1-dev",
    "choco install nsis",
  ]) {
    assert.ok(text.includes(step), `workflow missing desktop packaging/smoke step: ${step}`);
  }
  assert.equal((text.match(/^          digest-mismatch: error$/gm) ?? []).length, 3);
  assert.equal(/pattern: release-\*/.test(text), false);
  assert.equal(/merge-multiple: true/.test(text), false);
  for (const step of [
    "go vet -tags \"production,gtk3\" ./...",
    "go test -race -tags \"production,gtk3\" ./...",
    "govulncheck@latest -tags=production,gtk3 ./...",
    "working-directory: backend/cmd/mawam-desktop",
    "--platform windows --artifact \"dist-release/mawam-desktop-windows-amd64-setup.exe\"",
    "--platform darwin --artifact \"dist-release/mawam-desktop-macos-amd64.dmg\"",
  ]) {
    assert.ok(text.includes(step), `workflow missing nested/desktop native verification step: ${step}`);
  }
  assert.equal(text.includes("--capability-only"), false, "release build must not use capability-only desktop smoke");
  assert.equal(text.includes("--allow-headless-skip"), false, "release build must not skip headless GUI launch");
});

test("build matrix contains exactly Linux, Windows, and macOS AMD64 targets", () => {
  const text = readFileSync(path.join(workflowDir, "ci.yml"), "utf8");
  for (const asset of ["mawam-cli-linux-amd64", "mawam-cli-windows-amd64.exe", "mawam-cli-macos-amd64"]) {
    assert.ok(text.includes(`asset: ${asset}`), `missing asset ${asset}`);
  }
  const assetLines = [...text.matchAll(/^\s+asset:\s+(\S+)$/gm)].map((match) => match[1]);
  assert.deepEqual(assetLines.sort(), ["mawam-cli-linux-amd64", "mawam-cli-macos-amd64", "mawam-cli-windows-amd64.exe"]);
  const desktopAssetLines = [...text.matchAll(/^\s+desktop_asset:\s+(\S+)$/gm)].map((match) => match[1]);
  assert.deepEqual(desktopAssetLines.sort(), [
    "mawam-desktop-linux-amd64.AppImage",
    "mawam-desktop-macos-amd64.dmg",
    "mawam-desktop-windows-amd64-setup.exe",
  ]);
  assert.match(text, /^\s+os: macos-15-intel$/m);
  assert.match(text, /^\s+os: windows-latest$/m);
  assert.match(text, /^\s+os: ubuntu-latest$/m);
  assert.match(text, /GOARCH: amd64/);
  assert.match(text, /node scripts\/release\/smoke\.mjs/);
});
