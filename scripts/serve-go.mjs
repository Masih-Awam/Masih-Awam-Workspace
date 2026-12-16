import { spawn, spawnSync } from "node:child_process";
import { existsSync } from "node:fs";
import path from "node:path";
import process from "node:process";
import { fileURLToPath } from "node:url";

const rootDir = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const port = process.env.PORT || "3000";
const bindHost = process.env.BIND_HOST || "0.0.0.0";
const issuer = process.env.ISSUER || process.env.APP_URL || `http://localhost:${port}`;
const mawamHome = process.env.MAWAM_HOME || path.join(rootDir, ".mawam-data");
const webDir = path.join(rootDir, "apps", "dist");
const binName = process.platform === "win32" ? "mawam.exe" : "mawam";
const binPath = path.join(rootDir, "bin", binName);

function normalizeFrameAncestors(raw) {
  if (!raw) return "";
  return raw
    .trim()
    .replace(/^frame-ancestors\s+/i, "")
    .replace(/;+$/g, "")
    .trim();
}

const frameAncestors = process.env.FRAME_ANCESTORS || normalizeFrameAncestors(process.env.CSP_HEADER_VALUE);

function runOrExit(cmd, args, cwd = rootDir) {
  const res = spawnSync(cmd, args, { cwd, stdio: "inherit" });
  if ((res.status ?? 1) !== 0) {
    process.exit(res.status ?? 1);
  }
}

if (!existsSync(path.join(webDir, "index.html"))) {
  runOrExit("npm", ["run", "build", "--workspace=masih-awam-workspace-app"]);
}
runOrExit(process.execPath, [path.join(rootDir, "scripts", "sync-webui.mjs")]);
runOrExit("go", ["-C", path.join(rootDir, "backend"), "build", "-o", binPath, "./cmd/mawam"]);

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
