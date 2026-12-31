package sandboxd

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const (
	sqliteOwnershipVersion = 1
	sqliteOwnershipAD      = "mawam-sqlite-legacy-ownership-v1"

	legacyOwnershipUnique    = "unique"
	legacyOwnershipAmbiguous = "ambiguous"
	legacyOwnershipAdopted   = "adopted"
)

// legacyOwnershipEntry is immutable pre-upgrade evidence for one legacy flat
// SQLite database path. Connection Save/Delete never edits this record; only an
// explicit offline operator adoption may add or replace it.
type legacyOwnershipEntry struct {
	Owners     []string `json:"owners"`
	State      string   `json:"state"`
	Source     string   `json:"source"`
	RecordedAt string   `json:"recordedAt"`
	AdoptedBy  string   `json:"adoptedBy,omitempty"`
	Reason     string   `json:"reason,omitempty"`
}

type legacyOwnershipInventory struct {
	Version  int                             `json:"version"`
	FrozenAt string                          `json:"frozenAt"`
	Entries  map[string]legacyOwnershipEntry `json:"entries"`
}

func newLegacyOwnershipInventory() *legacyOwnershipInventory {
	return &legacyOwnershipInventory{
		Version:  sqliteOwnershipVersion,
		FrozenAt: journalCreatedAt(),
		Entries:  map[string]legacyOwnershipEntry{},
	}
}

func validLegacyOwnershipEntry(entry legacyOwnershipEntry) bool {
	switch entry.State {
	case legacyOwnershipUnique, legacyOwnershipAdopted:
		if len(entry.Owners) != 1 || !validStoredProjectID(entry.Owners[0]) {
			return false
		}
	case legacyOwnershipAmbiguous:
		if len(entry.Owners) < 2 {
			return false
		}
		seen := map[string]bool{}
		for _, owner := range entry.Owners {
			if !validStoredProjectID(owner) || seen[owner] {
				return false
			}
			seen[owner] = true
		}
	default:
		return false
	}
	if entry.Source == "" || entry.RecordedAt == "" {
		return false
	}
	return true
}

func (c *Connections) readOwnershipLocked() (*legacyOwnershipInventory, error) {
	raw, err := os.ReadFile(c.ownershipPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	gcm, err := c.aead()
	if err != nil {
		return nil, err
	}
	if len(raw) < gcm.NonceSize() {
		return nil, errors.New("the SQLite legacy ownership inventory is damaged")
	}
	plain, err := gcm.Open(nil, raw[:gcm.NonceSize()], raw[gcm.NonceSize():], []byte(sqliteOwnershipAD))
	if err != nil {
		return nil, errors.New("the SQLite legacy ownership inventory could not be authenticated")
	}
	var inv legacyOwnershipInventory
	if err := json.Unmarshal(plain, &inv); err != nil {
		return nil, fmt.Errorf("the SQLite legacy ownership inventory is damaged: %w", err)
	}
	if inv.Version != sqliteOwnershipVersion || inv.FrozenAt == "" || inv.Entries == nil {
		return nil, errors.New("the SQLite legacy ownership inventory has invalid fields")
	}
	for key, entry := range inv.Entries {
		if key == "" || canonicalSQLiteKey(key) != key || !validLegacyOwnershipEntry(entry) {
			return nil, errors.New("the SQLite legacy ownership inventory contains an invalid entry")
		}
	}
	return &inv, nil
}

func (c *Connections) writeOwnershipLocked(inv *legacyOwnershipInventory) error {
	if inv == nil || inv.Version != sqliteOwnershipVersion || inv.Entries == nil {
		return errors.New("refusing to write an invalid SQLite legacy ownership inventory")
	}
	plain, err := json.MarshalIndent(inv, "", "  ")
	if err != nil {
		return err
	}
	gcm, err := c.aead()
	if err != nil {
		return err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return err
	}
	sealed := gcm.Seal(nonce, nonce, plain, []byte(sqliteOwnershipAD))
	tmp := c.ownershipPath + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(sealed); err != nil {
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
	if err := os.Rename(tmp, c.ownershipPath); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return syncDirectory(filepath.Dir(c.ownershipPath))
}

func ownershipEntriesFromConnections(refs map[string][]string, frozenAt string) map[string]legacyOwnershipEntry {
	entries := map[string]legacyOwnershipEntry{}
	for key, rawOwners := range refs {
		seen := map[string]bool{}
		owners := make([]string, 0, len(rawOwners))
		for _, owner := range rawOwners {
			if !validStoredProjectID(owner) || seen[owner] {
				continue
			}
			seen[owner] = true
			owners = append(owners, owner)
		}
		sort.Strings(owners)
		if len(owners) == 0 {
			continue
		}
		state := legacyOwnershipUnique
		if len(owners) > 1 {
			state = legacyOwnershipAmbiguous
		}
		entries[canonicalSQLiteKey(key)] = legacyOwnershipEntry{
			Owners:     owners,
			State:      state,
			Source:     "pre-upgrade-connection-freeze",
			RecordedAt: frozenAt,
		}
	}
	return entries
}

// FreezeLegacyOwnership captures the pre-upgrade encrypted connection ownership
// exactly once, before the server admits any authenticated connection mutation.
// Any existing inventory is authoritative and is never recomputed from mutable
// saved connections. Absent database paths remain unowned and fail closed until
// an explicit offline operator adoption is recorded.
func (c *Connections) FreezeLegacyOwnership() error {
	return withSQLiteMigrationLock(c, func() error {
		c.mu.Lock()
		defer c.mu.Unlock()
		inv, err := c.readOwnershipLocked()
		if err != nil {
			return err
		}
		if inv != nil {
			return nil
		}
		refs, err := c.databaseRefsLocked()
		if err != nil {
			return fmt.Errorf("read pre-upgrade SQLite connections: %w", err)
		}
		now := journalCreatedAt()
		inv = &legacyOwnershipInventory{
			Version:  sqliteOwnershipVersion,
			FrozenAt: now,
			Entries:  ownershipEntriesFromConnections(refs, now),
		}
		return c.writeOwnershipLocked(inv)
	})
}

// AdoptLegacyOwnership is the only mutation path for frozen legacy ownership.
// It is invoked by the offline operator command while the Workspace lifecycle
// lock is held, never by authenticated connection APIs.
func (c *Connections) AdoptLegacyOwnership(project, database string, force bool, adoptedBy, reason string) error {
	if !validStoredProjectID(project) {
		return ErrBadProject
	}
	clean, ok := cleanSQLiteRel(database)
	if !ok {
		return fmt.Errorf("%w: unsafe SQLite database path", errSQLiteLegacyConflict)
	}
	key := canonicalSQLiteKey(clean)
	return withSQLiteMigrationLock(c, func() error {
		c.mu.Lock()
		defer c.mu.Unlock()
		inv, err := c.readOwnershipLocked()
		if err != nil {
			return err
		}
		if inv == nil {
			return fmt.Errorf("%w: SQLite legacy ownership inventory has not been frozen", errSQLiteLegacyConflict)
		}
		if existing, exists := inv.Entries[key]; exists {
			if existing.State != legacyOwnershipAmbiguous && existing.Owners[0] != project && !force {
				return fmt.Errorf("%w: legacy database %q is already owned by project %q; pass --force to replace it explicitly", errSQLiteLegacyConflict, clean, existing.Owners[0])
			}
			if existing.State == legacyOwnershipUnique && existing.Owners[0] == project {
				return nil
			}
		}
		inv.Entries[key] = legacyOwnershipEntry{
			Owners:     []string{project},
			State:      legacyOwnershipAdopted,
			Source:     "offline-operator-adoption",
			RecordedAt: journalCreatedAt(),
			AdoptedBy:  strings.TrimSpace(adoptedBy),
			Reason:     strings.TrimSpace(reason),
		}
		return c.writeOwnershipLocked(inv)
	})
}

// withOwnershipSnapshot takes a consistent snapshot of the frozen immutable
// legacy ownership inventory while holding the connection store mutex. Mutable
// saved connections are deliberately not consulted.
func (c *Connections) withOwnershipSnapshot(fn func(map[string][]string) error) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	inv, err := c.readOwnershipLocked()
	if err != nil {
		return err
	}
	if inv == nil {
		return fmt.Errorf("%w: SQLite legacy ownership inventory has not been frozen by startup", errSQLiteLegacyConflict)
	}
	refs := map[string][]string{}
	for key, entry := range inv.Entries {
		refs[key] = append([]string(nil), entry.Owners...)
	}
	return fn(refs)
}

// AdoptLegacySQLite validates the legacy file set and records explicit offline
// operator ownership. The caller must hold the Workspace lifecycle lock so no
// server or migration process is running.
func AdoptLegacySQLite(stateDir, databaseRoot, project, database string, force bool, adoptedBy, reason string) error {
	if !validStoredProjectID(project) {
		return ErrBadProject
	}
	clean, ok := cleanSQLiteRel(database)
	if !ok {
		return fmt.Errorf("%w: unsafe SQLite database path", errSQLiteLegacyConflict)
	}
	base, err := filepath.Abs(strings.TrimSpace(databaseRoot))
	if err != nil || strings.TrimSpace(databaseRoot) == "" {
		return fmt.Errorf("%w: database root is not configured", errSQLiteLegacyConflict)
	}
	if real, evalErr := filepath.EvalSymlinks(base); evalErr == nil {
		base = real
	}
	legacy := filepath.Join(base, filepath.FromSlash(clean))
	if err := ensureNoSymlinkUnderBase(base, legacy); err != nil {
		return err
	}
	files, err := inspectSQLiteSidecars(legacy, false)
	if err != nil {
		return fmt.Errorf("%w: %v", errSQLiteLegacyConflict, err)
	}
	hasMain := false
	for _, f := range files {
		if f.Suffix == "" {
			hasMain = true
		}
	}
	if !hasMain {
		return fmt.Errorf("%w: legacy SQLite database %q does not exist", errSQLiteLegacyConflict, clean)
	}
	scoped := filepath.Join(base, sqliteProjectStoreDir, project, filepath.FromSlash(clean))
	if err := ensureNoSymlinkUnderBase(base, scoped); err != nil {
		return err
	}
	if scopedFiles, scopedErr := inspectSQLiteSidecars(scoped, false); scopedErr != nil {
		return fmt.Errorf("%w: %v", errSQLiteLegacyConflict, scopedErr)
	} else if len(scopedFiles) > 0 {
		return fmt.Errorf("%w: project-scoped SQLite database already exists for %q", errSQLiteLegacyConflict, clean)
	}
	conns, err := NewConnections(stateDir)
	if err != nil {
		return err
	}
	if err := conns.FreezeLegacyOwnership(); err != nil {
		return err
	}
	return conns.AdoptLegacyOwnership(project, clean, force, adoptedBy, reason)
}
