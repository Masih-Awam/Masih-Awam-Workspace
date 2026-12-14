package sandboxd

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

// RunnerClient forwards untrusted workload execution from the trusted sandbox daemon
// to the isolated runner service using a separate runner credential.
type RunnerClient struct {
	baseURL *url.URL
	token   string
	http    *http.Client
}

// NewRunnerClient creates a client pointing at the isolated runner service.
func NewRunnerClient(baseURL, token string) (*RunnerClient, error) {
	u, err := url.Parse(strings.TrimRight(baseURL, "/"))
	if err != nil {
		return nil, err
	}
	return &RunnerClient{
		baseURL: u,
		token:   token,
		http:    &http.Client{Timeout: 10 * time.Minute},
	}, nil
}

func (c *RunnerClient) forwardJSON(ctx context.Context, method, path string, body any) (int, []byte, error) {
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return 0, nil, err
		}
		reader = bytes.NewReader(b)
	}
	target := strings.TrimRight(c.baseURL.String(), "/") + path
	req, err := http.NewRequestWithContext(ctx, method, target, reader)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, toolchain.MaxBuildPayload))
	if err != nil {
		return 0, nil, err
	}
	return resp.StatusCode, raw, nil
}

func writeRawJSON(w http.ResponseWriter, status int, raw []byte) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(raw)
}

// Health checks whether the isolated runner service answers GET /healthz.
func (c *RunnerClient) Health(ctx context.Context) bool {
	status, _, err := c.forwardJSON(ctx, http.MethodGet, "/healthz", nil)
	return err == nil && status == http.StatusOK
}

func (c *RunnerClient) ForwardVerify(w http.ResponseWriter, r *http.Request, stack string, req toolchain.VerifyRequest) {
	status, raw, err := c.forwardJSON(r.Context(), http.MethodPost, "/v1/workloads/verify/"+url.PathEscape(stack), req)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "runner_unavailable", "message": err.Error()})
		return
	}
	writeRawJSON(w, status, raw)
}

func (c *RunnerClient) ForwardTest(w http.ResponseWriter, r *http.Request, stack string, req toolchain.TestRunRequest) {
	status, raw, err := c.forwardJSON(r.Context(), http.MethodPost, "/v1/workloads/test/"+url.PathEscape(stack), req)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "runner_unavailable", "message": err.Error()})
		return
	}
	writeRawJSON(w, status, raw)
}

func (c *RunnerClient) ForwardRuntimeStart(w http.ResponseWriter, r *http.Request, project string, req toolchain.RuntimeStartRequest) {
	status, raw, err := c.forwardJSON(r.Context(), http.MethodPost, "/v1/workloads/runtime/"+url.PathEscape(project)+"/start", req)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "runner_unavailable", "message": err.Error()})
		return
	}
	writeRawJSON(w, status, raw)
}

func (c *RunnerClient) ForwardRuntimeStop(w http.ResponseWriter, r *http.Request, project string) {
	status, raw, err := c.forwardJSON(r.Context(), http.MethodPost, "/v1/workloads/runtime/"+url.PathEscape(project)+"/stop", nil)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "runner_unavailable", "message": err.Error()})
		return
	}
	writeRawJSON(w, status, raw)
}

func (c *RunnerClient) ForwardRuntimeStatus(w http.ResponseWriter, r *http.Request, project string) {
	status, raw, err := c.forwardJSON(r.Context(), http.MethodGet, "/v1/workloads/runtime/"+url.PathEscape(project)+"/status", nil)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "runner_unavailable", "message": err.Error()})
		return
	}
	writeRawJSON(w, status, raw)
}

func (c *RunnerClient) ForwardRuntimeListStatuses(w http.ResponseWriter, r *http.Request) {
	status, raw, err := c.forwardJSON(r.Context(), http.MethodGet, "/v1/workloads/runtime/statuses", nil)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "runner_unavailable", "message": err.Error()})
		return
	}
	writeRawJSON(w, status, raw)
}

// ProxyVideoRender forwards video render requests to the runner service.
func (c *RunnerClient) ProxyVideoRender(w http.ResponseWriter, r *http.Request) {
	proxy := &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(c.baseURL)
			pr.Out.URL.Path = "/v1/workloads/video/render"
			pr.Out.URL.RawPath = ""
			stripHopByHopHeaders(pr.Out.Header)
			stripInternalProxyHeaders(pr.Out.Header)
			pr.Out.Header.Set("Authorization", "Bearer "+c.token)
		},
		ErrorHandler: func(rw http.ResponseWriter, _ *http.Request, proxyErr error) {
			writeJSON(rw, http.StatusBadGateway, map[string]string{
				"error":   "runner_unavailable",
				"message": proxyErr.Error(),
			})
		},
	}
	proxy.ServeHTTP(w, r)
}

// ProxyRuntime forwards runtime HTTP preview requests to the runner service while
// enforcing the Issue #13 credential-boundary filtering invariants.
func (c *RunnerClient) ProxyRuntime(w http.ResponseWriter, r *http.Request, project, tail string) {
	if !strings.HasPrefix(tail, "/") {
		tail = "/" + tail
	}
	proxy := &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(c.baseURL)
			pr.Out.URL.Path = "/v1/workloads/runtime/" + project + "/proxy" + tail
			pr.Out.URL.RawPath = ""
			pr.Out.URL.RawQuery = pr.In.URL.RawQuery

			stripHopByHopHeaders(pr.Out.Header)
			stripInternalProxyHeaders(pr.Out.Header)
			if filtered := filterAppCookies(pr.Out.Header.Values("Cookie")); filtered != "" {
				pr.Out.Header.Set("Cookie", filtered)
			} else {
				pr.Out.Header.Del("Cookie")
			}
			pr.Out.Header.Set(RunnerTokenHeader, c.token)
		},
		ErrorHandler: func(rw http.ResponseWriter, _ *http.Request, proxyErr error) {
			writeJSON(rw, http.StatusBadGateway, map[string]string{
				"error":   "runtime_proxy_error",
				"message": proxyErr.Error(),
			})
		},
	}
	proxy.ServeHTTP(w, r)
}
