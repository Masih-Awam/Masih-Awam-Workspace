package studio

import (
	"errors"
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
)

func strPtr(s string) *string { return &s }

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

	if _, err := UpsertScreen(doc, UpsertScreenInput{Name: strPtr("Bad"), Route: strPtr("no-slash")}); !errors.Is(err, domain.ErrInvalidProject) {
		t.Fatalf("expected ErrInvalidProject for bad route, got %v", err)
	}
	if _, err := UpsertScreen(doc, UpsertScreenInput{Name: strPtr("Bad"), Route: strPtr("/"), Access: strPtr("root")}); !errors.Is(err, domain.ErrInvalidProject) {
		t.Fatalf("expected ErrInvalidProject for bad access, got %v", err)
	}
	if _, err := UpsertScreen(doc, UpsertScreenInput{
		Name:    strPtr("BadWidget"),
		Route:   strPtr("/bad"),
		Widgets: []WidgetInput{{Type: "notAWidget", Name: "X"}},
	}); !errors.Is(err, ErrInvalidWidgetType) {
		t.Fatalf("expected ErrInvalidWidgetType, got %v", err)
	}
	_, badChildErr := UpsertScreen(doc, UpsertScreenInput{
		Name:  strPtr("BadChild"),
		Route: strPtr("/bad-child"),
		Widgets: []WidgetInput{{
			ID:       "leaf-text-1",
			Type:     "text",
			Name:     "T",
			Children: []WidgetInput{{Type: "button", Name: "B"}},
		}},
	})
	if !errors.Is(badChildErr, ErrNonContainerParent) {
		t.Fatalf("expected ErrNonContainerParent, got %v", badChildErr)
	}
	if !strings.Contains(badChildErr.Error(), "leaf-text-1") || !strings.Contains(badChildErr.Error(), "text") {
		t.Fatalf("expected actionable error with parent id and primitive type, got %v", badChildErr)
	}

	scr, err := UpsertScreen(doc, UpsertScreenInput{
		ID:    "scr-home",
		Name:  strPtr("Home"),
		Route: strPtr("/"),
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

	// Upsert existing screen replaces only provided fields cleanly
	if _, err := UpsertScreen(doc, UpsertScreenInput{
		ID:      "scr-home",
		Name:    strPtr("Home Updated"),
		Route:   strPtr("/"),
		Widgets: []WidgetInput{{ID: "root-box", Type: "container", Name: "Root"}},
	}); err != nil {
		t.Fatalf("UpsertScreen replace failed: %v", err)
	}
	if len(sliceOfMaps(doc["elements"])) != 1 {
		t.Fatalf("expected 1 element after upsert, got %d", len(sliceOfMaps(doc["elements"])))
	}

	blk, err := UpsertBlock(doc, UpsertBlockInput{
		ID:      "blk-nav",
		Name:    strPtr("NavRail"),
		Widgets: []WidgetInput{{Type: "container", Name: "Rail"}},
	})
	if err != nil || blk["kind"] != "block" {
		t.Fatalf("UpsertBlock failed: %+v (err=%v)", blk, err)
	}

	// Screen colorMode validation and persistence
	if _, err := UpsertScreen(doc, UpsertScreenInput{
		ID:        "scr-dark",
		Name:      strPtr("DarkScreen"),
		Route:     strPtr("/dark"),
		ColorMode: strPtr("dark"),
		Widgets:   []WidgetInput{{Type: "container", Name: "Root"}},
	}); err != nil {
		t.Fatalf("UpsertScreen with colorMode=dark failed: %v", err)
	}
	if _, err := UpsertScreen(doc, UpsertScreenInput{
		ID:        "scr-bad-mode",
		Name:      strPtr("Bad"),
		Route:     strPtr("/bad"),
		ColorMode: strPtr("sepia"),
		Widgets:   []WidgetInput{{Type: "container", Name: "Root"}},
	}); err == nil {
		t.Fatalf("expected invalid colorMode to fail")
	}
}

func TestUpsertScreenPreservesSettingsOnRenameAndSupportsExplicitClear(t *testing.T) {
	inputs := []map[string]any{{"id": "in-1", "name": "OrderID", "type": "text"}}
	locals := []map[string]any{{"id": "loc-1", "name": "Filter", "type": "text"}}
	handlers := map[string]string{"onReady": "act-load", "onDestroy": "act-clean"}
	style := map[string]any{"padding": map[string]any{"desktop": "16px"}}

	doc := map[string]any{"elements": []any{}}
	created, err := UpsertScreen(doc, UpsertScreenInput{
		ID:        "scr-orders",
		Name:      strPtr("Orders"),
		Route:     strPtr("/orders"),
		Access:    strPtr("signedIn"),
		ColorMode: strPtr("dark"),
		FolderID:  strPtr("fld-main"),
		Inputs:    &inputs,
		Locals:    &locals,
		Handlers:  &handlers,
		Style:     &style,
		Widgets: []WidgetInput{
			{ID: "w-root", Type: "container", Name: "Root"},
		},
	})
	if err != nil {
		t.Fatalf("initial UpsertScreen failed: %v", err)
	}
	// Inject legacy/extra keys directly to simulate existing documents with outputs/html.
	created["html"] = "<div>legacy</div>"
	created["outputs"] = []any{map[string]any{"id": "out-1", "name": "Selected"}}

	// Rename only — every other field must survive unchanged.
	renamed, err := UpsertScreen(doc, UpsertScreenInput{
		ID:   "scr-orders",
		Name: strPtr("Order Management"),
	})
	if err != nil {
		t.Fatalf("rename UpsertScreen failed: %v", err)
	}
	if renamed["name"] != "Order Management" {
		t.Fatalf("expected renamed name, got %v", renamed["name"])
	}
	if renamed["route"] != "/orders" || renamed["access"] != "signedIn" || renamed["colorMode"] != "dark" || renamed["folderId"] != "fld-main" {
		t.Fatalf("metadata lost on rename: %+v", renamed)
	}
	if renamed["html"] != "<div>legacy</div>" {
		t.Fatalf("extra legacy key html lost on rename: %+v", renamed)
	}
	if len(renamed["outputs"].([]any)) != 1 || len(renamed["inputs"].([]any)) != 1 || len(renamed["locals"].([]any)) != 1 {
		t.Fatalf("inputs/locals/outputs lost on rename: %+v", renamed)
	}
	gotHandlers := extractStringMap(renamed["handlers"])
	if gotHandlers["onReady"] != "act-load" || gotHandlers["onDestroy"] != "act-clean" {
		t.Fatalf("handlers lost on rename: %+v", gotHandlers)
	}
	if len(sliceOfMaps(renamed["widgets"])) != 1 {
		t.Fatalf("widgets lost on rename: %+v", renamed["widgets"])
	}
	if _, ok := renamed["style"].(map[string]any); !ok {
		t.Fatalf("style lost on rename: %+v", renamed["style"])
	}

	// Explicit clear of single handler, folderId, colorMode, inputs, style.
	emptyInputs := []map[string]any{}
	emptyStyle := map[string]any{}
	patchHandlers := map[string]string{"onDestroy": ""}
	cleared, err := UpsertScreen(doc, UpsertScreenInput{
		ID:        "scr-orders",
		FolderID:  strPtr(""),
		ColorMode: strPtr(""),
		Inputs:    &emptyInputs,
		Handlers:  &patchHandlers,
		Style:     &emptyStyle,
	})
	if err != nil {
		t.Fatalf("explicit clear UpsertScreen failed: %v", err)
	}
	if _, exists := cleared["folderId"]; exists {
		t.Fatalf("expected folderId cleared, got %v", cleared["folderId"])
	}
	if _, exists := cleared["colorMode"]; exists {
		t.Fatalf("expected colorMode cleared, got %v", cleared["colorMode"])
	}
	if _, exists := cleared["style"]; exists {
		t.Fatalf("expected style cleared, got %v", cleared["style"])
	}
	if len(cleared["inputs"].([]any)) != 0 {
		t.Fatalf("expected inputs cleared, got %+v", cleared["inputs"])
	}
	if len(cleared["locals"].([]any)) != 1 {
		t.Fatalf("expected locals preserved, got %+v", cleared["locals"])
	}
	gotHandlers = extractStringMap(cleared["handlers"])
	if gotHandlers["onReady"] != "act-load" || len(gotHandlers) != 1 {
		t.Fatalf("expected only onDestroy removed, got %+v", gotHandlers)
	}

	// Empty handler map clears all handlers.
	emptyHandlers := map[string]string{}
	clearedAll, err := UpsertScreen(doc, UpsertScreenInput{
		ID:       "scr-orders",
		Handlers: &emptyHandlers,
	})
	if err != nil {
		t.Fatalf("clear all handlers failed: %v", err)
	}
	if len(extractStringMap(clearedAll["handlers"])) != 0 {
		t.Fatalf("expected all handlers cleared, got %+v", clearedAll["handlers"])
	}
}

func TestUpsertBlockPreservesContractsAndClearsSingleHandler(t *testing.T) {
	inputs := []map[string]any{{"id": "in-title", "name": "Title", "type": "text"}}
	locals := []map[string]any{{"id": "loc-open", "name": "Open", "type": "boolean"}}
	events := []map[string]any{{"id": "ev-save", "name": "OnSave", "mandatory": true}}
	handlers := map[string]string{"onReady": "act-init", "onDestroy": "act-dispose"}
	style := map[string]any{"borderRadius": map[string]any{"desktop": "8px"}}

	doc := map[string]any{"elements": []any{}}
	if _, err := UpsertBlock(doc, UpsertBlockInput{
		ID:       "blk-card",
		Name:     strPtr("OrderCard"),
		FolderID: strPtr("fld-ui"),
		Inputs:   &inputs,
		Locals:   &locals,
		Events:   &events,
		Handlers: &handlers,
		Style:    &style,
		Widgets:  []WidgetInput{{ID: "bw-1", Type: "container", Name: "CardRoot"}},
	}); err != nil {
		t.Fatalf("initial UpsertBlock failed: %v", err)
	}

	// Rename only -> events, inputs, locals, handlers, style, folderId, widgets all survive.
	renamed, err := UpsertBlock(doc, UpsertBlockInput{
		ID:   "blk-card",
		Name: strPtr("InvoiceCard"),
	})
	if err != nil {
		t.Fatalf("rename UpsertBlock failed: %v", err)
	}
	if renamed["name"] != "InvoiceCard" || renamed["folderId"] != "fld-ui" {
		t.Fatalf("unexpected block metadata: %+v", renamed)
	}
	if len(renamed["events"].([]any)) != 1 || len(renamed["inputs"].([]any)) != 1 || len(renamed["locals"].([]any)) != 1 {
		t.Fatalf("block contracts lost on rename: %+v", renamed)
	}
	gotHandlers := extractStringMap(renamed["handlers"])
	if gotHandlers["onReady"] != "act-init" || gotHandlers["onDestroy"] != "act-dispose" {
		t.Fatalf("block handlers lost on rename: %+v", gotHandlers)
	}
	if len(sliceOfMaps(renamed["widgets"])) != 1 {
		t.Fatalf("block widgets lost on rename: %+v", renamed["widgets"])
	}

	// Clear only onDestroy with empty string; onReady and contracts remain intact.
	patch := map[string]string{"onDestroy": ""}
	updated, err := UpsertBlock(doc, UpsertBlockInput{
		ID:       "blk-card",
		Handlers: &patch,
	})
	if err != nil {
		t.Fatalf("partial handler clear failed: %v", err)
	}
	gotHandlers = extractStringMap(updated["handlers"])
	if len(gotHandlers) != 1 || gotHandlers["onReady"] != "act-init" {
		t.Fatalf("expected only onDestroy removed, got %+v", gotHandlers)
	}
	if len(updated["events"].([]any)) != 1 || len(updated["inputs"].([]any)) != 1 {
		t.Fatalf("block contracts unexpectedly altered: %+v", updated)
	}
}

func TestMutateWidgetTree(t *testing.T) {
	doc := map[string]any{"elements": []any{}}
	_, _ = UpsertScreen(doc, UpsertScreenInput{
		ID:    "scr-1",
		Name:  strPtr("Main"),
		Route: strPtr("/"),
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

	// Inserting into non-container fails with actionable error mentioning parent id & primitive type
	_, nonContainerErr := MutateWidgetTree(doc, MutateWidgetTreeInput{
		ContainerID: "scr-1",
		Action:      "insert",
		ParentID:    "btn-1",
		Widget:      &WidgetInput{Type: "text", Name: "Invalid"},
	})
	if !errors.Is(nonContainerErr, ErrNonContainerParent) {
		t.Fatalf("expected ErrNonContainerParent, got %v", nonContainerErr)
	}
	if !strings.Contains(nonContainerErr.Error(), "btn-1") || !strings.Contains(nonContainerErr.Error(), "button") {
		t.Fatalf("expected parent id and primitive type in error, got %v", nonContainerErr)
	}

	// Update nested widget including structured Style patch (LC-28)
	newName := "Heading Updated"
	newClasses := "text-lg font-semibold"
	stylePatch := map[string]any{"padding": map[string]any{"desktop": "12px"}, "fontWeight": map[string]any{"desktop": "600"}}
	updated, err := MutateWidgetTree(doc, MutateWidgetTreeInput{
		ContainerID: "scr-1",
		Action:      "update",
		WidgetID:    "txt-1",
		Patch:       &WidgetPatchIn{Name: &newName, Classes: &newClasses, Props: map[string]string{"style": "heading"}, Style: &stylePatch},
	})
	if err != nil || updated["name"] != "Heading Updated" {
		t.Fatalf("update failed: %+v (err=%v)", updated, err)
	}
	gotStyle, ok := updated["style"].(map[string]any)
	if !ok || gotStyle["padding"] == nil || gotStyle["fontWeight"] == nil {
		t.Fatalf("expected structured style applied, got %+v", updated["style"])
	}
	responsivePatch := map[string]any{"padding": map[string]any{"mobile": map[string]any{"right": "8px"}}}
	updated, err = MutateWidgetTree(doc, MutateWidgetTreeInput{
		ContainerID: "scr-1",
		Action:      "update",
		WidgetID:    "txt-1",
		Patch:       &WidgetPatchIn{Style: &responsivePatch},
	})
	if err != nil {
		t.Fatalf("responsive style merge failed: %v", err)
	}
	firstStyle, ok := updated["style"].(map[string]any)
	firstPadding, paddingOK := firstStyle["padding"].(map[string]any)
	firstMobile, mobileOK := firstPadding["mobile"].(map[string]any)
	if !ok || !paddingOK || !mobileOK || firstMobile["right"] != "8px" {
		t.Fatalf("responsive style patch was not applied: %+v", updated["style"])
	}
	responsivePatch = map[string]any{"padding": map[string]any{"mobile": map[string]any{"left": "4px"}}}
	updated, err = MutateWidgetTree(doc, MutateWidgetTreeInput{
		ContainerID: "scr-1",
		Action:      "update",
		WidgetID:    "txt-1",
		Patch:       &WidgetPatchIn{Style: &responsivePatch},
	})
	if err != nil {
		t.Fatalf("responsive nested style merge failed: %v", err)
	}
	gotStyle = updated["style"].(map[string]any)
	padding, ok := gotStyle["padding"].(map[string]any)
	if !ok || padding["desktop"] != "12px" {
		t.Fatalf("responsive patch lost desktop style: %+v", gotStyle["padding"])
	}
	mobile, ok := padding["mobile"].(map[string]any)
	if !ok || mobile["left"] != "4px" || mobile["right"] != "8px" {
		t.Fatalf("responsive patch did not merge mobile side: %+v", padding["mobile"])
	}
	nestedDelete := map[string]any{"padding": map[string]any{"tablet": nil}}
	updated, err = MutateWidgetTree(doc, MutateWidgetTreeInput{
		ContainerID: "scr-1",
		Action:      "update",
		WidgetID:    "txt-1",
		Patch:       &WidgetPatchIn{Style: &nestedDelete},
	})
	if err != nil {
		t.Fatalf("nested style delete failed: %v", err)
	}
	gotStyle = updated["style"].(map[string]any)
	padding = gotStyle["padding"].(map[string]any)
	if _, exists := padding["tablet"]; exists {
		t.Fatalf("nested null patch retained deleted viewport: %+v", padding)
	}

	// Merge style patch adds key and deletes key set to nil
	mergeStyle := map[string]any{"gap": map[string]any{"desktop": "8px"}, "fontWeight": nil}
	merged, err := MutateWidgetTree(doc, MutateWidgetTreeInput{
		ContainerID: "scr-1",
		Action:      "update",
		WidgetID:    "txt-1",
		Patch:       &WidgetPatchIn{Style: &mergeStyle},
	})
	if err != nil {
		t.Fatalf("style merge failed: %v", err)
	}
	gotStyle = merged["style"].(map[string]any)
	if gotStyle["padding"] == nil || gotStyle["gap"] == nil {
		t.Fatalf("expected padding preserved and gap added, got %+v", gotStyle)
	}
	if _, exists := gotStyle["fontWeight"]; exists {
		t.Fatalf("expected fontWeight deleted via nil value, got %+v", gotStyle)
	}

	// Empty style map clears style
	clearStyle := map[string]any{}
	cleared, err := MutateWidgetTree(doc, MutateWidgetTreeInput{
		ContainerID: "scr-1",
		Action:      "update",
		WidgetID:    "txt-1",
		Patch:       &WidgetPatchIn{Style: &clearStyle},
	})
	if err != nil {
		t.Fatalf("style clear failed: %v", err)
	}
	if _, exists := cleared["style"]; exists {
		t.Fatalf("expected style cleared by empty map, got %+v", cleared["style"])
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
		Name:  strPtr("ShadcnAuto"),
		Route: strPtr("/auto"),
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
		Name:    strPtr("Bad"),
		Route:   strPtr("/bad"),
		Widgets: []WidgetInput{{Type: "totally-unknown-widget", Name: "Bad"}},
	}); !errors.Is(err, ErrInvalidWidgetType) {
		t.Fatalf("expected ErrInvalidWidgetType for unknown widget, got %v", err)
	}
}

func TestHardcodedColorsRejectedInUiMutations(t *testing.T) {
	doc := map[string]any{"elements": []any{}}
	for _, badCls := range []string{"bg-[#12141a]", "bg-indigo-500", "bg-white", "text-zinc-400"} {
		_, err := UpsertScreen(doc, UpsertScreenInput{
			Name:    strPtr("BadColor"),
			Route:   strPtr("/bad-color"),
			Widgets: []WidgetInput{{Type: "container", Name: "Box", Classes: badCls}},
		})
		if !errors.Is(err, ErrHardcodedColor) {
			t.Fatalf("expected ErrHardcodedColor for %q, got %v", badCls, err)
		}
	}

	scr, err := UpsertScreen(doc, UpsertScreenInput{
		ID:      "scr-ok",
		Name:    strPtr("OkColor"),
		Route:   strPtr("/ok-color"),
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

	badStyle := map[string]any{"background": map[string]any{"desktop": "#ff0000"}}
	if _, err := MutateWidgetTree(doc, MutateWidgetTreeInput{
		ContainerID: "scr-ok",
		Action:      "update",
		WidgetID:    "w-ok",
		Patch:       &WidgetPatchIn{Style: &badStyle},
	}); !errors.Is(err, ErrHardcodedColor) {
		t.Fatalf("expected ErrHardcodedColor on style patch, got %v", err)
	}
}
