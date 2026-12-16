import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { chmodSync, mkdtempSync, readFileSync, rmSync, symlinkSync, writeFileSync } from "node:fs";
import os from "node:os";
import path from "node:path";
import test from "node:test";
import { managedBinDir, releaseAssetName, vendorBinPath } from "../bin/install.mjs";
import { main, resolveMawamBinary } from "../bin/mawam.mjs";

test("managedBinDir honors MAWAM_HOME and XDG_DATA_HOME", () => {
  assert.equal(
    managedBinDir({ MAWAM_HOME: "/tmp/custom-mawam" }, "/home/tester"),
    path.join(path.resolve("/tmp/custom-mawam"), "bin"),
  );
  assert.equal(
    managedBinDir({ XDG_DATA_HOME: "/tmp/xdg-data" }, "/home/tester"),
    path.join(path.resolve("/tmp/xdg-data"), "mawam", "bin"),
  );
  assert.equal(
    managedBinDir({}, "/home/tester"),
    path.join("/home/tester", ".local", "share", "mawam", "bin"),
  );
});

test("releaseAssetName and vendorBinPath match platform/arch layout", () => {
  assert.equal(releaseAssetName("linux", "x64"), "mawam_linux_amd64");
  assert.equal(releaseAssetName("darwin", "arm64"), "mawam_darwin_arm64");
  assert.equal(releaseAssetName("win32", "x64"), "mawam_windows_amd64.exe");
  assert.ok(vendorBinPath("linux", "x64", "/pkg").endsWith(path.join("vendor", "linux-x64", "mawam")));
});

test("resolveMawamBinary delegates all CLI flags verbatim to native binary", () => {
  const tmp = mkdtempSync(path.join(os.tmpdir(), "mawam-cli-bin-"));
  const fakeBin = path.join(tmp, "fake-mawam.sh");
  const argsOut = path.join(tmp, "args.txt");
  writeFileSync(fakeBin, `#!/bin/sh\nprintf '%s\\n' "$@" > "${argsOut}"\n`);
  chmodSync(fakeBin, 0o755);

  const prevBin = process.env.MAWAM_BIN;
  process.env.MAWAM_BIN = fakeBin;
  try {
    const resolved = resolveMawamBinary();
    assert.equal(resolved?.source, "env");
    assert.equal(resolved?.path, fakeBin);

    const code = main(["serve", "--port", "9090", "--bind", "0.0.0.0"]);
    assert.equal(code, 0);
    assert.deepEqual(readFileSync(argsOut, "utf8").trim().split("\n"), ["serve", "--port", "9090", "--bind", "0.0.0.0"]);
  } finally {
    if (prevBin === undefined) delete process.env.MAWAM_BIN;
    else process.env.MAWAM_BIN = prevBin;
    rmSync(tmp, { recursive: true, force: true });
  }
});

test("symlinked executable resolves native binary from unrelated empty cwd", () => {
  const tmp = mkdtempSync(path.join(os.tmpdir(), "mawam-cli-symlink-"));
  const fakeBin = path.join(tmp, "fake-mawam.sh");
  const linkPath = path.join(tmp, "mawam");
  writeFileSync(fakeBin, "#!/bin/sh\necho 'mawam dev'\n");
  chmodSync(fakeBin, 0o755);
  try {
    symlinkSync(path.resolve(import.meta.dirname, "..", "bin", "mawam.mjs"), linkPath);
    const out = execFileSync(linkPath, ["version"], {
      cwd: tmp,
      encoding: "utf8",
      env: { ...process.env, MAWAM_BIN: fakeBin },
    }).trim();
    assert.equal(out, "mawam dev");
  } finally {
    rmSync(tmp, { recursive: true, force: true });
  }
});
