import {
  chmodSync,
  copyFileSync,
  existsSync,
  mkdirSync,
  readFileSync,
  rmSync,
  symlinkSync,
  writeFileSync,
} from "node:fs";
import path from "node:path";
import process from "node:process";
import {
  BUNDLE_ID,
  CLI_BIN,
  DESKTOP_BIN,
  PRODUCT_NAME,
  REPO_ROOT,
  SCRIPTS_DIR,
  buildCliBinary,
  buildDesktopBinary,
  copyExecutable,
  ensureIcons,
  normalizeVersion,
  run,
  wails3Binary,
  workspaceTempDir,
} from "./common.mjs";

export function renderInfoPlist({ version, revision }) {
  const parsed = normalizeVersion(version);
  return `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleDevelopmentRegion</key>
  <string>en</string>
  <key>CFBundleDisplayName</key>
  <string>${PRODUCT_NAME}</string>
  <key>CFBundleExecutable</key>
  <string>${DESKTOP_BIN}</string>
  <key>CFBundleIconFile</key>
  <string>icons</string>
  <key>CFBundleIdentifier</key>
  <string>${BUNDLE_ID}</string>
  <key>CFBundleInfoDictionaryVersion</key>
  <string>6.0</string>
  <key>CFBundleName</key>
  <string>${PRODUCT_NAME}</string>
  <key>CFBundlePackageType</key>
  <string>APPL</string>
  <key>CFBundleShortVersionString</key>
  <string>${parsed.product}</string>
  <key>CFBundleVersion</key>
  <string>${parsed.product}</string>
  <key>LSApplicationCategoryType</key>
  <string>public.app-category.developer-tools</string>
  <key>LSMinimumSystemVersion</key>
  <string>12.0.0</string>
  <key>NSHighResolutionCapable</key>
  <true/>
  <key>NSHumanReadableCopyright</key>
  <string>Masih Awam — AGPL-3.0-only</string>
  <key>NSPrincipalClass</key>
  <string>NSApplication</string>
  <key>NSAppTransportSecurity</key>
  <dict>
    <key>NSAllowsLocalNetworking</key>
    <true/>
    <key>NSExceptionDomains</key>
    <dict>
      <key>localhost</key>
      <dict>
        <key>NSExceptionAllowsInsecureHTTPLoads</key>
        <true/>
      </dict>
    </dict>
  </dict>
  <key>MawamSourceRevision</key>
  <string>${revision}</string>
</dict>
</plist>
`;
}

export function packageDarwin({ version, revision, outDir, cliBinary, verbose = true }) {
  if (process.platform !== "darwin" && !process.env.MAWAM_ALLOW_CROSS_PACKAGE) {
    throw new Error("macOS app/DMG packaging requires a macOS host");
  }
  const outDirAbs = path.resolve(outDir);
  mkdirSync(outDirAbs, { recursive: true });
  const temp = workspaceTempDir("mawam-darwin-package-");
  const log = verbose ? (line) => process.stdout.write(`${line}\n`) : () => {};
  try {
    const wails3 = wails3Binary();
    const icons = ensureIcons(path.join(temp, "icons"), wails3);
    const parsedVersion = normalizeVersion(version);

    const desktopBinary = path.join(temp, DESKTOP_BIN);
    buildDesktopBinary({
      outFile: desktopBinary,
      version,
      revision,
      goos: "darwin",
      env: { CGO_ENABLED: "1" },
    });
    const cliBinaryPath = cliBinary
      ? path.resolve(cliBinary)
      : buildCliBinary({ outFile: path.join(temp, CLI_BIN), version, revision, goos: "darwin" });

    const appPath = path.join(temp, `${PRODUCT_NAME}.app`);
    const contents = path.join(appPath, "Contents");
    const macos = path.join(contents, "MacOS");
    const resources = path.join(contents, "Resources");
    mkdirSync(macos, { recursive: true });
    mkdirSync(resources, { recursive: true });
    copyExecutable(desktopBinary, path.join(macos, DESKTOP_BIN));
    copyExecutable(cliBinaryPath, path.join(macos, CLI_BIN));
    copyFileSync(icons.mac, path.join(resources, "icons.icns"));
    copyFileSync(path.join(REPO_ROOT, "LICENSE"), path.join(resources, "LICENSE.txt"));
    copyFileSync(path.join(REPO_ROOT, "NOTICE"), path.join(resources, "NOTICE.txt"));
    writeFileSync(path.join(contents, "Info.plist"), renderInfoPlist({ version, revision }));
    writeFileSync(path.join(contents, "PkgInfo"), "APPL????");

    if (process.platform === "darwin") {
      run("xattr", ["-cr", appPath], { allowFailure: true });
      run("codesign", ["--force", "--deep", "--sign", "-", appPath]);
      run("codesign", ["--verify", "--deep", "--strict", appPath]);
    }

    const stage = path.join(temp, "dmg-stage");
    mkdirSync(stage, { recursive: true });
    run("cp", ["-R", appPath, path.join(stage, `${PRODUCT_NAME}.app`)]);
    symlinkSync("/Applications", path.join(stage, "Applications"));

    const outputName = "mawam-desktop-macos-amd64.dmg";
    const outputPath = path.join(outDirAbs, outputName);
    rmSync(outputPath, { force: true });
    log("Creating UDZO disk image with hdiutil");
    run("hdiutil", [
      "create",
      "-volname",
      PRODUCT_NAME,
      "-srcfolder",
      stage,
      "-ov",
      "-format",
      "UDZO",
      outputPath,
    ]);
    if (!existsSync(outputPath)) throw new Error(`hdiutil did not create ${outputPath}`);
    log(`Created ${outputPath}`);
    return { asset: outputName, path: outputPath, appPath };
  } finally {
    if (!process.env.MAWAM_KEEP_PACKAGE_TEMP) rmSync(temp, { recursive: true, force: true });
  }
}

export { BUNDLE_ID, DESKTOP_BIN, CLI_BIN, SCRIPTS_DIR, chmodSync };
