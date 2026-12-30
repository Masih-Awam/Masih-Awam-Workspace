package httpapi_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
)

func TestDelayedWebCompletionCookieCannotResurrectSessionAfterLogout(t *testing.T) {
	provider := newFakeNexus(t)
	provider.setMode("approved")
	app := newDesktopHTTPEnv(t, provider, httpapi.Options{})

	browserJar := cookieJar{}
	seed := requestApp(t, app, browserJar, http.MethodGet, "/api/v1/auth/status", "", nil)
	_ = readAll(t, seed)
	oldBrowserCred := browserJar["mawam_device_browser"]
	if oldBrowserCred == "" {
		t.Fatal("missing initial browser credential")
	}

	start := startPairing(t, app, browserJar, desktopIssuer, `{"returnTo":"/projects"}`)
	txID := start["transactionId"].(string)
	time.Sleep(1150 * time.Millisecond)

	// Process successful completion server-side, capture its Set-Cookie, but do
	// NOT apply it to the browser jar yet.
	completionJar := cookieJar{"mawam_device_browser": oldBrowserCred}
	completeResp := requestApp(t, app, completionJar, http.MethodPost, "/api/v1/auth/device/status", `{"transactionId":"`+txID+`"}`, map[string]string{"Origin": desktopIssuer})
	completionCookies := completeResp.Cookies()
	completeRaw := readAll(t, completeResp)
	if completeResp.StatusCode != http.StatusOK || !strings.Contains(completeRaw, `"complete"`) {
		t.Fatalf("completion = %d %s", completeResp.StatusCode, completeRaw)
	}
	var oldSessionCookie string
	for _, c := range completionCookies {
		if c.Name == "mawam_sso_session" {
			oldSessionCookie = c.Value
		}
	}
	if oldSessionCookie == "" {
		t.Fatalf("completion response carried no session cookie: %+v", completionCookies)
	}

	// Logout is processed and delivered with the same browser credential before
	// the delayed completion Set-Cookie arrives.
	logoutResp := requestApp(t, app, browserJar, http.MethodPost, "/api/v1/auth/logout", `{}`, map[string]string{"Origin": desktopIssuer})
	if logoutResp.StatusCode != http.StatusOK {
		t.Fatalf("logout = %d %s", logoutResp.StatusCode, readAll(t, logoutResp))
	}
	if browserJar["mawam_device_browser"] != oldBrowserCred {
		t.Fatalf("logout changed stable browser credential unexpectedly: %+v", browserJar)
	}
	if browserJar["mawam_sso_session"] != "" {
		t.Fatalf("logout did not clear session cookie: %+v", browserJar)
	}

	// Deliver the earlier completion Set-Cookie last. It is bound to the old
	// browser credential/epoch and must be rejected.
	applyResponseCookies(browserJar, completionCookies)
	if browserJar["mawam_sso_session"] == "" {
		t.Fatalf("test did not apply delayed completion cookie: %+v", browserJar)
	}
	meOld := requestApp(t, app, browserJar, http.MethodGet, "/api/v1/me", "", nil)
	if meOld.StatusCode != http.StatusUnauthorized {
		t.Fatalf("delayed completion session accepted after logout: %d %s", meOld.StatusCode, readAll(t, meOld))
	}

	// Even replaying the old browser credential + old session cookie is rejected
	// because logout removed the positive live-session record.
	oldPairJar := cookieJar{"mawam_device_browser": oldBrowserCred, "mawam_sso_session": oldSessionCookie}
	oldReplay := requestApp(t, app, oldPairJar, http.MethodGet, "/api/v1/me", "", nil)
	if oldReplay.StatusCode != http.StatusUnauthorized {
		t.Fatalf("revoked browser epoch session accepted: %d %s", oldReplay.StatusCode, readAll(t, oldReplay))
	}

	// A fresh pairing using the same stable browser credential must still succeed.
	freshStart := startPairing(t, app, browserJar, desktopIssuer, `{"returnTo":"/projects"}`)
	freshTx := freshStart["transactionId"].(string)
	time.Sleep(1150 * time.Millisecond)
	freshResp := requestApp(t, app, browserJar, http.MethodPost, "/api/v1/auth/device/status", `{"transactionId":"`+freshTx+`"}`, map[string]string{"Origin": desktopIssuer})
	if raw := readAll(t, freshResp); freshResp.StatusCode != http.StatusOK || !strings.Contains(raw, `"complete"`) {
		t.Fatalf("fresh pairing after logout = %d %s", freshResp.StatusCode, raw)
	}
	meFresh := requestApp(t, app, browserJar, http.MethodGet, "/api/v1/me", "", nil)
	if meFresh.StatusCode != http.StatusOK {
		t.Fatalf("fresh pairing session rejected: %d %s", meFresh.StatusCode, readAll(t, meFresh))
	}
	freshSession := openTestSSOSession(t, browserJar["mawam_sso_session"])
	oldSession := openTestSSOSession(t, oldSessionCookie)
	if freshSession.BrowserID != openTestBrowserCredentialID(t, browserJar["mawam_device_browser"]) || freshSession.SessionID == "" || freshSession.SessionID == oldSession.SessionID {
		t.Fatalf("fresh session not bound to new positive live-session record: fresh=%+v old=%+v", freshSession, oldSession)
	}
}

func TestDesktopProvisionalBindingSurvivesReverseStartResponseDelivery(t *testing.T) {
	provider := newFakeNexus(t)
	provider.setMode("approved")
	app := newDesktopHTTPEnv(t, provider, httpapi.Options{})

	jar := cookieJar{}
	seed := requestApp(t, app, jar, http.MethodGet, "/api/v1/auth/status", "", nil)
	_ = readAll(t, seed)
	browserCred := jar["mawam_device_browser"]
	if browserCred == "" {
		t.Fatal("missing browser credential")
	}

	rawStart := func() (int, string, []*http.Cookie, string) {
		requestJar := cookieJar{"mawam_device_browser": browserCred}
		resp := requestApp(t, app, requestJar, http.MethodPost, "/api/v1/auth/device/start", `{"returnTo":"/projects","desktop":true}`, map[string]string{"Origin": desktopIssuer})
		cookies := resp.Cookies()
		raw := readAll(t, resp)
		txID := ""
		if resp.StatusCode == http.StatusOK {
			txID, _ = decodeJSON(t, raw)["transactionId"].(string)
		}
		return resp.StatusCode, raw, cookies, txID
	}

	statusA, rawA, cookiesA, txA := rawStart()
	if statusA != http.StatusOK {
		t.Fatalf("start A = %d %s", statusA, rawA)
	}
	statusB, rawB, cookiesB, txB := rawStart()
	if statusB != http.StatusOK || txB == "" || txB == txA {
		t.Fatalf("start B = %d %s txA=%s txB=%s", statusB, rawB, txA, txB)
	}
	for i, cookies := range [][]*http.Cookie{cookiesA, cookiesB} {
		for _, c := range cookies {
			if c.Name == "mawam_desktop_instance" || c.Name == "mawam_device_binding" {
				t.Fatalf("desktop start %d emitted mutable companion/binding cookie: %+v", i, cookies)
			}
		}
	}

	// Both start responses are applied in reverse order (B then A) before any
	// completion; no provisional companion cookie exists to clobber B.
	applyResponseCookies(jar, cookiesB)
	applyResponseCookies(jar, cookiesA)
	if jar["mawam_desktop_instance"] != "" {
		t.Fatalf("start responses installed a companion cookie: %+v", jar)
	}

	time.Sleep(1150 * time.Millisecond)
	completeB := requestApp(t, app, jar, http.MethodPost, "/api/v1/auth/device/status", `{"transactionId":"`+txB+`"}`, map[string]string{"Origin": desktopIssuer})
	completeBRaw := readAll(t, completeB)
	if completeB.StatusCode != http.StatusOK || !strings.Contains(completeBRaw, `"complete"`) {
		t.Fatalf("B could not complete after reverse start delivery: %d %s", completeB.StatusCode, completeBRaw)
	}
	if jar["mawam_sso_session"] == "" || jar["mawam_desktop_instance"] == "" {
		t.Fatalf("B completion missing final session/companion cookies: %+v", jar)
	}
	sessionB := jar["mawam_sso_session"]
	desktopB := jar["mawam_desktop_instance"]
	meB := requestApp(t, app, jar, http.MethodGet, "/api/v1/me", "", nil)
	if meB.StatusCode != http.StatusOK {
		t.Fatalf("B session unusable: %d %s", meB.StatusCode, readAll(t, meB))
	}

	// A was replaced and cannot complete.
	aResp := requestApp(t, app, jar, http.MethodPost, "/api/v1/auth/device/status", `{"transactionId":"`+txA+`"}`, map[string]string{"Origin": desktopIssuer})
	if raw := readAll(t, aResp); aResp.StatusCode != http.StatusOK || strings.Contains(raw, `"complete"`) {
		t.Fatalf("A completed after replacement: %d %s", aResp.StatusCode, raw)
	}

	// Reapplying the old start responses after completion also leaves B intact
	// (start responses must not carry stale desktop companion Set-Cookie values).
	applyResponseCookies(jar, cookiesB)
	applyResponseCookies(jar, cookiesA)
	if jar["mawam_sso_session"] != sessionB || jar["mawam_desktop_instance"] != desktopB {
		t.Fatalf("delayed start cookies mutated live B cookies after completion: %+v", jar)
	}
	meAfter := requestApp(t, app, jar, http.MethodGet, "/api/v1/me", "", nil)
	if meAfter.StatusCode != http.StatusOK {
		t.Fatalf("B session broken after delayed start cookie delivery: %d %s", meAfter.StatusCode, readAll(t, meAfter))
	}
}
