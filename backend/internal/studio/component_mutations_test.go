package studio

import (
	"errors"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
)

func TestUpsertUIComponentLifecycleValidationAndPartialUpdate(t *testing.T) {
	if _, err := UpsertUIComponent(nil, UIComponentInput{Name: "Badge", Widget: "text"}); !errors.Is(err, ErrInvalidDocument) {
		t.Fatalf("expected ErrInvalidDocument, got %v", err)
	}
	doc := map[string]any{"elements": []any{}}

	if _, err := UpsertUIComponent(doc, UIComponentInput{Widget: "text"}); !errors.Is(err, domain.ErrInvalidProject) {
		t.Fatalf("expected ErrInvalidProject when name missing, got %v", err)
	}
	if _, err := UpsertUIComponent(doc, UIComponentInput{Name: "Badge"}); !errors.Is(err, ErrInvalidWidgetType) {
		t.Fatalf("expected ErrInvalidWidgetType when widget missing on create, got %v", err)
	}
	if _, err := UpsertUIComponent(doc, UIComponentInput{Name: "Badge", Widget: "not-a-widget"}); !errors.Is(err, ErrInvalidWidgetType) {
		t.Fatalf("expected ErrInvalidWidgetType for unknown widget, got %v", err)
	}
	badClasses := "bg-red-500 text-white"
	if _, err := UpsertUIComponent(doc, UIComponentInput{
		Name:    "DangerBadge",
		Widget:  "text",
		Classes: &badClasses,
	}); !errors.Is(err, ErrHardcodedColor) {
		t.Fatalf("expected ErrHardcodedColor for hardcoded Tailwind colors, got %v", err)
	}

	goodClasses := "inline-flex items-center rounded-md bg-primary text-primary-foreground px-2 py-0.5 text-xs"
	el, err := UpsertUIComponent(doc, UIComponentInput{
		ID:       "cmp-badge",
		Name:     "Status Badge",
		FolderID: strPtr("fld-ui"),
		Widget:   "text",
		Shadcn:   strPtr("badge"),
		Props:    map[string]string{"text": "\"Active\""},
		Classes:  &goodClasses,
	})
	if err != nil {
		t.Fatalf("UpsertUIComponent create failed: %v", err)
	}
	if strField(el, "kind") != "uiComponent" || strField(el, "widget") != "text" || strField(el, "shadcn") != "badge" {
		t.Fatalf("unexpected uiComponent element: %+v", el)
	}

	// Partial update: rename only -> preserves widget, shadcn, folderId, props, classes
	updated, err := UpsertUIComponent(doc, UIComponentInput{
		ID:   "cmp-badge",
		Name: "Pill Badge",
	})
	if err != nil {
		t.Fatalf("UpsertUIComponent partial update failed: %v", err)
	}
	if strField(updated, "name") != "Pill Badge" || strField(updated, "widget") != "text" || strField(updated, "shadcn") != "badge" || strField(updated, "classes") != goodClasses {
		t.Fatalf("expected omitted fields preserved, got %+v", updated)
	}

	// Reject hardcoded color on partial update
	if _, err := UpsertUIComponent(doc, UIComponentInput{
		ID:      "cmp-badge",
		Classes: strPtr("bg-[#ff0000]"),
	}); !errors.Is(err, ErrHardcodedColor) {
		t.Fatalf("expected ErrHardcodedColor on partial update, got %v", err)
	}

	// Clear optional folderId and shadcn
	cleared, err := UpsertUIComponent(doc, UIComponentInput{
		ID:       "cmp-badge",
		FolderID: strPtr(""),
		Shadcn:   strPtr(""),
	})
	if err != nil {
		t.Fatalf("UpsertUIComponent clear optionals failed: %v", err)
	}
	if _, exists := cleared["folderId"]; exists {
		t.Fatalf("expected folderId cleared, got %+v", cleared)
	}
	if _, exists := cleared["shadcn"]; exists {
		t.Fatalf("expected shadcn cleared, got %+v", cleared)
	}

	// Auto-generate ID on create
	auto, err := UpsertUIComponent(doc, UIComponentInput{Name: "AutoCard", Widget: "container"})
	if err != nil || strField(auto, "id") == "" {
		t.Fatalf("expected generated id, got el=%+v err=%v", auto, err)
	}
}
