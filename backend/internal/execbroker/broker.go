package execbroker

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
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
	ExecutionModeAgentFirst        = "agent_first"
	ExecutionModeWorkspaceSandbox  = "workspace_sandbox"
	ProvenanceWorkspaceSandboxDev  = "WORKSPACE_SANDBOX_DEV"
	maxConcurrentPerProject        = 2
	maxConcurrentGlobal            = 4
	maxJobsPerProject              = 50
	maxOutputBytes                 = 256 * 1024
	defaultJobTimeout              = 60 * time.Second
	maxJobTimeout                  = 120 * time.Second
)

// StartJobRequest requests an explicit opt-in sandboxed execution job.
type StartJobRequest struct {
	TaskID         string `json:"taskId"`
	ExecutionMode  string `json:"executionMode"`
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

	mu     sync.Mutex
	jobs   map[string]*jobEntry
	byProj map[string][]string
	wg     sync.WaitGroup
}

// NewBroker constructs a Broker rooted at workRoot.
func NewBroker(src *sourcefiles.Service, workRoot string) *Broker {
	return &Broker{
		src:      src,
		workRoot: workRoot,
		jobs:     make(map[string]*jobEntry),
		byProj:   make(map[string][]string),
	}
}

type jobOutputWriter struct {
	entry *jobEntry
}

func (w *jobOutputWriter) Write(p []byte) (int, error) {
	w.entry.appendOutput(p)
	return len(p), nil
}

// StartJob validates policy, capabilities, lockfiles, and concurrency limits, then launches a sandboxed job.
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

	caps := DiscoverCapabilities()
	if !caps.StrictReady {
		return JobRecord{}, fmt.Errorf("%w: %s", ErrSandboxBlocked, caps.Sandbox.BlockedReason)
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

	b.mu.Lock()
	activeGlobal := 0
	activeProj := 0
	for _, entry := range b.jobs {
		entry.mu.Lock()
		running := entry.record.Status == "running"
		proj := entry.record.ProjectID
		entry.mu.Unlock()
		if running {
			activeGlobal++
			if proj == projectID {
				activeProj++
			}
		}
	}
	if activeGlobal >= maxConcurrentGlobal || activeProj >= maxConcurrentPerProject {
		b.mu.Unlock()
		return JobRecord{}, ErrConcurrencyLimit
	}
	b.mu.Unlock()

	jobID := "job-" + uuid.NewString()[:12]
	workDir := filepath.Join(b.workRoot, "jobs", projectID, jobID)
	cacheDir := filepath.Join(b.workRoot, "caches", projectID)
	if err := os.MkdirAll(workDir, 0o700); err != nil {
		return JobRecord{}, err
	}
	if err := os.MkdirAll(cacheDir, 0o700); err != nil {
		_ = os.RemoveAll(workDir)
		return JobRecord{}, err
	}

	rev, digest, err := checkoutToWorkDir(ctx, b.src, projectID, workDir)
	if err != nil {
		_ = os.RemoveAll(workDir)
		return JobRecord{}, err
	}
	for _, reqFile := range profile.RequiredFiles {
		if _, sErr := os.Stat(filepath.Join(workDir, filepath.FromSlash(reqFile))); sErr != nil {
			_ = os.RemoveAll(workDir)
			return JobRecord{}, fmt.Errorf("%w: %s is required for %s", ErrMissingLockfile, reqFile, profile.ID)
		}
	}

	homeDir, _, err := sandboxd.PrepareWorkloadDirs(workDir)
	if err != nil {
		_ = os.RemoveAll(workDir)
		return JobRecord{}, err
	}
	tmpDir := filepath.Join(cacheDir, "tmp")
	if err := os.MkdirAll(tmpDir, 0o700); err != nil {
		_ = os.RemoveAll(workDir)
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
	})
	if sbErr != nil {
		cancel()
		_ = os.RemoveAll(workDir)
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
		_ = os.RemoveAll(workDir)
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
	go b.waitJob(entry, cmd, jobCtx, cancel, cleanup)

	return rec, nil
}

func (b *Broker) waitJob(entry *jobEntry, cmd *exec.Cmd, jobCtx context.Context, cancel context.CancelFunc, cleanup func()) {
	defer b.wg.Done()
	defer func() {
		cleanup()
		cancel()
		_ = os.RemoveAll(entry.workDir)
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

// CancelJob cancels a running job in projectID.
func (b *Broker) CancelJob(projectID, jobID string) (JobRecord, error) {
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
	cancel := entry.cancel
	rec := entry.record
	entry.mu.Unlock()
	if rec.Status == "running" && cancel != nil {
		cancel()
	}
	return rec, nil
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

// EvictProjectCache removes disposable per-project dependency/build caches.
func (b *Broker) EvictProjectCache(projectID string) error {
	cacheDir := filepath.Join(b.workRoot, "caches", projectID)
	return os.RemoveAll(cacheDir)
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
	for {
		page, err := src.Checkout(ctx, projectID, sourcefiles.CheckoutRequest{
			Revision: rev,
			Cursor:   cursor,
		})
		if err != nil {
			return 0, "", err
		}
		rev = page.Revision
		digest = page.TreeDigest
		for _, f := range page.Files {
			target, jErr := sourcefiles.SafeJoin(workDir, f.Path)
			if jErr != nil {
				continue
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
			if mkErr := os.MkdirAll(filepath.Dir(target), 0o750); mkErr != nil {
				return 0, "", mkErr
			}
			if wErr := os.WriteFile(target, raw, 0o600); wErr != nil {
				return 0, "", wErr
			}
		}
		if !page.HasMore || page.NextCursor == "" {
			break
		}
		cursor = page.NextCursor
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
	rustupHome := strings.TrimSpace(os.Getenv("RUSTUP_HOME"))
	if rustupHome == "" {
		if hostHome, err := os.UserHomeDir(); err == nil {
			cand := filepath.Join(hostHome, ".rustup")
			if info, sErr := os.Stat(cand); sErr == nil && info.IsDir() {
				rustupHome = cand
			}
		}
	}
	if rustupHome != "" {
		base = append(base, "RUSTUP_HOME="+rustupHome)
	}
	if tc := strings.TrimSpace(os.Getenv("RUSTUP_TOOLCHAIN")); tc != "" {
		base = append(base, "RUSTUP_TOOLCHAIN="+tc)
	}
	return sandboxd.BuildWorkloadEnv(base, nil, memMB)
}
