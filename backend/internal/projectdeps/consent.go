package projectdeps

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	auditConsentTTL              = 10 * time.Minute
	auditConsentRecordLimit      = 256
	auditPreviewPageSize         = 50
	auditPreviewExclusionLimit   = 100
	AuditConsentScopeAllEligible = "all_eligible"
)

// AuditConsentRequest asks the server to bind a user-approved disclosure record to the exact snapshot and scope.
type AuditConsentRequest struct {
	Revision      int64  `json:"revision"`
	RootID        string `json:"rootId,omitempty"`
	Scope         string `json:"scope"`
	EligibleCount int    `json:"eligibleCount"`
	ScopeDigest   string `json:"scopeDigest"`
}

// AuditConsentRecord is the server-side consent binding returned to the authenticated user.
type AuditConsentRecord struct {
	ID            string `json:"id"`
	ProjectID     string `json:"projectId"`
	Revision      int64  `json:"revision"`
	TreeDigest    string `json:"treeDigest"`
	SnapshotID    string `json:"snapshotId"`
	RootID        string `json:"rootId,omitempty"`
	Scope         string `json:"scope"`
	EligibleCount int    `json:"eligibleCount"`
	ScopeDigest   string `json:"scopeDigest"`
	CreatedAt     string `json:"createdAt"`
	ExpiresAt     string `json:"expiresAt"`

	actorID     string
	snapshotKey string
	coordinates []PackageCoord
	expiresAt   time.Time
}

// AuditPreview is a paginated complete preview of the eligible public coordinates and exclusions.
type AuditPreview struct {
	ProjectID           string           `json:"projectId"`
	Revision            int64            `json:"revision"`
	TreeDigest          string           `json:"treeDigest"`
	SnapshotID          string           `json:"snapshotId"`
	RootID              string           `json:"rootId,omitempty"`
	Scope               string           `json:"scope"`
	ScopeDigest         string           `json:"scopeDigest"`
	Eligible            int              `json:"eligible"`
	Coordinates         []PackageCoord   `json:"coordinates"`
	Page                int              `json:"page"`
	PageSize            int              `json:"pageSize"`
	HasMore             bool             `json:"hasMore"`
	NextCursor          string           `json:"nextCursor,omitempty"`
	Exclusions          []AuditExclusion `json:"exclusions"`
	ExcludedCount       int              `json:"excludedCount"`
	ExclusionsTruncated bool             `json:"exclusionsTruncated"`
	Destination         string           `json:"destination"`
}

// PreviewAuditConsent returns a bounded page of the complete disclosure preview for the exact snapshot/root.
func (s *Service) PreviewAuditConsent(ctx context.Context, projectID, authoringMode string, revision int64, rootID string, page int) (AuditPreview, error) {
	if page < 1 {
		return AuditPreview{}, &Error{Code: "invalid_cursor", Detail: "Preview page must be a positive integer.", Status: 400}
	}
	rootID = strings.TrimSpace(rootID)
	g, err := s.Build(ctx, projectID, authoringMode, revision)
	if err != nil {
		return AuditPreview{}, err
	}
	coords, _, exclusions := collectAuditCoordinates(g, rootID, nil)
	snapshotKey := consentSnapshotKey(g, rootID)
	scopeDigest := auditConsentScopeDigest(snapshotKey, coords)
	total := len(coords)
	maxPage := 1
	if total > 0 {
		maxPage = (total + auditPreviewPageSize - 1) / auditPreviewPageSize
	}
	if page > maxPage {
		return AuditPreview{}, &Error{
			Code:   "invalid_cursor",
			Detail: "Preview page " + strconv.Itoa(page) + " is out of range; eligible coordinate pages end at " + strconv.Itoa(maxPage) + ".",
			Status: 400,
		}
	}
	start := (page - 1) * auditPreviewPageSize
	end := start + auditPreviewPageSize
	if end > total {
		end = total
	}
	pageCoords := append([]PackageCoord{}, coords[start:end]...)
	exclusionsShown := exclusions
	truncated := false
	if len(exclusionsShown) > auditPreviewExclusionLimit {
		exclusionsShown = exclusionsShown[:auditPreviewExclusionLimit]
		truncated = true
	}
	out := AuditPreview{
		ProjectID: projectID, Revision: g.Revision, TreeDigest: g.TreeDigest, SnapshotID: g.SnapshotID,
		RootID: rootID, Scope: AuditConsentScopeAllEligible, ScopeDigest: scopeDigest,
		Eligible: total, Coordinates: pageCoords, Page: page, PageSize: auditPreviewPageSize,
		HasMore: end < total, Exclusions: append([]AuditExclusion{}, exclusionsShown...),
		ExcludedCount: len(exclusions), ExclusionsTruncated: truncated, Destination: "api.osv.dev",
	}
	if out.HasMore {
		out.NextCursor = formatRevision(int64(page + 1))
	}
	return out, nil
}

// CreateAuditConsent stores an explicit authenticated user approval bound to actor, project, snapshot, evidence and exact scope.
func (s *Service) CreateAuditConsent(ctx context.Context, actorID, projectID, authoringMode string, req AuditConsentRequest) (AuditConsentRecord, error) {
	actorID = strings.TrimSpace(actorID)
	if actorID == "" {
		return AuditConsentRecord{}, &Error{Code: "consent_actor_required", Detail: "An authenticated user identity is required to approve OSV disclosure.", Status: 401}
	}
	if strings.TrimSpace(req.Scope) != AuditConsentScopeAllEligible {
		return AuditConsentRecord{}, &Error{Code: "invalid_scope", Detail: "Only the explicit all_eligible reviewed scope is supported.", Status: 422}
	}
	rootID := strings.TrimSpace(req.RootID)
	g, err := s.Build(ctx, projectID, authoringMode, req.Revision)
	if err != nil {
		return AuditConsentRecord{}, err
	}
	coords, _, _ := collectAuditCoordinates(g, rootID, nil)
	if len(coords) == 0 {
		return AuditConsentRecord{}, &Error{Code: "no_eligible_coordinates", Detail: "No resolved public registry coordinates are eligible for an OSV scan.", Status: 422}
	}
	snapshotKey := consentSnapshotKey(g, rootID)
	scopeDigest := auditConsentScopeDigest(snapshotKey, coords)
	if req.EligibleCount != len(coords) || strings.TrimSpace(req.ScopeDigest) != scopeDigest {
		return AuditConsentRecord{}, &Error{
			Code:   "consent_scope_changed",
			Detail: "The reviewed disclosure scope changed since preview. Review the current eligible coordinates before scanning.",
			Status: 409,
		}
	}
	now := s.Now()
	id := newConsentID()
	rec := AuditConsentRecord{
		ID: id, ProjectID: projectID, Revision: g.Revision, TreeDigest: g.TreeDigest,
		SnapshotID: g.SnapshotID, RootID: rootID, Scope: AuditConsentScopeAllEligible,
		EligibleCount: len(coords), ScopeDigest: scopeDigest,
		CreatedAt: nowRFC3339(now), ExpiresAt: nowRFC3339(now.Add(auditConsentTTL)),
		actorID: actorID, snapshotKey: snapshotKey,
		coordinates: append([]PackageCoord{}, coords...), expiresAt: now.Add(auditConsentTTL),
	}
	s.consentMu.Lock()
	if s.consents == nil {
		s.consents = map[string]*AuditConsentRecord{}
	}
	s.pruneConsentsLocked(now)
	s.consents[id] = &rec
	s.pruneConsentLimitLocked()
	s.consentMu.Unlock()
	return rec, nil
}

func newConsentID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "consent_" + shortHash(time.Now().UTC().String())
	}
	return "consent_" + hex.EncodeToString(b)
}

func (s *Service) pruneConsentsLocked(now time.Time) {
	for id, rec := range s.consents {
		if rec == nil || !now.Before(rec.expiresAt) {
			delete(s.consents, id)
		}
	}
}

func (s *Service) pruneConsentLimitLocked() {
	for len(s.consents) > auditConsentRecordLimit {
		var oldestID string
		var oldest time.Time
		for id, rec := range s.consents {
			if rec == nil || oldestID == "" || rec.expiresAt.Before(oldest) {
				oldestID, oldest = id, rec.expiresAt
			}
		}
		if oldestID == "" {
			return
		}
		delete(s.consents, oldestID)
	}
}

// requireAuditConsent validates the user-approved consent record before any scan can start.
func (s *Service) requireAuditConsent(actorID, projectID string, req AuditRequest) (AuditConsentRecord, error) {
	actorID = strings.TrimSpace(actorID)
	if strings.TrimSpace(req.ConsentID) == "" {
		return AuditConsentRecord{}, &Error{
			Code:   "consent_required",
			Detail: "An explicit user-approved consentId from the Workspace Dependencies dialog is required before sending coordinates to OSV. confirm=true alone is not sufficient.",
			Status: 400,
		}
	}
	if actorID == "" {
		return AuditConsentRecord{}, &Error{Code: "consent_actor_required", Detail: "An authenticated user identity is required to approve OSV disclosure.", Status: 401}
	}
	if !req.Confirm {
		return AuditConsentRecord{}, &Error{Code: "consent_required", Detail: "Explicit confirmation is required with the approved consent record.", Status: 400}
	}
	if len(req.Coordinates) > 0 {
		return AuditConsentRecord{}, &Error{
			Code:   "consent_scope_changed",
			Detail: "Coordinates cannot be added or changed at scan start; approve a new disclosure preview instead.",
			Status: 409,
		}
	}
	now := s.Now()
	s.consentMu.Lock()
	rec, ok := s.consents[strings.TrimSpace(req.ConsentID)]
	var copyRec AuditConsentRecord
	if ok && rec != nil {
		if !now.Before(rec.expiresAt) {
			delete(s.consents, rec.ID)
			ok = false
			s.consentMu.Unlock()
			return AuditConsentRecord{}, &Error{Code: "consent_expired", Detail: "The approved disclosure consent expired; review the scope and approve again.", Status: 409}
		}
		copyRec = *rec
		copyRec.coordinates = append([]PackageCoord{}, rec.coordinates...)
	}
	s.consentMu.Unlock()
	if !ok {
		return AuditConsentRecord{}, &Error{Code: "consent_required", Detail: "The approved disclosure consent record was not found or is no longer valid.", Status: 400}
	}
	if copyRec.ProjectID != projectID {
		return AuditConsentRecord{}, &Error{Code: "consent_project_mismatch", Detail: "The approved disclosure consent belongs to a different project.", Status: 403}
	}
	if copyRec.actorID != actorID {
		return AuditConsentRecord{}, &Error{Code: "consent_actor_mismatch", Detail: "The approved disclosure consent belongs to a different authenticated user.", Status: 403}
	}
	if req.Revision != 0 && req.Revision != copyRec.Revision {
		return AuditConsentRecord{}, &Error{Code: "consent_scope_changed", Detail: "The requested revision differs from the approved disclosure snapshot.", Status: 409}
	}
	if strings.TrimSpace(req.RootID) != strings.TrimSpace(copyRec.RootID) {
		return AuditConsentRecord{}, &Error{Code: "consent_scope_changed", Detail: "The requested root differs from the approved disclosure scope.", Status: 409}
	}
	copyRec.RootID = strings.TrimSpace(copyRec.RootID)
	return copyRec, nil
}

func (s *Service) validateConsentScope(rec AuditConsentRecord, g Graph) ([]PackageCoord, map[string][]string, []AuditExclusion, error) {
	if g.ProjectID != rec.ProjectID || g.Revision != rec.Revision || g.TreeDigest != rec.TreeDigest || g.SnapshotID != rec.SnapshotID {
		return nil, nil, nil, &Error{Code: "consent_scope_changed", Detail: "The source snapshot changed after disclosure approval; review the current scope and approve again.", Status: 409}
	}
	rootID := strings.TrimSpace(rec.RootID)
	snapshotKey := consentSnapshotKey(g, rootID)
	if snapshotKey != rec.snapshotKey {
		return nil, nil, nil, &Error{Code: "consent_scope_changed", Detail: "Resolution evidence or scope changed after disclosure approval; review the current scope and approve again.", Status: 409}
	}
	coords, instances, exclusions := collectAuditCoordinates(g, rootID, nil)
	scopeDigest := auditConsentScopeDigest(snapshotKey, coords)
	if scopeDigest != rec.ScopeDigest || len(coords) != rec.EligibleCount || !sameCoordinates(coords, rec.coordinates) {
		return nil, nil, nil, &Error{Code: "consent_scope_changed", Detail: "The approved public coordinate scope changed; review the current scope and approve again.", Status: 409}
	}
	return coords, instances, exclusions, nil
}

func sameCoordinates(a, b []PackageCoord) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func consentSnapshotKey(g Graph, rootID string) string {
	return strings.Join([]string{
		g.ProjectID, g.SnapshotID, formatRevision(g.Revision), g.TreeDigest,
		evidenceIdentity(g), strings.TrimSpace(rootID),
	}, "|")
}

// auditScopeDigestForRoot computes the exact all_eligible scope digest from the actual graph and selected root.
func auditScopeDigestForRoot(g Graph, rootID string) string {
	rootID = strings.TrimSpace(rootID)
	coords, _, _ := collectAuditCoordinates(g, rootID, nil)
	return auditConsentScopeDigest(consentSnapshotKey(g, rootID), coords)
}

func evidenceIdentity(g Graph) string {
	if len(g.Evidence) == 0 {
		return "no-evidence"
	}
	items := make([]string, 0, len(g.Evidence))
	for _, ev := range g.Evidence {
		items = append(items, ev.ID+"|"+ev.Digest+"|"+formatRevision(ev.Revision)+"|"+ev.TreeDigest)
	}
	sort.Strings(items)
	return digestHex([]byte(strings.Join(items, "\n")))
}

func auditConsentScopeDigest(snapshotKey string, coords []PackageCoord) string {
	sorted := append([]PackageCoord{}, coords...)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].Ecosystem != sorted[j].Ecosystem {
			return sorted[i].Ecosystem < sorted[j].Ecosystem
		}
		if sorted[i].Name != sorted[j].Name {
			return sorted[i].Name < sorted[j].Name
		}
		return sorted[i].Version < sorted[j].Version
	})
	var b strings.Builder
	b.WriteString(snapshotKey)
	b.WriteString("\n")
	for _, c := range sorted {
		b.WriteString(c.Ecosystem)
		b.WriteByte('|')
		b.WriteString(c.Name)
		b.WriteByte('|')
		b.WriteString(c.Version)
		b.WriteByte('\n')
	}
	return digestHex([]byte(b.String()))
}

func (s *Service) deleteProjectConsents(projectID string) {
	s.consentMu.Lock()
	defer s.consentMu.Unlock()
	for id, rec := range s.consents {
		if rec != nil && rec.ProjectID == projectID {
			delete(s.consents, id)
		}
	}
}

func auditCacheKey(g Graph, rootID string, coords []PackageCoord, scopeResolved bool, scopeDigest string) string {
	raw, _ := json.Marshal(coords)
	return g.SnapshotID + "|" + strings.TrimSpace(rootID) + "|" + strconv.FormatBool(scopeResolved) + "|" +
		evidenceIdentity(g) + "|" + scopeDigest + "|" + digestHex(raw)
}

// auditScopeResolved reports whether the selected audit scope is fully resolved, independent of unrelated roots.
func auditScopeResolved(g Graph, rootID string) bool {
	rootID = strings.TrimSpace(rootID)
	if rootID == "" {
		return g.Coverage.Completeness == CompletenessResolved
	}
	for _, r := range g.Roots {
		if r.RootID == rootID {
			return r.Completeness == CompletenessResolved
		}
	}
	return false
}
