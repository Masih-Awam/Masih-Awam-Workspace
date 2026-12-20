package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/mcpserver"
)

func (s *server) captureProjectScreenshot(ctx context.Context, req mcpserver.ScreenshotRequest) ([]byte, error) {
	browserBin := findHeadlessBrowser()
	if browserBin == "" {
		return nil, errors.New("no headless Chromium/Chrome binary found on server PATH")
	}

	var webFS fs.FS
	if s.opt.WebDir != "" {
		webFS = os.DirFS(s.opt.WebDir)
	} else if s.opt.WebFS != nil {
		webFS = s.opt.WebFS
	} else {
		return nil, errors.New("web UI assets are not available for preview screenshot")
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("listen ephemeral preview port: %w", err)
	}
	defer func() { _ = ln.Close() }()

	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/me", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"preview","email":"preview@local","name":"Preview"}`))
	})
	mux.HandleFunc("/api/v1/auth/status", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"hasUsers":true}`))
	})
	mux.HandleFunc("/api/v1/projects", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		out := []json.RawMessage{json.RawMessage(req.Project.Data)}
		_ = json.NewEncoder(w).Encode(out)
	})
	mux.HandleFunc("/api/v1/projects/", func(w http.ResponseWriter, r *http.Request) {
		rest := strings.TrimPrefix(r.URL.Path, "/api/v1/projects/")
		parts := strings.Split(rest, "/")
		if len(parts) == 3 && parts[0] == req.Project.ID && parts[1] == "assets" {
			key, ok := safeAssetStorageKey(parts[2])
			if !ok {
				http.Error(w, "invalid asset key", http.StatusBadRequest)
				return
			}
			assetsDir := s.projectAssetsDir(req.Project.ID)
			if assetsDir == "" {
				http.NotFound(w, r)
				return
			}
			fullPath := filepath.Join(assetsDir, key)
			data, err := os.ReadFile(fullPath)
			if err != nil {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", servedType(key))
			_, _ = w.Write(data)
			return
		}
		http.NotFound(w, r)
	})
	mux.HandleFunc("/api/v1/preview/motion", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", motionPreviewCSP)
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write([]byte(motionPreviewHTML))
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		rel := strings.TrimPrefix(filepath.ToSlash(r.URL.Path), "/")
		if rel == "" || strings.Contains(rel, "..") {
			rel = "index.html"
		}
		f, err := webFS.Open(rel)
		if err == nil {
			info, statErr := f.Stat()
			if statErr == nil && !info.IsDir() {
				defer func() { _ = f.Close() }()
				if ct := mime.TypeByExtension(filepath.Ext(rel)); ct != "" {
					w.Header().Set("Content-Type", ct)
				}
				_, _ = io.Copy(w, f)
				return
			}
			_ = f.Close()
		}
		idx, err := fs.ReadFile(webFS, "index.html")
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(idx)
	})

	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() { _ = srv.Serve(ln) }()
	defer func() {
		shutCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutCtx)
	}()

	targetURL := fmt.Sprintf("http://%s/projects/%s/preview?screen=%s",
		ln.Addr().String(),
		url.PathEscape(req.Project.ID),
		url.QueryEscape(req.ScreenID),
	)
	if pngBytes, err := runCDPScreenshot(ctx, browserBin, targetURL, cdpShotOptions{
		Width:           req.Width,
		Height:          req.Height,
		FullPage:        req.FullPage,
		DismissOverlays: false,
	}); err == nil {
		return pngBytes, nil
	}
	fallbackHeight := req.Height
	if req.FullPage && fallbackHeight < 3600 {
		fallbackHeight = 3600
	}
	return runHeadlessScreenshot(ctx, browserBin, targetURL, req.Width, fallbackHeight)
}

func (s *server) captureReferenceScreenshot(ctx context.Context, req mcpserver.ReferenceScreenshotRequest) ([]byte, error) {
	browserBin := findHeadlessBrowser()
	if browserBin == "" {
		return nil, errors.New("no headless Chromium/Chrome binary found on server PATH")
	}
	parsed, err := validatePublicHTTPSURL(ctx, req.URL)
	if err != nil {
		return nil, err
	}
	if pngBytes, err := runCDPScreenshot(ctx, browserBin, parsed.String(), cdpShotOptions{
		Width:           req.Width,
		Height:          req.Height,
		FullPage:        req.FullPage,
		ScrollY:         req.ScrollY,
		DismissOverlays: req.DismissOverlays,
	}); err == nil {
		return pngBytes, nil
	}
	fallbackHeight := req.Height
	if req.FullPage && fallbackHeight < 3600 {
		fallbackHeight = 3600
	}
	return runHeadlessScreenshot(ctx, browserBin, parsed.String(), req.Width, fallbackHeight)
}

func validatePublicHTTPSURL(ctx context.Context, rawURL string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return nil, fmt.Errorf("invalid URL: %w", err)
	}
	if !strings.EqualFold(u.Scheme, "https") {
		return nil, errors.New("only public https:// URLs are permitted")
	}
	if u.User != nil {
		return nil, errors.New("userinfo in URL is not permitted")
	}
	host := strings.ToLower(strings.TrimSpace(u.Hostname()))
	if host == "" {
		return nil, errors.New("URL hostname is required")
	}
	if host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") {
		return nil, fmt.Errorf("host %q is not a public internet host", host)
	}
	if ip := net.ParseIP(host); ip != nil {
		if !isPublicIP(ip) {
			return nil, fmt.Errorf("IP %q is not a public routable address", ip.String())
		}
		return u, nil
	}
	addrs, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil || len(addrs) == 0 {
		return nil, fmt.Errorf("failed to resolve host %q: %w", host, err)
	}
	for _, addr := range addrs {
		if !isPublicIP(addr.IP) {
			return nil, fmt.Errorf("host %q resolved to non-public address %s", host, addr.IP.String())
		}
	}
	return u, nil
}

func isPublicIP(ip net.IP) bool {
	if ip == nil {
		return false
	}
	if v4 := ip.To4(); v4 != nil {
		ip = v4
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() {
		return false
	}
	if v4 := ip.To4(); v4 != nil {
		// Block RFC 6598 CGNAT (100.64.0.0/10, including Tailscale 100.x), 0.0.0.0/8, and 240.0.0.0/4.
		if v4[0] == 100 && v4[1] >= 64 && v4[1] <= 127 {
			return false
		}
		if v4[0] == 0 || v4[0] >= 240 {
			return false
		}
		return true
	}
	// Block IPv6 ULA fc00::/7 as well.
	if len(ip) == net.IPv6len && (ip[0]&0xfe) == 0xfc {
		return false
	}
	return true
}

func runHeadlessScreenshot(ctx context.Context, browserBin, targetURL string, width, height int) ([]byte, error) {
	tmpFile, err := os.CreateTemp("", "mawam-shot-*.png")
	if err != nil {
		return nil, err
	}
	shotPath := tmpFile.Name()
	_ = tmpFile.Close()
	defer func() { _ = os.Remove(shotPath) }()

	runCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()

	cmd := exec.CommandContext(runCtx, browserBin,
		"--headless=new",
		"--use-gl=angle",
		"--use-angle=swiftshader",
		"--enable-unsafe-swiftshader",
		"--no-sandbox",
		"--disable-dev-shm-usage",
		"--hide-scrollbars",
		fmt.Sprintf("--window-size=%d,%d", width, height),
		"--virtual-time-budget=8000",
		"--screenshot="+shotPath,
		targetURL,
	)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("browser screenshot failed (%w): %s", err, strings.TrimSpace(stderr.String()))
	}

	pngBytes, err := os.ReadFile(shotPath)
	if err != nil {
		return nil, fmt.Errorf("read screenshot output: %w", err)
	}
	if len(pngBytes) < 8 || !bytes.HasPrefix(pngBytes, []byte{0x89, 'P', 'N', 'G'}) {
		return nil, errors.New("browser did not produce a valid PNG screenshot")
	}
	return pngBytes, nil
}

func findHeadlessBrowser() string {
	for _, candidate := range []string{"google-chrome-stable", "google-chrome", "chromium", "chromium-browser"} {
		if p, err := exec.LookPath(candidate); err == nil {
			return p
		}
	}
	return ""
}

func (s *server) inspectReferenceURL(ctx context.Context, rawURL string) (map[string]any, error) {
	browserBin := findHeadlessBrowser()
	if browserBin == "" {
		return nil, errors.New("no headless Chromium/Chrome binary found on server PATH")
	}
	parsed, err := validatePublicHTTPSURL(ctx, rawURL)
	if err != nil {
		return nil, err
	}

	runCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()

	cmd := exec.CommandContext(runCtx, browserBin,
		"--headless=new",
		"--disable-gpu",
		"--no-sandbox",
		"--disable-dev-shm-usage",
		"--virtual-time-budget=6000",
		"--dump-dom",
		parsed.String(),
	)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("browser DOM inspect failed (%w): %s", err, strings.TrimSpace(stderr.String()))
	}
	summary := summarizeRenderedDOM(stdout.String())
	summary["url"] = parsed.String()
	return summary, nil
}

var (
	reTitleTag    = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
	reSectionTag  = regexp.MustCompile(`(?is)<(header|section|footer)\b[^>]*>(.*?)</(header|section|footer)>`)
	reHeadingTag  = regexp.MustCompile(`(?is)<h[1-3][^>]*>(.*?)</h[1-3]>`)
	reImgTag      = regexp.MustCompile(`(?is)<img\b[^>]*>`)
	reAttrSrc     = regexp.MustCompile(`(?is)\bsrc\s*=\s*["']([^"']+)["']`)
	reAttrAlt     = regexp.MustCompile(`(?is)\balt\s*=\s*["']([^"']*)["']`)
	reAttrLoading = regexp.MustCompile(`(?is)\bloading\s*=\s*["']([^"']+)["']`)
	reStripTags   = regexp.MustCompile(`(?is)<[^>]+>`)
	reWhitespace  = regexp.MustCompile(`\s+`)
)

func cleanHTMLText(s string, maxLen int) string {
	plain := strings.TrimSpace(reWhitespace.ReplaceAllString(reStripTags.ReplaceAllString(s, " "), " "))
	if maxLen > 0 && len(plain) > maxLen {
		return plain[:maxLen] + "..."
	}
	return plain
}

func summarizeRenderedDOM(html string) map[string]any {
	title := ""
	if m := reTitleTag.FindStringSubmatch(html); len(m) > 1 {
		title = cleanHTMLText(m[1], 160)
	}

	var sections []map[string]any
	for _, m := range reSectionTag.FindAllStringSubmatch(html, 20) {
		tag := strings.ToLower(m[1])
		body := m[2]
		var headings []string
		for _, hm := range reHeadingTag.FindAllStringSubmatch(body, 6) {
			if h := cleanHTMLText(hm[1], 120); h != "" {
				headings = append(headings, h)
			}
		}
		snippet := cleanHTMLText(body, 220)
		sections = append(sections, map[string]any{
			"tag":      tag,
			"headings": headings,
			"snippet":  snippet,
		})
	}

	var images []map[string]any
	for _, tag := range reImgTag.FindAllString(html, 30) {
		src := ""
		if m := reAttrSrc.FindStringSubmatch(tag); len(m) > 1 {
			src = m[1]
		}
		if src == "" {
			continue
		}
		alt := ""
		if m := reAttrAlt.FindStringSubmatch(tag); len(m) > 1 {
			alt = m[1]
		}
		loading := ""
		if m := reAttrLoading.FindStringSubmatch(tag); len(m) > 1 {
			loading = m[1]
		}
		images = append(images, map[string]any{
			"src":     src,
			"alt":     alt,
			"loading": loading,
		})
	}

	lower := strings.ToLower(html)
	return map[string]any{
		"title":       title,
		"sections":    sections,
		"images":      images,
		"imageCount":  strings.Count(lower, "<img"),
		"videoCount":  strings.Count(lower, "<video"),
		"canvasCount": strings.Count(lower, "<canvas"),
		"svgCount":    strings.Count(lower, "<svg"),
		"interactions": map[string]any{
			"ariaHaspopup": strings.Count(lower, "aria-haspopup"),
			"roleTablist":  strings.Count(lower, `role="tablist"`),
			"detailsCount": strings.Count(lower, "<details"),
			"lazyImages":   strings.Count(lower, `loading="lazy"`),
			"hasMotionCSS": strings.Contains(lower, "animation") || strings.Contains(lower, "transition") || strings.Contains(lower, "transform"),
		},
		"visualEffects": map[string]any{
			"hasBackdropBlur": strings.Contains(lower, "backdrop-filter") || strings.Contains(lower, "backdrop-blur"),
			"hasGradients":    strings.Contains(lower, "linear-gradient") || strings.Contains(lower, "radial-gradient") || strings.Contains(lower, "conic-gradient"),
			"hasBoxShadow":    strings.Contains(lower, "box-shadow") || strings.Contains(lower, "drop-shadow"),
			"hasTranslucency": strings.Contains(lower, "rgba(") || strings.Contains(lower, "hsla(") || strings.Contains(lower, "color-mix("),
			"hasMaskFade":     strings.Contains(lower, "mask-image") || strings.Contains(lower, "-webkit-mask-image"),
			"hasBlendMode":    strings.Contains(lower, "mix-blend-mode"),
		},
	}
}
