package execbroker

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
)

func waitForJobDone(t *testing.T, b *Broker, projectID, jobID string) JobDetail {
	t.Helper()
	deadline := time.Now().Add(45 * time.Second)
	for time.Now().Before(deadline) {
		detail, err := b.GetJob(projectID, jobID, 0)
		if err != nil {
			t.Fatalf("GetJob: %v", err)
		}
		if detail.Done {
			return detail
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("job %s did not finish before deadline", jobID)
	return JobDetail{}
}

func TestDiscoverCapabilitiesTruthful(t *testing.T) {
	caps := DiscoverCapabilities()
	if caps.Policy.DefaultExecutionMode != ExecutionModeAgentFirst {
		t.Fatalf("expected agent_first default, got %q", caps.Policy.DefaultExecutionMode)
	}
	if !caps.Policy.WorkspaceJobsOptIn || caps.Policy.NetworkDefault != "deny" {
		t.Fatalf("unexpected execution policy: %+v", caps.Policy)
	}
	if caps.Policy.ProposedGrantContract.Status != "active_enforced" {
		t.Fatalf("expected active_enforced grant contract, got %+v", caps.Policy.ProposedGrantContract)
	}
	for name, probe := range caps.Toolchains {
		if probe.Status == StatusSupported && probe.Version == "" {
			t.Fatalf("supported toolchain %s missing version", name)
		}
	}
	for name, probe := range caps.LSPs {
		if probe.Status == StatusSupported && probe.Version == "" {
			t.Fatalf("supported lsp %s missing version", name)
		}
	}
}

func TestBrokerDenialsAndPolicy(t *testing.T) {
	ctx := context.Background()
	src := sourcefiles.NewService(t.TempDir(), nil)
	if _, err := src.InitBlank(ctx, "proj-deny", "Deny", "u"); err != nil {
		t.Fatal(err)
	}
	b := NewBroker(src, t.TempDir())
	defer b.Shutdown()

	if _, err := b.StartJob(ctx, "proj-deny", "u", StartJobRequest{
		TaskID:        "go_test",
		ExecutionMode: ExecutionModeAgentFirst,
	}); !errors.Is(err, ErrExecutionModeOptIn) {
		t.Fatalf("expected ErrExecutionModeOptIn, got %v", err)
	}

	for _, denied := range []string{"go_get", "cargo_add", "npm_install", "shell", "pty"} {
		_, err := b.StartJob(ctx, "proj-deny", "u", StartJobRequest{
			TaskID:        denied,
			ExecutionMode: ExecutionModeWorkspaceSandbox,
		})
		if err == nil || !strings.Contains(err.Error(), ErrPolicyDenied.Error()) {
			t.Fatalf("expected ErrPolicyDenied for %s, got %v", denied, err)
		}
	}

	if _, err := b.StartJob(ctx, "proj-deny", "u", StartJobRequest{
		TaskID:        "nonexistent_task",
		ExecutionMode: ExecutionModeWorkspaceSandbox,
	}); !errors.Is(err, ErrUnknownTask) {
		t.Fatalf("expected ErrUnknownTask, got %v", err)
	}

	// Cold restore blocked pending owner registry egress grant; missing manifest/lockfile fails cleanly for offline check
	if _, err := b.StartJob(ctx, "proj-deny", "u", StartJobRequest{
		TaskID:        "go_mod_download",
		ExecutionMode: ExecutionModeWorkspaceSandbox,
	}); !errors.Is(err, ErrPolicyDenied) {
		t.Fatalf("expected ErrPolicyDenied for cold restore go_mod_download, got %v", err)
	}
	if pinsJSON, pErr := BuildHostTrustedPinsJSON("cargo", "rustc"); pErr == nil {
		t.Setenv("MAWAM_TRUSTED_TOOLCHAINS_JSON", pinsJSON)
	}
	caps := DiscoverCapabilities()
	if caps.StrictReady && caps.Toolchains["cargo"].Status == StatusSupported {
		if _, err := b.StartJob(ctx, "proj-deny", "u", StartJobRequest{
			TaskID:         "cargo_check",
			ExecutionMode:  ExecutionModeWorkspaceSandbox,
			IsOwnerSession: true,
		}); !errors.Is(err, ErrMissingLockfile) {
			t.Fatalf("expected ErrMissingLockfile, got %v", err)
		}
	}

	// Strict OS sandbox blocked fails closed (never falls back to host)
	t.Setenv("SANDBOX_DRIVER", "basic")
	t.Setenv("WORKLOAD_REQUIRE_OS_SANDBOX", "true")
	if _, err := b.StartJob(ctx, "proj-deny", "u", StartJobRequest{
		TaskID:        "go_test",
		ExecutionMode: ExecutionModeWorkspaceSandbox,
	}); !errors.Is(err, ErrSandboxBlocked) {
		t.Fatalf("expected ErrSandboxBlocked when basic driver forced, got %v", err)
	}
}

func TestBrokerGoRustNodeSandboxedExecutionAndCacheEviction(t *testing.T) {
	pinsJSON, err := BuildHostTrustedPinsJSON("go", "node", "cargo", "rustc")
	if err != nil {
		t.Fatalf("BuildHostTrustedPinsJSON: %v", err)
	}
	t.Setenv("MAWAM_TRUSTED_TOOLCHAINS_JSON", pinsJSON)

	caps := DiscoverCapabilities()
	if !caps.StrictReady {
		t.Skipf("strict OS sandbox unavailable on host: %s", caps.Sandbox.BlockedReason)
	}
	t.Setenv("MY_SUPER_SECRET_HOST_KEY", "leak-canary-999")

	ctx := context.Background()
	workRoot := t.TempDir()
	src := sourcefiles.NewService(t.TempDir(), nil)
	b := NewBroker(src, workRoot)
	defer b.Shutdown()

	// 1. Go project
	if caps.Toolchains["go"].Status == StatusSupported {
		if _, err := src.InitBlank(ctx, "proj-go", "Go", "u"); err != nil {
			t.Fatal(err)
		}
		_, err := src.ApplyChangeset(ctx, "proj-go", sourcefiles.ChangesetRequest{
			ExpectedRevision: 1,
			Message:          "go files",
			Ops: []sourcefiles.ChangeOp{
				{Op: "upsert", Path: "go.mod", Content: "module example.com/sbtest\n\ngo 1.22\n"},
				{Op: "upsert", Path: "app.go", Content: "package sbtest\nimport \"os\"\nfunc Secret() string { return os.Getenv(\"MY_SUPER_SECRET_HOST_KEY\") }\n"},
				{Op: "upsert", Path: "app_test.go", Content: "package sbtest\nimport \"testing\"\nfunc TestNoHostSecret(t *testing.T) {\n\tif Secret() != \"\" {\n\t\tt.Fatalf(\"leaked host secret: %s\", Secret())\n\t}\n}\n"},
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		job, err := b.StartJob(ctx, "proj-go", "u", StartJobRequest{
			TaskID:         "go_test",
			ExecutionMode:  ExecutionModeWorkspaceSandbox,
			IsOwnerSession: true,
		})
		if err != nil {
			t.Fatalf("StartJob go_test: %v", err)
		}
		detail := waitForJobDone(t, b, "proj-go", job.ID)
		if detail.Job.Status != "succeeded" || detail.Job.ExitCode != 0 {
			t.Fatalf("go_test failed: status=%s exit=%d err=%s output=%s", detail.Job.Status, detail.Job.ExitCode, detail.Job.Error, detail.Output)
		}
		if detail.Job.Provenance != ProvenanceWorkspaceSandboxDev || detail.Job.TrustedForPublish {
			t.Fatalf("unexpected provenance: %+v", detail.Job)
		}
		if strings.Contains(detail.Output, "leak-canary-999") || strings.Contains(detail.Output, workRoot) {
			t.Fatalf("output leaked secret or host workRoot: %s", detail.Output)
		}

		// Cache eviction + rebuild
		if err := b.EvictProjectCache("proj-go"); err != nil {
			t.Fatalf("EvictProjectCache: %v", err)
		}
		if _, err := os.Stat(filepath.Join(workRoot, "caches", "proj-go")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("expected cache dir removed, got %v", err)
		}
		job2, err := b.StartJob(ctx, "proj-go", "u", StartJobRequest{
			TaskID:         "go_vet",
			ExecutionMode:  ExecutionModeWorkspaceSandbox,
			IsOwnerSession: true,
		})
		if err != nil {
			t.Fatalf("StartJob go_vet after cache eviction: %v", err)
		}
		if d2 := waitForJobDone(t, b, "proj-go", job2.ID); d2.Job.Status != "succeeded" {
			t.Fatalf("go_vet failed after cache eviction: %+v output=%s", d2.Job, d2.Output)
		}
	}

	// 2. Node.js project
	if caps.Toolchains["node"].Status == StatusSupported {
		if _, err := src.InitBlank(ctx, "proj-node", "Node", "u"); err != nil {
			t.Fatal(err)
		}
		_, err := src.ApplyChangeset(ctx, "proj-node", sourcefiles.ChangesetRequest{
			ExpectedRevision: 1,
			Message:          "node files",
			Ops: []sourcefiles.ChangeOp{
				{Op: "upsert", Path: "package.json", Content: "{\"name\":\"sb-node\",\"type\":\"module\"}\n"},
				{Op: "upsert", Path: "app.test.mjs", Content: "import test from 'node:test';\nimport assert from 'node:assert/strict';\ntest('no host secret', () => {\n  assert.equal(process.env.MY_SUPER_SECRET_HOST_KEY ?? '', '');\n});\n"},
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		job, err := b.StartJob(ctx, "proj-node", "u", StartJobRequest{
			TaskID:         "node_test",
			ExecutionMode:  ExecutionModeWorkspaceSandbox,
			IsOwnerSession: true,
		})
		if err != nil {
			t.Fatalf("StartJob node_test: %v", err)
		}
		detail := waitForJobDone(t, b, "proj-node", job.ID)
		if detail.Job.Status != "succeeded" || detail.Job.ExitCode != 0 {
			t.Fatalf("node_test failed: status=%s exit=%d err=%s output=%s", detail.Job.Status, detail.Job.ExitCode, detail.Job.Error, detail.Output)
		}
	}

	// 3. Rust offline zero-dep Cargo project
	if caps.Toolchains["cargo"].Status == StatusSupported && caps.Toolchains["rustc"].Status == StatusSupported {
		if _, err := src.InitBlank(ctx, "proj-rust", "Rust", "u"); err != nil {
			t.Fatal(err)
		}
		cargoLock := "# This file is automatically @generated by Cargo.\nversion = 3\n\n[[package]]\nname = \"sbrust\"\nversion = \"0.1.0\"\n"
		_, err := src.ApplyChangeset(ctx, "proj-rust", sourcefiles.ChangesetRequest{
			ExpectedRevision: 1,
			Message:          "rust files",
			Ops: []sourcefiles.ChangeOp{
				{Op: "upsert", Path: "Cargo.toml", Content: "[package]\nname = \"sbrust\"\nversion = \"0.1.0\"\nedition = \"2021\"\n"},
				{Op: "upsert", Path: "Cargo.lock", Content: cargoLock},
				{Op: "upsert", Path: "src/lib.rs", Content: "pub fn add(a: i32, b: i32) -> i32 { a + b }\n#[cfg(test)]\nmod tests {\n    #[test]\n    fn it_works() { assert_eq!(super::add(2, 3), 5); }\n}\n"},
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		job, err := b.StartJob(ctx, "proj-rust", "u", StartJobRequest{
			TaskID:         "cargo_test",
			ExecutionMode:  ExecutionModeWorkspaceSandbox,
			IsOwnerSession: true,
		})
		if err != nil {
			t.Fatalf("StartJob cargo_test: %v", err)
		}
		detail := waitForJobDone(t, b, "proj-rust", job.ID)
		if detail.Job.Status != "succeeded" || detail.Job.ExitCode != 0 {
			t.Fatalf("cargo_test failed: status=%s exit=%d err=%s output=%s", detail.Job.Status, detail.Job.ExitCode, detail.Job.Error, detail.Output)
		}
	}
}

func TestBrokerCancellation(t *testing.T) {
	pinsJSON, err := BuildHostTrustedPinsJSON("go")
	if err != nil {
		t.Fatalf("BuildHostTrustedPinsJSON: %v", err)
	}
	t.Setenv("MAWAM_TRUSTED_TOOLCHAINS_JSON", pinsJSON)

	caps := DiscoverCapabilities()
	if !caps.StrictReady || caps.Toolchains["go"].Status != StatusSupported {
		t.Skip("strict sandbox or Go toolchain unavailable")
	}
	ctx := context.Background()
	src := sourcefiles.NewService(t.TempDir(), nil)
	if _, err := src.InitBlank(ctx, "proj-cancel", "Cancel", "u"); err != nil {
		t.Fatal(err)
	}
	_, err = src.ApplyChangeset(ctx, "proj-cancel", sourcefiles.ChangesetRequest{
		ExpectedRevision: 1,
		Message:          "slow test",
		Ops: []sourcefiles.ChangeOp{
			{Op: "upsert", Path: "go.mod", Content: "module example.com/slow\n\ngo 1.22\n"},
			{Op: "upsert", Path: "slow_test.go", Content: "package slow\nimport (\"testing\"; \"time\")\nfunc TestSlow(t *testing.T) { time.Sleep(10 * time.Second) }\n"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	b := NewBroker(src, t.TempDir())
	defer b.Shutdown()
	job, err := b.StartJob(ctx, "proj-cancel", "u", StartJobRequest{
		TaskID:         "go_test",
		ExecutionMode:  ExecutionModeWorkspaceSandbox,
		IsOwnerSession: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.CancelJob("proj-cancel", job.ID, "other-user", "session:other-user", false); !errors.Is(err, ErrPolicyDenied) {
		t.Fatalf("expected ErrPolicyDenied for cross-actor cancel, got %v", err)
	}
	if _, err := b.CancelJob("proj-cancel", job.ID, "u", "session:u", false); err != nil {
		t.Fatalf("CancelJob: %v", err)
	}
	detail := waitForJobDone(t, b, "proj-cancel", job.ID)
	if detail.Job.Status != "canceled" {
		t.Fatalf("expected canceled status, got %s (exit=%d)", detail.Job.Status, detail.Job.ExitCode)
	}
}

func TestStrictAdmissionIgnoresLegacyUnsafeOverrides(t *testing.T) {
	t.Setenv("WORKLOAD_ALLOW_UNSAFE_BASIC", "true")
	t.Setenv("WORKLOAD_REQUIRE_OS_SANDBOX", "false")
	t.Setenv("SANDBOX_DRIVER", "basic")

	caps := DiscoverCapabilities()
	if caps.StrictReady {
		t.Fatalf("expected StrictReady=false when basic driver selected despite legacy overrides")
	}
	ctx := context.Background()
	src := sourcefiles.NewService(t.TempDir(), nil)
	if _, err := src.InitBlank(ctx, "proj-unsafe", "Unsafe", "u"); err != nil {
		t.Fatal(err)
	}
	b := NewBroker(src, t.TempDir())
	defer b.Shutdown()
	if _, err := b.StartJob(ctx, "proj-unsafe", "u", StartJobRequest{
		TaskID:        "go_test",
		ExecutionMode: ExecutionModeWorkspaceSandbox,
	}); !errors.Is(err, ErrSandboxBlocked) {
		t.Fatalf("expected ErrSandboxBlocked despite legacy overrides, got %v", err)
	}
}

func TestRustBuildScriptAndProcMacroDenied(t *testing.T) {
	pinsJSON, err := BuildHostTrustedPinsJSON("cargo", "rustc")
	if err != nil {
		t.Fatalf("BuildHostTrustedPinsJSON: %v", err)
	}
	t.Setenv("MAWAM_TRUSTED_TOOLCHAINS_JSON", pinsJSON)
	caps := DiscoverCapabilities()
	if !caps.StrictReady || caps.Toolchains["cargo"].Status != StatusSupported {
		t.Skip("strict sandbox or cargo unavailable")
	}
	ctx := context.Background()
	src := sourcefiles.NewService(t.TempDir(), nil)
	b := NewBroker(src, t.TempDir())
	defer b.Shutdown()

	cargoLock := "# This file is automatically @generated by Cargo.\nversion = 3\n\n[[package]]\nname = \"bad\"\nversion = \"0.1.0\"\n"
	if _, err := src.InitBlank(ctx, "proj-buildrs", "BuildRS", "u"); err != nil {
		t.Fatal(err)
	}
	_, err = src.ApplyChangeset(ctx, "proj-buildrs", sourcefiles.ChangesetRequest{
		ExpectedRevision: 1,
		Message:          "build.rs",
		Ops: []sourcefiles.ChangeOp{
			{Op: "upsert", Path: "Cargo.toml", Content: "[package]\nname = \"bad\"\nversion = \"0.1.0\"\nedition = \"2021\"\n"},
			{Op: "upsert", Path: "Cargo.lock", Content: cargoLock},
			{Op: "upsert", Path: "build.rs", Content: "fn main() {}\n"},
			{Op: "upsert", Path: "src/lib.rs", Content: "pub fn x() {}\n"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.StartJob(ctx, "proj-buildrs", "u", StartJobRequest{
		TaskID:         "cargo_test",
		ExecutionMode:  ExecutionModeWorkspaceSandbox,
		IsOwnerSession: true,
	}); !errors.Is(err, ErrPolicyDenied) {
		t.Fatalf("expected ErrPolicyDenied for build.rs, got %v", err)
	}

	if _, err := src.InitBlank(ctx, "proj-procmacro", "ProcMacro", "u"); err != nil {
		t.Fatal(err)
	}
	_, err = src.ApplyChangeset(ctx, "proj-procmacro", sourcefiles.ChangesetRequest{
		ExpectedRevision: 1,
		Message:          "proc-macro",
		Ops: []sourcefiles.ChangeOp{
			{Op: "upsert", Path: "Cargo.toml", Content: "[package]\nname = \"bad\"\nversion = \"0.1.0\"\n[lib]\nproc-macro = true\n"},
			{Op: "upsert", Path: "Cargo.lock", Content: cargoLock},
			{Op: "upsert", Path: "src/lib.rs", Content: "pub fn x() {}\n"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.StartJob(ctx, "proj-procmacro", "u", StartJobRequest{
		TaskID:         "cargo_check",
		ExecutionMode:  ExecutionModeWorkspaceSandbox,
		IsOwnerSession: true,
	}); !errors.Is(err, ErrPolicyDenied) {
		t.Fatalf("expected ErrPolicyDenied for proc-macro, got %v", err)
	}
}

func TestAtomicConcurrencyAndActiveCacheProtection(t *testing.T) {
	pinsJSON, err := BuildHostTrustedPinsJSON("go")
	if err != nil {
		t.Fatalf("BuildHostTrustedPinsJSON: %v", err)
	}
	t.Setenv("MAWAM_TRUSTED_TOOLCHAINS_JSON", pinsJSON)
	caps := DiscoverCapabilities()
	if !caps.StrictReady || caps.Toolchains["go"].Status != StatusSupported {
		t.Skip("strict sandbox or Go unavailable")
	}
	ctx := context.Background()
	src := sourcefiles.NewService(t.TempDir(), nil)
	if _, err := src.InitBlank(ctx, "proj-conc", "Conc", "u"); err != nil {
		t.Fatal(err)
	}
	_, err = src.ApplyChangeset(ctx, "proj-conc", sourcefiles.ChangesetRequest{
		ExpectedRevision: 1,
		Message:          "slow test",
		Ops: []sourcefiles.ChangeOp{
			{Op: "upsert", Path: "go.mod", Content: "module example.com/conc\n\ngo 1.22\n"},
			{Op: "upsert", Path: "slow_test.go", Content: "package conc\nimport (\"testing\"; \"time\")\nfunc TestSlow(t *testing.T) { time.Sleep(5 * time.Second) }\n"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	workRoot := t.TempDir()
	b := NewBroker(src, workRoot)
	defer b.Shutdown()

	j1, err := b.StartJob(ctx, "proj-conc", "u", StartJobRequest{TaskID: "go_test", ExecutionMode: ExecutionModeWorkspaceSandbox, IsOwnerSession: true})
	if err != nil {
		t.Fatal(err)
	}
	j2, err := b.StartJob(ctx, "proj-conc", "u", StartJobRequest{TaskID: "go_test", ExecutionMode: ExecutionModeWorkspaceSandbox, IsOwnerSession: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.StartJob(ctx, "proj-conc", "u", StartJobRequest{TaskID: "go_test", ExecutionMode: ExecutionModeWorkspaceSandbox, IsOwnerSession: true}); !errors.Is(err, ErrConcurrencyLimit) {
		t.Fatalf("expected ErrConcurrencyLimit on 3rd concurrent project job, got %v", err)
	}
	if err := b.EvictProjectCache("proj-conc"); !errors.Is(err, ErrCacheInUse) {
		t.Fatalf("expected ErrCacheInUse while jobs active, got %v", err)
	}

	_, _ = b.CancelJob("proj-conc", j1.ID, "u", "", true)
	_, _ = b.CancelJob("proj-conc", j2.ID, "u", "", true)
	_ = waitForJobDone(t, b, "proj-conc", j1.ID)
	_ = waitForJobDone(t, b, "proj-conc", j2.ID)

	if err := b.EvictProjectCache("proj-conc"); err != nil {
		t.Fatalf("expected EvictProjectCache to succeed after completion: %v", err)
	}
}

func TestTrustedToolchainPinsAndSemanticPolicyAndQuota(t *testing.T) {
	// 1. Invalid pin config (forbidden $HOME root) fails closed without PATH fallback
	home, _ := os.UserHomeDir()
	t.Setenv("MAWAM_TRUSTED_TOOLCHAINS_JSON", `{"go":{"binaryPath":"/usr/bin/go","expectedSha256":"`+strings.Repeat("a", 64)+`","approvedRoots":["`+home+`"]}}`)
	capsBad := DiscoverCapabilities()
	if capsBad.Toolchains["go"].Status != StatusBlocked {
		t.Fatalf("expected go blocked for invalid pin root $HOME, got %+v", capsBad.Toolchains["go"])
	}

	// 2. SHA-256 mismatch fails closed without PATH fallback
	t.Setenv("MAWAM_TRUSTED_TOOLCHAINS_JSON", `{"go":{"binaryPath":"/bin/true","expectedSha256":"`+strings.Repeat("0", 64)+`","approvedRoots":["/bin"]}}`)
	capsMismatch := DiscoverCapabilities()
	if capsMismatch.Toolchains["go"].Status != StatusBlocked {
		t.Fatalf("expected go blocked on SHA-256 mismatch, got %+v", capsMismatch.Toolchains["go"])
	}
	t.Setenv("MAWAM_TRUSTED_TOOLCHAINS_JSON", "")

	// 3. Semantic Rust policy: .cargo/config.toml and external Cargo.lock source denied
	work := t.TempDir()
	_ = os.MkdirAll(filepath.Join(work, ".cargo"), 0o750)
	_ = os.WriteFile(filepath.Join(work, ".cargo", "config.toml"), []byte("[build]\nrustflags = []\n"), 0o600)
	if err := enforceLanguagePolicy(TaskProfile{Language: "rust"}, work); !errors.Is(err, ErrPolicyDenied) {
		t.Fatalf("expected ErrPolicyDenied for .cargo/config.toml, got %v", err)
	}
	_ = os.RemoveAll(filepath.Join(work, ".cargo"))
	_ = os.WriteFile(filepath.Join(work, "Cargo.lock"), []byte("[[package]]\nname=\"ext\"\nsource=\"registry+https://github.com/rust-lang/crates.io-index\"\n"), 0o600)
	if err := enforceLanguagePolicy(TaskProfile{Language: "rust"}, work); !errors.Is(err, ErrPolicyDenied) {
		t.Fatalf("expected ErrPolicyDenied for external Cargo.lock source, got %v", err)
	}

	// 4. Active storage quota fails closed without evicting active data
	cc := NewCacheCoordinator(t.TempDir())
	cc.SetMaxBytesForTest(10)
	cacheDir := filepath.Join(cc.workRoot, "caches", "p-quota")
	_ = os.MkdirAll(cacheDir, 0o750)
	_ = os.WriteFile(filepath.Join(cacheDir, "blob.bin"), []byte("0123456789abcdef"), 0o600)
	if err := cc.CheckQuota("p-quota"); !errors.Is(err, ErrStorageQuotaExceeded) {
		t.Fatalf("expected ErrStorageQuotaExceeded, got %v", err)
	}
}
