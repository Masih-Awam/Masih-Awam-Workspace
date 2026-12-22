// Package sandboxd is the sandbox: a small service that holds database connectors, installs and updates them on
// request, and runs them. The main app never opens a project's database itself; it asks the sandbox.
package sandboxd

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/connector/protocol"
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
}

// Item is one connector as the UI shows it.
type Item = projectdb.Item

var (
	ErrUnknownEngine = errors.New("no connector exists for this engine")
	ErrNotInstalled  = errors.New("the connector is not installed")
	ErrNothingToSkip = errors.New("there is no update to skip")
)

// Store keeps the installed connectors: the copied executables and the small state file.
type Store struct {
	mu      sync.Mutex
	dir     string
	bundled map[string]Bundled
}

// Scan finds the connectors bundled under bundleDir/<engine>/connector by asking each one who it is.
func Scan(ctx context.Context, bundleDir string) (map[string]Bundled, error) {
	entries, err := os.ReadDir(bundleDir)
	if err != nil {
		return nil, err
	}
	found := map[string]Bundled{}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		path := filepath.Join(bundleDir, e.Name(), "connector")
		if _, err := os.Stat(path); err != nil {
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

// ScanBuiltin registers multicall connectors compiled directly into exePath (invoked as `exePath _connector <engine>`).
func ScanBuiltin(ctx context.Context, exePath string, engines []string) (map[string]Bundled, error) {
	sum, err := fileSHA256(exePath)
	if err != nil {
		return nil, err
	}
	found := make(map[string]Bundled, len(engines))
	for _, engine := range engines {
		args := []string{"_connector", engine}
		info, err := askArgs(ctx, exePath, args...)
		if err != nil {
			return nil, fmt.Errorf("builtin connector %s: %w", engine, err)
		}
		if info.Engine != engine || info.Version == "" || info.Driver == "" {
			return nil, fmt.Errorf("builtin connector %s reports engine %q driver %q version %q", engine, info.Engine, info.Driver, info.Version)
		}
		found[info.Engine] = Bundled{Info: info, Path: exePath, Args: args, SHA256: sum}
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
	out, err := exec.CommandContext(ctx, path, args...).Output()
	if err != nil {
		return protocol.Info{}, err
	}
	var info protocol.Info
	if err := json.Unmarshal(out, &info); err != nil {
		return protocol.Info{}, err
	}
	return info, nil
}

func NewStore(stateDir string, bundled map[string]Bundled) (*Store, error) {
	if err := os.MkdirAll(filepath.Join(stateDir, "bin"), 0o700); err != nil {
		return nil, err
	}
	return &Store{dir: stateDir, bundled: bundled}, nil
}

func (s *Store) statePath() string { return filepath.Join(s.dir, "connectors.json") }

func (s *Store) binPath(engine string) string {
	return filepath.Join(s.dir, "bin", engine, "connector")
}

func (s *Store) load() (map[string]state, error) {
	b, err := os.ReadFile(s.statePath())
	if errors.Is(err, os.ErrNotExist) {
		return map[string]state{}, nil
	}
	if err != nil {
		return nil, err
	}
	m := map[string]state{}
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, fmt.Errorf("the sandbox state file is damaged: %w", err)
	}
	return m, nil
}

func (s *Store) save(m map[string]state) error {
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.statePath() + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.statePath())
}

// installedOK reports whether the recorded installed copy is still there and unchanged.
func (s *Store) installedOK(engine string, st state) bool {
	if st.Installed == "" {
		return false
	}
	if st.Builtin {
		b, ok := s.bundled[engine]
		if !ok || len(b.Args) == 0 {
			return false
		}
		sum, err := fileSHA256(b.Path)
		return err == nil && sum == b.SHA256
	}
	sum, err := fileSHA256(s.binPath(engine))
	return err == nil && sum == st.SHA256
}

func (s *Store) item(engine string, b Bundled, st state) Item {
	it := Item{Engine: engine, Name: b.Name, Driver: b.Driver, Bundled: b.Version}
	if s.installedOK(engine, st) {
		it.Installed = st.Installed
		it.Update = newer(b.Version, st.Installed)
		it.Skipped = it.Update && st.Skipped == b.Version
	}
	return it
}

// List returns every bundled connector with its install state, in a stable order.
func (s *Store) List() ([]Item, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, err := s.load()
	if err != nil {
		return nil, err
	}
	items := make([]Item, 0, len(s.bundled))
	for engine, b := range s.bundled {
		items = append(items, s.item(engine, b, m[engine]))
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Engine < items[j].Engine })
	return items, nil
}

// Install copies the bundled connector into the state volume (or marks a builtin multicall connector ready) and records it.
func (s *Store) Install(engine string) (Item, error) {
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
	if len(b.Args) > 0 {
		m[engine] = state{Installed: b.Version, SHA256: b.SHA256, Builtin: true, Args: b.Args}
		if err := s.save(m); err != nil {
			return Item{}, err
		}
		return s.item(engine, b, m[engine]), nil
	}
	dest := s.binPath(engine)
	if err := os.MkdirAll(filepath.Dir(dest), 0o700); err != nil {
		return Item{}, err
	}
	tmp := dest + ".new"
	if err := copyFile(b.Path, tmp, 0o500); err != nil {
		return Item{}, err
	}
	// What was copied must be what was bundled, byte for byte.
	if sum, err := fileSHA256(tmp); err != nil || sum != b.SHA256 {
		_ = os.Remove(tmp)
		return Item{}, errors.New("the copied connector does not match the bundled one")
	}
	if err := os.Rename(tmp, dest); err != nil {
		return Item{}, err
	}
	m[engine] = state{Installed: b.Version, SHA256: b.SHA256}
	if err := s.save(m); err != nil {
		return Item{}, err
	}
	return s.item(engine, b, m[engine]), nil
}

// InstallAllBuiltin marks all multicall builtin connectors installed so local CLI deployments work out of the box.
func (s *Store) InstallAllBuiltin() error {
	for engine, b := range s.bundled {
		if len(b.Args) > 0 {
			if _, err := s.Install(engine); err != nil {
				return err
			}
		}
	}
	return nil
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
