package httpapi_test

import (
	"net/http"
	"sort"
	"strings"
	"testing"
	"time"

	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
)

func applyResponseCookies(jar cookieJar, cookies []*http.Cookie) {
	for _, cookie := range cookies {
		if cookie.Value == "" || cookie.MaxAge < 0 {
			delete(jar, cookie.Name)
		} else {
			jar[cookie.Name] = cookie.Value
		}
	}
}

func TestDevicePairingConcurrentFirstStartsRequireInitializedBrowserCredential(t *testing.T) {
	provider := newFakeNexus(t)
	provider.setMode("pending")
	app := newDesktopHTTPEnv(t, provider, httpapi.Options{})

	type initResult struct {
		status  int
		body    string
		cookies []*http.Cookie
	}
	runInit := func() chan initResult {
		ch := make(chan initResult, 1)
		go func() {
			resp := requestApp(t, app, nil, http.MethodPost, "/api/v1/auth/device/start", `{"returnTo":"/projects"}`, map[string]string{"Origin": desktopIssuer})
			cookies := resp.Cookies()
			ch <- initResult{resp.StatusCode, readAll(t, resp), cookies}
		}()
		return ch
	}
	firstCh := runInit()
	secondCh := runInit()
	results := []initResult{<-firstCh, <-secondCh}
	for i, res := range results {
		if res.status != http.StatusPreconditionRequired || !strings.Contains(res.body, "device_browser_init_required") {
			t.Fatalf("concurrent cookie-less start %d = %d %s", i, res.status, res.body)
		}
		if strings.Contains(res.body, "transactionId") {
			t.Fatalf("cookie-less start created a transaction: %s", res.body)
		}
		var browserCookies int
		for _, c := range res.cookies {
			if c.Name == "mawam_device_browser" {
				browserCookies++
				if !c.HttpOnly || c.Secure || c.Domain != "" || c.Path != "/api/v1" || c.SameSite != http.SameSiteLaxMode {
					t.Fatalf("browser credential cookie attributes invalid: %+v", c)
				}
			}
			if c.Name == "mawam_device_binding" {
				t.Fatalf("cookie-less start emitted mutable binding cookie: %+v", c)
			}
		}
		if browserCookies != 1 {
			t.Fatalf("cookie-less start response %d browser cookies = %d", i, browserCookies)
		}
	}
	provider.mu.Lock()
	if provider.deviceAuthCalls != 0 {
		provider.mu.Unlock()
		t.Fatalf("cookie-less starts reached provider: %d", provider.deviceAuthCalls)
	}
	provider.mu.Unlock()

	// Apply set-cookie from both initialization responses in reverse delivery
	// order to one jar; the resulting established credential is valid for start.
	jar := cookieJar{}
	applyResponseCookies(jar, results[1].cookies)
	applyResponseCookies(jar, results[0].cookies)
	if jar["mawam_device_browser"] == "" {
		t.Fatalf("reverse cookie application left no browser credential: %+v", jar)
	}
	if _, exists := jar["mawam_device_binding"]; exists {
		t.Fatalf("unexpected binding cookie after initialization: %+v", jar)
	}
	retry := requestApp(t, app, jar, http.MethodPost, "/api/v1/auth/device/start", `{"returnTo":"/projects"}`, map[string]string{"Origin": desktopIssuer})
	retryRaw := readAll(t, retry)
	if retry.StatusCode != http.StatusOK || !strings.Contains(retryRaw, "transactionId") {
		t.Fatalf("start after initialization = %d %s", retry.StatusCode, retryRaw)
	}
	provider.mu.Lock()
	if provider.deviceAuthCalls != 1 {
		provider.mu.Unlock()
		t.Fatalf("provider start calls after initialized retry = %d, want 1", provider.deviceAuthCalls)
	}
	provider.mu.Unlock()
}

func TestDevicePairingReverseSetCookieDeliveryKeepsNewerPairingAndStaleCancelCannotAffectIt(t *testing.T) {
	provider := newFakeNexus(t)
	provider.setMode("approved")
	app := newDesktopHTTPEnv(t, provider, httpapi.Options{})

	// Seed stable browser credential (chronological response 0).
	seedJar := cookieJar{}
	seedResp := requestApp(t, app, seedJar, http.MethodGet, "/api/v1/auth/status", "", nil)
	_ = readAll(t, seedResp)
	seedCookies := seedResp.Cookies()
	browserCredential := seedJar["mawam_device_browser"]
	if browserCredential == "" {
		t.Fatal("status did not establish browser credential")
	}
	jar := cookieJar{"mawam_device_browser": browserCredential}

	type captured struct {
		status  int
		body    string
		cookies []*http.Cookie
	}
	capture := func(path, body string) captured {
		resp := requestApp(t, app, jar, http.MethodPost, path, body, map[string]string{"Origin": desktopIssuer})
		cookies := resp.Cookies()
		return captured{resp.StatusCode, readAll(t, resp), cookies}
	}

	startA := capture("/api/v1/auth/device/start", `{"returnTo":"/projects"}`)
	if startA.status != http.StatusOK {
		t.Fatalf("start A = %d %s", startA.status, startA.body)
	}
	txA := decodeJSON(t, startA.body)["transactionId"].(string)

	startB := capture("/api/v1/auth/device/start", `{"returnTo":"/projects/p2"}`)
	if startB.status != http.StatusOK {
		t.Fatalf("start B = %d %s", startB.status, startB.body)
	}
	txB := decodeJSON(t, startB.body)["transactionId"].(string)
	if txA == txB {
		t.Fatal("replacement start reused transaction id")
	}

	// Stale cancel/status for A after replacement do not affect B or cookies.
	staleCancelA := capture("/api/v1/auth/device/cancel", `{"transactionId":"`+txA+`"}`)
	if staleCancelA.status != http.StatusOK {
		t.Fatalf("stale cancel A = %d %s", staleCancelA.status, staleCancelA.body)
	}
	staleStatusA := capture("/api/v1/auth/device/status", `{"transactionId":"`+txA+`"}`)
	if staleStatusA.status != http.StatusOK || !strings.Contains(staleStatusA.body, `"expired"`) {
		t.Fatalf("stale status A = %d %s", staleStatusA.status, staleStatusA.body)
	}

	time.Sleep(1150 * time.Millisecond)
	completeB := capture("/api/v1/auth/device/status", `{"transactionId":"`+txB+`"}`)
	if completeB.status != http.StatusOK || !strings.Contains(completeB.body, `"complete"`) {
		t.Fatalf("complete B = %d %s", completeB.status, completeB.body)
	}

	// Simulate reverse delivery of all Set-Cookie responses to one jar:
	// newest completion delivered first, oldest initialization delivered last.
	deliveryJar := cookieJar{}
	allResponses := [][]*http.Cookie{
		seedCookies, startA.cookies, startB.cookies, staleCancelA.cookies, staleStatusA.cookies, completeB.cookies,
	}
	for i := len(allResponses) - 1; i >= 0; i-- {
		applyResponseCookies(deliveryJar, allResponses[i])
	}
	if deliveryJar["mawam_device_browser"] != browserCredential {
		t.Fatalf("reverse delivery mutated stable browser credential: %+v", deliveryJar)
	}
	if _, exists := deliveryJar["mawam_device_binding"]; exists {
		t.Fatalf("reverse delivery created mutable binding cookie: %+v", deliveryJar)
	}
	if deliveryJar["mawam_sso_session"] == "" {
		t.Fatalf("reverse delivery lost B session cookie: %+v", deliveryJar)
	}
	me := requestApp(t, app, deliveryJar, http.MethodGet, "/api/v1/me", "", nil)
	meRaw := readAll(t, me)
	if me.StatusCode != http.StatusOK || !strings.Contains(meRaw, provider.userSub) {
		t.Fatalf("B session invalid after reverse delivery: %d %s", me.StatusCode, meRaw)
	}

	// A cannot complete; stale cancel afterwards still leaves B's session/cookie intact.
	aLate := requestApp(t, app, deliveryJar, http.MethodPost, "/api/v1/auth/device/status", `{"transactionId":"`+txA+`"}`, map[string]string{"Origin": desktopIssuer})
	if raw := readAll(t, aLate); aLate.StatusCode != http.StatusOK || strings.Contains(raw, `"complete"`) {
		t.Fatalf("A completed after replacement: %d %s", aLate.StatusCode, raw)
	}
	cancelAfterComplete := requestApp(t, app, deliveryJar, http.MethodPost, "/api/v1/auth/device/cancel", `{"transactionId":"`+txA+`"}`, map[string]string{"Origin": desktopIssuer})
	_ = readAll(t, cancelAfterComplete)
	if deliveryJar["mawam_sso_session"] == "" || deliveryJar["mawam_device_browser"] != browserCredential {
		t.Fatalf("stale cancel erased B session/browser credential: %+v", deliveryJar)
	}
	// Stable check: response headers contain no device-binding deletion cookie.
	cookiesCopy := append([]*http.Cookie(nil), cancelAfterComplete.Cookies()...)
	sort.Slice(cookiesCopy, func(i, j int) bool { return cookiesCopy[i].Name < cookiesCopy[j].Name })
	for _, c := range cookiesCopy {
		if c.Name == "mawam_device_binding" || c.Name == "mawam_device_browser" {
			t.Fatalf("stale cancel emitted cookie mutation: %+v", cookiesCopy)
		}
	}
}
