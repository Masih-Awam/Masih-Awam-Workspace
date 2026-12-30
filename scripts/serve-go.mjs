import { spawn } from "node:child_process";
import { mkdirSync } from "node:fs";
import path from "node:path";
import process from "node:process";
import { fileURLToPath } from "node:url";
import {
  goBuildInvocation,
  npmInvocation,
  platformBinaryPath,
  runSpawnSync,
} from "./lib/commands.mjs";
import { isSpaBuildFresh, recordSpaBuild } from "./lib/spa-freshness.mjs";
import { syncWebui } from "./sync-webui.mjs";

const rootDir = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const port = process.env.PORT || "3000";
const bindHost = process.env.BIND_HOST || "0.0.0.0";
const issuer = process.env.ISSUER || process.env.APP_URL || `http://localhost:${port}`;
const mawamHome = process.env.MAWAM_HOME || path.join(rootDir, ".mawam-data");
const webDir = path.join(rootDir, "apps", "dist");
const binPath = platformBinaryPath(rootDir);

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
  let res;
  try {
    res = runSpawnSync(command, args, { cwd, stdio: "inherit", env: process.env });
  } catch (error) {
    console.error(`[start] ${error.message}`);
    process.exit(1);
  }
  if ((res.status ?? 1) !== 0) {
    process.exit(res.status ?? 1);
  }
}

// Freshness contract:
// - SPA output is rebuilt when its complete source-content fingerprint or actual
//   output-content digest differs from the last recorded production build
//   (missing file, edit, deletion, preserved mtime, or corrupted output).
// - Embedded assets are content-synced (no-op when identical).
// - Go build is always invoked so the normal Go cache handles deletions/mtime
//   safely (~100 ms warm); stale binaries are never trusted by timestamp alone.
if (!isSpaBuildFresh(rootDir)) {
  const npm = npmInvocation(["run", "build:web"]);
  runOrExit(npm.command, npm.args);
  recordSpaBuild(rootDir);
}
try {
  syncWebui({ rootDir });
} catch (error) {
  console.error(`[start] embedded asset sync failed: ${error?.message ?? error}`);
  process.exit(1);
}
mkdirSync(path.dirname(binPath), { recursive: true });
const go = goBuildInvocation({ backendDir: path.join(rootDir, "backend"), output: binPath });
runOrExit(go.command, go.args);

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
