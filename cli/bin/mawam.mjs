#!/usr/bin/env node
import { spawnSync } from "node:child_process";
import { existsSync, mkdirSync, realpathSync } from "node:fs";
import os from "node:os";
import path from "node:path";
import process from "node:process";
import { fileURLToPath, pathToFileURL } from "node:url";

const VERSION = "0.1.0";
const PROJECT_NAME = "masih-awam-workspace";
const __filename = fileURLToPath(import.meta.url);
const __dirname = path.dirname(__filename);
export const BUNDLED_ASSETS_DIR = path.resolve(__dirname, "..", "assets");

export function managedStateDir() {
  return process.env.MAWAM_HOME ? path.resolve(process.env.MAWAM_HOME) : path.join(os.homedir(), ".masih-awam");
}

export function parseArgs(argv) {
  const args = [...argv];
  const flags = {
    help: false,
    version: false,
    withNexus: false,
    nexusUrl: "",
    build: false,
    explicitDir: false,
    dir: process.cwd(),
    bindHost: "",
    tail: "100",
  };
  const positional = [];
  for (let i = 0; i < args.length; i += 1) {
    const a = args[i];
    if (a === "-h" || a === "--help") flags.help = true;
    else if (a === "-v" || a === "--version") flags.version = true;
    else if (a === "--with-nexus") flags.withNexus = true;
    else if (a === "--nexus-url" && i + 1 < args.length) {
      flags.nexusUrl = args[i + 1].replace(/\/+$/, "");
      i += 1;
    } else if (a === "--build") flags.build = true;
    else if (a === "--dir" && i + 1 < args.length) {
      flags.dir = path.resolve(args[i + 1]);
      flags.explicitDir = true;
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

function resolveAssetsInDir(dir, withNexus) {
  const base = path.join(dir, "compose.yaml");
  if (!existsSync(base)) return [];
  const files = [base];
  if (withNexus) {
    const nexusOverlay = path.join(dir, "compose.nexus.yaml");
    if (existsSync(nexusOverlay)) files.push(nexusOverlay);
  }
  return files;
}

export function resolveDeployment(dir, withNexus, explicitDir = false, assetsDir = BUNDLED_ASSETS_DIR) {
  const localFiles = resolveAssetsInDir(dir, withNexus);
  if (explicitDir || localFiles.length > 0) {
    return { files: localFiles, source: "local", projectDir: dir };
  }
  const bundledFiles = resolveAssetsInDir(assetsDir, withNexus);
  return { files: bundledFiles, source: "bundled", projectDir: managedStateDir() };
}

export function composeFilesFor(dir, withNexus, explicitDir = false, assetsDir = BUNDLED_ASSETS_DIR) {
  return resolveDeployment(dir, withNexus, explicitDir, assetsDir).files;
}

export function buildComposeArgs(files, subArgs, projectDir = "") {
  const out = ["compose", "-p", PROJECT_NAME];
  if (projectDir) out.push("--project-directory", projectDir);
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

function studioBaseUrl() {
  return (process.env.MAWAM_STUDIO_URL ?? "http://127.0.0.1:8787").replace(/\/+$/, "");
}

function nexusBaseUrl(overrideUrl = "") {
  const raw = overrideUrl || process.env.NEXUS_URL || process.env.MAWAM_NEXUS_URL || "http://127.0.0.1:8790";
  return raw.replace(/\/+$/, "");
}

function hasExplicitNexus(flags) {
  return Boolean(flags.withNexus || flags.nexusUrl || process.env.NEXUS_URL || process.env.MAWAM_NEXUS_URL);
}

async function checkHealthz(url = `${studioBaseUrl()}/healthz`) {
  try {
    const res = await fetch(url, { signal: AbortSignal.timeout(2000) });
    return res.ok;
  } catch {
    return false;
  }
}

async function checkNexusReady(url = `${nexusBaseUrl()}/healthz/ready`) {
  try {
    const res = await fetch(url, { signal: AbortSignal.timeout(2500) });
    const body = await res.json().catch(() => null);
    return res.ok && body?.status === "ready";
  } catch {
    return false;
  }
}

async function waitForReady(url = `${studioBaseUrl()}/healthz`, timeoutMs = 45000) {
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
  doctor      Verify Docker, Compose v2, Node.js, and live Studio readiness
  logs [svc]  Tail container logs (optional service: app, sandbox)
  update      Pull release images and restart preserving volumes (use --build for local source)
  recover     Reconcile containers non-destructively (never -v) and wait for readiness

Options:
  --dir <path>       Workspace directory containing compose.yaml (default: cwd or bundled deployment)
  --nexus-url <url>  Connect to a Cloud Nexus URL (1-way PKCE, no client secret or overlay needed)
  --with-nexus       Include compose.nexus.yaml overlay for local Docker Nexus on the same host
  --bind-host <ip>   Override APP_BIND_HOST (e.g. 0.0.0.0)
  --build            Rebuild from local sources during update (only when using local compose)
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
  const deployment = resolveDeployment(flags.dir, flags.withNexus, flags.explicitDir);

  if (command === "doctor") {
    const nodeMajor = Number(process.versions.node.split(".")[0]);
    const nodeSupported = nodeMajor >= 20;
    const studioUrl = studioBaseUrl();
    const checkNexus = hasExplicitNexus(flags);
    const nexusUrl = nexusBaseUrl(flags.nexusUrl);
    const studioLive = await checkHealthz(`${studioUrl}/healthz`);
    const nexusReachable = checkNexus ? await checkNexusReady(`${nexusUrl}/healthz/ready`) : null;
    const composeFound = deployment.files.length > 0;
    const report = {
      cliVersion: VERSION,
      platform: `${process.platform}/${process.arch}`,
      prerequisites: {
        node: process.versions.node,
        nodeSupported,
        ...probe,
      },
      deployment: {
        composeSource: deployment.source,
        composeFound,
        stateDir: deployment.projectDir,
        studioUrl,
        studioLive,
      },
      nexus: {
        checked: checkNexus,
        nexusUrl: checkNexus ? nexusUrl : null,
        reachable: nexusReachable,
      },
    };
    console.log(JSON.stringify(report, null, 2));
    const ok =
      probe.dockerOk &&
      probe.composeOk &&
      nodeSupported &&
      composeFound &&
      studioLive &&
      (!checkNexus || nexusReachable === true);
    return ok ? 0 : 1;
  }

  if (!probe.dockerOk || !probe.composeOk) {
    console.error("Error: Docker Engine and Docker Compose v2 are required. Run `mawam doctor` for diagnostics.");
    return 1;
  }
  if (deployment.files.length === 0) {
    console.error(`Error: compose.yaml not found in ${flags.dir}. Pass --dir <workspace-path> or omit --dir to use bundled assets.`);
    return 1;
  }
  if (deployment.source === "bundled") {
    mkdirSync(deployment.projectDir, { recursive: true });
  }

  const env = {
    ...(flags.bindHost ? { APP_BIND_HOST: flags.bindHost } : {}),
    ...(flags.nexusUrl ? { NEXUS_URL: flags.nexusUrl } : {}),
  };
  const studioUrl = studioBaseUrl();
  const checkNexus = hasExplicitNexus(flags);

  switch (command) {
    case "start":
    case "recover": {
      const args =
        command === "recover" || deployment.source === "bundled"
          ? ["up", "-d", "--no-build", "--wait"]
          : ["up", "-d", "--wait"];
      const code = runDocker(buildComposeArgs(deployment.files, args, deployment.projectDir), deployment.projectDir, env);
      if (code !== 0) return code;
      const ok = await waitForReady(`${studioUrl}/healthz`);
      const nexusOk = !checkNexus || (await checkNexusReady(`${nexusBaseUrl(flags.nexusUrl)}/healthz/ready`));
      console.log(
        ok && nexusOk
          ? `Workspace Studio is ready at ${studioUrl}`
          : "Services started; health check still warming up or Nexus readiness degraded.",
      );
      return ok && nexusOk ? 0 : 1;
    }
    case "stop":
      // Never pass -v so persistent SQLite/project/toolchain volumes are preserved.
      return runDocker(buildComposeArgs(deployment.files, ["stop"], deployment.projectDir), deployment.projectDir, env);
    case "restart":
      return runDocker(buildComposeArgs(deployment.files, ["restart"], deployment.projectDir), deployment.projectDir, env);
    case "status": {
      const code = runDocker(buildComposeArgs(deployment.files, ["ps"], deployment.projectDir), deployment.projectDir, env);
      const ok = await checkHealthz(`${studioUrl}/healthz`);
      console.log(`Studio /healthz: ${ok ? "ready (200)" : "unreachable"}`);
      return code === 0 && ok ? 0 : 1;
    }
    case "logs": {
      const args = ["logs", "--tail", flags.tail];
      if (target) args.push(target);
      return runDocker(buildComposeArgs(deployment.files, args, deployment.projectDir), deployment.projectDir, env);
    }
    case "update": {
      if (flags.build) {
        const buildCode = runDocker(
          buildComposeArgs(deployment.files, ["up", "-d", "--build"], deployment.projectDir),
          deployment.projectDir,
          env,
        );
        if (buildCode !== 0) return buildCode;
      } else {
        const pullCode = runDocker(buildComposeArgs(deployment.files, ["pull"], deployment.projectDir), deployment.projectDir, env);
        if (pullCode !== 0) return pullCode;
        const upCode = runDocker(
          buildComposeArgs(deployment.files, ["up", "-d", "--no-build"], deployment.projectDir),
          deployment.projectDir,
          env,
        );
        if (upCode !== 0) return upCode;
      }
      const ok = await waitForReady(`${studioUrl}/healthz`);
      console.log(ok ? `Workspace updated and ready at ${studioUrl}` : "Workspace updated; health check warming up.");
      return ok ? 0 : 1;
    }
    default:
      console.error(`Unknown command: ${command}\n`);
      console.log(usageText());
      return 1;
  }
}

function isMainEntrypoint() {
  if (!process.argv[1]) return false;
  try {
    return realpathSync(fileURLToPath(import.meta.url)) === realpathSync(path.resolve(process.argv[1]));
  } catch {
    return import.meta.url === pathToFileURL(path.resolve(process.argv[1])).href;
  }
}

if (isMainEntrypoint()) {
  const exitCode = await main();
  process.exitCode = exitCode;
}
