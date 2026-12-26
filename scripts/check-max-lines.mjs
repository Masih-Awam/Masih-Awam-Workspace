import { readdirSync, readFileSync, statSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const rootDir = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const maxPhysicalLines = 800;

const scanRoots = ["backend", "apps", "web", "cli", "scripts", ".github"];
const excludedDirs = new Set([
  ".git",
  "node_modules",
  "dist",
  "coverage",
  ".vite",
  ".next",
  "target",
  ".venv",
  ".mawam",
  ".execbroker",
]);
const excludedFiles = new Set([
  "package-lock.json",
  "pnpm-lock.yaml",
  "yarn.lock",
  "cargo.lock",
  "go.sum",
  "bun.lock",
  "bun.lockb",
]);
const applicableConfigFiles = new Set([
  "makefile",
  "dockerfile",
  "tsconfig.json",
  "biome.json",
  "mawam.workspace.json",
  "package.json",
]);
const applicableExts = new Set([
  ".go",
  ".ts",
  ".tsx",
  ".js",
  ".jsx",
  ".mjs",
  ".cjs",
  ".rs",
  ".py",
  ".rb",
  ".java",
  ".kt",
  ".cs",
  ".php",
  ".vue",
  ".svelte",
  ".css",
  ".scss",
  ".html",
  ".sql",
  ".sh",
  ".bash",
  ".zsh",
  ".ps1",
  ".yaml",
  ".yml",
  ".toml",
]);

function countPhysicalLines(buf) {
  if (buf.length === 0) return 0;
  let lines = 0;
  for (let i = 0; i < buf.length; i++) {
    if (buf[i] === 0x0a) lines++;
  }
  if (buf[buf.length - 1] !== 0x0a) lines++;
  return lines;
}

function isApplicableFile(name) {
  const lower = name.toLowerCase();
  if (excludedFiles.has(lower)) return false;
  if (applicableConfigFiles.has(lower)) return true;
  return applicableExts.has(path.extname(lower));
}

function walk(dir, violations) {
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) {
      if (excludedDirs.has(entry.name.toLowerCase())) continue;
      walk(full, violations);
      continue;
    }
    if (!entry.isFile() || !isApplicableFile(entry.name)) continue;

    const lines = countPhysicalLines(readFileSync(full));
    if (lines > maxPhysicalLines) {
      violations.push({
        path: path.relative(rootDir, full).replaceAll(path.sep, "/"),
        lines,
      });
    }
  }
}

const violations = [];
for (const entry of readdirSync(rootDir, { withFileTypes: true })) {
  if (entry.isFile() && isApplicableFile(entry.name)) {
    const full = path.join(rootDir, entry.name);
    const lines = countPhysicalLines(readFileSync(full));
    if (lines > maxPhysicalLines) {
      violations.push({ path: entry.name, lines });
    }
  }
}
for (const sub of scanRoots) {
  const abs = path.join(rootDir, sub);
  try {
    if (statSync(abs).isDirectory()) {
      walk(abs, violations);
    }
  } catch {
    // Ignore missing optional root.
  }
}

if (violations.length > 0) {
  console.error(`Max-lines gate failed (limit ${maxPhysicalLines}):`);
  for (const v of violations) {
    console.error(`  - ${v.path}: ${v.lines} lines`);
  }
  process.exit(1);
}

console.log(`Max-lines gate passed: 0 applicable files exceed ${maxPhysicalLines} physical lines.`);
