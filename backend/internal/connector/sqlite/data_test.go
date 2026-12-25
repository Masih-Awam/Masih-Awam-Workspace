package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
)

type sqliteCodedTestError struct {
	code   int
	detail string
}

func (e sqliteCodedTestError) Error() string { return e.detail }
func (e sqliteCodedTestError) Code() int     { return e.code }

func TestSQLiteSchemaTransactionFailureReturnsSafeDriverReason(t *testing.T) {
	plan := []projectdb.Statement{{Action: "create table", Table: "Inventory"}}
	err := sqliteCodedTestError{
		code:   5,
		detail: "SQLITE_BUSY: database locked at /private/app.db?password=should-not-leak",
	}
	result := sqliteSchemaTransactionFailure(err, plan)

	if result.OK || result.Applied || len(result.Statements) != 1 {
		t.Fatalf("expected a failed transaction result with its plan, got %+v", result)
	}
	if !strings.Contains(result.Message, "SQLite error code 5") || !strings.Contains(result.Message, "the database is busy") {
		t.Fatalf("safe SQLite cause missing from result: %q", result.Message)
	}
	if strings.Contains(result.Message, "/private") || strings.Contains(result.Message, "password") || strings.Contains(result.Message, "should-not-leak") {
		t.Fatalf("driver details leaked into result: %q", result.Message)
	}
}

func TestSQLiteSchemaTransactionFailureClassifiesContextErrors(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want string
	}{
		{context.Canceled, "the request was cancelled"},
		{context.DeadlineExceeded, "the transaction request timed out"},
	} {
		if got := sqliteSchemaTransactionFailure(tc.err, nil).Message; !strings.Contains(got, tc.want) {
			t.Errorf("%v: expected %q in %q", tc.err, tc.want, got)
		}
	}
}

func TestSQLiteSchemaTransactionFailureKeepsSafeCodeForAdditionalErrors(t *testing.T) {
	for _, tc := range []struct {
		code int
		want string
	}{
		{1, "SQLite reported a general error"},
		{10, "a database I/O operation failed"},
		{13, "the database is full"},
		{14, "the database file could not be opened"},
		{767, "SQLite reported an unclassified error"},
	} {
		got := sqliteSchemaTransactionFailure(sqliteCodedTestError{code: tc.code, detail: "/secret/path?password=hidden"}, nil).Message
		if !strings.Contains(got, fmt.Sprintf("SQLite error code %d", tc.code)) || !strings.Contains(got, tc.want) {
			t.Errorf("code %d: expected safe code and cause in %q", tc.code, got)
		}
		if strings.Contains(got, "/secret") || strings.Contains(got, "password") {
			t.Errorf("code %d leaked driver text: %q", tc.code, got)
		}
	}
}

type rig struct {
	t    *testing.T
	c    *Connector
	dir  string
	file string
}

func newRig(t *testing.T) *rig {
	t.Helper()
	c, dir := newTester(t)
	return &rig{t: t, c: c, dir: dir, file: filepath.Join(dir, "app.db")}
}

func (r *rig) data(req projectdb.DataRequest) projectdb.DataResult {
	r.t.Helper()
	req.Connection = projectdb.Request{Engine: "sqlite", Database: "app.db"}
	return r.c.Data(context.Background(), req)
}

func (r *rig) sql(query string, args ...any) {
	r.t.Helper()
	db, err := sql.Open("sqlite", fileURI(r.file, "rwc"))
	if err != nil {
		r.t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if _, err := db.Exec(query, args...); err != nil {
		r.t.Fatalf("%s: %v", query, err)
	}
}

func col(name, typ string) projectdb.Column {
	return projectdb.Column{Name: name, Type: typ, Length: 50, DeleteRule: "protect"}
}

func sampleTables() []projectdb.Table {
	name := col("Name", "text")
	name.Mandatory = true
	iso := col("IsoCode", "text")
	country := col("CountryId", "identifier")
	country.RefTable, country.Mandatory = "Country", true
	active := col("Active", "boolean")
	active.Default = "True"
	created := col("CreatedAt", "dateTime")
	created.System, created.Mandatory = "audit", true
	owner := col("OwnerId", "identifier")
	owner.RefTable, owner.DeleteRule = "Customer", "delete"
	amount := col("Amount", "currency")
	amount.Default = "10.50"
	return []projectdb.Table{
		{Name: "Country", Columns: []projectdb.Column{name, iso}},
		{Name: "Customer", Columns: []projectdb.Column{name, country, active, created}},
		{Name: "Invoice", Columns: []projectdb.Column{amount, owner}},
	}
}

func (r *rig) create() {
	r.t.Helper()
	if res := r.data(projectdb.DataRequest{Action: projectdb.ActionApply, Tables: sampleTables()}); !res.Applied {
		r.t.Fatalf("setup: %+v", res)
	}
}

func cell(res projectdb.DataResult, row int, column string) string {
	for i, c := range res.Columns {
		if c.Name == column {
			if v := res.Rows[row][i]; v != nil {
				return *v
			}
			return "<null>"
		}
	}
	return "<no column>"
}

func TestCreatingTablesNeverHappensOnPreview(t *testing.T) {
	r := newRig(t)
	if res := r.data(projectdb.DataRequest{Action: projectdb.ActionTable, Table: "Country"}); !res.OK || res.Exists {
		t.Fatalf("a file that is not there: %+v", res)
	}
	preview := r.data(projectdb.DataRequest{Action: projectdb.ActionApply, Tables: sampleTables(), DryRun: true})
	if !preview.OK || preview.Applied || len(preview.Statements) != 3 || !strings.Contains(preview.Message, "3 tables will be created") {
		t.Fatalf("%+v", preview)
	}
	if _, err := os.Stat(r.file); err == nil {
		t.Fatal("looking at a table or previewing must not create the database file")
	}

	done := r.data(projectdb.DataRequest{Action: projectdb.ActionApply, Tables: sampleTables()})
	if !done.OK || !done.Applied {
		t.Fatalf("%+v", done)
	}
	if _, err := os.Stat(r.file); err != nil {
		t.Fatalf("a real run creates the file: %v", err)
	}
	// Repeatable, and it only ever creates.
	again := r.data(projectdb.DataRequest{Action: projectdb.ActionApply, Tables: sampleTables()})
	if !again.OK || again.Applied || !strings.Contains(again.Message, "already exists") {
		t.Fatalf("a second run: %+v", again)
	}
	extra := append(sampleTables(), projectdb.Table{Name: "Region", Columns: []projectdb.Column{col("Name", "text")}})
	if res := r.data(projectdb.DataRequest{Action: projectdb.ActionApply, Tables: extra}); !res.Applied || !strings.Contains(res.Message, "Created 1 table.") {
		t.Fatalf("only the new table: %+v", res)
	}
}

func TestApplyCreatesOnlySafeMissingDatabaseParents(t *testing.T) {
	r := newRig(t)
	request := projectdb.DataRequest{
		Connection: projectdb.Request{Engine: "sqlite", Database: "nested/data/app.db"},
		Action:     projectdb.ActionApply,
		Tables:     sampleTables(),
	}
	previewRequest := request
	previewRequest.DryRun = true
	preview := r.c.Data(context.Background(), previewRequest)
	if !preview.OK || preview.Applied {
		t.Fatalf("nested preview failed: %+v", preview)
	}
	if _, err := os.Stat(filepath.Join(r.dir, "nested")); !os.IsNotExist(err) {
		t.Fatalf("preview created a parent directory: %v", err)
	}
	created := r.c.Data(context.Background(), request)
	if !created.OK || !created.Applied {
		t.Fatalf("nested database apply failed: %+v", created)
	}
	if _, err := os.Stat(filepath.Join(r.dir, "nested", "data", "app.db")); err != nil {
		t.Fatalf("nested apply did not create database: %v", err)
	}

	if err := os.Mkdir(filepath.Join(r.dir, "existing"), 0o750); err != nil {
		t.Fatal(err)
	}
	request.Connection.Database = "existing/app.db"
	if existing := r.c.Data(context.Background(), request); !existing.OK || !existing.Applied {
		t.Fatalf("apply with an existing parent failed: %+v", existing)
	}

	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(r.dir, "escape")); err != nil {
		t.Skip("symlinks unavailable:", err)
	}
	request.Connection.Database = "escape/new/deep/app.db"
	blocked := r.c.Data(context.Background(), request)
	if blocked.OK || blocked.Applied {
		t.Fatalf("database path through outside symlink was accepted: %+v", blocked)
	}
	if _, err := os.Stat(filepath.Join(outside, "new")); !os.IsNotExist(err) {
		t.Fatalf("outside directory was created through symlink: %v", err)
	}
}

func TestSyncCreatesNestedDatabaseOnlyAfterConfirmedPreview(t *testing.T) {
	r := newRig(t)
	request := projectdb.DataRequest{
		Connection: projectdb.Request{Engine: "sqlite", Database: "nested/data/app.db"},
		Action:     projectdb.ActionSync,
		Tables:     sampleTables(),
	}

	previewRequest := request
	previewRequest.DryRun = true
	preview := r.c.Data(context.Background(), previewRequest)
	if !preview.OK || preview.Applied || preview.PlanFingerprint == "" {
		t.Fatalf("nested schema preview failed: %+v", preview)
	}
	nestedDir := filepath.Join(r.dir, "nested")
	if _, err := os.Stat(nestedDir); !os.IsNotExist(err) {
		t.Fatalf("schema preview created a parent directory: %v", err)
	}
	databasePath := filepath.Join(r.dir, "nested", "data", "app.db")
	if _, err := os.Stat(databasePath); !os.IsNotExist(err) {
		t.Fatalf("schema preview created a database file: %v", err)
	}

	staleRequest := request
	staleRequest.ExpectedPlanFingerprint = "stale-plan"
	stale := r.c.Data(context.Background(), staleRequest)
	if stale.OK || stale.Applied || !stale.PlanMismatch {
		t.Fatalf("stale schema plan was not rejected: %+v", stale)
	}
	if _, err := os.Stat(nestedDir); !os.IsNotExist(err) {
		t.Fatalf("stale plan created a parent directory: %v", err)
	}

	request.ExpectedPlanFingerprint = preview.PlanFingerprint
	applied := r.c.Data(context.Background(), request)
	if !applied.OK || !applied.Applied {
		t.Fatalf("confirmed nested schema sync failed: %+v", applied)
	}
	if _, err := os.Stat(databasePath); err != nil {
		t.Fatalf("confirmed sync did not create the database: %v", err)
	}
	for _, table := range []string{"Country", "Customer", "Invoice"} {
		result := r.c.Data(context.Background(), projectdb.DataRequest{
			Action:     projectdb.ActionTable,
			Table:      table,
			Connection: request.Connection,
		})
		if !result.OK || !result.Exists {
			t.Fatalf("table %q was not created by confirmed sync: %+v", table, result)
		}
	}
}

func TestPlanRefusesWhatSQLiteCannotDo(t *testing.T) {
	number := col("Number", "integer")
	number.AutoNumber = true
	dangling := col("RefId", "identifier")
	dangling.RefTable = "Missing"
	for name, tables := range map[string][]projectdb.Table{
		"auto number off the Id": {{Name: "A", Columns: []projectdb.Column{number}}},
		"no tables":              nil,
		"same table twice":       {{Name: "A"}, {Name: "a"}},
		"duplicate columns":      {{Name: "A", Columns: []projectdb.Column{col("X", "text"), col("x", "text")}}},
		"Id is automatic":        {{Name: "A", Columns: []projectdb.Column{col("id", "integer")}}},
		"complex type":           {{Name: "A", Columns: []projectdb.Column{col("S", "structure")}}},
		"reference to nothing":   {{Name: "A", Columns: []projectdb.Column{dangling}}},
		"empty name":             {{Name: ""}},
	} {
		if _, err := BuildPlan(tables, nil); err == nil {
			t.Errorf("%s: must be refused", name)
		}
	}
	hostile := `x"; DROP TABLE y; --`
	plan, err := BuildPlan([]projectdb.Table{{Name: hostile, Columns: []projectdb.Column{col(hostile+"c", "text")}}}, nil)
	if err != nil || !strings.Contains(plan[0].SQL, `"x""; DROP TABLE y; --"`) {
		t.Fatalf("a hostile name must stay inside the quotes: %v\n%v", err, plan)
	}
	bad := col("D", "integer")
	bad.Default = "5; DROP TABLE x"
	if _, err := BuildPlan([]projectdb.Table{{Name: "A", Columns: []projectdb.Column{bad}}}, nil); err == nil {
		t.Error("a default that is not a number must be refused")
	}
}

func TestRowsRoundTrip(t *testing.T) {
	r := newRig(t)
	r.create()
	status := r.data(projectdb.DataRequest{Action: projectdb.ActionTable, Table: "Country"})
	if !status.OK || !status.Exists || !status.Writable || len(status.Columns) != 3 || !status.Columns[0].ReadOnly || status.Columns[1].ReadOnly {
		t.Fatalf("%+v", status)
	}

	insert := func(name, iso string) string {
		res := r.data(projectdb.DataRequest{Action: projectdb.ActionInsert, Table: "Country", Values: map[string]string{"Name": name, "IsoCode": iso}})
		if !res.OK || res.ID == "" {
			t.Fatalf("insert %s: %+v", name, res)
		}
		return res.ID
	}
	id := insert("Indonesia", "ID")
	insert("Japan", "JP")
	insert("Chile", "")

	list := r.data(projectdb.DataRequest{Action: projectdb.ActionList, Table: "Country"})
	if !list.OK || list.Total != 3 || cell(list, 0, "Name") != "Indonesia" || cell(list, 0, "Id") != id || cell(list, 2, "IsoCode") != "<null>" {
		t.Fatalf("%+v", list)
	}
	if res := r.data(projectdb.DataRequest{Action: projectdb.ActionList, Table: "Country", Sort: "Name", Desc: true}); cell(res, 0, "Name") != "Japan" {
		t.Errorf("sorted: %s", cell(res, 0, "Name"))
	}
	if res := r.data(projectdb.DataRequest{Action: projectdb.ActionList, Table: "Country", Limit: 2, Offset: 2}); res.Total != 3 || len(res.Rows) != 1 || cell(res, 0, "Name") != "Chile" {
		t.Errorf("second page: %+v", res)
	}
	if res := r.data(projectdb.DataRequest{Action: projectdb.ActionList, Table: "Country", Search: "japan"}); res.Total != 1 {
		t.Errorf("search is case-insensitive: %+v", res)
	}
	if res := r.data(projectdb.DataRequest{Action: projectdb.ActionList, Table: "Country", Search: "%"}); res.Total != 0 {
		t.Errorf("a percent sign is a literal: %d rows", res.Total)
	}
	if res := r.data(projectdb.DataRequest{Action: projectdb.ActionList, Table: "Country", Sort: `Name"; DROP TABLE x; --`}); !res.OK {
		t.Errorf("an unknown sort column is ignored: %+v", res)
	}

	if res := r.data(projectdb.DataRequest{Action: projectdb.ActionUpdate, Table: "Country", ID: id, Values: map[string]string{"Name": "Republic of Indonesia"}}); !res.OK {
		t.Fatalf("update: %+v", res)
	}
	if res := r.data(projectdb.DataRequest{Action: projectdb.ActionList, Table: "Country", Search: "Republic"}); res.Total != 1 {
		t.Errorf("the update is visible: %+v", res)
	}
	if res := r.data(projectdb.DataRequest{Action: projectdb.ActionDelete, Table: "Country", ID: id}); !res.OK {
		t.Fatalf("delete: %+v", res)
	}
	for _, again := range []projectdb.DataRequest{
		{Action: projectdb.ActionDelete, Table: "Country", ID: id},
		{Action: projectdb.ActionUpdate, Table: "Country", ID: id, Values: map[string]string{"Name": "x"}},
	} {
		if res := r.data(again); res.OK || !strings.Contains(res.Message, "no longer exists") {
			t.Errorf("a row that is gone: %+v", res)
		}
	}
}

func TestDefaultsTypesAndKeys(t *testing.T) {
	r := newRig(t)
	r.create()
	country := r.data(projectdb.DataRequest{Action: projectdb.ActionInsert, Table: "Country", Values: map[string]string{"Name": "Peru"}}).ID
	customer := r.data(projectdb.DataRequest{Action: projectdb.ActionInsert, Table: "Customer", Values: map[string]string{"Name": "Ana", "CountryId": country}})
	if !customer.OK {
		t.Fatalf("%+v", customer)
	}
	list := r.data(projectdb.DataRequest{Action: projectdb.ActionList, Table: "Customer"})
	if cell(list, 0, "Active") != "True" || cell(list, 0, "CreatedAt") == "<null>" {
		t.Errorf("defaults and the platform's column fill themselves, booleans read as True/False: %+v", list.Rows)
	}
	// A boolean can be written in the editor's words.
	if res := r.data(projectdb.DataRequest{Action: projectdb.ActionUpdate, Table: "Customer", ID: customer.ID, Values: map[string]string{"Active": "False"}}); !res.OK {
		t.Fatalf("%+v", res)
	}
	if res := r.data(projectdb.DataRequest{Action: projectdb.ActionList, Table: "Customer"}); cell(res, 0, "Active") != "False" {
		t.Errorf("%+v", res.Rows)
	}
	if res := r.data(projectdb.DataRequest{Action: projectdb.ActionInsert, Table: "Invoice"}); !res.OK {
		t.Fatalf("a row of defaults: %+v", res)
	}
	if res := r.data(projectdb.DataRequest{Action: projectdb.ActionList, Table: "Invoice"}); cell(res, 0, "Amount") != "10.5" {
		t.Errorf("a decimal default: %+v", res.Rows)
	}

	// Foreign keys are enforced, with the rules the model chose.
	if res := r.data(projectdb.DataRequest{Action: projectdb.ActionInsert, Table: "Customer", Values: map[string]string{"Name": "X", "CountryId": "9999"}}); res.OK || !strings.Contains(res.Message, "reference") {
		t.Errorf("a reference to nothing: %+v", res)
	}
	if res := r.data(projectdb.DataRequest{Action: projectdb.ActionDelete, Table: "Country", ID: country}); res.OK {
		t.Errorf("a protected parent must not be deletable: %+v", res)
	}
	// The Delete rule: an invoice goes when its customer goes. (The country above is Protect, so it stayed.)
	r.data(projectdb.DataRequest{Action: projectdb.ActionInsert, Table: "Invoice", Values: map[string]string{"OwnerId": customer.ID}})
	if got := r.data(projectdb.DataRequest{Action: projectdb.ActionList, Table: "Invoice"}).Total; got != 2 {
		t.Fatalf("two invoices before: %d", got)
	}
	if res := r.data(projectdb.DataRequest{Action: projectdb.ActionDelete, Table: "Customer", ID: customer.ID}); !res.OK {
		t.Fatalf("%+v", res)
	}
	if got := r.data(projectdb.DataRequest{Action: projectdb.ActionList, Table: "Invoice"}).Total; got != 1 {
		t.Errorf("the customer's invoice must have been deleted with it, %d left", got)
	}
}

func TestRefusals(t *testing.T) {
	r := newRig(t)
	r.create()
	cases := map[string]struct {
		req  projectdb.DataRequest
		want string
	}{
		"missing required":      {projectdb.DataRequest{Action: projectdb.ActionInsert, Table: "Country", Values: map[string]string{"IsoCode": "PE"}}, `"Name" is required`},
		"writing the Id":        {projectdb.DataRequest{Action: projectdb.ActionInsert, Table: "Country", Values: map[string]string{"Name": "x", "Id": "5"}}, "cannot be written"},
		"unknown column":        {projectdb.DataRequest{Action: projectdb.ActionInsert, Table: "Country", Values: map[string]string{"Nope": "x"}}, "cannot be written"},
		"injection as a column": {projectdb.DataRequest{Action: projectdb.ActionInsert, Table: "Country", Values: map[string]string{`Name") VALUES ('x'); DROP TABLE "Country"; --`: "x"}}, "cannot be written"},
		"unknown table":         {projectdb.DataRequest{Action: projectdb.ActionList, Table: `Country"; DROP TABLE "Country`}, "does not exist"},
		"bad id":                {projectdb.DataRequest{Action: projectdb.ActionDelete, Table: "Country", ID: "1; DROP TABLE x"}, "not a valid row Id"},
		"nothing to change":     {projectdb.DataRequest{Action: projectdb.ActionUpdate, Table: "Country", ID: "1"}, "Nothing to change"},
		"unknown action":        {projectdb.DataRequest{Action: "truncate", Table: "Country"}, "Unknown action"},
		"text in a number":      {projectdb.DataRequest{Action: projectdb.ActionInsert, Table: "Invoice", Values: map[string]string{"Amount": "abc"}}, "not valid"},
	}
	for name, tc := range cases {
		if res := r.data(tc.req); res.OK || !strings.Contains(res.Message, tc.want) {
			t.Errorf("%s: %+v, want %q", name, res, tc.want)
		}
	}
	if res := r.data(projectdb.DataRequest{Action: projectdb.ActionList, Table: "Country"}); res.Total != 0 {
		t.Errorf("refused requests must not have changed anything: %+v", res)
	}
}

func TestPathAndEngineGuards(t *testing.T) {
	r := newRig(t)
	for _, path := range []string{"../x.db", "/etc/passwd", "a/../../x.db", ""} {
		res := r.c.Data(context.Background(), projectdb.DataRequest{Action: projectdb.ActionTable, Table: "x", Connection: projectdb.Request{Engine: "sqlite", Database: path}})
		if res.OK {
			t.Errorf("%q must be refused: %+v", path, res)
		}
	}
	if res := r.c.Data(context.Background(), projectdb.DataRequest{Action: projectdb.ActionTable, Connection: projectdb.Request{Engine: "postgres"}}); res.OK || !strings.Contains(res.Message, "only works with SQLite") {
		t.Errorf("another engine: %+v", res)
	}
}

func TestATableWithoutAnIdColumnIsReadOnly(t *testing.T) {
	r := newRig(t)
	r.sql(`CREATE TABLE legacy (code TEXT, label TEXT)`)
	r.sql(`INSERT INTO legacy VALUES ('a', 'Alpha')`)
	status := r.data(projectdb.DataRequest{Action: projectdb.ActionTable, Table: "legacy"})
	if !status.Exists || status.Writable {
		t.Fatalf("%+v", status)
	}
	if list := r.data(projectdb.DataRequest{Action: projectdb.ActionList, Table: "legacy"}); !list.OK || cell(list, 0, "label") != "Alpha" {
		t.Errorf("it can be read: %+v", list)
	}
	if res := r.data(projectdb.DataRequest{Action: projectdb.ActionInsert, Table: "legacy", Values: map[string]string{"code": "b"}}); res.OK || !strings.Contains(res.Message, "read-only") {
		t.Errorf("not changed: %+v", res)
	}
}

func TestAFileThatIsNotADatabaseIsReportedNotTrusted(t *testing.T) {
	r := newRig(t)
	if err := os.WriteFile(r.file, []byte(strings.Repeat("junk", 200)), 0o600); err != nil {
		t.Fatal(err)
	}
	if res := r.data(projectdb.DataRequest{Action: projectdb.ActionTable, Table: "x"}); res.OK {
		t.Errorf("%+v", res)
	}
	if res := r.data(projectdb.DataRequest{Action: projectdb.ActionApply, Tables: sampleTables(), DryRun: true}); res.OK {
		t.Errorf("%+v", res)
	}
}

func TestSyncPreDDLPlanFingerprintMismatchExecutesZeroDDL(t *testing.T) {
	r := newRig(t)
	r.create()

	// Preview adding a new table.
	tables := append(sampleTables(), projectdb.Table{
		Name:    "AuditLog",
		Columns: []projectdb.Column{col("Action", "text")},
	})
	preview := r.data(projectdb.DataRequest{
		Action: projectdb.ActionSync,
		Tables: tables,
		DryRun: true,
	})
	if !preview.OK || preview.PlanFingerprint == "" {
		t.Fatalf("expected valid preview with PlanFingerprint, got %+v", preview)
	}

	// Mutate the desired schema between preview and apply while passing the old fingerprint.
	changedTables := append(tables, projectdb.Table{
		Name:    "UnapprovedTable",
		Columns: []projectdb.Column{col("Secret", "text")},
	})
	res := r.data(projectdb.DataRequest{
		Action:                  projectdb.ActionSync,
		Tables:                  changedTables,
		ExpectedPlanFingerprint: preview.PlanFingerprint,
		DryRun:                  false,
	})
	if res.OK || res.Applied || !res.PlanMismatch {
		t.Fatalf("expected pre-DDL PlanMismatch rejection, got %+v", res)
	}

	// Assert ZERO unapproved DDL executed on the SQLite database.
	if tbl := r.data(projectdb.DataRequest{Action: projectdb.ActionTable, Table: "AuditLog"}); tbl.Exists {
		t.Fatalf("AuditLog should NOT have been created on fingerprint mismatch")
	}
	if tbl := r.data(projectdb.DataRequest{Action: projectdb.ActionTable, Table: "UnapprovedTable"}); tbl.Exists {
		t.Fatalf("UnapprovedTable should NOT have been created on fingerprint mismatch")
	}
}
