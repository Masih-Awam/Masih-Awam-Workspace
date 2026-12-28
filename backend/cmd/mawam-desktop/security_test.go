package main

import (
	"strings"
	"testing"
)

func TestDesktopBridgeScriptRequiresTrustedOriginAndIsolatedChannel(t *testing.T) {
	script := desktopBridgeScript("nonce-123", "http://localhost:8787", "mawamBridgenonce-123")
	for _, want := range []string{
		`if (window.top !== window) return;`,
		`if (location.origin !== origin) return;`,
		`handlers[`,
		`"mawamBridgenonce-123"`,
		`window.__mawamDesktop`,
		`"http://localhost:8787"`,
	} {
		if !strings.Contains(script, want) {
			t.Fatalf("bridge script missing %q", want)
		}
	}
	for _, banned := range []string{"window._wails", "window.chrome.webview"} {
		if strings.Contains(script, banned) {
			t.Fatalf("isolated Linux bridge script must not use generic channel %q", banned)
		}
	}
	defaultScript := desktopBridgeScript("nonce-123", "http://localhost:8787", "")
	if strings.Contains(defaultScript, "window._wails") {
		t.Fatal("default bridge script must not rely on generic Wails runtime invoke")
	}
	if !strings.Contains(defaultScript, `if (location.origin !== origin) return;`) {
		t.Fatal("default bridge script must guard document origin")
	}
	if !strings.Contains(defaultScript, `if (location.pathname === "/api/v1/desktop/bootstrap") return;`) {
		t.Fatal("bridge script must refuse to run on the inert bootstrap page")
	}
}

func TestBuildBootstrapURLUsesInertSameOriginRoute(t *testing.T) {
	got, err := buildBootstrapURL("http://localhost:8787/?ignored=1")
	if err != nil || got != "http://localhost:8787/api/v1/desktop/bootstrap" {
		t.Fatalf("buildBootstrapURL = %q, %v", got, err)
	}
	if _, err := buildBootstrapURL("not a url"); err == nil {
		t.Fatal("invalid runtime origin must fail")
	}
}

func TestBuildWindowURLPreservesLoopbackOriginAndDesktopMarker(t *testing.T) {
	got, err := buildWindowURL("http://localhost:8787")
	if err != nil || got != "http://localhost:8787/?mawam_desktop=1" {
		t.Fatalf("buildWindowURL = %q, %v", got, err)
	}
	if _, err := buildWindowURL("not a url"); err == nil {
		t.Fatal("invalid runtime origin must fail")
	}
}
