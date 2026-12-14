package sandboxd

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

// RunnerDaemon executes untrusted generated workloads (build, lint, test, video render,
// and runtime preview servers) in an isolated trust boundary without access to database
// connectors, project connection credentials, or sandbox daemon tokens.
type RunnerDaemon struct {
	token      string
	toolchains *ToolchainStore
	runtime    *RuntimeManager
	slots      chan struct{}
}

// NewRunnerDaemon constructs an isolated workload runner daemon.
func NewRunnerDaemon(token string, toolchains *ToolchainStore, maxRuns int) *RunnerDaemon {
	if maxRuns <= 0 {
		maxRuns = 4
	}
	return &RunnerDaemon{
		token:      token,
		toolchains: toolchains,
		runtime:    NewRuntimeManager(),
		slots:      make(chan struct{}, maxRuns),
	}
}

// Handler returns the HTTP handler for the isolated runner service.
func (rd *RunnerDaemon) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "ok") })
	mux.HandleFunc("POST /v1/workloads/verify/{stack}", rd.handleVerify)
	mux.HandleFunc("POST /v1/workloads/test/{stack}", rd.handleTest)
	mux.HandleFunc("POST /v1/workloads/video/render", rd.handleVideoRender)
	mux.HandleFunc("POST /v1/workloads/runtime/{project}/start", rd.handleRuntimeStart)
	mux.HandleFunc("POST /v1/workloads/runtime/{project}/stop", rd.handleRuntimeStop)
	mux.HandleFunc("GET /v1/workloads/runtime/{project}/status", rd.handleRuntimeStatus)
	mux.HandleFunc("GET /v1/workloads/runtime/statuses", rd.handleRuntimeListStatuses)
	mux.HandleFunc("/v1/workloads/runtime/{project}/proxy/", rd.handleRuntimeProxy)
	mux.HandleFunc("/v1/workloads/runtime/{project}/proxy", rd.handleRuntimeProxy)
	return rd.authenticated(mux)
}

func isRunnerProxyPath(p string) bool {
	rest, ok := strings.CutPrefix(p, "/v1/workloads/runtime/")
	if !ok {
		return false
	}
	idx := strings.IndexByte(rest, '/')
	if idx <= 0 {
		return false
	}
	tail := rest[idx:]
	return tail == "/proxy" || strings.HasPrefix(tail, "/proxy/")
}

func (rd *RunnerDaemon) authenticated(next http.Handler) http.Handler {
	want := []byte(rd.token)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.URL.Path != "/healthz" {
			var got string
			if isRunnerProxyPath(r.URL.Path) {
				got = r.Header.Get(RunnerTokenHeader)
				if len(want) == 0 || subtle.ConstantTimeCompare([]byte(got), want) != 1 {
					writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
					return
				}
				r.Header.Del(RunnerTokenHeader)
				r.Header.Del(SandboxTokenHeader)
			} else {
				var ok bool
				got, ok = strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
				if !ok || len(want) == 0 || subtle.ConstantTimeCompare([]byte(got), want) != 1 {
					writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (rd *RunnerDaemon) resolveToolchainDir(w http.ResponseWriter, stack string) (string, bool) {
	if rd.toolchains == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "unknown_toolchain"})
		return "", false
	}
	if stack != "nodejs" && stack != "react" {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "unknown_toolchain"})
		return "", false
	}
	dir, err := rd.toolchains.RuntimeDir(stack)
	switch {
	case errors.Is(err, ErrUnknownToolchain):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "unknown_toolchain"})
		return "", false
	case errors.Is(err, ErrToolchainNotInstalled):
		writeJSON(w, http.StatusConflict, map[string]string{"error": "toolchain_not_installed", "stack": stack})
		return "", false
	case err != nil:
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "server_error"})
		return "", false
	}
	return dir, true
}

func (rd *RunnerDaemon) handleVerify(w http.ResponseWriter, r *http.Request) {
	stack := r.PathValue("stack")
	toolchainDir, ok := rd.resolveToolchainDir(w, stack)
	if !ok {
		return
	}
	var req toolchain.VerifyRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, toolchain.MaxBuildPayload)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_body"})
		return
	}
	select {
	case rd.slots <- struct{}{}:
		defer func() { <-rd.slots }()
	case <-r.Context().Done():
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "busy"})
		return
	}
	res, err := VerifyNodeJS(r.Context(), toolchainDir, req.Files, rd.toolchains.verifyOptions(req.Routes))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "verify_failed", "message": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (rd *RunnerDaemon) handleTest(w http.ResponseWriter, r *http.Request) {
	stack := r.PathValue("stack")
	toolchainDir, ok := rd.resolveToolchainDir(w, stack)
	if !ok {
		return
	}
	var req toolchain.TestRunRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, toolchain.MaxBuildPayload)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_body"})
		return
	}
	select {
	case rd.slots <- struct{}{}:
		defer func() { <-rd.slots }()
	case <-r.Context().Done():
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "busy"})
		return
	}
	res, err := RunNodeJSTests(r.Context(), toolchainDir, req.Files, req.NameRegex)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "test_failed", "message": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (rd *RunnerDaemon) handleVideoRender(w http.ResponseWriter, r *http.Request) {
	renderVideoHTTP(w, r, rd.toolchains, rd.slots)
}

func (rd *RunnerDaemon) handleRuntimeStart(w http.ResponseWriter, r *http.Request) {
	if rd.toolchains == nil || rd.runtime == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "runtime_not_configured"})
		return
	}
	project := r.PathValue("project")
	if !domain.ValidProjectID(project) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_project"})
		return
	}
	var req toolchain.RuntimeStartRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, toolchain.MaxBuildPayload)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_body"})
		return
	}
	stack := req.Stack
	if stack == "" {
		stack = "nodejs"
	}
	stackDir, err := rd.toolchains.RuntimeDir(stack)
	if err != nil {
		writeJSON(w, http.StatusPreconditionFailed, map[string]string{"error": "toolchain_not_installed", "stack": stack})
		return
	}
	st, err := rd.runtime.Start(r.Context(), project, stackDir, req)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (rd *RunnerDaemon) handleRuntimeStop(w http.ResponseWriter, r *http.Request) {
	if rd.runtime == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "runtime_not_configured"})
		return
	}
	project := r.PathValue("project")
	if !domain.ValidProjectID(project) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_project"})
		return
	}
	writeJSON(w, http.StatusOK, rd.runtime.Stop(project))
}

func (rd *RunnerDaemon) handleRuntimeStatus(w http.ResponseWriter, r *http.Request) {
	if rd.runtime == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "runtime_not_configured"})
		return
	}
	project := r.PathValue("project")
	if !domain.ValidProjectID(project) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_project"})
		return
	}
	writeJSON(w, http.StatusOK, rd.runtime.Status(project))
}

func (rd *RunnerDaemon) handleRuntimeListStatuses(w http.ResponseWriter, _ *http.Request) {
	if rd.runtime == nil {
		writeJSON(w, http.StatusOK, []toolchain.RuntimeStatus{})
		return
	}
	writeJSON(w, http.StatusOK, rd.runtime.ListStatuses())
}

func (rd *RunnerDaemon) handleRuntimeProxy(w http.ResponseWriter, r *http.Request) {
	if rd.runtime == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "runtime_not_configured"})
		return
	}
	project := r.PathValue("project")
	if !domain.ValidProjectID(project) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_project"})
		return
	}
	prefix := "/v1/workloads/runtime/" + project + "/proxy"
	tail := strings.TrimPrefix(r.URL.Path, prefix)
	if tail == "" {
		tail = "/"
	}
	rd.runtime.Proxy(w, r, project, tail)
}
