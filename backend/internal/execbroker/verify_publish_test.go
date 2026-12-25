package execbroker

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"os"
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

	// Simulate rename/persistence failure when persisting grants.json during Revoke:
	// revoke tombstone & dirty sentinel are still written atomically under grants/.
	grantsDir := filepath.Join(execRoot, "grants")
	grantsJSON := filepath.Join(grantsDir, "grants.json")
	_ = os.Remove(grantsJSON)
	if err := os.MkdirAll(filepath.Join(grantsJSON, "blocker"), 0o755); err != nil {
		t.Fatalf("setup grants.json blocker dir: %v", err)
	}

	if _, rErr := gs.Revoke(ctx, "owner-1", "proj-rev", g.ID, "revoked"); rErr == nil {
		t.Fatal("expected Revoke error when grants.json persistence fails")
	}

	// Remove the blocker dir so a fresh GrantStore restart can read grants.json + tombstones + dirty sentinel.
	_ = os.RemoveAll(grantsJSON)
	if err := os.WriteFile(grantsJSON, []byte("[]"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Restart 1: dirty sentinel present -> Authorize MUST fail closed.
	gsRestart1 := NewGrantStore(execRoot, nil)
	if _, authErr := gsRestart1.Authorize(ctx, AuthorizeGrantRequest{
		GrantID:      g.ID,
		ActorID:      "agent-a",
		CredentialID: "cred-a",
		ProjectID:    "proj-rev",
		Capability:   CapabilitySandboxDev,
		TaskID:       "go_test",
		Revision:     1,
	}); authErr == nil {
		t.Fatal("expected fail-closed after dirty sentinel restart")
	}

	// Restart 2: even if dirty sentinel is cleared, revocations.jsonl tombstone prevents resurrection
	// of a stale grants.json snapshot containing the unrevoked grant.
	_ = os.Remove(gsRestart1.dirtySentinelFile())
	staleSnapshot := `[{"id":"` + g.ID + `","projectId":"proj-rev","kind":"dev_session","issuerId":"owner-1","actorId":"agent-a","credentialId":"cred-a","capability":"sandbox.dev","tasks":["go_test"],"revision":1,"issuedAt":"2026-01-01T00:00:00Z","expiresAt":"2099-01-01T00:00:00Z"}]`
	if err := os.WriteFile(grantsJSON, []byte(staleSnapshot), 0o600); err != nil {
		t.Fatal(err)
	}
	gsRestart2 := NewGrantStore(execRoot, nil)
	if _, authErr := gsRestart2.Authorize(ctx, AuthorizeGrantRequest{
		GrantID:      g.ID,
		ActorID:      "agent-a",
		CredentialID: "cred-a",
		ProjectID:    "proj-rev",
		Capability:   CapabilitySandboxDev,
		TaskID:       "go_test",
		Revision:     1,
	}); authErr == nil || !strings.Contains(authErr.Error(), "grant revoked") {
		t.Fatalf("expected tombstone to prevent grant resurrection, got %v", authErr)
	}
}

func TestTrustedVerifyPublishAndPreservePreviousArtifact(t *testing.T) {
	if pinsJSON, err := BuildHostTrustedPinsJSON("go", "node"); err == nil {
		t.Setenv("MAWAM_TRUSTED_TOOLCHAINS_JSON", pinsJSON)
	}
	ctx := context.Background()
	projectsDir := t.TempDir()
	src := sourcefiles.NewService(projectsDir, nil)
	execRoot := filepath.Join(projectsDir, ".execbroker")
	broker := NewBroker(src, execRoot)
	vs := NewVerifyService(src, projectsDir, execRoot, broker.CacheCoordinator())

	// 1. Seed a real Node.js CLI project with 100% coverage
	if _, err := src.InitWithTemplate(ctx, "hc-m6-go", "hc-m6-go", "cli", "owner-1"); err != nil {
		t.Fatalf("InitWithTemplate: %v", err)
	}

	caps := DiscoverCapabilities()
	if caps.StrictReady && caps.Toolchains["node"].Status == StatusSupported {
		rec1, err := vs.Verify(ctx, "hc-m6-go", "owner-1", 1, "")
		if err != nil {
			t.Fatalf("Verify r1: %v", err)
		}
		if rec1.Provenance != ProvenanceTrustedVerified || rec1.Status != "passed" || !rec1.PublishReady || rec1.CoveragePercent == nil || *rec1.CoveragePercent < 90.0 {
			t.Fatalf("expected TRUSTED_VERIFIED passed >=90%%, got %+v", rec1)
		}
		pub1, err := vs.Publish(ctx, "hc-m6-go", "owner-1", rec1.ID)
		if err != nil {
			t.Fatalf("Publish r1: %v", err)
		}
		if pub1.Revision != 1 || pub1.ArtifactDigest == "" {
			t.Fatalf("unexpected published artifact: %+v", pub1)
		}

		// Commit r2 with failing test & low coverage: Verify MUST fail and Publish MUST preserve r1 artifact!
		if _, err := src.ApplyChangeset(ctx, "hc-m6-go", sourcefiles.ChangesetRequest{
			ExpectedRevision: 1,
			Author:           "owner-1",
			Message:          "Break test & drop coverage",
			Ops: []sourcefiles.ChangeOp{
				{Op: "upsert", Path: "index.mjs", Content: "export function run(x) { if (x > 0) return x; if (x < 0) return -x; return 0; }\n"},
				{Op: "upsert", Path: "cli.test.mjs", Content: "import test from 'node:test'; import assert from 'node:assert/strict'; test('fails', () => { assert.equal(1, 2); });\n"},
			},
		}); err != nil {
			t.Fatalf("ApplyChangeset r2: %v", err)
		}

		// Old r1 receipt is now stale -> Publish must fail with ErrReceiptStale and keep pub1!
		if _, err := vs.Publish(ctx, "hc-m6-go", "owner-1", rec1.ID); !errors.Is(err, ErrReceiptStale) {
			t.Fatalf("expected ErrReceiptStale for old r1 receipt at r2, got %v", err)
		}
		rec2, err := vs.Verify(ctx, "hc-m6-go", "owner-1", 2, "")
		if err != nil {
			t.Fatalf("Verify r2: %v", err)
		}
		if rec2.Status != "failed" || rec2.PublishReady {
			t.Fatalf("expected failed at r2, got %+v", rec2)
		}
		if _, err := vs.Publish(ctx, "hc-m6-go", "owner-1", rec2.ID); !errors.Is(err, ErrReceiptUntrusted) {
			t.Fatalf("expected ErrReceiptUntrusted for failed receipt, got %v", err)
		}
		cur, err := vs.CurrentPublished("hc-m6-go")
		if err != nil || cur == nil || cur.GenerationID != pub1.GenerationID || cur.Revision != 1 {
			t.Fatalf("expected previous verified r1 artifact preserved, got %+v err=%v", cur, err)
		}
	}

	// 2. Uninstalled curated starter MUST be blocked, never faked as passed
	if _, err := src.InitWithTemplate(ctx, "hc-m6-fiber", "hc-m6-fiber", "go_fiber", "owner-1"); err != nil {
		t.Fatalf("InitWithTemplate: %v", err)
	}
	fiberRec, err := vs.Verify(ctx, "hc-m6-fiber", "owner-1", 1, "")
	if err != nil {
		t.Fatalf("Verify fiber: %v", err)
	}
	depsBlockedFound := false
	for _, c := range fiberRec.Checks {
		if c.ID == "dependencies_ready" && c.Status == "blocked" {
			depsBlockedFound = true
		}
	}
	if fiberRec.Status != "blocked" || fiberRec.PublishReady || !depsBlockedFound {
		t.Fatalf("expected blocked starter with dependencies_ready check, got %+v", fiberRec)
	}
	if _, err := vs.Publish(ctx, "hc-m6-fiber", "owner-1", fiberRec.ID); !errors.Is(err, ErrReceiptUntrusted) {
		t.Fatalf("expected ErrReceiptUntrusted for blocked starter, got %v", err)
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
		ExpectedRevision: 1,
		Author:           "owner-1",
		Message:          "Add safe file + secrets",
		Ops: []sourcefiles.ChangeOp{
			{Op: "upsert", Path: "src/app.ts", Content: "export const ok = true;\n"},
			{Op: "upsert", Path: "certs/dev.key", Content: "PRIVATE KEY\n"},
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
		t.Fatalf("zip.NewReader: %v", err)
	}
	names := map[string]bool{}
	for _, f := range zr.File {
		names[f.Name] = true
	}
	if !names["src/app.ts"] {
		t.Fatalf("expected src/app.ts in export zip, got %v", names)
	}
	if names[".env"] || names["certs/dev.key"] {
		t.Fatalf("secrets leaked into export zip: %v", names)
	}
}
