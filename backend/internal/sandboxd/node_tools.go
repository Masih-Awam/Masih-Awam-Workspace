package sandboxd

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const (
	nodeWindowsExeSuffix = ".exe"
	nodeUnixBinDirName   = "bin"
)

// nodeBinaryInRuntime returns the managed node executable path for a runtime directory
// (the directory that contains bin/ and node_modules/).
func nodeBinaryInRuntime(runtimeDir string) string {
	name := "node"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return filepath.Join(runtimeDir, "bin", name)
}

// nodeStackBinary returns the managed node executable path for a toolchain stack root
// (the directory containing runtime/ and node_modules/).
func nodeStackBinary(stackDir string) string {
	return nodeBinaryInRuntime(filepath.Join(stackDir, "runtime"))
}

func stackRuntimeBinDir(stackDir string) string {
	return filepath.Join(stackDir, "runtime", "bin")
}

func runtimeBinDir(runtimeDir string) string {
	return filepath.Join(runtimeDir, "bin")
}

// npmCommandSpec returns the executable and leading arguments for npm in a runtime directory.
func npmCommandSpec(runtimeDir string) (string, []string) {
	if runtime.GOOS == "windows" {
		return nodeBinaryInRuntime(runtimeDir), []string{
			filepath.Join(runtimeDir, "node_modules", "npm", "bin", "npm-cli.js"),
		}
	}
	return filepath.Join(runtimeDir, "bin", "npm"), nil
}

// sandboxPathEnv builds a deterministic PATH value with the platform separator.
func sandboxPathEnv(extra ...string) string {
	sep := ":"
	parts := append([]string(nil), extra...)
	if runtime.GOOS == "windows" {
		sep = ";"
		sysRoot := strings.TrimSpace(os.Getenv("SystemRoot"))
		if sysRoot == "" {
			sysRoot = `C:\Windows`
		}
		parts = append(parts, filepath.Join(sysRoot, "System32"), sysRoot)
	} else {
		parts = append(parts, "/usr/local/bin", "/usr/bin", "/bin")
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p == "" {
			continue
		}
		key := p
		if runtime.GOOS == "windows" {
			key = strings.ToLower(p)
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, p)
	}
	return strings.Join(out, sep)
}

// resolveNodeBinScript locates the package-provided JS entrypoint for a tool name inside
// a node_modules directory. On Windows this avoids cmd.exe .cmd shims entirely.
func resolveNodeBinScript(modulesRoot, toolName string) (string, error) {
	root := filepath.Join(modulesRoot, "node_modules")
	entries, err := os.ReadDir(root)
	if err != nil {
		return "", fmt.Errorf("read node_modules: %w", err)
	}
	var candidates []string
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		name := entry.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		if strings.HasPrefix(name, "@") {
			subs, serr := os.ReadDir(filepath.Join(root, name))
			if serr != nil {
				continue
			}
			for _, sub := range subs {
				if sub.IsDir() {
					candidates = append(candidates, filepath.Join(root, name, sub.Name()))
				}
			}
			continue
		}
		candidates = append(candidates, filepath.Join(root, name))
	}
	for _, pkgDir := range candidates {
		raw, rerr := os.ReadFile(filepath.Join(pkgDir, "package.json"))
		if rerr != nil {
			continue
		}
		var pkg struct {
			Name string          `json:"name"`
			Bin  json.RawMessage `json:"bin"`
		}
		if json.Unmarshal(raw, &pkg) != nil || len(pkg.Bin) == 0 {
			continue
		}
		var entry string
		var asString string
		if json.Unmarshal(pkg.Bin, &asString) == nil {
			base := filepath.Base(pkg.Name)
			if filepath.Base(asString) == toolName || base == toolName || strings.TrimPrefix(pkg.Name, "@") == toolName {
				entry = asString
			}
		} else {
			var asMap map[string]string
			if json.Unmarshal(pkg.Bin, &asMap) == nil {
				entry = asMap[toolName]
			}
		}
		if entry == "" {
			continue
		}
		script := filepath.Clean(filepath.Join(pkgDir, filepath.FromSlash(entry)))
		rel, rerr := filepath.Rel(pkgDir, script)
		if rerr != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) || filepath.IsAbs(rel) {
			continue
		}
		if info, serr := os.Stat(script); serr == nil && !info.IsDir() {
			abs, aerr := filepath.Abs(script)
			if aerr == nil {
				return abs, nil
			}
			return script, nil
		}
	}
	return "", fmt.Errorf("no package bin script for %q under %s", toolName, modulesRoot)
}

// nodeToolInvocation resolves how to execute a node_modules .bin tool on the current OS.
func nodeToolInvocation(nodeStackDir, modulesRoot, toolName string, args ...string) (string, []string, error) {
	if runtime.GOOS != "windows" {
		return filepath.Join(modulesRoot, "node_modules", ".bin", toolName), append([]string(nil), args...), nil
	}
	script, err := resolveNodeBinScript(modulesRoot, toolName)
	if err != nil {
		return "", nil, err
	}
	exe := nodeStackBinary(nodeStackDir)
	argv := append([]string{script}, args...)
	return exe, argv, nil
}

func nodeToolOnDisk(modulesRoot, toolName string) bool {
	if toolName == "node" {
		return false
	}
	if runtime.GOOS == "windows" {
		_, err := resolveNodeBinScript(modulesRoot, toolName)
		return err == nil
	}
	info, err := os.Stat(filepath.Join(modulesRoot, "node_modules", ".bin", toolName))
	return err == nil && !info.IsDir()
}

// linkNodeModulesEntry creates a directory junction on Windows or symlink on Unix.
func linkNodeModulesEntry(src, dst string) error {
	if runtime.GOOS == "windows" {
		info, err := os.Stat(src)
		if err != nil {
			return err
		}
		if info.IsDir() {
			return createWindowsJunction(src, dst)
		}
		// Regular files can be copied safely.
		return copyFilePreserve(src, dst, info.Mode().Perm())
	}
	return os.Symlink(src, dst)
}

func copyFilePreserve(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := out.ReadFrom(in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

// platformRuntimeEnv returns minimal HOME/TEMP/APPDATA variables using platform conventions.
func platformRuntimeEnv(homeDir, tmpDir string) []string {
	if runtime.GOOS == "windows" {
		sysRoot := strings.TrimSpace(os.Getenv("SystemRoot"))
		if sysRoot == "" {
			sysRoot = `C:\Windows`
		}
		drive := filepath.VolumeName(sysRoot)
		if drive == "" {
			drive = `C:`
		}
		return []string{
			"HOME=" + homeDir,
			"USERPROFILE=" + homeDir,
			"TEMP=" + tmpDir,
			"TMP=" + tmpDir,
			"TMPDIR=" + tmpDir,
			"LOCALAPPDATA=" + filepath.Join(homeDir, "AppData", "Local"),
			"APPDATA=" + filepath.Join(homeDir, "AppData", "Roaming"),
			"SYSTEMROOT=" + sysRoot,
			"WINDIR=" + sysRoot,
			"SYSTEMDRIVE=" + drive,
			"COMSPEC=" + filepath.Join(sysRoot, "System32", "cmd.exe"),
			"PATHEXT=.COM;.EXE;.BAT;.CMD;.VBS;.VBE;.JS;.JSE;.WSF;.WSH;.MSC",
			"OS=Windows_NT",
		}
	}
	return []string{
		"HOME=" + homeDir,
		"TMPDIR=" + tmpDir,
		"TEMP=" + tmpDir,
		"TMP=" + tmpDir,
		"LANG=C.UTF-8",
	}
}

func nodeRuntimeHasNpm(runtimeDir string) bool {
	exe, prefix := npmCommandSpec(runtimeDir)
	if _, err := os.Stat(exe); err != nil {
		return false
	}
	if len(prefix) == 0 {
		info, err := os.Stat(exe)
		return err == nil && !info.IsDir()
	}
	for _, arg := range prefix {
		if !filepath.IsAbs(arg) {
			continue
		}
		if info, err := os.Stat(arg); err != nil || info.IsDir() {
			return false
		}
	}
	return true
}

// ensurePlatformHomeDirs creates Windows AppData subdirectories used by browsers/toolchains.
func ensurePlatformHomeDirs(homeDir string) {
	if runtime.GOOS != "windows" || homeDir == "" {
		return
	}
	_ = os.MkdirAll(filepath.Join(homeDir, "AppData", "Local"), 0o700)
	_ = os.MkdirAll(filepath.Join(homeDir, "AppData", "Roaming"), 0o700)
}

func rustAnalyzerBinaryName() string {
	if runtime.GOOS == "windows" {
		return "rust-analyzer.exe"
	}
	return "rust-analyzer"
}

// WorkloadPathEnv returns a platform-correct PATH value for sandboxed tool workloads.
func WorkloadPathEnv(extra ...string) string { return sandboxPathEnv(extra...) }

// WorkloadPlatformEnv returns platform HOME/TEMP/APPDATA variables for sandboxed workloads.
func WorkloadPlatformEnv(homeDir, tmpDir string) []string { return platformRuntimeEnv(homeDir, tmpDir) }
