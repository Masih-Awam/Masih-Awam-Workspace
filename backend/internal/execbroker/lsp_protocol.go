package execbroker

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
)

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
	ch := make(chan json.RawMessage, 1)
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil, errors.New("LSP session closed")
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
		return res, nil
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
				ch <- msg.Result
			}
		} else if msg.Method == "textDocument/publishDiagnostics" {
			s.handlePublishDiagnostics(msg.Params)
		}
	}
}

func (s *lspSession) handlePublishDiagnostics(raw json.RawMessage) {
	var params struct {
		URI         string `json:"uri"`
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
	waiters := s.diagWait[relPath]
	delete(s.diagWait, relPath)
	s.mu.Unlock()
	for _, ch := range waiters {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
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
