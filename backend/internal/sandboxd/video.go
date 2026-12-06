package sandboxd

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"time"
)

type videoRenderRequest struct {
	HTML      string  `json:"html"`
	Width     int     `json:"width"`
	Height    int     `json:"height"`
	FPS       int     `json:"fps"`
	DurationS float64 `json:"durationS"`
}

const videoRenderScript = `import fs from "node:fs";
import path from "node:path";
import { spawn } from "node:child_process";
import { once } from "node:events";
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
      if (entry.isDirectory()) {
        stack.push(full);
      } else if (names.includes(entry.name)) {
        try {
          fs.accessSync(full, fs.constants.X_OK);
          return full;
        } catch {}
      }
    }
  }
  return null;
}

const jobDir = process.env.JOB_DIR;
const width = Number(process.env.VIDEO_WIDTH || "1280");
const height = Number(process.env.VIDEO_HEIGHT || "720");
const fps = Number(process.env.VIDEO_FPS || "30");
const durationS = Number(process.env.VIDEO_DURATION || "5");
const totalFrames = Math.max(1, Math.round(fps * durationS));

const chromePath =
  findExecutable(path.join(videoRoot, ".cache"), ["chrome-headless-shell", "chrome", "chromium"]) ||
  findExecutable(path.join(videoRoot, "node_modules"), ["chrome-headless-shell", "chrome", "chromium"]);
const ffmpegPath =
  findExecutable(path.join(videoRoot, "node_modules"), ["ffmpeg"]) || "ffmpeg";

if (!chromePath) {
  console.error("Chromium binary not found in video toolchain");
  process.exit(2);
}

const outPath = path.join(jobDir, "out.mp4");
const ff = spawn(
  ffmpegPath,
  [
    "-y",
    "-f", "image2pipe",
    "-vcodec", "png",
    "-r", String(fps),
    "-i", "-",
    "-c:v", "libx264",
    "-pix_fmt", "yuv420p",
    "-preset", "veryfast",
    "-crf", "18",
    "-movflags", "+faststart",
    outPath,
  ],
  { stdio: ["pipe", "pipe", "pipe"] }
);

let ffErr = "";
ff.stderr.on("data", (d) => { ffErr += d.toString(); });

const browser = await chromium.launch({
  executablePath: chromePath,
  headless: true,
  args: [
    "--no-sandbox",
    "--disable-setuid-sandbox",
    "--disable-dev-shm-usage",
    "--use-gl=angle",
    "--use-angle=swiftshader",
    "--enable-webgl",
    "--ignore-gpu-blocklist",
  ],
});

try {
  const context = await browser.newContext({ viewport: { width, height }, deviceScaleFactor: 1 });
  const page = await context.newPage();
  const htmlUrl = "file://" + path.join(jobDir, "screen.html");
  try {
    await page.goto(htmlUrl, { waitUntil: "networkidle", timeout: 25000 });
  } catch {
    await page.goto(htmlUrl, { waitUntil: "load", timeout: 25000 });
  }
  await page.waitForTimeout(350);

  const hasTimeline = await page.evaluate(() =>
    Boolean(window.__mawamTimeline && typeof window.__mawamTimeline.seek === "function")
  );

  const frameIntervalMs = 1000 / fps;
  const startedAt = Date.now();
  for (let i = 0; i < totalFrames; i++) {
    if (hasTimeline) {
      await page.evaluate((t) => window.__mawamTimeline.seek(t), i / fps);
      await page.evaluate(() => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r))));
    } else if (i > 0) {
      const targetAt = startedAt + i * frameIntervalMs;
      const waitMs = targetAt - Date.now();
      if (waitMs > 2) await page.waitForTimeout(waitMs);
    }
    const buf = await page.screenshot({ type: "png" });
    if (!ff.stdin.write(buf)) {
      await once(ff.stdin, "drain");
    }
  }
  ff.stdin.end();
  const [code] = await once(ff, "close");
  if (code !== 0) {
    console.error("ffmpeg exited with", code, ffErr);
    process.exit(1);
  }
} finally {
  await browser.close();
}
`

func (d *Daemon) handleRenderVideo(w http.ResponseWriter, r *http.Request) {
	if !d.toolchains.IsInstalled("video") {
		writeJSON(w, http.StatusConflict, map[string]string{
			"error": "toolchain_not_installed",
			"stack": "video",
		})
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 4<<20)
	var req videoRenderRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_json"})
		return
	}
	if len(req.HTML) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "html_required"})
		return
	}

	if req.Width <= 0 {
		req.Width = 1280
	}
	if req.Height <= 0 {
		req.Height = 720
	}
	if req.Width < 320 {
		req.Width = 320
	} else if req.Width > 1920 {
		req.Width = 1920
	}
	if req.Height < 320 {
		req.Height = 320
	} else if req.Height > 1920 {
		req.Height = 1920
	}
	req.Width &^= 1
	req.Height &^= 1

	if req.FPS <= 0 {
		req.FPS = 30
	} else if req.FPS < 15 {
		req.FPS = 15
	} else if req.FPS > 60 {
		req.FPS = 60
	}
	if req.DurationS <= 0 {
		req.DurationS = 5
	} else if req.DurationS < 1 {
		req.DurationS = 1
	} else if req.DurationS > 30 {
		req.DurationS = 30
	}

	select {
	case d.slots <- struct{}{}:
		defer func() { <-d.slots }()
	case <-r.Context().Done():
		return
	}

	jobDir, err := os.MkdirTemp("", "video-render-*")
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	defer os.RemoveAll(jobDir)

	if err := os.WriteFile(filepath.Join(jobDir, "screen.html"), []byte(req.HTML), 0o644); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	scriptPath := filepath.Join(jobDir, "render.mjs")
	if err := os.WriteFile(scriptPath, []byte(videoRenderScript), 0o644); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	nodeBin := filepath.Join(d.toolchains.stackDir("nodejs"), "runtime", "bin", "node")
	videoRoot := d.toolchains.stackDir("video")
	sysrootDir := filepath.Join(videoRoot, "sysroot")

	renderCtx, cancel := context.WithTimeout(r.Context(), 3*time.Minute)
	defer cancel()

	var outBuf bytes.Buffer
	cmd := exec.CommandContext(renderCtx, nodeBin, scriptPath)
	cmd.Dir = jobDir
	cmd.Env = []string{
		"PATH=" + filepath.Join(d.toolchains.stackDir("nodejs"), "runtime", "bin") + ":/usr/local/bin:/usr/bin:/bin",
		"HOME=" + filepath.Join(videoRoot, ".cache"),
		"LD_LIBRARY_PATH=" + videoSysrootLDLibraryPath(sysrootDir),
		"FONTCONFIG_PATH=" + filepath.Join(sysrootDir, "etc", "fonts"),
		"VIDEO_TOOLCHAIN_DIR=" + videoRoot,
		"JOB_DIR=" + jobDir,
		"VIDEO_WIDTH=" + strconv.Itoa(req.Width),
		"VIDEO_HEIGHT=" + strconv.Itoa(req.Height),
		"VIDEO_FPS=" + strconv.Itoa(req.FPS),
		"VIDEO_DURATION=" + fmt.Sprintf("%.2f", req.DurationS),
	}
	cmd.Stdout = &outBuf
	cmd.Stderr = &outBuf

	if err := cmd.Run(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error":  "video_render_failed",
			"detail": outBuf.String(),
		})
		return
	}

	mp4Path := filepath.Join(jobDir, "out.mp4")
	f, err := os.Open(mp4Path)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "missing_rendered_mp4"})
		return
	}
	defer f.Close()

	st, err := f.Stat()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	w.Header().Set("Content-Type", "video/mp4")
	w.Header().Set("Content-Disposition", `attachment; filename="render.mp4"`)
	w.Header().Set("Content-Length", strconv.FormatInt(st.Size(), 10))
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, f)
}
