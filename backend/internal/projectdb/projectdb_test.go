package projectdb

import (
	"strings"
	"testing"
)

func TestComputePlanFingerprint(t *testing.T) {
	stmts := []Statement{{Table: "Users", Action: "create", SQL: `CREATE TABLE "Users" ("Id" INTEGER)`}}
	fp1 := ComputePlanFingerprint(" Postgres ", stmts)
	fp2 := ComputePlanFingerprint("postgres", stmts)
	if fp1 == "" || fp1 != fp2 || len(fp1) != 64 {
		t.Fatalf("unexpected fingerprint: %q vs %q", fp1, fp2)
	}
}

func TestFailHasControlAndConfigFromEnv(t *testing.T) {
	res := Fail("bad %s", "host")
	if res.OK || res.Message != "bad host" {
		t.Fatalf("unexpected Fail: %+v", res)
	}
	if HasControl("abc") || !HasControl("a\nb") || !HasControl("a\x7fb") {
		t.Fatal("HasControl failed")
	}

	env := map[string]string{
		"PROJECT_DB_DIR":   "/tmp/dbs",
		"PROJECT_DB_HOSTS": " DB.Example.com , , 127.0.0.1 ",
	}
	cfg := ConfigFromEnv(func(k string) string { return env[k] })
	if cfg.Dir != "/tmp/dbs" || len(cfg.Hosts) != 2 || cfg.Hosts[0] != "db.example.com" || cfg.Hosts[1] != "127.0.0.1" {
		t.Fatalf("unexpected ConfigFromEnv: %+v", cfg)
	}
}

func TestCheckHost(t *testing.T) {
	if r := CheckHost(Config{Hosts: []string{"db.local"}}, "not valid!"); r == nil || r.OK {
		t.Fatal("invalid hostname must fail")
	}
	if r := CheckHost(Config{}, "db.local"); r == nil || !strings.Contains(r.Message, "PROJECT_DB_HOSTS") {
		t.Fatalf("empty allow-list must fail: %+v", r)
	}
	if r := CheckHost(Config{Hosts: []string{"db.local"}}, "other.local"); r == nil || !strings.Contains(r.Message, "Allowed servers") {
		t.Fatalf("unlisted host must fail: %+v", r)
	}
	if r := CheckHost(Config{Hosts: []string{"db.local"}}, " DB.LOCAL "); r != nil {
		t.Fatalf("allowed host must succeed: %+v", r)
	}
}

func TestIdent(t *testing.T) {
	if _, err := Ident("", 64); err == nil {
		t.Fatal("empty ident must error")
	}
	if _, err := Ident("too-long-name", 4); err == nil {
		t.Fatal("oversized ident must error")
	}
	if _, err := Ident("bad\nname", 64); err == nil {
		t.Fatal("control char ident must error")
	}
	got, err := Ident(`my"col`, 64)
	if err != nil || got != `"my""col"` {
		t.Fatalf("got=%q err=%v", got, err)
	}
}

func TestLiteral(t *testing.T) {
	cases := []struct {
		col     Column
		want    string
		wantErr bool
	}{
		{Column{Name: "Empty", Type: "text"}, "", false},
		{Column{Name: "Name", Type: "text", Length: 10, Default: "O'Hara"}, "'O''Hara'", false},
		{Column{Name: "TooLong", Type: "email", Length: 3, Default: "abcd"}, "", true},
		{Column{Name: "Nul", Type: "phoneNumber", Default: "a\x00b"}, "", true},
		{Column{Name: "Age", Type: "integer", Default: "-42"}, "-42", false},
		{Column{Name: "BadInt", Type: "integer", Default: "9999999999999"}, "", true},
		{Column{Name: "Big", Type: "longInteger", Default: "9000000000"}, "9000000000", false},
		{Column{Name: "BadBig", Type: "longInteger", Default: "12.3"}, "", true},
		{Column{Name: "Price", Type: "decimal", Default: "19.95"}, "19.95", false},
		{Column{Name: "BadPrice", Type: "currency", Default: "abc"}, "", true},
		{Column{Name: "FlagT", Type: "boolean", Default: "True"}, "TRUE", false},
		{Column{Name: "FlagF", Type: "boolean", Default: "False"}, "FALSE", false},
		{Column{Name: "FlagBad", Type: "boolean", Default: "yes"}, "", true},
		{Column{Name: "D", Type: "date", Default: "2026-12-15"}, "'2026-12-15'", false},
		{Column{Name: "DBad", Type: "date", Default: "15/12/2026"}, "", true},
		{Column{Name: "T", Type: "time", Default: "09:30:00"}, "'09:30:00'", false},
		{Column{Name: "TBad", Type: "time", Default: "9am"}, "", true},
		{Column{Name: "DT", Type: "dateTime", Default: "2026-12-15T09:30"}, "'2026-12-15 09:30'", false},
		{Column{Name: "DTBad", Type: "dateTime", Default: "2026-12-15 09:30"}, "", true},
		{Column{Name: "Bin", Type: "binary", Default: "anything"}, "", false},
	}
	for _, tc := range cases {
		got, err := Literal(tc.col, "TRUE", "FALSE")
		if (err != nil) != tc.wantErr {
			t.Errorf("%s: err=%v wantErr=%v", tc.col.Name, err, tc.wantErr)
		}
		if got != tc.want {
			t.Errorf("%s: got=%q want=%q", tc.col.Name, got, tc.want)
		}
	}
}
