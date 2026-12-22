package sqlite

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
)

func newExtraConnector(t *testing.T) (*Connector, string, projectdb.Request) {
	t.Helper()
	dir := t.TempDir()
	c := New(projectdb.Config{Dir: dir})
	conn := projectdb.Request{Engine: "sqlite", Database: "app.db"}
	return c, dir, conn
}

func TestSyncRollbackAndDDLTypes(t *testing.T) {
	ctx := context.Background()
	c, dir, conn := newExtraConnector(t)

	// Missing db file on Test -> OK ("created on first run"), does NOT create file.
	if res := c.Test(ctx, conn); !res.OK {
		t.Fatalf("expected OK for missing db on Test, got %+v", res)
	}
	_ = os.MkdirAll(filepath.Join(dir, "adir.db"), 0o750)
	if res := c.Test(ctx, projectdb.Request{Engine: "sqlite", Database: "adir.db"}); res.OK {
		t.Fatal("expected Test failure for directory")
	}
	_ = os.WriteFile(filepath.Join(dir, "notdb.db"), []byte("not a sqlite header"), 0o600)
	if res := c.Test(ctx, projectdb.Request{Engine: "sqlite", Database: "notdb.db"}); res.OK {
		t.Fatal("expected Test failure for non-sqlite file")
	}

	// Rollback on missing file
	if r := c.Data(ctx, projectdb.DataRequest{Action: projectdb.ActionRollback, Connection: conn}); r.OK {
		t.Fatal("expected rollback failure on missing file")
	}

	tablesV1 := []projectdb.Table{
		{
			Name: "Items",
			Columns: []projectdb.Column{
				{Name: "Code", Type: "text", Mandatory: true, Unique: true, Default: "X"},
				{Name: "Price", Type: "currency"},
				{Name: "Qty", Type: "longInteger", Mandatory: true, Default: "1"},
				{Name: "D", Type: "date"},
				{Name: "T", Type: "time"},
				{Name: "DT", Type: "dateTime"},
				{Name: "Bin", Type: "binary"},
				{Name: "Active", Type: "boolean", Default: "True"},
				{Name: "UpdatedAt", Type: "dateTime", System: "audit"},
			},
		},
		{
			Name: "Extra",
			Columns: []projectdb.Column{
				{Name: "ItemId", Type: "identifier", RefTable: "Items", DeleteRule: "delete"},
			},
		},
	}

	// Sync DryRun on new file -> plans 2 tables and returns PlanFingerprint
	dry := c.Data(ctx, projectdb.DataRequest{
		Action:     projectdb.ActionSync,
		Connection: conn,
		Tables:     tablesV1,
		DryRun:     true,
	})
	if !dry.OK || dry.PlanFingerprint == "" || len(dry.Statements) != 2 {
		t.Fatalf("unexpected sync dry-run: %+v", dry)
	}

	// Sync with mismatched fingerprint -> PlanMismatch
	mismatch := c.Data(ctx, projectdb.DataRequest{
		Action:                  projectdb.ActionSync,
		Connection:              conn,
		Tables:                  tablesV1,
		ExpectedPlanFingerprint: "stale-fp",
	})
	if mismatch.OK || !mismatch.PlanMismatch {
		t.Fatalf("expected PlanMismatch, got %+v", mismatch)
	}

	// Sync apply on new file
	applied := c.Data(ctx, projectdb.DataRequest{
		Action:                  projectdb.ActionSync,
		Connection:              conn,
		Tables:                  tablesV1,
		ExpectedPlanFingerprint: dry.PlanFingerprint,
	})
	if !applied.OK || !applied.Applied {
		t.Fatalf("expected sync apply OK, got %+v", applied)
	}

	// Test existing file OK + idempotent second sync
	if res := c.Test(ctx, conn); !res.OK {
		t.Fatalf("Test failed on created db: %+v", res)
	}
	noop := c.Data(ctx, projectdb.DataRequest{Action: projectdb.ActionSync, Connection: conn, Tables: tablesV1})
	if !noop.OK || len(noop.Statements) != 0 {
		t.Fatalf("expected idempotent sync, got %+v", noop)
	}

	// Add mandatory column without default -> error
	tablesBadCol := append([]projectdb.Table{}, tablesV1...)
	tablesBadCol[0].Columns = append(append([]projectdb.Column{}, tablesV1[0].Columns...), projectdb.Column{Name: "ReqNoDef", Type: "text", Mandatory: true})
	if bad := c.Data(ctx, projectdb.DataRequest{Action: projectdb.ActionSync, Connection: conn, Tables: tablesBadCol}); bad.OK {
		t.Fatal("expected error adding mandatory column without default")
	}

	// Add valid column + drop removed table "Extra"
	tablesV2 := []projectdb.Table{tablesV1[0]}
	tablesV2[0].Columns = append(append([]projectdb.Column{}, tablesV1[0].Columns...), projectdb.Column{Name: "Notes", Type: "text", Mandatory: true, Default: "ok"})
	syncV2 := c.Data(ctx, projectdb.DataRequest{
		Action:         projectdb.ActionSync,
		Connection:     conn,
		Tables:         tablesV2,
		PreviousTables: tablesV1,
	})
	if !syncV2.OK || !syncV2.Applied || len(syncV2.Statements) != 2 {
		t.Fatalf("expected add column + drop table, got %+v", syncV2)
	}

	// Rollback checks: empty statements, SQL fallback, failing statement, and success rollback
	if r := c.Data(ctx, projectdb.DataRequest{Action: projectdb.ActionRollback, Connection: conn}); r.OK {
		t.Fatal("expected error on empty rollback statements")
	}
	if r := c.Data(ctx, projectdb.DataRequest{
		Action:             projectdb.ActionRollback,
		Connection:         conn,
		RollbackStatements: []projectdb.Statement{{Table: "Items", SQL: "INVALID SQL SYNTAX"}},
	}); r.OK {
		t.Fatal("expected rollback SQL error")
	}
	rb := c.Data(ctx, projectdb.DataRequest{
		Action:     projectdb.ActionRollback,
		Connection: conn,
		RollbackStatements: []projectdb.Statement{
			{Table: "Blank", DownSQL: ""},
			{Table: "Extra", DownSQL: syncV2.Statements[1].DownSQL},
		},
	})
	if !rb.OK || !rb.Applied {
		t.Fatalf("rollback failed: %+v", rb)
	}

	// Binary column is ReadOnly
	if ro := c.Data(ctx, projectdb.DataRequest{
		Action:     projectdb.ActionInsert,
		Connection: conn,
		Table:      "Items",
		Values:     map[string]string{"Code": "A1", "Bin": "data"},
	}); ro.OK {
		t.Fatal("expected error writing read-only BLOB column")
	}

	// Insert & unique error
	resInsert := c.Data(ctx, projectdb.DataRequest{
		Action:     projectdb.ActionInsert,
		Connection: conn,
		Table:      "Items",
		Values:     map[string]string{"Code": "A1", "Qty": "2", "Active": "False", "Price": ""},
	})
	if !resInsert.OK {
		t.Fatalf("insert failed: %+v", resInsert)
	}
	if dup := c.Data(ctx, projectdb.DataRequest{
		Action:     projectdb.ActionInsert,
		Connection: conn,
		Table:      "Items",
		Values:     map[string]string{"Code": "A1", "Qty": "2"},
	}); dup.OK || !strings.Contains(dup.Message, "unique") {
		t.Fatalf("expected unique message, got %+v", dup)
	}

	qComment := c.Data(ctx, projectdb.DataRequest{
		Action:     projectdb.ActionQuery,
		Connection: conn,
		SQL:        "-- leading line comment\n/* block comment */ SELECT Code, Active, UpdatedAt FROM Items",
		ReadOnly:   true,
	})
	if !qComment.OK || len(qComment.Rows) != 1 {
		t.Fatalf("query with comments failed: %+v", qComment)
	}
	if got := stripLeadingSQLComments("-- only comment"); got != "" {
		t.Fatalf("stripLeadingSQLComments = %q", got)
	}
	if got := stripLeadingSQLComments("/* unterminated"); got != "" {
		t.Fatalf("stripLeadingSQLComments unterminated = %q", got)
	}

	// Helpers: describeChangeError, render, convert, kindOf, upperFirst, BuildPlan errors
	errs := []string{
		"NOT NULL constraint failed: Items.Code",
		"NOT NULL constraint failed",
		"FOREIGN KEY constraint failed",
		"UNIQUE constraint failed",
		"CHECK constraint failed",
		"datatype mismatch",
		"attempt to write a readonly database",
		"other error",
	}
	for _, msg := range errs {
		if out := describeChangeError(errors.New(msg)); out == "" {
			t.Fatalf("empty describeChangeError for %q", msg)
		}
	}
	if got := render(time.Date(2025, 1, 2, 3, 4, 5, 0, time.UTC), ""); got == nil || !strings.HasPrefix(*got, "2025-01-02") {
		t.Fatalf("render time = %v", got)
	}
	if got := render([]byte("abc"), ""); got == nil || *got != "abc" {
		t.Fatalf("render []byte = %v", got)
	}
	if got := render(int64(42), ""); got == nil || *got != "42" {
		t.Fatalf("render int64 = %v", got)
	}
	if got := render(float64(3.5), ""); got == nil || *got != "3.5" {
		t.Fatalf("render float64 = %v", got)
	}
	if got := render(true, "bool"); got == nil || *got != "True" {
		t.Fatalf("render bool = %v", got)
	}
	if got := render(int64(1), "bool"); got == nil || *got != "True" {
		t.Fatalf("render bool int64 = %v", got)
	}
	if got := render(nil, ""); got != nil {
		t.Fatalf("expected nil for nil render, got %v", *got)
	}
	if v, ok := convert(column{ColumnInfo: projectdb.ColumnInfo{Nullable: true}}, ""); !ok || v != nil {
		t.Fatalf("expected (nil, true) for nullable empty string, got %v %v", v, ok)
	}
	if _, ok := convert(column{kind: "bool"}, "maybe"); ok {
		t.Fatal("expected invalid boolean to return false")
	}
	if upperFirst("") != "" || upperFirst("hello") != "Hello" {
		t.Fatal("upperFirst mismatch")
	}
	if _, err := sqlType(projectdb.Column{Name: "x", Type: "weird"}); err == nil {
		t.Fatal("expected sqlType error")
	}
	if _, err := BuildPlan(nil, nil); err == nil {
		t.Fatal("expected empty tables error")
	}
	if _, err := BuildPlan([]projectdb.Table{{Name: "A", Columns: []projectdb.Column{{Name: "N", Type: "integer", AutoNumber: true}}}}, nil); err == nil {
		t.Fatal("expected autonumber error")
	}

	if qExec := c.Data(ctx, projectdb.DataRequest{
		Action:     projectdb.ActionQuery,
		Connection: conn,
		SQL:        "UPDATE Items SET Qty = 9 WHERE Code = 'A1'",
	}); !qExec.OK || qExec.RowsAffected != 1 {
		t.Fatalf("query UPDATE failed: %+v", qExec)
	}
}
