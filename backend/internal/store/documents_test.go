package store_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
)

func openDocs(t *testing.T) (*store.Repo, context.Context) {
	t.Helper()
	db, err := store.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Migrate(db); err != nil {
		t.Fatal(err)
	}
	return store.NewRepo(db), context.Background()
}

func doc(account, conversation, kind, name, project string) *domain.Document {
	return &domain.Document{
		ID:             fmt.Sprintf("d-%s-%s-%s-%s", account, conversation, kind, name),
		AccountID:      account,
		ConversationID: conversation,
		Kind:           kind,
		Name:           name,
		ProjectID:      project,
		Title:          "Title " + name,
		MimeType:       "text/markdown",
		Content:        "# " + name + "\n\ntext",
		Data:           `{"version":2}`,
	}
}

func TestDocumentsAreSavedListedReadAndDeletedPerAccount(t *testing.T) {
	repo, ctx := openDocs(t)
	for _, d := range []*domain.Document{
		doc("a1", "c1", domain.DocumentResearch, "research.md", "p1"),
		doc("a1", "c2", domain.DocumentResearch, "research.md", "p2"),
		doc("a1", "c3", domain.DocumentPlan, "plan.md", "p1"),
		doc("a2", "c9", domain.DocumentResearch, "research.md", "p1"),
	} {
		if _, err := repo.SaveDocument(ctx, d); err != nil {
			t.Fatal(err)
		}
	}

	all, err := repo.ListDocuments(ctx, "a1", domain.DocumentFilter{}, 0)
	if err != nil || len(all) != 3 {
		t.Fatalf("list: %d %v, want the 3 documents of a1 only", len(all), err)
	}
	if all[0].Size == 0 || all[0].Title == "" {
		t.Fatalf("a summary carries size and title: %+v", all[0])
	}
	if byProject, _ := repo.ListDocuments(ctx, "a1", domain.DocumentFilter{ProjectID: "p1"}, 0); len(byProject) != 2 {
		t.Fatalf("by project: %d, want 2", len(byProject))
	}
	if byKind, _ := repo.ListDocuments(ctx, "a1", domain.DocumentFilter{Kind: domain.DocumentPlan}, 0); len(byKind) != 1 || byKind[0].Name != "plan.md" {
		t.Fatalf("by kind: %+v", byKind)
	}

	got, err := repo.DocumentByID(ctx, "a1", "d-a1-c1-research-research.md")
	if err != nil || got.Content == "" || got.Data != `{"version":2}` {
		t.Fatalf("read: %+v %v", got, err)
	}
	// Another account cannot read or delete it, and cannot tell it exists.
	if _, err := repo.DocumentByID(ctx, "a2", got.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("other account read: %v, want not found", err)
	}
	if err := repo.DeleteDocument(ctx, "a2", got.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("other account delete: %v, want not found", err)
	}

	if err := repo.DeleteDocument(ctx, "a1", got.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.DocumentByID(ctx, "a1", got.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("after delete: %v, want not found", err)
	}
	if err := repo.DeleteDocument(ctx, "a1", got.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("delete twice: %v, want not found", err)
	}
	if left, _ := repo.ListDocuments(ctx, "a1", domain.DocumentFilter{}, 0); len(left) != 2 {
		t.Fatalf("a1 keeps %d, want 2", len(left))
	}
}

func TestSavingTheSameDocumentAgainReplacesItInPlace(t *testing.T) {
	repo, ctx := openDocs(t)
	first, err := repo.SaveDocument(ctx, doc("a1", "c1", domain.DocumentResearch, "research.md", "p1"))
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(5 * time.Millisecond)
	again := doc("a1", "c1", domain.DocumentResearch, "research.md", "p1")
	again.ID = "another-id"
	again.Content = "# New\n\nnewer text"
	again.Data = `{"version":3}`
	second, err := repo.SaveDocument(ctx, again)
	if err != nil {
		t.Fatal(err)
	}
	if second.ID != first.ID {
		t.Fatalf("a replaced document keeps its id: %s vs %s", second.ID, first.ID)
	}
	list, _ := repo.ListDocuments(ctx, "a1", domain.DocumentFilter{}, 0)
	if len(list) != 1 {
		t.Fatalf("one document, got %d", len(list))
	}
	got, _ := repo.DocumentByID(ctx, "a1", first.ID)
	if got.Content != "# New\n\nnewer text" || got.Data != `{"version":3}` {
		t.Fatalf("not replaced: %+v", got)
	}
	if !got.UpdatedAt.After(got.CreatedAt) {
		t.Fatalf("updated_at should move past created_at: %v %v", got.UpdatedAt, got.CreatedAt)
	}
	// Different conversation, same name: a different document.
	if _, err := repo.SaveDocument(ctx, doc("a1", "c2", domain.DocumentResearch, "research.md", "p1")); err != nil {
		t.Fatal(err)
	}
	// The same conversation but another message (a new research after the first): the earlier one stays, as history.
	later := doc("a1", "c1", domain.DocumentResearch, "research.md", "p1")
	later.ID, later.MessageID = "later", "m2"
	if _, err := repo.SaveDocument(ctx, later); err != nil {
		t.Fatal(err)
	}
	if list, _ := repo.ListDocuments(ctx, "a1", domain.DocumentFilter{}, 0); len(list) != 3 {
		t.Fatalf("two conversations and a second message, three documents: %d", len(list))
	}
	if inC1, _ := repo.ListDocuments(ctx, "a1", domain.DocumentFilter{ConversationID: "c1"}, 0); len(inC1) != 2 {
		t.Fatalf("by conversation: %d, want 2", len(inC1))
	}
}

func TestTheLibraryRefusesToDropSomethingSilentlyWhenFull(t *testing.T) {
	repo, ctx := openDocs(t)
	for i := 0; i < domain.MaxDocumentsPerAccount; i++ {
		if _, err := repo.SaveDocument(ctx, doc("a1", fmt.Sprintf("c%d", i), domain.DocumentResearch, "research.md", "p1")); err != nil {
			t.Fatalf("save %d: %v", i, err)
		}
	}
	if _, err := repo.SaveDocument(ctx, doc("a1", "overflow", domain.DocumentResearch, "research.md", "p1")); !errors.Is(err, domain.ErrLibraryFull) {
		t.Fatalf("over the limit: %v, want library full", err)
	}
	// Replacing one that exists is still fine, and another account has its own room.
	if _, err := repo.SaveDocument(ctx, doc("a1", "c0", domain.DocumentResearch, "research.md", "p1")); err != nil {
		t.Fatalf("replace when full: %v", err)
	}
	if _, err := repo.SaveDocument(ctx, doc("a2", "c0", domain.DocumentResearch, "research.md", "p1")); err != nil {
		t.Fatalf("other account: %v", err)
	}
	if list, _ := repo.ListDocuments(ctx, "a1", domain.DocumentFilter{}, 0); len(list) != domain.MaxDocumentsPerAccount {
		t.Fatalf("a1 keeps %d, want %d", len(list), domain.MaxDocumentsPerAccount)
	}
}
