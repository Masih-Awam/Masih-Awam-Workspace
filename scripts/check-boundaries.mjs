import { spawnSync } from "node:child_process";
import { existsSync, readdirSync, readFileSync, statSync } from "node:fs";
import os from "node:os";
import path from "node:path";
import process from "node:process";
import { fileURLToPath } from "node:url";

export const BACKEND_OWNERS = {
  "cmd/mawam": { layer: "composition", owner: "composition" },
  "cmd/server": { layer: "composition", owner: "composition" },
  "cmd/sandbox": { layer: "composition", owner: "composition" },
  "cmd/connector-mariadb": { layer: "composition", owner: "connector" },
  "cmd/connector-mysql": { layer: "composition", owner: "connector" },
  "cmd/connector-postgres": { layer: "composition", owner: "connector" },
  "cmd/connector-sqlite": { layer: "composition", owner: "connector" },
  "internal/appserver": { layer: "composition", owner: "composition" },
  test: { layer: "composition", owner: "e2e-tests" },
  "internal/http": { layer: "transport", owner: "http" },
  "internal/mcpserver": { layer: "transport", owner: "mcp" },
  "internal/domain": { layer: "shared", owner: "domain-contracts" },
  "internal/studio": { layer: "shared", owner: "lowcode-model" },
  "internal/syncstate": { layer: "shared", owner: "realtime-contracts" },
  "internal/toolchain": { layer: "shared", owner: "toolchain-contracts" },
  "internal/buildinfo": { layer: "shared", owner: "build-info" },
  "internal/dependency": { layer: "shared", owner: "dependency-contracts" },
  "internal/config": { layer: "platform", owner: "platform-config" },
  "internal/security": { layer: "platform", owner: "platform-security" },
  "internal/launch": { layer: "platform", owner: "platform-launch" },
  "internal/webui": { layer: "platform", owner: "platform-assets" },
  "internal/sandbox": { layer: "platform", owner: "sandbox-adapter" },
  "internal/sandboxd": { layer: "platform", owner: "os-sandbox" },
  "internal/sandboxd/internal": { layer: "platform", owner: "os-sandbox" },
  "internal/connector": { layer: "platform", owner: "connector-protocol" },
  "internal/connector/mysql": { layer: "platform", owner: "connector-protocol" },
  "internal/connector/postgres": { layer: "platform", owner: "connector-protocol" },
  "internal/connector/sqlite": { layer: "platform", owner: "connector-protocol" },
  "internal/connector/protocol": { layer: "platform", owner: "connector-protocol" },
  "internal/projectdb": { layer: "platform", owner: "project-db" },
  "internal/store": { layer: "platform", owner: "storage" },
  "internal/oidcclient": { layer: "platform", owner: "identity-adapters" },
  "internal/sourcefiles": { layer: "feature", owner: "projects-source" },
  "internal/workspace": { layer: "feature", owner: "projects-source" },
  "internal/execbroker": { layer: "feature", owner: "highcode-execution" },
  "internal/governance": { layer: "feature", owner: "governance" },
  "internal/skills": { layer: "feature", owner: "agent-skills" },
  "internal/github": { layer: "feature", owner: "source-control" },
  "internal/projectdeps": { layer: "feature", owner: "dependencies" },
  "internal/publish": { layer: "feature", owner: "publishing" },
  "internal/codegen": { layer: "feature", owner: "lowcode-codegen" },
  "internal/codegen/ir": { layer: "feature", owner: "lowcode-codegen" },
  "internal/codegen/react": { layer: "feature", owner: "lowcode-codegen" },
  "internal/codegen/nodejs": { layer: "feature", owner: "lowcode-codegen" },
  "internal/codegen/nextjs": { layer: "feature", owner: "lowcode-codegen" },
  "internal/oidc": { layer: "feature", owner: "identity" },
};

// Cross-feature backend edges must be explicit, one-directional public contract calls.
export const ALLOWED_BACKEND_FEATURE_EDGES = new Set([
  "highcode-execution->governance",
  "highcode-execution->projects-source",
  "agent-skills->governance",
  "source-control->projects-source",
  "dependencies->projects-source",
  "publishing->lowcode-codegen",
  "publishing->governance",
]);

export const ALLOWED_FRONTEND_FEATURE_EDGES = new Set(["studio->ide"]);

export function classifyBackendPackage(importPath) {
  const rel = importPath.replace(/^github\.com\/Masih-Awam\/Masih-Awam-Workspace\/backend\//, "");
  const normalized = rel.replace(/^cmd\//, "cmd/").replace(/^internal\//, "internal/");
  if (BACKEND_OWNERS[normalized]) return { rel: normalized, ...BACKEND_OWNERS[normalized] };
  for (const [prefix, info] of Object.entries(BACKEND_OWNERS)) {
    if (normalized === prefix || normalized.startsWith(`${prefix}/`)) {
      return { rel: normalized, ...info };
    }
  }
  throw new Error(`unclassified backend package: ${importPath}`);
}

export function checkBackendGraph(packages) {
  const violations = [];
  const modulePrefix = "github.com/Masih-Awam/Masih-Awam-Workspace/backend/";
  for (const pkg of packages) {
    const importer = classifyBackendPackage(pkg.path);
    for (const importedPath of pkg.imports) {
      if (!importedPath.startsWith(modulePrefix)) continue;
      if (importedPath === pkg.path) continue;
      const imported = classifyBackendPackage(importedPath);
      const edge = `${importer.owner}->${imported.owner}`;
      if (importer.owner === imported.owner) continue;
      if (
        (importer.layer === "feature" || importer.layer === "platform" || importer.layer === "shared") &&
        (imported.layer === "transport" || imported.layer === "composition")
      ) {
        violations.push(`${importer.rel} (${importer.layer}) must not import ${imported.rel} (${imported.layer})`);
        continue;
      }
      if (importer.layer === "platform" && imported.layer === "feature") {
        violations.push(`${importer.rel} (platform) must not import feature ${imported.rel}`);
        continue;
      }
      if (importer.layer === "shared" && imported.layer !== "shared") {
        violations.push(`${importer.rel} (shared contract) must not import ${imported.layer} package ${imported.rel}`);
        continue;
      }
      if (importer.layer === "feature" && imported.layer === "feature" && !ALLOWED_BACKEND_FEATURE_EDGES.has(edge)) {
        violations.push(`${importer.rel} must not import feature ${imported.rel}; allowed cross-feature edge not declared (${edge})`);
      }
    }
  }
  return { violations, packageCount: packages.length };
}

export function collectGoPackages(backendDir) {
  const result = spawnSync("go", ["list", "-f", "{{.ImportPath}}|{{join .Imports \",\"}}", "./..."], {
    cwd: backendDir,
    encoding: "utf8",
    maxBuffer: 16 * 1024 * 1024,
  });
  if ((result.status ?? 1) !== 0) {
    throw new Error(`go list failed: ${result.stderr || result.stdout}`);
  }
  return result.stdout
    .split("\n")
    .map((line) => line.trim())
    .filter(Boolean)
    .map((line) => {
      const [importPath, rawImports = ""] = line.split("|");
      return {
        path: importPath,
        imports: rawImports.split(",").map((item) => item.trim()).filter(Boolean),
      };
    });
}

function stripQuery(spec) {
  return spec.split("?")[0];
}

export function resolveFrontendImport(spec, fromFile, srcRoot) {
  const clean = stripQuery(spec);
  if (clean.startsWith("@/")) return path.join(srcRoot, ...clean.slice(2).split("/"));
  if (clean.startsWith(".")) return path.resolve(path.dirname(fromFile), clean);
  return "";
}

function candidateFiles(base) {
  const candidates = [base];
  for (const ext of [".ts", ".tsx", ".js", ".jsx"]) candidates.push(`${base}${ext}`);
  for (const ext of [".ts", ".tsx", ".js", ".jsx"]) candidates.push(path.join(base, `index${ext}`));
  return candidates;
}

function frontendFileKind(file, srcRoot) {
  const rel = path.relative(srcRoot, file).split(path.sep).join("/");
  const featureMatch = /^features\/([^/]+)\/(.+)$/.exec(rel);
  if (featureMatch) {
    return { rel, feature: featureMatch[1], isFeature: true, isPublicIndex: featureMatch[2] === "index.ts" || featureMatch[2] === "index.tsx" };
  }
  return { rel, feature: "", isFeature: false, isPublicIndex: false };
}

function extractSpecifiers(source) {
  const specs = [];
  const patterns = [
    /\bfrom\s+["']([^"']+)["']/g,
    /\bimport\s*\(\s*["']([^"']+)["']\s*\)/g,
    /\bimport\s+["']([^"']+)["']/g,
    /\bvi\.mock\s*\(\s*["']([^"']+)["']/g,
  ];
  for (const pattern of patterns) {
    for (const match of source.matchAll(pattern)) specs.push(match[1]);
  }
  return specs;
}

export function checkFrontendGraph(files, srcRoot, edges = ALLOWED_FRONTEND_FEATURE_EDGES) {
  const violations = [];
  const graph = new Map();
  const existing = new Set();
  for (const file of files) {
    for (const candidate of candidateFiles(file)) existing.add(path.resolve(candidate));
  }
  for (const file of files) {
    if (!/\.(ts|tsx)$/.test(file)) continue;
    const source = readFileSync(file, "utf8");
    const from = frontendFileKind(path.resolve(file), path.resolve(srcRoot));
    if (from.isFeature && from.rel.startsWith(`features/${from.feature}/`) && file.includes(`${path.sep}domain${path.sep}`)) {
      for (const spec of extractSpecifiers(source)) {
        if (spec === "react" || spec.startsWith("react/") || spec === "zustand" || spec.startsWith("zustand/")) {
          violations.push(`${from.rel} is a pure domain module and must not import ${spec}`);
        }
      }
    }
    for (const spec of extractSpecifiers(source)) {
      const resolved = resolveFrontendImport(spec, path.resolve(file), path.resolve(srcRoot));
      if (!resolved) continue;
      let match = candidateFiles(resolved).find((candidate) => existing.has(path.resolve(candidate)));
      if (!match) {
        if (existsSync(resolved) && statSync(resolved).isFile()) {
          match = resolved;
        } else {
          violations.push(`${from.rel} has unresolved internal import ${spec}`);
          continue;
        }
      }
      const targetAbs = path.resolve(match);
      const to = frontendFileKind(targetAbs, path.resolve(srcRoot));
      if (from.isFeature) {
        if (to.rel === "app" || to.rel.startsWith("app/")) {
          violations.push(`${from.rel} must not import app shell ${to.rel} (${spec})`);
          continue;
        }
        if (to.isFeature && to.feature !== from.feature) {
          if (!to.isPublicIndex) {
            violations.push(`${from.rel} must not deep-import feature ${to.feature} internal ${to.rel}`);
          } else if (!edges.has(`${from.feature}->${to.feature}`)) {
            violations.push(`${from.rel} imports undeclared feature contract ${from.feature}->${to.feature}`);
          } else {
            if (!graph.has(from.feature)) graph.set(from.feature, new Set());
            graph.get(from.feature).add(to.feature);
          }
        }
      } else if (to.isFeature && !to.isPublicIndex) {
        if (!from.rel.startsWith("features/")) {
          violations.push(`${from.rel} must import feature ${to.feature} through its public index (got ${spec})`);
        }
      }
    }
  }
  // Cycle detection across feature dependency graph.
  const state = new Map();
  const visit = (node, stack) => {
    state.set(node, 1);
    for (const next of graph.get(node) ?? []) {
      if (state.get(next) === 1) {
        violations.push(`frontend feature cycle: ${[...stack, next].join(" -> ")}`);
      } else if (!state.get(next)) {
        visit(next, [...stack, next]);
      }
    }
    state.set(node, 2);
  };
  for (const node of graph.keys()) if (!state.get(node)) visit(node, [node]);
  return { violations, edgeCount: [...graph.values()].reduce((sum, set) => sum + set.size, 0) };
}

export function collectFrontendFiles(srcRoot) {
  const files = [];
  const visit = (dir) => {
    for (const entry of readdirSync(dir, { withFileTypes: true })) {
      const full = path.join(dir, entry.name);
      if (entry.isDirectory()) {
        if (entry.name === "node_modules" || entry.name === "dist") continue;
        visit(full);
      } else if (entry.isFile() && /\.(ts|tsx)$/.test(entry.name)) {
        files.push(full);
      }
    }
  };
  if (existsSync(srcRoot)) visit(srcRoot);
  return files;
}

export function selfTest() {
  const fs = requireFs();
  const tempDir = fs.mkdtempSync(path.join(os.tmpdir(), "mawam-boundary-selftest-"));
  try {
    const syntheticRoot = path.join(tempDir, "apps", "src");
    const write = (rel, source) => {
      const abs = path.join(syntheticRoot, rel);
      fs.mkdirSync(path.dirname(abs), { recursive: true });
      fs.writeFileSync(abs, source);
    };
    write("features/ide/index.ts", 'export const ProjectIdePage = () => null;\n');
    write("features/ide/ProjectIdePage.tsx", 'import { x } from "@/shared/lib";\nexport const ProjectIdePage = () => x;\n');
    write("features/studio/index.ts", 'export const StudioPage = () => null;\n');
    write("features/studio/StudioPage.tsx", 'import { ProjectIdePage } from "@/features/ide";\nexport const StudioPage = () => ProjectIdePage;\n');
    write("components/Shell.tsx", 'import { ProjectIdePage } from "@/features/ide";\nexport const Shell = () => ProjectIdePage;\n');
    write("app/App.tsx", 'import { StudioPage } from "@/features/studio";\nexport const App = () => StudioPage;\n');
    write("shared/lib.ts", "export const x = 1;\n");
    const allowed = checkFrontendGraph(collectFrontendFiles(syntheticRoot), syntheticRoot);
    if (allowed.violations.length > 0) {
      throw new Error(`self-test valid frontend graph failed: ${allowed.violations.join("; ")}`);
    }
    if (allowed.edgeCount !== 1) {
      throw new Error(`self-test expected exactly 1 declared public feature edge, got ${allowed.edgeCount}`);
    }
    const undeclared = checkFrontendGraph(collectFrontendFiles(syntheticRoot), syntheticRoot, new Set());
    if (!undeclared.violations.some((v) => v.includes("undeclared feature contract"))) {
      throw new Error(`self-test missing undeclared public edge violation: ${undeclared.violations.join("; ")}`);
    }

    write("features/studio/Bad.tsx", 'import { x } from "@/features/ide/ProjectIdePage";');
    write("components/BadShell.tsx", 'import { ProjectIdePage } from "@/features/ide/ProjectIdePage";');
    write("features/ide/domain/pure.ts", 'import { useState } from "react";');
    const rejected = checkFrontendGraph(collectFrontendFiles(syntheticRoot), syntheticRoot);
    for (const needle of ["deep-import", "through its public index", "pure domain"]) {
      if (!rejected.violations.some((v) => v.includes(needle))) {
        throw new Error(`self-test missing frontend violation containing ${needle}: ${rejected.violations.join("; ")}`);
      }
    }

    write("features/ide/Cycle.tsx", 'import { StudioPage } from "@/features/studio";\nexport const Cycle = () => StudioPage;\n');
    const cyc = checkFrontendGraph(
      collectFrontendFiles(syntheticRoot),
      syntheticRoot,
      new Set(["studio->ide", "ide->studio"]),
    );
    if (!cyc.violations.some((v) => v.includes("frontend feature cycle"))) {
      throw new Error(`self-test missing frontend cycle violation: ${cyc.violations.join("; ")}`);
    }

    const unresolvedRoot = path.join(tempDir, "unresolved", "src");
    fs.mkdirSync(path.join(unresolvedRoot, "features", "ide"), { recursive: true });
    fs.mkdirSync(path.join(unresolvedRoot, "components"), { recursive: true });
    fs.writeFileSync(path.join(unresolvedRoot, "features", "ide", "ProjectIdePage.tsx"), "export const x = 1;\n");
    fs.writeFileSync(
      path.join(unresolvedRoot, "components", "Shell.tsx"),
      'import { ProjectIdePage } from "@/features/ide";\nexport const Shell = () => ProjectIdePage;\n',
    );
    const unresolved = checkFrontendGraph(collectFrontendFiles(unresolvedRoot), unresolvedRoot);
    if (!unresolved.violations.some((v) => v.includes("unresolved internal import @/features/ide"))) {
      throw new Error(`self-test missing unresolved public entrypoint violation: ${unresolved.violations.join("; ")}`);
    }

    const backendAllowed = checkBackendGraph([
      { path: "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/execbroker", imports: ["github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"] },
      { path: "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles", imports: ["github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"] },
      { path: "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain", imports: [] },
    ]);
    if (backendAllowed.violations.length > 0) {
      throw new Error(`self-test valid backend graph failed: ${backendAllowed.violations.join("; ")}`);
    }
    const backendRejected = checkBackendGraph([
      { path: "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles", imports: ["github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"] },
      { path: "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store", imports: ["github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"] },
      { path: "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/github", imports: ["github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen"] },
    ]);
    if (backendRejected.violations.length < 3) {
      throw new Error(`self-test missing backend violations: ${backendRejected.violations.join("; ")}`);
    }
  } finally {
    try {
      fs.rmSync(tempDir, { recursive: true, force: true });
    } catch {
      // ignore cleanup
    }
  }
}

import * as fsModule from "node:fs";
function requireFs() {
  return fsModule;
}

const isMain =
  process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url);
if (isMain) {
  try {
    if (process.argv.includes("--self-test")) {
      selfTest();
      console.log("boundary checker self-test passed");
      process.exit(0);
    }
    const rootDir = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
    const backend = checkBackendGraph(collectGoPackages(path.join(rootDir, "backend")));
    const frontend = checkFrontendGraph(collectFrontendFiles(path.join(rootDir, "apps", "src")), path.join(rootDir, "apps", "src"));
    const violations = [...backend.violations, ...frontend.violations];
    if (violations.length > 0) {
      console.error("Boundary check failed:");
      for (const violation of violations) console.error(`  - ${violation}`);
      process.exit(1);
    }
    console.log(
      `Boundary check passed: ${backend.packageCount} Go packages, ${frontend.edgeCount} declared frontend feature edge(s), zero forbidden imports/cycles.`,
    );
  } catch (error) {
    console.error(`Boundary check error: ${error?.message ?? error}`);
    process.exit(1);
  }
}
