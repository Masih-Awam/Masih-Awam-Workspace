package httpapi_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandboxd"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

const productionRuntimeServerScript = `
import http from "node:http";
let aborts = 0;
const server = http.createServer((req, res) => {
  res.on("close", () => { if (!res.writableEnded) aborts += 1; });
  const url = new URL(req.url, "http://127.0.0.1");
  if (url.pathname === "/stats") {
    const body = JSON.stringify({ aborts });
    res.writeHead(200, { "Content-Type": "application/json", "Content-Length": String(Buffer.byteLength(body)) });
    res.end(body);
    return;
  }
  if (url.pathname === "/known-delay") {
    const size = Number(url.searchParams.get("size") || "2000");
    const body = Buffer.alloc(size, "K");
    res.writeHead(200, { "Content-Type": "text/plain", "Content-Length": String(body.length) });
    const half = Math.floor(body.length / 2);
    res.write(body.subarray(0, half));
    setTimeout(() => res.end(body.subarray(half)), 250);
    return;
  }
  if (url.pathname === "/chunked") {
    res.writeHead(200, { "Content-Type": "text/plain" });
    res.write("chunk-one-");
    setTimeout(() => res.end("chunk-two"), 120);
    return;
  }
  if (url.pathname === "/stalled") {
    res.writeHead(200, { "Content-Type": "text/plain" });
    res.write("partial-never-completes");
    return;
  }
  if (url.pathname === "/slow-stream") {
    const total = 200000;
    const chunk = Buffer.alloc(4096, "s");
    let sent = 0;
    res.writeHead(200, { "Content-Type": "text/plain", "Content-Length": String(total) });
    const timer = setInterval(() => {
      if (res.destroyed || res.writableEnded) { clearInterval(timer); return; }
      if (sent >= total) { clearInterval(timer); res.end(); return; }
      sent += chunk.length;
      res.write(chunk);
    }, 20);
    res.on("close", () => clearInterval(timer));
    return;
  }
  if (url.pathname === "/unknown-oversize") {
    res.writeHead(200, { "Content-Type": "text/plain" });
    let sent = 0;
    const chunk = Buffer.alloc(4096, "z");
    const pump = () => {
      while (sent < 267144) {
        sent += chunk.length;
        if (!res.write(chunk)) { res.once("drain", pump); return; }
      }
      res.end();
    };
    pump();
    return;
  }
  if (url.pathname === "/known-oversize") {
    const body = Buffer.alloc(267144, "x");
    res.writeHead(200, { "Content-Type": "text/plain", "Content-Length": String(body.length) });
    res.end(body);
    return;
  }
  if (url.pathname === "/range") {
    res.writeHead(206, {
      "Content-Type": "text/plain",
      "Content-Range": "bytes 0-3/10",
      "Content-Length": "4",
      "Content-Disposition": "attachment; filename=probe.txt",
    });
    res.end("RANG");
    return;
  }
  if (url.pathname === "/head") {
    res.writeHead(200, { "Content-Type": "text/plain", "Content-Length": "123" });
    res.end();
    return;
  }
  if (url.pathname === "/redirect") {
    res.writeHead(302, { "Location": "/next?x=1" });
    res.end();
    return;
  }
  if (url.pathname === "/redirect-encoded") {
    res.writeHead(302, { "Location": "/%2e%2e/escape" });
    res.end();
    return;
  }
  res.writeHead(404, { "Content-Type": "text/plain" });
  res.end("not found");
});
server.listen(Number(process.env.PORT), "127.0.0.1");
`

func newProductionRuntimeTestLocalSandbox(t *testing.T) *sandboxd.LocalSandbox {
	t.Helper()
	nodePath := ""
	for _, candidate := range []string{"/usr/local/bin/node", "/usr/bin/node"} {
		if info, statErr := os.Stat(candidate); statErr == nil && !info.IsDir() {
			nodePath = candidate
			break
		}
	}
	if nodePath == "" {
		found, err := exec.LookPath("node")
		if err != nil {
			t.Skip("node not available in PATH")
		}
		nodePath = found
	}
	tcDir := t.TempDir()
	binDir := filepath.Join(tcDir, "toolchains", "nodejs", "runtime", "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(tcDir, "toolchains", "nodejs", "node_modules", ".bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(nodePath, filepath.Join(binDir, "node")); err != nil {
		t.Fatal(err)
	}
	for _, bin := range []string{"tsc", "biome", "vitest"} {
		if err := os.WriteFile(filepath.Join(tcDir, "toolchains", "nodejs", "node_modules", ".bin", bin), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	rawState := `{"nodejs":{"Installed":"` + toolchain.NodeJSVersion + `","Verified":true,"ProbeVersion":"` + toolchain.NodeJSVersion + `"}}`
	if err := os.WriteFile(filepath.Join(tcDir, "toolchains.json"), []byte(rawState), 0o600); err != nil {
		t.Fatal(err)
	}
	tcStore, err := sandboxd.NewToolchainStore(tcDir)
	if err != nil {
		t.Fatal(err)
	}
	d := sandboxd.New(sandboxd.Config{Token: "runtime-production-test-token-32bytes"}, nil, nil)
	d.SetToolchains(tcStore)
	return sandboxd.NewLocalSandbox(d)
}

func TestLocalSandboxRuntimeTransportProductionPath(t *testing.T) {
	spillDir := t.TempDir()
	t.Setenv("TMPDIR", spillDir)
	local := newProductionRuntimeTestLocalSandbox(t)
	const projectID = "runtime-prod-proj"
	startCtx, cancelStart := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancelStart()
	st, err := local.StartRuntime(startCtx, projectID, toolchain.RuntimeStartRequest{
		Stack: "html",
		Files: []toolchain.File{{Path: "server.mjs", Content: productionRuntimeServerScript}},
	})
	if err != nil {
		t.Fatalf("start real runtime through LocalSandbox: %v", err)
	}
	t.Cleanup(func() { _, _ = local.StopRuntime(context.Background(), projectID) })
	if !st.Running || st.Port <= 0 {
		t.Fatalf("runtime status not running: %+v", st)
	}

	// Direct production adapter check: delayed known-length headers return before body completes
	// (proves LocalSandbox no longer buffers the whole upstream response).
	directCtx, cancelDirect := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancelDirect()
	started := time.Now()
	directResp, err := local.ProxyRuntime(directCtx, projectID, http.MethodGet, "/known-delay", "size=2000", http.Header{}, nil)
	if err != nil {
		t.Fatalf("direct LocalSandbox streaming proxy: %v", err)
	}
	if elapsed := time.Since(started); elapsed >= 200*time.Millisecond {
		t.Fatalf("LocalSandbox.ProxyRuntime buffered delayed response (headers took %v)", elapsed)
	}
	directBody, err := io.ReadAll(directResp.Body)
	_ = directResp.Body.Close()
	if err != nil || directResp.ContentLength != 2000 || len(directBody) != 2000 || string(directBody) != strings.Repeat("K", 2000) {
		t.Fatalf("direct full delayed response failed: len=%d cl=%d err=%v", len(directBody), directResp.ContentLength, err)
	}

	e := newEnv(t, httpapi.Options{
		Sandbox:                        local,
		RuntimeProxyResponseLimitBytes: 262144,
		RuntimeProxyUpstreamTimeout:    1500 * time.Millisecond,
	})
	e.signedIn()
	createProjectForSQLiteTest(t, e, projectID)
	base, shutdown := startRealFiber(t, e)
	defer shutdown()
	cookie := e.jar["mawam_session"]
	client := &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	get := func(path string, headers http.Header, follow func(*http.Response)) (*http.Response, error) {
		req, err := http.NewRequest(http.MethodGet, base+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Cookie", "mawam_session="+cookie)
		for k, vals := range headers {
			for _, v := range vals {
				req.Header.Add(k, v)
			}
		}
		resp, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		if follow != nil {
			follow(resp)
			return resp, nil
		}
		body, readErr := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if readErr != nil {
			return resp, readErr
		}
		resp.Body = io.NopCloser(strings.NewReader(string(body)))
		return resp, nil
	}
	proxyPath := "/api/v1/runtime/" + projectID

	// Full delayed known-length success through Fiber + LocalSandbox (deferred stream must stay alive).
	resp, err := get(proxyPath+"/known-delay?size=2000", nil, nil)
	if err != nil {
		t.Fatalf("delayed known-length proxy request: %v", err)
	}
	bodyBytes, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != 200 || len(bodyBytes) != 2000 || string(bodyBytes) != strings.Repeat("K", 2000) {
		t.Fatalf("delayed known-length response truncated/corrupt: status=%d len=%d", resp.StatusCode, len(bodyBytes))
	}

	// Full success for unknown-length chunked streaming.
	resp, err = get(proxyPath+"/chunked", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	chunkBody, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != 200 || string(chunkBody) != "chunk-one-chunk-two" {
		t.Fatalf("chunked response failed: %d %q", resp.StatusCode, chunkBody)
	}

	// Unknown-length stalled response is bounded by upstream timeout, returns 504, and aborts upstream.
	stalledStart := time.Now()
	resp, err = get(proxyPath+"/stalled", nil, nil)
	if err != nil {
		t.Fatalf("stalled request failed: %v", err)
	}
	stalledBody, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusGatewayTimeout || !strings.Contains(string(stalledBody), "runtime_upstream_timeout") {
		t.Fatalf("stalled unknown response must hit bounded timeout 504, got %d %s", resp.StatusCode, stalledBody)
	}
	if elapsed := time.Since(stalledStart); elapsed > 4*time.Second {
		t.Fatalf("stalled response exceeded bounded timeout: %v", elapsed)
	}
	waitForAborts := func(min int) {
		t.Helper()
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			statsResp, statsErr := get(proxyPath+"/stats", nil, nil)
			if statsErr == nil && statsResp.StatusCode == 200 {
				var stats struct {
					Aborts int `json:"aborts"`
				}
				raw, _ := io.ReadAll(statsResp.Body)
				_ = statsResp.Body.Close()
				if json.Unmarshal(raw, &stats) == nil && stats.Aborts >= min {
					return
				}
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatalf("upstream did not observe abort count >= %d", min)
	}
	waitForAborts(1)

	// Downstream disconnect during slow known-length streaming cancels the upstream request.
	resp, err = get(proxyPath+"/slow-stream", nil, func(r *http.Response) {
		buf := make([]byte, 100)
		_, _ = r.Body.Read(buf)
		_ = r.Body.Close()
	})
	if err != nil {
		t.Fatalf("disconnect request setup failed: %v", err)
	}
	if resp.StatusCode != 200 {
		t.Fatalf("disconnect request status: %d", resp.StatusCode)
	}
	waitForAborts(2)

	// Oversized known/unknown responses fail bounded without consuming full upstream body.
	resp, err = get(proxyPath+"/known-oversize", nil, nil)
	if err != nil {
		t.Fatalf("known oversize request: %v", err)
	}
	overBody, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusBadGateway || !strings.Contains(string(overBody), "runtime_response_too_large") {
		t.Fatalf("known oversized response must be 502 runtime_response_too_large, got %d %s", resp.StatusCode, overBody)
	}
	resp, err = get(proxyPath+"/unknown-oversize", nil, nil)
	if err != nil {
		t.Fatalf("unknown oversize request: %v", err)
	}
	overBody, _ = io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusBadGateway || !strings.Contains(string(overBody), "runtime_response_too_large") {
		t.Fatalf("unknown oversized response must be 502 runtime_response_too_large, got %d %s", resp.StatusCode, overBody)
	}

	if leftovers, _ := filepath.Glob(filepath.Join(spillDir, "mawam-runtime-proxy-*")); len(leftovers) != 0 {
		t.Fatalf("runtime proxy temp spill files were not cleaned up: %v", leftovers)
	}

	// Normal download metadata, range, HEAD and redirects remain intact.
	resp, err = get(proxyPath+"/range", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	rangeBody, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != 206 || string(rangeBody) != "RANG" || resp.Header.Get("Content-Range") != "bytes 0-3/10" || !strings.Contains(resp.Header.Get("Content-Disposition"), "probe.txt") {
		t.Fatalf("range/download behavior changed: %d %q %v", resp.StatusCode, rangeBody, resp.Header)
	}
	headReq, _ := http.NewRequest(http.MethodHead, base+proxyPath+"/head", nil)
	headReq.Header.Set("Cookie", "mawam_session="+cookie)
	headResp, err := client.Do(headReq)
	if err != nil {
		t.Fatal(err)
	}
	_ = headResp.Body.Close()
	if headResp.StatusCode != 200 || headResp.Header.Get("Content-Length") != "123" {
		t.Fatalf("HEAD behavior changed: %d cl=%q", headResp.StatusCode, headResp.Header.Get("Content-Length"))
	}
	resp, err = get(proxyPath+"/redirect", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != 302 || resp.Header.Get("Location") != proxyPath+"/next?x=1" {
		t.Fatalf("redirect normalization changed: %d location=%q", resp.StatusCode, resp.Header.Get("Location"))
	}
	resp, err = get(proxyPath+"/redirect-encoded", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != 302 || resp.Header.Get("Location") != "" {
		t.Fatalf("encoded traversal redirect must drop Location: %d location=%q", resp.StatusCode, resp.Header.Get("Location"))
	}
}
