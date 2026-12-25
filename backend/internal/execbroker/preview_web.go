package execbroker

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandboxd"
)

const previewStaticServerScript = `
const http = require("node:http");
const fs = require("node:fs");
const path = require("node:path");
const sock = process.env.MAWAM_PREVIEW_SOCKET;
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
try { fs.unlinkSync(sock); } catch {}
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
server.listen(sock, () => {});
`

func isWebStaticPreviewTool(tool string) bool {
	return tool == "vite" || tool == "static"
}

func buildAndPrepareWebPreview(ctx context.Context, caps CapabilityReport, workDir, tool string, activeQuota int64) (ToolProbe, string, []string, error) {
	nodeProbe := caps.Toolchains["node"]
	if nodeProbe.Status != StatusSupported || nodeProbe.BinaryPath == "" {
		return ToolProbe{}, "", nil, fmt.Errorf("%w: node runtime is required for web preview", ErrToolchainUnavailable)
	}
	extraRO := append([]string(nil), nodeProbe.ReadOnlyPaths...)
	serveRoot := workDir

	if tool == "vite" {
		nm := linkManagedNodeModules(workDir)
		if nm == "" {
			return ToolProbe{}, "", nil, fmt.Errorf("%w: managed nodejs toolchain is required for Vite preview", ErrToolchainUnavailable)
		}
		if valid, vErr := validateApprovedRoot(nm); vErr == nil {
			extraRO = append(extraRO, valid)
		}
		viteBin := filepath.Join(nm, ".bin", "vite")
		if _, err := os.Stat(viteBin); err != nil {
			return ToolProbe{}, "", nil, fmt.Errorf("%w: vite binary not found in managed toolchain", ErrToolchainUnavailable)
		}
		if activeQuota <= 0 {
			activeQuota = defaultActiveQuotaBytes
		}
		limits := sandboxd.DefaultBuildLimits()
		buildCmd := exec.CommandContext(ctx, nodeProbe.BinaryPath, viteBin, "build", "--configLoader", "native", "--base", "./")
		buildCmd.Dir = workDir
		buildCmd.Env = []string{
			"PATH=" + filepath.Join(nm, ".bin") + ":" + filepath.Dir(nodeProbe.BinaryPath) + ":/usr/local/bin:/usr/bin:/bin",
			"HOME=/sandbox-rw/home",
			"TMPDIR=/sandbox-rw/tmp",
			"LANG=C.UTF-8",
		}
		var outBuf bytes.Buffer
		buildCmd.Stdout = &outBuf
		buildCmd.Stderr = &outBuf
		cleanup, err := sandboxd.PrepareIsolatedWorkload("preview-build", workDir, buildCmd, sandboxd.SandboxOptions{
			ExtraReadPaths:   extraRO,
			ReadOnlyWorkDir:  false,
			TmpfsSizeBytes:   activeQuota,
			QuotaScratchDirs: sandboxQuotaDirs,
			IsolateNet:       true,
			Limits:           limits,
			Driver:           caps.Sandbox.ActiveDriver,
		})
		if err != nil {
			return ToolProbe{}, "", nil, err
		}
		runErr := buildCmd.Run()
		if cleanup != nil {
			cleanup()
		}
		if runErr != nil {
			return ToolProbe{}, "", nil, fmt.Errorf("vite preview build failed: %s", sanitizeWorkDirText(outBuf.String(), workDir))
		}
		serveRoot = filepath.Join(workDir, "dist")
		if err := inlineLocalAssetsIntoHTML(serveRoot); err != nil {
			return ToolProbe{}, "", nil, fmt.Errorf("inline preview assets: %w", err)
		}
	}

	return nodeProbe, serveRoot, extraRO, nil
}

var (
	stylesheetLinkRe = regexp.MustCompile(`(?i)<link\b[^>]*rel=["']stylesheet["'][^>]*href=["']([^"']+)["'][^>]*>`)
	scriptSrcRe      = regexp.MustCompile(`(?is)<script\b([^>]*?)src=["']([^"']+)["']([^>]*)>\s*</script>`)
	closeScriptRe    = regexp.MustCompile(`(?i)</script`)
	closeStyleRe     = regexp.MustCompile(`(?i)</style`)
)

func resolveDistAsset(distDir, href string) ([]byte, bool) {
	clean := strings.TrimPrefix(strings.TrimPrefix(href, "./"), "/")
	if clean == "" || strings.HasPrefix(clean, "http://") || strings.HasPrefix(clean, "https://") || strings.Contains(clean, "..") {
		return nil, false
	}
	full := filepath.Join(distDir, filepath.FromSlash(clean))
	b, err := os.ReadFile(full)
	if err != nil {
		return nil, false
	}
	return b, true
}

// inlineLocalAssetsIntoHTML embeds built local CSS/JS bundles into index.html so opaque-origin
// sandboxed iframes (without allow-same-origin or subresource cookies) render completely self-contained.
func inlineLocalAssetsIntoHTML(distDir string) error {
	indexPath := filepath.Join(distDir, "index.html")
	raw, err := os.ReadFile(indexPath)
	if err != nil {
		return err
	}
	html := string(raw)
	html = stylesheetLinkRe.ReplaceAllStringFunc(html, func(tag string) string {
		m := stylesheetLinkRe.FindStringSubmatch(tag)
		if len(m) < 2 {
			return tag
		}
		css, ok := resolveDistAsset(distDir, m[1])
		if !ok {
			return tag
		}
		safeCSS := closeStyleRe.ReplaceAllString(string(css), `<\/style`)
		return "<style>\n" + safeCSS + "\n</style>"
	})
	html = scriptSrcRe.ReplaceAllStringFunc(html, func(tag string) string {
		m := scriptSrcRe.FindStringSubmatch(tag)
		if len(m) < 4 {
			return tag
		}
		js, ok := resolveDistAsset(distDir, m[2])
		if !ok {
			return tag
		}
		safeJS := closeScriptRe.ReplaceAllString(string(js), `<\/script`)
		attrs := m[1] + " " + m[3]
		if strings.Contains(strings.ToLower(attrs), `type="module"`) || strings.Contains(strings.ToLower(attrs), `type='module'`) {
			return "<script type=\"module\">\n" + safeJS + "\n</script>"
		}
		return "<script>\n" + safeJS + "\n</script>"
	})
	return os.WriteFile(indexPath, []byte(html), 0o640)
}
