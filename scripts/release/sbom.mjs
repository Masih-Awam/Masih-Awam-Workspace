#!/usr/bin/env node
import { createHash } from "node:crypto";
import { existsSync, readFileSync, writeFileSync, mkdirSync } from "node:fs";
import path from "node:path";
import process from "node:process";
import { fileURLToPath } from "node:url";

export function parseArgs(argv) {
  const args = {};
  for (let i = 0; i < argv.length; i += 1) {
    const key = argv[i];
    if (!key.startsWith("--")) throw new Error(`unexpected argument: ${key}`);
    const value = argv[i + 1];
    if (value === undefined || value.startsWith("--")) throw new Error(`missing value for ${key}`);
    args[key.slice(2)] = value;
    i += 1;
  }
  return args;
}

function purlName(name) {
  return encodeURIComponent(name).replace(/%2F/g, "/");
}

export function collectNpmComponents(root) {
  const locks = [
    "package-lock.json",
    "apps/package-lock.json",
    "web/package-lock.json",
    "backend/internal/sandboxd/manifests/ts-lsp/package-lock.json",
    "backend/internal/sandboxd/manifests/video/package-lock.json",
  ];
  const components = [];
  for (const rel of locks) {
    const file = path.join(root, rel);
    if (!existsSync(file)) continue;
    let lock;
    try {
      lock = JSON.parse(readFileSync(file, "utf8"));
    } catch {
      throw new Error(`invalid package lock ${rel}`);
    }
    const packages = lock.packages && typeof lock.packages === "object" ? lock.packages : {};
    for (const [key, meta] of Object.entries(packages)) {
      if (!key || !meta || typeof meta !== "object") continue;
      if (!key.includes("node_modules/")) continue;
      const name = typeof meta.name === "string" && meta.name ? meta.name : key.slice(key.lastIndexOf("node_modules/") + "node_modules/".length);
      const version = typeof meta.version === "string" ? meta.version : "";
      if (!name || !version) continue;
      components.push({
        type: "library",
        name,
        version,
        purl: `pkg:npm/${purlName(name)}@${encodeURIComponent(version)}`,
        properties: [{ name: "manifest", value: rel }],
      });
    }
  }
  return components;
}

function stripGoComment(line) {
  const idx = line.indexOf("//");
  return (idx >= 0 ? line.slice(0, idx) : line).trim();
}

export function collectGoComponents(root) {
  const mods = [
    "backend/go.mod",
    "backend/cmd/mawam-desktop/go.mod",
    "backend/internal/sandboxd/manifests/gopls/go.mod",
  ];
  const components = [];
  for (const rel of mods) {
    const file = path.join(root, rel);
    if (!existsSync(file)) continue;
    const text = readFileSync(file, "utf8");
    let inRequire = false;
    for (const raw of text.split(/\r?\n/)) {
      const line = stripGoComment(raw);
      if (!line) continue;
      if (/^require\s*\($/.test(line)) {
        inRequire = true;
        continue;
      }
      if (inRequire && line === ")") {
        inRequire = false;
        continue;
      }
      let module = "";
      let version = "";
      if (inRequire) {
        const m = /^(\S+)\s+(v\S+)$/.exec(line);
        if (m) [, module, version] = m;
      } else {
        const m = /^require\s+(\S+)\s+(v\S+)$/.exec(line);
        if (m) [, module, version] = m;
      }
      if (!module || !version) continue;
      components.push({
        type: "library",
        name: module,
        version,
        purl: `pkg:golang/${module}@${version}`,
        properties: [{ name: "manifest", value: rel }],
      });
    }
  }
  return components;
}

function dedupeComponents(components) {
  const merged = new Map();
  for (const c of components) {
    const key = `${c.purl}\u0000${c.properties?.[0]?.value ?? ""}`;
    if (!merged.has(key)) merged.set(key, c);
  }
  return [...merged.values()].sort((a, b) => a.purl.localeCompare(b.purl));
}

function fakeUuid(seed) {
  const hash = createHash("sha256").update(seed).digest("hex").slice(0, 32).split("");
  hash[12] = "4";
  hash[16] = ((parseInt(hash[16], 16) & 0x3) | 0x8).toString(16);
  const h = hash.join("");
  return `${h.slice(0, 8)}-${h.slice(8, 12)}-${h.slice(12, 16)}-${h.slice(16, 20)}-${h.slice(20)}`;
}

export function buildReleaseSBOM({ version, revision, root = process.cwd() }) {
  if (!version || !revision) throw new Error("version and revision are required");
  const components = dedupeComponents([...collectNpmComponents(root), ...collectGoComponents(root)]);
  if (components.length === 0) throw new Error("no dependency manifests found for SBOM");
  const artifactInput = `${version}\u0000${revision}\u0000${components.map((c) => c.purl).join("\n")}`;
  const serial = fakeUuid(artifactInput);
  return {
    bomFormat: "CycloneDX",
    specVersion: "1.6",
    serialNumber: `urn:uuid:${serial}`,
    version: 1,
    metadata: {
      tools: [{ type: "application", name: "mawam-release-sbom", version: "1" }],
      component: {
        type: "application",
        name: "Masih-Awam-Workspace",
        version: String(version),
        properties: [
          { name: "mawam:sourceRevision", value: String(revision) },
          { name: "mawam:bomRefScope", value: "shipped-and-toolchain-manifests" },
        ],
      },
    },
    components,
  };
}

export function writeReleaseSBOM({ version, revision, root = process.cwd(), out }) {
  const sbom = buildReleaseSBOM({ version, revision, root });
  if (out) {
    mkdirSync(path.dirname(path.resolve(out)), { recursive: true });
    writeFileSync(out, `${JSON.stringify(sbom, null, 2)}\n`, { mode: 0o644 });
  }
  return sbom;
}

function main() {
  const args = parseArgs(process.argv.slice(2));
  const version = args.version ?? "";
  const revision = args.revision ?? "";
  const out = args.out ?? "";
  if (!version || !revision || !out) throw new Error("--version, --revision, and --out are required");
  const sbom = writeReleaseSBOM({
    version,
    revision,
    root: args.root ?? path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..", ".."),
    out,
  });
  process.stdout.write(`${JSON.stringify({ out, components: sbom.components.length, serialNumber: sbom.serialNumber })}\n`);
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  try {
    main();
  } catch (error) {
    console.error(`sbom: ${error instanceof Error ? error.message : String(error)}`);
    process.exit(1);
  }
}
