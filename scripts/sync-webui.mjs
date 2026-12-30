import { createHash } from "node:crypto";
import {
  closeSync,
  copyFileSync,
  existsSync,
  fsyncSync,
  lstatSync,
  mkdirSync,
  openSync,
  readdirSync,
  readFileSync,
  realpathSync,
  renameSync,
  rmdirSync,
  unlinkSync,
  writeFileSync,
} from "node:fs";
import path from "node:path";
import process from "node:process";
import { fileURLToPath, pathToFileURL } from "node:url";

export const MANIFEST_VERSION = 1;
const MANIFEST_NAME = ".sync-manifest.json";
const TEMP_PREFIX = ".mawam-sync-";
const PRESERVED_FILES = new Set([".keep"]);

function sha256(buf) {
  return createHash("sha256").update(buf).digest("hex");
}

function sleepSync(ms) {
  Atomics.wait(new Int32Array(new SharedArrayBuffer(4)), 0, 0, ms);
}

function isContained(parent, child) {
  const rel = path.relative(parent, child);
  return rel === "" || (!rel.startsWith("..") && !path.isAbsolute(rel));
}

function assertSafeExistingDir(dir, parentReal, label) {
  if (!existsSync(dir)) return false;
  const info = lstatSync(dir);
  if (info.isSymbolicLink() || !info.isDirectory()) {
    throw new Error(`${label} is not a real directory: ${dir}`);
  }
  const real = realpathSync(dir);
  if (!isContained(parentReal, real)) {
    throw new Error(`${label} escapes controlled root: ${dir}`);
  }
  return true;
}

function assertRealFile(file, rootReal, label) {
  const info = lstatSync(file);
  if (info.isSymbolicLink() || !info.isFile()) {
    throw new Error(`${label} contains unsupported non-regular or symlink entry: ${file}`);
  }
}

export function scanTree(rootDir, sourceRootGrove, label) {
  if (!existsSync(rootDir)) throw new Error(`${label} directory is missing: ${rootDir}`);
  const rootInfo = lstatSync(rootDir);
  if (rootInfo.isSymbolicLink() || !rootInfo.isDirectory()) {
    throw new Error(`${label} must be a real directory: ${rootDir}`);
  }
  const realRoot = realpathSync(rootDir);
  if (!isContained(sourceRootGrove, realRoot)) {
    throw new Error(`${label} escapes repository root: ${rootDir}`);
  }
  const files = new Map();
  const visit = (dir, relPrefix) => {
    for (const entry of readdirSync(dir, { withFileTypes: true })) {
      const abs = path.join(dir, entry.name);
      const rel = relPrefix ? `${relPrefix}/${entry.name}` : entry.name;
      const info = lstatSync(abs);
      if (info.isSymbolicLink()) throw new Error(`${label} contains symlink/reparse entry: ${rel}`);
      if (info.isDirectory()) {
        visit(abs, rel);
        continue;
      }
      if (!info.isFile()) throw new Error(`${label} contains unsupported entry: ${rel}`);
      const buf = readFileSync(abs);
      files.set(rel, { abs, rel, size: info.size, hash: sha256(buf), buf });
    }
  };
  visit(realRoot, "");
  return { files, realRoot };
}

export function buildManifest(files) {
  const hashes = {};
  for (const [rel, entry] of [...files.entries()].sort(([a], [b]) => a.localeCompare(b))) {
    hashes[rel] = entry.hash;
  }
  const sourceDigest = sha256(
    Object.entries(hashes)
      .map(([rel, hash]) => `${rel}\0${hash}`)
      .join("\0"),
  );
  return { sourceDigest, files: hashes };
}

function readManifest(manifestPath, webuiReal) {
  if (!existsSync(manifestPath)) return { valid: false, data: null };
  try {
    assertRealFile(manifestPath, webuiReal, "sync manifest");
    const parsed = JSON.parse(readFileSync(manifestPath, "utf8"));
    if (
      !parsed ||
      parsed.version !== MANIFEST_VERSION ||
      typeof parsed.targets !== "object" ||
      parsed.targets === null ||
      Array.isArray(parsed.targets)
    ) {
      return { valid: false, data: null };
    }
    for (const target of Object.values(parsed.targets)) {
      if (!target || typeof target.sourceDigest !== "string" || typeof target.files !== "object") {
        return { valid: false, data: null };
      }
    }
    return { valid: true, data: parsed };
  } catch {
    return { valid: false, data: null };
  }
}

function atomicReplace(tempPath, destPath) {
  let lastError;
  for (let attempt = 0; attempt < 6; attempt += 1) {
    try {
      renameSync(tempPath, destPath);
      return;
    } catch (error) {
      lastError = error;
      if (process.platform === "win32" || error?.code === "EPERM" || error?.code === "EBUSY") {
        sleepSync(40 * (attempt + 1));
        continue;
      }
      throw error;
    }
  }
  throw new Error(`atomic replace failed for ${destPath}: ${lastError?.message ?? lastError}`);
}

function writeFileAtomic(destPath, buf) {
  mkdirSync(path.dirname(destPath), { recursive: true });
  const tmp = `${path.dirname(destPath)}/${TEMP_PREFIX}${process.pid}-${Math.random().toString(16).slice(2)}.tmp`;
  try {
    writeFileSync(tmp, buf, { mode: 0o644 });
    try {
      const fd = openSync(tmp, "r+");
      try {
        fsyncSync(fd);
      } finally {
        closeSync(fd);
      }
    } catch {
      // Best-effort durability; rename remains atomic on the same filesystem.
    }
    atomicReplace(tmp, destPath);
  } catch (error) {
    try {
      unlinkSync(tmp);
    } catch {
      // ignore cleanup failure
    }
    throw error;
  }
}

function removeStaleTemps(destReal) {
  for (const entry of readdirSync(destReal, { withFileTypes: true })) {
    if (!entry.name.startsWith(TEMP_PREFIX) || !entry.name.endsWith(".tmp")) continue;
    const abs = path.join(destReal, entry.name);
    const info = lstatSync(abs);
    if (info.isSymbolicLink() || !info.isFile()) {
      throw new Error(`refusing unsafe stale sync temp entry: ${abs}`);
    }
    unlinkSync(abs);
  }
}

function removeEmptyDirs(destReal, relDir = "") {
  const dir = relDir ? path.join(destReal, relDir) : destReal;
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    if (!entry.isDirectory()) continue;
    const rel = relDir ? `${relDir}/${entry.name}` : entry.name;
    removeEmptyDirs(destReal, rel);
    const child = path.join(destReal, rel);
    if (readdirSync(child).length === 0) rmdirSync(child);
  }
}

export function syncTarget({
  targetName,
  sourceDir,
  destDir,
  webuiReal,
  repoReal,
  requiredFile,
  preserveFiles = PRESERVED_FILES,
  corruptManifest = false,
}) {
  const { files, realRoot } = scanTree(sourceDir, repoReal, targetName);
  if (files.size === 0) throw new Error(`${targetName} source is empty: ${sourceDir}`);
  if (requiredFile) {
    const requiredEntry = files.get(requiredFile);
    if (!requiredEntry || requiredEntry.size === 0) {
      throw new Error(`${targetName} source is missing required file ${requiredFile} or it is empty: ${sourceDir}`);
    }
  }
  const destResolved = path.resolve(destDir);
  if (!isContained(webuiReal, destResolved) || destResolved === webuiReal) {
    throw new Error(`${targetName} destination escapes controlled webui root: ${destDir}`);
  }
  const existed = assertSafeExistingDir(destResolved, webuiReal, `${targetName} destination`);
  if (!existed) mkdirSync(destResolved, { recursive: true });
  const destReal = realpathSync(destResolved);
  if (!isContained(webuiReal, destReal)) {
    throw new Error(`${targetName} destination realpath escapes webui root: ${destReal}`);
  }
  removeStaleTemps(destReal);

  const destFiles = new Map();
  const scanDest = (dir, relPrefix) => {
    for (const entry of readdirSync(dir, { withFileTypes: true })) {
      const abs = path.join(dir, entry.name);
      const rel = relPrefix ? `${relPrefix}/${entry.name}` : entry.name;
      const info = lstatSync(abs);
      if (info.isSymbolicLink()) throw new Error(`${targetName} destination contains symlink/reparse: ${rel}`);
      if (info.isDirectory()) {
        scanDest(abs, rel);
        continue;
      }
      if (!info.isFile()) throw new Error(`${targetName} destination contains unsupported entry: ${rel}`);
      if (relPrefix === "" && preserveFiles.has(entry.name)) continue;
      if (entry.name.startsWith(TEMP_PREFIX)) continue;
      const buf = readFileSync(abs);
      destFiles.set(rel, { abs, rel, hash: sha256(buf) });
    }
  };
  scanDest(destReal, "");

  let updated = 0;
  let unchanged = 0;
  const forceWrite = corruptManifest;
  for (const [rel, src] of files) {
    const existing = destFiles.get(rel);
    if (!forceWrite && existing && existing.hash === src.hash) {
      unchanged += 1;
      continue;
    }
    const destAbs = path.join(destReal, ...rel.split("/"));
    if (!isContained(destReal, path.resolve(destAbs))) {
      throw new Error(`${targetName} path escapes destination: ${rel}`);
    }
    writeFileAtomic(destAbs, src.buf);
    updated += 1;
  }
  let removed = 0;
  for (const [rel] of destFiles) {
    if (files.has(rel)) continue;
    const abs = path.join(destReal, ...rel.split("/"));
    if (!isContained(destReal, path.resolve(abs))) {
      throw new Error(`${targetName} removal escapes destination: ${rel}`);
    }
    const info = lstatSync(abs);
    if (info.isSymbolicLink() || !info.isFile()) {
      throw new Error(`${targetName} refuses to remove non-regular entry: ${rel}`);
    }
    unlinkSync(abs);
    removed += 1;
  }
  if (removed > 0) removeEmptyDirs(destReal);
  const manifest = buildManifest(files);
  return { targetName, updated, unchanged, removed, manifest, sourceRoot: realRoot };
}

export function syncWebui({ rootDir, spa = true, skills = true, quiet = false } = {}) {
  const absRoot = path.resolve(rootDir);
  const repoReal = realpathSync(absRoot);
  const webuiRoot = path.join(absRoot, "backend", "internal", "webui");
  if (!existsSync(webuiRoot)) throw new Error(`Missing webui root: ${webuiRoot}`);
  const webuiReal = realpathSync(webuiRoot);
  if (!isContained(repoReal, webuiReal)) throw new Error(`webui root escapes repository: ${webuiRoot}`);
  const manifestPath = path.join(webuiReal, MANIFEST_NAME);
  const existing = readManifest(manifestPath, webuiReal);
  const corrupt = !existing.valid && existsSync(manifestPath);
  const targets = {};
  const results = [];

  if (spa) {
    const result = syncTarget({
      targetName: "dist",
      sourceDir: path.join(absRoot, "apps", "dist"),
      destDir: path.join(webuiRoot, "dist"),
      webuiReal,
      repoReal,
      requiredFile: "index.html",
      corruptManifest: corrupt,
    });
    targets.dist = result.manifest;
    results.push(result);
  } else if (existing.valid && existing.data.targets.dist) {
    targets.dist = existing.data.targets.dist;
  }
  if (skills) {
    const result = syncTarget({
      targetName: "skills",
      sourceDir: path.join(absRoot, "skills"),
      destDir: path.join(webuiRoot, "skills"),
      webuiReal,
      repoReal,
      requiredFile: "",
      corruptManifest: corrupt,
    });
    targets.skills = result.manifest;
    results.push(result);
  } else if (existing.valid && existing.data.targets.skills) {
    targets.skills = existing.data.targets.skills;
  }

  const desiredManifest = {
    version: MANIFEST_VERSION,
    targets,
  };
  const desiredRaw = `${JSON.stringify(desiredManifest, null, 2)}\n`;
  const currentRaw = existing.valid && !corrupt ? readFileSync(manifestPath, "utf8") : "";
  const changed = results.reduce((sum, r) => sum + r.updated + r.removed, 0);
  const manifestChanged = corrupt || !existing.valid || currentRaw !== desiredRaw;
  if (manifestChanged) {
    writeFileAtomic(manifestPath, Buffer.from(desiredRaw));
  }
  const totalUpdated = results.reduce((sum, r) => sum + r.updated, 0);
  const totalRemoved = results.reduce((sum, r) => sum + r.removed, 0);
  const totalUnchanged = results.reduce((sum, r) => sum + r.unchanged, 0);
  for (const result of results) {
    if (!quiet) {
      console.log(
        `${result.targetName}: ${result.updated} written, ${result.removed} removed, ${result.unchanged} unchanged`,
      );
    }
  }
  if (!quiet) {
    console.log(
      changed === 0 && !manifestChanged
        ? "webui sync: up to date (no writes)"
        : `webui sync: ${totalUpdated} written, ${totalRemoved} removed, ${totalUnchanged} unchanged`,
    );
  }
  return {
    updated: totalUpdated,
    removed: totalRemoved,
    unchanged: totalUnchanged,
    changed,
    manifestChanged,
    targets,
  };
}

export function parseArgs(argv) {
  let spa = false;
  let skills = false;
  let rootDir = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
  for (let i = 0; i < argv.length; i += 1) {
    const arg = argv[i];
    if (arg === "--spa-only") spa = true;
    else if (arg === "--skills-only") skills = true;
    else if (arg === "--root" && argv[i + 1]) {
      rootDir = path.resolve(argv[i + 1]);
      i += 1;
    } else if (arg === "--help" || arg === "-h") {
      console.log("Usage: node scripts/sync-webui.mjs [--spa-only|--skills-only] [--root <dir>]");
      process.exit(0);
    } else {
      throw new Error(`Unknown argument: ${arg}`);
    }
  }
  if (!spa && !skills) {
    spa = true;
    skills = true;
  }
  return { rootDir, spa, skills };
}

const isMain =
  process.argv[1] && pathToFileURL(path.resolve(process.argv[1])).href === import.meta.url;
if (isMain) {
  try {
    const options = parseArgs(process.argv.slice(2));
    syncWebui(options);
  } catch (error) {
    console.error(`sync-webui failed: ${error?.message ?? error}`);
    process.exit(1);
  }
}
