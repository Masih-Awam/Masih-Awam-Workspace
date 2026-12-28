package projectdeps

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type countingOSV struct {
	server     *httptest.Server
	queries    atomic.Int32
	mode       atomic.Int32 // 0=ok, 1=block until release, 2=block until request context ends
	release    chan struct{}
	releaseOne sync.Once
}

func newCountingOSV(t *testing.T) *countingOSV {
	t.Helper()
	f := &countingOSV{release: make(chan struct{})}
	f.server = httptest.NewServer(http.HandlerFunc(f.handle))
	t.Cleanup(func() {
		f.unblock()
		f.server.Close()
	})
	return f
}

func (f *countingOSV) unblock() {
	f.releaseOne.Do(func() { close(f.release) })
}

func (f *countingOSV) handle(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/v1/querybatch" {
		http.NotFound(w, r)
		return
	}
	f.queries.Add(1)
	switch f.mode.Load() {
	case 1:
		select {
		case <-f.release:
		case <-r.Context().Done():
			return
		}
	case 2:
		select {
		case <-r.Context().Done():
		case <-f.release:
		}
		return
	}
	var body struct {
		Queries []json.RawMessage `json:"queries"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	results := make([]map[string]any, len(body.Queries))
	for i := range results {
		results[i] = map[string]any{}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"results": results})
}

func (f *countingOSV) waitQueries(t *testing.T, want int32) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if f.queries.Load() >= want {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("expected at least %d OSV queries, got %d", want, f.queries.Load())
}

func packageFilesForVersion(version string) map[string]string {
	return map[string]string{
		"package.json": `{"name":"demo","dependencies":{"pkg-a":"^1.0.0"}}`,
		"package-lock.json": `{"lockfileVersion":3,"packages":{"node_modules/pkg-a":{"version":"` +
			version + `","resolved":"https://registry.npmjs.org/pkg-a/-/pkg-a-` + version + `.tgz"}}}`,
	}
}

func manyPackageFiles(count int) map[string]string {
	var deps, pkgs []string
	for i := 0; i < count; i++ {
		name := fmt.Sprintf("pkg-%03d", i)
		deps = append(deps, fmt.Sprintf(`"%s":"^1.0.0"`, name))
		pkgs = append(pkgs, fmt.Sprintf(`"node_modules/%s":{"version":"1.0.0","resolved":"https://registry.npmjs.org/%s/-/%s-1.0.0.tgz"}`, name, name, name))
	}
	return map[string]string{
		"package.json":      `{"name":"many","dependencies":{` + strings.Join(deps, ",") + `}}`,
		"package-lock.json": `{"lockfileVersion":3,"packages":{` + strings.Join(pkgs, ",") + `}}`,
	}
}

func waitAuditTerminal(t *testing.T, svc *Service, projectID, id string) AuditRecord {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		rec, err := svc.GetAudit(projectID, id)
		if err != nil {
			t.Fatalf("GetAudit(%s): %v", id, err)
		}
		if rec.Status != "scanning" {
			return rec
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("audit %s did not reach a terminal state: %+v", id, mustAudit(t, svc, projectID, id))
	return AuditRecord{}
}

func mustAudit(t *testing.T, svc *Service, projectID, id string) AuditRecord {
	t.Helper()
	rec, err := svc.GetAudit(projectID, id)
	if err != nil {
		return AuditRecord{}
	}
	return rec
}

func TestAuditPreviewPaginationBoundsAndOverflow(t *testing.T) {
	ctx := context.Background()
	// Empty eligible scope: page 1 is the only valid empty page.
	emptySvc := NewService(newMemSource(map[string]string{"package.json": `{"name":"empty"}`}), t.TempDir())
	empty, err := emptySvc.PreviewAuditConsent(ctx, "p1", "highcode", 1, "", 1)
	if err != nil {
		t.Fatal(err)
	}
	if empty.Eligible != 0 || len(empty.Coordinates) != 0 || empty.HasMore || empty.NextCursor != "" {
		t.Fatalf("unexpected empty preview page: %+v", empty)
	}
	if _, err := emptySvc.PreviewAuditConsent(ctx, "p1", "highcode", 1, "", 2); err == nil || !strings.Contains(err.Error(), "invalid_cursor") {
		t.Fatalf("expected invalid_cursor for page 2 of empty scope, got %v", err)
	}

	// Exactly one full page: page 1 is final and page 2 is out of range (not an empty success).
	fiftySvc := NewService(newMemSource(manyPackageFiles(50)), t.TempDir())
	full, err := fiftySvc.PreviewAuditConsent(ctx, "p1", "highcode", 1, "", 1)
	if err != nil {
		t.Fatal(err)
	}
	if full.Eligible != 50 || len(full.Coordinates) != 50 || full.HasMore || full.NextCursor != "" {
		t.Fatalf("unexpected full-page preview: eligible=%d len=%d hasMore=%v", full.Eligible, len(full.Coordinates), full.HasMore)
	}
	if _, err := fiftySvc.PreviewAuditConsent(ctx, "p1", "highcode", 1, "", 2); err == nil || !strings.Contains(err.Error(), "invalid_cursor") {
		t.Fatalf("expected invalid_cursor for page past exact final page, got %v", err)
	}

	// 55 eligible coordinates: page 2 is the final partial page; extreme positive page must not overflow.
	fiftyFiveSvc := NewService(newMemSource(manyPackageFiles(55)), t.TempDir())
	page1, err := fiftyFiveSvc.PreviewAuditConsent(ctx, "p1", "highcode", 1, "", 1)
	if err != nil {
		t.Fatal(err)
	}
	page2, err := fiftyFiveSvc.PreviewAuditConsent(ctx, "p1", "highcode", 1, "", 2)
	if err != nil {
		t.Fatal(err)
	}
	if page1.Eligible != 55 || len(page1.Coordinates) != 50 || !page1.HasMore || page1.NextCursor != "2" {
		t.Fatalf("unexpected page 1: %+v", page1)
	}
	if page2.Eligible != 55 || len(page2.Coordinates) != 5 || page2.HasMore || page2.NextCursor != "" {
		t.Fatalf("unexpected final page: eligible=%d len=%d hasMore=%v next=%q", page2.Eligible, len(page2.Coordinates), page2.HasMore, page2.NextCursor)
	}
	if _, err := fiftyFiveSvc.PreviewAuditConsent(ctx, "p1", "highcode", 1, "", 3); err == nil || !strings.Contains(err.Error(), "invalid_cursor") {
		t.Fatalf("expected invalid_cursor for page 3, got %v", err)
	}
	maxInt := int(^uint(0) >> 1)
	for _, page := range []int{0, -1, 3, maxInt, maxInt - 1} {
		if _, err := fiftyFiveSvc.PreviewAuditConsent(ctx, "p1", "highcode", 1, "", page); err == nil || !strings.Contains(err.Error(), "invalid_cursor") {
			t.Fatalf("expected invalid_cursor for page %d, got %v", page, err)
		}
	}
}

func TestAuditStartSingleflightConcurrentSameScope(t *testing.T) {
	ctx := context.Background()
	fake := newCountingOSV(t)
	fake.mode.Store(1)
	ms := newMemSource(packageFilesForVersion("1.0.0"))
	svc := NewService(ms, t.TempDir(), WithOSVClient(NewOSVClientWithBaseURL(fake.server.URL)))
	g, err := svc.Build(ctx, "p1", "highcode", 1)
	if err != nil {
		t.Fatal(err)
	}
	consent, _ := approveAuditScopeForTest(t, svc, "actor-1", "p1", "highcode", g.Revision, "")

	const callers = 8
	start := make(chan struct{})
	var ready sync.WaitGroup
	ready.Add(callers)
	type result struct {
		rec AuditRecord
		err error
	}
	results := make(chan result, callers)
	for i := 0; i < callers; i++ {
		go func() {
			ready.Done()
			<-start
			rec, callErr := svc.StartAudit(ctx, "actor-1", "p1", "highcode", AuditRequest{ConsentID: consent.ID, Revision: g.Revision, Confirm: true})
			results <- result{rec: rec, err: callErr}
		}()
	}
	ready.Wait()
	close(start)
	var firstID string
	for i := 0; i < callers; i++ {
		res := <-results
		if res.err != nil {
			t.Fatalf("concurrent start %d failed: %v", i, res.err)
		}
		if firstID == "" {
			firstID = res.rec.ID
		}
		if res.rec.ID == "" || res.rec.ID != firstID {
			t.Fatalf("concurrent same-scope starts must singleflight to one audit: got %q want %q", res.rec.ID, firstID)
		}
		if res.rec.Status != "scanning" {
			t.Fatalf("expected shared scanning audit, got %s", res.rec.Status)
		}
	}
	fake.waitQueries(t, 1)
	time.Sleep(50 * time.Millisecond)
	if got := fake.queries.Load(); got != 1 {
		t.Fatalf("duplicate concurrent scan started: expected 1 OSV query, got %d", got)
	}
	fake.unblock()
	rec := waitAuditTerminal(t, svc, "p1", firstID)
	if rec.Status != "completed" {
		t.Fatalf("expected completed shared audit, got %s error=%+v", rec.Status, rec.Error)
	}
	if got := fake.queries.Load(); got != 1 {
		t.Fatalf("expected exactly 1 OSV query after completion, got %d", got)
	}
}

func TestAuditQueueSaturationBackpressureAndRetry(t *testing.T) {
	ctx := context.Background()
	fake := newCountingOSV(t)
	fake.mode.Store(1)
	ms := newMemSource(packageFilesForVersion("1.0.1"))
	for rev := int64(2); rev <= 7; rev++ {
		ms.addRevision(rev, packageFilesForVersion(fmt.Sprintf("1.0.%d", rev)))
	}
	svc := NewService(ms, t.TempDir(), WithOSVClient(NewOSVClientWithBaseURL(fake.server.URL)))

	approveForRevision := func(rev int64) AuditConsentRecord {
		g, err := svc.Build(ctx, "p1", "highcode", rev)
		if err != nil {
			t.Fatal(err)
		}
		consent, _ := approveAuditScopeForTest(t, svc, "actor-1", "p1", "highcode", rev, "")
		if g.Revision != rev {
			t.Fatalf("unexpected revision %d", g.Revision)
		}
		return consent
	}

	consents := make([]AuditConsentRecord, 8)
	for rev := int64(1); rev <= 7; rev++ {
		consents[rev] = approveForRevision(rev)
	}
	startAudit := func(rev int64) (AuditRecord, error) {
		return svc.StartAudit(ctx, "actor-1", "p1", "highcode", AuditRequest{
			ConsentID: consents[rev].ID, Revision: rev, Confirm: true,
		})
	}

	var active []AuditRecord
	for rev := int64(1); rev <= auditMaxConcurrentScans; rev++ {
		rec, err := startAudit(rev)
		if err != nil {
			t.Fatalf("start active %d: %v", rev, err)
		}
		active = append(active, rec)
	}
	fake.waitQueries(t, int32(auditMaxConcurrentScans))

	var pending []AuditRecord
	for rev := int64(auditMaxConcurrentScans + 1); rev <= auditMaxConcurrentScans+auditMaxPendingScans; rev++ {
		rec, err := startAudit(rev)
		if err != nil {
			t.Fatalf("start pending %d: %v", rev, err)
		}
		if rec.Status != "scanning" {
			t.Fatalf("expected pending audit %d to be admitted as scanning, got %s", rev, rec.Status)
		}
		pending = append(pending, rec)
	}
	if got := fake.queries.Load(); got != int32(auditMaxConcurrentScans) {
		t.Fatalf("pending audits must not start OSV requests while slots are full: got %d queries", got)
	}
	overflowRev := int64(auditMaxConcurrentScans + auditMaxPendingScans + 1)
	if _, err := startAudit(overflowRev); err == nil {
		t.Fatal("expected typed backpressure when queue is full")
	} else {
		pdErr, ok := err.(*Error)
		if !ok || pdErr.Code != "scan_queue_full" || pdErr.Status != 429 || !pdErr.Retryable {
			t.Fatalf("expected retryable 429 scan_queue_full, got %#v", err)
		}
	}
	if got := fake.queries.Load(); got != int32(auditMaxConcurrentScans) {
		t.Fatalf("rejected audit must not send OSV requests: got %d queries", got)
	}

	fake.unblock()
	for _, rec := range append(append([]AuditRecord{}, active...), pending...) {
		done := waitAuditTerminal(t, svc, "p1", rec.ID)
		if done.Status != "completed" {
			t.Fatalf("admitted audit %s did not complete: %s error=%+v", rec.ID, done.Status, done.Error)
		}
	}
	if got := fake.queries.Load(); got != int32(auditMaxConcurrentScans+auditMaxPendingScans) {
		t.Fatalf("expected %d OSV queries after queued work drained, got %d", auditMaxConcurrentScans+auditMaxPendingScans, got)
	}

	// Once capacity drains, retrying the rejected approved scope succeeds and completes cleanly.
	retried, err := startAudit(overflowRev)
	if err != nil {
		t.Fatalf("retry after queue drained failed: %v", err)
	}
	done := waitAuditTerminal(t, svc, "p1", retried.ID)
	if done.Status != "completed" {
		t.Fatalf("retried audit did not complete: %s error=%+v", done.Status, done.Error)
	}
	if got := fake.queries.Load(); got != int32(auditMaxConcurrentScans+auditMaxPendingScans+1) {
		t.Fatalf("expected one retry OSV query, got %d", got)
	}
}

func TestAuditTimeoutCleanupAndRetry(t *testing.T) {
	ctx := context.Background()
	fake := newCountingOSV(t)
	fake.mode.Store(2)
	ms := newMemSource(packageFilesForVersion("1.0.0"))
	svc := NewService(ms, t.TempDir(),
		WithOSVClient(NewOSVClientWithBaseURL(fake.server.URL)),
		WithAuditTimeout(150*time.Millisecond),
	)
	g, err := svc.Build(ctx, "p1", "highcode", 1)
	if err != nil {
		t.Fatal(err)
	}
	consent, _ := approveAuditScopeForTest(t, svc, "actor-1", "p1", "highcode", g.Revision, "")
	rec, err := svc.StartAudit(ctx, "actor-1", "p1", "highcode", AuditRequest{ConsentID: consent.ID, Revision: g.Revision, Confirm: true})
	if err != nil {
		t.Fatal(err)
	}
	fake.waitQueries(t, 1)
	failed := waitAuditTerminal(t, svc, "p1", rec.ID)
	if failed.Status != "failed" || failed.AuditComplete || !failed.Retryable || failed.Error == nil {
		t.Fatalf("expected truthful retryable timeout failure, got %+v", failed)
	}
	if failed.Error.Code != "scan_timeout" || !failed.Error.Retryable {
		t.Fatalf("expected scan_timeout retryable error, got %+v", failed.Error)
	}
	svc.scanMu.Lock()
	activeCount, pendingCount := len(svc.activeAudits), svc.pendingScans
	svc.scanMu.Unlock()
	if activeCount != 0 || pendingCount != 0 {
		t.Fatalf("timeout must clean up active/pending state: active=%d pending=%d", activeCount, pendingCount)
	}

	fake.mode.Store(0)
	retry, err := svc.StartAudit(ctx, "actor-1", "p1", "highcode", AuditRequest{ConsentID: consent.ID, Revision: g.Revision, Confirm: true})
	if err != nil {
		t.Fatalf("retry after timeout failed: %v", err)
	}
	if retry.ID == rec.ID {
		t.Fatal("retry after timeout must create a new operation, not return the failed record")
	}
	done := waitAuditTerminal(t, svc, "p1", retry.ID)
	if done.Status != "completed" || !done.AuditComplete || done.Retryable {
		t.Fatalf("retry did not complete cleanly: %+v", done)
	}
	if got := fake.queries.Load(); got < 2 {
		t.Fatalf("expected a second OSV query on retry, got %d", got)
	}
}
