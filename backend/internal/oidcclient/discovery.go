package oidcclient

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Discover fetches and caches the validated OIDC discovery document.
func (c *Client) Discover(ctx context.Context) (*DiscoveryDoc, error) {
	c.mu.RLock()
	cached := c.discovery
	c.mu.RUnlock()
	if cached != nil {
		cp := *cached
		return &cp, nil
	}

	issuerURL, err := url.Parse(c.cfg.Issuer)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid issuer", ErrOIDCUnavailable)
	}
	discoveryURL := c.cfg.Issuer + "/.well-known/openid-configuration"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, discoveryURL, nil)
	if err != nil {
		return nil, fmt.Errorf("%w: bad discovery request", ErrOIDCUnavailable)
	}
	req.Header.Set("Accept", "application/json")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		if errors.Is(err, ErrProviderRedirect) {
			return nil, fmt.Errorf("%w: %w", ErrOIDCUnavailable, ErrProviderRedirect)
		}
		return nil, fmt.Errorf("%w: discovery request failed", ErrOIDCUnavailable)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: discovery returned %d", ErrOIDCUnavailable, resp.StatusCode)
	}
	data, err := readLimited(resp.Body, maxDiscoveryBytes)
	if err != nil {
		return nil, fmt.Errorf("%w: discovery response oversized", ErrOIDCUnavailable)
	}
	var doc DiscoveryDoc
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("%w: invalid discovery JSON", ErrOIDCUnavailable)
	}
	if doc.Issuer != c.cfg.Issuer {
		return nil, fmt.Errorf("%w: discovery issuer mismatch", ErrOIDCUnavailable)
	}
	defaultIssuer := c.cfg.Issuer == DefaultIssuer
	doc.DeviceAuthorizationEndpoint, err = validateProviderEndpoint(doc.DeviceAuthorizationEndpoint, issuerURL, defaultIssuer, false)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid device_authorization_endpoint", ErrOIDCUnavailable)
	}
	doc.TokenEndpoint, err = validateProviderEndpoint(doc.TokenEndpoint, issuerURL, defaultIssuer, false)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid token_endpoint", ErrOIDCUnavailable)
	}
	doc.JWKSURI, err = validateProviderEndpoint(doc.JWKSURI, issuerURL, defaultIssuer, false)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid jwks_uri", ErrOIDCUnavailable)
	}
	doc.UserinfoEndpoint, err = validateProviderEndpoint(doc.UserinfoEndpoint, issuerURL, defaultIssuer, false)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid userinfo_endpoint", ErrOIDCUnavailable)
	}
	if strings.TrimSpace(doc.RevocationEndpoint) != "" {
		doc.RevocationEndpoint, err = validateProviderEndpoint(doc.RevocationEndpoint, issuerURL, defaultIssuer, false)
		if err != nil {
			return nil, fmt.Errorf("%w: invalid revocation_endpoint", ErrOIDCUnavailable)
		}
	}
	c.mu.Lock()
	c.discovery = &doc
	c.mu.Unlock()
	cp := doc
	return &cp, nil
}

func validOpaque(value string, max int) bool {
	if value == "" || len(value) > max {
		return false
	}
	for i := 0; i < len(value); i++ {
		if value[i] < 0x20 || value[i] == 0x7f {
			return false
		}
	}
	return true
}

func parseRetryAfter(value string) time.Duration {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return 0
	}
	var delay time.Duration
	if seconds, err := strconv.ParseInt(trimmed, 10, 64); err == nil {
		if seconds <= 0 {
			return 0
		}
		if seconds > int64(maxSafeDelay/time.Second) {
			return maxSafeDelay
		}
		delay = time.Duration(seconds) * time.Second
	} else if errors.Is(err, strconv.ErrRange) && allASCIIDigits(trimmed) {
		// Huge non-negative Retry-After is clamped to the safety ceiling,
		// never shortened below the provider minimum for realistic values.
		return maxSafeDelay
	} else if at, err := http.ParseTime(trimmed); err == nil {
		delay = time.Until(at)
		if delay < time.Second {
			delay = time.Second
		}
	} else {
		return 0
	}
	if delay > maxSafeDelay {
		delay = maxSafeDelay
	}
	return delay
}

func allASCIIDigits(value string) bool {
	if value == "" {
		return false
	}
	for i := 0; i < len(value); i++ {
		if value[i] < '0' || value[i] > '9' {
			return false
		}
	}
	return true
}

func sanitizeErrorCode(raw string) string {
	raw = strings.TrimSpace(raw)
	out := make([]byte, 0, len(raw))
	for i := 0; i < len(raw) && len(out) < 64; i++ {
		ch := raw[i]
		if (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') || ch == '_' || ch == '-' {
			out = append(out, ch)
		}
	}
	if len(out) == 0 {
		return "provider_error"
	}
	return string(out)
}

func (c *Client) postForm(ctx context.Context, endpoint string, form url.Values, maxBytes int64) (int, []byte, http.Header, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return 0, nil, nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return 0, nil, nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := readLimited(resp.Body, maxBytes)
	if err != nil {
		return resp.StatusCode, nil, resp.Header.Clone(), err
	}
	return resp.StatusCode, data, resp.Header.Clone(), nil
}

// StartDeviceAuthorization requests a new device pairing from Nexus. No
// secret, redirect URI, authorization code, or offline_access scope is sent.
func (c *Client) StartDeviceAuthorization(ctx context.Context) (DeviceAuthorization, error) {
	doc, err := c.Discover(ctx)
	if err != nil {
		return DeviceAuthorization{}, err
	}
	form := url.Values{}
	form.Set("client_id", ClientID)
	form.Set("scope", DeviceScope)
	status, body, _, err := c.postForm(ctx, doc.DeviceAuthorizationEndpoint, form, maxTokenResponseSize)
	if err != nil {
		if errors.Is(err, ErrProviderRedirect) {
			return DeviceAuthorization{}, fmt.Errorf("%w: %w: device authorization redirect refused", ErrOIDCUnavailable, ErrProviderRedirect)
		}
		if errors.Is(err, ErrProviderResponse) {
			return DeviceAuthorization{}, fmt.Errorf("%w: %w: invalid device authorization response", ErrOIDCUnavailable, ErrProviderResponse)
		}
		return DeviceAuthorization{}, fmt.Errorf("%w: device authorization request failed", ErrOIDCUnavailable)
	}
	if status != http.StatusOK {
		return DeviceAuthorization{}, fmt.Errorf("%w: device authorization returned HTTP %d", ErrOIDCUnavailable, status)
	}
	var auth DeviceAuthorization
	if err := json.Unmarshal(body, &auth); err != nil {
		return DeviceAuthorization{}, fmt.Errorf("%w: invalid device authorization JSON", ErrOIDCUnavailable)
	}
	if !validOpaque(auth.DeviceCode, 4096) {
		return DeviceAuthorization{}, fmt.Errorf("%w: invalid device_code", ErrOIDCUnavailable)
	}
	auth.UserCode = strings.TrimSpace(auth.UserCode)
	if !validOpaque(auth.UserCode, 128) {
		return DeviceAuthorization{}, fmt.Errorf("%w: invalid user_code", ErrOIDCUnavailable)
	}
	issuerURL, _ := url.Parse(c.cfg.Issuer)
	defaultIssuer := c.cfg.Issuer == DefaultIssuer
	auth.VerificationURI, err = validateProviderEndpoint(auth.VerificationURI, issuerURL, defaultIssuer, false)
	if err != nil {
		return DeviceAuthorization{}, fmt.Errorf("%w: invalid verification_uri", ErrOIDCUnavailable)
	}
	if auth.VerificationURIComplete != "" {
		auth.VerificationURIComplete, err = validateProviderEndpoint(auth.VerificationURIComplete, issuerURL, defaultIssuer, true)
		if err != nil {
			return DeviceAuthorization{}, fmt.Errorf("%w: invalid verification_uri_complete", ErrOIDCUnavailable)
		}
	}
	maxExpiresSeconds := int(maxDeviceExpiresIn / time.Second)
	if auth.ExpiresIn <= 0 || auth.ExpiresIn > maxExpiresSeconds {
		return DeviceAuthorization{}, fmt.Errorf("%w: invalid expires_in", ErrOIDCUnavailable)
	}
	maxIntervalSeconds := int(maxProviderInterval / time.Second)
	if auth.Interval < 0 || auth.Interval > maxIntervalSeconds {
		return DeviceAuthorization{}, fmt.Errorf("%w: invalid interval", ErrOIDCUnavailable)
	}
	if auth.Interval == 0 {
		auth.Interval = int(defaultPollInterval / time.Second)
	}
	return auth, nil
}
