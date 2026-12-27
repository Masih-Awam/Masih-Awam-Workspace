package httpapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/execbroker"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
)

func (s *server) getIDETimeline(c *fiber.Ctx) error {
	p, _, ok, err := s.loadAuthorizedHighCodeProject(c)
	if !ok {
		return err
	}
	if s.sourceFiles == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "source_not_configured", "Canonical source storage is not configured.")
	}
	tree, err := s.sourceFiles.Tree(c.UserContext(), p.ID)
	if err != nil {
		return sourceFilesError(c, err)
	}
	tlPath := "media.timeline.json"
	if desc, dErr := execbroker.DescribeWorkload(c.UserContext(), s.sourceFiles, p.ID); dErr == nil && desc.TimelinePath != "" {
		tlPath = desc.TimelinePath
	}

	var timeline *execbroker.MediaTimeline
	if fc, rErr := s.sourceFiles.ReadFile(c.UserContext(), p.ID, tlPath, 0); rErr == nil {
		var parsed execbroker.MediaTimeline
		if json.Unmarshal([]byte(fc.Content), &parsed) == nil {
			timeline = &parsed
		}
	}
	var inputs []execbroker.MediaInputAsset
	if s.mediaInputs != nil {
		if items, lErr := s.mediaInputs.List(p.ID); lErr == nil {
			inputs = items
		}
	}
	if inputs == nil {
		inputs = []execbroker.MediaInputAsset{}
	}
	return c.JSON(fiber.Map{
		"projectId":    p.ID,
		"revision":     tree.Revision,
		"treeDigest":   tree.TreeDigest,
		"timelinePath": tlPath,
		"timeline":     timeline,
		"inputs":       inputs,
		"capabilities": execbroker.DiscoverMediaInputCapabilities(),
	})
}

func (s *server) putIDETimeline(c *fiber.Ctx) error {
	p, user, ok, err := s.loadAuthorizedHighCodeProject(c)
	if !ok {
		return err
	}
	if s.sourceFiles == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "source_not_configured", "Canonical source storage is not configured.")
	}
	var body struct {
		ExpectedRevision int64                    `json:"expectedRevision"`
		Message          string                   `json:"message,omitempty"`
		Timeline         execbroker.MediaTimeline `json:"timeline"`
	}
	if err := json.Unmarshal(c.Body(), &body); err != nil {
		return writeProblem(c, fiber.StatusBadRequest, "bad_request", "Invalid timeline payload.")
	}
	if err := execbroker.ValidateMediaTimeline(body.Timeline); err != nil {
		return previewBrokerError(c, err)
	}
	curRev := strconv.FormatInt(body.ExpectedRevision, 10)
	if tree, tErr := s.sourceFiles.Tree(c.UserContext(), p.ID); tErr == nil {
		curRev = strconv.FormatInt(tree.Revision, 10)
	}
	if admitted, aErr := s.admitAgentRESTMutation(c, user, p.ID, "", p.AuthoringMode, curRev); !admitted {
		return aErr
	}
	if body.Timeline.SchemaVersion == 0 {
		body.Timeline.SchemaVersion = 1
	}
	raw, err := json.MarshalIndent(body.Timeline, "", "  ")
	if err != nil {
		return err
	}
	msg := strings.TrimSpace(body.Message)
	if msg == "" {
		msg = "Update media.timeline.json"
	}
	meta, err := s.sourceFiles.ApplyChangeset(c.UserContext(), p.ID, sourcefiles.ChangesetRequest{
		ExpectedRevision: body.ExpectedRevision,
		Message:          msg,
		Author:           user.Email,
		Source:           "http",
		Ops:              []sourcefiles.ChangeOp{{Op: "upsert", Path: "media.timeline.json", Content: string(raw) + "\n"}},
	})
	if err != nil {
		return sourceFilesError(c, err)
	}
	s.rebindAgentRESTRevision(c, user, p.ID, curRev, strconv.FormatInt(meta.Revision, 10))
	return c.JSON(fiber.Map{
		"projectId": p.ID,
		"revision":  meta.Revision,
		"timeline":  body.Timeline,
	})
}

func (s *server) retimeIDETimeline(c *fiber.Ctx) error {
	p, user, ok, err := s.loadAuthorizedHighCodeProject(c)
	if !ok {
		return err
	}
	if s.sourceFiles == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "source_not_configured", "Canonical source storage is not configured.")
	}
	var body struct {
		ExpectedRevision int64                     `json:"expectedRevision,omitempty"`
		Apply            bool                      `json:"apply,omitempty"`
		Timeline         *execbroker.MediaTimeline `json:"timeline,omitempty"`
	}
	if len(c.Body()) > 0 {
		if err := json.Unmarshal(c.Body(), &body); err != nil {
			return writeProblem(c, fiber.StatusBadRequest, "bad_request", "Invalid retime payload.")
		}
	}
	tree, err := s.sourceFiles.Tree(c.UserContext(), p.ID)
	if err != nil {
		return sourceFilesError(c, err)
	}
	var tl execbroker.MediaTimeline
	if body.Timeline != nil {
		tl = *body.Timeline
	} else {
		fc, rErr := s.sourceFiles.ReadFile(c.UserContext(), p.ID, "media.timeline.json", 0)
		if rErr != nil {
			return sourceFilesError(c, rErr)
		}
		if err := json.Unmarshal([]byte(fc.Content), &tl); err != nil {
			return previewBrokerError(c, execbroker.ErrInvalidTimeline)
		}
	}
	if err := execbroker.ValidateMediaTimeline(tl); err != nil {
		return previewBrokerError(c, err)
	}
	retimed, conflicts := execbroker.RetimeScenesFromCues(tl)
	if body.Apply {
		curRev := strconv.FormatInt(tree.Revision, 10)
		if admitted, aErr := s.admitAgentRESTMutation(c, user, p.ID, "", p.AuthoringMode, curRev); !admitted {
			return aErr
		}
		expRev := body.ExpectedRevision
		if expRev == 0 {
			expRev = tree.Revision
		}
		raw, _ := json.MarshalIndent(retimed, "", "  ")
		meta, cErr := s.sourceFiles.ApplyChangeset(c.UserContext(), p.ID, sourcefiles.ChangesetRequest{
			ExpectedRevision: expRev,
			Message:          "Apply audio-driven timeline retiming",
			Author:           user.Email,
			Source:           "http",
			Ops:              []sourcefiles.ChangeOp{{Op: "upsert", Path: "media.timeline.json", Content: string(raw) + "\n"}},
		})
		if cErr != nil {
			return sourceFilesError(c, cErr)
		}
		s.rebindAgentRESTRevision(c, user, p.ID, curRev, strconv.FormatInt(meta.Revision, 10))
		return c.JSON(fiber.Map{
			"projectId": p.ID,
			"revision":  meta.Revision,
			"applied":   true,
			"timeline":  retimed,
			"conflicts": conflicts,
		})
	}
	return c.JSON(fiber.Map{
		"projectId": p.ID,
		"revision":  tree.Revision,
		"applied":   false,
		"timeline":  retimed,
		"conflicts": conflicts,
	})
}

func (s *server) alignIDETimeline(c *fiber.Ctx) error {
	_, _, ok, err := s.loadAuthorizedHighCodeProject(c)
	if !ok {
		return err
	}
	caps := execbroker.DiscoverMediaInputCapabilities()
	if !caps.ForcedAlign.Supported {
		return writeProblem(c, fiber.StatusServiceUnavailable, "alignment_unavailable", caps.ForcedAlign.Reason)
	}
	return writeProblem(c, fiber.StatusServiceUnavailable, "alignment_unavailable", "Automatic alignment execution is not enabled; use manual cue timing.")
}

func (s *server) ttsIDETimeline(c *fiber.Ctx) error {
	_, _, ok, err := s.loadAuthorizedHighCodeProject(c)
	if !ok {
		return err
	}
	caps := execbroker.DiscoverMediaInputCapabilities()
	if !caps.TTS.Supported {
		return writeProblem(c, fiber.StatusServiceUnavailable, "tts_unavailable", caps.TTS.Reason)
	}
	return writeProblem(c, fiber.StatusServiceUnavailable, "tts_unavailable", "TTS synthesis execution is not enabled; record or import audio instead.")
}

func (s *server) uploadIDEMediaInput(c *fiber.Ctx) error {
	p, user, ok, err := s.loadAuthorizedHighCodeProject(c)
	if !ok {
		return err
	}
	if s.mediaInputs == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "media_inputs_unavailable", "Media input store is not configured.")
	}
	curRev := ""
	if s.sourceFiles != nil {
		if tree, tErr := s.sourceFiles.Tree(c.UserContext(), p.ID); tErr == nil {
			curRev = strconv.FormatInt(tree.Revision, 10)
		}
	}
	if admitted, aErr := s.admitAgentRESTMutation(c, user, p.ID, "", p.AuthoringMode, curRev); !admitted {
		return aErr
	}
	fh, err := c.FormFile("file")
	if err != nil || fh == nil {
		return writeProblem(c, fiber.StatusBadRequest, "missing_audio_file", "Multipart form field 'file' is required.")
	}
	f, err := fh.Open()
	if err != nil {
		return writeProblem(c, fiber.StatusBadRequest, "unreadable_audio_file", "Failed to open uploaded audio.")
	}
	defer func() { _ = f.Close() }()
	asset, err := s.mediaInputs.SaveAudio(c.UserContext(), p.ID, user.ID, fh.Filename, f)
	if err != nil {
		return previewBrokerError(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(asset)
}

func (s *server) getIDEMediaInputContent(c *fiber.Ctx) error {
	p, _, ok, err := s.loadAuthorizedHighCodeProject(c)
	if !ok {
		return err
	}
	if s.mediaInputs == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "media_inputs_unavailable", "Media input store is not configured.")
	}
	f, asset, err := s.mediaInputs.OpenContent(p.ID, c.Params("inputId"))
	if err != nil {
		return previewBrokerError(c, err)
	}
	etag := `"` + asset.SHA256 + `"`
	c.Set("ETag", etag)
	c.Set("Accept-Ranges", "bytes")
	c.Set("X-Content-Type-Options", "nosniff")
	c.Set("Cross-Origin-Resource-Policy", "same-origin")
	c.Set("Referrer-Policy", "no-referrer")
	c.Set("Cache-Control", "private, no-cache")
	c.Set("Content-Type", asset.MediaType)
	c.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	c.Set("Content-Disposition", fmt.Sprintf(`inline; filename="%s"`, sanitizeContentDispositionFilename(asset.Filename)))

	if inm := strings.TrimSpace(c.Get("If-None-Match")); inm != "" && inm == etag {
		_ = f.Close()
		return c.SendStatus(fiber.StatusNotModified)
	}
	size := asset.SizeBytes
	rangeHdr := strings.TrimSpace(c.Get("Range"))
	if rangeHdr != "" {
		if ifRange := strings.TrimSpace(c.Get("If-Range")); ifRange != "" && (strings.HasPrefix(ifRange, "W/") || ifRange != etag) {
			rangeHdr = ""
		}
	}
	if rangeHdr != "" {
		rng, rErr := c.Range(int(size))
		if rErr != nil || rng.Type != "bytes" || len(rng.Ranges) != 1 || rng.Ranges[0].Start < 0 || rng.Ranges[0].End < rng.Ranges[0].Start || int64(rng.Ranges[0].End) >= size {
			_ = f.Close()
			c.Set("Content-Range", fmt.Sprintf("bytes */%d", size))
			return c.SendStatus(fiber.StatusRequestedRangeNotSatisfiable)
		}
		start, end := int64(rng.Ranges[0].Start), int64(rng.Ranges[0].End)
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
			return writeProblem(c, fiber.StatusInternalServerError, "media_input_read_error", "Failed to seek audio stream.")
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

func (s *server) deleteIDEMediaInput(c *fiber.Ctx) error {
	p, user, ok, err := s.loadAuthorizedHighCodeProject(c)
	if !ok {
		return err
	}
	if s.mediaInputs == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "media_inputs_unavailable", "Media input store is not configured.")
	}
	curRev := ""
	if s.sourceFiles != nil {
		if tree, tErr := s.sourceFiles.Tree(c.UserContext(), p.ID); tErr == nil {
			curRev = strconv.FormatInt(tree.Revision, 10)
		}
	}
	if admitted, aErr := s.admitAgentRESTMutation(c, user, p.ID, "", p.AuthoringMode, curRev); !admitted {
		return aErr
	}
	inputID := c.Params("inputId")
	if err := s.mediaInputs.Delete(p.ID, inputID); err != nil {
		return previewBrokerError(c, err)
	}
	return c.JSON(fiber.Map{"projectId": p.ID, "inputId": inputID, "deleted": true})
}

var _ = bytes.NewReader
