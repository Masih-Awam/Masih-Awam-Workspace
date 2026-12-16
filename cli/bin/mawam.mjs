#!/usr/bin/env node
import { spawnSync } from "node:child_process";
import { existsSync, realpathSync } from "node:fs";
import os from "node:os";
import path from "node:path";
import process from "node:process";
import { fileURLToPath, pathToFileURL } from "node:url";
import { binaryName, managedBinDir, PACKAGE_ROOT, REPO_ROOT, vendorBinPath } from "./install.mjs";

const __filename = fileURLToPath(import.meta.url);

function safeRealpath(p) {
  try {
    return realpathSync(p);
  } catch {
    return path.resolve(p);
  }
}

function findOnPath(exeName, pathEnv = process.env.PATH ?? "") {
  const selfReal = safeRealpath(__filename);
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

  const onPath = findOnPath(exeName, env.PATH ?? "");
  if (onPath) return { path: onPath, source: "path" };
  return null;
}

export function main(argv = process.argv.slice(2)) {
  const resolved = resolveMawamBinary();
  if (!resolved) {
    console.error("Native `mawam` binary not found for this platform.");
    console.error("Install with Go (`go install github.com/Masih-Awam/Masih-Awam-Workspace/backend/cmd/mawam@latest`) or set MAWAM_BIN.");
    return 1;
  }
  const res = spawnSync(resolved.path, argv, { stdio: "inherit" });
  if (res.error) {
    console.error(`Failed to execute ${resolved.path}: ${res.error.message}`);
    return 1;
  }
  return res.status ?? 1;
}

function isMainEntrypoint() {
  if (!process.argv[1]) return false;
  try {
    return realpathSync(__filename) === realpathSync(path.resolve(process.argv[1]));
  } catch {
    return import.meta.url === pathToFileURL(path.resolve(process.argv[1])).href;
  }
}

if (isMainEntrypoint()) {
  process.exitCode = main();
}
