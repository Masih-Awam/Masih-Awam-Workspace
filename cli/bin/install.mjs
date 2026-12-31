#!/usr/bin/env node
import { spawnSync } from "node:child_process";
import { createHash, timingSafeEqual } from "node:crypto";
import {
  accessSync,
  chmodSync,
  constants,
  createReadStream,
  createWriteStream,
  existsSync,
  mkdirSync,
  readFileSync,
  realpathSync,
  renameSync,
  rmSync,
  statSync,
} from "node:fs";
import os from "node:os";
import path from "node:path";
import process from "node:process";
import { Readable } from "node:stream";
import { pipeline } from "node:stream/promises";
import { fileURLToPath, pathToFileURL } from "node:url";

const REPO_SLUG = "Masih-Awam/Masih-Awam-Workspace";
const __filename = fileURLToPath(import.meta.url);
const __dirname = path.dirname(__filename);
const MAWAM_ENTRYPOINT = path.join(__dirname, "mawam.mjs");
export const PACKAGE_ROOT = path.resolve(__dirname, "..");
export const REPO_ROOT = path.resolve(PACKAGE_ROOT, "..");

function readPackageVersion() {
  try {
    const pkg = JSON.parse(readFileSync(path.join(PACKAGE_ROOT, "package.json"), "utf8"));
    if (typeof pkg.version === "string" && pkg.version.trim()) return pkg.version.trim();
  } catch {
    // Fall through to a non-release version; downloadRelease still requires a real trusted digest.
  }
  return "0.0.0";
}

export const CLI_VERSION = readPackageVersion();

export function binaryName(platform = process.platform) {
  return platform === "win32" ? "mawam.exe" : "mawam";
}

export function vendorBinPath(platform = process.platform, arch = process.arch, packageRoot = PACKAGE_ROOT) {
  return path.join(packageRoot, "vendor", `${platform}-${arch}`, binaryName(platform));
}

export function releaseAssetName(platform = process.platform, arch = process.arch) {
  const osMap = { linux: "linux", darwin: "macos", win32: "windows" };
  const archMap = { x64: "amd64" };
  const mappedOS = osMap[platform];
  const mappedArch = archMap[arch];
  if (!mappedOS || !mappedArch) return null;
  return `mawam-cli-${mappedOS}-${mappedArch}${platform === "win32" ? ".exe" : ""}`;
}

export function platformCompatibilityMessage(platform = process.platform, arch = process.arch) {
  if (!releaseAssetName(platform, arch)) {
    return (
      `Unsupported platform/architecture for prebuilt releases: ${platform}/${arch}. ` +
      "Release binaries are published for Linux, macOS (darwin), and Windows (win32) on AMD64 (x64) only; " +
      "ARM64 and other architectures are not released. Native sandbox Node.js provisioning requires Linux or macOS."
    );
  }
  if (platform === "win32") {
    return (
      "Note: The Windows AMD64 CLI runs natively, but native sandbox Node.js provisioning and OS-level " +
      "sandboxing require Linux or macOS (WSL2 recommended on Windows)."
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

/**
 * Check whether `filePath` is a usable native executable for `platform`.
 * Rejects directories, missing paths, broken symlinks, and (on POSIX) non-executable files.
 */
export function isUsableBinary(filePath, platform = process.platform) {
  try {
    if (!statSync(filePath).isFile()) return false;
    if (platform !== "win32") accessSync(filePath, constants.X_OK);
    return true;
  } catch {
    return false;
  }
}

export function findOnPath(
  exeName,
  pathEnv = process.env.PATH ?? "",
  selfPath = MAWAM_ENTRYPOINT,
  platform = process.platform,
) {
  const selfReal = safeRealpath(selfPath);
  for (const dir of pathEnv.split(path.delimiter).filter(Boolean)) {
    const candidate = path.join(dir, exeName);
    if (!isUsableBinary(candidate, platform)) continue;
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

  if (env.MAWAM_BIN) {
    const resolvedEnv = path.resolve(env.MAWAM_BIN);
    if (isUsableBinary(resolvedEnv, platform)) {
      return { path: resolvedEnv, source: "env" };
    }
  }

  const candidates = [
    { path: vendorBinPath(platform, arch, packageRoot), source: "vendor" },
    { path: path.join(repoRoot, "bin", exeName), source: "repo-bin" },
    { path: path.join(managedBinDir(env, homeDir), exeName), source: "managed" },
  ];
  for (const c of candidates) {
    if (isUsableBinary(c.path, platform)) return c;
  }

  const onPath = findOnPath(exeName, env.PATH ?? "", options.selfPath ?? MAWAM_ENTRYPOINT, platform);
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

/**
 * Normalize a SHA-256 hex digest and reject missing, malformed, or all-zero placeholder digests.
 */
export function normalizeTrustedSha256(value) {
  if (typeof value !== "string") return null;
  const normalized = value.trim().toLowerCase();
  if (!/^[a-f0-9]{64}$/.test(normalized)) return null;
  if (/^0{64}$/.test(normalized)) return null;
  return normalized;
}

/**
 * Load the bundled trusted release checksum manifest (`release-checksums.json`).
 */
export function loadBundledChecksums(packageRoot = PACKAGE_ROOT) {
  const manifestPath = path.join(packageRoot, "release-checksums.json");
  try {
    return JSON.parse(readFileSync(manifestPath, "utf8"));
  } catch {
    return null;
  }
}

/*
 * Trust boundary (MA-01):
 * A release binary downloaded from a remote URL MUST NOT be verified against an
 * unauthenticated `checksums.txt` co-located at the same release URL by default,
 * because an attacker able to tamper with the release asset could also replace
 * the adjacent checksums file.
 *
 * By default, `resolveExpectedSha256` verifies against trusted metadata shipped
 * inside the CLI package (`cli/release-checksums.json`) or caller-supplied
 * `options.expectedSha256` / `options.trustedChecksums`. Remote `options.checksumsUrl`
 * is fetched ONLY when explicitly provided by the caller.
 */
async function resolveExpectedSha256(version, asset, options, fetchFn) {
  if (options.expectedSha256 !== undefined) {
    return normalizeTrustedSha256(options.expectedSha256);
  }
  if (options.checksumsUrl !== undefined) {
    const res = await fetchFn(options.checksumsUrl, { redirect: "follow", signal: AbortSignal.timeout(30000) });
    if (!res.ok) return null;
    const text = await res.text();
    return normalizeTrustedSha256(parseChecksumForAsset(text, asset));
  }
  const manifest = options.trustedChecksums ?? loadBundledChecksums(options.packageRoot ?? PACKAGE_ROOT);
  return normalizeTrustedSha256(manifest?.[version]?.[asset]);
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
  logError("  1. Download a verified release binary from Releases, or build from source with the SPA embed (Node.js 26.15.1 + Go 1.27.5; see docs/cli-and-env.md).");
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
