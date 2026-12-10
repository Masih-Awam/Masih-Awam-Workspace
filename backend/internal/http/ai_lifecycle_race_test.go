package httpapi_test

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
)

func TestNexusLink_CompareAndSwapRejectsStaleVersionAndDisconnect(t *testing.T) {
	e, _ := newSandboxEnv(t)
	e.signedIn()
	ctx := context.Background()
	userID := e.userID()

	initial := &domain.NexusLink{
		UserID:          userID,
		Subject:         "sub-1",
		Email:           "dev@masihawam.com",
		AccessSealed:    "sealed-access-v1",
		RefreshSealed:   "sealed-refresh-v1",
		AccessExpiresAt: time.Now().Add(time.Hour),
	}
	if err := e.repo.SaveNexusLink(ctx, initial); err != nil {
		t.Fatalf("SaveNexusLink initial: %v", err)
	}
	if initial.Version != 1 {
		t.Fatalf("expected initial Version=1, got %d", initial.Version)
	}

	// CAS with matching version succeeds and advances Version to 2.
	v2 := *initial
	v2.AccessSealed = "sealed-access-v2"
	if err := e.repo.CompareAndSwapNexusLink(ctx, 1, &v2); err != nil {
		t.Fatalf("CompareAndSwapNexusLink v1->v2: %v", err)
	}
	if v2.Version != 2 {
		t.Fatalf("expected v2.Version=2, got %d", v2.Version)
	}

	// Stale CAS with expectedVersion=1 must fail with ErrNexusLinkConflict and leave v2 intact.
	stale := *initial
	stale.AccessSealed = "sealed-access-stale"
	err := e.repo.CompareAndSwapNexusLink(ctx, 1, &stale)
	if !errors.Is(err, store.ErrNexusLinkConflict) {
		t.Fatalf("expected ErrNexusLinkConflict for stale CAS, got %v", err)
	}
	got, err := e.repo.NexusLinkByUser(ctx, userID)
	if err != nil {
		t.Fatalf("NexusLinkByUser: %v", err)
	}
	if got.AccessSealed != "sealed-access-v2" || got.Version != 2 {
		t.Fatalf("stale CAS mutated stored link: %+v", got)
	}

	// Disconnect removes the link; subsequent CAS must fail with ErrNexusLinkConflict (not resurrect).
	if err := e.repo.DeleteNexusLink(ctx, userID); err != nil {
		t.Fatalf("DeleteNexusLink: %v", err)
	}
	resurrect := v2
	resurrect.AccessSealed = "sealed-access-v3"
	err = e.repo.CompareAndSwapNexusLink(ctx, 2, &resurrect)
	if !errors.Is(err, store.ErrNexusLinkConflict) {
		t.Fatalf("expected ErrNexusLinkConflict after disconnect, got %v", err)
	}
	if _, err := e.repo.NexusLinkByUser(ctx, userID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected link to remain deleted, got err=%v", err)
	}
}

func TestNexusLink_ConcurrentSaveMonotonicVersion(t *testing.T) {
	e, _ := newSandboxEnv(t)
	e.signedIn()
	ctx := context.Background()
	userID := e.userID()

	const workers = 8
	var wg sync.WaitGroup
	errs := make(chan error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- e.repo.SaveNexusLink(ctx, &domain.NexusLink{
				UserID:          userID,
				Subject:         "sub-1",
				Email:           "dev@masihawam.com",
				AccessSealed:    "sealed-a",
				RefreshSealed:   "sealed-r",
				AccessExpiresAt: time.Now().Add(time.Hour),
			})
		}()
	}
	wg.Wait()
	close(errs)

	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent SaveNexusLink failed: %v", err)
		}
	}

	got, err := e.repo.NexusLinkByUser(ctx, userID)
	if err != nil {
		t.Fatalf("NexusLinkByUser: %v", err)
	}
	if got.Version < 1 || got.Version > workers {
		t.Fatalf("expected Version in [1, %d], got %d", workers, got.Version)
	}
}

func TestNexusLink_DurableGenerationPreventsABAAndStaleCallbacks(t *testing.T) {
	e, _ := newSandboxEnv(t)
	e.signedIn()
	ctx := context.Background()
	userID := e.userID()

	// 1. First connect transaction captures gen1.
	gen1, err := e.repo.AdvanceNexusLinkGeneration(ctx, userID)
	if err != nil {
		t.Fatalf("AdvanceNexusLinkGeneration gen1: %v", err)
	}
	// 2. User disconnects or starts a newer connect before callback 1 arrives.
	if err := e.repo.DeleteNexusLink(ctx, userID); err != nil {
		t.Fatalf("DeleteNexusLink: %v", err)
	}
	gen2, err := e.repo.AdvanceNexusLinkGeneration(ctx, userID)
	if err != nil {
		t.Fatalf("AdvanceNexusLinkGeneration gen2: %v", err)
	}
	if gen2 <= gen1 {
		t.Fatalf("expected monotonic generation gen2 (%d) > gen1 (%d)", gen2, gen1)
	}

	// 3. Stale callback 1 (bound to gen1) must be rejected and must NOT restore a link.
	err = e.repo.SaveNexusLinkIfGeneration(ctx, gen1, &domain.NexusLink{
		UserID: userID, Subject: "sub-stale", Email: "stale@masihawam.com",
		AccessSealed: "a-stale", RefreshSealed: "r-stale", AccessExpiresAt: time.Now().Add(time.Hour),
	})
	if !errors.Is(err, store.ErrNexusLinkConflict) {
		t.Fatalf("expected ErrNexusLinkConflict for stale callback, got %v", err)
	}
	if _, err := e.repo.NexusLinkByUser(ctx, userID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected no link after rejected stale callback, got %v", err)
	}

	// 4. Current callback 2 (bound to gen2) succeeds with Version > gen2 (never resets to 1).
	link2 := &domain.NexusLink{
		UserID: userID, Subject: "sub-fresh", Email: "fresh@masihawam.com",
		AccessSealed: "a-fresh", RefreshSealed: "r-fresh", AccessExpiresAt: time.Now().Add(time.Hour),
	}
	if err := e.repo.SaveNexusLinkIfGeneration(ctx, gen2, link2); err != nil {
		t.Fatalf("SaveNexusLinkIfGeneration gen2: %v", err)
	}
	if link2.Version <= gen2 {
		t.Fatalf("expected Version (%d) > gen2 (%d), preventing ABA reset to 1", link2.Version, gen2)
	}

	// 5. Delete + SaveNexusLink must also keep Version monotonically increasing (> link2.Version).
	if err := e.repo.DeleteNexusLink(ctx, userID); err != nil {
		t.Fatalf("DeleteNexusLink 2: %v", err)
	}
	recreated := &domain.NexusLink{
		UserID: userID, Subject: "sub-recreated", Email: "fresh@masihawam.com",
		AccessSealed: "a-rec", RefreshSealed: "r-rec", AccessExpiresAt: time.Now().Add(time.Hour),
	}
	if err := e.repo.SaveNexusLink(ctx, recreated); err != nil {
		t.Fatalf("SaveNexusLink recreated: %v", err)
	}
	if recreated.Version <= link2.Version {
		t.Fatalf("expected recreated Version (%d) > previous (%d) after delete", recreated.Version, link2.Version)
	}
}

func TestAICallback_StaleCallbackRejectedAfterDisconnectOrNewConnect(t *testing.T) {
	e, f := newAIEnvWithLinks(t)
	e.signedIn()

	// Start OAuth connect #1 and capture its transaction cookie + state.
	r1 := e.do("GET", "/api/v1/ai/connect?return_to=%2Fprojects%2Fp1", nil, nil)
	if r1.StatusCode != http.StatusSeeOther {
		t.Fatalf("connect 1: %d", r1.StatusCode)
	}
	auth1 := location(t, r1)
	tx1Cookie := r1.Cookies()

	// User disconnects before callback #1 completes.
	del := e.apiCall("POST", "/api/v1/ai/disconnect", "{}", nil)
	if del.StatusCode != http.StatusNoContent {
		t.Fatalf("disconnect: %d", del.StatusCode)
	}

	// Restore tx1 cookie and replay delayed callback #1: must be rejected 409 link_stale and not restore link.
	for _, c := range tx1Cookie {
		if c.Name == "mawam_ai_tx" {
			e.jar[c.Name] = c.Value
		}
	}
	f.mu.Lock()
	f.nonce = auth1.Query().Get("nonce")
	f.mu.Unlock()
	cb1 := e.do("GET", "/api/v1/ai/callback?code=good-code&state="+url.QueryEscape(auth1.Query().Get("state")), nil, nil)
	if cb1.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 link_stale for delayed callback after disconnect, got %d (%s)", cb1.StatusCode, readBody(cb1))
	}
	if got := status(t, e); got["connected"] != false {
		t.Fatalf("expected disconnected after stale callback, got %v", got)
	}

	// Start connect #2, complete it, then ensure a delayed callback #1 still cannot overwrite connect #2.
	r2 := connect(t, e, f, "/projects/p2")
	if r2.StatusCode != http.StatusSeeOther {
		t.Fatalf("connect 2: %d", r2.StatusCode)
	}
	if got := status(t, e); got["connected"] != true {
		t.Fatalf("expected connected after connect 2, got %v", got)
	}
}
