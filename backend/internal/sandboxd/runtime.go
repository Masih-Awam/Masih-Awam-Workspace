package sandboxd

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/dependency"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

const maxRuntimeLogs = 200

// linkReadOnlyNodeModules creates a writable node_modules directory whose package entries symlink
// to the read-only toolchain store, allowing Vite to write node_modules/.vite-temp in workDir.
func linkReadOnlyNodeModules(srcDir, dstDir string) error {
	if err := os.MkdirAll(dstDir, 0o755); err != nil {
		return err
	}
	entries, err := os.ReadDir(srcDir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if err := linkNodeModulesEntry(filepath.Join(srcDir, entry.Name()), filepath.Join(dstDir, entry.Name())); err != nil {
			return err
		}
	}
	return nil
}

type managedProcess struct {
	projectID      string
	generation     uint64
	stack          string
	dir            string
	port           int
	startedAt      time.Time
	cmd            *exec.Cmd
	running        bool
	lastErr        string
	logs           []string
	done           chan struct{}
	sandboxCleanup func()
}

func (m *managedProcess) appendLog(line string) {
	line = dependency.SanitizeText(strings.TrimRight(line, "\r\n"))
	if line == "" {
		return
	}
	if len(m.logs) >= maxRuntimeLogs {
		copy(m.logs, m.logs[1:])
		m.logs = m.logs[:maxRuntimeLogs-1]
	}
	m.logs = append(m.logs, line)
}

// RuntimeManager supervises generated backend processes on random free ports inside the sandbox.
//
// Per-project lifecycle operations (Start, Stop) are serialized with a per-project mutex
// so concurrent start/stop/restart calls cannot race on process teardown, workdir cleanup,
// or stale generation updates (CWE-362 / CWE-416 prevention).
type RuntimeManager struct {
	mu           sync.Mutex
	opMu         sync.Mutex
	projectLocks map[string]*sync.Mutex
	nextGen      uint64
	procs        map[string]*managedProcess
}

func NewRuntimeManager() *RuntimeManager {
	return &RuntimeManager{
		projectLocks: make(map[string]*sync.Mutex),
		procs:        make(map[string]*managedProcess),
	}
}

// lockProject acquires an exclusive per-project lifecycle lock and returns its unlock function.
// Serializing Start/Stop per projectID prevents overlapping teardown and launch races while
// allowing independent projects to start and stop concurrently.
func (rm *RuntimeManager) lockProject(projectID string) func() {
	rm.opMu.Lock()
	lk, ok := rm.projectLocks[projectID]
	if !ok {
		lk = &sync.Mutex{}
		rm.projectLocks[projectID] = lk
	}
	rm.opMu.Unlock()

	lk.Lock()
	return lk.Unlock
}

// appPortRange is where a React app is served on a port of its own, so it has its own origin. The compose file publishes it.
func appPortRange() (int, int) {
	lo, hi := 9100, 9199
	if v, err := strconv.Atoi(os.Getenv("APP_PORT_MIN")); err == nil && v > 0 {
		lo = v
	}
	if v, err := strconv.Atoi(os.Getenv("APP_PORT_MAX")); err == nil && v >= lo {
		hi = v
	}
	return lo, hi
}

// runtimeBindHost limits generated app processes to loopback. App previews are proxied by
// the Workspace server, so a public BIND_HOST such as 0.0.0.0 must never widen the runtime
// listener to host interfaces. Non-loopback override values are ignored (fail closed).
func runtimeBindHost() string {
	for _, key := range []string{"RUNTIME_BIND_HOST", "BIND_HOST"} {
		v := strings.TrimSpace(os.Getenv(key))
		if v == "" {
			continue
		}
		if ip := net.ParseIP(v); ip != nil && ip.IsLoopback() {
			return v
		}
		if strings.EqualFold(v, "localhost") {
			return "127.0.0.1"
		}
	}
	return "127.0.0.1"
}

// allocateAppPort gives a project a free port of the published range. It starts from a port the project name points to, so the
// same project keeps its address from one start to the next.
func (rm *RuntimeManager) allocateAppPort(projectID string) (int, error) {
	lo, hi := appPortRange()
	size := hi - lo + 1
	sum := 0
	for _, r := range projectID {
		sum = (sum*31 + int(r)) & 0x7fffffff
	}
	rm.mu.Lock()
	taken := make(map[int]bool, len(rm.procs))
	for id, p := range rm.procs {
		if id != projectID && p.running {
			taken[p.port] = true
		}
	}
	rm.mu.Unlock()
	bindHost := runtimeBindHost()
	for i := 0; i < size; i++ {
		port := lo + (sum+i)%size
		if taken[port] {
			continue
		}
		ln, err := net.Listen("tcp", net.JoinHostPort(bindHost, strconv.Itoa(port)))
		if err != nil {
			continue
		}
		_ = ln.Close()
		return port, nil
	}
	return 0, fmt.Errorf("no free port in %d-%d for the app; stop another app first", lo, hi)
}

func allocateFreePort() (int, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer func() { _ = ln.Close() }()
	addr, ok := ln.Addr().(*net.TCPAddr)
	if !ok {
		return 0, errors.New("unexpected listener address type")
	}
	return addr.Port, nil
}

func (rm *RuntimeManager) statusOfLocked(projectID string, p *managedProcess) toolchain.RuntimeStatus {
	if p == nil {
		return toolchain.RuntimeStatus{ProjectID: projectID, Stack: "nodejs", Running: false}
	}
	logsCopy := make([]string, len(p.logs))
	copy(logsCopy, p.logs)
	var started *time.Time
	if !p.startedAt.IsZero() {
		t := p.startedAt
		started = &t
	}
	return toolchain.RuntimeStatus{
		ProjectID: projectID,
		Stack:     p.stack,
		Running:   p.running,
		Port:      p.port,
		StartedAt: started,
		Error:     p.lastErr,
		Logs:      logsCopy,
	}
}

func (rm *RuntimeManager) Status(projectID string) toolchain.RuntimeStatus {
	rm.mu.Lock()
	defer rm.mu.Unlock()
	return rm.statusOfLocked(projectID, rm.procs[projectID])
}

func (rm *RuntimeManager) ListStatuses() []toolchain.RuntimeStatus {
	rm.mu.Lock()
	defer rm.mu.Unlock()
	out := make([]toolchain.RuntimeStatus, 0, len(rm.procs))
	for id, p := range rm.procs {
		out = append(out, rm.statusOfLocked(id, p))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ProjectID < out[j].ProjectID })
	return out
}

// Stop terminates any active runtime process for projectID and removes its work directory.
func (rm *RuntimeManager) Stop(projectID string) toolchain.RuntimeStatus {
	unlock := rm.lockProject(projectID)
	defer unlock()
	return rm.stopLocked(projectID)
}

func (rm *RuntimeManager) stopLocked(projectID string) toolchain.RuntimeStatus {
	rm.mu.Lock()
	p := rm.procs[projectID]
	if p == nil || !p.running || p.cmd == nil || p.cmd.Process == nil {
		if p != nil {
			p.running = false
		}
		st := rm.statusOfLocked(projectID, p)
		rm.mu.Unlock()
		return st
	}
	cmd := p.cmd
	gen := p.generation
	done := p.done
	workDir := p.dir
	rm.mu.Unlock()

	pid := cmd.Process.Pid
	terminateAndVerifyWorkload(pid, done)
	<-done

	if workDir != "" {
		_ = os.RemoveAll(workDir)
	}

	rm.mu.Lock()
	defer rm.mu.Unlock()
	if cur := rm.procs[projectID]; cur != nil && cur.cmd == cmd && cur.generation == gen {
		cur.running = false
	}
	return rm.statusOfLocked(projectID, rm.procs[projectID])
}

func (rm *RuntimeManager) Start(ctx context.Context, projectID, toolchainDir string, req toolchain.RuntimeStartRequest) (toolchain.RuntimeStatus, error) {
	if len(req.Files) == 0 {
		return toolchain.RuntimeStatus{}, errors.New("no published files to start")
	}
	stack := req.Stack
	if stack == "" {
		stack = "nodejs"
	}
	if stack != "nodejs" && stack != "react" && stack != "nextjs" && stack != "html" {
		return toolchain.RuntimeStatus{}, fmt.Errorf("runtime does not support stack %q", stack)
	}

	// Serialize Start/Stop per project so concurrent restarts cannot interleave teardown and launch.
	unlock := rm.lockProject(projectID)
	defer unlock()

	if err := ctx.Err(); err != nil {
		return toolchain.RuntimeStatus{}, err
	}

	// Stop existing process if running.
	rm.stopLocked(projectID)

	rm.mu.Lock()
	rm.nextGen++
	gen := rm.nextGen
	rm.mu.Unlock()

	baseRuntimeDir := filepath.Join(os.TempDir(), "mawam-runtime")
	// 0711 allows isolated workload UIDs to traverse to their own 0700 workDir while
	// preventing directory listing (enumeration) of sibling projects' runtime folders.
	if err := os.MkdirAll(baseRuntimeDir, 0o711); err != nil {
		return toolchain.RuntimeStatus{}, err
	}
	if err := os.Chmod(baseRuntimeDir, 0o711); err != nil {
		return toolchain.RuntimeStatus{}, err
	}
	workDir, err := os.MkdirTemp(baseRuntimeDir, fmt.Sprintf("%s-g%d-", projectID, gen))
	if err != nil {
		return toolchain.RuntimeStatus{}, err
	}
	canonicalDir, err := canonicalWorkloadPath(workDir)
	if err != nil {
		_ = os.RemoveAll(workDir)
		return toolchain.RuntimeStatus{}, err
	}
	workDir = canonicalDir
	if err := os.Chmod(workDir, 0o700); err != nil {
		_ = os.RemoveAll(workDir)
		return toolchain.RuntimeStatus{}, err
	}
	homeDir, tmpDir, err := prepareWorkloadDirs(workDir)
	if err != nil {
		_ = os.RemoveAll(workDir)
		return toolchain.RuntimeStatus{}, err
	}
	lim := DefaultRuntimeLimits()

	for _, f := range req.Files {
		rel, err := cleanRelativePath(f.Path)
		if err != nil {
			return toolchain.RuntimeStatus{}, err
		}
		full := filepath.Join(workDir, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			return toolchain.RuntimeStatus{}, err
		}
		if err := os.WriteFile(full, f.Bytes(), 0o644); err != nil {
			return toolchain.RuntimeStatus{}, err
		}
	}

	if err := linkReadOnlyNodeModules(filepath.Join(toolchainDir, "node_modules"), filepath.Join(workDir, "node_modules")); err != nil {
		return toolchain.RuntimeStatus{}, err
	}

	runtimeBinDir := stackRuntimeBinDir(toolchainDir)
	nodeBin := nodeStackBinary(toolchainDir)
	if _, err := os.Stat(nodeBin); err != nil {
		nodeBin = "node"
	}

	var cmd *exec.Cmd
	if stack == "html" {
		port, err := allocateFreePort()
		if err != nil {
			return toolchain.RuntimeStatus{}, err
		}
		cmd = exec.Command(nodeBin, "server.mjs")
		cmd.Dir = workDir
		baseEnv := append([]string{"PATH=" + sandboxPathEnv(runtimeBinDir)}, platformRuntimeEnv(homeDir, tmpDir)...)
		baseEnv = append(baseEnv, "HOST=127.0.0.1", "PORT="+strconv.Itoa(port), "BASE_PATH=/api/runtime/"+projectID, "NODE_ENV=production")
		cmd.Env = buildWorkloadEnv(baseEnv, nil, lim.MemoryMB)
		return rm.launchProcessWithOptions(ctx, projectID, gen, stack, workDir, toolchainDir, port, cmd, lim)
	}
	if stack == "nextjs" {
		buildStep := runNodeToolStepWithOptions(ctx, workDir, toolchainDir, "next build", []string{"NEXT_TELEMETRY_DISABLED=1"}, nil, DefaultBuildLimits(), "next", "build")
		if !buildStep.OK {
			st := toolchain.RuntimeStatus{
				ProjectID: projectID,
				Stack:     stack,
				Running:   false,
				Error:     "Next.js build failed: " + buildStep.Output,
				Logs:      strings.Split(buildStep.Output, "\n"),
			}
			rm.mu.Lock()
			rm.procs[projectID] = &managedProcess{projectID: projectID, stack: stack, dir: workDir, running: false, lastErr: st.Error, logs: st.Logs}
			rm.mu.Unlock()
			return st, nil
		}
		port, err := rm.allocateAppPort(projectID)
		if err != nil {
			return toolchain.RuntimeStatus{}, err
		}
		nextExe, nextPrefix, nextInvErr := nodeToolInvocation(toolchainDir, workDir, "next", "start", "-H", runtimeBindHost(), "-p", strconv.Itoa(port))
		if nextInvErr != nil {
			return toolchain.RuntimeStatus{}, nextInvErr
		}
		cmd = exec.Command(nextExe, nextPrefix...)
		cmd.Dir = workDir
		combinedEnv := map[string]string{}
		for k, v := range req.Env {
			combinedEnv[k] = v
		}
		for k, v := range req.PublicEnv {
			combinedEnv[k] = v
		}
		baseEnv := append([]string{"PATH=" + sandboxPathEnv(runtimeBinDir)}, platformRuntimeEnv(homeDir, tmpDir)...)
		baseEnv = append(baseEnv, "HOST="+runtimeBindHost(), "PORT="+strconv.Itoa(port), "NEXT_TELEMETRY_DISABLED=1", "NODE_ENV=production")
		cmd.Env = buildWorkloadEnv(baseEnv, combinedEnv, lim.MemoryMB)
		return rm.launchProcessWithOptions(ctx, projectID, gen, stack, workDir, toolchainDir, port, cmd, lim)
	}
	if stack == "react" {
		// The app has a port and an origin of its own, so it lives at the root of it.
		buildStep := runNodeToolStepWithOptions(ctx, workDir, toolchainDir, "vite", nil, nil, DefaultBuildLimits(), "vite", "build", "--base=/")
		if !buildStep.OK {
			st := toolchain.RuntimeStatus{
				ProjectID: projectID,
				Stack:     stack,
				Running:   false,
				Error:     "Vite build failed: " + buildStep.Output,
				Logs:      strings.Split(buildStep.Output, "\n"),
			}
			rm.mu.Lock()
			rm.procs[projectID] = &managedProcess{projectID: projectID, stack: stack, dir: workDir, running: false, lastErr: st.Error, logs: st.Logs}
			rm.mu.Unlock()
			return st, nil
		}

		publicEnv := resolveReactPublicEnv(req)
		envBytes, err := json.Marshal(publicEnv)
		if err != nil {
			envBytes = []byte("{}")
		}
		envJS := "window.__ENV__ = " + string(envBytes) + ";\n"
		if err := os.WriteFile(filepath.Join(workDir, "dist", "env.js"), []byte(envJS), 0o644); err != nil {
			return toolchain.RuntimeStatus{}, err
		}

		port, err := rm.allocateAppPort(projectID)
		if err != nil {
			return toolchain.RuntimeStatus{}, err
		}
		cmd = exec.Command(nodeBin, "server.mjs")
		cmd.Dir = workDir
		baseEnv := append([]string{"PATH=" + sandboxPathEnv(runtimeBinDir)}, platformRuntimeEnv(homeDir, tmpDir)...)
		baseEnv = append(baseEnv, "HOST="+runtimeBindHost(), "PORT="+strconv.Itoa(port), "BASE_PATH=", "NODE_ENV=production")
		cmd.Env = buildWorkloadEnv(baseEnv, publicEnv, lim.MemoryMB)

		// Use allocated port below
		return rm.launchProcessWithOptions(ctx, projectID, gen, stack, workDir, toolchainDir, port, cmd, lim)
	}

	tscArgs := []string{"--noEmit", "false"}
	if _, statErr := os.Stat(filepath.Join(workDir, "tsconfig.build.json")); statErr == nil {
		tscArgs = []string{"-p", "tsconfig.build.json"}
	}
	compileStep := runNodeToolStepWithOptions(ctx, workDir, toolchainDir, "tsc", nil, nil, DefaultBuildLimits(), "tsc", tscArgs...)
	if !compileStep.OK {
		st := toolchain.RuntimeStatus{
			ProjectID: projectID,
			Stack:     stack,
			Running:   false,
			Error:     "TypeScript build failed: " + compileStep.Output,
			Logs:      strings.Split(compileStep.Output, "\n"),
		}
		rm.mu.Lock()
		rm.procs[projectID] = &managedProcess{projectID: projectID, stack: stack, dir: workDir, running: false, lastErr: st.Error, logs: st.Logs}
		rm.mu.Unlock()
		return st, nil
	}

	port, err := allocateFreePort()
	if err != nil {
		return toolchain.RuntimeStatus{}, err
	}

	cmd = exec.Command(nodeBin, "--env-file-if-exists=.env", "dist/server.js")
	cmd.Dir = workDir
	baseEnv := append([]string{"PATH=" + sandboxPathEnv(runtimeBinDir)}, platformRuntimeEnv(homeDir, tmpDir)...)
	baseEnv = append(baseEnv, "HOST=127.0.0.1", "PORT="+strconv.Itoa(port), "NODE_ENV=development")
	cmd.Env = buildWorkloadEnv(baseEnv, req.Env, lim.MemoryMB)
	return rm.launchProcessWithOptions(ctx, projectID, gen, stack, workDir, toolchainDir, port, cmd, lim)
}

func (rm *RuntimeManager) launchProcess(projectID string, gen uint64, stack, workDir string, port int, cmd *exec.Cmd, lim WorkloadLimits) (toolchain.RuntimeStatus, error) {
	return rm.launchProcessWithContext(context.Background(), projectID, gen, stack, workDir, port, cmd, lim)
}

func (rm *RuntimeManager) launchProcessWithContext(ctx context.Context, projectID string, gen uint64, stack, workDir string, port int, cmd *exec.Cmd, lim WorkloadLimits) (toolchain.RuntimeStatus, error) {
	return rm.launchProcessWithOptions(ctx, projectID, gen, stack, workDir, "", port, cmd, lim)
}

func (rm *RuntimeManager) launchProcessWithOptions(ctx context.Context, projectID string, gen uint64, stack, workDir, toolchainDir string, port int, cmd *exec.Cmd, lim WorkloadLimits) (toolchain.RuntimeStatus, error) {
	if err := ctx.Err(); err != nil {
		_ = os.RemoveAll(workDir)
		return toolchain.RuntimeStatus{}, err
	}
	// Landlock ABI >=4 can enforce loopback-only network policy while still allowing the
	// allocated listener port (deny outbound connect, allow bind on port). bwrap's
	// network namespace is unreachable from the host proxy, so shared-net bwrap keeps
	// BindPort policy and relies on loopback-only binding.
	denyEgress := DetectCapabilities().ActiveDriver == DriverLandlock
	sandboxCleanup, err := prepareIsolatedWorkloadWithOptions("runtime:"+projectID, workDir, cmd, SandboxOptions{
		ToolchainDir: toolchainDir,
		TmpDir:       filepath.Join(workDir, ".tmp"),
		IsolateNet:   denyEgress,
		BindPort:     port,
		Limits:       lim,
	})
	if err != nil {
		return toolchain.RuntimeStatus{}, err
	}

	pr, pw := io.Pipe()
	cmd.Stdout = pw
	cmd.Stderr = pw

	if err := cmd.Start(); err != nil {
		sandboxCleanup()
		_ = pw.Close()
		_ = pr.Close()
		return toolchain.RuntimeStatus{}, err
	}

	proc := &managedProcess{
		projectID:      projectID,
		generation:     gen,
		stack:          stack,
		dir:            workDir,
		port:           port,
		startedAt:      time.Now().UTC(),
		cmd:            cmd,
		running:        true,
		done:           make(chan struct{}),
		sandboxCleanup: sandboxCleanup,
	}

	rm.mu.Lock()
	rm.procs[projectID] = proc
	rm.mu.Unlock()

	// Stream logs asynchronously
	go func() {
		scanner := bufio.NewScanner(pr)
		scanner.Buffer(make([]byte, 0, 16*1024), 256*1024)
		for scanner.Scan() {
			line := scanner.Text()
			rm.mu.Lock()
			proc.appendLog(line)
			rm.mu.Unlock()
		}
		_ = pr.Close()
	}()

	// Monitor exit: ensure all descendants in the process group are terminated before releasing resources.
	go func() {
		waitErr := cmd.Wait()
		if cmd.Process != nil {
			_ = terminateProcessGroup(cmd.Process.Pid, syscall.SIGKILL)
		}
		if proc.sandboxCleanup != nil {
			proc.sandboxCleanup()
		}
		_ = pw.Close()
		rm.mu.Lock()
		proc.running = false
		if waitErr != nil && proc.lastErr == "" {
			proc.lastErr = dependency.SanitizeText(waitErr.Error())
		}
		rm.mu.Unlock()
		close(proc.done)
	}()

	// Wait until listening on 127.0.0.1:<port> (up to 8s), respecting context cancellation.
	if port > 0 {
		deadline := time.Now().Add(8 * time.Second)
		targetAddr := fmt.Sprintf("127.0.0.1:%d", port)
		ready := false
		for time.Now().Before(deadline) {
			select {
			case <-ctx.Done():
				terminateAndVerifyWorkload(cmd.Process.Pid, proc.done)
				<-proc.done
				_ = os.RemoveAll(workDir)
				return toolchain.RuntimeStatus{}, ctx.Err()
			case <-proc.done:
				rm.mu.Lock()
				if proc.lastErr == "" {
					proc.lastErr = "process exited before listening"
				}
				st := rm.statusOfLocked(projectID, proc)
				rm.mu.Unlock()
				return st, nil
			default:
			}
			conn, dialErr := net.DialTimeout("tcp", targetAddr, 150*time.Millisecond)
			if dialErr == nil {
				_ = conn.Close()
				ready = true
				break
			}
			select {
			case <-ctx.Done():
				terminateAndVerifyWorkload(cmd.Process.Pid, proc.done)
				<-proc.done
				_ = os.RemoveAll(workDir)
				return toolchain.RuntimeStatus{}, ctx.Err()
			case <-proc.done:
				rm.mu.Lock()
				if proc.lastErr == "" {
					proc.lastErr = "process exited before listening"
				}
				st := rm.statusOfLocked(projectID, proc)
				rm.mu.Unlock()
				return st, nil
			case <-time.After(150 * time.Millisecond):
			}
		}
		if !ready {
			terminateAndVerifyWorkload(cmd.Process.Pid, proc.done)
			<-proc.done
			_ = os.RemoveAll(workDir)
			rm.mu.Lock()
			if proc.lastErr == "" {
				proc.lastErr = fmt.Sprintf("process did not listen on port %d within readiness timeout", port)
			}
			rm.mu.Unlock()
			return toolchain.RuntimeStatus{}, fmt.Errorf("runtime %s failed readiness check on port %d", projectID, port)
		}
	}

	return rm.Status(projectID), nil
}

func (rm *RuntimeManager) Proxy(w http.ResponseWriter, r *http.Request, projectID, tailPath string) {
	rm.mu.Lock()
	p := rm.procs[projectID]
	running := p != nil && p.running && p.port > 0
	port := 0
	if p != nil {
		port = p.port
	}
	rm.mu.Unlock()

	if !running {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{
			"error":   "runtime_stopped",
			"message": "Runtime server is stopped.",
		})
		return
	}

	target, err := url.Parse(fmt.Sprintf("http://127.0.0.1:%d", port))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "invalid_target"})
		return
	}
	if !strings.HasPrefix(tailPath, "/") {
		tailPath = "/" + tailPath
	}

	proxy := &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(target)
			pr.Out.URL.Path = tailPath
			pr.Out.URL.RawPath = ""
			pr.Out.URL.RawQuery = pr.In.URL.RawQuery

			stripHopByHopHeaders(pr.Out.Header)
			stripInternalProxyHeaders(pr.Out.Header)
			if filtered := filterAppCookies(pr.Out.Header.Values("Cookie")); filtered != "" {
				pr.Out.Header.Set("Cookie", filtered)
			} else {
				pr.Out.Header.Del("Cookie")
			}
		},
		ErrorHandler: func(rw http.ResponseWriter, _ *http.Request, proxyErr error) {
			slog.Warn("runtime proxy upstream failed", "project", projectID, "err", dependency.SanitizeText(proxyErr.Error()))
			writeJSON(rw, http.StatusBadGateway, map[string]string{
				"error":   "runtime_proxy_error",
				"message": "The runtime upstream did not answer.",
			})
		},
	}
	proxy.ServeHTTP(w, r)
}

func (d *Daemon) handleStartRuntime(w http.ResponseWriter, r *http.Request) {
	if d.toolchains == nil || d.runtime == nil {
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
	stackDir, err := d.toolchains.RuntimeDir(stack)
	if err != nil {
		writeJSON(w, http.StatusPreconditionFailed, map[string]string{"error": "toolchain_not_installed", "stack": stack})
		return
	}
	if stack == "react" || stack == "nextjs" {
		if ensureErr := d.toolchains.EnsureFrontendPackages(r.Context()); ensureErr != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": ensureErr.Error()})
			return
		}
	}
	st, err := d.runtime.Start(r.Context(), project, stackDir, req)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (d *Daemon) handleStopRuntime(w http.ResponseWriter, r *http.Request) {
	project := r.PathValue("project")
	if !domain.ValidProjectID(project) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_project"})
		return
	}
	if d.runtime == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "runtime_not_configured"})
		return
	}
	writeJSON(w, http.StatusOK, d.runtime.Stop(project))
}

func (d *Daemon) handleStatusRuntime(w http.ResponseWriter, r *http.Request) {
	project := r.PathValue("project")
	if !domain.ValidProjectID(project) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_project"})
		return
	}
	if d.runtime == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "runtime_not_configured"})
		return
	}
	writeJSON(w, http.StatusOK, d.runtime.Status(project))
}

func (d *Daemon) handleListRuntimeStatuses(w http.ResponseWriter, _ *http.Request) {
	if d.runtime == nil {
		writeJSON(w, http.StatusOK, []toolchain.RuntimeStatus{})
		return
	}
	writeJSON(w, http.StatusOK, d.runtime.ListStatuses())
}

func (d *Daemon) handleProxyRuntime(w http.ResponseWriter, r *http.Request) {
	project := r.PathValue("project")
	if !domain.ValidProjectID(project) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_project"})
		return
	}
	prefix := "/v1/runtime/" + project + "/proxy"
	tail := strings.TrimPrefix(r.URL.Path, prefix)
	if tail == "" {
		tail = "/"
	}
	if d.runtime == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "runtime_not_configured"})
		return
	}
	d.runtime.Proxy(w, r, project, tail)
}

// resolveReactPublicEnv enforces the single #18 explicit-public contract at the React runtime boundary.
// It never falls back to the unclassified req.Env map when PublicEnv is absent or explicitly empty.
// Ref: OWASP Secrets Management Cheat Sheet; Vite Env Variables & Modes.
func resolveReactPublicEnv(req toolchain.RuntimeStartRequest) map[string]string {
	if len(req.PublicEnv) == 0 {
		return map[string]string{}
	}
	out := make(map[string]string, len(req.PublicEnv))
	for k, v := range req.PublicEnv {
		out[k] = v
	}
	return out
}

var _ = bytes.NewReader
