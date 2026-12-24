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
