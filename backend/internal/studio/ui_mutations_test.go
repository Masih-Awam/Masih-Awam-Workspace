package studio

import (
	"errors"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
)

func TestUpdateDesignTokens(t *testing.T) {
	if _, err := UpdateDesignTokens(nil, UpdateDesignTokensInput{}); !errors.Is(err, ErrInvalidDocument) {
		t.Fatalf("expected ErrInvalidDocument, got %v", err)
	}

	doc := map[string]any{"elements": []any{}}
	radius := "0.25rem"
	wide := "1360px"
	cw := "960px"
	tokens, err := UpdateDesignTokens(doc, UpdateDesignTokensInput{
		Colors:       map[string]string{"primary": "#0f6cbd"},
		Fonts:        map[string]string{"sans": "Segoe UI"},
		Radius:       &radius,
		ContentWidth: &cw,
		WideWidth:    &wide,
	})
	if err != nil {
		t.Fatalf("UpdateDesignTokens failed: %v", err)
	}
	if tokens["radius"] != "0.25rem" || tokens["wideWidth"] != "1360px" {
		t.Fatalf("unexpected tokens: %+v", tokens)
	}

	// Merging updates preserves existing colors
	tokens2, err := UpdateDesignTokens(doc, UpdateDesignTokensInput{
		Colors: map[string]string{"background": "#f5f5f5"},
	})
	if err != nil {
		t.Fatalf("second UpdateDesignTokens failed: %v", err)
	}
	colors := tokens2["colors"].(map[string]any)
	if colors["primary"] != "#0f6cbd" || colors["background"] != "#f5f5f5" {
		t.Fatalf("expected merged colors, got %+v", colors)
	}
}

func TestUpsertScreenAndBlock(t *testing.T) {
	doc := map[string]any{"elements": []any{}}

	if _, err := UpsertScreen(doc, UpsertScreenInput{Name: "Bad", Route: "no-slash"}); !errors.Is(err, domain.ErrInvalidProject) {
		t.Fatalf("expected ErrInvalidProject for bad route, got %v", err)
	}
	if _, err := UpsertScreen(doc, UpsertScreenInput{Name: "Bad", Route: "/", Access: "root"}); !errors.Is(err, domain.ErrInvalidProject) {
		t.Fatalf("expected ErrInvalidProject for bad access, got %v", err)
	}
	if _, err := UpsertScreen(doc, UpsertScreenInput{
		Name:    "BadWidget",
		Route:   "/bad",
		Widgets: []WidgetInput{{Type: "notAWidget", Name: "X"}},
	}); !errors.Is(err, ErrInvalidWidgetType) {
		t.Fatalf("expected ErrInvalidWidgetType, got %v", err)
	}
	if _, err := UpsertScreen(doc, UpsertScreenInput{
		Name:  "BadChild",
		Route: "/bad-child",
		Widgets: []WidgetInput{{
			Type:     "text",
			Name:     "T",
			Children: []WidgetInput{{Type: "button", Name: "B"}},
		}},
	}); !errors.Is(err, ErrNonContainerParent) {
		t.Fatalf("expected ErrNonContainerParent, got %v", err)
	}

	scr, err := UpsertScreen(doc, UpsertScreenInput{
		ID:    "scr-home",
		Name:  "Home",
		Route: "/",
		Widgets: []WidgetInput{
			{
				ID:      "root-box",
				Type:    "container",
				Name:    "Root",
				Classes: "flex flex-col gap-4",
				Children: []WidgetInput{
					{ID: "lbl-title", Type: "text", Name: "Title", Props: map[string]string{"text": `"Dashboard"`}},
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("UpsertScreen failed: %v", err)
	}
	if scr["id"] != "scr-home" || scr["access"] != "anyone" {
		t.Fatalf("unexpected screen: %+v", scr)
	}

	// Upsert existing screen replaces it cleanly
	if _, err := UpsertScreen(doc, UpsertScreenInput{
		ID:      "scr-home",
		Name:    "Home Updated",
		Route:   "/",
		Widgets: []WidgetInput{{ID: "root-box", Type: "container", Name: "Root"}},
	}); err != nil {
		t.Fatalf("UpsertScreen replace failed: %v", err)
	}
	if len(sliceOfMaps(doc["elements"])) != 1 {
		t.Fatalf("expected 1 element after upsert, got %d", len(sliceOfMaps(doc["elements"])))
	}

	blk, err := UpsertBlock(doc, UpsertBlockInput{
		ID:      "blk-nav",
		Name:    "NavRail",
		Widgets: []WidgetInput{{Type: "container", Name: "Rail"}},
	})
	if err != nil || blk["kind"] != "block" {
		t.Fatalf("UpsertBlock failed: %+v (err=%v)", blk, err)
	}

	// Screen colorMode validation and persistence
	if _, err := UpsertScreen(doc, UpsertScreenInput{
		ID:        "scr-dark",
		Name:      "DarkScreen",
		Route:     "/dark",
		ColorMode: "dark",
		Widgets:   []WidgetInput{{Type: "container", Name: "Root"}},
	}); err != nil {
		t.Fatalf("UpsertScreen with colorMode=dark failed: %v", err)
	}
	if _, err := UpsertScreen(doc, UpsertScreenInput{
		ID:        "scr-bad-mode",
		Name:      "Bad",
		Route:     "/bad",
		ColorMode: "sepia",
		Widgets:   []WidgetInput{{Type: "container", Name: "Root"}},
	}); err == nil {
		t.Fatalf("expected invalid colorMode to fail")
	}
}

func TestMutateWidgetTree(t *testing.T) {
	doc := map[string]any{"elements": []any{}}
	_, _ = UpsertScreen(doc, UpsertScreenInput{
		ID:    "scr-1",
		Name:  "Main",
		Route: "/",
		Widgets: []WidgetInput{
			{ID: "box-1", Type: "container", Name: "Box1"},
			{ID: "btn-1", Type: "button", Name: "Btn1", Props: map[string]string{"label": `"Save"`}},
		},
	})

	// Insert into container
	idx0 := 0
	inserted, err := MutateWidgetTree(doc, MutateWidgetTreeInput{
		ContainerID: "scr-1",
		Action:      "insert",
		ParentID:    "box-1",
		Index:       &idx0,
		Widget:      &WidgetInput{ID: "txt-1", Type: "text", Name: "Heading", Props: map[string]string{"text": `"Hello"`}},
	})
	if err != nil || inserted["id"] != "txt-1" {
		t.Fatalf("insert failed: %+v (err=%v)", inserted, err)
	}

	// Inserting into non-container fails
	if _, err := MutateWidgetTree(doc, MutateWidgetTreeInput{
		ContainerID: "scr-1",
		Action:      "insert",
		ParentID:    "btn-1",
		Widget:      &WidgetInput{Type: "text", Name: "Invalid"},
	}); !errors.Is(err, ErrNonContainerParent) {
		t.Fatalf("expected ErrNonContainerParent, got %v", err)
	}

	// Update nested widget
	newName := "Heading Updated"
	newClasses := "text-lg font-semibold"
	updated, err := MutateWidgetTree(doc, MutateWidgetTreeInput{
		ContainerID: "scr-1",
		Action:      "update",
		WidgetID:    "txt-1",
		Patch:       &WidgetPatchIn{Name: &newName, Classes: &newClasses, Props: map[string]string{"style": "heading"}},
	})
	if err != nil || updated["name"] != "Heading Updated" {
		t.Fatalf("update failed: %+v (err=%v)", updated, err)
	}

	// Move btn-1 into box-1
	if _, err := MutateWidgetTree(doc, MutateWidgetTreeInput{
		ContainerID:    "scr-1",
		Action:         "move",
		WidgetID:       "btn-1",
		TargetParentID: "box-1",
	}); err != nil {
		t.Fatalf("move failed: %v", err)
	}

	// Delete btn-1
	if _, err := MutateWidgetTree(doc, MutateWidgetTreeInput{
		ContainerID: "scr-1",
		Action:      "delete",
		WidgetID:    "btn-1",
	}); err != nil {
		t.Fatalf("delete failed: %v", err)
	}

	// Error cases
	if _, err := MutateWidgetTree(doc, MutateWidgetTreeInput{ContainerID: "missing", Action: "delete", WidgetID: "x"}); !errors.Is(err, ErrElementNotFound) {
		t.Fatalf("expected ErrElementNotFound, got %v", err)
	}
	if _, err := MutateWidgetTree(doc, MutateWidgetTreeInput{ContainerID: "scr-1", Action: "delete", WidgetID: "missing"}); !errors.Is(err, ErrWidgetNotFound) {
		t.Fatalf("expected ErrWidgetNotFound, got %v", err)
	}
	if _, err := MutateWidgetTree(doc, MutateWidgetTreeInput{ContainerID: "scr-1", Action: "bogus"}); !errors.Is(err, ErrInvalidWidgetAction) {
		t.Fatalf("expected ErrInvalidWidgetAction, got %v", err)
	}
}

func TestAutoResolveShadcnWidgetTypes(t *testing.T) {
	doc := map[string]any{
		"elements": []any{
			map[string]any{"id": "uc-card", "kind": "uiComponent", "name": "Card", "widget": "container", "shadcn": "card"},
			map[string]any{"id": "uc-dd", "kind": "uiComponent", "name": "DropdownMenu", "widget": "container", "shadcn": "dropdown-menu"},
			map[string]any{"id": "uc-badge", "kind": "uiComponent", "name": "Badge", "widget": "text", "shadcn": "badge"},
			map[string]any{"id": "uc-tabs", "kind": "uiComponent", "name": "Tabs", "widget": "container", "shadcn": "tabs"},
			map[string]any{"id": "uc-prog", "kind": "uiComponent", "name": "Progress", "widget": "container", "shadcn": "progress"},
			map[string]any{"id": "uc-pop", "kind": "uiComponent", "name": "Popover", "widget": "container", "shadcn": "popover"},
		},
	}

	scr, err := UpsertScreen(doc, UpsertScreenInput{
		ID:    "scr-shadcn",
		Name:  "ShadcnAuto",
		Route: "/auto",
		Widgets: []WidgetInput{
			{
				ID:   "w-card",
				Type: "card",
				Name: "FeatureCard",
				Children: []WidgetInput{
					{ID: "w-badge", Type: "badge", Name: "StatusBadge"},
					{ID: "w-dd", Type: "dropdownMenu", Name: "NavMenu"},
					{ID: "w-dd2", Type: "dropdown-menu", Name: "NavMenu2"},
					{ID: "w-tabs", Type: "tabs", Name: "TabSet"},
					{ID: "w-prog", Type: "progress", Name: "ProgBar"},
					{ID: "w-pop", Type: "popover", Name: "PopMenu"},
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("UpsertScreen failed: %v", err)
	}
	widgets := sliceOfMaps(scr["widgets"])
	if len(widgets) != 1 || strField(widgets[0], "type") != "container" || strField(widgets[0], "componentId") != "uc-card" {
		t.Fatalf("expected card -> container+uc-card, got %+v", widgets)
	}
	kids := sliceOfMaps(widgets[0]["children"])
	want := []struct {
		id, typ, comp string
	}{
		{"w-badge", "text", "uc-badge"},
		{"w-dd", "container", "uc-dd"},
		{"w-dd2", "container", "uc-dd"},
		{"w-tabs", "container", "uc-tabs"},
		{"w-prog", "container", "uc-prog"},
		{"w-pop", "container", "uc-pop"},
	}
	for i, w := range want {
		if strField(kids[i], "type") != w.typ || strField(kids[i], "componentId") != w.comp {
			t.Fatalf("child %d (%s): got type=%q comp=%q, want type=%q comp=%q", i, w.id, strField(kids[i], "type"), strField(kids[i], "componentId"), w.typ, w.comp)
		}
	}

	if _, err := UpsertScreen(doc, UpsertScreenInput{
		Name:    "Bad",
		Route:   "/bad",
		Widgets: []WidgetInput{{Type: "totally-unknown-widget", Name: "Bad"}},
	}); !errors.Is(err, ErrInvalidWidgetType) {
		t.Fatalf("expected ErrInvalidWidgetType for unknown widget, got %v", err)
	}
}

func TestHardcodedColorsRejectedInUiMutations(t *testing.T) {
	doc := map[string]any{"elements": []any{}}
	for _, badCls := range []string{"bg-[#12141a]", "bg-indigo-500", "bg-white", "text-zinc-400"} {
		_, err := UpsertScreen(doc, UpsertScreenInput{
			Name:    "BadColor",
			Route:   "/bad-color",
			Widgets: []WidgetInput{{Type: "container", Name: "Box", Classes: badCls}},
		})
		if !errors.Is(err, ErrHardcodedColor) {
			t.Fatalf("expected ErrHardcodedColor for %q, got %v", badCls, err)
		}
	}

	scr, err := UpsertScreen(doc, UpsertScreenInput{
		ID:      "scr-ok",
		Name:    "OkColor",
		Route:   "/ok-color",
		Widgets: []WidgetInput{{ID: "w-ok", Type: "container", Name: "Box", Classes: "bg-primary text-primary-foreground border-border"}},
	})
	if err != nil || scr["id"] != "scr-ok" {
		t.Fatalf("expected semantic classes to succeed, got err=%v", err)
	}

	badPatch := "bg-blue-600"
	if _, err := MutateWidgetTree(doc, MutateWidgetTreeInput{
		ContainerID: "scr-ok",
		Action:      "update",
		WidgetID:    "w-ok",
		Patch:       &WidgetPatchIn{Classes: &badPatch},
	}); !errors.Is(err, ErrHardcodedColor) {
		t.Fatalf("expected ErrHardcodedColor on patch, got %v", err)
	}
}
