package sandboxd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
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
	"video": {
		Stack:   "video",
		Name:    "Remotion & Chromium Video Renderer",
		Version: "4.0",
		Tools:   []string{"remotion", "chromium", "ffmpeg", "playwright"},
	},
	"ts-lsp": {
		Stack:   "ts-lsp",
		Name:    "TypeScript Language Server",
		Version: "latest",
		Tools:   []string{"typescript-language-server", "tsc"},
	},
	"rust-lsp": {
		Stack:   "rust-lsp",
		Name:    "Rust Analyzer (LSP)",
		Version: "latest",
		Tools:   []string{"rust-analyzer"},
	},
	"go-lsp": {
		Stack:   "go-lsp",
		Name:    "Go Language Server (gopls)",
		Version: "latest",
		Tools:   []string{"gopls"},
	},
}

type toolchainState struct {
	Installed string   `json:"installed,omitempty"`
	Profiles  []string `json:"profiles,omitempty"`
	Revision  string   `json:"revision,omitempty"`
}

type nodeRevisionMeta struct {
	Version  string   `json:"version"`
	Profiles []string `json:"profiles,omitempty"`
	Revision string   `json:"revision"`
}

type cachedVersion struct {
	version   string
	fetchedAt time.Time
}

const latestCacheTTL = 2 * time.Minute

// ToolchainStore manages on-demand language toolchains installed into /state/toolchains/<stack>.
type ToolchainStore struct {
	mu                     sync.Mutex
	stackLocks             map[string]*sync.Mutex
	dir                    string
	catalog                map[string]ToolchainSpec
	installFunc            func(ctx context.Context, stack string) error
	lookupFunc             func(ctx context.Context, stack string) (string, error)
	latestCache            map[string]cachedVersion
	currentPlatformFunc    func() (string, string)
	freeDiskSpaceFunc      func(path string) (uint64, error)
	minRequiredFreeBytes   uint64
	maxTarballBytes        int64
	maxExtractedBytes      int64
	httpClient             *http.Client
	verifyStagingFunc      func(ctx context.Context, stack, stagingDir string) error
	approvedInstallScripts map[string]bool
	lockfileLookupFunc     func(profiles []string) ([]byte, error)
	afterSymlinkSwitchHook func() error
	saveStateFunc          func(m map[string]toolchainState) error
	symlinkFunc            func(oldname, newname string) error
	renameFunc             func(oldpath, newpath string) error
}

// NewToolchainStore creates a toolchain state store under stateDir and reconciles any
// interrupted activation state on startup (MA-14).
func NewToolchainStore(stateDir string) (*ToolchainStore, error) {
	if err := os.MkdirAll(filepath.Join(stateDir, "toolchains"), 0o755); err != nil {
		return nil, err
	}
	s := &ToolchainStore{
		dir:         stateDir,
		catalog:     toolchainCatalog,
		stackLocks:  map[string]*sync.Mutex{},
		latestCache: map[string]cachedVersion{},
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
func platformSupportFor(_ string, goos, goarch string) (bool, string) {
	supportedOS := goos == "linux" || goos == "darwin"
	supportedArch := goarch == "amd64" || goarch == "arm64"
	if supportedOS && supportedArch {
		return true, ""
	}
	if goos == "windows" {
		return false, "Managed toolchains require Linux or macOS (amd64/arm64); on Windows, run the sandbox inside WSL2 or Docker."
	}
	return false, fmt.Sprintf("Managed toolchains require Linux or macOS (amd64/arm64); current platform %s/%s is unsupported.", goos, goarch)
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
	if s.saveStateFunc != nil {
		return s.saveStateFunc(m)
	}
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.statePath() + ".tmp-" + randHex(6)
	// 0640 so the isolated runner (GID 65532, :ro mount, no DAC_OVERRIDE) can read non-secret toolchain versions.
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o640)
	if err != nil {
		return err
	}
	if _, err := f.Write(b); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, s.statePath()); err != nil {
		_ = os.Remove(tmp)
		return err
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
			if strings.HasPrefix(name, ".staging-") || strings.HasPrefix(name, ".tmp-") || strings.HasPrefix(name, ".backup-") {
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

	if metaBytes, merr := os.ReadFile(filepath.Join(activeLink, ".revision.json")); merr == nil {
		var meta nodeRevisionMeta
		if json.Unmarshal(metaBytes, &meta) == nil && meta.Version != "" {
			normProfiles, _ := toolchain.NormalizeProfiles(meta.Profiles)
			cur := m["nodejs"]
			if cur.Installed != meta.Version || !stringSlicesEqual(cur.Profiles, normProfiles) || cur.Revision != meta.Revision {
				m["nodejs"] = toolchainState{
					Installed: meta.Version,
					Profiles:  normProfiles,
					Revision:  meta.Revision,
				}
				_ = s.save(m)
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
			if err := os.Symlink(filepath.Join("nodejs-revisions", rev), activeLink); err == nil {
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
		if err := os.Symlink(filepath.Join("nodejs-revisions", name), activeLink); err == nil {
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
	for _, e := range entries {
		if e.Name() == activeRevID {
			continue
		}
		_ = os.RemoveAll(filepath.Join(revRoot, e.Name()))
	}
}

func (s *ToolchainStore) isInstalledOnDisk(stack string, st toolchainState) bool {
	if st.Installed == "" {
		return false
	}
	if stack == "nodejs" {
		return hasAllNodeCoreBinaries(s.stackDir("nodejs"))
	}
	if stack == "video" {
		nodeBin := filepath.Join(s.stackDir("nodejs"), "runtime", "bin", "node")
		if _, err := os.Stat(nodeBin); err != nil {
			return false
		}
		dir := s.stackDir("video")
		if _, err := os.Stat(filepath.Join(dir, "node_modules", ".bin", "remotion")); err != nil {
			return false
		}
		if _, err := os.Stat(filepath.Join(dir, "node_modules", "playwright-core", "package.json")); err != nil {
			return false
		}
		if _, err := os.Stat(filepath.Join(dir, ".cache")); err != nil {
			return false
		}
		if _, err := os.Stat(filepath.Join(dir, "sysroot")); err != nil {
			return false
		}
		return true
	}
	if isLSPStack(stack) {
		return s.isLSPInstalledOnDisk(stack)
	}
	return false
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

func (s *ToolchainStore) installedVersionOnDisk(stack string, st toolchainState) string {
	if stack == "video" {
		pkgPath := filepath.Join(s.stackDir("video"), "node_modules", "remotion", "package.json")
		if b, err := os.ReadFile(pkgPath); err == nil {
			var pkg struct {
				Version string `json:"version"`
			}
			if json.Unmarshal(b, &pkg) == nil && strings.TrimSpace(pkg.Version) != "" {
				return strings.TrimSpace(pkg.Version)
			}
		}
	}
	return st.Installed
}

func defaultLookupLatestVersion(ctx context.Context, stack string) (string, error) {
	lookupCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	client := newToolchainHTTPClient(4 * time.Second)

	switch stack {
	case "nodejs":
		req, err := http.NewRequestWithContext(lookupCtx, http.MethodGet, "https://nodejs.org/dist/index.json", nil)
		if err != nil {
			return "", err
		}
		resp, err := client.Do(req)
		if err != nil {
			return "", err
		}
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode != http.StatusOK {
			return "", fmt.Errorf("nodejs index status %d", resp.StatusCode)
		}
		var releases []struct {
			Version string `json:"version"`
		}
		if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&releases); err != nil {
			return "", err
		}
		for _, r := range releases {
			if strings.HasPrefix(r.Version, "v26.") {
				return strings.TrimPrefix(r.Version, "v"), nil
			}
		}
		return "", fmt.Errorf("no v26.x release found")
	case "video":
		req, err := http.NewRequestWithContext(lookupCtx, http.MethodGet, "https://registry.npmjs.org/remotion/latest", nil)
		if err != nil {
			return "", err
		}
		resp, err := client.Do(req)
		if err != nil {
			return "", err
		}
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode != http.StatusOK {
			return "", fmt.Errorf("npm registry status %d", resp.StatusCode)
		}
		var pkg struct {
			Version string `json:"version"`
		}
		if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&pkg); err != nil {
			return "", err
		}
		if strings.TrimSpace(pkg.Version) == "" {
			return "", fmt.Errorf("empty remotion version")
		}
		return strings.TrimSpace(pkg.Version), nil
	default:
		return "", fmt.Errorf("no upstream lookup for %s", stack)
	}
}

func (s *ToolchainStore) resolveTargetVersion(ctx context.Context, stack string, spec ToolchainSpec) string {
	s.mu.Lock()
	lookupFn := s.lookupFunc
	installFn := s.installFunc
	var cachedVer string
	if lookupFn == nil && installFn == nil && s.latestCache != nil {
		if c, ok := s.latestCache[stack]; ok && time.Since(c.fetchedAt) < latestCacheTTL && c.version != "" {
			cachedVer = c.version
		}
	}
	s.mu.Unlock()

	if lookupFn != nil {
		if ver, err := lookupFn(ctx, stack); err == nil && strings.TrimSpace(ver) != "" {
			return strings.TrimSpace(ver)
		}
		return spec.Version
	}
	if installFn != nil {
		return spec.Version
	}
	if cachedVer != "" {
		return cachedVer
	}
	if ver, err := defaultLookupLatestVersion(ctx, stack); err == nil && ver != "" {
		s.mu.Lock()
		if s.latestCache == nil {
			s.latestCache = map[string]cachedVersion{}
		}
		s.latestCache[stack] = cachedVersion{version: ver, fetchedAt: time.Now()}
		s.mu.Unlock()
		return ver
	}
	return spec.Version
}

func (s *ToolchainStore) itemWithLatest(stack string, spec ToolchainSpec, st toolchainState, latest string) toolchain.Item {
	installed := ""
	var profiles []string
	if isLSPStack(stack) {
		installed = s.resolveLSPInstalledVersion(stack, st)
	} else if s.isInstalledOnDisk(stack, st) {
		installed = s.installedVersionOnDisk(stack, st)
		if len(st.Profiles) > 0 {
			profiles = append([]string(nil), st.Profiles...)
		}
	}
	if latest == "" {
		latest = spec.Version
	}
	goos, goarch := s.currentPlatform()
	supported, note := platformSupportFor(stack, goos, goarch)
	return toolchain.Item{
		Stack:             stack,
		Name:              spec.Name,
		Bundled:           latest,
		Installed:         installed,
		Profiles:          profiles,
		Tools:             spec.Tools,
		Supported:         supported,
		CompatibilityNote: note,
	}
}

// List returns every supported toolchain and whether it is currently installed on disk.
func (s *ToolchainStore) List() ([]toolchain.Item, error) {
	s.mu.Lock()
	if _, err := s.load(); err != nil {
		s.mu.Unlock()
		return nil, err
	}
	type pendingLookup struct {
		stack string
		spec  ToolchainSpec
	}
	var toLookup []pendingLookup
	cached := make(map[string]string, len(s.catalog))
	for stack, spec := range s.catalog {
		if s.lookupFunc == nil && s.installFunc != nil {
			cached[stack] = spec.Version
			continue
		}
		if s.lookupFunc == nil && s.latestCache != nil {
			if c, ok := s.latestCache[stack]; ok && time.Since(c.fetchedAt) < latestCacheTTL && c.version != "" {
				cached[stack] = c.version
				continue
			}
		}
		toLookup = append(toLookup, pendingLookup{stack: stack, spec: spec})
	}
	lookupFn := s.lookupFunc
	s.mu.Unlock()

	if len(toLookup) > 0 {
		fetched := make(map[string]string, len(toLookup))
		for _, p := range toLookup {
			var ver string
			var lErr error
			if lookupFn != nil {
				ver, lErr = lookupFn(context.Background(), p.stack)
			} else {
				ver, lErr = defaultLookupLatestVersion(context.Background(), p.stack)
			}
			if lErr == nil && strings.TrimSpace(ver) != "" {
				fetched[p.stack] = strings.TrimSpace(ver)
			}
		}
		s.mu.Lock()
		if s.latestCache == nil {
			s.latestCache = map[string]cachedVersion{}
		}
		now := time.Now()
		for stack, ver := range fetched {
			s.latestCache[stack] = cachedVersion{version: ver, fetchedAt: now}
			cached[stack] = ver
		}
		s.mu.Unlock()
	}

	// Re-read state AFTER async upstream lookup completes so concurrent Install() completions
	// are never masked by a stale pre-lookup snapshot (MA-20).
	s.mu.Lock()
	defer s.mu.Unlock()
	m, err := s.load()
	if err != nil {
		return nil, err
	}
	items := make([]toolchain.Item, 0, len(s.catalog))
	for stack, spec := range s.catalog {
		items = append(items, s.itemWithLatest(stack, spec, m[stack], cached[stack]))
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Stack < items[j].Stack })
	return items, nil
}

func stringSlicesEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// Install downloads and installs the requested toolchain into /state/toolchains/<stack> on demand.
// For "nodejs", Install installs core shared tools only (MA-18); use InstallWithProfiles for optional profiles.
func (s *ToolchainStore) Install(ctx context.Context, stack string) (toolchain.Item, error) {
	return s.InstallWithProfiles(ctx, stack, nil)
}

// InstallWithProfiles installs the requested toolchain with optional dependency profiles
// (e.g., "backend", "frontend", "fullstack" for nodejs) using per-stack serialization (MA-15, MA-18).
func (s *ToolchainStore) InstallWithProfiles(ctx context.Context, stack string, profiles []string) (toolchain.Item, error) {
	s.mu.Lock()
	spec, ok := s.catalog[stack]
	installFn := s.installFunc
	s.mu.Unlock()
	if !ok {
		return toolchain.Item{}, ErrUnknownToolchain
	}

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

	s.mu.Lock()
	m, err := s.load()
	s.mu.Unlock()
	if err != nil {
		return toolchain.Item{}, err
	}

	targetVer := s.resolveTargetVersion(ctx, stack, spec)
	existingState := m[stack]
	existingOnDisk := s.isInstalledOnDisk(stack, existingState)
	if stack == "nodejs" && existingOnDisk && len(existingState.Profiles) > 0 {
		merged, mergeErr := toolchain.MergeProfiles(existingState.Profiles, normProfiles)
		if mergeErr != nil {
			return toolchain.Item{}, mergeErr
		}
		normProfiles = merged
	}
	currentInstalled := s.installedVersionOnDisk(stack, existingState)
	if currentInstalled == targetVer && stringSlicesEqual(existingState.Profiles, normProfiles) && existingOnDisk {
		return s.itemWithLatest(stack, spec, existingState, targetVer), nil
	}

	var activeRevID string
	if installFn != nil {
		if err := installFn(ctx, stack); err != nil {
			return toolchain.Item{}, err
		}
	} else if stack == "nodejs" {
		var installErr error
		activeRevID, installErr = s.installNodeJS(ctx, targetVer, normProfiles)
		if installErr != nil {
			return toolchain.Item{}, installErr
		}
	} else if stack == "video" {
		if err := s.installVideoToolchain(ctx, targetVer); err != nil {
			return toolchain.Item{}, err
		}
	} else if isLSPStack(stack) {
		if err := s.installLSPToolchain(ctx, stack); err != nil {
			return toolchain.Item{}, err
		}
	}

	if s.afterSymlinkSwitchHook != nil {
		if err := s.afterSymlinkSwitchHook(); err != nil {
			return toolchain.Item{}, err
		}
	}

	actualVer := s.installedVersionOnDisk(stack, toolchainState{Installed: targetVer})
	if actualVer == "" {
		actualVer = targetVer
	}

	s.mu.Lock()
	m, err = s.load()
	if err != nil {
		s.mu.Unlock()
		return toolchain.Item{}, err
	}
	m[stack] = toolchainState{Installed: actualVer, Profiles: normProfiles, Revision: activeRevID}
	saveErr := s.save(m)
	item := s.itemWithLatest(stack, spec, m[stack], targetVer)
	s.mu.Unlock()
	if saveErr != nil {
		return toolchain.Item{}, saveErr
	}
	if stack == "nodejs" && activeRevID != "" {
		s.cleanupSupersededNodeRevisions(activeRevID)
	}
	return item, nil
}

// RuntimeDir returns the installed toolchain root directory, or ErrToolchainNotInstalled.
func (s *ToolchainStore) RuntimeDir(stack string) (string, error) {
	if stack == "react" || stack == "nextjs" || stack == "html" {
		stack = "nodejs"
	}
	s.mu.Lock()
	_, ok := s.catalog[stack]
	if !ok {
		s.mu.Unlock()
		return "", ErrUnknownToolchain
	}
	m, err := s.load()
	s.mu.Unlock()
	if err != nil {
		return "", err
	}
	if !s.isInstalledOnDisk(stack, m[stack]) {
		return "", ErrToolchainNotInstalled
	}
	return s.stackDir(stack), nil
}

func (d *Daemon) auditToolchain(w http.ResponseWriter, r *http.Request) {
	if d.toolchains == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "toolchains not configured"})
		return
	}
	var req toolchain.DependencyAuditRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 2<<20)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	stack := r.PathValue("stack")
	if stack == "" {
		stack = req.Stack
	}
	dir, err := d.toolchains.RuntimeDir(stack)
	if err != nil {
		code := http.StatusBadRequest
		if errors.Is(err, ErrToolchainNotInstalled) {
			code = http.StatusPreconditionFailed
		}
		writeJSON(w, code, map[string]string{"error": err.Error()})
		return
	}
	rep := AuditNodeJS(r.Context(), dir, req.PackageJSON)
	writeJSON(w, http.StatusOK, rep)
}
