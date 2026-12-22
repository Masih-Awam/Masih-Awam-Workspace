package postgres

import (
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
)

func TestPostgresPurePlanAndNormalizationHelpers(t *testing.T) {
	// validateSchemaName & desiredSchemaList
	if err := validateSchemaName("app_data"); err != nil {
		t.Fatalf("valid schema rejected: %v", err)
	}
	for _, reserved := range []string{"pg_catalog", "pg_temp_1", "information_schema", "bad\x00name"} {
		if err := validateSchemaName(reserved); err == nil {
			t.Fatalf("expected reserved/invalid schema %q to fail", reserved)
		}
	}
	schemas, err := desiredSchemaList(projectdb.DataRequest{})
	if err != nil || len(schemas) != 1 || schemas[0] != "public" {
		t.Fatalf("default desiredSchemaList failed: %+v err=%v", schemas, err)
	}
	if _, err := desiredSchemaList(projectdb.DataRequest{Schemas: []string{"pg_toast"}}); err == nil {
		t.Fatal("expected reserved schema error in desiredSchemaList")
	}

	// normalizePgType & hasBalancedOuterParens & normalizeDefaultExpr
	for in, want := range map[string]string{
		"character varying(50)":       "varchar(50)",
		"timestamp without time zone": "timestamp",
		"int4":                        "integer",
		"int8":                        "bigint",
		"bool":                        "boolean",
	} {
		if got := normalizePgType(in); got != want {
			t.Errorf("normalizePgType(%q) = %q, want %q", in, got, want)
		}
	}
	if !hasBalancedOuterParens("(now())") || hasBalancedOuterParens("(a)+(b)") || hasBalancedOuterParens("plain") {
		t.Fatal("hasBalancedOuterParens mismatch")
	}
	if hasBalancedOuterParens("('a)b')") != true {
		t.Fatal("hasBalancedOuterParens must ignore parens inside quotes")
	}
	if hasBalancedOuterParens("('a''b)") {
		t.Fatal("unterminated quote should return false")
	}
	if got := normalizeDefaultExpr("((timezone('utc'::text, now())))"); got != "timezone('utc', now())" {
		t.Fatalf("normalizeDefaultExpr timezone = %q", got)
	}
	if got := normalizeDefaultExpr("'42'::integer"); got != "42" {
		t.Fatalf("normalizeDefaultExpr num = %q", got)
	}
	if got := normalizeDefaultExpr("'08:30'::time"); got != "'08:30:00'" {
		t.Fatalf("normalizeDefaultExpr time = %q", got)
	}
	if got := normalizeDefaultExpr("'2026-01-02 08:30'::timestamp without time zone"); got != "'2026-01-02 08:30:00'" {
		t.Fatalf("normalizeDefaultExpr datetime = %q", got)
	}

	// desiredDefaultClause & buildColumnDef & buildCreateTableSQL edge cases
	if has, _, err := desiredDefaultClause(projectdb.Column{Name: "Id", Type: "integer", AutoNumber: true}); err != nil || has {
		t.Fatalf("autonumber should have no default clause: %v %v", has, err)
	}
	if has, expr, err := desiredDefaultClause(projectdb.Column{Name: "Created", Type: "dateTime", System: "audit"}); err != nil || !has || expr == "" {
		t.Fatalf("audit default failed: %v %q %v", has, expr, err)
	}
	if _, err := buildColumnDef("T", projectdb.Column{Name: "X", Type: "unknownType"}); err == nil {
		t.Fatal("expected buildColumnDef error for unknown type")
	}
	if _, err := buildCreateTableSQL("public", projectdb.Table{Name: "T", Columns: []projectdb.Column{{Name: "Id", Type: "integer"}}}); err == nil {
		t.Fatal("expected duplicate Id error")
	}
	if s := buildLiveColumnAddSQL(`"public"."T"`, `"C"`, LiveColumn{Name: "C", TypeSQL: "text", Nullable: false, HasDef: true, Default: "'hi'"}); !strings.Contains(s, "DEFAULT 'hi' NOT NULL") {
		t.Fatalf("buildLiveColumnAddSQL mismatch: %q", s)
	}
}

func TestBuildSyncPlanAlterDropAndErrors(t *testing.T) {
	live := LiveState{
		Schemas: map[string]bool{"public": true, "billing": true, "retired": true},
		Tables: map[string]LiveTable{
			"public.Orders": {
				Schema: "public",
				Name:   "Orders",
				Columns: map[string]LiveColumn{
					"Id":     {Name: "Id", TypeSQL: "bigint", Nullable: false},
					"Status": {Name: "Status", TypeSQL: "character varying(10)", Nullable: true, HasDef: false},
					"Note":   {Name: "Note", TypeSQL: "text", Nullable: false, HasDef: true, Default: "'n/a'::text"},
					"OldCol": {Name: "OldCol", TypeSQL: "integer", Nullable: false, HasDef: true, Default: "0"},
				},
				FKs: map[string]LiveFK{
					"UserId": {Name: "Orders_UserId_fkey", Column: "UserId", RefSchema: "public", RefTable: "Users", DeleteRule: "RESTRICT"},
				},
			},
			"billing.OldInvoice": {
				Schema: "billing",
				Name:   "OldInvoice",
				Columns: map[string]LiveColumn{
					"Id":     {Name: "Id", TypeSQL: "bigint", Nullable: false},
					"UserId": {Name: "UserId", TypeSQL: "bigint", Nullable: true},
				},
				FKs: map[string]LiveFK{
					"UserId": {Name: "OldInvoice_UserId_fkey", Column: "UserId", RefSchema: "public", RefTable: "Users", DeleteRule: "CASCADE"},
				},
			},
		},
	}

	req := projectdb.DataRequest{
		Schemas:         []string{"public", "sales"},
		PreviousSchemas: []string{"public", "retired"},
		PreviousTables: []projectdb.Table{
			{Schema: "billing", Name: "OldInvoice", Columns: []projectdb.Column{{Name: "UserId", Type: "identifier", RefTable: "Users"}}},
		},
		Tables: []projectdb.Table{
			{Schema: "sales", Name: "Users"},
			{
				Schema: "public",
				Name:   "Orders",
				Columns: []projectdb.Column{
					{Name: "Status", Type: "text", Length: 40, Mandatory: true, Default: "new"},
					{Name: "Note", Type: "text", Mandatory: false},
					{Name: "UserId", Type: "identifier", RefSchema: "sales", RefTable: "Users", DeleteRule: "delete"},
				},
			},
		},
	}

	stmts, err := BuildSyncPlan(req, live)
	if err != nil {
		t.Fatalf("BuildSyncPlan failed: %v", err)
	}
	actions := map[string]int{}
	for _, st := range stmts {
		actions[st.Action]++
	}
	for _, want := range []string{"create schema", "drop foreign key", "create table", "add column", "alter column", "drop column", "add foreign key", "drop table", "drop schema"} {
		if actions[want] == 0 {
			t.Fatalf("expected action %q in plan, got actions=%+v", want, actions)
		}
	}

	// Duplicate table name error
	if _, err := BuildSyncPlan(projectdb.DataRequest{
		Tables: []projectdb.Table{{Name: "Dup"}, {Name: "dup"}},
	}, LiveState{}); err == nil {
		t.Fatal("expected duplicate table error")
	}

	// Missing FK reference table error
	if _, err := BuildSyncPlan(projectdb.DataRequest{
		Tables: []projectdb.Table{{Name: "Orders", Columns: []projectdb.Column{{Name: "UserId", Type: "identifier", RefTable: "Missing"}}}},
	}, LiveState{}); err == nil {
		t.Fatal("expected missing reference table error")
	}
}
