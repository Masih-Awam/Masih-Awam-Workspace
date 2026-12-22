#!/usr/bin/env node
import { spawnSync } from "node:child_process";
import { createHash, timingSafeEqual } from "node:crypto";
import {
  chmodSync,
  createReadStream,
  createWriteStream,
  existsSync,
  mkdirSync,
  realpathSync,
  renameSync,
  rmSync,
} from "node:fs";
import os from "node:os";
import path from "node:path";
import process from "node:process";
import { Readable } from "node:stream";
import { pipeline } from "node:stream/promises";
import { fileURLToPath, pathToFileURL } from "node:url";

export const CLI_VERSION = "0.1.0";
const REPO_SLUG = "Masih-Awam/Masih-Awam-Workspace";
const __filename = fileURLToPath(import.meta.url);
const __dirname = path.dirname(__filename);
const MAWAM_ENTRYPOINT = path.join(__dirname, "mawam.mjs");
export const PACKAGE_ROOT = path.resolve(__dirname, "..");
export const REPO_ROOT = path.resolve(PACKAGE_ROOT, "..");

export function binaryName(platform = process.platform) {
  return platform === "win32" ? "mawam.exe" : "mawam";
}

export function vendorBinPath(platform = process.platform, arch = process.arch, packageRoot = PACKAGE_ROOT) {
  return path.join(packageRoot, "vendor", `${platform}-${arch}`, binaryName(platform));
}

export function releaseAssetName(platform = process.platform, arch = process.arch) {
  const osMap = { linux: "linux", darwin: "darwin", win32: "windows" };
  const archMap = { x64: "amd64", arm64: "arm64" };
  const mappedOS = osMap[platform];
  const mappedArch = archMap[arch];
  if (!mappedOS || !mappedArch) return null;
  return `mawam_${mappedOS}_${mappedArch}${platform === "win32" ? ".exe" : ""}`;
}

export function platformCompatibilityMessage(platform = process.platform, arch = process.arch) {
  if (!releaseAssetName(platform, arch)) {
    return (
      `Unsupported platform/architecture: ${platform}/${arch}. ` +
      "Prebuilt CLI binaries support Linux, macOS (darwin), and Windows (win32) on x64 and arm64; " +
      "native sandbox Node.js provisioning requires Linux or macOS."
    );
  }
  if (platform === "win32") {
    return (
      "Note: The mawam CLI binary supports Windows, but native sandbox Node.js provisioning " +
      "requires Linux or macOS (WSL2 recommended on Windows)."
    );
  }
  return null;
}

export function managedBinDir(env = process.env, homeDir = os.homedir()) {
  if (env.MAWAM_HOME) return path.join(path.resolve(env.MAWAM_HOME), "bin");
  const xdgData = env.XDG_DATA_HOME ? path.resolve(env.XDG_DATA_HOME) : path.join(homeDir, ".local", "share");
  return path.join(xdgData, "mawam", "bin");
}

export function safeRealpath(p, realpathFn = realpathSync) {
  try {
    return realpathFn(p);
  } catch {
    return path.resolve(p);
  }
}

export function findOnPath(exeName, pathEnv = process.env.PATH ?? "", selfPath = MAWAM_ENTRYPOINT) {
  const selfReal = safeRealpath(selfPath);
  for (const dir of pathEnv.split(path.delimiter).filter(Boolean)) {
    const candidate = path.join(dir, exeName);
    if (!existsSync(candidate)) continue;
    if (safeRealpath(candidate) === selfReal) continue;
    return candidate;
  }
  return null;
}

export function resolveMawamBinary(options = {}) {
  const env = options.env ?? process.env;
  const homeDir = options.homeDir ?? os.homedir();
  const platform = options.platform ?? process.platform;
  const arch = options.arch ?? process.arch;
  const repoRoot = options.repoRoot ?? REPO_ROOT;
  const packageRoot = options.packageRoot ?? PACKAGE_ROOT;
  const exeName = binaryName(platform);

  if (env.MAWAM_BIN && existsSync(env.MAWAM_BIN)) {
    return { path: path.resolve(env.MAWAM_BIN), source: "env" };
  }

  const candidates = [
    { path: vendorBinPath(platform, arch, packageRoot), source: "vendor" },
    { path: path.join(repoRoot, "bin", exeName), source: "repo-bin" },
    { path: path.join(managedBinDir(env, homeDir), exeName), source: "managed" },
  ];
  for (const c of candidates) {
    if (existsSync(c.path)) return c;
  }

  const onPath = findOnPath(exeName, env.PATH ?? "", options.selfPath ?? MAWAM_ENTRYPOINT);
  if (onPath) return { path: onPath, source: "path" };
  return null;
}

export function parseChecksumForAsset(checksumsText, asset) {
  for (const rawLine of checksumsText.split(/\r?\n/)) {
    const line = rawLine.trim();
    if (!line || line.startsWith("#")) continue;
    const match = /^([a-fA-F0-9]{64})\s+\*?(.+)$/.exec(line);
    if (!match) continue;
    const entryName = match[2].trim();
    if (entryName === asset || path.posix.basename(entryName) === asset) {
      return match[1].toLowerCase();
    }
  }
  return null;
}

async function computeFileSha256(filePath) {
  const hash = createHash("sha256");
  for await (const chunk of createReadStream(filePath)) {
    hash.update(chunk);
  }
  return hash.digest();
}

async function resolveExpectedSha256(version, asset, options, fetchFn) {
  if (options.expectedSha256 !== undefined) {
    const normalized = String(options.expectedSha256).trim().toLowerCase();
    return /^[a-f0-9]{64}$/.test(normalized) ? normalized : null;
  }
  const checksumsUrl =
    options.checksumsUrl ?? `https://github.com/${REPO_SLUG}/releases/download/v${version}/checksums.txt`;
  const res = await fetchFn(checksumsUrl, { redirect: "follow", signal: AbortSignal.timeout(30000) });
  if (!res.ok) return null;
  const text = await res.text();
  return parseChecksumForAsset(text, asset);
}

export function buildFromRepo(destPath, repoRoot = REPO_ROOT, deps = {}) {
  const runSpawn = deps.spawnSync ?? spawnSync;
  const checkExists = deps.existsSync ?? existsSync;
  if (!checkExists(path.join(repoRoot, "backend", "cmd", "mawam", "main.go"))) return false;
  if (runSpawn("go", ["version"], { stdio: "ignore", env: deps.env }).status !== 0) return false;
  mkdirSync(path.dirname(destPath), { recursive: true });
  const res = runSpawn("go", ["-C", path.join(repoRoot, "backend"), "build", "-o", destPath, "./cmd/mawam"], {
    cwd: repoRoot,
    stdio: deps.stdio ?? "inherit",
    env: deps.env,
  });
  return (res.status ?? 1) === 0;
}

export async function downloadRelease(destPath, version = CLI_VERSION, options = {}) {
  const platform = options.platform ?? process.platform;
  const arch = options.arch ?? process.arch;
  const fetchFn = options.fetch ?? globalThis.fetch;
  const asset = releaseAssetName(platform, arch);
  if (!asset) return false;
  const url = `https://github.com/${REPO_SLUG}/releases/download/v${version}/${asset}`;
  const res = await fetchFn(url, { redirect: "follow", signal: AbortSignal.timeout(30000) });
  if (!res.ok || !res.body) return false;
  mkdirSync(path.dirname(destPath), { recursive: true });
  const tmpPath = `${destPath}.tmp-${process.pid}`;
  try {
    await pipeline(Readable.fromWeb(res.body), createWriteStream(tmpPath));
    const expectedHex = await resolveExpectedSha256(version, asset, options, fetchFn);
    if (!expectedHex) return false;
    const actualDigest = await computeFileSha256(tmpPath);
    const expectedDigest = Buffer.from(expectedHex, "hex");
    if (!timingSafeEqual(actualDigest, expectedDigest)) return false;
    if (typeof options.verifyArtifact === "function") {
      const verified = await options.verifyArtifact(tmpPath, asset, options);
      if (!verified) return false;
    }
    if (platform !== "win32") chmodSync(tmpPath, 0o755);
    renameSync(tmpPath, destPath);
    return true;
  } finally {
    rmSync(tmpPath, { force: true });
  }
}

export async function ensureNativeBinary(options = {}) {
  const platform = options.platform ?? process.platform;
  const arch = options.arch ?? process.arch;
  const packageRoot = options.packageRoot ?? PACKAGE_ROOT;
  const repoRoot = options.repoRoot ?? REPO_ROOT;
  const existing = resolveMawamBinary({ ...options, platform, arch, packageRoot, repoRoot });
  if (existing) return existing.path;
  const dest = vendorBinPath(platform, arch, packageRoot);
  if (buildFromRepo(dest, repoRoot, options)) return dest;
  try {
    if (await downloadRelease(dest, options.version ?? CLI_VERSION, options)) return dest;
  } catch {
    // Handled by caller (install entrypoint or runtime wrapper).
  }
  return null;
}

export async function runInstall(options = {}) {
  const env = options.env ?? process.env;
  const logError = options.error ?? console.error;
  const platform = options.platform ?? process.platform;
  const arch = options.arch ?? process.arch;
  const compatNote = platformCompatibilityMessage(platform, arch);
  if (compatNote) logError(compatNote);

  const resolved = await ensureNativeBinary(options);
  if (resolved) return 0;

  if (env.MAWAM_ALLOW_MISSING_BIN === "1") return 0;

  logError(`Failed to provision native \`mawam\` binary for ${platform}/${arch}.`);
  logError("Recovery options:");
  logError("  1. Install from source with Go: go install github.com/Masih-Awam/Masih-Awam-Workspace/backend/cmd/mawam@latest");
  logError("  2. Point to an existing binary with MAWAM_BIN=/path/to/mawam");
  logError("  3. Verify network access and release checksums, or set MAWAM_ALLOW_MISSING_BIN=1 to allow missing binary.");
  return 1;
}

export function isInstallEntrypoint(argv1 = process.argv[1]) {
  if (!argv1) return false;
  return import.meta.url === pathToFileURL(path.resolve(argv1)).href;
}

if (isInstallEntrypoint()) {
  process.exitCode = await runInstall();
}
