package sandboxd

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/connector/protocol"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/dependency"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandbox"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

// LocalSandbox executes sandbox operations (database connectors, toolchains, and OS-isolated
// build/test/runtime processes) directly from the Go CLI without a separate daemon or Docker container.
type LocalSandbox struct {
	daemon *Daemon
}

// NewLocalSandbox creates an in-process sandbox backed by daemon.
func NewLocalSandbox(daemon *Daemon) *LocalSandbox {
	return &LocalSandbox{daemon: daemon}
}

func mapLocalError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ErrUnknownEngine):
		return sandbox.ErrUnknownEngine
	case errors.Is(err, ErrNotInstalled):
		return sandbox.ErrNotInstalled
	case errors.Is(err, ErrNothingToSkip):
		return sandbox.ErrNothingToSkip
	case errors.Is(err, ErrUnknownToolchain):
		return sandbox.ErrUnknownToolchain
	case errors.Is(err, ErrToolchainNotInstalled):
		return sandbox.ErrToolchainNotInstalled
	case errors.Is(err, ErrToolchainEgress):
		return sandbox.ErrEgressUnavailable
	case errors.Is(err, ErrToolchainChecksum):
		return sandbox.ErrToolchainChecksum
	case errors.Is(err, ErrToolchainDownload):
		return sandbox.ErrToolchainDownload
	case errors.Is(err, ErrNoConnection):
		return sandbox.ErrNoConnection
	case errors.Is(err, ErrBadProject):
		return fmt.Errorf("%w: invalid project", sandbox.ErrBadRequest)
	case errors.Is(err, toolchain.ErrUnknownProfile):
		return fmt.Errorf("%w: %s", sandbox.ErrBadRequest, err.Error())
	case errors.Is(err, context.DeadlineExceeded):
		return context.DeadlineExceeded
	default:
		return err
	}
}

func (l *LocalSandbox) List(_ context.Context) ([]projectdb.Item, error) {
	if l == nil || l.daemon == nil || l.daemon.store == nil {
		return nil, sandbox.ErrNotConfigured
	}
	items, err := l.daemon.store.List()
	return items, mapLocalErrorClassified(err)
}

func (l *LocalSandbox) Install(ctx context.Context, engine string) (projectdb.Item, error) {
	if l == nil || l.daemon == nil || l.daemon.store == nil {
		return projectdb.Item{}, sandbox.ErrNotConfigured
	}
	m, err := l.daemon.Operations()
	if err != nil {
		return projectdb.Item{}, mapLocalErrorClassified(err)
	}
	if _, derr := m.SubmitAndWait(ctx, dependency.Request{Kind: dependency.KindConnector, TargetID: engine, Action: dependency.ActionInstall}); derr != nil {
		return projectdb.Item{}, derr
	}
	items, listErr := l.daemon.store.List()
	if listErr != nil {
		return projectdb.Item{}, mapLocalErrorClassified(listErr)
	}
	for _, item := range items {
		if item.Engine == engine {
			if item.Installed == "" || !item.Healthy {
				return projectdb.Item{}, dependency.New(dependency.CodeHealthCheckFailed, dependency.PhaseHealth, "Connector install completed without a verified healthy connector.", "Inspect Workspace Settings operations and run Repair.", true, nil)
			}
			return item, nil
		}
	}
	return projectdb.Item{}, ErrUnknownEngine
}

func (l *LocalSandbox) Skip(_ context.Context, engine string) (projectdb.Item, error) {
	if l == nil || l.daemon == nil || l.daemon.store == nil {
		return projectdb.Item{}, sandbox.ErrNotConfigured
	}
	item, err := l.daemon.store.Skip(engine)
	return item, mapLocalErrorClassified(err)
}

func (l *LocalSandbox) Test(ctx context.Context, req projectdb.Request) (projectdb.Result, error) {
	if l == nil || l.daemon == nil || l.daemon.store == nil {
		return projectdb.Result{}, sandbox.ErrNotConfigured
	}
	if name, soon := projectdb.ComingSoon[req.Engine]; soon {
		return projectdb.Result{Message: name + " support is coming soon."}, nil
	}
	project := strings.TrimSpace(req.ProjectID)
	if req.Engine == "sqlite" && project == "" {
		project = projectdb.ProbeProject
	}
	resp, _, err := l.daemon.run(ctx, req.Engine, project, protocol.Request{Op: "test", Test: &req}, l.daemon.cfg.TestTimeout)
	if err != nil {
		if errors.Is(err, errSQLiteLegacyConflict) {
			return projectdb.Result{Message: "The legacy database file is ambiguous or shared with another project; resolve it manually before retrying."}, nil
		}
		if errors.Is(err, ErrUnknownEngine) {
			return projectdb.Result{Message: "Unknown database engine."}, nil
		}
		if errors.Is(err, ErrNotInstalled) {
			return projectdb.Result{}, sandbox.ErrNotInstalled
		}
		return projectdb.Result{}, sandbox.ErrFailed
	}
	if resp.Test == nil {
		return projectdb.Result{Message: "The connector did not answer. Try again."}, nil
	}
	return *resp.Test, nil
}

func (l *LocalSandbox) SaveConnection(_ context.Context, project string, in projectdb.SaveConnection) (projectdb.ConnectionInfo, error) {
	if l == nil || l.daemon == nil || l.daemon.conns == nil || l.daemon.store == nil {
		return projectdb.ConnectionInfo{}, sandbox.ErrNotConfigured
	}
	if _, ok := l.daemon.store.bundled[in.Engine]; !ok {
		return projectdb.ConnectionInfo{}, sandbox.ErrUnknownEngine
	}
	info, err := l.daemon.conns.Save(project, in)
	return info, mapLocalErrorClassified(err)
}

func (l *LocalSandbox) Connection(_ context.Context, project string) (projectdb.ConnectionInfo, error) {
	if l == nil || l.daemon == nil || l.daemon.conns == nil {
		return projectdb.ConnectionInfo{}, sandbox.ErrNotConfigured
	}
	info, err := l.daemon.conns.Info(project)
	return info, mapLocalErrorClassified(err)
}

func (l *LocalSandbox) DeleteConnection(_ context.Context, project string) error {
	if l == nil || l.daemon == nil || l.daemon.conns == nil {
		return sandbox.ErrNotConfigured
	}
	return mapLocalErrorClassified(l.daemon.conns.Delete(project))
}

func (l *LocalSandbox) Data(ctx context.Context, project string, req projectdb.DataRequest) (projectdb.DataResult, error) {
	if l == nil || l.daemon == nil || l.daemon.conns == nil {
		return projectdb.DataResult{}, sandbox.ErrNotConfigured
	}
	saved, err := l.daemon.conns.Load(project)
	if err != nil {
		return projectdb.DataResult{}, mapLocalErrorClassified(err)
	}
	req.Connection = saved.Request
	if req.Schema == "" {
		req.Schema = saved.Schema
	}
	if req.Schema == "" && saved.Request.Engine == "postgres" {
		req.Schema = "public"
	}
	timeout := l.daemon.cfg.TestTimeout
	if req.Action == projectdb.ActionApply || req.Action == projectdb.ActionSync || req.Action == projectdb.ActionRollback {
		timeout = l.daemon.cfg.ApplyTimeout
	}
	resp, _, err := l.daemon.run(ctx, saved.Request.Engine, project, protocol.Request{Op: "data", Data: &req}, timeout)
	if err != nil {
		if errors.Is(err, errSQLiteLegacyConflict) {
			return projectdb.DataResult{Message: "The legacy database file is ambiguous or shared with another project; resolve it manually before retrying."}, nil
		}
		if errors.Is(err, ErrUnknownEngine) || errors.Is(err, ErrNotInstalled) {
			return projectdb.DataResult{}, mapLocalErrorClassified(err)
		}
		return projectdb.DataResult{}, sandbox.ErrFailed
	}
	if resp.Data == nil {
		return projectdb.DataResult{Message: "The connector did not answer. Try again."}, nil
	}
	return *resp.Data, nil
}

func (l *LocalSandbox) ListToolchains(_ context.Context) ([]toolchain.Item, error) {
	if l == nil || l.daemon == nil || l.daemon.toolchains == nil {
		return []toolchain.Item{}, nil
	}
	items, err := l.daemon.toolchains.List()
	return items, mapLocalErrorClassified(err)
}

func (l *LocalSandbox) Readiness(_ context.Context) (toolchain.ReadinessStatus, error) {
	if l == nil || l.daemon == nil {
		return toolchain.ReadinessStatus{}, sandbox.ErrNotConfigured
	}
	items := []toolchain.Item{}
	var toolchainsErr string
	if l.daemon.toolchains != nil {
		listed, err := l.daemon.toolchains.List()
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
	return toolchain.ReadinessStatus{
		Live:             true,
		Authenticated:    true,
		SandboxDriver:    string(caps.ActiveDriver),
		RunnerConfigured: true,
		RunnerReady:      sandboxReady,
		Ready:            ready,
		ExecutionReady:   execReady,
		ToolchainsError:  toolchainsErr,
		Toolchains:       items,
	}, nil
}

func (l *LocalSandbox) InstallToolchain(ctx context.Context, stack string, profiles ...string) (toolchain.Item, error) {
	if l == nil || l.daemon == nil || l.daemon.toolchains == nil {
		return toolchain.Item{}, sandbox.ErrUnknownToolchain
	}
	m, err := l.daemon.Operations()
	if err != nil {
		return toolchain.Item{}, mapLocalErrorClassified(err)
	}
	if _, derr := m.SubmitAndWait(ctx, dependency.Request{Kind: dependency.KindToolchain, TargetID: stack, Action: dependency.ActionInstall, Profiles: profiles}); derr != nil {
		return toolchain.Item{}, derr
	}
	items, listErr := l.daemon.toolchains.List()
	if listErr != nil {
		return toolchain.Item{}, mapLocalErrorClassified(listErr)
	}
	for _, item := range items {
		if item.Stack == stack {
			if item.Installed == "" || !item.Healthy {
				return toolchain.Item{}, dependency.New(dependency.CodeHealthCheckFailed, dependency.PhaseHealth, "Toolchain operation completed without verified health metadata.", "Inspect Workspace Settings operations and run Repair.", true, nil)
			}
			return item, nil
		}
	}
	return toolchain.Item{}, ErrUnknownToolchain
}

func (l *LocalSandbox) VerifyToolchain(ctx context.Context, stack string, files []toolchain.File, routes []string) (toolchain.VerifyResult, error) {
	if l == nil || l.daemon == nil || l.daemon.toolchains == nil {
		return toolchain.VerifyResult{}, sandbox.ErrUnknownToolchain
	}
	if stack != "nodejs" && stack != "react" && stack != "nextjs" {
		return toolchain.VerifyResult{}, sandbox.ErrUnknownToolchain
	}
	toolchainDir, err := l.daemon.toolchains.RuntimeDir(stack)
	if err != nil {
		return toolchain.VerifyResult{}, mapLocalErrorClassified(err)
	}
	switch stack {
	case "react":
		if ensureErr := l.daemon.toolchains.EnsureFrontendPackages(ctx); ensureErr != nil {
			return toolchain.VerifyResult{}, fmt.Errorf("%w: %s", sandbox.ErrBadRequest, ensureErr.Error())
		}
	case "nextjs":
		if ensureErr := l.daemon.toolchains.EnsureFullstackPackages(ctx); ensureErr != nil {
			return toolchain.VerifyResult{}, fmt.Errorf("%w: %s", sandbox.ErrBadRequest, ensureErr.Error())
		}
	}
	select {
	case l.daemon.slots <- struct{}{}:
		defer func() { <-l.daemon.slots }()
	case <-ctx.Done():
		return toolchain.VerifyResult{}, ctx.Err()
	}
	res, err := VerifyNodeJS(ctx, toolchainDir, files, l.daemon.toolchains.verifyOptions(stack, routes))
	if err != nil {
		return toolchain.VerifyResult{}, fmt.Errorf("%w: %s", sandbox.ErrBadRequest, err.Error())
	}
	return res, nil
}

func (l *LocalSandbox) AuditToolchain(ctx context.Context, stack string, packageJSON string) (toolchain.DependencyAuditReport, error) {
	if l == nil || l.daemon == nil || l.daemon.toolchains == nil {
		return toolchain.DependencyAuditReport{}, sandbox.ErrUnknownToolchain
	}
	if stack != "nodejs" && stack != "react" && stack != "nextjs" {
		return toolchain.DependencyAuditReport{}, sandbox.ErrUnknownToolchain
	}
	toolchainDir, err := l.daemon.toolchains.RuntimeDir(stack)
	if err != nil {
		return toolchain.DependencyAuditReport{}, mapLocalErrorClassified(err)
	}
	return AuditNodeJS(ctx, toolchainDir, packageJSON), nil
}

func (l *LocalSandbox) RunToolchainTests(ctx context.Context, stack string, files []toolchain.File, nameRegex string) (toolchain.TestRunResult, error) {
	if l == nil || l.daemon == nil || l.daemon.toolchains == nil {
		return toolchain.TestRunResult{}, sandbox.ErrUnknownToolchain
	}
	if stack != "nodejs" && stack != "react" && stack != "nextjs" {
		return toolchain.TestRunResult{}, sandbox.ErrUnknownToolchain
	}
	toolchainDir, err := l.daemon.toolchains.RuntimeDir(stack)
	if err != nil {
		return toolchain.TestRunResult{}, mapLocalErrorClassified(err)
	}
	switch stack {
	case "react":
		if ensureErr := l.daemon.toolchains.EnsureFrontendPackages(ctx); ensureErr != nil {
			return toolchain.TestRunResult{}, fmt.Errorf("%w: %s", sandbox.ErrBadRequest, ensureErr.Error())
		}
	case "nextjs":
		if ensureErr := l.daemon.toolchains.EnsureFullstackPackages(ctx); ensureErr != nil {
			return toolchain.TestRunResult{}, fmt.Errorf("%w: %s", sandbox.ErrBadRequest, ensureErr.Error())
		}
	}
	select {
	case l.daemon.slots <- struct{}{}:
		defer func() { <-l.daemon.slots }()
	case <-ctx.Done():
		return toolchain.TestRunResult{}, ctx.Err()
	}
	res, err := RunNodeJSTests(ctx, toolchainDir, files, nameRegex)
	if err != nil {
		return toolchain.TestRunResult{}, fmt.Errorf("%w: %s", sandbox.ErrBadRequest, err.Error())
	}
	return res, nil
}

func (l *LocalSandbox) StartRuntime(ctx context.Context, project string, req toolchain.RuntimeStartRequest) (toolchain.RuntimeStatus, error) {
	if l == nil || l.daemon == nil || l.daemon.toolchains == nil || l.daemon.runtime == nil {
		return toolchain.RuntimeStatus{}, sandbox.ErrNotConfigured
	}
	if !domain.ValidProjectID(project) {
		return toolchain.RuntimeStatus{}, fmt.Errorf("%w: invalid project", sandbox.ErrBadRequest)
	}
	stack := req.Stack
	if stack == "" {
		stack = "nodejs"
	}
	stackDir, err := l.daemon.toolchains.RuntimeDir(stack)
	if err != nil {
		return toolchain.RuntimeStatus{}, mapLocalErrorClassified(err)
	}
	switch stack {
	case "react":
		if ensureErr := l.daemon.toolchains.EnsureFrontendPackages(ctx); ensureErr != nil {
			return toolchain.RuntimeStatus{}, fmt.Errorf("%w: %s", sandbox.ErrBadRequest, ensureErr.Error())
		}
	case "nextjs":
		if ensureErr := l.daemon.toolchains.EnsureFullstackPackages(ctx); ensureErr != nil {
			return toolchain.RuntimeStatus{}, fmt.Errorf("%w: %s", sandbox.ErrBadRequest, ensureErr.Error())
		}
	}
	st, err := l.daemon.runtime.Start(ctx, project, stackDir, req)
	if err != nil {
		return toolchain.RuntimeStatus{}, fmt.Errorf("%w: %s", sandbox.ErrBadRequest, err.Error())
	}
	return st, nil
}

func (l *LocalSandbox) StopRuntime(_ context.Context, project string) (toolchain.RuntimeStatus, error) {
	if l == nil || l.daemon == nil || l.daemon.runtime == nil {
		return toolchain.RuntimeStatus{}, sandbox.ErrNotConfigured
	}
	if !domain.ValidProjectID(project) {
		return toolchain.RuntimeStatus{}, fmt.Errorf("%w: invalid project", sandbox.ErrBadRequest)
	}
	return l.daemon.runtime.Stop(project), nil
}

func (l *LocalSandbox) RuntimeStatus(_ context.Context, project string) (toolchain.RuntimeStatus, error) {
	if l == nil || l.daemon == nil || l.daemon.runtime == nil {
		return toolchain.RuntimeStatus{}, sandbox.ErrNotConfigured
	}
	if !domain.ValidProjectID(project) {
		return toolchain.RuntimeStatus{}, fmt.Errorf("%w: invalid project", sandbox.ErrBadRequest)
	}
	return l.daemon.runtime.Status(project), nil
}

func (l *LocalSandbox) ListRuntimeStatuses(_ context.Context) ([]toolchain.RuntimeStatus, error) {
	if l == nil || l.daemon == nil || l.daemon.runtime == nil {
		return []toolchain.RuntimeStatus{}, nil
	}
	return l.daemon.runtime.ListStatuses(), nil
}

var localRuntimeProxyTransport = &http.Transport{
	Proxy:                 nil,
	DisableCompression:    true,
	ForceAttemptHTTP2:     false,
	MaxIdleConns:          32,
	MaxIdleConnsPerHost:   4,
	IdleConnTimeout:       30 * time.Second,
	ResponseHeaderTimeout: 0,
}

var localRuntimeProxyClient = &http.Client{
	Transport: localRuntimeProxyTransport,
	CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

const defaultLocalRuntimeProxyTimeout = 2 * time.Minute

type cancelOnCloseBody struct {
	body   io.ReadCloser
	cancel context.CancelFunc
}

func (b *cancelOnCloseBody) Read(p []byte) (int, error) { return b.body.Read(p) }
func (b *cancelOnCloseBody) Close() error {
	err := b.body.Close()
	b.cancel()
	return err
}

func localRuntimeJSONResponse(status int, payload string) *http.Response {
	return &http.Response{
		StatusCode:    status,
		Status:        strconv.Itoa(status) + " " + http.StatusText(status),
		Header:        http.Header{"Content-Type": []string{"application/json"}, "Cache-Control": []string{"no-store"}},
		Body:          io.NopCloser(strings.NewReader(payload)),
		ContentLength: int64(len(payload)),
	}
}

// ProxyRuntime streams directly to the supervised runtime upstream using the same
// header/cookie/redirect rules as the external daemon proxy. It never buffers the
// whole upstream response: the caller's response limits and cancellation apply to
// the live body. Context timeout/cancellation closes the upstream request; response
// body Close releases the stream and cancels any owned deadline.
func (l *LocalSandbox) ProxyRuntime(ctx context.Context, project, method, tailPath, rawQuery string, headers http.Header, body []byte) (*http.Response, error) {
	if l == nil || l.daemon == nil || l.daemon.runtime == nil {
		return nil, sandbox.ErrNotConfigured
	}
	if !domain.ValidProjectID(project) {
		return nil, fmt.Errorf("%w: invalid project", sandbox.ErrBadRequest)
	}
	rm := l.daemon.runtime
	rm.mu.Lock()
	p := rm.procs[project]
	running := p != nil && p.running && p.port > 0
	port := 0
	if p != nil {
		port = p.port
	}
	rm.mu.Unlock()
	if !running {
		return localRuntimeJSONResponse(http.StatusServiceUnavailable, `{"error":"runtime_stopped","message":"Runtime server is stopped."}`), nil
	}
	if !strings.HasPrefix(tailPath, "/") {
		tailPath = "/" + tailPath
	}
	targetURL := (&url.URL{
		Scheme:   "http",
		Host:     net.JoinHostPort("127.0.0.1", strconv.Itoa(port)),
		Path:     tailPath,
		RawQuery: rawQuery,
	}).String()

	reqCtx := ctx
	var ownedCancel context.CancelFunc
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		reqCtx, ownedCancel = context.WithTimeout(ctx, defaultLocalRuntimeProxyTimeout)
	}
	var bodyReader io.Reader
	if len(body) > 0 {
		bodyReader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(reqCtx, method, targetURL, bodyReader)
	if err != nil {
		if ownedCancel != nil {
			ownedCancel()
		}
		return nil, err
	}
	outHeaders := make(http.Header)
	for k, vals := range headers {
		for _, v := range vals {
			outHeaders.Add(k, v)
		}
	}
	stripHopByHopHeaders(outHeaders)
	stripInternalProxyHeaders(outHeaders)
	if filtered := filterAppCookies(outHeaders.Values("Cookie")); filtered != "" {
		outHeaders.Set("Cookie", filtered)
	} else {
		outHeaders.Del("Cookie")
	}
	req.Header = outHeaders
	resp, err := localRuntimeProxyClient.Do(req)
	if err != nil {
		if ownedCancel != nil {
			ownedCancel()
		}
		return nil, err
	}
	if ownedCancel != nil {
		resp.Body = &cancelOnCloseBody{body: resp.Body, cancel: ownedCancel}
	}
	return resp, nil
}

// RecheckConnectors performs an explicit bounded connector health recheck.
func (l *LocalSandbox) RecheckConnectors(ctx context.Context) ([]projectdb.Item, error) {
	if l == nil || l.daemon == nil || l.daemon.store == nil {
		return nil, sandbox.ErrNotConfigured
	}
	items, err := l.daemon.store.Recheck(ctx)
	return items, mapLocalErrorClassified(err)
}

// RecheckToolchains performs an explicit bounded toolchain health recheck.
func (l *LocalSandbox) RecheckToolchains(ctx context.Context) ([]toolchain.Item, error) {
	if l == nil || l.daemon == nil || l.daemon.toolchains == nil {
		return []toolchain.Item{}, nil
	}
	items, err := l.daemon.toolchains.Recheck(ctx)
	return items, mapLocalErrorClassified(err)
}

// Close drains local dependency operations during graceful server shutdown.
func (l *LocalSandbox) Close(ctx context.Context) error {
	if l == nil || l.daemon == nil {
		return nil
	}
	return l.daemon.CloseOperations(ctx)
}

// StartDependencyOperation submits a typed dependency operation through the shared sandbox lifecycle.
func (l *LocalSandbox) StartDependencyOperation(ctx context.Context, req dependency.Request) (dependency.Operation, error) {
	if l == nil || l.daemon == nil {
		return dependency.Operation{}, sandbox.ErrNotConfigured
	}
	m, err := l.daemon.Operations()
	if err != nil {
		return dependency.Operation{}, mapLocalErrorClassified(err)
	}
	var op dependency.Operation
	var derr *dependency.Error
	if actor := dependency.ActorFromContext(ctx); actor != "" {
		op, _, derr = m.Submit(req, actor)
	} else {
		op, _, derr = m.Submit(req)
	}
	if derr != nil {
		return dependency.Operation{}, derr
	}
	return op, nil
}

func (l *LocalSandbox) ListDependencyOperations(ctx context.Context, kind dependency.Kind, targetID string, limit int) ([]dependency.Operation, error) {
	if l == nil || l.daemon == nil {
		return nil, sandbox.ErrNotConfigured
	}
	m, err := l.daemon.Operations()
	if err != nil {
		return nil, mapLocalErrorClassified(err)
	}
	actor := dependency.ActorFromContext(ctx)
	var items []dependency.Operation
	var derr *dependency.Error
	if actor != "" {
		items, derr = m.List(kind, targetID, limit, actor)
	} else {
		items, derr = m.List(kind, targetID, limit)
	}
	if derr != nil {
		return nil, derr
	}
	return items, nil
}

func (l *LocalSandbox) GetDependencyOperation(ctx context.Context, id string, after int64) (dependency.Operation, error) {
	if l == nil || l.daemon == nil {
		return dependency.Operation{}, sandbox.ErrNotConfigured
	}
	m, err := l.daemon.Operations()
	if err != nil {
		return dependency.Operation{}, mapLocalErrorClassified(err)
	}
	var op dependency.Operation
	var derr *dependency.Error
	if actor := dependency.ActorFromContext(ctx); actor != "" {
		op, derr = m.Get(id, after, true, actor)
	} else {
		op, derr = m.Get(id, after, true)
	}
	if derr != nil {
		return dependency.Operation{}, derr
	}
	return op, nil
}

func (l *LocalSandbox) RetryDependencyOperation(ctx context.Context, id string) (dependency.Operation, error) {
	if l == nil || l.daemon == nil {
		return dependency.Operation{}, sandbox.ErrNotConfigured
	}
	m, err := l.daemon.Operations()
	if err != nil {
		return dependency.Operation{}, mapLocalErrorClassified(err)
	}
	var op dependency.Operation
	var derr *dependency.Error
	if actor := dependency.ActorFromContext(ctx); actor != "" {
		op, _, derr = m.Retry(id, actor)
	} else {
		op, _, derr = m.Retry(id)
	}
	if derr != nil {
		return dependency.Operation{}, derr
	}
	return op, nil
}
