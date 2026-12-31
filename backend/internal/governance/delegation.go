package governance

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
)

// MaxDelegationDepth enforces single-depth delegation (root execution agent = 0, direct leaf sub-agent = 1).
const (
	MaxDelegationDepth  = 1
	maxStoredDelegation = 512
	defaultLeafTokenTTL = 2 * time.Hour
)

var (
	ErrNestedDelegationForbidden = errors.New("nested_delegation_forbidden")
	ErrInvalidDelegationLineage  = errors.New("invalid_delegation_lineage")
	ErrDelegationScopeViolation  = errors.New("delegation_scope_violation")
)

// DelegationRecord represents a server-tracked single-depth sub-agent delegation.
type DelegationRecord struct {
	ID                   string     `json:"delegationId"`
	ParentAgentID        string     `json:"parentAgentId"`
	RootActorID          string     `json:"rootActorId"`
	CredentialID         string     `json:"credentialId,omitempty"`
	TaskID               string     `json:"taskId"`
	Depth                int        `json:"depth"`
	MaxDepth             int        `json:"maxDepth"`
	Purpose              string     `json:"purpose"`
	Restricted           bool       `json:"restricted,omitempty"`
	AllowedProjects      []string   `json:"allowedProjects,omitempty"`
	AllowedPaths         []string   `json:"allowedPaths,omitempty"`
	AllowedPathsAdvisory bool       `json:"allowedPathsAdvisory"`
	Status               string     `json:"status"` // "active" | "completed" | "revoked"
	EnforcementMode      string     `json:"enforcementMode"`
	LeafToken            string     `json:"leafToken,omitempty"`
	CreatedAt            time.Time  `json:"createdAt"`
	ExpiresAt            *time.Time `json:"expiresAt,omitempty"`
	CompletedAt          *time.Time `json:"completedAt,omitempty"`
}

// StartDelegationInput requests a server-verified leaf sub-agent delegation record.
type StartDelegationInput struct {
	ActorID                  string
	CredentialID             string
	TaskID                   string
	ParentAgentID            string
	ParentDelegationID       string
	ParentDepth              int
	ParentRestricted         bool
	ParentAllowedProjects    []string
	RequestedAllowedProjects []string
	ParentExpiresAt          *time.Time
	Purpose                  string
	AllowedPaths             []string
}

// StartDelegation creates a depth-1 leaf delegation record, failing closed on any nested delegation attempt.
func (s *Service) StartDelegation(_ context.Context, in StartDelegationInput) (DelegationRecord, error) {
	actorID := strings.TrimSpace(in.ActorID)
	credID := strings.TrimSpace(in.CredentialID)
	taskID := strings.TrimSpace(in.TaskID)
	parentAgent := strings.TrimSpace(in.ParentAgentID)
	parentDelID := strings.TrimSpace(in.ParentDelegationID)
	purpose := strings.TrimSpace(in.Purpose)

	if actorID == "" || taskID == "" {
		return DelegationRecord{}, fmt.Errorf("%w: actorId and taskId are required", ErrInvalidDelegationLineage)
	}
	if purpose == "" {
		return DelegationRecord{}, fmt.Errorf("%w: purpose is required", ErrInvalidDelegationLineage)
	}
	if parentAgent == "" {
		parentAgent = actorID
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if parentDelID != "" {
		parentRec, exists := s.delegations[parentDelID]
		if !exists {
			return DelegationRecord{}, fmt.Errorf("%w: unknown parentDelegationId %q", ErrInvalidDelegationLineage, parentDelID)
		}
		if parentRec.Depth >= MaxDelegationDepth {
			return DelegationRecord{}, fmt.Errorf("%w: leaf sub-agent at depth %d (%s) cannot delegate another agent (maxDepth=%d)",
				ErrNestedDelegationForbidden, parentRec.Depth, parentDelID, MaxDelegationDepth)
		}
	}
	if in.ParentDepth < 0 {
		return DelegationRecord{}, fmt.Errorf("%w: parentDepth cannot be negative", ErrInvalidDelegationLineage)
	}
	if in.ParentDepth >= MaxDelegationDepth {
		return DelegationRecord{}, fmt.Errorf("%w: parentDepth=%d cannot delegate beyond maxDepth=%d",
			ErrNestedDelegationForbidden, in.ParentDepth, MaxDelegationDepth)
	}

	now := s.now()
	s.evictDelegationsLocked(now)

	exp := now.Add(defaultLeafTokenTTL)
	if in.ParentExpiresAt != nil {
		if !now.Before(*in.ParentExpiresAt) {
			return DelegationRecord{}, fmt.Errorf("%w: parent credential is expired", ErrDelegationScopeViolation)
		}
		if in.ParentExpiresAt.Before(exp) {
			exp = *in.ParentExpiresAt
		}
	}

	cleanParent := dedupNonEmpty(in.ParentAllowedProjects)
	cleanReq := dedupNonEmpty(in.RequestedAllowedProjects)
	var restricted bool
	var allowedProjects []string
	if in.ParentRestricted {
		restricted = true
		if len(cleanReq) == 0 {
			allowedProjects = cleanParent
		} else {
			parentSet := make(map[string]bool, len(cleanParent))
			for _, p := range cleanParent {
				parentSet[p] = true
			}
			for _, p := range cleanReq {
				if !parentSet[p] {
					return DelegationRecord{}, fmt.Errorf("%w: requested project %q exceeds parent project scope", ErrDelegationScopeViolation, p)
				}
			}
			allowedProjects = cleanReq
		}
	} else if len(cleanReq) > 0 {
		restricted = true
		allowedProjects = cleanReq
	}

	cleanPaths := dedupNonEmpty(in.AllowedPaths)

	leafToken, tErr := newLeafDelegationToken()
	if tErr != nil {
		return DelegationRecord{}, tErr
	}
	rec := DelegationRecord{
		ID:                   "del-" + uuid.NewString()[:12],
		ParentAgentID:        parentAgent,
		RootActorID:          actorID,
		CredentialID:         credID,
		TaskID:               taskID,
		Depth:                in.ParentDepth + 1,
		MaxDepth:             MaxDelegationDepth,
		Purpose:              purpose,
		Restricted:           restricted,
		AllowedProjects:      allowedProjects,
		AllowedPaths:         cleanPaths,
		AllowedPathsAdvisory: true,
		Status:               "active",
		EnforcementMode:      "workspace_leaf_token_fail_closed_external_root_sharing_advisory",
		CreatedAt:            now,
		ExpiresAt:            &exp,
	}
	if s.leafTokens == nil {
		s.leafTokens = map[string]string{}
	}
	s.leafTokens[hashLeafToken(leafToken)] = rec.ID
	s.delegations[rec.ID] = rec
	rec.LeafToken = leafToken // Returned once to the parent launcher; never stored in plaintext.
	return rec, nil
}

func dedupNonEmpty(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(in))
	out := make([]string, 0, len(in))
	for _, item := range in {
		trimmed := strings.TrimSpace(item)
		if trimmed == "" || seen[trimmed] {
			continue
		}
		seen[trimmed] = true
		out = append(out, trimmed)
	}
	return out
}

// AuthenticateLeafToken resolves a server-issued mawam_del_... bearer token into an active depth-1 DelegationRecord.
func (s *Service) AuthenticateLeafToken(rawToken string) (DelegationRecord, error) {
	tok := strings.TrimSpace(rawToken)
	if !strings.HasPrefix(tok, "mawam_del_") || len(tok) < 20 {
		return DelegationRecord{}, fmt.Errorf("%w: invalid leaf delegation token", ErrInvalidDelegationLineage)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.leafTokens == nil {
		return DelegationRecord{}, fmt.Errorf("%w: unknown leaf delegation token", ErrInvalidDelegationLineage)
	}
	delID, ok := s.leafTokens[hashLeafToken(tok)]
	if !ok {
		return DelegationRecord{}, fmt.Errorf("%w: unknown leaf delegation token", ErrInvalidDelegationLineage)
	}
	rec, exists := s.delegations[delID]
	if !exists || rec.Status != "active" {
		return DelegationRecord{}, fmt.Errorf("%w: leaf delegation %q is not active", ErrInvalidDelegationLineage, delID)
	}
	if rec.ExpiresAt != nil && !s.now().Before(*rec.ExpiresAt) {
		rec.Status = "revoked"
		s.delegations[delID] = rec
		delete(s.leafTokens, hashLeafToken(tok))
		return DelegationRecord{}, fmt.Errorf("%w: leaf delegation %q is expired", ErrInvalidDelegationLineage, delID)
	}
	return rec, nil
}

// RevokeDelegationsByActor revokes all active leaf delegations owned by actorID.
func (s *Service) RevokeDelegationsByActor(actorID string) int {
	uid := strings.TrimSpace(actorID)
	if uid == "" {
		return 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	count := 0
	for id, rec := range s.delegations {
		if rec.RootActorID == uid && rec.Status == "active" {
			rec.Status = "revoked"
			s.delegations[id] = rec
			count++
		}
	}
	s.pruneInactiveLeafTokensLocked()
	return count
}

// RevokeDelegationsByCredential revokes all active leaf delegations minted under credentialID.
func (s *Service) RevokeDelegationsByCredential(credentialID string) int {
	cid := strings.TrimSpace(credentialID)
	if cid == "" {
		return 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	count := 0
	for id, rec := range s.delegations {
		if rec.CredentialID == cid && rec.Status == "active" {
			rec.Status = "revoked"
			s.delegations[id] = rec
			count++
		}
	}
	s.pruneInactiveLeafTokensLocked()
	return count
}

func (s *Service) pruneInactiveLeafTokensLocked() {
	for tokHash, delID := range s.leafTokens {
		rec, exists := s.delegations[delID]
		if !exists || rec.Status != "active" {
			delete(s.leafTokens, tokHash)
		}
	}
}

func newLeafDelegationToken() (string, error) {
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", err
	}
	return "mawam_del_" + hex.EncodeToString(buf[:]), nil
}

func hashLeafToken(tok string) string {
	sum := sha256.Sum256([]byte(tok))
	return hex.EncodeToString(sum[:])
}

// ValidateDelegation verifies an active delegation ID and binds it to the caller's actor/credential.
func (s *Service) ValidateDelegation(delegationID, actorID, credentialID string) (DelegationRecord, error) {
	id := strings.TrimSpace(delegationID)
	if id == "" {
		return DelegationRecord{}, fmt.Errorf("%w: delegationId is required", ErrInvalidDelegationLineage)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.delegations[id]
	if !ok {
		return DelegationRecord{}, fmt.Errorf("%w: unknown delegationId %q", ErrInvalidDelegationLineage, id)
	}
	if rec.Status != "active" {
		return DelegationRecord{}, fmt.Errorf("%w: delegation %q is %s", ErrInvalidDelegationLineage, id, rec.Status)
	}
	if rec.ExpiresAt != nil && !s.now().Before(*rec.ExpiresAt) {
		return DelegationRecord{}, fmt.Errorf("%w: delegation %q is expired", ErrInvalidDelegationLineage, id)
	}
	if actorID != "" && rec.RootActorID != "" && rec.RootActorID != actorID {
		return DelegationRecord{}, fmt.Errorf("%w: delegation %q actor mismatch", ErrDelegationScopeViolation, id)
	}
	if rec.CredentialID != "" && credentialID != "" && rec.CredentialID != credentialID {
		return DelegationRecord{}, fmt.Errorf("%w: delegation %q credential mismatch", ErrDelegationScopeViolation, id)
	}
	return rec, nil
}

// CompleteDelegation marks an active leaf delegation as completed.
func (s *Service) CompleteDelegation(delegationID, actorID, credentialID string) (DelegationRecord, error) {
	id := strings.TrimSpace(delegationID)
	if id == "" {
		return DelegationRecord{}, fmt.Errorf("%w: delegationId is required", ErrInvalidDelegationLineage)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.delegations[id]
	if !ok {
		return DelegationRecord{}, fmt.Errorf("%w: unknown delegationId %q", ErrInvalidDelegationLineage, id)
	}
	if actorID != "" && rec.RootActorID != "" && rec.RootActorID != actorID {
		return DelegationRecord{}, fmt.Errorf("%w: delegation %q actor mismatch", ErrDelegationScopeViolation, id)
	}
	if rec.CredentialID != "" && credentialID != "" && rec.CredentialID != credentialID {
		return DelegationRecord{}, fmt.Errorf("%w: delegation %q credential mismatch", ErrDelegationScopeViolation, id)
	}
	if rec.Status == "completed" {
		return rec, nil
	}
	now := s.now()
	rec.Status = "completed"
	rec.CompletedAt = &now
	s.delegations[id] = rec
	return rec, nil
}

// ListDelegations returns delegations owned by actorID (optionally filtered by taskID), newest first.
func (s *Service) ListDelegations(actorID, taskID string) []DelegationRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]DelegationRecord, 0)
	for _, rec := range s.delegations {
		if actorID != "" && rec.RootActorID != actorID {
			continue
		}
		if taskID != "" && rec.TaskID != taskID {
			continue
		}
		out = append(out, rec)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out
}

func (s *Service) evictDelegationsLocked(_ time.Time) {
	for len(s.delegations) >= maxStoredDelegation {
		var oldestID string
		var oldestAt time.Time
		for id, rec := range s.delegations {
			if oldestID == "" || rec.CreatedAt.Before(oldestAt) {
				oldestID = id
				oldestAt = rec.CreatedAt
			}
		}
		if oldestID == "" {
			break
		}
		delete(s.delegations, oldestID)
	}
}
