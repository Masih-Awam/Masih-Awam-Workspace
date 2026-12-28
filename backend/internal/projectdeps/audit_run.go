package projectdeps

import (
	"context"
	"errors"
	"sort"
	"strings"
	"sync"
)

const auditMaxAdvisoryLookups = 500

func (s *Service) runAudit(record AuditRecord, cacheKey string, g Graph, coords []PackageCoord, instances map[string][]string, scopeResolved bool, slotAcquired bool) {
	timeout := s.scanTimeout
	if timeout <= 0 {
		timeout = AuditScanTimeout
	}
	scanCtx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	if !slotAcquired {
		select {
		case s.scanSem <- struct{}{}:
			slotAcquired = true
			s.scanMu.Lock()
			if s.pendingScans > 0 {
				s.pendingScans--
			}
			s.scanMu.Unlock()
		case <-scanCtx.Done():
			s.scanMu.Lock()
			if s.pendingScans > 0 {
				s.pendingScans--
			}
			s.scanMu.Unlock()
			record.Status = "failed"
			record.Retryable = true
			record.Error = &AuditError{Code: "scan_timeout", Detail: "Audit queue wait timed out before an OSV scan slot became available; retry after in-flight scans complete.", Retryable: true}
			record.CompletedAt = nowRFC3339(s.Now())
			record.AuditComplete = false
			s.finishAudit(record, cacheKey, g)
			return
		}
	}
	defer func() { <-s.scanSem }()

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
		record.Retryable = true
		if errors.Is(scanCtx.Err(), context.DeadlineExceeded) {
			record.Error = &AuditError{Code: "scan_timeout", Detail: "OSV scan exceeded the scan deadline; no coordinates completed.", Retryable: true}
		} else {
			record.Error = &AuditError{Code: "scan_unavailable", Detail: "OSV scan failed: " + partialReason, Retryable: true}
		}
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
	lookupIDs := idList
	if len(lookupIDs) > auditMaxAdvisoryLookups {
		lookupIDs = lookupIDs[:auditMaxAdvisoryLookups]
		partialReason = "osv_advisory_cap"
	}
	details := map[string]OSVVuln{}
	detailFailed := map[string]bool{}
	if len(lookupIDs) > 0 {
		sem := make(chan struct{}, 2)
		var mu sync.Mutex
		var wg sync.WaitGroup
		for _, id := range lookupIDs {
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
				if err != nil {
					detailFailed[advisoryID] = true
				} else {
					details[advisoryID] = vuln
				}
				mu.Unlock()
			}(id)
		}
		wg.Wait()
		if len(detailFailed) > 0 && partialReason == "" {
			partialReason = "osv_detail_failed"
		}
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
			record.Error = &AuditError{Code: "scan_timeout", Detail: "OSV scan exceeded the scan deadline; partial results retained.", Retryable: true}
			record.Retryable = true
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
	if record.Error != nil {
		record.Retryable = record.Error.Retryable
	} else {
		record.Retryable = false
	}
	saved := s.saveAuditRecord(record) == nil
	if !saved {
		record.Status = "failed"
		record.AuditComplete = false
		record.Retryable = true
		record.Error = &AuditError{Code: "audit_persist_failed", Detail: "Audit result could not be persisted durably; the scan was not recorded as complete.", Retryable: true}
	}
	s.scanMu.Lock()
	s.auditStore.put(record)
	if s.activeAudits[cacheKey] == record.ID {
		delete(s.activeAudits, cacheKey)
	}
	s.scanMu.Unlock()
	if saved {
		s.publishDependenciesUpdated(record.ProjectID, "http")
	}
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
