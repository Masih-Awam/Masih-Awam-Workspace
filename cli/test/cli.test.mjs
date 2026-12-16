import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { chmodSync, existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, symlinkSync, writeFileSync } from "node:fs";
import os from "node:os";
import path from "node:path";
import test from "node:test";
import { Readable } from "node:stream";
import {
  binaryName,
  buildFromRepo,
  downloadRelease,
  ensureNativeBinary,
  isInstallEntrypoint,
  managedBinDir,
  releaseAssetName,
  vendorBinPath,
} from "../bin/install.mjs";
import { findOnPath, isMainEntrypoint, main, resolveMawamBinary, safeRealpath } from "../bin/mawam.mjs";

test("managedBinDir honors MAWAM_HOME, XDG_DATA_HOME, and default home dir", () => {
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
  assert.ok(managedBinDir().endsWith(path.join("bin")));
});

test("binaryName, releaseAssetName, and vendorBinPath handle supported and unsupported targets", () => {
  assert.equal(binaryName("win32"), "mawam.exe");
  assert.equal(binaryName("linux"), "mawam");
  assert.equal(binaryName(), process.platform === "win32" ? "mawam.exe" : "mawam");
  assert.equal(releaseAssetName("linux", "x64"), "mawam_linux_amd64");
  assert.equal(releaseAssetName("darwin", "arm64"), "mawam_darwin_arm64");
  assert.equal(releaseAssetName("win32", "x64"), "mawam_windows_amd64.exe");
  assert.equal(releaseAssetName("freebsd", "x64"), null);
  assert.equal(releaseAssetName("linux", "ia32"), null);
  assert.ok(releaseAssetName() !== undefined);
  assert.ok(vendorBinPath("linux", "x64", "/pkg").endsWith(path.join("vendor", "linux-x64", "mawam")));
  assert.ok(vendorBinPath().includes("vendor"));
});

test("buildFromRepo handles missing main.go, missing go binary, failing build, null status, and success", () => {
  const tmp = mkdtempSync(path.join(os.tmpdir(), "mawam-cli-build-"));
  const dest = path.join(tmp, "out", "mawam");
  try {
    assert.equal(buildFromRepo(dest, tmp), false);

    mkdirSync(path.join(tmp, "backend", "cmd", "mawam"), { recursive: true });
    writeFileSync(path.join(tmp, "backend", "cmd", "mawam", "main.go"), "package main\nfunc main() {}\n");

    assert.equal(buildFromRepo(dest, tmp, { spawnSync: () => ({ status: 1 }) }), false);
    assert.equal(
      buildFromRepo(dest, tmp, {
        spawnSync: (_cmd, args) => (args[0] === "version" ? { status: 0 } : { status: 1 }),
      }),
      false,
    );
    assert.equal(
      buildFromRepo(dest, tmp, {
        spawnSync: (_cmd, args) => (args[0] === "version" ? { status: 0 } : { status: null }),
      }),
      false,
    );
    assert.equal(
      buildFromRepo(dest, tmp, {
        spawnSync: (_cmd, args) => (args[0] === "version" ? { status: 0 } : { status: 0 }),
      }),
      true,
    );
  } finally {
    rmSync(tmp, { recursive: true, force: true });
  }
});

test("downloadRelease handles unsupported platforms, HTTP errors, and successful downloads", async () => {
  const tmp = mkdtempSync(path.join(os.tmpdir(), "mawam-cli-dl-"));
  try {
    assert.equal(await downloadRelease(path.join(tmp, "a"), "0.1.0", { platform: "aix", arch: "x64" }), false);
    assert.equal(
      await downloadRelease(path.join(tmp, "b"), "0.1.0", {
        platform: "linux",
        arch: "x64",
        fetch: async () => ({ ok: false, body: null }),
      }),
      false,
    );
    assert.equal(
      await downloadRelease(path.join(tmp, "c"), "0.1.0", {
        platform: "linux",
        arch: "x64",
        fetch: async () => ({ ok: true, body: null }),
      }),
      false,
    );

    const destPosix = path.join(tmp, "bin", "mawam");
    const okPosix = await downloadRelease(destPosix, undefined, {
      platform: "linux",
      arch: "x64",
      fetch: async () => ({ ok: true, body: Readable.toWeb(Readable.from([Buffer.from("bin")])) }),
    });
    assert.equal(okPosix, true);
    assert.equal(readFileSync(destPosix, "utf8"), "bin");

    const destWin = path.join(tmp, "bin", "mawam.exe");
    const okWin = await downloadRelease(destWin, "0.1.0", {
      platform: "win32",
      arch: "x64",
      fetch: async () => ({ ok: true, body: Readable.toWeb(Readable.from([Buffer.from("exe")])) }),
    });
    assert.equal(okWin, true);
    assert.equal(readFileSync(destWin, "utf8"), "exe");
  } finally {
    rmSync(tmp, { recursive: true, force: true });
  }
});

test("ensureNativeBinary resolves existing, repo-built, downloaded, failing, and null paths", async () => {
  const tmp = mkdtempSync(path.join(os.tmpdir(), "mawam-cli-ensure-"));
  try {
    const pkgExisting = path.join(tmp, "pkg-existing");
    const existingDest = vendorBinPath("linux", "x64", pkgExisting);
    mkdirSync(path.dirname(existingDest), { recursive: true });
    writeFileSync(existingDest, "ready");
    assert.equal(await ensureNativeBinary({ platform: "linux", arch: "x64", packageRoot: pkgExisting }), existingDest);

    const pkgRepo = path.join(tmp, "pkg-repo");
    const repoRoot = path.join(tmp, "repo");
    mkdirSync(path.join(repoRoot, "backend", "cmd", "mawam"), { recursive: true });
    writeFileSync(path.join(repoRoot, "backend", "cmd", "mawam", "main.go"), "package main\n");
    const repoBuilt = await ensureNativeBinary({
      platform: "linux",
      arch: "x64",
      packageRoot: pkgRepo,
      repoRoot,
      spawnSync: () => ({ status: 0 }),
    });
    assert.equal(repoBuilt, vendorBinPath("linux", "x64", pkgRepo));

    const pkgDl = path.join(tmp, "pkg-dl");
    const dlBuilt = await ensureNativeBinary({
      platform: "linux",
      arch: "x64",
      packageRoot: pkgDl,
      repoRoot: tmp,
      fetch: async () => ({ ok: true, body: Readable.toWeb(Readable.from([Buffer.from("dl")])) }),
    });
    assert.equal(dlBuilt, vendorBinPath("linux", "x64", pkgDl));
    assert.ok(existsSync(dlBuilt));

    assert.equal(
      await ensureNativeBinary({
        platform: "linux",
        arch: "x64",
        packageRoot: path.join(tmp, "pkg-none"),
        repoRoot: tmp,
        fetch: async () => ({ ok: false, body: null }),
      }),
      null,
    );

    assert.equal(
      await ensureNativeBinary({
        platform: "linux",
        arch: "x64",
        packageRoot: path.join(tmp, "pkg-throw"),
        repoRoot: tmp,
        fetch: async () => {
          throw new Error("network down");
        },
      }),
      null,
    );
  } finally {
    rmSync(tmp, { recursive: true, force: true });
  }
});

test("isInstallEntrypoint checks argv[1] and install.mjs runs cleanly as a script", async () => {
  assert.equal(isInstallEntrypoint(""), false);
  const installScript = path.resolve(import.meta.dirname, "..", "bin", "install.mjs");
  assert.equal(isInstallEntrypoint(installScript), true);
  assert.equal(isInstallEntrypoint("/tmp/not-install.mjs"), false);
  const vendorDir = path.resolve(import.meta.dirname, "..", "vendor");
  const hadVendor = existsSync(vendorDir);
  try {
    execFileSync(process.execPath, [installScript], { stdio: "ignore" });
    assert.equal(typeof (await ensureNativeBinary()), "string");
    assert.equal(buildFromRepo(path.join(os.tmpdir(), "mawam-unused-dest")), true);
  } finally {
    if (!hadVendor) rmSync(vendorDir, { recursive: true, force: true });
  }
});

test("downloadRelease uses default options when omitted", async () => {
  const prevFetch = globalThis.fetch;
  globalThis.fetch = async () => ({ ok: false, body: null });
  try {
    assert.equal(await downloadRelease(path.join(os.tmpdir(), "mawam-default-dl")), false);
  } finally {
    globalThis.fetch = prevFetch;
  }
});

test("safeRealpath, findOnPath, resolveMawamBinary, main, and isMainEntrypoint cover all branches", () => {
  const tmp = mkdtempSync(path.join(os.tmpdir(), "mawam-cli-bin-"));
  const fakeBin = path.join(tmp, "fake-mawam.sh");
  const argsOut = path.join(tmp, "args.txt");
  writeFileSync(fakeBin, `#!/bin/sh\nprintf '%s\\n' "$@" > "${argsOut}"\n`);
  chmodSync(fakeBin, 0o755);

  try {
    assert.equal(safeRealpath(path.join(tmp, "does-not-exist")), path.resolve(path.join(tmp, "does-not-exist")));
    assert.equal(safeRealpath(fakeBin), safeRealpath(fakeBin, (p) => p));

    // findOnPath: skip empty segment, missing candidate, self candidate, and pick valid candidate
    const selfCopyDir = path.join(tmp, "self-dir");
    const validDir = path.join(tmp, "valid-dir");
    mkdirSync(selfCopyDir, { recursive: true });
    mkdirSync(validDir, { recursive: true });
    const selfCandidate = path.join(selfCopyDir, "mawam");
    const mawamScript = path.resolve(import.meta.dirname, "..", "bin", "mawam.mjs");
    symlinkSync(mawamScript, selfCandidate);
    const pathBinary = path.join(validDir, "mawam");
    writeFileSync(pathBinary, "#!/bin/sh\nexit 0\n");
    chmodSync(pathBinary, 0o755);
    assert.equal(
      findOnPath("mawam", `${path.delimiter}${path.join(tmp, "missing")}${path.delimiter}${selfCopyDir}${path.delimiter}${validDir}`),
      pathBinary,
    );
    assert.equal(findOnPath("mawam", ""), null);
    assert.equal(findOnPath("mawam-nonexistent-xyz"), null);
    const prevPath = process.env.PATH;
    delete process.env.PATH;
    assert.equal(findOnPath("mawam-nonexistent-xyz"), null);
    process.env.PATH = prevPath;

    // env MAWAM_BIN
    const envRes = resolveMawamBinary({ env: { MAWAM_BIN: fakeBin }, repoRoot: tmp, packageRoot: tmp, homeDir: tmp });
    assert.deepEqual(envRes, { path: path.resolve(fakeBin), source: "env" });

    // vendor, repo-bin, managed, path, null
    const pkgDir = path.join(tmp, "pkg");
    const vPath = vendorBinPath("linux", "x64", pkgDir);
    mkdirSync(path.dirname(vPath), { recursive: true });
    writeFileSync(vPath, "v");
    assert.equal(resolveMawamBinary({ env: {}, platform: "linux", arch: "x64", packageRoot: pkgDir, repoRoot: tmp, homeDir: tmp })?.source, "vendor");

    const repoDir = path.join(tmp, "repo");
    mkdirSync(path.join(repoDir, "bin"), { recursive: true });
    writeFileSync(path.join(repoDir, "bin", "mawam"), "r");
    assert.equal(resolveMawamBinary({ env: {}, platform: "linux", arch: "x64", packageRoot: tmp, repoRoot: repoDir, homeDir: tmp })?.source, "repo-bin");

    const managedDir = path.join(tmp, "managed-home");
    const mBin = path.join(managedBinDir({ MAWAM_HOME: managedDir }, tmp), "mawam");
    mkdirSync(path.dirname(mBin), { recursive: true });
    writeFileSync(mBin, "m");
    assert.equal(resolveMawamBinary({ env: { MAWAM_HOME: managedDir }, platform: "linux", arch: "x64", packageRoot: tmp, repoRoot: tmp, homeDir: tmp })?.source, "managed");

    assert.equal(resolveMawamBinary({ env: { PATH: validDir }, platform: "linux", arch: "x64", packageRoot: tmp, repoRoot: tmp, homeDir: tmp })?.source, "path");
    assert.equal(resolveMawamBinary({ env: {}, platform: "linux", arch: "x64", packageRoot: tmp, repoRoot: tmp, homeDir: tmp }), null);
    assert.ok(resolveMawamBinary() !== undefined);

    // main(): missing binary, spawnSync error, null status, normal execution
    const errs = [];
    assert.equal(main(["--help"], { resolve: () => null, error: (m) => errs.push(m) }), 1);
    assert.equal(errs.length, 2);

    const spawnErrs = [];
    assert.equal(
      main(["--help"], {
        resolve: () => ({ path: "/bad/bin", source: "env" }),
        spawnSync: () => ({ error: new Error("ENOENT") }),
        error: (m) => spawnErrs.push(m),
      }),
      1,
    );
    assert.ok(spawnErrs[0].includes("ENOENT"));

    assert.equal(
      main([], {
        resolve: () => ({ path: fakeBin, source: "env" }),
        spawnSync: () => ({ status: null }),
      }),
      1,
    );

    const prevBin = process.env.MAWAM_BIN;
    process.env.MAWAM_BIN = fakeBin;
    try {
      const code = main(["serve", "--port", "9090", "--bind", "0.0.0.0"]);
      assert.equal(code, 0);
      assert.deepEqual(readFileSync(argsOut, "utf8").trim().split("\n"), ["serve", "--port", "9090", "--bind", "0.0.0.0"]);
    } finally {
      if (prevBin === undefined) delete process.env.MAWAM_BIN;
      else process.env.MAWAM_BIN = prevBin;
    }

    // isMainEntrypoint
    assert.equal(isMainEntrypoint(""), false);
    assert.equal(isMainEntrypoint(mawamScript), true);
    assert.equal(isMainEntrypoint(path.join(tmp, "missing.mjs")), false);
  } finally {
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
