package projectdeps

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	OSVDefaultBaseURL = "https://api.osv.dev"
	osvMaxBatchSize   = 100
	osvMaxBatchBytes  = 4 << 20
	osvMaxDetailBytes = 1 << 20
)

type OSVClient struct {
	baseURL string
	client  *http.Client
}

// NewOSVClient returns the bounded OSV HTTP client. Redirects are never followed, proxies are not inherited,
// and only the two fixed OSV endpoints are reachable.
func NewOSVClient() *OSVClient {
	return NewOSVClientWithBaseURL(OSVDefaultBaseURL)
}

func NewOSVClientWithBaseURL(baseURL string) *OSVClient {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		base = OSVDefaultBaseURL
	}
	transport := &http.Transport{
		Proxy:                 nil,
		DialContext:           (&net.Dialer{Timeout: 5 * time.Second, KeepAlive: 15 * time.Second}).DialContext,
		TLSHandshakeTimeout:   5 * time.Second,
		ResponseHeaderTimeout: 10 * time.Second,
		IdleConnTimeout:       30 * time.Second,
		MaxIdleConns:          4,
		MaxIdleConnsPerHost:   2,
		DisableCompression:    false,
	}
	return &OSVClient{
		baseURL: base,
		client: &http.Client{
			Transport: transport,
			Timeout:   20 * time.Second,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

func (c *OSVClient) validateEndpointURL(raw string) error {
	if c.baseURL != OSVDefaultBaseURL && strings.HasPrefix(c.baseURL, "http://127.0.0.1") {
		// Test-only local server allowance; production base URL is fixed HTTPS.
		return nil
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || !strings.EqualFold(u.Hostname(), "api.osv.dev") {
		return errors.New("osv_untrusted_endpoint")
	}
	return nil
}

type OSVBatchQuery struct {
	Package OSVBatchPackage `json:"package"`
	Version string          `json:"version"`
}

type OSVBatchPackage struct {
	Ecosystem string `json:"ecosystem"`
	Name      string `json:"name"`
}

type OSVBatchResult struct {
	Vulns         []OSVVulnRef `json:"vulns,omitempty"`
	NextPageToken string       `json:"next_page_token,omitempty"`
}

type OSVVulnRef struct {
	ID       string `json:"id"`
	Modified string `json:"modified,omitempty"`
}

type OSVBatchResponse struct {
	Results       []OSVBatchResult `json:"results,omitempty"`
	NextPageToken string           `json:"next_page_token,omitempty"`
}

func osvEcosystem(ecosystem string) string {
	switch ecosystem {
	case "npm":
		return "npm"
	case "go":
		return "Go"
	case "cargo":
		return "crates.io"
	default:
		return ""
	}
}

func validCoordinate(c PackageCoord) bool {
	if c.Ecosystem == "" || c.Name == "" || c.Version == "" {
		return false
	}
	if len(c.Name) > 256 || len(c.Version) > 128 || strings.ContainsAny(c.Name, "\x00\n\r\t ") {
		return false
	}
	if osvEcosystem(c.Ecosystem) == "" {
		return false
	}
	return true
}

var advisoryIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$`)

func (c *OSVClient) QueryBatch(ctx context.Context, coords []PackageCoord) (OSVBatchResponse, error) {
	if len(coords) == 0 {
		return OSVBatchResponse{}, nil
	}
	if len(coords) > osvMaxBatchSize {
		return OSVBatchResponse{}, errors.New("osv_batch_too_large")
	}
	queries := make([]OSVBatchQuery, 0, len(coords))
	for _, coord := range coords {
		if !validCoordinate(coord) {
			return OSVBatchResponse{}, errors.New("osv_invalid_coordinate")
		}
		queries = append(queries, OSVBatchQuery{
			Package: OSVBatchPackage{Ecosystem: osvEcosystem(coord.Ecosystem), Name: coord.Name},
			Version: coord.Version,
		})
	}
	body, err := json.Marshal(map[string]any{"queries": queries})
	if err != nil {
		return OSVBatchResponse{}, err
	}
	endpoint := c.baseURL + "/v1/querybatch"
	if err := c.validateEndpointURL(endpoint); err != nil {
		return OSVBatchResponse{}, err
	}
	var out OSVBatchResponse
	if err := c.postJSON(ctx, endpoint, body, osvMaxBatchBytes, &out); err != nil {
		return OSVBatchResponse{}, err
	}
	return out, nil
}

type OSVVuln struct {
	ID               string         `json:"id"`
	Summary          string         `json:"summary"`
	Details          string         `json:"details"`
	Modified         string         `json:"modified"`
	Published        string         `json:"published"`
	Withdrawn        string         `json:"withdrawn"`
	Aliases          []string       `json:"aliases"`
	Severity         []OSVSeverity  `json:"severity"`
	Affected         []OSVAffected  `json:"affected"`
	References       []OSVReference `json:"references"`
	DatabaseSpecific map[string]any `json:"database_specific"`
}

type OSVSeverity struct {
	Type  string `json:"type"`
	Score string `json:"score"`
}

type OSVReference struct {
	Type string `json:"type"`
	URL  string `json:"url"`
}

type OSVAffected struct {
	Package           OSVAffectedPackage `json:"package"`
	Ranges            []OSVAffectedRange `json:"ranges"`
	Versions          []string           `json:"versions"`
	DatabaseSpecific  map[string]any     `json:"database_specific"`
	EcosystemSpecific map[string]any     `json:"ecosystem_specific"`
}

type OSVAffectedPackage struct {
	Ecosystem string `json:"ecosystem"`
	Name      string `json:"name"`
	PURL      string `json:"purl"`
}

type OSVAffectedRange struct {
	Type   string              `json:"type"`
	Events []map[string]string `json:"events"`
}

func (c *OSVClient) FetchVuln(ctx context.Context, id string) (OSVVuln, error) {
	if !advisoryIDPattern.MatchString(id) {
		return OSVVuln{}, errors.New("osv_invalid_advisory_id")
	}
	endpoint := c.baseURL + "/v1/vulns/" + url.PathEscape(id)
	if err := c.validateEndpointURL(endpoint); err != nil {
		return OSVVuln{}, err
	}
	var out OSVVuln
	if err := c.getJSON(ctx, endpoint, osvMaxDetailBytes, &out); err != nil {
		return OSVVuln{}, err
	}
	if out.ID == "" {
		return OSVVuln{}, errors.New("osv_invalid_vuln")
	}
	return out, nil
}

func (c *OSVClient) postJSON(ctx context.Context, endpoint string, body []byte, limit int64, out any) error {
	return c.doWithRetry(ctx, func() (*http.Request, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json")
		req.Header.Set("User-Agent", "masih-awam-workspace-projectdeps/1")
		return req, nil
	}, limit, out)
}

func (c *OSVClient) getJSON(ctx context.Context, endpoint string, limit int64, out any) error {
	return c.doWithRetry(ctx, func() (*http.Request, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("User-Agent", "masih-awam-workspace-projectdeps/1")
		return req, nil
	}, limit, out)
}

func (c *OSVClient) doWithRetry(ctx context.Context, build func() (*http.Request, error), limit int64, out any) error {
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		req, err := build()
		if err != nil {
			return err
		}
		resp, err := c.client.Do(req)
		if err != nil {
			lastErr = err
			if ctx.Err() != nil {
				return ctx.Err()
			}
			continue
		}
		if resp.StatusCode >= 300 && resp.StatusCode < 400 {
			_ = resp.Body.Close()
			return errors.New("osv_redirect_rejected")
		}
		retryable := resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500
		if retryable {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
			_ = resp.Body.Close()
			lastErr = fmt.Errorf("osv_http_%d", resp.StatusCode)
			if attempt == 0 {
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-time.After(150 * time.Millisecond):
				}
				continue
			}
			return lastErr
		}
		if resp.StatusCode != http.StatusOK {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
			_ = resp.Body.Close()
			return fmt.Errorf("osv_http_%d", resp.StatusCode)
		}
		raw, readErr := io.ReadAll(io.LimitReader(resp.Body, limit+1))
		_ = resp.Body.Close()
		if readErr != nil {
			return readErr
		}
		if int64(len(raw)) > limit {
			return errors.New("osv_response_too_large")
		}
		if err := json.Unmarshal(raw, out); err != nil {
			return errors.New("osv_invalid_json")
		}
		return nil
	}
	if lastErr == nil {
		lastErr = errors.New("osv_request_failed")
	}
	return lastErr
}

// NormalizeOSVVuln converts an OSV advisory into a normalized finding for one package coordinate.
func NormalizeOSVVuln(v OSVVuln, coord PackageCoord) Finding {
	aliases := append([]string{}, v.Aliases...)
	if len(aliases) > 0 {
		sort.Strings(aliases)
	}
	severity, score := deriveSeverity(v)
	fixed := fixedVersionsFor(v, coord)
	affectedRange := affectedRangeFor(v, coord)
	f := Finding{
		AdvisoryID: v.ID, Aliases: aliases, Summary: strings.TrimSpace(v.Summary),
		Severity: severity, CVSSScore: score, AffectedRange: affectedRange,
		FixedVersions: fixed, Published: v.Published, Modified: v.Modified,
		Withdrawn: v.Withdrawn, SourceURL: "https://osv.dev/vulnerability/" + url.PathEscape(v.ID),
		Package: coord,
	}
	if f.Summary == "" {
		f.Summary = "No summary provided by advisory source."
	}
	return f
}

func deriveSeverity(v OSVVuln) (string, *float64) {
	for _, src := range []map[string]any{v.DatabaseSpecific} {
		if sev := strings.ToLower(strings.TrimSpace(asString(src["severity"]))); sev != "" {
			return normalizeSeverityLabel(sev), nil
		}
	}
	for _, a := range v.Affected {
		if sev := strings.ToLower(strings.TrimSpace(asString(a.DatabaseSpecific["severity"]))); sev != "" {
			return normalizeSeverityLabel(sev), nil
		}
		if sev := strings.ToLower(strings.TrimSpace(asString(a.EcosystemSpecific["severity"]))); sev != "" {
			return normalizeSeverityLabel(sev), nil
		}
	}
	for _, s := range v.Severity {
		label := strings.ToUpper(strings.TrimSpace(s.Type))
		if label == "CVSS_V3" || label == "CVSS_V3_0" || label == "CVSS_V3_1" {
			if score, ok := parseCVSS3BaseScore(s.Score); ok {
				return severityFromScore(score), &score
			}
		}
	}
	return "unknown", nil
}

func normalizeSeverityLabel(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "critical":
		return "critical"
	case "high":
		return "high"
	case "moderate", "medium":
		return "moderate"
	case "low":
		return "low"
	default:
		return "unknown"
	}
}

func severityFromScore(score float64) string {
	switch {
	case score >= 9.0:
		return "critical"
	case score >= 7.0:
		return "high"
	case score >= 4.0:
		return "moderate"
	case score > 0:
		return "low"
	default:
		return "unknown"
	}
}

// parseCVSS3BaseScore implements the CVSS v3.0/v3.1 base score equations (FIRST specification).
func parseCVSS3BaseScore(vector string) (float64, bool) {
	v := strings.TrimSpace(vector)
	v = strings.TrimPrefix(v, "CVSS:3.1/")
	v = strings.TrimPrefix(v, "CVSS:3.0/")
	if !strings.Contains(vector, "CVSS:3.") {
		return 0, false
	}
	metrics := map[string]string{}
	for _, part := range strings.Split(v, "/") {
		kv := strings.SplitN(part, ":", 2)
		if len(kv) != 2 {
			continue
		}
		metrics[kv[0]] = kv[1]
	}
	avMap := map[string]float64{"N": 0.85, "A": 0.62, "L": 0.55, "P": 0.2}
	acMap := map[string]float64{"L": 0.77, "H": 0.44}
	uiMap := map[string]float64{"N": 0.85, "R": 0.62}
	ciaMap := map[string]float64{"H": 0.56, "L": 0.22, "N": 0.0}
	av, ok1 := avMap[metrics["AV"]]
	ac, ok2 := acMap[metrics["AC"]]
	ui, ok3 := uiMap[metrics["UI"]]
	conf, ok4 := ciaMap[metrics["C"]]
	integ, ok5 := ciaMap[metrics["I"]]
	avail, ok6 := ciaMap[metrics["A"]]
	scope := metrics["S"]
	prKey := metrics["PR"]
	if !ok1 || !ok2 || !ok3 || !ok4 || !ok5 || !ok6 || (scope != "U" && scope != "C") {
		return 0, false
	}
	prMap := map[string]map[string]float64{
		"U": {"N": 0.85, "L": 0.62, "H": 0.27},
		"C": {"N": 0.85, "L": 0.68, "H": 0.5},
	}
	pr, ok := prMap[scope][prKey]
	if !ok {
		return 0, false
	}
	iss := 1 - (1-conf)*(1-integ)*(1-avail)
	var impact float64
	if scope == "U" {
		impact = 6.42 * iss
	} else {
		impact = 7.52*(iss-0.029) - 3.25*math.Pow(iss-0.02, 15)
	}
	if impact <= 0 {
		return 0, true
	}
	exploitability := 8.22 * av * ac * pr * ui
	var base float64
	if scope == "U" {
		base = math.Min(impact+exploitability, 10)
	} else {
		base = math.Min(1.08*(impact+exploitability), 10)
	}
	rounded := math.Ceil((base-1e-9)*10) / 10
	return rounded, true
}

func affectedRangeFor(v OSVVuln, coord PackageCoord) string {
	var parts []string
	for _, a := range v.Affected {
		if a.Package.Name != "" && !strings.EqualFold(a.Package.Name, coord.Name) {
			continue
		}
		for _, r := range a.Ranges {
			var events []string
			for _, ev := range r.Events {
				keys := make([]string, 0, len(ev))
				for k := range ev {
					keys = append(keys, k)
				}
				sort.Strings(keys)
				for _, k := range keys {
					switch k {
					case "introduced":
						if ev[k] == "0" {
							events = append(events, ">=0")
						} else {
							events = append(events, ">="+ev[k])
						}
					case "fixed":
						events = append(events, "<"+ev[k])
					case "last_affected":
						events = append(events, "<="+ev[k])
					case "limit":
						events = append(events, "<"+ev[k])
					}
				}
			}
			if len(events) > 0 {
				parts = append(parts, strings.Join(events, " "))
			}
		}
		if len(parts) == 0 && len(a.Versions) > 0 {
			parts = append(parts, "versions: "+strings.Join(a.Versions, ", "))
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return strings.Join(uniqueSortedStrings(parts), "; ")
}

func fixedVersionsFor(v OSVVuln, coord PackageCoord) []string {
	var fixed []string
	for _, a := range v.Affected {
		if a.Package.Name != "" && !strings.EqualFold(a.Package.Name, coord.Name) {
			continue
		}
		for _, r := range a.Ranges {
			for _, ev := range r.Events {
				if f := strings.TrimSpace(ev["fixed"]); f != "" {
					fixed = append(fixed, f)
				}
			}
		}
	}
	return uniqueSortedStrings(fixed)
}

var _ = strconv.Itoa
