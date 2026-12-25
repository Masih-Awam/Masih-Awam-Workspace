package oidc

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/go-jose/go-jose/v4/jwt"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/security"
)

const (
	typAccessToken = "at+jwt"
	typIDToken     = "JWT"
)

// Repository is everything the provider needs from storage. store.Repo implements it.
type Repository interface {
	UserByEmail(ctx context.Context, email string) (*domain.User, error)
	UserByID(ctx context.Context, id string) (*domain.User, error)
	CountUsers(ctx context.Context) (int64, error)
	CreateInitialUser(ctx context.Context, u *domain.User) error
	UpdateUserPasswordHash(ctx context.Context, email, hash string) error
	ClientByID(ctx context.Context, id string) (*domain.Client, error)
	CreateSession(ctx context.Context, s *domain.Session) error
	SessionByHash(ctx context.Context, hash string) (*domain.Session, error)
	DeleteSession(ctx context.Context, hash string) error
	DeleteUserSessions(ctx context.Context, userID string) error
	CreateAuthCode(ctx context.Context, c *domain.AuthCode) error
	ConsumeAuthCode(ctx context.Context, hash string) (*domain.AuthCode, error)
	CreateRefreshToken(ctx context.Context, t *domain.RefreshToken) error
	ConsumeRefreshToken(ctx context.Context, hash string) (*domain.RefreshToken, error)
	RevokeFamily(ctx context.Context, familyID string) error
	ActiveMCPTokenByUser(ctx context.Context, userID string, now time.Time) (*domain.MCPToken, error)
	ListActiveMCPTokensByUser(ctx context.Context, userID string, now time.Time) ([]domain.MCPToken, error)
	CreateMCPToken(ctx context.Context, tok *domain.MCPToken) error
	MCPTokenByHash(ctx context.Context, hash string) (*domain.MCPToken, error)
	RevokeUserMCPTokens(ctx context.Context, userID string, now time.Time) (int64, error)
	TouchMCPTokenLastUsed(ctx context.Context, id string, now time.Time) error
}

type Options struct {
	Issuer     string
	AccessTTL  time.Duration
	IDTTL      time.Duration
	RefreshTTL time.Duration
	CodeTTL    time.Duration
	SessionTTL time.Duration
	Now        func() time.Time
}

// DefaultOptions are the token lifetimes used in production.
func DefaultOptions(issuer string) Options {
	return Options{
		Issuer:     issuer,
		AccessTTL:  10 * time.Minute,
		IDTTL:      10 * time.Minute,
		RefreshTTL: 30 * 24 * time.Hour,
		CodeTTL:    60 * time.Second,
		SessionTTL: 8 * time.Hour,
	}
}

type Service struct {
	repo Repository
	keys *Keys
	opt  Options
}

func NewService(repo Repository, keys *Keys, opt Options) *Service {
	if opt.Now == nil {
		opt.Now = func() time.Time { return time.Now().UTC() }
	}
	return &Service{repo: repo, keys: keys, opt: opt}
}

func (s *Service) Issuer() string { return s.opt.Issuer }

func (s *Service) Keys() *Keys { return s.keys }

// OAuthError is an RFC 6749 error. Status is the HTTP status for token-endpoint style responses.
type OAuthError struct {
	Code        string `json:"error"`
	Description string `json:"error_description,omitempty"`
	Status      int    `json:"-"`
}

func (e *OAuthError) Error() string { return e.Code + ": " + e.Description }

func oerr(status int, code, desc string) *OAuthError {
	return &OAuthError{Code: code, Description: desc, Status: status}
}

func serverError() *OAuthError { return oerr(500, "server_error", "internal error") }

// Discovery builds the OpenID Provider metadata document.
func (s *Service) Discovery() map[string]any {
	i := s.opt.Issuer
	return map[string]any{
		"issuer":                                         i,
		"authorization_endpoint":                         i + "/oidc/authorize",
		"token_endpoint":                                 i + "/oidc/token",
		"userinfo_endpoint":                              i + "/oidc/userinfo",
		"jwks_uri":                                       i + "/oidc/jwks",
		"end_session_endpoint":                           i + "/oidc/logout",
		"response_types_supported":                       []string{"code"},
		"response_modes_supported":                       []string{"query"},
		"grant_types_supported":                          []string{"authorization_code", "refresh_token"},
		"subject_types_supported":                        []string{"public"},
		"id_token_signing_alg_values_supported":          []string{"RS256"},
		"scopes_supported":                               domain.SupportedScopes,
		"token_endpoint_auth_methods_supported":          []string{"none", "client_secret_basic", "client_secret_post"},
		"code_challenge_methods_supported":               []string{"S256"},
		"claims_supported":                               []string{"sub", "iss", "aud", "exp", "iat", "auth_time", "nonce", "email", "email_verified", "name"},
		"authorization_response_iss_parameter_supported": true,
	}
}

// AuthorizeRequest is a validated /authorize request.
type AuthorizeRequest struct {
	Client        *domain.Client
	RedirectURI   string
	State         string
	Nonce         string
	Scope         string
	CodeChallenge string
}

// AuthorizeError is a failed /authorize request. When Redirect is false the redirect_uri cannot be trusted,
// so the error must be shown to the user instead of bounced to the client.
type AuthorizeError struct {
	Code        string
	Description string
	Redirect    bool
	// Set once the redirect target is trusted.
	RedirectURI string
	State       string
}

func (e *AuthorizeError) Error() string { return e.Code + ": " + e.Description }

// ParseAuthorize validates an /authorize request. q holds the query parameters.
func (s *Service) ParseAuthorize(ctx context.Context, q func(string) string) (*AuthorizeRequest, *AuthorizeError) {
	client, err := s.repo.ClientByID(ctx, q("client_id"))
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, &AuthorizeError{Code: "invalid_request", Description: "Unknown client."}
		}
		return nil, &AuthorizeError{Code: "server_error", Description: "Something went wrong."}
	}
	redirectURI := q("redirect_uri")
	if !client.HasRedirectURI(redirectURI) {
		return nil, &AuthorizeError{Code: "invalid_request", Description: "The redirect URI is not registered for this client."}
	}
	state := q("state")
	fail := func(code, desc string) (*AuthorizeRequest, *AuthorizeError) {
		return nil, &AuthorizeError{Code: code, Description: desc, Redirect: true, RedirectURI: redirectURI, State: state}
	}
	if q("response_type") != "code" {
		return fail("unsupported_response_type", "Only response_type=code is supported.")
	}
	if state == "" {
		return fail("invalid_request", "state is required.")
	}
	scopes := filterScopes(q("scope"))
	if !slices.Contains(scopes, domain.ScopeOpenID) {
		return fail("invalid_scope", "The openid scope is required.")
	}
	challenge := q("code_challenge")
	if challenge == "" {
		return fail("invalid_request", "PKCE is required: send code_challenge.")
	}
	if q("code_challenge_method") != "S256" || !domain.ValidChallenge(challenge) {
		return fail("invalid_request", "code_challenge must be a S256 challenge with code_challenge_method=S256.")
	}
	return &AuthorizeRequest{
		Client:        client,
		RedirectURI:   redirectURI,
		State:         state,
		Nonce:         q("nonce"),
		Scope:         strings.Join(scopes, " "),
		CodeChallenge: challenge,
	}, nil
}

func filterScopes(raw string) []string {
	var out []string
	for _, sc := range strings.Fields(raw) {
		if slices.Contains(domain.SupportedScopes, sc) && !slices.Contains(out, sc) {
			out = append(out, sc)
		}
	}
	return out
}

// IssueCode stores a one-time authorization code for the signed-in user and returns the raw value.
func (s *Service) IssueCode(ctx context.Context, req *AuthorizeRequest, sess *domain.Session) (string, error) {
	code, err := security.RandomToken(32)
	if err != nil {
		return "", err
	}
	err = s.repo.CreateAuthCode(ctx, &domain.AuthCode{
		CodeHash:      security.HashToken(code),
		ClientID:      req.Client.ID,
		UserID:        sess.UserID,
		RedirectURI:   req.RedirectURI,
		CodeChallenge: req.CodeChallenge,
		Nonce:         req.Nonce,
		Scope:         req.Scope,
		AuthTime:      sess.CreatedAt,
		ExpiresAt:     s.opt.Now().Add(s.opt.CodeTTL),
	})
	return code, err
}

// TokenRequest carries the parsed token endpoint parameters.
type TokenRequest struct {
	GrantType    string
	Code         string
	RedirectURI  string
	CodeVerifier string
	RefreshToken string
	ClientID     string
	ClientSecret string
	// BasicAuth is true when the credentials arrived in an Authorization header.
	BasicAuth bool
}

type TokenResponse struct {
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int64  `json:"expires_in"`
	IDToken      string `json:"id_token,omitempty"`
	RefreshToken string `json:"refresh_token,omitempty"`
	Scope        string `json:"scope"`
}

// Token handles the authorization_code and refresh_token grants.
func (s *Service) Token(ctx context.Context, req TokenRequest) (*TokenResponse, *OAuthError) {
	client, e := s.authenticateClient(ctx, req)
	if e != nil {
		return nil, e
	}
	switch req.GrantType {
	case "authorization_code":
		return s.exchangeCode(ctx, client, req)
	case "refresh_token":
		return s.exchangeRefresh(ctx, client, req)
	}
	return nil, oerr(400, "unsupported_grant_type", "Use authorization_code or refresh_token.")
}

func (s *Service) authenticateClient(ctx context.Context, req TokenRequest) (*domain.Client, *OAuthError) {
	invalid := func() *OAuthError {
		e := oerr(401, "invalid_client", "Client authentication failed.")
		if !req.BasicAuth {
			e.Status = 400
		}
		return e
	}
	client, err := s.repo.ClientByID(ctx, req.ClientID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			// Same work as a real secret check, so timing does not reveal registered client ids.
			security.EqualHashes(security.HashToken(req.ClientSecret), security.HashToken("x"))
			return nil, invalid()
		}
		return nil, serverError()
	}
	if client.IsPublic() {
		if req.ClientSecret != "" {
			return nil, invalid()
		}
		return client, nil
	}
	if !security.EqualHashes(security.HashToken(req.ClientSecret), client.SecretHash) {
		return nil, invalid()
	}
	return client, nil
}

func (s *Service) exchangeCode(ctx context.Context, client *domain.Client, req TokenRequest) (*TokenResponse, *OAuthError) {
	badGrant := func(desc string) (*TokenResponse, *OAuthError) {
		return nil, oerr(400, "invalid_grant", desc)
	}
	if req.Code == "" || req.RedirectURI == "" || req.CodeVerifier == "" {
		return nil, oerr(400, "invalid_request", "code, redirect_uri and code_verifier are required.")
	}
	hash := security.HashToken(req.Code)
	ac, err := s.repo.ConsumeAuthCode(ctx, hash)
	switch {
	case errors.Is(err, domain.ErrNotFound):
		return badGrant("Unknown authorization code.")
	case errors.Is(err, domain.ErrReused):
		// Replay: everything the first redemption produced is suspect.
		_ = s.repo.RevokeFamily(ctx, hash)
		return badGrant("Authorization code was already used.")
	case err != nil:
		return nil, serverError()
	}
	if s.opt.Now().After(ac.ExpiresAt) {
		return badGrant("Authorization code expired.")
	}
	if ac.ClientID != client.ID || ac.RedirectURI != req.RedirectURI {
		return badGrant("Authorization code does not match this client or redirect_uri.")
	}
	if !domain.VerifyS256(req.CodeVerifier, ac.CodeChallenge) {
		return badGrant("code_verifier does not match the code_challenge.")
	}
	user, err := s.repo.UserByID(ctx, ac.UserID)
	if err != nil {
		return badGrant("The user no longer exists.")
	}
	return s.mintTokens(ctx, mint{user: user, client: client, scope: ac.Scope, nonce: ac.Nonce, authTime: ac.AuthTime, family: hash})
}

func (s *Service) exchangeRefresh(ctx context.Context, client *domain.Client, req TokenRequest) (*TokenResponse, *OAuthError) {
	badGrant := func(desc string) (*TokenResponse, *OAuthError) {
		return nil, oerr(400, "invalid_grant", desc)
	}
	if req.RefreshToken == "" {
		return nil, oerr(400, "invalid_request", "refresh_token is required.")
	}
	rt, err := s.repo.ConsumeRefreshToken(ctx, security.HashToken(req.RefreshToken))
	switch {
	case errors.Is(err, domain.ErrNotFound):
		return badGrant("Unknown refresh token.")
	case errors.Is(err, domain.ErrReused):
		_ = s.repo.RevokeFamily(ctx, rt.FamilyID)
		return badGrant("Refresh token was already used.")
	case err != nil:
		return nil, serverError()
	}
	if s.opt.Now().After(rt.ExpiresAt) || rt.ClientID != client.ID {
		return badGrant("Refresh token is expired or belongs to another client.")
	}
	user, err := s.repo.UserByID(ctx, rt.UserID)
	if err != nil {
		return badGrant("The user no longer exists.")
	}
	return s.mintTokens(ctx, mint{user: user, client: client, scope: rt.Scope, authTime: rt.AuthTime, family: rt.FamilyID})
}

type mint struct {
	user     *domain.User
	client   *domain.Client
	scope    string
	nonce    string
	authTime time.Time
	family   string
}

type accessClaims struct {
	Scope    string `json:"scope"`
	ClientID string `json:"client_id"`
}

type idClaims struct {
	AuthTime      int64  `json:"auth_time"`
	Nonce         string `json:"nonce,omitempty"`
	Email         string `json:"email,omitempty"`
	EmailVerified *bool  `json:"email_verified,omitempty"`
	Name          string `json:"name,omitempty"`
}

func (s *Service) mintTokens(ctx context.Context, m mint) (*TokenResponse, *OAuthError) {
	now := s.opt.Now()
	scopes := strings.Fields(m.scope)

	jti, err := security.RandomToken(16)
	if err != nil {
		return nil, serverError()
	}
	access, err := s.keys.Sign(typAccessToken,
		jwt.Claims{
			Issuer: s.opt.Issuer, Subject: m.user.ID, Audience: jwt.Audience{m.client.ID},
			IssuedAt: jwt.NewNumericDate(now), Expiry: jwt.NewNumericDate(now.Add(s.opt.AccessTTL)), ID: jti,
		},
		accessClaims{Scope: m.scope, ClientID: m.client.ID},
	)
	if err != nil {
		return nil, serverError()
	}

	resp := &TokenResponse{AccessToken: access, TokenType: "Bearer", ExpiresIn: int64(s.opt.AccessTTL.Seconds()), Scope: m.scope}

	idc := idClaims{AuthTime: m.authTime.Unix(), Nonce: m.nonce}
	if slices.Contains(scopes, domain.ScopeEmail) {
		verified := true // accounts are provisioned by an administrator, never self-registered
		idc.Email, idc.EmailVerified = m.user.Email, &verified
	}
	if slices.Contains(scopes, domain.ScopeProfile) {
		idc.Name = m.user.Name
	}
	resp.IDToken, err = s.keys.Sign(typIDToken,
		jwt.Claims{
			Issuer: s.opt.Issuer, Subject: m.user.ID, Audience: jwt.Audience{m.client.ID},
			IssuedAt: jwt.NewNumericDate(now), Expiry: jwt.NewNumericDate(now.Add(s.opt.IDTTL)),
		},
		idc,
	)
	if err != nil {
		return nil, serverError()
	}

	if slices.Contains(scopes, domain.ScopeOfflineAccess) {
		raw, err := security.RandomToken(32)
		if err != nil {
			return nil, serverError()
		}
		err = s.repo.CreateRefreshToken(ctx, &domain.RefreshToken{
			TokenHash: security.HashToken(raw),
			FamilyID:  m.family,
			ClientID:  m.client.ID,
			UserID:    m.user.ID,
			Scope:     m.scope,
			AuthTime:  m.authTime,
			ExpiresAt: now.Add(s.opt.RefreshTTL),
		})
		if err != nil {
			return nil, serverError()
		}
		resp.RefreshToken = raw
	}
	return resp, nil
}

// UserInfo returns the OIDC userinfo claims for a bearer access token.
func (s *Service) UserInfo(ctx context.Context, accessToken string) (map[string]any, error) {
	var std jwt.Claims
	var ac accessClaims
	if err := s.keys.Verify(accessToken, typAccessToken, &std, &ac); err != nil {
		return nil, err
	}
	if err := std.Validate(jwt.Expected{Issuer: s.opt.Issuer, Time: s.opt.Now()}); err != nil {
		return nil, err
	}
	user, err := s.repo.UserByID(ctx, std.Subject)
	if err != nil {
		return nil, err
	}
	scopes := strings.Fields(ac.Scope)
	out := map[string]any{"sub": user.ID}
	if slices.Contains(scopes, domain.ScopeEmail) {
		out["email"], out["email_verified"] = user.Email, true
	}
	if slices.Contains(scopes, domain.ScopeProfile) {
		out["name"] = user.Name
	}
	return out, nil
}

// ResolveLogout decides where an end-session request may send the browser afterwards.
// It returns "" unless post_logout_redirect_uri is registered for the client named by the hint.
func (s *Service) ResolveLogout(ctx context.Context, idTokenHint, clientID, postLogoutURI string) string {
	if postLogoutURI == "" {
		return ""
	}
	if idTokenHint != "" {
		var std jwt.Claims
		// An expired token is a fine hint; only the signature matters here.
		if err := s.keys.Verify(idTokenHint, typIDToken, &std); err != nil || std.Issuer != s.opt.Issuer || len(std.Audience) != 1 {
			return ""
		}
		if clientID != "" && clientID != std.Audience[0] {
			return ""
		}
		clientID = std.Audience[0]
	}
	if clientID == "" {
		return ""
	}
	client, err := s.repo.ClientByID(ctx, clientID)
	if err != nil || !client.HasPostLogoutURI(postLogoutURI) {
		return ""
	}
	return postLogoutURI
}
