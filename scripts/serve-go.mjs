import { spawn, spawnSync } from "node:child_process";
import { existsSync, lstatSync, readdirSync, statSync } from "node:fs";
import path from "node:path";
import process from "node:process";
import { fileURLToPath } from "node:url";
import { syncWebui } from "./sync-webui.mjs";

const rootDir = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const port = process.env.PORT || "3000";
const bindHost = process.env.BIND_HOST || "0.0.0.0";
const issuer = process.env.ISSUER || process.env.APP_URL || `http://localhost:${port}`;
const mawamHome = process.env.MAWAM_HOME || path.join(rootDir, ".mawam-data");
const webDir = path.join(rootDir, "apps", "dist");
const binName = process.platform === "win32" ? "mawam.exe" : "mawam";
const binPath = path.join(rootDir, "bin", binName);
const npmCmd = process.platform === "win32" ? "npm.cmd" : "npm";

function normalizeFrameAncestors(raw) {
  if (!raw) return "";
  return raw
    .trim()
    .replace(/^frame-ancestors\s+/i, "")
    .replace(/;+$/g, "")
    .trim();
}

const frameAncestors = process.env.FRAME_ANCESTORS || normalizeFrameAncestors(process.env.CSP_HEADER_VALUE);

function runOrExit(command, args, cwd = rootDir) {
  const res = spawnSync(command, args, { cwd, stdio: "inherit", env: process.env });
  if ((res.status ?? 1) !== 0) {
    process.exit(res.status ?? 1);
  }
}

function latestMtime(target) {
  if (!existsSync(target)) return 0;
  const info = lstatSync(target);
  if (info.isSymbolicLink()) return 0;
  if (info.isFile()) return info.mtimeMs;
  if (!info.isDirectory()) return 0;
  let latest = 0;
  for (const entry of readdirSync(target, { withFileTypes: true })) {
    const full = path.join(target, entry.name);
    if (entry.isDirectory()) {
      if (entry.name === "node_modules" || entry.name === "testdata" || entry.name === ".git") continue;
      latest = Math.max(latest, latestMtime(full));
    } else if (entry.isFile()) {
      if (full.endsWith("_test.go")) continue;
      latest = Math.max(latest, lstatSync(full).mtimeMs);
    }
  }
  return latest;
}

function backendBinaryIsFresh() {
  if (!existsSync(binPath)) return false;
  const binMtime = statSync(binPath).mtimeMs;
  const backend = path.join(rootDir, "backend");
  let latest = latestMtime(path.join(backend, "internal"));
  latest = Math.max(latest, latestMtime(path.join(backend, "cmd", "mawam")));
  for (const file of ["go.mod", "go.sum"]) {
    const abs = path.join(backend, file);
    if (existsSync(abs)) latest = Math.max(latest, statSync(abs).mtimeMs);
  }
  latest = Math.max(latest, latestMtime(path.join(backend, "internal", "webui", "dist")));
  latest = Math.max(latest, latestMtime(path.join(backend, "internal", "webui", "skills")));
  return binMtime >= latest;
}

if (!existsSync(path.join(webDir, "index.html"))) {
  runOrExit(npmCmd, ["run", "build:web"]);
}
try {
  syncWebui({ rootDir });
} catch (error) {
  console.error(`[start] embedded asset sync failed: ${error?.message ?? error}`);
  process.exit(1);
}
if (!backendBinaryIsFresh()) {
  runOrExit("go", ["-C", path.join(rootDir, "backend"), "build", "-o", binPath, "./cmd/mawam"]);
}

const child = spawn(
  binPath,
  ["serve", "--port", port, "--bind", bindHost, "--issuer", issuer, "--web-dir", webDir],
  {
    cwd: rootDir,
    stdio: "inherit",
    env: {
      ...process.env,
      PORT: port,
      BIND_HOST: bindHost,
      ISSUER: issuer,
      MAWAM_HOME: mawamHome,
      ...(frameAncestors ? { FRAME_ANCESTORS: frameAncestors } : {}),
    },
  },
);

for (const sig of ["SIGINT", "SIGTERM"]) {
  process.on(sig, () => child.kill(sig));
}

child.on("exit", (code, signal) => {
  if (signal) process.exit(1);
  process.exit(code ?? 0);
});
