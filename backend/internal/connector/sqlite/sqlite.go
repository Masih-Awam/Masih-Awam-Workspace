package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	_ "github.com/glebarez/go-sqlite" // registers the "sqlite" database/sql driver

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
)

var projectIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,62}$`)

// root returns the canonical database root. In project-scoped mode (sandboxd always sets
// PROJECT_DB_PROJECT) this is Dir/<project>, so one project cannot address another project's
// SQLite files by supplying its folder in the relative database path.
func (c *Connector) root() (string, string) {
	base, err := filepath.Abs(c.cfg.Dir)
	if err != nil || strings.TrimSpace(c.cfg.Dir) == "" {
		return "", "The projects folder is not configured."
	}
	if real, err := filepath.EvalSymlinks(base); err == nil {
		base = real
	}
	if c.cfg.Project == "" {
		return base, ""
	}
	if !projectIDPattern.MatchString(c.cfg.Project) {
		return "", "The project database folder is not valid."
	}
	root := filepath.Join(base, c.cfg.Project)
	if info, err := os.Lstat(root); err == nil && info.Mode()&os.ModeSymlink != 0 {
		return "", "The file must stay inside the projects folder."
	}
	if info, err := os.Stat(root); err == nil && !info.IsDir() {
		return "", "The project database folder is not valid."
	}
	return root, ""
}

// rejectSymlinkComponents refuses any existing symlink between root and full. This covers
// both parent directories and the final database file (Lstat, not Stat).
func rejectSymlinkComponents(root, full string) bool {
	rel, err := filepath.Rel(root, full)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return false
	}
	cur := root
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		if part == "" || part == "." {
			continue
		}
		cur = filepath.Join(cur, part)
		info, err := os.Lstat(cur)
		if err != nil {
			// Missing components or a non-directory parent are reported by the caller's
			// Stat/Open; this helper only rejects actual symlink components.
			return true
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return false
		}
	}
	return true
}

// resolve maps the path a user typed to a file below the (optionally project-scoped) database
// root. It refuses anything that could leave that folder: absolute paths, "..", and symlinks.
func (c *Connector) resolve(file string) (string, string) {
	file = strings.TrimSpace(file)
	switch {
	case file == "" || len(file) > projectdb.MaxField || projectdb.HasControl(file):
		return "", "Enter the database file name."
	case filepath.IsAbs(file) || strings.HasPrefix(file, "/") || strings.HasPrefix(file, `\`) || strings.Contains(file, ":"):
		return "", "Use a path relative to the projects folder, such as app.db."
	}
	clean := filepath.Clean(filepath.FromSlash(file))
	if clean == "." || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", "The file must stay inside the projects folder."
	}
	root, problem := c.root()
	if problem != "" {
		return "", problem
	}
	full := filepath.Join(root, clean)
	if !strings.HasPrefix(full, root+string(filepath.Separator)) {
		return "", "The file must stay inside the projects folder."
	}
	if !rejectSymlinkComponents(root, full) {
		return "", "The file must stay inside the projects folder."
	}
	// Resolve links in the part that exists, so a symlink inside the folder cannot lead out of it.
	if real, err := filepath.EvalSymlinks(filepath.Dir(full)); err == nil {
		full = filepath.Join(real, filepath.Base(full))
	}
	if !strings.HasPrefix(full, root+string(filepath.Separator)) {
		return "", "The file must stay inside the projects folder."
	}
	if info, err := os.Lstat(full); err == nil && info.Mode()&os.ModeSymlink != 0 {
		return "", "The file must stay inside the projects folder."
	}
	return full, ""
}

// ensureDatabaseParent creates missing directories for an explicit new database apply.
// Root.MkdirAll follows only symlinks that stay within the configured projects directory.
func (c *Connector) ensureDatabaseParent(path string) (string, error) {
	root, problem := c.root()
	if problem != "" {
		return "", errors.New(problem)
	}
	parent, err := filepath.Abs(filepath.Dir(path))
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(root, parent)
	if err != nil || rel == ".." || filepath.IsAbs(rel) || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", errors.New("database parent is outside the projects directory")
	}
	if err := os.MkdirAll(root, 0o750); err != nil {
		return "", err
	}
	rootDir, err := os.OpenRoot(root)
	if err != nil {
		return "", err
	}
	defer func() { _ = rootDir.Close() }()
	if !rejectSymlinkComponents(root, parent) {
		return "", errors.New("database parent is outside the projects directory")
	}
	if err := rootDir.MkdirAll(rel, 0o750); err != nil {
		return "", err
	}
	resolvedParent, err := filepath.EvalSymlinks(parent)
	if err != nil {
		return "", err
	}
	resolvedRel, err := filepath.Rel(root, resolvedParent)
	if err != nil || resolvedRel == ".." || filepath.IsAbs(resolvedRel) || strings.HasPrefix(resolvedRel, ".."+string(filepath.Separator)) {
		return "", errors.New("database parent is outside the projects directory")
	}
	return filepath.Join(resolvedParent, filepath.Base(path)), nil
}

// Test checks that the file can be opened read-only, or that a new one could be created. It never creates it.
func (c *Connector) Test(ctx context.Context, req projectdb.Request) projectdb.Result {
	path, problem := c.resolve(req.Database)
	if problem != "" {
		return fail("%s", problem)
	}
	info, err := os.Stat(path)
	switch {
	case err == nil && info.IsDir():
		return fail("That path is a folder, not a database file.")
	case err == nil:
		return openReadOnly(ctx, path)
	case !errors.Is(err, os.ErrNotExist):
		return fail("The file cannot be read.")
	}
	// New file: the test must not create it, but it can check that one could be created.
	dir := filepath.Dir(path)
	for {
		if _, err := os.Stat(dir); err == nil {
			break
		}
		next := filepath.Dir(dir)
		if next == dir {
			return fail("The projects folder does not exist.")
		}
		dir = next
	}
	probe, err := os.CreateTemp(dir, ".write-test-*")
	if err != nil {
		return fail("The projects folder is not writable.")
	}
	name := probe.Name()
	_ = probe.Close()
	_ = os.Remove(name)
	return projectdb.Result{OK: true, Message: "New file. It is created on first run."}
}

func openReadOnly(ctx context.Context, path string) projectdb.Result {
	db, err := sql.Open("sqlite", readOnlyURI(path))
	if err != nil {
		return fail("The file cannot be opened.")
	}
	defer func() { _ = db.Close() }()
	var tables int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_master").Scan(&tables); err != nil {
		return fail("That file is not a SQLite database.")
	}
	return projectdb.Result{OK: true, Message: "SQLite file found."}
}

// readOnlyURI is a "file:" URI with mode=ro: nothing is created or written, and characters that are special in
// a SQLite URI are percent-encoded so the path cannot turn into a different URI.
func readOnlyURI(path string) string {
	return "file:" + strings.NewReplacer("%", "%25", "?", "%3f", "#", "%23").Replace(path) + "?mode=ro"
}

// Connector tests SQLite files inside the projects folder.
type Connector struct{ cfg projectdb.Config }

func New(cfg projectdb.Config) *Connector { return &Connector{cfg: cfg} }

func fail(format string, args ...any) projectdb.Result { return projectdb.Fail(format, args...) }
