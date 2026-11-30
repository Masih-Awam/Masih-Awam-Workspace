package protocol

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
)

type fakeTester struct{ got projectdb.Request }

func (f *fakeTester) Test(_ context.Context, req projectdb.Request) projectdb.Result {
	f.got = req
	return projectdb.Result{OK: true, Message: "Connected."}
}

type fakeData struct{ fakeTester }

func (f *fakeData) Data(_ context.Context, req projectdb.DataRequest) projectdb.DataResult {
	return projectdb.DataResult{OK: true, Message: req.Action}
}

var info = Info{Engine: "postgres", Name: "PostgreSQL", Driver: "pgx", Version: "1.2.3"}

func run(t *testing.T, tester Tester, input string, args ...string) (int, string) {
	t.Helper()
	var out bytes.Buffer
	code := Run(info, tester, args, strings.NewReader(input), &out)
	return code, out.String()
}

func TestInfoDoesNotReadStdin(t *testing.T) {
	code, out := run(t, &fakeTester{}, "", "--info")
	var got Info
	if code != 0 || json.Unmarshal([]byte(out), &got) != nil || got != info {
		t.Fatalf("%d %q", code, out)
	}
}

func TestTestOperation(t *testing.T) {
	tester := &fakeTester{}
	code, out := run(t, tester, `{"op":"test","test":{"engine":"postgres","host":"db","port":5432,"password":"pw"}}`)
	var resp Response
	if code != 0 || json.Unmarshal([]byte(out), &resp) != nil || resp.Test == nil || !resp.Test.OK {
		t.Fatalf("%d %q", code, out)
	}
	if tester.got.Host != "db" || tester.got.Password != "pw" {
		t.Fatalf("the request must reach the connector intact: %+v", tester.got)
	}
}

func TestDataOperation(t *testing.T) {
	_, out := run(t, &fakeData{}, `{"op":"data","data":{"action":"list"}}`)
	var resp Response
	if err := json.Unmarshal([]byte(out), &resp); err != nil || resp.Data == nil || !resp.Data.OK || resp.Data.Message != "list" {
		t.Fatalf("%q %v", out, err)
	}
	// A connector without data operations says so instead of failing.
	_, out = run(t, &fakeTester{}, `{"op":"data","data":{"action":"list"}}`)
	resp = Response{}
	if err := json.Unmarshal([]byte(out), &resp); err != nil || resp.Data == nil || resp.Data.OK || !strings.Contains(resp.Data.Message, "coming soon") {
		t.Fatalf("%q %v", out, err)
	}
}

func TestBadInputIsAnsweredNotCrashed(t *testing.T) {
	for name, input := range map[string]string{
		"not json":        "nope",
		"empty":           "",
		"unknown op":      `{"op":"drop"}`,
		"test without it": `{"op":"test"}`,
		"data without":    `{"op":"data"}`,
		"old apply op":    `{"op":"apply","apply":{}}`,
	} {
		tester := Tester(&fakeData{})
		code, out := run(t, tester, input)
		var resp Response
		if code != 0 || json.Unmarshal([]byte(out), &resp) != nil || (resp.Test == nil && resp.Data == nil) {
			t.Errorf("%s: %d %q", name, code, out)
			continue
		}
		if resp.Test != nil && resp.Test.OK {
			t.Errorf("%s: must not succeed", name)
		}
	}
}

func TestRequestSizeIsBounded(t *testing.T) {
	huge := `{"op":"test","test":{"host":"` + strings.Repeat("a", MaxRequest) + `"}}`
	tester := &fakeTester{}
	_, out := run(t, tester, huge)
	if strings.Contains(out, `"ok":true`) || tester.got.Host != "" {
		t.Fatalf("an oversized request must be refused: %q", out)
	}
}
