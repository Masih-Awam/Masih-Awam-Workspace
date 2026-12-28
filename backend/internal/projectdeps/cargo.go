package projectdeps

import (
	"sort"
	"strings"

	"github.com/BurntSushi/toml"
)

type cargoDepSpec struct {
	Name       string
	VersionReq string
	Path       string
	Git        string
	Workspace  bool
	Optional   bool
	Kind       string
	Scope      string
	Conditions string
	Features   []string
}

type cargoManifest struct {
	Dir       string
	Path      string
	Raw       []byte
	Digest    string
	IsPackage bool
	Name      string
	Version   string
	Members   []string
	WSDepends map[string]cargoDepSpec
	Deps      map[string]cargoDepSpec
	Issues    []Issue
}

func parseCargoManifest(dir, relPath string, raw []byte, digest string) (cargoManifest, error) {
	m := cargoManifest{Dir: dir, Path: relPath, Raw: raw, Digest: digest, WSDepends: map[string]cargoDepSpec{}, Deps: map[string]cargoDepSpec{}}
	var doc map[string]any
	if _, err := toml.Decode(string(raw), &doc); err != nil {
		return m, err
	}
	if pkg, ok := asMap(doc["package"]); ok {
		m.IsPackage = true
		m.Name = asString(pkg["name"])
		m.Version = asString(pkg["version"])
	}
	if ws, ok := asMap(doc["workspace"]); ok {
		m.Members = asStringSlice(ws["members"])
		if depsMap, ok := asMap(ws["dependencies"]); ok {
			for name, val := range depsMap {
				spec, ok := parseCargoDepValue(name, val, ScopeRuntime, "runtime")
				if ok {
					m.WSDepends[name] = spec
				}
			}
		}
	}
	collect := func(tbl map[string]any, kind, scope, cond string) {
		addDepMap := func(rawDeps any) {
			deps, ok := asMap(rawDeps)
			if !ok {
				return
			}
			names := make([]string, 0, len(deps))
			for n := range deps {
				names = append(names, n)
			}
			sort.Strings(names)
			for _, name := range names {
				spec, ok := parseCargoDepValue(name, deps[name], scope, kind)
				if !ok {
					continue
				}
				if cond != "" {
					spec.Conditions = cond
				}
				if existing, exists := m.Deps[name]; exists && existing.Kind == "runtime" && spec.Kind != "runtime" {
					_ = existing
				}
				m.Deps[name] = spec
			}
		}
		addDepMap(tbl["dependencies"])
		addDepMap(tbl["dev-dependencies"])
		addDepMap(tbl["build-dependencies"])
	}
	collect(doc, "runtime", ScopeRuntime, "")
	if deps, ok := asMap(doc["dependencies"]); ok {
		for name, val := range deps {
			spec, ok := parseCargoDepValue(name, val, ScopeRuntime, "runtime")
			if ok {
				m.Deps[name] = spec
			}
		}
	}
	if deps, ok := asMap(doc["dev-dependencies"]); ok {
		for name, val := range deps {
			spec, ok := parseCargoDepValue(name, val, ScopeDev, "dev")
			if ok {
				m.Deps[name] = spec
			}
		}
	}
	if deps, ok := asMap(doc["build-dependencies"]); ok {
		for name, val := range deps {
			spec, ok := parseCargoDepValue(name, val, ScopeBuild, "build")
			if ok {
				m.Deps[name] = spec
			}
		}
	}
	if targets, ok := asMap(doc["target"]); ok {
		tKeys := sortedKeys(targets)
		for _, tKey := range tKeys {
			tbl, ok := asMap(targets[tKey])
			if !ok {
				continue
			}
			for _, pair := range []struct {
				key   string
				kind  string
				scope string
			}{{"dependencies", "runtime", ScopeRuntime}, {"dev-dependencies", "dev", ScopeDev}, {"build-dependencies", "build", ScopeBuild}} {
				deps, ok := asMap(tbl[pair.key])
				if !ok {
					continue
				}
				for _, name := range sortedKeys(deps) {
					spec, ok := parseCargoDepValue(name, deps[name], pair.scope, pair.kind)
					if !ok {
						continue
					}
					spec.Conditions = "target " + tKey
					if _, exists := m.Deps[name]; !exists {
						m.Deps[name] = spec
					}
				}
			}
		}
	}
	return m, nil
}

func parseCargoDepValue(key string, raw any, scope, kind string) (cargoDepSpec, bool) {
	spec := cargoDepSpec{Name: key, Kind: kind, Scope: scope}
	if s, ok := raw.(string); ok {
		spec.VersionReq = strings.TrimSpace(s)
		return spec, true
	}
	tbl, ok := asMap(raw)
	if !ok {
		return spec, false
	}
	spec.VersionReq = asString(tbl["version"])
	spec.Path = asString(tbl["path"])
	spec.Git = asString(tbl["git"])
	spec.Workspace = asBool(tbl["workspace"])
	spec.Optional = asBool(tbl["optional"])
	if pkg := asString(tbl["package"]); pkg != "" {
		spec.Name = pkg
	}
	spec.Features = asStringSlice(tbl["features"])
	if spec.Optional || kind == "optional" {
		spec.Kind = "optional"
		spec.Scope = ScopeOptional
	}
	if spec.Path != "" {
		spec.Conditions = joinConditions(spec.Conditions, "path "+spec.Path)
	}
	if spec.Git != "" {
		spec.Conditions = joinConditions(spec.Conditions, "git "+spec.Git)
	}
	return spec, true
}

func joinConditions(a, b string) string {
	if a == "" {
		return b
	}
	if b == "" {
		return a
	}
	return a + "; " + b
}

type cargoLockPackage struct {
	Name         string
	Version      string
	Source       string
	Checksum     string
	Dependencies []string
}

type cargoLock struct {
	Version  int
	Packages []cargoLockPackage `toml:"package"`
}

func parseCargoLock(raw []byte) (cargoLock, error) {
	var l cargoLock
	if _, err := toml.Decode(string(raw), &l); err != nil {
		return l, err
	}
	for i, p := range l.Packages {
		l.Packages[i].Name = strings.TrimSpace(p.Name)
		l.Packages[i].Version = strings.TrimSpace(p.Version)
		l.Packages[i].Source = strings.TrimSpace(p.Source)
	}
	return l, nil
}

type cargoRootSpec struct {
	rootDir  string
	manifest cargoManifest
	lock     *discoveredFile
	members  []cargoManifest
}

func (b *graphBuilder) buildCargoRoots(d *discovery) error {
	dirs := make([]string, 0, len(d.cargoTomls))
	for dir := range d.cargoTomls {
		dirs = append(dirs, dir)
	}
	sort.Strings(dirs)
	manifests := map[string]cargoManifest{}
	rawByDir := map[string][]byte{}
	for _, dir := range dirs {
		df := d.cargoTomls[dir]
		raw, err := b.reader.read(df.path)
		if err != nil {
			b.addRoot(Root{
				RootID: rootIDFor("cargo", dir), Ecosystem: "cargo", ManifestPath: df.path,
				ResolutionSource: ResolutionNone, Completeness: CompletenessError, Reason: "Could not read Cargo.toml.",
				Parser: "Cargo.toml", Issues: []Issue{{Code: "invalid_manifest", Detail: err.Error(), File: df.path}},
			})
			continue
		}
		rawByDir[dir] = raw
		m, err := parseCargoManifest(dir, df.path, raw, digestHex(raw))
		if err != nil {
			b.addRoot(Root{
				RootID: rootIDFor("cargo", dir), Ecosystem: "cargo", ManifestPath: df.path,
				ResolutionSource: ResolutionNone, Completeness: CompletenessError, Reason: "Invalid Cargo.toml.",
				ManifestDigest: digestHex(raw), Parser: "Cargo.toml",
				Issues: []Issue{{Code: "invalid_manifest", Detail: "Invalid Cargo.toml: " + err.Error(), File: df.path}},
			})
			continue
		}
		manifests[dir] = m
	}

	consumed := map[string]bool{}
	specs := make([]cargoRootSpec, 0)
	for _, dir := range dirs {
		m, ok := manifests[dir]
		if !ok {
			continue
		}
		lockFile, hasLock := d.cargoLocks[dir]
		if len(m.Members) == 0 && !hasLock {
			continue // standalone without lock handled below
		}
		spec := cargoRootSpec{rootDir: dir, manifest: m}
		if hasLock {
			lf := lockFile
			spec.lock = &lf
		}
		for _, pattern := range m.Members {
			for _, memberDir := range dirs {
				if memberDir == dir || consumed[memberDir] {
					continue
				}
				mm, ok := manifests[memberDir]
				if !ok || !mm.IsPackage {
					continue
				}
				if _, ownLock := d.cargoLocks[memberDir]; ownLock && hasLock {
					continue
				}
				rel, descendant := relWithin(dir, memberDir)
				if !descendant {
					continue
				}
				matched, supported := matchWorkspacePattern(pattern, rel)
				if !supported {
					m.Issues = append(m.Issues, Issue{Code: "unsupported_workspace_glob", Detail: "Unsupported workspace member pattern: " + pattern, File: m.Path})
					continue
				}
				if matched {
					spec.members = append(spec.members, mm)
					consumed[memberDir] = true
				}
			}
		}
		// A virtual workspace root is still a root if it contains members.
		if m.IsPackage || len(m.Members) > 0 || hasLock {
			consumed[dir] = true
			specs = append(specs, spec)
		}
	}
	for _, dir := range dirs {
		if consumed[dir] {
			continue
		}
		m, ok := manifests[dir]
		if !ok {
			continue
		}
		spec := cargoRootSpec{rootDir: dir, manifest: m}
		if lf, has := d.cargoLocks[dir]; has {
			f := lf
			spec.lock = &f
		}
		specs = append(specs, spec)
	}
	for _, spec := range specs {
		if err := b.buildCargoSpec(spec); err != nil {
			return err
		}
	}
	return nil
}

type cargoInstance struct {
	Key      string
	NodeID   string
	Name     string
	Version  string
	Source   string
	Checksum string
}

func cargoIdentityKey(name, version, source string) string {
	return name + "@" + version + "|" + source
}

func cargoNodeID(rootID, key string) string {
	return rootID + "::crate:" + key
}

func (b *graphBuilder) buildCargoSpec(spec cargoRootSpec) error {
	rootID := rootIDFor("cargo", spec.rootDir)
	m := spec.manifest
	issues := append([]Issue{}, m.Issues...)
	declaredCount := 0
	completeness := CompletenessResolved
	reason := ""
	resolutionSource := ResolutionLockfile
	if spec.lock == nil {
		resolutionSource = ResolutionManifest
	}

	var lock cargoLock
	var lockRaw []byte
	haveLock := false
	if spec.lock != nil {
		raw, err := b.reader.read(spec.lock.path)
		if err != nil {
			issues = append(issues, Issue{Code: "invalid_lockfile", Detail: err.Error(), File: spec.lock.path})
			completeness = CompletenessError
			reason = "Could not read Cargo.lock."
		} else {
			lockRaw = raw
			parsed, pErr := parseCargoLock(raw)
			if pErr != nil {
				issues = append(issues, Issue{Code: "invalid_lockfile", Detail: "Invalid Cargo.lock: " + pErr.Error(), File: spec.lock.path})
				completeness = CompletenessError
				reason = "Invalid Cargo.lock."
			} else {
				lock = parsed
				haveLock = true
			}
		}
	} else {
		completeness = CompletenessPartial
		reason = "Lockfile missing; declared dependencies only."
	}
	if !haveLock && spec.lock != nil && completeness == CompletenessError {
		b.addRoot(Root{
			RootID: rootID, Ecosystem: "cargo", ManifestPath: m.Path, LockfilePath: spec.lock.path,
			ResolutionSource: ResolutionNone, Completeness: completeness, Reason: reason,
			ManifestDigest: m.Digest, Parser: "Cargo.toml", Issues: issues,
		})
		return nil
	}

	// Resolve inherited workspace dependencies for members and the root package.
	resolveInherited := func(manifest cargoManifest) map[string]cargoDepSpec {
		out := map[string]cargoDepSpec{}
		for name, dep := range manifest.Deps {
			if dep.Workspace {
				if wsDep, ok := m.WSDepends[name]; ok {
					if dep.Name != name && dep.Name != "" {
						wsDep.Name = dep.Name
					}
					if !dep.Optional && dep.Kind == "runtime" && wsDep.Optional {
						// inherit optional only if not overridden
						wsDep.Optional = true
						wsDep.Kind = "optional"
						wsDep.Scope = ScopeOptional
					}
					if dep.Conditions != "" {
						wsDep.Conditions = joinConditions(dep.Conditions, wsDep.Conditions)
					}
					out[name] = wsDep
					continue
				}
				issues = append(issues, Issue{Code: "missing_workspace_dependency", Detail: "Dependency " + name + " uses workspace = true but is not declared in workspace.dependencies.", File: manifest.Path})
			}
			out[name] = dep
		}
		return out
	}

	// Create lock crate instances and root package nodes.
	rootNodes := map[string]string{} // manifest path -> node id
	lockByKey := map[string]*cargoInstance{}
	lockByName := map[string][]*cargoInstance{}
	rootPackageKeys := map[string]bool{}

	createRootNode := func(manifest cargoManifest, rel string, isVirtual bool) string {
		if isVirtual {
			return ""
		}
		id := rootInstanceID(rootID)
		if manifest.Dir != spec.rootDir {
			id = rootID + "::workspace-pkg:" + memberRelKey(rel)
		}
		name := manifest.Name
		if name == "" {
			name = dirRootLabel(manifest.Dir)
		}
		b.addNode(Node{
			InstanceID: id, RootID: rootID, Ecosystem: "cargo", Name: name, Version: manifest.Version,
			SourceKind: "root", Direct: false, Scope: ScopeRuntime, Status: StatusResolved, Category: "root",
			Location: rel, ManifestPath: manifest.Path, EvidenceRefs: []string{"manifest:" + manifest.Path},
		})
		rootNodes[manifest.Path] = id
		if haveLock {
			key := cargoIdentityKey(manifest.Name, manifest.Version, "")
			rootPackageKeys[key] = true
		}
		return id
	}

	rootManifestRel, _ := relWithin(spec.rootDir, spec.rootDir)
	createRootNode(m, rootManifestRel, !m.IsPackage)
	memberRels := map[string]string{}
	for _, member := range spec.members {
		rel, _ := relWithin(spec.rootDir, member.Dir)
		memberRels[member.Dir] = rel
		createRootNode(member, rel, false)
	}

	if haveLock {
		for _, lp := range lock.Packages {
			key := cargoIdentityKey(lp.Name, lp.Version, lp.Source)
			if lp.Source == "" && rootPackageKeys[key] {
				// map to the root package node with matching name/version
				for mfPath, nid := range rootNodes {
					_ = mfPath
					if n, ok := b.node(nid); ok && n.Name == lp.Name && n.Version == lp.Version {
						inst := &cargoInstance{Key: key, NodeID: nid, Name: lp.Name, Version: lp.Version, Source: lp.Source, Checksum: lp.Checksum}
						lockByKey[key] = inst
						lockByName[lp.Name] = append(lockByName[lp.Name], inst)
						break
					}
				}
				continue
			}
			sourceKind, source, eligible, excludeReason := classifyCargoSource(lp.Source)
			purl := encodeCargoPURL(lp.Name, lp.Version)
			id := cargoNodeID(rootID, key)
			inst := &cargoInstance{Key: key, NodeID: id, Name: lp.Name, Version: lp.Version, Source: lp.Source, Checksum: lp.Checksum}
			// Evidence might provide richer selected graph; base node still lock inventory.
			b.addNode(Node{
				InstanceID: id, RootID: rootID, Ecosystem: "cargo", Name: lp.Name, Version: lp.Version,
				PURL: purl, SourceKind: sourceKind, Source: source, Direct: false, Scope: ScopeUnknown,
				Status: StatusResolved, Category: "transitive", Location: lp.Source,
				EvidenceRefs: []string{"lockfile:" + spec.lock.path},
			})
			b.setNodeAuditEligibility(id, eligible, excludeReason)
			lockByKey[key] = inst
			lockByName[lp.Name] = append(lockByName[lp.Name], inst)
		}
	}

	// Root/member manifest declared dependency edges.
	addManifestEdges := func(manifest cargoManifest, nodeID string) {
		deps := resolveInherited(manifest)
		names := make([]string, 0, len(deps))
		for name := range deps {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, alias := range names {
			dep := deps[alias]
			declaredCount++
			req := dep.VersionReq
			if req == "" && dep.Path != "" {
				req = "path:" + dep.Path
			}
			if req == "" && dep.Git != "" {
				req = "git:" + dep.Git
			}
			if req == "" && dep.Workspace {
				req = "workspace"
			}
			var targetID string
			if haveLock {
				targetID = resolveCargoLockTarget(rootID, lockByName, dep, manifest, &issues, b, spec.lock.path)
			}
			if targetID == "" {
				// Declared-only unresolved/declared node.
				key := "unresolved:" + dep.Name + "@" + req + ":" + shortHash(alias)
				id := rootID + "::crate:" + key
				b.addNode(Node{
					InstanceID: id, RootID: rootID, Ecosystem: "cargo", Name: dep.Name,
					DeclaredRange: req, SourceKind: sourceKindForCargoDep(dep), Source: dep.Path + dep.Git,
					Direct: true, Scope: dep.Scope, Status: StatusUnresolved, Category: "direct",
					ManifestPath: manifest.Path, Line: findLine(string(manifest.Raw), alias),
					EvidenceRefs:  []string{"manifest:" + manifest.Path},
					AuditExcluded: "unresolved version",
				})
				targetID = id
				if haveLock && dep.Path == "" && dep.Git == "" {
					// Resolution match failure was already diagnosed by resolveCargoLockTarget.
				}
			} else {
				b.markNodeDirect(targetID, manifest.Path, findLine(string(manifest.Raw), alias), dep.Scope)
			}
			b.addEdge(Edge{
				FromID: nodeID, ToID: targetID, Kind: dep.Kind, Requirement: req,
				Conditions: dep.Conditions, Evidence: manifest.Path,
			})
		}
	}
	if m.IsPackage {
		addManifestEdges(m, rootNodes[m.Path])
	}
	for _, member := range spec.members {
		if nodeID, ok := rootNodes[member.Path]; ok {
			addManifestEdges(member, nodeID)
		}
	}

	// Lock dependency edges (inventory; scope unknown, no fabricated feature/target activation).
	if haveLock {
		for _, lp := range lock.Packages {
			key := cargoIdentityKey(lp.Name, lp.Version, lp.Source)
			inst, ok := lockByKey[key]
			if !ok {
				continue
			}
			for _, depRef := range lp.Dependencies {
				refName, refVersion, refSource := parseCargoLockDepRef(depRef)
				if refName == "" {
					continue
				}
				target, why := matchCargoLockDependency(lockByName, refName, refVersion, refSource)
				if target == nil {
					uKey := "unresolved:" + refName + "@" + refVersion + ":" + shortHash(inst.Key+"->"+depRef)
					uID := rootID + "::crate:" + uKey
					b.addNode(Node{
						InstanceID: uID, RootID: rootID, Ecosystem: "cargo", Name: refName,
						DeclaredRange: refVersion, SourceKind: "unresolved", Direct: false,
						Scope: ScopeUnknown, Status: StatusUnresolved, Category: "transitive",
						Location: inst.Key, EvidenceRefs: []string{"lockfile:" + spec.lock.path},
						AuditExcluded: "unresolved version",
					})
					issues = append(issues, Issue{Code: "unresolved_dependency", Detail: "Cargo.lock " + inst.Name + " " + inst.Version + " dependency " + depRef + ": " + why, File: spec.lock.path})
					b.addEdge(Edge{FromID: inst.NodeID, ToID: uID, Kind: "dependency", Requirement: refVersion, Evidence: spec.lock.path})
					continue
				}
				b.addEdge(Edge{FromID: inst.NodeID, ToID: target.NodeID, Kind: "dependency", Requirement: refVersion, Evidence: spec.lock.path})
			}
		}
	}

	// Agent-owned Cargo metadata evidence enriches exact selected graph when bound to this revision/root.
	for _, rec := range b.evidence {
		if rec.Summary.Ecosystem != "cargo" || rec.Summary.ManifestPath != m.Path {
			continue
		}
		if rec.Submission.Cargo == nil {
			continue
		}
		if applyCargoEvidence(b, rootID, spec, rec, &issues) {
			resolutionSource = ResolutionAgentReported
			if !haveLock {
				completeness = CompletenessResolved
				reason = ""
			}
		}
	}

	if len(issues) > 0 && completeness == CompletenessResolved {
		completeness = CompletenessPartial
		if reason == "" {
			reason = "Some dependencies are unresolved or ambiguous; see diagnostics."
		}
	}
	if completeness == CompletenessResolved && declaredCount == 0 && len(lock.Packages) == 0 {
		completeness = CompletenessEmpty
		reason = "No dependencies declared."
	}
	var lockPath, lockDigest string
	if spec.lock != nil {
		lockPath = spec.lock.path
		lockDigest = digestHex(lockRaw)
	}
	issueFile := m.Path
	if spec.lock != nil && spec.lock.path != "" {
		issueFile = spec.lock.path
	}
	_ = issueFile
	b.addRoot(Root{
		RootID: rootID, Ecosystem: "cargo", ManifestPath: m.Path, LockfilePath: lockPath,
		MemberManifests: memberManifestPathsCargo(spec.members), ResolutionSource: resolutionSource,
		Completeness: completeness, Reason: reason, DeclaredCount: declaredCount,
		ManifestDigest: m.Digest, LockDigest: lockDigest, Parser: "Cargo.toml + Cargo.lock",
		Issues: issues,
	})
	return nil
}

func memberRelKey(rel string) string {
	if rel == "" {
		return "."
	}
	return rel
}

func memberManifestPathsCargo(members []cargoManifest) []string {
	out := make([]string, 0, len(members))
	for _, m := range members {
		out = append(out, m.Path)
	}
	return out
}

func sourceKindForCargoDep(dep cargoDepSpec) string {
	switch {
	case dep.Path != "":
		return "path"
	case dep.Git != "":
		return "git"
	default:
		return "registry"
	}
}

func classifyCargoSource(source string) (kind, raw string, eligible bool, excludeReason string) {
	s := strings.TrimSpace(source)
	if s == "" {
		return "workspace", "", false, "workspace or path package"
	}
	if strings.HasPrefix(s, "registry+") {
		regURL := strings.TrimPrefix(s, "registry+")
		if strings.Contains(regURL, "github.com/rust-lang/crates.io-index") || strings.Contains(regURL, "index.crates.io") {
			return "registry", s, true, ""
		}
		return "registry", s, false, "non-default registry source"
	}
	if strings.HasPrefix(s, "git+") {
		return "git", s, false, "git source"
	}
	if strings.HasPrefix(s, "path+") {
		return "path", s, false, "local path source"
	}
	return "unknown", s, false, "source not established"
}

func parseCargoLockDepRef(ref string) (name, version, source string) {
	ref = strings.TrimSpace(ref)
	if idx := strings.Index(ref, " ("); idx >= 0 && strings.HasSuffix(ref, ")") {
		source = ref[idx+2 : len(ref)-1]
		ref = ref[:idx]
	}
	fields := strings.Fields(ref)
	if len(fields) == 0 {
		return "", "", source
	}
	name = fields[0]
	if len(fields) > 1 {
		version = fields[1]
	}
	return name, version, source
}

func resolveCargoLockTarget(rootID string, lockByName map[string][]*cargoInstance, dep cargoDepSpec, manifest cargoManifest, issues *[]Issue, b *graphBuilder, lockPath string) string {
	candidates := lockByName[dep.Name]
	if len(candidates) == 0 {
		*issues = append(*issues, Issue{Code: "unresolved_dependency", Detail: manifest.Path + " declares " + dep.Name + " (" + dep.VersionReq + ") but Cargo.lock has no matching package.", File: lockPath})
		return ""
	}
	if dep.Path != "" || dep.Git != "" {
		// Path/git declarations cannot be proven against registry lock entries by name alone.
		if len(candidates) == 1 && candidates[0].Source == "" && dep.Path != "" {
			return candidates[0].NodeID
		}
		*issues = append(*issues, Issue{Code: "unresolved_dependency", Detail: "Source-specific dependency " + dep.Name + " could not be uniquely matched in Cargo.lock.", File: manifest.Path})
		return ""
	}
	if len(candidates) == 1 {
		return candidates[0].NodeID
	}
	// Multiple versions in lock: try exact version equality only when requirement names an exact x.y.z.
	req := strings.TrimSpace(dep.VersionReq)
	if req != "" && !strings.ContainsAny(req, "^~*<>=, ") {
		for _, c := range candidates {
			if c.Version == req {
				return c.NodeID
			}
		}
	}
	*issues = append(*issues, Issue{Code: "ambiguous_dependency", Detail: manifest.Path + " dependency " + dep.Name + " matches multiple Cargo.lock versions; select exact version or provide cargo metadata evidence.", File: lockPath})
	return ""
}

func matchCargoLockDependency(lockByName map[string][]*cargoInstance, name, version, source string) (*cargoInstance, string) {
	candidates := lockByName[name]
	if len(candidates) == 0 {
		return nil, "no matching package in Cargo.lock"
	}
	if version != "" || source != "" {
		var matches []*cargoInstance
		for _, c := range candidates {
			if version != "" && c.Version != version {
				continue
			}
			if source != "" && c.Source != source {
				continue
			}
			matches = append(matches, c)
		}
		if len(matches) == 1 {
			return matches[0], ""
		}
		if len(matches) > 1 {
			return nil, "ambiguous dependency reference"
		}
		return nil, "no lock entry matches version/source"
	}
	if len(candidates) == 1 {
		return candidates[0], ""
	}
	return nil, "ambiguous package name; multiple versions present"
}
