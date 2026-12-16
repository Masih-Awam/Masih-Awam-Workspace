package postgres

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgproto3"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
)

type mockPGResult struct {
	cols    []string
	oids    []uint32
	rows    [][][]byte
	tag     string
	pgErr   *pgproto3.ErrorResponse
}

type mockPGServer struct {
	ln      net.Listener
	host    string
	port    int
	mu      sync.Mutex
	handler func(sql string) mockPGResult
	wg      sync.WaitGroup
}

func startMockPGServer(t *testing.T, handler func(sql string) mockPGResult) *mockPGServer {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().(*net.TCPAddr)
	s := &mockPGServer{
		ln:      ln,
		host:    addr.IP.String(),
		port:    addr.Port,
		handler: handler,
	}
	s.wg.Add(1)
	go s.serve()
	t.Cleanup(func() {
		_ = ln.Close()
		s.wg.Wait()
	})
	return s
}

func (s *mockPGServer) serve() {
	defer s.wg.Done()
	for {
		c, err := s.ln.Accept()
		if err != nil {
			return
		}
		s.wg.Add(1)
		go func(conn net.Conn) {
			defer s.wg.Done()
			defer func() { _ = conn.Close() }()
			s.handleConn(conn)
		}(c)
	}
}

func (s *mockPGServer) handleConn(conn net.Conn) {
	b := pgproto3.NewBackend(conn, conn)
	for {
		msg, err := b.ReceiveStartupMessage()
		if err != nil {
			return
		}
		if _, isSSL := msg.(*pgproto3.SSLRequest); isSSL {
			_, _ = conn.Write([]byte("N"))
			continue
		}
		break
	}
	b.Send(&pgproto3.AuthenticationOk{})
	b.Send(&pgproto3.ParameterStatus{Name: "server_version", Value: "16.4"})
	b.Send(&pgproto3.ReadyForQuery{TxStatus: 'I'})
	if err := b.Flush(); err != nil {
		return
	}

	var parsedSQL string
	for {
		msg, err := b.Receive()
		if err != nil {
			return
		}
		switch m := msg.(type) {
		case *pgproto3.Terminate:
			return
		case *pgproto3.Query:
			for _, part := range splitSimpleQueries(m.String) {
				s.sendResult(b, part, false)
			}
			b.Send(&pgproto3.ReadyForQuery{TxStatus: 'I'})
			_ = b.Flush()
		case *pgproto3.Parse:
			parsedSQL = m.Query
			b.Send(&pgproto3.ParseComplete{})
		case *pgproto3.Bind:
			b.Send(&pgproto3.BindComplete{})
		case *pgproto3.Describe:
			// RowDescription / NoData is emitted cleanly during Execute or here if needed.
			s.mu.Lock()
			res := s.handler(parsedSQL)
			s.mu.Unlock()
			if res.pgErr == nil {
				if len(res.cols) > 0 {
					b.Send(makeRowDesc(res.cols, res.oids))
				} else {
					b.Send(&pgproto3.NoData{})
				}
			}
		case *pgproto3.Execute:
			s.sendResult(b, parsedSQL, true)
		case *pgproto3.Sync:
			b.Send(&pgproto3.ReadyForQuery{TxStatus: 'I'})
			_ = b.Flush()
		}
	}
}

func splitSimpleQueries(sql string) []string {
	parts := strings.Split(sql, ";")
	var out []string
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return []string{sql}
	}
	return out
}

func makeRowDesc(cols []string, oids []uint32) *pgproto3.RowDescription {
	fields := make([]pgproto3.FieldDescription, len(cols))
	for i, c := range cols {
		oid := uint32(25)
		if i < len(oids) && oids[i] != 0 {
			oid = oids[i]
		}
		fields[i] = pgproto3.FieldDescription{
			Name:                 []byte(c),
			DataTypeOID:          oid,
			DataTypeSize:         -1,
			TypeModifier:         -1,
			Format:               0,
		}
	}
	return &pgproto3.RowDescription{Fields: fields}
}

func (s *mockPGServer) sendResult(b *pgproto3.Backend, sql string, extended bool) {
	s.mu.Lock()
	res := s.handler(sql)
	s.mu.Unlock()

	if res.pgErr != nil {
		b.Send(res.pgErr)
		return
	}
	if !extended && len(res.cols) > 0 {
		b.Send(makeRowDesc(res.cols, res.oids))
	}
	for _, r := range res.rows {
		b.Send(&pgproto3.DataRow{Values: r})
	}
	tag := res.tag
	if tag == "" {
		if len(res.rows) > 0 {
			tag = fmt.Sprintf("SELECT %d", len(res.rows))
		} else {
			tag = "OK"
		}
	}
	b.Send(&pgproto3.CommandComplete{CommandTag: []byte(tag)})
}

func (s *mockPGServer) connReq() projectdb.Request {
	return projectdb.Request{
		Engine:   "postgres",
		Host:     s.host,
		Port:     s.port,
		Database: "appdb",
		Username: "postgres",
		Password: "pw",
		SSL:      projectdb.SSL{Mode: "disable"},
	}
}

func defaultPGHandler(sql string) mockPGResult {
	switch {
	case strings.HasPrefix(sql, "SHOW server_version"):
		return mockPGResult{cols: []string{"server_version"}, rows: [][][]byte{{[]byte("16.4")}}}
	case strings.Contains(sql, "FROM pg_catalog.pg_namespace") && strings.Contains(sql, "has_schema_privilege"):
		return mockPGResult{cols: []string{"nspname"}, rows: [][][]byte{{[]byte("public")}}}
	case strings.Contains(sql, "has_schema_privilege(current_user, $1, 'CREATE')"):
		return mockPGResult{cols: []string{"has_schema_privilege"}, rows: [][][]byte{{[]byte("t")}}}
	case strings.Contains(sql, "FROM pg_catalog.pg_class"):
		return mockPGResult{cols: []string{"relname"}, rows: [][][]byte{{[]byte("Users")}}}
	case strings.Contains(sql, "FROM information_schema.columns") && strings.Contains(sql, "udt_name"):
		return mockPGResult{
			cols: []string{"column_name", "udt_name", "is_nullable", "is_identity", "column_default", "data_type"},
			rows: [][][]byte{
				{[]byte("Id"), []byte("int8"), []byte("NO"), []byte("YES"), []byte(""), []byte("bigint")},
				{[]byte("Name"), []byte("varchar"), []byte("NO"), []byte("NO"), []byte(""), []byte("character varying")},
				{[]byte("Active"), []byte("bool"), []byte("NO"), []byte("NO"), []byte("true"), []byte("boolean")},
				{[]byte("RawBin"), []byte("bytea"), []byte("YES"), []byte("NO"), []byte(""), []byte("bytea")},
			},
		}
	case strings.Contains(sql, "FROM pg_catalog.pg_attribute"):
		return mockPGResult{
			cols: []string{"attname", "type", "nullable", "def", "hasdef"},
			rows: [][][]byte{
				{[]byte("Id"), []byte("bigint"), []byte("f"), []byte(""), []byte("f")},
				{[]byte("Name"), []byte("character varying(50)"), []byte("f"), []byte(""), []byte("f")},
			},
		}
	case strings.Contains(sql, "FROM pg_catalog.pg_constraint"):
		return mockPGResult{
			cols: []string{"conname", "attname", "nspname", "relname", "deltype"},
			rows: [][][]byte{},
		}
	case strings.Contains(sql, "SELECT count(*)"):
		return mockPGResult{cols: []string{"count"}, rows: [][][]byte{{[]byte("1")}}}
	case strings.Contains(sql, `FROM "public"."Users"`):
		return mockPGResult{
			cols: []string{"Id", "Name", "Active", "RawBin"},
			rows: [][][]byte{{[]byte("1"), []byte("Alice"), []byte("t"), nil}},
		}
	case strings.HasPrefix(sql, "INSERT INTO"):
		return mockPGResult{cols: []string{"Id"}, rows: [][][]byte{{[]byte("7")}}, tag: "INSERT 0 1"}
	case strings.HasPrefix(sql, "UPDATE "), strings.HasPrefix(sql, "DELETE "):
		return mockPGResult{tag: strings.SplitN(sql, " ", 2)[0] + " 1"}
	case strings.HasPrefix(sql, "SELECT"):
		return mockPGResult{
			cols: []string{"Name", "Flag"},
			oids: []uint32{25, 16},
			rows: [][][]byte{{[]byte("Alice"), []byte("t")}, {nil, []byte("f")}},
		}
	default:
		return mockPGResult{tag: strings.Fields(sql)[0]}
	}
}

func TestPostgresWireEndToEnd(t *testing.T) {
	ctx := context.Background()
	srv := startMockPGServer(t, defaultPGHandler)
	c := New(projectdb.Config{Hosts: []string{srv.host}})
	conn := srv.connReq()

	// Test OK + schemas
	if res := c.Test(ctx, conn); !res.OK || len(res.Schemas) != 1 || !strings.Contains(res.Message, "16.4") {
		t.Fatalf("Test failed: %+v", res)
	}

	// Apply: wrong engine, invalid schema, DryRun, Apply, all-exist skip
	if res := c.Apply(ctx, projectdb.ApplyRequest{Connection: projectdb.Request{Engine: "mysql"}}); res.OK {
		t.Fatal("expected wrong engine error")
	}
	if res := c.Apply(ctx, projectdb.ApplyRequest{Connection: conn, Schema: "missing"}); res.OK {
		t.Fatal("expected unknown schema error")
	}
	newTables := []projectdb.Table{
		{Name: "Orders", Columns: []projectdb.Column{
			{Name: "Title", Type: "text", Length: 60, Mandatory: true},
			{Name: "UserId", Type: "identifier", RefTable: "Users", DeleteRule: "delete"},
		}},
	}
	if res := c.Apply(ctx, projectdb.ApplyRequest{Connection: conn, Schema: "public", Tables: newTables, DryRun: true}); !res.OK {
		t.Fatalf("Apply DryRun failed: %+v", res)
	}
	if res := c.Apply(ctx, projectdb.ApplyRequest{Connection: conn, Schema: "public", Tables: newTables}); !res.OK || !res.Applied {
		t.Fatalf("Apply failed: %+v", res)
	}
	if res := c.Apply(ctx, projectdb.ApplyRequest{Connection: conn, Schema: "public", Tables: []projectdb.Table{{Name: "Users"}}}); !res.OK || res.Applied {
		t.Fatalf("Apply existing skip failed: %+v", res)
	}

	// Data: wrong engine, Schemas, Table, List, Insert, Update, Delete, Apply, Unknown
	if r := c.Data(ctx, projectdb.DataRequest{Connection: projectdb.Request{Engine: "mysql"}}); r.OK {
		t.Fatal("expected wrong engine error")
	}
	if r := c.Data(ctx, projectdb.DataRequest{Action: projectdb.ActionSchemas, Connection: conn}); !r.OK || len(r.Schemas) != 1 {
		t.Fatalf("ActionSchemas failed: %+v", r)
	}
	if r := c.Data(ctx, projectdb.DataRequest{Action: projectdb.ActionTable, Connection: conn, Schema: "public", Table: "Users"}); !r.OK || !r.Exists || !r.Writable {
		t.Fatalf("ActionTable failed: %+v", r)
	}
	if r := c.Data(ctx, projectdb.DataRequest{Action: projectdb.ActionList, Connection: conn, Schema: "public", Table: "Users", Search: "Al_%", Sort: "Name", Desc: true}); !r.OK || *r.Rows[0][2] != "True" {
		t.Fatalf("ActionList failed: %+v", r)
	}
	if r := c.Data(ctx, projectdb.DataRequest{Action: projectdb.ActionInsert, Connection: conn, Schema: "public", Table: "Users", Values: map[string]string{}}); !r.OK || r.ID != "7" {
		t.Fatalf("Insert default values failed: %+v", r)
	}
	if r := c.Data(ctx, projectdb.DataRequest{Action: projectdb.ActionInsert, Connection: conn, Schema: "public", Table: "Users", Values: map[string]string{"Name": "Bob", "Active": "true"}}); !r.OK {
		t.Fatalf("Insert values failed: %+v", r)
	}
	if r := c.Data(ctx, projectdb.DataRequest{Action: projectdb.ActionInsert, Connection: conn, Schema: "public", Table: "Users", Values: map[string]string{"RawBin": "x"}}); r.OK {
		t.Fatal("expected read-only RawBin failure")
	}
	if r := c.Data(ctx, projectdb.DataRequest{Action: projectdb.ActionUpdate, Connection: conn, Schema: "public", Table: "Users", ID: "1", Values: map[string]string{"Name": "Bob"}}); !r.OK {
		t.Fatalf("Update failed: %+v", r)
	}
	if r := c.Data(ctx, projectdb.DataRequest{Action: projectdb.ActionUpdate, Connection: conn, Schema: "public", Table: "Users", ID: "bad"}); r.OK {
		t.Fatal("expected bad Id error")
	}
	if r := c.Data(ctx, projectdb.DataRequest{Action: projectdb.ActionUpdate, Connection: conn, Schema: "public", Table: "Users", ID: "1"}); r.OK {
		t.Fatal("expected empty values error")
	}
	if r := c.Data(ctx, projectdb.DataRequest{Action: projectdb.ActionDelete, Connection: conn, Schema: "public", Table: "Users", ID: "1"}); !r.OK {
		t.Fatalf("Delete failed: %+v", r)
	}
	if r := c.Data(ctx, projectdb.DataRequest{Action: projectdb.ActionDelete, Connection: conn, Schema: "public", Table: "Users", ID: "bad"}); r.OK {
		t.Fatal("expected bad Id delete error")
	}
	if r := c.Data(ctx, projectdb.DataRequest{Action: projectdb.ActionApply, Connection: conn, Schema: "public", Tables: newTables, DryRun: true}); !r.OK {
		t.Fatalf("Data ActionApply failed: %+v", r)
	}
	if r := c.Data(ctx, projectdb.DataRequest{Action: "bogus", Connection: conn, Schema: "public", Table: "Users"}); r.OK {
		t.Fatal("expected unknown action failure")
	}

	// Sync & Rollback
	syncDry := c.Data(ctx, projectdb.DataRequest{
		Action:          projectdb.ActionSync,
		Connection:      conn,
		Tables:          newTables,
		PreviousSchemas: []string{"public"},
		PreviousTables:  []projectdb.Table{{Name: "Users", Schema: "public"}},
		DryRun:          true,
	})
	if !syncDry.OK || syncDry.PlanFingerprint == "" {
		t.Fatalf("Sync DryRun failed: %+v", syncDry)
	}
	if mis := c.Data(ctx, projectdb.DataRequest{
		Action:                  projectdb.ActionSync,
		Connection:              conn,
		Tables:                  newTables,
		PreviousTables:          []projectdb.Table{{Name: "Users", Schema: "public"}},
		ExpectedPlanFingerprint: "wrong",
	}); !mis.PlanMismatch {
		t.Fatalf("expected PlanMismatch, got %+v", mis)
	}
	if syn := c.Data(ctx, projectdb.DataRequest{
		Action:                  projectdb.ActionSync,
		Connection:              conn,
		Tables:                  newTables,
		PreviousTables:          []projectdb.Table{{Name: "Users", Schema: "public"}},
		ExpectedPlanFingerprint: syncDry.PlanFingerprint,
	}); !syn.OK || !syn.Applied {
		t.Fatalf("Sync apply failed: %+v", syn)
	}
	if rb := c.Data(ctx, projectdb.DataRequest{
		Action:             projectdb.ActionRollback,
		Connection:         conn,
		RollbackStatements: syncDry.Statements,
	}); !rb.OK || !rb.Applied {
		t.Fatalf("Rollback failed: %+v", rb)
	}
	if rb := c.Data(ctx, projectdb.DataRequest{Action: projectdb.ActionRollback, Connection: conn}); rb.OK {
		t.Fatal("expected empty rollback failure")
	}

	// Query: simple query, parameterized query, Exec non-row, schema search_path, truncation, error
	if q := c.Data(ctx, projectdb.DataRequest{Action: projectdb.ActionQuery, Connection: conn, Schema: "public", SQL: "SELECT Name, Flag FROM Users", ReadOnly: true}); !q.OK || len(q.Rows) != 2 {
		t.Fatalf("Query SELECT failed: %+v", q)
	}
	pVal := "Alice"
	if q := c.Data(ctx, projectdb.DataRequest{Action: projectdb.ActionQuery, Connection: conn, SQL: "SELECT Name FROM Users WHERE Name = $1", Params: []*string{&pVal, nil}, MaxRows: 1}); !q.OK || !q.Truncated {
		t.Fatalf("Query ExecParams truncated failed: %+v", q)
	}
	if q := c.Data(ctx, projectdb.DataRequest{Action: projectdb.ActionQuery, Connection: conn, SQL: "UPDATE Users SET Name='X'"}); !q.OK || q.CommandTag == "" {
		t.Fatalf("Query EXEC failed: %+v", q)
	}
	if q := c.Data(ctx, projectdb.DataRequest{Action: projectdb.ActionQuery, Connection: conn, SQL: ""}); q.OK {
		t.Fatal("expected empty query failure")
	}
}

func TestPostgresErrorsAndHelpers(t *testing.T) {
	ctx := context.Background()

	// Helpers: OID lookup, formatPgQueryError, describeApplyError, describeChangeError, describePgError
	for _, oid := range []uint32{16, 25, 2950, 3802, 999999} {
		if pgOIDTypeName(oid) == "" {
			t.Fatalf("empty pgOIDTypeName(%d)", oid)
		}
	}
	if boundQueryRows(0) != projectdb.DefaultQueryRows || boundQueryRows(999999) != projectdb.MaxQueryRows {
		t.Fatal("boundQueryRows mismatch")
	}
	pgErr := &pgconn.PgError{Code: "42601", Message: "syntax error", Position: 12, Detail: "near x", Hint: "fix"}
	if msg := formatPgQueryError(pgErr); !strings.Contains(msg, "position 12") || !strings.Contains(msg, "Detail:") || !strings.Contains(msg, "Hint:") {
		t.Fatalf("formatPgQueryError = %q", msg)
	}
	for _, code := range []string{"42501", "42P07", "55P03", "57014", "99999"} {
		if describeApplyError(&pgconn.PgError{Code: code, Message: "err"}, projectdb.Statement{Action: "create", Table: "T"}) == "" {
			t.Fatalf("describeApplyError empty for %s", code)
		}
	}
	_ = describeApplyError(errors.New("plain"), projectdb.Statement{Action: "create", Table: "T"})

	for _, pe := range []*pgconn.PgError{
		{Code: "23502", ColumnName: "Code"},
		{Code: "23503", Message: "update or delete on table"},
		{Code: "23503", Message: "insert"},
		{Code: "23505"}, {Code: "23514"}, {Code: "22001", ColumnName: "Code"},
		{Code: "22003"}, {Code: "22P02"}, {Code: "42501"}, {Code: "57014"}, {Code: "99999"},
	} {
		if describeChangeError(pe) == "" {
			t.Fatalf("describeChangeError empty for %+v", pe)
		}
	}
	_ = describeChangeError(errors.New("plain"))
	_ = quoted("", "Fallback")

	for _, err := range []error{
		&pgconn.PgError{Code: "28P01"},
		&pgconn.PgError{Code: "3D000"},
		&pgconn.PgError{Code: "42501"},
		&pgconn.PgError{Code: "53300"},
		&pgconn.PgError{Code: "99999"},
		x509.UnknownAuthorityError{},
		x509.HostnameError{Host: "h"},
		context.DeadlineExceeded,
		&net.DNSError{Name: "h"},
		errors.New("tls handshake failed"),
		errors.New("other"),
	} {
		if describePgError(err, "h", 5432) == "" {
			t.Fatalf("describePgError empty for %v", err)
		}
	}

	// Mock PG server returning PgError on query + zero schemas on Test
	srv := startMockPGServer(t, func(sql string) mockPGResult {
		if strings.Contains(sql, "has_schema_privilege(current_user, $1, 'CREATE')") {
			return mockPGResult{cols: []string{"has_schema_privilege"}, rows: [][][]byte{{[]byte("f")}}}
		}
		if strings.Contains(sql, "pg_catalog.pg_namespace") {
			return mockPGResult{cols: []string{"nspname"}, rows: [][][]byte{}}
		}
		if strings.HasPrefix(sql, "BAD") {
			return mockPGResult{pgErr: &pgproto3.ErrorResponse{Severity: "ERROR", Code: "42601", Message: "bad sql", Position: 1}}
		}
		return defaultPGHandler(sql)
	})
	c := New(projectdb.Config{Hosts: []string{srv.host}})
	conn := srv.connReq()
	if res := c.Test(ctx, conn); !res.OK || !strings.Contains(res.Message, "no schema") {
		t.Fatalf("expected 0-schema Test message, got %+v", res)
	}
	if q := c.Data(ctx, projectdb.DataRequest{Action: projectdb.ActionQuery, Connection: conn, SQL: "BAD SQL"}); q.OK {
		t.Fatal("expected BAD SQL query error")
	}

	// Verify helpers from sync.go
	if upperFirst("") != "" || upperFirst("hello") != "Hello" {
		t.Fatal("upperFirst mismatch")
	}
	_ = strconv.Itoa(1)
}
