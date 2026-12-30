package sandboxd

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/dependency"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

type lspProbeSpec struct {
	Command           string
	Args              []string
	Env               []string
	WorkDir           string
	TmpDir            string
	ReadPaths         []string
	Language          string
	File              string
	Content           string
	Extra             map[string]string
	RequireDiagnostic bool
	Timeout           time.Duration
}

type lspMessage struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   json.RawMessage `json:"error,omitempty"`
}

func writeLSPMessage(w io.Writer, payload any) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(w, "Content-Length: %d\r\n\r\n%s", len(raw), raw)
	return err
}

func runLSPProbe(ctx context.Context, spec lspProbeSpec) error {
	timeout := spec.Timeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	probeCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	workDir := spec.WorkDir
	var cleanupWork func()
	if workDir == "" {
		dir, err := os.MkdirTemp("", "mawam-lsp-probe-*")
		if err != nil {
			return fmt.Errorf("%w: create probe workspace: %v", ErrToolchainVerify, err)
		}
		cleanupWork = func() { _ = os.RemoveAll(dir) }
		workDir = dir
	}
	if cleanupWork != nil {
		defer cleanupWork()
	}
	resolvedWork, err := canonicalWorkloadPath(workDir)
	if err != nil {
		return fmt.Errorf("%w: resolve probe workspace: %v", ErrToolchainVerify, err)
	}
	workDir = resolvedWork
	if spec.File == "" {
		spec.File = "main.txt"
	}
	if spec.Content == "" {
		spec.Content = "probe\n"
	}
	if spec.Language == "" {
		spec.Language = "plaintext"
	}
	if err := os.WriteFile(filepath.Join(workDir, spec.File), []byte(spec.Content), 0o644); err != nil {
		return fmt.Errorf("%w: write probe source: %v", ErrToolchainVerify, err)
	}
	for name, content := range spec.Extra {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(workDir, name)), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(workDir, name), []byte(content), 0o644); err != nil {
			return fmt.Errorf("%w: write probe file: %v", ErrToolchainVerify, err)
		}
	}

	cmd := exec.CommandContext(probeCtx, spec.Command, spec.Args...)
	cmd.Dir = workDir
	cmd.Env = spec.Env
	tmpDir := spec.TmpDir
	if tmpDir == "" {
		tmpDir = filepath.Join(workDir, ".probe-tmp")
		if err := os.MkdirAll(tmpDir, 0o700); err != nil {
			return fmt.Errorf("%w: create probe tmp: %v", ErrToolchainVerify, err)
		}
	}
	cleanupIso, isoErr := prepareIsolatedWorkloadWithOptions("lsp-health-probe", workDir, cmd, SandboxOptions{
		ToolchainDir:   "",
		TmpDir:         tmpDir,
		ExtraReadPaths: append([]string(nil), spec.ReadPaths...),
		IsolateNet:     true,
		Limits:         toolchainInstallLimits(),
	})
	if isoErr != nil {
		if errors.Is(isoErr, ErrToolchainIsolationRequired) {
			return isoErr
		}
		return fmt.Errorf("%w: LSP health probe requires strict OS sandbox with network isolation: %v", ErrToolchainIsolationRequired, isoErr)
	}
	defer cleanupIso()
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return fmt.Errorf("%w: lsp stdin: %v", ErrToolchainVerify, err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("%w: lsp stdout: %v", ErrToolchainVerify, err)
	}
	var stderr limitedBuffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("%w: start language server: %v", ErrToolchainVerify, err)
	}
	waitDone := make(chan struct{}, 1)
	go func() {
		_ = cmd.Wait()
		waitDone <- struct{}{}
	}()
	defer func() {
		_ = stdin.Close()
		cancel()
		select {
		case <-waitDone:
		case <-time.After(2 * time.Second):
			if cmd.Process != nil {
				_ = cmd.Process.Kill()
			}
			<-waitDone
		}
	}()

	msgCh := make(chan lspMessage, 64)
	readErr := make(chan error, 1)
	go func() {
		reader := bufio.NewReaderSize(stdout, 64*1024)
		for {
			headers := map[string]string{}
			for {
				line, err := reader.ReadString('\n')
				if err != nil {
					readErr <- err
					return
				}
				line = strings.TrimRight(line, "\r\n")
				if line == "" {
					break
				}
				if idx := strings.Index(line, ":"); idx > 0 {
					headers[strings.ToLower(strings.TrimSpace(line[:idx]))] = strings.TrimSpace(line[idx+1:])
				}
			}
			length, _ := strconv.Atoi(headers["content-length"])
			if length <= 0 || length > maxLSPProbeOutputBytes*64 {
				readErr <- fmt.Errorf("invalid LSP message length %d", length)
				return
			}
			raw := make([]byte, length)
			if _, err := io.ReadFull(reader, raw); err != nil {
				readErr <- err
				return
			}
			var msg lspMessage
			if err := json.Unmarshal(raw, &msg); err != nil {
				continue
			}
			msgCh <- msg
		}
	}()

	respondToServerRequest := func(msg lspMessage) {
		// Some language servers issue client/registerCapability or
		// workspace/configuration requests even for a minimal client; answer them
		// so the server can finish initialization and publish diagnostics.
		var result any
		if msg.Method == "workspace/configuration" {
			var p struct {
				Items []json.RawMessage `json:"items"`
			}
			_ = json.Unmarshal(msg.Params, &p)
			values := make([]any, len(p.Items))
			for i := range values {
				values[i] = map[string]any{}
			}
			result = values
		}
		_ = writeLSPMessage(stdin, map[string]any{"jsonrpc": "2.0", "id": json.RawMessage(msg.ID), "result": result})
	}
	waitID := func(label string, id int, wait time.Duration) (lspMessage, error) {
		timer := time.NewTimer(wait)
		defer timer.Stop()
		idRaw, _ := json.Marshal(id)
		seen := 0
		var recent []string
		for {
			select {
			case msg := <-msgCh:
				seen++
				if msg.Method != "" {
					entry := msg.Method
					if len(msg.Params) > 0 {
						entry += ": " + dependency.SanitizeText(string(msg.Params))
						if len(entry) > 600 {
							entry = entry[:600]
						}
					}
					recent = append(recent, entry)
					if len(recent) > 6 {
						recent = recent[len(recent)-6:]
					}
				}
				if len(msg.ID) > 0 && msg.Method != "" {
					// Server-to-client request: always answer so the server can make progress.
					respondToServerRequest(msg)
					continue
				}
				if len(msg.ID) > 0 && bytes.Equal(bytes.TrimSpace(msg.ID), idRaw) {
					return msg, nil
				}
				if spec.RequireDiagnostic && msg.Method == "textDocument/publishDiagnostics" {
					if hasErrorDiagnostic(msg.Params) {
						return msg, nil
					}
				}
			case err := <-readErr:
				if err == io.EOF {
					return lspMessage{}, fmt.Errorf("%w: language server exited before replying during %s (%s)", ErrToolchainVerify, label, dependency.SanitizeText(stderr.String()))
				}
				return lspMessage{}, fmt.Errorf("%w: read language server response during %s: %v", ErrToolchainVerify, label, err)
			case <-timer.C:
				return lspMessage{}, fmt.Errorf("%w: language server probe timed out during %s after %s (messages=%d recent=%q stderr=%q)",
					ErrToolchainVerify, label, wait, seen, strings.Join(recent, " | "), dependency.SanitizeText(stderr.String()))
			case <-probeCtx.Done():
				return lspMessage{}, fmt.Errorf("%w: language server probe canceled during %s", ErrToolchainVerify, label)
			}
		}
	}

	rootURI := lspFileURI(workDir)
	initParams := map[string]any{
		"processId": nil,
		"rootUri":   rootURI,
		"capabilities": map[string]any{
			"workspace": map[string]any{"configuration": false, "didChangeConfiguration": map[string]any{"dynamicRegistration": false}},
			"textDocument": map[string]any{
				"publishDiagnostics": map[string]any{"relatedInformation": false},
				"synchronization":    map[string]any{"didSave": false},
			},
		},
		"initializationOptions": map[string]any{},
	}
	if err := writeLSPMessage(stdin, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": initParams}); err != nil {
		return fmt.Errorf("%w: send initialize: %v", ErrToolchainVerify, err)
	}
	if _, err := waitID("initialize", 1, 30*time.Second); err != nil {
		return err
	}
	_ = writeLSPMessage(stdin, map[string]any{"jsonrpc": "2.0", "method": "initialized", "params": map[string]any{}})

	if spec.RequireDiagnostic {
		filePath := filepath.Join(workDir, spec.File)
		docURI := lspFileURI(filePath)
		_ = writeLSPMessage(stdin, map[string]any{
			"jsonrpc": "2.0", "method": "textDocument/didOpen",
			"params": map[string]any{"textDocument": map[string]any{
				"uri": docURI, "languageId": spec.Language, "version": 1, "text": spec.Content,
			}},
		})
		if _, err := waitID("diagnostics", -999, 45*time.Second); err != nil {
			return err
		}
	}

	_ = writeLSPMessage(stdin, map[string]any{"jsonrpc": "2.0", "id": 2, "method": "shutdown", "params": nil})
	if _, err := waitID("shutdown", 2, 5*time.Second); err != nil {
		return err
	}
	_ = writeLSPMessage(stdin, map[string]any{"jsonrpc": "2.0", "method": "exit"})
	_ = stdin.Close()
	return nil
}

// lspFileURI builds an RFC 8089 file URI from a host path. Windows drive paths must
// become file:///C:/... rather than file://C:%5C... for language servers to accept them.
func lspFileURI(path string) string {
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	slashed := filepath.ToSlash(path)
	if runtime.GOOS == "windows" && !strings.HasPrefix(slashed, "/") {
		slashed = "/" + slashed
	}
	return (&url.URL{Scheme: "file", Path: slashed}).String()
}

func hasErrorDiagnostic(params json.RawMessage) bool {
	var p struct {
		Diagnostics []struct {
			Severity int `json:"severity"`
		} `json:"diagnostics"`
	}
	if json.Unmarshal(params, &p) != nil {
		return false
	}
	for _, d := range p.Diagnostics {
		if d.Severity == 1 {
			return true
		}
	}
	return false
}

type limitedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.buf.Len() < 16*1024 {
		rem := 16*1024 - b.buf.Len()
		if len(p) > rem {
			b.buf.Write(p[:rem])
		} else {
			b.buf.Write(p)
		}
	}
	return len(p), nil
}

func (b *limitedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func newProbeEnv(homeDir, tmpDir, path string, extras ...string) []string {
	ensurePlatformHomeDirs(homeDir)
	env := []string{"PATH=" + sandboxPathEnv(path)}
	env = append(env, platformRuntimeEnv(homeDir, tmpDir)...)
	env = append(env, "LANG=C.UTF-8", "LANGUAGE=C.UTF-8", "LC_ALL=C.UTF-8")
	return append(env, extras...)
}

func prepareProbeDirs() (home, tmp string, cleanup func(), err error) {
	root, err := os.MkdirTemp("", "mawam-lsp-home-*")
	if err != nil {
		return "", "", nil, err
	}
	home = filepath.Join(root, "home")
	tmp = filepath.Join(root, "tmp")
	if err := os.MkdirAll(home, 0o700); err != nil {
		_ = os.RemoveAll(root)
		return "", "", nil, err
	}
	if err := os.MkdirAll(tmp, 0o700); err != nil {
		_ = os.RemoveAll(root)
		return "", "", nil, err
	}
	ensurePlatformHomeDirs(home)
	return home, tmp, func() { _ = os.RemoveAll(root) }, nil
}

func parseSemverFromOutput(pattern, output string) (string, bool) {
	re := regexp.MustCompile(pattern)
	m := re.FindStringSubmatch(output)
	if len(m) < 2 {
		return "", false
	}
	return m[1], true
}

// sanitizedLSPEnv remains a small, testable helper verifying host secrets never enter probe environments.
func sanitizedLSPEnv(workDir, pathEnv string, extra ...string) []string {
	env := []string{
		"PATH=" + pathEnv,
		"HOME=" + filepath.Join(workDir, "home"),
		"TMPDIR=" + filepath.Join(workDir, "tmp"),
		"LANG=C.UTF-8",
	}
	return append(env, extra...)
}

// ensure interface compatibility for toolchain.File in tests/helpers if referenced.
var _ = toolchain.File{}
