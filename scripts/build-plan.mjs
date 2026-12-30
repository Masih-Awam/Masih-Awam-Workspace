import { existsSync, readdirSync } from "node:fs";
import path from "node:path";
import process from "node:process";
import { fileURLToPath } from "node:url";

export const FRONTEND_FEATURE_DEPENDENTS = {
  ide: ["studio"],
  projects: [],
  auth: [],
  studio: [],
};

const FULL_FALLBACK = [
  "typecheck:app",
  "typecheck:test",
  "test:web",
  "build:web",
  "sync:webui",
  "test:backend",
  "build:backend",
];

function normalize(p) {
  return p.replaceAll("\\", "/").replace(/^\.\//, "");
}

function frontendAffectedFeatures(rel) {
  const match = /^apps\/src\/features\/([^/]+)\//.exec(rel);
  if (!match) return [];
  const rootFeature = match[1];
  const affected = [rootFeature];
  const queue = [rootFeature];
  while (queue.length > 0) {
    const current = queue.shift();
    for (const dependent of FRONTEND_FEATURE_DEPENDENTS[current] ?? []) {
      if (!affected.includes(dependent)) {
        affected.push(dependent);
        queue.push(dependent);
      }
    }
  }
  return affected.sort();
}

export function planForChanges(rawPaths) {
  const paths = rawPaths.map(normalize).filter(Boolean);
  const result = {
    changed: paths,
    stages: new Set(),
    frontendFeatures: new Set(),
    backendPackages: new Set(),
    fallback: false,
    notes: [],
  };
  if (paths.length === 0) {
    return { changed: [], stages: [], frontendFeatures: [], backendPackages: [], fallback: false, notes: ["no changes"] };
  }
  const fullFallback = (reason) => {
    result.fallback = true;
    result.notes.push(reason);
    for (const stage of FULL_FALLBACK) result.stages.add(stage);
  };
  for (const rel of paths) {
    if (
      rel === "package.json" ||
      rel === "package-lock.json" ||
      rel === "apps/package.json" ||
      rel === "apps/package-lock.json" ||
      rel === "apps/vite.config.ts" ||
      rel.startsWith("apps/tsconfig") ||
      rel === "backend/go.mod" ||
      rel === "backend/go.sum" ||
      rel === "scripts/sync-webui.mjs" ||
      rel === "scripts/build.mjs" ||
      rel === "scripts/dev.mjs" ||
      rel === "scripts/check-boundaries.mjs" ||
      rel === "scripts/check-max-lines.mjs"
    ) {
      fullFallback(`global/build configuration changed: ${rel}`);
      continue;
    }
    if (rel.startsWith("docs/") || rel === "README.md" || rel === "AGENTS.md" || rel === "CONTRIBUTING.md") {
      result.notes.push(`documentation only: ${rel}`);
      continue;
    }
    if (rel.startsWith("skills/")) {
      result.stages.add("sync:skills");
      result.stages.add("typecheck:app");
      result.stages.add("build:backend");
      continue;
    }
    if (rel.startsWith("backend/")) {
      if (rel.endsWith("_test.go") || rel.startsWith("backend/test/")) {
        result.stages.add("test:backend");
        continue;
      }
      if (rel.endsWith(".go") || rel === "backend/go.mod" || rel === "backend/go.sum") {
        result.stages.add("build:backend");
        result.stages.add("test:backend");
        const pkg = path.posix.dirname(rel).replace(/^backend\//, "./");
        if (pkg.startsWith("./internal/") || pkg.startsWith("./cmd/")) result.backendPackages.add(pkg);
        continue;
      }
      if (rel.startsWith("backend/internal/webui/dist/") || rel.startsWith("backend/internal/webui/skills/")) {
        result.stages.add("build:backend");
        continue;
      }
      result.notes.push(`backend auxiliary change: ${rel}`);
      result.stages.add("build:backend");
      continue;
    }
    if (rel.startsWith("web/")) {
      result.stages.add("build:web");
      continue;
    }
    if (rel.startsWith("apps/test/")) {
      result.stages.add("typecheck:test");
      result.stages.add("test:web");
      const match = /^apps\/test\/(?:features\/)?([^/]+)\//.exec(rel);
      if (match && FRONTEND_FEATURE_DEPENDENTS[match[1]]) {
        for (const feature of frontendAffectedFeatures(`apps/src/features/${match[1]}/x`)) {
          result.frontendFeatures.add(feature);
        }
      }
      continue;
    }
    if (rel.startsWith("apps/")) {
      if (rel.endsWith(".d.ts") || rel.startsWith("apps/src/vite-env")) {
        result.stages.add("typecheck:app");
        continue;
      }
      const features = frontendAffectedFeatures(rel);
      for (const feature of features) result.frontendFeatures.add(feature);
      if (/\.(test|spec)\.(ts|tsx)$/.test(rel)) {
        result.stages.add("typecheck:test");
        result.stages.add("test:web");
        continue;
      }
      result.stages.add("typecheck:app");
      result.stages.add("test:web");
      result.stages.add("build:web");
      continue;
    }
    if (rel.startsWith("scripts/") || rel.startsWith("cli/")) {
      result.stages.add("test:scripts");
      result.stages.add("typecheck:app");
      continue;
    }
    fullFallback(`unknown input path: ${rel}`);
  }
  return {
    changed: paths,
    stages: [...result.stages],
    frontendFeatures: [...result.frontendFeatures].sort(),
    backendPackages: [...result.backendPackages].sort(),
    fallback: result.fallback,
    notes: result.notes,
  };
}

const isMain = process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url);
if (isMain) {
  const paths = process.argv.slice(2);
  if (paths.length === 0) {
    console.error("Usage: node scripts/build-plan.mjs <changed-path> [...]");
    process.exit(2);
  }
  console.log(JSON.stringify(planForChanges(paths), null, 2));
}
