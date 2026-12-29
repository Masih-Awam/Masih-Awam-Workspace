import { existsSync, mkdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import path from "node:path";
import process from "node:process";
import {
  CLI_BIN,
  DESKTOP_BIN,
  PRODUCT_NAME,
  REPO_ROOT,
  SCRIPTS_DIR,
  buildCliBinary,
  buildDesktopBinary,
  ensureIcons,
  normalizeVersion,
  renderTemplate,
  run,
  wails3Binary,
  workspaceTempDir,
} from "./common.mjs";

function windowsPath(value) {
  return process.platform === "win32" ? path.win32.normalize(value) : value;
}

export function renderWindowsVersionInfo({ version }) {
  return `${JSON.stringify(
    {
      fixed: { file_version: version, product_version: version },
      info: {
        "0409": {
          FileVersion: version,
          ProductVersion: version,
          CompanyName: "Masih Awam",
          FileDescription: "Masih Awam Workspace",
          LegalCopyright: "AGPL-3.0-only",
          ProductName: PRODUCT_NAME,
          Comments: "Native desktop shell for Masih Awam Workspace",
        },
      },
    },
    null,
    2,
  )}\n`;
}

export function packageWindows({ version, revision, outDir, cliBinary, verbose = true }) {
  if (process.platform !== "win32" && !process.env.MAWAM_ALLOW_CROSS_PACKAGE) {
    throw new Error("Windows NSIS packaging requires a Windows host");
  }
  const outDirAbs = path.resolve(outDir);
  mkdirSync(outDirAbs, { recursive: true });
  const temp = workspaceTempDir("mawam-windows-package-");
  const log = verbose ? (line) => process.stdout.write(`${line}\n`) : () => {};
  const sysoPath = path.join(REPO_ROOT, "backend", "cmd", "mawam-desktop", "rsrc_windows_amd64.syso");
  try {
    const wails3 = wails3Binary();
    const parsedVersion = normalizeVersion(version);
    const icons = ensureIcons(path.join(temp, "icons"), wails3);

    const manifest = path.join(temp, "wails.exe.manifest");
    writeFileSync(
      manifest,
      renderTemplate(readFileSync(path.join(SCRIPTS_DIR, "resources", "windows.manifest"), "utf8"), { VERSION: parsedVersion.product }),
    );
    const info = path.join(temp, "info.json");
    writeFileSync(info, renderWindowsVersionInfo({ version: parsedVersion.product }));

    rmSync(sysoPath, { force: true });
    run(wails3, [
      "generate",
      "syso",
      "-arch",
      "amd64",
      "-icon",
      icons.windows,
      "-manifest",
      manifest,
      "-info",
      info,
      "-out",
      sysoPath,
    ]);

    const desktopBinary = path.join(temp, "mawam-desktop.exe");
    buildDesktopBinary({
      outFile: desktopBinary,
      version,
      revision,
      goos: "windows",
      env: { CGO_ENABLED: "0" },
      extraLdflags: "-H=windowsgui",
    });
    rmSync(sysoPath, { force: true });

    const cliBinaryPath = cliBinary
      ? path.resolve(cliBinary)
      : buildCliBinary({ outFile: path.join(temp, "mawam.exe"), version, revision, goos: "windows" });

    const makensis = process.env.MAKENSIS || "makensis";
    const outputName = "mawam-desktop-windows-amd64-setup.exe";
    const outputPath = path.join(outDirAbs, outputName);
    rmSync(outputPath, { force: true });
    const defines = {
      VERSION: parsedVersion.product,
      VI_VERSION: parsedVersion.numeric,
      REVISION: revision,
      DESKTOP_EXE_SRC: windowsPath(desktopBinary),
      CLI_EXE_SRC: windowsPath(cliBinaryPath),
      ICON_FILE: windowsPath(icons.windows),
      LICENSE_FILE: windowsPath(path.join(REPO_ROOT, "LICENSE")),
      NOTICE_FILE: windowsPath(path.join(REPO_ROOT, "NOTICE")),
      OUT_FILE: windowsPath(outputPath),
    };
    const defineArgs = Object.entries(defines).map(([key, value]) => `-D${key}=${value}`);
    log("Building per-user Windows installer with NSIS");
    try {
      run(makensis, [...defineArgs, path.join(SCRIPTS_DIR, "resources", "installer.nsi")], { cwd: temp });
    } catch (error) {
      if (String(error.message).includes("ENOENT") || String(error.message).includes("failed to start")) {
        throw new Error("makensis (NSIS 3) is required to build the Windows installer; install NSIS and retry.");
      }
      throw error;
    }
    if (!existsSync(outputPath)) throw new Error(`NSIS did not create ${outputPath}`);
    log(`Created ${outputPath}`);
    return { asset: outputName, path: outputPath };
  } finally {
    rmSync(sysoPath, { force: true });
    if (!process.env.MAWAM_KEEP_PACKAGE_TEMP) rmSync(temp, { recursive: true, force: true });
  }
}

export { CLI_BIN, DESKTOP_BIN };
