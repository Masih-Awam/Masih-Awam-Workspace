package projectdeps

import (
	"context"
	"sort"
	"strings"
)

// Diff compares dependency graphs between two explicit immutable revisions.
func (s *Service) Diff(ctx context.Context, projectID, authoringMode string, fromRevision, toRevision int64, rootID string) (RevisionDiff, error) {
	rootID = strings.TrimSpace(rootID)
	if fromRevision <= 0 || toRevision <= 0 {
		return RevisionDiff{}, &Error{Code: "invalid_request", Detail: "fromRevision and toRevision are required.", Status: 400}
	}
	if fromRevision == toRevision {
		same, err := s.Build(ctx, projectID, authoringMode, fromRevision)
		if err != nil {
			return RevisionDiff{}, err
		}
		return RevisionDiff{
			ProjectID: projectID, FromRevision: fromRevision, ToRevision: toRevision,
			FromTreeDigest: same.TreeDigest, ToTreeDigest: same.TreeDigest,
			FromCompleteness: same.Coverage.Completeness, ToCompleteness: same.Coverage.Completeness,
			RootID: rootID, Added: []DiffNode{}, Removed: []DiffNode{}, Changed: []DiffNode{}, Unknown: []DiffNode{},
			EdgesAdded: []EdgeChange{}, EdgesRemoved: []EdgeChange{},
			AdvisoryNote: "Same revision selected; no revision changes.",
			GeneratedAt:  nowRFC3339(s.Now()),
		}, nil
	}
	from, err := s.Build(ctx, projectID, authoringMode, fromRevision)
	if err != nil {
		return RevisionDiff{}, err
	}
	to, err := s.Build(ctx, projectID, authoringMode, toRevision)
	if err != nil {
		return RevisionDiff{}, err
	}
	// Scope digests bind the full revision graph, evidence and selected root as approved at consent time.
	fromScopeDigest := auditScopeDigestForRoot(from, rootID)
	toScopeDigest := auditScopeDigestForRoot(to, rootID)
	if rootID != "" {
		from = filterByRoot(from, rootID)
		to = filterByRoot(to, rootID)
	}
	out := RevisionDiff{
		ProjectID: projectID, FromRevision: from.Revision, ToRevision: to.Revision,
		FromTreeDigest: from.TreeDigest, ToTreeDigest: to.TreeDigest,
		FromCompleteness: from.Coverage.Completeness, ToCompleteness: to.Coverage.Completeness,
		RootID: rootID, Added: []DiffNode{}, Removed: []DiffNode{}, Changed: []DiffNode{}, Unknown: []DiffNode{},
		EdgesAdded: []EdgeChange{}, EdgesRemoved: []EdgeChange{},
		GeneratedAt: nowRFC3339(s.Now()),
	}

	fromRoots := rootCompleteness(from)
	toRoots := rootCompleteness(to)
	fromGroups := map[string][]Node{}
	toGroups := map[string][]Node{}
	for _, n := range from.Nodes {
		key := diffNodeKey(n)
		fromGroups[key] = append(fromGroups[key], n)
	}
	for _, n := range to.Nodes {
		key := diffNodeKey(n)
		toGroups[key] = append(toGroups[key], n)
	}
	keysSet := map[string]bool{}
	for k := range fromGroups {
		keysSet[k] = true
	}
	for k := range toGroups {
		keysSet[k] = true
	}
	keys := make([]string, 0, len(keysSet))
	for k := range keysSet {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	for _, key := range keys {
		fg := fromGroups[key]
		tg := toGroups[key]
		switch {
		case len(fg) == 1 && len(tg) == 1:
			fn, tn := fg[0], tg[0]
			if nodeChanged(fn, tn) {
				out.Changed = append(out.Changed, diffNodeOf(key, &fn, &tn))
			}
		case len(fg) == 0 && len(tg) > 0:
			for i := range tg {
				dn := diffNodeOf(key, nil, &tg[i])
				if len(tg) == 1 && rootFullyResolved(toRoots, tg[i].RootID) && !rootAmbiguous(fromRoots, tg[i].RootID) {
					out.Added = append(out.Added, dn)
				} else {
					out.Unknown = append(out.Unknown, dn)
				}
			}
		case len(tg) == 0 && len(fg) > 0:
			for i := range fg {
				dn := diffNodeOf(key, &fg[i], nil)
				if len(fg) == 1 && rootFullyResolved(fromRoots, fg[i].RootID) && !rootAmbiguous(toRoots, fg[i].RootID) {
					out.Removed = append(out.Removed, dn)
				} else {
					out.Unknown = append(out.Unknown, dn)
				}
			}
		default:
			// Duplicate/ambiguous keys: only pair identical versions; never arbitrarily pair differing duplicates.
			fromByVer := map[string][]Node{}
			toByVer := map[string][]Node{}
			for _, n := range fg {
				fromByVer[n.Version+"|"+n.Source] = append(fromByVer[n.Version+"|"+n.Source], n)
			}
			for _, n := range tg {
				toByVer[n.Version+"|"+n.Source] = append(toByVer[n.Version+"|"+n.Source], n)
			}
			verKeys := map[string]bool{}
			for k := range fromByVer {
				verKeys[k] = true
			}
			for k := range toByVer {
				verKeys[k] = true
			}
			for vk := range verKeys {
				fList := fromByVer[vk]
				tList := toByVer[vk]
				paired := len(fList)
				if len(tList) < paired {
					paired = len(tList)
				}
				for i := 0; i < paired; i++ {
					if nodeChanged(fList[i], tList[i]) {
						fn, tn := fList[i], tList[i]
						out.Changed = append(out.Changed, diffNodeOf(key, &fn, &tn))
					}
				}
				for i := paired; i < len(fList); i++ {
					fn := fList[i]
					out.Unknown = append(out.Unknown, diffNodeOf(key, &fn, nil))
				}
				for i := paired; i < len(tList); i++ {
					tn := tList[i]
					out.Unknown = append(out.Unknown, diffNodeOf(key, nil, &tn))
				}
			}
		}
	}

	// Edge changes matched by logical endpoint keys.
	fromKeys := nodeKeyMap(from)
	toKeys := nodeKeyMap(to)
	fromEdges := edgeKeys(from, fromKeys)
	toEdges := edgeKeys(to, toKeys)
	for k, change := range toEdges {
		if _, ok := fromEdges[k]; ok {
			continue
		}
		if from.Coverage.Completeness == CompletenessResolved || to.Coverage.Completeness == CompletenessResolved {
			out.EdgesAdded = append(out.EdgesAdded, change)
		}
	}
	for k, change := range fromEdges {
		if _, ok := toEdges[k]; ok {
			continue
		}
		if from.Coverage.Completeness == CompletenessResolved || to.Coverage.Completeness == CompletenessResolved {
			out.EdgesRemoved = append(out.EdgesRemoved, change)
		}
	}
	sortEdgeChanges(out.EdgesAdded)
	sortEdgeChanges(out.EdgesRemoved)

	// Advisory comparison only when both revisions have completed audits for their exact graph and requested scope.
	fromAudit := s.LatestAuditForScope(projectID, from.Revision, from.TreeDigest, from.SnapshotID, rootID, fromScopeDigest)
	toAudit := s.LatestAuditForScope(projectID, to.Revision, to.TreeDigest, to.SnapshotID, rootID, toScopeDigest)
	if fromAudit == nil || toAudit == nil {
		out.AdvisoryNote = "Advisory comparison unavailable: scan both revisions explicitly to compare findings."
	} else if !fromAudit.AuditComplete || !toAudit.AuditComplete || fromAudit.Status != "completed" || toAudit.Status != "completed" {
		out.AdvisoryNote = "Advisory comparison unavailable: audit coverage is incomplete or not completed for at least one revision."
	} else {
		ad := AdvisoryDiff{Comparable: true, FromAuditID: fromAudit.ID, ToAuditID: toAudit.ID}
		fromSet := advisorySet(fromAudit)
		toSet := advisorySet(toAudit)
		for id := range toSet {
			if !fromSet[id] {
				ad.Introduced = append(ad.Introduced, id)
			} else {
				ad.Unchanged = append(ad.Unchanged, id)
			}
		}
		for id := range fromSet {
			if !toSet[id] {
				ad.Removed = append(ad.Removed, id)
			}
		}
		sort.Strings(ad.Introduced)
		sort.Strings(ad.Removed)
		sort.Strings(ad.Unchanged)
		if fromAudit.CompletedAt != toAudit.CompletedAt {
			ad.Note = "Advisory data was scanned at different times; changes may reflect OSV data updates as well as dependency changes."
		}
		out.AdvisoryChange = &ad
	}
	return out, nil
}

func diffNodeKey(n Node) string {
	switch n.Ecosystem {
	case "npm":
		return n.RootID + "|npm|" + n.Location
	case "cargo":
		return n.RootID + "|cargo|" + n.Name + "|" + cargoSourceIdentity(n)
	case "go":
		loc := n.Location
		if loc == "" {
			loc = n.Name
		}
		return n.RootID + "|go|" + loc
	default:
		return n.RootID + "|" + n.Ecosystem + "|" + n.Name
	}
}

func cargoSourceIdentity(n Node) string {
	if n.SourceKind == "registry" {
		return "crates.io"
	}
	if n.SourceKind == "root" || n.SourceKind == "workspace" {
		return ""
	}
	if strings.HasPrefix(n.Source, "registry+") {
		return n.Source
	}
	if n.Source != "" {
		return n.Source
	}
	return n.SourceKind
}

func diffNodeOf(key string, from, to *Node) DiffNode {
	dn := DiffNode{Key: key}
	var n Node
	if from != nil {
		n = *from
		dn.FromVersion = from.Version
		dn.FromRange = from.DeclaredRange
		dn.FromInstance = from.InstanceID
		dn.FromStatus = from.Status
	}
	if to != nil {
		n = *to
		dn.ToVersion = to.Version
		dn.ToRange = to.DeclaredRange
		dn.ToInstance = to.InstanceID
		dn.ToStatus = to.Status
	}
	dn.RootID = n.RootID
	dn.Ecosystem = n.Ecosystem
	dn.Name = n.Name
	dn.RootManifest = n.ManifestPath
	return dn
}

func nodeChanged(a, b Node) bool {
	return a.Version != b.Version || a.DeclaredRange != b.DeclaredRange ||
		a.SourceKind != b.SourceKind || a.Source != b.Source || a.Name != b.Name
}

func rootCompleteness(g Graph) map[string]string {
	out := map[string]string{}
	for _, r := range g.Roots {
		out[r.RootID] = r.Completeness
	}
	return out
}

func rootFullyResolved(roots map[string]string, rootID string) bool {
	if len(roots) == 0 {
		return false
	}
	if rootID == "" {
		for _, c := range roots {
			if c != CompletenessResolved {
				return false
			}
		}
		return true
	}
	return roots[rootID] == CompletenessResolved
}

func rootAmbiguous(roots map[string]string, rootID string) bool {
	if rootID == "" {
		return false
	}
	c, ok := roots[rootID]
	if !ok {
		return false
	}
	return c == CompletenessPartial || c == CompletenessError
}

func nodeKeyMap(g Graph) map[string]string {
	out := make(map[string]string, len(g.Nodes))
	for _, n := range g.Nodes {
		out[n.InstanceID] = diffNodeKey(n)
	}
	return out
}

func edgeKeys(g Graph, keys map[string]string) map[string]EdgeChange {
	out := map[string]EdgeChange{}
	for _, e := range g.Edges {
		fk, ok1 := keys[e.FromID]
		tk, ok2 := keys[e.ToID]
		if !ok1 || !ok2 {
			continue
		}
		key := fk + "->" + tk + "|" + e.Kind + "|" + e.Requirement
		out[key] = EdgeChange{FromKey: e.FromID, ToKey: e.ToID, Kind: e.Kind, Requirement: e.Requirement}
		out[key+"\x00from"] = out[key]
		delete(out, key+"\x00from")
	}
	return out
}

func sortEdgeChanges(list []EdgeChange) {
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].FromKey != list[j].FromKey {
			return list[i].FromKey < list[j].FromKey
		}
		if list[i].ToKey != list[j].ToKey {
			return list[i].ToKey < list[j].ToKey
		}
		return list[i].Requirement < list[j].Requirement
	})
}

func advisorySet(rec *AuditRecord) map[string]bool {
	out := map[string]bool{}
	for _, f := range rec.Findings {
		for _, inst := range f.Instances {
			out[inst.RootID+"|"+f.AdvisoryID+"|"+inst.Name+"@"+inst.Version] = true
		}
	}
	return out
}
