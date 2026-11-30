package postgres

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
)

func (f *fixture) data(req projectdb.DataRequest) projectdb.DataResult {
	f.t.Helper()
	req.Connection, req.Schema = f.req, f.schema
	return f.tester.Data(context.Background(), req)
}

func cell(r projectdb.DataResult, row int, column string) string {
	for i, c := range r.Columns {
		if c.Name == column {
			if v := r.Rows[row][i]; v != nil {
				return *v
			}
			return "<null>"
		}
	}
	return "<no column>"
}

// A project with tables created by the connector itself, so what the Data view reads is what Apply wrote.
func (f *fixture) withTables() {
	f.t.Helper()
	if res := f.apply(sampleTables(), false); !res.Applied {
		f.t.Fatalf("setup: %+v", res)
	}
}

func TestRealDataTableStatus(t *testing.T) {
	f := newFixture(t)
	if res := f.data(projectdb.DataRequest{Action: projectdb.ActionTable, Table: "Country"}); !res.OK || res.Exists {
		t.Fatalf("a table that is not there yet: %+v", res)
	}
	f.withTables()
	res := f.data(projectdb.DataRequest{Action: projectdb.ActionTable, Table: "Country"})
	if !res.OK || !res.Exists || !res.Writable || len(res.Columns) != 3 {
		t.Fatalf("%+v", res)
	}
	byName := map[string]projectdb.ColumnInfo{}
	for _, c := range res.Columns {
		byName[c.Name] = c
	}
	if !byName["Id"].ReadOnly || byName["Name"].ReadOnly || byName["Name"].Nullable || !byName["IsoCode"].Nullable {
		t.Fatalf("columns: %+v", res.Columns)
	}
	if res := f.data(projectdb.DataRequest{Action: projectdb.ActionTable, Table: "Invoice"}); !byNameReadOnly(res, "Number") {
		t.Errorf("an auto number column is filled in by the database: %+v", res.Columns)
	}
}

func byNameReadOnly(r projectdb.DataResult, name string) bool {
	for _, c := range r.Columns {
		if c.Name == name {
			return c.ReadOnly
		}
	}
	return false
}

func TestRealDataRowsRoundTrip(t *testing.T) {
	f := newFixture(t)
	f.withTables()

	insert := func(name, iso string) string {
		res := f.data(projectdb.DataRequest{Action: projectdb.ActionInsert, Table: "Country", Values: map[string]string{"Name": name, "IsoCode": iso}})
		if !res.OK || res.ID == "" {
			t.Fatalf("insert %s: %+v", name, res)
		}
		return res.ID
	}
	id := insert("Indonesia", "ID")
	insert("Japan", "JP")
	insert("Chile", "")

	list := f.data(projectdb.DataRequest{Action: projectdb.ActionList, Table: "Country"})
	if !list.OK || list.Total != 3 || len(list.Rows) != 3 || cell(list, 0, "Name") != "Indonesia" || cell(list, 0, "Id") != id {
		t.Fatalf("%+v", list)
	}
	if cell(list, 2, "IsoCode") != "<null>" {
		t.Errorf("an empty value in a nullable column must be NULL, got %q", cell(list, 2, "IsoCode"))
	}

	// Sort, page and search.
	if r := f.data(projectdb.DataRequest{Action: projectdb.ActionList, Table: "Country", Sort: "Name", Desc: true}); cell(r, 0, "Name") != "Japan" {
		t.Errorf("sorted descending by name: %s", cell(r, 0, "Name"))
	}
	page := f.data(projectdb.DataRequest{Action: projectdb.ActionList, Table: "Country", Limit: 2, Offset: 2})
	if page.Total != 3 || len(page.Rows) != 1 || cell(page, 0, "Name") != "Chile" {
		t.Errorf("second page: %+v", page)
	}
	if r := f.data(projectdb.DataRequest{Action: projectdb.ActionList, Table: "Country", Search: "japan"}); r.Total != 1 || cell(r, 0, "IsoCode") != "JP" {
		t.Errorf("search is case-insensitive: %+v", r)
	}
	if r := f.data(projectdb.DataRequest{Action: projectdb.ActionList, Table: "Country", Search: "%"}); r.Total != 0 {
		t.Errorf("a percent sign in the search is a literal character, not a wildcard: %d rows", r.Total)
	}
	if r := f.data(projectdb.DataRequest{Action: projectdb.ActionList, Table: "Country", Sort: `Name"; DROP TABLE x; --`}); !r.OK {
		t.Errorf("an unknown sort column must be ignored: %+v", r)
	}
	if r := f.data(projectdb.DataRequest{Action: projectdb.ActionList, Table: "Country", Limit: 100000}); !r.OK || len(r.Rows) != 3 {
		t.Errorf("a huge page size is clamped: %+v", r)
	}

	// Update and delete.
	if r := f.data(projectdb.DataRequest{Action: projectdb.ActionUpdate, Table: "Country", ID: id, Values: map[string]string{"Name": "Republic of Indonesia"}}); !r.OK {
		t.Fatalf("update: %+v", r)
	}
	if r := f.data(projectdb.DataRequest{Action: projectdb.ActionList, Table: "Country", Search: "Republic"}); r.Total != 1 {
		t.Errorf("the update must be visible: %+v", r)
	}
	if r := f.data(projectdb.DataRequest{Action: projectdb.ActionDelete, Table: "Country", ID: id}); !r.OK {
		t.Fatalf("delete: %+v", r)
	}
	if r := f.data(projectdb.DataRequest{Action: projectdb.ActionDelete, Table: "Country", ID: id}); r.OK || !strings.Contains(r.Message, "no longer exists") {
		t.Errorf("deleting twice: %+v", r)
	}
	if r := f.data(projectdb.DataRequest{Action: projectdb.ActionUpdate, Table: "Country", ID: "999999", Values: map[string]string{"Name": "x"}}); r.OK || !strings.Contains(r.Message, "no longer exists") {
		t.Errorf("updating a row that is gone: %+v", r)
	}
}

func TestRealDataRefusesWhatItShould(t *testing.T) {
	f := newFixture(t)
	f.withTables()
	good := map[string]string{"Name": "Peru"}

	cases := map[string]struct {
		req  projectdb.DataRequest
		want string
	}{
		"missing required column": {projectdb.DataRequest{Action: projectdb.ActionInsert, Table: "Country", Values: map[string]string{"IsoCode": "PE"}}, `"Name" is required`},
		"text too long":           {projectdb.DataRequest{Action: projectdb.ActionInsert, Table: "Country", Values: map[string]string{"Name": strings.Repeat("x", 80)}}, "too long"},
		"writing the Id":          {projectdb.DataRequest{Action: projectdb.ActionInsert, Table: "Country", Values: map[string]string{"Name": "x", "Id": "5"}}, "cannot be written"},
		"unknown column":          {projectdb.DataRequest{Action: projectdb.ActionInsert, Table: "Country", Values: map[string]string{"Nope": "x"}}, "cannot be written"},
		"injection as a column":   {projectdb.DataRequest{Action: projectdb.ActionInsert, Table: "Country", Values: map[string]string{`Name") VALUES ('x'); DROP TABLE "Country"; --`: "x"}}, "cannot be written"},
		"unknown table":           {projectdb.DataRequest{Action: projectdb.ActionList, Table: `Country"; DROP TABLE "Country`}, "does not exist"},
		"bad id":                  {projectdb.DataRequest{Action: projectdb.ActionDelete, Table: "Country", ID: "1; DROP TABLE x"}, "not a valid row Id"},
		"nothing to change":       {projectdb.DataRequest{Action: projectdb.ActionUpdate, Table: "Country", ID: "1"}, "Nothing to change"},
		"unknown action":          {projectdb.DataRequest{Action: "truncate", Table: "Country"}, "Unknown action"},
	}
	for name, tc := range cases {
		res := f.data(tc.req)
		if res.OK || !strings.Contains(res.Message, tc.want) {
			t.Errorf("%s: %+v, want %q", name, res, tc.want)
		}
	}

	// Typed columns refuse text that is not of their type, and references that point nowhere.
	peru := f.query(fmt.Sprintf(`INSERT INTO %s."Country" ("Name") VALUES ('Peru') RETURNING "Id"`, f.schema))[0][0]
	bad := f.data(projectdb.DataRequest{Action: projectdb.ActionInsert, Table: "Invoice", Values: map[string]string{"Amount": "abc"}})
	if bad.OK || !strings.Contains(bad.Message, "not valid") {
		t.Errorf("text in a number column: %+v", bad)
	}
	orphan := f.data(projectdb.DataRequest{Action: projectdb.ActionInsert, Table: "Customer", Values: map[string]string{"Name": "Ana", "CountryId": "9999"}})
	if orphan.OK || !strings.Contains(orphan.Message, "does not exist") {
		t.Errorf("a reference to nothing: %+v", orphan)
	}
	if res := f.data(projectdb.DataRequest{Action: projectdb.ActionInsert, Table: "Country", Values: good}); !res.OK {
		t.Errorf("a good row after refusals: %+v", res)
	}
	// The protected parent cannot be deleted while a child points at it.
	f.exec(fmt.Sprintf(`INSERT INTO %s."Customer" ("Name","CountryId") VALUES ('Ana', %s)`, f.schema, peru))
	if res := f.data(projectdb.DataRequest{Action: projectdb.ActionDelete, Table: "Country", ID: peru}); res.OK || !strings.Contains(res.Message, "still point") {
		t.Errorf("deleting a protected parent: %+v", res)
	}
	if got := f.query(fmt.Sprintf(`SELECT count(*) FROM %s."Country"`, f.schema)); got[0][0] != "2" {
		t.Errorf("the refused requests must not have changed anything: %v", got)
	}
}

func TestRealDataDefaultsAndGeneratedColumns(t *testing.T) {
	f := newFixture(t)
	f.withTables()
	peru := f.query(fmt.Sprintf(`INSERT INTO %s."Country" ("Name") VALUES ('Peru') RETURNING "Id"`, f.schema))[0][0]
	res := f.data(projectdb.DataRequest{Action: projectdb.ActionInsert, Table: "Customer", Values: map[string]string{"Name": "Ana", "CountryId": peru}})
	if !res.OK {
		t.Fatalf("%+v", res)
	}
	list := f.data(projectdb.DataRequest{Action: projectdb.ActionList, Table: "Customer"})
	if cell(list, 0, "Active") != "True" || cell(list, 0, "CreatedAt") == "<null>" {
		t.Errorf("the database fills in defaults: %+v", list.Rows)
	}
	// Nothing given at all uses the defaults.
	if r := f.data(projectdb.DataRequest{Action: projectdb.ActionInsert, Table: "Invoice"}); !r.OK {
		t.Errorf("a row of defaults: %+v", r)
	}
	if r := f.data(projectdb.DataRequest{Action: projectdb.ActionList, Table: "Invoice"}); cell(r, 0, "Number") != "1" || cell(r, 0, "Amount") != "10.50000000" {
		t.Errorf("auto number and default: %+v", r.Rows)
	}
}

func TestRealDataSchemaAndEngineGuards(t *testing.T) {
	f := newFixture(t)
	f.withTables()
	other := f.tester.Data(context.Background(), projectdb.DataRequest{Action: projectdb.ActionTable, Connection: f.req, Schema: "pg_catalog", Table: "pg_class"})
	if other.OK || !strings.Contains(other.Message, "not one this user can use") {
		t.Errorf("a system schema: %+v", other)
	}
	wrong := f.tester.Data(context.Background(), projectdb.DataRequest{Action: projectdb.ActionTable, Connection: projectdb.Request{Engine: "sqlite"}, Table: "x"})
	if wrong.OK || !strings.Contains(wrong.Message, "only works with PostgreSQL") {
		t.Errorf("another engine: %+v", wrong)
	}
}

func TestRealDataCanCreateTablesToo(t *testing.T) {
	f := newFixture(t)
	req := projectdb.DataRequest{Action: projectdb.ActionApply, Tables: sampleTables(), DryRun: true}
	preview := f.data(req)
	if !preview.OK || preview.Applied || len(preview.Statements) != 5 {
		t.Fatalf("%+v", preview)
	}
	req.DryRun = false
	if done := f.data(req); !done.OK || !done.Applied {
		t.Fatalf("%+v", done)
	}
}

func TestATableWithoutAnIdColumnIsReadOnly(t *testing.T) {
	f := newFixture(t)
	f.exec(fmt.Sprintf(`CREATE TABLE %s.legacy (code text, label text)`, f.schema))
	f.exec(fmt.Sprintf(`INSERT INTO %s.legacy VALUES ('a', 'Alpha')`, f.schema))
	table := f.data(projectdb.DataRequest{Action: projectdb.ActionTable, Table: "legacy"})
	if !table.Exists || table.Writable {
		t.Fatalf("%+v", table)
	}
	if list := f.data(projectdb.DataRequest{Action: projectdb.ActionList, Table: "legacy"}); !list.OK || list.Total != 1 || cell(list, 0, "label") != "Alpha" {
		t.Errorf("its rows can still be read: %+v", list)
	}
	if res := f.data(projectdb.DataRequest{Action: projectdb.ActionInsert, Table: "legacy", Values: map[string]string{"code": "b"}}); res.OK || !strings.Contains(res.Message, "read-only") {
		t.Errorf("but not changed: %+v", res)
	}
}
