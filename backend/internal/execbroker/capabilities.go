package execbroker

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/config"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandboxd"
)

const (
	StatusSupported   = "supported"
	StatusUnavailable = "unavailable"
	StatusBlocked     = "blocked"
	maxProbeOutBytes  = 4096
)

var (
	ErrPolicyDenied         = errors.New("operation denied by owner policy: requires explicit owner-approved scoped grant")
	ErrUnknownTask          = errors.New("unknown allowlisted task profile")
	ErrSandboxBlocked       = errors.New("strict OS sandbox is required and unavailable on this host")
	ErrToolchainUnavailable = errors.New("required toolchain is unavailable on this host")
	ErrToolchainUntrusted   = errors.New("trusted operator toolchain pin required for execution")
	ErrExecutionModeOptIn   = errors.New("workspace execution requires explicit executionMode=workspace_sandbox")
	ErrConcurrencyLimit     = errors.New("sandbox job or LSP concurrency limit reached")
	ErrJobNotFound          = errors.New("sandbox job not found")
	ErrMissingLockfile      = errors.New("required manifest or lockfile is missing in committed source")
	ErrLSPUnavailable       = errors.New("language server is unavailable on this host")
	ErrCacheInUse           = errors.New("project cache is currently in use by an active job or LSP session")
)

// ToolProbe describes one discovered compiler, runtime, or language server binary.
type ToolProbe struct {
	Name            string   `json:"name"`
	Language        string   `json:"language"`
	Role            string   `json:"role"` // "toolchain" | "lsp"
	Status          string   `json:"status"`
	Version         string   `json:"version,omitempty"`
	BinarySHA256    string   `json:"binarySha256,omitempty"`
	Trusted         bool     `json:"trusted"`
	ProvisionSource string   `json:"provisionSource,omitempty"` // "owner_pinned" | "host_discovered"
	BinaryPath      string   `json:"-"`
	BinaryArgs      []string `json:"-"`
	ReadOnlyPaths   []string `json:"-"`
	BinDirs         []string `json:"-"`
	Env             []string `json:"-"`
	Reason          string   `json:"reason,omitempty"`
}

// TaskProfile defines one allowlisted, non-shell executable+argv job profile.
type TaskProfile struct {
	ID               string   `json:"id"`
	Language         string   `json:"language"`
	Title            string   `json:"title"`
	Category         string   `json:"category"` // "test" | "build" | "check" | "restore"
	Tool             string   `json:"tool"`
	Args             []string `json:"args"`
	RequiredFiles    []string `json:"requiredFiles,omitempty"`
	RequiresLockfile bool     `json:"requiresLockfile,omitempty"`
	OfflineOnly      bool     `json:"offlineOnly"`
	Status           string   `json:"status"`
	Reason           string   `json:"reason,omitempty"`
}

// ProposedGrantContract documents the minimal scoped grant schema reserved for owner approval.
type ProposedGrantContract struct {
	Status              string   `json:"status"` // "proposed_inactive"
	ScopeFields         []string `json:"scopeFields"`
	MaxTTLSeconds       int      `json:"maxTtlSeconds"`
	RequiresUserConfirm bool     `json:"requiresUserConfirm"`
	Auditable           bool     `json:"auditable"`
	Revocable           bool     `json:"revocable"`
	Note                string   `json:"note"`
}

// ExecutionPolicy describes active defaults and reserved owner policy gates.
type ExecutionPolicy struct {
	DefaultExecutionMode  string                `json:"defaultExecutionMode"`
	WorkspaceJobsOptIn    bool                  `json:"workspaceJobsOptIn"`
	NetworkDefault        string                `json:"networkDefault"`
	ReservedOwnerPolicies map[string]string     `json:"reservedOwnerPolicies"`
	ProposedGrantContract ProposedGrantContract `json:"proposedGrantContract"`
}

// CapabilityReport is the truthful, host-probed execution and LSP capability matrix.
type CapabilityReport struct {
	OS           string                       `json:"os"`
	Arch         string                       `json:"arch"`
	DiscoveredAt time.Time                    `json:"discoveredAt"`
	Sandbox      sandboxd.SandboxCapabilities `json:"sandbox"`
	StrictReady  bool                         `json:"strictReady"`
	Toolchains   map[string]ToolProbe         `json:"toolchains"`
	LSPs         map[string]ToolProbe         `json:"lsps"`
	Tasks        []TaskProfile                `json:"tasks"`
	Policy       ExecutionPolicy              `json:"policy"`
}

// StrictExecutionReady unconditionally enforces filesystem, process, network, resource, and storage quota isolation,
// ignoring legacy WORKLOAD_ALLOW_UNSAFE_BASIC / WORKLOAD_REQUIRE_OS_SANDBOX overrides.
func StrictExecutionReady(caps sandboxd.SandboxCapabilities) (bool, string) {
	if caps.ActiveDriver == sandboxd.DriverBasic || caps.DegradedMode {
		reason := "strict OS isolation required; basic/degraded mode is rejected"
		if caps.BlockedReason != "" {
			reason = caps.BlockedReason
		}
		return false, reason
	}
	if !caps.FilesystemIsolation || !caps.ProcessIsolation || !caps.NetworkIsolation || !caps.ResourceLimits || !caps.StorageQuotaIsolation {
		return false, fmt.Sprintf("driver %q lacks full fs/pid/net/rlimit/storage-quota isolation", caps.ActiveDriver)
	}
	return true, ""
}

// VerifyTrustedAdmission requires an operator-pinned, digest-verified toolchain/LSP for execution.
// Host PATH discovery alone is informational and never admitted for execution.
func VerifyTrustedAdmission(caps CapabilityReport, name string, isLSP bool) (ToolProbe, error) {
	m := caps.Toolchains
	if isLSP {
		m = caps.LSPs
	}
	probe, ok := m[name]
	if !ok {
		return ToolProbe{}, fmt.Errorf("%w: %s", ErrToolchainUntrusted, name)
	}
	if !probe.Trusted {
		reason := "unpinned host discovery is not trusted for execution"
		if probe.Reason != "" {
			reason = probe.Reason
		}
		return ToolProbe{}, fmt.Errorf("%w: %s (%s)", ErrToolchainUntrusted, name, reason)
	}
	if probe.Status != StatusSupported || probe.BinaryPath == "" {
		if isLSP {
			return ToolProbe{}, fmt.Errorf("%w: %s (%s)", ErrLSPUnavailable, name, probe.Reason)
		}
		return ToolProbe{}, fmt.Errorf("%w: %s (%s)", ErrToolchainUnavailable, name, probe.Reason)
	}
	return probe, nil
}

// LookupTaskProfile checks allowlisted task profiles and returns ErrPolicyDenied for reserved operations.
func LookupTaskProfile(taskID string) (TaskProfile, error) {
	id := strings.ToLower(strings.TrimSpace(taskID))
	if reason, denied := reservedPolicyTasks[id]; denied {
		return TaskProfile{}, fmt.Errorf("%w: %s", ErrPolicyDenied, reason)
	}
	for _, p := range baseTaskProfiles {
		if p.ID == id {
			return p, nil
		}
	}
	return TaskProfile{}, ErrUnknownTask
}

func pinnedEnvPath(name string) string {
	key := "MAWAM_TOOLCHAIN_" + strings.ToUpper(strings.ReplaceAll(name, "-", "_"))
	val := strings.TrimSpace(os.Getenv(key))
	if val == "" || !filepath.IsAbs(val) {
		return ""
	}
	if info, err := os.Stat(val); err == nil && !info.IsDir() {
		return val
	}
	return ""
}

func probeSanitizedEnv(rustSysroot string) []string {
	env := []string{
		"PATH=" + strings.TrimSpace(os.Getenv("PATH")),
		"LANG=C.UTF-8",
	}
	if rustSysroot != "" {
		env = append(env, "RUSTUP_TOOLCHAIN="+rustSysroot)
	}
	if rh := strings.TrimSpace(os.Getenv("RUSTUP_HOME")); rh != "" {
		env = append(env, "RUSTUP_HOME="+rh)
	} else if home, err := os.UserHomeDir(); err == nil {
		cand := filepath.Join(home, ".rustup")
		if info, sErr := os.Stat(cand); sErr == nil && info.IsDir() {
			env = append(env, "RUSTUP_HOME="+cand)
		}
	}
	return env
}

func fileSHA256Hex(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return ""
	}
	return hex.EncodeToString(h.Sum(nil))
}

func runBoundedProbe(binPath string, env []string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, binPath, args...)
	cmd.Env = env
	var buf limitedBuffer
	buf.limit = maxProbeOutBytes
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	err := cmd.Run()
	return strings.TrimSpace(buf.b.String()), err
}

type limitedBuffer struct {
	b     bytes.Buffer
	limit int
}

func (l *limitedBuffer) Write(p []byte) (int, error) {
	rem := l.limit - l.b.Len()
	if rem > 0 {
		if len(p) > rem {
			l.b.Write(p[:rem])
		} else {
			l.b.Write(p)
		}
	}
	return len(p), nil
}

// probeCandidate describes an executable to probe. On Windows Node-based managed tools
// are invoked as node.exe with their JS entrypoint as BinaryArgs rather than .cmd shims.
type probeCandidate struct {
	path      string
	prefix    []string
	extraRead []string
}

func stringCandidates(paths []string) []probeCandidate {
	out := make([]probeCandidate, 0, len(paths))
	for _, p := range paths {
		if p != "" {
			out = append(out, probeCandidate{path: p})
		}
	}
	return out
}

func probeBinaryCandidates(name, language, role string, extraCandidates []probeCandidate, rustSysroot string, args ...string) ToolProbe {
	probe := ToolProbe{
		Name:     name,
		Language: language,
		Role:     role,
		Status:   StatusUnavailable,
	}
	var candidates []probeCandidate
	provSource := "owner_pinned"
	if pinned := pinnedEnvPath(name); pinned != "" {
		candidates = []probeCandidate{{path: pinned}}
	} else {
		provSource = "host_discovered"
		candidates = append(candidates, extraCandidates...)
		if rustSysroot != "" {
			rustName := name
			if runtime.GOOS == "windows" && !strings.HasSuffix(strings.ToLower(rustName), ".exe") {
				rustName += ".exe"
			}
			candidates = append(candidates, probeCandidate{path: filepath.Join(rustSysroot, "bin", rustName)})
		}
		if p, err := exec.LookPath(name); err == nil {
			candidates = append(candidates, probeCandidate{path: p})
		}
	}

	var binPath, out, lastErrReason string
	var binArgs []string
	var foundExtraRead []string
	env := probeSanitizedEnv(rustSysroot)
	seen := make(map[string]bool, len(candidates))
	for _, cand := range candidates {
		key := cand.path + "\x00" + strings.Join(cand.prefix, "\x00")
		if cand.path == "" || seen[key] {
			continue
		}
		seen[key] = true
		info, err := os.Stat(cand.path)
		if err != nil || info.IsDir() {
			continue
		}
		probeOut, runErr := runBoundedProbe(cand.path, env, append(append([]string(nil), cand.prefix...), args...)...)
		if runErr == nil {
			binPath = cand.path
			binArgs = append([]string(nil), cand.prefix...)
			foundExtraRead = append([]string(nil), cand.extraRead...)
			out = probeOut
			break
		}
		msg := probeOut
		if idx := strings.IndexByte(msg, '\n'); idx >= 0 {
			msg = msg[:idx]
		}
		if msg == "" {
			msg = runErr.Error()
		}
		lastErrReason = name + " unusable: " + msg
	}
	if binPath == "" {
		if lastErrReason != "" {
			probe.Reason = lastErrReason
		} else {
			probe.Reason = name + " not found"
		}
		return probe
	}

	if idx := strings.IndexByte(out, '\n'); idx >= 0 {
		out = strings.TrimSpace(out[:idx])
	}
	probe.Status = StatusSupported
	probe.Version = out
	probe.ProvisionSource = provSource
	probe.BinaryPath = binPath
	probe.BinaryArgs = binArgs
	probe.BinarySHA256 = fileSHA256Hex(binPath)
	probe.ReadOnlyPaths = collectReadOnlyPaths(binPath, name, rustSysroot)
	for _, extra := range foundExtraRead {
		valid, vErr := validateApprovedRoot(extra)
		if vErr != nil {
			probe.Status = StatusBlocked
			probe.Reason = "managed toolchain root rejected: " + vErr.Error()
			probe.BinaryPath = ""
			probe.BinaryArgs = nil
			return probe
		}
		probe.ReadOnlyPaths = append(probe.ReadOnlyPaths, valid)
	}
	probe.ReadOnlyPaths = uniqueSortedStrings(probe.ReadOnlyPaths)
	return probe
}

func resolveRustSysroot() string {
	rustcBin := pinnedEnvPath("rustc")
	if rustcBin == "" {
		var err error
		rustcBin, err = exec.LookPath("rustc")
		if err != nil {
			return ""
		}
	}
	out, err := runBoundedProbe(rustcBin, probeSanitizedEnv(""), "--print", "sysroot")
	if err != nil {
		return ""
	}
	sysroot := strings.TrimSpace(out)
	if info, sErr := os.Stat(sysroot); sErr == nil && info.IsDir() {
		return sysroot
	}
	return ""
}

// collectReadOnlyPaths returns ONLY minimal canonical runtime/toolchain read-only roots
// validated by validateApprovedRoot (host credential/config/home directories are NEVER mounted).
func collectReadOnlyPaths(binPath, name, rustSysroot string) []string {
	seen := map[string]bool{}
	add := func(p string) {
		valid, err := validateApprovedRoot(p)
		if err != nil || seen[valid] {
			return
		}
		if _, sErr := os.Stat(valid); sErr == nil {
			seen[valid] = true
		}
	}
	addNodeModules := func(p string) {
		marker := string(os.PathSeparator) + "node_modules" + string(os.PathSeparator)
		if idx := strings.Index(p, marker); idx >= 0 {
			add(p[:idx+len(marker)-1])
		}
	}
	add(filepath.Dir(binPath))
	addNodeModules(binPath)
	if resolved, err := filepath.EvalSymlinks(binPath); err == nil {
		dir := filepath.Dir(resolved)
		add(dir)
		addNodeModules(resolved)
		if filepath.Base(dir) == "bin" {
			add(filepath.Dir(dir))
		}
	}
	if name == "go" {
		if out, err := runBoundedProbe(binPath, probeSanitizedEnv(""), "env", "GOROOT"); err == nil && out != "" {
			add(out)
		}
	}
	if (name == "cargo" || name == "rustc" || name == "rust-analyzer") && rustSysroot != "" {
		add(rustSysroot)
	}
	paths := make([]string, 0, len(seen))
	for p := range seen {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	return paths
}

func uniqueSortedStrings(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, v := range in {
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}

func isWithinAnyRoot(target string, roots []string) bool {
	cleanTarget := filepath.Clean(target)
	for _, r := range roots {
		cleanRoot := filepath.Clean(r)
		if windowsPathEqualFold(cleanTarget, cleanRoot) {
			return true
		}
		prefix := cleanRoot + string(os.PathSeparator)
		if runtime.GOOS == "windows" {
			if strings.HasPrefix(strings.ToLower(cleanTarget), strings.ToLower(prefix)) {
				return true
			}
		} else if strings.HasPrefix(cleanTarget, prefix) {
			return true
		}
	}
	return false
}

func windowsPathEqualFold(a, b string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

func managedToolchainCandidates(name string) []probeCandidate {
	var roots []string
	if d := strings.TrimSpace(os.Getenv("SANDBOX_TOOLCHAINS_DIR")); d != "" {
		roots = append(roots, d)
	}
	if d := strings.TrimSpace(os.Getenv("SANDBOX_STATE_DIR")); d != "" {
		roots = append(roots, d)
	}
	if xdg := strings.TrimSpace(os.Getenv("XDG_STATE_HOME")); xdg != "" {
		roots = append(roots, filepath.Join(xdg, "mawam", "sandbox"))
	}
	if runtime.GOOS == "windows" {
		roots = append(roots, config.ResolveXDGPaths().SandboxStateDir)
	} else if home, err := os.UserHomeDir(); err == nil {
		roots = append(roots, filepath.Join(home, ".local", "state", "mawam", "sandbox"))
	}
	var out []probeCandidate
	seen := map[string]bool{}
	add := func(c probeCandidate) {
		if c.path == "" {
			return
		}
		key := c.path + "\x00" + strings.Join(c.prefix, "\x00")
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, c)
	}
	for _, root := range roots {
		nodeRuntime := filepath.Join(root, "toolchains", "nodejs", "runtime")
		nodeExe := filepath.Join(nodeRuntime, "bin", "node")
		npmExe := filepath.Join(nodeRuntime, "bin", "npm")
		tscExe := filepath.Join(root, "toolchains", "nodejs", "node_modules", ".bin", "tsc")
		tslspStack := filepath.Join(root, "toolchains", "ts-lsp")
		tslspBin := filepath.Join(tslspStack, "node_modules", ".bin", "typescript-language-server")
		tslspTsc := filepath.Join(tslspStack, "node_modules", ".bin", "tsc")
		raBinary := filepath.Join(root, "toolchains", "rust-lsp", "bin", "rust-analyzer")
		goplsBinary := filepath.Join(root, "toolchains", "go-lsp", "bin", "gopls")
		if runtime.GOOS == "windows" {
			nodeExe += ".exe"
			goplsBinary += ".exe"
			raBinary += ".exe"
			npmCLI := filepath.Join(nodeRuntime, "node_modules", "npm", "bin", "npm-cli.js")
			tscJS := filepath.Join(root, "toolchains", "nodejs", "node_modules", "typescript", "bin", "tsc")
			tslspCLI := filepath.Join(tslspStack, "node_modules", "typescript-language-server", "lib", "cli.mjs")
			tslspTscJS := filepath.Join(tslspStack, "node_modules", "typescript", "bin", "tsc")
			if info, err := os.Stat(nodeExe); err == nil && !info.IsDir() {
				switch name {
				case "npm":
					if info, err := os.Stat(npmCLI); err == nil && !info.IsDir() {
						add(probeCandidate{path: nodeExe, prefix: []string{npmCLI}, extraRead: []string{nodeRuntime}})
					}
				case "tsc":
					if info, err := os.Stat(tscJS); err == nil && !info.IsDir() {
						add(probeCandidate{path: nodeExe, prefix: []string{tscJS}, extraRead: []string{nodeRuntime, filepath.Join(root, "toolchains", "nodejs")}})
					}
					if info, err := os.Stat(tslspTscJS); err == nil && !info.IsDir() {
						add(probeCandidate{path: nodeExe, prefix: []string{tslspTscJS}, extraRead: []string{nodeRuntime, tslspStack}})
					}
				case "typescript-language-server":
					if info, err := os.Stat(tslspCLI); err == nil && !info.IsDir() {
						add(probeCandidate{path: nodeExe, prefix: []string{tslspCLI}, extraRead: []string{nodeRuntime, tslspStack}})
					}
				}
			}
			if name == "rust-analyzer" {
				add(probeCandidate{path: raBinary})
			}
			if name == "gopls" {
				add(probeCandidate{path: goplsBinary})
			}
			continue
		}
		switch name {
		case "tsc":
			add(probeCandidate{path: tscExe})
			add(probeCandidate{path: tslspTsc})
		case "typescript-language-server":
			add(probeCandidate{path: tslspBin})
		case "npm":
			add(probeCandidate{path: npmExe})
		case "rust-analyzer":
			add(probeCandidate{path: raBinary})
		case "gopls":
			add(probeCandidate{path: goplsBinary})
		}
	}
	return out
}

func probeWithPins(name, language, role string, extraCandidates []string, rustSysroot string, pins map[string]TrustedToolchainPin, pinsActive bool, pinErr error, args ...string) ToolProbe {
	return probeWithPinsCandidates(name, language, role, stringCandidates(extraCandidates), rustSysroot, pins, pinsActive, pinErr, args...)
}

func probeWithPinsCandidates(name, language, role string, extraCandidates []probeCandidate, rustSysroot string, pins map[string]TrustedToolchainPin, pinsActive bool, pinErr error, args ...string) ToolProbe {
	if pinErr != nil {
		return ToolProbe{
			Name:     name,
			Language: language,
			Role:     role,
			Status:   StatusBlocked,
			Reason:   pinErr.Error(),
		}
	}
	if pinsActive {
		pin, ok := pins[name]
		if !ok {
			return ToolProbe{
				Name:     name,
				Language: language,
				Role:     role,
				Status:   StatusBlocked,
				Reason:   name + " not configured in trusted toolchain pins",
			}
		}
		realBin, rErr := filepath.EvalSymlinks(pin.BinaryPath)
		if rErr != nil {
			return ToolProbe{
				Name:            name,
				Language:        language,
				Role:            role,
				Status:          StatusBlocked,
				ProvisionSource: "owner_pinned",
				Reason:          fmt.Sprintf("%s pinned binary unreadable: %v", name, rErr),
			}
		}
		if !isWithinAnyRoot(realBin, pin.ApprovedRoots) {
			return ToolProbe{
				Name:            name,
				Language:        language,
				Role:            role,
				Status:          StatusBlocked,
				ProvisionSource: "owner_pinned",
				Reason:          fmt.Sprintf("%s binary lies outside approvedRoots", name),
			}
		}
		// Verify SHA-256 integrity BEFORE invoking any probe command!
		actualSHA := fileSHA256Hex(realBin)
		if actualSHA == "" || !strings.EqualFold(actualSHA, strings.TrimSpace(pin.ExpectedSHA256)) {
			return ToolProbe{
				Name:            name,
				Language:        language,
				Role:            role,
				Status:          StatusBlocked,
				ProvisionSource: "owner_pinned",
				Reason:          fmt.Sprintf("%s pinned SHA-256 mismatch", name),
			}
		}
		for _, comp := range pin.CompanionTools {
			compPin, hasComp := pins[comp]
			if !hasComp {
				return ToolProbe{
					Name:            name,
					Language:        language,
					Role:            role,
					Status:          StatusBlocked,
					ProvisionSource: "owner_pinned",
					Reason:          fmt.Sprintf("%s missing required companion pin %q", name, comp),
				}
			}
			compReal, cErr := filepath.EvalSymlinks(compPin.BinaryPath)
			if cErr != nil || !isWithinAnyRoot(compReal, compPin.ApprovedRoots) || !strings.EqualFold(fileSHA256Hex(compReal), strings.TrimSpace(compPin.ExpectedSHA256)) {
				return ToolProbe{
					Name:            name,
					Language:        language,
					Role:            role,
					Status:          StatusBlocked,
					ProvisionSource: "owner_pinned",
					Reason:          fmt.Sprintf("%s companion %q failed pin verification", name, comp),
				}
			}
		}
		out, runErr := runBoundedProbe(realBin, probeSanitizedEnv(rustSysroot), args...)
		if runErr != nil {
			return ToolProbe{
				Name:            name,
				Language:        language,
				Role:            role,
				Status:          StatusBlocked,
				ProvisionSource: "owner_pinned",
				Reason:          name + " pinned binary failed probe: " + runErr.Error(),
			}
		}
		if idx := strings.IndexByte(out, '\n'); idx >= 0 {
			out = strings.TrimSpace(out[:idx])
		}
		if pin.ExpectedVersion != "" && !strings.HasPrefix(out, pin.ExpectedVersion) {
			return ToolProbe{
				Name:            name,
				Language:        language,
				Role:            role,
				Status:          StatusBlocked,
				ProvisionSource: "owner_pinned",
				Reason:          fmt.Sprintf("%s pinned version mismatch (got %q)", name, out),
			}
		}
		return ToolProbe{
			Name:            name,
			Language:        language,
			Role:            role,
			Status:          StatusSupported,
			Version:         out,
			BinarySHA256:    actualSHA,
			Trusted:         true,
			ProvisionSource: "owner_pinned",
			BinaryPath:      realBin,
			ReadOnlyPaths:   append([]string(nil), pin.ApprovedRoots...),
		}
	}
	return probeBinaryCandidates(name, language, role, extraCandidates, rustSysroot, args...)
}

func goplsCandidates(goProbe ToolProbe) []string {
	var cands []string
	if goProbe.Status == StatusSupported && goProbe.BinaryPath != "" {
		if gp, err := runBoundedProbe(goProbe.BinaryPath, probeSanitizedEnv(""), "env", "GOPATH"); err == nil && gp != "" {
			cands = append(cands, filepath.Join(gp, "bin", "gopls"))
		}
	}
	if home, err := os.UserHomeDir(); err == nil {
		cands = append(cands, filepath.Join(home, "go", "bin", "gopls"))
	}
	return cands
}

// DiscoverCapabilities probes host sandbox isolation and real Go, Rust, and Node/TS toolchains and LSPs.
func DiscoverCapabilities() CapabilityReport {
	sb := sandboxd.DetectCapabilities()
	strict, strictReason := StrictExecutionReady(sb)
	pins, pinsActive, pinErr := LoadTrustedPins()
	rustSysroot := ""
	if !pinsActive {
		rustSysroot = resolveRustSysroot()
	}

	managed := loadManagedSnapshot()
	useManaged := !pinsActive && pinErr == nil
	probeSimple := func(name, lang, role, rustSysroot string, args ...string) ToolProbe {
		if useManaged {
			if p, ok := managed.managedProbe(name, lang, role); ok {
				return p
			}
		}
		return probeWithPins(name, lang, role, nil, rustSysroot, pins, pinsActive, pinErr, args...)
	}
	probeCandidates := func(name, lang, role string, extra []probeCandidate, rustSysroot string, args ...string) ToolProbe {
		if useManaged {
			if p, ok := managed.managedProbe(name, lang, role); ok {
				return p
			}
		}
		return probeWithPinsCandidates(name, lang, role, extra, rustSysroot, pins, pinsActive, pinErr, args...)
	}
	goProbe := probeSimple("go", "go", "toolchain", "", "version")
	goplsCandidatesAll := append(stringCandidates(goplsCandidates(goProbe)), managedToolchainCandidates("gopls")...)
	goplsProbe := probeCandidates("gopls", "go", "lsp", goplsCandidatesAll, "", "version")
	rustcProbe := probeSimple("rustc", "rust", "toolchain", rustSysroot, "--version")
	cargoProbe := probeSimple("cargo", "rust", "toolchain", rustSysroot, "--version")
	raProbe := probeCandidates("rust-analyzer", "rust", "lsp", managedToolchainCandidates("rust-analyzer"), rustSysroot, "--version")
	nodeProbe := probeSimple("node", "node", "toolchain", "", "--version")
	npmProbe := probeSimple("npm", "node", "toolchain", "", "--version")
	tscProbe := probeCandidates("tsc", "typescript", "toolchain", managedToolchainCandidates("tsc"), "", "--version")
	tsLSPProbe := probeCandidates("typescript-language-server", "typescript", "lsp", managedToolchainCandidates("typescript-language-server"), "", "--version")
	ffmpegProbe := probeWithPins("ffmpeg", "media", "toolchain", nil, "", pins, pinsActive, pinErr, "-version")
	ffprobeProbe := probeWithPins("ffprobe", "media", "toolchain", nil, "", pins, pinsActive, pinErr, "-version")
	makeProbe := probeWithPins("make", "make", "toolchain", nil, "", pins, pinsActive, pinErr, "--version")
	pythonProbe := probeWithPins("python3", "python", "toolchain", nil, "", pins, pinsActive, pinErr, "--version")
	pdftoppmProbe := probeWithPins("pdftoppm", "document", "toolchain", nil, "", pins, pinsActive, pinErr, "-v")

	toolchains := map[string]ToolProbe{
		"go":       goProbe,
		"rustc":    rustcProbe,
		"cargo":    cargoProbe,
		"node":     nodeProbe,
		"npm":      npmProbe,
		"tsc":      tscProbe,
		"make":     makeProbe,
		"ffmpeg":   ffmpegProbe,
		"ffprobe":  ffprobeProbe,
		"python3":  pythonProbe,
		"pdftoppm": pdftoppmProbe,
	}
	lsps := map[string]ToolProbe{
		"gopls":                      goplsProbe,
		"rust-analyzer":              raProbe,
		"typescript-language-server": tsLSPProbe,
	}

	tasks := make([]TaskProfile, 0, len(baseTaskProfiles))
	for _, tp := range baseTaskProfiles {
		item := tp
		tool := toolchains[item.Tool]
		switch {
		case !strict:
			item.Status = StatusBlocked
			item.Reason = "strict OS sandbox unavailable: " + strictReason
		case item.Category == "restore" && item.RequiresLockfile:
			item.Status = StatusBlocked
			item.Reason = "cold registry dependency restore requires owner-approved registry egress grant (offline cache-only mode cannot fetch uncached dependencies)"
		case tool.Status != StatusSupported:
			item.Status = StatusUnavailable
			item.Reason = tool.Reason
		default:
			item.Status = StatusSupported
		}
		tasks = append(tasks, item)
	}

	return CapabilityReport{
		OS:           runtime.GOOS,
		Arch:         runtime.GOARCH,
		DiscoveredAt: time.Now().UTC(),
		Sandbox:      sb,
		StrictReady:  strict,
		Toolchains:   toolchains,
		LSPs:         lsps,
		Tasks:        tasks,
		Policy: ExecutionPolicy{
			DefaultExecutionMode: ExecutionModeAgentFirst,
			WorkspaceJobsOptIn:   true,
			NetworkDefault:       "deny",
			ReservedOwnerPolicies: map[string]string{
				"dependencyMutation": "DENIED (requires owner-approved dependency-change grant & lockfile diff review)",
				"lifecycleScripts":   "DENIED (npm --ignore-scripts enforced; Rust build.rs/proc-macros/build-dependencies blocked)",
				"rawShellOrPTY":      "DENIED (disabled by default; allowlisted non-shell task profiles only)",
				"registryEgress":     "DENIED (offline/cache-only by default; cold restore requires separate dependency.restore grant + egress proxy)",
				"agentExecution":     "ENFORCED (requires owner-issued scoped grant or active dev_session; default-deny)",
				"trustedPublish":     "DEFERRED (dev execution produces WORKSPACE_SANDBOX_DEV only; trustedForPublish=false)",
			},
			ProposedGrantContract: ProposedGrantContract{
				Status:              "active_enforced",
				ScopeFields:         []string{"actorId", "credentialId", "projectId", "capability", "tasks", "revision", "treeDigest", "expiresAt"},
				MaxTTLSeconds:       900,
				RequiresUserConfirm: true,
				Auditable:           true,
				Revocable:           true,
				Note:                "OWASP/RFC-9700-aligned scoped grant & reusable dev_session enforcement active across HTTP, MCP, and broker.",
			},
		},
	}
}
