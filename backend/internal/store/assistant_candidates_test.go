package store_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
)

func newCandidateRepo(t *testing.T) (*store.Repo, *gorm.DB) {
	t.Helper()
	db, err := store.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Migrate(db); err != nil {
		t.Fatal(err)
	}
	return store.NewRepo(db), db
}

func cand(id, account, project, digest, status string) *domain.AssistantCandidate {
	return &domain.AssistantCandidate{
		ID: id, AccountID: account, ProjectID: project, BaseRevision: "rev-1", Digest: digest,
		Status: status, Payload: `{"screens":[]}`, Diagnostics: `["first cause"]`,
	}
}

func TestCandidateIsIdempotentOnDigestAndScopedToAccountAndProject(t *testing.T) {
	repo, _ := newCandidateRepo(t)
	ctx := context.Background()

	if err := repo.SaveAssistantCandidate(ctx, cand("c1", "acct-a", "p1", "d1", domain.CandidateRejected)); err != nil {
		t.Fatal(err)
	}
	// Same payload digest again: refreshed in place, never duplicated.
	again := cand("c2", "acct-a", "p1", "d1", domain.CandidateStaged)
	again.Diagnostics = `["updated"]`
	if err := repo.SaveAssistantCandidate(ctx, again); err != nil {
		t.Fatal(err)
	}
	got, err := repo.LatestAssistantCandidate(ctx, "acct-a", "p1")
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != "c1" || got.Status != domain.CandidateStaged || got.Diagnostics != `["updated"]` {
		t.Fatalf("expected the original row refreshed, got %+v", got)
	}

	// Another account or another project never sees it.
	if _, err := repo.LatestAssistantCandidate(ctx, "acct-b", "p1"); !errors.Is(err, store.ErrCandidateNotFound) {
		t.Fatalf("other account must not see the candidate, got %v", err)
	}
	if _, err := repo.LatestAssistantCandidate(ctx, "acct-a", "p2"); !errors.Is(err, store.ErrCandidateNotFound) {
		t.Fatalf("other project must not see the candidate, got %v", err)
	}
	if err := repo.DeleteAssistantCandidate(ctx, "acct-b", "p1", "c1"); !errors.Is(err, store.ErrCandidateNotFound) {
		t.Fatalf("other account must not delete the candidate, got %v", err)
	}
	if err := repo.DeleteAssistantCandidate(ctx, "acct-a", "p1", "c1"); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.LatestAssistantCandidate(ctx, "acct-a", "p1"); !errors.Is(err, store.ErrCandidateNotFound) {
		t.Fatalf("a discarded candidate must be gone, got %v", err)
	}
}

func TestCandidateRetentionIsBoundedAndExpires(t *testing.T) {
	repo, db := newCandidateRepo(t)
	ctx := context.Background()

	for i := 1; i <= domain.MaxCandidatesPerProject+3; i++ {
		c := cand(fmt.Sprintf("c%d", i), "acct-a", "p1", fmt.Sprintf("d%d", i), domain.CandidateRejected)
		if err := repo.SaveAssistantCandidate(ctx, c); err != nil {
			t.Fatal(err)
		}
		time.Sleep(2 * time.Millisecond)
	}
	latest, err := repo.LatestAssistantCandidate(ctx, "acct-a", "p1")
	if err != nil {
		t.Fatal(err)
	}
	if latest.Digest != fmt.Sprintf("d%d", domain.MaxCandidatesPerProject+3) {
		t.Fatalf("latest must be the newest candidate, got %s", latest.Digest)
	}

	// An expired candidate is no longer returned and is purged.
	expired := cand("old", "acct-z", "p9", "dz", domain.CandidateRejected)
	if err := repo.SaveAssistantCandidate(ctx, expired); err != nil {
		t.Fatal(err)
	}
	if err := db.WithContext(ctx).Exec("UPDATE assistant_candidates SET expires_at = ? WHERE id = ?", time.Now().UTC().Add(-time.Hour), "old").Error; err != nil {
		t.Fatal(err)
	}
	if _, err := repo.LatestAssistantCandidate(ctx, "acct-z", "p9"); !errors.Is(err, store.ErrCandidateNotFound) {
		t.Fatalf("an expired candidate must not be returned, got %v", err)
	}
	n, err := repo.PurgeExpiredAssistantCandidates(ctx)
	if err != nil || n != 1 {
		t.Fatalf("purge removed %d (err %v), want 1", n, err)
	}
}
