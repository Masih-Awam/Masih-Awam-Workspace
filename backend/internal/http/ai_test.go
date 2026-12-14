package httpapi_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/config"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/nexus"
)

const nexusSecret = "workspace-client-secret-0123456789abcdef"

// fakeNexus answers like Masih Awam Nexus: OIDC token endpoint with rotating refresh tokens, JWKS, userinfo,
// revocation, and the chat API behind Bearer tokens.
type fakeNexus struct {
	srv *httptest.Server
	key *rsa.PrivateKey

	mu               sync.Mutex
	nonce            string
	access           string
	refresh          string
	n                int
	revoked          []string
	lastChat         map[string]any
	lastVerification map[string]any
	// lastChatHeader is the header set of the most recent chat request, to assert trace propagation.
	lastChatHeader http.Header
	refusing       bool
	// truncate makes the chat stream end after a partial reply, without a terminal event.
	truncate bool
	// documentText, when set, is delivered as a research.md `document` event before the reply, as Nexus does.
	documentText string
	// assetHits counts the requests for the style images, and assetAuth is the last Authorization header sent with one.
	assetHits int
	assetAuth string
}

func newFakeNexus(t *testing.T) *fakeNexus {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeNexus{key: key}
	mux := http.NewServeMux()
	mux.HandleFunc("/oidc/jwks", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &key.PublicKey, KeyID: "k1", Algorithm: "RS256", Use: "sig"}}})
	})
	mux.HandleFunc("/oidc/token", f.token)
	mux.HandleFunc("/oidc/token/revocation", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		f.mu.Lock()
		f.revoked = append(f.revoked, r.Form.Get("token"))
		f.mu.Unlock()
	})
	mux.HandleFunc("/api/v1/me", func(w http.ResponseWriter, r *http.Request) {
		if !f.authorized(r) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"sub": "nexus-sub", "id": "nexus-sub", "email": "dev@masihawam.com"})
	})
	mux.HandleFunc("/api/v1/chat/conversations", func(w http.ResponseWriter, r *http.Request) {
		if !f.authorized(r) || r.URL.Query().Get("app") != "workspace" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `[{"id":"11111111-1111-4111-8111-111111111111","app":"workspace","title":"Hi"}]`)
	})
	// The public sample images of the Design System styles, and a few that are not usable.
	mux.HandleFunc("/assets/design-systems/", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.assetHits++
		f.assetAuth = r.Header.Get("Authorization")
		f.mu.Unlock()
		png := []byte("\x89PNG\r\n\x1a\n")
		switch strings.TrimPrefix(r.URL.Path, "/assets/design-systems/") {
		case "enterprise-dense.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(append(png, make([]byte, 64)...))
		case "html.png":
			w.Header().Set("Content-Type", "text/html")
			_, _ = io.WriteString(w, "<html></html>")
		case "notpng.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = io.WriteString(w, "GIF89a not a png")
		case "huge.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(append(png, make([]byte, 600<<10)...))
		default:
			http.NotFound(w, r)
		}
	})
	mux.HandleFunc("/api/v2/chat/messages", func(w http.ResponseWriter, r *http.Request) {
		if !f.authorized(r) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		f.mu.Lock()
		f.lastChat = body
		f.lastChatHeader = r.Header.Clone()
		f.mu.Unlock()
		w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
		events := []string{`{"type":"start"}`, `{"type":"delta","text":"Hel"}`, `{"type":"delta","text":"lo"}`, `{"type":"done"}`}
		f.mu.Lock()
		truncate := f.truncate
		documentText := f.documentText
		f.mu.Unlock()
		if truncate {
			events = events[:2]
		}
		if documentText != "" {
			encoded, _ := json.Marshal(map[string]string{"type": "document", "name": "research.md", "mimeType": "text/markdown", "content": documentText})
			events = append(events[:1], append([]string{string(encoded)}, events[1:]...)...)
		}
		for _, e := range events {
			_, _ = io.WriteString(w, "data: "+e+"\n\n")
			w.(http.Flusher).Flush()
		}
	})
	mux.HandleFunc("/api/v1/chat/conversations/11111111-1111-4111-8111-111111111111/spec", func(w http.ResponseWriter, r *http.Request) {
		if !f.authorized(r) || (r.Method != http.MethodGet && r.Method != http.MethodPut) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPut {
			raw, _ := io.ReadAll(r.Body)
			if !strings.Contains(string(raw), `"requirements"`) {
				w.WriteHeader(http.StatusUnprocessableEntity)
				return
			}
			_, _ = io.WriteString(w, `{"phase":"requirements","requirements":"R-edited","design":"","tasks":""}`)
			return
		}
		_, _ = io.WriteString(w, `{"phase":"requirements","requirements":"R","design":"","tasks":""}`)
	})
	mux.HandleFunc("/api/v1/chat/conversations/11111111-1111-4111-8111-111111111111/spec/approve", func(w http.ResponseWriter, r *http.Request) {
		if !f.authorized(r) || r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/json" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"phase":"design","requirements":"R","design":"","tasks":""}`)
	})
	mux.HandleFunc("/api/v1/chat/conversations/11111111-1111-4111-8111-111111111111/verification", func(w http.ResponseWriter, r *http.Request) {
		if !f.authorized(r) || r.Method != http.MethodPost {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		f.mu.Lock()
		f.lastVerification = body
		f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"terminalState":"verified_complete","blockers":[],"harness":{"terminalState":"verified_complete","blockers":[]}}`)
	})
	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeNexus) authorized(r *http.Request) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.access != "" && r.Header.Get("Authorization") == "Bearer "+f.access
}

func (f *fakeNexus) issue(w http.ResponseWriter, idToken string) {
	f.n++
	f.access = "access-" + string(rune('0'+f.n))
	f.refresh = "refresh-" + string(rune('0'+f.n))
	out := map[string]any{"access_token": f.access, "refresh_token": f.refresh, "expires_in": 600}
	if idToken != "" {
		out["id_token"] = idToken
	}
	_ = json.NewEncoder(w).Encode(out)
}

func (f *fakeNexus) token(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	_ = r.ParseForm()
	if id, pw, ok := r.BasicAuth(); ok {
		if id != "workspace" || pw != url.QueryEscape(nexusSecret) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
	} else if r.Form.Get("client_id") != "workspace" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	switch r.Form.Get("grant_type") {
	case "authorization_code":
		if r.Form.Get("code") != "good-code" || r.Form.Get("code_verifier") == "" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		signer, _ := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: jose.JSONWebKey{Key: f.key, KeyID: "k1"}}, nil)
		idToken, _ := jwt.Signed(signer).Claims(map[string]any{
			"iss": f.srv.URL + "/oidc", "aud": "workspace", "sub": "nexus-sub", "nonce": f.nonce,
			"exp": time.Now().Add(time.Minute).Unix(), "iat": time.Now().Unix(),
		}).Serialize()
		f.issue(w, idToken)
	case "refresh_token":
		if f.refusing || r.Form.Get("refresh_token") != f.refresh {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"error":"invalid_grant"}`)
			return
		}
		f.issue(w, "")
	default:
		w.WriteHeader(http.StatusBadRequest)
	}
}

func newAIEnvWithLinks(t *testing.T) (*env, *fakeNexus) {
	t.Helper()
	f := newFakeNexus(t)
	client := nexus.New(nexus.Config{
		PublicURL: f.srv.URL, ClientID: "workspace", ClientSecret: nexusSecret, RedirectURI: issuer + "/api/v1/ai/callback",
	})
	return newEnv(t, httpapi.Options{Nexus: client, NexusSecret: nexusSecret}), f
}

// connect runs the link flow up to the callback, returning the callback response.
func connect(t *testing.T, e *env, f *fakeNexus, returnTo string) *http.Response {
	t.Helper()
	r := e.do("GET", "/api/v1/ai/connect?return_to="+url.QueryEscape(returnTo), nil, nil)
	if r.StatusCode != http.StatusSeeOther {
		t.Fatalf("connect: %d %s", r.StatusCode, readBody(r))
	}
	auth := location(t, r)
	if !strings.HasPrefix(auth.String(), f.srv.URL+"/oidc/auth?") || auth.Query().Get("prompt") != "consent" ||
		!strings.Contains(auth.Query().Get("scope"), "offline_access") || auth.Query().Get("code_challenge_method") != "S256" {
		t.Fatalf("authorize URL: %s", auth)
	}
	f.mu.Lock()
	f.nonce = auth.Query().Get("nonce")
	f.mu.Unlock()
	return e.do("GET", "/api/v1/ai/callback?code=good-code&state="+url.QueryEscape(auth.Query().Get("state")), nil, nil)
}

func status(t *testing.T, e *env) map[string]any {
	t.Helper()
	r := e.apiCall("GET", "/api/v1/ai/status", "", nil)
	var out map[string]any
	_ = json.Unmarshal([]byte(readBody(r)), &out)
	return out
}

func TestAssistantIsOffWithoutNexus(t *testing.T) {
	e := newEnv(t, httpapi.Options{})
	if r := e.apiCall("GET", "/api/v1/ai/status", "", nil); r.StatusCode != 401 {
		t.Fatalf("status without session: %d", r.StatusCode)
	}
	e.signedIn()
	if got := status(t, e); got["configured"] != false {
		t.Fatalf("status: %v", got)
	}
	if r := e.do("GET", "/api/v1/ai/connect", nil, nil); r.StatusCode != 503 {
		t.Fatalf("connect without nexus: %d", r.StatusCode)
	}
}

func TestLinkChatRefreshAndDisconnect(t *testing.T) {
	e, f := newAIEnvWithLinks(t)
	e.signedIn()
	if got := status(t, e); got["configured"] != true || got["connected"] != false {
		t.Fatalf("status before: %v", got)
	}

	r := connect(t, e, f, "/projects/p1")
	if r.StatusCode != http.StatusSeeOther || location(t, r).String() != "/projects/p1" {
		t.Fatalf("callback: %d %v", r.StatusCode, r.Header.Get("Location"))
	}
	if got := status(t, e); got["connected"] != true || got["email"] != "dev@masihawam.com" {
		t.Fatalf("status after: %v", got)
	}
	links := e.repo
	link, err := links.NexusLinkByUser(context.Background(), e.userID())
	if err != nil || strings.Contains(link.AccessSealed, "access-") || strings.Contains(link.RefreshSealed, "refresh-") {
		t.Fatalf("tokens must be sealed at rest: %+v %v", link, err)
	}

	list := e.apiCall("GET", "/api/v1/ai/conversations", "", nil)
	if body := readBody(list); list.StatusCode != 200 || !strings.Contains(body, `"title":"Hi"`) {
		t.Fatalf("conversations: %d %s", list.StatusCode, body)
	}

	msg := e.apiCall("POST", "/api/v1/ai/messages", `{"content":"Explain an index"}`, map[string]string{"Origin": issuer})
	body := readBody(msg)
	if msg.StatusCode != 200 || !strings.HasPrefix(msg.Header.Get("Content-Type"), "text/event-stream") ||
		!strings.Contains(body, `"text":"Hel"`) || !strings.Contains(body, `"type":"done"`) {
		t.Fatalf("message stream: %d %q", msg.StatusCode, body)
	}
	if f.lastChat["app"] != "workspace" || f.lastChat["content"] != "Explain an index" {
		t.Fatalf("nexus got %v", f.lastChat)
	}

	// An expired access token is refreshed (and the rotated refresh token stored) before the call.
	link.AccessExpiresAt = time.Now().Add(-time.Minute)
	if err := links.SaveNexusLink(context.Background(), link); err != nil {
		t.Fatal(err)
	}
	if r := e.apiCall("GET", "/api/v1/ai/conversations", "", nil); r.StatusCode != 200 {
		t.Fatalf("after expiry: %d %s", r.StatusCode, readBody(r))
	}
	if f.n != 2 {
		t.Fatalf("expected one refresh, token issues = %d", f.n)
	}

	if r := e.apiCall("POST", "/api/v1/ai/disconnect", "{}", map[string]string{"Origin": issuer}); r.StatusCode != 204 {
		t.Fatalf("disconnect: %d", r.StatusCode)
	}
	if len(f.revoked) != 1 || f.revoked[0] != "refresh-2" {
		t.Fatalf("revoked %v", f.revoked)
	}
	if got := status(t, e); got["connected"] != false {
		t.Fatalf("status after disconnect: %v", got)
	}
	if r := e.apiCall("GET", "/api/v1/ai/conversations", "", nil); r.StatusCode != 409 {
		t.Fatalf("chat after disconnect: %d", r.StatusCode)
	}
}

func TestARevokedLinkAsksToConnectAgain(t *testing.T) {
	e, f := newAIEnvWithLinks(t)
	e.signedIn()
	connect(t, e, f, "/projects")
	link, _ := e.repo.NexusLinkByUser(context.Background(), e.userID())
	link.AccessExpiresAt = time.Now().Add(-time.Minute)
	_ = e.repo.SaveNexusLink(context.Background(), link)
	f.mu.Lock()
	f.refusing = true
	f.mu.Unlock()

	r := e.apiCall("GET", "/api/v1/ai/conversations", "", nil)
	if body := readBody(r); r.StatusCode != 409 || !strings.Contains(body, "assistant_not_connected") {
		t.Fatalf("revoked link: %d %s", r.StatusCode, body)
	}
	if got := status(t, e); got["connected"] != false {
		t.Fatalf("a refused link must be forgotten: %v", got)
	}
}

func TestLinkFlowRefusesForgeriesAndOffSiteReturns(t *testing.T) {
	e, f := newAIEnvWithLinks(t)
	e.signedIn()

	e.do("GET", "/api/v1/ai/connect?return_to="+url.QueryEscape("//evil.example/x"), nil, nil)
	if bad := e.do("GET", "/api/v1/ai/callback?code=good-code&state=forged", nil, nil); bad.StatusCode != 400 {
		t.Fatalf("forged state: %d", bad.StatusCode)
	}
	// The failed attempt consumed the pending link; start again and finish it.
	r := e.do("GET", "/api/v1/ai/connect?return_to="+url.QueryEscape("//evil.example/x"), nil, nil)
	auth := location(t, r)
	state := auth.Query().Get("state")
	f.mu.Lock()
	f.nonce = auth.Query().Get("nonce")
	f.mu.Unlock()
	done := e.do("GET", "/api/v1/ai/callback?code=good-code&state="+url.QueryEscape(state), nil, nil)
	if done.StatusCode != http.StatusSeeOther || location(t, done).String() != "/projects" {
		t.Fatalf("off-site return_to must land on /projects: %d %s", done.StatusCode, done.Header.Get("Location"))
	}

	for _, hdr := range []map[string]string{{"Origin": "https://evil.example"}, {"Sec-Fetch-Site": "cross-site"}} {
		if r := e.apiCall("POST", "/api/v1/ai/messages", `{"content":"hi"}`, hdr); r.StatusCode != 403 {
			t.Fatalf("cross-site message %v: %d", hdr, r.StatusCode)
		}
	}
	if r := e.apiCall("POST", "/api/v1/ai/messages", `{"content":"   "}`, map[string]string{"Origin": issuer}); r.StatusCode != 422 {
		t.Fatalf("empty message: %d", r.StatusCode)
	}
	if r := e.apiCall("GET", "/api/v1/ai/conversations/not-an-id", "", nil); r.StatusCode != 404 {
		t.Fatalf("bad id: %d", r.StatusCode)
	}
}

func TestNexusSettingsAreValidated(t *testing.T) {
	t.Setenv("NEXUS_URL", "http://localhost:8790")
	t.Setenv("NEXUS_CLIENT_SECRET", "short")
	if _, err := config.Load(); err == nil {
		t.Fatal("a short NEXUS_CLIENT_SECRET was accepted")
	}
	t.Setenv("NEXUS_CLIENT_SECRET", nexusSecret)
	t.Setenv("NEXUS_INTERNAL_URL", "ftp://nexus")
	if _, err := config.Load(); err == nil {
		t.Fatal("a non-http NEXUS_INTERNAL_URL was accepted")
	}
	t.Setenv("NEXUS_INTERNAL_URL", "http://nexus:8790")
	c, err := config.Load()
	if err != nil || c.NexusClientID != "workspace" || c.NexusInternalURL != "http://nexus:8790" {
		t.Fatalf("config: %+v %v", c, err)
	}
}

func (e *env) userID() string {
	e.t.Helper()
	u, err := e.repo.UserByEmail(context.Background(), configEmail)
	if err != nil {
		e.t.Fatal(err)
	}
	return u.ID
}

func seedProject(t *testing.T, e *env, id, kind, data string) {
	t.Helper()
	if err := e.repo.CreateProject(context.Background(), &domain.Project{ID: id, Name: "Cafe " + id, Kind: kind, StackID: "html", Data: data}); err != nil {
		t.Fatal(err)
	}
}

func TestFrontendMessageCarriesTheProjectScreens(t *testing.T) {
	e, f := newAIEnvWithLinks(t)
	e.signedIn()
	connect(t, e, f, "/projects")
	seedProject(t, e, "cafe1", "frontend", `{"elements":[{"kind":"screen","name":"Home","route":"/","html":"<h1>Cafe</h1>"},{"kind":"entity","name":"Ignored"},{"kind":"screen","name":"Menu","route":"/menu","html":"<ul></ul>"}]}`)
	seedProject(t, e, "db1", "database", `{"elements":[]}`)
	origin := map[string]string{"Origin": issuer}

	r := e.apiCall("POST", "/api/v1/ai/messages", `{"content":"Review my hero","mode":"chat","project_id":"cafe1"}`, origin)
	if body := readBody(r); r.StatusCode != 200 {
		t.Fatalf("frontend message: %d %s", r.StatusCode, body)
	}
	f.mu.Lock()
	sent := f.lastChat
	f.mu.Unlock()
	if sent["mode"] != "chat" {
		t.Fatalf("mode not forwarded: %v", sent)
	}
	project, _ := sent["project"].(map[string]any)
	snapshot, _ := sent["snapshot"].(map[string]any)
	screens, _ := snapshot["screens"].([]any)
	if project["id"] != "cafe1" || snapshot["name"] != "Cafe cafe1" || len(screens) != 2 {
		t.Fatalf("project/snapshot: %v %v", project, snapshot)
	}
	if first, _ := screens[0].(map[string]any); first["html"] != "<h1>Cafe</h1>" || first["route"] != "/" {
		t.Fatalf("first screen: %v", screens[0])
	}

	// A follow-up in the same conversation sends fresh screens without repeating mode.
	r = e.apiCall("POST", "/api/v1/ai/messages", `{"content":"And spacing?","conversation_id":"11111111-1111-4111-8111-111111111111","project_id":"cafe1"}`, origin)
	readBody(r)
	f.mu.Lock()
	sent = f.lastChat
	f.mu.Unlock()
	if _, has := sent["mode"]; has || sent["snapshot"] == nil {
		t.Fatalf("follow-up should carry only the snapshot: %v", sent)
	}

	for body, want := range map[string]int{
		`{"content":"hi","mode":"uiux","project_id":"db1"}`:      422,
		`{"content":"hi","mode":"chat","project_id":"missing1"}`: 404,
		`{"content":"hi","mode":"other","project_id":"cafe1"}`:   422,
	} {
		if r := e.apiCall("POST", "/api/v1/ai/messages", body, origin); r.StatusCode != want {
			t.Errorf("%s: %d, want %d", body, r.StatusCode, want)
		}
	}
}

func TestOnlyKnownOpaqueActionsReachNexus(t *testing.T) {
	e, f := newAIEnvWithLinks(t)
	e.signedIn()
	connect(t, e, f, "/projects")
	seedProject(t, e, "cafe1", "frontend", `{"elements":[]}`)
	origin := map[string]string{"Origin": issuer}

	r := e.apiCall("POST", "/api/v1/ai/messages", `{"action":"continue_without_molab","mode":"chat","project_id":"cafe1","conversation_id":"11111111-1111-4111-8111-111111111111"}`, origin)
	if body := readBody(r); r.StatusCode != 200 {
		t.Fatalf("continue without images: %d %s", r.StatusCode, body)
	}
	f.mu.Lock()
	sent := f.lastChat
	f.mu.Unlock()
	if sent["action"] != "continue_without_molab" {
		t.Fatalf("nexus should get the action: %v", sent)
	}
	if r := e.apiCall("POST", "/api/v1/ai/messages", `{"action":"drop_tables","mode":"chat","project_id":"cafe1"}`, origin); r.StatusCode != 422 {
		t.Fatalf("unknown action: %d", r.StatusCode)
	}
}

func TestSnapshotHTMLIsCapped(t *testing.T) {
	e, f := newAIEnvWithLinks(t)
	e.signedIn()
	connect(t, e, f, "/projects")
	big := strings.Repeat("é", 40_000) // 80 KB of two-byte characters
	data, _ := json.Marshal(map[string]any{"elements": []map[string]string{
		{"kind": "screen", "name": "A", "route": "/", "html": big},
		{"kind": "screen", "name": "B", "route": "/b", "html": "<p>b</p>"},
	}})
	seedProject(t, e, "big1", "frontend", string(data))
	r := e.apiCall("POST", "/api/v1/ai/messages", `{"content":"hi","mode":"chat","project_id":"big1"}`, map[string]string{"Origin": issuer})
	readBody(r)
	f.mu.Lock()
	screens := f.lastChat["snapshot"].(map[string]any)["screens"].([]any)
	f.mu.Unlock()
	a := screens[0].(map[string]any)["html"].(string)
	b := screens[1].(map[string]any)["html"].(string)
	// The short screen is sent whole; the long one gets the rest of the budget.
	if len(a)+len(b) > 60_000 || !utf8.ValidString(a) || b != "<p>b</p>" || len(a) < 59_000 {
		t.Fatalf("cap: first %d bytes (valid %v), second %q", len(a), utf8.ValidString(a), b)
	}
}

func TestPlannerWorksOnAnyProjectAndOutlinesProjectsWithoutScreens(t *testing.T) {
	e, f := newAIEnvWithLinks(t)
	e.signedIn()
	connect(t, e, f, "/projects")
	seedProject(t, e, "db1", "database", `{ "elements": [ {"kind":"table","name":"orders"} ] }`)
	seedProject(t, e, "cafe1", "frontend", `{"elements":[{"kind":"screen","name":"Home","route":"/","html":"<h1>Cafe</h1>"}]}`)
	origin := map[string]string{"Origin": issuer}

	r := e.apiCall("POST", "/api/v1/ai/messages", `{"content":"Plan it","mode":"planner","project_id":"db1"}`, origin)
	if body := readBody(r); r.StatusCode != 200 {
		t.Fatalf("planner message: %d %s", r.StatusCode, body)
	}
	f.mu.Lock()
	sent := f.lastChat
	f.mu.Unlock()
	snapshot, _ := sent["snapshot"].(map[string]any)
	if sent["mode"] != "planner" || snapshot["kind"] != "database" || snapshot["stack"] != "html" ||
		snapshot["summary"] != `{"elements":[{"kind":"table","name":"orders"}]}` {
		t.Fatalf("planner snapshot: %v", sent)
	}

	r = e.apiCall("POST", "/api/v1/ai/messages", `{"content":"Plan it","mode":"planner","project_id":"cafe1"}`, origin)
	readBody(r)
	f.mu.Lock()
	snapshot, _ = f.lastChat["snapshot"].(map[string]any)
	f.mu.Unlock()
	if screens, _ := snapshot["screens"].([]any); len(screens) != 1 || snapshot["summary"] != nil {
		t.Fatalf("a project with screens sends them, not an outline: %v", snapshot)
	}

	// Widget-based Frontend projects have screens without HTML, so snapshotFor builds a compact outline skipping uiComponent/designTokens bloat.
	seedProject(t, e, "fe1", "frontend", `{"elements":[
		{"id":"ui1","kind":"uiComponent","name":"HugeNoise","html":"`+strings.Repeat("x", 30000)+`"},
		{"id":"st1","kind":"structure","name":"DlgState","attributes":[{"name":"open","dataType":"boolean"}]},
		{"id":"b1","kind":"block","name":"ConfirmDialog","inputs":[{"name":"dlg","dataType":"structure","refStructureId":"st1"}],"events":[{"name":"Confirm"}],"widgets":[{"id":"d1","type":"dialog","name":"ConfirmDialog","props":{"onClose":"ConfirmNo"}}]},
		{"id":"a1","kind":"clientAction","name":"CloseDlg"},
		{"id":"s1","kind":"screen","name":"Opname","route":"/opname","widgets":[{"id":"w1","type":"container","children":[{"id":"btn1","type":"button","props":{"label":"Simpan"}}]}]}
	]}`)
	r = e.apiCall("POST", "/api/v1/ai/messages", `{"content":"Fix","mode":"chat","project_id":"fe1"}`, origin)
	if body := readBody(r); r.StatusCode != 200 {
		t.Fatalf("frontend snapshot message: %d %s", r.StatusCode, body)
	}
	f.mu.Lock()
	feSnap, _ := f.lastChat["snapshot"].(map[string]any)
	f.mu.Unlock()
	sum, _ := feSnap["summary"].(string)
	if !strings.Contains(sum, "ConfirmDialog") || !strings.Contains(sum, "DlgState") || !strings.Contains(sum, `"name":"Confirm"`) || !strings.Contains(sum, "CloseDlg") || !strings.Contains(sum, "Simpan") || strings.Contains(sum, "HugeNoise") {
		t.Fatalf("frontend compact summary should resolve types/events and drop uiComponent noise: %s", sum)
	}

	// Greenfield planner: starts without an existing project.
	r = e.apiCall("POST", "/api/v1/ai/messages", `{"content":"Plan a new HR app","mode":"planner"}`, origin)
	if body := readBody(r); r.StatusCode != 200 {
		t.Fatalf("greenfield planner: %d %s", r.StatusCode, body)
	}
	f.mu.Lock()
	sent = f.lastChat
	f.mu.Unlock()
	if sent["mode"] != "planner" || sent["project"] != nil || sent["snapshot"] != nil {
		t.Fatalf("greenfield planner payload: %v", sent)
	}

	// Plain chat with a project attached sends snapshot without mode.
	r = e.apiCall("POST", "/api/v1/ai/messages", `{"content":"Review UI","project_id":"cafe1"}`, origin)
	if body := readBody(r); r.StatusCode != 200 {
		t.Fatalf("plain chat with project: %d %s", r.StatusCode, body)
	}
	f.mu.Lock()
	sent = f.lastChat
	f.mu.Unlock()
	if sent["mode"] != nil || sent["snapshot"] == nil {
		t.Fatalf("plain chat with project payload: %v", sent)
	}

	// Switching an existing conversation into planner mode forwards mode="planner".
	r = e.apiCall("POST", "/api/v1/ai/messages", `{"content":"Now plan it","conversation_id":"11111111-1111-4111-8111-111111111111","mode":"planner","project_id":"cafe1"}`, origin)
	if body := readBody(r); r.StatusCode != 200 {
		t.Fatalf("follow-up planner toggle: %d %s", r.StatusCode, body)
	}
	f.mu.Lock()
	sent = f.lastChat
	f.mu.Unlock()
	if sent["mode"] != "planner" || sent["snapshot"] == nil {
		t.Fatalf("follow-up planner toggle payload: %v", sent)
	}

	// Switching an existing conversation into chat orchestrator mode forwards mode="chat".
	r = e.apiCall("POST", "/api/v1/ai/messages", `{"content":"Execute UI/UX","conversation_id":"11111111-1111-4111-8111-111111111111","mode":"chat","project_id":"cafe1"}`, origin)
	if body := readBody(r); r.StatusCode != 200 {
		t.Fatalf("follow-up chat toggle: %d %s", r.StatusCode, body)
	}
	f.mu.Lock()
	sent = f.lastChat
	f.mu.Unlock()
	if sent["mode"] != "chat" || sent["snapshot"] == nil {
		t.Fatalf("follow-up chat toggle payload: %v", sent)
	}

	// Read-only reference projects forward compact reference_project_ids and reference_snapshots (excluding active project_id).
	r = e.apiCall("POST", "/api/v1/ai/messages", `{"content":"Connect UI to DB","mode":"chat","project_id":"cafe1","reference_project_ids":["db1","cafe1"]}`, origin)
	if body := readBody(r); r.StatusCode != 200 {
		t.Fatalf("reference projects: %d %s", r.StatusCode, body)
	}
	f.mu.Lock()
	sent = f.lastChat
	f.mu.Unlock()
	refIDs, _ := sent["reference_project_ids"].([]any)
	refSnaps, _ := sent["reference_snapshots"].([]any)
	if len(refIDs) != 1 || refIDs[0] != "db1" || len(refSnaps) != 1 || sent["project"] == nil {
		t.Fatalf("reference payload: %v", sent)
	}

	// Backend project referencing a Frontend project receives the Frontend's structured summary (entities, actions, screens).
	r = e.apiCall("POST", "/api/v1/ai/messages", `{"content":"Build API for FE","mode":"planner","project_id":"db1","reference_project_ids":["fe1"]}`, origin)
	if body := readBody(r); r.StatusCode != 200 {
		t.Fatalf("frontend reference snapshot: %d %s", r.StatusCode, body)
	}
	f.mu.Lock()
	feRefSnaps, _ := f.lastChat["reference_snapshots"].([]any)
	f.mu.Unlock()
	if len(feRefSnaps) != 1 {
		t.Fatalf("expected 1 fe reference snapshot: %v", feRefSnaps)
	}
	feRefSum, _ := feRefSnaps[0].(map[string]any)["summary"].(string)
	if !strings.Contains(feRefSum, "DlgState") || !strings.Contains(feRefSum, "CloseDlg") || !strings.Contains(feRefSum, "Opname") {
		t.Fatalf("frontend reference summary should include structures/actions/screens: %s", feRefSum)
	}
	if r := e.apiCall("POST", "/api/v1/ai/messages", `{"content":"Connect UI to DB","mode":"chat","project_id":"cafe1","reference_project_ids":["missing-proj"]}`, origin); r.StatusCode != 404 {
		t.Fatalf("missing reference project: want 404, got %d %s", r.StatusCode, readBody(r))
	}
}

func TestSpecIsRelayedAndApproved(t *testing.T) {
	e, f := newAIEnvWithLinks(t)
	e.signedIn()
	connect(t, e, f, "/projects")
	const url = "/api/v1/ai/conversations/11111111-1111-4111-8111-111111111111/spec"
	r := e.apiCall("GET", url, "", nil)
	if body := readBody(r); r.StatusCode != 200 || !strings.Contains(body, `"phase":"requirements"`) {
		t.Fatalf("spec: %d %s", r.StatusCode, body)
	}
	r = e.apiCall("PUT", url, `{"phase":"requirements","content":"R-edited"}`, map[string]string{"Origin": issuer})
	if body := readBody(r); r.StatusCode != 200 || !strings.Contains(body, `"requirements":"R-edited"`) {
		t.Fatalf("update spec: %d %s", r.StatusCode, body)
	}
	r = e.apiCall("POST", url+"/approve", `{}`, map[string]string{"Origin": issuer})
	if body := readBody(r); r.StatusCode != 200 || !strings.Contains(body, `"phase":"design"`) {
		t.Fatalf("approve: %d %s", r.StatusCode, body)
	}
	if r := e.apiCall("GET", "/api/v1/ai/conversations/not-a-uuid/spec", "", nil); r.StatusCode != 404 {
		t.Fatalf("bad id: %d", r.StatusCode)
	}
}

func TestFrontendSummaryExposesImagesContainersCSSAndScript(t *testing.T) {
	b64 := strings.Repeat("A", 220)
	raw := `{
		"prototypeCss": "@keyframes marquee-loop { from { transform: translateX(0); } to { transform: translateX(-50%); } }",
		"motionScript": "gsap.from('#hero-3d-stage', { opacity: 0 });",
		"elements": [
			{"id": "as-1", "kind": "asset", "name": "StudioPhoto", "assetKind": "image", "fileName": "studio-1.webp", "storageKey": "studio-1.webp"},
			{"id": "st-1", "kind": "structure", "name": "Project", "attributes": [{"name": "Title", "dataType": "text"}]},
			{"id": "var-1", "kind": "clientVariable", "name": "AllProjects", "dataType": "list", "refStructureId": "st-1", "visibility": "public", "value": "[{\"Title\":\"Meridian\",\"Photo\":\"/api/v1/projects/p-1/assets/studio-1.webp\",\"Raw\":\"data:image/png;base64,` + b64 + `\"}]"},
			{"id": "var-2", "kind": "sessionVariable", "name": "FilterType", "dataType": "text", "visibility": "public", "value": "All"},
			{"id": "act-1", "kind": "clientAction", "name": "SetFilter", "inputs": [{"id": "in-1", "name": "Kind", "dataType": "text"}], "nodes": [{"id": "n-1", "type": "start", "name": "Start"}, {"id": "n-2", "type": "assign", "name": "Apply", "assignments": [{"variableId": "var-2", "value": "Kind"}]}]},
			{"id": "ts-1", "kind": "testSuite", "name": "SetFilter Test", "layer": "logic", "targetId": "act-1", "cases": [{"name": "Default"}]},
			{"id": "sc-1", "kind": "screen", "name": "About", "route": "/about", "handlers": {"onReady": "act-1"}, "widgets": [
				{"id": "w-wrap", "type": "container", "name": "AboutSection", "classes": "py-20", "props": {}, "children": [
					{"id": "w-marq", "type": "container", "name": "PartnerMarquee", "classes": "animate-marquee", "props": {"domId": "partner-marquee"}, "children": []},
					{"id": "w-img", "type": "image", "name": "HowWeWorkImg", "props": {"asset": "as-1", "alt": "Workshop", "loading": "lazy"}, "children": []},
					{"id": "w-txt", "type": "text", "name": "AboutLead", "props": {"text": "\"Hello\""}, "children": []},
					{"id": "w-blk", "type": "blockInstance", "name": "Card", "props": {"blockId": "blk-1", "in:Project": "Current"}, "children": []}
				]}
			]}
		]
	}`
	sum := httpapi.FrontendSummaryFor(raw, "proj-1")
	if !json.Valid([]byte(sum)) {
		t.Fatalf("expected valid JSON from FrontendSummaryFor, got:\n%s", sum)
	}
	for _, want := range []string{
		"w-marq", "partner-marquee", "w-img", "w-txt", "marquee-loop", "hero-3d-stage",
		"StudioPhoto", "studio-1.webp", "/api/v1/projects/proj-1/assets/studio-1.webp",
		"Meridian", "data:…", "FilterType", "sessionVariable",
		"FilterType = Kind", "onReady", "in:Project", "SetFilter Test",
	} {
		if !strings.Contains(sum, want) {
			t.Fatalf("expected %q in frontendSummaryFor output, got:\n%s", want, sum)
		}
	}
	if strings.Index(sum, `"structures"`) > strings.Index(sum, `"screens"`) ||
		strings.Index(sum, `"variables"`) > strings.Index(sum, `"screens"`) {
		t.Fatalf("expected structures and variables before screens in priority order, got:\n%s", sum)
	}
	if strings.Contains(sum, "AAAA") {
		t.Fatalf("expected base64 payload to be stripped from variable value, got:\n%s", sum)
	}
}

// What the running Workspace really sends to Nexus: a secret-named input of a flow step does not leave, a plain one does.
func TestMessageToNexusCarriesNoSecretNamedFlowInputs(t *testing.T) {
	e, f := newAIEnvWithLinks(t)
	e.signedIn()
	connect(t, e, f, "/projects")
	seedProject(t, e, "shop1", "frontend", `{"elements":[
	  {"id":"act-1","kind":"clientAction","name":"Login","nodes":[
	    {"id":"n1","type":"callService","name":"Call","props":{"in:ApiKey":"CANARY_WIRE_APIKEY_value_1234567890","arg:AuthToken":"CANARY_WIRE_TOKEN_value_1234567890","in:Page":"Items.Page"}}
	  ]},
	  {"id":"sc-1","kind":"screen","name":"Home","route":"/","widgets":[{"id":"w-1","type":"text","name":"Hello","props":{"text":"\"Hi\""}}]}
	]}`)
	r := e.apiCall("POST", "/api/v1/ai/messages", `{"content":"What does Login do?","mode":"chat","project_id":"shop1"}`, map[string]string{"Origin": issuer})
	if body := readBody(r); r.StatusCode != 200 {
		t.Fatalf("message: %d %s", r.StatusCode, body)
	}
	f.mu.Lock()
	sent, _ := json.Marshal(f.lastChat)
	f.mu.Unlock()
	if strings.Contains(string(sent), "CANARY_WIRE") {
		t.Fatalf("a secret reached Nexus:\n%s", sent)
	}
	if !strings.Contains(string(sent), "Items.Page") || !strings.Contains(string(sent), "[REDACTED]") {
		t.Fatalf("the plain input was lost or nothing was redacted:\n%s", sent)
	}
}

func TestABuildRequestReachesNexusWithTheProjectAndNoMode(t *testing.T) {
	e, f := newAIEnvWithLinks(t)
	e.signedIn()
	connect(t, e, f, "/projects")
	seedProject(t, e, "cafe1", "frontend", `{"elements":[{"kind":"screen","name":"Home","route":"/","html":"<h1>Cafe</h1>"}]}`)
	origin := map[string]string{"Origin": issuer}
	conv := "11111111-1111-4111-8111-111111111111"

	body := `{"build":{"plan":{"version":1,"kind":"frontend","language":"en","request":"A cafe","plan":{"shared":[],"screens":[]}},"screen":1,"built":["Home"],"issues":["Route / is taken"]},"mode":"chat","project_id":"cafe1","conversation_id":"` + conv + `"}`
	r := e.apiCall("POST", "/api/v1/ai/messages", body, origin)
	if b := readBody(r); r.StatusCode != 200 {
		t.Fatalf("build: %d %s", r.StatusCode, b)
	}
	f.mu.Lock()
	sent := f.lastChat
	f.mu.Unlock()
	build, _ := sent["build"].(map[string]any)
	if build == nil || build["screen"] != float64(1) || build["built"] == nil || build["issues"] == nil {
		t.Fatalf("nexus should get the build request as sent: %v", sent)
	}
	if _, has := sent["mode"]; has {
		t.Fatalf("a build does not switch the mode: %v", sent)
	}
	if sent["snapshot"] == nil {
		t.Fatalf("the screens built so far go with it: %v", sent)
	}
	if _, has := sent["content"]; has {
		t.Fatalf("a build has no message text: %v", sent)
	}

	for name, bad := range map[string]string{
		"not an object":      `{"build":"x","project_id":"cafe1"}`,
		"no plan":            `{"build":{"screen":0},"project_id":"cafe1"}`,
		"no screen":          `{"build":{"plan":{}},"project_id":"cafe1"}`,
		"screen below zero":  `{"build":{"plan":{},"screen":-1},"project_id":"cafe1"}`,
		"screen out of plan": `{"build":{"plan":{},"screen":14},"project_id":"cafe1"}`,
	} {
		if r := e.apiCall("POST", "/api/v1/ai/messages", bad, origin); r.StatusCode != 422 {
			t.Errorf("%s: %d, want 422", name, r.StatusCode)
		}
	}
}
