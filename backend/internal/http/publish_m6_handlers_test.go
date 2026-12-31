package httpapi_test

import (
	"archive/zip"
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/glebarez/go-sqlite"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/execbroker"
	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandbox"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandboxd"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
)

func startRealSQLiteSandbox(t *testing.T, projectsDir string) *sandbox.Client {
	t.Helper()
	return startRealSQLiteSandboxWithPreUpgrade(t, projectsDir, nil)
}

// startRealSQLiteSandboxWithPreUpgrade seeds encrypted connections before the
// startup ownership freeze, mirroring an upgrade from a previous release. Any
// connection API mutation after this helper starts is post-upgrade and cannot
// grant legacy SQLite ownership.
func startRealSQLiteSandboxWithPreUpgrade(t *testing.T, projectsDir string, seed func(*sandboxd.Connections)) *sandbox.Client {
	t.Helper()
	bundleDir := t.TempDir()
	sqliteDir := filepath.Join(bundleDir, "sqlite")
	if err := os.MkdirAll(sqliteDir, 0o755); err != nil {
		t.Fatal(err)
	}
	buildCmd := exec.Command("go", "build", "-o", filepath.Join(sqliteDir, "connector"), "../../cmd/connector-sqlite")
	if out, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("build connector-sqlite: %v\n%s", err, string(out))
	}
	stateDir := t.TempDir()
	bundled, err := sandboxd.Scan(context.Background(), bundleDir)
	if err != nil {
		t.Fatalf("sandboxd.Scan: %v", err)
	}
	cStore, err := sandboxd.NewStore(stateDir, bundled)
	if err != nil {
		t.Fatalf("sandboxd.NewStore: %v", err)
	}
	if _, err := cStore.Install("sqlite"); err != nil {
		t.Fatalf("install sqlite connector: %v", err)
	}
	conns, err := sandboxd.NewConnections(stateDir)
	if err != nil {
		t.Fatalf("sandboxd.NewConnections: %v", err)
	}
	if seed != nil {
		seed(conns)
	}
	if err := conns.FreezeLegacyOwnership(); err != nil {
		t.Fatalf("freeze legacy SQLite ownership: %v", err)
	}
	const sbxToken = "test-real-sandbox-token-32bytes-minimum-len"
	t.Setenv("PROJECT_DB_DIR", projectsDir)
	d := sandboxd.New(sandboxd.Config{Token: sbxToken}, cStore, conns)
	srv := httptest.NewServer(d.Handler())
	t.Cleanup(srv.Close)
	return sandbox.New(srv.URL, "", sbxToken)
}

func TestM6VerifyPublishExportAndSandboxedSQL(t *testing.T) {
	if pinsJSON, err := execbroker.BuildHostTrustedPinsJSON("go", "node"); err == nil {
		t.Setenv("MAWAM_TRUSTED_TOOLCHAINS_JSON", pinsJSON)
	}
	dir := t.TempDir()
	projStore, err := store.NewFileProjectStore(dir)
	if err != nil {
		t.Fatal(err)
	}

	sbxClient := startRealSQLiteSandbox(t, dir)
	e := newEnv(t, httpapi.Options{Projects: projStore, ProjectsDir: dir, Sandbox: sbxClient})
	e.signedIn()
	sameOrigin := map[string]string{"Origin": issuer}

	for _, p := range []struct{ id, kind, mode, stack string }{
		{"lc-m6", "frontend", "lowcode", "react"},
		{"hc-sql", "general", "highcode", "sql"},
		{"hc-sql-b", "general", "highcode", "sql"},
		{"hc-m6", "general", "highcode", "fullstack_offline"},
		{"hc-m6-cli", "general", "highcode", "cli"},
	} {
		body, _ := json.Marshal(map[string]any{
			"id": p.id, "name": p.id, "kind": p.kind, "stackId": p.stack,
			"authoringMode": p.mode, "colorId": "blue", "elements": []any{},
		})
		if r := e.apiCall(http.MethodPost, "/api/v1/projects", string(body), sameOrigin); r.StatusCode != http.StatusCreated {
			t.Fatalf("create %s: %d", p.id, r.StatusCode)
		}
	}

	// 1. Low-Code denied on M6 endpoints
	for _, ep := range []string{"/ide/verify/receipts", "/ide/publish/current", "/ide/export.zip"} {
		if r := e.apiCall(http.MethodGet, "/api/v1/projects/lc-m6"+ep, "", nil); r.StatusCode != http.StatusForbidden {
			t.Fatalf("expected 403 for lowcode %s, got %d", ep, r.StatusCode)
		}
	}

	// 2. Real connector-sqlite sandboxed SQL inspection & two-project isolation
	ctx := context.Background()
	for _, pair := range []struct{ id, val string }{{"hc-sql", "real-connector-proj-a"}, {"hc-sql-b", "real-connector-proj-b"}} {
		dbPath := filepath.Join(dir, ".mawam-projects", pair.id, "app.db")
		if mkErr := os.MkdirAll(filepath.Dir(dbPath), 0o750); mkErr != nil {
			t.Fatal(mkErr)
		}
		dbConn, dErr := sql.Open("sqlite", dbPath)
		if dErr != nil {
			t.Fatal(dErr)
		}
		if _, eErr := dbConn.Exec("PRAGMA journal_mode=WAL; CREATE TABLE notes (id INTEGER PRIMARY KEY, body TEXT); INSERT INTO notes (id, body) VALUES (1, ?)", pair.val); eErr != nil {
			t.Fatal(eErr)
		}
		_ = dbConn.Close()
		if _, err := sbxClient.SaveConnection(ctx, pair.id, projectdb.SaveConnection{
			Request: projectdb.Request{Engine: "sqlite", Database: "app.db"},
			Schema:  "main",
		}); err != nil {
			t.Fatalf("SaveConnection %s: %v", pair.id, err)
		}
	}
	qRes := e.apiCall(http.MethodPost, "/api/v1/projects/hc-sql/ide/sql/query", `{"sql":"SELECT body FROM notes"}`, sameOrigin)
	qBody := readBody(qRes)
	if qRes.StatusCode != http.StatusOK || !strings.Contains(qBody, "real-connector-proj-a") || strings.Contains(qBody, "real-connector-proj-b") {
		t.Fatalf("expected real sandboxed SQL isolation, got %d body=%s", qRes.StatusCode, qBody)
	}
	if r := e.apiCall(http.MethodPost, "/api/v1/projects/hc-sql/ide/sql/query", `{"sql":"INSERT INTO notes VALUES (2,'x')"}`, sameOrigin); r.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 on SQL write via real connector, got %d", r.StatusCode)
	}

	// 3. Trusted Verify + Publish + MCP Scoped Grant Admission
	caps := execbroker.DiscoverCapabilities()
	if caps.StrictReady && caps.Toolchains["node"].Status == execbroker.StatusSupported {
		// fullstack_offline starter (<90% coverage) -> fails 90% gate & refuses publish
		vLow := e.apiCall(http.MethodPost, "/api/v1/projects/hc-m6/ide/verify", `{"expectedRevision":1}`, sameOrigin)
		if vLow.StatusCode != http.StatusOK {
			t.Fatalf("verify fullstack_offline failed: %d body=%s", vLow.StatusCode, readBody(vLow))
		}
		var lowRec execbroker.SourceVerificationReceipt
		_ = json.Unmarshal([]byte(readBody(vLow)), &lowRec)
		if lowRec.Status != "failed" || lowRec.PublishReady {
			t.Fatalf("expected failed receipt for <90%% coverage starter, got %+v", lowRec)
		}
		lowPubBody, _ := json.Marshal(map[string]string{"receiptId": lowRec.ID})
		if r := e.apiCall(http.MethodPost, "/api/v1/projects/hc-m6/ide/publish", string(lowPubBody), sameOrigin); r.StatusCode != http.StatusUnprocessableEntity {
			t.Fatalf("expected 422 verification_untrusted on <90%% receipt, got %d", r.StatusCode)
		}

		// MCP source_verify without scoped grant MUST be denied
		owner, _ := e.svc.Authenticate(ctx, configEmail, configPassword)
		tokA, _ := e.svc.CreateScopedMCPToken(ctx, owner.ID, []string{"hc-m6-cli"})
		mcpPayload, _ := json.Marshal(map[string]any{
			"jsonrpc": "2.0", "id": 1, "method": "tools/call",
			"params": map[string]any{"name": "source_verify", "arguments": map[string]any{"projectId": "hc-m6-cli"}},
		})
		mcpRes := e.apiCall(http.MethodPost, "/mcp", string(mcpPayload), map[string]string{
			"Accept": "application/json, text/event-stream", "Authorization": "Bearer " + tokA.Token,
		})
		if mcpBody := readBody(mcpRes); !strings.Contains(mcpBody, "requires explicit owner-approved scoped grant") && !strings.Contains(mcpBody, "isError") {
			t.Fatalf("expected MCP source_verify to fail without scoped grant, got %s", mcpBody)
		}

		// Owner verifies cli starter: diagnostic LCOV (>90%), CycloneDX SBOM, and max_file_lines run,
		// while High-Code promotion remains fail-closed BLOCKED until independent out-of-process instrumentation & runtime advisory DB are provisioned.
		vRes := e.apiCall(http.MethodPost, "/api/v1/projects/hc-m6-cli/ide/verify", `{"expectedRevision":1}`, sameOrigin)
		if vRes.StatusCode != http.StatusOK {
			t.Fatalf("verify failed: %d body=%s", vRes.StatusCode, readBody(vRes))
		}
		var receipt execbroker.SourceVerificationReceipt
		_ = json.Unmarshal([]byte(readBody(vRes)), &receipt)
		if receipt.Status != "blocked" || receipt.PublishReady || receipt.PolicyVersion != execbroker.VerifyPolicyVersion || receipt.Provenance != execbroker.ProvenanceBlockedUnverified || receipt.SBOMDigest == "" {
			t.Fatalf("expected blocked receipt under %s, got %+v", execbroker.VerifyPolicyVersion, receipt)
		}
		pubBody, _ := json.Marshal(map[string]string{"receiptId": receipt.ID})
		if pRes := e.apiCall(http.MethodPost, "/api/v1/projects/hc-m6-cli/ide/publish", string(pubBody), sameOrigin); pRes.StatusCode != http.StatusUnprocessableEntity {
			t.Fatalf("expected 422 when High-Code promotion is fail-closed blocked, got %d body=%s", pRes.StatusCode, readBody(pRes))
		}
		// Seed a prior published generation and outdated-policy ("m6-strict-v1") receipt; direct API MUST reject (422) and preserve current.json
		pubDir := filepath.Join(dir, "hc-m6-cli", "published")
		priorGen := "20260101T000000.000000000Z-prior"
		_ = os.MkdirAll(filepath.Join(pubDir, "generations", priorGen), 0o750)
		_ = os.WriteFile(filepath.Join(pubDir, "current.json"), []byte(`{"generationId":"`+priorGen+`","projectId":"hc-m6-cli","revision":1}`), 0o600)
		oldVerifyDir := filepath.Join(dir, ".execbroker", "verify", "hc-m6-cli")
		_ = os.MkdirAll(oldVerifyDir, 0o750)
		_ = os.WriteFile(filepath.Join(oldVerifyDir, "ver-old-policy.json"), []byte(`{"schemaVersion":2,"policyVersion":"m6-strict-v1","id":"ver-old-policy","projectId":"hc-m6-cli","revision":1,"status":"passed","publishReady":true,"provenance":"TRUSTED_VERIFIED"}`), 0o600)
		if r := e.apiCall(http.MethodPost, "/api/v1/projects/hc-m6-cli/ide/publish", `{"receiptId":"ver-old-policy"}`, sameOrigin); r.StatusCode != http.StatusUnprocessableEntity {
			t.Fatalf("expected 422 on outdated-policy receipt, got %d body=%s", r.StatusCode, readBody(r))
		}
		if curRaw, rErr := os.ReadFile(filepath.Join(pubDir, "current.json")); rErr != nil || !strings.Contains(string(curRaw), priorGen) {
			t.Fatalf("expected prior published generation %s preserved, got %q err=%v", priorGen, string(curRaw), rErr)
		}
		if r := e.apiCall(http.MethodPost, "/api/v1/projects/hc-m6-cli/ide/publish", `{"receiptId":"agent-reported-fake"}`, sameOrigin); r.StatusCode != http.StatusUnprocessableEntity && r.StatusCode != http.StatusNotFound {
			t.Fatalf("expected 422/404 on unknown/untrusted receipt, got %d", r.StatusCode)
		}
	}

	// 4. Safe export.zip
	zRes := e.apiCall(http.MethodGet, "/api/v1/projects/hc-m6/ide/export.zip", "", nil)
	if zRes.StatusCode != http.StatusOK || zRes.Header.Get("X-Export-SHA256") == "" {
		t.Fatalf("export.zip failed: %d", zRes.StatusCode)
	}
	var buf bytes.Buffer
	_, _ = buf.ReadFrom(zRes.Body)
	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil || len(zr.File) == 0 {
		t.Fatalf("invalid export zip: err=%v files=%d", err, len(zr.File))
	}

	// 5. Cross-user authorization enforced
	userB := &domain.User{ID: "other-user", Email: "other@example.com", Name: "Other", PasswordHash: "hash"}
	if err := e.repo.CreateUser(ctx, userB); err != nil {
		t.Fatal(err)
	}
	tokB, _, err := e.svc.CreateSession(ctx, userB.ID)
	if err != nil {
		t.Fatal(err)
	}
	e.jar["mawam_session"] = tokB
	if r := e.apiCall(http.MethodGet, "/api/v1/projects/hc-m6/ide/verify/receipts", "", nil); r.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 cross-user on verify receipts, got %d", r.StatusCode)
	}
}
