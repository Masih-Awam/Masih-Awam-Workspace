package postgres

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
)

// castable are the column types whose values can be written from text. The names are PostgreSQL's own type names
// (udt_name), so they are safe to put in a cast. Other types (enums, arrays, bytea) are shown but read-only.
var castable = []string{
	"varchar", "bpchar", "text", "int2", "int4", "int8", "numeric", "float4", "float8", "bool",
	"date", "time", "timetz", "timestamp", "timestamptz", "uuid", "json", "jsonb",
}

var textTypes = []string{"varchar", "bpchar", "text"}

type column struct {
	projectdb.ColumnInfo
	udt string
}

// Data runs one operation on a project's real database: describe a table, list or change its rows, or create tables.
// The table and column names are checked against the database's own catalog, values are bound parameters with an
// explicit cast, and nothing from the browser is put into SQL as text.
func (c *Connector) Data(ctx context.Context, req projectdb.DataRequest) projectdb.DataResult {
	if req.Connection.Engine != "postgres" {
		return dataFail("This connector only works with PostgreSQL.")
	}
	switch req.Action {
	case projectdb.ActionApply:
		res := c.Apply(ctx, projectdb.ApplyRequest{Connection: req.Connection, Schema: tableSchemaOrDefault(req.Schema), Tables: req.Tables, DryRun: req.DryRun})
		return projectdb.DataResult{OK: res.OK, Message: res.Message, Applied: res.Applied, Statements: res.Statements}
	case projectdb.ActionSync:
		return c.Sync(ctx, req)
	case projectdb.ActionRollback:
		return c.Rollback(ctx, req)
	case projectdb.ActionQuery:
		return c.Query(ctx, req)
	}

	conn, _, failed := c.dial(ctx, req.Connection)
	if failed != nil {
		return dataFail("%s", failed.Message)
	}
	defer func() { _ = conn.Close(context.Background()) }()
	runCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if _, err := conn.Exec(runCtx, "SET statement_timeout = '15s'").ReadAll(); err != nil {
		return dataFail("The database refused the session settings.")
	}

	schemas, err := listSchemas(runCtx, conn)
	if err != nil {
		return dataFail("Connected, but the schemas could not be read.")
	}
	if req.Action == projectdb.ActionSchemas {
		return projectdb.DataResult{OK: true, Schemas: schemas}
	}
	req.Schema = tableSchemaOrDefault(req.Schema)
	if !slices.Contains(schemas, req.Schema) {
		return dataFail("The schema %q is not one this user can use.", req.Schema)
	}
	cols, err := describe(runCtx, conn, req.Schema, req.Table)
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
		return dataFail("The table %q does not exist in the schema %q.", req.Table, req.Schema)
	}
	target, err := qualified(req.Schema, req.Table)
	if err != nil {
		return dataFail("%s.", upperFirst(err.Error()))
	}

	switch req.Action {
	case projectdb.ActionList:
		return list(runCtx, conn, target, cols, req, hasID)
	case projectdb.ActionInsert, projectdb.ActionUpdate, projectdb.ActionDelete:
		if !hasID {
			return dataFail("This table has no Id column, so its rows are read-only.")
		}
		return change(runCtx, conn, target, cols, req)
	}
	return dataFail("Unknown action.")
}

func dataFail(format string, args ...any) projectdb.DataResult {
	return projectdb.DataResult{Message: fmt.Sprintf(format, args...)}
}

// describe reads a table's columns. A table that does not exist, or that this user cannot see, has none.
func describe(ctx context.Context, conn *pgconn.PgConn, schema, table string) ([]column, error) {
	rr := conn.ExecParams(ctx,
		"SELECT column_name, udt_name, is_nullable, is_identity, coalesce(column_default, ''), data_type "+
			"FROM information_schema.columns WHERE table_schema = $1 AND table_name = $2 ORDER BY ordinal_position",
		[][]byte{[]byte(schema), []byte(table)}, nil, nil, nil).Read()
	if rr.Err != nil {
		return nil, rr.Err
	}
	cols := make([]column, 0, len(rr.Rows))
	for _, row := range rr.Rows {
		if len(row) != 6 {
			continue
		}
		udt, dataType := string(row[1]), string(row[5])
		generated := string(row[3]) == "YES" || strings.HasPrefix(string(row[4]), "nextval(")
		cols = append(cols, column{
			udt: udt,
			ColumnInfo: projectdb.ColumnInfo{
				Name:     string(row[0]),
				Type:     dataType,
				Nullable: string(row[2]) == "YES",
				ReadOnly: generated || !slices.Contains(castable, udt),
			},
		})
	}
	return cols, nil
}

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

func list(ctx context.Context, conn *pgconn.PgConn, target string, cols []column, req projectdb.DataRequest, hasID bool) projectdb.DataResult {
	limit := req.Limit
	if limit <= 0 {
		limit = 50
	}
	limit = min(limit, projectdb.MaxPageSize)
	offset := max(req.Offset, 0)

	names := make([]string, len(cols))
	for i, col := range cols {
		q, _ := ident(col.Name)
		names[i] = q
	}
	var params [][]byte
	where := ""
	if term := strings.TrimSpace(req.Search); term != "" {
		params = append(params, []byte("%"+likeEscaper.Replace(term)+"%"))
		parts := make([]string, len(names))
		for i, n := range names {
			parts[i] = n + "::text ILIKE $1"
		}
		where = " WHERE (" + strings.Join(parts, " OR ") + ")"
	}

	order := ""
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
	if order == "" {
		order = names[0]
	}

	count := conn.ExecParams(ctx, "SELECT count(*) FROM "+target+where, params, nil, nil, nil).Read()
	if count.Err != nil || len(count.Rows) != 1 {
		return dataFail("The rows could not be counted.")
	}
	total, _ := strconv.ParseInt(string(count.Rows[0][0]), 10, 64)

	sql := fmt.Sprintf("SELECT %s FROM %s%s ORDER BY %s LIMIT %d OFFSET %d", strings.Join(names, ", "), target, where, order, limit, offset)
	rr := conn.ExecParams(ctx, sql, params, nil, nil, nil).Read()
	if rr.Err != nil {
		return dataFail("The rows could not be read.")
	}
	infos := make([]projectdb.ColumnInfo, len(cols))
	for i, col := range cols {
		infos[i] = col.ColumnInfo
	}
	rows := make([][]*string, len(rr.Rows))
	for i, row := range rr.Rows {
		cells := make([]*string, len(row))
		for j, cell := range row {
			if cell != nil {
				text := string(cell)
				// PostgreSQL prints a boolean as t or f; the editor's own words are True and False.
				if cols[j].udt == "bool" {
					text = map[string]string{"t": "True", "f": "False"}[text]
				}
				cells[j] = &text
			}
		}
		rows[i] = cells
	}
	return projectdb.DataResult{OK: true, Exists: true, Columns: infos, Writable: hasID, Rows: rows, Total: total}
}

var idPattern = regexp.MustCompile(`^[0-9]{1,18}$`)

func change(ctx context.Context, conn *pgconn.PgConn, target string, cols []column, req projectdb.DataRequest) projectdb.DataResult {
	byName := map[string]column{}
	for _, col := range cols {
		byName[col.Name] = col
	}

	// Values become bound, cast parameters. Only columns that exist and may be written are accepted.
	var names, placeholders []string
	var params [][]byte
	var sets []string
	keys := make([]string, 0, len(req.Values))
	for k := range req.Values {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, name := range keys {
		col, ok := byName[name]
		if !ok || col.ReadOnly {
			return dataFail("The column %q cannot be written.", name)
		}
		value := req.Values[name]
		q, _ := ident(name)
		slot := fmt.Sprintf("$%d::%s", len(params)+1, col.udt)
		switch {
		case value == "" && (col.Nullable || !slices.Contains(textTypes, col.udt)):
			params = append(params, nil)
		default:
			params = append(params, []byte(value))
		}
		names, placeholders = append(names, q), append(placeholders, slot)
		sets = append(sets, q+" = "+slot)
	}

	var sql string
	switch req.Action {
	case projectdb.ActionInsert:
		if len(names) == 0 {
			sql = "INSERT INTO " + target + ` DEFAULT VALUES RETURNING "Id"`
		} else {
			sql = "INSERT INTO " + target + " (" + strings.Join(names, ", ") + ") VALUES (" + strings.Join(placeholders, ", ") + `) RETURNING "Id"`
		}
	case projectdb.ActionUpdate:
		if !idPattern.MatchString(req.ID) {
			return dataFail("That is not a valid row Id.")
		}
		if len(sets) == 0 {
			return dataFail("Nothing to change.")
		}
		params = append(params, []byte(req.ID))
		sql = fmt.Sprintf("UPDATE %s SET %s WHERE \"Id\" = $%d::int8", target, strings.Join(sets, ", "), len(params))
	case projectdb.ActionDelete:
		if !idPattern.MatchString(req.ID) {
			return dataFail("That is not a valid row Id.")
		}
		params = [][]byte{[]byte(req.ID)}
		sql = "DELETE FROM " + target + ` WHERE "Id" = $1::int8`
	}

	rr := conn.ExecParams(ctx, sql, params, nil, nil, nil).Read()
	if rr.Err != nil {
		return dataFail("%s", describeChangeError(rr.Err))
	}
	switch req.Action {
	case projectdb.ActionInsert:
		id := ""
		if len(rr.Rows) == 1 && len(rr.Rows[0]) == 1 {
			id = string(rr.Rows[0][0])
		}
		return projectdb.DataResult{OK: true, ID: id}
	default:
		if rr.CommandTag.RowsAffected() == 0 {
			return dataFail("That row no longer exists.")
		}
		return projectdb.DataResult{OK: true, ID: req.ID}
	}
}

// describeChangeError explains a refused change in terms of the person editing, not the server's raw text.
func describeChangeError(err error) string {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return "The change could not be made."
	}
	name := pgErr.ColumnName
	switch pgErr.Code {
	case "23502":
		return fmt.Sprintf("%s is required.", quoted(name, "A column"))
	case "23503":
		if strings.Contains(pgErr.Message, "update or delete on table") {
			return "Other rows still point to this row."
		}
		return "A reference points to a row that does not exist."
	case "23505":
		return "A row already has that value, and it must be unique."
	case "23514":
		return "A value does not meet the rule of its column."
	case "22001":
		return fmt.Sprintf("%s is too long.", quoted(name, "A text"))
	case "22003":
		return "A number is too large for its column."
	case "22P02", "22007", "22008", "22023":
		return "A value is not valid for its column type."
	case "42501":
		return "That user may not change this table."
	case "57014":
		return "The change took too long."
	}
	return "The database refused the change."
}

func quoted(name, fallback string) string {
	if name == "" {
		return fallback
	}
	return `"` + name + `"`
}
