package sandboxd

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

func (s *ToolchainStore) installVideoToolchain(ctx context.Context, stateMap map[string]toolchainState, targetVer string) error {
	// Ensure nodejs runtime is present first (without re-locking s.mu).
	if !s.isInstalledOnDisk("nodejs", toolchainState{Installed: nodeJSVersion}) {
		nodeVer := s.resolveTargetVersion(ctx, "nodejs", s.catalog["nodejs"])
		if err := s.installNodeJS(ctx, nodeVer); err != nil {
			return fmt.Errorf("ensure nodejs for video toolchain: %w", err)
		}
		stateMap["nodejs"] = toolchainState{Installed: nodeVer}
	}

	installCtx, cancel := context.WithTimeout(ctx, 12*time.Minute)
	defer cancel()

	videoRoot := s.stackDir("video")
	cacheDir := filepath.Join(videoRoot, ".cache")
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return err
	}

	remotionVer := "^4.0.0"
	if targetVer != "" && targetVer != "4.0" {
		remotionVer = targetVer
	}
	pkgJSON := fmt.Sprintf(`{
  "name": "masih-awam-toolchain-video",
  "private": true,
  "dependencies": {
    "remotion": %q,
    "@remotion/renderer": %q,
    "@remotion/cli": %q,
    "playwright-core": "^1.49.0"
  }
}
`, remotionVer, remotionVer, remotionVer)
	if err := os.WriteFile(filepath.Join(videoRoot, "package.json"), []byte(pkgJSON), 0o644); err != nil {
		return err
	}

	if _, err := os.Stat(filepath.Join(videoRoot, "sysroot", "usr", "lib")); err != nil {
		if err := s.installVideoSysroot(installCtx, videoRoot); err != nil {
			return err
		}
	}

	nodeBinDir := filepath.Join(s.stackDir("nodejs"), "runtime", "bin")
	npmBin := filepath.Join(nodeBinDir, "npm")
	npxBin := filepath.Join(nodeBinDir, "npx")
	npmCacheDir := filepath.Join(cacheDir, "npm")
	_ = os.MkdirAll(npmCacheDir, 0o755)
	sysrootDir := filepath.Join(videoRoot, "sysroot")

	env := []string{
		"PATH=" + nodeBinDir + ":/usr/local/bin:/usr/bin:/bin",
		"HOME=" + cacheDir,
		"NPM_CONFIG_CACHE=" + npmCacheDir,
		"LD_LIBRARY_PATH=" + videoSysrootLDLibraryPath(sysrootDir),
		"FONTCONFIG_PATH=" + filepath.Join(sysrootDir, "etc", "fonts"),
	}

	var npmOut bytes.Buffer
	npmCmd := exec.CommandContext(installCtx, npmBin, "install", "--no-audit", "--no-fund", "--no-package-lock")
	npmCmd.Dir = videoRoot
	npmCmd.Env = env
	npmCmd.Stdout = &npmOut
	npmCmd.Stderr = &npmOut
	if err := npmCmd.Run(); err != nil {
		return fmt.Errorf("npm install video toolchain: %w (%s)", err, npmOut.String())
	}

	var browserOut bytes.Buffer
	browserCmd := exec.CommandContext(installCtx, npxBin, "--no-install", "remotion", "browser", "ensure")
	browserCmd.Dir = videoRoot
	browserCmd.Env = env
	browserCmd.Stdout = &browserOut
	browserCmd.Stderr = &browserOut
	if err := browserCmd.Run(); err != nil {
		return fmt.Errorf("remotion browser ensure: %w (%s)", err, browserOut.String())
	}
	return nil
}

func videoSysrootLDLibraryPath(sysrootDir string) string {
	return strings.Join([]string{
		filepath.Join(sysrootDir, "usr", "lib", "x86_64-linux-gnu"),
		filepath.Join(sysrootDir, "lib", "x86_64-linux-gnu"),
		filepath.Join(sysrootDir, "usr", "lib", "aarch64-linux-gnu"),
		filepath.Join(sysrootDir, "lib", "aarch64-linux-gnu"),
		filepath.Join(sysrootDir, "usr", "lib"),
		filepath.Join(sysrootDir, "lib"),
	}, ":")
}

// videoSysrootFontEnv tells fontconfig where the sysroot's fonts are. Its fonts.conf names /usr/share/fonts, which in the sandbox
// is a path of the container, not of the sysroot that holds the fonts; with FONTCONFIG_SYSROOT every path of the configuration is
// read under the sysroot. Without it Chromium has no font at all and dies, with no message, the moment a page has an input, a
// textarea or a select (a page of plain text and buttons renders), which made every screen with a form fail the browser check.
func videoSysrootFontEnv(sysrootDir string) []string {
	return []string{
		"FONTCONFIG_PATH=" + filepath.Join(sysrootDir, "etc", "fonts"),
		"FONTCONFIG_SYSROOT=" + sysrootDir,
	}
}

func (s *ToolchainStore) installVideoSysroot(ctx context.Context, videoRoot string) error {
	sysrootDir := filepath.Join(videoRoot, "sysroot")
	_ = os.RemoveAll(sysrootDir)
	if err := os.MkdirAll(sysrootDir, 0o755); err != nil {
		return err
	}
	if runtime.GOOS != "linux" {
		return nil
	}
	if _, err := exec.LookPath("apt-get"); err != nil {
		return nil
	}
	if _, err := os.Stat("/var/lib/dpkg/status"); err != nil {
		return nil
	}

	workDir, err := os.MkdirTemp("", "apt-video-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(workDir) }()

	script := `set -eu
mkdir -p "$WORK/state/lists/partial" "$WORK/cache/archives/partial" "$WORK/debs" "$WORK/empty"
APT_OPTS="-o Dir::Etc::Parts=$WORK/empty -o Dir::State=$WORK/state -o Dir::State::Lists=$WORK/state/lists -o Dir::Cache=$WORK/cache -o Dir::Cache::archives=$WORK/cache/archives -o Dir::State::status=/var/lib/dpkg/status"
apt-get $APT_OPTS update -qq
ROOT_PKGS="libnss3 libnspr4 libatk1.0-0 libatk-bridge2.0-0 libcups2 libdrm2 libxkbcommon0 libxcomposite1 libxdamage1 libxfixes3 libxrandr2 libgbm1 libasound2 libpango-1.0-0 libcairo2 libdbus-1-3 libexpat1 libfontconfig1 libglib2.0-0 libx11-6 libx11-xcb1 libxcb1 libxcursor1 libxext6 libxi6 libxrender1 libxss1 libxtst6 fonts-liberation"
ALL_PKGS=$(apt-cache $APT_OPTS depends --recurse --no-recommends --no-suggests --no-conflicts --no-breaks --no-replaces --no-enhances $ROOT_PKGS \
  | awk '/^[a-zA-Z0-9]/ { print $1 } /Depends:/ { pkg=$NF; if (pkg !~ /^</ && pkg !~ /:/) print pkg }' \
  | sort -u)
INSTALLED=$(dpkg-query -W -f='${Package}\n' 2>/dev/null | sort -u)
TO_DL=""
for p in $ALL_PKGS; do
  if ! printf '%s\n' "$INSTALLED" | grep -qx "$p"; then
    CAND=$(apt-cache $APT_OPTS policy "$p" 2>/dev/null | awk '/Candidate:/ { print $2; exit }')
    if [ -n "$CAND" ] && [ "$CAND" != "(none)" ]; then
      TO_DL="$TO_DL $p"
    fi
  fi
done
cd "$WORK/debs"
if [ -n "$TO_DL" ]; then
  apt-get $APT_OPTS download $TO_DL >/dev/null
  for deb in *.deb; do
    dpkg-deb -x "$deb" "$SYSROOT"
  done
fi
`
	var out bytes.Buffer
	cmd := exec.CommandContext(ctx, "sh", "-c", script)
	cmd.Env = []string{
		"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin",
		"WORK=" + workDir,
		"SYSROOT=" + sysrootDir,
	}
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("install chromium shared libraries: %w (%s)", err, out.String())
	}
	return nil
}

// allExist reports whether every path exists.
func allExist(paths ...string) bool {
	for _, p := range paths {
		if _, err := os.Stat(p); err != nil {
			return false
		}
	}
	return true
}

// EnsureFrontendPackages ensures React and Vite packages are installed into the nodejs toolchain directory.
func (s *ToolchainStore) EnsureFrontendPackages(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	stackRoot := s.stackDir("nodejs")
	// A toolchain installed before a package joined the list is topped up with it.
	requiredDirs := make([]string, 0, len(toolchain.NodeFrontendPackages))
	for _, pkg := range toolchain.NodeFrontendPackages {
		requiredDirs = append(requiredDirs, filepath.Join(stackRoot, "node_modules", filepath.FromSlash(pkg)))
	}
	if allExist(requiredDirs...) {
		return nil
	}

	npmBin := filepath.Join(stackRoot, "runtime", "bin", "npm")
	if _, err := os.Stat(npmBin); err != nil {
		return ErrToolchainNotInstalled
	}

	installCtx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()

	// Install on the persistent state volume, not /tmp: /tmp is a memory-backed tmpfs and counts toward the
	// sandbox memory limit, so a big npm install there gets the process OOM-killed.
	scratchRoot := filepath.Join(s.dir, "tmp")
	if err := os.MkdirAll(scratchRoot, 0o755); err != nil {
		return err
	}
	tmpInstallDir, err := os.MkdirTemp(scratchRoot, "fe-deps-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmpInstallDir) }()

	pkgJSON := "{\n  \"name\": \"masih-awam-toolchain-react\",\n  \"private\": true,\n  \"dependencies\": {\n" +
		toolchain.PackageJSONDeps(false, toolchain.NodeFrontendPackages) + "\n  }\n}\n"
	if err := os.WriteFile(filepath.Join(tmpInstallDir, "package.json"), []byte(pkgJSON), 0o644); err != nil {
		return err
	}

	npmCacheDir, err := os.MkdirTemp(scratchRoot, "fe-cache-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(npmCacheDir) }()

	var npmOut bytes.Buffer
	npmCmd := exec.CommandContext(installCtx, npmBin, "install", "--no-audit", "--no-fund", "--no-package-lock")
	npmCmd.Dir = tmpInstallDir
	npmCmd.Env = []string{
		"PATH=" + filepath.Join(stackRoot, "runtime", "bin") + ":/usr/local/bin:/usr/bin:/bin",
		"HOME=" + tmpInstallDir,
		"NPM_CONFIG_CACHE=" + npmCacheDir,
	}
	npmCmd.Stdout = &npmOut
	npmCmd.Stderr = &npmOut
	if err := npmCmd.Run(); err != nil {
		return fmt.Errorf("npm install frontend packages: %w (%s)", err, npmOut.String())
	}

	srcNM := filepath.Join(tmpInstallDir, "node_modules")
	dstNM := filepath.Join(stackRoot, "node_modules")
	if err := os.MkdirAll(dstNM, 0o755); err != nil {
		return err
	}
	if err := mergeDirNoClobber(srcNM, dstNM); err != nil {
		return fmt.Errorf("merge frontend packages: %w", err)
	}
	return nil
}

func mergeDirNoClobber(src, dst string) error {
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		srcPath := filepath.Join(src, entry.Name())
		dstPath := filepath.Join(dst, entry.Name())
		if _, statErr := os.Lstat(dstPath); statErr == nil {
			if entry.IsDir() {
				if err := mergeDirNoClobber(srcPath, dstPath); err != nil {
					return err
				}
			}
			continue
		}
		if renameErr := os.Rename(srcPath, dstPath); renameErr == nil {
			continue
		}
		if entry.IsDir() {
			if err := os.MkdirAll(dstPath, 0o755); err != nil {
				return err
			}
			if err := mergeDirNoClobber(srcPath, dstPath); err != nil {
				return err
			}
			continue
		}
		if entry.Type()&os.ModeSymlink != 0 {
			target, err := os.Readlink(srcPath)
			if err != nil {
				return err
			}
			if err := os.Symlink(target, dstPath); err != nil {
				return err
			}
			continue
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if err := copyFile(srcPath, dstPath, info.Mode().Perm()); err != nil {
			return err
		}
	}
	return nil
}
