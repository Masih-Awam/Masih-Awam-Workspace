package sandboxd

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
)

var errSQLiteLegacyConflict = errors.New("legacy SQLite database path is ambiguous, shared, unowned, or unsafe")

const sqliteProjectStoreDir = ".mawam-projects"

type sqliteScopeDecision struct {
	ScopedRoot      string
	AllowLegacyRead bool
}

func validSQLiteScopeProject(project string) bool {
	return project == projectdb.ProbeProject || domain.ValidProjectID(project)
}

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
	if strings.Split(clean, "/")[0] == sqliteProjectStoreDir {
		return "", false
	}
	return clean, true
}

func (d *Daemon) sqliteBaseDir() (string, bool, error) {
	raw := strings.TrimSpace(d.connectorEnvValue("PROJECT_DB_DIR"))
	if raw == "" {
		return "", false, nil
	}
	abs, err := filepath.Abs(raw)
	if err != nil {
		return "", false, err
	}
	real, evalErr := filepath.EvalSymlinks(abs)
	if evalErr == nil {
		return real, true, nil
	}
	if errors.Is(evalErr, os.ErrNotExist) {
		return abs, true, nil
	}
	return "", false, evalErr
}

func ensureNoSymlinkUnderBase(base, full string) error {
	rel, err := filepath.Rel(base, full)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return fmt.Errorf("%w: path escapes database root", errSQLiteLegacyConflict)
	}
	cur := base
	if info, lerr := os.Lstat(cur); lerr == nil {
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return fmt.Errorf("%w: database root is not a real directory", errSQLiteLegacyConflict)
		}
	} else if !errors.Is(lerr, os.ErrNotExist) {
		return fmt.Errorf("%w: inspect database root: %v", errSQLiteLegacyConflict, lerr)
	}
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		if part == "" || part == "." {
			continue
		}
		cur = filepath.Join(cur, part)
		info, lerr := os.Lstat(cur)
		if errors.Is(lerr, os.ErrNotExist) {
			return nil
		}
		if lerr != nil {
			return fmt.Errorf("%w: inspect database path: %v", errSQLiteLegacyConflict, lerr)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%w: database path contains a symlink", errSQLiteLegacyConflict)
		}
	}
	return nil
}

func ensureSQLiteDirectory(base, relDir string) error {
	if err := ensureNoSymlinkUnderBase(base, filepath.Join(base, relDir)); err != nil {
		return err
	}
	full := filepath.Join(base, relDir)
	if err := os.MkdirAll(full, 0o750); err != nil {
		return fmt.Errorf("%w: create project database folder: %v", errSQLiteLegacyConflict, err)
	}
	if err := ensureNoSymlinkUnderBase(base, full); err != nil {
		return err
	}
	info, err := os.Lstat(full)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("%w: project database folder is not a real directory", errSQLiteLegacyConflict)
	}
	return nil
}

func (d *Daemon) authoritativeSQLiteOwner(refs map[string][]string, clean, project string) error {
	owners := append([]string(nil), refs[canonicalSQLiteKey(clean)]...)
	sort.Strings(owners)
	switch {
	case len(owners) == 0:
		return fmt.Errorf("%w: legacy database %q has no saved project connection owner", errSQLiteLegacyConflict, clean)
	case len(owners) > 1:
		return fmt.Errorf("%w: legacy database %q is shared by projects %s", errSQLiteLegacyConflict, clean, strings.Join(owners, ", "))
	case owners[0] != project:
		return fmt.Errorf("%w: legacy database %q is owned by project %q, not %q", errSQLiteLegacyConflict, clean, owners[0], project)
	default:
		return nil
	}
}

// prepareSQLiteScope is the authoritative storage-migration boundary used before any
// connector invocation. Preflight is strictly read-only: it never creates directories,
// claims ownership, writes journals, or moves files. Execution migrates only a legacy
// database uniquely owned by the caller in the startup-frozen immutable pre-upgrade
// ownership inventory (or explicit offline operator adoption), using a durable intent
// journal and crash recovery. Any absent/ambiguous ownership, symlink, orphan sidecar,
// or conflict fails closed before the connector can open/create data.
func (d *Daemon) prepareSQLiteScope(project, rawDatabase string, preflight bool) (sqliteScopeDecision, error) {
	var decision sqliteScopeDecision
	if project == "" {
		return decision, nil
	}
	if !validSQLiteScopeProject(project) {
		return decision, fmt.Errorf("%w: invalid project scope", errSQLiteLegacyConflict)
	}
	base, configured, err := d.sqliteBaseDir()
	if err != nil {
		return decision, err
	}
	if !configured {
		return decision, nil
	}
	if project == projectdb.ProbeProject {
		decision.ScopedRoot = filepath.Join(base, sqliteProjectStoreDir, projectdb.ProbeProject)
		return decision, nil
	}
	clean, ok := cleanSQLiteRel(rawDatabase)
	if !ok {
		return decision, nil // connector reports the invalid relative path
	}
	scopedRoot := filepath.Join(base, sqliteProjectStoreDir, project)
	scoped := filepath.Join(scopedRoot, filepath.FromSlash(clean))
	legacy := filepath.Join(base, filepath.FromSlash(clean))
	decision.ScopedRoot = scopedRoot
	if d.conns == nil {
		return decision, fmt.Errorf("%w: authoritative connection store is unavailable", errSQLiteLegacyConflict)
	}
	err = withSQLiteMigrationLock(d.conns, func() error {
		return d.conns.withOwnershipSnapshot(func(refs map[string][]string) error {
			journal, jerr := loadSQLiteJournal(d.conns, clean)
			if jerr != nil {
				return fmt.Errorf("%w: %v", errSQLiteLegacyConflict, jerr)
			}
			if preflight {
				if journal != nil {
					return fmt.Errorf("%w: SQLite migration recovery is pending; run a data operation before preflight", errSQLiteLegacyConflict)
				}
				return d.preflightSQLiteScope(base, clean, legacy, scoped, project, refs, &decision)
			}
			if journal != nil {
				if journal.Owner != project || canonicalSQLiteKey(journal.Database) != canonicalSQLiteKey(clean) {
					return fmt.Errorf("%w: pending SQLite migration belongs to another project or path", errSQLiteLegacyConflict)
				}
				if err := d.authoritativeSQLiteOwner(refs, clean, project); err != nil {
					return err
				}
				if err := d.recoverSQLiteMigration(journal, base, legacy, scoped, project); err != nil {
					return err
				}
			}
			return d.executeSQLiteScope(base, clean, legacy, scoped, project, refs, &decision)
		})
	})
	return decision, err
}

func (d *Daemon) preflightSQLiteScope(base, clean, legacy, scoped, project string, refs map[string][]string, decision *sqliteScopeDecision) error {
	legacyFiles, err := inspectSQLiteSidecars(legacy, false)
	if err != nil {
		return fmt.Errorf("%w: %v", errSQLiteLegacyConflict, err)
	}
	targetFiles, err := inspectSQLiteSidecars(scoped, false)
	if err != nil {
		return fmt.Errorf("%w: %v", errSQLiteLegacyConflict, err)
	}
	if len(legacyFiles) > 0 && len(targetFiles) > 0 {
		return fmt.Errorf("%w: both legacy and project-scoped SQLite files exist for %q", errSQLiteLegacyConflict, clean)
	}
	if len(targetFiles) > 0 {
		return ensureNoSymlinkUnderBase(base, scoped)
	}
	if len(legacyFiles) == 0 {
		return nil
	}
	if err := d.authoritativeSQLiteOwner(refs, clean, project); err != nil {
		return err
	}
	if err := ensureNoSymlinkUnderBase(base, legacy); err != nil {
		return err
	}
	if err := ensureNoSymlinkUnderBase(base, scoped); err != nil {
		return err
	}
	decision.AllowLegacyRead = true
	return nil
}

func (d *Daemon) executeSQLiteScope(base, clean, legacy, scoped, project string, refs map[string][]string, decision *sqliteScopeDecision) error {
	legacyFiles, err := inspectSQLiteSidecars(legacy, false)
	if err != nil {
		return fmt.Errorf("%w: %v", errSQLiteLegacyConflict, err)
	}
	targetFiles, err := inspectSQLiteSidecars(scoped, false)
	if err != nil {
		return fmt.Errorf("%w: %v", errSQLiteLegacyConflict, err)
	}
	if len(legacyFiles) > 0 && len(targetFiles) > 0 {
		return fmt.Errorf("%w: both legacy and project-scoped SQLite files exist for %q", errSQLiteLegacyConflict, clean)
	}
	if len(targetFiles) > 0 {
		return ensureNoSymlinkUnderBase(base, scoped)
	}
	if len(legacyFiles) == 0 {
		return ensureSQLiteDirectory(base, filepath.Join(sqliteProjectStoreDir, project))
	}
	// Authoritative ownership and complete source/target validation happen before
	// any directory or file mutation (denied executions must be side-effect free).
	if err := d.authoritativeSQLiteOwner(refs, clean, project); err != nil {
		return err
	}
	if err := ensureNoSymlinkUnderBase(base, legacy); err != nil {
		return err
	}
	if err := ensureNoSymlinkUnderBase(base, scoped); err != nil {
		return err
	}
	relDir := filepath.Join(sqliteProjectStoreDir, project)
	if err := ensureSQLiteDirectory(base, relDir); err != nil {
		return err
	}
	targetDirRel := filepath.Join(sqliteProjectStoreDir, project, filepath.Dir(filepath.FromSlash(clean)))
	if err := ensureSQLiteDirectory(base, targetDirRel); err != nil {
		return err
	}
	hashed, err := inspectSQLiteSidecars(legacy, true)
	if err != nil {
		return fmt.Errorf("%w: %v", errSQLiteLegacyConflict, err)
	}
	files := make([]sqliteMigrationFile, len(hashed))
	for i, f := range hashed {
		files[i] = sqliteMigrationFile{Suffix: f.Suffix, Size: f.Size, SHA256: f.SHA256}
	}
	journal := sqliteMigrationJournal{
		Version: 1, Owner: project, Database: clean, Source: legacy, Target: scoped,
		Files: files, CreatedAt: journalCreatedAt(),
	}
	if err := writeSQLiteJournal(d.conns, journal); err != nil {
		return fmt.Errorf("%w: write SQLite migration journal: %v", errSQLiteLegacyConflict, err)
	}
	if err := d.sqliteMigrationHook("after_journal"); err != nil {
		_ = removeSQLiteJournal(d.conns, clean)
		return fmt.Errorf("%w: SQLite migration interrupted after journal: %v", errSQLiteLegacyConflict, err)
	}
	moved, moveErr := d.moveSQLiteJournalFiles(legacy, scoped, journal.Files, false)
	if moveErr == nil {
		moveErr = d.syncSQLiteDirs(legacy, scoped)
	}
	if moveErr == nil {
		moveErr = d.sqliteMigrationHook("before_journal_remove")
	}
	if moveErr != nil {
		if rbErr := d.rollbackMovedSQLiteFiles(legacy, scoped, moved); rbErr != nil {
			return fmt.Errorf("%w: SQLite migration failed (%v) and rollback failed (%v); journal retained for recovery", errSQLiteLegacyConflict, moveErr, rbErr)
		}
		if rmErr := removeSQLiteJournal(d.conns, clean); rmErr != nil {
			return fmt.Errorf("%w: SQLite migration rolled back but journal cleanup failed: %v", errSQLiteLegacyConflict, rmErr)
		}
		return fmt.Errorf("%w: SQLite migration failed and was rolled back: %v", errSQLiteLegacyConflict, moveErr)
	}
	if err := removeSQLiteJournal(d.conns, clean); err != nil {
		return fmt.Errorf("%w: SQLite migration completed but journal cleanup failed: %v", errSQLiteLegacyConflict, err)
	}
	return nil
}

func (d *Daemon) sqliteMigrationHook(stage string) error {
	if d.sqliteMigrationTestHook != nil {
		return d.sqliteMigrationTestHook(stage)
	}
	return nil
}

func (d *Daemon) syncSQLiteDirs(legacy, scoped string) error {
	for _, dir := range []string{filepath.Dir(legacy), filepath.Dir(scoped)} {
		if err := syncDirectory(dir); err != nil {
			return err
		}
	}
	return nil
}

func (d *Daemon) moveSQLiteJournalFiles(legacy, scoped string, files []sqliteMigrationFile, reverse bool) ([]string, error) {
	ordered := append([]sqliteMigrationFile(nil), files...)
	sort.Slice(ordered, func(i, j int) bool {
		return sqliteSuffixRank(ordered[i].Suffix) < sqliteSuffixRank(ordered[j].Suffix)
	})
	if reverse {
		for i, j := 0, len(ordered)-1; i < j; i, j = i+1, j-1 {
			ordered[i], ordered[j] = ordered[j], ordered[i]
		}
	}
	var moved []string
	for _, f := range ordered {
		from, to := legacy+f.Suffix, scoped+f.Suffix
		if reverse {
			from, to = to, from
		}
		if _, err := os.Lstat(to); err == nil {
			return moved, fmt.Errorf("SQLite destination %s already exists", filepath.Base(to))
		} else if !errors.Is(err, os.ErrNotExist) {
			return moved, err
		}
		if info, err := os.Lstat(from); err != nil || info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
			return moved, fmt.Errorf("SQLite source %s is missing or unsafe", filepath.Base(from))
		}
		if err := os.Rename(from, to); err != nil {
			return moved, err
		}
		moved = append(moved, f.Suffix)
		if err := d.sqliteMigrationHook("after_move:" + f.Suffix); err != nil {
			return moved, err
		}
	}
	return moved, nil
}

func (d *Daemon) rollbackMovedSQLiteFiles(legacy, scoped string, movedSuffixes []string) error {
	for i := len(movedSuffixes) - 1; i >= 0; i-- {
		suffix := movedSuffixes[i]
		from, to := scoped+suffix, legacy+suffix
		if _, err := os.Lstat(to); err == nil {
			return fmt.Errorf("SQLite rollback destination %s already exists", filepath.Base(to))
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if err := os.Rename(from, to); err != nil {
			return err
		}
	}
	if len(movedSuffixes) > 0 {
		return d.syncSQLiteDirs(legacy, scoped)
	}
	return nil
}

func sqliteSuffixRank(suffix string) int {
	for i, s := range sqliteSidecarSuffixes {
		if s == suffix {
			return i
		}
	}
	return len(sqliteSidecarSuffixes)
}

// recoverSQLiteMigration validates a durable intent journal against the complete
// main+journal+WAL+SHM inventory (content hashes and canonical paths), rolls any
// remaining renames forward, and removes the journal only after durable completion.
func (d *Daemon) recoverSQLiteMigration(j *sqliteMigrationJournal, base, legacy, scoped, project string) error {
	if j.Owner != project || canonicalSQLiteKey(j.Database) == "" {
		return fmt.Errorf("%w: SQLite migration journal owner/path mismatch", errSQLiteLegacyConflict)
	}
	if j.Source != legacy || j.Target != scoped {
		return fmt.Errorf("%w: SQLite migration journal paths do not match canonical project storage", errSQLiteLegacyConflict)
	}
	if err := ensureNoSymlinkUnderBase(base, legacy); err != nil {
		return err
	}
	if err := ensureNoSymlinkUnderBase(base, scoped); err != nil {
		return err
	}
	bySuffix := map[string]sqliteMigrationFile{}
	for _, f := range j.Files {
		bySuffix[f.Suffix] = f
	}
	var pendingMoves []sqliteMigrationFile
	for _, suffix := range sqliteSidecarSuffixes {
		srcPath, dstPath := legacy+suffix, scoped+suffix
		srcInfo, srcErr := os.Lstat(srcPath)
		if errors.Is(srcErr, os.ErrNotExist) {
			srcInfo = nil
			srcErr = nil
		}
		if srcErr != nil {
			return fmt.Errorf("%w: inspect legacy migration source: %v", errSQLiteLegacyConflict, srcErr)
		}
		dstInfo, dstErr := os.Lstat(dstPath)
		if errors.Is(dstErr, os.ErrNotExist) {
			dstInfo = nil
			dstErr = nil
		}
		if dstErr != nil {
			return fmt.Errorf("%w: inspect scoped migration target: %v", errSQLiteLegacyConflict, dstErr)
		}
		for _, info := range []os.FileInfo{srcInfo, dstInfo} {
			if info != nil && (info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular()) {
				return fmt.Errorf("%w: SQLite migration file is not a regular file", errSQLiteLegacyConflict)
			}
		}
		expected, tracked := bySuffix[suffix]
		if !tracked {
			if srcInfo != nil || dstInfo != nil {
				return fmt.Errorf("%w: unexpected SQLite sidecar state during recovery", errSQLiteLegacyConflict)
			}
			continue
		}
		if srcInfo != nil && dstInfo != nil {
			return fmt.Errorf("%w: both legacy and scoped SQLite files exist during recovery", errSQLiteLegacyConflict)
		}
		if srcInfo == nil && dstInfo == nil {
			return fmt.Errorf("%w: SQLite migration journal references a missing file", errSQLiteLegacyConflict)
		}
		pathToVerify := dstPath
		infoToVerify := dstInfo
		if srcInfo != nil {
			pathToVerify = srcPath
			infoToVerify = srcInfo
		}
		if infoToVerify.Size() != expected.Size {
			return fmt.Errorf("%w: SQLite migration file size differs from journal", errSQLiteLegacyConflict)
		}
		digest, hErr := sha256File(pathToVerify)
		if hErr != nil || digest != expected.SHA256 {
			return fmt.Errorf("%w: SQLite migration file digest differs from journal", errSQLiteLegacyConflict)
		}
		if srcInfo != nil {
			pendingMoves = append(pendingMoves, expected)
		}
	}
	if err := ensureSQLiteDirectory(base, filepath.Join(sqliteProjectStoreDir, project)); err != nil {
		return err
	}
	targetDirRel := filepath.Join(sqliteProjectStoreDir, project, filepath.Dir(filepath.FromSlash(j.Database)))
	if err := ensureSQLiteDirectory(base, targetDirRel); err != nil {
		return err
	}
	if len(pendingMoves) > 0 {
		if _, err := d.moveSQLiteJournalFiles(legacy, scoped, pendingMoves, false); err != nil {
			return fmt.Errorf("%w: SQLite migration recovery move failed: %v", errSQLiteLegacyConflict, err)
		}
		if err := d.syncSQLiteDirs(legacy, scoped); err != nil {
			return fmt.Errorf("%w: SQLite migration recovery sync failed: %v", errSQLiteLegacyConflict, err)
		}
	}
	if err := removeSQLiteJournal(d.conns, j.Database); err != nil {
		return fmt.Errorf("%w: SQLite migration recovery journal cleanup failed: %v", errSQLiteLegacyConflict, err)
	}
	return nil
}
