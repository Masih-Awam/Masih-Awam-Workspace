package sandboxd

import (
	"context"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestNextJSBrowserCheckRejectsHTTP404(t *testing.T) {
	nodePath, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node.js is not installed")
	}
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 is not installed")
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skipf("cannot reserve a local test port: %v", err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}

	workDir := t.TempDir()
	videoDir := filepath.Join(workDir, "video")
	playwrightDir := filepath.Join(videoDir, "node_modules", "playwright-core")
	if err := os.MkdirAll(filepath.Join(videoDir, ".cache"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(playwrightDir, 0o755); err != nil {
		t.Fatal(err)
	}
	chrome := filepath.Join(videoDir, ".cache", "chromium")
	if err := os.WriteFile(chrome, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	playwright := `module.exports = { chromium: { launch: async () => ({
  newContext: async () => ({
    route: async () => {},
    newPage: async () => ({
      on: () => {},
      goto: async () => ({ ok: () => false, status: () => 404 }),
      waitForTimeout: async () => {},
      evaluate: async () => true,
      close: async () => {},
    }),
    close: async () => {},
  }),
  close: async () => {},
}) } };
`
	if err := os.WriteFile(filepath.Join(playwrightDir, "package.json"), []byte(`{"main":"index.js"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(playwrightDir, "index.js"), []byte(playwright), 0o644); err != nil {
		t.Fatal(err)
	}
	serverScript := `#!/bin/sh
if [ "$1" = build ]; then exit 0; fi
exec python3 -c 'import os; from http.server import BaseHTTPRequestHandler, HTTPServer
class H(BaseHTTPRequestHandler):
 def do_GET(self):
  self.send_response(200 if self.path == "/api/health" else 404); self.end_headers()
 def log_message(self, *args): pass
HTTPServer(("127.0.0.1", int(os.environ["NEXT_PORT"])), H).serve_forever()'
`
	nextBin := filepath.Join(workDir, "next")
	if err := os.WriteFile(nextBin, []byte(serverScript), 0o755); err != nil {
		t.Fatal(err)
	}
	checkPath := filepath.Join(workDir, ".mawam-browser-check.mjs")
	if err := os.WriteFile(checkPath, []byte(browserCheckScript), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(context.Background(), nodePath, checkPath)
	cmd.Dir = workDir
	cmd.Env = []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + workDir,
		"NEXT_MODE=true",
		"NEXT_PORT=" + strconv.Itoa(port),
		"NEXT_BIN=" + nextBin,
		"VIDEO_TOOLCHAIN_DIR=" + videoDir,
		"DIST_DIR=" + filepath.Join(workDir, "dist"),
		"ROUTES=[\"/missing\"]",
		"VIEWPORTS=[{\"name\":\"1440x900\",\"width\":1440,\"height\":900}]",
	}
	output, runErr := cmd.CombinedOutput()
	if runErr == nil {
		t.Fatalf("expected a 404 route to fail browser verification; output: %s", output)
	}
	if !strings.Contains(string(output), browserResultMarker) || !strings.Contains(string(output), `"ok":false`) || !strings.Contains(string(output), "HTTP 404") {
		t.Fatalf("404 route was not reported as a browser failure: %s", output)
	}
}
