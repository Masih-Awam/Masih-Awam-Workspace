package projectdeps

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/syncstate"
)

func TestCrossProcessEvidenceInvalidatesCachedGraphAndFingerprint(t *testing.T) {
	ctx := context.Background()
	dataDir := t.TempDir()
	files := map[string]string{
		"go.mod": "module example.com/demo\n\ngo 1.24\n\nrequire github.com/google/uuid v1.6.0\n",
	}
	source := newMemSource(files)
	fake := newCountingOSV(t)
	server := NewService(source, dataDir, WithOSVClient(NewOSVClientWithBaseURL(fake.server.URL)))
	stdio := NewService(source, dataDir, WithOSVClient(NewOSVClientWithBaseURL(fake.server.URL)))
	if got := syncstate.Fingerprint(dataDir, "p1", syncstate.ResourceDependencies); got != "" {
		t.Fatalf("initial dependency fingerprint = %q, want empty", got)
	}

	before, err := server.Build(ctx, "p1", "highcode", 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(before.Evidence) != 0 {
		t.Fatalf("expected no evidence before store, got %+v", before.Evidence)
	}
	if _, err := stdio.StoreEvidence(ctx, "p1", goEvidenceSubmission(1, before.TreeDigest, false)); err != nil {
		t.Fatalf("stdio evidence store: %v", err)
	}
	fingerprint := syncstate.Fingerprint(dataDir, "p1", syncstate.ResourceDependencies)
	if fingerprint == "" {
		t.Fatal("expected non-empty dependency fingerprint after evidence write")
	}
	after, err := server.Build(ctx, "p1", "highcode", 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(after.Evidence) != 1 || after.Evidence[0].Assurance != "AGENT_REPORTED" {
		t.Fatalf("server process must observe external evidence without source/model bump: %+v", after.Evidence)
	}
	beforeStatus := ""
	for _, n := range before.Nodes {
		if n.Name == "github.com/google/uuid" {
			beforeStatus = n.Status
		}
	}
	afterStatus := ""
	for _, n := range after.Nodes {
		if n.Name == "github.com/google/uuid" {
			afterStatus = n.Status
		}
	}
	if afterStatus != StatusResolved || beforeStatus == StatusResolved {
		t.Fatalf("expected evidence to resolve uuid node: before=%q after=%q", beforeStatus, afterStatus)
	}
	if fake.queries.Load() != 0 {
		t.Fatalf("evidence sync must not call OSV, got %d", fake.queries.Load())
	}
}

func TestExternalAuditPersistenceAndFailureDoNotClaimDurableSuccess(t *testing.T) {
	ctx := context.Background()
	dataDir := t.TempDir()
	source := newMemSource(twoEqualRootFiles())
	fake := newCountingOSV(t)
	server := NewService(source, dataDir, WithOSVClient(NewOSVClientWithBaseURL(fake.server.URL)))
	external := NewService(source, dataDir, WithOSVClient(NewOSVClientWithBaseURL(fake.server.URL)))
	bus := studio.NewEventBus()
	server.SetEventBus(bus)
	events, cancel := bus.Subscribe("p1")
	defer cancel()

	g, err := server.Build(ctx, "p1", "highcode", 1)
	if err != nil {
		t.Fatal(err)
	}
	rootID := "npm:."
	scopeDigest := auditScopeDigestForRoot(g, rootID)
	now := time.Now().UTC()
	scanning := AuditRecord{
		AuditSummary: AuditSummary{
			ID: "aud-external", ProjectID: "p1", Revision: 1, TreeDigest: g.TreeDigest, SnapshotID: g.SnapshotID,
			RootID: rootID, Scope: AuditConsentScopeAllEligible, ScopeDigest: scopeDigest, Provider: "OSV",
			Status: "scanning", StartedAt: now.Format(time.RFC3339), ExpiresAt: now.Add(time.Hour).Format(time.RFC3339),
		},
		Findings: []Finding{},
	}
	if err := external.saveAuditRecord(scanning); err != nil {
		t.Fatalf("save external scanning audit: %v", err)
	}
	if rec, err := server.GetAudit("p1", scanning.ID); err != nil || rec.Status != "scanning" {
		t.Fatalf("server should load external scanning record: %+v err=%v", rec.AuditSummary, err)
	}
	terminal := scanning
	terminal.Status = "completed"
	terminal.AuditComplete = true
	terminal.CompletedAt = now.Add(time.Second).Format(time.RFC3339)
	terminal.Queried = 1
	terminal.Succeeded = 1
	if err := external.saveAuditRecord(terminal); err != nil {
		t.Fatalf("save external terminal audit: %v", err)
	}
	rec, err := server.GetAudit("p1", scanning.ID)
	if err != nil || rec.Status != "completed" || rec.CompletedAt != terminal.CompletedAt {
		t.Fatalf("disk terminal update must supersede cached scanning memory: %+v err=%v", rec.AuditSummary, err)
	}
	attached := server.LatestAuditForScope("p1", 1, g.TreeDigest, g.SnapshotID, rootID, scopeDigest)
	if attached == nil || attached.Status != "completed" {
		t.Fatalf("latest scope audit must observe external terminal record: %+v", attached)
	}

	// Persistence failure at scan start: no OSV call and no durable-success event.
	blockedDir := t.TempDir()
	blocker := filepath.Join(blockedDir, "p1", "dependency-data")
	if err := os.MkdirAll(filepath.Dir(blocker), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(blocker, []byte("not-a-directory"), 0o600); err != nil {
		t.Fatal(err)
	}
	failSvc := NewService(source, blockedDir, WithOSVClient(NewOSVClientWithBaseURL(fake.server.URL)))
	failBus := studio.NewEventBus()
	failSvc.SetEventBus(failBus)
	failEvents, failCancel := failBus.Subscribe("p1")
	defer failCancel()
	consent, preview := approveAuditScopeForTest(t, failSvc, "actor-1", "p1", "highcode", 1, rootID)
	if _, err := failSvc.StartAudit(ctx, "actor-1", "p1", "highcode", AuditRequest{
		ConsentID: consent.ID, Revision: preview.Revision, RootID: rootID, Confirm: true,
	}); err == nil {
		t.Fatal("expected audit start persistence failure")
	}
	if fake.queries.Load() != 0 {
		t.Fatalf("failed audit start must not call OSV, got %d", fake.queries.Load())
	}
	select {
	case evt := <-failEvents:
		t.Fatalf("failed audit start published durable resource event: %+v", evt)
	case <-time.After(40 * time.Millisecond):
	}
	select {
	case evt := <-events:
		t.Fatalf("unexpected external audit event: %+v", evt)
	case <-time.After(10 * time.Millisecond):
	}
}

func TestAuditFinishPersistenceFailureMarksFailureAndPublishesNothing(t *testing.T) {
	ctx := context.Background()
	dataDir := t.TempDir()
	source := newMemSource(twoEqualRootFiles())
	fake := newCountingOSV(t)
	fake.mode.Store(1)
	defer fake.unblock()
	svc := NewService(source, dataDir, WithOSVClient(NewOSVClientWithBaseURL(fake.server.URL)))
	bus := studio.NewEventBus()
	svc.SetEventBus(bus)
	events, cancel := bus.Subscribe("p1")
	defer cancel()

	consent, preview := approveAuditScopeForTest(t, svc, "actor-1", "p1", "highcode", 1, "npm:.")
	started, err := svc.StartAudit(ctx, "actor-1", "p1", "highcode", AuditRequest{
		ConsentID: consent.ID, Revision: preview.Revision, RootID: "npm:.", Confirm: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case evt := <-events:
		if evt.Type != "resource.updated" || evt.Resource != "dependencies" {
			t.Fatalf("unexpected start event: %+v", evt)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("missing start resource event")
	}
	fake.waitQueries(t, 1)
	auditDir := filepath.Join(dataDir, "p1", "dependency-data", "audits")
	if err := os.RemoveAll(auditDir); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(auditDir, []byte("blocked"), 0o600); err != nil {
		t.Fatal(err)
	}
	fake.unblock()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		rec, getErr := svc.GetAudit("p1", started.ID)
		if getErr == nil && rec.Status == "failed" && rec.Error != nil && rec.Error.Code == "audit_persist_failed" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	rec, err := svc.GetAudit("p1", started.ID)
	if err != nil || rec.Status != "failed" || rec.Error == nil || rec.Error.Code != "audit_persist_failed" {
		t.Fatalf("expected persistence failure to surface as failed audit, got %+v err=%v", rec.AuditSummary, err)
	}
	select {
	case evt := <-events:
		t.Fatalf("failed terminal persistence published durable success event: %+v", evt)
	case <-time.After(60 * time.Millisecond):
	}
}
