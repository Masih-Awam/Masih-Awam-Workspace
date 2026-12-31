import assert from "node:assert/strict";
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import os from "node:os";
import path from "node:path";
import test from "node:test";
import { buildReleaseSBOM, collectGoComponents, collectNpmComponents, validateReleaseSBOM, writeReleaseSBOM } from "../../scripts/release/sbom.mjs";

function fixtureRoot() {
  const root = mkdtempSync(path.join(os.tmpdir(), "mawam-sbom-"));
  const write = (rel, content) => {
    mkdirSync(path.dirname(path.join(root, rel)), { recursive: true });
    writeFileSync(path.join(root, rel), content);
  };
  write("apps/package-lock.json", JSON.stringify({
    lockfileVersion: 3,
    packages: {
      "": { name: "app" },
      "node_modules/alpha": { version: "1.2.3" },
      "node_modules/@scope/beta": { version: "2.0.0" },
    },
  }));
  const webLock = JSON.stringify({ lockfileVersion: 3, packages: { "": { name: "web" }, "node_modules/webdep": { version: "1.0.0" } } });
  write("web/package-lock.json", webLock);
  write("backend/internal/sandboxd/manifests/ts-lsp/package-lock.json", JSON.stringify({ lockfileVersion: 3, packages: { "": {}, "node_modules/tslsp": { version: "1.0.0" } } }));
  write("backend/internal/sandboxd/manifests/video/package-lock.json", JSON.stringify({ lockfileVersion: 3, packages: { "": {}, "node_modules/videodep": { version: "1.0.0" } } }));
  write("backend/go.mod", "module example.test/app\n\ngo 1.27.0\n\nrequire (\n\tgithub.com/example/lib v1.0.0\n\tgithub.com/other/x v0.2.0 // indirect\n)\nrequire github.com/single/dep v3.0.0\n");
  write("backend/cmd/mawam-desktop/go.mod", "module example.test/desktop\n\ngo 1.27.0\n\nrequire github.com/wailsapp/wails/v3 v3.2.0\n");
  write("backend/internal/sandboxd/manifests/gopls/go.mod", "module example.test/gopls\n\ngo 1.27.0\n\nrequire golang.org/x/tools/gopls v0.25.0\n");
  return root;
}

test("release SBOM is deterministic CycloneDX 1.6 with npm and Go purls", () => {
  const root = fixtureRoot();
  try {
    const npms = collectNpmComponents(root);
    assert.deepEqual(npms.map((c) => c.purl).sort(), [
      "pkg:npm/%40scope/beta@2.0.0",
      "pkg:npm/alpha@1.2.3",
      "pkg:npm/tslsp@1.0.0",
      "pkg:npm/videodep@1.0.0",
      "pkg:npm/webdep@1.0.0",
    ]);
    const gos = collectGoComponents(root);
    assert.deepEqual(gos.map((c) => c.purl).sort(), [
      "pkg:golang/github.com/example/lib@v1.0.0",
      "pkg:golang/github.com/other/x@v0.2.0",
      "pkg:golang/github.com/single/dep@v3.0.0",
      "pkg:golang/github.com/wailsapp/wails/v3@v3.2.0",
      "pkg:golang/golang.org/x/tools/gopls@v0.25.0",
    ]);
    const one = buildReleaseSBOM({ version: "1.2.3", revision: "a".repeat(40), root });
    const two = buildReleaseSBOM({ version: "1.2.3", revision: "a".repeat(40), root });
    assert.equal(one.bomFormat, "CycloneDX");
    assert.equal(one.specVersion, "1.6");
    assert.match(one.serialNumber, /^urn:uuid:/);
    assert.deepEqual(one, two);
    assert.equal(one.components.length, 10);
    const different = buildReleaseSBOM({ version: "1.2.3", revision: "b".repeat(40), root });
    assert.notEqual(one.serialNumber, different.serialNumber);
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});

test("release SBOM writes a valid JSON file and rejects missing inputs", () => {
  const root = fixtureRoot();
  const out = path.join(root, "out", "sbom.cdx.json");
  try {
    const sbom = writeReleaseSBOM({ version: "1.2.3", revision: "c".repeat(40), root, out });
    const parsed = JSON.parse(readFileSync(out, "utf8"));
    assert.equal(parsed.serialNumber, sbom.serialNumber);
    assert.equal(parsed.components.length, 10);
    assert.throws(() => buildReleaseSBOM({ version: "", revision: "c".repeat(40), root }), /version and revision/);
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});

test("release SBOM fails closed when a required manifest is missing or malformed", () => {
  const root = fixtureRoot();
  try {
    rmSync(path.join(root, "backend/internal/sandboxd/manifests/video/package-lock.json"));
    assert.throws(() => buildReleaseSBOM({ version: "1.2.3", revision: "d".repeat(40), root }), /missing required npm manifest/);
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
  const bad = fixtureRoot();
  try {
    writeFileSync(path.join(bad, "backend/go.mod"), "not a go mod with no dependencies\\n");
    assert.throws(() => buildReleaseSBOM({ version: "1.2.3", revision: "e".repeat(40), root: bad }), /declares no dependencies/);
    assert.throws(() => validateReleaseSBOM({ bomFormat: "SPDX" }), /CycloneDX/);
  } finally {
    rmSync(bad, { recursive: true, force: true });
  }
});
