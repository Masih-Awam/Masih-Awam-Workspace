package sandboxd

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

type rawPkgJSON struct {
	Name            string            `json:"name"`
	Version         string            `json:"version"`
	Dependencies    map[string]string `json:"dependencies"`
	DevDependencies map[string]string `json:"devDependencies"`
	Overrides       map[string]string `json:"overrides"`
}

type rawLockPackage struct {
	Version              string            `json:"version"`
	Dependencies         map[string]string `json:"dependencies"`
	OptionalDependencies map[string]string `json:"optionalDependencies"`
}

type rawLockFile struct {
	Name            string                    `json:"name"`
	Version         string                    `json:"version"`
	LockfileVersion int                       `json:"lockfileVersion"`
	Requires        bool                      `json:"requires"`
	Packages        map[string]rawLockPackage `json:"packages"`
}

type rawNpmAuditV2 struct {
	Metadata struct {
		Vulnerabilities toolchain.DependencyVulnSummary `json:"vulnerabilities"`
	} `json:"metadata"`
	Vulnerabilities map[string]struct {
		Name         string `json:"name"`
		Severity     string `json:"severity"`
		IsDirect     bool   `json:"isDirect"`
		Range        string `json:"range"`
		Via          []any  `json:"via"`
		FixAvailable any    `json:"fixAvailable"`
	} `json:"vulnerabilities"`
}

// AuditNodeJS builds a project-scoped dependency graph from the toolchain lockfile and runs npm audit.
func AuditNodeJS(ctx context.Context, toolchainDir string, pkgJSONRaw string) toolchain.DependencyAuditReport {
	report := toolchain.DependencyAuditReport{
		OK:              false,
		AuditedAt:       time.Now().UTC().Format(time.RFC3339),
		Vulnerabilities: []toolchain.DependencyVulnerability{},
		Graph:           []toolchain.DependencyNode{},
	}

	var pkg rawPkgJSON
	if err := json.Unmarshal([]byte(pkgJSONRaw), &pkg); err != nil {
		report.OK = false
		report.Error = fmt.Sprintf("invalid package.json: %v", err)
		return report
	}
	if len(pkg.Overrides) > 0 {
		report.Overrides = pkg.Overrides
	}

	lockPath := filepath.Join(toolchainDir, "node_modules", ".package-lock.json")
	lockBytes, err := os.ReadFile(lockPath)
	if err != nil {
		report.Error = fmt.Sprintf("read toolchain lockfile: %v", err)
		return report
	}
	var lock rawLockFile
	if err := json.Unmarshal(lockBytes, &lock); err != nil {
		report.Error = fmt.Sprintf("parse toolchain lockfile: %v", err)
		return report
	}

	directSet := make(map[string]bool)
	devSet := make(map[string]bool)
	queue := make([]string, 0, len(pkg.Dependencies)+len(pkg.DevDependencies))
	for name := range pkg.Dependencies {
		directSet[name] = true
		queue = append(queue, name)
	}
	for name := range pkg.DevDependencies {
		if !directSet[name] {
			devSet[name] = true
		}
		directSet[name] = true
		queue = append(queue, name)
	}
	sort.Strings(queue)
	report.DirectCount = len(directSet)

	visited := make(map[string]bool)
	depsMap := make(map[string][]string)
	revMap := make(map[string]map[string]bool)
	versionMap := make(map[string]string)

	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if visited[cur] {
			continue
		}
		visited[cur] = true

		lp, ok := lock.Packages["node_modules/"+cur]
		if !ok {
			versionMap[cur] = "unknown"
			continue
		}
		ver := lp.Version
		versionMap[cur] = ver

		var children []string
		for child := range lp.Dependencies {
			children = append(children, child)
		}
		sort.Strings(children)
		depsMap[cur] = children
		for _, child := range children {
			if revMap[child] == nil {
				revMap[child] = make(map[string]bool)
			}
			revMap[child][cur] = true
			if !visited[child] {
				queue = append(queue, child)
			}
		}
	}

	// Run npm audit --json if npm is available in the toolchain
	runtimeDir := filepath.Join(toolchainDir, "runtime")
	npmExe, npmPrefix := npmCommandSpec(runtimeDir)
	if !nodeRuntimeHasNpm(runtimeDir) {
		report.Error = "npm is not available in the toolchain; vulnerability audit did not run."
	} else if len(visited) == 0 {
		report.Error = "No resolved packages were found in the toolchain lockfile; audit did not run."
	} else {
		runNpmAudit(ctx, toolchainDir, npmExe, npmPrefix, pkgJSONRaw, &pkg, &lock, visited, &report)
	}

	vulnByPkg := make(map[string][]toolchain.DependencyVulnerability)
	for _, v := range report.Vulnerabilities {
		vulnByPkg[v.Package] = append(vulnByPkg[v.Package], v)
	}

	names := make([]string, 0, len(visited))
	for n := range visited {
		names = append(names, n)
	}
	sort.Slice(names, func(i, j int) bool {
		di, dj := directSet[names[i]], directSet[names[j]]
		if di != dj {
			return di
		}
		return names[i] < names[j]
	})

	graph := make([]toolchain.DependencyNode, 0, len(names))
	for _, name := range names {
		var dependents []string
		for d := range revMap[name] {
			dependents = append(dependents, d)
		}
		sort.Strings(dependents)
		graph = append(graph, toolchain.DependencyNode{
			Name:            name,
			Version:         versionMap[name],
			Direct:          directSet[name],
			Dev:             devSet[name],
			Dependencies:    depsMap[name],
			Dependents:      dependents,
			Vulnerabilities: vulnByPkg[name],
		})
	}
	report.Graph = graph
	report.TotalPackages = len(graph)
	report.OK = report.Error == "" && report.AuditedAt != "" && report.Summary.Total == 0 && len(visited) > 0
	return report
}

func runNpmAudit(
	ctx context.Context,
	toolchainDir, npmExe string,
	npmPrefix []string,
	pkgJSONRaw string,
	pkg *rawPkgJSON,
	lock *rawLockFile,
	visited map[string]bool,
	report *toolchain.DependencyAuditReport,
) {
	tmpDir, err := os.MkdirTemp("", "mawam-audit-*")
	if err != nil {
		report.Error = err.Error()
		return
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	if err := os.WriteFile(filepath.Join(tmpDir, "package.json"), []byte(pkgJSONRaw), 0o644); err != nil {
		report.Error = err.Error()
		return
	}

	filtered := make(map[string]any, len(visited)+1)
	rootMeta := map[string]any{
		"name":    pkg.Name,
		"version": pkg.Version,
	}
	if len(pkg.Dependencies) > 0 {
		rootMeta["dependencies"] = pkg.Dependencies
	}
	if len(pkg.DevDependencies) > 0 {
		rootMeta["devDependencies"] = pkg.DevDependencies
	}
	filtered[""] = rootMeta
	for name := range visited {
		key := "node_modules/" + name
		if lp, ok := lock.Packages[key]; ok {
			filtered[key] = lp
		}
	}
	lockOut, _ := json.Marshal(map[string]any{
		"name":            pkg.Name,
		"version":         pkg.Version,
		"lockfileVersion": 3,
		"requires":        true,
		"packages":        filtered,
	})
	if err := os.WriteFile(filepath.Join(tmpDir, "package-lock.json"), lockOut, 0o644); err != nil {
		report.Error = err.Error()
		return
	}

	ensurePlatformHomeDirs(tmpDir)
	auditCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	auditArgs := append(append([]string(nil), npmPrefix...), "audit", "--json", "--no-update-notifier")
	cmd := exec.CommandContext(auditCtx, npmExe, auditArgs...)
	cmd.Dir = tmpDir
	cmd.Env = append([]string{"PATH=" + sandboxPathEnv(stackRuntimeBinDir(toolchainDir))}, platformRuntimeEnv(tmpDir, tmpDir)...)
	var out, errOut bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errOut
	_ = cmd.Run() // npm audit exits non-zero when vulnerabilities exist; parse stdout JSON regardless

	var parsed rawNpmAuditV2
	if err := json.Unmarshal(out.Bytes(), &parsed); err != nil {
		report.Error = "npm audit returned an invalid or missing JSON response; audit did not complete."
		if text := strings.TrimSpace(errOut.String()); text != "" {
			report.Error += " " + text
		}
		return
	}
	if auditCtx.Err() != nil {
		report.Error = "npm audit timed out or was cancelled; audit did not complete."
		return
	}
	var rawEnvelope map[string]any
	if err := json.Unmarshal(out.Bytes(), &rawEnvelope); err == nil {
		if errVal, hasErr := rawEnvelope["error"]; hasErr && errVal != nil {
			report.Error = "npm audit reported an error; audit did not complete."
			return
		}
	}
	report.Summary = parsed.Metadata.Vulnerabilities
	vulns := make([]toolchain.DependencyVulnerability, 0, len(parsed.Vulnerabilities))
	for name, v := range parsed.Vulnerabilities {
		dv := toolchain.DependencyVulnerability{
			Package:  name,
			Severity: v.Severity,
			Range:    v.Range,
			IsDirect: v.IsDirect,
		}
		for _, item := range v.Via {
			switch typed := item.(type) {
			case string:
				dv.Via = append(dv.Via, typed)
			case map[string]any:
				if t, ok := typed["title"].(string); ok && dv.Title == "" {
					dv.Title = t
				}
				if u, ok := typed["url"].(string); ok && dv.URL == "" {
					dv.URL = u
				}
			}
		}
		switch fx := v.FixAvailable.(type) {
		case bool:
			if fx {
				dv.FixAvailable = "npm audit fix"
			}
		case map[string]any:
			if fn, ok := fx["name"].(string); ok {
				if fv, ok2 := fx["version"].(string); ok2 {
					dv.FixAvailable = fn + "@" + fv
				}
			}
		}
		vulns = append(vulns, dv)
	}
	sort.Slice(vulns, func(i, j int) bool { return vulns[i].Package < vulns[j].Package })
	report.Vulnerabilities = vulns
}

func buildAuditVerifyStep(report toolchain.DependencyAuditReport) toolchain.VerifyStep {
	if report.Error != "" || !report.OK {
		out := "Publish blocked: dependency security audit did not complete."
		if report.Error != "" {
			out += " " + report.Error
		}
		if report.Summary.Total > 0 {
			out += fmt.Sprintf(" %d vulnerabilities were reported before the failure.", report.Summary.Total)
		}
		return toolchain.VerifyStep{
			ID:     "audit",
			Name:   "Dependency Security Audit",
			OK:     false,
			Output: out,
		}
	}
	if report.Summary.Total == 0 {
		out := fmt.Sprintf("0 vulnerabilities across %d packages (%d direct).", report.TotalPackages, report.DirectCount)
		return toolchain.VerifyStep{
			ID:     "audit",
			Name:   "Dependency Security Audit",
			OK:     true,
			Output: out,
		}
	}
	lines := []string{
		fmt.Sprintf("Publish blocked: %d vulnerabilities found (critical=%d, high=%d, moderate=%d, low=%d). Fix all vulnerabilities via dependencyOverrides before publishing:",
			report.Summary.Total, report.Summary.Critical, report.Summary.High, report.Summary.Moderate, report.Summary.Low),
	}
	for _, v := range report.Vulnerabilities {
		via := ""
		if len(v.Via) > 0 {
			via = " via " + strings.Join(v.Via, " -> ")
		}
		fix := ""
		if v.FixAvailable != "" {
			fix = " (fix: " + v.FixAvailable + ")"
		}
		lines = append(lines, fmt.Sprintf("- %s [%s]%s%s", v.Package, v.Severity, via, fix))
	}
	return toolchain.VerifyStep{
		ID:     "audit",
		Name:   "Dependency Security Audit",
		OK:     false,
		Output: strings.Join(lines, "\n"),
	}
}
