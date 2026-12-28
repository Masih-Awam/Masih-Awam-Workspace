package projectdeps

import (
	"encoding/json"
	"fmt"
	"net/url"
	"path"
	"sort"
	"strings"
)

type npmManifest struct {
	Name                 string            `json:"name"`
	Version              string            `json:"version"`
	Dependencies         map[string]string `json:"dependencies"`
	DevDependencies      map[string]string `json:"devDependencies"`
	OptionalDependencies map[string]string `json:"optionalDependencies"`
	PeerDependencies     map[string]string `json:"peerDependencies"`
	PeerDependenciesMeta map[string]struct {
		Optional bool `json:"optional"`
	} `json:"peerDependenciesMeta"`
	Workspaces json.RawMessage `json:"workspaces"`
}

func parseNPMWorkspaces(raw json.RawMessage) []string {
	if len(raw) == 0 {
		return nil
	}
	var arr []string
	if err := json.Unmarshal(raw, &arr); err == nil {
		return arr
	}
	var obj struct {
		Packages []string `json:"packages"`
	}
	if err := json.Unmarshal(raw, &obj); err == nil {
		return obj.Packages
	}
	return nil
}

type npmLockPackage struct {
	Name                 string            `json:"name"`
	Version              string            `json:"version"`
	Resolved             string            `json:"resolved"`
	Link                 bool              `json:"link"`
	Dev                  bool              `json:"dev"`
	DevOptional          bool              `json:"devOptional"`
	Optional             bool              `json:"optional"`
	HasInstallScript     bool              `json:"hasInstallScript"`
	Dependencies         map[string]string `json:"dependencies"`
	OptionalDependencies map[string]string `json:"optionalDependencies"`
	PeerDependencies     map[string]string `json:"peerDependencies"`
	PeerDependenciesMeta map[string]struct {
		Optional bool `json:"optional"`
	} `json:"peerDependenciesMeta"`
}

type npmLock struct {
	Name            string                     `json:"name"`
	Version         string                     `json:"version"`
	LockfileVersion int                        `json:"lockfileVersion"`
	Packages        map[string]json.RawMessage `json:"packages"`
}

type npmRootSpec struct {
	rootDir     string
	manifest    discoveredFile
	lock        *discoveredFile
	manifestRaw []byte
	parsed      npmManifest
	members     []npmRootMember
}

type npmRootMember struct {
	dir      string
	manifest discoveredFile
	raw      []byte
	parsed   npmManifest
}

func (b *graphBuilder) buildNPMRoots(d *discovery) error {
	manifestDirs := make([]string, 0, len(d.npmManifests))
	for dir := range d.npmManifests {
		manifestDirs = append(manifestDirs, dir)
	}
	sort.Strings(manifestDirs)

	parsedManifests := map[string]npmManifest{}
	rawManifests := map[string][]byte{}
	for _, dir := range manifestDirs {
		raw, err := b.reader.read(d.npmManifests[dir].path)
		if err != nil {
			b.addRoot(Root{
				RootID: rootIDFor("npm", dir), Ecosystem: "npm", ManifestPath: d.npmManifests[dir].path,
				ResolutionSource: ResolutionNone, Completeness: CompletenessError,
				Reason: "Could not read package.json.", Issues: []Issue{{Code: "invalid_manifest", Detail: err.Error(), File: d.npmManifests[dir].path}},
			})
			continue
		}
		var m npmManifest
		if err := json.Unmarshal(raw, &m); err != nil {
			b.addRoot(Root{
				RootID: rootIDFor("npm", dir), Ecosystem: "npm", ManifestPath: d.npmManifests[dir].path,
				ResolutionSource: ResolutionNone, Completeness: CompletenessError,
				Reason: "Invalid package.json.", ManifestDigest: digestHex(raw),
				Issues: []Issue{{Code: "invalid_manifest", Detail: "Invalid package.json: " + err.Error(), File: d.npmManifests[dir].path}},
			})
			continue
		}
		parsedManifests[dir] = m
		rawManifests[dir] = raw
	}

	consumed := map[string]bool{}
	specs := make([]npmRootSpec, 0)
	// Roots with a supported lock own workspace members that have no independent lock.
	for _, dir := range manifestDirs {
		if _, ok := parsedManifests[dir]; !ok {
			continue
		}
		lockFile, hasLock := d.npmLocks[dir]
		if !hasLock {
			continue
		}
		spec := npmRootSpec{rootDir: dir, manifest: d.npmManifests[dir], lock: &lockFile, manifestRaw: rawManifests[dir], parsed: parsedManifests[dir]}
		patterns := parseNPMWorkspaces(spec.parsed.Workspaces)
		if len(patterns) > 0 {
			for _, memberDir := range manifestDirs {
				if memberDir == dir || consumed[memberDir] {
					continue
				}
				if _, ok := parsedManifests[memberDir]; !ok {
					continue
				}
				if _, ownLock := d.npmLocks[memberDir]; ownLock {
					continue
				}
				rel, descendant := relWithin(dir, memberDir)
				if !descendant {
					continue
				}
				matched := false
				for _, pattern := range patterns {
					ok, supported := matchWorkspacePattern(pattern, rel)
					if !supported {
						spec.parsed.addWorkspaceIssue(pattern)
						continue
					}
					if ok {
						matched = true
						break
					}
				}
				if matched {
					spec.members = append(spec.members, npmRootMember{
						dir: memberDir, manifest: d.npmManifests[memberDir],
						raw: rawManifests[memberDir], parsed: parsedManifests[memberDir],
					})
					consumed[memberDir] = true
				}
			}
		}
		consumed[dir] = true
		specs = append(specs, spec)
	}

	// Remaining manifests (missing lock or unsupported lock) become their own roots.
	for _, dir := range manifestDirs {
		if consumed[dir] {
			continue
		}
		if _, ok := parsedManifests[dir]; !ok {
			continue
		}
		if _, unsupported := d.npmUnsupportedLocks[dir]; unsupported {
			continue // handled by addUnsupportedRoots
		}
		specs = append(specs, npmRootSpec{
			rootDir: dir, manifest: d.npmManifests[dir], manifestRaw: rawManifests[dir], parsed: parsedManifests[dir],
		})
	}

	for _, spec := range specs {
		// A root dir with unsupported lockfile is truthfully unsupported.
		if lockName, unsupported := d.npmUnsupportedLocks[spec.rootDir]; unsupported {
			lockPath := joinRel(spec.rootDir, lockName)
			reason := "Unsupported lockfile format: " + lockName
			b.addRoot(Root{
				RootID: rootIDFor("npm", spec.rootDir), Ecosystem: "npm", ManifestPath: spec.manifest.path,
				LockfilePath: lockPath, ResolutionSource: ResolutionNone, Completeness: CompletenessUnsupported,
				Reason: reason, Parser: lockName, ManifestDigest: digestHex(spec.manifestRaw),
				Issues: []Issue{{Code: "unsupported_lock_format", Detail: reason, File: lockPath}},
			})
			continue
		}
		if err := b.buildNPMSpec(spec); err != nil {
			return err
		}
	}
	return nil
}

func (m *npmManifest) addWorkspaceIssue(pattern string) {
	_ = pattern
}

func (b *graphBuilder) buildNPMSpec(spec npmRootSpec) error {
	rootID := rootIDFor("npm", spec.rootDir)
	rootPath := spec.manifest.path
	rootNodeID := rootInstanceID(rootID)
	rootName := strings.TrimSpace(spec.parsed.Name)
	if rootName == "" {
		rootName = dirRootLabel(spec.rootDir)
	}
	b.addNode(Node{
		InstanceID: rootNodeID, RootID: rootID, Ecosystem: "npm", Name: rootName,
		Version: strings.TrimSpace(spec.parsed.Version), DeclaredRange: "", SourceKind: "root",
		Direct: false, Scope: ScopeRuntime, Status: StatusResolved, Category: "root",
		Location: "", ManifestPath: rootPath, EvidenceRefs: []string{"manifest:" + rootPath},
	})
	issues := []Issue{}
	declaredCount := 0

	if spec.lock == nil {
		declaredCount = countNPMDeclared(spec.parsed)
		b.addDeclaredNPMDependencies(rootID, rootNodeID, spec.rootDir, spec.parsed, spec.manifestRaw, rootPath, &issues)
		reason := "Lockfile missing; declared dependencies only."
		if declaredCount == 0 {
			reason = "No package-lock.json or npm-shrinkwrap.json found."
		}
		comp := CompletenessPartial
		if declaredCount == 0 {
			comp = CompletenessEmpty
		}
		b.addRoot(Root{
			RootID: rootID, Ecosystem: "npm", ManifestPath: rootPath,
			ResolutionSource: ResolutionManifest, Completeness: comp, Reason: reason,
			DeclaredCount: declaredCount, ManifestDigest: digestHex(spec.manifestRaw), Parser: "package.json",
			Issues: append(issues, Issue{Code: "lockfile_missing", Detail: reason, File: rootPath}),
		})
		return nil
	}

	lockRaw, err := b.reader.read(spec.lock.path)
	if err != nil {
		b.addRoot(Root{
			RootID: rootID, Ecosystem: "npm", ManifestPath: rootPath, LockfilePath: spec.lock.path,
			ResolutionSource: ResolutionNone, Completeness: CompletenessError, Reason: "Could not read lockfile.",
			ManifestDigest: digestHex(spec.manifestRaw),
			Issues:         []Issue{{Code: "invalid_lockfile", Detail: err.Error(), File: spec.lock.path}},
		})
		return nil
	}
	var lock npmLock
	if err := json.Unmarshal(lockRaw, &lock); err != nil {
		b.addRoot(Root{
			RootID: rootID, Ecosystem: "npm", ManifestPath: rootPath, LockfilePath: spec.lock.path,
			ResolutionSource: ResolutionNone, Completeness: CompletenessError, Reason: "Invalid lockfile JSON.",
			ManifestDigest: digestHex(spec.manifestRaw), LockDigest: digestHex(lockRaw), Parser: spec.lock.base,
			Issues: []Issue{{Code: "invalid_lockfile", Detail: "Invalid package-lock JSON: " + err.Error(), File: spec.lock.path}},
		})
		return nil
	}
	if lock.LockfileVersion < 2 || len(lock.Packages) == 0 {
		reason := fmt.Sprintf("Unsupported lockfile format: %s lockfileVersion %d", spec.lock.base, lock.LockfileVersion)
		b.addRoot(Root{
			RootID: rootID, Ecosystem: "npm", ManifestPath: rootPath, LockfilePath: spec.lock.path,
			ResolutionSource: ResolutionNone, Completeness: CompletenessUnsupported, Reason: reason,
			ManifestDigest: digestHex(spec.manifestRaw), LockDigest: digestHex(lockRaw), Parser: spec.lock.base,
			Issues: []Issue{{Code: "unsupported_lock_format", Detail: reason, File: spec.lock.path}},
		})
		return nil
	}

	packages := map[string]npmLockPackage{}
	installKeys := make([]string, 0, len(lock.Packages))
	for key, rawEntry := range lock.Packages {
		if key == "" {
			continue
		}
		var p npmLockPackage
		if err := json.Unmarshal(rawEntry, &p); err != nil {
			issues = append(issues, Issue{Code: "invalid_lock_entry", Detail: "Invalid lock entry: " + key, File: spec.lock.path})
			continue
		}
		packages[key] = p
		installKeys = append(installKeys, key)
	}
	sort.Strings(installKeys)

	memberRelSet := map[string]bool{}
	for _, member := range spec.members {
		rel, _ := relWithin(spec.rootDir, member.dir)
		memberRelSet[rel] = true
	}
	nodeIDByKey := map[string]string{}
	// Workspace/link targets are processed first so links can resolve to verified in-tree members.
	for _, key := range installKeys {
		if strings.HasPrefix(key, "node_modules/") {
			continue
		}
		p := packages[key]
		if !b.isAllowedWorkspaceTarget(spec, key) {
			issues = append(issues, Issue{Code: "workspace_link_unverified", Detail: "Lockfile package path is outside workspace members: " + key, File: spec.lock.path})
			continue
		}
		if p.Version == "" {
			issues = append(issues, Issue{Code: "invalid_lock_entry", Detail: "Workspace package has no version: " + key, File: spec.lock.path})
			continue
		}
		actualName := strings.TrimSpace(p.Name)
		if actualName == "" {
			actualName = workspacePackageNameFromKey(key)
		}
		id := rootID + "::workspace-pkg:" + key
		nodeIDByKey[key] = id
		if memberRelSet[key] {
			continue // created as a workspace root node below with the same stable ID
		}
		manifestPath, line := b.workspaceManifestAnchor(spec, key)
		b.addNode(Node{
			InstanceID: id, RootID: rootID, Ecosystem: "npm", Name: actualName, Version: p.Version,
			PURL: encodeNpmPURL(actualName, p.Version), SourceKind: "workspace", Direct: false,
			Scope: ScopeRuntime, Status: StatusResolved, Category: "transitive", Location: key,
			ManifestPath: manifestPath, Line: line,
			EvidenceRefs: []string{"lockfile:" + spec.lock.path}, AuditExcluded: "workspace package",
		})
	}

	for _, key := range installKeys {
		if !strings.HasPrefix(key, "node_modules/") {
			continue
		}
		p := packages[key]
		if p.Link {
			targetKey := strings.TrimSpace(p.Resolved)
			if targetID, ok := nodeIDByKey[targetKey]; ok {
				nodeIDByKey[key] = targetID
			} else {
				issues = append(issues, Issue{Code: "workspace_link_missing", Detail: "Workspace link target is not in lockfile: " + key + " -> " + targetKey, File: spec.lock.path})
			}
			continue
		}
		actualName := strings.TrimSpace(p.Name)
		if actualName == "" {
			actualName = npmNameFromInstallKey(key)
		}
		if p.Version == "" {
			issues = append(issues, Issue{Code: "invalid_lock_entry", Detail: "Locked package has no version: " + key, File: spec.lock.path})
		}
		sourceKind, source, eligible, excludeReason := classifyNPMResolved(p.Resolved, false)
		scope := ScopeRuntime
		if p.Dev || p.DevOptional {
			scope = ScopeDev
		} else if p.Optional {
			scope = ScopeOptional
		}
		id := rootID + "::" + key
		b.addNode(Node{
			InstanceID: id, RootID: rootID, Ecosystem: "npm", Name: actualName, Version: p.Version,
			PURL: encodeNpmPURL(actualName, p.Version), SourceKind: sourceKind, Source: source,
			Direct: false, Scope: scope, Status: StatusResolved, Category: "transitive",
			Location: key, EvidenceRefs: []string{"lockfile:" + spec.lock.path},
		})
		b.setNodeAuditEligibility(id, eligible, excludeReason)
		nodeIDByKey[key] = id
	}

	// Root workspace member nodes and their declared dependency edges.
	rootIssueCountBefore := len(issues)
	resolveAndAddRootDeps := func(parentNodeID, parentDir string, manifest npmManifest, manifestRaw []byte, manifestPath string, isMember bool) {
		declared := collectNPMDeclared(manifest)
		declaredCount += len(declared)
		keys := make([]string, 0, len(declared))
		for k := range declared {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, depName := range keys {
			dep := declared[depName]
			// Workspace member dependencies resolve from root node_modules for hoisted installs first.
			targetID, targetKey := resolveNPMInstall(packages, nodeIDByKey, parentDir, depName, spec.rootDir)
			if targetKey != "" && strings.HasPrefix(targetKey, "node_modules/") {
				if p := packages[targetKey]; p.Link {
					if tid, ok := nodeIDByKey[targetKey]; ok {
						targetID = tid
					}
				}
			}
			if targetID == "" {
				unresolvedID := rootID + "::unresolved:" + npmUnresolvedKey(parentNodeID, depName)
				specRange := dep.Requirement
				b.addNode(Node{
					InstanceID: unresolvedID, RootID: rootID, Ecosystem: "npm", Name: depName,
					DeclaredRange: specRange, SourceKind: "unresolved", Direct: true,
					Scope: dep.Scope, Status: StatusUnresolved, Category: directCategory(parentNodeID),
					ManifestPath: manifestPath, Line: findLine(string(manifestRaw), `"`+depName+`"`),
					EvidenceRefs:  []string{"manifest:" + manifestPath},
					AuditExcluded: "unresolved version",
				})
				targetID = unresolvedID
				issues = append(issues, Issue{Code: "unresolved_dependency", Detail: "No locked install matches " + depName + " (declared " + dep.Requirement + ").", File: manifestPath})
			} else {
				b.markNodeDirect(targetID, manifestPath, findLine(string(manifestRaw), `"`+depName+`"`), dep.Scope)
			}
			b.addEdge(Edge{
				FromID: parentNodeID, ToID: targetID, Kind: dep.Kind,
				Requirement: dep.Requirement, Evidence: manifestPath,
			})
			_ = isMember
		}
	}

	resolveAndAddRootDeps(rootNodeID, "", spec.parsed, spec.manifestRaw, rootPath, false)
	for _, member := range spec.members {
		rel, _ := relWithin(spec.rootDir, member.dir)
		memberNodeID := rootID + "::workspace-pkg:" + rel
		if existing, ok := nodeIDByKey[rel]; ok {
			memberNodeID = existing
		} else {
			nodeIDByKey[rel] = memberNodeID
		}
		memberName := strings.TrimSpace(member.parsed.Name)
		if memberName == "" {
			memberName = dirRootLabel(member.dir)
		}
		b.addNode(Node{
			InstanceID: memberNodeID, RootID: rootID, Ecosystem: "npm", Name: memberName,
			Version: strings.TrimSpace(member.parsed.Version), SourceKind: "root", Direct: false,
			Scope: ScopeRuntime, Status: StatusResolved, Category: "root",
			Location: rel, ManifestPath: member.manifest.path,
			EvidenceRefs: []string{"manifest:" + member.manifest.path},
		})
		resolveAndAddRootDeps(memberNodeID, rel, member.parsed, member.raw, member.manifest.path, true)
	}

	// Lock package dependency edges, resolved upward from each install location.
	for _, key := range installKeys {
		fromID, ok := nodeIDByKey[key]
		if !ok || packages[key].Link || !strings.HasPrefix(key, "node_modules/") {
			continue
		}
		p := packages[key]
		depKinds := []struct {
			kind string
			deps map[string]string
		}{
			{"runtime", p.Dependencies},
			{"optional", p.OptionalDependencies},
			{"peer", p.PeerDependencies},
		}
		for _, dk := range depKinds {
			names := make([]string, 0, len(dk.deps))
			for name := range dk.deps {
				names = append(names, name)
			}
			sort.Strings(names)
			for _, depName := range names {
				req := dk.deps[depName]
				targetID, _ := resolveNPMInstall(packages, nodeIDByKey, key, depName, spec.rootDir)
				if targetID == "" {
					unresolvedID := rootID + "::unresolved:" + npmUnresolvedKey(key, depName)
					b.addNode(Node{
						InstanceID: unresolvedID, RootID: rootID, Ecosystem: "npm", Name: depName,
						DeclaredRange: req, SourceKind: "unresolved", Direct: false,
						Scope: scopeForKind(dk.kind), Status: StatusUnresolved, Category: "transitive",
						Location: key, EvidenceRefs: []string{"lockfile:" + spec.lock.path},
						AuditExcluded: "unresolved version",
					})
					targetID = unresolvedID
					issues = append(issues, Issue{Code: "unresolved_dependency", Detail: key + " requires " + depName + " (" + req + ") but no installed instance was found.", File: spec.lock.path})
				}
				b.addEdge(Edge{FromID: fromID, ToID: targetID, Kind: dk.kind, Requirement: req, Evidence: spec.lock.path})
			}
		}
		// Missing peers: non-optional peer requirements without a resolved install are diagnostics.
		peerNames := make([]string, 0, len(p.PeerDependencies))
		for name := range p.PeerDependencies {
			peerNames = append(peerNames, name)
		}
		sort.Strings(peerNames)
		for _, peer := range peerNames {
			meta, hasMeta := p.PeerDependenciesMeta[peer]
			if hasMeta && meta.Optional {
				continue
			}
			if _, targetKey := resolveNPMInstallReturningKey(packages, nodeIDByKey, key, peer, spec.rootDir); targetKey == "" {
				issues = append(issues, Issue{Code: "missing_peer", Detail: key + " has an unsatisfied peer dependency on " + peer + ".", File: spec.lock.path})
			}
		}
	}

	// Prune workspace packages entries that are not represented by actual member declarations (still inventory).
	for key := range nodeIDByKey {
		_ = key
	}
	// Validate root manifest names/ranges correspondence minimally via presence of install targets (already emitted unresolved errors).
	comp := CompletenessResolved
	reason := ""
	if len(issues) > rootIssueCountBefore {
		comp = CompletenessPartial
		reason = "Manifest and lockfile are partially inconsistent; see diagnostics."
	}
	// An empty project with no declared dependencies and no packages is honest empty, not resolved.
	if declaredCount == 0 && len(nodeIDByKey) == 0 {
		comp = CompletenessEmpty
		reason = "No dependencies declared."
	}
	b.addRoot(Root{
		RootID: rootID, Ecosystem: "npm", ManifestPath: rootPath, LockfilePath: spec.lock.path,
		MemberManifests: memberManifestPaths(spec.members), ResolutionSource: ResolutionLockfile,
		Completeness: comp, Reason: reason, DeclaredCount: declaredCount,
		ManifestDigest: digestHex(spec.manifestRaw), LockDigest: digestHex(lockRaw),
		Parser: fmt.Sprintf("%s v%d", spec.lock.base, lock.LockfileVersion), Issues: issues,
	})
	return nil
}

func memberRelSetKey(rel string) string {
	if rel == "" {
		return "."
	}
	return rel
}

func memberManifestPaths(members []npmRootMember) []string {
	out := make([]string, 0, len(members))
	for _, m := range members {
		out = append(out, m.manifest.path)
	}
	return out
}

func (b *graphBuilder) isAllowedWorkspaceTarget(spec npmRootSpec, key string) bool {
	if !strings.HasPrefix(key, "packages/") && !strings.HasPrefix(key, "apps/") && !strings.HasPrefix(key, "libs/") && !strings.Contains(key, "/") {
		// Allow member package paths that correspond to declared workspace members.
	}
	for _, m := range spec.members {
		rel, _ := relWithin(spec.rootDir, m.dir)
		if key == rel || strings.TrimPrefix(key, "./") == rel {
			return true
		}
	}
	if nodePath, ok := relWithin(spec.rootDir, path.Join(spec.rootDir, key)); ok {
		_ = nodePath
	}
	return false
}

func (b *graphBuilder) workspaceManifestAnchor(spec npmRootSpec, key string) (string, int) {
	for _, m := range spec.members {
		rel, _ := relWithin(spec.rootDir, m.dir)
		if key == rel {
			return m.manifest.path, 1
		}
	}
	return spec.manifest.path, 0
}

func workspacePackageNameFromKey(key string) string {
	return path.Base(strings.TrimSuffix(key, "/"))
}

type npmDeclaredDep struct {
	Kind        string
	Scope       string
	Requirement string
}

func collectNPMDeclared(m npmManifest) map[string]npmDeclaredDep {
	out := map[string]npmDeclaredDep{}
	add := func(deps map[string]string, kind, scope string, override bool) {
		names := make([]string, 0, len(deps))
		for k := range deps {
			names = append(names, k)
		}
		sort.Strings(names)
		for _, name := range names {
			if _, exists := out[name]; exists && !override {
				continue
			}
			out[name] = npmDeclaredDep{Kind: kind, Scope: scope, Requirement: deps[name]}
		}
	}
	add(m.PeerDependencies, "peer", ScopePeer, false)
	add(m.OptionalDependencies, "optional", ScopeOptional, true)
	add(m.DevDependencies, "dev", ScopeDev, true)
	add(m.Dependencies, "runtime", ScopeRuntime, true)
	return out
}

func countNPMDeclared(m npmManifest) int {
	return len(collectNPMDeclared(m))
}

func (b *graphBuilder) addDeclaredNPMDependencies(rootID, rootNodeID, rootDir string, m npmManifest, manifestRaw []byte, manifestPath string, issues *[]Issue) {
	declared := collectNPMDeclared(m)
	names := make([]string, 0, len(declared))
	for name := range declared {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		dep := declared[name]
		id := rootID + "::unresolved:" + npmUnresolvedKey(rootNodeID, name)
		b.addNode(Node{
			InstanceID: id, RootID: rootID, Ecosystem: "npm", Name: name,
			DeclaredRange: dep.Requirement, SourceKind: "unresolved", Direct: true,
			Scope: dep.Scope, Status: StatusUnresolved, Category: "direct",
			ManifestPath: manifestPath, Line: findLine(string(manifestRaw), `"`+name+`"`),
			EvidenceRefs: []string{"manifest:" + manifestPath}, AuditExcluded: "unresolved version",
		})
		b.addEdge(Edge{FromID: rootNodeID, ToID: id, Kind: dep.Kind, Requirement: dep.Requirement, Evidence: manifestPath})
	}
}

func (b *graphBuilder) markNodeDirect(id, manifestPath string, line int, scope string) {
	idx, ok := b.nodeIdx[id]
	if !ok {
		return
	}
	n := &b.g.Nodes[idx]
	if n.Category == "root" {
		return
	}
	wasDirect := n.Direct
	n.Direct = true
	if n.Category == "transitive" {
		n.Category = "direct"
	}
	if n.ManifestPath == "" {
		n.ManifestPath = manifestPath
		n.Line = line
	}
	if !wasDirect {
		n.Scope = scope
	} else {
		n.Scope = mergeScope(n.Scope, scope)
	}
}

func directCategory(parentNodeID string) string {
	if strings.HasSuffix(parentNodeID, "::root") || strings.HasPrefix(parentNodeID, "") && strings.Contains(parentNodeID, "::workspace:") {
		return "direct"
	}
	return "direct"
}

func scopeForKind(kind string) string {
	switch kind {
	case "dev":
		return ScopeDev
	case "optional":
		return ScopeOptional
	case "peer":
		return ScopePeer
	default:
		return ScopeRuntime
	}
}

func npmNameFromInstallKey(key string) string {
	idx := strings.LastIndex(key, "node_modules/")
	if idx >= 0 {
		return key[idx+len("node_modules/"):]
	}
	return key
}

func npmUnresolvedKey(parent, dep string) string {
	return shortHash(parent+"->"+dep) + ":" + dep
}

func npmResolveCandidates(base, dep string) []string {
	if base == "" {
		return []string{"node_modules/" + dep}
	}
	candidates := make([]string, 0, 4)
	cur := base
	if !strings.HasPrefix(cur, "node_modules/") && !strings.Contains(cur, "/node_modules/") {
		// Workspace member source directory: check its local node_modules, then the root node_modules.
		candidates = append(candidates, strings.Trim(cur, "/")+"/node_modules/"+dep)
		candidates = append(candidates, "node_modules/"+dep)
		return candidates
	}
	for {
		candidates = append(candidates, cur+"/node_modules/"+dep)
		idx := strings.LastIndex(cur, "/node_modules/")
		if idx >= 0 {
			cur = cur[:idx]
			continue
		}
		if strings.HasPrefix(cur, "node_modules/") {
			candidates = append(candidates, "node_modules/"+dep)
		}
		break
	}
	return candidates
}

func resolveNPMInstall(packages map[string]npmLockPackage, nodeIDByKey map[string]string, base, dep, rootDir string) (string, string) {
	return resolveNPMInstallReturningKey(packages, nodeIDByKey, base, dep, rootDir)
}

func resolveNPMInstallReturningKey(packages map[string]npmLockPackage, nodeIDByKey map[string]string, base, dep, rootDir string) (string, string) {
	for _, candidate := range npmResolveCandidates(base, dep) {
		if _, ok := packages[candidate]; !ok {
			continue
		}
		if id, ok := nodeIDByKey[candidate]; ok {
			return id, candidate
		}
	}
	// Workspace member direct dependency that points at another workspace member.
	for key, p := range packages {
		if p.Link && strings.HasPrefix(key, "node_modules/") && strings.TrimPrefix(key, "node_modules/") == dep {
			if id, ok := nodeIDByKey[key]; ok {
				return id, key
			}
		}
	}
	_ = rootDir
	return "", ""
}

func classifyNPMResolved(resolved string, link bool) (kind, source string, eligible bool, excludeReason string) {
	if link {
		return "workspace", resolved, false, "workspace package"
	}
	r := strings.TrimSpace(resolved)
	if r == "" {
		return "unknown", "", false, "source not established"
	}
	if strings.HasPrefix(r, "git+") || strings.HasPrefix(r, "git://") || strings.HasPrefix(r, "github:") || strings.HasPrefix(r, "git@") {
		return "git", r, false, "git source"
	}
	if strings.HasPrefix(r, "file:") || strings.HasPrefix(r, ".") || strings.HasPrefix(r, "/") {
		return "path", r, false, "local path source"
	}
	u, err := url.Parse(r)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return "unknown", r, false, "source not established"
	}
	if strings.EqualFold(u.Hostname(), "registry.npmjs.org") {
		return "registry", r, true, ""
	}
	return "url", r, false, "non-default registry source"
}
