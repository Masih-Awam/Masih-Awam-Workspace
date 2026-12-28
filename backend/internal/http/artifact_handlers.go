package httpapi

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/gofiber/fiber/v2"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/execbroker"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/syncstate"
)

type limitedFileReader struct {
	file      *os.File
	rem       int64
	closeOnce sync.Once
	closeErr  error
}

func (r *limitedFileReader) Read(p []byte) (int, error) {
	if r.rem <= 0 {
		_ = r.Close()
		return 0, io.EOF
	}
	if int64(len(p)) > r.rem {
		p = p[:r.rem]
	}
	n, err := r.file.Read(p)
	r.rem -= int64(n)
	if err != nil {
		_ = r.Close()
	}
	return n, err
}

func (r *limitedFileReader) Close() error {
	r.closeOnce.Do(func() {
		r.closeErr = r.file.Close()
	})
	return r.closeErr
}

func sanitizeContentDispositionFilename(name string) string {
	base := filepath.Base(strings.TrimSpace(name))
	if base == "" || base == "." || base == ".." {
		return "artifact"
	}
	var b strings.Builder
	for i := 0; i < len(base); i++ {
		c := base[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '.' || c == '-' || c == '_' {
			b.WriteByte(c)
		} else {
			b.WriteByte('_')
		}
	}
	out := b.String()
	if out == "" {
		return "artifact"
	}
	return out
}

func (s *server) listIDEArtifacts(c *fiber.Ctx) error {
	p, _, ok, err := s.loadAuthorizedHighCodeProject(c)
	if !ok {
		return err
	}
	if s.artifacts == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "artifacts_unavailable", "Artifact registry is not configured.")
	}
	items, latestRev, err := s.artifacts.List(c.UserContext(), p.ID)
	if err != nil {
		return previewBrokerError(c, err)
	}
	var targets []execbroker.DeclaredArtifactTarget
	timelinePath := ""
	if desc, dErr := execbroker.DescribeWorkload(c.UserContext(), s.sourceFiles, p.ID); dErr == nil {
		if desc.Artifacts != nil {
			targets = desc.Artifacts.Targets
		}
		timelinePath = desc.TimelinePath
	}
	if targets == nil {
		targets = []execbroker.DeclaredArtifactTarget{}
	}
	var recentJobs []execbroker.JobRecord
	if s.execBroker != nil {
		for _, j := range s.execBroker.ListJobs(p.ID, 20) {
			if strings.HasPrefix(j.TaskID, "make:") || len(j.ArtifactIDs) > 0 {
				recentJobs = append(recentJobs, j)
			}
		}
	}
	if recentJobs == nil {
		recentJobs = []execbroker.JobRecord{}
	}
	return c.JSON(fiber.Map{
		"projectId":      p.ID,
		"latestRevision": latestRev,
		"timelinePath":   timelinePath,
		"artifacts":      items,
		"targets":        targets,
		"policy":         s.artifacts.Policy(),
		"recentJobs":     recentJobs,
	})
}

func (s *server) getIDEArtifact(c *fiber.Ctx) error {
	p, _, ok, err := s.loadAuthorizedHighCodeProject(c)
	if !ok {
		return err
	}
	if s.artifacts == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "artifacts_unavailable", "Artifact registry is not configured.")
	}
	rec, err := s.artifacts.Get(c.UserContext(), p.ID, c.Params("artifactId"))
	if err != nil {
		return previewBrokerError(c, err)
	}
	return c.JSON(rec)
}

func (s *server) getIDEArtifactContent(c *fiber.Ctx) error {
	p, _, ok, err := s.loadAuthorizedHighCodeProject(c)
	if !ok {
		return err
	}
	if s.artifacts == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "artifacts_unavailable", "Artifact registry is not configured.")
	}
	f, rec, err := s.artifacts.OpenContent(c.UserContext(), p.ID, c.Params("artifactId"))
	if err != nil {
		return previewBrokerError(c, err)
	}

	etag := `"` + rec.SHA256 + `"`
	c.Set("ETag", etag)
	c.Set("Accept-Ranges", "bytes")
	c.Set("X-Content-Type-Options", "nosniff")
	c.Set("Cross-Origin-Resource-Policy", "same-origin")
	c.Set("Referrer-Policy", "no-referrer")
	c.Set("Cache-Control", "private, no-cache")

	if inm := strings.TrimSpace(c.Get("If-None-Match")); inm != "" && inm == etag {
		_ = f.Close()
		return c.SendStatus(fiber.StatusNotModified)
	}

	safeName := sanitizeContentDispositionFilename(rec.Filename)
	forceDownload := c.Query("download") == "1" || rec.ViewerKind == "download" || rec.MediaType == "application/pdf"
	c.Set("Content-Type", rec.MediaType)

	switch {
	case forceDownload:
		c.Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, safeName))
		c.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	case rec.MediaType == "image/svg+xml":
		c.Set("Content-Disposition", fmt.Sprintf(`inline; filename="%s"`, safeName))
		c.Set("Content-Security-Policy", "default-src 'none'; script-src 'none'; object-src 'none'; style-src 'unsafe-inline'; sandbox; frame-ancestors 'none'")
	default:
		c.Set("Content-Disposition", fmt.Sprintf(`inline; filename="%s"`, safeName))
		c.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	}

	size := rec.SizeBytes
	if info, sErr := f.Stat(); sErr == nil && info.Size() >= 0 {
		size = info.Size()
	}

	rangeHdr := strings.TrimSpace(c.Get("Range"))
	if rangeHdr != "" {
		if ifRange := strings.TrimSpace(c.Get("If-Range")); ifRange != "" {
			// RFC 9110 §13.1.5: If-Range with an entity-tag requires a strong validator;
			// weak ETags or mismatched validators fall back to full 200 OK.
			if strings.HasPrefix(ifRange, "W/") || ifRange != etag {
				rangeHdr = ""
			}
		}
	}
	if rangeHdr != "" {
		rng, rErr := c.Range(int(size))
		if rErr != nil || rng.Type != "bytes" || len(rng.Ranges) != 1 {
			_ = f.Close()
			c.Set("Content-Range", fmt.Sprintf("bytes */%d", size))
			return c.SendStatus(fiber.StatusRequestedRangeNotSatisfiable)
		}
		start := int64(rng.Ranges[0].Start)
		end := int64(rng.Ranges[0].End)
		if start < 0 || end < start || end >= size {
			_ = f.Close()
			c.Set("Content-Range", fmt.Sprintf("bytes */%d", size))
			return c.SendStatus(fiber.StatusRequestedRangeNotSatisfiable)
		}
		length := end - start + 1
		c.Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, size))
		c.Set("Content-Length", fmt.Sprintf("%d", length))
		c.Status(fiber.StatusPartialContent)
		if c.Method() == http.MethodHead {
			_ = f.Close()
			return nil
		}
		if _, sErr := f.Seek(start, io.SeekStart); sErr != nil {
			_ = f.Close()
			return writeProblem(c, fiber.StatusInternalServerError, "artifact_read_error", "Failed to seek artifact stream.")
		}
		return c.SendStream(&limitedFileReader{file: f, rem: length}, int(length))
	}

	c.Set("Content-Length", fmt.Sprintf("%d", size))
	if c.Method() == http.MethodHead {
		_ = f.Close()
		return c.SendStatus(fiber.StatusOK)
	}
	return c.SendStream(&limitedFileReader{file: f, rem: size}, int(size))
}

func (s *server) getIDEArtifactPreview(c *fiber.Ctx) error {
	p, _, ok, err := s.loadAuthorizedHighCodeProject(c)
	if !ok {
		return err
	}
	if s.artifacts == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "artifacts_unavailable", "Artifact registry is not configured.")
	}
	preview, err := s.artifacts.BuildDocumentPreview(c.UserContext(), p.ID, c.Params("artifactId"))
	if err != nil {
		return previewBrokerError(c, err)
	}
	return c.JSON(preview)
}

func (s *server) getIDEArtifactPreviewPage(c *fiber.Ctx) error {
	p, _, ok, err := s.loadAuthorizedHighCodeProject(c)
	if !ok {
		return err
	}
	if s.artifacts == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "artifacts_unavailable", "Artifact registry is not configured.")
	}
	pageNum, convErr := strconv.Atoi(c.Params("page"))
	if convErr != nil || pageNum < 1 {
		return writeProblem(c, fiber.StatusBadRequest, "bad_request", "Invalid preview page number.")
	}
	f, err := s.artifacts.OpenPreviewPage(c.UserContext(), p.ID, c.Params("artifactId"), pageNum)
	if err != nil {
		return previewBrokerError(c, err)
	}
	info, sErr := f.Stat()
	if sErr != nil {
		_ = f.Close()
		return writeProblem(c, fiber.StatusInternalServerError, "artifact_read_error", "Failed to inspect preview page.")
	}
	c.Set("Content-Type", "image/png")
	c.Set("X-Content-Type-Options", "nosniff")
	c.Set("Cache-Control", "private, max-age=300")
	c.Set("Content-Length", fmt.Sprintf("%d", info.Size()))
	return c.SendStream(&limitedFileReader{file: f, rem: info.Size()}, int(info.Size()))
}

func (s *server) deleteIDEArtifact(c *fiber.Ctx) error {
	p, user, ok, err := s.loadAuthorizedHighCodeProject(c)
	if !ok {
		return err
	}
	if s.artifacts == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "artifacts_unavailable", "Artifact registry is not configured.")
	}
	_, _, isAgent := s.resolveGovernanceCaller(c, user)
	curRev := ""
	if isAgent {
		if s.sourceFiles == nil {
			return writeProblem(c, fiber.StatusServiceUnavailable, "source_not_configured", "Canonical source storage is not configured.")
		}
		tree, tErr := s.sourceFiles.Tree(c.UserContext(), p.ID)
		if tErr != nil {
			return sourceFilesError(c, tErr)
		}
		curRev = strconv.FormatInt(tree.Revision, 10)
	}
	if admitted, aErr := s.admitAgentRESTMutation(c, user, p.ID, "", p.AuthoringMode, curRev); !admitted {
		return aErr
	}
	artifactID := c.Params("artifactId")
	if err := s.artifacts.Delete(c.UserContext(), p.ID, artifactID); err != nil {
		return previewBrokerError(c, err)
	}
	if s.events != nil {
		s.events.Publish(studio.ProjectEvent{
			Type:        "resource.updated",
			ProjectID:   p.ID,
			Resource:    syncstate.ResourceArtifacts,
			Fingerprint: syncstate.Fingerprint(s.opt.ProjectsDir, p.ID, syncstate.ResourceArtifacts),
			Source:      "http",
		})
	}
	return c.JSON(fiber.Map{"projectId": p.ID, "artifactId": artifactID, "deleted": true})
}
