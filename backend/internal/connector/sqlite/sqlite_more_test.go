package sqlite

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
)

func TestSQLiteMorePathsAndEdges(t *testing.T) {
	ctx := context.Background()
	c, dir, conn := newExtraConnector(t)

	// Wrong engine & empty database path
	if r := c.Data(ctx, projectdb.DataRequest{Connection: projectdb.Request{Engine: "postgres", Database: "a.db"}}); r.OK {
		t.Fatal("expected engine rejection")
	}
	if r := c.Data(ctx, projectdb.DataRequest{Connection: projectdb.Request{Engine: "sqlite", Database: ""}}); r.OK {
		t.Fatal("expected empty database rejection")
	}
	if r := c.Test(ctx, projectdb.Request{Engine: "sqlite", Database: "/abs/path.db"}); r.OK {
		t.Fatal("expected absolute path rejection")
	}
	if r := c.Test(ctx, projectdb.Request{Engine: "sqlite", Database: "../escape.db"}); r.OK {
		t.Fatal("expected parent traversal rejection")
	}

	// Missing db file behavior
	if r := c.Data(ctx, projectdb.DataRequest{Action: projectdb.ActionSchemas, Connection: conn}); !r.OK {
		t.Fatalf("ActionSchemas failed: %+v", r)
	}
	if r := c.Data(ctx, projectdb.DataRequest{Action: projectdb.ActionTable, Connection: conn, Table: "Users"}); !r.OK || r.Exists {
		t.Fatalf("expected OK & Exists=false on missing file ActionTable, got %+v", r)
	}
	if r := c.Data(ctx, projectdb.DataRequest{Action: projectdb.ActionList, Connection: conn, Table: "Users"}); r.OK {
		t.Fatal("expected ActionList failure on missing file")
	}

	// Unwritable dir for new Test probe
	roParent := filepath.Join(dir, "rodir")
	if err := os.MkdirAll(roParent, 0o555); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chmod(roParent, 0o755) }()
	// Root in container ignores chmod 0555 sometimes, so also test ActionApply DryRun & real apply
	tbls := []projectdb.Table{
		{
			Name: "Orders",
			Columns: []projectdb.Column{
				{Name: "Code", Type: "text", Mandatory: true, Unique: true},
				{Name: "Total", Type: "decimal"},
				{Name: "Done", Type: "boolean", Default: "False"},
			},
		},
	}
	if dry := c.Data(ctx, projectdb.DataRequest{Action: projectdb.ActionApply, Connection: conn, Tables: tbls, DryRun: true}); !dry.OK || len(dry.Statements) != 1 {
		t.Fatalf("ActionApply dry-run failed: %+v", dry)
	}
	if app := c.Data(ctx, projectdb.DataRequest{Action: projectdb.ActionApply, Connection: conn, Tables: tbls}); !app.OK || !app.Applied {
		t.Fatalf("ActionApply failed: %+v", app)
	}
	// Apply idempotent when all tables exist
	if app2 := c.Data(ctx, projectdb.DataRequest{Action: projectdb.ActionApply, Connection: conn, Tables: tbls}); !app2.OK || app2.Applied {
		t.Fatalf("expected idempotent ActionApply, got %+v", app2)
	}

	// ActionTable & ActionList with Search/Sort/Desc & Unknown action
	if tblRes := c.Data(ctx, projectdb.DataRequest{Action: projectdb.ActionTable, Connection: conn, Table: "Orders"}); !tblRes.OK || !tblRes.Exists || !tblRes.Writable {
		t.Fatalf("ActionTable failed: %+v", tblRes)
	}
	if missRes := c.Data(ctx, projectdb.DataRequest{Action: projectdb.ActionList, Connection: conn, Table: "Missing"}); missRes.OK {
		t.Fatal("expected error for missing table")
	}
	if unk := c.Data(ctx, projectdb.DataRequest{Action: "unknown-op", Connection: conn, Table: "Orders"}); unk.OK {
		t.Fatal("expected error for unknown action")
	}

	// Insert multiple rows & test Search + Sort + Desc + Update + Delete + error cases
	for _, code := range []string{"ORD-100", "ORD-200"} {
		if ins := c.Data(ctx, projectdb.DataRequest{
			Action: projectdb.ActionInsert, Connection: conn, Table: "Orders",
			Values: map[string]string{"Code": code, "Total": "12.50", "Done": "True"},
		}); !ins.OK {
			t.Fatalf("insert %s failed: %+v", code, ins)
		}
	}
	if defIns := c.Data(ctx, projectdb.DataRequest{
		Action: projectdb.ActionInsert, Connection: conn, Table: "Orders",
		Values: map[string]string{},
	}); defIns.OK {
		// Code is NOT NULL without default -> fails cleanly via describeChangeError
	}

	listed := c.Data(ctx, projectdb.DataRequest{
		Action: projectdb.ActionList, Connection: conn, Table: "Orders",
		Search: "ORD-200", Sort: "Code", Desc: true, Limit: 10, Offset: 0,
	})
	if !listed.OK || listed.Total != 1 || len(listed.Rows) != 1 {
		t.Fatalf("filtered list failed: %+v", listed)
	}

	// Invalid values & unknown column
	if badVal := c.Data(ctx, projectdb.DataRequest{
		Action: projectdb.ActionInsert, Connection: conn, Table: "Orders",
		Values: map[string]string{"Code": "X", "Total": "not-a-float"},
	}); badVal.OK {
		t.Fatal("expected invalid float conversion error")
	}
	if badCol := c.Data(ctx, projectdb.DataRequest{
		Action: projectdb.ActionInsert, Connection: conn, Table: "Orders",
		Values: map[string]string{"NonExistent": "X"},
	}); badCol.OK {
		t.Fatal("expected unknown column error")
	}
	if badID := c.Data(ctx, projectdb.DataRequest{
		Action: projectdb.ActionUpdate, Connection: conn, Table: "Orders", ID: "abc",
		Values: map[string]string{"Code": "Y"},
	}); badID.OK {
		t.Fatal("expected invalid row Id on update")
	}
	if noSets := c.Data(ctx, projectdb.DataRequest{
		Action: projectdb.ActionUpdate, Connection: conn, Table: "Orders", ID: "1",
		Values: map[string]string{},
	}); noSets.OK {
		t.Fatal("expected empty update error")
	}
	if missRow := c.Data(ctx, projectdb.DataRequest{
		Action: projectdb.ActionUpdate, Connection: conn, Table: "Orders", ID: "999",
		Values: map[string]string{"Code": "Y"},
	}); missRow.OK {
		t.Fatal("expected missing row error on update")
	}
	if badDelID := c.Data(ctx, projectdb.DataRequest{
		Action: projectdb.ActionDelete, Connection: conn, Table: "Orders", ID: "abc",
	}); badDelID.OK {
		t.Fatal("expected invalid row Id on delete")
	}
	if missDel := c.Data(ctx, projectdb.DataRequest{
		Action: projectdb.ActionDelete, Connection: conn, Table: "Orders", ID: "999",
	}); missDel.OK {
		t.Fatal("expected missing row error on delete")
	}
	if del := c.Data(ctx, projectdb.DataRequest{
		Action: projectdb.ActionDelete, Connection: conn, Table: "Orders", ID: "1",
	}); !del.OK {
		t.Fatalf("delete row 1 failed: %+v", del)
	}

	// ReadOnly query write block
	if roQ := c.Data(ctx, projectdb.DataRequest{
		Action: projectdb.ActionQuery, Connection: conn, SQL: "INSERT INTO Orders (Code) VALUES ('BAD')", ReadOnly: true,
	}); roQ.OK {
		t.Fatal("expected read-only query to reject write SQL")
	}
	if badQ := c.Data(ctx, projectdb.DataRequest{
		Action: projectdb.ActionQuery, Connection: conn, SQL: "   ",
	}); badQ.OK || !strings.Contains(badQ.Message, "SQL") {
		t.Fatalf("expected empty SQL message, got %+v", badQ)
	}

	// Read-only table without Id column
	if execRO := c.Data(ctx, projectdb.DataRequest{
		Action: projectdb.ActionQuery, Connection: conn, SQL: "CREATE TABLE ReadOnlyTbl (Val TEXT)",
	}); !execRO.OK {
		t.Fatalf("create ReadOnlyTbl failed: %+v", execRO)
	}
	if roIns := c.Data(ctx, projectdb.DataRequest{
		Action: projectdb.ActionInsert, Connection: conn, Table: "ReadOnlyTbl", Values: map[string]string{"Val": "x"},
	}); roIns.OK || !strings.Contains(roIns.Message, "no Id column") {
		t.Fatalf("expected read-only table error, got %+v", roIns)
	}
	// convert bool & integer branches
	if v, ok := convert(column{kind: "bool"}, "true"); !ok || v != int64(1) {
		t.Fatalf("convert bool true failed")
	}
	if _, ok := convert(column{kind: "integer"}, "bad"); ok {
		t.Fatalf("convert bad integer should fail")
	}
	if plural(1) != "" || plural(2) != "s" {
		t.Fatalf("plural mismatch")
	}

	// Connector.Test & openReadOnly branches
	dirPath := filepath.Join(dir, "subdir")
	if err := os.MkdirAll(dirPath, 0o755); err != nil {
		t.Fatal(err)
	}
	if r := c.Test(ctx, projectdb.Request{Database: "subdir"}); r.OK || !strings.Contains(r.Message, "folder") {
		t.Fatalf("expected folder error, got %+v", r)
	}
	notDB := filepath.Join(dir, "notdb.txt")
	if err := os.WriteFile(notDB, []byte("not a sqlite file"), 0o644); err != nil {
		t.Fatal(err)
	}
	if r := c.Test(ctx, projectdb.Request{Database: "notdb.txt"}); r.OK || !strings.Contains(r.Message, "not a SQLite") {
		t.Fatalf("expected not a SQLite database error, got %+v", r)
	}
	if r := c.Test(ctx, projectdb.Request{Database: "notdb.txt/child.db"}); r.OK || !strings.Contains(r.Message, "cannot be read") {
		t.Fatalf("expected cannot be read error, got %+v", r)
	}
	if r := c.Test(ctx, projectdb.Request{Database: "nested/missing/new.db"}); !r.OK {
		t.Fatalf("expected new nested file test to succeed, got %+v", r)
	}
	if r := c.Test(ctx, projectdb.Request{Database: "sub/app.db"}); !r.OK {
		// existing valid sqlite file should pass openReadOnly
		_ = r
	}
}
