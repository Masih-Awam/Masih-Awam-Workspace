package httpapi

import (
	"sync"
	"testing"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/oidcclient"
)

func TestDesktopAuthManagerExpiryWrongInstanceAndAtomicConsume(t *testing.T) {
	m := newDesktopAuthManager()
	now := time.Unix(1_800_000_000, 0).UTC()
	m.now = func() time.Time { return now }

	id, err := m.create("instance-a", "gen-a", "/projects/p1")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := m.pendingForBrowser(id); !ok {
		t.Fatal("fresh transaction should be available to the browser")
	}
	if status, _, _, matched := m.consume(id, "instance-b", "gen-a"); matched {
		t.Fatalf("wrong instance should not match, got status %q", status)
	}
	if !m.complete(id, &oidcclient.AuthSession{User: oidcclient.AuthUser{Sub: "u1", Email: "a@b.c"}, IDToken: "secret-id-token"}) {
		t.Fatal("complete should succeed once")
	}
	if m.complete(id, &oidcclient.AuthSession{User: oidcclient.AuthUser{Sub: "u2"}}) {
		t.Fatal("second complete must be rejected")
	}

	// Concurrent polling consumes the session exactly once.
	var wg sync.WaitGroup
	var mu sync.Mutex
	completions := 0
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			status, _, sess, matched := m.consume(id, "instance-a", "gen-a")
			if matched && status == "complete" && sess != nil {
				mu.Lock()
				completions++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if completions != 1 {
		t.Fatalf("session consumed %d times, want exactly 1", completions)
	}

	// Retained completed proofs expire after the completion TTL.
	id2, _ := m.create("instance-a", "gen-a", "/projects")
	if !m.complete(id2, &oidcclient.AuthSession{User: oidcclient.AuthUser{Sub: "u3"}}) {
		t.Fatal("complete id2")
	}
	now = now.Add(desktopCompletionTTL + time.Second)
	if status, _, sess, _ := m.consume(id2, "instance-a", "gen-a"); status != "expired" || sess != nil {
		t.Fatalf("expired completion = %q", status)
	}

	// Browser handoff expires after desktopTxTTL.
	id3, _ := m.create("instance-a", "gen-a", "/projects")
	now = now.Add(desktopTxTTL + time.Second)
	if _, ok := m.pendingForBrowser(id3); ok {
		t.Fatal("expired browser transaction must be rejected")
	}
	if status, _, _, _ := m.consume(id3, "instance-a", "gen-a"); status != "expired" {
		t.Fatalf("expired transaction status = %q", status)
	}

	// Cancellation is bound to the initiating instance.
	id4, _ := m.create("instance-a", "gen-a", "/projects")
	if found, allowed := m.cancel(id4, "instance-b", "gen-a"); !found || allowed {
		t.Fatal("wrong instance must not cancel transaction")
	}
	if found, allowed := m.cancel(id4, "instance-a", "gen-a"); !found || !allowed {
		t.Fatal("owning instance should cancel transaction")
	}
	if status, _, _, _ := m.consume(id4, "instance-a", "gen-a"); status != "cancelled" {
		t.Fatalf("cancelled status = %q", status)
	}
}

func TestDesktopAuthManagerBoundsConcurrentTransactions(t *testing.T) {
	m := newDesktopAuthManager()
	for i := 0; i < desktopMaxTx+20; i++ {
		if _, err := m.create("instance-a", "gen-a", "/projects"); err != nil {
			t.Fatal(err)
		}
	}
	m.mu.Lock()
	count := len(m.txs)
	m.mu.Unlock()
	if count > desktopMaxTx {
		t.Fatalf("transaction store grew unbounded: %d", count)
	}
}

func TestDesktopAuthManagerRejectsStaleGenerationAndCancelsInstance(t *testing.T) {
	m := newDesktopAuthManager()
	id, err := m.create("instance-a", "gen-1", "/projects")
	if err != nil {
		t.Fatal(err)
	}
	if status, _, _, matched := m.consume(id, "instance-a", "gen-2"); matched {
		t.Fatalf("stale desktop generation consumed transaction: %q", status)
	}
	if found, allowed := m.cancel(id, "instance-a", "gen-2"); !found || allowed {
		t.Fatal("stale generation must not cancel transaction")
	}
	if !m.complete(id, &oidcclient.AuthSession{User: oidcclient.AuthUser{Sub: "u1"}}) {
		t.Fatal("complete should succeed")
	}
	m.cancelInstance("instance-a", "")
	if status, _, sess, _ := m.consume(id, "instance-a", "gen-1"); status != "cancelled" || sess != nil {
		t.Fatalf("logout cancellation did not invalidate completed proof: %q %v", status, sess)
	}
}

func TestDesktopGitHubManagerCommitCancelLinearization(t *testing.T) {
	m := newDesktopGitHubManager()
	now := time.Unix(1_800_000_000, 0).UTC()
	m.now = func() time.Time { return now }
	item, err := m.create(desktopGitHubHandoff{
		InstanceID: "instance-a", InstanceGeneration: "gen-1", TxID: "tx-1",
		UserID: "user-a", SessionHash: "sess-1", Bearer: "bearer",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := m.beginCommit(item.ID, "instance-a", "gen-1", "sess-1", "user-a", func() bool { return true }); !ok {
		t.Fatal("beginCommit should succeed for active pending handoff")
	}
	// Cancellation during the exchange wins immediately and prevents the persistence gate.
	if _, allowed := m.cancel(item.ID, "instance-a", "gen-1", "sess-1", "user-a"); !allowed {
		t.Fatal("cancel during committing should be allowed")
	}
	if _, ok := m.preparePersistence(item.ID, "instance-a", "gen-1", "sess-1", "user-a", func() bool { return true }); ok {
		t.Fatal("cancelled in-flight handoff must not pass persistence gate")
	}
	if status, _, matched := m.consume(item.ID, "instance-a", "gen-1", "sess-1", "user-a"); !matched || status != "cancelled" {
		t.Fatalf("consume cancelled handoff = %q matched=%v", status, matched)
	}

	// Logout/session invalidation before persistence also fails closed.
	item2, err := m.create(desktopGitHubHandoff{
		InstanceID: "instance-a", InstanceGeneration: "gen-1", TxID: "tx-2",
		UserID: "user-a", SessionHash: "sess-1", Bearer: "bearer",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := m.beginCommit(item2.ID, "instance-a", "gen-1", "sess-1", "user-a", func() bool { return true }); !ok {
		t.Fatal("beginCommit item2 failed")
	}
	if _, ok := m.preparePersistence(item2.ID, "instance-a", "gen-1", "sess-1", "user-a", func() bool { return false }); ok {
		t.Fatal("handoff whose live session disappeared must not pass persistence gate")
	}
	if status, _, _ := m.consume(item2.ID, "instance-a", "gen-1", "sess-1", "user-a"); status != "cancelled" {
		t.Fatalf("inactive session handoff status = %q", status)
	}

	item3, err := m.create(desktopGitHubHandoff{
		InstanceID: "instance-a", InstanceGeneration: "gen-1", TxID: "tx-3",
		UserID: "user-a", SessionHash: "sess-1", Bearer: "bearer",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := m.beginCommit(item3.ID, "instance-a", "gen-1", "sess-1", "user-a", func() bool { return true }); !ok {
		t.Fatal("beginCommit item3 failed")
	}
	if _, ok := m.preparePersistence(item3.ID, "instance-a", "gen-1", "sess-1", "user-a", func() bool { return true }); !ok {
		t.Fatal("active in-flight handoff should pass persistence gate")
	}
	if !m.markCompleted(item3.ID) {
		t.Fatal("active in-flight handoff should complete")
	}
	if status, _, matched := m.consume(item3.ID, "instance-a", "gen-1", "sess-1", "user-a"); !matched || status != "complete" {
		t.Fatalf("consume completed handoff = %q matched=%v", status, matched)
	}
}
