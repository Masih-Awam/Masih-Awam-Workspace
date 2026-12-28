#!/usr/bin/env node
// Launches a desktop package under a real (or virtual X11) display, verifies the
// actual Studio UI is served by the bundled runtime on the loopback origin, and
// checks that clean shutdown stops a daemon owned by the desktop app.
import { spawn, spawnSync } from "node:child_process";
import { existsSync, mkdtempSync, readFileSync, rmSync, mkdirSync, writeFileSync, chmodSync } from "node:fs";
import net from "node:net";
import os from "node:os";
import path from "node:path";
import process from "node:process";
import { fileURLToPath } from "node:url";

function parseArgs(argv) {
  const args = {};
  for (let i = 0; i < argv.length; i += 1) {
    const key = argv[i];
    if (!key.startsWith("--")) throw new Error(`unexpected argument: ${key}`);
    if (key === "--allow-headless-skip" || key === "--capability-only") {
      args[key.slice(2)] = true;
      continue;
    }
    const value = argv[i + 1];
    if (value === undefined || value.startsWith("--")) throw new Error(`missing value for ${key}`);
    args[key.slice(2)] = value;
    i += 1;
  }
  return args;
}

function freePort() {
  return new Promise((resolve, reject) => {
    const server = net.createServer();
    server.on("error", reject);
    server.listen(0, "127.0.0.1", () => {
      const address = server.address();
      const port = typeof address === "object" && address ? address.port : null;
      server.close(() => (port ? resolve(port) : reject(new Error("no free port"))));
    });
  });
}

const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

function commandExists(name) {
  return spawnSync(process.platform === "win32" ? "where" : "which", [name], { stdio: "ignore" }).status === 0;
}

async function waitFor(predicate, timeoutMs, label) {
  const deadline = Date.now() + timeoutMs;
  let lastError = null;
  while (Date.now() < deadline) {
    try {
      const value = await predicate();
      if (value) return value;
    } catch (error) {
      lastError = error;
    }
    await sleep(250);
  }
  throw new Error(`timed out waiting for ${label}${lastError ? `: ${lastError.message}` : ""}`);
}

function interactiveCheck(platform) {
  if (platform === "linux") {
    if (!process.env.DISPLAY) return { interactive: false, reason: "DISPLAY is not set (run under xvfb-run on headless hosts)" };
    return { interactive: true };
  }
  if (platform === "darwin") {
    const res = spawnSync("launchctl", ["managername"], { encoding: "utf8" });
    const manager = (res.stdout ?? "").trim();
    if (manager !== "Aqua") return { interactive: false, reason: `macOS session is ${manager || "unavailable"}, not an Aqua GUI session` };
    return { interactive: true };
  }
  if (platform === "windows") {
    const session = process.env.SESSIONNAME || "";
    if (!session) return { interactive: false, reason: "SESSIONNAME is unavailable; hosted Windows runner has no verified interactive desktop" };
    return { interactive: true };
  }
  return { interactive: false, reason: `unsupported platform ${platform}` };
}

async function runDesktopSmoke({ platform, artifact, version, revision, args, allowHeadlessSkip, screenshot }) {
  const gui = interactiveCheck(platform);
  if (!gui.interactive) {
    if (allowHeadlessSkip) {
      return { ok: true, skipped: true, reason: gui.reason, platform };
    }
    throw new Error(gui.reason);
  }
  const temp = mkdtempSync(path.join(os.tmpdir(), "mawam-native-smoke-"));
  const home = path.join(temp, "home");
  mkdirSync(path.join(home, "data"), { recursive: true });
  mkdirSync(path.join(home, "state"), { recursive: true });
  const port = await freePort();
  const baseURL = `http://127.0.0.1:${port}`;
  const env = {
    ...process.env,
    MAWAM_HOME: home,
    MAWAM_DESKTOP_BIN: artifact,
    ADMIN_EMAIL: "smoke@example.com",
    ADMIN_PASSWORD: "DesktopSmoke!2026",
    APPIMAGE_EXTRACT_AND_RUN: "1",
  };
  let externalBrowserLog = null;
  if (platform === "linux") {
    const fakeBin = path.join(temp, "bin");
    mkdirSync(fakeBin, { recursive: true });
    externalBrowserLog = path.join(temp, "xdg-open.log");
    const opener = path.join(fakeBin, "xdg-open");
    writeFileSync(opener, `#!/bin/sh\nprintf '%s\\n' "$1" >> "${externalBrowserLog}"\n`, { mode: 0o755 });
    chmodSync(opener, 0o755);
    env.PATH = `${fakeBin}:${process.env.PATH ?? ""}`;
  }
  let child = null;
  let output = "";
  try {
    const launchArgs = [...(args ? args.split(" ").filter(Boolean) : []), "--port", String(port), "--issuer", `http://localhost:${port}`];
    child = spawn(artifact, launchArgs, {
      env,
      cwd: temp,
      stdio: ["ignore", "pipe", "pipe"],
      detached: platform !== "win32",
    });
    child.stdout?.on("data", (chunk) => (output += chunk));
    child.stderr?.on("data", (chunk) => (output += chunk));
    const instanceFile = path.join(home, "state", "mawam.instance.json");
    const instance = await waitFor(
      async () => {
        if (child.exitCode !== null) throw new Error(`desktop exited early with code ${child.exitCode}\n${output.slice(-2000)}`);
        if (!existsSync(instanceFile)) return null;
        try {
          const parsed = JSON.parse(readFileSync(instanceFile, "utf8"));
          return parsed.pid > 0 ? parsed : null;
        } catch {
          return null;
        }
      },
      45000,
      "desktop runtime instance metadata",
    );
    if (version && instance.version !== version) throw new Error(`runtime version ${instance.version} != ${version}`);
    if (revision && instance.revision !== revision) throw new Error(`runtime revision ${instance.revision} != ${revision}`);
    if (instance.issuer !== `http://localhost:${port}`) throw new Error(`runtime issuer ${instance.issuer} != expected loopback origin`);
    await waitFor(async () => {
      const res = await fetch(`${baseURL}/healthz`, { signal: AbortSignal.timeout(2000) });
      return res.ok;
    }, 30000, "Workspace health endpoint");
    const health = await fetch(`${baseURL}/healthz`);
    if (version && health.headers.get("x-source-version") !== version) {
      throw new Error(`healthz X-Source-Version=${health.headers.get("x-source-version")} != ${version}`);
    }
    if (revision && health.headers.get("x-source-revision") !== revision) {
      throw new Error(`healthz X-Source-Revision=${health.headers.get("x-source-revision")} != ${revision}`);
    }
    const index = await fetch(`${baseURL}/`, { signal: AbortSignal.timeout(5000) });
    const html = await index.text();
    if (!index.ok || !html.includes("Masih Awam Workspace") || !html.includes('id="root"')) {
      throw new Error("embedded Studio SPA did not answer on the loopback origin");
    }
    const scriptMatch = /src="(\/assets\/[^"]+\.js)"/.exec(html);
    if (!scriptMatch) throw new Error("embedded Studio SPA has no hashed JS bundle");
    const asset = await fetch(`${baseURL}${scriptMatch[1]}`, { signal: AbortSignal.timeout(5000) });
    if (!asset.ok) throw new Error(`embedded JS asset returned HTTP ${asset.status}`);

    if (externalBrowserLog) {
      await waitFor(
        () => existsSync(externalBrowserLog) && readFileSync(externalBrowserLog, "utf8").includes(`http://localhost:${port}/api/v1/auth/desktop/authorize?tx=`),
        12000,
        "desktop bridge external-browser Nexus sign-in handoff",
      );
    }

    // Give WebKit a moment to complete first paint before capturing evidence.
    await sleep(2500);
    let screenshotCaptured = false;
    if (screenshot && platform === "linux" && commandExists("import")) {
      const shot = spawnSync("import", ["-window", "root", screenshot], { encoding: "utf8", timeout: 15000 });
      screenshotCaptured = shot.status === 0 && existsSync(screenshot);
    }
    let windowName = null;
    if (platform === "linux" && commandExists("xdotool")) {
      const res = spawnSync("xdotool", ["search", "--name", "Masih Awam Workspace"], { encoding: "utf8" });
      const ids = (res.stdout ?? "").trim().split(/\s+/).filter(Boolean);
      windowName = ids.length > 0 ? `x11-window:${ids[0]}` : null;
      if (!windowName) throw new Error("no visible native window titled 'Masih Awam Workspace' found in X11");
    }

    // Graceful close of the desktop app must stop the daemon it owns.
    if (platform === "linux" || platform === "darwin") {
      try {
        process.kill(-child.pid, "SIGTERM");
      } catch {
        child.kill("SIGTERM");
      }
    } else {
      spawnSync("taskkill", ["/PID", String(child.pid), "/T", "/F"], { stdio: "ignore" });
    }
    await waitFor(() => !existsSync(instanceFile), 20000, "owned daemon metadata cleanup");
    if (platform === "linux" || platform === "darwin") {
      await waitFor(() => {
        try {
          process.kill(-child.pid, 0);
          return false;
        } catch {
          return true;
        }
      }, 15000, "desktop process group shutdown");
    } else {
      await waitFor(() => child.exitCode !== null, 15000, "desktop shutdown");
    }
    let daemonAlive = false;
    try {
      process.kill(instance.pid, 0);
      daemonAlive = true;
    } catch {
      daemonAlive = false;
    }
    if (daemonAlive) throw new Error(`desktop shutdown left owned daemon pid ${instance.pid} running`);
    return {
      ok: true,
      platform,
      version: instance.version,
      revision: instance.revision,
      origin: instance.issuer,
      owner: instance.owner,
      studioServed: true,
      nativeWindow: windowName,
      screenshotCaptured,
      gracefulCleanup: true,
      externalBrowserHandoff: Boolean(externalBrowserLog),
    };
  } finally {
    if (child && child.exitCode === null) {
      try { child.kill("SIGKILL"); } catch { /* ignore */ }
    }
    try {
      if (child?.pid && platform !== "win32") {
        try { process.kill(-child.pid, "SIGKILL"); } catch { /* ignore */ }
      }
    } catch { /* ignore */ }
    rmSync(temp, { recursive: true, force: true });
  }
}

async function main() {
  const args = parseArgs(process.argv.slice(2));
  const platform = args.platform ?? (process.platform === "win32" ? "windows" : process.platform);
  if (!args.artifact) throw new Error("--artifact is required");
  const artifact = path.resolve(args.artifact);
  if (!existsSync(artifact)) throw new Error(`artifact not found: ${artifact}`);
  if (args["capability-only"]) {
    const capability = interactiveCheck(platform);
    process.stdout.write(`${JSON.stringify({ ok: true, platform, capabilityOnly: true, interactive: capability.interactive, reason: capability.reason ?? null, artifact })}\n`);
    return;
  }
  const result = await runDesktopSmoke({
    platform,
    artifact,
    version: args.version,
    revision: args.revision,
    args: args.args,
    allowHeadlessSkip: Boolean(args["allow-headless-skip"]),
    screenshot: args.screenshot,
  });
  process.stdout.write(`${JSON.stringify(result)}\n`);
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  main().catch((error) => {
    console.error(`native-smoke: ${error instanceof Error ? error.message : String(error)}`);
    process.exit(1);
  });
}
