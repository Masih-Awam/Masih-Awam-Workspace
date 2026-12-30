import { spawnSync } from "node:child_process";
import { existsSync } from "node:fs";
import path from "node:path";
import process from "node:process";

/** Resolve an npm CLI JavaScript entry and invoke it via Node directly (no shell). */
export function resolveNpmCli(env = process.env, execPath = process.execPath) {
  const candidates = [];
  const fromEnv = path.normalize(String(env.npm_execpath || ""));
  if (fromEnv && /\.(?:c|m)?js$/i.test(fromEnv)) {
    candidates.push(fromEnv);
  }
  const nodeDir = path.dirname(execPath);
  candidates.push(
    path.join(nodeDir, "node_modules", "npm", "bin", "npm-cli.js"),
    path.join(nodeDir, "..", "lib", "node_modules", "npm", "bin", "npm-cli.js"),
    path.join(nodeDir, "..", "lib", "node_modules", "npm", "bin", "npm.js"),
  );
  const seen = new Set();
  for (const candidate of candidates) {
    if (!candidate) continue;
    const resolved = path.resolve(candidate);
    if (seen.has(resolved)) continue;
    seen.add(resolved);
    if (existsSync(resolved)) return resolved;
  }
  throw new Error(
    "Unable to locate npm CLI JavaScript (checked npm_execpath and Node installation paths). " +
      "Set npm_execpath to npm-cli.js; shell shims like npm.cmd must not be spawned directly.",
  );
}

/** Safe argv invocation for npm commands on every platform, including paths with spaces. */
export function npmInvocation(args, { env = process.env, execPath = process.execPath } = {}) {
  return { command: execPath, args: [resolveNpmCli(env, execPath), ...args] };
}

export function platformBinaryPath(rootDir, name = "mawam", platform = process.platform) {
  return path.join(rootDir, "bin", platform === "win32" ? `${name}.exe` : name);
}

export function goBuildInvocation({ backendDir, output, tags = [], target = "./cmd/mawam" }) {
  const args = ["-C", backendDir, "build"];
  if (tags.length > 0) args.push("-tags", tags.join(","));
  args.push("-o", output, target);
  return { command: "go", args };
}

export function runSpawnSync(command, args, options = {}) {
  const result = spawnSync(command, args, options);
  if (result.error) {
    throw new Error(`failed to start ${command}: ${result.error.message}`);
  }
  return result;
}

export function resolveViteBin(rootDir, appsDir) {
  const candidates = [
    path.join(path.dirname(process.execPath), "node_modules", "vite", "bin", "vite.js"),
    path.join(rootDir, "node_modules", "vite", "bin", "vite.js"),
    path.join(appsDir, "node_modules", "vite", "bin", "vite.js"),
  ];
  for (const candidate of candidates) {
    const resolved = path.resolve(candidate);
    if (existsSync(resolved)) return resolved;
  }
  return "";
}
