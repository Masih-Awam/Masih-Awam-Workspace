package sandboxd

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

// RuntimeDir returns the installed toolchain root directory, or ErrToolchainNotInstalled.
func (s *ToolchainStore) RuntimeDir(stack string) (string, error) {
	if stack == "react" || stack == "nextjs" || stack == "html" {
		stack = "nodejs"
	}
	s.mu.Lock()
	_, ok := s.catalog[stack]
	if !ok {
		s.mu.Unlock()
		return "", ErrUnknownToolchain
	}
	m, err := s.load()
	s.mu.Unlock()
	if err != nil {
		return "", err
	}
	if !s.runtimeReadyInState(stack, m[stack], m) {
		return "", ErrToolchainNotInstalled
	}
	return s.stackDir(stack), nil
}

func (d *Daemon) auditToolchain(w http.ResponseWriter, r *http.Request) {
	if d.toolchains == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "toolchains not configured"})
		return
	}
	var req toolchain.DependencyAuditRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 2<<20)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	stack := r.PathValue("stack")
	if stack == "" {
		stack = req.Stack
	}
	dir, err := d.toolchains.RuntimeDir(stack)
	if err != nil {
		code := http.StatusBadRequest
		if errors.Is(err, ErrToolchainNotInstalled) {
			code = http.StatusPreconditionFailed
		}
		writeJSON(w, code, map[string]string{"error": err.Error()})
		return
	}
	rep := AuditNodeJS(r.Context(), dir, req.PackageJSON)
	writeJSON(w, http.StatusOK, rep)
}
