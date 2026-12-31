package sandboxd

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
)

var errSQLiteLegacyConflict = errors.New("legacy SQLite database path is ambiguous or shared between projects")

var projectScopeID = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_-]{0,62}$`)

func (d *Daemon) connectorEnvValue(key string) string {
	prefix := key + "="
	for _, entry := range d.cfg.ConnectorEnv {
		if strings.HasPrefix(entry, prefix) {
			return strings.TrimPrefix(entry, prefix)
		}
	}
	if len(d.cfg.ConnectorEnv) == 0 {
		return os.Getenv(key)
	}
	return ""
}

func cleanSQLiteRel(raw string) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || len(trimmed) > projectdb.MaxField || projectdb.HasControl(trimmed) {
		return "", false
	}
	if filepath.IsAbs(trimmed) || strings.HasPrefix(trimmed, "/") || strings.HasPrefix(trimmed, `\`) || strings.Contains(trimmed, ":") {
		return "", false
	}
	clean := path.Clean(strings.ReplaceAll(trimmed, `\`, "/"))
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") || strings.HasPrefix(clean, "/") {
		return "", false
	}
	if strings.Split(clean, "/")[0] == ".mawam-projects" {
		return "", false
	}
	return clean, true
}

// prepareSQLiteScope enforces the storage transition contract before invoking the
// connector: project-scoped execution/preflight must use the project's isolated root,
// legacy flat files are migrated non-destructively only when uniquely claimed, and
// shared/ambiguous legacy ownership fails closed instead of creating an empty database.
func (d *Daemon) prepareSQLiteScope(project, rawDatabase string) error {
	if project == "" || project == projectdb.ProbeProject {
		return nil
	}
	if !projectScopeID.MatchString(project) {
		return fmt.Errorf("%w: invalid project scope", errSQLiteLegacyConflict)
	}
	clean, ok := cleanSQLiteRel(rawDatabase)
	if !ok {
		return nil // let the connector report the path validation error
	}
	baseDir := strings.TrimSpace(d.connectorEnvValue("PROJECT_DB_DIR"))
	if baseDir == "" {
		return nil
	}
	base, err := filepath.Abs(baseDir)
	if err != nil {
		return err
	}
	if real, evalErr := filepath.EvalSymlinks(base); evalErr == nil {
		base = real
	}
	legacy := filepath.Join(base, filepath.FromSlash(clean))
	scoped := filepath.Join(base, ".mawam-projects", project, filepath.FromSlash(clean))
	if _, err := os.Lstat(legacy); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return nil
	}
	if _, err := os.Lstat(scoped); err == nil {
		return fmt.Errorf("%w: both legacy and project-scoped database files exist for %q", errSQLiteLegacyConflict, clean)
	}
	refs, err := d.conns.DatabaseRefs()
	if err != nil {
		return fmt.Errorf("%w: inspect saved connection ownership: %v", errSQLiteLegacyConflict, err)
	}
	owners := refs[clean]
	if len(owners) == 0 {
		return nil
	}
	for _, owner := range owners {
		if owner != project {
			return fmt.Errorf("%w: %q is also referenced by project %q", errSQLiteLegacyConflict, clean, owner)
		}
	}
	return nil
}
