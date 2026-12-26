package workspace_e2e_test

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
)

func TestStudioMCPCatalogAndValidationParityE2E(t *testing.T) {
	env := startParityEnv(t)
	pid := seedInventoryProject(t, env)

	// LC-B06: Side-by-side Studio REST PUT vs HTTP MCP vs stdio MCP structural rejection parity.
	t.Run("LC-B06_RESTAndMCPSameStructuralRejection", func(t *testing.T) {
		code, hdr, rawGet := doJSON(t, env.httpClient, http.MethodGet, env.baseURL+"/api/v1/projects/"+pid, "", nil)
		if code != 200 {
			t.Fatalf("GET project failed: %d %s", code, rawGet)
		}
		baseETag := hdr.Get("ETag")
		var proj map[string]any
		if err := json.Unmarshal(rawGet, &proj); err != nil {
			t.Fatal(err)
		}
		baseVer := int64(proj["version"].(float64))

		// Inject a duplicate element ID into the REST PUT payload.
		elements, _ := proj["elements"].([]any)
		dup := map[string]any{"id": "ent-item", "kind": "entity", "name": "ItemDup", "attributes": []any{}}
		proj["elements"] = append(slices.Clone(elements), dup)

		putCode, putHdr, putBody := doPutWithIfMatch(t, env.httpClient, env.baseURL+"/api/v1/projects/"+pid, env.baseURL, baseETag, proj)
		if putCode != 422 {
			t.Fatalf("expected 422 for duplicate_element_id via REST PUT, got %d %s", putCode, putBody)
		}
		if ct := putHdr.Get("Content-Type"); !strings.HasPrefix(ct, "application/problem+json") {
			t.Fatalf("expected RFC 9457 application/problem+json, got %q", ct)
		}
		var prob struct {
			Code   string `json:"code"`
			Errors []struct {
				Code    string `json:"code"`
				Pointer string `json:"pointer"`
				Detail  string `json:"detail"`
			} `json:"errors"`
		}
		if err := json.Unmarshal(putBody, &prob); err != nil {
			t.Fatalf("unmarshal problem details: %v", err)
		}
		if prob.Code != "validation_error" || len(prob.Errors) == 0 {
			t.Fatalf("expected validation_error with RFC 9457 errors[], got %+v", prob)
		}
		restErr := prob.Errors[0]
		if restErr.Code != "duplicate_element_id" || !strings.HasPrefix(restErr.Pointer, "/elements/") {
			t.Fatalf("unexpected REST error entry: %+v", restErr)
		}

		admitBothE2ETransports(t, env, pid)
		// Trigger an invalid structural ref (invalid_parameter_type) via HTTP MCP and stdio MCP.
		httpMsg := expectToolError(t, env.httpMCP, "ui_upsert_screen", map[string]any{
			"projectId": pid, "id": "scr-parity-bad", "name": "ParityBad", "route": "/parity-bad",
			"inputs": []any{map[string]any{"id": "in-bad", "name": "BadParam", "dataType": "text"}},
		})
		stdioMsg := expectToolError(t, env.stdioMCP, "ui_upsert_screen", map[string]any{
			"projectId": pid, "id": "scr-parity-bad", "name": "ParityBad", "route": "/parity-bad",
			"inputs": []any{map[string]any{"id": "in-bad", "name": "BadParam", "dataType": "text"}},
		})
		if !strings.Contains(httpMsg, "invalid_parameter_type") || !strings.Contains(stdioMsg, "invalid_parameter_type") {
			t.Fatalf("expected matching invalid_parameter_type on HTTP/stdio MCP:\n  http=%s\n  stdio=%s", httpMsg, stdioMsg)
		}

		// Trigger the exact same invalid_parameter_type via REST PUT and compare code + pointer.
		_, _, rawGet2 := doJSON(t, env.httpClient, http.MethodGet, env.baseURL+"/api/v1/projects/"+pid, "", nil)
		var proj2 map[string]any
		if err := json.Unmarshal(rawGet2, &proj2); err != nil {
			t.Fatal(err)
		}
		if int64(proj2["version"].(float64)) != baseVer {
			t.Fatalf("rejected writes bumped version: %d -> %v", baseVer, proj2["version"])
		}
		badScreen := map[string]any{
			"id": "scr-parity-bad", "kind": "screen", "name": "ParityBad", "route": "/parity-bad",
			"inputs": []any{map[string]any{"id": "in-bad", "name": "BadParam", "dataType": "text"}},
		}
		elems2, _ := proj2["elements"].([]any)
		proj2["elements"] = append(slices.Clone(elems2), badScreen)
		putCode2, _, putBody2 := doPutWithIfMatch(t, env.httpClient, env.baseURL+"/api/v1/projects/"+pid, env.baseURL, baseETag, proj2)
		if putCode2 != 422 {
			t.Fatalf("expected 422 for invalid_parameter_type via REST PUT, got %d %s", putCode2, putBody2)
		}
		if !strings.Contains(string(putBody2), "invalid_parameter_type") {
			t.Fatalf("REST problem details missing invalid_parameter_type: %s", putBody2)
		}
		var afterProj map[string]any
		_, _, rawAfter := doJSON(t, env.httpClient, http.MethodGet, env.baseURL+"/api/v1/projects/"+pid, "", nil)
		_ = json.Unmarshal(rawAfter, &afterProj)
		if int64(afterProj["version"].(float64)) != baseVer {
			t.Fatalf("rejected REST PUT bumped version: %d -> %v", baseVer, afterProj["version"])
		}
	})

	// LC-04: ERD entityDiagram layout mutation & partial-update preservation across HTTP/stdio.
	t.Run("LC-04_EntityDiagramRoundTrip", func(t *testing.T) {
		mustCallTool(t, env.httpMCP, "data_upsert_entity_diagram", map[string]any{
			"projectId": pid, "id": "diag-main", "name": "Inventory ERD",
			"positions": map[string]any{
				"ent-item":     map[string]any{"x": 120, "y": 80},
				"ent-movement": map[string]any{"x": 420, "y": 80},
			},
			"relationshipRoutes": map[string]any{
				"rel-item-mov": map[string]any{"axis": "x", "offset": 24},
			},
		})
		// Partial rename via stdio must preserve positions and relationshipRoutes.
		admitCurrentE2EProject(t, env, env.stdioMCP, pid)
		mustCallTool(t, env.stdioMCP, "data_upsert_entity_diagram", map[string]any{
			"projectId": pid, "id": "diag-main", "name": "Inventory Schema ERD",
		})
		got := mustCallTool(t, env.httpMCP, "project_get_element", map[string]any{
			"projectId": pid, "elementId": "diag-main",
		})
		if got["name"] != "Inventory Schema ERD" {
			t.Fatalf("expected renamed diagram, got %+v", got)
		}
		positions, _ := got["positions"].(map[string]any)
		routes, _ := got["relationshipRoutes"].(map[string]any)
		if len(positions) != 2 || len(routes) != 1 {
			t.Fatalf("partial diagram update lost layout/routes: positions=%+v routes=%+v", positions, routes)
		}
	})

	// LC-09: Standalone SQL query mutation & partial-update preservation across HTTP/stdio.
	t.Run("LC-09_SqlQueryRoundTrip", func(t *testing.T) {
		admitCurrentE2EProject(t, env, env.httpMCP, pid)
		mustCallTool(t, env.httpMCP, "data_upsert_sql_query", map[string]any{
			"projectId": pid, "id": "sql-low-stock", "name": "LowStockItems",
			"sql": "SELECT sku, qty FROM items WHERE qty < 10", "schema": "public", "readOnly": true,
		})
		admitCurrentE2EProject(t, env, env.stdioMCP, pid)
		mustCallTool(t, env.stdioMCP, "data_upsert_sql_query", map[string]any{
			"projectId": pid, "id": "sql-low-stock", "name": "LowStockReport",
		})
		got := mustCallTool(t, env.httpMCP, "project_get_element", map[string]any{
			"projectId": pid, "elementId": "sql-low-stock",
		})
		if got["name"] != "LowStockReport" || got["sql"] != "SELECT sku, qty FROM items WHERE qty < 10" || got["schema"] != "public" || got["readOnly"] != true {
			t.Fatalf("partial SQL query update lost fields: %+v", got)
		}
	})

	// LC-29: Discoverable responsive viewport schema in workspace://catalogs/widgets on both transports.
	t.Run("LC-29_ResponsiveViewportSchemaDiscovery", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			s    func() []studio.CatalogEntry
		}{
			{"http", func() []studio.CatalogEntry {
				return readResourceJSON[[]studio.CatalogEntry](t, env.httpMCP, "workspace://catalogs/widgets")
			}},
			{"stdio", func() []studio.CatalogEntry {
				return readResourceJSON[[]studio.CatalogEntry](t, env.stdioMCP, "workspace://catalogs/widgets")
			}},
		} {
			widgets := tc.s()
			if len(widgets) == 0 || widgets[0].ResponsiveSchema == nil {
				t.Fatalf("%s widget catalog missing responsiveSchema", tc.name)
			}
			rs := widgets[0].ResponsiveSchema
			if !slices.Equal(rs.Viewports, []string{"desktop", "tablet", "mobile"}) {
				t.Fatalf("%s unexpected viewports: %+v", tc.name, rs.Viewports)
			}
			if rs.Variants["tablet"] != "tablet:" || rs.Variants["mobile"] != "mobile:" || len(rs.StyleKeys) == 0 {
				t.Fatalf("%s incomplete responsive variants/styleKeys: %+v", tc.name, rs)
			}
		}
	})

	// LC-35: Reusable UI component definition mutation & negative validation across HTTP/stdio.
	t.Run("LC-35_UIComponentRoundTrip", func(t *testing.T) {
		admitCurrentE2EProject(t, env, env.httpMCP, pid)
		mustCallTool(t, env.httpMCP, "ui_upsert_component", map[string]any{
			"projectId": pid, "id": "cmp-status-pill", "name": "StatusPill",
			"widget": "text", "shadcn": "badge",
			"props":   map[string]any{"text": `"Active"`},
			"classes": "rounded-full px-2 py-0.5 text-xs bg-primary text-primary-foreground",
		})
		admitCurrentE2EProject(t, env, env.stdioMCP, pid)
		mustCallTool(t, env.stdioMCP, "ui_upsert_component", map[string]any{
			"projectId": pid, "id": "cmp-status-pill", "name": "StockStatusPill",
		})
		got := mustCallTool(t, env.httpMCP, "project_get_element", map[string]any{
			"projectId": pid, "elementId": "cmp-status-pill",
		})
		if got["name"] != "StockStatusPill" || got["widget"] != "text" || got["shadcn"] != "badge" {
			t.Fatalf("partial UI component update lost fields: %+v", got)
		}
		expectToolError(t, env.stdioMCP, "ui_upsert_component", map[string]any{
			"projectId": pid, "id": "cmp-bad-color", "name": "BadColor",
			"widget": "container", "classes": "bg-[#ff0000]",
		})
	})

	// LC-38: Expression catalog discovery on both HTTP and stdio transports.
	t.Run("LC-38_ExpressionCatalogDiscovery", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			cat  studio.ExpressionCatalogData
		}{
			{"http", readResourceJSON[studio.ExpressionCatalogData](t, env.httpMCP, "workspace://catalogs/expressions")},
			{"stdio", readResourceJSON[studio.ExpressionCatalogData](t, env.stdioMCP, "workspace://catalogs/expressions")},
		} {
			if len(tc.cat.Groups) != 5 || len(tc.cat.Operators) != 13 {
				t.Fatalf("%s expression catalog mismatch: groups=%d operators=%d", tc.name, len(tc.cat.Groups), len(tc.cat.Operators))
			}
		}
	})
}
