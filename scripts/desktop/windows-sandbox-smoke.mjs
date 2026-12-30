import { spawnSync } from "node:child_process";
import { existsSync } from "node:fs";
import path from "node:path";
import process from "node:process";

function assert(condition, message) {
  if (!condition) throw new Error(message);
}

function windowsMinimalPathEnv() {
  const env = {};
  for (const [key, value] of Object.entries(process.env)) {
    if (key.toLowerCase() === "path") continue;
    env[key] = value;
  }
  const root = process.env.SystemRoot || process.env.WINDIR || "C:\\Windows";
  env.PATH = [
    path.join(root, "System32"),
    path.join(root, "System32", "WindowsPowerShell", "v1.0"),
  ].join(path.delimiter);
  return env;
}

function runWindowsCommand(command, args, cwd, env, timeout = 120000) {
  const result = spawnSync(command, args, {
    cwd,
    env,
    encoding: "utf8",
    timeout,
    maxBuffer: 16 * 1024 * 1024,
  });
  if (result.error) throw new Error(`${command} failed to start: ${result.error.message}`);
  if (result.status !== 0) {
    throw new Error(`${command} ${args.join(" ")} exited ${result.status}\n${(result.stdout ?? "") + (result.stderr ?? "")}`.trim());
  }
  return { stdout: result.stdout ?? "", stderr: result.stderr ?? "" };
}

export function verifyInstalledWindowsSandboxSetup({ launchPath, temp }) {
  const bundledCliPath = path.join(path.dirname(launchPath), "mawam.exe");
  assert(existsSync(bundledCliPath), `installed Windows bundled CLI missing: ${bundledCliPath}`);
  const env = windowsMinimalPathEnv();
  const bareProbe = spawnSync("mawam", ["--version"], { cwd: temp, env, encoding: "utf8", timeout: 10000 });
  if (!bareProbe.error) {
    throw new Error("mawam unexpectedly resolved on the stripped PATH; cannot verify bundled CLI invocation");
  }
  const setup = runWindowsCommand(bundledCliPath, ["sandbox-setup"], temp, env, 240000);
  const setupOutput = `${setup.stdout}\n${setup.stderr}`;
  assert(setupOutput.includes("Native Windows sandbox provisioned and verified."), `bundled sandbox-setup did not confirm verification: ${setupOutput.trim()}`);
  const doctor = runWindowsCommand(bundledCliPath, ["doctor", "--json"], temp, env, 120000);
  let report;
  try {
    report = JSON.parse(doctor.stdout);
  } catch (error) {
    throw new Error(`bundled doctor --json returned invalid JSON: ${error.message}\n${doctor.stdout}`);
  }
  assert(report.os === "windows" && report.arch === "amd64", `bundled doctor reported ${report.os}/${report.arch}`);
  assert(report.strictReady === true && report.ok === true, `bundled doctor strictReady=${report.strictReady} ok=${report.ok}: ${JSON.stringify(report.sandbox)}`);
  assert(report.sandbox?.activeDriver === "windows-restricted", `bundled doctor activeDriver=${report.sandbox?.activeDriver}`);
  return {
    bundledCliPath,
    setupVerified: true,
    strictReady: report.strictReady,
    activeDriver: report.sandbox?.activeDriver,
    setupCommand: report.sandbox?.setupCommand ?? null,
  };
}

