package nexus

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
	"sync"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
)

// Config says where Nexus is and who the Workspace is to it.
type Config struct {
	// PublicURL is Nexus as browsers open it; its /oidc is the issuer.
	PublicURL string
	// InternalURL is Nexus as this server reaches it (e.g. over a container network). Empty means PublicURL.
	InternalURL  string
	ClientID     string
	ClientSecret string
	// RedirectURI is the Workspace's callback, registered at Nexus.
	RedirectURI string
}

// Scopes the Workspace asks for: identity, resource-specific API scopes (ai:chat, account:read),
// and offline_access for refresh tokens.
// Ref: RFC 9700 (OAuth 2.0 Security BCP); RFC 8707 (Resource Indicators).
const Scopes = "openid email profile ai:chat account:read offline_access"

var (
	// ErrUnauthorized means Nexus refused the credentials (an expired or revoked link, or a wrong client secret).
	ErrUnauthorized = errors.New("nexus refused the credentials")
	// ErrUnavailable means Nexus could not be reached or answered something unexpected.
	ErrUnavailable = errors.New("nexus is not available")
	// ErrIDToken means the ID token failed verification.
	ErrIDToken = errors.New("nexus ID token is not valid")
)

// Tokens are what Nexus issues for one linked person.
type Tokens struct {
	Access  string
	Refresh string
	Expiry  time.Time
}

// Identity is the person behind the tokens.
type Identity struct {
	Subject string
	Email   string
}

// Client talks to Nexus. It is safe for concurrent use.
type Client struct {
	cfg  Config
	http *http.Client
	now  func() time.Time

	mu   sync.Mutex
	jwks *jose.JSONWebKeySet
}

// New builds a client. Redirects are never followed, so a token is never sent anywhere but Nexus.
func New(cfg Config) *Client {
	cfg.PublicURL = strings.TrimRight(cfg.PublicURL, "/")
	cfg.InternalURL = strings.TrimRight(cfg.InternalURL, "/")
	if cfg.InternalURL == "" {
		cfg.InternalURL = cfg.PublicURL
	}
	return &Client{
		cfg: cfg,
		http: &http.Client{
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		now: time.Now,
	}
}

// PublicURL returns the configured browser-facing Nexus base URL.
func (c *Client) PublicURL() string { return c.cfg.PublicURL }

// ClientID returns the OAuth 2.0 client identifier used with Nexus.
func (c *Client) ClientID() string { return c.cfg.ClientID }

// Issuer is the OpenID issuer the ID tokens must carry.
func (c *Client) Issuer() string { return c.cfg.PublicURL + "/oidc" }

// Resource is the RFC 8707 OAuth 2.0 resource indicator URI for Nexus API endpoints.
func (c *Client) Resource() string { return c.cfg.PublicURL + "/api" }

// AuthorizeURL is where the browser goes to link the account. prompt=consent is what lets Nexus issue a refresh
// token; Nexus grants it without a screen because the Workspace is one of its own apps.
func (c *Client) AuthorizeURL(state, nonce, challenge string) string {
	q := url.Values{
		"client_id":             {c.cfg.ClientID},
		"redirect_uri":          {c.cfg.RedirectURI},
		"response_type":         {"code"},
		"scope":                 {Scopes},
		"resource":              {c.Resource()},
		"prompt":                {"consent"},
		"state":                 {state},
		"nonce":                 {nonce},
		"code_challenge":        {challenge},
		"code_challenge_method": {"S256"},
	}
	return c.Issuer() + "/auth?" + q.Encode()
}

type tokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	IDToken      string `json:"id_token"`
	ExpiresIn    int64  `json:"expires_in"`
}

func (c *Client) token(ctx context.Context, form url.Values) (*tokenResponse, error) {
	if c.cfg.ClientSecret == "" {
		// Public native client (RFC 8252 / RFC 6749 §4.1.3): pass client_id in form body, no secret.
		form.Set("client_id", c.cfg.ClientID)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.InternalURL+"/oidc/token", strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	if c.cfg.ClientSecret != "" {
		req.SetBasicAuth(url.QueryEscape(c.cfg.ClientID), url.QueryEscape(c.cfg.ClientSecret))
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusBadRequest || resp.StatusCode == http.StatusUnauthorized {
		return nil, ErrUnauthorized
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: token endpoint answered %d", ErrUnavailable, resp.StatusCode)
	}
	var out tokenResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out); err != nil || out.AccessToken == "" {
		return nil, fmt.Errorf("%w: unreadable token response", ErrUnavailable)
	}
	return &out, nil
}

func (c *Client) tokens(t *tokenResponse) Tokens {
	expires := time.Duration(t.ExpiresIn) * time.Second
	if expires <= 0 {
		expires = 5 * time.Minute
	}
	return Tokens{Access: t.AccessToken, Refresh: t.RefreshToken, Expiry: c.now().Add(expires)}
}

// Exchange redeems the authorization code, verifies the ID token (signature, issuer, audience, expiry, nonce) and
// asks Nexus who the person is.
func (c *Client) Exchange(ctx context.Context, code, verifier, nonce string) (Tokens, Identity, error) {
	if nonce == "" {
		return Tokens{}, Identity{}, ErrIDToken
	}
	t, err := c.token(ctx, url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {c.cfg.RedirectURI},
		"code_verifier": {verifier},
		"resource":      {c.Resource()},
	})
	if err != nil {
		return Tokens{}, Identity{}, err
	}
	if t.RefreshToken == "" {
		return Tokens{}, Identity{}, fmt.Errorf("%w: no refresh token was issued", ErrUnavailable)
	}
	sub, err := c.verifyIDToken(ctx, t.IDToken, nonce)
	if err != nil {
		return Tokens{}, Identity{}, err
	}
	who, err := c.userinfo(ctx, t.AccessToken)
	if err != nil {
		return Tokens{}, Identity{}, err
	}
	if who.Subject != sub {
		return Tokens{}, Identity{}, fmt.Errorf("%w: userinfo subject differs", ErrIDToken)
	}
	return c.tokens(t), who, nil
}

// Refresh trades the refresh token for new tokens. Nexus rotates refresh tokens, so callers must store the new one
// and must never refresh the same link twice at once.
func (c *Client) Refresh(ctx context.Context, refresh string) (Tokens, error) {
	t, err := c.token(ctx, url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {refresh},
		"resource":      {c.Resource()},
	})
	if err != nil {
		return Tokens{}, err
	}
	out := c.tokens(t)
	if out.Refresh == "" {
		out.Refresh = refresh
	}
	return out, nil
}

// Revoke tells Nexus to forget the refresh token (and with it the link's grant). Best effort.
func (c *Client) Revoke(ctx context.Context, refresh string) error {
	form := url.Values{"token": {refresh}, "token_type_hint": {"refresh_token"}}
	if c.cfg.ClientSecret == "" {
		form.Set("client_id", c.cfg.ClientID)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.InternalURL+"/oidc/token/revocation", strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	if c.cfg.ClientSecret != "" {
		req.SetBasicAuth(url.QueryEscape(c.cfg.ClientID), url.QueryEscape(c.cfg.ClientSecret))
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	_ = resp.Body.Close()
	return nil
}

// Call makes an API request to Nexus as the linked person. The caller closes the response body.
type traceContextKey struct{}

// TraceHeaders carries W3C traceparent and request ID across Nexus API calls.
type TraceHeaders struct {
	Traceparent string
	RequestID   string
}

// WithTraceContext attaches W3C traceparent and X-Request-Id to ctx for outbound Nexus requests.
func WithTraceContext(ctx context.Context, traceparent, requestID string) context.Context {
	return context.WithValue(ctx, traceContextKey{}, TraceHeaders{Traceparent: traceparent, RequestID: requestID})
}

// TraceFromContext extracts outbound trace headers from ctx if present.
func TraceFromContext(ctx context.Context) (TraceHeaders, bool) {
	v, ok := ctx.Value(traceContextKey{}).(TraceHeaders)
	return v, ok
}

func (c *Client) Call(ctx context.Context, method, path, access string, body []byte) (*http.Response, error) {
	var r io.Reader
	if body != nil {
		r = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.cfg.InternalURL+path, r)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+access)
	if th, ok := TraceFromContext(ctx); ok {
		if th.Traceparent != "" {
			req.Header.Set("traceparent", th.Traceparent)
		}
		if th.RequestID != "" {
			req.Header.Set("X-Request-Id", th.RequestID)
		}
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	return resp, nil
}

// Public reads a public file of Nexus (its static assets) without any credential: no token is sent, and redirects are
// not followed. The caller checks the status and the content.
func (c *Client) Public(ctx context.Context, path string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.cfg.InternalURL+path, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	return resp, nil
}

func (c *Client) userinfo(ctx context.Context, access string) (Identity, error) {
	resp, err := c.Call(ctx, http.MethodGet, "/api/v1/me", access, nil)
	if err != nil {
		return Identity{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return Identity{}, fmt.Errorf("%w: account lookup answered %d", ErrUnavailable, resp.StatusCode)
	}
	var who struct {
		Sub   string `json:"sub"`
		ID    string `json:"id"`
		Email string `json:"email"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<16)).Decode(&who); err != nil {
		return Identity{}, fmt.Errorf("%w: unreadable account response", ErrUnavailable)
	}
	subject := who.Sub
	if subject == "" {
		subject = who.ID
	}
	if subject == "" {
		return Identity{}, fmt.Errorf("%w: missing subject in account response", ErrUnavailable)
	}
	return Identity{Subject: subject, Email: who.Email}, nil
}

func (c *Client) keys(ctx context.Context, refresh bool) (*jose.JSONWebKeySet, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.jwks != nil && !refresh {
		return c.jwks, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.cfg.InternalURL+"/oidc/jwks", nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer func() { _ = resp.Body.Close() }()
	var set jose.JSONWebKeySet
	if resp.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&set) != nil {
		return nil, fmt.Errorf("%w: unreadable JWKS", ErrUnavailable)
	}
	c.jwks = &set
	return c.jwks, nil
}

func (c *Client) verifyIDToken(ctx context.Context, raw, nonce string) (string, error) {
	tok, err := jwt.ParseSigned(raw, []jose.SignatureAlgorithm{jose.RS256})
	if err != nil || len(tok.Headers) != 1 {
		return "", ErrIDToken
	}
	kid := tok.Headers[0].KeyID
	set, err := c.keys(ctx, false)
	if err != nil {
		return "", err
	}
	found := set.Key(kid)
	if len(found) == 0 {
		// The signing key may have rotated since the keys were cached.
		if set, err = c.keys(ctx, true); err != nil {
			return "", err
		}
		if found = set.Key(kid); len(found) == 0 {
			return "", ErrIDToken
		}
	}
	var std jwt.Claims
	var extra struct {
		Nonce string `json:"nonce"`
	}
	if err := tok.Claims(found[0].Key, &std, &extra); err != nil {
		return "", ErrIDToken
	}
	expected := jwt.Expected{Issuer: c.Issuer(), AnyAudience: jwt.Audience{c.cfg.ClientID}, Time: c.now()}
	if err := std.ValidateWithLeeway(expected, time.Minute); err != nil || extra.Nonce != nonce || std.Subject == "" {
		return "", ErrIDToken
	}
	return std.Subject, nil
}
