package httpapi_test

import (
	"bytes"
	"io"
	"net/http"
	"strings"
	"testing"

	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/nexus"
)

func styleImageEnv(t *testing.T) (*env, *fakeNexus) {
	t.Helper()
	f := newFakeNexus(t)
	client := nexus.New(nexus.Config{PublicURL: f.srv.URL, ClientID: "workspace", ClientSecret: nexusSecret, RedirectURI: issuer + "/api/v1/ai/callback"})
	return newEnv(t, httpapi.Options{Nexus: client, NexusSecret: nexusSecret}), f
}

func fetchImage(e *env, id string) *http.Response {
	return e.apiCall("GET", "/api/v1/ai/design-systems/"+id+"/image", "", nil)
}

func hits(f *fakeNexus) (int, string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.assetHits, f.assetAuth
}

func TestStyleImageIsFetchedFromTheAssistantAndPassedOn(t *testing.T) {
	e, f := styleImageEnv(t)
	e.signedIn()
	r := fetchImage(e, "enterprise-dense")
	body, _ := io.ReadAll(r.Body)
	if r.StatusCode != 200 || r.Header.Get("Content-Type") != "image/png" || !bytes.HasPrefix(body, []byte("\x89PNG")) {
		t.Fatalf("a style image: %d %q %q", r.StatusCode, r.Header.Get("Content-Type"), body[:min(len(body), 8)])
	}
	if got := r.Header.Get("X-Content-Type-Options"); got != "nosniff" {
		t.Errorf("nosniff must be set, got %q", got)
	}
	if !strings.Contains(r.Header.Get("Cache-Control"), "private") {
		t.Errorf("the image is for this person only: %q", r.Header.Get("Cache-Control"))
	}
	// It is a public file: no credential goes to the assistant service for it.
	if n, auth := hits(f); n != 1 || auth != "" {
		t.Fatalf("one plain request without credentials, got %d with %q", n, auth)
	}
}

func TestStyleImageNeedsASession(t *testing.T) {
	e, f := styleImageEnv(t)
	if r := fetchImage(e, "enterprise-dense"); r.StatusCode != 401 {
		t.Fatalf("without a session: %d, want 401", r.StatusCode)
	}
	if n, _ := hits(f); n != 0 {
		t.Fatalf("nothing is fetched for someone who is not signed in: %d", n)
	}
}

func TestStyleImageWithoutAnAssistantIsUnavailable(t *testing.T) {
	e := newEnv(t, httpapi.Options{})
	e.signedIn()
	if r := fetchImage(e, "enterprise-dense"); r.StatusCode != 503 {
		t.Fatalf("no assistant configured: %d, want 503", r.StatusCode)
	}
}

func TestOnlyAPlainStyleIDIsFetched(t *testing.T) {
	e, f := styleImageEnv(t)
	e.signedIn()
	long := strings.Repeat("a", 61)
	for _, id := range []string{"Enterprise-Dense", "a_b", "-lead", "trail-", "a--b", "..%2Fsecret", "%2e%2e", "a.b", "a%20b", long} {
		if r := fetchImage(e, id); r.StatusCode != 404 {
			t.Errorf("id %q: %d, want 404", id, r.StatusCode)
		}
	}
	if n, _ := hits(f); n != 0 {
		t.Fatalf("a bad id never reaches the assistant service: %d requests", n)
	}
}

func TestAMissingStyleImageIsNotFound(t *testing.T) {
	e, _ := styleImageEnv(t)
	e.signedIn()
	r := fetchImage(e, "no-such-style")
	body := readBody(r)
	if r.StatusCode != 404 || !strings.Contains(body, "image_not_found") {
		t.Fatalf("a missing image: %d %s", r.StatusCode, body)
	}
}

func TestAnImageThatIsNotUsableIsRefused(t *testing.T) {
	e, _ := styleImageEnv(t)
	e.signedIn()
	for _, id := range []string{"html", "notpng", "huge"} {
		r := fetchImage(e, id)
		body := readBody(r)
		if r.StatusCode != 502 || !strings.Contains(body, "assistant_unavailable") {
			t.Errorf("%s: %d %.80s, want a 502 problem", id, r.StatusCode, body)
		}
		if ct := r.Header.Get("Content-Type"); strings.HasPrefix(ct, "image/") || strings.HasPrefix(ct, "text/html") {
			t.Errorf("%s: a refused image must not be served as %q", id, ct)
		}
	}
}
