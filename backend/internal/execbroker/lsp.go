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

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandboxd"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
)

const (
	maxLSPMessageBytes = 2 * 1024 * 1024
	lspIdleTimeout     = 5 * time.Minute
	maxLSPCompletions  = 50
)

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
	key        string
	projectID  string
	language   string
	serverName string
	revision   int64
	workDir    string
	cacheDir   string

	cmd     *exec.Cmd
	cancel  context.CancelFunc
	stdin   io.WriteCloser
	cleanup func()

	writeMu sync.Mutex
	nextID  atomic.Int64

	mu       sync.Mutex
	closed   bool
	lastUsed time.Time
	docs     map[string]int
	pending  map[int64]chan json.RawMessage
	diags    map[string][]LSPDiagnostic
	diagWait map[string][]chan struct{}
}

// LSPManager supervises project-scoped sandboxed language servers.
type LSPManager struct {
	src      *sourcefiles.Service
	workRoot string

	mu       sync.Mutex
	sessions map[string]*lspSession
	stopCh   chan struct{}
	wg       sync.WaitGroup
}

// NewLSPManager creates an LSPManager with background idle cleanup.
func NewLSPManager(src *sourcefiles.Service, workRoot string) *LSPManager {
	m := &LSPManager{
		src:      src,
		workRoot: workRoot,
		sessions: make(map[string]*lspSession),
		stopCh:   make(chan struct{}),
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
	for _, lang := range []string{"go", "rust", "typescript"} {
		if _, ok := m.sessions[projectID+":"+lang]; ok {
			activeLangs[lang] = true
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

// Shutdown terminates all LSP sessions and stops the idle reaper.
func (m *LSPManager) Shutdown() {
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

func (m *LSPManager) getOrStartSession(ctx context.Context, projectID, language string) (*lspSession, error) {
	spec, ok := lspSpecs[strings.ToLower(strings.TrimSpace(language))]
	if !ok {
		return nil, fmt.Errorf("%w: unsupported language %q", ErrLSPUnavailable, language)
	}
	if m.src == nil {
		return nil, errors.New("canonical source service is not configured")
	}

	tree, err := m.src.Tree(ctx, projectID)
	if err != nil {
		return nil, err
	}

	key := projectID + ":" + spec.language
	m.mu.Lock()
	existing := m.sessions[key]
	if existing != nil {
		existing.mu.Lock()
		isStale := existing.closed || existing.revision != tree.Revision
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
	} else {
		m.mu.Unlock()
	}

	caps := DiscoverCapabilities()
	if !caps.StrictReady {
		return nil, fmt.Errorf("%w: %s", ErrSandboxBlocked, caps.Sandbox.BlockedReason)
	}
	lspProbe, ok := caps.LSPs[spec.serverName]
	if !ok || lspProbe.Status != StatusSupported || lspProbe.BinaryPath == "" {
		reason := "not found"
		if ok && lspProbe.Reason != "" {
			reason = lspProbe.Reason
		}
		return nil, fmt.Errorf("%w: %s (%s)", ErrLSPUnavailable, spec.serverName, reason)
	}

	workDir := filepath.Join(m.workRoot, "lsp", projectID+"-"+spec.language)
	_ = os.RemoveAll(workDir)
	if err := os.MkdirAll(workDir, 0o700); err != nil {
		return nil, err
	}
	cacheDir := filepath.Join(m.workRoot, "caches", projectID)
	if err := os.MkdirAll(cacheDir, 0o700); err != nil {
		_ = os.RemoveAll(workDir)
		return nil, err
	}

	rev, _, err := checkoutToWorkDir(ctx, m.src, projectID, workDir)
	if err != nil {
		_ = os.RemoveAll(workDir)
		return nil, err
	}
	homeDir, tmpDir, err := sandboxd.PrepareWorkloadDirs(workDir)
	if err != nil {
		_ = os.RemoveAll(workDir)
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
		_ = os.RemoveAll(workDir)
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		sessCancel()
		_ = os.RemoveAll(workDir)
		return nil, err
	}

	cleanup, sbErr := sandboxd.PrepareIsolatedWorkload("lsp-"+key, workDir, cmd, sandboxd.SandboxOptions{
		ExtraReadPaths: combinedProbe.ReadOnlyPaths,
		TmpDir:         cacheDir,
		IsolateNet:     true,
		Limits:         limits,
	})
	if sbErr != nil {
		sessCancel()
		_ = os.RemoveAll(workDir)
		return nil, sbErr
	}
	if err := cmd.Start(); err != nil {
		cleanup()
		sessCancel()
		_ = os.RemoveAll(workDir)
		return nil, err
	}

	sess := &lspSession{
		key:        key,
		projectID:  projectID,
		language:   spec.language,
		serverName: spec.serverName,
		revision:   rev,
		workDir:    workDir,
		cacheDir:   cacheDir,
		cmd:        cmd,
		cancel:     sessCancel,
		stdin:      stdin,
		cleanup:    cleanup,
		lastUsed:   time.Now(),
		docs:       make(map[string]int),
		pending:    make(map[int64]chan json.RawMessage),
		diags:      make(map[string][]LSPDiagnostic),
		diagWait:   make(map[string][]chan struct{}),
	}
	go sess.readLoop(stdout)

	initParams := map[string]any{
		"processId": nil,
		"rootUri":   "file://" + filepath.ToSlash(workDir),
		"capabilities": map[string]any{
			"textDocument": map[string]any{
				"publishDiagnostics": map[string]any{},
				"hover":              map[string]any{"contentFormat": []string{"markdown", "plaintext"}},
				"completion":         map[string]any{"completionItem": map[string]any{"snippetSupport": false}},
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
	m.sessions[key] = sess
	m.mu.Unlock()
	return sess, nil
}

// Diagnostics synchronizes a document buffer and returns sanitized diagnostics for relPath.
func (m *LSPManager) Diagnostics(ctx context.Context, projectID, language, relPath, content string) ([]LSPDiagnostic, error) {
	clean, err := sourcefiles.CleanRelativePath(relPath)
	if err != nil {
		return nil, err
	}
	sess, err := m.getOrStartSession(ctx, projectID, language)
	if err != nil {
		return nil, err
	}
	waitCh := sess.registerDiagWaiter(clean)
	if err := sess.syncDocument(clean, content); err != nil {
		return nil, err
	}
	select {
	case <-waitCh:
	case <-time.After(1500 * time.Millisecond):
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	return sess.getDiagnostics(clean), nil
}

// Hover returns hover documentation for (line, col) in relPath.
func (m *LSPManager) Hover(ctx context.Context, projectID, language, relPath, content string, line, col int) (LSPHoverResult, error) {
	clean, err := sourcefiles.CleanRelativePath(relPath)
	if err != nil {
		return LSPHoverResult{}, err
	}
	sess, err := m.getOrStartSession(ctx, projectID, language)
	if err != nil {
		return LSPHoverResult{}, err
	}
	if err := sess.syncDocument(clean, content); err != nil {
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
func (m *LSPManager) Completion(ctx context.Context, projectID, language, relPath, content string, line, col int) ([]LSPCompletionItem, error) {
	clean, err := sourcefiles.CleanRelativePath(relPath)
	if err != nil {
		return nil, err
	}
	sess, err := m.getOrStartSession(ctx, projectID, language)
	if err != nil {
		return nil, err
	}
	if err := sess.syncDocument(clean, content); err != nil {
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

func (s *lspSession) docURI(cleanRel string) string {
	return "file://" + filepath.ToSlash(filepath.Join(s.workDir, filepath.FromSlash(cleanRel)))
}

func (s *lspSession) sanitizeText(in string) string {
	out := strings.ReplaceAll(in, s.workDir, "/workspace")
	out = strings.ReplaceAll(out, s.cacheDir, "/cache")
	return out
}

func (s *lspSession) syncDocument(cleanRel, content string) error {
	s.mu.Lock()
	s.lastUsed = time.Now()
	ver, opened := s.docs[cleanRel]
	ver++
	s.docs[cleanRel] = ver
	s.mu.Unlock()

	if !opened {
		return s.notify("textDocument/didOpen", map[string]any{
			"textDocument": map[string]any{
				"uri":        s.docURI(cleanRel),
				"languageId": s.language,
				"version":    ver,
				"text":       content,
			},
		})
	}
	return s.notify("textDocument/didChange", map[string]any{
		"textDocument": map[string]any{
			"uri":     s.docURI(cleanRel),
			"version": ver,
		},
		"contentChanges": []map[string]any{{"text": content}},
	})
}

func (s *lspSession) registerDiagWaiter(cleanRel string) chan struct{} {
	ch := make(chan struct{}, 1)
	s.mu.Lock()
	s.diagWait[cleanRel] = append(s.diagWait[cleanRel], ch)
	s.mu.Unlock()
	return ch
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
