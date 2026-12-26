package github

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const oauthTxTTL = 10 * time.Minute

func randomBase64URL(nBytes int) (string, error) {
	buf := make([]byte, nBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func pkceS256Challenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// StartAuth builds a PKCE S256 + state OAuth transaction and returns the GitHub authorization URL.
func (c *Client) StartAuth(userID, returnTo string) (AuthTransaction, string, error) {
	if !c.cfg.DirectConfigured() {
		return AuthTransaction{}, "", &ProviderError{Sentinel: ErrUnconfigured, StatusCode: http.StatusServiceUnavailable, Code: "github_unconfigured", Message: "GitHub App integration is not configured on this Workspace server."}
	}
	state, err := randomBase64URL(32)
	if err != nil {
		return AuthTransaction{}, "", err
	}
	verifier, err := randomBase64URL(48)
	if err != nil {
		return AuthTransaction{}, "", err
	}
	challenge := pkceS256Challenge(verifier)
	q := url.Values{}
	q.Set("client_id", c.cfg.ClientID)
	q.Set("redirect_uri", c.cfg.CallbackURL)
	q.Set("state", state)
	q.Set("code_challenge", challenge)
	q.Set("code_challenge_method", "S256")

	authURL := c.webBaseURL + "/login/oauth/authorize?" + q.Encode()
	tx := AuthTransaction{
		State:     state,
		Verifier:  verifier,
		UserID:    userID,
		ReturnTo:  returnTo,
		ExpiresAt: time.Now().UTC().Add(oauthTxTTL),
	}
	return tx, authURL, nil
}

type oauthTokenResponse struct {
	AccessToken           string `json:"access_token"`
	TokenType             string `json:"token_type"`
	Scope                 string `json:"scope"`
	ExpiresIn             int64  `json:"expires_in"`
	RefreshToken          string `json:"refresh_token"`
	RefreshTokenExpiresIn int64  `json:"refresh_token_expires_in"`
	Interval              int    `json:"interval,omitempty"`
	Error                 string `json:"error"`
	ErrorDescription      string `json:"error_description"`
}

// ExchangeCode exchanges an authorization code + PKCE verifier for expiring user tokens.
func (c *Client) ExchangeCode(ctx context.Context, code, codeVerifier, redirectURI string) (OAuthTokens, error) {
	if !c.cfg.DirectConfigured() {
		return OAuthTokens{}, ErrUnconfigured
	}
	form := url.Values{}
	form.Set("client_id", c.cfg.ClientID)
	form.Set("client_secret", c.cfg.ClientSecret)
	form.Set("code", code)
	if redirectURI != "" {
		form.Set("redirect_uri", redirectURI)
	}
	if codeVerifier != "" {
		form.Set("code_verifier", codeVerifier)
	}
	return c.postOAuthToken(ctx, form)
}

// RefreshToken rotates an expiring user access token using the refresh token.
func (c *Client) RefreshToken(ctx context.Context, refreshToken string) (OAuthTokens, error) {
	if !c.cfg.DirectConfigured() && !c.cfg.UseDeviceFlow() {
		return OAuthTokens{}, ErrUnconfigured
	}
	if strings.TrimSpace(refreshToken) == "" {
		return OAuthTokens{}, ErrUnauthorized
	}
	form := url.Values{}
	form.Set("client_id", c.cfg.ClientID)
	if strings.TrimSpace(c.cfg.ClientSecret) != "" {
		form.Set("client_secret", c.cfg.ClientSecret)
	}
	form.Set("grant_type", "refresh_token")
	form.Set("refresh_token", refreshToken)
	return c.postOAuthToken(ctx, form)
}

func (c *Client) postOAuthToken(ctx context.Context, form url.Values) (OAuthTokens, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.webBaseURL+"/login/oauth/access_token", strings.NewReader(form.Encode()))
	if err != nil {
		return OAuthTokens{}, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", userAgentHeader)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return OAuthTokens{}, &ProviderError{Sentinel: err, StatusCode: http.StatusBadGateway, Code: "github_oauth_upstream_error", Message: "Failed to contact GitHub OAuth endpoint."}
	}
	defer func() { _ = resp.Body.Close() }()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return OAuthTokens{}, err
	}
	var parsed oauthTokenResponse
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return OAuthTokens{}, &ProviderError{Sentinel: err, StatusCode: http.StatusBadGateway, Code: "github_oauth_invalid_response", Message: "GitHub OAuth returned an invalid response."}
	}
	if resp.StatusCode >= 400 || parsed.Error != "" {
		code := parsed.Error
		if code == "" {
			code = "github_oauth_failed"
		}
		sentinel := ErrUnauthorized
		if code == "access_denied" {
			sentinel = ErrForbidden
		}
		return OAuthTokens{}, &ProviderError{
			Sentinel:   sentinel,
			StatusCode: http.StatusUnauthorized,
			Code:       code,
			Message:    sanitizeMessage(parsed.ErrorDescription, fmt.Sprintf("GitHub OAuth failed (%s).", code)),
		}
	}
	if parsed.AccessToken == "" {
		return OAuthTokens{}, &ProviderError{Sentinel: ErrUnauthorized, StatusCode: http.StatusUnauthorized, Code: "github_missing_token", Message: "GitHub did not return an access token."}
	}
	return OAuthTokens{
		AccessToken:           parsed.AccessToken,
		TokenType:             parsed.TokenType,
		Scope:                 parsed.Scope,
		ExpiresIn:             parsed.ExpiresIn,
		RefreshToken:          parsed.RefreshToken,
		RefreshTokenExpiresIn: parsed.RefreshTokenExpiresIn,
	}, nil
}

// RevokeToken performs best-effort token revocation on GitHub when disconnecting.
func (c *Client) RevokeToken(ctx context.Context, accessToken string) error {
	if !c.cfg.DirectConfigured() || strings.TrimSpace(accessToken) == "" {
		return nil
	}
	payload, err := json.Marshal(map[string]string{"access_token": accessToken})
	if err != nil {
		return err
	}
	target := fmt.Sprintf("%s/applications/%s/token", c.apiBaseURL, url.PathEscape(c.cfg.ClientID))
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, target, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.SetBasicAuth(c.cfg.ClientID, c.cfg.ClientSecret)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-GitHub-Api-Version", apiVersionHeader)
	req.Header.Set("User-Agent", userAgentHeader)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	_ = resp.Body.Close()
	if resp.StatusCode >= 400 && resp.StatusCode != http.StatusNotFound {
		return fmt.Errorf("github token revocation returned HTTP %d", resp.StatusCode)
	}
	return nil
}

// GetAuthenticatedUser fetches the GitHub user's numeric ID, login, name, and avatar.
func (c *Client) GetAuthenticatedUser(ctx context.Context, accessToken string) (UserProfile, error) {
	var raw struct {
		ID        int64  `json:"id"`
		Login     string `json:"login"`
		Name      string `json:"name"`
		AvatarURL string `json:"avatar_url"`
	}
	if _, _, err := c.doAPIJSON(ctx, http.MethodGet, "/user", accessToken, nil, &raw); err != nil {
		return UserProfile{}, err
	}
	if raw.ID <= 0 || raw.Login == "" {
		return UserProfile{}, &ProviderError{Sentinel: ErrUnauthorized, StatusCode: http.StatusUnauthorized, Code: "github_invalid_user", Message: "GitHub user profile is incomplete."}
	}
	return UserProfile{
		ID:        raw.ID,
		Login:     raw.Login,
		Name:      raw.Name,
		AvatarURL: raw.AvatarURL,
	}, nil
}
