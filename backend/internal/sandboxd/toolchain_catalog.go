package sandboxd

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/dependency"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

func (s *ToolchainStore) resolveTargetVersion(_ context.Context, _ string, spec ToolchainSpec) string {
	// The reviewed target is authoritative. latest/upstream lookups are informational only and never install targets.
	return spec.Version
}

func (s *ToolchainStore) capabilityFor(stack, goos, goarch string) (bool, string) {
	if supported, note := platformSupportFor(stack, goos, goarch); !supported {
		return false, note
	}
	if goos == "windows" {
		if ok, note := platformToolchainSandboxGate(); !ok {
			return false, note
		}
	}
	switch stack {
	case "nodejs":
		ext := "tar.xz"
		switch goos {
		case "darwin":
			ext = "tar.gz"
		case "windows":
			ext = "zip"
		}
		if _, err := nodeArchivePin(goos, goarch, ext); err != nil {
			return false, "BLOCKED: " + err.Error()
		}
	case "rust-lsp":
		asset, err := rustAnalyzerAsset(goos, goarch)
		if err != nil {
			return false, "BLOCKED: " + err.Error()
		}
		if len(asset.SHA256) != 64 || !validSHA256Hex(asset.SHA256) {
			return false, "BLOCKED: reviewed SHA-256 pin missing for rust-analyzer " + rustAnalyzerReleaseTag + " " + asset.Platform
		}
		if _, _, err := rustSDKAssetsFor(goos, goarch); err != nil {
			return false, "BLOCKED: " + err.Error()
		}
		if !rustHostOverrideExplicit() {
			if err := s.checkRustLinker(goos, goarch); err != nil {
				return false, "BLOCKED: " + err.Error()
			}
		}
	case "go-lsp":
		if len(goplsManifestGoMod) == 0 || len(goplsManifestGoSum) == 0 {
			return false, "BLOCKED: reviewed gopls provisioning module is missing"
		}
		if _, err := goSDKArchivePin(goos, goarch); err != nil {
			return false, "BLOCKED: " + err.Error()
		}
	case "go-sdk":
		if _, err := goSDKArchivePin(goos, goarch); err != nil {
			return false, "BLOCKED: " + err.Error()
		}
	case "rust-sdk":
		if _, _, err := rustSDKAssetsFor(goos, goarch); err != nil {
			return false, "BLOCKED: " + err.Error()
		}
		if err := s.checkRustLinker(goos, goarch); err != nil {
			return false, "BLOCKED: " + err.Error()
		}
	case "ts-lsp":
		if len(tsLSPPackageJSON) == 0 || len(tsLSPPackageLock) == 0 {
			return false, "BLOCKED: reviewed TypeScript LSP lock manifest is missing"
		}
	case "video":
		if _, err := chromeHeadlessShellPin(goos, goarch); err != nil {
			return false, "BLOCKED: " + err.Error()
		}
		if _, err := videoCompositorPackage(goos, goarch); err != nil {
			return false, "BLOCKED: " + err.Error()
		}
		if len(videoPackageJSON) == 0 || len(videoPackageLock) == 0 {
			return false, "BLOCKED: reviewed video dependency lock manifest is missing"
		}

	}
	return true, ""
}

func (s *ToolchainStore) onDiskHealthy(stack string, st toolchainState) bool {
	return s.onDiskHealthyInDir(stack, st, s.stackDir(stack))
}

func (s *ToolchainStore) stateMetadataHealthy(st toolchainState) (string, string, bool) {
	if st.Installed == "" || !st.Verified || st.ProbeVersion == "" || st.ProbeVersion != st.Installed {
		return "", "", false
	}
	goos, goarch := s.currentPlatform()
	if st.PlatformOS != "" && st.PlatformOS != goos {
		return "", "", false
	}
	if st.PlatformArch != "" && st.PlatformArch != goarch {
		return "", "", false
	}
	return goos, goarch, true
}

// onDiskHealthyInDir applies the bounded per-stack integrity checks to a specific candidate
// directory (active target or retained backup) without executing probes or fetching network.
// Managed SDK/LSP stacks include full persisted SHA-256 verification; use this expensive path
// for install/repair/recheck, runtime readiness and rollback/recovery, not fast inventory.
func (s *ToolchainStore) onDiskHealthyInDir(stack string, st toolchainState, dir string) bool {
	goos, goarch, ok := s.stateMetadataHealthy(st)
	if !ok {
		return false
	}
	switch stack {
	case "nodejs":
		return hasAllNodeCoreBinaries(dir)
	case "video":
		if _, err := os.Stat(nodeStackBinary(s.stackDir("nodejs"))); err != nil {
			return false
		}
		if !nodeToolOnDisk(dir, "remotion") {
			return false
		}
		for _, rel := range []string{
			filepath.Join("node_modules", "playwright-core", "package.json"),
			filepath.Join("node_modules", "remotion", "package.json"),
			filepath.Join("node_modules", "@remotion", "renderer", "package.json"),
			filepath.Join(".revision.json"),
		} {
			if _, err := os.Stat(filepath.Join(dir, rel)); err != nil {
				return false
			}
		}
		if pkgVer := readPackageVersion(filepath.Join(dir, "node_modules", "remotion", "package.json")); pkgVer != st.Installed {
			return false
		}
		paths, err := videoExecutablePaths(dir, goos, goarch)
		if err != nil {
			return false
		}
		for _, p := range []string{paths.Browser, paths.FFmpeg, paths.FFprobe} {
			if info, err := os.Stat(p); err != nil || info.IsDir() {
				return false
			}
		}
		return true
	case "ts-lsp":
		for _, rel := range []string{
			filepath.Join("node_modules", "typescript-language-server", "lib", "cli.mjs"),
			filepath.Join("node_modules", "typescript", "package.json"),
		} {
			if info, err := os.Stat(filepath.Join(dir, rel)); err != nil || info.IsDir() {
				return false
			}
		}
		return readPackageVersion(filepath.Join(dir, "node_modules", "typescript-language-server", "package.json")) == pinnedTSLSPVersion &&
			readPackageVersion(filepath.Join(dir, "node_modules", "typescript", "package.json")) == pinnedTSVersion
	case "go-lsp":
		info, err := os.Stat(filepath.Join(dir, "bin", goplsBinaryFileName()))
		return err == nil && !info.IsDir() && verifyStackComponentsForPlatform(stack, dir, st.Components, goos, goarch) == nil
	case "rust-lsp":
		info, err := os.Stat(filepath.Join(dir, "bin", rustAnalyzerBinaryName()))
		return err == nil && !info.IsDir() && verifyStackComponentsForPlatform(stack, dir, st.Components, goos, goarch) == nil
	case "go-sdk":
		return hasGoSDKLayout(dir, goos, goarch) && verifyStackComponentsForPlatform(stack, dir, st.Components, goos, goarch) == nil
	case "rust-sdk":
		return hasRustSDKLayout(dir, goos, goarch) && verifyStackComponentsForPlatform(stack, dir, st.Components, goos, goarch) == nil
	}
	return false
}

// onDiskPresentInDir is the fast metadata-only inventory check: persisted state,
// platform match, required regular non-symlink file presence, and component manifest
// shape. It never reads/hashes SDK binaries, libraries, or executes probes.
func (s *ToolchainStore) onDiskPresentInDir(stack string, st toolchainState, dir string) bool {
	goos, goarch, ok := s.stateMetadataHealthy(st)
	if !ok {
		return false
	}
	switch stack {
	case "nodejs", "video", "ts-lsp":
		return s.onDiskHealthyInDir(stack, st, dir)
	case "go-lsp", "rust-lsp":
		return verifyStackComponentsPresenceForPlatform(stack, dir, st.Components, goos, goarch) == nil
	case "go-sdk":
		return hasGoSDKLayout(dir, goos, goarch) && verifyStackComponentsPresenceForPlatform(stack, dir, st.Components, goos, goarch) == nil
	case "rust-sdk":
		return hasRustSDKLayout(dir, goos, goarch) && verifyStackComponentsPresenceForPlatform(stack, dir, st.Components, goos, goarch) == nil
	}
	return false
}

func readPackageVersion(pkgPath string) string {
	b, err := os.ReadFile(pkgPath)
	if err != nil {
		return ""
	}
	var pkg struct {
		Version string `json:"version"`
	}
	if json.Unmarshal(b, &pkg) != nil {
		return ""
	}
	return strings.TrimSpace(pkg.Version)
}

func compareNumericSemver(a, b string) (int, bool) {
	parse := func(v string) ([]int, bool) {
		v = strings.TrimPrefix(strings.TrimSpace(v), "v")
		// Only plain numeric dotted versions are compared here; Rust Analyzer is normalized separately.
		parts := strings.Split(v, ".")
		if len(parts) < 2 || len(parts) > 3 {
			return nil, false
		}
		out := make([]int, 0, 3)
		for _, p := range parts {
			n := 0
			if p == "" {
				return nil, false
			}
			for i := 0; i < len(p); i++ {
				if p[i] < '0' || p[i] > '9' {
					return nil, false
				}
				n = n*10 + int(p[i]-'0')
			}
			out = append(out, n)
		}
		for len(out) < 3 {
			out = append(out, 0)
		}
		return out, true
	}
	x, okA := parse(a)
	y, okB := parse(b)
	if !okA || !okB {
		return 0, false
	}
	for i := 0; i < 3; i++ {
		if x[i] < y[i] {
			return -1, true
		}
		if x[i] > y[i] {
			return 1, true
		}
	}
	return 0, true
}

func (s *ToolchainStore) itemFor(stack string, spec ToolchainSpec, st toolchainState, states map[string]toolchainState) toolchain.Item {
	goos, goarch := s.currentPlatform()
	supported, note := s.capabilityFor(stack, goos, goarch)
	item := toolchain.Item{
		Stack:             stack,
		Name:              spec.Name,
		Group:             spec.Group,
		Bundled:           spec.Version,
		TargetVersion:     spec.Version,
		Source:            spec.Source,
		ReleaseTag:        spec.ReleaseTag,
		Tools:             append([]string(nil), spec.Tools...),
		Supported:         supported,
		CompatibilityNote: note,
		PlatformOS:        goos,
		PlatformArch:      goarch,
		State:             "not_installed",
		Installable:       supported,
		Repairable:        false,
	}
	if supported && note != "" {
		// CompatibilityNote should remain empty for clean supported rows.
		item.CompatibilityNote = ""
	}
	s.attachPrerequisites(&item, stack, states)
	s.markHostOverridePrerequisite(&item, stack, states)
	if st.Installed == "" {
		item.BlockedReason = note
		if !supported {
			item.State = "blocked"
			item.Installable = false
			item.Repairable = false
			item.ErrorCode = capabilityErrorCode(note)
		}
		return item
	}
	if len(item.Prerequisites) > 0 {
		allReady := true
		for _, prerequisite := range item.Prerequisites {
			if !prerequisite.Ready {
				allReady = false
				break
			}
		}
		if !allReady {
			item.Installed = st.Installed
			item.InstalledVersion = st.Installed
			item.Profiles = append([]string(nil), st.Profiles...)
			item.HealthCheckedAt = st.HealthCheckedAt
			item.Supported = false
			item.State = "blocked"
			item.Healthy = false
			item.Installable = false
			item.Updatable = false
			item.Repairable = false
			item.BlockedReason = s.missingPrerequisiteReason(stack)
			item.ErrorCode = dependency.CodeMissingPrerequisite
			return item
		}
	}
	disk := s.onDiskPresentInDir(stack, st, s.stackDir(stack))
	if !disk {
		item.Installed = st.Installed
		item.InstalledVersion = st.Installed
		item.Profiles = append([]string(nil), st.Profiles...)
		item.HealthCheckedAt = st.HealthCheckedAt
		item.HealthEvidence = "metadata_presence_failed"
		item.State = "unhealthy"
		item.Healthy = false
		item.Installable = false
		item.Updatable = false
		item.Repairable = true
		item.BlockedReason = "Installed toolchain is missing, incomplete, or unverified. Run Repair to verify the staged revision."
		item.ErrorCode = dependency.CodeHealthCheckFailed
		if !supported {
			item.State = "blocked"
			item.Repairable = false
			item.BlockedReason = note
			item.ErrorCode = capabilityErrorCode(note)
		}
		return item
	}
	item.Installed = st.Installed
	item.InstalledVersion = st.Installed
	item.Profiles = append([]string(nil), st.Profiles...)
	item.Healthy = true
	item.HealthCheckedAt = st.HealthCheckedAt
	item.HealthEvidence = "last_verified_metadata"
	item.SDKStack = st.SDKStack
	item.SDKVersion = st.SDKVersion
	item.SDKRevision = st.SDKRevision
	if !s.sdkCompatible(stack, st, states, &item) {
		item.Healthy = false
		item.State = "unhealthy"
		item.Installable = false
		item.Updatable = false
		item.Repairable = supported
		if item.BlockedReason == "" {
			item.BlockedReason = "Managed SDK changed after this LSP was verified. Run Repair to revalidate and reinstall a compatible pair."
		}
		item.ErrorCode = dependency.CodeHealthCheckFailed
		return item
	}
	cmp, comparable := compareNumericSemver(st.Installed, spec.Version)
	if !comparable {
		item.State = "unhealthy"
		item.Healthy = false
		item.Repairable = true
		item.BlockedReason = "Installed version cannot be compared with the reviewed target; run Repair instead of downgrading."
		item.ErrorCode = dependency.CodeHealthCheckFailed
		return item
	}
	if !supported {
		item.State = "blocked"
		item.Updatable = false
		item.Installable = false
		item.BlockedReason = note
		item.ErrorCode = capabilityErrorCode(note)
		if cmp != 0 {
			item.CompatibilityNote = "Update blocked: " + note
		}
		return item
	}
	switch {
	case cmp == 0:
		item.State = "ready"
	case cmp < 0:
		item.State = "update_available"
		item.Updatable = true
	default:
		item.State = "ready"
		item.BlockedReason = "Installed version is newer than the reviewed catalog target; no downgrade is offered."
	}
	item.Installable = false
	item.Repairable = true
	return item
}

func capabilityErrorCode(note string) string {
	lower := strings.ToLower(note)
	switch {
	case strings.Contains(lower, "trust pin") || strings.Contains(lower, "sha-256 pin missing"):
		return dependency.CodeTrustPinMissing
	case strings.Contains(lower, "prerequisite"):
		return dependency.CodeMissingPrerequisite
	case strings.Contains(lower, "unsupported") || strings.Contains(lower, "current platform") || strings.Contains(lower, "require linux or macos"):
		return dependency.CodeUnsupportedPlatform
	default:
		return dependency.CodeFailed
	}
}

// List returns the reviewed catalog with fast, cached local health metadata (no binary execution or network fetch).
func (s *ToolchainStore) List() ([]toolchain.Item, error) {
	s.mu.Lock()
	m, err := s.load()
	s.mu.Unlock()
	if err != nil {
		return nil, err
	}
	items := make([]toolchain.Item, 0, len(s.catalog))
	for stack, spec := range s.catalog {
		items = append(items, s.itemFor(stack, spec, m[stack], m))
	}
	sortItems(items)
	return items, nil
}

func sortItems(items []toolchain.Item) {
	for i := 1; i < len(items); i++ {
		for j := i; j > 0 && items[j-1].Stack > items[j].Stack; j-- {
			items[j-1], items[j] = items[j], items[j-1]
		}
	}
}

// Recheck performs an explicit bounded health re-probe of installed toolchains and updates cached metadata.
func (s *ToolchainStore) Recheck(ctx context.Context) ([]toolchain.Item, error) {
	for _, stack := range []string{"nodejs", "video", "go-sdk", "rust-sdk", "ts-lsp", "rust-lsp", "go-lsp"} {
		sl := s.stackLock(stack)
		sl.Lock()
		s.mu.Lock()
		m, err := s.load()
		s.mu.Unlock()
		if err != nil {
			sl.Unlock()
			return nil, err
		}
		st := m[stack]
		if st.Installed != "" {
			verified := s.onDiskHealthy(stack, st)
			if verified {
				if err := s.verifyInstalledStack(ctx, stack, st.Installed, st); err != nil {
					verified = false
				}
			}
			if verified {
				st.Verified = true
				st.HealthCheckedAt = time.Now().UTC().Format(time.RFC3339)
				m[stack] = st
				_ = s.save(m)
			} else if st.Verified {
				st.Verified = false
				m[stack] = st
				_ = s.save(m)
			}
		}
		sl.Unlock()
	}
	return s.List()
}

func (s *ToolchainStore) verifyInstalledStack(ctx context.Context, stack, expected string, st toolchainState) error {
	goos, goarch := s.currentPlatform()
	if isManagedTrustStack(stack) {
		if err := verifyStackComponentsForPlatform(stack, s.stackDir(stack), st.Components, goos, goarch); err != nil {
			return err
		}
	}
	if stack == "go-lsp" || stack == "rust-lsp" {
		if _, err := s.verifyLSPBinding(ctx, stack, st); err != nil {
			return err
		}
	}
	switch stack {
	case "nodejs":
		if !hasAllNodeCoreBinaries(s.stackDir("nodejs")) {
			return fmt.Errorf("%w: node binaries missing", ErrToolchainVerify)
		}
		return verifyNodeJSStaging(ctx, s.stackDir("nodejs"), expected)
	case "ts-lsp":
		return verifyTypeScriptLSP(ctx, s.stackDir("ts-lsp"), s.stackDir("nodejs"), expected)
	case "rust-lsp":
		return s.verifyRustAnalyzer(ctx, s.stackDir("rust-lsp"), expected)
	case "go-lsp":
		return s.verifyGopls(ctx, s.stackDir("go-lsp"), expected)
	case "go-sdk":
		goos, goarch := s.currentPlatform()
		return s.verifyGoSDK(ctx, s.stackDir("go-sdk"), expected, goos, goarch)
	case "rust-sdk":
		goos, goarch := s.currentPlatform()
		target, ok := rustSDKTargets[goos+"/"+goarch]
		if !ok {
			return fmt.Errorf("%w: unsupported Rust SDK platform %s/%s", ErrToolchainVerify, goos, goarch)
		}
		return s.verifyRustSDK(ctx, s.stackDir("rust-sdk"), expected, target, goos, goarch)
	case "video":
		return verifyVideoHealth(ctx, s.stackDir("video"), s.stackDir("nodejs"), expected)
	default:
		return nil
	}
}

func (s *ToolchainStore) installedVersionOnDisk(stack string, st toolchainState) string {
	if stack == "video" && st.Installed != "" && s.onDiskHealthy(stack, st) {
		return readPackageVersion(filepath.Join(s.stackDir("video"), "node_modules", "remotion", "package.json"))
	}
	if st.Installed != "" && st.Verified && s.runtimeReadyForState(stack, st) {
		return st.ProbeVersion
	}
	return ""
}

func (s *ToolchainStore) runtimeReadyInState(stack string, st toolchainState, states map[string]toolchainState) bool {
	if !s.onDiskHealthy(stack, st) {
		return false
	}
	if stack != "go-lsp" && stack != "rust-lsp" {
		return true
	}
	if ok, _ := s.lspPairingCompatibleMetadata(stack, st, states); !ok {
		return false
	}
	if st.SDKStack == "go-sdk" || st.SDKStack == "rust-sdk" {
		sdkSt, ok := states[st.SDKStack]
		if !ok || !s.onDiskHealthy(st.SDKStack, sdkSt) {
			return false
		}
	}
	return true
}

func (s *ToolchainStore) runtimeReadyForState(stack string, st toolchainState) bool {
	if stack != "go-lsp" && stack != "rust-lsp" {
		return s.onDiskHealthy(stack, st)
	}
	m, err := s.load()
	if err != nil {
		return false
	}
	return s.runtimeReadyInState(stack, st, m)
}

func (s *ToolchainStore) isInstalledOnDisk(stack string, st toolchainState) bool {
	return s.runtimeReadyForState(stack, st)
}
