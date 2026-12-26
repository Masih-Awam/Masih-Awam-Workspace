package execbroker

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/governance"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
)

func TestHighCodeGovernanceGatesAndStalePolicy(t *testing.T) {
	dir := t.TempDir()
	src := sourcefiles.NewService(dir, studio.NewEventBus())
	ctx := context.Background()
	if _, err := src.InitBlank(ctx, "hc-gov", "hc-gov", "test"); err != nil {
		t.Fatal(err)
	}

	// Commit an 801-line Go file and verify max_file_lines fails closed.
	_, err := src.ApplyChangeset(ctx, "hc-gov", sourcefiles.ChangesetRequest{
		ExpectedRevision: 1,
		Message:          "add oversized file",
		Author:           "test",
		Source:           "test",
		Ops: []sourcefiles.ChangeOp{
			{Op: "upsert", Path: "big.go", Content: "package main\n" + strings.Repeat("// line\n", 800)},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	vs := NewVerifyService(src, dir, filepath.Join(dir, ".execbroker"), nil)
	rec, err := vs.Verify(ctx, VerifyRequest{ProjectID: "hc-gov", ActorID: "owner", IsOwner: true})
	if err != nil {
		t.Fatal(err)
	}
	if rec.GovernancePolicyVersion != governance.PolicyVersion || rec.SBOMDigest == "" {
		t.Fatalf("missing governance policy or SBOM digest: %+v", rec)
	}
	foundMaxLinesFail := false
	for _, ch := range rec.Checks {
		if ch.ID == "max_file_lines" && ch.Status == "failed" {
			foundMaxLinesFail = true
		}
	}
	if !foundMaxLinesFail {
		t.Fatalf("expected max_file_lines check to fail on 801-line file, got %+v", rec.Checks)
	}

	// Secret pattern in source fails security_hygiene.
	workDir := t.TempDir()
	_ = os.WriteFile(filepath.Join(workDir, "leak.go"), []byte("package main\nconst k = \"ghp_1234567890abcdef\"\n"), 0o600)
	if err := checkWorkDirSecurityHygiene(workDir, discoveredTree{}); err == nil {
		t.Fatal("expected secret token pattern to fail security hygiene")
	}

	// Old policy version receipt is rejected for promotion.
	oldRec := rec
	oldRec.Status = "passed"
	oldRec.PublishReady = true
	oldRec.PolicyVersion = "m6-failclosed-v2"
	if err := validateReceiptForPromotion("hc-gov", oldRec); err == nil {
		t.Fatal("expected stale policy version receipt to be rejected")
	}
}
