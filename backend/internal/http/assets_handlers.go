package httpapi

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/ir"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
)

const (
	maxAssetUploadBytes = 15 << 20 // 15 MiB per uploaded asset file
	maxMediaUploadBytes = 50 << 20 // 50 MiB per uploaded video or 3D model (sent in chunks, see assets_uploads.go)
)

// isMediaMime reports a video or a 3D model, which have their own, larger limit.
func isMediaMime(m string) bool {
	m = strings.ToLower(strings.TrimSpace(strings.Split(m, ";")[0]))
	return strings.HasPrefix(m, "video/") || strings.HasPrefix(m, "model/")
}

// assetLimit is the largest file of a given type that can be uploaded.
func assetLimit(m string) int64 {
	if isMediaMime(m) {
		return maxMediaUploadBytes
	}
	return maxAssetUploadBytes
}

func (s *server) sameOriginCheck(c *fiber.Ctx) error {
	if origin := c.Get("Origin"); origin != "" && !s.originAllowed(origin) {
		return fiber.NewError(fiber.StatusForbidden, "cross-origin request refused")
	}
	if site := c.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" && site != "none" {
		return fiber.NewError(fiber.StatusForbidden, "cross-site request refused")
	}
	return nil
}

func (s *server) sameOriginMultipart(c *fiber.Ctx) error {
	if err := s.sameOriginCheck(c); err != nil {
		return err
	}
	return c.Next()
}

func isProjectAssetPath(p string) bool {
	rest, ok := strings.CutPrefix(p, "/api/v1/projects/")
	if !ok {
		return false
	}
	parts := strings.Split(rest, "/")
	if len(parts) == 4 && parts[1] == "assets" && parts[2] == "uploads" && parts[0] != "" && parts[3] != "" {
		return true // a piece of a chunked upload: its size is checked by its own handler
	}
	return (len(parts) == 2 || len(parts) == 3) && parts[1] == "assets" && parts[0] != ""
}

func safeAssetStorageKey(raw string) (string, bool) {
	if raw == "" || strings.Contains(raw, "/") || strings.Contains(raw, `\`) || strings.Contains(raw, "..") {
		return "", false
	}
	base := filepath.Base(raw)
	if base != raw || base == "." || base == ".." {
		return "", false
	}
	return base, true
}

func allowedAssetMime(m string) bool {
	m = strings.ToLower(strings.TrimSpace(strings.Split(m, ";")[0]))
	if m == "" {
		return true
	}
	if strings.HasPrefix(m, "image/") || strings.HasPrefix(m, "font/") || strings.HasPrefix(m, "application/font-") {
		return true
	}
	switch m {
	case "application/vnd.ms-fontobject", "application/pdf", "application/octet-stream", "text/plain", "text/css", "application/json",
		"video/mp4", "video/webm", "model/gltf-binary", "model/gltf+json":
		return true
	default:
		return false
	}
}

func isDangerousSniffedPayload(sniffBuf []byte, sniffed string) bool {
	if strings.HasPrefix(sniffed, "text/html") {
		return true
	}
	if bytes.HasPrefix(sniffBuf, []byte("\x7fELF")) ||
		bytes.HasPrefix(sniffBuf, []byte("#!")) ||
		(len(sniffBuf) >= 2 && sniffBuf[0] == 'M' && sniffBuf[1] == 'Z' && sniffed == "application/octet-stream") {
		return true
	}
	if len(sniffBuf) >= 4 {
		magic := string(sniffBuf[:4])
		if magic == "\xfe\xed\xfa\xce" || magic == "\xce\xfa\xed\xfe" || magic == "\xfe\xed\xfa\xcf" || magic == "\xcf\xfa\xed\xfe" {
			return true
		}
	}
	return false
}

func matchesClaimedImage(partMime string, sniffBuf []byte, sniffed string) bool {
	lower := strings.ToLower(strings.TrimSpace(partMime))
	if lower == "image/svg+xml" {
		trimmed := strings.ToLower(strings.TrimSpace(string(sniffBuf)))
		return strings.Contains(trimmed, "<svg")
	}
	if strings.HasPrefix(sniffed, "image/") {
		return true
	}
	if len(sniffBuf) >= 12 && string(sniffBuf[4:8]) == "ftyp" {
		brand := string(sniffBuf[8:12])
		if brand == "avif" || brand == "avis" {
			return true
		}
	}
	return len(sniffBuf) >= 4 && bytes.HasPrefix(sniffBuf, []byte{0x00, 0x00, 0x01, 0x00})
}

// matchesClaimedMedia checks that a video or a 3D model really is what its type says, from its first bytes.
func matchesClaimedMedia(partMime string, sniffBuf []byte) bool {
	switch strings.ToLower(strings.TrimSpace(partMime)) {
	case "video/mp4":
		return len(sniffBuf) >= 12 && string(sniffBuf[4:8]) == "ftyp"
	case "video/webm":
		return bytes.HasPrefix(sniffBuf, []byte{0x1a, 0x45, 0xdf, 0xa3})
	case "model/gltf-binary":
		return bytes.HasPrefix(sniffBuf, []byte("glTF"))
	case "model/gltf+json":
		return bytes.HasPrefix(bytes.TrimSpace(sniffBuf), []byte("{"))
	}
	return false
}

// looksLikeSVG reports an SVG document: markup whose root, after an optional XML declaration, is <svg.
func looksLikeSVG(head []byte) bool {
	text := strings.ToLower(strings.TrimSpace(string(head)))
	if !strings.HasPrefix(text, "<") {
		return false
	}
	text = strings.TrimSpace(strings.TrimPrefix(text, "\ufeff"))
	if strings.HasPrefix(text, "<?xml") {
		if end := strings.Index(text, "?>"); end >= 0 {
			text = strings.TrimSpace(text[end+2:])
		}
	}
	return strings.HasPrefix(text, "<svg") || strings.HasPrefix(text, "<!doctype svg")
}

// mediaMimeOfBytes names a video or a 3D model that arrived as a plain binary, from its first bytes; "" when it is neither.
func mediaMimeOfBytes(sniffBuf []byte, fileName string) string {
	switch {
	case matchesClaimedMedia("video/mp4", sniffBuf):
		return "video/mp4"
	case matchesClaimedMedia("video/webm", sniffBuf):
		return "video/webm"
	case matchesClaimedMedia("model/gltf-binary", sniffBuf):
		return "model/gltf-binary"
	case strings.EqualFold(filepath.Ext(fileName), ".gltf") && matchesClaimedMedia("model/gltf+json", sniffBuf):
		return "model/gltf+json"
	}
	return ""
}

// classifyAsset decides what an upload really is from the type it claims and its first bytes (at most 512 are read), and
// whether it may be stored. It returns the type to record. Nothing is trusted from the file name except for telling a
// glTF text file from other text.
func classifyAsset(claimed, fileName string, head []byte) (string, bool) {
	sniffed := ""
	if len(head) > 0 {
		sniffed = strings.ToLower(strings.TrimSpace(strings.Split(http.DetectContentType(head), ";")[0]))
	}
	if isDangerousSniffedPayload(head, sniffed) {
		return "", false
	}
	mimeType := strings.TrimSpace(strings.Split(claimed, ";")[0])
	if mimeType == "" || mimeType == "application/octet-stream" || mimeType == "text/plain" {
		if media := mediaMimeOfBytes(head, fileName); media != "" {
			mimeType = media
		} else if (mimeType == "" || mimeType == "application/octet-stream") && looksLikeSVG(head) {
			mimeType = "image/svg+xml" // a client that sends every file as plain binary still sends an SVG
		} else if mimeType == "" || mimeType == "application/octet-stream" {
			if sniffed != "" {
				mimeType = sniffed
			} else {
				mimeType = "application/octet-stream"
			}
		}
	}
	if !allowedAssetMime(mimeType) ||
		(len(head) > 0 && strings.HasPrefix(strings.ToLower(mimeType), "image/") && !matchesClaimedImage(mimeType, head, sniffed)) ||
		(isMediaMime(mimeType) && !matchesClaimedMedia(mimeType, head)) {
		return "", false
	}
	return mimeType, true
}

// assetExtensions is the extension of each type an upload may be stored as. The extension of a stored file comes from the
// type the content was checked as, never from the name the uploader chose: a file named a.html that is really an MP4 is
// stored as a.mp4. (OWASP File Upload Cheat Sheet: the server names the file and decides its extension.)
var assetExtensions = map[string]string{
	"image/png": ".png", "image/jpeg": ".jpg", "image/webp": ".webp", "image/gif": ".gif", "image/avif": ".avif",
	"image/svg+xml": ".svg", "image/bmp": ".bmp", "image/x-icon": ".ico", "image/vnd.microsoft.icon": ".ico", "image/tiff": ".tiff",
	"font/woff2": ".woff2", "font/woff": ".woff", "font/ttf": ".ttf", "font/otf": ".otf", "font/sfnt": ".ttf",
	"application/vnd.ms-fontobject": ".eot", "application/font-woff": ".woff", "application/font-woff2": ".woff2",
	"application/pdf": ".pdf", "application/json": ".json", "text/css": ".css", "text/plain": ".txt",
	"video/mp4": ".mp4", "video/webm": ".webm", "model/gltf-binary": ".glb", "model/gltf+json": ".gltf",
}

// canonicalExtension is the extension a stored file of this type gets. A type with no entry gets ".bin".
func canonicalExtension(mimeType string) string {
	if ext, ok := assetExtensions[strings.ToLower(strings.TrimSpace(strings.Split(mimeType, ";")[0]))]; ok {
		return ext
	}
	return ".bin"
}

// storedFileName is the name a file is kept and shown under: the uploader's name made safe, with the extension of the
// type the content was checked as.
func storedFileName(clientName, mimeType string) string {
	safe := ir.SafeAssetFileName(clientName, "asset", mimeType)
	base := strings.TrimSuffix(safe, filepath.Ext(safe))
	if strings.Trim(base, "-.") == "" {
		base = "asset"
	}
	return base + canonicalExtension(mimeType)
}

// servedTypes is what a stored file is served as, by its extension: the types an asset may be, and nothing that is active
// content. A file whose extension is not here (one stored before extensions came from the checked type, say a.html) is served as
// opaque bytes, so it cannot run as a page. SVG stays an image; it is served inside `Content-Security-Policy: sandbox`.
var servedTypes = func() map[string]string {
	// Where two types share an extension, the first of these names it; they are listed, not left to map order.
	out := map[string]string{
		".jpeg": "image/jpeg", ".jpg": "image/jpeg", ".ico": "image/x-icon", ".ttf": "font/ttf", ".woff": "font/woff", ".woff2": "font/woff2",
	}
	for mimeType, ext := range assetExtensions {
		if _, named := out[ext]; !named {
			out[ext] = mimeType
		}
	}
	return out
}()

func servedType(fileName string) string {
	if t, ok := servedTypes[strings.ToLower(filepath.Ext(fileName))]; ok {
		return t
	}
	return "application/octet-stream"
}

func (s *server) projectAssetsDir(projectID string) string {
	if s.opt.ProjectsDir == "" {
		return ""
	}
	return filepath.Join(s.opt.ProjectsDir, projectID, "assets")
}

func (s *server) uploadProjectAsset(c *fiber.Ctx) error {
	if ok, err := s.requireProjects(c); !ok {
		return err
	}
	if s.opt.ProjectsDir == "" {
		return writeProblem(c, fiber.StatusServiceUnavailable, "storage_not_configured", "Asset storage is not configured on this server.")
	}
	projectID := c.Params("project")
	if !domain.ValidProjectID(projectID) {
		return writeProblem(c, fiber.StatusBadRequest, "bad_request", "Invalid project identifier.")
	}
	if _, err := s.opt.Projects.ProjectByID(c.UserContext(), projectID); err != nil {
		return projectError(c, err)
	}

	mediaType, params, err := mime.ParseMediaType(c.Get("Content-Type"))
	if err != nil || mediaType != "multipart/form-data" || params["boundary"] == "" {
		return fiber.NewError(fiber.StatusUnsupportedMediaType, "multipart/form-data required")
	}

	stream := c.Context().RequestBodyStream()
	if stream == nil {
		stream = bytes.NewReader(c.Body())
	}
	reader := multipart.NewReader(stream, params["boundary"])

	var filePart *multipart.Part
	for {
		part, nextErr := reader.NextPart()
		if errors.Is(nextErr, io.EOF) {
			break
		}
		if nextErr != nil {
			return fiber.NewError(fiber.StatusBadRequest, "invalid multipart payload")
		}
		if part.FormName() == "file" {
			filePart = part
			break
		}
		_ = part.Close()
	}
	if filePart == nil {
		msg := "Form field 'file' is required."
		return writeProblemWithExtensions(c, fiber.StatusBadRequest, "missing_file", msg, map[string]any{"message": msg})
	}
	defer func() { _ = filePart.Close() }()

	partMime := strings.TrimSpace(strings.Split(filePart.Header.Get("Content-Type"), ";")[0])
	sniffBuf := make([]byte, 512)
	n, readErr := io.ReadFull(filePart, sniffBuf)
	if readErr != nil && !errors.Is(readErr, io.EOF) && !errors.Is(readErr, io.ErrUnexpectedEOF) {
		return fiber.NewError(fiber.StatusBadRequest, "failed to read upload")
	}
	sniffBuf = sniffBuf[:n]
	partMime, ok := classifyAsset(partMime, filePart.FileName(), sniffBuf)
	if !ok {
		msg := "Unsupported asset file type."
		return writeProblemWithExtensions(c, fiber.StatusUnsupportedMediaType, "unsupported_asset_type", msg, map[string]any{"message": msg})
	}

	safeFileName := storedFileName(filePart.FileName(), partMime)
	assetsDir := s.projectAssetsDir(projectID)
	if err := os.MkdirAll(assetsDir, 0o750); err != nil {
		return err
	}

	tmp, err := os.CreateTemp(assetsDir, ".upload-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanupTmp := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
	}

	var written int64
	if n > 0 {
		nw, wErr := tmp.Write(sniffBuf)
		written += int64(nw)
		if wErr != nil {
			cleanupTmp()
			return wErr
		}
	}

	limit := assetLimit(partMime)
	remaining := limit - written + 1
	copied, copyErr := io.Copy(tmp, io.LimitReader(filePart, remaining))
	written += copied
	if copyErr != nil {
		cleanupTmp()
		return copyErr
	}
	if written > limit {
		cleanupTmp()
		return fiber.NewError(fiber.StatusRequestEntityTooLarge, fmt.Sprintf("asset file exceeds %d MiB limit", limit>>20))
	}
	if err := tmp.Chmod(0o640); err != nil {
		cleanupTmp()
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}

	storedName := uuid.NewString() + "-" + safeFileName
	dstPath := filepath.Join(assetsDir, storedName)
	if err := s.withProjectCommitLock(c.UserContext(), projectID, func() error {
		return os.Rename(tmpPath, dstPath)
	}); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}

	return c.Status(fiber.StatusCreated).JSON(fiber.Map{
		"storageKey": storedName,
		"fileName":   safeFileName,
		"mimeType":   partMime,
		"size":       written,
		"url":        "/api/v1/projects/" + projectID + "/assets/" + storedName,
	})
}

func (s *server) getProjectAsset(c *fiber.Ctx) error {
	if ok, err := s.requireProjects(c); !ok {
		return err
	}
	if s.opt.ProjectsDir == "" {
		return writeProblem(c, fiber.StatusNotFound, "not_found", "Asset not found.")
	}
	projectID := c.Params("project")
	if !domain.ValidProjectID(projectID) {
		return writeProblem(c, fiber.StatusBadRequest, "bad_request", "Invalid project identifier.")
	}
	if _, err := s.opt.Projects.ProjectByID(c.UserContext(), projectID); err != nil {
		return projectError(c, err)
	}
	key, ok := safeAssetStorageKey(c.Params("file"))
	if !ok {
		return writeProblem(c, fiber.StatusBadRequest, "bad_request", "Invalid asset filename.")
	}
	fullPath := filepath.Join(s.projectAssetsDir(projectID), key)
	info, err := os.Stat(fullPath)
	if err != nil || info.IsDir() {
		return writeProblem(c, fiber.StatusNotFound, "not_found", "Asset not found.")
	}
	c.Set("X-Content-Type-Options", "nosniff")
	c.Set("Cache-Control", "private, max-age=3600")
	c.Set("Content-Security-Policy", "sandbox")
	c.Set("Cross-Origin-Resource-Policy", "same-site")
	if err := c.SendFile(fullPath, false); err != nil {
		return err
	}
	c.Set("Content-Type", servedType(key))
	return nil
}

func (s *server) deleteProjectAsset(c *fiber.Ctx) error {
	if ok, err := s.requireProjects(c); !ok {
		return err
	}
	projectID := c.Params("project")
	if !domain.ValidProjectID(projectID) {
		return writeProblem(c, fiber.StatusBadRequest, "bad_request", "Invalid project identifier.")
	}
	if _, err := s.opt.Projects.ProjectByID(c.UserContext(), projectID); err != nil {
		return projectError(c, err)
	}
	key, ok := safeAssetStorageKey(c.Params("file"))
	if !ok {
		return writeProblem(c, fiber.StatusBadRequest, "bad_request", "Invalid asset filename.")
	}
	if assetsDir := s.projectAssetsDir(projectID); assetsDir != "" {
		if err := s.withProjectCommitLock(c.UserContext(), projectID, func() error {
			if err := os.Remove(filepath.Join(assetsDir, key)); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
			return nil
		}); err != nil {
			return err
		}
	}
	return c.SendStatus(fiber.StatusNoContent)
}
