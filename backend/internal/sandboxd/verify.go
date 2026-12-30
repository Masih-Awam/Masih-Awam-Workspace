package sandboxd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

const maxVerifyOutputBytes = 16 << 10

func cleanRelativePath(p string) (string, error) {
	if p == "" || filepath.IsAbs(p) {
		return "", fmt.Errorf("invalid path %q", p)
	}
	cleaned := filepath.Clean(p)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("unsafe path %q", p)
	}
	return cleaned, nil
}

func runToolStep(ctx context.Context, dir, runtimeBinDir, name, bin string, args ...string) toolchain.VerifyStep {
	return runToolStepWithOptions(ctx, dir, runtimeBinDir, name, nil, nil, DefaultBuildLimits(), bin, args...)
}

func inferToolchainRoot(runtimeBinDir string) string {
	if runtimeBinDir == "" {
		return ""
	}
	if filepath.Base(runtimeBinDir) == "bin" && filepath.Base(filepath.Dir(runtimeBinDir)) == "runtime" {
		return filepath.Dir(filepath.Dir(runtimeBinDir))
	}
	return runtimeBinDir
}

func runToolStepWithOptions(ctx context.Context, dir, runtimeBinDir, name string, extraEnv, extraRead []string, lim WorkloadLimits, bin string, args ...string) toolchain.VerifyStep {
	start := time.Now()
	homeDir, tmpDir, dirErr := prepareWorkloadDirs(dir)
	if dirErr != nil {
		return toolchain.VerifyStep{Name: name, OK: false, Output: dirErr.Error()}
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = dir
	baseEnv := append([]string{"PATH=" + sandboxPathEnv(runtimeBinDir)}, platformRuntimeEnv(homeDir, tmpDir)...)
	baseEnv = append(baseEnv, extraEnv...)
	cmd.Env = buildWorkloadEnv(baseEnv, nil, lim.MemoryMB)
	cleanup, isoErr := prepareIsolatedWorkloadWithOptions("build:"+filepath.Base(dir), dir, cmd, SandboxOptions{
		ToolchainDir:   inferToolchainRoot(runtimeBinDir),
		ExtraReadPaths: extraRead,
		TmpDir:         tmpDir,
		IsolateNet:     true,
		Limits:         lim,
	})
	if isoErr != nil {
		return toolchain.VerifyStep{Name: name, OK: false, Output: isoErr.Error()}
	}
	defer cleanup()
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out

	err := cmd.Run()
	elapsed := time.Since(start).Milliseconds()
	text := strings.TrimSpace(out.String())
	if len(text) > maxVerifyOutputBytes {
		text = text[:maxVerifyOutputBytes] + "\n... (truncated)"
	}
	if err != nil && text == "" {
		text = err.Error()
	}
	return toolchain.VerifyStep{
		Name:       name,
		OK:         err == nil,
		DurationMs: elapsed,
		Output:     text,
	}
}

func runNodeToolStepWithOptions(ctx context.Context, dir, toolchainDir, name string, extraEnv, extraRead []string, lim WorkloadLimits, toolName string, args ...string) toolchain.VerifyStep {
	exe, argv, err := nodeToolInvocation(toolchainDir, toolchainDir, toolName, args...)
	if err != nil {
		return toolchain.VerifyStep{Name: name, OK: false, Output: err.Error()}
	}
	return runToolStepWithOptions(ctx, dir, stackRuntimeBinDir(toolchainDir), name, extraEnv, extraRead, lim, exe, argv...)
}

// VerifyOptions are the optional parts of a verification run.
type VerifyOptions struct {
	// Routes are the app's screen routes for the headless-browser check.
	Routes []string
	// Stack selects the production build and browser preview command. It is "nextjs"
	// for generated full-stack projects and uses Vite for the React SPA otherwise.
	Stack string
	// BrowserToolchainDir is the installed Chromium (video) toolchain; empty skips the browser check.
	BrowserToolchainDir string
}

// coverageReportFile is where generated tests write the flow coverage they measured (see codegen/react).
const coverageReportFile = ".mawam-coverage.json"

// VerifyNodeJS writes files to a temporary build workspace, links node_modules from toolchainDir,
// and executes Biome (format + lint), TypeScript (tsc --noEmit), Vitest (vitest run) and, when a
// browser toolchain and routes are given, a production build rendered route by route in headless Chromium.
func VerifyNodeJS(ctx context.Context, toolchainDir string, files []toolchain.File, opts VerifyOptions) (toolchain.VerifyResult, error) {
	if len(files) == 0 {
		return toolchain.VerifyResult{}, errors.New("no files to verify")
	}
	tmpDir, err := os.MkdirTemp("", "mawam-build-*")
	if err != nil {
		return toolchain.VerifyResult{}, err
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()
	canonicalDir, err := canonicalWorkloadPath(tmpDir)
	if err != nil {
		return toolchain.VerifyResult{}, err
	}
	tmpDir = canonicalDir
	if err := os.Chmod(tmpDir, 0o700); err != nil {
		return toolchain.VerifyResult{}, err
	}

	cleanPaths := make([]string, len(files))
	for i, f := range files {
		rel, err := cleanRelativePath(f.Path)
		if err != nil {
			return toolchain.VerifyResult{}, err
		}
		cleanPaths[i] = rel
		full := filepath.Join(tmpDir, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			return toolchain.VerifyResult{}, err
		}
		if err := os.WriteFile(full, f.Bytes(), 0o644); err != nil {
			return toolchain.VerifyResult{}, err
		}
	}

	nmSrc := filepath.Join(toolchainDir, "node_modules")
	if _, err := os.Stat(nmSrc); err == nil {
		if err := linkReadOnlyNodeModules(nmSrc, filepath.Join(tmpDir, "node_modules")); err != nil {
			return toolchain.VerifyResult{}, err
		}
	}

	runCtx, cancel := context.WithTimeout(ctx, 240*time.Second)
	defer cancel()

	steps := make([]toolchain.VerifyStep, 0, 3)

	// 1. Format & Lint with Biome (safe fixes + formatting only)
	biomeStep := runNodeToolStepWithOptions(runCtx, tmpDir, toolchainDir, "Biome Format & Lint", nil, nil, DefaultBuildLimits(), "biome", "check", "--write", ".")
	biomeStep.ID = "lint"
	steps = append(steps, biomeStep)

	// Read back formatted file contents
	formatted := make([]toolchain.File, len(files))
	for i, f := range files {
		content := f.Content
		// A binary file is kept as it was sent; only text is read back after formatting.
		if b, err := os.ReadFile(filepath.Join(tmpDir, cleanPaths[i])); err == nil && !f.IsBinary() {
			content = string(b)
		}
		formatted[i] = toolchain.File{Path: f.Path, Content: content, Encoding: f.Encoding}
	}

	// 2. TypeScript Typecheck
	tscStep := runNodeToolStepWithOptions(runCtx, tmpDir, toolchainDir, "TypeScript Typecheck", nil, nil, DefaultBuildLimits(), "tsc", "--noEmit")
	tscStep.ID = "typecheck"
	steps = append(steps, tscStep)

	// 3. Vitest Unit Tests (the JSON report gives per-case outcomes; the generated tests write flow coverage)
	reportPath := filepath.Join(tmpDir, ".vitest-report.json")
	vitestStep := runNodeToolStepWithOptions(runCtx, tmpDir, toolchainDir, "Vitest Unit Tests", nil, nil, DefaultBuildLimits(), "vitest", vitestVerifyArgs(reportPath)...)
	vitestStep.ID = "tests"
	steps = append(steps, vitestStep)
	cases, _ := readVitestCases(reportPath)
	coverage := ReadCoverageReport(tmpDir)

	allOK := biomeStep.OK && tscStep.OK && vitestStep.OK

	// 4. Dependency Security Audit (must have 0 vulnerabilities to pass 1-Click Publish)
	var auditPtr *toolchain.DependencyAuditReport
	for _, f := range files {
		if f.Path == "package.json" {
			rep := AuditNodeJS(runCtx, toolchainDir, f.Content)
			auditStep := buildAuditVerifyStep(rep)
			steps = append(steps, auditStep)
			allOK = allOK && auditStep.OK
			auditPtr = &rep
			break
		}
	}

	// 5. Production build + headless-browser render of every route (only when unit & security checks passed).
	var browser *toolchain.BrowserCheck
	if allOK && opts.BrowserToolchainDir != "" && len(opts.Routes) > 0 {
		browserSteps, check := runBrowserCheck(runCtx, tmpDir, toolchainDir, opts.BrowserToolchainDir, opts.Routes, opts.Stack == "nextjs")
		steps = append(steps, browserSteps...)
		browser = check
		for _, st := range browserSteps {
			allOK = allOK && st.OK
		}
	}

	msg := "All checks passed."
	if !allOK {
		msg = "Verification failed. Inspect step logs."
	}
	return toolchain.VerifyResult{
		OK:       allOK,
		Steps:    steps,
		Files:    formatted,
		Message:  msg,
		Cases:    cases,
		Coverage: coverage,
		Browser:  browser,
		Audit:    auditPtr,
	}, nil
}

// ReadCoverageReport deterministically merges .mawam-coverage/*.json shards (and legacy .mawam-coverage.json)
// written by generated React, Next.js, Express, and NestJS test runners.
func ReadCoverageReport(dir string) *toolchain.FlowCoverageRun {
	var runs []*toolchain.FlowCoverageRun
	shardDir := filepath.Join(dir, ".mawam-coverage")
	if entries, err := os.ReadDir(shardDir); err == nil {
		names := make([]string, 0, len(entries))
		for _, entry := range entries {
			if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".json") && !strings.HasPrefix(entry.Name(), ".tmp-") {
				names = append(names, entry.Name())
			}
		}
		sort.Strings(names)
		for _, name := range names {
			if r := readCoverageRun(filepath.Join(shardDir, name)); r != nil {
				runs = append(runs, r)
			}
		}
	}
	if len(runs) == 0 {
		if r := readCoverageRun(filepath.Join(dir, coverageReportFile)); r != nil {
			runs = append(runs, r)
		}
	}
	if len(runs) == 0 {
		return nil
	}
	merged := &toolchain.FlowCoverageRun{
		Nodes:          make(map[string][]string),
		Edges:          make(map[string][]string),
		CaseAssertions: make(map[string]int),
	}
	nodeSets := make(map[string]map[string]bool)
	edgeSets := make(map[string]map[string]bool)
	for _, r := range runs {
		for actionID, nodes := range r.Nodes {
			if nodeSets[actionID] == nil {
				nodeSets[actionID] = make(map[string]bool)
			}
			for _, n := range nodes {
				nodeSets[actionID][n] = true
			}
		}
		for actionID, edges := range r.Edges {
			if edgeSets[actionID] == nil {
				edgeSets[actionID] = make(map[string]bool)
			}
			for _, e := range edges {
				edgeSets[actionID][e] = true
			}
		}
		for caseID, cnt := range r.CaseAssertions {
			if cnt > merged.CaseAssertions[caseID] {
				merged.CaseAssertions[caseID] = cnt
			}
		}
	}
	for actionID, set := range nodeSets {
		list := make([]string, 0, len(set))
		for k := range set {
			list = append(list, k)
		}
		sort.Strings(list)
		merged.Nodes[actionID] = list
	}
	for actionID, set := range edgeSets {
		list := make([]string, 0, len(set))
		for k := range set {
			list = append(list, k)
		}
		sort.Strings(list)
		merged.Edges[actionID] = list
	}
	if len(merged.CaseAssertions) > 0 {
		for _, cnt := range merged.CaseAssertions {
			merged.Assertions += cnt
		}
	} else {
		for _, r := range runs {
			if r.Assertions > merged.Assertions {
				merged.Assertions = r.Assertions
			}
		}
	}
	return merged
}

// readCoverageRun reads the flow coverage the generated tests wrote; nil when the run wrote none.
func readCoverageRun(path string) *toolchain.FlowCoverageRun {
	raw, err := os.ReadFile(path)
	if err != nil || len(raw) > 4<<20 {
		return nil
	}
	var run toolchain.FlowCoverageRun
	if json.Unmarshal(raw, &run) != nil {
		return nil
	}
	return &run
}

// readVitestCases turns Vitest's JSON report into per-case outcomes tagged with Studio suite and case ids.
func readVitestCases(reportPath string) ([]toolchain.TestCaseOutcome, *vitestJSONReport) {
	raw, err := os.ReadFile(reportPath)
	if err != nil {
		return nil, nil
	}
	var parsed vitestJSONReport
	if json.Unmarshal(raw, &parsed) != nil {
		return nil, nil
	}
	cases := []toolchain.TestCaseOutcome{}
	for _, tr := range parsed.TestResults {
		for _, ar := range tr.AssertionResults {
			var suiteID, caseID string
			for _, anc := range ar.AncestorTitles {
				if m := suiteTagRe.FindStringSubmatch(anc); len(m) == 2 {
					suiteID = m[1]
				}
			}
			if m := caseTagRe.FindStringSubmatch(ar.Title); len(m) == 2 {
				caseID = m[1]
			}
			cases = append(cases, toolchain.TestCaseOutcome{
				SuiteID:         suiteID,
				CaseID:          caseID,
				Title:           ar.Title,
				FullName:        ar.FullName,
				Status:          ar.Status,
				DurationMs:      ar.Duration,
				FailureMessages: ar.FailureMessages,
			})
		}
	}
	return cases, &parsed
}

var (
	suiteTagRe = regexp.MustCompile(`\[suite:([^\]]+)\]`)
	caseTagRe  = regexp.MustCompile(`\[case:([^\]]+)\]`)
)

type vitestJSONReport struct {
	NumTotalTests  int  `json:"numTotalTests"`
	NumPassedTests int  `json:"numPassedTests"`
	NumFailedTests int  `json:"numFailedTests"`
	Success        bool `json:"success"`
	TestResults    []struct {
		AssertionResults []struct {
			AncestorTitles  []string `json:"ancestorTitles"`
			FullName        string   `json:"fullName"`
			Status          string   `json:"status"`
			Title           string   `json:"title"`
			Duration        float64  `json:"duration"`
			FailureMessages []string `json:"failureMessages"`
		} `json:"assertionResults"`
	} `json:"testResults"`
}

// RunNodeJSTests writes files to a temporary workspace, links node_modules, and runs Vitest with JSON reporting.
func RunNodeJSTests(ctx context.Context, toolchainDir string, files []toolchain.File, nameRegex string) (toolchain.TestRunResult, error) {
	if len(files) == 0 {
		return toolchain.TestRunResult{}, errors.New("no files to test")
	}
	tmpDir, err := os.MkdirTemp("", "mawam-test-*")
	if err != nil {
		return toolchain.TestRunResult{}, err
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()
	canonicalDir, err := canonicalWorkloadPath(tmpDir)
	if err != nil {
		return toolchain.TestRunResult{}, err
	}
	tmpDir = canonicalDir
	if err := os.Chmod(tmpDir, 0o700); err != nil {
		return toolchain.TestRunResult{}, err
	}

	for _, f := range files {
		rel, err := cleanRelativePath(f.Path)
		if err != nil {
			return toolchain.TestRunResult{}, err
		}
		full := filepath.Join(tmpDir, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			return toolchain.TestRunResult{}, err
		}
		if err := os.WriteFile(full, f.Bytes(), 0o644); err != nil {
			return toolchain.TestRunResult{}, err
		}
	}

	nmSrc := filepath.Join(toolchainDir, "node_modules")
	if _, err := os.Stat(nmSrc); err == nil {
		if err := linkReadOnlyNodeModules(nmSrc, filepath.Join(tmpDir, "node_modules")); err != nil {
			return toolchain.TestRunResult{}, err
		}
	}

	runCtx, cancel := context.WithTimeout(ctx, 150*time.Second)
	defer cancel()

	reportPath := filepath.Join(tmpDir, ".vitest-report.json")

	args := vitestTestArgs(reportPath)
	if strings.TrimSpace(nameRegex) != "" {
		args = append(args, "-t", nameRegex)
	}
	step := runNodeToolStepWithOptions(runCtx, tmpDir, toolchainDir, "Vitest Unit Tests", nil, nil, DefaultBuildLimits(), "vitest", args...)

	res := toolchain.TestRunResult{
		OK:         step.OK,
		DurationMs: step.DurationMs,
		Cases:      []toolchain.TestCaseOutcome{},
		Output:     step.Output,
	}

	cases, parsed := readVitestCases(reportPath)
	if parsed == nil {
		return res, nil
	}
	res.Total = parsed.NumTotalTests
	res.Passed = parsed.NumPassedTests
	res.Failed = parsed.NumFailedTests
	res.OK = parsed.Success && step.OK
	res.Cases = cases
	return res, nil
}

func vitestVerifyArgs(reportPath string) []string {
	return []string{"run", "--pool=threads", "--no-isolate", "--reporter=default", "--reporter=json", "--outputFile.json=" + reportPath}
}

func vitestTestArgs(reportPath string) []string {
	return []string{"run", "--pool=threads", "--no-isolate", "--reporter=json", "--outputFile=" + reportPath}
}
