package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
)

// Resumable, chunked asset upload. A video is up to 50 MiB, which a person on an ordinary connection cannot send inside
// one request's read timeout, so a file travels in small pieces, each its own short request:
//
//	POST   /projects/:project/assets/uploads      {fileName, mimeType, size} -> a session, and the size of a piece
//	HEAD   /projects/:project/assets/uploads/:id  -> Upload-Offset: how much the server has (how a client resumes)
//	PATCH  /projects/:project/assets/uploads/:id  Upload-Offset: n, one piece -> 204 and the new offset; the last piece
//	                                              completes the file and answers 201 with the same body as a single upload
//	DELETE /projects/:project/assets/uploads/:id  -> forget it
//
// It follows the shape of the tus protocol and the IETF resumable-upload draft (a session resource, an offset the client can
// ask for, pieces that must start where the server left off), kept to what this app needs. A piece sent at the wrong offset
// is refused with 409 and the offset the server has, so a retry after a lost answer never writes a piece twice.
const (
	uploadChunkBytes  = 2 << 20 // a piece: at 10 s per request this needs about 1.7 Mbit/s
	uploadSessionTTL  = 24 * time.Hour
	maxOpenUploads    = 4 // unfinished uploads of one project
	uploadMetaPrefix  = ".upload-"
	uploadOffsetMedia = "application/offset+octet-stream"
)

// uploadMeta is what a session remembers beside its partial file.
type uploadMeta struct {
	FileName  string    `json:"fileName"`
	MimeType  string    `json:"mimeType"` // as claimed; replaced by the checked type once the first piece is in
	Size      int64     `json:"size"`
	Checked   bool      `json:"checked"`
	CreatedAt time.Time `json:"createdAt"`
}

func (m uploadMeta) expired(now time.Time) bool { return now.Sub(m.CreatedAt) > uploadSessionTTL }

func uploadPaths(assetsDir, id string) (meta, part string) {
	return filepath.Join(assetsDir, uploadMetaPrefix+id+".json"), filepath.Join(assetsDir, uploadMetaPrefix+id+".part")
}

// sizeLimitFor is the largest file a client may announce for a type it claims, before the first piece shows what it is.
func sizeLimitFor(mimeType, fileName string) int64 {
	switch strings.ToLower(filepath.Ext(fileName)) {
	case ".mp4", ".webm", ".glb", ".gltf":
		return maxMediaUploadBytes
	}
	return assetLimit(mimeType)
}

func readUploadMeta(path string) (uploadMeta, error) {
	var m uploadMeta
	raw, err := os.ReadFile(path)
	if err != nil {
		return m, err
	}
	return m, json.Unmarshal(raw, &m)
}

func writeUploadMeta(path string, m uploadMeta) error {
	raw, err := json.Marshal(m)
	if err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0o640)
}

// uploadLock serializes the pieces of one session, so two retries cannot write at the same offset together.
func (s *server) uploadLock(id string) *sync.Mutex {
	lock, _ := s.uploadLocks.LoadOrStore(id, &sync.Mutex{})
	return lock.(*sync.Mutex)
}

// forgetUpload removes a session's files.
func (s *server) forgetUpload(assetsDir, id string) {
	metaPath, partPath := uploadPaths(assetsDir, id)
	_ = os.Remove(metaPath)
	_ = os.Remove(partPath)
	s.uploadLocks.Delete(id)
}

// purgeStaleUploads removes the unfinished uploads older than a day and returns how many are still open.
func (s *server) purgeStaleUploads(assetsDir string) int {
	entries, err := os.ReadDir(assetsDir)
	if err != nil {
		return 0
	}
	open := 0
	now := time.Now()
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, uploadMetaPrefix) || !strings.HasSuffix(name, ".json") {
			continue
		}
		id := strings.TrimSuffix(strings.TrimPrefix(name, uploadMetaPrefix), ".json")
		meta, err := readUploadMeta(filepath.Join(assetsDir, name))
		if err != nil || meta.expired(now) {
			s.forgetUpload(assetsDir, id)
			continue
		}
		open++
	}
	return open
}

// uploadProject finds the project an upload request is for: the signed-in checks every asset route makes.
func (s *server) uploadProject(c *fiber.Ctx) (assetsDir string, errResp error, ok bool) {
	if good, err := s.requireProjects(c); !good {
		return "", err, false
	}
	if s.opt.ProjectsDir == "" {
		return "", writeProblem(c, fiber.StatusServiceUnavailable, "storage_not_configured", "Asset storage is not configured on this server."), false
	}
	projectID := c.Params("project")
	if !domain.ValidProjectID(projectID) {
		return "", writeProblem(c, fiber.StatusBadRequest, "bad_request", "Invalid project identifier."), false
	}
	if _, err := s.opt.Projects.ProjectByID(c.UserContext(), projectID); err != nil {
		return "", projectError(c, err), false
	}
	return s.projectAssetsDir(projectID), nil, true
}

// uploadSession finds the session of a request, or answers 404.
func (s *server) uploadSession(c *fiber.Ctx, assetsDir string) (id string, meta uploadMeta, errResp error, ok bool) {
	id = c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return "", meta, writeProblem(c, fiber.StatusNotFound, "not_found", "Upload not found."), false
	}
	metaPath, _ := uploadPaths(assetsDir, id)
	meta, err := readUploadMeta(metaPath)
	if err != nil {
		return "", meta, writeProblem(c, fiber.StatusNotFound, "not_found", "Upload not found or expired. Start it again."), false
	}
	if meta.expired(time.Now()) {
		s.forgetUpload(assetsDir, id)
		return "", meta, writeProblem(c, fiber.StatusNotFound, "not_found", "Upload not found or expired. Start it again."), false
	}
	return id, meta, nil, true
}

func partSize(partPath string) int64 {
	info, err := os.Stat(partPath)
	if err != nil {
		return 0
	}
	return info.Size()
}

// createAssetUpload starts an upload: it checks what is announced and answers with the session and the size of a piece.
func (s *server) createAssetUpload(c *fiber.Ctx) error {
	assetsDir, errResp, ok := s.uploadProject(c)
	if !ok {
		return errResp
	}
	var in struct {
		FileName string `json:"fileName"`
		MimeType string `json:"mimeType"`
		Size     int64  `json:"size"`
	}
	if err := json.Unmarshal(c.Body(), &in); err != nil || strings.TrimSpace(in.FileName) == "" || in.Size <= 0 {
		return writeProblem(c, fiber.StatusBadRequest, "bad_request", "fileName and a size above zero are required.")
	}
	claimed := strings.ToLower(strings.TrimSpace(strings.Split(in.MimeType, ";")[0]))
	if !allowedAssetMime(claimed) {
		msg := "Unsupported asset file type."
		return writeProblemWithExtensions(c, fiber.StatusUnsupportedMediaType, "unsupported_asset_type", msg, map[string]any{"message": msg})
	}
	if limit := sizeLimitFor(claimed, in.FileName); in.Size > limit {
		msg := fmt.Sprintf("asset file exceeds %d MiB limit", limit>>20)
		return writeProblemWithExtensions(c, fiber.StatusRequestEntityTooLarge, "payload_too_large", msg, map[string]any{"message": msg})
	}
	if err := os.MkdirAll(assetsDir, 0o750); err != nil {
		return err
	}
	if s.purgeStaleUploads(assetsDir) >= maxOpenUploads {
		return writeProblem(c, fiber.StatusTooManyRequests, "too_many_uploads", "Too many uploads are open. Finish or cancel one first.")
	}
	id := uuid.NewString()
	metaPath, partPath := uploadPaths(assetsDir, id)
	meta := uploadMeta{FileName: in.FileName, MimeType: claimed, Size: in.Size, CreatedAt: time.Now().UTC()}
	if err := writeUploadMeta(metaPath, meta); err != nil {
		return err
	}
	if err := os.WriteFile(partPath, nil, 0o640); err != nil {
		_ = os.Remove(metaPath)
		return err
	}
	c.Set("Location", "/api/v1/projects/"+c.Params("project")+"/assets/uploads/"+id)
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{
		"id":        id,
		"offset":    0,
		"size":      in.Size,
		"chunkSize": uploadChunkBytes,
		"expiresAt": meta.CreatedAt.Add(uploadSessionTTL).Format(time.RFC3339),
	})
}

// headAssetUpload tells a client where to continue.
func (s *server) headAssetUpload(c *fiber.Ctx) error {
	assetsDir, errResp, ok := s.uploadProject(c)
	if !ok {
		return errResp
	}
	id, meta, errResp, ok := s.uploadSession(c, assetsDir)
	if !ok {
		return errResp
	}
	_, partPath := uploadPaths(assetsDir, id)
	c.Set("Upload-Offset", strconv.FormatInt(partSize(partPath), 10))
	c.Set("Upload-Length", strconv.FormatInt(meta.Size, 10))
	c.Set("Cache-Control", "no-store")
	return c.SendStatus(fiber.StatusNoContent)
}

// deleteAssetUpload forgets an upload.
func (s *server) deleteAssetUpload(c *fiber.Ctx) error {
	assetsDir, errResp, ok := s.uploadProject(c)
	if !ok {
		return errResp
	}
	id := c.Params("id")
	if _, err := uuid.Parse(id); err == nil {
		lock := s.uploadLock(id)
		lock.Lock()
		s.forgetUpload(assetsDir, id)
		lock.Unlock()
	}
	return c.SendStatus(fiber.StatusNoContent)
}

// patchAssetUpload takes one piece. It must start where the server left off; the piece that completes the file stores it.
func (s *server) patchAssetUpload(c *fiber.Ctx) error {
	assetsDir, errResp, ok := s.uploadProject(c)
	if !ok {
		return errResp
	}
	id, meta, errResp, ok := s.uploadSession(c, assetsDir)
	if !ok {
		return errResp
	}
	// The piece is read first, whatever is wrong with the request: a server that answers and hangs up while the client is
	// still sending makes the client see a reset instead of the answer. At most one piece (and a byte) is read.
	stream := c.Context().RequestBodyStream()
	var reader io.Reader
	if stream != nil {
		reader = stream
	} else {
		reader = strings.NewReader(string(c.Body()))
	}
	piece, err := io.ReadAll(io.LimitReader(reader, uploadChunkBytes+1))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "failed to read the piece")
	}
	if !strings.EqualFold(strings.TrimSpace(strings.Split(c.Get("Content-Type"), ";")[0]), uploadOffsetMedia) {
		return writeProblem(c, fiber.StatusUnsupportedMediaType, "unsupported_media_type", "A piece is sent as "+uploadOffsetMedia+".")
	}
	offset, err := strconv.ParseInt(strings.TrimSpace(c.Get("Upload-Offset")), 10, 64)
	if err != nil || offset < 0 {
		return writeProblem(c, fiber.StatusBadRequest, "bad_request", "Upload-Offset is required.")
	}

	lock := s.uploadLock(id)
	lock.Lock()
	defer lock.Unlock()

	metaPath, partPath := uploadPaths(assetsDir, id)
	have := partSize(partPath)
	if offset != have {
		c.Set("Upload-Offset", strconv.FormatInt(have, 10))
		return writeProblem(c, fiber.StatusConflict, "offset_mismatch", fmt.Sprintf("The server has %d bytes of this upload; continue from there.", have))
	}

	if len(piece) == 0 {
		return writeProblem(c, fiber.StatusBadRequest, "bad_request", "A piece cannot be empty.")
	}
	if len(piece) > uploadChunkBytes {
		return writeProblem(c, fiber.StatusRequestEntityTooLarge, "payload_too_large", fmt.Sprintf("A piece is at most %d bytes.", uploadChunkBytes))
	}
	if offset+int64(len(piece)) > meta.Size {
		return writeProblem(c, fiber.StatusBadRequest, "bad_request", "The piece goes past the size announced for this upload.")
	}

	// The first piece shows what the file really is: check it exactly as a single upload is checked.
	if !meta.Checked {
		head := piece
		if len(head) > 512 {
			head = head[:512]
		}
		checked, good := classifyAsset(meta.MimeType, meta.FileName, head)
		if !good {
			s.forgetUpload(assetsDir, id)
			msg := "Unsupported asset file type."
			return writeProblemWithExtensions(c, fiber.StatusUnsupportedMediaType, "unsupported_asset_type", msg, map[string]any{"message": msg})
		}
		if limit := assetLimit(checked); meta.Size > limit {
			s.forgetUpload(assetsDir, id)
			msg := fmt.Sprintf("asset file exceeds %d MiB limit", limit>>20)
			return writeProblemWithExtensions(c, fiber.StatusRequestEntityTooLarge, "payload_too_large", msg, map[string]any{"message": msg})
		}
		meta.MimeType, meta.Checked = checked, true
		if err := writeUploadMeta(metaPath, meta); err != nil {
			return err
		}
	}

	f, err := os.OpenFile(partPath, os.O_WRONLY|os.O_APPEND, 0o640)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return writeProblem(c, fiber.StatusNotFound, "not_found", "Upload not found or expired. Start it again.")
		}
		return err
	}
	if _, err := f.Write(piece); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	next := offset + int64(len(piece))
	c.Set("Upload-Offset", strconv.FormatInt(next, 10))
	if next < meta.Size {
		return c.SendStatus(fiber.StatusNoContent)
	}

	// The last piece: the file is whole. Store it where a single upload would have.
	safeFileName := storedFileName(meta.FileName, meta.MimeType)
	storedName := uuid.NewString() + "-" + safeFileName
	projectID := c.Params("project")
	if err := s.withProjectCommitLock(c.UserContext(), projectID, func() error {
		return os.Rename(partPath, filepath.Join(assetsDir, storedName))
	}); err != nil {
		return err
	}
	_ = os.Remove(metaPath)
	s.uploadLocks.Delete(id)
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{
		"storageKey": storedName,
		"fileName":   safeFileName,
		"mimeType":   meta.MimeType,
		"size":       meta.Size,
		"url":        "/api/v1/projects/" + c.Params("project") + "/assets/" + storedName,
	})
}
