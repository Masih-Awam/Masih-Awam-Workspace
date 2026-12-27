package sourcefiles

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const testFullSHA = "0123456789abcdef0123456789abcdef01234567"

func TestBuildAcceptanceManifestAndValidationRules(t *testing.T) {
	// 1. Go project manifest discovers non-test Go packages.
	goFiles := map[string][]byte{
		"go.mod":          []byte("module example.com/app\n\ngo 1.22\n"),
		"pkg/a/a.go":      []byte("package a\n"),
		"pkg/a/a_test.go": []byte("package a\n"),
		"pkg/b/b.go":      []byte("package b\n"),
	}
	gm := BuildAcceptanceManifest("highcode", goFiles, 0)
	if gm.BlockedReason != "" || len(gm.RequiredCheckKinds) != 5 || len(gm.RequiredCoverageScopes) != 2 {
		t.Fatalf("unexpected Go manifest: %+v", gm)
	}

	// 2. JS-only manifest marks typecheck as not_applicable with justified reason.
	jsFiles := map[string][]byte{"src/app.mjs": []byte("export const x = 1;\n"), "test/app.test.mjs": []byte("")}
	jm := BuildAcceptanceManifest("highcode", jsFiles, 0)
	if len(jm.NotApplicableChecks) != 1 || jm.NotApplicableChecks[0].CheckKind != "typecheck" {
		t.Fatalf("expected justified typecheck not_applicable, got %+v", jm)
	}

	// 3. Blank project is blocked.
	bm := BuildAcceptanceManifest("highcode", map[string][]byte{"README.md": []byte("# hi\n")}, 0)
	if bm.BlockedReason == "" {
		t.Fatalf("expected blank project manifest to be blocked, got %+v", bm)
	}

	// 4. ValidateAndBuildReport rejects short SHA, inconsistent counts, zero tests, missing cmd/loc/toolchain, duplicate/unknown metrics.
	badInputs := []AgentReportInput{
		{Revision: 1, TreeDigest: "d", CheckKind: "unit_tests", TaskName: "t", Command: "go test", ExecutionLocation: "cloud", ToolchainVersions: map[string]string{"go": "1.27"}, GitSHA: "abc123", Status: "passed", TestsTotal: 2, TestsPassed: 2, Summary: "short sha"},
		{Revision: 1, TreeDigest: "d", CheckKind: "unit_tests", TaskName: "t", Command: "go test", ExecutionLocation: "cloud", ToolchainVersions: map[string]string{"go": "1.27"}, Status: "passed", TestsTotal: 5, TestsPassed: 3, TestsFailed: 0, Summary: "bad sum"},
		{Revision: 1, TreeDigest: "d", CheckKind: "unit_tests", TaskName: "t", Command: "go test", ExecutionLocation: "cloud", ToolchainVersions: map[string]string{"go": "1.27"}, Status: "passed", TestsTotal: 0, TestsPassed: 0, Summary: "zero tests"},
		{Revision: 1, TreeDigest: "d", CheckKind: "lint", TaskName: "t", Status: "passed", Summary: "missing cmd/loc/toolchain"},
		{Revision: 1, TreeDigest: "d", CheckKind: "lint", TaskName: "t", Command: "lint", ExecutionLocation: "cloud", ToolchainVersions: map[string]string{"go": "1.27"}, Status: "passed", Summary: "dup metric", CoverageMetrics: []ReportCoverageMetric{{Scope: "pkg/a", Metric: "statement", Percent: 95}, {Scope: "pkg/a", Metric: "statement", Percent: 96}}},
		{Revision: 1, TreeDigest: "d", CheckKind: "lint", TaskName: "t", Command: "lint", ExecutionLocation: "cloud", ToolchainVersions: map[string]string{"go": "1.27"}, Status: "passed", Summary: "unknown metric", CoverageMetrics: []ReportCoverageMetric{{Scope: "pkg/a", Metric: "arbitrary", Percent: 95}}},
	}
	for i, in := range badInputs {
		if _, err := ValidateAndBuildReport("p1", "u1", 1, "d", in); !errors.Is(err, ErrInvalidReport) {
			t.Fatalf("case %d: expected ErrInvalidReport, got %v", i, err)
		}
	}

	// 5. EvaluateDevelopmentAcceptance: rerun supersession, missing check, missing scope, unlinked blocked, unknown scope.
	linkage := &TrustedGitLinkage{Linked: true, Branch: "dev/alice", RemoteHeadSHA: testFullSHA, InSync: true}
	makePass := func(kind, cmd string, cov []ReportCoverageMetric) AgentReport {
		rep, err := ValidateAndBuildReport("p1", "u1", 1, "d", AgentReportInput{
			Revision: 1, TreeDigest: "d", CheckKind: kind, TaskName: kind, Command: cmd,
			ExecutionLocation: "external_cloud_agent", ToolchainVersions: map[string]string{"go": "1.27"},
			GitSHA: testFullSHA, Status: "passed", TestsTotal: 3, TestsPassed: 3,
			CoverageMetrics: cov, Summary: kind + " ok",
		})
		if err != nil {
			t.Fatal(err)
		}
		return rep
	}
	makeFail := func(kind string) AgentReport {
		rep, err := ValidateAndBuildReport("p1", "u1", 1, "d", AgentReportInput{
			Revision: 1, TreeDigest: "d", CheckKind: kind, TaskName: kind, Command: "go test",
			ExecutionLocation: "external_cloud_agent", ToolchainVersions: map[string]string{"go": "1.27"},
			GitSHA: testFullSHA, Status: "failed", ExitCode: 1, TestsTotal: 3, TestsPassed: 2, TestsFailed: 1, Summary: "failed first",
		})
		if err != nil {
			t.Fatal(err)
		}
		return rep
	}

	// Missing unit_tests -> blocked.
	rFmt := makePass("format", "gofmt -l .", nil)
	rVet := makePass("vet", "go vet ./...", nil)
	rLint := makePass("lint", "golangci-lint run", nil)
	rBuild := makePass("build", "go build ./...", nil)
	stMissing := EvaluateDevelopmentAcceptance("p1", "highcode", []AgentReport{rFmt, rVet, rLint, rBuild}, 1, "d", gm, linkage)
	if stMissing.DevelopmentAcceptance != "blocked" {
		t.Fatalf("expected blocked for missing unit_tests, got %+v", stMissing)
	}

	// Rerun supersession: older failed unit_tests superseded by newer passing unit_tests covering both pkg/a and pkg/b >90%.
	rUnitFail := makeFail("unit_tests")
	rUnitPass := makePass("unit_tests", "go test -cover ./...", []ReportCoverageMetric{
		{Scope: "pkg/a", Metric: "statement", Percent: 95.0},
		{Scope: "pkg/b", Metric: "statement", Percent: 92.0},
	})
	stReady := EvaluateDevelopmentAcceptance("p1", "highcode", []AgentReport{rUnitFail, rFmt, rVet, rLint, rBuild, rUnitPass}, 1, "d", gm, linkage)
	if stReady.DevelopmentAcceptance != "ready_for_leader_review" || stReady.SupersededReportCount != 1 {
		t.Fatalf("expected ready_for_leader_review with 1 superseded report, got %+v", stReady)
	}

	// Unlinked / nil linkage -> blocked.
	stUnlinked := EvaluateDevelopmentAcceptance("p1", "highcode", []AgentReport{rFmt, rVet, rLint, rBuild, rUnitPass}, 1, "d", gm, &TrustedGitLinkage{Linked: false, BlockReason: "not linked"})
	if stUnlinked.DevelopmentAcceptance != "blocked" || !strings.Contains(strings.Join(stUnlinked.Reasons, ";"), "not linked") {
		t.Fatalf("expected blocked when unlinked, got %+v", stUnlinked)
	}

	// Unknown scope -> failed.
	rUnitUnknown := makePass("unit_tests", "go test", []ReportCoverageMetric{
		{Scope: "pkg/a", Metric: "statement", Percent: 95.0},
		{Scope: "pkg/b", Metric: "statement", Percent: 92.0},
		{Scope: "pkg/fake", Metric: "statement", Percent: 100.0},
	})
	stUnknown := EvaluateDevelopmentAcceptance("p1", "highcode", []AgentReport{rFmt, rVet, rLint, rBuild, rUnitUnknown}, 1, "d", gm, linkage)
	if stUnknown.DevelopmentAcceptance != "failed" {
		t.Fatalf("expected failed on unknown scope, got %+v", stUnknown)
	}

	// 6. PersistReportToDir and ReadReportsFromDir round-trip + missing/corrupt dir handling.
	repDir := t.TempDir()
	if err := PersistReportToDir(repDir, rFmt); err != nil {
		t.Fatalf("PersistReportToDir failed: %v", err)
	}
	// Write a corrupt JSON file alongside valid report; ReadReportsFromDir fails closed on corrupt JSON, and ignores non-json files.
	corruptPath := filepath.Join(repDir, "corrupt.json")
	_ = os.WriteFile(corruptPath, []byte("{bad"), 0o600)
	if _, err := ReadReportsFromDir(repDir, 0, 10); err == nil {
		t.Fatal("expected ReadReportsFromDir to fail on corrupt JSON")
	}
	_ = os.Remove(corruptPath)
	_ = os.WriteFile(filepath.Join(repDir, "note.txt"), []byte("ignore"), 0o600)
	loaded, err := ReadReportsFromDir(repDir, 0, 10)
	if err != nil || len(loaded) != 1 || loaded[0].ID != rFmt.ID {
		t.Fatalf("ReadReportsFromDir failed: %+v err=%v", loaded, err)
	}
	if empty, err := ReadReportsFromDir(filepath.Join(repDir, "nonexistent"), 0, 10); err != nil || len(empty) != 0 {
		t.Fatalf("expected empty slice for nonexistent dir, got %+v err=%v", empty, err)
	}
}
