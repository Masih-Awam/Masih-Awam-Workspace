package sandboxd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

var (
	ErrUnknownToolchain      = errors.New("no toolchain exists for this stack")
	ErrToolchainNotInstalled = errors.New("the toolchain is not installed")
)

const nodeJSVersion = toolchain.NodeJSVersion

// ToolchainSpec describes an installable language toolchain in the sandbox catalog.
type ToolchainSpec struct {
	Stack   string
	Name    string
	Version string
	Tools   []string
}

var toolchainCatalog = map[string]ToolchainSpec{
	"nodejs": {
		Stack:   "nodejs",
		Name:    "Node.js 26 (TypeScript)",
		Version: nodeJSVersion,
		Tools:   []string{"node", "biome", "tsc", "vitest"},
	},
	"video": {
		Stack:   "video",
		Name:    "Remotion & Chromium Video Renderer",
		Version: "4.0",
		Tools:   []string{"remotion", "chromium", "ffmpeg", "playwright"},
	},
}

type toolchainState struct {
	Installed string `json:"installed,omitempty"`
}

type cachedVersion struct {
	version   string
	fetchedAt time.Time
}

const latestCacheTTL = 2 * time.Minute

// ToolchainStore manages on-demand language toolchains installed into /state/toolchains/<stack>.
type ToolchainStore struct {
	mu          sync.Mutex
	dir         string
	catalog     map[string]ToolchainSpec
	installFunc func(ctx context.Context, stack string) error
	lookupFunc  func(ctx context.Context, stack string) (string, error)
	latestCache map[string]cachedVersion
}

// NewToolchainStore creates a toolchain state store under stateDir.
func NewToolchainStore(stateDir string) (*ToolchainStore, error) {
	if err := os.MkdirAll(filepath.Join(stateDir, "toolchains"), 0o755); err != nil {
		return nil, err
	}
	return &ToolchainStore{
		dir:         stateDir,
		catalog:     toolchainCatalog,
		latestCache: map[string]cachedVersion{},
	}, nil
}

func (s *ToolchainStore) statePath() string { return filepath.Join(s.dir, "toolchains.json") }

func (s *ToolchainStore) stackDir(stack string) string {
	return filepath.Join(s.dir, "toolchains", stack)
}

func (s *ToolchainStore) load() (map[string]toolchainState, error) {
	b, err := os.ReadFile(s.statePath())
	if errors.Is(err, os.ErrNotExist) {
		return map[string]toolchainState{}, nil
	}
	if err != nil {
		return nil, err
	}
	m := map[string]toolchainState{}
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, fmt.Errorf("toolchain state file damaged: %w", err)
	}
	return m, nil
}

func (s *ToolchainStore) save(m map[string]toolchainState) error {
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.statePath() + ".tmp"
	// 0640 so the isolated runner (GID 65532, :ro mount, no DAC_OVERRIDE) can read non-secret toolchain versions.
	if err := os.WriteFile(tmp, b, 0o640); err != nil {
		return err
	}
	return os.Rename(tmp, s.statePath())
}

func (s *ToolchainStore) isInstalledOnDisk(stack string, st toolchainState) bool {
	if st.Installed == "" {
		return false
	}
	if stack == "nodejs" {
		dir := s.stackDir("nodejs")
		if _, err := os.Stat(filepath.Join(dir, "runtime", "bin", "node")); err != nil {
			return false
		}
		if _, err := os.Stat(filepath.Join(dir, "node_modules", ".bin", "tsc")); err != nil {
			return false
		}
		return true
	}
	if stack == "video" {
		nodeBin := filepath.Join(s.stackDir("nodejs"), "runtime", "bin", "node")
		if _, err := os.Stat(nodeBin); err != nil {
			return false
		}
		dir := s.stackDir("video")
		if _, err := os.Stat(filepath.Join(dir, "node_modules", ".bin", "remotion")); err != nil {
			return false
		}
		if _, err := os.Stat(filepath.Join(dir, "node_modules", "playwright-core", "package.json")); err != nil {
			return false
		}
		if _, err := os.Stat(filepath.Join(dir, ".cache")); err != nil {
			return false
		}
		if _, err := os.Stat(filepath.Join(dir, "sysroot")); err != nil {
			return false
		}
		return true
	}
	return false
}

// verifyOptions are the verification options the installed toolchains allow: the browser check runs only when the
// Chromium (video) toolchain is installed.
func (s *ToolchainStore) verifyOptions(routes []string) VerifyOptions {
	opts := VerifyOptions{Routes: routes}
	if s != nil && s.IsInstalled("video") {
		opts.BrowserToolchainDir = s.stackDir("video")
	}
	return opts
}

// IsInstalled reports whether the given toolchain stack is currently installed on disk.
func (s *ToolchainStore) IsInstalled(stack string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, err := s.load()
	if err != nil {
		return false
	}
	return s.isInstalledOnDisk(stack, m[stack])
}

func (s *ToolchainStore) installedVersionOnDisk(stack string, st toolchainState) string {
	if stack == "video" {
		pkgPath := filepath.Join(s.stackDir("video"), "node_modules", "remotion", "package.json")
		if b, err := os.ReadFile(pkgPath); err == nil {
			var pkg struct {
				Version string `json:"version"`
			}
			if json.Unmarshal(b, &pkg) == nil && strings.TrimSpace(pkg.Version) != "" {
				return strings.TrimSpace(pkg.Version)
			}
		}
	}
	return st.Installed
}

func defaultLookupLatestVersion(ctx context.Context, stack string) (string, error) {
	lookupCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	client := newToolchainHTTPClient(4 * time.Second)

	switch stack {
	case "nodejs":
		req, err := http.NewRequestWithContext(lookupCtx, http.MethodGet, "https://nodejs.org/dist/index.json", nil)
		if err != nil {
			return "", err
		}
		resp, err := client.Do(req)
		if err != nil {
			return "", err
		}
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode != http.StatusOK {
			return "", fmt.Errorf("nodejs index status %d", resp.StatusCode)
		}
		var releases []struct {
			Version string `json:"version"`
		}
		if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&releases); err != nil {
			return "", err
		}
		for _, r := range releases {
			if strings.HasPrefix(r.Version, "v26.") {
				return strings.TrimPrefix(r.Version, "v"), nil
			}
		}
		return "", fmt.Errorf("no v26.x release found")
	case "video":
		req, err := http.NewRequestWithContext(lookupCtx, http.MethodGet, "https://registry.npmjs.org/remotion/latest", nil)
		if err != nil {
			return "", err
		}
		resp, err := client.Do(req)
		if err != nil {
			return "", err
		}
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode != http.StatusOK {
			return "", fmt.Errorf("npm registry status %d", resp.StatusCode)
		}
		var pkg struct {
			Version string `json:"version"`
		}
		if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&pkg); err != nil {
			return "", err
		}
		if strings.TrimSpace(pkg.Version) == "" {
			return "", fmt.Errorf("empty remotion version")
		}
		return strings.TrimSpace(pkg.Version), nil
	default:
		return "", fmt.Errorf("no upstream lookup for %s", stack)
	}
}

func (s *ToolchainStore) resolveTargetVersion(ctx context.Context, stack string, spec ToolchainSpec) string {
	if s.lookupFunc != nil {
		if ver, err := s.lookupFunc(ctx, stack); err == nil && strings.TrimSpace(ver) != "" {
			return strings.TrimSpace(ver)
		}
		return spec.Version
	}
	if s.installFunc != nil {
		return spec.Version
	}
	if s.latestCache != nil {
		if c, ok := s.latestCache[stack]; ok && time.Since(c.fetchedAt) < latestCacheTTL && c.version != "" {
			return c.version
		}
	}
	if ver, err := defaultLookupLatestVersion(ctx, stack); err == nil && ver != "" {
		if s.latestCache == nil {
			s.latestCache = map[string]cachedVersion{}
		}
		s.latestCache[stack] = cachedVersion{version: ver, fetchedAt: time.Now()}
		return ver
	}
	return spec.Version
}

func (s *ToolchainStore) itemWithLatest(stack string, spec ToolchainSpec, st toolchainState, latest string) toolchain.Item {
	installed := ""
	if s.isInstalledOnDisk(stack, st) {
		installed = s.installedVersionOnDisk(stack, st)
	}
	if latest == "" {
		latest = spec.Version
	}
	return toolchain.Item{
		Stack:     stack,
		Name:      spec.Name,
		Bundled:   latest,
		Installed: installed,
		Tools:     spec.Tools,
	}
}

// List returns every supported toolchain and whether it is currently installed on disk.
func (s *ToolchainStore) List() ([]toolchain.Item, error) {
	s.mu.Lock()
	m, err := s.load()
	if err != nil {
		s.mu.Unlock()
		return nil, err
	}
	type pendingLookup struct {
		stack string
		spec  ToolchainSpec
	}
	var toLookup []pendingLookup
	cached := make(map[string]string, len(s.catalog))
	for stack, spec := range s.catalog {
		if s.lookupFunc == nil && s.installFunc != nil {
			cached[stack] = spec.Version
			continue
		}
		if s.lookupFunc == nil && s.latestCache != nil {
			if c, ok := s.latestCache[stack]; ok && time.Since(c.fetchedAt) < latestCacheTTL && c.version != "" {
				cached[stack] = c.version
				continue
			}
		}
		toLookup = append(toLookup, pendingLookup{stack: stack, spec: spec})
	}
	lookupFn := s.lookupFunc
	s.mu.Unlock()

	if len(toLookup) > 0 {
		fetched := make(map[string]string, len(toLookup))
		for _, p := range toLookup {
			var ver string
			var lErr error
			if lookupFn != nil {
				ver, lErr = lookupFn(context.Background(), p.stack)
			} else {
				ver, lErr = defaultLookupLatestVersion(context.Background(), p.stack)
			}
			if lErr == nil && strings.TrimSpace(ver) != "" {
				fetched[p.stack] = strings.TrimSpace(ver)
			}
		}
		s.mu.Lock()
		if s.latestCache == nil {
			s.latestCache = map[string]cachedVersion{}
		}
		now := time.Now()
		for stack, ver := range fetched {
			s.latestCache[stack] = cachedVersion{version: ver, fetchedAt: now}
			cached[stack] = ver
		}
		s.mu.Unlock()
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	items := make([]toolchain.Item, 0, len(s.catalog))
	for stack, spec := range s.catalog {
		items = append(items, s.itemWithLatest(stack, spec, m[stack], cached[stack]))
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Stack < items[j].Stack })
	return items, nil
}

// Install downloads and installs the requested toolchain into /state/toolchains/<stack> on demand.
func (s *ToolchainStore) Install(ctx context.Context, stack string) (toolchain.Item, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	spec, ok := s.catalog[stack]
	if !ok {
		return toolchain.Item{}, ErrUnknownToolchain
	}
	m, err := s.load()
	if err != nil {
		return toolchain.Item{}, err
	}
	targetVer := s.resolveTargetVersion(ctx, stack, spec)
	currentInstalled := s.installedVersionOnDisk(stack, m[stack])
	if currentInstalled == targetVer && s.isInstalledOnDisk(stack, m[stack]) {
		return s.itemWithLatest(stack, spec, m[stack], targetVer), nil
	}

	if s.installFunc != nil {
		if err := s.installFunc(ctx, stack); err != nil {
			return toolchain.Item{}, err
		}
	} else if stack == "nodejs" {
		if err := s.installNodeJS(ctx, targetVer); err != nil {
			return toolchain.Item{}, err
		}
	} else if stack == "video" {
		if err := s.installVideoToolchain(ctx, m, targetVer); err != nil {
			return toolchain.Item{}, err
		}
	}

	actualVer := s.installedVersionOnDisk(stack, toolchainState{Installed: targetVer})
	if actualVer == "" {
		actualVer = targetVer
	}
	m[stack] = toolchainState{Installed: actualVer}
	if err := s.save(m); err != nil {
		return toolchain.Item{}, err
	}
	return s.itemWithLatest(stack, spec, m[stack], targetVer), nil
}

func (s *ToolchainStore) installNodeJS(ctx context.Context, targetVer string) error {
	if targetVer == "" {
		targetVer = nodeJSVersion
	}
	arch := "x64"
	if runtime.GOARCH == "arm64" {
		arch = "arm64"
	}
	var osName, ext, tarExtractFlag string
	switch runtime.GOOS {
	case "darwin":
		osName = "darwin"
		ext = "tar.gz"
		tarExtractFlag = "-xzf"
	case "linux":
		osName = "linux"
		ext = "tar.xz"
		tarExtractFlag = "-xJf"
	default:
		return fmt.Errorf("%w: unsupported OS %s for Node.js toolchain", ErrToolchainDownload, runtime.GOOS)
	}
	tarFileName := fmt.Sprintf("node-v%s-%s-%s.%s", targetVer, osName, arch, ext)
	tarURL := fmt.Sprintf("https://nodejs.org/dist/v%s/%s", targetVer, tarFileName)

	installCtx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()

	scratchRoot := filepath.Join(s.dir, "tmp")
	if err := os.MkdirAll(scratchRoot, 0o755); err != nil {
		return err
	}
	tmpFile, err := os.CreateTemp(scratchRoot, "node-*."+ext)
	if err != nil {
		return err
	}
	tmpTarPath := tmpFile.Name()
	defer func() { _ = os.Remove(tmpTarPath) }()

	dlClient := newToolchainHTTPClient(2 * time.Minute)
	var dlErr error
	for attempt := 1; attempt <= 3; attempt++ {
		if _, err := tmpFile.Seek(0, io.SeekStart); err != nil {
			_ = tmpFile.Close()
			return err
		}
		if err := tmpFile.Truncate(0); err != nil {
			_ = tmpFile.Close()
			return err
		}

		req, err := http.NewRequestWithContext(installCtx, http.MethodGet, tarURL, nil)
		if err != nil {
			_ = tmpFile.Close()
			return err
		}
		resp, err := dlClient.Do(req)
		if err != nil {
			dlErr = fmt.Errorf("%w: download node.js: %w", ErrToolchainEgress, err)
		} else {
			if resp.StatusCode != http.StatusOK {
				_ = resp.Body.Close()
				dlErr = fmt.Errorf("%w: download node.js: unexpected status %d", ErrToolchainDownload, resp.StatusCode)
			} else {
				_, copyErr := io.Copy(tmpFile, resp.Body)
				_ = resp.Body.Close()
				if copyErr == nil {
					dlErr = nil
					break
				}
				dlErr = fmt.Errorf("%w: save node.js archive: %w", ErrToolchainDownload, copyErr)
			}
		}

		if attempt < 3 {
			select {
			case <-installCtx.Done():
				_ = tmpFile.Close()
				return dlErr
			case <-time.After(time.Duration(attempt) * time.Second):
			}
		}
	}
	if dlErr != nil {
		_ = tmpFile.Close()
		return dlErr
	}
	if err := tmpFile.Close(); err != nil {
		return err
	}
	if err := verifyNodeTarballChecksum(installCtx, dlClient, targetVer, tarFileName, tmpTarPath); err != nil {
		return err
	}

	stackRoot := s.stackDir("nodejs")
	runtimeDir := filepath.Join(stackRoot, "runtime")
	_ = os.RemoveAll(runtimeDir)
	if err := os.MkdirAll(runtimeDir, 0o755); err != nil {
		return err
	}

	var tarOut bytes.Buffer
	tarCmd := exec.CommandContext(installCtx, "tar", tarExtractFlag, tmpTarPath, "--strip-components=1", "-C", runtimeDir)
	tarCmd.Stdout = &tarOut
	tarCmd.Stderr = &tarOut
	if err := tarCmd.Run(); err != nil {
		return fmt.Errorf("extract node.js: %w (%s)", err, tarOut.String())
	}
	_ = os.Remove(tmpTarPath)

	_ = os.Remove(filepath.Join(stackRoot, "package-lock.json"))
	_ = os.RemoveAll(filepath.Join(stackRoot, "node_modules"))

	pkgJSON := "{\n  \"name\": \"masih-awam-toolchain-nodejs\",\n  \"private\": true,\n  \"dependencies\": {\n" +
		toolchain.PackageJSONDeps(true, toolchain.NodeToolPackages, toolchain.NodeBackendPackages, toolchain.NodeFrontendPackages) +
		"\n  }\n}\n"
	if err := os.WriteFile(filepath.Join(stackRoot, "package.json"), []byte(pkgJSON), 0o644); err != nil {
		return err
	}

	npmCacheDir, err := os.MkdirTemp(scratchRoot, "npm-cache-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(npmCacheDir) }()

	npmBin := filepath.Join(runtimeDir, "bin", "npm")
	var npmOut bytes.Buffer
	npmCmd := exec.CommandContext(installCtx, npmBin, "install", "--no-audit", "--no-fund", "--no-package-lock")
	npmCmd.Dir = stackRoot
	npmCmd.Env = []string{
		"PATH=" + filepath.Join(runtimeDir, "bin") + ":/usr/local/bin:/usr/bin:/bin",
		"HOME=" + npmCacheDir,
		"NPM_CONFIG_CACHE=" + npmCacheDir,
	}
	npmCmd.Stdout = &npmOut
	npmCmd.Stderr = &npmOut
	if err := npmCmd.Run(); err != nil {
		return fmt.Errorf("npm install toolchain deps: %w (%s)", err, npmOut.String())
	}
	return nil
}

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

// RuntimeDir returns the installed toolchain root directory, or ErrToolchainNotInstalled.
func (s *ToolchainStore) RuntimeDir(stack string) (string, error) {
	if stack == "react" || stack == "html" {
		stack = "nodejs"
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.catalog[stack]; !ok {
		return "", ErrUnknownToolchain
	}
	m, err := s.load()
	if err != nil {
		return "", err
	}
	if !s.isInstalledOnDisk(stack, m[stack]) {
		return "", ErrToolchainNotInstalled
	}
	return s.stackDir(stack), nil
}
