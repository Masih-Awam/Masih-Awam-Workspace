package oidcclient

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"
)

func TestDeviceManagerRespectsLongIntervalAndRetryAfterWithoutShortening(t *testing.T) {
	p := newTestProvider(t)
	p.deviceFields = map[string]any{"interval": 120}
	p.setMode("pending")
	m := NewDeviceManager(p.client())
	now := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)
	m.now = func() time.Time { return now }
	started, err := m.Start(context.Background(), StartOptions{BrowserID: "browser-interval"})
	if err != nil {
		t.Fatal(err)
	}
	if started.Interval != 120*time.Second {
		t.Fatalf("initial interval = %s, want 120s", started.Interval)
	}
	now = now.Add(119 * time.Second)
	if res := m.Status(context.Background(), started.TransactionID, started.BindingSecret, DeviceBinding{}); res.Status != "pending" || p.tokenCalls != 0 {
		t.Fatalf("early poll before 120s: %+v calls=%d", res, p.tokenCalls)
	}
	now = now.Add(time.Second)
	if res := m.Status(context.Background(), started.TransactionID, started.BindingSecret, DeviceBinding{}); res.Status != "pending" || res.RetryAfter != 120*time.Second || p.tokenCalls != 1 {
		t.Fatalf("interval poll = %+v calls=%d", res, p.tokenCalls)
	}
	// slow_down adds 5s cumulatively; the next poll must wait 125s, not the old 120s.
	p.setMode("slow_down")
	now = now.Add(120 * time.Second)
	if res := m.Status(context.Background(), started.TransactionID, started.BindingSecret, DeviceBinding{}); res.RetryAfter != 125*time.Second || p.tokenCalls != 2 {
		t.Fatalf("slow_down result = %+v calls=%d", res, p.tokenCalls)
	}
	now = now.Add(124 * time.Second)
	if res := m.Status(context.Background(), started.TransactionID, started.BindingSecret, DeviceBinding{}); res.Status != "pending" || p.tokenCalls != 2 {
		t.Fatalf("poll before cumulative slow_down interval: %+v calls=%d", res, p.tokenCalls)
	}
	now = now.Add(time.Second)

	// 429 Retry-After > 60s and > 5min must not be shortened; expiry still wins without polling again.
	p2 := newTestProvider(t)
	p2.deviceFields = map[string]any{"interval": 2, "expires_in": 30}
	p2.setMode("pending")
	m2 := NewDeviceManager(p2.client())
	m2.now = func() time.Time { return now }
	s2, err := m2.Start(context.Background(), StartOptions{BrowserID: "browser-long-retry"})
	if err != nil {
		t.Fatal(err)
	}
	p2.mu.Lock()
	p2.tokenStatus = http.StatusTooManyRequests
	p2.tokenRetryAfter = "3600"
	p2.mu.Unlock()
	now = now.Add(2 * time.Second)
	res := m2.Status(context.Background(), s2.TransactionID, s2.BindingSecret, DeviceBinding{})
	if res.Status != "pending" || res.RetryAfter != time.Hour || p2.tokenCalls != 1 {
		t.Fatalf("long Retry-After result = %+v calls=%d", res, p2.tokenCalls)
	}
	now = now.Add(29 * time.Second)
	// Expiry occurred before the Retry-After deadline: no new poll, expired cleanup.
	if res := m2.Status(context.Background(), s2.TransactionID, s2.BindingSecret, DeviceBinding{}); res.Status != "expired" || p2.tokenCalls != 1 {
		t.Fatalf("expired long-retry status = %+v calls=%d", res, p2.tokenCalls)
	}
}

func TestDeviceManagerSlowDownApproachesExpiryWithoutEarlyPoll(t *testing.T) {
	p := newTestProvider(t)
	p.deviceFields = map[string]any{"interval": 20, "expires_in": 60}
	p.setMode("slow_down")
	m := NewDeviceManager(p.client())
	now := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	m.now = func() time.Time { return now }
	started, err := m.Start(context.Background(), StartOptions{BrowserID: "browser-expiry"})
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(20 * time.Second)
	res := m.Status(context.Background(), started.TransactionID, started.BindingSecret, DeviceBinding{})
	if res.Status != "pending" || res.RetryAfter != 25*time.Second || p.tokenCalls != 1 {
		t.Fatalf("first slow_down = %+v calls=%d", res, p.tokenCalls)
	}
	now = now.Add(24 * time.Second)
	if res := m.Status(context.Background(), started.TransactionID, started.BindingSecret, DeviceBinding{}); res.Status != "pending" || p.tokenCalls != 1 {
		t.Fatalf("early poll during cumulative slow_down: %+v calls=%d", res, p.tokenCalls)
	}
	now = now.Add(time.Second)
	res = m.Status(context.Background(), started.TransactionID, started.BindingSecret, DeviceBinding{})
	if res.Status != "pending" || res.RetryAfter != 30*time.Second || p.tokenCalls != 2 {
		t.Fatalf("second slow_down = %+v calls=%d", res, p.tokenCalls)
	}
	now = now.Add(14 * time.Second) // t=59, next poll would be at t=75 > expiry t=60
	if res := m.Status(context.Background(), started.TransactionID, started.BindingSecret, DeviceBinding{}); res.Status != "pending" || p.tokenCalls != 2 {
		t.Fatalf("poll before second slow_down interval = %+v calls=%d", res, p.tokenCalls)
	}
	now = now.Add(time.Second) // t=60 expires before next poll
	if res := m.Status(context.Background(), started.TransactionID, started.BindingSecret, DeviceBinding{}); res.Status != "expired" || p.tokenCalls != 2 {
		t.Fatalf("expiry after slow_down = %+v calls=%d", res, p.tokenCalls)
	}
	if m.ActiveCount() != 0 {
		t.Fatalf("expired transaction retained: %d", m.ActiveCount())
	}
}

func TestDeviceManagerPerBrowserAdmissionReservationCancelAndShutdown(t *testing.T) {
	p := newTestProvider(t)
	p.setMode("pending")
	entered := make(chan struct{}, 2)
	release := make(chan struct{})
	p.blockDeviceAuth = release
	p.deviceAuthEntered = entered
	m := NewDeviceManager(p.client())
	m.now = func() time.Time { return time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC) }

	// Reserve before provider I/O: a concurrent start for the same browser is rejected without another provider call.
	firstDone := make(chan error, 1)
	var first StartedDevicePairing
	go func() {
		var err error
		first, err = m.Start(context.Background(), StartOptions{BrowserID: "same-browser"})
		firstDone <- err
	}()
	<-entered
	if _, err := m.Start(context.Background(), StartOptions{BrowserID: "same-browser"}); !errors.Is(err, ErrDeviceStartInProgress) {
		t.Fatalf("concurrent same-browser start err = %v, want ErrDeviceStartInProgress", err)
	}
	// An independent browser is admitted concurrently while the first is in flight.
	otherDone := make(chan error, 1)
	go func() {
		_, err := m.Start(context.Background(), StartOptions{BrowserID: "other-browser"})
		otherDone <- err
	}()
	<-entered
	close(release)
	if err := <-firstDone; err != nil {
		t.Fatalf("first start = %v", err)
	}
	if err := <-otherDone; err != nil {
		t.Fatalf("other browser start = %v", err)
	}
	p.mu.Lock()
	if p.deviceCalls != 2 {
		t.Fatalf("device auth calls = %d, want 2", p.deviceCalls)
	}
	p.mu.Unlock()

	// Repeated start for the same browser deterministically replaces the previous transaction.
	replaced, err := m.Start(context.Background(), StartOptions{BrowserID: "same-browser"})
	if err != nil {
		t.Fatal(err)
	}
	if res := m.Status(context.Background(), first.TransactionID, first.BindingSecret, DeviceBinding{}); res.Status != "expired" {
		t.Fatalf("replaced old transaction status = %+v", res)
	}
	if !m.IsActive(replaced.TransactionID, replaced.BindingSecret) {
		t.Fatal("replacement transaction not active")
	}

	// CancelBrowser cancels both an active transaction and an in-flight start for that browser.
	m.CancelBrowser("same-browser")
	if res := m.Status(context.Background(), replaced.TransactionID, replaced.BindingSecret, DeviceBinding{}); res.Status != "expired" {
		t.Fatalf("canceled browser transaction = %+v", res)
	}
	p.mu.Lock()
	p.blockDeviceAuth = make(chan struct{})
	p.deviceAuthEntered = make(chan struct{}, 1)
	p.mu.Unlock()
	entered2 := make(chan struct{}, 1)
	release2 := make(chan struct{})
	p.mu.Lock()
	p.blockDeviceAuth = release2
	p.deviceAuthEntered = entered2
	p.mu.Unlock()
	inFlightDone := make(chan error, 1)
	go func() {
		_, err := m.Start(context.Background(), StartOptions{BrowserID: "same-browser"})
		inFlightDone <- err
	}()
	<-entered2
	m.CancelBrowser("same-browser")
	close(release2)
	select {
	case err := <-inFlightDone:
		if !errors.Is(err, ErrDeviceStartCanceled) {
			t.Fatalf("canceled in-flight start err = %v, want ErrDeviceStartCanceled", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("in-flight start did not complete after CancelBrowser")
	}
	if m.IsActive(replaced.TransactionID, replaced.BindingSecret) {
		t.Fatal("canceled in-flight start inserted transaction")
	}

	// Shutdown cancels in-flight start and rejects late insertion; closed manager rejects new starts.
	p.mu.Lock()
	p.blockDeviceAuth = make(chan struct{})
	p.deviceAuthEntered = make(chan struct{}, 1)
	p.mu.Unlock()
	entered3 := make(chan struct{}, 1)
	release3 := make(chan struct{})
	p.mu.Lock()
	p.blockDeviceAuth = release3
	p.deviceAuthEntered = entered3
	p.mu.Unlock()
	shutdownDone := make(chan error, 1)
	go func() {
		_, err := m.Start(context.Background(), StartOptions{BrowserID: "shutdown-browser"})
		shutdownDone <- err
	}()
	<-entered3
	m.Shutdown()
	close(release3)
	select {
	case err := <-shutdownDone:
		if !errors.Is(err, ErrDeviceManagerClosed) {
			t.Fatalf("start during shutdown err = %v, want ErrDeviceManagerClosed", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("in-flight start did not finish after Shutdown")
	}
	if _, err := m.Start(context.Background(), StartOptions{BrowserID: "after-shutdown"}); !errors.Is(err, ErrDeviceManagerClosed) {
		t.Fatalf("start after shutdown err = %v, want ErrDeviceManagerClosed", err)
	}
}

func TestDeviceManagerSlowDownExceedsFiveMinutesWithoutEarlyPoll(t *testing.T) {
	p := newTestProvider(t)
	p.deviceFields = map[string]any{"interval": 295, "expires_in": 600}
	p.setMode("slow_down")
	m := NewDeviceManager(p.client())
	now := time.Date(2026, 6, 2, 0, 0, 0, 0, time.UTC)
	m.now = func() time.Time { return now }
	started, err := m.Start(context.Background(), StartOptions{BrowserID: "browser-over-five-min"})
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(295 * time.Second)
	res := m.Status(context.Background(), started.TransactionID, started.BindingSecret, DeviceBinding{})
	if res.Status != "pending" || res.RetryAfter != 300*time.Second || p.tokenCalls != 1 {
		t.Fatalf("slow_down 295->300 = %+v calls=%d", res, p.tokenCalls)
	}
	now = now.Add(299 * time.Second)
	if res := m.Status(context.Background(), started.TransactionID, started.BindingSecret, DeviceBinding{}); res.Status != "pending" || p.tokenCalls != 1 {
		t.Fatalf("poll before 300s minimum: %+v calls=%d", res, p.tokenCalls)
	}
	now = now.Add(time.Second) // t=595
	res = m.Status(context.Background(), started.TransactionID, started.BindingSecret, DeviceBinding{})
	if res.Status != "pending" || res.RetryAfter != 305*time.Second || p.tokenCalls != 2 {
		t.Fatalf("cumulative slow_down beyond 5min = %+v calls=%d", res, p.tokenCalls)
	}
	now = now.Add(5 * time.Second) // t=600 expiry wins before next poll t=900
	if res := m.Status(context.Background(), started.TransactionID, started.BindingSecret, DeviceBinding{}); res.Status != "expired" || p.tokenCalls != 2 {
		t.Fatalf("expiry after >5min slow_down = %+v calls=%d", res, p.tokenCalls)
	}
}

func TestParseRetryAfterBoundsAndHTTPDate(t *testing.T) {
	if got := parseRetryAfter("3600"); got != time.Hour {
		t.Fatalf("3600 seconds = %s", got)
	}
	if got := parseRetryAfter("999999999999999999999"); got != maxSafeDelay {
		t.Fatalf("overflow clamp = %s, want %s", got, maxSafeDelay)
	}
	future := time.Now().UTC().Add(2 * time.Minute).Truncate(time.Second)
	got := parseRetryAfter(future.Format(http.TimeFormat))
	if got < 90*time.Second || got > 2*time.Minute+2*time.Second {
		t.Fatalf("HTTP-date Retry-After = %s", got)
	}
	if got := parseRetryAfter("-5"); got != 0 {
		t.Fatalf("negative Retry-After = %s", got)
	}
}
