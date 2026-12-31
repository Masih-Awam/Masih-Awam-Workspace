#!/usr/bin/env node
// Masih Awam Workspace — safe Agent Skills installer for external agents.
// Cross-platform (Windows/macOS/Linux) with Node.js 18+. Verifies the bundle
// SHA-256 against the authenticated manifest, validates archive entries, and
// never overwrites user-owned or user-modified files.
import { createHash } from "node:crypto";
import { gunzipSync } from "node:zlib";
import fs from "node:fs";
import path from "node:path";
import process from "node:process";

const MANIFEST = ".mawam-skills-manifest.json";
const MAX_FILE = 1024 * 1024;
const MAX_TOTAL = 16 * 1024 * 1024;
const MAX_DECOMPRESSED = MAX_TOTAL + 8 * 1024 * 1024;

function fail(message, code = 1) {
  console.error(`mawam-skills-install: ${message}`);
  process.exit(code);
}

function parseArgs(argv) {
  const out = {};
  for (let i = 0; i < argv.length; i++) {
    const arg = argv[i];
    if (!arg.startsWith("--")) fail(`unexpected argument ${arg}`, 2);
    const key = arg.slice(2);
    const value = argv[i + 1];
    if (value === undefined || value.startsWith("--")) fail(`missing value for --${key}`, 2);
    out[key] = value;
    i++;
  }
  return out;
}

function sha256Hex(data) {
  return createHash("sha256").update(data).digest("hex");
}

function safeRelPath(raw) {
  if (typeof raw !== "string" || raw.length === 0) return null;
  if (raw.includes("\\") || raw.includes("\0")) return null;
  if (path.posix.isAbsolute(raw) || /^[A-Za-z]:/.test(raw)) return null;
  const trimmed = raw.startsWith("./") ? raw.slice(2) : raw;
  const segments = trimmed.split("/");
  for (const seg of segments) {
    if (seg === "" || seg === "." || seg === "..") return null;
    if (seg.includes(":") || seg.endsWith(".") || seg.endsWith(" ")) return null;
  }
  const clean = path.posix.normalize(trimmed);
  if (clean === "." || clean.startsWith("../") || clean === "..") return null;
  return clean;
}

function parseTarGz(gzBytes) {
  let raw;
  try {
    raw = gunzipSync(gzBytes, { maxOutputLength: MAX_DECOMPRESSED });
  } catch (err) {
    if (err && (err.code === "ERR_BUFFER_TOO_LARGE" || err.code === "ERR_OUT_OF_RANGE")) {
      throw new Error("skills bundle exceeds maximum decompressed size");
    }
    throw new Error(`invalid gzip bundle: ${err.message}`);
  }
  if (raw.length > MAX_DECOMPRESSED) {
    throw new Error("skills bundle exceeds maximum decompressed size");
  }
  const files = new Map();
  const fold = new Map();
  let offset = 0;
  let total = 0;
  while (offset + 512 <= raw.length) {
    const header = raw.subarray(offset, offset + 512);
    let allZero = true;
    for (let i = 0; i < 512; i++) {
      if (header[i] !== 0) {
        allZero = false;
        break;
      }
    }
    if (allZero) break;
    const nameField = header.subarray(0, 100).toString("utf8").replace(/\0.*$/, "");
    const prefix = header.subarray(345, 500).toString("utf8").replace(/\0.*$/, "");
    const fullName = prefix ? `${prefix}/${nameField}` : nameField;
    const sizeField = header.subarray(124, 136).toString("ascii").replace(/\0.*$/, "").trim();
    const size = parseInt(sizeField || "0", 8);
    if (!Number.isFinite(size) || size < 0) throw new Error(`invalid tar entry size for ${fullName}`);
    const type = String.fromCharCode(header[156] || 0);
    // Verify header checksum to reject corrupted/forged headers.
    let checksum = 0;
    for (let i = 0; i < 512; i++) {
      checksum += i >= 148 && i < 156 ? 32 : header[i];
    }
    const recorded = parseInt(header.subarray(148, 156).toString("ascii").replace(/\0.*$/, "").trim() || "-1", 8);
    if (checksum !== recorded) throw new Error(`tar header checksum mismatch for ${fullName}`);
    offset += 512;
    if (offset + size > raw.length) throw new Error(`truncated tar entry ${fullName}`);
    const data = raw.subarray(offset, offset + size);
    offset += Math.ceil(size / 512) * 512;
    if (type !== "0" && type !== "\0") {
      throw new Error(`unsafe tar entry type ${JSON.stringify(type)} for ${fullName}`);
    }
    const clean = safeRelPath(fullName);
    if (!clean || clean === MANIFEST) throw new Error(`unsafe tar path ${JSON.stringify(fullName)}`);
    if (files.has(clean)) throw new Error(`duplicate tar entry ${clean}`);
    const lower = clean.toLowerCase();
    if (fold.has(lower) && fold.get(lower) !== clean) throw new Error(`case-fold collision ${fold.get(lower)} / ${clean}`);
    fold.set(lower, clean);
    if (size > MAX_FILE) throw new Error(`tar entry ${clean} exceeds max size`);
    total += size;
    if (total > MAX_TOTAL) throw new Error("bundle exceeds maximum extracted size");
    files.set(clean, Buffer.from(data));
  }
  if (!files.has("engineering-constitution/SKILL.md")) throw new Error("bundle missing required engineering-constitution/SKILL.md");
  return files;
}

function lstatOrNull(p) {
  try {
    return fs.lstatSync(p);
  } catch (err) {
    if (err && err.code === "ENOENT") return null;
    throw err;
  }
}

function assertNoSymlinkParents(root, rel) {
  const parts = rel.split("/");
  let cur = root;
  for (let i = 0; i < parts.length - 1; i++) {
    cur = path.join(cur, parts[i]);
    const st = lstatOrNull(cur);
    if (!st) continue;
    if (st.isSymbolicLink()) throw new Error(`symlink path component in ${rel}`);
    if (!st.isDirectory()) throw new Error(`non-directory path component in ${rel}`);
  }
}

function loadManifest(root) {
  const abs = path.join(root, MANIFEST);
  const st = lstatOrNull(abs);
  if (!st) return { exists: false, files: new Map() };
  if (!st.isFile() || st.isSymbolicLink()) throw new Error("existing manifest is not a regular file");
  const raw = fs.readFileSync(abs, "utf8");
  let parsed;
  try {
    parsed = JSON.parse(raw);
  } catch {
    throw new Error("existing skills manifest is corrupt");
  }
  if (!parsed || typeof parsed !== "object" || !parsed.files || typeof parsed.files !== "object") {
    throw new Error("existing skills manifest is missing files map");
  }
  const files = new Map();
  const fold = new Map();
  for (const [rel, digest] of Object.entries(parsed.files)) {
    if (safeRelPath(rel) !== rel || rel === MANIFEST) throw new Error(`unsafe manifest path ${rel}`);
    if (typeof digest !== "string" || !/^[0-9a-fA-F]{64}$/.test(digest)) throw new Error(`invalid manifest digest for ${rel}`);
    const lower = rel.toLowerCase();
    if (fold.has(lower) && fold.get(lower) !== rel) throw new Error(`manifest case-fold collision ${rel}`);
    fold.set(lower, rel);
    files.set(rel, digest.toLowerCase());
  }
  return { exists: true, files };
}

function inspectExisting(root, rel, manifest) {
  const abs = path.join(root, ...rel.split("/"));
  const st = lstatOrNull(abs);
  if (!st) {
    const dir = path.dirname(abs);
    const base = path.basename(abs);
    if (lstatOrNull(dir)?.isDirectory()) {
      for (const entry of fs.readdirSync(dir)) {
        if (entry !== base && entry.toLowerCase() === base.toLowerCase()) {
          return { exists: true, owned: false, kind: "user_owned_collision", detail: `case-fold collision with ${entry}` };
        }
      }
    }
    return { exists: false, owned: true, kind: "", detail: "" };
  }
  if (!st.isFile() || st.isSymbolicLink()) {
    return { exists: true, owned: false, kind: "unsafe_existing_path", detail: "existing path is not a regular file" };
  }
  if (!manifest.exists) return { exists: true, owned: false, kind: "user_owned_collision", detail: "existing file is not managed by a previous install" };
  const recorded = manifest.files.get(rel);
  if (!recorded) return { exists: true, owned: false, kind: "user_owned_collision", detail: "existing file is not managed by a previous install" };
  const data = fs.readFileSync(abs);
  if (sha256Hex(data) !== recorded) return { exists: true, owned: false, kind: "modified_managed_file", detail: "managed file was modified by the user" };
  return { exists: true, owned: true, kind: "", detail: "" };
}

async function main() {
  const args = parseArgs(process.argv.slice(2));
  const origin = (args.origin || "").replace(/\/+$/, "");
  const token = args.token || process.env.MAWAM_MCP_TOKEN || "";
  const targetDir = args.dir || "";
  if (!origin || !/^https?:\/\//.test(origin)) fail("--origin must be an http(s) URL", 2);
  if (!targetDir) fail("--dir is required", 2);
  const headers = token ? { Authorization: `Bearer ${token}` } : {};

  let manifestRes;
  try {
    manifestRes = await fetch(`${origin}/api/v1/skills`, { headers });
  } catch (err) {
    fail(`failed to fetch skills manifest: ${err.message}`);
  }
  if (!manifestRes.ok) fail(`skills manifest request failed with HTTP ${manifestRes.status}`);
  const catalog = await manifestRes.json();
  if (!catalog || typeof catalog.bundleDigest !== "string" || !/^[0-9a-fA-F]{64}$/.test(catalog.bundleDigest)) {
    fail("skills manifest is missing a valid bundleDigest");
  }
  const bundleUrl = catalog.bundleUrl || `${origin}/api/v1/skills/bundle.tar.gz`;
  let bundleRes;
  try {
    bundleRes = await fetch(bundleUrl, { headers });
  } catch (err) {
    fail(`failed to fetch skills bundle: ${err.message}`);
  }
  if (!bundleRes.ok) fail(`skills bundle request failed with HTTP ${bundleRes.status}`);
  const headerDigest = (bundleRes.headers.get("x-bundle-sha256") || "").trim();
  if (headerDigest && headerDigest.toLowerCase() !== catalog.bundleDigest.toLowerCase()) {
    fail("X-Bundle-SHA256 header does not match manifest bundleDigest");
  }
  const bundle = Buffer.from(await bundleRes.arrayBuffer());
  const actualDigest = sha256Hex(bundle);
  if (actualDigest.toLowerCase() !== catalog.bundleDigest.toLowerCase()) {
    fail(`bundle digest mismatch: got ${actualDigest}, want ${catalog.bundleDigest}`);
  }
  let files;
  try {
    files = parseTarGz(bundle);
  } catch (err) {
    fail(err.message);
  }

  fs.mkdirSync(targetDir, { recursive: true });
  const root = fs.realpathSync(targetDir);
  // Recover stale staging directories from an interrupted previous install.
  for (const entry of fs.readdirSync(root, { withFileTypes: true })) {
    if (entry.isDirectory() && entry.name.startsWith(".mawam-skills-stage-")) {
      fs.rmSync(path.join(root, entry.name), { recursive: true, force: true });
    }
  }
  let prev;
  try {
    prev = loadManifest(root);
  } catch (err) {
    fail(err.message);
  }

  const paths = [...files.keys()].sort();
  const conflicts = [];
  for (const rel of paths) {
    try {
      assertNoSymlinkParents(root, rel);
    } catch (err) {
      fail(err.message);
    }
    const res = inspectExisting(root, rel, prev);
    if (res.exists && !res.owned) conflicts.push({ path: rel, kind: res.kind, detail: res.detail });
  }
  if (conflicts.length > 0) {
    console.log(JSON.stringify({ bundleDigest: actualDigest, conflicts, installed: [], removed: [], preserved: conflicts.map((c) => c.path) }, null, 2));
    fail(`conflicts detected (${conflicts.map((c) => c.path).join(", ")}); existing files were preserved`, 3);
  }

  const removals = [];
  const preserved = [];
  const obsoleteConflicts = [];
  if (prev.exists) {
    for (const oldRel of [...prev.files.keys()].sort()) {
      if (files.has(oldRel)) continue;
      try {
        assertNoSymlinkParents(root, oldRel);
      } catch (err) {
        fail(err.message);
      }
      const abs = path.join(root, ...oldRel.split("/"));
      const st = lstatOrNull(abs);
      if (!st) continue;
      if (!st.isFile() || st.isSymbolicLink()) {
        preserved.push(oldRel);
        obsoleteConflicts.push({ path: oldRel, kind: "preserved_modified_obsolete", detail: "existing path is not a regular file; preserved" });
        continue;
      }
      const data = fs.readFileSync(abs);
      if (sha256Hex(data) !== prev.files.get(oldRel)) {
        preserved.push(oldRel);
        obsoleteConflicts.push({ path: oldRel, kind: "preserved_modified_obsolete", detail: "managed file was modified by the user; preserved" });
        continue;
      }
      removals.push(oldRel);
    }
  }

  const stageDir = fs.mkdtempSync(path.join(root, ".mawam-skills-stage-"));
  const backupDir = path.join(stageDir, ".backup");
  fs.mkdirSync(backupDir, { recursive: true });
  const backups = [];
  const moveToBackup = (rel) => {
    const abs = path.join(root, ...rel.split("/"));
    const st = lstatOrNull(abs);
    const entry = { rel, abs, existed: false, backupTo: "" };
    if (st) {
      const dst = path.join(backupDir, ...rel.split("/"));
      fs.mkdirSync(path.dirname(dst), { recursive: true });
      fs.renameSync(abs, dst);
      entry.existed = true;
      entry.backupTo = dst;
    }
    backups.push(entry);
  };
  const rollback = () => {
    for (let i = backups.length - 1; i >= 0; i--) {
      const b = backups[i];
      try { fs.rmSync(b.abs, { force: true }); } catch {}
      if (b.existed && b.backupTo) {
        try {
          fs.mkdirSync(path.dirname(b.abs), { recursive: true });
          fs.renameSync(b.backupTo, b.abs);
        } catch {}
      }
    }
  };

  const installed = [];
  const newManifest = { bundleDigest: actualDigest, files: {} };
  try {
    for (const rel of paths) {
      const staged = path.join(stageDir, ...rel.split("/"));
      fs.mkdirSync(path.dirname(staged), { recursive: true });
      fs.writeFileSync(staged, files.get(rel), { mode: 0o644 });
    }
    for (const rel of paths) {
      assertNoSymlinkParents(root, rel);
      const abs = path.join(root, ...rel.split("/"));
      fs.mkdirSync(path.dirname(abs), { recursive: true });
      assertNoSymlinkParents(root, rel);
      moveToBackup(rel);
      fs.renameSync(path.join(stageDir, ...rel.split("/")), abs);
      newManifest.files[rel] = sha256Hex(files.get(rel));
      installed.push(rel);
    }
    for (const rel of removals) {
      assertNoSymlinkParents(root, rel);
      moveToBackup(rel);
    }
    moveToBackup(MANIFEST);
    const tmpManifest = path.join(stageDir, "manifest.tmp");
    fs.writeFileSync(tmpManifest, JSON.stringify(newManifest, null, 2), { mode: 0o644 });
    fs.renameSync(tmpManifest, path.join(root, MANIFEST));
  } catch (err) {
    rollback();
    try { fs.rmSync(stageDir, { recursive: true, force: true }); } catch {}
    fail(`installation failed and was rolled back: ${err.message}`);
  }
  fs.rmSync(stageDir, { recursive: true, force: true });
  console.log(JSON.stringify({ bundleDigest: actualDigest, installed, removed: removals, preserved, conflicts: obsoleteConflicts }, null, 2));
}

main().catch((err) => fail(err && err.stack ? err.stack : String(err)));
