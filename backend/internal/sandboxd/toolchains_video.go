package sandboxd

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/dependency"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

type videoPaths struct {
	Browser string
	FFmpeg  string
	FFprobe string
}

func videoCompositorPackage(goos, goarch string) (string, error) {
	switch goos + "/" + goarch {
	case "linux/amd64":
		return "@remotion/compositor-linux-x64-gnu", nil
	case "darwin/amd64":
		return "@remotion/compositor-darwin-x64", nil
	default:
		return "", fmt.Errorf("%w: Remotion compositor is not pinned for %s/%s", ErrTrustPinMissing, goos, goarch)
	}
}

func videoExecutablePaths(videoRoot, goos, goarch string) (videoPaths, error) {
	pin, err := chromeHeadlessShellPin(goos, goarch)
	if err != nil {
		return videoPaths{}, err
	}
	binName := "chrome-headless-shell"
	if goos == "windows" {
		binName += ".exe"
	}
	compositorPkg, err := videoCompositorPackage(goos, goarch)
	if err != nil {
		return videoPaths{}, err
	}
	compDir := filepath.Join(videoRoot, "node_modules", filepath.FromSlash(compositorPkg))
	return videoPaths{
		Browser: filepath.Join(videoRoot, ".browser", "chrome-headless-shell-"+pin.Platform, binName),
		FFmpeg:  filepath.Join(compDir, "ffmpeg"),
		FFprobe: filepath.Join(compDir, "ffprobe"),
	}, nil
}

func (s *ToolchainStore) stageVideoToolchain(ctx context.Context, targetVer string) (string, string, error) {
	dependency.ReportPhase(ctx, dependency.PhasePreflight)
	if targetVer != pinnedVideoVersion {
		return "", "", fmt.Errorf("%w: video target %s is not the reviewed Remotion %s", ErrTrustPinMissing, targetVer, pinnedVideoVersion)
	}
	if len(videoPackageJSON) == 0 || len(videoPackageLock) == 0 {
		return "", "", fmt.Errorf("%w: reviewed video dependency lock manifest is missing", ErrTrustPinMissing)
	}
	goos, goarch := s.currentPlatform()
	pin, err := chromeHeadlessShellPin(goos, goarch)
	if err != nil {
		return "", "", err
	}
	if _, err := videoCompositorPackage(goos, goarch); err != nil {
		return "", "", err
	}
	if err := s.ensureManagedNode(ctx); err != nil {
		return "", "", err
	}
	dependency.ReportPhase(ctx, dependency.PhaseSource)
	dependency.ReportEvent(ctx, "info", fmt.Sprintf("Installing pinned Remotion %s dependencies and Chrome Headless Shell %s", pinnedVideoVersion, chromeHeadlessShellRev))
	toolchainsRoot := filepath.Join(s.dir, "toolchains")
	stagingDir := filepath.Join(toolchainsRoot, ".staging-video-"+randHex(6))
	if err := os.MkdirAll(stagingDir, 0o755); err != nil {
		return "", "", fmt.Errorf("%w: %v", ErrToolchainStateWrite, err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = removeAllForce(stagingDir)
		}
	}()
	if err := s.runReviewedNpmCI(ctx, stagingDir, s.stackDir("nodejs"), videoPackageJSON, videoPackageLock, "video"); err != nil {
		return "", "", err
	}
	if err := verifyVideoPackageLockInstall(stagingDir); err != nil {
		return "", "", err
	}
	dependency.ReportPhase(ctx, dependency.PhaseDownload)
	tmpF, err := scratchTempFile(s, "chrome-headless-shell-*.zip")
	if err != nil {
		return "", "", err
	}
	tmpZip := tmpF.Name()
	_ = tmpF.Close()
	defer func() { _ = os.Remove(tmpZip) }()
	if err := downloadPinnedAsset(ctx, s.downloadHTTPClient(), pin, tmpZip, maxVideoBrowserZipBytes); err != nil {
		return "", "", err
	}
	dependency.ReportPhase(ctx, dependency.PhaseChecksum)
	dependency.ReportEvent(ctx, "info", "Verified SHA-256 for "+pin.Name)
	dependency.ReportPhase(ctx, dependency.PhaseExtract)
	browserRoot := filepath.Join(stagingDir, ".browser")
	if err := extractZipSafely(tmpZip, browserRoot, maxVideoExtractedBytes); err != nil {
		return "", "", err
	}
	paths, err := videoExecutablePaths(stagingDir, goos, goarch)
	if err != nil {
		return "", "", err
	}
	if info, statErr := os.Stat(paths.Browser); statErr != nil || info.IsDir() {
		return "", "", fmt.Errorf("%w: Chrome Headless Shell executable missing after extraction", ErrToolchainVerify)
	}
	if err := os.Chmod(paths.Browser, 0o755); err != nil {
		return "", "", fmt.Errorf("%w: %v", ErrToolchainStateWrite, err)
	}
	if goos == "linux" {
		dependency.ReportPhase(ctx, dependency.PhaseDependencies)
		sysrootDir := filepath.Join(stagingDir, "sysroot")
		hasApt := true
		for _, tool := range []string{"apt-get", "dpkg-deb", "dpkg-query"} {
			if _, lookErr := exec.LookPath(tool); lookErr != nil {
				hasApt = false
			}
		}
		if hasApt {
			if _, statErr := os.Stat("/var/lib/dpkg/status"); statErr == nil {
				dependency.ReportEvent(ctx, "info", "Provisioning Linux Chromium shared libraries into an isolated verified sysroot (no sudo or host package changes).")
				if err := s.installVideoSysroot(ctx, sysrootDir); err != nil {
					return "", "", err
				}
			} else {
				hasApt = false
			}
		}
		if !hasApt {
			dependency.ReportEvent(ctx, "warn", "packaged apt/dpkg metadata is unavailable; relying on the host Linux runtime libraries, verified by the real Chromium render health check.")
		}
	}
	dependency.ReportPhase(ctx, dependency.PhaseHealth)
	if err := verifyVideoHealth(ctx, stagingDir, s.stackDir("nodejs"), targetVer); err != nil {
		return "", "", err
	}
	revID := "rev-" + randHex(6)
	if err := s.writeRevisionMeta(stagingDir, targetVer, nil, revID, true, targetVer, nowRFC3339()); err != nil {
		return "", "", fmt.Errorf("%w: %v", ErrToolchainStateWrite, err)
	}
	committed = true
	return stagingDir, revID, nil
}

func verifyVideoPackageLockInstall(dir string) error {
	for pkg, want := range map[string]string{
		"remotion":           pinnedVideoVersion,
		"@remotion/renderer": pinnedVideoVersion,
		"@remotion/cli":      pinnedVideoVersion,
		"playwright-core":    pinnedPlaywrightVersion,
	} {
		if err := packageVersionCheck(dir, pkg, want); err != nil {
			return err
		}
	}
	// Every installed Remotion package must match the one reviewed version.
	remotionDir := filepath.Join(dir, "node_modules", "@remotion")
	entries, err := os.ReadDir(remotionDir)
	if err != nil {
		return fmt.Errorf("%w: Remotion package directory missing", ErrToolchainVerify)
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		ver := readPackageVersion(filepath.Join(remotionDir, e.Name(), "package.json"))
		if ver != "" && ver != pinnedVideoVersion {
			return fmt.Errorf("%w: @remotion/%s version %s does not match reviewed %s", ErrToolchainVerify, e.Name(), ver, pinnedVideoVersion)
		}
	}
	return nil
}

func extractZipSafely(zipPath, dstDir string, maxBytes int64) error {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return fmt.Errorf("%w: open browser archive: %v", ErrToolchainExtract, err)
	}
	defer func() { _ = zr.Close() }()
	if len(zr.File) > 5000 {
		return fmt.Errorf("%w: browser archive has too many entries (%d)", ErrToolchainExtractUnsafe, len(zr.File))
	}
	if err := os.MkdirAll(dstDir, 0o755); err != nil {
		return fmt.Errorf("%w: %v", ErrToolchainStateWrite, err)
	}
	cleanRoot := filepath.Clean(dstDir)
	rootPrefix := cleanRoot + string(os.PathSeparator)
	var total int64
	for _, f := range zr.File {
		name := filepath.ToSlash(f.Name)
		if strings.HasPrefix(name, "/") || strings.Contains(name, "..") {
			return fmt.Errorf("%w: unsafe archive path %q", ErrToolchainExtractUnsafe, f.Name)
		}
		target := filepath.Join(cleanRoot, filepath.FromSlash(name))
		if target != cleanRoot && !strings.HasPrefix(target, rootPrefix) {
			return fmt.Errorf("%w: archive path escapes root %q", ErrToolchainExtractUnsafe, f.Name)
		}
		mode := f.Mode()
		if mode&os.ModeSymlink != 0 || (!mode.IsDir() && !mode.IsRegular()) {
			return fmt.Errorf("%w: unsupported archive entry type %q", ErrToolchainExtractUnsafe, f.Name)
		}
		if f.FileInfo().IsDir() || strings.HasSuffix(name, "/") {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return fmt.Errorf("%w: %v", ErrToolchainStateWrite, err)
			}
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return fmt.Errorf("%w: %v", ErrToolchainExtract, err)
		}
		remaining := maxBytes - total
		if remaining < 0 {
			_ = rc.Close()
			return fmt.Errorf("%w: browser archive exceeds extracted size bound", ErrToolchainExtractUnsafe)
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			_ = rc.Close()
			return fmt.Errorf("%w: %v", ErrToolchainStateWrite, err)
		}
		perm := mode.Perm()
		if perm == 0 {
			perm = 0o644
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm)
		if err != nil {
			_ = rc.Close()
			return fmt.Errorf("%w: %v", ErrToolchainStateWrite, err)
		}
		n, copyErr := io.Copy(out, io.LimitReader(rc, remaining+1))
		closeErr := out.Close()
		_ = rc.Close()
		if copyErr != nil {
			return fmt.Errorf("%w: %v", ErrToolchainExtract, copyErr)
		}
		if closeErr != nil {
			return fmt.Errorf("%w: %v", ErrToolchainStateWrite, closeErr)
		}
		total += n
		if total > maxBytes {
			return fmt.Errorf("%w: browser archive exceeds extracted size bound", ErrToolchainExtractUnsafe)
		}
	}
	return nil
}

func verifyVideoHealth(ctx context.Context, dir, nodeStackDir, expected string) error {
	if err := verifyVideoPackageLockInstall(dir); err != nil {
		return err
	}
	goos, goarch := runtime.GOOS, runtime.GOARCH
	paths, err := videoExecutablePaths(dir, goos, goarch)
	if err != nil {
		return err
	}
	for _, p := range []string{paths.Browser, paths.FFmpeg, paths.FFprobe} {
		if info, statErr := os.Stat(p); statErr != nil || info.IsDir() {
			return fmt.Errorf("%w: required video executable missing: %s", ErrToolchainVerify, filepath.Base(p))
		}
	}
	nodeBin := filepath.Join(nodeStackDir, "runtime", "bin", "node")
	if info, err := os.Stat(nodeBin); err != nil || info.IsDir() {
		return fmt.Errorf("%w: managed Node.js binary missing for video health check", ErrToolchainVerify)
	}
	sysrootDir := filepath.Join(dir, "sysroot")
	home, tmp, cleanup, err := prepareProbeDirs()
	if err != nil {
		return fmt.Errorf("%w: %v", ErrToolchainVerify, err)
	}
	defer cleanup()
	baseEnv := videoRuntimeEnv(nodeStackDir, dir, paths, home, tmp)
	// Verify exact binary versions first.
	for _, check := range []struct {
		bin  string
		args []string
		want string
	}{
		{paths.Browser, []string{"--version"}, chromeHeadlessShellRev},
		{paths.FFmpeg, []string{"-version"}, ""},
		{paths.FFprobe, []string{"-version"}, ""},
	} {
		out, runErr := boundedCommand(ctx, 20*time.Second, check.bin, check.args, baseEnv, dir)
		if runErr != nil {
			return fmt.Errorf("%w: %s health probe failed: %v (%s)", ErrToolchainVerify, filepath.Base(check.bin), runErr, dependency.SanitizeText(out))
		}
		if check.want != "" && !strings.Contains(out, check.want) {
			return fmt.Errorf("%w: %s version output did not include reviewed %s", ErrToolchainVerify, filepath.Base(check.bin), check.want)
		}
	}
	// Real bounded tiny render fixture using the actual staged Chromium, Playwright, and FFmpeg.
	jobDir, err := os.MkdirTemp(tmp, "video-health-*")
	if err != nil {
		return fmt.Errorf("%w: %v", ErrToolchainVerify, err)
	}
	if err := os.Chmod(jobDir, 0o700); err != nil {
		return fmt.Errorf("%w: %v", ErrToolchainVerify, err)
	}
	html := `<!doctype html><html><body style="margin:0;background:#fff;font-family:sans-serif"><form style="padding:12px"><h1>Health 你好</h1><input value="field"/><button>OK</button></form></body></html>`
	if err := os.WriteFile(filepath.Join(jobDir, "scene_000.html"), []byte(html), 0o644); err != nil {
		return fmt.Errorf("%w: %v", ErrToolchainVerify, err)
	}
	manifest, _ := json.Marshal([]videoSceneManifestItem{{File: "scene_000.html", DurationS: 0.2}})
	if err := os.WriteFile(filepath.Join(jobDir, "scenes.json"), manifest, 0o644); err != nil {
		return fmt.Errorf("%w: %v", ErrToolchainVerify, err)
	}
	audioPath := filepath.Join(jobDir, "probe.wav")
	if err := writeProbeWAV(audioPath); err != nil {
		return fmt.Errorf("%w: write probe audio: %v", ErrToolchainVerify, err)
	}
	scriptPath := filepath.Join(jobDir, "render.mjs")
	if err := os.WriteFile(scriptPath, []byte(videoRenderScript), 0o644); err != nil {
		return fmt.Errorf("%w: %v", ErrToolchainVerify, err)
	}
	probeEnv := append(baseEnv,
		"VIDEO_TOOLCHAIN_DIR="+dir,
		"JOB_DIR="+jobDir,
		"VIDEO_WIDTH=320", "VIDEO_HEIGHT=180", "VIDEO_FPS=10",
		"VIDEO_FORMAT=mp4",
		"AUDIO_PATH="+audioPath,
	)
	probeCtx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(probeCtx, nodeBin, scriptPath)
	cmd.Dir = jobDir
	cmd.Env = probeEnv
	var out limitedBuffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	lim := DefaultBuildLimits()
	lim.CPUSeconds = 120
	lim.MaxFSizeMB = 256
	cleanupIso, isoErr := prepareIsolatedWorkloadWithOptions("video-health-probe", jobDir, cmd, SandboxOptions{
		ToolchainDir:   nodeStackDir,
		ExtraReadPaths: []string{dir},
		TmpDir:         tmp,
		IsolateNet:     true,
		Limits:         lim,
	})
	if isoErr != nil {
		return fmt.Errorf("%w: video health isolation failed: %v", ErrToolchainVerify, isoErr)
	}
	runErr := cmd.Run()
	cleanupIso()
	if runErr != nil {
		return fmt.Errorf("%w: tiny video render failed: %v (%s)", ErrToolchainVerify, runErr, dependency.SanitizeText(out.String()))
	}
	outPath := filepath.Join(jobDir, "out.mp4")
	info, err := os.Stat(outPath)
	if err != nil || info.Size() < 512 {
		return fmt.Errorf("%w: tiny video render produced no valid MP4", ErrToolchainVerify)
	}
	ffprobeOut, probeErr := boundedCommand(ctx, 20*time.Second, paths.FFprobe, []string{"-v", "error", "-show_entries", "stream=codec_type,width,height", "-of", "json", outPath}, baseEnv, jobDir)
	if probeErr != nil {
		return fmt.Errorf("%w: ffprobe of rendered media failed: %v (%s)", ErrToolchainVerify, probeErr, dependency.SanitizeText(ffprobeOut))
	}
	var probed struct {
		Streams []struct {
			CodecType string `json:"codec_type"`
			Width     int    `json:"width"`
			Height    int    `json:"height"`
		} `json:"streams"`
	}
	if err := json.Unmarshal([]byte(ffprobeOut), &probed); err != nil {
		return fmt.Errorf("%w: invalid ffprobe JSON", ErrToolchainVerify)
	}
	hasVideo, hasAudio := false, false
	for _, st := range probed.Streams {
		if st.CodecType == "video" && st.Width == 320 && st.Height == 180 {
			hasVideo = true
		}
		if st.CodecType == "audio" {
			hasAudio = true
		}
	}
	if !hasVideo || !hasAudio {
		return fmt.Errorf("%w: rendered media metadata missing video/audio streams (video=%v audio=%v)", ErrToolchainVerify, hasVideo, hasAudio)
	}
	_ = sysrootDir
	return nil
}

func writeProbeWAV(path string) error {
	const sampleRate = 8000
	const samples = 4000
	dataSize := samples * 2
	buf := bytes.NewBuffer(make([]byte, 0, 44+dataSize))
	buf.WriteString("RIFF")
	_ = binary.Write(buf, binary.LittleEndian, uint32(36+dataSize))
	buf.WriteString("WAVEfmt ")
	_ = binary.Write(buf, binary.LittleEndian, uint32(16))
	_ = binary.Write(buf, binary.LittleEndian, uint16(1))
	_ = binary.Write(buf, binary.LittleEndian, uint16(1))
	_ = binary.Write(buf, binary.LittleEndian, uint32(sampleRate))
	_ = binary.Write(buf, binary.LittleEndian, uint32(sampleRate*2))
	_ = binary.Write(buf, binary.LittleEndian, uint16(2))
	_ = binary.Write(buf, binary.LittleEndian, uint16(16))
	buf.WriteString("data")
	_ = binary.Write(buf, binary.LittleEndian, uint32(dataSize))
	for i := 0; i < samples; i++ {
		v := int16(2000)
		_ = binary.Write(buf, binary.LittleEndian, v)
	}
	return os.WriteFile(path, buf.Bytes(), 0o644)
}

func videoRuntimeEnv(nodeStackDir, videoRoot string, paths videoPaths, home, tmp string) []string {
	nodeBinDir := filepath.Join(nodeStackDir, "runtime", "bin")
	sysrootDir := filepath.Join(videoRoot, "sysroot")
	sysrootReady := false
	if info, err := os.Stat(filepath.Join(sysrootDir, "usr", "lib")); err == nil && info.IsDir() {
		sysrootReady = true
	}
	ldPath := ""
	if filepath.Dir(paths.FFmpeg) != "" {
		ldPath = filepath.Dir(paths.FFmpeg)
	}
	if sysrootReady {
		ldPath = ldPath + ":" + videoSysrootLDLibraryPath(sysrootDir)
	}
	env := []string{
		"PATH=" + nodeBinDir,
		"HOME=" + home,
		"TMPDIR=" + tmp,
		"TEMP=" + tmp,
		"TMP=" + tmp,
		"LANG=C.UTF-8",
		"NO_COLOR=1",
		"BROWSER_EXECUTABLE=" + paths.Browser,
		"FFMPEG_PATH=" + paths.FFmpeg,
		"FFPROBE_PATH=" + paths.FFprobe,
	}
	if ldPath != "" {
		env = append(env, "LD_LIBRARY_PATH="+ldPath)
		if runtime.GOOS == "darwin" {
			env = append(env, "DYLD_LIBRARY_PATH="+ldPath)
		}
	}
	if runtime.GOOS == "linux" && sysrootReady {
		env = append(env, videoSysrootFontEnv(sysrootDir)...)
	}
	return env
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

func (s *ToolchainStore) installVideoSysroot(ctx context.Context, sysrootDir string) error {
	if runtime.GOOS != "linux" {
		return nil
	}
	for _, tool := range []string{"apt-get", "dpkg-deb", "dpkg-query"} {
		if _, err := exec.LookPath(tool); err != nil {
			return fmt.Errorf("%w: Linux Chromium libraries require %s and an authenticated distro package source", ErrMissingPrerequisite, tool)
		}
	}
	if _, err := os.Stat("/var/lib/dpkg/status"); err != nil {
		return fmt.Errorf("%w: Linux Chromium libraries require /var/lib/dpkg/status metadata", ErrMissingPrerequisite)
	}
	if err := os.MkdirAll(sysrootDir, 0o755); err != nil {
		return fmt.Errorf("%w: %v", ErrToolchainStateWrite, err)
	}
	scratchRoot := filepath.Join(s.dir, "tmp")
	if err := os.MkdirAll(scratchRoot, 0o755); err != nil {
		return fmt.Errorf("%w: %v", ErrToolchainStateWrite, err)
	}
	workDir, err := os.MkdirTemp(scratchRoot, "apt-video-*")
	if err != nil {
		return fmt.Errorf("%w: %v", ErrToolchainStateWrite, err)
	}
	defer func() { _ = os.RemoveAll(workDir) }()
	sysrootCtx, cancel := context.WithTimeout(ctx, 8*time.Minute)
	defer cancel()
	script := `set -eu
mkdir -p "$WORK/state/lists/partial" "$WORK/cache/archives/partial" "$WORK/debs" "$WORK/empty"
APT_OPTS="-o Dir::Etc::Parts=$WORK/empty -o Dir::State=$WORK/state -o Dir::State::Lists=$WORK/state/lists -o Dir::Cache=$WORK/cache -o Dir::Cache::archives=$WORK/cache/archives -o Dir::State::status=/var/lib/dpkg/status -o APT::Get::AllowUnauthenticated=false"
apt-get $APT_OPTS update -qq
ROOT_CANDIDATES="libnss3 libnspr4 libatk1.0-0 libatk1.0-0t64 libatk-bridge2.0-0 libatk-bridge2.0-0t64 libcups2 libcups2t64 libdrm2 libxkbcommon0 libxcomposite1 libxdamage1 libxfixes3 libxrandr2 libgbm1 libasound2t64 libasound2 libpango-1.0-0 libcairo2 libdbus-1-3 libexpat1 libfontconfig1 libglib2.0-0 libx11-6 libx11-xcb1 libxcb1 libxcursor1 libxext6 libxi6 libxrender1 libxss1 libxtst6 fonts-liberation"
ROOT_PKGS=""
for p in $ROOT_CANDIDATES; do
  if apt-cache $APT_OPTS show "$p" >/dev/null 2>&1; then
    ROOT_PKGS="$ROOT_PKGS $p"
  fi
done
if [ -z "$ROOT_PKGS" ]; then
  echo "no supported Chromium runtime package metadata found" >&2
  exit 3
fi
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
if [ -z "$TO_DL" ]; then
  for p in $ROOT_PKGS; do TO_DL="$p"; break; done
fi
if [ -z "$TO_DL" ]; then
  echo "no packages selected for isolated sysroot" >&2; exit 3
fi
cd "$WORK/debs"
apt-get $APT_OPTS download $TO_DL >/dev/null
count=0
for deb in *.deb; do dpkg-deb -x "$deb" "$SYSROOT"; count=$((count+1)); done
if [ "$count" -eq 0 ]; then
  echo "no verified distro packages were extracted" >&2; exit 4
fi
if [ ! -d "$SYSROOT/usr/lib" ]; then
  for p in $ROOT_PKGS; do
    apt-get $APT_OPTS download "$p" >/dev/null || continue
    for deb in "$p"_*.deb; do [ -f "$deb" ] && dpkg-deb -x "$deb" "$SYSROOT"; done
    [ -d "$SYSROOT/usr/lib" ] && break
  done
fi
`
	var out limitedBuffer
	cmd := exec.CommandContext(sysrootCtx, "sh", "-c", script)
	cmd.Env = []string{
		"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin",
		"WORK=" + workDir,
		"SYSROOT=" + sysrootDir,
		"DEBIAN_FRONTEND=noninteractive",
		"LC_ALL=C.UTF-8",
	}
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && (exitErr.ExitCode() == 3 || exitErr.ExitCode() == 4) {
			return fmt.Errorf("%w: isolated Chromium sysroot could not select verified distro packages (%s)", ErrMissingPrerequisite, boundOutput(out.String()))
		}
		return fmt.Errorf("%w: isolated Chromium sysroot download failed: %v (%s)", ErrToolchainDownload, err, boundOutput(out.String()))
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
	return s.ensureNodeProfilePackages(ctx, "frontend", toolchain.NodeFrontendPackages)
}

// EnsureFullstackPackages ensures Frontend and Fullstack (Next.js) packages are installed into the nodejs toolchain directory.
func (s *ToolchainStore) EnsureFullstackPackages(ctx context.Context) error {
	return s.ensureNodeProfilePackages(ctx, "fullstack", toolchain.NodeFrontendPackages, toolchain.NodeFullstackPackages)
}

func (s *ToolchainStore) ensureNodeProfilePackages(ctx context.Context, label string, groups ...[]string) error {
	sl := s.stackLock("nodejs")
	sl.Lock()
	defer sl.Unlock()
	stackRoot := s.stackDir("nodejs")
	var requiredDirs []string
	for _, g := range groups {
		for _, pkg := range g {
			requiredDirs = append(requiredDirs, filepath.Join(stackRoot, "node_modules", filepath.FromSlash(pkg)))
		}
	}
	if allExist(requiredDirs...) {
		return nil
	}

	activeRuntimeDir := filepath.Join(stackRoot, "runtime")
	if _, err := os.Stat(filepath.Join(activeRuntimeDir, "bin", "npm")); err != nil {
		return ErrToolchainNotInstalled
	}

	var requiredProfiles []string
	switch label {
	case "frontend":
		requiredProfiles = []string{toolchain.ProfileFrontend}
	case "fullstack":
		requiredProfiles = []string{toolchain.ProfileFrontend, toolchain.ProfileFullstack}
	default:
		requiredProfiles = []string{label}
	}

	s.mu.Lock()
	m, err := s.load()
	s.mu.Unlock()
	if err != nil {
		return err
	}
	existingState := m["nodejs"]
	mergedProfiles, err := toolchain.MergeProfiles(existingState.Profiles, requiredProfiles)
	if err != nil {
		return err
	}
	installedVer := existingState.Installed
	if installedVer == "" {
		installedVer = nodeJSVersion
	}

	pkgJSON, installedPkgs, err := buildNodeToolchainPackageJSON(mergedProfiles)
	if err != nil {
		return err
	}

	installCtx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()

	// Stage on the persistent state volume, not /tmp: /tmp is a memory-backed tmpfs and counts toward the
	// sandbox memory limit, so a big npm install there gets the process OOM-killed.
	toolchainsRoot := filepath.Join(s.dir, "toolchains")
	stagingDir := filepath.Join(toolchainsRoot, fmt.Sprintf(".staging-nodejs-repair-%s", randHex(6)))
	committed := false
	if err := os.MkdirAll(stagingDir, 0o755); err != nil {
		return err
	}
	defer func() {
		if !committed {
			_ = removeAllForce(stagingDir)
		}
	}()

	stagingRuntimeDir := filepath.Join(stagingDir, "runtime")
	if err := copyDirPreserveMode(activeRuntimeDir, stagingRuntimeDir); err != nil {
		return fmt.Errorf("clone nodejs runtime for %s repair: %w", label, err)
	}

	scratchRoot := filepath.Join(s.dir, "tmp")
	if err := os.MkdirAll(scratchRoot, 0o755); err != nil {
		return err
	}
	npmCacheDir, err := os.MkdirTemp(scratchRoot, label+"-cache-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(npmCacheDir) }()

	if err := s.installNodeDeps(installCtx, stagingRuntimeDir, stagingDir, npmCacheDir, pkgJSON, mergedProfiles, installedPkgs); err != nil {
		return fmt.Errorf("repair %s packages: %w", label, err)
	}

	if err := s.verifyStaging(installCtx, "nodejs", stagingDir, installedVer); err != nil {
		return fmt.Errorf("verify repaired %s staging: %w", label, err)
	}

	revID, err := s.activateNodeRevision(toolchainsRoot, stackRoot, stagingDir, installedVer, mergedProfiles)
	if err != nil {
		return fmt.Errorf("activate repaired %s revision: %w", label, err)
	}
	committed = true

	s.mu.Lock()
	m, loadErr := s.load()
	if loadErr != nil {
		s.mu.Unlock()
		return loadErr
	}
	m["nodejs"] = toolchainState{Installed: installedVer, Profiles: mergedProfiles, Revision: revID}
	saveErr := s.save(m)
	s.mu.Unlock()
	if saveErr != nil {
		return saveErr
	}
	s.cleanupSupersededNodeRevisions(revID)
	return nil
}

func copyDirPreserveMode(src, dst string) error {
	srcInfo, err := os.Stat(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dst, srcInfo.Mode().Perm()); err != nil {
		return err
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		srcPath := filepath.Join(src, entry.Name())
		dstPath := filepath.Join(dst, entry.Name())
		info, err := os.Lstat(srcPath)
		if err != nil {
			return err
		}
		switch {
		case info.Mode()&os.ModeSymlink != 0:
			target, err := os.Readlink(srcPath)
			if err != nil {
				return err
			}
			if err := os.Symlink(target, dstPath); err != nil {
				return err
			}
		case info.IsDir():
			if err := copyDirPreserveMode(srcPath, dstPath); err != nil {
				return err
			}
		default:
			if err := copyFile(srcPath, dstPath, info.Mode().Perm()); err != nil {
				return err
			}
		}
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
