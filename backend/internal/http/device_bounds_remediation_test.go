package httpapi_test

import (
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
)

type deviceResponseResult struct {
	status int
	body   string
	jar    cookieJar
}

func testReleaseChannel(t *testing.T, ch chan struct{}) func() {
	t.Helper()
	var once sync.Once
	release := func() { once.Do(func() { close(ch) }) }
	t.Cleanup(release)
	return release
}

func TestDevicePairingRepeatedStartReplacesOldAndStaleResponseKeepsNewBinding(t *testing.T) {
	provider := newFakeNexus(t)
	provider.setMode("pending")
	app := newDesktopHTTPEnv(t, provider, httpapi.Options{})
	jar := cookieJar{}

	first := startPairing(t, app, jar, desktopIssuer, `{"returnTo":"/projects"}`)
	firstTx := first["transactionId"].(string)
	browserCred := jar["mawam_device_browser"]
	if browserCred == "" {
		t.Fatalf("missing stable browser credential: %+v", jar)
	}
	if _, exists := jar["mawam_device_binding"]; exists {
		t.Fatalf("mutable binding cookie present: %+v", jar)
	}

	// A second start from the same browser deterministically replaces the abandoned transaction.
	second := startPairing(t, app, jar, desktopIssuer, `{"returnTo":"/projects/p1"}`)
	secondTx := second["transactionId"].(string)
	if secondTx == firstTx {
		t.Fatalf("second start did not replace old transaction: %s", secondTx)
	}
	if jar["mawam_device_browser"] != browserCred {
		t.Fatalf("stable browser credential changed across starts: %+v", jar)
	}
	provider.mu.Lock()
	startCalls := provider.deviceAuthCalls
	provider.mu.Unlock()
	if startCalls != 2 {
		t.Fatalf("start calls = %d, want 2", startCalls)
	}

	// A stale response for the abandoned transaction cannot affect the newer binding.
	staleJar := cookieJar{"mawam_device_browser": browserCred}
	staleResp := requestApp(t, app, staleJar, http.MethodPost, "/api/v1/auth/device/status", `{"transactionId":"`+firstTx+`"}`, map[string]string{"Origin": desktopIssuer})
	staleRaw := readAll(t, staleResp)
	if staleResp.StatusCode != http.StatusOK || !strings.Contains(staleRaw, `"expired"`) {
		t.Fatalf("stale transaction status = %d %s", staleResp.StatusCode, staleRaw)
	}
	if staleJar["mawam_device_browser"] != browserCred {
		t.Fatalf("stale response changed browser credential: %+v", staleJar)
	}

	// Stale cancel after replacement must not cancel or erase B.
	staleCancel := requestApp(t, app, staleJar, http.MethodPost, "/api/v1/auth/device/cancel", `{"transactionId":"`+firstTx+`"}`, map[string]string{"Origin": desktopIssuer})
	if staleCancel.StatusCode != http.StatusOK {
		t.Fatalf("stale cancel = %d %s", staleCancel.StatusCode, readAll(t, staleCancel))
	}
	if staleJar["mawam_device_browser"] != browserCred || staleJar["mawam_device_binding"] != "" {
		t.Fatalf("stale cancel changed cookies: %+v", staleJar)
	}

	// An independent browser can start and keep its own transaction below the per-browser cap.
	otherJar := cookieJar{}
	startPairing(t, app, otherJar, desktopIssuer, `{"returnTo":"/projects"}`)
	if otherJar["mawam_device_browser"] == "" || otherJar["mawam_device_browser"] == browserCred {
		t.Fatalf("independent browser credential isolation failed: %+v", otherJar)
	}
	provider.mu.Lock()
	if provider.deviceAuthCalls != 3 {
		t.Fatalf("independent browser start calls = %d, want 3", provider.deviceAuthCalls)
	}
	provider.mu.Unlock()

	// Logout cancels the browser's active transaction by stable browser credential.
	logout := requestApp(t, app, jar, http.MethodPost, "/api/v1/auth/logout", `{}`, map[string]string{"Origin": desktopIssuer})
	if logout.StatusCode != http.StatusOK {
		t.Fatalf("logout = %d", logout.StatusCode)
	}
	if jar["mawam_sso_session"] != "" || jar["mawam_desktop_instance"] != "" {
		t.Fatalf("logout did not clear local session cookies: %+v", jar)
	}
	if jar["mawam_device_browser"] == "" || jar["mawam_device_browser"] == browserCred {
		t.Fatalf("logout must rotate the browser session credential: %+v", jar)
	}
	staleAfterLogout := cookieJar{"mawam_device_browser": browserCred}
	resp := requestApp(t, app, staleAfterLogout, http.MethodPost, "/api/v1/auth/device/status", `{"transactionId":"`+secondTx+`"}`, map[string]string{"Origin": desktopIssuer})
	if resp.StatusCode != http.StatusOK || !strings.Contains(readAll(t, resp), `"expired"`) {
		t.Fatalf("transaction survived logout: %d", resp.StatusCode)
	}
	provider.mu.Lock()
	if provider.tokenCalls != 0 {
		t.Fatalf("logout left an active transaction polled %d times", provider.tokenCalls)
	}
	provider.mu.Unlock()
}

func TestDevicePairingConcurrentStartsBoundPerBrowserAndAdmitIndependentBrowsers(t *testing.T) {
	provider := newFakeNexus(t)
	provider.setMode("pending")
	block := make(chan struct{})
	entered := make(chan struct{}, 2)
	provider.mu.Lock()
	provider.blockDeviceAuth = block
	provider.deviceAuthEntered = entered
	provider.mu.Unlock()
	release := testReleaseChannel(t, block)

	app := newDesktopHTTPEnv(t, provider, httpapi.Options{})
	seedJar := cookieJar{}
	statusSeed := requestApp(t, app, seedJar, http.MethodGet, "/api/v1/auth/status", "", nil)
	if statusSeed.StatusCode != http.StatusOK || seedJar["mawam_device_browser"] == "" {
		t.Fatalf("status did not seed browser cookie: %d %+v", statusSeed.StatusCode, seedJar)
	}
	browserCookie := seedJar["mawam_device_browser"]

	runStart := func(jar cookieJar) chan deviceResponseResult {
		ch := make(chan deviceResponseResult, 1)
		go func() {
			local := cookieJar{}
			for k, v := range jar {
				local[k] = v
			}
			resp := requestApp(t, app, local, http.MethodPost, "/api/v1/auth/device/start", `{"returnTo":"/projects"}`, map[string]string{"Origin": desktopIssuer})
			ch <- deviceResponseResult{status: resp.StatusCode, body: readAll(t, resp), jar: local}
		}()
		return ch
	}

	firstCh := runStart(cookieJar{"mawam_device_browser": browserCookie})
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("first start did not reach provider")
	}

	// Same browser concurrent start is rejected before provider I/O.
	secondJar := cookieJar{"mawam_device_browser": browserCookie}
	secondResp := requestApp(t, app, secondJar, http.MethodPost, "/api/v1/auth/device/start", `{"returnTo":"/projects"}`, map[string]string{"Origin": desktopIssuer})
	secondRaw := readAll(t, secondResp)
	if secondResp.StatusCode != http.StatusTooManyRequests || !strings.Contains(secondRaw, "device_start_in_progress") {
		t.Fatalf("concurrent same-browser start = %d %s", secondResp.StatusCode, secondRaw)
	}
	provider.mu.Lock()
	if provider.deviceAuthCalls != 1 {
		provider.mu.Unlock()
		t.Fatalf("same-browser concurrent start reached provider: %d", provider.deviceAuthCalls)
	}
	provider.mu.Unlock()

	// Independent browser is admitted while the first provider call is still in flight.
	independentSeed := cookieJar{}
	seedResp := requestApp(t, app, independentSeed, http.MethodGet, "/api/v1/auth/status", "", nil)
	_ = readAll(t, seedResp)
	independent := runStart(cookieJar{"mawam_device_browser": independentSeed["mawam_device_browser"]})
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("independent browser did not reach provider while first was in flight")
	}
	provider.mu.Lock()
	if provider.deviceAuthCalls != 2 {
		provider.mu.Unlock()
		t.Fatalf("provider start calls = %d, want 2", provider.deviceAuthCalls)
	}
	provider.mu.Unlock()

	release()
	select {
	case res := <-firstCh:
		if res.status != http.StatusOK || res.jar["mawam_device_browser"] == "" {
			t.Fatalf("first start = %d %s %+v", res.status, res.body, res.jar)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("first start did not complete")
	}
	select {
	case res := <-independent:
		if res.status != http.StatusOK || res.jar["mawam_device_browser"] == "" {
			t.Fatalf("independent start = %d %s %+v", res.status, res.body, res.jar)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("independent start did not complete")
	}
}

func TestDevicePairingBlockedProviderDoesNotBlockOtherBrowsersOrCancelAndLogout(t *testing.T) {
	provider := newFakeNexus(t)
	provider.setMode("approved")
	app := newDesktopHTTPEnv(t, provider, httpapi.Options{})

	// Browser A starts, then its status poll enters the deliberately blocked provider token call.
	jarA := cookieJar{}
	startA := startPairing(t, app, jarA, desktopIssuer, `{"returnTo":"/projects"}`)
	txA := startA["transactionId"].(string)
	time.Sleep(1150 * time.Millisecond)

	block := make(chan struct{})
	entered := make(chan struct{}, 1)
	provider.mu.Lock()
	provider.blockToken = block
	provider.tokenEntered = entered
	provider.blockTokenFirst = true
	provider.mu.Unlock()
	release := testReleaseChannel(t, block)

	aStatusCh := make(chan deviceResponseResult, 1)
	go func() {
		local := cookieJar{}
		for k, v := range jarA {
			local[k] = v
		}
		resp := requestApp(t, app, local, http.MethodPost, "/api/v1/auth/device/status", `{"transactionId":"`+txA+`"}`, map[string]string{"Origin": desktopIssuer})
		aStatusCh <- deviceResponseResult{resp.StatusCode, readAll(t, resp), local}
	}()
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("A status did not enter blocked provider token call")
	}

	// Browser B can independently start, poll and complete while A's provider call is blocked.
	jarB2 := cookieJar{}
	startB := startPairing(t, app, jarB2, desktopIssuer, `{"returnTo":"/projects"}`)
	txB := startB["transactionId"].(string)
	time.Sleep(1150 * time.Millisecond)
	bResp := requestApp(t, app, jarB2, http.MethodPost, "/api/v1/auth/device/status", `{"transactionId":"`+txB+`"}`, map[string]string{"Origin": desktopIssuer})
	bRaw := readAll(t, bResp)
	if bResp.StatusCode != http.StatusOK || !strings.Contains(bRaw, `"complete"`) || jarB2["mawam_sso_session"] == "" {
		t.Fatalf("B could not complete while A blocked: %d %s", bResp.StatusCode, bRaw)
	}

	// Canceling A returns promptly while its status request is blocked, and never issues A a session.
	cancelResp := requestApp(t, app, jarA, http.MethodPost, "/api/v1/auth/device/cancel", `{"transactionId":"`+txA+`"}`, map[string]string{"Origin": desktopIssuer})
	if cancelResp.StatusCode != http.StatusOK {
		t.Fatalf("A cancel while blocked = %d %s", cancelResp.StatusCode, readAll(t, cancelResp))
	}
	// Cancellation aborts the in-flight provider poll context; the blocked request
	// finishes without waiting for the provider to release.
	select {
	case res := <-aStatusCh:
		if strings.Contains(res.body, `"complete"`) || res.jar["mawam_sso_session"] != "" {
			t.Fatalf("canceled A issued session: %d %s %+v", res.status, res.body, res.jar)
		}
	case <-time.After(1500 * time.Millisecond):
		release()
		t.Fatal("A cancel did not abort the in-flight provider poll")
	}
	release()

	// Logout B clears session and cancels any active transaction for B.
	logoutB := requestApp(t, app, jarB2, http.MethodPost, "/api/v1/auth/logout", `{}`, map[string]string{"Origin": desktopIssuer})
	if logoutB.StatusCode != http.StatusOK || jarB2["mawam_sso_session"] != "" {
		t.Fatalf("logout B = %d %+v", logoutB.StatusCode, jarB2)
	}
}

func TestDevicePairingLogoutCancelsInFlightStartWithoutGlobalIOWait(t *testing.T) {
	provider := newFakeNexus(t)
	provider.setMode("pending")
	block := make(chan struct{})
	entered := make(chan struct{}, 1)
	provider.mu.Lock()
	provider.blockDeviceAuth = block
	provider.deviceAuthEntered = entered
	provider.mu.Unlock()
	release := testReleaseChannel(t, block)

	app := newDesktopHTTPEnv(t, provider, httpapi.Options{})
	jar := cookieJar{}
	seed := requestApp(t, app, jar, http.MethodGet, "/api/v1/auth/status", "", nil)
	if seed.StatusCode != http.StatusOK || jar["mawam_device_browser"] == "" {
		t.Fatalf("status seed failed: %d %+v", seed.StatusCode, jar)
	}
	browserCookie := jar["mawam_device_browser"]

	startCh := make(chan deviceResponseResult, 1)
	go func() {
		local := cookieJar{"mawam_device_browser": browserCookie}
		resp := requestApp(t, app, local, http.MethodPost, "/api/v1/auth/device/start", `{"returnTo":"/projects"}`, map[string]string{"Origin": desktopIssuer})
		startCh <- deviceResponseResult{resp.StatusCode, readAll(t, resp), local}
	}()
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("start did not reach provider")
	}

	logoutJar := cookieJar{"mawam_device_browser": browserCookie}
	logoutDone := make(chan deviceResponseResult, 1)
	go func() {
		resp := requestApp(t, app, logoutJar, http.MethodPost, "/api/v1/auth/logout", `{}`, map[string]string{"Origin": desktopIssuer})
		logoutDone <- deviceResponseResult{resp.StatusCode, readAll(t, resp), logoutJar}
	}()
	select {
	case res := <-logoutDone:
		if res.status != http.StatusOK {
			t.Fatalf("logout during start = %d %s", res.status, res.body)
		}
	case <-time.After(1500 * time.Millisecond):
		release()
		t.Fatal("logout blocked behind provider start I/O")
	}
	select {
	case res := <-startCh:
		if res.status == http.StatusOK || res.jar["mawam_sso_session"] != "" {
			t.Fatalf("start survived logout: %d %s %+v", res.status, res.body, res.jar)
		}
		if !strings.Contains(res.body, "pairing_canceled") && !strings.Contains(res.body, "oidc_unavailable") {
			t.Fatalf("unexpected canceled start body: %s", res.body)
		}
	case <-time.After(1500 * time.Millisecond):
		release()
		t.Fatal("logout did not cancel in-flight provider start")
	}
	release()
	provider.mu.Lock()
	if provider.tokenCalls != 0 {
		t.Fatalf("canceled start left a pollable transaction: %d", provider.tokenCalls)
	}
	provider.mu.Unlock()
}
