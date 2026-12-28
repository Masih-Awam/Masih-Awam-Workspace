import { spawnSync } from "node:child_process";
import { createHash } from "node:crypto";
import {
  chmodSync,
  copyFileSync,
  existsSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  rmSync,
  statSync,
  writeFileSync,
} from "node:fs";
import os from "node:os";
import path from "node:path";
import process from "node:process";
import { fileURLToPath } from "node:url";

export const PRODUCT_NAME = "Masih Awam Workspace";
export const PRODUCT_SLUG = "masih-awam-workspace";
export const BUNDLE_ID = "com.masihawam.workspace";
export const DESKTOP_BIN = "mawam-desktop";
export const CLI_BIN = "mawam";
export const APPIMAGE_TOOLS = {
  linuxdeploy: {
    version: "1-alpha-20251107-1",
    url: "https://github.com/linuxdeploy/linuxdeploy/releases/download/1-alpha-20251107-1/linuxdeploy-x86_64.AppImage",
    sha256: "c20cd71e3a4e3b80c3483cef793cda3f4e990aca14014d23c544ca3ce1270b4d",
  },
  appimagetool: {
    version: "1.9.1",
    url: "https://github.com/AppImage/appimagetool/releases/download/1.9.1/appimagetool-x86_64.AppImage",
    sha256: "ed4ce84f0d9caff66f50bcca6ff6f35aae54ce8135408b3fa33abfc3cb384eb0",
  },
};
export const WAILS_VERSION = "3.2.0";

const __filename = fileURLToPath(import.meta.url);
export const SCRIPTS_DIR = path.dirname(__filename);
export const REPO_ROOT = path.resolve(SCRIPTS_DIR, "..", "..");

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

export function sha256File(filePath) {
  return createHash("sha256").update(readFileSync(filePath)).digest("hex");
}

export function run(command, args, options = {}) {
  const result = spawnSync(command, args, {
    cwd: options.cwd ?? REPO_ROOT,
    env: { ...process.env, ...(options.env ?? {}) },
    encoding: "utf8",
    maxBuffer: 64 * 1024 * 1024,
  });
  if (result.error) throw new Error(`${command} failed to start: ${result.error.message}`);
  if (result.status !== 0 && !options.allowFailure) {
    const detail = `${result.stdout ?? ""}${result.stderr ?? ""}`.trim();
    throw new Error(`${command} ${args.join(" ")} exited ${result.status}${detail ? `\n${detail.slice(-4000)}` : ""}`);
  }
  return { status: result.status ?? 1, stdout: result.stdout ?? "", stderr: result.stderr ?? "" };
}

export function capture(command, args, options = {}) {
  const result = run(command, args, options);
  return result.stdout.trim();
}

export async function ensureDownloaded(url, destination, expectedSha256) {
  if (existsSync(destination) && statSync(destination).size > 0) {
    if (sha256File(destination) === expectedSha256) {
      chmodSync(destination, 0o755);
      return destination;
    }
    rmSync(destination, { force: true });
  }
  mkdirSync(path.dirname(destination), { recursive: true });
  const res = await fetch(url, { redirect: "follow", signal: AbortSignal.timeout(180000) });
  if (!res.ok || !res.body) throw new Error(`download failed (${res.status}): ${url}`);
  const bytes = Buffer.from(await res.arrayBuffer());
  const actual = createHash("sha256").update(bytes).digest("hex");
  if (actual !== expectedSha256) {
    throw new Error(`download checksum mismatch for ${url}: ${actual} != ${expectedSha256}`);
  }
  writeFileSync(destination, bytes);
  chmodSync(destination, 0o755);
  return destination;
}

export function normalizeVersion(version) {
  const trimmed = String(version ?? "").trim().replace(/^v/, "");
  const stable = /^(\d+)\.(\d+)\.(\d+)$/.exec(trimmed);
  if (stable) return { product: trimmed, numeric: `${stable[1]}.${stable[2]}.${stable[3]}.0`, major: stable[1], minor: stable[2], patch: stable[3] };
  const dev = /^(\d+)\.(\d+)\.(\d+)/.exec(trimmed);
  if (dev) return { product: trimmed, numeric: `${dev[1]}.${dev[2]}.${dev[3]}.0`, major: dev[1], minor: dev[2], patch: dev[3] };
  return { product: trimmed || "0.0.0", numeric: "0.0.0.0", major: "0", minor: "0", patch: "0" };
}

export function ldflags({ version, revision }) {
  return [
    "-s",
    "-w",
    `-X github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/buildinfo.Version=${version}`,
    `-X github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/buildinfo.Revision=${revision}`,
  ].join(" ");
}

export function wails3Binary() {
  return process.env.WAILS3_BIN || "wails3";
}

export function toolsCacheDir() {
  const dir = process.env.MAWAM_DESKTOP_TOOLS_DIR || path.join(os.tmpdir(), "mawam-desktop-tools");
  mkdirSync(dir, { recursive: true });
  return dir;
}

export function workspaceTempDir(prefix = "mawam-desktop-package-") {
  return mkdtempSync(path.join(os.tmpdir(), prefix));
}

export function ensureIcons(outDir, wails3 = wails3Binary()) {
  mkdirSync(outDir, { recursive: true });
  const input = path.join(REPO_ROOT, "brand", "appicon.png");
  if (!existsSync(input)) throw new Error(`missing canonical brand icon: ${input}`);
  const windows = path.join(outDir, "icon.ico");
  const mac = path.join(outDir, "icons.icns");
  const linuxDir = path.join(outDir, "linux-icons");
  run(wails3, [
    "generate",
    "icons",
    "-input",
    input,
    "-windowsfilename",
    windows,
    "-macfilename",
    mac,
    "-linuxoutputdir",
    linuxDir,
  ]);
  return { input, windows, mac, linuxDir };
}

export function buildCliBinary({ outFile, version, revision, goos = process.platform === "win32" ? "windows" : process.platform === "darwin" ? "darwin" : "linux", goarch = "amd64" }) {
  mkdirSync(path.dirname(outFile), { recursive: true });
  const env = { CGO_ENABLED: "0", GOOS: goos, GOARCH: goarch };
  run("go", ["build", "-trimpath", "-ldflags", ldflags({ version, revision }), "-o", outFile, "./cmd/mawam"], {
    cwd: path.join(REPO_ROOT, "backend"),
    env,
  });
  return outFile;
}

export function buildDesktopBinary({ outFile, version, revision, goos, goarch = "amd64", extraLdflags = "", env = {}, cwd = path.join(REPO_ROOT, "backend", "cmd", "mawam-desktop") }) {
  mkdirSync(path.dirname(outFile), { recursive: true });
  const flags = `${ldflags({ version, revision })}${extraLdflags ? ` ${extraLdflags}` : ""}`;
  const tags = goos === "linux" ? "production,gtk3" : "production";
  run("go", ["build", "-trimpath", "-tags", tags, "-ldflags", flags, "-o", outFile, "."], {
    cwd,
    env: { GOOS: goos, GOARCH: goarch, ...env },
  });
  return outFile;
}

export function renderTemplate(template, values) {
  let output = template;
  for (const [key, value] of Object.entries(values)) {
    output = output.replaceAll(`{{${key}}}`, String(value));
  }
  return output;
}

export function copyExecutable(source, destination) {
  mkdirSync(path.dirname(destination), { recursive: true });
  copyFileSync(source, destination);
  chmodSync(destination, 0o755);
  return destination;
}

export function readText(relativePath) {
  return readFileSync(path.join(REPO_ROOT, relativePath), "utf8");
}
