package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/buildinfo"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/config"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/connector/protocol"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
)

func TestParseServeFlags(t *testing.T) {
	f, err := parseServeFlags([]string{"--port", "9090", "--bind", "0.0.0.0", "--issuer", "http://localhost:9090", "--web-dir", "./dist", "--open"})
	if err != nil {
		t.Fatalf("parseServeFlags: %v", err)
	}
	if f.port != "9090" || f.bind != "0.0.0.0" || f.issuer != "http://localhost:9090" || f.webDir != "./dist" || !f.openUI {
		t.Fatalf("unexpected parsed flags: %+v", f)
	}
}

func TestApplyCLIConfigDefaultsWithMAWAMHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("MAWAM_HOME", home)
	for _, k := range []string{"PORT", "BIND_HOST", "ISSUER", "WEB_DIR", "DB_DRIVER", "DB_DSN", "PROJECTS_DIR", "ADMIN_BOOTSTRAP_FILE"} {
		t.Setenv(k, "")
	}

	paths, err := applyCLIConfigDefaults(serveFlags{port: "4545"})
	if err != nil {
		t.Fatalf("applyCLIConfigDefaults: %v", err)
	}
	if _, err := config.Load(); err != nil {
		t.Fatalf("config.Load after applyCLIConfigDefaults: %v", err)
	}
	if !strings.HasPrefix(paths.DataDir, home) {
		t.Fatalf("expected DataDir inside MAWAM_HOME %q, got %q", home, paths.DataDir)
	}
	if got := effectivePort(""); got != "4545" {
		t.Fatalf("effectivePort = %q, want 4545", got)
	}
	if got := localURL("4545"); got != "http://localhost:4545" {
		t.Fatalf("localURL = %q, want http://localhost:4545", got)
	}
}

func TestResolveWebSourceExplicitWins(t *testing.T) {
	webDir, webFS := resolveWebSource("/tmp/custom-dist")
	if webDir != "/tmp/custom-dist" || webFS != nil {
		t.Fatalf("got webDir=%q webFS=%v, want explicit dir and nil fs", webDir, webFS)
	}
}

func TestHealthcheckCmd(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("ok"))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("BIND_HOST", "127.0.0.1")
	if code := healthcheckCmd([]string{"--port", u.Port()}); code != 0 {
		t.Fatalf("healthcheckCmd healthy = %d, want 0", code)
	}
	srv.Close()
	if code := healthcheckCmd([]string{"--port", u.Port()}); code == 0 {
		t.Fatalf("healthcheckCmd closed server = 0, want non-zero")
	}
}

func TestPrintTailLines(t *testing.T) {
	input := strings.NewReader("line1\nline2\nline3\nline4\n")
	var buf bytes.Buffer
	if err := writeTailLines(input, &buf, 2); err != nil {
		t.Fatalf("writeTailLines: %v", err)
	}
	got := strings.TrimSpace(buf.String())
	if got != "line3\nline4" {
		t.Fatalf("writeTailLines = %q, want %q", got, "line3\nline4")
	}
}

func TestBuiltinConnectorInfoSubcommand(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "mawam-test")
	build := exec.Command("go", "build", "-o", bin, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build mawam failed: %v\n%s", err, out)
	}
	for _, engine := range builtinConnectorEngines {
		out, err := exec.Command(bin, "_connector", engine, "--info").Output()
		if err != nil {
			t.Fatalf("_connector %s --info failed: %v", engine, err)
		}
		var info protocol.Info
		if err := json.Unmarshal(out, &info); err != nil {
			t.Fatalf("unmarshal info for %s: %v (%q)", engine, err, out)
		}
		if info.Engine != engine {
			t.Fatalf("info.Engine = %q, want %q", info.Engine, engine)
		}
	}
}

func TestBuildDoctorReport(t *testing.T) {
	home := t.TempDir()
	t.Setenv("MAWAM_HOME", home)
	prevVersion, prevRevision := buildinfo.Version, buildinfo.Revision
	t.Cleanup(func() { buildinfo.Version, buildinfo.Revision = prevVersion, prevRevision })
	buildinfo.Version = "0.1.1"
	buildinfo.Revision = "c3424ad22c07c4be76284cfedc29015b65c4e5cc"
	r := buildDoctorReport()
	if r.OS == "" || r.Arch == "" {
		t.Fatalf("expected non-empty OS/Arch in report: %+v", r)
	}
	if r.Version != "0.1.1" || r.Revision != buildinfo.Revision {
		t.Fatalf("expected injected version/revision in report: %+v", r)
	}
	if r.Sandbox.ActiveDriver == "" {
		t.Fatalf("expected active sandbox driver in report: %+v", r.Sandbox)
	}
	if !strings.HasPrefix(r.Paths.DataDir, home) {
		t.Fatalf("expected XDG data dir under MAWAM_HOME %q, got %q", home, r.Paths.DataDir)
	}
}

func TestBuiltinSQLiteProtocolFixture(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "mawam-sqlite-smoke")
	build := exec.Command("go", "build", "-o", bin, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build mawam failed: %v\n%s", err, out)
	}
	dbRoot := t.TempDir()
	run := func(req protocol.Request) protocol.Response {
		t.Helper()
		raw, _ := json.Marshal(req)
		cmd := exec.Command(bin, "_connector", "sqlite")
		cmd.Env = []string{"PROJECT_DB_DIR=" + dbRoot, "PROJECT_DB_HOSTS="}
		cmd.Stdin = strings.NewReader(string(raw))
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("connector protocol run failed: %v", err)
		}
		var resp protocol.Response
		if err := json.Unmarshal(out, &resp); err != nil {
			t.Fatalf("invalid protocol response %q: %v", out, err)
		}
		return resp
	}
	testResp := run(protocol.Request{Op: "test", Test: &projectdb.Request{Engine: "sqlite", Database: "data/app.db"}})
	if testResp.Test == nil || !testResp.Test.OK {
		t.Fatalf("sqlite test failed: %+v", testResp)
	}
	applyResp := run(protocol.Request{Op: "data", Data: &projectdb.DataRequest{
		Action:     projectdb.ActionApply,
		Connection: projectdb.Request{Engine: "sqlite", Database: "data/app.db"},
		Tables:     []projectdb.Table{{Name: "Items", Columns: []projectdb.Column{{Name: "Title", Type: "text", Mandatory: true}}}},
	}})
	if applyResp.Data == nil || !applyResp.Data.OK || !applyResp.Data.Applied {
		t.Fatalf("sqlite apply failed: %+v", applyResp)
	}
	insertResp := run(protocol.Request{Op: "data", Data: &projectdb.DataRequest{
		Action:     projectdb.ActionInsert,
		Connection: projectdb.Request{Engine: "sqlite", Database: "data/app.db"},
		Table:      "Items",
		Values:     map[string]string{"Title": "hello fixture"},
	}})
	if insertResp.Data == nil || !insertResp.Data.OK || insertResp.Data.ID == "" {
		t.Fatalf("sqlite insert failed: %+v", insertResp)
	}
	listResp := run(protocol.Request{Op: "data", Data: &projectdb.DataRequest{
		Action:     projectdb.ActionList,
		Connection: projectdb.Request{Engine: "sqlite", Database: "data/app.db"},
		Table:      "Items",
	}})
	if listResp.Data == nil || !listResp.Data.OK || len(listResp.Data.Rows) != 1 || listResp.Data.Rows[0][1] == nil || *listResp.Data.Rows[0][1] != "hello fixture" {
		t.Fatalf("sqlite list failed: %+v", listResp)
	}
	queryResp := run(protocol.Request{Op: "data", Data: &projectdb.DataRequest{
		Action:     projectdb.ActionQuery,
		Connection: projectdb.Request{Engine: "sqlite", Database: "data/app.db"},
		SQL:        "SELECT Title FROM Items",
		ReadOnly:   true,
	}})
	if queryResp.Data == nil || !queryResp.Data.OK || len(queryResp.Data.Rows) != 1 || queryResp.Data.Rows[0][0] == nil || *queryResp.Data.Rows[0][0] != "hello fixture" {
		t.Fatalf("sqlite query failed: %+v", queryResp)
	}
}
