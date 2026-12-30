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
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/dependency"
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
	// ErrToolchainLockfileMismatch is returned when the shipped reviewed lockfile is missing or does not match package.json.
	ErrToolchainLockfileMismatch = errors.New("toolchain lockfile missing or incompatible")
	// ErrToolchainIsolationRequired is returned when strict OS sandbox isolation is required but unavailable for npm execution.
	ErrToolchainIsolationRequired = errors.New("toolchain npm isolation policy failed")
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
	tmpDir := filepath.Join(cacheDir, "tmp")
	_ = os.MkdirAll(tmpDir, 0o700)
	_ = os.MkdirAll(filepath.Join(homeDir, "AppData", "Local"), 0o700)
	_ = os.MkdirAll(filepath.Join(homeDir, "AppData", "Roaming"), 0o700)
	env := append([]string{
		"PATH=" + sandboxPathEnv(runtimeBinDir),
		"NPM_CONFIG_CACHE=" + cacheDir,
		"NPM_CONFIG_STRICT_SSL=true",
		"NO_COLOR=1",
	}, platformRuntimeEnv(homeDir, tmpDir)...)
	if ignoreScripts {
		env = append(env, "NPM_CONFIG_IGNORE_SCRIPTS=true")
		// npm downloads run in this isolated installer process, so only the trusted
		// daemon's proxy settings are forwarded. Authenticated proxies are rejected.
		if p, err := toolchainProxyForURL(mustToolchainURL("https://registry.npmjs.org/")); err == nil && p != nil {
			env = append(env, "HTTPS_PROXY="+p.String(), "https_proxy="+p.String())
		}
		for _, key := range []string{"NO_PROXY", "no_proxy"} {
			if value := strings.TrimSpace(os.Getenv(key)); value != "" {
				env = append(env, key+"="+value)
			}
		}
	}
	for _, key := range []string{"SSL_CERT_FILE", "NODE_EXTRA_CA_CERTS", "NPM_CONFIG_CAFILE"} {
		value := strings.TrimSpace(os.Getenv(key))
		if value == "" {
			continue
		}
		if st, err := os.Stat(value); err == nil && st.Mode().IsRegular() && filepath.IsAbs(value) {
			env = append(env, key+"="+value)
		}
	}
	return env
}

func mustToolchainURL(raw string) *url.URL { u, _ := url.Parse(raw); return u }

func trustedNpmCAReadPaths() []string {
	var paths []string
	for _, key := range []string{"SSL_CERT_FILE", "NODE_EXTRA_CA_CERTS", "NPM_CONFIG_CAFILE"} {
		p := strings.TrimSpace(os.Getenv(key))
		if !filepath.IsAbs(p) {
			continue
		}
		st, err := os.Stat(p)
		if err != nil || !st.Mode().IsRegular() {
			continue
		}
		clean := filepath.Clean(p)
		if strings.HasPrefix(clean, "/etc/") || clean == "/etc" || strings.HasPrefix(clean, "/usr/") || clean == "/usr" {
			continue
		}
		paths = append(paths, clean)
	}
	return paths
}

// toolchainInstallLimits gives npm ci enough file-size and memory headroom to extract large
// native packages such as @next/swc (~135 MB) while keeping OS-level bounds in place.
func toolchainInstallLimits() WorkloadLimits {
	return loadWorkloadLimitsFromEnv(WorkloadLimits{
		CPUSeconds: 300,
		MemoryMB:   1024,
		MaxFSizeMB: 256,
		MaxNoFile:  2048,
	})
}

// applyNpmInstallIsolation applies process-group containment and OS-level non-privileged sandbox
// isolation (where available) while preserving registry egress for npm downloads (MA-13).
// When strict OS sandbox isolation is required, driver/policy failures are propagated immediately.
func applyNpmInstallIsolation(workDir, cacheDir, runtimeDir string, cmd *exec.Cmd) (func(), error) {
	return applyProvisioningIsolation(workDir, cacheDir, runtimeDir, trustedNpmCAReadPaths(), true, cmd)
}

// applyProvisioningIsolation applies process containment and OS isolation to a trusted installer
// process. Online installs may reach only their reviewed registry client/egress path; offline
// verification/build/probe stages use network-namespace denial. The effective default strict
// policy (requireOSSandbox) fails closed with no fallback unless explicitly opted out by the
// operator via the existing WORKLOAD_ALLOW_UNSAFE_BASIC/WORKLOAD_REQUIRE_OS_SANDBOX=false policy.
func applyProvisioningIsolation(workDir, cacheDir, toolchainDir string, extraRead []string, online bool, cmd *exec.Cmd) (func(), error) {
	contain(cmd)
	caps := DetectCapabilities()
	strictRequired := requireOSSandbox()
	if strictRequired && !caps.StrictReady() {
		return nil, fmt.Errorf("%w: strict OS sandbox policy is active by default and requires bwrap, Linux Landlock, or macOS sandbox-exec (active driver: %s)", ErrToolchainIsolationRequired, caps.ActiveDriver)
	}
	cleanup, err := prepareIsolatedWorkloadWithOptions("toolchain-provisioning", workDir, cmd, SandboxOptions{
		ToolchainDir:            toolchainDir,
		TmpDir:                  cacheDir,
		IsolateNet:              !online,
		AllowProvisioningEgress: online,
		ExtraReadPaths:          extraRead,
		Limits:                  toolchainInstallLimits(),
	})
	if err != nil {
		if strictRequired || !caps.StrictReady() {
			return nil, fmt.Errorf("%w: %w", ErrToolchainIsolationRequired, err)
		}
		slog.Warn("OS sandbox unavailable for toolchain provisioning command under explicit relaxed policy; falling back to process-group containment",
			"driver", caps.ActiveDriver,
			"err", err,
		)
		return func() {}, nil
	}
	return cleanup, nil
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
			total := resp.ContentLength
			body := io.Reader(resp.Body)
			if total > 0 {
				body = &progressReader{r: resp.Body, ctx: ctx, total: total}
			}
			n, copyErr := io.Copy(dst, io.LimitReader(body, maxBytes+1))
			_ = resp.Body.Close()
			if copyErr != nil {
				dlErr = fmt.Errorf("%w: save node.js archive: %w", ErrToolchainDownload, copyErr)
			} else if n > maxBytes {
				return fmt.Errorf("%w: archive exceeded limit of %d bytes", ErrToolchainDownloadTooLarge, maxBytes)
			} else if total > 0 && n != total {
				return fmt.Errorf("%w: archive download truncated (%d of %d bytes)", ErrToolchainDownload, n, total)
			} else {
				dependency.ReportProgress(ctx, n, total)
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

type progressReader struct {
	r     io.Reader
	ctx   context.Context
	total int64
	done  int64
}

func (p *progressReader) Read(buf []byte) (int, error) {
	n, err := p.r.Read(buf)
	if n > 0 {
		p.done += int64(n)
		dependency.ReportProgress(p.ctx, p.done, p.total)
	}
	return n, err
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
		case tar.TypeReg:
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
	case "zip":
		if err := extractZipArchive(archivePath, runtimeDir, 1, maxExtractedBytes); err != nil {
			return err
		}
		return normalizeWindowsNodeRuntime(runtimeDir)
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
		xzCtx, xzCancel := context.WithCancel(ctx)
		defer xzCancel()
		cmd := exec.CommandContext(xzCtx, "xz", "-dc", archivePath)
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
		if extractErr != nil {
			xzCancel()
			_ = stdout.Close()
			_ = cmd.Wait()
			return extractErr
		}
		waitErr := cmd.Wait()
		if waitErr != nil {
			return fmt.Errorf("extract node.js xz: %w (%s)", waitErr, strings.TrimSpace(stderr.String()))
		}
		return nil
	default:
		return fmt.Errorf("%w: unsupported archive extension %q", ErrToolchainExtractUnsafe, ext)
	}
}

// normalizeWindowsNodeRuntime moves node.exe into the same runtime/bin layout used by
// Unix toolchains so every path helper and sandbox ACL stays uniform.
func normalizeWindowsNodeRuntime(runtimeDir string) error {
	if runtime.GOOS != "windows" {
		return nil
	}
	rootNode := filepath.Join(runtimeDir, "node.exe")
	binNode := nodeBinaryInRuntime(runtimeDir)
	if info, err := os.Stat(binNode); err == nil && !info.IsDir() {
		_ = os.Remove(rootNode)
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(binNode), 0o755); err != nil {
		return err
	}
	if err := os.Rename(rootNode, binNode); err != nil {
		return fmt.Errorf("place managed node.exe in runtime/bin: %w", err)
	}
	tmpDir := filepath.Join(runtimeDir, "tmp")
	if os.MkdirAll(tmpDir, 0o700) != nil {
		return fmt.Errorf("create managed node temp directory failed")
	}
	return nil
}

func (s *ToolchainStore) activateNodeRevision(toolchainsRoot, activeLink, stagingDir, targetVer string, profiles []string) (string, error) {
	return atomicActivateNodeRevisionWithWriter(toolchainsRoot, activeLink, stagingDir, targetVer, profiles, s.symlinkFunc, s.renameFunc, s.writeRevisionMeta)
}

func atomicActivateNodeRevisionWithWriter(
	toolchainsRoot, activeLink, stagingDir, targetVer string,
	profiles []string,
	symlinkFn func(oldname, newname string) error,
	renameFn func(oldpath, newpath string) error,
	writeMeta func(dir, version string, profiles []string, revision string, verified bool, probeVersion, checkedAt string) error,
) (string, error) {
	if symlinkFn == nil {
		symlinkFn = platformSymlink
	}
	if renameFn == nil {
		renameFn = replacePlatformLink
	}
	revisionsDir := filepath.Join(toolchainsRoot, "nodejs-revisions")
	if err := os.MkdirAll(revisionsDir, 0o755); err != nil {
		return "", fmt.Errorf("create nodejs revisions dir: %w", err)
	}
	revID := fmt.Sprintf("rev-%d-%s", time.Now().UnixNano(), randHex(4))
	if writeMeta == nil {
		writeMeta = writeRevisionMetaAtomic
	}
	if err := writeMeta(stagingDir, targetVer, profiles, revID, true, targetVer, nowRFC3339()); err != nil {
		return "", fmt.Errorf("write revision metadata: %w", err)
	}

	revDir := filepath.Join(revisionsDir, revID)
	if err := renamePathWithRetry(stagingDir, revDir); err != nil {
		return "", fmt.Errorf("move staged toolchain into revision dir: %w", err)
	}

	tmpLink := filepath.Join(toolchainsRoot, ".tmp-link-nodejs-"+randHex(6))
	relTarget := filepath.Join("nodejs-revisions", revID)
	if err := symlinkFn(relTarget, tmpLink); err != nil {
		_ = os.RemoveAll(revDir)
		return "", fmt.Errorf("create temp active symlink: %w", err)
	}

	// Only after tmpLink exists: if upgrading from a legacy non-symlink directory,
	// relocate it into revisionsDir so the symlink rename succeeds.
	var legacyDir string
	if linfo, lerr := os.Lstat(activeLink); lerr == nil && linfo.Mode()&os.ModeSymlink == 0 {
		legacyDir = filepath.Join(revisionsDir, "legacy-"+randHex(6))
		if err := renamePathWithRetry(activeLink, legacyDir); err != nil {
			_ = os.Remove(tmpLink)
			_ = os.RemoveAll(revDir)
			return "", fmt.Errorf("relocate legacy toolchain dir: %w", err)
		}
	}

	if err := renameFn(tmpLink, activeLink); err != nil {
		if legacyDir != "" {
			_ = renamePathWithRetry(legacyDir, activeLink)
		}
		_ = os.Remove(tmpLink)
		_ = os.RemoveAll(revDir)
		return "", fmt.Errorf("atomic symlink switch: %w", err)
	}
	return revID, nil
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

func (s *ToolchainStore) lookupLockfile(profiles []string) ([]byte, error) {
	if s.lockfileLookupFunc != nil {
		return s.lockfileLookupFunc(profiles)
	}
	return toolchain.LockfileForProfiles(profiles)
}

// installNodeDeps installs npm dependencies into stagingDir strictly using the shipped reviewed
// package-lock.json and frozen `npm ci --ignore-scripts` from the very first clean install (MA-12, MA-13).
func (s *ToolchainStore) installNodeDeps(ctx context.Context, runtimeDir, stagingDir, npmCacheDir, pkgJSON string, profiles, installedPkgs []string) error {
	dependency.ReportPhase(ctx, dependency.PhaseDependencies)
	dependency.ReportEvent(ctx, "info", "Installing reviewed npm profile packages with frozen lockfile and ignore-scripts.")
	if err := os.WriteFile(filepath.Join(stagingDir, "package.json"), []byte(pkgJSON), 0o644); err != nil {
		return err
	}

	lockBytes, lockErr := s.lookupLockfile(profiles)
	if lockErr != nil {
		return fmt.Errorf("%w: %w", ErrToolchainLockfileMismatch, lockErr)
	}
	if err := toolchain.VerifyLockfileMatchesPackageJSON([]byte(pkgJSON), lockBytes); err != nil {
		return fmt.Errorf("%w: %w", ErrToolchainLockfileMismatch, err)
	}
	if err := os.WriteFile(filepath.Join(stagingDir, "package-lock.json"), lockBytes, 0o644); err != nil {
		return err
	}

	runtimeBinDir := filepath.Join(runtimeDir, "bin")
	homeDir := filepath.Join(npmCacheDir, "home")
	if err := os.MkdirAll(homeDir, 0o700); err != nil {
		return err
	}

	args := []string{"ci", "--ignore-scripts", "--no-audit", "--no-fund"}
	var npmOut bytes.Buffer
	npmExe, npmPrefix := npmCommandSpec(runtimeDir)
	npmCmd := exec.CommandContext(ctx, npmExe, append(append([]string(nil), npmPrefix...), args...)...)
	npmCmd.Dir = stagingDir
	npmCmd.Env = buildNpmInstallEnv(runtimeBinDir, homeDir, npmCacheDir, true)
	npmCmd.Stdout = &npmOut
	npmCmd.Stderr = &npmOut
	cleanup, isoErr := applyNpmInstallIsolation(stagingDir, npmCacheDir, runtimeDir, npmCmd)
	if isoErr != nil {
		return isoErr
	}
	runErr := npmCmd.Run()
	cleanup()
	if runErr != nil {
		return depErr(dependency.CodeDependencyInstallFailed, dependency.PhaseDependencies, "npm ci failed for the reviewed toolchain profile lock.", "Inspect the operation log, verify registry egress, then retry.", true, fmt.Errorf("npm %s toolchain deps: %w (%s)", args[0], runErr, boundOutput(npmOut.String())))
	}

	// Only explicitly allowlisted packages may run lifecycle scripts via `npm rebuild <pkg>` (MA-13).
	approved := s.approvedScriptsPolicy()
	if len(approved) > 0 {
		for _, pkg := range installedPkgs {
			if !approved[pkg] {
				continue
			}
			var rebuildOut bytes.Buffer
			rbCmd := exec.CommandContext(ctx, npmExe, append(append([]string(nil), npmPrefix...), "rebuild", pkg, "--no-audit", "--no-fund")...)
			rbCmd.Dir = stagingDir
			rbCmd.Env = buildNpmInstallEnv(runtimeBinDir, homeDir, npmCacheDir, false)
			rbCmd.Stdout = &rebuildOut
			rbCmd.Stderr = &rebuildOut
			rbCleanup, rbIsoErr := applyNpmInstallIsolation(stagingDir, npmCacheDir, runtimeDir, rbCmd)
			if rbIsoErr != nil {
				return rbIsoErr
			}
			rbErr := rbCmd.Run()
			rbCleanup()
			if rbErr != nil {
				return fmt.Errorf("npm rebuild approved package %s: %w (%s)", pkg, rbErr, rebuildOut.String())
			}
		}
	}

	return nil
}

func (s *ToolchainStore) installNodeJS(ctx context.Context, targetVer string, profiles []string) (string, error) {
	if targetVer == "" {
		targetVer = nodeJSVersion
	}
	goos, goarch := s.currentPlatform()
	supported, note := platformSupportFor("nodejs", goos, goarch)
	if !supported {
		return "", fmt.Errorf("%w: %s", ErrToolchainUnsupportedPlatform, note)
	}

	ext := "tar.xz"
	switch goos {
	case "darwin":
		ext = "tar.gz"
	case "windows":
		ext = "zip"
	}
	if goos != "linux" && goos != "darwin" && goos != "windows" {
		return "", fmt.Errorf("%w: unsupported OS %s for Node.js toolchain", ErrToolchainUnsupportedPlatform, goos)
	}
	if targetVer != nodeJSVersion {
		return "", fmt.Errorf("%w: target %s is not the reviewed pinned Node.js %s", ErrTrustPinMissing, targetVer, nodeJSVersion)
	}
	pin, err := nodeArchivePin(goos, goarch, ext)
	if err != nil {
		return "", err
	}

	pkgJSON, installedPkgs, err := buildNodeToolchainPackageJSON(profiles)
	if err != nil {
		return "", err
	}

	if err := s.checkFreeDiskSpace(s.dir); err != nil {
		return "", err
	}

	tarFileName := pin.Name
	tarURL := pin.URL

	installCtx, cancel := context.WithTimeout(ctx, 15*time.Minute)
	defer cancel()
	dependency.ReportPhase(ctx, dependency.PhaseSource)
	dependency.ReportEvent(ctx, "info", "Using reviewed Node.js archive pin from nodejs.org: "+tarFileName)

	scratchRoot := filepath.Join(s.dir, "tmp")
	if err := os.MkdirAll(scratchRoot, 0o755); err != nil {
		return "", fmt.Errorf("%w: %v", ErrToolchainStateWrite, err)
	}
	tmpFile, err := os.CreateTemp(scratchRoot, "node-*."+ext)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrToolchainStateWrite, err)
	}
	tmpTarPath := tmpFile.Name()
	defer func() { _ = os.Remove(tmpTarPath) }()

	dependency.ReportPhase(ctx, dependency.PhaseDownload)
	dlClient := s.downloadHTTPClient()
	if err := downloadBoundedFile(installCtx, dlClient, tarURL, tmpFile, s.maxTarballSize()); err != nil {
		_ = tmpFile.Close()
		return "", err
	}
	if err := tmpFile.Close(); err != nil {
		return "", err
	}
	dependency.ReportPhase(ctx, dependency.PhaseChecksum)
	if err := verifyNodeTarballChecksum(installCtx, dlClient, targetVer, tarFileName, tmpTarPath); err != nil {
		return "", err
	}
	dependency.ReportEvent(ctx, "info", "Verified SHA-256 for "+tarFileName)

	toolchainsRoot := filepath.Join(s.dir, "toolchains")
	stagingDir := filepath.Join(toolchainsRoot, fmt.Sprintf(".staging-nodejs-%s", randHex(6)))
	committed := false
	if err := os.MkdirAll(stagingDir, 0o755); err != nil {
		return "", err
	}
	defer func() {
		if !committed {
			_ = os.RemoveAll(stagingDir)
		}
	}()

	dependency.ReportPhase(ctx, dependency.PhaseExtract)
	runtimeDir := filepath.Join(stagingDir, "runtime")
	if err := extractNodeArchive(installCtx, tmpTarPath, ext, runtimeDir, s.maxExtractSize()); err != nil {
		return "", fmt.Errorf("%w: %w", ErrToolchainExtract, err)
	}
	_ = os.Remove(tmpTarPath)

	npmCacheDir, err := os.MkdirTemp(scratchRoot, "npm-cache-*")
	if err != nil {
		return "", err
	}
	defer func() { _ = os.RemoveAll(npmCacheDir) }()

	if err := s.installNodeDeps(installCtx, runtimeDir, stagingDir, npmCacheDir, pkgJSON, profiles, installedPkgs); err != nil {
		return "", err
	}

	dependency.ReportPhase(ctx, dependency.PhaseHealth)
	if err := s.verifyStaging(installCtx, "nodejs", stagingDir, targetVer); err != nil {
		if dependency.AsError(err) != nil {
			return "", err
		}
		return "", fmt.Errorf("%w: %w", ErrToolchainVerify, err)
	}

	dependency.ReportPhase(ctx, dependency.PhaseActivate)
	activeLink := s.stackDir("nodejs")
	revID, err := s.activateNodeRevision(toolchainsRoot, activeLink, stagingDir, targetVer, profiles)
	if err != nil {
		return "", err
	}
	committed = true
	return revID, nil
}

func (s *ToolchainStore) downloadHTTPClient() *http.Client {
	if s.httpClient != nil {
		return s.httpClient
	}
	return newToolchainHTTPClient(2 * time.Minute)
}

func (s *ToolchainStore) verifyStaging(ctx context.Context, stack, stagingDir, expectedVer string) error {
	if s.verifyStagingFunc != nil {
		return s.verifyStagingFunc(ctx, stack, stagingDir)
	}
	if stack == "nodejs" {
		return verifyNodeJSStaging(ctx, stagingDir, expectedVer)
	}
	return nil
}

func boundOutput(s string) string {
	s = dependency.SanitizeText(s)
	if len(s) > 4096 {
		return s[:4096] + "… (truncated)"
	}
	return s
}
