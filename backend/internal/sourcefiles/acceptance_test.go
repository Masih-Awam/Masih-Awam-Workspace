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
	if gm.BlockedReason != "" || gm.CoverageMandatory || len(gm.RequiredCheckKinds) != 6 || len(gm.CriticalTestScopes) != 2 {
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
		in := AgentReportInput{
			Revision: 1, TreeDigest: "d", CheckKind: kind, TaskName: kind, Command: cmd,
			ExecutionLocation: "external_cloud_agent", ToolchainVersions: map[string]string{"go": "1.27"},
			GitSHA: testFullSHA, Status: "passed", TestsTotal: 3, TestsPassed: 3,
			CoverageMetrics: cov, Summary: kind + " ok",
		}
		if kind == "unit_tests" {
			in.CriticalTests = []string{"critical/pkg-a-happy-and-error"}
		}
		rep, err := ValidateAndBuildReport("p1", "u1", 1, "d", in)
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
	rSec := makePass("security_audit", "govulncheck ./...", nil)
	stMissing := EvaluateDevelopmentAcceptance("p1", "highcode", []AgentReport{rFmt, rVet, rLint, rBuild, rSec}, 1, "d", gm, linkage)
	if stMissing.DevelopmentAcceptance != "blocked" {
		t.Fatalf("expected blocked for missing unit_tests, got %+v", stMissing)
	}

	// Rerun supersession: older failed unit_tests superseded by newer passing unit_tests covering both pkg/a and pkg/b >90%.
	rUnitFail := makeFail("unit_tests")
	rUnitPass := makePass("unit_tests", "go test -cover ./...", []ReportCoverageMetric{
		{Scope: "pkg/a", Metric: "statement", Percent: 95.0},
		{Scope: "pkg/b", Metric: "statement", Percent: 92.0},
	})
	stReady := EvaluateDevelopmentAcceptance("p1", "highcode", []AgentReport{rUnitFail, rFmt, rVet, rLint, rBuild, rSec, rUnitPass}, 1, "d", gm, linkage)
	if stReady.DevelopmentAcceptance != "ready_for_leader_review" || stReady.SupersededReportCount != 1 || stReady.VerificationMode != "final_ready" || stReady.FullVerificationRequiredForWIP || stReady.AutoCIRequired || stReady.SandboxInvocationsRequired != 0 {
		t.Fatalf("expected ready_for_leader_review with 1 superseded report, got %+v", stReady)
	}

	// Unlinked / nil linkage -> blocked (WIP pending, no auto full verification/CI/sandbox).
	stUnlinked := EvaluateDevelopmentAcceptance("p1", "highcode", []AgentReport{rFmt, rVet, rLint, rBuild, rSec, rUnitPass}, 1, "d", gm, &TrustedGitLinkage{Linked: false, BlockReason: "not linked"})
	if stUnlinked.DevelopmentAcceptance != "blocked" || stUnlinked.VerificationMode != "wip_pending" || stUnlinked.FullVerificationRequiredForWIP || stUnlinked.AutoCIRequired || !strings.Contains(strings.Join(stUnlinked.Reasons, ";"), "not linked") {
		t.Fatalf("expected blocked when unlinked, got %+v", stUnlinked)
	}

	// Unknown scope -> failed (final_failed).
	rUnitUnknown := makePass("unit_tests", "go test", []ReportCoverageMetric{
		{Scope: "pkg/a", Metric: "statement", Percent: 95.0},
		{Scope: "pkg/b", Metric: "statement", Percent: 92.0},
		{Scope: "pkg/fake", Metric: "statement", Percent: 100.0},
	})
	stUnknown := EvaluateDevelopmentAcceptance("p1", "highcode", []AgentReport{rFmt, rVet, rLint, rBuild, rSec, rUnitUnknown}, 1, "d", gm, linkage)
	if stUnknown.DevelopmentAcceptance != "failed" || stUnknown.VerificationMode != "final_failed" {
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

func TestStackManifestCompletenessAndNegativeCases(t *testing.T) {
	linkage := &TrustedGitLinkage{Linked: true, Branch: "dev/alice", RemoteHeadSHA: testFullSHA, InSync: true}
	passRep := func(stack, kind string, cov []ReportCoverageMetric, sha string) AgentReport {
		in := AgentReportInput{
			Revision: 1, TreeDigest: "d", Stack: stack, CheckKind: kind, TaskName: stack + "-" + kind,
			Command: "run " + kind, ExecutionLocation: "external_cloud_agent",
			ToolchainVersions: map[string]string{"tool": "1.0"}, GitSHA: sha,
			Status: "passed", TestsTotal: 2, TestsPassed: 2, CoverageMetrics: cov, Summary: "ok",
		}
		if kind == "unit_tests" {
			in.CriticalTests = []string{stack + "/critical-behavior"}
		}
		rep, err := ValidateAndBuildReport("p1", "u1", 1, "d", in)
		if err != nil {
			t.Fatal(err)
		}
		return rep
	}

	// 1. Rust requires format, lint, unit_tests, build, security_audit + critical test scope src/lib.rs; absent coverage still passes when unit_tests pass.
	rsManifest := BuildAcceptanceManifest("highcode", map[string][]byte{"src/lib.rs": []byte("pub fn f(){}"), "tests/it.rs": []byte("")}, 0)
	if len(rsManifest.CriticalTestScopes) != 1 || rsManifest.CriticalTestScopes[0] != "src/lib.rs" || len(rsManifest.RequiredCheckKinds) != 5 {
		t.Fatalf("unexpected Rust manifest: %+v", rsManifest)
	}
	rsNoCov := EvaluateDevelopmentAcceptance("p1", "highcode", []AgentReport{
		passRep("rust", "format", nil, testFullSHA),
		passRep("rust", "lint", nil, testFullSHA),
		passRep("rust", "unit_tests", nil, testFullSHA),
		passRep("rust", "build", nil, testFullSHA),
		passRep("rust", "security_audit", nil, testFullSHA),
	}, 1, "d", rsManifest, linkage)
	if rsNoCov.DevelopmentAcceptance != "ready_for_leader_review" {
		t.Fatalf("expected Rust with passing critical tests and no coverage to be ready_for_leader_review, got %+v", rsNoCov)
	}

	// 2. Python requires format, lint, unit_tests, security_audit + critical test scope app/main.py, and marks build not_applicable.
	pyManifest := BuildAcceptanceManifest("highcode", map[string][]byte{"app/main.py": []byte("def f(): return 1"), "tests/test_main.py": []byte("")}, 0)
	if len(pyManifest.CriticalTestScopes) != 1 || pyManifest.CriticalTestScopes[0] != "app/main.py" || len(pyManifest.NotApplicableChecks) != 1 {
		t.Fatalf("unexpected Python manifest: %+v", pyManifest)
	}

	// 3. TS/JS excludes .d.ts and config files under auditable ExclusionPolicy, and requires format + security_audit.
	tsManifest := BuildAcceptanceManifest("highcode", map[string][]byte{
		"src/index.ts":      []byte("export const x = 1;"),
		"src/env.d.ts":      []byte("declare const x: number;"),
		"vite.config.ts":    []byte("export default {};"),
		"src/index.test.ts": []byte("test('x', () => {});"),
	}, 0)
	if len(tsManifest.CriticalTestScopes) != 1 || tsManifest.CriticalTestScopes[0] != "src/index.ts" || tsManifest.ExclusionPolicy == "" {
		t.Fatalf("unexpected TS manifest exclusions: %+v", tsManifest)
	}

	// 4. Low-Code includes model in CriticalTestScopes alongside generated source; optional low coverage does not block acceptance.
	lcManifest := BuildAcceptanceManifest("lowcode", map[string][]byte{"src/App.tsx": []byte("export function App(){}")}, 2)
	if len(lcManifest.CriticalTestScopes) != 2 || lcManifest.CriticalTestScopes[1] != "model" || lcManifest.CoverageMandatory {
		t.Fatalf("expected Low-Code critical scopes [src/App.tsx, model], got %+v", lcManifest)
	}
	lcLowCov := EvaluateDevelopmentAcceptance("p1", "lowcode", []AgentReport{
		passRep("typescript", "format", nil, testFullSHA),
		passRep("typescript", "lint", nil, testFullSHA),
		passRep("typescript", "typecheck", nil, testFullSHA),
		passRep("typescript", "unit_tests", []ReportCoverageMetric{{Scope: "src/App.tsx", Metric: "line", Percent: 45.0}}, testFullSHA),
		passRep("typescript", "build", nil, testFullSHA),
		passRep("typescript", "security_audit", nil, testFullSHA),
	}, 1, "d", lcManifest, linkage)
	if lcLowCov.DevelopmentAcceptance != "ready_for_leader_review" {
		t.Fatalf("expected optional low diagnostic coverage (45%%) not to block acceptance, got %+v", lcLowCov)
	}

	// 5. Polyglot Go+TS: Go build cannot satisfy TS build!
	polyManifest := BuildAcceptanceManifest("highcode", map[string][]byte{"main.go": []byte("package main"), "web/app.ts": []byte("export const a=1")}, 0)
	polyRes := EvaluateDevelopmentAcceptance("p1", "highcode", []AgentReport{
		passRep("go", "format", nil, testFullSHA),
		passRep("go", "vet", nil, testFullSHA),
		passRep("go", "lint", nil, testFullSHA),
		passRep("go", "unit_tests", nil, testFullSHA),
		passRep("go", "build", nil, testFullSHA),
		passRep("go", "security_audit", nil, testFullSHA),
	}, 1, "d", polyManifest, linkage)
	if polyRes.DevelopmentAcceptance != "blocked" || !strings.Contains(strings.Join(polyRes.Reasons, ";"), "typescript") {
		t.Fatalf("expected polyglot missing typescript checks to be blocked, got %+v", polyRes)
	}

	// 6. Unknown scope or mismatched SHA on non-required integration report both fail.
	goManifest := BuildAcceptanceManifest("highcode", map[string][]byte{"main.go": []byte("package main")}, 0)
	badSHA := EvaluateDevelopmentAcceptance("p1", "highcode", []AgentReport{
		passRep("go", "format", nil, testFullSHA),
		passRep("go", "vet", nil, testFullSHA),
		passRep("go", "lint", nil, testFullSHA),
		passRep("go", "unit_tests", []ReportCoverageMetric{{Scope: ".", Metric: "statement", Percent: 50}}, testFullSHA),
		passRep("go", "build", nil, testFullSHA),
		passRep("go", "security_audit", nil, testFullSHA),
		passRep("go", "integration", nil, "ffffffffffffffffffffffffffffffffffffffff"),
	}, 1, "d", goManifest, linkage)
	if badSHA.DevelopmentAcceptance != "failed" {
		t.Fatalf("expected failed on mismatched integration gitSha, got %+v", badSHA)
	}

	// 7. Missing criticalTests evidence on passing unit_tests -> blocked; genuine failing unit_tests -> failed.
	noCriticalUnit, err := ValidateAndBuildReport("p1", "u1", 1, "d", AgentReportInput{
		Revision: 1, TreeDigest: "d", Stack: "go", CheckKind: "unit_tests", TaskName: "go-unit_tests",
		Command: "go test ./...", ExecutionLocation: "external_cloud_agent",
		ToolchainVersions: map[string]string{"go": "1.27"}, GitSHA: testFullSHA,
		Status: "passed", TestsTotal: 2, TestsPassed: 2, Summary: "ok",
	})
	if err != nil {
		t.Fatal(err)
	}
	stNoCrit := EvaluateDevelopmentAcceptance("p1", "highcode", []AgentReport{
		passRep("go", "format", nil, testFullSHA),
		passRep("go", "vet", nil, testFullSHA),
		passRep("go", "lint", nil, testFullSHA),
		noCriticalUnit,
		passRep("go", "build", nil, testFullSHA),
		passRep("go", "security_audit", nil, testFullSHA),
	}, 1, "d", goManifest, linkage)
	if stNoCrit.DevelopmentAcceptance != "blocked" {
		t.Fatalf("expected blocked when unit_tests omits criticalTests, got %+v", stNoCrit)
	}
	failingUnit, _ := ValidateAndBuildReport("p1", "u1", 1, "d", AgentReportInput{
		Revision: 1, TreeDigest: "d", Stack: "go", CheckKind: "unit_tests", TaskName: "go-unit_tests",
		Command: "go test ./...", ExecutionLocation: "external_cloud_agent",
		ToolchainVersions: map[string]string{"go": "1.27"}, GitSHA: testFullSHA,
		Status: "failed", ExitCode: 1, TestsTotal: 2, TestsPassed: 1, TestsFailed: 1, Summary: "failed",
	})
	stFail := EvaluateDevelopmentAcceptance("p1", "highcode", []AgentReport{
		passRep("go", "format", nil, testFullSHA),
		passRep("go", "vet", nil, testFullSHA),
		passRep("go", "lint", nil, testFullSHA),
		failingUnit,
		passRep("go", "build", nil, testFullSHA),
		passRep("go", "security_audit", nil, testFullSHA),
	}, 1, "d", goManifest, linkage)
	if stFail.DevelopmentAcceptance != "failed" {
		t.Fatalf("expected failed on genuine failing unit_tests, got %+v", stFail)
	}
}
