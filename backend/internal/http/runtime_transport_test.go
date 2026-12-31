package httpapi_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
)

type liveRuntimeSandbox struct {
	fakeSandbox
	upstream *url.URL
	client   *http.Client
}

func (l *liveRuntimeSandbox) ProxyRuntime(ctx context.Context, _ string, method, tailPath, rawQuery string, headers http.Header, body []byte) (*http.Response, error) {
	target := l.upstream.String() + tailPath
	if rawQuery != "" {
		target += "?" + rawQuery
	}
	req, err := http.NewRequestWithContext(ctx, method, target, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	for k, vals := range headers {
		for _, v := range vals {
			req.Header.Add(k, v)
		}
	}
	client := l.client
	if client == nil {
		client = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	return client.Do(req)
}

func startLiveRuntimeEnv(t *testing.T, upstream *url.URL, reqLimit, respLimit int64) (base string, cookie string, shutdown func()) {
	t.Helper()
	sbx := &liveRuntimeSandbox{upstream: upstream}
	e := newEnv(t, httpapi.Options{
		Sandbox:                        sbx,
		RuntimeProxyRequestLimitBytes:  reqLimit,
		RuntimeProxyResponseLimitBytes: respLimit,
	})
	e.signedIn()
	seedProject(t, e, "proj-live", "backend", `{"id":"proj-live","name":"Live","kind":"backend","stackId":"nodejs","frameworkId":"express","elements":[]}`)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		_ = e.app.Listener(ln)
		close(done)
	}()
	cleanup := func() {
		_ = e.app.Shutdown()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
	}
	return "http://" + ln.Addr().String(), e.jar["mawam_session"], cleanup
}

func TestRuntimeProxyRealTransportStreamingBoundsAndRedirects(t *testing.T) {
	var mu sync.Mutex
	startedSlow := make(chan struct{})
	canceledSlow := make(chan struct{})
	upstream := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/exact":
			w.Header().Set("Content-Type", "application/octet-stream")
			_, _ = w.Write(bytes.Repeat([]byte("a"), 1024))
		case "/chunked":
			fl := w.(http.Flusher)
			for i := 0; i < 8; i++ {
				_, _ = w.Write(bytes.Repeat([]byte("b"), 128))
				fl.Flush()
			}
		case "/chunked-over":
			fl := w.(http.Flusher)
			_, _ = w.Write(bytes.Repeat([]byte("c"), 1024))
			fl.Flush()
			_, _ = w.Write([]byte("x"))
		case "/over-cl":
			w.Header().Set("Content-Length", "1025")
			_, _ = w.Write(bytes.Repeat([]byte("d"), 1025))
		case "/zero":
			w.WriteHeader(http.StatusOK)
		case "/head":
			w.Header().Set("Content-Length", "50")
			w.Header().Set("Content-Type", "text/plain")
			if r.Method != http.MethodHead {
				_, _ = w.Write(bytes.Repeat([]byte("h"), 50))
			}
		case "/range":
			data := bytes.Repeat([]byte("0123456789"), 10)
			http.ServeContent(w, r, "file.bin", time.Unix(1, 0), bytes.NewReader(data))
		case "/download":
			w.Header().Set("Content-Disposition", `attachment; filename="report.bin"`)
			w.Header().Set("Content-Type", "application/octet-stream")
			_, _ = w.Write([]byte("download-body"))
		case "/truncated":
			hj, ok := w.(http.Hijacker)
			if !ok {
				t.Error("hijack unsupported")
				return
			}
			conn, buf, err := hj.Hijack()
			if err != nil {
				return
			}
			_, _ = buf.WriteString("HTTP/1.1 200 OK\r\nContent-Length: 100\r\nContent-Type: text/plain\r\n\r\n0123456789")
			_ = buf.Flush()
			_ = conn.Close()
		case "/redirect":
			raw := r.URL.Query().Get("loc")
			if raw == "" {
				raw = "/api/v1/runtime/proj-live/next"
			}
			w.Header().Set("Location", raw)
			w.WriteHeader(http.StatusFound)
		case "/slow":
			w.Header().Set("Content-Length", "1000000")
			mu.Lock()
			select {
			case <-startedSlow:
			default:
				close(startedSlow)
			}
			mu.Unlock()
			fl := w.(http.Flusher)
			_, _ = w.Write(bytes.Repeat([]byte("s"), 1024))
			fl.Flush()
			<-r.Context().Done()
			select {
			case <-canceledSlow:
			default:
				close(canceledSlow)
			}
		default:
			http.NotFound(w, r)
		}
	})}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = upstream.Serve(ln) }()
	defer func() { _ = upstream.Close() }()
	upURL, _ := url.Parse("http://" + ln.Addr().String())

	base, cookie, shutdown := startLiveRuntimeEnv(t, upURL, 64, 1024)
	defer shutdown()
	client := &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	do := func(method, path, body string, headers map[string]string) (*http.Response, []byte, error) {
		req, err := http.NewRequest(method, base+path, strings.NewReader(body))
		if err != nil {
			return nil, nil, err
		}
		req.Header.Set("Cookie", "mawam_session="+cookie)
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		resp, err := client.Do(req)
		if err != nil {
			return nil, nil, err
		}
		defer resp.Body.Close()
		raw, readErr := io.ReadAll(resp.Body)
		return resp, raw, readErr
	}

	resp, raw, err := do("GET", "/api/v1/runtime/proj-live/exact", "", nil)
	if err != nil || resp.StatusCode != 200 || len(raw) != 1024 {
		t.Fatalf("exact limit failed: resp=%v err=%v len=%d", resp, err, len(raw))
	}
	resp, raw, err = do("GET", "/api/v1/runtime/proj-live/chunked", "", nil)
	if err != nil || resp.StatusCode != 200 || len(raw) != 1024 {
		t.Fatalf("chunked exact failed: resp=%v err=%v len=%d", resp, err, len(raw))
	}
	resp, raw, err = do("GET", "/api/v1/runtime/proj-live/chunked-over", "", nil)
	if err != nil || resp.StatusCode != 502 || !strings.Contains(string(raw), "runtime_response_too_large") {
		t.Fatalf("chunked over limit must 502: status=%v err=%v body=%s", resp, err, raw)
	}
	resp, raw, err = do("GET", "/api/v1/runtime/proj-live/over-cl", "", nil)
	if err != nil || resp.StatusCode != 502 || !strings.Contains(string(raw), "runtime_response_too_large") {
		t.Fatalf("content-length over limit must 502: status=%v err=%v body=%s", resp, err, raw)
	}
	resp, raw, err = do("GET", "/api/v1/runtime/proj-live/zero", "", nil)
	if err != nil || resp.StatusCode != 200 || len(raw) != 0 {
		t.Fatalf("zero-length failed: status=%v err=%v len=%d", resp, err, len(raw))
	}
	resp, raw, err = do("HEAD", "/api/v1/runtime/proj-live/head", "", nil)
	if err != nil || resp.StatusCode != 200 || len(raw) != 0 || resp.Header.Get("Content-Length") != "50" {
		t.Fatalf("HEAD failed: status=%v err=%v len=%d cl=%q", resp, err, len(raw), resp.Header.Get("Content-Length"))
	}
	resp, raw, err = do("GET", "/api/v1/runtime/proj-live/range", "", map[string]string{"Range": "bytes=10-19"})
	if err != nil || resp.StatusCode != 206 || string(raw) != "0123456789" || !strings.Contains(resp.Header.Get("Content-Range"), "bytes 10-19/100") {
		t.Fatalf("range failed: status=%v err=%v body=%q cr=%q", resp, err, raw, resp.Header.Get("Content-Range"))
	}
	resp, raw, err = do("GET", "/api/v1/runtime/proj-live/download", "", nil)
	if err != nil || resp.StatusCode != 200 || string(raw) != "download-body" || !strings.Contains(resp.Header.Get("Content-Disposition"), "report.bin") {
		t.Fatalf("download failed: status=%v err=%v body=%q cd=%q", resp, err, raw, resp.Header.Get("Content-Disposition"))
	}
	resp, _, readErr := do("GET", "/api/v1/runtime/proj-live/truncated", "", nil)
	if readErr == nil && resp.StatusCode == 200 {
		t.Fatal("truncated upstream response appeared as complete success")
	}
	// Oversized request body rejected before sandbox invocation.
	resp, raw, err = do("POST", "/api/v1/runtime/proj-live/exact", strings.Repeat("x", 65), nil)
	if err != nil || resp.StatusCode != 413 {
		t.Fatalf("oversized request must 413: status=%v err=%v body=%s", resp, err, raw)
	}
	// Redirect normalization: accepted in-scope and encoded traversal rejected (header omitted).
	resp, raw, err = do("GET", "/api/v1/runtime/proj-live/redirect?loc="+url.QueryEscape("/next?x=1"), "", nil)
	if err != nil || resp.StatusCode != 302 || !strings.HasPrefix(resp.Header.Get("Location"), "/api/v1/runtime/proj-live/next") {
		t.Fatalf("in-scope redirect mismatch: status=%v loc=%q err=%v body=%s", resp.StatusCode, resp.Header.Get("Location"), err, raw)
	}
	resp, _, err = do("GET", "/api/v1/runtime/proj-live/redirect?loc="+url.QueryEscape("/%2e%2e/escape"), "", nil)
	if err != nil || resp.StatusCode != 302 || resp.Header.Get("Location") != "" {
		t.Fatalf("encoded traversal redirect must drop Location: status=%v loc=%q err=%v", resp.StatusCode, resp.Header.Get("Location"), err)
	}
	// Slow streaming upstream cancellation: client disconnects after reading a prefix; proxy must cancel upstream.
	ctx, cancel := context.WithCancel(context.Background())
	req, _ := http.NewRequestWithContext(ctx, "GET", base+"/api/v1/runtime/proj-live/slow", nil)
	req.Header.Set("Cookie", "mawam_session="+cookie)
	respSlow, slowErr := client.Do(req)
	if slowErr != nil {
		t.Fatalf("slow request setup failed: %v", slowErr)
	}
	<-startedSlow
	buf := make([]byte, 16)
	if _, err := io.ReadFull(respSlow.Body, buf); err != nil {
		t.Fatalf("expected initial slow upstream bytes: %v", err)
	}
	cancel()
	_ = respSlow.Body.Close()
	select {
	case <-canceledSlow:
	case <-time.After(3 * time.Second):
		t.Fatal("upstream slow request was not canceled after client disconnect")
	}
	_ = fmt.Sprintf("")
}
