#!/usr/bin/env node
import { spawnSync } from "node:child_process";
import { existsSync } from "node:fs";
import path from "node:path";
import process from "node:process";
import { fileURLToPath, pathToFileURL } from "node:url";

const VERSION = "0.1.0";

export function parseArgs(argv) {
  const args = [...argv];
  const flags = { help: false, version: false, withNexus: false, dir: process.cwd(), bindHost: "", tail: "100" };
  const positional = [];
  for (let i = 0; i < args.length; i += 1) {
    const a = args[i];
    if (a === "-h" || a === "--help") flags.help = true;
    else if (a === "-v" || a === "--version") flags.version = true;
    else if (a === "--with-nexus") flags.withNexus = true;
    else if (a === "--dir" && i + 1 < args.length) {
      flags.dir = path.resolve(args[i + 1]);
      i += 1;
    } else if (a === "--bind-host" && i + 1 < args.length) {
      flags.bindHost = args[i + 1];
      i += 1;
    } else if (a === "--tail" && i + 1 < args.length) {
      flags.tail = args[i + 1];
      i += 1;
    } else if (!a.startsWith("-")) {
      positional.push(a);
    }
  }
  return { command: positional[0] ?? "help", target: positional[1], flags };
}

export function composeFilesFor(dir, withNexus) {
  const base = path.join(dir, "compose.yaml");
  const files = existsSync(base) ? [base] : [];
  if (withNexus) {
    const nexusOverlay = path.join(dir, "compose.nexus.yaml");
    if (existsSync(nexusOverlay)) files.push(nexusOverlay);
  }
  return files;
}

export function buildComposeArgs(files, subArgs) {
  const out = ["compose"];
  for (const f of files) out.push("-f", f);
  return [...out, ...subArgs];
}

function runDocker(args, cwd, envOverrides = {}) {
  const res = spawnSync("docker", args, {
    cwd,
    stdio: "inherit",
    env: { ...process.env, ...envOverrides },
  });
  return res.status ?? 1;
}

function probeDocker() {
  const info = spawnSync("docker", ["info", "--format", "{{.ServerVersion}}"], { encoding: "utf8" });
  const compose = spawnSync("docker", ["compose", "version", "--short"], { encoding: "utf8" });
  return {
    dockerOk: info.status === 0,
    dockerVersion: (info.stdout ?? "").trim(),
    composeOk: compose.status === 0,
    composeVersion: (compose.stdout ?? "").trim(),
  };
}

async function checkHealthz(url = "http://127.0.0.1:8787/healthz") {
  try {
    const res = await fetch(url, { signal: AbortSignal.timeout(2000) });
    return res.ok;
  } catch {
    return false;
  }
}

async function waitForReady(url = "http://127.0.0.1:8787/healthz", timeoutMs = 45000) {
  const deadline = Date.now() + timeoutMs;
  while (Date.now() < deadline) {
    if (await checkHealthz(url)) return true;
    await new Promise((r) => setTimeout(r, 1000));
  }
  return false;
}

export function usageText() {
  return `mawam v${VERSION} — Masih Awam Workspace CLI

Usage: mawam <command> [options]

Commands:
  start       Start Workspace services (preserves existing data volumes)
  stop        Stop Workspace services without removing volumes
  restart     Restart Workspace services
  status      Show container status and Studio health
  doctor      Verify Docker, Compose v2, Node.js, and Studio readiness
  logs [svc]  Tail container logs (optional service: app, sandbox, runner)
  update      Rebuild/pull images and restart preserving volumes

Options:
  --dir <path>       Workspace directory containing compose.yaml (default: cwd)
  --with-nexus       Include compose.nexus.yaml overlay when present
  --bind-host <ip>   Override APP_BIND_HOST (e.g. 0.0.0.0)
  -v, --version      Print version
  -h, --help         Show this help
`;
}

export async function main(argv = process.argv.slice(2)) {
  const { command, target, flags } = parseArgs(argv);
  if (flags.version) {
    console.log(VERSION);
    return 0;
  }
  if (flags.help || command === "help") {
    console.log(usageText());
    return 0;
  }

  const probe = probeDocker();
  if (command === "doctor") {
    const nodeMajor = Number(process.versions.node.split(".")[0]);
    const studioUp = await checkHealthz();
    console.log(JSON.stringify({
      cliVersion: VERSION,
      platform: `${process.platform}/${process.arch}`,
      node: process.versions.node,
      nodeSupported: nodeMajor >= 20,
      ...probe,
      composeFound: composeFilesFor(flags.dir, flags.withNexus).length > 0,
      studioHealthy: studioUp,
    }, null, 2));
    return probe.dockerOk && probe.composeOk && nodeMajor >= 20 ? 0 : 1;
  }

  if (!probe.dockerOk || !probe.composeOk) {
    console.error("Error: Docker Engine and Docker Compose v2 are required. Run `mawam doctor` for diagnostics.");
    return 1;
  }
  const files = composeFilesFor(flags.dir, flags.withNexus);
  if (files.length === 0) {
    console.error(`Error: compose.yaml not found in ${flags.dir}. Pass --dir <workspace-path>.`);
    return 1;
  }
  const env = flags.bindHost ? { APP_BIND_HOST: flags.bindHost } : {};

  switch (command) {
    case "start": {
      const code = runDocker(buildComposeArgs(files, ["up", "-d"]), flags.dir, env);
      if (code !== 0) return code;
      const ok = await waitForReady();
      console.log(ok ? "Workspace Studio is ready at http://localhost:8787" : "Services started; Studio health check still warming up.");
      return ok ? 0 : 1;
    }
    case "stop":
      // Never pass -v so persistent SQLite/project/toolchain volumes are preserved.
      return runDocker(buildComposeArgs(files, ["stop"]), flags.dir, env);
    case "restart":
      return runDocker(buildComposeArgs(files, ["restart"]), flags.dir, env);
    case "status": {
      const code = runDocker(buildComposeArgs(files, ["ps"]), flags.dir, env);
      const ok = await checkHealthz();
      console.log(`Studio /healthz: ${ok ? "ready (200)" : "unreachable"}`);
      return code;
    }
    case "logs": {
      const args = ["logs", "--tail", flags.tail];
      if (target) args.push(target);
      return runDocker(buildComposeArgs(files, args), flags.dir, env);
    }
    case "update": {
      const code = runDocker(buildComposeArgs(files, ["up", "-d", "--build"]), flags.dir, env);
      if (code !== 0) return code;
      const ok = await waitForReady();
      console.log(ok ? "Workspace updated and ready at http://localhost:8787" : "Workspace updated; health check warming up.");
      return ok ? 0 : 1;
    }
    default:
      console.error(`Unknown command: ${command}\n`);
      console.log(usageText());
      return 1;
  }
}

if (process.argv[1] && import.meta.url === pathToFileURL(path.resolve(process.argv[1])).href) {
  const exitCode = await main();
  process.exitCode = exitCode;
}
