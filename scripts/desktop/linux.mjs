import {
  chmodSync,
  copyFileSync,
  existsSync,
  lstatSync,
  mkdirSync,
  readFileSync,
  readdirSync,
  renameSync,
  rmSync,
  statSync,
  writeFileSync,
} from "node:fs";
import path from "node:path";
import process from "node:process";
import {
  APPIMAGE_TOOLS,
  CLI_BIN,
  DESKTOP_BIN,
  PRODUCT_SLUG,
  REPO_ROOT,
  SCRIPTS_DIR,
  buildCliBinary,
  buildDesktopBinary,
  copyExecutable,
  ensureDownloaded,
  ensureIcons,
  normalizeVersion,
  run,
  toolsCacheDir,
  wails3Binary,
  workspaceTempDir,
} from "./common.mjs";

const HELPER_NAMES = new Set(["WebKitWebProcess", "WebKitNetworkProcess", "WebKitGPUProcess", "libwebkit2gtkinjectedbundle.so", "libwebkitgtkinjectedbundle.so"]);

function findFilesByName(roots, names) {
  const found = [];
  const seenDirs = new Set();
  const walk = (dir, depth) => {
    if (depth > 7) return;
    let real = dir;
    try {
      real = lstatSync(dir).isSymbolicLink() ? dir : dir;
    } catch {
      return;
    }
    if (seenDirs.has(real)) return;
    seenDirs.add(real);
    let entries;
    try {
      entries = readdirSync(dir, { withFileTypes: true });
    } catch {
      return;
    }
    for (const entry of entries) {
      const full = path.join(dir, entry.name);
      if (entry.isDirectory()) walk(full, depth + 1);
      else if (names.has(entry.name)) found.push(full);
    }
  };
  for (const root of roots) walk(root, 0);
  return [...new Set(found)].sort();
}

function findWebKitFiles() {
  const files = findFilesByName(["/usr/lib", "/usr/lib64", "/usr/libexec"], HELPER_NAMES);
  const missing = ["WebKitWebProcess", "WebKitNetworkProcess", "libwebkit2gtkinjectedbundle.so"].filter(
    (name) => !files.some((file) => path.basename(file) === name),
  );
  if (missing.length > 0) {
    throw new Error(`unable to locate WebKitGTK 4.1 runtime files: ${missing.join(", ")}`);
  }
  return files;
}

function copyWebKitFiles(appDir, files) {
  const helperDirs = new Set();
  for (const file of files) {
    const relative = file.replace(/^\/+/, "");
    const destination = path.join(appDir, relative);
    mkdirSync(path.dirname(destination), { recursive: true });
    copyFileSync(file, destination);
    if (path.basename(file).startsWith("WebKit") && path.basename(file) !== "libwebkit2gtkinjectedbundle.so") {
      helperDirs.add(path.dirname(file));
    }
  }
  return [...helperDirs].sort();
}

function replaceAllBuffer(haystack, needle, replacement) {
  let changed = false;
  if (needle.length === 0 || haystack.length < needle.length) return { buffer: haystack, changed };
  const chunks = [];
  let start = 0;
  for (;;) {
    const index = haystack.indexOf(needle, start);
    if (index === -1) break;
    chunks.push(haystack.subarray(start, index), replacement);
    start = index + needle.length;
    changed = true;
  }
  if (!changed) return { buffer: haystack, changed };
  chunks.push(haystack.subarray(start));
  return { buffer: Buffer.concat(chunks), changed };
}

function relocateWebKitHelpers(appDir, helperDirs) {
  const libDir = path.join(appDir, "usr", "lib");
  const libs = readdirSync(libDir).filter((name) => name.startsWith("libwebkit") && name.includes("gtk-") && name.includes(".so"));
  const originals = libs.map((name) => readFileSync(path.join(libDir, name)));
  const patched = originals.map((buffer) => Buffer.from(buffer));
  for (const dir of helperDirs) {
    const absolute = Buffer.from(`${dir}\0`, "utf8");
    let relative = Buffer.from(`././${path.basename(dir)}/`, "utf8");
    if (relative.length >= absolute.length) throw new Error(`WebKit helper directory ${dir} is too short to relocate`);
    relative = Buffer.concat([relative, Buffer.alloc(absolute.length - relative.length)]);
    let referenced = false;
    for (let i = 0; i < patched.length; i += 1) {
      const result = replaceAllBuffer(patched[i], absolute, relative);
      patched[i] = result.buffer;
      if (result.changed) referenced = true;
    }
    if (!referenced) continue;
    const target = path.join(libDir, path.basename(dir));
    const source = path.join(appDir, dir.replace(/^\/+/, ""));
    if (target !== source && existsSync(source)) renameSync(source, target);
  }
  let relocated = false;
  for (let i = 0; i < libs.length; i += 1) {
    if (patched[i].equals(originals[i])) continue;
    const libPath = path.join(libDir, libs[i]);
    writeFileSync(libPath, patched[i], { mode: statSync(libPath).mode });
    relocated = true;
  }
  if (!relocated) throw new Error("no bundled WebKit library referenced the WebKit helper directories");
}

export async function packageLinux({ version, revision, outDir, cliBinary, verbose = true }) {
  if (process.platform !== "linux") throw new Error("Linux AppImage packaging requires a Linux host");
  const outDirAbs = path.resolve(outDir);
  mkdirSync(outDirAbs, { recursive: true });
  const temp = workspaceTempDir("mawam-appimage-");
  const log = verbose ? (line) => process.stdout.write(`${line}\n`) : () => {};
  try {
    const wails3 = wails3Binary();
    const icons = ensureIcons(path.join(temp, "icons"), wails3);
    const linuxIcons = readdirSync(icons.linuxDir).sort();
    const largestIconName = linuxIcons.find((name) => name.startsWith("512x512")) || linuxIcons[linuxIcons.length - 1];
    if (!largestIconName) throw new Error("icon generation produced no Linux PNG icons");

    const desktopBinary = path.join(temp, "mawam-desktop");
    const cliBinaryPath = cliBinary
      ? path.resolve(cliBinary)
      : buildCliBinary({ outFile: path.join(temp, "mawam"), version, revision, goos: "linux" });
    buildDesktopBinary({
      outFile: desktopBinary,
      version,
      revision,
      goos: "linux",
      env: { CGO_ENABLED: "1" },
    });

    const appDir = path.join(temp, "mawam-desktop.AppDir");
    const iconFile = path.join(appDir, `${PRODUCT_SLUG}.png`);
    mkdirSync(path.join(appDir, "usr", "bin"), { recursive: true });
    mkdirSync(path.join(appDir, "usr", "share", "applications"), { recursive: true });
    mkdirSync(path.join(appDir, "usr", "share", "icons", "hicolor", "256x256", "apps"), { recursive: true });
    mkdirSync(path.join(appDir, "usr", "lib"), { recursive: true });
    copyExecutable(desktopBinary, path.join(appDir, "usr", "bin", DESKTOP_BIN));
    copyExecutable(cliBinaryPath, path.join(appDir, "usr", "bin", CLI_BIN));
    copyFileSync(path.join(icons.linuxDir, largestIconName), iconFile);
    copyFileSync(path.join(icons.linuxDir, largestIconName), path.join(appDir, ".DirIcon"));
    copyFileSync(path.join(icons.linuxDir, largestIconName), path.join(appDir, "usr", "share", "icons", "hicolor", "256x256", "apps", `${PRODUCT_SLUG}.png`));
    const desktopFile = path.join(SCRIPTS_DIR, "resources", "desktop-entry.desktop");
    copyFileSync(desktopFile, path.join(appDir, `${PRODUCT_SLUG}.desktop`));
    copyFileSync(desktopFile, path.join(appDir, "usr", "share", "applications", `${PRODUCT_SLUG}.desktop`));
    copyFileSync(path.join(SCRIPTS_DIR, "resources", "app-run.sh"), path.join(appDir, "AppRun"));
    chmodSync(path.join(appDir, "AppRun"), 0o755);

    const webkitFiles = findWebKitFiles();
    const helperDirs = copyWebKitFiles(appDir, webkitFiles);
    log(`Staged ${webkitFiles.length} WebKitGTK helper files`);

    const cache = toolsCacheDir();
    const linuxdeploy = await ensureDownloaded(
      APPIMAGE_TOOLS.linuxdeploy.url,
      path.join(cache, `linuxdeploy-x86_64-${APPIMAGE_TOOLS.linuxdeploy.version}.AppImage`),
      APPIMAGE_TOOLS.linuxdeploy.sha256,
    );
    const appimagetool = await ensureDownloaded(
      APPIMAGE_TOOLS.appimagetool.url,
      path.join(cache, `appimagetool-x86_64-${APPIMAGE_TOOLS.appimagetool.version}.AppImage`),
      APPIMAGE_TOOLS.appimagetool.sha256,
    );
    const pluginDir = path.join(temp, "plugins");
    mkdirSync(pluginDir, { recursive: true });
    const pluginPath = path.join(pluginDir, "linuxdeploy-plugin-gtk.sh");
    copyFileSync(path.join(SCRIPTS_DIR, "resources", "linuxdeploy-plugin-gtk.sh"), pluginPath);
    chmodSync(pluginPath, 0o755);

    const outputName = "mawam-desktop-linux-amd64.AppImage";
    const env = {
      PATH: `${pluginDir}:${process.env.PATH ?? ""}`,
      DEPLOY_GTK_VERSION: "3",
      NO_STRIP: "1",
    };
    log("Deploying GTK3/WebKitGTK 4.1 runtime with pinned linuxdeploy");
    run(linuxdeploy, ["--appimage-extract-and-run", "--appdir", appDir, "--plugin", "gtk"], { cwd: temp, env });
    relocateWebKitHelpers(appDir, helperDirs);
    // Certain glibc/OpenSSL-adjacent crypto providers (for example libleancrypto)
    // are post-processed by linuxdeploy in a way that crashes WebKit helper
    // processes when mixed with the bundled stack. They are optional TLS ABI
    // providers, so let the target system's already-required libgnutls resolve
    // its matching ABI provider instead of shipping a mismatched copy.
    const libDir = path.join(appDir, "usr", "lib");
    for (const entry of readdirSync(libDir)) {
      if (/^libleancrypto.*\.so/.test(entry)) rmSync(path.join(libDir, entry), { force: true });
    }
    const finalPath = path.join(outDirAbs, outputName);
    rmSync(finalPath, { force: true });
    log("Packing AppImage with pinned appimagetool");
    run(appimagetool, ["--appimage-extract-and-run", "--no-appstream", appDir, finalPath], {
      cwd: temp,
      env: { ...process.env, ARCH: "x86_64" },
    });
    if (!existsSync(finalPath)) throw new Error("appimagetool did not produce the AppImage");
    chmodSync(finalPath, 0o755);
    log(`Created ${finalPath}`);
    return { asset: outputName, path: finalPath };
  } finally {
    if (!process.env.MAWAM_KEEP_PACKAGE_TEMP) rmSync(temp, { recursive: true, force: true });
  }
}
