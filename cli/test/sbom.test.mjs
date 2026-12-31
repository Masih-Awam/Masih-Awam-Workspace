import assert from "node:assert/strict";
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import os from "node:os";
import path from "node:path";
import test from "node:test";
import { buildReleaseSBOM, collectGoComponents, collectNpmComponents, writeReleaseSBOM } from "../../scripts/release/sbom.mjs";

function fixtureRoot() {
  const root = mkdtempSync(path.join(os.tmpdir(), "mawam-sbom-"));
  writeFileSync(path.join(root, "package-lock.json"), JSON.stringify({
    lockfileVersion: 3,
    packages: {
      "": { name: "root" },
      "node_modules/alpha": { version: "1.2.3" },
      "node_modules/@scope/beta": { version: "2.0.0" },
    },
  }));
  mkdirSync(path.join(root, "backend"), { recursive: true });
  writeFileSync(path.join(root, "backend", "go.mod"), "module example.test/app\n\ngo 1.27.0\n\nrequire (\n\tgithub.com/example/lib v1.0.0\n\tgithub.com/other/x v0.2.0 // indirect\n)\nrequire github.com/single/dep v3.0.0\n");
  return root;
}

test("release SBOM is deterministic CycloneDX 1.6 with npm and Go purls", () => {
  const root = fixtureRoot();
  try {
    const npms = collectNpmComponents(root);
    assert.deepEqual(npms.map((c) => c.purl).sort(), [
      "pkg:npm/%40scope/beta@2.0.0",
      "pkg:npm/alpha@1.2.3",
    ]);
    const gos = collectGoComponents(root);
    assert.deepEqual(gos.map((c) => c.purl).sort(), [
      "pkg:golang/github.com/example/lib@v1.0.0",
      "pkg:golang/github.com/other/x@v0.2.0",
      "pkg:golang/github.com/single/dep@v3.0.0",
    ]);
    const one = buildReleaseSBOM({ version: "1.2.3", revision: "a".repeat(40), root });
    const two = buildReleaseSBOM({ version: "1.2.3", revision: "a".repeat(40), root });
    assert.equal(one.bomFormat, "CycloneDX");
    assert.equal(one.specVersion, "1.6");
    assert.match(one.serialNumber, /^urn:uuid:/);
    assert.deepEqual(one, two);
    assert.equal(one.components.length, 5);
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
    assert.equal(parsed.components.length, 5);
    assert.throws(() => buildReleaseSBOM({ version: "", revision: "c".repeat(40), root }), /version and revision/);
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});
