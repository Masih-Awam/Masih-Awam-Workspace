package sandboxd

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestToolchainURLAllowlistAndIPGuard(t *testing.T) {
	if err := isAllowedToolchainURL("https://nodejs.org/dist/v26.14.0/SHASUMS256.txt"); err != nil {
		t.Fatalf("expected nodejs.org https URL to be allowed, got %v", err)
	}
	for _, bad := range []string{
		"http://nodejs.org/dist/v26.14.0/SHASUMS256.txt",
		"https://evil.example.com/node.tar.xz",
		"https://user:pass@nodejs.org/dist/node.tar.xz",
		"https://127.0.0.1/node.tar.xz",
		"https://nodejs.org:8443/node.tar.xz",
	} {
		if err := isAllowedToolchainURL(bad); err == nil {
			t.Fatalf("expected %q to be rejected", bad)
		}
	}

	for _, disallowed := range []string{"127.0.0.1", "10.0.0.5", "172.16.0.2", "192.168.1.1", "169.254.169.254", "100.64.0.1", "::1", "fc00::1"} {
		ip := net.ParseIP(disallowed)
		if isSafePublicIP(ip) {
			t.Fatalf("expected %s to be blocked as non-public IP", disallowed)
		}
	}
	if !isSafePublicIP(net.ParseIP("104.20.23.46")) {
		t.Fatalf("expected public IPv4 to be allowed")
	}

	// Ensure Dialer.Control refuses connections to loopback even if a test server listens locally.
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "ok")
	}))
	defer srv.Close()
	client := newToolchainHTTPClient(2 * time.Second)
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, srv.URL, nil)
	if _, err := client.Do(req); !errors.Is(err, ErrToolchainEgress) {
		t.Fatalf("expected ErrToolchainEgress on loopback dial, got %v", err)
	}
}

func TestToolchainProxySelectionAndPinGuard(t *testing.T) {
	t.Setenv("HTTPS_PROXY", "http://192.168.1.20:8080")
	t.Setenv("https_proxy", "")
	t.Setenv("NO_PROXY", "")
	p, err := toolchainProxyForURL(mustToolchainURL("https://nodejs.org/dist/node.tar.xz"))
	if err != nil || p == nil || p.Host != "192.168.1.20:8080" {
		t.Fatalf("expected configured proxy, got %#v, %v", p, err)
	}
	t.Setenv("HTTPS_PROXY", "http://proxy.internal:8080/")
	p, err = toolchainProxyForURL(mustToolchainURL("https://nodejs.org/path"))
	if err != nil || p == nil || p.Host != "proxy.internal:8080" {
		t.Fatalf("trailing slash on proxy URL should be accepted, got %#v, %v", p, err)
	}
	t.Setenv("HTTPS_PROXY", "http://192.168.1.20:8080")
	p, err = toolchainProxyForURL(mustToolchainURL("https://nodejs.org/path"))
	if err != nil || p == nil {
		t.Fatalf("expected private test proxy, got %#v, %v", p, err)
	}
	if !isConfiguredProxyPeer("192.168.1.20", "192.168.1.20:8080", p, []net.IP{net.ParseIP("192.168.1.20")}) {
		t.Fatal("private IP exception should apply to the exact trusted proxy endpoint")
	}
	if isConfiguredProxyPeer("192.168.1.21", "192.168.1.21:8080", p, []net.IP{net.ParseIP("192.168.1.20")}) {
		t.Fatal("private IP exception must not apply to a different peer")
	}
	if _, err := toolchainProxyForURL(mustToolchainURL("https://evil.example/path")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("NO_PROXY", "nodejs.org")
	p, err = toolchainProxyForURL(mustToolchainURL("https://nodejs.org/path"))
	if err != nil || p != nil {
		t.Fatalf("NO_PROXY should select direct routing, got %#v, %v", p, err)
	}
	if !noProxyMatches(mustToolchainURL("https://nodejs.org/path"), "nodejs.org:443") {
		t.Fatal("NO_PROXY host:443 entry did not match")
	}
	if !noProxyMatches(mustToolchainURL("https://sub.nodejs.org/path"), ".nodejs.org:443") {
		t.Fatal("NO_PROXY leading-dot domain with port did not match subdomain")
	}
	if noProxyMatches(mustToolchainURL("https://nodejs.org/path"), "nodejs.org:8443") {
		t.Fatal("NO_PROXY mismatched port should not match")
	}
}

func TestPinnedOriginRetainsHostAndTLSName(t *testing.T) {
	req, err := http.NewRequest(http.MethodGet, "https://nodejs.org/dist/v26.14.0/node.tar.xz", nil)
	if err != nil {
		t.Fatal(err)
	}
	clone := pinnedToolchainRequest(req, net.ParseIP("104.20.23.46"), "443")
	if clone.URL.Host != "104.20.23.46:443" {
		t.Fatalf("CONNECT target not pinned: %s", clone.URL.Host)
	}
	if clone.Host != "nodejs.org" {
		t.Fatalf("HTTP Host changed from allowlisted hostname: %s", clone.Host)
	}
	if name := toolchainTLSConfig(req.URL.Hostname()).ServerName; name != "nodejs.org" {
		t.Fatalf("TLS SNI/certificate hostname changed: %s", name)
	}
}

func TestPinnedProxyRoundTripUsesPinnedConnectAuthority(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := listener.Close(); err != nil {
			t.Errorf("close listener: %v", err)
		}
	}()
	t.Setenv("HTTPS_PROXY", "http://"+listener.Addr().String())
	t.Setenv("https_proxy", "")
	t.Setenv("HTTP_PROXY", "")
	t.Setenv("http_proxy", "")
	t.Setenv("NO_PROXY", "")
	connectSeen := make(chan string, 1)
	go func() {
		conn, e := listener.Accept()
		if e != nil {
			return
		}
		defer func() {
			if err := conn.Close(); err != nil {
				t.Errorf("close connection: %v", err)
			}
		}()
		line, e := bufio.NewReader(conn).ReadString('\n')
		if e == nil {
			connectSeen <- strings.TrimSpace(line)
		}
		_, _ = io.WriteString(conn, "HTTP/1.1 403 Forbidden\r\nContent-Length: 0\r\n\r\n")
	}()
	lookup := func(_ context.Context, host string) ([]net.IP, error) {
		if host == "nodejs.org" {
			return []net.IP{net.ParseIP("104.20.23.46")}, nil
		}
		if host == "127.0.0.1" {
			return []net.IP{net.ParseIP("127.0.0.1")}, nil
		}
		return nil, fmt.Errorf("unexpected lookup host %q", host)
	}
	req, _ := http.NewRequest(http.MethodGet, "https://nodejs.org/dist/node.tar.xz", nil)
	transport := pinnedToolchainTransport{timeout: time.Second, lookupIP: lookup}
	if _, err := transport.RoundTrip(req); err == nil {
		t.Fatal("expected proxy denial after observing CONNECT")
	}
	select {
	case got := <-connectSeen:
		if got != "CONNECT 104.20.23.46:443 HTTP/1.1" {
			t.Fatalf("CONNECT did not use pinned origin: %q", got)
		}
	case <-time.After(time.Second):
		t.Fatal("local proxy did not receive CONNECT")
	}
}

func TestToolchainRedirectAllowlistCheckedBeforeRoundTrip(t *testing.T) {
	allowedCalls := 0
	allowedClient := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		allowedCalls++
		resp := &http.Response{StatusCode: http.StatusFound, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(""))}
		if req.URL.Path == "/start" {
			resp.Header.Set("Location", "https://nodejs.org/final")
			return resp, nil
		}
		resp.StatusCode = http.StatusOK
		return resp, nil
	}), CheckRedirect: newToolchainHTTPClient(time.Second).CheckRedirect}
	resp, err := allowedClient.Get("https://nodejs.org/start")
	if err != nil {
		t.Fatalf("allowlisted redirect rejected: %v", err)
	}
	_ = resp.Body.Close()
	if allowedCalls != 2 {
		t.Fatalf("expected allowed redirect to reach RoundTrip, calls=%d", allowedCalls)
	}
	blockedCalls := 0
	blockedClient := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		blockedCalls++
		resp := &http.Response{StatusCode: http.StatusFound, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(""))}
		resp.Header.Set("Location", "https://evil.example/redirected")
		return resp, nil
	}), CheckRedirect: newToolchainHTTPClient(time.Second).CheckRedirect}
	resp, err = blockedClient.Get("https://nodejs.org/start")
	if err == nil || !errors.Is(err, ErrToolchainEgress) {
		t.Fatalf("expected disallowed redirect rejection, got %v", err)
	}
	if resp != nil {
		_ = resp.Body.Close()
	}
	if blockedCalls != 1 {
		t.Fatalf("disallowed redirect reached RoundTrip; calls=%d", blockedCalls)
	}
}

func TestNpmInstallEnvironmentUsesOnlyTrustedSettings(t *testing.T) {
	ca := filepath.Join(t.TempDir(), "trusted-ca.pem")
	if err := os.WriteFile(ca, []byte("test"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HTTPS_PROXY", "http://proxy.internal:8080")
	t.Setenv("NO_PROXY", "localhost")
	t.Setenv("NODE_EXTRA_CA_CERTS", ca)
	t.Setenv("SSL_CERT_FILE", "relative/untrusted.pem")
	t.Setenv("NPM_CONFIG_CAFILE", "")
	t.Setenv("NODE_OPTIONS", "--require=/tmp/evil.js")
	ci := strings.Join(buildNpmInstallEnv("/runtime/bin", "/home", "/cache", true), "\n")
	if !strings.Contains(ci, "HTTPS_PROXY=http://proxy.internal:8080") || !strings.Contains(ci, "NODE_EXTRA_CA_CERTS="+ca) || !strings.Contains(ci, "NO_PROXY=localhost") || !strings.Contains(ci, "NPM_CONFIG_STRICT_SSL=true") {
		t.Fatalf("trusted values missing from npm ci env: %s", ci)
	}
	if strings.Contains(ci, "NODE_OPTIONS") || strings.Contains(ci, "relative/untrusted") || strings.Contains(ci, "HTTP_PROXY=") {
		t.Fatalf("untrusted or unrelated values leaked: %s", ci)
	}
	rebuild := strings.Join(buildNpmInstallEnv("/runtime/bin", "/home", "/cache", false), "\n")
	if strings.Contains(rebuild, "PROXY") || strings.Contains(rebuild, "proxy.internal") || strings.Contains(rebuild, "NO_PROXY") {
		t.Fatalf("proxy settings leaked to rebuild/lifecycle environment: %s", rebuild)
	}
	if !strings.Contains(rebuild, "NODE_EXTRA_CA_CERTS="+ca) {
		t.Fatalf("trusted CA missing from rebuild env: %s", rebuild)
	}
	if !strings.Contains(rebuild, "NPM_CONFIG_STRICT_SSL=true") {
		t.Fatal("strict TLS must also be forced for npm rebuild")
	}
	paths := trustedNpmCAReadPaths()
	if len(paths) != 1 || paths[0] != ca {
		t.Fatalf("expected only validated external CA path, got %v", paths)
	}
}

func TestPrivateOriginRejectedBeforeAnyDial(t *testing.T) {
	t.Setenv("HTTPS_PROXY", "http://192.168.1.20:8080")
	t.Setenv("NO_PROXY", "")
	lookups := 0
	dials := 0
	transport := pinnedToolchainTransport{
		timeout: time.Second,
		lookupIP: func(_ context.Context, host string) ([]net.IP, error) {
			lookups++
			return []net.IP{net.ParseIP("10.0.0.7")}, nil
		},
		dialContext: func(context.Context, string, string) (net.Conn, error) {
			dials++
			return nil, errors.New("unexpected dial")
		},
	}
	req, _ := http.NewRequest(http.MethodGet, "https://nodejs.org/private", nil)
	if _, err := transport.RoundTrip(req); !errors.Is(err, ErrToolchainEgress) {
		t.Fatalf("expected private origin rejection, got %v", err)
	}
	if lookups != 1 || dials != 0 {
		t.Fatalf("private origin should fail before proxy/origin dialing: lookups=%d dials=%d", lookups, dials)
	}
}

func TestVerifyNodeTarballChecksum(t *testing.T) {
	tmpDir := t.TempDir()
	archive := filepath.Join(tmpDir, "node.tar.xz")
	payload := []byte("fake-tarball-content")
	if err := os.WriteFile(archive, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(payload)
	sumHex := hex.EncodeToString(sum[:])
	ctx := context.Background()

	// Unreviewed versions/assets fail closed against the embedded trust pins.
	if err := verifyNodeTarballChecksum(ctx, nil, "26.14.0", "node-v26.14.0-linux-x64.tar.xz", archive); !errors.Is(err, ErrTrustPinMissing) {
		t.Fatalf("expected ErrTrustPinMissing for unreviewed version, got %v", err)
	}
	if err := verifyNodeTarballChecksum(ctx, nil, nodeJSVersion, "unreviewed.tar.xz", archive); !errors.Is(err, ErrTrustPinMissing) {
		t.Fatalf("expected ErrTrustPinMissing for unreviewed asset, got %v", err)
	}

	// A test-only embedded pin verifies the digest path without downloading the real archive.
	filename := fmt.Sprintf("node-v%s-linux-x64.tar.xz", nodeJSVersion)
	original := nodeArchivePins["linux/amd64/tar.xz"]
	t.Cleanup(func() { nodeArchivePins["linux/amd64/tar.xz"] = original })
	pin := original
	pin.Name = filename
	pin.SHA256 = sumHex
	nodeArchivePins["linux/amd64/tar.xz"] = pin
	if err := verifyNodeTarballChecksum(ctx, nil, nodeJSVersion, filename, archive); err != nil {
		t.Fatalf("expected valid pinned checksum verification, got %v", err)
	}

	if err := os.WriteFile(archive, []byte("tampered"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := verifyNodeTarballChecksum(ctx, nil, nodeJSVersion, filename, archive); !errors.Is(err, ErrToolchainChecksum) {
		t.Fatalf("expected ErrToolchainChecksum on tampered archive, got %v", err)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
