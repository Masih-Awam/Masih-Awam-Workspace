package sandboxd

import (
	"bufio"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"syscall"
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
	"nodejs.org":         true,
	"registry.npmjs.org": true,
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
	host := strings.ToLower(parsed.Hostname())
	if !allowedToolchainHosts[host] {
		return fmt.Errorf("%w: host %q is not allowlisted", ErrToolchainEgress, host)
	}
	return nil
}

// newToolchainHTTPClient builds an SSRF-hardened HTTPS client with connection-time IP validation
// and an explicit host allowlist for trusted toolchain downloads.
func newToolchainHTTPClient(timeout time.Duration) *http.Client {
	dialer := &net.Dialer{
		Timeout:   15 * time.Second,
		KeepAlive: 30 * time.Second,
		Control: func(_ string, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return fmt.Errorf("%w: invalid peer address", ErrToolchainEgress)
			}
			ip := net.ParseIP(host)
			if !isSafePublicIP(ip) {
				return fmt.Errorf("%w: disallowed peer IP %s", ErrToolchainEgress, host)
			}
			return nil
		},
	}
	return &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			DialContext:         dialer.DialContext,
			ForceAttemptHTTP2:   true,
			TLSHandshakeTimeout: 10 * time.Second,
		},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 3 {
				return fmt.Errorf("%w: too many redirects", ErrToolchainEgress)
			}
			return isAllowedToolchainURL(req.URL.String())
		},
	}
}

func verifyNodeTarballChecksum(ctx context.Context, client *http.Client, version, filename, archivePath string) error {
	shasumsURL := fmt.Sprintf("https://nodejs.org/dist/v%s/SHASUMS256.txt", version)
	if err := isAllowedToolchainURL(shasumsURL); err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, shasumsURL, nil)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrToolchainDownload, err)
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("%w: fetch SHASUMS256.txt: %w", ErrToolchainEgress, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: SHASUMS256.txt returned status %d", ErrToolchainDownload, resp.StatusCode)
	}

	var expectedHex string
	scanner := bufio.NewScanner(io.LimitReader(resp.Body, 256*1024))
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) == 2 && fields[1] == filename {
			expectedHex = strings.ToLower(fields[0])
			break
		}
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("%w: read SHASUMS256.txt: %w", ErrToolchainDownload, err)
	}
	if len(expectedHex) != 64 {
		return fmt.Errorf("%w: checksum entry missing for %s", ErrToolchainChecksum, filename)
	}
	expectedBytes, err := hex.DecodeString(expectedHex)
	if err != nil {
		return fmt.Errorf("%w: invalid checksum hex", ErrToolchainChecksum)
	}

	f, err := os.Open(archivePath)
	if err != nil {
		return fmt.Errorf("%w: open archive: %w", ErrToolchainDownload, err)
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return fmt.Errorf("%w: hash archive: %w", ErrToolchainDownload, err)
	}
	actualBytes := h.Sum(nil)
	if subtle.ConstantTimeCompare(actualBytes, expectedBytes) != 1 {
		return fmt.Errorf("%w: %s SHA-256 mismatch", ErrToolchainChecksum, filename)
	}
	return nil
}
