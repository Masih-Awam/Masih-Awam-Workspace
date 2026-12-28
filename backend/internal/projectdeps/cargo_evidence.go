package projectdeps

import (
	"sort"
	"strings"
)

func applyCargoEvidence(b *graphBuilder, rootID string, spec cargoRootSpec, rec storedEvidence, issues *[]Issue) bool {
	ev := rec.Submission.Cargo
	if ev == nil || len(ev.Packages) == 0 && len(ev.ResolveNodes) == 0 {
		return false
	}
	pkgByID := map[string]CargoEvidencePackage{}
	for _, p := range ev.Packages {
		if strings.TrimSpace(p.ID) == "" || strings.TrimSpace(p.Name) == "" || strings.TrimSpace(p.Version) == "" {
			*issues = append(*issues, Issue{Code: "invalid_evidence", Detail: "Cargo evidence contains a package without id, name, or version.", File: spec.manifest.Path})
			return false
		}
		pkgByID[p.ID] = p
	}
	nodeByPkgID := map[string]string{}
	src := spec.manifest.Path
	for _, p := range ev.Packages {
		sourceKind, source, eligible, excludeReason := classifyCargoSource(p.Source)
		if sourceKind == "workspace" {
			sourceKind = "registry"
			if p.Source == "" {
				// Local workspace/path package: link to root/member node when names match.
			}
		}
		key := cargoIdentityKey(p.Name, p.Version, p.Source)
		id := cargoNodeID(rootID, key)
		// Match local workspace packages to existing root/member nodes by name/version.
		if p.Source == "" {
			for _, n := range b.g.Nodes {
				if n.RootID == rootID && n.Ecosystem == "cargo" && n.Category == "root" && n.Name == p.Name && n.Version == p.Version {
					id = n.InstanceID
					break
				}
			}
		}
		refs := []string{"evidence:" + rec.Summary.ID}
		b.addNode(Node{
			InstanceID: id, RootID: rootID, Ecosystem: "cargo", Name: p.Name, Version: p.Version,
			PURL: encodeCargoPURL(p.Name, p.Version), SourceKind: sourceKind, Source: source,
			Direct: false, Scope: ScopeUnknown, Status: StatusResolved, Category: "transitive",
			Location: p.Source, EvidenceRefs: refs,
		})
		b.setNodeAuditEligibility(id, eligible, excludeReason)
		nodeByPkgID[p.ID] = id
	}
	for _, rn := range ev.ResolveNodes {
		fromID, ok := nodeByPkgID[rn.ID]
		if !ok {
			*issues = append(*issues, Issue{Code: "invalid_evidence", Detail: "Cargo evidence resolve node references unknown package " + rn.ID, File: src})
			return false
		}
		for _, dep := range rn.Deps {
			toID, ok := nodeByPkgID[dep.Pkg]
			if !ok {
				*issues = append(*issues, Issue{Code: "invalid_evidence", Detail: "Cargo evidence dependency references unknown package " + dep.Pkg, File: src})
				return false
			}
			if len(dep.DepKinds) == 0 {
				b.addEdge(Edge{FromID: fromID, ToID: toID, Kind: "runtime", Evidence: "evidence:" + rec.Summary.ID})
				continue
			}
			for _, dk := range dep.DepKinds {
				kind := dk.Kind
				if kind == "" || kind == "normal" {
					kind = "runtime"
				}
				cond := ""
				if dk.Target != "" {
					cond = "target " + dk.Target
				}
				b.addEdge(Edge{FromID: fromID, ToID: toID, Kind: kind, Conditions: cond, Evidence: "evidence:" + rec.Summary.ID})
			}
		}
	}
	// Mark workspace member root nodes direct only via their resolved deps from evidence.
	for _, memberPkgID := range ev.WorkspaceMembers {
		memberNode, ok := nodeByPkgID[memberPkgID]
		if !ok {
			*issues = append(*issues, Issue{Code: "invalid_evidence", Detail: "Cargo evidence workspace member is not in packages: " + memberPkgID, File: src})
			return false
		}
		if p, ok := pkgByID[memberPkgID]; ok {
			_ = p
			if n, ok := b.node(memberNode); ok && n.Category != "root" {
				idx := b.nodeIdx[memberNode]
				b.g.Nodes[idx].Category = "root"
				b.g.Nodes[idx].Direct = false
			}
		}
	}
	// Any package reachable from a root by a direct evidence edge becomes direct.
	rootSet := map[string]bool{}
	for _, n := range b.g.Nodes {
		if n.RootID == rootID && n.Ecosystem == "cargo" && n.Category == "root" {
			rootSet[n.InstanceID] = true
		}
	}
	for _, e := range b.g.Edges {
		if rootSet[e.FromID] {
			b.markNodeDirect(e.ToID, spec.manifest.Path, 0, ScopeRuntime)
		}
	}
	_ = nodeByPkgID
	return len(nodeByPkgID) > 0
}

// Small helpers shared by ecosystem parsers.
func asMap(v any) (map[string]any, bool) {
	m, ok := v.(map[string]any)
	return m, ok
}

func asString(v any) string {
	if s, ok := v.(string); ok {
		return strings.TrimSpace(s)
	}
	return ""
}

func asBool(v any) bool {
	if b, ok := v.(bool); ok {
		return b
	}
	return false
}

func asStringSlice(v any) []string {
	arr, ok := v.([]any)
	if !ok {
		if s, ok := v.([]string); ok {
			return s
		}
		return nil
	}
	out := make([]string, 0, len(arr))
	for _, item := range arr {
		if s, ok := item.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func sortedKeys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
