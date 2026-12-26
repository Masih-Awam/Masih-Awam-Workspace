package execbroker

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

const (
	GitHubGrantTTLSeconds   = 600
	maxGitHubGrantsPerProj  = 100
)

// GitHubGrant is a server-enforced, single-use, actor- and revision-bound permission
// for an MCP agent to perform a mutating GitHub operation on a specific project.
type GitHubGrant struct {
	ID                 string     `json:"id"`
	ActorID            string     `json:"actorId"`
	CredentialID       string     `json:"credentialId,omitempty"`
	IssuedBy           string     `json:"issuedBy"`
	ProjectID          string     `json:"projectId"`
	ConnectionUserID   string     `json:"connectionUserId"`
	RepoID             int64      `json:"repoId"`
	Branch             string     `json:"branch"`
	Operation          string     `json:"operation"` // "link" | "create_branch" | "commit_push" | "pull" | "create_pr"
	ExpectedLocalRev   int64      `json:"expectedLocalRevision,omitempty"`
	ExpectedRemoteHead string     `json:"expectedRemoteHead,omitempty"`
	IssuedAt           time.Time  `json:"issuedAt"`
	ExpiresAt          time.Time  `json:"expiresAt"`
	ConsumedAt         *time.Time `json:"consumedAt,omitempty"`
	RevokedAt          *time.Time `json:"revokedAt,omitempty"`
	RevokedBy          string     `json:"revokedBy,omitempty"`
	RevokeReason       string     `json:"revokeReason,omitempty"`
}

// IssueGitHubGrantRequest requests a scoped GitHub mutation grant.
type IssueGitHubGrantRequest struct {
	ActorID            string `json:"actorId"`
	CredentialID       string `json:"credentialId,omitempty"`
	ProjectID          string `json:"projectId"`
	ConnectionUserID   string `json:"connectionUserId"`
	RepoID             int64  `json:"repoId"`
	Branch             string `json:"branch"`
	Operation          string `json:"operation"`
	ExpectedLocalRev   int64  `json:"expectedLocalRevision,omitempty"`
	ExpectedRemoteHead string `json:"expectedRemoteHead,omitempty"`
	TTLSeconds         int    `json:"ttlSeconds,omitempty"`
}

// AuthorizeGitHubGrantRequest validates an MCP agent's GitHub mutation attempt.
type AuthorizeGitHubGrantRequest struct {
	GrantID            string
	ActorID            string
	CredentialID       string
	ProjectID          string
	ConnectionUserID   string
	RepoID             int64
	Branch             string
	Operation          string
	ExpectedLocalRev   int64
	ExpectedRemoteHead string
}

// GitHubGrantStore persists and enforces scoped GitHub grants under workRoot/github-grants.json.
type GitHubGrantStore struct {
	workRoot string
	mu       sync.Mutex
	grants   map[string]*GitHubGrant
}

// NewGitHubGrantStore loads or initializes a GitHubGrantStore under workRoot.
func NewGitHubGrantStore(workRoot string) *GitHubGrantStore {
	s := &GitHubGrantStore{
		workRoot: workRoot,
		grants:   make(map[string]*GitHubGrant),
	}
	s.loadLocked()
	return s
}

func (s *GitHubGrantStore) grantsFile() string {
	return filepath.Join(s.workRoot, "grants", "github-grants.json")
}

func (s *GitHubGrantStore) loadLocked() {
	if strings.TrimSpace(s.workRoot) == "" {
		return
	}
	raw, err := os.ReadFile(s.grantsFile())
	if err != nil {
		return
	}
	var list []*GitHubGrant
	if err := json.Unmarshal(raw, &list); err != nil {
		return
	}
	for _, g := range list {
		if g != nil && g.ID != "" {
			s.grants[g.ID] = g
		}
	}
}

func (s *GitHubGrantStore) persistLocked() error {
	if strings.TrimSpace(s.workRoot) == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(s.grantsFile()), 0o750); err != nil {
		return err
	}
	list := make([]*GitHubGrant, 0, len(s.grants))
	for _, g := range s.grants {
		list = append(list, g)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].IssuedAt.After(list[j].IssuedAt) })
	raw, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	return writeGitHubGrantsAtomic(s.grantsFile(), append(raw, '\n'))
}

func writeGitHubGrantsAtomic(target string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(target), ".gh-grants-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return os.Rename(tmpName, target)
}

func validGitHubGrantOp(op string) bool {
	switch op {
	case "link", "create_branch", "commit_push", "pull", "create_pr":
		return true
	default:
		return false
	}
}

// Issue creates a single-use scoped GitHub mutation grant.
func (s *GitHubGrantStore) Issue(req IssueGitHubGrantRequest, issuedBy string) (GitHubGrant, error) {
	if strings.TrimSpace(req.ActorID) == "" || strings.TrimSpace(req.ProjectID) == "" || strings.TrimSpace(req.ConnectionUserID) == "" {
		return GitHubGrant{}, fmt.Errorf("%w: actorId, projectId, and connectionUserId are required", ErrGrantDenied)
	}
	if !validGitHubGrantOp(req.Operation) {
		return GitHubGrant{}, fmt.Errorf("%w: unsupported github grant operation %q", ErrGrantDenied, req.Operation)
	}
	if strings.TrimSpace(req.Branch) == "" {
		return GitHubGrant{}, fmt.Errorf("%w: branch is required", ErrGrantDenied)
	}
	ttl := req.TTLSeconds
	if ttl <= 0 || ttl > 3600 {
		ttl = GitHubGrantTTLSeconds
	}
	now := time.Now().UTC()
	g := &GitHubGrant{
		ID:                 "ghg-" + uuid.NewString()[:12],
		ActorID:            strings.TrimSpace(req.ActorID),
		CredentialID:       strings.TrimSpace(req.CredentialID),
		IssuedBy:           issuedBy,
		ProjectID:          req.ProjectID,
		ConnectionUserID:   req.ConnectionUserID,
		RepoID:             req.RepoID,
		Branch:             strings.TrimSpace(req.Branch),
		Operation:          req.Operation,
		ExpectedLocalRev:   req.ExpectedLocalRev,
		ExpectedRemoteHead: strings.TrimSpace(req.ExpectedRemoteHead),
		IssuedAt:           now,
		ExpiresAt:          now.Add(time.Duration(ttl) * time.Second),
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.grants[g.ID] = g
	s.pruneProjectLocked(req.ProjectID)
	if err := s.persistLocked(); err != nil {
		return GitHubGrant{}, err
	}
	return *g, nil
}

// AuthorizeAndConsume validates every binding on a GitHub grant and consumes it atomically.
func (s *GitHubGrantStore) AuthorizeAndConsume(req AuthorizeGitHubGrantRequest) (GitHubGrant, error) {
	if strings.TrimSpace(req.GrantID) == "" {
		return GitHubGrant{}, fmt.Errorf("%w: grantId is required", ErrGrantDenied)
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	g, ok := s.grants[req.GrantID]
	if !ok {
		return GitHubGrant{}, fmt.Errorf("%w: unknown grant", ErrGrantDenied)
	}
	if g.RevokedAt != nil {
		return GitHubGrant{}, ErrGrantRevoked
	}
	now := time.Now().UTC()
	if !now.Before(g.ExpiresAt) {
		return GitHubGrant{}, ErrGrantExpired
	}
	if g.ConsumedAt != nil {
		return GitHubGrant{}, fmt.Errorf("%w: grant already consumed", ErrGrantDenied)
	}
	if g.ProjectID != req.ProjectID || g.ConnectionUserID != req.ConnectionUserID || g.ActorID != req.ActorID {
		return GitHubGrant{}, fmt.Errorf("%w: grant actor or project mismatch", ErrGrantDenied)
	}
	if g.CredentialID != "" && g.CredentialID != req.CredentialID {
		return GitHubGrant{}, fmt.Errorf("%w: grant credential mismatch", ErrGrantDenied)
	}
	if g.Operation != req.Operation {
		return GitHubGrant{}, fmt.Errorf("%w: grant operation mismatch", ErrGrantDenied)
	}
	if g.RepoID != 0 && req.RepoID != 0 && g.RepoID != req.RepoID {
		return GitHubGrant{}, fmt.Errorf("%w: grant repository mismatch", ErrGrantDenied)
	}
	if g.Branch != req.Branch {
		return GitHubGrant{}, fmt.Errorf("%w: grant branch mismatch", ErrGrantDenied)
	}
	if g.ExpectedLocalRev > 0 && req.ExpectedLocalRev != g.ExpectedLocalRev {
		return GitHubGrant{}, fmt.Errorf("%w: grant local revision mismatch", ErrGrantDenied)
	}
	if g.ExpectedRemoteHead != "" && req.ExpectedRemoteHead != g.ExpectedRemoteHead {
		return GitHubGrant{}, fmt.Errorf("%w: grant remote head mismatch", ErrGrantDenied)
	}

	g.ConsumedAt = &now
	if err := s.persistLocked(); err != nil {
		return GitHubGrant{}, err
	}
	return *g, nil
}

// ListByProject returns recent GitHub grants for projectID.
func (s *GitHubGrantStore) ListByProject(projectID string) []GitHubGrant {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]GitHubGrant, 0)
	for _, g := range s.grants {
		if g.ProjectID == projectID {
			out = append(out, *g)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].IssuedAt.After(out[j].IssuedAt) })
	return out
}

// Revoke revokes grantID for projectID.
func (s *GitHubGrantStore) Revoke(projectID, grantID, revokedBy, reason string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	g, ok := s.grants[grantID]
	if !ok || g.ProjectID != projectID {
		return fmt.Errorf("%w: grant not found", ErrGrantDenied)
	}
	if g.RevokedAt == nil {
		now := time.Now().UTC()
		g.RevokedAt = &now
		g.RevokedBy = revokedBy
		g.RevokeReason = reason
		return s.persistLocked()
	}
	return nil
}

func (s *GitHubGrantStore) pruneProjectLocked(projectID string) {
	var items []*GitHubGrant
	for _, g := range s.grants {
		if g.ProjectID == projectID {
			items = append(items, g)
		}
	}
	if len(items) <= maxGitHubGrantsPerProj {
		return
	}
	sort.Slice(items, func(i, j int) bool { return items[i].IssuedAt.After(items[j].IssuedAt) })
	for _, old := range items[maxGitHubGrantsPerProj:] {
		delete(s.grants, old.ID)
	}
}
