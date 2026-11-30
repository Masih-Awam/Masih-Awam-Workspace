package store_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
)

func TestQueryHistoryStoreLifecycle(t *testing.T) {
	db, err := store.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Migrate(db); err != nil {
		t.Fatal(err)
	}
	repo := store.NewRepo(db)
	ctx := context.Background()

	base := time.Now().UTC().Add(-time.Minute)
	for i := 1; i <= 3; i++ {
		if err := repo.CreateQueryHistory(ctx, &domain.QueryHistory{
			ID:         fmt.Sprintf("qh-%d", i),
			ProjectID:  "p1",
			ExecutedBy: "admin@masihawam.com",
			Engine:     "postgres",
			Schema:     "public",
			SQL:        fmt.Sprintf("SELECT %d", i),
			ReadOnly:   true,
			Status:     domain.QueryStatusOK,
			RowCount:   1,
			DurationMs: 5,
			CreatedAt:  base.Add(time.Duration(i) * time.Second),
		}); err != nil {
			t.Fatal(err)
		}
	}

	items, err := repo.ListQueryHistory(ctx, "p1", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 3 || items[0].ID != "qh-3" || items[2].ID != "qh-1" {
		t.Fatalf("unexpected history order/count: %+v", items)
	}

	if err := repo.DeleteProjectQueryHistory(ctx, "p1"); err != nil {
		t.Fatal(err)
	}
	items, err = repo.ListQueryHistory(ctx, "p1", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 0 {
		t.Fatalf("expected 0 items after delete, got %d", len(items))
	}
}
