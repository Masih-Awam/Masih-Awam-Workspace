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

const (
	lockTimeout      = "5s"
	statementTimeout = "30s"
)

func failApply(format string, args ...any) projectdb.ApplyResult {
	return projectdb.ApplyResult{Message: fmt.Sprintf(format, args...)}
}

// Apply plans, and unless DryRun is set, runs the CREATE statements for a project's tables in one transaction.
// It only ever creates: tables that already exist are skipped, and nothing is altered or dropped.
func (c *Connector) Apply(ctx context.Context, req projectdb.ApplyRequest) projectdb.ApplyResult {
	if req.Connection.Engine != "postgres" {
		return failApply("This connector only works with PostgreSQL.")
	}

	conn, _, failed := c.dial(ctx, req.Connection)
	if failed != nil {
		return projectdb.ApplyResult{Message: failed.Message}
	}
	defer func() { _ = conn.Close(context.Background()) }()

	// The schema must be one the server really has and the user may use, so the name never comes from a guess.
	schemas, err := listSchemas(ctx, conn)
	if err != nil {
		return failApply("Connected, but the schemas could not be read.")
	}
	if !slices.Contains(schemas, req.Schema) {
		return failApply("Pick one of the schemas the server listed. %q is not one of them.", req.Schema)
	}
	canCreate := conn.ExecParams(ctx, "SELECT has_schema_privilege(current_user, $1, 'CREATE')", [][]byte{[]byte(req.Schema)}, nil, nil, nil).Read()
	if canCreate.Err != nil || len(canCreate.Rows) != 1 || string(canCreate.Rows[0][0]) != "t" {
		return failApply("That user may not create tables in the schema %q.", req.Schema)
	}

	existing, err := existingRelations(ctx, conn, req.Schema)
	if err != nil {
		return failApply("The existing tables could not be read.")
	}
	plan, err := BuildPlan(req.Schema, req.Tables, existing)
	if err != nil {
		return failApply("%s.", upperFirst(err.Error()))
	}
	creates := 0
	for _, s := range plan {
		if s.Action == "create table" {
			creates++
		}
	}
	if creates == 0 {
		return projectdb.ApplyResult{OK: true, Message: "Every table already exists, so there is nothing to create.", Statements: plan}
	}
	if req.DryRun {
		return projectdb.ApplyResult{OK: true, Message: fmt.Sprintf("%d table%s will be created.", creates, plural(creates)), Statements: plan}
	}

	if msg := runInTransaction(ctx, conn, plan); msg != "" {
		return projectdb.ApplyResult{Message: msg, Statements: plan}
	}
	return projectdb.ApplyResult{OK: true, Applied: true, Message: fmt.Sprintf("Created %d table%s in the schema %q.", creates, plural(creates), req.Schema), Statements: plan}
}

// existingRelations lists every table, view and similar object of the schema, so a name is never reused.
func existingRelations(ctx context.Context, conn *pgconn.PgConn, schema string) (map[string]bool, error) {
	rr := conn.ExecParams(ctx,
		"SELECT c.relname FROM pg_catalog.pg_class c JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace "+
			"WHERE n.nspname = $1 AND c.relkind IN ('r','p','v','m','f')",
		[][]byte{[]byte(schema)}, nil, nil, nil).Read()
	if rr.Err != nil {
		return nil, rr.Err
	}
	names := make(map[string]bool, len(rr.Rows))
	for _, row := range rr.Rows {
		if len(row) == 1 {
			names[string(row[0])] = true
		}
	}
	return names, nil
}

// runInTransaction runs the plan's SQL all-or-nothing. It returns a message for the user on failure, "" on success.
func runInTransaction(ctx context.Context, conn *pgconn.PgConn, plan []projectdb.Statement) string {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	run := func(sql string) error {
		_, err := conn.Exec(ctx, sql).ReadAll()
		return err
	}
	if err := run("BEGIN"); err != nil {
		return "The database did not start a transaction."
	}
	rollback := func() { _ = run("ROLLBACK") }
	for _, setup := range []string{"SET LOCAL lock_timeout = '" + lockTimeout + "'", "SET LOCAL statement_timeout = '" + statementTimeout + "'"} {
		if err := run(setup); err != nil {
			rollback()
			return "The database refused the transaction settings."
		}
	}
	for _, s := range plan {
		if s.SQL == "" {
			continue
		}
		if err := run(s.SQL); err != nil {
			rollback()
			return describeApplyError(err, s)
		}
	}
	if err := run("COMMIT"); err != nil {
		rollback()
		return "The database could not save the changes, so nothing was created."
	}
	return ""
}

// describeApplyError explains a failed statement. For a DDL error the server's own message is the useful part
// ("type does not exist"), and the user holds these credentials, so it is shown after the table it concerns.
func describeApplyError(err error, s projectdb.Statement) string {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return fmt.Sprintf("Could not %s %q. Nothing was created.", s.Action, s.Table)
	}
	switch pgErr.Code {
	case "42501":
		return fmt.Sprintf("That user may not %s %q. Nothing was created.", s.Action, s.Table)
	case "42P07":
		return fmt.Sprintf("A table called %q appeared while this was running. Nothing was created; try again.", s.Table)
	case "55P03":
		return "The database is busy with other work on these tables. Nothing was created; try again."
	case "57014":
		return fmt.Sprintf("%q took too long. Nothing was created.", s.Table)
	}
	return fmt.Sprintf("The database refused to %s %q: %s. Nothing was created.", s.Action, s.Table, strings.TrimSuffix(pgErr.Message, "."))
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
