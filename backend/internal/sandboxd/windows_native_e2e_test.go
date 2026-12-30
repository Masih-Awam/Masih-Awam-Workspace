//go:build windows

package sandboxd

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

// TestWindowsNativeWorkloadSmoke exercises installed managed stacks with a real sandboxed
// build/lint/typecheck/test run and a sandboxed loopback preview-style server.
func TestWindowsNativeWorkloadSmoke(t *testing.T) {
	if os.Getenv("MAWAM_WINDOWS_E2E") != "1" {
		t.Skip("set MAWAM_WINDOWS_E2E=1 with MAWAM_SMOKE_STATE pointing to a provisioned toolchain state dir")
	}
	stateDir := strings.TrimSpace(os.Getenv("MAWAM_SMOKE_STATE"))
	if stateDir == "" {
		t.Fatal("MAWAM_SMOKE_STATE is required")
	}
	ts, err := NewToolchainStore(stateDir)
	if err != nil {
		t.Fatalf("open toolchain store: %v", err)
	}
	items, err := ts.List()
	if err != nil {
		t.Fatalf("list toolchains: %v", err)
	}
	byStack := map[string]toolchain.Item{}
	for _, item := range items {
		byStack[item.Stack] = item
	}
	for _, stack := range []string{"nodejs", "ts-lsp", "rust-lsp", "go-lsp", "video"} {
		item, ok := byStack[stack]
		if !ok {
			t.Fatalf("managed stack %s missing from inventory", stack)
		}
		if !item.Supported || item.State != "ready" || !item.Healthy || item.Installed == "" {
			t.Fatalf("managed stack %s is not verified ready: %+v", stack, item)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()
	files := []toolchain.File{
		{Path: "tsconfig.json", Content: `{"compilerOptions":{"target":"ES2022","module":"ESNext","moduleResolution":"Bundler","strict":true,"noEmit":true,"skipLibCheck":true},"include":["src/**/*.ts","test/**/*.ts"]}`},
		{Path: "src/math.ts", Content: "export function add(a: number, b: number): number {\n  return a + b;\n}\n"},
		{Path: "test/math.test.ts", Content: "import { describe, expect, it } from \"vitest\";\nimport { add } from \"../src/math\";\n\ndescribe(\"add\", () => {\n  it(\"adds numbers\", () => {\n    expect(add(2, 3)).toBe(5);\n  });\n});\n"},
	}
	result, err := VerifyNodeJS(ctx, ts.stackDir("nodejs"), files, VerifyOptions{})
	if err != nil {
		t.Fatalf("VerifyNodeJS: %v", err)
	}
	if !result.OK || len(result.Steps) < 3 {
		for _, st := range result.Steps {
			t.Logf("step %s ok=%v output=%s", st.Name, st.OK, st.Output)
		}
		t.Fatalf("managed Node build/lint/typecheck/test verification failed: %s", result.Message)
	}
	for _, st := range result.Steps {
		if st.ID != "lint" && st.ID != "typecheck" && st.ID != "tests" {
			continue
		}
		if !st.OK {
			t.Fatalf("verification step %s failed: %s", st.ID, st.Output)
		}
	}
	t.Logf("VerifyNodeJS passed steps=%d", len(result.Steps))

	// Sandboxed preview-style loopback HTTP server.
	probeLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := probeLn.Addr().(*net.TCPAddr).Port
	_ = probeLn.Close()
	work := t.TempDir()
	home, tmp, err := prepareWorkloadDirs(work)
	if err != nil {
		t.Fatal(err)
	}
	serverScript := fmt.Sprintf(`import http from "node:http";
const port = %d;
const server = http.createServer((req, res) => {
  res.writeHead(200, { "content-type": "application/json" });
  res.end(JSON.stringify({ status: "ok" }));
});
server.listen(port, "127.0.0.1");
`, port)
	if err := os.WriteFile(filepath.Join(work, "server.mjs"), []byte(serverScript), 0o644); err != nil {
		t.Fatal(err)
	}
	nodeBin := nodeStackBinary(ts.stackDir("nodejs"))
	env := append([]string{"PATH=" + sandboxPathEnv(stackRuntimeBinDir(ts.stackDir("nodejs")))}, platformRuntimeEnv(home, tmp)...)
	env = append(env, "HOST=127.0.0.1", fmt.Sprintf("PORT=%d", port))
	runCtx, stop := context.WithCancel(context.Background())
	defer stop()
	cmd := exec.CommandContext(runCtx, nodeBin, "server.mjs")
	cmd.Dir = work
	cmd.Env = env
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	cleanup, err := prepareIsolatedWorkloadWithOptions("windows-preview-probe", work, cmd, SandboxOptions{
		ToolchainDir: ts.stackDir("nodejs"),
		TmpDir:       tmp,
		IsolateNet:   true,
		Limits:       DefaultRuntimeLimits(),
	})
	if err != nil {
		t.Fatalf("prepare preview sandbox: %v", err)
	}
	if err := cmd.Start(); err != nil {
		cleanup()
		t.Fatalf("start preview server: %v", err)
	}
	defer func() {
		stop()
		_ = cmd.Wait()
		cleanup()
	}()
	client := &http.Client{Timeout: 2 * time.Second}
	deadline := time.Now().Add(20 * time.Second)
	var lastErr error
	for time.Now().Before(deadline) {
		resp, gErr := client.Get(fmt.Sprintf("http://127.0.0.1:%d/health", port))
		if gErr == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				t.Logf("sandboxed preview loopback server responded 200 on 127.0.0.1:%d", port)
				return
			}
			lastErr = fmt.Errorf("status %d", resp.StatusCode)
		} else {
			lastErr = gErr
		}
		time.Sleep(250 * time.Millisecond)
	}
	t.Fatalf("sandboxed preview server did not become ready: %v (output: %s)", lastErr, out.String())
}
