package execbroker

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandboxd"
)

var openAPIPathKeyRe = regexp.MustCompile(`^\s*"?(/[^"\s:{][^"\s:]*)"?\s*:\s*$`)

// checkWorkDirTamperHygiene rejects source or test files that directly reference the verifier's
// /sandbox-out output bind directory to prevent workload-writable coverage/report forgery.
func checkWorkDirTamperHygiene(workDir string, files []string) error {
	for _, rel := range files {
		raw, err := os.ReadFile(filepath.Join(workDir, filepath.FromSlash(rel)))
		if err != nil {
			continue
		}
		if bytes.Contains(raw, []byte("/sandbox-out")) {
			return fmt.Errorf("file %q references restricted verifier output path /sandbox-out", rel)
		}
		for _, marker := range [][]byte{[]byte("end_of_record"), []byte("mode: atomic"), []byte("SF:"), []byte("DA:")} {
			if bytes.Contains(raw, marker) {
				return fmt.Errorf("file %q contains restricted coverage instrumentation marker %q", rel, string(marker))
			}
		}
	}
	return nil
}

func extractStaticOpenAPIGetPaths(raw []byte) []string {
	var doc struct {
		Paths map[string]map[string]any `json:"paths"`
	}
	if json.Unmarshal(raw, &doc) == nil && len(doc.Paths) > 0 {
		var paths []string
		for p, methods := range doc.Paths {
			if strings.Contains(p, "{") {
				continue
			}
			for m := range methods {
				if strings.EqualFold(m, "get") {
					paths = append(paths, p)
					break
				}
			}
		}
		return paths
	}
	lines := strings.Split(string(raw), "\n")
	var paths []string
	inPaths := false
	curPath := ""
	seen := map[string]bool{}
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		indent := len(line) - len(strings.TrimLeft(line, " \t"))
		if indent == 0 {
			inPaths = strings.HasPrefix(trimmed, "paths:")
			curPath = ""
			continue
		}
		if !inPaths {
			continue
		}
		if m := openAPIPathKeyRe.FindStringSubmatch(line); len(m) == 2 {
			curPath = m[1]
			continue
		}
		if curPath != "" && !strings.Contains(curPath, "{") && (strings.HasPrefix(trimmed, "get:") || strings.HasPrefix(trimmed, "\"get\":")) {
			if !seen[curPath] {
				seen[curPath] = true
				paths = append(paths, curPath)
			}
		}
	}
	return paths
}

func evaluateAPIRuntimeContractGate(
	ctx context.Context,
	rec *SourceVerificationReceipt,
	caps CapabilityReport,
	desc WorkloadDescriptor,
	workDir string,
	strictOK bool,
) {
	const checkName = "Live API Runtime Contract Verification"
	if !strictOK || !desc.Preview.Supported || isWebStaticPreviewTool(desc.Preview.Tool) {
		rec.Checks = append(rec.Checks, VerificationCheck{
			ID:       "api_runtime_contract",
			Name:     checkName,
			Status:   "blocked",
			Required: true,
			Detail:   "live sandboxed API runtime contract verification unavailable for this workload",
		})
		return
	}
	probe, err := VerifyTrustedAdmission(caps, desc.Preview.Tool, false)
	if err != nil {
		rec.Checks = append(rec.Checks, VerificationCheck{
			ID:       "api_runtime_contract",
			Name:     checkName,
			Status:   "blocked",
			Required: true,
			Detail:   err.Error(),
		})
		return
	}
	specRaw, err := os.ReadFile(filepath.Join(workDir, filepath.FromSlash(desc.OpenAPIPath)))
	if err != nil {
		rec.Checks = append(rec.Checks, VerificationCheck{
			ID:       "api_runtime_contract",
			Name:     checkName,
			Status:   "failed",
			Required: true,
			Detail:   fmt.Sprintf("read OpenAPI spec %s: %v", desc.OpenAPIPath, err),
		})
		return
	}
	getPaths := extractStaticOpenAPIGetPaths(specRaw)
	if len(getPaths) == 0 {
		rec.Checks = append(rec.Checks, VerificationCheck{
			ID:       "api_runtime_contract",
			Name:     checkName,
			Status:   "blocked",
			Required: true,
			Detail:   "no static GET routes declared in OpenAPI spec for live contract check",
		})
		return
	}

	sockDir, mkErr := os.MkdirTemp("", "mawam-apicontract-*")
	if mkErr != nil {
		rec.Checks = append(rec.Checks, VerificationCheck{
			ID:       "api_runtime_contract",
			Name:     checkName,
			Status:   "failed",
			Required: true,
			Detail:   mkErr.Error(),
		})
		return
	}
	defer func() { _ = os.RemoveAll(sockDir) }()
	sockPath := filepath.Join(sockDir, "preview.sock")
	previewPort := 0
	if runtime.GOOS == "windows" {
		port, portErr := allocatePreviewPort()
		if portErr != nil {
			rec.Checks = append(rec.Checks, VerificationCheck{ID: "api_runtime_contract", Name: checkName, Status: "failed", Required: true, Detail: portErr.Error()})
			return
		}
		previewPort = port
		sockPath = fmt.Sprintf("127.0.0.1:%d", port)
	}

	runCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	limits := sandboxd.DefaultRuntimeLimits()
	cmd := exec.CommandContext(runCtx, probe.BinaryPath, desc.Preview.Args...)
	cmd.Dir = workDir
	env := buildSanitizedToolEnv(probe, sandboxd.SandboxHomeDir(workDir), sandboxd.SandboxTmpDir(workDir), sandboxd.SandboxScratchRoot(workDir), limits.MemoryMB)
	env = append(env, "MAWAM_PREVIEW_SOCKET="+sandboxd.SandboxSocketPath(sockDir))
	if previewPort > 0 {
		env = append(env, fmt.Sprintf("MAWAM_PREVIEW_PORT=%d", previewPort))
	}
	cmd.Env = env
	outBuf := &boundedBuffer{limit: maxVerifyOutputBytes}
	cmd.Stdout = outBuf
	cmd.Stderr = outBuf

	cleanup, sbErr := sandboxd.PrepareIsolatedWorkload("apicontract-"+uuid.NewString()[:8], workDir, cmd, sandboxd.SandboxOptions{
		ToolchainDir:     filepath.Dir(probe.BinaryPath),
		ExtraReadPaths:   probe.ReadOnlyPaths,
		TmpDir:           sandboxd.SandboxTmpDir(workDir),
		SocketBindDir:    sockDir,
		ReadOnlyWorkDir:  true,
		TmpfsSizeBytes:   defaultActiveQuotaBytes,
		QuotaScratchDirs: sandboxQuotaDirs,
		IsolateNet:       true,
		Limits:           limits,
		Driver:           caps.Sandbox.ActiveDriver,
	})
	if cleanup != nil {
		defer cleanup()
	}
	if sbErr != nil {
		rec.Checks = append(rec.Checks, VerificationCheck{
			ID:       "api_runtime_contract",
			Name:     checkName,
			Status:   "blocked",
			Required: true,
			Detail:   sbErr.Error(),
		})
		return
	}
	if startErr := cmd.Start(); startErr != nil {
		rec.Checks = append(rec.Checks, VerificationCheck{
			ID:       "api_runtime_contract",
			Name:     checkName,
			Status:   "failed",
			Required: true,
			Detail:   startErr.Error(),
		})
		return
	}
	defer func() {
		cancel()
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		_ = cmd.Wait()
	}()

	ready := false
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		if conn, dErr := net.DialTimeout("unix", sockPath, 150*time.Millisecond); dErr == nil {
			_ = conn.Close()
			ready = true
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !ready {
		rec.Checks = append(rec.Checks, VerificationCheck{
			ID:       "api_runtime_contract",
			Name:     checkName,
			Status:   "failed",
			Required: true,
			Detail:   fmt.Sprintf("API server did not listen on sandbox socket: %s", sanitizeWorkDirText(outBuf.String(), workDir)),
		})
		return
	}

	client := &http.Client{
		Timeout: 2 * time.Second,
		Transport: &http.Transport{
			DialContext: func(c context.Context, _, _ string) (net.Conn, error) {
				network := "unix"
				if runtime.GOOS == "windows" {
					network = "tcp"
				}
				return (&net.Dialer{}).DialContext(c, network, sockPath)
			},
		},
	}
	for _, p := range getPaths {
		req, rErr := http.NewRequestWithContext(runCtx, http.MethodGet, "http://sandbox"+p, nil)
		if rErr != nil {
			rec.Checks = append(rec.Checks, VerificationCheck{ID: "api_runtime_contract", Name: checkName, Status: "failed", Required: true, Detail: rErr.Error()})
			return
		}
		resp, gErr := client.Do(req)
		if gErr != nil {
			rec.Checks = append(rec.Checks, VerificationCheck{ID: "api_runtime_contract", Name: checkName, Status: "failed", Required: true, Detail: fmt.Sprintf("GET %s failed: %v", p, gErr)})
			return
		}
		_ = resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			rec.Checks = append(rec.Checks, VerificationCheck{ID: "api_runtime_contract", Name: checkName, Status: "failed", Required: true, Detail: fmt.Sprintf("GET %s returned HTTP %d", p, resp.StatusCode)})
			return
		}
	}

	rec.Checks = append(rec.Checks, VerificationCheck{
		ID:       "api_runtime_contract",
		Name:     checkName,
		Status:   "blocked",
		Required: true,
		Detail:   fmt.Sprintf("static GET smoke check passed (%d route(s)), but full OpenAPI request/response schema contract verification is not provisioned", len(getPaths)),
	})
}

func parseTAPSummary(out string) (totalTests, passCount, failCount, cancelledCount int) {
	sc := bufio.NewScanner(strings.NewReader(out))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		switch {
		case strings.HasPrefix(line, "# tests "):
			totalTests, _ = strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(line, "# tests ")))
		case strings.HasPrefix(line, "# pass "):
			passCount, _ = strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(line, "# pass ")))
		case strings.HasPrefix(line, "# fail "):
			failCount, _ = strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(line, "# fail ")))
		case strings.HasPrefix(line, "# cancelled "):
			cancelledCount, _ = strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(line, "# cancelled ")))
		}
	}
	return totalTests, passCount, failCount, cancelledCount
}

func countPhysicalLines(raw []byte) int {
	if len(raw) == 0 {
		return 0
	}
	n := bytes.Count(raw, []byte{'\n'})
	if raw[len(raw)-1] != '\n' {
		n++
	}
	return n
}

func computeAggregateNodeLCOV(workDir string, jsSourceFiles []string, lcov []byte) (float64, int, bool) {
	type fileCov struct{ lf, lh int }
	byFile := map[string]fileCov{}
	knownSource := make(map[string]bool, len(jsSourceFiles))
	lineCounts := make(map[string]int, len(jsSourceFiles))
	for _, rel := range jsSourceFiles {
		slash := filepath.ToSlash(rel)
		knownSource[slash] = true
		if raw, err := os.ReadFile(filepath.Join(workDir, filepath.FromSlash(slash))); err == nil {
			lineCounts[slash] = countPhysicalLines(raw)
		}
	}
	var curFile string
	curLF, curLH := -1, -1
	daTotal, daHit := 0, 0
	seenLines := map[int]bool{}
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
			maxLines := lineCounts[slash]
			for ln := range seenLines {
				if maxLines > 0 && ln > maxLines {
					invalid = true
					return
				}
			}
			if _, dup := byFile[slash]; dup {
				invalid = true
				return
			}
			byFile[slash] = fileCov{lf: curLF, lh: curLH}
		}
		curFile, curLF, curLH = "", -1, -1
		daTotal, daHit = 0, 0
		seenLines = map[int]bool{}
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
			if seenLines[ln] {
				return 0, 0, false
			}
			seenLines[ln] = true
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
