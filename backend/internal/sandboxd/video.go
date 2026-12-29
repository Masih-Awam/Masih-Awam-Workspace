package sandboxd

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

type videoSceneInput struct {
	HTML      string  `json:"html"`
	DurationS float64 `json:"durationS"`
}

type videoRenderRequest struct {
	HTML        string            `json:"html"`
	Scenes      []videoSceneInput `json:"scenes,omitempty"`
	Width       int               `json:"width"`
	Height      int               `json:"height"`
	FPS         int               `json:"fps"`
	DurationS   float64           `json:"durationS"`
	Format      string            `json:"format,omitempty"`
	AudioBase64 string            `json:"audioBase64,omitempty"`
	AudioExt    string            `json:"audioExt,omitempty"`
}

type videoSceneManifestItem struct {
	File      string  `json:"file"`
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

const jobDir = process.env.JOB_DIR;
const width = Number(process.env.VIDEO_WIDTH || "1280");
const height = Number(process.env.VIDEO_HEIGHT || "720");
const fps = Number(process.env.VIDEO_FPS || "30");
const format = process.env.VIDEO_FORMAT || "mp4";
const isAlpha = format === "webm-alpha";
const audioPath = process.env.AUDIO_PATH || "";
const scenes = JSON.parse(fs.readFileSync(path.join(jobDir, "scenes.json"), "utf8"));

const chromePath = process.env.BROWSER_EXECUTABLE || "";
const ffmpegPath = process.env.FFMPEG_PATH || "";
if (!chromePath || !fs.existsSync(chromePath)) {
  console.error("Pinned Chrome Headless Shell executable is missing from the video toolchain");
  process.exit(2);
}
if (!ffmpegPath || !fs.existsSync(ffmpegPath)) {
  console.error("Pinned FFmpeg executable is missing from the video toolchain");
  process.exit(2);
}

const outPath = path.join(jobDir, isAlpha ? "out.webm" : "out.mp4");
const ffArgs = [
  "-y",
  "-f", "image2pipe",
  "-framerate", String(fps),
  "-c:v", isAlpha ? "png" : "mjpeg",
  "-i", "-",
];
if (audioPath) {
  ffArgs.push("-i", audioPath);
}
if (isAlpha) {
  ffArgs.push(
    "-c:v", "libvpx-vp9",
    "-auto-alt-ref", "0",
    "-pix_fmt", "yuva420p",
    "-b:v", "0",
    "-crf", "28",
    "-deadline", "realtime",
    "-cpu-used", "4"
  );
} else {
  ffArgs.push(
    "-c:v", "libx264",
    "-pix_fmt", "yuv420p",
    "-preset", "veryfast",
    "-crf", "18",
    "-movflags", "+faststart"
  );
}
if (audioPath) {
  ffArgs.push(
    "-c:a", isAlpha ? "libopus" : "aac",
    "-b:a", isAlpha ? "128k" : "192k",
    "-shortest"
  );
} else {
  ffArgs.push("-an");
}
ffArgs.push(outPath);

const ff = spawn(ffmpegPath, ffArgs, { stdio: ["pipe", "pipe", "pipe"] });

let ffErr = "";
ff.stderr.on("data", (d) => { ffErr += d.toString(); });

const browser = await chromium.launch({
  executablePath: chromePath,
  headless: true,
  args: [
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

  for (const scene of scenes) {
    const htmlUrl = "file://" + path.join(jobDir, scene.file);
    try {
      await page.goto(htmlUrl, { waitUntil: "networkidle", timeout: 25000 });
    } catch {
      await page.goto(htmlUrl, { waitUntil: "load", timeout: 25000 });
    }
    await page.evaluate(() => document.fonts?.ready).catch(() => {});
    await page.waitForTimeout(200);

    if (isAlpha) {
      await page.evaluate(() => {
        document.documentElement.style.background = "transparent";
        if (document.body) document.body.style.background = "transparent";
      });
    }

    const targetAspect = width > height ? "16:9" : height > width ? "9:16" : "1:1";
    await page.evaluate((asp) => {
      if (window.__mawamTimeline && typeof window.__mawamTimeline.setAspect === "function") {
        window.__mawamTimeline.setAspect(asp);
      }
    }, targetAspect);

    const tlMeta = await page.evaluate(() => {
      const tl = window.__mawamTimeline;
      return {
        hasTimeline: Boolean(tl && typeof tl.seek === "function"),
        duration: tl && Number(tl.duration) > 0 ? Number(tl.duration) : 0,
      };
    });

    const sceneDur = Math.min(180, Math.max(0.5, scene.durationS > 0 ? scene.durationS : (tlMeta.duration > 0 ? tlMeta.duration : 5)));
    const totalFrames = Math.max(1, Math.round(fps * sceneDur));
    const frameIntervalMs = 1000 / fps;
    const startedAt = Date.now();

    for (let i = 0; i < totalFrames; i++) {
      if (tlMeta.hasTimeline) {
        await page.evaluate((t) => window.__mawamTimeline.seek(t), i / fps);
        await page.evaluate(() => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r))));
      } else if (i > 0) {
        const targetAt = startedAt + i * frameIntervalMs;
        const waitMs = targetAt - Date.now();
        if (waitMs > 2) await page.waitForTimeout(waitMs);
      }
      const buf = isAlpha
        ? await page.screenshot({ type: "png", omitBackground: true })
        : await page.screenshot({ type: "jpeg", quality: 92 });
      if (!ff.stdin.write(buf)) {
        await once(ff.stdin, "drain");
      }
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

var allowedAudioExts = map[string]bool{
	".mp3":  true,
	".wav":  true,
	".m4a":  true,
	".ogg":  true,
	".aac":  true,
	".webm": true,
}

func (d *Daemon) handleRenderVideo(w http.ResponseWriter, r *http.Request) {
	if d.toolchains == nil || !d.toolchains.IsInstalled("video") {
		writeJSON(w, http.StatusConflict, map[string]string{
			"error": "toolchain_not_installed",
			"stack": "video",
		})
		return
	}
	renderVideoHTTP(w, r, d.toolchains, d.slots)
}

func renderVideoHTTP(w http.ResponseWriter, r *http.Request, toolchains *ToolchainStore, slots chan struct{}) {
	if toolchains == nil || !toolchains.IsInstalled("video") {
		writeJSON(w, http.StatusConflict, map[string]string{
			"error": "toolchain_not_installed",
			"stack": "video",
		})
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 32<<20)
	var req videoRenderRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_json"})
		return
	}

	format := strings.TrimSpace(req.Format)
	if format == "" {
		format = "mp4"
	}
	if format != "mp4" && format != "webm-alpha" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_format"})
		return
	}

	scenes := req.Scenes
	if len(scenes) == 0 {
		if len(strings.TrimSpace(req.HTML)) == 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "html_required"})
			return
		}
		scenes = []videoSceneInput{{HTML: req.HTML, DurationS: req.DurationS}}
	}
	if len(scenes) > 30 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "too_many_scenes"})
		return
	}

	var audioBytes []byte
	var audioExt string
	if strings.TrimSpace(req.AudioBase64) != "" {
		audioExt = strings.ToLower(strings.TrimSpace(req.AudioExt))
		if !allowedAudioExts[audioExt] {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_audio_ext"})
			return
		}
		decoded, err := base64.StdEncoding.DecodeString(req.AudioBase64)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_audio_base64"})
			return
		}
		audioBytes = decoded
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

	select {
	case slots <- struct{}{}:
		defer func() { <-slots }()
	case <-r.Context().Done():
		return
	}

	jobDir, err := os.MkdirTemp("", "video-render-*")
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	defer func() { _ = os.RemoveAll(jobDir) }()
	if err := os.Chmod(jobDir, 0o700); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	homeDir, tmpDir, err := prepareWorkloadDirs(jobDir)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	manifest := make([]videoSceneManifestItem, 0, len(scenes))
	for i, sc := range scenes {
		if strings.TrimSpace(sc.HTML) == "" {
			continue
		}
		dur := sc.DurationS
		if dur < 0 {
			dur = 0
		} else if dur > 180 {
			dur = 180
		}
		fname := fmt.Sprintf("scene_%03d.html", i)
		if err := os.WriteFile(filepath.Join(jobDir, fname), []byte(sc.HTML), 0o644); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		manifest = append(manifest, videoSceneManifestItem{File: fname, DurationS: dur})
	}
	if len(manifest) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "html_required"})
		return
	}
	manifestBytes, err := json.Marshal(manifest)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if err := os.WriteFile(filepath.Join(jobDir, "scenes.json"), manifestBytes, 0o644); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	audioPath := ""
	if len(audioBytes) > 0 {
		audioPath = filepath.Join(jobDir, "audio"+audioExt)
		if err := os.WriteFile(audioPath, audioBytes, 0o644); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
	}

	scriptPath := filepath.Join(jobDir, "render.mjs")
	if err := os.WriteFile(scriptPath, []byte(videoRenderScript), 0o644); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	nodeBin := filepath.Join(toolchains.stackDir("nodejs"), "runtime", "bin", "node")
	videoRoot := toolchains.stackDir("video")
	sysrootDir := filepath.Join(videoRoot, "sysroot")
	goos, goarch := toolchains.currentPlatform()
	videoPaths, pathsErr := videoExecutablePaths(videoRoot, goos, goarch)
	if pathsErr != nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "toolchain_not_installed", "stack": "video", "message": pathsErr.Error()})
		return
	}
	for _, required := range []string{videoPaths.Browser, videoPaths.FFmpeg} {
		if info, statErr := os.Stat(required); statErr != nil || info.IsDir() {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "toolchain_not_installed", "stack": "video", "message": "video toolchain runtime is incomplete; run Repair in Workspace Settings"})
			return
		}
	}

	renderCtx, cancel := context.WithTimeout(r.Context(), 6*time.Minute)
	defer cancel()

	lim := DefaultBuildLimits()
	lim.CPUSeconds = 300
	lim.MaxFSizeMB = 512

	var outBuf bytes.Buffer
	cmd := exec.CommandContext(renderCtx, nodeBin, scriptPath)
	cmd.Dir = jobDir
	sysrootReady := false
	if info, err := os.Stat(filepath.Join(sysrootDir, "usr", "lib")); err == nil && info.IsDir() {
		sysrootReady = true
	}
	ldPath := filepath.Dir(videoPaths.FFmpeg)
	if sysrootReady {
		ldPath = ldPath + ":" + videoSysrootLDLibraryPath(sysrootDir)
	}
	cmd.Env = []string{
		"PATH=" + filepath.Join(toolchains.stackDir("nodejs"), "runtime", "bin"),
		"HOME=" + homeDir,
		"TMPDIR=" + tmpDir,
		"TEMP=" + tmpDir,
		"TMP=" + tmpDir,
		"LD_LIBRARY_PATH=" + ldPath,
		"BROWSER_EXECUTABLE=" + videoPaths.Browser,
		"FFMPEG_PATH=" + videoPaths.FFmpeg,
		"FFPROBE_PATH=" + videoPaths.FFprobe,
		"VIDEO_TOOLCHAIN_DIR=" + videoRoot,
		"JOB_DIR=" + jobDir,
		"VIDEO_WIDTH=" + strconv.Itoa(req.Width),
		"VIDEO_HEIGHT=" + strconv.Itoa(req.Height),
		"VIDEO_FPS=" + strconv.Itoa(req.FPS),
		"VIDEO_FORMAT=" + format,
		"AUDIO_PATH=" + audioPath,
	}
	if runtime.GOOS == "darwin" && ldPath != "" {
		cmd.Env = append(cmd.Env, "DYLD_LIBRARY_PATH="+ldPath)
	}
	if runtime.GOOS == "linux" && sysrootReady {
		cmd.Env = append(cmd.Env, videoSysrootFontEnv(sysrootDir)...)
	}
	cleanup, isoErr := prepareIsolatedWorkloadWithOptions("video:"+filepath.Base(jobDir), jobDir, cmd, SandboxOptions{
		ToolchainDir:   toolchains.stackDir("nodejs"),
		ExtraReadPaths: []string{videoRoot},
		TmpDir:         tmpDir,
		IsolateNet:     true,
		Limits:         lim,
	})
	if isoErr != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error":  "video_render_failed",
			"detail": isoErr.Error(),
		})
		return
	}
	defer cleanup()
	cmd.Stdout = &outBuf
	cmd.Stderr = &outBuf

	runErr := cmd.Run()
	if runErr != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error":  "video_render_failed",
			"detail": outBuf.String(),
		})
		return
	}

	outName := "out.mp4"
	contentType := "video/mp4"
	dispName := "render.mp4"
	if format == "webm-alpha" {
		outName = "out.webm"
		contentType = "video/webm"
		dispName = "render.webm"
	}

	outPath := filepath.Join(jobDir, outName)
	f, err := os.Open(outPath)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "missing_rendered_video"})
		return
	}
	defer func() { _ = f.Close() }()

	st, err := f.Stat()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, dispName))
	w.Header().Set("Content-Length", strconv.FormatInt(st.Size(), 10))
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, f)
}
