package projectdeps

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func twoEqualRootFiles() map[string]string {
	return map[string]string{
		"package.json":          `{"name":"root-app","dependencies":{"pkg-a":"^1.0.0"}}`,
		"package-lock.json":     `{"lockfileVersion":3,"packages":{"node_modules/pkg-a":{"version":"1.0.0","resolved":"https://registry.npmjs.org/pkg-a/-/pkg-a-1.0.0.tgz"}}}`,
		"svc/package.json":      `{"name":"svc-app","dependencies":{"pkg-b":"^1.0.0"}}`,
		"svc/package-lock.json": `{"lockfileVersion":3,"packages":{"node_modules/pkg-b":{"version":"1.0.0","resolved":"https://registry.npmjs.org/pkg-b/-/pkg-b-1.0.0.tgz"}}}`,
	}
}

func waitForPersistedAudit(t *testing.T, svc *Service, projectID, id string) AuditRecord {
	t.Helper()
	path := filepath.Join(svc.auditDir(projectID), id+".json")
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		raw, err := os.ReadFile(path)
		if err == nil {
			var rec AuditRecord
			if json.Unmarshal(raw, &rec) == nil && rec.ID == id {
				return rec
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("persisted audit %s was not readable at %s", id, path)
	return AuditRecord{}
}

func TestAuditScopeEqualCountRootsPersistenceAttachmentAndReload(t *testing.T) {
	ctx := context.Background()
	dataDir := t.TempDir()
	fake := newCountingOSV(t)
	source := newMemSource(twoEqualRootFiles())
	svc := NewService(source, dataDir, WithOSVClient(NewOSVClientWithBaseURL(fake.server.URL)))

	g, err := svc.Build(ctx, "p1", "highcode", 1)
	if err != nil {
		t.Fatal(err)
	}
	rootIDs := map[string]bool{}
	for _, root := range g.Roots {
		rootIDs[root.RootID] = true
	}
	if len(g.Roots) != 2 || !rootIDs["npm:."] || !rootIDs["npm:svc"] {
		t.Fatalf("expected distinct roots npm:. and npm:svc, got %+v", g.Roots)
	}
	rootA := "npm:."
	rootB := "npm:svc"
	if rootA == rootB {
		t.Fatal("fixture root ids must be distinct")
	}

	previewA, err := svc.PreviewAuditConsent(ctx, "p1", "highcode", 1, rootA, 1)
	if err != nil {
		t.Fatal(err)
	}
	previewB, err := svc.PreviewAuditConsent(ctx, "p1", "highcode", 1, rootB, 1)
	if err != nil {
		t.Fatal(err)
	}
	previewAll, err := svc.PreviewAuditConsent(ctx, "p1", "highcode", 1, "", 1)
	if err != nil {
		t.Fatal(err)
	}
	if previewA.Eligible != 1 || previewB.Eligible != 1 {
		t.Fatalf("expected equal eligible counts of 1 per root, got A=%d B=%d", previewA.Eligible, previewB.Eligible)
	}
	if previewAll.Eligible != 2 {
		t.Fatalf("expected 2 eligible coordinates for all roots, got %d", previewAll.Eligible)
	}
	if previewA.ScopeDigest == "" || previewB.ScopeDigest == "" || previewAll.ScopeDigest == "" {
		t.Fatalf("expected non-empty scope digests: A=%q B=%q all=%q", previewA.ScopeDigest, previewB.ScopeDigest, previewAll.ScopeDigest)
	}
	if previewA.ScopeDigest == previewB.ScopeDigest || previewA.ScopeDigest == previewAll.ScopeDigest || previewB.ScopeDigest == previewAll.ScopeDigest {
		t.Fatalf("expected distinct scope digests across scopes: A=%q B=%q all=%q", previewA.ScopeDigest, previewB.ScopeDigest, previewAll.ScopeDigest)
	}
	if previewA.RootID != rootA || previewB.RootID != rootB || previewAll.RootID != "" {
		t.Fatalf("unexpected preview root ids: A=%q B=%q all=%q", previewA.RootID, previewB.RootID, previewAll.RootID)
	}
	if previewA.Scope != AuditConsentScopeAllEligible || previewB.Scope != AuditConsentScopeAllEligible || previewAll.Scope != AuditConsentScopeAllEligible {
		t.Fatalf("unexpected scopes: A=%q B=%q all=%q", previewA.Scope, previewB.Scope, previewAll.Scope)
	}

	consent, err := svc.CreateAuditConsent(ctx, "actor-1", "p1", "highcode", AuditConsentRequest{
		Revision: previewA.Revision, RootID: previewA.RootID, Scope: previewA.Scope,
		EligibleCount: previewA.Eligible, ScopeDigest: previewA.ScopeDigest,
	})
	if err != nil {
		t.Fatal(err)
	}
	started, err := svc.StartAudit(ctx, "actor-1", "p1", "highcode", AuditRequest{
		ConsentID: consent.ID, Revision: previewA.Revision, RootID: rootA, Confirm: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	done := waitAuditTerminal(t, svc, "p1", started.ID)
	if done.Status != "completed" || !done.AuditComplete || done.FindingCount != 0 || len(done.Findings) != 0 {
		t.Fatalf("expected completed clean root-A audit, got %+v", done)
	}
	if done.Queried != 1 || done.Succeeded != 1 || done.Failed != 0 || done.Skipped != 0 || len(done.Exclusions) != 0 {
		t.Fatalf("expected exact single-coordinate clean scan counters, got %+v", done)
	}
	if done.RootID != rootA || done.Scope != AuditConsentScopeAllEligible || done.ScopeDigest != previewA.ScopeDigest {
		t.Fatalf("expected audit scope metadata matching preview A, got root=%q scope=%q digest=%q wantRoot=%q wantDigest=%q",
			done.RootID, done.Scope, done.ScopeDigest, rootA, previewA.ScopeDigest)
	}
	if got := fake.queries.Load(); got != 1 {
		t.Fatalf("expected exactly one OSV querybatch request for root A, got %d", got)
	}

	persisted := waitForPersistedAudit(t, svc, "p1", done.ID)
	if persisted.RootID != rootA || persisted.Scope != AuditConsentScopeAllEligible || persisted.ScopeDigest != previewA.ScopeDigest {
		t.Fatalf("persisted audit lost scope metadata: %+v", persisted.AuditSummary)
	}
	if persisted.Status != "completed" || !persisted.AuditComplete || persisted.TreeDigest != g.TreeDigest || persisted.SnapshotID != g.SnapshotID {
		t.Fatalf("persisted audit metadata mismatch: %+v", persisted.AuditSummary)
	}
	if persisted.Queried != 1 || persisted.Succeeded != 1 || len(persisted.Findings) != 0 {
		t.Fatalf("persisted audit lost clean result details: %+v", persisted)
	}

	// Same service: root A attaches, root B and all roots do not, despite equal eligible counts.
	gA, err := svc.Build(ctx, "p1", "highcode", 1)
	if err != nil {
		t.Fatal(err)
	}
	svc.AttachAuditForRoot(&gA, rootA)
	if gA.Audit == nil || gA.Audit.ID != done.ID || gA.Audit.RootID != rootA ||
		gA.Audit.Scope != AuditConsentScopeAllEligible || gA.Audit.ScopeDigest != previewA.ScopeDigest ||
		gA.Audit.Status != "completed" || !gA.Audit.AuditComplete || gA.Audit.FindingCount != 0 {
		t.Fatalf("root A attach did not restore completed clean audit metadata: %+v", gA.Audit)
	}
	gATrimmed, err := svc.Build(ctx, "p1", "highcode", 1)
	if err != nil {
		t.Fatal(err)
	}
	svc.AttachAuditForRoot(&gATrimmed, "  "+rootA+"  ")
	if gATrimmed.Audit == nil || gATrimmed.Audit.ID != done.ID {
		t.Fatalf("trimmed root A lookup should attach matching audit, got %+v", gATrimmed.Audit)
	}
	gB, err := svc.Build(ctx, "p1", "highcode", 1)
	if err != nil {
		t.Fatal(err)
	}
	svc.AttachAuditForRoot(&gB, rootB)
	if gB.Audit != nil {
		t.Fatalf("root B with equal eligible count must not attach root A audit: %+v", gB.Audit)
	}
	gAll, err := svc.Build(ctx, "p1", "highcode", 1)
	if err != nil {
		t.Fatal(err)
	}
	svc.AttachAuditForRoot(&gAll, "")
	if gAll.Audit != nil {
		t.Fatalf("all-roots lookup must not attach root A audit: %+v", gAll.Audit)
	}
	gAttachAll, err := svc.Build(ctx, "p1", "highcode", 1)
	if err != nil {
		t.Fatal(err)
	}
	svc.AttachAudit(&gAttachAll)
	if gAttachAll.Audit != nil {
		t.Fatalf("AttachAudit all-roots must not attach root A audit: %+v", gAttachAll.Audit)
	}

	// Reload from disk on a fresh Service with no in-memory audit store: root A restores; B/all stay nil.
	reloaded := NewService(source, dataDir, WithOSVClient(NewOSVClientWithBaseURL(fake.server.URL)))
	gReloadA, err := reloaded.Build(ctx, "p1", "highcode", 1)
	if err != nil {
		t.Fatal(err)
	}
	reloaded.AttachAuditForRoot(&gReloadA, rootA)
	if gReloadA.Audit == nil || gReloadA.Audit.ID != done.ID || gReloadA.Audit.RootID != rootA ||
		gReloadA.Audit.Scope != AuditConsentScopeAllEligible || gReloadA.Audit.ScopeDigest != previewA.ScopeDigest ||
		gReloadA.Audit.Status != "completed" || !gReloadA.Audit.AuditComplete {
		t.Fatalf("reloaded service did not restore persisted root A audit metadata: %+v", gReloadA.Audit)
	}
	gReloadB, err := reloaded.Build(ctx, "p1", "highcode", 1)
	if err != nil {
		t.Fatal(err)
	}
	reloaded.AttachAuditForRoot(&gReloadB, rootB)
	if gReloadB.Audit != nil {
		t.Fatalf("reloaded root B must not attach root A audit: %+v", gReloadB.Audit)
	}
	gReloadAll, err := reloaded.Build(ctx, "p1", "highcode", 1)
	if err != nil {
		t.Fatal(err)
	}
	reloaded.AttachAudit(&gReloadAll)
	if gReloadAll.Audit != nil {
		t.Fatalf("reloaded all-roots must not attach root A audit: %+v", gReloadAll.Audit)
	}
	restoredRecord, err := reloaded.GetAudit("p1", done.ID)
	if err != nil {
		t.Fatalf("reloaded GetAudit: %v", err)
	}
	if restoredRecord.Status != "completed" || restoredRecord.RootID != rootA || restoredRecord.ScopeDigest != previewA.ScopeDigest || len(restoredRecord.Findings) != 0 {
		t.Fatalf("reloaded GetAudit returned unexpected record: %+v", restoredRecord)
	}
	if got := fake.queries.Load(); got != 1 {
		t.Fatalf("build/attach/reload must not trigger OSV requests; expected 1 total query, got %d", got)
	}
}

func TestAuditScopeAllRootsAuditDoesNotSatisfyRootLookup(t *testing.T) {
	ctx := context.Background()
	dataDir := t.TempDir()
	fake := newCountingOSV(t)
	source := newMemSource(twoEqualRootFiles())
	svc := NewService(source, dataDir, WithOSVClient(NewOSVClientWithBaseURL(fake.server.URL)))

	consent, previewAll := approveAuditScopeForTest(t, svc, "actor-1", "p1", "highcode", 1, "")
	if previewAll.Eligible != 2 {
		t.Fatalf("expected all-roots preview to include both roots, got %+v", previewAll)
	}
	started, err := svc.StartAudit(ctx, "actor-1", "p1", "highcode", AuditRequest{
		ConsentID: consent.ID, Revision: 1, Confirm: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	done := waitAuditTerminal(t, svc, "p1", started.ID)
	if done.Status != "completed" || !done.AuditComplete || done.RootID != "" || done.Scope != AuditConsentScopeAllEligible || done.ScopeDigest != previewAll.ScopeDigest {
		t.Fatalf("expected completed all-roots audit, got %+v", done.AuditSummary)
	}

	gAll, err := svc.Build(ctx, "p1", "highcode", 1)
	if err != nil {
		t.Fatal(err)
	}
	svc.AttachAuditForRoot(&gAll, "")
	if gAll.Audit == nil || gAll.Audit.ID != done.ID || gAll.Audit.RootID != "" {
		t.Fatalf("all-roots lookup should attach all-roots audit, got %+v", gAll.Audit)
	}
	for _, rootID := range []string{"npm:.", "npm:svc"} {
		g, err := svc.Build(ctx, "p1", "highcode", 1)
		if err != nil {
			t.Fatal(err)
		}
		svc.AttachAuditForRoot(&g, rootID)
		if g.Audit != nil {
			t.Fatalf("root %q lookup must not attach separate all-roots audit: %+v", rootID, g.Audit)
		}
	}
}

func TestAuditScopeAttachRejectsLegacyMetadataAndAttachesMatchingRecord(t *testing.T) {
	ctx := context.Background()
	dataDir := t.TempDir()
	fake := newCountingOSV(t)
	source := newMemSource(twoEqualRootFiles())
	svc := NewService(source, dataDir, WithOSVClient(NewOSVClientWithBaseURL(fake.server.URL)))

	g, err := svc.Build(ctx, "p1", "highcode", 1)
	if err != nil {
		t.Fatal(err)
	}
	previewA, err := svc.PreviewAuditConsent(ctx, "p1", "highcode", 1, "npm:.", 1)
	if err != nil {
		t.Fatal(err)
	}
	now := svc.Now()
	legacyID := "aud-legacy-no-scope"
	legacy := AuditRecord{
		AuditSummary: AuditSummary{
			ID: legacyID, ProjectID: "p1", Revision: g.Revision, TreeDigest: g.TreeDigest, SnapshotID: g.SnapshotID,
			Provider: "OSV", Status: "completed",
			StartedAt: nowRFC3339(now), CompletedAt: nowRFC3339(now), ExpiresAt: nowRFC3339(now.Add(time.Hour)),
			Queried: 1, Succeeded: 1, Failed: 0, Skipped: 0, Eligible: 1,
			FindingCount: 0, AffectedInstances: 0, DistinctAdvisories: 0, AuditComplete: true,
		},
		Findings: []Finding{},
	}
	if err := svc.saveAuditRecord(legacy); err != nil {
		t.Fatal(err)
	}
	rawLegacy, err := os.ReadFile(filepath.Join(svc.auditDir("p1"), legacyID+".json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(rawLegacy), `"rootId"`) ||
		strings.Contains(string(rawLegacy), `"scope"`) ||
		strings.Contains(string(rawLegacy), `"scopeDigest"`) {
		t.Fatalf("legacy fixture must omit scope metadata, got %s", rawLegacy)
	}

	reloaded := NewService(source, dataDir, WithOSVClient(NewOSVClientWithBaseURL(fake.server.URL)))
	// Same counts and completion shape as root A's scan, but missing metadata must never be inferred.
	for _, rootID := range []string{"npm:.", "npm:svc", ""} {
		build, err := reloaded.Build(ctx, "p1", "highcode", 1)
		if err != nil {
			t.Fatal(err)
		}
		reloaded.AttachAuditForRoot(&build, rootID)
		if build.Audit != nil {
			t.Fatalf("legacy record without scope metadata must not attach for root %q: %+v", rootID, build.Audit)
		}
	}
	rawRecord, err := reloaded.GetAudit("p1", legacyID)
	if err != nil {
		t.Fatalf("conservative GetAudit should still return raw legacy record: %v", err)
	}
	if rawRecord.Status != "completed" || rawRecord.RootID != "" || rawRecord.Scope != "" || rawRecord.ScopeDigest != "" {
		t.Fatalf("legacy raw record changed unexpectedly: %+v", rawRecord.AuditSummary)
	}
	// Loading the legacy record into the in-memory store still must not make it attachable.
	gA, err := reloaded.Build(ctx, "p1", "highcode", 1)
	if err != nil {
		t.Fatal(err)
	}
	reloaded.AttachAuditForRoot(&gA, "npm:.")
	if gA.Audit != nil {
		t.Fatalf("in-memory legacy record must not attach to root A: %+v", gA.Audit)
	}
	if got := fake.queries.Load(); got != 0 {
		t.Fatalf("legacy attach checks must not call OSV, got %d queries", got)
	}

	// Positive control: a persisted record with matching metadata attaches only to its exact scope.
	validID := "aud-valid-root-a"
	valid := AuditRecord{
		AuditSummary: AuditSummary{
			ID: validID, ProjectID: "p1", Revision: g.Revision, TreeDigest: g.TreeDigest, SnapshotID: g.SnapshotID,
			RootID: "npm:.", Scope: AuditConsentScopeAllEligible, ScopeDigest: previewA.ScopeDigest,
			Provider: "OSV", Status: "completed",
			StartedAt: nowRFC3339(now.Add(time.Second)), CompletedAt: nowRFC3339(now.Add(time.Second)), ExpiresAt: nowRFC3339(now.Add(time.Hour)),
			Queried: 1, Succeeded: 1, Failed: 0, Skipped: 0, Eligible: 1,
			FindingCount: 0, AffectedInstances: 0, DistinctAdvisories: 0, AuditComplete: true,
		},
		Findings: []Finding{},
	}
	if err := reloaded.saveAuditRecord(valid); err != nil {
		t.Fatal(err)
	}
	gValidA, err := reloaded.Build(ctx, "p1", "highcode", 1)
	if err != nil {
		t.Fatal(err)
	}
	reloaded.AttachAuditForRoot(&gValidA, "npm:.")
	if gValidA.Audit == nil || gValidA.Audit.ID != validID || gValidA.Audit.RootID != "npm:." ||
		gValidA.Audit.Scope != AuditConsentScopeAllEligible || gValidA.Audit.ScopeDigest != previewA.ScopeDigest ||
		gValidA.Audit.Status != "completed" || !gValidA.Audit.AuditComplete {
		t.Fatalf("matching persisted record should attach accurately to root A, got %+v", gValidA.Audit)
	}
	for _, rootID := range []string{"npm:svc", ""} {
		build, err := reloaded.Build(ctx, "p1", "highcode", 1)
		if err != nil {
			t.Fatal(err)
		}
		reloaded.AttachAuditForRoot(&build, rootID)
		if build.Audit != nil {
			t.Fatalf("root-A audit must not attach to root %q: %+v", rootID, build.Audit)
		}
	}
	if got := fake.queries.Load(); got != 0 {
		t.Fatalf("persisted attach checks must not call OSV, got %d queries", got)
	}
}
