package projectdeps

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	AuditTTLDefault         = 24 * time.Hour
	AuditScanTimeout        = 30 * time.Second
	auditRecordLimit        = 200
	auditPersistLimit       = 50
	auditMaxFindings        = 2000
	auditMaxConcurrentScans = 2
	auditMaxPendingScans    = 4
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

type auditScopeIdentity struct {
	projectID   string
	revision    int64
	treeDigest  string
	snapshotID  string
	rootID      string
	scopeDigest string
}

func (id auditScopeIdentity) valid() bool {
	return id.projectID != "" && id.treeDigest != "" && id.snapshotID != "" && id.scopeDigest != "" && id.rootID == strings.TrimSpace(id.rootID)
}

func (id auditScopeIdentity) matches(rec *AuditRecord) bool {
	if rec == nil || !id.valid() {
		return false
	}
	if rec.ProjectID != id.projectID || rec.Revision != id.revision {
		return false
	}
	if rec.TreeDigest == "" || rec.TreeDigest != id.treeDigest {
		return false
	}
	if rec.SnapshotID == "" || rec.SnapshotID != id.snapshotID {
		return false
	}
	if strings.TrimSpace(rec.RootID) != id.rootID {
		return false
	}
	if rec.Scope != AuditConsentScopeAllEligible {
		return false
	}
	return rec.ScopeDigest != "" && rec.ScopeDigest == id.scopeDigest
}

func auditRecordNewer(candidate, current *AuditRecord) bool {
	if current == nil {
		return true
	}
	if candidate.StartedAt != current.StartedAt {
		return candidate.StartedAt > current.StartedAt
	}
	if candidate.CompletedAt != current.CompletedAt {
		if candidate.CompletedAt == "" {
			return false
		}
		if current.CompletedAt == "" {
			return true
		}
		return candidate.CompletedAt > current.CompletedAt
	}
	if candidate.Status != current.Status {
		if candidate.Status == "scanning" {
			return false
		}
		if current.Status == "scanning" {
			return true
		}
	}
	return candidate.ID > current.ID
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
		if auditRecordNewer(rec, latest) {
			cp := cloneAuditRecord(*rec)
			latest = &cp
		}
	}
	return latest
}

func (st *auditStore) latestForScope(id auditScopeIdentity) *AuditRecord {
	st.mu.Lock()
	defer st.mu.Unlock()
	var latest *AuditRecord
	for _, auditID := range st.order {
		rec := st.byID[auditID]
		if !id.matches(rec) {
			continue
		}
		if auditRecordNewer(rec, latest) {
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
	rootID = strings.TrimSpace(rootID)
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
	rootID = strings.TrimSpace(rootID)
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
	rootID := strings.TrimSpace(consent.RootID)
	scopeDigest := auditScopeDigestForRoot(g, rootID)
	if scopeDigest != consent.ScopeDigest {
		return AuditRecord{}, &Error{Code: "consent_scope_changed", Detail: "The approved public coordinate scope changed; review the current scope and approve again.", Status: 409}
	}
	scopeResolved := auditScopeResolved(g, rootID)
	cacheKey := auditCacheKey(g, rootID, coords, scopeResolved, scopeDigest)
	s.scanMu.Lock()
	if activeID, ok := s.activeAudits[cacheKey]; ok {
		if rec, found := s.auditStore.get(activeID); found && rec.Status == "scanning" {
			s.scanMu.Unlock()
			return rec, nil
		}
		delete(s.activeAudits, cacheKey)
	}
	if rec, ok := s.auditStore.reusableByKey(cacheKey, nowRFC3339(now)); ok {
		s.scanMu.Unlock()
		return s.applyAuditExpiry(rec, now), nil
	}
	slotAcquired := false
	select {
	case s.scanSem <- struct{}{}:
		slotAcquired = true
	default:
		if s.pendingScans >= s.scanMaxPending {
			s.scanMu.Unlock()
			return AuditRecord{}, &Error{
				Code:      "scan_queue_full",
				Detail:    "OSV scan queue is full; wait for an in-flight scan to finish, then retry the approved scope.",
				Status:    429,
				Retryable: true,
			}
		}
		s.pendingScans++
	}
	id := newAuditID()
	record := AuditRecord{
		AuditSummary: AuditSummary{
			ID: id, ProjectID: projectID, Revision: g.Revision, TreeDigest: g.TreeDigest,
			SnapshotID: g.SnapshotID, RootID: rootID, Scope: AuditConsentScopeAllEligible, ScopeDigest: scopeDigest,
			Provider: "OSV", Status: "scanning",
			StartedAt: nowRFC3339(now), ExpiresAt: nowRFC3339(now.Add(s.auditTTL)),
			Queried: len(coords), Eligible: len(coords), Exclusions: exclusions,
			Skipped: len(exclusions),
		},
		Findings: []Finding{},
	}
	record.cacheKey = cacheKey
	if persistErr := s.saveAuditRecord(record); persistErr != nil {
		if slotAcquired {
			<-s.scanSem
		} else if s.pendingScans > 0 {
			s.pendingScans--
		}
		s.scanMu.Unlock()
		return AuditRecord{}, &Error{Code: "audit_persist_failed", Detail: "Audit state could not be persisted; no scan was started.", Status: 500}
	}
	s.auditStore.put(record)
	s.activeAudits[cacheKey] = id
	s.scanMu.Unlock()
	s.publishDependenciesUpdated(projectID, "http")
	go s.runAudit(record, cacheKey, g, coords, instances, scopeResolved, slotAcquired)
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
	mem, memOK := s.auditStore.get(id)
	disk, diskOK := s.loadAuditRecord(projectID, id)
	switch {
	case diskOK && memOK:
		if auditRecordNewer(&disk, &mem) {
			s.auditStore.put(disk)
			mem = disk
		}
	case diskOK:
		s.auditStore.put(disk)
		mem, memOK = disk, true
	}
	if !memOK || mem.ProjectID != projectID {
		return AuditRecord{}, &Error{Code: "not_found", Detail: "Audit record not found.", Status: 404}
	}
	return s.applyAuditExpiry(mem, s.Now()), nil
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
		if auditRecordNewer(&rec, latest) {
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

// LatestAuditForScope returns the newest audit (including a matching active scanning record)
// whose persisted scope identity exactly matches the requested project, revision, tree digest,
// snapshot, trimmed root and computed all_eligible scope digest.
// Legacy records without scope metadata never match.
func (s *Service) LatestAuditForScope(projectID string, revision int64, treeDigest, snapshotID, rootID, scopeDigest string) *AuditRecord {
	id := auditScopeIdentity{
		projectID: projectID, revision: revision, treeDigest: treeDigest,
		snapshotID: snapshotID, rootID: strings.TrimSpace(rootID), scopeDigest: scopeDigest,
	}
	if !id.valid() {
		return nil
	}
	latest := s.auditStore.latestForScope(id)
	recs := s.loadAllAudits(projectID)
	for i := range recs {
		rec := &recs[i]
		if !id.matches(rec) {
			continue
		}
		if auditRecordNewer(rec, latest) {
			cp := cloneAuditRecord(*rec)
			latest = &cp
		}
	}
	if latest == nil {
		return nil
	}
	expired := s.applyAuditExpiry(*latest, s.Now())
	return &expired
}
