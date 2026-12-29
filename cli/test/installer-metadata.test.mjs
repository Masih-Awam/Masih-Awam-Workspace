import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import os from "node:os";
import path from "node:path";
import test from "node:test";
import { CLI_VERSION, loadBundledChecksums, normalizeTrustedSha256 } from "../bin/install.mjs";

test("normalizeTrustedSha256 and loadBundledChecksums validate manifest metadata without placeholders", () => {
  assert.equal(normalizeTrustedSha256(null), null);
  assert.equal(normalizeTrustedSha256("not-hex"), null);
  assert.equal(normalizeTrustedSha256("0".repeat(64)), null);
  assert.equal(normalizeTrustedSha256(` ${"A".repeat(64)} `), "a".repeat(64));

  const pkg = JSON.parse(readFileSync(path.resolve(import.meta.dirname, "..", "package.json"), "utf8"));
  assert.equal(CLI_VERSION, pkg.version);
  assert.deepEqual(pkg.cpu, ["x64"]);
  assert.equal(pkg.os.includes("linux") && pkg.os.includes("darwin") && pkg.os.includes("win32"), true);

  const manifest = loadBundledChecksums();
  assert.ok(manifest && typeof manifest === "object" && !Array.isArray(manifest));
  const serialized = JSON.stringify(manifest);
  assert.equal(serialized.includes("0".repeat(64)), false);
  assert.equal(/arm64/i.test(serialized), false);
  for (const [version, assets] of Object.entries(manifest)) {
    assert.ok(version.length > 0);
    for (const [asset, digest] of Object.entries(assets)) {
      assert.ok(["mawam-cli-linux-amd64", "mawam-cli-macos-amd64", "mawam-cli-windows-amd64.exe"].includes(asset));
      assert.equal(normalizeTrustedSha256(digest), digest);
    }
  }
  assert.equal(loadBundledChecksums(path.join(os.tmpdir(), "mawam-missing-manifest-dir")), null);
});
