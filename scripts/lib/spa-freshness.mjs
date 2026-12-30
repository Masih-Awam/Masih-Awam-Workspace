import { createHash } from "node:crypto";
import {
  existsSync,
  lstatSync,
  mkdirSync,
  readFileSync,
  readdirSync,
  renameSync,
  writeFileSync,
} from "node:fs";
import path from "node:path";

export const SPA_RECORD_VERSION = 1;

function sha256File(file) {
  return createHash("sha256").update(readFileSync(file)).digest("hex");
}

function addFile(hash, rootDir, rel) {
  const abs = path.join(rootDir, ...rel.split("/"));
  if (!existsSync(abs)) return;
  const info = lstatSync(abs);
  if (!info.isFile()) return;
  hash.update(rel);
  hash.update("\0");
  hash.update(sha256File(abs));
  hash.update("\0");
}

function addTree(hash, rootDir, relDir, { skipTests = false } = {}) {
  const absDir = path.join(rootDir, ...relDir.split("/"));
  if (!existsSync(absDir)) return;
  const visit = (dir, relPrefix) => {
    for (const entry of readdirSync(dir, { withFileTypes: true })) {
      if (entry.name === "node_modules" || entry.name === "dist" || entry.name === "coverage" || entry.name === ".vite") continue;
      const full = path.join(dir, entry.name);
      const rel = relPrefix ? `${relPrefix}/${entry.name}` : entry.name;
      const info = lstatSync(full);
      if (info.isSymbolicLink()) continue;
      if (info.isDirectory()) {
        visit(full, rel);
      } else if (info.isFile()) {
        if (skipTests && (/(?:^|\/)[^/]+\.(?:test|spec)\.(?:ts|tsx|js|jsx|mjs)$/.test(rel) || rel.startsWith("test/"))) continue;
        if (entry.name.endsWith(".tsbuildinfo")) continue;
        hash.update(rel);
        hash.update("\0");
        hash.update(sha256File(full));
        hash.update("\0");
      }
    }
  };
  visit(absDir, relDir);
}

/** Content fingerprint of real production SPA inputs (deletions and preserved mtimes included). */
export function spaInputFingerprint(rootDir) {
  const hash = createHash("sha256");
  hash.update(`v${SPA_RECORD_VERSION}\0`);
  for (const rel of [
    "package.json",
    "apps/index.html",
    "apps/package.json",
    "apps/package-lock.json",
    "apps/vite.config.ts",
    "apps/tsconfig.json",
    "apps/tsconfig.base.json",
    "apps/tsconfig.app.json",
  ]) {
    addFile(hash, rootDir, rel);
  }
  addTree(hash, rootDir, "apps/src", { skipTests: true });
  addTree(hash, rootDir, "apps/public");
  return hash.digest("hex");
}

/** Content digest of actual production output; empty when index.html is missing. */
export function spaOutputDigest(rootDir) {
  const distDir = path.join(rootDir, "apps", "dist");
  const index = path.join(distDir, "index.html");
  if (!existsSync(index) || lstatSync(index).size === 0) return "";
  const hash = createHash("sha256");
  const visit = (dir, relPrefix) => {
    const entries = readdirSync(dir, { withFileTypes: true }).sort((a, b) => a.name.localeCompare(b.name));
    for (const entry of entries) {
      const full = path.join(dir, entry.name);
      const rel = relPrefix ? `${relPrefix}/${entry.name}` : entry.name;
      const info = lstatSync(full);
      if (info.isSymbolicLink()) throw new Error(`SPA output contains symlink: ${rel}`);
      if (info.isDirectory()) {
        visit(full, rel);
      } else if (info.isFile()) {
        hash.update(rel);
        hash.update("\0");
        hash.update(sha256File(full));
        hash.update("\0");
      }
    }
  };
  visit(distDir, "");
  return hash.digest("hex");
}

export function spaBuildRecordPath(rootDir) {
  const rootModules = path.join(rootDir, "node_modules");
  const appsModules = path.join(rootDir, "apps", "node_modules");
  if (existsSync(rootModules)) return path.join(rootModules, ".cache", "mawam", "spa-build.json");
  if (existsSync(appsModules)) return path.join(appsModules, ".cache", "mawam", "spa-build.json");
  return path.join(rootModules, ".cache", "mawam", "spa-build.json");
}

export function readSpaBuildRecord(rootDir) {
  const file = spaBuildRecordPath(rootDir);
  if (!existsSync(file)) return null;
  try {
    const parsed = JSON.parse(readFileSync(file, "utf8"));
    if (
      !parsed ||
      parsed.version !== SPA_RECORD_VERSION ||
      typeof parsed.inputFingerprint !== "string" ||
      typeof parsed.outputFingerprint !== "string"
    ) {
      return null;
    }
    return parsed;
  } catch {
    return null;
  }
}

export function recordSpaBuild(rootDir, now = new Date().toISOString()) {
  const record = {
    version: SPA_RECORD_VERSION,
    inputFingerprint: spaInputFingerprint(rootDir),
    outputFingerprint: spaOutputDigest(rootDir),
    builtAt: now,
  };
  if (!record.outputFingerprint) {
    throw new Error("cannot record SPA build: apps/dist/index.html is missing or empty");
  }
  const file = spaBuildRecordPath(rootDir);
  mkdirSync(path.dirname(file), { recursive: true });
  const tmp = `${file}.tmp-${process.pid}`;
  writeFileSync(tmp, `${JSON.stringify(record, null, 2)}\n`);
  renameSync(tmp, file);
  return record;
}

/** True only when actual output content and complete input content both match the last build. */
export function isSpaBuildFresh(rootDir) {
  const record = readSpaBuildRecord(rootDir);
  if (!record) return false;
  const output = spaOutputDigest(rootDir);
  if (!output || output !== record.outputFingerprint) return false;
  return spaInputFingerprint(rootDir) === record.inputFingerprint;
}
