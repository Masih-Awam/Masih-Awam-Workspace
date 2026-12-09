package postgres

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
)

var pgOIDNames = map[uint32]string{
	16:   "bool",
	17:   "bytea",
	19:   "name",
	20:   "int8",
	21:   "int2",
	23:   "int4",
	25:   "text",
	26:   "oid",
	114:  "json",
	700:  "float4",
	701:  "float8",
	1000: "bool[]",
	1005: "int2[]",
	1007: "int4[]",
	1009: "text[]",
	1016: "int8[]",
	1042: "bpchar",
	1043: "varchar",
	1082: "date",
	1083: "time",
	1114: "timestamp",
	1184: "timestamptz",
	1186: "interval",
	1266: "timetz",
	1700: "numeric",
	2950: "uuid",
	3802: "jsonb",
}

func pgOIDTypeName(oid uint32) string {
	if name, ok := pgOIDNames[oid]; ok {
		return name
	}
	return fmt.Sprintf("oid:%d", oid)
}

func formatPgQueryError(err error) string {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return err.Error()
	}
	var parts []string
	msg := strings.TrimSpace(pgErr.Message)
	if msg == "" {
		msg = err.Error()
	}
	if pgErr.Position > 0 {
		parts = append(parts, fmt.Sprintf("%s (at position %d)", msg, pgErr.Position))
	} else {
		parts = append(parts, msg)
	}
	if detail := strings.TrimSpace(pgErr.Detail); detail != "" {
		parts = append(parts, "Detail: "+detail)
	}
	if hint := strings.TrimSpace(pgErr.Hint); hint != "" {
		parts = append(parts, "Hint: "+hint)
	}
	return strings.Join(parts, " — ")
}

func boundQueryRows(maxRows int) int {
	if maxRows <= 0 {
		return projectdb.DefaultQueryRows
	}
	return min(maxRows, projectdb.MaxQueryRows)
}

// Query executes an arbitrary SQL statement against the project's PostgreSQL database inside
// strict session guards (statement/lock timeouts, optional READ ONLY transaction, row & payload caps).
func (c *Connector) Query(ctx context.Context, req projectdb.DataRequest) projectdb.DataResult {
	sqlText := strings.TrimSpace(req.SQL)
	if sqlText == "" {
		return dataFail("SQL query is empty.")
	}
	if len(req.SQL) > projectdb.MaxQueryLength {
		return dataFail("SQL query exceeds the %d-byte limit.", projectdb.MaxQueryLength)
	}

	conn, _, failed := c.dial(ctx, req.Connection)
	if failed != nil {
		return dataFail("%s", failed.Message)
	}
	defer func() { _ = conn.Close(context.Background()) }()

	runCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	for _, setup := range []string{
		"SET statement_timeout = '15s'",
		"SET lock_timeout = '5s'",
		"SET application_name = 'masih-awam-sql-console'",
	} {
		if _, err := conn.Exec(runCtx, setup).ReadAll(); err != nil {
			return dataFail("The database refused the session settings.")
		}
	}

	if schema := strings.TrimSpace(req.Schema); schema != "" {
		schemas, err := listSchemas(runCtx, conn)
		if err != nil {
			return dataFail("Connected, but the schemas could not be read.")
		}
		if !slices.Contains(schemas, schema) {
			return dataFail("The schema %q is not one this user can use.", schema)
		}
		qSchema, err := ident(schema)
		if err != nil {
			return dataFail("%s.", upperFirst(err.Error()))
		}
		if _, err := conn.Exec(runCtx, "SET search_path TO "+qSchema+", public").ReadAll(); err != nil {
			return dataFail("Could not set search_path to %q.", schema)
		}
	}

	if req.ReadOnly {
		if _, err := conn.Exec(runCtx, "BEGIN TRANSACTION READ ONLY").ReadAll(); err != nil {
			return dataFail("Could not start a read-only transaction.")
		}
		defer func() {
			_, _ = conn.Exec(context.Background(), "ROLLBACK").ReadAll()
		}()
	}

	maxRows := boundQueryRows(req.MaxRows)
	started := time.Now()

	var (
		hasResultSet bool
		cols         []projectdb.ColumnInfo
		rows         [][]*string
		truncated    bool
		lastTag      string
		lastAffected int64
	)

	readResult := func(rr *pgconn.ResultReader) error {
		fields := rr.FieldDescriptions()
		if len(fields) == 0 {
			tag, err := rr.Close()
			if err != nil {
				return err
			}
			lastTag = tag.String()
			lastAffected = tag.RowsAffected()
			return nil
		}

		hasResultSet = true
		cols = make([]projectdb.ColumnInfo, len(fields))
		for i, f := range fields {
			cols[i] = projectdb.ColumnInfo{
				Name:     string(f.Name),
				Type:     pgOIDTypeName(f.DataTypeOID),
				Nullable: true,
				ReadOnly: true,
			}
		}
		rows = nil
		truncated = false
		payloadBytes := 0

		for rr.NextRow() {
			if len(rows) >= maxRows || payloadBytes >= projectdb.MaxQueryPayloadBytes {
				truncated = true
				break
			}
			vals := rr.Values()
			row := make([]*string, len(vals))
			for i, cell := range vals {
				if cell != nil {
					s := string(cell)
					payloadBytes += len(s) + 8
					row[i] = &s
				} else {
					payloadBytes += 4
				}
			}
			rows = append(rows, row)
		}
		tag, err := rr.Close()
		if err != nil && !truncated {
			return err
		}
		lastTag = tag.String()
		lastAffected = tag.RowsAffected()
		return nil
	}

	if len(req.Params) > 0 {
		paramBytes := make([][]byte, len(req.Params))
		for i, p := range req.Params {
			if p != nil {
				paramBytes[i] = []byte(*p)
			}
		}
		rr := conn.ExecParams(runCtx, req.SQL, paramBytes, nil, nil, nil)
		if err := readResult(rr); err != nil {
			return dataFail("%s", formatPgQueryError(err))
		}
	} else {
		mrr := conn.Exec(runCtx, req.SQL)
		for mrr.NextResult() {
			if err := readResult(mrr.ResultReader()); err != nil {
				_ = mrr.Close()
				return dataFail("%s", formatPgQueryError(err))
			}
		}
		if err := mrr.Close(); err != nil && !truncated {
			return dataFail("%s", formatPgQueryError(err))
		}
	}

	durationMs := time.Since(started).Milliseconds()
	if !hasResultSet {
		msg := "Statement executed."
		if lastTag != "" {
			msg = fmt.Sprintf("Executed (%s).", lastTag)
		}
		return projectdb.DataResult{
			OK:           true,
			Message:      msg,
			DurationMs:   durationMs,
			RowsAffected: lastAffected,
			CommandTag:   lastTag,
		}
	}

	msg := fmt.Sprintf("Returned %d row%s.", len(rows), plural(len(rows)))
	if truncated {
		msg = fmt.Sprintf("Returned first %d rows (truncated).", len(rows))
	}
	return projectdb.DataResult{
		OK:           true,
		Message:      msg,
		Columns:      cols,
		Rows:         rows,
		Total:        int64(len(rows)),
		DurationMs:   durationMs,
		RowsAffected: lastAffected,
		Truncated:    truncated,
		CommandTag:   lastTag,
	}
}
