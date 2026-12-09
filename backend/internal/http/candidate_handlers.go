package httpapi

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"regexp"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
)

// CandidateStore durably retains generated models that are not part of a saved project (rejected or staged).
type CandidateStore interface {
	SaveAssistantCandidate(ctx context.Context, c *domain.AssistantCandidate) error
	LatestAssistantCandidate(ctx context.Context, accountID, projectID string) (*domain.AssistantCandidate, error)
	DeleteAssistantCandidate(ctx context.Context, accountID, projectID, id string) error
}

// projectRevision is the server-computed revision of a persisted project. Clients never supply it.
func projectRevision(data string) string {
	sum := sha256.Sum256([]byte(data))
	return "rev-" + hex.EncodeToString(sum[:8])
}

type candidateBody struct {
	OperationID string   `json:"operation_id"`
	Status      string   `json:"status"`
	Payload     string   `json:"payload"`
	Diagnostics []string `json:"diagnostics"`
	TraceID     string   `json:"trace_id"`
}

type candidateDTO struct {
	ID           string   `json:"id"`
	OperationID  string   `json:"operation_id,omitempty"`
	BaseRevision string   `json:"base_revision"`
	Digest       string   `json:"digest"`
	Status       string   `json:"status"`
	Payload      string   `json:"payload"`
	Diagnostics  []string `json:"diagnostics"`
	TraceID      string   `json:"trace_id,omitempty"`
	// Stale is true when the saved project changed after the candidate was staged; the client must stop instead of
	// silently replaying it.
	Stale           bool   `json:"stale"`
	CurrentRevision string `json:"current_revision"`
}

func (s *server) requireCandidates(c *fiber.Ctx) (*domain.User, string, *domain.Project, bool, error) {
	user, ok, err := s.requireUser(c)
	if !ok {
		return nil, "", nil, false, err
	}
	if s.opt.Projects == nil || s.opt.Candidates == nil {
		return nil, "", nil, false, writeProblem(c, fiber.StatusServiceUnavailable, "candidates_not_configured", "Candidate retention is not configured.")
	}
	id := c.Params("project")
	if !domain.ValidProjectID(id) {
		return nil, "", nil, false, writeProblem(c, fiber.StatusBadRequest, "bad_request", "The project id is not valid.")
	}
	p, err := s.opt.Projects.ProjectByID(c.UserContext(), id)
	if err != nil {
		return nil, "", nil, false, projectError(c, err)
	}
	return user, id, p, true, nil
}

func validCandidateStatus(st string) bool {
	return st == domain.CandidateRejected || st == domain.CandidateStaged
}

// putCandidate retains the exact candidate against the project's current server-side revision.
func (s *server) putCandidate(c *fiber.Ctx) error {
	user, projectID, p, ok, err := s.requireCandidates(c)
	if !ok {
		return err
	}
	var body candidateBody
	if err := json.Unmarshal(c.Body(), &body); err != nil {
		return writeProblem(c, fiber.StatusBadRequest, "bad_request", "The request body is not valid JSON.")
	}
	if !validCandidateStatus(body.Status) {
		return writeProblem(c, fiber.StatusUnprocessableEntity, "invalid_status", "status must be 'rejected' or 'staged'.")
	}
	if len(body.Payload) == 0 || len(body.Payload) > domain.MaxCandidatePayloadBytes || !json.Valid([]byte(body.Payload)) {
		return writeProblem(c, fiber.StatusUnprocessableEntity, "invalid_payload", "payload must be non-empty valid JSON within the size limit.")
	}
	diag, err := json.Marshal(body.Diagnostics)
	if err != nil || len(diag) > domain.MaxCandidateDiagnosticsBytes {
		return writeProblem(c, fiber.StatusUnprocessableEntity, "invalid_diagnostics", "diagnostics exceed the size limit.")
	}
	sum := sha256.Sum256([]byte(body.Payload))
	cand := &domain.AssistantCandidate{
		ID:           uuid.NewString(),
		AccountID:    user.ID,
		ProjectID:    projectID,
		OperationID:  truncateUTF8(body.OperationID, 64),
		BaseRevision: projectRevision(p.Data),
		Digest:       hex.EncodeToString(sum[:]),
		Status:       body.Status,
		Payload:      body.Payload,
		Diagnostics:  string(diag),
		TraceID:      truncateUTF8(body.TraceID, 32),
	}
	if err := s.opt.Candidates.SaveAssistantCandidate(c.UserContext(), cand); err != nil {
		slog.Error("candidate.save_failed", "event", "candidate.save_failed", "project_id", projectID, "err", err)
		return writeProblem(c, fiber.StatusInternalServerError, "candidate_save_failed", "The candidate could not be retained.")
	}
	slog.Info("candidate.saved", "event", "candidate.saved", "project_id", projectID, "digest", cand.Digest, "base_revision", cand.BaseRevision, "status", cand.Status, "bytes", len(cand.Payload))
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"digest": cand.Digest, "base_revision": cand.BaseRevision, "status": cand.Status})
}

// getCandidate returns the newest retained candidate and whether the saved project moved on since it was staged.
func (s *server) getCandidate(c *fiber.Ctx) error {
	user, projectID, p, ok, err := s.requireCandidates(c)
	if !ok {
		return err
	}
	cand, err := s.opt.Candidates.LatestAssistantCandidate(c.UserContext(), user.ID, projectID)
	if errors.Is(err, store.ErrCandidateNotFound) {
		return writeProblem(c, fiber.StatusNotFound, "candidate_not_found", "No retained candidate exists for this project.")
	}
	if err != nil {
		return err
	}
	var diag []string
	_ = json.Unmarshal([]byte(cand.Diagnostics), &diag)
	if diag == nil {
		diag = []string{}
	}
	cur := projectRevision(p.Data)
	return c.JSON(candidateDTO{
		ID: cand.ID, OperationID: cand.OperationID, BaseRevision: cand.BaseRevision, Digest: cand.Digest,
		Status: cand.Status, Payload: cand.Payload, Diagnostics: diag, TraceID: cand.TraceID,
		Stale: cand.BaseRevision != cur, CurrentRevision: cur,
	})
}

// deleteCandidate discards a candidate: only after a confirmed durable commit or an authorized discard.
func (s *server) deleteCandidate(c *fiber.Ctx) error {
	user, projectID, _, ok, err := s.requireCandidates(c)
	if !ok {
		return err
	}
	if err := s.opt.Candidates.DeleteAssistantCandidate(c.UserContext(), user.ID, projectID, c.Params("id")); err != nil {
		if errors.Is(err, store.ErrCandidateNotFound) {
			return writeProblem(c, fiber.StatusNotFound, "candidate_not_found", "No such retained candidate.")
		}
		return err
	}
	return c.SendStatus(fiber.StatusNoContent)
}

// retainedSymbols returns the variable, action and block names a retained candidate payload declares.
func retainedSymbols(payload string) (variables, actions, blocks []string) {
	var doc struct {
		Variables []struct {
			Name string `json:"name"`
		} `json:"variables"`
		Actions []struct {
			Name string `json:"name"`
		} `json:"actions"`
		Blocks []struct {
			Name string `json:"name"`
		} `json:"blocks"`
	}
	if err := json.Unmarshal([]byte(payload), &doc); err != nil {
		return nil, nil, nil
	}
	names := func(in []struct {
		Name string `json:"name"`
	}) []string {
		var out []string
		for _, e := range in {
			if n := strings.TrimSpace(e.Name); n != "" {
				out = append(out, n)
			}
		}
		return out
	}
	return names(doc.Variables), names(doc.Actions), names(doc.Blocks)
}

// attachRetainedSymbols tells the execution service which names the retained, current (non-stale) candidate declares,
// so a scoped fix that relies on them is not rejected for "undeclared" symbols. Only names are sent, never the payload.
func (s *server) attachRetainedSymbols(ctx context.Context, accountID string, p *domain.Project, snap *projectSnapshot, issues []string) {
	if s.opt.Candidates == nil || snap == nil || snap.Catalog == nil || p == nil {
		return
	}
	cand, err := s.opt.Candidates.LatestAssistantCandidate(ctx, accountID, p.ID)
	if err != nil || cand == nil || cand.BaseRevision != projectRevision(p.Data) {
		return
	}
	snap.Catalog.RetainedVariables, snap.Catalog.RetainedActions, snap.Catalog.RetainedBlocks = retainedSymbols(cand.Payload)
	snap.Catalog.RetainedElements = relevantRetainedElements(cand.Payload, issues)
}

const (
	maxRetainedElements     = 12
	maxRetainedElementBytes = 6000
	maxRetainedTotalBytes   = 30000
)

var identRE = regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_]*`)

// relevantRetainedElements returns, as compact JSON, the definitions of the retained candidate's elements whose names
// appear in the diagnostics, so a scoped fix can be made consistent with what the diagnostics point at. It is bounded
// by count and size; an oversized element is skipped rather than truncated into invalid JSON.
func relevantRetainedElements(payload string, issues []string) []string {
	if len(issues) == 0 {
		return nil
	}
	named := map[string]bool{}
	for _, issue := range issues {
		for _, id := range identRE.FindAllString(issue, -1) {
			named[id] = true
		}
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal([]byte(payload), &doc); err != nil {
		return nil
	}
	var out []string
	total := 0
	for _, key := range []string{"actions", "screens", "blocks", "variables", "structures"} {
		var items []json.RawMessage
		if err := json.Unmarshal(doc[key], &items); err != nil {
			continue
		}
		for _, raw := range items {
			var head struct {
				Name string `json:"name"`
			}
			if json.Unmarshal(raw, &head) != nil || !named[head.Name] || len(raw) > maxRetainedElementBytes {
				continue
			}
			var compact bytes.Buffer
			if json.Compact(&compact, raw) != nil || total+compact.Len() > maxRetainedTotalBytes {
				continue
			}
			total += compact.Len()
			out = append(out, key+": "+compact.String())
			if len(out) >= maxRetainedElements {
				return out
			}
		}
	}
	return out
}
