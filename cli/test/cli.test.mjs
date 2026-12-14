import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { mkdtempSync, rmSync, symlinkSync, writeFileSync } from "node:fs";
import os from "node:os";
import path from "node:path";
import test from "node:test";
import {
  BUNDLED_ASSETS_DIR,
  buildComposeArgs,
  composeFilesFor,
  main,
  parseArgs,
  resolveDeployment,
} from "../bin/mawam.mjs";

test("parseArgs parses commands and options accurately", () => {
  const parsed = parseArgs(["recover", "--with-nexus", "--nexus-url", "https://nexus.example.com/", "--dir", "/tmp/ws", "--bind-host", "0.0.0.0", "--build"]);
  assert.equal(parsed.command, "recover");
  assert.equal(parsed.flags.withNexus, true);
  assert.equal(parsed.flags.nexusUrl, "https://nexus.example.com");
  assert.equal(parsed.flags.explicitDir, true);
  assert.equal(parsed.flags.build, true);
  assert.equal(parsed.flags.dir, path.resolve("/tmp/ws"));
  assert.equal(parsed.flags.bindHost, "0.0.0.0");
});

test("resolveDeployment falls back to bundled assets when cwd has no compose.yaml", () => {
  const emptyDir = mkdtempSync(path.join(os.tmpdir(), "mawam-cli-empty-"));
  try {
    const dep = resolveDeployment(emptyDir, true, false);
    assert.equal(dep.source, "bundled");
    assert.equal(dep.files.length, 2);
    assert.equal(dep.files[0], path.join(BUNDLED_ASSETS_DIR, "compose.yaml"));
    assert.equal(dep.files[1], path.join(BUNDLED_ASSETS_DIR, "compose.nexus.yaml"));
  } finally {
    rmSync(emptyDir, { recursive: true, force: true });
  }
});

test("composeFilesFor and buildComposeArgs preserve overlays, stable project name, and zero -v", () => {
  const tmp = mkdtempSync(path.join(os.tmpdir(), "mawam-cli-unit-"));
  try {
    writeFileSync(path.join(tmp, "compose.yaml"), "services: {}\n");
    writeFileSync(path.join(tmp, "compose.nexus.yaml"), "services: {}\n");
    const files = composeFilesFor(tmp, true, true);
    assert.equal(files.length, 2);
    const args = buildComposeArgs(files, ["pull"], tmp);
    assert.deepEqual(args, [
      "compose",
      "-p",
      "masih-awam-workspace",
      "--project-directory",
      tmp,
      "-f",
      files[0],
      "-f",
      files[1],
      "pull",
    ]);
    assert.equal(args.includes("-v"), false);
  } finally {
    rmSync(tmp, { recursive: true, force: true });
  }
});

test("doctor returns non-zero exit code when Studio or Nexus /healthz/ready is unreachable", async () => {
  const prevStudioUrl = process.env.MAWAM_STUDIO_URL;
  const prevNexusUrl = process.env.MAWAM_NEXUS_URL;
  process.env.MAWAM_STUDIO_URL = "http://127.0.0.1:19999";
  process.env.MAWAM_NEXUS_URL = "http://127.0.0.1:19998";
  try {
    assert.equal(await main(["doctor"]), 1);
    assert.equal(await main(["doctor", "--with-nexus"]), 1);
    assert.equal(await main(["doctor", "--nexus-url", "http://127.0.0.1:19998"]), 1);
  } finally {
    if (prevStudioUrl === undefined) delete process.env.MAWAM_STUDIO_URL;
    else process.env.MAWAM_STUDIO_URL = prevStudioUrl;
    if (prevNexusUrl === undefined) delete process.env.MAWAM_NEXUS_URL;
    else process.env.MAWAM_NEXUS_URL = prevNexusUrl;
  }
});

test("symlinked executable runs from an unrelated empty directory", () => {
  const emptyDir = mkdtempSync(path.join(os.tmpdir(), "mawam-cli-symlink-"));
  const linkPath = path.join(emptyDir, "mawam");
  try {
    symlinkSync(path.resolve(BUNDLED_ASSETS_DIR, "..", "bin", "mawam.mjs"), linkPath);
    const versionOut = execFileSync(linkPath, ["--version"], { cwd: emptyDir, encoding: "utf8" }).trim();
    assert.equal(versionOut, "0.1.0");
  } finally {
    rmSync(emptyDir, { recursive: true, force: true });
  }
});

test("main prints help and version cleanly", async () => {
  assert.equal(await main(["--help"]), 0);
  assert.equal(await main(["--version"]), 0);
});
