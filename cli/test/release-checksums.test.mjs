import assert from "node:assert/strict";
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import os from "node:os";
import path from "node:path";
import test from "node:test";
import { prepareChecksums } from "../../scripts/release/checksums.mjs";
import { EXPECTED_ASSETS, buildChecksumsAsset, collectLocalAssets } from "../../scripts/release/publish.mjs";
import { parseChecksumManifest } from "../../scripts/release/version.mjs";

function syntheticAsset(name) {
  const tail = Buffer.from(`binary:${name}`, "utf8");
  if (name.endsWith(".dmg")) {
    const buf = Buffer.alloc(1200 + tail.length, 0);
    buf.write("koly", buf.length - 512, "ascii");
    tail.copy(buf, 16);
    return buf;
  }
  if (name.endsWith(".exe")) {
    const buf = Buffer.alloc(256 + tail.length, 0);
    buf[0] = 0x4d; buf[1] = 0x5a;
    buf.writeUInt32LE(0x80, 0x3c);
    buf.write("PE\0\0", 0x80, "ascii");
    buf.writeUInt16LE(0x8664, 0x84);
    tail.copy(buf, 200);
    return buf;
  }
  if (name === "mawam-cli-macos-amd64") {
    const buf = Buffer.alloc(128 + tail.length, 0);
    buf.writeUInt32LE(0xfeedfacf, 0);
    buf.writeUInt32LE(0x01000007, 4);
    tail.copy(buf, 64);
    return buf;
  }
  const buf = Buffer.alloc(128 + tail.length, 0);
  buf[0] = 0x7f; buf[1] = 0x45; buf[2] = 0x4c; buf[3] = 0x46; buf[4] = 2; buf[5] = 1;
  buf.writeUInt16LE(0x3e, 18);
  if (name.endsWith(".AppImage")) buf.write("AI\x02", 8, "ascii");
  tail.copy(buf, 64);
  return buf;
}
function writeAssets(dir) {
  mkdirSync(dir, { recursive: true });
  for (const name of EXPECTED_ASSETS) writeFileSync(path.join(dir, name), syntheticAsset(name));
}

test("prepareChecksums emits the exact six-asset publication checksum subject and fails on missing assets", () => {
  const tmp = mkdtempSync(path.join(os.tmpdir(), "mawam-checksums-"));
  try {
    const assetsDir = path.join(tmp, "release-assets");
    writeAssets(assetsDir);
    const out = path.join(tmp, "attestation-artifacts", "checksums.txt");
    const prepared = prepareChecksums({ assetsDir, out });
    const expected = buildChecksumsAsset(collectLocalAssets(assetsDir));
    assert.equal(readFileSync(out, "utf8"), expected.buffer.toString("utf8"));
    assert.equal(prepared.sha256, expected.sha256);
    const manifest = parseChecksumManifest(readFileSync(out, "utf8"));
    assert.deepEqual([...manifest.keys()].sort(), [...EXPECTED_ASSETS].sort());
    rmSync(path.join(assetsDir, "mawam-cli-macos-amd64"));
    assert.throws(() => prepareChecksums({ assetsDir, out: path.join(tmp, "missing.txt") }), /release assets|missing/i);
  } finally {
    rmSync(tmp, { recursive: true, force: true });
  }
});
