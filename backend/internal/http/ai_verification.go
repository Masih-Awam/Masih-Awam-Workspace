package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"

	"github.com/gofiber/fiber/v2"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
)

// aiSubmitVerification sends the server-issued verification receipt of a project's latest build to Nexus, so the
// assistant's build can be marked verified. The browser only names the conversation and project: the receipt is the
// one this server signed after running the checks itself, it must be for the project's current revision, and it is
// sent once (Nexus also refuses a replayed run).
func (s *server) aiSubmitVerification(c *fiber.Ctx) error {
	user, ok, err := s.requireAssistant(c)
	if !ok {
		return err
	}
	id := c.Params("id")
	if !validConversationID(id) {
		return writeProblem(c, fiber.StatusNotFound, "not_found", "Conversation not found.")
	}
	var body struct {
		ProjectID string `json:"project_id"`
	}
	if err := json.Unmarshal(c.Body(), &body); err != nil || !domain.ValidProjectID(body.ProjectID) {
		return writeProblem(c, fiber.StatusBadRequest, "invalid_body", "A valid project_id is required.")
	}
	if s.opt.Projects == nil || s.opt.VerificationReceiptSecret == "" {
		return writeProblem(c, fiber.StatusConflict, "receipts_disabled", "Verification receipts are not configured on this server.")
	}
	proj, err := s.opt.Projects.ProjectByID(c.UserContext(), body.ProjectID)
	if errors.Is(err, domain.ErrNotFound) {
		return writeProblem(c, fiber.StatusNotFound, "not_found", "Project not found.")
	}
	if err != nil {
		return err
	}
	snap, err := snapshotFor(proj, "")
	if err != nil || snap.Revision == "" {
		return writeProblem(c, fiber.StatusConflict, "no_revision", "The project has no saved revision to verify.")
	}

	_, metaPath, _ := s.artifactPaths(proj.ID)
	raw, err := os.ReadFile(metaPath)
	if err != nil {
		return writeProblem(c, fiber.StatusConflict, "no_receipt", "Run the build verification first.")
	}
	var art codegenArtifact
	if err := json.Unmarshal(raw, &art); err != nil || art.VerificationReceipt == nil {
		return writeProblem(c, fiber.StatusConflict, "no_receipt", "The latest build has no verification receipt.")
	}
	receipt := *art.VerificationReceipt
	if valid, vErr := VerifyVerificationReceipt(receipt, []byte(s.opt.VerificationReceiptSecret)); vErr != nil || !valid {
		return writeProblem(c, fiber.StatusConflict, "invalid_receipt", "The stored verification receipt is not valid.")
	}
	if receipt.ProjectID != proj.ID || receipt.AppliedRevision != snap.Revision {
		return writeProblem(c, fiber.StatusConflict, "stale_receipt", "The project changed after the last build verification; verify it again.")
	}

	payload, err := json.Marshal(map[string]any{
		"project_id":           proj.ID,
		"snapshot_revision":    snap.Revision,
		"verification_receipt": receipt,
	})
	if err != nil {
		return err
	}
	resp, err := s.ai.call(c.UserContext(), user.ID, http.MethodPost, "/api/chat/conversations/"+id+"/verification", payload)
	if err != nil {
		return assistantProblem(c, err)
	}
	if resp.StatusCode < 300 {
		// Sent once: a receipt is single-use at Nexus, so it is not offered again.
		art.VerificationReceipt = nil
		if rewritten, mErr := json.MarshalIndent(art, "", "  "); mErr == nil {
			_ = os.WriteFile(metaPath, rewritten, 0o600)
		}
	}
	return relay(c, resp)
}
