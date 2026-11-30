package sandboxd

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
)

func pg(host, password string) projectdb.SaveConnection {
	return projectdb.SaveConnection{
		Request: projectdb.Request{Engine: "postgres", Host: host, Port: 5432, Database: "shared", Username: "postgres", Password: password,
			SSL: projectdb.SSL{Mode: "verify-full", CA: "-----BEGIN CERTIFICATE-----\nca-secret-text\n-----END CERTIFICATE-----"}},
		Schema: "billing",
	}
}

func TestConnectionsAreEncryptedAndWriteOnly(t *testing.T) {
	r := newRig(t, Config{})
	status, body := r.authed("PUT", "/v1/projects/shared-data/connection", pg("shared-postgres", "hunter2-password"))
	if status != 200 {
		t.Fatalf("%d %s", status, body)
	}
	var saved projectdb.ConnectionInfo
	if err := json.Unmarshal(body, &saved); err != nil || !saved.HasPassword || saved.Host != "shared-postgres" || saved.Schema != "billing" || saved.SSLMode != "verify-full" {
		t.Fatalf("%+v %v", saved, err)
	}
	for _, leaked := range []string{"hunter2-password", "ca-secret-text"} {
		if strings.Contains(string(body), leaked) {
			t.Fatalf("the answer must not contain secrets: %s", body)
		}
	}
	status, body = r.authed("GET", "/v1/projects/shared-data/connection", nil)
	if status != 200 || strings.Contains(string(body), "hunter2") || strings.Contains(string(body), "ca-secret") || !strings.Contains(string(body), `"hasPassword":true`) {
		t.Fatalf("reading back: %d %s", status, body)
	}

	// On disk: ciphertext only, and only the owner can read the files.
	file := filepath.Join(r.state, "connections", "shared-data.enc")
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	for _, plain := range []string{"hunter2-password", "ca-secret-text", "shared-postgres", "postgres"} {
		if strings.Contains(string(raw), plain) {
			t.Fatalf("the file must be encrypted, but contains %q", plain)
		}
	}
	for _, path := range []string{file, filepath.Join(r.state, "connections.key")} {
		if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
			t.Fatalf("%s must be 0600: %v %v", path, info, err)
		}
	}
	// It survives a restart, and a file moved to another project's name does not decrypt.
	r.start(Config{})
	if got, err := r.conns.Info("shared-data"); err != nil || !got.HasPassword {
		t.Fatalf("after a restart: %+v %v", got, err)
	}
	if err := os.WriteFile(filepath.Join(r.state, "connections", "other.enc"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := r.conns.Info("other"); err == nil || err == ErrNoConnection {
		t.Fatalf("a copied file must not decrypt for another project: %v", err)
	}
}

func TestBlankSecretsKeepTheStoredOnesOnlyForTheSameServer(t *testing.T) {
	r := newRig(t, Config{})
	r.authed("PUT", "/v1/projects/p1/connection", pg("db-a", "first-password"))

	// Same server, password left blank: keep it. Different schema is fine.
	same := pg("db-a", "")
	same.SSL.CA = ""
	same.Schema = "sales"
	r.authed("PUT", "/v1/projects/p1/connection", same)
	kept, err := r.conns.Load("p1")
	if err != nil || kept.Request.Password != "first-password" || !strings.Contains(kept.Request.SSL.CA, "ca-secret-text") || kept.Schema != "sales" {
		t.Fatalf("%+v %v", kept, err)
	}

	// Another host: the old password must not follow, or editing a host would send it to a new server.
	moved := pg("db-b", "")
	moved.SSL.CA = ""
	r.authed("PUT", "/v1/projects/p1/connection", moved)
	got, err := r.conns.Load("p1")
	if err != nil || got.Request.Password != "" || got.Request.SSL.CA != "" {
		t.Fatalf("a password must not move to a different server: %+v %v", got, err)
	}
	if info, _ := r.conns.Info("p1"); info.HasPassword {
		t.Fatalf("%+v", info)
	}
}

func TestConnectionLifecycleAndValidation(t *testing.T) {
	r := newRig(t, Config{})
	if status, body := r.authed("GET", "/v1/projects/none/connection", nil); status != 409 || !strings.Contains(string(body), "no_connection") {
		t.Fatalf("%d %s", status, body)
	}
	r.authed("PUT", "/v1/projects/p1/connection", pg("db", "pw"))
	for i := 0; i < 2; i++ {
		if status, _ := r.authed("DELETE", "/v1/projects/p1/connection", nil); status != 204 {
			t.Fatalf("delete #%d: %d", i+1, status)
		}
	}
	if status, _ := r.authed("GET", "/v1/projects/p1/connection", nil); status != 409 {
		t.Fatalf("after delete: %d", status)
	}

	// Project ids are file names, so anything that is not a plain id is refused before a path is built.
	for _, bad := range []string{"..", ".hidden", "a.b", "a%2Fb", "a b", strings.Repeat("a", 64)} {
		if status, _ := r.authed("PUT", "/v1/projects/"+bad+"/connection", pg("db", "pw")); status != 400 && status != 404 {
			t.Errorf("project %q: %d, want 400", bad, status)
		}
	}
	if entries, _ := os.ReadDir(filepath.Join(r.state, "connections")); len(entries) != 0 {
		t.Fatalf("a refused id must not create files: %v", entries)
	}
	// Only engines that have a connector can be saved.
	mysql := pg("db", "pw")
	mysql.Engine = "mysql"
	if status, _ := r.authed("PUT", "/v1/projects/p1/connection", mysql); status != 404 {
		t.Fatalf("an engine without a connector: %d", status)
	}
}

func TestDataUsesTheSavedConnectionNotTheRequest(t *testing.T) {
	capture := filepath.Join(t.TempDir(), "stdin.json")
	r := newRig(t, Config{})
	// A connector that records exactly what it was given.
	script := "#!/bin/sh\nif [ \"$1\" = \"--info\" ]; then echo '{\"engine\":\"postgres\",\"name\":\"PostgreSQL\",\"driver\":\"fake\",\"version\":\"1.0.0\"}'; exit 0; fi\ncat > \"$CAPTURE\"\necho '{\"data\":{\"ok\":true,\"message\":\"Done.\"}}'\n"
	if err := os.WriteFile(filepath.Join(r.bundle, "postgres", "connector"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	r.start(Config{ConnectorEnv: []string{"CAPTURE=" + capture}})

	// No connection and not installed are told apart.
	if status, body := r.authed("POST", "/v1/projects/p1/data", projectdb.DataRequest{Action: projectdb.ActionTable}); status != 409 || !strings.Contains(string(body), "no_connection") {
		t.Fatalf("%d %s", status, body)
	}
	r.authed("PUT", "/v1/projects/p1/connection", pg("shared-postgres", "the-stored-password"))
	if status, body := r.authed("POST", "/v1/projects/p1/data", projectdb.DataRequest{Action: projectdb.ActionTable}); status != 409 || !strings.Contains(string(body), "not_installed") {
		t.Fatalf("%d %s", status, body)
	}
	r.authed("POST", "/v1/connectors/postgres/install", nil)

	// The caller tries to bring its own server, password and schema: they must be replaced by the saved ones.
	hostile := projectdb.DataRequest{
		Action: projectdb.ActionList, Table: "Country", Schema: "attacker_schema",
		Connection: projectdb.Request{Engine: "postgres", Host: "169.254.169.254", Password: "attacker-password", Database: "other"},
	}
	status, body := r.authed("POST", "/v1/projects/p1/data", hostile)
	if status != 200 || !strings.Contains(string(body), "Done.") {
		t.Fatalf("%d %s", status, body)
	}
	given, err := os.ReadFile(capture)
	if err != nil {
		t.Fatal(err)
	}
	var in struct {
		Op   string                `json:"op"`
		Data projectdb.DataRequest `json:"data"`
	}
	if err := json.Unmarshal(given, &in); err != nil {
		t.Fatalf("%v: %s", err, given)
	}
	c := in.Data.Connection
	if in.Op != "data" || c.Host != "shared-postgres" || c.Password != "the-stored-password" || c.Database != "shared" || in.Data.Schema != "billing" || in.Data.Table != "Country" {
		t.Fatalf("the connector must get the saved connection, got %+v schema %q", c, in.Data.Schema)
	}
	if strings.Contains(string(given), "attacker") || strings.Contains(string(given), "169.254") {
		t.Fatalf("nothing of the caller's connection may reach the connector: %s", given)
	}
}
