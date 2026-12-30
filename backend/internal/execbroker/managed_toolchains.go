package execbroker

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/config"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandboxd"
)

type managedToolchainState struct {
	Installed    string            `json:"installed"`
	Components   map[string]string `json:"components"`
	ProbeVersion string            `json:"probeVersion"`
	Revision     string            `json:"revision"`
	Verified     bool              `json:"verified"`
	PlatformOS   string            `json:"platformOs"`
	PlatformArch string            `json:"platformArch"`
	SDKStack     string            `json:"sdkStack"`
	SDKVersion   string            `json:"sdkVersion"`
	SDKRevision  string            `json:"sdkRevision"`
	SDKIdentity  string            `json:"sdkIdentity"`
	SDKHostPath  string            `json:"sdkHostPath"`
	SDKHostRoot  string            `json:"sdkHostRoot"`
	SDKHostCargo string            `json:"sdkHostCargo"`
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

// verifiedStack enforces recorded metadata, directory containment, persisted
// executable digests, and non-symlink resolution before any binary is executed.
func (snap managedSnapshot) verifiedStack(stack string) (string, string, managedToolchainState, error) {
	dir, realDir, ok := snap.healthy(stack)
	if !ok {
		return "", "", managedToolchainState{}, fmt.Errorf("managed toolchain %s is recorded but missing, unverified, or outside approved roots", stack)
	}
	st := snap.states[stack]
	if err := sandboxd.VerifyManagedComponentIdentity(stack, dir, st.Components, runtime.GOOS, runtime.GOARCH); err != nil {
		return "", "", managedToolchainState{}, fmt.Errorf("managed toolchain %s failed persisted executable identity verification: %v", stack, err)
	}
	return dir, realDir, st, nil
}

func managedExe(base string) string {
	if runtime.GOOS == "windows" && !strings.HasSuffix(strings.ToLower(base), ".exe") {
		return base + ".exe"
	}
	return base
}

func componentDigest(st managedToolchainState, rel string) string {
	if st.Components == nil {
		return ""
	}
	return st.Components[rel]
}

func resolveManagedLinkerPaths(info sandboxd.RustLinkerInfo) (binDirs, readPaths, env []string, err error) {
	for _, d := range info.ReadOnlyDirs {
		valid, vErr := validateApprovedRoot(d)
		if vErr != nil {
			return nil, nil, nil, fmt.Errorf("Rust linker root rejected: %v", vErr)
		}
		readPaths = append(readPaths, valid)
	}
	for _, d := range info.BinDirs {
		valid, vErr := validateApprovedRoot(d)
		if vErr != nil {
			return nil, nil, nil, fmt.Errorf("Rust linker bin directory rejected: %v", vErr)
		}
		binDirs = append(binDirs, valid)
		readPaths = append(readPaths, valid)
	}
	// Rebuild INCLUDE/LIB strictly from approved directories; never forward raw host env.
	var includes, libs []string
	for _, d := range info.IncludeDirs {
		valid, vErr := validateApprovedRoot(d)
		if vErr != nil {
			return nil, nil, nil, fmt.Errorf("Rust linker include directory rejected: %v", vErr)
		}
		includes = append(includes, valid)
		readPaths = append(readPaths, valid)
	}
	for _, d := range info.LibDirs {
		valid, vErr := validateApprovedRoot(d)
		if vErr != nil {
			return nil, nil, nil, fmt.Errorf("Rust linker lib directory rejected: %v", vErr)
		}
		libs = append(libs, valid)
		readPaths = append(readPaths, valid)
	}
	if len(includes) > 0 {
		env = append(env, "INCLUDE="+strings.Join(includes, ";"))
	}
	if len(libs) > 0 {
		env = append(env, "LIB="+strings.Join(libs, ";"))
	}
	return binDirs, uniqueSortedStrings(readPaths), env, nil
}

func goHostOverrideEnabled() bool {
	if strings.TrimSpace(os.Getenv("MAWAM_GO_BIN")) != "" {
		return true
	}
	return strings.EqualFold(strings.TrimSpace(os.Getenv("MAWAM_GO_HOST_OVERRIDE")), "true")
}

func rustHostOverrideEnabled() bool {
	return strings.EqualFold(strings.TrimSpace(os.Getenv("MAWAM_RUST_HOST_OVERRIDE")), "true")
}

func verifyHashFile(path, expected string) (string, error) {
	if path == "" || len(expected) != 64 || !isValidSHA256Hex(expected) {
		return "", errors.New("missing host binary identity")
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(resolved)
	if err != nil || info.IsDir() {
		return "", errors.New("host binary missing or not a regular file")
	}
	sum := fileSHA256Hex(resolved)
	if sum == "" || !strings.EqualFold(sum, expected) {
		return "", errors.New("host binary SHA-256 no longer matches verified binding")
	}
	if _, vErr := validateApprovedRoot(filepath.Dir(resolved)); vErr != nil {
		return "", fmt.Errorf("host binary root rejected: %v", vErr)
	}
	return resolved, nil
}

func validateHostGoBinding(st managedToolchainState) (bin, root string, err error) {
	if st.SDKStack != "host-go" || !goHostOverrideEnabled() {
		return "", "", errors.New("explicit host Go override is no longer enabled")
	}
	bin, err = verifyHashFile(st.SDKHostPath, st.SDKRevision)
	if err != nil {
		return "", "", fmt.Errorf("host Go identity invalid: %v", err)
	}
	if explicit := strings.TrimSpace(os.Getenv("MAWAM_GO_BIN")); explicit != "" {
		want, wErr := filepath.EvalSymlinks(explicit)
		if wErr != nil || !platformPathEqualForBroker(want, bin) {
			return "", "", errors.New("MAWAM_GO_BIN no longer matches the verified host Go binding")
		}
	}
	root = st.SDKHostRoot
	if root == "" {
		return "", "", errors.New("host Go GOROOT binding is missing")
	}
	if info, sErr := os.Stat(filepath.Join(root, "src", "runtime")); sErr != nil || !info.IsDir() {
		return "", "", errors.New("host Go GOROOT binding is incomplete")
	}
	if valid, vErr := validateApprovedRoot(root); vErr != nil {
		return "", "", fmt.Errorf("host Go GOROOT root rejected: %v", vErr)
	} else {
		root = valid
	}
	return bin, root, nil
}

func validateHostRustBinding(st managedToolchainState) (rustc, cargo, sysroot string, err error) {
	if st.SDKStack != "host-rust" || !rustHostOverrideEnabled() {
		return "", "", "", errors.New("explicit host Rust override is no longer enabled")
	}
	parts := strings.SplitN(st.SDKRevision, ":", 2)
	if len(parts) != 2 || len(parts[0]) != 64 || len(parts[1]) != 64 {
		return "", "", "", errors.New("host Rust binding has malformed revision identity")
	}
	rustc, err = verifyHashFile(st.SDKHostPath, parts[0])
	if err != nil {
		return "", "", "", fmt.Errorf("host rustc identity invalid: %v", err)
	}
	cargo, err = verifyHashFile(st.SDKHostCargo, parts[1])
	if err != nil {
		return "", "", "", fmt.Errorf("host cargo identity invalid: %v", err)
	}
	sysroot = st.SDKHostRoot
	if sysroot == "" {
		return "", "", "", errors.New("host Rust sysroot binding is missing")
	}
	if info, sErr := os.Stat(filepath.Join(sysroot, "lib", "rustlib", "src", "rust", "library")); sErr != nil || !info.IsDir() {
		return "", "", "", errors.New("host Rust sysroot rust-src binding is incomplete")
	}
	if valid, vErr := validateApprovedRoot(sysroot); vErr != nil {
		return "", "", "", fmt.Errorf("host Rust sysroot root rejected: %v", vErr)
	} else {
		sysroot = valid
	}
	return rustc, cargo, sysroot, nil
}

func managedBindingExpected(stack, version, revision string) string {
	return "managed:" + stack + ":" + version + ":" + revision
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
		// Explicit host-bound LSP companions may resolve host go/cargo/rustc.
		if name == "go" {
			if p, ok := snap.hostCompanionProbe("go", language, role); ok {
				return p, true
			}
		}
		if name == "cargo" || name == "rustc" {
			if p, ok := snap.hostCompanionProbe(name, language, role); ok {
				return p, true
			}
		}
		return ToolProbe{}, false
	}
	probe := ToolProbe{Name: name, Language: language, Role: role, Status: StatusUnavailable, ProvisionSource: "managed"}
	block := func(reason string) (ToolProbe, bool) {
		probe.Status = StatusBlocked
		probe.Reason = reason
		return probe, true
	}
	var dir, realDir string
	var st managedToolchainState
	var err error
	if stack == "go-lsp" || stack == "rust-lsp" {
		if existing, ok := snap.states[stack]; ok {
			if dir, realDir, st, err = snap.verifiedStack(stack); err != nil {
				return block(err.Error())
			}
			if existing.SDKStack == "host-go" || existing.SDKStack == "host-rust" {
				probe.ProvisionSource = "host_override_explicit"
			}
		}
	} else if stack == "nodejs" || stack == "ts-lsp" {
		var healthy bool
		if dir, realDir, healthy = snap.healthy(stack); healthy {
			st = snap.states[stack]
		} else {
			return block("managed toolchain " + stack + " is recorded but missing, unverified, or failed integrity checks")
		}
	} else {
		if dir, realDir, st, err = snap.verifiedStack(stack); err != nil {
			return block(err.Error())
		}
	}
	var bin string
	var prefix []string
	var args []string
	var env []string
	var binDirs []string
	var readPaths []string
	var storedBinaryDigest string

	switch stack {
	case "go-sdk":
		bin = filepath.Join(dir, "bin", managedExe("go"))
		args = []string{"version"}
		env = append(env, "GOROOT="+dir, "GOTOOLCHAIN=local")
		binDirs = append(binDirs, filepath.Join(realDir, "bin"))
		readPaths = append(readPaths, realDir)
		storedBinaryDigest = componentDigest(st, "bin/"+managedExe("go"))
	case "rust-sdk":
		linkerInfo, lErr := sandboxd.ResolveRustLinkerEnvironment(runtime.GOOS, runtime.GOARCH)
		if lErr != nil {
			return block(lErr.Error())
		}
		linkerBins, linkerRead, linkerEnv, lErr := resolveManagedLinkerPaths(linkerInfo)
		if lErr != nil {
			return block(lErr.Error())
		}
		base := "rustc"
		if name == "cargo" {
			base = "cargo"
		}
		bin = filepath.Join(dir, "bin", managedExe(base))
		args = []string{"--version"}
		env = append(env, "RUST_SRC_PATH="+filepath.Join(dir, "lib", "rustlib", "src", "rust", "library"))
		env = append(env, linkerEnv...)
		binDirs = append(binDirs, filepath.Join(realDir, "bin"))
		binDirs = append(binDirs, linkerBins...)
		readPaths = append(readPaths, realDir)
		readPaths = append(readPaths, linkerRead...)
		storedBinaryDigest = componentDigest(st, "bin/"+managedExe(base))
	case "go-lsp":
		bin = filepath.Join(dir, "bin", managedExe("gopls"))
		args = []string{"version"}
		readPaths = append(readPaths, realDir)
		storedBinaryDigest = componentDigest(st, "bin/"+managedExe("gopls"))
		switch st.SDKStack {
		case "go-sdk":
			if st.SDKIdentity != managedBindingExpected("go-sdk", st.SDKVersion, st.SDKRevision) {
				return block("gopls SDK pairing identity is malformed; run Repair")
			}
			sdkDir, sdkReal, sdkSt, sErr := snap.verifiedStack("go-sdk")
			if sErr != nil {
				return block("gopls prerequisite Go SDK is not verified: " + sErr.Error())
			}
			if sdkSt.Installed != st.SDKVersion || sdkSt.Revision != st.SDKRevision || st.SDKIdentity != managedBindingExpected("go-sdk", sdkSt.Installed, sdkSt.Revision) {
				return block("gopls SDK pairing no longer matches the installed managed Go SDK; run Repair")
			}
			binDirs = append(binDirs, filepath.Join(sdkReal, "bin"))
			readPaths = append(readPaths, sdkReal)
			env = append(env, "GOROOT="+sdkDir, "GOTOOLCHAIN=local")
		case "host-go":
			hostBin, hostRoot, hErr := validateHostGoBinding(st)
			if hErr != nil {
				return block("gopls explicit host Go pairing invalid: " + hErr.Error())
			}
			binDirs = append(binDirs, filepath.Dir(hostBin))
			readPaths = append(readPaths, filepath.Dir(hostBin), hostRoot)
			env = append(env, "GOROOT="+hostRoot, "GOTOOLCHAIN=local")
		default:
			return block("gopls lacks a verified managed or explicit host SDK pairing; run Repair")
		}
	case "rust-lsp":
		bin = filepath.Join(dir, "bin", managedExe("rust-analyzer"))
		args = []string{"--version"}
		readPaths = append(readPaths, realDir)
		storedBinaryDigest = componentDigest(st, "bin/"+managedExe("rust-analyzer"))
		linkerInfo, lErr := sandboxd.ResolveRustLinkerEnvironment(runtime.GOOS, runtime.GOARCH)
		if lErr != nil {
			return block(lErr.Error())
		}
		linkerBins, linkerRead, linkerEnv, lErr := resolveManagedLinkerPaths(linkerInfo)
		if lErr != nil {
			return block(lErr.Error())
		}
		binDirs = append(binDirs, linkerBins...)
		readPaths = append(readPaths, linkerRead...)
		env = append(env, linkerEnv...)
		switch st.SDKStack {
		case "rust-sdk":
			if st.SDKIdentity != managedBindingExpected("rust-sdk", st.SDKVersion, st.SDKRevision) {
				return block("rust-analyzer SDK pairing identity is malformed; run Repair")
			}
			sdkDir, sdkReal, sdkSt, sErr := snap.verifiedStack("rust-sdk")
			if sErr != nil {
				return block("rust-analyzer prerequisite Rust SDK is not verified: " + sErr.Error())
			}
			if sdkSt.Installed != st.SDKVersion || sdkSt.Revision != st.SDKRevision || st.SDKIdentity != managedBindingExpected("rust-sdk", sdkSt.Installed, sdkSt.Revision) {
				return block("rust-analyzer SDK pairing no longer matches the installed managed Rust SDK; run Repair")
			}
			binDirs = append(binDirs, filepath.Join(sdkReal, "bin"))
			readPaths = append(readPaths, sdkReal)
			env = append(env, "RUST_SRC_PATH="+filepath.Join(sdkDir, "lib", "rustlib", "src", "rust", "library"))
		case "host-rust":
			rustc, cargo, sysroot, hErr := validateHostRustBinding(st)
			if hErr != nil {
				return block("rust-analyzer explicit host Rust pairing invalid: " + hErr.Error())
			}
			binDirs = append(binDirs, filepath.Dir(rustc), filepath.Dir(cargo))
			readPaths = append(readPaths, filepath.Dir(rustc), filepath.Dir(cargo), sysroot)
			env = append(env,
				"RUST_SRC_PATH="+filepath.Join(sysroot, "lib", "rustlib", "src", "rust", "library"),
				"RUSTC="+rustc, "CARGO="+cargo,
			)
		default:
			return block("rust-analyzer lacks a verified managed or explicit host SDK pairing; run Repair")
		}
	case "nodejs":
		runtimeDir := filepath.Join(realDir, "runtime")
		nodeBin := filepath.Join(runtimeDir, "bin", managedExe("node"))
		binDirs = append(binDirs, filepath.Join(runtimeDir, "bin"))
		readPaths = append(readPaths, realDir)
		switch name {
		case "node":
			bin = nodeBin
		case "npm":
			if runtime.GOOS == "windows" {
				bin = nodeBin
				prefix = []string{filepath.Join(runtimeDir, "node_modules", "npm", "bin", "npm-cli.js")}
			} else {
				bin = filepath.Join(runtimeDir, "bin", "npm")
			}
		case "tsc":
			js := filepath.Join(realDir, "node_modules", "typescript", "bin", "tsc")
			if info, sErr := os.Stat(js); sErr == nil && !info.IsDir() {
				bin = nodeBin
				prefix = []string{js}
			} else {
				bin = filepath.Join(realDir, "node_modules", ".bin", managedExe("tsc"))
			}
		}
		args = []string{"--version"}
	case "ts-lsp":
		nodeStack := snap.stackDir("nodejs")
		nodeReal := nodeStack
		if _, nr, ok := snap.healthy("nodejs"); ok {
			nodeReal = nr
		} else if resolved, rErr := filepath.EvalSymlinks(nodeStack); rErr == nil {
			nodeReal = resolved
		}
		nodeRuntime := filepath.Join(nodeReal, "runtime")
		bin = filepath.Join(nodeRuntime, "bin", managedExe("node"))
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
	if isManagedTrustStackForBroker(stack) && (len(storedBinaryDigest) != 64 || !isValidSHA256Hex(storedBinaryDigest)) {
		return block("managed binary lacks persisted verified identity digest; run Repair")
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
	probe.BinaryPath = bin
	probe.BinaryArgs = prefix
	if storedBinaryDigest != "" {
		probe.BinarySHA256 = storedBinaryDigest
	} else {
		probe.BinarySHA256 = fileSHA256Hex(bin)
	}
	probe.ReadOnlyPaths = uniqueSortedStrings(readPaths)
	probe.BinDirs = uniqueSortedStrings(binDirs)
	probe.Env = uniqueEnvEntries(env)
	return probe, true
}

func isManagedTrustStackForBroker(stack string) bool {
	return stack == "go-sdk" || stack == "rust-sdk" || stack == "go-lsp" || stack == "rust-lsp"
}

// hostCompanionProbe returns a trusted probe for host go/cargo/rustc only when an
// installed LSP is explicitly bound to that verified host identity and the explicit
// override remains enabled.
func (snap managedSnapshot) hostCompanionProbe(name, language, role string) (ToolProbe, bool) {
	probe := ToolProbe{Name: name, Language: language, Role: role, Status: StatusUnavailable, ProvisionSource: "host_override_explicit"}
	switch name {
	case "go":
		lspSt, ok := snap.states["go-lsp"]
		if !ok {
			return ToolProbe{}, false
		}
		bin, root, err := validateHostGoBinding(lspSt)
		if err != nil {
			probe.Status = StatusBlocked
			probe.Reason = "host Go companion binding invalid: " + err.Error()
			return probe, true
		}
		env := probeSanitizedEnv("")
		pathVal := filepath.Dir(bin)
		if existing := envPathValue(env); existing != "" {
			pathVal += string(os.PathListSeparator) + existing
		}
		env = appendToolEnv(env, []string{"PATH=" + pathVal, "GOROOT=" + root, "GOTOOLCHAIN=local"})
		out, runErr := runBoundedProbe(bin, env, "version")
		if runErr != nil {
			probe.Status = StatusBlocked
			probe.Reason = "host Go companion probe failed: " + firstLine(out)
			return probe, true
		}
		probe.Status = StatusSupported
		probe.Version = firstLine(out)
		probe.Trusted = true
		probe.BinaryPath = bin
		probe.BinarySHA256 = lspSt.SDKRevision
		probe.ReadOnlyPaths = uniqueSortedStrings([]string{filepath.Dir(bin), root})
		probe.BinDirs = []string{filepath.Dir(bin)}
		probe.Env = uniqueEnvEntries([]string{"GOROOT=" + root, "GOTOOLCHAIN=local"})
		return probe, true
	case "cargo", "rustc":
		lspSt, ok := snap.states["rust-lsp"]
		if !ok {
			return ToolProbe{}, false
		}
		rustc, cargo, sysroot, err := validateHostRustBinding(lspSt)
		if err != nil {
			probe.Status = StatusBlocked
			probe.Reason = "host Rust companion binding invalid: " + err.Error()
			return probe, true
		}
		bin, expected := rustc, strings.SplitN(lspSt.SDKRevision, ":", 2)[0]
		if name == "cargo" {
			bin, expected = cargo, strings.SplitN(lspSt.SDKRevision, ":", 2)[1]
		}
		env := probeSanitizedEnv("")
		pathVal := filepath.Dir(bin)
		if existing := envPathValue(env); existing != "" {
			pathVal += string(os.PathListSeparator) + existing
		}
		env = appendToolEnv(env, []string{"PATH=" + pathVal})
		out, runErr := runBoundedProbe(bin, env, "--version")
		if runErr != nil {
			probe.Status = StatusBlocked
			probe.Reason = "host Rust companion probe failed: " + firstLine(out)
			return probe, true
		}
		probe.Status = StatusSupported
		probe.Version = firstLine(out)
		probe.Trusted = true
		probe.BinaryPath = bin
		probe.BinarySHA256 = expected
		probe.ReadOnlyPaths = uniqueSortedStrings([]string{filepath.Dir(bin), filepath.Dir(cargo), sysroot})
		probe.BinDirs = uniqueSortedStrings([]string{filepath.Dir(bin), filepath.Dir(cargo)})
		probe.Env = uniqueEnvEntries([]string{"RUST_SRC_PATH=" + filepath.Join(sysroot, "lib", "rustlib", "src", "rust", "library")})
		return probe, true
	default:
		return ToolProbe{}, false
	}
}

func platformPathEqualForBroker(a, b string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
	}
	return filepath.Clean(a) == filepath.Clean(b)
}

func (snap managedSnapshot) managedProbeWithPins(name, language, role string, pinsActive bool) (ToolProbe, bool) {
	if pinsActive {
		return ToolProbe{}, false
	}
	return snap.managedProbe(name, language, role)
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
	sort.Strings(filtered)
	return filtered
}
