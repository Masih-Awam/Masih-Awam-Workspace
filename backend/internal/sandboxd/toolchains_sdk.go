package sandboxd

import (
	"compress/gzip"
	"context"
	"fmt"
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

const maxRustSDKExtractedBytes = 2 << 30

func isSDKStack(stack string) bool {
	return stack == "go-sdk" || stack == "rust-sdk"
}

func sdkExecutableName(base string) string {
	if runtime.GOOS == "windows" {
		return base + ".exe"
	}
	return base
}

func executableFile(path string) bool {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return false
	}
	return isExecutableFileInfo(info, runtime.GOOS)
}

func hasGoSDKLayout(dir, goos, goarch string) bool {
	suffix := ""
	if goos == "windows" {
		suffix = ".exe"
	}
	if !executableFile(filepath.Join(dir, "bin", "go"+suffix)) {
		return false
	}
	if !executableFile(filepath.Join(dir, "bin", "gofmt"+suffix)) {
		return false
	}
	if info, err := os.Stat(filepath.Join(dir, "src", "runtime")); err != nil || !info.IsDir() {
		return false
	}
	toolDir := filepath.Join(dir, "pkg", "tool", goos+"_"+goarch)
	if info, err := os.Stat(toolDir); err != nil || !info.IsDir() {
		return false
	}
	if !executableFile(filepath.Join(toolDir, "compile"+suffix)) {
		return false
	}
	if !executableFile(filepath.Join(toolDir, "link"+suffix)) {
		return false
	}
	return true
}

func hasRustSDKLayout(dir, goos, goarch string) bool {
	target, ok := rustSDKTargets[goos+"/"+goarch]
	if !ok {
		return false
	}
	suffix := ""
	if goos == "windows" {
		suffix = ".exe"
	}
	for _, name := range []string{"rustc", "cargo", "rustfmt", "clippy-driver", "cargo-clippy"} {
		if !executableFile(filepath.Join(dir, "bin", name+suffix)) {
			return false
		}
	}
	stdDir := filepath.Join(dir, "lib", "rustlib", target, "lib")
	entries, err := os.ReadDir(stdDir)
	if err != nil || len(entries) == 0 {
		return false
	}
	hasStd := false
	for _, e := range entries {
		name := strings.ToLower(e.Name())
		if strings.HasPrefix(name, "libstd-") || strings.HasPrefix(name, "std-") || name == "libstd.rlib" {
			hasStd = true
			break
		}
	}
	if !hasStd {
		return false
	}
	if info, err := os.Stat(filepath.Join(dir, "lib", "rustlib", "src", "rust", "library")); err != nil || !info.IsDir() {
		return false
	}
	return true
}

func goHostOverrideExplicit() bool {
	if strings.TrimSpace(os.Getenv("MAWAM_GO_BIN")) != "" {
		return true
	}
	return strings.EqualFold(strings.TrimSpace(os.Getenv("MAWAM_GO_HOST_OVERRIDE")), "true")
}

func rustHostOverrideExplicit() bool {
	return strings.EqualFold(strings.TrimSpace(os.Getenv("MAWAM_RUST_HOST_OVERRIDE")), "true")
}

func goSDKProbeEnv(dir, home, tmp, gocache, gopath, gomodcache string) []string {
	ensurePlatformHomeDirs(home)
	binDir := filepath.Join(dir, "bin")
	env := []string{"PATH=" + sandboxPathEnv(binDir)}
	env = append(env, platformRuntimeEnv(home, tmp)...)
	env = append(env,
		"LANG=C.UTF-8",
		"NO_COLOR=1",
		"GOROOT="+dir,
		"GOTOOLCHAIN=local",
		"GOWORK=off",
		"GOPROXY=off",
		"GOSUMDB=off",
		"GOFLAGS=-mod=readonly",
		"CGO_ENABLED=0",
		"GOPATH="+gopath,
		"GOMODCACHE="+gomodcache,
		"GOCACHE="+gocache,
	)
	return env
}

func (s *ToolchainStore) stageSDK(ctx context.Context, stack, targetVer string) (string, string, error) {
	switch stack {
	case "go-sdk":
		return s.stageGoSDK(ctx, targetVer)
	case "rust-sdk":
		return s.stageRustSDK(ctx, targetVer)
	default:
		return "", "", ErrUnknownToolchain
	}
}

func (s *ToolchainStore) stageGoSDK(ctx context.Context, targetVer string) (string, string, error) {
	dependency.ReportPhase(ctx, dependency.PhasePreflight)
	if targetVer != pinnedGoSDKVersion {
		return "", "", fmt.Errorf("%w: Go SDK target %s is not the reviewed %s", ErrTrustPinMissing, targetVer, pinnedGoSDKVersion)
	}
	goos, goarch := s.currentPlatform()
	pin, err := goSDKArchivePin(goos, goarch)
	if err != nil {
		return "", "", err
	}
	if err := s.checkFreeDiskSpace(s.dir); err != nil {
		return "", "", err
	}
	dependency.ReportPhase(ctx, dependency.PhaseSource)
	dependency.ReportEvent(ctx, "info", "Using reviewed Go SDK archive pin: "+pin.Name)
	tmpF, err := scratchTempFile(s, "go-sdk-*")
	if err != nil {
		return "", "", err
	}
	tmpPath := tmpF.Name()
	_ = tmpF.Close()
	defer func() { _ = os.Remove(tmpPath) }()
	dependency.ReportPhase(ctx, dependency.PhaseDownload)
	if err := downloadPinnedAsset(ctx, s.downloadHTTPClient(), pin, tmpPath, maxInt64(s.maxTarballSize(), 256<<20)); err != nil {
		return "", "", err
	}
	dependency.ReportPhase(ctx, dependency.PhaseChecksum)
	dependency.ReportEvent(ctx, "info", "Verified SHA-256 for "+pin.Name)
	toolchainsRoot := filepath.Join(s.dir, "toolchains")
	stagingDir := filepath.Join(toolchainsRoot, ".staging-go-sdk-"+randHex(6))
	committed := false
	defer func() {
		if !committed {
			_ = removeAllForce(stagingDir)
		}
	}()
	if err := os.MkdirAll(stagingDir, 0o755); err != nil {
		return "", "", fmt.Errorf("%w: %v", ErrToolchainStateWrite, err)
	}
	dependency.ReportPhase(ctx, dependency.PhaseExtract)
	if goos == "windows" {
		if err := extractZipArchive(tmpPath, stagingDir, 1, maxInt64(s.maxExtractSize(), 512<<20)); err != nil {
			return "", "", err
		}
	} else {
		f, err := os.Open(tmpPath)
		if err != nil {
			return "", "", fmt.Errorf("%w: %v", ErrToolchainExtract, err)
		}
		gz, gzErr := gzip.NewReader(f)
		if gzErr != nil {
			_ = f.Close()
			return "", "", fmt.Errorf("%w: open gzip: %v", ErrToolchainExtract, gzErr)
		}
		extractErr := extractTarSafely(gz, stagingDir, 1, maxInt64(s.maxExtractSize(), 512<<20))
		_ = gz.Close()
		_ = f.Close()
		if extractErr != nil {
			return "", "", extractErr
		}
	}
	_ = os.Remove(tmpPath)
	if !hasGoSDKLayout(stagingDir, goos, goarch) {
		return "", "", fmt.Errorf("%w: extracted Go SDK is missing required bin/gofmt/src/pkg layout", ErrToolchainVerify)
	}
	dependency.ReportPhase(ctx, dependency.PhaseHealth)
	if err := s.verifyGoSDK(ctx, stagingDir, targetVer, goos, goarch); err != nil {
		return "", "", err
	}
	revID := "rev-" + randHex(6)
	if err := s.writeRevisionMeta(stagingDir, targetVer, nil, revID, true, targetVer, nowRFC3339()); err != nil {
		return "", "", fmt.Errorf("%w: %v", ErrToolchainStateWrite, err)
	}
	committed = true
	return stagingDir, revID, nil
}

func (s *ToolchainStore) stageRustSDK(ctx context.Context, targetVer string) (string, string, error) {
	dependency.ReportPhase(ctx, dependency.PhasePreflight)
	if targetVer != pinnedRustSDKVersion {
		return "", "", fmt.Errorf("%w: Rust SDK target %s is not the reviewed %s", ErrTrustPinMissing, targetVer, pinnedRustSDKVersion)
	}
	goos, goarch := s.currentPlatform()
	target, assets, err := rustSDKAssetsFor(goos, goarch)
	if err != nil {
		return "", "", err
	}
	linker, err := s.rustLinker(goos, goarch)
	if err != nil {
		return "", "", err
	}
	if err := s.checkFreeDiskSpace(s.dir); err != nil {
		return "", "", err
	}
	dependency.ReportEvent(ctx, "info", fmt.Sprintf("Using reviewed Rust SDK %s distribution (%s) with verified native linker %s", pinnedRustSDKVersion, target, linker.LinkerPath))
	toolchainsRoot := filepath.Join(s.dir, "toolchains")
	stagingDir := filepath.Join(toolchainsRoot, ".staging-rust-sdk-"+randHex(6))
	committed := false
	defer func() {
		if !committed {
			_ = removeAllForce(stagingDir)
		}
	}()
	if err := os.MkdirAll(stagingDir, 0o755); err != nil {
		return "", "", fmt.Errorf("%w: %v", ErrToolchainStateWrite, err)
	}
	for _, component := range assets {
		if err := ctx.Err(); err != nil {
			return "", "", err
		}
		dependency.ReportPhase(ctx, dependency.PhaseSource)
		dependency.ReportEvent(ctx, "info", "Using reviewed Rust SDK component pin: "+component.Asset.Name)
		tmpF, err := scratchTempFile(s, "rust-sdk-*")
		if err != nil {
			return "", "", err
		}
		tmpPath := tmpF.Name()
		_ = tmpF.Close()
		dependency.ReportPhase(ctx, dependency.PhaseDownload)
		if err := downloadPinnedAsset(ctx, s.downloadHTTPClient(), component.Asset, tmpPath, maxInt64(s.maxTarballSize(), 256<<20)); err != nil {
			_ = os.Remove(tmpPath)
			return "", "", err
		}
		dependency.ReportPhase(ctx, dependency.PhaseChecksum)
		dependency.ReportEvent(ctx, "info", "Verified SHA-256 for "+component.Asset.Name)
		dependency.ReportPhase(ctx, dependency.PhaseExtract)
		f, err := os.Open(tmpPath)
		if err != nil {
			_ = os.Remove(tmpPath)
			return "", "", fmt.Errorf("%w: %v", ErrToolchainExtract, err)
		}
		gz, gzErr := gzip.NewReader(f)
		if gzErr != nil {
			_ = f.Close()
			_ = os.Remove(tmpPath)
			return "", "", fmt.Errorf("%w: open gzip %s: %v", ErrToolchainExtract, component.Kind, gzErr)
		}
		extractErr := extractTarSafely(gz, stagingDir, 2, maxRustSDKExtractedBytes)
		_ = gz.Close()
		_ = f.Close()
		_ = os.Remove(tmpPath)
		if extractErr != nil {
			return "", "", extractErr
		}
	}
	_ = goos
	if !hasRustSDKLayout(stagingDir, goos, goarch) {
		return "", "", fmt.Errorf("%w: extracted Rust SDK is missing required binaries, %s stdlib, or rust-src", ErrToolchainVerify, target)
	}
	dependency.ReportPhase(ctx, dependency.PhaseHealth)
	if err := s.verifyRustSDK(ctx, stagingDir, targetVer, target, goos, goarch); err != nil {
		return "", "", err
	}
	revID := "rev-" + randHex(6)
	if err := s.writeRevisionMeta(stagingDir, targetVer, nil, revID, true, targetVer, nowRFC3339()); err != nil {
		return "", "", fmt.Errorf("%w: %v", ErrToolchainStateWrite, err)
	}
	committed = true
	return stagingDir, revID, nil
}

// resolveGoSDKForLSP returns the verified managed Go SDK location for gopls install/probes,
// or an explicitly opted-in host override. It never silently falls back to host PATH.
func (s *ToolchainStore) resolveGoSDKForLSP(ctx context.Context) (goBin, goroot, versionOut, hash string, err error) {
	if s != nil {
		s.mu.Lock()
		m, loadErr := s.load()
		s.mu.Unlock()
		if loadErr == nil {
			st := m["go-sdk"]
			if st.Installed != "" && s.onDiskHealthy("go-sdk", st) {
				goos, goarch := s.currentPlatform()
				dir := s.stackDir("go-sdk")
				if hasGoSDKLayout(dir, goos, goarch) {
					goBin = filepath.Join(dir, "bin", map[bool]string{true: "go.exe", false: "go"}[goos == "windows"])
					sum, hErr := fileSHA256(goBin)
					if hErr == nil && len(sum) == 64 {
						return goBin, dir, "go version go" + st.Installed, sum, nil
					}
				}
			}
		}
	}
	if goHostOverrideExplicit() {
		return resolveTrustedGo(ctx)
	}
	return "", "", "", "", fmt.Errorf("%w: managed Go SDK (go-sdk) is not installed; install go-sdk first (or use Install all). Host Go is only used with an explicit MAWAM_GO_BIN/MAWAM_GO_HOST_OVERRIDE opt-in.", ErrMissingPrerequisite)
}

// resolveRustSDKForLSP returns the verified managed Rust SDK sysroot for rust-analyzer install/probes,
// or an explicitly opted-in host override. It never silently falls back to host PATH.
func (s *ToolchainStore) resolveRustSDKForLSP(ctx context.Context) (sysroot, rustc, cargo, target string, err error) {
	goos, goarch := runtime.GOOS, runtime.GOARCH
	if s != nil {
		goos, goarch = s.currentPlatform()
		if s != nil {
			s.mu.Lock()
			m, loadErr := s.load()
			s.mu.Unlock()
			if loadErr == nil {
				st := m["rust-sdk"]
				if st.Installed != "" && s.onDiskHealthy("rust-sdk", st) {
					dir := s.stackDir("rust-sdk")
					target, ok := rustSDKTargets[goos+"/"+goarch]
					if ok && hasRustSDKLayout(dir, goos, goarch) {
						suffix := ""
						if goos == "windows" {
							suffix = ".exe"
						}
						return dir, filepath.Join(dir, "bin", "rustc"+suffix), filepath.Join(dir, "bin", "cargo"+suffix), target, nil
					}
				}
			}
		}
	}
	if rustHostOverrideExplicit() {
		return resolveHostRustSysroot(ctx, goos, goarch)
	}
	return "", "", "", "", fmt.Errorf("%w: managed Rust SDK (rust-sdk) is not installed; install rust-sdk first (or use Install all). Host Rust is only used with an explicit MAWAM_RUST_HOST_OVERRIDE=true opt-in.", ErrMissingPrerequisite)
}

func resolveHostRustSysroot(ctx context.Context, goos, goarch string) (string, string, string, string, error) {
	target, ok := rustSDKTargets[goos+"/"+goarch]
	if !ok {
		return "", "", "", "", fmt.Errorf("%w: host Rust override unsupported on %s/%s", ErrToolchainUnsupportedPlatform, goos, goarch)
	}
	rustc, err := exec.LookPath("rustc")
	if err != nil {
		return "", "", "", "", fmt.Errorf("%w: host rustc not found (MAWAM_RUST_HOST_OVERRIDE=true)", ErrMissingPrerequisite)
	}
	cargo, err := exec.LookPath("cargo")
	if err != nil {
		return "", "", "", "", fmt.Errorf("%w: host cargo not found (MAWAM_RUST_HOST_OVERRIDE=true)", ErrMissingPrerequisite)
	}
	out, err := boundedCommand(ctx, 10*time.Second, rustc, []string{"--print", "sysroot"}, rustHostSafeEnv(os.TempDir()), "")
	if err != nil || strings.TrimSpace(out) == "" {
		return "", "", "", "", fmt.Errorf("%w: host rustc --print sysroot failed", ErrMissingPrerequisite)
	}
	sysroot := strings.TrimSpace(out)
	if info, statErr := os.Stat(filepath.Join(sysroot, "lib", "rustlib", "src", "rust", "library")); statErr != nil || !info.IsDir() {
		return "", "", "", "", fmt.Errorf("%w: host Rust rust-src component is missing from %s", ErrMissingPrerequisite, sysroot)
	}
	if _, statErr := os.Stat(filepath.Join(sysroot, "lib", "rustlib", target, "lib")); statErr != nil {
		return "", "", "", "", fmt.Errorf("%w: host Rust stdlib for %s is missing from %s", ErrMissingPrerequisite, target, sysroot)
	}
	return sysroot, rustc, cargo, target, nil
}

// sdkProbeWrapper keeps unused context import satisfied in builds where SDK probes are disabled.
var _ = sort.Strings

var toolchainPrerequisiteStacks = map[string][]string{
	"go-lsp":   {"go-sdk"},
	"rust-lsp": {"rust-sdk"},
}

func (s *ToolchainStore) attachPrerequisites(item *toolchain.Item, stack string, states map[string]toolchainState) {
	reqs := toolchainPrerequisiteStacks[stack]
	if len(reqs) == 0 || item == nil {
		return
	}
	goos, goarch := s.currentPlatform()
	for _, prereq := range reqs {
		spec, ok := s.catalog[prereq]
		if !ok {
			continue
		}
		st := states[prereq]
		supported, note := s.capabilityFor(prereq, goos, goarch)
		healthy := st.Installed != "" && s.onDiskPresentInDir(prereq, st, s.stackDir(prereq))
		state := "not_installed"
		reason := ""
		switch {
		case !supported:
			state = "blocked"
			reason = note
		case st.Installed == "":
			state = "not_installed"
			reason = "Install " + spec.Name + " first (or use Install all)."
		case !healthy:
			state = "unhealthy"
			reason = spec.Name + " is installed but needs repair before this component can be installed."
		default:
			state = "ready"
		}
		item.Prerequisites = append(item.Prerequisites, toolchain.Prerequisite{
			Stack:            prereq,
			Name:             spec.Name,
			TargetVersion:    spec.Version,
			InstalledVersion: st.Installed,
			State:            state,
			Healthy:          healthy,
			Ready:            state == "ready",
			BlockedReason:    reason,
		})
	}
}

func ptrBool(v bool) *bool { return &v }

// hostOverrideSatisfies performs cheap metadata-only detection of an explicit
// host override for list rendering; it never executes host binaries. Full
// identity/version verification happens on install/repair/recheck/admission.
func (s *ToolchainStore) hostOverrideSatisfies(stack string, states map[string]toolchainState) bool {
	switch stack {
	case "go-lsp":
		if st, ok := states["go-lsp"]; ok && st.Installed != "" && st.SDKStack == "host-go" {
			if compatible, _ := s.lspPairingCompatibleMetadata("go-lsp", st, states); compatible {
				return true
			}
		}
		if strings.TrimSpace(os.Getenv("MAWAM_GO_BIN_SHA256")) != "" {
			// A pinned checksum requires persisted verified host binding or full Recheck; never hash in list.
			return false
		}
		if !goHostOverrideExplicit() {
			return false
		}
		candidates, _ := trustedGoCandidates()
		for _, candidate := range candidates {
			if _, _, err := validateTrustedGoLocationMetadata(candidate); err == nil {
				return true
			}
		}
		return false
	case "rust-lsp":
		if st, ok := states["rust-lsp"]; ok && st.Installed != "" && st.SDKStack == "host-rust" {
			if compatible, _ := s.lspPairingCompatibleMetadata("rust-lsp", st, states); compatible {
				return true
			}
		}
		// Metadata-only inventory cannot execute rustc --print sysroot; unbound host Rust
		// requires install/repair/recheck verification before the prerequisite is ready.
		return false
	default:
		return false
	}
}

func (s *ToolchainStore) markHostOverridePrerequisite(item *toolchain.Item, stack string, states map[string]toolchainState) {
	if len(item.Prerequisites) == 0 || !s.hostOverrideSatisfies(stack, states) {
		return
	}
	for i := range item.Prerequisites {
		item.Prerequisites[i].Ready = true
		item.Prerequisites[i].State = "ready"
		item.Prerequisites[i].BlockedReason = "Explicit host override active; managed SDK is preferred when installed."
	}
}

func (s *ToolchainStore) missingPrerequisiteReason(stack string) string {
	if stack == "go-lsp" {
		return "BLOCKED: missing prerequisite: Go SDK (go-sdk) with a verified Go compiler prerequisite is not installed. Install Go SDK first or use Install all."
	}
	return "BLOCKED: missing prerequisite: managed Rust SDK prerequisite (rust-sdk) is not installed. Install Rust SDK first or use Install all."
}

func sdkDependentLSP(stack string) string {
	switch stack {
	case "go-sdk":
		return "go-lsp"
	case "rust-sdk":
		return "rust-lsp"
	default:
		return ""
	}
}
