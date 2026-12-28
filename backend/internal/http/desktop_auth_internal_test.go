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

	id, err := m.create("instance-a", "/projects/p1")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := m.pendingForBrowser(id); !ok {
		t.Fatal("fresh transaction should be available to the browser")
	}
	if status, _, _, matched := m.consume(id, "instance-b"); matched {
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
			status, _, sess, matched := m.consume(id, "instance-a")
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
	id2, _ := m.create("instance-a", "/projects")
	if !m.complete(id2, &oidcclient.AuthSession{User: oidcclient.AuthUser{Sub: "u3"}}) {
		t.Fatal("complete id2")
	}
	now = now.Add(desktopCompletionTTL + time.Second)
	if status, _, sess, _ := m.consume(id2, "instance-a"); status != "expired" || sess != nil {
		t.Fatalf("expired completion = %q", status)
	}

	// Browser handoff expires after desktopTxTTL.
	id3, _ := m.create("instance-a", "/projects")
	now = now.Add(desktopTxTTL + time.Second)
	if _, ok := m.pendingForBrowser(id3); ok {
		t.Fatal("expired browser transaction must be rejected")
	}
	if status, _, _, _ := m.consume(id3, "instance-a"); status != "expired" {
		t.Fatalf("expired transaction status = %q", status)
	}

	// Cancellation is bound to the initiating instance.
	id4, _ := m.create("instance-a", "/projects")
	if found, allowed := m.cancel(id4, "instance-b"); !found || allowed {
		t.Fatal("wrong instance must not cancel transaction")
	}
	if found, allowed := m.cancel(id4, "instance-a"); !found || !allowed {
		t.Fatal("owning instance should cancel transaction")
	}
	if status, _, _, _ := m.consume(id4, "instance-a"); status != "cancelled" {
		t.Fatalf("cancelled status = %q", status)
	}
}

func TestDesktopAuthManagerBoundsConcurrentTransactions(t *testing.T) {
	m := newDesktopAuthManager()
	for i := 0; i < desktopMaxTx+20; i++ {
		if _, err := m.create("instance-a", "/projects"); err != nil {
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
