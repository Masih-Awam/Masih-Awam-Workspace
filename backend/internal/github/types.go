package github

import (
	"context"
	"errors"
	"fmt"
	"time"
)

const (
	MaxFiles         = 2000
	MaxFileBytes     = 1 << 20  // 1 MiB per file
	MaxTotalBytes    = 50 << 20 // 50 MiB total snapshot
	MaxResponseBytes = 16 << 20 // 16 MiB bounded HTTP response
	MaxReposPerPage  = 100
)

var (
	ErrUnconfigured        = errors.New("github app is not configured")
	ErrNotConnected        = errors.New("github account is not connected")
	ErrUnauthorized        = errors.New("github authentication expired or revoked")
	ErrForbidden           = errors.New("github permission denied")
	ErrNotFound            = errors.New("github resource not found")
	ErrConflict            = errors.New("github remote head conflict")
	ErrRateLimited         = errors.New("github api rate limit exceeded")
	ErrProtectedBranch     = errors.New("github branch is protected")
	ErrEmptyRepo           = errors.New("github repository is empty")
	ErrTruncatedTree       = errors.New("github repository tree is truncated and exceeds workspace limits")
	ErrUnsupportedEntry    = errors.New("github repository contains unsupported tree entry")
	ErrDirtyLocal          = errors.New("local workspace has unsaved or uncommitted changes")
	ErrDiverged            = errors.New("local and remote histories have diverged")
	ErrInvalidBundle       = errors.New("repository does not contain a valid workspace low-code bundle")
	ErrPolicyBlocked       = errors.New("file blocked by workspace export policy")
	ErrInvalidInput        = errors.New("invalid github request")
	ErrAccountMismatch     = errors.New("github account does not match project binding")
	ErrRepoIdentityChanged = errors.New("github repository identity changed")
	ErrBootstrapPartial    = errors.New("github empty repository bootstrap partially succeeded")
)

// PartialBootstrapError reports that an initial empty-repo commit succeeded at CommitSHA
// before a subsequent multi-file GraphQL commit failed.
type PartialBootstrapError struct {
	CommitSHA        string
	BootstrappedPath string
	Err              error
}

func (e *PartialBootstrapError) Error() string {
	return fmt.Sprintf("empty repository bootstrap committed %s at %s, but remaining commit failed: %v", e.BootstrappedPath, e.CommitSHA, e.Err)
}

func (e *PartialBootstrapError) Unwrap() error { return ErrBootstrapPartial }

// ProviderError wraps a GitHub API failure with HTTP status, actionable code, and sanitized message.
type ProviderError struct {
	Sentinel   error
	StatusCode int
	Code       string
	Message    string
	RetryAfter int
}

func (e *ProviderError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	if e.Sentinel != nil {
		return e.Sentinel.Error()
	}
	return "github provider error"
}

func (e *ProviderError) Unwrap() error { return e.Sentinel }

// AuthTransaction stores single-use PKCE/CSRF parameters for an in-flight OAuth flow.
type AuthTransaction struct {
	TxID        string    `json:"txId"`
	State       string    `json:"state"`
	Verifier    string    `json:"verifier"`
	UserID      string    `json:"userId"`
	SessionHash string    `json:"sessionHash"`
	ReturnTo    string    `json:"returnTo"`
	ExpiresAt   time.Time `json:"expiresAt"`
}

// OAuthTokens holds tokens returned by GitHub OAuth endpoints. Internal use only; never serialize to API responses.
type OAuthTokens struct {
	AccessToken           string
	TokenType             string
	Scope                 string
	ExpiresIn             int64
	RefreshToken          string
	RefreshTokenExpiresIn int64
}

// UserProfile represents the authenticated GitHub user identity.
type UserProfile struct {
	ID        int64  `json:"id"`
	Login     string `json:"login"`
	Name      string `json:"name,omitempty"`
	AvatarURL string `json:"avatarUrl,omitempty"`
}

// Installation describes a GitHub App installation accessible to the user.
type Installation struct {
	ID          int64  `json:"id"`
	AccountType string `json:"accountType"` // "User" | "Organization"
	Account     string `json:"account"`
	AvatarURL   string `json:"avatarUrl,omitempty"`
	HTMLURL     string `json:"htmlUrl,omitempty"`
	RepoSelect  string `json:"repositorySelection,omitempty"`
}

// Repository describes an accessible GitHub repository.
type Repository struct {
	ID            int64  `json:"id"`
	NodeID        string `json:"nodeId,omitempty"`
	Owner         string `json:"owner"`
	OwnerType     string `json:"ownerType,omitempty"`
	Name          string `json:"name"`
	FullName      string `json:"fullName"`
	Description   string `json:"description,omitempty"`
	Private       bool   `json:"private"`
	Archived      bool   `json:"archived"`
	DefaultBranch string `json:"defaultBranch"`
	HTMLURL       string `json:"htmlUrl"`
	Installation  int64  `json:"installationId,omitempty"`
	CanPush       bool   `json:"canPush"`
	CanAdmin      bool   `json:"canAdmin"`
}

// Branch describes a repository branch and its head commit SHA.
type Branch struct {
	Name      string `json:"name"`
	CommitSHA string `json:"commitSha"`
	Protected bool   `json:"protected"`
}

// CreateRepoRequest configures repository creation under a user or organization.
type CreateRepoRequest struct {
	InstallationID int64  `json:"installationId,omitempty"`
	Owner          string `json:"owner,omitempty"`
	OwnerType      string `json:"ownerType,omitempty"` // "user" | "org"
	Name           string `json:"name"`
	Description    string `json:"description,omitempty"`
	Private        *bool  `json:"private,omitempty"`
	Branch         string `json:"branch,omitempty"`
}

// CreatePRRequest configures pull request creation.
type CreatePRRequest struct {
	Title          string `json:"title"`
	Body           string `json:"body,omitempty"`
	Head           string `json:"head"`
	Base           string `json:"base"`
	ExpectedRepoID int64  `json:"expectedRepoId,omitempty"`
}

// PullRequest represents a created GitHub pull request.
type PullRequest struct {
	Number  int    `json:"number"`
	Title   string `json:"title"`
	HTMLURL string `json:"htmlUrl"`
	State   string `json:"state"`
	Head    string `json:"head"`
	Base    string `json:"base"`
}

// SnapshotFile holds a validated, bounded file fetched from a pinned GitHub commit.
type SnapshotFile struct {
	Path       string `json:"path"`
	Content    []byte `json:"-"`
	Size       int64  `json:"size"`
	SHA256     string `json:"sha256"`
	Binary     bool   `json:"binary"`
	Executable bool   `json:"executable,omitempty"`
}

// SnapshotWarning reports a non-fatal skipped/flagged or policy-blocked entry during snapshot inspection.
type SnapshotWarning struct {
	Path            string `json:"path"`
	Reason          string `json:"reason"`
	Category        string `json:"category,omitempty"`        // "blocked_path" | "secret" | "portability"
	Severity        string `json:"severity,omitempty"`        // "block" | "warn" | "info"
	Line            int    `json:"line,omitempty"`            // 1-indexed line number where known
	RedactedSnippet string `json:"redactedSnippet,omitempty"` // redacted match only, never raw secret
	Scope           string `json:"scope,omitempty"`           // "outgoing" | "unchanged"
}

// Snapshot represents a complete, bounded repository tree at a pinned commit SHA.
type Snapshot struct {
	CommitSHA   string            `json:"commitSha"`
	Files       []SnapshotFile    `json:"files"`
	Warnings    []SnapshotWarning `json:"warnings,omitempty"`
	Unsupported []SnapshotWarning `json:"unsupported,omitempty"`
	TotalBytes  int64             `json:"totalBytes"`
}

// CommitFileChange represents a file addition/update for an atomic commit.
type CommitFileChange struct {
	Path    string
	Content []byte
}

// CommitResult reports the resulting commit SHA and URL from a remote commit.
type CommitResult struct {
	CommitSHA     string `json:"commitSha"`
	HTMLURL       string `json:"htmlUrl,omitempty"`
	LocalRevision int64  `json:"localRevision,omitempty"`
}

// AuthorizedTarget describes the resolved, verified target passed to an in-lock authorization callback.
type AuthorizedTarget struct {
	GitHubUserID   int64
	InstallationID int64
	RepoID         int64
	Branch         string
	BaseBranch     string
	LocalRev       int64
	RemoteHead     string
	IsEmptyRemote  bool
	IssueNumber    int
}

// AuthorizeTargetFunc validates and consumes a scoped grant inside the project operation lock
// against the actual resolved GitHub target.
type AuthorizeTargetFunc func(AuthorizedTarget) error

// Provider defines the outbound GitHub API contract (implemented by Client and fake transports in tests).
type Provider interface {
	StartAuth(userID, returnTo string) (AuthTransaction, string, error)
	ExchangeCode(ctx context.Context, code, codeVerifier, redirectURI string) (OAuthTokens, error)
	RefreshToken(ctx context.Context, refreshToken string) (OAuthTokens, error)
	RevokeToken(ctx context.Context, accessToken string) error
	GetAuthenticatedUser(ctx context.Context, accessToken string) (UserProfile, error)
	ListInstallations(ctx context.Context, accessToken string, page, perPage int) ([]Installation, int, error)
	ListInstallationRepos(ctx context.Context, accessToken string, installationID int64, page, perPage int) ([]Repository, int, error)
	GetRepo(ctx context.Context, accessToken, owner, repo string) (Repository, error)
	CreateUserRepo(ctx context.Context, accessToken string, req CreateRepoRequest) (Repository, error)
	CreateOrgRepo(ctx context.Context, accessToken, org string, req CreateRepoRequest) (Repository, error)
	ListBranches(ctx context.Context, accessToken, owner, repo string, page, perPage int) ([]Branch, error)
	GetBranchHead(ctx context.Context, accessToken, owner, repo, branch string) (string, error)
	CreateBranch(ctx context.Context, accessToken, owner, repo, newBranch, fromSHA string) (Branch, error)
	CreatePullRequest(ctx context.Context, accessToken, owner, repo string, req CreatePRRequest) (PullRequest, error)
	FetchSnapshot(ctx context.Context, accessToken, owner, repo, commitSHA string) (Snapshot, error)
	CommitOnBranch(ctx context.Context, accessToken, owner, repo, branch, expectedHeadOid, message string, additions []CommitFileChange, deletions []string) (CommitResult, error)
}

// TreeEntryMeta describes a single blob entry in a Git tree without its downloaded content.
type TreeEntryMeta struct {
	Path       string
	SHA        string
	Size       int64
	Executable bool
}

// TreeSnapshot holds validated tree entries and warnings from a single recursive Git tree fetch.
type TreeSnapshot struct {
	CommitSHA   string
	Entries     map[string]TreeEntryMeta
	Warnings    []SnapshotWarning
	Unsupported []SnapshotWarning
}

// TreeMetadataProvider is optionally implemented by providers that support single-request
// recursive tree metadata lookups and targeted single-blob fetches.
type TreeMetadataProvider interface {
	FetchTreeEntries(ctx context.Context, accessToken, owner, repo, commitSHA string) (TreeSnapshot, error)
	FetchBlob(ctx context.Context, accessToken, owner, repo, sha string) ([]byte, error)
}
