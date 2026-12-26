package github

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	maxDeviceFlowsPerUser = 3
	maxTotalDeviceFlows   = 256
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
	SessionHash string
	DeviceCode  string
	IntervalSec int
	NextPollAt  time.Time
	InFlight    bool
	CreatedAt   time.Time
	ExpiresAt   time.Time
}

// DeviceFlowStore keeps server-side device codes bound to the initiating Workspace user and session.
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

func (d *DeviceFlowStore) create(userID, sessionHash, deviceCode string, expiresIn, interval int) (deviceFlowRecord, error) {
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

	var userFlows []deviceFlowRecord
	for id, existing := range d.records {
		if existing.UserID != userID {
			continue
		}
		if sessionHash != "" && existing.SessionHash == sessionHash {
			delete(d.records, id)
			continue
		}
		userFlows = append(userFlows, existing)
	}
	if len(userFlows) >= maxDeviceFlowsPerUser {
		sort.Slice(userFlows, func(i, j int) bool { return userFlows[i].CreatedAt.Before(userFlows[j].CreatedAt) })
		for i := 0; i <= len(userFlows)-maxDeviceFlowsPerUser; i++ {
			delete(d.records, userFlows[i].FlowID)
		}
	}
	if len(d.records) >= maxTotalDeviceFlows {
		return deviceFlowRecord{}, &ProviderError{
			Sentinel:   ErrRateLimited,
			StatusCode: http.StatusTooManyRequests,
			Code:       "github_device_flow_capacity",
			Message:    "Too many pending GitHub authorizations. Please wait and try again.",
			RetryAfter: 30,
		}
	}

	rec := deviceFlowRecord{
		FlowID:      flowID,
		UserID:      userID,
		SessionHash: sessionHash,
		DeviceCode:  deviceCode,
		IntervalSec: interval,
		NextPollAt:  now.Add(time.Duration(interval) * time.Second),
		CreatedAt:   now,
		ExpiresAt:   now.Add(time.Duration(expiresIn) * time.Second),
	}
	d.records[flowID] = rec
	return rec, nil
}

func (d *DeviceFlowStore) claimPoll(flowID, userID, sessionHash string) (deviceFlowRecord, string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	now := d.now()
	d.pruneLocked(now)
	rec, ok := d.records[flowID]
	if !ok || rec.UserID != userID || !rec.ExpiresAt.After(now) {
		return deviceFlowRecord{}, "expired"
	}
	if rec.SessionHash != "" && subtle.ConstantTimeCompare([]byte(rec.SessionHash), []byte(sessionHash)) != 1 {
		return deviceFlowRecord{}, "expired"
	}
	if rec.InFlight {
		return rec, "in_flight"
	}
	if now.Before(rec.NextPollAt) {
		return rec, "too_early"
	}
	rec.InFlight = true
	d.records[flowID] = rec
	return rec, "ok"
}

func (d *DeviceFlowStore) finishPoll(flowID string, nextInterval int) {
	d.mu.Lock()
	defer d.mu.Unlock()
	rec, ok := d.records[flowID]
	if !ok {
		return
	}
	if nextInterval >= 5 {
		rec.IntervalSec = nextInterval
	}
	rec.InFlight = false
	rec.NextPollAt = d.now().Add(time.Duration(rec.IntervalSec) * time.Second)
	d.records[flowID] = rec
}

func (d *DeviceFlowStore) remove(flowID string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.records, flowID)
}

func (d *DeviceFlowStore) removeByUser(userID string) {
	if strings.TrimSpace(userID) == "" {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	for id, rec := range d.records {
		if rec.UserID == userID {
			delete(d.records, id)
		}
	}
}

func (d *DeviceFlowStore) removeBySession(sessionHash string) {
	if strings.TrimSpace(sessionHash) == "" {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	for id, rec := range d.records {
		if rec.SessionHash != "" && subtle.ConstantTimeCompare([]byte(rec.SessionHash), []byte(sessionHash)) == 1 {
			delete(d.records, id)
		}
	}
}

func (d *DeviceFlowStore) isActive(flowID, userID, sessionHash string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	now := d.now()
	d.pruneLocked(now)
	rec, ok := d.records[flowID]
	if !ok || rec.UserID != userID || !rec.ExpiresAt.After(now) {
		return false
	}
	if rec.SessionHash != "" && subtle.ConstantTimeCompare([]byte(rec.SessionHash), []byte(sessionHash)) != 1 {
		return false
	}
	return true
}

func (d *DeviceFlowStore) consumeActiveForUser(flowID, userID, sessionHash string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	now := d.now()
	d.pruneLocked(now)
	rec, ok := d.records[flowID]
	if !ok || rec.UserID != userID || !rec.ExpiresAt.After(now) {
		return false
	}
	if rec.SessionHash != "" && subtle.ConstantTimeCompare([]byte(rec.SessionHash), []byte(sessionHash)) != 1 {
		return false
	}
	for id, item := range d.records {
		if item.UserID == userID {
			delete(d.records, id)
		}
	}
	return true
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

func validateDeviceVerificationURI(rawURI, expectedWebBaseURL string) (string, error) {
	trimmed := strings.TrimSpace(rawURI)
	if trimmed == "" {
		trimmed = strings.TrimRight(expectedWebBaseURL, "/") + "/login/device"
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Host == "" || u.User != nil {
		return "", &ProviderError{Sentinel: ErrUnconfigured, StatusCode: http.StatusBadGateway, Code: "github_device_invalid_uri", Message: "GitHub returned an invalid device verification URI."}
	}
	isLoopback := u.Hostname() == "127.0.0.1" || u.Hostname() == "localhost"
	if u.Scheme != "https" && (u.Scheme != "http" || !isLoopback) {
		return "", &ProviderError{Sentinel: ErrUnconfigured, StatusCode: http.StatusBadGateway, Code: "github_device_invalid_uri", Message: "GitHub returned an insecure device verification URI."}
	}
	expectedHost := hostOf(expectedWebBaseURL)
	if !strings.EqualFold(u.Hostname(), "github.com") && (expectedHost == "" || !strings.EqualFold(u.Hostname(), expectedHost)) {
		return "", &ProviderError{Sentinel: ErrUnconfigured, StatusCode: http.StatusBadGateway, Code: "github_device_invalid_uri", Message: "GitHub returned an unexpected device verification host."}
	}
	if u.Path != "/login/device" && !strings.HasPrefix(u.Path, "/login/device/") {
		return "", &ProviderError{Sentinel: ErrUnconfigured, StatusCode: http.StatusBadGateway, Code: "github_device_invalid_uri", Message: "GitHub returned an unexpected device verification path."}
	}
	return u.String(), nil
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
	verifiedURI, vErr := validateDeviceVerificationURI(parsed.VerificationURI, c.webBaseURL)
	if vErr != nil {
		return deviceCodeAPIResp{}, vErr
	}
	parsed.VerificationURI = verifiedURI
	return parsed, nil
}

func (c *Client) pollDeviceToken(ctx context.Context, deviceCode string) (OAuthTokens, string, int, error) {
	form := url.Values{}
	form.Set("client_id", c.cfg.ClientID)
	form.Set("device_code", deviceCode)
	form.Set("grant_type", "urn:ietf:params:oauth:grant-type:device_code")

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.webBaseURL+"/login/oauth/access_token", strings.NewReader(form.Encode()))
	if err != nil {
		return OAuthTokens{}, "", 0, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", userAgentHeader)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return OAuthTokens{}, "", 0, &ProviderError{Sentinel: err, StatusCode: http.StatusBadGateway, Code: "github_device_upstream_error", Message: "Failed to poll GitHub device authorization."}
	}
	defer func() { _ = resp.Body.Close() }()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return OAuthTokens{}, "", 0, err
	}
	var parsed oauthTokenResponse
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return OAuthTokens{}, "", 0, &ProviderError{Sentinel: err, StatusCode: http.StatusBadGateway, Code: "github_device_invalid_response", Message: "GitHub returned an invalid token poll response."}
	}
	switch parsed.Error {
	case "":
		if parsed.AccessToken == "" {
			return OAuthTokens{}, "", 0, ErrUnauthorized
		}
		return OAuthTokens{
			AccessToken:           parsed.AccessToken,
			TokenType:             parsed.TokenType,
			Scope:                 parsed.Scope,
			ExpiresIn:             parsed.ExpiresIn,
			RefreshToken:          parsed.RefreshToken,
			RefreshTokenExpiresIn: parsed.RefreshTokenExpiresIn,
		}, "connected", 0, nil
	case "authorization_pending":
		return OAuthTokens{}, "pending", parsed.Interval, nil
	case "slow_down":
		return OAuthTokens{}, "slow_down", parsed.Interval, nil
	case "expired_token":
		return OAuthTokens{}, "expired", 0, nil
	case "access_denied":
		return OAuthTokens{}, "denied", 0, nil
	default:
		return OAuthTokens{}, "", 0, &ProviderError{Sentinel: ErrUnauthorized, StatusCode: http.StatusUnauthorized, Code: parsed.Error, Message: sanitizeMessage(parsed.ErrorDescription, "GitHub authorization failed.")}
	}
}

type deviceFlowProvider interface {
	startDeviceCode(ctx context.Context) (deviceCodeAPIResp, error)
	pollDeviceToken(ctx context.Context, deviceCode string) (OAuthTokens, string, int, error)
}

// CancelDeviceFlowsForUser revokes all pending Device Flow transactions for userID.
func (s *Service) CancelDeviceFlowsForUser(userID string) {
	if s.deviceFlows != nil {
		s.deviceFlows.removeByUser(userID)
	}
}

// CancelDeviceFlowsForSession revokes all pending Device Flow transactions bound to sessionHash.
func (s *Service) CancelDeviceFlowsForSession(sessionHash string) {
	if s.deviceFlows != nil {
		s.deviceFlows.removeBySession(sessionHash)
	}
}

// SetDeviceFlowClockForTest overrides the clock used by DeviceFlowStore (tests only).
func (s *Service) SetDeviceFlowClockForTest(now func() time.Time) {
	if s.deviceFlows != nil && now != nil {
		s.deviceFlows.mu.Lock()
		s.deviceFlows.now = now
		s.deviceFlows.mu.Unlock()
	}
}

// StartDeviceFlow starts a public-client GitHub App Device Flow (RFC 8628) bound to userID.
func (s *Service) StartDeviceFlow(ctx context.Context, userID string) (DeviceFlowStartDTO, error) {
	return s.StartDeviceFlowForSession(ctx, userID, "")
}

// StartDeviceFlowForSession starts a Device Flow bound to both userID and the initiating browser session hash.
func (s *Service) StartDeviceFlowForSession(ctx context.Context, userID, sessionHash string) (DeviceFlowStartDTO, error) {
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
	rec, err := s.deviceFlows.create(userID, sessionHash, res.DeviceCode, res.ExpiresIn, res.Interval)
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
	return s.PollDeviceFlowForSession(ctx, userID, "", flowID)
}

// PollDeviceFlowForSession enforces server-side polling intervals, single-flight protection, and session binding.
func (s *Service) PollDeviceFlowForSession(ctx context.Context, userID, sessionHash, flowID string) (DeviceFlowPollDTO, error) {
	if !s.cfg.UseDeviceFlow() {
		return DeviceFlowPollDTO{}, ErrUnconfigured
	}
	ctx, cancel := s.trackUserContext(ctx, userID)
	defer cancel()

	rec, claimState := s.deviceFlows.claimPoll(strings.TrimSpace(flowID), userID, sessionHash)
	switch claimState {
	case "expired":
		return DeviceFlowPollDTO{Status: "expired"}, nil
	case "in_flight", "too_early":
		return DeviceFlowPollDTO{Status: "pending", Interval: rec.IntervalSec}, nil
	}

	dp, ok := s.provider.(deviceFlowProvider)
	if !ok {
		s.deviceFlows.finishPoll(rec.FlowID, rec.IntervalSec)
		return DeviceFlowPollDTO{}, ErrUnconfigured
	}
	tokens, state, upstreamInterval, err := dp.pollDeviceToken(ctx, rec.DeviceCode)
	if err != nil {
		s.deviceFlows.finishPoll(rec.FlowID, rec.IntervalSec)
		return DeviceFlowPollDTO{}, err
	}
	switch state {
	case "pending":
		next := rec.IntervalSec
		if upstreamInterval > next {
			next = upstreamInterval
		}
		s.deviceFlows.finishPoll(rec.FlowID, next)
		return DeviceFlowPollDTO{Status: "pending", Interval: next}, nil
	case "slow_down":
		next := rec.IntervalSec + 5
		if upstreamInterval > next {
			next = upstreamInterval
		}
		s.deviceFlows.finishPoll(rec.FlowID, next)
		return DeviceFlowPollDTO{Status: "pending", Interval: next}, nil
	case "expired", "denied":
		s.deviceFlows.remove(rec.FlowID)
		return DeviceFlowPollDTO{Status: state}, nil
	case "connected":
		unlock := s.lockUserRefresh(userID)
		defer unlock()

		if ctx.Err() != nil || !s.deviceFlows.isActive(rec.FlowID, userID, sessionHash) {
			_ = s.provider.RevokeToken(context.Background(), tokens.AccessToken)
			return DeviceFlowPollDTO{Status: "expired"}, nil
		}

		prevConn, prevErr := s.repo.GetGitHubConnection(ctx, userID)
		profile, err := s.provider.GetAuthenticatedUser(ctx, tokens.AccessToken)
		if err != nil {
			if errors.Is(err, context.Canceled) || !s.deviceFlows.isActive(rec.FlowID, userID, sessionHash) {
				_ = s.provider.RevokeToken(context.Background(), tokens.AccessToken)
				return DeviceFlowPollDTO{Status: "expired"}, nil
			}
			s.deviceFlows.finishPoll(rec.FlowID, rec.IntervalSec)
			return DeviceFlowPollDTO{}, err
		}
		if ctx.Err() != nil || !s.deviceFlows.consumeActiveForUser(rec.FlowID, userID, sessionHash) {
			_ = s.provider.RevokeToken(context.Background(), tokens.AccessToken)
			return DeviceFlowPollDTO{Status: "expired"}, nil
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
		s.deviceFlows.finishPoll(rec.FlowID, rec.IntervalSec)
		return DeviceFlowPollDTO{}, errors.New("unexpected device flow state")
	}
}
