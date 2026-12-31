package execbroker

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandboxd"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
)

const (
	previewIdleTimeout       = 10 * time.Minute
	maxActivePreviewsGlobal  = 2
	maxPreviewLogBytes       = 128 * 1024
	maxPreviewProxyBodyBytes = 2 * 1024 * 1024
	PreviewCSPHeader         = "sandbox allow-scripts allow-forms; default-src 'self' 'unsafe-inline' data: blob:; connect-src 'none'; frame-ancestors 'self'; object-src 'none'; base-uri 'none'; form-action 'self'"
)

var (
	ErrPreviewNotRunning       = errors.New("preview server is not running for this project")
	ErrPreviewBlocked          = errors.New("preview is not supported or blocked for this project")
	ErrPreviewRedirectBlocked  = errors.New("preview HTTP redirects are blocked by strict isolation policy")
	ErrPreviewRequestTooLarge  = errors.New("preview request body exceeds proxy limit")
	ErrPreviewResponseTooLarge = errors.New("preview response body exceeds proxy limit")
)

// previewBridgeScript renders the opt-in DOM picker bridge. Messages are accepted only
// from the embedding parent window, and picks are posted only to the configured parent
// origin (never a wildcard).
func previewBridgeScript(parentOrigin string) string {
	quotedOrigin, _ := json.Marshal(parentOrigin)
	return `<script>(function(){var active=false;var targetOrigin=` + string(quotedOrigin) + `||(window.location.origin&&window.location.origin!=="null"?window.location.origin:"");window.addEventListener("message",function(e){if(e.source!==window.parent)return;if(targetOrigin&&e.origin!==targetOrigin)return;if(e.data&&e.data.type==="mawam:agentation-toggle"){active=!!e.data.active;document.documentElement.style.outline=active?"2px dashed #38bdf8":"";}});document.addEventListener("click",function(e){if(!active)return;e.preventDefault();e.stopPropagation();var el=e.target;var sel=el.id?"#"+el.id:(el.tagName?el.tagName.toLowerCase():"body");if(!el.id&&el.className&&typeof el.className==="string"){var cls=el.className.trim().split(/\s+/).filter(Boolean).slice(0,2);if(cls.length)sel+="."+cls.join(".");}if(targetOrigin){window.parent.postMessage({type:"mawam:agentation-pick",selector:sel.slice(0,256),tagName:(el.tagName||"").toLowerCase(),elementText:(el.innerText||"").trim().slice(0,256),route:window.location.pathname||"/"},targetOrigin);}},true);})();</script>`
}

// PreviewStatus captures the live/stale state of a project's sandboxed preview server.
type PreviewStatus struct {
	ProjectID      string     `json:"projectId"`
	Running        bool       `json:"running"`
	Stale          bool       `json:"stale"`
	Revision       int64      `json:"revision"`
	LatestRevision int64      `json:"latestRevision"`
	TreeDigest     string     `json:"treeDigest,omitempty"`
	Profile        string     `json:"profile,omitempty"`
	WorkloadKind   string     `json:"workloadKind,omitempty"`
	GrantID        string     `json:"grantId,omitempty"`
	SandboxDriver  string     `json:"sandboxDriver,omitempty"`
	Provenance     string     `json:"provenance,omitempty"`
	ProxyBaseURL   string     `json:"proxyBaseUrl,omitempty"`
	StartedAt      *time.Time `json:"startedAt,omitempty"`
	Error          string     `json:"error,omitempty"`
}

// PreviewProxyResponse holds the mediated HTTP response from the Unix-socket preview server.
type PreviewProxyResponse struct {
	StatusCode  int
	ContentType string
	Body        []byte
}

type previewEntry struct {
	projectID    string
	actorID      string
	credentialID string
	grantID      string
	profile      string
	workloadKind string
	revision     int64
	treeDigest   string
	driver       string
	workDir      string
	sockDir      string
	sockPath     string
	cacheRelease func()
	leaseRelease func()
	expiryTimer  *time.Timer
	cancel       context.CancelFunc
	cleanup      func()
	cmd          *exec.Cmd
	startedAt    time.Time

	mu        sync.Mutex
	closed    bool
	lastUsed  time.Time
	logBuf    []byte
	truncated bool
	exitErr   string
}

func (e *previewEntry) Write(p []byte) (int, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(p) == 0 {
		return 0, nil
	}
	sanitized := sanitizeWorkDirText(string(p), e.workDir)
	rem := maxPreviewLogBytes - len(e.logBuf)
	if rem > 0 {
		if len(sanitized) > rem {
			e.logBuf = append(e.logBuf, sanitized[:rem]...)
			e.truncated = true
		} else {
			e.logBuf = append(e.logBuf, sanitized...)
		}
	} else {
		e.truncated = true
	}
	return len(p), nil
}

func (e *previewEntry) close() {
	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		return
	}
	e.closed = true
	e.mu.Unlock()

	if e.expiryTimer != nil {
		e.expiryTimer.Stop()
	}
	if e.cancel != nil {
		e.cancel()
	}
	if e.cmd != nil && e.cmd.Process != nil {
		_ = e.cmd.Process.Kill()
	}
	if e.cleanup != nil {
		e.cleanup()
	}
	if e.leaseRelease != nil {
		e.leaseRelease()
	}
	if e.cacheRelease != nil {
		e.cacheRelease()
	}
	if e.sockDir != "" {
		_ = os.RemoveAll(e.sockDir)
	}
	if e.workDir != "" {
		_ = os.RemoveAll(filepath.Dir(e.workDir))
	}
}

// PreviewManager supervises isolated, Unix-socket-mediated High-Code preview servers.
type PreviewManager struct {
	src              *sourcefiles.Service
	workRoot         string
	caches           *CacheCoordinator
	grants           *GrantStore
	activeQuotaBytes int64

	mu       sync.Mutex
	entries  map[string]*previewEntry
	starting map[string]bool
	stopping bool
	stopCh   chan struct{}
}

// NewPreviewManager constructs a PreviewManager rooted at workRoot.
func NewPreviewManager(src *sourcefiles.Service, workRoot string, caches *CacheCoordinator) *PreviewManager {
	if caches == nil {
		caches = NewCacheCoordinator(workRoot)
	}
	m := &PreviewManager{
		src:              src,
		workRoot:         workRoot,
		caches:           caches,
		activeQuotaBytes: defaultActiveQuotaBytes,
		entries:          make(map[string]*previewEntry),
		starting:         make(map[string]bool),
		stopCh:           make(chan struct{}),
	}
	go m.reapIdleLoop()
	return m
}

// SetGrants attaches the GrantStore for credential- and revision-bound preview authorization.
func (m *PreviewManager) SetGrants(gs *GrantStore) {
	m.mu.Lock()
	m.grants = gs
	m.mu.Unlock()
}

func (m *PreviewManager) reapIdleLoop() {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-m.stopCh:
			return
		case <-t.C:
			var stale []*previewEntry
			now := time.Now()
			m.mu.Lock()
			for pid, e := range m.entries {
				e.mu.Lock()
				idle := e.closed || now.Sub(e.lastUsed) > previewIdleTimeout
				e.mu.Unlock()
				if idle {
					delete(m.entries, pid)
					stale = append(stale, e)
				}
			}
			m.mu.Unlock()
			for _, e := range stale {
				e.close()
			}
		}
	}
}

// Start validates authorization & immutable checked-out workload config, then starts an isolated preview.
func (m *PreviewManager) Start(ctx context.Context, projectID, actorID, credID, grantID string, isOwner bool) (PreviewStatus, error) {
	if m.src == nil {
		return PreviewStatus{}, errors.New("canonical source service is not configured")
	}
	m.mu.Lock()
	if m.stopping {
		m.mu.Unlock()
		return PreviewStatus{}, errors.New("preview manager is shutting down")
	}
	if m.starting[projectID] {
		m.mu.Unlock()
		return PreviewStatus{}, ErrConcurrencyLimit
	}
	activeOther := 0
	for pid, e := range m.entries {
		if pid != projectID {
			e.mu.Lock()
			if !e.closed {
				activeOther++
			}
			e.mu.Unlock()
		}
	}
	if activeOther+len(m.starting) >= maxActivePreviewsGlobal {
		m.mu.Unlock()
		return PreviewStatus{}, ErrConcurrencyLimit
	}
	m.starting[projectID] = true
	gs := m.grants
	m.mu.Unlock()

	defer func() {
		m.mu.Lock()
		delete(m.starting, projectID)
		m.mu.Unlock()
	}()

	if err := m.caches.CheckQuota(projectID); err != nil {
		return PreviewStatus{}, err
	}

	cacheRelease := m.caches.Acquire(projectID)
	runID := uuid.NewString()[:12]
	workDir := filepath.Join(m.workRoot, "previews", projectID, runID, "work")
	sockDir := filepath.Join(os.TempDir(), "mpv-"+runID[:8])
	failClean := func() {
		cacheRelease()
		_ = os.RemoveAll(sockDir)
		_ = os.RemoveAll(filepath.Dir(workDir))
	}
	if err := os.MkdirAll(workDir, 0o750); err != nil {
		failClean()
		return PreviewStatus{}, err
	}
	if err := os.MkdirAll(sockDir, 0o700); err != nil {
		failClean()
		return PreviewStatus{}, err
	}

	rev, digest, err := checkoutToWorkDir(ctx, m.src, projectID, workDir)
	if err != nil {
		failClean()
		return PreviewStatus{}, err
	}
	desc, err := DescribeWorkloadFromDir(workDir, projectID, rev, digest)
	if err != nil {
		failClean()
		return PreviewStatus{}, err
	}
	if !desc.Preview.Supported {
		failClean()
		reason := desc.Preview.Reason
		if reason == "" {
			reason = "workload profile has no HTTP/web preview server"
		}
		return PreviewStatus{}, fmt.Errorf("%w: %s", ErrPreviewBlocked, reason)
	}
	var lease *AdmissionLease
	gid := strings.TrimSpace(grantID)
	if !isOwner || gid != "" {
		if gs == nil {
			failClean()
			return PreviewStatus{}, fmt.Errorf("%w: grant store is not configured", ErrPolicyDenied)
		}
		lease, err = gs.AcquireAdmission(ctx, AuthorizeGrantRequest{
			GrantID:           gid,
			ActorID:           actorID,
			CredentialID:      credID,
			ProjectID:         projectID,
			Capability:        CapabilitySandboxDev,
			TaskID:            "preview",
			ExecutionLocation: ExecutionModeWorkspaceSandbox,
			Revision:          rev,
			TreeDigest:        digest,
		})
		if err != nil {
			failClean()
			return PreviewStatus{}, err
		}
		gid = lease.Grant.ID
	}
	caps := DiscoverCapabilities()
	if strict, reason := StrictExecutionReady(caps.Sandbox); !strict {
		failClean()
		return PreviewStatus{}, fmt.Errorf("%w: %s", ErrSandboxBlocked, reason)
	}

	// Authorize replacement of any existing running preview BEFORE building or stopping it.
	m.mu.Lock()
	prev := m.entries[projectID]
	if prev != nil {
		prev.mu.Lock()
		prevClosed := prev.closed
		prev.mu.Unlock()
		if !prevClosed && !isOwner && (prev.actorID != actorID || prev.credentialID != credID) {
			m.mu.Unlock()
			failClean()
			return PreviewStatus{}, fmt.Errorf("%w: cross-credential preview replacement denied", ErrPolicyDenied)
		}
	}
	m.mu.Unlock()

	isWebPreview := isWebStaticPreviewTool(desc.Preview.Tool)
	var probe ToolProbe
	var webServeRoot string
	var webExtraRO []string
	if isWebPreview {
		buildCtx, buildCancel := context.WithTimeout(ctx, 60*time.Second)
		buildRelease := func() {}
		if lease != nil {
			var bErr error
			buildRelease, bErr = lease.BindCancel(buildCancel)
			if bErr != nil {
				buildCancel()
				failClean()
				return PreviewStatus{}, bErr
			}
		}
		probe, webServeRoot, webExtraRO, err = buildAndPrepareWebPreview(buildCtx, caps, workDir, desc.Preview.Tool, m.activeQuotaBytes)
		buildRelease()
		buildCancel()
		if err != nil {
			failClean()
			return PreviewStatus{}, err
		}
	} else {
		probe, err = VerifyTrustedAdmission(caps, desc.Preview.Tool, false)
		if err != nil {
			failClean()
			return PreviewStatus{}, err
		}
	}

	m.mu.Lock()
	if lease != nil {
		if lErr := lease.Validate(); lErr != nil {
			m.mu.Unlock()
			failClean()
			return PreviewStatus{}, lErr
		}
	}
	prev = m.entries[projectID]
	if prev != nil {
		prev.mu.Lock()
		prevClosed := prev.closed
		prev.mu.Unlock()
		if !prevClosed && !isOwner && (prev.actorID != actorID || prev.credentialID != credID) {
			m.mu.Unlock()
			failClean()
			return PreviewStatus{}, fmt.Errorf("%w: cross-credential preview replacement denied", ErrPolicyDenied)
		}
	}
	delete(m.entries, projectID)
	m.mu.Unlock()
	if prev != nil {
		prev.close()
	}

	cacheDir := filepath.Join(m.workRoot, "caches", projectID)
	if err := os.MkdirAll(cacheDir, 0o750); err != nil {
		failClean()
		return PreviewStatus{}, err
	}
	runCtx, cancel := context.WithCancel(context.Background())
	var leaseRelease func()
	if lease != nil {
		var bErr error
		leaseRelease, bErr = lease.BindCancel(cancel)
		if bErr != nil {
			cancel()
			failClean()
			return PreviewStatus{}, bErr
		}
	}

	limits := sandboxd.DefaultRuntimeLimits()
	var cmd *exec.Cmd
	extraRO := probe.ReadOnlyPaths
	if isWebPreview {
		cmd = exec.CommandContext(runCtx, probe.BinaryPath, "-e", previewStaticServerScript)
		extraRO = webExtraRO
	} else {
		cmd = exec.CommandContext(runCtx, probe.BinaryPath, desc.Preview.Args...)
	}
	cmd.Dir = workDir
	quotaBytes := m.activeQuotaBytes
	if quotaBytes <= 0 {
		quotaBytes = defaultActiveQuotaBytes
	}
	sockPath := filepath.Join(sockDir, "preview.sock")
	previewPort := 0
	if runtime.GOOS == "windows" {
		port, portErr := allocatePreviewPort()
		if portErr != nil {
			cancel()
			failClean()
			return PreviewStatus{}, portErr
		}
		previewPort = port
		sockPath = fmt.Sprintf("127.0.0.1:%d", port)
	}
	env := buildSanitizedToolEnv(probe, sandboxd.SandboxHomeDir(workDir), sandboxd.SandboxTmpDir(workDir), sandboxd.SandboxScratchRoot(workDir), limits.MemoryMB)
	env = append(env, "MAWAM_PREVIEW_SOCKET="+sandboxd.SandboxSocketPath(sockDir))
	if previewPort > 0 {
		env = append(env, fmt.Sprintf("MAWAM_PREVIEW_PORT=%d", previewPort))
	}
	if isWebPreview {
		env = append(env, "MAWAM_PREVIEW_ROOT="+webServeRoot)
	}
	cmd.Env = env

	entry := &previewEntry{
		projectID:    projectID,
		actorID:      actorID,
		credentialID: credID,
		grantID:      gid,
		profile:      desc.Profile,
		workloadKind: desc.WorkloadKind,
		revision:     rev,
		treeDigest:   digest,
		driver:       string(caps.Sandbox.ActiveDriver),
		workDir:      workDir,
		sockDir:      sockDir,
		sockPath:     sockPath,
		cacheRelease: cacheRelease,
		leaseRelease: leaseRelease,
		cancel:       cancel,
		cmd:          cmd,
		startedAt:    time.Now().UTC(),
		lastUsed:     time.Now(),
	}
	cmd.Stdout = entry
	cmd.Stderr = entry

	cleanup, err := sandboxd.PrepareIsolatedWorkload("preview-"+projectID, workDir, cmd, sandboxd.SandboxOptions{
		ToolchainDir:     filepath.Dir(probe.BinaryPath),
		ExtraReadPaths:   extraRO,
		TmpDir:           sandboxd.SandboxTmpDir(workDir),
		SocketBindDir:    sockDir,
		ReadOnlyWorkDir:  true,
		TmpfsSizeBytes:   quotaBytes,
		QuotaScratchDirs: sandboxQuotaDirs,
		IsolateNet:       true,
		Limits:           limits,
	})
	if err != nil {
		entry.cleanup = cleanup
		entry.close()
		return PreviewStatus{}, err
	}
	entry.cleanup = cleanup

	if err := cmd.Start(); err != nil {
		entry.close()
		return PreviewStatus{}, err
	}

	if lease != nil {
		if d := time.Until(lease.Deadline); d > 0 {
			entry.expiryTimer = time.AfterFunc(d, func() {
				entry.close()
			})
		}
	}

	m.mu.Lock()
	m.entries[projectID] = entry
	m.mu.Unlock()

	go func() {
		waitErr := cmd.Wait()
		entry.mu.Lock()
		if waitErr != nil && entry.exitErr == "" {
			entry.exitErr = waitErr.Error()
		}
		entry.mu.Unlock()
		entry.close()
	}()

	// Wait for actual HTTP readiness (HTTP status < 500) over the Unix socket.
	readyDeadline := time.Now().Add(6 * time.Second)
	for time.Now().Before(readyDeadline) {
		readySocket := runtime.GOOS == "windows"
		if !readySocket {
			if _, statErr := os.Stat(entry.sockPath); statErr == nil {
				readySocket = true
			}
		}
		if readySocket {
			if resp, pErr := m.proxyDirect(ctx, entry.sockPath, http.MethodGet, "/health", "", nil, ""); pErr == nil && resp.StatusCode < 500 {
				return m.Status(ctx, projectID)
			}
		}
		entry.mu.Lock()
		closed := entry.closed
		errMsg := entry.exitErr
		entry.mu.Unlock()
		if closed {
			m.removeEntryIfSame(projectID, entry)
			return PreviewStatus{}, fmt.Errorf("preview process exited before HTTP ready: %s", errMsg)
		}
		time.Sleep(50 * time.Millisecond)
	}
	m.removeEntryIfSame(projectID, entry)
	entry.close()
	return PreviewStatus{}, errors.New("preview server timed out waiting for HTTP readiness")
}

func (m *PreviewManager) removeEntryIfSame(projectID string, entry *previewEntry) {
	m.mu.Lock()
	if m.entries[projectID] == entry {
		delete(m.entries, projectID)
	}
	m.mu.Unlock()
}

// Status reports current preview state and whether committed source has moved past the running revision.
func (m *PreviewManager) Status(ctx context.Context, projectID string) (PreviewStatus, error) {
	var latestRev int64
	if m.src != nil {
		if tree, err := m.src.Tree(ctx, projectID); err == nil {
			latestRev = tree.Revision
		}
	}
	m.mu.Lock()
	e := m.entries[projectID]
	m.mu.Unlock()
	if e == nil {
		return PreviewStatus{ProjectID: projectID, Running: false, LatestRevision: latestRev}, nil
	}
	e.mu.Lock()
	running := !e.closed
	errMsg := e.exitErr
	started := e.startedAt
	e.mu.Unlock()

	return PreviewStatus{
		ProjectID:      projectID,
		Running:        running,
		Stale:          running && latestRev > 0 && latestRev != e.revision,
		Revision:       e.revision,
		LatestRevision: latestRev,
		TreeDigest:     e.treeDigest,
		Profile:        e.profile,
		WorkloadKind:   e.workloadKind,
		GrantID:        e.grantID,
		SandboxDriver:  e.driver,
		Provenance:     ProvenanceWorkspaceSandboxDev,
		ProxyBaseURL:   "/api/v1/projects/" + projectID + "/ide/preview/proxy/",
		StartedAt:      &started,
		Error:          errMsg,
	}, nil
}

// Logs returns sanitized preview stdout/stderr from offset.
func (m *PreviewManager) Logs(projectID string, offset int) (string, int, bool, error) {
	m.mu.Lock()
	e := m.entries[projectID]
	m.mu.Unlock()
	if e == nil {
		return "", 0, false, nil
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if offset < 0 || offset > len(e.logBuf) {
		offset = 0
	}
	return string(e.logBuf[offset:]), len(e.logBuf), e.truncated, nil
}

// ProxyHTTP forwards a single bounded HTTP request over the isolated Unix socket, blocking redirects and injecting the dev picker on HTML.
func (m *PreviewManager) ProxyHTTP(ctx context.Context, projectID, method, relPath, rawQuery string, body []byte, contentType string) (PreviewProxyResponse, error) {
	return m.ProxyHTTPForOrigin(ctx, projectID, method, relPath, rawQuery, body, contentType, "")
}

// ProxyHTTPForOrigin is ProxyHTTP with an explicit parent origin used to constrain
// postMessage targets in the injected DOM picker bridge.
func (m *PreviewManager) ProxyHTTPForOrigin(ctx context.Context, projectID, method, relPath, rawQuery string, body []byte, contentType, parentOrigin string) (PreviewProxyResponse, error) {
	m.mu.Lock()
	e := m.entries[projectID]
	m.mu.Unlock()
	if e == nil {
		return PreviewProxyResponse{}, ErrPreviewNotRunning
	}
	e.mu.Lock()
	closed := e.closed
	e.lastUsed = time.Now()
	e.mu.Unlock()
	if closed {
		return PreviewProxyResponse{}, ErrPreviewNotRunning
	}
	resp, err := m.proxyDirect(ctx, e.sockPath, method, relPath, rawQuery, body, contentType)
	if err != nil {
		return PreviewProxyResponse{}, err
	}
	if strings.Contains(strings.ToLower(resp.ContentType), "text/html") && bytes.Contains(bytes.ToLower(resp.Body), []byte("</body>")) {
		idx := bytes.LastIndex(bytes.ToLower(resp.Body), []byte("</body>"))
		var out bytes.Buffer
		out.Write(resp.Body[:idx])
		out.WriteString(previewBridgeScript(parentOrigin))
		out.Write(resp.Body[idx:])
		resp.Body = out.Bytes()
	}
	return resp, nil
}

func (m *PreviewManager) proxyDirect(ctx context.Context, sockPath, method, relPath, rawQuery string, body []byte, contentType string) (PreviewProxyResponse, error) {
	if !strings.HasPrefix(relPath, "/") {
		relPath = "/" + relPath
	}
	targetURL := "http://preview.local" + relPath
	if rawQuery != "" {
		targetURL += "?" + rawQuery
	}
	var bodyReader io.Reader
	if len(body) > 0 {
		if len(body) > maxPreviewProxyBodyBytes {
			return PreviewProxyResponse{}, ErrPreviewRequestTooLarge
		}
		bodyReader = bytes.NewReader(body)
	}
	reqCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, method, targetURL, bodyReader)
	if err != nil {
		return PreviewProxyResponse{}, err
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	client := &http.Client{
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
		Transport: &http.Transport{
			DialContext: func(dCtx context.Context, _, _ string) (net.Conn, error) {
				network := "unix"
				if runtime.GOOS == "windows" {
					network = "tcp"
				}
				return (&net.Dialer{Timeout: 2 * time.Second}).DialContext(dCtx, network, sockPath)
			},
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		return PreviewProxyResponse{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return PreviewProxyResponse{}, ErrPreviewRedirectBlocked
	}
	respBody, err := io.ReadAll(io.LimitReader(resp.Body, maxPreviewProxyBodyBytes+1))
	if err != nil {
		return PreviewProxyResponse{}, err
	}
	if len(respBody) > maxPreviewProxyBodyBytes {
		return PreviewProxyResponse{}, ErrPreviewResponseTooLarge
	}
	return PreviewProxyResponse{
		StatusCode:  resp.StatusCode,
		ContentType: resp.Header.Get("Content-Type"),
		Body:        respBody,
	}, nil
}

// Stop authorizes the caller and stops the preview server for projectID.
func (m *PreviewManager) Stop(projectID, callerActorID, callerCredID string, isOwner bool) error {
	m.mu.Lock()
	e := m.entries[projectID]
	if e == nil {
		m.mu.Unlock()
		return nil
	}
	if !isOwner && (e.actorID != callerActorID || e.credentialID != callerCredID) {
		m.mu.Unlock()
		return fmt.Errorf("%w: cross-credential preview stop denied", ErrPolicyDenied)
	}
	delete(m.entries, projectID)
	m.mu.Unlock()
	e.close()
	return nil
}

// CloseByGrant immediately terminates any running preview bound to grantID.
func (m *PreviewManager) CloseByGrant(grantID string) {
	if grantID == "" {
		return
	}
	var toClose []*previewEntry
	m.mu.Lock()
	for pid, e := range m.entries {
		if e.grantID == grantID {
			delete(m.entries, pid)
			toClose = append(toClose, e)
		}
	}
	m.mu.Unlock()
	for _, e := range toClose {
		e.close()
	}
}

// Shutdown stops the reaper loop and terminates all active preview processes.
func (m *PreviewManager) Shutdown() {
	m.mu.Lock()
	if m.stopping {
		m.mu.Unlock()
		return
	}
	m.stopping = true
	close(m.stopCh)
	var all []*previewEntry
	for pid, e := range m.entries {
		delete(m.entries, pid)
		all = append(all, e)
	}
	m.mu.Unlock()
	for _, e := range all {
		e.close()
	}
}
