package workspace_e2e_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"go.yaml.in/yaml/v3"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/config"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/governance"
	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/oidc"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
)

type parityEnv struct {
	baseURL     string
	docURL      string
	projectsDir string
	binPath     string
	httpClient  *http.Client
	httpMCP     *mcp.ClientSession
	stdioMCP    *mcp.ClientSession
	watcher     *store.ProjectWatcher
}

func startParityEnv(t *testing.T) *parityEnv {
	return startParityEnvWithSandbox(t, nil)
}

func startParityEnvWithSandbox(t *testing.T, sandbox httpapi.Sandbox) *parityEnv {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	tmp := t.TempDir()
	projectsDir := filepath.Join(tmp, "projects")
	if err := os.MkdirAll(projectsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	binPath := buildMawamBinary(t)

	db, err := store.Open("sqlite", filepath.Join(tmp, "workspace.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	if err := store.Migrate(db); err != nil {
		t.Fatal(err)
	}
	repo := store.NewRepo(db)
	const adminPass = "E2EAdminPassw0rd!"
	if _, _, err := store.SeedAdmin(ctx, repo, config.DefaultAdminEmail, adminPass); err != nil {
		t.Fatal(err)
	}
	keys, err := oidc.LoadKeys(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}

	fileProjects, err := store.NewFileProjectStore(projectsDir)
	if err != nil {
		t.Fatal(err)
	}
	bus := studio.NewEventBus()
	watcher := store.NewProjectWatcher(projectsDir, bus, time.Hour)
	go watcher.Start(ctx)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	baseURL := "http://" + ln.Addr().String()

	docSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("Official React, Next.js & Studio E2E documentation."))
	}))
	t.Cleanup(docSrv.Close)

	svc := oidc.NewService(repo, keys, oidc.DefaultOptions(baseURL))
	app := httpapi.New(svc, httpapi.Options{
		Sandbox:      sandbox,
		Projects:     fileProjects,
		Events:       bus,
		Migrations:   repo,
		QueryHistory: repo,
		Governance:   governance.NewService(&governance.ResearchFetcher{AllowTestHost: true}),
		ProjectsDir:  projectsDir,
		LoginLimit:   100,
		TokenLimit:   100,
		ProjectLimit: 500,
	})
	go func() { _ = app.Listener(ln) }()
	t.Cleanup(func() { _ = app.ShutdownWithTimeout(2 * time.Second) })

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	httpClient := &http.Client{
		Jar:     jar,
		Timeout: 10 * time.Second,
		Transport: &mcpTaskTransport{
			base:   http.DefaultTransport,
			taskID: "e2e-parity-task",
		},
	}

	u, err := svc.Authenticate(ctx, config.DefaultAdminEmail, adminPass)
	if err != nil {
		t.Fatalf("authenticate: %v", err)
	}
	sessRaw, _, err := svc.CreateSession(ctx, u.ID)
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	baseParsed, _ := url.Parse(baseURL)
	jar.SetCookies(baseParsed, []*http.Cookie{{Name: "mawam_session", Value: sessRaw, Path: "/"}})

	// Connect Streamable HTTP MCP client using the authenticated session cookie.
	httpMCPClient := mcp.NewClient(&mcp.Implementation{Name: "studio-parity-http", Version: "1.0.0"}, nil)
	httpSession, err := httpMCPClient.Connect(ctx, &mcp.StreamableClientTransport{
		Endpoint:   baseURL + "/mcp",
		HTTPClient: httpClient,
	}, nil)
	if err != nil {
		t.Fatalf("connect HTTP MCP: %v", err)
	}
	t.Cleanup(func() { _ = httpSession.Close() })

	// Connect real standalone stdio MCP subprocess pointing at the same PROJECTS_DIR.
	stdioMCPClient := mcp.NewClient(&mcp.Implementation{Name: "studio-parity-stdio", Version: "1.0.0"}, nil)
	cmd := exec.Command(os.Args[0], "-test.run=^TestHelperStdioMCPProcess$")
	cmd.Env = append(os.Environ(), "MAWAM_TEST_STDIO_HELPER=1", "MAWAM_TEST_STDIO_PROJECTS_DIR="+projectsDir, "MAWAM_TEST_STDIO_USER_ID="+u.ID)
	cmd.Stderr = os.Stderr
	stdioSession, err := stdioMCPClient.Connect(ctx, &mcp.CommandTransport{Command: cmd}, nil)
	if err != nil {
		t.Fatalf("connect stdio mawam mcp: %v", err)
	}
	t.Cleanup(func() { _ = stdioSession.Close() })

	return &parityEnv{
		baseURL:     baseURL,
		docURL:      docSrv.URL + "/docs",
		projectsDir: projectsDir,
		binPath:     binPath,
		httpClient:  httpClient,
		httpMCP:     httpSession,
		stdioMCP:    stdioSession,
		watcher:     watcher,
	}
}

func mustCallTool(t *testing.T, s *mcp.ClientSession, name string, args map[string]any) map[string]any {
	t.Helper()
	res, err := s.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("CallTool(%s) transport error: %v", name, err)
	}
	if res.IsError {
		t.Fatalf("CallTool(%s) returned error: %s", name, mcpResText(res))
	}
	return decodeStructured(t, res)
}

func expectToolError(t *testing.T, s *mcp.ClientSession, name string, args map[string]any) string {
	t.Helper()
	res, err := s.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		return err.Error()
	}
	if !res.IsError {
		t.Fatalf("CallTool(%s) expected error, got success: %+v", name, res.StructuredContent)
	}
	return mcpResText(res)
}

func mcpResText(res *mcp.CallToolResult) string {
	var b strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			b.WriteString(tc.Text)
		}
	}
	return b.String()
}

func decodeStructured(t *testing.T, res *mcp.CallToolResult) map[string]any {
	t.Helper()
	raw, err := json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatalf("marshal StructuredContent: %v", err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("unmarshal StructuredContent: %v", err)
	}
	return out
}

func readResourceJSON[T any](t *testing.T, s *mcp.ClientSession, uri string) T {
	t.Helper()
	res, err := s.ReadResource(context.Background(), &mcp.ReadResourceParams{URI: uri})
	if err != nil {
		t.Fatalf("ReadResource(%s): %v", uri, err)
	}
	if len(res.Contents) == 0 {
		t.Fatalf("ReadResource(%s) empty contents", uri)
	}
	var out T
	if err := json.Unmarshal([]byte(res.Contents[0].Text), &out); err != nil {
		t.Fatalf("unmarshal resource %s: %v", uri, err)
	}
	return out
}

func versionOfOut(out map[string]any) int64 {
	if v, ok := out["version"].(float64); ok {
		return int64(v)
	}
	if p, ok := out["project"].(map[string]any); ok {
		if v, ok := p["version"].(float64); ok {
			return int64(v)
		}
	}
	return 0
}

func doPutWithIfMatch(t *testing.T, client *http.Client, url, origin, ifMatch string, payload any) (int, http.Header, []byte) {
	t.Helper()
	b, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequest(http.MethodPut, url, bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", origin)
	if ifMatch != "" {
		req.Header.Set("If-Match", ifMatch)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	var buf bytes.Buffer
	_, _ = buf.ReadFrom(resp.Body)
	return resp.StatusCode, resp.Header, buf.Bytes()
}

func seedInventoryProject(t *testing.T, env *parityEnv) string {
	t.Helper()
	const pid = "inventory-app"
	admitE2EProjectCreate(t, env, pid, "lowcode")
	mustCallTool(t, env.httpMCP, "project_create", map[string]any{
		"id": pid, "name": "Inventory", "kind": "fullstack", "stackId": "nextjs", "frameworkId": "nextjs",
	})
	mustCallTool(t, env.httpMCP, "project_manage_folders", map[string]any{
		"projectId": pid, "action": "create", "folderId": "fld-ui", "scope": "interface", "name": "InventoryUI",
	})
	mustCallTool(t, env.httpMCP, "data_upsert_structure", map[string]any{
		"projectId": pid, "id": "str-param", "name": "ItemFilter", "layer": "data",
		"attributes": []any{map[string]any{"id": "a-q", "name": "query", "dataType": "text"}},
	})
	mustCallTool(t, env.httpMCP, "data_upsert_entity", map[string]any{
		"projectId": pid, "id": "ent-item", "name": "Item",
		"attributes": []any{
			map[string]any{"id": "ai-id", "name": "id", "dataType": "integer", "primaryKey": true},
			map[string]any{"id": "ai-sku", "name": "sku", "dataType": "text"},
			map[string]any{"id": "ai-qty", "name": "qty", "dataType": "integer"},
		},
		"sampleRecords": []any{map[string]any{"id": 1, "sku": "SKU-001", "qty": 12}},
	})
	mustCallTool(t, env.httpMCP, "data_upsert_entity", map[string]any{
		"projectId": pid, "id": "ent-movement", "name": "StockMovement",
		"attributes": []any{
			map[string]any{"id": "am-id", "name": "id", "dataType": "integer", "primaryKey": true},
			map[string]any{"id": "am-item", "name": "itemId", "dataType": "identifier", "refEntityId": "ent-item"},
			map[string]any{"id": "am-delta", "name": "delta", "dataType": "integer"},
		},
		"sampleRecords": []any{map[string]any{"id": 2, "itemId": 1, "delta": 5}},
	})
	mustCallTool(t, env.httpMCP, "logic_upsert_flow", map[string]any{
		"projectId": pid, "id": "repo-count-items", "kind": "repositoryAction", "name": "CountItems",
		"nodes": []any{
			map[string]any{"id": "n-start", "type": "start", "name": "Start", "x": 100, "y": 100},
			map[string]any{"id": "n-agg", "type": "aggregate", "name": "AggregateItems", "x": 280, "y": 100, "props": map[string]any{"entityId": "ent-item"}},
			map[string]any{"id": "n-end", "type": "end", "name": "End", "x": 460, "y": 100},
		},
		"edges": []any{
			map[string]any{"id": "e-start-agg", "from": "n-start", "port": "out", "to": "n-agg"},
			map[string]any{"id": "e-agg-end", "from": "n-agg", "port": "out", "to": "n-end"},
		},
	})
	mustCallTool(t, env.httpMCP, "logic_upsert_flow", map[string]any{
		"projectId": pid, "id": "srv-save-item", "kind": "serverAction", "name": "SaveItem",
		"inputs": []any{map[string]any{"id": "in-filter", "name": "Filter", "dataType": "structure", "refStructureId": "str-param"}},
		"nodes": []any{
			map[string]any{"id": "n-start", "type": "start", "name": "Start"},
			map[string]any{"id": "n-repo", "type": "runRepositoryAction", "name": "LoadItems", "props": map[string]any{"actionId": "repo-count-items"}},
			map[string]any{"id": "n-if", "type": "if", "name": "HasItem", "props": map[string]any{"condition": "true"}},
			map[string]any{"id": "n-err", "type": "raiseException", "name": "NotFound", "props": map[string]any{"status": "404", "message": `"Item not found"`}},
			map[string]any{"id": "n-end", "type": "end", "name": "End"},
		},
		"edges": []any{
			map[string]any{"id": "e-start-repo", "from": "n-start", "port": "out", "to": "n-repo"},
			map[string]any{"id": "e-repo-if", "from": "n-repo", "port": "out", "to": "n-if"},
			map[string]any{"id": "e-if-true", "from": "n-if", "port": "true", "to": "n-end"},
			map[string]any{"id": "e-if-false", "from": "n-if", "port": "false", "to": "n-err"},
		},
	})
	for _, act := range []struct{ id, name string }{
		{"act-ready", "OnReady"},
		{"act-destroy", "OnDestroy"},
	} {
		mustCallTool(t, env.httpMCP, "logic_upsert_flow", map[string]any{
			"projectId": pid, "id": act.id, "kind": "clientAction", "name": act.name,
			"nodes": []any{
				map[string]any{"id": "n-start", "type": "start", "name": "Start", "x": 100, "y": 100},
				map[string]any{"id": "n-msg", "type": "feedbackMessage", "name": "Notify", "x": 280, "y": 100, "props": map[string]any{"message": `"OK"`, "severity": "info"}},
				map[string]any{"id": "n-end", "type": "end", "name": "End", "x": 460, "y": 100},
			},
			"edges": []any{
				map[string]any{"id": "e-1", "from": "n-start", "port": "out", "to": "n-msg"},
				map[string]any{"id": "e-2", "from": "n-msg", "port": "out", "to": "n-end"},
			},
		})
	}
	mustCallTool(t, env.httpMCP, "ui_upsert_block", map[string]any{
		"projectId": pid, "id": "blk-item-badge", "name": "ItemBadge",
		"inputs":   []any{map[string]any{"id": "in-b", "name": "BadgeIn", "dataType": "structure", "refStructureId": "str-param"}},
		"events":   []any{map[string]any{"id": "ev-sel", "name": "OnSelect"}},
		"handlers": map[string]any{"onReady": "act-ready", "onDestroy": "act-destroy"},
		"widgets":  []any{map[string]any{"id": "bw-label", "type": "text", "name": "BadgeLabel", "props": map[string]any{"text": `"In Stock"`}}},
	})
	mustCallTool(t, env.httpMCP, "ui_upsert_screen", map[string]any{
		"projectId": pid, "id": "scr-items", "name": "ItemList", "route": "/items", "access": "signedIn",
		"colorMode": "dark", "folderId": "fld-ui",
		"inputs":   []any{map[string]any{"id": "in-s", "name": "Filter", "dataType": "structure", "refStructureId": "str-param"}},
		"locals":   []any{map[string]any{"id": "loc-s", "name": "Draft", "dataType": "structure", "refStructureId": "str-param"}},
		"handlers": map[string]any{"onReady": "act-ready", "onDestroy": "act-destroy"},
		"style":    map[string]any{"padding": map[string]any{"desktop": "24px"}},
		"widgets": []any{
			map[string]any{"id": "w-list", "type": "list", "name": "ItemsList", "props": map[string]any{"source": "Items"}, "children": []any{
				map[string]any{"id": "w-badge-1", "type": "blockInstance", "name": "RowBadge", "props": map[string]any{"blockId": "blk-item-badge"}},
			}},
			map[string]any{"id": "w-form", "type": "form", "name": "ItemForm", "children": []any{}},
		},
	})
	mustCallTool(t, env.httpMCP, "logic_upsert_flow", map[string]any{
		"projectId": pid, "id": "act-save-click", "kind": "clientAction", "name": "OnSaveClick", "ownerId": "scr-items",
		"nodes": []any{
			map[string]any{"id": "n-start", "type": "start", "name": "Start", "x": 100, "y": 100},
			map[string]any{"id": "n-msg", "type": "feedbackMessage", "name": "Notify", "x": 280, "y": 100, "props": map[string]any{"message": `"Saved"`, "severity": "info"}},
			map[string]any{"id": "n-end", "type": "end", "name": "End", "x": 460, "y": 100},
		},
		"edges": []any{
			map[string]any{"id": "e-1", "from": "n-start", "port": "out", "to": "n-msg"},
			map[string]any{"id": "e-2", "from": "n-msg", "port": "out", "to": "n-end"},
		},
	})
	mustCallTool(t, env.httpMCP, "ui_mutate_widget_tree", map[string]any{
		"projectId": pid, "containerId": "scr-items", "action": "insert", "parentId": "w-form",
		"widget": map[string]any{"id": "w-save", "type": "button", "name": "SaveBtn", "props": map[string]any{"label": `"Save"`, "onClick": "act-save-click"}},
	})
	res := mustCallTool(t, env.httpMCP, "ui_upsert_screen", map[string]any{
		"projectId": pid, "id": "scr-item-detail", "name": "ItemDetail", "route": "/items/detail", "access": "signedIn",
		"widgets": []any{
			map[string]any{"id": "w-badge-2", "type": "blockInstance", "name": "DetailBadge", "props": map[string]any{"blockId": "blk-item-badge"}},
		},
	})
	rev := fmt.Sprintf("%.0f", res["version"].(float64))
	admitE2EProjectRev(t, env.stdioMCP, "e2e-stdio-task", env.docURL, pid, "lowcode", rev)
	return pid
}

func TestStudioMCPInventoryParityE2E(t *testing.T) {
	env := startParityEnv(t)
	pid := seedInventoryProject(t, env)

	// LC-B07 & LC-B08: Discover aggregate schema and widget primitives via MCP resources.
	t.Run("LC-B07_B08_CatalogDiscovery", func(t *testing.T) {
		nodes := readResourceJSON[[]studio.FlowNodeDef](t, env.stdioMCP, "workspace://catalogs/flow-nodes")
		foundAgg := false
		for _, n := range nodes {
			if n.ID == "aggregate" && len(n.PropertySchema) > 0 {
				foundAgg = true
			}
		}
		if !foundAgg {
			t.Fatal("aggregate node with propertySchema not found in workspace://catalogs/flow-nodes")
		}
		widgets := readResourceJSON[[]studio.CatalogEntry](t, env.stdioMCP, "workspace://catalogs/widgets")
		want := map[string]bool{"form": false, "list": false, "if": false, "blockInstance": false}
		for _, w := range widgets {
			if w.Kind == "primitive" {
				if _, ok := want[w.ID]; ok {
					want[w.ID] = true
				}
			}
		}
		for id, ok := range want {
			if !ok {
				t.Fatalf("widget primitive %q missing from workspace://catalogs/widgets", id)
			}
		}
	})

	// LC-B01: Rename signedIn screen via HTTP MCP and stdio MCP -> only name & version change.
	t.Run("LC-B01_PartialScreenRename", func(t *testing.T) {
		before := mustCallTool(t, env.httpMCP, "project_get_element", map[string]any{"projectId": pid, "elementId": "scr-items"})
		mustCallTool(t, env.httpMCP, "ui_upsert_screen", map[string]any{"projectId": pid, "id": "scr-items", "name": "ItemCatalog"})
		admitCurrentE2EProject(t, env, env.stdioMCP, pid)
		mustCallTool(t, env.stdioMCP, "ui_upsert_screen", map[string]any{"projectId": pid, "id": "scr-items", "name": "ItemList"})
		after := mustCallTool(t, env.stdioMCP, "project_get_element", map[string]any{"projectId": pid, "elementId": "scr-items"})
		if after["name"] != "ItemList" || after["access"] != "signedIn" || after["route"] != "/items" || after["folderId"] != "fld-ui" {
			t.Fatalf("screen fields lost during rename: before=%+v after=%+v", before, after)
		}
		for _, key := range []string{"inputs", "locals", "handlers", "style", "widgets"} {
			bJSON, _ := json.Marshal(before[key])
			aJSON, _ := json.Marshal(after[key])
			if string(bJSON) != string(aJSON) {
				t.Fatalf("field %q changed on rename:\n  before=%s\n  after=%s", key, bJSON, aJSON)
			}
		}
	})

	// LC-B02: Rename reusable block mounted on 2 screens and explicitly clear 1 handler via "".
	t.Run("LC-B02_BlockRenameAndSingleHandlerClear", func(t *testing.T) {
		admitCurrentE2EProject(t, env, env.stdioMCP, pid)
		mustCallTool(t, env.stdioMCP, "ui_upsert_block", map[string]any{"projectId": pid, "id": "blk-item-badge", "name": "ItemStatusBadge"})
		admitCurrentE2EProject(t, env, env.httpMCP, pid)
		mustCallTool(t, env.httpMCP, "ui_upsert_block", map[string]any{
			"projectId": pid, "id": "blk-item-badge", "handlers": map[string]any{"onDestroy": ""},
		})
		blk := mustCallTool(t, env.stdioMCP, "project_get_element", map[string]any{"projectId": pid, "elementId": "blk-item-badge"})
		if blk["name"] != "ItemStatusBadge" {
			t.Fatalf("expected renamed block, got %v", blk["name"])
		}
		handlers, _ := blk["handlers"].(map[string]any)
		if len(handlers) != 1 || handlers["onReady"] != "act-ready" {
			t.Fatalf("expected only onDestroy removed, got %+v", handlers)
		}
		// Both screen blockInstance mounts still reference valid blk-item-badge.
		for _, sid := range []string{"scr-items", "scr-item-detail"} {
			s := mustCallTool(t, env.httpMCP, "project_get_element", map[string]any{"projectId": pid, "elementId": sid})
			raw, _ := json.Marshal(s)
			if !strings.Contains(string(raw), `"blockId":"blk-item-badge"`) {
				t.Fatalf("screen %s lost blockInstance reference", sid)
			}
		}
	})

	// LC-B03: Stale HTTP PUT If-Match returns 409 Problem Details without overwriting MCP edit.
	t.Run("LC-B03_StaleHTTPPutConflict", func(t *testing.T) {
		code, _, rawGet := doJSON(t, env.httpClient, http.MethodGet, env.baseURL+"/api/v1/projects/"+pid, "", nil)
		if code != 200 {
			t.Fatalf("GET project failed: %d %s", code, rawGet)
		}
		var proj map[string]any
		if err := json.Unmarshal(rawGet, &proj); err != nil {
			t.Fatal(err)
		}
		staleVer := int64(proj["version"].(float64))

		// Advance revision via stdio MCP.
		admitCurrentE2EProject(t, env, env.stdioMCP, pid)
		upd := mustCallTool(t, env.stdioMCP, "project_update_settings", map[string]any{
			"projectId": pid, "name": "Inventory MCP Winner",
		})
		curVer := versionOfOut(upd)
		if curVer != staleVer+1 {
			t.Fatalf("expected version %d, got %d", staleVer+1, curVer)
		}

		proj["name"] = "Stale HTTP Overwrite"
		putCode, hdr, putBody := doPutWithIfMatch(t, env.httpClient, env.baseURL+"/api/v1/projects/"+pid, env.baseURL, fmt.Sprintf(`"v%d"`, staleVer), proj)
		if putCode != 409 {
			t.Fatalf("expected 409 on stale If-Match, got %d %s", putCode, putBody)
		}
		if ct := hdr.Get("Content-Type"); !strings.HasPrefix(ct, "application/problem+json") {
			t.Fatalf("expected application/problem+json, got %q", ct)
		}
		var prob map[string]any
		if err := json.Unmarshal(putBody, &prob); err != nil {
			t.Fatal(err)
		}
		if prob["code"] != "version_conflict" || int64(prob["currentVersion"].(float64)) != curVer || int64(prob["expectedVersion"].(float64)) != staleVer {
			t.Fatalf("unexpected problem details: %+v", prob)
		}
		after := mustCallTool(t, env.httpMCP, "project_get_outline", map[string]any{"projectId": pid})
		if after["name"] != "Inventory MCP Winner" {
			t.Fatalf("stale HTTP PUT overwrote MCP edit: %+v", after)
		}
	})

	// LC-B04: Concurrent race between HTTP MCP and standalone stdio `mawam mcp`.
	t.Run("LC-B04_ConcurrentCrossProcessRace", func(t *testing.T) {
		admitBothE2ETransports(t, env, pid)
		outline := mustCallTool(t, env.httpMCP, "project_get_outline", map[string]any{"projectId": pid})
		baseVer := versionOfOut(outline)
		layoutPath := filepath.Join(env.projectsDir, pid, "layout.json")
		beforeLayoutBytes, err := os.ReadFile(layoutPath)
		if err != nil {
			t.Fatalf("read pre-race layout.json: %v", err)
		}
		var beforeLayout map[string]any
		if err := json.Unmarshal(beforeLayoutBytes, &beforeLayout); err != nil {
			t.Fatalf("parse pre-race layout.json: %v", err)
		}
		beforeFlows, ok := beforeLayout["flows"].(map[string]any)
		if !ok {
			t.Fatalf("pre-race layout.json has no flow layouts: %+v", beforeLayout)
		}
		beforeSaveLayout, ok := beforeFlows["srv-save-item"].(map[string]any)
		if !ok {
			t.Fatalf("pre-race layout.json has no inventory action layout: %+v", beforeFlows)
		}
		beforeSaveLayoutJSON, _ := json.Marshal(beforeSaveLayout)
		type result struct {
			winner string
			ok     bool
			err    string
		}
		ch := make(chan result, 2)
		var wg sync.WaitGroup
		wg.Add(2)
		race := func(label string, s *mcp.ClientSession) {
			defer wg.Done()
			res, err := s.CallTool(context.Background(), &mcp.CallToolParams{
				Name: "project_update_settings",
				Arguments: map[string]any{
					"projectId": pid, "expectedVersion": baseVer, "name": "RaceWinner_" + label,
				},
			})
			if err != nil {
				ch <- result{winner: label, err: err.Error()}
				return
			}
			if res.IsError {
				ch <- result{winner: label, err: mcpResText(res)}
				return
			}
			ch <- result{winner: label, ok: true}
		}
		go race("http", env.httpMCP)
		go race("stdio", env.stdioMCP)
		wg.Wait()
		close(ch)

		wins, conflicts, winnerName := 0, 0, ""
		for r := range ch {
			if r.ok {
				wins++
				winnerName = "RaceWinner_" + r.winner
			} else if strings.Contains(r.err, "expected version") && strings.Contains(r.err, "current version") {
				conflicts++
			} else {
				t.Fatalf("losing writer did not report a revision conflict: %q", r.err)
			}
		}
		if wins != 1 || conflicts != 1 {
			t.Fatalf("expected exactly 1 commit and 1 revision conflict in OCC race, got commits=%d conflicts=%d", wins, conflicts)
		}

		// Verify model.yaml and layout.json on disk are readable and consistent with the winner.
		modelBytes, err := os.ReadFile(filepath.Join(env.projectsDir, pid, "model.yaml"))
		if err != nil {
			t.Fatalf("read model.yaml: %v", err)
		}
		var modelMap map[string]any
		if err := yaml.Unmarshal(modelBytes, &modelMap); err != nil {
			t.Fatalf("parse model.yaml: %v", err)
		}
		if modelMap["name"] != winnerName {
			t.Fatalf("model.yaml name=%v, want %q", modelMap["name"], winnerName)
		}
		if gotVer, err := strconv.ParseInt(fmt.Sprint(modelMap["version"]), 10, 64); err != nil || gotVer != baseVer+1 {
			t.Fatalf("model.yaml version=%v, want %d", modelMap["version"], baseVer+1)
		}
		layoutBytes, err := os.ReadFile(layoutPath)
		if err != nil {
			t.Fatalf("read layout.json: %v", err)
		}
		var layoutMap map[string]any
		if err := json.Unmarshal(layoutBytes, &layoutMap); err != nil {
			t.Fatalf("parse layout.json: %v", err)
		}
		flows, ok := layoutMap["flows"].(map[string]any)
		if !ok {
			t.Fatalf("layout.json has no flow layout after concurrent settings writes: %+v", layoutMap)
		}
		saveLayout, ok := flows["srv-save-item"].(map[string]any)
		if !ok {
			t.Fatalf("layout.json lost the inventory action layout: %+v", flows)
		}
		savedLayoutJSON, _ := json.Marshal(saveLayout)
		if string(savedLayoutJSON) != string(beforeSaveLayoutJSON) {
			t.Fatalf("concurrent settings writes changed the saved flow layout:\n before=%s\n after=%s", beforeSaveLayoutJSON, savedLayoutJSON)
		}
		for _, nodeID := range []string{"n-start", "n-repo", "n-if", "n-err", "n-end"} {
			nodeLayout, ok := saveLayout[nodeID].(map[string]any)
			if !ok || nodeLayout["x"] == nil || nodeLayout["y"] == nil {
				t.Fatalf("layout.json lost position for %s: %+v", nodeID, saveLayout)
			}
		}
	})

	// LC-B05: Standalone stdio project_verify_publish is strictly codegen_only.
	t.Run("LC-B05_StdioVerifyPublishCodegenOnly", func(t *testing.T) {
		admitCurrentE2EProject(t, env, env.stdioMCP, pid)
		out := mustCallTool(t, env.stdioMCP, "project_verify_publish", map[string]any{"projectId": pid})
		if out["verified"] != false || out["publishReady"] != false || out["verificationStatus"] != "codegen_only" {
			t.Fatalf("unexpected stdio verify output: %+v", out)
		}
		checksRaw, _ := json.Marshal(out["checks"])
		var checks []struct{ Name, Status string }
		_ = json.Unmarshal(checksRaw, &checks)
		statuses := make(map[string]string, len(checks))
		for _, c := range checks {
			statuses[c.Name] = c.Status
		}
		for _, name := range []string{"build", "lint", "tests", "coverage", "browser"} {
			if statuses[name] != "unavailable" {
				t.Fatalf("expected %s=unavailable in stdio mode, got %q", name, statuses[name])
			}
		}
	})

	// LC-B06: Hard invalid ref rejected without version bump; incomplete draft allowed & blocks publish.
	t.Run("LC-B06_ValidationRejectionAndDraftBlock", func(t *testing.T) {
		admitBothE2ETransports(t, env, pid)
		beforeVer := versionOfOut(mustCallTool(t, env.httpMCP, "project_get_outline", map[string]any{"projectId": pid}))
		errMsg := expectToolError(t, env.stdioMCP, "ui_upsert_screen", map[string]any{
			"projectId": pid, "id": "scr-bad-ref", "name": "BadRef", "route": "/bad",
			"inputs": []any{map[string]any{"id": "in-bad", "name": "X", "dataType": "text"}},
		})
		if !strings.Contains(errMsg, "validation rejected") {
			t.Fatalf("expected validation rejected error, got %q", errMsg)
		}
		afterBadVer := versionOfOut(mustCallTool(t, env.httpMCP, "project_get_outline", map[string]any{"projectId": pid}))
		if afterBadVer != beforeVer {
			t.Fatalf("rejected mutation bumped version: %d -> %d", beforeVer, afterBadVer)
		}

		// Save incomplete draft (image referencing missing asset) -> allowed with diagnostics, blocked on publish.
		draftOut := mustCallTool(t, env.httpMCP, "ui_upsert_screen", map[string]any{
			"projectId": pid, "id": "scr-draft", "name": "DraftScreen", "route": "/draft",
			"widgets": []any{map[string]any{"id": "w-img", "type": "image", "name": "BrokenImg", "props": map[string]any{"asset": "missing-asset"}}},
		})
		if versionOfOut(draftOut) != beforeVer+1 {
			t.Fatalf("expected draft save to bump version")
		}
		admitCurrentE2EProject(t, env, env.stdioMCP, pid)
		pubOut := mustCallTool(t, env.stdioMCP, "project_verify_publish", map[string]any{"projectId": pid})
		if pubOut["verificationStatus"] != "blocked_by_validation" || pubOut["publishReady"] != false {
			t.Fatalf("expected blocked_by_validation for draft, got %+v", pubOut)
		}
		admitCurrentE2EProject(t, env, env.httpMCP, pid)
		mustCallTool(t, env.httpMCP, "project_delete_element", map[string]any{"projectId": pid, "elementId": "scr-draft"})
	})

	// LC-B09 & LC-B10: Incremental flow graph mutations + negative graph contract rejection.
	t.Run("LC-B09_B10_IncrementalFlowMutations", func(t *testing.T) {
		orig := mustCallTool(t, env.httpMCP, "project_get_element", map[string]any{"projectId": pid, "elementId": "srv-save-item"})
		origNodesRaw, _ := json.Marshal(orig["nodes"])

		// insert_node
		mustCallTool(t, env.httpMCP, "logic_mutate_flow", map[string]any{
			"projectId": pid, "flowId": "srv-save-item", "action": "insert_node",
			"node": map[string]any{"id": "n-log", "type": "log", "name": "AuditLog", "x": 560, "y": 60, "props": map[string]any{"message": `"saved"`}},
		})
		// patch_node
		admitCurrentE2EProject(t, env, env.stdioMCP, pid)
		mustCallTool(t, env.stdioMCP, "logic_mutate_flow", map[string]any{
			"projectId": pid, "flowId": "srv-save-item", "action": "patch_node",
			"nodeId": "n-log", "name": "AuditSaved", "props": map[string]any{"message": `"item saved"`},
		})
		// move_node
		admitCurrentE2EProject(t, env, env.httpMCP, pid)
		mustCallTool(t, env.httpMCP, "logic_mutate_flow", map[string]any{
			"projectId": pid, "flowId": "srv-save-item", "action": "move_node",
			"nodeId": "n-log", "x": 580, "y": 40,
		})
		// disconnect_edge + connect_edge
		mustCallTool(t, env.httpMCP, "logic_mutate_flow", map[string]any{
			"projectId": pid, "flowId": "srv-save-item", "action": "disconnect_edge", "edgeId": "e-if-true",
		})
		mustCallTool(t, env.httpMCP, "logic_mutate_flow", map[string]any{
			"projectId": pid, "flowId": "srv-save-item", "action": "connect_edge",
			"edge": map[string]any{"id": "e-if-log", "from": "n-if", "port": "true", "to": "n-log"},
		})
		mustCallTool(t, env.httpMCP, "logic_mutate_flow", map[string]any{
			"projectId": pid, "flowId": "srv-save-item", "action": "connect_edge",
			"edge": map[string]any{"id": "e-log-end", "from": "n-log", "port": "out", "to": "n-end"},
		})
		// remove_node (with reconnect)
		admitCurrentE2EProject(t, env, env.stdioMCP, pid)
		mustCallTool(t, env.stdioMCP, "logic_mutate_flow", map[string]any{
			"projectId": pid, "flowId": "srv-save-item", "action": "remove_node", "nodeId": "n-log", "reconnect": true,
		})

		after := mustCallTool(t, env.httpMCP, "project_get_element", map[string]any{"projectId": pid, "elementId": "srv-save-item"})
		afterNodesRaw, _ := json.Marshal(after["nodes"])
		if string(origNodesRaw) != string(afterNodesRaw) {
			t.Fatalf("untouched nodes/coords changed after incremental ops:\n  before=%s\n  after=%s", origNodesRaw, afterNodesRaw)
		}

		// Negative graph contract: invalid outgoing port on `if` node must be rejected without version bump.
		verBefore := versionOfOut(mustCallTool(t, env.httpMCP, "project_get_outline", map[string]any{"projectId": pid}))
		expectToolError(t, env.stdioMCP, "logic_mutate_flow", map[string]any{
			"projectId": pid, "flowId": "srv-save-item", "action": "connect_edge",
			"edge": map[string]any{"id": "e-bad", "from": "n-if", "port": "nonexistent", "to": "n-end"},
		})
		verAfter := versionOfOut(mustCallTool(t, env.httpMCP, "project_get_outline", map[string]any{"projectId": pid}))
		if verAfter != verBefore {
			t.Fatalf("invalid graph contract bumped version: %d -> %d", verBefore, verAfter)
		}
	})

	// LC-B11: A new SSE subscriber catches up to a stdio write made while disconnected.
	t.Run("LC-B11_CrossProcessSSELiveSync", func(t *testing.T) {
		admitCurrentE2EProject(t, env, env.httpMCP, pid)
		sseCtx, sseCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer sseCancel()

		initialVersion := versionOfOut(mustCallTool(t, env.httpMCP, "project_get_outline", map[string]any{"projectId": pid}))
		firstResp, firstReader := connectProjectSSE(t, sseCtx, env.httpClient, env.baseURL, pid)
		initialEvent := readProjectSSEEvent(t, firstReader, "connected")
		if initialEvent.ProjectID != pid || initialEvent.Version != initialVersion {
			t.Fatalf("connected event did not report current project revision: %+v (want project=%s version=%d)", initialEvent, pid, initialVersion)
		}
		// A local HTTP write aligns the watcher baseline with EventBus before testing the cross-process write.
		warmup := mustCallTool(t, env.httpMCP, "project_update_settings", map[string]any{"projectId": pid, "name": "Inventory SSE Baseline"})
		warmupVersion := versionOfOut(warmup)
		warmupEvent := readProjectSSEEvent(t, firstReader, "project.updated")
		if warmupEvent.ProjectID != pid || warmupEvent.Version != warmupVersion {
			t.Fatalf("local HTTP baseline event mismatch: %+v (want project=%s version=%d)", warmupEvent, pid, warmupVersion)
		}

		admitCurrentE2EProject(t, env, env.stdioMCP, pid)
		connectedUpdate := mustCallTool(t, env.stdioMCP, "ui_mutate_widget_tree", map[string]any{
			"projectId": pid, "containerId": "scr-items", "action": "update", "widgetId": "w-save",
			"patch": map[string]any{"props": map[string]any{"label": `"Save Connected"`}},
		})
		connectedVersion := versionOfOut(connectedUpdate)
		env.watcher.PollOnce()
		connectedChange := readProjectSSEEvent(t, firstReader, "project.updated")
		if connectedChange.ProjectID != pid || connectedChange.Version != connectedVersion {
			t.Fatalf("connected stdio write event mismatch: %+v (want project=%s version=%d)", connectedChange, pid, connectedVersion)
		}

		_ = firstResp.Body.Close()
		env.watcher.PollOnce() // Drop the disconnected project from the watcher's active set.

		upd := mustCallTool(t, env.stdioMCP, "ui_mutate_widget_tree", map[string]any{
			"projectId": pid, "containerId": "scr-items", "action": "update", "widgetId": "w-save",
			"patch": map[string]any{"props": map[string]any{"label": `"Save Item"`}},
		})
		wantVer := versionOfOut(upd)
		resp, reader := connectProjectSSE(t, sseCtx, env.httpClient, env.baseURL, pid)
		defer func() { _ = resp.Body.Close() }()
		reconnectedEvent := readProjectSSEEvent(t, reader, "connected")
		if reconnectedEvent.ProjectID != pid || reconnectedEvent.Version != wantVer {
			t.Fatalf("reconnected event did not parse the latest stdio revision: %+v (want project=%s version=%d)", reconnectedEvent, pid, wantVer)
		}
		env.watcher.PollOnce() // Reconnection discovers the unseen stdio revision and publishes catch-up.
		recoveredChange := readProjectSSEEvent(t, reader, "project.updated")
		if recoveredChange.ProjectID != pid || recoveredChange.Version != wantVer {
			t.Fatalf("recovered event did not match missed stdio write: %+v (want project=%s version=%d)", recoveredChange, pid, wantVer)
		}
	})
}
