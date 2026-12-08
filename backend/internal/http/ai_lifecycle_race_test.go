package httpapi_test

import (
	"context"
	"errors"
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
