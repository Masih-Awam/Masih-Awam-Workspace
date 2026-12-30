package execbroker

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"sync"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandboxd"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
)

var ErrStorageQuotaExceeded = errors.New("project writable cache/workload storage quota exceeded")

// CacheCoordinator protects active job/LSP caches from eviction and enforces bounded cache storage.
type CacheCoordinator struct {
	workRoot string
	maxBytes int64
	mu       sync.Mutex
	leases   map[string]int
}

// NewCacheCoordinator creates a coordinator rooted at workRoot.
func NewCacheCoordinator(workRoot string) *CacheCoordinator {
	return &CacheCoordinator{
		workRoot: workRoot,
		maxBytes: defaultMaxProjectCacheBytes,
		leases:   make(map[string]int),
	}
}

// SetMaxBytesForTest overrides the per-project cache byte budget in tests.
func (c *CacheCoordinator) SetMaxBytesForTest(n int64) {
	c.mu.Lock()
	c.maxBytes = n
	c.mu.Unlock()
}

// Acquire takes a lease on projectID's cache and returns an idempotent release func.
func (c *CacheCoordinator) Acquire(projectID string) func() {
	c.mu.Lock()
	c.leases[projectID]++
	c.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			c.mu.Lock()
			if c.leases[projectID] > 1 {
				c.leases[projectID]--
			} else {
				delete(c.leases, projectID)
			}
			c.mu.Unlock()
		})
	}
}

// Evict removes projectID's cache directory if no active job or LSP session holds a lease.
func (c *CacheCoordinator) Evict(projectID string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.leases[projectID] > 0 {
		return ErrCacheInUse
	}
	return os.RemoveAll(filepath.Join(c.workRoot, "caches", projectID))
}

// EnforceLimit prunes projectID's cache directory if idle and exceeding maxBytes.
func (c *CacheCoordinator) EnforceLimit(projectID string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.leases[projectID] > 0 || c.maxBytes <= 0 {
		return
	}
	cacheDir := filepath.Join(c.workRoot, "caches", projectID)
	var total int64
	_ = filepath.WalkDir(cacheDir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if info, iErr := d.Info(); iErr == nil {
			total += info.Size()
		}
		return nil
	})
	if total > c.maxBytes {
		_ = os.RemoveAll(cacheDir)
	}
}

// CheckQuota enforces active bounded storage across project caches and active job workdirs without evicting active data.
func (c *CacheCoordinator) CheckQuota(projectID string) error {
	c.mu.Lock()
	maxB := c.maxBytes
	c.mu.Unlock()
	if maxB <= 0 {
		return nil
	}
	var total int64
	for _, dir := range []string{
		filepath.Join(c.workRoot, "caches", projectID),
		filepath.Join(c.workRoot, "jobs", projectID),
		filepath.Join(c.workRoot, "previews", projectID),
		filepath.Join(c.workRoot, "media", projectID),
		filepath.Join(c.workRoot, "lsp"),
	} {
		_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			if info, iErr := d.Info(); iErr == nil {
				total += info.Size()
			}
			return nil
		})
	}
	if total > maxB {
		return fmt.Errorf("%w: used %d bytes (limit %d)", ErrStorageQuotaExceeded, total, maxB)
	}
	return nil
}

func checkoutToWorkDir(ctx context.Context, src *sourcefiles.Service, projectID, workDir string) (int64, string, error) {
	var rev int64
	var digest string
	var cursor string
	var expectedTotal int
	materialized := 0
	for {
		page, err := src.Checkout(ctx, projectID, sourcefiles.CheckoutRequest{
			Revision: rev,
			Cursor:   cursor,
		})
		if err != nil {
			return 0, "", err
		}
		if rev == 0 {
			rev = page.Revision
			digest = page.TreeDigest
			expectedTotal = page.TotalFiles
		} else if page.Revision != rev || page.TreeDigest != digest {
			return 0, "", errors.New("checkout revision/digest changed during pagination")
		}
		for _, f := range page.Files {
			if f.Size > sourcefiles.MaxFileBytes {
				return 0, "", sourcefiles.ErrFileTooLarge
			}
			target, jErr := sourcefiles.SafeJoin(workDir, f.Path)
			if jErr != nil {
				return 0, "", jErr
			}
			var raw []byte
			if f.Encoding == "base64" {
				raw, err = base64.StdEncoding.DecodeString(f.Content)
			} else {
				raw = []byte(f.Content)
			}
			if err != nil {
				return 0, "", err
			}
			sum := sha256.Sum256(raw)
			if hex.EncodeToString(sum[:]) != f.SHA256 {
				return 0, "", fmt.Errorf("checkout digest mismatch for %s", f.Path)
			}
			if mkErr := os.MkdirAll(filepath.Dir(target), 0o750); mkErr != nil {
				return 0, "", mkErr
			}
			if wErr := os.WriteFile(target, raw, 0o600); wErr != nil {
				return 0, "", wErr
			}
			materialized++
		}
		if !page.HasMore || page.NextCursor == "" {
			break
		}
		cursor = page.NextCursor
	}
	if materialized != expectedTotal {
		return 0, "", fmt.Errorf("incomplete checkout materialization: got %d files, expected %d", materialized, expectedTotal)
	}
	return rev, digest, nil
}

func buildSanitizedToolEnv(probe ToolProbe, homeDir, tmpDir, cacheDir string, memMB int) []string {
	var binDirs []string
	seen := map[string]bool{}
	addDir := func(d string) {
		if d != "" && !seen[d] {
			seen[d] = true
			binDirs = append(binDirs, d)
		}
	}
	addDir(filepath.Dir(probe.BinaryPath))
	for _, d := range probe.BinDirs {
		addDir(d)
	}
	for _, p := range probe.ReadOnlyPaths {
		if filepath.Base(p) == "bin" {
			addDir(p)
		} else {
			cand := filepath.Join(p, "bin")
			if info, err := os.Stat(cand); err == nil && info.IsDir() {
				addDir(cand)
			}
		}
	}
	sort.Strings(binDirs)
	pathVal := sandboxd.WorkloadPathEnv(binDirs...)

	base := append([]string{"PATH=" + pathVal}, sandboxd.WorkloadPlatformEnv(homeDir, tmpDir)...)
	base = append(base,
		"LANG=C.UTF-8",
		"GOCACHE="+filepath.Join(cacheDir, "go-build"),
		"GOMODCACHE="+filepath.Join(cacheDir, "go-mod"),
		"GOPATH="+filepath.Join(cacheDir, "gopath"),
		"GOPROXY=off",
		"GOSUMDB=off",
		"CARGO_HOME="+filepath.Join(cacheDir, "cargo"),
		"CARGO_NET_OFFLINE=true",
		"CARGO_TARGET_DIR="+filepath.Join(cacheDir, "cargo-target"),
		"CARGO_INCREMENTAL=0",
		"npm_config_cache="+filepath.Join(cacheDir, "npm"),
		"npm_config_offline=true",
		"npm_config_ignore_scripts=true",
	)
	base = appendToolEnv(base, probe.Env)
	return sandboxd.BuildWorkloadEnv(base, nil, memMB)
}
