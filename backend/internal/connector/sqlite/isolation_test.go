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
	if _, err := os.Stat(filepath.Join(base, "project-a", "app.db")); err != nil {
		t.Fatalf("expected project-scoped database file: %v", err)
	}
	if _, err := os.Stat(filepath.Join(base, "app.db")); err == nil {
		t.Fatal("project-scoped database must not be written to the shared root")
	}
	p2 := New(projectdb.Config{Dir: base, Project: "project-b"})
	for _, name := range []string{"../project-a/app.db", "project-a/app.db"} {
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
	if err := os.Symlink(outside, filepath.Join(base, "project-a")); err != nil {
		t.Skip("symlinks unavailable:", err)
	}
	c := New(projectdb.Config{Dir: base, Project: "project-a"})
	if res := c.Test(context.Background(), projectdb.Request{Engine: "sqlite", Database: "app.db"}); res.OK {
		t.Fatalf("accepted symlinked project folder: %+v", res)
	}
}
