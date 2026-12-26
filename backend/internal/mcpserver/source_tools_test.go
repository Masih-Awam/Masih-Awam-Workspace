package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
)

func TestMCPSourceToolsAndLowCodeDenial(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	projStore, err := store.NewFileProjectStore(dir)
	if err != nil {
		t.Fatalf("NewFileProjectStore: %v", err)
	}
	bus := studio.NewEventBus()
	defer bus.Close()
	srcSvc := sourcefiles.NewService(dir, bus)

	session := connectTestSession(t, Dependencies{
		Projects:    projStore,
		Events:      bus,
		ProjectsDir: dir,
		SourceFiles: srcSvc,
		Version:     "test",
	})

	// 1. Create a Low-Code project and verify source_apply_changeset is denied
	if _, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "project_create",
		Arguments: map[string]any{
			"id":      "lc-proj",
			"name":    "LC Proj",
			"kind":    "frontend",
			"stackId": "react",
		},
	}); err != nil {
		t.Fatalf("create lc-proj: %v", err)
	}

	lcRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "source_apply_changeset",
		Arguments: map[string]any{
			"projectId":        "lc-proj",
			"expectedRevision": 1,
			"message":          "should fail",
			"ops":              []map[string]any{{"op": "upsert", "path": "hack.txt", "content": "x"}},
		},
	})
	if err == nil && !lcRes.IsError {
		t.Fatal("expected Low-Code source write to be denied")
	}

	// 2. Create a High-Code project
	if _, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "project_create",
		Arguments: map[string]any{
			"id":            "hc-proj",
			"name":          "HC Proj",
			"kind":          "general",
			"stackId":       "blank",
			"authoringMode": "highcode",
		},
	}); err != nil {
		t.Fatalf("create hc-proj: %v", err)
	}

	// 3. List & read initial README.md
	listRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "source_list",
		Arguments: map[string]any{"projectId": "hc-proj"},
	})
	if err != nil || listRes.IsError {
		t.Fatalf("source_list failed: err=%v res=%+v", err, listRes)
	}

	// 4. Apply changeset at rev 1
	csRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "source_apply_changeset",
		Arguments: map[string]any{
			"projectId":        "hc-proj",
			"expectedRevision": 1,
			"message":          "MCP add app.go",
			"ops":              []map[string]any{{"op": "upsert", "path": "app.go", "content": "package main\n"}},
		},
	})
	if err != nil || csRes.IsError {
		if len(csRes.Content) > 0 {
			if tc, ok := csRes.Content[0].(*mcp.TextContent); ok {
				t.Fatalf("source_apply_changeset failed: %s", tc.Text)
			}
		}
		t.Fatalf("source_apply_changeset failed: err=%v content=%+v", err, csRes.Content)
	}

	// 5. Stale OCC revision 1 fails
	staleRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "source_apply_changeset",
		Arguments: map[string]any{
			"projectId":        "hc-proj",
			"expectedRevision": 1,
			"message":          "stale",
			"ops":              []map[string]any{{"op": "upsert", "path": "app.go", "content": "stale"}},
		},
	})
	if err == nil && !staleRes.IsError {
		t.Fatal("expected stale OCC revision to fail")
	}

	// 6. Search and history
	searchRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "source_search",
		Arguments: map[string]any{"projectId": "hc-proj", "query": "package main"},
	})
	if err != nil || searchRes.IsError {
		t.Fatalf("source_search failed: %v", err)
	}

	histRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "source_history",
		Arguments: map[string]any{"projectId": "hc-proj"},
	})
	if err != nil || histRes.IsError {
		t.Fatalf("source_history failed: %v", err)
	}

	// 7. Revert to revision 1 at expectedRevision 2
	revRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "source_revert",
		Arguments: map[string]any{
			"projectId":        "hc-proj",
			"targetRevision":   1,
			"expectedRevision": 2,
		},
	})
	if err != nil || revRes.IsError {
		t.Fatalf("source_revert failed: err=%v res=%+v", err, revRes)
	}

	// 8. Path traversal rejected
	badRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "source_read",
		Arguments: map[string]any{"projectId": "hc-proj", "path": "../model.yaml"},
	})
	if err == nil && !badRes.IsError {
		t.Fatal("expected path traversal to be rejected")
	}
	_ = strings.TrimSpace
}

func TestMCPSourceScopeAuthorization(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	projStore, err := store.NewFileProjectStore(dir)
	if err != nil {
		t.Fatalf("NewFileProjectStore: %v", err)
	}
	bus := studio.NewEventBus()
	defer bus.Close()
	srcSvc := sourcefiles.NewService(dir, bus)

	session := connectTestSession(t, Dependencies{
		Projects:    projStore,
		Events:      bus,
		ProjectsDir: dir,
		SourceFiles: srcSvc,
		Version:     "test",
	})

	for _, id := range []string{"hc-1", "hc-2"} {
		if _, err := session.CallTool(ctx, &mcp.CallToolParams{
			Name: "project_create",
			Arguments: map[string]any{
				"id":            id,
				"name":          id,
				"kind":          "general",
				"stackId":       "blank",
				"authoringMode": "highcode",
			},
		}); err != nil {
			t.Fatalf("create %s: %v", id, err)
		}
	}

	// Restricted scope allowing only hc-1 via HTTP handler context
	handler := NewStreamableHTTPHandler(Dependencies{
		Projects:    projStore,
		Events:      bus,
		ProjectsDir: dir,
		SourceFiles: srcSvc,
		Version:     "test",
	})
	callScoped := func(tool string, args map[string]any) bool {
		body, _ := json.Marshal(map[string]any{
			"jsonrpc": "2.0",
			"id":      1,
			"method":  "tools/call",
			"params":  map[string]any{"name": tool, "arguments": args},
		})
		req := httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		req = req.WithContext(WithAuthScope(req.Context(), AuthScope{
			AllowedProjects: []string{"hc-1"},
			Restricted:      true,
		}))
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		var parsed map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &parsed); err != nil {
			return false
		}
		if _, hasErr := parsed["error"]; hasErr {
			return false
		}
		if res, ok := parsed["result"].(map[string]any); ok {
			if isErr, _ := res["isError"].(bool); isErr {
				return false
			}
		}
		return rec.Code == http.StatusOK
	}

	if !callScoped("source_list", map[string]any{"projectId": "hc-1"}) {
		t.Fatal("expected hc-1 allowed under scoped grant")
	}
	for _, tool := range []struct {
		name string
		args map[string]any
	}{
		{"source_list", map[string]any{"projectId": "hc-2"}},
		{"source_read", map[string]any{"projectId": "hc-2", "path": "README.md"}},
		{"source_search", map[string]any{"projectId": "hc-2", "query": "High"}},
		{"source_apply_changeset", map[string]any{"projectId": "hc-2", "expectedRevision": 1, "message": "x", "ops": []map[string]any{{"op": "upsert", "path": "a.txt", "content": "1"}}}},
		{"source_history", map[string]any{"projectId": "hc-2"}},
		{"source_revert", map[string]any{"projectId": "hc-2", "targetRevision": 1, "expectedRevision": 1}},
		{"project_get_outline", map[string]any{"projectId": "hc-2"}},
		{"project_update_settings", map[string]any{"projectId": "hc-2", "name": "Hijacked"}},
		{"project_delete", map[string]any{"projectId": "hc-2", "confirm": true}},
		{"project_create", map[string]any{"id": "hc-3", "name": "hc-3", "kind": "general", "stackId": "blank", "authoringMode": "highcode"}},
	} {
		if callScoped(tool.name, tool.args) {
			t.Fatalf("expected %s on hc-2/hc-3 to be denied under scoped grant", tool.name)
		}
	}

	// MCP project_create under User A stamps OwnerID == "user-a", and User B is denied
	callAs := func(userID, tool string, args map[string]any) bool {
		body, _ := json.Marshal(map[string]any{
			"jsonrpc": "2.0",
			"id":      1,
			"method":  "tools/call",
			"params":  map[string]any{"name": tool, "arguments": args},
		})
		req := httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		req = req.WithContext(WithAuthScope(req.Context(), AuthScope{UserID: userID}))
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		var parsed map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &parsed); err != nil {
			return false
		}
		if _, hasErr := parsed["error"]; hasErr {
			return false
		}
		if res, ok := parsed["result"].(map[string]any); ok {
			if isErr, _ := res["isError"].(bool); isErr {
				return false
			}
		}
		return rec.Code == http.StatusOK
	}

	if !callAs("user-a", "project_create", map[string]any{
		"id":            "hc-owned",
		"name":          "Owned",
		"kind":          "general",
		"stackId":       "blank",
		"authoringMode": "highcode",
	}) {
		t.Fatal("expected user-a project_create to succeed")
	}
	ownedProj, err := projStore.ProjectByID(ctx, "hc-owned")
	if err != nil || ownedProj.OwnerID != "user-a" {
		t.Fatalf("expected OwnerID=user-a, got %q (err=%v)", ownedProj.OwnerID, err)
	}
	if callAs("user-b", "project_get_outline", map[string]any{"projectId": "hc-owned"}) {
		t.Fatal("expected user-b to be denied project_get_outline on hc-owned")
	}
}
