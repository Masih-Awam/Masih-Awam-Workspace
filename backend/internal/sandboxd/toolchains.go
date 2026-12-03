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
}

type toolchainState struct {
	Installed string `json:"installed,omitempty"`
}

// ToolchainStore manages on-demand language toolchains installed into /state/toolchains/<stack>.
type ToolchainStore struct {
	mu          sync.Mutex
	dir         string
	catalog     map[string]ToolchainSpec
	installFunc func(ctx context.Context, stack string) error
}

// NewToolchainStore creates a toolchain state store under stateDir.
func NewToolchainStore(stateDir string) (*ToolchainStore, error) {
	if err := os.MkdirAll(filepath.Join(stateDir, "toolchains"), 0o755); err != nil {
		return nil, err
	}
	return &ToolchainStore{dir: stateDir, catalog: toolchainCatalog}, nil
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
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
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
	return false
}

func (s *ToolchainStore) item(stack string, spec ToolchainSpec, st toolchainState) toolchain.Item {
	installed := ""
	if s.isInstalledOnDisk(stack, st) {
		installed = st.Installed
	}
	return toolchain.Item{
		Stack:     stack,
		Name:      spec.Name,
		Bundled:   spec.Version,
		Installed: installed,
		Tools:     spec.Tools,
	}
}

// List returns every supported toolchain and whether it is currently installed on disk.
func (s *ToolchainStore) List() ([]toolchain.Item, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, err := s.load()
	if err != nil {
		return nil, err
	}
	items := make([]toolchain.Item, 0, len(s.catalog))
	for stack, spec := range s.catalog {
		items = append(items, s.item(stack, spec, m[stack]))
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
	if m[stack].Installed == spec.Version && s.isInstalledOnDisk(stack, m[stack]) {
		return s.item(stack, spec, m[stack]), nil
	}

	if s.installFunc != nil {
		if err := s.installFunc(ctx, stack); err != nil {
			return toolchain.Item{}, err
		}
	} else if stack == "nodejs" {
		if err := s.installNodeJS(ctx); err != nil {
			return toolchain.Item{}, err
		}
	}

	m[stack] = toolchainState{Installed: spec.Version}
	if err := s.save(m); err != nil {
		return toolchain.Item{}, err
	}
	return s.item(stack, spec, m[stack]), nil
}

func (s *ToolchainStore) installNodeJS(ctx context.Context) error {
	arch := "x64"
	if runtime.GOARCH == "arm64" {
		arch = "arm64"
	}
	tarURL := fmt.Sprintf("https://nodejs.org/dist/v%s/node-v%s-linux-%s.tar.xz", nodeJSVersion, nodeJSVersion, arch)

	installCtx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()

	scratchRoot := filepath.Join(s.dir, "tmp")
	if err := os.MkdirAll(scratchRoot, 0o755); err != nil {
		return err
	}
	tmpFile, err := os.CreateTemp(scratchRoot, "node-*.tar.xz")
	if err != nil {
		return err
	}
	tmpTarPath := tmpFile.Name()
	defer os.Remove(tmpTarPath)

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
		resp, err := (&http.Client{Timeout: 2 * time.Minute}).Do(req)
		if err != nil {
			dlErr = fmt.Errorf("download node.js: %w", err)
		} else {
			if resp.StatusCode != http.StatusOK {
				_ = resp.Body.Close()
				dlErr = fmt.Errorf("download node.js: unexpected status %d", resp.StatusCode)
			} else {
				_, copyErr := io.Copy(tmpFile, resp.Body)
				_ = resp.Body.Close()
				if copyErr == nil {
					dlErr = nil
					break
				}
				dlErr = fmt.Errorf("save node.js archive: %w", copyErr)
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

	stackRoot := s.stackDir("nodejs")
	runtimeDir := filepath.Join(stackRoot, "runtime")
	_ = os.RemoveAll(runtimeDir)
	if err := os.MkdirAll(runtimeDir, 0o755); err != nil {
		return err
	}

	var tarOut bytes.Buffer
	tarCmd := exec.CommandContext(installCtx, "tar", "-xJf", tmpTarPath, "--strip-components=1", "-C", runtimeDir)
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
	defer os.RemoveAll(npmCacheDir)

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

// EnsureFrontendPackages ensures React and Vite packages are installed into the nodejs toolchain directory.
func (s *ToolchainStore) EnsureFrontendPackages(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	stackRoot := s.stackDir("nodejs")
	viteDir := filepath.Join(stackRoot, "node_modules", "vite")
	reactDir := filepath.Join(stackRoot, "node_modules", "react")
	pluginDir := filepath.Join(stackRoot, "node_modules", "@vitejs", "plugin-react")
	if _, err := os.Stat(viteDir); err == nil {
		if _, err2 := os.Stat(reactDir); err2 == nil {
			if _, err3 := os.Stat(pluginDir); err3 == nil {
				return nil
			}
		}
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
	defer os.RemoveAll(tmpInstallDir)

	pkgJSON := "{\n  \"name\": \"masih-awam-toolchain-react\",\n  \"private\": true,\n  \"dependencies\": {\n" +
		toolchain.PackageJSONDeps(false, toolchain.NodeFrontendPackages) + "\n  }\n}\n"
	if err := os.WriteFile(filepath.Join(tmpInstallDir, "package.json"), []byte(pkgJSON), 0o644); err != nil {
		return err
	}

	npmCacheDir, err := os.MkdirTemp(scratchRoot, "fe-cache-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(npmCacheDir)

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
	var cpOut bytes.Buffer
	cpCmd := exec.CommandContext(installCtx, "cp", "-rn", srcNM+"/.", dstNM+"/")
	cpCmd.Stdout = &cpOut
	cpCmd.Stderr = &cpOut
	if err := cpCmd.Run(); err != nil {
		return fmt.Errorf("merge frontend packages: %w (%s)", err, cpOut.String())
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
