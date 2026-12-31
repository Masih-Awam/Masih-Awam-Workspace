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

var projectIDPattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_-]{0,62}$`)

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
	if !projectIDPattern.MatchString(c.cfg.Project) {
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

func syncDirBestEffort(dir string) {
	if d, err := os.Open(dir); err == nil {
		_ = d.Sync()
		_ = d.Close()
	}
}

// migrateLegacySQLiteFile non-destructively relocates a pre-project-scoped SQLite file
// from the shared database root into the project's isolated storage root. It refuses
// ambiguous states (both old and new files present, symlink/unsafe paths) and never
// creates an empty replacement database.
func (c *Connector) migrateLegacySQLiteFile(base, root, legacy, full string) string {
	if c.cfg.Project == projectdb.ProbeProject {
		return ""
	}
	if _, err := os.Lstat(full); err == nil {
		if _, legacyErr := os.Lstat(legacy); legacyErr == nil {
			return "Both a legacy database file and a project-scoped database file exist; resolve the duplicate manually."
		}
		return ""
	} else if !errors.Is(err, os.ErrNotExist) {
		return "The database file cannot be read."
	}
	legacyInfo, err := os.Lstat(legacy)
	if errors.Is(err, os.ErrNotExist) {
		return ""
	}
	if err != nil {
		return "The legacy database file cannot be read."
	}
	if legacyInfo.Mode()&os.ModeSymlink != 0 {
		return "The file must stay inside the projects folder."
	}
	if legacyInfo.IsDir() {
		return "That path is a folder, not a database file."
	}
	if !legacyInfo.Mode().IsRegular() {
		return "The legacy database file is not a regular file."
	}
	if !rejectSymlinkComponents(base, legacy) || !rejectSymlinkComponents(base, full) {
		return "The file must stay inside the projects folder."
	}
	parent := filepath.Dir(full)
	if err := os.MkdirAll(filepath.Dir(legacy), 0o750); err != nil {
		return "The projects folder is not writable."
	}
	if err := os.MkdirAll(parent, 0o750); err != nil {
		return "The project database folder is not writable."
	}
	if !rejectSymlinkComponents(base, parent) {
		return "The file must stay inside the projects folder."
	}
	if _, err := os.Lstat(full); err == nil {
		return "Both a legacy database file and a project-scoped database file exist; resolve the duplicate manually."
	} else if !errors.Is(err, os.ErrNotExist) {
		return "The database file cannot be read."
	}
	if err := os.Rename(legacy, full); err != nil {
		return "The legacy database file could not be migrated into project storage."
	}
	for _, suffix := range []string{"-wal", "-shm"} {
		from, to := legacy+suffix, full+suffix
		info, statErr := os.Lstat(from)
		if errors.Is(statErr, os.ErrNotExist) {
			continue
		}
		if statErr != nil || info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
			return "The legacy database sidecar file is unsafe to migrate."
		}
		if _, dstErr := os.Lstat(to); dstErr == nil {
			return "Both legacy and project-scoped database sidecar files exist; resolve manually."
		}
		if err := os.Rename(from, to); err != nil {
			return "The legacy database sidecar file could not be migrated into project storage."
		}
	}
	syncDirBestEffort(filepath.Dir(legacy))
	syncDirBestEffort(parent)
	return ""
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
	if c.cfg.Project != "" {
		legacy := filepath.Join(base, clean)
		if !strings.HasPrefix(legacy, base+string(filepath.Separator)) {
			return "", "The file must stay inside the projects folder."
		}
		if msg := c.migrateLegacySQLiteFile(base, root, legacy, full); msg != "" {
			return "", msg
		}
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
