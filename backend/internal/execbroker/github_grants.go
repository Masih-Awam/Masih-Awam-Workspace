package execbroker

import (
	"encoding/json"
	"errors"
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
	GitHubGrantTTLSeconds  = 600
	maxGitHubGrantsPerProj = 100
)

// GitHubGrant is a server-enforced, single-use, actor- and revision-bound permission
// for an MCP agent to perform a mutating GitHub operation on a specific project.
type GitHubGrant struct {
	ID                 string     `json:"id"`
	ActorID            string     `json:"actorId"`
	CredentialID       string     `json:"credentialId"`
	IssuedBy           string     `json:"issuedBy"`
	ProjectID          string     `json:"projectId"`
	ConnectionUserID   string     `json:"connectionUserId"`
	GitHubUserID       int64      `json:"githubUserId"`
	InstallationID     int64      `json:"installationId"`
	RepoID             int64      `json:"repoId"`
	Branch             string     `json:"branch"`
	BaseBranch         string     `json:"baseBranch,omitempty"`
	Operation          string     `json:"operation"` // "link" | "create_branch" | "commit_push" | "pull" | "create_pr" | "ensure_dev_branch" | "issue_*"
	IssueNumber        int        `json:"issueNumber,omitempty"`
	ExpectedLocalRev   int64      `json:"expectedLocalRevision,omitempty"`
	ExpectedRemoteHead string     `json:"expectedRemoteHead,omitempty"`
	ExpectEmptyRemote  bool       `json:"expectEmptyRemote,omitempty"`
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
	CredentialID       string `json:"credentialId"`
	ProjectID          string `json:"projectId"`
	ConnectionUserID   string `json:"connectionUserId"`
	GitHubUserID       int64  `json:"githubUserId"`
	InstallationID     int64  `json:"installationId"`
	RepoID             int64  `json:"repoId"`
	Branch             string `json:"branch"`
	BaseBranch         string `json:"baseBranch,omitempty"`
	Operation          string `json:"operation"`
	IssueNumber        int    `json:"issueNumber,omitempty"`
	ExpectedLocalRev   int64  `json:"expectedLocalRevision,omitempty"`
	ExpectedRemoteHead string `json:"expectedRemoteHead,omitempty"`
	ExpectEmptyRemote  bool   `json:"expectEmptyRemote,omitempty"`
	TTLSeconds         int    `json:"ttlSeconds,omitempty"`
}

// AuthorizeGitHubGrantRequest validates an MCP agent's GitHub mutation attempt.
type AuthorizeGitHubGrantRequest struct {
	GrantID            string
	ActorID            string
	CredentialID       string
	ProjectID          string
	ConnectionUserID   string
	GitHubUserID       int64
	InstallationID     int64
	RepoID             int64
	Branch             string
	BaseBranch         string
	Operation          string
	IssueNumber        int
	ExpectedLocalRev   int64
	ExpectedRemoteHead string
	ExpectEmptyRemote  bool
}

type githubGrantAuditEntry struct {
	Timestamp time.Time `json:"timestamp"`
	Action    string    `json:"action"`
	GrantID   string    `json:"grantId"`
	ProjectID string    `json:"projectId"`
	ActorID   string    `json:"actorId"`
	Operation string    `json:"operation"`
	Reason    string    `json:"reason,omitempty"`
}

// GitHubGrantStore persists and enforces scoped GitHub grants under workRoot/grants/github-grants.json.
type GitHubGrantStore struct {
	workRoot string
	mu       sync.Mutex
	grants   map[string]*GitHubGrant
	loadErr  error
}

type githubGrantTombstone struct {
	GrantID      string     `json:"grantId"`
	ConsumedAt   *time.Time `json:"consumedAt,omitempty"`
	RevokedAt    *time.Time `json:"revokedAt,omitempty"`
	RevokedBy    string     `json:"revokedBy,omitempty"`
	RevokeReason string     `json:"revokeReason,omitempty"`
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

func (s *GitHubGrantStore) auditFile() string {
	return filepath.Join(s.workRoot, "grants", "github-grants-audit.jsonl")
}

func (s *GitHubGrantStore) tombstoneFile() string {
	return filepath.Join(s.workRoot, "grants", "github-grants-tombstones.jsonl")
}

func (s *GitHubGrantStore) dirtySentinelFile() string {
	return filepath.Join(s.workRoot, "grants", ".github-grants-dirty")
}

func (s *GitHubGrantStore) appendTombstoneLocked(tb githubGrantTombstone) error {
	if err := os.MkdirAll(filepath.Dir(s.tombstoneFile()), 0o750); err != nil {
		return err
	}
	line, err := json.Marshal(tb)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(s.tombstoneFile(), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(append(line, '\n')); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

func (s *GitHubGrantStore) markDirtyLocked(err error) {
	_ = os.MkdirAll(filepath.Dir(s.dirtySentinelFile()), 0o750)
	_ = os.WriteFile(s.dirtySentinelFile(), []byte("github-grant-persistence-failed\n"), 0o600)
	s.loadErr = fmt.Errorf("%w: github grant persistence failed: %v", ErrCorruptGrantStore, err)
}

func (s *GitHubGrantStore) loadLocked() {
	if strings.TrimSpace(s.workRoot) == "" {
		return
	}
	if _, err := os.Stat(s.dirtySentinelFile()); err == nil {
		s.loadErr = fmt.Errorf("%w: unresolved persistence-failure sentinel present", ErrCorruptGrantStore)
		return
	}
	raw, err := os.ReadFile(s.grantsFile())
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			s.loadErr = fmt.Errorf("%w: %v", ErrCorruptGrantStore, err)
		}
		return
	}
	var list []*GitHubGrant
	if err := json.Unmarshal(raw, &list); err != nil {
		s.loadErr = fmt.Errorf("%w: %v", ErrCorruptGrantStore, err)
		return
	}
	for _, g := range list {
		if g != nil && g.ID != "" {
			s.grants[g.ID] = g
		}
	}
	tbRaw, tbErr := os.ReadFile(s.tombstoneFile())
	if tbErr != nil && !errors.Is(tbErr, os.ErrNotExist) {
		s.loadErr = fmt.Errorf("%w: %v", ErrCorruptGrantStore, tbErr)
		return
	}
	for _, line := range strings.Split(strings.TrimSpace(string(tbRaw)), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var tb githubGrantTombstone
		if err := json.Unmarshal([]byte(line), &tb); err != nil || strings.TrimSpace(tb.GrantID) == "" {
			s.loadErr = fmt.Errorf("%w: corrupt github grant tombstone log", ErrCorruptGrantStore)
			return
		}
		g, ok := s.grants[tb.GrantID]
		if !ok {
			continue
		}
		if tb.ConsumedAt != nil && g.ConsumedAt == nil {
			ts := *tb.ConsumedAt
			g.ConsumedAt = &ts
		}
		if tb.RevokedAt != nil && g.RevokedAt == nil {
			ts := *tb.RevokedAt
			g.RevokedAt = &ts
			g.RevokedBy = tb.RevokedBy
			g.RevokeReason = tb.RevokeReason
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

func (s *GitHubGrantStore) appendAuditLocked(action string, g *GitHubGrant, reason string) {
	if strings.TrimSpace(s.workRoot) == "" || g == nil {
		return
	}
	_ = os.MkdirAll(filepath.Dir(s.auditFile()), 0o750)
	line, err := json.Marshal(githubGrantAuditEntry{
		Timestamp: time.Now().UTC(),
		Action:    action,
		GrantID:   g.ID,
		ProjectID: g.ProjectID,
		ActorID:   g.ActorID,
		Operation: g.Operation,
		Reason:    reason,
	})
	if err != nil {
		return
	}
	if f, err := os.OpenFile(s.auditFile(), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600); err == nil {
		_, _ = f.Write(append(line, '\n'))
		_ = f.Sync()
		_ = f.Close()
	}
}

func syncDirPath(dir string) {
	if d, err := os.Open(dir); err == nil {
		_ = d.Sync()
		_ = d.Close()
	}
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
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, target); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	syncDirPath(filepath.Dir(target))
	return nil
}

func validGitHubGrantOp(op string) bool {
	switch op {
	case "link", "create_branch", "commit_push", "pull", "create_pr",
		"switch_branch", "stage", "unstage", "commit_local", "push_pending",
		"delete_branch", "revert_commit", "import_repo", "issue_comment", "pr_review",
		"ensure_dev_branch", "issue_create", "issue_update", "issue_close", "issue_reopen", "issue_comment_edit":
		return true
	default:
		return false
	}
}

// Issue creates a single-use, strictly bound GitHub mutation grant.
func (s *GitHubGrantStore) Issue(req IssueGitHubGrantRequest, issuedBy string) (GitHubGrant, error) {
	if strings.TrimSpace(req.ActorID) == "" || strings.TrimSpace(req.CredentialID) == "" || strings.TrimSpace(req.ProjectID) == "" || strings.TrimSpace(req.ConnectionUserID) == "" {
		return GitHubGrant{}, fmt.Errorf("%w: actorId, credentialId, projectId, and connectionUserId are required", ErrGrantDenied)
	}
	if req.GitHubUserID <= 0 || req.InstallationID <= 0 || req.RepoID <= 0 || strings.TrimSpace(req.Branch) == "" {
		return GitHubGrant{}, fmt.Errorf("%w: githubUserId, installationId, repoId, and branch are required", ErrGrantDenied)
	}
	if !validGitHubGrantOp(req.Operation) {
		return GitHubGrant{}, fmt.Errorf("%w: unsupported github grant operation %q", ErrGrantDenied, req.Operation)
	}
	if (req.Operation == "create_branch" || req.Operation == "create_pr" || req.Operation == "ensure_dev_branch") && strings.TrimSpace(req.BaseBranch) == "" {
		return GitHubGrant{}, fmt.Errorf("%w: baseBranch is required for %s", ErrGrantDenied, req.Operation)
	}
	if req.Operation == "commit_push" || req.Operation == "pull" || req.Operation == "switch_branch" || req.Operation == "push_pending" || req.Operation == "revert_commit" {
		if req.ExpectedLocalRev <= 0 || (strings.TrimSpace(req.ExpectedRemoteHead) == "" && !req.ExpectEmptyRemote) {
			return GitHubGrant{}, fmt.Errorf("%w: expectedLocalRevision and expectedRemoteHead (or expectEmptyRemote) are required for %s", ErrGrantDenied, req.Operation)
		}
	}
	if req.Operation == "delete_branch" && strings.TrimSpace(req.ExpectedRemoteHead) == "" {
		return GitHubGrant{}, fmt.Errorf("%w: expectedRemoteHead is required for delete_branch", ErrGrantDenied)
	}
	if (req.Operation == "stage" || req.Operation == "unstage" || req.Operation == "commit_local") && req.ExpectedLocalRev <= 0 {
		return GitHubGrant{}, fmt.Errorf("%w: expectedLocalRevision is required for %s", ErrGrantDenied, req.Operation)
	}
	if (req.Operation == "issue_update" || req.Operation == "issue_close" || req.Operation == "issue_reopen" || req.Operation == "issue_comment_edit") && req.IssueNumber <= 0 {
		return GitHubGrant{}, fmt.Errorf("%w: issueNumber > 0 is required for %s", ErrGrantDenied, req.Operation)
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
		GitHubUserID:       req.GitHubUserID,
		InstallationID:     req.InstallationID,
		RepoID:             req.RepoID,
		Branch:             strings.TrimSpace(req.Branch),
		BaseBranch:         strings.TrimSpace(req.BaseBranch),
		Operation:          req.Operation,
		IssueNumber:        req.IssueNumber,
		ExpectedLocalRev:   req.ExpectedLocalRev,
		ExpectedRemoteHead: strings.TrimSpace(req.ExpectedRemoteHead),
		ExpectEmptyRemote:  req.ExpectEmptyRemote,
		IssuedAt:           now,
		ExpiresAt:          now.Add(time.Duration(ttl) * time.Second),
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.loadErr != nil {
		return GitHubGrant{}, s.loadErr
	}
	s.grants[g.ID] = g
	s.pruneProjectLocked(req.ProjectID)
	if err := s.persistLocked(); err != nil {
		delete(s.grants, g.ID)
		s.markDirtyLocked(err)
		return GitHubGrant{}, err
	}
	s.appendAuditLocked("issued", g, "")
	return *g, nil
}

// AuthorizeAndConsume validates every strict binding on a GitHub grant and consumes it atomically.
func (s *GitHubGrantStore) AuthorizeAndConsume(req AuthorizeGitHubGrantRequest) (GitHubGrant, error) {
	if strings.TrimSpace(req.GrantID) == "" {
		return GitHubGrant{}, fmt.Errorf("%w: grantId is required", ErrGrantDenied)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.loadErr != nil {
		return GitHubGrant{}, s.loadErr
	}

	g, ok := s.grants[req.GrantID]
	if !ok {
		return GitHubGrant{}, fmt.Errorf("%w: unknown grant", ErrGrantDenied)
	}
	if g.RevokedAt != nil {
		s.appendAuditLocked("denied", g, "revoked")
		return GitHubGrant{}, ErrGrantRevoked
	}
	now := time.Now().UTC()
	if !now.Before(g.ExpiresAt) {
		s.appendAuditLocked("denied", g, "expired")
		return GitHubGrant{}, ErrGrantExpired
	}
	if g.ConsumedAt != nil {
		s.appendAuditLocked("denied", g, "already_consumed")
		return GitHubGrant{}, fmt.Errorf("%w: grant already consumed", ErrGrantDenied)
	}
	if g.ProjectID != req.ProjectID || g.ConnectionUserID != req.ConnectionUserID || g.ActorID != req.ActorID || g.CredentialID != req.CredentialID {
		s.appendAuditLocked("denied", g, "actor_credential_or_project_mismatch")
		return GitHubGrant{}, fmt.Errorf("%w: grant actor, credential, or project mismatch", ErrGrantDenied)
	}
	if g.GitHubUserID != req.GitHubUserID || g.InstallationID != req.InstallationID || g.RepoID != req.RepoID || g.Branch != req.Branch || g.Operation != req.Operation {
		s.appendAuditLocked("denied", g, "target_identity_mismatch")
		return GitHubGrant{}, fmt.Errorf("%w: grant GitHub account, installation, repository, branch, or operation mismatch", ErrGrantDenied)
	}
	if (g.Operation == "create_branch" || g.Operation == "create_pr" || g.Operation == "ensure_dev_branch") && g.BaseBranch != req.BaseBranch {
		s.appendAuditLocked("denied", g, "base_branch_mismatch")
		return GitHubGrant{}, fmt.Errorf("%w: grant base branch mismatch", ErrGrantDenied)
	}
	if g.Operation == "commit_push" || g.Operation == "pull" || g.Operation == "switch_branch" || g.Operation == "push_pending" || g.Operation == "revert_commit" {
		if req.ExpectedLocalRev != g.ExpectedLocalRev {
			s.appendAuditLocked("denied", g, "local_revision_mismatch")
			return GitHubGrant{}, fmt.Errorf("%w: grant local revision mismatch", ErrGrantDenied)
		}
		if g.ExpectEmptyRemote != req.ExpectEmptyRemote || (!g.ExpectEmptyRemote && req.ExpectedRemoteHead != g.ExpectedRemoteHead) {
			s.appendAuditLocked("denied", g, "remote_head_mismatch")
			return GitHubGrant{}, fmt.Errorf("%w: grant remote head mismatch", ErrGrantDenied)
		}
	}
	if g.Operation == "delete_branch" && req.ExpectedRemoteHead != g.ExpectedRemoteHead {
		s.appendAuditLocked("denied", g, "remote_head_mismatch")
		return GitHubGrant{}, fmt.Errorf("%w: grant remote head mismatch", ErrGrantDenied)
	}
	if (g.Operation == "stage" || g.Operation == "unstage" || g.Operation == "commit_local") && req.ExpectedLocalRev != g.ExpectedLocalRev {
		s.appendAuditLocked("denied", g, "local_revision_mismatch")
		return GitHubGrant{}, fmt.Errorf("%w: grant local revision mismatch", ErrGrantDenied)
	}
	if g.Operation == "issue_update" || g.Operation == "issue_close" || g.Operation == "issue_reopen" || g.Operation == "issue_comment_edit" || (g.Operation == "issue_comment" && g.IssueNumber > 0) {
		if req.IssueNumber <= 0 || req.IssueNumber != g.IssueNumber {
			s.appendAuditLocked("denied", g, "issue_number_mismatch")
			return GitHubGrant{}, fmt.Errorf("%w: grant issue number mismatch", ErrGrantDenied)
		}
	}

	g.ConsumedAt = &now
	var persistErr error
	if err := s.appendTombstoneLocked(githubGrantTombstone{GrantID: g.ID, ConsumedAt: &now}); err != nil {
		persistErr = err
	}
	if err := s.persistLocked(); err != nil && persistErr == nil {
		persistErr = err
	}
	if persistErr != nil {
		s.markDirtyLocked(persistErr)
		return GitHubGrant{}, persistErr
	}
	s.appendAuditLocked("consumed", g, "")
	return *g, nil
}

// ListByProject returns recent GitHub grants for projectID.
func (s *GitHubGrantStore) ListByProject(projectID string) []GitHubGrant {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]GitHubGrant, 0)
	if s.loadErr != nil {
		return out
	}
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
	if s.loadErr != nil {
		return s.loadErr
	}
	g, ok := s.grants[grantID]
	if !ok || g.ProjectID != projectID {
		return fmt.Errorf("%w: grant not found", ErrGrantDenied)
	}
	if g.RevokedAt == nil {
		now := time.Now().UTC()
		g.RevokedAt = &now
		g.RevokedBy = revokedBy
		g.RevokeReason = reason
		var persistErr error
		if err := s.appendTombstoneLocked(githubGrantTombstone{
			GrantID: g.ID, RevokedAt: &now, RevokedBy: revokedBy, RevokeReason: reason,
		}); err != nil {
			persistErr = err
		}
		if err := s.persistLocked(); err != nil && persistErr == nil {
			persistErr = err
		}
		if persistErr != nil {
			s.markDirtyLocked(persistErr)
			return persistErr
		}
		s.appendAuditLocked("revoked", g, reason)
	}
	return nil
}

// RevokeByUser revokes all active grants for userID (e.g., on GitHub disconnect or account switch).
func (s *GitHubGrantStore) RevokeByUser(userID, reason string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.loadErr != nil {
		return
	}
	now := time.Now().UTC()
	changed := false
	var persistErr error
	for _, g := range s.grants {
		if g.ConnectionUserID == userID && g.RevokedAt == nil && g.ConsumedAt == nil {
			g.RevokedAt = &now
			g.RevokedBy = "system"
			g.RevokeReason = reason
			if err := s.appendTombstoneLocked(githubGrantTombstone{
				GrantID: g.ID, RevokedAt: &now, RevokedBy: "system", RevokeReason: reason,
			}); err != nil && persistErr == nil {
				persistErr = err
			}
			s.appendAuditLocked("revoked", g, reason)
			changed = true
		}
	}
	if changed {
		if err := s.persistLocked(); err != nil && persistErr == nil {
			persistErr = err
		}
		if persistErr != nil {
			s.markDirtyLocked(persistErr)
		}
	}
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
