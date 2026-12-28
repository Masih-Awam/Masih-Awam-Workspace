//go:build linux && cgo && gtk3

package main

import "testing"

func TestLinuxNavigationPolicyAllowsOnlyTrustedOrBlankFrames(t *testing.T) {
	origin := "http://localhost:8787"
	for _, raw := range []string{
		"http://localhost:8787/projects",
		"http://localhost:8787/api/v1/runtime/p1/",
		"about:blank",
		"about:srcdoc",
	} {
		if !linuxNavigationAllowed(origin, raw) {
			t.Fatalf("trusted navigation rejected: %q", raw)
		}
	}
	for _, raw := range []string{
		"https://example.com/",
		"http://localhost:8788/",
		"http://127.0.0.1:8787/",
		"javascript:alert(1)",
		"data:text/html,<script>alert(1)</script>",
		"file:///etc/passwd",
	} {
		if linuxNavigationAllowed(origin, raw) {
			t.Fatalf("untrusted navigation allowed: %q", raw)
		}
	}
}
