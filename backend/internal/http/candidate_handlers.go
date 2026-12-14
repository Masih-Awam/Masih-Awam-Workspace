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
	AssistantCandidateByID(ctx context.Context, accountID, projectID, id string) (*domain.AssistantCandidate, error)
	AssistantCandidateByDigest(ctx context.Context, accountID, projectID, digest string) (*domain.AssistantCandidate, error)
	DeleteAssistantCandidateExact(ctx context.Context, accountID, projectID, id, digest string) error
	DeleteAssistantCandidate(ctx context.Context, accountID, projectID, id string) error
}

// projectRevision is the server-computed revision of a persisted project. Clients never supply it.
func projectRevision(data string) string {
	sum := sha256.Sum256([]byte(data))
	return "rev-" + hex.EncodeToString(sum[:8])
}

type candidateBody struct {
	// ExpectedBaseRevision is the server revision the client staged against (from GET .../revision). When the saved project
	// moved since, the candidate is refused instead of being silently bound to a different revision.
	ExpectedBaseRevision string   `json:"expected_base_revision"`
	ConversationID       string   `json:"conversation_id"`
	ApprovalRevision     int      `json:"approval_revision"`
	ContractDigest       string   `json:"contract_digest"`
	CatalogVersion       string   `json:"catalog_version"`
	TaskID               string   `json:"task_id"`
	OperationID          string   `json:"operation_id"`
	Status               string   `json:"status"`
	Payload              string   `json:"payload"`
	Diagnostics          []string `json:"diagnostics"`
	TraceID              string   `json:"trace_id"`
}

type candidateDTO struct {
	ID               string   `json:"id"`
	ConversationID   string   `json:"conversation_id,omitempty"`
	ApprovalRevision int      `json:"approval_revision,omitempty"`
	ContractDigest   string   `json:"contract_digest,omitempty"`
	CatalogVersion   string   `json:"catalog_version,omitempty"`
	TaskID           string   `json:"task_id,omitempty"`
	OperationID      string   `json:"operation_id,omitempty"`
	BaseRevision     string   `json:"base_revision"`
	Digest           string   `json:"digest"`
	Status           string   `json:"status"`
	Payload          string   `json:"payload"`
	Diagnostics      []string `json:"diagnostics"`
	TraceID          string   `json:"trace_id,omitempty"`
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
	user, projectID, _, ok, err := s.requireCandidates(c)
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
	if body.ExpectedBaseRevision == "" {
		return writeProblem(c, fiber.StatusUnprocessableEntity, "invalid_revision", "expected_base_revision is required: a candidate is only retained against the revision it was checked against.")
	}
	// The revision is read and the candidate is written while no save of this project can interleave.
	unlock := s.lockProjectRevision(projectID)
	defer unlock()
	fresh, err := s.opt.Projects.ProjectByID(c.UserContext(), projectID)
	if err != nil {
		return projectError(c, err)
	}
	current := projectRevision(fresh.Data)
	if body.ExpectedBaseRevision != current {
		slog.Warn("candidate.stale_revision", append(traceLogFields(c), "event", "candidate.stale_revision", "project_id", projectID, "expected", body.ExpectedBaseRevision, "current", current)...)
		return writeProblem(c, fiber.StatusConflict, "stale_revision", "The saved project changed after this candidate was staged; it was not retained against a different revision.")
	}
	sum := sha256.Sum256([]byte(body.Payload))
	cand := &domain.AssistantCandidate{
		ID:               uuid.NewString(),
		AccountID:        user.ID,
		ProjectID:        projectID,
		OperationID:      truncateUTF8(body.OperationID, 64),
		ConversationID:   truncateUTF8(body.ConversationID, 64),
		ApprovalRevision: body.ApprovalRevision,
		ContractDigest:   truncateUTF8(body.ContractDigest, 64),
		CatalogVersion:   truncateUTF8(body.CatalogVersion, 32),
		TaskID:           truncateUTF8(body.TaskID, 64),
		BaseRevision:     current,
		Digest:           hex.EncodeToString(sum[:]),
		Status:           body.Status,
		Payload:          body.Payload,
		Diagnostics:      string(diag),
		TraceID:          truncateUTF8(body.TraceID, 32),
	}
	// The same payload may be retained again only by the same work, against the same revision: identity is never rebound.
	if prior, err := s.opt.Candidates.AssistantCandidateByDigest(c.UserContext(), user.ID, projectID, cand.Digest); err == nil {
		if prior.BaseRevision != cand.BaseRevision || prior.ConversationID != cand.ConversationID || prior.ApprovalRevision != cand.ApprovalRevision || prior.ContractDigest != cand.ContractDigest || prior.OperationID != cand.OperationID || prior.TaskID != cand.TaskID || prior.CatalogVersion != cand.CatalogVersion {
			return writeProblem(c, fiber.StatusConflict, "candidate_identity_conflict", "This exact payload is already retained for other work or another revision; its identity is immutable.")
		}
	} else if !errors.Is(err, store.ErrCandidateNotFound) {
		return err
	}
	if err := s.opt.Candidates.SaveAssistantCandidate(c.UserContext(), cand); err != nil {
		slog.Error("candidate.save_failed", append(traceLogFields(c), "event", "candidate.save_failed", "project_id", projectID, "err", err)...)
		return writeProblem(c, fiber.StatusInternalServerError, "candidate_save_failed", "The candidate could not be retained.")
	}
	// The row that is kept (an identical repeat keeps the original id and lineage) is what the caller is told about.
	if kept, err := s.opt.Candidates.AssistantCandidateByDigest(c.UserContext(), user.ID, projectID, cand.Digest); err == nil {
		cand = kept
	}
	slog.Info("candidate.saved", append(traceLogFields(c), "event", "candidate.saved", "project_id", projectID, "candidate_id", cand.ID, "operation_id", cand.OperationID, "digest", cand.Digest, "base_revision", cand.BaseRevision, "status", cand.Status, "bytes", len(cand.Payload))...)
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"id": cand.ID, "digest": cand.Digest, "base_revision": cand.BaseRevision, "status": cand.Status})
}

// getCandidate returns the newest retained candidate and whether the saved project moved on since it was staged.
func (s *server) getCandidate(c *fiber.Ctx) error {
	user, projectID, p, ok, err := s.requireCandidates(c)
	if !ok {
		return err
	}
	var cand *domain.AssistantCandidate
	if id := c.Query("id"); id != "" {
		cand, err = s.opt.Candidates.AssistantCandidateByID(c.UserContext(), user.ID, projectID, id)
	} else {
		cand, err = s.opt.Candidates.LatestAssistantCandidate(c.UserContext(), user.ID, projectID)
	}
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
		ID: cand.ID, ConversationID: cand.ConversationID, ApprovalRevision: cand.ApprovalRevision, ContractDigest: cand.ContractDigest,
		CatalogVersion: cand.CatalogVersion, TaskID: cand.TaskID, OperationID: cand.OperationID, BaseRevision: cand.BaseRevision, Digest: cand.Digest,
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
	// Exact identity: with the digest the caller committed, one statement deletes only that id AND digest.
	var err2 error
	if want := strings.Trim(c.Get("If-Match"), `" `); want != "" {
		err2 = s.opt.Candidates.DeleteAssistantCandidateExact(c.UserContext(), user.ID, projectID, c.Params("id"), want)
		if errors.Is(err2, store.ErrCandidateNotFound) {
			if _, lookup := s.opt.Candidates.AssistantCandidateByID(c.UserContext(), user.ID, projectID, c.Params("id")); lookup == nil {
				return writeProblem(c, fiber.StatusConflict, "candidate_changed", "The retained candidate is not the one that was committed; it was not deleted.")
			}
			return writeProblem(c, fiber.StatusNotFound, "candidate_not_found", "No such retained candidate.")
		}
		if err2 != nil {
			return err2
		}
	} else if err := s.opt.Candidates.DeleteAssistantCandidate(c.UserContext(), user.ID, projectID, c.Params("id")); err != nil {
		if errors.Is(err, store.ErrCandidateNotFound) {
			return writeProblem(c, fiber.StatusNotFound, "candidate_not_found", "No such retained candidate.")
		}
		return err
	}
	slog.Info("candidate.deleted", append(traceLogFields(c), "event", "candidate.deleted", "project_id", projectID, "candidate_id", c.Params("id"))...)
	return c.SendStatus(fiber.StatusNoContent)
}

// projectRevisionHandler returns the server revision a client must quote when it retains a candidate.
func (s *server) projectRevisionHandler(c *fiber.Ctx) error {
	_, _, p, ok, err := s.requireCandidates(c)
	if !ok {
		return err
	}
	return c.JSON(fiber.Map{"revision": projectRevision(p.Data)})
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
