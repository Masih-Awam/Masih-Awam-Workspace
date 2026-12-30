package execbroker

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/config"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandboxd"
)

type managedToolchainState struct {
	Installed    string `json:"installed"`
	ProbeVersion string `json:"probeVersion"`
	Revision     string `json:"revision"`
	Verified     bool   `json:"verified"`
	PlatformOS   string `json:"platformOs"`
	PlatformArch string `json:"platformArch"`
	SDKStack     string `json:"sdkStack"`
	SDKVersion   string `json:"sdkVersion"`
}

type managedSnapshot struct {
	states map[string]managedToolchainState
	roots  map[string]string
}

func managedStateRoots() []string {
	var roots []string
	add := func(v string) {
		v = strings.TrimSpace(v)
		if v != "" && filepath.IsAbs(v) {
			roots = append(roots, filepath.Clean(v))
		}
	}
	add(os.Getenv("SANDBOX_TOOLCHAINS_DIR"))
	add(os.Getenv("SANDBOX_STATE_DIR"))
	if xdg := strings.TrimSpace(os.Getenv("XDG_STATE_HOME")); xdg != "" {
		add(filepath.Join(xdg, "mawam", "sandbox"))
	}
	if runtime.GOOS == "windows" {
		add(config.ResolveXDGPaths().SandboxStateDir)
	} else if home, err := os.UserHomeDir(); err == nil {
		add(filepath.Join(home, ".local", "state", "mawam", "sandbox"))
	}
	return uniqueSortedStrings(roots)
}

func loadManagedSnapshot() managedSnapshot {
	snap := managedSnapshot{states: map[string]managedToolchainState{}, roots: map[string]string{}}
	for _, root := range managedStateRoots() {
		raw, err := os.ReadFile(filepath.Join(root, "toolchains.json"))
		if err != nil {
			continue
		}
		var states map[string]managedToolchainState
		if json.Unmarshal(raw, &states) != nil {
			continue
		}
		for stack, st := range states {
			if _, seen := snap.states[stack]; seen {
				continue
			}
			if st.PlatformOS != "" && st.PlatformOS != runtime.GOOS {
				continue
			}
			if st.PlatformArch != "" && st.PlatformArch != runtime.GOARCH {
				continue
			}
			snap.states[stack] = st
			snap.roots[stack] = root
		}
	}
	return snap
}

func (snap managedSnapshot) stackDir(stack string) string {
	root := snap.roots[stack]
	if root == "" {
		return ""
	}
	return filepath.Join(root, "toolchains", stack)
}

func (snap managedSnapshot) healthy(stack string) (string, string, bool) {
	st, ok := snap.states[stack]
	if !ok || st.Installed == "" || !st.Verified || st.ProbeVersion != st.Installed {
		return "", "", false
	}
	dir := snap.stackDir(stack)
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return "", "", false
	}
	realDir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", "", false
	}
	realRoot, err := filepath.EvalSymlinks(snap.roots[stack])
	if err != nil || !isWithinAnyRoot(realDir, []string{realRoot}) {
		return "", "", false
	}
	if _, err := validateApprovedRoot(realDir); err != nil {
		return "", "", false
	}
	return dir, realDir, true
}

// managedProbe builds a trusted ToolProbe for a managed toolchain installed and verified by
// Workspace's ToolchainStore. It returns ok=false when no managed state entry exists so callers
// can fall back to explicitly configured trusted host pins (never untrusted host PATH silently).
func (snap managedSnapshot) managedProbe(name, language, role string) (ToolProbe, bool) {
	stackFor := func() string {
		switch name {
		case "go":
			return "go-sdk"
		case "rustc", "cargo":
			return "rust-sdk"
		case "gopls":
			return "go-lsp"
		case "rust-analyzer":
			return "rust-lsp"
		case "node", "npm":
			return "nodejs"
		case "tsc":
			if _, ok := snap.states["ts-lsp"]; ok {
				return "ts-lsp"
			}
			return "nodejs"
		case "typescript-language-server":
			return "ts-lsp"
		}
		return ""
	}
	stack := stackFor()
	if stack == "" {
		return ToolProbe{}, false
	}
	if _, exists := snap.states[stack]; !exists {
		return ToolProbe{}, false
	}
	probe := ToolProbe{Name: name, Language: language, Role: role, Status: StatusUnavailable, ProvisionSource: "managed"}
	dir, realDir, healthy := snap.healthy(stack)
	if !healthy {
		probe.Status = StatusBlocked
		probe.Reason = "managed toolchain " + stack + " is recorded but missing, unverified, or failed integrity checks"
		return probe, true
	}
	exe := func(base string) string {
		if runtime.GOOS == "windows" && !strings.HasSuffix(strings.ToLower(base), ".exe") {
			return base + ".exe"
		}
		return base
	}
	var bin string
	var prefix []string
	var args []string
	var env []string
	var binDirs []string
	var readPaths []string
	switch stack {
	case "go-sdk":
		bin = filepath.Join(dir, "bin", exe("go"))
		args = []string{"version"}
		env = append(env, "GOROOT="+dir, "GOTOOLCHAIN=local")
		binDirs = append(binDirs, filepath.Join(realDir, "bin"))
		readPaths = append(readPaths, realDir)
	case "rust-sdk":
		if linker, lErr := sandboxd.RustLinker(runtime.GOOS, runtime.GOARCH); lErr != nil {
			probe.Status = StatusBlocked
			probe.Reason = lErr.Error()
			return probe, true
		} else if linker != "" {
			linkerDir := filepath.Dir(linker)
			if valid, vErr := validateApprovedRoot(linkerDir); vErr == nil {
				binDirs = append(binDirs, valid)
				readPaths = append(readPaths, valid)
			}
		}
		base := "rustc"
		if name == "cargo" {
			base = "cargo"
		}
		bin = filepath.Join(dir, "bin", exe(base))
		args = []string{"--version"}
		env = append(env, "RUST_SRC_PATH="+filepath.Join(dir, "lib", "rustlib", "src", "rust", "library"))
		binDirs = append(binDirs, filepath.Join(realDir, "bin"))
		readPaths = append(readPaths, realDir)
	case "go-lsp":
		bin = filepath.Join(dir, "bin", exe("gopls"))
		args = []string{"version"}
		readPaths = append(readPaths, realDir)
		if sdkDir, sdkReal, ok := snap.healthy("go-sdk"); ok {
			_ = sdkDir
			binDirs = append(binDirs, filepath.Join(sdkReal, "bin"))
			readPaths = append(readPaths, sdkReal)
			env = append(env, "GOROOT="+snap.stackDir("go-sdk"), "GOTOOLCHAIN=local")
		}
	case "rust-lsp":
		bin = filepath.Join(dir, "bin", exe("rust-analyzer"))
		args = []string{"--version"}
		readPaths = append(readPaths, realDir)
		if _, sdkReal, ok := snap.healthy("rust-sdk"); ok {
			binDirs = append(binDirs, filepath.Join(sdkReal, "bin"))
			readPaths = append(readPaths, sdkReal)
		}
		env = append(env, "RUST_SRC_PATH="+filepath.Join(snap.stackDir("rust-sdk"), "lib", "rustlib", "src", "rust", "library"))
		if linker, lErr := sandboxd.RustLinker(runtime.GOOS, runtime.GOARCH); lErr == nil && linker != "" {
			linkerDir := filepath.Dir(linker)
			if valid, vErr := validateApprovedRoot(linkerDir); vErr == nil {
				binDirs = append(binDirs, valid)
				readPaths = append(readPaths, valid)
			}
		}
	case "nodejs":
		runtimeDir := filepath.Join(realDir, "runtime")
		nodeBin := filepath.Join(runtimeDir, "bin", exe("node"))
		binDirs = append(binDirs, filepath.Join(runtimeDir, "bin"))
		readPaths = append(readPaths, realDir)
		switch name {
		case "node":
			bin = nodeBin
			args = []string{"--version"}
		case "npm":
			npmBin := filepath.Join(runtimeDir, "bin", "npm")
			if runtime.GOOS == "windows" {
				npmCLI := filepath.Join(runtimeDir, "node_modules", "npm", "bin", "npm-cli.js")
				bin = nodeBin
				prefix = []string{npmCLI}
				args = []string{"--version"}
			} else {
				bin = npmBin
				args = []string{"--version"}
			}
		case "tsc":
			js := filepath.Join(realDir, "node_modules", "typescript", "bin", "tsc")
			if info, sErr := os.Stat(js); sErr == nil && !info.IsDir() {
				bin = nodeBin
				prefix = []string{js}
			} else {
				bin = filepath.Join(realDir, "node_modules", ".bin", exe("tsc"))
			}
			args = []string{"--version"}
		}
	case "ts-lsp":
		nodeStack := snap.stackDir("nodejs")
		nodeReal := nodeStack
		if _, nr, ok := snap.healthy("nodejs"); ok {
			nodeReal = nr
		} else if resolved, rErr := filepath.EvalSymlinks(nodeStack); rErr == nil {
			nodeReal = resolved
		}
		nodeRuntime := filepath.Join(nodeReal, "runtime")
		bin = filepath.Join(nodeRuntime, "bin", exe("node"))
		if name == "typescript-language-server" {
			prefix = []string{filepath.Join(realDir, "node_modules", "typescript-language-server", "lib", "cli.mjs")}
		} else {
			prefix = []string{filepath.Join(realDir, "node_modules", "typescript", "bin", "tsc")}
		}
		args = []string{"--version"}
		readPaths = append(readPaths, realDir)
		if nodeReal != "" {
			binDirs = append(binDirs, filepath.Join(nodeRuntime, "bin"))
			readPaths = append(readPaths, nodeReal)
		}
	default:
		return ToolProbe{}, false
	}
	info, err := os.Stat(bin)
	if err != nil || info.IsDir() {
		probe.Status = StatusBlocked
		probe.Reason = "managed binary is missing: " + bin
		return probe, true
	}
	envForProbe := probeSanitizedEnv("")
	if len(binDirs) > 0 {
		pathVal := strings.Join(binDirs, string(os.PathListSeparator))
		if existing := envPathValue(envForProbe); existing != "" {
			pathVal += string(os.PathListSeparator) + existing
		}
		envForProbe = appendToolEnv(envForProbe, []string{"PATH=" + pathVal})
	}
	envForProbe = appendToolEnv(envForProbe, env)
	out, runErr := runBoundedProbe(bin, envForProbe, append(append([]string(nil), prefix...), args...)...)
	if runErr != nil {
		probe.Status = StatusBlocked
		probe.Reason = name + " managed probe failed: " + firstLine(out)
		return probe, true
	}
	if idx := strings.IndexByte(out, '\n'); idx >= 0 {
		out = strings.TrimSpace(out[:idx])
	}
	probe.Status = StatusSupported
	probe.Version = out
	probe.Trusted = true
	probe.ProvisionSource = "managed"
	probe.BinaryPath = bin
	probe.BinaryArgs = prefix
	probe.BinarySHA256 = fileSHA256Hex(bin)
	probe.ReadOnlyPaths = uniqueSortedStrings(readPaths)
	probe.BinDirs = uniqueSortedStrings(binDirs)
	probe.Env = uniqueEnvEntries(env)
	return probe, true
}

func envPathValue(env []string) string {
	for _, e := range env {
		if strings.HasPrefix(e, "PATH=") {
			return strings.TrimPrefix(e, "PATH=")
		}
	}
	return ""
}

func firstLine(s string) string {
	if idx := strings.IndexByte(s, '\n'); idx >= 0 {
		s = s[:idx]
	}
	return strings.TrimSpace(s)
}

func uniqueEnvEntries(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, e := range in {
		key := e
		if idx := strings.IndexByte(e, '='); idx > 0 {
			key = e[:idx]
		}
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, e)
	}
	sort.Strings(out)
	return out
}

func mergeProbeEnv(a, b []string) []string {
	out := append([]string(nil), a...)
	out = append(out, b...)
	seen := map[string]bool{}
	var filtered []string
	for i := len(out) - 1; i >= 0; i-- {
		key := out[i]
		if idx := strings.IndexByte(out[i], '='); idx > 0 {
			key = out[i][:idx]
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		filtered = append(filtered, out[i])
	}
	// preserve order of first occurrence (sorted result already stable enough)
	sort.Strings(filtered)
	return filtered
}
