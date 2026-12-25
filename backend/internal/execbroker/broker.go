package execbroker

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandboxd"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
)

const (
	ExecutionModeAgentFirst       = "agent_first"
	ExecutionModeWorkspaceSandbox = "workspace_sandbox"
	ProvenanceWorkspaceSandboxDev = "WORKSPACE_SANDBOX_DEV"
	maxConcurrentPerProject       = 2
	maxConcurrentGlobal           = 4
	maxJobsPerProject             = 50
	maxOutputBytes                = 256 * 1024
	defaultMaxProjectCacheBytes   = 256 * 1024 * 1024
	defaultJobTimeout             = 60 * time.Second
	maxJobTimeout                 = 120 * time.Second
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

// StartJobRequest requests an explicit opt-in sandboxed execution job.
type StartJobRequest struct {
	TaskID         string `json:"taskId"`
	ExecutionMode  string `json:"executionMode"`
	GrantID        string `json:"grantId,omitempty"`
	TimeoutSeconds int    `json:"timeoutSeconds,omitempty"`
}

// JobRecord captures the immutable metadata and live/final status of a sandbox job.
type JobRecord struct {
	ID                string     `json:"id"`
	ProjectID         string     `json:"projectId"`
	Revision          int64      `json:"revision"`
	TreeDigest        string     `json:"treeDigest"`
	TaskID            string     `json:"taskId"`
	Language          string     `json:"language"`
	Tool              string     `json:"tool"`
	Args              []string   `json:"args"`
	ExecutionMode     string     `json:"executionMode"`
	ExecutionLocation string     `json:"executionLocation"`
	GrantID           string     `json:"grantId,omitempty"`
	Provenance        string     `json:"provenance"`
	TrustedForPublish bool       `json:"trustedForPublish"`
	SandboxDriver     string     `json:"sandboxDriver"`
	Actor             string     `json:"actor"`
	Status            string     `json:"status"` // "running" | "succeeded" | "failed" | "canceled" | "timed_out"
	ExitCode          int        `json:"exitCode"`
	Error             string     `json:"error,omitempty"`
	StartedAt         time.Time  `json:"startedAt"`
	FinishedAt        *time.Time `json:"finishedAt,omitempty"`
	DurationMs        int64      `json:"durationMs"`
	OutputBytes       int        `json:"outputBytes"`
	OutputTruncated   bool       `json:"outputTruncated"`
}

// JobDetail returns a job record along with a bounded output slice from Offset.
type JobDetail struct {
	Job        JobRecord `json:"job"`
	Output     string    `json:"output"`
	NextOffset int       `json:"nextOffset"`
	Done       bool      `json:"done"`
}

type jobEntry struct {
	mu          sync.Mutex
	record      JobRecord
	output      bytes.Buffer
	truncated   bool
	cancel      context.CancelFunc
	subscribers map[chan struct{}]struct{}
	workDir     string
	cacheDir    string
}

func (e *jobEntry) appendOutput(chunk []byte) {
	if len(chunk) == 0 {
		return
	}
	s := string(chunk)
	if e.workDir != "" {
		s = strings.ReplaceAll(s, e.workDir, "/workspace")
	}
	if e.cacheDir != "" {
		s = strings.ReplaceAll(s, e.cacheDir, "/cache")
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	rem := maxOutputBytes - e.output.Len()
	if rem > 0 {
		if len(s) > rem {
			e.output.WriteString(s[:rem])
			e.truncated = true
		} else {
			e.output.WriteString(s)
		}
	} else {
		e.truncated = true
	}
	e.record.OutputBytes = e.output.Len()
	e.record.OutputTruncated = e.truncated
	for ch := range e.subscribers {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

func (e *jobEntry) notifyAllLocked() {
	for ch := range e.subscribers {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

// Broker supervises scoped, non-shell sandboxed jobs over committed High-Code source.
type Broker struct {
	src      *sourcefiles.Service
	workRoot string
	caches   *CacheCoordinator

	mu           sync.Mutex
	activeGlobal int
	activeByProj map[string]int
	jobs         map[string]*jobEntry
	byProj       map[string][]string
	wg           sync.WaitGroup
}

// NewBroker constructs a Broker rooted at workRoot.
func NewBroker(src *sourcefiles.Service, workRoot string) *Broker {
	return &Broker{
		src:          src,
		workRoot:     workRoot,
		caches:       NewCacheCoordinator(workRoot),
		activeByProj: make(map[string]int),
		jobs:         make(map[string]*jobEntry),
		byProj:       make(map[string][]string),
	}
}

// CacheCoordinator returns the shared cache coordinator for LSP integration and tests.
func (b *Broker) CacheCoordinator() *CacheCoordinator {
	return b.caches
}

type jobOutputWriter struct {
	entry *jobEntry
}

func (w *jobOutputWriter) Write(p []byte) (int, error) {
	w.entry.appendOutput(p)
	return len(p), nil
}

// StartJob validates policy, capabilities, lockfiles, and atomic concurrency limits, then launches a sandboxed job.
func (b *Broker) StartJob(ctx context.Context, projectID, actor string, req StartJobRequest) (JobRecord, error) {
	if err := ctx.Err(); err != nil {
		return JobRecord{}, err
	}
	if b.src == nil {
		return JobRecord{}, errors.New("canonical source service is not configured")
	}
	if strings.TrimSpace(req.ExecutionMode) != ExecutionModeWorkspaceSandbox {
		return JobRecord{}, ErrExecutionModeOptIn
	}
	profile, err := LookupTaskProfile(req.TaskID)
	if err != nil {
		return JobRecord{}, err
	}
	if profile.Category == "restore" && profile.RequiresLockfile {
		if strings.TrimSpace(req.GrantID) == "" {
			return JobRecord{}, fmt.Errorf("%w: cold registry dependency restore requires an owner-approved dependency.restore grant", ErrPolicyDenied)
		}
		return JobRecord{}, fmt.Errorf("%w: controlled registry egress proxy not provisioned; offline-only", ErrSandboxBlocked)
	}
	if err := b.caches.CheckQuota(projectID); err != nil {
		return JobRecord{}, err
	}

	caps := DiscoverCapabilities()
	if strict, reason := StrictExecutionReady(caps.Sandbox); !strict {
		return JobRecord{}, fmt.Errorf("%w: %s", ErrSandboxBlocked, reason)
	}
	toolProbe, ok := caps.Toolchains[profile.Tool]
	if !ok || toolProbe.Status != StatusSupported || toolProbe.BinaryPath == "" {
		reason := "not found"
		if ok && toolProbe.Reason != "" {
			reason = toolProbe.Reason
		}
		return JobRecord{}, fmt.Errorf("%w: %s (%s)", ErrToolchainUnavailable, profile.Tool, reason)
	}

	timeout := defaultJobTimeout
	if req.TimeoutSeconds > 0 {
		timeout = time.Duration(req.TimeoutSeconds) * time.Second
		if timeout > maxJobTimeout {
			timeout = maxJobTimeout
		}
	}

	// Atomically reserve concurrency slot BEFORE checkout/start.
	b.mu.Lock()
	if b.activeGlobal >= maxConcurrentGlobal || b.activeByProj[projectID] >= maxConcurrentPerProject {
		b.mu.Unlock()
		return JobRecord{}, ErrConcurrencyLimit
	}
	b.activeGlobal++
	b.activeByProj[projectID]++
	b.mu.Unlock()

	var slotOnce sync.Once
	releaseSlot := func() {
		slotOnce.Do(func() {
			b.mu.Lock()
			if b.activeGlobal > 0 {
				b.activeGlobal--
			}
			if b.activeByProj[projectID] > 1 {
				b.activeByProj[projectID]--
			} else {
				delete(b.activeByProj, projectID)
			}
			b.mu.Unlock()
		})
	}
	cacheRelease := b.caches.Acquire(projectID)

	jobID := "job-" + uuid.NewString()[:12]
	workDir := filepath.Join(b.workRoot, "jobs", projectID, jobID)
	cacheDir := filepath.Join(b.workRoot, "caches", projectID)
	failCleanup := func() {
		cacheRelease()
		releaseSlot()
		_ = os.RemoveAll(workDir)
	}

	if err := os.MkdirAll(workDir, 0o700); err != nil {
		failCleanup()
		return JobRecord{}, err
	}
	if err := os.MkdirAll(cacheDir, 0o700); err != nil {
		failCleanup()
		return JobRecord{}, err
	}

	rev, digest, err := checkoutToWorkDir(ctx, b.src, projectID, workDir)
	if err != nil {
		failCleanup()
		return JobRecord{}, err
	}
	for _, reqFile := range profile.RequiredFiles {
		if _, sErr := os.Stat(filepath.Join(workDir, filepath.FromSlash(reqFile))); sErr != nil {
			failCleanup()
			return JobRecord{}, fmt.Errorf("%w: %s is required for %s", ErrMissingLockfile, reqFile, profile.ID)
		}
	}
	if err := enforceLanguagePolicy(profile, workDir); err != nil {
		failCleanup()
		return JobRecord{}, err
	}

	homeDir, _, err := sandboxd.PrepareWorkloadDirs(workDir)
	if err != nil {
		failCleanup()
		return JobRecord{}, err
	}
	tmpDir := filepath.Join(cacheDir, "tmp")
	if err := os.MkdirAll(tmpDir, 0o700); err != nil {
		failCleanup()
		return JobRecord{}, err
	}

	jobCtx, cancel := context.WithTimeout(context.Background(), timeout)
	cmd := exec.CommandContext(jobCtx, toolProbe.BinaryPath, profile.Args...)
	cmd.Dir = workDir
	limits := sandboxd.DefaultBuildLimits()
	cmd.Env = buildSanitizedToolEnv(toolProbe, homeDir, tmpDir, cacheDir, limits.MemoryMB)

	cleanup, sbErr := sandboxd.PrepareIsolatedWorkload(jobID, workDir, cmd, sandboxd.SandboxOptions{
		ExtraReadPaths: toolProbe.ReadOnlyPaths,
		TmpDir:         cacheDir,
		IsolateNet:     true,
		Limits:         limits,
		Driver:         caps.Sandbox.ActiveDriver,
	})
	if sbErr != nil {
		cancel()
		failCleanup()
		return JobRecord{}, sbErr
	}

	now := time.Now().UTC()
	rec := JobRecord{
		ID:                jobID,
		ProjectID:         projectID,
		Revision:          rev,
		TreeDigest:        digest,
		TaskID:            profile.ID,
		Language:          profile.Language,
		Tool:              profile.Tool,
		Args:              append([]string(nil), profile.Args...),
		ExecutionMode:     ExecutionModeWorkspaceSandbox,
		ExecutionLocation: ExecutionModeWorkspaceSandbox,
		GrantID:           strings.TrimSpace(req.GrantID),
		Provenance:        ProvenanceWorkspaceSandboxDev,
		TrustedForPublish: false,
		SandboxDriver:     string(caps.Sandbox.ActiveDriver),
		Actor:             actor,
		Status:            "running",
		StartedAt:         now,
	}
	entry := &jobEntry{
		record:      rec,
		cancel:      cancel,
		subscribers: make(map[chan struct{}]struct{}),
		workDir:     workDir,
		cacheDir:    cacheDir,
	}

	w := &jobOutputWriter{entry: entry}
	cmd.Stdout = w
	cmd.Stderr = w

	if err := cmd.Start(); err != nil {
		cleanup()
		cancel()
		failCleanup()
		return JobRecord{}, err
	}

	b.mu.Lock()
	b.jobs[jobID] = entry
	b.byProj[projectID] = append(b.byProj[projectID], jobID)
	if len(b.byProj[projectID]) > maxJobsPerProject {
		oldest := b.byProj[projectID][0]
		if oldEntry, ok := b.jobs[oldest]; ok {
			oldEntry.mu.Lock()
			done := oldEntry.record.Status != "running"
			oldEntry.mu.Unlock()
			if done {
				delete(b.jobs, oldest)
				b.byProj[projectID] = b.byProj[projectID][1:]
			}
		}
	}
	b.mu.Unlock()

	b.wg.Add(1)
	go b.waitJob(entry, cmd, jobCtx, cancel, cleanup, cacheRelease, releaseSlot)

	return rec, nil
}

func (b *Broker) waitJob(
	entry *jobEntry,
	cmd *exec.Cmd,
	jobCtx context.Context,
	cancel context.CancelFunc,
	cleanup func(),
	cacheRelease func(),
	releaseSlot func(),
) {
	defer b.wg.Done()
	defer func() {
		cleanup()
		cancel()
		_ = os.RemoveAll(entry.workDir)
		cacheRelease()
		releaseSlot()
		b.caches.EnforceLimit(entry.record.ProjectID)
	}()

	waitErr := cmd.Wait()
	finished := time.Now().UTC()

	entry.mu.Lock()
	defer entry.mu.Unlock()

	entry.record.FinishedAt = &finished
	entry.record.DurationMs = finished.Sub(entry.record.StartedAt).Milliseconds()
	if waitErr == nil {
		entry.record.Status = "succeeded"
		entry.record.ExitCode = 0
	} else {
		switch {
		case errors.Is(jobCtx.Err(), context.DeadlineExceeded):
			entry.record.Status = "timed_out"
			entry.record.Error = "job exceeded execution time limit"
		case errors.Is(jobCtx.Err(), context.Canceled):
			entry.record.Status = "canceled"
			entry.record.Error = "job canceled"
		default:
			entry.record.Status = "failed"
			entry.record.Error = waitErr.Error()
		}
		var exitErr *exec.ExitError
		if errors.As(waitErr, &exitErr) {
			entry.record.ExitCode = exitErr.ExitCode()
		} else {
			entry.record.ExitCode = -1
		}
	}
	entry.notifyAllLocked()
}

// GetJob returns a job detail snapshot with output starting at offset.
func (b *Broker) GetJob(projectID, jobID string, offset int) (JobDetail, error) {
	b.mu.Lock()
	entry, ok := b.jobs[jobID]
	b.mu.Unlock()
	if !ok {
		return JobDetail{}, ErrJobNotFound
	}
	entry.mu.Lock()
	defer entry.mu.Unlock()
	if entry.record.ProjectID != projectID {
		return JobDetail{}, ErrJobNotFound
	}
	all := entry.output.String()
	if offset < 0 || offset > len(all) {
		offset = len(all)
	}
	return JobDetail{
		Job:        entry.record,
		Output:     all[offset:],
		NextOffset: len(all),
		Done:       entry.record.Status != "running",
	}, nil
}

// ListJobs returns recent jobs for a project, newest first.
func (b *Broker) ListJobs(projectID string, limit int) []JobRecord {
	if limit <= 0 || limit > maxJobsPerProject {
		limit = 20
	}
	b.mu.Lock()
	ids := append([]string(nil), b.byProj[projectID]...)
	entries := make([]*jobEntry, 0, len(ids))
	for i := len(ids) - 1; i >= 0 && len(entries) < limit; i-- {
		if e, ok := b.jobs[ids[i]]; ok {
			entries = append(entries, e)
		}
	}
	b.mu.Unlock()

	out := make([]JobRecord, 0, len(entries))
	for _, e := range entries {
		e.mu.Lock()
		out = append(out, e.record)
		e.mu.Unlock()
	}
	return out
}

// CancelJob cancels a running job in projectID if caller is owner or the job's actor.
func (b *Broker) CancelJob(projectID, jobID, callerActorID string, isOwner bool) (JobRecord, error) {
	b.mu.Lock()
	entry, ok := b.jobs[jobID]
	b.mu.Unlock()
	if !ok {
		return JobRecord{}, ErrJobNotFound
	}
	entry.mu.Lock()
	if entry.record.ProjectID != projectID {
		entry.mu.Unlock()
		return JobRecord{}, ErrJobNotFound
	}
	if !isOwner && entry.record.Actor != callerActorID {
		entry.mu.Unlock()
		return JobRecord{}, fmt.Errorf("%w: cannot cancel job owned by another actor", ErrPolicyDenied)
	}
	cancel := entry.cancel
	rec := entry.record
	entry.mu.Unlock()
	if rec.Status == "running" && cancel != nil {
		cancel()
	}
	return rec, nil
}

// CancelByGrant cancels all active jobs launched under grantID.
func (b *Broker) CancelByGrant(grantID string) {
	if strings.TrimSpace(grantID) == "" {
		return
	}
	b.mu.Lock()
	var toCancel []*jobEntry
	for _, e := range b.jobs {
		e.mu.Lock()
		if e.record.GrantID == grantID && e.record.Status == "running" {
			toCancel = append(toCancel, e)
		}
		e.mu.Unlock()
	}
	b.mu.Unlock()
	for _, e := range toCancel {
		e.mu.Lock()
		if e.cancel != nil {
			e.cancel()
		}
		e.mu.Unlock()
	}
}

// SubscribeJobOutput registers a channel notified whenever new output or completion arrives.
func (b *Broker) SubscribeJobOutput(projectID, jobID string) (chan struct{}, func(), error) {
	b.mu.Lock()
	entry, ok := b.jobs[jobID]
	b.mu.Unlock()
	if !ok {
		return nil, nil, ErrJobNotFound
	}
	entry.mu.Lock()
	defer entry.mu.Unlock()
	if entry.record.ProjectID != projectID {
		return nil, nil, ErrJobNotFound
	}
	ch := make(chan struct{}, 8)
	entry.subscribers[ch] = struct{}{}
	unsub := func() {
		entry.mu.Lock()
		delete(entry.subscribers, ch)
		entry.mu.Unlock()
	}
	return ch, unsub, nil
}

// EvictProjectCache removes disposable per-project caches if no job or LSP holds a lease.
func (b *Broker) EvictProjectCache(projectID string) error {
	return b.caches.Evict(projectID)
}

// Shutdown cancels all running jobs and waits for process-tree and workspace cleanup.
func (b *Broker) Shutdown() {
	b.mu.Lock()
	for _, e := range b.jobs {
		e.mu.Lock()
		if e.record.Status == "running" && e.cancel != nil {
			e.cancel()
		}
		e.mu.Unlock()
	}
	b.mu.Unlock()
	b.wg.Wait()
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
	pathVal := strings.Join(append(binDirs, "/usr/local/bin", "/usr/bin", "/bin"), ":")

	base := []string{
		"PATH=" + pathVal,
		"HOME=" + homeDir,
		"TMPDIR=" + tmpDir,
		"LANG=C.UTF-8",
		"GOCACHE=" + filepath.Join(cacheDir, "go-build"),
		"GOMODCACHE=" + filepath.Join(cacheDir, "go-mod"),
		"GOPATH=" + filepath.Join(cacheDir, "gopath"),
		"GOPROXY=off",
		"GOSUMDB=off",
		"CARGO_HOME=" + filepath.Join(cacheDir, "cargo"),
		"CARGO_NET_OFFLINE=true",
		"CARGO_TARGET_DIR=" + filepath.Join(cacheDir, "cargo-target"),
		"CARGO_INCREMENTAL=0",
		"npm_config_cache=" + filepath.Join(cacheDir, "npm"),
		"npm_config_offline=true",
		"npm_config_ignore_scripts=true",
	}
	return sandboxd.BuildWorkloadEnv(base, nil, memMB)
}
