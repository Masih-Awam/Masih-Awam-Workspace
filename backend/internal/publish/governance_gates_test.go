package publish

import (
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/governance"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

func TestEvaluateGatesMaxFileLinesBoundary(t *testing.T) {
	prep := &PreparedBuild{IsBackend: true}
	covCheck := CheckResult{ID: "coverage", Name: "coverage", Status: CheckPassed, Required: true}
	baseRes := toolchain.VerifyResult{
		OK: true,
		Steps: []toolchain.VerifyStep{
			{ID: "build", Name: "build", OK: true},
			{ID: "lint", Name: "lint", OK: true},
			{ID: "tests", Name: "tests", OK: true},
		},
		Audit: &toolchain.DependencyAuditReport{OK: true},
	}

	// 800 physical lines passes.
	res800 := baseRes
	res800.Files = []toolchain.File{{Path: "src/app.ts", Content: strings.Repeat("const a = 1;\n", 800)}}
	eval800 := EvaluateGates(prep, res800, covCheck, nil, "", "")
	if !eval800.Verified || !eval800.PublishReady {
		t.Fatalf("expected 800-line generated file to pass, got %+v", eval800)
	}

	// 801 physical lines fails closed.
	res801 := baseRes
	res801.Files = []toolchain.File{{Path: "src/app.ts", Content: strings.Repeat("const a = 1;\n", 801)}}
	eval801 := EvaluateGates(prep, res801, covCheck, nil, "", "")
	if eval801.Verified || eval801.PublishReady {
		t.Fatalf("expected 801-line generated file to fail closed, got %+v", eval801)
	}

	rec := BuildServerVerifiedReceipt(ServerReceiptInput{
		ProjectID:          "p1",
		ToolchainAvailable: true,
		Verified:           true,
		TestsPassed:        true,
		SBOMDigest:         "abc123",
	})
	if rec.PolicyVersion != governance.PolicyVersion || rec.SBOMDigest != "abc123" {
		t.Fatalf("unexpected receipt governance fields: %+v", rec)
	}
}
