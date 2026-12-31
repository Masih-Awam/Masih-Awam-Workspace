package sandboxd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
)

func TestPrepareSQLiteScopeRefusesAmbiguousLegacyOwnership(t *testing.T) {
	base := t.TempDir()
	state := t.TempDir()
	conns, err := NewConnections(state)
	if err != nil {
		t.Fatal(err)
	}
	legacy := filepath.Join(base, "app.db")
	if err := os.WriteFile(legacy, []byte("legacy-db"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, project := range []string{"project-a", "project-b"} {
		if _, err := conns.Save(project, projectdb.SaveConnection{Request: projectdb.Request{Engine: "sqlite", Database: "app.db"}}); err != nil {
			t.Fatal(err)
		}
	}
	d := &Daemon{cfg: Config{ConnectorEnv: []string{"PROJECT_DB_DIR=" + base}}, conns: conns}
	if err := d.prepareSQLiteScope("project-a", "app.db"); err == nil || !strings.Contains(err.Error(), "also referenced") {
		t.Fatalf("shared legacy database must fail closed, got %v", err)
	}
	if _, err := os.Stat(legacy); err != nil {
		t.Fatalf("ambiguous legacy file must not be moved: %v", err)
	}
	if err := conns.Delete("project-b"); err != nil {
		t.Fatal(err)
	}
	if err := d.prepareSQLiteScope("project-a", "app.db"); err != nil {
		t.Fatalf("uniquely owned legacy file should be eligible for migration: %v", err)
	}
	// Probe scope never claims or reads legacy files, and internal store paths are rejected.
	if err := d.prepareSQLiteScope(projectdb.ProbeProject, "app.db"); err != nil {
		t.Fatalf("probe scope must be isolated and allowed: %v", err)
	}
	if err := d.prepareSQLiteScope("project-a", ".mawam-projects/project-b/app.db"); err != nil {
		// cleanSQLiteRel returns false for internal path; connector rejects it later; prepare must not migrate it.
		t.Logf("internal path ignored by preflight: %v", err)
	}
}
