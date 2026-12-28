#!/usr/bin/env node
// Manual/on-demand diagnostic coverage script (never a default, final, or release prerequisite).
// Scope: Go `backend/internal/...` (excluding `webui`), CLI `cli/test/cli.test.mjs`,
// and Frontend `apps/` Vitest aggregate summary (statements, branches, functions, lines).
// By default (Section 7), exits 0 whenever tests pass and prints diagnostic percentages;
// pass `--min-coverage=<pct>` explicitly if you want to assert a diagnostic threshold.
import { spawnSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";
import process from "node:process";

const rawArgs = process.argv.slice(2);
const minArg = rawArgs.find((a) => a.startsWith("--min-coverage="));
const THRESHOLD = minArg ? Number.parseFloat(minArg.split("=")[1]) : 0.0;
const enforceThreshold = Number.isFinite(THRESHOLD) && THRESHOLD > 0;
const args = new Set(rawArgs);
const onlyGo = args.has("--go-only");
const onlyCLI = args.has("--cli-only");
const onlyFrontend = args.has("--frontend-only");
const runAll = !onlyGo && !onlyCLI && !onlyFrontend;

const rootDir = path.resolve(import.meta.dirname, "..");
const failures = [];

function run(cmd, cmdArgs, cwd) {
  const res = spawnSync(cmd, cmdArgs, { cwd, encoding: "utf8", maxBuffer: 64 * 1024 * 1024 });
  return {
    status: res.status ?? 1,
    stdout: res.stdout ?? "",
    stderr: res.stderr ?? "",
  };
}

if (runAll || onlyGo) {
  console.log("=== Go Package Coverage (diagnostic; optional threshold) ===");
  const listRes = run("go", ["list", "./internal/..."], path.join(rootDir, "backend"));
  if (listRes.status !== 0) {
    console.error(listRes.stderr);
    failures.push("go list ./internal/... failed");
  } else {
    const pkgs = listRes.stdout
      .split(/\r?\n/)
      .map((s) => s.trim())
      .filter(Boolean)
      .filter((p) => !p.endsWith("/webui") && !p.includes("/webui/"));
    const testRes = run("go", ["test", "-cover", ...pkgs], path.join(rootDir, "backend"));
    const combined = `${testRes.stdout}\n${testRes.stderr}`;
    if (testRes.status !== 0) {
      console.error(combined);
      failures.push("go test -cover ./internal/... failed");
    }
    const covRe = /^(ok|\?)\s+(\S+)\s+.*?(?:coverage:\s+([\d.]+)%\s+of statements|\[no test files\])/gm;
    const seen = new Map();
    for (const m of combined.matchAll(covRe)) {
      const pkg = m[2];
      const pct = m[3] ? Number.parseFloat(m[3]) : 0.0;
      seen.set(pkg, pct);
    }
    for (const pkg of pkgs) {
      const pct = seen.get(pkg) ?? 0.0;
      const short = pkg.replace("github.com/Masih-Awam/Masih-Awam-Workspace/backend/", "");
      const ok = !enforceThreshold || pct > THRESHOLD;
      console.log(`  ${ok ? "INFO" : "FAIL"} ${short}: ${pct.toFixed(1)}%`);
      if (!ok) {
        failures.push(`Go ${short}: ${pct.toFixed(1)}% <= ${THRESHOLD.toFixed(1)}%`);
      }
    }
  }
}

if (runAll || onlyCLI) {
  console.log("=== CLI Coverage (diagnostic; optional threshold) ===");
  const cliRes = run(
    process.execPath,
    ["--test", "--experimental-test-coverage", "cli/test/cli.test.mjs"],
    rootDir,
  );
  const combined = `${cliRes.stdout}\n${cliRes.stderr}`;
  if (cliRes.status !== 0) {
    console.error(combined);
    failures.push("cli tests failed");
  }
  const allMatch = combined.match(/all files\s*\|\s*([\d.]+)\s*\|\s*([\d.]+)\s*\|\s*([\d.]+)/i);
  if (!allMatch) {
    failures.push("unable to parse CLI coverage summary");
  } else {
    const [, linePct, branchPct, funcPct] = allMatch.map(Number.parseFloat);
    for (const [label, pct] of [
      ["line", linePct],
      ["branch", branchPct],
      ["funcs", funcPct],
    ]) {
      const ok = !enforceThreshold || pct > THRESHOLD;
      console.log(`  ${ok ? "INFO" : "FAIL"} cli ${label}: ${pct.toFixed(2)}%`);
      if (!ok) {
        failures.push(`CLI ${label}: ${pct.toFixed(2)}% <= ${THRESHOLD.toFixed(1)}%`);
      }
    }
  }
}

if (runAll || onlyFrontend) {
  console.log("=== Frontend Coverage (diagnostic; optional threshold) ===");
  const appsDir = path.join(rootDir, "apps");
  const vitestRes = run(
    process.execPath,
    [
      "./node_modules/vitest/vitest.mjs",
      "run",
      "--coverage",
      "--coverage.reporter=json-summary",
      "--fileParallelism=false",
    ],
    appsDir,
  );
  if (vitestRes.status !== 0) {
    console.error(vitestRes.stdout, vitestRes.stderr);
    failures.push("vitest run --coverage failed");
  }
  const summaryPath = path.join(appsDir, "coverage", "coverage-summary.json");
  if (!fs.existsSync(summaryPath)) {
    failures.push("missing apps/coverage/coverage-summary.json");
  } else {
    const summary = JSON.parse(fs.readFileSync(summaryPath, "utf8"));
    const total = summary.total ?? {};
    for (const metric of ["statements", "branches", "functions", "lines"]) {
      const pct = Number(total[metric]?.pct ?? 0);
      const ok = !enforceThreshold || pct > THRESHOLD;
      console.log(`  ${ok ? "INFO" : "FAIL"} frontend ${metric}: ${pct.toFixed(2)}%`);
      if (!ok) {
        failures.push(`Frontend ${metric}: ${pct.toFixed(2)}% <= ${THRESHOLD.toFixed(1)}%`);
      }
    }
  }
}

if (failures.length > 0) {
  console.error(`\nCoverage gate FAILED (${failures.length} violations):`);
  for (const f of failures) console.error(`  - ${f}`);
  process.exit(1);
}
console.log(enforceThreshold ? `\nCoverage diagnostic threshold PASSED: all scopes strictly > ${THRESHOLD.toFixed(1)}%.` : "\nCoverage diagnostic complete (no threshold enforced).");
