#!/usr/bin/env node
import { spawnSync } from "node:child_process";
import { createHash } from "node:crypto";
import {
  chmodSync,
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
import { validateAssetEnvelope } from "./publish.mjs";

export const DESKTOP_ASSETS = {
  linux: "mawam-desktop-linux-amd64.AppImage",
  windows: "mawam-desktop-windows-amd64-setup.exe",
  darwin: "mawam-desktop-macos-amd64.dmg",
};
export const CLI_ASSETS = {
  linux: "mawam-cli-linux-amd64",
  windows: "mawam-cli-windows-amd64.exe",
  darwin: "mawam-cli-macos-amd64",
};

function parseArgs(argv) {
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

function run(command, args, options = {}) {
  const result = spawnSync(command, args, {
    cwd: options.cwd,
    env: { ...process.env, ...(options.env ?? {}) },
    encoding: "utf8",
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

export function expectedVersionOutput(version, revision) {
  return `mawam ${version} (commit ${revision})`;
}

export function parsePeSubsystem(bytes) {
  if (!Buffer.isBuffer(bytes) || bytes.length < 64 || bytes[0] !== 0x4d || bytes[1] !== 0x5a) return null;
  const peOffset = bytes.readUInt32LE(0x3c);
  if (peOffset + 0x5e > bytes.length) return null;
  if (bytes[peOffset] !== 0x50 || bytes[peOffset + 1] !== 0x45 || bytes[peOffset + 2] !== 0 || bytes[peOffset + 3] !== 0) return null;
  return bytes.readUInt16LE(peOffset + 24 + 68);
}

export function verifyLinuxAppDir(appDir, { version, revision, env = {} }) {
  const required = [
    "AppRun",
    "masih-awam-workspace.desktop",
    ".DirIcon",
    "usr/bin/mawam-desktop",
    "usr/bin/mawam",
  ];
  for (const rel of required) {
    const full = path.join(appDir, rel);
    assert(existsSync(full), `AppImage missing ${rel}`);
  }
  const desktop = path.join(appDir, "usr/bin/mawam-desktop");
  const cli = path.join(appDir, "usr/bin/mawam");
  assert((statSync(desktop).mode & 0o111) !== 0, "bundled desktop binary is not executable");
  assert((statSync(cli).mode & 0o111) !== 0, "bundled CLI is not executable");
  for (const [name, file] of [["mawam-desktop", desktop], ["mawam", cli]]) {
    const bytes = readFileSync(file);
    validateAssetEnvelope("mawam-cli-linux-amd64", bytes);
    assert(bytes.length > 1024, `${name} binary is unexpectedly small`);
  }
  const desktopEntry = readFileSync(path.join(appDir, "masih-awam-workspace.desktop"), "utf8");
  assert(desktopEntry.includes("Name=Masih Awam Workspace"), "desktop entry missing product name");
  assert(desktopEntry.includes("Exec=mawam-desktop"), "desktop entry missing desktop Exec");
  assert(desktopEntry.includes("Icon=masih-awam-workspace"), "desktop entry missing icon name");
  const appRun = path.join(appDir, "AppRun");
  const cliOut = run(appRun, ["cli", "version"], { env });
  assert(cliOut.stdout.trim() === expectedVersionOutput(version, revision), `bundled CLI version mismatch: ${cliOut.stdout.trim()}`);
  const desktopOut = run(appRun, ["desktop", "--version"], { env });
  assert(desktopOut.stdout.includes(`mawam-desktop ${version} (commit ${revision})`), `bundled desktop version mismatch: ${desktopOut.stdout.trim()}`);
  const helpOut = run(appRun, ["cli", "help"], { env });
  assert(helpOut.stdout.includes("desktop"), "bundled CLI help missing desktop command");
  return { cliVersion: cliOut.stdout.trim(), desktopVersion: desktopOut.stdout.trim() };
}

export function verifyWindowsInstallDir(installDir, { version, revision }) {
  const desktop = path.join(installDir, "mawam-desktop.exe");
  const cli = path.join(installDir, "mawam.exe");
  for (const file of [desktop, cli, path.join(installDir, "LICENSE.txt"), path.join(installDir, "NOTICE.txt"), path.join(installDir, "uninstall.exe")]) {
    assert(existsSync(file), `installed Windows file missing: ${path.basename(file)}`);
  }
  const desktopBytes = readFileSync(desktop);
  const cliBytes = readFileSync(cli);
  validateAssetEnvelope("mawam-cli-windows-amd64.exe", cliBytes);
  validateAssetEnvelope("mawam-cli-windows-amd64.exe", desktopBytes);
  assert(parsePeSubsystem(desktopBytes) === 2, `mawam-desktop.exe must use the Windows GUI subsystem, got ${parsePeSubsystem(desktopBytes)}`);
  assert(parsePeSubsystem(cliBytes) === 3, `mawam.exe must use the console subsystem, got ${parsePeSubsystem(cliBytes)}`);
  const cliOut = run(cli, ["version"]);
  assert(cliOut.stdout.trim() === expectedVersionOutput(version, revision), `installed CLI version mismatch: ${cliOut.stdout.trim()}`);
  const helpOut = run(cli, ["help"]);
  assert(helpOut.stdout.includes("desktop"), "installed CLI help missing desktop command");
  return { cliVersion: cliOut.stdout.trim() };
}

export function verifyMacAppBundle(appPath, { version, revision }) {
  const contents = path.join(appPath, "Contents");
  const infoPath = path.join(contents, "Info.plist");
  const desktop = path.join(contents, "MacOS", "mawam-desktop");
  const cli = path.join(contents, "MacOS", "mawam");
  const icon = path.join(contents, "Resources", "icons.icns");
  for (const file of [infoPath, desktop, cli, icon]) assert(existsSync(file), `app bundle missing ${path.relative(appPath, file)}`);
  assert((statSync(desktop).mode & 0o111) !== 0, "mawam-desktop is not executable");
  assert((statSync(cli).mode & 0o111) !== 0, "bundled mawam CLI is not executable");
  validateAssetEnvelope("mawam-cli-macos-amd64", readFileSync(desktop));
  validateAssetEnvelope("mawam-cli-macos-amd64", readFileSync(cli));
  const plist = readFileSync(infoPath, "utf8");
  for (const needle of [
    "<key>CFBundleIdentifier</key>",
    "<string>com.masihawam.workspace</string>",
    "<key>CFBundleExecutable</key>",
    "<string>mawam-desktop</string>",
    `<string>${version}</string>`,
    `<string>${revision}</string>`,
    "<string>icons</string>",
  ]) {
    assert(plist.includes(needle), `Info.plist missing ${needle}`);
  }
  assert(statSync(icon).size > 1024, "icons.icns is unexpectedly small");
  const cliOut = run(cli, ["version"]);
  assert(cliOut.stdout.trim() === expectedVersionOutput(version, revision), `bundled macOS CLI version mismatch: ${cliOut.stdout.trim()}`);
  const helpOut = run(cli, ["help"]);
  assert(helpOut.stdout.includes("desktop"), "bundled macOS CLI help missing desktop command");
  if (process.platform === "darwin") {
    run("codesign", ["--verify", "--deep", "--strict", appPath]);
  }
  return { cliVersion: cliOut.stdout.trim() };
}

export function verifyDesktopPackage({ platform, assetsDir, version, revision }) {
  const desktopAsset = DESKTOP_ASSETS[platform];
  const cliAsset = CLI_ASSETS[platform];
  if (!desktopAsset) throw new Error(`unsupported platform: ${platform}`);
  const desktopPath = path.join(assetsDir, desktopAsset);
  const cliPath = path.join(assetsDir, cliAsset);
  for (const file of [desktopPath, cliPath]) {
    assert(existsSync(file), `missing release asset: ${file}`);
    assert(statSync(file).size > 0, `empty release asset: ${file}`);
  }
  validateAssetEnvelope(desktopAsset, readFileSync(desktopPath));
  validateAssetEnvelope(cliAsset, readFileSync(cliPath));

  if (platform === "linux") {
    if (process.platform !== "linux") return { verified: false, skipped: "linux package extraction requires a Linux host" };
    const temp = mkdtempSync(path.join(os.tmpdir(), "mawam-appimage-smoke-"));
    try {
      run(desktopPath, ["--appimage-extract"], { cwd: temp });
      const appDir = path.join(temp, "squashfs-root");
      const info = verifyLinuxAppDir(appDir, { version, revision });
      return { verified: true, asset: desktopAsset, cliAsset, bundledCliSha256: createHash("sha256").update(readFileSync(cliPath)).digest("hex"), ...info };
    } finally {
      rmSync(temp, { recursive: true, force: true });
    }
  }
  if (platform === "windows") {
    if (process.platform !== "win32") return { verified: false, skipped: "Windows installer smoke requires a Windows host" };
    const temp = mkdtempSync(path.join(os.tmpdir(), "mawam-win-smoke-"));
    const installDir = path.join(temp, "installed");
    try {
      const install = spawnSync(desktopPath, ["/S", `/D=${installDir}`], { encoding: "utf8", timeout: 180000 });
      assert(install.status === 0, `silent installer exited ${install.status}: ${install.stderr}`);
      const info = verifyWindowsInstallDir(installDir, { version, revision });
      // Uninstaller must preserve user projects/data while removing program files.
      const userDataDir = path.join(process.env.LOCALAPPDATA ?? path.join(os.homedir(), "AppData", "Local"), "mawam");
      const marker = path.join(userDataDir, "smoke-preserve-user-data.txt");
      mkdirSync(userDataDir, { recursive: true });
      writeFileSync(marker, "preserve\n");
      try {
        const uninstall = spawnSync(path.join(installDir, "uninstall.exe"), ["/S", `_?=${installDir}`], { encoding: "utf8", timeout: 180000 });
        assert(uninstall.status === 0, `silent uninstaller exited ${uninstall.status}`);
        assert(!existsSync(path.join(installDir, "mawam-desktop.exe")), "uninstaller left program files behind");
        assert(existsSync(marker), "uninstaller deleted user data (must preserve projects/data by default)");
      } finally {
        rmSync(marker, { force: true });
      }
      return { verified: true, asset: desktopAsset, cliAsset, ...info };
    } finally {
      rmSync(temp, { recursive: true, force: true });
    }
  }
  if (platform === "darwin") {
    if (process.platform !== "darwin") return { verified: false, skipped: "macOS DMG verification requires a macOS host" };
    const temp = mkdtempSync(path.join(os.tmpdir(), "mawam-dmg-smoke-"));
    const mount = path.join(temp, "mount");
    mkdirSync(mount, { recursive: true });
    let attached = false;
    try {
      run("hdiutil", ["attach", "-nobrowse", "-readonly", "-mountpoint", mount, desktopPath]);
      attached = true;
      const appPath = path.join(mount, "Masih Awam Workspace.app");
      assert(existsSync(appPath), "DMG does not contain Masih Awam Workspace.app");
      assert(existsSync(path.join(mount, "Applications")), "DMG missing Applications shortcut");
      const info = verifyMacAppBundle(appPath, { version, revision });
      return { verified: true, asset: desktopAsset, cliAsset, ...info };
    } finally {
      if (attached) run("hdiutil", ["detach", mount, "-force"], { allowFailure: true });
      rmSync(temp, { recursive: true, force: true });
    }
  }
  throw new Error(`unsupported platform: ${platform}`);
}

async function main() {
  const args = parseArgs(process.argv.slice(2));
  if (!args.platform || !args["assets-dir"] || !args.version || !args.revision) {
    throw new Error("--platform, --assets-dir, --version and --revision are required");
  }
  const result = verifyDesktopPackage({
    platform: args.platform,
    assetsDir: path.resolve(args["assets-dir"]),
    version: args.version,
    revision: args.revision,
  });
  process.stdout.write(`${JSON.stringify(result)}\n`);
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  main().catch((error) => {
    console.error(`desktop-smoke: ${error instanceof Error ? error.message : String(error)}`);
    process.exit(1);
  });
}
