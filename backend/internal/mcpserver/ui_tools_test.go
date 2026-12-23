package mcpserver

import (
	"context"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
)

func TestMCPUpsertScreenBlockPartialUpdatesAndStylePatch(t *testing.T) {
	store := newMemStore()
	session := connectTestSession(t, Dependencies{
		Projects:    store,
		Events:      studio.NewEventBus(),
		ProjectsDir: t.TempDir(),
		Version:     "test",
	})

	projRes, isErr := callJSONTool[createProjectOutput](t, session, "project_create", map[string]any{
		"id":          "partial-app",
		"name":        "Partial App",
		"kind":        "frontend",
		"stackId":     "react",
		"frameworkId": "react",
	})
	if isErr {
		t.Fatal("project_create failed")
	}
	pid := projRes.Project.ID

	// Seed fld-admin folder so scr-admin's folderId reference passes LC-B06 validation.
	if _, err := callJSONTool[mutationOutput](t, session, "project_manage_folders", map[string]any{
		"projectId": pid,
		"action":    "create",
		"folderId":  "fld-admin",
		"scope":     "interface",
		"name":      "Admin",
	}); err {
		t.Fatal("project_manage_folders create fld-admin failed")
	}

	// Seed referenced lifecycle clientAction handlers so LC-B06 action-ref validation passes.
	for _, act := range []struct{ id, name string }{
		{"act-load", "Load"},
		{"act-clean", "Clean"},
		{"act-init", "Init"},
		{"act-end", "End"},
	} {
		if _, err := callJSONTool[mutationOutput](t, session, "logic_upsert_flow", map[string]any{
			"projectId": pid,
			"id":        act.id,
			"kind":      "clientAction",
			"name":      act.name,
			"nodes": []any{
				map[string]any{"id": "n-start", "type": "start", "name": "Start", "x": 100, "y": 100},
				map[string]any{"id": "n-end", "type": "end", "name": "End", "x": 300, "y": 100},
			},
			"edges": []any{
				map[string]any{"id": "e-1", "from": "n-start", "port": "out", "to": "n-end"},
			},
		}); err {
			t.Fatalf("logic_upsert_flow %s failed", act.id)
		}
	}

	// Seed a Structure for screen/block inputs and locals (LC-B06 forbids primitive parameter types).
	if res, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "data_upsert_structure",
		Arguments: map[string]any{
			"projectId": pid,
			"id":        "str-param",
			"name":      "ParamBox",
			"layer":     "data",
			"attributes": []any{
				map[string]any{"id": "a-val", "name": "value", "dataType": "text"},
			},
		},
	}); err != nil || res.IsError {
		t.Fatalf("data_upsert_structure failed: err=%v content=%s", err, toolText(t, res))
	}

	// LC-B01: Create signedIn screen with inputs, locals, route, handlers, style, widgets.
	if res, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "ui_upsert_screen",
		Arguments: map[string]any{
			"projectId": pid,
			"id":        "scr-admin",
			"name":      "Admin",
			"route":     "/admin",
			"access":    "signedIn",
			"colorMode": "dark",
			"folderId":  "fld-admin",
			"inputs":    []any{map[string]any{"id": "in-1", "name": "Tab", "dataType": "structure", "refStructureId": "str-param"}},
			"locals":    []any{map[string]any{"id": "loc-1", "name": "Dirty", "dataType": "structure", "refStructureId": "str-param"}},
			"handlers":  map[string]any{"onReady": "act-load", "onDestroy": "act-clean"},
			"style":     map[string]any{"padding": map[string]any{"desktop": "24px"}},
			"widgets":   []any{map[string]any{"id": "w-box", "type": "container", "name": "Box"}},
		},
	}); err != nil || res.IsError {
		t.Fatalf("initial ui_upsert_screen failed: err=%v content=%s", err, toolText(t, res))
	}

	// Rename only -> all other fields preserved.
	if _, err := callJSONTool[uiMutationOutput](t, session, "ui_upsert_screen", map[string]any{
		"projectId": pid,
		"id":        "scr-admin",
		"name":      "Admin Console",
	}); err {
		t.Fatal("rename ui_upsert_screen failed")
	}

	scr, isErr := callJSONTool[map[string]any](t, session, "project_get_element", map[string]any{
		"projectId": pid,
		"elementId": "scr-admin",
	})
	if isErr {
		t.Fatal("project_get_element for scr-admin failed")
	}
	if scr["name"] != "Admin Console" || scr["access"] != "signedIn" || scr["route"] != "/admin" || scr["colorMode"] != "dark" || scr["folderId"] != "fld-admin" {
		t.Fatalf("unexpected screen fields after rename: %+v", scr)
	}
	handlers, _ := scr["handlers"].(map[string]any)
	if handlers["onReady"] != "act-load" || handlers["onDestroy"] != "act-clean" {
		t.Fatalf("expected handlers preserved, got %+v", handlers)
	}
	if inputs, _ := scr["inputs"].([]any); len(inputs) != 1 {
		t.Fatalf("expected inputs preserved, got %+v", scr["inputs"])
	}
	if widgets, _ := scr["widgets"].([]any); len(widgets) != 1 {
		t.Fatalf("expected widgets preserved, got %+v", scr["widgets"])
	}

	// LC-B02: Create reusable block with events/inputs/handlers, rename it, then clear one handler.
	if _, err := callJSONTool[uiMutationOutput](t, session, "ui_upsert_block", map[string]any{
		"projectId": pid,
		"id":        "blk-panel",
		"name":      "Panel",
		"inputs":    []any{map[string]any{"id": "in-h", "name": "Heading", "dataType": "structure", "refStructureId": "str-param"}},
		"events":    []any{map[string]any{"id": "ev-ok", "name": "OnConfirm"}},
		"handlers":  map[string]any{"onReady": "act-init", "onDestroy": "act-end"},
		"widgets":   []any{map[string]any{"id": "bw-root", "type": "container", "name": "PanelRoot"}},
	}); err {
		t.Fatal("initial ui_upsert_block failed")
	}

	if _, err := callJSONTool[uiMutationOutput](t, session, "ui_upsert_block", map[string]any{
		"projectId": pid,
		"id":        "blk-panel",
		"name":      "Panel Renamed",
	}); err {
		t.Fatal("rename ui_upsert_block failed")
	}
	if _, err := callJSONTool[uiMutationOutput](t, session, "ui_upsert_block", map[string]any{
		"projectId": pid,
		"id":        "blk-panel",
		"handlers":  map[string]any{"onDestroy": ""},
	}); err {
		t.Fatal("clear single handler ui_upsert_block failed")
	}

	blk, isErr := callJSONTool[map[string]any](t, session, "project_get_element", map[string]any{
		"projectId": pid,
		"elementId": "blk-panel",
	})
	if isErr {
		t.Fatal("project_get_element for blk-panel failed")
	}
	if blk["name"] != "Panel Renamed" {
		t.Fatalf("expected renamed block, got %+v", blk)
	}
	if evs, _ := blk["events"].([]any); len(evs) != 1 {
		t.Fatalf("expected events preserved, got %+v", blk["events"])
	}
	blkHandlers, _ := blk["handlers"].(map[string]any)
	if len(blkHandlers) != 1 || blkHandlers["onReady"] != "act-init" {
		t.Fatalf("expected only onDestroy removed, got %+v", blkHandlers)
	}

	// LC-28: ui_mutate_widget_tree applies structured style patch and clears it with empty map.
	if _, err := callJSONTool[uiMutationOutput](t, session, "ui_mutate_widget_tree", map[string]any{
		"projectId":   pid,
		"containerId": "scr-admin",
		"action":      "update",
		"widgetId":    "w-box",
		"patch": map[string]any{
			"style": map[string]any{"gap": map[string]any{"desktop": "16px"}},
		},
	}); err {
		t.Fatal("ui_mutate_widget_tree style patch failed")
	}
	scr, isErr = callJSONTool[map[string]any](t, session, "project_get_element", map[string]any{
		"projectId": pid,
		"elementId": "scr-admin",
	})
	if isErr {
		t.Fatal("project_get_element after style patch failed")
	}
	ws, _ := scr["widgets"].([]any)
	w0, _ := ws[0].(map[string]any)
	if _, ok := w0["style"].(map[string]any); !ok {
		t.Fatalf("expected style map applied on widget, got %+v", w0["style"])
	}

	if _, err := callJSONTool[uiMutationOutput](t, session, "ui_mutate_widget_tree", map[string]any{
		"projectId":   pid,
		"containerId": "scr-admin",
		"action":      "update",
		"widgetId":    "w-box",
		"patch": map[string]any{
			"style": map[string]any{},
		},
	}); err {
		t.Fatal("ui_mutate_widget_tree style clear failed")
	}
	scr, isErr = callJSONTool[map[string]any](t, session, "project_get_element", map[string]any{
		"projectId": pid,
		"elementId": "scr-admin",
	})
	if isErr {
		t.Fatal("project_get_element after style clear failed")
	}
	ws, _ = scr["widgets"].([]any)
	w0, _ = ws[0].(map[string]any)
	if _, exists := w0["style"]; exists {
		t.Fatalf("expected style removed after empty patch, got %+v", w0["style"])
	}
}

func TestMCPUIMutationOutputsExposeDraftDiagnosticsAndNamedWidgets(t *testing.T) {
	store := newMemStore()
	session := connectTestSession(t, Dependencies{Projects: store, Events: studio.NewEventBus(), Version: "test"})

	proj, isErr := callJSONTool[createProjectOutput](t, session, "project_create", map[string]any{
		"id": "ui-draft-output", "name": "UI Draft Output", "kind": "frontend", "stackId": "react", "frameworkId": "react",
	})
	if isErr {
		t.Fatal("project_create failed")
	}

	screen, isErr := callJSONTool[uiMutationOutput](t, session, "ui_upsert_screen", map[string]any{
		"projectId": proj.Project.ID,
		"id":        "scr-draft-output",
		"name":      "Draft",
		"route":     "/draft",
		"widgets":   []any{map[string]any{"id": "w-filter", "type": "input", "name": "FilterInput"}},
	})
	if isErr {
		t.Fatal("ui_upsert_screen draft save failed")
	}
	assertDraftMutationSummary(t, screen.DiagnosticCount, screen.WarningCount, screen.Diagnostics)
	if screen.ElementID != "scr-draft-output" {
		t.Fatalf("screen mutation lost elementId: %+v", screen)
	}

	pattern, isErr := callJSONTool[uiMutationOutput](t, session, "ui_mutate_widget_tree", map[string]any{
		"projectId":   proj.Project.ID,
		"containerId": "scr-draft-output",
		"action":      "insert_pattern",
		"patternId":   "data-table-card",
	})
	if isErr {
		t.Fatal("ui_mutate_widget_tree insert_pattern failed")
	}
	assertDraftMutationSummary(t, pattern.DiagnosticCount, pattern.WarningCount, pattern.Diagnostics)
	if pattern.ElementID == "" || pattern.NamedWidgets["TableSearchInput"] == "" {
		t.Fatalf("insert_pattern lost elementId or namedWidgets while returning diagnostics: %+v", pattern)
	}
}

func assertDraftMutationSummary(t *testing.T, diagnosticCount, warningCount int, diags []studio.Diagnostic) {
	t.Helper()
	if diagnosticCount == 0 || warningCount == 0 || len(diags) == 0 {
		t.Fatalf("expected draft diagnostics and warnings, got diagnosticCount=%d warningCount=%d diagnostics=%+v", diagnosticCount, warningCount, diags)
	}
	if diagnosticCount != len(diags) {
		t.Fatalf("diagnosticCount=%d but returned %d diagnostics", diagnosticCount, len(diags))
	}
	actualWarnings := 0
	for _, diag := range diags {
		if diag.Severity == "warning" {
			actualWarnings++
		}
	}
	if warningCount != actualWarnings {
		t.Fatalf("warningCount=%d but diagnostics contain %d warnings: %+v", warningCount, actualWarnings, diags)
	}
}

func TestMCPUpsertUIComponent(t *testing.T) {
	store := newMemStore()
	session := connectTestSession(t, Dependencies{
		Projects:    store,
		Events:      studio.NewEventBus(),
		ProjectsDir: t.TempDir(),
		Version:     "test",
	})

	projRes, isErr := callJSONTool[createProjectOutput](t, session, "project_create", map[string]any{
		"id":          "comp-app",
		"name":        "Comp App",
		"kind":        "frontend",
		"stackId":     "react",
		"frameworkId": "react",
	})
	if isErr {
		t.Fatal("project_create failed")
	}
	pid := projRes.Project.ID

	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "ui_upsert_component",
		Arguments: map[string]any{
			"projectId": pid,
			"id":        "cmp-cta",
			"name":      "CTA Button",
			"widget":    "button",
			"shadcn":    "button",
			"props":     map[string]any{"label": "\"Get Started\""},
			"classes":   "bg-primary text-primary-foreground rounded-md px-4 py-2",
		},
	})
	if err != nil || res.IsError {
		t.Fatalf("ui_upsert_component create failed: %s (err=%v)", toolText(t, res), err)
	}

	// Partial update: rename only -> preserves widget, shadcn, props, classes
	res, err = session.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "ui_upsert_component",
		Arguments: map[string]any{
			"projectId": pid,
			"id":        "cmp-cta",
			"name":      "Primary CTA",
		},
	})
	if err != nil || res.IsError {
		t.Fatalf("ui_upsert_component partial update failed: %s (err=%v)", toolText(t, res), err)
	}
	comp, isErr := callJSONTool[map[string]any](t, session, "project_get_element", map[string]any{
		"projectId": pid,
		"elementId": "cmp-cta",
	})
	if isErr || comp["name"] != "Primary CTA" || comp["widget"] != "button" || comp["shadcn"] != "button" {
		t.Fatalf("unexpected uiComponent after partial update: %+v", comp)
	}

	// Hardcoded color rejected
	badRes, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "ui_upsert_component",
		Arguments: map[string]any{
			"projectId": pid,
			"id":        "cmp-cta",
			"classes":   "bg-blue-600 text-white",
		},
	})
	if err != nil || !badRes.IsError {
		t.Fatalf("expected error for hardcoded color classes, got res=%+v err=%v", badRes, err)
	}
}
