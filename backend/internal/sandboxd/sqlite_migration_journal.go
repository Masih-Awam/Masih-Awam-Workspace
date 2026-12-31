package sandboxd

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

var sqliteSidecarSuffixes = []string{"", "-journal", "-wal", "-shm"}

type sqliteMigrationFile struct {
	Suffix string `json:"suffix"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

type sqliteMigrationJournal struct {
	Version   int                   `json:"version"`
	Owner     string                `json:"owner"`
	Database  string                `json:"database"`
	Source    string                `json:"source"`
	Target    string                `json:"target"`
	Files     []sqliteMigrationFile `json:"files"`
	CreatedAt string                `json:"createdAt"`
}

type sqliteFileMeta struct {
	Suffix string
	Size   int64
	SHA256 string
}

func canonicalSQLiteKey(rel string) string {
	rel = path.Clean(strings.ReplaceAll(strings.TrimSpace(rel), `\`, "/"))
	if runtime.GOOS == "windows" {
		rel = strings.ToLower(rel)
	}
	return rel
}

func journalPathFor(conns *Connections, rel string) string {
	sum := sha256.Sum256([]byte(canonicalSQLiteKey(rel)))
	return filepath.Join(conns.migrationsDir, hex.EncodeToString(sum[:])+".json")
}

func loadSQLiteJournal(conns *Connections, rel string) (*sqliteMigrationJournal, error) {
	p := journalPathFor(conns, rel)
	raw, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var j sqliteMigrationJournal
	if err := json.Unmarshal(raw, &j); err != nil {
		return nil, fmt.Errorf("SQLite migration journal is damaged: %w", err)
	}
	if j.Version != 1 || !validStoredProjectID(j.Owner) || j.Database == "" || j.Source == "" || j.Target == "" || len(j.Files) == 0 {
		return nil, errors.New("SQLite migration journal has invalid fields")
	}
	seen := map[string]bool{}
	hasMain := false
	for _, f := range j.Files {
		if !isSQLiteSuffix(f.Suffix) || seen[f.Suffix] || f.Size < 0 || len(f.SHA256) != 64 {
			return nil, errors.New("SQLite migration journal has invalid file inventory")
		}
		seen[f.Suffix] = true
		if f.Suffix == "" {
			hasMain = true
		}
	}
	if !hasMain {
		return nil, errors.New("SQLite migration journal is missing the main database file")
	}
	return &j, nil
}

func writeSQLiteJournal(conns *Connections, j sqliteMigrationJournal) error {
	if len(j.Files) == 0 {
		return errors.New("SQLite migration journal must record at least the main database file")
	}
	raw, err := json.MarshalIndent(j, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	if err := os.MkdirAll(conns.migrationsDir, 0o700); err != nil {
		return err
	}
	p := journalPathFor(conns, j.Database)
	tmp := p + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(raw); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, p); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return syncDirectory(conns.migrationsDir)
}

func removeSQLiteJournal(conns *Connections, rel string) error {
	p := journalPathFor(conns, rel)
	if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return syncDirectory(conns.migrationsDir)
}

func isSQLiteSuffix(s string) bool {
	for _, suffix := range sqliteSidecarSuffixes {
		if s == suffix {
			return true
		}
	}
	return false
}

func sha256File(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// inspectSQLiteSidecars validates the complete main + rollback journal + WAL/SHM
// inventory without mutating it. Symlinks, non-regular files, and orphan sidecars
// fail closed.
func inspectSQLiteSidecars(mainPath string, withHashes bool) ([]sqliteFileMeta, error) {
	var out []sqliteFileMeta
	hasMain := false
	for _, suffix := range sqliteSidecarSuffixes {
		p := mainPath + suffix
		info, err := os.Lstat(p)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("cannot inspect SQLite file %s: %w", filepath.Base(p), err)
		}
		if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
			return nil, fmt.Errorf("SQLite file %s is not a regular file inside project storage", filepath.Base(p))
		}
		meta := sqliteFileMeta{Suffix: suffix, Size: info.Size()}
		if withHashes {
			digest, hErr := sha256File(p)
			if hErr != nil {
				return nil, fmt.Errorf("cannot hash SQLite file %s: %w", filepath.Base(p), hErr)
			}
			meta.SHA256 = digest
		}
		out = append(out, meta)
		if suffix == "" {
			hasMain = true
		}
	}
	if len(out) > 0 && !hasMain {
		return nil, errors.New("SQLite journal/sidecar files exist without their main database file")
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Suffix < out[j].Suffix })
	return out, nil
}

func syncDirectory(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	syncErr := d.Sync()
	closeErr := d.Close()
	if syncErr != nil {
		return syncErr
	}
	return closeErr
}

func journalFilesEqual(a []sqliteMigrationFile, b []sqliteFileMeta) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Suffix != b[i].Suffix || a[i].Size != b[i].Size || a[i].SHA256 != b[i].SHA256 {
			return false
		}
	}
	return true
}

func journalCreatedAt() string { return time.Now().UTC().Format(time.RFC3339Nano) }
