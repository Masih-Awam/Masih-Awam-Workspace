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
	Status     string       `json:"status"` // "unconfigured" | "unavailable" | "disconnected" | "connected" | "expired" | "revoked"
	AuthMode   string       `json:"authMode,omitempty"` // "device" | "oauth" | "broker"
	AppSlug    string       `json:"appSlug,omitempty"`
	InstallURL string       `json:"installUrl,omitempty"`
	SetupURL   string       `json:"setupUrl,omitempty"`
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
	InstallationID   int64               `json:"installationId"`
	ExpectedRepoID   int64               `json:"expectedRepoId,omitempty"`
	Owner            string              `json:"owner"`
	Repo             string              `json:"repo"`
	Branch           string              `json:"branch,omitempty"`
	LinkIntent       string              `json:"linkIntent,omitempty"` // "sync" | "export" | "import"
	IncludeGenerated bool                `json:"includeGenerated,omitempty"`
	Authorize        AuthorizeTargetFunc `json:"-"`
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
	cfg           config.GitHubConfig
	provider      Provider
	broker        *BrokerClient
	repo          *store.Repo
	projects      ProjectStore
	sourceFiles   *sourcefiles.Service
	projectsDir   string
	sealKey       [32]byte
	now           func() time.Time
	txStore       *OAuthTxStore
	deviceFlows   *DeviceFlowStore
	onAuthRevoked func(userID string)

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
	var broker *BrokerClient
	if cfg.UseBroker() {
		broker = NewBrokerClient(cfg.BrokerURL, "github.com", nil)
	}
	return &Service{
		cfg:         cfg,
		provider:    provider,
		broker:      broker,
		repo:        repo,
		projects:    projects,
		sourceFiles: sourceFiles,
		projectsDir: strings.TrimSpace(projectsDir),
		sealKey:     sealKey,
		now:         func() time.Time { return time.Now().UTC() },
		txStore:     NewOAuthTxStore(),
		deviceFlows: NewDeviceFlowStore(),
	}
}

// SetBrokerClient overrides the centralized OAuth broker client (used in tests).
func (s *Service) SetBrokerClient(broker *BrokerClient) { s.broker = broker }

func (s *Service) Config() config.GitHubConfig { return s.cfg }

// OAuthTxStore returns the server-side single-use OAuth transaction store.
func (s *Service) OAuthTxStore() *OAuthTxStore { return s.txStore }

// SetOnAuthRevoked registers a callback invoked when a user disconnects or switches GitHub accounts.
func (s *Service) SetOnAuthRevoked(fn func(userID string)) { s.onAuthRevoked = fn }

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
	return s.CompleteOAuthWithBearer(ctx, userID, "", code, verifier)
}

func (s *Service) persistConnectionTokens(ctx context.Context, userID string, profile UserProfile, tokens OAuthTokens) (ConnectionStatusDTO, error) {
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
	return s.statusFromConnection(conn, s.cfg.AppSlug, s.installURL()), nil
}

// ConnectionStatus returns the non-secret connection status for userID.
func (s *Service) ConnectionStatus(ctx context.Context, userID string) (ConnectionStatusDTO, error) {
	if !s.cfg.Configured() {
		return ConnectionStatusDTO{Configured: false, Connected: false, Status: "unconfigured"}, nil
	}
	appSlug := s.cfg.AppSlug
	installURL := s.installURL()
	if s.cfg.UseBroker() {
		if s.broker == nil {
			return ConnectionStatusDTO{Configured: false, Connected: false, Status: "unavailable"}, nil
		}
		meta, err := s.broker.Metadata(ctx)
		if err != nil || !meta.Enabled {
			return ConnectionStatusDTO{
				Configured: false,
				Connected:  false,
				Status:     "unavailable",
				SetupURL:   meta.SetupURL,
			}, nil
		}
		if meta.AppSlug != "" {
			appSlug = meta.AppSlug
		}
		if meta.InstallURL != "" {
			installURL = meta.InstallURL
		} else if appSlug != "" {
			installURL = "https://github.com/apps/" + appSlug + "/installations/new"
		}
	}
	conn, err := s.repo.GetGitHubConnection(ctx, userID)
	if errors.Is(err, domain.ErrNotFound) {
		return ConnectionStatusDTO{
			Configured: true,
			Connected:  false,
			Status:     "disconnected",
			AuthMode:   s.authMode(),
			AppSlug:    appSlug,
			InstallURL: installURL,
		}, nil
	}
	if err != nil {
		return ConnectionStatusDTO{}, err
	}
	return s.statusFromConnection(conn, appSlug, installURL), nil
}

func (s *Service) authMode() string {
	switch {
	case s.cfg.UseBroker():
		return "broker"
	case s.cfg.UseDeviceFlow():
		return "device"
	case s.cfg.DirectConfigured():
		return "oauth"
	default:
		return ""
	}
}

func (s *Service) installURL() string {
	if s.cfg.AppSlug == "" {
		return ""
	}
	return "https://github.com/apps/" + s.cfg.AppSlug + "/installations/new"
}

func (s *Service) statusFromConnection(conn *domain.GitHubConnection, appSlug, installURL string) ConnectionStatusDTO {
	connected := conn.Status == "connected"
	return ConnectionStatusDTO{
		Configured: s.cfg.Configured(),
		Connected:  connected,
		Status:     conn.Status,
		AuthMode:   s.authMode(),
		AppSlug:    appSlug,
		InstallURL: installURL,
		User: &UserProfile{
			ID:        conn.GitHubUserID,
			Login:     conn.GitHubLogin,
			Name:      conn.GitHubName,
			AvatarURL: conn.AvatarURL,
		},
	}
}

// Disconnect cancels pending operations, revokes grants, best-effort revokes the GitHub token, and removes local credentials.
func (s *Service) Disconnect(ctx context.Context, userID string) error {
	return s.DisconnectWithBearer(ctx, userID, "")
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
	var rotated OAuthTokens
	if s.cfg.UseBroker() {
		if s.broker == nil {
			return "", nil, ErrUnconfigured
		}
		rotated, err = s.broker.RefreshToken(ctx, "", refreshPlain)
	} else {
		rotated, err = s.provider.RefreshToken(ctx, refreshPlain)
	}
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
	if vErr := validateCompleteSnapshot(snap); vErr != nil {
		return ImportRepoResult{}, vErr
	}
	resolvedInstID, instErr := resolveInstallationID(ctx, s.provider, tok, repo.ID, req.InstallationID)
	if instErr != nil {
		return ImportRepoResult{}, instErr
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
		parsedProj.OwnerID = userID
		parsedProj.CreatedAt = now
		parsedProj.UpdatedAt = now
		if len(assets) > 0 && s.projectsDir != "" {
			assetsDir := filepath.Join(s.projectsDir, projectID, "assets")
			if err := os.MkdirAll(assetsDir, 0o750); err != nil {
				return ImportRepoResult{}, err
			}
			for name, blob := range assets {
				if err := os.WriteFile(filepath.Join(assetsDir, name), blob, 0o600); err != nil {
					_ = os.RemoveAll(filepath.Join(s.projectsDir, projectID))
					return ImportRepoResult{}, err
				}
			}
		}
		if err := s.projects.CreateProject(ctx, parsedProj); err != nil {
			if s.projectsDir != "" {
				_ = os.RemoveAll(filepath.Join(s.projectsDir, projectID))
			}
			return ImportRepoResult{}, err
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
		docData, err := buildHighCodeProjectDoc(projectID, name, repo.Description, kind, stackID, userID, now.UnixMilli())
		if err != nil {
			return ImportRepoResult{}, err
		}
		project = &domain.Project{
			ID:            projectID,
			Name:          name,
			Kind:          kind,
			StackID:       stackID,
			AuthoringMode: domain.AuthoringModeHighCode,
			OwnerID:       userID,
			Data:          docData,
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
	if mode == domain.AuthoringModeLowCode {
		digest = ComputeLowCodeCanonicalDigest(fileMap)
	}
	binding := domain.GitHubProjectBinding{
		ProjectID:           projectID,
		UserID:              userID,
		GitHubUserID:        conn.GitHubUserID,
		InstallationID:      resolvedInstID,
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
		ManagedPaths:        filterExportablePaths(sortedMapKeys(fileMap)),
		LinkIntent:          "import",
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
	unlock := s.lockProject(projectID)
	defer unlock()

	tok, conn, err := s.getValidToken(ctx, userID)
	if err != nil {
		return domain.GitHubProjectBinding{}, err
	}
	repo, err := s.provider.GetRepo(ctx, tok, req.Owner, req.Repo)
	if err != nil {
		return domain.GitHubProjectBinding{}, err
	}
	if req.ExpectedRepoID > 0 && repo.ID != req.ExpectedRepoID {
		return domain.GitHubProjectBinding{}, ErrRepoIdentityChanged
	}
	resolvedInstID, instErr := resolveInstallationID(ctx, s.provider, tok, repo.ID, req.InstallationID)
	if instErr != nil {
		return domain.GitHubProjectBinding{}, instErr
	}
	repo.Installation = resolvedInstID
	branch := strings.TrimSpace(req.Branch)
	if branch == "" {
		branch = repo.DefaultBranch
	}
	if req.Authorize != nil {
		if authErr := req.Authorize(AuthorizedTarget{
			GitHubUserID:   conn.GitHubUserID,
			InstallationID: resolvedInstID,
			RepoID:         repo.ID,
			Branch:         branch,
		}); authErr != nil {
			return domain.GitHubProjectBinding{}, authErr
		}
	}
	return s.linkResolvedRepo(ctx, userID, projectID, repo, branch, req.LinkIntent, req.IncludeGenerated)
}

func (s *Service) linkResolvedRepo(ctx context.Context, userID, projectID string, repo Repository, branch, linkIntent string, includeGenerated bool) (domain.GitHubProjectBinding, error) {
	if !ValidBranchName(branch) {
		return domain.GitHubProjectBinding{}, ErrInvalidInput
	}
	intent := strings.TrimSpace(linkIntent)
	if intent == "" {
		intent = "sync"
	}
	if intent != "sync" && intent != "export" && intent != "import" {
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
		LinkIntent:       intent,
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
	unlock := s.lockProject(projectID)
	defer unlock()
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
