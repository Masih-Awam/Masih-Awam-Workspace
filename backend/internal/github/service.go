package github

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/config"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
)

// ProjectStore defines the project persistence operations used by the GitHub sync service.
type ProjectStore interface {
	ListProjects(ctx context.Context) ([]domain.Project, error)
	ProjectByID(ctx context.Context, id string) (*domain.Project, error)
	CreateProject(ctx context.Context, p *domain.Project) error
	SaveProject(ctx context.Context, p *domain.Project) error
	DeleteProject(ctx context.Context, id string) error
}

type atomicProjectStore interface {
	SaveProjectWithRevision(ctx context.Context, p domain.Project, expectedVersion *int64) (domain.Project, int64, error)
}

// ConnectionStatusDTO is the non-secret GitHub connection summary returned to the UI and MCP.
type ConnectionStatusDTO struct {
	Configured bool         `json:"configured"`
	Connected  bool         `json:"connected"`
	Status     string       `json:"status"` // "unconfigured" | "disconnected" | "connected" | "expired" | "revoked"
	AppSlug    string       `json:"appSlug,omitempty"`
	InstallURL string       `json:"installUrl,omitempty"`
	User       *UserProfile `json:"user,omitempty"`
}

// ImportRepoRequest configures creating a new Workspace project from a GitHub repository.
type ImportRepoRequest struct {
	InstallationID int64  `json:"installationId"`
	Owner          string `json:"owner"`
	Repo           string `json:"repo"`
	Branch         string `json:"branch,omitempty"`
	AuthoringMode  string `json:"authoringMode"` // "highcode" | "lowcode"
	ProjectName    string `json:"projectName,omitempty"`
	Kind           string `json:"kind,omitempty"`
	StackID        string `json:"stackId,omitempty"`
}

// ImportRepoResult summarizes the created project and its initial GitHub binding.
type ImportRepoResult struct {
	Project     domain.Project              `json:"project"`
	Binding     domain.GitHubProjectBinding `json:"binding"`
	CommitSHA   string                      `json:"commitSha"`
	LocalRev    int64                       `json:"localRevision"`
	Warnings    []SnapshotWarning           `json:"warnings,omitempty"`
	Unsupported []SnapshotWarning           `json:"unsupported,omitempty"`
}

// LinkProjectRequest binds an existing Workspace project to a GitHub repository and branch.
type LinkProjectRequest struct {
	InstallationID   int64  `json:"installationId"`
	Owner            string `json:"owner"`
	Repo             string `json:"repo"`
	Branch           string `json:"branch,omitempty"`
	IncludeGenerated bool   `json:"includeGenerated,omitempty"`
}

// CreateRepoResult returns the created repository and whether auto-linking succeeded.
type CreateRepoResult struct {
	Repository Repository                   `json:"repository"`
	Linked     bool                         `json:"linked"`
	Binding    *domain.GitHubProjectBinding `json:"binding,omitempty"`
	Warning    string                       `json:"warning,omitempty"`
}

// Service coordinates per-user GitHub OAuth connections, repository discovery/creation/import,
// and shared Low-Code / High-Code source control synchronization.
type Service struct {
	cfg         config.GitHubConfig
	provider    Provider
	repo        *store.Repo
	projects    ProjectStore
	sourceFiles *sourcefiles.Service
	projectsDir string
	sealKey     [32]byte
	now         func() time.Time

	refreshLocks sync.Map // userID -> *sync.Mutex
	projectLocks sync.Map // projectID -> *sync.Mutex
	userCancels  sync.Map // userID -> *sync.Map (cancelID -> context.CancelFunc)
}

// NewService constructs a GitHub Service.
func NewService(
	cfg config.GitHubConfig,
	provider Provider,
	repo *store.Repo,
	projects ProjectStore,
	sourceFiles *sourcefiles.Service,
	projectsDir string,
	sealKey [32]byte,
) *Service {
	if provider == nil {
		provider = NewClient(cfg, nil)
	}
	return &Service{
		cfg:         cfg,
		provider:    provider,
		repo:        repo,
		projects:    projects,
		sourceFiles: sourceFiles,
		projectsDir: strings.TrimSpace(projectsDir),
		sealKey:     sealKey,
		now:         func() time.Time { return time.Now().UTC() },
	}
}

func (s *Service) Config() config.GitHubConfig { return s.cfg }

func (s *Service) lockUserRefresh(userID string) func() {
	val, _ := s.refreshLocks.LoadOrStore(userID, &sync.Mutex{})
	mu := val.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

func (s *Service) lockProject(projectID string) func() {
	val, _ := s.projectLocks.LoadOrStore(projectID, &sync.Mutex{})
	mu := val.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

func (s *Service) trackUserContext(ctx context.Context, userID string) (context.Context, func()) {
	cctx, cancel := context.WithCancel(ctx)
	val, _ := s.userCancels.LoadOrStore(userID, &sync.Map{})
	m := val.(*sync.Map)
	id := uuid.NewString()
	m.Store(id, cancel)
	return cctx, func() {
		m.Delete(id)
		cancel()
	}
}

func (s *Service) cancelUserOperations(userID string) {
	if val, ok := s.userCancels.Load(userID); ok {
		m := val.(*sync.Map)
		m.Range(func(key, value any) bool {
			if cancel, ok := value.(context.CancelFunc); ok {
				cancel()
			}
			m.Delete(key)
			return true
		})
	}
}

func (s *Service) seal(plaintext string) (string, error) {
	if plaintext == "" {
		return "", nil
	}
	block, err := aes.NewCipher(s.sealKey[:])
	if err != nil {
		return "", err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	ct := aead.Seal(nonce, nonce, []byte(plaintext), nil)
	return base64.RawURLEncoding.EncodeToString(ct), nil
}

func (s *Service) open(sealed string) (string, error) {
	if sealed == "" {
		return "", nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(sealed)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(s.sealKey[:])
	if err != nil {
		return "", err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	ns := aead.NonceSize()
	if len(raw) < ns {
		return "", errors.New("ciphertext too short")
	}
	pt, err := aead.Open(nil, raw[:ns], raw[ns:], nil)
	if err != nil {
		return "", err
	}
	return string(pt), nil
}

// StartOAuth begins per-user GitHub App OAuth with PKCE S256.
func (s *Service) StartOAuth(userID, returnTo string) (AuthTransaction, string, error) {
	return s.provider.StartAuth(userID, returnTo)
}

// CompleteOAuth exchanges the OAuth code, verifies the numeric GitHub user identity,
// and stores encrypted access/refresh tokens for userID.
func (s *Service) CompleteOAuth(ctx context.Context, userID, code, verifier string) (ConnectionStatusDTO, error) {
	if !s.cfg.Configured() {
		return ConnectionStatusDTO{}, ErrUnconfigured
	}
	tokens, err := s.provider.ExchangeCode(ctx, code, verifier, s.cfg.CallbackURL)
	if err != nil {
		return ConnectionStatusDTO{}, err
	}
	profile, err := s.provider.GetAuthenticatedUser(ctx, tokens.AccessToken)
	if err != nil {
		return ConnectionStatusDTO{}, err
	}
	encAccess, err := s.seal(tokens.AccessToken)
	if err != nil {
		return ConnectionStatusDTO{}, err
	}
	encRefresh, err := s.seal(tokens.RefreshToken)
	if err != nil {
		return ConnectionStatusDTO{}, err
	}
	now := s.now()
	var accessExp, refreshExp *time.Time
	if tokens.ExpiresIn > 0 {
		t := now.Add(time.Duration(tokens.ExpiresIn) * time.Second)
		accessExp = &t
	}
	if tokens.RefreshTokenExpiresIn > 0 {
		t := now.Add(time.Duration(tokens.RefreshTokenExpiresIn) * time.Second)
		refreshExp = &t
	}
	conn := &domain.GitHubConnection{
		UserID:                userID,
		GitHubUserID:          profile.ID,
		GitHubLogin:           profile.Login,
		GitHubName:            profile.Name,
		AvatarURL:             profile.AvatarURL,
		EncryptedAccessToken:  encAccess,
		EncryptedRefreshToken: encRefresh,
		AccessTokenExpiresAt:  accessExp,
		RefreshTokenExpiresAt: refreshExp,
		Status:                "connected",
		CreatedAt:             now,
		UpdatedAt:             now,
	}
	if err := s.repo.UpsertGitHubConnection(ctx, conn); err != nil {
		return ConnectionStatusDTO{}, err
	}
	return s.statusFromConnection(conn), nil
}

// ConnectionStatus returns the non-secret connection status for userID.
func (s *Service) ConnectionStatus(ctx context.Context, userID string) (ConnectionStatusDTO, error) {
	if !s.cfg.Configured() {
		return ConnectionStatusDTO{Configured: false, Connected: false, Status: "unconfigured"}, nil
	}
	conn, err := s.repo.GetGitHubConnection(ctx, userID)
	if errors.Is(err, domain.ErrNotFound) {
		return ConnectionStatusDTO{
			Configured: true,
			Connected:  false,
			Status:     "disconnected",
			AppSlug:    s.cfg.AppSlug,
			InstallURL: s.installURL(),
		}, nil
	}
	if err != nil {
		return ConnectionStatusDTO{}, err
	}
	return s.statusFromConnection(conn), nil
}

func (s *Service) installURL() string {
	if s.cfg.AppSlug == "" {
		return ""
	}
	return "https://github.com/apps/" + s.cfg.AppSlug + "/installations/new"
}

func (s *Service) statusFromConnection(conn *domain.GitHubConnection) ConnectionStatusDTO {
	connected := conn.Status == "connected"
	return ConnectionStatusDTO{
		Configured: s.cfg.Configured(),
		Connected:  connected,
		Status:     conn.Status,
		AppSlug:    s.cfg.AppSlug,
		InstallURL: s.installURL(),
		User: &UserProfile{
			ID:        conn.GitHubUserID,
			Login:     conn.GitHubLogin,
			Name:      conn.GitHubName,
			AvatarURL: conn.AvatarURL,
		},
	}
}

// Disconnect cancels pending operations, best-effort revokes the GitHub token, and removes local credentials.
func (s *Service) Disconnect(ctx context.Context, userID string) error {
	s.cancelUserOperations(userID)
	conn, err := s.repo.GetGitHubConnection(ctx, userID)
	if err == nil && conn.EncryptedAccessToken != "" {
		if token, decErr := s.open(conn.EncryptedAccessToken); decErr == nil && token != "" {
			_ = s.provider.RevokeToken(ctx, token)
		}
	}
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return err
	}
	return s.repo.DeleteGitHubConnection(ctx, userID)
}

func (s *Service) getValidToken(ctx context.Context, userID string) (string, *domain.GitHubConnection, error) {
	if !s.cfg.Configured() {
		return "", nil, ErrUnconfigured
	}
	conn, err := s.repo.GetGitHubConnection(ctx, userID)
	if errors.Is(err, domain.ErrNotFound) {
		return "", nil, ErrNotConnected
	}
	if err != nil {
		return "", nil, err
	}
	if conn.Status == "revoked" {
		return "", nil, ErrNotConnected
	}
	now := s.now()
	if conn.AccessTokenExpiresAt == nil || now.Add(2*time.Minute).Before(*conn.AccessTokenExpiresAt) {
		tok, err := s.open(conn.EncryptedAccessToken)
		if err != nil || tok == "" {
			return "", nil, ErrUnauthorized
		}
		return tok, conn, nil
	}

	unlock := s.lockUserRefresh(userID)
	defer unlock()

	// Re-read after acquiring lock: another concurrent request may have already rotated tokens.
	conn, err = s.repo.GetGitHubConnection(ctx, userID)
	if err != nil {
		return "", nil, err
	}
	now = s.now()
	if conn.AccessTokenExpiresAt == nil || now.Add(2*time.Minute).Before(*conn.AccessTokenExpiresAt) {
		tok, err := s.open(conn.EncryptedAccessToken)
		if err != nil || tok == "" {
			return "", nil, ErrUnauthorized
		}
		return tok, conn, nil
	}

	refreshPlain, err := s.open(conn.EncryptedRefreshToken)
	if err != nil || refreshPlain == "" {
		_ = s.repo.UpdateGitHubConnectionStatus(ctx, userID, "expired", now)
		return "", nil, ErrUnauthorized
	}
	rotated, err := s.provider.RefreshToken(ctx, refreshPlain)
	if err != nil {
		if errors.Is(err, ErrUnauthorized) || errors.Is(err, ErrForbidden) {
			_ = s.repo.UpdateGitHubConnectionStatus(ctx, userID, "expired", now)
		}
		return "", nil, err
	}
	encAccess, err := s.seal(rotated.AccessToken)
	if err != nil {
		return "", nil, err
	}
	nextRefresh := rotated.RefreshToken
	if nextRefresh == "" {
		nextRefresh = refreshPlain
	}
	encRefresh, err := s.seal(nextRefresh)
	if err != nil {
		return "", nil, err
	}
	var accessExp, refreshExp *time.Time
	if rotated.ExpiresIn > 0 {
		t := now.Add(time.Duration(rotated.ExpiresIn) * time.Second)
		accessExp = &t
	}
	if rotated.RefreshTokenExpiresIn > 0 {
		t := now.Add(time.Duration(rotated.RefreshTokenExpiresIn) * time.Second)
		refreshExp = &t
	}
	ok, err := s.repo.RotateGitHubTokens(ctx, userID, conn.EncryptedRefreshToken, encAccess, encRefresh, accessExp, refreshExp, now)
	if err != nil {
		return "", nil, err
	}
	if !ok {
		conn, err = s.repo.GetGitHubConnection(ctx, userID)
		if err != nil {
			return "", nil, err
		}
		tok, err := s.open(conn.EncryptedAccessToken)
		if err != nil {
			return "", nil, ErrUnauthorized
		}
		return tok, conn, nil
	}
	conn.EncryptedAccessToken = encAccess
	conn.EncryptedRefreshToken = encRefresh
	conn.AccessTokenExpiresAt = accessExp
	conn.Status = "connected"
	return rotated.AccessToken, conn, nil
}

// ListInstallations lists GitHub App installations accessible to userID.
func (s *Service) ListInstallations(ctx context.Context, userID string, page, perPage int) ([]Installation, int, error) {
	ctx, cancel := s.trackUserContext(ctx, userID)
	defer cancel()
	tok, _, err := s.getValidToken(ctx, userID)
	if err != nil {
		return nil, 0, err
	}
	return s.provider.ListInstallations(ctx, tok, page, perPage)
}

// ListRepositories lists accessible repositories for installationID, optionally filtered by query.
func (s *Service) ListRepositories(ctx context.Context, userID string, installationID int64, query string, page, perPage int) ([]Repository, int, error) {
	ctx, cancel := s.trackUserContext(ctx, userID)
	defer cancel()
	tok, _, err := s.getValidToken(ctx, userID)
	if err != nil {
		return nil, 0, err
	}
	repos, total, err := s.provider.ListInstallationRepos(ctx, tok, installationID, page, perPage)
	if err != nil {
		return nil, 0, err
	}
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return repos, total, nil
	}
	filtered := make([]Repository, 0, len(repos))
	for _, r := range repos {
		if strings.Contains(strings.ToLower(r.FullName), q) || strings.Contains(strings.ToLower(r.Description), q) {
			filtered = append(filtered, r)
		}
	}
	return filtered, len(filtered), nil
}

// CreateRepository creates a personal or organization repository (private by default) and optionally links projectID.
// If creation succeeds but linking fails, it returns the created repository so the caller can recover without duplicate creation.
func (s *Service) CreateRepository(ctx context.Context, userID, projectID string, req CreateRepoRequest) (CreateRepoResult, error) {
	ctx, cancel := s.trackUserContext(ctx, userID)
	defer cancel()
	tok, conn, err := s.getValidToken(ctx, userID)
	if err != nil {
		return CreateRepoResult{}, err
	}
	if strings.TrimSpace(req.Name) == "" {
		return CreateRepoResult{}, &ProviderError{Sentinel: ErrInvalidInput, StatusCode: http.StatusBadRequest, Code: "github_invalid_repo_name", Message: "Repository name is required."}
	}

	var repo Repository
	ownerType := strings.ToLower(strings.TrimSpace(req.OwnerType))
	if ownerType == "org" || (req.Owner != "" && !strings.EqualFold(req.Owner, conn.GitHubLogin)) {
		if strings.TrimSpace(req.Owner) == "" {
			return CreateRepoResult{}, &ProviderError{Sentinel: ErrInvalidInput, StatusCode: http.StatusBadRequest, Code: "github_invalid_org", Message: "Organization login is required."}
		}
		repo, err = s.provider.CreateOrgRepo(ctx, tok, req.Owner, req)
	} else {
		repo, err = s.provider.CreateUserRepo(ctx, tok, req)
	}
	if err != nil {
		return CreateRepoResult{}, err
	}

	res := CreateRepoResult{Repository: repo}
	if projectID != "" {
		branch := strings.TrimSpace(req.Branch)
		if branch == "" {
			branch = repo.DefaultBranch
		}
		binding, linkErr := s.linkResolvedRepo(ctx, userID, projectID, repo, branch, false)
		if linkErr != nil {
			res.Warning = fmt.Sprintf("Repository %s was created on GitHub, but linking failed: %s", repo.FullName, linkErr.Error())
		} else {
			res.Linked = true
			res.Binding = &binding
		}
	}
	return res, nil
}

// ImportRepository imports a compatible GitHub repository into a new Workspace project at the exact resolved commit SHA.
func (s *Service) ImportRepository(ctx context.Context, userID string, req ImportRepoRequest) (ImportRepoResult, error) {
	ctx, cancel := s.trackUserContext(ctx, userID)
	defer cancel()
	tok, conn, err := s.getValidToken(ctx, userID)
	if err != nil {
		return ImportRepoResult{}, err
	}
	mode := domain.NormalizeAuthoringMode(req.AuthoringMode)
	repo, err := s.provider.GetRepo(ctx, tok, req.Owner, req.Repo)
	if err != nil {
		return ImportRepoResult{}, err
	}
	branch := strings.TrimSpace(req.Branch)
	if branch == "" {
		branch = repo.DefaultBranch
	}
	if !ValidBranchName(branch) {
		return ImportRepoResult{}, ErrInvalidInput
	}

	headSHA, err := s.provider.GetBranchHead(ctx, tok, repo.Owner, repo.Name, branch)
	if err != nil {
		return ImportRepoResult{}, err
	}
	snap, err := s.provider.FetchSnapshot(ctx, tok, repo.Owner, repo.Name, headSHA)
	if err != nil {
		return ImportRepoResult{}, err
	}

	fileMap := make(map[string][]byte, len(snap.Files))
	for _, f := range snap.Files {
		fileMap[f.Path] = f.Content
	}

	projectID := "gh-" + uuid.NewString()[:8]
	now := s.now()
	var project *domain.Project
	var localRev int64 = 1

	if mode == domain.AuthoringModeLowCode {
		parsedProj, assets, err := ParseLowCodeBundle(fileMap, projectID, userID)
		if err != nil {
			return ImportRepoResult{}, err
		}
		if strings.TrimSpace(req.ProjectName) != "" {
			parsedProj.Name = strings.TrimSpace(req.ProjectName)
		}
		parsedProj.CreatedAt = now
		parsedProj.UpdatedAt = now
		if err := s.projects.CreateProject(ctx, parsedProj); err != nil {
			return ImportRepoResult{}, err
		}
		if len(assets) > 0 && s.projectsDir != "" {
			assetsDir := filepath.Join(s.projectsDir, projectID, "assets")
			if err := os.MkdirAll(assetsDir, 0o750); err != nil {
				_ = s.projects.DeleteProject(ctx, projectID)
				return ImportRepoResult{}, err
			}
			for name, blob := range assets {
				if err := os.WriteFile(filepath.Join(assetsDir, name), blob, 0o600); err != nil {
					_ = s.projects.DeleteProject(ctx, projectID)
					return ImportRepoResult{}, err
				}
			}
		}
		project = parsedProj
		doc, _ := studio.ParseDocument(parsedProj.Data)
		localRev = studio.VersionOf(doc)
	} else {
		if s.sourceFiles == nil {
			return ImportRepoResult{}, ErrInvalidInput
		}
		name := strings.TrimSpace(req.ProjectName)
		if name == "" {
			name = repo.Name
		}
		kind := strings.TrimSpace(req.Kind)
		if !domain.ValidHighCodeKind(kind) {
			kind = "general"
		}
		stackID := strings.TrimSpace(req.StackID)
		if err := domain.ValidateHighCodeStack(kind, stackID); err != nil {
			stackID = "blank"
		}
		project = &domain.Project{
			ID:            projectID,
			Name:          name,
			Kind:          kind,
			StackID:       stackID,
			AuthoringMode: domain.AuthoringModeHighCode,
			OwnerID:       userID,
			Data:          fmt.Sprintf(`{"id":%q,"name":%q,"kind":%q,"stackId":%q,"authoringMode":"highcode","version":1,"elements":[]}`, projectID, name, kind, stackID),
			CreatedAt:     now,
			UpdatedAt:     now,
		}
		if err := s.projects.CreateProject(ctx, project); err != nil {
			return ImportRepoResult{}, err
		}
		ops := make([]sourcefiles.ChangeOp, 0, len(snap.Files))
		for _, f := range snap.Files {
			ops = append(ops, sourcefiles.ChangeOp{
				Op:      "upsert",
				Path:    f.Path,
				Content: string(f.Content),
			})
		}
		if len(ops) > 0 {
			meta, csErr := s.sourceFiles.ApplyChangeset(ctx, projectID, sourcefiles.ChangesetRequest{
				ExpectedRevision: 0,
				Message:          fmt.Sprintf("Import from GitHub %s@%s", repo.FullName, headSHA[:min(8, len(headSHA))]),
				Author:           conn.GitHubLogin,
				Source:           "github",
				Ops:              ops,
			})
			if csErr != nil {
				_ = s.projects.DeleteProject(ctx, projectID)
				return ImportRepoResult{}, csErr
			}
			localRev = meta.Revision
		} else {
			meta, initErr := s.sourceFiles.InitBlank(ctx, projectID, name, conn.GitHubLogin)
			if initErr != nil {
				_ = s.projects.DeleteProject(ctx, projectID)
				return ImportRepoResult{}, initErr
			}
			localRev = meta.Revision
		}
	}

	digest := ComputeTreeDigest(fileMap)
	binding := domain.GitHubProjectBinding{
		ProjectID:           projectID,
		UserID:              userID,
		GitHubUserID:        conn.GitHubUserID,
		InstallationID:      req.InstallationID,
		RepoID:              repo.ID,
		Owner:               repo.Owner,
		RepoName:            repo.Name,
		FullName:            repo.FullName,
		Private:             repo.Private,
		DefaultBranch:       repo.DefaultBranch,
		Branch:              branch,
		LastSyncedCommitSHA: headSHA,
		LastSyncedLocalRev:  localRev,
		LastSyncedDigest:    digest,
		LastSyncedAt:        &now,
		Status:              "in_sync",
		CreatedAt:           now,
		UpdatedAt:           now,
	}
	if err := s.repo.UpsertGitHubBinding(ctx, &binding); err != nil {
		return ImportRepoResult{}, err
	}
	_ = s.recordAudit(ctx, projectID, userID, userID, "", "import", repo.ID, branch, localRev, "", headSHA, "ok", "Imported repository "+repo.FullName)

	return ImportRepoResult{
		Project:     *project,
		Binding:     binding,
		CommitSHA:   headSHA,
		LocalRev:    localRev,
		Warnings:    snap.Warnings,
		Unsupported: snap.Unsupported,
	}, nil
}

// LinkProject binds an existing Workspace project to an accessible GitHub repository and branch.
func (s *Service) LinkProject(ctx context.Context, userID, projectID string, req LinkProjectRequest) (domain.GitHubProjectBinding, error) {
	ctx, cancel := s.trackUserContext(ctx, userID)
	defer cancel()
	tok, _, err := s.getValidToken(ctx, userID)
	if err != nil {
		return domain.GitHubProjectBinding{}, err
	}
	repo, err := s.provider.GetRepo(ctx, tok, req.Owner, req.Repo)
	if err != nil {
		return domain.GitHubProjectBinding{}, err
	}
	repo.Installation = req.InstallationID
	branch := strings.TrimSpace(req.Branch)
	if branch == "" {
		branch = repo.DefaultBranch
	}
	return s.linkResolvedRepo(ctx, userID, projectID, repo, branch, req.IncludeGenerated)
}

func (s *Service) linkResolvedRepo(ctx context.Context, userID, projectID string, repo Repository, branch string, includeGenerated bool) (domain.GitHubProjectBinding, error) {
	if !ValidBranchName(branch) {
		return domain.GitHubProjectBinding{}, ErrInvalidInput
	}
	p, err := s.projects.ProjectByID(ctx, projectID)
	if err != nil {
		return domain.GitHubProjectBinding{}, err
	}
	if p.OwnerID != "" && p.OwnerID != userID {
		return domain.GitHubProjectBinding{}, ErrForbidden
	}
	conn, err := s.repo.GetGitHubConnection(ctx, userID)
	if err != nil {
		return domain.GitHubProjectBinding{}, ErrNotConnected
	}
	now := s.now()
	binding := domain.GitHubProjectBinding{
		ProjectID:        projectID,
		UserID:           userID,
		GitHubUserID:     conn.GitHubUserID,
		InstallationID:   repo.Installation,
		RepoID:           repo.ID,
		Owner:            repo.Owner,
		RepoName:         repo.Name,
		FullName:         repo.FullName,
		Private:          repo.Private,
		DefaultBranch:    repo.DefaultBranch,
		Branch:           branch,
		IncludeGenerated: includeGenerated,
		Status:           "linked",
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	if err := s.repo.UpsertGitHubBinding(ctx, &binding); err != nil {
		return domain.GitHubProjectBinding{}, err
	}
	_ = s.recordAudit(ctx, projectID, userID, userID, "", "link", repo.ID, branch, 0, "", "", "ok", "Linked repository "+repo.FullName)
	return binding, nil
}

// UnlinkProject removes the GitHub binding from projectID without deleting local or remote content.
func (s *Service) UnlinkProject(ctx context.Context, userID, projectID string) error {
	p, err := s.projects.ProjectByID(ctx, projectID)
	if err != nil {
		return err
	}
	if p.OwnerID != "" && p.OwnerID != userID {
		return ErrForbidden
	}
	_ = s.recordAudit(ctx, projectID, userID, userID, "", "unlink", 0, "", 0, "", "", "ok", "Unlinked GitHub repository")
	return s.repo.DeleteGitHubBinding(ctx, projectID)
}

func (s *Service) recordAudit(ctx context.Context, projectID, userID, actorID, credID, op string, repoID int64, branch string, localRev int64, headBefore, headAfter, status, msg string) error {
	return s.repo.RecordGitHubAudit(ctx, &domain.GitHubOperationAudit{
		ID:               uuid.NewString(),
		ProjectID:        projectID,
		UserID:           userID,
		ActorID:          actorID,
		CredentialID:     credID,
		Operation:        op,
		RepoID:           repoID,
		Branch:           branch,
		LocalRev:         localRev,
		RemoteHeadBefore: headBefore,
		RemoteHeadAfter:  headAfter,
		Status:           status,
		Message:          msg,
		CreatedAt:        s.now(),
	})
}

func sortWarnings(in []SnapshotWarning) []SnapshotWarning {
	out := append([]SnapshotWarning(nil), in...)
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}
