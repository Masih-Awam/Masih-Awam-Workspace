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

func buildAndPrepareWebPreview(ctx context.Context, caps CapabilityReport, workDir, tool string, activeQuota int64) (ToolProbe, string, []string, error) {
	nodeProbe, err := VerifyTrustedAdmission(caps, "node", false)
	if err != nil {
		return ToolProbe{}, "", nil, fmt.Errorf("%w: node runtime is required for web preview", err)
	}
	extraRO := append([]string(nil), nodeProbe.ReadOnlyPaths...)
	serveRoot := workDir

	if tool == "vite" {
		if !hasVerifiedNodeCompatibility(workDir) {
			return ToolProbe{}, "", nil, fmt.Errorf("%w: Vite preview requires lockfile compatibility and verified managed Node.js dependencies", ErrPreviewBlocked)
		}
		nm := linkManagedNodeModules(workDir)
		if nm == "" || !managedNodeRevisionPresent(nm) {
			return ToolProbe{}, "", nil, fmt.Errorf("%w: managed nodejs toolchain with verified .revision.json is required for Vite preview", ErrToolchainUnavailable)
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
		outBuf := &boundedBuffer{limit: maxVerifyOutputBytes}
		buildCmd.Stdout = outBuf
		buildCmd.Stderr = outBuf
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
		if err := inlineLocalAssetsIntoHTML(workDir, serveRoot); err != nil {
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
