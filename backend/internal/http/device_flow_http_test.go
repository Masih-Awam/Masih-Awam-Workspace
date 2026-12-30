package httpapi_test

import (
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/oidcclient"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"

	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
)

func seedBrowserSession(t *testing.T, app *fiber.App, jar cookieJar) {
	t.Helper()
	if jar == nil || jar["mawam_device_browser"] != "" {
		return
	}
	resp := requestApp(t, app, jar, http.MethodGet, "/api/v1/auth/status", "", nil)
	_ = readAll(t, resp)
	if resp.StatusCode != http.StatusOK || jar["mawam_device_browser"] == "" {
		t.Fatalf("auth status did not establish browser credential: %d %+v", resp.StatusCode, jar)
	}
}

func startPairing(t *testing.T, app *fiber.App, jar cookieJar, origin, body string) map[string]any {
	t.Helper()
	seedBrowserSession(t, app, jar)
	resp := requestApp(t, app, jar, http.MethodPost, "/api/v1/auth/device/start", body, map[string]string{"Origin": origin})
	raw := readAll(t, resp)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("device start status = %d: %s", resp.StatusCode, raw)
	}
	bodyMap := decodeJSON(t, raw)
	if bodyMap["transactionId"] == "" || bodyMap["userCode"] == "" || bodyMap["verificationUri"] == "" {
		t.Fatalf("incomplete start response: %+v", bodyMap)
	}
	if _, ok := bodyMap["deviceCode"]; ok {
		t.Fatalf("secret device code leaked: %+v", bodyMap)
	}
	if _, ok := bodyMap["device_code"]; ok {
		t.Fatalf("secret device_code leaked: %+v", bodyMap)
	}
	return bodyMap
}

func TestDevicePairingWebFlowBindingReplayAndProviderContract(t *testing.T) {
	provider := newFakeNexus(t)
	provider.setMode("approved")
	app := newDesktopHTTPEnv(t, provider, httpapi.Options{})
	jar := cookieJar{}
	body := startPairing(t, app, jar, desktopIssuer, `{"returnTo":"/projects/p1?tab=data"}`)
	txID, _ := body["transactionId"].(string)
	if len(txID) != 64 || body["userCode"] != "ABCD-EFGH" || body["returnTo"] != "/projects/p1?tab=data" {
		t.Fatalf("unexpected start response: %+v", body)
	}
	if !strings.HasPrefix(body["verificationUri"].(string), provider.url+"/oidc/device") {
		t.Fatalf("unexpected verification URI: %v", body["verificationUri"])
	}
	if len(jar["mawam_device_browser"]) < 32 {
		t.Fatalf("missing stable browser credential cookie: %+v", jar)
	}
	if _, exists := jar["mawam_device_binding"]; exists {
		t.Fatalf("mutable transaction binding cookie must not exist: %+v", jar)
	}

	provider.mu.Lock()
	startForm := provider.lastStartForm.Clone()
	provider.mu.Unlock()
	if got := startForm.Get("client_id"); got != "workspace" {
		t.Fatalf("client_id = %q", got)
	}
	if got := startForm.Get("scope"); got != "openid email profile" {
		t.Fatalf("scope = %q", got)
	}
	for _, forbidden := range []string{"client_secret", "redirect_uri", "code", "refresh_token"} {
		if startForm.Has(forbidden) {
			t.Fatalf("device start sent forbidden field %q", forbidden)
		}
	}

	// Too-early poll is served locally and cannot amplify upstream calls.
	statusPath := "/api/v1/auth/device/status"
	early := requestApp(t, app, jar, http.MethodPost, statusPath, `{"transactionId":"`+txID+`"}`, map[string]string{"Origin": desktopIssuer})
	earlyBody := decodeJSON(t, readAll(t, early))
	if early.StatusCode != http.StatusOK || earlyBody["status"] != "pending" {
		t.Fatalf("early status = %d %+v", early.StatusCode, earlyBody)
	}
	provider.mu.Lock()
	if provider.tokenCalls != 0 {
		t.Fatalf("early status amplified upstream polls: %d", provider.tokenCalls)
	}
	provider.mu.Unlock()

	// A different browser without the transaction binding cookie cannot read or consume it.
	other := cookieJar{}
	cross := requestApp(t, app, other, http.MethodPost, statusPath, `{"transactionId":"`+txID+`"}`, map[string]string{"Origin": desktopIssuer})
	if cross.StatusCode != http.StatusForbidden {
		t.Fatalf("cross-browser status = %d: %s", cross.StatusCode, readAll(t, cross))
	}
	if other["mawam_sso_session"] != "" {
		t.Fatal("cross-browser received session cookie")
	}

	time.Sleep(1150 * time.Millisecond)
	okResp := requestApp(t, app, jar, http.MethodPost, statusPath, `{"transactionId":"`+txID+`"}`, map[string]string{"Origin": desktopIssuer})
	okBody := decodeJSON(t, readAll(t, okResp))
	if okResp.StatusCode != http.StatusOK || okBody["status"] != "complete" {
		t.Fatalf("complete status = %d %+v", okResp.StatusCode, okBody)
	}
	if jar["mawam_sso_session"] == "" || jar["mawam_device_browser"] == "" {
		t.Fatalf("cookies after completion: %+v", jar)
	}
	if _, exists := jar["mawam_device_binding"]; exists {
		t.Fatalf("mutable transaction binding cookie must not exist: %+v", jar)
	}
	if strings.Contains(jar["mawam_sso_session"], "test-access-token") || strings.Contains(jar["mawam_sso_session"], "test-refresh-token") {
		t.Fatal("raw upstream token leaked into session cookie")
	}
	sealedSession := openTestSSOSession(t, jar["mawam_sso_session"])
	if sealedSession.IDToken != "" {
		t.Fatal("default non-broker device session must not retain an upstream ID token")
	}
	if sealedSession.Provenance != oidcclient.SessionProvenanceDevice || sealedSession.User.Sub != provider.userSub {
		t.Fatalf("unexpected sealed session provenance/subject: %+v", sealedSession)
	}
	meResp := requestApp(t, app, jar, http.MethodGet, "/api/v1/me", "", nil)
	meBody := decodeJSON(t, readAll(t, meResp))
	if meResp.StatusCode != http.StatusOK || meBody["email"] != "member@masihawam.com" || meBody["sub"] != provider.userSub {
		t.Fatalf("me = %d %+v", meResp.StatusCode, meBody)
	}
	provider.mu.Lock()
	if provider.tokenCalls != 1 {
		t.Fatalf("tokenCalls = %d, want 1", provider.tokenCalls)
	}
	if provider.lastTokenForm.Get("grant_type") != "urn:ietf:params:oauth:grant-type:device_code" ||
		provider.lastTokenForm.Get("client_id") != "workspace" ||
		provider.lastTokenForm.Get("device_code") != "device-code-secret-1" {
		t.Fatalf("unexpected token form: %v", provider.lastTokenForm)
	}
	if provider.revocationCalls != 2 {
		t.Fatalf("revocationCalls = %d, want 2 (access + refresh)", provider.revocationCalls)
	}
	provider.mu.Unlock()

	// Replaying the completion with the same stable browser credential is rejected.
	replayJar := cookieJar{"mawam_device_browser": jar["mawam_device_browser"]}
	replay := requestApp(t, app, replayJar, http.MethodPost, statusPath, `{"transactionId":"`+txID+`"}`, map[string]string{"Origin": desktopIssuer})
	replayRaw := readAll(t, replay)
	if replayJar["mawam_sso_session"] != "" {
		t.Fatal("replay minted a new session")
	}
	if strings.Contains(replayRaw, `"complete"`) {
		t.Fatalf("replay completed: %s", replayRaw)
	}
}

func TestDevicePairingCSRFRetiredRoutesAndHTTPSFailClosed(t *testing.T) {
	provider := newFakeNexus(t)
	app := newDesktopHTTPEnv(t, provider, httpapi.Options{})

	badOrigin := requestApp(t, app, cookieJar{}, http.MethodPost, "/api/v1/auth/device/start", `{}`, map[string]string{"Origin": "https://evil.example"})
	if badOrigin.StatusCode != http.StatusForbidden {
		t.Fatalf("cross-origin start = %d", badOrigin.StatusCode)
	}
	plain := requestApp(t, app, cookieJar{}, http.MethodPost, "/api/v1/auth/device/start", `{}`, map[string]string{"Origin": desktopIssuer, "Content-Type": "text/plain"})
	if plain.StatusCode != http.StatusUnsupportedMediaType {
		t.Fatalf("non-json start = %d", plain.StatusCode)
	}
	crossSite := requestApp(t, app, cookieJar{}, http.MethodPost, "/api/v1/auth/device/start", `{}`, map[string]string{"Origin": desktopIssuer, "Sec-Fetch-Site": "cross-site"})
	if crossSite.StatusCode != http.StatusForbidden {
		t.Fatalf("cross-site start = %d", crossSite.StatusCode)
	}

	oldLogin := requestApp(t, app, cookieJar{}, http.MethodGet, "/api/v1/auth/login?return_to=/projects", "", nil)
	if oldLogin.StatusCode != http.StatusSeeOther || oldLogin.Header.Get("Location") != "/login?auth_error=retired_flow" {
		t.Fatalf("retired login = %d location=%q", oldLogin.StatusCode, oldLogin.Header.Get("Location"))
	}
	oldCallbackJar := cookieJar{}
	oldCallback := requestApp(t, app, oldCallbackJar, http.MethodGet, "/api/v1/auth/callback?code=abc&state=xyz", "", nil)
	if oldCallback.StatusCode != http.StatusSeeOther || oldCallback.Header.Get("Location") != "/login?auth_error=retired_flow" || oldCallbackJar["mawam_sso_session"] != "" {
		t.Fatalf("retired callback = %d location=%q cookies=%+v", oldCallback.StatusCode, oldCallback.Header.Get("Location"), oldCallbackJar)
	}
	oldDesktop := requestApp(t, app, cookieJar{}, http.MethodPost, "/api/v1/auth/desktop/start", `{}`, map[string]string{"Origin": desktopIssuer})
	if oldDesktop.StatusCode != http.StatusSeeOther || oldDesktop.Header.Get("Location") != "/login?auth_error=retired_flow" {
		t.Fatalf("retired desktop start = %d location=%q", oldDesktop.StatusCode, oldDesktop.Header.Get("Location"))
	}
	oldAuthorize := requestApp(t, app, cookieJar{}, http.MethodGet, "/api/v1/auth/desktop/authorize?tx=abc", "", nil)
	if oldAuthorize.StatusCode != http.StatusSeeOther || oldAuthorize.Header.Get("Location") != "/login?auth_error=retired_flow" {
		t.Fatalf("retired desktop authorize = %d location=%q", oldAuthorize.StatusCode, oldAuthorize.Header.Get("Location"))
	}
	provider.mu.Lock()
	if provider.deviceAuthCalls != 0 || provider.tokenCalls != 0 {
		t.Fatalf("retired routes contacted provider: start=%d token=%d", provider.deviceAuthCalls, provider.tokenCalls)
	}
	provider.mu.Unlock()

	// Non-loopback plain HTTP fails closed with actionable HTTPS guidance.
	httpApp := newDeviceHTTPEnv(t, provider, "http://workspace.example:8787", httpapi.Options{})
	statusResp := requestApp(t, httpApp, cookieJar{}, http.MethodGet, "/api/v1/auth/status", "", nil)
	statusBody := decodeJSON(t, readAll(t, statusResp))
	if statusBody["available"] != false || statusBody["httpsRequired"] != true ||
		!strings.Contains(strings.ToLower(statusBody["message"].(string)), "https") {
		t.Fatalf("http status must fail closed: %+v", statusBody)
	}
	denied := requestApp(t, httpApp, cookieJar{}, http.MethodPost, "/api/v1/auth/device/start", `{}`, map[string]string{"Origin": "http://workspace.example:8787"})
	deniedRaw := readAll(t, denied)
	if denied.StatusCode != http.StatusServiceUnavailable || !strings.Contains(deniedRaw, "https_required") ||
		!strings.Contains(strings.ToLower(deniedRaw), "https") {
		t.Fatalf("http start = %d %s", denied.StatusCode, deniedRaw)
	}
	provider.mu.Lock()
	if provider.deviceAuthCalls != 0 {
		t.Fatalf("http fail-closed contacted provider")
	}
	provider.mu.Unlock()
}

func TestDevicePairingDesktopRotationIsolationLogoutAndCancel(t *testing.T) {
	provider := newFakeNexus(t)
	provider.setMode("approved")
	app := newDesktopHTTPEnv(t, provider, httpapi.Options{})
	jar := cookieJar{}
	body := startPairing(t, app, jar, desktopIssuer, `{"returnTo":"/projects","desktop":true}`)
	txID := body["transactionId"].(string)
	if body["desktop"] != true || jar["mawam_device_browser"] == "" {
		t.Fatalf("desktop start response/cookies: body=%+v jar=%+v", body, jar)
	}
	if jar["mawam_desktop_instance"] != "" {
		t.Fatalf("desktop start must not emit a mutable provisional companion cookie: %+v", jar)
	}

	time.Sleep(1150 * time.Millisecond)
	statusResp := requestApp(t, app, jar, http.MethodPost, "/api/v1/auth/device/status", `{"transactionId":"`+txID+`"}`, map[string]string{"Origin": desktopIssuer})
	statusRaw := readAll(t, statusResp)
	if statusResp.StatusCode != http.StatusOK || !strings.Contains(statusRaw, `"complete"`) {
		t.Fatalf("desktop status = %d %s", statusResp.StatusCode, statusRaw)
	}
	firstDesktopCookie := jar["mawam_desktop_instance"]
	if firstDesktopCookie == "" || jar["mawam_sso_session"] == "" {
		t.Fatalf("desktop final companion/session cookies missing: %+v", jar)
	}
	meResp := requestApp(t, app, jar, http.MethodGet, "/api/v1/me", "", nil)
	if meResp.StatusCode != http.StatusOK {
		t.Fatalf("desktop me = %d: %s", meResp.StatusCode, readAll(t, meResp))
	}
	// Second desktop rotation makes the first companion cookie stale; that old
	// generation must be denied with the new sealed session.
	secondStart := startPairing(t, app, jar, desktopIssuer, `{"returnTo":"/projects","desktop":true}`)
	if jar["mawam_desktop_instance"] != firstDesktopCookie {
		t.Fatalf("start with existing desktop cookie mutated companion cookie: %+v", jar)
	}
	time.Sleep(1150 * time.Millisecond)
	secondStatus := requestApp(t, app, jar, http.MethodPost, "/api/v1/auth/device/status", `{"transactionId":"`+secondStart["transactionId"].(string)+`"}`, map[string]string{"Origin": desktopIssuer})
	if raw := readAll(t, secondStatus); secondStatus.StatusCode != http.StatusOK || !strings.Contains(raw, `"complete"`) {
		t.Fatalf("second desktop status = %d %s", secondStatus.StatusCode, raw)
	}
	if jar["mawam_desktop_instance"] == "" || jar["mawam_desktop_instance"] == firstDesktopCookie {
		t.Fatalf("desktop generation cookie did not rotate: %+v", jar)
	}
	staleJar := cookieJar{"mawam_sso_session": jar["mawam_sso_session"], "mawam_desktop_instance": firstDesktopCookie}
	staleMe := requestApp(t, app, staleJar, http.MethodGet, "/api/v1/me", "", nil)
	if staleMe.StatusCode != http.StatusUnauthorized {
		t.Fatalf("stale desktop companion accepted: %d", staleMe.StatusCode)
	}

	// Cross-instance attempt with stolen binding cookie but another desktop instance fails.
	provider2 := newFakeNexus(t)
	provider2.setMode("pending")
	app2 := newDesktopHTTPEnv(t, provider2, httpapi.Options{})
	jarA := cookieJar{}
	bodyA := startPairing(t, app2, jarA, desktopIssuer, `{"returnTo":"/projects","desktop":true}`)
	txIDA := bodyA["transactionId"].(string)
	jarB := cookieJar{}
	_ = startPairing(t, app2, jarB, desktopIssuer, `{"returnTo":"/projects","desktop":true}`)
	crossJar := cookieJar{"mawam_device_browser": jarB["mawam_device_browser"]}
	cross := requestApp(t, app2, crossJar, http.MethodPost, "/api/v1/auth/device/status", `{"transactionId":"`+txIDA+`"}`, map[string]string{"Origin": desktopIssuer})
	if cross.StatusCode != http.StatusForbidden {
		t.Fatalf("cross-instance status = %d: %s", cross.StatusCode, readAll(t, cross))
	}

	// Logout cancels pending pairing, clears local session and never returns an end-session redirect.
	logout := requestApp(t, app, jar, http.MethodPost, "/api/v1/auth/logout", `{}`, map[string]string{"Origin": desktopIssuer})
	logoutRaw := readAll(t, logout)
	if logout.StatusCode != http.StatusOK || strings.Contains(logoutRaw, "end_session_url") {
		t.Fatalf("logout = %d %s", logout.StatusCode, logoutRaw)
	}
	if jar["mawam_sso_session"] != "" || jar["mawam_desktop_instance"] != "" {
		t.Fatalf("session/desktop cookies after logout: %+v", jar)
	}
	if jar["mawam_device_browser"] == "" {
		t.Fatal("stable browser pairing credential should remain ordering-independent after logout")
	}
	afterLogoutMe := requestApp(t, app, jar, http.MethodGet, "/api/v1/me", "", nil)
	if afterLogoutMe.StatusCode != http.StatusUnauthorized {
		t.Fatalf("me after logout = %d", afterLogoutMe.StatusCode)
	}

	// Pending web transaction is canceled by logout and cannot later complete.
	provider3 := newFakeNexus(t)
	provider3.setMode("approved")
	app3 := newDesktopHTTPEnv(t, provider3, httpapi.Options{})
	browserJar := cookieJar{}
	webBody := startPairing(t, app3, browserJar, desktopIssuer, `{"returnTo":"/projects"}`)
	webTx := webBody["transactionId"].(string)
	webBrowser := browserJar["mawam_device_browser"]
	cancelLogout := requestApp(t, app3, browserJar, http.MethodPost, "/api/v1/auth/logout", `{}`, map[string]string{"Origin": desktopIssuer})
	if cancelLogout.StatusCode != http.StatusOK {
		t.Fatalf("web logout = %d", cancelLogout.StatusCode)
	}
	time.Sleep(1150 * time.Millisecond)
	lateJar := cookieJar{"mawam_device_browser": webBrowser}
	late := requestApp(t, app3, lateJar, http.MethodPost, "/api/v1/auth/device/status", `{"transactionId":"`+webTx+`"}`, map[string]string{"Origin": desktopIssuer})
	lateRaw := readAll(t, late)
	if lateJar["mawam_sso_session"] != "" || strings.Contains(lateRaw, `"complete"`) {
		t.Fatalf("late pairing completed after logout: %s cookies=%+v", lateRaw, lateJar)
	}
	provider3.mu.Lock()
	if provider3.tokenCalls != 0 {
		t.Fatalf("canceled transaction polled upstream %d times", provider3.tokenCalls)
	}
	provider3.mu.Unlock()
}

func TestDevicePairingNoIDTokenUserinfoFallbackAndErrors(t *testing.T) {
	provider := newFakeNexus(t)
	provider.setMode("approved")
	provider.setIDToken(false)
	app := newDesktopHTTPEnv(t, provider, httpapi.Options{})
	jar := cookieJar{}
	body := startPairing(t, app, jar, desktopIssuer, `{"returnTo":"/projects"}`)
	txID := body["transactionId"].(string)
	time.Sleep(1150 * time.Millisecond)
	resp := requestApp(t, app, jar, http.MethodPost, "/api/v1/auth/device/status", `{"transactionId":"`+txID+`"}`, map[string]string{"Origin": desktopIssuer})
	raw := readAll(t, resp)
	if resp.StatusCode != http.StatusOK || !strings.Contains(raw, `"complete"`) || jar["mawam_sso_session"] == "" {
		t.Fatalf("no-id-token fallback = %d %s cookies=%+v", resp.StatusCode, raw, jar)
	}

	// Denied pairing becomes a terminal denied response without a session.
	denyProvider := newFakeNexus(t)
	denyProvider.setMode("deny")
	denyApp := newDesktopHTTPEnv(t, denyProvider, httpapi.Options{})
	denyJar := cookieJar{}
	denyBody := startPairing(t, denyApp, denyJar, desktopIssuer, `{"returnTo":"/projects"}`)
	denyTx := denyBody["transactionId"].(string)
	time.Sleep(1150 * time.Millisecond)
	denyResp := requestApp(t, denyApp, denyJar, http.MethodPost, "/api/v1/auth/device/status", `{"transactionId":"`+denyTx+`"}`, map[string]string{"Origin": desktopIssuer})
	denyRaw := readAll(t, denyResp)
	if denyResp.StatusCode != http.StatusOK || !strings.Contains(denyRaw, `"denied"`) || denyJar["mawam_sso_session"] != "" {
		t.Fatalf("denial = %d %s cookies=%+v", denyResp.StatusCode, denyRaw, denyJar)
	}

	// Invalid identity (bad signature / mismatched subject) never yields a local session.
	for _, mutate := range []func(*fakeNexus){
		func(p *fakeNexus) { p.mu.Lock(); p.idTokenAudience = "other-client"; p.mu.Unlock() },
		func(p *fakeNexus) { p.mu.Lock(); p.userinfoSub = "different-subject"; p.mu.Unlock() },
		func(p *fakeNexus) { p.setUser("u", "x@example.com", "X", false) },
	} {
		p := newFakeNexus(t)
		p.setMode("approved")
		mutate(p)
		a := newDesktopHTTPEnv(t, p, httpapi.Options{})
		j := cookieJar{}
		b := startPairing(t, a, j, desktopIssuer, `{"returnTo":"/projects"}`)
		tx := b["transactionId"].(string)
		time.Sleep(1150 * time.Millisecond)
		r := requestApp(t, a, j, http.MethodPost, "/api/v1/auth/device/status", `{"transactionId":"`+tx+`"}`, map[string]string{"Origin": desktopIssuer})
		rr := readAll(t, r)
		if j["mawam_sso_session"] != "" || strings.Contains(rr, `"complete"`) {
			t.Fatalf("invalid identity issued session: %d %s", r.StatusCode, rr)
		}
		p.mu.Lock()
		if p.revocationCalls != 2 {
			t.Fatalf("invalid identity did not dispose access+refresh tokens: %d", p.revocationCalls)
		}
		p.mu.Unlock()
	}
}

func TestDevicePairingCustomHTTPSOriginsUseSamePublicClientNoCallback(t *testing.T) {
	provider := newFakeNexus(t)
	provider.setMode("pending")
	for _, origin := range []string{"https://alpha.example", "https://beta.example"} {
		app := newDeviceHTTPEnv(t, provider, origin, httpapi.Options{})
		jar := cookieJar{}
		statusResp := requestApp(t, app, jar, http.MethodGet, "/api/v1/auth/status", "", nil)
		_ = readAll(t, statusResp)
		var secureBrowser, hostOnly bool
		for _, cookie := range statusResp.Cookies() {
			if cookie.Name == "mawam_device_browser" {
				secureBrowser = cookie.Secure
				hostOnly = cookie.Domain == ""
			}
		}
		if !secureBrowser || !hostOnly {
			t.Fatalf("origin %s browser credential cookie must be Secure and host-only: %+v", origin, statusResp.Cookies())
		}
		resp := requestApp(t, app, jar, http.MethodPost, "/api/v1/auth/device/start", `{"returnTo":"/projects"}`, map[string]string{"Origin": origin})
		raw := readAll(t, resp)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("origin %s start = %d: %s", origin, resp.StatusCode, raw)
		}
		for _, cookie := range resp.Cookies() {
			if cookie.Name == "mawam_device_binding" {
				t.Fatalf("origin %s start emitted mutable binding cookie: %+v", origin, resp.Cookies())
			}
		}
	}
	provider.mu.Lock()
	defer provider.mu.Unlock()
	if provider.deviceAuthCalls != 2 {
		t.Fatalf("device authorization calls = %d, want 2", provider.deviceAuthCalls)
	}
	form := provider.lastStartForm
	if form.Get("client_id") != "workspace" || form.Has("redirect_uri") || form.Has("client_secret") {
		t.Fatalf("custom HTTPS origins must reuse built-in public client without callback: %v", form)
	}
}
