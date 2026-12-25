package execbroker

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandboxd"
)

const (
	StatusSupported   = "supported"
	StatusUnavailable = "unavailable"
	StatusBlocked     = "blocked"
)

var (
	ErrPolicyDenied         = errors.New("operation denied by owner policy: requires explicit owner-approved scoped grant")
	ErrUnknownTask          = errors.New("unknown allowlisted task profile")
	ErrSandboxBlocked       = errors.New("strict OS sandbox is required and unavailable on this host")
	ErrToolchainUnavailable = errors.New("required toolchain is unavailable on this host")
	ErrExecutionModeOptIn   = errors.New("workspace execution requires explicit executionMode=workspace_sandbox")
	ErrConcurrencyLimit     = errors.New("sandbox job concurrency limit reached")
	ErrJobNotFound          = errors.New("sandbox job not found")
	ErrMissingLockfile      = errors.New("required manifest or lockfile is missing in committed source")
	ErrLSPUnavailable       = errors.New("language server is unavailable on this host")
)

// ToolProbe describes one discovered compiler, runtime, or language server binary.
type ToolProbe struct {
	Name          string   `json:"name"`
	Language      string   `json:"language"`
	Role          string   `json:"role"` // "toolchain" | "lsp"
	Status        string   `json:"status"`
	Version       string   `json:"version,omitempty"`
	BinaryPath    string   `json:"-"`
	ReadOnlyPaths []string `json:"-"`
	Reason        string   `json:"reason,omitempty"`
}

// TaskProfile defines one allowlisted, non-shell executable+argv job profile.
type TaskProfile struct {
	ID                string   `json:"id"`
	Language          string   `json:"language"`
	Title             string   `json:"title"`
	Category          string   `json:"category"` // "test" | "build" | "check" | "restore"
	Tool              string   `json:"tool"`
	Args              []string `json:"args"`
	RequiredFiles     []string `json:"requiredFiles,omitempty"`
	RequiresLockfile  bool     `json:"requiresLockfile,omitempty"`
	OfflineOnly       bool     `json:"offlineOnly"`
	Status            string   `json:"status"`
	Reason            string   `json:"reason,omitempty"`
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

var baseTaskProfiles = []TaskProfile{
	{
		ID:            "go_test",
		Language:      "go",
		Title:         "Go Test (./...)",
		Category:      "test",
		Tool:          "go",
		Args:          []string{"test", "./..."},
		RequiredFiles: []string{"go.mod"},
		OfflineOnly:   true,
	},
	{
		ID:            "go_build",
		Language:      "go",
		Title:         "Go Build (./...)",
		Category:      "build",
		Tool:          "go",
		Args:          []string{"build", "./..."},
		RequiredFiles: []string{"go.mod"},
		OfflineOnly:   true,
	},
	{
		ID:            "go_vet",
		Language:      "go",
		Title:         "Go Vet (./...)",
		Category:      "check",
		Tool:          "go",
		Args:          []string{"vet", "./..."},
		RequiredFiles: []string{"go.mod"},
		OfflineOnly:   true,
	},
	{
		ID:               "go_mod_download",
		Language:         "go",
		Title:            "Go Module Restore (cache-only)",
		Category:         "restore",
		Tool:             "go",
		Args:             []string{"mod", "download"},
		RequiredFiles:    []string{"go.mod", "go.sum"},
		RequiresLockfile: true,
		OfflineOnly:      true,
	},
	{
		ID:               "cargo_check",
		Language:         "rust",
		Title:            "Cargo Check (offline locked)",
		Category:         "check",
		Tool:             "cargo",
		Args:             []string{"check", "--offline", "--locked"},
		RequiredFiles:    []string{"Cargo.toml", "Cargo.lock"},
		RequiresLockfile: true,
		OfflineOnly:      true,
	},
	{
		ID:               "cargo_test",
		Language:         "rust",
		Title:            "Cargo Test (offline locked)",
		Category:         "test",
		Tool:             "cargo",
		Args:             []string{"test", "--offline", "--locked"},
		RequiredFiles:    []string{"Cargo.toml", "Cargo.lock"},
		RequiresLockfile: true,
		OfflineOnly:      true,
	},
	{
		ID:               "cargo_build",
		Language:         "rust",
		Title:            "Cargo Build (offline locked)",
		Category:         "build",
		Tool:             "cargo",
		Args:             []string{"build", "--offline", "--locked"},
		RequiredFiles:    []string{"Cargo.toml", "Cargo.lock"},
		RequiresLockfile: true,
		OfflineOnly:      true,
	},
	{
		ID:               "cargo_fetch",
		Language:         "rust",
		Title:            "Cargo Fetch (offline locked)",
		Category:         "restore",
		Tool:             "cargo",
		Args:             []string{"fetch", "--offline", "--locked"},
		RequiredFiles:    []string{"Cargo.toml", "Cargo.lock"},
		RequiresLockfile: true,
		OfflineOnly:      true,
	},
	{
		ID:            "node_test",
		Language:      "node",
		Title:         "Node Test Runner",
		Category:      "test",
		Tool:          "node",
		Args:          []string{"--test"},
		RequiredFiles: []string{"package.json"},
		OfflineOnly:   true,
	},
	{
		ID:            "tsc_check",
		Language:      "typescript",
		Title:         "TypeScript Typecheck (--noEmit)",
		Category:      "check",
		Tool:          "tsc",
		Args:          []string{"--noEmit"},
		RequiredFiles: []string{"tsconfig.json"},
		OfflineOnly:   true,
	},
	{
		ID:               "npm_ci",
		Language:         "node",
		Title:            "npm ci (offline, ignore-scripts)",
		Category:         "restore",
		Tool:             "npm",
		Args:             []string{"ci", "--ignore-scripts", "--offline"},
		RequiredFiles:    []string{"package.json", "package-lock.json"},
		RequiresLockfile: true,
		OfflineOnly:      true,
	},
}

var reservedPolicyTasks = map[string]string{
	"go_get":         "adding or upgrading Go dependencies requires owner-approved dependency grant",
	"cargo_add":      "adding or upgrading Cargo crates requires owner-approved dependency grant",
	"npm_install":    "modifying package.json/lockfiles or running npm install scripts requires owner-approved dependency grant",
	"shell":          "raw host or sandbox shell/PTY is reserved and disabled by default",
	"pty":            "interactive PTY is reserved and disabled by default",
	"arbitrary_exec": "arbitrary executables/commands are denied; use allowlisted task profiles",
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

func probeBinary(name, language, role string, extraCandidates []string, args ...string) ToolProbe {
	probe := ToolProbe{
		Name:     name,
		Language: language,
		Role:     role,
		Status:   StatusUnavailable,
	}
	binPath, err := exec.LookPath(name)
	if err != nil {
		for _, cand := range extraCandidates {
			if cand == "" {
				continue
			}
			if info, sErr := os.Stat(cand); sErr == nil && !info.IsDir() {
				binPath = cand
				err = nil
				break
			}
		}
	}
	if err != nil || binPath == "" {
		probe.Reason = name + " not found in PATH"
		return probe
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, binPath, args...)
	var outBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &outBuf
	if runErr := cmd.Run(); runErr != nil {
		msg := strings.TrimSpace(outBuf.String())
		if idx := strings.IndexByte(msg, '\n'); idx >= 0 {
			msg = msg[:idx]
		}
		if msg == "" {
			msg = runErr.Error()
		}
		probe.Reason = name + " unusable: " + msg
		return probe
	}

	ver := strings.TrimSpace(outBuf.String())
	if idx := strings.IndexByte(ver, '\n'); idx >= 0 {
		ver = strings.TrimSpace(ver[:idx])
	}
	probe.Status = StatusSupported
	probe.Version = ver
	probe.BinaryPath = binPath
	probe.ReadOnlyPaths = collectReadOnlyPaths(binPath, name)
	return probe
}

func collectReadOnlyPaths(binPath, name string) []string {
	seen := map[string]bool{}
	add := func(p string) {
		p = filepath.Clean(p)
		if p == "" || p == "/" || p == "." || seen[p] {
			return
		}
		if _, err := os.Stat(p); err == nil {
			seen[p] = true
		}
	}
	add(filepath.Dir(binPath))
	if resolved, err := filepath.EvalSymlinks(binPath); err == nil {
		dir := filepath.Dir(resolved)
		add(dir)
		if filepath.Base(dir) == "bin" {
			add(filepath.Dir(dir))
		}
	}
	if name == "go" {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if out, err := exec.CommandContext(ctx, binPath, "env", "GOROOT").Output(); err == nil {
			add(strings.TrimSpace(string(out)))
		}
	}
	if name == "cargo" || name == "rustc" || name == "rust-analyzer" {
		if rh := strings.TrimSpace(os.Getenv("RUSTUP_HOME")); rh != "" {
			add(rh)
		}
		if ch := strings.TrimSpace(os.Getenv("CARGO_HOME")); ch != "" {
			add(ch)
		}
		if home, err := os.UserHomeDir(); err == nil {
			add(filepath.Join(home, ".rustup"))
			add(filepath.Join(home, ".cargo"))
		}
	}
	paths := make([]string, 0, len(seen))
	for p := range seen {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	return paths
}

func goplsCandidates(goProbe ToolProbe) []string {
	var cands []string
	if goProbe.Status == StatusSupported && goProbe.BinaryPath != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if out, err := exec.CommandContext(ctx, goProbe.BinaryPath, "env", "GOPATH").Output(); err == nil {
			gp := strings.TrimSpace(string(out))
			if gp != "" {
				cands = append(cands, filepath.Join(gp, "bin", "gopls"))
			}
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
	strict := sb.StrictReady()

	goProbe := probeBinary("go", "go", "toolchain", nil, "version")
	goplsProbe := probeBinary("gopls", "go", "lsp", goplsCandidates(goProbe), "version")
	rustcProbe := probeBinary("rustc", "rust", "toolchain", nil, "--version")
	cargoProbe := probeBinary("cargo", "rust", "toolchain", nil, "--version")
	raProbe := probeBinary("rust-analyzer", "rust", "lsp", nil, "--version")
	nodeProbe := probeBinary("node", "node", "toolchain", nil, "--version")
	npmProbe := probeBinary("npm", "node", "toolchain", nil, "--version")
	tscProbe := probeBinary("tsc", "typescript", "toolchain", nil, "--version")
	tsLSPProbe := probeBinary("typescript-language-server", "typescript", "lsp", nil, "--version")

	toolchains := map[string]ToolProbe{
		"go":    goProbe,
		"rustc": rustcProbe,
		"cargo": cargoProbe,
		"node":  nodeProbe,
		"npm":   npmProbe,
		"tsc":   tscProbe,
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
			item.Reason = "strict OS sandbox unavailable: " + sb.BlockedReason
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
			DefaultExecutionMode: "agent_first",
			WorkspaceJobsOptIn:   true,
			NetworkDefault:       "deny",
			ReservedOwnerPolicies: map[string]string{
				"dependencyMutation": "DENIED (requires owner-approved dependency-change grant & lockfile diff review)",
				"lifecycleScripts":   "DENIED (npm --ignore-scripts enforced; build.rs/proc-macros offline-only)",
				"rawShellOrPTY":      "DENIED (disabled by default; allowlisted non-shell task profiles only)",
				"registryEgress":     "DENIED (offline/cache-only by default; registry egress grant reserved for owner)",
				"trustedPublish":     "DEFERRED (dev execution produces WORKSPACE_SANDBOX_DEV only; trustedForPublish=false)",
			},
			ProposedGrantContract: ProposedGrantContract{
				Status:              "proposed_inactive",
				ScopeFields:         []string{"actorId", "projectId", "capability", "taskId", "revision", "expiresAt"},
				MaxTTLSeconds:       900,
				RequiresUserConfirm: true,
				Auditable:           true,
				Revocable:           true,
				Note:                "Proposed minimal backend-enforced grant contract for dependency changes or registry egress; inactive until owner approval.",
			},
		},
	}
}
