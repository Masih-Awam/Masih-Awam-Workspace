package sandboxd

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

func TestAuditNodeJSBuildsGraphAndReverseDependents(t *testing.T) {
	tmp := t.TempDir()
	nm := filepath.Join(tmp, "node_modules")
	if err := os.MkdirAll(nm, 0o755); err != nil {
		t.Fatal(err)
	}
	lock := `{
  "lockfileVersion": 3,
  "packages": {
    "node_modules/lib-a": {"version": "1.0.0", "dependencies": {"lib-b": "^2.0.0"}},
    "node_modules/lib-b": {"version": "2.1.0", "dependencies": {"lib-c": "^3.0.0"}},
    "node_modules/lib-c": {"version": "3.0.5"},
    "node_modules/unused-lib": {"version": "9.9.9"}
  }
}`
	if err := os.WriteFile(filepath.Join(nm, ".package-lock.json"), []byte(lock), 0o644); err != nil {
		t.Fatal(err)
	}
	npmDir := filepath.Join(tmp, "runtime", "bin")
	if err := os.MkdirAll(npmDir, 0o755); err != nil {
		t.Fatal(err)
	}
	npmScript := "#!/bin/sh\nprintf '%s' '{\"metadata\":{\"vulnerabilities\":{\"info\":0,\"low\":0,\"moderate\":0,\"high\":0,\"critical\":0,\"total\":0}},\"vulnerabilities\":{}}'\n"
	if err := os.WriteFile(filepath.Join(npmDir, "npm"), []byte(npmScript), 0o755); err != nil {
		t.Fatal(err)
	}

	pkgJSON := `{"name":"demo","version":"1.0.0","dependencies":{"lib-a":"^1.0.0"},"overrides":{"lib-c":"3.0.9"}}`
	rep := AuditNodeJS(context.Background(), tmp, pkgJSON)
	if !rep.OK {
		t.Fatalf("expected OK audit report, got %+v", rep)
	}
	if rep.Error != "" {
		t.Fatalf("expected no audit error, got %q", rep.Error)
	}
	if rep.TotalPackages != 3 || rep.DirectCount != 1 {
		t.Fatalf("expected 3 reachable packages and 1 direct, got total=%d direct=%d", rep.TotalPackages, rep.DirectCount)
	}
	byName := map[string]toolchain.DependencyNode{}
	for _, n := range rep.Graph {
		byName[n.Name] = n
	}
	if _, hasUnused := byName["unused-lib"]; hasUnused {
		t.Fatalf("expected unused-lib not to be in project graph")
	}
	if byName["lib-c"].Version != "3.0.5" {
		t.Fatalf("lock version must be authoritative (3.0.5), not requested override, got %q", byName["lib-c"].Version)
	}
	if len(byName["lib-b"].Dependents) != 1 || byName["lib-b"].Dependents[0] != "lib-a" {
		t.Fatalf("expected lib-b dependent lib-a, got %+v", byName["lib-b"].Dependents)
	}
}

func TestAuditNodeJSMissingNpmFailsClosed(t *testing.T) {
	tmp := t.TempDir()
	nm := filepath.Join(tmp, "node_modules")
	if err := os.MkdirAll(nm, 0o755); err != nil {
		t.Fatal(err)
	}
	lock := `{"lockfileVersion":3,"packages":{"node_modules/lib-a":{"version":"1.0.0"}}}`
	if err := os.WriteFile(filepath.Join(nm, ".package-lock.json"), []byte(lock), 0o644); err != nil {
		t.Fatal(err)
	}
	rep := AuditNodeJS(context.Background(), tmp, `{"name":"demo","version":"1.0.0","dependencies":{"lib-a":"^1.0.0"}}`)
	if rep.OK {
		t.Fatalf("missing npm must not report OK=true: %+v", rep)
	}
	if rep.Error == "" {
		t.Fatal("missing npm must report a safe error reason")
	}
	step := buildAuditVerifyStep(rep)
	if step.OK {
		t.Fatalf("audit verify step must fail when npm audit did not run: %+v", step)
	}
}

func TestAuditNodeJSInvalidAuditOutputFailsClosed(t *testing.T) {
	tmp := t.TempDir()
	nm := filepath.Join(tmp, "node_modules")
	if err := os.MkdirAll(nm, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nm, ".package-lock.json"), []byte(`{"lockfileVersion":3,"packages":{"node_modules/lib-a":{"version":"1.0.0"}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	npmDir := filepath.Join(tmp, "runtime", "bin")
	if err := os.MkdirAll(npmDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(npmDir, "npm"), []byte("#!/bin/sh\necho not-json\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	rep := AuditNodeJS(context.Background(), tmp, `{"name":"demo","version":"1.0.0","dependencies":{"lib-a":"^1.0.0"}}`)
	if rep.OK || rep.Error == "" {
		t.Fatalf("malformed npm audit output must fail closed: %+v", rep)
	}
	if step := buildAuditVerifyStep(rep); step.OK {
		t.Fatalf("verify step must fail for malformed audit output: %+v", step)
	}
}

func TestBuildAuditVerifyStepFailsOnErrorEvenWithZeroTotal(t *testing.T) {
	step := buildAuditVerifyStep(toolchain.DependencyAuditReport{OK: false, Error: "npm audit timed out"})
	if step.OK {
		t.Fatalf("audit verify step must fail when report has an error")
	}
}

func TestBuildAuditVerifyStepFailsWhenVulnerabilitiesExist(t *testing.T) {
	step := buildAuditVerifyStep(toolchain.DependencyAuditReport{
		OK: false,
		Summary: toolchain.DependencyVulnSummary{
			High:  1,
			Total: 1,
		},
		Vulnerabilities: []toolchain.DependencyVulnerability{
			{Package: "vuln-pkg", Severity: "high", Via: []string{"lib-a"}, FixAvailable: "lib-a@2.0.0"},
		},
	})
	if step.OK {
		t.Fatalf("expected Dependency Security Audit step to fail when Total > 0")
	}
}
