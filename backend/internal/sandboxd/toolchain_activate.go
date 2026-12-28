package sandboxd

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type stackRevisionMeta struct {
	Version         string   `json:"version"`
	Profiles        []string `json:"profiles,omitempty"`
	Revision        string   `json:"revision"`
	Verified        bool     `json:"verified,omitempty"`
	ProbeVersion    string   `json:"probeVersion,omitempty"`
	HealthCheckedAt string   `json:"healthCheckedAt,omitempty"`
}

func syncDir(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	if err := f.Sync(); err != nil {
		// Directory fsync is not supported on some platforms/filesystems; file data is already synced.
		return nil
	}
	return nil
}

func writeRevisionMetaAtomic(dir, version string, profiles []string, revision string, verified bool, probeVersion, checkedAt string) error {
	if revision == "" {
		revision = "rev-" + randHex(6)
	}
	raw, err := json.MarshalIndent(stackRevisionMeta{
		Version: version, Profiles: profiles, Revision: revision,
		Verified: verified, ProbeVersion: probeVersion, HealthCheckedAt: checkedAt,
	}, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp := filepath.Join(dir, ".revision.json.tmp-"+randHex(4))
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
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
	if err := os.Rename(tmp, filepath.Join(dir, ".revision.json")); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := syncDir(dir); err != nil {
		return err
	}
	return nil
}

func writeRevisionMeta(dir, version string, profiles []string, revision string, verified bool, probeVersion, checkedAt string) error {
	return writeRevisionMetaAtomic(dir, version, profiles, revision, verified, probeVersion, checkedAt)
}

func (s *ToolchainStore) writeRevisionMeta(dir, version string, profiles []string, revision string, verified bool, probeVersion, checkedAt string) error {
	if s.writeRevisionMetaFunc != nil {
		return s.writeRevisionMetaFunc(dir, version, profiles, revision, verified, probeVersion, checkedAt)
	}
	return writeRevisionMetaAtomic(dir, version, profiles, revision, verified, probeVersion, checkedAt)
}

func readRevisionMeta(dir string) (stackRevisionMeta, bool) {
	var meta stackRevisionMeta
	raw, err := os.ReadFile(filepath.Join(dir, ".revision.json"))
	if err != nil || json.Unmarshal(raw, &meta) != nil || meta.Version == "" {
		return meta, false
	}
	return meta, true
}

func (s *ToolchainStore) renamePath(oldpath, newpath string) error {
	if s.renameFunc != nil {
		return s.renameFunc(oldpath, newpath)
	}
	return os.Rename(oldpath, newpath)
}

type stackActivation struct {
	store       *ToolchainStore
	stack       string
	root        string
	target      string
	backup      string
	failed      string
	hadExisting bool
}

// activateStackDir atomically swaps a staged directory into toolchains/<stack>, preserving the
// previous healthy directory in .backup-<stack>-<id> until the caller durably commits state metadata.
func (s *ToolchainStore) activateStackDir(stack, stagingDir, _ string) (*stackActivation, error) {
	root := filepath.Join(s.dir, "toolchains")
	target := s.stackDir(stack)
	backup := filepath.Join(root, ".backup-"+stack+"-"+randHex(6))
	act := &stackActivation{store: s, stack: stack, root: root, target: target, backup: backup}
	if _, err := os.Lstat(target); err == nil {
		if err := s.renamePath(target, backup); err != nil {
			return nil, fmt.Errorf("backup existing %s toolchain: %w", stack, err)
		}
		act.hadExisting = true
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if err := s.renamePath(stagingDir, target); err != nil {
		if act.hadExisting {
			restoreErr := s.renamePath(backup, target)
			if restoreErr != nil {
				return nil, fmt.Errorf("activate %s toolchain failed (%v) and backup restoration failed: %w", stack, err, restoreErr)
			}
		}
		return nil, fmt.Errorf("activate %s toolchain: %w", stack, err)
	}
	_ = syncDir(root)
	return act, nil
}

// Restore returns to the previous healthy revision. The backup directory is never removed until
// a restoration rename succeeds (or is moved into place). On any error the backup is preserved.
func (a *stackActivation) Restore() error {
	if a == nil {
		return nil
	}
	if a.hadExisting && a.backup == "" {
		return errors.New("previous backup path is missing")
	}
	if a.failed == "" {
		if _, err := os.Lstat(a.target); err == nil {
			failed := filepath.Join(a.root, ".failed-"+a.stack+"-"+randHex(6))
			if err := a.store.renamePath(a.target, failed); err != nil {
				return fmt.Errorf("preserve uncommitted target before restore: %w", err)
			}
			a.failed = failed
			_ = syncDir(a.root)
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	if !a.hadExisting {
		// Fresh activation: no healthy backup exists. Removing the active target completes the rollback.
		if a.failed != "" {
			_ = removeAllForce(a.failed)
			a.failed = ""
		}
		_ = syncDir(a.root)
		return nil
	}
	if err := a.store.renamePath(a.backup, a.target); err != nil {
		// Keep the backup intact and attempt to leave a discoverable state for restart reconciliation.
		if a.failed != "" {
			_ = a.store.renamePath(a.failed, a.target)
		}
		return fmt.Errorf("restore previous healthy %s toolchain from backup: %w", a.stack, err)
	}
	a.backup = ""
	_ = syncDir(a.root)
	_ = removeAllForce(a.failed)
	a.failed = ""
	return nil
}

// Finalize removes the preserved backup only after durable state commit has succeeded.
func (a *stackActivation) Finalize() error {
	if a == nil || !a.hadExisting || a.backup == "" {
		return nil
	}
	if err := removeAllForce(a.backup); err != nil {
		// Backup retention is safe; reconciliation will remove it after re-verifying committed state.
		return fmt.Errorf("remove superseded backup: %w", err)
	}
	a.backup = ""
	_ = syncDir(a.root)
	return nil
}

func (s *ToolchainStore) restoreNodeActiveLink(previousRevID string) error {
	activeLink := s.stackDir("nodejs")
	if previousRevID == "" {
		if err := os.Remove(activeLink); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("remove uncommitted Node.js active link: %w", err)
		}
		_ = syncDir(filepath.Dir(activeLink))
		return nil
	}
	if !hasAllNodeCoreBinaries(filepath.Join(s.nodeRevisionsDir(), previousRevID)) {
		return fmt.Errorf("previous Node.js revision %s is no longer healthy", previousRevID)
	}
	tmp := filepath.Join(filepath.Dir(activeLink), ".tmp-link-nodejs-"+randHex(6))
	relTarget := filepath.Join("nodejs-revisions", previousRevID)
	if err := os.Symlink(relTarget, tmp); err != nil {
		return err
	}
	renameFn := s.renameFunc
	if renameFn == nil {
		renameFn = os.Rename
	}
	if err := renameFn(tmp, activeLink); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return syncDir(filepath.Dir(activeLink))
}

// reconcileStackBackups deterministically restores the last committed healthy backup when a swap
// was interrupted before state commit, preserves backups on failed restoration, and removes a
// backup only when the active revision has verified metadata matching committed state.
func (s *ToolchainStore) reconcileStackBackups(m map[string]toolchainState) bool {
	root := filepath.Join(s.dir, "toolchains")
	changed := false
	entries, err := os.ReadDir(root)
	if err != nil {
		return false
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".backup-") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	for _, name := range names {
		rest := strings.TrimPrefix(name, ".backup-")
		stack := rest
		if idx := strings.LastIndex(rest, "-"); idx > 0 {
			stack = rest[:idx]
		}
		if !isLSPStack(stack) && stack != "video" {
			continue
		}
		backupPath := filepath.Join(root, name)
		target := s.stackDir(stack)
		st := m[stack]
		stateRev := st.Revision
		activeMeta, activeOK := readRevisionMeta(target)
		committed := stateRev != "" && activeOK && activeMeta.Revision == stateRev && activeMeta.Verified &&
			st.Verified && st.Installed == activeMeta.Version && st.ProbeVersion == activeMeta.ProbeVersion
		if committed {
			// Active revision is committed and verified: backup is no longer required.
			_ = removeAllForce(backupPath)
			_ = syncDir(root)
			continue
		}
		// State not committed or active incomplete: restore the last healthy backup without deleting it.
		var failedPath string
		if _, statErr := os.Lstat(target); statErr == nil {
			failedPath = filepath.Join(root, ".failed-"+stack+"-"+randHex(6))
			if renameErr := s.renamePath(target, failedPath); renameErr != nil {
				continue
			}
		} else if !errors.Is(statErr, os.ErrNotExist) {
			continue
		}
		if renameErr := s.renamePath(backupPath, target); renameErr != nil {
			// Backup remains intact at backupPath; restore the previous target if possible.
			if failedPath != "" {
				_ = s.renamePath(failedPath, target)
			}
			continue
		}
		_ = syncDir(root)
		if failedPath != "" {
			_ = removeAllForce(failedPath)
		}
		if meta, ok := readRevisionMeta(target); ok {
			st := m[stack]
			st.Installed = meta.Version
			st.ProbeVersion = meta.ProbeVersion
			st.Verified = meta.Verified
			st.HealthCheckedAt = meta.HealthCheckedAt
			st.Revision = meta.Revision
			st.Profiles = meta.Profiles
			m[stack] = st
			changed = true
		}
	}
	// Stale .failed-* directories are always uncommitted attempts; never treat them as a
	// healthy revision, and clean them once backup reconciliation has preserved/restored health.
	if entries, err := os.ReadDir(root); err == nil {
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), ".failed-") {
				_ = removeAllForce(filepath.Join(root, e.Name()))
			}
		}
	}
	return changed
}

// nowRFC3339 is a small helper kept here so installers and tests share one UTC timestamp format.
func nowRFC3339() string { return time.Now().UTC().Format(time.RFC3339) }
