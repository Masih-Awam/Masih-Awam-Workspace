package oidcclient

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// PollDeviceToken performs one bounded token poll and, on approval, verifies
// identity and builds a token-free AuthSession. The caller is responsible for
// interval/backoff scheduling and for never exposing the result's SAML-like
// intermediate token material (none is retained).
func (c *Client) PollDeviceToken(ctx context.Context, deviceCode string) DevicePollResult {
	if !validOpaque(deviceCode, 4096) {
		return DevicePollResult{Status: DevicePollError, ErrorCode: "invalid_device_code"}
	}
	doc, err := c.Discover(ctx)
	if err != nil {
		if errors.Is(err, ErrProviderRedirect) {
			return DevicePollResult{Status: DevicePollError, ErrorCode: "provider_redirect_refused"}
		}
		return DevicePollResult{Status: DevicePollTransient, RetryAfter: defaultPollInterval, ErrorCode: "provider_unavailable"}
	}
	form := url.Values{}
	form.Set("grant_type", deviceGrantType)
	form.Set("client_id", ClientID)
	form.Set("device_code", deviceCode)
	status, body, headers, err := c.postForm(ctx, doc.TokenEndpoint, form, maxTokenResponseSize)
	if err != nil {
		if errors.Is(err, ErrProviderRedirect) {
			return DevicePollResult{Status: DevicePollError, ErrorCode: "provider_redirect_refused"}
		}
		if errors.Is(err, ErrProviderResponse) {
			return DevicePollResult{Status: DevicePollError, ErrorCode: "provider_response_invalid"}
		}
		return DevicePollResult{Status: DevicePollTransient, RetryAfter: defaultPollInterval, ErrorCode: "provider_unavailable"}
	}
	if status == http.StatusTooManyRequests {
		retry := parseRetryAfter(headers.Get("Retry-After"))
		if retry <= 0 {
			retry = defaultPollInterval
		}
		return DevicePollResult{Status: DevicePollTransient, RetryAfter: retry, ErrorCode: "rate_limited"}
	}
	if status >= 500 && status <= 599 {
		retry := parseRetryAfter(headers.Get("Retry-After"))
		if retry <= 0 {
			retry = defaultPollInterval
		}
		return DevicePollResult{Status: DevicePollTransient, RetryAfter: retry, ErrorCode: "provider_unavailable"}
	}
	if status == http.StatusBadRequest {
		var oauthErr struct {
			Error string `json:"error"`
		}
		if len(body) == 0 || json.Unmarshal(body, &oauthErr) != nil || strings.TrimSpace(oauthErr.Error) == "" {
			return DevicePollResult{Status: DevicePollError, ErrorCode: "provider_response_invalid"}
		}
		switch oauthErr.Error {
		case "authorization_pending":
			return DevicePollResult{Status: DevicePollPending}
		case "slow_down":
			return DevicePollResult{Status: DevicePollSlowDown}
		case "access_denied":
			return DevicePollResult{Status: DevicePollDenied}
		case "expired_token":
			return DevicePollResult{Status: DevicePollExpired}
		default:
			return DevicePollResult{Status: DevicePollError, ErrorCode: sanitizeErrorCode(oauthErr.Error)}
		}
	}
	if status >= 300 && status <= 399 {
		return DevicePollResult{Status: DevicePollError, ErrorCode: "provider_redirect_refused"}
	}
	if status != http.StatusOK {
		return DevicePollResult{Status: DevicePollError, ErrorCode: "provider_error"}
	}
	if len(body) == 0 {
		return DevicePollResult{Status: DevicePollError, ErrorCode: "provider_response_invalid"}
	}
	var tokenRes struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		IDToken      string `json:"id_token"`
		TokenType    string `json:"token_type"`
		Scope        string `json:"scope"`
		ExpiresIn    int    `json:"expires_in"`
	}
	if err := json.Unmarshal(body, &tokenRes); err != nil {
		return DevicePollResult{Status: DevicePollError, ErrorCode: "provider_response_invalid"}
	}
	if !validOpaque(tokenRes.AccessToken, maxTokenLength) {
		return DevicePollResult{Status: DevicePollError, ErrorCode: "provider_response_invalid"}
	}
	if tokenRes.TokenType != "" && !strings.EqualFold(strings.TrimSpace(tokenRes.TokenType), "Bearer") {
		return DevicePollResult{Status: DevicePollError, ErrorCode: "provider_response_invalid"}
	}
	if len(tokenRes.IDToken) > maxTokenLength || len(tokenRes.RefreshToken) > maxTokenLength {
		return DevicePollResult{Status: DevicePollError, ErrorCode: "provider_response_invalid"}
	}
	if tokenRes.ExpiresIn < 0 || (tokenRes.ExpiresIn > 0 && time.Duration(tokenRes.ExpiresIn)*time.Second > 24*time.Hour) {
		return DevicePollResult{Status: DevicePollError, ErrorCode: "provider_response_invalid"}
	}
	session, err := c.verifyIdentity(ctx, doc, tokenRes.AccessToken, tokenRes.IDToken)
	// Dispose provider credentials immediately, even if identity verification
	// fails. Access/refresh tokens are never returned, logged or stored.
	c.revokeToken(doc, tokenRes.AccessToken, "access_token")
	if tokenRes.RefreshToken != "" {
		c.revokeToken(doc, tokenRes.RefreshToken, "refresh_token")
	}
	if err != nil {
		return DevicePollResult{Status: DevicePollError, ErrorCode: "identity_verification_failed"}
	}
	return DevicePollResult{Status: DevicePollComplete, Session: session}
}

func (c *Client) revokeToken(doc *DiscoveryDoc, token, hint string) {
	if doc == nil || doc.RevocationEndpoint == "" || token == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	form := url.Values{}
	form.Set("client_id", ClientID)
	form.Set("token", token)
	form.Set("token_type_hint", hint)
	_, _, _, _ = c.postForm(ctx, doc.RevocationEndpoint, form, 4096)
}
