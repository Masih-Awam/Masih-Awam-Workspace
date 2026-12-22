package sandboxd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/connector/protocol"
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
	return items, mapLocalError(err)
}

func (l *LocalSandbox) Install(_ context.Context, engine string) (projectdb.Item, error) {
	if l == nil || l.daemon == nil || l.daemon.store == nil {
		return projectdb.Item{}, sandbox.ErrNotConfigured
	}
	item, err := l.daemon.store.Install(engine)
	return item, mapLocalError(err)
}

func (l *LocalSandbox) Skip(_ context.Context, engine string) (projectdb.Item, error) {
	if l == nil || l.daemon == nil || l.daemon.store == nil {
		return projectdb.Item{}, sandbox.ErrNotConfigured
	}
	item, err := l.daemon.store.Skip(engine)
	return item, mapLocalError(err)
}

func (l *LocalSandbox) Test(ctx context.Context, req projectdb.Request) (projectdb.Result, error) {
	if l == nil || l.daemon == nil || l.daemon.store == nil {
		return projectdb.Result{}, sandbox.ErrNotConfigured
	}
	if name, soon := projectdb.ComingSoon[req.Engine]; soon {
		return projectdb.Result{Message: name + " support is coming soon."}, nil
	}
	resp, _, err := l.daemon.run(ctx, req.Engine, protocol.Request{Op: "test", Test: &req}, l.daemon.cfg.TestTimeout)
	if err != nil {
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
	return info, mapLocalError(err)
}

func (l *LocalSandbox) Connection(_ context.Context, project string) (projectdb.ConnectionInfo, error) {
	if l == nil || l.daemon == nil || l.daemon.conns == nil {
		return projectdb.ConnectionInfo{}, sandbox.ErrNotConfigured
	}
	info, err := l.daemon.conns.Info(project)
	return info, mapLocalError(err)
}

func (l *LocalSandbox) DeleteConnection(_ context.Context, project string) error {
	if l == nil || l.daemon == nil || l.daemon.conns == nil {
		return sandbox.ErrNotConfigured
	}
	return mapLocalError(l.daemon.conns.Delete(project))
}

func (l *LocalSandbox) Data(ctx context.Context, project string, req projectdb.DataRequest) (projectdb.DataResult, error) {
	if l == nil || l.daemon == nil || l.daemon.conns == nil {
		return projectdb.DataResult{}, sandbox.ErrNotConfigured
	}
	saved, err := l.daemon.conns.Load(project)
	if err != nil {
		return projectdb.DataResult{}, mapLocalError(err)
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
	resp, _, err := l.daemon.run(ctx, saved.Request.Engine, protocol.Request{Op: "data", Data: &req}, timeout)
	if err != nil {
		if errors.Is(err, ErrUnknownEngine) || errors.Is(err, ErrNotInstalled) {
			return projectdb.DataResult{}, mapLocalError(err)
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
	return items, mapLocalError(err)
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
	item, err := l.daemon.toolchains.InstallWithProfiles(ctx, stack, profiles)
	return item, mapLocalError(err)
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
		return toolchain.VerifyResult{}, mapLocalError(err)
	}
	if stack == "react" {
		if ensureErr := l.daemon.toolchains.EnsureFrontendPackages(ctx); ensureErr != nil {
			return toolchain.VerifyResult{}, fmt.Errorf("%w: %s", sandbox.ErrBadRequest, ensureErr.Error())
		}
	} else if stack == "nextjs" {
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
	res, err := VerifyNodeJS(ctx, toolchainDir, files, l.daemon.toolchains.verifyOptions(routes))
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
		return toolchain.DependencyAuditReport{}, mapLocalError(err)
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
		return toolchain.TestRunResult{}, mapLocalError(err)
	}
	if stack == "react" {
		if ensureErr := l.daemon.toolchains.EnsureFrontendPackages(ctx); ensureErr != nil {
			return toolchain.TestRunResult{}, fmt.Errorf("%w: %s", sandbox.ErrBadRequest, ensureErr.Error())
		}
	} else if stack == "nextjs" {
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
		return toolchain.RuntimeStatus{}, mapLocalError(err)
	}
	if stack == "react" {
		if ensureErr := l.daemon.toolchains.EnsureFrontendPackages(ctx); ensureErr != nil {
			return toolchain.RuntimeStatus{}, fmt.Errorf("%w: %s", sandbox.ErrBadRequest, ensureErr.Error())
		}
	} else if stack == "nextjs" {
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

func (l *LocalSandbox) ProxyRuntime(ctx context.Context, project, method, tailPath, rawQuery string, headers http.Header, body []byte) (*http.Response, error) {
	if l == nil || l.daemon == nil || l.daemon.runtime == nil {
		return nil, sandbox.ErrNotConfigured
	}
	if !domain.ValidProjectID(project) {
		return nil, fmt.Errorf("%w: invalid project", sandbox.ErrBadRequest)
	}
	if !strings.HasPrefix(tailPath, "/") {
		tailPath = "/" + tailPath
	}
	target := tailPath
	if rawQuery != "" {
		target += "?" + rawQuery
	}
	var bodyReader io.Reader
	if len(body) > 0 {
		bodyReader = strings.NewReader(string(body))
	}
	req, err := http.NewRequestWithContext(ctx, method, target, bodyReader)
	if err != nil {
		return nil, err
	}
	for k, vals := range headers {
		for _, v := range vals {
			req.Header.Add(k, v)
		}
	}
	rec := httptest.NewRecorder()
	l.daemon.runtime.Proxy(rec, req, project, tailPath)
	return rec.Result(), nil
}
