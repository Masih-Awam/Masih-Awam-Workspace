package execbroker

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandboxd"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
)

var goTotalCovRe = regexp.MustCompile(`total:\s+\(statements\)\s+([0-9]+(?:\.[0-9]+)?)%`)

type discoveredTree struct {
	Languages           map[string]bool
	NestedManifestPaths []string
	GoMods              []string
	GoSums              map[string]bool
	PackageJSONs        []string
	NodeLockDirs        map[string]bool
	CargoTomls          []string
	CargoLocks          map[string]bool
	JSFiles             []string
	JSSourceFiles       []string
	TSFiles             []string
	RustFiles           []string
	GoFiles             []string
}

func scanWorkDirTree(workDir string) (discoveredTree, error) {
	dt := discoveredTree{
		Languages:    map[string]bool{},
		GoSums:       map[string]bool{},
		NodeLockDirs: map[string]bool{},
		CargoLocks:   map[string]bool{},
	}
	err := filepath.WalkDir(workDir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, rErr := filepath.Rel(workDir, p)
		if rErr != nil {
			return rErr
		}
		slash := filepath.ToSlash(rel)
		if d.IsDir() {
			if slash == "." {
				return nil
			}
			base := d.Name()
			if base == ".git" || base == ".mawam" || base == "node_modules" || base == "target" || base == ".venv" || base == ".execbroker" {
				return filepath.SkipDir
			}
			return nil
		}
		base := d.Name()
		dir := filepath.ToSlash(filepath.Dir(slash))
		switch base {
		case "go.mod":
			dt.Languages["go"] = true
			dt.NestedManifestPaths = append(dt.NestedManifestPaths, slash)
			dt.GoMods = append(dt.GoMods, slash)
		case "go.sum":
			dt.NestedManifestPaths = append(dt.NestedManifestPaths, slash)
			dt.GoSums[dir] = true
		case "package.json":
			dt.NestedManifestPaths = append(dt.NestedManifestPaths, slash)
			dt.PackageJSONs = append(dt.PackageJSONs, slash)
		case "package-lock.json", "pnpm-lock.yaml", "yarn.lock":
			dt.NestedManifestPaths = append(dt.NestedManifestPaths, slash)
			dt.NodeLockDirs[dir] = true
		case "Cargo.toml":
			dt.Languages["rust"] = true
			dt.NestedManifestPaths = append(dt.NestedManifestPaths, slash)
			dt.CargoTomls = append(dt.CargoTomls, slash)
		case "Cargo.lock":
			dt.NestedManifestPaths = append(dt.NestedManifestPaths, slash)
			dt.CargoLocks[dir] = true
		case "mawam.workspace.json":
			dt.NestedManifestPaths = append(dt.NestedManifestPaths, slash)
		}
		ext := strings.ToLower(filepath.Ext(base))
		switch ext {
		case ".go":
			dt.Languages["go"] = true
			dt.GoFiles = append(dt.GoFiles, slash)
		case ".js", ".mjs", ".cjs":
			dt.Languages["node"] = true
			dt.JSFiles = append(dt.JSFiles, slash)
			if !isNodeTestFile(slash) {
				dt.JSSourceFiles = append(dt.JSSourceFiles, slash)
			}
		case ".ts", ".tsx":
			dt.Languages["typescript"] = true
			dt.TSFiles = append(dt.TSFiles, slash)
		case ".rs":
			dt.Languages["rust"] = true
			dt.RustFiles = append(dt.RustFiles, slash)
		}
		return nil
	})
	sort.Strings(dt.NestedManifestPaths)
	sort.Strings(dt.GoMods)
	sort.Strings(dt.PackageJSONs)
	sort.Strings(dt.JSFiles)
	sort.Strings(dt.JSSourceFiles)
	return dt, err
}

func isNodeTestFile(slash string) bool {
	low := strings.ToLower(slash)
	return strings.HasSuffix(low, ".test.js") ||
		strings.HasSuffix(low, ".test.mjs") ||
		strings.HasSuffix(low, ".test.cjs") ||
		strings.Contains(low, "/test/") ||
		strings.HasPrefix(low, "test/")
}

func computeManifestsDigest(workDir string, manifestPaths []string) string {
	h := sha256.New()
	for _, rel := range manifestPaths {
		if raw, err := os.ReadFile(filepath.Join(workDir, filepath.FromSlash(rel))); err == nil {
			h.Write([]byte(rel))
			h.Write([]byte{0})
			h.Write(raw)
			h.Write([]byte{0})
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

func checkWorkDirSecurityHygiene(workDir string, dt discoveredTree) error {
	var foundSecret string
	_ = filepath.WalkDir(workDir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		base := strings.ToLower(d.Name())
		if base == ".env" || strings.HasPrefix(base, ".env.") || strings.HasSuffix(base, ".pem") || strings.HasSuffix(base, ".key") {
			foundSecret = d.Name()
			return errors.New("stop")
		}
		return nil
	})
	if foundSecret != "" {
		return fmt.Errorf("secret file %q must not be committed in publishable source", foundSecret)
	}
	for _, rel := range dt.CargoTomls {
		if raw, err := os.ReadFile(filepath.Join(workDir, filepath.FromSlash(rel))); err == nil {
			if reason := validateCargoTomlSemantic(string(raw)); reason != "" {
				return errors.New(reason)
			}
		}
	}
	return nil
}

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
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "security_hygiene", Name: "Secret File Hygiene Scan", Status: "passed", Required: true, Detail: "Path/extension secret hygiene scan (not a universal secret detector)"})
	}

	// Unknown / blank / unprovisioned language profiles MUST block rather than become non-applicable.
	if len(dt.Languages) == 0 || (len(dt.GoFiles) == 0 && len(dt.JSFiles) == 0 && len(dt.TSFiles) == 0 && len(dt.RustFiles) == 0 && desc.WorkloadKind != "sql") {
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "workload_support", Name: "Supported Language Verification Plan", Status: "blocked", Required: true, Detail: "no verifiable Go or Node.js source files discovered"})
	}
	if dt.Languages["typescript"] {
		evaluateTypeScriptGate(ctx, rec, caps, dt, workDir, strictOK)
	}
	if dt.Languages["rust"] {
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "rust_coverage", Name: "Rust Build, Clippy & Coverage", Status: "blocked", Required: true, Detail: "cargo-llvm-cov/tarpaulin not provisioned in sandbox"})
	}

	if dt.Languages["go"] {
		evaluateGoGates(ctx, rec, caps, dt, workDir, strictOK)
	}
	if dt.Languages["node"] {
		evaluateNodeGates(ctx, rec, caps, dt, workDir, strictOK)
	}

	if desc.WorkloadKind == "api" || desc.WorkloadKind == "fullstack" {
		if desc.OpenAPIPath == "" {
			rec.Checks = append(rec.Checks, VerificationCheck{ID: "openapi_spec", Name: "OpenAPI 3.1.0 Contract Spec", Status: "failed", Required: true, Detail: "OpenAPI 3.1.0 specification missing for API/fullstack workload"})
		} else if _, _, oErr := InspectOpenAPI(ctx, s.src, rec.ProjectID, rec.Revision); oErr != nil {
			rec.Checks = append(rec.Checks, VerificationCheck{ID: "openapi_spec", Name: "OpenAPI 3.1.0 Contract Spec", Status: "failed", Required: true, Detail: oErr.Error()})
		} else {
			rec.Checks = append(rec.Checks, VerificationCheck{ID: "openapi_spec", Name: "OpenAPI 3.1.0 Contract Spec", Status: "passed", Required: true, Detail: "OpenAPI 3.1.0 validated"})
		}
	}
	if desc.WorkloadKind == "web" || desc.WorkloadKind == "fullstack" {
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "browser_e2e", Name: "Sandboxed Browser E2E Verification", Status: "blocked", Required: true, Detail: "trusted sandboxed browser E2E verification runner not provisioned"})
	}
	if desc.WorkloadKind == "media" {
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "media_render", Name: "Sandboxed Media Verification", Status: "blocked", Required: true, Detail: "trusted sandboxed media verification gate not provisioned"})
	}

	if desc.WorkloadKind == "sql" {
		sqlInfo, sErr := InspectSQLWorkspace(ctx, s.src, rec.ProjectID)
		if sErr != nil {
			rec.Checks = append(rec.Checks, VerificationCheck{ID: "sql_static", Name: "SQL Migration Plan Hints", Status: "failed", Required: true, Detail: sErr.Error()})
		} else {
			rec.Checks = append(rec.Checks, VerificationCheck{ID: "sql_static", Name: "SQL Migration Plan Hints", Status: "passed", Required: true, Detail: fmt.Sprintf("%d migration file(s) hashed", len(sqlInfo.Migrations))})
		}
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "sql_engine_exec", Name: "Engine SQL Migration Verification", Status: "blocked", Required: true, Detail: "raw SQL migration execution is BLOCKED by AGENTS.md §6"})
	}
}

func evaluateTypeScriptGate(ctx context.Context, rec *SourceVerificationReceipt, caps CapabilityReport, dt discoveredTree, workDir string, strictOK bool) {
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
	if nm := linkManagedNodeModules(workDir); nm != "" {
		if valid, vErr := validateApprovedRoot(nm); vErr == nil {
			seen := false
			for _, p := range tscProbe.ReadOnlyPaths {
				if p == valid {
					seen = true
					break
				}
			}
			if !seen {
				tscProbe.ReadOnlyPaths = append(tscProbe.ReadOnlyPaths, valid)
			}
		}
	}
	out, _, err := runSandboxedVerifyCmd(ctx, tscProbe, workDir, []string{"--noEmit"}, "")
	if err != nil {
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "typecheck", Name: "TypeScript Typecheck", Status: "failed", Required: true, Detail: sanitizeWorkDirText(out, workDir)})
	} else {
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "typecheck", Name: "TypeScript Typecheck", Status: "passed", Required: true, Detail: "tsc --noEmit passed"})
	}
	rec.Checks = append(rec.Checks, VerificationCheck{ID: "tests_coverage", Name: "TypeScript Tests & Coverage (>90%)", Status: "blocked", Required: true, Detail: "TypeScript instrumented test & coverage runner (>90%) not provisioned in sandbox"})
}

func evaluateGoGates(ctx context.Context, rec *SourceVerificationReceipt, caps CapabilityReport, dt discoveredTree, workDir string, strictOK bool) {
	rec.CoverageApplicable = true
	extMods, missingSum := inspectGoModules(workDir, dt)
	if missingSum != "" {
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "dependency_integrity", Name: "Go Dependency Lockfile Integrity", Status: "failed", Required: true, Detail: "missing go.sum for " + missingSum})
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "vulnerability_audit", Name: "Go Vulnerability Audit", Status: "blocked", Required: true, Detail: "external modules require govulncheck and offline module cache"})
	} else if len(extMods) > 0 {
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "dependency_integrity", Name: "Go Dependency Lockfile Integrity", Status: "blocked", Required: true, Detail: "external Go module restoration/offline mirror not provisioned in sandbox"})
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "vulnerability_audit", Name: "Go Vulnerability Audit", Status: "blocked", Required: true, Detail: "govulncheck database not provisioned in offline sandbox"})
	} else {
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "dependency_integrity", Name: "Go Dependency Lockfile Integrity", Status: "passed", Required: true, Detail: "zero external Go modules; stdlib-only"})
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "vulnerability_audit", Name: "Go Vulnerability Audit", Status: "passed", Required: true, Detail: "zero external Go modules; stdlib-only"})
	}

	if !strictOK {
		rec.Checks = append(rec.Checks,
			VerificationCheck{ID: "build", Name: "Go Build", Status: "blocked", Required: true, Detail: "strict sandbox unavailable"},
			VerificationCheck{ID: "lint_static", Name: "Go Vet", Status: "blocked", Required: true, Detail: "strict sandbox unavailable"},
			VerificationCheck{ID: "tests_coverage", Name: "Go Tests & Aggregate Coverage (>90%)", Status: "blocked", Required: true, Detail: "strict sandbox unavailable"},
		)
		return
	}
	probe, err := VerifyTrustedAdmission(caps, "go", false)
	if err != nil {
		rec.Checks = append(rec.Checks,
			VerificationCheck{ID: "build", Name: "Go Build", Status: "blocked", Required: true, Detail: err.Error()},
			VerificationCheck{ID: "lint_static", Name: "Go Vet", Status: "blocked", Required: true, Detail: err.Error()},
			VerificationCheck{ID: "tests_coverage", Name: "Go Tests & Aggregate Coverage (>90%)", Status: "blocked", Required: true, Detail: err.Error()},
		)
		return
	}
	if bOut, _, bErr := runSandboxedVerifyCmd(ctx, probe, workDir, []string{"build", "./..."}, ""); bErr != nil {
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "build", Name: "Go Build", Status: "failed", Required: true, Detail: sanitizeWorkDirText(bOut, workDir)})
	} else {
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "build", Name: "Go Build", Status: "passed", Required: true, Detail: "go build ./... passed"})
	}
	if vOut, _, vErr := runSandboxedVerifyCmd(ctx, probe, workDir, []string{"vet", "./..."}, ""); vErr != nil {
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "lint_static", Name: "Go Vet", Status: "failed", Required: true, Detail: sanitizeWorkDirText(vOut, workDir)})
	} else {
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "lint_static", Name: "Go Vet", Status: "passed", Required: true, Detail: "go vet ./... passed"})
	}

	outDir, mkErr := os.MkdirTemp("", "mawam-gocov-*")
	if mkErr != nil {
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "tests_coverage", Name: "Go Tests & Aggregate Coverage (>90%)", Status: "failed", Required: true, Detail: mkErr.Error()})
		return
	}
	defer func() { _ = os.RemoveAll(outDir) }()

	tOut, _, tErr := runSandboxedVerifyCmd(ctx, probe, workDir, []string{"test", "-json", "-covermode=atomic", "-coverpkg=./...", "-coverprofile=/sandbox-out/coverage.out", "./..."}, outDir)
	passedTests, failedTests := parseGoTestJSON(tOut)
	if tErr != nil || failedTests > 0 || passedTests == 0 {
		detail := sanitizeWorkDirText(tOut, workDir)
		if passedTests == 0 && tErr == nil {
			detail = "no Go tests executed (0 tests)"
		}
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "tests_coverage", Name: "Go Tests & Aggregate Coverage (>90%)", Status: "failed", Required: true, Detail: detail})
		return
	}

	covRaw, lErr := os.ReadFile(filepath.Join(outDir, "coverage.out"))
	if lErr != nil || !validateGoCoverageProfile(dt.GoFiles, covRaw) {
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "tests_coverage", Name: "Go Tests & Aggregate Coverage (>90%)", Status: "failed", Required: true, Detail: "malformed or unverified sandbox coverage profile"})
		return
	}

	// Run go tool cover -func inside strict OS sandbox (never on host)
	covOut, _, cErr := runSandboxedVerifyCmd(ctx, probe, workDir, []string{"tool", "cover", "-func=/sandbox-out/coverage.out"}, outDir)
	m := goTotalCovRe.FindStringSubmatch(covOut)
	if cErr != nil || len(m) < 2 {
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "tests_coverage", Name: "Go Tests & Aggregate Coverage (>90%)", Status: "failed", Required: true, Detail: "missing aggregate go tool cover output"})
		return
	}
	cov, pErr := strconv.ParseFloat(m[1], 64)
	if pErr != nil {
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "tests_coverage", Name: "Go Tests & Aggregate Coverage (>90%)", Status: "failed", Required: true, Detail: pErr.Error()})
		return
	}
	rec.CoveragePercent = &cov
	if cov <= DefaultCoverageThreshold {
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "tests_coverage", Name: "Go Tests & Aggregate Coverage (>90%)", Status: "failed", Required: true, Detail: fmt.Sprintf("aggregate statement coverage %.1f%% does not exceed %.0f%% threshold (%d tests)", cov, DefaultCoverageThreshold, passedTests)})
		return
	}
	rec.Checks = append(rec.Checks, VerificationCheck{ID: "tests_coverage", Name: "Go Tests & Aggregate Coverage (>90%)", Status: "passed", Required: true, Detail: fmt.Sprintf("%.1f%% aggregate statement coverage (%d tests)", cov, passedTests)})
}

func evaluateNodeGates(ctx context.Context, rec *SourceVerificationReceipt, caps CapabilityReport, dt discoveredTree, workDir string, strictOK bool) {
	rec.CoverageApplicable = true
	extDeps, missingLock := inspectNodeManifests(workDir, dt)
	if missingLock != "" {
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "dependency_integrity", Name: "Node.js Lockfile Integrity", Status: "failed", Required: true, Detail: "missing lockfile for " + missingLock})
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "vulnerability_audit", Name: "Node.js Vulnerability Audit", Status: "blocked", Required: true, Detail: "npm audit requires online/offline advisory cache"})
	} else if extDeps > 0 {
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "dependency_integrity", Name: "Node.js Lockfile Integrity", Status: "blocked", Required: true, Detail: "third-party npm dependency restoration not provisioned in offline sandbox"})
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "vulnerability_audit", Name: "Node.js Vulnerability Audit", Status: "blocked", Required: true, Detail: "npm audit database not provisioned in offline sandbox"})
	} else {
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "dependency_integrity", Name: "Node.js Lockfile Integrity", Status: "passed", Required: true, Detail: "zero third-party npm packages; stdlib-only"})
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "vulnerability_audit", Name: "Node.js Vulnerability Audit", Status: "passed", Required: true, Detail: "zero third-party npm packages; stdlib-only"})
	}

	if !strictOK {
		rec.Checks = append(rec.Checks,
			VerificationCheck{ID: "build", Name: "Node.js Syntax Check", Status: "blocked", Required: true, Detail: "strict sandbox unavailable"},
			VerificationCheck{ID: "tests_coverage", Name: "Node.js Tests & Aggregate LCOV Coverage (>90%)", Status: "blocked", Required: true, Detail: "strict sandbox unavailable"},
		)
		return
	}
	probe, err := VerifyTrustedAdmission(caps, "node", false)
	if err != nil {
		rec.Checks = append(rec.Checks,
			VerificationCheck{ID: "build", Name: "Node.js Syntax Check", Status: "blocked", Required: true, Detail: err.Error()},
			VerificationCheck{ID: "tests_coverage", Name: "Node.js Tests & Aggregate LCOV Coverage (>90%)", Status: "blocked", Required: true, Detail: err.Error()},
		)
		return
	}

	for _, rel := range dt.JSFiles {
		if cOut, _, cErr := runSandboxedVerifyCmd(ctx, probe, workDir, []string{"--check", rel}, ""); cErr != nil {
			rec.Checks = append(rec.Checks, VerificationCheck{ID: "build", Name: "Node.js Syntax Check", Status: "failed", Required: true, Detail: fmt.Sprintf("%s: %s", rel, sanitizeWorkDirText(cOut, workDir))})
			rec.Checks = append(rec.Checks, VerificationCheck{ID: "tests_coverage", Name: "Node.js Tests & Aggregate LCOV Coverage (>90%)", Status: "failed", Required: true, Detail: "skipped due to syntax error"})
			return
		}
	}
	rec.Checks = append(rec.Checks, VerificationCheck{ID: "build", Name: "Node.js Syntax Check", Status: "passed", Required: true, Detail: fmt.Sprintf("%d JS/MJS files checked", len(dt.JSFiles))})

	outDir, mkErr := os.MkdirTemp("", "mawam-nodecov-*")
	if mkErr != nil {
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "tests_coverage", Name: "Node.js Tests & Aggregate LCOV Coverage (>90%)", Status: "failed", Required: true, Detail: mkErr.Error()})
		return
	}
	defer func() { _ = os.RemoveAll(outDir) }()

	args := []string{
		"--test", "--experimental-test-coverage",
		"--test-reporter=tap", "--test-reporter-destination=stdout",
		"--test-reporter=lcov", "--test-reporter-destination=/sandbox-out/lcov.info",
	}
	tOut, _, tErr := runSandboxedVerifyCmd(ctx, probe, workDir, args, outDir)
	passCount, failCount := parseTAPSummary(tOut)
	if tErr != nil || failCount > 0 || passCount == 0 {
		detail := sanitizeWorkDirText(tOut, workDir)
		if passCount == 0 && tErr == nil {
			detail = "no passing Node.js tests executed (0 passed)"
		}
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "tests_coverage", Name: "Node.js Tests & Aggregate LCOV Coverage (>90%)", Status: "failed", Required: true, Detail: detail})
		return
	}

	lcovRaw, lErr := os.ReadFile(filepath.Join(outDir, "lcov.info"))
	if lErr != nil {
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "tests_coverage", Name: "Node.js Tests & Aggregate LCOV Coverage (>90%)", Status: "failed", Required: true, Detail: "missing sandbox LCOV coverage output"})
		return
	}
	cov, totalLF, ok := computeAggregateNodeLCOV(workDir, dt.JSSourceFiles, lcovRaw)
	if !ok || totalLF == 0 {
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "tests_coverage", Name: "Node.js Tests & Aggregate LCOV Coverage (>90%)", Status: "failed", Required: true, Detail: "no instrumentable non-test JS source lines measured"})
		return
	}
	rec.CoveragePercent = &cov
	if cov <= DefaultCoverageThreshold {
		rec.Checks = append(rec.Checks, VerificationCheck{ID: "tests_coverage", Name: "Node.js Tests & Aggregate LCOV Coverage (>90%)", Status: "failed", Required: true, Detail: fmt.Sprintf("aggregate LCOV line coverage %.1f%% does not exceed %.0f%% threshold (%d passed)", cov, DefaultCoverageThreshold, passCount)})
		return
	}
	rec.Checks = append(rec.Checks, VerificationCheck{ID: "tests_coverage", Name: "Node.js Tests & Aggregate LCOV Coverage (>90%)", Status: "passed", Required: true, Detail: fmt.Sprintf("%.1f%% aggregate LCOV line coverage (%d passed)", cov, passCount)})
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
		if n > 0 && !dt.NodeLockDirs[dir] {
			missingLock = rel
		}
	}
	return extDeps, missingLock
}

func parseGoTestJSON(out string) (passed, failed int) {
	sc := bufio.NewScanner(strings.NewReader(out))
	for sc.Scan() {
		var ev struct {
			Action string `json:"Action"`
			Test   string `json:"Test"`
		}
		if json.Unmarshal([]byte(sc.Text()), &ev) == nil && ev.Test != "" {
			switch ev.Action {
			case "pass":
				passed++
			case "fail":
				failed++
			}
		}
	}
	return passed, failed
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

func parseTAPSummary(out string) (passCount, failCount int) {
	sc := bufio.NewScanner(strings.NewReader(out))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "# pass ") {
			passCount, _ = strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(line, "# pass ")))
		} else if strings.HasPrefix(line, "# fail ") {
			failCount, _ = strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(line, "# fail ")))
		}
	}
	return passCount, failCount
}

func computeAggregateNodeLCOV(workDir string, jsSourceFiles []string, lcov []byte) (float64, int, bool) {
	type fileCov struct{ lf, lh int }
	byFile := map[string]fileCov{}
	knownSource := make(map[string]bool, len(jsSourceFiles))
	for _, rel := range jsSourceFiles {
		knownSource[filepath.ToSlash(rel)] = true
	}
	var curFile string
	curLF, curLH := -1, -1
	daTotal, daHit := 0, 0
	invalid := false
	flush := func() {
		if curFile == "" {
			return
		}
		if curLF < 0 || curLH < 0 || curLH > curLF {
			invalid = true
			return
		}
		if daTotal != curLF || daHit != curLH {
			invalid = true
			return
		}
		slash := filepath.ToSlash(curFile)
		if rel, err := filepath.Rel(workDir, curFile); err == nil && !strings.HasPrefix(rel, "..") {
			slash = filepath.ToSlash(rel)
		} else {
			slash = strings.TrimPrefix(slash, "./")
		}
		if strings.HasPrefix(slash, "/") || strings.Contains(slash, "..") {
			invalid = true
			return
		}
		if !isNodeTestFile(slash) {
			if !knownSource[slash] {
				invalid = true
				return
			}
			if _, dup := byFile[slash]; dup {
				invalid = true
				return
			}
			byFile[slash] = fileCov{lf: curLF, lh: curLH}
		}
		curFile, curLF, curLH = "", -1, -1
		daTotal, daHit = 0, 0
	}
	sc := bufio.NewScanner(bytes.NewReader(lcov))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		switch {
		case strings.HasPrefix(line, "SF:"):
			flush()
			if invalid {
				return 0, 0, false
			}
			curFile = strings.TrimPrefix(line, "SF:")
		case strings.HasPrefix(line, "DA:"):
			parts := strings.Split(strings.TrimPrefix(line, "DA:"), ",")
			if len(parts) < 2 {
				return 0, 0, false
			}
			ln, lErr := strconv.Atoi(parts[0])
			hits, hErr := strconv.Atoi(parts[1])
			if lErr != nil || hErr != nil || ln <= 0 || hits < 0 {
				return 0, 0, false
			}
			daTotal++
			if hits > 0 {
				daHit++
			}
		case strings.HasPrefix(line, "LF:"):
			v, err := strconv.Atoi(strings.TrimPrefix(line, "LF:"))
			if err != nil || v < 0 {
				return 0, 0, false
			}
			curLF = v
		case strings.HasPrefix(line, "LH:"):
			v, err := strconv.Atoi(strings.TrimPrefix(line, "LH:"))
			if err != nil || v < 0 {
				return 0, 0, false
			}
			curLH = v
		case line == "end_of_record":
			flush()
			if invalid {
				return 0, 0, false
			}
		}
	}
	flush()
	if invalid {
		return 0, 0, false
	}

	totalLF, totalLH := 0, 0
	for _, c := range byFile {
		totalLF += c.lf
		totalLH += c.lh
	}
	// Include any unimported non-test JS source files in denominator (0 hits) so partial testing cannot game coverage.
	for _, rel := range jsSourceFiles {
		if _, ok := byFile[rel]; ok {
			continue
		}
		if raw, err := os.ReadFile(filepath.Join(workDir, filepath.FromSlash(rel))); err == nil {
			totalLF += countExecutableLines(raw)
		}
	}
	if totalLF == 0 {
		return 0, 0, false
	}
	return (float64(totalLH) / float64(totalLF)) * 100.0, totalLF, true
}

func countExecutableLines(raw []byte) int {
	n := 0
	sc := bufio.NewScanner(bytes.NewReader(raw))
	for sc.Scan() {
		t := strings.TrimSpace(sc.Text())
		if t == "" || strings.HasPrefix(t, "//") || strings.HasPrefix(t, "/*") || strings.HasPrefix(t, "*") {
			continue
		}
		n++
	}
	return n
}

func runSandboxedVerifyCmd(ctx context.Context, probe ToolProbe, workDir string, args []string, outDir string) (string, string, error) {
	runCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(runCtx, probe.BinaryPath, args...)
	cmd.Dir = workDir
	limits := sandboxd.DefaultRuntimeLimits()
	cmd.Env = buildSanitizedToolEnv(probe, "/sandbox-rw/home", "/sandbox-rw/tmp", "/sandbox-rw", limits.MemoryMB)
	out := &boundedBuffer{limit: maxVerifyOutputBytes}
	cmd.Stdout = out
	cmd.Stderr = out
	cleanup, err := sandboxd.PrepareIsolatedWorkload("verify", workDir, cmd, sandboxd.SandboxOptions{
		ToolchainDir:     filepath.Dir(probe.BinaryPath),
		ExtraReadPaths:   probe.ReadOnlyPaths,
		TmpDir:           "/sandbox-rw/tmp",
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
