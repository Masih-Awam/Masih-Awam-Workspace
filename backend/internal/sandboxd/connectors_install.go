package sandboxd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/connector/protocol"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/dependency"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
)

// probeProtocolRoundtrip verifies the connector speaks the bounded JSON stdin/stdout protocol
// beyond --info without contacting any external database server or touching user data.
func (s *Store) probeProtocolRoundtrip(ctx context.Context, path string, args []string, engine string) error {
	probeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	in, _ := json.Marshal(protocol.Request{Op: "test", Test: &projectdb.Request{Engine: engine, Database: ""}})
	cmd := exec.CommandContext(probeCtx, path, args...)
	cmd.Env = s.ConnectorEnv
	contain(cmd)
	cmd.Stdin = bytes.NewReader(in)
	stdout := &boundedWriter{limit: maxConnectorProbeBytes}
	stderr := &boundedWriter{limit: maxConnectorProbeBytes}
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("connector protocol probe failed: %w (%s)", err, dependency.SanitizeText(stderr.buf.String()))
	}
	var resp protocol.Response
	if err := json.Unmarshal(stdout.buf.Bytes(), &resp); err != nil {
		return fmt.Errorf("connector protocol probe returned invalid JSON: %w", err)
	}
	if resp.Test == nil && resp.Data == nil {
		return errors.New("connector protocol probe returned no response payload")
	}
	return nil
}

// InstallAction executes install/update/repair with real stages, bounded probes and rollback protection.
func (s *Store) InstallAction(ctx context.Context, engine string, action dependency.Action) (Item, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.bundled[engine]
	if !ok {
		return Item{}, ErrUnknownEngine
	}
	dependency.ReportPhase(ctx, dependency.PhasePreflight)
	m, damaged, err := s.loadRaw()
	if err != nil {
		return Item{}, err
	}
	if damaged {
		// Preserve the damaged file for inspection under a bounded name, then rebuild state for repaired items.
		_ = os.Rename(s.statePath(), s.statePath()+".corrupt-"+randHex(4))
		m = map[string]state{}
		dependency.ReportEvent(ctx, "warn", "Connector state file was damaged; rebuilding verified metadata.")
	}
	action = dependency.Action(strings.ToLower(strings.TrimSpace(string(action))))
	if action == "" {
		action = dependency.ActionInstall
	}
	if action != dependency.ActionInstall && action != dependency.ActionUpdate && action != dependency.ActionRepair {
		return Item{}, dependency.New(dependency.CodeUnsupportedAction, dependency.PhasePreflight, "Unsupported connector action.", "Use install, update or repair.", false, nil)
	}
	if action == dependency.ActionUpdate && !s.item(engine, b, m[engine]).Update && !damaged && m[engine].Installed != "" {
		return Item{}, dependency.New(dependency.CodeUnsupportedAction, dependency.PhasePreflight, "No connector update is available.", "The installed connector is already current; use Repair to re-verify it.", false, nil)
	}
	currentItem := s.item(engine, b, m[engine])
	if action == dependency.ActionInstall && !damaged && currentItem.Healthy && !currentItem.Update && currentItem.Installed != "" {
		return currentItem, nil
	}
	dependency.ReportPhase(ctx, dependency.PhaseResolve)
	dependency.ReportEvent(ctx, "info", fmt.Sprintf("Target connector %s driver %s %s from %s source", engine, b.Driver, b.Version, map[bool]string{true: "builtin", false: "bundled"}[len(b.Args) > 0]))
	if len(b.Args) > 0 {
		dependency.ReportPhase(ctx, dependency.PhaseSource)
		dependency.ReportEvent(ctx, "info", "Bundled connector is compiled into the packaged CLI; no download or extraction stage runs.")
		if err := s.installBuiltinVerified(ctx, engine, b, m); err != nil {
			return Item{}, err
		}
	} else {
		dependency.ReportPhase(ctx, dependency.PhaseSource)
		dependency.ReportEvent(ctx, "info", "Using verified external connector bundle under the configured SANDBOX_BUNDLE_DIR.")
		if err := s.installExternalBundle(ctx, engine, b, m); err != nil {
			return Item{}, err
		}
	}
	// save() already committed inside helpers; reload to reflect exact persisted state.
	fresh, ferr := s.load()
	if ferr != nil {
		return Item{}, ferr
	}
	item := s.item(engine, b, fresh[engine])
	dependency.ReportPhase(ctx, dependency.PhaseComplete)
	return item, nil
}

func (s *Store) installBuiltinVerified(ctx context.Context, engine string, b Bundled, m map[string]state) error {
	if len(b.Args) != 2 || b.Args[0] != "_connector" || b.Args[1] != engine {
		return dependency.New(dependency.CodeHealthCheckFailed, dependency.PhasePreflight, "Builtin connector arguments are not fixed to the reviewed internal protocol.", "Update the Workspace from a reviewed release.", false, nil)
	}
	if err := checkRegularExecutable(b.Path); err != nil {
		return dependency.New(dependency.CodeHealthCheckFailed, dependency.PhaseHealth, "Packaged connector executable is missing or not executable.", "Reinstall the Workspace from a reviewed release.", false, err)
	}
	dependency.ReportPhase(ctx, dependency.PhaseChecksum)
	sum, err := fileSHA256(b.Path)
	if err != nil || sum != b.SHA256 {
		return dependency.New(dependency.CodeChecksumMismatch, dependency.PhaseChecksum, "Packaged executable hash changed after startup verification.", "Restart the Workspace from the reviewed packaged binary.", false, err)
	}
	dependency.ReportEvent(ctx, "info", "Verified packaged binary SHA-256 "+sum)
	dependency.ReportPhase(ctx, dependency.PhaseHealth)
	probed, err := askArgs(ctx, b.Path, b.Args...)
	if err != nil {
		return dependency.New(dependency.CodeHealthCheckFailed, dependency.PhaseHealth, "Builtin connector --info health probe failed.", "Restart the Workspace or Repair the connector.", true, err)
	}
	if probed.Engine != engine || probed.Driver != b.Driver || probed.Version != b.Version || probed.Name != b.Name {
		return dependency.New(dependency.CodeHealthCheckFailed, dependency.PhaseHealth, "Builtin connector identity does not match the registered bundle metadata.", "Restart the Workspace from the reviewed packaged binary.", false, nil)
	}
	dependency.ReportEvent(ctx, "info", "Connector protocol identity verified ("+probed.Engine+" / "+probed.Driver+" "+probed.Version+").")
	if err := s.probeProtocolRoundtrip(ctx, b.Path, b.Args, engine); err != nil {
		return dependency.New(dependency.CodeHealthCheckFailed, dependency.PhaseHealth, "Builtin connector protocol roundtrip failed.", "Restart the Workspace or run Repair.", true, err)
	}
	dependency.ReportEvent(ctx, "info", "Connector JSON stdin/stdout protocol roundtrip verified.")
	dependency.ReportPhase(ctx, dependency.PhaseActivate)
	m[engine] = state{Installed: b.Version, SHA256: b.SHA256, Builtin: true, Args: append([]string(nil), b.Args...), HealthCheckedAt: time.Now().UTC().Format(time.RFC3339)}
	dependency.ReportPhase(ctx, dependency.PhasePersist)
	if err := s.save(m); err != nil {
		if errors.Is(err, errStateCommitUncertain) {
			return dependency.New(dependency.CodeStateWriteFailed, dependency.PhasePersist,
				"Connector metadata was written but commit durability could not be confirmed.",
				"Check state-directory storage health, then Restart the Workspace and verify the connector before Retry/Repair.", true, err)
		}
		return dependency.New(dependency.CodeStateWriteFailed, dependency.PhasePersist, "Connector metadata could not be persisted; previous state remains intact.", "Fix permissions/free space on the Workspace state directory, then retry.", true, err)
	}
	return nil
}

func (s *Store) installExternalBundle(ctx context.Context, engine string, b Bundled, m map[string]state) error {
	if b.SHA256 == "" || !validSHA256Hex(b.SHA256) {
		return dependency.New(dependency.CodeTrustPinMissing, dependency.PhaseChecksum, "External connector bundle has no valid reviewed SHA-256 identity.", "Restore the reviewed external connector bundle.", false, nil)
	}
	dir := filepath.Dir(s.binPath(engine))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return dependency.New(dependency.CodeStateWriteFailed, dependency.PhaseActivate, "Connector install directory could not be created.", "Fix permissions/free space in the Workspace state directory.", true, err)
	}
	staging := filepath.Join(dir, ".staging-"+randHex(6))
	dest := s.binPath(engine)
	backup := filepath.Join(dir, ".backup-"+randHex(6))
	defer func() { _ = os.Remove(staging) }()
	if err := copyFile(b.Path, staging, 0o500); err != nil {
		return dependency.New(dependency.CodeStateWriteFailed, dependency.PhaseActivate, "Connector bundle could not be copied into staging.", "Check state directory permissions and free space, then retry.", true, err)
	}
	dependency.ReportPhase(ctx, dependency.PhaseChecksum)
	if err := verifyFileSHA256(staging, b.SHA256); err != nil {
		return dependency.New(dependency.CodeChecksumMismatch, dependency.PhaseChecksum, "Copied connector binary does not match the verified bundle SHA-256.", "Restore the reviewed external connector bundle and retry.", false, err)
	}
	dependency.ReportEvent(ctx, "info", "Verified staged connector SHA-256 "+b.SHA256)
	dependency.ReportPhase(ctx, dependency.PhaseHealth)
	probed, err := ask(ctx, staging)
	if err != nil {
		return dependency.New(dependency.CodeHealthCheckFailed, dependency.PhaseHealth, "Staged connector protocol info probe failed.", "Restore the reviewed external connector bundle and retry.", false, err)
	}
	if probed.Engine != engine || probed.Driver != b.Driver || probed.Version != b.Version || probed.Name != b.Name {
		return dependency.New(dependency.CodeHealthCheckFailed, dependency.PhaseHealth, "Staged connector identity does not match its reviewed bundle metadata.", "Restore the reviewed external connector bundle and retry.", false, nil)
	}
	if err := s.probeProtocolRoundtrip(ctx, staging, nil, engine); err != nil {
		return dependency.New(dependency.CodeHealthCheckFailed, dependency.PhaseHealth, "Staged connector protocol roundtrip failed.", "Restore the reviewed external connector bundle and retry.", false, err)
	}
	dependency.ReportPhase(ctx, dependency.PhaseActivate)
	hadExisting := false
	if _, statErr := os.Lstat(dest); statErr == nil {
		if err := s.renamePath(dest, backup); err != nil {
			return dependency.New(dependency.CodeStateWriteFailed, dependency.PhaseActivate, "Previous connector copy could not be preserved for rollback.", "Check state directory permissions and retry.", true, err)
		}
		hadExisting = true
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return dependency.New(dependency.CodeStateWriteFailed, dependency.PhaseActivate, "Installed connector state could not be inspected.", "Check state directory permissions and retry.", true, statErr)
	}
	if err := s.renamePath(staging, dest); err != nil {
		if hadExisting {
			restoreErr := s.renamePath(backup, dest)
			if restoreErr != nil {
				return dependency.New(dependency.CodeRollbackFailed, dependency.PhaseRollback,
					"Staged connector could not be activated and the previous healthy connector backup was preserved for recovery.",
					"Restart the Workspace to reconcile the preserved backup, then Retry.", false, errors.Join(err, restoreErr))
			}
		}
		return dependency.New(dependency.CodeStateWriteFailed, dependency.PhaseActivate, "Staged connector could not be activated atomically.", "Check state directory permissions and retry.", true, err)
	}
	if err := syncDir(dir); err != nil {
		dependency.ReportEvent(ctx, "error", "Connector activation directory durability could not be confirmed; the previous healthy connector backup was retained for restart reconciliation.")
		return dependency.New(dependency.CodeStateWriteFailed, dependency.PhaseActivate,
			"Connector activation directory sync failed; the previous healthy connector backup was retained for recovery.",
			"Check state-directory storage health, then Restart the Workspace to reconcile the retained backup before Retry/Repair.", true, err)
	}
	rollback := func() error {
		dependency.ReportPhase(ctx, dependency.PhaseRollback)
		var failedPath string
		if _, statErr := os.Lstat(dest); statErr == nil {
			failedPath = filepath.Join(dir, ".failed-"+engine+"-"+randHex(6))
			if err := s.renamePath(dest, failedPath); err != nil {
				return fmt.Errorf("preserve uncommitted connector copy: %w", err)
			}
		} else if !errors.Is(statErr, os.ErrNotExist) {
			return statErr
		}
		if hadExisting {
			if err := s.renamePath(backup, dest); err != nil {
				if failedPath != "" {
					_ = s.renamePath(failedPath, dest)
				}
				return fmt.Errorf("restore previous healthy connector backup: %w", err)
			}
			_ = syncDir(dir)
		}
		if failedPath != "" {
			_ = removeAllForce(failedPath)
		}
		return nil
	}
	dependency.ReportPhase(ctx, dependency.PhasePersist)
	m[engine] = state{Installed: b.Version, SHA256: b.SHA256, HealthCheckedAt: time.Now().UTC().Format(time.RFC3339)}
	if err := s.save(m); err != nil {
		if errors.Is(err, errStateCommitUncertain) {
			dependency.ReportEvent(ctx, "error", "Connector metadata was renamed but commit durability could not be confirmed; the previous healthy connector backup was retained for startup reconciliation.")
			return dependency.New(dependency.CodeStateWriteFailed, dependency.PhasePersist,
				"Connector metadata was written but commit durability could not be confirmed; the previous healthy connector backup was retained for recovery.",
				"Check state-directory storage health, then Restart the Workspace to reconcile the retained backup before Retry/Repair.", true, err)
		}
		if rbErr := rollback(); rbErr != nil {
			return dependency.New(dependency.CodeRollbackFailed, dependency.PhaseRollback,
				"Connector metadata could not be persisted and the previous healthy connector could not be restored; its backup was preserved for recovery.",
				"Restart the Workspace to reconcile the preserved backup, then inspect and Retry/Repair in Workspace Settings.", false, errors.Join(err, rbErr))
		}
		return dependency.New(dependency.CodeStateWriteFailed, dependency.PhasePersist, "Connector metadata could not be persisted; the previous healthy connector was restored.", "Fix permissions/free space on the Workspace state directory, then retry.", true, err)
	}
	if hadExisting {
		// Commit is durable; a retained backup is harmless and startup reconciliation will remove it.
		_ = removeAllForce(backup)
	}
	return nil
}

func checkRegularExecutable(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !isExecutableFileInfo(info, runtime.GOOS) {
		return errors.New("not an executable file")
	}
	return nil
}
