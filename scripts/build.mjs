import { spawnSync } from "node:child_process";
import { existsSync, statSync } from "node:fs";
import path from "node:path";
import process from "node:process";
import { fileURLToPath } from "node:url";

const rootDir = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const npmCmd = process.platform === "win32" ? "npm.cmd" : "npm";
const binName = process.platform === "win32" ? "mawam.exe" : "mawam";
const binPath = path.join(rootDir, "bin", binName);

export function runStage(label, command, args, cwd = rootDir) {
  const started = Date.now();
  console.log(`[build] ${label}: ${command} ${args.join(" ")}`);
  const result = spawnSync(command, args, { cwd, stdio: "inherit", env: process.env });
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

export function buildProduction() {
  const stages = {};
  stages.typecheckAndSpa = runStage("typecheck + production SPA", npmCmd, [
    "run",
    "build:web",
  ]);
  stages.syncAndValidate = runStage("sync embedded assets", process.execPath, ["scripts/sync-webui.mjs"]);
  validateProductionAssets();
  stages.backend = runStage("Go production binary", "go", [
    "-C",
    "backend",
    "build",
    "-o",
    path.relative(path.join(rootDir, "backend"), binPath),
    "./cmd/mawam",
  ]);
  validateProductionAssets();
  console.log(`[build] complete; binary=${path.relative(rootDir, binPath)}`);
  return stages;
}

const isMain =
  process.argv[1] &&
  path.resolve(process.argv[1]) === fileURLToPath(import.meta.url);
if (isMain) {
  try {
    buildProduction();
  } catch (error) {
    console.error(`[build] ${error?.message ?? error}`);
    process.exit(1);
  }
}
