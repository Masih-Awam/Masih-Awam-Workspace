package sandboxd

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/connector/protocol"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/dependency"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

// Config is what the daemon needs. ConnectorEnv is the only environment a connector sees.
type Config struct {
	Token        string
	ConnectorEnv []string
	TestTimeout  time.Duration
	ApplyTimeout time.Duration
	// MaxRuns bounds how many connectors run at once.
	MaxRuns int
}

type Daemon struct {
	cfg                     Config
	store                   *Store
	conns                   *Connections
	toolchains              *ToolchainStore
	runtime                 *RuntimeManager
	slots                   chan struct{}
	ops                     *dependency.Manager
	opsMu                   sync.Mutex
	sqliteMigrationTestHook func(stage string) error
}

// SetToolchains attaches an optional on-demand language toolchain store to the sandbox daemon.
func (d *Daemon) SetToolchains(ts *ToolchainStore) {
	d.toolchains = ts
}

func New(cfg Config, store *Store, conns *Connections) *Daemon {
	if cfg.TestTimeout == 0 {
		cfg.TestTimeout = 20 * time.Second
	}
	if cfg.ApplyTimeout == 0 {
		cfg.ApplyTimeout = 70 * time.Second
	}
	if cfg.MaxRuns == 0 {
		cfg.MaxRuns = 4
	}
	return &Daemon{cfg: cfg, store: store, conns: conns, runtime: NewRuntimeManager(), slots: make(chan struct{}, cfg.MaxRuns)}
}

const maxBody = 1 << 20

// Handler serves the sandbox API. Everything except /healthz needs the bearer token.
func (d *Daemon) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "ok") })
	mux.HandleFunc("GET /v1/connectors", d.list)
	mux.HandleFunc("POST /v1/operations", d.startOperation)
	mux.HandleFunc("GET /v1/operations", d.listOperations)
	mux.HandleFunc("GET /v1/operations/{id}", d.getOperation)
	mux.HandleFunc("POST /v1/operations/{id}/retry", d.retryOperation)
	mux.HandleFunc("POST /v1/connectors/{engine}/install", d.install)
	mux.HandleFunc("POST /v1/connectors/{engine}/skip", d.skip)
	mux.HandleFunc("POST /v1/db/test", d.dbTest)
	mux.HandleFunc("PUT /v1/projects/{project}/connection", d.saveConnection)
	mux.HandleFunc("GET /v1/projects/{project}/connection", d.connection)
	mux.HandleFunc("DELETE /v1/projects/{project}/connection", d.deleteConnection)
	mux.HandleFunc("POST /v1/projects/{project}/data", d.data)
	mux.HandleFunc("GET /v1/readiness", d.readiness)
	mux.HandleFunc("GET /v1/toolchains", d.listToolchains)
	mux.HandleFunc("POST /v1/toolchains/{stack}/install", d.installToolchain)
	mux.HandleFunc("POST /v1/toolchains/{stack}/verify", d.verifyToolchain)
	mux.HandleFunc("POST /v1/toolchains/{stack}/test", d.testToolchain)
	mux.HandleFunc("POST /v1/toolchains/{stack}/audit", d.auditToolchain)
	mux.HandleFunc("POST /v1/video/render", d.handleRenderVideo)
	mux.HandleFunc("POST /v1/runtime/{project}/start", d.handleStartRuntime)
	mux.HandleFunc("POST /v1/runtime/{project}/stop", d.handleStopRuntime)
	mux.HandleFunc("GET /v1/runtime/{project}/status", d.handleStatusRuntime)
	mux.HandleFunc("GET /v1/runtime/statuses", d.handleListRuntimeStatuses)
	mux.HandleFunc("/v1/runtime/{project}/proxy/", d.handleProxyRuntime)
	mux.HandleFunc("/v1/runtime/{project}/proxy", d.handleProxyRuntime)
	return d.authenticated(mux)
}

func (d *Daemon) authenticated(next http.Handler) http.Handler {
	want := []byte(d.cfg.Token)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.URL.Path != "/healthz" {
			var got string
			if isRuntimeProxyPath(r.URL.Path) {
				got = r.Header.Get(SandboxTokenHeader)
				if len(want) == 0 || subtle.ConstantTimeCompare([]byte(got), want) != 1 {
					writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
					return
				}
				// Consume the internal credential at the boundary so it never reaches generated workloads.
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

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (d *Daemon) list(w http.ResponseWriter, r *http.Request) {
	var items []Item
	var err error
	if r.URL.Query().Get("recheck") == "1" {
		items, err = d.store.Recheck(r.Context())
	} else {
		items, err = d.store.List()
	}
	if err != nil {
		writeDependencyError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (d *Daemon) install(w http.ResponseWriter, r *http.Request) {
	engine := r.PathValue("engine")
	m, mErr := d.Operations()
	if mErr != nil {
		writeDependencyError(w, mErr)
		return
	}
	op, derr := m.SubmitAndWait(dependency.WithActor(r.Context(), dependencyActorFromRequest(r)), dependency.Request{Kind: dependency.KindConnector, TargetID: engine, Action: dependency.ActionInstall})
	if derr != nil {
		writeDependencyError(w, derr)
		return
	}
	item := Item{}
	items, listErr := d.store.List()
	if listErr == nil {
		for _, it := range items {
			if it.Engine == engine {
				item = it
				break
			}
		}
	}
	if item.Engine == "" || item.Installed == "" || !item.Healthy {
		writeDependencyError(w, dependency.New(dependency.CodeHealthCheckFailed, dependency.PhaseHealth, "Connector operation finished without a verified healthy connector.", "Inspect the operation log and run Repair.", true, nil))
		return
	}
	_ = op
	slog.Info("connector installed", "engine", item.Engine, "version", item.Installed)
	writeJSON(w, http.StatusOK, item)
}

func (d *Daemon) skip(w http.ResponseWriter, r *http.Request) {
	item, err := d.store.Skip(r.PathValue("engine"))
	d.reply(w, item, err)
}

func (d *Daemon) reply(w http.ResponseWriter, item Item, err error) {
	switch {
	case err == nil:
		writeJSON(w, http.StatusOK, item)
	case errors.Is(err, ErrUnknownEngine):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "unknown_engine"})
	case errors.Is(err, ErrNothingToSkip):
		writeJSON(w, http.StatusConflict, map[string]string{"error": "nothing_to_skip"})
	default:
		writeDependencyError(w, err)
	}
}

func (d *Daemon) serverError(w http.ResponseWriter, err error) {
	slog.Error("sandbox request failed", "err", err)
	writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "server_error"})
}

func (d *Daemon) dbTest(w http.ResponseWriter, r *http.Request) {
	var req projectdb.Request
	if !decode(w, r, &req) {
		return
	}
	if name, soon := projectdb.ComingSoon[req.Engine]; soon {
		writeJSON(w, http.StatusOK, projectdb.Result{Message: name + " support is coming soon."})
		return
	}
	project := strings.TrimSpace(req.ProjectID)
	if req.Engine == "sqlite" && project == "" {
		project = projectdb.ProbeProject
	}
	resp, status, err := d.run(r.Context(), req.Engine, project, protocol.Request{Op: "test", Test: &req}, d.cfg.TestTimeout)
	if err != nil {
		d.runFailed(w, req.Engine, status, err)
		return
	}
	if resp.Test == nil {
		writeJSON(w, http.StatusOK, projectdb.Result{Message: "The connector did not answer. Try again."})
		return
	}
	writeJSON(w, http.StatusOK, resp.Test)
}

// connectionProblem answers for a project's stored connection that could not be used.
func (d *Daemon) connectionProblem(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrBadProject):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_project"})
	case errors.Is(err, ErrNoConnection):
		writeJSON(w, http.StatusConflict, map[string]string{"error": "no_connection"})
	default:
		d.serverError(w, err)
	}
}

func (d *Daemon) saveConnection(w http.ResponseWriter, r *http.Request) {
	var in projectdb.SaveConnection
	if !decode(w, r, &in) {
		return
	}
	if _, ok := d.store.bundled[in.Engine]; !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "unknown_engine"})
		return
	}
	got, err := d.conns.Save(r.PathValue("project"), in)
	if err != nil {
		d.connectionProblem(w, err)
		return
	}
	writeJSON(w, http.StatusOK, got)
}

func (d *Daemon) connection(w http.ResponseWriter, r *http.Request) {
	got, err := d.conns.Info(r.PathValue("project"))
	if err != nil {
		d.connectionProblem(w, err)
		return
	}
	writeJSON(w, http.StatusOK, got)
}

func (d *Daemon) deleteConnection(w http.ResponseWriter, r *http.Request) {
	if err := d.conns.Delete(r.PathValue("project")); err != nil {
		d.connectionProblem(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// data runs one operation on a project's real database. The credentials come from the stored connection, never from
// the request, and the schema is the one that was saved.
func (d *Daemon) data(w http.ResponseWriter, r *http.Request) {
	var req projectdb.DataRequest
	if !decode(w, r, &req) {
		return
	}
	saved, err := d.conns.Load(r.PathValue("project"))
	if err != nil {
		d.connectionProblem(w, err)
		return
	}
	req.Connection = saved.Request
	if req.Schema == "" {
		req.Schema = saved.Schema
	}
	if req.Schema == "" && saved.Request.Engine == "postgres" {
		req.Schema = "public"
	}
	timeout := d.cfg.TestTimeout
	if req.Action == projectdb.ActionApply || req.Action == projectdb.ActionSync || req.Action == projectdb.ActionRollback {
		timeout = d.cfg.ApplyTimeout
	}
	resp, status, err := d.run(r.Context(), saved.Request.Engine, r.PathValue("project"), protocol.Request{Op: "data", Data: &req}, timeout)
	if err != nil {
		d.runFailed(w, saved.Request.Engine, status, err)
		return
	}
	if resp.Data == nil {
		writeJSON(w, http.StatusOK, projectdb.DataResult{Message: "The connector did not answer. Try again."})
		return
	}
	writeJSON(w, http.StatusOK, resp.Data)
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(v); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_body"})
		return false
	}
	return true
}

func (d *Daemon) runFailed(w http.ResponseWriter, engine string, status int, err error) {
	switch {
	case errors.Is(err, errSQLiteLegacyConflict):
		writeJSON(w, http.StatusConflict, map[string]string{"error": "legacy_database_conflict", "message": err.Error()})
	case errors.Is(err, ErrUnknownEngine):
		writeJSON(w, http.StatusOK, projectdb.Result{Message: "Unknown database engine."})
	case errors.Is(err, ErrNotInstalled):
		writeJSON(w, http.StatusConflict, map[string]string{"error": "not_installed", "engine": engine})
	default:
		slog.Warn("connector failed", "engine", engine, "err", err)
		writeJSON(w, status, map[string]string{"error": "connector_failed"})
	}
}

func (d *Daemon) listToolchains(w http.ResponseWriter, r *http.Request) {
	if d.toolchains == nil {
		writeJSON(w, http.StatusOK, []toolchain.Item{})
		return
	}
	var items []toolchain.Item
	var err error
	if r.URL.Query().Get("recheck") == "1" {
		items, err = d.toolchains.Recheck(r.Context())
	} else {
		items, err = d.toolchains.List()
	}
	if err != nil {
		writeDependencyError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (d *Daemon) readiness(w http.ResponseWriter, _ *http.Request) {
	items := []toolchain.Item{}
	var toolchainsErr string
	if d.toolchains != nil {
		listed, err := d.toolchains.List()
		if err != nil {
			toolchainsErr = err.Error()
		} else {
			items = listed
		}
	}
	caps := DetectCapabilities()
	sandboxReady := caps.StrictReady()
	ready := sandboxReady && toolchainsErr == ""
	execReady := false
	if ready {
		for _, item := range items {
			if item.Installed != "" {
				execReady = true
				break
			}
		}
	}
	writeJSON(w, http.StatusOK, toolchain.ReadinessStatus{
		Live:             true,
		Authenticated:    true,
		SandboxDriver:    string(caps.ActiveDriver),
		RunnerConfigured: true,
		RunnerReady:      sandboxReady,
		Ready:            ready,
		ExecutionReady:   execReady,
		ToolchainsError:  toolchainsErr,
		Toolchains:       items,
	})
}

func (d *Daemon) installToolchain(w http.ResponseWriter, r *http.Request) {
	if d.toolchains == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "unknown_toolchain"})
		return
	}
	var req toolchain.InstallToolchainRequest
	if r.Body != nil {
		raw, readErr := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
		if readErr != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_body"})
			return
		}
		if len(bytes.TrimSpace(raw)) > 0 {
			if err := json.Unmarshal(raw, &req); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_body"})
				return
			}
		}
	}
	m, mErr := d.Operations()
	if mErr != nil {
		writeDependencyError(w, mErr)
		return
	}
	stack := r.PathValue("stack")
	_, runErr := m.SubmitAndWait(dependency.WithActor(r.Context(), dependencyActorFromRequest(r)), dependency.Request{Kind: dependency.KindToolchain, TargetID: stack, Action: dependency.ActionInstall, Profiles: req.Profiles})
	if runErr != nil {
		if de := dependency.AsError(runErr); de != nil && de.Code == dependency.CodeUnknownTarget {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "unknown_toolchain"})
			return
		}
		writeDependencyError(w, runErr)
		return
	}
	items, listErr := d.toolchains.List()
	if listErr != nil {
		writeDependencyError(w, listErr)
		return
	}
	var item toolchain.Item
	for _, it := range items {
		if it.Stack == stack {
			item = it
			break
		}
	}
	if item.Stack == "" || item.Installed == "" || !item.Healthy {
		writeDependencyError(w, dependency.New(dependency.CodeHealthCheckFailed, dependency.PhaseHealth, "Toolchain operation finished without verified health metadata.", "Inspect the operation log and run Repair.", true, nil))
		return
	}
	slog.Info("toolchain installed", "stack", item.Stack, "version", item.Installed, "profiles", item.Profiles)
	writeJSON(w, http.StatusOK, item)
}

func (d *Daemon) verifyToolchain(w http.ResponseWriter, r *http.Request) {
	if d.toolchains == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "unknown_toolchain"})
		return
	}
	stack := r.PathValue("stack")
	toolchainDir, err := d.toolchains.RuntimeDir(stack)
	switch {
	case errors.Is(err, ErrUnknownToolchain):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "unknown_toolchain"})
		return
	case errors.Is(err, ErrToolchainNotInstalled):
		writeJSON(w, http.StatusConflict, map[string]string{"error": "toolchain_not_installed", "stack": stack})
		return
	case err != nil:
		d.serverError(w, err)
		return
	}

	var req toolchain.VerifyRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, toolchain.MaxBuildPayload)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_body"})
		return
	}
	if stack != "nodejs" && stack != "react" && stack != "nextjs" {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "unknown_toolchain"})
		return
	}
	switch stack {
	case "react":
		if ensureErr := d.toolchains.EnsureFrontendPackages(r.Context()); ensureErr != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "verify_failed", "message": ensureErr.Error()})
			return
		}
	case "nextjs":
		if ensureErr := d.toolchains.EnsureFullstackPackages(r.Context()); ensureErr != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "verify_failed", "message": ensureErr.Error()})
			return
		}
	}

	select {
	case d.slots <- struct{}{}:
		defer func() { <-d.slots }()
	case <-r.Context().Done():
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "busy"})
		return
	}

	res, err := VerifyNodeJS(r.Context(), toolchainDir, req.Files, d.toolchains.verifyOptions(stack, req.Routes))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "verify_failed", "message": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (d *Daemon) testToolchain(w http.ResponseWriter, r *http.Request) {
	if d.toolchains == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "toolchains_disabled"})
		return
	}
	stack := r.PathValue("stack")
	toolchainDir, err := d.toolchains.RuntimeDir(stack)
	switch {
	case errors.Is(err, ErrUnknownToolchain):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "unknown_toolchain"})
		return
	case errors.Is(err, ErrToolchainNotInstalled):
		writeJSON(w, http.StatusConflict, map[string]string{"error": "toolchain_not_installed", "stack": stack})
		return
	case err != nil:
		d.serverError(w, err)
		return
	}

	var req toolchain.TestRunRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, toolchain.MaxBuildPayload)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_body"})
		return
	}
	if stack != "nodejs" && stack != "react" && stack != "nextjs" {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "unknown_toolchain"})
		return
	}
	switch stack {
	case "react":
		if ensureErr := d.toolchains.EnsureFrontendPackages(r.Context()); ensureErr != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "test_failed", "message": ensureErr.Error()})
			return
		}
	case "nextjs":
		if ensureErr := d.toolchains.EnsureFullstackPackages(r.Context()); ensureErr != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "test_failed", "message": ensureErr.Error()})
			return
		}
	}

	select {
	case d.slots <- struct{}{}:
		defer func() { <-d.slots }()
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

// run starts the installed connector for an engine, gives it one request and reads its one answer. The connector
// sees only the limits in ConnectorEnv, and is killed when the time is up.
func (d *Daemon) run(ctx context.Context, engine, project string, req protocol.Request, timeout time.Duration) (protocol.Response, int, error) {
	var sqliteDecision sqliteScopeDecision
	if engine == "sqlite" && project != "" {
		var database string
		preflight := req.Test != nil
		switch {
		case req.Data != nil:
			database = req.Data.Connection.Database
		case req.Test != nil:
			database = req.Test.Database
		}
		var err error
		sqliteDecision, err = d.prepareSQLiteScope(project, database, preflight)
		if err != nil {
			return protocol.Response{}, http.StatusConflict, err
		}
	}
	path, args, err := d.store.RunSpec(engine)
	if err != nil {
		return protocol.Response{}, 0, err
	}
	select {
	case d.slots <- struct{}{}:
		defer func() { <-d.slots }()
	case <-ctx.Done():
		return protocol.Response{}, http.StatusServiceUnavailable, ctx.Err()
	}
	in, err := json.Marshal(req)
	if err != nil {
		return protocol.Response{}, http.StatusInternalServerError, err
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, args...)
	if project != "" {
		baseEnv := d.cfg.ConnectorEnv
		if len(baseEnv) == 0 {
			baseEnv = os.Environ()
		}
		cmd.Env = append(append([]string(nil), baseEnv...), "PROJECT_DB_PROJECT="+project)
		if req.Data != nil && sqliteDecision.ScopedRoot != "" {
			cmd.Env = append(cmd.Env, "PROJECT_DB_SCOPE_ROOT="+sqliteDecision.ScopedRoot)
		}
		if sqliteDecision.AllowLegacyRead {
			cmd.Env = append(cmd.Env, "PROJECT_DB_ALLOW_LEGACY_READ=1")
		}
	} else {
		cmd.Env = d.cfg.ConnectorEnv
	}
	contain(cmd)
	cmd.Stdin = bytes.NewReader(in)
	var out bytes.Buffer
	cmd.Stdout = &limitedWriter{w: &out, left: maxBody}
	// The connector's stderr is dropped on purpose: a request holds a password, and a crash dump could echo it.
	if err := cmd.Run(); err != nil {
		return protocol.Response{}, http.StatusBadGateway, err
	}
	var resp protocol.Response
	if err := json.Unmarshal(out.Bytes(), &resp); err != nil {
		return protocol.Response{}, http.StatusBadGateway, err
	}
	return resp, 0, nil
}

type limitedWriter struct {
	w    io.Writer
	left int
}

func (l *limitedWriter) Write(p []byte) (int, error) {
	if len(p) > l.left {
		return 0, errors.New("the connector wrote too much")
	}
	l.left -= len(p)
	return l.w.Write(p)
}
