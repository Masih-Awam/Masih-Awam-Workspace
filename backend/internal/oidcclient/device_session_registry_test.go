package oidcclient

import (
	"testing"
	"time"
)

func TestPositiveBrowserSessionRegistryRestartCapacityRevocationAndExpiry(t *testing.T) {
	p := newTestProvider(t)
	now := time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC)
	newManager := func() *DeviceManager {
		m := NewDeviceManager(p.client())
		m.now = func() time.Time { return now }
		return m
	}

	m1 := newManager()
	if !m1.RegisterBrowserSession("browser-a", "session-a", now.Add(8*time.Hour)) {
		t.Fatal("register valid browser session")
	}
	if !m1.ValidateBrowserSession("browser-a", "session-a") {
		t.Fatal("valid positive session rejected")
	}
	if m1.ValidateBrowserSession("browser-b", "session-a") || m1.ValidateBrowserSession("browser-a", "missing") {
		t.Fatal("mismatched/missing session accepted")
	}

	// Same-key manager recreation (process restart): absence is fail-closed and
	// cannot resurrect a previously issued cookie, while fresh issuance works.
	m2 := newManager()
	if m2.ValidateBrowserSession("browser-a", "session-a") {
		t.Fatal("session survived manager recreation without positive record")
	}
	if !m2.RegisterBrowserSession("browser-a", "session-fresh", now.Add(8*time.Hour)) {
		t.Fatal("register fresh session after restart")
	}
	if !m2.ValidateBrowserSession("browser-a", "session-fresh") {
		t.Fatal("fresh session rejected after restart")
	}
	// Explicit logout revocation removes the positive record; the old session
	// remains invalid even after fresh issuance for the same browser.
	m2.RevokeBrowserSessions("browser-a")
	if m2.ValidateBrowserSession("browser-a", "session-fresh") {
		t.Fatal("revoked browser session accepted")
	}
	if !m2.RegisterBrowserSession("browser-a", "session-after-logout", now.Add(8*time.Hour)) {
		t.Fatal("register post-logout session")
	}
	if m2.ValidateBrowserSession("browser-a", "session-fresh") {
		t.Fatal("old revoked session became valid after fresh issuance")
	}
	if !m2.ValidateBrowserSession("browser-a", "session-after-logout") {
		t.Fatal("new post-logout session rejected")
	}

	// Capacity pressure evicts the earliest-expiring live record; evicted and
	// revoked records fail closed, while still-live and fresh records work.
	m3 := newManager()
	m3.maxBrowserSessions = 2
	if !m3.RegisterBrowserSession("b1", "s1", now.Add(8*time.Hour)) ||
		!m3.RegisterBrowserSession("b2", "s2", now.Add(9*time.Hour)) ||
		!m3.RegisterBrowserSession("b3", "s3", now.Add(10*time.Hour)) {
		t.Fatal("register sessions under capacity pressure")
	}
	if m3.ValidateBrowserSession("b1", "s1") {
		t.Fatal("evicted oldest session accepted")
	}
	if !m3.ValidateBrowserSession("b2", "s2") || !m3.ValidateBrowserSession("b3", "s3") {
		t.Fatal("live sessions rejected at capacity")
	}
	m3.RevokeBrowserSessions("b2")
	if m3.ValidateBrowserSession("b2", "s2") {
		t.Fatal("revoked capacity session accepted")
	}
	if !m3.ValidateBrowserSession("b3", "s3") {
		t.Fatal("unrelated browser session revoked")
	}
	if !m3.RegisterBrowserSession("b4", "s4", now.Add(11*time.Hour)) {
		t.Fatal("register fresh session after capacity eviction/revocation")
	}
	if m3.ValidateBrowserSession("b1", "s1") || m3.ValidateBrowserSession("b2", "s2") {
		t.Fatal("evicted/revoked session became valid after new admission")
	}
	if !m3.ValidateBrowserSession("b4", "s4") {
		t.Fatal("fresh capacity session rejected")
	}

	// Expired positive records fail closed; shutdown clears all positives.
	now = now.Add(8*time.Hour + time.Second)
	if m1.ValidateBrowserSession("browser-a", "session-a") {
		t.Fatal("expired session accepted")
	}
	now = now.Add(2 * time.Hour)
	if !m3.ValidateBrowserSession("b4", "s4") {
		t.Fatal("unexpired session rejected before expiry")
	}
	m3.Shutdown()
	if m3.ValidateBrowserSession("b4", "s4") {
		t.Fatal("shutdown manager accepted prior session")
	}
	if m3.RegisterBrowserSession("b5", "s5", now.Add(time.Hour)) {
		t.Fatal("shutdown manager registered new session")
	}
}
