package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/execbroker"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
)

func verifyPublishError(c *fiber.Ctx, err error) error {
	switch {
	case errors.Is(err, execbroker.ErrReceiptNotFound):
		return writeProblem(c, fiber.StatusNotFound, "verification_receipt_not_found", err.Error())
	case errors.Is(err, execbroker.ErrReceiptUntrusted):
		return writeProblem(c, fiber.StatusUnprocessableEntity, "verification_untrusted", err.Error())
	case errors.Is(err, execbroker.ErrReceiptStale):
		return writeProblem(c, fiber.StatusConflict, "verification_stale", err.Error())
	case errors.Is(err, sourcefiles.ErrNotFound):
		return writeProblem(c, fiber.StatusNotFound, "revision_not_found", err.Error())
	default:
		return execBrokerError(c, err)
	}
}

func (s *server) verifyIDESource(c *fiber.Ctx) error {
	p, user, ok, err := s.loadAuthorizedHighCodeProject(c)
	if !ok {
		return err
	}
	if s.verifySvc == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "verify_service_unavailable", "Verification service is not configured.")
	}
	var body struct {
		ExpectedRevision int64  `json:"expectedRevision,omitempty"`
		ExpectedDigest   string `json:"expectedDigest,omitempty"`
		Component        string `json:"component,omitempty"`
	}
	if len(c.Body()) > 0 {
		_ = json.Unmarshal(c.Body(), &body)
	}
	curRev := strconv.FormatInt(body.ExpectedRevision, 10)
	if body.ExpectedRevision == 0 && s.sourceFiles != nil {
		if tree, tErr := s.sourceFiles.Tree(c.UserContext(), p.ID); tErr == nil {
			curRev = strconv.FormatInt(tree.Revision, 10)
		}
	}
	if admitted, aErr := s.admitAgentRESTMutation(c, user, p.ID, "", p.AuthoringMode, curRev); !admitted {
		return aErr
	}
	receipt, err := s.verifySvc.Verify(c.UserContext(), execbroker.VerifyRequest{
		ProjectID:        p.ID,
		ActorID:          user.ID,
		CredentialID:     "session:" + user.ID,
		IsOwner:          true,
		ExpectedRevision: body.ExpectedRevision,
		ExpectedDigest:   body.ExpectedDigest,
		Component:        strings.TrimSpace(body.Component),
	})
	if err != nil {
		return verifyPublishError(c, err)
	}
	return c.JSON(receipt)
}

func (s *server) listIDEVerifyReceipts(c *fiber.Ctx) error {
	p, _, ok, err := s.loadAuthorizedHighCodeProject(c)
	if !ok {
		return err
	}
	if s.verifySvc == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "verify_service_unavailable", "Verification service is not configured.")
	}
	receipts, err := s.verifySvc.ListReceipts(p.ID)
	if err != nil {
		return verifyPublishError(c, err)
	}
	return c.JSON(fiber.Map{"projectId": p.ID, "receipts": receipts})
}

func (s *server) publishIDESource(c *fiber.Ctx) error {
	p, user, ok, err := s.loadAuthorizedHighCodeProject(c)
	if !ok {
		return err
	}
	if s.verifySvc == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "verify_service_unavailable", "Verification service is not configured.")
	}
	var body struct {
		ReceiptID string `json:"receiptId"`
	}
	if err := json.Unmarshal(c.Body(), &body); err != nil || strings.TrimSpace(body.ReceiptID) == "" {
		return writeProblem(c, fiber.StatusBadRequest, "missing_receipt_id", "receiptId is required.")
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
	art, err := s.verifySvc.Publish(c.UserContext(), p.ID, user.ID, body.ReceiptID)
	if err != nil {
		return verifyPublishError(c, err)
	}
	return c.JSON(art)
}

func (s *server) getIDECurrentPublished(c *fiber.Ctx) error {
	p, _, ok, err := s.loadAuthorizedHighCodeProject(c)
	if !ok {
		return err
	}
	if s.verifySvc == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "verify_service_unavailable", "Verification service is not configured.")
	}
	art, err := s.verifySvc.CurrentPublished(p.ID)
	if err != nil {
		return verifyPublishError(c, err)
	}
	if art == nil {
		return c.JSON(fiber.Map{"projectId": p.ID, "published": nil})
	}
	return c.JSON(fiber.Map{"projectId": p.ID, "published": art})
}

func (s *server) exportIDESourceZip(c *fiber.Ctx) error {
	p, _, ok, err := s.loadAuthorizedHighCodeProject(c)
	if !ok {
		return err
	}
	var rev int64
	if raw := strings.TrimSpace(c.Query("revision")); raw != "" {
		parsed, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || parsed <= 0 {
			return writeProblem(c, fiber.StatusBadRequest, "invalid_revision", "revision must be a positive integer.")
		}
		rev = parsed
	}
	archive, digest, usedRev, sourceDigest, fileCount, err := execbroker.ExportSourceZip(c.UserContext(), s.sourceFiles, p.ID, rev)
	if err != nil {
		return verifyPublishError(c, err)
	}
	c.Set("Content-Type", "application/zip")
	c.Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s-r%d-source.zip"`, p.ID, usedRev))
	c.Set("X-Export-SHA256", digest)
	c.Set("X-Source-Revision", strconv.FormatInt(usedRev, 10))
	c.Set("X-Source-Digest", sourceDigest)
	c.Set("X-Export-File-Count", strconv.Itoa(fileCount))
	return c.Send(archive)
}
