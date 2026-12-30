package execbroker

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandboxd"
)

func safeResolveWorkDirOutput(workDir, relPath string, maxBytes int64) (string, os.FileInfo, error) {
	clean, err := ValidateDeclaredOutputPath(relPath)
	if err != nil {
		return "", nil, err
	}
	rootReal, err := filepath.EvalSymlinks(workDir)
	if err != nil {
		return "", nil, fmt.Errorf("%w: workspace root unavailable", ErrArtifactPathRejected)
	}
	cur := rootReal
	parts := strings.Split(clean, "/")
	for i, seg := range parts {
		cur = filepath.Join(cur, seg)
		info, lErr := os.Lstat(cur)
		if lErr != nil {
			if os.IsNotExist(lErr) {
				return "", nil, fmt.Errorf("%w: %s", ErrArtifactOutputMissing, clean)
			}
			return "", nil, lErr
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return "", nil, fmt.Errorf("%w: symlink rejected at %s", ErrArtifactPathRejected, clean)
		}
		isLast := i == len(parts)-1
		if !isLast {
			if !info.IsDir() {
				return "", nil, fmt.Errorf("%w: non-directory parent at %s", ErrArtifactPathRejected, clean)
			}
			continue
		}
		if !info.Mode().IsRegular() {
			return "", nil, fmt.Errorf("%w: special or directory output rejected at %s", ErrArtifactPathRejected, clean)
		}
		if info.Size() <= 0 {
			return "", nil, fmt.Errorf("%w: empty output file %s", ErrArtifactInvalid, clean)
		}
		if info.Size() > maxBytes {
			return "", nil, fmt.Errorf("%w: %s (%d bytes) exceeds max %d bytes", ErrArtifactQuotaExceeded, clean, info.Size(), maxBytes)
		}
		realTarget, rErr := filepath.EvalSymlinks(cur)
		if rErr != nil || (realTarget != rootReal && !strings.HasPrefix(realTarget, rootReal+string(os.PathSeparator))) {
			return "", nil, fmt.Errorf("%w: path escapes workspace root", ErrArtifactPathRejected)
		}
		return realTarget, info, nil
	}
	return "", nil, ErrArtifactOutputMissing
}

func stageAndHashFile(srcPath, stagePath string, maxBytes int64) (string, int64, error) {
	in, err := os.Open(srcPath)
	if err != nil {
		return "", 0, err
	}
	defer func() { _ = in.Close() }()

	out, err := os.OpenFile(stagePath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o640)
	if err != nil {
		return "", 0, err
	}
	defer func() { _ = out.Close() }()

	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(out, h), io.LimitReader(in, maxBytes+1))
	if err != nil {
		return "", 0, err
	}
	if n <= 0 {
		return "", 0, fmt.Errorf("%w: empty artifact", ErrArtifactInvalid)
	}
	if n > maxBytes {
		return "", 0, fmt.Errorf("%w: artifact exceeds %d byte cap", ErrArtifactQuotaExceeded, maxBytes)
	}
	if err := out.Sync(); err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

type validatedArtifactInfo struct {
	Category   string
	ViewerKind string
	MediaType  string
	Metadata   ArtifactMetadata
}

func validateStagedArtifact(ctx context.Context, stagePath, filename string, size int64, policy ArtifactPolicy) (validatedArtifactInfo, error) {
	head, err := readHeaderBytes(stagePath, 512)
	if err != nil {
		return validatedArtifactInfo{}, err
	}
	ext := strings.ToLower(filepath.Ext(filename))
	kind := detectArtifactFormat(head, ext)

	switch kind {
	case "mp4", "webm", "mp3", "wav", "ogg":
		return validateMediaArtifact(ctx, stagePath, kind, policy)
	case "png", "jpeg", "webp":
		return validateRasterImage(stagePath, kind)
	case "svg":
		return validateSVGArtifact(stagePath)
	case "glb":
		return validateGLBArtifact(stagePath, size)
	case "gltf":
		return validateGLTFArtifact(stagePath)
	case "pdf":
		return validatePDFArtifact(stagePath, size)
	case "docx", "pptx":
		return validateOOXMLArtifact(stagePath, kind)
	case "vtt", "srt":
		return validateSubtitleArtifact(stagePath, kind)
	default:
		if isKnownPreviewExtension(ext) {
			return validatedArtifactInfo{}, fmt.Errorf("%w: file %q content does not match declared %s format", ErrArtifactInvalid, filename, ext)
		}
		return validatedArtifactInfo{
			Category:   "binary",
			ViewerKind: "download",
			MediaType:  "application/octet-stream",
		}, nil
	}
}

func readHeaderBytes(path string, n int) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	buf := make([]byte, n)
	readN, err := io.ReadFull(f, buf)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return nil, err
	}
	return buf[:readN], nil
}

func isKnownPreviewExtension(ext string) bool {
	switch ext {
	case ".mp4", ".m4v", ".webm", ".mp3", ".wav", ".ogg", ".oga",
		".png", ".jpg", ".jpeg", ".webp", ".svg", ".glb", ".gltf", ".pdf", ".docx", ".pptx", ".vtt", ".srt":
		return true
	}
	return false
}

func detectArtifactFormat(head []byte, ext string) string {
	switch {
	case len(head) >= 12 && string(head[4:8]) == "ftyp":
		return "mp4"
	case len(head) >= 4 && head[0] == 0x1a && head[1] == 0x45 && head[2] == 0xdf && head[3] == 0xa3:
		return "webm"
	case len(head) >= 12 && string(head[0:4]) == "RIFF" && string(head[8:12]) == "WAVE":
		return "wav"
	case len(head) >= 4 && string(head[0:4]) == "OggS":
		return "ogg"
	case (len(head) >= 3 && string(head[0:3]) == "ID3") || (len(head) >= 2 && head[0] == 0xff && (head[1]&0xe0) == 0xe0 && ext == ".mp3"):
		return "mp3"
	case len(head) >= 8 && string(head[0:8]) == "\x89PNG\r\n\x1a\n":
		return "png"
	case len(head) >= 3 && head[0] == 0xff && head[1] == 0xd8 && head[2] == 0xff:
		return "jpeg"
	case len(head) >= 12 && string(head[0:4]) == "RIFF" && string(head[8:12]) == "WEBP":
		return "webp"
	case len(head) >= 12 && string(head[0:4]) == "glTF" && binary.LittleEndian.Uint32(head[4:8]) == 2:
		return "glb"
	case len(head) >= 5 && string(head[0:5]) == "%PDF-":
		return "pdf"
	case len(head) >= 4 && head[0] == 'P' && head[1] == 'K' && head[2] == 0x03 && head[3] == 0x04 && ext == ".docx":
		return "docx"
	case len(head) >= 4 && head[0] == 'P' && head[1] == 'K' && head[2] == 0x03 && head[3] == 0x04 && ext == ".pptx":
		return "pptx"
	}
	trimmed := strings.TrimSpace(string(head))
	if ext == ".svg" && (strings.HasPrefix(trimmed, "<svg") || strings.HasPrefix(trimmed, "<?xml")) {
		return "svg"
	}
	if ext == ".gltf" && strings.HasPrefix(trimmed, "{") {
		return "gltf"
	}
	if ext == ".vtt" && strings.HasPrefix(strings.TrimPrefix(trimmed, "\xef\xbb\xbf"), "WEBVTT") {
		return "vtt"
	}
	if ext == ".srt" && strings.Contains(trimmed, "-->") {
		return "srt"
	}
	return "binary"
}

func validateMediaArtifact(ctx context.Context, stagePath, kind string, policy ArtifactPolicy) (validatedArtifactInfo, error) {
	caps := DiscoverCapabilities()
	if strict, reason := StrictExecutionReady(caps.Sandbox); !strict {
		return validatedArtifactInfo{}, fmt.Errorf("%w: %s", ErrSandboxBlocked, reason)
	}
	ffProbe, err := VerifyTrustedAdmission(caps, "ffmpeg", false)
	if err != nil {
		return validatedArtifactInfo{}, err
	}
	fpProbe, err := VerifyTrustedAdmission(caps, "ffprobe", false)
	if err != nil {
		return validatedArtifactInfo{}, err
	}

	stageDir := filepath.Dir(stagePath)
	base := filepath.Base(stagePath)
	inSandbox := sandboxd.SandboxOutputPath(stageDir, base)
	pCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	limits := sandboxd.DefaultRuntimeLimits()
	cmd := exec.CommandContext(pCtx, fpProbe.BinaryPath,
		"-v", "error",
		"-show_entries", "stream=codec_type,codec_name,width,height,r_frame_rate,sample_rate,channels:format=format_name,duration,bit_rate",
		"-of", "json", inSandbox,
	)
	cmd.Env = buildSanitizedToolEnv(fpProbe, sandboxd.SandboxHomeDir(stageDir), sandboxd.SandboxTmpDir(stageDir), sandboxd.SandboxScratchRoot(stageDir), limits.MemoryMB)
	var out bytes.Buffer
	cmd.Stdout = &out
	cleanup, sbErr := sandboxd.PrepareIsolatedWorkload("art-probe-"+base, stageDir, cmd, sandboxd.SandboxOptions{
		ToolchainDir:     filepath.Dir(fpProbe.BinaryPath),
		ExtraReadPaths:   fpProbe.ReadOnlyPaths,
		TmpDir:           sandboxd.SandboxTmpDir(stageDir),
		OutputBindDir:    stageDir,
		ReadOnlyWorkDir:  true,
		TmpfsSizeBytes:   defaultActiveQuotaBytes,
		QuotaScratchDirs: sandboxQuotaDirs,
		IsolateNet:       true,
		Limits:           limits,
		Driver:           caps.Sandbox.ActiveDriver,
	})
	if cleanup != nil {
		defer cleanup()
	}
	if sbErr != nil || cmd.Run() != nil {
		return validatedArtifactInfo{}, fmt.Errorf("%w: ffprobe rejected %s artifact", ErrArtifactInvalid, kind)
	}

	var parsed struct {
		Streams []struct {
			CodecType  string `json:"codec_type"`
			CodecName  string `json:"codec_name"`
			Width      int    `json:"width"`
			Height     int    `json:"height"`
			FPS        string `json:"r_frame_rate"`
			SampleRate string `json:"sample_rate"`
			Channels   int    `json:"channels"`
		} `json:"streams"`
		Format struct {
			FormatName string `json:"format_name"`
			Duration   string `json:"duration"`
			BitRate    string `json:"bit_rate"`
		} `json:"format"`
	}
	if err := json.Unmarshal(out.Bytes(), &parsed); err != nil || len(parsed.Streams) == 0 {
		return validatedArtifactInfo{}, fmt.Errorf("%w: ffprobe found no valid media streams", ErrArtifactInvalid)
	}
	if !matchesExpectedContainer(kind, parsed.Format.FormatName) {
		return validatedArtifactInfo{}, fmt.Errorf("%w: container %q does not match expected %s format", ErrArtifactInvalid, parsed.Format.FormatName, kind)
	}

	var meta ArtifactMetadata
	for _, st := range parsed.Streams {
		switch st.CodecType {
		case "video":
			meta.HasVideo = true
			if meta.VideoCodec == "" {
				meta.VideoCodec = st.CodecName
				meta.Width = st.Width
				meta.Height = st.Height
				meta.FPS = st.FPS
			}
		case "audio":
			meta.HasAudio = true
			if meta.AudioCodec == "" {
				meta.AudioCodec = st.CodecName
				meta.Channels = st.Channels
				if sr, srErr := strconv.Atoi(strings.TrimSpace(st.SampleRate)); srErr == nil {
					meta.SampleRate = sr
				}
			}
		}
	}
	if !meta.HasVideo && !meta.HasAudio {
		return validatedArtifactInfo{}, fmt.Errorf("%w: media file has neither video nor audio stream", ErrArtifactInvalid)
	}
	if d, dErr := strconv.ParseFloat(strings.TrimSpace(parsed.Format.Duration), 64); dErr == nil {
		meta.DurationSec = d
		if policy.MaxMediaDurationSec > 0 && d > float64(policy.MaxMediaDurationSec) {
			return validatedArtifactInfo{}, fmt.Errorf("%w: media duration %.2fs exceeds %ds limit", ErrArtifactQuotaExceeded, d, policy.MaxMediaDurationSec)
		}
	}
	if br, bErr := strconv.ParseInt(strings.TrimSpace(parsed.Format.BitRate), 10, 64); bErr == nil {
		meta.BitRate = br
	}
	if meta.HasVideo {
		if meta.Width <= 0 || meta.Height <= 0 {
			return validatedArtifactInfo{}, fmt.Errorf("%w: invalid video dimensions", ErrArtifactInvalid)
		}
		if meta.Width > policy.MaxMediaWidth || meta.Height > policy.MaxMediaHeight {
			return validatedArtifactInfo{}, fmt.Errorf("%w: video %dx%d exceeds %dx%d limit", ErrArtifactQuotaExceeded, meta.Width, meta.Height, policy.MaxMediaWidth, policy.MaxMediaHeight)
		}
		if fpsVal, ok := parseFPSRational(meta.FPS); ok && policy.MaxMediaFPS > 0 && fpsVal > float64(policy.MaxMediaFPS)+0.01 {
			return validatedArtifactInfo{}, fmt.Errorf("%w: video %.2f fps exceeds %d fps limit", ErrArtifactQuotaExceeded, fpsVal, policy.MaxMediaFPS)
		}
	}

	dCmd := exec.CommandContext(pCtx, ffProbe.BinaryPath, "-v", "error", "-i", inSandbox, "-f", "null", "-")
	dCmd.Env = buildSanitizedToolEnv(ffProbe, sandboxd.SandboxHomeDir(stageDir), sandboxd.SandboxTmpDir(stageDir), sandboxd.SandboxScratchRoot(stageDir), limits.MemoryMB)
	dClean, dErr := sandboxd.PrepareIsolatedWorkload("art-dec-"+base, stageDir, dCmd, sandboxd.SandboxOptions{
		ToolchainDir:     filepath.Dir(ffProbe.BinaryPath),
		ExtraReadPaths:   ffProbe.ReadOnlyPaths,
		TmpDir:           sandboxd.SandboxTmpDir(stageDir),
		OutputBindDir:    stageDir,
		ReadOnlyWorkDir:  true,
		TmpfsSizeBytes:   defaultActiveQuotaBytes,
		QuotaScratchDirs: sandboxQuotaDirs,
		IsolateNet:       true,
		Limits:           limits,
		Driver:           caps.Sandbox.ActiveDriver,
	})
	if dClean != nil {
		defer dClean()
	}
	if dErr != nil || dCmd.Run() != nil {
		return validatedArtifactInfo{}, fmt.Errorf("%w: ffmpeg decode verification failed", ErrArtifactInvalid)
	}
	meta.DecodeVerified = true

	mediaTypes := map[string]string{
		"mp4":  "video/mp4",
		"webm": "video/webm",
		"mp3":  "audio/mpeg",
		"wav":  "audio/wav",
		"ogg":  "audio/ogg",
	}
	category := "audio"
	viewerKind := "audio"
	if meta.HasVideo {
		category = "video"
		viewerKind = "video"
	} else if kind == "mp4" {
		mediaTypes["mp4"] = "audio/mp4"
	}
	return validatedArtifactInfo{
		Category:   category,
		ViewerKind: viewerKind,
		MediaType:  mediaTypes[kind],
		Metadata:   meta,
	}, nil
}

func matchesExpectedContainer(kind, formatName string) bool {
	low := strings.ToLower(strings.TrimSpace(formatName))
	if low == "" {
		return false
	}
	parts := strings.Split(low, ",")
	has := func(candidates ...string) bool {
		for _, p := range parts {
			p = strings.TrimSpace(p)
			for _, c := range candidates {
				if p == c {
					return true
				}
			}
		}
		return false
	}
	switch kind {
	case "mp4":
		return has("mp4", "mov", "m4a", "3gp", "3g2", "mj2")
	case "webm":
		return has("webm", "matroska")
	case "mp3":
		return has("mp3")
	case "wav":
		return has("wav")
	case "ogg":
		return has("ogg")
	default:
		return false
	}
}

func parseFPSRational(raw string) (float64, bool) {
	parts := strings.Split(strings.TrimSpace(raw), "/")
	if len(parts) != 2 {
		v, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
		return v, err == nil && v > 0
	}
	num, err1 := strconv.ParseFloat(parts[0], 64)
	den, err2 := strconv.ParseFloat(parts[1], 64)
	if err1 != nil || err2 != nil || den <= 0 || num <= 0 {
		return 0, false
	}
	return num / den, true
}

func validateRasterImage(stagePath, kind string) (validatedArtifactInfo, error) {
	if kind == "webp" {
		w, h, err := decodeWebPDimensions(stagePath)
		if err != nil {
			return validatedArtifactInfo{}, fmt.Errorf("%w: %v", ErrArtifactInvalid, err)
		}
		return validatedArtifactInfo{
			Category:   "image",
			ViewerKind: "image",
			MediaType:  "image/webp",
			Metadata: ArtifactMetadata{
				Width:          w,
				Height:         h,
				DecodeVerified: false,
				Warning:        "WebP container header validated; full pixel decode not performed",
			},
		}, nil
	}
	f, err := os.Open(stagePath)
	if err != nil {
		return validatedArtifactInfo{}, err
	}
	defer func() { _ = f.Close() }()
	cfg, _, err := image.DecodeConfig(f)
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return validatedArtifactInfo{}, fmt.Errorf("%w: malformed %s image", ErrArtifactInvalid, kind)
	}
	if cfg.Width > 8192 || cfg.Height > 8192 {
		return validatedArtifactInfo{}, fmt.Errorf("%w: %s dimensions %dx%d exceed 8192x8192 cap", ErrArtifactQuotaExceeded, kind, cfg.Width, cfg.Height)
	}
	if _, sErr := f.Seek(0, io.SeekStart); sErr != nil {
		return validatedArtifactInfo{}, sErr
	}
	if _, _, dErr := image.Decode(f); dErr != nil {
		return validatedArtifactInfo{}, fmt.Errorf("%w: corrupt or truncated %s payload: %v", ErrArtifactInvalid, kind, dErr)
	}
	mt := "image/png"
	if kind == "jpeg" {
		mt = "image/jpeg"
	}
	return validatedArtifactInfo{
		Category:   "image",
		ViewerKind: "image",
		MediaType:  mt,
		Metadata:   ArtifactMetadata{Width: cfg.Width, Height: cfg.Height, DecodeVerified: true},
	}, nil
}

func decodeWebPDimensions(path string) (int, int, error) {
	info, sErr := os.Stat(path)
	if sErr != nil {
		return 0, 0, sErr
	}
	b, err := readHeaderBytes(path, 32)
	if err != nil || len(b) < 24 || string(b[0:4]) != "RIFF" || string(b[8:12]) != "WEBP" {
		return 0, 0, errors.New("invalid WebP header")
	}
	riffLen := int64(binary.LittleEndian.Uint32(b[4:8])) + 8
	if riffLen != info.Size() {
		return 0, 0, errors.New("WebP RIFF chunk size mismatch")
	}
	chunk := string(b[12:16])
	switch chunk {
	case "VP8X":
		if len(b) < 30 {
			return 0, 0, errors.New("truncated VP8X header")
		}
		w := 1 + int(b[24]) | (int(b[25]) << 8) | (int(b[26]) << 16)
		h := 1 + int(b[27]) | (int(b[28]) << 8) | (int(b[29]) << 16)
		return w, h, nil
	case "VP8L":
		if len(b) < 25 || b[20] != 0x2f {
			return 0, 0, errors.New("invalid VP8L header")
		}
		bits := binary.LittleEndian.Uint32(b[21:25])
		w := int(bits&0x3fff) + 1
		h := int((bits>>14)&0x3fff) + 1
		return w, h, nil
	case "VP8 ":
		if len(b) < 30 {
			return 0, 0, errors.New("truncated VP8 header")
		}
		w := int(binary.LittleEndian.Uint16(b[26:28]) & 0x3fff)
		h := int(binary.LittleEndian.Uint16(b[28:30]) & 0x3fff)
		return w, h, nil
	default:
		return 0, 0, errors.New("unsupported WebP chunk")
	}
}

func validateSVGArtifact(stagePath string) (validatedArtifactInfo, error) {
	raw, err := os.ReadFile(stagePath)
	if err != nil {
		return validatedArtifactInfo{}, err
	}
	dec := xml.NewDecoder(bytes.NewReader(raw))
	hasRootSVG := false
	inStyle := false
	for {
		tok, tErr := dec.Token()
		if errors.Is(tErr, io.EOF) {
			break
		}
		if tErr != nil {
			return validatedArtifactInfo{}, fmt.Errorf("%w: malformed SVG XML: %v", ErrArtifactInvalid, tErr)
		}
		switch v := tok.(type) {
		case xml.Directive:
			upper := strings.ToUpper(string(v))
			if strings.Contains(upper, "DOCTYPE") || strings.Contains(upper, "ENTITY") {
				return validatedArtifactInfo{}, fmt.Errorf("%w: SVG DOCTYPE/ENTITY directives are forbidden", ErrArtifactInvalid)
			}
		case xml.EndElement:
			if strings.EqualFold(v.Name.Local, "style") {
				inStyle = false
			}
		case xml.CharData:
			if inStyle {
				low := strings.ToLower(string(v))
				if strings.Contains(low, "@import") || strings.Contains(low, "url(http") || strings.Contains(low, "expression(") {
					return validatedArtifactInfo{}, fmt.Errorf("%w: SVG <style> external/active directives are forbidden", ErrArtifactInvalid)
				}
			}
		case xml.StartElement:
			name := strings.ToLower(v.Name.Local)
			if !hasRootSVG {
				if name != "svg" {
					return validatedArtifactInfo{}, fmt.Errorf("%w: SVG root element must be <svg>", ErrArtifactInvalid)
				}
				hasRootSVG = true
			}
			if name == "script" || name == "foreignobject" {
				return validatedArtifactInfo{}, fmt.Errorf("%w: SVG <%s> element is forbidden", ErrArtifactInvalid, name)
			}
			if name == "style" {
				inStyle = true
			}
			for _, attr := range v.Attr {
				an := strings.ToLower(attr.Name.Local)
				av := strings.ToLower(strings.TrimSpace(attr.Value))
				if strings.HasPrefix(an, "on") {
					return validatedArtifactInfo{}, fmt.Errorf("%w: SVG event handler attribute %q is forbidden", ErrArtifactInvalid, an)
				}
				if strings.Contains(av, "javascript:") || strings.Contains(av, "vbscript:") || strings.Contains(av, "data:text/html") {
					return validatedArtifactInfo{}, fmt.Errorf("%w: SVG active URI in %q is forbidden", ErrArtifactInvalid, an)
				}
				if (an == "href" || an == "src") && (strings.HasPrefix(av, "http://") || strings.HasPrefix(av, "https://") || strings.HasPrefix(av, "//")) {
					return validatedArtifactInfo{}, fmt.Errorf("%w: SVG external resource URI in %q is forbidden", ErrArtifactInvalid, an)
				}
			}
		}
	}
	if !hasRootSVG {
		return validatedArtifactInfo{}, fmt.Errorf("%w: missing <svg> root element", ErrArtifactInvalid)
	}
	return validatedArtifactInfo{
		Category:   "image",
		ViewerKind: "svg",
		MediaType:  "image/svg+xml",
		Metadata: ArtifactMetadata{
			DecodeVerified: false,
			Warning:        "SVG XML sanitized structurally; rendered via isolated <img> without script execution",
		},
	}, nil
}

func validateGLBArtifact(stagePath string, size int64) (validatedArtifactInfo, error) {
	if size < 20 {
		return validatedArtifactInfo{}, fmt.Errorf("%w: truncated GLB file", ErrArtifactInvalid)
	}
	raw, err := os.ReadFile(stagePath)
	if err != nil {
		return validatedArtifactInfo{}, err
	}
	if string(raw[0:4]) != "glTF" || binary.LittleEndian.Uint32(raw[4:8]) != 2 {
		return validatedArtifactInfo{}, fmt.Errorf("%w: invalid GLB header or version", ErrArtifactInvalid)
	}
	totalLen := binary.LittleEndian.Uint32(raw[8:12])
	if int64(totalLen) != size {
		return validatedArtifactInfo{}, fmt.Errorf("%w: GLB length mismatch", ErrArtifactInvalid)
	}
	jsonLen := binary.LittleEndian.Uint32(raw[12:16])
	jsonType := binary.LittleEndian.Uint32(raw[16:20])
	if jsonType != 0x4E4F534A || 20+int(jsonLen) > len(raw) {
		return validatedArtifactInfo{}, fmt.Errorf("%w: invalid GLB JSON chunk", ErrArtifactInvalid)
	}
	meta, err := validateGLTFJSON(raw[20 : 20+int(jsonLen)])
	if err != nil {
		return validatedArtifactInfo{}, err
	}
	return validatedArtifactInfo{
		Category:   "model3d",
		ViewerKind: "model3d",
		MediaType:  "model/gltf-binary",
		Metadata:   meta,
	}, nil
}

func validateGLTFArtifact(stagePath string) (validatedArtifactInfo, error) {
	raw, err := os.ReadFile(stagePath)
	if err != nil {
		return validatedArtifactInfo{}, err
	}
	meta, err := validateGLTFJSON(raw)
	if err != nil {
		return validatedArtifactInfo{}, err
	}
	return validatedArtifactInfo{
		Category:   "model3d",
		ViewerKind: "model3d",
		MediaType:  "model/gltf+json",
		Metadata:   meta,
	}, nil
}

func validateGLTFJSON(raw []byte) (ArtifactMetadata, error) {
	var doc struct {
		Asset struct {
			Version string `json:"version"`
		} `json:"asset"`
		ExtensionsRequired []string          `json:"extensionsRequired"`
		Meshes             []json.RawMessage `json:"meshes"`
		Nodes              []json.RawMessage `json:"nodes"`
		Buffers            []struct {
			URI        string `json:"uri"`
			ByteLength int    `json:"byteLength"`
		} `json:"buffers"`
		BufferViews []struct {
			Buffer     int `json:"buffer"`
			ByteOffset int `json:"byteOffset"`
			ByteLength int `json:"byteLength"`
		} `json:"bufferViews"`
		Accessors []struct {
			BufferView *int `json:"bufferView"`
			Count      int  `json:"count"`
		} `json:"accessors"`
		Images []struct {
			URI string `json:"uri"`
		} `json:"images"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return ArtifactMetadata{}, fmt.Errorf("%w: invalid glTF JSON: %v", ErrArtifactInvalid, err)
	}
	if !strings.HasPrefix(strings.TrimSpace(doc.Asset.Version), "2.") {
		return ArtifactMetadata{}, fmt.Errorf("%w: unsupported glTF asset version %q", ErrArtifactInvalid, doc.Asset.Version)
	}
	for _, b := range doc.Buffers {
		if b.URI != "" && !strings.HasPrefix(strings.ToLower(b.URI), "data:") {
			return ArtifactMetadata{}, fmt.Errorf("%w: external glTF buffer URI %q is blocked", ErrArtifactInvalid, b.URI)
		}
	}
	for _, bv := range doc.BufferViews {
		if bv.Buffer < 0 || bv.Buffer >= len(doc.Buffers) || bv.ByteOffset < 0 || bv.ByteLength <= 0 || bv.ByteOffset+bv.ByteLength > doc.Buffers[bv.Buffer].ByteLength {
			return ArtifactMetadata{}, fmt.Errorf("%w: glTF bufferView out of buffer bounds", ErrArtifactInvalid)
		}
	}
	for _, acc := range doc.Accessors {
		if acc.Count < 0 || acc.Count > 200_000 {
			return ArtifactMetadata{}, fmt.Errorf("%w: glTF accessor count %d exceeds 200000 vertex cap", ErrArtifactQuotaExceeded, acc.Count)
		}
		if acc.BufferView != nil && (*acc.BufferView < 0 || *acc.BufferView >= len(doc.BufferViews)) {
			return ArtifactMetadata{}, fmt.Errorf("%w: glTF accessor bufferView index out of range", ErrArtifactInvalid)
		}
	}
	for _, img := range doc.Images {
		if img.URI != "" && !strings.HasPrefix(strings.ToLower(img.URI), "data:") {
			return ArtifactMetadata{}, fmt.Errorf("%w: external glTF image URI %q is blocked", ErrArtifactInvalid, img.URI)
		}
	}
	warning := "glTF 2.0 JSON/buffer bounds validated; wireframe preview only"
	if len(doc.ExtensionsRequired) > 0 {
		warning = fmt.Sprintf("glTF requires extensions (%s) which are not supported in wireframe preview", strings.Join(doc.ExtensionsRequired, ", "))
	}
	return ArtifactMetadata{
		MeshCount:      len(doc.Meshes),
		NodeCount:      len(doc.Nodes),
		DecodeVerified: false,
		Warning:        warning,
	}, nil
}

func validatePDFArtifact(stagePath string, size int64) (validatedArtifactInfo, error) {
	if size < 32 {
		return validatedArtifactInfo{}, fmt.Errorf("%w: truncated PDF", ErrArtifactInvalid)
	}
	raw, err := os.ReadFile(stagePath)
	if err != nil {
		return validatedArtifactInfo{}, err
	}
	if !bytes.HasPrefix(raw, []byte("%PDF-1.")) && !bytes.HasPrefix(raw, []byte("%PDF-2.")) {
		return validatedArtifactInfo{}, fmt.Errorf("%w: invalid %%PDF- version header", ErrArtifactInvalid)
	}
	tailStart := max(len(raw)-1024, 0)
	if !bytes.Contains(raw[tailStart:], []byte("%%EOF")) {
		return validatedArtifactInfo{}, fmt.Errorf("%w: missing %%EOF trailer", ErrArtifactInvalid)
	}
	hasXRef := bytes.Contains(raw, []byte("xref")) || bytes.Contains(raw, []byte("/Type /XRef"))
	if !hasXRef || !bytes.Contains(raw, []byte("startxref")) || (!bytes.Contains(raw, []byte("trailer")) && !bytes.Contains(raw, []byte("/Root"))) {
		return validatedArtifactInfo{}, fmt.Errorf("%w: incomplete PDF cross-reference or trailer structure", ErrArtifactInvalid)
	}
	for _, danger := range [][]byte{[]byte("/JavaScript"), []byte("/JS "), []byte("/Launch"), []byte("/RichMedia"), []byte("/OpenAction"), []byte("/AA ")} {
		if bytes.Contains(raw, danger) {
			return validatedArtifactInfo{}, fmt.Errorf("%w: active PDF action %s is forbidden", ErrArtifactInvalid, string(danger))
		}
	}
	pages := bytes.Count(raw, []byte("/Type /Page")) - bytes.Count(raw, []byte("/Type /Pages"))
	if pages < 0 {
		pages = 0
	}
	return validatedArtifactInfo{
		Category:   "document",
		ViewerKind: "pdf",
		MediaType:  "application/pdf",
		Metadata: ArtifactMetadata{
			PageCount:      pages,
			DecodeVerified: true,
		},
	}, nil
}

func validateSubtitleArtifact(stagePath, kind string) (validatedArtifactInfo, error) {
	raw, err := os.ReadFile(stagePath)
	if err != nil {
		return validatedArtifactInfo{}, err
	}
	text := strings.TrimPrefix(string(raw), "\xef\xbb\xbf")
	low := strings.ToLower(text)
	if strings.Contains(low, "<script") || strings.Contains(low, "javascript:") {
		return validatedArtifactInfo{}, fmt.Errorf("%w: unsafe script content in subtitle file", ErrArtifactInvalid)
	}
	if kind == "vtt" && !strings.HasPrefix(strings.TrimSpace(text), "WEBVTT") {
		return validatedArtifactInfo{}, fmt.Errorf("%w: missing WEBVTT header", ErrArtifactInvalid)
	}
	if kind == "srt" && !strings.Contains(text, "-->") {
		return validatedArtifactInfo{}, fmt.Errorf("%w: missing SRT timing separator", ErrArtifactInvalid)
	}
	mt := "text/vtt; charset=utf-8"
	if kind == "srt" {
		mt = "application/x-subrip; charset=utf-8"
	}
	return validatedArtifactInfo{
		Category:   "document",
		ViewerKind: "subtitle",
		MediaType:  mt,
		Metadata:   ArtifactMetadata{DecodeVerified: true},
	}, nil
}
