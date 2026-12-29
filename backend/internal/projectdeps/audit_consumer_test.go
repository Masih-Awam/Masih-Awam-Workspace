package projectdeps

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
)

func goEvidenceSubmission(revision int64, treeDigest string, reverseGraph bool) EvidenceSubmission {
	graph := []string{
		"example.com/demo github.com/google/uuid@v1.6.0",
		"example.com/demo go@1.24",
		"go@1.24 toolchain@go1.24",
	}
	if reverseGraph {
		graph = []string{
			"go@1.24 toolchain@go1.24",
			"example.com/demo go@1.24",
			"example.com/demo github.com/google/uuid@v1.6.0",
		}
	}
	return EvidenceSubmission{
		SchemaVersion: "1", ProjectID: "p1", Revision: revision, TreeDigest: treeDigest,
		ManifestPath: "go.mod", Ecosystem: "go",
		Collector: ToolInfo{Name: "go", Version: "go1.27.5"},
		Command:   CommandInfo{Label: "go list -m -json all && go mod graph"},
		Configuration: map[string]any{
			"moduleSource": "proxy.golang.org", "publicRegistry": true,
		},
		Go: &GoEvidence{
			Modules: []GoModuleEvidence{
				{Path: "example.com/demo", Main: true},
				{Path: "github.com/google/uuid", Version: "v1.6.0", Indirect: true},
			},
			Graph: graph,
		},
	}
}

func TestAuditCacheIdentityIncludesEvidenceScopeDigest(t *testing.T) {
	ctx := context.Background()
	files := map[string]string{
		"go.mod": "module example.com/demo\n\ngo 1.24\n\nrequire github.com/google/uuid v1.6.0\n",
	}
	fake := newCountingOSV(t)
	ms := newMemSource(files)
	svc := NewService(ms, t.TempDir(), WithOSVClient(NewOSVClientWithBaseURL(fake.server.URL)))

	g1, err := svc.Build(ctx, "p1", "highcode", 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.StoreEvidence(ctx, "p1", goEvidenceSubmission(1, g1.TreeDigest, false)); err != nil {
		t.Fatalf("store initial evidence: %v", err)
	}
	g1, err = svc.Build(ctx, "p1", "highcode", 1)
	if err != nil {
		t.Fatal(err)
	}
	coords1, _, _ := collectAuditCoordinates(g1, "", nil)
	if len(coords1) != 1 || coords1[0].Name != "github.com/google/uuid" {
		t.Fatalf("expected one resolved coordinate, got %+v", coords1)
	}
	consent1, preview1 := approveAuditScopeForTest(t, svc, "actor-1", "p1", "highcode", 1, "")
	first, err := svc.StartAudit(ctx, "actor-1", "p1", "highcode", AuditRequest{
		ConsentID: consent1.ID, Revision: 1, Confirm: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	firstDone := waitAuditTerminal(t, svc, "p1", first.ID)
	if firstDone.Status != "completed" || firstDone.ScopeDigest != preview1.ScopeDigest {
		t.Fatalf("expected completed first audit, got %+v", firstDone.AuditSummary)
	}
	if got := fake.queries.Load(); got != 1 {
		t.Fatalf("expected one OSV query for first explicit scan, got %d", got)
	}

	// Change evidence identity at the exact same revision while keeping the same eligible coordinates.
	if _, err := svc.StoreEvidence(ctx, "p1", goEvidenceSubmission(1, g1.TreeDigest, true)); err != nil {
		t.Fatalf("store changed evidence: %v", err)
	}
	if got := fake.queries.Load(); got != 1 {
		t.Fatalf("storing evidence must not trigger OSV requests, got %d", got)
	}
	g2, err := svc.Build(ctx, "p1", "highcode", 1)
	if err != nil {
		t.Fatal(err)
	}
	coords2, _, _ := collectAuditCoordinates(g2, "", nil)
	if !sameCoordinates(coords1, coords2) {
		t.Fatalf("test fixture must keep identical coordinates after evidence change: %+v vs %+v", coords1, coords2)
	}
	preview2, err := svc.PreviewAuditConsent(ctx, "p1", "highcode", 1, "", 1)
	if err != nil {
		t.Fatal(err)
	}
	if preview2.ScopeDigest == preview1.ScopeDigest {
		t.Fatalf("evidence identity change must change the exact scope digest, got %q", preview2.ScopeDigest)
	}
	// The previous consent is bound to the old evidence identity and must not be silently reused.
	if _, err := svc.StartAudit(ctx, "actor-1", "p1", "highcode", AuditRequest{
		ConsentID: consent1.ID, Revision: 1, Confirm: true,
	}); err == nil {
		t.Fatal("expected old consent to be rejected after evidence identity change")
	}
	if got := fake.queries.Load(); got != 1 {
		t.Fatalf("rejected consent must not call OSV, got %d", got)
	}
	// Explicit new consent starts a distinct operation rather than returning the cached old scope result.
	consent2, err := svc.CreateAuditConsent(ctx, "actor-1", "p1", "highcode", AuditConsentRequest{
		Revision: preview2.Revision, RootID: preview2.RootID, Scope: preview2.Scope,
		EligibleCount: preview2.Eligible, ScopeDigest: preview2.ScopeDigest,
	})
	if err != nil {
		t.Fatal(err)
	}
	second, err := svc.StartAudit(ctx, "actor-1", "p1", "highcode", AuditRequest{
		ConsentID: consent2.ID, Revision: 1, Confirm: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if second.ID == first.ID {
		t.Fatalf("expected distinct audit operation after evidence scope change, reused %s", second.ID)
	}
	if second.ScopeDigest != preview2.ScopeDigest || second.ScopeDigest == firstDone.ScopeDigest {
		t.Fatalf("new operation must carry new scope digest: got %q want %q old %q", second.ScopeDigest, preview2.ScopeDigest, firstDone.ScopeDigest)
	}
	secondDone := waitAuditTerminal(t, svc, "p1", second.ID)
	if secondDone.ID == firstDone.ID || secondDone.ScopeDigest != preview2.ScopeDigest {
		t.Fatalf("unexpected terminal second audit: %+v", secondDone.AuditSummary)
	}
	if got := fake.queries.Load(); got != 2 {
		t.Fatalf("expected one new OSV scan after explicit new consent, got %d total", got)
	}
	// Old cached operation remains its own record but must not attach to the changed evidence scope.
	g2fresh, err := svc.Build(ctx, "p1", "highcode", 1)
	if err != nil {
		t.Fatal(err)
	}
	svc.AttachAuditForRoot(&g2fresh, "")
	if g2fresh.Audit == nil || g2fresh.Audit.ID != secondDone.ID || g2fresh.Audit.ScopeDigest != preview2.ScopeDigest {
		t.Fatalf("changed evidence scope must attach new audit, got %+v", g2fresh.Audit)
	}
}

func TestAuditCacheIdentitySeparatesActiveEvidenceScopes(t *testing.T) {
	ctx := context.Background()
	files := map[string]string{
		"go.mod": "module example.com/demo\n\ngo 1.24\n\nrequire github.com/google/uuid v1.6.0\n",
	}
	fake := newCountingOSV(t)
	fake.mode.Store(1)
	ms := newMemSource(files)
	svc := NewService(ms, t.TempDir(), WithOSVClient(NewOSVClientWithBaseURL(fake.server.URL)))
	g1, err := svc.Build(ctx, "p1", "highcode", 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.StoreEvidence(ctx, "p1", goEvidenceSubmission(1, g1.TreeDigest, false)); err != nil {
		t.Fatal(err)
	}
	g1, err = svc.Build(ctx, "p1", "highcode", 1)
	if err != nil {
		t.Fatal(err)
	}
	consent1, preview1 := approveAuditScopeForTest(t, svc, "actor-1", "p1", "highcode", 1, "")
	first, err := svc.StartAudit(ctx, "actor-1", "p1", "highcode", AuditRequest{
		ConsentID: consent1.ID, Revision: 1, Confirm: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if first.Status != "scanning" {
		t.Fatalf("expected first active scan, got %+v", first.AuditSummary)
	}
	fake.waitQueries(t, 1)

	// Evidence identity changes while the old operation is still active at the same revision/coordinates.
	if _, err := svc.StoreEvidence(ctx, "p1", goEvidenceSubmission(1, g1.TreeDigest, true)); err != nil {
		t.Fatal(err)
	}
	preview2, err := svc.PreviewAuditConsent(ctx, "p1", "highcode", 1, "", 1)
	if err != nil {
		t.Fatal(err)
	}
	if preview2.ScopeDigest == preview1.ScopeDigest {
		t.Fatalf("expected distinct scope digest after evidence change, got %q", preview2.ScopeDigest)
	}
	consent2, err := svc.CreateAuditConsent(ctx, "actor-1", "p1", "highcode", AuditConsentRequest{
		Revision: preview2.Revision, RootID: preview2.RootID, Scope: preview2.Scope,
		EligibleCount: preview2.Eligible, ScopeDigest: preview2.ScopeDigest,
	})
	if err != nil {
		t.Fatal(err)
	}
	second, err := svc.StartAudit(ctx, "actor-1", "p1", "highcode", AuditRequest{
		ConsentID: consent2.ID, Revision: 1, Confirm: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if second.ID == first.ID || second.ScopeDigest != preview2.ScopeDigest || second.Status != "scanning" {
		t.Fatalf("expected distinct active operation for changed evidence scope, got %+v (first %s)", second.AuditSummary, first.ID)
	}
	// New operation is not consolidated into the old active record.
	fake.waitQueries(t, 2)
	fake.unblock()
	done1 := waitAuditTerminal(t, svc, "p1", first.ID)
	done2 := waitAuditTerminal(t, svc, "p1", second.ID)
	if done1.ID == done2.ID || done1.Status != "completed" || done2.Status != "completed" {
		t.Fatalf("expected two distinct completed audits, got %+v and %+v", done1.AuditSummary, done2.AuditSummary)
	}
	if got := fake.queries.Load(); got != 2 {
		t.Fatalf("expected two OSV queries for two distinct evidence scopes, got %d", got)
	}
}

func TestAuditAttachIncludesMatchingScanningRecordReadOnly(t *testing.T) {
	ctx := context.Background()
	fake := newCountingOSV(t)
	fake.mode.Store(1)
	source := newMemSource(twoEqualRootFiles())
	svc := NewService(source, t.TempDir(), WithOSVClient(NewOSVClientWithBaseURL(fake.server.URL)))
	rootA := "npm:."

	consent, preview := approveAuditScopeForTest(t, svc, "actor-1", "p1", "highcode", 1, rootA)
	started, err := svc.StartAudit(ctx, "actor-1", "p1", "highcode", AuditRequest{
		ConsentID: consent.ID, Revision: 1, RootID: rootA, Confirm: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if started.Status != "scanning" {
		t.Fatalf("expected scanning record, got %+v", started.AuditSummary)
	}
	fake.waitQueries(t, 1)

	// Matching scanning summary attaches read-only without starting anything or touching OSV.
	gA, err := svc.Build(ctx, "p1", "highcode", 1)
	if err != nil {
		t.Fatal(err)
	}
	svc.AttachAuditForRoot(&gA, rootA)
	if gA.Audit == nil || gA.Audit.ID != started.ID || gA.Audit.Status != "scanning" || gA.Audit.ScopeDigest != preview.ScopeDigest || gA.Audit.RootID != rootA {
		t.Fatalf("expected matching scanning summary attached, got %+v", gA.Audit)
	}
	for _, rootID := range []string{"npm:svc", ""} {
		other, err := svc.Build(ctx, "p1", "highcode", 1)
		if err != nil {
			t.Fatal(err)
		}
		svc.AttachAuditForRoot(&other, rootID)
		if other.Audit != nil {
			t.Fatalf("scanning audit for root A must not attach to root %q: %+v", rootID, other.Audit)
		}
	}
	// Legacy/unmatched scanning records still never attach.
	legacyScanning := AuditRecord{
		AuditSummary: AuditSummary{
			ID: "aud-legacy-scanning", ProjectID: "p1", Revision: gA.Revision,
			TreeDigest: gA.TreeDigest, SnapshotID: gA.SnapshotID,
			Provider: "OSV", Status: "scanning", StartedAt: nowRFC3339(svc.Now()),
			ExpiresAt: nowRFC3339(svc.Now().Add(time.Hour)),
		},
		Findings: []Finding{},
	}
	if err := svc.saveAuditRecord(legacyScanning); err != nil {
		t.Fatal(err)
	}
	// Force reload from disk in fresh service to prove legacy scanning metadata is not inferred.
	reloaded := NewService(source, svc.dataDir, WithOSVClient(NewOSVClientWithBaseURL(fake.server.URL)))
	gReload, err := reloaded.Build(ctx, "p1", "highcode", 1)
	if err != nil {
		t.Fatal(err)
	}
	reloaded.AttachAuditForRoot(&gReload, rootA)
	if gReload.Audit == nil || gReload.Audit.ID != started.ID {
		t.Fatalf("expected matching persisted scanning audit to attach, got %+v", gReload.Audit)
	}
	// Polling GET returns the still-scanning record while OSV is blocked.
	polled, err := svc.GetAudit("p1", started.ID)
	if err != nil || polled.Status != "scanning" || polled.ID != started.ID {
		t.Fatalf("GetAudit polling failed: %+v err=%v", polled.AuditSummary, err)
	}
	fake.unblock()
	done := waitAuditTerminal(t, svc, "p1", started.ID)
	if done.Status != "completed" || done.ID != started.ID || done.ScopeDigest != preview.ScopeDigest {
		t.Fatalf("expected terminal completion, got %+v", done.AuditSummary)
	}
	if got := fake.queries.Load(); got != 1 {
		t.Fatalf("read-only attach/poll must not trigger extra OSV queries, got %d", got)
	}
}

func TestDependencyResourceEventsOnEvidenceAndAudit(t *testing.T) {
	ctx := context.Background()
	files := map[string]string{
		"go.mod": "module example.com/demo\n\ngo 1.24\n\nrequire github.com/google/uuid v1.6.0\n",
	}
	ms := newMemSource(files)
	fake := newCountingOSV(t)
	fake.mode.Store(1)
	svc := NewService(ms, t.TempDir(), WithOSVClient(NewOSVClientWithBaseURL(fake.server.URL)))
	bus := studio.NewEventBus()
	svc.SetEventBus(bus)
	events, cancel := bus.Subscribe("p1")
	defer cancel()
	nextEvent := func(wantProject string) studio.ProjectEvent {
		t.Helper()
		select {
		case evt := <-events:
			if evt.Type != "resource.updated" || evt.Resource != "dependencies" || evt.ProjectID != wantProject || evt.Source == "" || evt.Timestamp == "" {
				t.Fatalf("unexpected resource event: %+v", evt)
			}
			return evt
		case <-time.After(3 * time.Second):
			t.Fatal("timed out waiting for resource.updated event")
			return studio.ProjectEvent{}
		}
	}
	expectNoEvent := func() {
		t.Helper()
		select {
		case evt := <-events:
			t.Fatalf("unexpected event: %+v", evt)
		case <-time.After(40 * time.Millisecond):
		}
	}

	g, err := svc.Build(ctx, "p1", "highcode", 1)
	if err != nil {
		t.Fatal(err)
	}
	preview, err := svc.PreviewAuditConsent(ctx, "p1", "highcode", 1, "", 1)
	if err != nil {
		t.Fatal(err)
	}
	if preview.Eligible != 0 {
		t.Fatalf("declared-only Go manifest must have no resolved coordinates, got %+v", preview)
	}
	svc.AttachAuditForRoot(&g, "")
	expectNoEvent()

	// Invalid evidence validation publishes nothing.
	bad := goEvidenceSubmission(1, "wrong-digest", false)
	if _, err := svc.StoreEvidence(ctx, "p1", bad); err == nil {
		t.Fatal("expected stale_evidence error")
	}
	expectNoEvent()

	// Successful durable evidence publishes one event and performs no OSV query.
	if _, err := svc.StoreEvidence(ctx, "p1", goEvidenceSubmission(1, g.TreeDigest, true)); err != nil {
		t.Fatalf("store evidence: %v", err)
	}
	evt := nextEvent("p1")
	if evt.Source != "http" {
		t.Fatalf("expected http source on evidence event, got %q", evt.Source)
	}
	if got := fake.queries.Load(); got != 0 {
		t.Fatalf("evidence store/sync must not query OSV, got %d", got)
	}
	// Refresh preview/consent for the resolved scope after evidence.
	consent, preview := approveAuditScopeForTest(t, svc, "actor-1", "p1", "highcode", 1, "")
	expectNoEvent()

	started, err := svc.StartAudit(ctx, "actor-1", "p1", "highcode", AuditRequest{
		ConsentID: consent.ID, Revision: 1, Confirm: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if started.Status != "scanning" {
		t.Fatalf("expected scanning start, got %+v", started.AuditSummary)
	}
	startEvt := nextEvent("p1")
	if startEvt.Source != "http" {
		t.Fatalf("expected start event source http, got %q", startEvt.Source)
	}
	fake.waitQueries(t, 1)
	fake.unblock()
	done := waitAuditTerminal(t, svc, "p1", started.ID)
	if done.Status != "completed" {
		t.Fatalf("expected completed audit, got %+v", done.AuditSummary)
	}
	terminalEvt := nextEvent("p1")
	if terminalEvt.Type != "resource.updated" || terminalEvt.Resource != "dependencies" {
		t.Fatalf("unexpected terminal event: %+v", terminalEvt)
	}
	if got := fake.queries.Load(); got != 1 {
		t.Fatalf("expected exactly one OSV query, got %d", got)
	}

	// Nil event bus remains safe and publishes nothing to the prior bus after detach.
	svc.SetEventBus(nil)
	if _, err := svc.StoreEvidence(ctx, "p1", goEvidenceSubmission(1, g.TreeDigest, false)); err != nil {
		t.Fatalf("store evidence with nil bus: %v", err)
	}
	expectNoEvent()
}

func TestFailedAuditPublishesTerminalRefreshEvent(t *testing.T) {
	ctx := context.Background()
	osv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/querybatch" {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte(`{"error":"unavailable"}`))
	}))
	t.Cleanup(osv.Close)
	ms := newMemSource(packageFilesForVersion("1.0.0"))
	svc := NewService(ms, t.TempDir(), WithOSVClient(NewOSVClientWithBaseURL(osv.URL)))
	bus := studio.NewEventBus()
	svc.SetEventBus(bus)
	events, cancel := bus.Subscribe("p1")
	defer cancel()

	consent, _ := approveAuditScopeForTest(t, svc, "actor-1", "p1", "highcode", 1, "")
	started, err := svc.StartAudit(ctx, "actor-1", "p1", "highcode", AuditRequest{
		ConsentID: consent.ID, Revision: 1, Confirm: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	done := waitAuditTerminal(t, svc, "p1", started.ID)
	if done.Status != "failed" {
		t.Fatalf("expected failed audit, got %+v", done.AuditSummary)
	}
	var received []studio.ProjectEvent
	deadline := time.After(3 * time.Second)
	for len(received) < 2 {
		select {
		case evt := <-events:
			received = append(received, evt)
		case <-deadline:
			raw, _ := json.Marshal(received)
			t.Fatalf("expected start+terminal events, got %s", raw)
		}
	}
	for _, evt := range received {
		if evt.Type != "resource.updated" || evt.Resource != "dependencies" || evt.ProjectID != "p1" {
			t.Fatalf("unexpected event: %+v", evt)
		}
	}
}
