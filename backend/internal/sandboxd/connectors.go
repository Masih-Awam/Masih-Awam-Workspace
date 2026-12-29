// Package sandboxd is the sandbox: a small service that holds database connectors, installs and updates them on
// request, and runs them. The main app never opens a project's database itself; it asks the sandbox.
package sandboxd

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/connector/protocol"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/dependency"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
)

// Bundled is a connector shipped inside the sandbox or compiled into the mawam binary.
type Bundled struct {
	protocol.Info
	Path   string
	Args   []string
	SHA256 string
}

// state is what the sandbox remembers about each engine. It lives in the state volume, so it survives restarts.
type state struct {
	Installed string   `json:"installed,omitempty"`
	SHA256    string   `json:"sha256,omitempty"`
	Builtin   bool     `json:"builtin,omitempty"`
	Args      []string `json:"args,omitempty"`
	// Skipped is the bundled version the user chose not to update to. A newer one asks again.
	Skipped string `json:"skipped,omitempty"`
	// HealthCheckedAt records the last verified activation/recheck time (ISO 8601 UTC).
	HealthCheckedAt string `json:"healthCheckedAt,omitempty"`
}

// Item is one connector as the UI shows it.
type Item = projectdb.Item

var (
	ErrUnknownEngine = errors.New("no connector exists for this engine")
	ErrNotInstalled  = errors.New("the connector is not installed")
	ErrNothingToSkip = errors.New("there is no update to skip")
	// ErrConnectorBundleChanged means the packaged executable changed after startup verification.
	ErrConnectorBundleChanged = errors.New("packaged connector binary changed")
)

var knownConnectorEngines = map[string]bool{"sqlite": true, "postgres": true, "mysql": true, "mariadb": true}

// Store keeps the installed connectors: the copied executables and the small state file.
type Store struct {
	mu           sync.Mutex
	dir          string
	bundled      map[string]Bundled
	ConnectorEnv []string
	renameFunc   func(oldpath, newpath string) error
	saveFunc     func(m map[string]state) error
}

const maxConnectorProbeBytes = 64 << 10

type boundedWriter struct {
	buf   bytes.Buffer
	limit int
}

func (w *boundedWriter) Write(p []byte) (int, error) {
	rem := w.limit - w.buf.Len()
	if rem > 0 {
		if len(p) <= rem {
			w.buf.Write(p)
		} else {
			w.buf.Write(p[:rem])
		}
	}
	return len(p), nil
}

// Scan finds the connectors bundled under bundleDir/<engine>/connector by asking each one who it is.
func Scan(ctx context.Context, bundleDir string) (map[string]Bundled, error) {
	entries, err := os.ReadDir(bundleDir)
	if err != nil {
		return nil, err
	}
	found := map[string]Bundled{}
	for _, e := range entries {
		if !e.IsDir() || !knownConnectorEngines[e.Name()] {
			continue
		}
		path := filepath.Join(bundleDir, e.Name(), "connector")
		if info, statErr := os.Stat(path); statErr != nil || !isExecutableFileInfo(info, runtime.GOOS) {
			continue
		}
		info, err := ask(ctx, path)
		if err != nil {
			return nil, fmt.Errorf("connector %s: %w", e.Name(), err)
		}
		if info.Engine != e.Name() || info.Version == "" || info.Driver == "" {
			return nil, fmt.Errorf("connector %s reports engine %q driver %q version %q", e.Name(), info.Engine, info.Driver, info.Version)
		}
		sum, err := fileSHA256(path)
		if err != nil {
			return nil, err
		}
		found[info.Engine] = Bundled{Info: info, Path: path, SHA256: sum}
	}
	return found, nil
}

// isExecutableFileInfo checks whether info describes a runnable regular file on goos.
// Windows NTFS files do not expose Unix 0o111 permission bits via os.Stat.
func isExecutableFileInfo(info os.FileInfo, goos string) bool {
	if info == nil || info.IsDir() || !info.Mode().IsRegular() {
		return false
	}
	return goos == "windows" || info.Mode().Perm()&0o111 != 0
}

// ScanBuiltin registers multicall connectors compiled directly into exePath (invoked as `exePath _connector <engine>`).
func ScanBuiltin(ctx context.Context, exePath string, engines []string) (map[string]Bundled, error) {
	abs, err := filepath.Abs(exePath)
	if err != nil {
		return nil, err
	}
	if resolved, evalErr := filepath.EvalSymlinks(abs); evalErr == nil {
		abs = resolved
	}
	base := strings.ToLower(strings.TrimSuffix(filepath.Base(abs), filepath.Ext(abs)))
	if base == "mawam-desktop" || strings.Contains(base, "desktop") {
		return nil, fmt.Errorf("builtin connectors must resolve to the actual CLI executable, not launcher %q", filepath.Base(abs))
	}
	info, err := os.Stat(abs)
	if err != nil || !isExecutableFileInfo(info, runtime.GOOS) {
		return nil, fmt.Errorf("builtin connector executable is not runnable: %s", abs)
	}
	sum, err := fileSHA256(abs)
	if err != nil {
		return nil, err
	}
	found := make(map[string]Bundled, len(engines))
	for _, engine := range engines {
		if !knownConnectorEngines[engine] {
			return nil, fmt.Errorf("unsupported builtin connector engine %q", engine)
		}
		args := []string{"_connector", engine}
		info, err := askArgs(ctx, abs, args...)
		if err != nil {
			return nil, fmt.Errorf("builtin connector %s: %w", engine, err)
		}
		if info.Engine != engine || info.Version == "" || info.Driver == "" {
			return nil, fmt.Errorf("builtin connector %s reports engine %q driver %q version %q", engine, info.Engine, info.Driver, info.Version)
		}
		found[info.Engine] = Bundled{Info: info, Path: abs, Args: args, SHA256: sum}
	}
	return found, nil
}

func ask(ctx context.Context, path string) (protocol.Info, error) {
	return askArgs(ctx, path)
}

func askArgs(ctx context.Context, path string, prefixArgs ...string) (protocol.Info, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	args := append(append([]string(nil), prefixArgs...), "--info")
	cmd := exec.CommandContext(ctx, path, args...)
	contain(cmd)
	stdout := &boundedWriter{limit: maxConnectorProbeBytes}
	stderr := &boundedWriter{limit: maxConnectorProbeBytes}
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	if err := cmd.Run(); err != nil {
		return protocol.Info{}, fmt.Errorf("connector info probe failed: %w (%s)", err, dependency.SanitizeText(stderr.buf.String()))
	}
	var info protocol.Info
	if err := json.Unmarshal(stdout.buf.Bytes(), &info); err != nil {
		return protocol.Info{}, fmt.Errorf("connector info returned invalid JSON: %w", err)
	}
	return info, nil
}

func NewStore(stateDir string, bundled map[string]Bundled) (*Store, error) {
	if err := os.MkdirAll(filepath.Join(stateDir, "bin"), 0o700); err != nil {
		return nil, fmt.Errorf("state write failed: %v", err)
	}
	s := &Store{dir: stateDir, bundled: bundled}
	s.reconcileFiles()
	return s, nil
}

func (s *Store) renamePath(oldpath, newpath string) error {
	if s.renameFunc != nil {
		return s.renameFunc(oldpath, newpath)
	}
	return os.Rename(oldpath, newpath)
}

func (s *Store) statePath() string { return filepath.Join(s.dir, "connectors.json") }

func (s *Store) binPath(engine string) string {
	return filepath.Join(s.dir, "bin", engine, "connector")
}

func (s *Store) reconcileFiles() {
	binRoot := filepath.Join(s.dir, "bin")
	entries, err := os.ReadDir(binRoot)
	if err != nil {
		return
	}
	for _, e := range entries {
		if !e.IsDir() {
			if strings.HasPrefix(e.Name(), ".tmp-") || strings.HasPrefix(e.Name(), ".backup-") || strings.HasPrefix(e.Name(), ".failed-") {
				_ = os.Remove(filepath.Join(binRoot, e.Name()))
			}
			continue
		}
		engine := e.Name()
		engineDir := filepath.Join(binRoot, engine)
		dirEntries, derr := os.ReadDir(engineDir)
		if derr != nil {
			continue
		}
		var backups []string
		var failedDirs []string
		for _, de := range dirEntries {
			if strings.HasPrefix(de.Name(), ".staging-") {
				_ = removeAllForce(filepath.Join(engineDir, de.Name()))
			}
			if strings.HasPrefix(de.Name(), ".backup-") {
				backups = append(backups, filepath.Join(engineDir, de.Name()))
			}
			if strings.HasPrefix(de.Name(), ".failed-") {
				failedDirs = append(failedDirs, filepath.Join(engineDir, de.Name()))
			}
		}
		if len(backups) == 0 {
			for _, failed := range failedDirs {
				_ = removeAllForce(failed)
			}
			continue
		}
		sort.Strings(backups)
		m, damaged, loadErr := s.loadRaw()
		if loadErr != nil {
			continue // preserve backups when state cannot be read
		}
		dest := s.binPath(engine)
		for _, backup := range backups {
			destSHA, destErr := fileSHA256(dest)
			destExists := destErr == nil
			st, hasState := m[engine]
			committed := !damaged && hasState && st.Installed != "" && st.SHA256 != "" && destExists && destSHA == st.SHA256
			if committed {
				if err := syncDurabilityDirs(s.dir, engineDir); err != nil {
					slog.Warn("retaining connector backup until directory durability sync succeeds",
						"engine", engine, "backup", backup, "err", err)
					continue
				}
				if rmErr := removeAllForce(backup); rmErr != nil {
					slog.Warn("failed to retire verified connector backup", "engine", engine, "backup", backup, "err", rmErr)
					continue
				}
				if err := syncDir(engineDir); err != nil {
					slog.Warn("connector backup retired but activation directory sync failed", "engine", engine, "err", err)
				}
				continue
			}
			// State was not durably committed or the active copy does not match it: restore healthy backup.
			var failedPath string
			if destExists {
				failedPath = filepath.Join(engineDir, ".failed-"+engine+"-"+randHex(6))
				if err := s.renamePath(dest, failedPath); err != nil {
					continue
				}
			} else if destErr != nil && !errors.Is(destErr, os.ErrNotExist) {
				continue
			}
			if err := s.renamePath(backup, dest); err != nil {
				if failedPath != "" {
					_ = s.renamePath(failedPath, dest)
				}
				// Backup remains intact at backup path for the next reconciliation attempt.
				continue
			}
			if err := syncDir(engineDir); err != nil {
				slog.Warn("connector backup restored but activation directory sync failed", "engine", engine, "err", err)
			}
			if failedPath != "" {
				_ = removeAllForce(failedPath)
			}
		}
	}
}

func (s *Store) loadRaw() (map[string]state, bool, error) {
	b, err := os.ReadFile(s.statePath())
	if errors.Is(err, os.ErrNotExist) {
		return map[string]state{}, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("state read failed: %v", err)
	}
	m := map[string]state{}
	if err := json.Unmarshal(b, &m); err != nil {
		return map[string]state{}, true, nil
	}
	return m, false, nil
}

func (s *Store) load() (map[string]state, error) {
	m, damaged, err := s.loadRaw()
	if err != nil {
		return nil, err
	}
	if damaged {
		return nil, dependency.New(dependency.CodeCorruptState, dependency.PhasePreflight, "The sandbox connector state file is damaged.", "Run Repair on the connector from Workspace Settings.", true, nil)
	}
	return m, nil
}

func (s *Store) save(m map[string]state) error {
	if s.saveFunc != nil {
		return s.saveFunc(m)
	}
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return fmt.Errorf("state write failed: %v", err)
	}
	tmp := s.statePath() + ".tmp-" + randHex(4)
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return fmt.Errorf("state write failed: %v", err)
	}
	if _, err := f.Write(b); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return fmt.Errorf("state write failed: %v", err)
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return fmt.Errorf("state write failed: %v", err)
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("state write failed: %v", err)
	}
	if err := os.Rename(tmp, s.statePath()); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("state write failed: %v", err)
	}
	if err := syncDir(filepath.Dir(s.statePath())); err != nil {
		return fmt.Errorf("state write failed: %w", errors.Join(errStateCommitUncertain, err))
	}
	return nil
}

// installedOK reports whether the recorded installed copy is still there and unchanged.
func (s *Store) installedOK(engine string, st state) bool {
	if st.Installed == "" {
		return false
	}
	if st.Builtin {
		b, ok := s.bundled[engine]
		if !ok || len(b.Args) != 2 || b.Args[0] != "_connector" || b.Args[1] != engine {
			return false
		}
		if st.SHA256 != "" && st.SHA256 != b.SHA256 {
			return false
		}
		sum, err := fileSHA256(b.Path)
		return err == nil && sum == b.SHA256
	}
	sum, err := fileSHA256(s.binPath(engine))
	return err == nil && sum != "" && sum == st.SHA256
}

func (s *Store) item(engine string, b Bundled, st state) Item {
	it := Item{
		Engine:           engine,
		Name:             b.Name,
		Driver:           b.Driver,
		DriverVersion:    b.Version,
		Bundled:          b.Version,
		TargetVersion:    b.Version,
		TargetSHA256:     b.SHA256,
		Source:           "bundled",
		State:            "not_installed",
		Installable:      true,
		Repairable:       true,
		InstalledVersion: st.Installed,
		HealthCheckedAt:  st.HealthCheckedAt,
	}
	if len(b.Args) > 0 {
		it.Source = "builtin"
	}
	ok := s.installedOK(engine, st)
	if !ok {
		if st.Installed != "" {
			it.State = "unhealthy"
			it.Healthy = false
			it.Installable = false
			it.Updatable = false
			it.Repairable = true
			it.ErrorCode = dependency.CodeHealthCheckFailed
			it.BlockedReason = "Installed connector binary or state hash changed; run Repair."
		}
		return it
	}
	it.Installed = st.Installed
	it.InstalledVersion = st.Installed
	it.InstalledSHA256 = st.SHA256
	it.Healthy = true
	binChanged := b.SHA256 != "" && st.SHA256 != "" && b.SHA256 != st.SHA256
	sameVersionBinChanged := binChanged && b.Version == st.Installed
	it.Update = newer(b.Version, st.Installed) || sameVersionBinChanged
	it.Skipped = it.Update && st.Skipped == b.Version && !sameVersionBinChanged
	it.Updatable = it.Update && !it.Skipped
	if it.Update && it.Skipped {
		it.State = "ready"
		it.BlockedReason = "Bundled update skipped; the verified installed connector remains usable."
	} else if it.Update {
		it.State = "update_available"
	} else {
		it.State = "ready"
	}
	if binChanged && !newer(b.Version, st.Installed) && newer(st.Installed, b.Version) {
		// explicit no-downgrade path
		it.State = "ready"
		it.BlockedReason = "Installed connector is newer than the bundled revision; no downgrade is offered."
		it.Updatable = false
	}
	it.Installable = false
	it.Repairable = true
	return it
}

// List returns every bundled connector with its cached, verified install state in a stable order.
func (s *Store) List() ([]Item, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, damaged, err := s.loadRaw()
	if err != nil {
		return nil, err
	}
	items := make([]Item, 0, len(s.bundled))
	for engine, b := range s.bundled {
		if damaged {
			it := Item{
				Engine: engine, Name: b.Name, Driver: b.Driver, DriverVersion: b.Version,
				Bundled: b.Version, TargetVersion: b.Version, TargetSHA256: b.SHA256,
				Source: "bundled", State: "corrupt", Installable: false, Updatable: false, Repairable: true,
				BlockedReason: "Connector state file is damaged; run Repair to rebuild verified metadata.",
				ErrorCode:     dependency.CodeCorruptState,
			}
			if len(b.Args) > 0 {
				it.Source = "builtin"
			}
			items = append(items, it)
			continue
		}
		items = append(items, s.item(engine, b, m[engine]))
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Engine < items[j].Engine })
	return items, nil
}

// Install copies the bundled connector into the state volume (or verifies a builtin multicall connector) transactionally.
func (s *Store) Install(engine string) (Item, error) {
	return s.InstallAction(context.Background(), engine, dependency.ActionInstall)
}

// InstallAllBuiltin marks all multicall builtin connectors installed so local CLI deployments work out of the box.
func (s *Store) InstallAllBuiltin() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, damaged, err := s.loadRaw()
	if err != nil {
		return notifyStartupConnectorsError(err)
	}
	if damaged {
		_ = os.Rename(s.statePath(), s.statePath()+".corrupt-"+randHex(4))
		m = map[string]state{}
	}
	changed := false
	for engine, b := range s.bundled {
		if len(b.Args) == 0 {
			continue
		}
		cur := m[engine]
		if !s.installedOK(engine, cur) || cur.SHA256 != b.SHA256 || cur.Installed != b.Version || cur.Skipped != "" {
			m[engine] = state{Installed: b.Version, SHA256: b.SHA256, Builtin: true, Args: append([]string(nil), b.Args...), HealthCheckedAt: time.Now().UTC().Format(time.RFC3339)}
			changed = true
		}
	}
	if changed {
		if err := s.save(m); err != nil {
			return err
		}
	}
	return nil
}

func notifyStartupConnectorsError(err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("load builtin connector metadata: %w", err)
}

// Recheck performs an explicit bounded re-probe of installed connector identity/hash and returns refreshed inventory.
func (s *Store) Recheck(ctx context.Context) ([]Item, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, damaged, err := s.loadRaw()
	if err != nil {
		return nil, err
	}
	if damaged {
		return s.listLocked(m, true)
	}
	changed := false
	for engine, b := range s.bundled {
		st := m[engine]
		if st.Installed == "" || !s.installedOK(engine, st) {
			continue
		}
		if len(b.Args) > 0 {
			if err := checkRegularExecutable(b.Path); err != nil {
				continue
			}
			info, probeErr := askArgs(ctx, b.Path, b.Args...)
			if probeErr != nil || info.Engine != engine || info.Driver != b.Driver || info.Version != st.Installed {
				continue
			}
			sum, hashErr := fileSHA256(b.Path)
			if hashErr != nil || sum != st.SHA256 {
				continue
			}
			if probeErr := s.probeProtocolRoundtrip(ctx, b.Path, b.Args, engine); probeErr != nil {
				continue
			}
		} else {
			info, probeErr := ask(ctx, s.binPath(engine))
			if probeErr != nil || info.Engine != engine || info.Driver != b.Driver || info.Version != st.Installed {
				continue
			}
			if err := verifyFileSHA256(s.binPath(engine), st.SHA256); err != nil {
				continue
			}
			if probeErr := s.probeProtocolRoundtrip(ctx, s.binPath(engine), nil, engine); probeErr != nil {
				continue
			}
		}
		checked := time.Now().UTC().Format(time.RFC3339)
		if st.HealthCheckedAt != checked {
			st.HealthCheckedAt = checked
			m[engine] = st
			changed = true
		}
	}
	if changed {
		if err := s.save(m); err != nil {
			return nil, err
		}
	}
	return s.listLocked(m, false)
}

func (s *Store) listLocked(m map[string]state, damaged bool) ([]Item, error) {
	items := make([]Item, 0, len(s.bundled))
	for engine, b := range s.bundled {
		if damaged {
			items = append(items, Item{Engine: engine, Name: b.Name, Driver: b.Driver, DriverVersion: b.Version, Bundled: b.Version, TargetVersion: b.Version, TargetSHA256: b.SHA256, Source: map[bool]string{true: "builtin", false: "bundled"}[len(b.Args) > 0], State: "corrupt", Repairable: true, BlockedReason: "Connector state file is damaged; run Repair.", ErrorCode: dependency.CodeCorruptState})
			continue
		}
		items = append(items, s.item(engine, b, m[engine]))
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Engine < items[j].Engine })
	return items, nil
}

// Skip remembers that the user does not want the bundled update. A newer bundle asks again.
func (s *Store) Skip(engine string) (Item, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.bundled[engine]
	if !ok {
		return Item{}, ErrUnknownEngine
	}
	m, err := s.load()
	if err != nil {
		return Item{}, err
	}
	st := m[engine]
	if !s.installedOK(engine, st) || !newer(b.Version, st.Installed) {
		return Item{}, ErrNothingToSkip
	}
	st.Skipped = b.Version
	m[engine] = st
	if err := s.save(m); err != nil {
		return Item{}, err
	}
	return s.item(engine, b, st), nil
}

// Path returns the installed executable for an engine, after checking it has not changed since it was installed.
func (s *Store) Path(engine string) (string, error) {
	path, _, err := s.RunSpec(engine)
	return path, err
}

// RunSpec returns the executable path and fixed prefix arguments for an installed engine connector.
func (s *Store) RunSpec(engine string) (string, []string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.bundled[engine]
	if !ok {
		return "", nil, ErrUnknownEngine
	}
	m, err := s.load()
	if err != nil {
		return "", nil, err
	}
	st := m[engine]
	if !s.installedOK(engine, st) {
		return "", nil, ErrNotInstalled
	}
	if st.Builtin {
		return b.Path, append([]string(nil), b.Args...), nil
	}
	return s.binPath(engine), nil, nil
}

func fileSHA256(path string) (string, error) {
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

func copyFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	if err := out.Sync(); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

func parseVersion(v string) ([]int, bool) {
	parts := strings.Split(v, ".")
	nums := make([]int, len(parts))
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return nil, false
		}
		nums[i] = n
	}
	return nums, true
}

// newer reports whether a is a later version than b. Versions that cannot be compared are never "newer".
func newer(a, b string) bool {
	x, okA := parseVersion(a)
	y, okB := parseVersion(b)
	if !okA || !okB {
		return false
	}
	for i := 0; i < len(x) || i < len(y); i++ {
		var p, q int
		if i < len(x) {
			p = x[i]
		}
		if i < len(y) {
			q = y[i]
		}
		if p != q {
			return p > q
		}
	}
	return false
}
