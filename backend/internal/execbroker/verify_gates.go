package execbroker

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/governance"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandboxd"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/workspace"
)

func (s *VerifyService) evaluateServerOwnedGates(
	ctx context.Context,
	rec *SourceVerificationReceipt,
	caps CapabilityReport,
	desc WorkloadDescriptor,
	dt discoveredTree,
	workDir string,
	strictOK bool,
) {
	strictReason := caps.Sandbox.BlockedReason
	if strictReason == "" {
		strictReason = "strict OS sandbox unavailable"
	}
	rec.Checks = append(rec.Checks, checkBool("sandbox_isolation", "Strict OS Sandbox Isolation", true, strictOK, strictReason, "passed", "blocked"))

	if secErr := checkWorkDirSecurityHygiene(workDir, dt); secErr != nil {
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "security_hygiene", Name: "Secret File Hygiene Scan", Status: "failed", Required: true, Detail: secErr.Error()})
	} else {
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "security_hygiene", Name: "Secret File Hygiene Scan", Status: "passed", Required: true, Detail: "Path/extension and bounded token-pattern secret scan"})
	}

	if violations, lErr := governance.CheckDirLineLimits(workDir); lErr != nil {
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "max_file_lines", Name: "Max 800 Physical Lines Gate", Status: "failed", Required: true, Detail: lErr.Error()})
	} else if len(violations) > 0 {
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "max_file_lines", Name: "Max 800 Physical Lines Gate", Status: "failed", Required: true, Detail: governance.FormatLineViolations(violations)})
	} else {
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "max_file_lines", Name: "Max 800 Physical Lines Gate", Status: "passed", Required: true, Detail: "All applicable source/test files <= 800 physical lines"})
	}

	manifestBytes := map[string][]byte{}
	for _, rel := range dt.NestedManifestPaths {
		if raw, rErr := os.ReadFile(filepath.Join(workDir, filepath.FromSlash(rel))); rErr == nil {
			manifestBytes[rel] = raw
		}
	}
	if _, _, sbomDigest, sErr := governance.BuildCycloneDXSBOM(rec.ProjectID, manifestBytes); sErr != nil {
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "sbom_inventory", Name: "CycloneDX SBOM Inventory", Status: "failed", Required: true, Detail: sErr.Error()})
	} else {
		rec.SBOMDigest = sbomDigest
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "sbom_inventory", Name: "CycloneDX SBOM Inventory", Status: "passed", Required: true, Detail: "CycloneDX 1.6 structural-invariants-only digest=" + sbomDigest[:12]})
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "sbom_schema_conformance", Name: "CycloneDX 1.6 JSON Schema Conformance", Status: "blocked", Required: true, Detail: "structural invariants validated only; pinned CycloneDX 1.6 JSON Schema validator not provisioned"})
	}

	// Unknown / blank / unprovisioned language profiles MUST block rather than become non-applicable.
	if len(dt.Languages) == 0 || (len(dt.GoFiles) == 0 && len(dt.JSFiles) == 0 && len(dt.TSFiles) == 0 && len(dt.RustFiles) == 0 && desc.WorkloadKind != "sql") {
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "workload_support", Name: "Supported Language Verification Plan", Status: "blocked", Required: true, Detail: "no verifiable Go or Node.js source files discovered"})
	}
	proj, _ := workspace.DiscoverFromDir(workDir, rec.Revision, rec.TreeDigest)
	if proj.GoWorkspace != nil {
		gw := *proj.GoWorkspace
		gw.Replacements = append([]workspace.GoWorkspaceReplacement(nil), proj.GoWorkspace.Replacements...)
		rec.GoWorkspace = &gw
		if proj.GoWorkspace.Valid {
			rec.Checks = append(rec.Checks, VerificationCheck{ID: "go_workspace_policy", Name: "Go Workspace Policy", Status: "passed", Required: true, Detail: "validated go.work sha256=" + proj.GoWorkspace.SHA256 + " go.work.sum sha256=" + proj.GoWorkspace.WorkSumSHA256})
		} else {
			rec.Checks = append(rec.Checks, VerificationCheck{ID: "go_workspace_policy", Name: "Go Workspace Policy", Status: "failed", Required: true, Detail: "go.work rejected: " + proj.GoWorkspace.Reason})
		}
	}
	if dt.Languages["typescript"] {
		evaluateTypeScriptGate(ctx, rec, caps, dt, workDir, strictOK, proj)
	}
	if dt.Languages["rust"] {
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "rust_tests", Name: "Rust Build, Clippy & Critical Unit Tests", Status: "blocked", Required: true, Detail: "sandboxed Rust cargo/clippy/test toolchain not provisioned"})
	}

	if dt.Languages["go"] {
		evaluateGoGates(ctx, rec, caps, dt, workDir, strictOK, proj)
	}
	if dt.Languages["node"] {
		evaluateNodeGates(ctx, rec, caps, dt, workDir, strictOK)
	}

	if desc.WorkloadKind == "api" || desc.WorkloadKind == "fullstack" {
		if desc.OpenAPIPath == "" {
			rec.Checks = append(rec.Checks, VerificationCheck{ID: "openapi_spec", Name: "OpenAPI 3.1.0 Contract Spec", Status: "failed", Required: true, Detail: "OpenAPI 3.1.0 specification missing for API/fullstack workload"})
			rec.Checks = append(rec.Checks, VerificationCheck{ID: "api_runtime_contract", Name: "Live API Runtime Contract Verification", Status: "failed", Required: true, Detail: "OpenAPI 3.1.0 specification missing"})
		} else if _, _, oErr := InspectOpenAPI(ctx, s.src, rec.ProjectID, rec.Revision); oErr != nil {
			rec.Checks = append(rec.Checks, VerificationCheck{ID: "openapi_spec", Name: "OpenAPI 3.1.0 Contract Spec", Status: "failed", Required: true, Detail: oErr.Error()})
			rec.Checks = append(rec.Checks, VerificationCheck{ID: "api_runtime_contract", Name: "Live API Runtime Contract Verification", Status: "failed", Required: true, Detail: "OpenAPI 3.1.0 specification invalid"})
		} else {
			rec.Checks = append(rec.Checks, VerificationCheck{ID: "openapi_spec", Name: "OpenAPI 3.1.0 Contract Spec", Status: "passed", Required: true, Detail: "OpenAPI 3.1.0 validated"})
			evaluateAPIRuntimeContractGate(ctx, rec, caps, desc, workDir, strictOK)
		}
	}
	if desc.WorkloadKind == "web" || desc.WorkloadKind == "fullstack" {
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "browser_e2e", Name: "Sandboxed Browser E2E Verification", Status: "blocked", Required: true, Detail: "trusted sandboxed browser E2E verification runner not provisioned"})
	}
	if desc.WorkloadKind == "media" {
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "media_render", Name: "Sandboxed Media Verification", Status: "blocked", Required: true, Detail: "trusted sandboxed media verification gate not provisioned"})
	}

	if desc.WorkloadKind == "sql" {
		sqlInfo, sErr := InspectSQLWorkspace(ctx, s.src, rec.ProjectID, rec.Revision)
		if sErr != nil {
			rec.Checks = append(rec.Checks, VerificationCheck{ID: "sql_static", Name: "SQL Migration Plan Hints", Status: "failed", Required: true, Detail: sErr.Error()})
		} else {
			rec.Checks = append(rec.Checks, VerificationCheck{ID: "sql_static", Name: "SQL Migration Plan Hints", Status: "passed", Required: true, Detail: fmt.Sprintf("%d migration file(s) hashed", len(sqlInfo.Migrations))})
		}
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "sql_engine_exec", Name: "Engine SQL Migration Verification", Status: "blocked", Required: true, Detail: "raw SQL migration execution is BLOCKED by AGENTS.md §6"})
	}

	if s.attestationVerifier != nil {
		if detail, aErr := s.attestationVerifier.VerifyAttestation(ctx, rec); aErr != nil {
			rec.Checks = append(rec.Checks, VerificationCheck{
				ID:       "trusted_evidence_boundary",
				Name:     "Independent Trusted Verification Provenance",
				Status:   "failed",
				Required: true,
				Detail:   aErr.Error(),
			})
		} else {
			rec.Checks = append(rec.Checks, VerificationCheck{
				ID:       "trusted_evidence_boundary",
				Name:     "Independent Trusted Verification Provenance",
				Status:   "passed",
				Required: true,
				Detail:   detail,
			})
		}
		return
	}
	rec.Checks = append(rec.Checks, VerificationCheck{
		ID:       "trusted_evidence_boundary",
		Name:     "Independent Trusted Verification Provenance",
		Status:   "blocked",
		Required: true,
		Detail:   "High-Code verified promotion remains fail-closed: out-of-process TrustedAttestationVerifier is not provisioned (see docs/trusted-verification-provisioning.md)",
	})
}

func evaluateTypeScriptGate(ctx context.Context, rec *SourceVerificationReceipt, caps CapabilityReport, dt discoveredTree, workDir string, strictOK bool, proj workspace.Project) {
	if len(dt.PackageJSONs) > 0 {
		extDeps, missingLock := inspectNodeManifests(workDir, dt)
		if missingLock != "" {
			rec.Checks = append(rec.Checks, VerificationCheck{ID: "dependency_integrity", Name: "TypeScript Lockfile Integrity", Status: "failed", Required: true, Detail: "missing lockfile for " + missingLock})
			rec.Checks = append(rec.Checks, VerificationCheck{ID: "vulnerability_audit", Name: "TypeScript Vulnerability Audit", Status: "blocked", Required: true, Detail: "npm audit requires online/offline advisory cache"})
		} else if extDeps > 0 {
			rec.Checks = append(rec.Checks, VerificationCheck{ID: "dependency_integrity", Name: "TypeScript Lockfile Integrity", Status: "blocked", Required: true, Detail: "third-party npm dependency restoration not provisioned in offline sandbox"})
			rec.Checks = append(rec.Checks, VerificationCheck{ID: "vulnerability_audit", Name: "TypeScript Vulnerability Audit", Status: "blocked", Required: true, Detail: "npm audit database not provisioned in offline sandbox"})
		}
	}
	if !strictOK {
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "typecheck", Name: "TypeScript Typecheck", Status: "blocked", Required: true, Detail: "strict sandbox unavailable"})
		return
	}
	tscProbe, err := VerifyTrustedAdmission(caps, "tsc", false)
	if err != nil {
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "typecheck", Name: "TypeScript Typecheck", Status: "blocked", Required: true, Detail: err.Error()})
		return
	}
	if nodeProbe := caps.Toolchains["node"]; nodeProbe.Status == StatusSupported {
		seen := make(map[string]bool, len(tscProbe.ReadOnlyPaths))
		for _, p := range tscProbe.ReadOnlyPaths {
			seen[p] = true
		}
		for _, p := range nodeProbe.ReadOnlyPaths {
			if !seen[p] {
				tscProbe.ReadOnlyPaths = append(tscProbe.ReadOnlyPaths, p)
				seen[p] = true
			}
		}
	}
	// Typecheck each TypeScript component in its own directory/tsconfig.
	type tsTarget struct {
		id      string
		taskDir string
		comp    workspace.Component
	}
	var targets []tsTarget
	for _, c := range proj.Components {
		if c.Language != "typescript" {
			continue
		}
		dir := workDir
		if c.TaskWorkDir != "" {
			dir = filepath.Join(workDir, filepath.FromSlash(c.TaskWorkDir))
		}
		if _, statErr := os.Stat(filepath.Join(dir, "tsconfig.json")); statErr == nil {
			targets = append(targets, tsTarget{id: c.ID, taskDir: dir, comp: c})
		}
	}
	if len(targets) == 0 {
		if _, statErr := os.Stat(filepath.Join(workDir, "tsconfig.json")); statErr == nil {
			targets = append(targets, tsTarget{id: "root", taskDir: workDir})
		}
	}
	if len(targets) == 0 {
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "typecheck", Name: "TypeScript Typecheck", Status: "failed", Required: true, Detail: "no tsconfig.json found for TypeScript component"})
	} else {
		var failures []string
		for _, target := range targets {
			env := workspaceEnv(proj, target.comp, workDir, target.taskDir)
			out, _, tErr := runSandboxedVerifyCmdAt(ctx, tscProbe, workDir, target.taskDir, []string{"--noEmit"}, "", env)
			if tErr != nil {
				failures = append(failures, fmt.Sprintf("%s: %s", target.id, sanitizeWorkDirText(out, workDir)))
			}
		}
		if len(failures) > 0 {
			rec.Checks = append(rec.Checks, VerificationCheck{ID: "typecheck", Name: "TypeScript Typecheck", Status: "failed", Required: true, Detail: strings.Join(failures, "\n")})
		} else {
			rec.Checks = append(rec.Checks, VerificationCheck{ID: "typecheck", Name: "TypeScript Typecheck", Status: "passed", Required: true, Detail: fmt.Sprintf("tsc --noEmit passed for %d component(s)", len(targets))})
		}
	}
	rec.Checks = append(rec.Checks, VerificationCheck{ID: "tests_coverage", Name: "TypeScript Critical Unit Tests", Status: "blocked", Required: true, Detail: "sandboxed TypeScript test runner not provisioned"})
}

func evaluateGoGates(ctx context.Context, rec *SourceVerificationReceipt, caps CapabilityReport, dt discoveredTree, workDir string, strictOK bool, proj workspace.Project) {
	rec.CoverageApplicable = false
	extMods, missingSum := inspectGoModules(workDir, dt)
	if missingSum != "" {
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "dependency_integrity", Name: "Go Dependency Lockfile Integrity", Status: "failed", Required: true, Detail: "missing go.sum for " + missingSum})
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "vulnerability_audit", Name: "Go Vulnerability Audit", Status: "blocked", Required: true, Detail: "external modules require govulncheck and offline module cache"})
	} else if len(extMods) > 0 {
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "dependency_integrity", Name: "Go Dependency Lockfile Integrity", Status: "blocked", Required: true, Detail: "external Go module restoration/offline mirror not provisioned in sandbox"})
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "vulnerability_audit", Name: "Go Vulnerability Audit", Status: "blocked", Required: true, Detail: "govulncheck database not provisioned in offline sandbox"})
	} else {
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "dependency_integrity", Name: "Go Dependency Lockfile Integrity", Status: "passed", Required: true, Detail: "zero external Go modules; stdlib-only"})
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "vulnerability_audit", Name: "Go Vulnerability Audit", Status: "blocked", Required: true, Detail: "runtime/stdlib advisory database (govulncheck) not provisioned in offline sandbox; cannot verify zero Go stdlib CVEs"})
	}

	if !strictOK {
		rec.Checks = append(rec.Checks,
			VerificationCheck{ID: "build", Name: "Go Build", Status: "blocked", Required: true, Detail: "strict sandbox unavailable"},
			VerificationCheck{ID: "lint_static", Name: "Go Vet", Status: "blocked", Required: true, Detail: "strict sandbox unavailable"},
			VerificationCheck{ID: "tests_coverage", Name: "Go Critical Unit Tests", Status: "blocked", Required: true, Detail: "strict sandbox unavailable"},
		)
		return
	}
	probe, err := VerifyTrustedAdmission(caps, "go", false)
	if err != nil {
		rec.Checks = append(rec.Checks,
			VerificationCheck{ID: "build", Name: "Go Build", Status: "blocked", Required: true, Detail: err.Error()},
			VerificationCheck{ID: "lint_static", Name: "Go Vet", Status: "blocked", Required: true, Detail: err.Error()},
			VerificationCheck{ID: "tests_coverage", Name: "Go Critical Unit Tests", Status: "blocked", Required: true, Detail: err.Error()},
		)
		return
	}
	if proj.GoWorkspace != nil && !proj.GoWorkspace.Valid {
		rec.Checks = append(rec.Checks,
			VerificationCheck{ID: "build", Name: "Go Build", Status: "failed", Required: true, Detail: "go.work rejected: " + proj.GoWorkspace.Reason},
			VerificationCheck{ID: "lint_static", Name: "Go Vet", Status: "failed", Required: true, Detail: "go.work rejected: " + proj.GoWorkspace.Reason},
			VerificationCheck{ID: "tests_coverage", Name: "Go Critical Unit Tests", Status: "failed", Required: true, Detail: "go.work rejected: " + proj.GoWorkspace.Reason},
		)
		return
	}
	type goTarget struct {
		id      string
		taskDir string
		comp    workspace.Component
	}
	var targets []goTarget
	for _, c := range proj.Components {
		if c.Language != "go" {
			continue
		}
		dir := workDir
		if c.TaskWorkDir != "" {
			dir = filepath.Join(workDir, filepath.FromSlash(c.TaskWorkDir))
		}
		targets = append(targets, goTarget{id: c.ID, taskDir: dir, comp: c})
	}
	if len(targets) == 0 && len(dt.GoMods) > 0 {
		for _, modRel := range dt.GoMods {
			dir := filepath.Join(workDir, filepath.Dir(filepath.FromSlash(modRel)))
			targets = append(targets, goTarget{id: filepath.ToSlash(filepath.Dir(modRel)), taskDir: dir})
		}
	}

	var buildFailures, lintFailures, testFailures []string
	totalPassedTests, totalPassedPkgs := 0, 0
	for _, target := range targets {
		env := workspaceEnv(proj, target.comp, workDir, target.taskDir)
		if bOut, _, bErr := runSandboxedVerifyCmdAt(ctx, probe, workDir, target.taskDir, []string{"build", "./..."}, "", env); bErr != nil {
			buildFailures = append(buildFailures, fmt.Sprintf("%s: %s", target.id, sanitizeWorkDirText(bOut, workDir)))
		}
		if vOut, _, vErr := runSandboxedVerifyCmdAt(ctx, probe, workDir, target.taskDir, []string{"vet", "./..."}, "", env); vErr != nil {
			lintFailures = append(lintFailures, fmt.Sprintf("%s: %s", target.id, sanitizeWorkDirText(vOut, workDir)))
		} else {
			gofmtPath := filepath.Join(filepath.Dir(probe.BinaryPath), "gofmt")
			if _, statErr := os.Stat(gofmtPath); statErr == nil {
				gfProbe := probe
				gfProbe.BinaryPath = gofmtPath
				if gfOut, _, gfErr := runSandboxedVerifyCmdAt(ctx, gfProbe, workDir, target.taskDir, []string{"-l", "."}, "", env); gfErr != nil || strings.TrimSpace(gfOut) != "" {
					lintFailures = append(lintFailures, fmt.Sprintf("%s: gofmt required: %s", target.id, strings.TrimSpace(gfOut)))
				}
			}
		}
		if tErr := checkWorkDirTamperHygiene(target.taskDir, dt.GoFiles); tErr != nil {
			testFailures = append(testFailures, fmt.Sprintf("%s: %s", target.id, tErr.Error()))
			continue
		}
		tOut, _, tErr := runSandboxedVerifyCmdAt(ctx, probe, workDir, target.taskDir, []string{"test", "-json", "./..."}, "", env)
		passedTests, failedTests, passedPkgs, failedPkgs := parseGoTestJSON(tOut)
		if tErr != nil || failedTests > 0 || failedPkgs > 0 || passedTests == 0 || passedPkgs == 0 {
			detail := sanitizeWorkDirText(tOut, workDir)
			if (passedTests == 0 || passedPkgs == 0) && tErr == nil {
				detail = "no passing Go test packages executed"
			}
			testFailures = append(testFailures, fmt.Sprintf("%s: %s", target.id, detail))
			continue
		}
		totalPassedTests += passedTests
		totalPassedPkgs += passedPkgs
	}
	if len(targets) == 0 {
		buildFailures = append(buildFailures, "no Go component discovered")
	}
	if len(buildFailures) > 0 {
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "build", Name: "Go Build", Status: "failed", Required: true, Detail: strings.Join(buildFailures, "\n")})
	} else {
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "build", Name: "Go Build", Status: "passed", Required: true, Detail: fmt.Sprintf("go build ./... passed for %d component(s)", len(targets))})
	}
	if len(lintFailures) > 0 {
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "lint_static", Name: "Go Vet & Format", Status: "failed", Required: true, Detail: strings.Join(lintFailures, "\n")})
	} else {
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "lint_static", Name: "Go Vet & Format", Status: "passed", Required: true, Detail: "go vet ./... and gofmt -l . passed"})
	}
	if len(testFailures) > 0 || totalPassedTests == 0 || totalPassedPkgs == 0 {
		detail := strings.Join(testFailures, "\n")
		if detail == "" {
			detail = "no passing Go tests executed"
		}
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "tests_coverage", Name: "Go Critical Unit Tests", Status: "failed", Required: true, Detail: detail})
		return
	}
	rec.CoverageApplicable = false
	rec.Checks = append(rec.Checks, VerificationCheck{ID: "tests_coverage", Name: "Go Critical Unit Tests", Status: "passed", Required: true, Detail: fmt.Sprintf("%d passing Go tests across %d packages (numerical coverage optional)", totalPassedTests, totalPassedPkgs)})
}

func evaluateNodeGates(ctx context.Context, rec *SourceVerificationReceipt, caps CapabilityReport, dt discoveredTree, workDir string, strictOK bool) {
	rec.CoverageApplicable = false
	extDeps, missingLock := inspectNodeManifests(workDir, dt)
	if missingLock != "" {
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "dependency_integrity", Name: "Node.js Lockfile Integrity", Status: "failed", Required: true, Detail: "missing lockfile for " + missingLock})
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "vulnerability_audit", Name: "Node.js Vulnerability Audit", Status: "blocked", Required: true, Detail: "npm audit requires online/offline advisory cache"})
	} else if extDeps > 0 {
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "dependency_integrity", Name: "Node.js Lockfile Integrity", Status: "blocked", Required: true, Detail: "third-party npm dependency restoration not provisioned in offline sandbox"})
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "vulnerability_audit", Name: "Node.js Vulnerability Audit", Status: "blocked", Required: true, Detail: "npm audit database not provisioned in offline sandbox"})
	} else {
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "dependency_integrity", Name: "Node.js Lockfile Integrity", Status: "passed", Required: true, Detail: "zero third-party npm packages; stdlib-only"})
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "vulnerability_audit", Name: "Node.js Vulnerability Audit", Status: "blocked", Required: true, Detail: "runtime/stdlib advisory database (Node.js CVE feed) not provisioned in offline sandbox; cannot verify zero runtime CVEs"})
	}

	if !strictOK {
		rec.Checks = append(rec.Checks,
			VerificationCheck{ID: "build", Name: "Node.js Syntax Check", Status: "blocked", Required: true, Detail: "strict sandbox unavailable"},
			VerificationCheck{ID: "tests_coverage", Name: "Node.js Critical Unit Tests", Status: "blocked", Required: true, Detail: "strict sandbox unavailable"},
		)
		return
	}
	probe, err := VerifyTrustedAdmission(caps, "node", false)
	if err != nil {
		rec.Checks = append(rec.Checks,
			VerificationCheck{ID: "build", Name: "Node.js Syntax Check", Status: "blocked", Required: true, Detail: err.Error()},
			VerificationCheck{ID: "tests_coverage", Name: "Node.js Critical Unit Tests", Status: "blocked", Required: true, Detail: err.Error()},
		)
		return
	}

	for _, rel := range dt.JSFiles {
		if cOut, _, cErr := runSandboxedVerifyCmd(ctx, probe, workDir, []string{"--check", rel}, ""); cErr != nil {
			rec.Checks = append(rec.Checks, VerificationCheck{ID: "build", Name: "Node.js Syntax Check", Status: "failed", Required: true, Detail: fmt.Sprintf("%s: %s", rel, sanitizeWorkDirText(cOut, workDir))})
			rec.Checks = append(rec.Checks, VerificationCheck{ID: "tests_coverage", Name: "Node.js Critical Unit Tests", Status: "failed", Required: true, Detail: "skipped due to syntax error"})
			return
		}
	}
	rec.Checks = append(rec.Checks, VerificationCheck{ID: "build", Name: "Node.js Syntax Check", Status: "passed", Required: true, Detail: fmt.Sprintf("%d JS/MJS files checked", len(dt.JSFiles))})

	if tErr := checkWorkDirTamperHygiene(workDir, dt.JSFiles); tErr != nil {
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "tests_coverage", Name: "Node.js Critical Unit Tests", Status: "failed", Required: true, Detail: tErr.Error()})
		return
	}

	args := []string{
		"--test",
		"--test-reporter=tap", "--test-reporter-destination=stdout",
	}
	tOut, _, tErr := runSandboxedVerifyCmd(ctx, probe, workDir, args, "")
	totalTests, passCount, failCount, cancelledCount := parseTAPSummary(tOut)
	if tErr != nil || failCount > 0 || cancelledCount > 0 || passCount == 0 || totalTests == 0 || passCount != totalTests {
		detail := sanitizeWorkDirText(tOut, workDir)
		if passCount == 0 && tErr == nil {
			detail = "no passing Node.js tests executed (0 passed)"
		}
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "tests_coverage", Name: "Node.js Critical Unit Tests", Status: "failed", Required: true, Detail: detail})
		return
	}
	rec.CoverageApplicable = false
	rec.Checks = append(rec.Checks, VerificationCheck{ID: "tests_coverage", Name: "Node.js Critical Unit Tests", Status: "passed", Required: true, Detail: fmt.Sprintf("%d passing Node.js tests (numerical coverage optional)", passCount)})
}

func inspectGoModules(workDir string, dt discoveredTree) (extMods []string, missingSum string) {
	for _, rel := range dt.GoMods {
		raw, err := os.ReadFile(filepath.Join(workDir, filepath.FromSlash(rel)))
		if err != nil {
			continue
		}
		hasExt := false
		inBlock := false
		sc := bufio.NewScanner(bytes.NewReader(raw))
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if idx := strings.Index(line, "//"); idx >= 0 {
				line = strings.TrimSpace(line[:idx])
			}
			if line == "" {
				continue
			}
			if strings.HasPrefix(line, "require (") || line == "require(" {
				inBlock = true
				continue
			}
			if inBlock && line == ")" {
				inBlock = false
				continue
			}
			if inBlock || strings.HasPrefix(line, "require ") {
				mod := strings.TrimSpace(strings.TrimPrefix(line, "require "))
				if fields := strings.Fields(mod); len(fields) >= 2 {
					extMods = append(extMods, fields[0])
					hasExt = true
				}
			}
		}
		dir := filepath.ToSlash(filepath.Dir(rel))
		if hasExt && !dt.GoSums[dir] {
			missingSum = rel
		}
	}
	return extMods, missingSum
}

func nodeWorkspaceLockAvailable(workDir string, dt discoveredTree, dir string) bool {
	if dt.NodeLockDirs[dir] {
		return true
	}
	cur := dir
	for {
		if dt.NodeLockDirs[cur] {
			pkgRel := "package.json"
			if cur != "" {
				pkgRel = cur + "/package.json"
			}
			if raw, err := os.ReadFile(filepath.Join(workDir, filepath.FromSlash(pkgRel))); err == nil {
				var pkg struct {
					Workspaces json.RawMessage `json:"workspaces"`
				}
				if json.Unmarshal(raw, &pkg) == nil {
					var patterns []string
					if json.Unmarshal(pkg.Workspaces, &patterns) != nil {
						var obj struct {
							Packages []string `json:"packages"`
						}
						if json.Unmarshal(pkg.Workspaces, &obj) == nil {
							patterns = obj.Packages
						}
					}
					memberRel := dir
					if cur != "" {
						if !strings.HasPrefix(dir, cur+"/") {
							goto parent
						}
						memberRel = strings.TrimPrefix(dir, cur+"/")
					}
					for _, pattern := range patterns {
						if matched, supported := workspace.MatchWorkspacePattern(pattern, memberRel); supported && matched {
							return true
						}
					}
				}
			}
		}
	parent:
		if cur == "" {
			return false
		}
		if i := strings.LastIndex(cur, "/"); i >= 0 {
			cur = cur[:i]
		} else {
			cur = ""
		}
	}
}

func inspectNodeManifests(workDir string, dt discoveredTree) (extDeps int, missingLock string) {
	for _, rel := range dt.PackageJSONs {
		raw, err := os.ReadFile(filepath.Join(workDir, filepath.FromSlash(rel)))
		if err != nil {
			continue
		}
		var pkg struct {
			Dependencies         map[string]string `json:"dependencies"`
			DevDependencies      map[string]string `json:"devDependencies"`
			OptionalDependencies map[string]string `json:"optionalDependencies"`
		}
		if json.Unmarshal(raw, &pkg) != nil {
			continue
		}
		n := len(pkg.Dependencies) + len(pkg.DevDependencies) + len(pkg.OptionalDependencies)
		extDeps += n
		dir := filepath.ToSlash(filepath.Dir(rel))
		if dir == "." {
			dir = ""
		}
		if n > 0 && !nodeWorkspaceLockAvailable(workDir, dt, dir) {
			missingLock = rel
		}
	}
	return extDeps, missingLock
}

func parseGoTestJSON(out string) (passedTests, failedTests, passedPkgs, failedPkgs int) {
	sc := bufio.NewScanner(strings.NewReader(out))
	for sc.Scan() {
		var ev struct {
			Action  string `json:"Action"`
			Package string `json:"Package"`
			Test    string `json:"Test"`
		}
		if json.Unmarshal([]byte(sc.Text()), &ev) != nil {
			continue
		}
		if ev.Test != "" {
			switch ev.Action {
			case "pass":
				passedTests++
			case "fail":
				failedTests++
			}
		} else if ev.Package != "" {
			switch ev.Action {
			case "pass":
				passedPkgs++
			case "fail":
				failedPkgs++
			}
		}
	}
	return passedTests, failedTests, passedPkgs, failedPkgs
}

func validateGoCoverageProfile(goFiles []string, raw []byte) bool {
	if len(bytes.TrimSpace(raw)) == 0 {
		return false
	}
	known := make(map[string]bool)
	for _, f := range goFiles {
		slash := filepath.ToSlash(f)
		if strings.HasSuffix(slash, "_test.go") {
			continue
		}
		known[slash] = true
	}
	if len(known) == 0 {
		return false
	}
	sc := bufio.NewScanner(bytes.NewReader(raw))
	if !sc.Scan() || strings.TrimSpace(sc.Text()) != "mode: atomic" {
		return false
	}
	seenBlocks := map[string]bool{}
	coveredFiles := map[string]bool{}
	validLines := 0
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		colon := strings.LastIndex(line, ":")
		if colon <= 0 {
			return false
		}
		filePart := filepath.ToSlash(line[:colon])
		restFields := strings.Fields(line[colon+1:])
		if len(restFields) != 3 {
			return false
		}
		stmts, sErr := strconv.Atoi(restFields[1])
		cnt, cErr := strconv.Atoi(restFields[2])
		if sErr != nil || cErr != nil || stmts < 0 || cnt < 0 {
			return false
		}
		blockKey := filePart + ":" + restFields[0]
		if seenBlocks[blockKey] {
			return false
		}
		seenBlocks[blockKey] = true
		matchedFile := ""
		for kf := range known {
			if filePart == kf || strings.HasSuffix(filePart, "/"+kf) {
				matchedFile = kf
				break
			}
		}
		if matchedFile == "" {
			return false
		}
		coveredFiles[matchedFile] = true
		validLines++
	}
	if validLines == 0 {
		return false
	}
	return len(coveredFiles) == len(known)
}

func runSandboxedVerifyCmd(ctx context.Context, probe ToolProbe, workDir string, args []string, outDir string) (string, string, error) {
	return runSandboxedVerifyCmdAt(ctx, probe, workDir, workDir, args, outDir, nil)
}

func runSandboxedVerifyCmdAt(ctx context.Context, probe ToolProbe, workDir, taskDir string, args []string, outDir string, extraEnv []string) (string, string, error) {
	if taskDir == "" {
		taskDir = workDir
	}
	runCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	cmdArgs := append(append([]string(nil), probe.BinaryArgs...), args...)
	cmd := exec.CommandContext(runCtx, probe.BinaryPath, cmdArgs...)
	cmd.Dir = taskDir
	limits := sandboxd.DefaultRuntimeLimits()
	baseEnv := buildSanitizedToolEnv(probe, sandboxd.SandboxHomeDir(workDir), sandboxd.SandboxTmpDir(workDir), sandboxd.SandboxScratchRoot(workDir), limits.MemoryMB)
	cmd.Env = appendToolEnv(baseEnv, extraEnv)
	out := &boundedBuffer{limit: maxVerifyOutputBytes}
	cmd.Stdout = out
	cmd.Stderr = out
	cleanup, err := sandboxd.PrepareIsolatedWorkload("verify", workDir, cmd, sandboxd.SandboxOptions{
		ToolchainDir:     filepath.Dir(probe.BinaryPath),
		ExtraReadPaths:   probe.ReadOnlyPaths,
		TmpDir:           sandboxd.SandboxTmpDir(workDir),
		OutputBindDir:    outDir,
		ReadOnlyWorkDir:  true,
		TmpfsSizeBytes:   defaultActiveQuotaBytes,
		QuotaScratchDirs: sandboxQuotaDirs,
		IsolateNet:       true,
		Limits:           limits,
	})
	if cleanup != nil {
		defer cleanup()
	}
	if err != nil {
		return "", "", err
	}
	err = cmd.Run()
	return out.String(), outDir, err
}

func checkBool(id, name string, req, ok bool, detail, passStatus, failStatus string) VerificationCheck {
	if ok {
		return VerificationCheck{ID: id, Name: name, Status: passStatus, Required: req}
	}
	return VerificationCheck{ID: id, Name: name, Status: failStatus, Required: req, Detail: detail}
}

var _ = sourcefiles.ErrNotFound
