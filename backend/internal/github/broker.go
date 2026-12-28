package github

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
)

// BrokerMetadata describes the centralized product GitHub OAuth broker availability.
type BrokerMetadata struct {
	Enabled    bool   `json:"enabled"`
	AppSlug    string `json:"appSlug,omitempty"`
	InstallURL string `json:"installUrl,omitempty"`
	SetupURL   string `json:"setupUrl,omitempty"`
}

// BrokerStartRequest initiates a centralized GitHub App OAuth flow on behalf of an authenticated Workspace user.
type BrokerStartRequest struct {
	ReturnTo            string `json:"returnTo"`
	State               string `json:"state"`
	CodeChallenge       string `json:"codeChallenge"`
	CodeChallengeMethod string `json:"codeChallengeMethod"`
}

// BrokerStartResponse returns the validated GitHub authorization URL from the broker.
type BrokerStartResponse struct {
	AuthorizeURL string `json:"authorizeUrl"`
}

// BrokerRedeemRequest redeems a short-lived single-use broker completion code server-side.
type BrokerRedeemRequest struct {
	Code         string `json:"code"`
	CodeVerifier string `json:"codeVerifier"`
	RedirectURI  string `json:"redirectUri"`
}

// BrokerRefreshRequest refreshes an expiring user token via the centralized broker.
type BrokerRefreshRequest struct {
	RefreshToken string `json:"refreshToken"`
}

// BrokerRevokeRequest revokes user tokens via the centralized broker.
type BrokerRevokeRequest struct {
	AccessToken  string `json:"accessToken,omitempty"`
	RefreshToken string `json:"refreshToken,omitempty"`
}

type brokerTokenResponse struct {
	AccessToken           string `json:"accessToken"`
	RefreshToken          string `json:"refreshToken,omitempty"`
	ExpiresIn             int64  `json:"expiresIn,omitempty"`
	RefreshTokenExpiresIn int64  `json:"refreshTokenExpiresIn,omitempty"`
	TokenType             string `json:"tokenType,omitempty"`
	Scope                 string `json:"scope,omitempty"`
	AppSlug               string `json:"appSlug,omitempty"`
	InstallURL            string `json:"installUrl,omitempty"`
}

// BrokerClient communicates with the centralized product-managed GitHub OAuth broker.
type BrokerClient struct {
	baseURL         string
	expectedWebHost string
	httpClient      *http.Client
}

// NewBrokerClient constructs a BrokerClient pinned to baseURL and expectedWebHost (e.g. "github.com").
func NewBrokerClient(baseURL, expectedWebHost string, httpClient *http.Client) *BrokerClient {
	cleanBase := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	brokerHost := hostOf(cleanBase)
	if strings.TrimSpace(expectedWebHost) == "" {
		expectedWebHost = "github.com"
	}
	if httpClient == nil {
		httpClient = &http.Client{
			Timeout: 10 * time.Second,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if req.URL.Hostname() != brokerHost {
					return fmt.Errorf("blocked cross-host broker redirect to %q", req.URL.Hostname())
				}
				return errors.New("broker redirect disallowed")
			},
		}
	}
	return &BrokerClient{
		baseURL:         cleanBase,
		expectedWebHost: expectedWebHost,
		httpClient:      httpClient,
	}
}

func (b *BrokerClient) doJSON(ctx context.Context, method, path, bearerToken string, body any, out any) (int, error) {
	var bodyReader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return 0, err
		}
		bodyReader = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(ctx, method, b.baseURL+path, bodyReader)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", userAgentHeader)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if strings.TrimSpace(bearerToken) != "" {
		req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(bearerToken))
	}
	resp, err := b.httpClient.Do(req)
	if err != nil {
		return 0, &ProviderError{Sentinel: ErrUnconfigured, StatusCode: http.StatusServiceUnavailable, Code: "github_connector_unavailable", Message: "The Masih Awam GitHub connector service is currently unavailable."}
	}
	defer func() { _ = resp.Body.Close() }()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, MaxResponseBytes+1))
	if err != nil {
		return resp.StatusCode, &ProviderError{Sentinel: ErrUnconfigured, StatusCode: http.StatusBadGateway, Code: "github_connector_error", Message: "Failed to read response from GitHub connector service."}
	}
	if int64(len(raw)) > MaxResponseBytes {
		return resp.StatusCode, &ProviderError{Sentinel: ErrTruncatedTree, StatusCode: http.StatusBadGateway, Code: "github_connector_response_too_large", Message: "GitHub connector response exceeded size limit."}
	}
	if resp.StatusCode >= 400 {
		switch resp.StatusCode {
		case http.StatusUnauthorized:
			return resp.StatusCode, ErrUnauthorized
		case http.StatusForbidden:
			return resp.StatusCode, ErrForbidden
		case http.StatusServiceUnavailable, http.StatusNotFound, http.StatusBadGateway:
			return resp.StatusCode, &ProviderError{Sentinel: ErrUnconfigured, StatusCode: http.StatusServiceUnavailable, Code: "github_connector_unavailable", Message: "The Masih Awam GitHub connector service is currently unavailable."}
		default:
			return resp.StatusCode, &ProviderError{Sentinel: ErrUnauthorized, StatusCode: resp.StatusCode, Code: "github_connector_failed", Message: fmt.Sprintf("GitHub connector returned HTTP %d.", resp.StatusCode)}
		}
	}
	if out != nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			return resp.StatusCode, err
		}
	}
	return resp.StatusCode, nil
}

// Metadata queries the centralized broker's public GitHub App availability and install URL.
func (b *BrokerClient) Metadata(ctx context.Context) (BrokerMetadata, error) {
	var meta BrokerMetadata
	_, err := b.doJSON(ctx, http.MethodGet, "/api/connectors/github/metadata", "", nil, &meta)
	return meta, err
}

// StartOAuth initiates a centralized OAuth transaction and validates the returned GitHub authorize URL.
func (b *BrokerClient) StartOAuth(ctx context.Context, bearerToken string, req BrokerStartRequest) (BrokerStartResponse, error) {
	var out BrokerStartResponse
	if _, err := b.doJSON(ctx, http.MethodPost, "/api/connectors/github/oauth/start", bearerToken, req, &out); err != nil {
		return BrokerStartResponse{}, err
	}
	u, err := url.Parse(strings.TrimSpace(out.AuthorizeURL))
	if err != nil || u.Host == "" || u.User != nil {
		return BrokerStartResponse{}, errors.New("broker returned invalid authorizeUrl")
	}
	if u.Scheme != "https" && (u.Scheme != "http" || (u.Hostname() != "127.0.0.1" && u.Hostname() != "localhost")) {
		return BrokerStartResponse{}, errors.New("broker returned non-https authorizeUrl")
	}
	if !strings.EqualFold(u.Hostname(), b.expectedWebHost) || u.Path != "/login/oauth/authorize" {
		return BrokerStartResponse{}, fmt.Errorf("broker returned unexpected authorizeUrl host/path %q", out.AuthorizeURL)
	}
	return out, nil
}

// RedeemCode exchanges a short-lived completion code + PKCE verifier via the centralized broker.
func (b *BrokerClient) RedeemCode(ctx context.Context, bearerToken string, req BrokerRedeemRequest) (OAuthTokens, BrokerMetadata, error) {
	var out brokerTokenResponse
	if _, err := b.doJSON(ctx, http.MethodPost, "/api/connectors/github/oauth/redeem", bearerToken, req, &out); err != nil {
		return OAuthTokens{}, BrokerMetadata{}, err
	}
	if strings.TrimSpace(out.AccessToken) == "" {
		return OAuthTokens{}, BrokerMetadata{}, ErrUnauthorized
	}
	return OAuthTokens{
		AccessToken:           out.AccessToken,
		TokenType:             out.TokenType,
		Scope:                 out.Scope,
		ExpiresIn:             out.ExpiresIn,
		RefreshToken:          out.RefreshToken,
		RefreshTokenExpiresIn: out.RefreshTokenExpiresIn,
	}, BrokerMetadata{Enabled: true, AppSlug: out.AppSlug, InstallURL: out.InstallURL}, nil
}

// RefreshToken rotates an expiring user access token via the centralized broker.
func (b *BrokerClient) RefreshToken(ctx context.Context, bearerToken, refreshToken string) (OAuthTokens, error) {
	var out brokerTokenResponse
	if _, err := b.doJSON(ctx, http.MethodPost, "/api/connectors/github/oauth/refresh", bearerToken, BrokerRefreshRequest{RefreshToken: refreshToken}, &out); err != nil {
		return OAuthTokens{}, err
	}
	if strings.TrimSpace(out.AccessToken) == "" {
		return OAuthTokens{}, ErrUnauthorized
	}
	return OAuthTokens{
		AccessToken:           out.AccessToken,
		TokenType:             out.TokenType,
		Scope:                 out.Scope,
		ExpiresIn:             out.ExpiresIn,
		RefreshToken:          out.RefreshToken,
		RefreshTokenExpiresIn: out.RefreshTokenExpiresIn,
	}, nil
}

// Revoke requests best-effort token revocation via the centralized broker.
func (b *BrokerClient) Revoke(ctx context.Context, bearerToken, accessToken, refreshToken string) error {
	_, err := b.doJSON(ctx, http.MethodPost, "/api/connectors/github/oauth/revoke", bearerToken, BrokerRevokeRequest{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
	}, nil)
	return err
}

// StartOAuthWithBearer begins per-user GitHub OAuth via either direct App config or the centralized broker.
func (s *Service) StartOAuthWithBearer(ctx context.Context, userID, bearerToken, returnTo string) (AuthTransaction, string, error) {
	if s.cfg.UseBroker() {
		if s.broker == nil {
			return AuthTransaction{}, "", ErrUnconfigured
		}
		state, err := randomBase64URL(32)
		if err != nil {
			return AuthTransaction{}, "", err
		}
		verifier, err := randomBase64URL(48)
		if err != nil {
			return AuthTransaction{}, "", err
		}
		resp, err := s.broker.StartOAuth(ctx, bearerToken, BrokerStartRequest{
			ReturnTo:            s.cfg.CallbackURL,
			State:               state,
			CodeChallenge:       pkceS256Challenge(verifier),
			CodeChallengeMethod: "S256",
		})
		if err != nil {
			return AuthTransaction{}, "", err
		}
		return AuthTransaction{
			State:     state,
			Verifier:  verifier,
			UserID:    userID,
			ReturnTo:  returnTo,
			ExpiresAt: s.now().Add(oauthTxTTL),
		}, resp.AuthorizeURL, nil
	}
	return s.StartOAuth(userID, returnTo)
}

// OAuthExchangeResult is the validated result of a provider/broker OAuth code
// exchange. It is intentionally separate from credential persistence so callers
// can perform the final authorization/generation check atomically with the write.
type OAuthExchangeResult struct {
	Profile UserProfile
	Tokens  OAuthTokens
}

func (s *Service) exchangeOAuthWithBearer(ctx context.Context, bearerToken, code, verifier string) (OAuthExchangeResult, error) {
	if !s.cfg.Configured() {
		return OAuthExchangeResult{}, ErrUnconfigured
	}
	var (
		tokens OAuthTokens
		err    error
	)
	if s.cfg.UseBroker() {
		if s.broker == nil {
			return OAuthExchangeResult{}, ErrUnconfigured
		}
		tokens, _, err = s.broker.RedeemCode(ctx, bearerToken, BrokerRedeemRequest{
			Code:         code,
			CodeVerifier: verifier,
			RedirectURI:  s.cfg.CallbackURL,
		})
	} else {
		tokens, err = s.provider.ExchangeCode(ctx, code, verifier, s.cfg.CallbackURL)
	}
	if err != nil {
		return OAuthExchangeResult{}, err
	}
	profile, err := s.provider.GetAuthenticatedUser(ctx, tokens.AccessToken)
	if err != nil {
		return OAuthExchangeResult{}, err
	}
	return OAuthExchangeResult{Profile: profile, Tokens: tokens}, nil
}

// ExchangeOAuthWithBearer performs only the outbound OAuth exchange and GitHub
// identity validation. It does not read or write local credential state.
func (s *Service) ExchangeOAuthWithBearer(ctx context.Context, bearerToken, code, verifier string) (OAuthExchangeResult, error) {
	return s.exchangeOAuthWithBearer(ctx, bearerToken, code, verifier)
}

func (s *Service) persistOAuthConnectionLocked(ctx context.Context, userID string, result OAuthExchangeResult) (ConnectionStatusDTO, error) {
	if !s.cfg.Configured() {
		return ConnectionStatusDTO{}, ErrUnconfigured
	}
	if strings.TrimSpace(result.Tokens.AccessToken) == "" || result.Profile.ID == 0 {
		return ConnectionStatusDTO{}, errors.New("github oauth result is incomplete")
	}
	s.CancelDeviceFlowsForUser(userID)
	prevConn, prevErr := s.repo.GetGitHubConnection(ctx, userID)
	if prevErr == nil && prevConn.GitHubUserID != 0 && prevConn.GitHubUserID != result.Profile.ID {
		s.cancelUserOperations(userID)
		if s.onAuthRevoked != nil {
			s.onAuthRevoked(userID)
		}
	}
	return s.persistConnectionTokens(ctx, userID, result.Profile, result.Tokens)
}

// PersistOAuthConnection atomically validates/serializes per-user connection
// persistence and token upsert for an already-exchanged OAuth result.
func (s *Service) PersistOAuthConnection(ctx context.Context, userID string, result OAuthExchangeResult) (ConnectionStatusDTO, error) {
	unlock := s.lockUserRefresh(userID)
	defer unlock()
	return s.persistOAuthConnectionLocked(ctx, userID, result)
}

// CompleteOAuthWithBearer redeems the OAuth completion code (direct or via centralized broker) and stores sealed tokens.
func (s *Service) CompleteOAuthWithBearer(ctx context.Context, userID, bearerToken, code, verifier string) (ConnectionStatusDTO, error) {
	if !s.cfg.Configured() {
		return ConnectionStatusDTO{}, ErrUnconfigured
	}
	unlock := s.lockUserRefresh(userID)
	defer unlock()
	result, err := s.exchangeOAuthWithBearer(ctx, bearerToken, code, verifier)
	if err != nil {
		return ConnectionStatusDTO{}, err
	}
	return s.persistOAuthConnectionLocked(ctx, userID, result)
}

// DisconnectWithBearer revokes tokens (direct or via broker), cancels pending operations, and deletes local credentials.
func (s *Service) DisconnectWithBearer(ctx context.Context, userID, bearerToken string) error {
	unlock := s.lockUserRefresh(userID)
	defer unlock()
	s.CancelDeviceFlowsForUser(userID)
	s.cancelUserOperations(userID)
	if s.onAuthRevoked != nil {
		s.onAuthRevoked(userID)
	}
	conn, err := s.repo.GetGitHubConnection(ctx, userID)
	if err == nil {
		accessPlain, _ := s.open(conn.EncryptedAccessToken)
		refreshPlain, _ := s.open(conn.EncryptedRefreshToken)
		if s.cfg.UseBroker() && s.broker != nil {
			_ = s.broker.Revoke(ctx, bearerToken, accessPlain, refreshPlain)
		} else if accessPlain != "" {
			_ = s.provider.RevokeToken(ctx, accessPlain)
		}
	}
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return err
	}
	return s.repo.DeleteGitHubConnection(ctx, userID)
}
