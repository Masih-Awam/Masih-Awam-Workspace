package sandboxd

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/json"
	"errors"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
)

var (
	ErrNoConnection = errors.New("the project has no saved database connection")
	ErrBadProject   = errors.New("that is not a valid project id")
)

// stored is what is kept for a project: the connection with its password and certificates, and the chosen schema.
type stored struct {
	Request projectdb.Request `json:"request"`
	Schema  string            `json:"schema"`
}

// Connections keeps each project's database connection, password included, encrypted at rest. The browser can write a
// connection and read back who it points at, never the secrets: they only ever flow from here to a connector.
type Connections struct {
	mu                sync.Mutex
	dir               string
	keyPath           string
	migrationsDir     string
	migrationLockPath string
}

// NewConnections stores connections under dir and creates the encryption key next to it on first use.
func NewConnections(stateDir string) (*Connections, error) {
	dir := filepath.Join(stateDir, "connections")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	migrationsDir := filepath.Join(stateDir, "sqlite-migrations")
	if err := os.MkdirAll(migrationsDir, 0o700); err != nil {
		return nil, err
	}
	lockPath := filepath.Join(stateDir, "sqlite-migration.lock")
	lockFile, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := lockFile.Close(); err != nil {
		return nil, err
	}
	return &Connections{
		dir:               dir,
		keyPath:           filepath.Join(stateDir, "connections.key"),
		migrationsDir:     migrationsDir,
		migrationLockPath: lockPath,
	}, nil
}

// aead returns the cipher, creating a random 256-bit key the first time.
func (c *Connections) aead() (cipher.AEAD, error) {
	key, err := os.ReadFile(c.keyPath)
	if errors.Is(err, os.ErrNotExist) {
		key = make([]byte, 32)
		if _, err := rand.Read(key); err != nil {
			return nil, err
		}
		if err := os.WriteFile(c.keyPath, key, 0o600); err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}
	if len(key) != 32 {
		return nil, errors.New("the connection key is damaged")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

func validStoredProjectID(project string) bool {
	return domain.ValidProjectID(project)
}

func (c *Connections) path(project string) (string, error) {
	if !validStoredProjectID(project) {
		return "", ErrBadProject
	}
	return filepath.Join(c.dir, project+".enc"), nil
}

func (c *Connections) read(project string) (stored, error) {
	path, err := c.path(project)
	if err != nil {
		return stored{}, err
	}
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return stored{}, ErrNoConnection
	}
	if err != nil {
		return stored{}, err
	}
	gcm, err := c.aead()
	if err != nil {
		return stored{}, err
	}
	if len(raw) < gcm.NonceSize() {
		return stored{}, errors.New("the saved connection is damaged")
	}
	// The project id is authenticated too, so a file copied to another project's name does not decrypt.
	plain, err := gcm.Open(nil, raw[:gcm.NonceSize()], raw[gcm.NonceSize():], []byte(project))
	if err != nil {
		return stored{}, errors.New("the saved connection could not be decrypted")
	}
	var s stored
	if err := json.Unmarshal(plain, &s); err != nil {
		return stored{}, err
	}
	return s, nil
}

func (c *Connections) write(project string, s stored) error {
	path, err := c.path(project)
	if err != nil {
		return err
	}
	gcm, err := c.aead()
	if err != nil {
		return err
	}
	plain, err := json.Marshal(s)
	if err != nil {
		return err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return err
	}
	tmp := path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(gcm.Seal(nonce, nonce, plain, []byte(project))); err != nil {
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
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if d, derr := os.Open(filepath.Dir(path)); derr == nil {
		_ = d.Sync()
		_ = d.Close()
	}
	return nil
}

func sameServer(a, b projectdb.Request) bool {
	return a.Engine == b.Engine && strings.EqualFold(a.Host, b.Host) && a.Port == b.Port && a.Database == b.Database && a.Username == b.Username
}

// Save stores a project's connection. A blank password or blank certificates keep the stored ones as long as the
// connection still points at the same server as user, so editing the host name never silently reuses a password.
func (c *Connections) Save(project string, in projectdb.SaveConnection) (projectdb.ConnectionInfo, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	next := stored{Request: in.Request, Schema: strings.TrimSpace(in.Schema)}
	next.Request.Password = in.Password
	if old, err := c.read(project); err == nil && sameServer(old.Request, in.Request) {
		if next.Request.Password == "" {
			next.Request.Password = old.Request.Password
		}
		if next.Request.SSL.Mode == old.Request.SSL.Mode {
			if next.Request.SSL.CA == "" {
				next.Request.SSL.CA = old.Request.SSL.CA
			}
			if next.Request.SSL.Cert == "" && next.Request.SSL.Key == "" {
				next.Request.SSL.Cert, next.Request.SSL.Key = old.Request.SSL.Cert, old.Request.SSL.Key
			}
		}
	} else if err != nil && !errors.Is(err, ErrNoConnection) {
		return projectdb.ConnectionInfo{}, err
	}
	if err := c.write(project, next); err != nil {
		return projectdb.ConnectionInfo{}, err
	}
	return info(next), nil
}

// Info says who a project's connection points at. It never includes the password or certificates.
func (c *Connections) Info(project string) (projectdb.ConnectionInfo, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	s, err := c.read(project)
	if err != nil {
		return projectdb.ConnectionInfo{}, err
	}
	return info(s), nil
}

// Load returns the whole stored connection, for a connector to use. It never leaves the sandbox.
func (c *Connections) Load(project string) (stored, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.read(project)
}

// Delete forgets a project's connection. Forgetting one that is not there is not an error.
func (c *Connections) Delete(project string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	path, err := c.path(project)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func info(s stored) projectdb.ConnectionInfo {
	r := s.Request
	return projectdb.ConnectionInfo{
		Engine: r.Engine, Host: r.Host, Port: r.Port, Database: r.Database, Username: r.Username,
		Schema: s.Schema, SSLMode: r.SSL.Mode, HasPassword: r.Password != "",
	}
}

// DatabaseRefs returns normalized SQLite relative database paths referenced by saved
// project connections, mapped to their project IDs. Used to refuse ambiguous legacy
// database migration when multiple projects claim the same old flat path.
func (c *Connections) DatabaseRefs() (map[string][]string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.databaseRefsLocked()
}

// withOwnershipSnapshot runs fn while holding the connection store mutex and passes
// a consistent SQLite database-path -> project ownership snapshot. Save/Delete wait
// until the callback returns, so ownership cannot change mid-decision.
func (c *Connections) withOwnershipSnapshot(fn func(map[string][]string) error) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	refs, err := c.databaseRefsLocked()
	if err != nil {
		return err
	}
	return fn(refs)
}

func (c *Connections) databaseRefsLocked() (map[string][]string, error) {
	entries, err := os.ReadDir(c.dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return map[string][]string{}, nil
		}
		return nil, err
	}
	refs := map[string][]string{}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".enc") {
			continue
		}
		project := strings.TrimSuffix(entry.Name(), ".enc")
		if !validStoredProjectID(project) {
			continue
		}
		st, readErr := c.read(project)
		if readErr != nil {
			if errors.Is(readErr, ErrNoConnection) {
				continue
			}
			return nil, readErr
		}
		if !strings.EqualFold(strings.TrimSpace(st.Request.Engine), "sqlite") {
			continue
		}
		db := strings.TrimSpace(st.Request.Database)
		if db == "" {
			continue
		}
		clean := path.Clean(strings.ReplaceAll(db, "\\", "/"))
		if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") || strings.HasPrefix(clean, "/") || strings.Contains(clean, ":") || strings.Split(clean, "/")[0] == ".mawam-projects" {
			continue
		}
		key := canonicalSQLiteKey(clean)
		refs[key] = append(refs[key], project)
	}
	return refs, nil
}
