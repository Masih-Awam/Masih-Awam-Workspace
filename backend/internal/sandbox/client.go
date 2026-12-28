// Package sandbox is the main app's client for the sandbox service. The app never opens a project's database or runs
// a connector itself: it asks the sandbox, over the private network, with a shared token.
package sandbox

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/dependency"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

var (
	// ErrNotConfigured: no sandbox address was given (a run without Docker).
	ErrNotConfigured = errors.New("the sandbox is not configured")
	// ErrUnavailable: the sandbox did not answer.
	ErrUnavailable = errors.New("the sandbox is not reachable")
	// ErrNotInstalled: the connector for the engine has to be installed first.
	ErrNotInstalled  = errors.New("the connector is not installed")
	ErrUnknownEngine = errors.New("no connector exists for this engine")
	ErrNothingToSkip = errors.New("there is no update to skip")
	// ErrToolchainNotInstalled: the language toolchain has to be installed in the sandbox first.
	ErrToolchainNotInstalled = errors.New("the toolchain is not installed")
	ErrUnknownToolchain      = errors.New("no toolchain exists for this stack")
	// ErrBadRequest: the sandbox refused what was asked (an invalid project id, an unreadable body).
	ErrBadRequest = errors.New("the sandbox refused the request")
	// ErrNoConnection: the project has no saved database connection yet.
	ErrNoConnection = errors.New("the project has no saved database connection")
	// ErrFailed: the sandbox answered, but not with a result.
	ErrFailed = errors.New("the sandbox could not do that")
	// ErrEgressUnavailable: the sandbox could not reach the allowlisted toolchain registry.
	ErrEgressUnavailable = errors.New("toolchain egress unavailable")
	// ErrToolchainDownload: downloading or extracting the toolchain failed.
	ErrToolchainDownload = errors.New("toolchain download failed")
	// ErrToolchainChecksum: SHA-256 verification failed for the downloaded toolchain.
	ErrToolchainChecksum = errors.New("toolchain checksum mismatch")
)

type Client struct {
	base      string
	token     string
	tokenFile string
	http      *http.Client
}

// New returns a client. An empty base means "no sandbox": every call answers ErrNotConfigured.
// The token is read from tokenFile on each call, so the sandbox may create it after the app has started.
func New(base, tokenFile, token string) *Client {
	return &Client{
		base:      strings.TrimRight(base, "/"),
		token:     token,
		tokenFile: tokenFile,
		http:      &http.Client{Timeout: 10 * time.Minute},
	}
}

func (c *Client) bearer() (string, error) {
	if c.token != "" {
		return c.token, nil
	}
	if c.tokenFile == "" {
		return "", ErrNotConfigured
	}
	b, err := os.ReadFile(c.tokenFile)
	if err != nil {
		return "", ErrUnavailable
	}
	return strings.TrimSpace(string(b)), nil
}

type remoteProblem struct {
	Error       string `json:"error"`
	Code        string `json:"code"`
	Message     string `json:"message"`
	Detail      string `json:"detail"`
	Remediation string `json:"remediation"`
	Retryable   bool   `json:"retryable"`
	Phase       string `json:"phase"`
}

func sentinelForRemoteCode(code string) error {
	switch code {
	case dependency.CodeChecksumMismatch, "toolchain_checksum_mismatch":
		return ErrToolchainChecksum
	case dependency.CodeDownloadFailed, "toolchain_download_failed":
		return ErrToolchainDownload
	case dependency.CodeEgressDenied, "sandbox_egress_unavailable":
		return ErrEgressUnavailable
	case dependency.CodeNotInstalled:
		return ErrNotInstalled
	case "toolchain_not_installed":
		return ErrToolchainNotInstalled
	case "unknown_engine":
		return ErrUnknownEngine
	case "unknown_toolchain", dependency.CodeUnknownTarget:
		return ErrUnknownToolchain
	case "nothing_to_skip":
		return ErrNothingToSkip
	case "no_connection":
		return ErrNoConnection
	case "invalid_request", "invalid_body":
		return ErrBadRequest
	}
	return nil
}

func canonicalCode(code string) string {
	if code == "" {
		return ""
	}
	switch code {
	case "toolchain_checksum_mismatch":
		return dependency.CodeChecksumMismatch
	case "toolchain_download_failed":
		return dependency.CodeDownloadFailed
	case "sandbox_egress_unavailable":
		return dependency.CodeEgressDenied
	case "unknown_engine", "unknown_toolchain":
		return dependency.CodeUnknownTarget
	}
	return code
}

func decodeRemoteError(status int, raw []byte) error {
	var p remoteProblem
	_ = json.Unmarshal(raw, &p)
	code := p.Code
	if code == "" {
		code = p.Error
	}
	msg := strings.TrimSpace(p.Message)
	if msg == "" {
		msg = strings.TrimSpace(p.Detail)
	}
	if msg == "" {
		msg = strings.TrimSpace(p.Error)
	}
	// Preserve legacy sentinel compatibility for every pre-existing status branch.
	var sentinel error
	switch status {
	case http.StatusNotFound:
		if p.Error == "unknown_toolchain" || code == "unknown_toolchain" {
			sentinel = ErrUnknownToolchain
		} else {
			sentinel = ErrUnknownEngine
		}
	case http.StatusConflict:
		switch p.Error {
		case "nothing_to_skip":
			sentinel = ErrNothingToSkip
		case "no_connection":
			sentinel = ErrNoConnection
		case "toolchain_not_installed":
			sentinel = ErrToolchainNotInstalled
		default:
			sentinel = ErrNotInstalled
		}
	case http.StatusBadRequest:
		sentinel = ErrBadRequest
	case http.StatusPreconditionFailed:
		if p.Error == "toolchain_not_installed" {
			sentinel = ErrToolchainNotInstalled
		} else {
			sentinel = ErrFailed
		}
	case http.StatusBadGateway:
		switch p.Error {
		case "sandbox_egress_unavailable":
			sentinel = ErrEgressUnavailable
		case "toolchain_checksum_mismatch":
			sentinel = ErrToolchainChecksum
		case "toolchain_download_failed":
			sentinel = ErrToolchainDownload
		}
		if sentinel == nil {
			if s := sentinelForRemoteCode(canonicalCode(code)); s != nil {
				sentinel = s
			} else {
				sentinel = ErrFailed
			}
		}
	default:
		sentinel = sentinelForRemoteCode(canonicalCode(code))
		if sentinel == nil {
			sentinel = ErrFailed
		}
	}
	canon := canonicalCode(code)
	if canon == "" {
		if sentinel != nil {
			return sentinel
		}
		return ErrFailed
	}
	phase := dependency.Phase(strings.TrimSpace(p.Phase))
	de := dependency.New(canon, phase, msg, p.Remediation, p.Retryable, sentinel)
	if de.Message == "" {
		de.Message = strings.ReplaceAll(canon, "_", " ")
	}
	if sentinel != nil {
		return fmt.Errorf("%w: %w", sentinel, de)
	}
	return de
}

// do sends a request and decodes the answer into out (when it is not nil). Status codes become typed errors.
func (c *Client) do(ctx context.Context, method, path string, in, out any) error {
	if c.base == "" {
		return ErrNotConfigured
	}
	token, err := c.bearer()
	if err != nil {
		return err
	}
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	if actor := dependency.ActorFromContext(ctx); actor != "" {
		req.Header.Set("X-Mawam-Dependency-Actor", actor)
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrUnavailable, dependency.New(dependency.CodeSandboxUnavailable, dependency.PhasePreflight, "The sandbox service is not reachable.", "Check `mawam doctor` or the remote sandbox service, then retry.", true, err))
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, toolchain.MaxBuildPayload))
	if err != nil {
		return fmt.Errorf("%w: %w", ErrUnavailable, dependency.New(dependency.CodeSandboxUnavailable, dependency.PhasePreflight, "The sandbox response could not be read.", "Retry the request.", true, err))
	}
	switch resp.StatusCode {
	case http.StatusOK, http.StatusCreated, http.StatusAccepted, http.StatusNoContent:
		if out == nil || resp.StatusCode == http.StatusNoContent {
			return nil
		}
		if err := json.Unmarshal(raw, out); err != nil {
			return ErrFailed
		}
		return nil
	}
	return decodeRemoteError(resp.StatusCode, raw)
}

func (c *Client) List(ctx context.Context) ([]projectdb.Item, error) {
	items := []projectdb.Item{}
	if err := c.do(ctx, http.MethodGet, "/v1/connectors", nil, &items); err != nil {
		return nil, err
	}
	return items, nil
}

func (c *Client) RecheckConnectors(ctx context.Context) ([]projectdb.Item, error) {
	items := []projectdb.Item{}
	if err := c.do(ctx, http.MethodGet, "/v1/connectors?recheck=1", nil, &items); err != nil {
		return nil, err
	}
	return items, nil
}

func (c *Client) Install(ctx context.Context, engine string) (projectdb.Item, error) {
	var item projectdb.Item
	err := c.do(ctx, http.MethodPost, "/v1/connectors/"+url.PathEscape(engine)+"/install", nil, &item)
	return item, err
}

func (c *Client) Skip(ctx context.Context, engine string) (projectdb.Item, error) {
	var item projectdb.Item
	err := c.do(ctx, http.MethodPost, "/v1/connectors/"+url.PathEscape(engine)+"/skip", nil, &item)
	return item, err
}

func (c *Client) Test(ctx context.Context, req projectdb.Request) (projectdb.Result, error) {
	var res projectdb.Result
	err := c.do(ctx, http.MethodPost, "/v1/db/test", req, &res)
	return res, err
}

// SaveConnection stores a project's database connection in the sandbox, encrypted. The password is never read back.
func (c *Client) SaveConnection(ctx context.Context, project string, in projectdb.SaveConnection) (projectdb.ConnectionInfo, error) {
	var info projectdb.ConnectionInfo
	err := c.do(ctx, http.MethodPut, "/v1/projects/"+url.PathEscape(project)+"/connection", in, &info)
	return info, err
}

// Connection says who a project's saved connection points at, or ErrNoConnection.
func (c *Client) Connection(ctx context.Context, project string) (projectdb.ConnectionInfo, error) {
	var info projectdb.ConnectionInfo
	err := c.do(ctx, http.MethodGet, "/v1/projects/"+url.PathEscape(project)+"/connection", nil, &info)
	return info, err
}

// DeleteConnection forgets a project's saved connection.
func (c *Client) DeleteConnection(ctx context.Context, project string) error {
	return c.do(ctx, http.MethodDelete, "/v1/projects/"+url.PathEscape(project)+"/connection", nil, nil)
}

// Data runs one operation on a project's real database with its saved connection.
func (c *Client) Data(ctx context.Context, project string, req projectdb.DataRequest) (projectdb.DataResult, error) {
	var res projectdb.DataResult
	err := c.do(ctx, http.MethodPost, "/v1/projects/"+url.PathEscape(project)+"/data", req, &res)
	return res, err
}

func (c *Client) ListToolchains(ctx context.Context) ([]toolchain.Item, error) {
	items := []toolchain.Item{}
	if err := c.do(ctx, http.MethodGet, "/v1/toolchains", nil, &items); err != nil {
		return nil, err
	}
	return items, nil
}

func (c *Client) RecheckToolchains(ctx context.Context) ([]toolchain.Item, error) {
	items := []toolchain.Item{}
	if err := c.do(ctx, http.MethodGet, "/v1/toolchains?recheck=1", nil, &items); err != nil {
		return nil, err
	}
	return items, nil
}

func (c *Client) StartDependencyOperation(ctx context.Context, req dependency.Request) (dependency.Operation, error) {
	var op dependency.Operation
	err := c.do(ctx, http.MethodPost, "/v1/operations", req, &op)
	return op, err
}

func (c *Client) ListDependencyOperations(ctx context.Context, kind dependency.Kind, targetID string, limit int) ([]dependency.Operation, error) {
	vals := url.Values{}
	if kind != "" {
		vals.Set("kind", string(kind))
	}
	if targetID != "" {
		vals.Set("targetId", targetID)
	}
	if limit > 0 {
		vals.Set("limit", fmt.Sprintf("%d", limit))
	}
	path := "/v1/operations"
	if encoded := vals.Encode(); encoded != "" {
		path += "?" + encoded
	}
	items := []dependency.Operation{}
	if err := c.do(ctx, http.MethodGet, path, nil, &items); err != nil {
		return nil, err
	}
	return items, nil
}

func (c *Client) GetDependencyOperation(ctx context.Context, id string, after int64) (dependency.Operation, error) {
	var op dependency.Operation
	path := "/v1/operations/" + url.PathEscape(id)
	if after > 0 {
		path += fmt.Sprintf("?after=%d", after)
	}
	err := c.do(ctx, http.MethodGet, path, nil, &op)
	return op, err
}

func (c *Client) RetryDependencyOperation(ctx context.Context, id string) (dependency.Operation, error) {
	var op dependency.Operation
	err := c.do(ctx, http.MethodPost, "/v1/operations/"+url.PathEscape(id)+"/retry", nil, &op)
	return op, err
}

func (c *Client) Readiness(ctx context.Context) (toolchain.ReadinessStatus, error) {
	var status toolchain.ReadinessStatus
	err := c.do(ctx, http.MethodGet, "/v1/readiness", nil, &status)
	return status, err
}

func (c *Client) InstallToolchain(ctx context.Context, stack string, profiles ...string) (toolchain.Item, error) {
	var in any
	if len(profiles) > 0 {
		in = toolchain.InstallToolchainRequest{Profiles: profiles}
	}
	var item toolchain.Item
	err := c.do(ctx, http.MethodPost, "/v1/toolchains/"+url.PathEscape(stack)+"/install", in, &item)
	return item, err
}

func (c *Client) VerifyToolchain(ctx context.Context, stack string, files []toolchain.File, routes []string) (toolchain.VerifyResult, error) {
	var res toolchain.VerifyResult
	err := c.do(ctx, http.MethodPost, "/v1/toolchains/"+url.PathEscape(stack)+"/verify", toolchain.VerifyRequest{
		Stack:  stack,
		Files:  files,
		Routes: routes,
	}, &res)
	return res, err
}

func (c *Client) RunToolchainTests(ctx context.Context, stack string, files []toolchain.File, nameRegex string) (toolchain.TestRunResult, error) {
	var res toolchain.TestRunResult
	err := c.do(ctx, http.MethodPost, "/v1/toolchains/"+url.PathEscape(stack)+"/test", toolchain.TestRunRequest{
		Stack:     stack,
		Files:     files,
		NameRegex: nameRegex,
	}, &res)
	return res, err
}

// AuditToolchain returns the dependency graph and npm audit findings for a generated package.json.
func (c *Client) AuditToolchain(ctx context.Context, stack string, packageJSON string) (toolchain.DependencyAuditReport, error) {
	var rep toolchain.DependencyAuditReport
	err := c.do(ctx, http.MethodPost, "/v1/toolchains/"+url.PathEscape(stack)+"/audit", toolchain.DependencyAuditRequest{
		Stack:       stack,
		PackageJSON: packageJSON,
	}, &rep)
	return rep, err
}

func (c *Client) StartRuntime(ctx context.Context, project string, req toolchain.RuntimeStartRequest) (toolchain.RuntimeStatus, error) {
	var st toolchain.RuntimeStatus
	err := c.do(ctx, http.MethodPost, "/v1/runtime/"+url.PathEscape(project)+"/start", req, &st)
	return st, err
}

func (c *Client) StopRuntime(ctx context.Context, project string) (toolchain.RuntimeStatus, error) {
	var st toolchain.RuntimeStatus
	err := c.do(ctx, http.MethodPost, "/v1/runtime/"+url.PathEscape(project)+"/stop", nil, &st)
	return st, err
}

func (c *Client) RuntimeStatus(ctx context.Context, project string) (toolchain.RuntimeStatus, error) {
	var st toolchain.RuntimeStatus
	err := c.do(ctx, http.MethodGet, "/v1/runtime/"+url.PathEscape(project)+"/status", nil, &st)
	return st, err
}

func (c *Client) ListRuntimeStatuses(ctx context.Context) ([]toolchain.RuntimeStatus, error) {
	items := []toolchain.RuntimeStatus{}
	if err := c.do(ctx, http.MethodGet, "/v1/runtime/statuses", nil, &items); err != nil {
		return nil, err
	}
	return items, nil
}

const sandboxTokenHeader = "X-Sandbox-Token"

func isHopByHopOrInternalProxyHeader(name string, connNominated map[string]bool) bool {
	if connNominated[http.CanonicalHeaderKey(name)] {
		return true
	}
	switch http.CanonicalHeaderKey(name) {
	case "Host", "Content-Length", sandboxTokenHeader,
		"Connection", "Keep-Alive", "Proxy-Authenticate", "Proxy-Authorization",
		"Te", "Trailer", "Transfer-Encoding", "Upgrade",
		"Forwarded", "X-Forwarded-For", "X-Forwarded-Host", "X-Forwarded-Proto", "X-Forwarded-Port", "X-Real-Ip":
		return true
	}
	return false
}

func filterAppCookies(cookieVals []string) string {
	if len(cookieVals) == 0 {
		return ""
	}
	parsed := (&http.Request{Header: http.Header{"Cookie": cookieVals}}).Cookies()
	if len(parsed) == 0 {
		return ""
	}
	out := &http.Request{Header: make(http.Header)}
	for _, ck := range parsed {
		if ck.Name == "" || strings.HasPrefix(strings.ToLower(strings.TrimSpace(ck.Name)), "mawam_") {
			continue
		}
		out.AddCookie(ck)
	}
	return out.Header.Get("Cookie")
}

// ProxyRuntime forwards an HTTP request to a running backend process inside the sandbox.
func (c *Client) ProxyRuntime(ctx context.Context, project, method, tailPath, rawQuery string, headers http.Header, body []byte) (*http.Response, error) {
	if c.base == "" {
		return nil, ErrNotConfigured
	}
	token, err := c.bearer()
	if err != nil {
		return nil, err
	}
	if !strings.HasPrefix(tailPath, "/") {
		tailPath = "/" + tailPath
	}
	targetURL := c.base + "/v1/runtime/" + url.PathEscape(project) + "/proxy" + tailPath
	if rawQuery != "" {
		targetURL += "?" + rawQuery
	}
	var reader io.Reader
	if len(body) > 0 {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, targetURL, reader)
	if err != nil {
		return nil, err
	}

	connNominated := make(map[string]bool)
	for _, conn := range headers.Values("Connection") {
		for _, field := range strings.Split(conn, ",") {
			if name := strings.TrimSpace(field); name != "" {
				connNominated[http.CanonicalHeaderKey(name)] = true
			}
		}
	}

	for k, vals := range headers {
		if isHopByHopOrInternalProxyHeader(k, connNominated) || strings.EqualFold(k, "Cookie") {
			continue
		}
		for _, v := range vals {
			req.Header.Add(k, v)
		}
	}
	// Honor RFC 9110 §7.6.1: if Cookie is nominated in Connection, do not reconstruct it.
	if !connNominated["Cookie"] {
		if filteredCookies := filterAppCookies(headers.Values("Cookie")); filteredCookies != "" {
			req.Header.Set("Cookie", filteredCookies)
		}
	}

	// Authenticate to sandboxd with a dedicated internal header so app-level Authorization is preserved.
	req.Header.Set(sandboxTokenHeader, token)

	proxyClient := *c.http
	proxyClient.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	return proxyClient.Do(req)
}

// VideoSceneInput describes a single scene in a multi-scene video render request.
type VideoSceneInput struct {
	HTML      string  `json:"html"`
	DurationS float64 `json:"durationS"`
}

// VideoRenderRequest describes an HTML-to-video render job executed by the sandbox video toolchain.
type VideoRenderRequest struct {
	HTML        string            `json:"html"`
	Scenes      []VideoSceneInput `json:"scenes,omitempty"`
	Width       int               `json:"width"`
	Height      int               `json:"height"`
	FPS         int               `json:"fps"`
	DurationS   float64           `json:"durationS"`
	Format      string            `json:"format,omitempty"`
	AudioBase64 string            `json:"audioBase64,omitempty"`
	AudioExt    string            `json:"audioExt,omitempty"`
}

// RenderVideo asks the sandbox to render an HTML screen to an MP4 stream.
func (c *Client) RenderVideo(ctx context.Context, in VideoRenderRequest) (*http.Response, error) {
	if c.base == "" {
		return nil, ErrNotConfigured
	}
	token, err := c.bearer()
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(in)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/v1/video/render", bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, ErrUnavailable
	}
	if resp.StatusCode == http.StatusConflict {
		_ = resp.Body.Close()
		return nil, ErrToolchainNotInstalled
	}
	if resp.StatusCode >= 400 {
		bodyBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
		if len(bodyBytes) > 0 {
			return nil, errors.New(strings.TrimSpace(string(bodyBytes)))
		}
		return nil, ErrFailed
	}
	return resp, nil
}
