package workspace_e2e_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Read via Studio's reload endpoint, independently of either MCP session.
func TestStudioWidgetAndActionRoundTripE2E(t *testing.T) {
	env := startParityEnv(t)
	pid := seedInventoryProject(t, env)
	reload := func(t *testing.T) map[string]any {
		t.Helper()
		code, _, body := doJSON(t, env.httpClient, http.MethodGet, env.baseURL+"/api/v1/projects/"+pid, "", nil)
		if code != http.StatusOK {
			t.Fatalf("Studio reload: %d", code)
		}
		var project map[string]any
		if err := json.Unmarshal(body, &project); err != nil {
			t.Fatal(err)
		}
		return project
	}
	// A non-storable reference used to pass mutation validation and break Studio on open.
	t.Run("InvalidReferenceStudio", func(t *testing.T) {
		project := reload(t)
		inventoryElement(t, project, "am-item")["dataType"] = "entityRef"
		code, _, body := doPutWithIfMatch(t, env.httpClient, env.baseURL+"/api/v1/projects/"+pid, env.baseURL, fmt.Sprintf(`"v%.0f"`, project["version"]), project)
		if code != http.StatusUnprocessableEntity || !strings.Contains(string(body), "invalid_entity_reference_type") {
			t.Fatalf("invalid reference: %d %s", code, body)
		}
		if reload(t)["version"] != project["version"] {
			t.Fatal("rejected Studio save changed revision")
		}
	})
	for _, tc := range []struct {
		name   string
		client *mcp.ClientSession
	}{{"HTTP", env.httpMCP}, {"stdio", env.stdioMCP}} {
		t.Run(tc.name, func(t *testing.T) {
			admitCurrentE2EProject(t, env, tc.client, pid)
			before := reload(t)
			msg := expectToolError(t, tc.client, "data_upsert_entity", map[string]any{
				"projectId": pid, "name": "BadReference", "attributes": []any{map[string]any{"id": "bad-ref", "name": "itemId", "dataType": "entityRef", "refEntityId": "ent-item"}},
			})
			if !strings.Contains(msg, "invalid_entity_reference_type") || !reflect.DeepEqual(reload(t), before) {
				t.Fatalf("expected reference rejection with no changes, got %s", msg)
			}
			// Insert a second bound button, move it into the form, and remove it.
			// Check through the Studio endpoint after each mutation.
			widgetID := "w-second-" + tc.name
			mutate := func(action string, fields map[string]any) {
				t.Helper()
				fields["projectId"], fields["containerId"], fields["action"] = pid, "scr-items", action
				mustCallTool(t, tc.client, "ui_mutate_widget_tree", fields)
			}
			mutate("insert", map[string]any{"widget": map[string]any{
				"id": widgetID, "type": "button", "name": "SecondSave",
				"props": map[string]any{"label": `"Save another"`, "onClick": "act-save-click"},
			}})
			inserted := inventoryElement(t, reload(t), widgetID)
			if inserted["props"].(map[string]any)["onClick"] != "act-save-click" {
				t.Fatal("button lost action binding")
			}
			mutate("move", map[string]any{"widgetId": widgetID, "targetParentId": "w-form", "index": 0})
			form := inventoryElement(t, reload(t), "w-form")
			if !reflect.DeepEqual(form["children"].([]any)[0], inserted) {
				t.Fatal("move changed button or ignored target index")
			}
			mutate("delete", map[string]any{"widgetId": widgetID})
			restored := reload(t)
			if !reflect.DeepEqual(restored["elements"], before["elements"]) {
				t.Fatal("insert/move/delete changed existing elements")
			}
			before = restored
			screen := inventoryElement(t, before, "scr-items")
			action := inventoryElement(t, before, "act-save-click")
			button := inventoryElement(t, screen, "w-save")["props"].(map[string]any)
			notify := inventoryElement(t, action, "n-msg")["props"].(map[string]any)
			if button["onClick"] != "act-save-click" || notify["severity"] != "info" || len(action["edges"].([]any)) != 2 {
				t.Fatal("incomplete inventory fixture")
			}
			button["label"] = `"Save via ` + tc.name + `"`
			notify["message"] = `"Saved via ` + tc.name + `"`
			mustCallTool(t, tc.client, "ui_mutate_widget_tree", map[string]any{
				"projectId": pid, "containerId": "scr-items", "action": "update", "widgetId": "w-save",
				"patch": map[string]any{"props": map[string]any{"label": button["label"]}},
			})
			mustCallTool(t, tc.client, "logic_mutate_flow", map[string]any{
				"projectId": pid, "flowId": "act-save-click", "action": "patch_node", "nodeId": "n-msg",
				"props": map[string]any{"message": notify["message"]},
			})
			after := reload(t)
			if after["version"] != before["version"].(float64)+2 {
				t.Fatalf("unexpected revision %v -> %v", before["version"], after["version"])
			}
			for id, want := range map[string]map[string]any{"scr-items": screen, "act-save-click": action} {
				if got := inventoryElement(t, after, id); !reflect.DeepEqual(got, want) {
					t.Errorf("%s changed beyond requested patch: got %v, want %v", id, got, want)
				}
			}
		})
	}
}

func inventoryElement(t *testing.T, tree any, id string) map[string]any {
	t.Helper()
	var found map[string]any
	var visit func(any)
	visit = func(v any) {
		switch x := v.(type) {
		case map[string]any:
			if x["id"] == id {
				if found != nil {
					t.Fatalf("duplicate inventory id %s", id)
				}
				found = x
			}
			for _, child := range x {
				visit(child)
			}
		case []any:
			for _, child := range x {
				visit(child)
			}
		}
	}
	visit(tree)
	if found == nil {
		t.Fatalf("missing inventory id %s", id)
	}
	return found
}

// Verify missing/empty identifier refEntityId surfaces missing_entity_ref and blocks publish before codegen on both transports.
func TestIdentifierRefValidationParityAndPublishBlockE2E(t *testing.T) {
	env := startParityEnv(t)
	pid := seedInventoryProject(t, env)
	reload := func() map[string]any {
		t.Helper()
		code, _, body := doJSON(t, env.httpClient, http.MethodGet, env.baseURL+"/api/v1/projects/"+pid, "", nil)
		if code != http.StatusOK {
			t.Fatalf("reload failed: %d %s", code, body)
		}
		var project map[string]any
		if err := json.Unmarshal(body, &project); err != nil {
			t.Fatal(err)
		}
		return project
	}
	checkBlocked := func(label string, client *mcp.ClientSession) {
		t.Helper()
		admitCurrentE2EProject(t, env, client, pid)
		out := mustCallTool(t, client, "project_verify_publish", map[string]any{"projectId": pid})
		if out["verificationStatus"] != "blocked_by_validation" {
			t.Fatalf("%s: expected blocked_by_validation, got %v", label, out["verificationStatus"])
		}
		if out["publishReady"] != false || out["verified"] != false {
			t.Fatalf("%s: expected publishReady=false verified=false, got %v", label, out)
		}
		rawDiags, _ := json.Marshal(out["diagnostics"])
		if !strings.Contains(string(rawDiags), "missing_entity_ref") || !strings.Contains(string(rawDiags), "/refEntityId") {
			t.Fatalf("%s: expected missing_entity_ref pointer in diagnostics, got %s", label, rawDiags)
		}
		checks, _ := out["checks"].([]any)
		var valStatus, codegenStatus string
		for _, c := range checks {
			cm, _ := c.(map[string]any)
			switch cm["name"] {
			case "validation":
				valStatus, _ = cm["status"].(string)
			case "codegen":
				codegenStatus, _ = cm["status"].(string)
			}
		}
		if valStatus != "failed" || codegenStatus != "skipped" {
			t.Fatalf("%s: expected validation=failed codegen=skipped, got checks=%v", label, checks)
		}
	}

	// Case 1: missing refEntityId on StockMovement.itemId
	proj := reload()
	delete(inventoryElement(t, proj, "am-item"), "refEntityId")
	code, _, body := doPutWithIfMatch(t, env.httpClient, env.baseURL+"/api/v1/projects/"+pid, env.baseURL, fmt.Sprintf(`"v%.0f"`, proj["version"]), proj)
	if code != http.StatusOK {
		t.Fatalf("draft PUT with missing refEntityId should succeed, got %d %s", code, body)
	}
	checkBlocked("HTTP missing", env.httpMCP)
	checkBlocked("stdio missing", env.stdioMCP)

	// Case 2: empty refEntityId on StockMovement.itemId
	proj = reload()
	inventoryElement(t, proj, "am-item")["refEntityId"] = ""
	code, _, body = doPutWithIfMatch(t, env.httpClient, env.baseURL+"/api/v1/projects/"+pid, env.baseURL, fmt.Sprintf(`"v%.0f"`, proj["version"]), proj)
	if code != http.StatusOK {
		t.Fatalf("draft PUT with empty refEntityId should succeed, got %d %s", code, body)
	}
	checkBlocked("HTTP empty", env.httpMCP)
	checkBlocked("stdio empty", env.stdioMCP)

	// Case 3: restore valid refEntityId -> validation passes (not blocked_by_validation)
	proj = reload()
	inventoryElement(t, proj, "am-item")["refEntityId"] = "ent-item"
	code, _, body = doPutWithIfMatch(t, env.httpClient, env.baseURL+"/api/v1/projects/"+pid, env.baseURL, fmt.Sprintf(`"v%.0f"`, proj["version"]), proj)
	if code != http.StatusOK {
		t.Fatalf("restore PUT failed: %d %s", code, body)
	}
	for label, client := range map[string]*mcp.ClientSession{"HTTP valid": env.httpMCP, "stdio valid": env.stdioMCP} {
		admitCurrentE2EProject(t, env, client, pid)
		out := mustCallTool(t, client, "project_verify_publish", map[string]any{"projectId": pid})
		if out["verificationStatus"] == "blocked_by_validation" {
			t.Fatalf("%s: valid target should not be blocked_by_validation: %v", label, out)
		}
	}

	// Case 4: padded refEntityId (" ent-item ") must be rejected with dangling_entity_ref without bumping revision
	before := reload()
	padded := reload()
	inventoryElement(t, padded, "am-item")["refEntityId"] = " ent-item "
	code, _, body = doPutWithIfMatch(t, env.httpClient, env.baseURL+"/api/v1/projects/"+pid, env.baseURL, fmt.Sprintf(`"v%.0f"`, padded["version"]), padded)
	if code != http.StatusUnprocessableEntity || !strings.Contains(string(body), "dangling_entity_ref") {
		t.Fatalf("Studio PUT padded refEntityId: expected 422 dangling_entity_ref, got %d %s", code, body)
	}
	if reload()["version"] != before["version"] {
		t.Fatal("rejected Studio PUT with padded refEntityId changed revision")
	}
	for label, client := range map[string]*mcp.ClientSession{"HTTP padded": env.httpMCP, "stdio padded": env.stdioMCP} {
		msg := expectToolError(t, client, "data_upsert_entity", map[string]any{
			"projectId": pid, "id": "ent-movement", "name": "StockMovement",
			"attributes": []any{
				map[string]any{"id": "am-id", "name": "id", "dataType": "integer", "primaryKey": true},
				map[string]any{"id": "am-item", "name": "itemId", "dataType": "identifier", "refEntityId": " ent-item "},
				map[string]any{"id": "am-delta", "name": "delta", "dataType": "integer"},
			},
		})
		if !strings.Contains(msg, "dangling_entity_ref") {
			t.Fatalf("%s: expected dangling_entity_ref, got %s", label, msg)
		}
		if reload()["version"] != before["version"] {
			t.Fatalf("%s: rejected padded refEntityId changed revision", label)
		}
	}
}
