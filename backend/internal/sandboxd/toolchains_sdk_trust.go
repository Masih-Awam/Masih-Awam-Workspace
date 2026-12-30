package sandboxd

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

func isManagedTrustStack(stack string) bool {
	return stack == "go-sdk" || stack == "rust-sdk" || stack == "go-lsp" || stack == "rust-lsp"
}

func stackExe(goos, base string) string {
	if goos == "windows" {
		return base + ".exe"
	}
	return base
}

// requiredComponentPaths lists the immutable executable/library paths whose
// install-time SHA-256 digests are persisted and re-verified before execution.
func requiredComponentPaths(stack, goos, goarch string) []string {
	switch stack {
	case "go-sdk":
		return []string{
			"bin/" + stackExe(goos, "go"),
			"bin/" + stackExe(goos, "gofmt"),
			"pkg/tool/" + goos + "_" + goarch + "/compile" + map[bool]string{true: ".exe", false: ""}[goos == "windows"],
			"pkg/tool/" + goos + "_" + goarch + "/link" + map[bool]string{true: ".exe", false: ""}[goos == "windows"],
			"pkg/tool/" + goos + "_" + goarch + "/asm" + map[bool]string{true: ".exe", false: ""}[goos == "windows"],
		}
	case "rust-sdk":
		return []string{
			"bin/" + stackExe(goos, "rustc"),
			"bin/" + stackExe(goos, "cargo"),
			"bin/" + stackExe(goos, "rustfmt"),
			"bin/" + stackExe(goos, "clippy-driver"),
			"bin/" + stackExe(goos, "cargo-clippy"),
		}
	case "go-lsp":
		return []string{"bin/" + stackExe(goos, "gopls")}
	case "rust-lsp":
		return []string{"bin/" + stackExe(goos, "rust-analyzer")}
	default:
		return nil
	}
}

// computeComponentDigests records install-time SHA-256 digests of all required
// executables plus Go toolchain tools / Rust top-level native libraries.
func computeComponentDigests(stack, dir, goos, goarch string) (map[string]string, error) {
	required := requiredComponentPaths(stack, goos, goarch)
	if len(required) == 0 {
		return nil, fmt.Errorf("%w: unsupported managed trust stack %q", ErrToolchainVerify, stack)
	}
	paths := map[string]bool{}
	for _, rel := range required {
		paths[rel] = true
	}
	switch stack {
	case "go-sdk":
		toolDir := filepath.Join(dir, "pkg", "tool", goos+"_"+goarch)
		if entries, err := os.ReadDir(toolDir); err == nil {
			for _, e := range entries {
				if e.Type().IsRegular() {
					paths["pkg/tool/"+goos+"_"+goarch+"/"+e.Name()] = true
				}
			}
		}
	case "rust-sdk":
		libDir := filepath.Join(dir, "lib")
		if entries, err := os.ReadDir(libDir); err == nil {
			for _, e := range entries {
				name := strings.ToLower(e.Name())
				if e.Type().IsRegular() && (strings.HasPrefix(name, "libllvm") || strings.HasPrefix(name, "librustc_driver") || strings.HasPrefix(name, "libstd-") || strings.HasPrefix(name, "libtest-")) {
					paths["lib/"+e.Name()] = true
				}
			}
		}
	}
	var rels []string
	for rel := range paths {
		rels = append(rels, rel)
	}
	sort.Strings(rels)
	if len(rels) > 96 {
		return nil, fmt.Errorf("%w: component file count %d exceeds manifest bound", ErrToolchainVerify, len(rels))
	}
	digests := make(map[string]string, len(rels))
	for _, rel := range rels {
		abs, err := safeComponentPath(dir, rel)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrToolchainVerify, err)
		}
		sum, err := fileSHA256(abs)
		if err != nil || len(sum) != 64 {
			return nil, fmt.Errorf("%w: hash component %s: %v", ErrToolchainVerify, rel, err)
		}
		digests[rel] = sum
	}
	return digests, nil
}

// safeComponentPath validates a persisted component path stays inside root and
// does not traverse symlinks at any segment.
func safeComponentPath(root, rel string) (string, error) {
	if rel == "" || strings.ContainsAny(rel, "\\\x00") || strings.HasPrefix(rel, "/") || strings.HasPrefix(rel, "../") || strings.Contains(rel, ":") {
		return "", fmt.Errorf("unsafe component path %q", rel)
	}
	for _, seg := range strings.Split(rel, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return "", fmt.Errorf("unsafe component path %q", rel)
		}
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", fmt.Errorf("resolve root %s: %v", root, err)
	}
	cur := realRoot
	for i, seg := range strings.Split(rel, "/") {
		cur = filepath.Join(cur, seg)
		info, lerr := os.Lstat(cur)
		if lerr != nil {
			return "", fmt.Errorf("inspect %s: %v", rel, lerr)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return "", fmt.Errorf("component path %s contains a symlink", rel)
		}
		if i < len(strings.Split(rel, "/"))-1 {
			if !info.IsDir() {
				return "", fmt.Errorf("component path %s has non-directory component", rel)
			}
		} else if !info.Mode().IsRegular() {
			return "", fmt.Errorf("component path %s is not a regular file", rel)
		}
	}
	realFinal, err := filepath.EvalSymlinks(cur)
	if err != nil {
		return "", err
	}
	if realFinal != realRoot && !strings.HasPrefix(realFinal, realRoot+string(os.PathSeparator)) {
		return "", fmt.Errorf("component path %s escapes root", rel)
	}
	return realFinal, nil
}

// verifyStackComponents re-verifies persisted install-time digests against the
// immutable active files before list health, repair, or execution admission.
func verifyStackComponents(stack, dir string, components map[string]string) error {
	return verifyStackComponentsForPlatform(stack, dir, components, runtime.GOOS, runtime.GOARCH)
}

func verifyStackComponentsForPlatform(stack, dir string, components map[string]string, goos, goarch string) error {
	required := requiredComponentPaths(stack, goos, goarch)
	if len(required) == 0 {
		return nil
	}
	if len(components) == 0 {
		return fmt.Errorf("%w: %s has no persisted verified component identity; run Repair to revalidate", ErrToolchainVerify, stack)
	}
	if len(components) > 96 {
		return fmt.Errorf("%w: %s component manifest exceeds bound", ErrToolchainVerify, stack)
	}
	for _, rel := range required {
		digest, ok := components[rel]
		if !ok || len(digest) != 64 || !validSHA256Hex(digest) {
			return fmt.Errorf("%w: %s component identity is missing %s; run Repair", ErrToolchainVerify, stack, rel)
		}
	}
	keys := make([]string, 0, len(components))
	for rel := range components {
		keys = append(keys, rel)
	}
	sort.Strings(keys)
	for _, rel := range keys {
		want := components[rel]
		if len(want) != 64 || !validSHA256Hex(want) {
			return fmt.Errorf("%w: %s component %s has malformed digest", ErrToolchainVerify, stack, rel)
		}
		abs, err := safeComponentPath(dir, rel)
		if err != nil {
			return fmt.Errorf("%w: %s component %s rejected: %v", ErrToolchainVerify, stack, rel, err)
		}
		got, err := fileSHA256(abs)
		if err != nil || !strings.EqualFold(got, want) {
			return fmt.Errorf("%w: %s component %s failed SHA-256 identity verification", ErrToolchainVerify, stack, rel)
		}
	}
	return nil
}

// verifyStackComponentsPresenceForPlatform performs the cheap metadata-only
// inventory check: persisted component manifest shape plus regular non-symlink
// file presence. It never reads/hashes large SDK binaries or libraries.
func verifyStackComponentsPresenceForPlatform(stack, dir string, components map[string]string, goos, goarch string) error {
	required := requiredComponentPaths(stack, goos, goarch)
	if len(required) == 0 {
		return nil
	}
	if len(components) == 0 {
		return fmt.Errorf("%w: %s has no persisted verified component identity; run Repair to revalidate", ErrToolchainVerify, stack)
	}
	if len(components) > 96 {
		return fmt.Errorf("%w: %s component manifest exceeds bound", ErrToolchainVerify, stack)
	}
	for _, rel := range required {
		digest, ok := components[rel]
		if !ok || len(digest) != 64 || !validSHA256Hex(digest) {
			return fmt.Errorf("%w: %s component identity is missing %s; run Repair", ErrToolchainVerify, stack, rel)
		}
	}
	keys := make([]string, 0, len(components))
	for rel := range components {
		keys = append(keys, rel)
	}
	sort.Strings(keys)
	for _, rel := range keys {
		want := components[rel]
		if len(want) != 64 || !validSHA256Hex(want) {
			return fmt.Errorf("%w: %s component %s has malformed digest", ErrToolchainVerify, stack, rel)
		}
		if _, err := safeComponentPath(dir, rel); err != nil {
			return fmt.Errorf("%w: %s component %s rejected: %v", ErrToolchainVerify, stack, rel, err)
		}
	}
	return nil
}

// lspSDKBinding is the exact managed or explicit host SDK identity to which an
// installed LSP is bound. It is persisted atomically with the LSP state.
type lspSDKBinding struct {
	SDKStack    string
	SDKVersion  string
	SDKRevision string
	SDKIdentity string
	HostPath    string
	HostRoot    string
	HostCargo   string
}

func (b lspSDKBinding) applyTo(st *toolchainState) {
	st.SDKStack = b.SDKStack
	st.SDKVersion = b.SDKVersion
	st.SDKRevision = b.SDKRevision
	st.SDKIdentity = b.SDKIdentity
	st.SDKHostPath = b.HostPath
	st.SDKHostRoot = b.HostRoot
	st.SDKHostCargo = b.HostCargo
}

func bindingFromState(st toolchainState) lspSDKBinding {
	return lspSDKBinding{
		SDKStack: st.SDKStack, SDKVersion: st.SDKVersion, SDKRevision: st.SDKRevision,
		SDKIdentity: st.SDKIdentity, HostPath: st.SDKHostPath, HostRoot: st.SDKHostRoot, HostCargo: st.SDKHostCargo,
	}
}

func (b lspSDKBinding) matches(other lspSDKBinding) bool {
	return b.SDKStack == other.SDKStack && b.SDKVersion == other.SDKVersion &&
		b.SDKRevision == other.SDKRevision && b.SDKIdentity == other.SDKIdentity &&
		b.HostPath == other.HostPath && b.HostRoot == other.HostRoot && b.HostCargo == other.HostCargo
}

func managedLSPBinding(sdkStack, version, revision string) lspSDKBinding {
	return lspSDKBinding{
		SDKStack:    sdkStack,
		SDKVersion:  version,
		SDKRevision: revision,
		SDKIdentity: "managed:" + sdkStack + ":" + version + ":" + revision,
	}
}

// resolveLSPBinding resolves the exact current SDK identity for an LSP install or
// repair. Managed SDKs are always selected first; if a managed SDK state entry
// exists but is unhealthy it fails closed instead of falling back to host tools.
func (s *ToolchainStore) resolveLSPBinding(ctx context.Context, lspStack string) (lspSDKBinding, error) {
	goos, goarch := s.currentPlatform()
	m, err := s.load()
	if err != nil {
		return lspSDKBinding{}, fmt.Errorf("%w: %v", ErrMissingPrerequisite, err)
	}
	switch lspStack {
	case "go-lsp":
		sdkState := m["go-sdk"]
		if sdkState.Installed != "" {
			if !s.onDiskHealthy("go-sdk", sdkState) || sdkState.Revision == "" {
				return lspSDKBinding{}, fmt.Errorf("%w: managed Go SDK (go-sdk) is installed but failed identity/health verification; run its Repair before installing or repairing gopls", ErrMissingPrerequisite)
			}
			return managedLSPBinding("go-sdk", sdkState.Installed, sdkState.Revision), nil
		}
		if !goHostOverrideExplicit() {
			return lspSDKBinding{}, fmt.Errorf("%w: Go SDK prerequisite (go-sdk) is not installed. Install Go SDK first or use Install all. (Host Go requires an explicit MAWAM_GO_BIN or MAWAM_GO_HOST_OVERRIDE=true opt-in.)", ErrMissingPrerequisite)
		}
		bin, goroot, out, sum, err := resolveTrustedGo(ctx)
		if err != nil {
			return lspSDKBinding{}, err
		}
		versionOut := strings.TrimSpace(out)
		return lspSDKBinding{
			SDKStack:    "host-go",
			SDKVersion:  versionOut,
			SDKRevision: sum,
			SDKIdentity: "host-go:" + sum + ":" + goroot + ":" + versionOut,
			HostPath:    bin,
			HostRoot:    goroot,
		}, nil
	case "rust-lsp":
		sdkState := m["rust-sdk"]
		if sdkState.Installed != "" {
			if !s.onDiskHealthy("rust-sdk", sdkState) || sdkState.Revision == "" {
				return lspSDKBinding{}, fmt.Errorf("%w: managed Rust SDK (rust-sdk) is installed but failed identity/health verification; run its Repair before installing or repairing rust-analyzer", ErrMissingPrerequisite)
			}
			return managedLSPBinding("rust-sdk", sdkState.Installed, sdkState.Revision), nil
		}
		if !rustHostOverrideExplicit() {
			return lspSDKBinding{}, fmt.Errorf("%w: Rust SDK prerequisite (rust-sdk) is not installed. Install Rust SDK first or use Install all. (Host Rust requires an explicit MAWAM_RUST_HOST_OVERRIDE=true opt-in.)", ErrMissingPrerequisite)
		}
		sysroot, rustc, cargo, target, err := resolveHostRustSysroot(ctx, goos, goarch)
		if err != nil {
			return lspSDKBinding{}, err
		}
		rustcSum, err := fileSHA256(rustc)
		if err != nil || len(rustcSum) != 64 {
			return lspSDKBinding{}, fmt.Errorf("%w: hash host rustc: %v", ErrMissingPrerequisite, err)
		}
		cargoSum, err := fileSHA256(cargo)
		if err != nil || len(cargoSum) != 64 {
			return lspSDKBinding{}, fmt.Errorf("%w: hash host cargo: %v", ErrMissingPrerequisite, err)
		}
		versionOut, _ := boundedCommand(ctx, 10*time.Second, rustc, []string{"--version"}, rustHostSafeEnv(os.TempDir()), "")
		version := parseRustcVersion(versionOut)
		if version == "" {
			version = strings.TrimSpace(versionOut)
		}
		rev := rustcSum + ":" + cargoSum
		return lspSDKBinding{
			SDKStack:    "host-rust",
			SDKVersion:  version,
			SDKRevision: rev,
			SDKIdentity: "host-rust:" + rustcSum + ":" + cargoSum + ":" + sysroot + ":" + target + ":" + version,
			HostPath:    rustc,
			HostRoot:    sysroot,
			HostCargo:   cargo,
		}, nil
	default:
		return lspSDKBinding{}, nil
	}
}

// verifyLSPBinding requires persisted exact SDK binding metadata and checks it
// against the current managed/host SDK identity.
func (s *ToolchainStore) verifyLSPBinding(ctx context.Context, lspStack string, st toolchainState) (lspSDKBinding, error) {
	required := lspStack == "go-lsp" || lspStack == "rust-lsp"
	if !required {
		return lspSDKBinding{}, nil
	}
	stored := bindingFromState(st)
	if stored.SDKIdentity == "" || stored.SDKStack == "" || stored.SDKRevision == "" {
		return lspSDKBinding{}, fmt.Errorf("%w: %s lacks verified SDK pairing metadata; run Repair to bind the exact SDK identity", ErrToolchainVerify, lspStack)
	}
	current, err := s.resolveLSPBinding(ctx, lspStack)
	if err != nil {
		return lspSDKBinding{}, fmt.Errorf("%w: %s SDK binding cannot be verified: %v", ErrToolchainVerify, lspStack, err)
	}
	if !stored.matches(current) {
		return lspSDKBinding{}, fmt.Errorf("%w: %s is bound to %s/%s (%s) but current SDK is %s/%s (%s); run Repair to revalidate the compatible pair", ErrToolchainVerify, lspStack, stored.SDKStack, stored.SDKVersion, stored.SDKRevision, current.SDKStack, current.SDKVersion, current.SDKRevision)
	}
	return current, nil
}

// lspPairingCompatibleMetadata validates persisted exact SDK pairing against
// loaded toolchain state without hashing binaries or executing host probes.
// It is the metadata-only contract used by fast inventory and runtime readiness.
func (s *ToolchainStore) lspPairingCompatibleMetadata(stack string, st toolchainState, states map[string]toolchainState) (bool, string) {
	if stack != "go-lsp" && stack != "rust-lsp" {
		return true, ""
	}
	if st.Installed == "" {
		return true, ""
	}
	if st.SDKIdentity == "" || st.SDKStack == "" || st.SDKRevision == "" {
		return false, "This LSP has no verified SDK pairing metadata (legacy or incomplete install). Run Repair to validate and bind the exact managed SDK or explicit host identity."
	}
	switch st.SDKStack {
	case "go-sdk", "rust-sdk":
		expectedSDK := "go-sdk"
		if stack == "rust-lsp" {
			expectedSDK = "rust-sdk"
		}
		if st.SDKStack != expectedSDK {
			return false, fmt.Sprintf("LSP is bound to incompatible SDK stack %s (expected %s); run Repair.", st.SDKStack, expectedSDK)
		}
		expectedIdentity := managedLSPBinding(st.SDKStack, st.SDKVersion, st.SDKRevision).SDKIdentity
		if st.SDKIdentity != expectedIdentity || st.SDKVersion == "" || st.SDKRevision == "" {
			return false, "LSP SDK pairing metadata is malformed; run Repair."
		}
		sdkSt, ok := states[st.SDKStack]
		if !ok || sdkSt.Installed == "" || !sdkSt.Verified || sdkSt.ProbeVersion == "" || sdkSt.ProbeVersion != sdkSt.Installed {
			return false, fmt.Sprintf("LSP requires a verified managed %s prerequisite; run its Repair/install.", st.SDKStack)
		}
		goos, goarch := s.currentPlatform()
		if (sdkSt.PlatformOS != "" && sdkSt.PlatformOS != goos) || (sdkSt.PlatformArch != "" && sdkSt.PlatformArch != goarch) {
			return false, fmt.Sprintf("LSP prerequisite %s was verified for a different platform; run Repair.", st.SDKStack)
		}
		if sdkSt.Installed != st.SDKVersion || sdkSt.Revision == "" || sdkSt.Revision != st.SDKRevision {
			return false, fmt.Sprintf("LSP is bound to %s %s (%s) but current SDK is %s %s (%s); run Repair to revalidate the compatible pair.", st.SDKStack, st.SDKVersion, st.SDKRevision, st.SDKStack, sdkSt.Installed, sdkSt.Revision)
		}
		if !s.onDiskPresentInDir(st.SDKStack, sdkSt, s.stackDir(st.SDKStack)) {
			return false, fmt.Sprintf("LSP prerequisite %s files are missing or incomplete; run Repair.", st.SDKStack)
		}
		return true, ""
	case "host-go":
		if stack != "go-lsp" {
			return false, "LSP host SDK stack host-go is invalid for this language; run Repair."
		}
		if !goHostOverrideExplicit() {
			return false, "LSP explicit host Go override is no longer enabled; run Repair or install the managed Go SDK."
		}
		if st.SDKVersion == "" || !validSHA256Hex(st.SDKRevision) || !strings.HasPrefix(st.SDKIdentity, "host-go:") || st.SDKHostPath == "" || st.SDKHostRoot == "" {
			return false, "LSP host Go pairing metadata is incomplete; run Repair."
		}
		if info, err := os.Stat(filepath.Join(st.SDKHostRoot, "src", "runtime")); err != nil || !info.IsDir() {
			return false, "LSP host Go GOROOT binding is incomplete; run Repair."
		}
		have, hErr := filepath.EvalSymlinks(st.SDKHostPath)
		if hErr != nil || filepath.Base(have) != stackExe(runtime.GOOS, "go") || filepath.Base(filepath.Dir(have)) != "bin" {
			return false, "LSP host Go binary binding is invalid; run Repair."
		}
		if !samePlatformPathForTrust(filepath.Dir(filepath.Dir(have)), st.SDKHostRoot) {
			return false, "LSP host Go binary does not match its bound GOROOT; run Repair."
		}
		if expected := strings.TrimSpace(os.Getenv("MAWAM_GO_BIN_SHA256")); expected != "" && (!validSHA256Hex(expected) || !strings.EqualFold(expected, st.SDKRevision)) {
			return false, "LSP explicit host Go checksum pin no longer matches the verified binding; run Repair."
		}
		if explicit := strings.TrimSpace(os.Getenv("MAWAM_GO_BIN")); explicit != "" {
			want, wErr := filepath.EvalSymlinks(explicit)
			if wErr != nil || !samePlatformPathForTrust(want, have) {
				return false, "LSP explicit host Go binary no longer matches the verified binding; run Repair."
			}
		}
		return true, ""
	case "host-rust":
		if stack != "rust-lsp" {
			return false, "LSP host SDK stack host-rust is invalid for this language; run Repair."
		}
		if !rustHostOverrideExplicit() {
			return false, "LSP explicit host Rust override is no longer enabled; run Repair or install the managed Rust SDK."
		}
		parts := strings.SplitN(st.SDKRevision, ":", 2)
		if st.SDKVersion == "" || len(parts) != 2 || !validSHA256Hex(parts[0]) || !validSHA256Hex(parts[1]) || !strings.HasPrefix(st.SDKIdentity, "host-rust:") || st.SDKHostPath == "" || st.SDKHostRoot == "" || st.SDKHostCargo == "" {
			return false, "LSP host Rust pairing metadata is incomplete; run Repair."
		}
		if info, err := os.Stat(filepath.Join(st.SDKHostRoot, "lib", "rustlib", "src", "rust", "library")); err != nil || !info.IsDir() {
			return false, "LSP host Rust sysroot rust-src binding is incomplete; run Repair."
		}
		return true, ""
	default:
		return false, "LSP lacks a verified managed or explicit host SDK pairing; run Repair."
	}
}

func samePlatformPathForTrust(a, b string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
	}
	return filepath.Clean(a) == filepath.Clean(b)
}

// sdkCompatible enforces persisted exact SDK pairing for list/UI inventory using
// metadata-only checks (no executable probes or file hashing).
func (s *ToolchainStore) sdkCompatible(stack string, st toolchainState, states map[string]toolchainState, item *toolchain.Item) bool {
	ok, reason := s.lspPairingCompatibleMetadata(stack, st, states)
	if stack != "go-lsp" && stack != "rust-lsp" {
		return true
	}
	if !ok {
		item.SDKCompatible = ptrBool(false)
		if item.BlockedReason == "" {
			item.BlockedReason = reason
		}
		return false
	}
	if st.Installed != "" {
		item.SDKCompatible = ptrBool(true)
	}
	return true
}

// isLSPPrerequisiteSatisfied validates that an LSP install has a resolvable
// managed SDK or explicit verified host binding.
func isLSPPrerequisiteSatisfied(s *ToolchainStore, _ map[string]toolchainState, stack string) error {
	if stack != "go-lsp" && stack != "rust-lsp" {
		return nil
	}
	_, err := s.resolveLSPBinding(context.Background(), stack)
	return err
}

// VerifyManagedComponentIdentity validates persisted install-time executable
// digests for a managed SDK/LSP stack. Exported for broker runtime admission.
func VerifyManagedComponentIdentity(stack, dir string, components map[string]string, goos, goarch string) error {
	if !isManagedTrustStack(stack) {
		return fmt.Errorf("%w: unsupported managed trust stack %q", ErrToolchainVerify, stack)
	}
	return verifyStackComponentsForPlatform(stack, dir, components, goos, goarch)
}

// VerifyManagedComponentPresence performs the metadata-only component manifest
// shape and regular non-symlink file presence check for broker status reads.
func VerifyManagedComponentPresence(stack, dir string, components map[string]string, goos, goarch string) error {
	if !isManagedTrustStack(stack) {
		return fmt.Errorf("%w: unsupported managed trust stack %q", ErrToolchainVerify, stack)
	}
	return verifyStackComponentsPresenceForPlatform(stack, dir, components, goos, goarch)
}
