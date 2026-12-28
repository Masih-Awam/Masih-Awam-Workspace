package execbroker

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// parseGoCoverageByPackage computes per-package statement coverage from a validated Go coverage.out profile
// as diagnostic evidence and compares against DefaultCoverageThreshold (currently 0; numerical coverage
// is optional diagnostic metadata under current owner policy).
func parseGoCoverageByPackage(raw []byte) (scopes []CoverageScopeMetric, weak []string) {
	type pkgStat struct{ total, covered int }
	byPkg := map[string]*pkgStat{}

	sc := bufio.NewScanner(bytes.NewReader(raw))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "mode:") {
			continue
		}
		colon := strings.LastIndex(line, ":")
		if colon <= 0 {
			continue
		}
		filePart := filepath.ToSlash(line[:colon])
		pkg := path.Dir(filePart)
		fields := strings.Fields(line[colon+1:])
		if len(fields) != 3 {
			continue
		}
		stmts, sErr := strconv.Atoi(fields[1])
		cnt, cErr := strconv.Atoi(fields[2])
		if sErr != nil || cErr != nil || stmts <= 0 {
			continue
		}
		ps, ok := byPkg[pkg]
		if !ok {
			ps = &pkgStat{}
			byPkg[pkg] = ps
		}
		ps.total += stmts
		if cnt > 0 {
			ps.covered += stmts
		}
	}

	pkgs := make([]string, 0, len(byPkg))
	for pkg := range byPkg {
		pkgs = append(pkgs, pkg)
	}
	sort.Strings(pkgs)

	for _, pkg := range pkgs {
		ps := byPkg[pkg]
		if ps.total == 0 {
			continue
		}
		pct := (float64(ps.covered) / float64(ps.total)) * 100.0
		passed := pct > DefaultCoverageThreshold
		pCopy := pct
		scopes = append(scopes, CoverageScopeMetric{
			Scope:        pkg,
			StatementPct: &pCopy,
			Passed:       passed,
		})
		if !passed {
			weak = append(weak, fmt.Sprintf("%s (%.2f%%)", pkg, pct))
		}
	}
	return scopes, weak
}

// computeDetailedNodeLCOV parses validated LCOV output and computes aggregate line coverage plus
// per-file line, function (FNF/FNH), and branch (BRF/BRH) coverage as diagnostic evidence
// (compared against DefaultCoverageThreshold, currently 0).
func computeDetailedNodeLCOV(workDir string, jsSourceFiles []string, lcov []byte) (float64, int, []CoverageScopeMetric, []string, bool) {
	type fileCov struct{ lf, lh, fnf, fnh, brf, brh int }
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
	curLF, curLH, curFNF, curFNH, curBRF, curBRH := -1, -1, -1, -1, -1, -1
	daTotal, daHit := 0, 0
	seenLines := map[int]bool{}
	invalid := false
	flush := func() {
		if curFile == "" {
			return
		}
		if curLF < 0 || curLH < 0 || curLH > curLF || daTotal != curLF || daHit != curLH {
			invalid = true
			return
		}
		if curFNF >= 0 && (curFNH < 0 || curFNH > curFNF) {
			invalid = true
			return
		}
		if curBRF >= 0 && (curBRH < 0 || curBRH > curBRF) {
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
			byFile[slash] = fileCov{
				lf: curLF, lh: curLH,
				fnf: max(0, curFNF), fnh: max(0, curFNH),
				brf: max(0, curBRF), brh: max(0, curBRH),
			}
		}
		curFile, curLF, curLH, curFNF, curFNH, curBRF, curBRH = "", -1, -1, -1, -1, -1, -1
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
				return 0, 0, nil, nil, false
			}
			curFile = strings.TrimPrefix(line, "SF:")
		case strings.HasPrefix(line, "DA:"):
			parts := strings.Split(strings.TrimPrefix(line, "DA:"), ",")
			if len(parts) < 2 {
				return 0, 0, nil, nil, false
			}
			ln, lErr := strconv.Atoi(parts[0])
			hits, hErr := strconv.Atoi(parts[1])
			if lErr != nil || hErr != nil || ln <= 0 || hits < 0 || seenLines[ln] {
				return 0, 0, nil, nil, false
			}
			seenLines[ln] = true
			daTotal++
			if hits > 0 {
				daHit++
			}
		case strings.HasPrefix(line, "LF:"):
			v, err := strconv.Atoi(strings.TrimPrefix(line, "LF:"))
			if err != nil || v < 0 {
				return 0, 0, nil, nil, false
			}
			curLF = v
		case strings.HasPrefix(line, "LH:"):
			v, err := strconv.Atoi(strings.TrimPrefix(line, "LH:"))
			if err != nil || v < 0 {
				return 0, 0, nil, nil, false
			}
			curLH = v
		case strings.HasPrefix(line, "FNF:"):
			if v, err := strconv.Atoi(strings.TrimPrefix(line, "FNF:")); err == nil && v >= 0 {
				curFNF = v
			}
		case strings.HasPrefix(line, "FNH:"):
			if v, err := strconv.Atoi(strings.TrimPrefix(line, "FNH:")); err == nil && v >= 0 {
				curFNH = v
			}
		case strings.HasPrefix(line, "BRF:"):
			if v, err := strconv.Atoi(strings.TrimPrefix(line, "BRF:")); err == nil && v >= 0 {
				curBRF = v
			}
		case strings.HasPrefix(line, "BRH:"):
			if v, err := strconv.Atoi(strings.TrimPrefix(line, "BRH:")); err == nil && v >= 0 {
				curBRH = v
			}
		case line == "end_of_record":
			flush()
			if invalid {
				return 0, 0, nil, nil, false
			}
		}
	}
	flush()
	if invalid {
		return 0, 0, nil, nil, false
	}

	sortedFiles := make([]string, 0, len(jsSourceFiles))
	sortedFiles = append(sortedFiles, jsSourceFiles...)
	sort.Strings(sortedFiles)

	totalLF, totalLH := 0, 0
	var scopes []CoverageScopeMetric
	var weak []string
	for _, rel := range sortedFiles {
		slash := filepath.ToSlash(rel)
		c, ok := byFile[slash]
		if !ok {
			if raw, err := os.ReadFile(filepath.Join(workDir, filepath.FromSlash(slash))); err == nil {
				execLines := countExecutableLines(raw)
				totalLF += execLines
				if execLines > 0 {
					zero := 0.0
					scopes = append(scopes, CoverageScopeMetric{Scope: slash, LinePct: &zero, Passed: false})
					weak = append(weak, fmt.Sprintf("%s (line 0.00%%)", slash))
				}
			}
			continue
		}
		totalLF += c.lf
		totalLH += c.lh
		passed := true
		metric := CoverageScopeMetric{Scope: slash}
		if c.lf > 0 {
			lp := (float64(c.lh) / float64(c.lf)) * 100.0
			metric.LinePct = &lp
			if lp <= DefaultCoverageThreshold {
				passed = false
				weak = append(weak, fmt.Sprintf("%s (line %.2f%%)", slash, lp))
			}
		}
		if c.fnf > 0 {
			fp := (float64(c.fnh) / float64(c.fnf)) * 100.0
			metric.FunctionPct = &fp
			if fp <= DefaultCoverageThreshold {
				passed = false
				weak = append(weak, fmt.Sprintf("%s (func %.2f%%)", slash, fp))
			}
		}
		if c.brf > 0 {
			bp := (float64(c.brh) / float64(c.brf)) * 100.0
			metric.BranchPct = &bp
			if bp <= DefaultCoverageThreshold {
				passed = false
				weak = append(weak, fmt.Sprintf("%s (branch %.2f%%)", slash, bp))
			}
		}
		metric.Passed = passed
		scopes = append(scopes, metric)
	}
	if totalLF == 0 {
		return 0, 0, nil, nil, false
	}
	return (float64(totalLH) / float64(totalLF)) * 100.0, totalLF, scopes, weak, true
}
