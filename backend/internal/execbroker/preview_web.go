package execbroker

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const previewStaticServerScript = `
const http = require("node:http");
const fs = require("node:fs");
const path = require("node:path");
const sock = process.env.MAWAM_PREVIEW_SOCKET;
const previewPort = Number(process.env.MAWAM_PREVIEW_PORT || 0);
const root = path.resolve(process.env.MAWAM_PREVIEW_ROOT || ".");
const mime = {
  ".html": "text/html; charset=utf-8",
  ".js": "application/javascript; charset=utf-8",
  ".mjs": "application/javascript; charset=utf-8",
  ".css": "text/css; charset=utf-8",
  ".json": "application/json; charset=utf-8",
  ".svg": "image/svg+xml",
  ".png": "image/png",
  ".jpg": "image/jpeg",
  ".jpeg": "image/jpeg",
  ".webp": "image/webp",
  ".woff2": "font/woff2",
  ".ico": "image/x-icon",
};
if (previewPort <= 0) { try { if (sock) fs.unlinkSync(sock); } catch {} }
const server = http.createServer((req, res) => {
  const urlPath = decodeURIComponent((req.url || "/").split("?")[0]);
  const clean = path.normalize(urlPath).replace(/^(\.\.(\/|\\|$))+/, "");
  let target = path.join(root, clean === "/" ? "index.html" : clean);
  if (!target.startsWith(root)) { res.writeHead(403); res.end("Forbidden"); return; }
  if (!fs.existsSync(target) || fs.statSync(target).isDirectory()) {
    const idx = path.join(root, "index.html");
    if (fs.existsSync(idx)) target = idx;
    else { res.writeHead(404); res.end("Not Found"); return; }
  }
  const ext = path.extname(target).toLowerCase();
  res.writeHead(200, { "Content-Type": mime[ext] || "application/octet-stream" });
  fs.createReadStream(target).pipe(res);
});
if (previewPort > 0) server.listen(previewPort, "127.0.0.1");
else server.listen(sock);
`

func isWebStaticPreviewTool(tool string) bool {
	return tool == "vite" || tool == "static"
}

const (
	maxInlineAssetBytes = 4 << 20
	maxInlineTotalBytes = 8 << 20
)

type boundedBuffer struct {
	buf       bytes.Buffer
	limit     int
	truncated bool
}

func (b *boundedBuffer) Write(p []byte) (int, error) {
	rem := b.limit - b.buf.Len()
	if rem > 0 {
		if len(p) <= rem {
			b.buf.Write(p)
		} else {
			b.buf.Write(p[:rem])
			b.truncated = true
		}
	} else {
		b.truncated = true
	}
	return len(p), nil
}

func (b *boundedBuffer) String() string {
	if b.truncated {
		return b.buf.String() + "\n...[truncated]"
	}
	return b.buf.String()
}

func buildAndPrepareWebPreview(_ context.Context, caps CapabilityReport, workDir, tool string, _ int64) (ToolProbe, string, []string, error) {
	nodeProbe, err := VerifyTrustedAdmission(caps, "node", false)
	if err != nil {
		return ToolProbe{}, "", nil, fmt.Errorf("%w: node runtime is required for web preview", err)
	}
	extraRO := append([]string(nil), nodeProbe.ReadOnlyPaths...)
	serveRoot := workDir

	if tool == "vite" {
		return ToolProbe{}, "", nil, fmt.Errorf("%w: BLOCKED: Vite preview requires unverified shared dependency-backed build environment", ErrPreviewBlocked)
	}

	return nodeProbe, serveRoot, extraRO, nil
}

var (
	stylesheetLinkRe = regexp.MustCompile(`(?i)<link\b[^>]*rel=["']stylesheet["'][^>]*href=["']([^"']+)["'][^>]*>`)
	scriptSrcRe      = regexp.MustCompile(`(?is)<script\b([^>]*?)src=["']([^"']+)["']([^>]*)>\s*</script>`)
	closeScriptRe    = regexp.MustCompile(`(?i)</script`)
	closeStyleRe     = regexp.MustCompile(`(?i)</style`)
)

func readContainedRegularFile(rootDir, relPath string, maxBytes int64) ([]byte, error) {
	info, err := os.Lstat(rootDir)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("dist directory is invalid or symlinked")
	}
	clean := filepath.Clean(filepath.FromSlash(strings.TrimPrefix(strings.TrimPrefix(relPath, "./"), "/")))
	if clean == "." || clean == "" || filepath.IsAbs(clean) || strings.HasPrefix(clean, "..") {
		return nil, fmt.Errorf("path escapes dist directory")
	}
	full := filepath.Join(rootDir, clean)
	fInfo, err := os.Lstat(full)
	if err != nil {
		return nil, err
	}
	if fInfo.Mode()&os.ModeSymlink != 0 || !fInfo.Mode().IsRegular() {
		return nil, fmt.Errorf("refusing symlink or non-regular build artifact %s", relPath)
	}
	realRoot, err := filepath.EvalSymlinks(rootDir)
	if err != nil {
		return nil, err
	}
	realFile, err := filepath.EvalSymlinks(full)
	if err != nil {
		return nil, err
	}
	if !strings.HasPrefix(realFile, realRoot+string(os.PathSeparator)) {
		return nil, fmt.Errorf("resolved artifact escapes dist root")
	}
	if fInfo.Size() > maxBytes {
		return nil, fmt.Errorf("artifact %s exceeds %d byte limit", relPath, maxBytes)
	}
	return os.ReadFile(realFile)
}

func resolveDistAsset(distDir, href string) ([]byte, bool) {
	clean := strings.TrimPrefix(strings.TrimPrefix(href, "./"), "/")
	if clean == "" || strings.HasPrefix(clean, "http://") || strings.HasPrefix(clean, "https://") || strings.Contains(clean, "..") {
		return nil, false
	}
	b, err := readContainedRegularFile(distDir, clean, maxInlineAssetBytes)
	if err != nil {
		return nil, false
	}
	return b, true
}

// inlineLocalAssetsIntoHTML embeds built local CSS/JS bundles into index.html so opaque-origin
// sandboxed iframes (without allow-same-origin or subresource cookies) render completely self-contained.
func inlineLocalAssetsIntoHTML(workDir, distDir string) error {
	realWork, err := filepath.EvalSymlinks(workDir)
	if err != nil {
		return err
	}
	realDist, err := filepath.EvalSymlinks(distDir)
	if err != nil {
		return err
	}
	if !strings.HasPrefix(realDist, realWork+string(os.PathSeparator)) {
		return fmt.Errorf("dist directory escapes work directory")
	}
	raw, err := readContainedRegularFile(distDir, "index.html", maxInlineAssetBytes)
	if err != nil {
		return err
	}
	html := string(raw)
	totalInlined := len(raw)
	html = stylesheetLinkRe.ReplaceAllStringFunc(html, func(tag string) string {
		m := stylesheetLinkRe.FindStringSubmatch(tag)
		if len(m) < 2 {
			return tag
		}
		css, ok := resolveDistAsset(distDir, m[1])
		if !ok || totalInlined+len(css) > maxInlineTotalBytes {
			return tag
		}
		totalInlined += len(css)
		safeCSS := closeStyleRe.ReplaceAllString(string(css), `<\/style`)
		return "<style>\n" + safeCSS + "\n</style>"
	})
	html = scriptSrcRe.ReplaceAllStringFunc(html, func(tag string) string {
		m := scriptSrcRe.FindStringSubmatch(tag)
		if len(m) < 4 {
			return tag
		}
		js, ok := resolveDistAsset(distDir, m[2])
		if !ok || totalInlined+len(js) > maxInlineTotalBytes {
			return tag
		}
		totalInlined += len(js)
		safeJS := closeScriptRe.ReplaceAllString(string(js), `<\/script`)
		attrs := m[1] + " " + m[3]
		if strings.Contains(strings.ToLower(attrs), `type="module"`) || strings.Contains(strings.ToLower(attrs), `type='module'`) {
			return "<script type=\"module\">\n" + safeJS + "\n</script>"
		}
		return "<script>\n" + safeJS + "\n</script>"
	})
	return os.WriteFile(filepath.Join(distDir, "index.html"), []byte(html), 0o640)
}

// allocatePreviewPort returns a currently free loopback TCP port for Windows previews.
func allocatePreviewPort() (int, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer func() { _ = ln.Close() }()
	addr, ok := ln.Addr().(*net.TCPAddr)
	if !ok {
		return 0, fmt.Errorf("unexpected listener address")
	}
	return addr.Port, nil
}
