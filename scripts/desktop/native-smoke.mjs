#!/usr/bin/env node
// Launches a packaged native desktop app under a real (or virtual X11) display,
// verifies the embedded Studio SPA, proves a real native window and graceful
// shutdown, then runs a fixture through the same native WebView to verify native
// navigation/popup policy, bridge isolation, preview-frame isolation, and
// download/file-input surface readiness.
import { spawn, spawnSync } from "node:child_process";
import { chmodSync, existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, statSync, writeFileSync } from "node:fs";
import http from "node:http";
import net from "node:net";
import os from "node:os";
import path from "node:path";
import process from "node:process";
import { fileURLToPath } from "node:url";
import { verifyInstalledWindowsSandboxSetup } from "./windows-sandbox-smoke.mjs";

function parseArgs(argv) {
  const args = {};
  for (let i = 0; i < argv.length; i += 1) {
    const key = argv[i];
    if (!key.startsWith("--")) throw new Error(`unexpected argument: ${key}`);
    if (key === "--allow-headless-skip" || key === "--capability-only" || key === "--verify-windows-sandbox-setup") {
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

function run(command, args, options = {}) {
  const result = spawnSync(command, args, {
    cwd: options.cwd,
    env: { ...process.env, ...(options.env ?? {}) },
    encoding: "utf8",
    timeout: options.timeout ?? 180000,
    maxBuffer: 32 * 1024 * 1024,
  });
  if (result.error) throw new Error(`${command} failed to start: ${result.error.message}`);
  if (result.status !== 0 && !options.allowFailure) {
    throw new Error(`${command} ${args.join(" ")} exited ${result.status}\n${(result.stdout ?? "") + (result.stderr ?? "")}`.trim());
  }
  return { status: result.status ?? 1, stdout: result.stdout ?? "", stderr: result.stderr ?? "" };
}

function assert(condition, message) {
  if (!condition) throw new Error(message);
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
    const res = spawnSync("powershell.exe", ["-NoProfile", "-NonInteractive", "-Command", "(Get-Process -Id $PID).SessionId"], { encoding: "utf8" });
    const sessionName = process.env.SESSIONNAME || "";
    const sessionId = Number((res.stdout ?? "").trim());
    if (res.status !== 0 || !Number.isInteger(sessionId) || sessionId <= 0) {
      return { interactive: false, reason: "Windows desktop/session probe found no interactive desktop session" };
    }
    if (sessionName.toLowerCase().startsWith("services")) return { interactive: false, reason: `Windows session is ${sessionName}, not an interactive desktop` };
    return { interactive: true };
  }
  return { interactive: false, reason: `unsupported platform ${platform}` };
}

function setPath(env, prefix) {
  const key = Object.keys(env).find((name) => name.toLowerCase() === "path") ?? "PATH";
  env[key] = `${prefix}${path.delimiter}${env[key] ?? ""}`;
}

function setupFakeBrowser(platform, temp) {
  const bin = path.join(temp, "browser-bin");
  mkdirSync(bin, { recursive: true });
  const log = path.join(temp, "browser-open.log");
  if (platform === "linux") {
    const file = path.join(bin, "xdg-open");
    writeFileSync(file, `#!/bin/sh\nprintf '%s\\n' "$1" >> "${log}"\n`, { mode: 0o755 });
    chmodSync(file, 0o755);
  } else if (platform === "darwin") {
    const file = path.join(bin, "open");
    writeFileSync(file, `#!/bin/sh\nprintf '%s\\n' "$*" >> "${log}"\n`, { mode: 0o755 });
    chmodSync(file, 0o755);
  } else if (platform === "windows") {
    const file = path.join(bin, "rundll32.cmd");
    writeFileSync(file, `@echo %*>>"${log}"\r\n`);
  }
  return { bin, log };
}
async function prepareArtifact(platform, artifact, temp) {
  if (platform === "linux") {
    return { launchPath: artifact, cleanup: async () => {} };
  }
  if (platform === "windows") {
    const installDir = path.join(temp, "installed");
    const install = run(artifact, ["/S", `/D=${installDir}`], { timeout: 240000 });
    assert(install.status === 0, "silent Windows installer failed");
    const launchPath = path.join(installDir, "mawam-desktop.exe");
    assert(existsSync(launchPath), `installed Windows desktop missing: ${launchPath}`);
    return {
      launchPath,
      cleanup: async () => {
        const uninstaller = path.join(installDir, "uninstall.exe");
        if (existsSync(uninstaller)) run(uninstaller, ["/S"], { allowFailure: true, timeout: 180000 });
      },
    };
  }
  if (platform === "darwin") {
    const mount = path.join(temp, "dmg-mount");
    mkdirSync(mount, { recursive: true });
    run("hdiutil", ["attach", "-nobrowse", "-readonly", "-mountpoint", mount, artifact]);
    const appPath = path.join(mount, "Masih Awam Workspace.app");
    const launchPath = path.join(appPath, "Contents", "MacOS", "mawam-desktop");
    assert(existsSync(launchPath), `mounted DMG missing desktop executable: ${launchPath}`);
    return {
      launchPath,
      cleanup: async () => {
        run("hdiutil", ["detach", mount, "-force"], { allowFailure: true });
      },
    };
  }
  throw new Error(`unsupported platform ${platform}`);
}
function prepareDarwinWindowProbe(temp) {
  const source = path.join(temp, "windowprobe.swift");
  const binary = path.join(temp, "windowprobe");
  writeFileSync(
    source,
    `import CoreGraphics
import Foundation
let options: CGWindowListOption = [.optionOnScreenOnly, .excludeDesktopElements]
let list = CGWindowListCopyWindowInfo(options, kCGNullWindowID) as? [[String: Any]] ?? []
for item in list {
    let owner = item[kCGWindowOwnerName as String] as? String ?? ""
    let name = item[kCGWindowName as String] as? String ?? ""
    let layer = item[kCGWindowLayer as String] as? Int ?? -1
    let bounds = item[kCGWindowBounds as String] as? [String: Any] ?? [:]
    let width = (bounds["Width"] as? NSNumber)?.doubleValue ?? 0
    let height = (bounds["Height"] as? NSNumber)?.doubleValue ?? 0
    if layer == 0 && width > 100 && height > 100 && (owner.contains("Masih Awam") || owner.contains("mawam-desktop") || name.contains("Masih Awam Workspace")) {
        let number = item[kCGWindowNumber as String] as? Int ?? 0
        print("\\(number)|\\(owner)|\\(name)")
        exit(0)
    }
}
exit(1)
`,
  );
  const build = run("swiftc", ["-O", source, "-o", binary], { timeout: 120000 });
  assert(build.status === 0, "compile macOS window probe failed");
  return binary;
}

async function probeDarwinWindow(binary) {
  const res = spawnSync(binary, { encoding: "utf8", timeout: 10000 });
  if (res.status !== 0) return null;
  const [number, ...rest] = (res.stdout ?? "").trim().split("|");
  if (!number) return null;
  return { number, title: rest.join("|") || "Masih Awam Workspace" };
}

async function probeWindowsWindow(pid) {
  const script = `$p = Get-Process -Id ${pid} -ErrorAction Stop; Write-Output ("{0}|{1}" -f $p.MainWindowHandle, $p.MainWindowTitle)`;
  const res = spawnSync("powershell.exe", ["-NoProfile", "-NonInteractive", "-Command", script], { encoding: "utf8", timeout: 15000 });
  if (res.status !== 0) return null;
  const line = (res.stdout ?? "").trim();
  const [handle, ...titleParts] = line.split("|");
  if (!handle || handle === "0") return null;
  return { handle, title: titleParts.join("|") || "Masih Awam Workspace" };
}

function captureWindowsScreen(screenshot) {
  const target = path.resolve(screenshot);
  mkdirSync(path.dirname(target), { recursive: true });
  const escaped = target.replace(/'/g, "''");
  const script = `Add-Type -AssemblyName System.Drawing
Add-Type -AssemblyName System.Windows.Forms
$b = [System.Windows.Forms.Screen]::PrimaryScreen.Bounds
$bmp = [System.Drawing.Bitmap]::new($b.Width, $b.Height)
$g = [System.Drawing.Graphics]::FromImage($bmp)
$g.CopyFromScreen($b.X, $b.Y, 0, 0, $bmp.Size)
$bmp.Save('${escaped}', [System.Drawing.Imaging.ImageFormat]::Png)
$g.Dispose()
$bmp.Dispose()`;
  const res = spawnSync("powershell.exe", ["-NoProfile", "-NonInteractive", "-Command", script], { encoding: "utf8", timeout: 15000 });
  if (res.status !== 0 || !existsSync(target) || statSync(target).size === 0) {
    throw new Error(`Windows screen capture failed: ${(res.stdout ?? "") + (res.stderr ?? "")}`);
  }
  return target;
}

function startDesktop({ platform, launchPath, temp, home, port, extraArgs = [], envExtra = {}, fakeBrowser }) {
  mkdirSync(path.join(home, "data"), { recursive: true });
  mkdirSync(path.join(home, "state"), { recursive: true });
  const env = {
    ...process.env,
    MAWAM_HOME: home,
    ADMIN_EMAIL: "smoke@example.com",
    ADMIN_PASSWORD: "DesktopSmoke!2026",
    APPIMAGE_EXTRACT_AND_RUN: "1",
    ...envExtra,
  };
  if (fakeBrowser) setPath(env, fakeBrowser.bin);
  const args = ["--port", String(port), "--issuer", `http://localhost:${port}`, ...extraArgs];
  const child = spawn(launchPath, args, {
    env,
    cwd: temp,
    stdio: ["ignore", "pipe", "pipe"],
    detached: platform !== "win32",
  });
  const state = { output: "" };
  child.stdout?.on("data", (chunk) => (state.output += chunk));
  child.stderr?.on("data", (chunk) => (state.output += chunk));
  return { child, state };
}

async function waitRuntime(platform, child, state, home, port, version, revision) {
  const instanceFile = path.join(home, "state", "mawam.instance.json");
  const instance = await waitFor(
    async () => {
      if (child.exitCode !== null) throw new Error(`desktop exited early with code ${child.exitCode}\n${state.output.slice(-2000)}`);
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
  const baseURL = `http://127.0.0.1:${port}`;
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
  return { instanceFile, instance, baseURL };
}

async function verifyEmbeddedSpa(baseURL) {
  const index = await fetch(`${baseURL}/`, { signal: AbortSignal.timeout(5000) });
  const html = await index.text();
  if (!index.ok || !html.includes("Masih Awam Workspace") || !html.includes('id="root"')) {
    throw new Error("embedded Studio SPA did not answer on the loopback origin");
  }
  const scriptMatch = /src="(\/assets\/[^"]+\.js)"/.exec(html);
  if (!scriptMatch) throw new Error("embedded Studio SPA has no hashed JS bundle");
  const asset = await fetch(`${baseURL}${scriptMatch[1]}`, { signal: AbortSignal.timeout(5000) });
  if (!asset.ok) throw new Error(`embedded JS asset returned HTTP ${asset.status}`);
}

async function verifyDevicePairingAuth(baseURL) {
  const status = await fetch(`${baseURL}/api/v1/auth/status`, { signal: AbortSignal.timeout(5000) });
  const body = await status.json();
  if (!status.ok || body.sso !== true || body.authMethod !== "device_authorization" || "loginUrl" in body) {
    throw new Error(`device pairing auth status unexpected: ${JSON.stringify(body)}`);
  }
  const retiredCallback = await fetch(`${baseURL}/api/v1/auth/callback?code=old&state=old`, {
    redirect: "manual",
    signal: AbortSignal.timeout(5000),
  });
  if (retiredCallback.status !== 410) {
    throw new Error(`retired callback route returned HTTP ${retiredCallback.status}`);
  }
  const retiredLogin = await fetch(`${baseURL}/api/v1/auth/login?return_to=/projects`, {
    redirect: "manual",
    signal: AbortSignal.timeout(5000),
  });
  if (retiredLogin.status !== 303 || retiredLogin.headers.get("location") !== "/login?auth_error=retired_flow") {
    throw new Error(`retired login route must navigate to pairing UI, got ${retiredLogin.status} ${retiredLogin.headers.get("location")}`);
  }
}

async function verifyNativeWindow({ platform, child, temp, screenshot, screenshotAllowed, darwinProbe }) {
  if (platform === "linux") {
    let screenshotCaptured = false;
    if (screenshotAllowed && screenshot && commandExists("import")) {
      const shot = spawnSync("import", ["-window", "root", screenshot], { encoding: "utf8", timeout: 15000 });
      screenshotCaptured = shot.status === 0 && existsSync(screenshot) && statSync(screenshot).size > 0;
      if (!screenshotCaptured) throw new Error("ImageMagick failed to capture the virtual display");
    }
    let windowName = null;
    if (commandExists("xdotool")) {
      const found = await waitFor(() => {
        const res = spawnSync("xdotool", ["search", "--name", "Masih Awam Workspace"], { encoding: "utf8", timeout: 10000 });
        const ids = (res.stdout ?? "").trim().split(/\s+/).filter(Boolean);
        return ids.length > 0 ? ids[0] : null;
      }, 15000, "visible Linux native window titled 'Masih Awam Workspace'");
      windowName = `x11-window:${found}`;
    }
    if (!windowName && !screenshotCaptured) {
      throw new Error("no Linux native window evidence available (install xdotool or ImageMagick import)");
    }
    return {
      nativeWindow: windowName,
      windowEvidence: windowName ?? `screenshot:${screenshot}`,
      screenshotCaptured,
    };
  }
  if (platform === "windows") {
    const found = await waitFor(async () => {
      const info = await probeWindowsWindow(child.pid);
      return info && info.title.includes("Masih Awam Workspace") ? info : null;
    }, 20000, "visible Windows native window");
    let screenshotCaptured = false;
    if (screenshotAllowed && screenshot) {
      await sleep(1500);
      captureWindowsScreen(screenshot);
      screenshotCaptured = true;
    }
    return {
      nativeWindow: `win32-hwnd:${found.handle}`,
      windowEvidence: `win32-window:${found.title}`,
      screenshotCaptured,
    };
  }
  if (platform === "darwin") {
    const found = await waitFor(async () => probeDarwinWindow(darwinProbe), 20000, "visible macOS native window");
    return { nativeWindow: `mac-window:${found.number}`, windowEvidence: `mac-window:${found.title}`, screenshotCaptured: false };
  }
  throw new Error(`unsupported platform ${platform}`);
}

async function shutdownDesktop({ platform, child, instanceFile, instance }) {
  if (platform === "windows") {
    const script = `$p = Get-Process -Id ${child.pid} -ErrorAction Stop; if ($p.CloseMainWindow()) { Write-Output 'closed' } else { Write-Output 'not-closed' }`;
    const res = spawnSync("powershell.exe", ["-NoProfile", "-NonInteractive", "-Command", script], { encoding: "utf8", timeout: 15000 });
    if (res.status !== 0 || (res.stdout ?? "").trim() !== "closed") {
      throw new Error(`controlled Windows window close failed: ${(res.stdout ?? "") + (res.stderr ?? "")}`);
    }
  } else {
    try {
      process.kill(-child.pid, "SIGTERM");
    } catch {
      child.kill("SIGTERM");
    }
  }
  await waitFor(() => !existsSync(instanceFile), 20000, "owned daemon metadata cleanup");
  if (platform === "windows") {
    await waitFor(() => child.exitCode !== null, 15000, "desktop shutdown");
  } else {
    await waitFor(() => {
      try {
        process.kill(-child.pid, 0);
        return false;
      } catch {
        return true;
      }
    }, 15000, "desktop process group shutdown");
  }
  await waitFor(() => {
    try {
      process.kill(instance.pid, 0);
      return false;
    } catch {
      return true;
    }
  }, 5000, `owned daemon pid ${instance.pid} shutdown`);
}

async function cleanupFailedSession(platform, child, instanceFile) {
  if (child && child.exitCode === null) {
    if (platform === "windows") {
      spawnSync("powershell.exe", ["-NoProfile", "-NonInteractive", "-Command", `$p = Get-Process -Id ${child.pid} -ErrorAction SilentlyContinue; if ($p) { [void]$p.CloseMainWindow() }`], { timeout: 10000 });
      await sleep(1500);
    } else {
      try {
        process.kill(-child.pid, "SIGTERM");
      } catch {
        try { child.kill("SIGTERM"); } catch { /* ignore */ }
      }
      await sleep(2000);
    }
    if (child.exitCode === null) killTree(child, platform);
  }
  if (instanceFile && existsSync(instanceFile)) {
    try {
      const info = JSON.parse(readFileSync(instanceFile, "utf8"));
      if (typeof info.owner === "string" && info.owner.startsWith("desktop:") && info.pid > 0) {
        try { process.kill(info.pid, "SIGTERM"); } catch { /* ignore */ }
        await sleep(1000);
        try {
          process.kill(info.pid, 0);
          if (platform === "windows") spawnSync("taskkill", ["/PID", String(info.pid), "/F"], { stdio: "ignore" });
          else process.kill(info.pid, "SIGKILL");
        } catch {
          // already gone
        }
      }
    } catch {
      // ignore cleanup errors for malformed/missing metadata
    }
  }
}

function killTree(child, platform) {
  if (!child) return;
  if (platform !== "windows") {
    try {
      process.kill(-child.pid, "SIGKILL");
      return;
    } catch {
      // fall through to direct kill
    }
  }
  try {
    child.kill("SIGKILL");
  } catch {
    // ignore
  }
}

async function runNormalSession({ platform, launchPath, temp, darwinProbe, version, revision, args, screenshot }) {
  const home = path.join(temp, "home-main");
  const fakeBrowser = setupFakeBrowser(platform, path.join(temp, "normal-browser"));
  const port = await freePort();
  const { child, state } = startDesktop({ platform, launchPath, temp, home, port, extraArgs: args ? args.split(" ").filter(Boolean) : [], fakeBrowser });
  let instanceFile = null;
  try {
    const runtime = await waitRuntime(platform, child, state, home, port, version, revision);
    instanceFile = runtime.instanceFile;
    const { instance, baseURL } = runtime;
    await verifyEmbeddedSpa(baseURL);
    await verifyDevicePairingAuth(baseURL);
    await sleep(1500);
    if (existsSync(fakeBrowser.log) && readFileSync(fakeBrowser.log, "utf8").trim() !== "") {
      throw new Error("device pairing must not open the system browser before an explicit user sign-in action");
    }
    const evidence = await verifyNativeWindow({ platform, child, temp, screenshot, screenshotAllowed: true, darwinProbe });
    await shutdownDesktop({ platform, child, instanceFile, instance });
    return {
      instance,
      evidence,
      devicePairingStatus: true,
      automaticExternalBrowserLaunch: false,
    };
  } finally {
    await cleanupFailedSession(platform, child, instanceFile);
  }
}

function securityFixtureScript({ reportPort, appPort }) {
  const reportBase = `http://127.0.0.1:${reportPort}`;
  const expectedOrigin = `http://localhost:${appPort}`;
  const untrusted = `http://127.0.0.1:${reportPort}`;
  return `(function () {
  const reportBase = ${JSON.stringify(reportBase)};
  const expectedOrigin = ${JSON.stringify(expectedOrigin)};
  const untrusted = ${JSON.stringify(untrusted)};
  const nativeOpen = window.open ? window.open.bind(window) : null;
  const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));
  function report(name, data) {
    return fetch(reportBase + "/report?name=" + encodeURIComponent(name) + "&data=" + encodeURIComponent(String(data))).catch(() => {});
  }
  const results = { origin: location.origin, bridge: false, fileInput: false, fileSelectionProgrammatic: false, downloadAttr: false, preview: "not-run", popupReturned: null, earlyRedirectStayed: false, earlyNavStayed: false, earlyPopupBlocked: false };
  (async function () {
    // This is the very first Studio document after the inert bootstrap page.
    // Attempting external redirect, top-level navigation and a native popup
    // synchronously here proves native policy was active before Studio loaded.
    results.earlyRedirectAttempted = true;
    location.href = untrusted + "/untrusted-auth-early";
    await sleep(350);
    results.earlyRedirectStayed = location.origin === expectedOrigin;
    if (!results.earlyRedirectStayed) { await report("early_left", location.href); return; }
    try {
      const opened = nativeOpen ? nativeOpen(untrusted + "/untrusted-popup-early") : null;
      results.earlyPopupBlocked = opened === null || opened === undefined;
    } catch (e) {
      results.earlyPopupBlocked = false;
    }
    location.href = untrusted + "/untrusted-top-early";
    await sleep(350);
    results.earlyNavStayed = location.origin === expectedOrigin;
    if (!results.earlyNavStayed) { await report("early_left", location.href); return; }
    for (let i = 0; i < 80; i += 1) {
      if (window.__mawamDesktop && typeof window.__mawamDesktop.openExternal === "function") break;
      await sleep(50);
    }
    results.bridge = !!(window.__mawamDesktop && typeof window.__mawamDesktop.openExternal === "function");
    const input = document.querySelector("input[type=file]");
    results.fileInput = !!(input && !input.disabled);
    try {
      const transfer = new DataTransfer();
      transfer.items.add(new File(["smoke"], "smoke.txt", { type: "text/plain" }));
      input.files = transfer.files;
      results.fileSelectionProgrammatic = input.files.length === 1 && input.files[0].name === "smoke.txt";
    } catch (e) {
      results.fileSelectionProgrammatic = "error:" + e.name;
    }
    try {
      const blobUrl = URL.createObjectURL(new Blob(["smoke-download"], { type: "text/plain" }));
      const link = document.createElement("a");
      link.href = blobUrl;
      link.download = "smoke.txt";
      results.downloadAttr = link.hasAttribute("download") && link.download === "smoke.txt";
      URL.revokeObjectURL(blobUrl);
    } catch (e) {
      results.downloadAttr = "error:" + e.name;
    }
    const previewResult = await new Promise((resolve) => {
      const frame = document.createElement("iframe");
      frame.setAttribute("sandbox", "allow-scripts");
      frame.srcdoc = '<!doctype html><html><body><script src="/preview-frame.js"></script></body></html>';
      const timer = setTimeout(() => {
        window.removeEventListener("message", onMessage);
        resolve("timeout");
      }, 2500);
      function onMessage(event) {
        if (!event.data || event.data.type !== "mawam-preview-result") return;
        clearTimeout(timer);
        window.removeEventListener("message", onMessage);
        resolve((event.data.out || []).join(","));
      }
      window.addEventListener("message", onMessage);
      document.body.appendChild(frame);
    });
    results.preview = previewResult;
    try {
      const opened = nativeOpen ? nativeOpen(untrusted + "/untrusted-popup") : null;
      results.popupReturned = opened !== null && opened !== undefined;
    } catch (e) {
      results.popupReturned = "error:" + e.name;
    }
    await report("phase1", JSON.stringify(results));

    setTimeout(async function () {
      if (location.origin !== expectedOrigin) return;
      await report("nav_stayed", "yes");
      await report("before_redirect", "yes");
      setTimeout(async function () {
        if (location.origin !== expectedOrigin) return;
        await report("redirect_stayed", "yes");
        await report("done", JSON.stringify(results));
      }, 1000);
      location.href = untrusted + "/untrusted-auth";
    }, 900);
    await report("before_nav", "yes");
    location.href = untrusted + "/untrusted-top";
  })();
})();`;
}

async function createSecurityReportServer() {
  const events = [];
  const untrustedHits = [];
  const untrustedDetails = [];
  let port = 0;
  const server = http.createServer((req, res) => {
    const u = new URL(req.url, "http://127.0.0.1");
    res.setHeader("Access-Control-Allow-Origin", "*");
    if (u.pathname === "/report") {
      events.push({ name: u.searchParams.get("name") || "", data: u.searchParams.get("data") || "" });
      res.writeHead(200, { "Content-Type": "text/plain", "Access-Control-Allow-Origin": "*" });
      res.end("ok");
      return;
    }
    if (u.pathname.startsWith("/untrusted")) {
      untrustedHits.push(u.pathname);
      untrustedDetails.push({ path: u.pathname, dest: req.headers["sec-fetch-dest"] || "", mode: req.headers["sec-fetch-mode"] || "" });
      res.writeHead(200, { "Content-Type": "text/html", "Access-Control-Allow-Origin": "*" });
      res.end(`<!doctype html><script>fetch("http://127.0.0.1:${port}/report?name=untrusted_loaded&data="+encodeURIComponent(location.href)).catch(()=>{})</script>untrusted`);
      return;
    }
    res.writeHead(404, { "Access-Control-Allow-Origin": "*" });
    res.end("not found");
  });
  await new Promise((resolve, reject) => {
    server.on("error", reject);
    server.listen(0, "127.0.0.1", resolve);
  });
  port = server.address().port;
  return {
    port,
    events,
    untrustedHits,
    untrustedDetails,
    close: () => new Promise((resolve) => server.close(resolve)),
  };
}

async function runSecuritySession({ platform, launchPath, temp, version, revision }) {
  const reportServer = await createSecurityReportServer();
  const fixtureDir = path.join(temp, "security-fixture");
  mkdirSync(fixtureDir, { recursive: true });
  const port = await freePort();
  writeFileSync(
    path.join(fixtureDir, "index.html"),
    `<!doctype html><html><head><meta charset="utf-8"><title>Masih Awam Workspace Security Fixture</title></head><body><div id="root">fixture</div><input id="file" type="file"><script src="/app.js"></script></body></html>`,
  );
  writeFileSync(path.join(fixtureDir, "app.js"), securityFixtureScript({ reportPort: reportServer.port, appPort: port }));
  writeFileSync(
    path.join(fixtureDir, "preview-frame.js"),
    `(function () {
  var out = [];
  try { parent.__mawamDesktop.openExternal("https://example.invalid/preview"); out.push("parent-access"); } catch (e) { out.push("no-parent-access"); }
  try {
    var handlers = window.webkit && window.webkit.messageHandlers;
    if (handlers) {
      Object.keys(handlers).forEach(function (key) {
        try { handlers[key].postMessage("mawam-desktop:previewnonce:open-external:https://example.invalid/preview"); out.push("posted:" + key); } catch (e) {}
      });
    }
  } catch (e) {}
  try {
    var chrome = window.chrome && window.chrome.webview;
    if (chrome && chrome.postMessage) { chrome.postMessage("mawam-desktop:previewnonce:open-external:https://example.invalid/preview"); out.push("chrome-posted"); }
  } catch (e) {}
  parent.postMessage({ type: "mawam-preview-result", out: out }, "*");
})();`,
  );
  const home = path.join(temp, "home-security");
  const fakeBrowser = setupFakeBrowser(platform, path.join(temp, "security-browser"));
  const envExtra = {
    NO_PROXY: "127.0.0.1,localhost",
  };
  const { child, state } = startDesktop({
    platform, launchPath, temp, home, port,
    extraArgs: ["--web-dir", fixtureDir],
    envExtra,
    fakeBrowser,
  });
  let instanceFile = null;
  try {
    const runtime = await waitRuntime(platform, child, state, home, port, version, revision);
    instanceFile = runtime.instanceFile;
    const { instance } = runtime;
    try {
      await waitFor(() => reportServer.events.some((e) => e.name === "phase1"), 20000, "native security fixture phase1");
      await waitFor(() => reportServer.events.some((e) => e.name === "before_nav"), 5000, "native security fixture navigation attempt");
      await sleep(900);
      await waitFor(() => reportServer.events.some((e) => e.name === "before_redirect"), 8000, "native security fixture redirect attempt");
    } catch (error) {
      throw new Error(`${error.message}; events=${JSON.stringify(reportServer.events)} untrusted=${JSON.stringify(reportServer.untrustedHits)} untrustedDetails=${JSON.stringify(reportServer.untrustedDetails)} output=${JSON.stringify(state.output.slice(-2000))}`);
    }
    await sleep(1600);
    const phase1Event = reportServer.events.find((e) => e.name === "phase1");
    const phase1 = JSON.parse(phase1Event.data);
    const names = new Set(reportServer.events.map((e) => e.name));
    const browserLog = existsSync(fakeBrowser.log) ? readFileSync(fakeBrowser.log, "utf8") : "";
    const previewTokens = typeof phase1.preview === "string" ? phase1.preview.split(",") : [];
    // WebView2 may issue a performance GET for a NavigationStarting-canceled navigation;
    // require every untrusted document to stay unloaded and unexecuted.
    const untrustedExecuted = names.has("untrusted_loaded");
    const checks = {
      bridgeInjected: phase1.bridge === true,
      fileInputPresent: phase1.fileInput === true,
      fileInputAssignable: phase1.fileSelectionProgrammatic === true,
      downloadAttributeSupported: phase1.downloadAttr === true,
      previewCannotAccessDesktopBridge: previewTokens.includes("no-parent-access") && !previewTokens.includes("parent-access"),
      nativePopupBlocked: phase1.popupReturned === false && !reportServer.untrustedHits.includes("/untrusted-popup") && !untrustedExecuted,
      untrustedTopLevelNavigationBlocked: names.has("nav_stayed") && !untrustedExecuted,
      externalRedirectBlocked: names.has("before_redirect") && !untrustedExecuted,
      previewDidNotOpenExternalBrowser: !browserLog.includes("example.invalid") && !browserLog.includes("untrusted-popup"),
      earlyRedirectBlockedOnFirstStudioDocument: phase1.earlyRedirectStayed === true && !names.has("early_left") && !untrustedExecuted,
      earlyTopNavigationBlockedOnFirstStudioDocument: phase1.earlyNavStayed === true && !names.has("early_left") && !untrustedExecuted,
      earlyNativePopupBlockedOnFirstStudioDocument: phase1.earlyPopupBlocked === true && !reportServer.untrustedHits.includes("/untrusted-popup-early") && !untrustedExecuted,
      noUntrustedOriginLoaded: !untrustedExecuted,
    };
    const failures = Object.entries(checks).filter(([, ok]) => !ok).map(([name]) => name);
    if (failures.length > 0) {
      throw new Error(`native security fixture checks failed: ${failures.join(", ")}; events=${JSON.stringify(reportServer.events)} untrusted=${JSON.stringify(reportServer.untrustedHits)} untrustedDetails=${JSON.stringify(reportServer.untrustedDetails)} phase1=${JSON.stringify(phase1)} output=${JSON.stringify(state.output.slice(-2000))}`);
    }
    await shutdownDesktop({ platform, child, instanceFile, instance });
    return {
      checks,
      phase1,
      untrustedHits: reportServer.untrustedHits,
      redirectStayObserved: names.has("redirect_stayed"),
      events: reportServer.events.map((e) => e.name),
    };
  } finally {
    await cleanupFailedSession(platform, child, instanceFile);
    await reportServer.close().catch(() => {});
  }
}

async function runDesktopSmoke({ platform, artifact, version, revision, args, allowHeadlessSkip, screenshot, verifyWindowsSandboxSetup }) {
  const gui = interactiveCheck(platform);
  if (!gui.interactive) {
    if (allowHeadlessSkip) return { ok: true, skipped: true, reason: gui.reason, platform };
    throw new Error(gui.reason);
  }
  const temp = mkdtempSync(path.join(os.tmpdir(), "mawam-native-smoke-"));
  let prepared = null;
  try {
    const darwinProbe = platform === "darwin" ? prepareDarwinWindowProbe(temp) : null;
    prepared = await prepareArtifact(platform, artifact, temp);
    const windowsSandboxSetup = platform === "windows" && verifyWindowsSandboxSetup
      ? verifyInstalledWindowsSandboxSetup({ launchPath: prepared.launchPath, temp })
      : null;
    const normal = await runNormalSession({ platform, launchPath: prepared.launchPath, temp, darwinProbe, version, revision, args, screenshot });
    const security = await runSecuritySession({ platform, launchPath: prepared.launchPath, temp, version, revision });
    return {
      ok: true,
      platform,
      version: normal.instance.version,
      revision: normal.instance.revision,
      origin: normal.instance.issuer,
      owner: normal.instance.owner,
      studioServed: true,
      nativeWindow: normal.evidence.nativeWindow,
      windowEvidence: normal.evidence.windowEvidence,
      screenshotCaptured: normal.evidence.screenshotCaptured,
      gracefulCleanup: true,
      devicePairingStatus: normal.devicePairingStatus,
      automaticExternalBrowserLaunch: normal.automaticExternalBrowserLaunch,
      windowsSandboxSetup,
      security,
    };
  } finally {
    if (prepared?.cleanup) await prepared.cleanup();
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
    process.stdout.write(`${JSON.stringify({ ok: capability.interactive, platform, capabilityOnly: true, interactive: capability.interactive, reason: capability.reason ?? null, artifact })}\n`);
    if (!capability.interactive) process.exit(1);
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
    verifyWindowsSandboxSetup: Boolean(args["verify-windows-sandbox-setup"]),
  });
  process.stdout.write(`${JSON.stringify(result)}\n`);
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  main().catch((error) => {
    console.error(`native-smoke: ${error instanceof Error ? error.message : String(error)}`);
    process.exit(1);
  });
}
