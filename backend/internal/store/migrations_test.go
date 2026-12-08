package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
)

func TestMigrationJournalCRUD(t *testing.T) {
	ctx := context.Background()
	repo, _ := openTemp(t)

	v, err := repo.NextMigrationVersion(ctx, "p1")
	if err != nil || v != 1 {
		t.Fatalf("initial version = %d, err=%v", v, err)
	}

	m1 := &domain.MigrationJournal{
		ID:             "m1",
		ProjectID:      "p1",
		Version:        1,
		Status:         domain.MigrationApplied,
		Summary:        "Created 1 schema.",
		PublishedBy:    "admin@masihawam.com",
		Engine:         "postgres",
		StatementsJSON: `[{"schema":"billing","action":"create schema","sql":"CREATE SCHEMA \"billing\"","downSql":"DROP SCHEMA IF EXISTS \"billing\""}]`,
		SnapshotJSON:   `{"schemas":["public","billing"],"tables":[]}`,
		CreatedAt:      time.Now().UTC().Add(-time.Minute),
	}
	m2 := &domain.MigrationJournal{
		ID:             "m2",
		ProjectID:      "p1",
		Version:        2,
		Status:         domain.MigrationFailed,
		Summary:        "Failed.",
		PublishedBy:    "admin@masihawam.com",
		Engine:         "postgres",
		StatementsJSON: `[]`,
		SnapshotJSON:   `{}`,
		ErrorMessage:   "boom",
		CreatedAt:      time.Now().UTC(),
	}

	if err := repo.CreateMigration(ctx, m1); err != nil {
		t.Fatalf("create m1: %v", err)
	}
	if err := repo.CreateMigration(ctx, m2); err != nil {
		t.Fatalf("create m2: %v", err)
	}

	v, err = repo.NextMigrationVersion(ctx, "p1")
	if err != nil || v != 3 {
		t.Fatalf("next version = %d, err=%v", v, err)
	}

	latest, err := repo.LatestAppliedMigration(ctx, "p1")
	if err != nil || latest.ID != "m1" {
		t.Fatalf("latest applied: %+v %v", latest, err)
	}

	list, err := repo.ListMigrations(ctx, "p1")
	if err != nil || len(list) != 2 || list[0].Version != 2 || list[1].Version != 1 {
		t.Fatalf("list order: %+v %v", list, err)
	}

	if err := repo.MarkMigrationRolledBack(ctx, "p1", "m1", "admin@masihawam.com", time.Now().UTC()); err != nil {
		t.Fatalf("mark rolled back: %v", err)
	}
	if err := repo.MarkMigrationRolledBack(ctx, "p1", "m1", "admin@masihawam.com", time.Now().UTC()); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("second rollback should be ErrNotFound, got %v", err)
	}

	if err := repo.DeleteProjectMigrations(ctx, "p1"); err != nil {
		t.Fatalf("delete project migrations: %v", err)
	}
	list, _ = repo.ListMigrations(ctx, "p1")
	if len(list) != 0 {
		t.Fatalf("expected 0 migrations after delete, got %d", len(list))
	}
}

func TestPendingMigrationLifecycleAndUniqueVersion(t *testing.T) {
	ctx := context.Background()
	repo, _ := openTemp(t)

	p1 := &domain.MigrationJournal{
		ID:              "pend-1",
		ProjectID:       "p-rec",
		PlanFingerprint: "fp-abc",
		Summary:         "pending",
		PublishedBy:     "admin@masihawam.com",
		Engine:          "sqlite",
		StatementsJSON:  `[{"schema":"main","action":"create table","sql":"CREATE TABLE t(id int)"}]`,
		SnapshotJSON:    `{}`,
		CreatedAt:       time.Now().UTC(),
	}
	if err := repo.CreatePendingMigration(ctx, p1); err != nil {
		t.Fatalf("CreatePendingMigration: %v", err)
	}
	if p1.Version != 1 || p1.Status != domain.MigrationPending {
		t.Fatalf("expected v1 pending, got v=%d status=%q", p1.Version, p1.Status)
	}

	got, err := repo.LatestPendingMigration(ctx, "p-rec")
	if err != nil || got.ID != "pend-1" {
		t.Fatalf("LatestPendingMigration: %+v %v", got, err)
	}

	// Duplicate (project_id, version) must be rejected by the unique index.
	dup := &domain.MigrationJournal{
		ID:             "dup-1",
		ProjectID:      "p-rec",
		Version:        1,
		Status:         domain.MigrationApplied,
		Summary:        "dup",
		PublishedBy:    "admin@masihawam.com",
		Engine:         "sqlite",
		StatementsJSON: `[]`,
		SnapshotJSON:   `{}`,
		CreatedAt:      time.Now().UTC(),
	}
	if err := repo.CreateMigration(ctx, dup); err == nil {
		t.Fatalf("expected unique index error on duplicate (project_id, version)")
	}

	if err := repo.FinalizeMigration(ctx, "p-rec", "pend-1", domain.MigrationApplied, "ok", "", ""); err != nil {
		t.Fatalf("FinalizeMigration: %v", err)
	}
	if _, err := repo.LatestPendingMigration(ctx, "p-rec"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected no pending migration after finalize, got %v", err)
	}
}
