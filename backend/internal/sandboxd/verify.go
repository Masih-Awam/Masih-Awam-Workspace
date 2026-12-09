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
	start := time.Now()
	homeDir, tmpDir, dirErr := prepareWorkloadDirs(dir)
	if dirErr != nil {
		return toolchain.VerifyStep{Name: name, OK: false, Output: dirErr.Error()}
	}
	lim := DefaultBuildLimits()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = dir
	cmd.Env = buildWorkloadEnv([]string{
		"PATH=" + runtimeBinDir + ":/usr/local/bin:/usr/bin:/bin",
		"HOME=" + homeDir,
		"TMPDIR=" + tmpDir,
		"TEMP=" + tmpDir,
		"TMP=" + tmpDir,
	}, nil, lim.MemoryMB)
	releaseUID, isoErr := prepareIsolatedWorkload("build:"+filepath.Base(dir), dir, cmd, lim, true)
	if isoErr != nil {
		return toolchain.VerifyStep{Name: name, OK: false, Output: isoErr.Error()}
	}
	defer releaseUID()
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

// VerifyNodeJS writes files to a temporary build workspace, links node_modules from toolchainDir,
// and executes Biome (format + lint), TypeScript (tsc --noEmit), and Vitest (vitest run).
func VerifyNodeJS(ctx context.Context, toolchainDir string, files []toolchain.File) (toolchain.VerifyResult, error) {
	if len(files) == 0 {
		return toolchain.VerifyResult{}, errors.New("no files to verify")
	}
	tmpDir, err := os.MkdirTemp("", "mawam-build-*")
	if err != nil {
		return toolchain.VerifyResult{}, err
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()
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
		if err := os.Symlink(nmSrc, filepath.Join(tmpDir, "node_modules")); err != nil {
			return toolchain.VerifyResult{}, err
		}
	}

	runCtx, cancel := context.WithTimeout(ctx, 150*time.Second)
	defer cancel()

	runtimeBinDir := filepath.Join(toolchainDir, "runtime", "bin")
	biomeBin := filepath.Join(toolchainDir, "node_modules", ".bin", "biome")
	tscBin := filepath.Join(toolchainDir, "node_modules", ".bin", "tsc")
	vitestBin := filepath.Join(toolchainDir, "node_modules", ".bin", "vitest")

	steps := make([]toolchain.VerifyStep, 0, 3)

	// 1. Format & Lint with Biome (safe fixes + formatting only)
	biomeStep := runToolStep(runCtx, tmpDir, runtimeBinDir, "Biome Format & Lint", biomeBin, "check", "--write", ".")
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
	tscStep := runToolStep(runCtx, tmpDir, runtimeBinDir, "TypeScript Typecheck", tscBin, "--noEmit")
	steps = append(steps, tscStep)

	// 3. Vitest Unit Tests
	vitestStep := runToolStep(runCtx, tmpDir, runtimeBinDir, "Vitest Unit Tests", vitestBin, "run", "--pool=threads", "--no-isolate")
	steps = append(steps, vitestStep)

	allOK := biomeStep.OK && tscStep.OK && vitestStep.OK
	msg := "All checks passed."
	if !allOK {
		msg = "Verification failed. Inspect step logs."
	}
	return toolchain.VerifyResult{
		OK:      allOK,
		Steps:   steps,
		Files:   formatted,
		Message: msg,
	}, nil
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
		if err := os.Symlink(nmSrc, filepath.Join(tmpDir, "node_modules")); err != nil {
			return toolchain.TestRunResult{}, err
		}
	}

	runCtx, cancel := context.WithTimeout(ctx, 150*time.Second)
	defer cancel()

	runtimeBinDir := filepath.Join(toolchainDir, "runtime", "bin")
	vitestBin := filepath.Join(toolchainDir, "node_modules", ".bin", "vitest")
	reportPath := filepath.Join(tmpDir, ".vitest-report.json")

	args := []string{"run", "--pool=threads", "--no-isolate", "--reporter=json", "--outputFile=" + reportPath}
	if strings.TrimSpace(nameRegex) != "" {
		args = append(args, "-t", nameRegex)
	}
	step := runToolStep(runCtx, tmpDir, runtimeBinDir, "Vitest Unit Tests", vitestBin, args...)

	res := toolchain.TestRunResult{
		OK:         step.OK,
		DurationMs: step.DurationMs,
		Cases:      []toolchain.TestCaseOutcome{},
		Output:     step.Output,
	}

	raw, readErr := os.ReadFile(reportPath)
	if readErr != nil {
		return res, nil
	}
	var parsed vitestJSONReport
	if json.Unmarshal(raw, &parsed) != nil {
		return res, nil
	}
	res.Total = parsed.NumTotalTests
	res.Passed = parsed.NumPassedTests
	res.Failed = parsed.NumFailedTests
	res.OK = parsed.Success && step.OK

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
			res.Cases = append(res.Cases, toolchain.TestCaseOutcome{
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
	return res, nil
}
