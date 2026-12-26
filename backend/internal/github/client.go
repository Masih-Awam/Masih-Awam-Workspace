package github

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/config"
)

const (
	defaultWebBaseURL = "https://github.com"
	defaultAPIBaseURL = "https://api.github.com"
	apiVersionHeader  = "2022-11-28"
	userAgentHeader   = "Masih-Awam-Workspace/1.0"
)

// Client implements Provider against official GitHub.com REST, OAuth, and GraphQL endpoints.
type Client struct {
	cfg        config.GitHubConfig
	webBaseURL string
	apiBaseURL string
	httpClient *http.Client
}

// NewClient creates a production GitHub Provider pinned to github.com and api.github.com.
func NewClient(cfg config.GitHubConfig, httpClient *http.Client) *Client {
	return newClient(cfg, defaultWebBaseURL, defaultAPIBaseURL, httpClient)
}

// NewTestClient creates a Client pointing at test HTTP servers (used by deterministic provider contract tests).
func NewTestClient(cfg config.GitHubConfig, webBaseURL, apiBaseURL string, httpClient *http.Client) *Client {
	return newClient(cfg, strings.TrimRight(webBaseURL, "/"), strings.TrimRight(apiBaseURL, "/"), httpClient)
}

func newClient(cfg config.GitHubConfig, webBase, apiBase string, httpClient *http.Client) *Client {
	webHost := hostOf(webBase)
	apiHost := hostOf(apiBase)
	if httpClient == nil {
		httpClient = &http.Client{
			Timeout: 20 * time.Second,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= 3 {
					return errors.New("too many redirects")
				}
				h := req.URL.Hostname()
				if h != webHost && h != apiHost {
					return fmt.Errorf("blocked cross-host redirect to %q", h)
				}
				if len(via) > 0 && req.URL.Host != via[0].URL.Host {
					req.Header.Del("Authorization")
				}
				return nil
			},
		}
	}
	return &Client{
		cfg:        cfg,
		webBaseURL: webBase,
		apiBaseURL: apiBase,
		httpClient: httpClient,
	}
}

func hostOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return u.Hostname()
}

func (c *Client) doAPIJSON(ctx context.Context, method, path, accessToken string, body any, out any) (http.Header, int, error) {
	if !c.cfg.Configured() {
		return nil, 0, &ProviderError{Sentinel: ErrUnconfigured, StatusCode: http.StatusServiceUnavailable, Code: "github_unconfigured", Message: "GitHub App integration is not configured on this Workspace server."}
	}
	var bodyReader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return nil, 0, err
		}
		bodyReader = bytes.NewReader(encoded)
	}
	target := c.apiBaseURL + path
	req, err := http.NewRequestWithContext(ctx, method, target, bodyReader)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", apiVersionHeader)
	req.Header.Set("User-Agent", userAgentHeader)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if accessToken != "" {
		req.Header.Set("Authorization", "Bearer "+accessToken)
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, 0, &ProviderError{Sentinel: err, StatusCode: http.StatusBadGateway, Code: "github_upstream_error", Message: "Failed to communicate with GitHub."}
	}
	defer func() { _ = resp.Body.Close() }()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, MaxResponseBytes+1))
	if err != nil {
		return resp.Header, resp.StatusCode, &ProviderError{Sentinel: err, StatusCode: http.StatusBadGateway, Code: "github_upstream_error", Message: "Failed to read response from GitHub."}
	}
	if int64(len(raw)) > MaxResponseBytes {
		return resp.Header, resp.StatusCode, &ProviderError{Sentinel: ErrTruncatedTree, StatusCode: http.StatusBadGateway, Code: "github_response_too_large", Message: "GitHub API response exceeded bounded size limit."}
	}
	if resp.StatusCode >= 400 {
		return resp.Header, resp.StatusCode, mapAPIError(resp.StatusCode, resp.Header, raw)
	}
	if out != nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			return resp.Header, resp.StatusCode, &ProviderError{Sentinel: err, StatusCode: http.StatusBadGateway, Code: "github_invalid_response", Message: "GitHub returned an invalid JSON payload."}
		}
	}
	return resp.Header, resp.StatusCode, nil
}

type apiErrorBody struct {
	Message          string `json:"message"`
	DocumentationURL string `json:"documentation_url"`
}

func mapAPIError(status int, hdr http.Header, raw []byte) error {
	var parsed apiErrorBody
	_ = json.Unmarshal(raw, &parsed)
	msg := strings.TrimSpace(parsed.Message)
	lower := strings.ToLower(msg)
	retryAfter, _ := strconv.Atoi(strings.TrimSpace(hdr.Get("Retry-After")))

	switch status {
	case http.StatusUnauthorized:
		return &ProviderError{Sentinel: ErrUnauthorized, StatusCode: status, Code: "github_unauthorized", Message: "GitHub authorization has expired or been revoked. Reconnect your GitHub account."}
	case http.StatusForbidden:
		if strings.Contains(lower, "rate limit") || hdr.Get("X-RateLimit-Remaining") == "0" {
			if retryAfter <= 0 {
				retryAfter = 60
			}
			return &ProviderError{Sentinel: ErrRateLimited, StatusCode: http.StatusTooManyRequests, Code: "github_rate_limited", Message: "GitHub API rate limit exceeded. Please retry later.", RetryAfter: retryAfter}
		}
		if strings.Contains(lower, "protected branch") || strings.Contains(lower, "branch protection") {
			return &ProviderError{Sentinel: ErrProtectedBranch, StatusCode: status, Code: "github_protected_branch", Message: sanitizeMessage(msg, "Target branch is protected by repository rules. Create a new branch and open a pull request.")}
		}
		return &ProviderError{Sentinel: ErrForbidden, StatusCode: status, Code: "github_forbidden", Message: sanitizeMessage(msg, "GitHub denied access to this resource or organization.")}
	case http.StatusNotFound:
		return &ProviderError{Sentinel: ErrNotFound, StatusCode: status, Code: "github_not_found", Message: sanitizeMessage(msg, "GitHub repository, branch, or resource was not found.")}
	case http.StatusConflict:
		if strings.Contains(lower, "git repository is empty") {
			return &ProviderError{Sentinel: ErrEmptyRepo, StatusCode: status, Code: "github_empty_repo", Message: "GitHub repository is empty."}
		}
		return &ProviderError{Sentinel: ErrConflict, StatusCode: status, Code: "github_conflict", Message: sanitizeMessage(msg, "GitHub remote head changed concurrently.")}
	case http.StatusUnprocessableEntity:
		if strings.Contains(lower, "protected branch") || strings.Contains(lower, "required status") {
			return &ProviderError{Sentinel: ErrProtectedBranch, StatusCode: status, Code: "github_protected_branch", Message: sanitizeMessage(msg, "Target branch is protected. Create a new branch and open a pull request.")}
		}
		return &ProviderError{Sentinel: ErrInvalidInput, StatusCode: status, Code: "github_unprocessable", Message: sanitizeMessage(msg, "GitHub rejected the request parameters.")}
	case http.StatusTooManyRequests:
		if retryAfter <= 0 {
			retryAfter = 60
		}
		return &ProviderError{Sentinel: ErrRateLimited, StatusCode: status, Code: "github_rate_limited", Message: "GitHub API rate limit exceeded. Please retry later.", RetryAfter: retryAfter}
	default:
		return &ProviderError{Sentinel: errors.New(msg), StatusCode: status, Code: "github_api_error", Message: sanitizeMessage(msg, "GitHub API request failed.")}
	}
}

func sanitizeMessage(raw, fallback string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return fallback
	}
	if len(trimmed) > 300 {
		trimmed = trimmed[:300]
	}
	// Never echo token-like prefixes in error messages.
	for _, prefix := range []string{"ghp_", "gho_", "ghu_", "ghs_", "github_pat_"} {
		if strings.Contains(trimmed, prefix) {
			return fallback
		}
	}
	return trimmed
}
