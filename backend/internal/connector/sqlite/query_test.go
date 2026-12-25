package sqlite

import (
	"context"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
)

func TestSQLiteQueryExecutionAndGuardrails(t *testing.T) {
	dir := t.TempDir()
	c := New(projectdb.Config{Dir: dir})
	ctx := context.Background()
	conn := projectdb.Request{Engine: "sqlite", Database: "console.db"}

	// 1. Create & populate table in read-write mode.
	createRes := c.Data(ctx, projectdb.DataRequest{
		Action:     projectdb.ActionQuery,
		Connection: conn,
		SQL:        `CREATE TABLE "Items" ("Id" INTEGER PRIMARY KEY, "Name" TEXT NOT NULL)`,
		ReadOnly:   false,
	})
	if !createRes.OK {
		t.Fatalf("create table failed: %+v", createRes)
	}

	insertRes := c.Data(ctx, projectdb.DataRequest{
		Action:     projectdb.ActionQuery,
		Connection: conn,
		SQL:        `INSERT INTO "Items" ("Name") VALUES ('Alpha'), ('Beta'), ('Gamma')`,
		ReadOnly:   false,
	})
	if !insertRes.OK || insertRes.RowsAffected != 3 {
		t.Fatalf("insert failed: %+v", insertRes)
	}

	// 2. ReadOnly blocks writes.
	roWrite := c.Data(ctx, projectdb.DataRequest{
		Action:     projectdb.ActionQuery,
		Connection: conn,
		SQL:        `INSERT INTO "Items" ("Name") VALUES ('Blocked')`,
		ReadOnly:   true,
	})
	if roWrite.OK {
		t.Fatalf("expected write to fail in read-only mode, got: %+v", roWrite)
	}

	// 3. Row truncation.
	sel := c.Data(ctx, projectdb.DataRequest{
		Action:     projectdb.ActionQuery,
		Connection: conn,
		SQL:        `SELECT "Id", "Name" FROM "Items" ORDER BY "Id"`,
		ReadOnly:   true,
		MaxRows:    2,
	})
	if !sel.OK || !sel.Truncated || len(sel.Rows) != 2 || len(sel.Columns) != 2 {
		t.Fatalf("unexpected truncated select result: %+v", sel)
	}

	// 4. EXPLAIN QUERY PLAN.
	exp := c.Data(ctx, projectdb.DataRequest{
		Action:     projectdb.ActionQuery,
		Connection: conn,
		SQL:        `EXPLAIN QUERY PLAN SELECT * FROM "Items"`,
		ReadOnly:   true,
	})
	if !exp.OK || len(exp.Rows) == 0 {
		t.Fatalf("expected EXPLAIN QUERY PLAN rows, got: %+v", exp)
	}

	// 5. Parameterized queries prevent SQL injection and match exact values.
	alpha := "Alpha"
	inj := "' OR '1'='1"
	paramHit := c.Data(ctx, projectdb.DataRequest{
		Action:     projectdb.ActionQuery,
		Connection: conn,
		SQL:        `SELECT "Id", "Name" FROM "Items" WHERE "Name" = ?`,
		Params:     []*string{&alpha},
		ReadOnly:   true,
	})
	if !paramHit.OK || len(paramHit.Rows) != 1 || *paramHit.Rows[0][1] != "Alpha" {
		t.Fatalf("expected 1 row for parameterized match, got: %+v", paramHit)
	}
	paramInj := c.Data(ctx, projectdb.DataRequest{
		Action:     projectdb.ActionQuery,
		Connection: conn,
		SQL:        `SELECT "Id", "Name" FROM "Items" WHERE "Name" = ?`,
		Params:     []*string{&inj},
		ReadOnly:   true,
	})
	if !paramInj.OK || len(paramInj.Rows) != 0 {
		t.Fatalf("expected 0 rows for injection payload, got: %+v", paramInj)
	}

	// 4. ReadOnly enforces engine-native blocks on DML, DDL, and sqlite_schema mutations
	for _, blocked := range []string{
		`INSERT INTO "Items" ("Name") VALUES ('Evil')`,
		`CREATE TABLE "Evil" ("Id" INTEGER)`,
		`DROP TABLE "Items"`,
		`UPDATE "Items" SET "Name" = 'Hacked'`,
		`DELETE FROM "Items"`,
	} {
		res := c.Data(ctx, projectdb.DataRequest{
			Action:     projectdb.ActionQuery,
			Connection: conn,
			SQL:        blocked,
			ReadOnly:   true,
		})
		if res.OK {
			t.Fatalf("expected ReadOnly to block %q, got OK: %+v", blocked, res)
		}
	}
}
