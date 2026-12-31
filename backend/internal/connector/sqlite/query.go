package sqlite

import (
	"context"
	"database/sql"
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

// stripLeadingSQLComments returns SQL with leading whitespace, -- line comments, and /* */ block comments removed.
func stripLeadingSQLComments(s string) string {
	for {
		s = strings.TrimLeftFunc(s, unicode.IsSpace)
		if strings.HasPrefix(s, "--") {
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

func containsReturningClause(s string) bool {
	upper := strings.ToUpper(s)
	return strings.Contains(upper, " RETURNING ") || strings.Contains(upper, "\nRETURNING ") || strings.Contains(upper, "\tRETURNING ")
}

func queryReturnsRows(sqlText string) bool {
	head := strings.ToUpper(stripLeadingSQLComments(sqlText))
	for _, prefix := range []string{"SELECT", "WITH", "PRAGMA", "EXPLAIN", "VALUES"} {
		if strings.HasPrefix(head, prefix) && (len(head) == len(prefix) || !unicode.IsLetter(rune(head[len(prefix)]))) {
			return true
		}
	}
	return containsReturningClause(sqlText)
}

func (c *Connector) query(ctx context.Context, path string, fileExists bool, req projectdb.DataRequest) projectdb.DataResult {
	sqlText := strings.TrimSpace(req.SQL)
	if sqlText == "" {
		return dataFail("SQL query is empty.")
	}
	if len(req.SQL) > projectdb.MaxQueryLength {
		return dataFail("SQL query exceeds the %d-byte limit.", projectdb.MaxQueryLength)
	}
	if err := validateSQLiteSQLFileIsolation(req.SQL); err != nil {
		return dataFail("%s", err.Error())
	}
	if req.ReadOnly && !fileExists {
		return dataFail("The SQLite database file does not exist yet.")
	}

	mode := "rwc"
	if req.ReadOnly {
		mode = "ro"
	} else if fileExists {
		mode = "rw"
	}
	if !fileExists && mode == "rwc" {
		parentPath, parentErr := c.ensureDatabaseParent(path)
		if parentErr != nil {
			return dataFail("The database folder could not be created.")
		}
		path = parentPath
	}

	db, err := sql.Open(authorizedDriverName, fileURI(path, mode))
	if err != nil {
		return dataFail("The SQLite file cannot be opened.")
	}
	defer func() { _ = db.Close() }()
	db.SetMaxOpenConns(1)

	runCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	if req.ReadOnly {
		if _, err := db.ExecContext(runCtx, "PRAGMA query_only = ON"); err != nil {
			return dataFail("Could not enable read-only mode on SQLite.")
		}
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
		res, err := db.ExecContext(runCtx, req.SQL, args...)
		if err != nil {
			return dataFail("%s", err.Error())
		}
		affected, _ := res.RowsAffected()
		return projectdb.DataResult{
			OK:           true,
			Message:      fmtRowsAffected(affected),
			DurationMs:   time.Since(started).Milliseconds(),
			RowsAffected: affected,
			CommandTag:   "EXEC",
		}
	}

	rowsCursor, err := db.QueryContext(runCtx, req.SQL, args...)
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
		typ := ct.DatabaseTypeName()
		if typ == "" {
			typ = "text"
		}
		cols[i] = projectdb.ColumnInfo{
			Name:     ct.Name(),
			Type:     strings.ToLower(typ),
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
	msg := "Returned 0 rows."
	if len(outRows) == 1 {
		msg = "Returned 1 row."
	} else if len(outRows) > 1 {
		msg = strings.ReplaceAll("Returned N rows.", "N", fmtInt(len(outRows)))
	}
	if truncated {
		msg = strings.ReplaceAll("Returned first N rows (truncated).", "N", fmtInt(len(outRows)))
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

func fmtInt(n int) string {
	return fmtInt64(int64(n))
}

func fmtInt64(n int64) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

func fmtRowsAffected(n int64) string {
	if n == 1 {
		return "Statement executed (1 row affected)."
	}
	return "Statement executed (" + fmtInt64(n) + " rows affected)."
}
