package execbroker

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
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
	defaultActiveQuotaBytes       = 256 * 1024 * 1024
	defaultJobTimeout             = 60 * time.Second
	maxJobTimeout                 = 120 * time.Second
)

var sandboxQuotaDirs = []string{
	"/sandbox-rw/home",
	"/sandbox-rw/tmp",
	"/sandbox-rw/go-build",
	"/sandbox-rw/go-mod",
	"/sandbox-rw/gopath",
	"/sandbox-rw/cargo",
	"/sandbox-rw/cargo-target",
	"/sandbox-rw/npm",
}

// StartJobRequest requests an explicit opt-in sandboxed execution job.
type StartJobRequest struct {
	TaskID           string `json:"taskId"`
	ExecutionMode    string `json:"executionMode"`
	GrantID          string `json:"grantId,omitempty"`
	CredentialID     string `json:"-"`
	IsOwnerSession   bool   `json:"-"`
	ExpectedRevision int64  `json:"expectedRevision,omitempty"`
	TimeoutSeconds   int    `json:"timeoutSeconds,omitempty"`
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
	CredentialID      string     `json:"credentialId,omitempty"`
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
	ArtifactIDs       []string   `json:"artifactIds,omitempty"`
}

// JobDetail returns a job record along with a bounded output slice from Offset.
type JobDetail struct {
	Job        JobRecord `json:"job"`
	Output     string    `json:"output"`
	NextOffset int       `json:"nextOffset"`
	Done       bool      `json:"done"`
}

type jobEntry struct {
	mu              sync.Mutex
	record          JobRecord
	output          bytes.Buffer
	truncated       bool
	cancel          context.CancelFunc
	subscribers     map[chan struct{}]struct{}
	workDir         string
	cacheDir        string
	declaredOutputs *DeclaredArtifactTarget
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
	src              *sourcefiles.Service
	workRoot         string
	caches           *CacheCoordinator
	grants           *GrantStore
	artifacts        *ArtifactRegistry
	mediaInputs      *MediaInputStore
	activeQuotaBytes int64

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
		src:              src,
		workRoot:         workRoot,
		caches:           NewCacheCoordinator(workRoot),
		activeQuotaBytes: defaultActiveQuotaBytes,
		activeByProj:     make(map[string]int),
		jobs:             make(map[string]*jobEntry),
		byProj:           make(map[string][]string),
	}
}

// SetGrants attaches a GrantStore for end-to-end grant admission and revocation binding.
func (b *Broker) SetGrants(gs *GrantStore) {
	b.mu.Lock()
	b.grants = gs
	b.mu.Unlock()
}

// SetArtifacts attaches an ArtifactRegistry for collecting declared Makefile outputs before workspace cleanup.
func (b *Broker) SetArtifacts(reg *ArtifactRegistry) {
	b.mu.Lock()
	b.artifacts = reg
	b.mu.Unlock()
}

// SetMediaInputs attaches a MediaInputStore for staging creator voice-overs into Makefile jobs.
func (b *Broker) SetMediaInputs(m *MediaInputStore) {
	b.mu.Lock()
	b.mediaInputs = m
	b.mu.Unlock()
}

// Artifacts returns the attached ArtifactRegistry, if configured.
func (b *Broker) Artifacts() *ArtifactRegistry {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.artifacts
}

// SetActiveQuotaBytesForTest overrides the kernel tmpfs active writable quota in tests.
func (b *Broker) SetActiveQuotaBytesForTest(n int64) {
	b.mu.Lock()
	b.activeQuotaBytes = n
	b.mu.Unlock()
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
	isMakeTask := strings.HasPrefix(req.TaskID, "make:")
	makeTarget := ""
	var profile TaskProfile
	var toolProbe ToolProbe
	var makeBin string
	var makeROPaths []string
	var makePathEnv string

	if isMakeTask {
		makeTarget = strings.TrimPrefix(req.TaskID, "make:")
		if !ValidMakeTarget(makeTarget) {
			return JobRecord{}, fmt.Errorf("%w: invalid Makefile target %q", ErrPolicyDenied, makeTarget)
		}
		caps := DiscoverCapabilities()
		if strict, reason := StrictExecutionReady(caps.Sandbox); !strict {
			return JobRecord{}, fmt.Errorf("%w: %s", ErrSandboxBlocked, reason)
		}
		var err error
		toolProbe, err = VerifyTrustedAdmission(caps, "make", false)
		if err != nil {
			return JobRecord{}, err
		}
		var mErr error
		makeBin, makeROPaths, makePathEnv, mErr = resolveMakeEnvironment(caps, toolProbe)
		if mErr != nil {
			return JobRecord{}, mErr
		}
		profile = TaskProfile{
			ID:       req.TaskID,
			Language: "make",
			Title:    "make " + makeTarget,
			Category: "make",
			Tool:     "make",
			Args:     []string{"--", makeTarget},
		}
	} else {
		var err error
		profile, err = LookupTaskProfile(req.TaskID)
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
		toolProbe, err = VerifyTrustedAdmission(caps, profile.Tool, false)
		if err != nil {
			return JobRecord{}, err
		}
	}
	if err := b.caches.CheckQuota(projectID); err != nil {
		return JobRecord{}, err
	}
	caps := DiscoverCapabilities()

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
	if req.ExpectedRevision > 0 && rev != req.ExpectedRevision {
		failCleanup()
		return JobRecord{}, fmt.Errorf("%w: checkout revision %d differs from admitted revision %d", ErrPolicyDenied, rev, req.ExpectedRevision)
	}
	var declaredOutputs *DeclaredArtifactTarget
	var timelineEnv []string
	if isMakeTask {
		_, targets, mErr := readMakefileTargetsFromDir(workDir)
		if mErr != nil {
			failCleanup()
			return JobRecord{}, mErr
		}
		if !hasMakefileTarget(targets, makeTarget) {
			failCleanup()
			return JobRecord{}, ErrUnknownTask
		}
		if pErr := enforceMakefileWorkdirPolicy(workDir); pErr != nil {
			failCleanup()
			return JobRecord{}, pErr
		}
		var dErr error
		declaredOutputs, dErr = LookupDeclaredArtifactTarget(workDir, makeTarget)
		if dErr != nil {
			failCleanup()
			return JobRecord{}, dErr
		}
		b.mu.Lock()
		mi := b.mediaInputs
		b.mu.Unlock()
		var tErr error
		timelineEnv, tErr = stageTimelineInputsForJob(mi, projectID, workDir)
		if tErr != nil {
			failCleanup()
			return JobRecord{}, tErr
		}
	} else {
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
	}

	b.mu.Lock()
	gs := b.grants
	activeQuota := b.activeQuotaBytes
	b.mu.Unlock()

	var lease *AdmissionLease
	leaseRelease := func() {}
	grantID := strings.TrimSpace(req.GrantID)
	if !req.IsOwnerSession || grantID != "" {
		if gs == nil {
			failCleanup()
			return JobRecord{}, fmt.Errorf("%w: grant store is not configured", ErrPolicyDenied)
		}
		capName := CapabilitySandboxDev
		if profile.Category == "restore" {
			capName = CapabilityDependencyRestore
		}
		var aErr error
		lease, aErr = gs.AcquireAdmission(ctx, AuthorizeGrantRequest{
			GrantID:           grantID,
			ActorID:           actor,
			CredentialID:      req.CredentialID,
			ProjectID:         projectID,
			Capability:        capName,
			TaskID:            profile.ID,
			ExecutionLocation: ExecutionModeWorkspaceSandbox,
			Revision:          rev,
			TreeDigest:        digest,
		})
		if aErr != nil {
			failCleanup()
			return JobRecord{}, aErr
		}
		grantID = lease.Grant.ID
	}

	deadline := time.Now().Add(timeout)
	if lease != nil && lease.Deadline.Before(deadline) {
		deadline = lease.Deadline
	}
	jobCtx, cancel := context.WithDeadline(context.Background(), deadline)
	if lease != nil {
		var bErr error
		leaseRelease, bErr = lease.BindCancel(cancel)
		if bErr != nil {
			cancel()
			failCleanup()
			return JobRecord{}, bErr
		}
	}

	var cmd *exec.Cmd
	limits := sandboxd.DefaultBuildLimits()
	extraReadPaths := toolProbe.ReadOnlyPaths
	readOnlyWorkDir := true
	if isMakeTask {
		cmd = exec.CommandContext(jobCtx, makeBin, "--", makeTarget)
		cmd.Dir = workDir
		extraReadPaths = makeROPaths
		readOnlyWorkDir = false
		cmd.Env = append([]string{
			"PATH=" + makePathEnv,
			"HOME=/sandbox-rw/home",
			"TMPDIR=/sandbox-rw/tmp",
			"GOCACHE=/sandbox-rw/gocache",
			"GOPATH=/sandbox-rw/gopath",
			"CARGO_HOME=/sandbox-rw/cargo",
			"npm_config_cache=/sandbox-rw/npm",
			"LANG=C.UTF-8",
		}, timelineEnv...)
	} else {
		cmd = exec.CommandContext(jobCtx, toolProbe.BinaryPath, profile.Args...)
		cmd.Dir = workDir
		cmd.Env = buildSanitizedToolEnv(toolProbe, "/sandbox-rw/home", "/sandbox-rw/tmp", "/sandbox-rw", limits.MemoryMB)
	}

	cleanup, sbErr := sandboxd.PrepareIsolatedWorkload(jobID, workDir, cmd, sandboxd.SandboxOptions{
		ExtraReadPaths:   extraReadPaths,
		ReadOnlyWorkDir:  readOnlyWorkDir,
		TmpfsSizeBytes:   activeQuota,
		QuotaScratchDirs: sandboxQuotaDirs,
		IsolateNet:       true,
		Limits:           limits,
		Driver:           caps.Sandbox.ActiveDriver,
	})
	if sbErr != nil {
		leaseRelease()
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
		GrantID:           grantID,
		CredentialID:      req.CredentialID,
		Provenance:        ProvenanceWorkspaceSandboxDev,
		TrustedForPublish: false,
		SandboxDriver:     string(caps.Sandbox.ActiveDriver),
		Actor:             actor,
		Status:            "running",
		StartedAt:         now,
	}
	entry := &jobEntry{
		record:          rec,
		cancel:          cancel,
		subscribers:     make(map[chan struct{}]struct{}),
		workDir:         workDir,
		cacheDir:        cacheDir,
		declaredOutputs: declaredOutputs,
	}

	w := &jobOutputWriter{entry: entry}
	cmd.Stdout = w
	cmd.Stderr = w

	if err := cmd.Start(); err != nil {
		cleanup()
		leaseRelease()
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
	go b.waitJob(entry, cmd, jobCtx, cancel, cleanup, leaseRelease, cacheRelease, releaseSlot)

	return rec, nil
}

func (b *Broker) waitJob(
	entry *jobEntry,
	cmd *exec.Cmd,
	jobCtx context.Context,
	cancel context.CancelFunc,
	cleanup func(),
	leaseRelease func(),
	cacheRelease func(),
	releaseSlot func(),
) {
	defer b.wg.Done()
	defer func() {
		cleanup()
		leaseRelease()
		cancel()
		_ = os.RemoveAll(entry.workDir)
		cacheRelease()
		releaseSlot()
		b.caches.EnforceLimit(entry.record.ProjectID)
	}()

	waitErr := cmd.Wait()
	finished := time.Now().UTC()

	var collectErr error
	var collectedIDs []string
	if waitErr == nil && jobCtx.Err() == nil && entry.declaredOutputs != nil {
		b.mu.Lock()
		reg := b.artifacts
		b.mu.Unlock()
		if reg == nil {
			collectErr = errors.New("artifact registry is not configured")
		} else {
			entry.mu.Lock()
			recSnapshot := entry.record
			entry.mu.Unlock()
			collectCtx, collectCancel := context.WithTimeout(jobCtx, 30*time.Second)
			collected, cErr := reg.CollectFromJob(collectCtx, recSnapshot, entry.workDir, *entry.declaredOutputs)
			collectCancel()
			if cErr != nil {
				collectErr = cErr
			} else {
				collectedIDs = make([]string, 0, len(collected))
				for _, a := range collected {
					collectedIDs = append(collectedIDs, a.ID)
				}
			}
		}
	}

	entry.mu.Lock()
	defer entry.mu.Unlock()

	entry.record.FinishedAt = &finished
	entry.record.DurationMs = finished.Sub(entry.record.StartedAt).Milliseconds()
	switch {
	case waitErr == nil && collectErr == nil && len(collectedIDs) > 0:
		entry.record.Status = "succeeded"
		entry.record.ExitCode = 0
		entry.record.ArtifactIDs = collectedIDs
	case errors.Is(jobCtx.Err(), context.DeadlineExceeded):
		entry.record.Status = "timed_out"
		entry.record.Error = "job exceeded execution time limit"
		entry.record.ExitCode = -1
	case errors.Is(jobCtx.Err(), context.Canceled):
		entry.record.Status = "canceled"
		entry.record.Error = "job canceled"
		entry.record.ExitCode = -1
	case waitErr == nil && collectErr == nil:
		entry.record.Status = "succeeded"
		entry.record.ExitCode = 0
	case waitErr == nil && collectErr != nil:
		entry.record.Status = "failed"
		entry.record.ExitCode = 0
		entry.record.Error = sanitizeWorkDirText(collectErr.Error(), entry.workDir)
	default:
		entry.record.Status = "failed"
		entry.record.Error = waitErr.Error()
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

// CancelJob cancels a running job in projectID if caller is owner or the job's actor+credential.
func (b *Broker) CancelJob(projectID, jobID, callerActorID, callerCredID string, isOwner bool) (JobRecord, error) {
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
	if !isOwner && (entry.record.Actor != callerActorID || (entry.record.CredentialID != "" && entry.record.CredentialID != callerCredID)) {
		entry.mu.Unlock()
		return JobRecord{}, fmt.Errorf("%w: cannot cancel job owned by another actor/credential", ErrPolicyDenied)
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
