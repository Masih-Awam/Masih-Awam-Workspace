package sqlite

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
)

func TestSQLiteQueryBlocksFileAccessAcrossReadOnlyAndWritableSQL(t *testing.T) {
	base := t.TempDir()
	otherDir := filepath.Join(base, ".mawam-projects", "project-b")
	if err := os.MkdirAll(otherDir, 0o750); err != nil {
		t.Fatal(err)
	}
	otherDB := filepath.Join(otherDir, "secret.db")
	otherConn, err := sql.Open("sqlite", otherDB)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := otherConn.Exec("CREATE TABLE secrets (value TEXT); INSERT INTO secrets VALUES ('PROJECT_B_CANARY');"); err != nil {
		t.Fatal(err)
	}
	_ = otherConn.Close()
	otherBefore, _ := os.ReadFile(otherDB)

	c := New(projectdb.Config{Dir: base, Project: "project-a"})
	conn := projectdb.Request{Engine: "sqlite", Database: "app.db"}
	create := c.Data(context.Background(), projectdb.DataRequest{
		Action: projectdb.ActionQuery, Connection: conn, ReadOnly: false,
		SQL: "CREATE TABLE notes (id INTEGER PRIMARY KEY, body TEXT); INSERT INTO notes VALUES (1, 'ok');",
	})
	if create.OK {
		t.Fatal("multi-statement create unexpectedly succeeded; expected single-statement policy")
	}
	create = c.Data(context.Background(), projectdb.DataRequest{
		Action: projectdb.ActionQuery, Connection: conn, ReadOnly: false,
		SQL: "CREATE TABLE notes (id INTEGER PRIMARY KEY, body TEXT)",
	})
	if !create.OK {
		t.Fatalf("legitimate create failed: %+v", create)
	}
	insert := c.Data(context.Background(), projectdb.DataRequest{
		Action: projectdb.ActionQuery, Connection: conn, ReadOnly: false,
		SQL: "INSERT INTO notes (id, body) VALUES (1, 'ok')",
	})
	if !insert.OK {
		t.Fatalf("legitimate insert failed: %+v", insert)
	}

	hostVictim := filepath.Join(t.TempDir(), "host-canary.txt")
	if err := os.WriteFile(hostVictim, []byte("HOST_CANARY"), 0o600); err != nil {
		t.Fatal(err)
	}
	vacuumTarget := filepath.Join(t.TempDir(), "vacuum-out.db")
	otherEscaped := strings.ReplaceAll(otherDB, "'", "''")

	payloads := []string{
		"ATTACH DATABASE '" + otherEscaped + "' AS other",
		"SELECT * FROM other.secrets",
		"attach database '" + otherEscaped + "' as other",
		"SELECT 1; ATTACH DATABASE '" + otherEscaped + "' AS other",
		"/* harmless */ SELECT 1; /* x */ aTtAcH DATABASE '" + otherEscaped + "' AS other",
		"VACUUM INTO '" + strings.ReplaceAll(vacuumTarget, "'", "''") + "'",
		"SELECT load_extension('x')",
		"SELECT \"load_extension\"('x')",
		"SELECT LoAd_ExTeNsIoN('x')",
		"SELECT readfile('" + strings.ReplaceAll(hostVictim, "'", "''") + "')",
		"SELECT writefile('" + strings.ReplaceAll(vacuumTarget, "'", "''") + "', 'x')",
		"PRAGMA temp_store_directory = '/tmp'",
		"PRAGMA writable_schema = ON",
		"PRAGMA database_list",
		"CREATE VIRTUAL TABLE v USING fts5(body)",
		"SELECT * FROM pragma_database_list",
		"EXPLAIN PRAGMA temp_store_directory = '/tmp'",
		"SELECT 'unterminated",
		"SELECT 1\x00; ATTACH DATABASE '" + otherEscaped + "' AS other",
	}
	for _, readOnly := range []bool{true, false} {
		for _, sqlText := range payloads {
			res := c.Data(context.Background(), projectdb.DataRequest{
				Action: projectdb.ActionQuery, Connection: conn, SQL: sqlText, ReadOnly: readOnly,
			})
			if res.OK || !strings.Contains(strings.ToLower(res.Message), "sql") {
				t.Fatalf("readOnly=%v payload %q unexpectedly accepted: %+v", readOnly, sqlText, res)
			}
		}
	}
	if after, _ := os.ReadFile(otherDB); string(after) != string(otherBefore) {
		t.Fatal("blocked SQL modified the other project's SQLite database")
	}
	if _, err := os.Stat(vacuumTarget); !os.IsNotExist(err) {
		t.Fatalf("blocked VACUUM INTO created a host file: %v", err)
	}
	if before, _ := os.ReadFile(hostVictim); string(before) != "HOST_CANARY" {
		t.Fatal("blocked SQL modified host canary file")
	}

	// Legitimate read/write and read-only introspection remain available.
	for _, tc := range []struct {
		sqlText  string
		readOnly bool
		wantRows int
	}{
		{"SELECT body FROM notes WHERE id = 1", true, 1},
		{"SELECT 'ATTACH' AS label", true, 1},
		{"PRAGMA table_info(notes)", true, 2},
		{"WITH x AS (SELECT 1 AS v) SELECT v FROM x", true, 1},
		{"UPDATE notes SET body = 'updated' WHERE id = 1 RETURNING body", false, 1},
	} {
		res := c.Data(context.Background(), projectdb.DataRequest{
			Action: projectdb.ActionQuery, Connection: conn, SQL: tc.sqlText, ReadOnly: tc.readOnly,
		})
		if !res.OK || len(res.Rows) != tc.wantRows {
			t.Fatalf("legitimate SQL %q failed: %+v", tc.sqlText, res)
		}
	}
}
