package governance

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

const (
	// DefaultEvidenceTTL bounds how long registered research evidence remains valid for a task.
	DefaultEvidenceTTL  = 30 * time.Minute
	maxTaskCacheItems   = 64
	maxStoredRetrievals = 256
	maxStoredEvidence   = 256
	minMetadataFieldLen = 8
)

var (
	ErrResearchRequired         = errors.New("research_required")
	ErrResearchExpired          = errors.New("research_expired")
	ErrResearchScopeMismatch    = errors.New("research_scope_mismatch")
	ErrResearchRevisionMismatch = errors.New("research_revision_mismatch")
	ErrResearchPolicyMismatch   = errors.New("research_policy_mismatch")
	ErrResearchInvalid          = errors.New("research_invalid")
)

type storedRetrieval struct {
	ActorID      string
	CredentialID string
	TaskID       string
	Result       ResearchFetchResult
}

// ResearchEvidence is the server-verifiable record binding live public-web research
// to a specific task, actor/credential, target project or creation intent, mode, policy, scope, and revision.
type ResearchEvidence struct {
	EvidenceID       string    `json:"evidenceId"`
	TaskID           string    `json:"taskId"`
	ActorID          string    `json:"actorId"`
	CredentialID     string    `json:"credentialId"`
	ProjectID        string    `json:"projectId,omitempty"`
	CreationIntent   string    `json:"creationIntent,omitempty"`
	AuthoringMode    string    `json:"authoringMode"`
	ScopeFingerprint string    `json:"scopeFingerprint,omitempty"`
	PolicyVersion    string    `json:"policyVersion"`
	BaseRevision     string    `json:"baseRevision"`
	RetrievalIDs     []string  `json:"retrievalIds"`
	SourceURLs       []string  `json:"sourceUrls"`
	VersionSection   string    `json:"versionSection"`
	Relevance        string    `json:"relevance"`
	DecisionSummary  string    `json:"decisionSummary"`
	RegisteredAt     time.Time `json:"registeredAt"`
	ExpiresAt        time.Time `json:"expiresAt"`
}

// RegisterEvidenceInput describes a caller's research evidence registration request.
type RegisterEvidenceInput struct {
	TaskID           string
	ActorID          string
	CredentialID     string
	ProjectID        string
	CreationIntent   string
	AuthoringMode    string
	ScopeFingerprint string
	BaseRevision     string
	RetrievalIDs     []string
	VersionSection   string
	Relevance        string
	DecisionSummary  string
}

// AdmissionRequest describes a protected mutation or verification boundary check.
type AdmissionRequest struct {
	TaskID              string
	EvidenceID          string
	RequireExplicitTask bool
	ActorID             string
	CredentialID        string
	ProjectID           string
	CreationIntent      string
	AuthoringMode       string
	ScopeFingerprint    string
	CurrentRevision     string
}

// Service manages live research fetching, task-scoped transport caching, and fail-closed admission.
type Service struct {
	fetcher               *ResearchFetcher
	ttl                   time.Duration
	mu                    sync.Mutex
	retrievals            map[string]storedRetrieval
	taskCache             map[string]string // actor|cred|task|url -> retrievalID
	evidence              map[string]ResearchEvidence
	latestByKey           map[string]string // actor|cred|task -> evidenceID
	activeTaskByActorProj map[string]string // actor|cred|project -> taskID
	consumedIntents       map[string]bool   // actor|cred|task|intent -> consumed
	delegations           map[string]DelegationRecord
	leafTokens            map[string]string // sha256(leafToken) -> delegationID
}

// NewService constructs a governance Service using fetcher (or a default SSRF-hardened fetcher).
func NewService(fetcher *ResearchFetcher) *Service {
	if fetcher == nil {
		fetcher = NewResearchFetcher()
	}
	return &Service{
		fetcher:               fetcher,
		ttl:                   DefaultEvidenceTTL,
		retrievals:            map[string]storedRetrieval{},
		taskCache:             map[string]string{},
		evidence:              map[string]ResearchEvidence{},
		latestByKey:           map[string]string{},
		activeTaskByActorProj: map[string]string{},
		consumedIntents:       map[string]bool{},
		delegations:           map[string]DelegationRecord{},
	}
}

func (s *Service) now() time.Time {
	return s.fetcher.now()
}

// Fetch performs live public-web retrieval (or returns a bounded transport cache hit within the
// same freshly validated task) and stores a server-verifiable retrieval record.
func (s *Service) Fetch(ctx context.Context, actorID, credentialID, taskID, targetURL string) (ResearchFetchResult, error) {
	taskID = strings.TrimSpace(taskID)
	if taskID == "" {
		return ResearchFetchResult{}, fmt.Errorf("%w: taskId is required for research_fetch", ErrResearchInvalid)
	}
	cacheKey := actorID + "|" + credentialID + "|" + taskID + "|" + strings.TrimSpace(targetURL)

	s.mu.Lock()
	if existingID, ok := s.taskCache[cacheKey]; ok {
		if rec, exists := s.retrievals[existingID]; exists && s.now().Sub(rec.Result.RetrievedAt) < s.ttl {
			res := rec.Result
			res.FromTaskCache = true
			s.mu.Unlock()
			return res, nil
		}
		delete(s.taskCache, cacheKey)
	}
	s.mu.Unlock()

	res, err := s.fetcher.Fetch(ctx, targetURL)
	if err != nil {
		return ResearchFetchResult{}, err
	}
	res.RetrievalID = "ret-" + uuid.NewString()[:12]

	s.mu.Lock()
	defer s.mu.Unlock()
	s.evictRetrievalsLocked(s.now())
	s.retrievals[res.RetrievalID] = storedRetrieval{
		ActorID:      actorID,
		CredentialID: credentialID,
		TaskID:       taskID,
		Result:       res,
	}
	if len(s.taskCache) >= maxTaskCacheItems {
		for k := range s.taskCache {
			delete(s.taskCache, k)
			break
		}
	}
	s.taskCache[cacheKey] = res.RetrievalID
	return res, nil
}

// RegisterEvidence validates server-tracked retrieval IDs and binds research evidence to the task scope.
func (s *Service) RegisterEvidence(_ context.Context, in RegisterEvidenceInput) (ResearchEvidence, error) {
	taskID := strings.TrimSpace(in.TaskID)
	projID := strings.TrimSpace(in.ProjectID)
	intent := strings.TrimSpace(in.CreationIntent)
	mode := strings.ToLower(strings.TrimSpace(in.AuthoringMode))
	scopeFP := strings.TrimSpace(in.ScopeFingerprint)
	baseRev := strings.TrimSpace(in.BaseRevision)
	verSec := strings.TrimSpace(in.VersionSection)
	rel := strings.TrimSpace(in.Relevance)
	summary := strings.TrimSpace(in.DecisionSummary)

	if taskID == "" {
		return ResearchEvidence{}, fmt.Errorf("%w: taskId is required", ErrResearchInvalid)
	}
	if projID == "" && intent == "" {
		return ResearchEvidence{}, fmt.Errorf("%w: projectId or creationIntent is required", ErrResearchInvalid)
	}
	if scopeFP == "" {
		return ResearchEvidence{}, fmt.Errorf("%w: scopeFingerprint is required", ErrResearchInvalid)
	}
	if projID != "" && baseRev == "" {
		return ResearchEvidence{}, fmt.Errorf("%w: baseRevision is required when registering evidence for an existing project", ErrResearchInvalid)
	}
	if mode != "lowcode" && mode != "highcode" {
		return ResearchEvidence{}, fmt.Errorf("%w: authoringMode must be lowcode or highcode", ErrResearchInvalid)
	}
	if len(in.RetrievalIDs) == 0 {
		return ResearchEvidence{}, fmt.Errorf("%w: at least one server-issued retrievalId from research_fetch is required", ErrResearchRequired)
	}
	if len(verSec) < 2 || len(rel) < minMetadataFieldLen || len(summary) < minMetadataFieldLen {
		return ResearchEvidence{}, fmt.Errorf("%w: versionSection, substantive relevance (>=%d chars), and decisionSummary (>=%d chars) are required", ErrResearchInvalid, minMetadataFieldLen, minMetadataFieldLen)
	}

	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()

	urls := make([]string, 0, len(in.RetrievalIDs))
	seenIDs := make([]string, 0, len(in.RetrievalIDs))
	for _, rawID := range in.RetrievalIDs {
		id := strings.TrimSpace(rawID)
		rec, ok := s.retrievals[id]
		if !ok {
			return ResearchEvidence{}, fmt.Errorf("%w: unknown or unverified retrievalId %q (must come from research_fetch)", ErrResearchRequired, id)
		}
		if rec.ActorID != in.ActorID || rec.CredentialID != in.CredentialID || rec.TaskID != taskID {
			return ResearchEvidence{}, fmt.Errorf("%w: retrievalId %q belongs to a different actor/session/task", ErrResearchScopeMismatch, id)
		}
		if now.Sub(rec.Result.RetrievedAt) > s.ttl {
			return ResearchEvidence{}, fmt.Errorf("%w: retrievalId %q has expired; perform fresh research_fetch", ErrResearchExpired, id)
		}
		if strings.TrimSpace(rec.Result.Excerpt) == "" {
			return ResearchEvidence{}, fmt.Errorf("%w: retrievalId %q has empty content excerpt", ErrResearchInvalid, id)
		}
		urls = append(urls, rec.Result.URL)
		seenIDs = append(seenIDs, id)
	}

	s.evictEvidenceLocked(now)
	ev := ResearchEvidence{
		EvidenceID:       "ev-" + uuid.NewString()[:12],
		TaskID:           taskID,
		ActorID:          in.ActorID,
		CredentialID:     in.CredentialID,
		ProjectID:        projID,
		CreationIntent:   intent,
		AuthoringMode:    mode,
		ScopeFingerprint: scopeFP,
		PolicyVersion:    PolicyVersion,
		BaseRevision:     baseRev,
		RetrievalIDs:     seenIDs,
		SourceURLs:       urls,
		VersionSection:   verSec,
		Relevance:        rel,
		DecisionSummary:  summary,
		RegisteredAt:     now,
		ExpiresAt:        now.Add(s.ttl),
	}
	s.evidence[ev.EvidenceID] = ev
	s.latestByKey[actorTaskKey(in.ActorID, in.CredentialID, taskID)] = ev.EvidenceID
	if projID != "" {
		s.activeTaskByActorProj[actorProjKey(in.ActorID, in.CredentialID, projID)] = taskID
	}
	return ev, nil
}

// AdmitMutation verifies that fresh, scope-matched, revision-bound research evidence exists.
func (s *Service) AdmitMutation(_ context.Context, req AdmissionRequest) (ResearchEvidence, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	evID := strings.TrimSpace(req.EvidenceID)
	taskID := strings.TrimSpace(req.TaskID)
	if evID == "" {
		if taskID != "" {
			evID = s.latestByKey[actorTaskKey(req.ActorID, req.CredentialID, taskID)]
		} else if !req.RequireExplicitTask {
			if req.ProjectID != "" {
				if activeTask := s.activeTaskByActorProj[actorProjKey(req.ActorID, req.CredentialID, req.ProjectID)]; activeTask != "" {
					evID = s.latestByKey[actorTaskKey(req.ActorID, req.CredentialID, activeTask)]
				}
			} else if req.CreationIntent != "" {
				var newest time.Time
				for id, candidate := range s.evidence {
					if candidate.ActorID == req.ActorID && candidate.CredentialID == req.CredentialID && candidate.CreationIntent == req.CreationIntent {
						if candidate.RegisteredAt.After(newest) {
							newest = candidate.RegisteredAt
							evID = id
						}
					}
				}
			}
		}
	}
	if evID == "" {
		return ResearchEvidence{}, fmt.Errorf("%w: live research evidence is required before mutating or publishing; call research_fetch then research_register_evidence", ErrResearchRequired)
	}
	ev, ok := s.evidence[evID]
	if !ok {
		return ResearchEvidence{}, fmt.Errorf("%w: evidenceId %q not found", ErrResearchRequired, evID)
	}
	if s.now().After(ev.ExpiresAt) {
		return ResearchEvidence{}, fmt.Errorf("%w: research evidence %q expired; run fresh research_fetch and research_register_evidence", ErrResearchExpired, ev.EvidenceID)
	}
	if ev.PolicyVersion != PolicyVersion {
		return ResearchEvidence{}, fmt.Errorf("%w: evidence policy %q does not match active %q", ErrResearchPolicyMismatch, ev.PolicyVersion, PolicyVersion)
	}
	if ev.ActorID != req.ActorID || ev.CredentialID != req.CredentialID {
		return ResearchEvidence{}, fmt.Errorf("%w: evidence %q belongs to a different actor or credential", ErrResearchScopeMismatch, ev.EvidenceID)
	}
	if taskID != "" && ev.TaskID != taskID {
		return ResearchEvidence{}, fmt.Errorf("%w: evidence %q is bound to task %q, not %q", ErrResearchScopeMismatch, ev.EvidenceID, ev.TaskID, taskID)
	}
	if req.ProjectID != "" {
		if ev.ProjectID != req.ProjectID {
			return ResearchEvidence{}, fmt.Errorf("%w: evidence %q is bound to project %q, not %q", ErrResearchScopeMismatch, ev.EvidenceID, ev.ProjectID, req.ProjectID)
		}
		if strings.TrimSpace(req.CurrentRevision) == "" || ev.BaseRevision == "" || ev.BaseRevision != strings.TrimSpace(req.CurrentRevision) {
			return ResearchEvidence{}, fmt.Errorf("%w: project revision %q does not match evidence baseRevision %q; re-research or re-register against current revision", ErrResearchRevisionMismatch, req.CurrentRevision, ev.BaseRevision)
		}
	} else if req.CreationIntent != "" {
		if ev.CreationIntent != req.CreationIntent {
			return ResearchEvidence{}, fmt.Errorf("%w: evidence %q creationIntent mismatch", ErrResearchScopeMismatch, ev.EvidenceID)
		}
		if s.consumedIntents[intentKey(ev.ActorID, ev.CredentialID, ev.TaskID, ev.CreationIntent)] {
			return ResearchEvidence{}, fmt.Errorf("%w: creationIntent %q was already consumed by a prior project creation", ErrResearchScopeMismatch, ev.CreationIntent)
		}
	}
	if req.AuthoringMode != "" && ev.AuthoringMode != strings.ToLower(strings.TrimSpace(req.AuthoringMode)) {
		return ResearchEvidence{}, fmt.Errorf("%w: evidence mode %q does not match %q", ErrResearchScopeMismatch, ev.AuthoringMode, req.AuthoringMode)
	}
	fp := strings.TrimSpace(req.ScopeFingerprint)
	if fp == "" || ev.ScopeFingerprint != fp {
		return ResearchEvidence{}, fmt.Errorf("%w: material scope mismatch or missing scopeFingerprint (%q != %q); fresh research required", ErrResearchScopeMismatch, ev.ScopeFingerprint, fp)
	}
	return ev, nil
}

// RebindRevision advances BaseRevision for an authorized task-owned mutation so multi-step edits
// within the same task stay admitted while concurrent external mutations remain blocked.
func (s *Service) RebindRevision(actorID, credentialID, taskID, projectID, oldRev, newRev string) {
	if newRev == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	effectiveTask := strings.TrimSpace(taskID)
	if effectiveTask == "" && projectID != "" {
		effectiveTask = s.activeTaskByActorProj[actorProjKey(actorID, credentialID, projectID)]
	}
	for id, ev := range s.evidence {
		if ev.ActorID != actorID || ev.CredentialID != credentialID {
			continue
		}
		if effectiveTask != "" && ev.TaskID != effectiveTask {
			continue
		}
		if projectID != "" && ev.ProjectID != projectID && ev.ProjectID != "" {
			continue
		}
		if ev.ProjectID == "" && projectID != "" {
			if ev.CreationIntent != "" {
				s.consumedIntents[intentKey(ev.ActorID, ev.CredentialID, ev.TaskID, ev.CreationIntent)] = true
			}
			ev.ProjectID = projectID
			s.activeTaskByActorProj[actorProjKey(actorID, credentialID, projectID)] = ev.TaskID
		}
		if (ev.BaseRevision == "" && oldRev == "") || ev.BaseRevision == oldRev {
			ev.BaseRevision = newRev
			s.evidence[id] = ev
		}
	}
}

func (s *Service) evictRetrievalsLocked(now time.Time) {
	for id, rec := range s.retrievals {
		if now.Sub(rec.Result.RetrievedAt) > s.ttl {
			delete(s.retrievals, id)
		}
	}
	for len(s.retrievals) >= maxStoredRetrievals {
		var oldestID string
		var oldestAt time.Time
		for id, rec := range s.retrievals {
			if oldestID == "" || rec.Result.RetrievedAt.Before(oldestAt) {
				oldestID = id
				oldestAt = rec.Result.RetrievedAt
			}
		}
		if oldestID == "" {
			break
		}
		delete(s.retrievals, oldestID)
	}
}

func (s *Service) evictEvidenceLocked(now time.Time) {
	for id, ev := range s.evidence {
		if now.After(ev.ExpiresAt) {
			delete(s.evidence, id)
		}
	}
	for len(s.evidence) >= maxStoredEvidence {
		var oldestID string
		var oldestAt time.Time
		for id, ev := range s.evidence {
			if oldestID == "" || ev.RegisteredAt.Before(oldestAt) {
				oldestID = id
				oldestAt = ev.RegisteredAt
			}
		}
		if oldestID == "" {
			break
		}
		delete(s.evidence, oldestID)
	}
}

func actorTaskKey(actorID, credentialID, taskID string) string {
	return actorID + "|" + credentialID + "|" + taskID
}

func actorProjKey(actorID, credentialID, projectID string) string {
	return actorID + "|" + credentialID + "|" + projectID
}

func intentKey(actorID, credentialID, taskID, intent string) string {
	return actorID + "|" + credentialID + "|" + taskID + "|" + intent
}
