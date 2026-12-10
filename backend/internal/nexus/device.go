package nexus

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

const (
	// DeviceCodeGrant is the OAuth 2.0 Device Authorization Grant type (RFC 8628).
	DeviceCodeGrant = "urn:ietf:params:oauth:grant-type:device_code"
	// ConnectModeRedirect uses the front-channel Authorization Code + PKCE redirect flow.
	ConnectModeRedirect = "redirect"
	// ConnectModeDevice uses the RFC 8628 Device Authorization flow (no redirect URI needed).
	ConnectModeDevice = "device"
)

var (
	// ErrAuthPending means the user has not yet approved the device code.
	ErrAuthPending = errors.New("authorization pending")
	// ErrSlowDown means the authorization server asked the client to increase its polling interval.
	ErrSlowDown = errors.New("slow down polling")
	// ErrAccessDenied means the user cancelled or denied the device authorization request.
	ErrAccessDenied = errors.New("access denied")
	// ErrExpiredToken means the device code has expired before completion.
	ErrExpiredToken = errors.New("device code expired")
)

// DeviceAuth is Nexus's response from POST /oidc/device/auth (RFC 8628 §3.2).
type DeviceAuth struct {
	DeviceCode              string `json:"device_code"`
	UserCode                string `json:"user_code"`
	VerificationURI         string `json:"verification_uri"`
	VerificationURIComplete string `json:"verification_uri_complete"`
	ExpiresIn               int    `json:"expires_in"`
	Interval                int    `json:"interval"`
}

// ConnectMode returns "redirect" when Workspace can use Authorization Code + PKCE (confidential client or
// RFC 8252 loopback http:// origin), and "device" for public non-loopback origins.
func (c *Client) ConnectMode() string {
	if c.cfg.ClientSecret != "" {
		return ConnectModeRedirect
	}
	u, err := url.Parse(c.cfg.RedirectURI)
	if err != nil || u.Scheme != "http" {
		return ConnectModeDevice
	}
	host := u.Hostname()
	if host == "localhost" || host == "127.0.0.1" || host == "::1" {
		return ConnectModeRedirect
	}
	return ConnectModeDevice
}

func (c *Client) validVerificationURI(raw string) bool {
	if raw == "" {
		return false
	}
	base := c.cfg.PublicURL + "/"
	return strings.HasPrefix(raw, base)
}

// StartDeviceAuth initiates an RFC 8628 Device Authorization request at Nexus.
func (c *Client) StartDeviceAuth(ctx context.Context) (DeviceAuth, error) {
	form := url.Values{
		"scope":    {Scopes},
		"resource": {c.Resource()},
	}
	if c.cfg.ClientSecret == "" {
		form.Set("client_id", c.cfg.ClientID)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.InternalURL+"/oidc/device/auth", strings.NewReader(form.Encode()))
	if err != nil {
		return DeviceAuth{}, err
	}
	if c.cfg.ClientSecret != "" {
		req.SetBasicAuth(url.QueryEscape(c.cfg.ClientID), url.QueryEscape(c.cfg.ClientSecret))
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return DeviceAuth{}, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusUnauthorized {
		return DeviceAuth{}, ErrUnauthorized
	}
	if resp.StatusCode != http.StatusOK {
		return DeviceAuth{}, fmt.Errorf("%w: device authorization answered %d", ErrUnavailable, resp.StatusCode)
	}
	var out DeviceAuth
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<16)).Decode(&out); err != nil {
		return DeviceAuth{}, fmt.Errorf("%w: unreadable device authorization response", ErrUnavailable)
	}
	if out.DeviceCode == "" || out.UserCode == "" || !c.validVerificationURI(out.VerificationURI) {
		return DeviceAuth{}, fmt.Errorf("%w: invalid device authorization response", ErrUnavailable)
	}
	if out.VerificationURIComplete != "" && !c.validVerificationURI(out.VerificationURIComplete) {
		return DeviceAuth{}, fmt.Errorf("%w: untrusted verification URI", ErrUnavailable)
	}
	if out.Interval <= 0 {
		out.Interval = 5
	}
	if out.ExpiresIn <= 0 {
		out.ExpiresIn = 600
	}
	return out, nil
}

// PollDevice exchanges a device_code at Nexus's token endpoint (RFC 8628 §3.4-3.5).
func (c *Client) PollDevice(ctx context.Context, deviceCode string) (Tokens, Identity, error) {
	if deviceCode == "" {
		return Tokens{}, Identity{}, ErrExpiredToken
	}
	form := url.Values{
		"grant_type":  {DeviceCodeGrant},
		"device_code": {deviceCode},
		"resource":    {c.Resource()},
	}
	if c.cfg.ClientSecret == "" {
		form.Set("client_id", c.cfg.ClientID)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.InternalURL+"/oidc/token", strings.NewReader(form.Encode()))
	if err != nil {
		return Tokens{}, Identity{}, err
	}
	if c.cfg.ClientSecret != "" {
		req.SetBasicAuth(url.QueryEscape(c.cfg.ClientID), url.QueryEscape(c.cfg.ClientSecret))
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return Tokens{}, Identity{}, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusBadRequest {
		var oauthErr struct {
			Error string `json:"error"`
		}
		_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<16)).Decode(&oauthErr)
		switch oauthErr.Error {
		case "authorization_pending":
			return Tokens{}, Identity{}, ErrAuthPending
		case "slow_down":
			return Tokens{}, Identity{}, ErrSlowDown
		case "access_denied":
			return Tokens{}, Identity{}, ErrAccessDenied
		case "expired_token":
			return Tokens{}, Identity{}, ErrExpiredToken
		default:
			return Tokens{}, Identity{}, ErrUnauthorized
		}
	}
	if resp.StatusCode == http.StatusUnauthorized {
		return Tokens{}, Identity{}, ErrUnauthorized
	}
	if resp.StatusCode != http.StatusOK {
		return Tokens{}, Identity{}, fmt.Errorf("%w: token endpoint answered %d", ErrUnavailable, resp.StatusCode)
	}

	var out tokenResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out); err != nil || out.AccessToken == "" {
		return Tokens{}, Identity{}, fmt.Errorf("%w: unreadable token response", ErrUnavailable)
	}
	if out.RefreshToken == "" {
		return Tokens{}, Identity{}, fmt.Errorf("%w: no refresh token was issued", ErrUnavailable)
	}
	// Device flow has no front-channel nonce; verifyIDToken still checks signature, issuer, audience, and expiry.
	sub, err := c.verifyIDToken(ctx, out.IDToken, "")
	if err != nil {
		return Tokens{}, Identity{}, err
	}
	who, err := c.userinfo(ctx, out.AccessToken)
	if err != nil {
		return Tokens{}, Identity{}, err
	}
	if who.Subject != sub {
		return Tokens{}, Identity{}, fmt.Errorf("%w: userinfo subject differs", ErrIDToken)
	}
	return c.tokens(&out), who, nil
}
