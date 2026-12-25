package sandboxd

import (
	"compress/gzip"
	"context"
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
	rustAnalyzerReleaseBase = "https://github.com/rust-lang/rust-analyzer/releases/latest/download/"
	maxLSPBinaryBytes       = 160 << 20
)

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

func (s *ToolchainStore) installTypeScriptLSP(ctx context.Context) error {
	targetDir := s.stackDir("ts-lsp")
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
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
	cmd := exec.CommandContext(installCtx, npmBin, "install", "--prefix", targetDir, "--no-audit", "--no-fund", "typescript-language-server", "typescript")
	cmd.Env = append(os.Environ(), "PATH="+nodeBinDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%w: npm install typescript-language-server failed: %s", ErrToolchainDownload, strings.TrimSpace(string(out)))
	}
	bin := filepath.Join(targetDir, "node_modules", ".bin", "typescript-language-server")
	if out, err := exec.CommandContext(ctx, bin, "--version").CombinedOutput(); err != nil {
		return fmt.Errorf("%w: typescript-language-server verification failed: %s", ErrToolchainVerify, strings.TrimSpace(string(out)))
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
	gz, err := gzip.NewReader(io.LimitReader(resp.Body, maxLSPBinaryBytes))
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
	finalPath := filepath.Join(binDir, "rust-analyzer")
	if err := os.Rename(tmpPath, finalPath); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if out, err := exec.CommandContext(ctx, finalPath, "--version").CombinedOutput(); err != nil {
		return fmt.Errorf("%w: rust-analyzer verification failed: %s", ErrToolchainVerify, strings.TrimSpace(string(out)))
	}
	return nil
}

func (s *ToolchainStore) installGoplsLSP(ctx context.Context) error {
	goBin, err := exec.LookPath("go")
	if err != nil {
		return fmt.Errorf("%w: go toolchain is required to install gopls", ErrToolchainDownload)
	}
	binDir := filepath.Join(s.stackDir("go-lsp"), "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		return err
	}
	installCtx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(installCtx, goBin, "install", "golang.org/x/tools/gopls@latest")
	cmd.Env = append(os.Environ(), "GOBIN="+binDir)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%w: go install gopls failed: %s", ErrToolchainDownload, strings.TrimSpace(string(out)))
	}
	finalPath := filepath.Join(binDir, "gopls")
	if out, err := exec.CommandContext(ctx, finalPath, "version").CombinedOutput(); err != nil {
		return fmt.Errorf("%w: gopls verification failed: %s", ErrToolchainVerify, strings.TrimSpace(string(out)))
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

func probeLSPBinaryVersion(binPath, arg string) (string, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, binPath, arg).CombinedOutput()
	if err != nil {
		return "", false
	}
	firstLine := strings.TrimSpace(strings.SplitN(string(out), "\n", 2)[0])
	fields := strings.Fields(firstLine)
	if len(fields) == 0 {
		return "", false
	}
	return fields[len(fields)-1], true
}

func (s *ToolchainStore) resolveLSPInstalledVersion(stack string, st toolchainState) string {
	managedPath, binName, arg := s.lspManagedBinaryPath(stack)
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
	if s.installFunc != nil {
		return ""
	}

	var candidates []string
	if p, err := exec.LookPath(binName); err == nil {
		candidates = append(candidates, p)
	}
	if stack == "go-lsp" {
		if gp := strings.TrimSpace(os.Getenv("GOPATH")); gp != "" {
			candidates = append(candidates, filepath.Join(gp, "bin", "gopls"))
		}
		if out, err := exec.Command("go", "env", "GOPATH").Output(); err == nil {
			if gp := strings.TrimSpace(string(out)); gp != "" {
				candidates = append(candidates, filepath.Join(gp, "bin", "gopls"))
			}
		}
		if home, err := os.UserHomeDir(); err == nil {
			candidates = append(candidates, filepath.Join(home, "go", "bin", "gopls"))
		}
	}

	seen := make(map[string]bool, len(candidates))
	for _, cand := range candidates {
		if cand == "" || seen[cand] {
			continue
		}
		seen[cand] = true
		info, err := os.Stat(cand)
		if err != nil || info.IsDir() {
			continue
		}
		if ver, ok := probeLSPBinaryVersion(cand, arg); ok {
			return ver
		}
	}
	return ""
}
