package sandboxd

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"time"
)

var (
	// ErrToolchainEgress indicates DNS, TCP, or TLS failure reaching an allowed toolchain registry.
	ErrToolchainEgress = errors.New("toolchain egress unavailable")
	// ErrToolchainDownload indicates an HTTP or archive extraction failure from an allowed toolchain host.
	ErrToolchainDownload = errors.New("toolchain download failed")
	// ErrToolchainChecksum indicates SHA-256 verification failure on a downloaded toolchain archive.
	ErrToolchainChecksum = errors.New("toolchain checksum mismatch")
)

var allowedToolchainHosts = map[string]bool{
	"nodejs.org":                           true,
	"registry.npmjs.org":                   true,
	"github.com":                           true,
	"release-assets.githubusercontent.com": true,
	"objects.githubusercontent.com":        true,
	"storage.googleapis.com":               true,
	"go.dev":                               true,
	"dl.google.com":                        true,
	"static.rust-lang.org":                 true,
}

// isSafePublicIP rejects loopback, private (RFC 1918 / ULA), link-local, metadata, CGNAT,
// multicast, and unspecified IP addresses to prevent SSRF via DNS rebinding.
func isSafePublicIP(ip net.IP) bool {
	if ip == nil {
		return false
	}
	if ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() || ip.IsPrivate() {
		return false
	}
	if ipv4 := ip.To4(); ipv4 != nil {
		// Block RFC 6598 CGNAT (100.64.0.0/10) and link-local metadata (169.254.0.0/16).
		if ipv4[0] == 100 && ipv4[1] >= 64 && ipv4[1] <= 127 {
			return false
		}
		if ipv4[0] == 169 && ipv4[1] == 254 {
			return false
		}
	}
	return true
}

func isAllowedToolchainURL(rawURL string) error {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return fmt.Errorf("%w: invalid url", ErrToolchainDownload)
	}
	if parsed.Scheme != "https" {
		return fmt.Errorf("%w: only https is permitted", ErrToolchainEgress)
	}
	if parsed.User != nil {
		return fmt.Errorf("%w: url credentials are not permitted", ErrToolchainEgress)
	}
	if port := parsed.Port(); port != "" && port != "443" {
		return fmt.Errorf("%w: nonstandard HTTPS port is not permitted", ErrToolchainEgress)
	}
	host := strings.ToLower(parsed.Hostname())
	if !allowedToolchainHosts[host] {
		return fmt.Errorf("%w: host %q is not allowlisted", ErrToolchainEgress, host)
	}
	return nil
}

// newToolchainHTTPClient builds an SSRF-hardened HTTPS client with connection-time IP validation
// and an explicit host allowlist for trusted toolchain downloads.
func newToolchainHTTPClient(timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout:   timeout,
		Transport: pinnedToolchainTransport{timeout: 15 * time.Second},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 3 {
				return fmt.Errorf("%w: too many redirects", ErrToolchainEgress)
			}
			return isAllowedToolchainURL(req.URL.String())
		},
	}
}

type pinnedToolchainTransport struct {
	timeout     time.Duration
	lookupIP    func(context.Context, string) ([]net.IP, error)
	dialContext func(context.Context, string, string) (net.Conn, error)
}

func (t pinnedToolchainTransport) lookup(ctx context.Context, host string) ([]net.IP, error) {
	if t.lookupIP != nil {
		return t.lookupIP(ctx, host)
	}
	addresses, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	ips := make([]net.IP, 0, len(addresses))
	for _, address := range addresses {
		ips = append(ips, address.IP)
	}
	return ips, err
}

func (t pinnedToolchainTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if err := isAllowedToolchainURL(req.URL.String()); err != nil {
		return nil, err
	}
	ips, err := t.lookup(req.Context(), req.URL.Hostname())
	if err != nil || len(ips) == 0 {
		return nil, fmt.Errorf("%w: DNS resolution failed", ErrToolchainEgress)
	}
	validOrigin := make([]net.IP, 0, len(ips))
	for _, ip := range ips {
		if !isSafePublicIP(ip) {
			return nil, fmt.Errorf("%w: registry resolved to a disallowed address", ErrToolchainEgress)
		}
		validOrigin = append(validOrigin, ip)
	}
	sort.Slice(validOrigin, func(i, j int) bool { return validOrigin[i].String() < validOrigin[j].String() })
	proxy, err := toolchainProxyForURL(req.URL)
	if err != nil {
		return nil, err
	}
	var validProxy []net.IP
	if proxy != nil {
		pp := proxy.Port()
		if pp == "" {
			pp = "80"
		}
		proxys, e := t.lookup(req.Context(), proxy.Hostname())
		if e != nil || len(proxys) == 0 {
			return nil, fmt.Errorf("%w: proxy DNS resolution failed", ErrToolchainEgress)
		}
		for _, p := range proxys {
			if isSafePublicIP(p) || isConfiguredProxyPeer(p.String(), net.JoinHostPort(p.String(), pp), proxy, proxys) {
				validProxy = append(validProxy, p)
			}
		}
		if len(validProxy) == 0 {
			return nil, fmt.Errorf("%w: proxy resolved to disallowed address", ErrToolchainEgress)
		}
	}
	port := req.URL.Port()
	if port == "" {
		port = "443"
	}
	dialer := &net.Dialer{Timeout: t.timeout, KeepAlive: 30 * time.Second}
	for _, origin := range validOrigin {
		allowedPeers := validOrigin
		if proxy != nil {
			allowedPeers = validProxy
		}
		selected := origin
		if proxy != nil {
			selected = validProxy[0]
		}
		proxyURL := proxy
		if proxy != nil {
			clone := *proxy
			clone.Host = net.JoinHostPort(selected.String(), func() string {
				p := proxy.Port()
				if p == "" {
					return "80"
				}
				return p
			}())
			proxyURL = &clone
		}
		clone := pinnedToolchainRequest(req, origin, port)
		transport := &http.Transport{Proxy: func(*http.Request) (*url.URL, error) { return proxyURL, nil }, TLSClientConfig: toolchainTLSConfig(req.URL.Hostname()), TLSHandshakeTimeout: 10 * time.Second, DisableKeepAlives: true, DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			host, _, e := net.SplitHostPort(address)
			if e != nil {
				return nil, e
			}
			ip := net.ParseIP(host)
			if ip == nil {
				return nil, fmt.Errorf("%w: unpinned dial target", ErrToolchainEgress)
			}
			permitted := false
			for _, candidate := range allowedPeers {
				if candidate.Equal(ip) {
					permitted = true
				}
			}
			if !permitted {
				return nil, fmt.Errorf("%w: unapproved dial peer", ErrToolchainEgress)
			}
			if t.dialContext != nil {
				return t.dialContext(ctx, network, address)
			}
			return dialer.DialContext(ctx, network, address)
		}}
		resp, e := transport.RoundTrip(clone)
		if e == nil {
			resp.Request = req
			return resp, nil
		}
		transport.CloseIdleConnections()
		err = e
	}
	return nil, fmt.Errorf("%w: pinned registry connection failed: %v", ErrToolchainEgress, err)
}

func pinnedToolchainRequest(req *http.Request, origin net.IP, port string) *http.Request {
	clone := req.Clone(req.Context())
	clone.URL = new(url.URL)
	*clone.URL = *req.URL
	clone.URL.Host = net.JoinHostPort(origin.String(), port)
	clone.Host = req.URL.Hostname()
	if port != "443" {
		clone.Host = net.JoinHostPort(clone.Host, port)
	}
	return clone
}

func toolchainTLSConfig(serverName string) *tls.Config {
	return &tls.Config{ServerName: serverName, MinVersion: tls.VersionTLS12}
}

func toolchainProxyForURL(target *url.URL) (*url.URL, error) {
	if target == nil || !allowedToolchainHosts[strings.ToLower(target.Hostname())] {
		return nil, nil
	}
	proxyRaw := strings.TrimSpace(os.Getenv("HTTPS_PROXY"))
	if proxyRaw == "" {
		proxyRaw = strings.TrimSpace(os.Getenv("https_proxy"))
	}
	if proxyRaw == "" {
		proxyRaw = strings.TrimSpace(os.Getenv("HTTP_PROXY"))
	}
	if proxyRaw == "" {
		proxyRaw = strings.TrimSpace(os.Getenv("http_proxy"))
	}
	if proxyRaw == "" {
		return nil, nil
	}
	p, err := url.Parse(proxyRaw)
	if err != nil || p.Scheme != "http" || p.Hostname() == "" || (p.Path != "" && p.Path != "/") || p.RawQuery != "" || p.Fragment != "" {
		return nil, fmt.Errorf("%w: invalid HTTPS proxy configuration", ErrToolchainEgress)
	}
	if p.User != nil {
		return nil, fmt.Errorf("%w: authenticated HTTPS proxies are not supported", ErrToolchainEgress)
	}
	if noProxyMatches(target, strings.TrimSpace(os.Getenv("NO_PROXY"))+","+strings.TrimSpace(os.Getenv("no_proxy"))) {
		return nil, nil
	}
	return p, nil
}

func noProxyMatches(target *url.URL, list string) bool {
	if target == nil {
		return false
	}
	host := strings.ToLower(target.Hostname())
	port := target.Port()
	if port == "" {
		switch target.Scheme {
		case "https":
			port = "443"
		case "http":
			port = "80"
		}
	}
	for _, item := range strings.Split(list, ",") {
		item = strings.TrimSpace(strings.ToLower(item))
		if item == "*" {
			return true
		}
		itemPort := ""
		if strings.HasPrefix(item, "[") {
			if end := strings.LastIndex(item, "]:"); end >= 0 {
				itemPort = item[end+2:]
				item = item[1:end]
			}
		} else if strings.Count(item, ":") == 1 {
			parts := strings.SplitN(item, ":", 2)
			item, itemPort = parts[0], parts[1]
		}
		if itemPort != "" && itemPort != port {
			continue
		}
		item = strings.TrimPrefix(item, ".")
		if item != "" && (host == item || strings.HasSuffix(host, "."+item)) {
			return true
		}
	}
	return false
}

func isConfiguredProxyPeer(host, address string, proxy *url.URL, resolved []net.IP) bool {
	parsedHost := net.ParseIP(host)
	if proxy == nil || proxy.Scheme != "http" || proxy.User != nil || parsedHost == nil {
		return false
	}
	port := proxy.Port()
	if port == "" {
		port = "80"
	}
	if address != net.JoinHostPort(host, port) {
		return false
	}
	for _, ip := range resolved {
		if ip.String() == host {
			return true
		}
	}
	return false
}

func verifyNodeTarballChecksum(_ context.Context, _ *http.Client, version, filename, archivePath string) error {
	if version != nodeJSVersion {
		return fmt.Errorf("%w: no reviewed Node.js pin for version %s (expected %s)", ErrTrustPinMissing, version, nodeJSVersion)
	}
	var pin pinnedAsset
	found := false
	for _, candidate := range nodeArchivePins {
		if candidate.Name == filename {
			pin = candidate
			found = true
			break
		}
	}
	if !found {
		return fmt.Errorf("%w: no reviewed Node.js archive pin for %s", ErrTrustPinMissing, filename)
	}
	if !validSHA256Hex(pin.SHA256) {
		return fmt.Errorf("%w: malformed Node.js checksum pin for %s", ErrInvalidChecksumManifest, filename)
	}
	return verifyFileSHA256(archivePath, pin.SHA256)
}
