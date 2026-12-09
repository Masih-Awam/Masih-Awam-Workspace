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

func newTester(t *testing.T) (*Connector, string) {
	t.Helper()
	dir := t.TempDir()
	return New(projectdb.Config{Dir: dir}), dir
}

func TestSQLitePathsCannotLeaveTheProjectsFolder(t *testing.T) {
	tester, dir := newTester(t)
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(dir, "escape")); err != nil {
		t.Skip("symlinks unavailable:", err)
	}
	for _, bad := range []string{
		"", "   ", "/etc/passwd", `\windows\x`, "C:/x.db", "../x.db", "a/../../x.db", "..", ".",
		"escape/x.db", "nul\x00.db", strings.Repeat("a", 300),
	} {
		if full, problem := tester.resolve(bad); problem == "" {
			t.Errorf("%q must be refused, resolved to %s", bad, full)
		}
	}
	for _, good := range []string{"app.db", "data/app.db", "./a/b/c.sqlite"} {
		full, problem := tester.resolve(good)
		root, _ := filepath.EvalSymlinks(dir)
		if problem != "" || !strings.HasPrefix(full, root+string(filepath.Separator)) {
			t.Errorf("%q: %q %q", good, full, problem)
		}
	}
}

func TestSQLiteTest(t *testing.T) {
	tester, dir := newTester(t)
	ctx := context.Background()

	// Missing file: ok, and the test must not create it.
	res := tester.Test(ctx, projectdb.Request{Engine: "sqlite", Database: "new.db"})
	if !res.OK || !strings.Contains(res.Message, "created on first run") {
		t.Fatalf("missing file: %+v", res)
	}
	if _, err := os.Stat(filepath.Join(dir, "new.db")); err == nil {
		t.Fatal("a test must not create the database file")
	}
	if left, _ := filepath.Glob(filepath.Join(dir, ".write-test-*")); len(left) > 0 {
		t.Fatalf("the write probe was left behind: %v", left)
	}

	// Real database.
	path := filepath.Join(dir, "real.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("CREATE TABLE t (id INTEGER)"); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()
	if res := tester.Test(ctx, projectdb.Request{Engine: "sqlite", Database: "real.db"}); !res.OK || !strings.Contains(res.Message, "found") {
		t.Fatalf("real database: %+v", res)
	}

	// Not a database, and a folder.
	if err := os.WriteFile(filepath.Join(dir, "junk.db"), []byte(strings.Repeat("junk", 100)), 0o600); err != nil {
		t.Fatal(err)
	}
	if res := tester.Test(ctx, projectdb.Request{Engine: "sqlite", Database: "junk.db"}); res.OK {
		t.Fatalf("junk file accepted: %+v", res)
	}
	if err := os.Mkdir(filepath.Join(dir, "folder"), 0o750); err != nil {
		t.Fatal(err)
	}
	if res := tester.Test(ctx, projectdb.Request{Engine: "sqlite", Database: "folder"}); res.OK {
		t.Fatalf("folder accepted: %+v", res)
	}
	// URI parameters in the name are part of a file name, never options: nothing may be created.
	tester.Test(ctx, projectdb.Request{Engine: "sqlite", Database: "x.db?mode=rwc"})
	if left, _ := filepath.Glob(filepath.Join(dir, "x.db*")); len(left) > 0 {
		t.Fatalf("URI parameters in the name must not be interpreted: %v", left)
	}
}
