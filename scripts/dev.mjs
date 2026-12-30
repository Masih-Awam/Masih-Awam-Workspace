import { spawn, spawnSync } from "node:child_process";
import { existsSync, mkdirSync, rmSync, watch } from "node:fs";
import path from "node:path";
import process from "node:process";
import { fileURLToPath } from "node:url";
import { isBackendDevInput } from "./lib/backend-inputs.mjs";
import { goBuildInvocation, resolveViteBin, runSpawnSync } from "./lib/commands.mjs";
import { syncWebui } from "./sync-webui.mjs";

const rootDir = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const appsDir = path.join(rootDir, "apps");
const backendDir = path.join(rootDir, "backend");
const skillsDir = path.join(rootDir, "skills");
const exeSuffix = process.platform === "win32" ? ".exe" : "";
const args = new Set(process.argv.slice(2));
const webOnly = args.has("--web-only");
const backendOnly = args.has("--backend-only");

const devPort = Number(process.env.MAWAM_DEV_PORT || "5173");
const backendPort = Number(process.env.MAWAM_BACKEND_PORT || "3000");
const devHost = process.env.MAWAM_DEV_HOST || "localhost";
const issuerHost = devHost === "0.0.0.0" || devHost === "::" ? "localhost" : devHost;
const issuer = process.env.MAWAM_DEV_ISSUER || `http://${issuerHost}:${devPort}`;
const mawamHome = process.env.MAWAM_HOME || path.join(rootDir, ".mawam-data");

let stopping = false;
let backendChild = null;
let viteChild = null;
let backendBuildInFlight = false;
let backendRebuildQueued = false;
let backendRestartTimer = null;
let skillTimer = null;
let currentBackendBinary = "";
let initialSkillsSynced = false;
const watchers = [];

function log(message) {
  console.log(`[dev] ${message}`);
}

function stopChild(child) {
  if (!child || child.exitCode !== null || child.killed) return Promise.resolve();
  return new Promise((resolve) => {
    let settled = false;
    const finish = () => {
      if (settled) return;
      settled = true;
      resolve();
    };
    child.once("exit", finish);
    try {
      child.kill("SIGTERM");
    } catch {
      finish();
    }
    const timer = setTimeout(() => {
      if (child.exitCode === null) {
        try {
          child.kill("SIGKILL");
        } catch {
          // already gone
        }
      }
      finish();
    }, 1500);
    timer.unref?.();
  });
}

function cleanupBinary(file) {
  if (!file) return;
  try {
    rmSync(file, { force: true });
  } catch {
    // Windows may retain a just-exited executable briefly; ignored bin/ temp can be removed next run.
  }
}

function buildBackendToTemp() {
  const binDir = path.join(rootDir, "bin");
  const target = path.join(binDir, `mawam-dev-${process.pid}-${Date.now()}${exeSuffix}`);
  mkdirSync(binDir, { recursive: true });
  const go = goBuildInvocation({ backendDir, output: target, tags: ["mawam_dev"] });
  let result;
  try {
    result = runSpawnSync(go.command, go.args, {
      cwd: rootDir,
      stdio: "inherit",
      env: process.env,
    });
  } catch (error) {
    log(`backend build failed to start: ${error.message}`);
    cleanupBinary(target);
    return "";
  }
  if ((result.status ?? 1) !== 0) {
    cleanupBinary(target);
    return "";
  }
  return target;
}

async function startBackend() {
  if (webOnly) return;
  if (!initialSkillsSynced) {
    try {
      // Fresh checkouts may only have canonical skills/; sync embedded skills
      // before the first dev build (no production SPA build/copy required).
      syncWebui({ rootDir, spa: false, skills: true, quiet: true });
      initialSkillsSynced = true;
    } catch (error) {
      log(`initial skills sync failed: ${error?.message ?? error}`);
      return;
    }
  }
  const binary = buildBackendToTemp();
  if (!binary) {
    log("backend build failed; waiting for the next Go change");
    return;
  }
  if (stopping) {
    cleanupBinary(binary);
    return;
  }
  const oldChild = backendChild;
  const oldBinary = currentBackendBinary;
  backendChild = null;
  currentBackendBinary = "";
  if (oldChild) await stopChild(oldChild);
  cleanupBinary(oldBinary);
  const child = spawn(
    binary,
    ["serve", "--port", String(backendPort), "--bind", "127.0.0.1", "--issuer", issuer],
    {
      cwd: rootDir,
      stdio: "inherit",
      env: {
        ...process.env,
        PORT: String(backendPort),
        BIND_HOST: "127.0.0.1",
        ISSUER: issuer,
        MAWAM_HOME: mawamHome,
      },
    },
  );
  backendChild = child;
  currentBackendBinary = binary;
  log(`backend listening only on 127.0.0.1:${backendPort} (issuer ${issuer})`);
  child.on("exit", (code, signal) => {
    if (backendChild === child) {
      backendChild = null;
      cleanupBinary(binary);
    }
    if (!stopping && code !== 0 && signal !== "SIGTERM") {
      log(`backend exited (${signal ?? code}); edit Go sources to restart`);
    }
  });
}

function scheduleBackendRebuild(reason) {
  if (webOnly || stopping) return;
  log(`Go input changed (${reason}); scheduling rebuild`);
  clearTimeout(backendRestartTimer);
  backendRestartTimer = setTimeout(() => {
    void runBackendRebuild();
  }, 250);
}

async function runBackendRebuild() {
  if (backendBuildInFlight) {
    backendRebuildQueued = true;
    return;
  }
  backendBuildInFlight = true;
  try {
    await startBackend();
  } finally {
    backendBuildInFlight = false;
    if (backendRebuildQueued) {
      backendRebuildQueued = false;
      scheduleBackendRebuild("queued");
    }
  }
}

function startBackendWatcher() {
  if (webOnly) return;
  try {
    const watcher = watch(backendDir, { recursive: true }, (_event, filename) => {
      if (!filename) {
        scheduleBackendRebuild("unknown backend change");
        return;
      }
      if (isBackendDevInput(String(filename))) scheduleBackendRebuild(String(filename));
    });
    watcher.on("error", (error) => log(`backend watcher error: ${error.message}`));
    watchers.push(watcher);
  } catch (error) {
    log(`backend recursive watcher unavailable (${error.message}); use dev:web / dev:backend separately`);
  }
}

function startSkillsWatcher() {
  if (webOnly || !existsSync(skillsDir)) return;
  try {
    const watcher = watch(skillsDir, { recursive: true }, (_event, filename) => {
      if (stopping || !filename) return;
      clearTimeout(skillTimer);
      skillTimer = setTimeout(() => {
        const sync = spawnSync(
          process.execPath,
          [path.join(rootDir, "scripts", "sync-webui.mjs"), "--skills-only"],
          { cwd: rootDir, stdio: "inherit", env: process.env },
        );
        if ((sync.status ?? 1) === 0) scheduleBackendRebuild("skills sync");
      }, 150);
    });
    watcher.on("error", (error) => log(`skills watcher error: ${error.message}`));
    watchers.push(watcher);
  } catch (error) {
    log(`skills watcher unavailable: ${error.message}`);
  }
}

function startVite() {
  if (backendOnly) return;
  const viteBin = resolveViteBin(rootDir, appsDir);
  if (!viteBin) {
    log("Vite CLI not found in root or apps node_modules; run npm dependency install first");
    process.exitCode = 1;
    return;
  }
  const child = spawn(process.execPath, [viteBin], {
    cwd: appsDir,
    stdio: "inherit",
    env: {
      ...process.env,
      MAWAM_DEV_HOST: devHost,
      MAWAM_DEV_PORT: String(devPort),
      MAWAM_BACKEND_PORT: String(backendPort),
      MAWAM_BACKEND_URL: process.env.MAWAM_BACKEND_URL || `http://127.0.0.1:${backendPort}`,
    },
  });
  viteChild = child;
  child.on("exit", (code) => {
    if (!stopping) {
      log(`Vite exited with ${code ?? 0}; shutting down backend`);
      void shutdown(code ?? 0);
    }
  });
}

async function shutdown(code = 0) {
  if (stopping) return;
  stopping = true;
  clearTimeout(backendRestartTimer);
  clearTimeout(skillTimer);
  for (const watcher of watchers) {
    try {
      watcher.close();
    } catch {
      // ignore
    }
  }
  await Promise.all([stopChild(backendChild), stopChild(viteChild)]);
  cleanupBinary(currentBackendBinary);
  process.exit(code);
}

for (const signal of ["SIGINT", "SIGTERM", "SIGHUP"]) {
  process.on(signal, () => {
    void shutdown(0);
  });
}

startVite();
if (!webOnly) {
  await startBackend();
  startBackendWatcher();
  startSkillsWatcher();
}
