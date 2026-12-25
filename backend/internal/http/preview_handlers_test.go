package httpapi_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/glebarez/go-sqlite"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/execbroker"
	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
)

func TestPreviewAndWorkloadsHTTPAndMCP(t *testing.T) {
	if pinsJSON, err := execbroker.BuildHostTrustedPinsJSON("go", "gopls", "node", "ffmpeg", "ffprobe"); err == nil {
		t.Setenv("MAWAM_TRUSTED_TOOLCHAINS_JSON", pinsJSON)
	}
	dir := t.TempDir()
	projStore, err := store.NewFileProjectStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	e := newEnv(t, httpapi.Options{Projects: projStore, ProjectsDir: dir})
	e.signedIn()
	sameOrigin := map[string]string{"Origin": issuer}

	// Create High-Code curated starters + Low-Code project
	for _, p := range []struct {
		id, kind, mode, stack string
	}{
		{"lc-m5", "frontend", "lowcode", "react"},
		{"hc-fs", "general", "highcode", "fullstack_offline"},
		{"hc-fiber", "general", "highcode", "go_fiber"},
		{"hc-sql", "general", "highcode", "sql"},
		{"hc-media", "general", "highcode", "media"},
		{"hc-cli", "general", "highcode", "cli"},
	} {
		body, _ := json.Marshal(map[string]any{
			"id": p.id, "name": p.id, "kind": p.kind, "stackId": p.stack,
			"authoringMode": p.mode, "colorId": "blue", "elements": []any{},
		})
		if r := e.apiCall(http.MethodPost, "/api/v1/projects", string(body), sameOrigin); r.StatusCode != http.StatusCreated {
			t.Fatalf("create %s: %d body=%s", p.id, r.StatusCode, readBody(r))
		}
	}

	// Low-Code project denied on M5 endpoints
	for _, path := range []string{"/ide/workload", "/ide/annotations", "/ide/openapi", "/ide/sql/inspect", "/ide/media"} {
		if r := e.apiCall(http.MethodGet, "/api/v1/projects/lc-m5"+path, "", nil); r.StatusCode != http.StatusForbidden {
			t.Fatalf("expected 403 for lowcode %s, got %d", path, r.StatusCode)
		}
	}

	// CLI has no fake OpenAPI
	if r := e.apiCall(http.MethodGet, "/api/v1/projects/hc-cli/ide/openapi", "", nil); r.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 for cli openapi, got %d", r.StatusCode)
	}

	// Curated Fiber starter with dependenciesInstalled=false honestly blocks preview
	if r := e.apiCall(http.MethodPost, "/api/v1/projects/hc-fiber/ide/preview/start", `{}`, sameOrigin); r.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 preview_blocked for uninstalled go_fiber starter, got %d", r.StatusCode)
	}

	// SQL ERD + AGENTS.md §6 blocked migration + connector-native read-only SQLite inspection
	if r := e.apiCall(http.MethodGet, "/api/v1/projects/hc-sql/ide/sql/inspect", "", nil); r.StatusCode != http.StatusOK || !strings.Contains(readBody(r), `"users"`) {
		t.Fatalf("sql inspect failed: %d body=%s", r.StatusCode, readBody(r))
	}
	if r := e.apiCall(http.MethodPost, "/api/v1/projects/hc-sql/ide/sql/migrate", `{}`, sameOrigin); r.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 blocked sql migrate, got %d", r.StatusCode)
	}
	// Two-project SQLite isolation: seed hc-sql and hc-sql-b with separate data/project.db files.
	for _, pair := range []struct{ id, val string }{{"hc-sql", "secret-proj-a"}, {"hc-sql-b", "secret-proj-b"}} {
		if pair.id == "hc-sql-b" {
			bBody, _ := json.Marshal(map[string]any{"id": pair.id, "name": pair.id, "kind": "general", "stackId": "sql", "authoringMode": "highcode", "colorId": "blue", "elements": []any{}})
			if r := e.apiCall(http.MethodPost, "/api/v1/projects", string(bBody), sameOrigin); r.StatusCode != http.StatusCreated {
				t.Fatalf("create %s: %d", pair.id, r.StatusCode)
			}
		}
		dbDir := filepath.Join(dir, pair.id, "data")
		_ = os.MkdirAll(dbDir, 0o750)
		dbConn, dErr := sql.Open("sqlite", filepath.Join(dbDir, "project.db"))
		if dErr != nil {
			t.Fatal(dErr)
		}
		if _, eErr := dbConn.Exec("PRAGMA journal_mode=WAL; CREATE TABLE notes (id INTEGER PRIMARY KEY, body TEXT); INSERT INTO notes (id, body) VALUES (1, ?)", pair.val); eErr != nil {
			t.Fatal(eErr)
		}
		_ = dbConn.Close()
	}
	qA := e.apiCall(http.MethodPost, "/api/v1/projects/hc-sql/ide/sql/query", `{"sql":"SELECT body FROM notes"}`, sameOrigin)
	qABody := readBody(qA)
	if qA.StatusCode != http.StatusOK || !strings.Contains(qABody, "secret-proj-a") || strings.Contains(qABody, "secret-proj-b") {
		t.Fatalf("expected hc-sql to read only its own db, got %d body=%s", qA.StatusCode, qABody)
	}
	if r := e.apiCall(http.MethodPost, "/api/v1/projects/hc-sql/ide/sql/query", `{"sql":"INSERT INTO notes VALUES (2, 'x')"}`, sameOrigin); r.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 on SQL write in read-only query, got %d", r.StatusCode)
	}
	if r := e.apiCall(http.MethodPost, "/api/v1/projects/hc-sql/ide/sql/query", `{"sql":"CREATE TABLE x(id INT)"}`, sameOrigin); r.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 on DDL in read-only query, got %d", r.StatusCode)
	}

	// Full-stack preview + CSP proxy + OpenAPI Scalar + Agentation MCP workflow
	caps := execbroker.DiscoverCapabilities()
	if caps.StrictReady && caps.Toolchains["node"].Status == execbroker.StatusSupported {
		stRes := e.apiCall(http.MethodPost, "/api/v1/projects/hc-fs/ide/preview/start", `{}`, sameOrigin)
		if stRes.StatusCode != http.StatusOK {
			t.Fatalf("preview start: %d body=%s", stRes.StatusCode, readBody(stRes))
		}
		pxRes := e.apiCall(http.MethodGet, "/api/v1/projects/hc-fs/ide/preview/proxy/", "", nil)
		csp := pxRes.Header.Get("Content-Security-Policy")
		if pxRes.StatusCode != http.StatusOK || !strings.Contains(csp, "sandbox") || pxRes.Header.Get("Cross-Origin-Opener-Policy") != "same-origin" {
			t.Fatalf("preview proxy isolation headers: %d csp=%q coop=%q", pxRes.StatusCode, csp, pxRes.Header.Get("Cross-Origin-Opener-Policy"))
		}
		vRes := e.apiCall(http.MethodPost, "/api/v1/projects/hc-fs/ide/openapi/verify", `{}`, sameOrigin)
		vBody := readBody(vRes)
		if vRes.StatusCode != http.StatusOK || !strings.Contains(vBody, `"passed":true`) || strings.Contains(vBody, `"passed":false`) {
			t.Fatalf("openapi contract verify failed: %d body=%s", vRes.StatusCode, vBody)
		}
		apiReq := e.apiCall(http.MethodPost, "/api/v1/projects/hc-fs/ide/preview/request", `{"method":"GET","path":"/health"}`, sameOrigin)
		apiBody := readBody(apiReq)
		if apiReq.StatusCode != http.StatusOK || !strings.Contains(apiBody, "ok") {
			t.Fatalf("preview api request: %d body=%s", apiReq.StatusCode, apiBody)
		}
		_ = e.apiCall(http.MethodPost, "/api/v1/projects/hc-fs/ide/preview/stop", `{}`, sameOrigin)
	}

	docsRes := e.apiCall(http.MethodGet, "/api/v1/projects/hc-fs/ide/openapi/docs", "", nil)
	docsBody := readBody(docsRes)
	if docsRes.StatusCode != http.StatusOK || !strings.Contains(docsBody, `"openapi": "3.1.0"`) || !strings.Contains(docsRes.Header.Get("Content-Security-Policy"), "sandbox") {
		t.Fatalf("openapi docs: %d csp=%q", docsRes.StatusCode, docsRes.Header.Get("Content-Security-Policy"))
	}

	// dom_pick without active preview is rejected (400)
	if r := e.apiCall(http.MethodPost, "/api/v1/projects/hc-fs/ide/annotations", `{"revision":1,"route":"/","viewport":"mobile","selector":"#cta","captureSource":"dom_pick","comment":"No preview"}`, sameOrigin); r.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for dom_pick without running preview, got %d", r.StatusCode)
	}

	annRes := e.apiCall(http.MethodPost, "/api/v1/projects/hc-fs/ide/annotations", `{"revision":1,"route":"/","viewport":"mobile","selector":"#cta","comment":"Fix padding"}`, sameOrigin)
	annBody := readBody(annRes)
	if annRes.StatusCode != http.StatusCreated {
		t.Fatalf("create annotation: %d body=%s", annRes.StatusCode, annBody)
	}
	var createdAnn execbroker.PreviewAnnotation
	_ = json.Unmarshal([]byte(annBody), &createdAnn)

	// MCP agent reads & resolves annotation; future resolvedRevision (> committed) rejected
	ctx := context.Background()
	owner, _ := e.svc.Authenticate(ctx, configEmail, configPassword)
	tokA, _ := e.svc.CreateScopedMCPToken(ctx, owner.ID, []string{"hc-fs"})
	tokB, _ := e.svc.CreateScopedMCPToken(ctx, owner.ID, []string{"hc-fs"})

	callMCP := func(bearer, name string, args map[string]any) (int, string) {
		payload, _ := json.Marshal(map[string]any{
			"jsonrpc": "2.0", "id": 1, "method": "tools/call",
			"params": map[string]any{"name": name, "arguments": args},
		})
		r := e.apiCall(http.MethodPost, "/mcp", string(payload), map[string]string{
			"Accept":        "application/json, text/event-stream",
			"Authorization": "Bearer " + bearer,
		})
		return r.StatusCode, readBody(r)
	}

	if _, body := callMCP(tokA.Token, "source_annotations_list", map[string]any{"projectId": "hc-fs"}); !strings.Contains(body, createdAnn.ID) {
		t.Fatalf("MCP annotations list missing %s: %s", createdAnn.ID, body)
	}
	if _, body := callMCP(tokA.Token, "source_annotation_update", map[string]any{"projectId": "hc-fs", "annotationId": createdAnn.ID, "status": "resolved", "resolvedRevision": 99, "resolutionNote": "Future"}); !strings.Contains(body, "exceeds latest committed revision") {
		t.Fatalf("expected future resolvedRevision rejected, got %s", body)
	}
	if _, body := callMCP(tokA.Token, "source_annotation_update", map[string]any{"projectId": "hc-fs", "annotationId": createdAnn.ID, "status": "resolved", "resolvedRevision": 1, "resolutionNote": "Fixed"}); !strings.Contains(body, `"resolved"`) {
		t.Fatalf("MCP annotation update failed: %s", body)
	}
	if _, body := callMCP(tokA.Token, "source_preview_start", map[string]any{"projectId": "hc-fs"}); !strings.Contains(body, "no active scoped grant") {
		t.Fatalf("expected MCP preview_start denied without grant, got %s", body)
	}

	if r := e.apiCall(http.MethodPost, "/api/v1/projects/hc-fs/ide/grants", `{"kind":"dev_session","credentialId":"mcp:`+tokA.ID+`","capability":"sandbox.dev","tasks":["preview"],"ttlSeconds":300}`, sameOrigin); r.StatusCode != http.StatusCreated {
		t.Fatalf("issue preview grant: %d body=%s", r.StatusCode, readBody(r))
	}
	if _, bodyB := callMCP(tokB.Token, "source_preview_start", map[string]any{"projectId": "hc-fs"}); !strings.Contains(bodyB, "no active scoped grant") {
		t.Fatalf("expected tokB denied on tokA preview grant, got %s", bodyB)
	}
	if caps.StrictReady && caps.Toolchains["node"].Status == execbroker.StatusSupported {
		code, bodyA := callMCP(tokA.Token, "source_preview_start", map[string]any{"projectId": "hc-fs"})
		if code != http.StatusOK || strings.Contains(bodyA, `"isError":true`) {
			t.Fatalf("expected tokA MCP preview_start to succeed, got %d %s", code, bodyA)
		}
		_, _ = callMCP(tokA.Token, "source_preview_stop", map[string]any{"projectId": "hc-fs"})
	}

	// Media render + artifact download
	if caps.StrictReady && caps.Toolchains["ffmpeg"].Status == execbroker.StatusSupported && caps.Toolchains["ffprobe"].Status == execbroker.StatusSupported {
		mRes := e.apiCall(http.MethodPost, "/api/v1/projects/hc-media/ide/media/render", `{}`, sameOrigin)
		mBody := readBody(mRes)
		if mRes.StatusCode != http.StatusOK || !strings.Contains(mBody, `"succeeded"`) {
			t.Fatalf("media render: %d body=%s", mRes.StatusCode, mBody)
		}
		var rec execbroker.MediaRenderRecord
		_ = json.Unmarshal([]byte(mBody), &rec)
		artRes := e.apiCall(http.MethodGet, rec.ArtifactURL, "", nil)
		if artRes.StatusCode != http.StatusOK || !strings.Contains(artRes.Header.Get("Content-Type"), "video/mp4") {
			t.Fatalf("media artifact: %d ct=%s", artRes.StatusCode, artRes.Header.Get("Content-Type"))
		}
	}
}
