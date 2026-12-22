package sandboxd

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

var (
	// ErrInsufficientDiskSpace is returned when free storage is below the minimum required for toolchain installation.
	ErrInsufficientDiskSpace = errors.New("insufficient disk space for toolchain installation")
	// ErrToolchainDownloadTooLarge is returned when a downloaded toolchain archive exceeds the configured size bound.
	ErrToolchainDownloadTooLarge = errors.New("toolchain archive exceeds maximum allowed size")
	// ErrToolchainExtractUnsafe is returned when an archive contains path traversal, escaping links, or exceeds size bounds.
	ErrToolchainExtractUnsafe = errors.New("toolchain archive extraction rejected")
	// ErrToolchainUnsupportedPlatform is returned when installing a toolchain on an unsupported OS/architecture.
	ErrToolchainUnsupportedPlatform = errors.New("toolchain is not supported on this platform")
)

const (
	defaultMinRequiredFreeBytes uint64 = 512 << 20 // 512 MiB
	defaultMaxTarballBytes      int64  = 256 << 20 // 256 MiB
	defaultMaxExtractedBytes    int64  = 1 << 30   // 1 GiB
)

// ApprovedInstallScripts is the explicit allowlist of npm packages permitted to run lifecycle
// scripts via `npm rebuild <pkg>` after an `--ignore-scripts` installation (MA-13).
// Default is empty because core shared tools are pure-JS or ship prebuilt binaries.
var ApprovedInstallScripts = map[string]bool{}

func randHex(nBytes int) string {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}

func (s *ToolchainStore) minFreeBytes() uint64 {
	if s.minRequiredFreeBytes > 0 {
		return s.minRequiredFreeBytes
	}
	return defaultMinRequiredFreeBytes
}

func (s *ToolchainStore) maxTarballSize() int64 {
	if s.maxTarballBytes > 0 {
		return s.maxTarballBytes
	}
	return defaultMaxTarballBytes
}

func (s *ToolchainStore) maxExtractSize() int64 {
	if s.maxExtractedBytes > 0 {
		return s.maxExtractedBytes
	}
	return defaultMaxExtractedBytes
}

func (s *ToolchainStore) checkFreeDiskSpace(path string) error {
	fn := s.freeDiskSpaceFunc
	if fn == nil {
		fn = availableDiskBytes
	}
	avail, err := fn(path)
	if err != nil {
		return fmt.Errorf("%w: statfs %s: %w", ErrInsufficientDiskSpace, path, err)
	}
	minReq := s.minFreeBytes()
	if avail < minReq {
		return fmt.Errorf("%w: need at least %d bytes free, have %d bytes", ErrInsufficientDiskSpace, minReq, avail)
	}
	return nil
}

func (s *ToolchainStore) approvedScriptsPolicy() map[string]bool {
	if s.approvedInstallScripts != nil {
		return s.approvedInstallScripts
	}
	return ApprovedInstallScripts
}

func buildNpmInstallEnv(runtimeBinDir, homeDir, cacheDir string, ignoreScripts bool) []string {
	env := []string{
		"PATH=" + runtimeBinDir + ":/usr/local/bin:/usr/bin:/bin",
		"HOME=" + homeDir,
		"NPM_CONFIG_CACHE=" + cacheDir,
		"NO_COLOR=1",
	}
	if ignoreScripts {
		env = append(env, "NPM_CONFIG_IGNORE_SCRIPTS=true")
	}
	return env
}

// applyNpmInstallIsolation applies process-group containment and OS-level non-privileged sandbox
// isolation (where available) while preserving registry egress for npm downloads (MA-13).
func applyNpmInstallIsolation(workDir, cacheDir, runtimeDir string, cmd *exec.Cmd) func() {
	contain(cmd)
	cleanup, err := prepareIsolatedWorkloadWithOptions("toolchain-npm-install", workDir, cmd, SandboxOptions{
		ToolchainDir: runtimeDir,
		TmpDir:       cacheDir,
		IsolateNet:   false,
		Limits:       DefaultBuildLimits(),
	})
	if err != nil {
		// Fallback to basic process-group containment when OS sandbox driver is unavailable.
		return func() {}
	}
	return cleanup
}

// downloadBoundedFile downloads tarURL into dst using client, enforcing a strict maxBytes cap
// via io.LimitReader and retrying transient failures up to 3 times (MA-17).
func downloadBoundedFile(ctx context.Context, client *http.Client, tarURL string, dst *os.File, maxBytes int64) error {
	var dlErr error
	for attempt := 1; attempt <= 3; attempt++ {
		if _, err := dst.Seek(0, io.SeekStart); err != nil {
			return err
		}
		if err := dst.Truncate(0); err != nil {
			return err
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, tarURL, nil)
		if err != nil {
			return err
		}
		resp, err := client.Do(req)
		if err != nil {
			dlErr = fmt.Errorf("%w: download node.js: %w", ErrToolchainEgress, err)
		} else if resp.StatusCode != http.StatusOK {
			_ = resp.Body.Close()
			dlErr = fmt.Errorf("%w: download node.js: unexpected status %d", ErrToolchainDownload, resp.StatusCode)
		} else {
			n, copyErr := io.Copy(dst, io.LimitReader(resp.Body, maxBytes+1))
			_ = resp.Body.Close()
			if copyErr != nil {
				dlErr = fmt.Errorf("%w: save node.js archive: %w", ErrToolchainDownload, copyErr)
			} else if n > maxBytes {
				return fmt.Errorf("%w: archive exceeded limit of %d bytes", ErrToolchainDownloadTooLarge, maxBytes)
			} else {
				return nil
			}
		}

		if attempt < 3 {
			select {
			case <-ctx.Done():
				return dlErr
			case <-time.After(time.Duration(attempt) * time.Second):
			}
		}
	}
	return dlErr
}

// extractTarSafely extracts a tar stream into dstDir while rejecting path traversal,
// symlinks/hardlinks escaping dstDir, special device nodes, and payloads exceeding maxBytes (MA-17).
func extractTarSafely(r io.Reader, dstDir string, stripComponents int, maxBytes int64) error {
	cleanRoot := filepath.Clean(dstDir)
	rootPrefix := cleanRoot + string(os.PathSeparator)
	tr := tar.NewReader(r)
	var totalBytes int64

	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("%w: read tar header: %w", ErrToolchainExtractUnsafe, err)
		}

		name := filepath.ToSlash(hdr.Name)
		if strings.HasPrefix(name, "/") {
			return fmt.Errorf("%w: absolute path in archive: %q", ErrToolchainExtractUnsafe, hdr.Name)
		}
		parts := strings.Split(name, "/")
		for _, p := range parts {
			if p == ".." {
				return fmt.Errorf("%w: path traversal in archive: %q", ErrToolchainExtractUnsafe, hdr.Name)
			}
		}
		if stripComponents > 0 {
			if len(parts) <= stripComponents {
				continue
			}
			parts = parts[stripComponents:]
		}
		relPath := filepath.Clean(filepath.Join(parts...))
		if relPath == "." || relPath == "" {
			continue
		}
		if relPath == ".." || strings.HasPrefix(relPath, ".."+string(os.PathSeparator)) || filepath.IsAbs(relPath) {
			return fmt.Errorf("%w: path escapes root: %q", ErrToolchainExtractUnsafe, hdr.Name)
		}

		targetPath := filepath.Join(cleanRoot, relPath)
		if targetPath != cleanRoot && !strings.HasPrefix(targetPath, rootPrefix) {
			return fmt.Errorf("%w: target outside root: %q", ErrToolchainExtractUnsafe, hdr.Name)
		}

		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(targetPath, 0o755); err != nil {
				return err
			}
		case tar.TypeReg, tar.TypeRegA:
			if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
				return err
			}
			remaining := maxBytes - totalBytes
			if remaining < 0 {
				return fmt.Errorf("%w: extracted size exceeded %d bytes", ErrToolchainExtractUnsafe, maxBytes)
			}
			mode := os.FileMode(hdr.Mode).Perm()
			if mode == 0 {
				mode = 0o644
			}
			outFile, err := os.OpenFile(targetPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
			if err != nil {
				return err
			}
			written, copyErr := io.Copy(outFile, io.LimitReader(tr, remaining+1))
			closeErr := outFile.Close()
			if copyErr != nil {
				return copyErr
			}
			if closeErr != nil {
				return closeErr
			}
			totalBytes += written
			if totalBytes > maxBytes {
				return fmt.Errorf("%w: extracted size exceeded %d bytes", ErrToolchainExtractUnsafe, maxBytes)
			}
		case tar.TypeSymlink:
			linkTarget := hdr.Linkname
			if filepath.IsAbs(linkTarget) {
				return fmt.Errorf("%w: absolute symlink %q -> %q", ErrToolchainExtractUnsafe, hdr.Name, linkTarget)
			}
			resolved := filepath.Clean(filepath.Join(filepath.Dir(targetPath), linkTarget))
			if resolved != cleanRoot && !strings.HasPrefix(resolved, rootPrefix) {
				return fmt.Errorf("%w: symlink escapes root %q -> %q", ErrToolchainExtractUnsafe, hdr.Name, linkTarget)
			}
			if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
				return err
			}
			_ = os.Remove(targetPath)
			if err := os.Symlink(linkTarget, targetPath); err != nil {
				return err
			}
		case tar.TypeLink:
			linkName := filepath.ToSlash(hdr.Linkname)
			if strings.HasPrefix(linkName, "/") {
				return fmt.Errorf("%w: absolute hardlink %q -> %q", ErrToolchainExtractUnsafe, hdr.Name, hdr.Linkname)
			}
			linkParts := strings.Split(linkName, "/")
			for _, p := range linkParts {
				if p == ".." {
					return fmt.Errorf("%w: hardlink traversal %q -> %q", ErrToolchainExtractUnsafe, hdr.Name, hdr.Linkname)
				}
			}
			if stripComponents > 0 && len(linkParts) > stripComponents {
				linkParts = linkParts[stripComponents:]
			}
			resolved := filepath.Clean(filepath.Join(cleanRoot, filepath.Join(linkParts...)))
			if resolved != cleanRoot && !strings.HasPrefix(resolved, rootPrefix) {
				return fmt.Errorf("%w: hardlink escapes root %q -> %q", ErrToolchainExtractUnsafe, hdr.Name, hdr.Linkname)
			}
			if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
				return err
			}
			_ = os.Remove(targetPath)
			if err := os.Link(resolved, targetPath); err != nil {
				return err
			}
		case tar.TypeXHeader, tar.TypeXGlobalHeader, tar.TypeGNULongName, tar.TypeGNULongLink:
			continue
		default:
			return fmt.Errorf("%w: unsupported tar entry type %q for %q", ErrToolchainExtractUnsafe, hdr.Typeflag, hdr.Name)
		}
	}
}

func extractNodeArchive(ctx context.Context, archivePath, ext, runtimeDir string, maxExtractedBytes int64) error {
	if err := os.MkdirAll(runtimeDir, 0o755); err != nil {
		return err
	}
	switch ext {
	case "tar.gz":
		f, err := os.Open(archivePath)
		if err != nil {
			return err
		}
		defer func() { _ = f.Close() }()
		gz, err := gzip.NewReader(f)
		if err != nil {
			return fmt.Errorf("%w: open gzip: %w", ErrToolchainExtractUnsafe, err)
		}
		defer func() { _ = gz.Close() }()
		return extractTarSafely(gz, runtimeDir, 1, maxExtractedBytes)
	case "tar.xz":
		cmd := exec.CommandContext(ctx, "xz", "-dc", archivePath)
		contain(cmd)
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			return err
		}
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		if err := cmd.Start(); err != nil {
			return fmt.Errorf("start xz decompressor: %w", err)
		}
		extractErr := extractTarSafely(stdout, runtimeDir, 1, maxExtractedBytes)
		waitErr := cmd.Wait()
		if extractErr != nil {
			return extractErr
		}
		if waitErr != nil {
			return fmt.Errorf("extract node.js xz: %w (%s)", waitErr, strings.TrimSpace(stderr.String()))
		}
		return nil
	default:
		return fmt.Errorf("%w: unsupported archive extension %q", ErrToolchainExtractUnsafe, ext)
	}
}

// atomicSwitchToolchainDir swaps stagingDir into activeDir atomically using a temporary backup
// directory. If activating stagingDir fails, the previous activeDir is restored untouched (MA-14).
func atomicSwitchToolchainDir(activeDir, stagingDir string) error {
	parentDir := filepath.Dir(activeDir)
	stackName := filepath.Base(activeDir)
	backupDir := filepath.Join(parentDir, fmt.Sprintf(".backup-%s-%s", stackName, randHex(6)))

	hasActive := false
	if _, err := os.Lstat(activeDir); err == nil {
		hasActive = true
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}

	if hasActive {
		if err := os.Rename(activeDir, backupDir); err != nil {
			return fmt.Errorf("backup existing toolchain dir: %w", err)
		}
	}

	if err := os.Rename(stagingDir, activeDir); err != nil {
		if hasActive {
			_ = os.Rename(backupDir, activeDir)
		}
		return fmt.Errorf("activate staged toolchain dir: %w", err)
	}

	if hasActive {
		_ = os.RemoveAll(backupDir)
	}
	return nil
}

func buildNodeToolchainPackageJSON(profiles []string) (string, []string, error) {
	groups, err := toolchain.PackagesForProfiles(profiles)
	if err != nil {
		return "", nil, err
	}
	pkgJSON := "{\n  \"name\": \"masih-awam-toolchain-nodejs\",\n  \"private\": true,\n  \"dependencies\": {\n" +
		toolchain.PackageJSONDeps(true, groups...) +
		"\n  }\n}\n"
	var allPkgs []string
	seen := map[string]bool{}
	for _, g := range groups {
		for _, p := range g {
			if !seen[p] {
				seen[p] = true
				allPkgs = append(allPkgs, p)
			}
		}
	}
	sort.Strings(allPkgs)
	return pkgJSON, allPkgs, nil
}

// installNodeDeps installs npm dependencies into stagingDir using frozen `npm ci` when a matching
// package-lock.json exists in activeDir, or bootstrapping and preserving a new lockfile otherwise (MA-12, MA-13).
func (s *ToolchainStore) installNodeDeps(ctx context.Context, runtimeDir, stagingDir, activeDir, npmCacheDir, pkgJSON string, installedPkgs []string) error {
	if err := os.WriteFile(filepath.Join(stagingDir, "package.json"), []byte(pkgJSON), 0o644); err != nil {
		return err
	}

	useFrozenCI := false
	activePkgBytes, pkgErr := os.ReadFile(filepath.Join(activeDir, "package.json"))
	activeLockPath := filepath.Join(activeDir, "package-lock.json")
	if pkgErr == nil && string(activePkgBytes) == pkgJSON {
		if lockInfo, lockErr := os.Stat(activeLockPath); lockErr == nil && !lockInfo.IsDir() {
			if err := copyFile(activeLockPath, filepath.Join(stagingDir, "package-lock.json"), 0o644); err == nil {
				useFrozenCI = true
			}
		}
	}

	npmBin := filepath.Join(runtimeDir, "bin", "npm")
	runtimeBinDir := filepath.Join(runtimeDir, "bin")
	homeDir := filepath.Join(npmCacheDir, "home")
	if err := os.MkdirAll(homeDir, 0o700); err != nil {
		return err
	}

	var args []string
	if useFrozenCI {
		args = []string{"ci", "--ignore-scripts", "--no-audit", "--no-fund"}
	} else {
		args = []string{"install", "--ignore-scripts", "--no-audit", "--no-fund", "--package-lock"}
	}

	var npmOut bytes.Buffer
	npmCmd := exec.CommandContext(ctx, npmBin, args...)
	npmCmd.Dir = stagingDir
	npmCmd.Env = buildNpmInstallEnv(runtimeBinDir, homeDir, npmCacheDir, true)
	npmCmd.Stdout = &npmOut
	npmCmd.Stderr = &npmOut
	cleanup := applyNpmInstallIsolation(stagingDir, npmCacheDir, runtimeDir, npmCmd)
	runErr := npmCmd.Run()
	cleanup()
	if runErr != nil {
		return fmt.Errorf("npm %s toolchain deps: %w (%s)", args[0], runErr, npmOut.String())
	}

	// Only explicitly allowlisted packages may run lifecycle scripts via `npm rebuild <pkg>` (MA-13).
	approved := s.approvedScriptsPolicy()
	if len(approved) > 0 {
		for _, pkg := range installedPkgs {
			if !approved[pkg] {
				continue
			}
			var rebuildOut bytes.Buffer
			rbCmd := exec.CommandContext(ctx, npmBin, "rebuild", pkg, "--no-audit", "--no-fund")
			rbCmd.Dir = stagingDir
			rbCmd.Env = buildNpmInstallEnv(runtimeBinDir, homeDir, npmCacheDir, false)
			rbCmd.Stdout = &rebuildOut
			rbCmd.Stderr = &rebuildOut
			rbCleanup := applyNpmInstallIsolation(stagingDir, npmCacheDir, runtimeDir, rbCmd)
			rbErr := rbCmd.Run()
			rbCleanup()
			if rbErr != nil {
				return fmt.Errorf("npm rebuild approved package %s: %w (%s)", pkg, rbErr, rebuildOut.String())
			}
		}
	}

	return nil
}

func (s *ToolchainStore) installNodeJS(ctx context.Context, targetVer string, profiles []string) error {
	if targetVer == "" {
		targetVer = nodeJSVersion
	}
	goos, goarch := s.currentPlatform()
	supported, note := platformSupportFor("nodejs", goos, goarch)
	if !supported {
		return fmt.Errorf("%w: %s", ErrToolchainUnsupportedPlatform, note)
	}

	arch := "x64"
	if goarch == "arm64" {
		arch = "arm64"
	}
	var osName, ext string
	switch goos {
	case "darwin":
		osName = "darwin"
		ext = "tar.gz"
	case "linux":
		osName = "linux"
		ext = "tar.xz"
	default:
		return fmt.Errorf("%w: unsupported OS %s for Node.js toolchain", ErrToolchainUnsupportedPlatform, goos)
	}

	pkgJSON, installedPkgs, err := buildNodeToolchainPackageJSON(profiles)
	if err != nil {
		return err
	}

	if err := s.checkFreeDiskSpace(s.dir); err != nil {
		return err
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

	dlClient := s.downloadHTTPClient()
	if err := downloadBoundedFile(installCtx, dlClient, tarURL, tmpFile, s.maxTarballSize()); err != nil {
		_ = tmpFile.Close()
		return err
	}
	if err := tmpFile.Close(); err != nil {
		return err
	}
	if err := verifyNodeTarballChecksum(installCtx, dlClient, targetVer, tarFileName, tmpTarPath); err != nil {
		return err
	}

	toolchainsRoot := filepath.Join(s.dir, "toolchains")
	stagingDir := filepath.Join(toolchainsRoot, fmt.Sprintf(".staging-nodejs-%s", randHex(6)))
	committed := false
	if err := os.MkdirAll(stagingDir, 0o755); err != nil {
		return err
	}
	defer func() {
		if !committed {
			_ = os.RemoveAll(stagingDir)
		}
	}()

	runtimeDir := filepath.Join(stagingDir, "runtime")
	if err := extractNodeArchive(installCtx, tmpTarPath, ext, runtimeDir, s.maxExtractSize()); err != nil {
		return err
	}
	_ = os.Remove(tmpTarPath)

	npmCacheDir, err := os.MkdirTemp(scratchRoot, "npm-cache-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(npmCacheDir) }()

	activeDir := s.stackDir("nodejs")
	if err := s.installNodeDeps(installCtx, runtimeDir, stagingDir, activeDir, npmCacheDir, pkgJSON, installedPkgs); err != nil {
		return err
	}

	if err := s.verifyStaging(installCtx, "nodejs", stagingDir); err != nil {
		return err
	}

	if err := atomicSwitchToolchainDir(activeDir, stagingDir); err != nil {
		return err
	}
	committed = true
	return nil
}

func (s *ToolchainStore) downloadHTTPClient() *http.Client {
	if s.httpClient != nil {
		return s.httpClient
	}
	return newToolchainHTTPClient(2 * time.Minute)
}

func (s *ToolchainStore) verifyStaging(ctx context.Context, stack, stagingDir string) error {
	if s.verifyStagingFunc != nil {
		return s.verifyStagingFunc(ctx, stack, stagingDir)
	}
	if stack == "nodejs" {
		return verifyNodeJSStaging(ctx, stagingDir)
	}
	return nil
}
