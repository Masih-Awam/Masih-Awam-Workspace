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

// findRustLinker locates the native linker required for the supported Rust target.
func findRustLinker(goos, goarch string) (string, error) {
	if goos != "windows" && goarch != "amd64" {
		return "", fmt.Errorf("%w: Rust SDK is only supported on AMD64", ErrMissingPrerequisite)
	}
	switch goos {
	case "linux":
		for _, name := range []string{"cc", "gcc", "clang"} {
			if p, err := exec.LookPath(name); err == nil {
				return p, nil
			}
		}
		return "", fmt.Errorf("%w: native C linker not found (install gcc or clang; required to link Rust binaries)", ErrMissingPrerequisite)
	case "darwin":
		for _, p := range []string{"/usr/bin/cc", "/usr/bin/clang", "/usr/bin/ld"} {
			if executableFile(p) {
				return p, nil
			}
		}
		return "", fmt.Errorf("%w: macOS Command Line Tools linker not found; run `xcode-select --install` (required to link Rust binaries)", ErrMissingPrerequisite)
	case "windows":
		var candidates []string
		if vct := strings.TrimSpace(os.Getenv("VCToolsInstallDir")); vct != "" {
			candidates = append(candidates, filepath.Join(vct, "bin", "Hostx64", "x64", "link.exe"))
		}
		roots := []string{}
		if pf := os.Getenv("ProgramFiles"); pf != "" {
			roots = append(roots, filepath.Join(pf, "Microsoft Visual Studio"))
		} else {
			roots = append(roots, `C:\Program Files\Microsoft Visual Studio`)
		}
		if pf86 := os.Getenv("ProgramFiles(x86)"); pf86 != "" {
			roots = append(roots, filepath.Join(pf86, "Microsoft Visual Studio"))
		} else {
			roots = append(roots, `C:\Program Files (x86)\Microsoft Visual Studio`)
		}
		for _, root := range roots {
			for _, edition := range []string{"2022", "2019"} {
				for _, product := range []string{"BuildTools", "Community", "Professional", "Enterprise"} {
					base := filepath.Join(root, edition, product, "VC", "Tools", "MSVC")
					versions, err := os.ReadDir(base)
					if err != nil {
						continue
					}
					var names []string
					for _, v := range versions {
						if v.IsDir() {
							names = append(names, v.Name())
						}
					}
					sort.Sort(sort.Reverse(sort.StringSlice(names)))
					for _, v := range names {
						candidates = append(candidates, filepath.Join(base, v, "bin", "Hostx64", "x64", "link.exe"))
					}
				}
			}
		}
		for _, cand := range candidates {
			if executableFile(cand) {
				return cand, nil
			}
		}
		return "", fmt.Errorf("%w: Visual Studio Build Tools MSVC linker (link.exe) not found; install the official Visual Studio Build Tools with the Desktop development with C++ workload, then retry", ErrMissingPrerequisite)
	default:
		return "", fmt.Errorf("%w: Rust SDK linker detection unsupported on %s/%s", ErrToolchainUnsupportedPlatform, goos, goarch)
	}
}

func (s *ToolchainStore) checkRustLinker(goos, goarch string) error {
	fn := s.rustLinkerFunc
	if fn == nil {
		fn = findRustLinker
	}
	_, err := fn(goos, goarch)
	return err
}

// RustLinker returns the verified native linker path for the current platform.
func RustLinker(goos, goarch string) (string, error) { return findRustLinker(goos, goarch) }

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

func rustSDKEnv(dir, home, tmp, cargoHome, linkerDir string) []string {
	ensurePlatformHomeDirs(home)
	pathDirs := []string{filepath.Join(dir, "bin")}
	if linkerDir != "" {
		pathDirs = append(pathDirs, linkerDir)
	}
	if runtime.GOOS != "windows" {
		pathDirs = append(pathDirs, "/usr/bin", "/bin")
	}
	env := []string{"PATH=" + sandboxPathEnv(pathDirs...)}
	env = append(env, platformRuntimeEnv(home, tmp)...)
	env = append(env,
		"LANG=C.UTF-8",
		"NO_COLOR=1",
		"CARGO_HOME="+cargoHome,
		"RUSTUP_HOME="+filepath.Join(home, ".rustup-disabled"),
		"RUST_SRC_PATH="+filepath.Join(dir, "lib", "rustlib", "src", "rust", "library"),
		"CARGO_NET_OFFLINE=true",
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
	if err := verifyGoSDK(ctx, stagingDir, targetVer, goos, goarch); err != nil {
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
	linker, err := s.rustLinkerPath(goos, goarch)
	if err != nil {
		return "", "", err
	}
	if err := s.checkFreeDiskSpace(s.dir); err != nil {
		return "", "", err
	}
	dependency.ReportEvent(ctx, "info", fmt.Sprintf("Using reviewed Rust SDK %s distribution (%s) with verified native linker %s", pinnedRustSDKVersion, target, linker))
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
	if err := verifyRustSDK(ctx, stagingDir, targetVer, target, goos, goarch); err != nil {
		return "", "", err
	}
	revID := "rev-" + randHex(6)
	if err := s.writeRevisionMeta(stagingDir, targetVer, nil, revID, true, targetVer, nowRFC3339()); err != nil {
		return "", "", fmt.Errorf("%w: %v", ErrToolchainStateWrite, err)
	}
	committed = true
	return stagingDir, revID, nil
}

func (s *ToolchainStore) rustLinkerPath(goos, goarch string) (string, error) {
	fn := s.rustLinkerFunc
	if fn == nil {
		fn = findRustLinker
	}
	return fn(goos, goarch)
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

func (s *ToolchainStore) attachPrerequisites(item *toolchain.Item, stack string) {
	reqs := toolchainPrerequisiteStacks[stack]
	if len(reqs) == 0 || item == nil {
		return
	}
	goos, goarch := s.currentPlatform()
	m, _ := s.load()
	for _, prereq := range reqs {
		spec, ok := s.catalog[prereq]
		if !ok {
			continue
		}
		st := m[prereq]
		supported, note := s.capabilityFor(prereq, goos, goarch)
		healthy := st.Installed != "" && s.onDiskHealthy(prereq, st)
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

// sdkCompatible reports whether an installed LSP still matches the managed SDK version
// recorded when it was verified. Legacy installations without a recorded SDK version are
// preserved for non-destructive migration; explicit "host" states require the host opt-in.
func (s *ToolchainStore) sdkCompatible(stack string, st toolchainState, item *toolchain.Item) bool {
	reqs := toolchainPrerequisiteStacks[stack]
	if len(reqs) == 0 || st.Installed == "" {
		return true
	}
	if st.SDKVersion == "" {
		return true
	}
	if st.SDKVersion == "host" {
		ok := goHostOverrideExplicit()
		if stack == "rust-lsp" {
			ok = rustHostOverrideExplicit()
		}
		item.SDKCompatible = &ok
		if !ok {
			item.BlockedReason = "This LSP was verified against a host SDK; enable the explicit host override or install the managed SDK and run Repair."
		}
		return ok
	}
	m, err := s.load()
	if err != nil {
		item.SDKCompatible = ptrBool(false)
		item.BlockedReason = "Toolchain state could not be read to validate SDK compatibility."
		return false
	}
	sdkSt := m[reqs[0]]
	sdkSpec := s.catalog[reqs[0]]
	ok := sdkSt.Installed != "" && s.onDiskHealthy(reqs[0], sdkSt) && sdkSt.Installed == st.SDKVersion
	if !ok {
		item.SDKCompatible = ptrBool(false)
		if sdkSt.Installed == "" {
			item.BlockedReason = "Managed " + sdkSpec.Name + " is missing; install it and run Repair so this LSP is revalidated."
		} else if sdkSt.Installed != st.SDKVersion {
			item.BlockedReason = "Managed " + sdkSpec.Name + " changed (" + sdkSt.Installed + " installed, LSP verified with " + st.SDKVersion + "); run Repair to revalidate the compatible pair."
		} else {
			item.BlockedReason = "Managed " + sdkSpec.Name + " is unhealthy; repair it and revalidate this LSP."
		}
		return false
	}
	item.SDKCompatible = ptrBool(true)
	return true
}

func ptrBool(v bool) *bool { return &v }

func isLSPPrerequisiteSatisfied(s *ToolchainStore, m map[string]toolchainState, stack string) error {
	goos, goarch := s.currentPlatform()
	switch stack {
	case "go-lsp":
		if st := m["go-sdk"]; st.Installed != "" && s.onDiskHealthy("go-sdk", st) {
			return nil
		}
		if goHostOverrideExplicit() {
			_, _, _, _, err := resolveTrustedGo(context.Background())
			return err
		}
		return fmt.Errorf("%w: Go SDK prerequisite (go-sdk) is not installed. Install Go SDK first or use Install all. (Host Go requires an explicit MAWAM_GO_BIN or MAWAM_GO_HOST_OVERRIDE=true opt-in.)", ErrMissingPrerequisite)
	case "rust-lsp":
		if st := m["rust-sdk"]; st.Installed != "" && s.onDiskHealthy("rust-sdk", st) {
			return nil
		}
		if rustHostOverrideExplicit() {
			_, _, _, _, err := resolveHostRustSysroot(context.Background(), goos, goarch)
			return err
		}
		return fmt.Errorf("%w: Rust SDK prerequisite (rust-sdk) is not installed. Install Rust SDK first or use Install all. (Host Rust requires an explicit MAWAM_RUST_HOST_OVERRIDE=true opt-in.)", ErrMissingPrerequisite)
	default:
		return nil
	}
}

func (s *ToolchainStore) hostOverrideSatisfies(stack string) bool {
	goos, goarch := s.currentPlatform()
	switch stack {
	case "go-lsp":
		if !goHostOverrideExplicit() {
			return false
		}
		_, _, _, _, err := resolveTrustedGo(context.Background())
		return err == nil
	case "rust-lsp":
		if !rustHostOverrideExplicit() {
			return false
		}
		_, _, _, _, err := resolveHostRustSysroot(context.Background(), goos, goarch)
		return err == nil
	default:
		return false
	}
}

func (s *ToolchainStore) markHostOverridePrerequisite(item *toolchain.Item, stack string) {
	if len(item.Prerequisites) == 0 || !s.hostOverrideSatisfies(stack) {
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
