import assert from "node:assert/strict";
import { mkdtempSync, rmSync, writeFileSync } from "node:fs";
import os from "node:os";
import path from "node:path";
import test from "node:test";
import { buildComposeArgs, composeFilesFor, main, parseArgs } from "../bin/mawam.mjs";

test("parseArgs parses commands and options accurately", () => {
  const parsed = parseArgs(["start", "--with-nexus", "--dir", "/tmp/ws", "--bind-host", "0.0.0.0"]);
  assert.equal(parsed.command, "start");
  assert.equal(parsed.flags.withNexus, true);
  assert.equal(parsed.flags.dir, path.resolve("/tmp/ws"));
  assert.equal(parsed.flags.bindHost, "0.0.0.0");
});

test("composeFilesFor and buildComposeArgs preserve overlays without -v", () => {
  const tmp = mkdtempSync(path.join(os.tmpdir(), "mawam-cli-unit-"));
  try {
    writeFileSync(path.join(tmp, "compose.yaml"), "services: {}\n");
    writeFileSync(path.join(tmp, "compose.nexus.yaml"), "services: {}\n");
    const files = composeFilesFor(tmp, true);
    assert.equal(files.length, 2);
    const args = buildComposeArgs(files, ["stop"]);
    assert.deepEqual(args, ["compose", "-f", files[0], "-f", files[1], "stop"]);
  } finally {
    rmSync(tmp, { recursive: true, force: true });
  }
});

test("main prints help and version cleanly", async () => {
  assert.equal(await main(["--help"]), 0);
  assert.equal(await main(["--version"]), 0);
});
