package mcpserver

import (
	"context"
	"encoding/json"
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
	defer session.Close()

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
