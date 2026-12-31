package sqlite

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	sqlite3 "modernc.org/sqlite/lib"
)

func TestAuthorizerPolicyMatrix(t *testing.T) {
	denied := []struct {
		action         int
		a1, a2, a3, a4 string
	}{
		{sqlite3.SQLITE_ATTACH, "file", "", "x", ""},
		{sqlite3.SQLITE_DETACH, "victim", "", "", ""},
		{sqlite3.SQLITE_CREATE_VTABLE, "v", "", "", ""},
		{sqlite3.SQLITE_DROP_VTABLE, "v", "", "", ""},
		{sqlite3.SQLITE_PRAGMA, "temp_store_directory", "/tmp", "", ""},
		{sqlite3.SQLITE_PRAGMA, "writable_schema", "ON", "", ""},
		{sqlite3.SQLITE_PRAGMA, "database_list", "", "", ""},
		{sqlite3.SQLITE_PRAGMA, "query_only", "OFF", "", ""},
		{sqlite3.SQLITE_FUNCTION, "", "load_extension", "", ""},
		{sqlite3.SQLITE_FUNCTION, "", "readfile", "", ""},
		{sqlite3.SQLITE_FUNCTION, "", "writefile", "", ""},
		{sqlite3.SQLITE_FUNCTION, "", "fts3_tokenizer", "", ""},
		{sqlite3.SQLITE_READ, "sqlite_dbpage", "", "main", ""},
		{sqlite3.SQLITE_READ, "pragma_database_list", "", "main", ""},
		{sqlite3.SQLITE_COPY, "t", "", "main", ""},
		{999, "", "", "", ""},
	}
	for _, tc := range denied {
		if rc := authorizeSQLiteOperation(tc.action, tc.a1, tc.a2, tc.a3, tc.a4); rc != sqlite3.SQLITE_DENY {
			t.Errorf("action=%d args=%q,%q,%q,%q rc=%d want DENY", tc.action, tc.a1, tc.a2, tc.a3, tc.a4, rc)
		}
	}
	allowed := []struct {
		action         int
		a1, a2, a3, a4 string
	}{
		{sqlite3.SQLITE_SELECT, "", "", "", ""},
		{sqlite3.SQLITE_READ, "docs", "body", "main", ""},
		{sqlite3.SQLITE_INSERT, "docs", "", "main", ""},
		{sqlite3.SQLITE_UPDATE, "docs", "body", "main", ""},
		{sqlite3.SQLITE_DELETE, "docs", "", "main", ""},
		{sqlite3.SQLITE_CREATE_TABLE, "docs", "", "main", ""},
		{sqlite3.SQLITE_DROP_TABLE, "docs", "", "main", ""},
		{sqlite3.SQLITE_ALTER_TABLE, "main", "docs", "", ""},
		{sqlite3.SQLITE_TRANSACTION, "BEGIN", "", "", ""},
		{sqlite3.SQLITE_PRAGMA, "table_info", "docs", "", ""},
		{sqlite3.SQLITE_PRAGMA, "query_only", "ON", "", ""},
		{sqlite3.SQLITE_FUNCTION, "", "sqlite_version", "", ""},
		{sqlite3.SQLITE_RECURSIVE, "", "", "", ""},
	}
	for _, tc := range allowed {
		if rc := authorizeSQLiteOperation(tc.action, tc.a1, tc.a2, tc.a3, tc.a4); rc != sqlite3.SQLITE_OK {
			t.Errorf("action=%d args=%q,%q,%q,%q rc=%d want OK", tc.action, tc.a1, tc.a2, tc.a3, tc.a4, rc)
		}
	}
}

func TestAuthorizerEngineBlocksFileEscapeWithoutLexicalFilter(t *testing.T) {
	dir := t.TempDir()
	scopeDir := filepath.Join(dir, "scope")
	if err := os.MkdirAll(scopeDir, 0o750); err != nil {
		t.Fatal(err)
	}
	scopeDB := filepath.Join(scopeDir, "app.db")
	outside := filepath.Join(dir, "outside")
	if err := os.MkdirAll(outside, 0o750); err != nil {
		t.Fatal(err)
	}
	victimText := filepath.Join(outside, "victim.txt")
	if err := os.WriteFile(victimText, []byte("HOST_SECRET_CANARY"), 0o600); err != nil {
		t.Fatal(err)
	}
	victimDB := filepath.Join(outside, "victim.db")
	victimConn, err := sql.Open("sqlite", victimDB)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := victimConn.Exec("CREATE TABLE secrets (v TEXT); INSERT INTO secrets VALUES ('VICTIM_DB_CANARY');"); err != nil {
		t.Fatal(err)
	}
	_ = victimConn.Close()
	victimBefore, _ := os.ReadFile(victimDB)

	db, err := sql.Open(authorizedDriverName, fileURI(scopeDB, "rwc"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if _, err := db.Exec("CREATE TABLE docs (id INTEGER PRIMARY KEY, body TEXT); INSERT INTO docs VALUES (1, 'SCOPE_OK')"); err != nil {
		t.Fatal(err)
	}
	// Legitimate statements and introspection stay available.
	var body string
	if err := db.QueryRow("SELECT body FROM docs WHERE id = 1").Scan(&body); err != nil || body != "SCOPE_OK" {
		t.Fatalf("legitimate select failed: %q err=%v", body, err)
	}
	if err := db.QueryRow("SELECT count(*) FROM pragma_table_info('docs')").Scan(new(int)); err != nil {
		t.Fatalf("pragma table-valued introspection failed: %v", err)
	}
	rows, err := db.Query("PRAGMA table_info(docs)")
	if err != nil {
		t.Fatalf("PRAGMA table_info failed: %v", err)
	}
	for rows.Next() {
	}
	_ = rows.Close()
	if _, err := db.Exec("PRAGMA query_only = ON"); err != nil {
		t.Fatalf("internal query_only ON rejected: %v", err)
	}
	if _, err := db.Exec("PRAGMA query_only = OFF"); err == nil {
		t.Fatal("authorizer permitted disabling query_only")
	}
	vacuumOut := filepath.Join(outside, "vacuum.db")
	payloads := []string{
		"ATTACH DATABASE '" + strings.ReplaceAll(victimDB, "'", "''") + "' AS victim",
		"DETACH DATABASE main",
		"VACUUM INTO '" + strings.ReplaceAll(vacuumOut, "'", "''") + "'",
		"SELECT load_extension('x')",
		"SELECT readfile('" + strings.ReplaceAll(victimText, "'", "''") + "')",
		"SELECT writefile('" + strings.ReplaceAll(vacuumOut, "'", "''") + "', 'x')",
		"PRAGMA temp_store_directory = '" + strings.ReplaceAll(outside, "'", "''") + "'",
		"PRAGMA writable_schema = ON",
		"PRAGMA database_list",
		"SELECT * FROM pragma_database_list",
		"CREATE VIRTUAL TABLE v USING fts5(body)",
		"SELECT * FROM sqlite_dbpage",
	}
	for _, sqlText := range payloads {
		if _, err := db.Exec(sqlText); err == nil {
			t.Errorf("authorizer allowed file-access SQL: %q", sqlText)
		}
	}
	if _, err := db.Query("ATTACH DATABASE '" + strings.ReplaceAll(victimDB, "'", "''") + "' AS victim"); err == nil {
		t.Error("authorizer allowed ATTACH via query")
	}
	if got, _ := os.ReadFile(victimText); string(got) != "HOST_SECRET_CANARY" {
		t.Fatal("blocked SQL modified host text canary")
	}
	if got, _ := os.ReadFile(victimDB); string(got) != string(victimBefore) {
		t.Fatal("blocked SQL modified victim database")
	}
	if _, err := os.Stat(vacuumOut); !os.IsNotExist(err) {
		t.Fatalf("blocked VACUUM INTO created host file: %v", err)
	}
}
