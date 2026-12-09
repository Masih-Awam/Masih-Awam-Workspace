package mysql

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
)

func boundQueryRows(maxRows int) int {
	if maxRows <= 0 {
		return projectdb.DefaultQueryRows
	}
	return min(maxRows, projectdb.MaxQueryRows)
}

func stripLeadingSQLComments(s string) string {
	for {
		s = strings.TrimLeftFunc(s, unicode.IsSpace)
		if strings.HasPrefix(s, "--") || strings.HasPrefix(s, "#") {
			if idx := strings.IndexByte(s, '\n'); idx >= 0 {
				s = s[idx+1:]
				continue
			}
			return ""
		}
		if strings.HasPrefix(s, "/*") {
			if idx := strings.Index(s[2:], "*/"); idx >= 0 {
				s = s[2+idx+2:]
				continue
			}
			return ""
		}
		return s
	}
}

func queryReturnsRows(sqlText string) bool {
	head := strings.ToUpper(stripLeadingSQLComments(sqlText))
	for _, prefix := range []string{"SELECT", "WITH", "SHOW", "DESCRIBE", "DESC", "EXPLAIN", "VALUES"} {
		if strings.HasPrefix(head, prefix) && (len(head) == len(prefix) || !unicode.IsLetter(rune(head[len(prefix)]))) {
			return true
		}
	}
	return false
}

func (c *Connector) Query(ctx context.Context, req projectdb.DataRequest) projectdb.DataResult {
	sqlText := strings.TrimSpace(req.SQL)
	if sqlText == "" {
		return dataFail("SQL query is empty.")
	}
	if len(req.SQL) > projectdb.MaxQueryLength {
		return dataFail("SQL query exceeds the %d-byte limit.", projectdb.MaxQueryLength)
	}

	db, _, failed := c.dial(ctx, req.Connection, true)
	if failed != nil {
		return dataFail("%s", failed.Message)
	}
	defer func() { _ = db.Close() }()

	runCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	// Best-effort session timeout per engine.
	if c.engine == "mariadb" {
		_, _ = db.ExecContext(runCtx, "SET SESSION max_statement_time = 15")
	} else {
		_, _ = db.ExecContext(runCtx, "SET SESSION max_execution_time = 15000")
	}

	var queryable interface {
		QueryContext(context.Context, string, ...any) (*sql.Rows, error)
		ExecContext(context.Context, string, ...any) (sql.Result, error)
	} = db

	if req.ReadOnly {
		tx, err := db.BeginTx(runCtx, &sql.TxOptions{ReadOnly: true})
		if err != nil {
			return dataFail("Could not start a read-only transaction.")
		}
		defer func() { _ = tx.Rollback() }()
		queryable = tx
	}

	started := time.Now()
	maxRows := boundQueryRows(req.MaxRows)
	args := make([]any, len(req.Params))
	for i, p := range req.Params {
		if p != nil {
			args[i] = *p
		}
	}

	if !queryReturnsRows(sqlText) {
		res, err := queryable.ExecContext(runCtx, req.SQL, args...)
		if err != nil {
			return dataFail("%s", err.Error())
		}
		affected, _ := res.RowsAffected()
		return projectdb.DataResult{
			OK:           true,
			Message:      fmt.Sprintf("Statement executed (%d row%s affected).", affected, plural(int(affected))),
			DurationMs:   time.Since(started).Milliseconds(),
			RowsAffected: affected,
			CommandTag:   "EXEC",
		}
	}

	rowsCursor, err := queryable.QueryContext(runCtx, req.SQL, args...)
	if err != nil {
		return dataFail("%s", err.Error())
	}
	defer func() { _ = rowsCursor.Close() }()

	colTypes, err := rowsCursor.ColumnTypes()
	if err != nil {
		return dataFail("%s", err.Error())
	}
	cols := make([]projectdb.ColumnInfo, len(colTypes))
	for i, ct := range colTypes {
		typ := strings.ToLower(ct.DatabaseTypeName())
		if typ == "" {
			typ = "text"
		}
		cols[i] = projectdb.ColumnInfo{
			Name:     ct.Name(),
			Type:     typ,
			Nullable: true,
			ReadOnly: true,
		}
	}

	var (
		outRows      [][]*string
		truncated    bool
		payloadBytes int
	)

	raw := make([]sql.NullString, len(cols))
	dest := make([]any, len(cols))
	for i := range raw {
		dest[i] = &raw[i]
	}

	for rowsCursor.Next() {
		if len(outRows) >= maxRows || payloadBytes >= projectdb.MaxQueryPayloadBytes {
			truncated = true
			break
		}
		if err := rowsCursor.Scan(dest...); err != nil {
			return dataFail("%s", err.Error())
		}
		row := make([]*string, len(raw))
		for i, cell := range raw {
			if cell.Valid {
				s := cell.String
				payloadBytes += len(s) + 8
				row[i] = &s
			} else {
				payloadBytes += 4
			}
		}
		outRows = append(outRows, row)
	}
	if err := rowsCursor.Err(); err != nil && !truncated {
		return dataFail("%s", err.Error())
	}

	durationMs := time.Since(started).Milliseconds()
	msg := fmt.Sprintf("Returned %d row%s.", len(outRows), plural(len(outRows)))
	if truncated {
		msg = fmt.Sprintf("Returned first %d rows (truncated).", len(outRows))
	}
	return projectdb.DataResult{
		OK:         true,
		Message:    msg,
		Columns:    cols,
		Rows:       outRows,
		Total:      int64(len(outRows)),
		DurationMs: durationMs,
		Truncated:  truncated,
		CommandTag: "SELECT",
	}
}
