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

export const REQUIRED_NPM_MANIFESTS = [
  { path: "apps/package-lock.json", scope: "workspace-app-ui" },
  { path: "web/package-lock.json", scope: "web-landing-docs" },
  { path: "backend/internal/sandboxd/manifests/ts-lsp/package-lock.json", scope: "managed-ts-lsp-runtime" },
  { path: "backend/internal/sandboxd/manifests/video/package-lock.json", scope: "managed-video-runtime" },
];

export const REQUIRED_GO_MANIFESTS = [
  { path: "backend/go.mod", scope: "workspace-server-cli" },
  { path: "backend/cmd/mawam-desktop/go.mod", scope: "native-desktop-shell" },
  { path: "backend/internal/sandboxd/manifests/gopls/go.mod", scope: "managed-gopls-runtime" },
];

function sha256File(abs) {
  return createHash("sha256").update(readFileSync(abs)).digest("hex");
}

function purlNpm(name) {
  return `pkg:npm/${encodeURIComponent(name).replace(/%2F/g, "/")}`;
}

function purlGolang(module) {
  return `pkg:golang/${module}`;
}

export function collectNpmComponents(root) {
  const components = [];
  for (const manifest of REQUIRED_NPM_MANIFESTS) {
    const file = path.join(root, manifest.path);
    if (!existsSync(file)) throw new Error(`missing required npm manifest ${manifest.path}`);
    let lock;
    try {
      lock = JSON.parse(readFileSync(file, "utf8"));
    } catch {
      throw new Error(`invalid package lock ${manifest.path}`);
    }
    const packages = lock.packages && typeof lock.packages === "object" ? lock.packages : null;
    if (!packages) throw new Error(`package lock ${manifest.path} has no packages map`);
    const digest = sha256File(file);
    for (const [key, meta] of Object.entries(packages)) {
      if (!key || !meta || typeof meta !== "object") continue;
      if (!key.includes("node_modules/")) continue;
      const name = typeof meta.name === "string" && meta.name ? meta.name : key.slice(key.lastIndexOf("node_modules/") + "node_modules/".length);
      const version = typeof meta.version === "string" ? meta.version : "";
      if (!name || !version) throw new Error(`npm lock ${manifest.path} entry ${key} is missing name/version`);
      components.push({
        type: "library",
        "bom-ref": `${purlNpm(name)}@${version}#${manifest.path}`,
        name,
        version,
        purl: `${purlNpm(name)}@${version}`,
        properties: [
          { name: "mawam:manifest", value: manifest.path },
          { name: "mawam:manifestSha256", value: digest },
          { name: "mawam:scope", value: manifest.scope },
        ],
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
  const components = [];
  for (const manifest of REQUIRED_GO_MANIFESTS) {
    const file = path.join(root, manifest.path);
    if (!existsSync(file)) throw new Error(`missing required Go manifest ${manifest.path}`);
    const text = readFileSync(file, "utf8");
    const digest = createHash("sha256").update(text).digest("hex");
    let inRequire = false;
    let foundAny = false;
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
      foundAny = true;
      components.push({
        type: "library",
        "bom-ref": `${purlGolang(module)}@${version}#${manifest.path}`,
        name: module,
        version,
        purl: `${purlGolang(module)}@${version}`,
        properties: [
          { name: "mawam:manifest", value: manifest.path },
          { name: "mawam:manifestSha256", value: digest },
          { name: "mawam:scope", value: manifest.scope },
        ],
      });
    }
    if (!foundAny) throw new Error(`Go manifest ${manifest.path} declares no dependencies`);
  }
  return components;
}

function dedupeComponents(components) {
  const merged = new Map();
  for (const c of components) {
    const manifest = c.properties?.[0]?.value ?? "";
    const key = `${c["bom-ref"]}\u0000${manifest}`;
    if (!merged.has(key)) merged.set(key, c);
  }
  return [...merged.values()].sort((a, b) => a["bom-ref"].localeCompare(b["bom-ref"]));
}

function fakeUuid(seed) {
  const hash = createHash("sha256").update(seed).digest("hex").slice(0, 32).split("");
  hash[12] = "4";
  hash[16] = ((parseInt(hash[16], 16) & 0x3) | 0x8).toString(16);
  const h = hash.join("");
  return `${h.slice(0, 8)}-${h.slice(8, 12)}-${h.slice(12, 16)}-${h.slice(16, 20)}-${h.slice(20)}`;
}

export function validateReleaseSBOM(sbom) {
  if (!sbom || typeof sbom !== "object") throw new Error("SBOM must be an object");
  if (sbom.bomFormat !== "CycloneDX") throw new Error("SBOM bomFormat must be CycloneDX");
  if (sbom.specVersion !== "1.6") throw new Error("SBOM specVersion must be 1.6");
  if (!/^urn:uuid:[0-9a-f-]{36}$/.test(String(sbom.serialNumber ?? ""))) throw new Error("SBOM serialNumber must be urn:uuid");
  if (!Number.isInteger(sbom.version) || sbom.version < 1) throw new Error("SBOM version must be a positive integer");
  if (!sbom.metadata?.component?.name || !sbom.metadata?.component?.version) throw new Error("SBOM metadata component is required");
  if (!Array.isArray(sbom.components) || sbom.components.length === 0) throw new Error("SBOM components must be non-empty");
  const refs = new Set();
  for (const c of sbom.components) {
    if (!c || c.type !== "library" || !c.name || !c.version || !c.purl || !c["bom-ref"]) {
      throw new Error("SBOM component is missing required fields");
    }
    if (refs.has(c["bom-ref"])) throw new Error(`duplicate SBOM bom-ref ${c["bom-ref"]}`);
    refs.add(c["bom-ref"]);
  }
  const scopes = new Set(REQUIRED_NPM_MANIFESTS.concat(REQUIRED_GO_MANIFESTS).map((m) => m.scope));
  const seenScopes = new Set(sbom.components.map((c) => c.properties?.find((p) => p.name === "mawam:scope")?.value));
  for (const scope of scopes) {
    if (!seenScopes.has(scope)) throw new Error(`SBOM missing manifest scope ${scope}`);
  }
  return true;
}

export function buildReleaseSBOM({ version, revision, root = process.cwd() }) {
  if (!version || !revision) throw new Error("version and revision are required");
  const components = dedupeComponents([...collectNpmComponents(root), ...collectGoComponents(root)]);
  if (components.length === 0) throw new Error("no dependency manifests found for SBOM");
  const artifactInput = `${version}\u0000${revision}\u0000${components.map((c) => c["bom-ref"]).join("\n")}`;
  const serial = fakeUuid(artifactInput);
  const sbom = {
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
          { name: "mawam:bomRefScope", value: "shipped-and-managed-runtime-manifests" },
          { name: "mawam:requiredManifests", value: REQUIRED_NPM_MANIFESTS.concat(REQUIRED_GO_MANIFESTS).map((m) => `${m.scope}:${m.path}`).join(",") },
        ],
      },
      properties: [
        { name: "mawam:sourceRevision", value: String(revision) },
        { name: "mawam:targetPlatforms", value: "linux/amd64,darwin/amd64,windows/amd64" },
      ],
    },
    components,
  };
  validateReleaseSBOM(sbom);
  return sbom;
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
