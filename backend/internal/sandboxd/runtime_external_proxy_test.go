package sandboxd

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandbox"
)

func TestDaemonExternalRuntimeProxyStreamsBoundsAndPropagatesCancel(t *testing.T) {
	upstreamCtxDone := make(chan struct{}, 1)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/delayed":
			w.Header().Set("Content-Type", "text/plain")
			w.Header().Set("Content-Length", "2000")
			_, _ = w.Write([]byte(strings.Repeat("D", 1000)))
			w.(http.Flusher).Flush()
			time.Sleep(180 * time.Millisecond)
			_, _ = w.Write([]byte(strings.Repeat("D", 1000)))
		case "/stalled":
			w.Header().Set("Content-Type", "text/plain")
			w.WriteHeader(200)
			_, _ = w.Write([]byte("partial"))
			w.(http.Flusher).Flush()
			select {
			case <-r.Context().Done():
				upstreamCtxDone <- struct{}{}
			case <-time.After(3 * time.Second):
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer upstream.Close()
	upstreamURL := strings.TrimPrefix(upstream.URL, "http://")
	host, portStr, ok := strings.Cut(upstreamURL, ":")
	if !ok || host != "127.0.0.1" {
		t.Fatalf("unexpected upstream URL %q", upstream.URL)
	}
	port := 0
	for _, ch := range portStr {
		port = port*10 + int(ch-'0')
	}
	const token = "external-proxy-test-token-32bytes"
	d := New(Config{Token: token}, nil, nil)
	d.runtime.mu.Lock()
	d.runtime.procs["proxy-proj"] = &managedProcess{projectID: "proxy-proj", running: true, port: port}
	d.runtime.mu.Unlock()
	server := httptest.NewServer(d.Handler())
	defer server.Close()
	client := sandbox.New(server.URL, "", token)

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	resp, err := client.ProxyRuntime(ctx, "proxy-proj", http.MethodGet, "/delayed", "", http.Header{}, nil)
	if err != nil {
		t.Fatalf("external delayed proxy: %v", err)
	}
	body, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if err != nil || resp.StatusCode != 200 || len(body) != 2000 || string(body) != strings.Repeat("D", 2000) {
		t.Fatalf("external delayed streaming failed: status=%d len=%d err=%v", resp.StatusCode, len(body), err)
	}

	stallCtx, stallCancel := context.WithCancel(context.Background())
	resp, err = client.ProxyRuntime(stallCtx, "proxy-proj", http.MethodGet, "/stalled", "", http.Header{}, nil)
	if err != nil {
		t.Fatalf("external stalled proxy: %v", err)
	}
	prefix := make([]byte, 7)
	if _, err := io.ReadFull(resp.Body, prefix); err != nil || string(prefix) != "partial" {
		t.Fatalf("read stalled prefix: %q err=%v", prefix, err)
	}
	stallCancel()
	_ = resp.Body.Close()
	select {
	case <-upstreamCtxDone:
	case <-time.After(2 * time.Second):
		t.Fatal("external sandbox cancellation did not propagate to runtime upstream")
	}
}
