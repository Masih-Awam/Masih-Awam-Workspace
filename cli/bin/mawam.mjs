#!/usr/bin/env node
import { spawnSync } from "node:child_process";
import { existsSync, realpathSync } from "node:fs";
import os from "node:os";
import path from "node:path";
import process from "node:process";
import { fileURLToPath, pathToFileURL } from "node:url";
import { binaryName, managedBinDir, PACKAGE_ROOT, REPO_ROOT, vendorBinPath } from "./install.mjs";

const __filename = fileURLToPath(import.meta.url);

export function safeRealpath(p, realpathFn = realpathSync) {
  try {
    return realpathFn(p);
  } catch {
    return path.resolve(p);
  }
}

export function findOnPath(exeName, pathEnv = process.env.PATH ?? "", selfPath = __filename) {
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

  const onPath = findOnPath(exeName, env.PATH ?? "", options.selfPath ?? __filename);
  if (onPath) return { path: onPath, source: "path" };
  return null;
}

export function main(argv = process.argv.slice(2), options = {}) {
  const resolveFn = options.resolve ?? resolveMawamBinary;
  const spawnFn = options.spawnSync ?? spawnSync;
  const logError = options.error ?? console.error;
  const resolved = resolveFn(options);
  if (!resolved) {
    logError("Native `mawam` binary not found for this platform.");
    logError("Install with Go (`go install github.com/Masih-Awam/Masih-Awam-Workspace/backend/cmd/mawam@latest`) or set MAWAM_BIN.");
    return 1;
  }
  const res = spawnFn(resolved.path, argv, { stdio: options.stdio ?? "inherit" });
  if (res.error) {
    logError(`Failed to execute ${resolved.path}: ${res.error.message}`);
    return 1;
  }
  return res.status ?? 1;
}

export function isMainEntrypoint(argv1 = process.argv[1], realpathFn = realpathSync) {
  if (!argv1) return false;
  try {
    return realpathFn(__filename) === realpathFn(path.resolve(argv1));
  } catch {
    return import.meta.url === pathToFileURL(path.resolve(argv1)).href;
  }
}

if (isMainEntrypoint()) {
  process.exitCode = main();
}
