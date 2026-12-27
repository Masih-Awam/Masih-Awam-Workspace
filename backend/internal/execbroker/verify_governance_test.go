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

	// Diagnostic stdlib-only Go E2E: >90% coverage, gofmt clean, SBOM valid, max_file_lines passed,
	// while vulnerability_audit (offline stdlib advisory) & trusted_evidence_boundary remain fail-closed blocked!
	if pinsJSON, pErr := BuildHostTrustedPinsJSON("go"); pErr == nil {
		t.Setenv("MAWAM_TRUSTED_TOOLCHAINS_JSON", pinsJSON)
	}
	caps := DiscoverCapabilities()
	if caps.StrictReady && caps.Toolchains["go"].Status == StatusSupported {
		if _, err := src.InitBlank(ctx, "hc-gov-go", "hc-gov-go", "owner"); err != nil {
			t.Fatal(err)
		}
		if _, err := src.ApplyChangeset(ctx, "hc-gov-go", sourcefiles.ChangesetRequest{
			ExpectedRevision: 1,
			Message:          "add stdlib go pkg with 100% test coverage",
			Author:           "owner",
			Source:           "test",
			Ops: []sourcefiles.ChangeOp{
				{Op: "upsert", Path: "go.mod", Content: "module example.com/govgo\n\ngo 1.24\n"},
				{Op: "upsert", Path: "math.go", Content: "package govgo\n\nfunc Add(a, b int) int {\n\treturn a + b\n}\n"},
				{Op: "upsert", Path: "math_test.go", Content: "package govgo\n\nimport \"testing\"\n\nfunc TestAdd(t *testing.T) {\n\tif Add(2, 3) != 5 {\n\t\tt.Fatal(\"bad\")\n\t}\n}\n"},
			},
		}); err != nil {
			t.Fatal(err)
		}
		goRec, err := vs.Verify(ctx, VerifyRequest{ProjectID: "hc-gov-go", ActorID: "owner", IsOwner: true, ExpectedRevision: 2})
		if err != nil {
			t.Fatalf("Verify Go E2E: %v", err)
		}
		if goRec.Status != "blocked" || goRec.PublishReady || goRec.SBOMDigest == "" || goRec.CoveragePercent == nil || *goRec.CoveragePercent <= 90.0 {
			t.Fatalf("expected diagnostic pass + fail-closed blocked Go receipt, got %+v", goRec)
		}
		if _, err := vs.Publish(ctx, "hc-gov-go", "owner", goRec.ID); err == nil {
			t.Fatal("expected Publish to fail closed while trusted_evidence_boundary / vulnerability_audit are blocked")
		}

		// Adversarial negative test: forged Go coverage header / /sandbox-out in test source must fail tests_coverage.
		if _, err := src.ApplyChangeset(ctx, "hc-gov-go", sourcefiles.ChangesetRequest{
			ExpectedRevision: 2,
			Message:          "attempt coverage tamper",
			Author:           "owner",
			Source:           "test",
			Ops: []sourcefiles.ChangeOp{
				{Op: "upsert", Path: "math_test.go", Content: "package govgo\n\nimport \"testing\"\n\nfunc TestAdd(t *testing.T) {\n\t_ = \"mode: atomic\"\n}\n"},
			},
		}); err != nil {
			t.Fatal(err)
		}
		tamperRec, err := vs.Verify(ctx, VerifyRequest{ProjectID: "hc-gov-go", ActorID: "owner", IsOwner: true, ExpectedRevision: 3})
		if err != nil {
			t.Fatalf("Verify Go tamper: %v", err)
		}
		if tamperRec.Status != "failed" || tamperRec.PublishReady {
			t.Fatalf("expected failed status on coverage tamper attempt, got %+v", tamperRec)
		}
	}
}

func TestPerPackageGoAndPerFileNodeCoverageStrict90(t *testing.T) {
	// 1. Go per-package coverage catches 90.00% weak package even when aggregate >90%.
	goCov := []byte("mode: atomic\n" +
		"example.com/app/strong/a.go:1.1,10.2 100 1\n" +
		"example.com/app/weak/b.go:1.1,9.2 9 1\n" +
		"example.com/app/weak/b.go:10.1,11.2 1 0\n")
	scopes, weak := parseGoCoverageByPackage(goCov)
	if len(scopes) != 2 || len(weak) != 1 || !strings.Contains(weak[0], "example.com/app/weak (90.00%)") {
		t.Fatalf("expected weak package at exact 90.00%% to fail, got scopes=%+v weak=%v", scopes, weak)
	}

	// Both packages >90% passes.
	goCovPass := []byte("mode: atomic\n" +
		"example.com/app/strong/a.go:1.1,10.2 10 1\n" +
		"example.com/app/ok/b.go:1.1,10.2 19 1\n" +
		"example.com/app/ok/b.go:11.1,12.2 1 0\n")
	scopesPass, weakPass := parseGoCoverageByPackage(goCovPass)
	if len(scopesPass) != 2 || len(weakPass) != 0 {
		t.Fatalf("expected all packages >90%% to pass, got scopes=%+v weak=%v", scopesPass, weakPass)
	}

	// 2. Node.js LCOV catches per-file line <=90%, function <=90%, or branch <=90% even when aggregate >90%.
	workDir := t.TempDir()
	_ = os.WriteFile(filepath.Join(workDir, "a.js"), []byte("export const a = 1;\nexport const b = 2;\n"), 0o600)
	_ = os.WriteFile(filepath.Join(workDir, "b.js"), []byte("export function f(x) {\n  return x ? 1 : 2;\n}\n"), 0o600)

	// b.js has 100% lines (2/2) but 50% branches (1/2) -> must fail!
	lcovWeakBranch := []byte(
		"SF:a.js\nDA:1,1\nDA:2,1\nLF:2\nLH:2\nFNF:0\nFNH:0\nBRF:0\nBRH:0\nend_of_record\n" +
			"SF:b.js\nDA:1,1\nDA:2,1\nLF:2\nLH:2\nFNF:1\nFNH:1\nBRF:2\nBRH:1\nend_of_record\n")
	agg, lf, nScopes, nWeak, ok := computeDetailedNodeLCOV(workDir, []string{"a.js", "b.js"}, lcovWeakBranch)
	if !ok || lf != 4 || agg != 100.0 || len(nScopes) != 2 || len(nWeak) != 1 || !strings.Contains(nWeak[0], "b.js (branch 50.00%)") {
		t.Fatalf("expected weak branch in b.js to fail, got agg=%.2f lf=%d scopes=%+v weak=%v ok=%v", agg, lf, nScopes, nWeak, ok)
	}

	// All metrics >90% passes.
	lcovPass := []byte(
		"SF:a.js\nDA:1,1\nDA:2,1\nLF:2\nLH:2\nFNF:0\nFNH:0\nBRF:0\nBRH:0\nend_of_record\n" +
			"SF:b.js\nDA:1,1\nDA:2,1\nLF:2\nLH:2\nFNF:1\nFNH:1\nBRF:2\nBRH:2\nend_of_record\n")
	aggPass, _, _, nWeakPass, okPass := computeDetailedNodeLCOV(workDir, []string{"a.js", "b.js"}, lcovPass)
	if !okPass || aggPass != 100.0 || len(nWeakPass) != 0 {
		t.Fatalf("expected all Node LCOV metrics >90%% to pass, got agg=%.2f weak=%v ok=%v", aggPass, nWeakPass, okPass)
	}

	// 3. Receipt promotion rejects any failing CoverageScopes entry.
	cov95 := 95.0
	rec := SourceVerificationReceipt{
		ProjectID:               "p1",
		PolicyVersion:           VerifyPolicyVersion,
		GovernancePolicyVersion: governance.PolicyVersion,
		Provenance:              ProvenanceTrustedVerified,
		PublishReady:            true,
		Status:                  "passed",
		CoverageApplicable:      true,
		CoveragePercent:         &cov95,
		CoverageScopes:          []CoverageScopeMetric{{Scope: "weak", Passed: false}},
		RequiredCheckIDs:        []string{"tests_coverage"},
		Checks:                  []VerificationCheck{{ID: "tests_coverage", Required: true, Status: "passed"}},
	}
	rec.ReceiptDigest = computeReceiptDigest(rec)
	if err := validateReceiptForPromotion("p1", rec); err == nil {
		t.Fatal("expected validateReceiptForPromotion to reject failing CoverageScopes entry")
	}

	// 4. Malformed Go lines and Node LCOV edge cases (weak line, weak func, missing SF).
	badGoScopes, _ := parseGoCoverageByPackage([]byte("mode: atomic\n\nbadline\na.go:1.1 2\na.go:1.1,2.2 bad 1\na.go:1.1,2.2 0 1\n"))
	if len(badGoScopes) != 0 {
		t.Fatalf("expected malformed go coverage lines to be ignored, got %+v", badGoScopes)
	}

	lcovWeakFunc := []byte(
		"SF:a.js\nDA:1,1\nDA:2,1\nLF:2\nLH:2\nFNF:0\nFNH:0\nBRF:0\nBRH:0\nend_of_record\n" +
			"SF:b.js\nDA:1,1\nDA:2,1\nLF:2\nLH:2\nFNF:2\nFNH:1\nBRF:0\nBRH:0\nend_of_record\n")
	_, _, _, weakFn, okFn := computeDetailedNodeLCOV(workDir, []string{"a.js", "b.js"}, lcovWeakFunc)
	if !okFn || len(weakFn) != 1 || !strings.Contains(weakFn[0], "func 50.00%") {
		t.Fatalf("expected weak func in b.js, got weak=%v ok=%v", weakFn, okFn)
	}

	lcovWeakLine := []byte(
		"SF:a.js\nDA:1,1\nDA:2,1\nLF:2\nLH:2\nFNF:0\nFNH:0\nBRF:0\nBRH:0\nend_of_record\n" +
			"SF:b.js\nDA:1,1\nDA:2,0\nLF:2\nLH:1\nFNF:1\nFNH:1\nBRF:0\nBRH:0\nend_of_record\n")
	_, _, _, weakLn, okLn := computeDetailedNodeLCOV(workDir, []string{"a.js", "b.js"}, lcovWeakLine)
	if !okLn || len(weakLn) != 1 || !strings.Contains(weakLn[0], "line 50.00%") {
		t.Fatalf("expected weak line in b.js, got weak=%v ok=%v", weakLn, okLn)
	}

	if _, _, _, _, okEmpty := computeDetailedNodeLCOV(workDir, []string{"a.js"}, []byte("SF:a.js\nDA:1,1\nLF:1\nLH:5\nend_of_record\n")); okEmpty {
		t.Fatal("expected invalid LCOV (LH > LF) to return ok=false")
	}
}
