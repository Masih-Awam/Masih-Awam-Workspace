// Package oidcclient implements the single built-in Masih Awam Nexus
// OAuth 2.0 Device Authorization Grant (RFC 8628) pairing client and the
// server-side sealed session cookie helpers used by Workspace.
//
// Production upstream identity is fixed to the official Nexus issuer with the
// built-in public client ID "workspace". Test providers are injected through
// NewClient in package tests only; there is no production environment override.
package oidcclient

import (
	"crypto"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

const (
	// DefaultIssuer is the official, non-configurable Masih Awam Nexus issuer.
	DefaultIssuer = "https://masihawam.com/oidc"
	// ClientID is the built-in public native Nexus client. It has no secret.
	ClientID = "workspace"
	// DeviceScope is the minimum scope needed to verify the account's stable
	// subject and profile through discovered UserInfo. It deliberately omits
	// offline_access and account:read.
	DeviceScope = "openid email profile"
	// SessionProvenanceDevice marks sessions minted by this device pairing flow.
	SessionProvenanceDevice = "nexus_device_v1"
	// SessionLifetime is the Workspace lifetime of a verified local session.
	SessionLifetime = 8 * time.Hour

	deviceGrantType      = "urn:ietf:params:oauth:grant-type:device_code"
	defaultPollInterval  = 5 * time.Second
	maxProviderInterval  = 7 * 24 * time.Hour
	maxSafeDelay         = 7 * 24 * time.Hour
	maxDeviceExpiresIn   = 3600 * time.Second
	maxDiscoveryBytes    = 1 << 20
	maxTokenResponseSize = 128 << 10
	maxUserinfoBytes     = 1 << 20
	maxJWKSBytes         = 1 << 20
	maxTokenLength       = 32 << 10
	httpTimeout          = 10 * time.Second
)

var (
	ErrOIDCUnavailable  = errors.New("oidc provider unavailable")
	ErrInvalidAuthState = errors.New("invalid or expired authentication state")
	ErrProviderResponse = errors.New("invalid oidc provider response")
	ErrProviderRedirect = errors.New("oidc provider redirect refused")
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

// AuthSession holds the server-side sealed BFF session state. It never stores
// upstream access or refresh tokens. IDToken is retained only when GitHub
// broker mode is configured and the provider returned a verified ID token; it
// is used solely as the existing broker Authorization bearer, never exposed to
// browser JavaScript and never used as a Nexus API credential.
type AuthSession struct {
	User       AuthUser               `json:"user"`
	Issuer     string                 `json:"issuer"`
	Provenance string                 `json:"provenance"`
	ExpiresAt  time.Time              `json:"expiresAt"`
	Desktop    *DesktopSessionBinding `json:"desktop,omitempty"`
	// BrowserID and BrowserEpoch bind a sealed session to the established
	// stable browser credential and its server-side issuance revocation epoch.
	BrowserID    string `json:"browserId,omitempty"`
	BrowserEpoch uint64 `json:"browserEpoch,omitempty"`
	// IDToken is populated only for the optional GitHub broker bearer path;
	// device status drops it before sealing unless broker mode is configured.
	IDToken string `json:"idToken,omitempty"`
}

// Config holds the fixed upstream settings plus the Workspace public origin
// and the local cookie sealing secret. Upstream RP settings cannot be set here
// from environment variables.
type Config struct {
	Issuer        string
	PublicOrigin  string
	SessionSecret []byte
}

// DiscoveryDoc is the validated subset of the provider's OpenID configuration.
type DiscoveryDoc struct {
	Issuer                      string `json:"issuer"`
	DeviceAuthorizationEndpoint string `json:"device_authorization_endpoint"`
	TokenEndpoint               string `json:"token_endpoint"`
	RevocationEndpoint          string `json:"revocation_endpoint"`
	JWKSURI                     string `json:"jwks_uri"`
	UserinfoEndpoint            string `json:"userinfo_endpoint"`
}

// DeviceAuthorization is the bounded public/secret response from the device
// authorization endpoint. DeviceCode is secret and must never leave the server.
type DeviceAuthorization struct {
	DeviceCode              string `json:"device_code"`
	UserCode                string `json:"user_code"`
	VerificationURI         string `json:"verification_uri"`
	VerificationURIComplete string `json:"verification_uri_complete,omitempty"`
	ExpiresIn               int    `json:"expires_in"`
	Interval                int    `json:"interval,omitempty"`
}

// DevicePollStatus classifies one device token poll.
type DevicePollStatus string

const (
	DevicePollPending   DevicePollStatus = "pending"
	DevicePollSlowDown  DevicePollStatus = "slow_down"
	DevicePollComplete  DevicePollStatus = "complete"
	DevicePollDenied    DevicePollStatus = "denied"
	DevicePollExpired   DevicePollStatus = "expired"
	DevicePollTransient DevicePollStatus = "transient"
	DevicePollError     DevicePollStatus = "error"
)

// DevicePollResult is the bounded outcome of a token poll. ErrorCode is a
// sanitized code safe for local diagnostics; it never includes provider bodies.
type DevicePollResult struct {
	Status     DevicePollStatus
	RetryAfter time.Duration
	ErrorCode  string
	Session    *AuthSession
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

// Client implements the Nexus Device Authorization Flow and JWS identity
// verification for the fixed public Workspace client.
type Client struct {
	cfg        Config
	httpClient *http.Client
	aead       cipher.AEAD

	mu        sync.RWMutex
	discovery *DiscoveryDoc
	jwks      map[string]crypto.PublicKey
	now       func() time.Time
}

// RetiredEnvKeys lists the legacy upstream relying-party settings. They are
// ignored; values are never logged or used.
var RetiredEnvKeys = []string{
	"OIDC_ISSUER", "NEXUS_OIDC_ISSUER",
	"OIDC_CLIENT_ID", "NEXUS_OIDC_CLIENT_ID",
	"OIDC_CLIENT_SECRET", "NEXUS_OIDC_CLIENT_SECRET",
	"OIDC_REDIRECT_URI", "NEXUS_OIDC_REDIRECT_URI",
	"OIDC_AUTH_MODE", "NEXUS_OIDC_AUTH_MODE",
}

// LegacyEnvWarnings returns one warning per non-empty retired upstream setting.
// Only variable names are returned, never their values.
func LegacyEnvWarnings() []string {
	var warnings []string
	for _, key := range RetiredEnvKeys {
		if strings.TrimSpace(os.Getenv(key)) != "" {
			warnings = append(warnings, key+" is retired and ignored; Workspace now uses built-in Nexus device pairing")
		}
	}
	return warnings
}

// LoadConfigFromEnv returns the fixed official Nexus configuration. Legacy
// upstream OIDC environment variables are deliberately not read.
func LoadConfigFromEnv(publicOrigin string) Config {
	origin := strings.TrimRight(strings.TrimSpace(publicOrigin), "/")
	if origin == "" {
		origin = "http://localhost:8787"
	}
	return Config{
		Issuer:        DefaultIssuer,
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

func isLoopbackHost(host string) bool {
	h := strings.ToLower(strings.Trim(strings.TrimSpace(host), "[]"))
	if h == "localhost" {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

func normalizeIssuer(raw string) (string, string, error) {
	issuer := strings.TrimRight(strings.TrimSpace(raw), "/")
	if issuer == "" {
		issuer = DefaultIssuer
	}
	if issuer == DefaultIssuer {
		return issuer, "https://masihawam.com", nil
	}
	u, err := url.Parse(issuer)
	if err != nil || u.Scheme == "" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", "", fmt.Errorf("%w: invalid issuer", ErrOIDCUnavailable)
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "https" && !(scheme == "http" && isLoopbackHost(u.Hostname())) {
		return "", "", fmt.Errorf("%w: issuer must use https or loopback http", ErrOIDCUnavailable)
	}
	if strings.Contains(u.Path, "..") {
		return "", "", fmt.Errorf("%w: unsafe issuer path", ErrOIDCUnavailable)
	}
	u.Scheme = scheme
	u.Host = strings.ToLower(u.Host)
	issuer = strings.TrimRight(u.String(), "/")
	return issuer, u.Scheme + "://" + u.Host, nil
}

func validateProviderEndpoint(raw string, issuerURL *url.URL, defaultIssuer bool, allowQuery bool) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || len(trimmed) > 2048 {
		return "", fmt.Errorf("%w: missing or oversized provider endpoint", ErrProviderResponse)
	}
	u, err := url.Parse(trimmed)
	if err != nil || !u.IsAbs() || u.Host == "" || u.User != nil || u.Fragment != "" {
		return "", fmt.Errorf("%w: unsafe provider endpoint", ErrProviderResponse)
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "https" && !(scheme == "http" && isLoopbackHost(u.Hostname())) {
		return "", fmt.Errorf("%w: provider endpoint must use https", ErrProviderResponse)
	}
	if scheme != issuerURL.Scheme || !strings.EqualFold(u.Host, issuerURL.Host) {
		return "", fmt.Errorf("%w: provider endpoint must share issuer origin", ErrProviderResponse)
	}
	if defaultIssuer && (scheme != "https" || !strings.EqualFold(u.Host, "masihawam.com")) {
		return "", fmt.Errorf("%w: provider endpoint does not match official Nexus origin", ErrProviderResponse)
	}
	if u.Path == "" || strings.Contains(u.Path, "..") {
		return "", fmt.Errorf("%w: invalid provider endpoint path", ErrProviderResponse)
	}
	if !allowQuery && u.RawQuery != "" {
		return "", fmt.Errorf("%w: provider endpoint must not include query", ErrProviderResponse)
	}
	return u.String(), nil
}

// NewClient creates a device-flow client. Tests may inject a local provider
// URL through Config directly; production uses LoadConfigFromEnv.
func NewClient(cfg Config, httpClient *http.Client) (*Client, error) {
	issuer, publicOrigin, err := normalizeIssuer(cfg.Issuer)
	if err != nil {
		return nil, err
	}
	cfg.Issuer = issuer
	cfg.PublicOrigin = strings.TrimRight(strings.TrimSpace(cfg.PublicOrigin), "/")
	if cfg.PublicOrigin == "" {
		cfg.PublicOrigin = "http://localhost:8787"
	}
	_ = publicOrigin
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
		httpClient = &http.Client{Timeout: httpTimeout}
	}
	clientCopy := *httpClient
	if clientCopy.Timeout == 0 {
		clientCopy.Timeout = httpTimeout
	}
	clientCopy.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		return ErrProviderRedirect
	}
	return &Client{
		cfg:        cfg,
		httpClient: &clientCopy,
		aead:       aead,
		jwks:       make(map[string]crypto.PublicKey),
		now:        func() time.Time { return time.Now().UTC() },
	}, nil
}

// Config returns the active configuration.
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
	if !strings.HasPrefix(trimmed, "/") || strings.HasPrefix(trimmed, "//") || strings.HasPrefix(trimmed, "\\") || strings.HasPrefix(trimmed, "/\\") {
		return "/projects"
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Scheme != "" || u.Host != "" || u.User != nil {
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

func readLimited(r io.Reader, max int64) ([]byte, error) {
	if max <= 0 {
		return nil, ErrProviderResponse
	}
	limited := io.LimitReader(r, max+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > max {
		return nil, fmt.Errorf("%w: response too large", ErrProviderResponse)
	}
	return data, nil
}

func (c *Client) nowUTC() time.Time {
	if c.now != nil {
		return c.now().UTC()
	}
	return time.Now().UTC()
}
