package execbroker

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandboxd"
)

// DiscoverCapabilitiesStatus returns the read-only IDE capability matrix from
// cheap persisted last-verified metadata plus presence checks. It never executes
// host/toolchain binaries or hashes SDK/LSP files. Every probe is marked
// Trusted=false and includes Evidence so it can never be used for execution
// admission; jobs and LSP starts still call full DiscoverCapabilities.
func DiscoverCapabilitiesStatus() CapabilityReport {
	sb := sandboxd.DetectCapabilities()
	strict, strictReason := StrictExecutionReady(sb)
	pins, pinsActive, pinErr := LoadTrustedPins()
	snap := loadManagedSnapshot()
	probe := func(name, language, role string) ToolProbe {
		if pinsActive || pinErr != nil {
			return metadataPinProbe(name, language, role, pins, pinsActive, pinErr)
		}
		if p, ok := snap.managedProbeMetadata(name, language, role); ok {
			return p
		}
		return metadataHostProbe(name, language, role)
	}
	toolchains := map[string]ToolProbe{
		"go":       probe("go", "go", "toolchain"),
		"rustc":    probe("rustc", "rust", "toolchain"),
		"cargo":    probe("cargo", "rust", "toolchain"),
		"node":     probe("node", "node", "toolchain"),
		"npm":      probe("npm", "node", "toolchain"),
		"tsc":      probe("tsc", "typescript", "toolchain"),
		"make":     probe("make", "make", "toolchain"),
		"ffmpeg":   probe("ffmpeg", "media", "toolchain"),
		"ffprobe":  probe("ffprobe", "media", "toolchain"),
		"python3":  probe("python3", "python", "toolchain"),
		"pdftoppm": probe("pdftoppm", "document", "toolchain"),
	}
	lsps := map[string]ToolProbe{
		"gopls":                      probe("gopls", "go", "lsp"),
		"rust-analyzer":              probe("rust-analyzer", "rust", "lsp"),
		"typescript-language-server": probe("typescript-language-server", "typescript", "lsp"),
	}
	return assembleCapabilityReport(sb, strict, strictReason, toolchains, lsps)
}

func (snap managedSnapshot) metadataStackReady(stack string) (string, string, managedToolchainState, bool) {
	st, ok := snap.states[stack]
	if !ok {
		return "", "", managedToolchainState{}, false
	}
	if st.PlatformOS != "" && st.PlatformOS != runtime.GOOS {
		return "", "", managedToolchainState{}, false
	}
	if st.PlatformArch != "" && st.PlatformArch != runtime.GOARCH {
		return "", "", managedToolchainState{}, false
	}
	dir, realDir, healthy := snap.healthy(stack)
	if !healthy {
		return "", "", managedToolchainState{}, false
	}
	if isManagedTrustStackForBroker(stack) {
		if err := sandboxd.VerifyManagedComponentPresence(stack, dir, st.Components, runtime.GOOS, runtime.GOARCH); err != nil {
			return "", "", managedToolchainState{}, false
		}
	}
	switch stack {
	case "nodejs":
		if !metadataRegularPresence(realDir, "runtime/bin/"+managedExe("node")) {
			return "", "", managedToolchainState{}, false
		}
	case "ts-lsp":
		if _, nodeReal, _, nodeOK := snap.metadataStackReady("nodejs"); !nodeOK || !metadataRegularPresence(nodeReal, "runtime/bin/"+managedExe("node")) {
			return "", "", managedToolchainState{}, false
		}
		if !metadataRegularPresence(realDir, "node_modules/typescript-language-server/lib/cli.mjs") {
			return "", "", managedToolchainState{}, false
		}
	}
	return dir, realDir, st, true
}

func (snap managedSnapshot) metadataPairingCompatible(stack string, st managedToolchainState) (bool, string) {
	if stack != "go-lsp" && stack != "rust-lsp" {
		return true, ""
	}
	if st.SDKIdentity == "" || st.SDKStack == "" || st.SDKRevision == "" {
		return false, "LSP lacks verified SDK pairing metadata; full admission/Recheck is required"
	}
	switch st.SDKStack {
	case "go-sdk", "rust-sdk":
		expectedSDK := "go-sdk"
		if stack == "rust-lsp" {
			expectedSDK = "rust-sdk"
		}
		if st.SDKStack != expectedSDK {
			return false, fmt.Sprintf("LSP SDK pairing stack %s does not match %s", st.SDKStack, expectedSDK)
		}
		expectedIdentity := managedBindingExpected(st.SDKStack, st.SDKVersion, st.SDKRevision)
		if st.SDKVersion == "" || st.SDKRevision == "" || st.SDKIdentity != expectedIdentity {
			return false, "LSP SDK pairing metadata is malformed"
		}
		sdkSt, ok := snap.states[st.SDKStack]
		if !ok || sdkSt.Installed == "" || !sdkSt.Verified || sdkSt.ProbeVersion != sdkSt.Installed {
			return false, fmt.Sprintf("LSP prerequisite %s is not verified", st.SDKStack)
		}
		if sdkSt.Installed != st.SDKVersion || sdkSt.Revision != st.SDKRevision || sdkSt.Revision == "" {
			return false, fmt.Sprintf("LSP SDK pairing changed (%s %s -> %s %s); run Repair or execution admission", st.SDKStack, st.SDKRevision, sdkSt.Installed, sdkSt.Revision)
		}
		if _, _, _, ready := snap.metadataStackReady(st.SDKStack); !ready {
			return false, fmt.Sprintf("LSP prerequisite %s files are missing or incomplete", st.SDKStack)
		}
		return true, ""
	case "host-go":
		if stack != "go-lsp" || !goHostOverrideEnabled() {
			return false, "LSP explicit host Go override is no longer enabled"
		}
		if st.SDKVersion == "" || !isValidSHA256Hex(st.SDKRevision) || !strings.HasPrefix(st.SDKIdentity, "host-go:") || st.SDKHostPath == "" || st.SDKHostRoot == "" {
			return false, "LSP host Go pairing metadata is incomplete"
		}
		if info, err := os.Stat(filepath.Join(st.SDKHostRoot, "src", "runtime")); err != nil || !info.IsDir() {
			return false, "LSP host Go GOROOT binding is incomplete"
		}
		if expected := strings.TrimSpace(os.Getenv("MAWAM_GO_BIN_SHA256")); expected != "" && (!isValidSHA256Hex(expected) || !strings.EqualFold(expected, st.SDKRevision)) {
			return false, "LSP host Go checksum pin changed"
		}
		if explicit := strings.TrimSpace(os.Getenv("MAWAM_GO_BIN")); explicit != "" {
			want, wErr := filepath.EvalSymlinks(explicit)
			have, hErr := filepath.EvalSymlinks(st.SDKHostPath)
			if wErr != nil || hErr != nil || !platformPathEqualForBroker(want, have) {
				return false, "LSP explicit host Go binary no longer matches binding"
			}
		}
		return true, ""
	case "host-rust":
		if stack != "rust-lsp" || !rustHostOverrideEnabled() {
			return false, "LSP explicit host Rust override is no longer enabled"
		}
		parts := strings.SplitN(st.SDKRevision, ":", 2)
		if st.SDKVersion == "" || len(parts) != 2 || !isValidSHA256Hex(parts[0]) || !isValidSHA256Hex(parts[1]) || !strings.HasPrefix(st.SDKIdentity, "host-rust:") || st.SDKHostPath == "" || st.SDKHostRoot == "" || st.SDKHostCargo == "" {
			return false, "LSP host Rust pairing metadata is incomplete"
		}
		if info, err := os.Stat(filepath.Join(st.SDKHostRoot, "lib", "rustlib", "src", "rust", "library")); err != nil || !info.IsDir() {
			return false, "LSP host Rust sysroot binding is incomplete"
		}
		return true, ""
	default:
		return false, "LSP lacks a verified managed or explicit host SDK pairing"
	}
}

func metadataBlocked(name, language, role, source, reason string, evidence ...string) ToolProbe {
	label := "metadata_unverified"
	if len(evidence) > 0 && evidence[0] != "" {
		label = evidence[0]
	}
	return ToolProbe{
		Name: name, Language: language, Role: role, Status: StatusBlocked,
		ProvisionSource: source, Reason: reason, Trusted: false, Evidence: label,
	}
}

func metadataRegularPresence(root, rel string) bool {
	joined := filepath.Join(root, filepath.FromSlash(rel))
	clean := filepath.Clean(joined)
	if !isWithinAnyRoot(clean, []string{filepath.Clean(root)}) {
		return false
	}
	info, err := os.Lstat(clean)
	if err != nil {
		return false
	}
	if info.Mode()&os.ModeSymlink != 0 {
		resolved, linkErr := filepath.EvalSymlinks(clean)
		if linkErr != nil || !isWithinAnyRoot(resolved, []string{filepath.Clean(root)}) {
			return false
		}
		info, err = os.Stat(resolved)
		if err != nil {
			return false
		}
	}
	return info.Mode().IsRegular()
}

func (snap managedSnapshot) metadataHostCompanionProbe(name, language, role string) (ToolProbe, bool) {
	switch name {
	case "go":
		lspSt, ok := snap.states["go-lsp"]
		if !ok {
			return ToolProbe{}, false
		}
		if compatible, reason := snap.metadataPairingCompatible("go-lsp", lspSt); !compatible {
			return metadataBlocked(name, language, role, "host_override_explicit", reason), true
		}
		return ToolProbe{
			Name: name, Language: language, Role: role, Status: StatusSupported,
			Version: lspSt.SDKVersion, BinarySHA256: lspSt.SDKRevision, ProvisionSource: "host_override_explicit",
			BinaryPath: lspSt.SDKHostPath, Trusted: false, Evidence: "last_verified_metadata",
			ReadOnlyPaths: []string{filepath.Dir(lspSt.SDKHostPath), lspSt.SDKHostRoot},
			BinDirs:       []string{filepath.Dir(lspSt.SDKHostPath)},
			Env:           []string{"GOROOT=" + lspSt.SDKHostRoot, "GOTOOLCHAIN=local"},
		}, true
	case "rustc", "cargo":
		lspSt, ok := snap.states["rust-lsp"]
		if !ok {
			return ToolProbe{}, false
		}
		if compatible, reason := snap.metadataPairingCompatible("rust-lsp", lspSt); !compatible {
			return metadataBlocked(name, language, role, "host_override_explicit", reason), true
		}
		parts := strings.SplitN(lspSt.SDKRevision, ":", 2)
		bin, digest := lspSt.SDKHostPath, parts[0]
		if name == "cargo" {
			bin, digest = lspSt.SDKHostCargo, parts[1]
		}
		return ToolProbe{
			Name: name, Language: language, Role: role, Status: StatusSupported,
			Version: lspSt.SDKVersion, BinarySHA256: digest, ProvisionSource: "host_override_explicit",
			BinaryPath: bin, Trusted: false, Evidence: "last_verified_metadata",
			ReadOnlyPaths: []string{filepath.Dir(bin), filepath.Dir(lspSt.SDKHostCargo), lspSt.SDKHostRoot},
			BinDirs:       []string{filepath.Dir(lspSt.SDKHostPath), filepath.Dir(lspSt.SDKHostCargo)},
			Env:           []string{"RUST_SRC_PATH=" + filepath.Join(lspSt.SDKHostRoot, "lib", "rustlib", "src", "rust", "library")},
		}, true
	default:
		return ToolProbe{}, false
	}
}

func (snap managedSnapshot) nodeOrTSProbeMetadata(name, language, role, stack string) (ToolProbe, bool) {
	var realDir, nodeReal, nodeBin string
	var st managedToolchainState
	if stack == "nodejs" {
		var ok bool
		_, realDir, st, ok = snap.metadataStackReady("nodejs")
		if !ok || !metadataRegularPresence(realDir, "runtime/bin/"+managedExe("node")) {
			return metadataBlocked(name, language, role, "managed", "managed Node.js runtimes or node executable are missing/incomplete", "metadata_presence_failed"), true
		}
		nodeReal = realDir
		nodeBin = filepath.Join(realDir, "runtime", "bin", managedExe("node"))
	} else {
		var nodeOK bool
		_, nodeReal, _, nodeOK = snap.metadataStackReady("nodejs")
		if !nodeOK || !metadataRegularPresence(nodeReal, "runtime/bin/"+managedExe("node")) {
			return metadataBlocked(name, language, role, "managed", "Node.js prerequisite (nodejs) is missing or incomplete", "metadata_presence_failed"), true
		}
		var ok bool
		_, realDir, st, ok = snap.metadataStackReady("ts-lsp")
		if !ok {
			return metadataBlocked(name, language, role, "managed", "managed TypeScript language server files are missing/incomplete", "metadata_presence_failed"), true
		}
		nodeBin = filepath.Join(nodeReal, "runtime", "bin", managedExe("node"))
	}
	nodeRuntime := filepath.Join(nodeReal, "runtime")
	probe := ToolProbe{
		Name: name, Language: language, Role: role, Status: StatusSupported,
		Version: st.ProbeVersion, ProvisionSource: "managed", Trusted: false,
		Evidence: "last_verified_metadata", BinaryPath: nodeBin,
		BinDirs: []string{filepath.Join(nodeRuntime, "bin")},
	}
	if stack == "ts-lsp" {
		probe.ReadOnlyPaths = []string{realDir, nodeReal}
	} else {
		probe.ReadOnlyPaths = []string{realDir}
	}
	switch name {
	case "node":
		return probe, true
	case "npm":
		if runtime.GOOS == "windows" {
			if !metadataRegularPresence(nodeReal, "runtime/node_modules/npm/bin/npm-cli.js") {
				return metadataBlocked(name, language, role, "managed", "npm CLI entrypoint runtime/node_modules/npm/bin/npm-cli.js is missing", "metadata_presence_failed"), true
			}
			probe.BinaryArgs = []string{filepath.Join(nodeRuntime, "node_modules", "npm", "bin", "npm-cli.js")}
		} else {
			if !metadataRegularPresence(nodeReal, "runtime/bin/npm") {
				return metadataBlocked(name, language, role, "managed", "npm entrypoint runtime/bin/npm is missing", "metadata_presence_failed"), true
			}
			probe.BinaryPath = filepath.Join(nodeRuntime, "bin", "npm")
		}
		return probe, true
	case "tsc":
		if stack == "ts-lsp" {
			if !metadataRegularPresence(realDir, "node_modules/typescript/bin/tsc") {
				return metadataBlocked(name, language, role, "managed", "TypeScript compiler entrypoint node_modules/typescript/bin/tsc is missing", "metadata_presence_failed"), true
			}
			probe.BinaryArgs = []string{filepath.Join(realDir, "node_modules", "typescript", "bin", "tsc")}
			return probe, true
		}
		if metadataRegularPresence(nodeReal, "node_modules/typescript/bin/tsc") {
			probe.BinaryArgs = []string{filepath.Join(nodeReal, "node_modules", "typescript", "bin", "tsc")}
			return probe, true
		}
		if metadataRegularPresence(nodeReal, "node_modules/.bin/"+managedExe("tsc")) {
			probe.BinaryPath = filepath.Join(nodeReal, "node_modules", ".bin", managedExe("tsc"))
			return probe, true
		}
		return metadataBlocked(name, language, role, "managed", "TypeScript compiler entrypoint node_modules/typescript/bin/tsc is missing", "metadata_presence_failed"), true
	case "typescript-language-server":
		if stack != "ts-lsp" || !metadataRegularPresence(realDir, "node_modules/typescript-language-server/lib/cli.mjs") {
			return metadataBlocked(name, language, role, "managed", "TypeScript language server entrypoint node_modules/typescript-language-server/lib/cli.mjs is missing", "metadata_presence_failed"), true
		}
		probe.BinaryArgs = []string{filepath.Join(realDir, "node_modules", "typescript-language-server", "lib", "cli.mjs")}
		return probe, true
	default:
		return ToolProbe{}, false
	}
}

func (snap managedSnapshot) managedProbeMetadata(name, language, role string) (ToolProbe, bool) {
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
		if name == "go" || name == "cargo" || name == "rustc" {
			return snap.metadataHostCompanionProbe(name, language, role)
		}
		return ToolProbe{}, false
	}
	if stack == "nodejs" || stack == "ts-lsp" {
		return snap.nodeOrTSProbeMetadata(name, language, role, stack)
	}
	dir, realDir, st, ok := snap.metadataStackReady(stack)
	if !ok {
		return metadataBlocked(name, language, role, "managed", "managed toolchain files or metadata are incomplete; run Recheck/Repair"), true
	}
	probe := ToolProbe{
		Name: name, Language: language, Role: role, Status: StatusSupported,
		Version: st.ProbeVersion, ProvisionSource: "managed", Trusted: false,
		Evidence: "last_verified_metadata",
	}
	switch stack {
	case "go-sdk":
		probe.BinaryPath = filepath.Join(dir, "bin", managedExe("go"))
		probe.BinaryArgs = nil
		probe.Env = []string{"GOROOT=" + dir, "GOTOOLCHAIN=local"}
		probe.BinDirs = []string{filepath.Join(realDir, "bin")}
		probe.ReadOnlyPaths = []string{realDir}
		probe.BinarySHA256 = componentDigest(st, "bin/"+managedExe("go"))
	case "rust-sdk":
		base := "rustc"
		if name == "cargo" {
			base = "cargo"
		}
		linkerInfo, lErr := sandboxd.ResolveRustLinkerEnvironment(runtime.GOOS, runtime.GOARCH)
		if lErr != nil {
			return metadataBlocked(name, language, role, "managed", lErr.Error()), true
		}
		linkerBins, linkerRead, linkerEnv, lErr := resolveManagedLinkerPaths(linkerInfo)
		if lErr != nil {
			return metadataBlocked(name, language, role, "managed", lErr.Error()), true
		}
		probe.BinaryPath = filepath.Join(dir, "bin", managedExe(base))
		probe.Env = append([]string{"RUST_SRC_PATH=" + filepath.Join(dir, "lib", "rustlib", "src", "rust", "library")}, linkerEnv...)
		probe.BinDirs = append([]string{filepath.Join(realDir, "bin")}, linkerBins...)
		probe.ReadOnlyPaths = append([]string{realDir}, linkerRead...)
		probe.BinarySHA256 = componentDigest(st, "bin/"+managedExe(base))
	case "go-lsp", "rust-lsp":
		if compatible, reason := snap.metadataPairingCompatible(stack, st); !compatible {
			return metadataBlocked(name, language, role, "managed", reason), true
		}
		probe.BinaryPath = filepath.Join(dir, "bin", managedExe("gopls"))
		if stack == "rust-lsp" {
			probe.BinaryPath = filepath.Join(dir, "bin", managedExe("rust-analyzer"))
		}
		probe.BinarySHA256 = componentDigest(st, "bin/"+managedExe(filepath.Base(probe.BinaryPath)))
		probe.ReadOnlyPaths = []string{realDir}
		if st.SDKStack == "host-go" || st.SDKStack == "host-rust" {
			probe.ProvisionSource = "host_override_explicit"
		}
		if st.SDKStack == "go-sdk" {
			sdkDir, sdkReal, sdkSt, _ := snap.metadataStackReady("go-sdk")
			_ = sdkSt
			probe.BinDirs = []string{filepath.Join(sdkReal, "bin")}
			probe.ReadOnlyPaths = append(probe.ReadOnlyPaths, sdkReal)
			probe.Env = []string{"GOROOT=" + sdkDir, "GOTOOLCHAIN=local"}
		} else if st.SDKStack == "rust-sdk" {
			sdkDir, sdkReal, _, _ := snap.metadataStackReady("rust-sdk")
			probe.BinDirs = []string{filepath.Join(sdkReal, "bin")}
			probe.ReadOnlyPaths = append(probe.ReadOnlyPaths, sdkReal)
			probe.Env = []string{"RUST_SRC_PATH=" + filepath.Join(sdkDir, "lib", "rustlib", "src", "rust", "library")}
		} else if st.SDKStack == "host-go" {
			probe.BinDirs = []string{filepath.Dir(st.SDKHostPath)}
			probe.ReadOnlyPaths = append(probe.ReadOnlyPaths, filepath.Dir(st.SDKHostPath), st.SDKHostRoot)
			probe.Env = []string{"GOROOT=" + st.SDKHostRoot, "GOTOOLCHAIN=local"}
		} else if st.SDKStack == "host-rust" {
			probe.BinDirs = []string{filepath.Dir(st.SDKHostPath), filepath.Dir(st.SDKHostCargo)}
			probe.ReadOnlyPaths = append(probe.ReadOnlyPaths, filepath.Dir(st.SDKHostPath), filepath.Dir(st.SDKHostCargo), st.SDKHostRoot)
			probe.Env = []string{"RUST_SRC_PATH=" + filepath.Join(st.SDKHostRoot, "lib", "rustlib", "src", "rust", "library")}
		}
	default:
		return ToolProbe{}, false
	}
	if info, err := os.Stat(probe.BinaryPath); err != nil || info.IsDir() {
		return metadataBlocked(name, language, role, "managed", "managed binary is missing"), true
	}
	return probe, true
}

func metadataPinProbe(name, language, role string, pins map[string]TrustedToolchainPin, pinsActive bool, pinErr error) ToolProbe {
	if pinErr != nil {
		return metadataBlocked(name, language, role, "owner_pinned", pinErr.Error())
	}
	if !pinsActive {
		return metadataHostProbe(name, language, role)
	}
	pin, ok := pins[name]
	if !ok {
		return metadataBlocked(name, language, role, "owner_pinned", name+" not configured in trusted toolchain pins")
	}
	realBin, err := filepath.EvalSymlinks(pin.BinaryPath)
	if err != nil {
		return metadataBlocked(name, language, role, "owner_pinned", fmt.Sprintf("%s pinned binary unreadable: %v", name, err))
	}
	if !isWithinAnyRoot(realBin, pin.ApprovedRoots) {
		return metadataBlocked(name, language, role, "owner_pinned", fmt.Sprintf("%s binary lies outside approvedRoots", name))
	}
	if info, statErr := os.Stat(realBin); statErr != nil || info.IsDir() {
		return metadataBlocked(name, language, role, "owner_pinned", fmt.Sprintf("%s pinned binary is not a regular file", name))
	}
	version := strings.TrimSpace(pin.ExpectedVersion)
	if version == "" {
		version = "owner-pinned (verification deferred to admission)"
	}
	return ToolProbe{
		Name: name, Language: language, Role: role, Status: StatusSupported,
		Version: version, Trusted: false, ProvisionSource: "owner_pinned",
		Evidence: "owner_pinned_metadata_pending_admission", BinaryPath: realBin,
		ReadOnlyPaths: append([]string(nil), pin.ApprovedRoots...),
	}
}

func metadataHostProbe(name, language, role string) ToolProbe {
	found := ""
	if pathValue := strings.TrimSpace(os.Getenv("MAWAM_TOOLCHAIN_" + strings.ToUpper(strings.ReplaceAll(name, "-", "_")))); pathValue != "" {
		if info, err := os.Stat(pathValue); err == nil && !info.IsDir() {
			found = pathValue
		}
	}
	if found == "" {
		if pathValue, err := exec.LookPath(name); err == nil {
			found = pathValue
		}
	}
	if found == "" {
		return ToolProbe{
			Name: name, Language: language, Role: role, Status: StatusBlocked,
			ProvisionSource: "host_discovered", Evidence: "host_presence_only", Trusted: false,
			Reason: name + " binary not present on PATH",
		}
	}
	return ToolProbe{
		Name: name, Language: language, Role: role, Status: StatusBlocked,
		ProvisionSource: "host_discovered", Evidence: "host_presence_only", Trusted: false, BinaryPath: found,
		Reason: "untrusted host PATH presence only; execution admission requires an operator pin or managed toolchain",
	}
}
