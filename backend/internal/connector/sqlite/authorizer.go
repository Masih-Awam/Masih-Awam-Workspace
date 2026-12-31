package sqlite

import (
	"strings"

	sqlite3 "modernc.org/sqlite/lib"

	sqlitedriver "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/connector/sqlite/sqlitedriver"
)

const authorizedDriverName = "mawam-sqlite"

func init() {
	sqlitedriver.RegisterAuthorizedDriver(authorizedDriverName, authorizeSQLiteOperation)
}

var allowedAuthorizerPragmas = map[string]bool{
	"table_info": true, "table_xinfo": true, "table_list": true, "index_list": true,
	"index_info": true, "index_xinfo": true, "foreign_key_list": true, "foreign_key_check": true,
	"integrity_check": true, "quick_check": true, "encoding": true, "user_version": true,
	"schema_version": true, "page_count": true, "page_size": true, "freelist_count": true,
	"compile_options": true, "function_list": true, "module_list": true, "pragma_list": true,
	"collation_list": true,
}

var forbiddenAuthorizerFunctions = map[string]bool{
	"load_extension": true, "readfile": true, "writefile": true, "edit": true,
	"fts3_tokenizer": true, "zipfile": true, "sqlite_dbpage": true, "sqlite_dbdata": true,
	"sqlite_dbtotal": true, "sqlite_rename_table": true, "sqlite_rename_column": true,
	"sqlite_rename_test": true, "sqlite_drop_column": true,
}

var forbiddenAuthorizerTables = map[string]bool{
	"sqlite_dbpage": true, "sqlite_dbdata": true, "sqlite_dbtotal": true,
	"zipfile": true, "fsdir": true, "dbstat": true,
}

// authorizeSQLiteOperation is the authoritative engine-level SQLite boundary.
// SQLite invokes it while compiling every statement on every connector
// connection (standalone and packaged/built-in). It denies attached databases,
// virtual tables, extension/file functions, unsafe pragmas, and access to
// file-oriented virtual tables regardless of whether the lexical SQL filter
// or OS confinement is present on this platform.
func authorizeSQLiteOperation(action int, arg1, arg2, arg3, arg4 string) int {
	allow := sqlite3.SQLITE_OK
	deny := sqlite3.SQLITE_DENY
	switch action {
	case sqlite3.SQLITE_SELECT, sqlite3.SQLITE_RECURSIVE,
		sqlite3.SQLITE_TRANSACTION, sqlite3.SQLITE_SAVEPOINT,
		sqlite3.SQLITE_ANALYZE, sqlite3.SQLITE_REINDEX,
		sqlite3.SQLITE_ALTER_TABLE:
		return allow
	case sqlite3.SQLITE_READ, sqlite3.SQLITE_INSERT, sqlite3.SQLITE_UPDATE, sqlite3.SQLITE_DELETE,
		sqlite3.SQLITE_CREATE_TABLE, sqlite3.SQLITE_CREATE_TEMP_TABLE,
		sqlite3.SQLITE_CREATE_INDEX, sqlite3.SQLITE_CREATE_TEMP_INDEX,
		sqlite3.SQLITE_CREATE_TRIGGER, sqlite3.SQLITE_CREATE_TEMP_TRIGGER,
		sqlite3.SQLITE_CREATE_VIEW, sqlite3.SQLITE_CREATE_TEMP_VIEW,
		sqlite3.SQLITE_DROP_TABLE, sqlite3.SQLITE_DROP_TEMP_TABLE,
		sqlite3.SQLITE_DROP_INDEX, sqlite3.SQLITE_DROP_TEMP_INDEX,
		sqlite3.SQLITE_DROP_TRIGGER, sqlite3.SQLITE_DROP_TEMP_TRIGGER,
		sqlite3.SQLITE_DROP_VIEW, sqlite3.SQLITE_DROP_TEMP_VIEW:
		name := strings.ToLower(strings.TrimSpace(arg1))
		if forbiddenAuthorizerTables[name] {
			return deny
		}
		if action == sqlite3.SQLITE_READ && strings.HasPrefix(name, "pragma_") {
			if !allowedAuthorizerPragmas[strings.TrimPrefix(name, "pragma_")] {
				return deny
			}
		}
		return allow
	case sqlite3.SQLITE_ATTACH, sqlite3.SQLITE_DETACH,
		sqlite3.SQLITE_CREATE_VTABLE, sqlite3.SQLITE_DROP_VTABLE:
		return deny
	case sqlite3.SQLITE_PRAGMA:
		name := strings.ToLower(strings.TrimSpace(arg1))
		if name == "query_only" {
			v := strings.ToUpper(strings.TrimSpace(arg2))
			if v == "ON" || v == "1" || v == "TRUE" {
				return allow
			}
			return deny
		}
		if allowedAuthorizerPragmas[name] {
			return allow
		}
		return deny
	case sqlite3.SQLITE_FUNCTION:
		name := strings.ToLower(strings.TrimSpace(arg2))
		if name == "" {
			name = strings.ToLower(strings.TrimSpace(arg1))
		}
		if forbiddenAuthorizerFunctions[name] {
			return deny
		}
		return allow
	default:
		return deny
	}
}
