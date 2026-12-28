package projectdeps

import (
	"context"
	"errors"
	"sort"
)

const (
	maxExplainPaths = 10
	maxExplainHops  = 20
)

// Explain computes bounded dependency paths and reverse impact for one graph instance.
func (s *Service) Explain(ctx context.Context, projectID, authoringMode string, revision int64, nodeID string) (Explain, error) {
	if nodeID == "" {
		return Explain{}, &Error{Code: "invalid_request", Detail: "nodeId is required.", Status: 400}
	}
	g, err := s.Build(ctx, projectID, authoringMode, revision)
	if err != nil {
		return Explain{}, err
	}
	node, ok := findNode(g, nodeID)
	if !ok {
		return Explain{}, &Error{Code: "node_not_found", Detail: "Dependency instance is not present in this revision.", Status: 404}
	}
	out := Explain{
		NodeID: node.InstanceID, RootID: node.RootID, Direct: node.Direct, Scope: node.Scope,
		Parents: []NodeSummary{}, Children: []NodeSummary{}, Paths: []ExplainPath{}, Impact: []ExplainPath{},
		EvidenceRefs: append([]string{}, node.EvidenceRefs...), ManifestPath: node.ManifestPath, Line: node.Line,
		AuditEligible: node.AuditEligible,
	}
	if node.Status != StatusResolved {
		if node.Status == StatusDeclared {
			out.StatusExplanation = "Declared requirement only; no resolved version is proven for this revision."
		} else {
			out.StatusExplanation = "No resolved version or unique lock target could be established; see diagnostics."
		}
	}
	for _, n := range g.Nodes {
		if n.Category == "root" && n.RootID == node.RootID {
			out.RootContext = n.Name
			break
		}
	}
	adj := map[string][]string{}
	rev := map[string][]string{}
	detailChildren := map[string][]NodeSummary{}
	detailParents := map[string][]NodeSummary{}
	for _, e := range g.Edges {
		adj[e.FromID] = append(adj[e.FromID], e.ToID)
		rev[e.ToID] = append(rev[e.ToID], e.FromID)
		if e.FromID == node.InstanceID {
			if to, ok := findNode(g, e.ToID); ok {
				detailChildren[node.InstanceID] = append(detailChildren[node.InstanceID], summaryOf(to))
			}
		}
		if e.ToID == node.InstanceID {
			if from, ok := findNode(g, e.FromID); ok {
				detailParents[node.InstanceID] = append(detailParents[node.InstanceID], summaryOf(from))
			}
		}
	}
	out.Parents = dedupeSummaries(detailParents[node.InstanceID])
	out.Children = dedupeSummaries(detailChildren[node.InstanceID])
	// Sort neighbors deterministically by root/name/version/id.
	sortSummaries(out.Parents)
	sortSummaries(out.Children)

	// Root-to-instance paths: bounded simple paths, cycle-safe, sorted by length then ids.
	rootIDs := map[string]bool{}
	for _, n := range g.Nodes {
		if n.Category == "root" && n.RootID == node.RootID {
			rootIDs[n.InstanceID] = true
		}
	}
	paths, truncated := boundedForwardPaths(g, node.RootID, rootIDs, node.InstanceID, adj, rev)
	out.Paths = paths
	out.PathsTruncated = truncated

	// Impact: reverse reachable dependents from this instance up to root/consumer nodes.
	impact, impactTruncated := boundedImpactPaths(g, node.InstanceID, rootIDs, rev)
	out.Impact = impact
	out.ImpactTruncated = impactTruncated

	// Attach advisory IDs only from an audit whose exact persisted scope matches this graph and node root.
	scopeDigest := auditScopeDigestForRoot(g, node.RootID)
	if rec := s.LatestAuditForScope(g.ProjectID, g.Revision, g.TreeDigest, g.SnapshotID, node.RootID, scopeDigest); rec != nil && rec.Status != "stale" {
		seen := map[string]bool{}
		for _, f := range rec.Findings {
			for _, inst := range f.Instances {
				if inst.NodeID == node.InstanceID && !seen[f.AdvisoryID] {
					seen[f.AdvisoryID] = true
					out.Findings = append(out.Findings, f.AdvisoryID)
				}
			}
		}
		sort.Strings(out.Findings)
	}
	return out, nil
}

func findNode(g Graph, id string) (Node, bool) {
	for _, n := range g.Nodes {
		if n.InstanceID == id {
			return n, true
		}
	}
	return Node{}, false
}

func summaryOf(n Node) NodeSummary {
	return NodeSummary{
		InstanceID: n.InstanceID, RootID: n.RootID, Ecosystem: n.Ecosystem, Name: n.Name,
		Version: n.Version, DeclaredRange: n.DeclaredRange, PURL: n.PURL, SourceKind: n.SourceKind,
		Direct: n.Direct, Scope: n.Scope, Status: n.Status, Category: n.Category,
		ManifestPath: n.ManifestPath, Line: n.Line,
	}
}

func dedupeSummaries(in []NodeSummary) []NodeSummary {
	seen := map[string]bool{}
	out := make([]NodeSummary, 0, len(in))
	for _, n := range in {
		if seen[n.InstanceID] {
			continue
		}
		seen[n.InstanceID] = true
		out = append(out, n)
	}
	return out
}

func sortSummaries(list []NodeSummary) {
	sort.SliceStable(list, func(i, j int) bool { return list[i].InstanceID < list[j].InstanceID })
}

func boundedForwardPaths(g Graph, rootIDFilter string, roots map[string]bool, target string, adj, rev map[string][]string) ([]ExplainPath, bool) {
	if roots[target] {
		return []ExplainPath{{NodeIDs: []string{target}}}, false
	}
	var out []ExplainPath
	truncated := false
	seenPath := map[string]bool{}
	var walk func(cur string, path []string, visited map[string]bool, depth int)
	walk = func(cur string, path []string, visited map[string]bool, depth int) {
		if len(out) >= maxExplainPaths {
			truncated = true
			return
		}
		if depth >= maxExplainHops {
			truncated = true
			return
		}
		parents := append([]string{}, rev[cur]...)
		sort.Strings(parents)
		for _, p := range parents {
			if visited[p] {
				continue
			}
			next := append([]string{}, path...)
			next = append(next, p)
			if roots[p] {
				// Build root-to-instance ordering.
				revPath := make([]string, len(next))
				for i := range next {
					revPath[len(next)-1-i] = next[i]
				}
				key := joinIDs(revPath)
				if !seenPath[key] {
					seenPath[key] = true
					out = append(out, ExplainPath{NodeIDs: revPath})
				}
				if len(out) >= maxExplainPaths {
					truncated = true
					return
				}
				continue
			}
			nextVisited := copySet(visited)
			nextVisited[p] = true
			walk(p, next, nextVisited, depth+1)
			if len(out) >= maxExplainPaths {
				return
			}
		}
	}
	visited := map[string]bool{target: true}
	walk(target, []string{target}, visited, 0)
	sort.SliceStable(out, func(i, j int) bool {
		if len(out[i].NodeIDs) != len(out[j].NodeIDs) {
			return len(out[i].NodeIDs) < len(out[j].NodeIDs)
		}
		return joinIDs(out[i].NodeIDs) < joinIDs(out[j].NodeIDs)
	})
	// If cycles or branching prevented reaching roots within the cap, mark truncated when target has parents but no path found.
	if len(out) == 0 && len(rev[target]) > 0 {
		truncated = true
	}
	_ = g
	return out, truncated
}

func boundedImpactPaths(g Graph, target string, roots map[string]bool, rev map[string][]string) ([]ExplainPath, bool) {
	if roots[target] {
		return []ExplainPath{{NodeIDs: []string{target}}}, false
	}
	var out []ExplainPath
	truncated := false
	seenPath := map[string]bool{}
	var walk func(cur string, path []string, visited map[string]bool, depth int)
	walk = func(cur string, path []string, visited map[string]bool, depth int) {
		if len(out) >= maxExplainPaths {
			truncated = true
			return
		}
		if depth >= maxExplainHops {
			truncated = true
			return
		}
		parents := append([]string{}, rev[cur]...)
		sort.Strings(parents)
		for _, p := range parents {
			if visited[p] {
				continue
			}
			next := append([]string{}, path...)
			next = append(next, p)
			if roots[p] {
				key := joinIDs(next)
				if !seenPath[key] {
					seenPath[key] = true
					out = append(out, ExplainPath{NodeIDs: next})
				}
				if len(out) >= maxExplainPaths {
					truncated = true
					return
				}
				continue
			}
			nextVisited := copySet(visited)
			nextVisited[p] = true
			walk(p, next, nextVisited, depth+1)
			if len(out) >= maxExplainPaths {
				return
			}
		}
	}
	walk(target, []string{target}, map[string]bool{target: true}, 0)
	sort.SliceStable(out, func(i, j int) bool {
		if len(out[i].NodeIDs) != len(out[j].NodeIDs) {
			return len(out[i].NodeIDs) < len(out[j].NodeIDs)
		}
		return joinIDs(out[i].NodeIDs) < joinIDs(out[j].NodeIDs)
	})
	if len(out) == 0 && len(rev[target]) > 0 {
		truncated = true
	}
	_ = g
	return out, truncated
}

func copySet(in map[string]bool) map[string]bool {
	out := make(map[string]bool, len(in)+1)
	for k, v := range in {
		out[k] = v
	}
	return out
}

func joinIDs(ids []string) string {
	out := ""
	for i, id := range ids {
		if i > 0 {
			out += ">"
		}
		out += id
	}
	return out
}

var _ = errors.Is
