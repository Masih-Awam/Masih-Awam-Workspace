package execbroker

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandboxd"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
)

const (
	maxLSPMessageBytes       = 2 * 1024 * 1024
	lspIdleTimeout           = 5 * time.Minute
	maxLSPCompletions        = 50
	maxConcurrentLSPStartups = 2
	maxActiveLSPSessions     = 6
	maxOpenDocsPerSession    = 32
	maxPendingRPCs           = 32
)

var ErrDiagnosticsTimeout = errors.New("LSP diagnostics timed out before fresh buffer results arrived")

// LSPServerStatus describes availability and runtime state for one language server.
type LSPServerStatus struct {
	Language string `json:"language"`
	Server   string `json:"server"`
	Status   string `json:"status"` // "supported" | "unavailable" | "blocked"
	Version  string `json:"version,omitempty"`
	Active   bool   `json:"active"`
	Reason   string `json:"reason,omitempty"`
	Evidence string `json:"evidence,omitempty"`
}

// LSPDiagnostic is a sanitized editor diagnostic bound to a project-relative path.
type LSPDiagnostic struct {
	Path     string `json:"path"`
	Line     int    `json:"line"`
	Col      int    `json:"col"`
	EndLine  int    `json:"endLine"`
	EndCol   int    `json:"endCol"`
	Severity string `json:"severity"` // "error" | "warning" | "info" | "hint"
	Message  string `json:"message"`
	Source   string `json:"source,omitempty"`
}

// LSPHoverResult holds sanitized markdown/plaintext hover documentation.
type LSPHoverResult struct {
	Found    bool   `json:"found"`
	Contents string `json:"contents,omitempty"`
}

// LSPCompletionItem represents one bounded autocomplete suggestion.
type LSPCompletionItem struct {
	Label  string `json:"label"`
	Kind   string `json:"kind,omitempty"`
	Detail string `json:"detail,omitempty"`
}

// LSPLocation represents a sanitized project-relative navigation target.
type LSPLocation struct {
	Path string `json:"path"`
	Line int    `json:"line"`
	Col  int    `json:"col"`
}

type lspServerSpec struct {
	language   string
	serverName string
	args       []string
	companion  string
}

var lspSpecs = map[string]lspServerSpec{
	"go":         {language: "go", serverName: "gopls", args: []string{"serve"}, companion: "go"},
	"rust":       {language: "rust", serverName: "rust-analyzer", companion: "cargo"},
	"typescript": {language: "typescript", serverName: "typescript-language-server", args: []string{"--stdio"}, companion: "node"},
}

type lspSession struct {
	key            string
	actorID        string
	credentialID   string
	projectID      string
	language       string
	serverName     string
	component      string
	grantID        string
	grantExpiresAt time.Time
	revision       int64
	treeDigest     string
	trustIdentity  string
	workDir        string
	cacheDir       string
	cacheRelease   func()
	leaseRelease   func()
	expiryTimer    *time.Timer
	onClose        func()

	cmd     *exec.Cmd
	cancel  context.CancelFunc
	stdin   io.WriteCloser
	cleanup func()

	writeMu sync.Mutex
	nextID  atomic.Int64

	mu           sync.Mutex
	closed       bool
	lastUsed     time.Time
	docs         map[string]int
	docOrder     []string
	docSeq       map[string]int
	pending      map[int64]chan rpcResponse
	diags        map[string][]LSPDiagnostic
	diagVersions map[string]int
	diagSeqs     map[string]int
	diagWait     map[string][]diagWaiter
}

type diagWaiter struct {
	minVersion int
	minSeq     int
	ch         chan error
}

// LSPManager supervises project- and actor-scoped sandboxed language servers.
type LSPManager struct {
	src              *sourcefiles.Service
	workRoot         string
	caches           *CacheCoordinator
	grants           *GrantStore
	activeQuotaBytes int64

	mu            sync.Mutex
	sessions      map[string]*lspSession
	startingCount int
	startingKeys  map[string]bool
	shuttingDown  bool
	stopCh        chan struct{}
	wg            sync.WaitGroup
}

// NewLSPManager creates an LSPManager with background idle cleanup and shared cache coordination.
func NewLSPManager(src *sourcefiles.Service, workRoot string, caches *CacheCoordinator) *LSPManager {
	if caches == nil {
		caches = NewCacheCoordinator(workRoot)
	}
	m := &LSPManager{
		src:              src,
		workRoot:         workRoot,
		caches:           caches,
		activeQuotaBytes: defaultActiveQuotaBytes,
		sessions:         make(map[string]*lspSession),
		startingKeys:     make(map[string]bool),
		stopCh:           make(chan struct{}),
	}
	m.wg.Add(1)
	go m.reapIdleLoop()
	return m
}

// SetGrants attaches a GrantStore for end-to-end grant admission and expiry/revocation binding.
func (m *LSPManager) SetGrants(gs *GrantStore) {
	m.mu.Lock()
	m.grants = gs
	m.mu.Unlock()
}

// SetActiveQuotaBytesForTest overrides the kernel tmpfs active writable quota in tests.
func (m *LSPManager) SetActiveQuotaBytesForTest(n int64) {
	m.mu.Lock()
	m.activeQuotaBytes = n
	m.mu.Unlock()
}

func (m *LSPManager) reapIdleLoop() {
	defer m.wg.Done()
	t := time.NewTicker(30 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-m.stopCh:
			return
		case <-t.C:
			var stale []*lspSession
			now := time.Now()
			m.mu.Lock()
			for k, s := range m.sessions {
				s.mu.Lock()
				idle := now.Sub(s.lastUsed) > lspIdleTimeout
				s.mu.Unlock()
				if idle {
					stale = append(stale, s)
					delete(m.sessions, k)
				}
			}
			m.mu.Unlock()
			for _, s := range stale {
				s.close()
			}
		}
	}
}

// Status reports real availability and active session state for Go, Rust, and TypeScript LSPs.
func (m *LSPManager) Status(projectID string) []LSPServerStatus {
	caps := DiscoverCapabilitiesStatus()
	m.mu.Lock()
	activeLangs := map[string]bool{}
	for _, s := range m.sessions {
		if s.projectID == projectID {
			activeLangs[s.language] = true
		}
	}
	m.mu.Unlock()

	out := make([]LSPServerStatus, 0, 3)
	for _, lang := range []string{"go", "rust", "typescript"} {
		spec := lspSpecs[lang]
		probe := caps.LSPs[spec.serverName]
		status := probe.Status
		reason := probe.Reason
		if !caps.StrictReady {
			status = StatusBlocked
			reason = "strict OS sandbox unavailable: " + caps.Sandbox.BlockedReason
		}
		out = append(out, LSPServerStatus{
			Language: lang,
			Server:   spec.serverName,
			Status:   status,
			Version:  probe.Version,
			Active:   activeLangs[lang],
			Reason:   reason,
			Evidence: probe.Evidence,
		})
	}
	return out
}

// CloseProject terminates all active LSP sessions for projectID.
func (m *LSPManager) CloseProject(projectID string) {
	var toClose []*lspSession
	m.mu.Lock()
	for k, s := range m.sessions {
		if s.projectID == projectID {
			toClose = append(toClose, s)
			delete(m.sessions, k)
		}
	}
	m.mu.Unlock()
	for _, s := range toClose {
		s.close()
	}
}

// CloseByGrant terminates all active LSP sessions bound to grantID.
func (m *LSPManager) CloseByGrant(grantID string) {
	if strings.TrimSpace(grantID) == "" {
		return
	}
	var toClose []*lspSession
	m.mu.Lock()
	for k, s := range m.sessions {
		if s.grantID == grantID {
			toClose = append(toClose, s)
			delete(m.sessions, k)
		}
	}
	m.mu.Unlock()
	for _, s := range toClose {
		s.close()
	}
}

// Shutdown terminates all LSP sessions and stops the idle reaper.
func (m *LSPManager) Shutdown() {
	m.mu.Lock()
	m.shuttingDown = true
	m.mu.Unlock()

	select {
	case <-m.stopCh:
	default:
		close(m.stopCh)
	}
	m.wg.Wait()
	m.mu.Lock()
	var all []*lspSession
	for k, s := range m.sessions {
		all = append(all, s)
		delete(m.sessions, k)
	}
	m.mu.Unlock()
	for _, s := range all {
		s.close()
	}
}

func (m *LSPManager) getOrStartSession(ctx context.Context, actorID, credID, projectID, language, grantID string, isOwner bool) (*lspSession, error) {
	return m.getOrStartSessionAt(ctx, actorID, credID, projectID, language, grantID, isOwner, "", "")
}

func (m *LSPManager) getOrStartSessionAt(ctx context.Context, actorID, credID, projectID, language, grantID string, isOwner bool, relPath, requestedComponent string) (*lspSession, error) {
	spec, ok := lspSpecs[strings.ToLower(strings.TrimSpace(language))]
	if !ok {
		return nil, fmt.Errorf("%w: unsupported language %q", ErrLSPUnavailable, language)
	}
	if m.src == nil {
		return nil, errors.New("canonical source service is not configured")
	}
	if strings.TrimSpace(actorID) == "" {
		actorID = "owner"
	}

	tree, err := m.src.Tree(ctx, projectID)
	if err != nil {
		return nil, err
	}
	snap, err := m.src.DiscoverWorkspace(ctx, projectID, sourcefiles.WorkspaceDiscoverRequest{Revision: tree.Revision})
	if err != nil {
		return nil, err
	}
	proj := snap.Project
	if spec.language == "go" {
		if gwErr := validateGoWorkspacePolicy(proj); gwErr != nil {
			return nil, gwErr
		}
	}
	component, err := resolveLSPComponent(proj, spec.language, relPath, requestedComponent)
	if err != nil {
		return nil, err
	}

	key := actorID + ":" + credID + ":" + projectID + ":" + spec.language
	if component.TaskWorkDir != "" {
		key += ":" + component.ID
	}
	currentTrustIdentity := lspTrustIdentity(spec)
	m.mu.Lock()
	if m.shuttingDown {
		m.mu.Unlock()
		return nil, errors.New("LSP manager is shutting down")
	}
	existing := m.sessions[key]
	if existing != nil {
		existing.mu.Lock()
		isStale := existing.closed || existing.revision != tree.Revision || existing.treeDigest != tree.TreeDigest ||
			existing.trustIdentity != currentTrustIdentity
		if !isStale && !isOwner {
			if existing.grantID == "" || (grantID != "" && existing.grantID != grantID) || (!existing.grantExpiresAt.IsZero() && !time.Now().UTC().Before(existing.grantExpiresAt)) {
				isStale = true
			}
		}
		if !isStale {
			existing.lastUsed = time.Now()
		}
		existing.mu.Unlock()
		if !isStale && !isOwner {
			m.mu.Unlock()
			if m.grants == nil {
				existing.close()
				m.mu.Lock()
				delete(m.sessions, key)
				m.mu.Unlock()
				return nil, fmt.Errorf("%w: grant store is not configured", ErrPolicyDenied)
			}
			if _, aErr := m.grants.Authorize(ctx, AuthorizeGrantRequest{
				GrantID:           existing.grantID,
				ActorID:           actorID,
				CredentialID:      credID,
				ProjectID:         projectID,
				Capability:        CapabilitySandboxDev,
				TaskID:            "lsp",
				ExecutionLocation: ExecutionModeWorkspaceSandbox,
				Revision:          tree.Revision,
				TreeDigest:        tree.TreeDigest,
				Component:         component.ID,
			}); aErr != nil {
				m.mu.Lock()
				if m.sessions[key] == existing {
					delete(m.sessions, key)
				}
				m.mu.Unlock()
				existing.close()
				return nil, aErr
			}
			return existing, nil
		}
		if !isStale {
			m.mu.Unlock()
			return existing, nil
		}
		delete(m.sessions, key)
		m.mu.Unlock()
		existing.close()
		m.mu.Lock()
	}
	if m.shuttingDown {
		m.mu.Unlock()
		return nil, errors.New("LSP manager is shutting down")
	}
	if m.startingKeys[key] || m.startingCount >= maxConcurrentLSPStartups || len(m.sessions)+m.startingCount >= maxActiveLSPSessions {
		m.mu.Unlock()
		return nil, ErrConcurrencyLimit
	}
	m.startingKeys[key] = true
	m.startingCount++
	m.mu.Unlock()

	var startOnce sync.Once
	releaseStartup := func() {
		startOnce.Do(func() {
			m.mu.Lock()
			delete(m.startingKeys, key)
			if m.startingCount > 0 {
				m.startingCount--
			}
			m.mu.Unlock()
		})
	}
	defer releaseStartup()

	caps := DiscoverCapabilities()
	lspProbe, err := VerifyTrustedAdmission(caps, spec.serverName, true)
	if err != nil {
		return nil, err
	}
	compProbe, err := VerifyTrustedAdmission(caps, spec.companion, false)
	if err != nil {
		return nil, err
	}
	if err := m.caches.CheckQuota(projectID); err != nil {
		return nil, err
	}

	cacheRelease := m.caches.Acquire(projectID)
	workDir := filepath.Join(m.workRoot, "lsp", uuid.NewString()[:12])
	failCleanup := func() {
		cacheRelease()
		_ = os.RemoveAll(workDir)
	}
	if err := os.MkdirAll(workDir, 0o700); err != nil {
		failCleanup()
		return nil, err
	}
	cacheDir := filepath.Join(m.workRoot, "caches", projectID)
	if err := os.MkdirAll(cacheDir, 0o700); err != nil {
		failCleanup()
		return nil, err
	}

	rev, digest, err := checkoutToWorkDir(ctx, m.src, projectID, workDir)
	if err != nil {
		failCleanup()
		return nil, err
	}
	taskDir := workDir
	if component.TaskWorkDir != "" {
		taskDir, err = componentWorkDir(workDir, component)
		if err != nil {
			failCleanup()
			return nil, err
		}
	}
	if err := enforceLSPWorkspacePolicy(spec.language, taskDir); err != nil {
		failCleanup()
		return nil, err
	}
	if taskDir != workDir {
		if err := enforceLSPWorkspacePolicy(spec.language, workDir); err != nil {
			failCleanup()
			return nil, err
		}
	}

	m.mu.Lock()
	gs := m.grants
	activeQuota := m.activeQuotaBytes
	m.mu.Unlock()

	var lease *AdmissionLease
	leaseRelease := func() {}
	gid := strings.TrimSpace(grantID)
	if !isOwner || gid != "" {
		if gs == nil {
			failCleanup()
			return nil, fmt.Errorf("%w: grant store is not configured", ErrPolicyDenied)
		}
		var aErr error
		lease, aErr = gs.AcquireAdmission(ctx, AuthorizeGrantRequest{
			GrantID:           gid,
			ActorID:           actorID,
			CredentialID:      credID,
			ProjectID:         projectID,
			Capability:        CapabilitySandboxDev,
			TaskID:            "lsp",
			ExecutionLocation: ExecutionModeWorkspaceSandbox,
			Revision:          rev,
			TreeDigest:        digest,
			Component:         component.ID,
		})
		if aErr != nil {
			failCleanup()
			return nil, aErr
		}
		gid = lease.Grant.ID
	}
	if strict, reason := StrictExecutionReady(caps.Sandbox); !strict {
		failCleanup()
		return nil, fmt.Errorf("%w: %s", ErrSandboxBlocked, reason)
	}

	combinedProbe := lspProbe
	combinedProbe.ReadOnlyPaths = mergeUniqueStrings(combinedProbe.ReadOnlyPaths, compProbe.ReadOnlyPaths)
	combinedProbe.BinDirs = mergeUniqueStrings(combinedProbe.BinDirs, compProbe.BinDirs)
	combinedProbe.Env = mergeProbeEnv(combinedProbe.Env, compProbe.Env)

	limits := sandboxd.DefaultRuntimeLimits()
	sessCtx, sessCancel := context.WithCancel(context.Background())
	if lease != nil {
		var bErr error
		leaseRelease, bErr = lease.BindCancel(sessCancel)
		if bErr != nil {
			sessCancel()
			failCleanup()
			return nil, bErr
		}
	}

	lspArgs := append(append([]string(nil), lspProbe.BinaryArgs...), spec.args...)
	cmd := exec.CommandContext(sessCtx, lspProbe.BinaryPath, lspArgs...)
	cmd.Dir = taskDir
	baseLSPEnv := buildSanitizedToolEnv(combinedProbe, sandboxd.SandboxHomeDir(workDir), sandboxd.SandboxTmpDir(workDir), sandboxd.SandboxScratchRoot(workDir), limits.MemoryMB)
	cmd.Env = appendToolEnv(baseLSPEnv, workspaceEnv(proj, component, workDir, taskDir))

	stdin, err := cmd.StdinPipe()
	if err != nil {
		leaseRelease()
		sessCancel()
		failCleanup()
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		leaseRelease()
		sessCancel()
		failCleanup()
		return nil, err
	}

	cleanup, sbErr := sandboxd.PrepareIsolatedWorkload("lsp-"+key, workDir, cmd, sandboxd.SandboxOptions{
		ExtraReadPaths:   combinedProbe.ReadOnlyPaths,
		ReadOnlyWorkDir:  true,
		TmpfsSizeBytes:   activeQuota,
		QuotaScratchDirs: sandboxQuotaDirs,
		IsolateNet:       true,
		Limits:           limits,
		Driver:           caps.Sandbox.ActiveDriver,
	})
	if sbErr != nil {
		leaseRelease()
		sessCancel()
		failCleanup()
		return nil, sbErr
	}
	if err := cmd.Start(); err != nil {
		cleanup()
		leaseRelease()
		sessCancel()
		failCleanup()
		return nil, err
	}

	var grantExp time.Time
	if lease != nil {
		grantExp = lease.Deadline
	}
	sess := &lspSession{
		key:            key,
		actorID:        actorID,
		credentialID:   credID,
		projectID:      projectID,
		language:       spec.language,
		serverName:     spec.serverName,
		component:      component.ID,
		grantID:        gid,
		grantExpiresAt: grantExp,
		revision:       rev,
		treeDigest:     digest,
		trustIdentity:  currentTrustIdentity,
		workDir:        workDir,
		cacheDir:       cacheDir,
		cacheRelease:   cacheRelease,
		leaseRelease:   leaseRelease,
		onClose: func() {
			m.caches.EnforceLimit(projectID)
		},
		cmd:          cmd,
		cancel:       sessCancel,
		stdin:        stdin,
		cleanup:      cleanup,
		lastUsed:     time.Now(),
		docs:         make(map[string]int),
		docSeq:       make(map[string]int),
		pending:      make(map[int64]chan rpcResponse),
		diags:        make(map[string][]LSPDiagnostic),
		diagVersions: make(map[string]int),
		diagSeqs:     make(map[string]int),
		diagWait:     make(map[string][]diagWaiter),
	}
	go sess.readLoop(stdout)

	rootURI := "file://" + filepath.ToSlash(taskDir)
	initParams := map[string]any{
		"processId": nil,
		"rootUri":   rootURI,
		"rootPath":  taskDir,
		"workspaceFolders": []any{
			map[string]any{"uri": rootURI, "name": component.ID},
		},
		"initializationOptions": lspInitOptions(spec.language),
		"capabilities": map[string]any{
			"textDocument": map[string]any{
				"publishDiagnostics": map[string]any{"versionSupport": true},
				"hover":              map[string]any{"contentFormat": []string{"markdown", "plaintext"}},
				"completion":         map[string]any{"completionItem": map[string]any{"snippetSupport": false}},
				"definition":         map[string]any{},
			},
		},
	}
	initCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if _, err := sess.call(initCtx, "initialize", initParams); err != nil {
		sess.close()
		return nil, fmt.Errorf("lsp initialize %s: %w", spec.serverName, err)
	}
	if err := sess.notify("initialized", map[string]any{}); err != nil {
		sess.close()
		return nil, err
	}

	m.mu.Lock()
	if m.shuttingDown {
		m.mu.Unlock()
		sess.close()
		return nil, errors.New("LSP manager shut down during startup")
	}
	if lease != nil {
		if d := time.Until(lease.Deadline); d > 0 {
			sess.expiryTimer = time.AfterFunc(d, func() {
				m.mu.Lock()
				if m.sessions[key] == sess {
					delete(m.sessions, key)
				}
				m.mu.Unlock()
				sess.close()
			})
		} else {
			m.mu.Unlock()
			sess.close()
			return nil, fmt.Errorf("%w: grant expired during startup", ErrPolicyDenied)
		}
	}
	m.sessions[key] = sess
	m.mu.Unlock()
	return sess, nil
}

// Diagnostics synchronizes a document buffer and returns fresh, sanitized diagnostics for relPath.
func (m *LSPManager) Diagnostics(ctx context.Context, actorID, credID, projectID, language, relPath, content string, isOwner bool, grantID ...string) ([]LSPDiagnostic, error) {
	return m.DiagnosticsForComponent(ctx, actorID, credID, projectID, language, relPath, content, "", isOwner, grantID...)
}

// DiagnosticsForComponent is Diagnostics with an explicit workspace component selection.
func (m *LSPManager) DiagnosticsForComponent(ctx context.Context, actorID, credID, projectID, language, relPath, content, component string, isOwner bool, grantID ...string) ([]LSPDiagnostic, error) {
	clean, err := sourcefiles.CleanRelativePath(relPath)
	if err != nil {
		return nil, err
	}
	gid := ""
	if len(grantID) > 0 {
		gid = grantID[0]
	}
	sess, err := m.getOrStartSessionAt(ctx, actorID, credID, projectID, language, gid, isOwner, clean, component)
	if err != nil {
		return nil, err
	}
	ver, seq, err := sess.syncDocument(clean, content)
	if err != nil {
		return nil, err
	}
	waitCh := sess.registerDiagWaiter(clean, ver, seq)
	select {
	case waitErr := <-waitCh:
		if waitErr != nil {
			return nil, waitErr
		}
		return sess.getDiagnostics(clean), nil
	case <-time.After(1800 * time.Millisecond):
		sess.removeDiagWaiter(clean, waitCh)
		return nil, ErrDiagnosticsTimeout
	case <-ctx.Done():
		sess.removeDiagWaiter(clean, waitCh)
		return nil, ctx.Err()
	}
}

func (s *lspSession) getDiagnostics(cleanRel string) []LSPDiagnostic {
	s.mu.Lock()
	defer s.mu.Unlock()
	items := s.diags[cleanRel]
	if items == nil {
		return []LSPDiagnostic{}
	}
	cp := make([]LSPDiagnostic, len(items))
	copy(cp, items)
	return cp
}

func (s *lspSession) close() {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.closed = true
	for id, ch := range s.pending {
		close(ch)
		delete(s.pending, id)
	}
	for k, waiters := range s.diagWait {
		for _, w := range waiters {
			select {
			case w.ch <- errors.New("LSP session closed"):
			default:
			}
		}
		delete(s.diagWait, k)
	}
	s.mu.Unlock()
	if s.expiryTimer != nil {
		s.expiryTimer.Stop()
	}
	if s.stdin != nil {
		_ = s.stdin.Close()
	}
	if s.cancel != nil {
		s.cancel()
	}
	if s.cleanup != nil {
		s.cleanup()
	}
	if s.cmd != nil && s.cmd.Process != nil {
		_ = s.cmd.Process.Kill()
		_ = s.cmd.Wait()
	}
	_ = os.RemoveAll(s.workDir)
	if s.leaseRelease != nil {
		s.leaseRelease()
	}
	if s.cacheRelease != nil {
		s.cacheRelease()
	}
	if s.onClose != nil {
		s.onClose()
	}
}
