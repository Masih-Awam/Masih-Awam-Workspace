//go:build linux

package sqlite

import (
	"database/sql"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestSQLiteConnectorOSConfinementBlocksDirectEngineFileEscape(t *testing.T) {
	if probeLandlockABI() < 1 {
		t.Skip("Linux Landlock unavailable on this host")
	}
	parent := t.TempDir()
	scopeRoot := filepath.Join(parent, ".mawam-projects", "project-a")
	if err := os.MkdirAll(scopeRoot, 0o750); err != nil {
		t.Fatal(err)
	}
	scopeDB := filepath.Join(scopeRoot, "app.db")
	conn, err := sql.Open("sqlite", scopeDB)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec("CREATE TABLE docs (v TEXT); INSERT INTO docs VALUES ('SCOPE_OK');"); err != nil {
		t.Fatal(err)
	}
	_ = conn.Close()
	outside := t.TempDir()
	victimText := filepath.Join(outside, "victim.txt")
	if err := os.WriteFile(victimText, []byte("HOST_SECRET_CANARY"), 0o600); err != nil {
		t.Fatal(err)
	}
	victimDB := filepath.Join(outside, "victim.db")
	vdb, err := sql.Open("sqlite", victimDB)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := vdb.Exec("CREATE TABLE secrets (v TEXT); INSERT INTO secrets VALUES ('VICTIM_DB_CANARY');"); err != nil {
		t.Fatal(err)
	}
	_ = vdb.Close()

	resultPath := filepath.Join(scopeRoot, "confined-result.json")
	cmd := exec.Command(os.Args[0], "-test.run=^TestSQLiteConfinedProcessHelper$")
	cmd.Env = append(os.Environ(),
		"MAWAM_SQLITE_CONFINE_HELPER=1",
		"MAWAM_SQLITE_SCOPE_ROOT="+scopeRoot,
		"MAWAM_SQLITE_SCOPE_DB="+scopeDB,
		"MAWAM_SQLITE_VICTIM_TEXT="+victimText,
		"MAWAM_SQLITE_VICTIM_DB="+victimDB,
		"MAWAM_SQLITE_RESULT="+resultPath,
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("confined helper failed: %v\n%s", err, out)
	}
	raw, err := os.ReadFile(resultPath)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		ScopeReadOK         bool `json:"scopeReadOk"`
		VictimTextBlocked   bool `json:"victimTextBlocked"`
		VictimWriteBlocked  bool `json:"victimWriteBlocked"`
		DirectAttachBlocked bool `json:"directAttachBlocked"`
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if !got.ScopeReadOK || !got.VictimTextBlocked || !got.VictimWriteBlocked || !got.DirectAttachBlocked {
		t.Fatalf("OS confinement checks failed: %+v", got)
	}
}

func TestSQLiteConfinedProcessHelper(t *testing.T) {
	if os.Getenv("MAWAM_SQLITE_CONFINE_HELPER") != "1" {
		t.Skip("helper process only")
	}
	scopeRoot := os.Getenv("MAWAM_SQLITE_SCOPE_ROOT")
	scopeDB := os.Getenv("MAWAM_SQLITE_SCOPE_DB")
	victimText := os.Getenv("MAWAM_SQLITE_VICTIM_TEXT")
	victimDB := os.Getenv("MAWAM_SQLITE_VICTIM_DB")
	resultPath := os.Getenv("MAWAM_SQLITE_RESULT")
	if err := ConfineProcess(scopeRoot); err != nil {
		t.Fatal(err)
	}
	out := map[string]bool{}
	db, err := sql.Open("sqlite", "file:"+scopeDB+"?mode=ro")
	if err == nil {
		var v string
		err = db.QueryRow("SELECT v FROM docs").Scan(&v)
		out["scopeReadOk"] = err == nil && v == "SCOPE_OK"
		_ = db.Close()
	}
	if _, err := os.ReadFile(victimText); err != nil {
		out["victimTextBlocked"] = true
	}
	if err := os.WriteFile(victimText, []byte("overwritten"), 0o600); err != nil {
		out["victimWriteBlocked"] = true
	}
	// Bypass the SQL policy directly to prove the OS boundary holds the engine itself.
	rawDB, err := sql.Open("sqlite", "file:"+scopeDB+"?mode=ro")
	if err == nil {
		var v string
		escapedVictim := strings.ReplaceAll(victimDB, "'", "''")
		attachErr := rawDB.QueryRow("ATTACH DATABASE '" + escapedVictim + "' AS victim").Err()
		if attachErr == nil {
			attachErr = rawDB.QueryRow("SELECT v FROM victim.secrets").Scan(&v)
		}
		out["directAttachBlocked"] = attachErr != nil
		_ = rawDB.Close()
	}
	raw, _ := json.Marshal(out)
	if err := os.WriteFile(resultPath, raw, 0o600); err != nil {
		t.Fatal(err)
	}
}
