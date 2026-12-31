package sqlite

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
)

func TestSQLiteRejectsFinalSymlinkEscape(t *testing.T) {
	dir := t.TempDir()
	outside := t.TempDir()
	outsideDB := filepath.Join(outside, "secret.db")
	db, err := sql.Open("sqlite", outsideDB)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("CREATE TABLE secrets (value TEXT)"); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()
	if err := os.Symlink(outsideDB, filepath.Join(dir, "app.db")); err != nil {
		t.Skip("symlinks unavailable:", err)
	}
	c := New(projectdb.Config{Dir: dir})
	if res := c.Test(context.Background(), projectdb.Request{Engine: "sqlite", Database: "app.db"}); res.OK {
		t.Fatalf("Test accepted final symlink to outside database: %+v", res)
	}
	res := c.Data(context.Background(), projectdb.DataRequest{
		Action:     projectdb.ActionList,
		Connection: projectdb.Request{Engine: "sqlite", Database: "app.db"},
		Table:      "secrets",
	})
	if res.OK {
		t.Fatalf("Data accepted final symlink to outside database: %+v", res)
	}
}

func TestSQLiteProjectScopeCannotCrossProjectBoundary(t *testing.T) {
	base := t.TempDir()
	p1 := New(projectdb.Config{Dir: base, Project: "project-a"})
	table := []projectdb.Table{{Name: "Secrets", Columns: []projectdb.Column{{Name: "Value", Type: "text"}}}}
	applied := p1.Data(context.Background(), projectdb.DataRequest{
		Action:     projectdb.ActionApply,
		Connection: projectdb.Request{Engine: "sqlite", Database: "app.db"},
		Tables:     table,
	})
	if !applied.OK || !applied.Applied {
		t.Fatalf("project-a apply failed: %+v", applied)
	}
	if _, err := os.Stat(filepath.Join(base, projectStoreDir, "project-a", "app.db")); err != nil {
		t.Fatalf("expected project-scoped database file: %v", err)
	}
	if _, err := os.Stat(filepath.Join(base, "app.db")); err == nil {
		t.Fatal("project-scoped database must not be written to the shared root")
	}
	p2 := New(projectdb.Config{Dir: base, Project: "project-b"})
	for _, name := range []string{"../project-a/app.db", "project-a/app.db", ".mawam-projects/project-a/app.db"} {
		res := p2.Data(context.Background(), projectdb.DataRequest{
			Action:     projectdb.ActionList,
			Connection: projectdb.Request{Engine: "sqlite", Database: name},
			Table:      "Secrets",
		})
		if res.OK {
			t.Fatalf("project-b accessed project-a database via %q: %+v", name, res)
		}
	}
	if res := p2.Test(context.Background(), projectdb.Request{Engine: "sqlite", Database: "../project-a/app.db"}); res.OK {
		t.Fatalf("project-b test traversed into project-a: %+v", res)
	}
	bad := New(projectdb.Config{Dir: base, Project: "../escape"})
	if res := bad.Test(context.Background(), projectdb.Request{Engine: "sqlite", Database: "app.db"}); res.OK || !strings.Contains(res.Message, "not valid") {
		t.Fatalf("invalid project id accepted: %+v", res)
	}
}

func TestSQLiteProjectFolderSymlinkRejected(t *testing.T) {
	base := t.TempDir()
	outside := t.TempDir()
	if err := os.MkdirAll(filepath.Join(base, projectStoreDir), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(base, projectStoreDir, "project-a")); err != nil {
		t.Skip("symlinks unavailable:", err)
	}
	c := New(projectdb.Config{Dir: base, Project: "project-a"})
	if res := c.Test(context.Background(), projectdb.Request{Engine: "sqlite", Database: "app.db"}); res.OK {
		t.Fatalf("accepted symlinked project folder: %+v", res)
	}
}

func TestSQLiteLegacyProjectDatabaseRequiresAuthoritativeMigration(t *testing.T) {
	base := t.TempDir()
	legacy := filepath.Join(base, "app.db")
	db, err := sql.Open("sqlite", legacy)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("PRAGMA journal_mode=WAL; CREATE TABLE notes (id INTEGER PRIMARY KEY, body TEXT); INSERT INTO notes VALUES (1, 'legacy-data');"); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()
	before, _ := os.ReadFile(legacy)
	c := New(projectdb.Config{Dir: base, Project: "project-a"})
	// A normal project-scoped connector must not implicitly claim or move legacy data.
	if res := c.Test(context.Background(), projectdb.Request{Engine: "sqlite", Database: "app.db"}); res.OK || !strings.Contains(res.Message, "Legacy SQLite database requires") {
		t.Fatalf("legacy database was implicitly claimed by connector: %+v", res)
	}
	if res := c.Data(context.Background(), projectdb.DataRequest{
		Action:     projectdb.ActionList,
		Connection: projectdb.Request{Engine: "sqlite", Database: "app.db"},
		Table:      "notes",
	}); res.OK || !strings.Contains(res.Message, "Legacy SQLite database requires") {
		t.Fatalf("legacy database was opened for data access without migration: %+v", res)
	}
	scoped := filepath.Join(base, projectStoreDir, "project-a", "app.db")
	if _, err := os.Lstat(scoped); !os.IsNotExist(err) {
		t.Fatalf("connector created/moved scoped database without authoritative migration: %v", err)
	}
	if after, _ := os.ReadFile(legacy); string(after) != string(before) {
		t.Fatal("connector mutated legacy database file")
	}
	// Read-only preflight is allowed only when the sandbox controller explicitly grants it.
	preflight := New(projectdb.Config{Dir: base, Project: "project-a", LegacyReadOnly: true})
	if res := preflight.Test(context.Background(), projectdb.Request{Engine: "sqlite", Database: "app.db"}); !res.OK || !strings.Contains(res.Message, "found") {
		t.Fatalf("authorized read-only legacy preflight failed: %+v", res)
	}
	if _, err := os.Lstat(scoped); !os.IsNotExist(err) {
		t.Fatalf("read-only preflight moved/created scoped file: %v", err)
	}
	if after, _ := os.ReadFile(legacy); string(after) != string(before) {
		t.Fatal("read-only preflight mutated legacy database file")
	}
	// Preflight flag never authorizes data writes.
	if res := preflight.Data(context.Background(), projectdb.DataRequest{
		Action:     projectdb.ActionList,
		Connection: projectdb.Request{Engine: "sqlite", Database: "app.db"},
		Table:      "notes",
	}); res.OK {
		t.Fatalf("LegacyReadOnly config allowed data access: %+v", res)
	}
}

func TestSQLiteLegacyConflictSymlinkAndOrphanSidecarsFailClosed(t *testing.T) {
	base := t.TempDir()
	legacy := filepath.Join(base, "conflict.db")
	if err := os.WriteFile(legacy, []byte("legacy"), 0o600); err != nil {
		t.Fatal(err)
	}
	scopedDir := filepath.Join(base, projectStoreDir, "project-a")
	if err := os.MkdirAll(scopedDir, 0o750); err != nil {
		t.Fatal(err)
	}
	scoped := filepath.Join(scopedDir, "conflict.db")
	if err := os.WriteFile(scoped, []byte("scoped"), 0o600); err != nil {
		t.Fatal(err)
	}
	c := New(projectdb.Config{Dir: base, Project: "project-a", LegacyReadOnly: true})
	if res := c.Test(context.Background(), projectdb.Request{Engine: "sqlite", Database: "conflict.db"}); res.OK || !strings.Contains(res.Message, "Both a legacy") {
		t.Fatalf("expected conflict failure, got %+v", res)
	}
	if b, _ := os.ReadFile(legacy); string(b) != "legacy" {
		t.Fatal("conflict resolution altered legacy file")
	}
	if b, _ := os.ReadFile(scoped); string(b) != "scoped" {
		t.Fatal("conflict resolution altered scoped file")
	}

	outside := t.TempDir()
	ext := filepath.Join(outside, "secret.db")
	if err := os.WriteFile(ext, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(ext, filepath.Join(base, "link.db")); err != nil {
		t.Skip("symlinks unavailable:", err)
	}
	c2 := New(projectdb.Config{Dir: base, Project: "project-b", LegacyReadOnly: true})
	if res := c2.Test(context.Background(), projectdb.Request{Engine: "sqlite", Database: "link.db"}); res.OK {
		t.Fatalf("legacy symlink was accepted: %+v", res)
	}

	// Orphan journal/sidecar files must fail closed instead of being ignored or replaced.
	if err := os.WriteFile(filepath.Join(base, "orphan.db-wal"), []byte("wal"), 0o600); err != nil {
		t.Fatal(err)
	}
	c3 := New(projectdb.Config{Dir: base, Project: "project-c"})
	if res := c3.Test(context.Background(), projectdb.Request{Engine: "sqlite", Database: "orphan.db"}); res.OK || !strings.Contains(res.Message, "without its main database file") {
		t.Fatalf("orphan legacy sidecar accepted: %+v", res)
	}
	orphanTargetDir := filepath.Join(base, projectStoreDir, "project-d")
	if err := os.MkdirAll(orphanTargetDir, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(orphanTargetDir, "scoped.db-shm"), []byte("shm"), 0o600); err != nil {
		t.Fatal(err)
	}
	c4 := New(projectdb.Config{Dir: base, Project: "project-d"})
	if res := c4.Test(context.Background(), projectdb.Request{Engine: "sqlite", Database: "scoped.db"}); res.OK || !strings.Contains(res.Message, "without its main database file") {
		t.Fatalf("orphan scoped sidecar accepted: %+v", res)
	}
}
