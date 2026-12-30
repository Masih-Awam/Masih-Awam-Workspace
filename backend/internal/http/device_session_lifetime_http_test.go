package httpapi_test

import (
	"context"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"

	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
)

type expiryJarEntry struct {
	value   string
	expires time.Time
}

type expiryJar map[string]expiryJarEntry

func (j *expiryJar) apply(cookies []*http.Cookie, now time.Time) {
	for _, c := range cookies {
		if c.Value == "" || c.MaxAge < 0 {
			delete(*j, c.Name)
			continue
		}
		expires := c.Expires
		if c.MaxAge > 0 {
			expires = now.Add(time.Duration(c.MaxAge) * time.Second)
		}
		(*j)[c.Name] = expiryJarEntry{value: c.Value, expires: expires}
	}
}

func (j expiryJar) active(now time.Time) cookieJar {
	out := cookieJar{}
	for name, entry := range j {
		if !entry.expires.IsZero() && !now.Before(entry.expires) {
			continue
		}
		out[name] = entry.value
	}
	return out
}

func requestWithExpiryJar(t *testing.T, app *fiber.App, jar *expiryJar, now time.Time, method, path, body string, hdr map[string]string) (int, string, []*http.Cookie) {
	t.Helper()
	active := jar.active(now)
	var cookieArg cookieJar
	if len(active) > 0 {
		cookieArg = active
	}
	resp := requestApp(t, app, cookieArg, method, path, body, hdr)
	cookies := resp.Cookies()
	raw := readAll(t, resp)
	jar.apply(cookies, now)
	return resp.StatusCode, raw, cookies
}

func findCookie(cookies []*http.Cookie, name string) *http.Cookie {
	for _, c := range cookies {
		if c.Name == name {
			return c
		}
	}
	return nil
}

func TestBrowserCredentialCookieLifetimeCoversDelayedPairingSessionAndSSE(t *testing.T) {
	provider := newFakeNexus(t)
	provider.setMode("approved")
	app := newDesktopHTTPEnv(t, provider, httpapi.Options{})
	jar := &expiryJar{}
	logical := time.Date(2026, 9, 1, 12, 0, 0, 0, time.UTC)

	// Status seeds the stable browser credential.
	status, statusRaw, statusCookies := requestWithExpiryJar(t, app, jar, logical, http.MethodGet, "/api/v1/auth/status", "", nil)
	if status != http.StatusOK {
		t.Fatalf("status = %d %s", status, statusRaw)
	}
	seedBrowser := findCookie(statusCookies, "mawam_device_browser")
	if seedBrowser == nil || !seedBrowser.HttpOnly || seedBrowser.SameSite != http.SameSiteLaxMode || seedBrowser.MaxAge < 8*3600 {
		t.Fatalf("browser credential lifetime/attributes must cover session lifetime: %+v", seedBrowser)
	}
	seedValue := seedBrowser.Value
	seedExpiry := jar.active(logical.Add(7*time.Hour + 50*time.Minute))["mawam_device_browser"]
	if seedExpiry == "" {
		t.Fatal("browser credential expired before delayed pairing")
	}

	// User leaves login page open 7h50m before explicit pairing.
	logical = logical.Add(7*time.Hour + 50*time.Minute)
	startStatus, startRaw, startCookies := requestWithExpiryJar(t, app, jar, logical, http.MethodPost, "/api/v1/auth/device/start", `{"returnTo":"/projects"}`, map[string]string{"Origin": desktopIssuer})
	if startStatus != http.StatusOK {
		t.Fatalf("delayed start = %d %s", startStatus, startRaw)
	}
	startBrowser := findCookie(startCookies, "mawam_device_browser")
	if startBrowser == nil || startBrowser.Value != seedValue || startBrowser.MaxAge < 8*3600 {
		t.Fatalf("start did not refresh stable browser credential lifetime: %+v", startBrowser)
	}
	txID := decodeJSON(t, startRaw)["transactionId"].(string)
	time.Sleep(1150 * time.Millisecond)

	// Completion refreshes the same browser credential and issues the 8h session.
	completeStatus, completeRaw, completeCookies := requestWithExpiryJar(t, app, jar, logical, http.MethodPost, "/api/v1/auth/device/status", `{"transactionId":"`+txID+`"}`, map[string]string{"Origin": desktopIssuer})
	if completeStatus != http.StatusOK || !strings.Contains(completeRaw, `"complete"`) {
		t.Fatalf("delayed pairing completion = %d %s", completeStatus, completeRaw)
	}
	completeBrowser := findCookie(completeCookies, "mawam_device_browser")
	if completeBrowser == nil || completeBrowser.Value != seedValue || completeBrowser.MaxAge < 8*3600 {
		t.Fatalf("completion did not refresh stable browser credential lifetime: %+v", completeBrowser)
	}
	sessionCookie := findCookie(completeCookies, "mawam_sso_session")
	if sessionCookie == nil || sessionCookie.MaxAge != 8*3600 || !sessionCookie.HttpOnly {
		t.Fatalf("session cookie lifetime/attributes unexpected: %+v", sessionCookie)
	}
	completionNow := logical
	browserEntry := (*jar)["mawam_device_browser"]
	sessionEntry := (*jar)["mawam_sso_session"]
	if browserEntry.expires.Before(sessionEntry.expires) {
		t.Fatalf("browser credential expires before sealed session: browser=%s session=%s", browserEntry.expires, sessionEntry.expires)
	}
	if browserEntry.value != seedValue {
		t.Fatal("browser credential identity changed during completion")
	}

	// One minute before session expiry the expiry-aware jar still sends both
	// cookies and the positive registry accepts the session on an API read.
	logical = completionNow.Add(8*time.Hour - time.Minute)
	active := jar.active(logical)
	if active["mawam_device_browser"] == "" || active["mawam_sso_session"] == "" {
		t.Fatalf("expiry-aware jar dropped valid cookies before session expiry: %+v", active)
	}
	me := requestApp(t, app, cookieJar{"mawam_device_browser": active["mawam_device_browser"], "mawam_sso_session": active["mawam_sso_session"]}, http.MethodGet, "/api/v1/me", "", nil)
	if me.StatusCode != http.StatusOK {
		t.Fatalf("session near expiry rejected: %d %s", me.StatusCode, readAll(t, me))
	}
	// SSE uses the same browser credential + positive live record with the
	// expiry-aware jar near session expiry.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = app.Listener(ln) }()
	t.Cleanup(func() { _ = app.ShutdownWithTimeout(200 * time.Millisecond) })
	sseCtx, cancelSSE := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancelSSE()
	sseReq, err := http.NewRequestWithContext(sseCtx, http.MethodGet, "http://"+ln.Addr().String()+"/api/v1/catalog/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	sseReq.AddCookie(&http.Cookie{Name: "mawam_device_browser", Value: active["mawam_device_browser"]})
	sseReq.AddCookie(&http.Cookie{Name: "mawam_sso_session", Value: active["mawam_sso_session"]})
	sseResp, err := http.DefaultClient.Do(sseReq)
	if err != nil {
		t.Fatalf("expiry-aware SSE connect: %v", err)
	}
	if sseResp.StatusCode != http.StatusOK || !strings.Contains(sseResp.Header.Get("Content-Type"), "text/event-stream") {
		body := make([]byte, 512)
		n, _ := sseResp.Body.Read(body)
		_ = sseResp.Body.Close()
		t.Fatalf("expiry-aware SSE status=%d content-type=%q body=%s", sseResp.StatusCode, sseResp.Header.Get("Content-Type"), body[:n])
	}
	_ = sseResp.Body.Close()
	cancelSSE()

	// Just after session expiry the expiry-aware jar drops the sealed session;
	// /api/v1/me is unauthenticated while the browser credential remains valid.
	logical = completionNow.Add(8*time.Hour + time.Minute)
	expiredActive := jar.active(logical)
	if expiredActive["mawam_sso_session"] != "" {
		t.Fatalf("expiry-aware jar retained expired session cookie: %+v", expiredActive)
	}
	meExpired := requestApp(t, app, cookieJar{"mawam_device_browser": expiredActive["mawam_device_browser"]}, http.MethodGet, "/api/v1/me", "", nil)
	if meExpired.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expired session accepted: %d %s", meExpired.StatusCode, readAll(t, meExpired))
	}
}
