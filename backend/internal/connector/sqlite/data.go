package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
)

type column struct {
	projectdb.ColumnInfo
	kind string // integer, real, bool, text, blob
}

// Data runs one operation on a project's SQLite file: describe a table, list or change its rows, or create tables.
// Table names are checked against the file's own catalog, values are bound parameters converted by the column's
// type, and nothing from the browser is put into SQL as text.
func (c *Connector) Data(ctx context.Context, req projectdb.DataRequest) projectdb.DataResult {
	if req.Connection.Engine != "sqlite" {
		return dataFail("This connector only works with SQLite.")
	}
	path, problem := c.resolve(req.Connection.Database)
	if problem != "" {
		return dataFail("%s", problem)
	}
	_, statErr := os.Stat(path)
	fileExists := statErr == nil

	switch req.Action {
	case projectdb.ActionSchemas:
		return projectdb.DataResult{OK: true, Schemas: []string{}}
	case projectdb.ActionApply:
		return c.apply(ctx, path, fileExists, req)
	case projectdb.ActionSync:
		return c.sync(ctx, path, fileExists, req)
	case projectdb.ActionRollback:
		return c.rollback(ctx, path, fileExists, req)
	case projectdb.ActionQuery:
		return c.query(ctx, path, fileExists, req)
	}
	if !fileExists {
		// Nothing is created by looking: a file that is not there yet has no tables.
		if req.Action == projectdb.ActionTable {
			return projectdb.DataResult{OK: true}
		}
		return dataFail("The table %q does not exist yet.", req.Table)
	}
	db, err := sql.Open(authorizedDriverName, fileURI(path, "rw"))
	if err != nil {
		return dataFail("The file cannot be opened.")
	}
	defer func() { _ = db.Close() }()
	db.SetMaxOpenConns(1)
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	cols, err := describe(ctx, db, req.Table)
	if err != nil {
		return dataFail("The table could not be read.")
	}
	infos := make([]projectdb.ColumnInfo, len(cols))
	hasID := false
	for i, col := range cols {
		infos[i] = col.ColumnInfo
		hasID = hasID || col.Name == "Id"
	}
	if req.Action == projectdb.ActionTable {
		return projectdb.DataResult{OK: true, Exists: len(cols) > 0, Columns: infos, Writable: hasID}
	}
	if len(cols) == 0 {
		return dataFail("The table %q does not exist.", req.Table)
	}
	target, err := ident(req.Table)
	if err != nil {
		return dataFail("%s.", upperFirst(err.Error()))
	}
	switch req.Action {
	case projectdb.ActionList:
		return list(ctx, db, target, cols, req, hasID)
	case projectdb.ActionInsert, projectdb.ActionUpdate, projectdb.ActionDelete:
		if !hasID {
			return dataFail("This table has no Id column, so its rows are read-only.")
		}
		return change(ctx, db, target, cols, req)
	}
	return dataFail("Unknown action.")
}

func dataFail(format string, args ...any) projectdb.DataResult {
	return projectdb.DataResult{Message: fmt.Sprintf(format, args...)}
}

func fileURI(path, mode string) string {
	escaped := strings.NewReplacer("%", "%25", "?", "%3f", "#", "%23").Replace(path)
	return "file:" + escaped + "?mode=" + mode + "&_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=temp_store(memory)"
}

// kindOf decides how a declared type is read and written, following SQLite's own affinity rules.
func kindOf(declared string) string {
	t := strings.ToUpper(declared)
	switch {
	case strings.Contains(t, "BOOL"):
		return "bool"
	case strings.Contains(t, "INT"):
		return "integer"
	case strings.Contains(t, "CHAR"), strings.Contains(t, "CLOB"), strings.Contains(t, "TEXT"),
		strings.Contains(t, "DATE"), strings.Contains(t, "TIME"):
		return "text"
	case strings.Contains(t, "BLOB"):
		return "blob"
	}
	return "real" // REAL, FLOAT, DOUBLE, NUMERIC, DECIMAL, and anything else numeric
}

func describe(ctx context.Context, db *sql.DB, table string) ([]column, error) {
	// The name is matched against the catalog first, so only a real table name ever reaches the PRAGMA below.
	var name string
	err := db.QueryRowContext(ctx, "SELECT name FROM sqlite_master WHERE type IN ('table','view') AND name = ?", table).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	quoted, err := ident(name)
	if err != nil {
		return nil, nil
	}
	rows, err := db.QueryContext(ctx, "PRAGMA table_info("+quoted+")")
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var cols []column
	for rows.Next() {
		var cid, notnull, pk int
		var colName, typ string
		var dflt sql.NullString
		if err := rows.Scan(&cid, &colName, &typ, &notnull, &dflt, &pk); err != nil {
			return nil, err
		}
		kind := kindOf(typ)
		// A single INTEGER primary key is SQLite's rowid: the database fills it in.
		rowid := pk == 1 && strings.EqualFold(typ, "INTEGER")
		cols = append(cols, column{
			kind: kind,
			ColumnInfo: projectdb.ColumnInfo{
				Name:     colName,
				Type:     strings.ToLower(typ),
				Nullable: notnull == 0 && pk == 0,
				ReadOnly: rowid || kind == "blob",
			},
		})
	}
	return cols, rows.Err()
}

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

func list(ctx context.Context, db *sql.DB, target string, cols []column, req projectdb.DataRequest, hasID bool) projectdb.DataResult {
	limit := req.Limit
	if limit <= 0 {
		limit = 50
	}
	limit = min(limit, projectdb.MaxPageSize)
	offset := max(req.Offset, 0)

	names := make([]string, len(cols))
	for i, col := range cols {
		names[i], _ = ident(col.Name)
	}
	var args []any
	where := ""
	if term := strings.TrimSpace(req.Search); term != "" {
		parts := make([]string, len(names))
		for i, n := range names {
			parts[i] = "CAST(" + n + " AS TEXT) LIKE ? ESCAPE '\\'"
			args = append(args, "%"+likeEscaper.Replace(term)+"%")
		}
		where = " WHERE (" + strings.Join(parts, " OR ") + ")"
	}
	order := names[0]
	if hasID {
		order = `"Id"`
	}
	for i, col := range cols {
		if col.Name == req.Sort {
			order = names[i]
			if req.Desc {
				order += " DESC"
			}
			if hasID && col.Name != "Id" {
				order += `, "Id"`
			}
		}
	}

	var total int64
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM "+target+where, args...).Scan(&total); err != nil {
		return dataFail("The rows could not be counted.")
	}
	query := fmt.Sprintf("SELECT %s FROM %s%s ORDER BY %s LIMIT %d OFFSET %d", strings.Join(names, ", "), target, where, order, limit, offset)
	rs, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return dataFail("The rows could not be read.")
	}
	defer func() { _ = rs.Close() }()

	var rows [][]*string
	for rs.Next() {
		raw := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range raw {
			ptrs[i] = &raw[i]
		}
		if err := rs.Scan(ptrs...); err != nil {
			return dataFail("The rows could not be read.")
		}
		cells := make([]*string, len(cols))
		for i, v := range raw {
			cells[i] = render(v, cols[i].kind)
		}
		rows = append(rows, cells)
	}
	if rs.Err() != nil {
		return dataFail("The rows could not be read.")
	}
	infos := make([]projectdb.ColumnInfo, len(cols))
	for i, col := range cols {
		infos[i] = col.ColumnInfo
	}
	return projectdb.DataResult{OK: true, Exists: true, Columns: infos, Writable: hasID, Rows: rows, Total: total}
}

// render turns a stored value into the text the editor shows. A boolean is stored as 1 or 0.
func render(v any, kind string) *string {
	var text string
	switch x := v.(type) {
	case nil:
		return nil
	case []byte:
		text = string(x)
	case int64:
		text = strconv.FormatInt(x, 10)
		if kind == "bool" {
			text = map[bool]string{true: "True", false: "False"}[x != 0]
		}
	case float64:
		text = strconv.FormatFloat(x, 'f', -1, 64)
	case bool:
		text = map[bool]string{true: "True", false: "False"}[x]
	case time.Time:
		text = x.Format("2006-01-02 15:04:05")
	default:
		text = fmt.Sprint(x)
	}
	return &text
}

var idPattern = regexp.MustCompile(`^[0-9]{1,18}$`)

// convert turns the editor's text into a value of the column's kind. ok is false when the text does not fit.
func convert(col column, value string) (any, bool) {
	if value == "" {
		if col.Nullable || col.kind != "text" {
			return nil, true
		}
		return "", true
	}
	switch col.kind {
	case "integer":
		n, err := strconv.ParseInt(value, 10, 64)
		return n, err == nil
	case "real":
		f, err := strconv.ParseFloat(value, 64)
		return f, err == nil
	case "bool":
		switch strings.ToLower(value) {
		case "true", "t", "1":
			return int64(1), true
		case "false", "f", "0":
			return int64(0), true
		}
		return nil, false
	}
	return value, !strings.ContainsRune(value, 0)
}

func change(ctx context.Context, db *sql.DB, target string, cols []column, req projectdb.DataRequest) projectdb.DataResult {
	byName := map[string]column{}
	for _, col := range cols {
		byName[col.Name] = col
	}
	keys := make([]string, 0, len(req.Values))
	for k := range req.Values {
		keys = append(keys, k)
	}
	slices.Sort(keys)

	var names, marks, sets []string
	var args []any
	for _, name := range keys {
		col, ok := byName[name]
		if !ok || col.ReadOnly {
			return dataFail("The column %q cannot be written.", name)
		}
		v, ok := convert(col, req.Values[name])
		if !ok {
			return dataFail("A value is not valid for its column type.")
		}
		q, _ := ident(name)
		names, marks, sets, args = append(names, q), append(marks, "?"), append(sets, q+" = ?"), append(args, v)
	}

	var query string
	switch req.Action {
	case projectdb.ActionInsert:
		if len(names) == 0 {
			query = "INSERT INTO " + target + " DEFAULT VALUES"
		} else {
			query = "INSERT INTO " + target + " (" + strings.Join(names, ", ") + ") VALUES (" + strings.Join(marks, ", ") + ")"
		}
	case projectdb.ActionUpdate:
		if !idPattern.MatchString(req.ID) {
			return dataFail("That is not a valid row Id.")
		}
		if len(sets) == 0 {
			return dataFail("Nothing to change.")
		}
		id, _ := strconv.ParseInt(req.ID, 10, 64)
		args = append(args, id)
		query = "UPDATE " + target + " SET " + strings.Join(sets, ", ") + ` WHERE "Id" = ?`
	case projectdb.ActionDelete:
		if !idPattern.MatchString(req.ID) {
			return dataFail("That is not a valid row Id.")
		}
		id, _ := strconv.ParseInt(req.ID, 10, 64)
		args = []any{id}
		query = "DELETE FROM " + target + ` WHERE "Id" = ?`
	}
	res, err := db.ExecContext(ctx, query, args...)
	if err != nil {
		return dataFail("%s", describeChangeError(err))
	}
	if req.Action == projectdb.ActionInsert {
		id, _ := res.LastInsertId()
		return projectdb.DataResult{OK: true, ID: strconv.FormatInt(id, 10)}
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return dataFail("That row no longer exists.")
	}
	return projectdb.DataResult{OK: true, ID: req.ID}
}

var notNull = regexp.MustCompile(`NOT NULL constraint failed: [^.]+\.(.+)`)

// describeChangeError explains a refused change in terms of the person editing, not the engine's raw text.
func describeChangeError(err error) string {
	text := err.Error()
	switch {
	case strings.Contains(text, "NOT NULL constraint failed"):
		if m := notNull.FindStringSubmatch(text); m != nil {
			return fmt.Sprintf("%q is required.", strings.TrimSpace(strings.Split(m[1], " ")[0]))
		}
		return "A required value is missing."
	case strings.Contains(text, "FOREIGN KEY constraint failed"):
		return "A reference points to a row that does not exist, or other rows still point to this row."
	case strings.Contains(text, "UNIQUE constraint failed"):
		return "A row already has that value, and it must be unique."
	case strings.Contains(text, "CHECK constraint failed"):
		return "A value does not meet the rule of its column."
	case strings.Contains(text, "datatype mismatch"):
		return "A value is not valid for its column type."
	case strings.Contains(text, "readonly"), strings.Contains(text, "read-only"):
		return "The database file is read-only."
	}
	return "The database refused the change."
}

// apply previews or creates the project's tables. A preview never creates the file; a real run creates it (the
// first run of a project does) and everything happens in one transaction.
func (c *Connector) apply(ctx context.Context, path string, fileExists bool, req projectdb.DataRequest) projectdb.DataResult {
	existing := map[string]bool{}
	var db *sql.DB
	if fileExists {
		var err error
		if db, err = sql.Open(authorizedDriverName, fileURI(path, "rw")); err != nil {
			return dataFail("The file cannot be opened.")
		}
		defer func() { _ = db.Close() }()
		db.SetMaxOpenConns(1)
		rows, err := db.QueryContext(ctx, "SELECT name FROM sqlite_master WHERE type IN ('table','view')")
		if err != nil {
			return dataFail("That file is not a SQLite database.")
		}
		for rows.Next() {
			var name string
			if rows.Scan(&name) == nil {
				existing[name] = true
			}
		}
		_ = rows.Close()
	}
	plan, err := BuildPlan(req.Tables, existing)
	if err != nil {
		return dataFail("%s.", upperFirst(err.Error()))
	}
	creates := 0
	for _, s := range plan {
		if s.Action == "create table" {
			creates++
		}
	}
	if creates == 0 {
		return projectdb.DataResult{OK: true, Message: "Every table already exists, so there is nothing to create.", Statements: plan}
	}
	if req.DryRun {
		return projectdb.DataResult{OK: true, Message: fmt.Sprintf("%d table%s will be created.", creates, plural(creates)), Statements: plan}
	}
	if !fileExists {
		path, err = c.ensureDatabaseParent(path)
		if err != nil {
			return dataFail("The database folder could not be created safely.")
		}
		if db, err = sql.Open(authorizedDriverName, fileURI(path, "rwc")); err != nil {
			return dataFail("The file cannot be created.")
		}
		defer func() { _ = db.Close() }()
		db.SetMaxOpenConns(1)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return projectdb.DataResult{Message: "The database did not start a transaction.", Statements: plan}
	}
	for _, s := range plan {
		if s.SQL == "" {
			continue
		}
		if _, err := tx.ExecContext(ctx, s.SQL); err != nil {
			_ = tx.Rollback()
			return projectdb.DataResult{Message: fmt.Sprintf("The database refused to create %q. Nothing was created.", s.Table), Statements: plan}
		}
	}
	if err := tx.Commit(); err != nil {
		return projectdb.DataResult{Message: "The database could not save the changes, so nothing was created.", Statements: plan}
	}
	return projectdb.DataResult{OK: true, Applied: true, Message: fmt.Sprintf("Created %d table%s.", creates, plural(creates)), Statements: plan}
}

func (c *Connector) sync(ctx context.Context, path string, fileExists bool, req projectdb.DataRequest) projectdb.DataResult {
	existing := map[string]bool{}
	var db *sql.DB
	if fileExists {
		var err error
		if db, err = sql.Open(authorizedDriverName, fileURI(path, "rw")); err != nil {
			return dataFail("The file cannot be opened.")
		}
		defer func() { _ = db.Close() }()
		db.SetMaxOpenConns(1)
		rows, err := db.QueryContext(ctx, "SELECT name FROM sqlite_master WHERE type IN ('table','view')")
		if err != nil {
			return dataFail("That file is not a SQLite database.")
		}
		for rows.Next() {
			var name string
			if rows.Scan(&name) == nil {
				existing[name] = true
			}
		}
		_ = rows.Close()
	}

	var plan []projectdb.Statement
	if len(req.Tables) > 0 {
		createPlan, err := BuildPlan(req.Tables, existing)
		if err != nil {
			return dataFail("%s.", upperFirst(err.Error()))
		}
		for _, s := range createPlan {
			if s.Action == "create table" {
				tIdent, _ := ident(s.Table)
				s.DownSQL = "DROP TABLE IF EXISTS " + tIdent
				plan = append(plan, s)
			}
		}
	}

	if fileExists && db != nil {
		desiredNames := map[string]bool{}
		for _, t := range req.Tables {
			desiredNames[strings.ToLower(t.Name)] = true
			if !existing[t.Name] {
				continue
			}
			liveCols, err := describe(ctx, db, t.Name)
			if err != nil {
				return dataFail("The table %q could not be read.", t.Name)
			}
			hasCol := map[string]bool{}
			for _, lc := range liveCols {
				hasCol[lc.Name] = true
			}
			tIdent, err := ident(t.Name)
			if err != nil {
				return dataFail("%s.", upperFirst(err.Error()))
			}
			for _, col := range t.Columns {
				if hasCol[col.Name] {
					continue
				}
				cIdent, err := ident(col.Name)
				if err != nil {
					return dataFail("%s.", upperFirst(err.Error()))
				}
				typ, err := sqlType(col)
				if err != nil {
					return dataFail("%s.", upperFirst(err.Error()))
				}
				def := cIdent + " " + typ
				if col.Mandatory && col.Default == "" {
					return dataFail("Column %q of %q needs a default value to be added to an existing SQLite table.", col.Name, t.Name)
				}
				if col.Default != "" {
					lit, err := projectdb.Literal(col, "1", "0")
					if err != nil {
						return dataFail("%s.", upperFirst(err.Error()))
					}
					if lit != "" {
						def += " DEFAULT " + lit
					}
				}
				if col.Mandatory {
					def += " NOT NULL"
				}
				plan = append(plan, projectdb.Statement{
					Table:   t.Name,
					Action:  "add column",
					SQL:     fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s", tIdent, def),
					DownSQL: fmt.Sprintf("ALTER TABLE %s DROP COLUMN %s", tIdent, cIdent),
				})
			}
		}
		for _, pt := range req.PreviousTables {
			if desiredNames[strings.ToLower(pt.Name)] || !existing[pt.Name] {
				continue
			}
			tIdent, err := ident(pt.Name)
			if err != nil {
				continue
			}
			downPlan, _ := BuildPlan([]projectdb.Table{pt}, map[string]bool{})
			downSQL := ""
			if len(downPlan) > 0 {
				downSQL = downPlan[0].SQL
			}
			plan = append(plan, projectdb.Statement{
				Table:       pt.Name,
				Action:      "drop table",
				Destructive: true,
				SQL:         "DROP TABLE " + tIdent,
				DownSQL:     downSQL,
			})
		}
	}

	if len(plan) == 0 {
		return projectdb.DataResult{OK: true, Message: "Database is already up to date.", Statements: plan}
	}
	actualFP := projectdb.ComputePlanFingerprint("sqlite", plan)
	if req.DryRun {
		return projectdb.DataResult{OK: true, PlanFingerprint: actualFP, Message: fmt.Sprintf("%d schema change%s planned.", len(plan), plural(len(plan))), Statements: plan}
	}
	if req.ExpectedPlanFingerprint != "" && actualFP != req.ExpectedPlanFingerprint {
		return projectdb.DataResult{
			OK:              false,
			Applied:         false,
			PlanMismatch:    true,
			PlanFingerprint: actualFP,
			Statements:      plan,
			Message:         "Migration plan changed since preview; no DDL executed.",
		}
	}
	if !fileExists {
		var err error
		path, err = c.ensureDatabaseParent(path)
		if err != nil {
			return dataFail("The database folder could not be created safely.")
		}
		if db, err = sql.Open(authorizedDriverName, fileURI(path, "rwc")); err != nil {
			return dataFail("The file cannot be created.")
		}
		defer func() { _ = db.Close() }()
		db.SetMaxOpenConns(1)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return sqliteSchemaTransactionFailure(err, plan)
	}
	for _, s := range plan {
		if _, err := tx.ExecContext(ctx, s.SQL); err != nil {
			_ = tx.Rollback()
			return projectdb.DataResult{Message: fmt.Sprintf("The database refused to %s %q.", s.Action, s.Table), Statements: plan}
		}
	}
	if err := tx.Commit(); err != nil {
		return projectdb.DataResult{Message: "The database could not save the changes, so nothing was applied.", Statements: plan}
	}
	return projectdb.DataResult{OK: true, Applied: true, Message: fmt.Sprintf("Applied %d schema change%s.", len(plan), plural(len(plan))), Statements: plan}
}

type sqliteCodedError interface {
	error
	Code() int
}

// sqliteSchemaTransactionFailure returns only a classified SQLite error code
// and safe explanation. Driver error strings can contain filesystem paths, so
// they are not copied into the response or migration journal.
func sqliteSchemaTransactionFailure(err error, plan []projectdb.Statement) projectdb.DataResult {
	cause := "the database driver rejected the transaction"
	var coded sqliteCodedError
	if errors.As(err, &coded) {
		code := coded.Code()
		primary := code & 0xff
		switch primary {
		case 1:
			cause = "SQLite reported a general error"
		case 5:
			cause = "the database is busy"
		case 6:
			cause = "the database is locked"
		case 7:
			cause = "SQLite could not allocate memory"
		case 8:
			cause = "the database is read-only"
		case 9:
			cause = "the operation was interrupted"
		case 10:
			cause = "a database I/O operation failed"
		case 11, 26:
			cause = "the database is corrupt or is not a SQLite database"
		case 13:
			cause = "the database is full"
		case 14:
			cause = "the database file could not be opened"
		default:
			cause = "SQLite reported an unclassified error"
		}
		return projectdb.DataResult{
			Message:    fmt.Sprintf("The database did not start a transaction (SQLite error code %d: %s).", code, cause),
			Statements: plan,
		}
	}
	if errors.Is(err, context.Canceled) {
		cause = "the request was cancelled"
	} else if errors.Is(err, context.DeadlineExceeded) {
		cause = "the transaction request timed out"
	} else if errors.Is(err, sql.ErrConnDone) {
		cause = "the database connection is unavailable"
	}
	return projectdb.DataResult{
		Message:    "The database did not start a transaction (" + cause + ").",
		Statements: plan,
	}
}

func (c *Connector) rollback(ctx context.Context, path string, fileExists bool, req projectdb.DataRequest) projectdb.DataResult {
	if !fileExists {
		return dataFail("The SQLite database file does not exist.")
	}
	if len(req.RollbackStatements) == 0 {
		return dataFail("There are no rollback statements to run.")
	}
	db, err := sql.Open(authorizedDriverName, fileURI(path, "rw"))
	if err != nil {
		return dataFail("The file cannot be opened.")
	}
	defer func() { _ = db.Close() }()
	db.SetMaxOpenConns(1)
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return dataFail("The database did not start a transaction.")
	}
	for _, s := range req.RollbackStatements {
		sqlText := strings.TrimSpace(s.DownSQL)
		if sqlText == "" {
			sqlText = strings.TrimSpace(s.SQL)
		}
		if sqlText == "" {
			continue
		}
		if _, err := tx.ExecContext(ctx, sqlText); err != nil {
			_ = tx.Rollback()
			return dataFail("Rollback failed on %q. Nothing was changed.", s.Table)
		}
	}
	if err := tx.Commit(); err != nil {
		return dataFail("The database could not save the rollback.")
	}
	return projectdb.DataResult{OK: true, Applied: true, Message: fmt.Sprintf("Rolled back %d statement%s.", len(req.RollbackStatements), plural(len(req.RollbackStatements)))}
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

func upperFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
