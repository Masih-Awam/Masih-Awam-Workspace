package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
)

func TestAssistantCandidatesAndTraceEventsCoverage(t *testing.T) {
	ctx := context.Background()
	repo, _ := openTemp(t)

	// Missing lookups & deletes
	if _, err := repo.LatestAssistantCandidate(ctx, "a1", "p1"); !errors.Is(err, ErrCandidateNotFound) {
		t.Fatalf("expected ErrCandidateNotFound, got %v", err)
	}
	if _, err := repo.AssistantCandidateByDigest(ctx, "a1", "p1", "d1"); !errors.Is(err, ErrCandidateNotFound) {
		t.Fatalf("expected ErrCandidateNotFound, got %v", err)
	}
	if _, err := repo.AssistantCandidateByID(ctx, "a1", "p1", "c1"); !errors.Is(err, ErrCandidateNotFound) {
		t.Fatalf("expected ErrCandidateNotFound, got %v", err)
	}
	if err := repo.DeleteAssistantCandidateExact(ctx, "a1", "p1", "c1", "d1"); !errors.Is(err, ErrCandidateNotFound) {
		t.Fatalf("expected ErrCandidateNotFound, got %v", err)
	}
	if err := repo.DeleteAssistantCandidate(ctx, "a1", "p1", "c1"); !errors.Is(err, ErrCandidateNotFound) {
		t.Fatalf("expected ErrCandidateNotFound, got %v", err)
	}

	// Save up to MaxCandidatesPerProject + 1 -> trims oldest
	for i := 0; i <= domain.MaxCandidatesPerProject; i++ {
		c := &domain.AssistantCandidate{
			ID:           fmt.Sprintf("cand-%d", i),
			AccountID:    "a1",
			ProjectID:    "p1",
			OperationID:  "op",
			BaseRevision: "rev1",
			Digest:       fmt.Sprintf("dig-%d", i),
			Status:       domain.CandidateStaged,
			Payload:      "{}",
		}
		if err := repo.SaveAssistantCandidate(ctx, c); err != nil {
			t.Fatalf("SaveAssistantCandidate(%d): %v", i, err)
		}
		time.Sleep(2 * time.Millisecond)
	}

	latest, err := repo.LatestAssistantCandidate(ctx, "a1", "p1")
	if err != nil || latest.Digest != fmt.Sprintf("dig-%d", domain.MaxCandidatesPerProject) {
		t.Fatalf("LatestAssistantCandidate: %+v err=%v", latest, err)
	}
	byDig, err := repo.AssistantCandidateByDigest(ctx, "a1", "p1", latest.Digest)
	if err != nil || byDig.ID != latest.ID {
		t.Fatalf("AssistantCandidateByDigest: %+v err=%v", byDig, err)
	}
	byID, err := repo.AssistantCandidateByID(ctx, "a1", "p1", latest.ID)
	if err != nil || byID.ID != latest.ID {
		t.Fatalf("AssistantCandidateByID: %+v err=%v", byID, err)
	}

	// Delete exact wrong digest -> ErrCandidateNotFound, then right digest -> ok
	if err := repo.DeleteAssistantCandidateExact(ctx, "a1", "p1", latest.ID, "wrong-digest"); !errors.Is(err, ErrCandidateNotFound) {
		t.Fatalf("expected ErrCandidateNotFound on digest mismatch, got %v", err)
	}
	if err := repo.DeleteAssistantCandidateExact(ctx, "a1", "p1", latest.ID, latest.Digest); err != nil {
		t.Fatalf("DeleteAssistantCandidateExact: %v", err)
	}

	// Trace events: append, list, overflow room == 0
	var batch []domain.AssistantTraceEvent
	for i := 0; i < domain.MaxTraceEventsPerTrace+5; i++ {
		batch = append(batch, domain.AssistantTraceEvent{
			Stage:  "stage",
			Status: "ok",
			Detail: fmt.Sprintf("ev-%d", i),
		})
	}
	stored, err := repo.AppendAssistantTraceEvents(ctx, "a1", "trace-1", batch)
	if err != nil || stored != domain.MaxTraceEventsPerTrace {
		t.Fatalf("AppendAssistantTraceEvents: stored=%d err=%v", stored, err)
	}
	// Trace full -> room <= 0 returns 0, nil
	stored2, err := repo.AppendAssistantTraceEvents(ctx, "a1", "trace-1", []domain.AssistantTraceEvent{{Stage: "extra"}})
	if err != nil || stored2 != 0 {
		t.Fatalf("expected (0, nil) when trace full, got (%d, %v)", stored2, err)
	}
	// Empty slice on empty trace -> len(events) == 0 returns 0, nil
	stored3, err := repo.AppendAssistantTraceEvents(ctx, "a1", "trace-2", nil)
	if err != nil || stored3 != 0 {
		t.Fatalf("expected (0, nil) for empty events, got (%d, %v)", stored3, err)
	}
	evs, err := repo.AssistantTraceEvents(ctx, "a1", "trace-1")
	if err != nil || len(evs) != domain.MaxTraceEventsPerTrace || evs[0].Seq != 1 {
		t.Fatalf("AssistantTraceEvents: len=%d err=%v", len(evs), err)
	}
}

func TestMigrationsDocumentsProjectsHistoryAndOpenCoverage(t *testing.T) {
	ctx := context.Background()

	// Open invalid driver and SQLite with query params & invalid directory
	if _, err := Open("oracle", "dsn"); err == nil {
		t.Fatal("expected error for unsupported driver")
	}
	dbMem, err := Open("sqlite", "file:storecov?mode=memory&cache=shared")
	if err != nil {
		t.Fatalf("Open sqlite memory with params: %v", err)
	}
	_ = dbMem
	blockingFile := filepath.Join(t.TempDir(), "notadir")
	if err := os.WriteFile(blockingFile, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open("sqlite", filepath.Join(blockingFile, "sub.db")); err == nil {
		t.Fatal("expected error creating dir under regular file")
	}

	repo, _ := openTemp(t)

	// Migrations: not found, version allocation, finalize, rollback
	if _, err := repo.MigrationByID(ctx, "p1", "m-missing"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
	if _, err := repo.LatestAppliedMigration(ctx, "p1"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
	if v, err := repo.NextMigrationVersion(ctx, "p1"); err != nil || v != 1 {
		t.Fatalf("NextMigrationVersion: %d %v", v, err)
	}
	m1 := &domain.MigrationJournal{ID: "m1", ProjectID: "p1", Engine: "sqlite", Status: domain.MigrationApplied}
	if err := repo.CreatePendingMigration(ctx, m1); err != nil || m1.Version != 1 || m1.Status != domain.MigrationPending {
		t.Fatalf("CreatePendingMigration m1: %+v err=%v", m1, err)
	}
	if err := repo.FinalizeMigration(ctx, "p1", "missing", domain.MigrationApplied, "ok", "[]", ""); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("FinalizeMigration missing: %v", err)
	}
	if err := repo.FinalizeMigration(ctx, "p1", "m1", domain.MigrationApplied, "ok", `["CREATE TABLE a(id INT)"]`, ""); err != nil {
		t.Fatalf("FinalizeMigration m1: %v", err)
	}
	gotM1, err := repo.MigrationByID(ctx, "p1", "m1")
	if err != nil || gotM1.Status != domain.MigrationApplied {
		t.Fatalf("MigrationByID: %+v err=%v", gotM1, err)
	}
	if v, err := repo.NextMigrationVersion(ctx, "p1"); err != nil || v != 2 {
		t.Fatalf("NextMigrationVersion v2: %d %v", v, err)
	}
	if err := repo.MarkMigrationRolledBack(ctx, "p1", "missing", "admin", time.Now()); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("MarkMigrationRolledBack missing: %v", err)
	}
	if err := repo.MarkMigrationRolledBack(ctx, "p1", "m1", "admin", time.Now()); err != nil {
		t.Fatalf("MarkMigrationRolledBack m1: %v", err)
	}

	// Projects DB repo conflicts & not found
	p := &domain.Project{ID: "p1", Name: "One", Kind: "backend", StackID: "nodejs", Data: "{}"}
	if err := repo.CreateProject(ctx, p); err != nil {
		t.Fatal(err)
	}
	if err := repo.CreateProject(ctx, p); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("expected ErrConflict, got %v", err)
	}
	if err := repo.SaveProject(ctx, &domain.Project{ID: "missing"}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
	if err := repo.DeleteProject(ctx, "missing"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}

	// Documents filters, replacement, ErrLibraryFull, Delete not found
	for i := 0; i < domain.MaxDocumentsPerAccount; i++ {
		_, err := repo.SaveDocument(ctx, &domain.Document{
			ID: fmt.Sprintf("d-%d", i), AccountID: "acc1", ConversationID: "c1", MessageID: "m1",
			Kind: "spec", Name: fmt.Sprintf("doc-%d.md", i), ProjectID: "p1", Title: "T", MimeType: "text/markdown", Content: "body",
		})
		if err != nil {
			t.Fatalf("SaveDocument(%d): %v", i, err)
		}
	}
	// Replace existing
	if _, err := repo.SaveDocument(ctx, &domain.Document{
		ID: "ignored", AccountID: "acc1", ConversationID: "c1", MessageID: "m1",
		Kind: "spec", Name: "doc-0.md", ProjectID: "p1", Title: "Updated", MimeType: "text/markdown", Content: "body2",
	}); err != nil {
		t.Fatalf("SaveDocument replace: %v", err)
	}
	// Exceed max -> ErrLibraryFull
	if _, err := repo.SaveDocument(ctx, &domain.Document{
		ID: "overflow", AccountID: "acc1", ConversationID: "c1", MessageID: "m1",
		Kind: "spec", Name: "overflow.md",
	}); !errors.Is(err, domain.ErrLibraryFull) {
		t.Fatalf("expected ErrLibraryFull, got %v", err)
	}
	docs, err := repo.ListDocuments(ctx, "acc1", domain.DocumentFilter{ProjectID: "p1", ConversationID: "c1", Kind: "spec"}, 0)
	if err != nil || len(docs) != domain.MaxDocumentsPerAccount {
		t.Fatalf("ListDocuments: len=%d err=%v", len(docs), err)
	}
	if err := repo.DeleteDocument(ctx, "acc1", "missing"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
	if err := repo.DeleteDocument(ctx, "acc1", docs[0].ID); err != nil {
		t.Fatalf("DeleteDocument: %v", err)
	}

	// Query history limit normalization & pruning past 200
	for i := 0; i < maxQueryHistoryPerProject+3; i++ {
		if err := repo.CreateQueryHistory(ctx, &domain.QueryHistory{
			ID: fmt.Sprintf("qh-%d", i), ProjectID: "p1", SQL: "SELECT 1", ExecutedBy: "admin", CreatedAt: time.Now().Add(time.Duration(i) * time.Millisecond),
		}); err != nil {
			t.Fatalf("CreateQueryHistory(%d): %v", i, err)
		}
	}
	hist, err := repo.ListQueryHistory(ctx, "p1", 0)
	if err != nil || len(hist) != 50 {
		t.Fatalf("ListQueryHistory default limit: len=%d err=%v", len(hist), err)
	}

	// SeedAdmin explicit password + idempotent second call + CreateInitialUser conflict + SeedClient public client
	created, _, err := SeedAdmin(ctx, repo, "admin@local", "explicit-admin-password-1234")
	if err != nil || !created {
		t.Fatalf("SeedAdmin explicit: created=%v err=%v", created, err)
	}
	created2, _, err := SeedAdmin(ctx, repo, "admin2@local", "")
	if err != nil || created2 {
		t.Fatalf("second SeedAdmin should be no-op: created=%v err=%v", created2, err)
	}
	if err := repo.CreateInitialUser(ctx, &domain.User{ID: "u2", Email: "u2@local", Name: "Admin", PasswordHash: "h"}); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("expected ErrConflict on second CreateInitialUser, got %v", err)
	}
	if err := SeedClient(ctx, repo, "pub-cli", "Public CLI", "", []string{"http://localhost/cb"}, nil); err != nil {
		t.Fatalf("SeedClient public: %v", err)
	}
}

func TestFileProjectStoreEdgeCases(t *testing.T) {
	ctx := context.Background()
	if _, err := NewFileProjectStore("   "); err == nil {
		t.Fatal("expected error for blank dir")
	}
	blockingFile := filepath.Join(t.TempDir(), "file")
	_ = os.WriteFile(blockingFile, []byte("x"), 0o600)
	if _, err := NewFileProjectStore(filepath.Join(blockingFile, "sub")); err == nil {
		t.Fatal("expected error creating FileProjectStore under file")
	}

	base := t.TempDir()
	fps, err := NewFileProjectStore(base)
	if err != nil {
		t.Fatal(err)
	}

	cancelledCtx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := fps.ListProjects(cancelledCtx); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected Canceled, got %v", err)
	}
	if _, err := fps.ProjectByID(cancelledCtx, "p1"); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected Canceled, got %v", err)
	}
	if err := fps.CreateProject(cancelledCtx, &domain.Project{ID: "p1"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected Canceled, got %v", err)
	}
	if err := fps.SaveProject(cancelledCtx, &domain.Project{ID: "p1"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected Canceled, got %v", err)
	}
	if err := fps.DeleteProject(cancelledCtx, "p1"); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected Canceled, got %v", err)
	}

	// Invalid IDs & malformed JSON
	if _, err := fps.ProjectByID(ctx, "../bad"); !errors.Is(err, domain.ErrInvalidProject) {
		t.Fatalf("expected ErrInvalidProject, got %v", err)
	}
	if err := fps.CreateProject(ctx, &domain.Project{ID: "../bad"}); !errors.Is(err, domain.ErrInvalidProject) {
		t.Fatalf("expected ErrInvalidProject, got %v", err)
	}
	if err := fps.CreateProject(ctx, &domain.Project{ID: "p1", Data: "{bad"}); !errors.Is(err, domain.ErrInvalidProject) {
		t.Fatalf("expected ErrInvalidProject, got %v", err)
	}
	if err := fps.SaveProject(ctx, &domain.Project{ID: "../bad"}); !errors.Is(err, domain.ErrInvalidProject) {
		t.Fatalf("expected ErrInvalidProject, got %v", err)
	}
	if err := fps.SaveProject(ctx, &domain.Project{ID: "p1", Data: "{bad"}); !errors.Is(err, domain.ErrInvalidProject) {
		t.Fatalf("expected ErrInvalidProject, got %v", err)
	}
	if err := fps.SaveProject(ctx, &domain.Project{ID: "missing", Data: `{}`}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
	if err := fps.DeleteProject(ctx, "../bad"); !errors.Is(err, domain.ErrInvalidProject) {
		t.Fatalf("expected ErrInvalidProject, got %v", err)
	}
	if err := fps.DeleteProject(ctx, "missing"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}

	// Extra non-dir file & invalid dir name in base are skipped by ListProjects
	_ = os.WriteFile(filepath.Join(base, "stray.txt"), []byte("hi"), 0o600)
	_ = os.MkdirAll(filepath.Join(base, "bad dir name!"), 0o750)
	_ = os.MkdirAll(filepath.Join(base, "emptyproj"), 0o750) // missing model.yaml -> skipped

	// Create two projects with same UpdatedAt to hit tie-break + layout positions + Save + Delete
	doc := `{"id":"proj-a","name":"A","kind":"backend","stackId":"nodejs","updatedAt":1700000000000,"elements":["not-obj",{"id":""},{"id":"f1","kind":"serverAction","nodes":["bad",{"id":"n1","x":10,"y":20,"flipped":true},{"id":"n2"}]},{"id":"d1","kind":"entityDiagram","positions":null,"schemaPositions":{"s":1},"relationshipRoutes":{"r":2}},{"id":"d2","kind":"entityDiagram"}]}`
	if err := fps.CreateProject(ctx, &domain.Project{ID: "proj-a", Data: doc}); err != nil {
		t.Fatalf("CreateProject proj-a: %v", err)
	}
	if err := fps.CreateProject(ctx, &domain.Project{ID: "proj-a", Data: doc}); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("expected ErrConflict, got %v", err)
	}
	if err := fps.CreateProject(ctx, &domain.Project{ID: "proj-b", Data: `{"id":"proj-b","name":"B","updatedAt":1700000000000,"elements":[]}`}); err != nil {
		t.Fatalf("CreateProject proj-b: %v", err)
	}
	list, err := fps.ListProjects(ctx)
	if err != nil || len(list) != 2 || list[0].ID != "proj-a" {
		t.Fatalf("ListProjects: %+v err=%v", list, err)
	}
	if err := fps.SaveProject(ctx, &domain.Project{ID: "proj-a", Data: doc}); err != nil {
		t.Fatalf("SaveProject proj-a: %v", err)
	}
	if err := fps.DeleteProject(ctx, "proj-b"); err != nil {
		t.Fatalf("DeleteProject proj-b: %v", err)
	}

	// Helpers asFloat64 / normalizeJSONNumbers
	if v, ok := asFloat64(int64(5)); !ok || v != 5 {
		t.Fatalf("asFloat64 int64: %v %v", v, ok)
	}
	if v, ok := asFloat64(int(6)); !ok || v != 6 {
		t.Fatalf("asFloat64 int: %v %v", v, ok)
	}
	if v, ok := asFloat64(json.Number("7.5")); !ok || v != 7.5 {
		t.Fatalf("asFloat64 json.Number: %v %v", v, ok)
	}
	if _, ok := asFloat64("bad"); ok {
		t.Fatal("expected false for string")
	}
	if s, ok := normalizeJSONNumbers(json.Number("9999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999e999")).(float64); ok {
		_ = s
	}
	if got := normalizeJSONNumbers(json.Number("not-a-number")); got != "not-a-number" {
		t.Fatalf("normalizeJSONNumbers string fallback = %v", got)
	}

	// Corrupt layout.json and corrupt model.yaml error paths
	_ = os.WriteFile(filepath.Join(base, "proj-a", layoutFileName), []byte("{corrupt"), 0o600)
	if _, err := fps.ProjectByID(ctx, "proj-a"); err == nil {
		t.Fatal("expected corrupt layout error")
	}
	_ = os.WriteFile(filepath.Join(base, "proj-a", modelFileName), []byte(":::\n\t["), 0o600)
	if _, err := fps.ProjectByID(ctx, "proj-a"); !errors.Is(err, domain.ErrInvalidProject) {
		t.Fatalf("expected ErrInvalidProject for corrupt model.yaml, got %v", err)
	}

	// MigrateProjectsToFiles: conflict + error branches
	repo, _ := openTemp(t)
	_ = repo.CreateProject(ctx, &domain.Project{ID: "proj-c", Name: "C", Data: `{"id":"proj-c","name":"C"}`})
	if n, err := MigrateProjectsToFiles(ctx, repo, fps); err != nil || n != 1 {
		t.Fatalf("MigrateProjectsToFiles: n=%d err=%v", n, err)
	}
	// Conflict path: proj-a already exists in fileStore
	_ = repo.CreateProject(ctx, &domain.Project{ID: "proj-a", Name: "A", Data: `{"id":"proj-a","name":"A"}`})
	if n, err := MigrateProjectsToFiles(ctx, repo, fps); err != nil || n != 0 {
		t.Fatalf("MigrateProjectsToFiles conflict: n=%d err=%v", n, err)
	}
	// Non-conflict create error (invalid project ID)
	_ = repo.CreateProject(ctx, &domain.Project{ID: "bad id!", Name: "Bad", Data: `{}`})
	if _, err := MigrateProjectsToFiles(ctx, repo, fps); err == nil {
		t.Fatal("expected MigrateProjectsToFiles error on invalid ID")
	}

	// Fake failing DB store for ListProjects error & DeleteProject error
	if _, err := MigrateProjectsToFiles(ctx, failingProjectDB{listErr: errors.New("list fail")}, fps); err == nil {
		t.Fatal("expected ListProjects error")
	}
	if _, err := MigrateProjectsToFiles(ctx, failingProjectDB{
		items:     []domain.Project{{ID: "proj-d", Data: `{"id":"proj-d"}`}},
		deleteErr: errors.New("delete fail"),
	}, fps); err == nil {
		t.Fatal("expected DeleteProject error")
	}
}

type failingProjectDB struct {
	items     []domain.Project
	listErr   error
	deleteErr error
}

func (f failingProjectDB) ListProjects(context.Context) ([]domain.Project, error) {
	return f.items, f.listErr
}
func (f failingProjectDB) DeleteProject(context.Context, string) error {
	return f.deleteErr
}

func TestClosedDBAndUnsupportedOpenBranches(t *testing.T) {
	ctx := context.Background()

	// Exercise postgres & mysql/mariadb Open branches with unreachable local port
	_, _ = Open("postgres", "host=127.0.0.1 port=1 user=u dbname=d sslmode=disable connect_timeout=1")
	_, _ = Open("mysql", "u:p@tcp(127.0.0.1:1)/d?timeout=50ms")
	_, _ = Open("mariadb", "u:p@tcp(127.0.0.1:1)/d?timeout=50ms")

	// Closed DB exercises all repo SQL error paths
	db, err := Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	_ = Migrate(db)
	repo := NewRepo(db)
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	_ = sqlDB.Close()

	_, _ = repo.UserByEmail(ctx, "a@b.c")
	_ = repo.UpdateUserPasswordHash(ctx, "a@b.c", "h")
	_, _ = repo.ClientByID(ctx, "c")
	_, _ = repo.ConsumeAuthCode(ctx, "code")
	_, _ = repo.ConsumeRefreshToken(ctx, "rt")
	_ = repo.PurgeExpired(ctx, time.Now())

	_, _ = repo.SaveDocument(ctx, &domain.Document{ID: "d", AccountID: "a", Name: "n"})
	_ = repo.DeleteDocument(ctx, "a", "d")

	_ = repo.CreateProject(ctx, &domain.Project{ID: "p"})
	_ = repo.SaveProject(ctx, &domain.Project{ID: "p"})
	_ = repo.DeleteProject(ctx, "p")

	_ = repo.CreateQueryHistory(ctx, &domain.QueryHistory{ID: "q", ProjectID: "p"})

	_ = repo.SaveAssistantCandidate(ctx, &domain.AssistantCandidate{ID: "c", AccountID: "a", ProjectID: "p", Digest: "d"})
	_, _ = repo.LatestAssistantCandidate(ctx, "a", "p")
	_, _ = repo.AssistantCandidateByDigest(ctx, "a", "p", "d")
	_ = repo.DeleteAssistantCandidateExact(ctx, "a", "p", "c", "d")
	_, _ = repo.AssistantCandidateByID(ctx, "a", "p", "c")
	_ = repo.DeleteAssistantCandidate(ctx, "a", "p", "c")
	_, _ = repo.AppendAssistantTraceEvents(ctx, "a", "t", []domain.AssistantTraceEvent{{Stage: "s"}})

	_, _ = repo.NextMigrationVersion(ctx, "p")
	_ = repo.CreatePendingMigration(ctx, &domain.MigrationJournal{ID: "m", ProjectID: "p"})
	_ = repo.FinalizeMigration(ctx, "p", "m", domain.MigrationApplied, "", "", "")
	_ = repo.MarkMigrationRolledBack(ctx, "p", "m", "u", time.Now())

	_, _ = repo.AdvanceNexusLinkGeneration(ctx, "u")
	_ = repo.SaveNexusLink(ctx, &domain.NexusLink{UserID: "u"})
	_ = repo.SaveNexusLinkIfGeneration(ctx, 1, &domain.NexusLink{UserID: "u"})
	_ = repo.CompareAndSwapNexusLink(ctx, 1, &domain.NexusLink{UserID: "u"})
	_ = repo.DeleteNexusLink(ctx, "u")

	_, _, _ = SeedAdmin(ctx, repo, "a@b.c", "secret-pass-123")
	_ = SeedClient(ctx, repo, "c", "n", "s", nil, nil)
	_ = WriteBootstrapPasswordFile(filepath.Join(filepath.Join(t.TempDir(), "file-not-dir"), "pw"), "secret")
}
