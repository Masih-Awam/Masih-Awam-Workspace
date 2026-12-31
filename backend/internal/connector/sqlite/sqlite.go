package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"

	_ "github.com/glebarez/go-sqlite" // registers the "sqlite" database/sql driver

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
)

func validSQLiteProjectScope(project string) bool {
	return project == projectdb.ProbeProject || domain.ValidProjectID(project)
}

const projectStoreDir = ".mawam-projects"

// root returns the canonical database root. In project-scoped mode (sandboxd always sets
// PROJECT_DB_PROJECT) this is Dir/<project>, so one project cannot address another project's
// SQLite files by supplying its folder in the relative database path.
func (c *Connector) baseRoot() (string, string) {
	base, err := filepath.Abs(c.cfg.Dir)
	if err != nil || strings.TrimSpace(c.cfg.Dir) == "" {
		return "", "The projects folder is not configured."
	}
	if real, err := filepath.EvalSymlinks(base); err == nil {
		base = real
	}
	return base, ""
}

func (c *Connector) root() (string, string) {
	base, problem := c.baseRoot()
	if problem != "" {
		return "", problem
	}
	if c.cfg.Project == "" {
		return base, ""
	}
	if !validSQLiteProjectScope(c.cfg.Project) {
		return "", "The project database folder is not valid."
	}
	baseInfo, err := os.Lstat(base)
	if err == nil && baseInfo.Mode()&os.ModeSymlink != 0 {
		return "", "The file must stay inside the projects folder."
	}
	container := filepath.Join(base, projectStoreDir)
	if info, err := os.Lstat(container); err == nil {
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return "", "The file must stay inside the projects folder."
		}
	}
	root := filepath.Join(container, c.cfg.Project)
	if info, err := os.Lstat(root); err == nil && (info.Mode()&os.ModeSymlink != 0 || !info.IsDir()) {
		return "", "The file must stay inside the projects folder."
	}
	if !rejectSymlinkComponents(base, root) {
		return "", "The file must stay inside the projects folder."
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

// inspectSQLiteFileSet validates the complete main + rollback-journal + WAL/SHM
// inventory without mutating it and reports whether the main database exists.
func inspectSQLiteFileSet(main string) (bool, error) {
	hasMain := false
	for _, suffix := range []string{"", "-journal", "-wal", "-shm"} {
		info, err := os.Lstat(main + suffix)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return false, errors.New("the file cannot be read")
		}
		if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
			return false, errors.New("the file must be a regular file inside the projects folder")
		}
		if suffix == "" {
			hasMain = true
		}
	}
	if !hasMain {
		for _, suffix := range []string{"-journal", "-wal", "-shm"} {
			if _, err := os.Lstat(main + suffix); err == nil {
				return false, errors.New("database journal or sidecar exists without its main database file")
			}
		}
	}
	return hasMain, nil
}

// resolve maps the path a user typed to a file below the (optionally project-scoped)
// database root. It refuses anything that could leave that folder: absolute paths,
// "..", symlinks, orphan sidecars, and un-migrated legacy files for write/data use.
// allowLegacyRead is true only for the read-only preflight path authorized by the
// sandbox controller after it verifies unique ownership and clean sidecar state.
func (c *Connector) resolveFile(file string, allowLegacyRead bool) (string, string) {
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
	base, problem := c.baseRoot()
	if problem != "" {
		return "", problem
	}
	parts := strings.Split(filepath.ToSlash(clean), "/")
	if c.cfg.Project != "" && len(parts) > 0 && parts[0] == projectStoreDir {
		return "", "The file must stay inside the projects folder."
	}
	full := filepath.Join(root, clean)
	if !strings.HasPrefix(full, root+string(filepath.Separator)) {
		return "", "The file must stay inside the projects folder."
	}
	if !rejectSymlinkComponents(root, full) {
		return "", "The file must stay inside the projects folder."
	}
	scopedExists, err := inspectSQLiteFileSet(full)
	if err != nil {
		return "", err.Error()
	}
	if c.cfg.Project == "" || c.cfg.Project == projectdb.ProbeProject {
		if scopedExists {
			if real, evalErr := filepath.EvalSymlinks(filepath.Dir(full)); evalErr == nil {
				full = filepath.Join(real, filepath.Base(full))
			}
			if !strings.HasPrefix(full, root+string(filepath.Separator)) {
				return "", "The file must stay inside the projects folder."
			}
		}
		return full, ""
	}
	legacy := filepath.Join(base, clean)
	if !strings.HasPrefix(legacy, base+string(filepath.Separator)) {
		return "", "The file must stay inside the projects folder."
	}
	if !rejectSymlinkComponents(base, legacy) {
		return "", "The file must stay inside the projects folder."
	}
	legacyExists, err := inspectSQLiteFileSet(legacy)
	if err != nil {
		return "", err.Error()
	}
	if scopedExists && legacyExists {
		return "", "Both a legacy database file and a project-scoped database file exist; resolve the duplicate manually."
	}
	if scopedExists {
		if real, evalErr := filepath.EvalSymlinks(filepath.Dir(full)); evalErr == nil {
			full = filepath.Join(real, filepath.Base(full))
		}
		if !strings.HasPrefix(full, root+string(filepath.Separator)) {
			return "", "The file must stay inside the projects folder."
		}
		return full, ""
	}
	if legacyExists {
		if !allowLegacyRead {
			return "", "Legacy SQLite database requires authoritative project migration before use."
		}
		return legacy, ""
	}
	return full, ""
}

func (c *Connector) resolve(file string) (string, string) {
	return c.resolveFile(file, false)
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
	path, problem := c.resolveFile(req.Database, c.cfg.LegacyReadOnly)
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
