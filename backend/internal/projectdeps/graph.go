package projectdeps

import (
	"crypto/sha256"
	"encoding/hex"
	"path"
	"sort"
	"strings"
	"time"
)

type graphBuilder struct {
	g              *Graph
	reader         *snapshotReader
	now            time.Time
	nodeIdx        map[string]int
	truncatedNodes bool
	truncatedEdges bool
	rootCount      int
	evidence       []storedEvidence
}

func newGraphBuilder(g *Graph, reader *snapshotReader, now time.Time) *graphBuilder {
	return &graphBuilder{g: g, reader: reader, now: now, nodeIdx: map[string]int{}}
}

func (b *graphBuilder) addRoot(r Root) bool {
	if b.rootCount >= MaxRoots {
		b.g.Coverage.Truncated = true
		b.addIssue(Issue{Code: "root_limit", Detail: "Recognized root limit reached; additional roots were skipped.", File: r.ManifestPath, Severity: "warning"})
		return false
	}
	if r.Issues == nil {
		r.Issues = []Issue{}
	}
	if r.MemberManifests == nil {
		r.MemberManifests = []string{}
	}
	b.g.Roots = append(b.g.Roots, r)
	b.rootCount++
	return true
}

func (b *graphBuilder) addNode(n Node) bool {
	if n.InstanceID == "" {
		return false
	}
	if idx, ok := b.nodeIdx[n.InstanceID]; ok {
		existing := &b.g.Nodes[idx]
		// Merge scopes/directness truthfully without erasing resolved identity.
		if n.Direct && !existing.Direct {
			existing.Direct = true
		}
		if existing.DeclaredRange == "" && n.DeclaredRange != "" {
			existing.DeclaredRange = n.DeclaredRange
		}
		if existing.ManifestPath == "" && n.ManifestPath != "" {
			existing.ManifestPath = n.ManifestPath
			existing.Line = n.Line
		}
		if existing.Version == "" && n.Version != "" {
			existing.Version = n.Version
			existing.Status = n.Status
		}
		existing.Scope = mergeScope(existing.Scope, n.Scope)
		if n.EvidenceRefs != nil {
			existing.EvidenceRefs = uniqueSortedStrings(append(existing.EvidenceRefs, n.EvidenceRefs...))
		}
		return true
	}
	if len(b.g.Nodes) >= MaxNodes {
		if !b.truncatedNodes {
			b.truncatedNodes = true
			b.g.Coverage.Truncated = true
		}
		return false
	}
	if n.EvidenceRefs == nil {
		n.EvidenceRefs = []string{}
	}
	b.nodeIdx[n.InstanceID] = len(b.g.Nodes)
	b.g.Nodes = append(b.g.Nodes, n)
	return true
}

func mergeScope(a, b string) string {
	if a == "" || a == ScopeUnknown {
		if b != "" {
			return b
		}
		return a
	}
	if b == "" || b == ScopeUnknown || a == b {
		return a
	}
	if a == ScopeRuntime || b == ScopeRuntime {
		return ScopeRuntime
	}
	if a == ScopeDev || b == ScopeDev {
		return ScopeDev
	}
	return a
}

func (b *graphBuilder) node(id string) (Node, bool) {
	idx, ok := b.nodeIdx[id]
	if !ok {
		return Node{}, false
	}
	return b.g.Nodes[idx], true
}

func (b *graphBuilder) setNodeAuditEligibility(id string, eligible bool, reason string) {
	idx, ok := b.nodeIdx[id]
	if !ok {
		return
	}
	if eligible {
		b.g.Nodes[idx].AuditEligible = true
		b.g.Nodes[idx].AuditExcluded = ""
	} else {
		b.g.Nodes[idx].AuditEligible = false
		b.g.Nodes[idx].AuditExcluded = reason
	}
}

func (b *graphBuilder) clearNonRootNodes(rootID string) {
	removed := map[string]bool{}
	kept := make([]Node, 0, len(b.g.Nodes))
	for _, n := range b.g.Nodes {
		if n.RootID == rootID && n.Ecosystem == "go" && n.Category != "root" {
			removed[n.InstanceID] = true
			continue
		}
		kept = append(kept, n)
	}
	b.g.Nodes = kept
	b.nodeIdx = map[string]int{}
	for i, n := range b.g.Nodes {
		b.nodeIdx[n.InstanceID] = i
	}
	edges := make([]Edge, 0, len(b.g.Edges))
	for _, e := range b.g.Edges {
		if removed[e.FromID] || removed[e.ToID] {
			continue
		}
		edges = append(edges, e)
	}
	b.g.Edges = edges
}

func (b *graphBuilder) addEdge(e Edge) {
	if e.FromID == "" || e.ToID == "" {
		return
	}
	if len(b.g.Edges) >= MaxEdges {
		if !b.truncatedEdges {
			b.truncatedEdges = true
			b.g.Coverage.Truncated = true
		}
		return
	}
	b.g.Edges = append(b.g.Edges, e)
}

func (b *graphBuilder) addIssue(issue Issue) {
	if issue.Severity == "" {
		issue.Severity = "warning"
	}
	b.g.Issues = append(b.g.Issues, issue)
}

func rootIDFor(ecosystem, dir string) string {
	label := dir
	if label == "" {
		label = "."
	}
	return ecosystem + ":" + label
}

func shortHash(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:4])
}

func rootInstanceID(rootID string) string { return rootID + "::root" }
func workspaceInstanceID(rootID, memberDir string) string {
	return rootID + "::workspace:" + (memberDirOrRoot(memberDir))
}
func memberDirOrRoot(dir string) string {
	if dir == "" {
		return "."
	}
	return dir
}

func (b *graphBuilder) discover(d *discovery) error {
	if err := b.buildNPMRoots(d); err != nil {
		return err
	}
	if err := b.buildCargoRoots(d); err != nil {
		return err
	}
	if err := b.buildGoRoots(d); err != nil {
		return err
	}
	b.addUnsupportedRoots(d)
	return nil
}

func (b *graphBuilder) addUnsupportedRoots(d *discovery) {
	// Unsupported lockfiles alongside no supported npm lock manifest.
	lockDirs := make([]string, 0, len(d.npmUnsupportedLocks))
	for dir := range d.npmUnsupportedLocks {
		lockDirs = append(lockDirs, dir)
	}
	sort.Strings(lockDirs)
	for _, dir := range lockDirs {
		lockName := d.npmUnsupportedLocks[dir]
		manifestPath := joinRel(dir, "package.json")
		rootID := rootIDFor("npm", dir)
		reason := "Unsupported lockfile format: " + lockName
		r := Root{
			RootID: rootID, Ecosystem: "npm", ManifestPath: joinRel(dir, "package.json"),
			LockfilePath: joinRel(dir, lockName), ResolutionSource: ResolutionNone,
			Completeness: CompletenessUnsupported, Reason: reason,
			Parser: lockName, Issues: []Issue{{Code: "unsupported_lock_format", Detail: reason, File: joinRel(dir, lockName)}},
		}
		if mf, ok := d.npmManifests[dir]; ok {
			if raw, err := b.reader.read(mf.path); err == nil {
				b.addManifestRootIssue(&r, raw, mf.sha256)
			}
		} else {
			r.ManifestPath = ""
		}
		if b.addRoot(r) {
			b.addIssue(Issue{Code: "unsupported_lock_format", Detail: reason, File: joinRel(dir, lockName)})
		}
		_ = manifestPath
	}

	// Other unsupported ecosystems grouped per directory/ecosystem.
	paths := make([]string, 0, len(d.unsupported))
	for p := range d.unsupported {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	seen := map[string]bool{}
	for _, p := range paths {
		df := d.unsupported[p]
		eco := d.unsupportedKind[p]
		if seen[eco+"|"+df.dir] {
			continue
		}
		seen[eco+"|"+df.dir] = true
		rootID := rootIDFor(eco, df.dir)
		reason := "Unsupported ecosystem: " + eco
		r := Root{
			RootID: rootID, Ecosystem: eco, ManifestPath: df.path,
			ResolutionSource: ResolutionNone, Completeness: CompletenessUnsupported,
			Reason: reason, Parser: df.base,
			Issues: []Issue{{Code: "unsupported_ecosystem", Detail: reason + " (" + df.base + ")", File: df.path}},
		}
		if b.addRoot(r) {
			b.addIssue(Issue{Code: "unsupported_ecosystem", Detail: reason + " (" + df.base + ")", File: df.path})
		}
	}
}

func (b *graphBuilder) addManifestRootIssue(r *Root, raw []byte, digest string) {
	r.ManifestDigest = digest
}

func relativeDisplay(rootDir, childDir string) string {
	if rootDir == "" {
		return childDir
	}
	rel, ok := relWithin(rootDir, childDir)
	if !ok {
		return childDir
	}
	return rel
}

func ancestorOf(dir, maybeAncestor string) bool {
	if maybeAncestor == "" {
		return dir != ""
	}
	return dir == maybeAncestor || strings.HasPrefix(dir, maybeAncestor+"/")
}

func pathDepth(p string) int {
	if p == "" {
		return 0
	}
	return strings.Count(p, "/") + 1
}

func pathDirname(p string) string {
	d := path.Dir(p)
	if d == "." {
		return ""
	}
	return d
}
