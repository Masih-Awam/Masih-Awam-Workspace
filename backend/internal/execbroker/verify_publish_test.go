package execbroker

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
)

func TestGrantRevokePersistenceFailureSurvivesRestart(t *testing.T) {
	ctx := context.Background()
	execRoot := t.TempDir()
	gs := NewGrantStore(execRoot, nil)
	g, err := gs.Issue(ctx, "owner-1", IssueGrantRequest{
		Kind:         GrantKindDevSession,
		ActorID:      "agent-a",
		CredentialID: "cred-a",
		ProjectID:    "proj-rev",
		Capability:   CapabilitySandboxDev,
		Tasks:        []string{"go_test", "preview"},
		TTLSeconds:   600,
		Revision:     1,
	})
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}

	grantsDir := filepath.Join(execRoot, "grants")
	grantsJSON := filepath.Join(grantsDir, "grants.json")
	_ = os.Remove(grantsJSON)
	if err := os.MkdirAll(filepath.Join(grantsJSON, "blocker"), 0o755); err != nil {
		t.Fatalf("setup grants.json blocker dir: %v", err)
	}
	if _, rErr := gs.Revoke(ctx, "owner-1", "proj-rev", g.ID, "revoked"); rErr == nil {
		t.Fatal("expected Revoke error when grants.json persistence fails")
	}
	_ = os.RemoveAll(grantsJSON)
	if err := os.WriteFile(grantsJSON, []byte("[]"), 0o600); err != nil {
		t.Fatal(err)
	}

	gsRestart1 := NewGrantStore(execRoot, nil)
	if _, authErr := gsRestart1.Authorize(ctx, AuthorizeGrantRequest{
		GrantID: g.ID, ActorID: "agent-a", CredentialID: "cred-a", ProjectID: "proj-rev",
		Capability: CapabilitySandboxDev, TaskID: "go_test", Revision: 1,
	}); authErr == nil {
		t.Fatal("expected fail-closed after dirty sentinel restart")
	}

	_ = os.Remove(gsRestart1.dirtySentinelFile())
	staleSnapshot := `[{"id":"` + g.ID + `","projectId":"proj-rev","kind":"dev_session","issuerId":"owner-1","actorId":"agent-a","credentialId":"cred-a","capability":"sandbox.dev","tasks":["go_test"],"revision":1,"issuedAt":"2026-01-01T00:00:00Z","expiresAt":"2099-01-01T00:00:00Z"}]`
	if err := os.WriteFile(grantsJSON, []byte(staleSnapshot), 0o600); err != nil {
		t.Fatal(err)
	}
	gsRestart2 := NewGrantStore(execRoot, nil)
	if _, authErr := gsRestart2.Authorize(ctx, AuthorizeGrantRequest{
		GrantID: g.ID, ActorID: "agent-a", CredentialID: "cred-a", ProjectID: "proj-rev",
		Capability: CapabilitySandboxDev, TaskID: "go_test", Revision: 1,
	}); authErr == nil || !strings.Contains(authErr.Error(), "grant revoked") {
		t.Fatalf("expected tombstone to prevent grant resurrection, got %v", authErr)
	}
}

func TestTrustedVerifyPublishAndNegativeGates(t *testing.T) {
	if pinsJSON, err := BuildHostTrustedPinsJSON("go", "node"); err == nil {
		t.Setenv("MAWAM_TRUSTED_TOOLCHAINS_JSON", pinsJSON)
	}
	ctx := context.Background()
	projectsDir := t.TempDir()
	src := sourcefiles.NewService(projectsDir, nil)
	execRoot := filepath.Join(projectsDir, ".execbroker")
	broker := NewBroker(src, execRoot)
	gs := NewGrantStore(execRoot, nil)
	vs := NewVerifyService(src, projectsDir, execRoot, broker.CacheCoordinator())
	vs.SetGrants(gs)

	// 1. Positive supported Node.js CLI fixture (>90% aggregate LCOV coverage)
	if _, err := src.InitWithTemplate(ctx, "hc-m6-cli", "hc-m6-cli", "cli", "owner-1"); err != nil {
		t.Fatalf("InitWithTemplate cli: %v", err)
	}
	caps := DiscoverCapabilities()
	if caps.StrictReady && caps.Toolchains["node"].Status == StatusSupported {
		// MCP agent without grant MUST be denied
		if _, err := vs.Verify(ctx, VerifyRequest{
			ProjectID: "hc-m6-cli", ActorID: "agent-1", CredentialID: "cred-1", IsOwner: false,
		}); !errors.Is(err, ErrPolicyDenied) {
			t.Fatalf("expected ErrPolicyDenied for ungranted agent verify, got %v", err)
		}

		// Owner diagnostic verification runs >90% LCOV check, but High-Code promotion remains fail-closed BLOCKED
		// until independent out-of-process instrumentation provenance and offline runtime advisory DB are provisioned.
		rec1, err := vs.Verify(ctx, VerifyRequest{ProjectID: "hc-m6-cli", ActorID: "owner-1", IsOwner: true, ExpectedRevision: 1})
		if err != nil {
			t.Fatalf("Verify r1: %v", err)
		}
		if rec1.Status != "blocked" || rec1.PublishReady || rec1.PolicyVersion != VerifyPolicyVersion || rec1.ReceiptDigest == "" || rec1.CoverageApplicable {
			t.Fatalf("expected fail-closed blocked receipt with passing critical tests, got %+v", rec1)
		}
		foundNodeTestsPass := false
		for _, ch := range rec1.Checks {
			if ch.ID == "tests_coverage" && ch.Status == "passed" {
				foundNodeTestsPass = true
			}
		}
		if !foundNodeTestsPass {
			t.Fatalf("expected tests_coverage check passed on Node receipt, got %+v", rec1.Checks)
		}
		if _, err := vs.Publish(ctx, "hc-m6-cli", "owner-1", rec1.ID); !errors.Is(err, ErrReceiptUntrusted) {
			t.Fatalf("expected ErrReceiptUntrusted when High-Code promotion is blocked, got %v", err)
		}

		// Clean export rebuild/test verification on supported Node CLI profile remains available
		zipBytes, _, _, _, _, err := ExportSourceZip(ctx, src, "hc-m6-cli", 1)
		if err != nil {
			t.Fatalf("ExportSourceZip: %v", err)
		}
		extractAndTestNodeZip(t, zipBytes)

		// Seed a prior-policy ("m6-strict-v1") receipt and a prior published generation;
		// Publish MUST reject the outdated-policy receipt and preserve the previous published artifact.
		pubDir := filepath.Join(projectsDir, "hc-m6-cli", "published")
		priorGen := "20260101T000000.000000000Z-prior"
		_ = os.MkdirAll(filepath.Join(pubDir, "generations", priorGen), 0o750)
		priorArt := `{"generationId":"` + priorGen + `","projectId":"hc-m6-cli","revision":1,"treeDigest":"` + rec1.TreeDigest + `","artifactDigest":"abc","receiptId":"old-rec","receiptDigest":"def","provenance":"TRUSTED_VERIFIED","publishedBy":"owner-1","fileCount":3}`
		_ = os.WriteFile(filepath.Join(pubDir, "current.json"), []byte(priorArt), 0o600)

		oldRec := rec1
		oldRec.ID = "ver-old-policy"
		oldRec.PolicyVersion = "m6-strict-v1"
		oldRec.Status = "passed"
		oldRec.PublishReady = true
		oldRec.Checks = []VerificationCheck{{ID: "sandbox_isolation", Name: "Strict OS Sandbox Isolation", Status: "passed", Required: true}}
		oldRec.RequiredCheckIDs = []string{"sandbox_isolation"}
		oldRec.ReceiptDigest = computeReceiptDigest(oldRec)
		if err := vs.saveReceipt("hc-m6-cli", oldRec); err != nil {
			t.Fatal(err)
		}
		if _, err := vs.Publish(ctx, "hc-m6-cli", "owner-1", oldRec.ID); !errors.Is(err, ErrReceiptUntrusted) {
			t.Fatalf("expected ErrReceiptUntrusted for outdated policy receipt, got %v", err)
		}
		if cur, err := vs.CurrentPublished("hc-m6-cli"); err != nil || cur == nil || cur.GenerationID != priorGen {
			t.Fatalf("expected prior published generation %s preserved, got %+v err=%v", priorGen, cur, err)
		}

		// Tampered receipt digest MUST be rejected at promotion
		recPath := filepath.Join(execRoot, "verify", "hc-m6-cli", rec1.ID+".json")
		origRaw, _ := os.ReadFile(recPath)
		tampered := strings.Replace(string(origRaw), rec1.ReceiptDigest, strings.Repeat("0", 64), 1)
		_ = os.WriteFile(recPath, []byte(tampered), 0o600)
		if _, err := vs.Publish(ctx, "hc-m6-cli", "owner-1", rec1.ID); !errors.Is(err, ErrReceiptUntrusted) {
			t.Fatalf("expected ErrReceiptUntrusted for tampered digest, got %v", err)
		}
		_ = os.WriteFile(recPath, origRaw, 0o600)

		// Apply r2 with partial coverage: verify fails <=90% and preserves prior published artifact
		if _, err := src.ApplyChangeset(ctx, "hc-m6-cli", sourcefiles.ChangesetRequest{
			ExpectedRevision: 1, Author: "owner-1", Message: "Partial coverage r2",
			Ops: []sourcefiles.ChangeOp{{Op: "upsert", Path: "unimported.mjs", Content: "export function extra(n) {\n" + strings.Repeat("  if (n > 0) return n;\n", 25) + "  return 0;\n}\n"}},
		}); err != nil {
			t.Fatal(err)
		}
		if cur, err := vs.CurrentPublished("hc-m6-cli"); err != nil || cur == nil || cur.GenerationID != priorGen {
			t.Fatalf("expected prior generation preserved across source update, got %+v err=%v", cur, err)
		}

		// Under Section 7, adding unimported.mjs with passing critical tests does NOT fail on <=90% coverage.
		rec2, err := vs.Verify(ctx, VerifyRequest{ProjectID: "hc-m6-cli", ActorID: "owner-1", IsOwner: true, ExpectedRevision: 2})
		if err != nil {
			t.Fatalf("Verify r2: %v", err)
		}
		if rec2.Status != "blocked" || rec2.PublishReady || rec2.CoverageApplicable {
			t.Fatalf("expected non-failed blocked receipt without coverage gate at r2, got %+v", rec2)
		}

		// Zero-tests negative test
		if _, err := src.ApplyChangeset(ctx, "hc-m6-cli", sourcefiles.ChangesetRequest{
			ExpectedRevision: 2, Author: "owner-1", Message: "Remove tests",
			Ops: []sourcefiles.ChangeOp{{Op: "delete", Path: "packages/cli/test/cli.test.mjs"}},
		}); err != nil {
			t.Fatal(err)
		}
		rec3, err := vs.Verify(ctx, VerifyRequest{ProjectID: "hc-m6-cli", ActorID: "owner-1", IsOwner: true, ExpectedRevision: 3})
		if err != nil {
			t.Fatalf("Verify r3: %v", err)
		}
		if rec3.Status != "failed" || rec3.PublishReady {
			t.Fatalf("expected failed when 0 tests exist, got %+v", rec3)
		}
	}

	// 2. Negative: Blank/unknown workload MUST be blocked (never not_applicable + publishReady)
	if _, err := src.InitBlank(ctx, "hc-m6-blank", "hc-m6-blank", "owner-1"); err != nil {
		t.Fatal(err)
	}
	blankRec, err := vs.Verify(ctx, VerifyRequest{ProjectID: "hc-m6-blank", ActorID: "owner-1", IsOwner: true})
	if err != nil {
		t.Fatal(err)
	}
	if blankRec.Status != "blocked" || blankRec.PublishReady {
		t.Fatalf("expected blank workload blocked, got %+v", blankRec)
	}

	// 3. Negative: Rust & uninstalled curated starter MUST be blocked
	if _, err := src.InitWithTemplate(ctx, "hc-m6-rust", "hc-m6-rust", "rust_axum", "owner-1"); err != nil {
		t.Fatal(err)
	}
	rustRec, err := vs.Verify(ctx, VerifyRequest{ProjectID: "hc-m6-rust", ActorID: "owner-1", IsOwner: true})
	if err != nil {
		t.Fatal(err)
	}
	if rustRec.PublishReady || (rustRec.Status != "blocked" && rustRec.Status != "failed") {
		t.Fatalf("expected rust_axum non-publishable (blocked/failed), got %+v", rustRec)
	}
	rustBlocked := false
	for _, c := range rustRec.Checks {
		if c.ID == "rust_tests" && c.Status == "blocked" {
			rustBlocked = true
		}
	}
	if !rustBlocked {
		t.Fatalf("expected rust_tests check blocked, got %+v", rustRec.Checks)
	}
}

func extractAndTestNodeZip(t *testing.T, zipBytes []byte) {
	t.Helper()
	tmp := t.TempDir()
	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range zr.File {
		dst := filepath.Join(tmp, filepath.FromSlash(f.Name))
		_ = os.MkdirAll(filepath.Dir(dst), 0o750)
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := io.ReadAll(rc)
		_ = rc.Close()
		if err := os.WriteFile(dst, raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("node", "--test")
	cmd.Dir = tmp
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("clean exported zip node --test failed: %v\n%s", err, string(out))
	}
}

func TestSafeSourceExportExcludesSecretsAndCaches(t *testing.T) {
	ctx := context.Background()
	projectsDir := t.TempDir()
	src := sourcefiles.NewService(projectsDir, nil)
	if _, err := src.InitBlank(ctx, "hc-export", "hc-export", "owner-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := src.ApplyChangeset(ctx, "hc-export", sourcefiles.ChangesetRequest{
		ExpectedRevision: 1, Author: "owner-1", Message: "Add safe file + nested secrets",
		Ops: []sourcefiles.ChangeOp{
			{Op: "upsert", Path: "src/app.ts", Content: "export const ok = true;\n"},
			{Op: "upsert", Path: "certs/dev.key", Content: "PRIVATE KEY\n"},
			{Op: "upsert", Path: "sub/secret.pem", Content: "PEM KEY\n"},
		},
	}); err != nil {
		t.Fatal(err)
	}
	raw, sha, rev, _, count, err := ExportSourceZip(ctx, src, "hc-export", 2)
	if err != nil {
		t.Fatalf("ExportSourceZip: %v", err)
	}
	if rev != 2 || sha == "" || count == 0 {
		t.Fatalf("unexpected export meta rev=%d sha=%s count=%d", rev, sha, count)
	}
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, f := range zr.File {
		names[f.Name] = true
	}
	if !names["src/app.ts"] {
		t.Fatalf("expected src/app.ts in export zip, got %v", names)
	}
	if names["certs/dev.key"] || names["sub/secret.pem"] {
		t.Fatalf("secrets leaked into export zip: %v", names)
	}
}

func TestExportSourceZipHandlesLargeFileAboveDefaultCheckoutBudget(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	src := sourcefiles.NewService(dir, nil)
	if _, err := src.InitBlank(ctx, "hc-large", "hc-large", "owner-1"); err != nil {
		t.Fatal(err)
	}
	largeContent := strings.Repeat("a", 700*1024)
	if _, err := src.ApplyChangeset(ctx, "hc-large", sourcefiles.ChangesetRequest{
		ExpectedRevision: 1,
		Author:           "owner-1",
		Message:          "Add large minified bundle above 512 KiB default checkout page",
		Ops: []sourcefiles.ChangeOp{
			{Op: "upsert", Path: "public/bundle.min.js", Content: largeContent},
		},
	}); err != nil {
		t.Fatal(err)
	}

	raw, sha, rev, _, count, err := ExportSourceZip(ctx, src, "hc-large", 2)
	if err != nil {
		t.Fatalf("ExportSourceZip failed on large file: %v", err)
	}
	if rev != 2 || sha == "" || count == 0 {
		t.Fatalf("unexpected export meta rev=%d sha=%s count=%d", rev, sha, count)
	}
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	var found *zip.File
	for _, f := range zr.File {
		if f.Name == "public/bundle.min.js" {
			found = f
			break
		}
	}
	if found == nil {
		t.Fatalf("expected public/bundle.min.js in export zip")
	}
	if found.UncompressedSize64 != uint64(len(largeContent)) {
		t.Fatalf("expected size %d, got %d", len(largeContent), found.UncompressedSize64)
	}
}
