import { existsSync, mkdirSync, statSync } from "node:fs";
import path from "node:path";
import process from "node:process";
import { fileURLToPath } from "node:url";
import {
  goBuildInvocation,
  npmInvocation,
  platformBinaryPath,
  runSpawnSync,
} from "./lib/commands.mjs";
import { recordSpaBuild } from "./lib/spa-freshness.mjs";
import { syncWebui } from "./sync-webui.mjs";

const rootDir = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const binPath = platformBinaryPath(rootDir);

export function runStage(label, command, args, cwd = rootDir) {
  const started = Date.now();
  console.log(`[build] ${label}: ${command} ${args.join(" ")}`);
  let result;
  try {
    result = runSpawnSync(command, args, { cwd, stdio: "inherit", env: process.env });
  } catch (error) {
    throw new Error(`${label} failed to start: ${error.message}`);
  }
  const elapsed = Date.now() - started;
  if ((result.status ?? 1) !== 0) {
    throw new Error(`${label} failed with exit ${result.status ?? "signal"} after ${elapsed} ms`);
  }
  console.log(`[build] ${label}: ok in ${elapsed} ms`);
  return elapsed;
}

export function validateProductionAssets() {
  const spaIndex = path.join(rootDir, "apps", "dist", "index.html");
  const embeddedIndex = path.join(rootDir, "backend", "internal", "webui", "dist", "index.html");
  const embeddedSkills = path.join(rootDir, "backend", "internal", "webui", "skills", "masih-awam-workspace", "SKILL.md");
  for (const required of [spaIndex, embeddedIndex, embeddedSkills]) {
    if (!existsSync(required) || statSync(required).size === 0) {
      throw new Error(`production asset validation failed; missing or empty ${required}`);
    }
  }
}

export function buildProduction({ backendOnly = false } = {}) {
  const stages = {};
  if (!backendOnly) {
    const npm = npmInvocation(["run", "build:web"]);
    stages.typecheckAndSpa = runStage("typecheck + production SPA", npm.command, npm.args);
    recordSpaBuild(rootDir);
  } else if (!existsSync(path.join(rootDir, "apps", "dist", "index.html"))) {
    throw new Error("production backend build requires apps/dist/index.html; run `npm run build:web` first");
  }
  stages.syncAndValidate = runStage("sync embedded assets", process.execPath, ["scripts/sync-webui.mjs"]);
  validateProductionAssets();
  mkdirSync(path.dirname(binPath), { recursive: true });
  const go = goBuildInvocation({ backendDir: path.join(rootDir, "backend"), output: binPath });
  stages.backend = runStage("Go production binary", go.command, go.args);
  if (!existsSync(binPath) || statSync(binPath).size === 0) {
    throw new Error(`production binary missing or empty: ${binPath}`);
  }
  validateProductionAssets();
  console.log(`[build] complete; binary=${path.relative(rootDir, binPath)}`);
  return stages;
}

const isMain =
  process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url);
if (isMain) {
  try {
    const args = new Set(process.argv.slice(2));
    buildProduction({ backendOnly: args.has("--backend-only") });
  } catch (error) {
    console.error(`[build] ${error?.message ?? error}`);
    process.exit(1);
  }
}
