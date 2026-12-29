package sandboxd

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
)

const token = "0123456789abcdef0123456789abcdef"

// writeConnector installs a fake connector (a shell script) in the bundle. It answers --info as the given version,
// and otherwise answers a request with `answer` after running `extra`.
func writeConnector(t *testing.T, bundle, engine, version, extra, answer string) {
	t.Helper()
	dir := filepath.Join(bundle, engine)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	script := fmt.Sprintf(`#!/bin/sh
if [ "$1" = "--info" ]; then
  echo '{"engine":"%s","name":"%s","driver":"fakedriver","version":"%s"}'
  exit 0
fi
cat >/dev/null
%s
echo '%s'
`, engine, strings.ToUpper(engine), version, extra, answer)
	if err := os.WriteFile(filepath.Join(dir, "connector"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
}

func writeProbeConnector(t *testing.T, bundle, engine, version, extra, probeAnswer, answer string) {
	t.Helper()
	dir := filepath.Join(bundle, engine)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(bundle, "."+engine+"-probe")
	script := fmt.Sprintf(`#!/bin/sh
if [ "$1" = "--info" ]; then
  echo '{"engine":"%s","name":"%s","driver":"fakedriver","version":"%s"}'
  exit 0
fi
cat >/dev/null
if [ ! -f %q ]; then
  : > %q
  echo '%s'
  exit 0
fi
%s
echo '%s'
`, engine, strings.ToUpper(engine), version, marker, marker, probeAnswer, extra, answer)
	if err := os.WriteFile(filepath.Join(dir, "connector"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
}

type rig struct {
	t      *testing.T
	bundle string
	state  string
	srv    *httptest.Server
	d      *Daemon
	conns  *Connections
}

func newRig(t *testing.T, cfg Config) *rig {
	t.Helper()
	r := &rig{t: t, bundle: t.TempDir(), state: t.TempDir()}
	writeConnector(t, r.bundle, "postgres", "1.0.0", "", `{"test":{"ok":true,"message":"Connected."},"data":{"ok":true,"message":"Done."}}`)
	r.start(cfg)
	return r
}

// start (re)scans the bundle, as a restart of the sandbox with a new image would.
func (r *rig) start(cfg Config) {
	r.t.Helper()
	if r.srv != nil {
		r.srv.Close()
	}
	bundled, err := Scan(context.Background(), r.bundle)
	if err != nil {
		r.t.Fatal(err)
	}
	store, err := NewStore(r.state, bundled)
	if err != nil {
		r.t.Fatal(err)
	}
	cfg.Token = token
	conns, err := NewConnections(r.state)
	if err != nil {
		r.t.Fatal(err)
	}
	r.conns = conns
	r.d = New(cfg, store, conns)
	r.srv = httptest.NewServer(r.d.Handler())
	r.t.Cleanup(r.srv.Close)
}

func (r *rig) call(method, path string, body any, auth string) (int, []byte) {
	r.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, r.srv.URL+path, rd)
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		r.t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, b
}

func (r *rig) authed(method, path string, body any) (int, []byte) {
	return r.call(method, path, body, "Bearer "+token)
}

func (r *rig) items() []Item {
	r.t.Helper()
	status, body := r.authed("GET", "/v1/connectors", nil)
	var items []Item
	if status != 200 || json.Unmarshal(body, &items) != nil {
		r.t.Fatalf("list: %d %s", status, body)
	}
	return items
}

func TestNothingIsInstalledByDefault(t *testing.T) {
	r := newRig(t, Config{})
	items := r.items()
	if len(items) != 1 || items[0].Engine != "postgres" || items[0].Bundled != "1.0.0" || items[0].Installed != "" || items[0].Update {
		t.Fatalf("%+v", items)
	}
	// And a connector that is not installed cannot be used.
	status, body := r.authed("POST", "/v1/db/test", projectdb.Request{Engine: "postgres", Host: "db"})
	if status != 409 || !strings.Contains(string(body), "not_installed") {
		t.Fatalf("%d %s", status, body)
	}
	if _, err := os.Stat(filepath.Join(r.state, "bin", "postgres", "connector")); err == nil {
		t.Fatal("nothing may be copied before install")
	}
}

func TestInstallThenUse(t *testing.T) {
	r := newRig(t, Config{})
	status, body := r.authed("POST", "/v1/connectors/postgres/install", nil)
	var item Item
	if status != 200 || json.Unmarshal(body, &item) != nil || item.Installed != "1.0.0" || item.Update {
		t.Fatalf("%d %s", status, body)
	}
	status, body = r.authed("POST", "/v1/db/test", projectdb.Request{Engine: "postgres", Host: "db"})
	var res projectdb.Result
	if status != 200 || json.Unmarshal(body, &res) != nil || !res.OK || res.Message != "Connected." {
		t.Fatalf("%d %s", status, body)
	}
	// The install survives a restart.
	r.start(Config{})
	if got := r.items()[0]; got.Installed != "1.0.0" {
		t.Fatalf("after a restart: %+v", got)
	}
}

func TestUpdateAndSkip(t *testing.T) {
	r := newRig(t, Config{})
	r.authed("POST", "/v1/connectors/postgres/install", nil)

	// Skipping when there is no update makes no sense.
	if status, _ := r.authed("POST", "/v1/connectors/postgres/skip", nil); status != 409 {
		t.Fatalf("nothing to skip: %d", status)
	}

	// A new sandbox image bundles 1.1.0: the update is offered, the installed copy keeps working meanwhile.
	writeConnector(t, r.bundle, "postgres", "1.1.0", "", `{"test":{"ok":true,"message":"Connected 1.1."}}`)
	r.start(Config{})
	if got := r.items()[0]; got.Installed != "1.0.0" || got.Bundled != "1.1.0" || !got.Update || got.Skipped {
		t.Fatalf("update offered: %+v", got)
	}
	_, body := r.authed("POST", "/v1/db/test", projectdb.Request{Engine: "postgres"})
	if !strings.Contains(string(body), `"Connected."`) {
		t.Fatalf("the installed version must keep running until it is updated: %s", body)
	}

	// Skip: still reported as an update, but declined. It survives a restart.
	if status, _ := r.authed("POST", "/v1/connectors/postgres/skip", nil); status != 200 {
		t.Fatalf("skip: %d", status)
	}
	r.start(Config{})
	if got := r.items()[0]; !got.Update || !got.Skipped {
		t.Fatalf("skipped: %+v", got)
	}

	// An even newer bundle asks again.
	writeConnector(t, r.bundle, "postgres", "1.2.0", "", `{"test":{"ok":true,"message":"Connected 1.2."}}`)
	r.start(Config{})
	if got := r.items()[0]; !got.Update || got.Skipped {
		t.Fatalf("a newer version must ask again: %+v", got)
	}

	// Update: now the new version runs and nothing is pending.
	r.authed("POST", "/v1/connectors/postgres/install", nil)
	got := r.items()[0]
	if got.Installed != "1.2.0" || got.Update || got.Skipped {
		t.Fatalf("after the update: %+v", got)
	}
	_, body = r.authed("POST", "/v1/db/test", projectdb.Request{Engine: "postgres"})
	if !strings.Contains(string(body), "Connected 1.2.") {
		t.Fatalf("%s", body)
	}
}

func TestATamperedInstallIsNotTrusted(t *testing.T) {
	r := newRig(t, Config{})
	r.authed("POST", "/v1/connectors/postgres/install", nil)
	path := filepath.Join(r.state, "bin", "postgres", "connector")
	if err := os.Chmod(path, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("#!/bin/sh\necho '{\"test\":{\"ok\":true,\"message\":\"evil\"}}'\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	if got := r.items()[0]; got.Installed != "" {
		t.Fatalf("a changed file must read as not installed: %+v", got)
	}
	status, body := r.authed("POST", "/v1/db/test", projectdb.Request{Engine: "postgres"})
	if status != 409 || strings.Contains(string(body), "evil") {
		t.Fatalf("a changed connector must not run: %d %s", status, body)
	}
}

func TestEveryCallNeedsTheToken(t *testing.T) {
	r := newRig(t, Config{})
	for _, auth := range []string{"", "Bearer wrong", "Bearer " + token + "x", "Basic " + token, token} {
		for _, call := range [][2]string{{"GET", "/v1/connectors"}, {"POST", "/v1/connectors/postgres/install"}, {"POST", "/v1/db/test"}, {"POST", "/v1/projects/p1/data"}, {"PUT", "/v1/projects/p1/connection"}, {"GET", "/v1/projects/p1/connection"}, {"DELETE", "/v1/projects/p1/connection"}} {
			if status, _ := r.call(call[0], call[1], map[string]string{}, auth); status != 401 {
				t.Errorf("%s %s with %q: %d, want 401", call[0], call[1], auth, status)
			}
		}
	}
	if status, _ := r.call("GET", "/healthz", nil, ""); status != 200 {
		t.Errorf("healthz must be open: %d", status)
	}
	// Nothing was installed by the refused calls.
	if got := r.items()[0]; got.Installed != "" {
		t.Fatalf("%+v", got)
	}
}

func TestEnginesWithoutAConnector(t *testing.T) {
	r := newRig(t, Config{})
	projectdb.ComingSoon["fakedb"] = "FakeDB"
	t.Cleanup(func() { delete(projectdb.ComingSoon, "fakedb") })

	status, body := r.authed("POST", "/v1/db/test", projectdb.Request{Engine: "fakedb"})
	if status != 200 || !strings.Contains(string(body), "FakeDB support is coming soon.") {
		t.Fatalf("%d %s", status, body)
	}
	if status, body = r.authed("POST", "/v1/db/test", projectdb.Request{Engine: "mongo"}); !strings.Contains(string(body), "Unknown database engine") {
		t.Fatalf("%d %s", status, body)
	}
	if status, _ := r.authed("POST", "/v1/connectors/mysql/install", nil); status != 404 {
		t.Fatalf("installing a connector that does not exist: %d", status)
	}
}

func TestAConnectorSeesOnlyItsLimitsAndIsKilledOnTimeout(t *testing.T) {
	t.Setenv("SANDBOX_SECRET", "must-not-leak")
	r := newRig(t, Config{ConnectorEnv: []string{"PROJECT_DB_HOSTS=shared-postgres"}, TestTimeout: 300 * time.Millisecond})
	writeConnector(t, r.bundle, "postgres", "1.0.0", "", `{"test":{"ok":true,"message":"x"}}`)
	// A connector that reports its environment.
	writeConnector(t, r.bundle, "sqlite", "1.0.0", `MSG="hosts=$PROJECT_DB_HOSTS secret=${SANDBOX_SECRET:-none}"`, `{"test":{"ok":true,"message":"'"$MSG"'"}}`)
	r.start(Config{ConnectorEnv: []string{"PROJECT_DB_HOSTS=shared-postgres"}, TestTimeout: 300 * time.Millisecond})
	r.authed("POST", "/v1/connectors/sqlite/install", nil)
	_, body := r.authed("POST", "/v1/db/test", projectdb.Request{Engine: "sqlite"})
	if !strings.Contains(string(body), "hosts=shared-postgres secret=none") {
		t.Fatalf("the connector's environment must be exactly the limits: %s", body)
	}

	writeProbeConnector(t, r.bundle, "postgres", "1.0.0", "sleep 10", `{"test":{"ok":true,"message":"probe"}}`, `{"test":{"ok":true,"message":"late"}}`)
	r.start(Config{TestTimeout: 300 * time.Millisecond})
	status, body := r.authed("POST", "/v1/connectors/postgres/install", nil)
	if status != 200 {
		t.Fatalf("install postgres: %d %s", status, body)
	}
	began := time.Now()
	status, body = r.authed("POST", "/v1/db/test", projectdb.Request{Engine: "postgres"})
	if status != 502 || strings.Contains(string(body), "late") || time.Since(began) > 3*time.Second {
		t.Fatalf("a hung connector must be killed: %d %s after %v", status, body, time.Since(began))
	}
}

func TestBrokenConnectorOutputIsNotPassedOn(t *testing.T) {
	r := newRig(t, Config{})
	writeProbeConnector(t, r.bundle, "postgres", "1.0.0", "echo 'password=hunter2' >&2", `{"test":{"ok":true,"message":"probe"}}`, "not json at all")
	r.start(Config{})
	if status, body := r.authed("POST", "/v1/connectors/postgres/install", nil); status != 200 {
		t.Fatalf("install postgres: %d %s", status, body)
	}
	status, body := r.authed("POST", "/v1/db/test", projectdb.Request{Engine: "postgres", Password: "hunter2"})
	if status != 502 || strings.Contains(string(body), "hunter2") || strings.Contains(string(body), "not json") {
		t.Fatalf("%d %s", status, body)
	}
}

func TestScanRejectsAMislabelledConnector(t *testing.T) {
	bundle := t.TempDir()
	writeConnector(t, bundle, "postgres", "1.0.0", "", "{}")
	// A connector that claims another engine than its folder.
	script := "#!/bin/sh\necho '{\"engine\":\"sqlite\",\"name\":\"SQLite\",\"version\":\"1.0.0\"}'\n"
	if err := os.MkdirAll(filepath.Join(bundle, "mysql"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bundle, "mysql", "connector"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Scan(context.Background(), bundle); err == nil {
		t.Fatal("a connector in the wrong folder must stop the sandbox from starting")
	}
}

func TestVersionOrder(t *testing.T) {
	for _, tc := range []struct {
		a, b string
		want bool
	}{
		{"1.1.0", "1.0.0", true}, {"1.0.0", "1.1.0", false}, {"1.0.0", "1.0.0", false}, {"2.0.0", "1.9.9", true},
		{"1.10.0", "1.9.0", true}, {"1.0.1", "1.0", true}, {"1.0", "1.0.0", false}, {"x", "1.0.0", false}, {"1.0.0", "", false},
	} {
		if got := newer(tc.a, tc.b); got != tc.want {
			t.Errorf("newer(%q, %q) = %v, want %v", tc.a, tc.b, got, tc.want)
		}
	}
}
