package sandboxd

import (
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

func TestVerifyNodeTarballChecksum(t *testing.T) {
	tmpDir := t.TempDir()
	archive := filepath.Join(tmpDir, "node-v26.14.0-linux-x64.tar.xz")
	payload := []byte("fake-tarball-content")
	if err := os.WriteFile(archive, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(payload)
	sumHex := hex.EncodeToString(sum[:])

	mockClient := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			if req.URL.String() != "https://nodejs.org/dist/v26.14.0/SHASUMS256.txt" {
				return nil, fmt.Errorf("unexpected url %s", req.URL)
			}
			body := fmt.Sprintf("%s  node-v26.14.0-linux-x64.tar.xz\n", sumHex)
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(strings.NewReader(body)),
				Header:     make(http.Header),
			}, nil
		}),
	}

	if err := verifyNodeTarballChecksum(context.Background(), mockClient, "26.14.0", "node-v26.14.0-linux-x64.tar.xz", archive); err != nil {
		t.Fatalf("expected valid checksum verification, got %v", err)
	}

	if err := os.WriteFile(archive, []byte("tampered"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := verifyNodeTarballChecksum(context.Background(), mockClient, "26.14.0", "node-v26.14.0-linux-x64.tar.xz", archive)
	if !errors.Is(err, ErrToolchainChecksum) {
		t.Fatalf("expected ErrToolchainChecksum on tampered archive, got %v", err)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
