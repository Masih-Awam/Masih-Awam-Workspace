package execbroker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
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
	key          string
	actorID      string
	projectID    string
	language     string
	serverName   string
	grantID      string
	revision     int64
	treeDigest   string
	workDir      string
	cacheDir     string
	cacheRelease func()
	onClose      func()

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
	src      *sourcefiles.Service
	workRoot string
	caches   *CacheCoordinator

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
		src:          src,
		workRoot:     workRoot,
		caches:       caches,
		sessions:     make(map[string]*lspSession),
		startingKeys: make(map[string]bool),
		stopCh:       make(chan struct{}),
	}
	m.wg.Add(1)
	go m.reapIdleLoop()
	return m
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
	caps := DiscoverCapabilities()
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

func (m *LSPManager) getOrStartSession(ctx context.Context, actorID, projectID, language, grantID string) (*lspSession, error) {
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

	key := actorID + ":" + projectID + ":" + spec.language
	m.mu.Lock()
	if m.shuttingDown {
		m.mu.Unlock()
		return nil, errors.New("LSP manager is shutting down")
	}
	existing := m.sessions[key]
	if existing != nil {
		existing.mu.Lock()
		isStale := existing.closed || existing.revision != tree.Revision || existing.treeDigest != tree.TreeDigest
		if !isStale {
			existing.lastUsed = time.Now()
		}
		existing.mu.Unlock()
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
	if strict, reason := StrictExecutionReady(caps.Sandbox); !strict {
		return nil, fmt.Errorf("%w: %s", ErrSandboxBlocked, reason)
	}
	lspProbe, ok := caps.LSPs[spec.serverName]
	if !ok || lspProbe.Status != StatusSupported || lspProbe.BinaryPath == "" {
		reason := "not found"
		if ok && lspProbe.Reason != "" {
			reason = lspProbe.Reason
		}
		return nil, fmt.Errorf("%w: %s (%s)", ErrLSPUnavailable, spec.serverName, reason)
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
	if err := enforceLSPWorkspacePolicy(spec.language, workDir); err != nil {
		failCleanup()
		return nil, err
	}
	homeDir, _, err := sandboxd.PrepareWorkloadDirs(workDir)
	if err != nil {
		failCleanup()
		return nil, err
	}
	tmpDir := filepath.Join(cacheDir, "tmp")
	if err := os.MkdirAll(tmpDir, 0o700); err != nil {
		failCleanup()
		return nil, err
	}

	combinedProbe := lspProbe
	if comp, ok := caps.Toolchains[spec.companion]; ok && comp.Status == StatusSupported {
		combinedProbe.ReadOnlyPaths = mergeUniqueStrings(combinedProbe.ReadOnlyPaths, comp.ReadOnlyPaths)
	}

	limits := sandboxd.DefaultRuntimeLimits()
	sessCtx, sessCancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(sessCtx, lspProbe.BinaryPath, spec.args...)
	cmd.Dir = workDir
	cmd.Env = buildSanitizedToolEnv(combinedProbe, homeDir, tmpDir, cacheDir, limits.MemoryMB)

	stdin, err := cmd.StdinPipe()
	if err != nil {
		sessCancel()
		failCleanup()
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		sessCancel()
		failCleanup()
		return nil, err
	}

	cleanup, sbErr := sandboxd.PrepareIsolatedWorkload("lsp-"+key, workDir, cmd, sandboxd.SandboxOptions{
		ExtraReadPaths: combinedProbe.ReadOnlyPaths,
		TmpDir:         cacheDir,
		IsolateNet:     true,
		Limits:         limits,
		Driver:         caps.Sandbox.ActiveDriver,
	})
	if sbErr != nil {
		sessCancel()
		failCleanup()
		return nil, sbErr
	}
	if err := cmd.Start(); err != nil {
		cleanup()
		sessCancel()
		failCleanup()
		return nil, err
	}

	sess := &lspSession{
		key:          key,
		actorID:      actorID,
		projectID:    projectID,
		language:     spec.language,
		serverName:   spec.serverName,
		grantID:      strings.TrimSpace(grantID),
		revision:     rev,
		treeDigest:   digest,
		workDir:      workDir,
		cacheDir:     cacheDir,
		cacheRelease: cacheRelease,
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

	initParams := map[string]any{
		"processId":             nil,
		"rootUri":               "file://" + filepath.ToSlash(workDir),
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
	m.sessions[key] = sess
	m.mu.Unlock()
	return sess, nil
}

// Diagnostics synchronizes a document buffer and returns fresh, sanitized diagnostics for relPath.
func (m *LSPManager) Diagnostics(ctx context.Context, actorID, projectID, language, relPath, content string, grantID ...string) ([]LSPDiagnostic, error) {
	clean, err := sourcefiles.CleanRelativePath(relPath)
	if err != nil {
		return nil, err
	}
	gid := ""
	if len(grantID) > 0 {
		gid = grantID[0]
	}
	sess, err := m.getOrStartSession(ctx, actorID, projectID, language, gid)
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

// Hover returns hover documentation for (line, col) in relPath.
func (m *LSPManager) Hover(ctx context.Context, actorID, projectID, language, relPath, content string, line, col int) (LSPHoverResult, error) {
	clean, err := sourcefiles.CleanRelativePath(relPath)
	if err != nil {
		return LSPHoverResult{}, err
	}
	sess, err := m.getOrStartSession(ctx, actorID, projectID, language, "")
	if err != nil {
		return LSPHoverResult{}, err
	}
	if _, _, err := sess.syncDocument(clean, content); err != nil {
		return LSPHoverResult{}, err
	}
	raw, err := sess.call(ctx, "textDocument/hover", map[string]any{
		"textDocument": map[string]any{"uri": sess.docURI(clean)},
		"position":     map[string]any{"line": max(0, line), "character": max(0, col)},
	})
	if err != nil || len(raw) == 0 || string(raw) == "null" {
		return LSPHoverResult{Found: false}, err
	}
	var resp struct {
		Contents any `json:"contents"`
	}
	if json.Unmarshal(raw, &resp) != nil || resp.Contents == nil {
		return LSPHoverResult{Found: false}, nil
	}
	text := sess.sanitizeText(extractHoverText(resp.Contents))
	return LSPHoverResult{Found: text != "", Contents: text}, nil
}

// Completion returns bounded autocomplete items for (line, col) in relPath.
func (m *LSPManager) Completion(ctx context.Context, actorID, projectID, language, relPath, content string, line, col int) ([]LSPCompletionItem, error) {
	clean, err := sourcefiles.CleanRelativePath(relPath)
	if err != nil {
		return nil, err
	}
	sess, err := m.getOrStartSession(ctx, actorID, projectID, language, "")
	if err != nil {
		return nil, err
	}
	if _, _, err := sess.syncDocument(clean, content); err != nil {
		return nil, err
	}
	raw, err := sess.call(ctx, "textDocument/completion", map[string]any{
		"textDocument": map[string]any{"uri": sess.docURI(clean)},
		"position":     map[string]any{"line": max(0, line), "character": max(0, col)},
	})
	if err != nil || len(raw) == 0 || string(raw) == "null" {
		return []LSPCompletionItem{}, err
	}
	type rawItem struct {
		Label  string `json:"label"`
		Kind   int    `json:"kind"`
		Detail string `json:"detail"`
	}
	var items []rawItem
	var list struct {
		Items []rawItem `json:"items"`
	}
	if json.Unmarshal(raw, &list) == nil && len(list.Items) > 0 {
		items = list.Items
	} else {
		_ = json.Unmarshal(raw, &items)
	}
	out := make([]LSPCompletionItem, 0, min(len(items), maxLSPCompletions))
	for _, it := range items {
		if len(out) >= maxLSPCompletions {
			break
		}
		if it.Label == "" {
			continue
		}
		out = append(out, LSPCompletionItem{
			Label:  it.Label,
			Kind:   lspCompletionKindName(it.Kind),
			Detail: sess.sanitizeText(it.Detail),
		})
	}
	return out, nil
}

// Definition returns sanitized project-relative go-to-definition locations for (line, col).
func (m *LSPManager) Definition(ctx context.Context, actorID, projectID, language, relPath, content string, line, col int) ([]LSPLocation, error) {
	clean, err := sourcefiles.CleanRelativePath(relPath)
	if err != nil {
		return nil, err
	}
	sess, err := m.getOrStartSession(ctx, actorID, projectID, language, "")
	if err != nil {
		return nil, err
	}
	if _, _, err := sess.syncDocument(clean, content); err != nil {
		return nil, err
	}
	raw, err := sess.call(ctx, "textDocument/definition", map[string]any{
		"textDocument": map[string]any{"uri": sess.docURI(clean)},
		"position":     map[string]any{"line": max(0, line), "character": max(0, col)},
	})
	if err != nil || len(raw) == 0 || string(raw) == "null" {
		return []LSPLocation{}, err
	}
	return sess.parseLocations(raw), nil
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
	if s.cacheRelease != nil {
		s.cacheRelease()
	}
	if s.onClose != nil {
		s.onClose()
	}
}

func mergeUniqueStrings(a, b []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range append(append([]string(nil), a...), b...) {
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	sort.Strings(out)
	return out
}

func lspInitOptions(language string) map[string]any {
	switch language {
	case "go":
		return map[string]any{
			"allowModfileModifications":  false,
			"allowImplicitNetworkAccess": false,
		}
	case "rust":
		return map[string]any{
			"cargo": map[string]any{
				"buildScripts":         map[string]any{"enable": false},
				"loadOutDirsFromCheck": false,
			},
			"procMacro": map[string]any{"enable": false},
		}
	case "typescript":
		return map[string]any{
			"plugins": []any{},
			"preferences": map[string]any{
				"disableAutomaticTypingAcquisition": true,
			},
		}
	default:
		return map[string]any{}
	}
}

func enforceLSPWorkspacePolicy(language, workDir string) error {
	if language == "typescript" {
		raw, err := os.ReadFile(filepath.Join(workDir, "tsconfig.json"))
		if err == nil {
			clean := stripJSONCComments(string(raw))
			var cfg struct {
				CompilerOptions struct {
					Plugins []any `json:"plugins"`
				} `json:"compilerOptions"`
			}
			if json.Unmarshal([]byte(clean), &cfg) == nil && len(cfg.CompilerOptions.Plugins) > 0 {
				return fmt.Errorf("%w: TypeScript compilerOptions.plugins are denied in supervised LSP", ErrPolicyDenied)
			}
		}
	}
	return nil
}
