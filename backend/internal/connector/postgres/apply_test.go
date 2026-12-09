package postgres

import (
	"context"
	"fmt"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

// These tests create real tables, so they need a server (see realPostgres) and work in a schema of their own that
// is dropped afterwards. The user must be allowed to create schemas, as the shared-postgres owner is.

type fixture struct {
	t      *testing.T
	admin  *pgconn.PgConn
	schema string
	tester *Connector
	req    projectdb.Request
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	tester, req := realPostgres(t)
	ctx := context.Background()
	admin, err := pgconn.Connect(ctx, fmt.Sprintf("host=%s port=%d user=%s password=%s dbname=%s sslmode=disable", req.Host, req.Port, req.Username, req.Password, req.Database))
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{t: t, admin: admin, schema: "apply_" + strings.ToLower(strings.ReplaceAll(t.Name(), "/", "_")), tester: tester, req: req}
	f.exec("DROP SCHEMA IF EXISTS " + f.schema + " CASCADE")
	f.exec("CREATE SCHEMA " + f.schema)
	t.Cleanup(func() {
		f.exec("DROP SCHEMA IF EXISTS " + f.schema + " CASCADE")
		_ = admin.Close(ctx)
	})
	return f
}

func (f *fixture) exec(sql string) {
	f.t.Helper()
	if _, err := f.admin.Exec(context.Background(), sql).ReadAll(); err != nil {
		f.t.Fatalf("%s: %v", sql, err)
	}
}

func (f *fixture) try(sql string) error {
	_, err := f.admin.Exec(context.Background(), sql).ReadAll()
	return err
}

func (f *fixture) query(sql string) [][]string {
	f.t.Helper()
	rr := f.admin.Exec(context.Background(), sql).ReadAll
	results, err := rr()
	if err != nil {
		f.t.Fatalf("%s: %v", sql, err)
	}
	var rows [][]string
	for _, res := range results {
		for _, row := range res.Rows {
			var cells []string
			for _, c := range row {
				cells = append(cells, string(c))
			}
			rows = append(rows, cells)
		}
	}
	return rows
}

func (f *fixture) apply(tables []projectdb.Table, dryRun bool) projectdb.ApplyResult {
	return f.tester.Apply(context.Background(), projectdb.ApplyRequest{Connection: f.req, Schema: f.schema, Tables: tables, DryRun: dryRun})
}

func (f *fixture) tableNames() string {
	var names []string
	for _, r := range f.query(fmt.Sprintf("SELECT table_name FROM information_schema.tables WHERE table_schema = '%s' ORDER BY 1", f.schema)) {
		names = append(names, r[0])
	}
	return strings.Join(names, ",")
}

func sampleTables() []projectdb.Table {
	name := col("Name", "text")
	name.Mandatory = true
	code := col("IsoCode", "text")
	code.Length = 2
	owner := col("OwnerId", "identifier")
	owner.RefTable, owner.DeleteRule = "Customer", "delete"
	country := col("CountryId", "identifier")
	country.RefTable, country.Mandatory = "Country", true
	active := col("Active", "boolean")
	active.Default = "True"
	created := col("CreatedAt", "dateTime")
	created.System, created.Mandatory = "audit", true
	number := col("Number", "integer")
	number.AutoNumber = true
	amount := col("Amount", "currency")
	amount.Default = "10.50"
	return []projectdb.Table{
		{Name: "Country", Columns: []projectdb.Column{name, code}},
		{Name: "Customer", Columns: []projectdb.Column{name, country, active, created}},
		{Name: "Invoice", Columns: []projectdb.Column{number, amount, owner}},
	}
}

func TestRealApplyDryRunChangesNothing(t *testing.T) {
	f := newFixture(t)
	res := f.apply(sampleTables(), true)
	if !res.OK || res.Applied || len(res.Statements) != 5 || !strings.Contains(res.Message, "3 tables will be created") {
		t.Fatalf("%+v", res)
	}
	if got := f.tableNames(); got != "" {
		t.Fatalf("a dry run created %q", got)
	}
}

func TestRealApplyCreatesWorkingTables(t *testing.T) {
	f := newFixture(t)
	res := f.apply(sampleTables(), false)
	if !res.OK || !res.Applied || !strings.Contains(res.Message, "Created 3 tables") {
		t.Fatalf("%+v", res)
	}
	if got := f.tableNames(); got != "Country,Customer,Invoice" {
		t.Fatalf("tables: %s", got)
	}

	// Column types, defaults and the automatic primary key.
	types := map[string]string{}
	for _, r := range f.query(fmt.Sprintf("SELECT table_name || '.' || column_name, data_type || ':' || is_nullable || ':' || coalesce(column_default,'') FROM information_schema.columns WHERE table_schema='%s'", f.schema)) {
		types[r[0]] = r[1]
	}
	for col, want := range map[string]string{
		"Country.Id":         "bigint:NO:",
		"Country.Name":       "character varying:NO:",
		"Country.IsoCode":    "character varying:YES:",
		"Customer.Active":    "boolean:YES:true",
		"Customer.CreatedAt": "timestamp without time zone:NO:",
		"Invoice.Amount":     "numeric:YES:10.50",
		"Invoice.OwnerId":    "bigint:YES:",
	} {
		if got := types[col]; !strings.HasPrefix(got, strings.TrimSuffix(want, ":")) {
			t.Errorf("%s: %q, want prefix %q", col, got, want)
		}
	}
	if pk := f.query(fmt.Sprintf("SELECT count(*) FROM pg_constraint c JOIN pg_namespace n ON n.oid=c.connamespace WHERE n.nspname='%s' AND c.contype='p'", f.schema)); pk[0][0] != "3" {
		t.Errorf("every table needs a primary key, found %v", pk)
	}
	if id := f.query(fmt.Sprintf("SELECT is_identity FROM information_schema.columns WHERE table_schema='%s' AND table_name='Invoice' AND column_name='Number'", f.schema)); id[0][0] != "YES" {
		t.Errorf("an auto number column must be an identity column: %v", id)
	}

	// The data behaves: defaults fill in, the audit column fills itself, and the delete rules are enforced.
	s := f.schema
	f.exec(fmt.Sprintf(`INSERT INTO %s."Country" ("Name","IsoCode") VALUES ('Indonesia','ID')`, s))
	f.exec(fmt.Sprintf(`INSERT INTO %s."Customer" ("Name","CountryId") VALUES ('Budi', 1)`, s))
	f.exec(fmt.Sprintf(`INSERT INTO %s."Invoice" ("OwnerId") VALUES (1)`, s))
	if got := f.query(fmt.Sprintf(`SELECT "Active", "CreatedAt" IS NOT NULL FROM %s."Customer"`, s)); got[0][0] != "t" || got[0][1] != "t" {
		t.Errorf("defaults: %v", got)
	}
	if got := f.query(fmt.Sprintf(`SELECT "Number", "Amount" FROM %s."Invoice"`, s)); got[0][0] != "1" || got[0][1] != "10.50000000" {
		t.Errorf("auto number and default: %v", got)
	}
	if err := f.try(fmt.Sprintf(`INSERT INTO %s."Customer" ("Name","CountryId") VALUES ('X', 999)`, s)); err == nil {
		t.Error("a reference to a missing row must be refused")
	}
	if err := f.try(fmt.Sprintf(`DELETE FROM %s."Country"`, s)); err == nil {
		t.Error("Protect: a country still used by a customer must not be deletable")
	}
	f.exec(fmt.Sprintf(`DELETE FROM %s."Customer"`, s))
	if got := f.query(fmt.Sprintf(`SELECT count(*) FROM %s."Invoice"`, s)); got[0][0] != "0" {
		t.Errorf("Delete: invoices of a deleted customer must go too, %v left", got)
	}
}

func TestRealApplyIsRepeatableAndOnlyCreates(t *testing.T) {
	f := newFixture(t)
	tables := sampleTables()
	if res := f.apply(tables, false); !res.Applied {
		t.Fatalf("%+v", res)
	}
	f.exec(fmt.Sprintf(`INSERT INTO %s."Country" ("Name") VALUES ('Keep me')`, f.schema))

	again := f.apply(tables, false)
	if !again.OK || again.Applied || !strings.Contains(again.Message, "already exists") {
		t.Fatalf("a second run: %+v", again)
	}
	// A column added in the editor does not alter the existing table, and its data stays.
	tables[0].Columns = append(tables[0].Columns, col("Continent", "text"))
	extra := projectdb.Table{Name: "Region", Columns: []projectdb.Column{col("Name", "text")}}
	res := f.apply(append(tables, extra), false)
	if !res.OK || !res.Applied || !strings.Contains(res.Message, "Created 1 table ") {
		t.Fatalf("only the new table: %+v", res)
	}
	if got := f.tableNames(); got != "Country,Customer,Invoice,Region" {
		t.Fatalf("tables: %s", got)
	}
	if got := f.query(fmt.Sprintf(`SELECT count(*) FROM information_schema.columns WHERE table_schema='%s' AND table_name='Country' AND column_name='Continent'`, f.schema)); got[0][0] != "0" {
		t.Error("an existing table must not be altered")
	}
	if got := f.query(fmt.Sprintf(`SELECT "Name" FROM %s."Country"`, f.schema)); got[0][0] != "Keep me" {
		t.Errorf("existing data: %v", got)
	}
}

func TestRealApplyIsAllOrNothing(t *testing.T) {
	f := newFixture(t)
	// A sequence is not a table, so the plan does not see it, but the name is taken: the second CREATE fails.
	f.exec(fmt.Sprintf(`CREATE SEQUENCE %s."Taken"`, f.schema))
	res := f.apply([]projectdb.Table{{Name: "Fine", Columns: []projectdb.Column{col("Name", "text")}}, {Name: "Taken", Columns: []projectdb.Column{col("Name", "text")}}}, false)
	if res.OK || res.Applied || !strings.Contains(res.Message, "Nothing was created") {
		t.Fatalf("%+v", res)
	}
	if got := f.tableNames(); got != "" {
		t.Fatalf("the first table must have been rolled back, found %q", got)
	}
}

func TestRealApplyRefusesWhatItShould(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	tables := []projectdb.Table{{Name: "A", Columns: []projectdb.Column{col("Name", "text")}}}

	unlisted := f.tester.Apply(ctx, projectdb.ApplyRequest{Connection: f.req, Schema: "no_such_schema", Tables: tables})
	if unlisted.OK || !strings.Contains(unlisted.Message, "not one of them") {
		t.Errorf("an unlisted schema: %+v", unlisted)
	}
	if res := f.tester.Apply(ctx, projectdb.ApplyRequest{Connection: f.req, Schema: "pg_catalog", Tables: tables}); res.OK {
		t.Errorf("a system schema: %+v", res)
	}
	bad := f.tester.Apply(ctx, projectdb.ApplyRequest{Connection: f.req, Schema: f.schema, Tables: []projectdb.Table{{Name: "A", Columns: []projectdb.Column{col("S", "structure")}}}})
	if bad.OK || !strings.Contains(bad.Message, "cannot store") {
		t.Errorf("a column type a table cannot hold: %+v", bad)
	}
	other := f.tester.Apply(ctx, projectdb.ApplyRequest{Connection: projectdb.Request{Engine: "sqlite", Database: "x.db"}, Tables: tables})
	if other.OK || !strings.Contains(other.Message, "only works with PostgreSQL") {
		t.Errorf("another engine: %+v", other)
	}
	if got := f.tableNames(); got != "" {
		t.Fatalf("refused requests created %q", got)
	}
}

func TestRealApplyNeedsTheCreatePrivilege(t *testing.T) {
	f := newFixture(t)
	// A schema the user can see (USAGE) but not create in.
	f.exec(`DO $$ BEGIN IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'apply_reader') THEN CREATE ROLE apply_reader LOGIN PASSWORD 'reader-pass'; END IF; END $$`)
	f.exec(fmt.Sprintf(`GRANT USAGE ON SCHEMA %s TO apply_reader`, f.schema))
	t.Cleanup(func() { _ = f.try("DROP OWNED BY apply_reader"); _ = f.try("DROP ROLE IF EXISTS apply_reader") })

	req := f.req
	req.Username, req.Password = "apply_reader", "reader-pass"
	res := f.tester.Apply(context.Background(), projectdb.ApplyRequest{Connection: req, Schema: f.schema, Tables: []projectdb.Table{{Name: "A"}}})
	if res.OK || !strings.Contains(res.Message, "may not create tables") {
		t.Fatalf("%+v", res)
	}
}
