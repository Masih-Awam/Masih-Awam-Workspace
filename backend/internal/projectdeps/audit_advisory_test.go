package projectdeps

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type advisoryOSV struct {
	server       *httptest.Server
	ids          []string
	detailDelay  time.Duration
	blockDetails atomic.Bool

	mu           sync.Mutex
	requestedIDs []string
	detailCalls  atomic.Int32
	queryCalls   atomic.Int32
	inflight     atomic.Int32
	maxInflight  atomic.Int32
	release      chan struct{}
	releaseOnce  sync.Once
}

func newAdvisoryOSV(t *testing.T, ids []string, detailDelay time.Duration) *advisoryOSV {
	t.Helper()
	f := &advisoryOSV{ids: ids, detailDelay: detailDelay, release: make(chan struct{})}
	f.server = httptest.NewServer(http.HandlerFunc(f.handle))
	t.Cleanup(func() {
		f.unblock()
		f.server.Close()
	})
	return f
}

func (f *advisoryOSV) unblock() {
	f.releaseOnce.Do(func() { close(f.release) })
}

func (f *advisoryOSV) handle(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.URL.Path == "/v1/querybatch":
		f.queryCalls.Add(1)
		var body struct {
			Queries []json.RawMessage `json:"queries"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		vulns := make([]map[string]any, len(f.ids))
		for i, id := range f.ids {
			vulns[i] = map[string]any{"id": id}
		}
		results := make([]map[string]any, len(body.Queries))
		for i := range results {
			results[i] = map[string]any{"vulns": vulns}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"results": results})
	case strings.HasPrefix(r.URL.Path, "/v1/vulns/"):
		id := strings.TrimPrefix(r.URL.Path, "/v1/vulns/")
		f.detailCalls.Add(1)
		f.mu.Lock()
		f.requestedIDs = append(f.requestedIDs, id)
		f.mu.Unlock()
		cur := f.inflight.Add(1)
		defer f.inflight.Add(-1)
		for {
			old := f.maxInflight.Load()
			if cur <= old || f.maxInflight.CompareAndSwap(old, cur) {
				break
			}
		}
		if f.blockDetails.Load() {
			select {
			case <-r.Context().Done():
				return
			case <-f.release:
				return
			}
		}
		if f.detailDelay > 0 {
			select {
			case <-time.After(f.detailDelay):
			case <-r.Context().Done():
				return
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"id": id, "summary": "Advisory " + id})
	default:
		http.NotFound(w, r)
	}
}

func (f *advisoryOSV) requested() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := append([]string{}, f.requestedIDs...)
	sort.Strings(out)
	return out
}

func TestAuditAdvisoryDetailFetchConcurrencyAndRaceSafety(t *testing.T) {
	ctx := context.Background()
	ids := []string{"GHSA-0001", "GHSA-0002", "GHSA-0003", "GHSA-0004", "GHSA-0005", "GHSA-0006"}
	fake := newAdvisoryOSV(t, ids, 25*time.Millisecond)
	svc := NewService(newMemSource(packageFilesForVersion("1.0.0")), t.TempDir(),
		WithOSVClient(NewOSVClientWithBaseURL(fake.server.URL)))
	g, err := svc.Build(ctx, "p1", "highcode", 1)
	if err != nil {
		t.Fatal(err)
	}
	consent, _ := approveAuditScopeForTest(t, svc, "actor-1", "p1", "highcode", g.Revision, "")
	started, err := svc.StartAudit(ctx, "actor-1", "p1", "highcode", AuditRequest{
		ConsentID: consent.ID, Revision: g.Revision, Confirm: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	done := waitAuditTerminal(t, svc, "p1", started.ID)
	if done.Status != "completed" || !done.AuditComplete || done.Retryable {
		t.Fatalf("expected completed audit, got status=%s complete=%v retryable=%v error=%+v", done.Status, done.AuditComplete, done.Retryable, done.Error)
	}
	if got := fake.queryCalls.Load(); got != 1 {
		t.Fatalf("expected 1 querybatch request, got %d", got)
	}
	if got := fake.detailCalls.Load(); got != int32(len(ids)) {
		t.Fatalf("expected %d advisory detail requests, got %d", len(ids), got)
	}
	if got := fake.maxInflight.Load(); got > 2 {
		t.Fatalf("advisory detail fetching exceeded concurrency limit 2: max inflight %d", got)
	} else if got < 2 {
		t.Fatalf("expected advisory detail fetching to use 2 concurrent requests, got max %d", got)
	}
	if len(done.Findings) != len(ids) || done.DistinctAdvisories != len(ids) {
		t.Fatalf("expected all %d findings, got findings=%d distinct=%d", len(ids), len(done.Findings), done.DistinctAdvisories)
	}
	if got, want := fake.requested(), append([]string{}, ids...); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("unexpected requested advisory set: got %v want %v", got, want)
	}
}

func TestAuditAdvisoryDetailLimitIsDeterministic(t *testing.T) {
	ctx := context.Background()
	ids := make([]string, 510)
	for i := range ids {
		ids[i] = fmt.Sprintf("GHSA-%04d", i)
	}
	fake := newAdvisoryOSV(t, ids, 0)
	svc := NewService(newMemSource(packageFilesForVersion("1.0.0")), t.TempDir(),
		WithOSVClient(NewOSVClientWithBaseURL(fake.server.URL)))
	g, err := svc.Build(ctx, "p1", "highcode", 1)
	if err != nil {
		t.Fatal(err)
	}
	consent, _ := approveAuditScopeForTest(t, svc, "actor-1", "p1", "highcode", g.Revision, "")
	started, err := svc.StartAudit(ctx, "actor-1", "p1", "highcode", AuditRequest{
		ConsentID: consent.ID, Revision: g.Revision, Confirm: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	done := waitAuditTerminal(t, svc, "p1", started.ID)
	if done.Status != "partial" || done.AuditComplete || !done.Retryable {
		t.Fatalf("expected truthful partial advisory-cap result, got status=%s complete=%v retryable=%v error=%+v", done.Status, done.AuditComplete, done.Retryable, done.Error)
	}
	if done.Error == nil || done.Error.Code != "scan_partial" || !strings.Contains(done.Error.Detail, "osv_advisory_cap") || !done.Error.Retryable {
		t.Fatalf("expected retryable scan_partial with osv_advisory_cap, got %+v", done.Error)
	}
	if got := fake.queryCalls.Load(); got != 1 {
		t.Fatalf("expected 1 querybatch request, got %d", got)
	}
	if got := fake.detailCalls.Load(); got != auditMaxAdvisoryLookups {
		t.Fatalf("expected exactly %d advisory detail lookups, got %d", auditMaxAdvisoryLookups, got)
	}
	want := make(map[string]bool, auditMaxAdvisoryLookups)
	for _, id := range ids[:auditMaxAdvisoryLookups] {
		want[id] = true
	}
	requested := fake.requested()
	if len(requested) != auditMaxAdvisoryLookups {
		t.Fatalf("expected %d unique advisory ids, got %d", auditMaxAdvisoryLookups, len(requested))
	}
	for _, id := range requested {
		if !want[id] {
			t.Fatalf("non-deterministic advisory lookup outside sorted first %d: %s", auditMaxAdvisoryLookups, id)
		}
	}
	if len(done.Findings) != auditMaxAdvisoryLookups {
		t.Fatalf("expected %d findings for the capped lookup set, got %d", auditMaxAdvisoryLookups, len(done.Findings))
	}
}

func TestAuditAdvisoryDetailTimeoutCleanupAndRetry(t *testing.T) {
	ctx := context.Background()
	ids := []string{"GHSA-1001", "GHSA-1002"}
	fake := newAdvisoryOSV(t, ids, 0)
	fake.blockDetails.Store(true)
	svc := NewService(newMemSource(packageFilesForVersion("1.0.0")), t.TempDir(),
		WithOSVClient(NewOSVClientWithBaseURL(fake.server.URL)),
		WithAuditTimeout(150*time.Millisecond),
	)
	g, err := svc.Build(ctx, "p1", "highcode", 1)
	if err != nil {
		t.Fatal(err)
	}
	consent, _ := approveAuditScopeForTest(t, svc, "actor-1", "p1", "highcode", g.Revision, "")
	started, err := svc.StartAudit(ctx, "actor-1", "p1", "highcode", AuditRequest{
		ConsentID: consent.ID, Revision: g.Revision, Confirm: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	done := waitAuditTerminal(t, svc, "p1", started.ID)
	if done.Status != "failed" || done.AuditComplete || !done.Retryable || done.Error == nil {
		t.Fatalf("expected retryable timeout failure, got %+v", done)
	}
	if done.Error.Code != "scan_timeout" || !done.Error.Retryable {
		t.Fatalf("expected scan_timeout retryable error, got %+v", done.Error)
	}
	svc.scanMu.Lock()
	active, pending := len(svc.activeAudits), svc.pendingScans
	svc.scanMu.Unlock()
	if active != 0 || pending != 0 {
		t.Fatalf("detail timeout must clean up active/pending state: active=%d pending=%d", active, pending)
	}

	fake.unblock()
	fake.blockDetails.Store(false)
	retry, err := svc.StartAudit(ctx, "actor-1", "p1", "highcode", AuditRequest{
		ConsentID: consent.ID, Revision: g.Revision, Confirm: true,
	})
	if err != nil {
		t.Fatalf("retry after advisory detail timeout failed: %v", err)
	}
	if retry.ID == started.ID {
		t.Fatal("retry must start a new operation after timeout")
	}
	finished := waitAuditTerminal(t, svc, "p1", retry.ID)
	if finished.Status != "completed" || !finished.AuditComplete || finished.Retryable {
		t.Fatalf("retry did not complete cleanly: %+v", finished)
	}
	if len(finished.Findings) != len(ids) {
		t.Fatalf("expected %d findings on retry, got %d", len(ids), len(finished.Findings))
	}
	if got := fake.detailCalls.Load(); got < int32(len(ids)*2) {
		t.Fatalf("expected detail requests for initial attempt and retry, got %d", got)
	}
}
