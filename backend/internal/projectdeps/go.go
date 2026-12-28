package projectdeps

import (
	"fmt"
	"sort"
	"strings"

	"golang.org/x/mod/modfile"
	"golang.org/x/mod/semver"
)

type goModInfo struct {
	Dir       string
	Path      string
	Raw       []byte
	Digest    string
	Module    string
	GoVersion string
	Toolchain string
	File      *modfile.File
	WorkFile  *modfile.WorkFile
	WorkPath  string
	SumCount  int
}

func (b *graphBuilder) buildGoRoots(d *discovery) error {
	dirs := make([]string, 0, len(d.goMods))
	for dir := range d.goMods {
		dirs = append(dirs, dir)
	}
	sort.Strings(dirs)

	workCache := map[string]*modfile.WorkFile{}
	for _, wdir := range sortedDiscoveryKeys(d.goWorks) {
		wf := d.goWorks[wdir]
		raw, err := b.reader.read(wf.path)
		if err != nil {
			continue
		}
		parsed, pErr := modfile.ParseWork(wf.path, raw, nil)
		if pErr != nil {
			continue
		}
		workCache[wdir] = parsed
	}

	for _, dir := range dirs {
		df := d.goMods[dir]
		raw, err := b.reader.read(df.path)
		if err != nil {
			b.addRoot(Root{
				RootID: rootIDFor("go", dir), Ecosystem: "go", ManifestPath: df.path,
				ResolutionSource: ResolutionNone, Completeness: CompletenessError, Reason: "Could not read go.mod.",
				Parser: "go.mod", Issues: []Issue{{Code: "invalid_manifest", Detail: err.Error(), File: df.path}},
			})
			continue
		}
		mf, pErr := modfile.Parse(df.path, raw, nil)
		if pErr != nil {
			b.addRoot(Root{
				RootID: rootIDFor("go", dir), Ecosystem: "go", ManifestPath: df.path,
				ResolutionSource: ResolutionNone, Completeness: CompletenessError, Reason: "Invalid go.mod.",
				ManifestDigest: digestHex(raw), Parser: "go.mod",
				Issues: []Issue{{Code: "invalid_manifest", Detail: "Invalid go.mod: " + pErr.Error(), File: df.path}},
			})
			continue
		}
		info := goModInfo{Dir: dir, Path: df.path, Raw: raw, Digest: digestHex(raw), File: mf}
		if mf.Module != nil {
			info.Module = strings.TrimSpace(mf.Module.Mod.Path)
		}
		if mf.Go != nil {
			info.GoVersion = mf.Go.Version
		}
		if mf.Toolchain != nil {
			info.Toolchain = mf.Toolchain.Name
		}
		// Locate the nearest ancestor go.work (including same directory).
		for wdir := dir; ; wdir = pathDirname(wdir) {
			if wf, ok := workCache[wdir]; ok {
				info.WorkFile = wf
				info.WorkPath = joinRel(wdir, "go.work")
				break
			}
			if wdir == "" {
				break
			}
		}
		if sf, ok := d.goSums[dir]; ok {
			if sumRaw, sErr := b.reader.read(sf.path); sErr == nil {
				info.SumCount = countGoSumEntries(sumRaw)
			}
		}
		if err := b.buildGoSpec(info, d); err != nil {
			return err
		}
	}
	return nil
}

func sortedDiscoveryKeys(m map[string]discoveredFile) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func countGoSumEntries(raw []byte) int {
	n := 0
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.TrimSpace(line) != "" {
			n++
		}
	}
	return n
}

type goReplace struct {
	OldPath, OldVersion string
	NewPath, NewVersion string
	Local               bool
	FromWork            bool
}

func effectiveGoRequires(info goModInfo) []*modfile.Require {
	if info.File == nil {
		return nil
	}
	return info.File.Require
}

func collectGoReplaces(info goModInfo) []goReplace {
	var out []goReplace
	addFrom := func(file *modfile.File, fromWork bool) {
		for _, r := range file.Replace {
			gr := goReplace{
				OldPath: r.Old.Path, OldVersion: r.Old.Version,
				NewPath: r.New.Path, NewVersion: r.New.Version,
				Local: isLocalGoReplacement(r.New.Path), FromWork: fromWork,
			}
			out = append(out, gr)
		}
	}
	addFrom(info.File, false)
	if info.WorkFile != nil {
		// go.work replace directives apply across all workspace modules and override module-level ones.
		var wfMod modfile.File
		for _, r := range info.WorkFile.Replace {
			gr := goReplace{
				OldPath: r.Old.Path, OldVersion: r.Old.Version,
				NewPath: r.New.Path, NewVersion: r.New.Version,
				Local: isLocalGoReplacement(r.New.Path), FromWork: true,
			}
			wfMod.Replace = append(wfMod.Replace, r)
			_ = gr
		}
		// Work replacements take precedence: prepend them.
		var workReplaces []goReplace
		for _, r := range info.WorkFile.Replace {
			workReplaces = append(workReplaces, goReplace{
				OldPath: r.Old.Path, OldVersion: r.Old.Version,
				NewPath: r.New.Path, NewVersion: r.New.Version,
				Local: isLocalGoReplacement(r.New.Path), FromWork: true,
			})
		}
		out = append(workReplaces, out...)
	}
	return out
}

func isLocalGoReplacement(newPath string) bool {
	p := strings.TrimSpace(newPath)
	return p == "." || p == ".." || strings.HasPrefix(p, "./") || strings.HasPrefix(p, "../") || strings.HasPrefix(p, "/") || strings.Contains(p, `\`)
}

func findGoReplace(replaces []goReplace, modPath, version string) *goReplace {
	for i := range replaces {
		r := replaces[i]
		if r.OldPath != modPath {
			continue
		}
		if r.OldVersion == "" || r.OldVersion == version {
			return &replaces[i]
		}
	}
	return nil
}

func (b *graphBuilder) buildGoSpec(info goModInfo, d *discovery) error {
	rootID := rootIDFor("go", info.Dir)
	rootNodeID := rootInstanceID(rootID)
	if info.Module == "" {
		b.addRoot(Root{
			RootID: rootID, Ecosystem: "go", ManifestPath: info.Path,
			ResolutionSource: ResolutionNone, Completeness: CompletenessError, Reason: "go.mod does not declare a module path.",
			ManifestDigest: info.Digest, Parser: "go.mod",
			Issues: []Issue{{Code: "invalid_manifest", Detail: "go.mod is missing a module directive.", File: info.Path}},
		})
		return nil
	}
	parserLabel := "go.mod"
	if info.WorkPath != "" {
		parserLabel = "go.mod + go.work"
	}
	if info.SumCount > 0 {
		parserLabel += fmt.Sprintf(" (go.sum checksum entries: %d, supplemental)", info.SumCount)
	}
	rootManifestPath := info.Path
	b.addNode(Node{
		InstanceID: rootNodeID, RootID: rootID, Ecosystem: "go", Name: info.Module,
		Version: "main", SourceKind: "root", Direct: false, Scope: ScopeRuntime,
		Status: StatusResolved, Category: "root", ManifestPath: rootManifestPath,
		EvidenceRefs: []string{"manifest:" + rootManifestPath},
	})

	issues := []Issue{}
	replaces := collectGoReplaces(info)
	// Record exclusions informationally only; never fabricate exclude resolution.
	for _, ex := range info.File.Exclude {
		issues = append(issues, Issue{Code: "go_exclude", Detail: "go.mod excludes " + ex.Mod.Path + " " + ex.Mod.Version + " (minimum version selection applies).", File: info.Path, Severity: "info"})
	}
	if info.WorkFile != nil {
		for _, use := range info.WorkFile.Use {
			if u := strings.TrimSpace(use.Path); u != "" {
				issues = append(issues, Issue{Code: "go_workspace", Detail: "go.work uses module directory " + u + ".", File: info.WorkPath, Severity: "info"})
			}
		}
	}

	declaredCount := 0
	if reqs := effectiveGoRequires(info); len(reqs) > 0 {
		sorted := append([]*modfile.Require{}, reqs...)
		sort.SliceStable(sorted, func(i, j int) bool {
			if sorted[i].Mod.Path != sorted[j].Mod.Path {
				return sorted[i].Mod.Path < sorted[j].Mod.Path
			}
			return sorted[i].Mod.Version < sorted[j].Mod.Version
		})
		for _, req := range sorted {
			declaredCount++
			reqPath := strings.TrimSpace(req.Mod.Path)
			reqVersion := strings.TrimSpace(req.Mod.Version)
			if reqPath == "" {
				continue
			}
			rep := findGoReplace(replaces, reqPath, reqVersion)
			sourceKind := "module"
			source := ""
			name := reqPath
			purl := ""
			var nodeID string
			if rep != nil {
				if rep.Local {
					sourceKind = "path"
					source = rep.NewPath
					nodeID = rootID + "::mod:" + reqPath + "@declared-local"
					issues = append(issues, Issue{Code: "local_replace_not_followed", Detail: "Local replace for " + reqPath + " is not read from the host filesystem; resolution evidence is required.", File: info.Path})
				} else {
					sourceKind = "replace"
					source = "replace " + reqPath + " => " + rep.NewPath + "@" + rep.NewVersion
					name = rep.NewPath
					if rep.NewVersion != "" {
						purl = encodeGoPURL(rep.NewPath, rep.NewVersion)
					}
					nodeID = rootID + "::mod:" + reqPath + "=>" + rep.NewPath + "@" + rep.NewVersion
				}
			} else {
				nodeID = rootID + "::mod:" + reqPath + "@" + reqVersion
			}
			b.addNode(Node{
				InstanceID: nodeID, RootID: rootID, Ecosystem: "go", Name: name,
				Version: "", DeclaredRange: reqVersion, PURL: purl, SourceKind: sourceKind, Source: source,
				Direct: !req.Indirect, Scope: ScopeRuntime, Status: StatusDeclared,
				Category: goCategory(req.Indirect), ManifestPath: info.Path,
				Line:          findGoModLine(string(info.Raw), reqPath),
				EvidenceRefs:  []string{"manifest:" + info.Path},
				AuditEligible: false, AuditExcluded: "selected version not resolved",
			})
			b.addEdge(Edge{FromID: rootNodeID, ToID: nodeID, Kind: "require", Requirement: reqVersion, Evidence: info.Path})
		}
	}

	completeness := CompletenessPartial
	reason := "Resolution evidence required. Ask your agent to collect the Go module graph for this revision."
	resolutionSource := ResolutionManifest
	if len(effectiveGoRequires(info)) == 0 {
		// A module with no external requirements is genuinely empty.
		completeness = CompletenessEmpty
		reason = "No module requirements declared."
	}

	// Apply revision-bound agent-reported Go resolution evidence (go list -m -json all + go mod graph).
	for _, rec := range b.evidence {
		if rec.Summary.Ecosystem != "go" || rec.Summary.ManifestPath != info.Path {
			continue
		}
		if rec.Submission.Go == nil {
			continue
		}
		ok, evIssues := b.applyGoEvidence(rootID, rootNodeID, info, rec)
		if !ok {
			issues = append(issues, evIssues...)
			continue
		}
		issues = append(issues, evIssues...)
		completeness = CompletenessResolved
		if len(evIssues) > 0 {
			completeness = CompletenessPartial
			reason = "Agent-reported resolution evidence has inconsistencies; see diagnostics."
		} else {
			reason = ""
		}
		resolutionSource = ResolutionAgentReported
	}
	b.addRoot(Root{
		RootID: rootID, Ecosystem: "go", ManifestPath: info.Path,
		ResolutionSource: resolutionSource, Completeness: completeness, Reason: reason,
		DeclaredCount: declaredCount, ManifestDigest: info.Digest, Parser: parserLabel, Issues: issues,
	})
	return nil
}

func goCategory(indirect bool) string {
	if indirect {
		return "transitive"
	}
	return "direct"
}

func findGoModLine(raw, modulePath string) int {
	for i, line := range strings.Split(raw, "\n") {
		if strings.Contains(line, modulePath) {
			return i + 1
		}
	}
	return 0
}

type goEvidenceNode struct {
	Path        string
	Version     string
	EffPath     string
	EffVersion  string
	Main        bool
	Indirect    bool
	Replaced    bool
	ReplaceFrom string
}

func (b *graphBuilder) applyGoEvidence(rootID, rootNodeID string, info goModInfo, rec storedEvidence) (bool, []Issue) {
	ev := rec.Submission.Go
	issues := []Issue{}
	if ev == nil || (len(ev.Modules) == 0 && len(ev.Graph) == 0) {
		return false, []Issue{{Code: "invalid_evidence", Detail: "Go evidence must include selected modules and module graph.", File: info.Path}}
	}
	if len(ev.Modules) == 0 || len(ev.Graph) == 0 {
		return false, []Issue{{Code: "invalid_evidence", Detail: "Go evidence requires both selected module list and module requirement graph.", File: info.Path}}
	}
	config := rec.Submission.Configuration
	publicEstablished := false
	if v, ok := config["publicRegistry"].(bool); ok && v {
		publicEstablished = true
	}
	if s, ok := config["moduleSource"].(string); ok {
		ls := strings.ToLower(s)
		if strings.Contains(ls, "proxy.golang.org") || strings.Contains(ls, "public") {
			publicEstablished = true
		}
	}
	// Remove declared-only placeholders for this root; evidence becomes the authoritative resolved inventory.
	b.clearNonRootNodes(rootID)
	hasMain := false
	nodesByRequested := map[string]string{} // original path@version -> nodeID
	nodesByEffective := map[string]string{} // effective path@effectiveVersion -> nodeID
	nodesByPath := map[string][]string{}
	mainNodeID := rootNodeID

	for _, mod := range ev.Modules {
		pathName := strings.TrimSpace(mod.Path)
		if pathName == "" {
			return false, []Issue{{Code: "invalid_evidence", Detail: "Go evidence module is missing path.", File: info.Path}}
		}
		if mod.Main {
			if pathName != info.Module {
				return false, []Issue{{Code: "invalid_evidence", Detail: "Go evidence main module " + pathName + " does not match go.mod module " + info.Module + ".", File: info.Path}}
			}
			hasMain = true
			mainNodeID = rootNodeID
			continue
		}
		origVersion := strings.TrimSpace(mod.Version)
		effPath := pathName
		effVersion := origVersion
		replaced := strings.TrimSpace(mod.ReplacePath) != ""
		if replaced {
			effPath = strings.TrimSpace(mod.ReplacePath)
			effVersion = strings.TrimSpace(mod.ReplaceVersion)
		}
		if effVersion == "" || !semver.IsValid(effVersion) {
			// Pseudo-versions remain valid semver in Go's x/mod; reject totally empty/invalid versions as malformed evidence.
			if effVersion == "" {
				return false, []Issue{{Code: "invalid_evidence", Detail: "Go evidence module " + pathName + " is missing selected version.", File: info.Path}}
			}
		}
		sourceKind := "module"
		source := ""
		if replaced {
			sourceKind = "replace"
			source = "replace " + pathName + "@" + origVersion + " => " + effPath
			if effVersion != "" {
				source += "@" + effVersion
			}
		}
		name := effPath
		declaredRange := origVersion
		if !replaced {
			declaredRange = ""
		}
		id := rootID + "::mod:" + pathName + "=>" + effPath + "@" + effVersion
		purl := encodeGoPURL(effPath, effVersion)
		excludeReason := "public source not established"
		eligible := publicEstablished
		if eligible {
			excludeReason = ""
		}
		b.addNode(Node{
			InstanceID: id, RootID: rootID, Ecosystem: "go", Name: name,
			Version: effVersion, DeclaredRange: declaredRange, PURL: purl,
			SourceKind: sourceKind, Source: source, Direct: !mod.Indirect,
			Scope: ScopeRuntime, Status: StatusResolved,
			Category: goCategory(mod.Indirect), Location: pathName,
			EvidenceRefs:  []string{"evidence:" + rec.Summary.ID},
			AuditEligible: eligible, AuditExcluded: excludeReason,
		})
		// Mark audit eligibility explicitly even when false (addNode doesn't clear).
		if !eligible {
			b.setNodeAuditEligibility(id, false, excludeReason)
		}
		nodesByRequested[pathName+"@"+origVersion] = id
		nodesByRequested[pathName+"@"+effVersion] = id
		nodesByRequested[pathName] = id
		nodesByEffective[effPath+"@"+effVersion] = id
		nodesByPath[pathName] = append(nodesByPath[pathName], id)
		nodesByPath[effPath] = append(nodesByPath[effPath], id)
	}
	if !hasMain {
		return false, []Issue{{Code: "invalid_evidence", Detail: "Go evidence selected module list does not include the main module.", File: info.Path}}
	}

	// Root edges from evidence: edges whose source is the main module denote direct requirements.
	// go mod graph lines look like "source@version target@version" where the main module source is "module@" or "module@version".
	seenDeps := map[string]bool{}
	graphLines := append([]string{}, ev.Graph...)
	sort.Strings(graphLines)
	for _, line := range graphLines {
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) == 0 {
			continue
		}
		if len(fields) == 1 {
			// A single module with no requirements; no edge to add.
			continue
		}
		if len(fields) > 2 {
			return false, []Issue{{Code: "invalid_evidence", Detail: "Malformed go mod graph line: " + line, File: info.Path}}
		}
		fromPath, fromVer := splitGoModuleToken(fields[0])
		toPath, toVer := splitGoModuleToken(fields[1])
		if fromPath == "" || toPath == "" {
			return false, []Issue{{Code: "invalid_evidence", Detail: "Malformed go mod graph module reference: " + line, File: info.Path}}
		}
		// Modern Go emits synthetic edges for the language/toolchain pseudo-modules (go@1.xx, toolchain@go1.xx).
		if isGoToolchainPseudoModule(fromPath) || isGoToolchainPseudoModule(toPath) {
			continue
		}
		fromID := ""
		isMainFrom := fromPath == info.Module && (fromVer == "" || fromVer == "devel" || fromVer == "main")
		if isMainFrom {
			fromID = mainNodeID
		} else {
			fromID = lookupGoNode(nodesByRequested, nodesByEffective, nodesByPath, fromPath, fromVer)
		}
		if fromID == "" {
			issues = append(issues, Issue{Code: "go_graph_inconsistent", Detail: "go mod graph source module is missing from selected module list: " + fields[0], File: info.Path})
			fromID = unresolvedGoNode(b, rootID, fromPath, fromVer, rec.Summary.ID, fromPath)
		}
		toID := lookupGoNode(nodesByRequested, nodesByEffective, nodesByPath, toPath, toVer)
		if toID == "" {
			toID = unresolvedGoNode(b, rootID, toPath, toVer, rec.Summary.ID, toPath+"@"+toVer)
			issues = append(issues, Issue{Code: "go_graph_inconsistent", Detail: "go mod graph target is missing from selected module list: " + fields[1], File: info.Path})
		}
		b.addEdge(Edge{
			FromID: fromID, ToID: toID, Kind: "module-requirement",
			Requirement: toVer, Evidence: "evidence:" + rec.Summary.ID,
		})
		if fromID == mainNodeID && !seenDeps[toID] {
			seenDeps[toID] = true
			b.markNodeDirect(toID, info.Path, findGoModLine(string(info.Raw), toPath), ScopeRuntime)
		}
	}
	if len(issues) > 0 {
		return true, issues
	}
	return true, nil
}

func isGoToolchainPseudoModule(path string) bool {
	return path == "go" || path == "toolchain"
}

func unresolvedGoNode(b *graphBuilder, rootID, modulePath, version, evidenceID, key string) string {
	id := rootID + "::go-unresolved:" + shortHash(key) + ":" + modulePath
	b.addNode(Node{
		InstanceID: id, RootID: rootID, Ecosystem: "go", Name: modulePath, Version: "",
		DeclaredRange: version, SourceKind: "unresolved", Direct: false,
		Scope: ScopeUnknown, Status: StatusUnresolved, Category: "transitive",
		EvidenceRefs:  []string{"evidence:" + evidenceID},
		AuditExcluded: "unresolved version",
	})
	return id
}

func splitGoModuleToken(tok string) (path, version string) {
	tok = strings.TrimSpace(tok)
	idx := strings.LastIndex(tok, "@")
	if idx < 0 {
		return tok, ""
	}
	return tok[:idx], tok[idx+1:]
}

func lookupGoNode(byRequested, byEffective map[string]string, byPath map[string][]string, modPath, version string) string {
	if version != "" {
		if id, ok := byRequested[modPath+"@"+version]; ok {
			return id
		}
		if id, ok := byEffective[modPath+"@"+version]; ok {
			return id
		}
	}
	if id, ok := byRequested[modPath]; ok && version == "" {
		return id
	}
	if ids := byPath[modPath]; len(ids) == 1 {
		return ids[0]
	}
	return ""
}
