package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/glebarez/go-sqlite"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/connector/protocol"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
)

type sqlitePackagedEntry struct {
	name string
	path string
	args []string
}

func buildSQLitePackagedEntries(t *testing.T) []sqlitePackagedEntry {
	t.Helper()
	binDir := t.TempDir()
	mawamBin := filepath.Join(binDir, "mawam")
	if out, err := exec.Command("go", "build", "-o", mawamBin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build mawam: %v\n%s", err, out)
	}
	standalone := filepath.Join(binDir, "connector-sqlite")
	if out, err := exec.Command("go", "build", "-o", standalone, "../connector-sqlite").CombinedOutput(); err != nil {
		t.Fatalf("build connector-sqlite: %v\n%s", err, out)
	}
	return []sqlitePackagedEntry{
		{name: "packaged_builtin_mawam_connector", path: mawamBin, args: []string{"_connector", "sqlite"}},
		{name: "standalone_connector_sqlite", path: standalone},
	}
}

func runSQLitePackaged(t *testing.T, entry sqlitePackagedEntry, env []string, req protocol.Request) (protocol.Response, string, error) {
	t.Helper()
	raw, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(entry.path, entry.args...)
	cmd.Env = env
	cmd.Stdin = bytes.NewReader(raw)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	runErr := cmd.Run()
	if runErr != nil {
		return protocol.Response{}, stderr.String(), runErr
	}
	var resp protocol.Response
	if err := json.Unmarshal(stdout.Bytes(), &resp); err != nil {
		t.Fatalf("%s invalid protocol response %q: %v", entry.name, stdout.String(), err)
	}
	return resp, stderr.String(), nil
}

func TestReleasedSQLiteEntrypointsEnforceScopeAndSQLBoundary(t *testing.T) {
	for _, entry := range buildSQLitePackagedEntries(t) {
		t.Run(entry.name, func(t *testing.T) {
			root := t.TempDir()
			projectRoot := filepath.Join(root, "databases")
			scopeRoot := filepath.Join(projectRoot, ".mawam-projects", "project-a")
			if err := os.MkdirAll(scopeRoot, 0o750); err != nil {
				t.Fatal(err)
			}
			outside := filepath.Join(root, "outside")
			if err := os.MkdirAll(outside, 0o750); err != nil {
				t.Fatal(err)
			}
			victimText := filepath.Join(outside, "victim.txt")
			if err := os.WriteFile(victimText, []byte("HOST_SECRET_CANARY"), 0o600); err != nil {
				t.Fatal(err)
			}
			victimDB := filepath.Join(outside, "victim.db")
			fixture, err := sql.Open("sqlite", victimDB)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := fixture.Exec("CREATE TABLE secrets (v TEXT); INSERT INTO secrets VALUES ('VICTIM_DB_CANARY');"); err != nil {
				t.Fatal(err)
			}
			_ = fixture.Close()
			victimBefore, _ := os.ReadFile(victimDB)

			env := []string{
				"PROJECT_DB_DIR=" + projectRoot,
				"PROJECT_DB_HOSTS=",
				"PROJECT_DB_PROJECT=project-a",
				"PROJECT_DB_SCOPE_ROOT=" + scopeRoot,
			}
			conn := projectdb.Request{Engine: "sqlite", Database: "app.db"}
			applyResp, stderr, err := runSQLitePackaged(t, entry, env, protocol.Request{
				Op: "data", Data: &projectdb.DataRequest{
					Action:     projectdb.ActionApply,
					Connection: conn,
					Tables:     []projectdb.Table{{Name: "Items", Columns: []projectdb.Column{{Name: "Title", Type: "text", Mandatory: true}}}},
				},
			})
			if err != nil || applyResp.Data == nil || !applyResp.Data.OK {
				t.Fatalf("apply failed: err=%v resp=%+v stderr=%s", err, applyResp, stderr)
			}
			insertResp, stderr, err := runSQLitePackaged(t, entry, env, protocol.Request{
				Op: "data", Data: &projectdb.DataRequest{
					Action:     projectdb.ActionInsert,
					Connection: conn,
					Table:      "Items",
					Values:     map[string]string{"Title": "packaged-ok"},
				},
			})
			if err != nil || insertResp.Data == nil || !insertResp.Data.OK {
				t.Fatalf("insert failed: err=%v resp=%+v stderr=%s", err, insertResp, stderr)
			}
			queryResp, stderr, err := runSQLitePackaged(t, entry, env, protocol.Request{
				Op: "data", Data: &projectdb.DataRequest{
					Action: projectdb.ActionQuery, Connection: conn, ReadOnly: true,
					SQL: "SELECT Title FROM Items LIMIT 1",
				},
			})
			queryRaw, _ := json.Marshal(queryResp)
			if err != nil || queryResp.Data == nil || !queryResp.Data.OK || !strings.Contains(string(queryRaw), "packaged-ok") {
				t.Fatalf("legitimate query failed: err=%v resp=%+v stderr=%s", err, queryResp, stderr)
			}
			vacuumOut := filepath.Join(outside, "vacuum.db")
			payloads := []string{
				"ATTACH DATABASE '" + strings.ReplaceAll(victimDB, "'", "''") + "' AS victim",
				"VACUUM INTO '" + strings.ReplaceAll(vacuumOut, "'", "''") + "'",
				"SELECT load_extension('x')",
				"SELECT readfile('" + strings.ReplaceAll(victimText, "'", "''") + "')",
				"PRAGMA temp_store_directory = '" + strings.ReplaceAll(outside, "'", "''") + "'",
				"PRAGMA query_only = OFF",
				"CREATE VIRTUAL TABLE stolen USING fts5(body)",
				"SELECT * FROM sqlite_dbpage",
			}
			for _, sqlText := range payloads {
				resp, _, err := runSQLitePackaged(t, entry, env, protocol.Request{
					Op: "data", Data: &projectdb.DataRequest{
						Action: projectdb.ActionQuery, Connection: conn, ReadOnly: false, SQL: sqlText,
					},
				})
				if err != nil {
					t.Fatalf("payload %q process error: %v", sqlText, err)
				}
				if resp.Data == nil || resp.Data.OK {
					t.Fatalf("packaged entry allowed file-access SQL %q: %+v", sqlText, resp)
				}
			}
			if got, _ := os.ReadFile(victimText); string(got) != "HOST_SECRET_CANARY" {
				t.Fatal("packaged connector modified host text canary")
			}
			if got, _ := os.ReadFile(victimDB); string(got) != string(victimBefore) {
				t.Fatal("packaged connector modified victim database")
			}
			if _, err := os.Stat(vacuumOut); !os.IsNotExist(err) {
				t.Fatalf("packaged connector created host VACUUM output: %v", err)
			}
			// Confinement must be invoked by both shipped entrypoints: a bad scope root fails closed.
			badEnv := append([]string(nil), env...)
			for i := range badEnv {
				if strings.HasPrefix(badEnv[i], "PROJECT_DB_SCOPE_ROOT=") {
					badEnv[i] = "PROJECT_DB_SCOPE_ROOT=" + filepath.Join(root, "missing-scope")
				}
			}
			_, errOut, badErr := runSQLitePackaged(t, entry, badEnv, protocol.Request{
				Op: "data", Data: &projectdb.DataRequest{
					Action: projectdb.ActionQuery, Connection: conn, ReadOnly: true, SQL: "SELECT 1",
				},
			})
			if badErr == nil || !strings.Contains(errOut, "sqlite connector filesystem confinement failed") {
				t.Fatalf("bad scope root must fail closed at shared runner: err=%v stderr=%q", badErr, errOut)
			}
		})
	}
}
