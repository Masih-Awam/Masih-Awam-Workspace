package mcpserver

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
)

func toolText(t *testing.T, res *mcp.CallToolResult) string {
	t.Helper()
	var b strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			b.WriteString(tc.Text)
		}
	}
	return b.String()
}

func TestMCPAtomicPersistenceAndConflictDetails(t *testing.T) {
	dir := t.TempDir()
	fs, err := store.NewFileProjectStore(dir)
	if err != nil {
		t.Fatalf("NewFileProjectStore failed: %v", err)
	}
	session := connectTestSession(t, Dependencies{Projects: fs, Events: studio.NewEventBus(), Version: "test"})
	ctx := context.Background()

	// Create project via MCP (version 1)
	res, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "project_create",
		Arguments: map[string]any{
			"id":          "atomic-api",
			"name":        "Atomic API",
			"kind":        "backend",
			"stackId":     "nodejs",
			"frameworkId": "express",
		},
	})
	if err != nil || res.IsError {
		t.Fatalf("project_create failed: res=%+v err=%v", res, err)
	}

	// Valid update bumps version 1 -> 2 atomically via FileProjectStore.MutateProject
	res, err = session.CallTool(ctx, &mcp.CallToolParams{
		Name: "project_update_settings",
		Arguments: map[string]any{
			"projectId":       "atomic-api",
			"expectedVersion": 1,
			"name":            "Atomic API v2",
		},
	})
	if err != nil || res.IsError {
		t.Fatalf("project_update_settings failed: %s (err=%v)", toolText(t, res), err)
	}

	// Stale expectedVersion returns VersionConflictError with expected & current revision numbers
	stale, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "project_update_settings",
		Arguments: map[string]any{
			"projectId":       "atomic-api",
			"expectedVersion": 1,
			"name":            "ShouldFail",
		},
	})
	if err != nil || !stale.IsError {
		t.Fatalf("expected OCC conflict error, got res=%+v err=%v", stale, err)
	}
	msg := toolText(t, stale)
	if !strings.Contains(msg, "expected version 1") || !strings.Contains(msg, "current version 2") {
		t.Fatalf("expected conflict message with expected & current versions, got: %s", msg)
	}

	// Verify stored project version remained 2
	p, err := fs.ProjectByID(ctx, "atomic-api")
	if err != nil {
		t.Fatalf("ProjectByID failed: %v", err)
	}
	doc, _ := studio.ParseDocument(p.Data)
	if studio.VersionOf(doc) != 2 {
		t.Fatalf("expected persisted version 2, got %d", studio.VersionOf(doc))
	}
}

func TestMCPSaveValidationHardRejectVsDraftAllow(t *testing.T) {
	dir := t.TempDir()
	fs, err := store.NewFileProjectStore(dir)
	if err != nil {
		t.Fatalf("NewFileProjectStore failed: %v", err)
	}
	session := connectTestSession(t, Dependencies{Projects: fs, Events: studio.NewEventBus(), Version: "test"})
	ctx := context.Background()

	// Create a frontend project (starts incomplete: draft warnings/diagnostics)
	res, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "project_create",
		Arguments: map[string]any{
			"id":          "draft-fe",
			"name":        "Draft FE",
			"kind":        "frontend",
			"stackId":     "react",
			"frameworkId": "react",
		},
	})
	if err != nil || res.IsError {
		t.Fatalf("project_create failed: res=%+v err=%v", res, err)
	}

	// Draft save succeeds even with incomplete diagnostics and returns diagnostic summary
	updRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "project_update_settings",
		Arguments: map[string]any{
			"projectId":   "draft-fe",
			"description": "work in progress",
		},
	})
	if err != nil || updRes.IsError {
		t.Fatalf("expected incomplete draft save to succeed, got %s (err=%v)", toolText(t, updRes), err)
	}
	var out mutationOutput
	if err := json.Unmarshal([]byte(toolText(t, updRes)), &out); err != nil {
		t.Fatalf("unmarshal mutationOutput failed: %v (%s)", err, toolText(t, updRes))
	}
	if out.Version != 2 {
		t.Fatalf("expected version 2 after draft save, got %d", out.Version)
	}
	if out.DiagnosticCount == 0 || len(out.Diagnostics) == 0 {
		t.Fatalf("expected draft diagnostics summary in mutationOutput, got %+v", out)
	}

	// Hard structural/referential error (invalid_navigate_target) is REJECTED without bumping version
	badRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "logic_upsert_flow",
		Arguments: map[string]any{
			"projectId": "draft-fe",
			"id":        "ca-bad-nav",
			"kind":      "clientAction",
			"name":      "BadNav",
			"nodes": []any{
				map[string]any{"id": "n1", "type": "start", "name": "Start"},
				map[string]any{"id": "n2", "type": "navigate", "name": "GoMissing", "props": map[string]any{"screenId": "missing-scr"}},
				map[string]any{"id": "n3", "type": "end", "name": "End"},
			},
			"edges": []any{
				map[string]any{"from": "n1", "to": "n2"},
				map[string]any{"from": "n2", "to": "n3"},
			},
		},
	})
	if err != nil || !badRes.IsError {
		t.Fatalf("expected hard validation error for missing navigate target, got res=%+v err=%v", badRes, err)
	}
	badMsg := toolText(t, badRes)
	if !strings.Contains(badMsg, "invalid_navigate_target") {
		t.Fatalf("expected diagnostic code invalid_navigate_target in error, got: %s", badMsg)
	}

	// Version MUST NOT have bumped and bad element MUST NOT be persisted
	p, err := fs.ProjectByID(ctx, "draft-fe")
	if err != nil {
		t.Fatalf("ProjectByID failed: %v", err)
	}
	doc, _ := studio.ParseDocument(p.Data)
	if studio.VersionOf(doc) != 2 {
		t.Fatalf("expected version to stay 2 after rejected write, got %d", studio.VersionOf(doc))
	}
	if _, err := studio.GetElement(*p, "ca-bad-nav"); err == nil {
		t.Fatal("expected rejected element ca-bad-nav not to be persisted")
	}
}

func TestMCPLogicMutateFlowTimerAndExternalService(t *testing.T) {
	session := connectTestSession(t, Dependencies{Projects: newMemStore(), Events: studio.NewEventBus(), Version: "test"})
	ctx := context.Background()

	res, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "project_create",
		Arguments: map[string]any{
			"id":          "ops-api",
			"name":        "Ops API",
			"kind":        "backend",
			"stackId":     "nodejs",
			"frameworkId": "express",
		},
	})
	if err != nil || res.IsError {
		t.Fatalf("project_create failed: res=%+v err=%v", res, err)
	}

	// 1. Create a serverAction flow
	flowRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "logic_upsert_flow",
		Arguments: map[string]any{
			"projectId": "ops-api",
			"id":        "sa-sync",
			"kind":      "serverAction",
			"name":      "SyncERP",
			"nodes": []any{
				map[string]any{"id": "n-start", "type": "start", "name": "Start", "x": 100, "y": 40},
				map[string]any{"id": "n-end", "type": "end", "name": "End", "x": 100, "y": 240},
			},
			"edges": []any{
				map[string]any{"id": "e1", "from": "n-start", "port": "out", "to": "n-end"},
			},
		},
	})
	if err != nil || flowRes.IsError {
		t.Fatalf("logic_upsert_flow failed: %s (err=%v)", toolText(t, flowRes), err)
	}

	// 2. Incrementally insert a log node after n-start
	mutRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "logic_mutate_flow",
		Arguments: map[string]any{
			"projectId": "ops-api",
			"flowId":    "sa-sync",
			"action":    "insert_node",
			"afterId":   "n-start",
			"afterPort": "out",
			"node": map[string]any{
				"id":    "n-log",
				"type":  "log",
				"name":  "LogStart",
				"x":     100,
				"y":     140,
				"props": map[string]any{"message": `"syncing"`, "severity": "info"},
			},
		},
	})
	if err != nil || mutRes.IsError {
		t.Fatalf("logic_mutate_flow(insert_node) failed: %s (err=%v)", toolText(t, mutRes), err)
	}

	// 3. Upsert Timer (LC-20)
	tmRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "logic_upsert_timer",
		Arguments: map[string]any{
			"projectId":      "ops-api",
			"id":             "tm-sync",
			"name":           "DailySync",
			"actionId":       "sa-sync",
			"schedule":       "daily",
			"time":           "03:00",
			"timeoutMinutes": 10,
		},
	})
	if err != nil || tmRes.IsError {
		t.Fatalf("logic_upsert_timer failed: %s (err=%v)", toolText(t, tmRes), err)
	}

	// 4. Upsert External Service (LC-22)
	extRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "api_upsert_external_service",
		Arguments: map[string]any{
			"projectId": "ops-api",
			"id":        "ext-erp",
			"name":      "ERP",
			"protocol":  "rest",
			"address":   "https://erp.example.com",
			"operations": []any{
				map[string]any{"name": "SyncItems", "method": "POST", "path": "/items/sync"},
			},
		},
	})
	if err != nil || extRes.IsError {
		t.Fatalf("api_upsert_external_service failed: %s (err=%v)", toolText(t, extRes), err)
	}
}

func TestMCPUpsertEntityDiagramAndSqlQuery(t *testing.T) {
	dir := t.TempDir()
	fs, err := store.NewFileProjectStore(dir)
	if err != nil {
		t.Fatalf("NewFileProjectStore failed: %v", err)
	}
	session := connectTestSession(t, Dependencies{Projects: fs, Events: studio.NewEventBus(), Version: "test"})
	ctx := context.Background()

	if res, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "project_create",
		Arguments: map[string]any{
			"id":          "db-parity",
			"name":        "DB Parity",
			"kind":        "backend",
			"stackId":     "nodejs",
			"frameworkId": "express",
		},
	}); err != nil || res.IsError {
		t.Fatalf("project_create failed: %s (err=%v)", toolText(t, res), err)
	}

	// LC-04: create then partially update entityDiagram
	res, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "data_upsert_entity_diagram",
		Arguments: map[string]any{
			"projectId": "db-parity",
			"id":        "diag-main",
			"name":      "Main Diagram",
			"positions": map[string]any{"ent-1": map[string]any{"x": 120, "y": 80}},
			"schemaPositions": map[string]any{
				"__overview__": map[string]any{"ent-1": map[string]any{"x": 10, "y": 20}},
			},
			"relationshipRoutes": map[string]any{
				"rel-1": map[string]any{"axis": "y", "offset": 32},
			},
		},
	})
	if err != nil || res.IsError {
		t.Fatalf("data_upsert_entity_diagram create failed: %s (err=%v)", toolText(t, res), err)
	}
	res, err = session.CallTool(ctx, &mcp.CallToolParams{
		Name: "data_upsert_entity_diagram",
		Arguments: map[string]any{
			"projectId": "db-parity",
			"id":        "diag-main",
			"name":      "Renamed Diagram",
		},
	})
	if err != nil || res.IsError {
		t.Fatalf("data_upsert_entity_diagram partial update failed: %s (err=%v)", toolText(t, res), err)
	}
	diag, isErr := callJSONTool[map[string]any](t, session, "project_get_element", map[string]any{
		"projectId": "db-parity",
		"elementId": "diag-main",
	})
	if isErr || diag["name"] != "Renamed Diagram" || diag["positions"] == nil || diag["relationshipRoutes"] == nil {
		t.Fatalf("unexpected diagram after partial update: %+v", diag)
	}

	// LC-09: create then partially update sqlQuery
	res, err = session.CallTool(ctx, &mcp.CallToolParams{
		Name: "data_upsert_sql_query",
		Arguments: map[string]any{
			"projectId": "db-parity",
			"id":        "sql-report",
			"name":      "Active Users",
			"sql":       "SELECT id FROM users WHERE active = true",
			"schema":    "public",
			"readOnly":  true,
		},
	})
	if err != nil || res.IsError {
		t.Fatalf("data_upsert_sql_query create failed: %s (err=%v)", toolText(t, res), err)
	}
	res, err = session.CallTool(ctx, &mcp.CallToolParams{
		Name: "data_upsert_sql_query",
		Arguments: map[string]any{
			"projectId": "db-parity",
			"id":        "sql-report",
			"readOnly":  false,
		},
	})
	if err != nil || res.IsError {
		t.Fatalf("data_upsert_sql_query partial update failed: %s (err=%v)", toolText(t, res), err)
	}
	q, isErr := callJSONTool[map[string]any](t, session, "project_get_element", map[string]any{
		"projectId": "db-parity",
		"elementId": "sql-report",
	})
	if isErr || q["name"] != "Active Users" || q["schema"] != "public" || q["readOnly"] != false {
		t.Fatalf("unexpected sqlQuery after partial update: %+v", q)
	}
}

func TestMCPDataAndLogicMutationOutputsExposeDraftDiagnostics(t *testing.T) {
	store := newMemStore()
	session := connectTestSession(t, Dependencies{Projects: store, Events: studio.NewEventBus(), Version: "test"})
	project, isErr := callJSONTool[createProjectOutput](t, session, "project_create", map[string]any{
		"id": "draft-mutations", "name": "Draft Mutations", "kind": "frontend", "stackId": "react", "frameworkId": "react",
	})
	if isErr {
		t.Fatal("project_create failed")
	}

	variable, isErr := callJSONTool[uiMutationOutput](t, session, "data_upsert_variable", map[string]any{
		"projectId": project.Project.ID,
		"id":        "var-modal-open",
		"kind":      "clientVariable",
		"name":      "CatalogModalOpen",
		"dataType":  "boolean",
	})
	if isErr {
		t.Fatal("data_upsert_variable draft save failed")
	}
	assertDraftMutationSummary(t, variable.DiagnosticCount, variable.WarningCount, variable.Diagnostics)
	if !diagnosticHasCode(variable.Diagnostics, "transient_state_in_client_variable") {
		t.Fatalf("data mutation omitted expected draft warning: %+v", variable.Diagnostics)
	}

	flow, isErr := callJSONTool[uiMutationOutput](t, session, "logic_upsert_flow", map[string]any{
		"projectId": project.Project.ID,
		"id":        "act-overlap",
		"kind":      "clientAction",
		"name":      "Overlap",
		"nodes": []any{
			map[string]any{"id": "n-start", "type": "start", "name": "Start", "x": 100, "y": 100},
			map[string]any{"id": "n-end", "type": "end", "name": "End", "x": 100, "y": 100},
		},
		"edges": []any{map[string]any{"id": "e-start-end", "from": "n-start", "port": "out", "to": "n-end"}},
	})
	if isErr {
		t.Fatal("logic_upsert_flow draft save failed")
	}
	assertDraftMutationSummary(t, flow.DiagnosticCount, flow.WarningCount, flow.Diagnostics)
	if !diagnosticHasCode(flow.Diagnostics, "flow_node_overlap") {
		t.Fatalf("logic mutation omitted expected flow warning: %+v", flow.Diagnostics)
	}
}

func TestMCPFlowAndExternalServiceUpsertsPreserveOmittedFields(t *testing.T) {
	store := newMemStore()
	session := connectTestSession(t, Dependencies{Projects: store, Events: studio.NewEventBus(), Version: "test"})
	project, isErr := callJSONTool[createProjectOutput](t, session, "project_create", map[string]any{
		"id": "upsert-preserve", "name": "Upsert Preserve", "kind": "frontend", "stackId": "react", "frameworkId": "react",
	})
	if isErr {
		t.Fatal("project_create failed")
	}
	projectID := project.Project.ID
	call := func(name string, args map[string]any) {
		t.Helper()
		res, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
		if err != nil || res.IsError {
			t.Fatalf("%s failed: %s (err=%v)", name, toolText(t, res), err)
		}
	}
	call("data_upsert_structure", map[string]any{
		"projectId": projectID, "id": "st-flow-param", "name": "FlowParam", "layer": "data", "attributes": []any{},
	})
	get := func(id string) map[string]any {
		t.Helper()
		el, isErr := callJSONTool[map[string]any](t, session, "project_get_element", map[string]any{"projectId": projectID, "elementId": id})
		if isErr {
			t.Fatalf("project_get_element(%s) failed", id)
		}
		return el
	}

	call("logic_upsert_flow", map[string]any{
		"projectId": projectID, "id": "flow-preserve", "kind": "clientAction", "name": "Initial Flow",
		"inputs":  []any{map[string]any{"id": "arg-old", "name": "oldInput", "dataType": "structure", "refStructureId": "st-flow-param"}},
		"outputs": []any{map[string]any{"id": "out-kept", "name": "result", "dataType": "structure", "refStructureId": "st-flow-param"}},
		"locals":  []any{map[string]any{"id": "local-kept", "name": "scratch", "dataType": "structure", "refStructureId": "st-flow-param"}},
		"nodes": []any{
			map[string]any{"id": "start", "type": "start", "name": "Start", "x": 100, "y": 100},
			map[string]any{"id": "end", "type": "end", "name": "End", "x": 260, "y": 100},
		},
		"edges": []any{map[string]any{"id": "start-end", "from": "start", "port": "out", "to": "end"}},
	})
	initialFlow := get("flow-preserve")

	// Metadata-only update: nodes/edges are omitted, so their existing graph must survive the SDK decode and mutation.
	call("logic_upsert_flow", map[string]any{
		"projectId": projectID, "id": "flow-preserve", "kind": "clientAction", "name": "Renamed Flow",
		"inputs": []any{map[string]any{"id": "arg-new", "name": "newInput", "dataType": "structure", "refStructureId": "st-flow-param"}},
	})
	flow := get("flow-preserve")
	assertJSONFieldEqual(t, "flow nodes after metadata-only patch", flow["nodes"], initialFlow["nodes"])
	assertJSONFieldEqual(t, "flow edges after metadata-only patch", flow["edges"], initialFlow["edges"])
	assertJSONFieldEqual(t, "flow outputs after metadata-only patch", flow["outputs"], initialFlow["outputs"])
	assertJSONFieldEqual(t, "flow locals after metadata-only patch", flow["locals"], initialFlow["locals"])
	if flow["name"] != "Renamed Flow" || !hasJSONElementID(flow["inputs"], "arg-new") {
		t.Fatalf("metadata-only flow update was not applied: %+v", flow)
	}
	metadataFlow := flow

	// Graph-only update: omitted metadata is preserved while the supplied graph replaces the old graph.
	call("logic_upsert_flow", map[string]any{
		"projectId": projectID, "id": "flow-preserve", "kind": "clientAction",
		"nodes": []any{
			map[string]any{"id": "start", "type": "start", "name": "New Start", "x": 100, "y": 100},
			map[string]any{"id": "end", "type": "end", "name": "New End", "x": 260, "y": 100},
		},
		"edges": []any{map[string]any{"id": "end-start", "from": "start", "port": "out", "to": "end"}},
	})
	flow = get("flow-preserve")
	if flow["name"] != "Renamed Flow" {
		t.Fatalf("graph-only flow update erased metadata: %+v", flow)
	}
	assertJSONFieldEqual(t, "flow inputs after graph-only patch", flow["inputs"], metadataFlow["inputs"])
	assertJSONFieldEqual(t, "flow outputs after graph-only patch", flow["outputs"], initialFlow["outputs"])
	assertJSONFieldEqual(t, "flow locals after graph-only patch", flow["locals"], initialFlow["locals"])
	if !hasJSONElementID(flow["edges"], "end-start") {
		t.Fatalf("graph-only flow update did not replace edges: %+v", flow["edges"])
	}
	// An explicit empty list clears the corresponding field; omission above preserved it.
	call("logic_upsert_flow", map[string]any{"projectId": projectID, "id": "flow-preserve", "kind": "clientAction", "inputs": []any{}})
	flow = get("flow-preserve")
	if values, ok := flow["inputs"].([]any); !ok || len(values) != 0 {
		t.Fatalf("explicit empty flow inputs did not clear the field: %#v", flow["inputs"])
	}

	call("api_upsert_external_service", map[string]any{
		"projectId": projectID, "id": "service-preserve", "name": "Inventory API", "protocol": "rest", "address": "https://inventory.example.test",
		"tls": map[string]any{"verify": true}, "auth": map[string]any{"type": "bearer", "token": "placeholder"},
		"headers":    []any{map[string]any{"name": "X-Tenant", "value": "inventory"}},
		"cookies":    []any{map[string]any{"name": "session", "value": "sample"}},
		"operations": []any{map[string]any{"id": "op-list", "name": "List", "method": "GET", "path": "/items", "params": []any{}}},
	})
	initialService := get("service-preserve")
	call("api_upsert_external_service", map[string]any{
		"projectId": projectID, "id": "service-preserve", "name": "Renamed Inventory API", "tls": map[string]any{"verify": false},
	})
	service := get("service-preserve")
	for _, field := range []string{"protocol", "address", "auth", "headers", "cookies", "operations"} {
		assertJSONFieldEqual(t, "service "+field+" after metadata-only patch", service[field], initialService[field])
	}
	if service["name"] != "Renamed Inventory API" || jsonFieldBool(service["tls"], "verify") {
		t.Fatalf("external-service metadata update did not apply: %+v", service)
	}
	metadataService := service

	// Operations-only update is the service equivalent of a graph-only flow update.
	call("api_upsert_external_service", map[string]any{
		"projectId": projectID, "id": "service-preserve",
		"operations": []any{map[string]any{"id": "op-count", "name": "Count", "method": "GET", "path": "/count", "params": []any{}}},
	})
	service = get("service-preserve")
	for _, field := range []string{"name", "protocol", "address", "tls", "auth", "headers", "cookies"} {
		assertJSONFieldEqual(t, "service "+field+" after operations-only patch", service[field], metadataService[field])
	}
	if !hasJSONElementID(service["operations"], "op-count") {
		t.Fatalf("operations-only service update did not replace operations: %+v", service["operations"])
	}
	call("api_upsert_external_service", map[string]any{
		"projectId": projectID, "id": "service-preserve", "operations": []any{}, "headers": []any{}, "cookies": []any{},
	})
	service = get("service-preserve")
	for _, field := range []string{"operations", "headers", "cookies"} {
		if values, ok := service[field].([]any); !ok || len(values) != 0 {
			t.Fatalf("explicit empty %s did not clear the field: %#v", field, service[field])
		}
	}

	assertMCPInputFieldsOptional(t, session, "logic_upsert_flow", "name", "inputs", "outputs", "locals", "nodes", "edges")
	assertMCPInputFieldsOptional(t, session, "api_upsert_external_service", "name", "address", "tls", "auth", "headers", "cookies", "operations")
}

func assertJSONFieldEqual(t *testing.T, label string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%s changed: got %#v, want %#v", label, got, want)
	}
}

func hasJSONElementID(value any, id string) bool {
	items, ok := value.([]any)
	if !ok {
		return false
	}
	for _, raw := range items {
		item, ok := raw.(map[string]any)
		if ok && item["id"] == id {
			return true
		}
	}
	return false
}

func jsonFieldBool(value any, key string) bool {
	obj, ok := value.(map[string]any)
	if !ok {
		return false
	}
	got, _ := obj[key].(bool)
	return got
}

func assertMCPInputFieldsOptional(t *testing.T, session *mcp.ClientSession, name string, fields ...string) {
	t.Helper()
	res, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("ListTools failed: %v", err)
	}
	for _, tool := range res.Tools {
		if tool.Name != name {
			continue
		}
		raw, err := json.Marshal(tool.InputSchema)
		if err != nil {
			t.Fatalf("marshal %s schema: %v", name, err)
		}
		var schema struct {
			Required []string `json:"required"`
		}
		if err := json.Unmarshal(raw, &schema); err != nil {
			t.Fatalf("decode %s schema: %v", name, err)
		}
		for _, field := range fields {
			for _, required := range schema.Required {
				if required == field {
					t.Errorf("%s schema still requires %q, preventing preserve-on-omission updates", name, field)
				}
			}
		}
		return
	}
	t.Fatalf("tool %q missing from ListTools", name)
}

func diagnosticHasCode(diags []studio.Diagnostic, code string) bool {
	for _, diag := range diags {
		if diag.Code == code {
			return true
		}
	}
	return false
}

func TestExpressionCatalogResource(t *testing.T) {
	ctx := context.Background()
	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0.0.1"}, nil)
	registerExpressionCatalogResource(srv)

	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(ctx, serverTransport, nil); err != nil {
		t.Fatalf("server connect failed: %v", err)
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "0.0.1"}, nil)
	session, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatalf("client connect failed: %v", err)
	}
	defer func() {
		if err := session.Close(); err != nil {
			t.Errorf("close MCP session: %v", err)
		}
	}()

	res, err := session.ReadResource(ctx, &mcp.ReadResourceParams{URI: "workspace://catalogs/expressions"})
	if err != nil {
		t.Fatalf("ReadResource expressions failed: %v", err)
	}
	if len(res.Contents) != 1 || res.Contents[0].MIMEType != "application/json" {
		t.Fatalf("unexpected resource contents: %+v", res.Contents)
	}
	var parsed studio.ExpressionCatalogData
	if err := json.Unmarshal([]byte(res.Contents[0].Text), &parsed); err != nil {
		t.Fatalf("invalid JSON from expression catalog resource: %v", err)
	}
	if len(parsed.Groups) != 5 || len(parsed.Operators) != 13 {
		t.Fatalf("unexpected catalog counts: groups=%d operators=%d", len(parsed.Groups), len(parsed.Operators))
	}
}
