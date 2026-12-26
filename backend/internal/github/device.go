package github

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// DeviceFlowStartDTO is returned to the Workspace browser to display the user verification code.
type DeviceFlowStartDTO struct {
	FlowID          string `json:"flowId"`
	UserCode        string `json:"userCode"`
	VerificationURI string `json:"verificationUri"`
	ExpiresIn       int    `json:"expiresIn"`
	Interval        int    `json:"interval"`
}

// DeviceFlowPollDTO reports the current state of an active Device Flow authorization.
type DeviceFlowPollDTO struct {
	Status     string               `json:"status"` // "pending" | "connected" | "expired" | "denied"
	Interval   int                  `json:"interval,omitempty"`
	Connection *ConnectionStatusDTO `json:"connection,omitempty"`
}

type deviceFlowRecord struct {
	FlowID      string
	UserID      string
	DeviceCode  string
	IntervalSec int
	ExpiresAt   time.Time
}

// DeviceFlowStore keeps server-side device codes bound to the initiating Workspace user.
type DeviceFlowStore struct {
	mu      sync.Mutex
	records map[string]deviceFlowRecord
	now     func() time.Time
}

// NewDeviceFlowStore constructs a DeviceFlowStore.
func NewDeviceFlowStore() *DeviceFlowStore {
	return &DeviceFlowStore{
		records: map[string]deviceFlowRecord{},
		now:     func() time.Time { return time.Now().UTC() },
	}
}

func (d *DeviceFlowStore) pruneLocked(now time.Time) {
	for id, rec := range d.records {
		if !rec.ExpiresAt.After(now) {
			delete(d.records, id)
		}
	}
}

func (d *DeviceFlowStore) create(userID, deviceCode string, expiresIn, interval int) (deviceFlowRecord, error) {
	flowID, err := randomBase64URL(24)
	if err != nil {
		return deviceFlowRecord{}, err
	}
	if expiresIn <= 0 {
		expiresIn = 900
	}
	if interval < 5 {
		interval = 5
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	now := d.now()
	d.pruneLocked(now)
	rec := deviceFlowRecord{
		FlowID:      flowID,
		UserID:      userID,
		DeviceCode:  deviceCode,
		IntervalSec: interval,
		ExpiresAt:   now.Add(time.Duration(expiresIn) * time.Second),
	}
	d.records[flowID] = rec
	return rec, nil
}

func (d *DeviceFlowStore) get(flowID, userID string) (deviceFlowRecord, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	now := d.now()
	d.pruneLocked(now)
	rec, ok := d.records[flowID]
	if !ok || rec.UserID != userID || !rec.ExpiresAt.After(now) {
		return deviceFlowRecord{}, false
	}
	return rec, true
}

func (d *DeviceFlowStore) setInterval(flowID string, interval int) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if rec, ok := d.records[flowID]; ok {
		rec.IntervalSec = interval
		d.records[flowID] = rec
	}
}

func (d *DeviceFlowStore) remove(flowID string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.records, flowID)
}

type deviceCodeAPIResp struct {
	DeviceCode       string `json:"device_code"`
	UserCode         string `json:"user_code"`
	VerificationURI  string `json:"verification_uri"`
	ExpiresIn        int    `json:"expires_in"`
	Interval         int    `json:"interval"`
	Error            string `json:"error"`
	ErrorDescription string `json:"error_description"`
}

func (c *Client) startDeviceCode(ctx context.Context) (deviceCodeAPIResp, error) {
	form := url.Values{}
	form.Set("client_id", c.cfg.ClientID)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.webBaseURL+"/login/device/code", strings.NewReader(form.Encode()))
	if err != nil {
		return deviceCodeAPIResp{}, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", userAgentHeader)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return deviceCodeAPIResp{}, &ProviderError{Sentinel: err, StatusCode: http.StatusBadGateway, Code: "github_device_upstream_error", Message: "Failed to reach GitHub device authorization endpoint."}
	}
	defer func() { _ = resp.Body.Close() }()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return deviceCodeAPIResp{}, err
	}
	var parsed deviceCodeAPIResp
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return deviceCodeAPIResp{}, &ProviderError{Sentinel: err, StatusCode: http.StatusBadGateway, Code: "github_device_invalid_response", Message: "GitHub returned an invalid device flow response."}
	}
	if resp.StatusCode >= 400 || parsed.Error != "" || parsed.DeviceCode == "" || parsed.UserCode == "" {
		msg := sanitizeMessage(parsed.ErrorDescription, "GitHub Device Flow is unavailable for this GitHub App.")
		return deviceCodeAPIResp{}, &ProviderError{Sentinel: ErrUnconfigured, StatusCode: http.StatusBadGateway, Code: "github_device_unavailable", Message: msg}
	}
	if parsed.VerificationURI == "" {
		parsed.VerificationURI = c.webBaseURL + "/login/device"
	}
	return parsed, nil
}

func (c *Client) pollDeviceToken(ctx context.Context, deviceCode string) (OAuthTokens, string, error) {
	form := url.Values{}
	form.Set("client_id", c.cfg.ClientID)
	form.Set("device_code", deviceCode)
	form.Set("grant_type", "urn:ietf:params:oauth:grant-type:device_code")

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.webBaseURL+"/login/oauth/access_token", strings.NewReader(form.Encode()))
	if err != nil {
		return OAuthTokens{}, "", err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", userAgentHeader)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return OAuthTokens{}, "", &ProviderError{Sentinel: err, StatusCode: http.StatusBadGateway, Code: "github_device_upstream_error", Message: "Failed to poll GitHub device authorization."}
	}
	defer func() { _ = resp.Body.Close() }()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return OAuthTokens{}, "", err
	}
	var parsed oauthTokenResponse
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return OAuthTokens{}, "", &ProviderError{Sentinel: err, StatusCode: http.StatusBadGateway, Code: "github_device_invalid_response", Message: "GitHub returned an invalid token poll response."}
	}
	switch parsed.Error {
	case "":
		if parsed.AccessToken == "" {
			return OAuthTokens{}, "", ErrUnauthorized
		}
		return OAuthTokens{
			AccessToken:           parsed.AccessToken,
			TokenType:             parsed.TokenType,
			Scope:                 parsed.Scope,
			ExpiresIn:             parsed.ExpiresIn,
			RefreshToken:          parsed.RefreshToken,
			RefreshTokenExpiresIn: parsed.RefreshTokenExpiresIn,
		}, "connected", nil
	case "authorization_pending":
		return OAuthTokens{}, "pending", nil
	case "slow_down":
		return OAuthTokens{}, "slow_down", nil
	case "expired_token":
		return OAuthTokens{}, "expired", nil
	case "access_denied":
		return OAuthTokens{}, "denied", nil
	default:
		return OAuthTokens{}, "", &ProviderError{Sentinel: ErrUnauthorized, StatusCode: http.StatusUnauthorized, Code: parsed.Error, Message: sanitizeMessage(parsed.ErrorDescription, "GitHub authorization failed.")}
	}
}

type deviceFlowProvider interface {
	startDeviceCode(ctx context.Context) (deviceCodeAPIResp, error)
	pollDeviceToken(ctx context.Context, deviceCode string) (OAuthTokens, string, error)
}

// StartDeviceFlow starts a public-client GitHub App Device Flow (RFC 8628) bound to userID.
func (s *Service) StartDeviceFlow(ctx context.Context, userID string) (DeviceFlowStartDTO, error) {
	if !s.cfg.UseDeviceFlow() {
		return DeviceFlowStartDTO{}, ErrUnconfigured
	}
	dp, ok := s.provider.(deviceFlowProvider)
	if !ok {
		return DeviceFlowStartDTO{}, ErrUnconfigured
	}
	res, err := dp.startDeviceCode(ctx)
	if err != nil {
		return DeviceFlowStartDTO{}, err
	}
	rec, err := s.deviceFlows.create(userID, res.DeviceCode, res.ExpiresIn, res.Interval)
	if err != nil {
		return DeviceFlowStartDTO{}, err
	}
	return DeviceFlowStartDTO{
		FlowID:          rec.FlowID,
		UserCode:        res.UserCode,
		VerificationURI: res.VerificationURI,
		ExpiresIn:       res.ExpiresIn,
		Interval:        rec.IntervalSec,
	}, nil
}

// PollDeviceFlow polls GitHub for completion of flowID bound to userID and seals tokens on success.
func (s *Service) PollDeviceFlow(ctx context.Context, userID, flowID string) (DeviceFlowPollDTO, error) {
	if !s.cfg.UseDeviceFlow() {
		return DeviceFlowPollDTO{}, ErrUnconfigured
	}
	rec, ok := s.deviceFlows.get(strings.TrimSpace(flowID), userID)
	if !ok {
		return DeviceFlowPollDTO{Status: "expired"}, nil
	}
	dp, ok := s.provider.(deviceFlowProvider)
	if !ok {
		return DeviceFlowPollDTO{}, ErrUnconfigured
	}
	tokens, state, err := dp.pollDeviceToken(ctx, rec.DeviceCode)
	if err != nil {
		return DeviceFlowPollDTO{}, err
	}
	switch state {
	case "pending":
		return DeviceFlowPollDTO{Status: "pending", Interval: rec.IntervalSec}, nil
	case "slow_down":
		next := rec.IntervalSec + 5
		s.deviceFlows.setInterval(rec.FlowID, next)
		return DeviceFlowPollDTO{Status: "pending", Interval: next}, nil
	case "expired", "denied":
		s.deviceFlows.remove(rec.FlowID)
		return DeviceFlowPollDTO{Status: state}, nil
	case "connected":
		s.deviceFlows.remove(rec.FlowID)
		unlock := s.lockUserRefresh(userID)
		defer unlock()

		prevConn, prevErr := s.repo.GetGitHubConnection(ctx, userID)
		profile, err := s.provider.GetAuthenticatedUser(ctx, tokens.AccessToken)
		if err != nil {
			return DeviceFlowPollDTO{}, err
		}
		if prevErr == nil && prevConn.GitHubUserID != 0 && prevConn.GitHubUserID != profile.ID {
			s.cancelUserOperations(userID)
			if s.onAuthRevoked != nil {
				s.onAuthRevoked(userID)
			}
		}
		st, err := s.persistConnectionTokens(ctx, userID, profile, tokens)
		if err != nil {
			return DeviceFlowPollDTO{}, err
		}
		return DeviceFlowPollDTO{Status: "connected", Connection: &st}, nil
	default:
		return DeviceFlowPollDTO{}, errors.New("unexpected device flow state")
	}
}
