package httpapi_test

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/glebarez/go-sqlite"

	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandboxd"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
)

func seedSQLiteLegacyDB(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("PRAGMA journal_mode=WAL; CREATE TABLE notes (id INTEGER PRIMARY KEY, body TEXT); INSERT INTO notes VALUES (1, ?);", body); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()
}

func createProjectForSQLiteTest(t *testing.T, e *env, id string) {
	t.Helper()
	body, _ := json.Marshal(map[string]any{
		"id": id, "name": id, "kind": "backend", "stackId": "nodejs", "frameworkId": "express",
		"authoringMode": "lowcode", "colorId": "blue", "elements": []any{},
	})
	if r := e.apiCall(http.MethodPost, "/api/v1/projects", string(body), map[string]string{"Origin": issuer}); r.StatusCode != http.StatusCreated {
		t.Fatalf("create project %s: %d %s", id, r.StatusCode, readBody(r))
	}
}

func saveSQLiteConnectionForTest(t *testing.T, e *env, id, database string) {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"engine": "sqlite", "database": database})
	if r := e.apiCall(http.MethodPut, "/api/v1/projects/"+id+"/connection", string(body), map[string]string{"Origin": issuer}); r.StatusCode != http.StatusOK {
		t.Fatalf("save connection %s: %d %s", id, r.StatusCode, readBody(r))
	}
}

func TestSQLiteLegacyUpgradePreflightExecutionAndAmbiguityThroughRealSandbox(t *testing.T) {
	dir := t.TempDir()
	projStore, err := store.NewFileProjectStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	sbxClient := startRealSQLiteSandboxWithPreUpgrade(t, dir, func(conns *sandboxd.Connections) {
		for project, database := range map[string]string{
			"legacy-proj": "app.db",
			"shared-a":    "shared.db",
			"shared-b":    "shared.db",
			"orphan-proj": "other.db",
		} {
			if _, err := conns.Save(project, projectdb.SaveConnection{Request: projectdb.Request{Engine: "sqlite", Database: database}}); err != nil {
				t.Fatalf("seed pre-upgrade connection %s: %v", project, err)
			}
		}
	})
	e := newEnv(t, httpapi.Options{Projects: projStore, ProjectsDir: dir, Sandbox: sbxClient})
	e.signedIn()
	ctx := t.Context()

	createProjectForSQLiteTest(t, e, "legacy-proj")
	legacy := filepath.Join(dir, "app.db")
	seedSQLiteLegacyDB(t, legacy, "legacy-value-kept")
	legacyBefore, _ := os.ReadFile(legacy)
	saveSQLiteConnectionForTest(t, e, "legacy-proj", "app.db")

	// Preflight must verify the authorized legacy database read-only without moving/claiming it.
	preflight := e.apiCall(http.MethodPost, "/api/v1/db/test", `{"engine":"sqlite","database":"app.db","projectId":"legacy-proj"}`, map[string]string{"Origin": issuer})
	var preRes map[string]any
	_ = json.Unmarshal([]byte(readBody(preflight)), &preRes)
	if preflight.StatusCode != http.StatusOK || preRes["ok"] != true {
		t.Fatalf("legacy preflight failed: %d %v", preflight.StatusCode, preRes)
	}
	if _, err := os.Stat(legacy); err != nil {
		t.Fatalf("preflight moved legacy database: %v", err)
	}
	scoped := filepath.Join(dir, ".mawam-projects", "legacy-proj", "app.db")
	if _, err := os.Stat(scoped); !os.IsNotExist(err) {
		t.Fatalf("preflight created scoped database: %v", err)
	}
	if after, _ := os.ReadFile(legacy); !bytes.Equal(after, legacyBefore) {
		t.Fatal("preflight modified legacy database bytes")
	}

	// Execution migrates exactly once and preserves rows.
	qRes := e.apiCall(http.MethodPost, "/api/v1/projects/legacy-proj/query", `{"sql":"SELECT body FROM notes WHERE id = 1","readOnly":true}`, map[string]string{"Origin": issuer})
	var q map[string]any
	_ = json.Unmarshal([]byte(readBody(qRes)), &q)
	if qRes.StatusCode != http.StatusOK || q["ok"] != true || !strings.Contains(string(mustJSON(t, q)), "legacy-value-kept") {
		t.Fatalf("migrated SQLite query failed: %d %s", qRes.StatusCode, mustJSON(t, q))
	}
	if _, err := os.Stat(legacy); !os.IsNotExist(err) {
		t.Fatalf("legacy file still exists after execution migration: %v", err)
	}
	if _, err := os.Stat(scoped); err != nil {
		t.Fatalf("scoped database missing after migration: %v", err)
	}
	// Second query remains idempotent.
	qRes2 := e.apiCall(http.MethodPost, "/api/v1/projects/legacy-proj/query", `{"sql":"SELECT body FROM notes","readOnly":true}`, map[string]string{"Origin": issuer})
	if qRes2.StatusCode != http.StatusOK || !strings.Contains(readBody(qRes2), "legacy-value-kept") {
		t.Fatalf("second migrated SQLite query failed: %d", qRes2.StatusCode)
	}

	// SQL file-access attempts are rejected at the connector boundary even in read-only mode;
	// host canaries remain untouched and legitimate queries still work.
	hostDir := t.TempDir()
	victimDB := filepath.Join(hostDir, "victim.db")
	seedSQLiteLegacyDB(t, victimDB, "HOST_DB_CANARY")
	victimText := filepath.Join(hostDir, "victim.txt")
	if err := os.WriteFile(victimText, []byte("HOST_TEXT_CANARY"), 0o600); err != nil {
		t.Fatal(err)
	}
	vacuumOut := filepath.Join(hostDir, "vacuum-out.db")
	victimEsc := strings.ReplaceAll(victimDB, "'", "''")
	textEsc := strings.ReplaceAll(victimText, "'", "''")
	vacuumEsc := strings.ReplaceAll(vacuumOut, "'", "''")
	probeSQL := func(sqlText string, readOnly bool) (int, map[string]any) {
		raw, _ := json.Marshal(map[string]any{"sql": sqlText, "readOnly": readOnly, "recordHistory": false, "confirmDestructive": true})
		r := e.apiCall(http.MethodPost, "/api/v1/projects/legacy-proj/query", string(raw), map[string]string{"Origin": issuer})
		var out map[string]any
		_ = json.Unmarshal([]byte(readBody(r)), &out)
		return r.StatusCode, out
	}
	for _, tc := range []struct {
		sqlText string
		ro      bool
	}{
		{"ATTACH DATABASE '" + victimEsc + "' AS victim", true},
		{"ATTACH DATABASE '" + victimEsc + "' AS victim", false},
		{"SELECT 1; ATTACH DATABASE '" + victimEsc + "' AS victim", true},
		{"VACUUM INTO '" + vacuumEsc + "'", false},
		{"SELECT load_extension('x')", true},
		{"SELECT readfile('" + textEsc + "')", true},
		{"PRAGMA temp_store_directory = '" + strings.ReplaceAll(hostDir, "'", "''") + "'", false},
		{"CREATE VIRTUAL TABLE stolen USING fts5(body)", false},
	} {
		code, out := probeSQL(tc.sqlText, tc.ro)
		if code != http.StatusOK || out["ok"] != false {
			t.Fatalf("file-access SQL %q (readOnly=%v) must be rejected: %d %v", tc.sqlText, tc.ro, code, out)
		}
	}
	if got, _ := os.ReadFile(victimText); string(got) != "HOST_TEXT_CANARY" {
		t.Fatal("blocked SQL modified host text canary")
	}
	if _, err := os.Stat(vacuumOut); !os.IsNotExist(err) {
		t.Fatalf("blocked VACUUM INTO created host file: %v", err)
	}
	_, okOut := probeSQL("SELECT body FROM notes WHERE id = 1", true)
	if okOut["ok"] != true {
		t.Fatalf("legitimate query after blocked attempts failed: %v", okOut)
	}

	// Shared legacy ownership: both preflight and execution deny and mutate nothing.
	createProjectForSQLiteTest(t, e, "shared-a")
	createProjectForSQLiteTest(t, e, "shared-b")
	shared := filepath.Join(dir, "shared.db")
	seedSQLiteLegacyDB(t, shared, "shared-value")
	sharedBefore, _ := os.ReadFile(shared)
	saveSQLiteConnectionForTest(t, e, "shared-a", "shared.db")
	saveSQLiteConnectionForTest(t, e, "shared-b", "shared.db")
	pfShared := e.apiCall(http.MethodPost, "/api/v1/db/test", `{"engine":"sqlite","database":"shared.db","projectId":"shared-a"}`, map[string]string{"Origin": issuer})
	if strings.Contains(readBody(pfShared), `"ok":true`) {
		t.Fatal("shared legacy preflight unexpectedly succeeded")
	}
	exShared := e.apiCall(http.MethodPost, "/api/v1/projects/shared-a/query", `{"sql":"SELECT body FROM notes","readOnly":true}`, map[string]string{"Origin": issuer})
	if strings.Contains(readBody(exShared), `"ok":true`) {
		t.Fatal("shared legacy execution unexpectedly succeeded")
	}
	if after, _ := os.ReadFile(shared); !bytes.Equal(after, sharedBefore) {
		t.Fatal("denied shared migration modified legacy file")
	}
	for _, project := range []string{"shared-a", "shared-b"} {
		if _, err := os.Stat(filepath.Join(dir, ".mawam-projects", project, "shared.db")); !os.IsNotExist(err) {
			t.Fatalf("denied shared migration created scoped file for %s", project)
		}
	}

	// Unowned legacy file: preflight/execution deny; no implicit claim or empty replacement.
	createProjectForSQLiteTest(t, e, "orphan-proj")
	orphan := filepath.Join(dir, "orphan.db")
	seedSQLiteLegacyDB(t, orphan, "orphan-value")
	saveSQLiteConnectionForTest(t, e, "orphan-proj", "other.db")
	pfOrphan := e.apiCall(http.MethodPost, "/api/v1/db/test", `{"engine":"sqlite","database":"orphan.db","projectId":"orphan-proj"}`, map[string]string{"Origin": issuer})
	if strings.Contains(readBody(pfOrphan), `"ok":true`) {
		t.Fatal("unowned legacy preflight unexpectedly succeeded")
	}
	if _, err := os.Stat(orphan); err != nil {
		t.Fatalf("unowned legacy file disappeared: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".mawam-projects", "orphan-proj", "orphan.db")); !os.IsNotExist(err) {
		t.Fatalf("unowned legacy was implicitly claimed: %v", err)
	}

	// Post-upgrade authenticated connection create/edit/delete cannot grant legacy ownership.
	createProjectForSQLiteTest(t, e, "post-upgrade-proj")
	postLegacy := filepath.Join(dir, "post-upgrade.db")
	seedSQLiteLegacyDB(t, postLegacy, "post-upgrade-value")
	postBefore, _ := os.ReadFile(postLegacy)
	saveSQLiteConnectionForTest(t, e, "post-upgrade-proj", "post-upgrade.db")
	pfPost := e.apiCall(http.MethodPost, "/api/v1/db/test", `{"engine":"sqlite","database":"post-upgrade.db","projectId":"post-upgrade-proj"}`, map[string]string{"Origin": issuer})
	if strings.Contains(readBody(pfPost), `"ok":true`) {
		t.Fatal("post-upgrade connection create granted legacy ownership")
	}
	exPost := e.apiCall(http.MethodPost, "/api/v1/projects/post-upgrade-proj/query", `{"sql":"SELECT body FROM notes","readOnly":true}`, map[string]string{"Origin": issuer})
	if strings.Contains(readBody(exPost), `"ok":true`) {
		t.Fatal("post-upgrade connection create authorized legacy execution")
	}
	if after, _ := os.ReadFile(postLegacy); !bytes.Equal(after, postBefore) {
		t.Fatal("denied post-upgrade ownership attempt modified legacy database")
	}
	if _, err := os.Stat(filepath.Join(dir, ".mawam-projects", "post-upgrade-proj", "post-upgrade.db")); !os.IsNotExist(err) {
		t.Fatalf("denied post-upgrade ownership attempt created scoped file: %v", err)
	}
	// Edit and delete of the post-upgrade connection still cannot grant ownership.
	saveSQLiteConnectionForTest(t, e, "post-upgrade-proj", "post-upgrade.db")
	if r := e.apiCall(http.MethodDelete, "/api/v1/projects/post-upgrade-proj/connection", "{}", map[string]string{"Origin": issuer}); r.StatusCode != http.StatusNoContent {
		t.Fatalf("delete post-upgrade connection: %d %s", r.StatusCode, readBody(r))
	}
	pfPost2 := e.apiCall(http.MethodPost, "/api/v1/db/test", `{"engine":"sqlite","database":"post-upgrade.db","projectId":"post-upgrade-proj"}`, map[string]string{"Origin": issuer})
	if strings.Contains(readBody(pfPost2), `"ok":true`) {
		t.Fatal("post-upgrade connection edit/delete granted legacy ownership")
	}
	_ = ctx
}
