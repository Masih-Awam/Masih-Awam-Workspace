package execbroker

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
)

func TestMandatoryTrustedPinsAndPreExecDigestCheck(t *testing.T) {
	caps := DiscoverCapabilities()
	if !caps.StrictReady {
		t.Skipf("strict OS sandbox unavailable: %s", caps.Sandbox.BlockedReason)
	}

	// 1. Without MAWAM_TRUSTED_TOOLCHAINS_JSON, StartJob fails with ErrToolchainUntrusted even if PATH has go.
	t.Setenv("MAWAM_TRUSTED_TOOLCHAINS_JSON", "")
	t.Setenv("MAWAM_TRUSTED_TOOLCHAINS_FILE", "")
	ctx := context.Background()
	src := sourcefiles.NewService(t.TempDir(), nil)
	if _, err := src.InitBlank(ctx, "proj-untrusted", "Untrusted", "u"); err != nil {
		t.Fatal(err)
	}
	if _, err := src.ApplyChangeset(ctx, "proj-untrusted", sourcefiles.ChangesetRequest{
		ExpectedRevision: 1,
		Message:          "go mod",
		Ops: []sourcefiles.ChangeOp{
			{Op: "upsert", Path: "go.mod", Content: "module example.com/u\n\ngo 1.22\n"},
		},
	}); err != nil {
		t.Fatal(err)
	}
	b := NewBroker(src, t.TempDir())
	defer b.Shutdown()
	if _, err := b.StartJob(ctx, "proj-untrusted", "u", StartJobRequest{
		TaskID:         "go_test",
		ExecutionMode:  ExecutionModeWorkspaceSandbox,
		IsOwnerSession: true,
	}); !errors.Is(err, ErrToolchainUntrusted) {
		t.Fatalf("expected ErrToolchainUntrusted without pins, got %v", err)
	}

	// 2. With a synthetic executable whose SHA-256 does not match ExpectedSHA256,
	// DiscoverCapabilities blocks it AND the binary is NEVER executed (marker file untouched).
	binDir := t.TempDir()
	marker := filepath.Join(t.TempDir(), "should-not-run.marker")
	fakeBin := filepath.Join(binDir, "go")
	script := "#!/bin/sh\ntouch " + marker + "\necho 'go version go1.22.0 linux/amd64'\n"
	if err := os.WriteFile(fakeBin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	pinsRaw, err := json.Marshal(map[string]TrustedToolchainPin{
		"go": {
			BinaryPath:     fakeBin,
			ExpectedSHA256: strings.Repeat("f", 64),
			ApprovedRoots:  []string{binDir},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("MAWAM_TRUSTED_TOOLCHAINS_JSON", string(pinsRaw))
	c2 := DiscoverCapabilities()
	if c2.Toolchains["go"].Status != StatusBlocked || !strings.Contains(c2.Toolchains["go"].Reason, "SHA-256 mismatch") {
		t.Fatalf("expected blocked SHA-256 mismatch, got %+v", c2.Toolchains["go"])
	}
	if _, statErr := os.Stat(marker); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("expected probe binary NOT to execute on SHA-256 mismatch, but marker exists: %v", statErr)
	}
}

func TestConservativeCargoTomlAndTSConfigPolicy(t *testing.T) {
	badCargoTomls := []struct {
		name string
		body string
	}{
		{"unknown_workspace", "[workspace]\nmembers = [\"a\"]\n[package]\nname = \"x\"\nversion = \"0.1.0\"\n"},
		{"unknown_target_section", "[package]\nname = \"x\"\nversion = \"0.1.0\"\n[target.'cfg(unix)'.dependencies]\n"},
		{"inline_table", "[package]\nname = \"x\"\nversion = \"0.1.0\"\n[dependencies]\nfoo = { path = \"../evil\" }\n"},
		{"multiline_string", "[package]\nname = \"\"\"x\n\"\"\"\nversion = \"0.1.0\"\n"},
		{"dotted_key_build", "[package]\npackage.build = \"evil.rs\"\nname = \"x\"\nversion = \"0.1.0\"\n"},
		{"escaped_key", "[package]\n\"bu\\u0069ld\" = \"evil.rs\"\nname = \"x\"\nversion = \"0.1.0\"\n"},
		{"malformed_toml", "[package\nname = \"x\"\n"},
	}
	for _, tc := range badCargoTomls {
		if reason := validateCargoTomlSemantic(tc.body); reason == "" {
			t.Fatalf("case %s: expected validateCargoTomlSemantic denial, got empty reason", tc.name)
		}
	}

	badTSConfigs := []struct {
		name string
		body string
	}{
		{"extends", `{"extends": "./evil.json", "compilerOptions": {"strict": true}}`},
		{"typeAcquisition", `{"typeAcquisition": {"enable": true}}`},
		{"plugins", `{"compilerOptions": {"plugins": [{"name": "evil-plugin"}]}}`},
		{"unparseable", `{"compilerOptions": `},
	}
	for _, tc := range badTSConfigs {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "tsconfig.json"), []byte(tc.body), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := enforceLSPWorkspacePolicy("typescript", dir); !errors.Is(err, ErrPolicyDenied) {
			t.Fatalf("tsconfig case %s: expected ErrPolicyDenied, got %v", tc.name, err)
		}
	}
}

func TestActiveRunningWorkloadStorageQuota(t *testing.T) {
	pinsJSON, err := BuildHostTrustedPinsJSON("node")
	if err != nil {
		t.Fatalf("BuildHostTrustedPinsJSON: %v", err)
	}
	t.Setenv("MAWAM_TRUSTED_TOOLCHAINS_JSON", pinsJSON)

	caps := DiscoverCapabilities()
	if !caps.StrictReady || caps.Toolchains["node"].Status != StatusSupported {
		t.Skip("strict OS sandbox or Node toolchain unavailable on host")
	}
	if !caps.Sandbox.StorageQuotaIsolation {
		t.Skip("bwrap tmpfs --size storage quota isolation unavailable on host")
	}

	ctx := context.Background()
	src := sourcefiles.NewService(t.TempDir(), nil)
	if _, err := src.InitBlank(ctx, "proj-quota-live", "QuotaLive", "u"); err != nil {
		t.Fatal(err)
	}
	if _, err := src.ApplyChangeset(ctx, "proj-quota-live", sourcefiles.ChangesetRequest{
		ExpectedRevision: 1,
		Message:          "write 2MB in sandbox-rw",
		Ops: []sourcefiles.ChangeOp{
			{Op: "upsert", Path: "package.json", Content: "{\"name\":\"q\",\"type\":\"module\"}\n"},
			{Op: "upsert", Path: "quota.test.mjs", Content: "import fs from 'node:fs';\nimport test from 'node:test';\ntest('exceed 1MiB quota', () => {\n  fs.writeFileSync('/sandbox-rw/tmp/big.bin', Buffer.alloc(2 * 1024 * 1024));\n});\n"},
		},
	}); err != nil {
		t.Fatal(err)
	}

	b := NewBroker(src, t.TempDir())
	defer b.Shutdown()
	b.SetActiveQuotaBytesForTest(1024 * 1024) // 1 MiB

	job, err := b.StartJob(ctx, "proj-quota-live", "u", StartJobRequest{
		TaskID:         "node_test",
		ExecutionMode:  ExecutionModeWorkspaceSandbox,
		IsOwnerSession: true,
	})
	if err != nil {
		t.Fatalf("StartJob: %v", err)
	}
	detail := waitForJobDone(t, b, "proj-quota-live", job.ID)
	if detail.Job.Status == "succeeded" || detail.Job.ExitCode == 0 {
		t.Fatalf("expected job writing 2MiB into 1MiB tmpfs to fail with ENOSPC, got status=%s output=%s", detail.Job.Status, detail.Output)
	}
	if !strings.Contains(strings.ToLower(detail.Output), "enospc") && !strings.Contains(strings.ToLower(detail.Output), "no space left") {
		t.Fatalf("expected ENOSPC / no space left on device in output, got: %s", detail.Output)
	}
}

func TestGrantConcurrentSingleShotAndInFlightRevoke(t *testing.T) {
	ctx := context.Background()
	workRoot := t.TempDir()
	gs := NewGrantStore(workRoot, nil)

	// 1. Concurrent AcquireAdmission on one single_shot grant -> exactly 1 succeeds.
	g, err := gs.Issue(ctx, "owner", IssueGrantRequest{
		Kind:         GrantKindSingleShot,
		ActorID:      "agent-1",
		CredentialID: "mcp:tok-1",
		ProjectID:    "p1",
		Capability:   CapabilitySandboxDev,
		Tasks:        []string{"go_test"},
		Revision:     3,
		TreeDigest:   "dig-3",
		TTLSeconds:   60,
	})
	if err != nil {
		t.Fatal(err)
	}

	const workers = 8
	var wg sync.WaitGroup
	wg.Add(workers)
	successes := make(chan *AdmissionLease, workers)
	for i := 0; i < workers; i++ {
		go func() {
			defer wg.Done()
			lease, aErr := gs.AcquireAdmission(ctx, AuthorizeGrantRequest{
				GrantID:           g.ID,
				ActorID:           "agent-1",
				CredentialID:      "mcp:tok-1",
				ProjectID:         "p1",
				Capability:        CapabilitySandboxDev,
				TaskID:            "go_test",
				ExecutionLocation: ExecutionModeWorkspaceSandbox,
				Revision:          3,
				TreeDigest:        "dig-3",
			})
			if aErr == nil && lease != nil {
				successes <- lease
			}
		}()
	}
	wg.Wait()
	close(successes)
	if len(successes) != 1 {
		t.Fatalf("expected exactly 1 concurrent single_shot admission to succeed, got %d", len(successes))
	}
	for l := range successes {
		if rel, rErr := l.BindCancel(func() {}); rErr == nil && rel != nil {
			rel()
		}
	}

	// 2. Credential mismatch and checked-out revision mismatch rejected
	g2, err := gs.Issue(ctx, "owner", IssueGrantRequest{
		Kind:         GrantKindSingleShot,
		ActorID:      "agent-1",
		CredentialID: "mcp:tok-1",
		ProjectID:    "p1",
		Capability:   CapabilitySandboxDev,
		Tasks:        []string{"go_test"},
		Revision:     3,
		TreeDigest:   "dig-3",
		TTLSeconds:   60,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := gs.AcquireAdmission(ctx, AuthorizeGrantRequest{
		GrantID:           g2.ID,
		ActorID:           "agent-1",
		CredentialID:      "mcp:tok-OTHER",
		ProjectID:         "p1",
		Capability:        CapabilitySandboxDev,
		TaskID:            "go_test",
		ExecutionLocation: ExecutionModeWorkspaceSandbox,
		Revision:          3,
		TreeDigest:        "dig-3",
	}); !errors.Is(err, ErrPolicyDenied) {
		t.Fatalf("expected credential mismatch denial, got %v", err)
	}
	if _, err := gs.AcquireAdmission(ctx, AuthorizeGrantRequest{
		GrantID:           g2.ID,
		ActorID:           "agent-1",
		CredentialID:      "mcp:tok-1",
		ProjectID:         "p1",
		Capability:        CapabilitySandboxDev,
		TaskID:            "go_test",
		ExecutionLocation: ExecutionModeWorkspaceSandbox,
		Revision:          4,
		TreeDigest:        "dig-4",
	}); !errors.Is(err, ErrPolicyDenied) {
		t.Fatalf("expected revision mismatch denial, got %v", err)
	}

	// 3. In-flight Revoke cancels active BindCancel lease immediately
	sess, err := gs.Issue(ctx, "owner", IssueGrantRequest{
		Kind:         GrantKindDevSession,
		ActorID:      "agent-1",
		CredentialID: "mcp:tok-1",
		ProjectID:    "p1",
		Capability:   CapabilitySandboxDev,
		Tasks:        []string{"go_test"},
		TTLSeconds:   60,
	})
	if err != nil {
		t.Fatal(err)
	}
	lease, err := gs.AcquireAdmission(ctx, AuthorizeGrantRequest{
		GrantID:           sess.ID,
		ActorID:           "agent-1",
		CredentialID:      "mcp:tok-1",
		ProjectID:         "p1",
		Capability:        CapabilitySandboxDev,
		TaskID:            "go_test",
		ExecutionLocation: ExecutionModeWorkspaceSandbox,
		Revision:          4,
		TreeDigest:        "dig-4",
	})
	if err != nil {
		t.Fatal(err)
	}
	jobCtx, cancel := context.WithCancel(ctx)
	releaseLease, bErr := lease.BindCancel(cancel)
	if bErr != nil {
		t.Fatalf("BindCancel: %v", bErr)
	}
	defer releaseLease()
	if _, err := gs.Revoke(ctx, "owner", "p1", sess.ID, "revoke active"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-jobCtx.Done():
	case <-time.After(time.Second):
		t.Fatal("expected Revoke to cancel active bound lease context")
	}

	// 4. Empty caller credentialId rejected even when grant exists
	if _, err := gs.AcquireAdmission(ctx, AuthorizeGrantRequest{
		GrantID:           g2.ID,
		ActorID:           "agent-1",
		CredentialID:      "",
		ProjectID:         "p1",
		Capability:        CapabilitySandboxDev,
		TaskID:            "go_test",
		ExecutionLocation: ExecutionModeWorkspaceSandbox,
		Revision:          3,
		TreeDigest:        "dig-3",
	}); !errors.Is(err, ErrPolicyDenied) {
		t.Fatalf("expected empty credentialId denial, got %v", err)
	}

	// 5. Corrupt grants.json fails closed with ErrCorruptGrantStore
	corruptRoot := t.TempDir()
	if err := os.MkdirAll(filepath.Join(corruptRoot, "grants"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(corruptRoot, "grants", "grants.json"), []byte("{not-json"), 0o600); err != nil {
		t.Fatal(err)
	}
	gsCorrupt := NewGrantStore(corruptRoot, nil)
	if _, err := gsCorrupt.Issue(ctx, "owner", IssueGrantRequest{
		Kind:         GrantKindDevSession,
		ActorID:      "agent-1",
		CredentialID: "mcp:tok-1",
		ProjectID:    "p1",
		Capability:   CapabilitySandboxDev,
		Tasks:        []string{"go_test"},
	}); !errors.Is(err, ErrCorruptGrantStore) {
		t.Fatalf("expected ErrCorruptGrantStore on corrupt store, got %v", err)
	}

	// 6. Audit write failure fails closed (denies admission), and Revoke still cancels active leases on persistence error
	auditFailRoot := t.TempDir()
	gsAudit := NewGrantStore(auditFailRoot, nil)
	gAud, err := gsAudit.Issue(ctx, "owner", IssueGrantRequest{
		Kind:         GrantKindDevSession,
		ActorID:      "agent-1",
		CredentialID: "mcp:tok-1",
		ProjectID:    "p1",
		Capability:   CapabilitySandboxDev,
		Tasks:        []string{"go_test"},
		TTLSeconds:   60,
	})
	if err != nil {
		t.Fatal(err)
	}
	leaseAud, err := gsAudit.AcquireAdmission(ctx, AuthorizeGrantRequest{
		GrantID:      gAud.ID,
		ActorID:      "agent-1",
		CredentialID: "mcp:tok-1",
		ProjectID:    "p1",
		Capability:   CapabilitySandboxDev,
		TaskID:       "go_test",
	})
	if err != nil {
		t.Fatal(err)
	}
	audCtx, audCancel := context.WithCancel(ctx)
	relAud, bErr := leaseAud.BindCancel(audCancel)
	if bErr != nil {
		t.Fatal(bErr)
	}
	defer relAud()
	// Corrupt audit path by replacing audit.jsonl with a directory so appendAuditLocked fails
	_ = os.Remove(filepath.Join(auditFailRoot, "grants", "audit.jsonl"))
	if err := os.MkdirAll(filepath.Join(auditFailRoot, "grants", "audit.jsonl"), 0o750); err != nil {
		t.Fatal(err)
	}
	if _, err := gsAudit.AcquireAdmission(ctx, AuthorizeGrantRequest{
		GrantID:      gAud.ID,
		ActorID:      "agent-1",
		CredentialID: "mcp:tok-1",
		ProjectID:    "p1",
		Capability:   CapabilitySandboxDev,
		TaskID:       "go_test",
	}); err == nil {
		t.Fatal("expected AcquireAdmission to fail closed when audit log cannot be written")
	}
	// Even when audit write fails on Revoke, active lease is still canceled immediately
	_, _ = gsAudit.Revoke(ctx, "owner", "p1", gAud.ID, "revoke under fault")
	select {
	case <-audCtx.Done():
	case <-time.After(time.Second):
		t.Fatal("expected Revoke to cancel active lease even when audit persistence fails")
	}
}

func TestLSPReuseRejectsRevokedOrDifferentGrant(t *testing.T) {
	pinsJSON, err := BuildHostTrustedPinsJSON("go", "gopls")
	if err != nil {
		t.Fatalf("BuildHostTrustedPinsJSON: %v", err)
	}
	t.Setenv("MAWAM_TRUSTED_TOOLCHAINS_JSON", pinsJSON)
	caps := DiscoverCapabilities()
	if !caps.StrictReady || caps.LSPs["gopls"].Status != StatusSupported {
		t.Skip("strict OS sandbox or gopls unavailable")
	}

	ctx := context.Background()
	workRoot := t.TempDir()
	src := sourcefiles.NewService(t.TempDir(), nil)
	if _, err := src.InitBlank(ctx, "proj-lsp-reuse", "LSPReuse", "u"); err != nil {
		t.Fatal(err)
	}
	if _, err := src.ApplyChangeset(ctx, "proj-lsp-reuse", sourcefiles.ChangesetRequest{
		ExpectedRevision: 1,
		Message:          "go mod",
		Ops: []sourcefiles.ChangeOp{
			{Op: "upsert", Path: "go.mod", Content: "module example.com/reuse\n\ngo 1.22\n"},
			{Op: "upsert", Path: "main.go", Content: "package main\nfunc main() {}\n"},
		},
	}); err != nil {
		t.Fatal(err)
	}
	gs := NewGrantStore(workRoot, nil)
	m := NewLSPManager(src, workRoot, NewCacheCoordinator(workRoot))
	m.SetGrants(gs)
	defer m.Shutdown()

	g1, err := gs.Issue(ctx, "u", IssueGrantRequest{
		Kind:         GrantKindDevSession,
		ActorID:      "u",
		CredentialID: "mcp:tok-1",
		ProjectID:    "proj-lsp-reuse",
		Capability:   CapabilitySandboxDev,
		Tasks:        []string{"lsp"},
		TTLSeconds:   120,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.Diagnostics(ctx, "u", "mcp:tok-1", "proj-lsp-reuse", "go", "main.go", "package main\nfunc main() {}\n", false, g1.ID); err != nil {
		t.Fatalf("Diagnostics with g1: %v", err)
	}
	// Requesting reuse with a different invalid grantID must not silently reuse g1's session
	if _, err := m.Diagnostics(ctx, "u", "mcp:tok-1", "proj-lsp-reuse", "go", "main.go", "package main\nfunc main() {}\n", false, "grant-other"); !errors.Is(err, ErrPolicyDenied) {
		t.Fatalf("expected ErrPolicyDenied when requesting different grantID, got %v", err)
	}
	// Revoking g1 must block subsequent reuse immediately
	if _, err := gs.Revoke(ctx, "u", "proj-lsp-reuse", g1.ID, "done"); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Diagnostics(ctx, "u", "mcp:tok-1", "proj-lsp-reuse", "go", "main.go", "package main\nfunc main() {}\n", false, g1.ID); !errors.Is(err, ErrPolicyDenied) {
		t.Fatalf("expected ErrPolicyDenied after g1 revoked, got %v", err)
	}
}
