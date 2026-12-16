package mysql

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"database/sql"
	"database/sql/driver"
	"encoding/pem"
	"errors"
	"io"
	"math/big"
	"net"
	"strings"
	"testing"
	"time"

	mysqldriver "github.com/go-sql-driver/mysql"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
)

// Minimal fake database/sql/driver so every MySQL/MariaDB connector path runs deterministically without a daemon.
type fakeMySQLState struct {
	version    string
	pingErr    error
	execErr    error
	queryErr   error
	countVal   int64
	tables     []string
	cols       [][]driver.Value
	liveCols   [][]driver.Value
	liveFKs    [][]driver.Value
	listRows   [][]driver.Value
	queryCols  []string
	queryRows  [][]driver.Value
	lastExec   string
	execCount  int
}

type fakeConnector struct{ st *fakeMySQLState }

func (fc *fakeConnector) Connect(context.Context) (driver.Conn, error) { return &fakeConn{st: fc.st}, nil }
func (fc *fakeConnector) Driver() driver.Driver                        { return nil }

type fakeConn struct{ st *fakeMySQLState }

func (c *fakeConn) Prepare(string) (driver.Stmt, error) { return nil, errors.New("unused") }
func (c *fakeConn) Close() error                        { return nil }
func (c *fakeConn) Begin() (driver.Tx, error)           { return &fakeTx{}, nil }
func (c *fakeConn) BeginTx(context.Context, driver.TxOptions) (driver.Tx, error) {
	return &fakeTx{}, nil
}
func (c *fakeConn) Ping(context.Context) error { return c.st.pingErr }
func (c *fakeConn) ExecContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Result, error) {
	c.st.lastExec = query
	c.st.execCount++
	if c.st.execErr != nil && !strings.HasPrefix(query, "SET SESSION") {
		return nil, c.st.execErr
	}
	return driver.RowsAffected(1), nil
}
func (c *fakeConn) QueryContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Rows, error) {
	if c.st.queryErr != nil {
		return nil, c.st.queryErr
	}
	q := strings.TrimSpace(query)
	switch {
	case q == "SELECT VERSION()":
		return &fakeRows{cols: []string{"version"}, data: [][]driver.Value{{c.st.version}}}, nil
	case strings.HasPrefix(q, "SELECT table_name FROM information_schema.tables"):
		rows := make([][]driver.Value, len(c.st.tables))
		for i, t := range c.st.tables {
			rows[i] = []driver.Value{t}
		}
		return &fakeRows{cols: []string{"table_name"}, data: rows}, nil
	case strings.HasPrefix(q, "SELECT column_name, data_type"):
		return &fakeRows{cols: []string{"column_name", "data_type", "column_type", "is_nullable", "extra"}, data: c.st.cols}, nil
	case strings.HasPrefix(q, "SELECT column_name, column_type"):
		return &fakeRows{cols: []string{"column_name", "column_type", "is_nullable", "column_default"}, data: c.st.liveCols}, nil
	case strings.HasPrefix(q, "SELECT k.constraint_name"):
		return &fakeRows{cols: []string{"constraint_name", "column_name", "referenced_table_name", "delete_rule"}, data: c.st.liveFKs}, nil
	case strings.HasPrefix(q, "SELECT COUNT(*)"):
		return &fakeRows{cols: []string{"cnt"}, data: [][]driver.Value{{c.st.countVal}}}, nil
	case strings.Contains(q, "FROM `Users`"):
		return &fakeRows{cols: []string{"Id", "Name", "Active", "BlobCol"}, data: c.st.listRows}, nil
	default:
		return &fakeRows{cols: c.st.queryCols, data: c.st.queryRows}, nil
	}
}

type fakeTx struct{}

func (fakeTx) Commit() error   { return nil }
func (fakeTx) Rollback() error { return nil }

type fakeRows struct {
	cols []string
	data [][]driver.Value
	idx  int
}

func (r *fakeRows) Columns() []string              { return r.cols }
func (r *fakeRows) Close() error                   { return nil }
func (r *fakeRows) ColumnTypeDatabaseTypeName(int) string { return "VARCHAR" }
func (r *fakeRows) Next(dest []driver.Value) error {
	if r.idx >= len(r.data) {
		return io.EOF
	}
	copy(dest, r.data[r.idx])
	r.idx++
	return nil
}

func genSelfSignedPEM(t *testing.T) (caPEM, certPEM, keyPEM string) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "db.local"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		KeyUsage:              x509.KeyUsageKeyEncipherment | x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		IsCA:                  true,
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	certB := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyB := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})
	return string(certB), string(certB), string(keyB)
}

type timeoutNetErr struct{}

func (timeoutNetErr) Error() string   { return "i/o timeout" }
func (timeoutNetErr) Timeout() bool   { return true }
func (timeoutNetErr) Temporary() bool { return true }

func TestValidationCertsAndErrors(t *testing.T) {
	ctx := context.Background()
	caPEM, certPEM, keyPEM := genSelfSignedPEM(t)

	// Cert parsing edge cases
	if _, _, p := parseCerts("PREFERRED", projectdb.SSL{Cert: "x"}, "h"); p == "" {
		t.Fatal("expected error for cert without key")
	}
	if _, _, p := parseCerts("VERIFY_CA", projectdb.SSL{}, "h"); p == "" {
		t.Fatal("expected error for missing CA")
	}
	if _, _, p := parseCerts("VERIFY_CA", projectdb.SSL{CA: "bad"}, "h"); p == "" {
		t.Fatal("expected error for invalid CA PEM")
	}
	if _, _, p := parseCerts("REQUIRED", projectdb.SSL{Cert: "bad", Key: "bad"}, "h"); p == "" {
		t.Fatal("expected error for invalid key pair")
	}
	if n, enc, p := parseCerts("DISABLED", projectdb.SSL{}, "h"); p != "" || n != "false" || enc {
		t.Fatalf("DISABLED failed: %q %v %q", n, enc, p)
	}
	if n, enc, p := parseCerts("PREFERRED", projectdb.SSL{}, "h"); p != "" || n != "preferred" || enc {
		t.Fatalf("PREFERRED failed: %q %v %q", n, enc, p)
	}
	if n, enc, p := parseCerts("REQUIRED", projectdb.SSL{}, "h"); p != "" || n != "skip-verify" || !enc {
		t.Fatalf("REQUIRED failed: %q %v %q", n, enc, p)
	}
	if n, enc, p := parseCerts("VERIFY_CA", projectdb.SSL{CA: caPEM, Cert: certPEM, Key: keyPEM}, "db.local"); p != "" || n == "" || !enc {
		t.Fatalf("VERIFY_CA failed: %q %v %q", n, enc, p)
	}
	if n, enc, p := parseCerts("VERIFY_IDENTITY", projectdb.SSL{CA: caPEM}, "db.local"); p != "" || n == "" || !enc {
		t.Fatalf("VERIFY_IDENTITY failed: %q %v %q", n, enc, p)
	}

	// describeMySQLError variants
	for _, err := range []error{
		&mysqldriver.MySQLError{Number: 1045, Message: "denied"},
		&mysqldriver.MySQLError{Number: 1049, Message: "unknown db"},
		&mysqldriver.MySQLError{Number: 9999, Message: "other"},
		timeoutNetErr{},
		&net.DNSError{Name: "db.local"},
		errors.New("dial tcp: connection refused"),
		errors.New("unexpected error"),
	} {
		if msg := describeMySQLError(err, "db.local", 3306); msg == "" {
			t.Fatalf("empty message for %v", err)
		}
	}

	// Dial validation failures
	c := New(projectdb.Config{Hosts: []string{"db.local"}}, "mysql")
	badReqs := []projectdb.Request{
		{Engine: "postgres", Host: "db.local", Port: 3306, Database: "d", Username: "u"},
		{Engine: "mysql", Host: "blocked.local", Port: 3306, Database: "d", Username: "u"},
		{Engine: "mysql", Host: "db.local", Port: 0, Database: "d", Username: "u"},
		{Engine: "mysql", Host: "db.local", Port: 3306, Database: "", Username: "u"},
		{Engine: "mysql", Host: "db.local", Port: 3306, Database: "d", Username: ""},
		{Engine: "mysql", Host: "db.local", Port: 3306, Database: "d", Username: "u", Password: strings.Repeat("x", projectdb.MaxPassword+1)},
		{Engine: "mysql", Host: "db.local", Port: 3306, Database: "d", Username: "u", SSL: projectdb.SSL{Mode: "BOGUS"}},
		{Engine: "mysql", Host: "db.local", Port: 3306, Database: "d", Username: "u", SSL: projectdb.SSL{Mode: "VERIFY_CA"}},
	}
	for _, r := range badReqs {
		if res := c.Test(ctx, r); res.OK {
			t.Fatalf("expected Test failure for %+v", r)
		}
	}
}

func TestFakeDriverEndToEndAndBuilders(t *testing.T) {
	ctx := context.Background()
	st := &fakeMySQLState{
		version:  "11.4.2-MariaDB",
		tables:   []string{"Users", "OldTable"},
		countVal: 1,
		cols: [][]driver.Value{
			{"Id", "bigint", "bigint", "NO", "auto_increment"},
			{"Name", "varchar", "varchar(50)", "NO", ""},
			{"Active", "tinyint", "tinyint(1)", "NO", ""},
			{"BlobCol", "longblob", "longblob", "YES", ""},
		},
		liveCols: [][]driver.Value{
			{"Id", "bigint", "NO", nil},
			{"Name", "varchar(50)", "NO", nil},
			{"ExtraCol", "int", "YES", "0"},
		},
		liveFKs: [][]driver.Value{
			{"Users_OrgId_fkey", "OrgId", "Orgs", "RESTRICT"},
		},
		listRows: [][]driver.Value{
			{"1", "Alice", "1", "bytes"},
		},
		queryCols: []string{"Name"},
		queryRows: [][]driver.Value{{"Alice"}, {nil}},
	}

	origOpen := sqlOpen
	sqlOpen = func(_, _ string) (*sql.DB, error) {
		return sql.OpenDB(&fakeConnector{st: st}), nil
	}
	defer func() { sqlOpen = origOpen }()

	c := New(projectdb.Config{Hosts: []string{"db.local"}}, "mariadb")
	conn := projectdb.Request{Engine: "mariadb", Host: "db.local", Port: 3306, Database: "app", Username: "root"}

	// Test OK + ping error
	if res := c.Test(ctx, conn); !res.OK || !strings.Contains(res.Message, "MariaDB") {
		t.Fatalf("Test OK failed: %+v", res)
	}
	st.pingErr = errors.New("connection refused")
	if res := c.Test(ctx, conn); res.OK {
		t.Fatal("expected Test ping failure")
	}
	st.pingErr = nil

	// Schemas & ActionTable
	if res := c.Data(ctx, projectdb.DataRequest{Action: projectdb.ActionSchemas}); !res.OK {
		t.Fatal("ActionSchemas failed")
	}
	if res := c.Data(ctx, projectdb.DataRequest{Action: projectdb.ActionTable, Connection: conn, Table: "Users"}); !res.OK || !res.Exists || !res.Writable {
		t.Fatalf("ActionTable failed: %+v", res)
	}

	// ActionList with search & sort & desc & tinyint(1) bool render
	listed := c.Data(ctx, projectdb.DataRequest{
		Action: projectdb.ActionList, Connection: conn, Table: "Users", Search: "Al_%", Sort: "Name", Desc: true,
	})
	if !listed.OK || listed.Total != 1 || *listed.Rows[0][2] != "True" {
		t.Fatalf("ActionList failed: %+v", listed)
	}

	// ActionInsert, Update, Delete, ReadOnly col, Invalid ID
	if res := c.Data(ctx, projectdb.DataRequest{Action: projectdb.ActionInsert, Connection: conn, Table: "Users", Values: map[string]string{}}); !res.OK {
		t.Fatalf("empty Insert failed: %+v", res)
	}
	if res := c.Data(ctx, projectdb.DataRequest{Action: projectdb.ActionInsert, Connection: conn, Table: "Users", Values: map[string]string{"Name": "Bob", "Active": "True"}}); !res.OK {
		t.Fatalf("populated Insert failed: %+v", res)
	}
	if res := c.Data(ctx, projectdb.DataRequest{Action: projectdb.ActionInsert, Connection: conn, Table: "Users", Values: map[string]string{"BlobCol": "x"}}); res.OK {
		t.Fatal("expected read-only BlobCol failure")
	}
	if res := c.Data(ctx, projectdb.DataRequest{Action: projectdb.ActionUpdate, Connection: conn, Table: "Users", ID: "1", Values: map[string]string{"Active": "False"}}); !res.OK {
		t.Fatalf("Update failed: %+v", res)
	}
	if res := c.Data(ctx, projectdb.DataRequest{Action: projectdb.ActionUpdate, Connection: conn, Table: "Users", ID: "bad"}); res.OK {
		t.Fatal("expected invalid Id failure")
	}
	if res := c.Data(ctx, projectdb.DataRequest{Action: projectdb.ActionDelete, Connection: conn, Table: "Users", ID: "1"}); !res.OK {
		t.Fatalf("Delete failed: %+v", res)
	}

	// ActionApply (dryRun, apply, no-op, error)
	tables := []projectdb.Table{
		{Name: "NewTbl", Columns: []projectdb.Column{
			{Name: "Title", Type: "text", Length: 40, Mandatory: true, Unique: true, Default: "hi"},
			{Name: "UserId", Type: "identifier", RefTable: "Users", DeleteRule: "delete"},
			{Name: "Created", Type: "dateTime", System: "audit"},
		}},
	}
	if res := c.Data(ctx, projectdb.DataRequest{Action: projectdb.ActionApply, Connection: conn, Tables: tables, DryRun: true}); !res.OK {
		t.Fatalf("Apply DryRun failed: %+v", res)
	}
	if res := c.Data(ctx, projectdb.DataRequest{Action: projectdb.ActionApply, Connection: conn, Tables: tables}); !res.OK || !res.Applied {
		t.Fatalf("Apply failed: %+v", res)
	}
	if res := c.Data(ctx, projectdb.DataRequest{Action: projectdb.ActionApply, Connection: conn, Tables: []projectdb.Table{{Name: "Users"}}}); !res.OK {
		t.Fatalf("Apply existing skip failed: %+v", res)
	}

	// ActionSync (dryRun, mismatch, apply) + Rollback
	prev := []projectdb.Table{{Name: "OldTable", Columns: []projectdb.Column{{Name: "X", Type: "integer"}}}}
	syncDry := c.Data(ctx, projectdb.DataRequest{Action: projectdb.ActionSync, Connection: conn, Tables: tables, PreviousTables: prev, DryRun: true})
	if !syncDry.OK || syncDry.PlanFingerprint == "" {
		t.Fatalf("Sync DryRun failed: %+v", syncDry)
	}
	if mis := c.Data(ctx, projectdb.DataRequest{Action: projectdb.ActionSync, Connection: conn, Tables: tables, PreviousTables: prev, ExpectedPlanFingerprint: "bad"}); !mis.PlanMismatch {
		t.Fatalf("expected PlanMismatch, got %+v", mis)
	}
	if syn := c.Data(ctx, projectdb.DataRequest{Action: projectdb.ActionSync, Connection: conn, Tables: tables, PreviousTables: prev, ExpectedPlanFingerprint: syncDry.PlanFingerprint}); !syn.OK || !syn.Applied {
		t.Fatalf("Sync apply failed: %+v", syn)
	}
	if rb := c.Data(ctx, projectdb.DataRequest{Action: projectdb.ActionRollback, Connection: conn, RollbackStatements: syncDry.Statements}); !rb.OK || !rb.Applied {
		t.Fatalf("Rollback failed: %+v", rb)
	}
	if rbEmpty := c.Data(ctx, projectdb.DataRequest{Action: projectdb.ActionRollback, Connection: conn}); rbEmpty.OK {
		t.Fatal("expected empty rollback failure")
	}

	// ActionQuery (SELECT readonly, EXEC, empty SQL, comment helpers)
	param := "Alice"
	if q := c.Data(ctx, projectdb.DataRequest{Action: projectdb.ActionQuery, Connection: conn, SQL: "/* c */ SELECT Name FROM Users", ReadOnly: true, Params: []*string{&param, nil}}); !q.OK || len(q.Rows) != 2 {
		t.Fatalf("Query SELECT failed: %+v", q)
	}
	if q := c.Data(ctx, projectdb.DataRequest{Action: projectdb.ActionQuery, Connection: conn, SQL: "UPDATE Users SET Name='B'"}); !q.OK || q.RowsAffected != 1 {
		t.Fatalf("Query EXEC failed: %+v", q)
	}
	if q := c.Data(ctx, projectdb.DataRequest{Action: projectdb.ActionQuery, Connection: conn, SQL: ""}); q.OK {
		t.Fatal("expected empty query fail")
	}
	if stripLeadingSQLComments("-- x\n# y\n/* z */ SELECT 1") != "SELECT 1" {
		t.Fatal("stripLeadingSQLComments mismatch")
	}
	if !queryReturnsRows("SHOW TABLES") || queryReturnsRows("DELETE FROM t") {
		t.Fatal("queryReturnsRows mismatch")
	}
	if boundQueryRows(0) != projectdb.DefaultQueryRows || boundQueryRows(999999) != projectdb.MaxQueryRows {
		t.Fatal("boundQueryRows mismatch")
	}

	// Direct pure builder helpers (sqlType, fkName, BuildPlan errors, BuildSyncPlan alter/normalize)
	for _, tp := range []string{"text", "email", "phoneNumber", "integer", "longInteger", "identifier", "decimal", "currency", "boolean", "date", "time", "dateTime", "binary"} {
		if _, err := sqlType(projectdb.Column{Name: "C", Type: tp}); err != nil {
			t.Fatalf("sqlType(%q): %v", tp, err)
		}
	}
	if _, err := sqlType(projectdb.Column{Name: "C", Type: "bad"}); err == nil {
		t.Fatal("expected sqlType error")
	}
	if fn := fkName(strings.Repeat("VeryLongTableName", 4), "ColumnName"); len(fn) > maxIdentifier {
		t.Fatalf("fkName too long: %d", len(fn))
	}
	if normalizeMySQLType("integer") != "int" || normalizeMySQLType("numeric(10,2)") != "decimal(10,2)" {
		t.Fatal("normalizeMySQLType mismatch")
	}
	if normalizeMySQLDefault("'5'") != "5" || normalizeMySQLDefault("'12:30'") != "'12:30:00'" || normalizeMySQLDefault("'2025-01-01 12:30'") != "'2025-01-01 12:30:00'" {
		t.Fatal("normalizeMySQLDefault mismatch")
	}
	if upperFirst("") != "" || upperFirst("abc") != "Abc" {
		t.Fatal("upperFirst mismatch")
	}
}

func TestMySQLMoreBranches(t *testing.T) {
	ctx := context.Background()

	// buildLiveColumnDef & BuildSyncPlan alter column + drop column + drop/re-add changed FK
	if s := buildLiveColumnDef("`C`", LiveColumn{Name: "C", TypeSQL: "datetime", Nullable: false, HasDef: true, Default: "current_timestamp()"}); !strings.Contains(s, "DEFAULT CURRENT_TIMESTAMP") {
		t.Fatalf("buildLiveColumnDef audit: %q", s)
	}
	if s := buildLiveColumnDef("`C`", LiveColumn{Name: "C", TypeSQL: "int", Nullable: true, HasDef: true, Default: "42"}); !strings.Contains(s, "DEFAULT 42") {
		t.Fatalf("buildLiveColumnDef num: %q", s)
	}
	if s := buildLiveColumnDef("`C`", LiveColumn{Name: "C", TypeSQL: "varchar(10)", Nullable: true, HasDef: true, Default: "abc"}); !strings.Contains(s, "DEFAULT 'abc'") {
		t.Fatalf("buildLiveColumnDef str: %q", s)
	}

	live := LiveState{
		Tables: map[string]LiveTable{
			"Orders": {
				Name: "Orders",
				Columns: map[string]LiveColumn{
					"Id":     {Name: "Id", TypeSQL: "bigint", Nullable: false},
					"Status": {Name: "Status", TypeSQL: "varchar(10)", Nullable: true, HasDef: false},
					"UserId": {Name: "UserId", TypeSQL: "bigint", Nullable: true},
					"Legacy": {Name: "Legacy", TypeSQL: "text", Nullable: true},
				},
				FKs: map[string]LiveFK{
					"UserId": {Name: "Orders_UserId_fkey", Column: "UserId", RefTable: "Users", DeleteRule: "RESTRICT"},
				},
			},
		},
	}
	syncReq := projectdb.DataRequest{
		Tables: []projectdb.Table{
			{
				Name: "Orders",
				Columns: []projectdb.Column{
					{Name: "Status", Type: "text", Length: 30, Mandatory: true, Default: "open"},
					{Name: "UserId", Type: "identifier", RefTable: "Users", DeleteRule: "delete"},
					{Name: "Added", Type: "integer", AutoNumber: true},
				},
			},
			{Name: "Users"},
		},
	}
	stmts, err := BuildSyncPlan(syncReq, live)
	if err != nil || len(stmts) < 5 {
		t.Fatalf("BuildSyncPlan alter/drop/FK failed: %+v err=%v", stmts, err)
	}

	// BuildPlan errors: empty, dup table, bad ident, dup col, missing ref, autonumber
	if _, err := BuildPlan(nil, nil); err == nil {
		t.Fatal("expected empty error")
	}
	if _, err := BuildPlan([]projectdb.Table{{Name: "A"}, {Name: "a"}}, nil); err == nil {
		t.Fatal("expected dup table error")
	}
	if _, err := BuildPlan([]projectdb.Table{{Name: ""}}, nil); err == nil {
		t.Fatal("expected empty ident error")
	}
	if _, err := BuildPlan([]projectdb.Table{{Name: strings.Repeat("x", 65)}}, nil); err == nil {
		t.Fatal("expected long ident error")
	}
	if _, err := BuildPlan([]projectdb.Table{{Name: "a\x00b"}}, nil); err == nil {
		t.Fatal("expected control ident error")
	}
	if _, err := BuildPlan([]projectdb.Table{{Name: "A", Columns: []projectdb.Column{{Name: "Id", Type: "integer"}}}}, nil); err == nil {
		t.Fatal("expected dup Id col error")
	}
	if _, err := BuildPlan([]projectdb.Table{{Name: "A", Columns: []projectdb.Column{{Name: "RefId", Type: "identifier", RefTable: "Missing"}}}}, nil); err == nil {
		t.Fatal("expected missing ref error")
	}

	// Fake driver error cases (queryErr, execErr, missing table, no Id table, truncation, unknown action)
	st := &fakeMySQLState{
		cols: [][]driver.Value{
			{"Name", "varchar", "varchar(50)", "YES", ""},
		},
		queryCols: []string{"Name"},
		queryRows: [][]driver.Value{{"r1"}, {"r2"}, {"r3"}},
	}
	origOpen := sqlOpen
	sqlOpen = func(_, _ string) (*sql.DB, error) { return sql.OpenDB(&fakeConnector{st: st}), nil }
	defer func() { sqlOpen = origOpen }()

	c := New(projectdb.Config{Hosts: []string{"db.local"}}, "mysql")
	conn := projectdb.Request{Engine: "mysql", Host: "db.local", Port: 3306, Database: "app", Username: "root"}

	if r := c.Data(ctx, projectdb.DataRequest{Action: projectdb.ActionInsert, Connection: conn, Table: "NoID"}); r.OK {
		t.Fatal("expected error for table without Id")
	}
	if r := c.Data(ctx, projectdb.DataRequest{Action: "unknown", Connection: conn, Table: "NoID"}); r.OK {
		t.Fatal("expected unknown action failure")
	}
	if q := c.Data(ctx, projectdb.DataRequest{Action: projectdb.ActionQuery, Connection: conn, SQL: "SELECT Name FROM T", MaxRows: 1}); !q.OK || !q.Truncated {
		t.Fatalf("expected truncated SELECT result, got %+v", q)
	}
	st.execErr = errors.New("boom")
	if r := c.Data(ctx, projectdb.DataRequest{Action: projectdb.ActionQuery, Connection: conn, SQL: "DELETE FROM T"}); r.OK {
		t.Fatal("expected exec failure")
	}
	if r := c.Data(ctx, projectdb.DataRequest{Action: projectdb.ActionRollback, Connection: conn, RollbackStatements: []projectdb.Statement{{Table: "T", SQL: "DROP TABLE T"}}}); r.OK {
		t.Fatal("expected rollback exec failure")
	}
	st.execErr = nil
	st.queryErr = errors.New("query boom")
	if r := c.Data(ctx, projectdb.DataRequest{Action: projectdb.ActionTable, Connection: conn, Table: "T"}); r.OK {
		t.Fatal("expected describe error")
	}
	if r := c.Data(ctx, projectdb.DataRequest{Action: projectdb.ActionSync, Connection: conn}); r.OK {
		t.Fatal("expected sync inspect error")
	}
}

