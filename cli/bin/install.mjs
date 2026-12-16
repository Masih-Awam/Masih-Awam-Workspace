#!/usr/bin/env node
import { spawnSync } from "node:child_process";
import { chmodSync, createWriteStream, existsSync, mkdirSync, renameSync } from "node:fs";
import os from "node:os";
import path from "node:path";
import process from "node:process";
import { Readable } from "node:stream";
import { pipeline } from "node:stream/promises";
import { fileURLToPath } from "node:url";

export const CLI_VERSION = "0.1.0";
const REPO_SLUG = "Masih-Awam/Masih-Awam-Workspace";
const __dirname = path.dirname(fileURLToPath(import.meta.url));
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

export function managedBinDir(env = process.env, homeDir = os.homedir()) {
  if (env.MAWAM_HOME) return path.join(path.resolve(env.MAWAM_HOME), "bin");
  const xdgData = env.XDG_DATA_HOME ? path.resolve(env.XDG_DATA_HOME) : path.join(homeDir, ".local", "share");
  return path.join(xdgData, "mawam", "bin");
}

function buildFromRepo(destPath, repoRoot = REPO_ROOT) {
  if (!existsSync(path.join(repoRoot, "backend", "cmd", "mawam", "main.go"))) return false;
  if (spawnSync("go", ["version"], { stdio: "ignore" }).status !== 0) return false;
  mkdirSync(path.dirname(destPath), { recursive: true });
  const res = spawnSync("go", ["-C", path.join(repoRoot, "backend"), "build", "-o", destPath, "./cmd/mawam"], {
    cwd: repoRoot,
    stdio: "inherit",
  });
  return (res.status ?? 1) === 0;
}

async function downloadRelease(destPath, version = CLI_VERSION) {
  const asset = releaseAssetName();
  if (!asset) return false;
  const url = `https://github.com/${REPO_SLUG}/releases/download/v${version}/${asset}`;
  const res = await fetch(url, { redirect: "follow", signal: AbortSignal.timeout(30000) });
  if (!res.ok || !res.body) return false;
  mkdirSync(path.dirname(destPath), { recursive: true });
  const tmpPath = `${destPath}.tmp-${process.pid}`;
  await pipeline(Readable.fromWeb(res.body), createWriteStream(tmpPath));
  if (process.platform !== "win32") chmodSync(tmpPath, 0o755);
  renameSync(tmpPath, destPath);
  return true;
}

export async function ensureNativeBinary() {
  const dest = vendorBinPath();
  if (existsSync(dest)) return dest;
  if (buildFromRepo(dest)) return dest;
  try {
    if (await downloadRelease(dest)) return dest;
  } catch {
    // Allow install to succeed cleanly; runtime will give explicit instructions if missing.
  }
  return null;
}

if (import.meta.url === `file://${process.argv[1]}`) {
  await ensureNativeBinary();
}
