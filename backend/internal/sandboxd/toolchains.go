package sandboxd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/dependency"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

var (
	ErrUnknownToolchain      = errors.New("no toolchain exists for this stack")
	ErrToolchainNotInstalled = errors.New("the toolchain is not installed")
)

const nodeJSVersion = toolchain.NodeJSVersion

// ToolchainSpec describes one reviewed entry in the deterministic provisioning catalog.
type ToolchainSpec struct {
	Stack      string
	Name       string
	Group      string
	Version    string
	ReleaseTag string
	Source     string
	Tools      []string
}

var toolchainCatalog = map[string]ToolchainSpec{
	"nodejs": {
		Stack:   "nodejs",
		Name:    "Node.js 26 (TypeScript)",
		Group:   "node",
		Version: nodeJSVersion,
		Source:  "nodejs.org release archive + reviewed npm profile lock",
		Tools:   []string{"node", "npm", "biome", "tsc", "vitest"},
	},
	"video": {
		Stack:   "video",
		Name:    "Remotion & Chromium Video Renderer",
		Group:   "video",
		Version: pinnedVideoVersion,
		Source:  "npm registry reviewed lock + Chrome for Testing pin",
		Tools:   []string{"remotion", "chrome-headless-shell", "playwright-core", "ffmpeg", "ffprobe"},
	},
	"ts-lsp": {
		Stack:   "ts-lsp",
		Name:    "TypeScript Language Server",
		Group:   "node",
		Version: pinnedTSLSPVersion,
		Source:  "npm registry reviewed lock (typescript-language-server + typescript)",
		Tools:   []string{"typescript-language-server", "typescript"},
	},
	"rust-lsp": {
		Stack:      "rust-lsp",
		Name:       "Rust Analyzer (LSP)",
		Group:      "rust",
		Version:    rustAnalyzerVersion,
		ReleaseTag: rustAnalyzerReleaseTag,
		Source:     "GitHub release " + rustAnalyzerReleaseTag + " with reviewed SHA-256 pin",
		Tools:      []string{"rust-analyzer"},
	},
	"go-lsp": {
		Stack:   "go-lsp",
		Name:    "Go Language Server (gopls)",
		Group:   "go",
		Version: pinnedGoplsVersion,
		Source:  "Go module proxy + checksum database, reviewed offline build using managed Go SDK",
		Tools:   []string{"gopls"},
	},
	"go-sdk": {
		Stack:   "go-sdk",
		Name:    "Go SDK (compiler, gofmt, stdlib, GOROOT)",
		Group:   "go",
		Version: pinnedGoSDKVersion,
		Source:  "go.dev official archive + reviewed SHA-256 pin",
		Tools:   []string{"go", "gofmt", "stdlib", "GOROOT"},
	},
	"rust-sdk": {
		Stack:      "rust-sdk",
		Name:       "Rust SDK (rustc, cargo, stdlib, rust-src, rustfmt, clippy)",
		Group:      "rust",
		Version:    pinnedRustSDKVersion,
		ReleaseTag: rustSDKDistDate,
		Source:     "static.rust-lang.org official distribution + reviewed SHA-256 pins",
		Tools:      []string{"rustc", "cargo", "rust-std", "rust-src", "rustfmt", "clippy"},
	},
}

type toolchainState struct {
	Installed       string            `json:"installed,omitempty"`
	Components      map[string]string `json:"components,omitempty"`
	SDKStack        string            `json:"sdkStack,omitempty"`
	SDKVersion      string            `json:"sdkVersion,omitempty"`
	SDKRevision     string            `json:"sdkRevision,omitempty"`
	SDKIdentity     string            `json:"sdkIdentity,omitempty"`
	SDKHostPath     string            `json:"sdkHostPath,omitempty"`
	SDKHostRoot     string            `json:"sdkHostRoot,omitempty"`
	SDKHostCargo    string            `json:"sdkHostCargo,omitempty"`
	Profiles        []string          `json:"profiles,omitempty"`
	Revision        string            `json:"revision,omitempty"`
	Verified        bool              `json:"verified,omitempty"`
	ProbeVersion    string            `json:"probeVersion,omitempty"`
	HealthCheckedAt string            `json:"healthCheckedAt,omitempty"`
	ReleaseTag      string            `json:"releaseTag,omitempty"`
	PlatformOS      string            `json:"platformOs,omitempty"`
	PlatformArch    string            `json:"platformArch,omitempty"`
}

type nodeRevisionMeta struct {
	Version         string   `json:"version"`
	Profiles        []string `json:"profiles,omitempty"`
	Revision        string   `json:"revision"`
	Verified        bool     `json:"verified,omitempty"`
	ProbeVersion    string   `json:"probeVersion,omitempty"`
	HealthCheckedAt string   `json:"healthCheckedAt,omitempty"`
}

// ToolchainStore manages on-demand language toolchains installed into /state/toolchains/<stack>.
type ToolchainStore struct {
	mu                     sync.Mutex
	sdkDepMu               sync.Mutex
	stackLocks             map[string]*sync.Mutex
	dir                    string
	catalog                map[string]ToolchainSpec
	installFunc            func(ctx context.Context, stack string) error
	lookupFunc             func(ctx context.Context, stack string) (string, error)
	currentPlatformFunc    func() (string, string)
	freeDiskSpaceFunc      func(path string) (uint64, error)
	minRequiredFreeBytes   uint64
	maxTarballBytes        int64
	maxExtractedBytes      int64
	httpClient             *http.Client
	verifyStagingFunc      func(ctx context.Context, stack, stagingDir string) error
	rustLinkerFunc         func(goos, goarch string) (string, error)
	rustLinkerInfoFunc     func(goos, goarch string) (RustLinkerInfo, error)
	sdkProbeIsolationFunc  func(ctx context.Context, key, workDir string, cmd *exec.Cmd, opts SandboxOptions) (func(), error)
	stageLSPFunc           func(ctx context.Context, stack, targetVer string) (stagingDir, revID string, err error)
	sdkRevalidateFunc      func(ctx context.Context, sdkStack, sdkDir, depStack, depVersion string) error
	approvedInstallScripts map[string]bool
	lockfileLookupFunc     func(profiles []string) ([]byte, error)
	afterSymlinkSwitchHook func() error
	saveStateFunc          func(m map[string]toolchainState) error
	symlinkFunc            func(oldname, newname string) error
	renameFunc             func(oldpath, newpath string) error
	writeRevisionMetaFunc  func(dir, version string, profiles []string, revision string, verified bool, probeVersion, checkedAt string) error
}

// NewToolchainStore creates a toolchain state store under stateDir and reconciles any
// interrupted activation state on startup (MA-14).
func NewToolchainStore(stateDir string) (*ToolchainStore, error) {
	if err := os.MkdirAll(filepath.Join(stateDir, "toolchains"), 0o755); err != nil {
		return nil, err
	}
	s := &ToolchainStore{
		dir:        stateDir,
		catalog:    toolchainCatalog,
		stackLocks: map[string]*sync.Mutex{},
	}
	s.reconcileState()
	return s, nil
}

func (s *ToolchainStore) stackLock(stack string) *sync.Mutex {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stackLocks == nil {
		s.stackLocks = map[string]*sync.Mutex{}
	}
	lk, ok := s.stackLocks[stack]
	if !ok {
		lk = &sync.Mutex{}
		s.stackLocks[stack] = lk
	}
	return lk
}

func (s *ToolchainStore) currentPlatform() (string, string) {
	if s.currentPlatformFunc != nil {
		return s.currentPlatformFunc()
	}
	return runtime.GOOS, runtime.GOARCH
}

// platformSupportFor evaluates whether a managed toolchain is supported on goos/goarch (MA-22).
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
		return nil, fmt.Errorf("%w: toolchain state file damaged: %v", ErrToolchainStateRead, err)
	}
	return m, nil
}

func (s *ToolchainStore) save(m map[string]toolchainState) error {
	if s.saveStateFunc != nil {
		if err := s.saveStateFunc(m); err != nil {
			return fmt.Errorf("%w: %v", ErrToolchainStateWrite, err)
		}
		return nil
	}
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return fmt.Errorf("%w: %v", ErrToolchainStateWrite, err)
	}
	tmp := s.statePath() + ".tmp-" + randHex(6)
	// 0640 so the isolated runner (GID 65532, :ro mount, no DAC_OVERRIDE) can read non-secret toolchain versions.
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o640)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrToolchainStateWrite, err)
	}
	if _, err := f.Write(b); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return fmt.Errorf("%w: %v", ErrToolchainStateWrite, err)
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return fmt.Errorf("%w: %v", ErrToolchainStateWrite, err)
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("%w: %v", ErrToolchainStateWrite, err)
	}
	if err := os.Rename(tmp, s.statePath()); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("%w: %v", ErrToolchainStateWrite, err)
	}
	if err := syncDir(filepath.Dir(s.statePath())); err != nil {
		return fmt.Errorf("%w: %w", ErrToolchainStateWrite, errors.Join(errStateCommitUncertain, err))
	}
	return nil
}

func (s *ToolchainStore) nodeRevisionsDir() string {
	return filepath.Join(s.dir, "toolchains", "nodejs-revisions")
}

// reconcileState reconciles interrupted activations or metadata mismatches between the active
// symlink target and toolchains.json, and cleans orphaned temporary directories on startup (MA-14).
func (s *ToolchainStore) reconcileState() {
	toolchainsRoot := filepath.Join(s.dir, "toolchains")
	if entries, err := os.ReadDir(toolchainsRoot); err == nil {
		for _, e := range entries {
			name := e.Name()
			if strings.HasPrefix(name, ".staging-") || strings.HasPrefix(name, ".tmp-") {
				_ = os.RemoveAll(filepath.Join(toolchainsRoot, name))
			}
		}
	}
	if entries, err := os.ReadDir(s.dir); err == nil {
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), "toolchains.json.tmp") {
				_ = os.Remove(filepath.Join(s.dir, e.Name()))
			}
		}
	}

	m, err := s.load()
	if err != nil {
		return
	}
	if s.reconcileStackBackups(m) {
		_ = s.save(m)
	}
	activeLink := s.stackDir("nodejs")
	linfo, lerr := os.Lstat(activeLink)
	if lerr != nil {
		if errors.Is(lerr, os.ErrNotExist) && s.recoverMissingNodeActiveLink(m, activeLink) {
			linfo, lerr = os.Lstat(activeLink)
		}
		if lerr != nil {
			if m["nodejs"].Installed != "" {
				delete(m, "nodejs")
				_ = s.save(m)
			}
			return
		}
	}

	var activeRevID string
	if linfo.Mode()&os.ModeSymlink != 0 {
		if target, rerr := os.Readlink(activeLink); rerr == nil {
			cleanTarget := filepath.Clean(target)
			if strings.HasPrefix(cleanTarget, "nodejs-revisions"+string(os.PathSeparator)) {
				activeRevID = filepath.Base(cleanTarget)
			}
		}
	}

	if !hasAllNodeCoreBinaries(activeLink) {
		if linfo.Mode()&os.ModeSymlink != 0 {
			_ = os.Remove(activeLink)
		}
		if m["nodejs"].Installed != "" {
			delete(m, "nodejs")
			_ = s.save(m)
		}
		return
	}

	cur := m["nodejs"]
	// Committed state is authoritative. If a crash changed the symlink before toolchains.json
	// was committed, restore the last healthy committed revision instead of adopting uncommitted work.
	if cur.Revision != "" && activeRevID != "" && activeRevID != cur.Revision {
		committedDir := filepath.Join(s.nodeRevisionsDir(), cur.Revision)
		if hasAllNodeCoreBinaries(committedDir) {
			if restoreErr := s.restoreNodeActiveLink(cur.Revision); restoreErr != nil {
				// Preserve both revisions and the uncommitted active link so a later restart can retry restoration.
				return
			}
			activeRevID = cur.Revision
		} else {
			_ = os.Remove(activeLink)
			delete(m, "nodejs")
			_ = s.save(m)
			return
		}
	}
	if cur.Revision == "" && cur.Installed == "" && activeRevID != "" {
		// Fresh activation never committed state: do not trust an unrecorded revision.
		_ = os.Remove(activeLink)
		_ = os.RemoveAll(filepath.Join(s.nodeRevisionsDir(), activeRevID))
		return
	}
	if metaBytes, merr := os.ReadFile(filepath.Join(activeLink, ".revision.json")); merr == nil {
		var meta nodeRevisionMeta
		if json.Unmarshal(metaBytes, &meta) == nil && meta.Version != "" {
			normProfiles, _ := toolchain.NormalizeProfiles(meta.Profiles)
			if cur.Revision == "" || cur.Revision == meta.Revision {
				next := cur
				if next.Revision == "" {
					// Legacy plain-directory migration keeps the existing version metadata if present.
					next.Installed = meta.Version
					next.Profiles = normProfiles
					next.Revision = meta.Revision
				}
				if meta.Verified {
					next.Verified = true
					next.ProbeVersion = meta.ProbeVersion
					next.HealthCheckedAt = meta.HealthCheckedAt
				}
				if next.Installed != cur.Installed || !stringSlicesEqual(next.Profiles, cur.Profiles) || next.Revision != cur.Revision || next.Verified != cur.Verified {
					m["nodejs"] = next
					_ = s.save(m)
				}
			}
			if activeRevID == "" {
				activeRevID = meta.Revision
			}
		}
	}
	if activeRevID != "" {
		s.cleanupSupersededNodeRevisions(activeRevID)
	}
}

// recoverMissingNodeActiveLink attempts to restore a missing active nodejs path from
// nodejs-revisions/ after an interrupted activation or legacy directory relocation (MA-14).
func (s *ToolchainStore) recoverMissingNodeActiveLink(m map[string]toolchainState, activeLink string) bool {
	revRoot := s.nodeRevisionsDir()
	// (a) Prefer the revision recorded in toolchains.json if it is intact on disk.
	if rev := m["nodejs"].Revision; rev != "" {
		revDir := filepath.Join(revRoot, rev)
		if hasAllNodeCoreBinaries(revDir) {
			if err := platformSymlink(filepath.Join("nodejs-revisions", rev), activeLink); err == nil {
				return true
			}
		}
	}

	entries, err := os.ReadDir(revRoot)
	if err != nil {
		return false
	}

	// (b.1) Prefer restoring a relocated legacy-* plain directory back to activeLink.
	for _, e := range entries {
		if !e.IsDir() || !strings.HasPrefix(e.Name(), "legacy-") {
			continue
		}
		legacyPath := filepath.Join(revRoot, e.Name())
		if !hasAllNodeCoreBinaries(legacyPath) {
			continue
		}
		if err := os.Rename(legacyPath, activeLink); err == nil {
			s.cleanupSupersededNodeRevisions("")
			return true
		}
	}

	// (b.2) Otherwise, pick the newest valid revision directory in nodejs-revisions/.
	var candidates []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if hasAllNodeCoreBinaries(filepath.Join(revRoot, e.Name())) {
			candidates = append(candidates, e.Name())
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(candidates)))
	for _, name := range candidates {
		if err := platformSymlink(filepath.Join("nodejs-revisions", name), activeLink); err == nil {
			return true
		}
	}
	return false
}

func (s *ToolchainStore) cleanupSupersededNodeRevisions(activeRevID string) {
	revRoot := s.nodeRevisionsDir()
	entries, err := os.ReadDir(revRoot)
	if err != nil {
		return
	}
	// Confirm state and activation (toolchains root + revisions directory) durability before
	// retiring superseded Node.js revisions, including during startup reconciliation.
	if err := syncDurabilityDirs(s.dir, filepath.Join(s.dir, "toolchains"), revRoot); err != nil {
		slog.Warn("retaining superseded Node.js revisions until directory durability sync succeeds",
			"activeRevision", activeRevID, "err", err)
		return
	}
	removed := false
	for _, e := range entries {
		if e.Name() == activeRevID {
			continue
		}
		if err := removeAllForce(filepath.Join(revRoot, e.Name())); err != nil {
			slog.Warn("failed to retire superseded Node.js revision", "revision", e.Name(), "err", err)
			continue
		}
		removed = true
	}
	if removed {
		if err := syncDir(revRoot); err != nil {
			slog.Warn("Node.js revisions retired but revisions directory sync failed", "err", err)
		}
	}
}

// verifyOptions are the verification options the installed toolchains allow: the browser check runs only when the
// Chromium (video) toolchain is installed.
func (s *ToolchainStore) verifyOptions(stack string, routes []string) VerifyOptions {
	opts := VerifyOptions{Routes: routes, Stack: stack}
	if s != nil && s.IsInstalled("video") {
		opts.BrowserToolchainDir = s.stackDir("video")
	}
	return opts
}

// IsInstalled reports whether the given toolchain stack is currently installed on disk.
func (s *ToolchainStore) IsInstalled(stack string) bool {
	s.mu.Lock()
	m, err := s.load()
	s.mu.Unlock()
	if err != nil {
		return false
	}
	return s.isInstalledOnDisk(stack, m[stack])
}

// Install downloads and installs the requested toolchain into /state/toolchains/<stack> on demand.
// For "nodejs", Install installs core shared tools only (MA-18); use InstallWithProfiles for optional profiles.
func (s *ToolchainStore) Install(ctx context.Context, stack string) (toolchain.Item, error) {
	return s.InstallWithProfiles(ctx, stack, nil)
}

// InstallWithProfiles installs or updates the requested toolchain with reviewed profiles.
func (s *ToolchainStore) InstallWithProfiles(ctx context.Context, stack string, profiles []string) (toolchain.Item, error) {
	return s.InstallAction(ctx, stack, profiles, dependency.ActionInstall)
}

// InstallAction executes a reviewed install, update or repair action transactionally.
func (s *ToolchainStore) InstallAction(ctx context.Context, stack string, profiles []string, action dependency.Action) (toolchain.Item, error) {
	s.mu.Lock()
	spec, ok := s.catalog[stack]
	installFn := s.installFunc
	s.mu.Unlock()
	if !ok {
		return toolchain.Item{}, ErrUnknownToolchain
	}
	dependency.ReportPhase(ctx, dependency.PhasePreflight)

	var normProfiles []string
	if stack == "nodejs" {
		var err error
		normProfiles, err = toolchain.NormalizeProfiles(profiles)
		if err != nil {
			return toolchain.Item{}, err
		}
	}

	// Serialize installs per stack without blocking List() or IsInstalled() on s.mu (MA-15).
	sl := s.stackLock(stack)
	sl.Lock()
	defer sl.Unlock()
	if isSDKStack(stack) || isLSPStack(stack) {
		// Serialize SDK/LSP prerequisite resolution, activation, and dependent revalidation.
		s.sdkDepMu.Lock()
		defer s.sdkDepMu.Unlock()
	}

	s.mu.Lock()
	m, err := s.load()
	s.mu.Unlock()
	if err != nil {
		return toolchain.Item{}, err
	}

	goos, goarch := s.currentPlatform()
	if supported, note := s.capabilityFor(stack, goos, goarch); !supported {
		err := fmt.Errorf("%w: %s", ErrToolchainUnsupportedPlatform, note)
		if strings.Contains(strings.ToLower(note), "trust pin") || strings.Contains(strings.ToLower(note), "sha-256 pin") {
			err = fmt.Errorf("%w: %s", ErrTrustPinMissing, note)
		} else if strings.Contains(strings.ToLower(note), "prerequisite") || strings.Contains(strings.ToLower(note), "apt-get") {
			err = fmt.Errorf("%w: %s", ErrMissingPrerequisite, note)
		}
		return toolchain.Item{}, err
	}

	targetVer := s.resolveTargetVersion(ctx, stack, spec)
	dependency.ReportPhase(ctx, dependency.PhaseResolve)
	dependency.ReportEvent(ctx, "info", fmt.Sprintf("Resolved %s target %s", stack, targetVer))
	if err := isLSPPrerequisiteSatisfied(s, m, stack); err != nil {
		return toolchain.Item{}, err
	}
	var lspBinding lspSDKBinding
	if stack == "go-lsp" || stack == "rust-lsp" {
		binding, bErr := s.resolveLSPBinding(ctx, stack)
		if bErr != nil {
			return toolchain.Item{}, bErr
		}
		lspBinding = binding
	}
	existingState := m[stack]
	existingHealthy := s.onDiskHealthy(stack, existingState)
	existingBindingCompatible := true
	if stack == "go-lsp" || stack == "rust-lsp" {
		existingBindingCompatible = lspBinding.matches(bindingFromState(existingState))
	}
	if stack == "nodejs" && len(existingState.Profiles) > 0 {
		merged, mergeErr := toolchain.MergeProfiles(existingState.Profiles, normProfiles)
		if mergeErr != nil {
			return toolchain.Item{}, mergeErr
		}
		normProfiles = merged
	}
	repair := action == dependency.ActionRepair
	if !repair && existingHealthy && existingBindingCompatible && existingState.Installed == targetVer &&
		(stack != "nodejs" || stringSlicesEqual(existingState.Profiles, normProfiles)) {
		return s.itemFor(stack, spec, existingState, m), nil
	}

	// Keep enough information to roll back activation when metadata persistence fails.
	var activeRevID string
	var prevNodeRevID string
	var stagingForDir string
	var activation *stackActivation
	if stack == "nodejs" {
		if target, rerr := os.Readlink(s.stackDir("nodejs")); rerr == nil {
			if strings.HasPrefix(filepath.Clean(target), "nodejs-revisions"+string(os.PathSeparator)) {
				prevNodeRevID = filepath.Base(target)
			}
		}
	}

	if installFn != nil {
		if err := installFn(ctx, stack); err != nil {
			return toolchain.Item{}, err
		}
	} else {
		switch stack {
		case "nodejs":
			var installErr error
			activeRevID, installErr = s.installNodeJS(ctx, targetVer, normProfiles)
			if installErr != nil {
				return toolchain.Item{}, installErr
			}
		case "video":
			var stageErr error
			stagingForDir, activeRevID, stageErr = s.stageVideoToolchain(ctx, targetVer)
			if stageErr != nil {
				return toolchain.Item{}, stageErr
			}
		case "ts-lsp", "rust-lsp", "go-lsp":
			var stageErr error
			stagingForDir, activeRevID, stageErr = s.stageLSPToolchain(ctx, stack, targetVer)
			if stageErr != nil {
				return toolchain.Item{}, stageErr
			}
		case "go-sdk", "rust-sdk":
			var stageErr error
			stagingForDir, activeRevID, stageErr = s.stageSDK(ctx, stack, targetVer)
			if stageErr != nil {
				return toolchain.Item{}, stageErr
			}
		}
	}

	actualVer := targetVer
	if stagingForDir != "" && stack == "video" {
		if v := readPackageVersion(filepath.Join(stagingForDir, "node_modules", "remotion", "package.json")); v != "" {
			if v != targetVer {
				_ = removeAllForce(stagingForDir)
				return toolchain.Item{}, fmt.Errorf("%w: video renderer version %s does not match target %s", ErrToolchainVerify, v, targetVer)
			}
			actualVer = v
		}
	}
	var stackComponents map[string]string
	if stagingForDir != "" && isManagedTrustStack(stack) {
		components, compErr := computeComponentDigests(stack, stagingForDir, goos, goarch)
		if compErr != nil {
			_ = removeAllForce(stagingForDir)
			return toolchain.Item{}, compErr
		}
		stackComponents = components
	}
	if stagingForDir != "" {
		var actErr error
		activation, actErr = s.activateStackDir(stack, stagingForDir, activeRevID)
		if actErr != nil {
			_ = removeAllForce(stagingForDir)
			return toolchain.Item{}, actErr
		}
	}
	rollback := func() error {
		dependency.ReportPhase(ctx, dependency.PhaseRollback)
		var err error
		if activation != nil {
			err = activation.Restore()
		} else if stack == "nodejs" {
			err = s.restoreNodeActiveLink(prevNodeRevID)
		}
		if err != nil {
			dependency.ReportEvent(ctx, "error", "Rollback failed: "+err.Error())
		}
		return err
	}
	fail := func(cause error) error {
		if rbErr := rollback(); rbErr != nil {
			return dependency.New(dependency.CodeRollbackFailed, dependency.PhaseRollback,
				"Dependency activation failed and the previous healthy revision could not be restored; the healthy backup was preserved for recovery.",
				"Restart the Workspace to reconcile the preserved backup, then inspect and Retry/Repair in Workspace Settings.",
				false, errors.Join(cause, rbErr))
		}
		return cause
	}

	// SDK activation must revalidate any installed dependent LSP against the newly active SDK.
	// If revalidation fails, roll back the SDK activation so the last healthy compatible pair is preserved.
	var dependentStack string
	var dependentUpdate *toolchainState
	if dep := sdkDependentLSP(stack); dep != "" {
		if depState, ok := m[dep]; ok && depState.Installed != "" && s.onDiskHealthy(dep, depState) {
			dependency.ReportPhase(ctx, dependency.PhaseHealth)
			var vErr error
			if s.sdkRevalidateFunc != nil {
				vErr = s.sdkRevalidateFunc(ctx, stack, s.stackDir(stack), dep, depState.Installed)
			} else if stack == "go-sdk" {
				sdkDir := s.stackDir("go-sdk")
				goBin := filepath.Join(sdkDir, "bin", map[bool]string{true: "go.exe", false: "go"}[goos == "windows"])
				vErr = verifyGoplsWithGo(ctx, s.stackDir(dep), depState.Installed, goBin, sdkDir)
			} else {
				target, okTarget := rustSDKTargets[goos+"/"+goarch]
				if !okTarget {
					vErr = fmt.Errorf("unsupported platform")
				} else {
					sdkDir := s.stackDir("rust-sdk")
					suffix := ""
					if goos == "windows" {
						suffix = ".exe"
					}
					vErr = s.verifyRustAnalyzerWithConfig(ctx, s.stackDir(dep), depState.Installed, sdkDir, filepath.Join(sdkDir, "bin", "rustc"+suffix), filepath.Join(sdkDir, "bin", "cargo"+suffix), target)
				}
			}
			if vErr != nil {
				return toolchain.Item{}, fail(fmt.Errorf("%w: dependent %s failed validation with %s %s; previous compatible pair restored: %v", ErrToolchainVerify, dep, stack, actualVer, vErr))
			}
			updated := depState
			managedLSPBinding(stack, actualVer, activeRevID).applyTo(&updated)
			updated.HealthCheckedAt = time.Now().UTC().Format(time.RFC3339)
			dependentUpdate = &updated
			dependentStack = dep
		}
	}

	if s.afterSymlinkSwitchHook != nil {
		if err := s.afterSymlinkSwitchHook(); err != nil {
			return toolchain.Item{}, fail(err)
		}
	}

	now := time.Now().UTC().Format(time.RFC3339)
	dependency.ReportPhase(ctx, dependency.PhasePersist)
	s.mu.Lock()
	m, err = s.load()
	if err != nil {
		s.mu.Unlock()
		return toolchain.Item{}, fail(err)
	}
	newState := toolchainState{
		Installed:       actualVer,
		Components:      stackComponents,
		Profiles:        normProfiles,
		Revision:        activeRevID,
		Verified:        true,
		ProbeVersion:    actualVer,
		HealthCheckedAt: now,
		ReleaseTag:      spec.ReleaseTag,
		PlatformOS:      goos,
		PlatformArch:    goarch,
	}
	if stack == "go-lsp" || stack == "rust-lsp" {
		lspBinding.applyTo(&newState)
	}
	m[stack] = newState
	if dependentUpdate != nil {
		m[dependentStack] = *dependentUpdate
	}
	saveErr := s.save(m)
	item := toolchain.Item{}
	if saveErr == nil {
		item = s.itemFor(stack, spec, m[stack], m)
	}
	s.mu.Unlock()
	if saveErr != nil {
		if errors.Is(saveErr, errStateCommitUncertain) {
			dependency.ReportEvent(ctx, "error", "Toolchain state metadata was renamed but commit durability could not be confirmed; the previous healthy revision backup was retained for startup reconciliation.")
			return toolchain.Item{}, saveErr
		}
		return toolchain.Item{}, fail(saveErr)
	}
	if activation != nil {
		if finErr := activation.Finalize(); finErr != nil {
			dependency.ReportEvent(ctx, "warn", "Committed activation retained a superseded backup for startup reconciliation: "+finErr.Error())
		}
	}
	if stack == "nodejs" && activeRevID != "" {
		s.cleanupSupersededNodeRevisions(activeRevID)
	}
	dependency.ReportPhase(ctx, dependency.PhaseComplete)
	return item, nil
}
