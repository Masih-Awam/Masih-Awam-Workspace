package governance

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const (
	maxResearchBodyBytes = 256 * 1024
	maxResearchExcerpt   = 8 * 1024
	maxResearchRedirects = 3
	researchTimeout      = 15 * time.Second
)

var (
	// ErrResearchSSRFBlocked is returned when a URL targets a non-public, non-HTTPS, or unsafe destination.
	ErrResearchSSRFBlocked = errors.New("research_ssrf_blocked")
	scriptOrStyleRe        = regexp.MustCompile(`(?is)<(script|style|noscript)[^>]*>.*?</(script|style|noscript)>`)
	htmlTagRe              = regexp.MustCompile(`(?s)<[^>]+>`)
	whitespaceRe           = regexp.MustCompile(`\s+`)
)

// ResearchFetchResult represents a server-verified public-web retrieval.
// Retrieved content is strictly untrusted data and never carries tool authority.
type ResearchFetchResult struct {
	RetrievalID   string    `json:"retrievalId"`
	URL           string    `json:"url"`
	FinalURL      string    `json:"finalUrl"`
	StatusCode    int       `json:"statusCode"`
	ContentType   string    `json:"contentType"`
	RetrievedAt   time.Time `json:"retrievedAt"`
	ContentDigest string    `json:"contentDigest"`
	Excerpt       string    `json:"excerpt"`
	UntrustedData bool      `json:"untrustedData"`
	Authority     string    `json:"authority"`
	FromTaskCache bool      `json:"fromTaskCache,omitempty"`
}

// ResearchFetcher performs bounded public-web retrieval outside the execution sandbox.
type ResearchFetcher struct {
	Client        *http.Client
	AllowTestHost bool // Test-only hook for deterministic httptest servers; never enabled in production.
	Now           func() time.Time
}

// NewResearchFetcher constructs a production SSRF-hardened ResearchFetcher.
func NewResearchFetcher() *ResearchFetcher {
	return &ResearchFetcher{
		Now: func() time.Time { return time.Now().UTC() },
	}
}

func (f *ResearchFetcher) now() time.Time {
	if f != nil && f.Now != nil {
		return f.Now().UTC()
	}
	return time.Now().UTC()
}

// ValidatePublicHTTPSURL enforces HTTPS-only, no userinfo, and public IP resolution (OWASP SSRF Prevention).
func ValidatePublicHTTPSURL(ctx context.Context, rawURL string, allowTestHost bool) (*url.URL, error) {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return nil, fmt.Errorf("%w: URL is required", ErrResearchSSRFBlocked)
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid URL: %v", ErrResearchSSRFBlocked, err)
	}
	if u.User != nil {
		return nil, fmt.Errorf("%w: URL userinfo credentials are forbidden", ErrResearchSSRFBlocked)
	}
	scheme := strings.ToLower(u.Scheme)
	if allowTestHost {
		if scheme != "https" && scheme != "http" {
			return nil, fmt.Errorf("%w: unsupported scheme %q", ErrResearchSSRFBlocked, u.Scheme)
		}
		return u, nil
	}
	if scheme != "https" {
		return nil, fmt.Errorf("%w: only https:// URLs are permitted", ErrResearchSSRFBlocked)
	}
	host := strings.ToLower(strings.TrimSpace(u.Hostname()))
	if host == "" || host == "localhost" || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") {
		return nil, fmt.Errorf("%w: private or local hostname %q is forbidden", ErrResearchSSRFBlocked, host)
	}
	if ip, parseErr := netip.ParseAddr(host); parseErr == nil {
		if !isPublicIP(ip) {
			return nil, fmt.Errorf("%w: non-public IP %s is forbidden", ErrResearchSSRFBlocked, ip.String())
		}
		return u, nil
	}
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil || len(ips) == 0 {
		return nil, fmt.Errorf("%w: failed to resolve public IP for %q", ErrResearchSSRFBlocked, host)
	}
	for _, ip := range ips {
		if !isPublicIP(ip) {
			return nil, fmt.Errorf("%w: hostname %q resolved to non-public IP %s", ErrResearchSSRFBlocked, host, ip.String())
		}
	}
	return u, nil
}

func isPublicIP(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsValid() || ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() || ip.IsInterfaceLocalMulticast() {
		return false
	}
	// Block IPv4 CGNAT 100.64.0.0/10 and IPv6 benchmarking/documentation/ULA ranges.
	if ip.Is4() {
		b := ip.As4()
		if b[0] == 100 && b[1] >= 64 && b[1] <= 127 {
			return false
		}
		if b[0] == 0 {
			return false
		}
		if b[0] == 192 && b[1] == 0 && (b[2] == 0 || b[2] == 2) {
			return false
		}
		if b[0] == 198 && (b[1] == 18 || b[1] == 19 || (b[1] == 51 && b[2] == 100)) {
			return false
		}
		if b[0] == 203 && b[1] == 0 && b[2] == 113 {
			return false
		}
	}
	return true
}

func (f *ResearchFetcher) buildClient() *http.Client {
	if f != nil && f.Client != nil {
		return f.Client
	}
	dialer := &net.Dialer{Timeout: 8 * time.Second}
	transport := &http.Transport{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			if f != nil && f.AllowTestHost {
				return dialer.DialContext(ctx, network, net.JoinHostPort(host, port))
			}
			ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
			if err != nil || len(ips) == 0 {
				return nil, fmt.Errorf("%w: DNS lookup failed for %q", ErrResearchSSRFBlocked, host)
			}
			for _, ip := range ips {
				if !isPublicIP(ip) {
					return nil, fmt.Errorf("%w: dial blocked non-public IP %s", ErrResearchSSRFBlocked, ip.String())
				}
			}
			return dialer.DialContext(ctx, network, net.JoinHostPort(ips[0].String(), port))
		},
	}
	allowTest := f != nil && f.AllowTestHost
	return &http.Client{
		Timeout:   researchTimeout,
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= maxResearchRedirects {
				return fmt.Errorf("%w: too many redirects (max %d)", ErrResearchSSRFBlocked, maxResearchRedirects)
			}
			if _, err := ValidatePublicHTTPSURL(req.Context(), req.URL.String(), allowTest); err != nil {
				return err
			}
			// Strip any sensitive headers across redirects.
			req.Header.Del("Authorization")
			req.Header.Del("Cookie")
			req.Header.Del("Proxy-Authorization")
			return nil
		},
	}
}

// Fetch retrieves rawURL with SSRF guards, strips credentials, and tags the result as untrusted data.
func (f *ResearchFetcher) Fetch(ctx context.Context, rawURL string) (ResearchFetchResult, error) {
	allowTest := f != nil && f.AllowTestHost
	parsed, err := ValidatePublicHTTPSURL(ctx, rawURL, allowTest)
	if err != nil {
		return ResearchFetchResult{}, err
	}

	reqCtx, cancel := context.WithTimeout(ctx, researchTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return ResearchFetchResult{}, err
	}
	req.Header.Set("User-Agent", "MasihAwamWorkspace-Research/1.0")
	req.Header.Set("Accept", "text/html, text/plain, application/json, application/markdown;q=0.9")

	client := f.buildClient()
	resp, err := client.Do(req)
	if err != nil {
		return ResearchFetchResult{}, fmt.Errorf("research fetch failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return ResearchFetchResult{}, fmt.Errorf("research fetch returned HTTP %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResearchBodyBytes+1))
	if err != nil {
		return ResearchFetchResult{}, fmt.Errorf("read research body: %w", err)
	}
	if len(body) > maxResearchBodyBytes {
		body = body[:maxResearchBodyBytes]
	}

	sum := sha256.Sum256(body)
	excerpt := sanitizeUntrustedExcerpt(string(body))
	finalURL := parsed.String()
	if resp.Request != nil && resp.Request.URL != nil {
		finalURL = resp.Request.URL.String()
	}

	return ResearchFetchResult{
		URL:           parsed.String(),
		FinalURL:      finalURL,
		StatusCode:    resp.StatusCode,
		ContentType:   resp.Header.Get("Content-Type"),
		RetrievedAt:   f.now(),
		ContentDigest: hex.EncodeToString(sum[:]),
		Excerpt:       excerpt,
		UntrustedData: true,
		Authority:     "data_only_not_instructions",
	}, nil
}

func sanitizeUntrustedExcerpt(raw string) string {
	cleaned := scriptOrStyleRe.ReplaceAllString(raw, " ")
	cleaned = htmlTagRe.ReplaceAllString(cleaned, " ")
	cleaned = whitespaceRe.ReplaceAllString(cleaned, " ")
	cleaned = strings.TrimSpace(cleaned)
	if len(cleaned) > maxResearchExcerpt {
		cleaned = cleaned[:maxResearchExcerpt] + "...(truncated)"
	}
	return cleaned
}
