#!/usr/bin/env node
import { spawn } from "node:child_process";
import { existsSync, mkdtempSync, rmSync } from "node:fs";
import net from "node:net";
import os from "node:os";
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

export function parseBinaryVersionOutput(output) {
  const match = /^mawam\s+(\S+)\s+\(commit\s+(\S+)\)\s*$/.exec(String(output ?? "").trim());
  if (!match) return null;
  return { version: match[1], revision: match[2] };
}

export function doctorExitAllowed({ platform, exitCode, report, requireStrict = false }) {
  if (exitCode === 0) return true;
  if (requireStrict || platform !== "win32") return false;
  return Boolean(report && typeof report === "object" && report.strictReady === false);
}

export function validateDoctorReport(report, { version, revision, goos, platform, requireStrict = false }) {
  const errors = [];
  if (!report || typeof report !== "object") return ["doctor report is not valid JSON object"];
  if (report.version !== version) errors.push(`doctor version ${JSON.stringify(report.version)} != ${JSON.stringify(version)}`);
  if (report.revision !== revision) errors.push(`doctor revision ${JSON.stringify(report.revision)} != ${JSON.stringify(revision)}`);
  if (report.os !== goos) errors.push(`doctor os ${JSON.stringify(report.os)} != ${JSON.stringify(goos)}`);
  if (report.arch !== "amd64") errors.push(`doctor arch ${JSON.stringify(report.arch)} != "amd64"`);
  if (report.embeddedWebUI !== true) errors.push("doctor report must confirm embeddedWebUI=true");
  if ((platform !== "win32" || requireStrict) && report.strictReady !== true) errors.push("doctor report must confirm strictReady=true");
  return errors;
}

function runCommand(binary, args, options = {}) {
  return new Promise((resolve) => {
    const child = spawn(binary, args, { stdio: ["ignore", "pipe", "pipe"], ...options });
    let stdout = "";
    let stderr = "";
    child.stdout.on("data", (chunk) => {
      stdout += chunk;
    });
    child.stderr.on("data", (chunk) => {
      stderr += chunk;
    });
    child.on("error", (error) => resolve({ code: 1, stdout, stderr: `${stderr}${error.message}` }));
    child.on("close", (code) => resolve({ code: code ?? 1, stdout, stderr }));
  });
}

function getFreePort() {
  return new Promise((resolve, reject) => {
    const server = net.createServer();
    server.on("error", reject);
    server.listen(0, "127.0.0.1", () => {
      const address = server.address();
      const port = typeof address === "object" && address ? address.port : null;
      server.close(() => (port ? resolve(port) : reject(new Error("failed to allocate port"))));
    });
  });
}

async function waitForHealth(url, child, logs, timeoutMs = 60000) {
  const deadline = Date.now() + timeoutMs;
  let lastError = null;
  while (Date.now() < deadline) {
    if (child.exitCode !== null) {
      throw new Error(`server exited early with code ${child.exitCode}\n${logs()}`);
    }
    try {
      const res = await fetch(url, { signal: AbortSignal.timeout(2000) });
      if (res.ok) return res;
      lastError = new Error(`HTTP ${res.status}`);
    } catch (error) {
      lastError = error;
    }
    await new Promise((resolve) => setTimeout(resolve, 500));
  }
  throw new Error(`server did not become healthy: ${lastError?.message ?? "timeout"}\n${logs()}`);
}

async function stopChild(child, logs) {
  if (!child || child.exitCode !== null) return;
  child.kill("SIGTERM");
  const deadline = Date.now() + 10000;
  while (Date.now() < deadline && child.exitCode === null) {
    await new Promise((resolve) => setTimeout(resolve, 100));
  }
  if (child.exitCode === null) {
    child.kill("SIGKILL");
    await new Promise((resolve) => setTimeout(resolve, 200));
  }
  if (child.exitCode !== 0 && child.signalCode === null) {
    throw new Error(`server shutdown failed with code ${child.exitCode}\n${logs()}`);
  }
}

export async function runSmoke({ binary, version, revision, goos, platform = process.platform, requireStrict = process.env.MAWAM_SMOKE_REQUIRE_STRICT === "1" }) {
  const binaryPath = path.resolve(binary);
  if (!existsSync(binaryPath)) throw new Error(`binary not found: ${binaryPath}`);

  const versionRes = await runCommand(binaryPath, ["version"]);
  if (versionRes.code !== 0) throw new Error(`version exited ${versionRes.code}: ${versionRes.stderr}`);
  const parsedVersion = parseBinaryVersionOutput(versionRes.stdout);
  if (!parsedVersion) throw new Error(`unexpected version output: ${JSON.stringify(versionRes.stdout)}`);
  if (parsedVersion.version !== version || parsedVersion.revision !== revision) {
    throw new Error(
      `version output mismatch: got ${parsedVersion.version}/${parsedVersion.revision}, expected ${version}/${revision}`,
    );
  }

  const helpRes = await runCommand(binaryPath, ["help"]);
  if (helpRes.code !== 0) throw new Error(`help exited ${helpRes.code}: ${helpRes.stderr}`);
  for (const expected of ["serve", "desktop", "doctor", "version", version, revision]) {
    if (!helpRes.stdout.includes(expected)) throw new Error(`help output missing ${JSON.stringify(expected)}`);
  }

  const doctorRes = await runCommand(binaryPath, ["doctor", "--json"]);
  let doctorReport = null;
  try {
    doctorReport = JSON.parse(doctorRes.stdout);
  } catch {
    throw new Error(`doctor --json did not emit JSON (exit ${doctorRes.code}): ${doctorRes.stdout}\n${doctorRes.stderr}`);
  }
  if (!doctorExitAllowed({ platform, exitCode: doctorRes.code, report: doctorReport, requireStrict })) {
    throw new Error(`doctor --json exited ${doctorRes.code}: ${doctorRes.stderr}`);
  }
  const doctorErrors = validateDoctorReport(doctorReport, { version, revision, goos, platform, requireStrict });
  if (doctorErrors.length > 0) throw new Error(`doctor report invalid: ${doctorErrors.join("; ")}`);
  if (doctorRes.code !== 0 && !requireStrict) {
    console.warn(
      `NOTE: Windows CLI doctor reported strictReady=false (${doctorReport.sandbox?.activeDriver ?? "basic"}); ` +
        `provision the native sandbox with \`mawam sandbox-setup\` before running managed workloads.`,
    );
  }

  const tempHome = mkdtempSync(path.join(os.tmpdir(), "mawam-release-smoke-"));
  let child = null;
  let logs = "";
  try {
    const port = await getFreePort();
    const baseURL = `http://127.0.0.1:${port}`;
    const env = {
      ...process.env,
      MAWAM_HOME: tempHome,
      PORT: String(port),
      BIND_HOST: "127.0.0.1",
      ISSUER: baseURL,
      DB_DRIVER: "sqlite",
      DB_DSN: path.join(tempHome, "app.db"),
      PROJECTS_DIR: path.join(tempHome, "projects"),
      WEB_DIR: "",
      SANDBOX_STATE_DIR: path.join(tempHome, "sandbox"),
      PROJECT_DB_DIR: path.join(tempHome, "project-dbs"),
      ADMIN_EMAIL: "smoke@example.com",
      ADMIN_PASSWORD: "SmokeTestPassword!123",
      WORKLOAD_REQUIRE_OS_SANDBOX: "false",
    };
    child = spawn(binaryPath, ["serve", "--port", String(port), "--bind", "127.0.0.1", "--issuer", baseURL], {
      env,
      stdio: ["ignore", "pipe", "pipe"],
    });
    child.stdout.on("data", (chunk) => {
      logs += chunk;
    });
    child.stderr.on("data", (chunk) => {
      logs += chunk;
    });

    const health = await waitForHealth(`${baseURL}/healthz`, child, () => logs);
    if (health.headers.get("x-source-revision") !== revision) {
      throw new Error(`healthz X-Source-Revision=${health.headers.get("x-source-revision")} != ${revision}`);
    }
    if (health.headers.get("x-source-version") !== version) {
      throw new Error(`healthz X-Source-Version=${health.headers.get("x-source-version")} != ${version}`);
    }

    const indexRes = await fetch(`${baseURL}/`, { signal: AbortSignal.timeout(5000) });
    if (!indexRes.ok || !(indexRes.headers.get("content-type") ?? "").includes("text/html")) {
      throw new Error(`embedded UI index failed: HTTP ${indexRes.status} ${indexRes.headers.get("content-type")}`);
    }
    const html = await indexRes.text();
    if (!html.includes("Masih Awam Workspace") || !html.includes('id="root"')) {
      throw new Error("embedded UI index does not look like the built Studio SPA");
    }
    const scriptMatch = /src="(\/assets\/[^"]+\.js)"/.exec(html);
    if (!scriptMatch) throw new Error("embedded UI index references no hashed JS bundle");
    const assetRes = await fetch(`${baseURL}${scriptMatch[1]}`, { signal: AbortSignal.timeout(5000) });
    if (!assetRes.ok) throw new Error(`embedded JS asset failed: HTTP ${assetRes.status}`);

    return {
      ok: true,
      asset: path.basename(binaryPath),
      version,
      revision,
      goos,
      platform,
      doctorExitCode: doctorRes.code,
      strictReady: doctorReport.strictReady,
      embeddedWebUI: doctorReport.embeddedWebUI,
      serverSmoke: true,
    };
  } finally {
    try {
      await stopChild(child, () => logs);
    } finally {
      rmSync(tempHome, { recursive: true, force: true });
    }
  }
}

async function main() {
  const args = parseArgs(process.argv.slice(2));
  const result = await runSmoke({
    binary: args.binary,
    version: args.version,
    revision: args.revision,
    goos: args.goos,
  });
  process.stdout.write(`${JSON.stringify(result)}\n`);
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  main().catch((error) => {
    console.error(`smoke: ${error instanceof Error ? error.message : String(error)}`);
    process.exit(1);
  });
}
