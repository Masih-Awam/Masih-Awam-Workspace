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

// isReadOnlySQLStatement enforces read-only semantics before executing a query on MySQL/MariaDB,
// closing the implicit-commit loophole where DDL (CREATE/DROP/ALTER) breaks out of START TRANSACTION READ ONLY.
func isReadOnlySQLStatement(sqlText string) bool {
	if !queryReturnsRows(sqlText) {
		return false
	}
	var tokens []string
	var cur strings.Builder
	flush := func() {
		if cur.Len() > 0 {
			tokens = append(tokens, strings.ToUpper(cur.String()))
			cur.Reset()
		}
	}

	i := 0
	seenSemicolon := false
	for i < len(sqlText) {
		ch := sqlText[i]
		// Skip line comments (-- or #).
		if (ch == '-' && i+1 < len(sqlText) && sqlText[i+1] == '-') || ch == '#' {
			flush()
			for i < len(sqlText) && sqlText[i] != '\n' {
				i++
			}
			continue
		}
		// Skip block comments (/* ... */).
		if ch == '/' && i+1 < len(sqlText) && sqlText[i+1] == '*' {
			flush()
			if end := strings.Index(sqlText[i+2:], "*/"); end >= 0 {
				i += 2 + end + 2
			} else {
				return false
			}
			continue
		}
		// Skip quoted strings and backtick-quoted identifiers.
		if ch == '\'' || ch == '"' || ch == '`' {
			flush()
			if seenSemicolon {
				return false
			}
			quote := ch
			i++
			for i < len(sqlText) {
				if sqlText[i] == '\\' && quote != '`' && i+1 < len(sqlText) {
					i += 2
					continue
				}
				if sqlText[i] == quote {
					if i+1 < len(sqlText) && sqlText[i+1] == quote {
						i += 2
						continue
					}
					i++
					break
				}
				i++
			}
			continue
		}
		if ch == ';' {
			flush()
			seenSemicolon = true
			i++
			continue
		}
		if unicode.IsSpace(rune(ch)) {
			flush()
			i++
			continue
		}
		if seenSemicolon {
			return false
		}
		if unicode.IsLetter(rune(ch)) || unicode.IsDigit(rune(ch)) || ch == '_' {
			cur.WriteByte(ch)
		} else {
			flush()
		}
		i++
	}
	flush()

	for idx := 0; idx < len(tokens); idx++ {
		tok := tokens[idx]
		if tok == "FOR" && idx+1 < len(tokens) && (tokens[idx+1] == "UPDATE" || tokens[idx+1] == "SHARE") {
			return false
		}
		if tok == "INTO" && idx+1 < len(tokens) && (tokens[idx+1] == "OUTFILE" || tokens[idx+1] == "DUMPFILE") {
			return false
		}
		if tok == "LOCK" && idx+3 < len(tokens) && tokens[idx+1] == "IN" && tokens[idx+2] == "SHARE" && tokens[idx+3] == "MODE" {
			return false
		}
	}
	return true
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
		if !isReadOnlySQLStatement(sqlText) {
			return dataFail("Cannot execute write or DDL statement in a read-only query.")
		}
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
