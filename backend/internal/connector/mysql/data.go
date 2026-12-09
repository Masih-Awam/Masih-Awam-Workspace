package mysql

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
)

var editableTypes = []string{
	"varchar", "char", "text", "tinytext", "mediumtext", "longtext",
	"int", "integer", "tinyint", "smallint", "mediumint", "bigint",
	"decimal", "numeric", "float", "double", "bit",
	"date", "time", "datetime", "timestamp", "json",
}

type column struct {
	projectdb.ColumnInfo
	dataType string
}

func (c *Connector) Data(ctx context.Context, req projectdb.DataRequest) projectdb.DataResult {
	switch req.Action {
	case projectdb.ActionSchemas:
		return projectdb.DataResult{OK: true, Schemas: []string{}}
	case projectdb.ActionApply:
		return c.apply(ctx, req)
	case projectdb.ActionSync:
		return c.Sync(ctx, req)
	case projectdb.ActionRollback:
		return c.Rollback(ctx, req)
	case projectdb.ActionQuery:
		return c.Query(ctx, req)
	}

	db, _, failed := c.dial(ctx, req.Connection, false)
	if failed != nil {
		return dataFail("%s", failed.Message)
	}
	defer func() { _ = db.Close() }()

	runCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	cols, err := describe(runCtx, db, req.Connection.Database, req.Table)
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
		return list(runCtx, db, target, cols, req, hasID)
	case projectdb.ActionInsert, projectdb.ActionUpdate, projectdb.ActionDelete:
		if !hasID {
			return dataFail("This table has no Id column, so its rows are read-only.")
		}
		return change(runCtx, db, target, cols, req)
	}
	return dataFail("Unknown action.")
}

func (c *Connector) apply(ctx context.Context, req projectdb.DataRequest) projectdb.DataResult {
	db, _, failed := c.dial(ctx, req.Connection, false)
	if failed != nil {
		return dataFail("%s", failed.Message)
	}
	defer func() { _ = db.Close() }()

	existing, err := existingTables(ctx, db, req.Connection.Database)
	if err != nil {
		return dataFail("The existing tables could not be read.")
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
	if msg := runStatements(ctx, db, plan); msg != "" {
		return projectdb.DataResult{Message: msg, Statements: plan}
	}
	return projectdb.DataResult{OK: true, Applied: true, Message: fmt.Sprintf("Created %d table%s.", creates, plural(creates)), Statements: plan}
}

func existingTables(ctx context.Context, db *sql.DB, dbName string) (map[string]bool, error) {
	rows, err := db.QueryContext(ctx,
		"SELECT table_name FROM information_schema.tables WHERE table_schema = ?", dbName)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := map[string]bool{}
	for rows.Next() {
		var name string
		if rows.Scan(&name) == nil {
			out[name] = true
		}
	}
	return out, rows.Err()
}

func describe(ctx context.Context, db *sql.DB, dbName, table string) ([]column, error) {
	rows, err := db.QueryContext(ctx,
		"SELECT column_name, data_type, column_type, is_nullable, extra "+
			"FROM information_schema.columns WHERE table_schema = ? AND table_name = ? ORDER BY ordinal_position",
		dbName, table)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var cols []column
	for rows.Next() {
		var name, dataType, colType, nullable, extra string
		if err := rows.Scan(&name, &dataType, &colType, &nullable, &extra); err != nil {
			return nil, err
		}
		dt := strings.ToLower(dataType)
		auto := strings.Contains(strings.ToLower(extra), "auto_increment")
		cols = append(cols, column{
			dataType: dt,
			ColumnInfo: projectdb.ColumnInfo{
				Name:     name,
				Type:     strings.ToLower(colType),
				Nullable: strings.EqualFold(nullable, "YES"),
				ReadOnly: auto || !slices.Contains(editableTypes, dt),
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
		q, _ := ident(col.Name)
		names[i] = q
	}

	var params []any
	where := ""
	if term := strings.TrimSpace(req.Search); term != "" {
		like := "%" + likeEscaper.Replace(term) + "%"
		parts := make([]string, len(names))
		for i, n := range names {
			parts[i] = "CAST(" + n + " AS CHAR) LIKE ?"
			params = append(params, like)
		}
		where = " WHERE (" + strings.Join(parts, " OR ") + ")"
	}

	order := ""
	if hasID {
		order = "`Id`"
	}
	for i, col := range cols {
		if col.Name == req.Sort {
			order = names[i]
			if req.Desc {
				order += " DESC"
			}
			if hasID && col.Name != "Id" {
				order += ", `Id`"
			}
		}
	}
	if order == "" {
		order = names[0]
	}

	var total int64
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+target+where, params...).Scan(&total); err != nil {
		return dataFail("The rows could not be counted.")
	}

	querySQL := fmt.Sprintf("SELECT %s FROM %s%s ORDER BY %s LIMIT %d OFFSET %d",
		strings.Join(names, ", "), target, where, order, limit, offset)
	rowsCursor, err := db.QueryContext(ctx, querySQL, params...)
	if err != nil {
		return dataFail("The rows could not be read.")
	}
	defer func() { _ = rowsCursor.Close() }()

	infos := make([]projectdb.ColumnInfo, len(cols))
	for i, col := range cols {
		infos[i] = col.ColumnInfo
	}

	raw := make([]sql.NullString, len(cols))
	dest := make([]any, len(cols))
	for i := range raw {
		dest[i] = &raw[i]
	}

	var rows [][]*string
	for rowsCursor.Next() {
		if err := rowsCursor.Scan(dest...); err != nil {
			return dataFail("The rows could not be read.")
		}
		cells := make([]*string, len(raw))
		for i, cell := range raw {
			if cell.Valid {
				s := cell.String
				if cols[i].Type == "tinyint(1)" {
					switch s {
					case "1":
						s = "True"
					case "0":
						s = "False"
					}
				}
				cells[i] = &s
			}
		}
		rows = append(rows, cells)
	}

	return projectdb.DataResult{OK: true, Exists: true, Columns: infos, Writable: hasID, Rows: rows, Total: total}
}

var idPattern = regexp.MustCompile(`^[0-9]{1,18}$`)

func change(ctx context.Context, db *sql.DB, target string, cols []column, req projectdb.DataRequest) projectdb.DataResult {
	byName := map[string]column{}
	for _, col := range cols {
		byName[col.Name] = col
	}

	var names, placeholders, sets []string
	var params []any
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
		val := req.Values[name]
		q, _ := ident(name)
		isText := slices.Contains([]string{"varchar", "char", "text", "tinytext", "mediumtext", "longtext"}, col.dataType)
		if val == "" && (col.Nullable || !isText) {
			params = append(params, nil)
		} else if col.Type == "tinyint(1)" {
			switch val {
			case "True", "true", "1":
				params = append(params, 1)
			case "False", "false", "0":
				params = append(params, 0)
			default:
				params = append(params, val)
			}
		} else {
			params = append(params, val)
		}
		names = append(names, q)
		placeholders = append(placeholders, "?")
		sets = append(sets, q+" = ?")
	}

	switch req.Action {
	case projectdb.ActionInsert:
		if len(names) == 0 {
			res, err := db.ExecContext(ctx, "INSERT INTO "+target+" () VALUES ()")
			if err != nil {
				return dataFail("Could not insert row: %s", err.Error())
			}
			id, _ := res.LastInsertId()
			return projectdb.DataResult{OK: true, ID: fmt.Sprintf("%d", id), Message: "Row inserted."}
		}
		sqlStr := fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)", target, strings.Join(names, ", "), strings.Join(placeholders, ", "))
		res, err := db.ExecContext(ctx, sqlStr, params...)
		if err != nil {
			return dataFail("Could not insert row: %s", err.Error())
		}
		id, _ := res.LastInsertId()
		return projectdb.DataResult{OK: true, ID: fmt.Sprintf("%d", id), Message: "Row inserted."}
	case projectdb.ActionUpdate:
		if !idPattern.MatchString(req.ID) {
			return dataFail("Invalid row Id.")
		}
		if len(sets) == 0 {
			return dataFail("No columns to update.")
		}
		params = append(params, req.ID)
		sqlStr := fmt.Sprintf("UPDATE %s SET %s WHERE `Id` = ?", target, strings.Join(sets, ", "))
		if _, err := db.ExecContext(ctx, sqlStr, params...); err != nil {
			return dataFail("Could not update row: %s", err.Error())
		}
		return projectdb.DataResult{OK: true, ID: req.ID, Message: "Row updated."}
	case projectdb.ActionDelete:
		if !idPattern.MatchString(req.ID) {
			return dataFail("Invalid row Id.")
		}
		if _, err := db.ExecContext(ctx, "DELETE FROM "+target+" WHERE `Id` = ?", req.ID); err != nil {
			return dataFail("Could not delete row: %s", err.Error())
		}
		return projectdb.DataResult{OK: true, ID: req.ID, Message: "Row deleted."}
	}
	return dataFail("Unknown action.")
}

func dataFail(format string, args ...any) projectdb.DataResult {
	return projectdb.DataResult{Message: fmt.Sprintf(format, args...)}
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
