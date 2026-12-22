import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { createHash } from "node:crypto";
import {
  chmodSync,
  existsSync,
  mkdirSync,
  mkdtempSync,
  readdirSync,
  readFileSync,
  rmSync,
  symlinkSync,
  writeFileSync,
} from "node:fs";
import os from "node:os";
import path from "node:path";
import test from "node:test";
import { Readable } from "node:stream";
import {
  binaryName,
  buildFromRepo,
  CLI_VERSION,
  downloadRelease,
  ensureNativeBinary,
  isInstallEntrypoint,
  isUsableBinary,
  loadBundledChecksums,
  managedBinDir,
  normalizeTrustedSha256,
  parseChecksumForAsset,
  platformCompatibilityMessage,
  releaseAssetName,
  runInstall,
  vendorBinPath,
} from "../bin/install.mjs";
import { findOnPath, isMainEntrypoint, main, resolveMawamBinary, safeRealpath } from "../bin/mawam.mjs";

function sha256Hex(content) {
  return createHash("sha256").update(content).digest("hex");
}

function mockReleaseFetch(payloadByAsset, checksumTextOverride) {
  return async (url) => {
    if (String(url).endsWith("checksums.txt") || String(url).includes("custom-checksums")) {
      if (checksumTextOverride === null) return { ok: false, status: 404, text: async () => "" };
      const body =
        checksumTextOverride ??
        Object.entries(payloadByAsset)
          .map(([asset, buf]) => `${sha256Hex(buf)}  ${asset}`)
          .join("\n");
      return { ok: true, text: async () => body };
    }
    const assetName = String(url).split("/").pop();
    const payload = payloadByAsset[assetName];
    if (!payload) return { ok: false, body: null };
    return { ok: true, body: Readable.toWeb(Readable.from([Buffer.from(payload)])) };
  };
}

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

test("downloadRelease handles unsupported platforms, HTTP errors, checksum verification, and attestation hooks", async () => {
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

    // Valid checksum via bundled release-checksums.json in packageRoot
    const bundledPkg = path.join(tmp, "bundled-pkg");
    mkdirSync(bundledPkg, { recursive: true });
    writeFileSync(
      path.join(bundledPkg, "release-checksums.json"),
      JSON.stringify({ [CLI_VERSION]: { mawam_linux_amd64: sha256Hex("bin") } }),
    );
    const destPosix = path.join(tmp, "bin", "mawam");
    const okPosix = await downloadRelease(destPosix, undefined, {
      platform: "linux",
      arch: "x64",
      packageRoot: bundledPkg,
      fetch: mockReleaseFetch({ mawam_linux_amd64: "bin" }),
    });
    assert.equal(okPosix, true);
    assert.equal(readFileSync(destPosix, "utf8"), "bin");

    // Valid checksum via trustedChecksums option
    const destTrusted = path.join(tmp, "bin", "mawam-trusted");
    const okTrusted = await downloadRelease(destTrusted, "0.1.0", {
      platform: "linux",
      arch: "x64",
      trustedChecksums: { "0.1.0": { mawam_linux_amd64: sha256Hex("trusted-bin") } },
      fetch: mockReleaseFetch({ mawam_linux_amd64: "trusted-bin" }),
    });
    assert.equal(okTrusted, true);
    assert.equal(readFileSync(destTrusted, "utf8"), "trusted-bin");

    // Valid checksum via explicit custom checksumsUrl and Windows asset
    const destWin = path.join(tmp, "bin", "mawam.exe");
    const okWin = await downloadRelease(destWin, "0.1.0", {
      platform: "win32",
      arch: "x64",
      checksumsUrl: "https://example.test/custom-checksums.txt",
      fetch: mockReleaseFetch({ "mawam_windows_amd64.exe": "exe" }),
    });
    assert.equal(okWin, true);
    assert.equal(readFileSync(destWin, "utf8"), "exe");

    // Valid checksum via expectedSha256 + verifyArtifact pass
    const destHook = path.join(tmp, "bin", "mawam-hook");
    let hookCalled = false;
    const okHook = await downloadRelease(destHook, "0.1.0", {
      platform: "linux",
      arch: "x64",
      expectedSha256: sha256Hex("hook-bin").toUpperCase(),
      verifyArtifact: async (tmpPath, asset) => {
        hookCalled = true;
        assert.equal(asset, "mawam_linux_amd64");
        assert.equal(readFileSync(tmpPath, "utf8"), "hook-bin");
        return true;
      },
      fetch: mockReleaseFetch({ mawam_linux_amd64: "hook-bin" }),
    });
    assert.equal(okHook, true);
    assert.equal(hookCalled, true);

    // Tampered binary rejection against trusted metadata: tmp cleaned, dest not written
    const mismatchDir = path.join(tmp, "mismatch");
    const destMismatch = path.join(mismatchDir, "mawam");
    const okMismatch = await downloadRelease(destMismatch, "0.1.0", {
      platform: "linux",
      arch: "x64",
      trustedChecksums: { "0.1.0": { mawam_linux_amd64: sha256Hex("legitimate") } },
      fetch: mockReleaseFetch({ mawam_linux_amd64: "tampered" }),
    });
    assert.equal(okMismatch, false);
    assert.equal(existsSync(destMismatch), false);
    assert.deepEqual(readdirSync(mismatchDir), []);

    // Default path MUST NOT trust remote checksums.txt without explicit checksumsUrl/trustedChecksums
    let remoteChecksumsFetched = false;
    const destUntrustedRemote = path.join(mismatchDir, "mawam-untrusted-remote");
    const okUntrustedRemote = await downloadRelease(destUntrustedRemote, "0.1.0", {
      platform: "linux",
      arch: "x64",
      fetch: async (url) => {
        if (String(url).endsWith("checksums.txt")) {
          remoteChecksumsFetched = true;
        }
        return mockReleaseFetch({ mawam_linux_amd64: "attacker-bin" })(url);
      },
    });
    assert.equal(okUntrustedRemote, false);
    assert.equal(remoteChecksumsFetched, false);
    assert.equal(existsSync(destUntrustedRemote), false);
    assert.deepEqual(readdirSync(mismatchDir), []);

    // Placeholder all-zero digest in bundled release-checksums.json is rejected
    const destPlaceholder = path.join(mismatchDir, "mawam-placeholder");
    assert.equal(
      await downloadRelease(destPlaceholder, "0.1.0", {
        platform: "linux",
        arch: "x64",
        fetch: mockReleaseFetch({ mawam_linux_amd64: "bin" }),
      }),
      false,
    );
    assert.equal(existsSync(destPlaceholder), false);

    // Invalid expectedSha256 format rejection
    const destBadFmt = path.join(mismatchDir, "mawam-badfmt");
    assert.equal(
      await downloadRelease(destBadFmt, "0.1.0", {
        platform: "linux",
        arch: "x64",
        expectedSha256: "not-a-sha256",
        fetch: mockReleaseFetch({ mawam_linux_amd64: "bin" }),
      }),
      false,
    );
    assert.equal(existsSync(destBadFmt), false);

    // Missing checksum entry rejection in explicit checksumsUrl
    const destMissingEntry = path.join(mismatchDir, "mawam-missing-entry");
    assert.equal(
      await downloadRelease(destMissingEntry, "0.1.0", {
        platform: "linux",
        arch: "x64",
        checksumsUrl: "https://example.test/custom-checksums.txt",
        fetch: mockReleaseFetch({ mawam_linux_amd64: "bin" }, `${"a".repeat(64)}  mawam_darwin_arm64\n`),
      }),
      false,
    );
    assert.equal(existsSync(destMissingEntry), false);

    // Missing explicit checksumsUrl HTTP 404 rejection
    const destMissingFile = path.join(mismatchDir, "mawam-missing-file");
    assert.equal(
      await downloadRelease(destMissingFile, "0.1.0", {
        platform: "linux",
        arch: "x64",
        checksumsUrl: "https://example.test/custom-checksums.txt",
        fetch: mockReleaseFetch({ mawam_linux_amd64: "bin" }, null),
      }),
      false,
    );
    assert.equal(existsSync(destMissingFile), false);

    // Missing manifest file in packageRoot rejection
    const destMissingManifest = path.join(mismatchDir, "mawam-missing-manifest");
    assert.equal(
      await downloadRelease(destMissingManifest, "0.1.0", {
        platform: "linux",
        arch: "x64",
        packageRoot: path.join(tmp, "no-manifest-dir"),
        fetch: mockReleaseFetch({ mawam_linux_amd64: "bin" }),
      }),
      false,
    );
    assert.equal(existsSync(destMissingManifest), false);

    // verifyArtifact rejection: tmp cleaned, dest not written
    const destHookFail = path.join(mismatchDir, "mawam-hook-fail");
    assert.equal(
      await downloadRelease(destHookFail, "0.1.0", {
        platform: "linux",
        arch: "x64",
        expectedSha256: sha256Hex("bin"),
        verifyArtifact: async () => false,
        fetch: mockReleaseFetch({ mawam_linux_amd64: "bin" }),
      }),
      false,
    );
    assert.equal(existsSync(destHookFail), false);
    assert.deepEqual(readdirSync(mismatchDir), []);
  } finally {
    rmSync(tmp, { recursive: true, force: true });
  }
});

test("parseChecksumForAsset parses standard checksums.txt formats and ignores comments/blanks", () => {
  const hashA = "a".repeat(64);
  const hashB = "b".repeat(64);
  const text = [
    "# release checksums",
    "",
    "invalid line",
    `${hashA}  dist/mawam_linux_amd64`,
    `${hashB} *mawam_windows_amd64.exe`,
  ].join("\n");
  assert.equal(parseChecksumForAsset(text, "mawam_linux_amd64"), hashA);
  assert.equal(parseChecksumForAsset(text, "mawam_windows_amd64.exe"), hashB);
  assert.equal(parseChecksumForAsset(text, "mawam_darwin_arm64"), null);
});

test("ensureNativeBinary resolves alternative locations, repo-built, downloaded, failing, and null paths", async () => {
  const tmp = mkdtempSync(path.join(os.tmpdir(), "mawam-cli-ensure-"));
  try {
    // Respects MAWAM_BIN
    const customBin = path.join(tmp, "custom-mawam");
    writeFileSync(customBin, "custom");
    chmodSync(customBin, 0o755);
    assert.equal(
      await ensureNativeBinary({
        platform: "linux",
        arch: "x64",
        env: { MAWAM_BIN: customBin },
        packageRoot: path.join(tmp, "pkg-empty"),
        repoRoot: tmp,
        homeDir: tmp,
      }),
      customBin,
    );

    // Respects managedBinDir
    const managedHome = path.join(tmp, "managed-home");
    const managedBin = path.join(managedBinDir({ MAWAM_HOME: managedHome }, tmp), "mawam");
    mkdirSync(path.dirname(managedBin), { recursive: true });
    writeFileSync(managedBin, "managed");
    chmodSync(managedBin, 0o755);
    assert.equal(
      await ensureNativeBinary({
        platform: "linux",
        arch: "x64",
        env: { MAWAM_HOME: managedHome },
        packageRoot: path.join(tmp, "pkg-empty"),
        repoRoot: tmp,
        homeDir: tmp,
      }),
      managedBin,
    );

    const pkgExisting = path.join(tmp, "pkg-existing");
    const existingDest = vendorBinPath("linux", "x64", pkgExisting);
    mkdirSync(path.dirname(existingDest), { recursive: true });
    writeFileSync(existingDest, "ready");
    chmodSync(existingDest, 0o755);
    assert.equal(
      await ensureNativeBinary({ platform: "linux", arch: "x64", env: {}, homeDir: tmp, packageRoot: pkgExisting }),
      existingDest,
    );

    const pkgRepo = path.join(tmp, "pkg-repo");
    const repoRoot = path.join(tmp, "repo");
    mkdirSync(path.join(repoRoot, "backend", "cmd", "mawam"), { recursive: true });
    writeFileSync(path.join(repoRoot, "backend", "cmd", "mawam", "main.go"), "package main\n");
    const repoBuilt = await ensureNativeBinary({
      platform: "linux",
      arch: "x64",
      env: {},
      homeDir: tmp,
      packageRoot: pkgRepo,
      repoRoot,
      spawnSync: () => ({ status: 0 }),
    });
    assert.equal(repoBuilt, vendorBinPath("linux", "x64", pkgRepo));

    const pkgDl = path.join(tmp, "pkg-dl");
    const dlBuilt = await ensureNativeBinary({
      platform: "linux",
      arch: "x64",
      env: {},
      homeDir: tmp,
      packageRoot: pkgDl,
      repoRoot: tmp,
      trustedChecksums: { [CLI_VERSION]: { mawam_linux_amd64: sha256Hex("dl") } },
      fetch: mockReleaseFetch({ mawam_linux_amd64: "dl" }),
    });
    assert.equal(dlBuilt, vendorBinPath("linux", "x64", pkgDl));
    assert.ok(existsSync(dlBuilt));

    assert.equal(
      await ensureNativeBinary({
        platform: "linux",
        arch: "x64",
        env: {},
        homeDir: tmp,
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
        env: {},
        homeDir: tmp,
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

test("runInstall surfaces missing binary failure, recovery instructions, and MAWAM_ALLOW_MISSING_BIN override", async () => {
  const tmp = mkdtempSync(path.join(os.tmpdir(), "mawam-cli-runinstall-"));
  try {
    const errs = [];
    const code = await runInstall({
      platform: "linux",
      arch: "x64",
      env: {},
      homeDir: tmp,
      packageRoot: tmp,
      repoRoot: tmp,
      fetch: async () => ({ ok: false, body: null }),
      error: (m) => errs.push(m),
    });
    assert.equal(code, 1);
    const combined = errs.join("\n");
    assert.ok(combined.includes("go install"));
    assert.ok(combined.includes("MAWAM_BIN"));
    assert.ok(combined.includes("checksums"));

    const allowedErrs = [];
    const allowedCode = await runInstall({
      platform: "linux",
      arch: "x64",
      env: { MAWAM_ALLOW_MISSING_BIN: "1" },
      homeDir: tmp,
      packageRoot: tmp,
      repoRoot: tmp,
      fetch: async () => ({ ok: false, body: null }),
      error: (m) => allowedErrs.push(m),
    });
    assert.equal(allowedCode, 0);
    assert.equal(allowedErrs.length, 0);

    const winBin = path.join(tmp, "mawam.exe");
    writeFileSync(winBin, "exe");
    const winNotes = [];
    const winCode = await runInstall({
      platform: "win32",
      arch: "x64",
      env: { MAWAM_BIN: winBin },
      homeDir: tmp,
      packageRoot: tmp,
      repoRoot: tmp,
      error: (m) => winNotes.push(m),
    });
    assert.equal(winCode, 0);
    assert.ok(winNotes.some((m) => m.includes("Windows") && m.includes("Linux or macOS")));
  } finally {
    rmSync(tmp, { recursive: true, force: true });
  }
});

test("platformCompatibilityMessage returns guidance for Windows and unsupported targets", () => {
  assert.equal(platformCompatibilityMessage("linux", "x64"), null);
  assert.equal(platformCompatibilityMessage("darwin", "arm64"), null);

  const winMsg = platformCompatibilityMessage("win32", "x64");
  assert.ok(winMsg && winMsg.includes("Windows") && winMsg.includes("Linux or macOS"));

  const unsupMsg = platformCompatibilityMessage("freebsd", "x64");
  assert.ok(unsupMsg && unsupMsg.includes("freebsd/x64") && unsupMsg.includes("Linux or macOS"));
  assert.ok(platformCompatibilityMessage() === null || typeof platformCompatibilityMessage() === "string");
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
    assert.equal(await runInstall(), 0);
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
    chmodSync(vPath, 0o755);
    assert.equal(resolveMawamBinary({ env: {}, platform: "linux", arch: "x64", packageRoot: pkgDir, repoRoot: tmp, homeDir: tmp })?.source, "vendor");

    const repoDir = path.join(tmp, "repo");
    mkdirSync(path.join(repoDir, "bin"), { recursive: true });
    writeFileSync(path.join(repoDir, "bin", "mawam"), "r");
    chmodSync(path.join(repoDir, "bin", "mawam"), 0o755);
    assert.equal(resolveMawamBinary({ env: {}, platform: "linux", arch: "x64", packageRoot: tmp, repoRoot: repoDir, homeDir: tmp })?.source, "repo-bin");

    const managedDir = path.join(tmp, "managed-home");
    const mBin = path.join(managedBinDir({ MAWAM_HOME: managedDir }, tmp), "mawam");
    mkdirSync(path.dirname(mBin), { recursive: true });
    writeFileSync(mBin, "m");
    chmodSync(mBin, 0o755);
    assert.equal(resolveMawamBinary({ env: { MAWAM_HOME: managedDir }, platform: "linux", arch: "x64", packageRoot: tmp, repoRoot: tmp, homeDir: tmp })?.source, "managed");

    assert.equal(resolveMawamBinary({ env: { PATH: validDir }, platform: "linux", arch: "x64", packageRoot: tmp, repoRoot: tmp, homeDir: tmp })?.source, "path");
    assert.equal(resolveMawamBinary({ env: {}, platform: "linux", arch: "x64", packageRoot: tmp, repoRoot: tmp, homeDir: tmp }), null);
    assert.ok(resolveMawamBinary() !== undefined);

    // main(): missing binary (default + unsupported platform), spawnSync error, null status, normal execution
    const errs = [];
    assert.equal(main(["--help"], { resolve: () => null, error: (m) => errs.push(m) }), 1);
    assert.equal(errs.length, 2);

    const unsupErrs = [];
    assert.equal(
      main(["--help"], { platform: "freebsd", arch: "x64", resolve: () => null, error: (m) => unsupErrs.push(m) }),
      1,
    );
    assert.equal(unsupErrs.length, 3);
    assert.ok(unsupErrs[0].includes("freebsd/x64"));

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

test("normalizeTrustedSha256 and loadBundledChecksums validate manifest metadata", () => {
  assert.equal(normalizeTrustedSha256(null), null);
  assert.equal(normalizeTrustedSha256("not-hex"), null);
  assert.equal(normalizeTrustedSha256("0".repeat(64)), null);
  assert.equal(normalizeTrustedSha256(` ${"A".repeat(64)} `), "a".repeat(64));

  const manifest = loadBundledChecksums();
  assert.ok(manifest && typeof manifest === "object");
  assert.ok(manifest[CLI_VERSION]);
  for (const asset of [
    "mawam_linux_amd64",
    "mawam_linux_arm64",
    "mawam_darwin_amd64",
    "mawam_darwin_arm64",
    "mawam_windows_amd64.exe",
    "mawam_windows_arm64.exe",
  ]) {
    assert.match(manifest[CLI_VERSION][asset], /^[a-f0-9]{64}$/);
  }
  assert.equal(loadBundledChecksums(path.join(os.tmpdir(), "mawam-missing-manifest-dir")), null);
});

test("isUsableBinary and resolveMawamBinary reject directories and non-executable files and surface recovery guidance", () => {
  const tmp = mkdtempSync(path.join(os.tmpdir(), "mawam-cli-usable-"));
  try {
    const dirCandidate = path.join(tmp, "dir-candidate");
    mkdirSync(dirCandidate, { recursive: true });
    assert.equal(isUsableBinary(dirCandidate, "linux"), false);

    const nonExecFile = path.join(tmp, "non-exec");
    writeFileSync(nonExecFile, "#!/bin/sh\nexit 0\n");
    chmodSync(nonExecFile, 0o644);
    assert.equal(isUsableBinary(nonExecFile, "linux"), false);
    assert.equal(isUsableBinary(nonExecFile, "win32"), true);
    assert.equal(isUsableBinary(path.join(tmp, "missing"), "linux"), false);

    const execFile = path.join(tmp, "exec-file");
    writeFileSync(execFile, "#!/bin/sh\nexit 0\n");
    chmodSync(execFile, 0o755);
    assert.equal(isUsableBinary(execFile, "linux"), true);
    assert.equal(isUsableBinary(execFile), process.platform === "win32" ? true : true);

    // Reject directory at MAWAM_BIN and non-executable 0644 file at vendor, accept executable repo-bin
    const pkgDir = path.join(tmp, "pkg");
    const vPath = vendorBinPath("linux", "x64", pkgDir);
    mkdirSync(path.dirname(vPath), { recursive: true });
    writeFileSync(vPath, "not-exec");
    chmodSync(vPath, 0o644);

    const repoDir = path.join(tmp, "repo");
    const repoBin = path.join(repoDir, "bin", "mawam");
    mkdirSync(path.dirname(repoBin), { recursive: true });
    writeFileSync(repoBin, "#!/bin/sh\nexit 0\n");
    chmodSync(repoBin, 0o755);

    const resolvedAlt = resolveMawamBinary({
      env: { MAWAM_BIN: dirCandidate },
      platform: "linux",
      arch: "x64",
      packageRoot: pkgDir,
      repoRoot: repoDir,
      homeDir: tmp,
    });
    assert.deepEqual(resolvedAlt, { path: repoBin, source: "repo-bin" });

    // Reject non-executable 0644 file on PATH and accept executable alternative later on PATH
    const pathBadDir = path.join(tmp, "path-bad");
    const pathGoodDir = path.join(tmp, "path-good");
    mkdirSync(pathBadDir, { recursive: true });
    mkdirSync(pathGoodDir, { recursive: true });
    const badPathBin = path.join(pathBadDir, "mawam");
    writeFileSync(badPathBin, "not-exec");
    chmodSync(badPathBin, 0o644);
    const goodPathBin = path.join(pathGoodDir, "mawam");
    writeFileSync(goodPathBin, "#!/bin/sh\nexit 0\n");
    chmodSync(goodPathBin, 0o755);

    const resolvedPath = resolveMawamBinary({
      env: { MAWAM_BIN: nonExecFile, PATH: `${pathBadDir}${path.delimiter}${pathGoodDir}` },
      platform: "linux",
      arch: "x64",
      packageRoot: tmp,
      repoRoot: tmp,
      homeDir: tmp,
    });
    assert.deepEqual(resolvedPath, { path: goodPathBin, source: "path" });

    // When no usable candidate remains, main() emits clear recovery guidance
    const errs = [];
    const exitCode = main(["--help"], {
      env: { MAWAM_BIN: nonExecFile, PATH: pathBadDir },
      platform: "linux",
      arch: "x64",
      packageRoot: tmp,
      repoRoot: tmp,
      homeDir: tmp,
      error: (m) => errs.push(m),
    });
    assert.equal(exitCode, 1);
    const msg = errs.join("\n");
    assert.ok(msg.includes("Native `mawam` binary not found"));
    assert.ok(msg.includes("go install"));
    assert.ok(msg.includes("MAWAM_BIN"));
  } finally {
    rmSync(tmp, { recursive: true, force: true });
  }
});

test("downloadRelease verifies against bundled release-checksums.json default manifest path", async () => {
  const tmp = mkdtempSync(path.join(os.tmpdir(), "mawam-cli-bundled-"));
  const writeManifest = (dir, digest) => {
    mkdirSync(dir, { recursive: true });
    writeFileSync(path.join(dir, "release-checksums.json"), JSON.stringify({ [CLI_VERSION]: { mawam_linux_amd64: digest } }));
  };
  try {
    const validPkg = path.join(tmp, "valid-pkg");
    const validDest = path.join(tmp, "valid-out", "mawam");
    writeManifest(validPkg, sha256Hex("valid-bin"));
    assert.equal(await downloadRelease(validDest, CLI_VERSION, { platform: "linux", arch: "x64", packageRoot: validPkg, fetch: mockReleaseFetch({ mawam_linux_amd64: "valid-bin" }) }), true);
    assert.equal(readFileSync(validDest, "utf8"), "valid-bin");

    const badPkg = path.join(tmp, "bad-pkg");
    const badDir = path.join(tmp, "bad-out");
    const badDest = path.join(badDir, "mawam");
    writeManifest(badPkg, sha256Hex("expected-bin"));
    assert.equal(await downloadRelease(badDest, CLI_VERSION, { platform: "linux", arch: "x64", packageRoot: badPkg, fetch: mockReleaseFetch({ mawam_linux_amd64: "tampered-bin" }) }), false);
    assert.equal(existsSync(badDest), false);
    assert.deepEqual(readdirSync(badDir), []);

    const shippedDir = path.join(tmp, "shipped-out");
    const shippedDest = path.join(shippedDir, "mawam");
    assert.equal(await downloadRelease(shippedDest, CLI_VERSION, { platform: "linux", arch: "x64", fetch: mockReleaseFetch({ mawam_linux_amd64: "bin" }) }), false);
    assert.equal(existsSync(shippedDest), false);
    assert.deepEqual(readdirSync(shippedDir), []);
  } finally {
    rmSync(tmp, { recursive: true, force: true });
  }
});
