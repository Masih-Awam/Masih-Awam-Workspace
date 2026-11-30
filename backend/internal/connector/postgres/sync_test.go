package postgres

import (
	"context"
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
)

func TestBuildSyncPlanCreateAlterDropAndRollback(t *testing.T) {
	live := LiveState{
		Schemas: map[string]bool{"public": true, "billing": true, "old_schema": true},
		Tables: map[string]LiveTable{
			"billing.Invoice": {
				Schema: "billing",
				Name:   "Invoice",
				Columns: map[string]LiveColumn{
					"Id":     {Name: "Id", TypeSQL: "bigint", Nullable: false},
					"Number": {Name: "Number", TypeSQL: "character varying(20)", Nullable: true},
					"Legacy": {Name: "Legacy", TypeSQL: "text", Nullable: true},
				},
				FKs: map[string]LiveFK{},
			},
			"billing.Obsolete": {
				Schema:  "billing",
				Name:    "Obsolete",
				Columns: map[string]LiveColumn{"Id": {Name: "Id", TypeSQL: "bigint"}},
			},
		},
	}

	req := projectdb.DataRequest{
		Action:          projectdb.ActionSync,
		Schemas:         []string{"public", "billing", "analytics"},
		PreviousSchemas: []string{"public", "billing", "old_schema"},
		PreviousTables: []projectdb.Table{
			{Schema: "billing", Name: "Invoice"},
			{Schema: "billing", Name: "Obsolete"},
		},
		Tables: []projectdb.Table{
			{
				Schema: "billing",
				Name:   "Invoice",
				Columns: []projectdb.Column{
					{Name: "Number", Type: "text", Length: 50, Mandatory: true},
					{Name: "CustomerId", Type: "identifier", RefSchema: "analytics", RefTable: "Customer", DeleteRule: "protect"},
				},
			},
			{
				Schema: "analytics",
				Name:   "Customer",
				Columns: []projectdb.Column{
					{Name: "Name", Type: "text", Length: 100, Mandatory: true},
				},
			},
		},
	}

	plan, err := BuildSyncPlan(req, live)
	if err != nil {
		t.Fatalf("BuildSyncPlan failed: %v", err)
	}

	var actions []string
	var hasDestructive bool
	for _, s := range plan {
		actions = append(actions, s.Action)
		if s.Destructive {
			hasDestructive = true
		}
		if s.SQL == "" || s.DownSQL == "" {
			t.Errorf("statement missing SQL or DownSQL: %+v", s)
		}
	}
	if !hasDestructive {
		t.Fatal("expected destructive flag on drop column/table/schema")
	}
	joined := strings.Join(actions, ",")
	for _, want := range []string{"create schema", "create table", "alter column", "drop column", "add foreign key", "drop table", "drop schema"} {
		if !strings.Contains(joined, want) {
			t.Errorf("expected action %q in plan %q", want, joined)
		}
	}
}

func TestBuildSyncPlanDropsFKsBeforeDroppingTablesInSchema(t *testing.T) {
	live := LiveState{
		Schemas: map[string]bool{"public": true, "sales": true},
		Tables: map[string]LiveTable{
			"sales.Order": {
				Schema:  "sales",
				Name:    "Order",
				Columns: map[string]LiveColumn{"Id": {Name: "Id", TypeSQL: "bigint"}},
			},
			"sales.OrderLine": {
				Schema:  "sales",
				Name:    "OrderLine",
				Columns: map[string]LiveColumn{"Id": {Name: "Id", TypeSQL: "bigint"}, "OrderId": {Name: "OrderId", TypeSQL: "bigint"}},
				FKs: map[string]LiveFK{
					"OrderId": {Name: "OrderLine_OrderId_fkey", Column: "OrderId", RefSchema: "sales", RefTable: "Order", DeleteRule: "CASCADE"},
				},
			},
		},
	}

	req := projectdb.DataRequest{
		Action:          projectdb.ActionSync,
		Schemas:         []string{"public"},
		PreviousSchemas: []string{"public", "sales"},
		PreviousTables: []projectdb.Table{
			{Schema: "sales", Name: "Order"},
			{Schema: "sales", Name: "OrderLine"},
		},
		Tables: []projectdb.Table{},
	}

	plan, err := BuildSyncPlan(req, live)
	if err != nil {
		t.Fatalf("BuildSyncPlan failed: %v", err)
	}
	dropFKIdx, dropTableIdx, dropSchemaIdx := -1, -1, -1
	for i, s := range plan {
		if s.SQL == "" || s.DownSQL == "" {
			t.Errorf("missing SQL or DownSQL: %+v", s)
		}
		switch s.Action {
		case "drop foreign key":
			dropFKIdx = i
		case "drop table":
			if dropTableIdx == -1 {
				dropTableIdx = i
			}
		case "drop schema":
			dropSchemaIdx = i
		}
	}
	if dropFKIdx == -1 || dropTableIdx == -1 || dropSchemaIdx == -1 {
		t.Fatalf("expected drop foreign key, drop table, drop schema; got %+v", plan)
	}
	if !(dropFKIdx < dropTableIdx && dropTableIdx < dropSchemaIdx) {
		t.Fatalf("expected drop foreign key (%d) < drop table (%d) < drop schema (%d)", dropFKIdx, dropTableIdx, dropSchemaIdx)
	}
}

func TestLivePostgresSyncAndRollback(t *testing.T) {
	tester, req := realPostgres(t)
	ctx := context.Background()
	schema := "sync_" + strings.ToLower(strings.ReplaceAll(t.Name(), "/", "_"))

	t.Cleanup(func() {
		// Ensure cleanup even on failure.
		_ = tester.Sync(ctx, projectdb.DataRequest{
			Connection:      req,
			Schemas:         []string{"public"},
			PreviousSchemas: []string{"public", schema},
			PreviousTables:  []projectdb.Table{{Schema: schema, Name: "Orders"}},
		})
	})

	// 1. Create schema + table.
	res1 := tester.Sync(ctx, projectdb.DataRequest{
		Action:     projectdb.ActionSync,
		Connection: req,
		Schemas:    []string{"public", schema},
		Tables: []projectdb.Table{
			{Schema: schema, Name: "Orders", Columns: []projectdb.Column{{Name: "Code", Type: "text", Length: 20, Mandatory: true}}},
		},
	})
	if !res1.OK || !res1.Applied {
		t.Fatalf("step 1 sync failed: %+v", res1)
	}

	// 2. Add column.
	res2 := tester.Sync(ctx, projectdb.DataRequest{
		Action:          projectdb.ActionSync,
		Connection:      req,
		Schemas:         []string{"public", schema},
		PreviousSchemas: []string{"public", schema},
		PreviousTables: []projectdb.Table{
			{Schema: schema, Name: "Orders", Columns: []projectdb.Column{{Name: "Code", Type: "text", Length: 20, Mandatory: true}}},
		},
		Tables: []projectdb.Table{
			{Schema: schema, Name: "Orders", Columns: []projectdb.Column{
				{Name: "Code", Type: "text", Length: 20, Mandatory: true},
				{Name: "Total", Type: "integer"},
			}},
		},
	})
	if !res2.OK || !res2.Applied {
		t.Fatalf("step 2 sync failed: %+v", res2)
	}

	// 3. Rollback step 2, then rollback step 1.
	rb2 := tester.Rollback(ctx, projectdb.DataRequest{Action: projectdb.ActionRollback, Connection: req, RollbackStatements: res2.Statements})
	if !rb2.OK || !rb2.Applied {
		t.Fatalf("rollback 2 failed: %+v", rb2)
	}
	var rev1 []projectdb.Statement
	for i := len(res1.Statements) - 1; i >= 0; i-- {
		rev1 = append(rev1, res1.Statements[i])
	}
	rb1 := tester.Rollback(ctx, projectdb.DataRequest{Action: projectdb.ActionRollback, Connection: req, RollbackStatements: rev1})
	if !rb1.OK || !rb1.Applied {
		t.Fatalf("rollback 1 failed: %+v", rb1)
	}
}

func TestNormalizeDefaultExpr(t *testing.T) {
	eqCases := [][2]string{
		{"timezone('utc'::text, now())", "timezone('utc', now())"},
		{"'hello'::character varying", "'hello'"},
		{"'hello'::text", "'hello'"},
		{"'foo::text'::text", "'foo::text'"},
		{"'2025-01-15'::date", "'2025-01-15'"},
		{"'09:30:00'::time without time zone", "'09:30'"},
		{"'2025-01-15 09:30:00'::timestamp without time zone", "'2025-01-15 09:30'"},
		{"(-5)", "-5"},
		{"'-5'::integer", "-5"},
		{"'-5'::bigint", "-5"},
		{"'-3.14'::numeric", "-3.14"},
		{"TRUE", "true"},
	}
	for _, tc := range eqCases {
		gotA := normalizeDefaultExpr(tc[0])
		gotB := normalizeDefaultExpr(tc[1])
		if gotA != gotB {
			t.Errorf("normalizeDefaultExpr(%q) = %q, want == normalizeDefaultExpr(%q) = %q", tc[0], gotA, tc[1], gotB)
		}
	}

	if normalizeDefaultExpr("'Active'::text") == normalizeDefaultExpr("'active'") {
		t.Error("expected string literal case to be preserved")
	}
}

func TestLivePostgresSyncIdempotency(t *testing.T) {
	tester, req := realPostgres(t)
	ctx := context.Background()
	schema := "idem_" + strings.ToLower(strings.ReplaceAll(t.Name(), "/", "_"))
	cols := []projectdb.Column{
		{Name: "CreatedAt", Type: "dateTime", Mandatory: true, System: "audit"},
		{Name: "UpdatedAt", Type: "dateTime", Mandatory: true, System: "audit"},
		{Name: "Title", Type: "text", Length: 40, Default: "Draft"},
		{Name: "Delta", Type: "integer", Default: "-5"},
		{Name: "Rate", Type: "decimal", Default: "-3.25"},
		{Name: "IsActive", Type: "boolean", Default: "True"},
		{Name: "DueDate", Type: "date", Default: "2025-01-15"},
		{Name: "StartTime", Type: "time", Default: "09:30"},
		{Name: "ScheduledAt", Type: "dateTime", Default: "2025-01-15T09:30"},
	}
	tables := []projectdb.Table{{Schema: schema, Name: "AuditSample", Columns: cols}}

	t.Cleanup(func() {
		_ = tester.Sync(ctx, projectdb.DataRequest{
			Action:          projectdb.ActionSync,
			Connection:      req,
			Schemas:         []string{"public"},
			PreviousSchemas: []string{"public", schema},
			PreviousTables:  tables,
		})
	})

	res1 := tester.Sync(ctx, projectdb.DataRequest{
		Action:     projectdb.ActionSync,
		Connection: req,
		Schemas:    []string{"public", schema},
		Tables:     tables,
	})
	if !res1.OK || !res1.Applied {
		t.Fatalf("initial sync failed: %+v", res1)
	}

	res2 := tester.Sync(ctx, projectdb.DataRequest{
		Action:     projectdb.ActionSync,
		Connection: req,
		Schemas:    []string{"public", schema},
		Tables:     tables,
		DryRun:     true,
	})
	if !res2.OK {
		t.Fatalf("second dry-run sync failed: %+v", res2)
	}
	if len(res2.Statements) != 0 || res2.Message != "Database is already up to date." {
		t.Fatalf("expected 0 statements & up-to-date message on second sync, got msg=%q stmts=%+v", res2.Message, res2.Statements)
	}
}
