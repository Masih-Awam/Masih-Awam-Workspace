package postgres

import (
	"context"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
)

func newTester(t *testing.T, hosts ...string) (*Connector, string) {
	t.Helper()
	dir := t.TempDir()
	return New(projectdb.Config{Hosts: hosts, Dir: dir}), dir
}

func TestPostgresValidationHappensBeforeAnyConnection(t *testing.T) {
	tester, _ := newTester(t, "postgres")
	ok := projectdb.Request{Engine: "postgres", Host: "postgres", Port: 5432, Database: "app", Username: "u", Password: "p", SSL: projectdb.SSL{Mode: "disable"}}
	cases := map[string]func(*projectdb.Request){
		"no allow-list entry":   func(r *projectdb.Request) { r.Host = "other" },
		"host with slash":       func(r *projectdb.Request) { r.Host = "a/b" },
		"host with space":       func(r *projectdb.Request) { r.Host = "a b" },
		"port zero":             func(r *projectdb.Request) { r.Port = 0 },
		"port too big":          func(r *projectdb.Request) { r.Port = 70000 },
		"empty database":        func(r *projectdb.Request) { r.Database = " " },
		"control in user":       func(r *projectdb.Request) { r.Username = "u\nx" },
		"huge password":         func(r *projectdb.Request) { r.Password = strings.Repeat("p", 2000) },
		"unknown mode":          func(r *projectdb.Request) { r.SSL.Mode = "yes" },
		"verify without CA":     func(r *projectdb.Request) { r.SSL.Mode = "verify-full" },
		"bad CA":                func(r *projectdb.Request) { r.SSL.Mode = "verify-ca"; r.SSL.CA = "not pem" },
		"cert without key":      func(r *projectdb.Request) { r.SSL.Cert = "x" },
		"mismatched key pair":   func(r *projectdb.Request) { r.SSL.Cert, r.SSL.Key = "a", "b" },
		"oversized certificate": func(r *projectdb.Request) { r.SSL.CA = strings.Repeat("A", 40*1024) },
	}
	for name, change := range cases {
		req := ok
		change(&req)
		if res := tester.Test(context.Background(), req); res.OK || res.Message == "" {
			t.Errorf("%s: %+v", name, res)
		}
	}
}

func TestEmptyAllowListRefusesEverything(t *testing.T) {
	tester, _ := newTester(t)
	res := tester.Test(context.Background(), projectdb.Request{Engine: "postgres", Host: "postgres", Port: 5432, Database: "a", Username: "u"})
	if res.OK || !strings.Contains(res.Message, "PROJECT_DB_HOSTS") {
		t.Fatalf("%+v", res)
	}
}

// The next tests need a real server. They run when TEST_POSTGRES_HOST is set, for example against the shared one:
//
//	TEST_POSTGRES_HOST=localhost TEST_POSTGRES_PORT=55432 TEST_POSTGRES_USER=app TEST_POSTGRES_PASSWORD=... TEST_POSTGRES_DB=app go test ./internal/projectdb
func realPostgres(t *testing.T) (*Connector, projectdb.Request) {
	t.Helper()
	host := os.Getenv("TEST_POSTGRES_HOST")
	if host == "" {
		t.Skip("TEST_POSTGRES_HOST not set")
	}
	port, _ := strconv.Atoi(os.Getenv("TEST_POSTGRES_PORT"))
	if port == 0 {
		port = 5432
	}
	tester, _ := newTester(t, strings.ToLower(host))
	return tester, projectdb.Request{
		Engine: "postgres", Host: host, Port: port, Database: os.Getenv("TEST_POSTGRES_DB"),
		Username: os.Getenv("TEST_POSTGRES_USER"), Password: os.Getenv("TEST_POSTGRES_PASSWORD"), SSL: projectdb.SSL{Mode: "disable"},
	}
}

func TestRealPostgresConnects(t *testing.T) {
	tester, req := realPostgres(t)
	res := tester.Test(context.Background(), req)
	if !res.OK || !regexp.MustCompile(`^Connected to PostgreSQL \d+(\.\d+)?\.$`).MatchString(res.Message) {
		t.Fatalf("the message must be short and plain: %+v", res)
	}
	if res.Encrypted {
		t.Fatalf("the plain test server is not encrypted: %+v", res)
	}
}

func TestRealPostgresFailuresAreExplainedWithoutLeaking(t *testing.T) {
	tester, req := realPostgres(t)
	ctx := context.Background()

	wrongPass := req
	wrongPass.Password = "definitely-not-the-password"
	if res := tester.Test(ctx, wrongPass); res.OK || !strings.Contains(res.Message, "user name or password") || strings.Contains(res.Message, wrongPass.Password) {
		t.Errorf("wrong password: %+v", res)
	}
	noDB := req
	noDB.Database = "no_such_database_here"
	if res := tester.Test(ctx, noDB); res.OK || !strings.Contains(res.Message, "does not exist") {
		t.Errorf("missing database: %+v", res)
	}
	closed := req
	closed.Port = 1
	if res := tester.Test(ctx, closed); res.OK || !strings.Contains(res.Message, "Cannot reach") {
		t.Errorf("closed port: %+v", res)
	}
	// The server here has no TLS, so demanding it must fail with advice, not a raw driver error.
	needTLS := req
	needTLS.SSL = projectdb.SSL{Mode: "require"}
	if res := tester.Test(ctx, needTLS); res.OK && !strings.Contains(res.Message, "encrypted") {
		t.Errorf("require against a server without TLS: %+v", res)
	}
}

// TLS modes need a server with ssl=on. Set TEST_POSTGRES_TLS_PORT, TEST_POSTGRES_CA_FILE (the CA that signed the
// server certificate, issued for "localhost") and TEST_POSTGRES_OTHER_CA_FILE (an unrelated CA), plus the variables above.
func TestRealPostgresTLSModes(t *testing.T) {
	caFile, otherFile, portText := os.Getenv("TEST_POSTGRES_CA_FILE"), os.Getenv("TEST_POSTGRES_OTHER_CA_FILE"), os.Getenv("TEST_POSTGRES_TLS_PORT")
	if caFile == "" || otherFile == "" || portText == "" {
		t.Skip("TLS test server not configured")
	}
	read := func(path string) string {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	ca, other := read(caFile), read(otherFile)
	port, _ := strconv.Atoi(portText)
	tester, _ := newTester(t, "localhost", "127.0.0.1")
	base := projectdb.Request{Engine: "postgres", Host: "localhost", Port: port, Database: os.Getenv("TEST_POSTGRES_DB"),
		Username: os.Getenv("TEST_POSTGRES_USER"), Password: os.Getenv("TEST_POSTGRES_PASSWORD")}
	run := func(mutate func(*projectdb.Request)) projectdb.Result {
		req := base
		mutate(&req)
		return tester.Test(context.Background(), req)
	}

	for name, tc := range map[string]struct {
		mutate    func(*projectdb.Request)
		ok        bool
		encrypted bool
		problem   string // part of the message when it fails
	}{
		"disable still connects, unencrypted": {func(r *projectdb.Request) { r.SSL = projectdb.SSL{Mode: "disable"} }, true, false, ""},
		"prefer encrypts":                     {func(r *projectdb.Request) { r.SSL = projectdb.SSL{Mode: "prefer"} }, true, true, ""},
		"require encrypts":                    {func(r *projectdb.Request) { r.SSL = projectdb.SSL{Mode: "require"} }, true, true, ""},
		"verify-ca with the right CA":         {func(r *projectdb.Request) { r.SSL = projectdb.SSL{Mode: "verify-ca", CA: ca} }, true, true, ""},
		"verify-full with the right CA":       {func(r *projectdb.Request) { r.SSL = projectdb.SSL{Mode: "verify-full", CA: ca} }, true, true, ""},
		"verify-ca with the wrong CA":         {func(r *projectdb.Request) { r.SSL = projectdb.SSL{Mode: "verify-ca", CA: other} }, false, false, "not trusted"},
		"verify-full with the wrong CA":       {func(r *projectdb.Request) { r.SSL = projectdb.SSL{Mode: "verify-full", CA: other} }, false, false, "not trusted"},
		"verify-full with a different host":   {func(r *projectdb.Request) { r.Host = "127.0.0.1"; r.SSL = projectdb.SSL{Mode: "verify-full", CA: ca} }, false, false, "does not match"},
		"verify-ca ignores the host name":     {func(r *projectdb.Request) { r.Host = "127.0.0.1"; r.SSL = projectdb.SSL{Mode: "verify-ca", CA: ca} }, true, true, ""},
	} {
		res := run(tc.mutate)
		if res.OK != tc.ok || res.Encrypted != tc.encrypted || !strings.Contains(res.Message, tc.problem) {
			t.Errorf("%s: %+v", name, res)
		}
	}
}

func TestRealPostgresListsTheRealSchemas(t *testing.T) {
	tester, req := realPostgres(t)
	res := tester.Test(context.Background(), req)
	if !res.OK || len(res.Schemas) == 0 {
		t.Fatalf("%+v", res)
	}
	if !contains(res.Schemas, "public") {
		t.Errorf("public should be listed: %v", res.Schemas)
	}
	for _, system := range []string{"pg_catalog", "information_schema", "pg_toast"} {
		if contains(res.Schemas, system) {
			t.Errorf("system schema %s must not be offered: %v", system, res.Schemas)
		}
	}
	if name := os.Getenv("TEST_POSTGRES_SCHEMA"); name != "" && !contains(res.Schemas, name) {
		t.Errorf("the created schema %s is missing: %v", name, res.Schemas)
	}
	// A schema this user cannot use is not offered.
	if name := os.Getenv("TEST_POSTGRES_PRIVATE_SCHEMA"); name != "" && contains(res.Schemas, name) {
		t.Errorf("the private schema %s must not be offered: %v", name, res.Schemas)
	}
}
