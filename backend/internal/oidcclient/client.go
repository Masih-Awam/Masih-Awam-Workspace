// Package oidcclient implements an OIDC Relying Party BFF client (Authorization Code + PKCE S256,
// RFC 9700 mix-up & open-redirect defenses, JWKS signature verification, AES-256-GCM sealed cookies,
// and RP-Initiated Logout) for Masih Awam Nexus SSO.
package oidcclient

import (
	"context"
	"crypto"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

const DefaultIssuer = "https://masihawam.com/oidc"

var (
	ErrOIDCUnavailable  = errors.New("oidc provider unavailable")
	ErrInvalidAuthState = errors.New("invalid or expired authentication state")
)

// AuthUser represents the authenticated Masih Awam Nexus identity claims.
type AuthUser struct {
	Sub           string `json:"sub"`
	Name          string `json:"name"`
	Email         string `json:"email"`
	EmailVerified bool   `json:"emailVerified"`
}

// DesktopSessionBinding binds a desktop-issued sealed session to the
// authoritative desktop instance/generation registry. Web-issued sessions omit it.
type DesktopSessionBinding struct {
	InstanceID string `json:"instanceId"`
	Generation string `json:"generation"`
}

// AuthSession holds the server-side sealed BFF session state.
type AuthSession struct {
	User      AuthUser               `json:"user"`
	IDToken   string                 `json:"idToken"`
	ExpiresAt time.Time              `json:"expiresAt"`
	Desktop   *DesktopSessionBinding `json:"desktop,omitempty"`
}

// Config holds the OIDC relying-party settings for Masih Awam Nexus.
type Config struct {
	Issuer        string
	ClientID      string
	ClientSecret  string
	RedirectURI   string
	PublicOrigin  string
	SessionSecret []byte
}

// DiscoveryDoc represents the OIDC Provider metadata (/.well-known/openid-configuration).
type DiscoveryDoc struct {
	Issuer                string `json:"issuer"`
	AuthorizationEndpoint string `json:"authorization_endpoint"`
	TokenEndpoint         string `json:"token_endpoint"`
	JWKSURI               string `json:"jwks_uri"`
	UserinfoEndpoint      string `json:"userinfo_endpoint"`
	EndSessionEndpoint    string `json:"end_session_endpoint"`
}

// Transaction stores PKCE/CSRF parameters sealed inside a short-lived HttpOnly cookie.
type Transaction struct {
	State       string    `json:"state"`
	Nonce       string    `json:"nonce"`
	Verifier    string    `json:"verifier"`
	ReturnTo    string    `json:"returnTo"`
	DesktopTxID string    `json:"desktopTxId,omitempty"`
	ExpiresAt   time.Time `json:"expiresAt"`
}

type jwkKey struct {
	Kty string `json:"kty"`
	Kid string `json:"kid"`
	Use string `json:"use"`
	Alg string `json:"alg"`
	N   string `json:"n"`
	E   string `json:"e"`
	Crv string `json:"crv"`
	X   string `json:"x"`
	Y   string `json:"y"`
}

type jwksResponse struct {
	Keys []jwkKey `json:"keys"`
}

// Client implements OIDC Authorization Code Flow + PKCE (S256), JWS verification, and RP-Initiated Logout.
type Client struct {
	cfg        Config
	httpClient *http.Client
	aead       cipher.AEAD

	mu        sync.RWMutex
	discovery *DiscoveryDoc
	jwks      map[string]crypto.PublicKey
}

func envOr(primary, fallback, def string) string {
	if v := strings.TrimSpace(os.Getenv(primary)); v != "" {
		return v
	}
	if fallback != "" {
		if v := strings.TrimSpace(os.Getenv(fallback)); v != "" {
			return v
		}
	}
	return def
}

// LoadConfigFromEnv reads OIDC settings from environment variables with Masih Awam Nexus defaults.
func LoadConfigFromEnv(publicOrigin string) Config {
	origin := strings.TrimRight(strings.TrimSpace(publicOrigin), "/")
	if origin == "" {
		origin = "http://localhost:8787"
	}
	issuer := strings.TrimRight(envOr("OIDC_ISSUER", "NEXUS_OIDC_ISSUER", DefaultIssuer), "/")
	if issuer == "" {
		issuer = DefaultIssuer
	}
	clientID := envOr("OIDC_CLIENT_ID", "NEXUS_OIDC_CLIENT_ID", "workspace")
	clientSecret := envOr("OIDC_CLIENT_SECRET", "NEXUS_OIDC_CLIENT_SECRET", "")
	redirectURI := envOr("OIDC_REDIRECT_URI", "NEXUS_OIDC_REDIRECT_URI", origin+"/api/v1/auth/callback")

	return Config{
		Issuer:        issuer,
		ClientID:      clientID,
		ClientSecret:  clientSecret,
		RedirectURI:   redirectURI,
		PublicOrigin:  origin,
		SessionSecret: DecodeSessionSecret(os.Getenv("SESSION_SECRET")),
	}
}

// DecodeSessionSecret parses a 32-byte hex/base64 secret or generates an ephemeral 32-byte key.
func DecodeSessionSecret(raw string) []byte {
	trimmed := strings.TrimSpace(raw)
	if len(trimmed) == 64 {
		if b, err := hex.DecodeString(trimmed); err == nil && len(b) == 32 {
			return b
		}
	}
	if trimmed != "" {
		if b, err := base64.StdEncoding.DecodeString(trimmed); err == nil && len(b) == 32 {
			return b
		}
		if b, err := base64.RawURLEncoding.DecodeString(trimmed); err == nil && len(b) == 32 {
			return b
		}
	}
	ephemeral := make([]byte, 32)
	_, _ = rand.Read(ephemeral)
	return ephemeral
}

// NewClient creates a configured OIDC BFF client.
func NewClient(cfg Config, httpClient *http.Client) (*Client, error) {
	secret := cfg.SessionSecret
	if len(secret) != 32 {
		secret = DecodeSessionSecret("")
	}
	block, err := aes.NewCipher(secret)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 10 * time.Second}
	}
	return &Client{
		cfg:        cfg,
		httpClient: httpClient,
		aead:       aead,
		jwks:       make(map[string]crypto.PublicKey),
	}, nil
}

// Config returns the active OIDC client configuration.
func (c *Client) Config() Config { return c.cfg }

// IsHTTPS reports whether the configured public origin uses HTTPS.
func (c *Client) IsHTTPS() bool {
	return strings.HasPrefix(strings.ToLower(c.cfg.PublicOrigin), "https://")
}

// SafeReturnTo restricts post-login redirects to same-origin relative paths (RFC 9700).
func SafeReturnTo(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || len(trimmed) > 1024 {
		return "/projects"
	}
	if !strings.HasPrefix(trimmed, "/") || strings.HasPrefix(trimmed, "//") || strings.HasPrefix(trimmed, "/\\") {
		return "/projects"
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Scheme != "" || u.Host != "" {
		return "/projects"
	}
	if u.Path == "/login" || strings.HasPrefix(u.Path, "/api/v1/auth/") {
		return "/projects"
	}
	return trimmed
}

// Seal encrypts and authenticates arbitrary bytes for HttpOnly cookie storage.
func (c *Client) Seal(plain []byte) (string, error) {
	nonce := make([]byte, c.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	sealed := c.aead.Seal(nonce, nonce, plain, nil)
	return base64.RawURLEncoding.EncodeToString(sealed), nil
}

// Open decrypts and verifies a cookie payload created by Seal.
func (c *Client) Open(token string) ([]byte, error) {
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(token))
	if err != nil {
		return nil, ErrInvalidAuthState
	}
	ns := c.aead.NonceSize()
	if len(raw) < ns {
		return nil, ErrInvalidAuthState
	}
	plain, err := c.aead.Open(nil, raw[:ns], raw[ns:], nil)
	if err != nil {
		return nil, ErrInvalidAuthState
	}
	return plain, nil
}

func randomBase64URL(nBytes int) (string, error) {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// Discover fetches and caches the OIDC discovery document.
func (c *Client) Discover(ctx context.Context) (*DiscoveryDoc, error) {
	c.mu.RLock()
	cached := c.discovery
	c.mu.RUnlock()
	if cached != nil {
		return cached, nil
	}

	issuerURL := strings.TrimRight(c.cfg.Issuer, "/")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, issuerURL+"/.well-known/openid-configuration", nil)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrOIDCUnavailable, err)
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrOIDCUnavailable, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: discovery returned %d", ErrOIDCUnavailable, resp.StatusCode)
	}

	var doc DiscoveryDoc
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&doc); err != nil {
		return nil, fmt.Errorf("%w: invalid discovery JSON", ErrOIDCUnavailable)
	}
	if doc.Issuer == "" || doc.AuthorizationEndpoint == "" || doc.TokenEndpoint == "" || doc.JWKSURI == "" {
		return nil, fmt.Errorf("%w: incomplete discovery metadata", ErrOIDCUnavailable)
	}
	if doc.Issuer != issuerURL {
		return nil, fmt.Errorf("%w: discovery issuer mismatch", ErrOIDCUnavailable)
	}

	c.mu.Lock()
	c.discovery = &doc
	c.mu.Unlock()
	return &doc, nil
}

// StartTransaction builds a PKCE S256 authorization URL and its sealed transaction state.
func (c *Client) StartTransaction(ctx context.Context, returnTo string) (Transaction, string, error) {
	return c.startTransaction(ctx, returnTo, "")
}

// StartDesktopTransaction builds a PKCE S256 authorization URL tied to a
// server-side desktop handoff transaction. The desktop transaction id never
// replaces OIDC state, PKCE, or nonce verification.
func (c *Client) StartDesktopTransaction(ctx context.Context, returnTo, desktopTxID string) (Transaction, string, error) {
	if strings.TrimSpace(desktopTxID) == "" {
		return Transaction{}, "", errors.New("desktop transaction id is required")
	}
	return c.startTransaction(ctx, returnTo, strings.TrimSpace(desktopTxID))
}

func (c *Client) startTransaction(ctx context.Context, returnTo, desktopTxID string) (Transaction, string, error) {
	doc, err := c.Discover(ctx)
	if err != nil {
		return Transaction{}, "", err
	}
	state, err := randomBase64URL(16)
	if err != nil {
		return Transaction{}, "", err
	}
	nonce, err := randomBase64URL(16)
	if err != nil {
		return Transaction{}, "", err
	}
	verifier, err := randomBase64URL(32)
	if err != nil {
		return Transaction{}, "", err
	}
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])

	tx := Transaction{
		State:       state,
		Nonce:       nonce,
		Verifier:    verifier,
		ReturnTo:    SafeReturnTo(returnTo),
		DesktopTxID: desktopTxID,
		ExpiresAt:   time.Now().UTC().Add(10 * time.Minute),
	}

	u, err := url.Parse(doc.AuthorizationEndpoint)
	if err != nil {
		return Transaction{}, "", fmt.Errorf("%w: bad authorization_endpoint", ErrOIDCUnavailable)
	}
	q := u.Query()
	q.Set("client_id", c.cfg.ClientID)
	q.Set("redirect_uri", c.cfg.RedirectURI)
	q.Set("response_type", "code")
	q.Set("scope", "openid email profile")
	q.Set("state", state)
	q.Set("nonce", nonce)
	q.Set("code_challenge", challenge)
	q.Set("code_challenge_method", "S256")
	u.RawQuery = q.Encode()

	return tx, u.String(), nil
}

// ExchangeAndVerify redeems the authorization code using PKCE, verifies the ID token signature & claims, and returns an AuthSession.
func (c *Client) ExchangeAndVerify(ctx context.Context, code, verifier, expectedNonce string) (*AuthSession, error) {
	doc, err := c.Discover(ctx)
	if err != nil {
		return nil, err
	}

	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", code)
	form.Set("redirect_uri", c.cfg.RedirectURI)
	form.Set("code_verifier", verifier)
	if c.cfg.ClientSecret == "" {
		form.Set("client_id", c.cfg.ClientID)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, doc.TokenEndpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if c.cfg.ClientSecret != "" {
		req.SetBasicAuth(c.cfg.ClientID, c.cfg.ClientSecret)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: token exchange failed: %v", ErrOIDCUnavailable, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("token endpoint returned HTTP %d", resp.StatusCode)
	}

	var tokenRes struct {
		AccessToken string `json:"access_token"`
		IDToken     string `json:"id_token"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&tokenRes); err != nil {
		return nil, err
	}
	if tokenRes.IDToken == "" {
		return nil, errors.New("missing id_token in token response")
	}

	claims, err := c.verifyIDToken(ctx, doc, tokenRes.IDToken, expectedNonce)
	if err != nil {
		return nil, err
	}

	user := AuthUser{
		Sub:           stringClaim(claims, "sub"),
		Name:          stringClaim(claims, "name"),
		Email:         stringClaim(claims, "email"),
		EmailVerified: boolClaim(claims, "email_verified"),
	}

	if (user.Name == "" || user.Email == "") && doc.UserinfoEndpoint != "" && tokenRes.AccessToken != "" {
		if ui := c.fetchUserinfo(ctx, doc.UserinfoEndpoint, tokenRes.AccessToken); ui != nil {
			if user.Name == "" {
				user.Name = stringClaim(ui, "name")
			}
			if user.Email == "" {
				user.Email = stringClaim(ui, "email")
			}
			if !user.EmailVerified {
				user.EmailVerified = boolClaim(ui, "email_verified")
			}
		}
	}
	if user.Name == "" {
		user.Name = user.Email
	}
	if user.Name == "" {
		user.Name = "Masih Awam Member"
	}

	return &AuthSession{
		User:      user,
		IDToken:   tokenRes.IDToken,
		ExpiresAt: time.Now().UTC().Add(8 * time.Hour),
	}, nil
}

// BuildEndSessionURL constructs the RP-Initiated Logout URL for Masih Awam Nexus.
func (c *Client) BuildEndSessionURL(ctx context.Context, idTokenHint string) string {
	doc, err := c.Discover(ctx)
	var base string
	if err == nil && doc.EndSessionEndpoint != "" {
		base = doc.EndSessionEndpoint
	} else {
		base = strings.TrimRight(c.cfg.Issuer, "/") + "/session/end"
	}
	u, err := url.Parse(base)
	if err != nil {
		return c.cfg.PublicOrigin + "/login"
	}
	q := u.Query()
	q.Set("client_id", c.cfg.ClientID)
	q.Set("post_logout_redirect_uri", strings.TrimRight(c.cfg.PublicOrigin, "/")+"/login")
	if idTokenHint != "" {
		q.Set("id_token_hint", idTokenHint)
	}
	u.RawQuery = q.Encode()
	return u.String()
}

func (c *Client) fetchUserinfo(ctx context.Context, endpoint, accessToken string) map[string]any {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil
	}
	var claims map[string]any
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&claims); err != nil {
		return nil
	}
	return claims
}

func (c *Client) verifyIDToken(ctx context.Context, doc *DiscoveryDoc, rawJWT, expectedNonce string) (map[string]any, error) {
	parts := strings.Split(rawJWT, ".")
	if len(parts) != 3 {
		return nil, errors.New("malformed JWT")
	}
	hdrBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, err
	}
	var header struct {
		Alg string `json:"alg"`
		Kid string `json:"kid"`
	}
	if err := json.Unmarshal(hdrBytes, &header); err != nil {
		return nil, err
	}
	if header.Alg == "" || strings.EqualFold(header.Alg, "none") {
		return nil, errors.New("unsupported JWS alg")
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return nil, err
	}

	pub, err := c.resolveKey(ctx, doc.JWKSURI, header.Kid)
	if err != nil {
		return nil, err
	}
	signingInput := []byte(parts[0] + "." + parts[1])
	if err := verifySignature(header.Alg, pub, signingInput, sig); err != nil {
		return nil, err
	}

	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, err
	}
	var claims map[string]any
	if err := json.Unmarshal(payloadBytes, &claims); err != nil {
		return nil, err
	}

	expectedIss := doc.Issuer
	if expectedIss == "" {
		expectedIss = c.cfg.Issuer
	}
	if stringClaim(claims, "iss") != expectedIss {
		return nil, errors.New("id_token issuer mismatch")
	}
	if !audienceMatches(claims["aud"], c.cfg.ClientID) {
		return nil, errors.New("id_token audience mismatch")
	}
	if exp, ok := floatClaim(claims, "exp"); !ok || time.Now().Unix() >= int64(exp) {
		return nil, errors.New("id_token expired")
	}
	if nbf, ok := floatClaim(claims, "nbf"); ok && time.Now().Unix()+60 < int64(nbf) {
		return nil, errors.New("id_token not yet valid")
	}
	if expectedNonce != "" && stringClaim(claims, "nonce") != expectedNonce {
		return nil, errors.New("id_token nonce mismatch")
	}
	if stringClaim(claims, "sub") == "" {
		return nil, errors.New("id_token missing sub")
	}
	return claims, nil
}

func (c *Client) resolveKey(ctx context.Context, jwksURI, kid string) (crypto.PublicKey, error) {
	c.mu.RLock()
	pub := c.jwks[kid]
	c.mu.RUnlock()
	if pub != nil {
		return pub, nil
	}
	if err := c.refreshJWKS(ctx, jwksURI); err != nil {
		return nil, err
	}
	c.mu.RLock()
	pub = c.jwks[kid]
	if pub == nil && kid == "" {
		for _, k := range c.jwks {
			pub = k
			break
		}
	}
	c.mu.RUnlock()
	if pub == nil {
		return nil, errors.New("matching signing key not found in JWKS")
	}
	return pub, nil
}

func (c *Client) refreshJWKS(ctx context.Context, jwksURI string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, jwksURI, nil)
	if err != nil {
		return err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("JWKS endpoint returned HTTP %d", resp.StatusCode)
	}
	var body jwksResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&body); err != nil {
		return err
	}
	parsed := make(map[string]crypto.PublicKey, len(body.Keys))
	for _, k := range body.Keys {
		if pub, err := parseJWK(k); err == nil {
			parsed[k.Kid] = pub
		}
	}
	c.mu.Lock()
	c.jwks = parsed
	c.mu.Unlock()
	return nil
}

func parseJWK(k jwkKey) (crypto.PublicKey, error) {
	switch k.Kty {
	case "RSA":
		nb, err := base64.RawURLEncoding.DecodeString(k.N)
		if err != nil {
			return nil, err
		}
		eb, err := base64.RawURLEncoding.DecodeString(k.E)
		if err != nil {
			return nil, err
		}
		n := new(big.Int).SetBytes(nb)
		e := int(new(big.Int).SetBytes(eb).Int64())
		if n.BitLen() < 1024 || e <= 0 {
			return nil, errors.New("invalid RSA JWK")
		}
		return &rsa.PublicKey{N: n, E: e}, nil
	case "EC":
		if k.Crv != "P-256" {
			return nil, errors.New("unsupported EC curve")
		}
		xb, err := base64.RawURLEncoding.DecodeString(k.X)
		if err != nil {
			return nil, err
		}
		yb, err := base64.RawURLEncoding.DecodeString(k.Y)
		if err != nil {
			return nil, err
		}
		if len(xb) > 32 || len(yb) > 32 {
			return nil, errors.New("invalid P-256 coordinate length")
		}
		uncompressed := make([]byte, 65)
		uncompressed[0] = 0x04
		copy(uncompressed[1+32-len(xb):33], xb)
		copy(uncompressed[33+32-len(yb):65], yb)
		return ecdsa.ParseUncompressedPublicKey(elliptic.P256(), uncompressed)
	default:
		return nil, errors.New("unsupported JWK key type")
	}
}

func verifySignature(alg string, pub crypto.PublicKey, signingInput, sig []byte) error {
	sum := sha256.Sum256(signingInput)
	switch alg {
	case "RS256":
		rsaPub, ok := pub.(*rsa.PublicKey)
		if !ok {
			return errors.New("key type mismatch for RS256")
		}
		return rsa.VerifyPKCS1v15(rsaPub, crypto.SHA256, sum[:], sig)
	case "ES256":
		ecPub, ok := pub.(*ecdsa.PublicKey)
		if !ok || len(sig) != 64 {
			return errors.New("key or signature mismatch for ES256")
		}
		r := new(big.Int).SetBytes(sig[:32])
		s := new(big.Int).SetBytes(sig[32:])
		if !ecdsa.Verify(ecPub, sum[:], r, s) {
			return errors.New("invalid ES256 signature")
		}
		return nil
	default:
		return fmt.Errorf("unsupported JWS alg %q", alg)
	}
}

func audienceMatches(aud any, clientID string) bool {
	switch v := aud.(type) {
	case string:
		return v == clientID
	case []any:
		for _, item := range v {
			if s, ok := item.(string); ok && s == clientID {
				return true
			}
		}
	}
	return false
}

func stringClaim(m map[string]any, key string) string {
	v, _ := m[key].(string)
	return v
}

func boolClaim(m map[string]any, key string) bool {
	v, _ := m[key].(bool)
	return v
}

func floatClaim(m map[string]any, key string) (float64, bool) {
	v, ok := m[key].(float64)
	return v, ok
}
