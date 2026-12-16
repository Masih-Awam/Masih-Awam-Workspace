package sandboxd

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

// browserCheckViewports are the desktop and phone sizes every route is rendered at.
var browserCheckViewports = []string{"1440x900", "390x844"}

const browserResultMarker = "MAWAM_BROWSER_RESULT "

var routeParamSegment = regexp.MustCompile(`:[A-Za-z_][A-Za-z0-9_]*`)

// browserCheckScript renders the built app in headless Chromium with no network at all: every request is answered
// from dist/ by request interception, and Playwright talks to Chromium over a pipe. It fails on uncaught page errors,
// console errors from the app, and routes that render nothing.
const browserCheckScript = `import fs from "node:fs";
import path from "node:path";
import { createRequire } from "node:module";

const require = createRequire(import.meta.url);
const videoRoot = process.env.VIDEO_TOOLCHAIN_DIR;
const { chromium } = require(path.join(videoRoot, "node_modules", "playwright-core"));

function findExecutable(rootDir, names) {
  if (!rootDir || !fs.existsSync(rootDir)) return null;
  const stack = [rootDir];
  while (stack.length > 0) {
    const dir = stack.pop();
    let entries = [];
    try {
      entries = fs.readdirSync(dir, { withFileTypes: true });
    } catch {
      continue;
    }
    for (const entry of entries) {
      const full = path.join(dir, entry.name);
      if (entry.isDirectory()) stack.push(full);
      else if (names.includes(entry.name)) {
        try {
          fs.accessSync(full, fs.constants.X_OK);
          return full;
        } catch {}
      }
    }
  }
  return null;
}

const distDir = path.resolve(process.env.DIST_DIR);
const routes = JSON.parse(process.env.ROUTES || "[]");
const viewports = JSON.parse(process.env.VIEWPORTS || "[]");
const ORIGIN = "http://app.mawam.test";
const TYPES = {
  ".html": "text/html; charset=utf-8", ".js": "text/javascript", ".mjs": "text/javascript", ".css": "text/css",
  ".json": "application/json", ".svg": "image/svg+xml", ".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg",
  ".webp": "image/webp", ".gif": "image/gif", ".ico": "image/x-icon", ".woff": "font/woff", ".woff2": "font/woff2",
};
const chromePath =
  findExecutable(path.join(videoRoot, ".cache"), ["chrome-headless-shell", "chrome", "chromium"]) ||
  findExecutable(path.join(videoRoot, "node_modules"), ["chrome-headless-shell", "chrome", "chromium"]);
const errors = [];
const done = (ok) => {
  console.log("` + browserResultMarker + `" + JSON.stringify({ ok, viewports: viewports.map((v) => v.name), routes, errors: errors.slice(0, 40) }));
  process.exit(ok ? 0 : 1);
};
if (!chromePath) {
  errors.push("Chromium binary not found in the video toolchain.");
  done(false);
}

const browser = await chromium.launch({
  executablePath: chromePath,
  headless: true,
  args: ["--no-sandbox", "--disable-setuid-sandbox", "--disable-dev-shm-usage", "--disable-gpu"],
});
try {
  for (const vp of viewports) {
    const context = await browser.newContext({ viewport: { width: vp.width, height: vp.height } });
    await context.route("**/*", async (route) => {
      const url = new URL(route.request().url());
      if (url.origin !== ORIGIN) return route.abort();
      const rel = decodeURIComponent(url.pathname) === "/" ? "/index.html" : decodeURIComponent(url.pathname);
      let file = path.resolve(distDir, "." + rel);
      if (!file.startsWith(distDir + path.sep) || !fs.existsSync(file) || fs.statSync(file).isDirectory()) {
        return route.fulfill({ status: 404, contentType: "text/plain", body: "Not found" });
      }
      return route.fulfill({ status: 200, contentType: TYPES[path.extname(file)] || "application/octet-stream", body: fs.readFileSync(file) });
    });
    for (const appRoute of routes) {
      const label = vp.name + " #" + appRoute;
      const page = await context.newPage();
      page.on("pageerror", (err) => errors.push(label + ": " + String(err && err.message ? err.message : err).slice(0, 300)));
      page.on("console", (msg) => {
        if (msg.type() !== "error") return;
        const text = msg.text();
        if (/Failed to load resource|net::ERR_FAILED/.test(text)) return;
        errors.push(label + ": console error: " + text.slice(0, 300));
      });
      try {
        await page.goto(ORIGIN + "/index.html#" + appRoute, { waitUntil: "load", timeout: 20000 });
        await page.waitForTimeout(400);
        const rendered = await page.evaluate(() => {
          const root = document.getElementById("root");
          return Boolean(root && root.children.length > 0 && (root.textContent || "").trim().length > 0);
        });
        if (!rendered) errors.push(label + ": the route rendered nothing.");
      } catch (err) {
        errors.push(label + ": " + String(err && err.message ? err.message : err).slice(0, 300));
      }
      await page.close();
    }
    await context.close();
  }
} finally {
  await browser.close();
}
done(errors.length === 0);
`

// concreteRoute fills each :param segment with a sample value so dynamic routes can be opened.
func concreteRoute(route string) string {
	route = strings.TrimSpace(route)
	if route == "" {
		return "/"
	}
	return routeParamSegment.ReplaceAllString(route, "1")
}

// runBrowserCheck builds the app for production and renders every route at every viewport in headless Chromium,
// inside the same isolated build workload (own UID, cgroup limits, loopback-only network namespace).
func runBrowserCheck(ctx context.Context, dir, toolchainDir, videoDir string, routes []string) ([]toolchain.VerifyStep, *toolchain.BrowserCheck) {
	runtimeBinDir := filepath.Join(toolchainDir, "runtime", "bin")
	buildStep := runToolStep(ctx, dir, runtimeBinDir, "Vite Production Build", filepath.Join(toolchainDir, "node_modules", ".bin", "vite"), "build")
	if !buildStep.OK {
		return []toolchain.VerifyStep{buildStep}, nil
	}

	seen := map[string]bool{}
	concrete := make([]string, 0, len(routes))
	for _, r := range routes {
		c := concreteRoute(r)
		if !seen[c] {
			seen[c] = true
			concrete = append(concrete, c)
		}
	}
	type viewport struct {
		Name   string `json:"name"`
		Width  int    `json:"width"`
		Height int    `json:"height"`
	}
	vps := []viewport{{"1440x900", 1440, 900}, {"390x844", 390, 844}}
	routesJSON, _ := json.Marshal(concrete)
	vpJSON, _ := json.Marshal(vps)

	scriptPath := filepath.Join(dir, ".mawam-browser-check.mjs")
	if err := os.WriteFile(scriptPath, []byte(browserCheckScript), 0o644); err != nil {
		return []toolchain.VerifyStep{buildStep, {Name: "Playwright Browser Check", OK: false, Output: err.Error()}}, nil
	}
	sysrootDir := filepath.Join(videoDir, "sysroot")
	lim := DefaultBuildLimits()
	lim.CPUSeconds = 240
	lim.MemoryMB = 1024
	lim.MaxProcs = 0
	lim.MaxNoFile = 2048
	step := runToolStepWithOptions(ctx, dir, runtimeBinDir, "Playwright Browser Check", append([]string{
		"LD_LIBRARY_PATH=" + videoSysrootLDLibraryPath(sysrootDir),
		"VIDEO_TOOLCHAIN_DIR=" + videoDir,
		"DIST_DIR=" + filepath.Join(dir, "dist"),
		"ROUTES=" + string(routesJSON),
		"VIEWPORTS=" + string(vpJSON),
	}, videoSysrootFontEnv(sysrootDir)...), []string{videoDir}, lim, filepath.Join(runtimeBinDir, "node"), scriptPath)

	check := &toolchain.BrowserCheck{OK: false, Viewports: browserCheckViewports, Routes: concrete}
	if i := strings.LastIndex(step.Output, browserResultMarker); i >= 0 {
		line := step.Output[i+len(browserResultMarker):]
		if nl := strings.IndexByte(line, '\n'); nl >= 0 {
			line = line[:nl]
		}
		var parsed toolchain.BrowserCheck
		if json.Unmarshal([]byte(line), &parsed) == nil {
			check = &parsed
		}
	}
	check.OK = check.OK && step.OK
	if !step.OK && len(check.Errors) == 0 {
		check.Errors = []string{strings.TrimSpace(step.Output)}
	}
	return []toolchain.VerifyStep{buildStep, step}, check
}
