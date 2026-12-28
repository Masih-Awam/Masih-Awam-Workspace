package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
)

type memProjectStore struct {
	mu       sync.RWMutex
	projects map[string]domain.Project
}

func newMemStore() *memProjectStore {
	return &memProjectStore{projects: make(map[string]domain.Project)}
}

func (m *memProjectStore) ListProjects(_ context.Context) ([]domain.Project, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]domain.Project, 0, len(m.projects))
	for _, p := range m.projects {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (m *memProjectStore) ProjectByID(_ context.Context, id string) (*domain.Project, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	p, ok := m.projects[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := p
	return &cp, nil
}

func (m *memProjectStore) CreateProject(_ context.Context, p *domain.Project) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.projects[p.ID]; exists {
		return domain.ErrConflict
	}
	m.projects[p.ID] = *p
	return nil
}

func (m *memProjectStore) SaveProject(_ context.Context, p *domain.Project) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.projects[p.ID]; !exists {
		return domain.ErrNotFound
	}
	m.projects[p.ID] = *p
	return nil
}

func (m *memProjectStore) DeleteProject(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.projects[id]; !exists {
		return domain.ErrNotFound
	}
	delete(m.projects, id)
	return nil
}

func connectTestSession(t *testing.T, deps Dependencies) *mcp.ClientSession {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	srv := New(deps)
	go func() {
		_ = srv.Run(ctx, serverTransport)
	}()

	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "0.1.0"}, nil)
	session, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatalf("client.Connect failed: %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

func TestMCPToolsAndResourcesEndToEnd(t *testing.T) {
	store := newMemStore()
	bus := studio.NewEventBus()
	session := connectTestSession(t, Dependencies{Projects: store, Events: bus, Version: "test"})
	ctx := context.Background()

	// 1. Verify tools & resources registration
	toolsRes, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatalf("ListTools failed: %v", err)
	}
	if len(toolsRes.Tools) != len(expectedMCPTools) {
		t.Fatalf("expected %d tools, got %d", len(expectedMCPTools), len(toolsRes.Tools))
	}

	resList, err := session.ListResources(ctx, nil)
	if err != nil || len(resList.Resources) != len(expectedStaticResources) {
		t.Fatalf("expected %d static resources, got %v (err=%v)", len(expectedStaticResources), len(resList.Resources), err)
	}

	tplList, err := session.ListResourceTemplates(ctx, nil)
	if err != nil || len(tplList.ResourceTemplates) != 7 {
		t.Fatalf("expected 7 resource templates, got %v (err=%v)", len(tplList.ResourceTemplates), err)
	}

	// 2. Read static catalog resources
	for _, uri := range []string{
		"workspace://projects",
		"workspace://catalogs/widgets",
		"workspace://catalogs/patterns",
		"workspace://catalogs/flow-nodes",
		"workspace://catalogs/stacks",
		"workspace://catalogs/expressions",
	} {
		rr, err := session.ReadResource(ctx, &mcp.ReadResourceParams{URI: uri})
		if err != nil || len(rr.Contents) == 0 {
			t.Fatalf("ReadResource(%s) failed: %v", uri, err)
		}
	}

	// 3. Create project and verify event bus notification
	eventsCh, unsub := bus.Subscribe("demo-api")
	defer unsub()

	createRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "project_create",
		Arguments: map[string]any{
			"id":          "demo-api",
			"name":        "Demo API",
			"kind":        "backend",
			"stackId":     "nodejs",
			"frameworkId": "express",
		},
	})
	if err != nil || createRes.IsError {
		t.Fatalf("project_create failed: res=%+v err=%v", createRes, err)
	}
	select {
	case evt := <-eventsCh:
		if evt.Type != "project.updated" || evt.Source != "mcp" || evt.Version != 1 {
			t.Fatalf("unexpected event: %+v", evt)
		}
	case <-time.After(time.Second):
		t.Fatal("expected project.updated event")
	}

	// 3b. Error branches on project_create (duplicate, unsupported stack, invalid id)
	for _, badArgs := range []map[string]any{
		{"id": "demo-api", "name": "Dup", "kind": "backend", "stackId": "nodejs", "frameworkId": "express"},
		{"id": "bad-stack", "name": "BadStack", "kind": "backend", "stackId": "rust"},
		{"id": "-bad-id", "name": "BadID", "kind": "frontend", "stackId": "react"},
	} {
		badRes, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "project_create", Arguments: badArgs})
		if err != nil || !badRes.IsError {
			t.Fatalf("expected error from project_create(%v), got res=%+v err=%v", badArgs, badRes, err)
		}
	}

	// 4. List projects, outline & element inspection (happy + error paths)
	listRes, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "project_list", Arguments: map[string]any{}})
	if err != nil || listRes.IsError {
		t.Fatalf("project_list failed: %v", err)
	}

	outlineRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "project_get_outline",
		Arguments: map[string]any{"projectId": "demo-api"},
	})
	if err != nil || outlineRes.IsError {
		t.Fatalf("project_get_outline failed: %v", err)
	}

	// 5. Update settings with OCC conflict then valid version
	staleRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "project_update_settings",
		Arguments: map[string]any{
			"projectId":       "demo-api",
			"expectedVersion": 99,
			"name":            "Stale",
		},
	})
	if err != nil || !staleRes.IsError {
		t.Fatalf("expected tool error on stale expectedVersion, got res=%+v err=%v", staleRes, err)
	}

	updRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "project_update_settings",
		Arguments: map[string]any{
			"projectId":       "demo-api",
			"expectedVersion": 1,
			"name":            "Demo API v2",
		},
	})
	if err != nil || updRes.IsError {
		t.Fatalf("project_update_settings failed: res=%+v err=%v", updRes, err)
	}

	// 6. Manage folders & imports
	fldRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "project_manage_folders",
		Arguments: map[string]any{
			"projectId": "demo-api",
			"action":    "create",
			"scope":     "logic",
			"name":      "Orders",
		},
	})
	if err != nil || fldRes.IsError {
		t.Fatalf("project_manage_folders failed: res=%+v err=%v", fldRes, err)
	}

	impRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "project_manage_imports",
		Arguments: map[string]any{
			"projectId":       "demo-api",
			"action":          "add_table",
			"sourceProjectId": "db-1",
			"targetId":        "ent-1",
		},
	})
	if err != nil || impRes.IsError {
		t.Fatalf("project_manage_imports failed: res=%+v err=%v", impRes, err)
	}

	// Seed an element & test project_get_element + workspace://projects/{id}/elements/{elementId} + invalid validate
	_ = store.SaveProject(ctx, &domain.Project{
		ID:      "demo-api",
		Name:    "Demo API v2",
		Kind:    "backend",
		StackID: "nodejs",
		Data:    `{"id":"demo-api","name":"Demo API v2","kind":"backend","stackId":"nodejs","version":4,"elements":[{"id":"ent-1","kind":"entity","name":"Order","attributes":[]},{"id":"act-bad","kind":"serverAction","name":"Broken","nodes":[{"id":"n1"}],"edges":[{"from":"n1","to":"missing"}]}]}`,
	})
	elToolRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "project_get_element",
		Arguments: map[string]any{"projectId": "demo-api", "elementId": "ent-1"},
	})
	if err != nil || elToolRes.IsError {
		t.Fatalf("project_get_element failed: res=%+v err=%v", elToolRes, err)
	}
	missingElRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "project_get_element",
		Arguments: map[string]any{"projectId": "demo-api", "elementId": "nope"},
	})
	if err != nil || !missingElRes.IsError {
		t.Fatalf("expected error for missing element, got res=%+v err=%v", missingElRes, err)
	}
	elRes, err := session.ReadResource(ctx, &mcp.ReadResourceParams{URI: "workspace://projects/demo-api/elements/ent-1"})
	if err != nil || len(elRes.Contents) == 0 {
		t.Fatalf("ReadResource element happy path failed: %v", err)
	}
	if _, err := session.ReadResource(ctx, &mcp.ReadResourceParams{URI: "workspace://projects/-bad/outline"}); err == nil {
		t.Fatal("expected error for invalid project URI")
	}

	// 7. Validate (returns Valid: false for broken edge) & read templated resources
	valRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "project_validate",
		Arguments: map[string]any{"projectId": "demo-api"},
	})
	if err != nil || valRes.IsError {
		t.Fatalf("project_validate failed: %v", err)
	}
	if raw, _ := json.Marshal(valRes); !bytes.Contains(raw, []byte(`"valid":false`)) || !bytes.Contains(raw, []byte(`"nextRequiredStep":"BLOCKED:`)) {
		t.Fatalf("expected valid:false and BLOCKED nextRequiredStep in validate output, got %s", raw)
	}

	for _, uri := range []string{
		"workspace://projects/demo-api/outline",
		"workspace://projects/demo-api/diagnostics",
	} {
		rr, err := session.ReadResource(ctx, &mcp.ReadResourceParams{URI: uri})
		if err != nil || len(rr.Contents) == 0 {
			t.Fatalf("ReadResource(%s) failed: %v", uri, err)
		}
	}

	// Missing element & missing project return resource not found error
	if _, err := session.ReadResource(ctx, &mcp.ReadResourceParams{URI: "workspace://projects/demo-api/elements/missing"}); err == nil {
		t.Fatal("expected error for missing element resource")
	}
	if _, err := session.ReadResource(ctx, &mcp.ReadResourceParams{URI: "workspace://projects/missing/outline"}); err == nil {
		t.Fatal("expected error for missing project outline resource")
	}

	// Remove intentionally broken act-bad fixture so save-time validation (LC-B06) allows subsequent edits.
	_ = store.SaveProject(ctx, &domain.Project{
		ID:      "demo-api",
		Name:    "Demo API v2",
		Kind:    "backend",
		StackID: "nodejs",
		Data:    `{"id":"demo-api","name":"Demo API v2","kind":"backend","stackId":"nodejs","version":4,"elements":[{"id":"ent-1","kind":"entity","name":"Order","attributes":[]}]}`,
	})

	// 7b. UI Canvas Tools (ui_update_design_tokens, ui_upsert_screen, ui_upsert_block, ui_mutate_widget_tree)
	tokRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "ui_update_design_tokens",
		Arguments: map[string]any{
			"projectId":   "demo-api",
			"stylePreset": "fluent2",
			"colors":      map[string]any{"primary": "#b45309", "mutedForeground": "#57534e"},
			"darkColors":  map[string]any{"background": "#11100e", "cardForeground": "#fafaf9"},
			"radius":      "0.25rem",
		},
	})
	if err != nil || tokRes.IsError {
		t.Fatalf("ui_update_design_tokens failed: res=%+v err=%v", tokRes, err)
	}
	if raw, _ := json.Marshal(tokRes); !bytes.Contains(raw, []byte(`"publishGate":"DEVELOPMENT HANDOFF:`)) {
		t.Fatalf("expected publishGate in mutation output, got %s", raw)
	} else if bytes.Contains(raw, []byte(`>90% coverage`)) || !bytes.Contains(raw, []byte(`Numerical coverage is optional diagnostic metadata`)) {
		t.Fatalf("expected policy-aligned publishGate without mandatory coverage wording, got %s", raw)
	}
	if storedProj, err := store.ProjectByID(ctx, "demo-api"); err != nil {
		t.Fatalf("store.ProjectByID demo-api: %v", err)
	} else {
		rawDoc := string(storedProj.Data)
		for _, want := range []string{`"stylePreset":"fluent"`, `"muted-foreground":"#57534e"`, `"card-foreground":"#fafaf9"`} {
			if !strings.Contains(rawDoc, want) {
				t.Fatalf("expected %s in updated project doc", want)
			}
		}
		feDoc, err := studio.CreateProjectDocument(studio.CreateProjectInput{ID: "fe-seed-check", Name: "FE", Kind: "frontend", StackID: "react", FrameworkID: "react"})
		if err != nil {
			t.Fatalf("CreateProjectDocument frontend: %v", err)
		}
		for _, compName := range []string{`"Chart"`, `"Skeleton"`, `"Empty"`, `"Sheet"`, `"Accordion"`} {
			if !strings.Contains(string(feDoc.Data), compName) {
				t.Fatalf("expected %s in frontend seeded elements", compName)
			}
		}
	}

	// Reject invalid stylePreset and CSS-injection token values
	if badPreset, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "ui_update_design_tokens",
		Arguments: map[string]any{"projectId": "demo-api", "stylePreset": "unknown-preset"},
	}); err != nil || !badPreset.IsError {
		t.Fatalf("expected error for invalid stylePreset, got %+v err=%v", badPreset, err)
	}
	if badCSS, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "ui_update_design_tokens",
		Arguments: map[string]any{"projectId": "demo-api", "colors": map[string]any{"primary": "#fff; } <script>"}},
	}); err != nil || !badCSS.IsError {
		t.Fatalf("expected error for unsafe CSS token value, got %+v err=%v", badCSS, err)
	}
	if badFont, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "project_update_settings",
		Arguments: map[string]any{"projectId": "demo-api", "fontStylesheets": []string{"javascript:alert(1)"}},
	}); err != nil || !badFont.IsError {
		t.Fatalf("expected error for unsafe fontStylesheets URL, got %+v err=%v", badFont, err)
	}

	scrRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "ui_upsert_screen",
		Arguments: map[string]any{
			"projectId": "demo-api",
			"id":        "scr-home",
			"name":      "Home",
			"route":     "/",
			"widgets": []any{
				map[string]any{"id": "box-root", "type": "container", "name": "Root", "classes": "flex flex-col gap-4"},
			},
		},
	})
	if err != nil || scrRes.IsError {
		t.Fatalf("ui_upsert_screen failed: res=%+v err=%v", scrRes, err)
	}

	blkRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "ui_upsert_block",
		Arguments: map[string]any{
			"projectId": "demo-api",
			"id":        "blk-hdr",
			"name":      "Header",
			"widgets":   []any{map[string]any{"type": "text", "name": "Brand", "props": map[string]any{"text": `"App"`}}},
		},
	})
	if err != nil || blkRes.IsError {
		t.Fatalf("ui_upsert_block failed: res=%+v err=%v", blkRes, err)
	}

	mutRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "ui_mutate_widget_tree",
		Arguments: map[string]any{
			"projectId":   "demo-api",
			"containerId": "scr-home",
			"action":      "insert",
			"parentId":    "box-root",
			"widget":      map[string]any{"id": "txt-1", "type": "text", "name": "Greeting", "props": map[string]any{"text": `"Hi"`}},
		},
	})
	if err != nil || mutRes.IsError {
		t.Fatalf("ui_mutate_widget_tree failed: res=%+v err=%v", mutRes, err)
	}

	delElRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "project_delete_element",
		Arguments: map[string]any{"projectId": "demo-api", "elementId": "blk-hdr"},
	})
	if err != nil || delElRes.IsError {
		t.Fatalf("project_delete_element failed: res=%+v err=%v", delElRes, err)
	}
	if missingDel, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "project_delete_element",
		Arguments: map[string]any{"projectId": "demo-api", "elementId": "blk-hdr"},
	}); err != nil || !missingDel.IsError {
		t.Fatalf("expected error deleting missing element, got %+v err=%v", missingDel, err)
	}

	// 7c. Data & Logic Tools + Discovery Resources (components, blocks, contracts)
	for _, tc := range []struct {
		name string
		args map[string]any
	}{
		{"data_upsert_entity", map[string]any{"projectId": "demo-api", "name": "OilBatch", "attributes": []any{map[string]any{"name": "Code", "dataType": "text"}}}},
		{"data_upsert_structure", map[string]any{"projectId": "demo-api", "name": "BatchDTO", "layer": "logic", "attributes": []any{map[string]any{"name": "Code", "dataType": "text"}}}},
		{"data_upsert_variable", map[string]any{"projectId": "demo-api", "kind": "clientVariable", "name": "ActiveZone", "dataType": "text", "value": "A"}},
		{"logic_upsert_flow", map[string]any{
			"projectId": "demo-api", "kind": "clientAction", "name": "OpenHome",
			"nodes": []any{map[string]any{"id": "n1", "type": "start", "name": "Start"}, map[string]any{"id": "n2", "type": "end", "name": "End"}},
			"edges": []any{map[string]any{"from": "n1", "to": "n2"}},
		}},
		{"api_upsert_exposed_service", map[string]any{"projectId": "demo-api", "name": "OilAPI", "basePath": "/api/oil", "operations": []any{map[string]any{"name": "List", "method": "GET", "path": "/batches"}}}},
	} {
		r, err := session.CallTool(ctx, &mcp.CallToolParams{Name: tc.name, Arguments: tc.args})
		if err != nil || r.IsError {
			t.Fatalf("%s failed: res=%+v err=%v", tc.name, r, err)
		}
	}
	for _, uri := range []string{
		"workspace://projects/demo-api/components",
		"workspace://projects/demo-api/blocks",
		"workspace://projects/demo-api/contracts",
	} {
		rr, err := session.ReadResource(ctx, &mcp.ReadResourceParams{URI: uri})
		if err != nil || len(rr.Contents) == 0 {
			t.Fatalf("ReadResource(%s) failed: %v", uri, err)
		}
	}

	// 8. Delete requires confirm=true
	refusedDel, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "project_delete",
		Arguments: map[string]any{"projectId": "demo-api", "confirm": false},
	})
	if err != nil || !refusedDel.IsError {
		t.Fatalf("expected project_delete to refuse confirm=false, got res=%+v err=%v", refusedDel, err)
	}

	okDel, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "project_delete",
		Arguments: map[string]any{"projectId": "demo-api", "confirm": true},
	})
	if err != nil || okDel.IsError {
		t.Fatalf("project_delete failed: res=%+v err=%v", okDel, err)
	}
}

func TestStreamableHTTPHandler(t *testing.T) {
	store := newMemStore()
	handler := NewStreamableHTTPHandler(Dependencies{Projects: store, Events: studio.NewEventBus(), Version: "test"})

	initBody, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "initialize",
		"params": map[string]any{
			"protocolVersion": "2025-03-26",
			"capabilities":    map[string]any{},
			"clientInfo":      map[string]any{"name": "http-test", "version": "1.0.0"},
		},
	})
	req := httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewReader(initBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK from StreamableHTTPHandler, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestMCPFlowGraphErrorsKeepTargetedPointer(t *testing.T) {
	projects := newMemStore()
	session := connectTestSession(t, Dependencies{Projects: projects, Events: studio.NewEventBus(), Version: "test"})
	ctx := context.Background()

	created, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "project_create",
		Arguments: map[string]any{
			"id": "graph-diag", "name": "Graph diagnostics", "kind": "backend", "stackId": "nodejs", "frameworkId": "express",
		},
	})
	if err != nil || created.IsError {
		t.Fatalf("project_create failed: %s (err=%v)", toolText(t, created), err)
	}

	res, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "logic_upsert_flow",
		Arguments: map[string]any{
			"projectId": "graph-diag", "id": "flow-switch", "kind": "serverAction", "name": "Switch action",
			"nodes": []any{
				map[string]any{"id": "start", "type": "start", "name": "Start"},
				map[string]any{"id": "switch", "type": "switch", "name": "Switch", "props": map[string]any{"cases": `[{"id":"active","condition":"Active"}]`}},
				map[string]any{"id": "end", "type": "end", "name": "End"},
			},
			"edges": []any{
				map[string]any{"id": "e-start", "from": "start", "to": "switch"},
				map[string]any{"id": "e-switch", "from": "switch", "port": "case:missing", "to": "end"},
			},
		},
	})
	if err != nil || !res.IsError {
		t.Fatalf("expected invalid flow graph error, result=%+v err=%v", res, err)
	}
	msg := toolText(t, res)
	if !strings.Contains(msg, "invalid_edge_port") || !strings.Contains(msg, "/edges/1/port") || !strings.Contains(msg, "case:active, otherwise") {
		t.Fatalf("expected targeted switch-port diagnostic, got %q", msg)
	}

	stored, err := projects.ProjectByID(ctx, "graph-diag")
	if err != nil {
		t.Fatalf("ProjectByID: %v", err)
	}
	doc, err := studio.ParseDocument(stored.Data)
	if err != nil || studio.VersionOf(doc) != 1 {
		t.Fatalf("failed graph mutation should not change revision (version=%d err=%v)", studio.VersionOf(doc), err)
	}
}
