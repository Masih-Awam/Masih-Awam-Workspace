package httpapi

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/oidcclient"
)

func TestDesktopSessionRegistryRevocationTombstoneAndStaleGeneration(t *testing.T) {
	now := time.Unix(1_800_000_000, 0).UTC()
	r := newDesktopSessionRegistry()
	r.now = func() time.Time { return now }
	expires := now.Add(time.Hour)

	gen1, ok, err := r.activate("instance-a", "auth-generation-1", "session-hash-1", "user-a", expires)
	if err != nil || !ok || gen1 == "" {
		t.Fatalf("initial activate = %q ok=%v err=%v", gen1, ok, err)
	}
	if !r.isActive("instance-a", gen1, "session-hash-1", "user-a") {
		t.Fatal("activated generation should be active")
	}
	if _, ok, _ := r.activate("instance-a", "stale-auth-generation", "session-hash-2", "user-a", expires); ok {
		t.Fatal("stale generation must not replace active desktop generation")
	}
	if r.isActive("missing-instance", gen1, "session-hash-1", "user-a") {
		t.Fatal("missing registry entry must never be accepted as active")
	}

	r.revoke("instance-a")
	if r.isActive("instance-a", gen1, "session-hash-1", "user-a") {
		t.Fatal("revoked generation must not be active")
	}
	if _, ok, _ := r.activate("instance-a", gen1, "session-hash-3", "user-a", expires); ok {
		t.Fatal("revoked generation must never reactivate")
	}
	if r.canActivate("instance-a", gen1) {
		t.Fatal("revoked instance must not be able to activate a login")
	}
	if !r.needsFreshInstance(desktopInstanceCreds{InstanceID: "instance-a", Generation: gen1}) {
		t.Fatal("revoked instance cookie must be replaced")
	}
	if gen2, ok, err := r.activate("instance-b", "auth-generation-2", "session-hash-4", "user-b", expires); err != nil || !ok || gen2 == "" {
		t.Fatalf("new instance activate = %q ok=%v err=%v", gen2, ok, err)
	}
}

func newDesktopAuthInternalTestApp(t *testing.T) (*server, *fiber.App) {
	t.Helper()
	secret := make([]byte, 32)
	for i := range secret {
		secret[i] = byte(i + 1)
	}
	rp, err := oidcclient.NewClient(oidcclient.Config{
		Issuer:        "https://masihawam.com/oidc",
		ClientID:      "workspace",
		PublicOrigin:  "http://localhost:8787",
		SessionSecret: secret,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	s := &server{
		oidcRP:          rp,
		desktopAuth:     newDesktopAuthManager(),
		desktopGitHub:   newDesktopGitHubManager(),
		desktopSessions: newDesktopSessionRegistry(),
	}
	app := fiber.New()
	app.Post("/api/v1/auth/desktop/status", s.desktopAuthStatus)
	app.Post("/api/v1/logout", s.apiLogout)
	app.Get("/test/me", func(c *fiber.Ctx) error {
		user, err := s.currentUser(c)
		if err != nil {
			return c.SendStatus(fiber.StatusUnauthorized)
		}
		return c.SendString(user.ID)
	})
	return s, app
}

func sealDesktopCredsForTest(t *testing.T, s *server, creds desktopInstanceCreds) string {
	t.Helper()
	raw, err := json.Marshal(creds)
	if err != nil {
		t.Fatal(err)
	}
	sealed, err := s.oidcRP.Seal(raw)
	if err != nil {
		t.Fatal(err)
	}
	return sealed
}

type internalTestResponse struct {
	status  int
	body    string
	cookies []*http.Cookie
	err     error
}

func doInternalTestRequest(app *fiber.App, method, path, body string, cookies map[string]string) internalTestResponse {
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, reader)
	req.Host = "localhost"
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for name, value := range cookies {
		req.AddCookie(&http.Cookie{Name: name, Value: value})
	}
	resp, err := app.Test(req, -1)
	if err != nil {
		return internalTestResponse{err: err}
	}
	raw, readErr := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	return internalTestResponse{status: resp.StatusCode, body: string(raw), cookies: resp.Cookies(), err: readErr}
}

func TestDesktopLoginCompletionAndLogoutAreAtomic(t *testing.T) {
	s, app := newDesktopAuthInternalTestApp(t)
	creds := desktopInstanceCreds{InstanceID: "desktop-instance-atomic-1234567890", Generation: "desktop-auth-generation-1234567890"}
	desktopCookie := sealDesktopCredsForTest(t, s, creds)
	txID, err := s.desktopAuth.create(creds.InstanceID, creds.Generation, "/projects")
	if err != nil {
		t.Fatal(err)
	}
	sess := &oidcclient.AuthSession{
		User:      oidcclient.AuthUser{Sub: "user-atomic", Email: "atomic@example.com", Name: "Atomic"},
		IDToken:   "secret-id-token",
		ExpiresAt: time.Now().UTC().Add(time.Hour),
	}
	if !s.desktopAuth.complete(txID, sess) {
		t.Fatal("complete login transaction")
	}

	entered := make(chan struct{})
	release := make(chan struct{})
	s.testDesktopAfterConsumed = func() {
		close(entered)
		<-release
	}
	statusDone := make(chan internalTestResponse, 1)
	go func() {
		statusDone <- doInternalTestRequest(app, http.MethodPost, "/api/v1/auth/desktop/status", `{"transactionId":"`+txID+`"}`, map[string]string{desktopInstanceCookie: desktopCookie})
	}()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("status handler did not consume completed login")
	}

	logoutDone := make(chan internalTestResponse, 1)
	go func() {
		logoutDone <- doInternalTestRequest(app, http.MethodPost, "/api/v1/logout", `{}`, map[string]string{desktopInstanceCookie: desktopCookie})
	}()
	select {
	case <-logoutDone:
		close(release)
		t.Fatal("logout interleaved inside status login completion; must serialize on desktopAuthTxMu")
	case <-time.After(50 * time.Millisecond):
	}
	close(release)
	statusResp := <-statusDone
	s.testDesktopAfterConsumed = nil
	if statusResp.err != nil || statusResp.status != http.StatusOK || !strings.Contains(statusResp.body, `"status":"complete"`) {
		t.Fatalf("status completion = %+v", statusResp)
	}
	logoutResp := <-logoutDone
	if logoutResp.err != nil || logoutResp.status != http.StatusOK || !strings.Contains(logoutResp.body, `"desktop":true`) {
		t.Fatalf("serialized logout = %+v", logoutResp)
	}

	// Collect the cookies issued by the just-completed status response, then verify
	// logout's revocation tombstone prevents that late response from reviving /me.
	lateCookies := map[string]string{}
	for _, cookie := range statusResp.cookies {
		if cookie.Value != "" && cookie.MaxAge >= 0 {
			lateCookies[cookie.Name] = cookie.Value
		}
	}
	if lateCookies[desktopInstanceCookie] == "" || lateCookies[ssoSessionCookie] == "" {
		t.Fatalf("status response missing issued cookies: %+v", statusResp.cookies)
	}
	// The supplied desktop cookie was old-generation; parse the rotated cookie from status response.
	var rotated desktopInstanceCreds
	plain, err := s.oidcRP.Open(lateCookies[desktopInstanceCookie])
	if err != nil {
		t.Fatalf("open rotated desktop cookie: %v", err)
	}
	if err := json.Unmarshal(plain, &rotated); err != nil {
		t.Fatalf("decode rotated desktop cookie: %v", err)
	}
	if rotated.Generation == creds.Generation {
		t.Fatal("login completion must rotate desktop generation")
	}
	if !s.desktopSessions.isRevoked(creds.InstanceID) {
		t.Fatal("logout did not leave a revocation tombstone")
	}
	if s.desktopSessions.canActivate(creds.InstanceID, rotated.Generation) {
		t.Fatal("revoked instance/generation must not reactivate")
	}
	me := doInternalTestRequest(app, http.MethodGet, "/test/me", "", lateCookies)
	if me.status != http.StatusUnauthorized {
		t.Fatalf("late status response cookies authenticated after logout: status=%d body=%s", me.status, me.body)
	}

	// A completed login rotates the generation; the superseded generation cookie
	// cannot be replayed with the newly issued session cookie to reuse the login.
	rotateCreds := desktopInstanceCreds{InstanceID: "desktop-instance-rotate-1234567890", Generation: "desktop-auth-generation-rotate-1234567890"}
	rotateCookie := sealDesktopCredsForTest(t, s, rotateCreds)
	rotateTx, _ := s.desktopAuth.create(rotateCreds.InstanceID, rotateCreds.Generation, "/projects")
	if !s.desktopAuth.complete(rotateTx, sess) {
		t.Fatal("complete rotation login transaction")
	}
	rotateResp := doInternalTestRequest(app, http.MethodPost, "/api/v1/auth/desktop/status", `{"transactionId":"`+rotateTx+`"}`, map[string]string{desktopInstanceCookie: rotateCookie})
	if rotateResp.status != http.StatusOK || !strings.Contains(rotateResp.body, `"status":"complete"`) {
		t.Fatalf("rotate login status = %+v", rotateResp)
	}
	rotatedCookies := map[string]string{}
	for _, cookie := range rotateResp.cookies {
		if cookie.Value != "" && cookie.MaxAge >= 0 {
			rotatedCookies[cookie.Name] = cookie.Value
		}
	}
	freshMe := doInternalTestRequest(app, http.MethodGet, "/test/me", "", rotatedCookies)
	if freshMe.status != http.StatusOK || freshMe.body != "user-atomic" {
		t.Fatalf("freshly rotated desktop session did not authenticate: %+v", freshMe)
	}
	staleCookies := map[string]string{
		desktopInstanceCookie: rotateCookie,
		ssoSessionCookie:      rotatedCookies[ssoSessionCookie],
	}
	if staleMe := doInternalTestRequest(app, http.MethodGet, "/test/me", "", staleCookies); staleMe.status != http.StatusUnauthorized {
		t.Fatalf("stale desktop generation authenticated with rotated session: status=%d body=%s", staleMe.status, staleMe.body)
	}
	rotateLogout := doInternalTestRequest(app, http.MethodPost, "/api/v1/logout", `{}`, map[string]string{desktopInstanceCookie: rotateCookie})
	if rotateLogout.status != http.StatusOK {
		t.Fatalf("logout rotated instance = %+v", rotateLogout)
	}

	// A login completed after logout was already initiated must not issue/activate a session.
	creds2 := desktopInstanceCreds{InstanceID: "desktop-instance-after-logout-1234567890", Generation: "desktop-auth-generation-2-1234567890"}
	cookie2 := sealDesktopCredsForTest(t, s, creds2)
	tx2, _ := s.desktopAuth.create(creds2.InstanceID, creds2.Generation, "/projects")
	if !s.desktopAuth.complete(tx2, sess) {
		t.Fatal("complete second login transaction")
	}
	logout2 := doInternalTestRequest(app, http.MethodPost, "/api/v1/logout", `{}`, map[string]string{desktopInstanceCookie: cookie2})
	if logout2.status != http.StatusOK {
		t.Fatalf("logout before status = %+v", logout2)
	}
	lateStatus := doInternalTestRequest(app, http.MethodPost, "/api/v1/auth/desktop/status", `{"transactionId":"`+tx2+`"}`, map[string]string{desktopInstanceCookie: cookie2})
	if lateStatus.status == http.StatusOK && strings.Contains(lateStatus.body, `"status":"complete"`) {
		t.Fatalf("late poll after logout completed: %+v", lateStatus)
	}
	for _, cookie := range lateStatus.cookies {
		if cookie.Name == ssoSessionCookie && cookie.Value != "" && cookie.MaxAge >= 0 {
			t.Fatal("late poll after logout issued a session cookie")
		}
	}
	if !s.desktopSessions.isRevoked(creds2.InstanceID) {
		t.Fatal("late poll revived a revoked instance")
	}
}
