package projectdeps

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	AuditTTLDefault   = 24 * time.Hour
	AuditScanTimeout  = 30 * time.Second
	auditRecordLimit  = 200
	auditPersistLimit = 50
	auditMaxFindings  = 2000
)

type AuditRequest struct {
	ConsentID   string         `json:"consentId"`
	Revision    int64          `json:"revision"`
	RootID      string         `json:"rootId,omitempty"`
	Coordinates []PackageCoord `json:"coordinates,omitempty"`
	Confirm     bool           `json:"confirm"`
}

type AuditConsent struct {
	Eligible           int              `json:"eligible"`
	Coordinates        []PackageCoord   `json:"coordinates"`
	CoordinatesOmitted int              `json:"coordinatesOmitted,omitempty"`
	Exclusions         []AuditExclusion `json:"exclusions"`
	ExclusionsOmitted  int              `json:"exclusionsOmitted,omitempty"`
	ExcludedCount      int              `json:"excludedCount"`
	ScopeDigest        string           `json:"scopeDigest,omitempty"`
	Destination        string           `json:"destination"`
}

type auditStore struct {
	mu    sync.Mutex
	byID  map[string]*AuditRecord
	order []string
}

func newAuditStore() *auditStore {
	return &auditStore{byID: map[string]*AuditRecord{}}
}

func (st *auditStore) put(rec AuditRecord) {
	st.mu.Lock()
	defer st.mu.Unlock()
	cp := cloneAuditRecord(rec)
	if _, exists := st.byID[rec.ID]; !exists {
		st.order = append(st.order, rec.ID)
	}
	st.byID[rec.ID] = &cp
	for len(st.order) > auditRecordLimit {
		oldest := st.order[0]
		st.order = st.order[1:]
		delete(st.byID, oldest)
	}
}

func (st *auditStore) get(id string) (AuditRecord, bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	rec, ok := st.byID[id]
	if !ok {
		return AuditRecord{}, false
	}
	return cloneAuditRecord(*rec), true
}

func (st *auditStore) latestForRevision(projectID string, rev int64, digest string) *AuditRecord {
	st.mu.Lock()
	defer st.mu.Unlock()
	var latest *AuditRecord
	for _, id := range st.order {
		rec := st.byID[id]
		if rec == nil || rec.ProjectID != projectID || rec.Revision != rev || (digest != "" && rec.TreeDigest != digest) {
			continue
		}
		if rec.Status == "scanning" {
			continue
		}
		if latest == nil || rec.StartedAt > latest.StartedAt || rec.ID > latest.ID {
			cp := cloneAuditRecord(*rec)
			latest = &cp
		}
	}
	return latest
}

func (st *auditStore) latestSummaryForRevision(projectID string, rev int64, digest string) *AuditSummary {
	rec := st.latestForRevision(projectID, rev, digest)
	if rec == nil {
		return nil
	}
	sum := rec.AuditSummary
	return &sum
}

func (st *auditStore) deleteProject(projectID string) {
	st.mu.Lock()
	defer st.mu.Unlock()
	kept := st.order[:0]
	for _, id := range st.order {
		rec := st.byID[id]
		if rec != nil && rec.ProjectID == projectID {
			delete(st.byID, id)
			continue
		}
		kept = append(kept, id)
	}
	st.order = kept
}

func cloneAuditRecord(rec AuditRecord) AuditRecord {
	out := rec
	out.Exclusions = append([]AuditExclusion{}, rec.Exclusions...)
	out.Findings = append([]Finding{}, rec.Findings...)
	for i := range out.Findings {
		out.Findings[i].Aliases = append([]string{}, out.Findings[i].Aliases...)
		out.Findings[i].AdvisoryIDs = append([]string{}, out.Findings[i].AdvisoryIDs...)
		out.Findings[i].FixedVersions = append([]string{}, out.Findings[i].FixedVersions...)
		out.Findings[i].Instances = append([]FindingRef{}, out.Findings[i].Instances...)
	}
	if rec.Error != nil {
		e := *rec.Error
		out.Error = &e
	}
	return out
}

// auditRecordWithCache embeds cacheKey used only in memory for reuse dedup (not serialized).
func newAuditID() string {
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		return "aud_" + shortHash(time.Now().UTC().String())
	}
	return "aud_" + hex.EncodeToString(b)
}

// ConsentPreview computes counts and a bounded first page for summary metadata without any network call.
// The confirm dialog uses PreviewAuditConsent for the complete paginated disclosure preview.
func ConsentPreview(g Graph, rootID string) AuditConsent {
	coords, _, exclusions := collectAuditCoordinates(g, rootID, nil)
	eligible := len(coords)
	scopeDigest := auditConsentScopeDigest(consentSnapshotKey(g, rootID), coords)
	omittedCoords := 0
	if len(coords) > 100 {
		omittedCoords = len(coords) - 100
		coords = coords[:100]
	}
	if exclusions == nil {
		exclusions = []AuditExclusion{}
	}
	omittedExclusions := 0
	if len(exclusions) > 100 {
		omittedExclusions = len(exclusions) - 100
		exclusions = exclusions[:100]
	}
	return AuditConsent{
		Eligible: eligible, Coordinates: coords, CoordinatesOmitted: omittedCoords,
		Exclusions: exclusions, ExclusionsOmitted: omittedExclusions,
		ExcludedCount: len(exclusions) + omittedExclusions,
		ScopeDigest:   scopeDigest,
		Destination:   "api.osv.dev",
	}
}

// collectAuditCoordinates returns deduped eligible public coordinates, their node instances, and exclusions.
func collectAuditCoordinates(g Graph, rootID string, filter []PackageCoord) ([]PackageCoord, map[string][]string, []AuditExclusion) {
	eligibleByKey := map[string]PackageCoord{}
	instances := map[string][]string{}
	var exclusions []AuditExclusion
	seenExclusion := map[string]bool{}
	addExclusion := func(eco, name, version, reason string) {
		if reason == "" {
			reason = "public registry source not established"
		}
		key := eco + "|" + name + "|" + version + "|" + reason
		if seenExclusion[key] {
			return
		}
		seenExclusion[key] = true
		exclusions = append(exclusions, AuditExclusion{Ecosystem: eco, Name: name, Version: version, Reason: reason})
	}
	for _, n := range g.Nodes {
		if n.Category == "root" {
			continue
		}
		if rootID != "" && n.RootID != rootID {
			continue
		}
		if n.Status != StatusResolved || strings.TrimSpace(n.Version) == "" {
			addExclusion(n.Ecosystem, n.Name, n.Version, firstNonEmpty(n.AuditExcluded, "unresolved version"))
			continue
		}
		if !n.AuditEligible {
			addExclusion(n.Ecosystem, n.Name, n.Version, firstNonEmpty(n.AuditExcluded, "public registry source not established"))
			continue
		}
		key := n.Ecosystem + "|" + n.Name + "|" + n.Version
		eligibleByKey[key] = PackageCoord{Ecosystem: n.Ecosystem, Name: n.Name, Version: n.Version}
		instances[key] = append(instances[key], n.InstanceID)
	}
	keys := make([]string, 0, len(eligibleByKey))
	for k := range eligibleByKey {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	coords := make([]PackageCoord, 0, len(keys))
	if len(filter) > 0 {
		approved := map[string]bool{}
		for _, c := range filter {
			approved[c.Ecosystem+"|"+c.Name+"|"+c.Version] = true
		}
		for _, k := range keys {
			if approved[k] {
				coords = append(coords, eligibleByKey[k])
			} else {
				c := eligibleByKey[k]
				addExclusion(c.Ecosystem, c.Name, c.Version, "not selected for scan")
			}
		}
	} else {
		for _, k := range keys {
			coords = append(coords, eligibleByKey[k])
		}
	}
	sort.SliceStable(exclusions, func(i, j int) bool {
		if exclusions[i].Ecosystem != exclusions[j].Ecosystem {
			return exclusions[i].Ecosystem < exclusions[j].Ecosystem
		}
		if exclusions[i].Name != exclusions[j].Name {
			return exclusions[i].Name < exclusions[j].Name
		}
		if exclusions[i].Version != exclusions[j].Version {
			return exclusions[i].Version < exclusions[j].Version
		}
		return exclusions[i].Reason < exclusions[j].Reason
	})
	return coords, instances, exclusions
}

func firstNonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

// StartAudit begins an explicit, bounded OSV scan only when the authenticated actor presents an
// unexpired server-side consent record bound to this project, snapshot, evidence and approved coordinates.
func (s *Service) StartAudit(ctx context.Context, actorID, projectID, authoringMode string, req AuditRequest) (AuditRecord, error) {
	consent, err := s.requireAuditConsent(actorID, projectID, req)
	if err != nil {
		return AuditRecord{}, err
	}
	g, err := s.Build(ctx, projectID, authoringMode, consent.Revision)
	if err != nil {
		return AuditRecord{}, err
	}
	coords, instances, exclusions, err := s.validateConsentScope(consent, g)
	if err != nil {
		return AuditRecord{}, err
	}
	if len(coords) == 0 {
		return AuditRecord{}, &Error{Code: "no_eligible_coordinates", Detail: "No resolved public registry coordinates are eligible for an OSV scan.", Status: 422}
	}
	now := s.Now()
	scopeResolved := auditScopeResolved(g, consent.RootID)
	cacheKey := auditCacheKey(g, consent.RootID, coords, scopeResolved)
	s.scanMu.Lock()
	if activeID, ok := s.activeAudits[cacheKey]; ok {
		if rec, found := s.auditStore.get(activeID); found && rec.Status == "scanning" {
			s.scanMu.Unlock()
			return rec, nil
		}
	}
	s.scanMu.Unlock()
	if rec, ok := s.auditStore.reusableByKey(cacheKey, nowRFC3339(now)); ok {
		return s.applyAuditExpiry(rec, now), nil
	}
	id := newAuditID()
	record := AuditRecord{
		AuditSummary: AuditSummary{
			ID: id, ProjectID: projectID, Revision: g.Revision, TreeDigest: g.TreeDigest,
			SnapshotID: g.SnapshotID, Provider: "OSV", Status: "scanning",
			StartedAt: nowRFC3339(now), ExpiresAt: nowRFC3339(now.Add(s.auditTTL)),
			Queried: len(coords), Eligible: len(coords), Exclusions: exclusions,
			Skipped: len(exclusions),
		},
		Findings: []Finding{},
	}
	record.cacheKey = cacheKey
	s.auditStore.put(record)
	s.saveAuditRecord(record)
	s.scanMu.Lock()
	s.activeAudits[cacheKey] = id
	s.scanMu.Unlock()
	go s.runAudit(record, cacheKey, g, coords, instances, scopeResolved)
	return record, nil
}

func (st *auditStore) reusableByKey(cacheKey, nowRFC string) (AuditRecord, bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	for i := len(st.order) - 1; i >= 0; i-- {
		rec := st.byID[st.order[i]]
		if rec == nil || rec.cacheKey != cacheKey {
			continue
		}
		// Only completed audit results are reusable without a new explicit scan.
		// Failed/partial/stale records must be retried when the user explicitly requests it.
		if rec.Status == "completed" && rec.ExpiresAt > nowRFC {
			return cloneAuditRecord(*rec), true
		}
	}
	return AuditRecord{}, false
}

// cacheKey storage field lives in AuditSummary JSON-ignored extension.
// (Defined via helper below because AuditSummary is public.)

func (s *Service) runAudit(record AuditRecord, cacheKey string, g Graph, coords []PackageCoord, instances map[string][]string, scopeResolved bool) {
	defer func() {
		s.scanMu.Lock()
		if s.activeAudits[cacheKey] == record.ID {
			delete(s.activeAudits, cacheKey)
		}
		s.scanMu.Unlock()
	}()
	timeout := AuditScanTimeout
	scanCtx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	select {
	case s.scanSem <- struct{}{}:
		defer func() { <-s.scanSem }()
	case <-scanCtx.Done():
		record.Status = "failed"
		record.Error = &AuditError{Code: "scan_unavailable", Detail: "Scan queue wait timed out.", Retryable: true}
		s.finishAudit(record, cacheKey, g)
		return
	}

	resultsByCoord := make([]OSVBatchResult, len(coords))
	queryOK := make([]bool, len(coords))
	batchFailures := 0
	anySucceeded := false
	partialReason := ""
	for start := 0; start < len(coords); start += osvMaxBatchSize {
		end := start + osvMaxBatchSize
		if end > len(coords) {
			end = len(coords)
		}
		batch := coords[start:end]
		resp, err := s.osv.QueryBatch(scanCtx, batch)
		if err != nil {
			batchFailures++
			partialReason = classifyOSVError(err)
			continue
		}
		if len(resp.Results) != len(batch) {
			batchFailures++
			partialReason = "osv_incomplete_batch"
			continue
		}
		if strings.TrimSpace(resp.NextPageToken) != "" {
			partialReason = "osv_pagination_unresolved"
		}
		for i, res := range resp.Results {
			if strings.TrimSpace(res.NextPageToken) != "" {
				partialReason = "osv_pagination_unresolved"
				continue
			}
			resultsByCoord[start+i] = res
			queryOK[start+i] = true
			anySucceeded = true
		}
	}

	if !anySucceeded && batchFailures > 0 {
		record.Status = "failed"
		record.Failed = len(coords)
		record.Error = &AuditError{Code: "scan_unavailable", Detail: "OSV scan failed: " + partialReason, Retryable: true}
		record.CompletedAt = nowRFC3339(s.Now())
		record.AuditComplete = false
		s.finishAudit(record, cacheKey, g)
		return
	}

	// Collect unique advisory IDs with bounded detail lookup (max 2 concurrent).
	idsNeeded := map[string]bool{}
	for i, ok := range queryOK {
		if !ok {
			continue
		}
		for _, v := range resultsByCoord[i].Vulns {
			if advisoryIDPattern.MatchString(v.ID) {
				idsNeeded[v.ID] = true
			} else {
				partialReason = "osv_invalid_advisory_id"
			}
		}
	}
	idList := make([]string, 0, len(idsNeeded))
	for id := range idsNeeded {
		idList = append(idList, id)
	}
	sort.Strings(idList)
	details := map[string]OSVVuln{}
	detailFailed := map[string]bool{}
	if len(idList) > 0 {
		if len(idList) > 500 {
			partialReason = "osv_advisory_cap"
		}
		sem := make(chan struct{}, 2)
		var mu sync.Mutex
		var wg sync.WaitGroup
		for _, id := range idList {
			if len(details)+len(detailFailed) >= 500 {
				partialReason = "osv_advisory_cap"
				break
			}
			wg.Add(1)
			go func(advisoryID string) {
				defer wg.Done()
				select {
				case sem <- struct{}{}:
					defer func() { <-sem }()
				case <-scanCtx.Done():
					mu.Lock()
					detailFailed[advisoryID] = true
					mu.Unlock()
					return
				}
				vuln, err := s.osv.FetchVuln(scanCtx, advisoryID)
				mu.Lock()
				defer mu.Unlock()
				if err != nil {
					detailFailed[advisoryID] = true
					if partialReason == "" {
						partialReason = "osv_detail_failed"
					}
					return
				}
				details[advisoryID] = vuln
			}(id)
		}
		wg.Wait()
	}

	// Map coordinates back to instances and normalize findings, deduping alias-linked advisories per coordinate.
	instByNodeID := map[string]Node{}
	for _, n := range g.Nodes {
		instByNodeID[n.InstanceID] = n
	}
	coordInstances := func(coord PackageCoord) []FindingRef {
		key := coord.Ecosystem + "|" + coord.Name + "|" + coord.Version
		refs := make([]FindingRef, 0, len(instances[key]))
		for _, nodeID := range instances[key] {
			n := instByNodeID[nodeID]
			refs = append(refs, FindingRef{
				NodeID: nodeID, RootID: n.RootID, Name: n.Name, Version: n.Version, Ecosystem: n.Ecosystem,
			})
		}
		sort.SliceStable(refs, func(i, j int) bool { return refs[i].NodeID < refs[j].NodeID })
		return refs
	}

	var allFindings []Finding
	for i, coord := range coords {
		if !queryOK[i] {
			continue
		}
		refs := coordInstances(coord)
		perCoord := make([]Finding, 0)
		for _, vref := range resultsByCoord[i].Vulns {
			if detailFailed[vref.ID] {
				continue
			}
			detail, ok := details[vref.ID]
			if !ok {
				continue
			}
			if strings.TrimSpace(detail.Withdrawn) != "" {
				continue // withdrawn advisories are excluded from active findings
			}
			f := NormalizeOSVVuln(detail, coord)
			f.Instances = refs
			f.AdvisoryIDs = []string{detail.ID}
			perCoord = append(perCoord, f)
		}
		allFindings = append(allFindings, mergeAliasFindings(perCoord)...)
	}
	if len(allFindings) > auditMaxFindings {
		allFindings = allFindings[:auditMaxFindings]
		partialReason = "finding_limit"
	}
	sort.SliceStable(allFindings, func(i, j int) bool {
		if severityRank(allFindings[i].Severity) != severityRank(allFindings[j].Severity) {
			return severityRank(allFindings[i].Severity) > severityRank(allFindings[j].Severity)
		}
		if allFindings[i].AdvisoryID != allFindings[j].AdvisoryID {
			return allFindings[i].AdvisoryID < allFindings[j].AdvisoryID
		}
		if allFindings[i].Package.Name != allFindings[j].Package.Name {
			return allFindings[i].Package.Name < allFindings[j].Package.Name
		}
		return allFindings[i].Package.Version < allFindings[j].Package.Version
	})

	succeeded, failed := 0, 0
	for i := range coords {
		if !queryOK[i] {
			failed++
			continue
		}
		okCoord := true
		for _, vref := range resultsByCoord[i].Vulns {
			if detailFailed[vref.ID] {
				okCoord = false
			}
		}
		if okCoord {
			succeeded++
		} else {
			failed++
		}
	}

	record.Findings = allFindings
	record.Succeeded = succeeded
	record.Failed = failed
	record.Queried = len(coords)
	for _, f := range allFindings {
		record.FindingCount += len(f.Instances)
	}
	affected := map[string]bool{}
	advisories := map[string]bool{}
	for _, f := range allFindings {
		advisories[f.AdvisoryID] = true
		for _, inst := range f.Instances {
			affected[inst.NodeID] = true
		}
	}
	record.AffectedInstances = len(affected)
	record.DistinctAdvisories = len(advisories)
	record.CompletedAt = nowRFC3339(s.Now())
	record.ExpiresAt = nowRFC3339(s.Now().Add(s.auditTTL))
	coverageIncomplete := len(record.Exclusions) > 0 || !scopeResolved || failed > 0 || batchFailures > 0 || partialReason != "" || succeeded != len(coords)
	record.AuditComplete = !coverageIncomplete
	switch {
	case len(coords) == succeeded && succeeded > 0 && !coverageIncomplete:
		record.Status = "completed"
		record.Error = nil
		record.Retryable = false
	case succeeded > 0 || len(allFindings) > 0:
		record.Status = "partial"
		code := "scan_partial"
		detail := "OSV scan covered only part of the resolved dependency scope."
		if partialReason != "" {
			detail = "OSV scan was partial (" + partialReason + ")."
		}
		if batchFailures > 0 && succeeded == 0 {
			detail = "OSV scan failed for some batches."
		}
		record.Error = &AuditError{Code: code, Detail: detail, Retryable: true}
		record.Retryable = true
	case failed > 0:
		record.Status = "failed"
		record.Error = &AuditError{Code: "scan_unavailable", Detail: "OSV scan failed: " + firstNonEmpty(partialReason, "no coordinates completed"), Retryable: true}
		record.Retryable = true
	default:
		record.Status = "partial"
		record.Error = &AuditError{Code: "scan_partial", Detail: "No coordinates were completed by the OSV scan.", Retryable: true}
		record.Retryable = true
	}
	if scanCtx.Err() != nil && record.Status != "completed" {
		if errors.Is(scanCtx.Err(), context.DeadlineExceeded) {
			record.Error = &AuditError{Code: "scan_timeout", Detail: "OSV scan exceeded the 30 second deadline; partial results retained.", Retryable: true}
			if succeeded == 0 {
				record.Status = "failed"
			}
		}
	}
	s.finishAudit(record, cacheKey, g)
}

func classifyOSVError(err error) string {
	if err == nil {
		return ""
	}
	msg := err.Error()
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return "osv_timeout"
	case strings.Contains(msg, "osv_http_429"):
		return "osv_rate_limited"
	case strings.Contains(msg, "osv_http_5"):
		return "osv_unavailable"
	case strings.Contains(msg, "osv_http_"):
		return "osv_http_error"
	case strings.Contains(msg, "osv_invalid_json"):
		return "osv_invalid_response"
	default:
		return "osv_unavailable"
	}
}

func (s *Service) finishAudit(record AuditRecord, cacheKey string, g Graph) {
	record.AuditComplete = record.Status == "completed"
	record.cacheKey = cacheKey
	if record.Error == nil {
		record.Retryable = false
	}
	s.auditStore.put(record)
	s.saveAuditRecord(record)
}

func severityRank(sev string) int {
	switch sev {
	case "critical":
		return 5
	case "high":
		return 4
	case "moderate":
		return 3
	case "low":
		return 2
	case "unknown":
		return 1
	default:
		return 0
	}
}

func mergeAliasFindings(findings []Finding) []Finding {
	if len(findings) <= 1 {
		return findings
	}
	parent := make([]int, len(findings))
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(i int) int {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	union := func(a, b int) {
		ra, rb := find(a), find(b)
		if ra != rb {
			parent[rb] = ra
		}
	}
	aliases := make([]map[string]bool, len(findings))
	for i, f := range findings {
		aliases[i] = map[string]bool{f.AdvisoryID: true}
		for _, a := range f.Aliases {
			aliases[i][a] = true
		}
		for _, a := range f.AdvisoryIDs {
			aliases[i][a] = true
		}
	}
	for i := range findings {
		for j := i + 1; j < len(findings); j++ {
			for a := range aliases[i] {
				if aliases[j][a] {
					union(i, j)
					break
				}
			}
		}
	}
	groups := map[int][]Finding{}
	order := []int{}
	for i := range findings {
		r := find(i)
		if _, ok := groups[r]; !ok {
			order = append(order, r)
		}
		groups[r] = append(groups[r], findings[i])
	}
	out := make([]Finding, 0, len(groups))
	for _, r := range order {
		group := groups[r]
		merged := group[0]
		ids := map[string]bool{}
		aliasSet := map[string]bool{}
		for _, f := range group {
			ids[f.AdvisoryID] = true
			for _, id := range f.AdvisoryIDs {
				ids[id] = true
			}
			for _, a := range f.Aliases {
				aliasSet[a] = true
			}
			if severityRank(f.Severity) > severityRank(merged.Severity) {
				merged.Severity = f.Severity
				merged.CVSSScore = f.CVSSScore
			}
			merged.FixedVersions = uniqueSortedStrings(append(merged.FixedVersions, f.FixedVersions...))
			if f.AffectedRange != "" && merged.AffectedRange == "" {
				merged.AffectedRange = f.AffectedRange
			}
			merged.Summary = firstNonEmpty(merged.Summary, f.Summary)
		}
		for _, a := range merged.Aliases {
			aliasSet[a] = true
		}
		for _, id := range merged.AdvisoryIDs {
			ids[id] = true
		}
		merged.AdvisoryIDs = sortedSet(ids)
		if len(merged.AdvisoryIDs) > 0 {
			merged.AdvisoryID = merged.AdvisoryIDs[0]
		}
		merged.Aliases = sortedSet(aliasSet)
		out = append(out, merged)
	}
	return out
}

func sortedSet(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func (s *Service) applyAuditExpiry(rec AuditRecord, now time.Time) AuditRecord {
	if rec.Status == "completed" || rec.Status == "partial" || rec.Status == "failed" {
		if rec.ExpiresAt != "" {
			if exp, err := time.Parse(time.RFC3339, rec.ExpiresAt); err == nil && now.After(exp) {
				rec.Status = "stale"
			}
		}
	}
	return rec
}

// GetAudit returns a stored audit record for the given authorized project, with TTL-based stale status.
func (s *Service) GetAudit(projectID, id string) (AuditRecord, error) {
	if id == "" {
		return AuditRecord{}, &Error{Code: "not_found", Detail: "Audit record not found.", Status: 404}
	}
	rec, ok := s.auditStore.get(id)
	if !ok {
		rec, ok = s.loadAuditRecord(projectID, id)
		if !ok {
			return AuditRecord{}, &Error{Code: "not_found", Detail: "Audit record not found.", Status: 404}
		}
		s.auditStore.put(rec)
	}
	if rec.ProjectID != projectID {
		return AuditRecord{}, &Error{Code: "not_found", Detail: "Audit record not found.", Status: 404}
	}
	return s.applyAuditExpiry(rec, s.Now()), nil
}

// LatestAudit returns the newest terminal audit record for a project (optionally matching revision/digest).
func (s *Service) LatestAudit(projectID string, revision int64, treeDigest string) *AuditRecord {
	now := s.Now()
	if rec := s.auditStore.latestForRevision(projectID, revision, treeDigest); rec != nil {
		expired := s.applyAuditExpiry(*rec, now)
		return &expired
	}
	recs := s.loadAllAudits(projectID)
	var latest *AuditRecord
	for i := range recs {
		rec := recs[i]
		if rec.Revision != revision || (treeDigest != "" && rec.TreeDigest != treeDigest) || rec.Status == "scanning" {
			continue
		}
		if latest == nil || rec.StartedAt > latest.StartedAt || (rec.StartedAt == latest.StartedAt && rec.ID > latest.ID) {
			cp := cloneAuditRecord(rec)
			latest = &cp
		}
	}
	if latest == nil {
		return nil
	}
	expired := s.applyAuditExpiry(*latest, now)
	return &expired
}
