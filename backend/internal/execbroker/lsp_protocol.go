package execbroker

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
)

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcResponse struct {
	Result json.RawMessage
	Err    *rpcError
}

func (s *lspSession) writeRPC(payload any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	if len(body) > maxLSPMessageBytes {
		return errors.New("LSP message exceeds maximum size")
	}
	header := fmt.Sprintf("Content-Length: %d\r\n\r\n", len(body))
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if _, err := io.WriteString(s.stdin, header); err != nil {
		return err
	}
	_, err = s.stdin.Write(body)
	return err
}

func (s *lspSession) notify(method string, params any) error {
	return s.writeRPC(map[string]any{
		"jsonrpc": "2.0",
		"method":  method,
		"params":  params,
	})
}

func (s *lspSession) call(ctx context.Context, method string, params any) (json.RawMessage, error) {
	id := s.nextID.Add(1)
	ch := make(chan rpcResponse, 1)
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil, errors.New("LSP session closed")
	}
	if len(s.pending) >= maxPendingRPCs {
		s.mu.Unlock()
		return nil, ErrConcurrencyLimit
	}
	s.pending[id] = ch
	s.mu.Unlock()

	if err := s.writeRPC(map[string]any{
		"jsonrpc": "2.0",
		"id":      id,
		"method":  method,
		"params":  params,
	}); err != nil {
		s.mu.Lock()
		delete(s.pending, id)
		s.mu.Unlock()
		return nil, err
	}

	select {
	case res, ok := <-ch:
		if !ok {
			return nil, errors.New("LSP session terminated")
		}
		if res.Err != nil {
			return nil, fmt.Errorf("lsp protocol error %d: %s", res.Err.Code, s.sanitizeText(res.Err.Message))
		}
		return res.Result, nil
	case <-ctx.Done():
		s.mu.Lock()
		delete(s.pending, id)
		s.mu.Unlock()
		return nil, ctx.Err()
	}
}

func (s *lspSession) readLoop(stdout io.Reader) {
	reader := bufio.NewReaderSize(stdout, 64*1024)
	for {
		contentLen := 0
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				s.close()
				return
			}
			line = strings.TrimRight(line, "\r\n")
			if line == "" {
				break
			}
			if strings.HasPrefix(strings.ToLower(line), "content-length:") {
				n, convErr := strconv.Atoi(strings.TrimSpace(line[len("content-length:"):]))
				if convErr == nil {
					contentLen = n
				}
			}
		}
		if contentLen <= 0 || contentLen > maxLSPMessageBytes {
			s.close()
			return
		}
		buf := make([]byte, contentLen)
		if _, err := io.ReadFull(reader, buf); err != nil {
			s.close()
			return
		}
		var msg struct {
			ID     *int64          `json:"id"`
			Method string          `json:"method"`
			Result json.RawMessage `json:"result"`
			Error  *rpcError       `json:"error"`
			Params json.RawMessage `json:"params"`
		}
		if json.Unmarshal(buf, &msg) != nil {
			continue
		}
		if msg.ID != nil {
			s.mu.Lock()
			ch := s.pending[*msg.ID]
			delete(s.pending, *msg.ID)
			s.mu.Unlock()
			if ch != nil {
				ch <- rpcResponse{Result: msg.Result, Err: msg.Error}
			}
		} else if msg.Method == "textDocument/publishDiagnostics" {
			s.handlePublishDiagnostics(msg.Params)
		}
	}
}

func (s *lspSession) handlePublishDiagnostics(raw json.RawMessage) {
	var params struct {
		URI         string `json:"uri"`
		Version     *int   `json:"version"`
		Diagnostics []struct {
			Range struct {
				Start struct {
					Line      int `json:"line"`
					Character int `json:"character"`
				} `json:"start"`
				End struct {
					Line      int `json:"line"`
					Character int `json:"character"`
				} `json:"end"`
			} `json:"range"`
			Severity int    `json:"severity"`
			Source   string `json:"source"`
			Message  string `json:"message"`
		} `json:"diagnostics"`
	}
	if json.Unmarshal(raw, &params) != nil {
		return
	}
	prefix := "file://" + filepath.ToSlash(s.workDir) + "/"
	if !strings.HasPrefix(params.URI, prefix) {
		return
	}
	relPath, err := sourcefiles.CleanRelativePath(strings.TrimPrefix(params.URI, prefix))
	if err != nil {
		return
	}
	diags := make([]LSPDiagnostic, 0, len(params.Diagnostics))
	for _, d := range params.Diagnostics {
		sev := "info"
		switch d.Severity {
		case 1:
			sev = "error"
		case 2:
			sev = "warning"
		case 4:
			sev = "hint"
		}
		diags = append(diags, LSPDiagnostic{
			Path:     relPath,
			Line:     d.Range.Start.Line,
			Col:      d.Range.Start.Character,
			EndLine:  d.Range.End.Line,
			EndCol:   d.Range.End.Character,
			Severity: sev,
			Message:  s.sanitizeText(d.Message),
			Source:   d.Source,
		})
	}
	s.mu.Lock()
	s.diags[relPath] = diags
	ver := 0
	seq := s.docSeq[relPath]
	if params.Version != nil {
		ver = *params.Version
	} else if cur, ok := s.docs[relPath]; ok {
		ver = cur
	}
	s.diagVersions[relPath] = ver
	s.diagSeqs[relPath] = seq
	var remaining []diagWaiter
	var notify []chan error
	for _, w := range s.diagWait[relPath] {
		if ver >= w.minVersion && seq >= w.minSeq {
			notify = append(notify, w.ch)
		} else {
			remaining = append(remaining, w)
		}
	}
	if len(remaining) == 0 {
		delete(s.diagWait, relPath)
	} else {
		s.diagWait[relPath] = remaining
	}
	s.mu.Unlock()
	for _, ch := range notify {
		select {
		case ch <- nil:
		default:
		}
	}
}

func (s *lspSession) parseLocations(raw json.RawMessage) []LSPLocation {
	type rawLoc struct {
		URI   string `json:"uri"`
		Range struct {
			Start struct {
				Line      int `json:"line"`
				Character int `json:"character"`
			} `json:"start"`
		} `json:"range"`
		TargetURI   string `json:"targetUri"`
		TargetRange *struct {
			Start struct {
				Line      int `json:"line"`
				Character int `json:"character"`
			} `json:"start"`
		} `json:"targetSelectionRange"`
	}
	var list []rawLoc
	if json.Unmarshal(raw, &list) != nil {
		var single rawLoc
		if json.Unmarshal(raw, &single) == nil {
			list = []rawLoc{single}
		}
	}
	prefix := "file://" + filepath.ToSlash(s.workDir) + "/"
	var out []LSPLocation
	for _, item := range list {
		uri := item.URI
		line := item.Range.Start.Line
		col := item.Range.Start.Character
		if uri == "" && item.TargetURI != "" {
			uri = item.TargetURI
			if item.TargetRange != nil {
				line = item.TargetRange.Start.Line
				col = item.TargetRange.Start.Character
			}
		}
		if !strings.HasPrefix(uri, prefix) {
			continue
		}
		relPath, err := sourcefiles.CleanRelativePath(strings.TrimPrefix(uri, prefix))
		if err != nil {
			continue
		}
		out = append(out, LSPLocation{Path: relPath, Line: line, Col: col})
	}
	if out == nil {
		return []LSPLocation{}
	}
	return out
}

func extractHoverText(v any) string {
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t)
	case map[string]any:
		if val, ok := t["value"].(string); ok {
			return strings.TrimSpace(val)
		}
	case []any:
		var parts []string
		for _, item := range t {
			if s := extractHoverText(item); s != "" {
				parts = append(parts, s)
			}
		}
		return strings.Join(parts, "\n\n")
	}
	return ""
}

func lspCompletionKindName(kind int) string {
	switch kind {
	case 2, 3, 4:
		return "function"
	case 5, 6:
		return "variable"
	case 7, 8, 22:
		return "type"
	case 9:
		return "module"
	case 14:
		return "keyword"
	default:
		return "text"
	}
}

func (s *lspSession) docURI(cleanRel string) string {
	return "file://" + filepath.ToSlash(filepath.Join(s.workDir, filepath.FromSlash(cleanRel)))
}

func (s *lspSession) sanitizeText(in string) string {
	out := strings.ReplaceAll(in, s.workDir, "/workspace")
	out = strings.ReplaceAll(out, s.cacheDir, "/cache")
	return out
}

func (s *lspSession) syncDocument(cleanRel, content string) (int, int, error) {
	var evictPath string
	s.mu.Lock()
	s.lastUsed = time.Now()
	ver, opened := s.docs[cleanRel]
	ver++
	s.docs[cleanRel] = ver
	seq := s.docSeq[cleanRel] + 1
	s.docSeq[cleanRel] = seq
	if !opened {
		s.docOrder = append(s.docOrder, cleanRel)
		if len(s.docOrder) > maxOpenDocsPerSession {
			evictPath = s.docOrder[0]
			s.docOrder = s.docOrder[1:]
			delete(s.docs, evictPath)
			delete(s.diags, evictPath)
			delete(s.diagVersions, evictPath)
			delete(s.diagSeqs, evictPath)
		}
	}
	s.mu.Unlock()

	if evictPath != "" {
		_ = s.notify("textDocument/didClose", map[string]any{
			"textDocument": map[string]any{"uri": s.docURI(evictPath)},
		})
	}
	if !opened {
		err := s.notify("textDocument/didOpen", map[string]any{
			"textDocument": map[string]any{
				"uri":        s.docURI(cleanRel),
				"languageId": s.language,
				"version":    ver,
				"text":       content,
			},
		})
		return ver, seq, err
	}
	err := s.notify("textDocument/didChange", map[string]any{
		"textDocument": map[string]any{
			"uri":     s.docURI(cleanRel),
			"version": ver,
		},
		"contentChanges": []map[string]any{{"text": content}},
	})
	return ver, seq, err
}

func (s *lspSession) registerDiagWaiter(cleanRel string, minVer, minSeq int) chan error {
	ch := make(chan error, 1)
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		ch <- errors.New("LSP session closed")
		return ch
	}
	curVer, hasVer := s.diagVersions[cleanRel]
	curSeq := s.diagSeqs[cleanRel]
	if hasVer && curVer >= minVer && curSeq >= minSeq {
		s.mu.Unlock()
		ch <- nil
		return ch
	}
	s.diagWait[cleanRel] = append(s.diagWait[cleanRel], diagWaiter{minVersion: minVer, minSeq: minSeq, ch: ch})
	s.mu.Unlock()
	return ch
}

func (s *lspSession) removeDiagWaiter(cleanRel string, ch chan error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	waiters := s.diagWait[cleanRel]
	var kept []diagWaiter
	for _, w := range waiters {
		if w.ch != ch {
			kept = append(kept, w)
		}
	}
	if len(kept) == 0 {
		delete(s.diagWait, cleanRel)
	} else {
		s.diagWait[cleanRel] = kept
	}
}

// Hover returns hover documentation for (line, col) in relPath.
func (m *LSPManager) Hover(ctx context.Context, actorID, credID, projectID, language, relPath, content string, line, col int, isOwner bool) (LSPHoverResult, error) {
	return m.HoverForComponent(ctx, actorID, credID, projectID, language, relPath, content, line, col, "", isOwner)
}

// HoverForComponent is Hover with an explicit workspace component selection.
func (m *LSPManager) HoverForComponent(ctx context.Context, actorID, credID, projectID, language, relPath, content string, line, col int, component string, isOwner bool) (LSPHoverResult, error) {
	clean, err := sourcefiles.CleanRelativePath(relPath)
	if err != nil {
		return LSPHoverResult{}, err
	}
	sess, err := m.getOrStartSessionAt(ctx, actorID, credID, projectID, language, "", isOwner, clean, component)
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
func (m *LSPManager) Completion(ctx context.Context, actorID, credID, projectID, language, relPath, content string, line, col int, isOwner bool) ([]LSPCompletionItem, error) {
	return m.CompletionForComponent(ctx, actorID, credID, projectID, language, relPath, content, line, col, "", isOwner)
}

// CompletionForComponent is Completion with an explicit workspace component selection.
func (m *LSPManager) CompletionForComponent(ctx context.Context, actorID, credID, projectID, language, relPath, content string, line, col int, component string, isOwner bool) ([]LSPCompletionItem, error) {
	clean, err := sourcefiles.CleanRelativePath(relPath)
	if err != nil {
		return nil, err
	}
	sess, err := m.getOrStartSessionAt(ctx, actorID, credID, projectID, language, "", isOwner, clean, component)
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
func (m *LSPManager) Definition(ctx context.Context, actorID, credID, projectID, language, relPath, content string, line, col int, isOwner bool) ([]LSPLocation, error) {
	return m.DefinitionForComponent(ctx, actorID, credID, projectID, language, relPath, content, line, col, "", isOwner)
}

// DefinitionForComponent is Definition with an explicit workspace component selection.
func (m *LSPManager) DefinitionForComponent(ctx context.Context, actorID, credID, projectID, language, relPath, content string, line, col int, component string, isOwner bool) ([]LSPLocation, error) {
	clean, err := sourcefiles.CleanRelativePath(relPath)
	if err != nil {
		return nil, err
	}
	sess, err := m.getOrStartSessionAt(ctx, actorID, credID, projectID, language, "", isOwner, clean, component)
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
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return nil
			}
			return err
		}
		clean := stripJSONCComments(string(raw))
		var cfg struct {
			Extends         string `json:"extends"`
			CompilerOptions struct {
				Plugins []any `json:"plugins"`
			} `json:"compilerOptions"`
			TypeAcquisition *struct {
				Enable bool `json:"enable"`
			} `json:"typeAcquisition"`
		}
		if err := json.Unmarshal([]byte(clean), &cfg); err != nil {
			return fmt.Errorf("%w: unparseable tsconfig.json rejected by conservative LSP policy", ErrPolicyDenied)
		}
		if strings.TrimSpace(cfg.Extends) != "" {
			return fmt.Errorf("%w: tsconfig.json extends is denied in supervised LSP", ErrPolicyDenied)
		}
		if len(cfg.CompilerOptions.Plugins) > 0 {
			return fmt.Errorf("%w: TypeScript compilerOptions.plugins are denied in supervised LSP", ErrPolicyDenied)
		}
		if cfg.TypeAcquisition != nil && cfg.TypeAcquisition.Enable {
			return fmt.Errorf("%w: TypeScript automatic typeAcquisition is denied in supervised LSP", ErrPolicyDenied)
		}
	}
	return nil
}
