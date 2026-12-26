package sandboxd

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const (
	rustAnalyzerReleaseTag  = "2025-04-28"
	rustAnalyzerReleaseBase = "https://github.com/rust-lang/rust-analyzer/releases/download/" + rustAnalyzerReleaseTag + "/"
	pinnedTSLSPVersion      = "4.3.3"
	pinnedTSVersion         = "5.8.3"
	pinnedGoplsVersion      = "v0.18.1"
	maxLSPBinaryBytes       = 160 << 20
	maxLSPProbeOutputBytes  = 16 << 10
)

// rustAnalyzerChecksums maps pinned release asset names to approved SHA-256 digests.
// Any asset without a verified digest fails closed until provisioned by the operator.
var rustAnalyzerChecksums = map[string]string{}

func isLSPStack(stack string) bool {
	return stack == "ts-lsp" || stack == "rust-lsp" || stack == "go-lsp"
}

func (s *ToolchainStore) isLSPInstalledOnDisk(stack string) bool {
	dir := s.stackDir(stack)
	switch stack {
	case "ts-lsp":
		info, err := os.Stat(filepath.Join(dir, "node_modules", ".bin", "typescript-language-server"))
		return err == nil && !info.IsDir()
	case "rust-lsp":
		info, err := os.Stat(filepath.Join(dir, "bin", "rust-analyzer"))
		return err == nil && !info.IsDir()
	case "go-lsp":
		info, err := os.Stat(filepath.Join(dir, "bin", "gopls"))
		return err == nil && !info.IsDir()
	default:
		return false
	}
}

func (s *ToolchainStore) installLSPToolchain(ctx context.Context, stack string) error {
	switch stack {
	case "ts-lsp":
		return s.installTypeScriptLSP(ctx)
	case "rust-lsp":
		return s.installRustAnalyzerLSP(ctx)
	case "go-lsp":
		return s.installGoplsLSP(ctx)
	default:
		return ErrUnknownToolchain
	}
}

func sanitizedLSPEnv(workDir, pathEnv string, extra ...string) []string {
	env := []string{
		"PATH=" + pathEnv,
		"HOME=" + filepath.Join(workDir, "home"),
		"TMPDIR=" + filepath.Join(workDir, "tmp"),
		"LANG=C.UTF-8",
	}
	return append(env, extra...)
}

func (s *ToolchainStore) installTypeScriptLSP(ctx context.Context) error {
	targetDir := s.stackDir("ts-lsp")
	scratchDir := filepath.Join(targetDir, ".scratch")
	if err := os.MkdirAll(filepath.Join(scratchDir, "home"), 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(scratchDir, "tmp"), 0o755); err != nil {
		return err
	}
	npmBin := filepath.Join(s.stackDir("nodejs"), "runtime", "bin", "npm")
	nodeBinDir := filepath.Join(s.stackDir("nodejs"), "runtime", "bin")
	if _, err := os.Stat(npmBin); err != nil {
		found, lErr := exec.LookPath("npm")
		if lErr != nil {
			return fmt.Errorf("%w: npm is required to install typescript-language-server", ErrToolchainDownload)
		}
		npmBin = found
		nodeBinDir = filepath.Dir(found)
	}
	installCtx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	pathEnv := nodeBinDir + ":/usr/local/bin:/usr/bin:/bin"
	cmd := exec.CommandContext(
		installCtx,
		npmBin,
		"install",
		"--prefix", targetDir,
		"--ignore-scripts",
		"--no-audit",
		"--no-fund",
		"typescript-language-server@"+pinnedTSLSPVersion,
		"typescript@"+pinnedTSVersion,
	)
	cmd.Env = sanitizedLSPEnv(
		scratchDir,
		pathEnv,
		"npm_config_ignore_scripts=true",
		"npm_config_registry=https://registry.npmjs.org",
		"npm_config_cache="+filepath.Join(scratchDir, "npm-cache"),
	)
	if out, err := runBoundedLSPCmd(cmd); err != nil {
		return fmt.Errorf("%w: npm install typescript-language-server failed: %s", ErrToolchainDownload, strings.TrimSpace(out))
	}
	bin := filepath.Join(targetDir, "node_modules", ".bin", "typescript-language-server")
	if _, ok := probeLSPBinaryVersion(bin, "--version"); !ok {
		return fmt.Errorf("%w: typescript-language-server verification failed", ErrToolchainVerify)
	}
	return nil
}

func rustAnalyzerAsset(goos, goarch string) (string, error) {
	switch goos + "/" + goarch {
	case "linux/amd64":
		return "rust-analyzer-x86_64-unknown-linux-gnu.gz", nil
	case "linux/arm64":
		return "rust-analyzer-aarch64-unknown-linux-gnu.gz", nil
	case "darwin/arm64":
		return "rust-analyzer-aarch64-apple-darwin.gz", nil
	case "darwin/amd64":
		return "rust-analyzer-x86_64-apple-darwin.gz", nil
	default:
		return "", fmt.Errorf("%w: rust-analyzer standalone binary unsupported on %s/%s", ErrToolchainDownload, goos, goarch)
	}
}

func (s *ToolchainStore) installRustAnalyzerLSP(ctx context.Context) error {
	goos, goarch := s.currentPlatform()
	if goos == "" {
		goos, goarch = runtime.GOOS, runtime.GOARCH
	}
	asset, err := rustAnalyzerAsset(goos, goarch)
	if err != nil {
		return err
	}
	expectedSHA, ok := rustAnalyzerChecksums[asset]
	if !ok || len(expectedSHA) != 64 {
		return fmt.Errorf("%w: pinned SHA-256 checksum not provisioned for %s (%s)", ErrToolchainChecksum, asset, rustAnalyzerReleaseTag)
	}
	binDir := filepath.Join(s.stackDir("rust-lsp"), "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		return err
	}
	dlCtx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(dlCtx, http.MethodGet, rustAnalyzerReleaseBase+asset, nil)
	if err != nil {
		return err
	}
	client := newToolchainHTTPClient(3 * time.Minute)
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrToolchainEgress, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: HTTP %d downloading %s", ErrToolchainDownload, resp.StatusCode, asset)
	}

	hasher := sha256.New()
	limitedBody := io.TeeReader(io.LimitReader(resp.Body, maxLSPBinaryBytes), hasher)
	gz, err := gzip.NewReader(limitedBody)
	if err != nil {
		return fmt.Errorf("%w: invalid gzip archive: %v", ErrToolchainDownload, err)
	}
	defer func() { _ = gz.Close() }()

	tmpPath := filepath.Join(binDir, "rust-analyzer.tmp")
	f, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, io.LimitReader(gz, maxLSPBinaryBytes)); err != nil {
		_ = f.Close()
		_ = os.Remove(tmpPath)
		return fmt.Errorf("%w: %v", ErrToolchainDownload, err)
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(limitedBody, 64<<10))
	gotSHA := hex.EncodeToString(hasher.Sum(nil))
	if !strings.EqualFold(gotSHA, expectedSHA) {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("%w: rust-analyzer checksum mismatch (got %s, want %s)", ErrToolchainChecksum, gotSHA, expectedSHA)
	}
	finalPath := filepath.Join(binDir, "rust-analyzer")
	if err := os.Rename(tmpPath, finalPath); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if _, ok := probeLSPBinaryVersion(finalPath, "--version"); !ok {
		_ = os.Remove(finalPath)
		return fmt.Errorf("%w: rust-analyzer verification failed", ErrToolchainVerify)
	}
	return nil
}

func (s *ToolchainStore) installGoplsLSP(ctx context.Context) error {
	goBin, err := exec.LookPath("go")
	if err != nil {
		return fmt.Errorf("%w: go toolchain is required to install gopls", ErrToolchainDownload)
	}
	stackDir := s.stackDir("go-lsp")
	binDir := filepath.Join(stackDir, "bin")
	scratchDir := filepath.Join(stackDir, ".scratch")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(scratchDir, "home"), 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(scratchDir, "tmp"), 0o755); err != nil {
		return err
	}
	installCtx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(installCtx, goBin, "install", "golang.org/x/tools/gopls@"+pinnedGoplsVersion)
	cmd.Env = sanitizedLSPEnv(
		scratchDir,
		filepath.Dir(goBin)+":/usr/local/bin:/usr/bin:/bin",
		"GOBIN="+binDir,
		"GOPATH="+filepath.Join(scratchDir, "gopath"),
		"GOCACHE="+filepath.Join(scratchDir, "gocache"),
		"GOMODCACHE="+filepath.Join(scratchDir, "gomodcache"),
		"GOPROXY=https://proxy.golang.org,direct",
		"GOSUMDB=sum.golang.org",
	)
	if out, err := runBoundedLSPCmd(cmd); err != nil {
		return fmt.Errorf("%w: go install gopls failed: %s", ErrToolchainDownload, strings.TrimSpace(out))
	}
	finalPath := filepath.Join(binDir, "gopls")
	if _, ok := probeLSPBinaryVersion(finalPath, "version"); !ok {
		_ = os.Remove(finalPath)
		return fmt.Errorf("%w: gopls verification failed", ErrToolchainVerify)
	}
	return nil
}

func (s *ToolchainStore) lspManagedBinaryPath(stack string) (string, string, string) {
	dir := s.stackDir(stack)
	switch stack {
	case "ts-lsp":
		return filepath.Join(dir, "node_modules", ".bin", "typescript-language-server"), "typescript-language-server", "--version"
	case "rust-lsp":
		return filepath.Join(dir, "bin", "rust-analyzer"), "rust-analyzer", "--version"
	case "go-lsp":
		return filepath.Join(dir, "bin", "gopls"), "gopls", "version"
	default:
		return "", "", ""
	}
}

func runBoundedLSPCmd(cmd *exec.Cmd) (string, error) {
	var buf bytes.Buffer
	w := &limitedLSPWriter{buf: &buf, limit: maxLSPProbeOutputBytes}
	cmd.Stdout = w
	cmd.Stderr = w
	err := cmd.Run()
	return buf.String(), err
}

type limitedLSPWriter struct {
	buf   *bytes.Buffer
	limit int
}

func (w *limitedLSPWriter) Write(p []byte) (int, error) {
	rem := w.limit - w.buf.Len()
	if rem > 0 {
		if len(p) <= rem {
			w.buf.Write(p)
		} else {
			w.buf.Write(p[:rem])
		}
	}
	return len(p), nil
}

func probeLSPBinaryVersion(binPath, arg string) (string, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, binPath, arg)
	cmd.Env = []string{
		"PATH=" + filepath.Dir(binPath) + ":/usr/local/bin:/usr/bin:/bin",
		"HOME=/tmp",
		"TMPDIR=/tmp",
		"LANG=C.UTF-8",
	}
	out, err := runBoundedLSPCmd(cmd)
	if err != nil {
		return "", false
	}
	firstLine := strings.TrimSpace(strings.SplitN(out, "\n", 2)[0])
	fields := strings.Fields(firstLine)
	if len(fields) == 0 {
		return "", false
	}
	return fields[len(fields)-1], true
}

func (s *ToolchainStore) resolveLSPInstalledVersion(stack string, st toolchainState) string {
	managedPath, _, arg := s.lspManagedBinaryPath(stack)
	if managedPath == "" {
		return ""
	}
	if info, err := os.Stat(managedPath); err == nil && !info.IsDir() {
		if s.installFunc != nil {
			return st.Installed
		}
		if ver, ok := probeLSPBinaryVersion(managedPath, arg); ok {
			return ver
		}
		return st.Installed
	}
	return ""
}
