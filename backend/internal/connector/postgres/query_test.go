package postgres

import (
	"context"
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
)

func TestLivePostgresQuery(t *testing.T) {
	tester, conn := realPostgres(t)
	ctx := context.Background()

	// 1. Basic SELECT with readOnly = true.
	res := tester.Data(ctx, projectdb.DataRequest{
		Action:     projectdb.ActionQuery,
		Connection: conn,
		SQL:        "SELECT 1 AS num, 'hello'::text AS greeting, NULL::int AS empty_col",
		ReadOnly:   true,
	})
	if !res.OK {
		t.Fatalf("basic SELECT failed: %+v", res)
	}
	if len(res.Columns) != 3 || res.Columns[0].Name != "num" || res.Columns[1].Type != "text" {
		t.Fatalf("unexpected columns: %+v", res.Columns)
	}
	if len(res.Rows) != 1 || *res.Rows[0][0] != "1" || *res.Rows[0][1] != "hello" || res.Rows[0][2] != nil {
		t.Fatalf("unexpected rows: %+v", res.Rows)
	}

	// 2. ReadOnly blocks DDL / DML writes at the database transaction level against a real disposable table.
	t.Cleanup(func() {
		_ = tester.Data(ctx, projectdb.DataRequest{
			Action:     projectdb.ActionQuery,
			Connection: conn,
			SQL:        "DROP TABLE IF EXISTS public._ro_blocked_test",
			ReadOnly:   false,
		})
	})
	setup := tester.Data(ctx, projectdb.DataRequest{
		Action:     projectdb.ActionQuery,
		Connection: conn,
		SQL:        "CREATE TABLE IF NOT EXISTS public._ro_blocked_test (id int primary key, label text)",
		ReadOnly:   false,
	})
	if !setup.OK {
		t.Fatalf("setup disposable table failed: %+v", setup)
	}
	seed := tester.Data(ctx, projectdb.DataRequest{
		Action:     projectdb.ActionQuery,
		Connection: conn,
		SQL:        "INSERT INTO public._ro_blocked_test (id, label) VALUES (1, 'seed') ON CONFLICT (id) DO UPDATE SET label = 'seed'",
		ReadOnly:   false,
	})
	if !seed.OK {
		t.Fatalf("seed disposable table failed: %+v", seed)
	}

	for _, blocked := range []string{
		"CREATE TABLE public._ro_blocked_test_2 (id int)",
		"DROP TABLE public._ro_blocked_test",
		"ALTER TABLE public._ro_blocked_test ADD COLUMN x int",
		"INSERT INTO public._ro_blocked_test (id, label) VALUES (2, 'nope')",
		"UPDATE public._ro_blocked_test SET label = 'nope'",
		"DELETE FROM public._ro_blocked_test",
	} {
		roWrite := tester.Data(ctx, projectdb.DataRequest{
			Action:     projectdb.ActionQuery,
			Connection: conn,
			SQL:        blocked,
			ReadOnly:   true,
		})
		if roWrite.OK {
			t.Fatalf("expected %q to fail in read-only mode, got: %+v", blocked, roWrite)
		}
		if !strings.Contains(strings.ToLower(roWrite.Message), "read-only") {
			t.Fatalf("expected read-only error message for %q, got: %q", blocked, roWrite.Message)
		}
	}

	verifyData := tester.Data(ctx, projectdb.DataRequest{
		Action:     projectdb.ActionQuery,
		Connection: conn,
		SQL:        "SELECT id, label FROM public._ro_blocked_test ORDER BY id",
		ReadOnly:   true,
	})
	if !verifyData.OK || len(verifyData.Rows) != 1 || *verifyData.Rows[0][0] != "1" || *verifyData.Rows[0][1] != "seed" {
		t.Fatalf("expected _ro_blocked_test to remain unchanged with (1, 'seed'), got: %+v", verifyData)
	}
	verifyNoTable := tester.Data(ctx, projectdb.DataRequest{
		Action:     projectdb.ActionQuery,
		Connection: conn,
		SQL:        "SELECT to_regclass('public._ro_blocked_test_2')::text",
		ReadOnly:   true,
	})
	if !verifyNoTable.OK || len(verifyNoTable.Rows) != 1 || verifyNoTable.Rows[0][0] != nil {
		t.Fatalf("expected _ro_blocked_test_2 not to exist, got: %+v", verifyNoTable)
	}

	// 3. Row truncation cap.
	trunc := tester.Data(ctx, projectdb.DataRequest{
		Action:     projectdb.ActionQuery,
		Connection: conn,
		SQL:        "SELECT g FROM generate_series(1, 5) AS g",
		ReadOnly:   true,
		MaxRows:    2,
	})
	if !trunc.OK || !trunc.Truncated || len(trunc.Rows) != 2 {
		t.Fatalf("expected truncated 2 rows, got: ok=%v trunc=%v rows=%d msg=%q", trunc.OK, trunc.Truncated, len(trunc.Rows), trunc.Message)
	}

	// 4. EXPLAIN works in read-only mode.
	exp := tester.Data(ctx, projectdb.DataRequest{
		Action:     projectdb.ActionQuery,
		Connection: conn,
		SQL:        "EXPLAIN SELECT 1",
		ReadOnly:   true,
	})
	if !exp.OK || len(exp.Rows) == 0 {
		t.Fatalf("expected EXPLAIN rows, got: %+v", exp)
	}

	// 5. Syntax error reports position/message clearly.
	bad := tester.Data(ctx, projectdb.DataRequest{
		Action:     projectdb.ActionQuery,
		Connection: conn,
		SQL:        "SELEC * FROM nonexistent",
		ReadOnly:   true,
	})
	if bad.OK || bad.Message == "" {
		t.Fatalf("expected syntax error, got: %+v", bad)
	}

	// 6. Parameterized query prevents SQL injection.
	want := "hello"
	inj := "' OR '1'='1"
	pHit := tester.Data(ctx, projectdb.DataRequest{
		Action:     projectdb.ActionQuery,
		Connection: conn,
		SQL:        "SELECT $1::text AS greeting WHERE $1::text = 'hello'",
		Params:     []*string{&want},
		ReadOnly:   true,
	})
	if !pHit.OK || len(pHit.Rows) != 1 || *pHit.Rows[0][0] != "hello" {
		t.Fatalf("expected parameterized Postgres query to return 1 row, got: %+v", pHit)
	}
	pInj := tester.Data(ctx, projectdb.DataRequest{
		Action:     projectdb.ActionQuery,
		Connection: conn,
		SQL:        "SELECT $1::text AS greeting WHERE $1::text = 'hello'",
		Params:     []*string{&inj},
		ReadOnly:   true,
	})
	if !pInj.OK || len(pInj.Rows) != 0 {
		t.Fatalf("expected 0 rows for Postgres injection payload, got: %+v", pInj)
	}
}
