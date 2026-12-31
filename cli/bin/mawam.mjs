#!/usr/bin/env node
import { spawnSync } from "node:child_process";
import { realpathSync } from "node:fs";
import path from "node:path";
import process from "node:process";
import { fileURLToPath, pathToFileURL } from "node:url";
import {
  findOnPath,
  isUsableBinary,
  platformCompatibilityMessage,
  resolveMawamBinary,
  safeRealpath,
} from "./install.mjs";

const __filename = fileURLToPath(import.meta.url);

export { findOnPath, isUsableBinary, resolveMawamBinary, safeRealpath };

export function main(argv = process.argv.slice(2), options = {}) {
  const resolveFn = options.resolve ?? resolveMawamBinary;
  const spawnFn = options.spawnSync ?? spawnSync;
  const logError = options.error ?? console.error;
  const resolved = resolveFn(options);
  if (!resolved) {
    const compatNote = platformCompatibilityMessage(options.platform, options.arch);
    if (compatNote) logError(compatNote);
    logError("Native `mawam` binary not found for this platform.");
    logError("Install a verified release binary or build from source (SPA embed required; see docs/cli-and-env.md), or set MAWAM_BIN.");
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
