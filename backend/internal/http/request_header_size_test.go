package httpapi_test

import (
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestSPAAcceptsSharedHostCookiesAndRejectsOversizedHeaders(t *testing.T) {
	e := newSPAEnv(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	served := make(chan struct{})
	go func() {
		defer close(served)
		_ = e.app.Listener(ln)
	}()
	t.Cleanup(func() {
		_ = e.app.Shutdown()
		<-served
	})

	url := "http://" + ln.Addr().String() + "/"
	client := &http.Client{Timeout: 5 * time.Second}
	// Shared host cookies from Workspace, Nexus, and Scores can exceed fasthttp's old 4 KiB
	// header buffer while remaining well under the configured 64 KiB bound.
	sharedCookies := "nexus_sid=" + strings.Repeat("n", 43) +
		"; scores_session=" + strings.Repeat("s", 5000) +
		"; mawam_sso_session=" + strings.Repeat("m", 5000) +
		"; mawam_session=" + strings.Repeat("w", 64)

	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Cookie", sharedCookies)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("GET with shared-host cookies failed: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || string(body) != indexHTML {
		t.Fatalf("GET / with shared-host cookies = %d len=%d, want 200 index", resp.StatusCode, len(body))
	}

	oversized, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	oversized.Header.Set("Cookie", "oversized="+strings.Repeat("x", 70<<10))
	resp, err = client.Do(oversized)
	if err != nil {
		t.Fatalf("GET with oversized header failed: %v", err)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusRequestHeaderFieldsTooLarge {
		t.Fatalf("oversized header status = %d, want 431", resp.StatusCode)
	}
}
