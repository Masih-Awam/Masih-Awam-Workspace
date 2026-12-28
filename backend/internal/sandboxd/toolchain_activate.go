package sandboxd

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"syscall"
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

// errStateCommitUncertain marks a state metadata rename that happened on disk but whose
// parent-directory fsync failed. Callers must keep the previous healthy backup and must not
// blindly roll back an activation that may already match the renamed state file.
var errStateCommitUncertain = errors.New("state metadata renamed but directory durability could not be confirmed")

// syncDirFunc is injectable so focused failure tests can simulate a supported filesystem
// returning an actual directory fsync I/O error after the state rename.
var syncDirFunc = syncDirDefault

func syncDir(path string) error { return syncDirFunc(path) }

func syncDirDefault(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	if err := f.Sync(); err != nil {
		if isUnsupportedDirSyncError(err) {
			// Directory fsync is not supported on this platform/filesystem; file data is already synced.
			return nil
		}
		return err
	}
	return nil
}

func isUnsupportedDirSyncError(err error) bool {
	if errors.Is(err, syscall.EINVAL) || errors.Is(err, syscall.ENOSYS) ||
		errors.Is(err, syscall.ENOTSUP) || errors.Is(err, syscall.EOPNOTSUPP) ||
		errors.Is(err, os.ErrInvalid) || errors.Is(err, errors.ErrUnsupported) {
		return true
	}
	if runtime.GOOS == "windows" {
		// Windows has no POSIX directory fsync; FlushFileBuffers on a directory handle reports
		// these known unsupported-directory errors. Actual I/O failures (e.g. EIO) are not masked.
		return errors.Is(err, syscall.Errno(1)) || // ERROR_INVALID_FUNCTION
			errors.Is(err, syscall.Errno(5)) || // ERROR_ACCESS_DENIED from directory flush handles
			errors.Is(err, syscall.Errno(6)) // ERROR_INVALID_HANDLE
	}
	return false
}

// syncDurabilityDirs confirms both the state directory and activation directories are durable
// before reconciliation retires retained backups or superseded revisions.
func syncDurabilityDirs(stateDir string, activationDirs ...string) error {
	seen := map[string]bool{}
	dirs := append([]string{stateDir}, activationDirs...)
	for _, dir := range dirs {
		if strings.TrimSpace(dir) == "" {
			continue
		}
		clean := filepath.Clean(dir)
		if seen[clean] {
			continue
		}
		seen[clean] = true
		if err := syncDir(clean); err != nil {
			return fmt.Errorf("sync %s: %w", clean, err)
		}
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
	if err := syncDir(root); err != nil {
		// Rename happened but directory durability is uncertain; leave the healthy backup in place
		// for startup reconciliation instead of consuming it.
		return nil, fmt.Errorf("sync %s toolchain activation directory: %w", stack, err)
	}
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
// was interrupted before state commit, preserves backups when health cannot be established, and
// removes a backup only when the committed active revision's actual files pass per-stack health
// validation (bounded file/version checks, no probe execution).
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
		activeMeta, activeOK := readRevisionMeta(target)
		activeCommitted := activeOK && revisionMatchesState(st, activeMeta) && s.onDiskHealthyInDir(stack, st, target)
		if activeCommitted {
			// Active files/metadata are healthy, but a restart is not a durability barrier:
			// confirm state + activation directory sync before retiring the retained backup.
			if err := syncDurabilityDirs(s.dir, root); err != nil {
				slog.Warn("retaining toolchain backup until directory durability sync succeeds",
					"stack", stack, "backup", backupPath, "err", err)
				continue
			}
			if err := removeAllForce(backupPath); err != nil {
				slog.Warn("failed to retire verified toolchain backup", "stack", stack, "backup", backupPath, "err", err)
				continue
			}
			if err := syncDir(root); err != nil {
				slog.Warn("toolchain backup retired but activation directory sync failed", "stack", stack, "err", err)
			}
			continue
		}

		// Active is missing, metadata-mismatched or fails integrity checks. Only restore a backup
		// whose own revision metadata is verified and whose actual files pass per-stack health.
		backupMeta, backupOK := readRevisionMeta(backupPath)
		candidate, backupHealthy := s.verifiedBackupCandidate(stack, st, backupMeta, backupOK, backupPath)
		if !backupHealthy {
			// Preserve the backup and surface repairable inventory instead of deleting the only copy.
			if st.Verified {
				st.Verified = false
				m[stack] = st
				changed = true
			}
			continue
		}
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
		if err := syncDir(root); err != nil {
			slog.Warn("toolchain backup restored but activation directory sync failed", "stack", stack, "err", err)
		}
		if failedPath != "" {
			_ = removeAllForce(failedPath)
		}
		m[stack] = candidate
		changed = true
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

func revisionMatchesState(st toolchainState, meta stackRevisionMeta) bool {
	return meta.Verified && st.Revision != "" && st.Verified && st.Installed != "" &&
		st.ProbeVersion == st.Installed && meta.Revision == st.Revision &&
		meta.Version == st.Installed && meta.ProbeVersion == st.ProbeVersion
}

func (s *ToolchainStore) verifiedBackupCandidate(stack string, base toolchainState, meta stackRevisionMeta, metaOK bool, backupPath string) (toolchainState, bool) {
	if !metaOK || meta.Revision == "" || !meta.Verified || meta.Version == "" || meta.ProbeVersion != meta.Version {
		return toolchainState{}, false
	}
	candidate := base
	candidate.Installed = meta.Version
	candidate.ProbeVersion = meta.ProbeVersion
	candidate.Verified = meta.Verified
	candidate.Revision = meta.Revision
	candidate.HealthCheckedAt = meta.HealthCheckedAt
	candidate.Profiles = append([]string(nil), meta.Profiles...)
	if !s.onDiskHealthyInDir(stack, candidate, backupPath) {
		return toolchainState{}, false
	}
	return candidate, true
}

// nowRFC3339 is a small helper kept here so installers and tests share one UTC timestamp format.
func nowRFC3339() string { return time.Now().UTC().Format(time.RFC3339) }
