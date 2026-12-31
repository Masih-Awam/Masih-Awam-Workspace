package sandboxd

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
)

func newMigrationTestDaemon(t *testing.T, base string) (*Daemon, *Connections, string) {
	t.Helper()
	state := t.TempDir()
	conns, err := NewConnections(state)
	if err != nil {
		t.Fatal(err)
	}
	d := &Daemon{cfg: Config{ConnectorEnv: []string{"PROJECT_DB_DIR=" + base}}, conns: conns}
	return d, conns, state
}

func saveSQLiteConn(t *testing.T, conns *Connections, project, database string) {
	t.Helper()
	if _, err := conns.Save(project, projectdb.SaveConnection{Request: projectdb.Request{Engine: "sqlite", Database: database}}); err != nil {
		t.Fatal(err)
	}
}

func writeLegacyFileSet(t *testing.T, main string, content map[string]string) map[string]string {
	t.Helper()
	hashes := map[string]string{}
	for suffix, body := range content {
		p := main + suffix
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		hashes[suffix] = body
	}
	return hashes
}

func assertFileSet(t *testing.T, main string, want map[string]string) {
	t.Helper()
	for _, suffix := range sqliteSidecarSuffixes {
		body, ok := want[suffix]
		p := main + suffix
		if !ok {
			if _, err := os.Lstat(p); !os.IsNotExist(err) {
				t.Fatalf("unexpected file %s exists: %v", p, err)
			}
			continue
		}
		got, err := os.ReadFile(p)
		if err != nil || string(got) != body {
			t.Fatalf("file %s content mismatch: got %q want %q err=%v", p, got, body, err)
		}
	}
}

func TestPrepareSQLiteScopePreflightIsReadOnlyAndRequiresAuthoritativeOwner(t *testing.T) {
	base := t.TempDir()
	d, conns, state := newMigrationTestDaemon(t, base)
	legacy := filepath.Join(base, "app.db")
	content := writeLegacyFileSet(t, legacy, map[string]string{"": "legacy-main", "-wal": "legacy-wal", "-shm": "legacy-shm"})
	scopedRoot := filepath.Join(base, sqliteProjectStoreDir, "project-a")

	// Absent ownership: preflight denies and mutates nothing.
	if _, err := d.prepareSQLiteScope("project-a", "app.db", true); !errors.Is(err, errSQLiteLegacyConflict) {
		t.Fatalf("preflight without owner must deny, got %v", err)
	}
	assertFileSet(t, legacy, content)

	// Shared ownership: denied; changed ownership: denied.
	saveSQLiteConn(t, conns, "project-a", "app.db")
	saveSQLiteConn(t, conns, "project-b", "app.db")
	if _, err := d.prepareSQLiteScope("project-a", "app.db", true); !errors.Is(err, errSQLiteLegacyConflict) {
		t.Fatalf("preflight with shared ownership must deny, got %v", err)
	}
	assertFileSet(t, legacy, content)
	if err := conns.Delete("project-b"); err != nil {
		t.Fatal(err)
	}
	if _, err := conns.Save("project-a", projectdb.SaveConnection{Request: projectdb.Request{Engine: "sqlite", Database: "changed.db"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := d.prepareSQLiteScope("project-a", "app.db", true); !errors.Is(err, errSQLiteLegacyConflict) {
		t.Fatalf("preflight after changed ownership must deny, got %v", err)
	}
	assertFileSet(t, legacy, content)

	// Restoring unique ownership permits read-only preflight without moving/claiming.
	saveSQLiteConn(t, conns, "project-a", "app.db")
	decision, err := d.prepareSQLiteScope("project-a", "app.db", true)
	if err != nil || !decision.AllowLegacyRead || decision.ScopedRoot != scopedRoot {
		t.Fatalf("owned preflight decision = %+v err=%v", decision, err)
	}
	assertFileSet(t, legacy, content)
	if _, err := os.Lstat(scopedRoot); !os.IsNotExist(err) {
		t.Fatalf("preflight created project storage directory: %v", err)
	}
	entries, _ := os.ReadDir(conns.migrationsDir)
	if len(entries) != 0 {
		t.Fatalf("preflight created migration journal files: %v", entries)
	}
	// No side effects in app state beyond the pre-existing lock file.
	if _, err := os.Stat(filepath.Join(state, "sqlite-migration.lock")); err != nil {
		t.Fatalf("expected initialized migration lock file: %v", err)
	}
}

func TestExecuteSQLiteMigrationRequiresUniqueOwnerAndPreservesAllFiles(t *testing.T) {
	base := t.TempDir()
	d, conns, _ := newMigrationTestDaemon(t, base)
	legacy := filepath.Join(base, "nested/app.db")
	content := writeLegacyFileSet(t, legacy, map[string]string{
		"": "main-data", "-journal": "rollback-journal", "-wal": "wal-data", "-shm": "shm-data",
	})
	scopedRoot := filepath.Join(base, sqliteProjectStoreDir, "project-a")
	scoped := filepath.Join(scopedRoot, "nested/app.db")

	if _, err := d.prepareSQLiteScope("project-a", "nested/app.db", false); !errors.Is(err, errSQLiteLegacyConflict) {
		t.Fatalf("unowned legacy migration must deny, got %v", err)
	}
	assertFileSet(t, legacy, content)
	if _, err := os.Lstat(filepath.Join(base, sqliteProjectStoreDir)); !os.IsNotExist(err) {
		t.Fatalf("denied migration created project store directory: %v", err)
	}
	saveSQLiteConn(t, conns, "project-b", "nested/app.db")
	if _, err := d.prepareSQLiteScope("project-a", "nested/app.db", false); !errors.Is(err, errSQLiteLegacyConflict) {
		t.Fatalf("other-owner legacy migration must deny, got %v", err)
	}
	assertFileSet(t, legacy, content)
	if _, err := os.Lstat(filepath.Join(base, sqliteProjectStoreDir)); !os.IsNotExist(err) {
		t.Fatalf("other-owner denial created project store directory: %v", err)
	}
	if err := conns.Delete("project-b"); err != nil {
		t.Fatal(err)
	}
	saveSQLiteConn(t, conns, "project-a", "nested/app.db")
	saveSQLiteConn(t, conns, "project-c", "nested/app.db")
	if _, err := d.prepareSQLiteScope("project-a", "nested/app.db", false); !errors.Is(err, errSQLiteLegacyConflict) {
		t.Fatalf("shared-owner legacy migration must deny, got %v", err)
	}
	assertFileSet(t, legacy, content)
	if _, err := os.Lstat(filepath.Join(base, sqliteProjectStoreDir)); !os.IsNotExist(err) {
		t.Fatalf("shared-owner denial created project store directory: %v", err)
	}
	if err := conns.Delete("project-c"); err != nil {
		t.Fatal(err)
	}

	decision, err := d.prepareSQLiteScope("project-a", "nested/app.db", false)
	if err != nil || decision.ScopedRoot != scopedRoot || decision.AllowLegacyRead {
		t.Fatalf("owned migration decision = %+v err=%v", decision, err)
	}
	assertFileSet(t, scoped, content)
	for _, suffix := range sqliteSidecarSuffixes {
		if _, err := os.Lstat(legacy + suffix); !os.IsNotExist(err) {
			t.Fatalf("legacy file %s still exists after migration", legacy+suffix)
		}
	}
	entries, _ := os.ReadDir(conns.migrationsDir)
	if len(entries) != 0 {
		t.Fatalf("completed migration left journal behind: %v", entries)
	}
	// Idempotent retry sees scoped DB and does not recreate or move anything.
	if _, err := d.prepareSQLiteScope("project-a", "nested/app.db", false); err != nil {
		t.Fatalf("idempotent second execution failed: %v", err)
	}
	assertFileSet(t, scoped, content)
	// Preflight now targets the migrated scoped file and never sets legacy read.
	if d2, err := d.prepareSQLiteScope("project-a", "nested/app.db", true); err != nil || d2.AllowLegacyRead {
		t.Fatalf("post-migration preflight = %+v err=%v", d2, err)
	}
}

func TestExecuteSQLiteMigrationRollsBackOnInjectedFailure(t *testing.T) {
	for _, failStage := range []string{"after_journal", "after_move:", "after_move:-wal", "before_journal_remove"} {
		t.Run(failStage, func(t *testing.T) {
			base := t.TempDir()
			d, conns, _ := newMigrationTestDaemon(t, base)
			legacy := filepath.Join(base, "app.db")
			content := writeLegacyFileSet(t, legacy, map[string]string{
				"": "main-data", "-journal": "rollback-journal", "-wal": "wal-data", "-shm": "shm-data",
			})
			saveSQLiteConn(t, conns, "project-a", "app.db")
			d.sqliteMigrationTestHook = func(stage string) error {
				if stage == failStage {
					return errors.New("injected migration failure")
				}
				return nil
			}
			if _, err := d.prepareSQLiteScope("project-a", "app.db", false); !errors.Is(err, errSQLiteLegacyConflict) {
				t.Fatalf("expected conflict error after failure, got %v", err)
			}
			assertFileSet(t, legacy, content)
			scoped := filepath.Join(base, sqliteProjectStoreDir, "project-a", "app.db")
			for _, suffix := range sqliteSidecarSuffixes {
				if _, err := os.Lstat(scoped + suffix); !os.IsNotExist(err) {
					t.Fatalf("failed migration left partial scoped file %s", scoped+suffix)
				}
			}
			entries, _ := os.ReadDir(conns.migrationsDir)
			if len(entries) != 0 {
				t.Fatalf("failed migration left journal behind: %v", entries)
			}
		})
	}
}

func TestSQLiteMigrationCrashRecoveryScenarios(t *testing.T) {
	type scenario struct {
		name      string
		afterMain bool
		moveAll   bool
		corrupt   string
		wantErr   bool
	}
	for _, sc := range []scenario{
		{name: "journal_before_any_move"},
		{name: "crash_after_main_move", afterMain: true},
		{name: "crash_after_all_moves_before_journal_remove", moveAll: true},
		{name: "tampered_source_digest_fails_closed", afterMain: true, corrupt: "-wal", wantErr: true},
		{name: "missing_sidecar_fails_closed", afterMain: true, corrupt: "remove:-wal", wantErr: true},
	} {
		t.Run(sc.name, func(t *testing.T) {
			base := t.TempDir()
			d, conns, _ := newMigrationTestDaemon(t, base)
			legacy := filepath.Join(base, "app.db")
			content := writeLegacyFileSet(t, legacy, map[string]string{
				"": "main-data", "-journal": "rollback-journal", "-wal": "wal-data", "-shm": "shm-data",
			})
			saveSQLiteConn(t, conns, "project-a", "app.db")
			scoped := filepath.Join(base, sqliteProjectStoreDir, "project-a", "app.db")
			if err := os.MkdirAll(filepath.Dir(scoped), 0o750); err != nil {
				t.Fatal(err)
			}
			hashed, err := inspectSQLiteSidecars(legacy, true)
			if err != nil {
				t.Fatal(err)
			}
			files := make([]sqliteMigrationFile, len(hashed))
			for i, f := range hashed {
				files[i] = sqliteMigrationFile{Suffix: f.Suffix, Size: f.Size, SHA256: f.SHA256}
			}
			journal := sqliteMigrationJournal{
				Version: 1, Owner: "project-a", Database: "app.db", Source: legacy, Target: scoped,
				Files: files, CreatedAt: journalCreatedAt(),
			}
			if err := writeSQLiteJournal(conns, journal); err != nil {
				t.Fatal(err)
			}
			if sc.afterMain || sc.moveAll {
				if err := os.Rename(legacy, scoped); err != nil {
					t.Fatal(err)
				}
			}
			if sc.moveAll {
				for _, suffix := range []string{"-journal", "-wal", "-shm"} {
					if err := os.Rename(legacy+suffix, scoped+suffix); err != nil {
						t.Fatal(err)
					}
				}
			}
			if sc.corrupt == "remove:-wal" {
				if err := os.Remove(legacy + "-wal"); err != nil {
					t.Fatal(err)
				}
			} else if sc.corrupt != "" {
				if err := os.WriteFile(legacy+sc.corrupt, []byte("TAMPERED"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			_, err = d.prepareSQLiteScope("project-a", "app.db", false)
			if sc.wantErr {
				if !errors.Is(err, errSQLiteLegacyConflict) {
					t.Fatalf("expected recovery conflict, got %v", err)
				}
				if _, statErr := os.Stat(journalPathFor(conns, "app.db")); statErr != nil {
					t.Fatalf("failed recovery must retain journal: %v", statErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("recovery failed: %v", err)
			}
			assertFileSet(t, scoped, content)
			for _, suffix := range sqliteSidecarSuffixes {
				if _, err := os.Lstat(legacy + suffix); !os.IsNotExist(err) {
					t.Fatalf("legacy file %s still present after recovery", legacy+suffix)
				}
			}
			if _, err := os.Stat(journalPathFor(conns, "app.db")); !os.IsNotExist(err) {
				t.Fatalf("journal not removed after recovery: %v", err)
			}
		})
	}
}

func TestSQLiteMigrationRecoveryRequiresOwnershipAndRejectsConflictState(t *testing.T) {
	base := t.TempDir()
	d, conns, _ := newMigrationTestDaemon(t, base)
	legacy := filepath.Join(base, "app.db")
	content := writeLegacyFileSet(t, legacy, map[string]string{"": "main-data"})
	saveSQLiteConn(t, conns, "project-a", "app.db")
	scoped := filepath.Join(base, sqliteProjectStoreDir, "project-a", "app.db")
	if err := os.MkdirAll(filepath.Dir(scoped), 0o750); err != nil {
		t.Fatal(err)
	}
	hashed, _ := inspectSQLiteSidecars(legacy, true)
	journal := sqliteMigrationJournal{
		Version: 1, Owner: "project-a", Database: "app.db", Source: legacy, Target: scoped,
		Files: []sqliteMigrationFile{{Suffix: "", Size: hashed[0].Size, SHA256: hashed[0].SHA256}}, CreatedAt: journalCreatedAt(),
	}
	if err := writeSQLiteJournal(conns, journal); err != nil {
		t.Fatal(err)
	}
	// Ownership removed/changed after crash: recovery must deny without moving.
	if err := conns.Delete("project-a"); err != nil {
		t.Fatal(err)
	}
	if _, err := d.prepareSQLiteScope("project-a", "app.db", false); !errors.Is(err, errSQLiteLegacyConflict) {
		t.Fatalf("recovery without ownership must deny, got %v", err)
	}
	assertFileSet(t, legacy, content)
	if _, err := os.Stat(journalPathFor(conns, "app.db")); err != nil {
		t.Fatalf("denied recovery removed journal: %v", err)
	}
	// Both source and scoped exist: fail closed, preserve both, keep journal.
	saveSQLiteConn(t, conns, "project-a", "app.db")
	if err := os.WriteFile(scoped, []byte("conflicting-scoped"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := d.prepareSQLiteScope("project-a", "app.db", false); !errors.Is(err, errSQLiteLegacyConflict) {
		t.Fatalf("both-files recovery must deny, got %v", err)
	}
	assertFileSet(t, legacy, content)
	if got, _ := os.ReadFile(scoped); string(got) != "conflicting-scoped" {
		t.Fatal("conflict recovery overwrote scoped file")
	}
}

func TestPrepareSQLiteScopeConcurrentSerializationAndPathIdentity(t *testing.T) {
	realBase := t.TempDir()
	linkBase := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(realBase, linkBase); err != nil {
		t.Skip("symlinks unavailable:", err)
	}
	d, conns, _ := newMigrationTestDaemon(t, linkBase)
	legacy := filepath.Join(realBase, "nested", "app.db")
	content := writeLegacyFileSet(t, legacy, map[string]string{"": "main", "-wal": "wal", "-shm": "shm"})
	saveSQLiteConn(t, conns, "project-a", "./nested/../nested/app.db")

	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := d.prepareSQLiteScope("project-a", "nested/app.db", false)
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent migration failed: %v", err)
		}
	}
	scoped := filepath.Join(realBase, sqliteProjectStoreDir, "project-a", "nested", "app.db")
	assertFileSet(t, scoped, content)
	entries, _ := os.ReadDir(conns.migrationsDir)
	if len(entries) != 0 {
		t.Fatalf("concurrent migration left journals: %v", entries)
	}

	// Internal store path and traversal aliases are rejected/not migrated.
	if _, ok := cleanSQLiteRel(".mawam-projects/project-b/app.db"); ok {
		t.Fatal("internal project store path accepted as relative database")
	}
	if _, ok := cleanSQLiteRel("../escape/app.db"); ok {
		t.Fatal("parent traversal accepted as relative database")
	}

	// Symlinked project storage/container must fail closed without moving data.
	base2 := t.TempDir()
	d2, conns2, _ := newMigrationTestDaemon(t, base2)
	legacy2 := filepath.Join(base2, "other.db")
	content2 := writeLegacyFileSet(t, legacy2, map[string]string{"": "data"})
	saveSQLiteConn(t, conns2, "project-a", "other.db")
	if err := os.MkdirAll(filepath.Join(base2, sqliteProjectStoreDir), 0o750); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(base2, sqliteProjectStoreDir, "project-a")); err != nil {
		t.Skip("symlinks unavailable:", err)
	}
	if _, err := d2.prepareSQLiteScope("project-a", "other.db", false); !errors.Is(err, errSQLiteLegacyConflict) {
		t.Fatalf("symlinked project storage must deny, got %v", err)
	}
	assertFileSet(t, legacy2, content2)
	entries2, _ := os.ReadDir(outside)
	if len(entries2) != 0 {
		t.Fatalf("denied symlink migration wrote into outside directory: %v", entries2)
	}
}

func TestSQLiteProjectIDContractAlignedAcrossLayers(t *testing.T) {
	base := t.TempDir()
	d, conns, _ := newMigrationTestDaemon(t, base)
	// Underscore-leading/probe-only internal IDs are not stored project IDs.
	for _, bad := range []string{"_project", "-bad", "bad!id", "a/b"} {
		if _, err := conns.Save(bad, projectdb.SaveConnection{Request: projectdb.Request{Engine: "sqlite", Database: "app.db"}}); !errors.Is(err, ErrBadProject) {
			t.Fatalf("Connections accepted invalid project id %q: %v", bad, err)
		}
		if _, err := d.prepareSQLiteScope(bad, "app.db", true); !errors.Is(err, errSQLiteLegacyConflict) {
			t.Fatalf("migration accepted invalid project id %q: %v", bad, err)
		}
	}
	if validSQLiteScopeProject("_project") {
		t.Fatal("scope validation accepted underscore project id")
	}
	if !validSQLiteScopeProject(projectdb.ProbeProject) {
		t.Fatal("probe scope must remain valid only for internal probe path")
	}
	if !validSQLiteScopeProject("valid-project_1") {
		t.Fatal("valid domain project id rejected")
	}
	// Probe scope never reads or migrates legacy data even when one exists.
	legacy := filepath.Join(base, "app.db")
	content := writeLegacyFileSet(t, legacy, map[string]string{"": "legacy"})
	decision, err := d.prepareSQLiteScope(projectdb.ProbeProject, "app.db", true)
	if err != nil || decision.AllowLegacyRead {
		t.Fatalf("probe scope decision = %+v err=%v", decision, err)
	}
	assertFileSet(t, legacy, content)
}
